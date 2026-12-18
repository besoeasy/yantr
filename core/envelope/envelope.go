// Package envelope implements the yantr encrypted payload format, compatible
// with gupt's ECDH scheme: Ed25519 keys converted to X25519, SHA-256 of the
// shared secret, AES-256-GCM with a random 12-byte nonce.
package envelope

import (
	"bytes"
	"compress/flate"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/rand"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"strings"
)

const (
	version           = 2
	maxDecompressSize = 4 * 1024 * 1024
)

// Payload is the encrypted envelope stored in a Rabta event's data object.
type Payload struct {
	V          int    `json:"v"`
	Nonce      string `json:"nonce"`
	Ciphertext string `json:"ciphertext"`
}

// SharedSecret derives the 32-byte symmetric key from an Ed25519 seed (32
// bytes) and a peer's Ed25519 public key (32 bytes).
func SharedSecret(seed, peerPub []byte) ([]byte, error) {
	if len(seed) != 32 {
		return nil, errors.New("ed25519 seed must be 32 bytes")
	}
	if len(peerPub) != 32 {
		return nil, errors.New("ed25519 public key must be 32 bytes")
	}
	xPrivBytes := ed25519PrivToX25519(seed)
	xPubBytes, err := ed25519PubToX25519(peerPub)
	if err != nil {
		return nil, err
	}
	curve := ecdh.X25519()
	priv, err := curve.NewPrivateKey(xPrivBytes)
	if err != nil {
		return nil, err
	}
	pub, err := curve.NewPublicKey(xPubBytes)
	if err != nil {
		return nil, err
	}
	shared, err := priv.ECDH(pub)
	if err != nil {
		return nil, err
	}
	key := sha256.Sum256(shared)
	return key[:], nil
}

func ed25519PrivToX25519(seed []byte) []byte {
	h := sha512.Sum512(seed)
	x := make([]byte, 32)
	copy(x, h[:32])
	x[0] &= 248
	x[31] &= 127
	x[31] |= 64
	return x
}

var fieldP = func() *big.Int {
	p := new(big.Int).Lsh(big.NewInt(1), 255)
	return p.Sub(p, big.NewInt(19))
}()

// ed25519PubToX25519 converts a compressed Ed25519 point to the Montgomery
// u-coordinate: u = (1 + y) / (1 - y) mod p.
func ed25519PubToX25519(pub []byte) ([]byte, error) {
	var yBytes [32]byte
	copy(yBytes[:], pub)
	yBytes[31] &= 0x7f // clear sign bit
	y := littleEndianToBig(yBytes[:])
	if y.Cmp(fieldP) >= 0 {
		return nil, errors.New("invalid ed25519 public key: y not reduced")
	}
	one := big.NewInt(1)
	num := new(big.Int).Add(one, y)
	den := new(big.Int).Sub(one, y)
	den.Mod(den, fieldP)
	if den.Sign() == 0 {
		return nil, errors.New("invalid ed25519 public key")
	}
	inv := new(big.Int).ModInverse(den, fieldP)
	if inv == nil {
		return nil, errors.New("invalid ed25519 public key")
	}
	u := new(big.Int).Mul(num, inv)
	u.Mod(u, fieldP)
	return bigToLittleEndian(u), nil
}

func littleEndianToBig(b []byte) *big.Int {
	rev := make([]byte, len(b))
	for i := range b {
		rev[len(b)-1-i] = b[i]
	}
	return new(big.Int).SetBytes(rev)
}

func bigToLittleEndian(n *big.Int) []byte {
	b := n.Bytes()
	out := make([]byte, 32)
	for i := 0; i < len(b) && i < 32; i++ {
		out[i] = b[len(b)-1-i]
	}
	return out
}

// Branch size used to pad framed plaintexts so event size does not reveal exact payload size.
const padBucket = 512

// Pad frames compressed bytes with a 4-byte big-endian length prefix and
// zero-pads to the next padBucket multiple (minimum one bucket).
func Pad(data []byte) []byte {
	total := 4 + len(data)
	size := total
	if size < padBucket {
		size = padBucket
	} else {
		size = ((size + padBucket - 1) / padBucket) * padBucket
	}
	out := make([]byte, size)
	binary.BigEndian.PutUint32(out[:4], uint32(len(data)))
	copy(out[4:], data)
	return out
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
	out, err := io.ReadAll(io.LimitReader(r, maxDecompressSize+1))
	if err != nil {
		return nil, fmt.Errorf("decompress failed: %w", err)
	}
	if len(out) > maxDecompressSize {
		return nil, errors.New("decompressed payload exceeds limit")
	}
	return out, nil
}

// Encrypt compresses, pads and seals plaintext with the shared key and returns
// the Payload that goes in an event's data field.
func Encrypt(shared, plaintext []byte) (Payload, error) {
	compressed, err := compressRaw(plaintext)
	if err != nil {
		return Payload{}, err
	}
	block, err := aes.NewCipher(shared)
	if err != nil {
		return Payload{}, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return Payload{}, err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return Payload{}, err
	}
	ciphertext := gcm.Seal(nil, nonce, Pad(compressed), nil)
	return Payload{
		V:          version,
		Nonce:      base64.StdEncoding.EncodeToString(nonce),
		Ciphertext: base64.StdEncoding.EncodeToString(ciphertext),
	}, nil
}

// Decrypt opens a Payload, removes bucket padding and decompresses plaintext.
func Decrypt(shared []byte, p Payload) ([]byte, error) {
	if p.V != version {
		return nil, fmt.Errorf("unknown ciphertext version: %d", p.V)
	}
	nonce, err := base64.StdEncoding.DecodeString(p.Nonce)
	if err != nil {
		return nil, fmt.Errorf("invalid nonce: %w", err)
	}
	ciphertext, err := base64.StdEncoding.DecodeString(p.Ciphertext)
	if err != nil {
		return nil, fmt.Errorf("invalid ciphertext: %w", err)
	}
	block, err := aes.NewCipher(shared)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	framed, err := gcm.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return nil, errors.New("decryption failed")
	}
	if len(framed) < 4 {
		return nil, errors.New("invalid payload frame")
	}
	n := binary.BigEndian.Uint32(framed[:4])
	if uint64(4)+uint64(n) > uint64(len(framed)) {
		return nil, errors.New("invalid payload frame length")
	}
	return decompressRaw(framed[4 : 4+n])
}

// PayloadFromData reads the encrypted envelope out of a Rabta event data map.
func PayloadFromData(data map[string]any) (Payload, error) {
	raw, err := json.Marshal(data)
	if err != nil {
		return Payload{}, err
	}
	var p Payload
	if err := json.Unmarshal(raw, &p); err != nil {
		return Payload{}, err
	}
	if p.Nonce == "" || p.Ciphertext == "" {
		return Payload{}, errors.New("event data has no encrypted payload")
	}
	return p, nil
}

// NormalizeHex validates and lowercases a 64-char hex key.
func NormalizeHex(s string) (string, error) {
	s = strings.ToLower(strings.TrimPrefix(strings.TrimSpace(s), "ed25519:"))
	b, err := hex.DecodeString(s)
	if err != nil || len(b) != 32 {
		return "", errors.New("key must be 64 hex characters")
	}
	return s, nil
}
