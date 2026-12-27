package agent

import (
	"bytes"
	"compress/flate"
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"time"

	"github.com/besoeasy/yantr/daemon/rabta"
	"github.com/besoeasy/yantr/daemon/secure"
)

const (
	StateTipTTL  = 20 * time.Minute
	StateDataTTL = 40 * time.Minute
	// HandshakeTTL bounds hs_init/hs_resp events and retained pending
	// handshakes. Mirrors HANDSHAKE_TTL_SECONDS (1200) in the panel.
	HandshakeTTL          = StateTipTTL
	handshakePendingTTL   = HandshakeTTL
	maxPendingHandshakes  = 32
	stateDataRefreshAfter = 10 * time.Minute
	chunkRawSize          = 32 * 1024
	// Retrying every 5s superseded the single pending handshake before the
	// panel's response arrived; 30s plus retaining every pending SID (below)
	// gives a response ample time to land.
	handshakeRetryAfter = 30 * time.Second
	sessionMaxAge       = 30 * time.Minute
	maxSeenEvents       = 500
	maxPendingEvents    = 256
)

// pendingEvent is an already-verified encrypted command waiting for a session
// matching its SID. Keeping it avoids re-verifying the same Ed25519 signature
// on every poll while the handshake is in progress.
type pendingEvent struct {
	event     rabta.Event
	addedAt   time.Time
	expiresAt int64
}

// pendingHandshake is one in-flight node-initiated handshake, keyed by SID.
type pendingHandshake struct {
	handshake *secure.PendingHandshake
	sentAt    time.Time
}

type HostSummary struct {
	Hostname         string   `json:"hostname,omitempty"`
	DetectedHostname string   `json:"detected_hostname,omitempty"`
	HostnameOverride string   `json:"hostname_override,omitempty"`
	LANIP            string   `json:"lan_ip,omitempty"`
	LANIPOverride    string   `json:"lan_ip_override,omitempty"`
	DetectedLANIP    string   `json:"detected_lan_ip,omitempty"`
	InternetIP       string   `json:"internet_ip,omitempty"`
	OS               string   `json:"os,omitempty"`
	OSName           string   `json:"os_name,omitempty"`
	Arch             string   `json:"arch,omitempty"`
	CPUs             int      `json:"cpus,omitempty"`
	CPUPercent       float64  `json:"cpu_percent"`
	Load1            float64  `json:"load1"`
	UptimeSec        int64    `json:"uptime_sec,omitempty"`
	MemTotalKB       int64    `json:"mem_total_kb,omitempty"`
	MemAvailableKB   int64    `json:"mem_available_kb,omitempty"`
	DiskTotalBytes   uint64   `json:"disk_total_bytes,omitempty"`
	DiskUsedBytes    uint64   `json:"disk_used_bytes,omitempty"`
	TempC            *float64 `json:"temp_c,omitempty"`
	PodmanOK         bool     `json:"podman_ok"`
	PodmanVersion    string   `json:"podman_version,omitempty"`
}

type StateSummary struct {
	Host        HostSummary             `json:"host"`
	Stacks      int                     `json:"stacks"`
	Containers  int                     `json:"containers"`
	Running     int                     `json:"running"`
	Shared      int                     `json:"shared"`
	Version     string                  `json:"version,omitempty"`
	BuildTime   int64                   `json:"build_time"`
	RelayRev    int64                   `json:"relay_rev"`
	Relays      []string                `json:"relays"`
	ActiveRelay string                  `json:"active_relay"`
	RelayHealth []rabta.RelayHealthInfo `json:"relay_health,omitempty"`
}

type StateTipPayload struct {
	Kind          string       `json:"kind"`
	NodeID        string       `json:"node_id"`
	UpdatedAt     int64        `json:"updated_at"`
	StateEventIDs []string     `json:"state_event_ids,omitempty"`
	Summary       StateSummary `json:"summary"`
}

type ChunkPayload struct {
	Kind  string `json:"kind"`
	ID    string `json:"id"`
	Part  int    `json:"part"`
	Parts int    `json:"parts"`
	Enc   string `json:"enc,omitempty"`
	Data  string `json:"data"`
}

