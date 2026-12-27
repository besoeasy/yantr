package rabta

import (
	"context"
	"errors"
	"math"
	"math/rand/v2"
	"net/http"
	"sort"
	"time"
)

const (
	opRead  = "read"
	opWrite = "write"

	failureThreshold = 3
	breakerBase      = 5 * time.Second
	breakerMax       = 5 * time.Minute
	ewmaAlpha        = 0.3
	defaultRTTMs     = 1000.0
	streakPenaltyMs  = 1500.0
)

type relayStats struct {
	readRTT         float64
	writeRTT        float64
	readFailureRate float64
	writeFailRate   float64
	readStreak      int
	writeStreak     int
	readOpens       int
	writeOpens      int
	readOpenUntil   time.Time
	writeOpenUntil  time.Time
	lastError       string
	lastOKAt        time.Time
}

// RelayHealthInfo is a compact, panel-safe view of one relay's live score.
type RelayHealthInfo struct {
	Relay            string  `json:"relay"`
	ReadRTTMs        float64 `json:"read_rtt_ms"`
	WriteRTTMs       float64 `json:"write_rtt_ms"`
	ReadFailureRate  float64 `json:"read_failure_rate"`
	WriteFailureRate float64 `json:"write_failure_rate"`
	ReadOpen         bool    `json:"read_open"`
	WriteOpen        bool    `json:"write_open"`
	LastError        string  `json:"last_error,omitempty"`
}

// SetRelays replaces the panel-owned relay list. Scores and outbox history are
// kept for relays that remain; removed relays lose their stats. Relay choice is
// scoring based and never sticky.
func (p *Pool) SetRelays(urls []string) {
	if p == nil {
		return
	}
	next := dedupeRelays(urls)
	p.mu.Lock()
	p.relays = next
	p.pruneStatsLocked()
	p.mu.Unlock()
}

// SetFallbackRelays sets bootstrap/discovery relays used for replication when
// the panel-synced list is unreachable.
func (p *Pool) SetFallbackRelays(urls []string) {
	if p == nil {
		return
	}
	next := dedupeRelays(urls)
	p.mu.Lock()
	p.fallback = next
	p.pruneStatsLocked()
	p.mu.Unlock()
}

// Relays lists the configured synced relay base URLs in configuration order.
func (p *Pool) Relays() []string {
	if p == nil {
		return nil
	}
	p.mu.RLock()
	defer p.mu.RUnlock()
	return append([]string(nil), p.relays...)
}

// FallbackRelays lists the bootstrap fallback relay base URLs.
func (p *Pool) FallbackRelays() []string {
	if p == nil {
		return nil
	}
	p.mu.RLock()
	defer p.mu.RUnlock()
	return append([]string(nil), p.fallback...)
}

// AllRelays returns the full replication set: synced relays first, then
// discovery/bootstrap fallbacks that are not already present.
func (p *Pool) AllRelays() []string {
	if p == nil {
		return nil
	}
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.allRelaysLocked()
}

func (p *Pool) allRelaysLocked() []string {
	out := append([]string(nil), p.relays...)
	seen := map[string]bool{}
	for _, r := range out {
		seen[r] = true
	}
	for _, r := range p.fallback {
		if !seen[r] {
			seen[r] = true
			out = append(out, r)
		}
	}
	return out
}

func (p *Pool) ensureStatsLocked(relay string) *relayStats {
	if p.stats == nil {
		p.stats = map[string]*relayStats{}
	}
	st := p.stats[relay]
	if st == nil {
		st = &relayStats{}
		p.stats[relay] = st
	}
	return st
}

func (p *Pool) pruneStatsLocked() {
	allowed := map[string]bool{}
	for _, relay := range p.allRelaysLocked() {
		allowed[relay] = true
		p.ensureStatsLocked(relay)
	}
	for relay := range p.stats {
		if !allowed[relay] {
			delete(p.stats, relay)
		}
	}
}

