package secure

import (
	"crypto/ecdh"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"time"
)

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
	sendAEAD, err := newAEAD(s.SendKey)
	if err != nil {
		panic("secure: invalid send key: " + err.Error())
	}
	recvAEAD, err := newAEAD(s.RecvKey)
	if err != nil {
		panic("secure: invalid recv key: " + err.Error())
	}
	s.sendAEAD = sendAEAD
	s.recvAEAD = recvAEAD
	return s
}
