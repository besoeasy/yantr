package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/besoeasy/yantr/daemon/compose"
	"github.com/besoeasy/yantr/daemon/rabta"
)

type idArgs struct {
	ID string `json:"id"`
}

type logsArgs struct {
	ID         string `json:"id"`
	Tail       int    `json:"tail"`
	Timestamps bool   `json:"timestamps"`
}

type execArgs struct {
	ID         string `json:"id"`
	Command    string `json:"command"`
	TimeoutSec int    `json:"timeout_sec"`
}

type deployArgs struct {
	ID            string                 `json:"id"`
	Compose       string                 `json:"compose"`
	Env           map[string]string      `json:"env"`
	ExpiresIn     int                    `json:"expires_in,omitempty"`
	PortOverrides []compose.PortOverride `json:"port_overrides,omitempty"`
}

type renameStackArgs struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type imagePurgeArgs struct {
	IDs []string `json:"ids"`
}

type volumePurgeArgs struct {
	Names []string `json:"names"`
}

type relaySetArgs struct {
	Rev    int64    `json:"rev"`
	Relays []string `json:"relays"`
}

func decodeArgs(raw json.RawMessage, v any) error {
	if len(raw) == 0 || string(raw) == "null" {
		return errors.New("missing args")
	}
	if err := json.Unmarshal(raw, v); err != nil {
		return fmt.Errorf("invalid args: %w", err)
	}
	return nil
}

func requireID(id string) (string, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return "", errors.New("container id is required")
	}
	return id, nil
}

func hasOptionalArgs(raw json.RawMessage) bool {
	trimmed := strings.TrimSpace(string(raw))
	return trimmed != "" && trimmed != "null"
}

func (a *Agent) purgeSelectedImages(ctx context.Context, ids []string) PurgeResult {
	res := PurgeResult{Removed: []string{}}
	for _, raw := range ids {
		id := strings.TrimSpace(raw)
		if id == "" {
			continue
		}
		one, err := a.Podman.RemoveImage(ctx, id)
		if err != nil {
			res.Errors = append(res.Errors, PurgeFailure{Name: id, Error: err.Error()})
			continue
		}
		res.Removed = append(res.Removed, one.Removed...)
		res.Count += one.Count
		res.FreedBytes += one.FreedBytes
		if len(one.Errors) > 0 {
			res.Errors = append(res.Errors, one.Errors...)
		}
	}
	if len(res.Errors) == 0 {
		res.Errors = nil
	}
	return res
}

func (a *Agent) purgeSelectedVolumes(ctx context.Context, names []string, protected map[string]bool) PurgeResult {
	res := PurgeResult{Removed: []string{}}
	for _, raw := range names {
		name := strings.TrimSpace(raw)
		if name == "" {
			continue
		}
		one, err := a.Podman.RemoveVolume(ctx, name, protected)
		if err != nil {
			res.Errors = append(res.Errors, PurgeFailure{Name: name, Error: err.Error()})
			continue
		}
		res.Removed = append(res.Removed, one.Removed...)
		res.Count += one.Count
		res.FreedBytes += one.FreedBytes
		if len(one.Errors) > 0 {
			res.Errors = append(res.Errors, one.Errors...)
		}
	}
	if len(res.Errors) == 0 {
		res.Errors = nil
	}
	return res
}

func (a *Agent) handleRelaySet(args relaySetArgs) (any, error) {
	rev := args.Rev
	if rev < 0 {
		return nil, errors.New("relay revision must be non-negative")
	}
	relays, err := rabta.NormalizeRelays(args.Relays)
	if err != nil {
		return nil, err
	}
	if a.Relays == nil {
		return nil, errors.New("relay client unavailable")
	}
	a.relayMu.Lock()
	if rev < a.relayRev {
		current := a.relayRev
		a.relayMu.Unlock()
		return nil, fmt.Errorf("stale relay revision %d (current %d)", rev, current)
	}
	a.relayRev = rev
	a.relayMu.Unlock()
	a.Relays.SetRelays(relays)
	if err := a.persistRelayConfig(); err != nil {
		a.logf("yantr: persist relay config: %v", err)
	}
	a.kickState()
	cfg := a.relayConfigSnapshot()
	return map[string]any{
		"relay_rev":    cfg.RelayRev,
		"relays":       cfg.Relays,
		"active_relay": cfg.ActiveRelay,
	}, nil
}

func short(id string) string {
	if len(id) > 12 {
		return id[:12]
	}
	return id
}

// validLabel reports whether s satisfies Rabta's label charset and length.
func validLabel(s string) bool {
	if len(s) == 0 || len(s) > 128 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c >= 'A' && c <= 'Z', c >= 'a' && c <= 'z', c >= '0' && c <= '9':
		case c == ':' || c == '_' || c == '.' || c == '-' || c == '+' || c == '/':
		default:
			return false
		}
	}
	return true
}
