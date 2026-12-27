package secure

import (
	"bytes"
	"compress/flate"
	"crypto/aes"
	"crypto/cipher"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
)

const (
	compressThreshold = 1024
	uncompressedFlag  = uint32(1 << 31)
)

func makeNonce(base [4]byte, ctr uint64) [12]byte {
	var nonce [12]byte
	copy(nonce[:4], base[:])
	binary.BigEndian.PutUint64(nonce[4:], ctr)
	return nonce
}

func aadString(sid, dir string, ctr uint64, collection string) []byte {
	return []byte(fmt.Sprintf("%s|%s|%s|%d|%s", messageAADPrefix, sid, dir, ctr, collection))
}

func newAEAD(key []byte) (cipher.AEAD, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

func sealAES(key, nonce, plaintext, aad []byte) ([]byte, error) {
	gcm, err := newAEAD(key)
	if err != nil {
		return nil, err
	}
	return gcm.Seal(nil, nonce, plaintext, aad), nil
}

func openAES(key, nonce, ciphertext, aad []byte) ([]byte, error) {
	gcm, err := newAEAD(key)
	if err != nil {
		return nil, err
	}
	return gcm.Open(nil, nonce, ciphertext, aad)
}

func compressRaw(plaintext []byte) ([]byte, error) {
	var buf bytes.Buffer
	w, err := flate.NewWriter(&buf, flate.BestSpeed)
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

func padFramed(payload []byte, compressed bool) []byte {
	total := 4 + len(payload)
	size := total
	if size < padBucket {
		size = padBucket
	} else {
		size = ((size + padBucket - 1) / padBucket) * padBucket
	}
	out := make([]byte, size)
	n := uint32(len(payload))
	if !compressed {
		n |= uncompressedFlag
	}
	binary.BigEndian.PutUint32(out[:4], n)
	copy(out[4:], payload)
	return out
}

func unpadFramed(framed []byte) ([]byte, bool, error) {
	if len(framed) < 4 {
		return nil, false, errors.New("invalid frame")
	}
	raw := binary.BigEndian.Uint32(framed[:4])
	compressed := raw&uncompressedFlag == 0
	n := int(raw &^ uncompressedFlag)
	if n < 0 || 4+n > len(framed) {
		return nil, false, errors.New("invalid frame length")
	}
	return framed[4 : 4+n], compressed, nil
}

// Encrypt seals plaintext with the session's send key and returns the public
// Rabta event data wrapper.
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
