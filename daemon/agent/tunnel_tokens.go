package agent

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// Named Cloudflare tunnels authenticate with a tunnel token. The token is a
// secret: it never goes into the stack's meta.json (which the panel can read
// back) and never into the node state. It lives in one 0600 file owned by the
// agent, keyed by stack id, so a shared app keeps its stable hostname across
// redeploys, agent restarts and panel reloads.

func (a *Agent) tunnelTokenPath() string {
	return filepath.Join(a.DataDir, "tunnel-tokens.json")
}

func (a *Agent) readTunnelTokens() map[string]string {
	out := map[string]string{}
	data, err := os.ReadFile(a.tunnelTokenPath())
	if err != nil {
		return out
	}
	if err := json.Unmarshal(data, &out); err != nil {
		return map[string]string{}
	}
	return out
}

func (a *Agent) writeTunnelTokens(tokens map[string]string) error {
	data, err := json.MarshalIndent(tokens, "", "  ")
	if err != nil {
		return err
	}
	tmp := a.tunnelTokenPath() + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, a.tunnelTokenPath())
}

// setTunnelToken stores the token used to run a stack's named tunnel.
func (a *Agent) setTunnelToken(stackID, token string) error {
	tokens := a.readTunnelTokens()
	tokens[stackID] = token
	return a.writeTunnelTokens(tokens)
}

// tunnelToken returns the stored token for a stack, "" when there is none.
// The token file is primary; the per-stack cache file rehydrated from the
// container label record is the fallback after a reinstall.
func (a *Agent) tunnelToken(stackID string) string {
	if token := strings.TrimSpace(a.readTunnelTokens()[stackID]); token != "" {
		return token
	}
	dir, err := a.Stacks.stackPath(stackID)
	if err != nil {
		return ""
	}
	data, err := os.ReadFile(filepath.Join(dir, ".tunnel-token"))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(data))
}

// dropTunnelToken forgets a token once sharing is removed or the stack is
// deleted, so a copy of the data volume does not keep a live tunnel secret.
func (a *Agent) dropTunnelToken(stackID string) {
	tokens := a.readTunnelTokens()
	if _, ok := tokens[stackID]; ok {
		delete(tokens, stackID)
		_ = a.writeTunnelTokens(tokens)
	}
	if dir, err := a.Stacks.stackPath(stackID); err == nil {
		_ = os.Remove(filepath.Join(dir, ".tunnel-token"))
	}
}

var errNoTunnelToken = errors.New("this named tunnel has no stored token on the node; paste the token again")
