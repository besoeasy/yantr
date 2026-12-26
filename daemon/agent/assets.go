package agent

import (
	_ "embed"
	"net/http"
)

// geistFont is the self-hosted variable font used by both the panel and the
// read-only node page, so the two share one typographic voice offline.
//
//go:embed assets/geist-latin.woff2
var geistFont []byte

//go:embed assets/page.html
var pageTemplateHTML string

func serveGeistFont(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "font/woff2")
	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	_, _ = w.Write(geistFont)
}
