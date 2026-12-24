// Package secure implements Yantr's v2 encrypted session protocol inside
// Rabta event payloads: X25519 handshake with HKDF-SHA-256 key schedule,
// AES-256-GCM authenticated payloads, counters and replay windows.
package secure

import (
	"bytes"
	"compress/flate"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/ed25519"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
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

// StartHandshake creates an ephemeral init frame and pending state.
func StartHandshake(self *Identity, peerPubHex string, nowUnix int64) (InitFrame, *PendingHandshake, error) {
	peer := lowerHex(peerPubHex)
	if _, err := decodeHex32("peer", peer); err != nil {
		return InitFrame{}, nil, err
	}
	sid, err := randomHex(16)
	if err != nil {
		return InitFrame{}, nil, err
	}
	ephSeed := make([]byte, 32)
	if _, err := rand.Read(ephSeed); err != nil {
		return InitFrame{}, nil, err
	}
	ephPriv, err := ecdh.X25519().NewPrivateKey(ephSeed)
	if err != nil {
		return InitFrame{}, nil, err
	}
	nonce, err := randomHex(16)
	if err != nil {
		return InitFrame{}, nil, err
	}
	frame := InitFrame{
		V: Version, Kind: "hs_init", SID: sid, From: self.EdPubHex, To: peer,
		Eph: hex.EncodeToString(ephPriv.PublicKey().Bytes()),
		Enc: hex.EncodeToString(self.XPub), Nonce: nonce, Ts: nowUnix,
	}
	return frame, &PendingHandshake{Frame: frame, Peer: peer, EphPriv: ephPriv}, nil
}

func transcriptString(init InitFrame, resp RespFrame) string {
	return fmt.Sprintf("%s|%s|%s|%s|%s|%s|%s|%d|%s|%s|%s|%d",
		handshakePrefix, init.SID, init.From, resp.From, init.Eph, init.Enc,
		init.Nonce, init.Ts, resp.Eph, resp.Enc, resp.Nonce, resp.Ts)
}

func hkdfKey(ikm, salt []byte, info string, length int) ([]byte, error) {
	return hkdf.Key(sha256.New, ikm, salt, info, length)
}

type handshakeKeys struct {
	confirmKey   []byte
	confirmNonce []byte
	keyA2B       []byte
	keyB2A       []byte
	nonceA2B     [4]byte
	nonceB2A     [4]byte
	transcript   string
	transcriptH  []byte
}

func deriveHandshakeKeys(init InitFrame, resp RespFrame, ownEph, ownEnc *ecdh.PrivateKey, isInitiator bool) (*handshakeKeys, error) {
	aEph, err := decodeHex32("eph", init.Eph)
	if err != nil {
		return nil, err
	}
	aEnc, err := decodeHex32("enc", init.Enc)
	if err != nil {
		return nil, err
	}
	bEph, err := decodeHex32("eph", resp.Eph)
	if err != nil {
		return nil, err
	}
	bEnc, err := decodeHex32("enc", resp.Enc)
	if err != nil {
		return nil, err
	}
	curve := ecdh.X25519()
	pubA := func(b []byte) *ecdh.PublicKey { p, _ := curve.NewPublicKey(b); return p }
	var aEphPub, aEncPub, bEphPub, bEncPub *ecdh.PublicKey
	aEphPub, aEncPub, bEphPub, bEncPub = pubA(aEph), pubA(aEnc), pubA(bEph), pubA(bEnc)
	if aEphPub == nil || aEncPub == nil || bEphPub == nil || bEncPub == nil {
		return nil, errors.New("invalid handshake public key")
	}
	var ee, es, se, ss []byte
	if isInitiator {
		ee, err = ownEph.ECDH(bEphPub)
		if err == nil {
			es, err = ownEph.ECDH(bEncPub)
		}
		if err == nil {
			se, err = ownEnc.ECDH(bEphPub)
		}
		if err == nil {
			ss, err = ownEnc.ECDH(bEncPub)
		}
	} else {
		ee, err = ownEph.ECDH(aEphPub)
		if err == nil {
			es, err = ownEnc.ECDH(aEphPub)
		}
		if err == nil {
			se, err = ownEph.ECDH(aEncPub)
		}
		if err == nil {
			ss, err = ownEnc.ECDH(aEncPub)
		}
	}
	if err != nil {
		return nil, err
	}
	ikm := make([]byte, 0, 128)
	ikm = append(ikm, ee...)
	ikm = append(ikm, es...)
	ikm = append(ikm, se...)
	ikm = append(ikm, ss...)
	transcript := transcriptString(init, resp)
	th := sha256.Sum256([]byte(transcript))
	salt := th[:]
	confirmKey, err := hkdfKey(ikm, salt, "yantr/v2/hs-confirm-key", 32)
	if err != nil {
		return nil, err
	}
	confirmNonce, err := hkdfKey(ikm, salt, "yantr/v2/hs-confirm-nonce", 12)
	if err != nil {
		return nil, err
	}
	keyA2B, err := hkdfKey(ikm, salt, "yantr/v2/key/a2b", 32)
	if err != nil {
		return nil, err
	}
	keyB2A, err := hkdfKey(ikm, salt, "yantr/v2/key/b2a", 32)
	if err != nil {
		return nil, err
	}
	nA, err := hkdfKey(ikm, salt, "yantr/v2/nonce/a2b", 4)
	if err != nil {
		return nil, err
	}
	nB, err := hkdfKey(ikm, salt, "yantr/v2/nonce/b2a", 4)
	if err != nil {
		return nil, err
	}
	keys := &handshakeKeys{
		confirmKey: confirmKey, confirmNonce: confirmNonce,
		keyA2B: keyA2B, keyB2A: keyB2A,
		transcript: transcript, transcriptH: append([]byte(nil), th[:]...),
	}
	copy(keys.nonceA2B[:], nA)
	copy(keys.nonceB2A[:], nB)
	return keys, nil
}

func sealConfirm(keys *handshakeKeys) (string, error) {
	plain := confirmPrefix + hex.EncodeToString(keys.transcriptH)
	sealed, err := sealAES(keys.confirmKey, keys.confirmNonce, []byte(plain), []byte(keys.transcript))
	if err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(sealed), nil
}

func verifyConfirm(keys *handshakeKeys, encoded string) error {
	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return errors.New("invalid handshake confirmation")
	}
	plain, err := openAES(keys.confirmKey, keys.confirmNonce, raw, []byte(keys.transcript))
	if err != nil {
		return errors.New("handshake confirmation failed")
	}
	want := confirmPrefix + hex.EncodeToString(keys.transcriptH)
	if subtle.ConstantTimeCompare(plain, []byte(want)) != 1 {
		return errors.New("handshake confirmation mismatch")
	}
	return nil
}

