package main

import (
	"context"
	"core/apps"
	"core/auth"
	"core/compose"
	"core/podman"
	"core/shared"
	"core/supervisor"
	"core/system"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	dockertypes "github.com/docker/docker/api/types"
	dockerctr "github.com/docker/docker/api/types/container"
	dockerevents "github.com/docker/docker/api/types/events"
	dockerfilters "github.com/docker/docker/api/types/filters"
)

func sweepExpiredContainers() {
	all, err := podman.ContainerList(podman.Background(), dockerctr.ListOptions{All: false})
	if err != nil {
		shared.Log("warn", "[reaper] failed to list containers: "+err.Error())
		return
	}

	now := time.Now().Unix()

	type projectMeta struct{ appID, project string }
	expiredProjects := map[string]projectMeta{}
	var standaloneIDs []string

	for _, c := range all {
		expireAtStr, ok := c.Labels["yantr.expireAt"]
		if !ok {
			continue
		}
		expireAt, err := strconv.ParseInt(expireAtStr, 10, 64)
		if err != nil || expireAt <= 0 || now < expireAt {
			continue // not expired yet
		}
		project := compose.ComposeProjectLabel(c.Labels)
		if project != "" {
			if _, seen := expiredProjects[project]; !seen {
				expiredProjects[project] = projectMeta{
					appID:   getBaseAppID(project),
					project: project,
				}
			}
		} else {
			standaloneIDs = append(standaloneIDs, c.ID)
		}
	}

	for projectID, meta := range expiredProjects {
		// The reaper is a single goroutine on a 1-minute ticker, so this must
		// never block: a project lock held by a 10-minute `compose down` would
		// stall reaping of every *other* project, silently. Skip and retry on
		// the next tick instead.
		release, locked := shared.TryLockProject(projectID)
		if !locked {
			shared.Log("info", fmt.Sprintf("[reaper] project %s busy, skipping this tick", projectID))
			continue
		}

		shared.Log("info", fmt.Sprintf("[reaper] removing expired stack: %s", projectID))
		// Tell the watchdog to back off so it doesn't restart containers
		// mid-teardown and race the compose down.
		supervisor.MarkStackRemoving(projectID)
		appPath := filepath.Join(apps.GetAppsDir(), meta.appID)
		ref := compose.GetProjectComposeRef(appPath, projectID)
		removed := false
		if _, statErr := os.Stat(ref.ComposePath); statErr == nil {
			if cmdName, cmdArgs, cmdErr := getComposeCommand(); cmdErr == nil {
				env, _ := compose.GetComposeProcessEnv(appPath, projectID, podman.SocketPath, podman.HostSocket())
				args := append(cmdArgs, "-p", projectID, "-f", ref.ComposeFile, "down")
				reaperCtx, reaperCancel := context.WithTimeout(context.Background(), spawnTimeoutMedium)
				_, _, exitCode, _ := spawnExec(reaperCtx, cmdName, args, env, appPath)
				reaperCancel()
				if exitCode == 0 {
					// Verify before retiring file/state: a down that exits
					// 0 while leaving containers behind must fall through
					// to the force-remove fallback below, not orphan them.
					remaining, listErr := listProjectContainers(context.Background(), projectID)
					if listErr == nil && len(remaining) == 0 {
						compose.DeleteProjectCompose(appPath, projectID)
						supervisor.RecordStackRemoved(projectID)
						shared.Log("info", fmt.Sprintf("[reaper] stack %s removed", projectID))
						removed = true
					} else if listErr != nil {
						shared.Log("warn", fmt.Sprintf("[reaper] down succeeded for %s but listing leftovers failed: %v — force-removing", projectID, listErr))
					} else {
						shared.Log("warn", fmt.Sprintf("[reaper] down succeeded for %s but %d container(s) remain — force-removing", projectID, len(remaining)))
					}
				}
			}
		}
		if !removed {
			shared.Log("warn", fmt.Sprintf("[reaper] compose down failed for %s — force-removing containers", projectID))
			// Only retire the project's compose file and supervisor state once
			// every container is verifiably gone. On any failure (including a
			// failed list) leave both in place: the next tick retries while
			// the containers still carry their expired label.
			stale, listErr := podman.ContainerList(podman.Background(), dockerctr.ListOptions{All: true})
			if listErr != nil {
				shared.Log("warn", fmt.Sprintf("[reaper] could not list containers for %s, will retry: %v", projectID, listErr))
			} else {
				matching := []dockerctr.Summary{}
				for _, c := range stale {
					if compose.ComposeProjectLabel(c.Labels) == projectID {
						matching = append(matching, c)
					}
				}
				if _, failures := removeContainers(context.Background(), matching, true); len(failures) > 0 {
					for _, f := range failures {
						shared.Log("warn", fmt.Sprintf("[reaper] force-remove failed for %s (%s): %s — will retry", f.ID, f.Stage, f.Error))
					}
				} else {
					compose.DeleteProjectCompose(appPath, projectID)
					supervisor.RecordStackRemoved(projectID)
					shared.Log("info", fmt.Sprintf("[reaper] stack %s removed via force-remove fallback", projectID))
				}
			}
		}
		supervisor.UnmarkStackRemoving(projectID)
		release()
	}

	for _, id := range standaloneIDs {
		shared.Log("info", fmt.Sprintf("[reaper] removing expired standalone container: %s", id))
		// Errors are logged, not fatal to the sweep: a container that survives
		// its stop/remove still carries the expired label and is retried on
		// the next tick.
		if err := podman.ContainerStop(podman.Background(), id, dockerctr.StopOptions{}); err != nil {
			shared.Log("warn", fmt.Sprintf("[reaper] stop failed for expired container %s: %v", id, err))
		}
		if err := podman.ContainerRemove(podman.Background(), id, dockerctr.RemoveOptions{}); err != nil {
			shared.Log("warn", fmt.Sprintf("[reaper] remove failed for expired container %s: %v", id, err))
		}
	}
}

