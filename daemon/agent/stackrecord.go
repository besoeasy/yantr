package agent

import (
	"bytes"
	"compress/gzip"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"

	"github.com/besoeasy/yantr/daemon/compose"
)

const stackRecordSchema = 1

// stackRecord is the full durable state of one deployed stack. It is encoded
// into a container label on every service so a fresh agent with an empty data
// directory can reconstruct the stack from Podman alone.
type stackRecord struct {
	Schema   int               `json:"schema"`
	Revision int64             `json:"revision"`
	ID       string            `json:"id"`
	Metadata compose.Metadata  `json:"metadata"`
	Compose  string            `json:"compose"`
	Env      map[string]string `json:"env,omitempty"`
	Proxy    *ProxyBinding     `json:"proxy,omitempty"`
	// Desired is "stopped" when the whole stack was intentionally stopped;
	// empty (or "running") means boot resuscitation should bring it back.
	Desired         string   `json:"desired,omitempty"`
	StoppedServices []string `json:"stopped_services,omitempty"`
	// TunnelToken survives a reinstall without being exposed through panel
	// state or meta.json.
	TunnelToken string `json:"tunnel_token,omitempty"`
	CreatedAt   int64  `json:"created_at"`
	UpdatedAt   int64  `json:"updated_at"`
	ExpiresAt   int64  `json:"expires_at,omitempty"`
}

func encodeStackRecord(rec *stackRecord) (string, error) {
	if rec == nil {
		return "", fmt.Errorf("nil stack record")
	}
	raw, err := json.Marshal(rec)
	if err != nil {
		return "", err
	}
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	if _, err := zw.Write(raw); err != nil {
		return "", err
	}
	if err := zw.Close(); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buf.Bytes()), nil
}

func decodeStackRecord(encoded string) (*stackRecord, error) {
	rawGz, err := base64.RawURLEncoding.DecodeString(encoded)
	if err != nil {
		return nil, err
	}
	zr, err := gzip.NewReader(bytes.NewReader(rawGz))
	if err != nil {
		return nil, err
	}
	defer zr.Close()
	raw, err := io.ReadAll(io.LimitReader(zr, 4<<20))
	if err != nil {
		return nil, err
	}
	var rec stackRecord
	if err := json.Unmarshal(raw, &rec); err != nil {
		return nil, err
	}
	if rec.Schema != stackRecordSchema {
		return nil, fmt.Errorf("unsupported stack record schema %d", rec.Schema)
	}
	if rec.ID == "" || !stackIDRe.MatchString(rec.ID) {
		return nil, fmt.Errorf("invalid stack record id %q", rec.ID)
	}
	return &rec, nil
}
