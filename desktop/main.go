package main

import (
	_ "embed"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"status-neko/internal/config"
	"status-neko/internal/engine"
	"status-neko/internal/store"
)

//go:embed resources/tray.png
var trayIcon []byte

var appTray *mygo.Tray

func main() {
	// A second launch brings the running one to the front instead of starting
	// a second copy with its own journal.
	if !mygo.App.RequestSingleInstanceLock() {
		return
	}
	mygo.App.SetName("Status Neko")

	dataDir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		log.Fatalf("status-neko: user data directory: %v", err)
	}
	cfgPath := filepath.Join(dataDir, "config.json")
	dbPath := filepath.Join(dataDir, "journal.db")

	cfg, err := config.Load(cfgPath)
	if err != nil {
		log.Printf("status-neko: settings: %v; using defaults", err)
		cfg = config.Default()
	}
	cfg.Normalize()
	if _, err := os.Stat(cfgPath); err != nil {
		if err := cfg.Save(cfgPath); err != nil {
			log.Printf("status-neko: save default settings: %v", err)
		}
	}

	db, err := store.Open(dbPath)
	if err != nil {
		log.Fatalf("status-neko: open journal %s: %v", dbPath, err)
	}
	eng := engine.New(cfgPath, cfg, db)

	var (
		win         *mygo.Window
		p           *panel
		collectItem *mygo.MenuItem
		quitting    atomic.Bool
		shutdown    sync.Once
	)
	stopEverything := func() {
		shutdown.Do(func() {
			eng.Stop()
			_ = db.Close()
		})
	}
	showPanel := func() {
		if win != nil {
			win.Show()
			win.Focus()
		}
	}

	mygo.App.OnSecondInstance(func([]string, string) { showPanel() })
	// Closing the window hides it; quit only from the tray or the system.
	mygo.App.OnWindowAllClosed(func() {})

	mygo.App.WhenReady(func() {
		p = newPanel()
		p.load(cfg, eng.State())
		p.login.Set(mygo.App.OpenAtLogin())

		win = mygo.NewWindow(mygo.WindowOptions{
			Title:     "Status Neko",
			Width:     520,
			Height:    720,
			MinWidth:  420,
			MinHeight: 520,
			StateKey:  "main",
			Hidden:    mygo.App.WasOpenedAtLogin(),
			Content:   ui.View(p.view),
		})
		win.OnClose(func(e *mygo.CloseEvent) {
			if !quitting.Load() {
				e.PreventDefault()
				win.Hide()
			}
		})

		p.onSave = func() {
			next := eng.Config()
			next.SampleIntervalSec = parseInterval(p.sampleSec.Peek(), next.SampleIntervalSec)
			if err := eng.SetConfig(next); err != nil {
				p.notice.Set("保存失败：" + err.Error())
				return
			}
			p.sampleSec.Set(strconv.Itoa(next.SampleIntervalSec))
			p.notice.Set("设置已保存")
		}
		p.onToggle = func() {
			if eng.ToggleCollecting() {
				p.notice.Set("已恢复采集")
			} else {
				p.notice.Set("采集已暂停")
			}
		}
		p.onLogin = func(on bool) {
			if mygo.App.OpenAtLogin() == on {
				return
			}
			if err := mygo.App.SetOpenAtLogin(on); err != nil {
				p.notice.Set("设置开机自启失败：" + err.Error())
				return
			}
			next := eng.Config()
			next.StartAtLogin = on
			if err := eng.SetConfig(next); err != nil {
				p.notice.Set("保存开机自启设置失败：" + err.Error())
				return
			}
			if on {
				p.notice.Set("已启用开机自启动")
			} else {
				p.notice.Set("已关闭开机自启动")
			}
		}

		menu := mygo.NewMenu([]*mygo.MenuItem{
			{Label: "打开面板", Click: func(*mygo.MenuItem, *mygo.Window) { showPanel() }},
			{ID: "collect", Label: "采集", Type: mygo.MenuItemCheckbox, Checked: eng.Collecting(), Click: func(item *mygo.MenuItem, _ *mygo.Window) {
				item.SetChecked(eng.ToggleCollecting())
			}},
			mygo.Separator(),
			{Label: "退出", Click: func(*mygo.MenuItem, *mygo.Window) {
				quitting.Store(true)
				mygo.App.Quit()
			}},
		})
		collectItem = menu.ItemByID("collect")
		tray, err := mygo.NewTray(mygo.TrayOptions{
			ID:             "main",
			Icon:           trayIcon,
			IconIsTemplate: true,
			ToolTip:        "Status Neko",
			Menu:           menu,
		})
		if err != nil {
			log.Printf("status-neko: tray: %v", err)
		} else {
			appTray = tray
		}

		eng.SetEmitter(func(st engine.State) {
			if win != nil {
				win.Update(func() { p.st.Set(st) })
			}
			if item := collectItem; item != nil {
				item.SetChecked(st.Collecting)
			}
		})
		eng.Start()
	})

	mygo.App.OnBeforeQuit(func(*mygo.QuitEvent) {
		quitting.Store(true)
		stopEverything()
	})

	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
	stopEverything()
}

// parseInterval parses a user-typed interval, falling back on nonsense.
// config.Normalize applies the final bounds.
func parseInterval(value string, fallback int) int {
	n, err := strconv.Atoi(strings.TrimSpace(value))
	if err != nil || n <= 0 {
		return fallback
	}
	return n
}
