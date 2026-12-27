package agent

import (
	"context"
	"encoding/json"
	"errors"
	"sort"
	"strings"
	"time"

	"github.com/besoeasy/yantr/daemon/rabta"
	"github.com/besoeasy/yantr/daemon/secure"
)

func (a *Agent) PublishState(ctx context.Context) error {
	if !a.relayReady() {
		return errors.New("relay not configured")
	}
	return a.publishSnapshot(ctx, a.Snapshot(ctx))
}

// pollRelayConfig reads panel-published relay list beacons from every relay
// and applies strictly newer revisions. The panel owns the authoritative list
// and continuously re-broadcasts it, so no handshake session is required.
func (a *Agent) pollRelayConfig(ctx context.Context) (bool, error) {
	events, err := a.Relays.Query(ctx, rabta.Filter{
		Collection: ConfigCollection,
		Owner:      "ed25519:" + a.Admin,
		Labels:     []string{protocolVersion, "admin:" + a.Admin},
		Limit:      100,
	})
	if err != nil {
		return false, err
	}
	changed := false
	for _, ev := range events {
		if ev.ID == "" || a.seenEvent(ev.ID) {
			continue
		}
		if err := rabta.Verify(ev, a.Admin); err != nil {
			a.markSeenEvent(ev.ID)
			continue
		}
		kind, _ := ev.Data["kind"].(string)
		if kind != "relay_config" {
			a.markSeenEvent(ev.ID)
			continue
		}
		rev, ok := eventInt64(ev.Data["relay_rev"])
		if !ok || rev < 0 {
			a.markSeenEvent(ev.ID)
			continue
		}
		rawRelays, ok := eventStringSlice(ev.Data["relays"])
		if !ok {
			a.markSeenEvent(ev.ID)
			continue
		}
		relays, err := rabta.NormalizeRelays(rawRelays)
		if err != nil {
			a.markSeenEvent(ev.ID)
			continue
		}
		a.markSeenEvent(ev.ID)
		a.relayMu.Lock()
		if rev <= a.relayRev {
			a.relayMu.Unlock()
			continue
		}
		a.relayRev = rev
		a.relayMu.Unlock()
		a.Relays.SetRelays(relays)
		if err := a.persistRelayConfig(); err != nil {
			a.logf("yantr: persist relay config: %v", err)
		}
		a.logf("yantr: relay config rev %d: %s", rev, strings.Join(relays, ", "))
		// Deliver queued events to any newly added relay immediately.
		if err := a.Relays.FlushOutbox(ctx); err != nil && ctx.Err() == nil {
			a.logf("yantr: flush outbox after relay config: %v", err)
		}
		a.kickState()
		changed = true
	}
	return changed, nil
}

func eventInt64(v any) (int64, bool) {
	switch n := v.(type) {
	case int64:
		return n, true
	case int:
		return int64(n), true
	case float64:
		if n != float64(int64(n)) {
			return 0, false
		}
		return int64(n), true
	case json.Number:
		i, err := n.Int64()
		return i, err == nil
	}
	return 0, false
}