// AcceptHandshake handles an initiator's frame and builds the responder frame.
func AcceptHandshake(self *Identity, init InitFrame, nowUnix int64) (RespFrame, *Session, error) {
	if init.V != Version || init.Kind != "hs_init" {
		return RespFrame{}, nil, errors.New("invalid handshake init")
	}
	if lowerHex(init.From) == self.EdPubHex {
		return RespFrame{}, nil, errors.New("handshake to self")
	}
	if lowerHex(init.To) != self.EdPubHex {
		return RespFrame{}, nil, errors.New("handshake recipient mismatch")
	}
	if _, err := decodeHex32("from", init.From); err != nil {
		return RespFrame{}, nil, err
	}
	if _, err := decodeHex32("eph", init.Eph); err != nil {
		return RespFrame{}, nil, err
	}
	if _, err := decodeHex32("enc", init.Enc); err != nil {
		return RespFrame{}, nil, err
	}
	sid, err := hex.DecodeString(lowerHex(init.SID))
	if err != nil || len(sid) != 16 {
		return RespFrame{}, nil, errors.New("invalid handshake session id")
	}
	if len(lowerHex(init.Nonce)) != 32 {
		return RespFrame{}, nil, errors.New("invalid handshake nonce")
	}
	ephSeed := make([]byte, 32)
	if _, err := rand.Read(ephSeed); err != nil {
		return RespFrame{}, nil, err
	}
	ephPriv, err := ecdh.X25519().NewPrivateKey(ephSeed)
	if err != nil {
		return RespFrame{}, nil, err
	}
	nonce, err := randomHex(16)
	if err != nil {
		return RespFrame{}, nil, err
	}
	init.From = lowerHex(init.From)
	init.To = lowerHex(init.To)
	resp := RespFrame{
		V: Version, Kind: "hs_resp", SID: lowerHex(init.SID),
		From: self.EdPubHex, To: init.From,
		Eph: hex.EncodeToString(ephPriv.PublicKey().Bytes()),
		Enc: hex.EncodeToString(self.XPub), Nonce: nonce, Ts: nowUnix,
	}
	keys, err := deriveHandshakeKeys(init, resp, ephPriv, self.XPriv, false)
	if err != nil {
		return RespFrame{}, nil, err
	}
	confirm, err := sealConfirm(keys)
	if err != nil {
		return RespFrame{}, nil, err
	}
	resp.Confirm = confirm
	session := newSession(keys, resp.SID, init.From, false, nowUnix)
	return resp, session, nil
}

