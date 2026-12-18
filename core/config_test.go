package main

import (
	"errors"
	"reflect"
	"testing"
)

func TestRequireRelays(t *testing.T) {
	for _, tc := range []struct {
		name string
		raw  string
		want []string
	}{
		{name: "missing", raw: ""},
		{name: "blank", raw: "  "},
		{name: "only commas", raw: " , , "},
		{name: "single", raw: "https://rabta.space", want: []string{"https://rabta.space"}},
		{name: "list", raw: " https://a.example , https://b.example ,, ", want: []string{"https://a.example", "https://b.example"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := requireRelays(tc.raw)
			if tc.want == nil {
				if !errors.Is(err, errNoRelay) {
					t.Fatalf("requireRelays(%q) error = %v, want errNoRelay", tc.raw, err)
				}
				if got != nil {
					t.Fatalf("requireRelays(%q) = %v, want nil", tc.raw, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("requireRelays(%q) error = %v", tc.raw, err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("requireRelays(%q) = %v, want %v", tc.raw, got, tc.want)
			}
		})
	}
}
