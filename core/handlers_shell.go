package main

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"core/podman"

	dockerctr "github.com/docker/docker/api/types/container"
	dockertypes "github.com/docker/docker/api/types"
	"github.com/docker/docker/pkg/stdcopy"
	"github.com/go-chi/chi/v5"
)

var (
	shellExecCreate = podman.ContainerExecCreate
	shellExecAttach = func(ctx context.Context, execID string, config dockerctr.ExecStartOptions) (dockertypes.HijackedResponse, error) {
		return podman.ContainerExecAttach(ctx, execID, config)
	}
)

func parseDetectedShell(out string) string {
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "/") {
			return line
		}
	}
	return ""
}

// detectContainerShell finds a usable shell inside the container via one API
// exec, avoiding multiple podman CLI round-trips.
func detectContainerShell(ctx context.Context, containerID string) (string, error) {
	create, err := shellExecCreate(ctx, containerID, dockerctr.ExecOptions{
		AttachStdout: true,
		AttachStderr: true,
		Cmd:          []string{"sh", "-c", "command -v bash || command -v ash || command -v sh"},
	})
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "executable file not found") ||
			strings.Contains(strings.ToLower(err.Error()), "no such file") ||
			strings.Contains(strings.ToLower(err.Error()), "oci runtime") {
			return "", nil
		}
		return "", err
	}

	attach, err := shellExecAttach(ctx, create.ID, dockerctr.ExecStartOptions{})
	if err != nil {
		return "", err
	}
	defer attach.Close()

	var stdout, stderr bytes.Buffer
	if _, err := stdcopy.StdCopy(&stdout, &stderr, attach.Reader); err != nil {
		if stdout.Len() == 0 && stderr.Len() == 0 {
			return "", err
		}
	}

	out := stdout.String()
	if strings.TrimSpace(out) == "" {
		out = stderr.String()
	}
	return parseDetectedShell(out), nil
}

func handleContainerShell(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()

	info, err := podman.ContainerInspect(ctx, id)
	if err != nil {
		jsonErr(w, http.StatusNotFound, "CONTAINER_NOT_FOUND", "Container not found")
		return
	}
	if info.State == nil || !info.State.Running {
		jsonErr(w, http.StatusConflict, "CONTAINER_NOT_RUNNING", "Start the container to detect its shell")
		return
	}

	shell, err := detectContainerShell(ctx, info.ID)
	if err != nil {
		jsonErr(w, http.StatusBadGateway, "SHELL_DETECTION_FAILED", fmt.Sprintf("Could not detect container shell: %v", err))
		return
	}
	jsonResp(w, http.StatusOK, map[string]interface{}{"success": true, "shell": shell})
}
