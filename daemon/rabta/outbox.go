package rabta

import (
	"context"
	"sync"
	"time"
)

const (
	maxOutboxEntries = 512
	maxOutboxBytes   = 16 * 1024 * 1024
	defaultOutboxTTL = 10 * time.Minute
)

type outboxEntry struct {
	Event     Event
	Body      []byte
	ExpiresAt time.Time
	Delivered map[string]bool
	InFlight  map[string]bool
}

func (p *Pool) addOutbox(ev Event, body []byte) *outboxEntry {
	now := p.now()
	expires := now.Add(defaultOutboxTTL)
	if ev.ExpiresAt > 0 {
		expires = time.Unix(ev.ExpiresAt, 0)
	}
	p.outMu.Lock()
	defer p.outMu.Unlock()
	if ev.ID != "" {
		for _, existing := range p.outbox {
			if existing.Event.ID == ev.ID {
				p.outboxBytes += len(body) - len(existing.Body)
				existing.Body = body
				existing.Event = ev
				existing.ExpiresAt = expires
				p.pruneOutboxLocked(now)
				return existing
			}
		}
	}
	entry := &outboxEntry{
		Event: ev, Body: body, ExpiresAt: expires,
		Delivered: map[string]bool{}, InFlight: map[string]bool{},
	}
	p.outbox = append(p.outbox, entry)
	p.outboxBytes += len(body)
	p.pruneOutboxLocked(now)
	return entry
}

func (p *Pool) pruneOutboxLocked(now time.Time) {
	kept := p.outbox[:0]
	bytes := 0
	for _, entry := range p.outbox {
		if !entry.ExpiresAt.After(now) {
			continue
		}
		kept = append(kept, entry)
		bytes += len(entry.Body)
	}
	for len(kept) > maxOutboxEntries || (len(kept) > 1 && bytes > maxOutboxBytes) {
		bytes -= len(kept[0].Body)
		kept = kept[1:]
	}
	p.outbox = kept
	p.outboxBytes = bytes
}

func (p *Pool) reserveOutbox(entry *outboxEntry, relays []string) []string {
	p.outMu.Lock()
	defer p.outMu.Unlock()
	var targets []string
	for _, relay := range relays {
		if entry.Delivered[relay] || entry.InFlight[relay] {
			continue
		}
		entry.InFlight[relay] = true
		targets = append(targets, relay)
	}
	return targets
}

func (p *Pool) markOutboxDelivered(entry *outboxEntry, relay string) {
	p.outMu.Lock()
	defer p.outMu.Unlock()
	entry.Delivered[relay] = true
	delete(entry.InFlight, relay)
}

func (p *Pool) clearOutboxInFlight(entry *outboxEntry, relay string) {
	p.outMu.Lock()
	defer p.outMu.Unlock()
	delete(entry.InFlight, relay)
}

func (p *Pool) deliverEntry(ctx context.Context, entry *outboxEntry, relays []string) (int, error) {
	var wg sync.WaitGroup
	var mu sync.Mutex
	okCount := 0
	var lastErr error
	for _, relay := range relays {
		wg.Add(1)
		go func(relay string) {
			defer wg.Done()
			if !p.prepareRelay(ctx, relay, opWrite) {
				p.clearOutboxInFlight(entry, relay)
				mu.Lock()
				if lastErr == nil {
					lastErr = errAllRelaysOpen
				}
				mu.Unlock()
				return
			}
			started := time.Now()
			err := p.publishOne(ctx, relay, entry.Body)
			elapsed := time.Since(started)
			if err != nil {
				if isRelayFailure(err) {
					p.recordFailure(relay, opWrite, err)
				}
				p.clearOutboxInFlight(entry, relay)
				mu.Lock()
				lastErr = err
				mu.Unlock()
				return
			}
			p.recordSuccess(relay, opWrite, elapsed)
			p.markOutboxDelivered(entry, relay)
			mu.Lock()
			okCount++
			mu.Unlock()
		}(relay)
	}
	wg.Wait()
	return okCount, lastErr
}

// FlushOutbox retries every unexpired event that has not reached all currently
// configured relays. New relays added later receive retained events here too.
func (p *Pool) FlushOutbox(ctx context.Context) error {
	if p == nil || !p.Enabled() {
		return nil
	}
	p.flushMu.Lock()
	defer p.flushMu.Unlock()
	relays := p.AllRelays()
	p.outMu.Lock()
	p.pruneOutboxLocked(p.now())
	entries := append([]*outboxEntry(nil), p.outbox...)
	p.outMu.Unlock()
	var lastErr error
	for _, entry := range entries {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		targets := p.reserveOutbox(entry, relays)
		if len(targets) == 0 {
			continue
		}
		if _, err := p.deliverEntry(ctx, entry, targets); err != nil {
			lastErr = err
		}
	}
	p.outMu.Lock()
	p.pruneOutboxLocked(p.now())
	p.outMu.Unlock()
	return lastErr
}

// OutboxLen reports how many retained events are currently in the outbox.
func (p *Pool) OutboxLen() int {
	if p == nil {
		return 0
	}
	p.outMu.Lock()
	defer p.outMu.Unlock()
	return len(p.outbox)
}
