//go:build windows

package collect

import (
	"path/filepath"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"status-neko/internal/model"
)

const minForegroundSegment = time.Second

var (
	user32               = windows.NewLazySystemDLL("user32.dll")
	procGetWindowTextW   = user32.NewProc("GetWindowTextW")
	procGetWindowTextLen = user32.NewProc("GetWindowTextLengthW")
)

type fgSession struct {
	app   string
	path  string
	pid   uint32
	title string
	start time.Time
}

// ForegroundCollector tracks the foreground window over time and emits one
// non-overlapping interval per app session. The engine calls Poll about once
// a second and Stop when collection pauses, so a session stays open until the
// window changes.
type ForegroundCollector struct {
	mu  sync.Mutex
	cur *fgSession

	// OnUsage reports a finished session, including ones too short to be
	// kept as journal events. It runs with the collector locked.
	OnUsage func(app, path string, at time.Time)
}

// NewForegroundCollector returns a collector with no open session.
func NewForegroundCollector() *ForegroundCollector { return &ForegroundCollector{} }

// Poll refreshes the current session and closes the previous one on a switch.
func (c *ForegroundCollector) Poll(now time.Time) []model.Event {
	app, exePath, pid, title := foregroundWindow()
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.cur == nil {
		if app != "" {
			c.cur = &fgSession{app: app, path: exePath, pid: pid, title: title, start: now}
		}
		return nil
	}
	if app == c.cur.app && pid == c.cur.pid {
		if title != "" {
			c.cur.title = title
		}
		return nil
	}
	events := c.closeLocked(now)
	if app != "" {
		c.cur = &fgSession{app: app, path: exePath, pid: pid, title: title, start: now}
	}
	return events
}

// Stop closes the running session without extending the next one over a
// pause.
func (c *ForegroundCollector) Stop(now time.Time) []model.Event {
	c.mu.Lock()
	defer c.mu.Unlock()
	events := c.closeLocked(now)
	c.cur = nil
	return events
}

// Reset drops any session, as on resuming after a pause.
func (c *ForegroundCollector) Reset() {
	c.mu.Lock()
	c.cur = nil
	c.mu.Unlock()
}

// Current reports the executable base name and path of the session in
// progress, or empty strings when no session is open.
func (c *ForegroundCollector) Current() (app, path string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.cur == nil {
		return "", ""
	}
	return c.cur.app, c.cur.path
}

// Live describes the session in progress for the management panel.
func (c *ForegroundCollector) Live(now time.Time) (model.Foreground, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.cur == nil {
		return model.Foreground{}, false
	}
	return model.Foreground{
		App:        c.cur.app,
		PID:        c.cur.pid,
		Title:      c.cur.title,
		StartedAt:  c.cur.start,
		EndedAt:    now,
		DurationMs: now.Sub(c.cur.start).Milliseconds(),
	}, true
}

func (c *ForegroundCollector) closeLocked(end time.Time) []model.Event {
	s := c.cur
	c.cur = nil
	if s == nil {
		return nil
	}
	if s.app != "" && c.OnUsage != nil {
		c.OnUsage(s.app, s.path, end)
	}
	duration := end.Sub(s.start)
	if duration < minForegroundSegment {
		return nil
	}
	return []model.Event{{
		Kind: model.KindForeground,
		At:   end,
		Foreground: &model.Foreground{
			App:        s.app,
			PID:        s.pid,
			Title:      s.title,
			StartedAt:  s.start,
			EndedAt:    end,
			DurationMs: duration.Milliseconds(),
		},
	}}
}

func foregroundWindow() (app, path string, pid uint32, title string) {
	hwnd := windows.GetForegroundWindow()
	if hwnd == 0 {
		return "", "", 0, ""
	}
	title = windowTitle(hwnd)
	if _, err := windows.GetWindowThreadProcessId(hwnd, &pid); err != nil || pid == 0 {
		app, path = exeName(hwnd, 0)
		return app, path, 0, title
	}
	app, path = exeName(hwnd, pid)
	return app, path, pid, title
}

// exeName returns the process's executable base name and full path.
func exeName(hwnd windows.HWND, pid uint32) (app, path string) {
	if pid == 0 {
		if _, err := windows.GetWindowThreadProcessId(hwnd, &pid); err != nil || pid == 0 {
			return "", ""
		}
	}
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return "", ""
	}
	defer windows.CloseHandle(h)
	buf := make([]uint16, windows.MAX_PATH)
	size := uint32(len(buf))
	if err := windows.QueryFullProcessImageName(h, 0, &buf[0], &size); err != nil || size == 0 {
		return "", ""
	}
	path = syscall.UTF16ToString(buf[:size])
	return filepath.Base(path), path
}

func windowTitle(hwnd windows.HWND) string {
	n, _, _ := procGetWindowTextLen.Call(uintptr(hwnd))
	if n == 0 || n > 4096 {
		return ""
	}
	buf := make([]uint16, n+1)
	procGetWindowTextW.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	return syscall.UTF16ToString(buf)
}
