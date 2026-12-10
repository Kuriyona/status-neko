//go:build !windows

package collect

import (
	"time"

	"status-neko/internal/model"
)

// ForegroundCollector is a no-op where the app cannot see the foreground
// window; the panel and the protocol still work.
type ForegroundCollector struct {
	OnUsage func(app, path string, at time.Time)
}

func NewForegroundCollector() *ForegroundCollector { return &ForegroundCollector{} }

func (c *ForegroundCollector) Poll(time.Time) []model.Event { return nil }
func (c *ForegroundCollector) Stop(time.Time) []model.Event { return nil }
func (c *ForegroundCollector) Reset()                       {}

func (c *ForegroundCollector) Live(time.Time) (model.Foreground, bool) {
	return model.Foreground{}, false
}

func (c *ForegroundCollector) Current() (app, path string) { return "", "" }
