package main

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/besoeasy/yantr/daemon/rabta"
)

func TestParseBootstrapNodes(t *testing.T) {
	for _, tc := range []struct {
		name    string
		raw     string
		want    []string
		wantErr bool
	}{
		{name: "missing", raw: ""},
		{name: "blank", raw: "  "},
		{name: "single", raw: "https://rabta.space", want: []string{"https://rabta.space"}},
		{name: "list", raw: " https://a.example , https://b.example/ ,, ", want: []string{"https://a.example", "https://b.example"}},
		{name: "duplicate", raw: "https://a.example,https://a.example/", want: []string{"https://a.example"}},
		{name: "no scheme", raw: "a.example", wantErr: true},
		{name: "query rejected", raw: "https://a.example?x=1", wantErr: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := parseBootstrapNodes(tc.raw)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("parseBootstrapNodes(%q) error = nil, want error", tc.raw)
				}
				return
			}
			if err != nil {
				t.Fatalf("parseBootstrapNodes(%q) error = %v", tc.raw, err)
			}
			if len(tc.want) == 0 {
				if len(got) != 0 {
					t.Fatalf("parseBootstrapNodes(%q) = %v, want empty", tc.raw, got)
				}
				return
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("parseBootstrapNodes(%q) = %v, want %v", tc.raw, got, tc.want)
			}
		})
	}
}

func TestLoadRelayStartupPrecedence(t *testing.T) {
	dir := t.TempDir()
	bootstrap := []string{"https://bootstrap.example"}

	cfg, err := loadRelayStartup(dir, bootstrap)
	if err != nil {
		t.Fatalf("first boot error = %v", err)
	}
	if cfg.RelayRev != 0 || !reflect.DeepEqual(cfg.Relays, bootstrap) {
		t.Fatalf("first boot cfg = %+v", cfg)
	}

	path := filepath.Join(dir, relayConfigFilename)
	saved := rabta.Config{
		RelayRev:    4,
		Relays:      []string{"https://panel-a.example", "https://panel-b.example"},
		ActiveRelay: "https://panel-b.example",
	}
	if err := rabta.SaveConfig(path, saved); err != nil {
		t.Fatal(err)
	}
	cfg, err = loadRelayStartup(dir, bootstrap)
	if err != nil {
		t.Fatalf("persisted boot error = %v", err)
	}
	if cfg.RelayRev != 4 || !reflect.DeepEqual(cfg.Relays, saved.Relays) || cfg.ActiveRelay != saved.ActiveRelay {
		t.Fatalf("persisted config did not win: %+v", cfg)
	}

	// Neither source configured: startup must fail.
	empty := t.TempDir()
	if _, err := loadRelayStartup(empty, nil); err == nil {
		t.Fatal("loadRelayStartup with no file or bootstrap = nil error, want failure")
	}

	// A corrupt authoritative file is an error rather than a silent fallback.
	if err := os.WriteFile(path, []byte("{bad"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := loadRelayStartup(dir, bootstrap); err == nil {
		t.Fatal("corrupt persisted config silently fell back to bootstrap")
	}
}
