// Package agent implements the yantr node worker.
package agent

import (
	"context"
	"crypto/ed25519"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math/rand/v2"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/besoeasy/yantr/core/compose"
	"github.com/besoeasy/yantr/core/envelope"
	"github.com/besoeasy/yantr/core/identity"
	"github.com/besoeasy/yantr/core/podman"
	"github.com/besoeasy/yantr/core/rabta"
)

const (
	// State is published on boot and when the node changes shape, then backs
	// off to a slow heartbeat. The heartbeat keeps the node discoverable and
	// the retained history warm; on-demand reads use state.get.
	// Metrics are sampled locally at this rate so an on-demand snapshot has a
	// current CPU reading instead of an average since the last request. This
	// never publishes anything.
	metricsSampleInterval = 5 * time.Second
	// The in-memory vitals ring covers six hours, the same window as the
	// panel's history chart.
	historyWindow = 6 * time.Hour
	// Keep published events short-lived so Rabta pressure eviction
	// (reclaimable_bytes * remaining_hours) does not target them first, while
	// staying safely above the relay's >60s minimum TTL. The node keeps its own
	// six-hour vitals ring in memory for history.get.
	DefaultStateTTL = 30 * time.Minute
	ResultTTL       = 5 * time.Minute
	StackResultTTL  = 15 * time.Minute
	// Overlap when querying yantr/cmd with since so minor clock skew or
	// same-second publishes are never missed.
	cmdSinceOverlapSec = 60
	maxSeenIDs         = 500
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
	VolumeBackups   VolumeBackupRunner
	StateTTL        time.Duration
	Logf            func(format string, args ...any)
	// TunnelStarter overrides the tunnel container runner (tests).
	TunnelStarter tunnelStarterFunc
}

// Agent is the node worker: it polls encrypted commands and publishes state.
type Agent struct {
	ID        *identity.Identity
	Admin     string
	Shared    []byte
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

	Podman        Podman
	Compose       ComposeRunner
	VolumeBackups VolumeBackupRunner
	Stacks        *StackStore
	browsers      *browserRegistry

	StateTTL time.Duration
	logf     func(format string, args ...any)

	adaptive  adaptivePolicy
	stateKick chan struct{}
	metrics   *hostMetricsCollector
	stats     *statsCache

	mu               sync.Mutex
	seq              int64
	lastCmdCreatedAt int64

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

	// In-memory vitals ring served to the panel by history.get.
	histMu sync.Mutex
	hist   []HistorySample

	// Volume backup schedules (see volume_schedule.go).
	backupMu sync.Mutex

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

type persistedState struct {
	Seq              int64    `json:"seq"`
	LastCmdCreatedAt int64    `json:"last_cmd_created_at,omitempty"`
	SeenIDs          []string `json:"seen_ids,omitempty"`
}

// New loads or creates the node identity and prepares the agent.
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
		ID:            id,
		Name:          cfg.Name,
		Version:       cfg.Version,
		BuildTime:     cfg.BuildTime,
		DataDir:       cfg.DataDir,
		Relays:        cfg.Relays,
		Podman:        cfg.Podman,
		Compose:       cfg.Compose,
		VolumeBackups: cfg.VolumeBackups,
		StateTTL:      cfg.StateTTL,
		stateKick:     make(chan struct{}, 1),
		seen:          map[string]bool{},
		browsers:      newBrowserRegistry(),
		logf:          cfg.Logf,
		metrics:       newHostMetricsCollector(),
		stats:         newStatsCache(),
	}
	if a.Name == "" {
		a.Name = hostHostname()
	}
	if a.logf == nil {
		a.logf = log.Printf
	}
	a.loadNetworkSettings()
	a.relayRev = cfg.RelayRev
	a.relayConfigPath = cfg.RelayConfigPath
	if a.relayConfigPath == "" {
		a.relayConfigPath = filepath.Join(a.DataDir, "relays.json")
	}
	a.bootstrapRelays = append([]string(nil), cfg.BootstrapNodes...)
	if a.Relays != nil {
		a.Relays.SetNodeKey(id.PubHex)
		if len(a.bootstrapRelays) > 0 {
			a.Relays.SetFallbackRelays(a.bootstrapRelays)
		}
		a.Relays.SetOnActiveChange(a.onActiveRelayChange)
	}
	if a.StateTTL <= 0 {
		a.StateTTL = DefaultStateTTL
	}
	if a.Podman == nil {
		a.Podman = NewSystemPodman()
	}
	if a.Compose == nil {
		a.Compose = NewSystemCompose()
	}
	if a.VolumeBackups == nil {
		a.VolumeBackups = NewSystemVolumeBackup()
	}
	a.Stacks = NewStackStore(cfg.DataDir, a.Compose)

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
		admin, err := envelope.NormalizeHex(cfg.AdminPubHex)
		if err != nil {
			return nil, fmt.Errorf("PUBLIC_KEY: %w", err)
		}
		seed, err := hex.DecodeString(id.SeedHex)
		if err != nil {
			return nil, err
		}
		adminBytes, err := hex.DecodeString(admin)
		if err != nil {
			return nil, err
		}
		shared, err := envelope.SharedSecret(seed, adminBytes)
		if err != nil {
			return nil, fmt.Errorf("derive shared secret: %w", err)
		}
		a.Admin = admin
		a.Shared = shared
	}
	a.loadWatermark()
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

