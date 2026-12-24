// Package identity persists the node's Ed25519 keypair.
package identity

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Identity is the node keypair. It is generated on first boot and then
// reloaded from disk so the node keeps the same key across restarts. If the
// file is gone, a new keypair is generated.
type Identity struct {
	PrivateKey ed25519.PrivateKey
	PublicKey  ed25519.PublicKey
	SeedHex    string
	PubHex     string
}

type stored struct {
	SeedHex   string `json:"seed"`
	PublicHex string `json:"public"`
}

// LoadOrCreate reads <dir>/identity.json, generating and persisting a new
// keypair only when the file does not exist.
func LoadOrCreate(dir string) (*Identity, error) {
	path := filepath.Join(dir, "identity.json")
	data, err := os.ReadFile(path)
	if err == nil {
		var s stored
		if err := json.Unmarshal(data, &s); err != nil {
			return nil, fmt.Errorf("parse %s: %w", path, err)
		}
		return fromSeedHex(s.SeedHex)
	}
	if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	id, err := Generate()
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	body, _ := json.MarshalIndent(stored{SeedHex: id.SeedHex, PublicHex: id.PubHex}, "", "  ")
	if err := os.WriteFile(path, body, 0o600); err != nil {
		return nil, err
	}
	return id, nil
}

// Generate creates a new random node keypair.
func Generate() (*Identity, error) {
	seed := make([]byte, ed25519.SeedSize)
	if _, err := rand.Read(seed); err != nil {
		return nil, err
	}
	return fromSeed(seed)
}

// FromSeedHex loads an identity from a 64-char hex Ed25519 seed.
func FromSeedHex(seedHex string) (*Identity, error) {
	return fromSeedHex(seedHex)
}

func fromSeedHex(seedHex string) (*Identity, error) {
	seedHex = strings.ToLower(strings.TrimSpace(seedHex))
	seed, err := hex.DecodeString(seedHex)
	if err != nil {
		return nil, fmt.Errorf("invalid seed hex: %w", err)
	}
	return fromSeed(seed)
}

func fromSeed(seed []byte) (*Identity, error) {
	if len(seed) != ed25519.SeedSize {
		return nil, fmt.Errorf("seed must be %d bytes", ed25519.SeedSize)
	}
	priv := ed25519.NewKeyFromSeed(seed)
	pub := priv.Public().(ed25519.PublicKey)
	return &Identity{
		PrivateKey: priv,
		PublicKey:  pub,
		SeedHex:    hex.EncodeToString(seed),
		PubHex:     hex.EncodeToString(pub),
	}, nil
}

// Fingerprint returns the grouped first 8 hex characters of the public key.
func (id *Identity) Fingerprint() string {
	h := id.PubHex
	if len(h) < 8 {
		return h
	}
	return h[:4] + " " + h[4:8]
}
