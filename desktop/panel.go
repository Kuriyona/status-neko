package main

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"status-neko/internal/config"
	"status-neko/internal/engine"
)

var (
	panelRoot = s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Palette.Background))
	panelPage = s.Of(s.Width(s.Fill), s.Padding(18), s.Gap(14))
	titleText = s.Of(s.FontSize(20), s.FontWeight(s.Bold))
	section   = s.Of(s.FontSize(13), s.FontWeight(s.Semibold))
	muted     = s.TextColor(s.Palette.TextMuted)
	small     = s.Of(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
	card      = s.Of(
		s.Width(s.Fill), s.Padding(14), s.Gap(8),
		s.Background(s.Palette.Surface), s.Radius(12),
		s.BorderWidth(1), s.BorderColor(s.Palette.Border),
	)
	danger = s.TextColor(s.Palette.Danger)
	levels = &ui.MeterLevels{Warning: 70, Critical: 90}

	endpointBox = s.Of(
		s.Width(s.Fill), s.Padding(10), s.Gap(6),
		s.Background(s.Palette.Background), s.Radius(10),
		s.BorderWidth(1), s.BorderColor(s.Palette.Border),
	)

	footerBar = s.Of(
		s.Width(s.Fill), s.Padding(12, 18), s.Gap(12),
		s.Background(s.Palette.Surface),
		s.BorderWidth(1, 0, 0, 0), s.BorderColor(s.Palette.Border),
	)
)

// endpointEditor is one editable upload endpoint.
type endpointEditor struct {
	enabled *ui.Signal[bool]
	url     *ui.Signal[string]
	token   *ui.Signal[string]
}

func newEndpointEditor(e config.Endpoint) *endpointEditor {
	return &endpointEditor{
		enabled: ui.NewSignal(e.Enabled),
		url:     ui.NewSignal(e.URL),
		token:   ui.NewSignal(e.Token),
	}
}

// dirtyBaseline is what the editor signals held at the last save, so the
// footer can tell unsaved edits from saved ones.
type dirtyBaseline struct {
	sample        string
	uploadEnabled bool
	name          string
	interval      string
	endpoints     []config.Endpoint
}

// panel holds the window's signals and the actions the buttons run. The
// actions are set by main; leaving one nil makes its button do nothing, which
// keeps the view testable without an engine.
type panel struct {
	st *ui.Signal[engine.State]

	sampleSec *ui.Signal[string]
	login     *ui.Signal[bool]
	notice    *ui.Signal[string]

	uploadEnabled *ui.Signal[bool]
	uploadName    *ui.Signal[string]
	uploadSec     *ui.Signal[string]
	uploadNote    *ui.Signal[string]

	// editors holds the endpoint rows; endpointRev forces them to be rebuilt
	// after adding, deleting or reloading them.
	editors     []*endpointEditor
	endpointRev *ui.Signal[int]

	dirty     *ui.Signal[bool]
	overwrite *ui.Signal[bool]
	base      dirtyBaseline

	onSave      func()
	onToggle    func()
	onLogin     func(bool)
	onUpload    func()
	onOverwrite func()
}

func newPanel() *panel {
	return &panel{
		st:            ui.NewSignal(engine.State{}),
		sampleSec:     ui.NewSignal("15"),
		login:         ui.NewSignal(false),
		notice:        ui.NewSignal(""),
		uploadEnabled: ui.NewSignal(false),
		uploadName:    ui.NewSignal(""),
		uploadSec:     ui.NewSignal("60"),
		uploadNote:    ui.NewSignal("上传未启用"),
		endpointRev:   ui.NewSignal(0),
		dirty:         ui.NewSignal(false),
		overwrite:     ui.NewSignal(false),
	}
}

// load fills the editor signals from the saved settings and the live state.
func (p *panel) load(cfg config.Config, st engine.State) {
	p.st.Set(st)
	p.sampleSec.Set(strconv.Itoa(cfg.SampleIntervalSec))
	p.login.Set(cfg.StartAtLogin)
	p.uploadEnabled.Set(cfg.UploadEnabled)
	p.editors = make([]*endpointEditor, 0, len(cfg.UploadEndpoints))
	for _, e := range cfg.UploadEndpoints {
		p.editors = append(p.editors, newEndpointEditor(e))
	}
	if len(p.editors) == 0 {
		p.editors = append(p.editors, newEndpointEditor(config.Endpoint{Enabled: true}))
	}
	p.endpointRev.Set(p.endpointRev.Peek() + 1)
	p.uploadName.Set(cfg.CustomDeviceName)
	interval := cfg.UploadIntervalSec
	if interval <= 0 {
		interval = 60
	}
	p.uploadSec.Set(strconv.Itoa(interval))
	p.markClean()
}