type ResultTipPayload struct {
	Kind     string   `json:"kind"`
	ID       string   `json:"id"`
	OK       bool     `json:"ok"`
	Error    string   `json:"error,omitempty"`
	ChunkIDs []string `json:"chunk_ids,omitempty"`
}

func normalizeAdminKey(raw string) (string, error) {
	key := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(raw), "ed25519:"))
	b, err := hex.DecodeString(key)
	if err != nil || len(b) != ed25519.PublicKeySize {
		return "", errors.New("key must be 64 hex characters")
	}
	return key, nil
}

func summarizeState(state *State) StateSummary {
	h := state.Host
	host := HostSummary{
		Hostname: h.Hostname, DetectedHostname: h.DetectedHostname,
		HostnameOverride: h.HostnameOverride, LANIP: h.LANIP, LANIPOverride: h.LANIPOverride,
		DetectedLANIP: h.DetectedLANIP, InternetIP: h.InternetIP,
		OS: h.OS, OSName: h.OSName, Arch: h.Arch, CPUs: h.CPUs,
		CPUPercent: h.CPUPercent, Load1: h.Load1, UptimeSec: h.UptimeSec,
		MemTotalKB: h.MemTotalKB, MemAvailableKB: h.MemAvailableKB,
		DiskTotalBytes: h.DiskTotalBytes, DiskUsedBytes: h.DiskUsedBytes,
		TempC: h.TempC, PodmanOK: h.PodmanOK, PodmanVersion: h.PodmanVersion,
	}
	running := 0
	for _, c := range state.Containers {
		if c.State == "running" {
			running++
		}
	}
	shared := 0
	for _, s := range state.Stacks {
		if s.Proxy != nil {
			shared++
		}
	}
	relays := append([]string(nil), state.Relays...)
	if relays == nil {
		relays = []string{}
	}
	return StateSummary{
		Host: host, Stacks: len(state.Stacks), Containers: len(state.Containers),
		Running: running, Shared: shared, Version: state.Version, BuildTime: state.BuildTime,
		RelayRev: state.RelayRev, Relays: relays, ActiveRelay: state.ActiveRelay,
		RelayHealth: state.RelayHealth,
	}
}

func (a *Agent) buildProtocolEvent(priv ed25519.PrivateKey, collection string, labels []string, ttl time.Duration, data map[string]any) (rabta.Event, error) {
	if ttl <= 0 {
		ttl = ResultTTL
	}
	now := time.Now().Unix()
	return rabta.Sign(priv, rabta.Event{
		Collection: collection,
		CreatedAt:  now,
		ExpiresAt:  now + int64(ttl.Seconds()),
		Labels:     labels,
		Blobs:      []string{},
		Data:       data,
	})
}

func (a *Agent) publishProtocolEvent(ctx context.Context, ev rabta.Event) error {
	if a.Relays == nil {
		return errors.New("no relays configured")
	}
	return a.Relays.Publish(ctx, ev)
}

func (a *Agent) activeSession() *secure.Session {
	a.secMu.Lock()
	defer a.secMu.Unlock()
	s := a.sessions[a.activeSID]
	if s == nil {
		return nil
	}
	if s.Expired(time.Now(), sessionMaxAge) {
		return nil
	}
	return s
}

func (a *Agent) sessionBySID(sid string) *secure.Session {
	a.secMu.Lock()
	defer a.secMu.Unlock()
	return a.sessions[sid]
}

func (a *Agent) addSession(s *secure.Session) {
	if s == nil {
		return
	}
	a.secMu.Lock()
	defer a.secMu.Unlock()
	if a.sessions == nil {
		a.sessions = map[string]*secure.Session{}
	}
	a.sessions[s.SID] = s
	a.activeSID = s.SID
	// A live session supersedes every in-flight node-initiated handshake.
	a.pendingHandshakes = nil
	// Keep the session map bounded; old live sessions still expire naturally.
	if len(a.sessions) > 32 {
		now := time.Now()
		for sid, existing := range a.sessions {
			if existing.Expired(now, time.Hour) && sid != a.activeSID {
				delete(a.sessions, sid)
			}
		}
	}
}

