package agent

import (
	"context"
	"path/filepath"
	"sort"
	"strings"

	"github.com/besoeasy/yantr/daemon/compose"
)

const (
	desiredRunning = "running"
	desiredStopped = "stopped"
)

// normalizeDesired treats an absent intent as running so stacks created before
// boot resuscitation existed still come back after a power loss.
func normalizeDesired(value string) string {
	if strings.EqualFold(strings.TrimSpace(value), desiredStopped) {
		return desiredStopped
	}
	return desiredRunning
}

func desiredRecordValue(value string) string {
	if normalizeDesired(value) == desiredStopped {
		return desiredStopped
	}
	return ""
}

func (m *stackMetaFile) desiredState() string {
	return normalizeDesired(m.Desired)
}

func (m *stackMetaFile) isServiceStopped(service string) bool {
	for _, name := range m.StoppedServices {
		if name == service {
			return true
		}
	}
	return false
}

// updateMeta atomically rewrites a stack's meta.json. mutate returns whether
// anything changed; callers use it to keep read-only paths from touching disk.
func (s *StackStore) updateMeta(id string, mutate func(*stackMetaFile) bool) error {
	dir, err := s.stackPath(id)
	if err != nil {
		return err
	}
	meta, err := readMeta(dir)
	if err != nil {
		return err
	}
	if !mutate(meta) {
		return nil
	}
	return writeJSONAtomic(filepath.Join(dir, "meta.json"), meta)
}

// setDesired records the whole-stack intent. When clearStopped is true the
// per-service stop marks are dropped too, so a full start revives every service.
func (s *StackStore) setDesired(id, desired string, clearStopped bool) error {
	desired = normalizeDesired(desired)
	return s.updateMeta(id, func(meta *stackMetaFile) bool {
		changed := meta.Desired != desired
		meta.Desired = desired
		if clearStopped && len(meta.StoppedServices) > 0 {
			meta.StoppedServices = nil
			changed = true
		}
		return changed
	})
}

// MarkServiceStopped remembers that one compose service was intentionally
// stopped, so boot resuscitation does not resurrect it while its siblings run.
func (s *StackStore) MarkServiceStopped(id, service string) {
	service = strings.TrimSpace(service)
	if id == "" || service == "" {
		return
	}
	_ = s.updateMeta(id, func(meta *stackMetaFile) bool {
		if meta.isServiceStopped(service) {
			return false
		}
		meta.StoppedServices = append(meta.StoppedServices, service)
		sort.Strings(meta.StoppedServices)
		return true
	})
}

// MarkServiceStarted clears a service's intentional-stop mark and reopens a
// wholly stopped stack, mirroring the v1 desired-state behaviour.
func (s *StackStore) MarkServiceStarted(id, service string) {
	service = strings.TrimSpace(service)
	if id == "" {
		return
	}
	_ = s.updateMeta(id, func(meta *stackMetaFile) bool {
		changed := false
		if service != "" {
			kept := meta.StoppedServices[:0]
			for _, name := range meta.StoppedServices {
				if name == service {
					changed = true
					continue
				}
				kept = append(kept, name)
			}
			if len(kept) == 0 {
				meta.StoppedServices = nil
			} else {
				meta.StoppedServices = kept
			}
		}
		if meta.desiredState() != desiredRunning || meta.Desired == "" {
			meta.Desired = desiredRunning
			changed = true
		}
		return changed
	})
}

// stackServiceForContainer resolves a managed container back to its stack and
// compose service so container-level actions update desired state too.
func (a *Agent) stackServiceForContainer(ctx context.Context, containerID string) (string, string) {
	if detail, err := a.Podman.Inspect(ctx, containerID); err == nil {
		if id, service := managedStackServiceFromLabels(detail.Labels); id != "" {
			return id, service
		}
	}
	containers, err := a.Podman.Containers(ctx)
	if err != nil {
		return "", ""
	}
	for _, c := range containers {
		if c.ID != containerID {
			continue
		}
		if id, service := managedStackServiceFromLabels(c.Labels); id != "" {
			return id, service
		}
		if c.Labels != nil && c.Labels[compose.StackManagedLabel] == "true" && stackIDRe.MatchString(c.Labels[compose.StackIDLabel]) {
			service := c.Labels[compose.StackServiceLabel]
			if service == "" {
				service = c.Service
			}
			if service != "" {
				return c.Labels[compose.StackIDLabel], service
			}
		}
	}
	return "", ""
}

func managedStackServiceFromLabels(labels map[string]string) (string, string) {
	if labels == nil || labels[compose.StackManagedLabel] != "true" {
		return "", ""
	}
	id := strings.TrimSpace(labels[compose.StackIDLabel])
	if !stackIDRe.MatchString(id) {
		return "", ""
	}
	service := strings.TrimSpace(labels[compose.StackServiceLabel])
	if service == "" {
		return "", ""
	}
	return id, service
}
