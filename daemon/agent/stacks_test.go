package agent

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDeployWithoutIDCreatesUniqueStacks(t *testing.T) {
	dir := t.TempDir()
	compose := &fakeCompose{}
	store := NewStackStore(dir, compose)
	ctx := context.Background()

	first, err := store.Deploy(ctx, "", demoCompose, map[string]string{"A": "1"}, DeployOptions{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	second, err := store.Deploy(ctx, "", demoCompose, map[string]string{"A": "2"}, DeployOptions{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if first.ID == second.ID {
		t.Fatalf("two deploys reused stack id %q", first.ID)
	}
	for _, id := range []string{first.ID, second.ID} {
		if !strings.HasPrefix(id, "demo-") || !stackIDRe.MatchString(id) {
			t.Fatalf("generated id %q is not a demo-<suffix> stack id", id)
		}
	}
	if first.Metadata.Name != "demo" || second.Metadata.Name != "demo" {
		t.Fatalf("x-yantr metadata name not preserved: %+v / %+v", first.Metadata, second.Metadata)
	}
	for _, info := range []StackInfo{first, second} {
		if _, err := os.Stat(filepath.Join(info.Dir, "compose.yml")); err != nil {
			t.Errorf("stack %s compose missing: %v", info.ID, err)
		}
	}
	if len(compose.calls) != 2 || !strings.Contains(compose.calls[0], "yantr-"+first.ID+":up -d") ||
		!strings.Contains(compose.calls[1], "yantr-"+second.ID+":up -d") {
		t.Errorf("compose calls = %v", compose.calls)
	}
	list, err := store.List()
	if err != nil || len(list) != 2 {
		t.Fatalf("list = %v, err = %v", list, err)
	}

	// An explicit id still updates that stack instead of creating a third.
	updated, err := store.Deploy(ctx, first.ID, demoCompose, map[string]string{"A": "3"}, DeployOptions{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if updated.ID != first.ID {
		t.Fatalf("explicit id deploy returned %q, want %q", updated.ID, first.ID)
	}
	if list, _ = store.List(); len(list) != 2 {
		t.Fatalf("explicit id deploy created a new stack: %+v", list)
	}
}

func TestDeployRetriesSuffixCollision(t *testing.T) {
	orig := stackRandRead
	t.Cleanup(func() { stackRandRead = orig })
	calls := 0
	stackRandRead = func(b []byte) (int, error) {
		calls++
		// First two suffixes collide (a...), third is distinct (b...).
		fill := byte(0)
		if calls >= 3 {
			fill = 1
		}
		for i := range b {
			b[i] = fill
		}
		return len(b), nil
	}
	store := NewStackStore(t.TempDir(), &fakeCompose{})
	ctx := context.Background()
	first, err := store.Deploy(ctx, "", demoCompose, nil, DeployOptions{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	second, err := store.Deploy(ctx, "", demoCompose, nil, DeployOptions{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if first.ID == second.ID {
		t.Fatalf("collision was not retried: both ids are %q", first.ID)
	}
	if calls < 3 {
		t.Fatalf("suffix generator calls = %d, want collision retry", calls)
	}
}

func TestDuplicateStackCopiesComposeAndEnvUnderNewID(t *testing.T) {
	store := NewStackStore(t.TempDir(), &fakeCompose{})
	ctx := context.Background()
	orig, err := store.Deploy(ctx, "demo", demoCompose, map[string]string{"GREETING": "hello", "TOKEN": "a=b"}, DeployOptions{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	copyInfo, err := store.Duplicate(ctx, "demo", nil)
	if err != nil {
		t.Fatal(err)
	}
	if copyInfo.ID == orig.ID || !strings.HasPrefix(copyInfo.ID, "demo-") {
		t.Fatalf("duplicate id = %q, original = %q", copyInfo.ID, orig.ID)
	}
	if copyInfo.Metadata.Name != "demo" {
		t.Fatalf("duplicate metadata = %+v", copyInfo.Metadata)
	}
	composeData, err := os.ReadFile(filepath.Join(copyInfo.Dir, "compose.yml"))
	if err != nil || string(composeData) != demoCompose {
		t.Fatalf("duplicate compose = %q, err = %v", composeData, err)
	}
	envData, err := os.ReadFile(filepath.Join(copyInfo.Dir, ".env"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(envData), "GREETING=hello\n") || !strings.Contains(string(envData), "TOKEN=a=b\n") {
		t.Fatalf("duplicate env = %q", envData)
	}
	if _, err := os.Stat(filepath.Join(orig.Dir, "compose.yml")); err != nil {
		t.Fatalf("original stack was disturbed: %v", err)
	}
	if _, err := store.Duplicate(ctx, "missing", nil); err == nil {
		t.Fatal("duplicate of missing stack should fail")
	}
}

func TestStackFilesAndUpdate(t *testing.T) {
	compose := &fakeCompose{}
	store := NewStackStore(t.TempDir(), compose)
	ctx := context.Background()
	if _, err := store.Deploy(ctx, "demo", demoCompose, map[string]string{"GREETING": "hello", "TOKEN": "a=b"}, DeployOptions{}, nil); err != nil {
		t.Fatal(err)
	}
	detail, err := store.Files("demo")
	if err != nil {
		t.Fatal(err)
	}
	if detail.ID != "demo" || detail.Compose != demoCompose {
		t.Fatalf("detail = %+v", detail)
	}
	if detail.Env["GREETING"] != "hello" || detail.Env["TOKEN"] != "a=b" {
		t.Fatalf("detail env = %+v", detail.Env)
	}
	if _, err := store.Files("missing"); err == nil {
		t.Fatal("files of missing stack should fail")
	}
	// Edit the stored .env, then update: the stored compose and new env are
	// redeployed in place under the same ID.
	info, _ := store.Get("demo")
	envPath := filepath.Join(info.Dir, ".env")
	if err := os.WriteFile(envPath, []byte("GREETING=howdy\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	updated, err := store.Update(ctx, "demo", nil)
	if err != nil {
		t.Fatal(err)
	}
	if updated.ID != "demo" {
		t.Fatalf("updated id = %q", updated.ID)
	}
	if last := compose.calls[len(compose.calls)-1]; last != "yantr-demo:up -d" {
		t.Fatalf("last compose call = %q", last)
	}
	persisted, err := readEnvFile(envPath)
	if err != nil || persisted["GREETING"] != "howdy" || len(persisted) != 1 {
		t.Fatalf("persisted env = %+v, err = %v", persisted, err)
	}
	if _, err := store.Update(ctx, "missing", nil); err == nil {
		t.Fatal("update of missing stack should fail")
	}
}

func TestStackGetAndUpdateCommands(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	e.sendCommand(310, "cmd-deploy", "stack.deploy", map[string]any{
		"id":      "demo",
		"compose": demoCompose,
		"env":     map[string]string{"GREETING": "hello"},
	})
	if err := e.agent.PollOnce(ctx); err != nil {
		t.Fatal(err)
	}
	e.waitIdle()
	e.sendCommand(311, "cmd-get", "stack.get", map[string]any{"id": "demo"})
	e.sendCommand(312, "cmd-update", "stack.update", map[string]any{"id": "demo"})
	if err := e.agent.PollOnce(ctx); err != nil {
		t.Fatal(err)
	}
	byID := map[string]CommandResult{}
	for _, r := range e.results() {
		byID[r.ID] = r
	}
	if !byID["cmd-deploy"].OK || !byID["cmd-get"].OK || !byID["cmd-update"].OK {
		t.Fatalf("results = %+v", byID)
	}
	raw, err := json.Marshal(byID["cmd-get"].Result)
	if err != nil {
		t.Fatal(err)
	}
	var detail StackDetail
	if err := json.Unmarshal(raw, &detail); err != nil {
		t.Fatal(err)
	}
	if detail.ID != "demo" || detail.Compose != demoCompose || detail.Env["GREETING"] != "hello" {
		t.Fatalf("detail = %+v", detail)
	}
	if !strings.Contains(strings.Join(e.compose.calls, "\n"), "yantr-demo:up -d") {
		t.Fatalf("compose calls = %v", e.compose.calls)
	}
}

func TestStackValidate(t *testing.T) {
	store := NewStackStore(t.TempDir(), &fakeCompose{})
	v, err := store.Validate(demoCompose)
	if err != nil {
		t.Fatal(err)
	}
	if !v.Valid || v.Name == "" || v.Services == 0 {
		t.Fatalf("validation = %+v", v)
	}
	if _, err := store.Validate("services: {}\n"); err == nil {
		t.Fatal("compose without services should fail")
	}
	if _, err := store.Validate("x-yantr: {name: demo}\nservices:\n  web:\n    image: nginx\n"); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Validate("not: [valid\n"); err == nil {
		t.Fatal("malformed YAML should fail")
	}
}

func TestStackValidateCommand(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	e.sendCommand(320, "cmd-valid", "stack.validate", map[string]any{"compose": demoCompose})
	e.sendCommand(321, "cmd-invalid", "stack.validate", map[string]any{"compose": "services: {}\n"})
	if err := e.agent.PollOnce(ctx); err != nil {
		t.Fatal(err)
	}
	res := resultByID(t, e, "cmd-valid")
	if !res.OK {
		t.Fatalf("validate failed: %s", res.Error)
	}
	v := decodeResult[StackValidation](t, res)
	if !v.Valid || v.Services == 0 {
		t.Fatalf("validation = %+v", v)
	}
	if resultByID(t, e, "cmd-invalid").OK {
		t.Fatal("invalid compose should fail validation")
	}
}

func TestRenameStackKeepsIDAndFiles(t *testing.T) {
	store := NewStackStore(t.TempDir(), &fakeCompose{})
	ctx := context.Background()
	info, err := store.Deploy(ctx, "demo", demoCompose, nil, DeployOptions{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	renamed, err := store.Rename("demo", "  Nginx staging  ")
	if err != nil {
		t.Fatal(err)
	}
	if renamed.ID != "demo" || renamed.Metadata.Name != "Nginx staging" {
		t.Fatalf("renamed = %+v", renamed)
	}
	persisted, err := store.Get("demo")
	if err != nil || persisted.Metadata.Name != "Nginx staging" {
		t.Fatalf("persisted = %+v, err = %v", persisted, err)
	}
	composeData, err := os.ReadFile(info.ComposePath)
	if err != nil || string(composeData) != demoCompose {
		t.Fatalf("rename touched compose = %q, err = %v", composeData, err)
	}
	if _, err := store.Rename("demo", "  "); err == nil {
		t.Fatal("blank rename should fail")
	}
	if _, err := store.Rename("missing", "New"); err == nil {
		t.Fatal("renaming missing stack should fail")
	}
}

func TestStackDuplicateCommand(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	e.sendCommand(300, "cmd-deploy", "stack.deploy", map[string]any{
		"id":      "demo",
		"compose": demoCompose,
		"env":     map[string]string{"GREETING": "hello"},
	})
	e.sendCommand(301, "cmd-duplicate", "stack.duplicate", map[string]any{"id": "demo"})
	if err := e.agent.PollOnce(ctx); err != nil {
		t.Fatal(err)
	}
	byID := map[string]CommandResult{}
	for _, r := range e.results() {
		byID[r.ID] = r
	}
	if !byID["cmd-deploy"].OK || !byID["cmd-duplicate"].OK {
		t.Fatalf("results = %+v", byID)
	}
	raw, err := json.Marshal(byID["cmd-duplicate"].Result)
	if err != nil {
		t.Fatal(err)
	}
	var info StackInfo
	if err := json.Unmarshal(raw, &info); err != nil {
		t.Fatal(err)
	}
	if info.ID == "demo" || !strings.HasPrefix(info.ID, "demo-") || info.Metadata.Name != "demo" {
		t.Fatalf("duplicate result = %+v", info)
	}
	stacks, err := e.agent.Stacks.List()
	if err != nil || len(stacks) != 2 {
		t.Fatalf("stacks = %+v, err = %v", stacks, err)
	}

	e.sendCommand(302, "cmd-rename", "stack.rename", map[string]any{
		"id":   info.ID,
		"name": "Staging copy",
	})
	if err := e.agent.PollOnce(ctx); err != nil {
		t.Fatal(err)
	}
	for _, r := range e.results() {
		byID[r.ID] = r
	}
	if !byID["cmd-rename"].OK {
		t.Fatalf("rename result = %+v", byID["cmd-rename"])
	}
	renamed, err := e.agent.Stacks.Get(info.ID)
	if err != nil || renamed.Metadata.Name != "Staging copy" {
		t.Fatalf("renamed stack = %+v, err = %v", renamed, err)
	}
}

func TestStackPullCommand(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	e.sendCommand(350, "cmd-deploy", "stack.deploy", map[string]any{
		"id":      "demo",
		"compose": demoCompose,
	})
	e.sendCommand(351, "cmd-pull", "stack.pull", map[string]any{"id": "demo"})
	if err := e.agent.PollOnce(ctx); err != nil {
		t.Fatal(err)
	}
	if res := resultByID(t, e, "cmd-pull"); !res.OK {
		t.Fatalf("pull failed: %s", res.Error)
	}
	if res := resultByID(t, e, "cmd-deploy"); !res.OK {
		t.Fatalf("deploy failed: %s", res.Error)
	}
	if !strings.Contains(strings.Join(e.compose.calls, "\n"), "yantr-demo:pull") {
		t.Fatalf("compose calls = %v", e.compose.calls)
	}
	op := e.agent.opSnapshot()
	if op == nil || op.Action != "pull" || !op.Done || op.Failed {
		t.Fatalf("pull op = %+v", op)
	}

	e.sendCommand(352, "cmd-pull-missing-id", "stack.pull", map[string]any{})
	e.sendCommand(353, "cmd-pull-unknown", "stack.pull", map[string]any{"id": "nope"})
	if err := e.agent.PollOnce(ctx); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"cmd-pull-missing-id", "cmd-pull-unknown"} {
		if res := resultByID(t, e, id); res.OK {
			t.Fatalf("%s should have failed", id)
		}
	}
}

func TestStackRedeployPullsThenUpdates(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	e.sendCommand(360, "cmd-deploy", "stack.deploy", map[string]any{
		"id":      "demo",
		"compose": demoCompose,
	})
	if err := e.agent.PollOnce(ctx); err != nil {
		t.Fatal(err)
	}
	e.sendCommand(361, "cmd-redeploy", "stack.redeploy", map[string]any{"id": "demo"})
	if err := e.agent.PollOnce(ctx); err != nil {
		t.Fatal(err)
	}
	if res := resultByID(t, e, "cmd-redeploy"); !res.OK {
		t.Fatalf("redeploy failed: %s", res.Error)
	}
	if len(e.compose.calls) < 2 ||
		e.compose.calls[len(e.compose.calls)-2] != "yantr-demo:pull" ||
		e.compose.calls[len(e.compose.calls)-1] != "yantr-demo:up -d" {
		t.Fatalf("expected pull then up, calls = %v", e.compose.calls)
	}
	op := e.agent.opSnapshot()
	if op == nil || op.Action != "redeploy" || !op.Done || op.Failed {
		t.Fatalf("redeploy op = %+v", op)
	}

	e.sendCommand(362, "cmd-redeploy-missing", "stack.redeploy", map[string]any{})
	e.sendCommand(363, "cmd-redeploy-unknown", "stack.redeploy", map[string]any{"id": "nope"})
	if err := e.agent.PollOnce(ctx); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"cmd-redeploy-missing", "cmd-redeploy-unknown"} {
		if res := resultByID(t, e, id); res.OK {
			t.Fatalf("%s should have failed", id)
		}
	}
}