// markClean records the editor's current values as saved, so the footer can
// tell whether anything still needs saving.
func (p *panel) markClean() {
	p.base = dirtyBaseline{
		sample:        p.sampleSec.Peek(),
		uploadEnabled: p.uploadEnabled.Peek(),
		name:          p.uploadName.Peek(),
		interval:      p.uploadSec.Peek(),
		endpoints:     p.endpointValues(),
	}
	p.dirty.Set(false)
}

// endpointValues snapshots the endpoint editors.
func (p *panel) endpointValues() []config.Endpoint {
	out := make([]config.Endpoint, len(p.editors))
	for i, ed := range p.editors {
		out[i] = config.Endpoint{
			URL:     ed.url.Peek(),
			Token:   ed.token.Peek(),
			Enabled: ed.enabled.Peek(),
		}
	}
	return out
}

// endpointConfig returns the edited endpoints for saving.
func (p *panel) endpointConfig() []config.Endpoint {
	return p.endpointValues()
}

// addEndpoint appends an enabled endpoint.
func (p *panel) addEndpoint() {
	p.editors = append(p.editors, newEndpointEditor(config.Endpoint{Enabled: true}))
	p.bumpEndpoints()
}

// removeEndpoint deletes the endpoint at i; deleting the last one clears it.
func (p *panel) removeEndpoint(i int) {
	if i < 0 || i >= len(p.editors) {
		return
	}
	if len(p.editors) <= 1 {
		p.editors[0] = newEndpointEditor(config.Endpoint{Enabled: true})
	} else {
		p.editors = append(p.editors[:i], p.editors[i+1:]...)
	}
	p.bumpEndpoints()
}

// bumpEndpoints rebuilds the endpoint rows and updates the dirty state.
func (p *panel) bumpEndpoints() {
	p.endpointRev.Set(p.endpointRev.Peek() + 1)
	p.updateDirty()
}

func (p *panel) updateDirty() {
	b := p.base
	p.dirty.Set(
		p.sampleSec.Peek() != b.sample ||
			p.uploadEnabled.Peek() != b.uploadEnabled ||
			p.uploadName.Peek() != b.name ||
			p.uploadSec.Peek() != b.interval ||
			!slices.Equal(p.endpointValues(), b.endpoints),
	)
}

func (p *panel) watchEdits() {
	for _, field := range []*ui.Signal[string]{
		p.sampleSec, p.uploadName, p.uploadSec,
	} {
		ui.Watch(field.Get, func(string, string) { p.updateDirty() })
	}
	ui.Watch(p.uploadEnabled.Get, func(bool, bool) { p.updateDirty() })
}

func (p *panel) view() {
	p.watchEdits()
	ui.Column().Style(panelRoot).Children(func() {
		ui.ScrollView().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			ui.Column().Style(panelPage).Children(func() {
				p.header()
				p.mediaCard()
				p.resourceCard()
				p.foregroundCard()
				p.uploadCard()
				p.settingsCard()
			})
		})
		p.footer()
		ui.AlertDialog(p.overwrite, "覆盖上传？", "服务端该设备的历史数据会被清空，只保留本次内容。",
			ui.AlertButton{Label: "取消"},
			ui.AlertButton{Label: "确认覆盖", Destructive: true, OnClick: func() {
				if p.onOverwrite != nil {
					p.onOverwrite()
				}
			}},
		)
	})
}

// footer keeps the one save action visible, outside the scrolling page.
func (p *panel) footer() {
	ui.Row().Style(footerBar, s.Align(s.Center)).Children(func() {
		ui.Text(func() string {
			parts := make([]string, 0, 2)
			if note := p.notice.Get(); note != "" {
				parts = append(parts, note)
			}
			if p.dirty.Get() {
				parts = append(parts, "有未保存的更改")
			}
			return strings.Join(parts, " · ")
		}).Style(small, s.MaxLines(2))
		ui.Spacer()
		ui.PrimaryButton("保存设置").OnClick(func() {
			if p.onSave != nil {
				p.onSave()
			}
		})
	})
}

func (p *panel) header() {
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(12)).Children(func() {
		ui.Column().Style(s.Gap(2)).Children(func() {
			ui.Text("Status Neko").Style(titleText)
			ui.Text("系统状态采集与本地记录").Style(muted)
		})
		ui.Spacer()
		ui.Badge(func() string {
			if p.st.Get().Collecting {
				return "采集中"
			}
			return "已暂停"
		})
	})
}