// FinishHandshake completes an initiator handshake after verifying the
// encrypted key confirmation.
func FinishHandshake(self *Identity, pending *PendingHandshake, resp RespFrame) (*Session, error) {
	if pending == nil {
		return nil, errors.New("no pending handshake")
	}
	init := pending.Frame
	if resp.V != Version || resp.Kind != "hs_resp" {
		return nil, errors.New("invalid handshake response")
	}
	if lowerHex(resp.SID) != lowerHex(init.SID) {
		return nil, errors.New("handshake session mismatch")
	}
	if lowerHex(resp.From) != pending.Peer {
		return nil, errors.New("handshake responder mismatch")
	}
	if lowerHex(resp.To) != self.EdPubHex {
		return nil, errors.New("handshake recipient mismatch")
	}
	if _, err := decodeHex32("eph", resp.Eph); err != nil {
		return nil, err
	}
	if _, err := decodeHex32("enc", resp.Enc); err != nil {
		return nil, err
	}
	keys, err := deriveHandshakeKeys(init, resp, pending.EphPriv, self.XPriv, true)
	if err != nil {
		return nil, err
	}
	if err := verifyConfirm(keys, resp.Confirm); err != nil {
		return nil, err
	}
	return newSession(keys, resp.SID, pending.Peer, true, init.Ts), nil
}

