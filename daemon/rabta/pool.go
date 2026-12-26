package rabta

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	// MaxEventBytes matches Rabta's compiled-in 100,000-byte event envelope limit.
	MaxEventBytes  = 100_000
	maxETagEntries = 64

	maxQueryPages = 5
	relayTimeout  = 10 * time.Second
)

var errAllRelaysOpen = errors.New("all relays are unavailable")

// newRelayTransport keeps relay traffic on plain HTTP/1.1 with bounded
// keep-alives. A multiplexed HTTP/2 connection can stay in the pool after a
// network change and make every request hang until the client timeout; on
// HTTP/1.1 a timed-out request closes its connection and the next poll dials
// a fresh one.
func newRelayTransport() *http.Transport {
	return &http.Transport{
		Proxy:                 http.ProxyFromEnvironment,
		DialContext:           (&net.Dialer{Timeout: 5 * time.Second, KeepAlive: 15 * time.Second}).DialContext,
		ForceAttemptHTTP2:     false,
		MaxIdleConns:          16,
		MaxIdleConnsPerHost:   4,
		IdleConnTimeout:       30 * time.Second,
		TLSHandshakeTimeout:   5 * time.Second,
		ExpectContinueTimeout: time.Second,
	}
}

// Pool replicates every event to every configured relay and reads every relay
// on each query. Per-relay directional scores only prioritize and heal relays;
// they never decide whether a relay is used for correctness.
type Pool struct {
	http    *http.Client
	timeout time.Duration

	// etags remembers each query URL's ETag so idle polls answer 304 instead
	// of re-downloading the same event list.
	etagMu sync.Mutex
	etags  map[string]string

	mu       sync.RWMutex
	relays   []string
	fallback []string
	stats    map[string]*relayStats
	now      func() time.Time
	jitterFn func(time.Duration) time.Duration

	outMu       sync.Mutex
	outbox      []*outboxEntry
	outboxBytes int
	flushMu     sync.Mutex
}

// NewPool builds a pool from relay base URLs. Blank and duplicate entries are
// dropped, keeping the first occurrence order.
func NewPool(urls []string) *Pool {
	return newPool(urls, relayTimeout)
}

func newPool(urls []string, timeout time.Duration) *Pool {
	if timeout <= 0 {
		timeout = relayTimeout
	}
	return &Pool{
		http:    &http.Client{Timeout: timeout, Transport: newRelayTransport()},
		timeout: timeout,
		etags:   map[string]string{},
		stats:   map[string]*relayStats{},
		relays:  dedupeRelays(urls),
		now:     time.Now,
	}
}

func (p *Pool) requestTimeout() time.Duration {
	if p.timeout > 0 {
		return p.timeout
	}
	return relayTimeout
}

func normalizeRelayBase(raw string) string {
	return strings.TrimRight(strings.TrimSpace(raw), "/")
}

func dedupeRelays(urls []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, raw := range urls {
		base := normalizeRelayBase(raw)
		if base == "" || seen[base] {
			continue
		}
		seen[base] = true
		out = append(out, base)
	}
	return out
}

func containsRelay(list []string, relay string) bool {
	for _, item := range list {
		if item == relay {
			return true
		}
	}
	return false
}

func (p *Pool) etagFor(url string) string {
	p.etagMu.Lock()
	defer p.etagMu.Unlock()
	return p.etags[url]
}

func (p *Pool) setETag(url string, etag string) {
	p.etagMu.Lock()
	defer p.etagMu.Unlock()
	if etag == "" {
		delete(p.etags, url)
		return
	}
	if _, exists := p.etags[url]; !exists && len(p.etags) >= maxETagEntries {
		clear(p.etags)
	}
	p.etags[url] = etag
}

// Filter selects events from GET /api/v1/events.
type Filter struct {
	Collection string
	Owner      string
	Labels     []string
	Limit      int
	Cursor     string
}

func (f Filter) query() url.Values {
	q := url.Values{}
	if f.Collection != "" {
		q.Set("collection", strings.ToLower(strings.TrimSpace(f.Collection)))
	}
	if f.Owner != "" {
		owner := strings.ToLower(strings.TrimSpace(f.Owner))
		if !strings.HasPrefix(owner, "ed25519:") {
			owner = "ed25519:" + owner
		}
		q.Set("owner", owner)
	}
	if len(f.Labels) > 0 {
		seen := map[string]bool{}
		var labels []string
		for _, l := range f.Labels {
			l = strings.TrimSpace(l)
			if l != "" && !seen[l] {
				seen[l] = true
				labels = append(labels, l)
			}
		}
		if len(labels) > 0 {
			q.Set("labels", strings.Join(labels, ","))
		}
	}
	limit := f.Limit
	if limit <= 0 || limit > 100 {
		limit = 100
	}
	q.Set("limit", strconv.Itoa(limit))
	if f.Cursor != "" {
		q.Set("cursor", f.Cursor)
	}
	return q
}

type listResponse struct {
	Events     []Event `json:"events"`
	NextCursor *string `json:"next_cursor"`
}

