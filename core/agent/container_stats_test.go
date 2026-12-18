package agent

import (
	"context"
	"sync"
	"testing"
	"time"
)

type countingPodman struct {
	fakePodman
	mu         sync.Mutex
	statsCalls int
	cpu        float64
	delay      time.Duration
}

func (c *countingPodman) calls() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.statsCalls
}

func (c *countingPodman) Stats(ctx context.Context, id string) (ContainerStats, error) {
	c.mu.Lock()
	c.statsCalls++
	delay := c.delay
	c.mu.Unlock()
	if delay > 0 {
		select {
		case <-time.After(delay):
		case <-ctx.Done():
			return ContainerStats{}, ctx.Err()
		}
	}
	return ContainerStats{
		ID:            id,
		CPUPerc:       c.cpu,
		MemUsageBytes: 1024,
		MemLimitBytes: 2048,
		MemPerc:       50,
	}, nil
}

func TestAttachContainerStatsCachesAndSkipsStopped(t *testing.T) {
	podman := &countingPodman{cpu: 12.345}
	a := &Agent{Podman: podman, stats: newStatsCache()}
	containers := []ContainerInfo{
		{ID: "c1", Name: "one", State: "running"},
		{ID: "c2", Name: "two", State: "exited"},
		{ID: "c3", Name: "three", State: "running"},
	}
	a.attachContainerStats(context.Background(), containers)
	if podman.calls() != 2 {
		t.Fatalf("stats calls = %d, want 2", podman.calls())
	}
	if containers[0].Stats == nil || containers[0].Stats.CPUPerc != 12.35 {
		t.Fatalf("c1 stats = %+v", containers[0].Stats)
	}
	if containers[1].Stats != nil {
		t.Fatal("stopped container should not have stats")
	}
	if containers[2].Stats == nil {
		t.Fatal("c3 should have stats")
	}

	// Second snapshot within the cache TTL should not re-sample Podman.
	a.attachContainerStats(context.Background(), containers)
	if podman.calls() != 2 {
		t.Fatalf("stats calls after cache = %d, want 2", podman.calls())
	}
	// A newly appeared running container forces a fresh sample.
	containers = append(containers, ContainerInfo{ID: "c4", Name: "four", State: "running"})
	a.attachContainerStats(context.Background(), containers)
	if podman.calls() != 5 {
		t.Fatalf("stats calls after new container = %d, want 5", podman.calls())
	}
}

func TestAttachContainerStatsSerializesConcurrentSamples(t *testing.T) {
	podman := &countingPodman{cpu: 5, delay: 40 * time.Millisecond}
	a := &Agent{Podman: podman, stats: newStatsCache()}
	start := make(chan struct{})
	results := make(chan *ContainerStats, 2)
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			containers := []ContainerInfo{{ID: "c1", Name: "one", State: "running"}}
			a.attachContainerStats(context.Background(), containers)
			results <- containers[0].Stats
		}()
	}
	close(start)
	wg.Wait()
	close(results)
	for st := range results {
		if st == nil || st.CPUPerc != 5 {
			t.Errorf("stats = %+v, want CPUPerc 5", st)
		}
	}
	if podman.calls() != 1 {
		t.Fatalf("concurrent stats calls = %d, want 1", podman.calls())
	}
}
