# Status Neko Android

Android 本地状态记录器：首页展示电量、网络、声音模式、免打扰、最近 7 天亮屏时长与 Health Connect 健康数据；记录页保留一天的上传历史；设置页管理上传端点与间隔。默认不联网，可选上传到配置的接口。单 Activity（底部导航切三页）、纯 Java 代码构建 Material 3 界面，无 WebView。minSdk 26 / targetSdk 37，Java 17。

本目录即 Gradle 根目录；命令均在此目录执行。仓库总览见 [../README.md](../README.md)。

## 命令

| 命令 | 说明 |
| --- | --- |
| `./gradlew :app:assembleDebug` | 构建 Debug APK（Windows 用 `gradlew.bat`） |
| `./gradlew :app:assembleRelease` | 构建签名 Release APK（依赖本地签名材料） |
| `./gradlew :app:distRelease` | 构建 Release 并复制到仓库 `build/android/` |
| `./gradlew :app:installDebug` | 安装到已连接设备 |
| `./gradlew :app:lintDebug` | Android Lint |

当前没有测试源集，改动后至少跑 `:app:assembleDebug`，涉及资源或清单时再跑 `:app:lintDebug`。未经明确要求不要启动模拟器 / 设备或浏览器验证。

版本号在 `app/build.gradle.kts` 的 `versionName`，需与 `../desktop/mygo.json` 的 `version` 保持一致；`versionCode` 每次发版递增。

## 结构

| 路径 | 职责 |
| --- | --- |
| `app/src/main/java/com/kuriyona/statusneko/MainActivity.java` | 底部导航与页面切换；前台 1 秒刷新实时数据、60 秒刷新屏幕时间 / 健康 / 记录；上传与健康授权入口 |
| `.../HomePage.java` | 首页：端点开关、自动上传、立即 / 覆盖上传、实时数据、7 天屏幕时间、健康卡片 |
| `.../RecordsPage.java` | 记录页：一天内的上传历史，点开查看请求体 |
| `.../SettingsPage.java` | 设置页：端点增删改、设备名、设备类别（自动 / 手机 / 平板）、上传间隔 |
| `.../Ui.java` | 共用 View 构建片段 |
| `.../Recorder.java` | 电量、网络、声音模式、免打扰、`UsageStatsManager` 亮屏时长 |
| `.../HealthReader.java` | Health Connect 授权与最近 7 天步数 / 心率 / 睡眠（含阶段）读取 |
| `.../UploadLogStore.java` | 上传历史持久化（SharedPreferences `upload_logs`，保留 24 小时） |
| `.../Scheduler.java` | 唯一的周期上传任务与可配置间隔 |
| `.../UploadConfig.java` | 上传设置与最近结果（SharedPreferences `upload`） |
| `.../Uploader.java` | 构造并发送 `POST /status/v1`，按增量 / 7 天 / 覆盖组织载荷 |
| `.../UploadWorker.java` | 周期上传任务入口（自动、增量） |
| `.../HealthPermissionRationaleActivity.java` | Health Connect 权限说明页 |
| `app/src/main/res/drawable/ic_launcher_foreground.xml` | 自适应图标前景（由 `../assets/icon.svg` 缩放生成） |
| `app/src/main/res/mipmap-anydpi-v26/` | 自适应图标（minSdk 26，无低版本位图） |
| `app/src/main/res/values-v31/` | Android 12+ 动态取色主题 |

## 不变量

- 默认不联网：只有配置并启用上传端点后才访问对应地址；`INTERNET` 仅用于该路径，不要新增其它网络调用。
- 上传默认关闭；token 存在应用私有 `SharedPreferences`，不写日志。地址接受 http/https，建议 HTTPS。
- 上传端点各自可启用；自动上传开关只控制周期任务，手动 / 覆盖上传不受它限制。周期任务只保留唯一任务 `status_upload_periodic`，间隔取 `UploadConfig.intervalMinutes`（15–1440）；旧版 `status_record` / `status_upload_once` 在启动时取消。
- `platform` 默认按 `WindowSizeClass` 宽度类别判断手机 / 平板（`>= 600dp` 为平板），设置页的设备类别可覆盖自动判断；该值与 `deviceName` 共同构成服务端设备键。
- 无「使用情况访问」时 `screenUsage` 上传为 `null`，不能伪装成 7 天全 0。
- 屏幕时间只统计亮屏区间：配对 `SCREEN_INTERACTIVE` / `SCREEN_NON_INTERACTIVE`，未闭合区间按查询结束时间补齐；无使用情况权限时返回空列表，由 UI 提示并给跳转入口。
- `Recorder.weeklyScreenTime` 返回按天升序的 7 项，最后一项是今天；界面倒序展示。
- 上传历史由 `UploadLogStore` 保存，保留不超过 24 小时（上限 200 条），每次上传记录触发方式、模式、范围与请求体；读写均 `synchronized`，损坏的 JSON 视为空存储。
- 健康数据只从 Health Connect 读取；授权、SDK 不可用或读取失败时省略 `health`，不得伪造数值。Health Connect 的 suspend API 由 `HealthReader` 的阻塞桥接调用，必须在后台线程执行。
- 上传的健康数据按天（`health.days`，最多 7 天）组织：每日步数合计、当日全部心率样本、按醒来日期归组的睡眠会话与阶段；某类权限缺失时省略对应字段。增量上传与 `screenUsage` 一样从上次成功上传当天起算；`health.days` 额外包含前一天（最多 7 项），读取范围再前移一天，避免跨午夜开始或延迟同步的睡眠会话漏传。
- 前台实时卡片（电量 / 网络 / 声音模式 / 免打扰）每 1 秒刷新且不显示「更新于」；屏幕时间、健康数据与记录页每 60 秒刷新。
- 周期任务用 `enqueueUniquePeriodicWork(..., UPDATE)` 保证只有一个实例，关闭时 `cancelUniqueWork`；开关状态与任务状态同步写入。
- 读取用量统计、Health Connect、上传与写历史等阻塞操作放在后台线程，结果回主线程更新视图。
- 界面尺寸统一走 `Ui.dp()`，颜色取主题 attr（`MaterialColors`）以适配深色与动态取色；不要硬编码颜色。
- 版本、`applicationId`、`namespace` 与 SharedPreferences 文件名是持久化契约，改名需迁移。
- `release.jks` 与 `keystore.properties` 是本地签名材料，已 gitignore；不要提交、不要改密码。`keystore.properties` 缺失时 `distRelease` 必须失败而不是产出未签名包。
- `distRelease` 的输出路径与文件名（`build/android/status-neko-<version>-release.apk`）是统一构建脚本的契约。