// Publish replicates one signed event to every relay. The first relay to
// accept unblocks the caller; relays that are down or circuit-open keep the
// event in the retry outbox until its TTL expires.
func (p *Pool) Publish(ctx context.Context, ev Event) error {
	if p == nil || !p.Enabled() {
		return errors.New("no relays configured")
	}
	body, err := json.Marshal(ev)
	if err != nil {
		return err
	}
	if len(body) > MaxEventBytes {
		return fmt.Errorf("event envelope %d bytes exceeds Rabta %d-byte limit", len(body), MaxEventBytes)
	}
	entry := p.addOutbox(ev, body)
	targets := p.reserveOutbox(entry, p.AllRelays())
	okCount, lastErr := p.deliverEntry(ctx, entry, targets)
	if okCount == 0 {
		if lastErr != nil {
			return lastErr
		}
		return errAllRelaysOpen
	}
	return nil
}

// Query reads every relay in parallel, merges events and dedupes by event ID.
// A failure on one relay never hides events from the others.
func (p *Pool) Query(ctx context.Context, f Filter) ([]Event, error) {
	if p == nil || !p.Enabled() {
		return nil, errors.New("no relays configured")
	}
	relays := p.AllRelays()
	type queryResult struct {
		relay  string
		events []Event
		err    error
	}
	results := make(chan queryResult, len(relays))
	for _, relay := range relays {
		go func(relay string) {
			if !p.prepareRelay(ctx, relay, opRead) {
				results <- queryResult{relay: relay, err: errAllRelaysOpen}
				return
			}
			qctx, cancel := context.WithTimeout(ctx, p.requestTimeout())
			defer cancel()
			started := time.Now()
			events, err := p.queryOne(qctx, relay, f)
			elapsed := time.Since(started)
			if err != nil {
				if isRelayFailure(err) {
					p.recordFailure(relay, opRead, err)
				}
				results <- queryResult{relay: relay, err: err}
				return
			}
			p.recordSuccess(relay, opRead, elapsed)
			results <- queryResult{relay: relay, events: events}
		}(relay)
	}
	var merged []Event
	seen := map[string]bool{}
	okCount := 0
	var lastErr error
	for i := 0; i < len(relays); i++ {
		res := <-results
		if res.err != nil {
			lastErr = res.err
			continue
		}
		okCount++
		for _, ev := range res.events {
			if ev.ID != "" {
				if seen[ev.ID] {
					continue
				}
				seen[ev.ID] = true
			}
			ev.SourceRelay = res.relay
			merged = append(merged, ev)
		}
	}
	if okCount == 0 {
		if lastErr != nil {
			return nil, lastErr
		}
		return nil, errAllRelaysOpen
	}
	sort.SliceStable(merged, func(i, j int) bool {
		if merged[i].CreatedAt != merged[j].CreatedAt {
			return merged[i].CreatedAt < merged[j].CreatedAt
		}
		return merged[i].ID < merged[j].ID
	})
	return merged, nil
}

func (p *Pool) publishOne(ctx context.Context, relay string, body []byte) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, relay+"/api/v1/events", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := p.http.Do(req)
	if err != nil {
		p.dropStaleConnections()
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusOK || resp.StatusCode == http.StatusCreated {
		_, _ = io.Copy(io.Discard, resp.Body)
		return nil
	}
	msg, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
	return &statusError{
		status: resp.StatusCode,
		msg:    fmt.Sprintf("relay status %d: %s", resp.StatusCode, strings.TrimSpace(string(msg))),
	}
}

func (p *Pool) queryOne(ctx context.Context, relay string, f Filter) ([]Event, error) {
	var all []Event
	seenIDs := map[string]bool{}
	cursor := f.Cursor
	seenCursors := map[string]bool{}
	for page := 0; page < maxQueryPages; page++ {
		pageFilter := f
		pageFilter.Cursor = cursor
		events, next, err := p.queryPage(ctx, relay, pageFilter)
		if err != nil {
			if len(all) > 0 {
				return all, nil
			}
			return nil, err
		}
		for _, ev := range events {
			if ev.ID != "" {
				if seenIDs[ev.ID] {
					continue
				}
				seenIDs[ev.ID] = true
			}
			all = append(all, ev)
		}
		if next == "" || seenCursors[next] || len(events) == 0 {
			break
		}
		seenCursors[next] = true
		cursor = next
	}
	return all, nil
}

func (p *Pool) queryPage(ctx context.Context, relay string, f Filter) ([]Event, string, error) {
	u := relay + "/api/v1/events?" + f.query().Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, "", err
	}
	if etag := p.etagFor(u); etag != "" {
		req.Header.Set("If-None-Match", etag)
	}
	resp, err := p.http.Do(req)
	if err != nil {
		p.dropStaleConnections()
		return nil, "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotModified {
		return nil, "", nil
	}
	if resp.StatusCode != http.StatusOK {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
		return nil, "", &statusError{
			status: resp.StatusCode,
			msg:    fmt.Sprintf("%s status %d: %s", relay, resp.StatusCode, strings.TrimSpace(string(msg))),
		}
	}
	p.setETag(u, resp.Header.Get("ETag"))
	var out listResponse
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		p.dropStaleConnections()
		return nil, "", err
	}
	next := ""
	if out.NextCursor != nil {
		next = *out.NextCursor
	}
	return out.Events, next, nil
}
