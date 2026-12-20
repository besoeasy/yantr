package compose

import (
	"os"
	"path/filepath"
	"testing"
)

const validCompose = `
x-yantr:
  name: "grafana"
  description: "Self-hosted dashboards and visualization for metrics and logs."
  website: "https://grafana.com/"
  notes:
    - "Create the admin account on first visit."
    - "Add Prometheus as a data source afterwards."
  env_generators:
    GRAFANA_PASSWORD: {length: 24, charset: alnum}
  ports:
    - {port: 3000, protocol: HTTP, show: true, label: "Web UI", service: grafana}

services:
  grafana:
    image: docker.io/grafana/grafana:latest
`

func TestParseValid(t *testing.T) {
	f, err := Parse([]byte(validCompose))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	m := f.Metadata
	if m.Name != "grafana" {
		t.Errorf("name = %q", m.Name)
	}
	if m.Website != "https://grafana.com/" {
		t.Errorf("website = %q", m.Website)
	}
	if len(m.Notes) != 2 {
		t.Errorf("notes = %v", m.Notes)
	}
	gen, ok := m.EnvGenerators["GRAFANA_PASSWORD"]
	if !ok || gen.Length != 24 || gen.Charset != "alnum" {
		t.Errorf("env_generators = %v", m.EnvGenerators)
	}
	if len(m.Ports) != 1 {
		t.Fatalf("ports = %v", m.Ports)
	}
	p := m.Ports[0]
	if p.Port != 3000 || p.Protocol != "HTTP" || !p.Show || p.Label != "Web UI" || p.Service != "grafana" {
		t.Errorf("port = %+v", p)
	}
	if _, ok := f.Services["grafana"]; !ok {
		t.Errorf("service grafana missing")
	}
}

func TestProtocolRequired(t *testing.T) {
	_, err := Parse([]byte(`
x-yantr:
  name: demo
  ports:
    - {port: 8080, show: true, label: Web, service: web}
services:
  web:
    image: nginx
`))
	if err == nil {
		t.Fatal("expected error for missing protocol")
	}
}

func TestPortHiddenByDefault(t *testing.T) {
	f, err := Parse([]byte(`
x-yantr:
  name: demo
  ports:
    - {port: 5432, protocol: TCP, service: db}
services:
  db:
    image: postgres
`))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if f.Metadata.Ports[0].Show {
		t.Errorf("show should default to false")
	}
}

func TestMissingName(t *testing.T) {
	_, err := Parse([]byte(`
x-yantr:
  website: "https://example.com"
services:
  web:
    image: nginx
`))
	if err == nil {
		t.Fatal("expected error for missing name")
	}
}

func TestValidation(t *testing.T) {
	cases := map[string]string{
		"no services": `
x-yantr:
  name: demo
`,
		"unknown service": `
x-yantr:
  name: demo
  ports:
    - {port: 80, service: web}
services:
  app:
    image: nginx
`,
		"bad protocol": `
x-yantr:
  name: demo
  ports:
    - {port: 80, protocol: FTP, service: web}
services:
  web:
    image: nginx
`,
		"port out of range": `
x-yantr:
  name: demo
  ports:
    - {port: 70000, service: web}
services:
  web:
    image: nginx
`,
		"duplicate port": `
x-yantr:
  name: demo
  ports:
    - {port: 80, service: web}
    - {port: 80, service: web}
services:
  web:
    image: nginx
`,
		"missing service on port": `
x-yantr:
  name: demo
  ports:
    - {port: 80}
services:
  web:
    image: nginx
`,
		"bad env generator name": `
x-yantr:
  name: demo
  env_generators:
    "BAD-NAME": {length: 12, charset: alnum}
services:
  web:
    image: nginx
`,
		"zero env generator length": `
x-yantr:
  name: demo
  env_generators:
    PASSWORD: {length: 0, charset: alnum}
services:
  web:
    image: nginx
`,
		"bad env generator charset": `
x-yantr:
  name: demo
  env_generators:
    PASSWORD: {length: 12, charset: emoji}
services:
  web:
    image: nginx
`,
	}
	for name, doc := range cases {
		if _, err := Parse([]byte(doc)); err == nil {
			t.Errorf("%s: expected error", name)
		}
	}
}

