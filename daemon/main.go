// Command yantr is the node agent: it manages Podman compose stacks on this
// machine and talks to the yantr panel over encrypted Rabta relay events.
package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/besoeasy/yantr/daemon/agent"
	"github.com/besoeasy/yantr/daemon/podman"
	"github.com/besoeasy/yantr/daemon/rabta"
)

var (
	version = "0.1.0"
	// buildTimestamp is stamped at image build time with
	// -ldflags "-X main.buildTimestamp=<release timestamp>". It is the UTC
	// release timestamp (YYYYMMDDHHMMSS, Unix seconds or RFC3339), so the
	// panel can tell how old a node image is and whether it is still
	// updating.
	buildTimestamp = ""
)

const nodePort = "2468"

// buildTimeUnix normalizes the stamped release timestamp to Unix seconds.
// Zero means an unstamped development build.
func buildTimeUnix() int64 {
	raw := strings.TrimSpace(buildTimestamp)
	if raw == "" {
		return 0
	}
	if len(raw) == 14 {
		if ts, err := time.Parse("20060102150405", raw); err == nil {
			return ts.UTC().Unix()
		}
	}
	if n, err := strconv.ParseInt(raw, 10, 64); err == nil {
		if n > 1e12 {
			return n / 1000
		}
		return n
	}
	if ts, err := time.Parse(time.RFC3339, raw); err == nil {
		return ts.UTC().Unix()
	}
	return 0
}

func main() {
	dataDir := "/data"
	name := strings.TrimSpace(os.Getenv("NAME"))
	adminKey := strings.TrimSpace(os.Getenv("PUBLIC_KEY"))

	bootstrap, err := parseBootstrapNodes(os.Getenv("BOOTSTRAP_NODES"))
	if err != nil {
		log.Fatalf("yantr: %v", err)
	}
	cfg, err := loadRelayStartup(dataDir, bootstrap)
	if err != nil {
		log.Fatalf("yantr: %v", err)
	}
	if adminKey == "" {
		log.Fatalf("yantr: PUBLIC_KEY is required (panel public key); refusing to start")
	}
	// Relay selection is keyed by the admin public key. Drop an active relay
	// persisted by an older selection key so the panel and node agree again.
	if cfg.ActiveRelay != "" && cfg.SelectionKey != strings.ToLower(adminKey) {
		cfg.ActiveRelay = ""
	}
	if podman.HostSocket() == "" {
		log.Printf("yantr: warning: HOST_PODMAN_SOCKET is not set; templates using ${HOST_PODMAN_SOCKET} will not mount the host Podman socket")
	}
	relays := rabta.NewPool(cfg.Relays)
	if cfg.ActiveRelay != "" {
		relays.SetActiveRelay(cfg.ActiveRelay)
	}
	log.Printf("yantr: %d relay(s) at rev %d: %s", len(cfg.Relays), cfg.RelayRev, strings.Join(cfg.Relays, ", "))
	if len(bootstrap) > 0 {
		log.Printf("yantr: %d bootstrap fallback relay(s)", len(bootstrap))
	}
	relayConfigPath := filepath.Join(dataDir, relayConfigFilename)

	a, err := agent.New(agent.Config{
		DataDir:         dataDir,
		Name:            name,
		Version:         version,
		BuildTime:       buildTimeUnix(),
		AdminPubHex:     adminKey,
		Relays:          relays,
		RelayRev:        cfg.RelayRev,
		RelayConfigPath: relayConfigPath,
		BootstrapNodes:  bootstrap,
		StateTTL:        agent.DefaultStateTTL,
	})
	if err != nil {
		log.Fatalf("yantr: init: %v", err)
	}
	if a.Admin == "" {
		log.Fatalf("yantr: PUBLIC_KEY is required (panel public key); refusing to start")
	}
	log.Printf("yantr: node %s (%s), data %s, active relay %s", a.Name, a.ID.Fingerprint(), dataDir, a.ActiveRelay())

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	agentDone := make(chan error, 1)
	go func() { agentDone <- a.Run(ctx) }()

	srv := &http.Server{
		Addr:              ":" + nodePort,
		Handler:           agent.Handler(a),
		ReadHeaderTimeout: 10 * time.Second,
	}

	srvErr := make(chan error, 1)
	go func() {
		log.Printf("yantr: node page on http://0.0.0.0:%s", nodePort)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			srvErr <- err
		}
		close(srvErr)
	}()

	select {
	case <-ctx.Done():
	case err := <-srvErr:
		if err != nil {
			log.Printf("yantr: http: %v", err)
		}
	case err := <-agentDone:
		if err != nil {
			log.Printf("yantr: agent: %v", err)
		}
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = srv.Shutdown(shutdownCtx)
	log.Printf("yantr: stopped")
}