func handleHealth(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()

	podmanStatus := map[string]interface{}{"reachable": false}
	status := "degraded"
	if _, err := podman.Client.Ping(ctx); err == nil {
		podmanStatus["reachable"] = true
		status = "ok"
		if v, err := podman.Client.ServerVersion(ctx); err == nil {
			podmanStatus["apiVersion"] = v.APIVersion
			podmanStatus["version"] = v.Version
			podmanStatus["osArch"] = v.Os + "/" + v.Arch
		}
	} else {
		podmanStatus["error"] = err.Error()
	}

	composeName, _, composeErr := getComposeCommand()
	if composeErr == nil {
		podmanStatus["compose"] = composeName
	} else {
		podmanStatus["composeError"] = composeErr.Error()
	}
	podmanStatus["socket"] = podman.SocketPath

	jsonResp(w, 200, map[string]interface{}{
		"success":   status == "ok",
		"status":    status,
		"timestamp": time.Now().UTC().Format(time.RFC3339),
		"version":   version,
		"podman":    podmanStatus,
	})
}

func handleVersion(w http.ResponseWriter, r *http.Request) {
	jsonResp(w, 200, map[string]interface{}{"success": true, "version": version})
}

func handleSetupStatus(w http.ResponseWriter, r *http.Request) {
	cfg, _ := auth.LoadAuthConfig(false)
	jsonResp(w, 200, map[string]interface{}{"success": true, "configured": cfg != nil})
}

func handleSetupAdmin(w http.ResponseWriter, r *http.Request) {
	var body struct {
		PublicKeyHex string `json:"publicKeyHex"`
	}
	if !parseJSON(w, r, &body) {
		return
	}
	_, err := auth.SaveAuthConfig(body.PublicKeyHex)
	if err != nil {
		if errors.Is(err, auth.ErrAlreadyConfigured) {
			jsonErr(w, 409, "SETUP_ALREADY_CONFIGURED", "Yantr is already configured")
			return
		}
		jsonErr(w, 400, "INVALID_SETUP_ADMIN_REQUEST", err.Error())
		return
	}
	jsonResp(w, 201, map[string]interface{}{"success": true, "configured": true})
}

func handleLogin(w http.ResponseWriter, r *http.Request) {
	cfg, _ := auth.LoadAuthConfig(false)
	if cfg == nil {
		jsonErr(w, 409, "SETUP_REQUIRED", "Setup required")
		return
	}
	token := auth.ExtractBearerToken(r.Header.Get("Authorization"))
	err := auth.VerifyToken(token, cfg)
	if err != nil {
		jsonErr(w, 401, "UNAUTHORIZED", "Unauthorized")
		return
	}
	jsonResp(w, 200, map[string]interface{}{
		"success": true, "authenticated": true,
	})
}

