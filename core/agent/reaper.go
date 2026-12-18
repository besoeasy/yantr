package agent

import (
	"context"
	"strings"
	"time"
)

// reaperInterval is how often temporary stacks are checked for expiry. One
// minute keeps the teardown close to the stamp while staying cheap.
const reaperInterval = time.Minute

// expiryLoop tears down expired temporary stacks until ctx is cancelled.
func (a *Agent) expiryLoop(ctx context.Context) {
	removed := a.sweepExpiredStacks(ctx, time.Now())
	a.publishAfterReap(ctx, removed)
	ticker := time.NewTicker(reaperInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			removed := a.sweepExpiredStacks(ctx, time.Now())
			a.publishAfterReap(ctx, removed)
		}
	}
}

func (a *Agent) publishAfterReap(ctx context.Context, removed []string) {
	if len(removed) == 0 {
		return
	}
	// Refresh the cached snapshot right away so LastState and the local node
	// page stop listing the reaped stacks even before the next relay poll.
	a.Snapshot(ctx)
	a.logf("yantr: reaped %d expired stack(s): %s", len(removed), strings.Join(removed, ", "))
	if !a.relayReady() {
		return
	}
	pubCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	if err := a.PublishState(pubCtx); err != nil && ctx.Err() == nil {
		a.logf("yantr: publish state after reaping: %v", err)
	}
}

// sweepExpiredStacks removes temporary stacks whose expires_at has passed and
// returns the ids it removed. It only runs when no mutating command is queued
// or running, and reserves the mutation slot itself so a deploy cannot race
// the teardown; a busy node skips this tick and retries on the next one.
func (a *Agent) sweepExpiredStacks(ctx context.Context, now time.Time) []string {
	a.mutMu.Lock()
	if a.mutRunning || len(a.mutQueue) > 0 {
		a.mutMu.Unlock()
		return nil
	}
	a.mutRunning = true
	a.mutMu.Unlock()
	defer func() {
		a.mutMu.Lock()
		a.mutRunning = false
		if len(a.mutQueue) > 0 && ctx.Err() == nil {
			a.mutRunning = true
			go a.drainMutations()
		}
		a.mutMu.Unlock()
	}()

	stacks, err := a.Stacks.List()
	if err != nil {
		a.logf("yantr: reaper list stacks: %v", err)
		return nil
	}
	nowUnix := now.Unix()
	var removed []string
	for _, stack := range stacks {
		if stack.ExpiresAt <= 0 || nowUnix < stack.ExpiresAt {
			continue
		}
		if ctx.Err() != nil {
			return removed
		}
		a.logf("yantr: reaping expired stack %s (%s)", stack.ID, stack.Metadata.Name)
		a.stopTunnelProc(stack.ID)
		a.dropTunnelToken(stack.ID)
		reapCtx, cancel := context.WithTimeout(ctx, 10*time.Minute)
		_, delErr := a.Stacks.Delete(reapCtx, stack.ID, nil)
		cancel()
		if delErr != nil {
			// Leave the stack's meta in place when teardown fails so the next
			// tick retries while the expiry has already passed.
			a.logf("yantr: reap stack %s: %v", stack.ID, delErr)
			continue
		}
		removed = append(removed, stack.ID)
	}
	return removed
}
