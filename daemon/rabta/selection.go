package rabta

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"sort"
	"strings"
	"time"
)

// deterministicRelayOrder ranks relays by rendezvous (HRW) hashing of the
// node key and relay URL. The order is independent of input order.
func deterministicRelayOrder(key string, relays []string) []string {
	if len(relays) == 0 {
		return nil
	}
	type scored struct {
		relay string
		score [sha256.Size]byte
	}
	items := make([]scored, 0, len(relays))
	key = strings.ToLower(strings.TrimSpace(key))
	for _, relay := range relays {
		items = append(items, scored{
			relay: relay,
			score: sha256.Sum256([]byte(key + "\x00" + relay)),
		})
	}
	sort.Slice(items, func(i, j int) bool {
		if c := bytes.Compare(items[i].score[:], items[j].score[:]); c != 0 {
			return c > 0
		}
		return items[i].relay < items[j].relay
	})
	out := make([]string, len(items))
	for i, item := range items {
		out[i] = item.relay
	}
	return out
}

// SetNodeKey sets the node public key used for deterministic relay ranking.
// An already selected active relay stays sticky.
func (p *Pool) SetNodeKey(key string) {
	if p == nil {
		return
	}
	key = strings.ToLower(strings.TrimSpace(key))
	p.mu.Lock()
	p.nodeKey = key
	if p.active == "" {
		p.active = p.initialActiveLocked()
	}
	p.mu.Unlock()
}

// SetOnActiveChange registers a callback invoked whenever failover or a
// configuration change selects a different active relay.
func (p *Pool) SetOnActiveChange(fn func(relay string)) {
	if p == nil {
		return
	}
	p.mu.Lock()
	p.onActive = fn
	p.mu.Unlock()
}

