package main

import (
	"testing"
	"time"
)

func TestBuildTimeUnix(t *testing.T) {
	original := buildTimestamp
	t.Cleanup(func() { buildTimestamp = original })

	release := time.Date(2026, 12, 19, 2, 11, 0, 0, time.UTC).Unix()
	cases := []struct {
		in   string
		want int64
	}{
		{"", 0},
		{"20261219021100", release},
		{"1766110260", 1766110260},
		{"1766110260000", 1766110260},
		{"2026-12-19T02:11:00Z", release},
		{"not-a-timestamp", 0},
	}
	for _, tc := range cases {
		buildTimestamp = tc.in
		if got := buildTimeUnix(); got != tc.want {
			t.Errorf("buildTimeUnix(%q) = %d, want %d", tc.in, got, tc.want)
		}
	}
}