func handleLogs(w http.ResponseWriter, r *http.Request) {
	limit := shared.MaxLogs
	if n, err := strconv.Atoi(r.URL.Query().Get("limit")); err == nil && n > 0 {
		limit = n
	}
	level := r.URL.Query().Get("level")
	logs := shared.GetLogs(level, limit)
	jsonResp(w, 200, map[string]interface{}{
		"success": true, "count": len(logs), "maxLogs": shared.MaxLogs, "logs": logs,
	})
}

func systemInfoCores(ncpu int) int {
	if ncpu > 0 {
		return ncpu
	}
	return system.HostSnapshot().CPU.Count
}

func handleSystemInfo(w http.ResponseWriter, r *http.Request) {
	info, err := podman.Info(podman.WithCtx(r.Context()))
	if err != nil {
		jsonErr(w, 500, "SYSTEM_INFO_FETCH_FAILED", err.Error())
		return
	}
	podmanMap := map[string]interface{}{
		"version": info.ServerVersion,
		"containers": map[string]interface{}{
			"total": info.Containers, "running": info.ContainersRunning,
			"paused": info.ContainersPaused, "stopped": info.ContainersStopped,
		},
		"images": info.Images,
	}
	jsonResp(w, 200, map[string]interface{}{
		"success": true,
		"info": map[string]interface{}{
			"cpu":     map[string]interface{}{"cores": systemInfoCores(info.NCPU)},
			"memory":  map[string]interface{}{"total": info.MemTotal},
			"storage": map[string]interface{}{"driver": info.Driver},
			"podman":  podmanMap,
			"os": map[string]interface{}{
				"type": info.OSType, "name": info.OperatingSystem,
				"arch": info.Architecture, "kernel": info.KernelVersion,
			},
			"name": info.Name,
		},
	})
}

func handleSystemMetrics(w http.ResponseWriter, r *http.Request) {
	jsonResp(w, 200, map[string]interface{}{
		"success": true,
		"metrics": system.HostSnapshot(),
	})
}

func handleSystemPrune(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Images  bool `json:"images"`
		Volumes bool `json:"volumes"`
	}
	if !parseJSON(w, r, &body) {
		return
	}
	if !body.Images && !body.Volumes {
		jsonErr(w, 400, "PRUNE_TARGET_REQUIRED", "At least one prune target must be selected")
		return
	}
	results := map[string]interface{}{
		"images":  map[string]interface{}{"count": 0, "spaceReclaimed": 0},
		"volumes": map[string]interface{}{"count": 0, "spaceReclaimed": 0},
	}
	if body.Images {
		// dangling=true: only remove untagged layers, not ALL unused images.
		// This is the safe default — avoids deleting images for stopped containers.
		filters := dockerfilters.NewArgs()
		filters.Add("dangling", "true")
		if pruned, err := podman.ImagesPrune(podman.WithCtx(r.Context()), filters); err == nil {
			shared.Log("info", fmt.Sprintf("[prune] images: removed=%d reclaimed=%d bytes", len(pruned.ImagesDeleted), pruned.SpaceReclaimed))
			results["images"] = map[string]interface{}{
				"count": len(pruned.ImagesDeleted), "spaceReclaimed": pruned.SpaceReclaimed,
			}
		} else {
			shared.Log("warn", "[prune] images failed: "+err.Error())
		}
	}
	if body.Volumes {
		if pruned, err := podman.VolumesPrune(podman.WithCtx(r.Context()), dockerfilters.NewArgs()); err == nil {
			shared.Log("info", fmt.Sprintf("[prune] volumes: removed=%d reclaimed=%d bytes", len(pruned.VolumesDeleted), pruned.SpaceReclaimed))
			results["volumes"] = map[string]interface{}{
				"count": len(pruned.VolumesDeleted), "spaceReclaimed": pruned.SpaceReclaimed,
			}
		} else {
			shared.Log("warn", "[prune] volumes failed: "+err.Error())
		}
	}
	jsonResp(w, 200, map[string]interface{}{"success": true, "results": results})
}

func handlePortsUsed(w http.ResponseWriter, r *http.Request) {
	ctrs, err := podman.ContainerList(podman.WithCtx(r.Context()), dockerctr.ListOptions{})
	if err != nil {
		jsonErr(w, 500, "USED_PORTS_FETCH_FAILED", err.Error())
		return
	}
	portSet := map[int]bool{}
	for _, c := range ctrs {
		for _, p := range c.Ports {
			if p.PublicPort > 0 {
				portSet[int(p.PublicPort)] = true
			}
		}
	}
	ports := make([]int, 0, len(portSet))
	for p := range portSet {
		ports = append(ports, p)
	}
	jsonResp(w, 200, map[string]interface{}{"success": true, "count": len(ports), "ports": ports})
}

