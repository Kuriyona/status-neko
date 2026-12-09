package main

import (
	"fmt"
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
)

// panel holds the window's signals and the actions the buttons run. The
// actions are set by main; leaving one nil makes its button do nothing, which
// keeps the view testable without an engine.
type panel struct {
	st *ui.Signal[engine.State]

	sampleSec *ui.Signal[string]
	login     *ui.Signal[bool]
	notice    *ui.Signal[string]

	uploadEnabled *ui.Signal[bool]
	uploadURL     *ui.Signal[string]
	uploadToken   *ui.Signal[string]
	uploadName    *ui.Signal[string]
	uploadSec     *ui.Signal[string]
	uploadNote    *ui.Signal[string]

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
		uploadURL:     ui.NewSignal(""),
		uploadToken:   ui.NewSignal(""),
		uploadName:    ui.NewSignal(""),
		uploadSec:     ui.NewSignal("60"),
		uploadNote:    ui.NewSignal("上传未启用"),
	}
}

// load fills the editor signals from the saved settings and the live state.
func (p *panel) load(cfg config.Config, st engine.State) {
	p.st.Set(st)
	p.sampleSec.Set(strconv.Itoa(cfg.SampleIntervalSec))
	p.login.Set(cfg.StartAtLogin)
	p.uploadEnabled.Set(cfg.UploadEnabled)
	p.uploadURL.Set(cfg.UploadURL)
	p.uploadToken.Set(cfg.UploadToken)
	p.uploadName.Set(cfg.CustomDeviceName)
	interval := cfg.UploadIntervalSec
	if interval <= 0 {
		interval = 60
	}
	p.uploadSec.Set(strconv.Itoa(interval))
}

func (p *panel) view() {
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

		ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
			ui.Text("上传地址").Style(small)
			ui.TextInput(p.uploadURL).Label("上传地址").Style(s.Width(s.Fill))
		})
		ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
			ui.Text("X-Auth-Token").Style(small)
			ui.TextInput(p.uploadToken).Password(true).Label("X-Auth-Token").Style(s.Width(s.Fill))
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
				if p.onOverwrite != nil {
					p.onOverwrite()
				}
			})
		})
		ui.Text("覆盖上传会清空服务端该设备的历史数据，只保留本次内容。").Style(small, s.MaxLines(2))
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
			ui.Spacer()
			ui.Text(func() string { return p.notice.Get() }).Style(small, s.MaxLines(2))
		})

		ui.Row().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
			ui.PrimaryButton("保存设置").OnClick(func() {
				if p.onSave != nil {
					p.onSave()
				}
			})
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
