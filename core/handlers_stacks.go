package main

import (
	"context"
	"core/apps"
	"core/compose"
	"core/podman"
	"core/shared"
	"core/supervisor"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"

	dockerctr "github.com/docker/docker/api/types/container"
	"github.com/go-chi/chi/v5"
)

// ─── Stable response ordering ────────────────────────────────────────────────
// The stack response is assembled from Go maps, whose iteration order Go
// randomises on every pass. The stack view polls this endpoint every 8s, so
// leaving the slices unsorted made rows visibly reshuffle on each refresh.
// These helpers impose a total order on the response so repeated polls of an
// unchanged stack return byte-identical slices.

// mapUint16 reads a uint16 field from a response fragment, tolerating a missing
// or mistyped value.
func mapUint16(m map[string]interface{}, key string) uint16 {
	if v, ok := m[key].(uint16); ok {
		return v
	}
	return 0
}

// mapString reads a string field from a response fragment, tolerating a missing
// or mistyped value.
func mapString(m map[string]interface{}, key string) string {
	if v, ok := m[key].(string); ok {
		return v
	}
	return ""
}

// sortPublishedPorts orders ports by host port, then container port, then
// service, then protocol. Ports are compared numerically, not as the composite
// map key strings, so 9000 sorts after 8080 rather than before it.
func sortPublishedPorts(ports []map[string]interface{}) {
	sort.SliceStable(ports, func(i, j int) bool {
		a, b := ports[i], ports[j]
		if ha, hb := mapUint16(a, "hostPort"), mapUint16(b, "hostPort"); ha != hb {
			return ha < hb
		}
		if ca, cb := mapUint16(a, "containerPort"), mapUint16(b, "containerPort"); ca != cb {
			return ca < cb
		}
		if sa, sb := mapString(a, "service"), mapString(b, "service"); sa != sb {
			return sa < sb
		}
		return mapString(a, "protocol") < mapString(b, "protocol")
	})
}

// sortMounts orders mounts by container destination, then source.
func sortMounts(mounts []map[string]interface{}) {
	sort.SliceStable(mounts, func(i, j int) bool {
		a, b := mounts[i], mounts[j]
		if da, db := mapString(a, "destination"), mapString(b, "destination"); da != db {
			return da < db
		}
		return mapString(a, "source") < mapString(b, "source")
	})
}

// sortServices orders a stack's services by compose service name, then container
// name. The pre-sort order came from ContainerList, which makes no ordering
// guarantee.
func sortServices(services []map[string]interface{}) {
	sort.SliceStable(services, func(i, j int) bool {
		a, b := services[i], services[j]
		if sa, sb := mapString(a, "composeService"), mapString(b, "composeService"); sa != sb {
			return sa < sb
		}
		return mapString(a, "name") < mapString(b, "name")
	})
}

