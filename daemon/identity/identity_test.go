package identity

import (
	"crypto/ed25519"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadOrCreatePersists(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "data")
	first, err := LoadOrCreate(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(first.PubHex) != 64 || len(first.SeedHex) != 64 {
		t.Fatalf("unexpected key lengths: %d/%d", len(first.PubHex), len(first.SeedHex))
	}
	if first.Fingerprint() != first.PubHex[:4]+" "+first.PubHex[4:8] {
		t.Errorf("fingerprint = %q", first.Fingerprint())
	}
	path := filepath.Join(dir, "identity.json")
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if mode := info.Mode().Perm(); mode&0o077 != 0 {
		t.Errorf("identity file mode = %o, want private", mode)
	}

	second, err := LoadOrCreate(dir)
	if err != nil {
		t.Fatal(err)
	}
	if second.PubHex != first.PubHex || second.SeedHex != first.SeedHex {
		t.Errorf("identity changed across loads")
	}
	if !first.PrivateKey.Equal(second.PrivateKey) {
		t.Errorf("private keys differ")
	}

	// Only a missing identity file causes regeneration.
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	third, err := LoadOrCreate(dir)
	if err != nil {
		t.Fatal(err)
	}
	if third.PubHex == first.PubHex {
		t.Errorf("missing identity file did not generate a new keypair")
	}
}

func TestFromSeedHexMatchesEd25519(t *testing.T) {
	seed := make([]byte, ed25519.SeedSize)
	for i := range seed {
		seed[i] = byte(i)
	}
	seedHex := hex.EncodeToString(seed)
	id, err := FromSeedHex("  " + strings.ToUpper(seedHex) + " ")
	if err != nil {
		t.Fatal(err)
	}
	wantPub := ed25519.NewKeyFromSeed(seed).Public().(ed25519.PublicKey)
	if id.PubHex != hex.EncodeToString(wantPub) {
		t.Errorf("pub = %s, want %x", id.PubHex, wantPub)
	}
	if _, err := FromSeedHex("abcd"); err == nil {
		t.Error("short seed should fail")
	}
}

func TestLoadOrCreateRejectsCorruptFile(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "identity.json"), []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadOrCreate(dir); err == nil {
		t.Error("corrupt identity file should fail instead of silently rotating the key")
	}
}
