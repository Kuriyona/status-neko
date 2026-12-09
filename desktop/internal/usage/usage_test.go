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

	n, err := reloaded.Prune(old.Add(time.Hour))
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