func handleStackDetail(w http.ResponseWriter, r *http.Request) {
	projectID := chi.URLParam(r, "projectId")
	all, err := podman.ContainerList(podman.WithCtx(r.Context()), dockerctr.ListOptions{All: true})
	if err != nil {
		jsonErr(w, 500, "PODMAN_ERROR", err.Error())
		return
	}
	var pcs []dockerctr.Summary
	for _, c := range all {
		if compose.ComposeProjectLabel(c.Labels) == projectID {
			pcs = append(pcs, c)
		}
	}
	if len(pcs) == 0 {
		jsonErr(w, 404, "STACK_NOT_FOUND", "Stack not found or no containers")
		return
	}

	baseID := getBaseAppID(projectID)
	entry := apps.GetCatalogIndex()[baseID]

	// Catalog display metadata (x-yantr.ports) indexed by container port.
	// Prefer the entry whose service matches the running compose service so
	// multi-service apps keep their service dimension.
	type portMeta struct {
		label, displayProtocol, service string
		show                            bool
	}
	byPort := map[uint16][]apps.PortInfo{}
	if entry != nil {
		for _, pi := range entry.Ports {
			if pi.Port >= 1 && pi.Port <= 65535 {
				byPort[uint16(pi.Port)] = append(byPort[uint16(pi.Port)], pi)
			}
		}
	}
	lookupMeta := func(privatePort uint16, composeService string) portMeta {
		cands := byPort[privatePort]
		if len(cands) == 0 {
			return portMeta{}
		}
		for _, c := range cands {
			if c.Service != "" && c.Service == composeService {
				return portMeta{label: c.Label, displayProtocol: c.Protocol, service: c.Service, show: c.Show}
			}
		}
		// No service-specific match — use the first entry for this port.
		return portMeta{label: cands[0].Label, displayProtocol: cands[0].Protocol, service: cands[0].Service, show: cands[0].Show}
	}
	// A service counts as primary when it owns any catalogued port, work ports
	// included: a work port is still the reason the service is the app's
	// front-facing container (the torrent peer port belongs to the same
	// service as the web UI).
	primaryServices := map[string]bool{}
	if entry != nil {
		for _, pi := range entry.Ports {
			if pi.Service != "" {
				primaryServices[pi.Service] = true
			}
		}
	}

	portMap := map[string]map[string]interface{}{}
	for _, c := range pcs {
		composeService := compose.ComposeServiceLabel(c.Labels)
		if composeService == "" {
			composeService = strings.TrimPrefix(c.Names[0], "/")
		}
		for _, p := range c.Ports {
			if p.PublicPort == 0 {
				continue
			}
			meta := lookupMeta(p.PrivatePort, composeService)
			svc := meta.service
			if svc == "" {
				svc = shared.Coalesce(composeService, strings.TrimPrefix(c.Names[0], "/"), "unknown")
			}
			key := fmt.Sprintf("%d:%d:%s:%s", p.PublicPort, p.PrivatePort, p.Type, svc)
			if _, ok := portMap[key]; !ok {
				portMap[key] = map[string]interface{}{
					"hostPort": p.PublicPort, "containerPort": p.PrivatePort,
					"protocol": p.Type, "service": svc,
					"label": meta.label, "displayProtocol": meta.displayProtocol,
					"show": meta.show,
				}
			}
		}
	}
	pPorts := make([]map[string]interface{}, 0, len(portMap))
	for _, p := range portMap {
		pPorts = append(pPorts, p)
	}
	sortPublishedPorts(pPorts)

	var services []map[string]interface{}
	for _, c := range pcs {
		lbl := parseAppLabels(c.Labels)
		info, err := podman.ContainerInspect(podman.WithCtx(r.Context()), c.ID)
		if err != nil {
			continue
		}
		mountMap := map[string]map[string]interface{}{}
		for _, m := range c.Mounts {
			if _, ok := mountMap[m.Destination]; !ok {
				mountMap[m.Destination] = map[string]interface{}{
					"type": m.Type, "source": m.Source, "destination": m.Destination, "mode": m.Mode, "name": m.Name,
				}
			}
		}
		mounts := make([]map[string]interface{}, 0, len(mountMap))
		for _, m := range mountMap {
			mounts = append(mounts, m)
		}
		sortMounts(mounts)
		var networks []map[string]interface{}
		for netName, nc := range info.NetworkSettings.Networks {
			if nc.IPAddress == "" {
				continue
			}
			networks = append(networks, map[string]interface{}{
				"name": netName, "ipAddress": nc.IPAddress, "gateway": nc.Gateway, "aliases": nc.Aliases,
			})
		}
		name := ""
		if len(c.Names) > 0 {
			name = strings.TrimPrefix(c.Names[0], "/")
		}
		composeService := compose.ComposeServiceLabel(c.Labels)
		// Primary = service that owns a display port in x-yantr.ports.
		// Falls back to managed-stack membership when catalog has no ports.
		isPrimary := primaryServices[composeService]
		if entry != nil && len(entry.Ports) == 0 {
			isPrimary = lbl.App != ""
		}
		var health map[string]interface{}
		if info.State != nil && info.State.Health != nil {
			h := info.State.Health
			health = map[string]interface{}{
				"status":        h.Status,
				"failingStreak": h.FailingStreak,
			}
		}
		services = append(services, map[string]interface{}{
			"id": c.ID, "name": name, "composeService": composeService,
			"image": c.Image, "state": c.State, "status": c.Status, "created": c.Created,
			"rawPorts": c.Ports, "mounts": mounts, "networks": networks,
			"service":       shared.Coalesce(composeService, lbl.Service, name),
			"hasYantrLabel": isPrimary,
			"health":        health,
		})
	}
	sortServices(services)

	// Catalog identity for the stack's app. A stack page is an app page with a
	// runtime attached, so it answers the same questions the app page does:
	// whose app this is (developers) and which catalog entry it came from (id,
	// which the page's pre-filled issue report also needs to name the app).
	var appInfo interface{}
	if entry != nil {
		appInfo = map[string]interface{}{
			"id": entry.ID, "name": entry.Name, "logo": entry.Logo, "tags": entry.Tags,
			"ports": entry.Ports, "short_description": entry.ShortDescription,
			"website": entry.Website, "developers": entry.Developers,
		}
	}

	jsonResp(w, 200, map[string]interface{}{
		"success": true,
		"stack": map[string]interface{}{
			"projectId": projectID, "appId": baseID, "app": appInfo,
			"publishedPorts": pPorts, "services": services,
		},
	})
}