func handlePortsSuggest(w http.ResponseWriter, r *http.Request) {
	var body struct {
		AppID string `json:"appId"`
		Ports []struct {
			IsNamed bool `json:"isNamed"`
		} `json:"ports"`
	}
	if !parseJSON(w, r, &body) {
		return
	}
	ctrs, err := podman.ContainerList(podman.WithCtx(r.Context()), dockerctr.ListOptions{})
	if err != nil {
		jsonErr(w, 500, "CONTAINER_LIST_FAILED", err.Error())
		return
	}
	used := map[int]bool{}
	for _, c := range ctrs {
		for _, p := range c.Ports {
			if p.PublicPort > 0 {
				used[int(p.PublicPort)] = true
			}
		}
	}
	cur := 5255
	type sug struct {
		IsNamed       bool `json:"isNamed"`
		SuggestedPort int  `json:"suggestedPort"`
		IsOriginal    bool `json:"isOriginal"`
	}
	var suggestions []sug
	for _, p := range body.Ports {
		if !p.IsNamed {
			suggestions = append(suggestions, sug{IsNamed: false, IsOriginal: true})
			continue
		}
		for used[cur] {
			cur++
		}
		suggestions = append(suggestions, sug{IsNamed: true, SuggestedPort: cur, IsOriginal: false})
		used[cur] = true
		cur++
	}
	if suggestions == nil {
		suggestions = []sug{}
	}
	jsonResp(w, 200, map[string]interface{}{"success": true, "appId": body.AppID, "suggestions": suggestions})
}

func handleNetworkIdentity(w http.ResponseWriter, r *http.Request) {
	force := r.URL.Query().Get("force") == "true"
	identity, err := system.GetPublicIPIdentityCached(force)
	if err != nil {
		jsonErr(w, 500, "IDENTITY_FETCH_FAILED", err.Error())
		return
	}
	jsonResp(w, 200, map[string]interface{}{"success": true, "identity": identity})
}

func handleGitHubStats(w http.ResponseWriter, r *http.Request) {
	force := r.URL.Query().Get("force") == "true"
	stats, err := system.GetRepoStatsCached(force)
	if err != nil {
		jsonErr(w, 500, "GITHUB_FETCH_FAILED", err.Error())
		return
	}
	jsonResp(w, 200, map[string]interface{}{"success": true, "stats": stats})
}

// normalizeContainerIDs trims and deduplicates requested container IDs,
// preserving first-seen order. Blank entries are dropped: an empty string
// must never be treated as a match (see resolveAutoupdateProjects).
func normalizeContainerIDs(requested []string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, id := range requested {
		id = strings.TrimSpace(id)
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, id)
	}
	return out
}

// resolveAutoupdateProjects maps requested container IDs to the Compose
// projects they belong to. Matching is exact only: the sole caller
// (StackView) always sends full IDs from the containers list, and Podman
// returns full IDs, so a prefix fallback serves no caller — and a blank ID
// prefix-matching every container turned {"containerIds":[""]} into
// "update every stack". Only Compose-project containers are updatable;
// standalone containers (e.g. the volume browser) have no project label and
// are rebuilt from scratch on their next Start anyway. Requested IDs that
// matched no container are returned as unmatched so the caller can say so
// instead of silently ignoring them.
func resolveAutoupdateProjects(ctrs []dockertypes.Container, requested []string) (projects map[string]bool, unmatched []string) {
	projects = map[string]bool{}
	unmatched = []string{}
	ids := normalizeContainerIDs(requested)
	idSet := map[string]bool{}
	for _, id := range ids {
		idSet[id] = true
	}
	matched := map[string]bool{}
	for _, c := range ctrs {
		if !idSet[c.ID] {
			continue
		}
		matched[c.ID] = true
		if project := compose.ComposeProjectLabel(c.Labels); project != "" {
			projects[project] = true
		}
	}
	for _, id := range ids {
		if !matched[id] {
			unmatched = append(unmatched, id)
		}
	}
	return projects, unmatched
}

// projectUpdateFailure is one project's failed auto-update attempt. Stage
// names the step that gave up: "locked", "compose-missing", "pull", or "up".
type projectUpdateFailure struct {
	Project string `json:"project"`
	Stage   string `json:"stage"`
	Error   string `json:"error"`
}

