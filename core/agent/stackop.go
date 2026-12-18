package agent

import (
	"context"
	"regexp"
	"strings"
	"time"
)

// ─── Stack operations ───────────────────────────────────────────────────────
// A compose action (deploy, up, down, restart, delete) publishes its own
// output in the node state so the panel can show what is happening instead of
// a spinner.

// opAction fills in the action name and normalises unknown ones.
func opAction(action string) string {
	switch action {
	case "up", "down", "restart", "delete", "deploy", "duplicate", "update", "redeploy", "pull":
		return action
	default:
		return "deploy"
	}
}

// opVerb is the action in its bare form, used in step lines ("Restarting…").
func opVerb(action string) string {
	switch opAction(action) {
	case "up":
		return "Start"
	case "down":
		return "Stop"
	case "restart":
		return "Restart"
	case "delete":
		return "Remove"
	case "duplicate":
		return "Copy"
	case "update":
		return "Update"
	case "pull":
		return "Pull"
	case "redeploy":
		return "Redeploy"
	default:
		return "Deploy"
	}
}

func opStartStep(action string) string {
	switch opAction(action) {
	case "up":
		return "Starting containers"
	case "down":
		return "Stopping containers"
	case "restart":
		return "Restarting containers"
	case "delete":
		return "Removing the stack"
	case "duplicate":
		return "Deploying a copy of the stack"
	case "update":
		return "Redeploying the stack from its stored files"
	case "pull":
		return "Pulling latest images"
	case "redeploy":
		return "Pulling latest images and redeploying"
	default:
		return "Pulling images and starting containers"
	}
}

func opDoneStep(action string) string {
	switch opAction(action) {
	case "down":
		return "Stack is stopped"
	case "delete":
		return "Stack removed"
	case "pull":
		return "Images pulled; redeploy or restart to use them"
	default:
		return "Stack is running"
	}
}

func (a *Agent) beginOp(id, action string) {
	now := nowUnix()
	a.opMu.Lock()
	a.op = &StackOp{
		StackID:   id,
		Action:    opAction(action),
		Step:      opStartStep(action),
		Lines:     []string{},
		StartedAt: now,
		UpdatedAt: now,
	}
	a.opMu.Unlock()
	a.publishOpSoon()
}

func (a *Agent) appendOpLine(line string) {
	line = cleanComposeLine(line)
	if line == "" {
		return
	}
	a.opMu.Lock()
	if a.op == nil {
		a.opMu.Unlock()
		return
	}
	a.op.Lines = append(a.op.Lines, line)
	if len(a.op.Lines) > 200 {
		a.op.Lines = a.op.Lines[len(a.op.Lines)-200:]
	}
	a.op.UpdatedAt = nowUnix()
	a.opMu.Unlock()
	a.publishOpSoon()
}

func (a *Agent) finishOp(id string, err error) {
	a.opMu.Lock()
	if a.op != nil {
		if id != "" {
			a.op.StackID = id
		}
		a.op.Done = true
		a.op.Failed = err != nil
		if err != nil {
			a.op.Step = opVerb(a.op.Action) + " failed"
			a.op.Lines = append(a.op.Lines, cleanComposeLine(err.Error()))
			if len(a.op.Lines) > 200 {
				a.op.Lines = a.op.Lines[len(a.op.Lines)-200:]
			}
		} else {
			a.op.Step = opDoneStep(a.op.Action)
		}
		a.op.UpdatedAt = nowUnix()
	}
	a.opMu.Unlock()
	a.publishOpSoon()
}

// ansiEscape matches the colour and cursor codes podman-compose writes even
// when its output is not a terminal.
var ansiEscape = regexp.MustCompile("\x1b\\[[0-9;?]*[a-zA-Z]")

// cleanComposeLine drops escape codes and keeps only the final state of a
// carriage-return progress line, so the panel shows readable compose output.
func cleanComposeLine(line string) string {
	line = ansiEscape.ReplaceAllString(line, "")
	line = strings.TrimRight(line, "\r")
	if i := strings.LastIndexByte(line, '\r'); i >= 0 {
		line = line[i+1:]
	}
	return strings.TrimSpace(line)
}

func (a *Agent) opSnapshot() *StackOp {
	a.opMu.Lock()
	defer a.opMu.Unlock()
	if a.op == nil {
		return nil
	}
	out := *a.op
	out.Lines = append([]string(nil), a.op.Lines...)
	return &out
}

// publishOpSoon republishes state at most every 1.5s while an action talks,
// so the panel sees new lines without waiting for the regular tick.
func (a *Agent) publishOpSoon() {
	if !a.stateLoopOn.Load() {
		// Publishing is the state loop's job; without it (tests, one-off
		// snapshots) the next explicit publish carries the progress.
		return
	}
	a.opPubMu.Lock()
	if time.Since(a.opPubAt) < 1500*time.Millisecond {
		a.opPubMu.Unlock()
		return
	}
	a.opPubAt = time.Now()
	a.opPubMu.Unlock()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := a.PublishState(ctx); err != nil && a.logf != nil {
			a.logf("yantr: publish stack operation: %v", err)
		}
	}()
}