// handleStackEnv returns the stored environment for a project instance so the
// deploy form can prefill it when editing an existing install. Only the
// project .env file is returned — extra vars baked into the generated compose
// file are not recoverable here and must be re-entered.
func handleStackEnv(w http.ResponseWriter, r *http.Request) {
	projectID := chi.URLParam(r, "projectId")
	if projectID == "" {
		jsonErr(w, 400, "PROJECT_ID_REQUIRED", "projectId is required")
		return
	}
	baseID := getBaseAppID(projectID)
	if !validAppID.MatchString(baseID) {
		jsonErr(w, 400, "INVALID_PROJECT_ID", "Invalid project ID")
		return
	}

	// Only expose env for a project that is actually running.
	all, err := podman.ContainerList(podman.WithCtx(r.Context()), dockerctr.ListOptions{All: true})
	if err != nil {
		jsonErr(w, 500, "PODMAN_ERROR", err.Error())
		return
	}
	running := false
	for _, c := range all {
		if compose.ComposeProjectLabel(c.Labels) == projectID {
			running = true
			break
		}
	}
	if !running {
		jsonErr(w, 404, "STACK_NOT_FOUND", "Stack not found or no containers")
		return
	}

	appPath := filepath.Join(apps.GetAppsDir(), baseID)
	if _, statErr := os.Stat(filepath.Join(appPath, "compose.yml")); statErr != nil {
		jsonErr(w, 404, "APP_NOT_FOUND", "App not found")
		return
	}

	env, err := compose.LoadProjectEnv(appPath, projectID)
	if err != nil {
		jsonResp(w, 200, map[string]interface{}{
			"success": true, "projectId": projectID, "exists": false,
			"env": map[string]string{},
		})
		return
	}
	jsonResp(w, 200, map[string]interface{}{
		"success": true, "projectId": projectID, "exists": true, "env": env,
	})
}

// handleStackDrift reports whether the catalog compose file changed since the
// project was deployed. The Update button only refreshes images, so a drifted
// stack needs a redeploy to pick up the new definition.
func handleStackDrift(w http.ResponseWriter, r *http.Request) {
	projectID := chi.URLParam(r, "projectId")
	if projectID == "" {
		jsonErr(w, 400, "PROJECT_ID_REQUIRED", "projectId is required")
		return
	}
	baseID := getBaseAppID(projectID)
	if !validAppID.MatchString(baseID) {
		jsonErr(w, 400, "INVALID_PROJECT_ID", "Invalid project ID")
		return
	}

	// Only report drift for a project that is actually running.
	all, err := podman.ContainerList(podman.WithCtx(r.Context()), dockerctr.ListOptions{All: true})
	if err != nil {
		jsonErr(w, 500, "PODMAN_ERROR", err.Error())
		return
	}
	running := false
	for _, c := range all {
		if compose.ComposeProjectLabel(c.Labels) == projectID {
			running = true
			break
		}
	}
	if !running {
		jsonErr(w, 404, "STACK_NOT_FOUND", "Stack not found or no containers")
		return
	}

	appPath := filepath.Join(apps.GetAppsDir(), baseID)
	drifted, tracked, err := compose.CheckDrift(appPath, projectID)
	if err != nil {
		jsonErr(w, 404, "APP_NOT_FOUND", "App not found")
		return
	}
	jsonResp(w, 200, map[string]interface{}{
		"success": true, "projectId": projectID,
		"drifted": drifted, "tracked": tracked,
	})
}

