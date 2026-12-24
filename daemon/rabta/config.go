package rabta

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

// Config is the node's persisted relay configuration. The panel owns the
// authoritative relay list and revision; the node persists the applied list
// together with the active relay it selected for failover continuity.
type Config struct {
	RelayRev     int64    `json:"relay_rev"`
	Relays       []string `json:"relays"`
	ActiveRelay  string   `json:"active_relay,omitempty"`
	SelectionKey string   `json:"selection_key,omitempty"`
}

// ValidateRelayURL normalizes one relay base URL and rejects values that
// cannot be used to reach a Rabta relay.
func ValidateRelayURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", errors.New("relay URL is empty")
	}
	if strings.ContainsAny(raw, " \t\r\n") {
		return "", fmt.Errorf("relay URL %q contains whitespace", raw)
	}
	base := normalizeRelayBase(raw)
	u, err := url.Parse(base)
	if err != nil {
		return "", fmt.Errorf("invalid relay URL %q: %w", raw, err)
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return "", fmt.Errorf("relay URL %q must start with http:// or https://", raw)
	}
	if u.Host == "" {
		return "", fmt.Errorf("relay URL %q is missing a host", raw)
	}
	if u.RawQuery != "" || u.Fragment != "" {
		return "", fmt.Errorf("relay URL %q must not include a query or fragment", raw)
	}
	return base, nil
}

// ParseRelayList parses comma- or whitespace-separated relay URLs, validates
// each entry and drops blank/duplicate entries while keeping order.
func ParseRelayList(raw string) ([]string, error) {
	parts := strings.FieldsFunc(raw, func(r rune) bool {
		return r == ',' || r == ' ' || r == '\t' || r == '\n' || r == '\r'
	})
	out := make([]string, 0, len(parts))
	seen := map[string]bool{}
	for _, part := range parts {
		base, err := ValidateRelayURL(part)
		if err != nil {
			return nil, err
		}
		if !seen[base] {
			seen[base] = true
			out = append(out, base)
		}
	}
	return out, nil
}

// NormalizeRelays validates and normalizes a relay URL slice for command args
// and persisted configuration, requiring at least one relay.
func NormalizeRelays(urls []string) ([]string, error) {
	out := make([]string, 0, len(urls))
	seen := map[string]bool{}
	for _, raw := range urls {
		if strings.TrimSpace(raw) == "" {
			continue
		}
		base, err := ValidateRelayURL(raw)
		if err != nil {
			return nil, err
		}
		if !seen[base] {
			seen[base] = true
			out = append(out, base)
		}
	}
	if len(out) == 0 {
		return nil, errors.New("at least one relay URL is required")
	}
	return out, nil
}

// LoadConfig reads and validates /data/relays.json. A missing file returns an
// error wrapping os.ErrNotExist so startup can fall back to BOOTSTRAP_NODES.
func LoadConfig(path string) (Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Config{}, err
	}
	var raw struct {
		RelayRev     int64    `json:"relay_rev"`
		Relays       []string `json:"relays"`
		ActiveRelay  string   `json:"active_relay"`
		SelectionKey string   `json:"selection_key"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return Config{}, fmt.Errorf("parse %s: %w", path, err)
	}
	rev := raw.RelayRev
	if rev < 0 {
		return Config{}, fmt.Errorf("parse %s: negative relay revision", path)
	}
	relays, err := NormalizeRelays(raw.Relays)
	if err != nil {
		return Config{}, fmt.Errorf("parse %s: %w", path, err)
	}
	cfg := Config{
		RelayRev:     rev,
		Relays:       relays,
		SelectionKey: strings.ToLower(strings.TrimSpace(raw.SelectionKey)),
	}
	if strings.TrimSpace(raw.ActiveRelay) != "" {
		if base, err := ValidateRelayURL(raw.ActiveRelay); err == nil {
			cfg.ActiveRelay = base
		}
	}
	return cfg, nil
}

// SaveConfig atomically writes the relay configuration with owner-only perms.
func SaveConfig(path string, cfg Config) error {
	relays, err := NormalizeRelays(cfg.Relays)
	if err != nil {
		return err
	}
	cfg.Relays = relays
	if cfg.ActiveRelay != "" {
		if base, err := ValidateRelayURL(cfg.ActiveRelay); err == nil {
			cfg.ActiveRelay = base
		} else {
			cfg.ActiveRelay = ""
		}
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".relays-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, path)
}
