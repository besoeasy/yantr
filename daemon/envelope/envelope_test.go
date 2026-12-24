package envelope

import (
	"bytes"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"testing"
)

func seedA() []byte {
	b := make([]byte, 32)
	for i := range b {
		b[i] = byte(i + 1)
	}
	return b
}

func seedB() []byte {
	b := make([]byte, 32)
	for i := range b {
		b[i] = byte(i + 33)
	}
	return b
}

func pubOf(seed []byte) []byte {
	return ed25519.NewKeyFromSeed(seed).Public().(ed25519.PublicKey)
}

func TestSharedSecretMatchesNoble(t *testing.T) {
	pubA, pubB := pubOf(seedA()), pubOf(seedB())
	want := "ebbae2c5f41b7774e9711615aa0a1c129d6e07bf23a09198968a938931b63369"

	ab, err := SharedSecret(seedA(), pubB)
	if err != nil {
		t.Fatal(err)
	}
	ba, err := SharedSecret(seedB(), pubA)
	if err != nil {
		t.Fatal(err)
	}
	if hex.EncodeToString(ab) != want {
		t.Errorf("alice->bob = %x, want %s", ab, want)
	}
	if !bytes.Equal(ab, ba) {
		t.Errorf("shared secrets differ")
	}
}

func TestDecryptNoblePayload(t *testing.T) {
	shared, err := SharedSecret(seedA(), pubOf(seedB()))
	if err != nil {
		t.Fatal(err)
	}
	raw := `{"v":2,"nonce":"5/LQ7tXB2xy6lOIM","ciphertext":"GUK/UVEvwWrUExE4fyxXJHxXIwdKq93PkptsHzEXI/bxtlc1irFsxPqDnNVnGC66FPdUq6E0e7jtuGrKV1r4LhYhakZYU6Q8cxFKMhXN3vmKxepWODJrNiyYFqpOy6LIIs3eu237hzHdedy770oLJF2YLpbbol7IT5j0ZINK82OUAQjaS6pLk7zekePA9nf1vldsAxnbdpH8TUng7Xs9nzHiCOZopGX4+dgA1UJSSJ9k8aWgc0gIDqeEz+62NQfVQqhnZyuP2++dGruJNp7sS7fMJh3xsKeoNXeoUmNYRpAf4hTpMQSQrwZf3R2RbkgLJpnRGub18+l1TWhkjn+EEBh2jx6cU2PQ69povEulWuFj8pyNbMroYupcjmwP1kWJX4nbgOrrYkQMkGM98AoOmBR8RWypyB/qFeWeq+0sS8a082v9c69HyHUicqt771K+7PXaY4ERuYhipo4W0iAbum4f3qty1SlC82gYIW8BFdrHlxcaUum/FPDw1pfyirwqhQCW/CbEWn9jZV4OHERC9q7YZB8JcOp6/7bj/tD/1274Gz+qTjW2c4cWGkCNbK3Vh2tXT82v1I5NM5UzPWe8cJQhQ4E0Zqhhyh+qtFhUgBCmxceJQSLLfMezTaADEs+zCBkh9CvIDiUyF/7hgQOPabcuyC72lWKQYUBY1fobh9pT+a46kGwwBfyOc9RSpOHa"}`
	var p Payload
	if err := json.Unmarshal([]byte(raw), &p); err != nil {
		t.Fatal(err)
	}
	plain, err := Decrypt(shared, p)
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]string
	if err := json.Unmarshal(plain, &got); err != nil {
		t.Fatalf("plaintext is not JSON: %q: %v", plain, err)
	}
	if got["hello"] != "yantr" || len(got["repeated"]) != 2000 {
		t.Errorf("got = hello:%q len(repeated):%d", got["hello"], len(got["repeated"]))
	}
}

func TestRoundTripCompressionAndPadding(t *testing.T) {
	shared, err := SharedSecret(seedA(), pubOf(seedB()))
	if err != nil {
		t.Fatal(err)
	}
	big := make([]byte, 4000)
	for i := range big {
		big[i] = 'a'
	}
	msg, _ := json.Marshal(map[string]string{"blob": string(big)})
	p, err := Encrypt(shared, msg)
	if err != nil {
		t.Fatal(err)
	}
	if p.V != 2 {
		t.Fatalf("payload version = %d, want 2", p.V)
	}
	ct, err := base64.StdEncoding.DecodeString(p.Ciphertext)
	if err != nil {
		t.Fatal(err)
	}
	// Highly compressible payload fits inside the first 512-byte bucket + 16-byte GCM tag.
	if len(ct) != 512+16 {
		t.Errorf("ciphertext length = %d, want %d", len(ct), 512+16)
	}
	plain, err := Decrypt(shared, p)
	if err != nil {
		t.Fatal(err)
	}
	var out map[string]string
	if err := json.Unmarshal(plain, &out); err != nil {
		t.Fatalf("unmarshal compressed plaintext: %v", err)
	}
	if out["blob"] != string(big) {
		t.Errorf("roundtrip value mismatch")
	}
	v1 := p
	v1.V = 1
	if _, err := Decrypt(shared, v1); err == nil {
		t.Errorf("expected v1 payload to be rejected")
	}
}
