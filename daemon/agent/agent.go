// Package agent implements the yantr node worker.
package agent

import (
	"context"
	"fmt"
	"log"
	"math/rand/v2"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"github.com/besoeasy/yantr/daemon/identity"
	"github.com/besoeasy/yantr/daemon/rabta"
	"github.com/besoeasy/yantr/daemon/secure"
)

const (
	// State is published on boot and when the node changes shape, then backs
	// off to a slow heartbeat. The heartbeat keeps the node discoverable and
	// the retained history warm; on-demand reads use state.get.
	// Metrics are sampled locally at this rate so an on-demand snapshot has a
	// current CPU reading instead of an average since the last request. This
	// never publishes anything.
	metricsSampleInterval = 5 * time.Second
	// Keep published events short-lived so Rabta pressure eviction
	// (reclaimable_bytes * remaining_hours) does not target them first, while
	// staying safely above the relay's >60s minimum TTL. The node persists its
	// own seven-day vitals rollups on disk for history.get.
	DefaultStateTTL = StateTipTTL
	ResultTTL       = 10 * time.Minute
	StackResultTTL  = 30 * time.Minute
	maxSeenIDs      = 500
)

// Config configures an Agent.
type Config struct {
	DataDir         string
	Name            string
	Version         string
	BuildTime       int64
	AdminPubHex     string
	Relays          *rabta.Pool
	RelayRev        int64
	RelayConfigPath string
	BootstrapNodes  []string
	Podman          Podman
	Compose         ComposeRunner
	StateTTL        time.Duration
	Logf            func(format string, args ...any)
	// TunnelStarter overrides the tunnel container runner (tests).
	TunnelStarter tunnelStarterFunc
}

// Agent is the node worker: it polls encrypted commands and publishes state.
type Agent struct {
	ID        *identity.Identity
	Admin     string
	Name      string
	Version   string
	BuildTime int64
	DataDir   string
	Relays    *rabta.Pool

	relayMu         sync.RWMutex
	relayPersistMu  sync.Mutex
	relayRev        int64
	relayConfigPath string
	bootstrapRelays []string

	networkMu sync.RWMutex
	network   NetworkSettings

	Podman   Podman
	Compose  ComposeRunner
	Stacks   *StackStore
	browsers *browserRegistry

	StateTTL time.Duration
	logf     func(format string, args ...any)

	adaptive  adaptivePolicy
	stateKick chan struct{}
	metrics   *hostMetricsCollector
	stats     *statsCache

	mu  sync.Mutex
	seq int64

	opMu        sync.Mutex
	op          *StackOp
	opPubMu     sync.Mutex
	opPubAt     time.Time
	stateLoopOn atomic.Bool
	seen        map[string]bool
	seenOrder   []string
	lastState   *State

	// Mutating commands run one at a time on a background worker so a long
	// stack action does not block reads (state.get, ping, logs) behind it.
	mutMu      sync.Mutex
	mutQueue   []Command
	mutRunning bool

	// Vitals history served by history.get: recent 5s samples in memory and
	// seven days of one-minute rollups restored from disk on boot.
	histMu     sync.Mutex
	hist       []HistorySample
	histRollup []HistorySample

	// Secure protocol v2 sessions and handshake state.
	secMu                sync.Mutex
	secIdentity          *secure.Identity
	sessions             map[string]*secure.Session
	activeSID            string
	pendingHandshakes    map[string]pendingHandshake
	handshakeSentAt      time.Time
	seenEventOrder       []string
	stateCacheMu         sync.Mutex
	stateDataIDs         []string
	stateDataSID         string
	stateDataFingerprint stateFingerprint
	stateDataAt          time.Time
	haveStateData        bool

	// Internet sharing (see proxy.go).
	proxyMu       sync.Mutex
	tunnelMu      sync.Mutex
	tunnelProcs   map[string]*tunnelProc
	tunnelRetryMu sync.Mutex
	tunnelRetry   map[string]*tunnelRetryState
	cloudflaredOK bool
	tunnelStarter tunnelStarterFunc
	baseCtx       context.Context
	baseCancel    context.CancelFunc
}