// Podman stop/remove seams, following the handlers_shell.go pattern, so the
// removal-outcome logic below can be tested without a Podman socket.
var (
	containerStopFn    = podman.ContainerStop
	containerUnpauseFn = podman.ContainerUnpause
	containerRemoveFn  = podman.ContainerRemove
	containerListAllFn = func(ctx context.Context) ([]dockerctr.Summary, error) {
		return podman.ContainerList(ctx, dockerctr.ListOptions{All: true})
	}
)

// containerRemoveFailure is one container that survived a teardown attempt.
// Stage is "unpause" (paused and could not be resumed to stop it), "stop"
// (still running; remove not attempted) or "remove".
type containerRemoveFailure struct {
	ID    string `json:"id"`
	Stage string `json:"stage"`
	Error string `json:"error"`
}

// removeContainers stops (unless force) and removes every container,
// returning the IDs actually removed and one failure entry per survivor. It
// never reports success for a container Podman refused to remove — callers
// must gate compose-file/state cleanup on len(failures) == 0.
//
// Each container gets its own DefaultCallTimeout context: a teardown of N
// containers must not share one deadline that expires mid-loop and strands
// the rest. Callers pass an unbounded parent (context.Background()) — a
// delete the user initiated should finish even if their request went away.
func removeContainers(ctx context.Context, ctrs []dockerctr.Summary, force bool) (removed []string, failures []containerRemoveFailure) {
	removed = []string{}
	failures = []containerRemoveFailure{}
	for _, c := range ctrs {
		if failure := removeOneContainer(ctx, c, force); failure != nil {
			failures = append(failures, *failure)
			continue
		}
		removed = append(removed, c.ID)
	}
	return removed, failures
}

func removeOneContainer(ctx context.Context, c dockerctr.Summary, force bool) *containerRemoveFailure {
	opCtx, cancel := context.WithTimeout(ctx, podman.DefaultCallTimeout)
	defer cancel()

	state := c.State
	if state == "paused" {
		// Podman refuses to stop or (non-force) remove a paused
		// container; unpause first so it can be stopped. In force mode
		// a failed unpause still falls through to the force remove.
		if err := containerUnpauseFn(opCtx, c.ID); err != nil {
			if !force {
				return &containerRemoveFailure{ID: c.ID, Stage: "unpause", Error: err.Error()}
			}
		} else {
			state = "running"
		}
	}
	if !force && (state == "running" || state == "restarting" || state == "configuring") {
		if err := containerStopFn(opCtx, c.ID, dockerctr.StopOptions{}); err != nil {
			return &containerRemoveFailure{ID: c.ID, Stage: "stop", Error: err.Error()}
		}
	}
	if err := containerRemoveFn(opCtx, c.ID, dockerctr.RemoveOptions{Force: force}); err != nil {
		return &containerRemoveFailure{ID: c.ID, Stage: "remove", Error: err.Error()}
	}
	return nil
}

// listProjectContainers returns every container (any state) carrying the
// given compose project label, freshly listed.
func listProjectContainers(ctx context.Context, projectID string) ([]dockerctr.Summary, error) {
	all, err := containerListAllFn(ctx)
	if err != nil {
		return nil, err
	}
	var out []dockerctr.Summary
	for _, c := range all {
		if compose.ComposeProjectLabel(c.Labels) == projectID {
			out = append(out, c)
		}
	}
	return out, nil
}

