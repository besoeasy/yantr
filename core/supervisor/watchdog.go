package supervisor

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	dockertypes "github.com/docker/docker/api/types"
	dockerctr "github.com/docker/docker/api/types/container"
	dockerevents "github.com/docker/docker/api/types/events"
	dockerfilters "github.com/docker/docker/api/types/filters"

	"core/compose"
	"core/podman"
	"core/shared"
)

var (
	restartHistoryMu sync.Mutex
	restartHistory   = make(map[string][]time.Time)
)

// restartHistoryTTL is the only window isFlapping ever consults. An entry whose
// newest timestamp is older than this can never influence a flap decision, so
// it is pure retained memory.
const restartHistoryTTL = 60 * time.Second

// ForgetContainer drops a container's restart history. Call it when a container
// is removed; otherwise every ID the watchdog has ever seen is retained for the
// life of the process, because isFlapping only prunes keys it is called with.
func ForgetContainer(containerID string) {
	if containerID == "" {
		return
	}
	restartHistoryMu.Lock()
	defer restartHistoryMu.Unlock()
	delete(restartHistory, containerID)
}

// sweepRestartHistory drops entries with no restart inside restartHistoryTTL,
// bounding the map to containers that died recently.
func sweepRestartHistory() {
	cutoff := time.Now().Add(-restartHistoryTTL)

	restartHistoryMu.Lock()
	defer restartHistoryMu.Unlock()
	for id, times := range restartHistory {
		if len(times) == 0 || times[len(times)-1].Before(cutoff) {
			delete(restartHistory, id)
		}
	}
}

// StartHistorySweeper periodically prunes stale restart history entries.
func StartHistorySweeper(ctx context.Context) {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			shared.Log("info", "[watchdog] history sweeper stopped")
			return
		case <-ticker.C:
			sweepRestartHistory()
		}
	}
}

// isFlapping checks if a container has crashed too many times recently.
func isFlapping(containerID string) bool {
	restartHistoryMu.Lock()
	defer restartHistoryMu.Unlock()

	now := time.Now()
	cutoff := now.Add(-restartHistoryTTL)

	var recent []time.Time
	for _, t := range restartHistory[containerID] {
		if t.After(cutoff) {
			recent = append(recent, t)
		}
	}

	if len(recent) >= 5 {
		restartHistory[containerID] = recent
		return true
	}

	recent = append(recent, now)
	restartHistory[containerID] = recent
	return false
}

var (
	watchEvents = func(ctx context.Context, opts dockerevents.ListOptions) (<-chan dockerevents.Message, <-chan error) {
		return podman.Client.Events(ctx, opts)
	}
	watchSleep = time.Sleep
	// listContainersForResync is a var so tests can stub the resync sweep
	// instead of dialling the real Podman socket.
	listContainersForResync = func(ctx context.Context) ([]dockertypes.Container, error) {
		return podman.ContainerList(ctx, dockerctr.ListOptions{All: true})
	}
)

// resyncInterval bounds how long a death can go unnoticed when the event
// stream stalls or a death happens during a disconnect: the periodic
// list-and-compare sweep below restarts it within one interval
// regardless of what the stream is doing.
const resyncInterval = time.Minute

// restartBackoff paces the retries after a failed watchdog restart
// attempt. The first attempt is always inline; these pace the follow-ups.
var restartBackoff = []time.Duration{5 * time.Second, 15 * time.Second, 45 * time.Second}

