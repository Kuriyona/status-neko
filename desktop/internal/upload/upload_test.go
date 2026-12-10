package upload

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"status-neko/internal/config"
	"status-neko/internal/engine"
	"status-neko/internal/model"
	"status-neko/internal/usage"
)

func TestBuildRequest(t *testing.T) {
	now := time.Date(2026, 12, 10, 21, 30, 0, 0, time.FixedZone("CST", 8*3600))
	end := now.Add(-time.Minute)
	st := engine.State{
		Resource:   model.Resource{CPUPct: 12.5, MemUsedBytes: 1 << 30, MemTotalBytes: 8 << 30, MemPct: 12.5, GPUPct: 3},
		ResourceAt: now.Add(-15 * time.Second),
	}
	apps := map[string]usage.Entry{
		"Code.exe": {
			Path:       `C:\Users\Kuriy\AppData\Local\Programs\Microsoft VS Code\Code.exe`,
			LastUsedAt: end,
		},
		"ApplicationFrameHost.exe": {
			Path:       `C:\Windows\System32\ApplicationFrameHost.exe`,
			LastUsedAt: now,
		},
	}

	req := buildRequest(now, Config{CustomName: "书房主机", AppRules: []config.AppRule{{App: "Code.exe", Enabled: true}}}, "DESKTOP-7QK2", "0.2.0", "windows-laptop", ModeMerge, st, apps)
	if req.Platform != "windows-laptop" || req.DeviceName != "DESKTOP-7QK2" {
		t.Fatalf("envelope = %+v", req)
	}
	if req.CustomName != "书房主机" || req.Mode != "merge" || req.SchemaVersion != 2 {
		t.Fatalf("envelope = %+v", req)
	}
	if len(req.Payload.Apps) != 1 {
		t.Fatalf("apps = %+v, want only the enabled app", req.Payload.Apps)
	}
	if got := req.Payload.Apps["Code.exe"]; got != end.Format(time.RFC3339) {
		t.Fatalf("apps[Code.exe] = %q", got)
	}
	if req.Payload.Media != nil {
		t.Fatalf("media = %+v, want nil", req.Payload.Media)
	}
	if req.Payload.Resource == nil || req.Payload.Resource.CPUPct != 12.5 {
		t.Fatalf("resource = %+v", req.Payload.Resource)
	}

	body, err := json.Marshal(req)
	if err != nil {
		t.Fatal(err)
	}
	var decoded struct {
		Payload struct {
			Resource map[string]any `json:"resource"`
			Media    any            `json:"media"`
		} `json:"payload"`
	}
	if err := json.Unmarshal(body, &decoded); err != nil {
		t.Fatal(err)
	}
	if _, ok := decoded.Payload.Resource["memPct"]; ok {
		t.Errorf("memPct must not be uploaded: %s", body)
	}
	if decoded.Payload.Media != nil {
		t.Errorf("media = %v, want null", decoded.Payload.Media)
	}
}

func TestBuildRequestCurrentApp(t *testing.T) {
	now := time.Date(2026, 12, 10, 21, 30, 0, 0, time.FixedZone("CST", 8*3600))
	st := engine.State{
		HasForeground:  true,
		Foreground:     model.Foreground{App: "Code.exe"},
		ForegroundPath: `C:\Users\Kuriy\AppData\Local\Programs\Microsoft VS Code\Code.exe`,
	}
	apps := map[string]usage.Entry{
		"Code.exe":     {Path: st.ForegroundPath, LastUsedAt: now.Add(-time.Hour)},
		"Spotify.exe":  {Path: `C:\Users\Kuriy\AppData\Roaming\Spotify\Spotify.exe`, LastUsedAt: now.Add(-2 * time.Hour)},
		"Terminal.exe": {Path: `C:\Users\Kuriy\AppData\Local\Terminal\Terminal.exe`},
	}

	cfg := Config{AppRules: []config.AppRule{
		{App: "Code.exe", Enabled: true},
		{App: "Spotify.exe", Enabled: true},
		{App: "Terminal.exe", Enabled: true},
	}}
	req := buildRequest(now, cfg, "host", "0.2.0", "windows-desktop", ModeMerge, st, apps)
	if got := req.Payload.Apps["Code.exe"]; got != now.Format(time.RFC3339) {
		t.Fatalf("apps[Code.exe] = %q, want upload time %q", got, now.Format(time.RFC3339))
	}
	if got := req.Payload.Apps["Spotify.exe"]; got != now.Add(-2*time.Hour).Format(time.RFC3339) {
		t.Fatalf("apps[Spotify.exe] = %q, want its own last use", got)
	}
	if got := req.Payload.Apps["Terminal.exe"]; got != now.Format(time.RFC3339) {
		t.Fatalf("apps[Terminal.exe] = %q, want upload time for zero last use", got)
	}

	// An app the local usage map has never seen is still reported as used now.
	req = buildRequest(now, cfg, "host", "0.2.0", "windows-desktop", ModeMerge, st, map[string]usage.Entry{})
	if got := req.Payload.Apps["Code.exe"]; got != now.Format(time.RFC3339) {
		t.Fatalf("apps[Code.exe] = %q, want upload time without a usage entry", got)
	}

	// An app with no rule is never uploaded, at the foreground or not.
	st.Foreground = model.Foreground{App: "explorer.exe"}
	st.ForegroundPath = `C:\Windows\explorer.exe`
	req = buildRequest(now, cfg, "host", "0.2.0", "windows-desktop", ModeMerge, st, nil)
	if _, ok := req.Payload.Apps["explorer.exe"]; ok {
		t.Fatalf("apps = %+v, want unconfigured app excluded", req.Payload.Apps)
	}
}