// autoupdateFailureSummary renders the one-line outcome reported on the job
// and in the HTTP error body when any project failed.
func autoupdateFailureSummary(updated, upToDate, recreated int, failures []projectUpdateFailure) string {
	parts := make([]string, 0, len(failures))
	for _, f := range failures {
		parts = append(parts, fmt.Sprintf("%s (%s)", f.Project, f.Stage))
	}
	return fmt.Sprintf("auto-update failed for %d project(s) [%s]; %d updated, %d already up to date, %d recreated",
		len(failures), strings.Join(parts, ", "), updated, upToDate, recreated)
}

func handleAutoupdateRun(w http.ResponseWriter, r *http.Request) {
	var body struct {
		ContainerIDs []string `json:"containerIds"`
	}
	if !parseJSON(w, r, &body) {
		return
	}
	if len(normalizeContainerIDs(body.ContainerIDs)) == 0 {
		jsonErr(w, http.StatusBadRequest, "INVALID_CONTAINER_IDS", "containerIds must contain at least one container ID")
		return
	}
	ctrs, err := podman.ContainerList(podman.WithCtx(r.Context()), dockerctr.ListOptions{})
	if err != nil {
		jsonErr(w, http.StatusInternalServerError, "CONTAINER_LIST_FAILED", err.Error())
		return
	}
	projectSet, unmatchedIDs := resolveAutoupdateProjects(ctrs, body.ContainerIDs)

	if len(projectSet) == 0 {
		jsonResp(w, http.StatusNotFound, map[string]interface{}{
			"success":      false,
			"code":         "CONTAINERS_NOT_RUNNING",
			"message":      "None of the provided container IDs are currently running",
			"error":        "None of the provided container IDs are currently running",
			"unmatchedIds": unmatchedIDs,
		})
		return
	}

	// Fail fast when no compose provider exists, before creating a job that
	// would only record per-project failures for the same root cause.
	cmdName, cmdArgs, cmdErr := getComposeCommand()
	if cmdErr != nil {
		jsonErr(w, http.StatusInternalServerError, "COMPOSE_NOT_FOUND", cmdErr.Error())
		return
	}

	var allStdout, allStderr strings.Builder
	updatedCount := 0
	upToDateCount := 0
	recreatedCount := 0
	failures := []projectUpdateFailure{}

	job := globalJobs.Create("autoupdate", "system", "Auto-update containers")
	defer job.FailIfRunning(fmt.Errorf("auto-update interrupted before completion"))
	job.SetProgress("Checking for updates...")

	sortedProjects := make([]string, 0, len(projectSet))
	for projectID := range projectSet {
		sortedProjects = append(sortedProjects, projectID)
	}
	sort.Strings(sortedProjects)
	for _, projectID := range sortedProjects {

		// Per project, inside the loop: locking once around the whole loop would
		// let one slow project's 30-minute `up -d` block every other project in
		// the same request and hold the job open for all of them.
		release, locked := shared.TryLockProject(projectID)
		if !locked {
			shared.Log("warn", fmt.Sprintf("[update] skipping %s: another operation in progress", projectID))
			allStderr.WriteString(fmt.Sprintf("[update] skipped %s: another operation is already in progress\n", projectID))
			failures = append(failures, projectUpdateFailure{Project: projectID, Stage: "locked", Error: "another operation is already in progress"})
			continue
		}

		baseID := getBaseAppID(projectID)

		appPath := filepath.Join(apps.GetAppsDir(), baseID)
		ref := compose.GetProjectComposeRef(appPath, projectID)

		if _, statErr := os.Stat(ref.ComposePath); statErr != nil {
			allStderr.WriteString(fmt.Sprintf("[update] compose.yml not found for %s\n", projectID))
			failures = append(failures, projectUpdateFailure{Project: projectID, Stage: "compose-missing", Error: fmt.Sprintf("compose.yml not found for %s", projectID)})
			release()
			continue
		}

		env, _ := compose.GetComposeProcessEnv(appPath, projectID, podman.SocketPath, podman.HostSocket())

		// Snapshot the stack's image IDs before the pull so we can tell whether
		// anything actually changed. Sniffing the pull output for phrases like
		// "downloaded newer image" only matches Docker Compose v2 wording —
		// podman-compose says "Copying blob"/"Writing manifest" instead, which
		// made every real update report as "already up to date".
		stackImages := stackImageRefs(ref.ComposePath)
		before, beforeErr := podman.LocalImageIDs(podman.Background())

		shared.Log("info", fmt.Sprintf("[update] pulling latest images for stack: %s", projectID))
		job.SetProgress(fmt.Sprintf("Pulling images for %s...", projectID))
		pullCtx, pullCancel := context.WithTimeout(context.Background(), spawnTimeoutLong)
		pullArgs := append(cmdArgs, "-p", projectID, "-f", ref.ComposeFile, "pull")
		outPull, errPull, exitPull, _ := spawnExecJob(pullCtx, job, cmdName, pullArgs, env, appPath)
		pullCancel()

		allStdout.WriteString(outPull + "\n")
		allStderr.WriteString(errPull + "\n")

		if exitPull != 0 {
			shared.Log("error", fmt.Sprintf("[update] pull failed for %s (exit=%d)", projectID, exitPull))
			failures = append(failures, projectUpdateFailure{Project: projectID, Stage: "pull", Error: fmt.Sprintf("pull failed with exit code %d", exitPull)})
			release()
			continue
		}

		// Compare image IDs before/after the pull. When the snapshots prove
		// nothing changed, skip the recreate entirely: `up -d` would restart
		// every container for a guaranteed no-op. When the comparison is
		// inconclusive (snapshot failed, or the compose file declared no
		// images), recreate anyway — failing to adopt a real update is worse
		// than an unnecessary restart — but do not count it as an update.
		after, afterErr := podman.LocalImageIDs(podman.Background())
		if afterErr != nil {
			shared.Log("warn", "[update] could not read image list after pull: "+afterErr.Error())
		}
		check := classifyUpdate(stackImages, before, beforeErr, after, afterErr)

		if check == updateUnchanged {
			shared.Log("info", fmt.Sprintf("[update] stack %s is already up to date", projectID))
			job.SetProgress(fmt.Sprintf("Stack %s is already up to date", projectID))
			upToDateCount++
			release()
			continue
		}
		if check == updateUnknown {
			shared.Log("warn", fmt.Sprintf("[update] could not determine whether images changed for %s — recreating to be safe", projectID))
		}

		shared.Log("info", fmt.Sprintf("[update] recreating stack: %s", projectID))
		job.SetProgress(fmt.Sprintf("Recreating stack %s...", projectID))
		upCtx, upCancel := context.WithTimeout(context.Background(), spawnTimeoutLong)
		upArgs := append(cmdArgs, "-p", projectID, "-f", ref.ComposeFile, "up", "-d")
		outUp, errUp, exitUp, _ := spawnExecJob(upCtx, job, cmdName, upArgs, env, appPath)
		upCancel()

		allStdout.WriteString(outUp + "\n")
		allStderr.WriteString(errUp + "\n")

		if exitUp != 0 {
			shared.Log("error", fmt.Sprintf("[update] 'up -d' failed for %s (exit=%d)", projectID, exitUp))
			failures = append(failures, projectUpdateFailure{Project: projectID, Stage: "up", Error: fmt.Sprintf("'up -d' failed with exit code %d", exitUp)})
			release()
			continue
		}

		// Count as updated only when a newer image was provably pulled AND the
		// stack came up cleanly. An inconclusive comparison still recreates
		// (above) but is never reported as an update: under-reporting is the
		// safer failure mode.
		if check == updateChanged {
			updatedCount++
			shared.Log("info", fmt.Sprintf("[update] stack %s was updated", projectID))
		} else {
			recreatedCount++
			shared.Log("info", fmt.Sprintf("[update] stack %s recreated (change inconclusive)", projectID))
		}

		release()
	}

	// Pull + recreate orphans the superseded images (they lose their tag).
	// Reclaim them now, but only when something actually updated — a no-op
	// update must not delete anything. dangling=true removes untagged layers
	// only, the same safe default as the manual prune endpoint.
	prunedImages := 0
	var prunedBytes uint64
	if updatedCount > 0 {
		filters := dockerfilters.NewArgs()
		filters.Add("dangling", "true")
		if pruned, err := podman.ImagesPrune(podman.WithCtx(r.Context()), filters); err == nil {
			prunedImages = len(pruned.ImagesDeleted)
			prunedBytes = pruned.SpaceReclaimed
			shared.Log("info", fmt.Sprintf("[update] pruned %d dangling images, reclaimed %d bytes", prunedImages, prunedBytes))
		} else {
			shared.Log("warn", "[update] post-update prune failed: "+err.Error())
		}
	}

	for _, line := range strings.Split(strings.TrimSpace(allStdout.String()), "\n") {
		if line != "" {
			shared.Log("info", "[update] "+line)
		}
	}
	for _, line := range strings.Split(strings.TrimSpace(allStderr.String()), "\n") {
		if line != "" {
			shared.Log("info", "[update] "+line)
		}
	}

	result := map[string]interface{}{
		"updatedCount":   updatedCount,
		"upToDateCount":  upToDateCount,
		"recreatedCount": recreatedCount,
		"failedProjects": failures,
		"unmatchedIds":   unmatchedIDs,
		"prunedImages":   prunedImages, "spaceReclaimed": prunedBytes,
	}

	if len(failures) > 0 {
		summary := autoupdateFailureSummary(updatedCount, upToDateCount, recreatedCount, failures)
		job.Fail(errors.New(summary), 1)
		result["success"] = false
		result["error"] = summary
		result["jobId"] = job.ID
		result["output"] = allStdout.String()
		result["warnings"] = allStderr.String()
		jsonResp(w, http.StatusInternalServerError, result)
		return
	}

	result["success"] = true
	job.Complete(result)

	// Copy before adding response-only fields: Complete stores the map by
	// reference, and the job result should not carry the full output.
	resp := map[string]interface{}{}
	for k, v := range result {
		resp[k] = v
	}
	resp["jobId"] = job.ID
	resp["output"] = allStdout.String()
	resp["warnings"] = allStderr.String()
	jsonResp(w, 200, resp)
}

