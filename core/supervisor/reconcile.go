package supervisor

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"time"

	dockerctr "github.com/docker/docker/api/types/container"

	"core/compose"
	"core/podman"
	"core/shared"
)

// The watchdog is crash recovery, not reconciliation: it reacts to die and
// health events. A container that was created but never started emits
// neither, so a failed or interrupted `compose up` used to leave it in
// Created until Yantr restarted — and boot resuscitation has its own skip
// holes. StartReconciler closes that gap with a periodic sweep scoped to
// exactly the stuck state: containers in Created whose stack's desired
// state is running. Exited containers stay the watchdog's domain (a
// one-shot init service exits successfully by design; blindly re-upping
// exited services every tick would rerun it forever).
const reconcileInterval = 30 * time.Second
const reconcileUpTimeout = 10 * time.Minute

type createdCandidate struct {
	project string
	service string
	state   string
}

// filterCreatedServices selects, per project, the services that need a
// start: container present in Created, stack desired-running, service not
// intentionally stopped. Predicate arguments keep this pure and testable.
func filterCreatedServices(cands []createdCandidate, isRunning func(string) bool, isStopped func(project, service string) bool) map[string][]string {
	byProject := make(map[string]map[string]bool)
	for _, c := range cands {
		if c.state != "created" || c.project == "" || c.service == "" {
			continue
		}
		if !isRunning(c.project) || isStopped(c.project, c.service) {
			continue
		}
		if byProject[c.project] == nil {
			byProject[c.project] = make(map[string]bool)
		}
		byProject[c.project][c.service] = true
	}
	out := make(map[string][]string, len(byProject))
	for project, set := range byProject {
		services := make([]string, 0, len(set))
		for svc := range set {
			services = append(services, svc)
		}
		sort.Strings(services)
		out[project] = services
	}
	return out
}

// StartReconciler periodically starts Created containers of running
// stacks. Each tick failure is logged and retried next tick, so a locked
// project or a slow registry delays the heal by one interval instead of
// losing it until the next Yantr restart.
func StartReconciler(ctx context.Context, appsDir string, getComposeCmd func() (string, []string, error)) {
	ticker := time.NewTicker(reconcileInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			shared.Log("info", "[reconciler] stopped")
			return
		case <-ticker.C:
			reconcileCreated(ctx, appsDir, getComposeCmd)
		}
	}
}

func reconcileCreated(ctx context.Context, appsDir string, getComposeCmd func() (string, []string, error)) {
	listCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	containers, err := podman.ContainerList(listCtx, dockerctr.ListOptions{All: true})
	cancel()
	if err != nil {
		shared.Log("warn", fmt.Sprintf("[reconciler] container list failed: %v", err))
		return
	}

	cands := make([]createdCandidate, 0, len(containers))
	for _, c := range containers {
		cands = append(cands, createdCandidate{
			project: compose.ComposeProjectLabel(c.Labels),
			service: compose.ComposeServiceLabel(c.Labels),
			state:   c.State,
		})
	}
	byProject := filterCreatedServices(cands, IsStackRunning, IsServiceStopped)
	for project, services := range byProject {
		startCreatedServices(appsDir, getComposeCmd, project, services)
	}
}

func startCreatedServices(appsDir string, getComposeCmd func() (string, []string, error), projectID string, services []string) {
	baseID := shared.GetBaseAppID(projectID)
	appPath := filepath.Join(appsDir, baseID)
	ref := compose.GetProjectComposeRef(appPath, projectID)
	if _, err := os.Stat(ref.ComposePath); err != nil {
		shared.Log("warn", fmt.Sprintf("[reconciler] stack %q: compose file missing, cannot start %v: %v", projectID, services, err))
		return
	}

	// Same non-blocking lock as every other project operation. Busy is
	// fine: the next tick retries, unlike boot resuscitation's one shot.
	release, locked := shared.TryLockProject(projectID)
	if !locked {
		return
	}
	defer release()

	cmdName, cmdArgs, err := getComposeCmd()
	if err != nil {
		shared.Log("error", fmt.Sprintf("[reconciler] stack %q: %v", projectID, err))
		return
	}
	envMap, _ := compose.GetComposeProcessEnv(appPath, projectID, podman.SocketPath, podman.HostSocket())
	var envList []string
	for k, v := range envMap {
		envList = append(envList, k+"="+v)
	}

	args := append(cmdArgs, "-p", projectID, "-f", ref.ComposeFile, "up", "-d")
	args = append(args, services...)
	shared.Log("warn", fmt.Sprintf("[reconciler] stack %q services %v stuck in Created; starting", projectID, services))

	execCtx, execCancel := context.WithTimeout(context.Background(), reconcileUpTimeout)
	cmd := exec.CommandContext(execCtx, cmdName, args...)
	shared.ConfigureProcessGroupKill(cmd)
	cmd.Dir = appPath
	cmd.Env = append(os.Environ(), envList...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	runErr := cmd.Run()
	execCancel()
	if runErr != nil {
		shared.Log("error", fmt.Sprintf("[reconciler] stack %q start failed: %v\n%s", projectID, runErr, stderr.String()))
	} else {
		shared.Log("info", fmt.Sprintf("[reconciler] stack %q services %v started", projectID, services))
	}
}