func (a *Agent) hasActiveSession() bool {
	return a.activeSession() != nil
}

func (a *Agent) markSeenEvent(id string) {
	if id == "" {
		return
	}
	if a.seenEventSet == nil {
		a.seenEventSet = map[string]bool{}
	}
	if a.seenEventSet[id] {
		return
	}
	a.seenEventSet[id] = true
	a.seenEventOrder = append(a.seenEventOrder, id)
	if len(a.seenEventOrder) > maxSeenEvents {
		drop := a.seenEventOrder[0]
		a.seenEventOrder = a.seenEventOrder[1:]
		if len(a.seenEventOrder) == 0 {
			a.seenEventSet = map[string]bool{}
		} else if drop == id {
			// Extremely unlikely: id was both oldest and newest.
		} else {
			delete(a.seenEventSet, drop)
		}
	}
}

func (a *Agent) seenEvent(id string) bool {
	if a.seenEventSet == nil {
		// Keep working if tests or older state reset the slice directly.
		if len(a.seenEventOrder) == 0 {
			return false
		}
		a.seenEventSet = make(map[string]bool, len(a.seenEventOrder))
		for _, existing := range a.seenEventOrder {
			a.seenEventSet[existing] = true
		}
	}
	return a.seenEventSet[id]
}

func (a *Agent) rememberPendingEvent(ev rabta.Event) {
	if ev.ID == "" {
		return
	}
	a.pendingMu.Lock()
	defer a.pendingMu.Unlock()
	if a.pendingEvents == nil {
		a.pendingEvents = map[string]pendingEvent{}
	}
	a.prunePendingEventsLocked(time.Now())
	if _, exists := a.pendingEvents[ev.ID]; exists {
		return
	}
	if len(a.pendingEvents) >= maxPendingEvents {
		var oldestID string
		var oldest time.Time
		for id, item := range a.pendingEvents {
			if oldestID == "" || item.addedAt.Before(oldest) {
				oldestID, oldest = id, item.addedAt
			}
		}
		if oldestID != "" {
			delete(a.pendingEvents, oldestID)
		}
	}
	a.pendingEvents[ev.ID] = pendingEvent{event: ev, addedAt: time.Now(), expiresAt: ev.ExpiresAt}
}

func (a *Agent) pendingEventFor(id string) (pendingEvent, bool) {
	a.pendingMu.Lock()
	defer a.pendingMu.Unlock()
	if a.pendingEvents == nil {
		return pendingEvent{}, false
	}
	item, ok := a.pendingEvents[id]
	if !ok {
		return pendingEvent{}, false
	}
	if item.expiresAt > 0 && time.Now().Unix() >= item.expiresAt {
		delete(a.pendingEvents, id)
		return pendingEvent{}, false
	}
	return item, true
}

func (a *Agent) forgetPendingEvent(id string) {
	a.pendingMu.Lock()
	delete(a.pendingEvents, id)
	a.pendingMu.Unlock()
}

func (a *Agent) prunePendingEventsLocked(now time.Time) {
	cutoff := now.Unix()
	for id, item := range a.pendingEvents {
		if (item.expiresAt > 0 && cutoff >= item.expiresAt) || now.Sub(item.addedAt) > StateDataTTL {
			delete(a.pendingEvents, id)
		}
	}
}

// prunePendingHandshakesLocked drops expired pendings and caps the map,
// evicting the oldest first. Caller must hold secMu.
func (a *Agent) prunePendingHandshakesLocked(now time.Time) {
	for sid, p := range a.pendingHandshakes {
		if p.handshake == nil || now.Sub(p.sentAt) > handshakePendingTTL {
			delete(a.pendingHandshakes, sid)
		}
	}
	for len(a.pendingHandshakes) > maxPendingHandshakes {
		oldestSID := ""
		var oldest time.Time
		for sid, p := range a.pendingHandshakes {
			if oldestSID == "" || p.sentAt.Before(oldest) {
				oldestSID, oldest = sid, p.sentAt
			}
		}
		if oldestSID == "" {
			break
		}
		delete(a.pendingHandshakes, oldestSID)
	}
}

