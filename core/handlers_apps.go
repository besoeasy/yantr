package main

import (
	"context"
	"core/apps"
	"core/compose"
	"core/podman"
	"core/shared"
	"core/supervisor"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	dockerctr "github.com/docker/docker/api/types/container"
	dockerfilters "github.com/docker/docker/api/types/filters"
	dockernet "github.com/docker/docker/api/types/network"
)

func handleApps(w http.ResponseWriter, r *http.Request) {
	refresh := r.URL.Query().Get("refresh") == "1" || r.URL.Query().Get("refresh") == "true"
	cat, err := apps.GetCatalogCached(refresh)
	if err != nil {
		jsonErr(w, 500, "APPS_LOAD_FAILED", err.Error())
		return
	}
	jsonResp(w, 200, map[string]interface{}{"success": true, "count": cat.Count, "apps": cat.Apps})
}

var validEnvKey = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// validateEnvMap ensures user-supplied env vars cannot break out of the
// KEY=value env file (newline injection) or smuggle control characters.
func validateEnvMap(env map[string]interface{}) error {
	for k, v := range env {
		key := strings.TrimSpace(k)
		if key == "" || v == nil {
			continue
		}
		if !validEnvKey.MatchString(key) {
			return fmt.Errorf("invalid variable name %q", key)
		}
		val := fmt.Sprintf("%v", v)
		if strings.TrimSpace(val) == "" {
			continue
		}
		if strings.ContainsAny(val, "\n\r\x00") {
			return fmt.Errorf("variable %q contains an illegal newline or control character", key)
		}
	}
	return nil
}

type readinessResult struct {
	Service   string `json:"service"`
	Container string `json:"container"`
	Condition string `json:"condition"`
	Status    string `json:"status"`
	Error     string `json:"error,omitempty"`
}

func waitForProjectReadiness(ctx context.Context, projectName string) []readinessResult {
	all, err := podman.ContainerList(podman.WithCtx(ctx), dockerctr.ListOptions{All: true})
	if err != nil {
		return []readinessResult{{Service: projectName, Status: "error", Error: err.Error()}}
	}
	var results []readinessResult
	for _, c := range all {
		if compose.ComposeProjectLabel(c.Labels) != projectName {
			continue
		}
		name := strings.TrimPrefix(firstName(c.Names), "/")
		svc := compose.ComposeServiceLabel(c.Labels)
		if svc == "" {
			svc = name
		}
		info, inspectErr := podman.ContainerInspect(podman.WithCtx(ctx), c.ID)
		condition := "running"
		if inspectErr == nil && info.Config != nil && info.Config.Healthcheck != nil && len(info.Config.Healthcheck.Test) > 0 {
			condition = "healthy"
		}
		res := readinessResult{Service: svc, Container: name, Condition: condition, Status: "ok"}
		waitPath := "/libpod/containers/" + c.ID + "/wait?condition=" + condition
		resp, waitErr := podman.LibpodDo(ctx, http.MethodPost, waitPath, nil)
		if waitErr != nil {
			var le *podman.LibpodResponseError
			if errors.As(waitErr, &le) {
				res.Status = "error"
				res.Error = strings.TrimSpace(le.Body)
			} else {
				res.Status = "error"
				res.Error = waitErr.Error()
			}
			results = append(results, res)
			continue
		}
		_, _ = io.Copy(io.Discard, resp.Body)
		resp.Body.Close()
		results = append(results, res)
	}
	if results == nil {
		results = []readinessResult{}
	}
	return results
}