func TestTemplatesParse(t *testing.T) {
	matches, err := filepath.Glob(filepath.Join("..", "..", "ui", "public", "templates", "*.yml"))
	if err != nil {
		t.Fatalf("glob templates: %v", err)
	}
	if len(matches) == 0 {
		t.Skip("no templates directory")
	}
	for _, path := range matches {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read %s: %v", path, err)
		}
		if _, err := Parse(data); err != nil {
			t.Errorf("%s: %v", path, err)
		}
	}
}

func TestParseNewMetadataFields(t *testing.T) {
	f, err := Parse([]byte(`
x-yantr:
  name: Grafana
  tags: [monitoring, dashboards, metrics]
  short_description: "Dashboards and alerts for metrics, logs, and traces in one place."
  description: >
    Grafana is an open-source observability platform for visualizing metrics,
    logs, and traces. It connects to popular data sources, builds rich dashboards,
    and sends alerts so teams can monitor systems and applications in real time.
  usecases:
    - "Monitor infrastructure metrics and service health."
    - "Build dashboards for logs and traces."
  website: https://github.com/grafana/grafana
  ports:
    - {port: 3000, protocol: HTTP, show: true, label: Web UI, service: grafana}
services:
  grafana:
    image: docker.io/grafana/grafana:latest
`))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	m := f.Metadata
	if len(m.Tags) != 3 || m.Tags[0] != "monitoring" {
		t.Errorf("tags = %v", m.Tags)
	}
	if m.ShortDescription == "" {
		t.Errorf("short_description empty")
	}
	if len(m.Usecases) != 2 {
		t.Errorf("usecases = %v", m.Usecases)
	}
}

func TestVerify(t *testing.T) {
	good := Metadata{
		Name:             "Grafana",
		Tags:             []string{"monitoring", "dashboards", "metrics"},
		ShortDescription: "Dashboards and alerts for metrics, logs, and traces in one place.",
		Description:      "Grafana is an open-source observability platform for visualizing metrics, logs, and traces. It connects to popular data sources, builds rich dashboards, and sends alerts so teams can monitor systems and applications in real time from a single UI.",
		Usecases:         []string{"Monitor infrastructure metrics and service health.", "Build dashboards for logs and traces."},
		Website:          "https://github.com/grafana/grafana",
	}
	if err := Verify(good); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	oneTag := good
	oneTag.Tags = []string{"monitoring"}
	if err := Verify(oneTag); err != nil {
		t.Fatalf("unexpected error for 1 tag: %v", err)
	}

	bad := []Metadata{
		{Tags: good.Tags, ShortDescription: good.ShortDescription, Description: good.Description, Usecases: good.Usecases, Website: good.Website},
		{Name: good.Name, Tags: []string{}, ShortDescription: good.ShortDescription, Description: good.Description, Usecases: good.Usecases, Website: good.Website},
		{Name: good.Name, Tags: []string{"one", "two", "three", "four"}, ShortDescription: good.ShortDescription, Description: good.Description, Usecases: good.Usecases, Website: good.Website},
		{Name: good.Name, Tags: good.Tags, ShortDescription: "too short", Description: good.Description, Usecases: good.Usecases, Website: good.Website},
		{Name: good.Name, Tags: good.Tags, ShortDescription: good.ShortDescription, Description: "too short", Usecases: good.Usecases, Website: good.Website},
		{Name: good.Name, Tags: good.Tags, ShortDescription: good.ShortDescription, Description: good.Description, Usecases: []string{"one"}, Website: good.Website},
		{Name: good.Name, Tags: good.Tags, ShortDescription: good.ShortDescription, Description: good.Description, Usecases: good.Usecases},
	}
	for i, m := range bad {
		if err := Verify(m); err == nil {
			t.Errorf("bad[%d]: expected error", i)
		}
	}
}