func (a *Agent) pendingHandshakeForSID(sid string) *secure.PendingHandshake {
	a.secMu.Lock()
	defer a.secMu.Unlock()
	a.prunePendingHandshakesLocked(time.Now())
	p, ok := a.pendingHandshakes[strings.ToLower(sid)]
	if !ok {
		return nil
	}
	return p.handshake
}

func (a *Agent) ensureHandshake(ctx context.Context) error {
	if a.secIdentity == nil || a.Admin == "" {
		return errors.New("panel identity unavailable")
	}
	if a.activeSession() != nil {
		return nil
	}
	a.secMu.Lock()
	now := time.Now()
	a.prunePendingHandshakesLocked(now)
	if len(a.pendingHandshakes) > 0 && now.Sub(a.handshakeSentAt) < handshakeRetryAfter {
		a.secMu.Unlock()
		return nil
	}
	frame, pending, err := secure.StartHandshake(a.secIdentity, a.Admin, now.Unix())
	if err != nil {
		a.secMu.Unlock()
		return err
	}
	if a.pendingHandshakes == nil {
		a.pendingHandshakes = map[string]pendingHandshake{}
	}
	// Retain earlier pendings keyed by SID: a panel response for any of them
	// can still finish, instead of only the most recent attempt.
	a.pendingHandshakes[strings.ToLower(frame.SID)] = pendingHandshake{handshake: pending, sentAt: now}
	a.handshakeSentAt = now
	a.prunePendingHandshakesLocked(now)
	a.secMu.Unlock()
	ev, err := a.buildProtocolEvent(a.ID.PrivateKey, StateTipCollection,
		[]string{protocolVersion, "admin:" + a.Admin}, HandshakeTTL, secure.InitData(frame))
	if err != nil {
		return err
	}
	return a.publishProtocolEvent(ctx, ev)
}

func (a *Agent) publishHandshakeResponse(ctx context.Context, resp secure.RespFrame) error {
	ev, err := a.buildProtocolEvent(a.ID.PrivateKey, StateTipCollection,
		[]string{protocolVersion, "admin:" + a.Admin}, HandshakeTTL, secure.RespData(resp))
	if err != nil {
		return err
	}
	return a.publishProtocolEvent(ctx, ev)
}

func (a *Agent) publishSessionEvent(ctx context.Context, session *secure.Session, collection string, labels []string, ttl time.Duration, plaintext any) (rabta.Event, error) {
	return a.publishSessionEventOpts(ctx, session, collection, labels, ttl, plaintext, true)
}

func (a *Agent) publishSessionEventOpts(ctx context.Context, session *secure.Session, collection string, labels []string, ttl time.Duration, plaintext any, allowCompress bool) (rabta.Event, error) {
	if session == nil {
		return rabta.Event{}, errors.New("no secure session")
	}
	raw, err := json.Marshal(plaintext)
	if err != nil {
		return rabta.Event{}, err
	}
	var data map[string]any
	if allowCompress {
		data, err = session.Encrypt(collection, raw)
	} else {
		data, err = session.EncryptNoCompress(collection, raw)
	}
	if err != nil {
		return rabta.Event{}, err
	}
	ev, err := a.buildProtocolEvent(a.ID.PrivateKey, collection, labels, ttl, data)
	if err != nil {
		return rabta.Event{}, err
	}
	if err := a.publishProtocolEvent(ctx, ev); err != nil {
		return ev, err
	}
	return ev, nil
}

func chunkBytes(data []byte, size int) [][]byte {
	if size <= 0 {
		size = chunkRawSize
	}
	if len(data) == 0 {
		return [][]byte{[]byte{}}
	}
	var out [][]byte
	for len(data) > 0 {
		n := len(data)
		if n > size {
			n = size
		}
		out = append(out, append([]byte(nil), data[:n]...))
		data = data[n:]
	}
	return out
}

