package podman

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"
)

// LibpodResponseError is returned when the libpod API responds with an HTTP error.
type LibpodResponseError struct {
	Method     string
	Path       string
	StatusCode int
	Body       string
}

func (e *LibpodResponseError) Error() string {
	return fmt.Sprintf("libpod %s %s: %d: %s", e.Method, e.Path, e.StatusCode, strings.TrimSpace(e.Body))
}

var (
	libpodAPIPrefix     string
	libpodAPIPrefixOnce sync.Once
)

func libpodVersionedPath(path string) string {
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	if !strings.HasPrefix(path, "/libpod/") {
		return path
	}
	libpodAPIPrefixOnce.Do(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		Client.NegotiateAPIVersion(ctx)
		if v := Client.ClientVersion(); v != "" {
			libpodAPIPrefix = "/v" + v
		}
	})
	if libpodAPIPrefix == "" {
		return path
	}
	return libpodAPIPrefix + path
}

// LibpodDo sends an HTTP request to the Podman libpod API over the unix socket.
// The path should start with "/libpod/...". Callers are responsible for closing
// the response body on success.
func LibpodDo(ctx context.Context, method, path string, body io.Reader) (*http.Response, error) {
	path = libpodVersionedPath(path)
	req, err := http.NewRequestWithContext(ctx, method, "http://d"+path, body)
	if err != nil {
		return nil, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/x-tar")
	}
	resp, err := libpodHTTPClient.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 400 {
		defer resp.Body.Close()
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<10))
		return nil, &LibpodResponseError{Method: method, Path: path, StatusCode: resp.StatusCode, Body: string(msg)}
	}
	return resp, nil
}

type LibpodPortMapping struct {
	HostIP        string `json:"host_ip"`
	ContainerPort uint16 `json:"container_port"`
	HostPort      uint16 `json:"host_port"`
	Range         uint16 `json:"range"`
	Protocol      string `json:"protocol"`
}

type LibpodListContainer struct {
	ID      string            `json:"Id"`
	Names   []string          `json:"Names"`
	Image   string            `json:"Image"`
	ImageID string            `json:"ImageID"`
	State   string            `json:"State"`
	Status  string            `json:"Status"`
	Created time.Time         `json:"Created"`
	Ports   []LibpodPortMapping `json:"Ports"`
	Labels  map[string]string `json:"Labels"`
}

func LibpodContainerList(ctx context.Context, all bool) ([]LibpodListContainer, error) {
	path := "/libpod/containers/json"
	if all {
		path += "?all=true"
	}
	resp, err := LibpodDo(ctx, http.MethodGet, path, nil)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var out []LibpodListContainer
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, err
	}
	return out, nil
}

func LibpodContainerExists(ctx context.Context, name string) (bool, error) {
	resp, err := LibpodDo(ctx, http.MethodGet, "/libpod/containers/"+name+"/exists", nil)
	if err != nil {
		var le *LibpodResponseError
		if errors.As(err, &le) && le.StatusCode == http.StatusNotFound {
			return false, nil
		}
		return false, err
	}
	resp.Body.Close()
	return true, nil
}

func LibpodImageExists(ctx context.Context, name string) (bool, error) {
	resp, err := LibpodDo(ctx, http.MethodGet, "/libpod/images/"+name+"/exists", nil)
	if err != nil {
		var le *LibpodResponseError
		if errors.As(err, &le) && le.StatusCode == http.StatusNotFound {
			return false, nil
		}
		return false, err
	}
	resp.Body.Close()
	return true, nil
}
