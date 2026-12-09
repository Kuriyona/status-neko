# Status Neko Android

Android 本地状态记录器：电量、网络类型、最近 7 天亮屏时长与历史记录；默认不联网，可选上传到配置的接口。单 Activity、纯 Java 代码构建 Material 3 界面，无 WebView。minSdk 26 / targetSdk 37，Java 17。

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
| `app/src/main/java/com/kuriyona/statusneko/MainActivity.java` | 纯代码构建界面；前台 2 秒刷新实时数据、60 秒刷新屏幕时间与历史 |
| `.../Recorder.java` | 电量、充电状态、网络类型、`UsageStatsManager` 亮屏时长 |
| `.../LogStore.java` | 历史记录持久化（SharedPreferences `fetch_logs`，上限 200 条） |
| `.../Scheduler.java` | WorkManager 周期任务 `status_record` / `status_upload_periodic`（15 分钟）与开关状态 |
| `.../LogWorker.java` | 周期记录入口，调用 `Recorder.record` |
| `.../UploadConfig.java` | 上传设置与最近结果（SharedPreferences `upload`） |
| `.../Uploader.java` | 构造并发送 `POST /status/v1` 请求 |
| `.../UploadWorker.java` | 周期与一次性上传任务 |
| `app/src/main/res/drawable/ic_launcher_foreground.xml` | 自适应图标前景（由 `../assets/icon.svg` 缩放生成） |
| `app/src/main/res/mipmap-anydpi-v26/` | 自适应图标（minSdk 26，无低版本位图） |
| `app/src/main/res/values-v31/` | Android 12+ 动态取色主题 |

## 不变量

- 默认不联网：只有用户启用上传后才访问 `upload.url`；`INTERNET` 仅用于该路径，不要新增其它网络调用。
- 上传默认关闭；token 存在应用私有 `SharedPreferences`，不写日志。地址接受 http/https，建议 HTTPS。
- 上传任务用唯一周期任务 `status_upload_periodic` 与一次性任务 `status_upload_once`；关闭上传时两者都取消。
- 无「使用情况访问」时 `screenUsage` 上传为 `null`，不能伪装成 7 天全 0。
- 屏幕时间只统计亮屏区间：配对 `SCREEN_INTERACTIVE` / `SCREEN_NON_INTERACTIVE`，未闭合区间按查询结束时间补齐；无使用情况权限时返回空列表，由 UI 提示并给跳转入口。
- `Recorder.weeklyScreenTime` 返回按天升序的 7 项，最后一项是今天；界面倒序展示。
- `LogStore` 读写均 `synchronized`，新记录插入头部，超过 200 条丢弃最旧；损坏的 JSON 视为空存储。
- 周期任务用 `enqueueUniquePeriodicWork(..., UPDATE)` 保证只有一个实例，关闭时 `cancelUniqueWork`；开关状态与任务状态同步写入。
- 读取用量统计、写日志等阻塞操作放在后台线程，结果回主线程更新视图。
- 界面尺寸统一走 `dp()`，颜色取主题 attr（`MaterialColors`）以适配深色与动态取色；不要硬编码颜色。
- 版本、`applicationId`、`namespace` 与 SharedPreferences 文件名是持久化契约，改名需迁移。
- `release.jks` 与 `keystore.properties` 是本地签名材料，已 gitignore；不要提交、不要改密码。`keystore.properties` 缺失时 `distRelease` 必须失败而不是产出未签名包。
- `distRelease` 的输出路径与文件名（`build/android/status-neko-<version>-release.apk`）是统一构建脚本的契约。
