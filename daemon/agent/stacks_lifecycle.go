package agent

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
)

// runCompose streams output when the runner supports it and a caller asked
// for progress.
func (s *StackStore) runCompose(ctx context.Context, dir, project, composePath string, onLine func(string), action ...string) (string, error) {
	if onLine != nil {
		if streaming, ok := s.Compose.(StreamingCompose); ok {
			return streaming.RunStream(ctx, dir, project, composePath, onLine, action...)
		}
	}
	return s.Compose.Run(ctx, dir, project, composePath, action...)
}

// Update redeploys the stored compose file and environment in place under the
// same stack ID (for example after editing the stack's .env file).
func (s *StackStore) Update(ctx context.Context, id string, onLine func(string)) (StackInfo, error) {
	detail, err := s.Files(id)
	if err != nil {
		return StackInfo{}, err
	}
	return s.Deploy(ctx, detail.ID, detail.Compose, detail.Env, DeployOptions{}, onLine)
}

// Up starts an existing stack again and refreshes its container labels from
// the current stack record. Desired state is recorded only after compose
// succeeds so a failed start does not mark the stack for boot resuscitation.
func (s *StackStore) Up(ctx context.Context, id string, onLine func(string)) (string, error) {
	info, err := s.Get(id)
	if err != nil {
		return "", err
	}
	prev, err := readMeta(info.Dir)
	if err != nil {
		return "", err
	}
	prevCopy := *prev
	if err := s.setDesired(id, desiredRunning, true); err != nil {
		return "", err
	}
	runtimePath, err := s.writeRuntimeCompose(id)
	if err != nil {
		s.restoreMeta(info, &prevCopy)
		return "", err
	}
	out, runErr := s.runCompose(ctx, info.Dir, info.ProjectName, runtimePath, onLine, "up", "-d")
	if runErr != nil {
		s.restoreMeta(info, &prevCopy)
		return out, runErr
	}
	return out, nil
}

// Down stops the stack's containers while keeping them (and their labels) so
// the stack remains discoverable after a restart or reinstall. Delete removes
// containers. A stopped stack stays stopped across a host reboot.
func (s *StackStore) Down(ctx context.Context, id string, onLine func(string)) (string, error) {
	info, err := s.Get(id)
	if err != nil {
		return "", err
	}
	runtimePath, err := s.writeRuntimeCompose(id)
	if err != nil {
		return "", err
	}
	out, runErr := s.runCompose(ctx, info.Dir, info.ProjectName, runtimePath, onLine, "stop")
	if runErr == nil {
		_ = s.setDesired(id, desiredStopped, false)
	}
	return out, runErr
}

// Pull downloads the latest images referenced by the stack's compose file
// without recreating containers, so a following update/restart uses them.
func (s *StackStore) Pull(ctx context.Context, id string, onLine func(string)) (string, error) {
	info, err := s.Get(id)
	if err != nil {
		return "", err
	}
	runtimePath, err := s.writeRuntimeCompose(id)
	if err != nil {
		return "", err
	}
	return s.runCompose(ctx, info.Dir, info.ProjectName, runtimePath, onLine, "pull")
}

// Restart restarts the stack's containers and marks it running again.
func (s *StackStore) Restart(ctx context.Context, id string, onLine func(string)) (string, error) {
	info, err := s.Get(id)
	if err != nil {
		return "", err
	}
	prev, err := readMeta(info.Dir)
	if err != nil {
		return "", err
	}
	prevCopy := *prev
	if err := s.setDesired(id, desiredRunning, true); err != nil {
		return "", err
	}
	runtimePath, err := s.writeRuntimeCompose(id)
	if err != nil {
		s.restoreMeta(info, &prevCopy)
		return "", err
	}
	out, runErr := s.runCompose(ctx, info.Dir, info.ProjectName, runtimePath, onLine, "restart")
	if runErr != nil {
		s.restoreMeta(info, &prevCopy)
		return out, runErr
	}
	return out, nil
}

// restoreMeta puts back the intent that preceded a failed lifecycle action.
func (s *StackStore) restoreMeta(info StackInfo, prev *stackMetaFile) {
	_ = writeJSONAtomic(filepath.Join(info.Dir, "meta.json"), prev)
	_, _ = s.writeRuntimeCompose(info.ID)
}

// Delete runs down and removes the stack directory.
func (s *StackStore) Delete(ctx context.Context, id string, onLine func(string)) (string, error) {
	info, err := s.Get(id)
	if err != nil {
		return "", err
	}
	runtimePath, err := s.writeRuntimeCompose(id)
	if err != nil {
		return "", err
	}
	out, downErr := s.runCompose(ctx, info.Dir, info.ProjectName, runtimePath, onLine, "down")
	if downErr != nil {
		// Keep the cache when containers could not be removed: their labels
		// still describe a live stack and will rehydrate it anyway.
		return out, fmt.Errorf("compose down: %w", downErr)
	}
	if err := os.RemoveAll(info.Dir); err != nil {
		return out, err
	}
	return out, nil
}
