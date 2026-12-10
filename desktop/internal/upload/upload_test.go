package upload

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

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
			Path:       systemRoot() + `\System32\ApplicationFrameHost.exe`,
			LastUsedAt: now,
		},
	}

	req := buildRequest(now, Config{CustomName: "书房主机"}, "DESKTOP-7QK2", "0.2.0", "windows-laptop", ModeMerge, st, apps)
	if req.Platform != "windows-laptop" || req.DeviceName != "DESKTOP-7QK2" {
		t.Fatalf("envelope = %+v", req)
	}
	if req.CustomName != "书房主机" || req.Mode != "merge" || req.SchemaVersion != 2 {
		t.Fatalf("envelope = %+v", req)
	}
	if len(req.Payload.Apps) != 1 {
		t.Fatalf("apps = %+v, want only the non-system app", req.Payload.Apps)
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

	req := buildRequest(now, Config{}, "host", "0.2.0", "windows-desktop", ModeMerge, st, apps)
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
	req = buildRequest(now, Config{}, "host", "0.2.0", "windows-desktop", ModeMerge, st, map[string]usage.Entry{})
	if got := req.Payload.Apps["Code.exe"]; got != now.Format(time.RFC3339) {
		t.Fatalf("apps[Code.exe] = %q, want upload time without a usage entry", got)
	}

	// A system app in the foreground stays out of the payload.
	st.Foreground = model.Foreground{App: "explorer.exe"}
	st.ForegroundPath = systemRoot() + `\explorer.exe`
	req = buildRequest(now, Config{}, "host", "0.2.0", "windows-desktop", ModeMerge, st, nil)
	if _, ok := req.Payload.Apps["explorer.exe"]; ok {
		t.Fatalf("apps = %+v, want system app excluded", req.Payload.Apps)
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

func TestIsSystemPath(t *testing.T) {
	root := `C:\Windows`
	cases := []struct {
		path string
		want bool
	}{
		{`C:\Windows\System32\svchost.exe`, true},
		{`c:\windows\explorer.exe`, true},
		{`\SystemRoot\System32\csrss.exe`, true},
		{`\Device\HarddiskVolume2\Windows\System32\smss.exe`, true},
		{`\\?\C:\Windows\System32\cmd.exe`, true},
		{`C:\Program Files\App\app.exe`, false},
		{`C:\WindowsApps\foo.exe`, false},
		{``, false},
	}
	for _, c := range cases {
		if got := isSystemPath(root, c.path); got != c.want {
			t.Errorf("isSystemPath(%q) = %v, want %v", c.path, got, c.want)
		}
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
