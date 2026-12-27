// Package secure implements Yantr's v2 encrypted session protocol inside
// Rabta event payloads: X25519 handshake with HKDF-SHA-256 key schedule,
// AES-256-GCM authenticated payloads, counters and replay windows.
package secure

import (
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"
)

const (
	Version          = 2
	padBucket        = 512
	maxDecompressed  = 4 * 1024 * 1024
	replayWindow     = 128
	staticKeyLabel   = "yantr/x25519-static/v2"
	handshakePrefix  = "yantr/hs/v2"
	confirmPrefix    = "yantr/v2/confirm|"
	messageAADPrefix = "yantr/msg/v2"
)

// Identity wraps an Ed25519 identity plus a deterministic X25519 static key
// derived with a domain-separated hash of the Ed25519 seed.
type Identity struct {
	EdPubHex string
	EdPriv   ed25519.PrivateKey
	XPriv    *ecdh.PrivateKey
	XPub     []byte
}

// IdentityFromEd25519Seed builds a secure identity from a 64-char Ed25519 seed.
func IdentityFromEd25519Seed(seedHex string) (*Identity, error) {
	seedHex = strings.ToLower(strings.TrimSpace(seedHex))
	seed, err := hex.DecodeString(seedHex)
	if err != nil || len(seed) != ed25519.SeedSize {
		return nil, errors.New("invalid ed25519 seed")
	}
	priv := ed25519.NewKeyFromSeed(seed)
	pub := priv.Public().(ed25519.PublicKey)
	h := sha256.New()
	_, _ = h.Write([]byte(staticKeyLabel))
	_, _ = h.Write(seed)
	xSeed := h.Sum(nil)
	xPriv, err := ecdh.X25519().NewPrivateKey(xSeed)
	if err != nil {
		return nil, err
	}
	return &Identity{
		EdPubHex: hex.EncodeToString(pub),
		EdPriv:   priv,
		XPriv:    xPriv,
		XPub:     xPriv.PublicKey().Bytes(),
	}, nil
}

// InitFrame is the public, outer-signed handshake initiation event payload.
type InitFrame struct {
	V     int    `json:"v"`
	Kind  string `json:"kind"`
	SID   string `json:"sid"`
	From  string `json:"from"`
	To    string `json:"to"`
	Eph   string `json:"eph"`
	Enc   string `json:"enc"`
	Nonce string `json:"nonce"`
	Ts    int64  `json:"ts"`
}

// RespFrame is the public, outer-signed handshake response payload. Confirm
// is an encrypted key-confirmation tag under the derived handshake key.
type RespFrame struct {
	V       int    `json:"v"`
	Kind    string `json:"kind"`
	SID     string `json:"sid"`
	From    string `json:"from"`
	To      string `json:"to"`
	Eph     string `json:"eph"`
	Enc     string `json:"enc"`
	Nonce   string `json:"nonce"`
	Ts      int64  `json:"ts"`
	Confirm string `json:"confirm"`
}

// PendingHandshake stores initiator state until the response arrives.
type PendingHandshake struct {
	Frame   InitFrame
	Peer    string
	EphPriv *ecdh.PrivateKey
}

// Session is an established bidirectional encrypted session.
type Session struct {
	SID       string
	Peer      string
	SendKey   []byte
	RecvKey   []byte
	SendBase  [4]byte
	RecvBase  [4]byte
	SendDir   string
	RecvDir   string
	CreatedAt time.Time

	sendAEAD cipher.AEAD
	recvAEAD cipher.AEAD

	mu          sync.Mutex
	sendCounter uint64
	recvMax     uint64
	recvSeen    map[uint64]struct{}
	hasRecv     bool
}

// InitData converts an InitFrame to a Rabta-safe event data map.
func InitData(f InitFrame) map[string]any {
	return map[string]any{
		"v": int64(f.V), "kind": f.Kind, "sid": f.SID, "from": f.From, "to": f.To,
		"eph": f.Eph, "enc": f.Enc, "nonce": f.Nonce, "ts": f.Ts,
	}
}

// RespData converts a RespFrame to a Rabta-safe event data map.
func RespData(f RespFrame) map[string]any {
	return map[string]any{
		"v": int64(f.V), "kind": f.Kind, "sid": f.SID, "from": f.From, "to": f.To,
		"eph": f.Eph, "enc": f.Enc, "nonce": f.Nonce, "ts": f.Ts, "confirm": f.Confirm,
	}
}

