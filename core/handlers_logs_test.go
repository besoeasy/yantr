package main

import (
	"bytes"
	"strconv"
	"testing"

	"github.com/docker/docker/pkg/stdcopy"
)

// The container logs endpoint used to pass ?tail straight through to podman,
// where "all" streams the container's entire log into process memory. It also
// accepted any junk and surfaced podman's 400 as a 500.
func TestParseLogTail(t *testing.T) {
	t.Run("accepted and clamped", func(t *testing.T) {
		cases := []struct {
			in   string
			want string
		}{
			{"", "100"},    // default
			{"  ", "100"},  // blank
			{"200", "200"}, // what the UI sends
			{"1", "1"},
			{"1000", "1000"},
			{"1001", "1000"},   // clamped
			{"999999", "1000"}, // clamped hard
			{" 500 ", "500"},   // trimmed
			{"all", "1000"},    // never passed through unbounded
			{"ALL", "1000"},    // case-insensitive
		}
		for _, tc := range cases {
			got, err := parseLogTail(tc.in)
			if err != nil {
				t.Errorf("parseLogTail(%q) unexpected error: %v", tc.in, err)
				continue
			}
			if got != tc.want {
				t.Errorf("parseLogTail(%q) = %q, want %q", tc.in, got, tc.want)
			}
		}
	})

	t.Run("rejected", func(t *testing.T) {
		// Note: a whitespace-only value is *not* here — it trims to empty and is
		// treated as absent, which is the sensible reading.
		for _, in := range []string{"0", "-1", "-100", "garbage", "10.5", "1e3", "0x10", "null", "1 2"} {
			if got, err := parseLogTail(in); err == nil {
				t.Errorf("parseLogTail(%q) = %q, want an error", in, got)
			}
		}
	})
}

// No accepted input may exceed the cap, whatever the caller sends.
func TestParseLogTailNeverExceedsCap(t *testing.T) {
	for _, in := range []string{"1", "500", "1000", "1001", "100000", "999999999", "2147483647", "all"} {
		got, err := parseLogTail(in)
		if err != nil {
			t.Fatalf("parseLogTail(%q): %v", in, err)
		}
		var n int
		n, err = strconv.Atoi(got)
		if err != nil {
			t.Fatalf("parseLogTail(%q) = %q, not an integer", in, got)
		}
		if n > maxLogTail {
			t.Errorf("parseLogTail(%q) = %d, exceeds cap %d", in, n, maxLogTail)
		}
		if n <= 0 {
			t.Errorf("parseLogTail(%q) = %d, must be positive", in, n)
		}
	}
}

func stdcopyFrame(stream stdcopy.StdType, payload string) []byte {
	var buf bytes.Buffer
	w := stdcopy.NewStdWriter(&buf, stream)
	_, _ = w.Write([]byte(payload))
	return buf.Bytes()
}

func TestDemuxContainerLogsTTY(t *testing.T) {
	// TTY containers have no stdcopy headers; the raw stream is the log.
	raw := "2026-01-01T00:00:00Z hello tty\n2026-01-01T00:00:01Z second\n"
	got, err := demuxContainerLogs(bytes.NewBufferString(raw), true)
	if err != nil {
		t.Fatalf("demuxContainerLogs: %v", err)
	}
	want := []string{"2026-01-01T00:00:00Z hello tty", "2026-01-01T00:00:01Z second"}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("line %d = %q, want %q", i, got[i], want[i])
		}
	}
}

func TestDemuxContainerLogsNonTTY(t *testing.T) {
	// Non-TTY: each frame has an 8-byte stdcopy header.
	var raw bytes.Buffer
	raw.Write(stdcopyFrame(stdcopy.Stdout, "2026-01-01T00:00:00Z out line\n"))
	raw.Write(stdcopyFrame(stdcopy.Stderr, "2026-01-01T00:00:01Z err line\n"))
	got, err := demuxContainerLogs(&raw, false)
	if err != nil {
		t.Fatalf("demuxContainerLogs: %v", err)
	}
	want := []string{"2026-01-01T00:00:00Z out line", "2026-01-01T00:00:01Z err line"}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("line %d = %q, want %q", i, got[i], want[i])
		}
	}
}

func TestDemuxContainerLogsPartialFrame(t *testing.T) {
	// A long line can be split across frames; partial frames have no trailing
	// newline. stdcopy reassembles the payload in order.
	var raw bytes.Buffer
	raw.Write(stdcopyFrame(stdcopy.Stdout, "2026-01-01T00:00:00Z partial"))
	raw.Write(stdcopyFrame(stdcopy.Stdout, " continued\n"))
	got, err := demuxContainerLogs(&raw, false)
	if err != nil {
		t.Fatalf("demuxContainerLogs: %v", err)
	}
	want := []string{"2026-01-01T00:00:00Z partial continued"}
	if len(got) != len(want) {
		t.Fatalf("got %#v, want %#v", got, want)
	}
	if got[0] != want[0] {
		t.Errorf("got %q, want %q", got[0], want[0])
	}
}

func TestDemuxContainerLogsEmpty(t *testing.T) {
	got, err := demuxContainerLogs(bytes.NewBuffer(nil), false)
	if err != nil {
		t.Fatalf("demuxContainerLogs: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("got %v, want empty", got)
	}
}

func TestDemuxContainerLogsShortLine(t *testing.T) {
	// A line <= 8 bytes must not be dropped (the old code dropped it).
	raw := "short\n"
	got, err := demuxContainerLogs(bytes.NewBufferString(raw), true)
	if err != nil {
		t.Fatalf("demuxContainerLogs: %v", err)
	}
	if len(got) != 1 || got[0] != "short" {
		t.Fatalf("got %#v, want [\"short\"]", got)
	}
}