// stackImageRefs returns the normalized image references declared by a compose
// file. An unreadable or malformed file yields no references, which makes
// classifyUpdate return updateUnknown rather than guessing.
func stackImageRefs(composePath string) []string {
	data, err := os.ReadFile(composePath)
	if err != nil {
		return nil
	}
	doc, err := compose.Parse(string(data))
	if err != nil {
		return nil
	}
	refs := compose.ServiceImages(doc)
	normalized := make([]string, 0, len(refs))
	for _, ref := range refs {
		if n := compose.NormalizeImageRef(ref); n != "" {
			normalized = append(normalized, n)
		}
	}
	return normalized
}

// updateCheck classifies the result of a pull for a stack.
type updateCheck int

const (
	// updateUnchanged means the before/after snapshots prove no image ID
	// behind the stack's references moved. The recreate can be skipped.
	updateUnchanged updateCheck = iota
	// updateChanged means an image ID provably moved (or an image appeared
	// that was not local before — a first-time pull).
	updateChanged
	// updateUnknown means the comparison is inconclusive: a snapshot failed
	// or the compose file declared no images. The caller recreates anyway
	// but must not report it as an update.
	updateUnknown
)

// classifyUpdate is the pure decision behind the update flow, split out so it
// can be tested without a live Podman socket.
func classifyUpdate(refs []string, before map[string]string, beforeErr error, after map[string]string, afterErr error) updateCheck {
	if beforeErr != nil || afterErr != nil || len(refs) == 0 {
		return updateUnknown
	}
	if imageIDsDiffer(refs, before, after) {
		return updateChanged
	}
	return updateUnchanged
}

