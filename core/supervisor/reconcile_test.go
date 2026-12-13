package supervisor

import "testing"

func TestFilterCreatedServices(t *testing.T) {
	isRunning := func(project string) bool { return project == "immich" }
	isStopped := func(project, service string) bool {
		return project == "immich" && service == "redis"
	}

	t.Run("only created containers of running stacks that are not stopped", func(t *testing.T) {
		cands := []createdCandidate{
			{project: "immich", service: "server", state: "created"},
			{project: "immich", service: "database", state: "created"},
			{project: "immich", service: "redis", state: "created"},      // intentionally stopped
			{project: "immich", service: "worker", state: "exited"},      // watchdog's domain
			{project: "immich", service: "proxy", state: "running"},      // already up
			{project: "jellyfin", service: "jellyfin", state: "created"}, // stack desired-stopped
			{project: "", service: "orphan", state: "created"},           // no project label
			{project: "immich", service: "", state: "created"},           // no service label
		}
		got := filterCreatedServices(cands, isRunning, isStopped)
		if len(got) != 1 {
			t.Fatalf("expected only immich, got %v", got)
		}
		svcs := got["immich"]
		if len(svcs) != 2 || svcs[0] != "database" || svcs[1] != "server" {
			t.Fatalf("expected [database server] sorted, got %v", svcs)
		}
	})

	t.Run("duplicates collapse", func(t *testing.T) {
		cands := []createdCandidate{
			{project: "immich", service: "server", state: "created"},
			{project: "immich", service: "server", state: "created"},
		}
		got := filterCreatedServices(cands, isRunning, isStopped)
		if len(got["immich"]) != 1 {
			t.Fatalf("expected one server entry, got %v", got)
		}
	})

	t.Run("nothing stuck yields empty result", func(t *testing.T) {
		got := filterCreatedServices(nil, isRunning, isStopped)
		if len(got) != 0 {
			t.Fatalf("expected empty, got %v", got)
		}
	})
}
