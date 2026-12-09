//go:build !windows

package collect

import "status-neko/internal/model"

// MediaCollector reads no media information where SMTC does not exist.
type MediaCollector struct{}

func NewMediaCollector() *MediaCollector { return &MediaCollector{} }

func (c *MediaCollector) Sample() *model.Media { return nil }
