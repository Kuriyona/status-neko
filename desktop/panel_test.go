package main

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"status-neko/internal/config"
	"status-neko/internal/engine"
	"status-neko/internal/model"
)

func TestPanelShowsStateAndRunsActions(t *testing.T) {
	p := newPanel()
	p.load(config.Config{
		SampleIntervalSec: 15,
	}, engine.State{
		Collecting: true,
		Resource: model.Resource{
			CPUPct: 42, MemPct: 50, MemUsedBytes: 4 << 30, MemTotalBytes: 8 << 30, GPUPct: 61,
		},
	})
	var saved, toggled int
	p.onSave = func() { saved++ }
	p.onToggle = func() { toggled++ }

	tt := ui.NewTester(p.view, 520, 1400)
	for _, want := range []string{"Status Neko", "采集中", "暂无播放", "42%", "61%"} {
		if !tt.HasText(want) {
			t.Fatalf("missing %q in %q", want, tt.Texts())
		}
	}

	if err := tt.Click("保存设置"); err != nil {
		t.Fatal(err)
	}
	if saved != 1 {
		t.Errorf("save ran %d times, want 1", saved)
	}
	if err := tt.Click("暂停采集"); err != nil {
		t.Fatal(err)
	}
	if toggled != 1 {
		t.Errorf("toggle ran %d times, want 1", toggled)
	}

	p.st.Set(engine.State{
		Collecting: false,
		Media: model.Media{
			App: "Spotify.exe", Title: "夜に駆ける", Artist: "YOASOBI", Status: "playing",
		},
		HasMedia: true,
		Foreground: model.Foreground{
			App: "Code.exe", Title: "panel.go", PID: 42, DurationMs: 65000,
		},
		HasForeground: true,
	})
	tt.Frame()
	for _, want := range []string{"夜に駆ける", "YOASOBI", "Spotify.exe", "播放中", "Code.exe", "1分5秒", "开始采集"} {
		if !tt.HasText(want) {
			t.Fatalf("missing %q after update in %q", want, tt.Texts())
		}
	}
}

func TestPanelFooterTracksEdits(t *testing.T) {
	p := newPanel()
	p.load(config.Config{SampleIntervalSec: 15, UploadIntervalSec: 60}, engine.State{})
	var saved, overwrote int
	p.onSave = func() {
		saved++
		p.markClean()
	}
	p.onOverwrite = func() { overwrote++ }

	tt := ui.NewTester(p.view, 520, 1400)
	if tt.HasText("有未保存的更改") {
		t.Fatalf("loaded settings reported as unsaved in %q", tt.Texts())
	}

	p.editors[0].url.Set("http://127.0.0.1:8080/status/v1")
	tt.Frame()
	if !tt.HasText("有未保存的更改") {
		t.Fatalf("edited settings not reported as unsaved in %q", tt.Texts())
	}

	if err := tt.Click("保存设置"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if saved != 1 {
		t.Errorf("save ran %d times, want 1", saved)
	}
	if tt.HasText("有未保存的更改") {
		t.Fatalf("saved settings still reported as unsaved in %q", tt.Texts())
	}

	if err := tt.Click("覆盖上传"); err != nil {
		t.Fatal(err)
	}
	if overwrote != 0 {
		t.Fatalf("overwrite ran without confirmation")
	}
	tt.Frame()
	if !tt.HasText("覆盖上传？") {
		t.Fatalf("missing overwrite confirmation in %q", tt.Texts())
	}
	if err := tt.Click("确认覆盖"); err != nil {
		t.Fatal(err)
	}
	if overwrote != 1 {
		t.Errorf("overwrite ran %d times, want 1", overwrote)
	}
}

func TestFormatting(t *testing.T) {
	if got := formatBytes(1536); got != "1.5 KB" {
		t.Errorf("formatBytes(1536) = %q", got)
	}
	cases := []struct {
		d    time.Duration
		want string
	}{
		{30 * time.Second, "30秒"},
		{90 * time.Second, "1分30秒"},
		{2*time.Hour + 3*time.Minute, "2时3分"},
	}
	for _, c := range cases {
		if got := formatDuration(c.d); got != c.want {
			t.Errorf("formatDuration(%v) = %q, want %q", c.d, got, c.want)
		}
	}
	if got := mediaStatusLabel("playing"); got != "播放中" {
		t.Errorf("mediaStatusLabel(playing) = %q", got)
	}
	if got := mediaAppName("SpotifyAB.SpotifyMusic_zpdnekdrzrea0!Spotify"); got != "Spotify" {
		t.Errorf("mediaAppName(AUMID) = %q", got)
	}
}
