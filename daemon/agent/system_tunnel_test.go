package agent

import (
	"context"
	"strings"
	"testing"

	"github.com/besoeasy/yantr/daemon/compose"
)

func TestTunnelContainerConfigQuick(t *testing.T) {
	config, hostConfig, name := tunnelContainerConfig(TunnelSpec{
		StackID:     "demo",
		Image:       defaultTunnelImage,
		UpstreamURL: "http://127.0.0.1:20000",
		Email:       "a@b.co",
	})
	if name != "yantr-tunnel-demo" {
		t.Errorf("name = %q", name)
	}
	if config.Image != defaultTunnelImage {
		t.Errorf("image = %q", config.Image)
	}
	cmd := strings.Join(config.Cmd, " ")
	if !strings.Contains(cmd, "tunnel") || !strings.Contains(cmd, "--url http://127.0.0.1:20000") || !strings.Contains(cmd, "--allowed-mail a@b.co") {
		t.Errorf("cmd = %q", cmd)
	}
	if strings.Contains(cmd, "run") {
		t.Errorf("quick tunnel should not run a named tunnel: %q", cmd)
	}
	for _, env := range config.Env {
		if strings.HasPrefix(env, "TUNNEL_TOKEN=") {
			t.Errorf("quick tunnel got a token env: %q", env)
		}
	}
	if hostConfig.NetworkMode != "host" {
		t.Errorf("network = %q, want host so the loopback upstream is reachable", hostConfig.NetworkMode)
	}
	if config.Labels["yantr.system"] != "tunnel" || config.Labels[compose.StackIDLabel] != "demo" {
		t.Errorf("labels = %+v", config.Labels)
	}
}

func TestTunnelContainerConfigQuickWithoutEmail(t *testing.T) {
	config, _, _ := tunnelContainerConfig(TunnelSpec{
		StackID:     "demo",
		Image:       defaultTunnelImage,
		UpstreamURL: "http://127.0.0.1:20000",
	})
	cmd := strings.Join(config.Cmd, " ")
	if !strings.Contains(cmd, "--url http://127.0.0.1:20000") {
		t.Errorf("cmd missing upstream url: %q", cmd)
	}
	if strings.Contains(cmd, "--allowed-mail") {
		t.Errorf("quick tunnel without email should omit --allowed-mail: %q", cmd)
	}
}

func TestTunnelContainerConfigNamed(t *testing.T) {
	config, _, _ := tunnelContainerConfig(TunnelSpec{
		StackID: "demo",
		Image:   defaultTunnelImage,
		Token:   "tok_abc123",
	})
	cmd := strings.Join(config.Cmd, " ")
	if !strings.HasSuffix(cmd, "run") || strings.Contains(cmd, "--url") {
		t.Errorf("cmd = %q", cmd)
	}
	found := false
	for _, env := range config.Env {
		if env == "TUNNEL_TOKEN=tok_abc123" {
			found = true
		}
	}
	if !found {
		t.Errorf("token env missing: %v", config.Env)
	}
	if cmd := strings.Join(config.Cmd, " "); strings.Contains(cmd, "tok_abc123") {
		t.Errorf("token leaked into argv: %q", cmd)
	}
}

func TestTunnelContainerNameSanitized(t *testing.T) {
	if got := tunnelContainerName("my app/1"); got != "yantr-tunnel-my-app-1" {
		t.Errorf("name = %q", got)
	}
}

func TestIsTunnelContainer(t *testing.T) {
	if !isTunnelContainer(nil, map[string]string{"yantr.system": "tunnel"}) {
		t.Errorf("label not recognised")
	}
	if !isTunnelContainer([]string{"/yantr-tunnel-demo"}, nil) {
		t.Errorf("name prefix not recognised")
	}
	if isTunnelContainer([]string{"/demo-web-1"}, map[string]string{"yantr.system": "browser"}) {
		t.Errorf("unrelated container recognised")
	}
}

func TestScanTunnelLogs(t *testing.T) {
	input := strings.Join([]string{
		"INF Starting tunnel",
		"INF |  https://demo-tunnel.trycloudflare.com   |",
		"INF Registered tunnel connection",
	}, "\n")
	var lines []string
	var urls []string
	scanTunnelLogs(strings.NewReader(input), false, func(u string) { urls = append(urls, u) }, func(l string) { lines = append(lines, l) })
	if len(lines) != 3 {
		t.Errorf("lines = %#v", lines)
	}
	if len(urls) != 1 || urls[0] != "https://demo-tunnel.trycloudflare.com" {
		t.Errorf("urls = %#v", urls)
	}

	// A named tunnel's address is dashboard-owned: never mined from output.
	urls = nil
	scanTunnelLogs(strings.NewReader(input), true, func(u string) { urls = append(urls, u) }, nil)
	if len(urls) != 0 {
		t.Errorf("named tunnel emitted urls = %#v", urls)
	}
}

func TestDefaultTunnelStarterSummonsContainer(t *testing.T) {
	fake := &fakePodman{}
	starter := defaultTunnelStarter(fake, func(string, ...any) {})
	stop, err := starter(context.Background(), tunnelSpec{
		StackID:     "demo",
		UpstreamURL: "http://127.0.0.1:20001",
		Email:       "a@b.co",
	}, func(string) {}, func(string) {}, func(error) {})
	if err != nil {
		t.Fatal(err)
	}
	if len(fake.tunnelSpecs) != 1 {
		t.Fatalf("tunnel specs = %+v", fake.tunnelSpecs)
	}
	spec := fake.tunnelSpecs[0]
	if spec.StackID != "demo" || spec.UpstreamURL != "http://127.0.0.1:20001" || spec.Email != "a@b.co" || spec.Token != "" {
		t.Errorf("spec = %+v", spec)
	}
	if spec.Image != defaultTunnelImage {
		t.Errorf("image = %q", spec.Image)
	}
	if stop == nil {
		t.Errorf("stop is nil")
	}
}