// imageIDsDiffer is the pure comparison behind classifyUpdate, split out so it
// can be tested without a live Podman socket.
func imageIDsDiffer(refs []string, before, after map[string]string) bool {
	for _, ref := range refs {
		prev, hadBefore := before[ref]
		now, hasAfter := after[ref]
		if !hadBefore && hasAfter {
			return true
		}
		if hasAfter && prev != now {
			return true
		}
	}
	return false
}

// ------------------------------------------------------------- daemon events

// maxSystemEvents is what the ticker shows; everything older than that reads
// as history nobody asked to scroll.
const maxSystemEvents = 20

// maxRawEvents bounds the decode loop. The window is one hour and daemons
// have shipped bursts of tens of thousands of events in it (a poorly tuned
// healthcheck is exactly the storm this card exists to catch), so the raw
// side stops there — the newest maxSystemEvents are the visible tail either
// way, and everything past the cap is not worth a browser round-trip.
const maxRawEvents = 500

// eventsWindow is how far back one poll looks. One hour keeps the request a
// bounded replay while covering "what happened while I was away" for the
// normal tab-refresh gap.
const eventsWindow = time.Hour

// eventDTO is one line of the ticker: what happened, where, when. Action is
// the daemon's own verb ("start", "die", "exec_create: sh …") raw. Which
// verbs translate and which tones they get is a dashboard question the card
// answers; the endpoint stays a passthrough of what podman logged.
type eventDTO struct {
	AtMs   int64  `json:"atMs"`
	Name   string `json:"name"`
	Action string `json:"action"`
}