func (a *Agent) statePath() string {
	return filepath.Join(a.DataDir, "agent-state.json")
}

func (a *Agent) loadWatermark() {
	data, err := os.ReadFile(a.statePath())
	if err != nil {
		return
	}
	var ps persistedState
	if err := json.Unmarshal(data, &ps); err != nil {
		return
	}
	a.seq = ps.Seq
	a.lastCmdCreatedAt = ps.LastCmdCreatedAt
	for _, id := range ps.SeenIDs {
		if id != "" && !a.seen[id] {
			a.seen[id] = true
			a.seenOrder = append(a.seenOrder, id)
		}
	}
}

func (a *Agent) markProcessed(cmd Command) {
	a.mu.Lock()
	if cmd.Seq > a.seq {
		a.seq = cmd.Seq
	}
	if cmd.ID != "" && !a.seen[cmd.ID] {
		a.seen[cmd.ID] = true
		a.seenOrder = append(a.seenOrder, cmd.ID)
		if len(a.seenOrder) > maxSeenIDs {
			drop := a.seenOrder[0]
			a.seenOrder = a.seenOrder[1:]
			delete(a.seen, drop)
		}
	}
	ps := persistedState{
		Seq:              a.seq,
		LastCmdCreatedAt: a.lastCmdCreatedAt,
		SeenIDs:          append([]string(nil), a.seenOrder...),
	}
	a.mu.Unlock()
	if err := writeJSONAtomic(a.statePath(), ps); err != nil {
		a.logf("yantr: could not persist command watermark: %v", err)
	}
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
	go a.backupScheduleLoop(ctx)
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

// recordHistory appends one reading to the ring, keeping the last six hours.
func (a *Agent) recordHistory(m hostSample) {
	sample := HistorySample{
		T:          time.Now().UnixMilli(),
		CPU:        m.CPUPercent,
		Load1:      m.Load1,
		MemTotalKb: m.MemTotalKB,
		MemAvailKb: m.MemAvailableKB,
		DiskTotal:  m.DiskTotalBytes,
		DiskUsed:   m.DiskUsedBytes,
		NetRx:      m.NetRxBytes,
		NetTx:      m.NetTxBytes,
		DiskRead:   m.DiskReadBytes,
		DiskWrite:  m.DiskWriteBytes,
		TempC:      m.TempC,
		FanRPM:     m.FanRPM,
	}
	if m.Pressure != nil && m.Pressure.Ready {
		if m.Pressure.CPU.Ready {
			cpu := m.Pressure.CPU.SomeAvg10
			sample.PsiCpu = &cpu
		}
		if m.Pressure.Mem.Ready {
			mem := m.Pressure.Mem.SomeAvg10
			sample.PsiMem = &mem
		}
		if m.Pressure.IO.Ready {
			io := m.Pressure.IO.SomeAvg10
			sample.PsiIo = &io
		}
	}
	if m.VM != nil && m.VM.Ready {
		in := m.VM.SwapInBps
		out := m.VM.SwapOutBps
		sample.SwapInBps = &in
		sample.SwapOutBps = &out
	}
	limit := int(historyWindow / metricsSampleInterval)
	a.histMu.Lock()
	a.hist = append(a.hist, sample)
	if len(a.hist) > limit {
		a.hist = a.hist[len(a.hist)-limit:]
	}
	a.histMu.Unlock()
}

// historySnapshot returns the ring downsampled to one point per minute for at
// most the last six hours.
func (a *Agent) historySnapshot(minutes int) []HistorySample {
	maxMinutes := int(historyWindow / time.Minute)
	if minutes <= 0 || minutes > maxMinutes {
		minutes = maxMinutes
	}
	cutoff := time.Now().Add(-time.Duration(minutes) * time.Minute).UnixMilli()
	a.histMu.Lock()
	recent := make([]HistorySample, 0, len(a.hist))
	for _, sample := range a.hist {
		if sample.T >= cutoff {
			recent = append(recent, sample)
		}
	}
	a.histMu.Unlock()
	return downsampleHistory(recent, time.Minute)
}

// downsampleHistory keeps the newest sample of each bucket so the panel gets
// six hours at minute resolution instead of 4320 raw readings.
func downsampleHistory(samples []HistorySample, step time.Duration) []HistorySample {
	stepMs := step.Milliseconds()
	if stepMs <= 0 {
		return samples
	}
	out := make([]HistorySample, 0, len(samples))
	bucket := int64(-1)
	for _, sample := range samples {
		b := sample.T / stepMs
		if b == bucket && len(out) > 0 {
			out[len(out)-1] = sample
			continue
		}
		bucket = b
		out = append(out, sample)
	}
	return out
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
		active := commands > 0 || a.mutationsBusy()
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
func (a *Agent) Snapshot(ctx context.Context) *State {
	host := a.hostInfo(ctx)
	containers, err := a.Podman.Containers(ctx)
	if err != nil {
		if host.PodmanError == "" {
			host.PodmanError = err.Error()
		}
		host.PodmanOK = false
		containers = []ContainerInfo{}
	}
	if containers == nil {
		containers = []ContainerInfo{}
	}
	a.attachContainerStats(ctx, containers)
	stacks, _ := a.Stacks.List()
	annotateStacks(stacks, containers)
	bindings := a.allProxyBindings()
	var tunnels []TunnelInfo
	for i := range stacks {
		if b, ok := bindings[stacks[i].ID]; ok {
			ti := a.tunnelInfoFor(stacks[i].ID, b)
			stacks[i].Proxy = ti
			// Keep cloudflared log lines only on stacks[].proxy so State does
			// not serialize the same up-to-20KB buffer twice per tunnel.
			summary := *ti
			summary.Lines = nil
			tunnels = append(tunnels, summary)
		}
	}
	relayRev := a.relayRevValue()
	relays := []string{}
	activeRelay := ""
	if a.Relays != nil {
		if list := a.Relays.Relays(); list != nil {
			relays = list
		}
		activeRelay = a.Relays.ActiveRelay()
	}
	state := &State{
		RelayRev:        relayRev,
		Relays:          relays,
		ActiveRelay:     activeRelay,
		NodeID:          a.ID.PubHex,
		NodeName:        a.Name,
		Fingerprint:     a.ID.Fingerprint(),
		Version:         a.Version,
		BuildTime:       a.BuildTime,
		UpdatedAt:       nowUnix(),
		Host:            host,
		Containers:      containers,
		Stacks:          stacks,
		Browsers:        a.reconcileBrowsers(ctx),
		Tunnels:         tunnels,
		CloudflaredOK:   a.cloudflaredOK,
		BackupSchedules: a.backupSchedulesSnapshot(),
		Op:              a.opSnapshot(),
	}
	a.mu.Lock()
	a.lastState = state
	a.mu.Unlock()
	return state
}

// LastState returns the most recent snapshot, building one if none exists.
func (a *Agent) LastState(ctx context.Context) *State {
	a.mu.Lock()
	s := a.lastState
	a.mu.Unlock()
	if s != nil {
		return s
	}
	return a.Snapshot(ctx)
}

func annotateStacks(stacks []StackInfo, containers []ContainerInfo) {
	byProject := map[string][]ContainerInfo{}
	for _, c := range containers {
		if c.Stack != "" {
			byProject[c.Stack] = append(byProject[c.Stack], c)
		}
	}
	for i := range stacks {
		list := byProject[stacks[i].ProjectName]
		stacks[i].Containers = len(list)
		running := 0
		for _, c := range list {
			if strings.EqualFold(c.State, "running") {
				running++
			}
		}
		stacks[i].Running = running
		switch {
		case len(list) == 0:
			stacks[i].Status = "stopped"
		case running == len(list):
			stacks[i].Status = "running"
		case running == 0:
			stacks[i].Status = "stopped"
		default:
			stacks[i].Status = "partial"
		}
	}
}

// hostHostname prefers the host's hostname over the container's own when the
// host root is mounted. The agent container normally uses the default Podman
// network so only port 2468 is published, which means os.Hostname would return
// the container ID instead of the machine name the panel links to.
func hostHostname() string {
	for _, path := range []string{"/host/proc/sys/kernel/hostname", "/host/etc/hostname"} {
		if b, err := os.ReadFile(path); err == nil {
			if name := strings.TrimSpace(string(b)); name != "" {
				return name
			}
		}
	}
	host, _ := os.Hostname()
	return host
}

func (a *Agent) hostInfo(ctx context.Context) HostInfo {
	detected := hostHostname()
	host := a.Name
	if host == "" {
		host = detected
	}
	net := a.networkSnapshot()
	if net.Hostname != "" {
		host = net.Hostname
	}
	h := HostInfo{
		Hostname:         host,
		DetectedHostname: detected,
		HostnameOverride: net.Hostname,
		LANIP:            net.LANIP,
		InternetIP:       net.InternetIP,
		OS:               runtime.GOOS,
		Arch:             runtime.GOARCH,
		CPUs:             runtime.NumCPU(),
		HostPodmanSocket: podman.HostSocket(),
		AutoUpdate:       strings.TrimSpace(os.Getenv("AUTO_UPDATE")),
	}
	m := a.metrics.collect()
	if m.CPUs > 0 {
		h.CPUs = m.CPUs
	}
	h.OSName = m.OSName
	h.Kernel = m.Kernel
	h.CPUModel = m.CPUModel
	h.CPUPercent = m.CPUPercent
	h.Load1 = m.Load1
	h.Load5 = m.Load5
	h.Load15 = m.Load15
	h.UptimeSec = m.UptimeSec
	h.MemTotalKB = m.MemTotalKB
	h.MemAvailableKB = m.MemAvailableKB
	h.SwapTotalKB = m.SwapTotalKB
	h.SwapUsedKB = m.SwapUsedKB
	h.CachedKB = m.CachedKB
	h.DiskMount = m.DiskMount
	h.DiskFS = m.DiskFS
	h.DiskTotalBytes = m.DiskTotalBytes
	h.DiskUsedBytes = m.DiskUsedBytes
	h.DiskFreeBytes = m.DiskFreeBytes
	h.DiskReadBytes = m.DiskReadBytes
	h.DiskWriteBytes = m.DiskWriteBytes
	h.NetRxBytes = m.NetRxBytes
	h.NetTxBytes = m.NetTxBytes
	h.NetInterfaces = m.NetInterfaces
	h.Disks = m.Disks
	h.DiskIODevices = m.DiskIODevices
	h.TempC = m.TempC
	h.FanRPM = m.FanRPM
	h.Sensors = m.Sensors
	h.Pressure = m.Pressure
	h.GPUs = m.GPUs
	h.VM = m.VM
	h.Board = m.Board

	infoCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	if info, err := a.Podman.Info(infoCtx); err != nil {
		h.PodmanOK = false
		h.PodmanError = err.Error()
	} else {
		h.PodmanOK = true
		h.PodmanVersion = info.Version
		h.PodmanInfo = &info
	}
	return h
}

// PublishState snapshots the node and publishes an encrypted state event.
func (a *Agent) PublishState(ctx context.Context) error {
	if !a.relayReady() {
		return errors.New("relay not configured")
	}
	return a.publishSnapshot(ctx, a.Snapshot(ctx))
}

func (a *Agent) publishSnapshot(ctx context.Context, state *State) error {
	if !a.relayReady() {
		return errors.New("relay not configured")
	}
	labels := []string{protocolVersion, "admin:" + a.Admin, "type:state"}
	ev, err := a.buildEncryptedEvent(a.ID.PrivateKey, StateCollection, labels, a.StateTTL, state)
	if err != nil {
		return err
	}
	return a.Relays.Publish(ctx, ev)
}

func (a *Agent) buildEncryptedEvent(priv ed25519.PrivateKey, collection string, labels []string, ttl time.Duration, plaintext any) (rabta.Event, error) {
	raw, err := json.Marshal(plaintext)
	if err != nil {
		return rabta.Event{}, err
	}
	payload, err := envelope.Encrypt(a.Shared, raw)
	if err != nil {
		return rabta.Event{}, err
	}
	now := time.Now().Unix()
	ev := rabta.Event{
		Collection: collection,
		CreatedAt:  now,
		ExpiresAt:  now + int64(ttl.Seconds()),
		Labels:     labels,
		Blobs:      []string{},
		Data: map[string]any{
			"v":          payload.V,
			"nonce":      payload.Nonce,
			"ciphertext": payload.Ciphertext,
		},
	}
	return rabta.Sign(priv, ev)
}

// PollOnce fetches pending commands, executes them in seq order and publishes
// their results.
func (a *Agent) PollOnce(ctx context.Context) error {
	_, err := a.pollOnce(ctx)
	return err
}

// pollOnce reports how many new commands were found so the poll loop can
// shorten its next wait while the node is active.
func (a *Agent) pollOnce(ctx context.Context) (int, error) {
	if !a.relayReady() {
		return 0, nil
	}
	a.mu.Lock()
	lastCreatedAt := a.lastCmdCreatedAt
	a.mu.Unlock()
	var since int64
	if lastCreatedAt > 0 {
		since = lastCreatedAt - cmdSinceOverlapSec
		if since < 1 {
			since = 1
		}
	}
	events, err := a.Relays.Query(ctx, rabta.Filter{
		Collection: CmdCollection,
		Owner:      "ed25519:" + a.Admin,
		Labels:     []string{protocolVersion, "to:" + a.ID.PubHex},
		Since:      since,
		Limit:      100,
	})
	if err != nil {
		return 0, err
	}
	var commands []Command
	maxCreatedAt := lastCreatedAt
	for _, ev := range events {
		if err := rabta.Verify(ev, a.Admin); err != nil {
			a.logf("yantr: ignoring command event %s: %v", short(ev.ID), err)
			continue
		}
		if ev.CreatedAt > maxCreatedAt {
			maxCreatedAt = ev.CreatedAt
		}
		payload, err := envelope.PayloadFromData(ev.Data)
		if err != nil {
			continue
		}
		plain, err := envelope.Decrypt(a.Shared, payload)
		if err != nil {
			continue
		}
		var cmd Command
		if err := json.Unmarshal(plain, &cmd); err != nil {
			continue
		}
		if cmd.ID == "" {
			cmd.ID = ev.ID
		}
		if cmd.Seq <= 0 {
			continue
		}
		a.mu.Lock()
		_, seen := a.seen[cmd.ID]
		lastSeq := a.seq
		a.mu.Unlock()
		if seen || cmd.Seq <= lastSeq {
			continue
		}
		commands = append(commands, cmd)
	}
	if maxCreatedAt > lastCreatedAt {
		a.mu.Lock()
		if maxCreatedAt > a.lastCmdCreatedAt {
			a.lastCmdCreatedAt = maxCreatedAt
		}
		a.mu.Unlock()
	}
	if len(commands) == 0 {
		return 0, nil
	}
	sort.SliceStable(commands, func(i, j int) bool {
		if commands[i].Seq != commands[j].Seq {
			return commands[i].Seq < commands[j].Seq
		}
		return commands[i].ID < commands[j].ID
	})
	for _, cmd := range commands {
		a.markProcessed(cmd)
		if staleCommand(cmd) {
			continue
		}
		a.dispatchCommand(ctx, cmd)
	}
	return len(commands), nil
}

// readOnlyCommand reports whether a command only observes the node. Reads run
// immediately, even while a long mutation is in progress.
func readOnlyCommand(name string) bool {
	switch name {
	case "ping", "state.get", "history.get", "containers.list", "container.logs",
		"container.stats", "container.inspect", "stack.list", "stack.validate",
		"stack.get", "volumes.list", "images.list", "volume.backup.list",
		"system.info", "ports.suggest", "ports.used":
		return true
	}
	return false
}

// dispatchCommand runs reads inline and queues everything that changes the
// node on a single serial worker, preserving mutation order.
func (a *Agent) dispatchCommand(ctx context.Context, cmd Command) {
	if readOnlyCommand(cmd.Cmd) {
		a.executeAndPublish(ctx, cmd)
		return
	}
	a.mutMu.Lock()
	a.mutQueue = append(a.mutQueue, cmd)
	if a.mutRunning {
		a.mutMu.Unlock()
		return
	}
	a.mutRunning = true
	a.mutMu.Unlock()
	go a.drainMutations()
}

func (a *Agent) drainMutations() {
	for {
		a.mutMu.Lock()
		if len(a.mutQueue) == 0 {
			a.mutRunning = false
			a.mutMu.Unlock()
			return
		}
		cmd := a.mutQueue[0]
		a.mutQueue = a.mutQueue[1:]
		a.mutMu.Unlock()
		a.executeAndPublish(a.baseCtx, cmd)
		a.kickState()
	}
}

// panelWait mirrors how long the panel waits for a result: stack actions get
// ten minutes, everything else 45 seconds (see sendCommand in the UI).
func panelWait(cmd string) time.Duration {
	if strings.HasPrefix(cmd, "stack.") {
		return 10 * time.Minute
	}
	return 45 * time.Second
}

// staleCommand reports whether a command waited in the relay queue so long
// that the panel that sent it stopped waiting. Such commands are consumed
// without executing: a remove or delete queued while the node was offline must
// not run an hour later.
func staleCommand(cmd Command) bool {
	if cmd.Ts <= 0 {
		return false
	}
	return time.Since(time.Unix(cmd.Ts, 0)) > panelWait(cmd.Cmd)
}

func resultTTL(cmd string) time.Duration {
	if strings.HasPrefix(cmd, "stack.") {
		return StackResultTTL
	}
	return ResultTTL
}

func commandTimeout(cmd string) time.Duration {
	switch cmd {
	case "stack.deploy", "stack.duplicate", "stack.update", "stack.redeploy", "stack.delete", "stack.down", "stack.up", "stack.restart", "stack.pull":
		return 30 * time.Minute
	case "proxy.set", "proxy.remove", "volume.browse", "volume.export", "volume.import", "volume.backup.run", "volume.backup.schedule", "volume.backup.list", "volume.backup.remove", "images.purge", "volumes.purge", "images.remove", "volumes.remove":
		return 5 * time.Minute
	case "volumes.list", "images.list":
		return 2 * time.Minute
	default:
		return 45 * time.Second
	}
}

func (a *Agent) executeAndPublish(ctx context.Context, cmd Command) {
	runCtx, cancel := context.WithTimeout(ctx, commandTimeout(cmd.Cmd))
	defer cancel()
	result := CommandResult{ID: cmd.ID}
	value, err := a.handleCommand(runCtx, cmd)
	if err != nil {
		result.OK = false
		result.Error = err.Error()
	} else {
		result.OK = true
		result.Result = value
	}
	labels := []string{protocolVersion, "admin:" + a.Admin, "to:" + a.Admin}
	if validLabel("cmd:" + cmd.ID) {
		labels = append(labels, "cmd:"+cmd.ID)
	}
	ev, err := a.buildEncryptedEvent(a.ID.PrivateKey, ResultCollection, labels, resultTTL(cmd.Cmd), result)
	if err != nil {
		a.logf("yantr: build result for %s: %v", short(cmd.ID), err)
		return
	}
	if cmd.Cmd == "container.logs" && result.OK {
		if ev, err = a.fitLogsResultEvent(labels, resultTTL(cmd.Cmd), result, ev); err != nil {
			a.logf("yantr: fit logs result for %s: %v", short(cmd.ID), err)
			return
		}
	}
	pubCtx, pubCancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer pubCancel()
	if err := a.Relays.Publish(pubCtx, ev); err != nil {
		a.logf("yantr: publish result for %s: %v", short(cmd.ID), err)
	}
}

type idArgs struct {
	ID string `json:"id"`
}

type logsArgs struct {
	ID         string `json:"id"`
	Tail       int    `json:"tail"`
	Timestamps bool   `json:"timestamps"`
}

type deployArgs struct {
	ID            string                 `json:"id"`
	Compose       string                 `json:"compose"`
	Env           map[string]string      `json:"env"`
	ExpiresIn     int                    `json:"expires_in,omitempty"`
	PortOverrides []compose.PortOverride `json:"port_overrides,omitempty"`
}

type volumeBackupArgs struct {
	Volume string `json:"volume"`
	Path   string `json:"path"`
	File   string `json:"file"`
}

type volumeBackupScheduleArgs struct {
	Volume        string `json:"volume"`
	IntervalHours int    `json:"interval_hours"`
	Retention     int    `json:"retention"`
	Enabled       bool   `json:"enabled"`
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

func (a *Agent) handleCommand(ctx context.Context, cmd Command) (any, error) {
	switch cmd.Cmd {
	case "ping":
		return map[string]any{"pong": true, "node": a.ID.PubHex, "time": nowUnix()}, nil

	case "state.get":
		return a.Snapshot(ctx), nil

	case "history.get":
		var args struct {
			Minutes int `json:"minutes"`
		}
		if hasOptionalArgs(cmd.Args) {
			if err := decodeArgs(cmd.Args, &args); err != nil {
				return nil, err
			}
		}
		return a.historySnapshot(args.Minutes), nil

	case "containers.list":
		list, err := a.Podman.Containers(ctx)
		if err != nil {
			return nil, err
		}
		if list == nil {
			list = []ContainerInfo{}
		}
		return list, nil

	case "container.start":
		var args idArgs
		if err := decodeArgs(cmd.Args, &args); err != nil {
			return nil, err
		}
		id, err := requireID(args.ID)
		if err != nil {
			return nil, err
		}
		return map[string]any{"id": id, "status": "started"}, a.Podman.Start(ctx, id)

	case "container.stop":
		var args idArgs
		if err := decodeArgs(cmd.Args, &args); err != nil {
			return nil, err
		}
		id, err := requireID(args.ID)
		if err != nil {
			return nil, err
		}
		return map[string]any{"id": id, "status": "stopped"}, a.Podman.Stop(ctx, id)

	case "container.restart":
		var args idArgs
		if err := decodeArgs(cmd.Args, &args); err != nil {
			return nil, err
		}
		id, err := requireID(args.ID)
		if err != nil {
			return nil, err
		}
		return map[string]any{"id": id, "status": "restarted"}, a.Podman.Restart(ctx, id)

	case "container.remove":
		var args idArgs
		if err := decodeArgs(cmd.Args, &args); err != nil {
			return nil, err
		}
		id, err := requireID(args.ID)
		if err != nil {
			return nil, err
		}
		return map[string]any{"id": id, "status": "removed"}, a.Podman.Remove(ctx, id)

	case "container.logs":
		var args logsArgs
		if err := decodeArgs(cmd.Args, &args); err != nil {
			return nil, err
		}
		id, err := requireID(args.ID)
		if err != nil {
			return nil, err
		}
		logs, err := a.Podman.Logs(ctx, id, args.Tail, args.Timestamps)
		if err != nil {
			return nil, err
		}
		return map[string]any{"id": id, "logs": logs}, nil

	case "container.inspect":
		var args idArgs
		if err := decodeArgs(cmd.Args, &args); err != nil {
			return nil, err
		}
		id, err := requireID(args.ID)
		if err != nil {
			return nil, err
		}
		detail, err := a.Podman.Inspect(ctx, id)
		if err != nil {
			return nil, err
		}
		if detail.ID == "" {
			detail.ID = id
		}
		return detail, nil

	case "container.stats":
		var args idArgs
		if err := decodeArgs(cmd.Args, &args); err != nil {
			return nil, err
		}
		id, err := requireID(args.ID)
		if err != nil {
			return nil, err
		}
		stats, err := a.Podman.Stats(ctx, id)
		if err != nil {
			return nil, err
		}
		stats.ID = id
		return stats, nil

	case "stack.list":
		stacks, err := a.Stacks.List()
		if err != nil {
			return nil, err
		}
		if containers, err := a.Podman.Containers(ctx); err == nil {
			annotateStacks(stacks, containers)
		}
		return stacks, nil

	case "stack.validate":
		var args deployArgs
		if err := decodeArgs(cmd.Args, &args); err != nil {
			return nil, err
		}
		if strings.TrimSpace(args.Compose) == "" {
			return nil, errors.New("compose content is required")
		}
		return a.Stacks.Validate(args.Compose)

	case "stack.get":
		var args idArgs
		if err := decodeArgs(cmd.Args, &args); err != nil {
			return nil, err
		}
		id := strings.TrimSpace(args.ID)
		if id == "" {
			return nil, errors.New("stack id is required")
		}
		return a.Stacks.Files(id)

	case "stack.update":
		var args idArgs
		if err := decodeArgs(cmd.Args, &args); err != nil {
			return nil, err
		}
		id := strings.TrimSpace(args.ID)
		if id == "" {
			return nil, errors.New("stack id is required")
		}
		a.beginOp(id, "update")
		info, err := a.Stacks.Update(ctx, id, a.appendOpLine)
		a.finishOp(info.ID, err)
		if err != nil {
			return nil, err
		}
		if containers, listErr := a.Podman.Containers(ctx); listErr == nil {
			one := []StackInfo{info}
			annotateStacks(one, containers)
			info = one[0]
		}
		return info, nil

	case "stack.deploy":
		var args deployArgs
		if err := decodeArgs(cmd.Args, &args); err != nil {
			return nil, err
		}
		if strings.TrimSpace(args.Compose) == "" {
			return nil, errors.New("compose content is required")
		}
		a.beginOp(strings.TrimSpace(args.ID), "deploy")
		progress := a.appendOpLine
		deployOpts := DeployOptions{
			ExpiresIn:     args.ExpiresIn,
			PortOverrides: args.PortOverrides,
		}
		info, err := a.Stacks.Deploy(ctx, args.ID, args.Compose, args.Env, deployOpts, progress)
		a.finishOp(info.ID, err)
		if err != nil {
			return nil, err
		}
		if containers, listErr := a.Podman.Containers(ctx); listErr == nil {
			one := []StackInfo{info}
			annotateStacks(one, containers)
			info = one[0]
		}
		return info, nil

	case "stack.duplicate":
		var args idArgs
		if err := decodeArgs(cmd.Args, &args); err != nil {
			return nil, err
		}
		id := strings.TrimSpace(args.ID)
		if id == "" {
			return nil, errors.New("stack id is required")
		}
		a.beginOp(id, "duplicate")
		info, err := a.Stacks.Duplicate(ctx, id, a.appendOpLine)
		a.finishOp(info.ID, err)
		if err != nil {
			return nil, err
		}
		if containers, listErr := a.Podman.Containers(ctx); listErr == nil {
			one := []StackInfo{info}
			annotateStacks(one, containers)
			info = one[0]
		}
		return info, nil

	case "stack.rename":
		var args renameStackArgs
		if err := decodeArgs(cmd.Args, &args); err != nil {
			return nil, err
		}
		info, err := a.Stacks.Rename(args.ID, args.Name)
		if err != nil {
			return nil, err
		}
		if containers, listErr := a.Podman.Containers(ctx); listErr == nil {
			one := []StackInfo{info}
			annotateStacks(one, containers)
			info = one[0]
		}
		return info, nil

	case "stack.down":
		var args idArgs
		if err := decodeArgs(cmd.Args, &args); err != nil {
			return nil, err
		}
		a.beginOp(strings.TrimSpace(args.ID), "down")
		out, err := a.Stacks.Down(ctx, strings.TrimSpace(args.ID), a.appendOpLine)
		a.finishOp(strings.TrimSpace(args.ID), err)
		if err != nil {
			return nil, err
		}
		return map[string]any{"id": args.ID, "output": out}, nil

	case "stack.up":
		var args idArgs
		if err := decodeArgs(cmd.Args, &args); err != nil {
			return nil, err
		}
		a.beginOp(strings.TrimSpace(args.ID), "up")
		out, err := a.Stacks.Up(ctx, strings.TrimSpace(args.ID), a.appendOpLine)
		a.finishOp(strings.TrimSpace(args.ID), err)
		if err != nil {
			return nil, err
		}
		return map[string]any{"id": args.ID, "output": out}, nil

	case "stack.pull":
		var args idArgs
		if err := decodeArgs(cmd.Args, &args); err != nil {
			return nil, err
		}
		id := strings.TrimSpace(args.ID)
		if id == "" {
			return nil, errors.New("stack id is required")
		}
		a.beginOp(id, "pull")
		out, err := a.Stacks.Pull(ctx, id, a.appendOpLine)
		a.finishOp(id, err)
		if err != nil {
			return nil, err
		}
		return map[string]any{"id": args.ID, "output": out}, nil

	case "stack.redeploy":
		var args idArgs
		if err := decodeArgs(cmd.Args, &args); err != nil {
			return nil, err
		}
		id := strings.TrimSpace(args.ID)
		if id == "" {
			return nil, errors.New("stack id is required")
		}
		a.beginOp(id, "redeploy")
		if _, pullErr := a.Stacks.Pull(ctx, id, a.appendOpLine); pullErr != nil {
			a.finishOp(id, pullErr)
			return nil, pullErr
		}
		info, err := a.Stacks.Update(ctx, id, a.appendOpLine)
		a.finishOp(info.ID, err)
		if err != nil {
			return nil, err
		}
		if containers, listErr := a.Podman.Containers(ctx); listErr == nil {
			one := []StackInfo{info}
			annotateStacks(one, containers)
			info = one[0]
		}
		return info, nil

	case "stack.restart":
		var args idArgs
		if err := decodeArgs(cmd.Args, &args); err != nil {
			return nil, err
		}
		a.beginOp(strings.TrimSpace(args.ID), "restart")
		out, err := a.Stacks.Restart(ctx, strings.TrimSpace(args.ID), a.appendOpLine)
		a.finishOp(strings.TrimSpace(args.ID), err)
		if err != nil {
			return nil, err
		}
		return map[string]any{"id": args.ID, "output": out}, nil

	case "stack.delete":
		var args idArgs
		if err := decodeArgs(cmd.Args, &args); err != nil {
			return nil, err
		}
		id := strings.TrimSpace(args.ID)
		a.stopTunnelProc(id)
		a.dropTunnelToken(id)
		a.beginOp(id, "delete")
		out, err := a.Stacks.Delete(ctx, id, a.appendOpLine)
		a.finishOp(id, err)
		if err != nil {
			return nil, err
		}
		return map[string]any{"id": args.ID, "output": out}, nil

	case "proxy.set":
		var args proxySetArgs
		if err := decodeArgs(cmd.Args, &args); err != nil {
			return nil, err
		}
		info, err := a.setProxy(ctx, args)
		if err != nil {
			return nil, err
		}
		return info, nil

	case "proxy.remove":
		var args idArgs
		if err := decodeArgs(cmd.Args, &args); err != nil {
			return nil, err
		}
		if err := a.removeProxy(ctx, strings.TrimSpace(args.ID)); err != nil {
			return nil, err
		}
		return map[string]any{"id": args.ID, "status": "removed"}, nil

	case "volumes.list":
		return a.listVolumes(ctx)

	case "volumes.purge":
		protected := map[string]bool{}
		for volume := range a.browsers.snapshot() {
			protected[volume] = true
		}
		var args volumePurgeArgs
		if hasOptionalArgs(cmd.Args) {
			if err := decodeArgs(cmd.Args, &args); err != nil {
				return nil, err
			}
		}
		if len(args.Names) > 0 {
			return a.purgeSelectedVolumes(ctx, args.Names, protected), nil
		}
		return a.Podman.PurgeVolumes(ctx, protected)

	case "images.list":
		images, err := a.Podman.Images(ctx)
		if err != nil {
			return nil, err
		}
		if images == nil {
			images = []ImageInfo{}
		}
		return images, nil

	case "images.purge":
		var args imagePurgeArgs
		if hasOptionalArgs(cmd.Args) {
			if err := decodeArgs(cmd.Args, &args); err != nil {
				return nil, err
			}
		}
		if len(args.IDs) > 0 {
			return a.purgeSelectedImages(ctx, args.IDs), nil
		}
		return a.Podman.PurgeImages(ctx)

	case "images.remove":
		var args idArgs
		if err := decodeArgs(cmd.Args, &args); err != nil {
			return nil, err
		}
		id := strings.TrimSpace(args.ID)
		if id == "" {
			return nil, errors.New("image id is required")
		}
		return a.Podman.RemoveImage(ctx, id)

	case "volumes.remove":
		var args struct {
			Name string `json:"name"`
		}
		if err := decodeArgs(cmd.Args, &args); err != nil {
			return nil, err
		}
		name := strings.TrimSpace(args.Name)
		if name == "" {
			return nil, errors.New("volume name is required")
		}
		protected := map[string]bool{}
		for volume := range a.browsers.snapshot() {
			protected[volume] = true
		}
		return a.Podman.RemoveVolume(ctx, name, protected)

	case "volume.export":
		var args volumeBackupArgs
		if err := decodeArgs(cmd.Args, &args); err != nil {
			return nil, err
		}
		name := strings.TrimSpace(args.Volume)
		if !validVolumeNameRe.MatchString(name) {
			return nil, fmt.Errorf("invalid volume name %q", name)
		}
		exists, err := a.Podman.VolumeExists(ctx, name)
		if err != nil {
			return nil, err
		}
		if !exists {
			return nil, fmt.Errorf("volume %q not found", name)
		}
		return a.exportVolumeBackup(ctx, name)

	case "volume.import":
		var args volumeBackupArgs
		if err := decodeArgs(cmd.Args, &args); err != nil {
			return nil, err
		}
		name := strings.TrimSpace(args.Volume)
		if !validVolumeNameRe.MatchString(name) {
			return nil, fmt.Errorf("invalid volume name %q", name)
		}
		return a.importVolumeBackup(ctx, name, strings.TrimSpace(args.Path))

	case "volume.backup.list":
		var args volumeBackupArgs
		if hasOptionalArgs(cmd.Args) {
			if err := decodeArgs(cmd.Args, &args); err != nil {
				return nil, err
			}
		}
		volume := strings.TrimSpace(args.Volume)
		if volume != "" && !validVolumeNameRe.MatchString(volume) {
			return nil, fmt.Errorf("invalid volume name %q", volume)
		}
		return a.listVolumeBackups(volume)

	case "volume.backup.remove":
		var args volumeBackupArgs
		if err := decodeArgs(cmd.Args, &args); err != nil {
			return nil, err
		}
		file := strings.TrimSpace(args.File)
		if err := a.removeVolumeBackup(file); err != nil {
			return nil, err
		}
		return map[string]any{"file": file, "removed": true}, nil

	case "volume.backup.run":
		var args volumeBackupArgs
		if err := decodeArgs(cmd.Args, &args); err != nil {
			return nil, err
		}
		return a.runVolumeBackupNow(ctx, args.Volume)

	case "volume.backup.schedule":
		var args volumeBackupScheduleArgs
		if err := decodeArgs(cmd.Args, &args); err != nil {
			return nil, err
		}
		return a.setVolumeBackupSchedule(ctx, args)

	case "volume.browse":
		var args volumeBrowseArgs
		if err := decodeArgs(cmd.Args, &args); err != nil {
			return nil, err
		}
		return a.startBrowser(ctx, args)

	case "volume.browse.stop":
		var args volumeStopArgs
		if err := decodeArgs(cmd.Args, &args); err != nil {
			return nil, err
		}
		volume := strings.TrimSpace(args.Volume)
		if err := a.stopBrowser(ctx, volume); err != nil {
			return nil, err
		}
		return map[string]any{"volume": volume, "status": "stopped"}, nil

	case "ports.suggest":
		var args PortSuggestArgs
		if hasOptionalArgs(cmd.Args) {
			if err := decodeArgs(cmd.Args, &args); err != nil {
				return nil, err
			}
		}
		return a.suggestHostPorts(ctx, args)

	case "ports.used":
		return a.listUsedHostPorts(ctx)

	case "system.info":
		return a.hostInfo(ctx), nil

	case "relay.set":
		var args relaySetArgs
		if err := decodeArgs(cmd.Args, &args); err != nil {
			return nil, err
		}
		return a.handleRelaySet(args)

	case "network.set":
		var args NetworkSettings
		if err := decodeArgs(cmd.Args, &args); err != nil {
			return nil, err
		}
		return a.handleNetworkSet(args)

	default:
		return nil, fmt.Errorf("unknown command %q", cmd.Cmd)
	}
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