func newSession(keys *handshakeKeys, sid, peer string, isInitiator bool, nowUnix int64) *Session {
	s := &Session{
		SID:       lowerHex(sid),
		Peer:      lowerHex(peer),
		CreatedAt: time.Unix(nowUnix, 0),
	}
	// Fill direction keys based on initiator/responder role.
	if isInitiator {
		s.SendKey = append([]byte(nil), keys.keyA2B...)
		s.RecvKey = append([]byte(nil), keys.keyB2A...)
		s.SendBase = keys.nonceA2B
		s.RecvBase = keys.nonceB2A
		s.SendDir = "a2b"
		s.RecvDir = "b2a"
	} else {
		s.SendKey = append([]byte(nil), keys.keyB2A...)
		s.RecvKey = append([]byte(nil), keys.keyA2B...)
		s.SendBase = keys.nonceB2A
		s.RecvBase = keys.nonceA2B
		s.SendDir = "b2a"
		s.RecvDir = "a2b"
	}
	s.recvSeen = make(map[uint64]struct{})
	return s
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

func makeNonce(base [4]byte, ctr uint64) [12]byte {
	var nonce [12]byte
	copy(nonce[:4], base[:])
	binary.BigEndian.PutUint64(nonce[4:], ctr)
	return nonce
}

func aadString(sid, dir string, ctr uint64, collection string) []byte {
	return []byte(fmt.Sprintf("%s|%s|%s|%d|%s", messageAADPrefix, sid, dir, ctr, collection))
}

func sealAES(key, nonce, plaintext, aad []byte) ([]byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return gcm.Seal(nil, nonce, plaintext, aad), nil
}

func openAES(key, nonce, ciphertext, aad []byte) ([]byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return gcm.Open(nil, nonce, ciphertext, aad)
}

func compressRaw(plaintext []byte) ([]byte, error) {
	var buf bytes.Buffer
	w, err := flate.NewWriter(&buf, flate.DefaultCompression)
	if err != nil {
		return nil, err
	}
	if _, err := w.Write(plaintext); err != nil {
		_ = w.Close()
		return nil, err
	}
	if err := w.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func decompressRaw(compressed []byte) ([]byte, error) {
	r := flate.NewReader(bytes.NewReader(compressed))
	defer r.Close()
	out, err := io.ReadAll(io.LimitReader(r, maxDecompressed+1))
	if err != nil {
		return nil, err
	}
	if len(out) > maxDecompressed {
		return nil, errors.New("decompressed payload exceeds limit")
	}
	return out, nil
}

func padFramed(compressed []byte) []byte {
	total := 4 + len(compressed)
	size := total
	if size < padBucket {
		size = padBucket
	} else {
		size = ((size + padBucket - 1) / padBucket) * padBucket
	}
	out := make([]byte, size)
	binary.BigEndian.PutUint32(out[:4], uint32(len(compressed)))
	copy(out[4:], compressed)
	return out
}

func unpadFramed(framed []byte) ([]byte, error) {
	if len(framed) < 4 {
		return nil, errors.New("invalid frame")
	}
	n := int(binary.BigEndian.Uint32(framed[:4]))
	if n < 0 || 4+n > len(framed) {
		return nil, errors.New("invalid frame length")
	}
	return framed[4 : 4+n], nil
}

// Encrypt seals plaintext with the session's send key and returns the public
// Rabta event data wrapper.
func (s *Session) Encrypt(collection string, plaintext []byte) (map[string]any, error) {
	compressed, err := compressRaw(plaintext)
	if err != nil {
		return nil, err
	}
	framed := padFramed(compressed)
	s.mu.Lock()
	ctr := s.sendCounter
	s.sendCounter++
	s.mu.Unlock()
	nonce := makeNonce(s.SendBase, ctr)
	aad := aadString(s.SID, s.SendDir, ctr, collection)
	ct, err := sealAES(s.SendKey, nonce[:], framed, aad)
	if err != nil {
		return nil, err
	}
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
	framed, err := openAES(s.RecvKey, nonce[:], ct, aad)
	if err != nil {
		return nil, errors.New("decryption failed")
	}
	compressed, err := unpadFramed(framed)
	if err != nil {
		return nil, err
	}
	plain, err := decompressRaw(compressed)
	if err != nil {
		return nil, err
	}
	if err := s.acceptCounter(ctr); err != nil {
		return nil, err
	}
	return plain, nil
}

func counterValue(v any) (uint64, error) {
	switch n := v.(type) {
	case float64:
		if n < 0 || n > 1<<53 {
			return 0, errors.New("counter out of range")
		}
		return uint64(n), nil
	case int64:
		if n < 0 {
			return 0, errors.New("negative counter")
		}
		return uint64(n), nil
	case int:
		if n < 0 {
			return 0, errors.New("negative counter")
		}
		return uint64(n), nil
	case uint64:
		return n, nil
	default:
		return 0, errors.New("invalid counter")
	}
}

func (s *Session) acceptCounter(ctr uint64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.hasRecv {
		s.hasRecv = true
		s.recvMax = ctr
		s.recvSeen[ctr] = struct{}{}
		return nil
	}
	if ctr > s.recvMax {
		s.recvMax = ctr
		s.recvSeen[ctr] = struct{}{}
		// prune old counters outside window
		if s.recvMax >= replayWindow {
			cut := s.recvMax - replayWindow
			for seen := range s.recvSeen {
				if seen < cut {
					delete(s.recvSeen, seen)
				}
			}
		}
		return nil
	}
	if s.recvMax-ctr >= replayWindow {
		return errors.New("replayed counter")
	}
	if _, exists := s.recvSeen[ctr]; exists {
		return errors.New("replayed counter")
	}
	s.recvSeen[ctr] = struct{}{}
	return nil
}
