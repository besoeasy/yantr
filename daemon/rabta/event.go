// Package rabta is a small client for the Rabta relay protocol.
package rabta

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// Event is a Rabta event envelope.
type Event struct {
	Collection string         `json:"collection"`
	CreatedAt  int64          `json:"created_at"`
	ExpiresAt  int64          `json:"expires_at"`
	Owner      string         `json:"owner"`
	Labels     []string       `json:"labels"`
	Blobs      []string       `json:"blobs"`
	Data       map[string]any `json:"data"`
	ID         string         `json:"id"`
	Sig        string         `json:"sig"`
	// SourceRelay records which relay returned this event during a merged
	// multi-relay query. It is local routing metadata, never signed or sent.
	SourceRelay string `json:"-"`
}

// Comment in the protocol: data must contain only strings and integers; floats
// change the canonical digest.

func fieldMap(ev Event) map[string]any {
	labels := ev.Labels
	if labels == nil {
		labels = []string{}
	}
	blobs := ev.Blobs
	if blobs == nil {
		blobs = []string{}
	}
	data := ev.Data
	if data == nil {
		data = map[string]any{}
	}
	return map[string]any{
		"blobs":      blobs,
		"collection": strings.ToLower(strings.TrimSpace(ev.Collection)),
		"created_at": ev.CreatedAt,
		"data":       data,
		"expires_at": ev.ExpiresAt,
		"labels":     labels,
		"owner":      strings.ToLower(strings.TrimSpace(ev.Owner)),
	}
}

// CanonicalJSON encodes a value the way Rabta hashes it: sorted keys,
// compact separators, arrays keep order.
func CanonicalJSON(v any) (string, error) {
	var b strings.Builder
	if err := writeCanonical(&b, v); err != nil {
		return "", err
	}
	return b.String(), nil
}

func writeCanonical(b *strings.Builder, v any) error {
	switch x := v.(type) {
	case nil:
		b.WriteString("null")
	case bool:
		if x {
			b.WriteString("true")
		} else {
			b.WriteString("false")
		}
	case string:
		s, err := jsonString(x)
		if err != nil {
			return err
		}
		b.WriteString(s)
	case int:
		b.WriteString(strconv.FormatInt(int64(x), 10))
	case int64:
		b.WriteString(strconv.FormatInt(x, 10))
	case int32:
		b.WriteString(strconv.FormatInt(int64(x), 10))
	case uint64:
		b.WriteString(strconv.FormatUint(x, 10))
	case float64:
		if x == float64(int64(x)) {
			b.WriteString(strconv.FormatInt(int64(x), 10))
		} else {
			b.WriteString(strconv.FormatFloat(x, 'g', -1, 64))
		}
	case []any:
		b.WriteByte('[')
		for i, item := range x {
			if i > 0 {
				b.WriteByte(',')
			}
			if err := writeCanonical(b, item); err != nil {
				return err
			}
		}
		b.WriteByte(']')
	case []string:
		b.WriteByte('[')
		for i, item := range x {
			if i > 0 {
				b.WriteByte(',')
			}
			s, err := jsonString(item)
			if err != nil {
				return err
			}
			b.WriteString(s)
		}
		b.WriteByte(']')
	case map[string]any:
		keys := make([]string, 0, len(x))
		for k := range x {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		b.WriteByte('{')
		for i, k := range keys {
			if i > 0 {
				b.WriteByte(',')
			}
			ks, err := jsonString(k)
			if err != nil {
				return err
			}
			b.WriteString(ks)
			b.WriteByte(':')
			if err := writeCanonical(b, x[k]); err != nil {
				return err
			}
		}
		b.WriteByte('}')
	case map[string]string:
		m := make(map[string]any, len(x))
		for k, val := range x {
			m[k] = val
		}
		return writeCanonical(b, m)
	default:
		// Normalize structs and other JSON-marshalable values.
		raw, err := json.Marshal(v)
		if err != nil {
			return err
		}
		var generic any
		if err := json.Unmarshal(raw, &generic); err != nil {
			return err
		}
		return writeCanonical(b, generic)
	}
	return nil
}

func jsonString(s string) (string, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(s); err != nil {
		return "", err
	}
	return strings.TrimSuffix(buf.String(), "\n"), nil
}

// Digest computes the event digest. The event's ID/Sig are ignored.
func Digest(ev Event) ([]byte, string, error) {
	canon, err := CanonicalJSON(fieldMap(ev))
	if err != nil {
		return nil, "", err
	}
	sum := sha256.Sum256([]byte(canon))
	return sum[:], hex.EncodeToString(sum[:]), nil
}

// Sign fills Owner (if empty), ID and Sig on an event.
func Sign(priv ed25519.PrivateKey, ev Event) (Event, error) {
	if len(priv) != ed25519.PrivateKeySize {
		return Event{}, errors.New("invalid ed25519 private key")
	}
	pub := priv.Public().(ed25519.PublicKey)
	if ev.Owner == "" {
		ev.Owner = "ed25519:" + hex.EncodeToString(pub)
	}
	if ev.Labels == nil {
		ev.Labels = []string{}
	}
	if ev.Blobs == nil {
		ev.Blobs = []string{}
	}
	if ev.Data == nil {
		ev.Data = map[string]any{}
	}
	digest, id, err := Digest(ev)
	if err != nil {
		return Event{}, err
	}
	ev.ID = id
	ev.Sig = hex.EncodeToString(ed25519.Sign(priv, digest))
	return ev, nil
}

// Verify checks the digest, id and signature of an event. If expectedOwner is
// non-empty, the event owner must match it (with or without ed25519: prefix).
func Verify(ev Event, expectedOwner string) error {
	if ev.ID == "" || ev.Sig == "" || ev.Owner == "" {
		return errors.New("event missing id, sig or owner")
	}
	_, id, err := Digest(ev)
	if err != nil {
		return err
	}
	if id != strings.ToLower(ev.ID) {
		return errors.New("event digest mismatch")
	}
	ownerHex := strings.ToLower(strings.TrimPrefix(ev.Owner, "ed25519:"))
	if expectedOwner != "" {
		want := strings.ToLower(strings.TrimPrefix(expectedOwner, "ed25519:"))
		if ownerHex != want {
			return errors.New("event owner mismatch")
		}
	}
	pub, err := hex.DecodeString(ownerHex)
	if err != nil || len(pub) != ed25519.PublicKeySize {
		return fmt.Errorf("invalid owner public key")
	}
	sig, err := hex.DecodeString(strings.ToLower(ev.Sig))
	if err != nil || len(sig) != ed25519.SignatureSize {
		return fmt.Errorf("invalid signature")
	}
	idBytes, err := hex.DecodeString(id)
	if err != nil {
		return err
	}
	if !ed25519.Verify(ed25519.PublicKey(pub), idBytes, sig) {
		return errors.New("signature verification failed")
	}
	return nil
}
