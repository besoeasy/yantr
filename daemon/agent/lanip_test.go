package agent

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func writeProcNetFixture(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, content := range files {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

const fixtureRouteDefaultEth0 = `Iface	Destination	Gateway 	Flags	RefCnt	Use	Metric	Mask		MTU	Window	IRTT
eth0	00000000	0101A8C0	0003	0	0	100	00000000	0	0	0
eth0	0001A8C0	00000000	0001	0	0	100	00FFFFFF	0	0	0
docker0	000011AC	00000000	0001	0	0	0	0000FFFF	0	0	0
`

const fixtureFibTrieMultiple = `Main:
  +-- 0.0.0.0/0 3 0 5
     |-- 10.0.0.1
        /32 host LOCAL
     |-- 192.168.1.50
        /32 host LOCAL
     |-- 172.17.0.1
        /32 host LOCAL
     |-- 127.0.0.1
        /32 host LOCAL
`

func TestDetectLANIPv4PrefersDefaultRoute(t *testing.T) {
	dir := writeProcNetFixture(t, map[string]string{
		"route":    fixtureRouteDefaultEth0,
		"fib_trie": fixtureFibTrieMultiple,
	})
	if got := detectLANIPv4FromProcNet(dir); got != "192.168.1.50" {
		t.Fatalf("detectLANIPv4FromProcNet = %q, want 192.168.1.50", got)
	}
}

func TestDetectLANIPv4SkipsVirtualDefaultRoute(t *testing.T) {
	dir := writeProcNetFixture(t, map[string]string{
		"route": `Iface	Destination	Gateway 	Flags	RefCnt	Use	Metric	Mask		MTU	Window	IRTT
wg0	00000000	0101A8C0	0003	0	0	50	00000000	0	0	0
eth0	0001A8C0	00000000	0001	0	0	100	00FFFFFF	0	0	0
`,
		"fib_trie": fixtureFibTrieMultiple,
	})
	if got := detectLANIPv4FromProcNet(dir); got != "192.168.1.50" {
		t.Fatalf("detectLANIPv4FromProcNet = %q, want 192.168.1.50", got)
	}
}

func TestDetectLANIPv4WorksWithoutDefaultRoute(t *testing.T) {
	dir := writeProcNetFixture(t, map[string]string{
		"route": `Iface	Destination	Gateway 	Flags	RefCnt	Use	Metric	Mask		MTU	Window	IRTT
eth0	0001A8C0	00000000	0001	0	0	100	00FFFFFF	0	0	0
`,
		"fib_trie": fixtureFibTrieMultiple,
	})
	if got := detectLANIPv4FromProcNet(dir); got != "192.168.1.50" {
		t.Fatalf("detectLANIPv4FromProcNet = %q, want 192.168.1.50", got)
	}
}

func TestDetectLANIPFallsBackToIPv6(t *testing.T) {
	dir := writeProcNetFixture(t, map[string]string{
		"route": `Iface	Destination	Gateway 	Flags	RefCnt	Use	Metric	Mask		MTU	Window	IRTT
eth0	00000000	0101A8C0	0003	0	0	100	00000000	0	0	0
`,
		"fib_trie": `Main:
  +-- 127.0.0.1
     /32 host LOCAL
`,
		"if_inet6": `fe800000000000000000000000000001 02 40 20 80  eth0
fd000000000000000000000000000005 02 40 00 80  eth0
00000000000000000000000000000001 01 80 10 80  lo
`,
	})
	if got := detectLANIPFromProcNet(dir); got != "fd00::5" {
		t.Fatalf("detectLANIPFromProcNet = %q, want fd00::5", got)
	}
}

func TestHostInfoAutoDetectsLANIPAndHonorsOverride(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	e.agent.detectLANIP = func() string { return "192.168.1.42" }

	host := e.agent.Snapshot(ctx).Host
	if host.LANIP != "192.168.1.42" || host.DetectedLANIP != "192.168.1.42" || host.LANIPOverride != "" {
		t.Fatalf("auto-detected host = %+v", host)
	}

	e.sendCommand(700, "cmd-lan-override", "network.set", map[string]any{
		"lan_ip": "10.0.0.9",
	})
	if err := e.agent.PollOnce(ctx); err != nil {
		t.Fatal(err)
	}
	e.results()
	host = e.agent.Snapshot(ctx).Host
	if host.LANIP != "10.0.0.9" || host.LANIPOverride != "10.0.0.9" || host.DetectedLANIP != "192.168.1.42" {
		t.Fatalf("overridden host = %+v", host)
	}

	e.sendCommand(701, "cmd-lan-clear", "network.set", map[string]any{})
	if err := e.agent.PollOnce(ctx); err != nil {
		t.Fatal(err)
	}
	e.results()
	host = e.agent.Snapshot(ctx).Host
	if host.LANIP != "192.168.1.42" || host.LANIPOverride != "" {
		t.Fatalf("cleared host = %+v", host)
	}
}