func New(cfg Config) (*Agent, error) {
	if cfg.DataDir == "" {
		cfg.DataDir = "/data"
	}
	if err := os.MkdirAll(cfg.DataDir, 0o700); err != nil {
		return nil, err
	}
	id, err := identity.LoadOrCreate(cfg.DataDir)
	if err != nil {
		return nil, err
	}
	a := &Agent{
		ID:                id,
		Name:              cfg.Name,
		Version:           cfg.Version,
		BuildTime:         cfg.BuildTime,
		DataDir:           cfg.DataDir,
		Relays:            cfg.Relays,
		Podman:            cfg.Podman,
		Compose:           cfg.Compose,
		StateTTL:          cfg.StateTTL,
		stateKick:         make(chan struct{}, 1),
		seen:              map[string]bool{},
		browsers:          newBrowserRegistry(),
		logf:              cfg.Logf,
		metrics:           newHostMetricsCollector(),
		stats:             newStatsCache(),
		sessions:          map[string]*secure.Session{},
		pendingHandshakes: map[string]pendingHandshake{},
	}
	if a.Name == "" {
		a.Name = hostHostname()
	}
	if a.logf == nil {
		a.logf = log.Printf
	}
	secID, err := secure.IdentityFromEd25519Seed(id.SeedHex)
	if err != nil {
		return nil, fmt.Errorf("secure identity: %w", err)
	}
	a.secIdentity = secID
	a.loadNetworkSettings()
	a.relayRev = cfg.RelayRev
	a.relayConfigPath = cfg.RelayConfigPath
	if a.relayConfigPath == "" {
		a.relayConfigPath = filepath.Join(a.DataDir, "relays.json")
	}
	a.bootstrapRelays = append([]string(nil), cfg.BootstrapNodes...)
	if a.StateTTL <= 0 {
		a.StateTTL = DefaultStateTTL
	}
	if a.Podman == nil {
		a.Podman = NewSystemPodman()
	}
	if a.Compose == nil {
		a.Compose = NewSystemCompose()
	}
	a.Stacks = NewStackStore(cfg.DataDir, a.Compose)
	a.Stacks.Podman = a.Podman
	a.Stacks.TunnelToken = a.tunnelToken

	// Internet sharing setup: tunnels run as cloudflared containers through
	// the node's Podman socket (see system_tunnel.go), so no binary ships in
	// the agent image.
	a.tunnelProcs = map[string]*tunnelProc{}
	a.baseCtx, a.baseCancel = context.WithCancel(context.Background())
	if cfg.TunnelStarter != nil {
		a.tunnelStarter = cfg.TunnelStarter
	} else {
		a.tunnelStarter = defaultTunnelStarter(a.Podman, a.logf)
	}
	a.cloudflaredOK = true

	if cfg.AdminPubHex != "" {
		admin, err := normalizeAdminKey(cfg.AdminPubHex)
		if err != nil {
			return nil, fmt.Errorf("PUBLIC_KEY: %w", err)
		}
		a.Admin = admin
	} else if a.Relays != nil {
		a.Relays.SetNodeKey(id.PubHex)
	}
	if a.Relays != nil {
		if a.Admin != "" {
			// Relay selection is shared across the panel and all its nodes so
			// the whole fleet converges on the same sticky active relay.
			a.Relays.SetNodeKey(a.Admin)
		}
		if len(a.bootstrapRelays) > 0 {
			a.Relays.SetFallbackRelays(a.bootstrapRelays)
		}
		a.Relays.SetOnActiveChange(a.onActiveRelayChange)
	}
	a.loadWatermark()
	a.initHistory(time.Now())
	if a.Relays != nil && len(a.Relays.Relays()) > 0 {
		if err := a.persistRelayConfig(); err != nil {
			a.logf("yantr: persist relay config: %v", err)
		}
	}
	return a, nil
}

// ActiveRelay reports the relay currently used by the node.
func (a *Agent) ActiveRelay() string {
	if a == nil || a.Relays == nil {
		return ""
	}
	return a.Relays.ActiveRelay()
}

func (a *Agent) relayRevValue() int64 {
	a.relayMu.RLock()
	defer a.relayMu.RUnlock()
	return a.relayRev
}

func (a *Agent) relayConfigSnapshot() rabta.Config {
	a.relayMu.RLock()
	rev := a.relayRev
	a.relayMu.RUnlock()
	cfg := rabta.Config{RelayRev: rev, Relays: []string{}}
	if a.Relays != nil {
		cfg.Relays = a.Relays.Relays()
		if cfg.Relays == nil {
			cfg.Relays = []string{}
		}
		cfg.ActiveRelay = a.Relays.ActiveRelay()
	}
	return cfg
}

func (a *Agent) persistRelayConfig() error {
	a.relayPersistMu.Lock()
	defer a.relayPersistMu.Unlock()
	cfg := a.relayConfigSnapshot()
	if len(cfg.Relays) == 0 {
		return nil
	}
	path := a.relayConfigPath
	if path == "" {
		path = filepath.Join(a.DataDir, "relays.json")
	}
	return rabta.SaveConfig(path, cfg)
}

