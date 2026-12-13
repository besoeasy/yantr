package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestServiceNameFromContainerName(t *testing.T) {
	tests := []struct {
		project string
		name    string
		want    string
	}{
		{"immich", "immich-server-1", "server"},
		{"immich", "/immich_server_1", "server"},
		{"immich", "immich-server", "server"},
		{"my-app", "my-app-web-ui-2", "web-ui"},
		{"immich", "jellyfin-1", ""},
		{"immich", "", ""},
	}
	for _, tc := range tests {
		if got := serviceNameFromContainerName(tc.project, tc.name); got != tc.want {
			t.Errorf("serviceNameFromContainerName(%q, %q) = %q, want %q", tc.project, tc.name, got, tc.want)
		}
	}
}

func TestDeclaredStackServices(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "compose.yml")
	body := "services:\n" +
		"  web:\n    image: example/web:latest\n" +
		"  database:\n    image: example/db:latest\n" +
		"  debugui:\n    image: example/debug:latest\n    profiles: [debug]\n"
	if err := os.WriteFile(path, []byte(body), 0644); err != nil {
		t.Fatal(err)
	}
	got := declaredStackServices(path)
	if len(got) != 2 || got[0] != "database" || got[1] != "web" {
		t.Fatalf("expected [database web] (profiled debugui excluded), got %v", got)
	}
	if got := declaredStackServices(filepath.Join(dir, "missing.yml")); got != nil {
		t.Fatalf("expected nil for missing file, got %v", got)
	}
}