func eventStringSlice(v any) ([]string, bool) {
	switch list := v.(type) {
	case []string:
		return append([]string(nil), list...), true
	case []any:
		out := make([]string, 0, len(list))
		for _, item := range list {
			s, ok := item.(string)
			if !ok {
				return nil, false
			}
			out = append(out, s)
		}
		return out, true
	}
	return nil, false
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
	// Retry events queued for relays that were down or circuit-open.
	if err := a.Relays.FlushOutbox(ctx); err != nil && ctx.Err() == nil {
		a.logf("yantr: flush outbox: %v", err)
	}
	_, configErr := a.pollRelayConfig(ctx)
	events, err := a.Relays.Query(ctx, rabta.Filter{
		Collection: CmdCollection,
		Owner:      "ed25519:" + a.Admin,
		Labels:     []string{protocolVersion, "to:" + a.ID.PubHex},
		Limit:      100,
	})
	if err != nil {
		if configErr != nil {
			a.logf("yantr: poll relay config: %v", configErr)
		}
		return 0, err
	}
	ordered := append([]rabta.Event(nil), events...)
	sort.SliceStable(ordered, func(i, j int) bool {
		if ordered[i].CreatedAt != ordered[j].CreatedAt {
			return ordered[i].CreatedAt < ordered[j].CreatedAt
		}
		return ordered[i].ID < ordered[j].ID
	})
	// Control frames first so a handshake response in the same batch is usable
	// before processing encrypted commands.
	for _, ev := range ordered {
		kind := secure.FrameKind(ev.Data)
		if kind != "hs_init" && kind != "hs_resp" {
			continue
		}
		if a.seenEvent(ev.ID) {
			continue
		}
		if err := rabta.Verify(ev, a.Admin); err != nil {
			a.markSeenEvent(ev.ID)
			continue
		}
		// Mark seen only once the frame is handled (or provably unusable), so
		// a failed publish can retry on the next poll instead of being lost.
		switch kind {
		case "hs_init":
			init, err := secure.DecodeInit(ev.Data)
			if err != nil {
				a.markSeenEvent(ev.ID)
				continue
			}
			resp, session, err := secure.AcceptHandshake(a.secIdentity, init, time.Now().Unix())
			if err != nil {
				a.markSeenEvent(ev.ID)
				continue
			}
			a.addSession(session)
			if err := a.publishHandshakeResponse(ctx, resp); err != nil {
				a.logf("yantr: publish handshake response: %v", err)
				continue
			}
			a.markSeenEvent(ev.ID)
			a.kickState()
		case "hs_resp":
			resp, err := secure.DecodeResp(ev.Data)
			if err != nil {
				a.markSeenEvent(ev.ID)
				continue
			}
			pending := a.pendingHandshakeForSID(resp.SID)
			if pending == nil {
				// Unknown or expired SID: no retained attempt can use it.
				a.markSeenEvent(ev.ID)
				continue
			}
			session, err := secure.FinishHandshake(a.secIdentity, pending, resp)
			a.markSeenEvent(ev.ID)
			if err != nil {
				// Keep the pending: another response for the same SID may
				// still finish. This frame itself will never verify.
				continue
			}
			a.addSession(session)
			a.kickState()
		}
	}

	var commands []Command
	for _, ev := range ordered {
		if secure.FrameKind(ev.Data) != "msg" {
			continue
		}
		if a.seenEvent(ev.ID) {
			continue
		}
		if _, ok := a.pendingEventFor(ev.ID); !ok {
			if err := rabta.Verify(ev, a.Admin); err != nil {
				a.markSeenEvent(ev.ID)
				continue
			}
		}
		sid := secure.MessageSID(ev.Data)
		session := a.sessionBySID(sid)
		if session == nil {
			// The command may have raced ahead of a handshake. Remember the
			// verified event so later polls retry decryption without repeating
			// Ed25519 verification.
			a.rememberPendingEvent(ev)
			_ = a.ensureHandshake(ctx)
			continue
		}
		plain, err := session.Decrypt(CmdCollection, ev.Data)
		if err != nil {
			a.forgetPendingEvent(ev.ID)
			a.markSeenEvent(ev.ID)
			continue
		}
		var cmd Command
		if err := json.Unmarshal(plain, &cmd); err != nil {
			a.forgetPendingEvent(ev.ID)
			a.markSeenEvent(ev.ID)
			continue
		}
		cmd.SessionSID = sid
		a.forgetPendingEvent(ev.ID)
		a.markSeenEvent(ev.ID)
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
	if a.activeSession() == nil {
		if err := a.ensureHandshake(ctx); err != nil {
			a.logf("yantr: handshake: %v", err)
		}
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
		"stack.get", "volumes.list", "images.list",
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
	case "proxy.set", "proxy.remove", "volume.browse", "images.purge", "volumes.purge", "images.remove", "volumes.remove":
		return 5 * time.Minute
	case "volumes.list", "images.list":
		return 2 * time.Minute
	case "container.exec":
		return 3 * time.Minute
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
	session := a.sessionBySID(cmd.SessionSID)
	if session == nil {
		session = a.activeSession()
	}
	if session == nil {
		a.logf("yantr: no session for result %s", short(cmd.ID))
		return
	}
	pubCtx, pubCancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer pubCancel()
	a.publishResult(pubCtx, session, cmd, result)
}
