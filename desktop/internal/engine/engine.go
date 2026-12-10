// Package engine runs the collectors and the journal, and publishes a
// snapshot of the current state for the panel.
package engine

import (
	"context"
	"log"
	"sync"
	"time"

	"status-neko/internal/collect"
	"status-neko/internal/config"
	"status-neko/internal/model"
	"status-neko/internal/store"
	"status-neko/internal/usage"
)

const pruneInterval = 6 * time.Hour

// State is everything the management panel shows. It is comparable, so
// setting it wakes the view only when something actually changed.
type State struct {
	Collecting     bool
	Resource       model.Resource
	ResourceAt     time.Time
	Media          model.Media
	HasMedia       bool
	MediaAt        time.Time
	Foreground     model.Foreground
	HasForeground  bool
	ForegroundPath string
	LastError      string
}

// Engine owns the collectors and the store. Its methods are
// safe to call from the UI thread; long work runs in its own goroutines.
type Engine struct {
	cfgPath    string
	store      *store.Store
	usage      *usage.Store
	mediaUsage *usage.Store
	ctx        context.Context
	cancel     context.CancelFunc
	wg         sync.WaitGroup

	mu         sync.Mutex
	cfg        config.Config
	collecting bool
	state      State
	lastMedia  *model.Media
	emit       func(State)

	res   *collect.ResourceCollector
	media *collect.MediaCollector
	fg    *collect.ForegroundCollector
}

// New prepares an engine. Call Start to begin collecting. mediaUsage tracks
// apps seen publishing a media session; usage tracks foreground apps.
func New(cfgPath string, cfg config.Config, st *store.Store, us, mediaUsage *usage.Store) *Engine {
	ctx, cancel := context.WithCancel(context.Background())
	e := &Engine{
		cfgPath:    cfgPath,
		store:      st,
		usage:      us,
		mediaUsage: mediaUsage,
		ctx:        ctx,
		cancel:     cancel,
		cfg:        cfg,
		collecting: true,
		res:        collect.NewResourceCollector(),
		media:      collect.NewMediaCollector(),
		fg:         collect.NewForegroundCollector(),
	}
	e.fg.OnUsage = func(app, path string, at time.Time) {
		if err := e.usage.Touch(app, path, at); err != nil {
			log.Printf("status-neko: app usage: %v", err)
		}
	}
	e.state = State{Collecting: true}
	return e
}

// SetEmitter sets the snapshot callback. It runs on an engine goroutine.
func (e *Engine) SetEmitter(fn func(State)) {
	e.mu.Lock()
	e.emit = fn
	e.mu.Unlock()
	e.publish(e.snapshot())
}

// Start launches the sampler, foreground watcher and pruner.
func (e *Engine) Start() {
	e.wg.Add(3)
	go e.sampleLoop()
	go e.foregroundLoop()
	go e.pruneLoop()
}

// Stop ends all goroutines and flushes the foreground session to disk.
func (e *Engine) Stop() {
	for _, ev := range e.fg.Stop(time.Now()) {
		e.record(ev)
	}
	e.cancel()
	e.wg.Wait()
}

// State returns the current snapshot.
func (e *Engine) State() State { return e.snapshot() }

// Usage returns a copy of the per-app last-used map.
func (e *Engine) Usage() map[string]usage.Entry { return e.usage.Snapshot() }

// MediaUsage returns a copy of the per-media-app last-used map.
func (e *Engine) MediaUsage() map[string]usage.Entry { return e.mediaUsage.Snapshot() }

// Config returns a copy of the current settings.
func (e *Engine) Config() config.Config {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.cfg
}

// SetConfig validates, persists and applies new settings.
func (e *Engine) SetConfig(cfg config.Config) error {
	cfg.Normalize()
	if err := cfg.Save(e.cfgPath); err != nil {
		return err
	}
	e.mu.Lock()
	e.cfg = cfg
	e.mu.Unlock()
	e.publish(e.snapshot())
	return nil
}

// Collecting reports whether sampling is currently on.
func (e *Engine) Collecting() bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.collecting
}

// SetCollecting pauses or resumes sampling.
func (e *Engine) SetCollecting(on bool) {
	e.mu.Lock()
	if e.collecting == on {
		e.mu.Unlock()
		return
	}
	e.collecting = on
	e.mu.Unlock()
	if on {
		e.fg.Reset()
		e.mu.Lock()
		e.state.Collecting = true
		e.mu.Unlock()
		e.publish(e.snapshot())
		return
	}
	now := time.Now()
	for _, ev := range e.fg.Stop(now) {
		e.record(ev)
	}
	e.mu.Lock()
	e.state.Collecting = false
	e.state.HasForeground = false
	e.state.Foreground = model.Foreground{}
	e.state.ForegroundPath = ""
	e.mu.Unlock()
	e.publish(e.snapshot())
}

// ToggleCollecting flips sampling and returns the new state.
func (e *Engine) ToggleCollecting() bool {
	on := !e.Collecting()
	e.SetCollecting(on)
	return on
}

