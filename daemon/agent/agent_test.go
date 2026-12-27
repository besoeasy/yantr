package agent

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/besoeasy/yantr/daemon/identity"
	"github.com/besoeasy/yantr/daemon/rabta"
	"github.com/besoeasy/yantr/daemon/secure"
)

// fakeRelay is an in-memory Rabta relay.
type fakeRelay struct {
	mu         sync.Mutex
	events     map[string]rabta.Event
	order      []string
	failWrites bool
}

func newFakeRelay() *fakeRelay {
	return &fakeRelay{events: map[string]rabta.Event{}}
}

func (f *fakeRelay) add(ev rabta.Event) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, exists := f.events[ev.ID]; !exists {
		f.order = append(f.order, ev.ID)
	}
	f.events[ev.ID] = ev
}

func (f *fakeRelay) handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/events" {
			http.NotFound(w, r)
			return
		}
		switch r.Method {
		case http.MethodPost:
			f.mu.Lock()
			fail := f.failWrites
			f.mu.Unlock()
			if fail {
				http.Error(w, "relay write unavailable", http.StatusBadGateway)
				return
			}
			var ev rabta.Event
			if err := json.NewDecoder(r.Body).Decode(&ev); err != nil {
				http.Error(w, err.Error(), 400)
				return
			}
			if err := rabta.Verify(ev, ""); err != nil {
				http.Error(w, err.Error(), 401)
				return
			}
			f.add(ev)
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]string{"id": ev.ID})
		case http.MethodGet:
			q := r.URL.Query()
			collection := q.Get("collection")
			owner := strings.ToLower(q.Get("owner"))
			var wantLabels []string
			if l := q.Get("labels"); l != "" {
				wantLabels = strings.Split(l, ",")
			}
			f.mu.Lock()
			var list []rabta.Event
			for _, id := range f.order {
				ev := f.events[id]
				if collection != "" && ev.Collection != collection {
					continue
				}
				if owner != "" && strings.ToLower(ev.Owner) != owner {
					continue
				}
				if !containsAll(ev.Labels, wantLabels) {
					continue
				}
				list = append(list, ev)
			}
			f.mu.Unlock()
			sort.Slice(list, func(i, j int) bool {
				if list[i].CreatedAt != list[j].CreatedAt {
					return list[i].CreatedAt > list[j].CreatedAt
				}
				return list[i].ID > list[j].ID
			})
			if list == nil {
				list = []rabta.Event{}
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{"events": list, "next_cursor": nil})
		default:
			http.Error(w, "method not allowed", 405)
		}
	})
}

func containsAll(have, want []string) bool {
	set := map[string]bool{}
	for _, h := range have {
		set[h] = true
	}
	for _, w := range want {
		if !set[w] {
			return false
		}
	}
	return true
}

type fakePodman struct {
	containers     []ContainerInfo
	actions        []string
	logs           string
	logsTimestamps bool
	execResult     ExecResult
	execErr        error
	execCommand    string
	execTimeout    time.Duration
	infoErr        error
	version        string
	volumes        []VolumeInfo
	images         []ImageInfo
	browseSpecs    []BrowseSpec
	browsePort     int
	browseErr      error
	tunnelSpecs    []TunnelSpec
	tunnelErr      error
	running        map[string]bool
	volumesErr     error
	imagesErr      error
	purgeErrors    map[string]error
	details        map[string]ContainerDetail
}

func (f *fakePodman) Containers(ctx context.Context) ([]ContainerInfo, error) {
	return f.containers, nil
}
func (f *fakePodman) Start(ctx context.Context, id string) error {
	f.actions = append(f.actions, "start:"+id)
	return nil
}
func (f *fakePodman) Stop(ctx context.Context, id string) error {
	f.actions = append(f.actions, "stop:"+id)
	return nil
}
func (f *fakePodman) Restart(ctx context.Context, id string) error {
	f.actions = append(f.actions, "restart:"+id)
	return nil
}
func (f *fakePodman) Remove(ctx context.Context, id string) error {
	f.actions = append(f.actions, "remove:"+id)
	return nil
}
func (f *fakePodman) Logs(ctx context.Context, id string, tail int, timestamps bool) (string, error) {
	f.logsTimestamps = timestamps
	return f.logs, nil
}
func (f *fakePodman) Exec(ctx context.Context, id string, command string, timeout time.Duration) (ExecResult, error) {
	f.execCommand = command
	f.execTimeout = timeout
	if f.execErr != nil {
		return ExecResult{}, f.execErr
	}
	res := f.execResult
	res.ID = id
	res.Command = command
	return res, nil
}
func (f *fakePodman) Inspect(ctx context.Context, id string) (ContainerDetail, error) {
	if f.details != nil {
		if detail, ok := f.details[id]; ok {
			return detail, nil
		}
	}
	return ContainerDetail{}, errors.New("container not found")
}