// handleSystemEvents serves the last hour of container events, newest first.
// Socket trouble answers with an empty list plus a degraded key instead of a
// 500, so the card renders its unavailable state without a retry storm.
func handleSystemEvents(w http.ResponseWriter, r *http.Request) {
	events, degraded := recentContainerEvents()
	resp := map[string]interface{}{"success": true, "events": events}
	if degraded {
		resp["degraded"] = []string{"events"}
	}
	jsonResp(w, 200, resp)
}

// recentContainerEvents reads the daemon's event log for the last hour. Both
// Since and Until are set, so the stream is a finite replay that closes by
// itself; the context timeout is only a safety net for a socket that never
// answers.
func recentContainerEvents() ([]eventDTO, bool) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	now := time.Now()
	opts := dockerevents.ListOptions{
		Since: strconv.FormatInt(now.Add(-eventsWindow).Unix(), 10),
		Until: strconv.FormatInt(now.Unix(), 10),
	}
	messages, errCh := podman.ContainerEvents(ctx, opts)

	raw := make([]dockerevents.Message, 0, maxSystemEvents)
	degraded := false
readLoop:
	for len(raw) < maxRawEvents {
		select {
		case msg, ok := <-messages:
			if !ok {
				break readLoop
			}
			raw = append(raw, msg)
		case err := <-errCh:
			if err != nil && err != io.EOF {
				degraded = true
			}
			break readLoop
		case <-ctx.Done():
			// A socket that never finishes its replay is degraded, not a
			// truncated feed: an arbitrary cut of the log would silently
			// drop the newest events behind a clock nobody set.
			degraded = true
			break readLoop
		}
	}

	return eventDTOsFrom(raw), degraded
}

// eventDTOsFrom projects raw daemon events newest-first: containers only,
// named entries only, the newest maxSystemEvents kept. The mapping works in
// both worlds the daemon speaks — Action is current, Status is the legacy
// field old daemons still fill instead.
func eventDTOsFrom(raw []dockerevents.Message) []eventDTO {
	out := make([]eventDTO, 0, maxSystemEvents)
	for i := len(raw) - 1; i >= 0 && len(out) < maxSystemEvents; i-- {
		m := raw[i]
		if m.Type != dockerevents.ContainerEventType {
			continue
		}
		name := m.Actor.Attributes["name"]
		if name == "" {
			continue
		}
		action := string(m.Action)
		if action == "" {
			action = m.Status
		}
		atMs := m.TimeNano / int64(time.Millisecond)
		if atMs == 0 {
			atMs = m.Time * 1000
		}
		out = append(out, eventDTO{AtMs: atMs, Name: name, Action: action})
	}
	return out
}

func handleSystemDiagnostics(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()

	diag := map[string]interface{}{
		"success":   true,
		"timestamp": time.Now().UTC().Format(time.RFC3339),
		"socket":    podman.SocketPath,
	}

	verResp, err := podman.LibpodDo(ctx, http.MethodGet, "/libpod/version", nil)
	if err != nil {
		diag["degraded"] = true
		diag["error"] = err.Error()
		jsonResp(w, 200, diag)
		return
	}
	var ver map[string]interface{}
	_ = json.NewDecoder(verResp.Body).Decode(&ver)
	verResp.Body.Close()
	diag["version"] = ver

	infoResp, err := podman.LibpodDo(ctx, http.MethodGet, "/libpod/info", nil)
	if err != nil {
		diag["degraded"] = true
		diag["error"] = err.Error()
		diag["version"] = ver
		jsonResp(w, 200, diag)
		return
	}
	var info map[string]interface{}
	_ = json.NewDecoder(infoResp.Body).Decode(&info)
	infoResp.Body.Close()
	diag["info"] = info

	jsonResp(w, 200, diag)
}

func handleSystemDf(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	resp, err := podman.LibpodDo(ctx, http.MethodGet, "/libpod/system/df", nil)
	if err != nil {
		jsonErr(w, 500, "SYSTEM_DF_FAILED", err.Error())
		return
	}
	defer resp.Body.Close()
	var df map[string]interface{}
	if err := json.NewDecoder(resp.Body).Decode(&df); err != nil {
		jsonErr(w, 500, "SYSTEM_DF_DECODE_FAILED", err.Error())
		return
	}
	jsonResp(w, 200, map[string]interface{}{"success": true, "df": df})
}
