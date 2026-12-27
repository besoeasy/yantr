package agent

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
)

// NetworkSettings is the admin-set identity of a node. Empty fields mean
// "use the detected value": hostname falls back to Config.Name and then the
// host hostname, LAN IP falls back to the address detected from the host
// routing table, and the internet address is only used when set.
type NetworkSettings struct {
	Hostname   string `json:"hostname,omitempty"`
	LANIP      string `json:"lan_ip,omitempty"`
	InternetIP string `json:"internet_ip,omitempty"`
}

func (a *Agent) networkSettingsPath() string {
	return filepath.Join(a.DataDir, "network.json")
}

func (a *Agent) networkSnapshot() NetworkSettings {
	a.networkMu.RLock()
	defer a.networkMu.RUnlock()
	return a.network
}

func (a *Agent) loadNetworkSettings() {
	path := a.networkSettingsPath()
	data, err := os.ReadFile(path)
	if err != nil {
		return
	}
	var stored NetworkSettings
	if err := json.Unmarshal(data, &stored); err != nil {
		a.logf("yantr: ignoring invalid network settings: %v", err)
		return
	}
	clean, err := normalizeNetworkSettings(stored)
	if err != nil {
		a.logf("yantr: ignoring invalid network settings: %v", err)
		return
	}
	a.network = clean
}

func (a *Agent) persistNetworkSettings(settings NetworkSettings) error {
	path := a.networkSettingsPath()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(settings, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), "network-*.json")
	if err != nil {
		return err
	}
	name := tmp.Name()
	defer os.Remove(name)
	if _, err := tmp.Write(raw); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(name, path)
}

func normalizeNetworkSettings(in NetworkSettings) (NetworkSettings, error) {
	out := NetworkSettings{
		Hostname:   strings.TrimSpace(in.Hostname),
		LANIP:      strings.TrimSpace(in.LANIP),
		InternetIP: strings.TrimSpace(in.InternetIP),
	}
	if out.Hostname != "" {
		host, err := normalizeNodeHostname(out.Hostname)
		if err != nil {
			return NetworkSettings{}, fmt.Errorf("hostname: %w", err)
		}
		out.Hostname = host
	}
	if out.LANIP != "" {
		ip := net.ParseIP(out.LANIP)
		if ip == nil {
			return NetworkSettings{}, fmt.Errorf("LAN IP: %q is not a valid IP address", out.LANIP)
		}
		out.LANIP = ip.String()
	}
	if out.InternetIP != "" {
		if ip := net.ParseIP(out.InternetIP); ip != nil {
			out.InternetIP = ip.String()
		} else {
			host, err := normalizeNodeHostname(out.InternetIP)
			if err != nil {
				return NetworkSettings{}, fmt.Errorf("internet address: %w", err)
			}
			out.InternetIP = host
		}
	}
	return out, nil
}

// normalizeHostname accepts a DNS hostname (or a single label). URLs, ports
// and paths are rejected so link building can trust the value.
func normalizeNodeHostname(raw string) (string, error) {
	host := strings.ToLower(strings.TrimSpace(raw))
	host = strings.TrimSuffix(host, ".")
	if host == "" || len(host) > 253 {
		return "", errors.New("must be 1-253 characters")
	}
	if strings.ContainsAny(host, ":/\\?#@ \t\r\n") {
		return "", errors.New("must be a hostname without scheme, port or path")
	}
	for _, label := range strings.Split(host, ".") {
		if label == "" || len(label) > 63 {
			return "", errors.New("labels must be 1-63 characters")
		}
		if label[0] == '-' || label[len(label)-1] == '-' {
			return "", errors.New("labels cannot start or end with a hyphen")
		}
		for i := 0; i < len(label); i++ {
			c := label[i]
			if (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '-' {
				continue
			}
			return "", errors.New("only letters, digits, dots and hyphens are allowed")
		}
	}
	return host, nil
}

func (a *Agent) handleNetworkSet(args NetworkSettings) (any, error) {
	clean, err := normalizeNetworkSettings(args)
	if err != nil {
		return nil, err
	}
	a.networkMu.Lock()
	if err := a.persistNetworkSettings(clean); err != nil {
		a.networkMu.Unlock()
		return nil, fmt.Errorf("save network settings: %w", err)
	}
	a.network = clean
	a.networkMu.Unlock()
	a.kickState()
	return map[string]any{
		"hostname":    clean.Hostname,
		"lan_ip":      clean.LANIP,
		"internet_ip": clean.InternetIP,
	}, nil
}