// SetActiveRelay restores a persisted active relay when it is still part of
// the configured list. It reports whether the relay was accepted.
func (p *Pool) SetActiveRelay(relay string) bool {
	if p == nil {
		return false
	}
	base := normalizeRelayBase(relay)
	if base == "" {
		return false
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if containsRelay(p.relays, base) || containsRelay(p.fallback, base) {
		p.active = base
		return true
	}
	return false
}

// SetRelays replaces the panel-synced relay list. The active relay is sticky
// while it remains configured; otherwise the next deterministic relay wins.
func (p *Pool) SetRelays(urls []string) {
	if p == nil {
		return
	}
	next := dedupeRelays(urls)
	p.mu.Lock()
	p.relays = next
	allowed := map[string]bool{}
	for _, r := range p.relays {
		allowed[r] = true
	}
	for _, r := range p.fallback {
		allowed[r] = true
	}
	for r := range p.breakers {
		if !allowed[r] {
			delete(p.breakers, r)
		}
	}
	changed := false
	if p.active == "" || !containsRelay(p.relays, p.active) {
		candidate := ""
		now := p.now()
		for _, r := range p.primaryOrderLocked() {
			if p.breakerClosedLocked(r, now) {
				candidate = r
				break
			}
		}
		if candidate == "" && len(p.relays) > 0 {
			candidate = p.primaryOrderLocked()[0]
		}
		if candidate == "" {
			if fb := p.fallbackOrderLocked(); len(fb) > 0 {
				candidate = fb[0]
			}
		}
		if candidate != "" && candidate != p.active {
			p.active = candidate
			changed = true
		}
	}
	p.mu.Unlock()
	if changed {
		p.notifyActiveChange()
	}
}

// SetFallbackRelays sets bootstrap relays used only when all synced relays
// are unavailable.
func (p *Pool) SetFallbackRelays(urls []string) {
	if p == nil {
		return
	}
	next := dedupeRelays(urls)
	p.mu.Lock()
	p.fallback = next
	if p.active == "" {
		p.active = p.initialActiveLocked()
	}
	p.mu.Unlock()
}

// dropStaleConnections clears pooled keep-alive connections after a transport
// error so a wedged socket cannot poison every following poll.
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

// ActiveRelay reports the currently selected relay.
func (p *Pool) ActiveRelay() string {
	if p == nil {
		return ""
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.active == "" {
		p.active = p.initialActiveLocked()
	}
	return p.active
}

func (p *Pool) allRelays() []string {
	if p == nil {
		return nil
	}
	p.mu.RLock()
	defer p.mu.RUnlock()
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

func (p *Pool) primaryOrderLocked() []string {
	return deterministicRelayOrder(p.nodeKey, p.relays)
}

func (p *Pool) fallbackOrderLocked() []string {
	var list []string
	for _, r := range p.fallback {
		if !containsRelay(p.relays, r) {
			list = append(list, r)
		}
	}
	return deterministicRelayOrder(p.nodeKey, list)
}

func (p *Pool) initialActiveLocked() string {
	if order := p.primaryOrderLocked(); len(order) > 0 {
		return order[0]
	}
	if order := p.fallbackOrderLocked(); len(order) > 0 {
		return order[0]
	}
	return ""
}

func (p *Pool) breakerClosedLocked(relay string, _ time.Time) bool {
	b := p.breakers[relay]
	return b == nil || b.openUntil.IsZero()
}

func (p *Pool) breakerOpenLocked(relay string, now time.Time) bool {
	b := p.breakers[relay]
	return b != nil && b.openUntil.After(now)
}

func (p *Pool) breakerHalfOpenLocked(relay string, now time.Time) bool {
	b := p.breakers[relay]
	return b != nil && !b.openUntil.IsZero() && !b.openUntil.After(now)
}

// selectAvailableLocked returns the first deterministic relay that is not
// circuit-open, preferring synced relays over bootstrap fallbacks.
func (p *Pool) selectAvailableLocked(now time.Time, exclude string) (string, bool) {
	primaryOrder := p.primaryOrderLocked()
	for _, r := range primaryOrder {
		if r == exclude {
			continue
		}
		if p.breakerClosedLocked(r, now) {
			return r, false
		}
	}
	for _, r := range primaryOrder {
		if r == exclude {
			continue
		}
		if p.breakerHalfOpenLocked(r, now) {
			return r, true
		}
	}
	fallbackOrder := p.fallbackOrderLocked()
	for _, r := range fallbackOrder {
		if r == exclude {
			continue
		}
		if p.breakerClosedLocked(r, now) {
			return r, false
		}
	}
	for _, r := range fallbackOrder {
		if r == exclude {
			continue
		}
		if p.breakerHalfOpenLocked(r, now) {
			return r, true
		}
	}
	return "", false
}

// acquire returns the active relay, switching away from an open circuit. A
// half-open relay must pass a health probe before use.
func (p *Pool) acquire() (relay string, halfOpen bool, changed bool, err error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	now := p.now()
	if p.active != "" && (containsRelay(p.relays, p.active) || containsRelay(p.fallback, p.active)) {
		if !p.breakerOpenLocked(p.active, now) {
			return p.active, p.breakerHalfOpenLocked(p.active, now), false, nil
		}
	}
	candidate, half := p.selectAvailableLocked(now, p.active)
	if candidate == "" {
		return "", false, false, errAllRelaysOpen
	}
	changed = candidate != p.active
	p.active = candidate
	return candidate, half, changed, nil
}

func (p *Pool) notifyActiveChange() {
	if p == nil {
		return
	}
	p.mu.RLock()
	cb := p.onActive
	active := p.active
	p.mu.RUnlock()
	if cb != nil {
		cb(active)
	}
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
	factor := 0.5 + rand.Float64()
	return time.Duration(float64(d) * factor)
}

func (p *Pool) recordSuccess(relay string) {
	p.mu.Lock()
	delete(p.breakers, relay)
	p.mu.Unlock()
}

func (p *Pool) recordFailure(relay string) (switched bool, opened bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	now := p.now()
	b := p.breakers[relay]
	if b == nil {
		b = &relayBreaker{}
		p.breakers[relay] = b
	}
	b.failures++
	if b.failures < failureThreshold {
		return false, false
	}
	b.failures = 0
	b.opens++
	b.openUntil = now.Add(p.backoffLocked(b.opens))
	if p.active == relay {
		if next, _ := p.selectAvailableLocked(now, relay); next != "" {
			p.active = next
			return true, true
		}
	}
	return false, true
}

func (p *Pool) recordProbeFailure(relay string) (switched bool, opened bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	now := p.now()
	b := p.breakers[relay]
	if b == nil {
		b = &relayBreaker{}
		p.breakers[relay] = b
	}
	b.failures = 0
	b.opens++
	b.openUntil = now.Add(p.backoffLocked(b.opens))
	if p.active == relay {
		if next, _ := p.selectAvailableLocked(now, relay); next != "" {
			p.active = next
			return true, true
		}
	}
	return false, true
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
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("health status %d", resp.StatusCode)
	}
	return nil
}

func (p *Pool) withRelay(ctx context.Context, fn func(relay string) error) error {
	if p == nil || !p.Enabled() {
		return errors.New("no relays configured")
	}
	attempts := len(p.allRelays()) + 2
	if attempts < 2 {
		attempts = 2
	}
	for attempt := 0; attempt < attempts; attempt++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		relay, halfOpen, changed, err := p.acquire()
		if changed {
			p.notifyActiveChange()
		}
		if err != nil {
			return err
		}
		if halfOpen {
			if err := p.probeRelay(ctx, relay); err != nil {
				switched, _ := p.recordProbeFailure(relay)
				if switched {
					p.notifyActiveChange()
					continue
				}
				return fmt.Errorf("relay %s health check failed: %w", relay, err)
			}
			p.recordSuccess(relay)
		}
		if err := fn(relay); err != nil {
			if ctx.Err() != nil {
				return err
			}
			switched, _ := p.recordFailure(relay)
			if switched {
				p.notifyActiveChange()
				continue
			}
			return err
		}
		p.recordSuccess(relay)
		return nil
	}
	return errors.New("no relay available")
}
