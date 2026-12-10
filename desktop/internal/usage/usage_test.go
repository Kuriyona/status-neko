package usage

import (
	"path/filepath"
	"testing"
	"time"
)

func TestTouchPruneAndReload(t *testing.T) {
	path := filepath.Join(t.TempDir(), "app-usage.json")
	s, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	old := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	recent := old.Add(48 * time.Hour)
	if err := s.Touch("old.exe", `C:\old.exe`, old); err != nil {
		t.Fatal(err)
	}
	if err := s.Touch("new.exe", `C:\new.exe`, recent); err != nil {
		t.Fatal(err)
	}
	// An older use must not replace a newer one.
	if err := s.Touch("new.exe", `C:\new.exe`, old); err != nil {
		t.Fatal(err)
	}

	reloaded, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	apps := reloaded.Snapshot()
	if got := apps["new.exe"].LastUsedAt; !got.Equal(recent) {
		t.Fatalf("new.exe lastUsedAt = %v, want %v", got, recent)
	}
	if len(apps) != 2 {
		t.Fatalf("apps = %+v", apps)
	}

	n, err := reloaded.Prune(old.Add(time.Hour), nil)
	if err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("pruned %d, want 1", n)
	}
	if _, ok := reloaded.Snapshot()["old.exe"]; ok {
		t.Fatal("old.exe survived the prune")
	}
}

func TestPruneKeepsConfiguredApps(t *testing.T) {
	path := filepath.Join(t.TempDir(), "app-usage.json")
	s, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	old := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	for _, app := range []string{"pinned.exe", "loose.exe"} {
		if err := s.Touch(app, `C:\`+app, old); err != nil {
			t.Fatal(err)
		}
	}
	n, err := s.Prune(old.Add(time.Hour), func(app string) bool { return app == "pinned.exe" })
	if err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("pruned %d, want 1", n)
	}
	apps := s.Snapshot()
	if _, ok := apps["pinned.exe"]; !ok {
		t.Fatal("configured app was pruned")
	}
	if _, ok := apps["loose.exe"]; ok {
		t.Fatal("unconfigured app survived the prune")
	}
}
