package main

import "testing"

func TestParseDetectedShell(t *testing.T) {
	for _, tc := range []struct {
		name string
		out  string
		want string
	}{
		{name: "bash", out: "/bin/bash\n", want: "/bin/bash"},
		{name: "ash", out: "/bin/ash\n", want: "/bin/ash"},
		{name: "sh", out: "/bin/sh\n", want: "/bin/sh"},
		{name: "with whitespace", out: "  /bin/bash  \n", want: "/bin/bash"},
		{name: "distroless empty", out: "", want: ""},
		{name: "non path", out: "not-a-shell\n", want: ""},
		{name: "first path wins", out: "/bin/bash\n/bin/sh\n", want: "/bin/bash"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := parseDetectedShell(tc.out); got != tc.want {
				t.Fatalf("parseDetectedShell(%q) = %q, want %q", tc.out, got, tc.want)
			}
		})
	}
}