func (f *fakePodman) Stats(ctx context.Context, id string) (ContainerStats, error) {
	return ContainerStats{
		ID:            id,
		CPUPerc:       12.5,
		MemUsageBytes: 1024 * 1024,
		MemLimitBytes: 1024 * 1024 * 1024,
		MemPerc:       0.1,
		PIDs:          3,
	}, nil
}
func (f *fakePodman) Volumes(ctx context.Context) ([]VolumeInfo, error) {
	if f.volumesErr != nil {
		return nil, f.volumesErr
	}
	return f.volumes, nil
}
func (f *fakePodman) Images(ctx context.Context) ([]ImageInfo, error) {
	if f.imagesErr != nil {
		return nil, f.imagesErr
	}
	return f.images, nil
}
func (f *fakePodman) PurgeImages(ctx context.Context) (PurgeResult, error) {
	res := PurgeResult{Removed: []string{}}
	kept := f.images[:0]
	for _, img := range f.images {
		if img.InUse {
			kept = append(kept, img)
			continue
		}
		if err := f.purgeErrors[img.ID]; err != nil {
			res.Errors = append(res.Errors, PurgeFailure{Name: img.ID, Error: err.Error()})
			kept = append(kept, img)
			continue
		}
		f.actions = append(f.actions, "image.remove:"+img.ID)
		res.Removed = append(res.Removed, img.ID)
		res.FreedBytes += img.SizeBytes
	}
	f.images = kept
	res.Count = len(res.Removed)
	return res, nil
}
func (f *fakePodman) PurgeVolumes(ctx context.Context, protected map[string]bool) (PurgeResult, error) {
	res := PurgeResult{Removed: []string{}}
	kept := f.volumes[:0]
	for _, v := range f.volumes {
		if v.InUse || protected[v.Name] {
			kept = append(kept, v)
			continue
		}
		if err := f.purgeErrors[v.Name]; err != nil {
			res.Errors = append(res.Errors, PurgeFailure{Name: v.Name, Error: err.Error()})
			kept = append(kept, v)
			continue
		}
		f.actions = append(f.actions, "volume.remove:"+v.Name)
		res.Removed = append(res.Removed, v.Name)
		res.FreedBytes += v.SizeBytes
	}
	f.volumes = kept
	res.Count = len(res.Removed)
	return res, nil
}
func (f *fakePodman) RemoveImage(ctx context.Context, id string) (PurgeResult, error) {
	for _, img := range f.images {
		if img.ID != id && img.ShortID != id {
			continue
		}
		if img.InUse {
			return PurgeResult{}, errors.New("image is in use")
		}
		if err := f.purgeErrors[img.ID]; err != nil {
			return PurgeResult{}, err
		}
		kept := f.images[:0]
		for _, candidate := range f.images {
			if candidate.ID != img.ID {
				kept = append(kept, candidate)
			}
		}
		f.images = kept
		label := img.ID
		if len(img.Tags) > 0 {
			label = img.Tags[0]
		}
		f.actions = append(f.actions, "image.remove:"+img.ID)
		return PurgeResult{Removed: []string{label}, Count: 1, FreedBytes: img.SizeBytes}, nil
	}
	return PurgeResult{}, errors.New("image not found")
}
func (f *fakePodman) RemoveVolume(ctx context.Context, name string, protected map[string]bool) (PurgeResult, error) {
	for _, v := range f.volumes {
		if v.Name != name {
			continue
		}
		if v.InUse || protected[v.Name] {
			return PurgeResult{}, errors.New("volume is protected")
		}
		if err := f.purgeErrors[v.Name]; err != nil {
			return PurgeResult{}, err
		}
		kept := f.volumes[:0]
		for _, candidate := range f.volumes {
			if candidate.Name != name {
				kept = append(kept, candidate)
			}
		}
		f.volumes = kept
		f.actions = append(f.actions, "volume.remove:"+name)
		return PurgeResult{Removed: []string{name}, Count: 1, FreedBytes: v.SizeBytes}, nil
	}
	return PurgeResult{}, errors.New("volume not found")
}
func (f *fakePodman) VolumeExists(ctx context.Context, name string) (bool, error) {
	for _, v := range f.volumes {
		if v.Name == name {
			return true, nil
		}
	}
	return false, nil
}
func (f *fakePodman) ContainerRunning(ctx context.Context, id string) (bool, error) {
	if f.running != nil {
		return f.running[id], nil
	}
	return strings.HasPrefix(id, "browse-"), nil
}
func (f *fakePodman) StartBrowse(ctx context.Context, spec BrowseSpec) (string, int, error) {
	f.browseSpecs = append(f.browseSpecs, spec)
	f.actions = append(f.actions, "browse:"+spec.Volume)
	if f.browseErr != nil {
		return "", 0, f.browseErr
	}
	port := f.browsePort
	if port == 0 {
		port = 18080 + len(f.browseSpecs) - 1
	}
	return "browse-" + spec.Volume, port, nil
}
func (f *fakePodman) SweepBrowsers(ctx context.Context) error {
	f.actions = append(f.actions, "sweep")
	return nil
}
func (f *fakePodman) StartTunnel(ctx context.Context, spec TunnelSpec, onURL func(string), onLine func(string), onExit func(error)) (func(), error) {
	f.tunnelSpecs = append(f.tunnelSpecs, spec)
	f.actions = append(f.actions, "tunnel:"+spec.StackID)
	if f.tunnelErr != nil {
		return nil, f.tunnelErr
	}
	return func() { f.actions = append(f.actions, "tunnel-stop:"+spec.StackID) }, nil
}
func (f *fakePodman) SweepTunnels(ctx context.Context) error {
	f.actions = append(f.actions, "sweep-tunnels")
	return nil
}
func (f *fakePodman) Info(ctx context.Context) (PodmanInfo, error) {
	if f.infoErr != nil {
		return PodmanInfo{}, f.infoErr
	}
	return PodmanInfo{
		Version:    f.version,
		APIVersion: f.version,
		Driver:     "overlay",
		RootDir:    "/var/lib/containers/storage",
		RunRoot:    "/run/containers/storage",
		SocketPath: "/run/podman/podman.sock",
		Rootless:   true,
	}, nil
}

type fakeCompose struct {
	calls    []string
	fail     bool
	lines    []string
	streamed bool
	block    chan struct{}
}

func (f *fakeCompose) Run(ctx context.Context, dir, project, composePath string, action ...string) (string, error) {
	call := project + ":" + strings.Join(action, " ")
	f.calls = append(f.calls, call)
	if f.block != nil {
		<-f.block
	}
	if f.fail {
		return "", errors.New("compose exploded")
	}
	return "ok " + call, nil
}

func (f *fakeCompose) RunStream(ctx context.Context, dir, project, composePath string, onLine func(string), action ...string) (string, error) {
	f.streamed = true
	if onLine != nil {
		for _, line := range f.lines {
			onLine(line)
		}
	}
	return f.Run(ctx, dir, project, composePath, action...)
}

const demoCompose = `
x-yantr:
  name: "demo"
  description: "Demo app"
  website: "https://example.com/"
  notes:
    - "Say hi"
  ports:
    - {port: 3000, protocol: HTTP, show: true, label: "Web UI", service: web}

services:
  web:
    image: nginx:alpine
    ports:
      - "8080:3000"
`

type testEnv struct {
	t                *testing.T
	dir              string
	rt               *httptest.Server
	relay            *fakeRelay
	admin            *identity.Identity
	adminPub         []byte
	agent            *Agent
	podman           *fakePodman
	compose          *fakeCompose
	adminSec         *secure.Identity
	adminSession     *secure.Session
	adminSessions    map[string]*secure.Session
	seenResultEvents map[string]bool
	resultCache      map[string]CommandResult
}

// installSession creates a real v2 handshake session between the test admin
// and the agent, storing both sides.
func (e *testEnv) installSession() {
	e.t.Helper()
	adminSec, err := secure.IdentityFromEd25519Seed(e.admin.SeedHex)
	if err != nil {
		e.t.Fatal(err)
	}
	init, pending, err := secure.StartHandshake(adminSec, e.agent.ID.PubHex, time.Now().Unix())
	if err != nil {
		e.t.Fatal(err)
	}
	resp, nodeSession, err := secure.AcceptHandshake(e.agent.secIdentity, init, time.Now().Unix())
	if err != nil {
		e.t.Fatal(err)
	}
	adminSession, err := secure.FinishHandshake(adminSec, pending, resp)
	if err != nil {
		e.t.Fatal(err)
	}
	e.adminSec = adminSec
	e.adminSession = adminSession
	e.adminSessions = map[string]*secure.Session{adminSession.SID: adminSession}
	e.seenResultEvents = map[string]bool{}
	e.resultCache = map[string]CommandResult{}
	e.agent.addSession(nodeSession)
}