// teardownRemainingProjectContainers is the verification step after a
// `compose down` that reported success: list the project again and remove
// whatever survived. Down exiting 0 without removing everything (provider
// quirks, a container created mid-teardown) previously retired the compose
// file and supervisor state anyway, orphaning the survivors as unmanaged
// containers no stack operation could reach. Returns the IDs the fallback
// removal deleted and one failure per survivor; an error means the project
// could not even be listed, which callers must treat as "not removed".
func teardownRemainingProjectContainers(ctx context.Context, projectID string) (removed []string, failures []containerRemoveFailure, err error) {
	remaining, err := listProjectContainers(ctx, projectID)
	if err != nil {
		return nil, nil, err
	}
	if len(remaining) == 0 {
		return []string{}, []containerRemoveFailure{}, nil
	}
	shared.Log("warn", fmt.Sprintf("[teardown] project %s: compose down succeeded but %d container(s) remain; removing directly", projectID, len(remaining)))
	removed, failures = removeContainers(ctx, remaining, false)
	return removed, failures, nil
}

func forgetContainerIDs(ids []string) {
	for _, id := range ids {
		supervisor.ForgetContainer(id)
	}
}

func handleStackDelete(w http.ResponseWriter, r *http.Request) {
	projectID := chi.URLParam(r, "projectId")

	all, err := podman.ContainerList(podman.WithCtx(r.Context()), dockerctr.ListOptions{All: true})
	if err != nil {
		jsonErr(w, 500, "PODMAN_ERROR", err.Error())
		return
	}

	var projectContainers []dockerctr.Summary
	for _, c := range all {
		if compose.ComposeProjectLabel(c.Labels) == projectID {
			projectContainers = append(projectContainers, c)
		}
	}

	if len(projectContainers) == 0 {
		jsonErr(w, 404, "STACK_NOT_FOUND", "No containers found for this stack")
		return
	}

	// Tell the watchdog to back off while we tear the stack down, so it
	// doesn't race us by restarting containers mid-removal.
	supervisor.MarkStackRemoving(projectID)
	defer supervisor.UnmarkStackRemoving(projectID)

	// Acquired before MarkStackRemoving so the watchdog also stays out of the
	// way of a teardown that is queued behind a deploy: without this, a pending
	// `down` has not set the flag yet and the watchdog can restart a container
	// the teardown is about to kill.
	release, locked := shared.TryLockProject(projectID)
	if !locked {
		jsonErr(w, 409, "PROJECT_BUSY",
			fmt.Sprintf("Another operation is already in progress for '%s'. Retry shortly.", projectID))
		return
	}
	defer release()

	baseID := getBaseAppID(projectID)
	appPath := filepath.Join(apps.GetAppsDir(), baseID)
	ref := compose.GetProjectComposeRef(appPath, projectID)

	if _, statErr := os.Stat(ref.ComposePath); statErr == nil {
		if cmdName, cmdArgs, err := getComposeCommand(); err == nil {
			env, _ := compose.GetComposeProcessEnv(appPath, projectID, podman.SocketPath, podman.HostSocket())
			args := append(cmdArgs, "-p", projectID, "-f", ref.ComposeFile, "down")
			shared.Log("info", fmt.Sprintf("[stack] removing: project=%s", projectID))
			job := globalJobs.Create("stack_delete", projectID, fmt.Sprintf("Delete stack %s", projectID))
			defer job.FailIfRunning(fmt.Errorf("stack delete interrupted before completion"))
			job.SetProgress(fmt.Sprintf("Removing stack %s...", projectID))
			downCtx, downCancel := context.WithTimeout(context.Background(), spawnTimeoutMedium)
			out, errStr, exitCode, err := spawnExecJob(downCtx, job, cmdName, args, env, appPath)
			downCancel()
			if exitCode == 0 {
				// Verify, don't trust: a down that exits 0 while leaving
				// containers behind must not retire the compose file and
				// state, or the survivors become unmanaged orphans.
				extraRemoved, failures, verifyErr := teardownRemainingProjectContainers(context.Background(), projectID)
				if verifyErr != nil || len(failures) > 0 {
					verifyMsg := fmt.Sprintf("compose down succeeded but project '%s' could not be fully removed", projectID)
					if verifyErr != nil {
						verifyMsg = fmt.Sprintf("%s: %v", verifyMsg, verifyErr)
					}
					job.Fail(fmt.Errorf("%s", verifyMsg), 1)
					shared.Log("error", fmt.Sprintf("[stack] %s (failures=%v)", verifyMsg, failures))
					jsonResp(w, http.StatusInternalServerError, map[string]interface{}{
						"success":          false,
						"code":             "STACK_REMOVE_FAILED",
						"message":          verifyMsg,
						"removedIds":       extraRemoved,
						"failedContainers": failures,
					})
					return
				}
				shared.Log("info", fmt.Sprintf("[stack] removed: project=%s", projectID))
				compose.DeleteProjectCompose(appPath, projectID)
				supervisor.RecordStackRemoved(projectID)
				forgetStackContainers(projectContainers)
				forgetContainerIDs(extraRemoved)
				job.Complete(map[string]interface{}{"success": true, "removed": true})
				jsonResp(w, 200, map[string]interface{}{
					"success": true,
					"jobId":   job.ID,
					"message": fmt.Sprintf("Stack '%s' removed successfully", projectID),
					"removed": true,
				})
				return
			}
			job.Fail(fmt.Errorf("compose down failed: %s", shared.Coalesce(errStr, out)), exitCode)
			shared.Log("error", fmt.Sprintf("[stack] compose down failed: project=%s exit=%d err=%v", projectID, exitCode, err))
			jsonErr(w, 500, "STACK_REMOVE_FAILED", fmt.Sprintf("podman compose down failed (exit %d)", exitCode))
			return
		}
	}

	// Fallback teardown (no rendered compose file, or no compose provider):
	// remove the containers directly, but only retire the compose file and
	// supervisor state once every container is verifiably gone. Reporting
	// success here previously deleted that state even when stops/removes had
	// silently failed, leaving live containers the UI claimed were removed.
	removedIDs, failures := removeContainers(context.Background(), projectContainers, false)
	for _, id := range removedIDs {
		supervisor.ForgetContainer(id)
	}
	if len(failures) > 0 {
		for _, f := range failures {
			shared.Log("error", fmt.Sprintf("[stack] fallback remove failed: project=%s container=%s stage=%s err=%s", projectID, f.ID, f.Stage, f.Error))
		}
		jsonResp(w, http.StatusInternalServerError, map[string]interface{}{
			"success":          false,
			"code":             "STACK_REMOVE_FAILED",
			"message":          fmt.Sprintf("Stack '%s' could not be fully removed", projectID),
			"error":            fmt.Sprintf("%d of %d container(s) could not be removed", len(failures), len(projectContainers)),
			"removedIds":       removedIDs,
			"failedContainers": failures,
		})
		return
	}

	compose.DeleteProjectCompose(appPath, projectID)
	supervisor.RecordStackRemoved(projectID)

	jsonResp(w, 200, map[string]interface{}{
		"success": true,
		"message": fmt.Sprintf("Stack '%s' removed successfully", projectID),
		"removed": true,
	})
}