func TestBuildRequestDisplayNamesAndLimit(t *testing.T) {
	now := time.Date(2026, 12, 10, 21, 30, 0, 0, time.FixedZone("CST", 8*3600))
	apps := map[string]usage.Entry{
		"Code.exe":    {LastUsedAt: now.Add(-time.Hour)},
		"Cursor.exe":  {LastUsedAt: now.Add(-30 * time.Minute)},
		"Spotify.exe": {LastUsedAt: now.Add(-10 * time.Minute)},
		"game.exe":    {LastUsedAt: now.Add(-2 * time.Hour)},
	}
	cfg := Config{
		AppUploadLimit: 2,
		AppRules: []config.AppRule{
			{App: "Code.exe", DisplayName: "编辑器", Enabled: true},
			{App: "Cursor.exe", DisplayName: "编辑器", Enabled: true},
			{App: "Spotify.exe", Enabled: true},
			{App: "game.exe", DisplayName: "游戏", Enabled: false},
		},
	}
	req := buildRequest(now, cfg, "host", "0.2.0", "windows-desktop", ModeMerge, engine.State{}, apps)
	if len(req.Payload.Apps) != 2 {
		t.Fatalf("apps = %+v, want limit 2", req.Payload.Apps)
	}
	// Same display name is one app, at the newer use; Spotify is newer than
	// the merged 编辑器 entry and takes the other slot.
	if got := req.Payload.Apps["编辑器"]; got != now.Add(-30*time.Minute).Format(time.RFC3339) {
		t.Fatalf("apps[编辑器] = %q", got)
	}
	if got := req.Payload.Apps["Spotify.exe"]; got != now.Add(-10*time.Minute).Format(time.RFC3339) {
		t.Fatalf("apps[Spotify.exe] = %q", got)
	}
	if _, ok := req.Payload.Apps["游戏"]; ok {
		t.Fatalf("disabled app uploaded: %+v", req.Payload.Apps)
	}
}

func TestBuildRequestDefaultLimit(t *testing.T) {
	now := time.Now()
	names := []string{"a.exe", "b.exe", "c.exe", "d.exe", "e.exe", "f.exe"}
	apps := make(map[string]usage.Entry, len(names))
	rules := make([]config.AppRule, 0, len(names))
	for i, name := range names {
		apps[name] = usage.Entry{LastUsedAt: now.Add(time.Duration(i) * time.Minute)}
		rules = append(rules, config.AppRule{App: name, Enabled: true})
	}
	req := buildRequest(now, Config{AppRules: rules}, "host", "0.2.0", "windows-desktop", ModeMerge, engine.State{}, apps)
	if len(req.Payload.Apps) != 5 {
		t.Fatalf("apps = %+v, want default limit 5", req.Payload.Apps)
	}
}