func newTestEnv(t *testing.T) *testEnv {
	t.Helper()
	relay := newFakeRelay()
	srv := httptest.NewServer(relay.handler())
	t.Cleanup(srv.Close)

	admin, err := identity.FromSeedHex(strings.Repeat("11", 32))
	if err != nil {
		t.Fatal(err)
	}
	adminPub, _ := hex.DecodeString(admin.PubHex)

	dir := t.TempDir()
	podman := &fakePodman{
		version: "5.0.0",
		containers: []ContainerInfo{{
			ID:      "abc123",
			Name:    "demo-web-1",
			Image:   "nginx:alpine",
			State:   "running",
			Status:  "Up 1 minute",
			Stack:   "yantr-demo",
			Service: "web",
			Ports:   []PortMapping{{ContainerPort: 3000, HostPort: 8080, Protocol: "tcp"}},
		}},
	}
	compose := &fakeCompose{}
	a, err := New(Config{
		DataDir:     dir,
		Name:        "test-node",
		Version:     "test",
		AdminPubHex: admin.PubHex,
		Relays:      rabta.NewPool([]string{srv.URL}),
		Podman:      podman,
		Compose:     compose,
		Logf:        func(string, ...any) {},
	})
	if err != nil {
		t.Fatal(err)
	}
	a.detectLANIP = func() string { return "" }
	e := &testEnv{t: t, dir: dir, rt: srv, relay: relay, admin: admin, adminPub: adminPub, agent: a, podman: podman, compose: compose}
	e.installSession()
	return e
}

func (e *testEnv) commandEvent(seq int64, id, cmd string, args any) rabta.Event {
	e.t.Helper()
	var raw json.RawMessage
	if args != nil {
		b, err := json.Marshal(args)
		if err != nil {
			e.t.Fatal(err)
		}
		raw = b
	}
	plain, err := json.Marshal(Command{Seq: seq, ID: id, Cmd: cmd, Args: raw, Ts: time.Now().Unix()})
	if err != nil {
		e.t.Fatal(err)
	}
	if e.adminSession == nil {
		e.t.Fatal("test session not installed")
	}
	data, err := e.adminSession.Encrypt(CmdCollection, plain)
	if err != nil {
		e.t.Fatal(err)
	}
	now := time.Now().Unix()
	ev, err := rabta.Sign(e.admin.PrivateKey, rabta.Event{
		Collection: CmdCollection,
		CreatedAt:  now,
		ExpiresAt:  now + 300,
		Labels:     []string{protocolVersion, "to:" + e.agent.ID.PubHex},
		Data:       data,
	})
	if err != nil {
		e.t.Fatal(err)
	}
	return ev
}

func (e *testEnv) sendCommand(seq int64, id, cmd string, args any) {
	e.t.Helper()
	e.relay.add(e.commandEvent(seq, id, cmd, args))
}

// waitIdle blocks until the serial mutation worker has nothing left to run,
// so assertions after PollOnce see the effects of queued stack/volume actions.
func (e *testEnv) waitIdle() {
	e.t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		e.agent.mutMu.Lock()
		idle := !e.agent.mutRunning && len(e.agent.mutQueue) == 0
		e.agent.mutMu.Unlock()
		if idle {
			return
		}
		if time.Now().After(deadline) {
			e.t.Fatal("mutation queue did not drain")
		}
		time.Sleep(2 * time.Millisecond)
	}
}

func (e *testEnv) results() []CommandResult {
	e.t.Helper()
	e.waitIdle()
	return e.resultsNoWait()
}

