# Status Neko Desktop

Windows 桌面常驻的状态采集器：记录媒体播放、资源占用与前台应用使用情况，增量写入本地 bbolt 日志。管理面板与托盘菜单用 [MyGo](https://mygo.run) 的原生 UI 绘制，无 WebView、无前端构建。默认不发起网络请求；启用上传后只访问用户配置的地址。

属于 [Status Neko](../README.md) monorepo 的桌面端，版本 **0.3.0**。

## 功能

- **媒体播放**：经 Windows SMTC（`GlobalSystemMediaTransportControlsSessionManager`）读取当前会话的应用、标题、艺术家、专辑与播放状态，优先取正在播放的会话。
- **资源占用**：CPU、内存、GPU。GPU 使用 Windows 性能计数器 `\GPU Engine(*)\Utilization Percentage`。
- **前台应用**：每秒跟踪前台窗口，按「应用 + PID」切分不重叠的使用区间；切换、暂停或退出时落盘，一个区间横跨整个会话，面板里的持续时间持续增长。
- **本地日志**：bbolt 追加式事件日志，序号单调递增；按保留天数清理过期事件（默认 7 天）。
- **可选上传**：按配置的地址与 `X-Auth-Token` 增量上传前台切换、媒体与资源占用，默认关闭；契约见 [API.md](../API.md)。
- **后台常驻**：托盘图标 + 单实例锁，关闭窗口即隐藏，开机自启可选，登录启动时默认不弹窗。

## 运行与构建

以下命令在 `desktop/` 目录执行：

```sh
go test ./...            # 面板逻辑与格式化测试，无需窗口
go build ./...           # 编译检查
go vet ./...             # 静态检查
go tool mygo dev         # 开发运行（热重载）
go tool mygo build       # 打包到 build/<os>-<arch>/
```

配置与日志位于 `%AppData%\Status Neko\`：`config.json`（0600）、`journal.db` 与 `app-usage.json`（各应用最后使用时间与 exe 路径，0600，按保留天数清理）。配置保存采样间隔、保留天数、开机自启与上传设置（地址、token、间隔、自定义设备名）。上传只发送每个应用的最后使用时间（`%SystemRoot%` 下的系统应用不上传），本地日志仍保留完整的前台区间。

## TODO

- Windows 服务模式（当前为登录后常驻进程）。
- 媒体封面与播放进度（当前只有元数据与状态）。