// ActiveRelay reports the best-scored healthy relay for display. It is a
// derived value, not a sticky selection.
func (p *Pool) ActiveRelay() string {
	if p == nil {
		return ""
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	order := p.orderedRelaysLocked(opRead, p.now())
	if len(order) > 0 {
		return order[0]
	}
	return ""
}

// Health returns per-relay directional scores and breaker state.
func (p *Pool) Health() []RelayHealthInfo {
	if p == nil {
		return nil
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	now := p.now()
	var out []RelayHealthInfo
	for _, relay := range p.allRelaysLocked() {
		st := p.ensureStatsLocked(relay)
		out = append(out, RelayHealthInfo{
			Relay:            relay,
			ReadRTTMs:        roundMs(st.readRTT),
			WriteRTTMs:       roundMs(st.writeRTT),
			ReadFailureRate:  round3(st.readFailureRate),
			WriteFailureRate: round3(st.writeFailRate),
			ReadOpen:         p.breakerOpenLocked(st, opRead, now),
			WriteOpen:        p.breakerOpenLocked(st, opWrite, now),
			LastError:        st.lastError,
		})
	}
	return out
}

func roundMs(v float64) float64 {
	return math.Round(v*10) / 10
}

func round3(v float64) float64 {
	return math.Round(v*1000) / 1000
}

func scoreFor(st *relayStats, op string) float64 {
	rtt := st.readRTT
	fail := st.readFailureRate
	streak := st.readStreak
	if op == opWrite {
		rtt = st.writeRTT
		fail = st.writeFailRate
		streak = st.writeStreak
	}
	if rtt <= 0 {
		rtt = defaultRTTMs
	}
	return rtt*(1+4*fail) + float64(streak)*streakPenaltyMs
}

func (p *Pool) breakerOpenTimeLocked(st *relayStats, op string) time.Time {
	if op == opWrite {
		return st.writeOpenUntil
	}
	return st.readOpenUntil
}

func (p *Pool) breakerOpenLocked(st *relayStats, op string, now time.Time) bool {
	return !p.breakerOpenTimeLocked(st, op).IsZero() && p.breakerOpenTimeLocked(st, op).After(now)
}

func (p *Pool) breakerHalfOpenLocked(st *relayStats, op string, now time.Time) bool {
	until := p.breakerOpenTimeLocked(st, op)
	return !until.IsZero() && !until.After(now)
}

// orderedRelaysLocked sorts every candidate relay by score for one direction.
// Open circuits sort after healthy relays but are still listed so callers can
// inspect all configured relays.
func (p *Pool) orderedRelaysLocked(op string, now time.Time) []string {
	list := p.allRelaysLocked()
	index := map[string]int{}
	for i, relay := range list {
		index[relay] = i
	}
	sort.SliceStable(list, func(i, j int) bool {
		si := p.ensureStatsLocked(list[i])
		sj := p.ensureStatsLocked(list[j])
		oi := p.breakerOpenLocked(si, op, now)
		oj := p.breakerOpenLocked(sj, op, now)
		if oi != oj {
			return !oi
		}
		siScore := scoreFor(si, op)
		sjScore := scoreFor(sj, op)
		if siScore != sjScore {
			return siScore < sjScore
		}
		return index[list[i]] < index[list[j]]
	})
	return list
}

func (p *Pool) backoffLocked(opens int) time.Duration {
	if opens < 1 {
		opens = 1
	}
	d := breakerBase
	for i := 1; i < opens && d < breakerMax; i++ {
		if d > breakerMax/2 {
			d = breakerMax
			break
		}
		d *= 2
	}
	if d > breakerMax {
		d = breakerMax
	}
	if p.jitterFn != nil {
		return p.jitterFn(d)
	}
	return time.Duration(float64(d) * (0.5 + rand.Float64()))
}

func (p *Pool) recordSuccess(relay, op string, elapsed time.Duration) {
	p.mu.Lock()
	defer p.mu.Unlock()
	st := p.ensureStatsLocked(relay)
	ms := float64(elapsed) / float64(time.Millisecond)
	now := p.now()
	if op == opWrite {
		if ms > 0 {
			if st.writeRTT <= 0 {
				st.writeRTT = ms
			} else {
				st.writeRTT = ewmaAlpha*ms + (1-ewmaAlpha)*st.writeRTT
			}
		}
		st.writeFailRate = (1 - ewmaAlpha) * st.writeFailRate
		st.writeStreak = 0
		st.writeOpens = 0
		st.writeOpenUntil = time.Time{}
	} else {
		if ms > 0 {
			if st.readRTT <= 0 {
				st.readRTT = ms
			} else {
				st.readRTT = ewmaAlpha*ms + (1-ewmaAlpha)*st.readRTT
			}
		}
		st.readFailureRate = (1 - ewmaAlpha) * st.readFailureRate
		st.readStreak = 0
		st.readOpens = 0
		st.readOpenUntil = time.Time{}
	}
	st.lastError = ""
	st.lastOKAt = now
}

func (p *Pool) recordFailure(relay, op string, err error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	st := p.ensureStatsLocked(relay)
	now := p.now()
	if err != nil {
		st.lastError = err.Error()
	}
	if op == opWrite {
		st.writeFailRate = ewmaAlpha + (1-ewmaAlpha)*st.writeFailRate
		st.writeStreak++
		if st.writeStreak >= failureThreshold {
			st.writeStreak = 0
			st.writeOpens++
			st.writeOpenUntil = now.Add(p.backoffLocked(st.writeOpens))
		}
	} else {
		st.readFailureRate = ewmaAlpha + (1-ewmaAlpha)*st.readFailureRate
		st.readStreak++
		if st.readStreak >= failureThreshold {
			st.readStreak = 0
			st.readOpens++
			st.readOpenUntil = now.Add(p.backoffLocked(st.readOpens))
		}
	}
}

func (p *Pool) recordProbeFailure(relay, op string, err error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	st := p.ensureStatsLocked(relay)
	now := p.now()
	if err != nil {
		st.lastError = err.Error()
	}
	if op == opWrite {
		st.writeFailRate = ewmaAlpha + (1-ewmaAlpha)*st.writeFailRate
		st.writeStreak = 0
		st.writeOpens++
		st.writeOpenUntil = now.Add(p.backoffLocked(st.writeOpens))
	} else {
		st.readFailureRate = ewmaAlpha + (1-ewmaAlpha)*st.readFailureRate
		st.readStreak = 0
		st.readOpens++
		st.readOpenUntil = now.Add(p.backoffLocked(st.readOpens))
	}
}

// prepareRelay reports whether a relay may be used for op right now. Open
// circuits are skipped; half-open relays must pass /api/v1/health first.
func (p *Pool) prepareRelay(ctx context.Context, relay, op string) bool {
	p.mu.Lock()
	st := p.ensureStatsLocked(relay)
	now := p.now()
	open := p.breakerOpenLocked(st, op, now)
	half := p.breakerHalfOpenLocked(st, op, now)
	p.mu.Unlock()
	if open {
		return false
	}
	if half {
		if err := p.probeRelay(ctx, relay); err != nil {
			p.recordProbeFailure(relay, op, err)
			return false
		}
		p.recordSuccess(relay, op, 0)
	}
	return true
}

func (p *Pool) probeRelay(ctx context.Context, relay string) error {
	probeCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(probeCtx, http.MethodGet, relay+"/api/v1/health", nil)
	if err != nil {
		return err
	}
	resp, err := p.http.Do(req)
	if err != nil {
		p.dropStaleConnections()
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return errors.New("relay health check failed")
	}
	return nil
}

// statusError carries an HTTP status so event-level 4xx responses do not open
// the relay circuit breaker.
type statusError struct {
	status int
	msg    string
}

func (e *statusError) Error() string { return e.msg }

func isRelayFailure(err error) bool {
	if err == nil {
		return false
	}
	var se *statusError
	if errors.As(err, &se) {
		return se.status == 0 || se.status == http.StatusRequestTimeout ||
			se.status == http.StatusTooManyRequests || se.status >= 500
	}
	return true
}

// dropStaleConnections clears idle keep-alive sockets after a transport error.
func (p *Pool) dropStaleConnections() {
	if p != nil && p.http != nil {
		p.http.CloseIdleConnections()
	}
}

// Enabled reports whether the pool has at least one relay.
func (p *Pool) Enabled() bool {
	if p == nil {
		return false
	}
	p.mu.RLock()
	defer p.mu.RUnlock()
	return len(p.relays)+len(p.fallback) > 0
}