func (a *Agent) publishSnapshot(ctx context.Context, state *State) error {
	if !a.relayReady() {
		return errors.New("relay not configured")
	}
	session := a.activeSession()
	if session == nil {
		return a.ensureHandshake(ctx)
	}
	// Heartbeats carry only the compact summary. Full state is fetched on
	// demand with state.get, so structural changes do not re-encrypt and
	// replicate every snapshot chunk to every relay.
	tip := StateTipPayload{
		Kind: "state_tip", NodeID: a.ID.PubHex, UpdatedAt: state.UpdatedAt,
		Summary: summarizeState(state),
	}
	_, err := a.publishSessionEvent(ctx, session, StateTipCollection,
		[]string{protocolVersion, "admin:" + a.Admin}, a.StateTTL, tip)
	return err
}

func compressPayload(raw []byte) ([]byte, string) {
	if len(raw) < 1024 {
		return raw, ""
	}
	var buf bytes.Buffer
	w, err := flate.NewWriter(&buf, flate.BestSpeed)
	if err != nil {
		return raw, ""
	}
	if _, err := w.Write(raw); err != nil {
		_ = w.Close()
		return raw, ""
	}
	if err := w.Close(); err != nil {
		return raw, ""
	}
	if buf.Len() >= len(raw) {
		return raw, ""
	}
	return buf.Bytes(), "deflate"
}

func decompressPayload(data []byte) ([]byte, error) {
	r := flate.NewReader(bytes.NewReader(data))
	defer r.Close()
	out, err := io.ReadAll(io.LimitReader(r, 4*1024*1024+1))
	if err != nil {
		return nil, err
	}
	if len(out) > 4*1024*1024 {
		return nil, errors.New("decompressed payload exceeds limit")
	}
	return out, nil
}

func (a *Agent) publishResult(ctx context.Context, session *secure.Session, cmd Command, result CommandResult) {
	if session == nil {
		a.logf("yantr: no session to publish result for %s", short(cmd.ID))
		return
	}
	ttl := resultTTL(cmd.Cmd)
	labels := []string{protocolVersion, "admin:" + a.Admin}
	raw, err := json.Marshal(result.Result)
	if err != nil {
		raw = []byte("null")
	}
	encoded, enc := compressPayload(raw)
	parts := chunkBytes(encoded, chunkRawSize)
	chunkIDs := make([]string, 0, len(parts))
	dataLabels := []string{protocolVersion, "admin:" + a.Admin, "type:result-data"}
	for i, part := range parts {
		payload := ChunkPayload{
			Kind: "result_data", ID: result.ID, Part: i, Parts: len(parts),
			Enc: enc, Data: base64.StdEncoding.EncodeToString(part),
		}
		// Chunks already carry compressed bytes (or incompressible raw JSON);
		// skip a second DEFLATE pass over the base64 wrapper.
		ev, err := a.publishSessionEventOpts(ctx, session, ResultDataCollection, dataLabels, ttl, payload, enc == "")
		if err != nil {
			// The event is already in the relay outbox even when no relay was
			// reachable now. Keep enqueueing every remaining chunk and the tip
			// so a later flush delivers the complete result instead of losing
			// everything after the first failed publish.
			a.logf("yantr: publish result chunk %s/%d: %v (queued)", short(cmd.ID), i, err)
		}
		if ev.ID != "" {
			chunkIDs = append(chunkIDs, ev.ID)
		}
	}
	if len(chunkIDs) != len(parts) {
		a.logf("yantr: publish result %s: only %d/%d chunks queued", short(cmd.ID), len(chunkIDs), len(parts))
		return
	}
	tip := ResultTipPayload{
		Kind: "result_tip", ID: result.ID, OK: result.OK, Error: result.Error,
		ChunkIDs: chunkIDs,
	}
	if _, err := a.publishSessionEvent(ctx, session, ResultTipCollection, labels, ttl, tip); err != nil {
		a.logf("yantr: publish result tip %s: %v (queued)", short(cmd.ID), err)
	}
}
