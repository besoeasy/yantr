package main

import (
	"errors"
	"strings"
)

// errNoRelay reports the missing RABTA value. The node has no other way to
// reach the panel, so startup stops instead of running half-configured.
var errNoRelay = errors.New("RABTA is required; set one or more comma-separated relay URLs (for example https://rabta.space)")

func parseRelays(raw string) []string {
	var out []string
	for _, part := range strings.Split(raw, ",") {
		part = strings.TrimSpace(part)
		if part != "" {
			out = append(out, part)
		}
	}
	return out
}

// requireRelays parses RABTA and rejects an empty or whitespace-only value.
func requireRelays(raw string) ([]string, error) {
	urls := parseRelays(raw)
	if len(urls) == 0 {
		return nil, errNoRelay
	}
	return urls, nil
}