// forgetStackContainers drops watchdog restart history for every container in a
// torn-down stack.
func forgetStackContainers(ctrs []dockerctr.Summary) {
	for _, c := range ctrs {
		supervisor.ForgetContainer(c.ID)
	}
}

func handleStackRestart(w http.ResponseWriter, r *http.Request) {
	projectID := chi.URLParam(r, "projectId")

	release, locked := shared.TryLockProject(projectID)
	if !locked {
		jsonErr(w, 409, "PROJECT_BUSY",
			fmt.Sprintf("Another operation is already in progress for '%s'. Retry shortly.", projectID))
		return
	}
	defer release()

	baseID := getBaseAppID(projectID)
	appPath := filepath.Join(apps.GetAppsDir(), baseID)
	ref := compose.GetProjectComposeRef(appPath, projectID)

	if _, statErr := os.Stat(ref.ComposePath); statErr != nil {
		jsonErr(w, 404, "STACK_NOT_FOUND", "Stack compose file not found")
		return
	}

	cmdName, cmdArgs, err := getComposeCommand()
	if err != nil {
		jsonErr(w, 500, "COMPOSE_NOT_FOUND", "podman compose command not found")
		return
	}

	env, _ := compose.GetComposeProcessEnv(appPath, projectID, podman.SocketPath, podman.HostSocket())
	args := append(cmdArgs, "-p", projectID, "-f", ref.ComposeFile, "restart")
	shared.Log("info", fmt.Sprintf("[stack] restarting: project=%s", projectID))
	job := globalJobs.Create("stack_restart", projectID, fmt.Sprintf("Restart stack %s", projectID))
	defer job.FailIfRunning(fmt.Errorf("stack restart interrupted before completion"))
	job.SetProgress(fmt.Sprintf("Restarting stack %s...", projectID))
	restartCtx, restartCancel := context.WithTimeout(context.Background(), spawnTimeoutMedium)
	out, errStr, exitCode, err := spawnExecJob(restartCtx, job, cmdName, args, env, appPath)
	restartCancel()

	if exitCode == 0 {
		shared.Log("info", fmt.Sprintf("[stack] restarted: project=%s", projectID))
		supervisor.RecordStackDeployed(projectID, baseID)
		job.Complete(map[string]interface{}{"success": true, "restarted": true})
		jsonResp(w, 200, map[string]interface{}{
			"success": true,
			"jobId":   job.ID,
			"message": fmt.Sprintf("Stack '%s' restarted successfully", projectID),
		})
		return
	}

	job.Fail(fmt.Errorf("compose restart failed: %s", shared.Coalesce(errStr, out)), exitCode)
	shared.Log("error", fmt.Sprintf("[stack] compose restart failed: project=%s exit=%d err=%v", projectID, exitCode, err))
	jsonErr(w, 500, "STACK_RESTART_FAILED", fmt.Sprintf("podman compose restart failed (exit %d)", exitCode))
}

