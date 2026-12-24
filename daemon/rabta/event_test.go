package rabta

import (
	"crypto/ed25519"
	"encoding/hex"
	"strings"
	"testing"
	"time"
)

func testKey(t *testing.T) ed25519.PrivateKey {
	t.Helper()
	seed := make([]byte, 32)
	for i := range seed {
		seed[i] = byte(i + 1)
	}
	return ed25519.NewKeyFromSeed(seed)
}

func TestCanonicalJSONSorted(t *testing.T) {
	v := map[string]any{
		"b":      2,
		"a":      1,
		"labels": []string{"z", "a"},
		"data":   map[string]any{"x": "y"},
	}
	got, err := CanonicalJSON(v)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"a":1,"b":2,"data":{"x":"y"},"labels":["z","a"]}`
	if got != want {
		t.Errorf("got %s, want %s", got, want)
	}
}

func TestCanonicalJSONNoHTMLEscape(t *testing.T) {
	got, err := CanonicalJSON(map[string]any{"x": "<a&b>"})
	if err != nil {
		t.Fatal(err)
	}
	if got != `{"x":"<a&b>"}` {
		t.Errorf("got %s", got)
	}
}

func TestSignAndVerify(t *testing.T) {
	priv := testKey(t)
	now := time.Now().Unix()
	ev, err := Sign(priv, Event{
		Collection: "yantr/cmd",
		CreatedAt:  now,
		ExpiresAt:  now + 300,
		Labels:     []string{"v1"},
		Data:       map[string]any{"v": 1, "nonce": "abc"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(ev.ID) != 64 || len(ev.Sig) != 128 {
		t.Fatalf("id/sig length: %d/%d", len(ev.ID), len(ev.Sig))
	}
	if !strings.HasPrefix(ev.Owner, "ed25519:") {
		t.Errorf("owner = %q", ev.Owner)
	}
	if err := Verify(ev, ""); err != nil {
		t.Errorf("verify own event: %v", err)
	}
	ownerHex := hex.EncodeToString(priv.Public().(ed25519.PublicKey))
	if err := Verify(ev, ownerHex); err != nil {
		t.Errorf("verify with expected owner: %v", err)
	}

	if err := Verify(ev, strings.Repeat("ab", 32)); err == nil {
		t.Error("expected owner mismatch")
	}

	tampered := ev
	tampered.Data = map[string]any{"v": 1, "nonce": "abd"}
	if err := Verify(tampered, ""); err == nil {
		t.Error("expected digest mismatch on tampered event")
	}
}