// StartWatchdog runs the background event stream listener that detects and revives crashed containers.
func StartWatchdog(ctx context.Context) {
	shared.Log("info", "[watchdog] live event watchdog loop started")

	for {
		select {
		case <-ctx.Done():
			shared.Log("info", "[watchdog] watchdog stopped")
			return
		default:
		}

		filters := dockerfilters.NewArgs(
			dockerfilters.Arg("type", "container"),
			dockerfilters.Arg("event", "die"),
			dockerfilters.Arg("event", "health_status"),
		)

		msgCh, errCh := watchEvents(ctx, dockerevents.ListOptions{Filters: filters})

		// List-and-compare resync on every (re)connect: deaths that
		// happened while the stream was down produce no replay, so
		// without this they stay Exited forever. The ticker repeats the
		// sweep while connected, which also covers a stream that stalls
		// half-open (no error, no messages) - the select below stays
		// responsive to the ticker even then.
		resyncDeadContainers(ctx)
		ticker := time.NewTicker(resyncInterval)

		for {
			select {
			case <-ctx.Done():
				ticker.Stop()
				return

			case <-ticker.C:
				resyncDeadContainers(ctx)

			case err, ok := <-errCh:
				if !ok || err == nil {
					shared.Log("warn", "[watchdog] event stream closed, reconnecting in 5s...")
					watchSleep(5 * time.Second)
					ticker.Stop()
					goto reconnect
				}
				shared.Log("warn", fmt.Sprintf("[watchdog] event stream error: %v, reconnecting in 5s...", err))
				watchSleep(5 * time.Second)
				ticker.Stop()
				goto reconnect

			case msg, ok := <-msgCh:
				if !ok {
					ticker.Stop()
					goto reconnect
				}
				action := string(msg.Action)
				if action == "" {
					action = msg.Status
				}
				if strings.Contains(action, "health_status") {
					handleHealthStatusEvent(ctx, msg)
				} else {
					handleDieEvent(ctx, msg)
				}
			}
		}

	reconnect:
		watchSleep(2 * time.Second)
	}
}

// shortID truncates a container ID for log output.
//
// The watchdog runs on its own goroutine, started with context.Background(), so
// middleware.Recoverer does not cover it: a panic here takes down the whole
// process. A die event's Actor.ID is engine-supplied and only guaranteed
// non-empty, so slicing it directly panics on any ID shorter than 12 chars.
func shortID(id string) string {
	if len(id) > 12 {
		return id[:12]
	}
	return id
}

func handleDieEvent(ctx context.Context, msg dockerevents.Message) {
	containerID := msg.Actor.ID
	if containerID == "" {
		return
	}

	projectID := compose.ComposeProjectLabel(msg.Actor.Attributes)
	if projectID == "" {
		return
	}
	service := compose.ComposeServiceLabel(msg.Actor.Attributes)

	// Don't auto-restart if the stack was intentionally stopped by the user, if
	// this individual service was, or if the stack is currently being torn down
	// (reaper / stack delete / container delete).
	if !ShouldAutoRestart(projectID, service) {
		return
	}

	restartCrashedContainer(ctx, containerID, projectID, service)
}

// restartCrashedContainer inspects one container and starts it again when
// its death looks like a crash. Shared by the die-event path and the
// resync sweep, which discovers the same deaths by listing instead of
// events. The decision chain (clean exit / SIGTERM / restart-policy /
// flap suppression) lives here exactly once.
func restartCrashedContainer(ctx context.Context, containerID, projectID, service string) {
	inspectCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	info, err := podman.ContainerInspect(inspectCtx, containerID)
	cancel()
	if err != nil {
		return
	}

	if info.State != nil && info.State.ExitCode == 0 && !info.State.OOMKilled {
		return
	}

	exitCode := 0
	if info.State != nil {
		exitCode = info.State.ExitCode
	}

	// Exit 143 (SIGTERM) means the container was gracefully stopped, not crashed.
	// This happens during intentional teardowns (compose down, podman stop) and
	// should not be treated as an unexpected death.
	if exitCode == 143 {
		return
	}

	policy := ""
	if info.HostConfig != nil {
		policy = string(info.HostConfig.RestartPolicy.Name)
	}

	// Stacks with no restart policy or explicitly set to 'no' are not auto-restarted
	if policy == "no" {
		return
	}

	// This suppresses only the watchdog's own restart. A container carrying
	// `restart: unless-stopped` is restarted by Podman regardless of what
	// happens here, so the flap window cannot actually be closed by this check.
	if isFlapping(containerID) {
		shared.Log("warn", fmt.Sprintf("[watchdog] container %s (project %s) crashed repeatedly (5+ times in 60s). Suppressing watchdog-initiated restart; its own restart policy still applies.", shortID(containerID), projectID))
		return
	}

	shared.Log("warn", fmt.Sprintf("[watchdog] container %s (project %s, service %s) died unexpectedly (exit %d). Auto-restarting...",
		shortID(containerID), projectID, service, exitCode))

	// Deliberately restart the single container rather than the project.
	//
	// The watchdog's job is crash recovery, not reconciliation: ContainerStart
	// re-runs the exact same container spec, so it does not re-pull, re-create,
	// or disturb the project's healthy services. `compose up -d` would converge
	// the project correctly but churns every service on each crash and can
	// cascade, which is the wrong trade for a container that merely died.
	//
	// The known gap is dependency ordering: if the dead service is a database
	// the app depends on, the app stays running against a downed dependency
	// until it exits on its own and `restart: unless-stopped` reorders the
	// stack. Accepted deliberately — see issue #96. Compose reordering on every
	// crash is the more expensive failure.
	startCtx, startCancel := context.WithTimeout(context.Background(), podman.DefaultCallTimeout)
	startErr := podman.ContainerStart(startCtx, containerID, dockerctr.StartOptions{})
	startCancel()

	if startErr != nil {
		shared.Log("error", fmt.Sprintf("[watchdog] failed to restart container %s: %v (retrying in background)", shortID(containerID), startErr))
		go retryContainerStart(ctx, containerID, projectID, service)
	} else {
		shared.Log("info", fmt.Sprintf("[watchdog] container %s restarted successfully", shortID(containerID)))
	}
}