// handleStackStop stops a stack's containers without removing them (compose stop).
// The intentional-stop mark is recorded so the watchdog does not revive services.
func handleStackStop(w http.ResponseWriter, r *http.Request) {
	projectID := chi.URLParam(r, "projectId")

	release, locked := shared.TryLockProject(projectID)
	if !locked {
		jsonErr(w, 409, "PROJECT_BUSY",
			fmt.Sprintf("Another operation is already in progress for '%s'. Retry shortly.", projectID))
		return
	}
	defer release()

	baseID := getBaseAppID(projectID)
	appPath := filepath.Join(apps.GetAppsDir(), baseID)
	ref := compose.GetProjectComposeRef(appPath, projectID)

	if _, statErr := os.Stat(ref.ComposePath); statErr != nil {
		jsonErr(w, 404, "STACK_NOT_FOUND", "Stack compose file not found")
		return
	}

	cmdName, cmdArgs, err := getComposeCommand()
	if err != nil {
		jsonErr(w, 500, "COMPOSE_NOT_FOUND", "podman compose command not found")
		return
	}

	env, _ := compose.GetComposeProcessEnv(appPath, projectID, podman.SocketPath, podman.HostSocket())
	args := append(cmdArgs, "-p", projectID, "-f", ref.ComposeFile, "stop")
	shared.Log("info", fmt.Sprintf("[stack] stopping: project=%s", projectID))
	job := globalJobs.Create("stack_stop", projectID, fmt.Sprintf("Stop stack %s", projectID))
	defer job.FailIfRunning(fmt.Errorf("stack stop interrupted before completion"))
	job.SetProgress(fmt.Sprintf("Stopping stack %s...", projectID))
	stopCtx, stopCancel := context.WithTimeout(context.Background(), spawnTimeoutMedium)
	out, errStr, exitCode, err := spawnExecJob(stopCtx, job, cmdName, args, env, appPath)
	stopCancel()

	if exitCode == 0 {
		// Whole-project intentional stop: disables watchdog revival + boot resuscitation.
		supervisor.RecordStackStopped(projectID)
		shared.Log("info", fmt.Sprintf("[stack] stopped: project=%s", projectID))
		job.Complete(map[string]interface{}{"success": true, "stopped": true})
		jsonResp(w, 200, map[string]interface{}{
			"success": true,
			"jobId":   job.ID,
			"message": fmt.Sprintf("Stack '%s' stopped successfully", projectID),
		})
		return
	}

	job.Fail(fmt.Errorf("compose stop failed: %s", shared.Coalesce(errStr, out)), exitCode)
	shared.Log("error", fmt.Sprintf("[stack] compose stop failed: project=%s exit=%d err=%v", projectID, exitCode, err))
	jsonErr(w, 500, "STACK_STOP_FAILED", fmt.Sprintf("podman compose stop failed (exit %d)", exitCode))
}