func (p *panel) mediaCard() {
	ui.Column().Style(card).Children(func() {
		ui.Text("正在播放").Style(section)
		ui.Text(func() string {
			st := p.st.Get()
			if !st.HasMedia {
				return "暂无播放"
			}
			if st.Media.Title != "" {
				return st.Media.Title
			}
			return "（无标题）"
		}).Style(s.FontSize(16), s.FontWeight(s.Semibold), s.MaxLines(2))
		ui.Text(func() string {
			m := p.st.Get().Media
			parts := make([]string, 0, 2)
			if m.Artist != "" {
				parts = append(parts, m.Artist)
			}
			if m.Album != "" {
				parts = append(parts, m.Album)
			}
			return strings.Join(parts, " · ")
		}).Style(small, s.MaxLines(1))
		ui.Text(func() string {
			st := p.st.Get()
			if !st.HasMedia {
				return ""
			}
			app := mediaAppName(st.Media.App)
			return app + " · " + mediaStatusLabel(st.Media.Status)
		}).Style(small, s.MaxLines(1))
	})
}

func (p *panel) resourceCard() {
	ui.Column().Style(card).Children(func() {
		ui.Text("资源占用").Style(section)
		p.meterRow("CPU", func() float64 { return p.st.Get().Resource.CPUPct }, func() string {
			return fmt.Sprintf("%.0f%%", p.st.Get().Resource.CPUPct)
		})
		p.meterRow("内存", func() float64 { return p.st.Get().Resource.MemPct }, func() string {
			r := p.st.Get().Resource
			return fmt.Sprintf("%s / %s", formatBytes(float64(r.MemUsedBytes)), formatBytes(float64(r.MemTotalBytes)))
		})
		p.meterRow("GPU", func() float64 { return p.st.Get().Resource.GPUPct }, func() string {
			return fmt.Sprintf("%.0f%%", p.st.Get().Resource.GPUPct)
		})
		ui.Text(func() string {
			at := p.st.Get().ResourceAt
			if at.IsZero() {
				return ""
			}
			return "更新于 " + formatClock(at)
		}).Style(small)
	})
}

func (p *panel) meterRow(label string, value func() float64, text func() string) {
	ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Align(s.Center)).Children(func() {
		ui.Text(label).Style(s.Width(48), small)
		ui.Meter(value, 0, 100, levels).Style(s.Width(s.Fill), s.Height(8)).Label(label)
		ui.Text(text).Style(s.Width(130), s.TextAlign(s.End), small)
	})
}

func (p *panel) foregroundCard() {
	ui.Column().Style(card).Children(func() {
		ui.Text("前台应用").Style(section)
		ui.Text(func() string {
			st := p.st.Get()
			if !st.HasForeground {
				return "无"
			}
			return st.Foreground.App
		}).Style(s.FontSize(15), s.FontWeight(s.Semibold), s.MaxLines(1))
		ui.Text(func() string {
			st := p.st.Get()
			if !st.HasForeground {
				return ""
			}
			return st.Foreground.Title
		}).Style(small, s.MaxLines(2))
		ui.Text(func() string {
			st := p.st.Get()
			if !st.HasForeground {
				return ""
			}
			return fmt.Sprintf("已持续 %s · PID %d", formatDuration(time.Duration(st.Foreground.DurationMs)*time.Millisecond), st.Foreground.PID)
		}).Style(small)
	})
}

func (p *panel) uploadCard() {
	ui.Column().Style(card).Children(func() {
		ui.Text("上传").Style(section)
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Switch(p.uploadEnabled, "启用上传")
			ui.Spacer()
			ui.Text(func() string { return p.uploadNote.Get() }).Style(small, s.MaxLines(2))
		})

		ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
			ui.Text("上传端点").Style(small)
			ui.DynamicOn(p.endpointRev.Get, func(int) {
				for i, ed := range p.editors {
					p.endpointRow(i, ed)
				}
			})
		})
		ui.Row().Style(s.Width(s.Fill)).Children(func() {
			ui.Button("新增端点").OnClick(p.addEndpoint)
		})

		ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
			ui.Text("自定义设备名（可选）").Style(small)
			ui.TextInput(p.uploadName).Label("自定义设备名").Style(s.Width(s.Fill))
		})
		ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
			ui.Text("上传间隔（秒）").Style(small)
			ui.TextInput(p.uploadSec).Label("上传间隔").Style(s.Width(s.Fill))
		})

		ui.Row().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
			ui.Button("立即上传").OnClick(func() {
				if p.onUpload != nil {
					p.onUpload()
				}
			})
			ui.Button("覆盖上传").OnClick(func() {
				p.overwrite.Set(true)
			})
		})
		ui.Text("覆盖上传会清空服务端该设备的历史数据，只保留本次内容。").Style(small, s.MaxLines(2))
	})
}

