package identity

import (
	"crypto/ed25519"
	"encoding/hex"
	"strings"
	"testing"
)

func TestGenerateIsFreshEachBoot(t *testing.T) {
	first, err := Generate()
	if err != nil {
		t.Fatal(err)
	}
	if len(first.PubHex) != 64 || len(first.SeedHex) != 64 {
		t.Fatalf("unexpected key lengths: %d/%d", len(first.PubHex), len(first.SeedHex))
	}
	if first.Fingerprint() != first.PubHex[:4]+" "+first.PubHex[4:8] {
		t.Errorf("fingerprint = %q", first.Fingerprint())
	}
	second, err := Generate()
	if err != nil {
		t.Fatal(err)
	}
	if second.PubHex == first.PubHex || second.SeedHex == first.SeedHex {
		t.Errorf("node identity was reused across boots")
	}
	if first.PrivateKey.Equal(second.PrivateKey) {
		t.Errorf("private keys identical across boots")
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