// retryContainerStart re-attempts a failed watchdog start with backoff.
// The first attempt is inline (in restartCrashedContainer); retries run
// off the event loop so a slow Podman cannot stall event processing.
// Each attempt re-checks desired state, so a service stopped or a stack
// torn down mid-backoff is not revived, and stops as soon as the
// container is running again (e.g. revived by its own restart policy).
func retryContainerStart(ctx context.Context, containerID, projectID, service string) {
	for _, backoff := range restartBackoff {
		watchSleep(backoff)
		if !ShouldAutoRestart(projectID, service) {
			return
		}
		inspectCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		info, err := podman.ContainerInspect(inspectCtx, containerID)
		cancel()
		if err != nil {
			continue
		}
		if info.State != nil && info.State.Running {
			return
		}
		startCtx, startCancel := context.WithTimeout(ctx, podman.DefaultCallTimeout)
		startErr := podman.ContainerStart(startCtx, containerID, dockerctr.StartOptions{})
		startCancel()
		if startErr == nil {
			shared.Log("info", fmt.Sprintf("[watchdog] container %s restarted on retry", shortID(containerID)))
			return
		}
		shared.Log("warn", fmt.Sprintf("[watchdog] retry start for container %s failed: %v", shortID(containerID), startErr))
	}
	shared.Log("error", fmt.Sprintf("[watchdog] container %s still down after retries (project %s, service %s)", shortID(containerID), projectID, service))
}

// resyncCandidate is the minimal per-container view the resync sweep
// decides on.
type resyncCandidate struct {
	id      string
	project string
	service string
	state   string
}

// deadContainersToResync selects Exited containers the watchdog may
// restart. The predicate carries the stack/service desired-state rules
// (ShouldAutoRestart in production), so intentionally stopped services
// and stacks being torn down are excluded here; the crash-vs-clean-exit
// decision still happens per container in restartCrashedContainer.
func deadContainersToResync(cands []resyncCandidate, shouldRestart func(project, service string) bool) []resyncCandidate {
	var out []resyncCandidate
	for _, c := range cands {
		if c.state != "exited" || c.id == "" || c.project == "" {
			continue
		}
		if !shouldRestart(c.project, c.service) {
			continue
		}
		out = append(out, c)
	}
	return out
}

