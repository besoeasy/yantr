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
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/besoeasy/yantr/core/agent"
	"github.com/besoeasy/yantr/core/rabta"
)

var version = "0.1.0"

func envOr(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func envSeconds(key string, fallback time.Duration) time.Duration {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return fallback
	}
	if secs, err := strconv.Atoi(v); err == nil && secs > 0 {
		return time.Duration(secs) * time.Second
	}
	if d, err := time.ParseDuration(v); err == nil && d > 0 {
		return d
	}
	return fallback
}

func main() {
	dataDir := envOr("DATA", "/data")
	port := envOr("PORT", "2468")
	name := strings.TrimSpace(os.Getenv("NAME"))
	adminKey := envOr("PUBLIC_KEY", os.Getenv("YANTR_ADMIN_PUBLIC_KEY"))

	relayURLs, err := requireRelays(os.Getenv("RABTA"))
	if err != nil {
		log.Printf("yantr: %v", err)
		log.Printf("yantr: no relay configured, shutting down")
		return
	}
	relays := rabta.NewPool(relayURLs)
	if adminKey == "" {
		log.Printf("yantr: PUBLIC_KEY is not set; relay disabled, serving node page only")
	} else {
		urls := relays.Relays()
		log.Printf("yantr: %d relay(s): %s", len(urls), strings.Join(urls, ", "))
	}

	a, err := agent.New(agent.Config{
		DataDir:       dataDir,
		Name:          name,
		Version:       version,
		AdminPubHex:   adminKey,
		Relays:        relays,
		PollInterval:  envSeconds("POLL_INTERVAL", agent.DefaultPollInterval),
		StateInterval: envSeconds("STATE_INTERVAL", agent.DefaultStateInterval),
		StateTTL:      agent.DefaultStateTTL,
	})
	if err != nil {
		log.Fatalf("yantr: init: %v", err)
	}
	log.Printf("yantr: node %s (%s), data %s", a.Name, a.ID.Fingerprint(), dataDir)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	agentDone := make(chan error, 1)
	go func() { agentDone <- a.Run(ctx) }()

	srv := &http.Server{
		Addr:              ":" + port,
		Handler:           agent.Handler(a),
		ReadHeaderTimeout: 10 * time.Second,
	}

	srvErr := make(chan error, 1)
	go func() {
		log.Printf("yantr: node page on http://0.0.0.0:%s", port)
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
