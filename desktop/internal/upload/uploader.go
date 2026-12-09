// Package upload sends device status to the configured Status Neko server.
package upload

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"status-neko/internal/engine"
	"status-neko/internal/model"
	"status-neko/internal/store"
)

const (
	// Client identifies this client in the request envelope.
	Client = "status-neko-desktop"
	// SchemaVersion is the request schema this client writes.
	SchemaVersion = 1

	// ModeMerge merges the upload into the server's stored device data.
	ModeMerge = "merge"
	// ModeOverwrite replaces the server's stored payload for this device.
	ModeOverwrite = "overwrite"

	maxEvents   = 1000
	httpTimeout = 30 * time.Second
)

// Endpoint is one upload destination.
type Endpoint struct {
	URL   string
	Token string
}

// Config is the upload subset of the app settings.
type Config struct {
	Enabled     bool
	Endpoints   []Endpoint
	IntervalSec int
	CustomName  string
}

// Status is what the panel shows about the uploader.
type Status struct {
	Enabled     bool
	Uploading   bool
	LastSuccess time.Time
	LastError   string
}

// Text renders the status for the panel.
func (s Status) Text() string {
	switch {
	case !s.Enabled:
		return "上传未启用"
	case s.Uploading:
		return "正在上传…"
	case s.LastError != "":
		return "上传失败：" + s.LastError
	case s.LastSuccess.IsZero():
		return "尚未上传"
	default:
		return "上次上传 " + s.LastSuccess.Format("15:04:05")
	}
}

// Uploader periodically posts the current snapshot and newly closed
// foreground intervals. Its methods are safe to call from any goroutine.
type Uploader struct {
	statePath  string
	store      *store.Store
	engine     *engine.Engine
	version    string
	deviceName string
	client     *http.Client

	ctx     context.Context
	cancel  context.CancelFunc
	wg      sync.WaitGroup
	trigger chan string

	mu     sync.Mutex
	cfg    Config
	cursor uint64
	status Status
	emit   func(Status)
}

// New prepares an uploader and restores its cursor. The first run starts at
// the newest local event, so old history is not uploaded.
func New(statePath string, st *store.Store, eng *engine.Engine, version string, cfg Config) (*Uploader, error) {
	cursor, ok := loadCursor(statePath)
	if !ok {
		var err error
		cursor, err = st.LastSeq()
		if err != nil {
			return nil, err
		}
	}
	host, err := os.Hostname()
	if err != nil || host == "" {
		host = "unknown"
	}
	ctx, cancel := context.WithCancel(context.Background())
	return &Uploader{
		statePath:  statePath,
		store:      st,
		engine:     eng,
		version:    version,
		deviceName: host,
		client:     &http.Client{Timeout: httpTimeout},
		ctx:        ctx,
		cancel:     cancel,
		trigger:    make(chan string, 1),
		cfg:        cfg,
		cursor:     cursor,
		status:     Status{Enabled: cfg.Enabled},
	}, nil
}

// Start launches the periodic loop.
func (u *Uploader) Start() {
	u.wg.Add(1)
	go u.loop()
}

// Stop ends the loop and waits for an in-flight request.
func (u *Uploader) Stop() {
	u.cancel()
	u.wg.Wait()
}

// Trigger requests an upload immediately. Only ModeOverwrite replaces the
// server payload; any other value merges.
func (u *Uploader) Trigger(mode string) {
	if mode != ModeOverwrite {
		mode = ModeMerge
	}
	select {
	case u.trigger <- mode:
	default:
		select {
		case <-u.trigger:
		default:
		}
		select {
		case u.trigger <- mode:
		default:
		}
	}
}

// SetConfig applies new settings and publishes the status.
func (u *Uploader) SetConfig(cfg Config) {
	if cfg.IntervalSec < 10 {
		cfg.IntervalSec = 10
	}
	u.mu.Lock()
	wasEnabled := u.cfg.Enabled
	u.cfg = cfg
	u.status.Enabled = cfg.Enabled
	u.mu.Unlock()
	u.publish()
	if cfg.Enabled && !wasEnabled {
		u.Trigger(ModeMerge)
	}
}

// Status returns a copy of the current status.
func (u *Uploader) Status() Status {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.status
}

// SetEmitter sets the status callback. It runs on an uploader goroutine.
func (u *Uploader) SetEmitter(fn func(Status)) {
	u.mu.Lock()
	u.emit = fn
	u.mu.Unlock()
	u.publish()
}

func (u *Uploader) loop() {
	defer u.wg.Done()
	timer := time.NewTimer(u.interval())
	defer timer.Stop()
	for {
		mode := ModeMerge
		select {
		case <-u.ctx.Done():
			return
		case <-timer.C:
		case mode = <-u.trigger:
		}
		u.uploadOnce(mode)
		if !timer.Stop() {
			select {
			case <-timer.C:
			default:
			}
		}
		timer.Reset(u.interval())
	}
}