// DecodeInit reads an InitFrame from event data.
func DecodeInit(data map[string]any) (InitFrame, error) {
	var f InitFrame
	raw, err := json.Marshal(data)
	if err != nil {
		return f, err
	}
	if err := json.Unmarshal(raw, &f); err != nil {
		return f, err
	}
	return f, nil
}

// DecodeResp reads a RespFrame from event data.
func DecodeResp(data map[string]any) (RespFrame, error) {
	var f RespFrame
	raw, err := json.Marshal(data)
	if err != nil {
		return f, err
	}
	if err := json.Unmarshal(raw, &f); err != nil {
		return f, err
	}
	return f, nil
}

// FrameKind returns the clear "kind" field of an event data map.
func FrameKind(data map[string]any) string {
	if v, ok := data["kind"].(string); ok {
		return v
	}
	return ""
}

func lowerHex(s string) string {
	return strings.ToLower(strings.TrimSpace(s))
}

func decodeHex32(field, value string) ([]byte, error) {
	b, err := hex.DecodeString(lowerHex(value))
	if err != nil || len(b) != 32 {
		return nil, fmt.Errorf("invalid %s", field)
	}
	return b, nil
}

func randomHex(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// MessageSID returns the session ID of an encrypted wrapper, or "".
func MessageSID(data map[string]any) string {
	if FrameKind(data) != "msg" {
		return ""
	}
	if v, ok := data["sid"].(string); ok {
		return lowerHex(v)
	}
	return ""
}

// Expired reports whether the session exceeded the configured age.
func (s *Session) Expired(now time.Time, maxAge time.Duration) bool {
	return maxAge > 0 && !s.CreatedAt.IsZero() && now.Sub(s.CreatedAt) > maxAge
}

func (s *Session) Encrypt(collection string, plaintext []byte) (map[string]any, error) {
	return s.encrypt(collection, plaintext, true)
}

// EncryptNoCompress seals an already compressed or otherwise incompressible
// payload without running DEFLATE over it.
func (s *Session) EncryptNoCompress(collection string, plaintext []byte) (map[string]any, error) {
	return s.encrypt(collection, plaintext, false)
}

func (s *Session) encrypt(collection string, plaintext []byte, allowCompress bool) (map[string]any, error) {
	payload := plaintext
	compressed := false
	if allowCompress && len(plaintext) >= compressThreshold {
		if z, err := compressRaw(plaintext); err == nil && len(z) < len(plaintext) {
			payload = z
			compressed = true
		}
	}
	framed := padFramed(payload, compressed)
	s.mu.Lock()
	ctr := s.sendCounter
	s.sendCounter++
	s.mu.Unlock()
	nonce := makeNonce(s.SendBase, ctr)
	aad := aadString(s.SID, s.SendDir, ctr, collection)
	ct := s.sendAEAD.Seal(nil, nonce[:], framed, aad)
	return map[string]any{
		"v": int64(Version), "kind": "msg", "sid": s.SID, "ctr": int64(ctr),
		"ciphertext": base64.StdEncoding.EncodeToString(ct),
	}, nil
}

// Decrypt opens and authenticates an encrypted event data wrapper.
func (s *Session) Decrypt(collection string, data map[string]any) ([]byte, error) {
	if FrameKind(data) != "msg" {
		return nil, errors.New("not an encrypted message")
	}
	sid, _ := data["sid"].(string)
	if lowerHex(sid) != s.SID {
		return nil, errors.New("session mismatch")
	}
	ctr, err := counterValue(data["ctr"])
	if err != nil {
		return nil, err
	}
	encoded, ok := data["ciphertext"].(string)
	if !ok || encoded == "" {
		return nil, errors.New("missing ciphertext")
	}
	ct, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return nil, errors.New("invalid ciphertext")
	}
	nonce := makeNonce(s.RecvBase, ctr)
	aad := aadString(s.SID, s.RecvDir, ctr, collection)
	framed, err := s.recvAEAD.Open(nil, nonce[:], ct, aad)
	if err != nil {
		return nil, errors.New("decryption failed")
	}
	if err := s.acceptCounter(ctr); err != nil {
		return nil, err
	}
	payload, compressed, err := unpadFramed(framed)
	if err != nil {
		return nil, err
	}
	if !compressed {
		return payload, nil
	}
	return decompressRaw(payload)
}