// declaredStackServices returns the service names a plain `compose up`
// would start for a project file, or nil when it cannot be read/parsed.
// Readiness must be judged against this list: a service the provider never
// created produces no container to wait on, so container-only checks
// report false success. Services behind `profiles:` are excluded - Yantr
// never activates a profile, so up never creates them either.
func declaredStackServices(composePath string) []string {
	data, err := os.ReadFile(composePath)
	if err != nil {
		return nil
	}
	doc, err := compose.Parse(string(data))
	if err != nil {
		return nil
	}
	svcs, _ := doc["services"].(map[string]interface{})
	names := make([]string, 0, len(svcs))
	for name, raw := range svcs {
		if svc, ok := raw.(map[string]interface{}); ok {
			if _, profiled := svc["profiles"]; profiled {
				continue
			}
		}
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// serviceNameFromContainerName derives the compose service from a container
// name ("<project>-<service>-1" / "<project>_<service>_1") when the service
// label is absent. Returns "" when the name does not fit the pattern.
func serviceNameFromContainerName(projectName, name string) string {
	name = strings.TrimPrefix(name, "/")
	rest := ""
	for _, sep := range []string{"-", "_"} {
		if strings.HasPrefix(name, projectName+sep) {
			rest = strings.TrimPrefix(name, projectName+sep)
			break
		}
	}
	if rest == "" {
		return ""
	}
	if i := strings.LastIndexAny(rest, "-_"); i > 0 {
		if _, err := strconv.Atoi(rest[i+1:]); err == nil {
			return rest[:i]
		}
	}
	return rest
}

// projectServiceStates maps service name -> podman State ("running",
// "created", "exited", ...) for every container of a project.
func projectServiceStates(projectName string) (map[string]string, error) {
	all, err := podman.ContainerList(podman.Background(), dockerctr.ListOptions{All: true})
	if err != nil {
		return nil, err
	}
	states := make(map[string]string)
	for _, c := range all {
		if compose.ComposeProjectLabel(c.Labels) != projectName {
			continue
		}
		svc := compose.ComposeServiceLabel(c.Labels)
		if svc == "" && len(c.Names) > 0 {
			svc = serviceNameFromContainerName(projectName, firstName(c.Names))
		}
		if svc == "" {
			continue
		}
		states[svc] = c.State
	}
	return states, nil
}

// createdStackServices lists a project's services whose container exists
// but was never started (State "created" after compose up -d has exited).
// These are the stuck containers nothing else starts: they emit no die or
// health event for the watchdog, and compose up -d exiting 0 does not
// guarantee every service was actually started.
func createdStackServices(projectName string) ([]string, error) {
	states, err := projectServiceStates(projectName)
	if err != nil {
		return nil, err
	}
	var created []string
	for svc, st := range states {
		if st == "created" {
			created = append(created, svc)
		}
	}
	sort.Strings(created)
	return created, nil
}

func firstName(names []string) string {
	if len(names) == 0 {
		return ""
	}
	return names[0]
}

func handleDeploy(w http.ResponseWriter, r *http.Request) {
	var body struct {
		AppID              string                 `json:"appId"`
		Environment        map[string]interface{} `json:"environment"`
		ExtraEnv           map[string]interface{} `json:"extraEnv"`
		ExpiresIn          float64                `json:"expiresIn"`
		InstanceID         int                    `json:"instanceId"`
		CustomPortMappings interface{}            `json:"customPortMappings"`
	}
	if !parseJSON(w, r, &body) {
		return
	}
	if body.AppID == "" {
		jsonErr(w, 400, "APP_ID_REQUIRED", "appId is required")
		return
	}
	if !validAppID.MatchString(body.AppID) {
		jsonErr(w, 400, "INVALID_APP_ID", "Invalid app ID")
		return
	}
	if err := validateEnvMap(body.Environment); err != nil {
		jsonErr(w, 400, "INVALID_ENV", err.Error())
		return
	}
	if err := validateEnvMap(body.ExtraEnv); err != nil {
		jsonErr(w, 400, "INVALID_ENV", err.Error())
		return
	}

	appPath := filepath.Join(apps.GetAppsDir(), body.AppID)
	baseContent, err := os.ReadFile(filepath.Join(appPath, "compose.yml"))
	if err != nil {
		jsonErr(w, 404, "APP_NOT_FOUND", fmt.Sprintf("App '%s' not found or has no compose.yml", body.AppID))
		return
	}

	if doc, err := compose.Parse(string(baseContent)); err == nil {
		if networks, ok := doc["networks"].(map[string]interface{}); ok {
			var missing []string
			for netName, netCfgRaw := range networks {
				if netCfg, ok := netCfgRaw.(map[string]interface{}); ok {
					if ext, _ := netCfg["external"].(bool); ext {
						name := shared.Coalesce(func() string {
							if n, ok := netCfg["name"].(string); ok {
								return n
							}
							return ""
						}(), netName)
						nets, err := podman.NetworkList(podman.WithCtx(r.Context()), dockernet.ListOptions{
							Filters: dockerfilters.NewArgs(dockerfilters.Arg("name", name)),
						})
						if err != nil || !func() bool {
							for _, n := range nets {
								if n.Name == name {
									return true
								}
							}
							return false
						}() {
							missing = append(missing, name)
						}
					}
				}
			}
			if len(missing) > 0 {
				jsonErr(w, 400, "MISSING_NETWORKS",
					fmt.Sprintf("Required network(s) %s do not exist.", strings.Join(missing, ", ")))
				return
			}
		}
	}

	extraEnv := map[string]interface{}{}
	for k, v := range body.ExtraEnv {
		k = strings.TrimSpace(k)
		if k == "" || v == nil {
			continue
		}
		if s := fmt.Sprintf("%v", v); strings.TrimSpace(s) != "" {
			extraEnv[k] = s
		}
	}

	projectName := body.AppID
	if body.InstanceID > 1 {
		projectName = fmt.Sprintf("%s-%d", body.AppID, body.InstanceID)
	}

	// Hold the project lock across the .env write, the .compose write and the
	// compose run itself. Taking it only around the writes would leave the
	// actual race — two compose operations against one project — open.
	release, locked := shared.TryLockProject(projectName)
	if !locked {
		jsonErr(w, 409, "PROJECT_BUSY",
			fmt.Sprintf("Another operation is already in progress for '%s'. Retry shortly.", projectName))
		return
	}
	defer release()

	if _, err := compose.WriteProjectEnv(appPath, projectName, body.Environment); err != nil {
		jsonErr(w, 500, "ENV_WRITE_FAILED", err.Error())
		return
	}

	modifiedContent, err := compose.BuildProjectComposeContent(string(baseContent), compose.TransformOptions{
		ProjectID: projectName, AppID: body.AppID,
		ExpiresIn: body.ExpiresIn, CustomPortMappings: compose.NormalizePortOverrides(body.CustomPortMappings),
		ExtraEnv:         extraEnv,
		HostDockerSocket: podman.HostSocket(),
	})
	if err != nil {
		jsonErr(w, 500, "COMPOSE_BUILD_FAILED", err.Error())
		return
	}

	ref, err := compose.WriteProjectCompose(appPath, projectName, modifiedContent)
	if err != nil {
		jsonErr(w, 500, "COMPOSE_WRITE_FAILED", err.Error())
		return
	}

	// Record what the project was deployed from so the drift endpoint can
	// tell a stale install apart from a current one. A failure here only
	// disables drift reporting for this project — never the deploy itself.
	if err := compose.WriteProjectMetaForContent(appPath, projectName, string(baseContent)); err != nil {
		shared.Log("warn", fmt.Sprintf("[deploy] failed to record drift baseline for %s: %v", projectName, err))
	}

	cmdName, cmdArgs, err := getComposeCommand()
	if err != nil {
		shared.Log("error", "[deploy] compose command not found: "+err.Error())
		jsonErr(w, 500, "COMPOSE_NOT_FOUND", err.Error())
		return
	}
	composeEnv, _ := compose.GetComposeProcessEnv(appPath, projectName, podman.SocketPath, podman.HostSocket())
	args := append(cmdArgs, "-p", projectName, "-f", ref.ComposeFile, "up", "-d")
	shared.Log("info", fmt.Sprintf("[deploy] starting: app=%s project=%s cmd=%s %s", body.AppID, projectName, cmdName, strings.Join(args, " ")))
	
	job := globalJobs.Create("deploy", projectName, fmt.Sprintf("Deploy %s", body.AppID))
	defer job.FailIfRunning(fmt.Errorf("deploy interrupted before completion"))
	job.SetProgress(fmt.Sprintf("Deploying %s...", body.AppID))

	deployCtx, deployCancel := context.WithTimeout(context.Background(), spawnTimeoutLong)
	defer deployCancel()
	stdout, stderr, exitCode, _ := spawnExecJob(deployCtx, job, cmdName, args, composeEnv, appPath)
	if exitCode != 0 {
		shared.Log("error", fmt.Sprintf("[deploy] FAILED: app=%s exit=%d", body.AppID, exitCode))
		job.Fail(fmt.Errorf("%s", shared.Coalesce(stderr, stdout)), exitCode)
		jsonErr(w, 500, "DEPLOYMENT_FAILED", shared.Coalesce(stderr, stdout))
		return
	}
	readinessCtx, readinessCancel := context.WithTimeout(context.Background(), 120*time.Second)
	readiness := waitForProjectReadiness(readinessCtx, projectName)
	readinessCancel()

	// A partial up can leave services in Created (a dependency never
	// became healthy, a create raced its start). Nothing starts those
	// later - the watchdog only sees die/health events - so retry up
	// for just them once before judging readiness.
	if created, cerr := createdStackServices(projectName); cerr == nil && len(created) > 0 {
		shared.Log("warn", fmt.Sprintf("[deploy] services %v of %s still Created after up; retrying", created, projectName))
		retryArgs := append(append([]string{}, args...), created...)
		retryCtx, retryCancel := context.WithTimeout(context.Background(), spawnTimeoutMedium)
		_, _, retryExit, _ := spawnExecJob(retryCtx, job, cmdName, retryArgs, composeEnv, appPath)
		retryCancel()
		if retryExit == 0 {
			retryWaitCtx, retryWaitCancel := context.WithTimeout(context.Background(), 120*time.Second)
			readiness = waitForProjectReadiness(retryWaitCtx, projectName)
			retryWaitCancel()
		}
	}

	failed := []readinessResult{}
	failedServices := map[string]bool{}
	for _, rr := range readiness {
		if rr.Status != "ok" {
			failed = append(failed, rr)
			failedServices[rr.Service] = true
		}
	}
	// Judge against the declared services, not just the containers that
	// exist: a service that was never created, or is still Created after
	// the retry, is a failed deploy even when every existing container
	// waited fine.
	states, statesErr := projectServiceStates(projectName)
	if statesErr != nil {
		failed = append(failed, readinessResult{Service: projectName, Status: "error", Error: statesErr.Error()})
	} else {
		for _, svc := range declaredStackServices(ref.ComposePath) {
			if failedServices[svc] {
				continue
			}
			st, ok := states[svc]
			switch {
			case !ok:
				failed = append(failed, readinessResult{Service: svc, Condition: "running", Status: "error", Error: "service was not created"})
			case st == "created":
				failed = append(failed, readinessResult{Service: svc, Condition: "running", Status: "error", Error: "service created but never started"})
			}
		}
	}
	resp := map[string]interface{}{
		"jobId":       job.ID,
		"appId":       body.AppID,
		"projectName": projectName,
		"output":      stdout,
		"warnings":    stderr,
		"temporary":   body.ExpiresIn > 0,
		"readiness":   readiness,
	}
	if len(failed) > 0 {
		job.Fail(fmt.Errorf("deploy readiness failed for %d service(s)", len(failed)), 1)
		resp["success"] = false
		resp["message"] = fmt.Sprintf("App '%s' deployed but not ready", body.AppID)
		jsonResp(w, 500, resp)
		return
	}
	// Desired state is recorded only now that readiness has passed.
	// Recording it before the verdict (as this used to) armed the
	// watchdog and boot resuscitation for stacks that were in fact
	// never running.
	shared.Log("info", fmt.Sprintf("[deploy] SUCCESS: app=%s project=%s", body.AppID, projectName))
	supervisor.RecordStackDeployed(projectName, body.AppID)
	job.Complete(map[string]interface{}{
		"appId":       body.AppID,
		"projectName": projectName,
		"temporary":   body.ExpiresIn > 0,
		"readiness":   readiness,
	})
	resp["success"] = true
	resp["message"] = fmt.Sprintf("App '%s' deployed successfully", body.AppID)
	jsonResp(w, 200, resp)
}