func (u *Uploader) interval() time.Duration {
	u.mu.Lock()
	sec := u.cfg.IntervalSec
	u.mu.Unlock()
	if sec < 10 {
		sec = 60
	}
	return time.Duration(sec) * time.Second
}

func (u *Uploader) uploadOnce(mode string) {
	u.mu.Lock()
	cfg := u.cfg
	cursor := u.cursor
	u.mu.Unlock()
	if !cfg.Enabled {
		return
	}
	if len(cfg.Endpoints) == 0 {
		u.fail("未启用任何上传端点")
		return
	}

	u.setUploading(true)
	defer u.setUploading(false)

	var events []model.Event
	var err error
	if mode == ModeOverwrite {
		events, err = u.store.After(0, 0)
		events = capForeground(events, maxEvents)
	} else {
		events, err = u.store.After(cursor, maxEvents)
	}
	if err != nil {
		u.fail("读取本地日志失败：" + err.Error())
		return
	}
	now := time.Now()
	body, err := json.Marshal(buildRequest(now, cfg, u.deviceName, u.version, platform(), mode, u.engine.State(), events))
	if err != nil {
		u.fail("构造请求失败：" + err.Error())
		return
	}
	for _, endpoint := range cfg.Endpoints {
		if err := u.post(endpoint, body); err != nil {
			u.fail(err.Error())
			return
		}
	}

	last := cursor
	for _, ev := range events {
		if ev.Seq > last {
			last = ev.Seq
		}
	}
	if err := u.saveCursor(last); err != nil {
		u.fail("保存上传进度失败：" + err.Error())
		return
	}
	u.mu.Lock()
	u.cursor = last
	u.status.LastSuccess = now
	u.status.LastError = ""
	u.mu.Unlock()
	u.publish()
}

// capForeground keeps the newest max foreground intervals and every other
// event; buildRequest then selects only the foreground ones.
func capForeground(events []model.Event, max int) []model.Event {
	count := 0
	for _, ev := range events {
		if ev.Kind == model.KindForeground && ev.Foreground != nil {
			count++
		}
	}
	drop := count - max
	if drop <= 0 {
		return events
	}
	out := make([]model.Event, 0, len(events))
	for _, ev := range events {
		if ev.Kind == model.KindForeground && ev.Foreground != nil && drop > 0 {
			drop--
			continue
		}
		out = append(out, ev)
	}
	return out
}

func (u *Uploader) post(endpoint Endpoint, body []byte) error {
	if strings.TrimSpace(endpoint.URL) == "" {
		return errors.New("未配置上传地址")
	}
	if err := validateURL(endpoint.URL); err != nil {
		return err
	}
	if endpoint.Token == "" {
		return errors.New("未配置 X-Auth-Token")
	}

	ctx, cancel := context.WithTimeout(u.ctx, httpTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint.URL, bytes.NewReader(body))
	if err != nil {
		return errors.New("上传地址无效")
	}
	req.Header.Set("Content-Type", "application/json; charset=utf-8")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("X-Auth-Token", endpoint.Token)
	req.Header.Set("User-Agent", Client+"/"+u.version)

	resp, err := u.client.Do(req)
	if err != nil {
		return fmt.Errorf("网络请求失败：%v", err)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return nil
	}
	return errors.New(apiErrorText(resp.StatusCode, data))
}

func validateURL(raw string) error {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return errors.New("上传地址无效")
	}
	return nil
}

func apiErrorText(status int, body []byte) string {
	var payload struct {
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(body, &payload); err == nil {
		if payload.Error.Message != "" {
			return payload.Error.Message
		}
		if payload.Error.Code != "" {
			return fmt.Sprintf("HTTP %d: %s", status, payload.Error.Code)
		}
	}
	return fmt.Sprintf("HTTP %d", status)
}

func (u *Uploader) setUploading(on bool) {
	u.mu.Lock()
	u.status.Uploading = on
	u.mu.Unlock()
	u.publish()
}

func (u *Uploader) fail(message string) {
	u.mu.Lock()
	u.status.LastError = message
	u.mu.Unlock()
	u.publish()
}

func (u *Uploader) publish() {
	u.mu.Lock()
	fn := u.emit
	st := u.status
	u.mu.Unlock()
	if fn != nil {
		fn(st)
	}
}

type cursorState struct {
	LastSeq uint64 `json:"lastSeq"`
}

func loadCursor(path string) (uint64, bool) {
	data, err := os.ReadFile(path)
	if err != nil {
		return 0, false
	}
	var st cursorState
	if err := json.Unmarshal(data, &st); err != nil {
		return 0, false
	}
	return st.LastSeq, true
}

func (u *Uploader) saveCursor(seq uint64) error {
	data, err := json.Marshal(cursorState{LastSeq: seq})
	if err != nil {
		return err
	}
	data = append(data, '\n')
	dir := filepath.Dir(u.statePath)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".upload-*.json")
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
	return os.Rename(name, u.statePath)
}
