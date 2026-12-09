// Package config loads and saves the user's settings as JSON.
package config

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// Config is stored as config.json in the app's user data directory.
type Config struct {
	SampleIntervalSec int    `json:"sampleIntervalSec"`
	StartAtLogin      bool   `json:"startAtLogin"`
	RetentionDays     int    `json:"retentionDays"`
	UploadEnabled     bool   `json:"uploadEnabled"`
	UploadURL         string `json:"uploadUrl"`
	UploadToken       string `json:"uploadToken"`
	UploadIntervalSec int    `json:"uploadIntervalSec"`
	CustomDeviceName  string `json:"customDeviceName"`
}

// Default returns a config for this machine.
func Default() Config {
	c := Config{
		SampleIntervalSec: 15,
		RetentionDays:     7,
		UploadIntervalSec: 60,
	}
	c.Normalize()
	return c
}

// Load reads path, or returns Default when the file does not exist yet.
func Load(path string) (Config, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return Default(), nil
	}
	if err != nil {
		return Config{}, err
	}
	var c Config
	if err := json.Unmarshal(data, &c); err != nil {
		return Config{}, err
	}
	c.Normalize()
	return c, nil
}

// Normalize fills in values a hand-edited file may be missing and clamps the
// intervals so a bad value cannot spin the collectors.
func (c *Config) Normalize() {
	if c.SampleIntervalSec < 2 {
		c.SampleIntervalSec = 15
	}
	if c.SampleIntervalSec > 3600 {
		c.SampleIntervalSec = 3600
	}
	if c.RetentionDays < 1 {
		c.RetentionDays = 7
	}
	if c.RetentionDays > 365 {
		c.RetentionDays = 365
	}
	c.UploadURL = strings.TrimSpace(c.UploadURL)
	c.UploadToken = strings.TrimSpace(c.UploadToken)
	c.CustomDeviceName = strings.TrimSpace(c.CustomDeviceName)
	if c.UploadIntervalSec == 0 {
		c.UploadIntervalSec = 60
	}
	if c.UploadIntervalSec < 10 {
		c.UploadIntervalSec = 10
	}
	if c.UploadIntervalSec > 3600 {
		c.UploadIntervalSec = 3600
	}
}

// Save writes the config atomically with owner-only permissions.
func (c Config) Save(path string) error {
	c.Normalize()
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".config-*.json")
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
	return os.Rename(name, path)
}
