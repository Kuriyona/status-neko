package upload

import (
	"os"
	"path/filepath"
	"strings"
	"time"

	"status-neko/internal/engine"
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
		Apps: make(map[string]string, len(apps)),
	}
	if st.HasMedia {
		payload.Media = &mediaPayload{
			App:    st.Media.App,
			Title:  st.Media.Title,
			Artist: st.Media.Artist,
			Album:  st.Media.Album,
			Status: st.Media.Status,
			At:     stamp(st.MediaAt, now),
		}
	}
	root := systemRoot()
	for app, entry := range apps {
		if app == "" || isSystemPath(root, entry.Path) {
			continue
		}
		payload.Apps[app] = stamp(entry.LastUsedAt, now)
	}
	// The app in the foreground is being used right now; it counts as used at
	// upload time even though its session has not closed yet, and is included
	// even when the local usage map has no entry for it.
	if st.HasForeground && st.Foreground.App != "" && !isSystemPath(root, st.ForegroundPath) {
		payload.Apps[st.Foreground.App] = now.Format(time.RFC3339)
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

func stamp(t, fallback time.Time) string {
	if t.IsZero() {
		t = fallback
	}
	return t.Format(time.RFC3339)
}

// systemRoot returns the Windows directory, used to tell system apps apart
// when uploading.
func systemRoot() string {
	root := strings.TrimSpace(os.Getenv("SystemRoot"))
	if root == "" {
		root = `C:\Windows`
	}
	return strings.TrimRight(root, `\/`)
}

// isSystemPath reports whether an executable lives under the Windows
// directory, including the \SystemRoot and \Device\HarddiskVolumeN forms some
// system processes report instead of a drive letter.
func isSystemPath(root, exePath string) bool {
	p := strings.ToLower(normalizeExePath(exePath))
	if p == "" {
		return false
	}
	if strings.HasPrefix(p, `\systemroot\`) {
		return true
	}
	if strings.HasPrefix(p, `\device\harddiskvolume`) {
		return strings.Contains(p, `\windows\`)
	}
	r := strings.ToLower(filepath.Clean(root))
	return p == r || strings.HasPrefix(p, r+`\`)
}

func normalizeExePath(p string) string {
	p = strings.TrimSpace(p)
	p = strings.TrimPrefix(p, `\\?\`)
	p = strings.TrimPrefix(p, `\??\`)
	return p
}