// handleStackStart starts a previously stopped stack (compose up -d),
// clearing any intentional-stop marks so the watchdog can revive crashed services.
// `up`, not `start`: start only acts on containers that already exist, so a
// stack whose containers were removed or never created (failed deploy) would
// "start" successfully while running nothing. Up recreates what is missing
// and starts what is merely Created.
func handleStackStart(w http.ResponseWriter, r *http.Request) {
	projectID := chi.URLParam(r, "projectId")

	release, locked := shared.TryLockProject(projectID)
	if !locked {
		jsonErr(w, 409, "PROJECT_BUSY",
			fmt.Sprintf("Another operation is already in progress for '%s'. Retry shortly.", projectID))
		return
	}
	defer release()

	baseID := getBaseAppID(projectID)
	appPath := filepath.Join(apps.GetAppsDir(), baseID)
	ref := compose.GetProjectComposeRef(appPath, projectID)

	if _, statErr := os.Stat(ref.ComposePath); statErr != nil {
		jsonErr(w, 404, "STACK_NOT_FOUND", "Stack compose file not found")
		return
	}

	cmdName, cmdArgs, err := getComposeCommand()
	if err != nil {
		jsonErr(w, 500, "COMPOSE_NOT_FOUND", "podman compose command not found")
		return
	}

	env, _ := compose.GetComposeProcessEnv(appPath, projectID, podman.SocketPath, podman.HostSocket())
	args := append(cmdArgs, "-p", projectID, "-f", ref.ComposeFile, "up", "-d")
	shared.Log("info", fmt.Sprintf("[stack] starting: project=%s", projectID))
	job := globalJobs.Create("stack_start", projectID, fmt.Sprintf("Start stack %s", projectID))
	defer job.FailIfRunning(fmt.Errorf("stack start interrupted before completion"))
	job.SetProgress(fmt.Sprintf("Starting stack %s...", projectID))
	startCtx, startCancel := context.WithTimeout(context.Background(), spawnTimeoutMedium)
	out, errStr, exitCode, err := spawnExecJob(startCtx, job, cmdName, args, env, appPath)
	startCancel()

	if exitCode == 0 {
		// Exit 0 from up -d does not guarantee every service started: a
		// service can be left Created when its dependency never became
		// healthy. Verify before recording desired state, or the stack
		// is marked running (watchdog armed, resuscitated at boot) while
		// a container sits Created forever.
		created, createdErr := createdStackServices(projectID)
		if createdErr != nil {
			job.Fail(fmt.Errorf("compose up succeeded but state verification failed: %v", createdErr), 1)
			shared.Log("error", fmt.Sprintf("[stack] start unverified: project=%s err=%v", projectID, createdErr))
			jsonErr(w, 500, "STACK_START_FAILED", "stack state could not be verified after start")
			return
		}
		if len(created) > 0 {
			job.Fail(fmt.Errorf("compose up succeeded but service(s) %s still Created", strings.Join(created, ", ")), 1)
			shared.Log("error", fmt.Sprintf("[stack] start left Created: project=%s services=%v", projectID, created))
			jsonErr(w, 500, "STACK_START_FAILED", fmt.Sprintf("service(s) %s were created but never started", strings.Join(created, ", ")))
			return
		}
		supervisor.RecordStackDeployed(projectID, baseID)
		shared.Log("info", fmt.Sprintf("[stack] started: project=%s", projectID))
		job.Complete(map[string]interface{}{"success": true, "started": true})
		jsonResp(w, 200, map[string]interface{}{
			"success": true,
			"jobId":   job.ID,
			"message": fmt.Sprintf("Stack '%s' started successfully", projectID),
		})
		return
	}

	job.Fail(fmt.Errorf("compose up failed: %s", shared.Coalesce(errStr, out)), exitCode)
	shared.Log("error", fmt.Sprintf("[stack] compose up failed: project=%s exit=%d err=%v", projectID, exitCode, err))
	jsonErr(w, 500, "STACK_START_FAILED", fmt.Sprintf("podman compose up failed (exit %d)", exitCode))
}