func (a *Agent) onActiveRelayChange(relay string) {
	if err := a.persistRelayConfig(); err != nil {
		a.logf("yantr: persist relay config: %v", err)
	}
	if relay != "" {
		a.logf("yantr: active relay %s", relay)
	}
	a.kickState()
}

func (a *Agent) relayReady() bool {
	return a.Relays != nil && a.Relays.Enabled() && a.Admin != ""
}

// Run polls commands and publishes state until ctx is cancelled.
func (a *Agent) Run(ctx context.Context) error {
	defer a.baseCancel()
	a.sweepBrowsers()
	a.sweepTunnels()
	defer a.stopAllBrowsers()
	defer a.stopAllTunnels()
	go a.expiryLoop(ctx)
	go a.metricsLoop(ctx)
	if !a.relayReady() {
		a.logf("yantr: relay disabled (no PUBLIC_KEY); serving node page only")
		// Existing sharing bindings still need expiry enforcement offline.
		go a.tunnelLoop(ctx)
		<-ctx.Done()
		return nil
	}
	var wg sync.WaitGroup
	wg.Add(3)
	go func() {
		defer wg.Done()
		a.stateLoop(ctx)
	}()
	go func() {
		defer wg.Done()
		a.pollLoop(ctx)
	}()
	go func() {
		defer wg.Done()
		a.tunnelLoop(ctx)
	}()
	<-ctx.Done()
	wg.Wait()
	return nil
}

// stateLoop publishes one state on boot (so a new node is discoverable), then
// adapts its heartbeat: structural changes keep it responsive, a stable node
// backs off to a slow heartbeat, and relay errors back off exponentially.
func (a *Agent) stateLoop(ctx context.Context) {
	a.stateLoopOn.Store(true)
	var lastFP stateFingerprint
	haveFP := false
	publish := func() time.Duration {
		pubCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
		defer cancel()
		state := a.Snapshot(pubCtx)
		fp := stateChangeFingerprint(state)
		changed := !haveFP || fp != lastFP
		err := a.publishSnapshot(pubCtx, state)
		if err != nil {
			if ctx.Err() == nil {
				a.logf("yantr: publish state: %v", err)
			}
		} else {
			lastFP = fp
			haveFP = true
		}
		return jitterDelay(a.adaptive.nextState(changed, err), 0.15)
	}
	delay := publish()
	timer := time.NewTimer(delay)
	defer timer.Stop()
	nextAt := time.Now().Add(delay)
	for {
		select {
		case <-ctx.Done():
			return
		case <-a.stateKick:
			target := time.Now().Add(stateKickDelay)
			if target.Before(nextAt) {
				resetTimer(timer, time.Until(target))
				nextAt = target
			}
		case <-timer.C:
			delay = publish()
			nextAt = time.Now().Add(delay)
			timer.Reset(delay)
		}
	}
}

// jitterDelay spreads periodic timers so many nodes do not sync in lockstep.
// Relay selection itself remains deterministic.
func jitterDelay(d time.Duration, fraction float64) time.Duration {
	if d <= 0 || fraction <= 0 {
		return d
	}
	delta := float64(d) * fraction * (rand.Float64()*2 - 1)
	out := time.Duration(float64(d) + delta)
	if out < 0 {
		return 0
	}
	return out
}

func resetTimer(t *time.Timer, d time.Duration) {
	if d < 0 {
		d = 0
	}
	if !t.Stop() {
		select {
		case <-t.C:
		default:
		}
	}
	t.Reset(d)
}

// metricsLoop keeps the CPU counters warm between requests without touching
// the relay, so a requested snapshot reports current usage. It also fills the
// in-memory vitals ring that history.get serves.
func (a *Agent) metricsLoop(ctx context.Context) {
	ticker := time.NewTicker(metricsSampleInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			a.recordHistory(a.metrics.collect())
		}
	}
}

func (a *Agent) pollLoop(ctx context.Context) {
	for {
		commands, err := a.pollOnce(ctx)
		if ctx.Err() != nil {
			return
		}
		if err != nil {
			a.logf("yantr: poll: %v", err)
		}
		active := commands > 0 || a.mutationsBusy() || !a.hasActiveSession()
		delay := jitterDelay(a.adaptive.nextPoll(active, err), 0.2)
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
	}
}

func (a *Agent) kickState() {
	if a.stateKick == nil {
		return
	}
	select {
	case a.stateKick <- struct{}{}:
	default:
	}
}

func (a *Agent) mutationsBusy() bool {
	a.mutMu.Lock()
	defer a.mutMu.Unlock()
	return a.mutRunning || len(a.mutQueue) > 0
}

// Snapshot builds the current node state. Podman errors are reported inside
// Host rather than failing the snapshot.
// nodeDisplayName derives the node's display name from the last 5 hex chars of its public key.
