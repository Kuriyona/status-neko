// Package model defines the records status-neko collects.
package model

import (
	"strings"
	"time"
)

// Kind tells what an Event carries.
type Kind string

const (
	KindResource   Kind = "resource"
	KindForeground Kind = "foreground"
	KindMedia      Kind = "media"
)

// Event is one record in the local journal, numbered in sequence order.
// Exactly one of Resource, Foreground and Media is set, matching Kind.
type Event struct {
	Seq        uint64      `json:"seq"`
	Kind       Kind        `json:"kind"`
	At         time.Time   `json:"at"`
	Resource   *Resource   `json:"resource,omitempty"`
	Foreground *Foreground `json:"foreground,omitempty"`
	Media      *Media      `json:"media,omitempty"`
}

// Resource is a point-in-time sample of the machine's usage.
type Resource struct {
	CPUPct        float64 `json:"cpuPct"`
	MemUsedBytes  uint64  `json:"memUsedBytes"`
	MemTotalBytes uint64  `json:"memTotalBytes"`
	MemPct        float64 `json:"memPct"`
	GPUPct        float64 `json:"gpuPct"`
}

// Foreground is one finished interval of a foreground app. Intervals do not
// overlap: a switch closes the previous one at the switch time, and pausing or
// quitting closes the running one, so an interval spans the whole session.
type Foreground struct {
	App        string    `json:"app"`
	PID        uint32    `json:"pid"`
	Title      string    `json:"title"`
	StartedAt  time.Time `json:"startedAt"`
	EndedAt    time.Time `json:"endedAt"`
	DurationMs int64     `json:"durationMs"`
}

// Media is the state of the system's media sessions (SMTC), as last seen.
// Status is one of playing, paused, stopped, opened, changing or closed.
type Media struct {
	App    string `json:"app"`
	Title  string `json:"title"`
	Artist string `json:"artist"`
	Album  string `json:"album"`
	Status string `json:"status"`
}

// MediaAppName shortens a Windows app user model ID to its last segment,
// the readable default name for a media app.
func MediaAppName(app string) string {
	if app == "" {
		return ""
	}
	if i := strings.LastIndexByte(app, '\\'); i >= 0 && i < len(app)-1 {
		app = app[i+1:]
	}
	if i := strings.LastIndexByte(app, '!'); i >= 0 && i < len(app)-1 {
		app = app[i+1:]
	}
	return app
}
