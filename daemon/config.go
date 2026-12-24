package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/besoeasy/yantr/daemon/rabta"
)

const relayConfigFilename = "relays.json"

// loadRelayStartup resolves the node's initial relay configuration. The
// UI-synced persisted file is authoritative; BOOTSTRAP_NODES is only the
// first-boot seed and discovery fallback. Startup fails when neither exists.
func loadRelayStartup(dataDir string, bootstrap []string) (rabta.Config, error) {
	path := filepath.Join(dataDir, relayConfigFilename)
	cfg, err := rabta.LoadConfig(path)
	if err == nil {
		return cfg, nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return rabta.Config{}, err
	}
	if len(bootstrap) == 0 {
		return rabta.Config{}, errors.New("BOOTSTRAP_NODES is required until the panel syncs a relay list; set comma-separated relay URLs (for example https://rabta.space,https://rabta.yantr.org)")
	}
	return rabta.Config{RelayRev: 0, Relays: append([]string(nil), bootstrap...)}, nil
}

func parseBootstrapNodes(raw string) ([]string, error) {
	relays, err := rabta.ParseRelayList(raw)
	if err != nil {
		return nil, fmt.Errorf("BOOTSTRAP_NODES: %w", err)
	}
	return relays, nil
}
