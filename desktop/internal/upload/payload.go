package upload

import (
	"time"

	"status-neko/internal/engine"
	"status-neko/internal/model"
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
	Media      *mediaPayload       `json:"media"`
	Resource   *resourcePayload    `json:"resource"`
	Foreground []foregroundPayload `json:"foreground"`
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

type foregroundPayload struct {
	App       string `json:"app"`
	Title     string `json:"title"`
	StartedAt string `json:"startedAt"`
	EndedAt   string `json:"endedAt"`
}

func buildRequest(now time.Time, cfg Config, deviceName, version, platform, mode string, st engine.State, events []model.Event) request {
	if mode != ModeOverwrite {
		mode = ModeMerge
	}
	if version == "" {
		version = "0.2.0"
	}
	payload := desktopPayload{
		Resource: &resourcePayload{
			CPUPct:        st.Resource.CPUPct,
			MemUsedBytes:  st.Resource.MemUsedBytes,
			MemTotalBytes: st.Resource.MemTotalBytes,
			GPUPct:        st.Resource.GPUPct,
			At:            stamp(st.ResourceAt, now),
		},
		Foreground: make([]foregroundPayload, 0),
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
	for _, ev := range events {
		if ev.Kind != model.KindForeground || ev.Foreground == nil {
			continue
		}
		f := ev.Foreground
		payload.Foreground = append(payload.Foreground, foregroundPayload{
			App:       f.App,
			Title:     f.Title,
			StartedAt: stamp(f.StartedAt, now),
			EndedAt:   stamp(f.EndedAt, now),
		})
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
