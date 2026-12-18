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
	maxQueryPages = 5
	relayTimeout  = 10 * time.Second
)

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

// Pool talks to one or more Rabta relays. A single relay is simply a pool of
// one: publishing succeeds when any relay accepts the event, and queries merge
// events from every reachable relay, deduplicated by event id.
type Pool struct {
	relays []string
	http   *http.Client

	// etags remembers each query URL's ETag so idle polls answer 304 instead
	// of re-downloading the same event list.
	etagMu sync.Mutex
	etags  map[string]string
}

// NewPool builds a pool from relay base URLs. Blank and duplicate entries are
// dropped, keeping the first occurrence order.
func NewPool(urls []string) *Pool {
	return newPool(urls, relayTimeout)
}

func newPool(urls []string, timeout time.Duration) *Pool {
	pool := &Pool{
		http:  &http.Client{Timeout: timeout, Transport: newRelayTransport()},
		etags: map[string]string{},
	}
	seen := map[string]bool{}
	for _, raw := range urls {
		base := strings.TrimRight(strings.TrimSpace(raw), "/")
		if base == "" || seen[base] {
			continue
		}
		seen[base] = true
		pool.relays = append(pool.relays, base)
	}
	return pool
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
	return p != nil && len(p.relays) > 0
}

// Relays lists the configured relay base URLs in pool order.
func (p *Pool) Relays() []string {
	if p == nil {
		return nil
	}
	return append([]string(nil), p.relays...)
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

// Publish sends one signed event to every relay in the pool. It succeeds if at
// least one relay accepts it.
func (p *Pool) Publish(ctx context.Context, ev Event) error {
	if !p.Enabled() {
		return errors.New("no relays configured")
	}
	body, err := json.Marshal(ev)
	if err != nil {
		return err
	}
	type result struct {
		relay string
		err   error
	}
	results := make(chan result, len(p.relays))
	var wg sync.WaitGroup
	for _, relay := range p.relays {
		wg.Add(1)
		go func(relay string) {
			defer wg.Done()
			results <- result{relay: relay, err: p.publishOne(ctx, relay, body)}
		}(relay)
	}
	wg.Wait()
	close(results)
	var errs []string
	for r := range results {
		if r.err == nil {
			return nil
		}
		errs = append(errs, fmt.Sprintf("%s: %v", r.relay, r.err))
	}
	return errors.New("publish failed: " + strings.Join(errs, "; "))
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

// Query merges live events across every relay in the pool, deduplicated by
// event id. It fails only when every relay fails.
func (p *Pool) Query(ctx context.Context, f Filter) ([]Event, error) {
	if !p.Enabled() {
		return nil, errors.New("no relays configured")
	}
	type result struct {
		events []Event
		err    error
	}
	ch := make(chan result, len(p.relays))
	var wg sync.WaitGroup
	for _, relay := range p.relays {
		wg.Add(1)
		go func(relay string) {
			defer wg.Done()
			events, err := p.queryOne(ctx, relay, f)
			ch <- result{events: events, err: err}
		}(relay)
	}
	wg.Wait()
	close(ch)

	seen := map[string]bool{}
	var merged []Event
	var errs []string
	okCount := 0
	for r := range ch {
		if r.err != nil {
			errs = append(errs, r.err.Error())
			continue
		}
		okCount++
		for _, ev := range r.events {
			if ev.ID != "" && !seen[ev.ID] {
				seen[ev.ID] = true
				merged = append(merged, ev)
			}
		}
	}
	if okCount == 0 && len(errs) > 0 {
		return nil, errors.New("query failed: " + strings.Join(errs, "; "))
	}
	return merged, nil
}

func (p *Pool) queryOne(ctx context.Context, relay string, f Filter) ([]Event, error) {
	var all []Event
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
		all = append(all, events...)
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
