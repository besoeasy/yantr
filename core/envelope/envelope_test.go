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
	raw := `{"v":1,"nonce":"CgsMDQ4PEBESExQV","ciphertext":"6xX15J2EHPE2sKQpZrEVAvTBNVTnb7F/193WRzW1ITYUUOYM+7Q4O9/8ZYHze7MGAqsGWMGs4zIgC1StYWt8x1vMOwlL3QsRn8RVhHhbq/hpQqOoCZhfZBHmj/ebimGJTcpc8iqjYwsF+QpFO9hNoljA2+oRRiXyx08x3Afz+RYgKPvfzvrbURXWH/lXDa7eyRIDpSVzFb9LBWX3t9E4JlJLE1e1Vut+oDV03z+EpFrHLFq/XRdEF1Zw/5sGOvpdyqpa5SwRgk/3MibjtUDCo80P7ccU5wcH1MZvJtCwQaaVpNfXJL9pxxvE6GBu+wuoSiqiCbY7l4RFUCR6uuI+V5nKj7rivjUo5CI3Q84RlcyaswAY6BfUatvK7tl0dGjPdnbyOdi0b12rxevHvab/WVjbAUBb5UsFhaIPZyjGXRgqWFl0rrFK87XtqGjU5OCdWpi8pNMkrsDyB1KGrkYjTOpSuDFHzSTQxw+8oa8dIj2XpjOzjSASr/OYFdIqfcjSkSUepn0lS8uTz1nSZ6BZt2lVfi5H/PdD78DqnPxk26fyUW3DQwZJzj9f6T5fgpbYZC4FZo5VxOgZyWU2CA6CZYMxkjuua4RvrzRn2pe1laq0SK4X0W0Zrly0qLAA2Z4QERvKDvBZlx4W1ELjYMaYVRCmkhUnU2PZR6LvVgXCNNOwzp8pEd/RrJcOOiYd6zQ/9W6iiHmG9xb3iwc3SrTP3+i1AAao+kcztzbRLQ5aLdhrngX0G8Os5ahpIIP50VfrGxk4W65CUrXe3cnKcqKjWbdQ0GpLYRdR75RB42n/syUuODJOmxhhwH3wtlc1YdcbMj4katxIBaHddwuFH7w8rUMQFmHvo217fNLesdyUR7LxvBokNxi5zKZLqZ5lLxAHrkK19j2EHNqTiHBgaHolS43L9TInbdfTFheIBKQHQQTGyWEOn1byoFXW4PWS1uBgPvHGH1OHl7kuSOqsQnyiMwxcYhuJMwxdB9EqersuBYafuFPDMw02eU2fz8dy+gy5/fB91b+wXII1wO8/9grAO4dDsk91kAqPdNt8+t9GzDTRbSGTYCXHsyaeXowjX+hLNxaoHLZ7XjgjMe56wPEGQuBVA7CGlFd9r/Zl7C0UB6g1TRssAQu+6+tCeNcj6HaTpBHWVx2Wd1zNFr4YWJKv8WXg0/B9OnF4hIEW5z97bFr9e30u2HFKGEgxMChmGE6ga9mEFX6dIhEi5wNlUftbW1XK+YyXm4MU8WoTPCoHJXndBP0VN33WkGGSCzPX7GchS7N7FeF+1h6Qr6mYmfR/Vzs7Ik1VsOoEvbFxETWyu5dFMKjPcraNmTJjOTV8GclsW59W8MOK3OjaUpXZ4kQhz3iVNHqXpaNefj5MaxpGF94="}`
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
	if got["hello"] != "yantr" {
		t.Errorf("hello = %q", got["hello"])
	}
}

func TestRoundTripAndPadding(t *testing.T) {
	shared, err := SharedSecret(seedA(), pubOf(seedB()))
	if err != nil {
		t.Fatal(err)
	}
	big := make([]byte, 700)
	for i := range big {
		big[i] = 'a'
	}
	msg, _ := json.Marshal(map[string]string{"blob": string(big)})
	p, err := Encrypt(shared, msg)
	if err != nil {
		t.Fatal(err)
	}
	ct, err := base64.StdEncoding.DecodeString(p.Ciphertext)
	if err != nil {
		t.Fatal(err)
	}
	// plaintext padded to 1024, plus 16-byte GCM tag.
	if len(ct) != 1024+16 {
		t.Errorf("ciphertext length = %d, want %d", len(ct), 1024+16)
	}
	plain, err := Decrypt(shared, p)
	if err != nil {
		t.Fatal(err)
	}
	var out map[string]string
	if err := json.Unmarshal(plain, &out); err != nil {
		t.Fatalf("unmarshal padded plaintext: %v", err)
	}
	if out["blob"] != string(big) {
		t.Errorf("roundtrip value mismatch")
	}
}
