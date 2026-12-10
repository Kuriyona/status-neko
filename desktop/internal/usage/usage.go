// Package usage persists the last time each app was used, with the
// executable path needed to tell system apps apart when uploading.
package usage

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// Entry is one app's last use.
type Entry struct {
	Path       string    `json:"path"`
	LastUsedAt time.Time `json:"lastUsedAt"`
}

// Store is an in-memory map backed by a JSON file. Safe for concurrent use.
type Store struct {
	mu   sync.Mutex
	path string
	apps map[string]Entry
}

// New returns an empty store that saves to path.
func New(path string) *Store {
	return &Store{path: path, apps: map[string]Entry{}}
}

// Load reads path into a store. A missing, unreadable or malformed file
// yields an empty store rather than a failure, so it never blocks startup.
func Load(path string) (*Store, error) {
	s := New(path)
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return s, err
	}
	var file struct {
		Apps map[string]Entry `json:"apps"`
	}
	if err := json.Unmarshal(data, &file); err != nil {
		return s, err
	}
	if file.Apps != nil {
		s.apps = file.Apps
	}
	return s, nil
}

// Touch records that app, at exePath, was last used at. Only a newer time
// replaces the entry, and the file is rewritten only when something changed.
func (s *Store) Touch(app, exePath string, at time.Time) error {
	if app == "" || at.IsZero() {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if cur, ok := s.apps[app]; ok && !at.After(cur.LastUsedAt) {
		return nil
	}
	s.apps[app] = Entry{Path: exePath, LastUsedAt: at}
	return s.saveLocked()
}

// Snapshot returns a copy of every entry.
func (s *Store) Snapshot() map[string]Entry {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make(map[string]Entry, len(s.apps))
	for app, entry := range s.apps {
		out[app] = entry
	}
	return out
}

// Prune drops entries last used before cutoff, unless keep reports that the
// app must be retained, and reports how many went.
func (s *Store) Prune(cutoff time.Time, keep func(app string) bool) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := 0
	for app, e := range s.apps {
		if !e.LastUsedAt.Before(cutoff) {
			continue
		}
		if keep != nil && keep(app) {
			continue
		}
		delete(s.apps, app)
		n++
	}
	if n == 0 {
		return 0, nil
	}
	return n, s.saveLocked()
}

func (s *Store) saveLocked() error {
	data, err := json.MarshalIndent(struct {
		Apps map[string]Entry `json:"apps"`
	}{Apps: s.apps}, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	dir := filepath.Dir(s.path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".usage-*.json")
	if err != nil {
		return err
	}
	name := tmp.Name()
	defer os.Remove(name)
	if _, err := tmp.Write(data); err != nil {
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
	return os.Rename(name, s.path)
}
