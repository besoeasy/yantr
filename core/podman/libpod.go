package podman

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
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

// LibpodDo sends an HTTP request to the Podman libpod API over the unix socket.
// The path should start with "/libpod/...". Callers are responsible for closing
// the response body on success.
func LibpodDo(ctx context.Context, method, path string, body io.Reader) (*http.Response, error) {
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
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
