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

	// Circuit breaker tuning. Relay selection itself is deterministic; only
	// breaker backoff jitter and periodic timing are randomized.
	failureThreshold = 3
	breakerBase      = 5 * time.Second
	breakerMax       = 5 * time.Minute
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
		MaxIdleConns:          8,
		MaxIdleConnsPerHost:   4,
		IdleConnTimeout:       30 * time.Second,
		TLSHandshakeTimeout:   5 * time.Second,
		ExpectContinueTimeout: time.Second,
	}
}

type relayBreaker struct {
	failures  int
	opens     int
	openUntil time.Time
}

// Pool talks to Rabta relays through one sticky active relay chosen by
// rendezvous hashing of the node key and relay URL. Publishing and querying
// use that active relay only. Consecutive failures open a circuit breaker,
// switch to the next deterministic healthy relay and probe recovered relays
// through GET /api/v1/health before reuse. BOOTSTRAP_NODES relays are used
// only as a fallback when every synced relay is unavailable.
type Pool struct {
	http *http.Client

	// etags remembers each query URL's ETag so idle polls answer 304 instead
	// of re-downloading the same event list.
	etagMu sync.Mutex
	etags  map[string]string

	mu       sync.RWMutex
	relays   []string
	fallback []string
	nodeKey  string
	active   string
	breakers map[string]*relayBreaker
	onActive func(string)
	now      func() time.Time
	jitterFn func(time.Duration) time.Duration
}

// NewPool builds a pool from relay base URLs. Blank and duplicate entries are
// dropped, keeping the first occurrence order.
func NewPool(urls []string) *Pool {
	return newPool(urls, relayTimeout)
}

func newPool(urls []string, timeout time.Duration) *Pool {
	return &Pool{
		http:     &http.Client{Timeout: timeout, Transport: newRelayTransport()},
		etags:    map[string]string{},
		breakers: map[string]*relayBreaker{},
		relays:   dedupeRelays(urls),
		now:      time.Now,
	}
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

func (p *Pool) setETag(url, etag string) {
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
	Since      int64
	Until      int64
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
	if f.Since > 0 {
		q.Set("since", strconv.FormatInt(f.Since, 10))
	}
	if f.Until > 0 {
		q.Set("until", strconv.FormatInt(f.Until, 10))
	}
	return q
}

type listResponse struct {
	Events     []Event `json:"events"`
	NextCursor *string `json:"next_cursor"`
}

// Publish sends one signed event to the active relay, failing over when the
// circuit breaker opens on that relay. Events exceeding MaxEventBytes fail
// immediately without tripping relay breakers.
func (p *Pool) Publish(ctx context.Context, ev Event) error {
	body, err := json.Marshal(ev)
	if err != nil {
		return err
	}
	if len(body) > MaxEventBytes {
		return fmt.Errorf("event envelope %d bytes exceeds Rabta %d-byte limit", len(body), MaxEventBytes)
	}
	return p.withRelay(ctx, func(relay string) error {
		return p.publishOne(ctx, relay, body)
	})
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
	return fmt.Errorf("relay status %d: %s", resp.StatusCode, strings.TrimSpace(string(msg)))
}

// Query reads this node's events from the active relay.
func (p *Pool) Query(ctx context.Context, f Filter) ([]Event, error) {
	var events []Event
	err := p.withRelay(ctx, func(relay string) error {
		evs, err := p.queryOne(ctx, relay, f)
		if err != nil {
			return err
		}
		events = evs
		return nil
	})
	if err != nil {
		return nil, err
	}
	return events, nil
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
		return nil, "", fmt.Errorf("%s status %d: %s", relay, resp.StatusCode, strings.TrimSpace(string(msg)))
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