// endpointRow renders one endpoint: its enable switch, address, token and a
// delete action.
func (p *panel) endpointRow(i int, ed *endpointEditor) {
	ui.Column().Style(endpointBox).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.Switch(ed.enabled, fmt.Sprintf("端点 %d", i+1))
			ui.Spacer()
			ui.Button("删除").OnClick(func() { p.removeEndpoint(i) })
		})
		ui.TextInput(ed.url).Label("上传地址").Style(s.Width(s.Fill))
		ui.TextInput(ed.token).Password(true).Label("X-Auth-Token").Style(s.Width(s.Fill))
		ui.Watch(ed.url.Get, func(string, string) { p.updateDirty() })
		ui.Watch(ed.token.Get, func(string, string) { p.updateDirty() })
		ui.Watch(ed.enabled.Get, func(bool, bool) { p.updateDirty() })
	})
}

func (p *panel) settingsCard() {
	ui.Column().Style(card).Children(func() {
		ui.Text("设置").Style(section)

		ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
			ui.Text("采样间隔（秒）").Style(small)
			ui.TextInput(p.sampleSec).Label("采样间隔").Style(s.Width(s.Fill))
		})

		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Switch(p.login, "开机自启动")
		})

		ui.Row().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
			ui.Button(func() string {
				if p.st.Get().Collecting {
					return "暂停采集"
				}
				return "开始采集"
			}).OnClick(func() {
				if p.onToggle != nil {
					p.onToggle()
				}
			})
		})

		ui.Text(func() string { return p.st.Get().LastError }).Style(danger, s.MaxLines(2))

		// The login switch drives the OS login item. The apply runs once with
		// the zero previous value too; the handler ignores a no-op change.
		ui.Watch(func() bool { return p.login.Get() }, func(on, _ bool) {
			if p.onLogin != nil {
				p.onLogin(on)
			}
		})
	})
}

// formatBytes renders a byte count with a binary unit.
func formatBytes(n float64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%.0f B", n)
	}
	units := []string{"KB", "MB", "GB", "TB"}
	value := n
	for _, u := range units {
		value /= unit
		if value < unit {
			return fmt.Sprintf("%.1f %s", value, u)
		}
	}
	return fmt.Sprintf("%.1f PB", value/unit)
}

// formatDuration renders a duration compactly for the panel.
func formatDuration(d time.Duration) string {
	if d < time.Second {
		d = 0
	}
	d = d.Round(time.Second)
	hours := d / time.Hour
	minutes := (d % time.Hour) / time.Minute
	seconds := (d % time.Minute) / time.Second
	switch {
	case hours > 0:
		return fmt.Sprintf("%d时%d分", hours, minutes)
	case minutes > 0:
		return fmt.Sprintf("%d分%d秒", minutes, seconds)
	default:
		return fmt.Sprintf("%d秒", seconds)
	}
}

func formatAgo(t time.Time) string {
	d := time.Since(t)
	switch {
	case d < time.Minute:
		return "刚刚"
	case d < time.Hour:
		return fmt.Sprintf("%d 分钟前", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%d 小时前", int(d.Hours()))
	default:
		return fmt.Sprintf("%d 天前", int(d.Hours()/24))
	}
}

func formatClock(t time.Time) string {
	return t.Format("15:04:05")
}

// mediaAppName shortens a Windows app user model ID to its last segment.
func mediaAppName(app string) string {
	if app == "" {
		return "未知应用"
	}
	if i := strings.LastIndexByte(app, '\\'); i >= 0 && i < len(app)-1 {
		app = app[i+1:]
	}
	if i := strings.LastIndexByte(app, '!'); i >= 0 && i < len(app)-1 {
		app = app[i+1:]
	}
	return app
}

func mediaStatusLabel(status string) string {
	switch status {
	case "playing":
		return "播放中"
	case "paused":
		return "已暂停"
	case "stopped":
		return "已停止"
	case "opened":
		return "已打开"
	case "changing":
		return "切换中"
	default:
		return "未连接"
	}
}
