package agent

import (
	"context"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/besoeasy/yantr/daemon/compose"
)

// resuscitateUpTimeout bounds one stack's boot `compose up`; anything still
// Created afterwards is left to normal user actions rather than stalling later
// stacks for half an hour.
const resuscitateUpTimeout = 10 * time.Minute

// resuscitatePause spaces sequential stack starts so a host boot does not hit
// every image/runtime at once. Variable so tests do not sleep.
var resuscitatePause = 500 * time.Millisecond

type stackServiceKey struct {
	stack   string
	service string
}

// servicesToResuscitate returns the compose services of a stack that should be
// revived after boot: declared services minus intentionally stopped ones and
// already-running ones. parseOK=false means the compose file could not be
// parsed, so the caller should revive the whole project as the safe direction.
func servicesToResuscitate(composePath, stackID string, meta *stackMetaFile, active map[stackServiceKey]bool) ([]string, bool) {
	data, err := os.ReadFile(composePath)
	if err != nil {
		return nil, false
	}
	file, err := compose.Parse(data)
	if err != nil || len(file.Services) == 0 {
		return nil, false
	}
	names := make([]string, 0, len(file.Services))
	for name := range file.Services {
		names = append(names, name)
	}
	sort.Strings(names)
	var want []string
	for _, name := range names {
		if meta.isServiceStopped(name) {
			continue
		}
		if active[stackServiceKey{stack: stackID, service: name}] {
			continue
		}
		want = append(want, name)
	}
	return want, true
}

// waitForContainers waits briefly for the rootless Podman socket: at host boot
// the agent Quadlet can start a moment before podman.socket accepts requests.
func (a *Agent) waitForContainers(ctx context.Context) ([]ContainerInfo, error) {
	var lastErr error
	for attempt := 0; attempt < 30; attempt++ {
		listCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		containers, err := a.Podman.Containers(listCtx)
		cancel()
		if err == nil {
			return containers, nil
		}
		lastErr = err
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(time.Second):
		}
	}
	return nil, lastErr
}

func (a *Agent) acquireMutationSlot(ctx context.Context) bool {
	for {
		a.mutMu.Lock()
		if !a.mutRunning && len(a.mutQueue) == 0 {
			a.mutRunning = true
			a.mutMu.Unlock()
			return true
		}
		a.mutMu.Unlock()
		select {
		case <-ctx.Done():
			return false
		case <-time.After(100 * time.Millisecond):
		}
	}
}

func (a *Agent) releaseMutationSlot(ctx context.Context) {
	a.mutMu.Lock()
	a.mutRunning = false
	if len(a.mutQueue) > 0 && ctx.Err() == nil {
		a.mutRunning = true
		go a.drainMutations()
	}
	a.mutMu.Unlock()
}

// resuscitateStacks brings back stacks that were running before a host reboot
// or power loss. It mirrors v1's boot resuscitation: only stacks whose desired
// state is running are touched, intentionally stopped services stay stopped,
// and already-running services are skipped.
func (a *Agent) resuscitateStacks(ctx context.Context) {
	if !a.acquireMutationSlot(ctx) {
		return
	}
	defer a.releaseMutationSlot(ctx)

	containers, listErr := a.waitForContainers(ctx)
	if ctx.Err() != nil {
		return
	}
	if listErr != nil {
		a.logf("yantr: boot restore: container list: %v", listErr)
	}
	active := map[stackServiceKey]bool{}
	for _, c := range containers {
		if !strings.EqualFold(c.State, "running") {
			continue
		}
		stackID, service := "", ""
		if c.Labels != nil && c.Labels[compose.StackManagedLabel] == "true" {
			stackID = c.Labels[compose.StackIDLabel]
			service = c.Labels[compose.StackServiceLabel]
		}
		if service == "" {
			service = c.Service
		}
		if stackID == "" || service == "" {
			continue
		}
		active[stackServiceKey{stack: stackID, service: service}] = true
	}

	stacks, err := a.Stacks.List()
	if err != nil {
		a.logf("yantr: boot restore: list stacks: %v", err)
		return
	}
	started := 0
	for idx, info := range stacks {
		if ctx.Err() != nil {
			return
		}
		meta, err := readMeta(info.Dir)
		if err != nil {
			continue
		}
		if meta.desiredState() == desiredStopped {
			continue
		}
		want, parseOK := servicesToResuscitate(info.ComposePath, info.ID, meta, active)
		if parseOK && len(want) == 0 {
			continue
		}
		runtimePath, err := a.Stacks.writeRuntimeCompose(info.ID)
		if err != nil {
			if _, statErr := os.Stat(info.RunComposePath); statErr == nil {
				runtimePath = info.RunComposePath
			} else {
				a.logf("yantr: boot restore: stack %s runtime compose: %v", info.ID, err)
				continue
			}
		}
		args := []string{"up", "-d"}
		if len(want) > 0 {
			args = append(args, want...)
		}
		a.logf("yantr: boot restore: starting stack %s services=%v", info.ID, want)
		upCtx, cancel := context.WithTimeout(ctx, resuscitateUpTimeout)
		_, runErr := a.Stacks.runCompose(upCtx, info.Dir, info.ProjectName, runtimePath, nil, args...)
		cancel()
		if runErr != nil {
			a.logf("yantr: boot restore: stack %s: %v", info.ID, runErr)
		} else {
			started++
		}
		if idx < len(stacks)-1 && resuscitatePause > 0 {
			select {
			case <-ctx.Done():
				return
			case <-time.After(resuscitatePause):
			}
		}
	}
	if started > 0 {
		a.logf("yantr: boot restore: restored %d stack(s)", started)
	}
	if a.relayReady() {
		a.kickState()
	}
}
