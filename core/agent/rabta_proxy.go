package agent

import (
	"bytes"
	"io"
	"mime"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strconv"
	"strings"
)

const rabtaPrefix = "/rabta"

// rabtaTarget is the bundled relay's container-internal listener. The
// entrypoint starts Rabta on this port; only yantr's port 2468 is published.
var rabtaTarget = &url.URL{Scheme: "http", Host: "127.0.0.1:2469"}

// mountRabtaProxy exposes the bundled relay under /rabta/. Rabta's dashboard
// and API use root-relative paths (/ui/, /api/v1), so proxied text responses
// are rewritten to keep every link and request under the mount prefix.
func mountRabtaProxy(mux *http.ServeMux, target *url.URL) {
	proxy := &httputil.ReverseProxy{
		Rewrite: func(pr *httputil.ProxyRequest) {
			pr.SetURL(target)
			pr.SetXForwarded()
			pr.Out.Host = target.Host
			// Keep upstream responses uncompressed so text bodies can be
			// rewritten to the mount prefix.
			pr.Out.Header.Set("Accept-Encoding", "identity")
		},
		ModifyResponse: func(res *http.Response) error {
			return rewriteRabtaResponse(res, rabtaPrefix)
		},
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			http.Error(w, "rabta relay unavailable", http.StatusBadGateway)
		},
	}

	mounted := http.StripPrefix(rabtaPrefix, proxy)
	redirect := func(w http.ResponseWriter, r *http.Request) {
		target := rabtaPrefix + "/"
		if r.URL.RawQuery != "" {
			target += "?" + r.URL.RawQuery
		}
		http.Redirect(w, r, target, http.StatusMovedPermanently)
	}
	// Register explicit methods so these patterns do not conflict with the
	// node page's "GET /" catch-all in Go's ServeMux.
	for _, method := range []string{
		http.MethodGet, http.MethodHead, http.MethodPost, http.MethodPut,
		http.MethodPatch, http.MethodDelete, http.MethodOptions, http.MethodTrace,
	} {
		mux.Handle(method+" "+rabtaPrefix+"/", mounted)
		mux.HandleFunc(method+" "+rabtaPrefix, redirect)
	}
}

func rewriteRabtaResponse(res *http.Response, prefix string) error {
	rewriteRabtaLocation(res.Header, prefix)

	if res.Body == nil || res.Request == nil || res.Request.Method == http.MethodHead {
		return nil
	}
	switch res.StatusCode {
	case http.StatusNotModified, http.StatusNoContent:
		return nil
	}
	if enc := res.Header.Get("Content-Encoding"); enc != "" && !strings.EqualFold(enc, "identity") {
		return nil
	}

	mediaType, _, err := mime.ParseMediaType(res.Header.Get("Content-Type"))
	if err != nil {
		return nil
	}
	rewrite := false
	switch mediaType {
	case "text/html", "text/javascript", "application/javascript", "text/css", "image/svg+xml":
		rewrite = true
	case "application/json":
		// Only these metadata documents contain API paths. Other JSON is
		// event/blob data and must pass through byte-for-byte.
		path := strings.TrimSuffix(res.Request.URL.Path, "/")
		rewrite = path == "/api/v1" || path == "/api/v1/openapi.json"
	}
	if !rewrite {
		return nil
	}

	body, err := io.ReadAll(res.Body)
	if err != nil {
		return err
	}
	if err := res.Body.Close(); err != nil {
		return err
	}
	body = rewriteRabtaPaths(body, prefix)
	res.Body = io.NopCloser(bytes.NewReader(body))
	res.ContentLength = int64(len(body))
	res.Header.Set("Content-Length", strconv.Itoa(len(body)))
	return nil
}

func rewriteRabtaPaths(body []byte, prefix string) []byte {
	out := bytes.ReplaceAll(body, []byte("/ui/"), []byte(prefix+"/ui/"))
	return bytes.ReplaceAll(out, []byte("/api/v1"), []byte(prefix+"/api/v1"))
}

func rewriteRabtaLocation(h http.Header, prefix string) {
	for _, key := range []string{"Location", "Content-Location"} {
		v := h.Get(key)
		if v == "" || !strings.HasPrefix(v, "/") || strings.HasPrefix(v, "//") {
			continue
		}
		if v == prefix || strings.HasPrefix(v, prefix+"/") {
			continue
		}
		h.Set(key, prefix+v)
	}
}