// resultsNoWait reads the result events already on the relay without waiting
// for the mutation worker, for tests that assert on in-flight behavior.
func (e *testEnv) resultsNoWait() []CommandResult {
	e.t.Helper()
	e.relay.mu.Lock()
	defer e.relay.mu.Unlock()
	byID := make(map[string]rabta.Event, len(e.relay.events))
	for id, ev := range e.relay.events {
		byID[id] = ev
	}
	var out []CommandResult
	for _, ev := range e.relay.events {
		if ev.Collection != ResultTipCollection || ev.Owner != "ed25519:"+e.agent.ID.PubHex {
			continue
		}
		if e.seenResultEvents[ev.ID] {
			continue
		}
		if err := rabta.Verify(ev, e.agent.ID.PubHex); err != nil {
			e.t.Fatalf("result signature: %v", err)
		}
		sid := secure.MessageSID(ev.Data)
		session := e.adminSessions[sid]
		if session == nil {
			session = e.adminSession
		}
		if session == nil {
			e.t.Fatalf("no admin session for result sid %q", sid)
		}
		plain, err := session.Decrypt(ResultTipCollection, ev.Data)
		if err != nil {
			e.t.Fatalf("decrypt result tip: %v", err)
		}
		var tip ResultTipPayload
		if err := json.Unmarshal(plain, &tip); err != nil {
			e.t.Fatalf("result tip json: %v", err)
		}
		var result any
		if len(tip.ChunkIDs) > 0 {
			var buf bytes.Buffer
			payloadEnc := map[string]string{}
			for _, chunkID := range tip.ChunkIDs {
				cev, ok := byID[chunkID]
				if !ok {
					e.t.Fatalf("missing result chunk %s", chunkID)
				}
				if err := rabta.Verify(cev, e.agent.ID.PubHex); err != nil {
					e.t.Fatalf("chunk signature: %v", err)
				}
				chunkSession := e.adminSessions[secure.MessageSID(cev.Data)]
				if chunkSession == nil {
					chunkSession = session
				}
				chunkPlain, err := chunkSession.Decrypt(ResultDataCollection, cev.Data)
				if err != nil {
					e.t.Fatalf("decrypt chunk: %v", err)
				}
				var cp ChunkPayload
				if err := json.Unmarshal(chunkPlain, &cp); err != nil {
					e.t.Fatalf("chunk json: %v", err)
				}
				if cp.Enc != "" {
					payloadEnc[tip.ID] = cp.Enc
				}
				raw, err := base64.StdEncoding.DecodeString(cp.Data)
				if err != nil {
					e.t.Fatalf("chunk base64: %v", err)
				}
				buf.Write(raw)
			}
			out := buf.Bytes()
			if payloadEnc[tip.ID] == "deflate" {
				out, err = decompressPayload(out)
				if err != nil {
					e.t.Fatalf("decompress result: %v", err)
				}
			}
			if err := json.Unmarshal(out, &result); err != nil {
				e.t.Fatalf("result json: %v", err)
			}
		}
		e.seenResultEvents[ev.ID] = true
		e.resultCache[tip.ID] = CommandResult{ID: tip.ID, OK: tip.OK, Result: result, Error: tip.Error}
	}
	for _, res := range e.resultCache {
		out = append(out, res)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

func (e *testEnv) stateSnapshot() (StateTipPayload, State, []rabta.Event) {
	e.t.Helper()
	e.relay.mu.Lock()
	defer e.relay.mu.Unlock()
	byID := make(map[string]rabta.Event, len(e.relay.events))
	for id, ev := range e.relay.events {
		byID[id] = ev
	}
	var tipEv *rabta.Event
	for _, ev := range e.relay.events {
		if ev.Collection != StateTipCollection || ev.Owner != "ed25519:"+e.agent.ID.PubHex {
			continue
		}
		if secure.FrameKind(ev.Data) != "msg" {
			continue
		}
		if tipEv == nil || ev.CreatedAt >= tipEv.CreatedAt {
			copy := ev
			tipEv = &copy
		}
	}
	if tipEv == nil {
		e.t.Fatal("no state tip event")
	}
	if err := rabta.Verify(*tipEv, e.agent.ID.PubHex); err != nil {
		e.t.Fatalf("state tip signature: %v", err)
	}
	sid := secure.MessageSID(tipEv.Data)
	session := e.adminSessions[sid]
	if session == nil {
		session = e.adminSession
	}
	plain, err := session.Decrypt(StateTipCollection, tipEv.Data)
	if err != nil {
		e.t.Fatalf("decrypt state tip: %v", err)
	}
	var tip StateTipPayload
	if err := json.Unmarshal(plain, &tip); err != nil {
		e.t.Fatalf("state tip json: %v", err)
	}
	events := []rabta.Event{*tipEv}
	if len(tip.StateEventIDs) > 0 {
		// Legacy output if a test explicitly requests chunk publication.
		var buf bytes.Buffer
		for _, id := range tip.StateEventIDs {
			ev, ok := byID[id]
			if !ok {
				e.t.Fatalf("missing state data event %s", id)
			}
			chunkSession := e.adminSessions[secure.MessageSID(ev.Data)]
			if chunkSession == nil {
				chunkSession = session
			}
			chunkPlain, err := chunkSession.Decrypt(StateDataCollection, ev.Data)
			if err != nil {
				e.t.Fatalf("decrypt state data: %v", err)
			}
			var cp ChunkPayload
			if err := json.Unmarshal(chunkPlain, &cp); err != nil {
				e.t.Fatalf("state chunk json: %v", err)
			}
			raw, err := base64.StdEncoding.DecodeString(cp.Data)
			if err != nil {
				e.t.Fatalf("state chunk base64: %v", err)
			}
			buf.Write(raw)
			events = append(events, ev)
		}
		var state State
		if err := json.Unmarshal(buf.Bytes(), &state); err != nil {
			e.t.Fatalf("state json: %v", err)
		}
		return tip, state, events
	}
	// Heartbeats now carry only summaries; full state comes from state.get.
	state := e.agent.Snapshot(context.Background())
	return tip, *state, events
}

func TestDeployPingWatermarkAndState(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()

	e.sendCommand(100, "cmd-deploy", "stack.deploy", map[string]any{"id": "demo", "compose": demoCompose})
	e.sendCommand(101, "cmd-ping", "ping", nil)
	if err := e.agent.PollOnce(ctx); err != nil {
		t.Fatal(err)
	}

	results := e.results()
	if len(results) != 2 {
		t.Fatalf("results = %d, want 2: %+v", len(results), results)
	}
	byID := map[string]CommandResult{}
	for _, r := range results {
		byID[r.ID] = r
	}
	if !byID["cmd-deploy"].OK {
		t.Fatalf("deploy failed: %s", byID["cmd-deploy"].Error)
	}
	if !byID["cmd-ping"].OK {
		t.Fatalf("ping failed: %s", byID["cmd-ping"].Error)
	}
	if len(e.compose.calls) != 1 || !strings.Contains(e.compose.calls[0], "up -d") {
		t.Errorf("compose calls = %v", e.compose.calls)
	}

	// Stack files written with metadata.
	composePath := filepath.Join(e.dir, "stacks", "demo", "compose.yml")
	if _, err := os.Stat(composePath); err != nil {
		t.Fatalf("compose file: %v", err)
	}
	stack, err := e.agent.Stacks.Get("demo")
	if err != nil {
		t.Fatal(err)
	}
	if stack.Metadata.Name != "demo" || len(stack.Metadata.Ports) != 1 || stack.Metadata.Ports[0].Label != "Web UI" {
		t.Errorf("stack metadata = %+v", stack.Metadata)
	}

	// Re-polling the same events must not re-execute.
	if err := e.agent.PollOnce(ctx); err != nil {
		t.Fatal(err)
	}
	if len(e.results()) != 2 || len(e.compose.calls) != 1 {
		t.Errorf("duplicate execution: results=%d calls=%v", len(e.results()), e.compose.calls)
	}

	// Stale seq ignored.
	e.sendCommand(50, "cmd-stale", "container.stop", map[string]any{"id": "abc123"})
	if err := e.agent.PollOnce(ctx); err != nil {
		t.Fatal(err)
	}
	if len(e.results()) != 2 {
		t.Errorf("stale command executed: %+v", e.results())
	}

	// Forged event with admin owner but bad signature is ignored.
	forged := e.commandEvent(102, "cmd-forged", "container.stop", map[string]any{"id": "abc123"})
	forged.Sig = strings.Repeat("00", 64)
	e.relay.add(forged)
	if err := e.agent.PollOnce(ctx); err != nil {
		t.Fatal(err)
	}
	if len(e.results()) != 2 {
		t.Errorf("forged command executed")
	}

	// Container commands execute via fake podman.
	e.sendCommand(103, "cmd-start", "container.start", map[string]any{"id": "abc123"})
	e.sendCommand(104, "cmd-stats", "container.stats", map[string]any{"id": "abc123"})
	if err := e.agent.PollOnce(ctx); err != nil {
		t.Fatal(err)
	}
	if len(e.podman.actions) != 1 || e.podman.actions[0] != "start:abc123" {
		t.Errorf("podman actions = %v", e.podman.actions)
	}
	for _, r := range e.results() {
		byID[r.ID] = r
	}
	if !byID["cmd-stats"].OK {
		t.Errorf("stats failed: %+v", byID["cmd-stats"])
	}

	// Publish state and decrypt it from the panel side.
	if err := e.agent.PublishState(ctx); err != nil {
		t.Fatal(err)
	}
	tip, st, stateEvents := e.stateSnapshot()
	if tip.NodeID != e.agent.ID.PubHex || len(tip.StateEventIDs) != 0 {
		t.Fatalf("state tip = %+v", tip)
	}
	if tip.Summary.Stacks != 1 || tip.Summary.Containers != 1 || tip.Summary.Running != 1 || tip.Summary.Version != "test" {
		t.Fatalf("state summary = %+v", tip.Summary)
	}
	for _, ev := range e.relay.events {
		switch ev.Collection {
		case StateTipCollection:
			want := int64(DefaultStateTTL.Seconds())
			if got := ev.ExpiresAt - ev.CreatedAt; got != want {
				t.Errorf("%s event TTL = %ds, want %ds", ev.Collection, got, want)
			}
		case StateDataCollection:
			want := int64(StateDataTTL.Seconds())
			if got := ev.ExpiresAt - ev.CreatedAt; got != want {
				t.Errorf("%s event TTL = %ds, want %ds", ev.Collection, got, want)
			}
		case ResultTipCollection:
			ttl := ev.ExpiresAt - ev.CreatedAt
			if ttl != int64(ResultTTL.Seconds()) && ttl != int64(StackResultTTL.Seconds()) {
				t.Errorf("%s event TTL = %ds, want result TTL", ev.Collection, ttl)
			}
		}
	}
	if got := resultTTL("stack.deploy"); got != StackResultTTL {
		t.Errorf("resultTTL(stack.deploy) = %v, want %v", got, StackResultTTL)
	}
	if got := resultTTL("container.stats"); got != ResultTTL {
		t.Errorf("resultTTL(container.stats) = %v, want %v", got, ResultTTL)
	}
	if len(stateEvents) == 0 {
		t.Fatal("no state events")
	}
	wantName := nodeDisplayName(e.agent.ID.PubHex)
	if st.NodeID != e.agent.ID.PubHex || st.NodeName != wantName {
		t.Errorf("state identity = %+v, want NodeName=%q", st, wantName)
	}
	if len(st.Stacks) != 1 || st.Stacks[0].Status != "running" || st.Stacks[0].Running != 1 {
		t.Errorf("stack status = %+v", st.Stacks)
	}
	if len(st.Containers) != 1 || len(st.Host.PodmanVersion) == 0 || !st.Host.PodmanOK {
		t.Errorf("containers/host = %+v %+v", st.Containers, st.Host)
	}

	// Node JSON on both the root and /api/node.
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "http://example.com:2468/", nil)
	Handler(e.agent).ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("root status = %d", rec.Code)
	}
	body := rec.Body.String()
	for _, want := range []string{e.agent.ID.PubHex, "http://example.com:8080", wantName, `"links"`} {
		if !strings.Contains(body, want) {
			t.Errorf("root JSON missing %q", want)
		}
	}
	rec = httptest.NewRecorder()
	Handler(e.agent).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "http://example.com:2468/api/node", nil))
	var nodeResp struct {
		NodeID string `json:"node_id"`
		Links  []Link `json:"links"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &nodeResp); err != nil {
		t.Fatalf("node json: %v", err)
	}
	if nodeResp.NodeID != e.agent.ID.PubHex || len(nodeResp.Links) != 1 || nodeResp.Links[0].URL != "http://example.com:8080" {
		t.Errorf("node json = %+v", nodeResp)
	}

	// Watermark persists across a restart.
	relaySrv := httptest.NewServer(e.relay.handler())
	defer relaySrv.Close()
	a2, err := New(Config{
		DataDir:     e.dir,
		Name:        "test-node",
		Version:     "test",
		AdminPubHex: e.admin.PubHex,
		Relays:      rabta.NewPool([]string{relaySrv.URL}),
		Podman:      e.podman,
		Compose:     e.compose,
		Logf:        func(string, ...any) {},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := a2.PollOnce(ctx); err != nil {
		t.Fatal(err)
	}
	if len(e.results()) != 4 { // deploy, ping, start, stats — no re-execution after restart
		t.Errorf("results after restart = %d, want 4", len(e.results()))
	}
}

func TestDeployProgressIsPublished(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	e.compose.lines = []string{"Pulling nginx:alpine", "Creating demo_web_1", "Started demo_web_1"}

	e.sendCommand(150, "cmd-deploy", "stack.deploy", map[string]any{"compose": demoCompose})
	if err := e.agent.PollOnce(ctx); err != nil {
		t.Fatal(err)
	}
	e.waitIdle()

	if !e.compose.streamed {
		t.Errorf("compose stream was not used")
	}
	progress := e.agent.opSnapshot()
	if progress == nil {
		t.Fatal("no deploy progress recorded")
	}
	if !progress.Done || progress.Failed {
		t.Errorf("progress done=%v failed=%v", progress.Done, progress.Failed)
	}
	if progress.StackID == "" {
		t.Errorf("progress has no stack id")
	}
	if progress.Action != "deploy" {
		t.Errorf("action = %q", progress.Action)
	}
	if len(progress.Lines) != 3 {
		t.Errorf("progress lines = %#v", progress.Lines)
	}

	state := e.agent.Snapshot(ctx)
	if state.Op == nil {
		t.Fatal("state carries no deploy progress")
	}
	if state.Op.Step == "" || len(state.Op.Lines) != 3 {
		t.Errorf("state op = %#v", state.Op)
	}
}

func TestDeployProgressRecordsFailure(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	e.compose.fail = true
	e.sendCommand(160, "cmd-deploy", "stack.deploy", map[string]any{"compose": demoCompose})
	if err := e.agent.PollOnce(ctx); err != nil {
		t.Fatal(err)
	}
	e.waitIdle()

	progress := e.agent.opSnapshot()
	if progress == nil || !progress.Done || !progress.Failed {
		t.Fatalf("progress = %#v", progress)
	}
	if progress.Step != "Deploy failed" {
		t.Errorf("step = %q", progress.Step)
	}
	if len(progress.Lines) == 0 || !strings.Contains(strings.Join(progress.Lines, "\n"), "compose exploded") {
		t.Errorf("progress lines = %#v", progress.Lines)
	}
}

func TestStackDownStreamsItsOutput(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	e.sendCommand(210, "cmd-deploy", "stack.deploy", map[string]any{"id": "demo", "compose": demoCompose})
	if err := e.agent.PollOnce(ctx); err != nil {
		t.Fatal(err)
	}
	e.waitIdle()

	e.compose.streamed = false
	e.compose.lines = []string{"Stopping demo_web_1", "Removed demo_web_1"}
	e.sendCommand(211, "cmd-down", "stack.down", map[string]any{"id": "demo"})
	if err := e.agent.PollOnce(ctx); err != nil {
		t.Fatal(err)
	}
	e.waitIdle()

	if !e.compose.streamed {
		t.Error("stack.down did not stream compose output")
	}
	op := e.agent.opSnapshot()
	if op == nil {
		t.Fatal("no stack operation recorded")
	}
	if op.Action != "down" || op.StackID != "demo" {
		t.Errorf("op = %#v", op)
	}
	if !op.Done || op.Failed {
		t.Errorf("op done=%v failed=%v", op.Done, op.Failed)
	}
	if op.Step != "Stack is stopped" {
		t.Errorf("step = %q", op.Step)
	}
	if len(op.Lines) != 2 {
		t.Errorf("lines = %#v", op.Lines)
	}
}

func TestReadsAnswerWhileStackActionRuns(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	release := make(chan struct{})
	e.compose.block = release

	e.sendCommand(400, "cmd-deploy", "stack.deploy", map[string]any{"id": "demo", "compose": demoCompose})
	if err := e.agent.PollOnce(ctx); err != nil {
		t.Fatal(err)
	}
	// The deploy now runs on the mutation worker; a read is still answered
	// instead of waiting behind it.
	e.sendCommand(401, "cmd-ping", "ping", nil)
	if err := e.agent.PollOnce(ctx); err != nil {
		t.Fatal(err)
	}
	answered := false
	for _, r := range e.resultsNoWait() {
		if r.ID == "cmd-ping" && r.OK {
			answered = true
		}
	}
	if !answered {
		t.Fatal("ping was not answered while the stack action was running")
	}
	close(release)
	e.waitIdle()
	if got := len(e.results()); got != 2 {
		t.Errorf("results = %d, want 2", got)
	}
}

func TestStackCommandsAndErrors(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()

	e.sendCommand(200, "cmd-bad", "stack.deploy", map[string]any{"compose": "services:\n  web:\n    image: nginx\n"})
	e.sendCommand(201, "cmd-unknown", "nope", nil)
	e.sendCommand(202, "cmd-missing", "container.start", map[string]any{})
	e.sendCommand(203, "cmd-deploy", "stack.deploy", map[string]any{"id": "demo", "compose": demoCompose})
	e.sendCommand(204, "cmd-restart", "stack.restart", map[string]any{"id": "demo"})
	e.sendCommand(205, "cmd-down", "stack.down", map[string]any{"id": "demo"})
	if err := e.agent.PollOnce(ctx); err != nil {
		t.Fatal(err)
	}
	byID := map[string]CommandResult{}
	for _, r := range e.results() {
		byID[r.ID] = r
	}
	if byID["cmd-bad"].OK || !strings.Contains(byID["cmd-bad"].Error, "x-yantr.name") {
		t.Errorf("bad compose result = %+v", byID["cmd-bad"])
	}
	if byID["cmd-unknown"].OK || !strings.Contains(byID["cmd-unknown"].Error, "unknown command") {
		t.Errorf("unknown cmd result = %+v", byID["cmd-unknown"])
	}
	if byID["cmd-missing"].OK {
		t.Errorf("missing args should fail")
	}
	for _, id := range []string{"cmd-deploy", "cmd-restart", "cmd-down"} {
		if !byID[id].OK {
			t.Errorf("%s failed: %s", id, byID[id].Error)
		}
	}
	e.sendCommand(206, "cmd-up", "stack.up", map[string]any{"id": "demo"})
	if err := e.agent.PollOnce(ctx); err != nil {
		t.Fatal(err)
	}
	for _, r := range e.results() {
		byID[r.ID] = r
	}
	if !byID["cmd-up"].OK {
		t.Errorf("up failed: %s", byID["cmd-up"].Error)
	}
	// restart + down(stop) + up add three compose calls after up.
	joined := strings.Join(e.compose.calls, "|")
	for _, want := range []string{"up -d", "restart", "stop"} {
		if !strings.Contains(joined, want) {
			t.Errorf("compose calls missing %q: %s", want, joined)
		}
	}

	e.sendCommand(207, "cmd-delete", "stack.delete", map[string]any{"id": "demo"})
	e.sendCommand(208, "cmd-list", "stack.list", nil)
	if err := e.agent.PollOnce(ctx); err != nil {
		t.Fatal(err)
	}
	for _, r := range e.results() {
		byID[r.ID] = r
	}
	if !byID["cmd-delete"].OK {
		t.Errorf("delete failed: %s", byID["cmd-delete"].Error)
	}
	if _, err := os.Stat(filepath.Join(e.dir, "stacks", "demo")); !os.IsNotExist(err) {
		t.Errorf("stack dir still exists")
	}
	if !byID["cmd-list"].OK {
		t.Errorf("list failed: %s", byID["cmd-list"].Error)
	}
}

func TestPollDisabledOffline(t *testing.T) {
	dir := t.TempDir()
	admin, _ := identity.FromSeedHex(strings.Repeat("22", 32))
	a, err := New(Config{
		DataDir:     dir,
		AdminPubHex: admin.PubHex,
		Relays:      nil,
		Podman:      &fakePodman{},
		Compose:     &fakeCompose{},
		Logf:        func(string, ...any) {},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := a.PollOnce(context.Background()); err != nil {
		t.Errorf("offline PollOnce = %v, want nil", err)
	}
	if err := a.PublishState(context.Background()); err == nil {
		t.Errorf("offline PublishState should error")
	}
}

func TestStaleCommand(t *testing.T) {
	if staleCommand(Command{Cmd: "state.get", Ts: time.Now().Unix()}) {
		t.Error("fresh state.get treated as stale")
	}
	if !staleCommand(Command{Cmd: "state.get", Ts: time.Now().Add(-time.Minute).Unix()}) {
		t.Error("old state.get not treated as stale")
	}
	if staleCommand(Command{Cmd: "stack.deploy", Ts: time.Now().Add(-5 * time.Minute).Unix()}) {
		t.Error("stack action inside the panel wait treated as stale")
	}
	if !staleCommand(Command{Cmd: "stack.deploy", Ts: time.Now().Add(-11 * time.Minute).Unix()}) {
		t.Error("stack action past the panel wait not treated as stale")
	}
	if staleCommand(Command{Cmd: "ping"}) {
		t.Error("command without a timestamp treated as stale")
	}
}

func TestDownsampleHistory(t *testing.T) {
	base := int64(10 * time.Minute / time.Millisecond)
	in := []HistorySample{
		{T: base + 1000, CPU: 1},
		{T: base + 2000, CPU: 2},
		{T: base + 61000, CPU: 3},
	}
	out := downsampleHistory(in, time.Minute)
	if len(out) != 2 || out[0].CPU != 2 || out[1].CPU != 3 {
		t.Fatalf("downsampled = %+v", out)
	}
	if got := downsampleHistory(nil, time.Minute); got == nil || len(got) != 0 {
		t.Errorf("empty history = %#v, want an empty slice", got)
	}
}

func TestHistoryCommand(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	e.agent.recordHistory(hostSample{CPUPercent: 12.5, MemTotalKB: 100, MemAvailableKB: 40})
	e.sendCommand(500, "cmd-history", "history.get", nil)
	if err := e.agent.PollOnce(ctx); err != nil {
		t.Fatal(err)
	}
	byID := map[string]CommandResult{}
	for _, r := range e.results() {
		byID[r.ID] = r
	}
	res := byID["cmd-history"]
	if !res.OK {
		t.Fatalf("history.get failed: %s", res.Error)
	}
	chunk, ok := res.Result.(map[string]any)
	if !ok {
		t.Fatalf("history chunk = %#v", res.Result)
	}
	samples, ok := chunk["samples"].([]any)
	if !ok || len(samples) != 1 {
		t.Fatalf("history samples = %#v", chunk["samples"])
	}
	one, _ := samples[0].(map[string]any)
	if one["cpu"] != 12.5 {
		t.Errorf("cpu = %v", one["cpu"])
	}
	if complete, _ := chunk["complete"].(bool); !complete {
		t.Errorf("complete = %v, want true", chunk["complete"])
	}
}

func TestHistoryChunkPaging(t *testing.T) {
	now := time.Now().UnixMilli()
	minute := int64(time.Minute / time.Millisecond)
	base := (now / minute) * minute
	a := &Agent{DataDir: t.TempDir(), logf: func(string, ...any) {}}
	for i := 0; i < 350; i++ {
		a.histRollup = append(a.histRollup, HistorySample{
			T:   base - int64(350-i)*minute,
			CPU: float64(i%100) + 0.5,
		})
	}
	from := base - 350*minute
	first := a.historySnapshot(HistoryQuery{From: from, To: now, Step: 60, Limit: 120})
	if first.Complete || len(first.Samples) != 120 || first.Next != first.Samples[len(first.Samples)-1].T {
		t.Fatalf("first chunk = len %d next %d complete %v", len(first.Samples), first.Next, first.Complete)
	}
	second := a.historySnapshot(HistoryQuery{From: from, To: now, Step: 60, Cursor: first.Next, Limit: 400})
	if !second.Complete || len(second.Samples) != 230 {
		t.Fatalf("second chunk = len %d complete %v", len(second.Samples), second.Complete)
	}
	if second.Samples[0].T <= first.Next {
		t.Fatalf("cursor overlap: first next %d second starts %d", first.Next, second.Samples[0].T)
	}
}

func TestHistoryPersistsRollups(t *testing.T) {
	dir := t.TempDir()
	now := time.Now()
	sample := historySampleFrom(hostSample{CPUPercent: 42.5}, now.Add(-2*time.Minute).UnixMilli())
	writer := &Agent{DataDir: dir, logf: func(string, ...any) {}}
	writer.appendHistoryRollup(sample)

	// An old sample outside the seven-day window is ignored on load.
	old := historySampleFrom(hostSample{CPUPercent: 1}, now.Add(-8*24*time.Hour).UnixMilli())
	writer.appendHistoryRollup(old)

	reader := &Agent{DataDir: dir, logf: func(string, ...any) {}}
	reader.initHistory(now)
	chunk := reader.historySnapshot(HistoryQuery{
		From: now.Add(-10 * time.Minute).UnixMilli(),
		To:   now.UnixMilli(),
		Step: 60,
	})
	if len(chunk.Samples) != 1 || chunk.Samples[0].CPU != 42.5 {
		t.Fatalf("loaded history = %+v", chunk.Samples)
	}
}

func TestSixHourHistoryFitsRelayLimit(t *testing.T) {
	now := time.Now().UnixMilli()
	samples := make([]HistorySample, 0, 360)
	for i := 0; i < 360; i++ {
		temp := 42.5 + float64(i%10)*0.3
		fan := 1200 + float64(i%5)*50
		psi := float64(i%7) * 0.2
		swap := float64(i%3) * 1024
		samples = append(samples, HistorySample{
			T:          now - int64(360-i)*60_000,
			CPU:        10.5 + float64(i%40)*0.7,
			Load1:      0.42 + float64(i%15)*0.11,
			MemTotalKb: 16_384_000,
			MemAvailKb: 8_192_000 - int64(i%500)*1024,
			DiskTotal:  500_000_000_000,
			DiskUsed:   123_456_789_000 + uint64(i)*4096,
			NetRx:      1_000_000 + uint64(i)*8192,
			NetTx:      500_000 + uint64(i)*4096,
			DiskRead:   2_000_000 + uint64(i)*2048,
			DiskWrite:  3_000_000 + uint64(i)*1024,
			TempC:      &temp,
			FanRPM:     &fan,
			PsiCpu:     &psi,
			PsiMem:     &psi,
			PsiIo:      &psi,
			SwapInBps:  &swap,
			SwapOutBps: &swap,
		})
	}
	res := CommandResult{ID: "cmd-history-6h", OK: true, Result: samples}
	plain, err := json.Marshal(res.Result)
	if err != nil {
		t.Fatalf("marshal history result: %v", err)
	}
	parts := chunkBytes(plain, chunkRawSize)
	for i, part := range parts {
		payload := ChunkPayload{
			Kind: "result_data", ID: res.ID, Part: i, Parts: len(parts),
			Data: base64.StdEncoding.EncodeToString(part),
		}
		raw, err := json.Marshal(payload)
		if err != nil {
			t.Fatalf("marshal history chunk: %v", err)
		}
		if len(raw) >= rabta.MaxEventBytes {
			t.Fatalf("history chunk %d = %d bytes, exceeds MaxEventBytes %d", i, len(raw), rabta.MaxEventBytes)
		}
	}
}

func TestCleanComposeLine(t *testing.T) {
	cases := []struct{ in, want string }{
		{"\x1b[4m>>>> Executing provider\x1b[0m", ">>>> Executing provider"},
		{"Pulling 10%\rPulling 90%\rPulled", "Pulled"},
		{"  spaced  ", "spaced"},
		{"", ""},
	}
	for _, c := range cases {
		if got := cleanComposeLine(c.in); got != c.want {
			t.Errorf("cleanComposeLine(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestReadOnlyCommandsDoNotKickState(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()

	select {
	case <-e.agent.stateKick:
	default:
	}

	e.sendCommand(200, "cmd-ro-ping", "ping", nil)
	e.sendCommand(201, "cmd-ro-state", "state.get", nil)
	if err := e.agent.PollOnce(ctx); err != nil {
		t.Fatal(err)
	}
	select {
	case <-e.agent.stateKick:
		t.Fatal("read-only commands kicked state publication")
	default:
	}

	e.sendCommand(202, "cmd-mut-start", "container.start", map[string]any{"id": "abc123"})
	if err := e.agent.PollOnce(ctx); err != nil {
		t.Fatal(err)
	}
	select {
	case <-e.agent.stateKick:
	case <-time.After(time.Second):
		t.Fatal("mutating command did not kick state publication")
	}
}

func TestPollOnceUsesStableConditionalQuery(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	var queries []string
	var ifNone []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		queries = append(queries, r.URL.RawQuery)
		ifNone = append(ifNone, r.Header.Get("If-None-Match"))
		w.Header().Set("ETag", `"stable-etag"`)
		w.Header().Set("Content-Type", "application/json")
		if r.Header.Get("If-None-Match") == `"stable-etag"` {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"events": []rabta.Event{}, "next_cursor": nil})
	}))
	defer srv.Close()
	e.agent.Relays = rabta.NewPool([]string{srv.URL})
	if err := e.agent.PollOnce(ctx); err != nil {
		t.Fatal(err)
	}
	if err := e.agent.PollOnce(ctx); err != nil {
		t.Fatal(err)
	}
	if len(queries) != 4 {
		t.Fatalf("queries = %d, want 4 (config + cmd per poll)", len(queries))
	}
	if strings.Contains(queries[0], "since=") {
		t.Fatalf("unexpected since query: %s", queries[0])
	}
	cmdQuery := ""
	for _, q := range queries {
		if strings.Contains(q, "collection=yantr%2Fcmd") {
			cmdQuery = q
			break
		}
	}
	if cmdQuery == "" || !strings.Contains(cmdQuery, "labels=v2%2Cto") {
		t.Fatalf("query missing stable cmd filters: %v", queries)
	}
	if queries[0] != queries[2] || queries[1] != queries[3] {
		t.Fatalf("query URLs changed between polls: %q vs %q / %q vs %q", queries[0], queries[2], queries[1], queries[3])
	}
	if ifNone[0] != "" || ifNone[1] != "" || ifNone[2] != `"stable-etag"` || ifNone[3] != `"stable-etag"` {
		t.Fatalf("If-None-Match sequence = %v", ifNone)
	}
}

func (e *testEnv) resetProtocolState() {
	e.t.Helper()
	e.relay.mu.Lock()
	e.relay.events = map[string]rabta.Event{}
	e.relay.order = nil
	e.relay.mu.Unlock()
	e.agent.secMu.Lock()
	e.agent.sessions = map[string]*secure.Session{}
	e.agent.activeSID = ""
	e.agent.pendingHandshakes = nil
	e.agent.seenEventOrder = nil
	e.agent.seenEventSet = nil
	e.agent.secMu.Unlock()
	e.adminSessions = map[string]*secure.Session{}
	e.adminSession = nil
	e.seenResultEvents = map[string]bool{}
	e.resultCache = map[string]CommandResult{}
}

func TestV2HandshakePanelInitiatedAndState(t *testing.T) {
	e := newTestEnv(t)
	e.resetProtocolState()
	ctx := context.Background()
	adminSec, err := secure.IdentityFromEd25519Seed(e.admin.SeedHex)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().Unix()
	init, pending, err := secure.StartHandshake(adminSec, e.agent.ID.PubHex, now)
	if err != nil {
		t.Fatal(err)
	}
	ev, err := rabta.Sign(e.admin.PrivateKey, rabta.Event{
		Collection: CmdCollection, CreatedAt: now, ExpiresAt: now + 300,
		Labels: []string{protocolVersion, "to:" + e.agent.ID.PubHex},
		Data:   secure.InitData(init),
	})
	if err != nil {
		t.Fatal(err)
	}
	e.relay.add(ev)
	if err := e.agent.PollOnce(ctx); err != nil {
		t.Fatal(err)
	}
	// Find the node's hs_resp in the state tip mailbox.
	e.relay.mu.Lock()
	var respEv *rabta.Event
	for _, candidate := range e.relay.events {
		if candidate.Collection == StateTipCollection && secure.FrameKind(candidate.Data) == "hs_resp" {
			c := candidate
			respEv = &c
		}
	}
	e.relay.mu.Unlock()
	if respEv == nil {
		t.Fatal("node did not publish hs_resp")
	}
	if err := rabta.Verify(*respEv, e.agent.ID.PubHex); err != nil {
		t.Fatal(err)
	}
	resp, err := secure.DecodeResp(respEv.Data)
	if err != nil {
		t.Fatal(err)
	}
	session, err := secure.FinishHandshake(adminSec, pending, resp)
	if err != nil {
		t.Fatal(err)
	}
	e.adminSession = session
	e.adminSessions[session.SID] = session
	if err := e.agent.PublishState(ctx); err != nil {
		t.Fatal(err)
	}
	tip, st, _ := e.stateSnapshot()
	if tip.NodeID != e.agent.ID.PubHex || st.NodeID != e.agent.ID.PubHex {
		t.Fatalf("state after handshake = %+v / %+v", tip, st)
	}
}

func TestV2HandshakeNodeInitiated(t *testing.T) {
	e := newTestEnv(t)
	e.resetProtocolState()
	ctx := context.Background()
	if err := e.agent.PublishState(ctx); err != nil {
		t.Fatal(err)
	}
	// Node had no session, so PublishState published an hs_init control event.
	e.relay.mu.Lock()
	var initEv *rabta.Event
	for _, candidate := range e.relay.events {
		if candidate.Collection == StateTipCollection && secure.FrameKind(candidate.Data) == "hs_init" {
			c := candidate
			initEv = &c
		}
	}
	e.relay.mu.Unlock()
	if initEv == nil {
		t.Fatal("node did not publish hs_init")
	}
	adminSec, err := secure.IdentityFromEd25519Seed(e.admin.SeedHex)
	if err != nil {
		t.Fatal(err)
	}
	init, err := secure.DecodeInit(initEv.Data)
	if err != nil {
		t.Fatal(err)
	}
	resp, panelSession, err := secure.AcceptHandshake(adminSec, init, time.Now().Unix())
	if err != nil {
		t.Fatal(err)
	}
	respEv, err := rabta.Sign(e.admin.PrivateKey, rabta.Event{
		Collection: CmdCollection, CreatedAt: time.Now().Unix(), ExpiresAt: time.Now().Unix() + 300,
		Labels: []string{protocolVersion, "to:" + e.agent.ID.PubHex},
		Data:   secure.RespData(resp),
	})
	if err != nil {
		t.Fatal(err)
	}
	e.relay.add(respEv)
	e.adminSession = panelSession
	e.adminSessions[panelSession.SID] = panelSession
	if err := e.agent.PollOnce(ctx); err != nil {
		t.Fatal(err)
	}
	if !e.agent.hasActiveSession() {
		t.Fatal("node did not activate session after hs_resp")
	}
	if err := e.agent.PublishState(ctx); err != nil {
		t.Fatal(err)
	}
	_, st, _ := e.stateSnapshot()
	if st.NodeID != e.agent.ID.PubHex {
		t.Fatalf("state node id = %q", st.NodeID)
	}
}

func TestV2LocksAndSeenAcrossRestart(t *testing.T) {
	e := newTestEnv(t)
	e.resetProtocolState()
	// Use real panel-initiated handshake helper so session persists in agent.
	e.installSession()
	ctx := context.Background()
	e.sendCommand(100, "cmd-durable", "ping", nil)
	if err := e.agent.PollOnce(ctx); err != nil {
		t.Fatal(err)
	}
	if results := e.results(); len(results) != 1 || !results[0].OK {
		t.Fatalf("results = %+v", results)
	}
	// Re-poll must not re-decrypt/replay error.
	if err := e.agent.PollOnce(ctx); err != nil {
		t.Fatal(err)
	}
	if results := e.results(); len(results) != 1 {
		t.Fatalf("results after repoll = %d", len(results))
	}
}

func (f *fakeRelay) setFailWrites(fail bool) {
	f.mu.Lock()
	f.failWrites = fail
	f.mu.Unlock()
}