// resyncDeadContainers lists all containers and restarts those found
// Exited unexpectedly. Runs on every watchdog (re)connect and then
// periodically, covering deaths missed during a stream disconnect and
// a silently stalled stream.
func resyncDeadContainers(ctx context.Context) {
	listCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	containers, err := listContainersForResync(listCtx)
	cancel()
	if err != nil {
		shared.Log("warn", fmt.Sprintf("[watchdog] resync list failed: %v", err))
		return
	}
	cands := make([]resyncCandidate, 0, len(containers))
	for _, c := range containers {
		cands = append(cands, resyncCandidate{
			id:      c.ID,
			project: compose.ComposeProjectLabel(c.Labels),
			service: compose.ComposeServiceLabel(c.Labels),
			state:   c.State,
		})
	}
	targets := deadContainersToResync(cands, ShouldAutoRestart)
	if len(targets) > 0 {
		shared.Log("warn", fmt.Sprintf("[watchdog] resync found %d exited container(s) to restart", len(targets)))
	}
	for _, tc := range targets {
		restartCrashedContainer(ctx, tc.id, tc.project, tc.service)
	}
}

func handleHealthStatusEvent(ctx context.Context, msg dockerevents.Message) {
	containerID := msg.Actor.ID
	if containerID == "" {
		return
	}
	healthStatus := msg.Actor.Attributes["health_status"]
	if healthStatus != "unhealthy" {
		return
	}

	projectID := compose.ComposeProjectLabel(msg.Actor.Attributes)
	if projectID == "" {
		return
	}
	service := compose.ComposeServiceLabel(msg.Actor.Attributes)
	if !ShouldAutoRestart(projectID, service) {
		return
	}

	if isFlapping(containerID) {
		shared.Log("warn", fmt.Sprintf("[watchdog] container %s (project %s) is unhealthy repeatedly. Suppressing watchdog-initiated restart.", shortID(containerID), projectID))
		return
	}

	shared.Log("warn", fmt.Sprintf("[watchdog] container %s (project %s, service %s) became unhealthy. Restarting...", shortID(containerID), projectID, service))
	restartCtx, cancel := context.WithTimeout(context.Background(), podman.DefaultCallTimeout)
	err := podman.ContainerRestart(restartCtx, containerID, dockerctr.StopOptions{})
	cancel()
	if err != nil {
		shared.Log("error", fmt.Sprintf("[watchdog] failed to restart unhealthy container %s: %v (retrying in background)", shortID(containerID), err))
		go retryHealthRestart(ctx, containerID, projectID, service)
	} else {
		shared.Log("info", fmt.Sprintf("[watchdog] unhealthy container %s restarted successfully", shortID(containerID)))
	}
}

// retryHealthRestart re-attempts recovery of an unhealthy container
// whose first restart failed. A restart cancelled mid-stop can leave
// the container exited rather than running-unhealthy, so each attempt
// inspects first and picks start vs restart accordingly. Stops when
// the container is running and no longer unhealthy, or when desired
// state changed under it (stopped service / stack teardown).
func retryHealthRestart(ctx context.Context, containerID, projectID, service string) {
	for _, backoff := range restartBackoff {
		watchSleep(backoff)
		if !ShouldAutoRestart(projectID, service) {
			return
		}
		inspectCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		info, err := podman.ContainerInspect(inspectCtx, containerID)
		cancel()
		if err != nil || info.State == nil {
			continue
		}
		health := ""
		if info.State.Health != nil {
			health = info.State.Health.Status
		}
		if info.State.Running && health != "unhealthy" {
			return
		}
		callCtx, callCancel := context.WithTimeout(ctx, podman.DefaultCallTimeout)
		var callErr error
		if info.State.Running {
			callErr = podman.ContainerRestart(callCtx, containerID, dockerctr.StopOptions{})
		} else {
			callErr = podman.ContainerStart(callCtx, containerID, dockerctr.StartOptions{})
		}
		callCancel()
		if callErr == nil {
			shared.Log("info", fmt.Sprintf("[watchdog] unhealthy container %s recovered on retry", shortID(containerID)))
			return
		}
		shared.Log("warn", fmt.Sprintf("[watchdog] retry for unhealthy container %s failed: %v", shortID(containerID), callErr))
	}
	shared.Log("error", fmt.Sprintf("[watchdog] unhealthy container %s still unhealthy/down after retries (project %s, service %s)", shortID(containerID), projectID, service))
}
