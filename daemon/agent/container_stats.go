package agent

import (
	"context"
	"strings"
	"sync"
	"time"
)

const (
	containerStatsTTL     = 4 * time.Second
	containerStatsTimeout = 2 * time.Second
)

// statsCache keeps recent container readings so each state publish and HTTP
// snapshot does not have to wait on Podman for every container. Stats are
// sampled concurrently with a short timeout; a failed reading simply leaves
// that container's stats omitted from the snapshot.
type statsCache struct {
	mu       sync.Mutex
	sampleMu sync.Mutex
	values   map[string]ContainerStats
	at       time.Time
}

func newStatsCache() *statsCache {
	return &statsCache{values: map[string]ContainerStats{}}
}

func (a *Agent) attachContainerStats(ctx context.Context, containers []ContainerInfo) {
	if len(containers) == 0 {
		a.stats.mu.Lock()
		a.stats.values = map[string]ContainerStats{}
		a.stats.at = time.Now()
		a.stats.mu.Unlock()
		return
	}

	now := time.Now()
	a.stats.mu.Lock()
	fresh := now.Sub(a.stats.at) < containerStatsTTL
	complete := true
	running := 0
	for _, c := range containers {
		if !strings.EqualFold(c.State, "running") {
			continue
		}
		running++
		if _, ok := a.stats.values[c.ID]; !ok {
			complete = false
		}
	}
	cached := make(map[string]ContainerStats, len(a.stats.values))
	for id, st := range a.stats.values {
		cached[id] = st
	}
	a.stats.mu.Unlock()

	if running == 0 {
		a.stats.mu.Lock()
		a.stats.values = map[string]ContainerStats{}
		a.stats.at = time.Now()
		a.stats.mu.Unlock()
		return
	}

	if !fresh || !complete {
		// Serialize sampling so overlapping snapshots (HTTP /api/node and the
		// state publish loop) do not launch duplicate Podman stats calls. Once
		// the first caller fills the cache, waiters reuse it.
		a.stats.sampleMu.Lock()
		now = time.Now()
		a.stats.mu.Lock()
		fresh = now.Sub(a.stats.at) < containerStatsTTL
		complete = true
		for _, c := range containers {
			if !strings.EqualFold(c.State, "running") {
				continue
			}
			if _, ok := a.stats.values[c.ID]; !ok {
				complete = false
			}
		}
		for id, st := range a.stats.values {
			cached[id] = st
		}
		a.stats.mu.Unlock()

		if !fresh || !complete {
			sampleCtx, cancel := context.WithTimeout(ctx, containerStatsTimeout)
			defer cancel()
			results := map[string]ContainerStats{}
			var mu sync.Mutex
			var wg sync.WaitGroup
			for _, c := range containers {
				if !strings.EqualFold(c.State, "running") {
					continue
				}
				wg.Add(1)
				go func(c ContainerInfo) {
					defer wg.Done()
					st, err := a.Podman.Stats(sampleCtx, c.ID)
					if err != nil {
						return
					}
					st.ID = c.ID
					st.CPUPerc = roundTo(st.CPUPerc, 2)
					st.MemPerc = roundTo(st.MemPerc, 2)
					mu.Lock()
					results[c.ID] = st
					mu.Unlock()
				}(c)
			}
			wg.Wait()
			a.stats.mu.Lock()
			a.stats.values = results
			a.stats.at = time.Now()
			a.stats.mu.Unlock()
			cached = results
		}
		a.stats.sampleMu.Unlock()
	}

	for i := range containers {
		if !strings.EqualFold(containers[i].State, "running") {
			continue
		}
		if st, ok := cached[containers[i].ID]; ok {
			copy := st
			copy.ID = containers[i].ID
			containers[i].Stats = &copy
		}
	}
}
