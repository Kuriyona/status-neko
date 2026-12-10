# Status Neko Desktop

Windows 后台状态采集器：SMTC 媒体、资源占用、前台应用区间增量写入本地 bbolt 日志；默认不联网，可选上传到配置的接口。界面用 MyGo 原生 UI（无 WebView），托盘常驻。Go 1.27。

本目录即 Go 模块根目录；命令均在此目录执行。仓库总览见 [../README.md](../README.md)。

## 命令

| 命令 | 说明 |
| --- | --- |
| `go test ./...` | 面板逻辑与格式化测试，无需窗口 |
| `go build ./...` | 编译检查 |
| `go vet ./...` | 静态检查 |
| `go tool mygo dev` | 开发运行（热重载） |
| `go tool mygo build` | 打包到 `build/<os>-<arch>/` |

改动后至少跑 `gofmt -l .`、`go build ./...`、`go vet ./...`、`go test ./...`。未经明确要求不要启动 GUI 或浏览器验证。

版本号在 `mygo.json` 的 `version`，需与 `../android/app/build.gradle.kts` 的 `versionName` 保持一致。

## 结构

| 路径 | 职责 |
| --- | --- |
| `main.go` | 启动装配：单实例锁、托盘、窗口、开机自启、退出时停止 engine |
| `panel.go` | MyGo 面板视图与信号：状态 / 应用 / 媒体应用 / 设置四页；`panel_test.go` 用 `ui.NewTester` 驱动 |
| `internal/model` | 事件类型：`resource` / `foreground` / `media` |
| `internal/config` | `config.json` 读写、默认值、区间钳制、应用 / 媒体应用规则 |
| `internal/store` | bbolt 事件日志、`lastSeq`、按保留天数清理、按 `seq` 读取增量 |
| `internal/usage` | 应用 / 媒体应用最后使用时间（各一个 JSON 文件），支持按保留天数清理并保留已配置应用 |
| `internal/collect` | `resource.go`（gopsutil + GPU 计数器）、`foreground_windows.go`、`media_windows.go`（自实现 WinRT/SMTC） |
| `internal/upload` | 请求构造、`POST /status/v1`、`X-Auth-Token`、设备类型判断 |
| `internal/engine` | 采样、前台轮询、媒体状态、清理、状态快照 |

## 不变量

- 事件 `seq` 单调递增；仅按保留天数清理过期事件，未过期事件不删除。
- 前台区间不重叠：切换即关闭上一段，不按采样切段；暂停时 `Stop` 关闭并在恢复时 `Reset`，暂停时间不计入。
- 媒体事件仅在内容或状态变化时写入；会话消失写一次 `{"status":"closed"}`。
- engine 的 `State` 必须可比较（含 `time.Time`），UI 依赖 `Set` 相等时不唤醒。
- 后台 goroutine 不得直接写信号：走 `win.Update` / `Context.Post`。
- Windows 专用代码使用 `//go:build windows`，并在 `*_other.go` 提供 stub。
- 配置原子写入且权限 0600。
- 关闭窗口只隐藏，退出仅来自托盘或系统；`OnBeforeQuit` 中先停止 uploader 与 `engine`，再关库。
- 上传默认关闭；token 只放 `config.json`（0600），不写日志、不进 URL。
- 应用与媒体应用各有一个独立列表，每项默认关闭；启用或设置显示名称后规则长期保留，未配置应用随本地使用记录按保留天数清理。
- 上传 `apps` 只含已启用应用中的最近 n 个，键为显示名称；显示名称相同的应用合并为一项，取最新使用时间。
- 媒体只在当前媒体应用已启用时上传，`media.app` 为显示名称。
- `apps` 中当前前台应用按上传时刻记为刚使用；即使本地 usage 尚无该应用，只要已启用也会包含。
- 上传地址接受 http/https；平台字段区分 `windows-desktop` / `windows-laptop`。

## 注意

- SMTC 绑定改编自 oh-my-posh（MIT），vtable 槽位与 IID 不要凭感觉改。
- GPU 读数来自 PDH `\GPU Engine(*)\Utilization Percentage`，多次采样求和各引擎后钳制到 100；无计数器时返回 0。
- Windows 服务模式尚未实现（有意留作 TODO）；当前是登录后常驻进程。