func (e *Engine) sampleLoop() {
	defer e.wg.Done()
	timer := time.NewTimer(0)
	defer timer.Stop()
	for {
		select {
		case <-e.ctx.Done():
			return
		case <-timer.C:
			if e.Collecting() {
				e.sampleOnce()
			}
			timer.Reset(e.sampleDelay())
		}
	}
}

func (e *Engine) sampleOnce() {
	now := time.Now()
	res := e.res.Sample()
	e.record(model.Event{Kind: model.KindResource, At: now, Resource: &res})
	e.applyMedia(now, e.media.Sample())
	fg, hasFG := e.fg.Live(now)
	_, fgPath := e.fg.Current()
	e.mu.Lock()
	e.state.Resource = res
	e.state.ResourceAt = now
	e.state.Foreground = fg
	e.state.HasForeground = hasFG
	e.state.ForegroundPath = fgPath
	e.mu.Unlock()
	e.publish(e.snapshot())
}

func (e *Engine) applyMedia(now time.Time, media *model.Media) {
	var event *model.Media
	e.mu.Lock()
	switch {
	case media == nil && e.lastMedia != nil:
		event = &model.Media{Status: "closed"}
		e.lastMedia = nil
	case media != nil && (e.lastMedia == nil || *e.lastMedia != *media):
		cp := *media
		event = &cp
		e.lastMedia = &cp
	}
	e.state.HasMedia = media != nil
	if media != nil {
		e.state.Media = *media
	} else {
		e.state.Media = model.Media{}
	}
	e.state.MediaAt = now
	e.mu.Unlock()

	if media != nil && media.App != "" {
		if err := e.mediaUsage.Touch(media.App, "", now); err != nil {
			log.Printf("status-neko: media app usage: %v", err)
		}
	}

	if event != nil {
		e.record(model.Event{Kind: model.KindMedia, At: now, Media: event})
	}
}

func (e *Engine) foregroundLoop() {
	defer e.wg.Done()
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-e.ctx.Done():
			return
		case now := <-ticker.C:
			if !e.Collecting() {
				continue
			}
			for _, ev := range e.fg.Poll(now) {
				e.record(ev)
			}
			fg, has := e.fg.Live(now)
			_, fgPath := e.fg.Current()
			e.mu.Lock()
			e.state.Foreground = fg
			e.state.HasForeground = has
			e.state.ForegroundPath = fgPath
			e.mu.Unlock()
			e.publish(e.snapshot())
		}
	}
}

func (e *Engine) pruneLoop() {
	defer e.wg.Done()
	prune := func() {
		cfg := e.Config()
		cutoff := time.Now().AddDate(0, 0, -cfg.RetentionDays)
		if n, err := e.store.Prune(cutoff); err != nil {
			log.Printf("status-neko: prune: %v", err)
		} else if n > 0 {
			log.Printf("status-neko: pruned %d old events", n)
		}
		if n, err := e.usage.Prune(cutoff, keepConfigured(cfg.AppRules)); err != nil {
			log.Printf("status-neko: prune app usage: %v", err)
		} else if n > 0 {
			log.Printf("status-neko: pruned %d expired apps", n)
		}
		if n, err := e.mediaUsage.Prune(cutoff, keepConfigured(cfg.MediaAppRules)); err != nil {
			log.Printf("status-neko: prune media app usage: %v", err)
		} else if n > 0 {
			log.Printf("status-neko: pruned %d expired media apps", n)
		}
	}
	prune()
	ticker := time.NewTicker(pruneInterval)
	defer ticker.Stop()
	for {
		select {
		case <-e.ctx.Done():
			return
		case <-ticker.C:
			prune()
		}
	}
}

// keepConfigured returns a usage prune predicate that retains apps whose
// rules are still configured.
func keepConfigured(rules []config.AppRule) func(string) bool {
	keep := make(map[string]bool, len(rules))
	for _, r := range rules {
		if r.Configured() {
			keep[r.App] = true
		}
	}
	return func(app string) bool { return keep[app] }
}

func (e *Engine) record(ev model.Event) {
	if ev.At.IsZero() {
		ev.At = time.Now()
	}
	if _, err := e.store.Append(ev); err != nil {
		log.Printf("status-neko: store: %v", err)
		e.mu.Lock()
		e.state.LastError = "本地存储写入失败: " + err.Error()
		e.mu.Unlock()
		return
	}
}

func (e *Engine) sampleDelay() time.Duration {
	d := time.Duration(e.Config().SampleIntervalSec) * time.Second
	if d < 2*time.Second {
		d = 2 * time.Second
	}
	return d
}

func (e *Engine) snapshot() State {
	e.mu.Lock()
	defer e.mu.Unlock()
	s := e.state
	s.Collecting = e.collecting
	return s
}

func (e *Engine) publish(st State) {
	e.mu.Lock()
	fn := e.emit
	e.mu.Unlock()
	if fn != nil {
		fn(st)
	}
}
