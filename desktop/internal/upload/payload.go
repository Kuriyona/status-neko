package upload

import (
	"slices"
	"strings"
	"time"

	"status-neko/internal/config"
	"status-neko/internal/engine"
	"status-neko/internal/model"
	"status-neko/internal/usage"
)

type request struct {
	SchemaVersion int            `json:"schemaVersion"`
	Client        string         `json:"client"`
	Version       string         `json:"version"`
	Platform      string         `json:"platform"`
	DeviceName    string         `json:"deviceName"`
	CustomName    string         `json:"customName,omitempty"`
	SentAt        string         `json:"sentAt"`
	Mode          string         `json:"mode"`
	Payload       desktopPayload `json:"payload"`
}

type desktopPayload struct {
	Media    *mediaPayload     `json:"media"`
	Resource *resourcePayload  `json:"resource"`
	Apps     map[string]string `json:"apps"`
}

type mediaPayload struct {
	App    string `json:"app"`
	Title  string `json:"title"`
	Artist string `json:"artist"`
	Album  string `json:"album"`
	Status string `json:"status"`
	At     string `json:"at"`
}

type resourcePayload struct {
	CPUPct        float64 `json:"cpuPct"`
	MemUsedBytes  uint64  `json:"memUsedBytes"`
	MemTotalBytes uint64  `json:"memTotalBytes"`
	GPUPct        float64 `json:"gpuPct"`
	At            string  `json:"at"`
}

func buildRequest(now time.Time, cfg Config, deviceName, version, platform, mode string, st engine.State, apps map[string]usage.Entry) request {
	if mode != ModeOverwrite {
		mode = ModeMerge
	}
	payload := desktopPayload{
		Resource: &resourcePayload{
			CPUPct:        st.Resource.CPUPct,
			MemUsedBytes:  st.Resource.MemUsedBytes,
			MemTotalBytes: st.Resource.MemTotalBytes,
			GPUPct:        st.Resource.GPUPct,
			At:            stamp(st.ResourceAt, now),
		},
		Apps: selectApps(now, cfg, st, apps),
	}
	if st.HasMedia {
		if rule, ok := ruleFor(cfg.MediaAppRules, st.Media.App); ok && rule.Enabled {
			app := rule.DisplayName
			if app == "" {
				app = model.MediaAppName(st.Media.App)
			}
			payload.Media = &mediaPayload{
				App:    app,
				Title:  st.Media.Title,
				Artist: st.Media.Artist,
				Album:  st.Media.Album,
				Status: st.Media.Status,
				At:     stamp(st.MediaAt, now),
			}
		}
	}
	return request{
		SchemaVersion: SchemaVersion,
		Client:        Client,
		Version:       version,
		Platform:      platform,
		DeviceName:    deviceName,
		CustomName:    cfg.CustomName,
		SentAt:        now.Format(time.RFC3339),
		Mode:          mode,
		Payload:       payload,
	}
}

// selectApps maps the latest used enabled apps to display names, newest
// first, capped at the configured limit. Apps sharing a display name are one
// entry, with the newest use.
func selectApps(now time.Time, cfg Config, st engine.State, apps map[string]usage.Entry) map[string]string {
	limit := cfg.AppUploadLimit
	if limit <= 0 {
		limit = 5
	}
	rules := ruleIndex(cfg.AppRules)
	seen := make(map[string]usage.Entry, len(apps))
	for app, entry := range apps {
		if app == "" {
			continue
		}
		if rule, ok := rules[app]; ok && rule.Enabled {
			seen[app] = entry
		}
	}
	// The app in the foreground is being used right now, even though its
	// session has not closed and the usage map may have no entry for it.
	if st.HasForeground && st.Foreground.App != "" {
		if rule, ok := rules[st.Foreground.App]; ok && rule.Enabled {
			seen[st.Foreground.App] = usage.Entry{LastUsedAt: now}
		}
	}
	latest := make(map[string]time.Time, len(seen))
	for app, entry := range seen {
		name := displayName(rules[app], app)
		at := entry.LastUsedAt
		if at.IsZero() {
			at = now
		}
		if at.After(latest[name]) {
			latest[name] = at
		}
	}
	out := make(map[string]string, min(limit, len(latest)))
	name := make([]string, 0, len(latest))
	for n := range latest {
		name = append(name, n)
	}
	slices.SortFunc(name, func(a, b string) int {
		if !latest[a].Equal(latest[b]) {
			if latest[a].After(latest[b]) {
				return -1
			}
			return 1
		}
		return strings.Compare(a, b)
	})
	for _, n := range name {
		if len(out) >= limit {
			break
		}
		out[n] = latest[n].Format(time.RFC3339)
	}
	return out
}

// ruleIndex maps app names to their rules, the last rule winning.
func ruleIndex(rules []config.AppRule) map[string]config.AppRule {
	out := make(map[string]config.AppRule, len(rules))
	for _, r := range rules {
		out[r.App] = r
	}
	return out
}

// ruleFor returns the configured rule for app.
func ruleFor(rules []config.AppRule, app string) (config.AppRule, bool) {
	for _, r := range rules {
		if r.App == app {
			return r, true
		}
	}
	return config.AppRule{}, false
}

// displayName is the name an app uploads under: its configured name, else
// the app's own name.
func displayName(rule config.AppRule, app string) string {
	if rule.DisplayName != "" {
		return rule.DisplayName
	}
	return app
}

func stamp(t, fallback time.Time) string {
	if t.IsZero() {
		t = fallback
	}
	return t.Format(time.RFC3339)
}
