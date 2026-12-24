package rabta

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestValidateRelayURL(t *testing.T) {
	for _, tc := range []struct {
		raw     string
		want    string
		wantErr bool
	}{
		{raw: "https://rabta.space/", want: "https://rabta.space"},
		{raw: " http://192.168.1.5:3232/// ", want: "http://192.168.1.5:3232"},
		{raw: "rabta.space", wantErr: true},
		{raw: "ftp://rabta.space", wantErr: true},
		{raw: "https://rabta.space?x=1", wantErr: true},
		{raw: "https://rabta.space#frag", wantErr: true},
		{raw: "https://", wantErr: true},
		{raw: "  ", wantErr: true},
	} {
		got, err := ValidateRelayURL(tc.raw)
		if tc.wantErr {
			if err == nil {
				t.Errorf("ValidateRelayURL(%q) = %q, want error", tc.raw, got)
			}
			continue
		}
		if err != nil {
			t.Errorf("ValidateRelayURL(%q) error = %v", tc.raw, err)
			continue
		}
		if got != tc.want {
			t.Errorf("ValidateRelayURL(%q) = %q, want %q", tc.raw, got, tc.want)
		}
	}
}

func TestParseAndNormalizeRelays(t *testing.T) {
	got, err := ParseRelayList(" https://a.example , https://b.example/ ,, https://a.example ")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"https://a.example", "https://b.example"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ParseRelayList = %v, want %v", got, want)
	}
	if _, err := ParseRelayList("a.example"); err == nil {
		t.Fatal("ParseRelayList accepted a URL without scheme")
	}
	norm, err := NormalizeRelays([]string{"https://a.example/", "", "https://a.example", "https://b.example"})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(norm, want) {
		t.Fatalf("NormalizeRelays = %v, want %v", norm, want)
	}
	if _, err := NormalizeRelays([]string{"  "}); err == nil {
		t.Fatal("NormalizeRelays accepted an empty list")
	}
}

func TestConfigRoundTripAndErrors(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "relays.json")
	if _, err := LoadConfig(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("LoadConfig missing error = %v, want ErrNotExist", err)
	}
	want := Config{
		RelayRev:    42,
		Relays:      []string{"https://a.example", "https://b.example"},
		ActiveRelay: "https://b.example",
	}
	if err := SaveConfig(path, want); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm()&0o077 != 0 {
		t.Errorf("relays.json perms = %o, want owner-only", info.Mode().Perm())
	}
	got, err := LoadConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("LoadConfig = %+v, want %+v", got, want)
	}

	if err := os.WriteFile(path, []byte("{bad"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadConfig(path); err == nil {
		t.Fatal("LoadConfig accepted corrupt JSON")
	}
	if err := SaveConfig(path, Config{RelayRev: 1, Relays: nil}); err == nil {
		t.Fatal("SaveConfig accepted no relays")
	}
}
