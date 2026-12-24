// Package identity provides the node's ephemeral Ed25519 keypair.
package identity

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"strings"
)

// Identity is the node keypair. It is generated fresh on every boot and never
// persisted: the node is stateless and gets a new node ID each run.
type Identity struct {
	PrivateKey ed25519.PrivateKey
	PublicKey  ed25519.PublicKey
	SeedHex    string
	PubHex     string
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
