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

// Endpoint is one upload destination and its token.
type Endpoint struct {
	URL     string `json:"url"`
	Token   string `json:"token"`
	Enabled bool   `json:"enabled"`
}

// UnmarshalJSON treats an endpoint saved without "enabled" as enabled, so
// files written before the flag existed keep uploading.
func (e *Endpoint) UnmarshalJSON(data []byte) error {
	var raw struct {
		URL     string `json:"url"`
		Token   string `json:"token"`
		Enabled *bool  `json:"enabled"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	e.URL = raw.URL
	e.Token = raw.Token
	e.Enabled = raw.Enabled == nil || *raw.Enabled
	return nil
}

// AppRule configures one app's upload: whether it is included and the name
// it is uploaded under. App is the executable base name for apps, or the
// media session's source app ID for media apps.
type AppRule struct {
	App         string `json:"app"`
	DisplayName string `json:"displayName,omitempty"`
	Enabled     bool   `json:"enabled"`
}

// Configured reports whether the rule is kept: enabling the app or giving it
// a display name pins it past the usage retention window.
func (r AppRule) Configured() bool {
	return r.Enabled || strings.TrimSpace(r.DisplayName) != ""
}

// Config is stored as config.json in the app's user data directory.
type Config struct {
	SampleIntervalSec int        `json:"sampleIntervalSec"`
	StartAtLogin      bool       `json:"startAtLogin"`
	RetentionDays     int        `json:"retentionDays"`
	UploadEnabled     bool       `json:"uploadEnabled"`
	UploadEndpoints   []Endpoint `json:"uploadEndpoints"`
	UploadIntervalSec int        `json:"uploadIntervalSec"`
	CustomDeviceName  string     `json:"customDeviceName"`
	AppUploadLimit    int        `json:"appUploadLimit"`
	AppRules          []AppRule  `json:"appRules"`
	MediaAppRules     []AppRule  `json:"mediaAppRules"`
}

// EnabledEndpoints returns the endpoints uploads are sent to.
func (c Config) EnabledEndpoints() []Endpoint {
	out := make([]Endpoint, 0, len(c.UploadEndpoints))
	for _, e := range c.UploadEndpoints {
		if e.Enabled && e.URL != "" {
			out = append(out, e)
		}
	}
	return out
}

// UnmarshalJSON reads the endpoint list and migrates the single
// uploadUrl/uploadToken pair written by earlier versions.
func (c *Config) UnmarshalJSON(data []byte) error {
	type plain Config
	aux := struct {
		*plain
		LegacyURL   string `json:"uploadUrl"`
		LegacyToken string `json:"uploadToken"`
	}{plain: (*plain)(c)}
	if err := json.Unmarshal(data, &aux); err != nil {
		return err
	}
	if len(c.UploadEndpoints) == 0 && (aux.LegacyURL != "" || aux.LegacyToken != "") {
		c.UploadEndpoints = []Endpoint{{URL: aux.LegacyURL, Token: aux.LegacyToken, Enabled: true}}
	}
	return nil
}

// Default returns a config for this machine.
func Default() Config {
	c := Config{
		SampleIntervalSec: 15,
		RetentionDays:     7,
		UploadIntervalSec: 60,
		AppUploadLimit:    5,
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
	c.CustomDeviceName = strings.TrimSpace(c.CustomDeviceName)
	endpoints := make([]Endpoint, 0, len(c.UploadEndpoints))
	for _, e := range c.UploadEndpoints {
		e.URL = strings.TrimSpace(e.URL)
		e.Token = strings.TrimSpace(e.Token)
		if e.URL == "" && e.Token == "" {
			continue
		}
		endpoints = append(endpoints, e)
	}
	c.UploadEndpoints = endpoints
	if c.UploadIntervalSec == 0 {
		c.UploadIntervalSec = 60
	}
	if c.UploadIntervalSec < 10 {
		c.UploadIntervalSec = 10
	}
	if c.UploadIntervalSec > 3600 {
		c.UploadIntervalSec = 3600
	}
	if c.AppUploadLimit == 0 {
		c.AppUploadLimit = 5
	}
	if c.AppUploadLimit < 1 {
		c.AppUploadLimit = 1
	}
	if c.AppUploadLimit > 100 {
		c.AppUploadLimit = 100
	}
	c.AppRules = normalizeRules(c.AppRules)
	c.MediaAppRules = normalizeRules(c.MediaAppRules)
}

// normalizeRules trims the rules, drops ones that are not configured and
// keeps the last rule for each app.
func normalizeRules(rules []AppRule) []AppRule {
	out := make([]AppRule, 0, len(rules))
	at := make(map[string]int, len(rules))
	for _, r := range rules {
		r.App = strings.TrimSpace(r.App)
		r.DisplayName = strings.TrimSpace(r.DisplayName)
		if r.App == "" || !r.Configured() {
			continue
		}
		if i, ok := at[r.App]; ok {
			out[i] = r
			continue
		}
		at[r.App] = len(out)
		out = append(out, r)
	}
	return out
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
