package agent

import (
	"crypto/sha256"
	"encoding/json"
	"sync"
	"time"
)

// Adaptive timing bounds. The node picks its own cadence from activity and
// relay health; there are deliberately no environment overrides.
const (
	pollActiveInterval = time.Second
	pollIdleMax        = 10 * time.Second
	pollErrorBase      = 2 * time.Second
	pollErrorMax       = 30 * time.Second

	stateActiveInterval = 30 * time.Second
	stateIdleInterval   = 15 * time.Minute
	stateErrorBase      = time.Minute
	stateErrorMax       = time.Hour
	// A local state change (command seen, mutation done) asks the state loop
	// to publish soon without letting back-to-back kicks starve the timer.
	stateKickDelay = 5 * time.Second
)

// adaptivePolicy tracks poll and heartbeat cadence. Activity returns to the
// fast interval immediately, idle slowly stretches out, and relay errors use
// exponential backoff until the next successful round trip.
type adaptivePolicy struct {
	mu sync.Mutex

	pollIdleStreak  int
	pollErrorStreak int

	stateStableStreak int
	stateErrorStreak  int
}

func (p *adaptivePolicy) nextPoll(active bool, err error) time.Duration {
	p.mu.Lock()
	defer p.mu.Unlock()
	if err != nil {
		p.pollIdleStreak = 0
		p.pollErrorStreak++
		return backoff(pollErrorBase, pollErrorMax, p.pollErrorStreak)
	}
	p.pollErrorStreak = 0
	if active {
		p.pollIdleStreak = 0
		return pollActiveInterval
	}
	p.pollIdleStreak++
	return backoff(pollActiveInterval*2, pollIdleMax, p.pollIdleStreak)
}

func (p *adaptivePolicy) nextState(changed bool, err error) time.Duration {
	p.mu.Lock()
	defer p.mu.Unlock()
	if err != nil {
		p.stateStableStreak = 0
		p.stateErrorStreak++
		return backoff(stateErrorBase, stateErrorMax, p.stateErrorStreak)
	}
	p.stateErrorStreak = 0
	if changed {
		p.stateStableStreak = 0
		return stateActiveInterval
	}
	p.stateStableStreak++
	return backoff(stateActiveInterval*2, stateIdleInterval, p.stateStableStreak)
}

// backoff returns base * 2^(streak-1), capped at max, without overflowing.
func backoff(base, max time.Duration, streak int) time.Duration {
	d := base
	for i := 1; i < streak && d < max; i++ {
		if d > max/2 {
			return max
		}
		d *= 2
	}
	if d > max {
		return max
	}
	return d
}

// stateChangeView is the structural part of State: vitals and live stats
// change constantly, but container/stack/tunnel shape changing means the
// heartbeat should stay responsive for a while.
type stateChangeView struct {
	RelayRev        int64
	Relays          []string
	ActiveRelay     string
	Containers      []changeContainer
	Stacks          []changeStack
	Browsers        []BrowserInfo
	Tunnels         []changeTunnel
	CloudflaredOK   bool
	BackupSchedules []changeBackupSchedule
	Op              *changeOp
}

type changeContainer struct {
	ID      string
	Name    string
	Image   string
	State   string
	Status  string
	Stack   string
	Service string
}

type changeStack struct {
	ID         string
	Name       string
	Status     string
	Containers int
	Running    int
	ExpiresAt  int64
	Proxy      *changeTunnel
}

type changeTunnel struct {
	StackID       string
	Service       string
	ContainerPort int
	UpstreamPort  int
	Mode          string
	Hostname      string
	PublicURL     string
	Status        string
	Error         string
	Attempts      int
	RetryAt       int64
	ExpiresAt     int64
}

type changeBackupSchedule struct {
	Volume        string
	IntervalHours int
	Retention     int
	Enabled       bool
	LastRunAt     int64
	NextRunAt     int64
	LastFile      string
	LastError     string
}

type changeOp struct {
	StackID string
	Action  string
	Step    string
	Done    bool
	Failed  bool
}

type stateFingerprint [sha256.Size]byte

func stateChangeFingerprint(s *State) stateFingerprint {
	view := stateChangeView{
		RelayRev:        s.RelayRev,
		Relays:          s.Relays,
		ActiveRelay:     s.ActiveRelay,
		Browsers:        s.Browsers,
		CloudflaredOK:   s.CloudflaredOK,
		Containers:      make([]changeContainer, 0, len(s.Containers)),
		Stacks:          make([]changeStack, 0, len(s.Stacks)),
		Tunnels:         make([]changeTunnel, 0, len(s.Tunnels)),
		BackupSchedules: make([]changeBackupSchedule, 0, len(s.BackupSchedules)),
	}
	for _, c := range s.Containers {
		view.Containers = append(view.Containers, changeContainer{
			ID: c.ID, Name: c.Name, Image: c.Image, State: c.State,
			Status: c.Status, Stack: c.Stack, Service: c.Service,
		})
	}
	for _, st := range s.Stacks {
		cs := changeStack{
			ID: st.ID, Name: st.Metadata.Name, Status: st.Status,
			Containers: st.Containers, Running: st.Running, ExpiresAt: st.ExpiresAt,
		}
		if st.Proxy != nil {
			proxy := tunnelChange(*st.Proxy)
			cs.Proxy = &proxy
		}
		view.Stacks = append(view.Stacks, cs)
	}
	for _, t := range s.Tunnels {
		view.Tunnels = append(view.Tunnels, tunnelChange(t))
	}
	for _, b := range s.BackupSchedules {
		view.BackupSchedules = append(view.BackupSchedules, changeBackupSchedule{
			Volume: b.Volume, IntervalHours: b.IntervalHours, Retention: b.Retention,
			Enabled: b.Enabled, LastRunAt: b.LastRunAt, NextRunAt: b.NextRunAt,
			LastFile: b.LastFile, LastError: b.LastError,
		})
	}
	if s.Op != nil {
		view.Op = &changeOp{
			StackID: s.Op.StackID, Action: s.Op.Action, Step: s.Op.Step,
			Done: s.Op.Done, Failed: s.Op.Failed,
		}
	}
	raw, _ := json.Marshal(view)
	return stateFingerprint(sha256.Sum256(raw))
}

func tunnelChange(t TunnelInfo) changeTunnel {
	return changeTunnel{
		StackID: t.StackID, Service: t.Service, ContainerPort: t.ContainerPort,
		UpstreamPort: t.UpstreamPort, Mode: t.Mode, Hostname: t.Hostname,
		PublicURL: t.PublicURL, Status: t.Status, Error: t.Error,
		Attempts: t.Attempts, RetryAt: t.RetryAt, ExpiresAt: t.ExpiresAt,
	}
}