func TestBuildRequestMediaRule(t *testing.T) {
	now := time.Date(2026, 12, 10, 21, 30, 0, 0, time.FixedZone("CST", 8*3600))
	const aumid = "SpotifyAB.SpotifyMusic_zpdnekdrzrea0!Spotify"
	st := engine.State{
		HasMedia: true,
		Media:    model.Media{App: aumid, Title: "夜に駆ける", Status: "playing"},
		MediaAt:  now,
	}
	req := buildRequest(now, Config{}, "host", "0.2.0", "windows-desktop", ModeMerge, st, nil)
	if req.Payload.Media != nil {
		t.Fatalf("media = %+v, want nil for an unconfigured app", req.Payload.Media)
	}

	cfg := Config{MediaAppRules: []config.AppRule{{App: aumid, Enabled: true}}}
	req = buildRequest(now, cfg, "host", "0.2.0", "windows-desktop", ModeMerge, st, nil)
	if req.Payload.Media == nil || req.Payload.Media.App != "Spotify" {
		t.Fatalf("media = %+v, want default media name", req.Payload.Media)
	}

	cfg.MediaAppRules[0].DisplayName = "音乐"
	req = buildRequest(now, cfg, "host", "0.2.0", "windows-desktop", ModeMerge, st, nil)
	if req.Payload.Media == nil || req.Payload.Media.App != "音乐" {
		t.Fatalf("media = %+v, want configured display name", req.Payload.Media)
	}
}

func TestBuildRequestOverwrite(t *testing.T) {
	now := time.Now()
	req := buildRequest(now, Config{}, "host", "0.2.0", "windows-desktop", ModeOverwrite, engine.State{}, nil)
	if req.Mode != ModeOverwrite {
		t.Fatalf("mode = %q", req.Mode)
	}
	if req.Payload.Apps == nil {
		t.Fatal("apps must be an empty object, not null")
	}
	if len(req.Payload.Apps) != 0 {
		t.Fatalf("apps = %+v", req.Payload.Apps)
	}
	if req.Payload.Media != nil || req.Payload.Resource == nil {
		t.Fatalf("payload = %+v", req.Payload)
	}
}

func TestStatusText(t *testing.T) {
	at := time.Date(2026, 12, 10, 21, 30, 0, 0, time.Local)
	cases := []struct {
		st   Status
		want string
	}{
		{Status{}, "上传未启用"},
		{Status{Enabled: true, Uploading: true}, "正在上传…"},
		{Status{Enabled: true, LastError: "HTTP 401"}, "上传失败：HTTP 401"},
		{Status{Enabled: true}, "尚未上传"},
		{Status{Enabled: true, LastSuccess: at}, "上次上传 21:30:00"},
	}
	for _, c := range cases {
		if got := c.st.Text(); got != c.want {
			t.Errorf("Text(%+v) = %q, want %q", c.st, got, c.want)
		}
	}
}

func TestPostSendsContract(t *testing.T) {
	var token, userAgent, body string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token = r.Header.Get("X-Auth-Token")
		userAgent = r.Header.Get("User-Agent")
		data, _ := io.ReadAll(r.Body)
		body = string(data)
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	u := &Uploader{client: server.Client(), version: "0.2.0", ctx: context.Background()}
	if err := u.post(Endpoint{URL: server.URL, Token: "secret"}, []byte(`{"mode":"merge"}`)); err != nil {
		t.Fatal(err)
	}
	if token != "secret" {
		t.Errorf("X-Auth-Token = %q", token)
	}
	if userAgent != "status-neko-desktop/0.2.0" {
		t.Errorf("User-Agent = %q", userAgent)
	}
	if body != `{"mode":"merge"}` {
		t.Errorf("body = %q", body)
	}
}

func TestPostReportsAPIError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"ok":false,"error":{"code":"unauthorized","message":"bad token"}}`))
	}))
	defer server.Close()

	u := &Uploader{client: server.Client(), version: "0.2.0", ctx: context.Background()}
	err := u.post(Endpoint{URL: server.URL, Token: "secret"}, []byte(`{}`))
	if err == nil || err.Error() != "bad token" {
		t.Fatalf("err = %v", err)
	}
}

func TestValidateURL(t *testing.T) {
	for _, ok := range []string{"http://127.0.0.1:8787/status/v1", "https://example.com/status/v1"} {
		if err := validateURL(ok); err != nil {
			t.Errorf("validateURL(%q) = %v", ok, err)
		}
	}
	for _, bad := range []string{"", "example.com/status", "ftp://example.com/x", "https://"} {
		if err := validateURL(bad); err == nil {
			t.Errorf("validateURL(%q) accepted", bad)
		}
	}
}
