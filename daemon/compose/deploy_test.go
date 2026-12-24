package compose

import (
	"strings"
	"testing"
)

const portsCompose = `
services:
  web:
    image: nginx:alpine
    ports:
      - "8080:80"
      - "127.0.0.1:8443:443/tcp"
      - target: 9000
        published: "9001"
        protocol: tcp
  api:
    image: whoami
    ports:
      - "80:80"
      - "53:53/udp"
`

func TestNormalizePortOverrides(t *testing.T) {
	in := []PortOverride{
		{ContainerPort: 80, Protocol: "TCP", HostPort: 5255},
		{ContainerPort: 80, Protocol: "", HostPort: 6000, Service: "api"},
		{ContainerPort: 80, Protocol: "tcp", HostPort: 7000, Service: "api"},
		{ContainerPort: 0, HostPort: 8080},
		{ContainerPort: 80, Protocol: "sctp", HostPort: 8080},
		{ContainerPort: 80, HostPort: 70000},
	}
	got := NormalizePortOverrides(in)
	if len(got) != 2 {
		t.Fatalf("normalized = %+v", got)
	}
	if got[0].Service != "" || got[0].HostPort != 5255 || got[0].Protocol != "tcp" {
		t.Errorf("first = %+v", got[0])
	}
	if got[1].Service != "api" || got[1].HostPort != 7000 {
		t.Errorf("second = %+v", got[1])
	}
}

func TestApplyPortOverridesRewritesOnlyRequestedService(t *testing.T) {
	out, err := ApplyPortOverrides([]byte(portsCompose), []PortOverride{
		{Service: "web", ContainerPort: 80, Protocol: "tcp", HostPort: 5255},
		{Service: "web", ContainerPort: 443, Protocol: "tcp", HostPort: 5256},
		{Service: "web", ContainerPort: 9000, Protocol: "tcp", HostPort: 5257},
		{Service: "api", ContainerPort: 53, Protocol: "udp", HostPort: 5258},
	})
	if err != nil {
		t.Fatal(err)
	}
	text := string(out)
	for _, want := range []string{
		`"5255:80"`,
		`"127.0.0.1:5256:443/tcp"`,
		"published: 5257",
		`"80:80"`,
		`"5258:53/udp"`,
	} {
		if !strings.Contains(text, want) {
			t.Errorf("output missing %q:\n%s", want, text)
		}
	}
	if strings.Contains(text, "5257:9000") {
		t.Errorf("long syntax was not used for target 9000:\n%s", text)
	}
}

func TestApplyPortOverridesLeavesUnrelatedAlone(t *testing.T) {
	out, err := ApplyPortOverrides([]byte(portsCompose), []PortOverride{
		{Service: "web", ContainerPort: 9999, HostPort: 6000},
	})
	if err != nil {
		t.Fatal(err)
	}
	if string(out) != portsCompose {
		t.Fatalf("compose changed unexpectedly:\n%s", out)
	}
}

func TestApplyAndClearExpirationLabelsMapping(t *testing.T) {
	src := `
services:
  web:
    image: nginx
    labels:
      app: demo
  worker:
    image: busybox
`
	out, err := ApplyExpirationLabels([]byte(src), 1800000000)
	if err != nil {
		t.Fatal(err)
	}
	text := string(out)
	if !strings.Contains(text, ExpireAtLabel+": \"1800000000\"") {
		t.Fatalf("expire label missing:\n%s", text)
	}
	if !strings.Contains(text, TemporaryLabel+": \"true\"") {
		t.Fatalf("temporary label missing:\n%s", text)
	}
	if !strings.Contains(text, "app: demo") {
		t.Fatalf("existing label lost:\n%s", text)
	}
	// Re-applying the same expiry must be stable, not keep adding labels.
	again, err := ApplyExpirationLabels(out, 1800000000)
	if err != nil {
		t.Fatal(err)
	}
	if string(again) != text {
		t.Fatalf("second apply changed output:\nfirst:\n%s\nsecond:\n%s", text, again)
	}
	cleared, err := ClearExpirationLabels(out)
	if err != nil {
		t.Fatal(err)
	}
	clean := string(cleared)
	if strings.Contains(clean, ExpireAtLabel) || strings.Contains(clean, TemporaryLabel) {
		t.Fatalf("labels not cleared:\n%s", clean)
	}
	if !strings.Contains(clean, "app: demo") {
		t.Fatalf("other label cleared:\n%s", clean)
	}
	if strings.Contains(clean, "labels") && strings.Count(clean, "labels") > 1 {
		t.Fatalf("worker labels block should be dropped:\n%s", clean)
	}
}

func TestExpirationLabelsSequenceSyntax(t *testing.T) {
	src := `
services:
  web:
    image: nginx
    labels:
      - "app=demo"
      - "yantr.temporary=true"
`
	out, err := ApplyExpirationLabels([]byte(src), 1800000000)
	if err != nil {
		t.Fatal(err)
	}
	text := string(out)
	if !strings.Contains(text, `- "app=demo"`) && !strings.Contains(text, "- app=demo") {
		t.Fatalf("existing sequence label lost:\n%s", text)
	}
	if strings.Count(text, TemporaryLabel) != 1 {
		t.Fatalf("temporary label duplicated:\n%s", text)
	}
	if !strings.Contains(text, ExpireAtLabel+"=1800000000") {
		t.Fatalf("expire label missing:\n%s", text)
	}
	cleared, err := ClearExpirationLabels(out)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(cleared), ExpireAtLabel) || strings.Contains(string(cleared), TemporaryLabel) {
		t.Fatalf("sequence labels not cleared:\n%s", cleared)
	}
}
