# Status Neko for Android

Android 端的本地状态记录器。界面用原生 View + Material 3 构建，无 WebView；默认不联网，可选把状态上传到自建接口。

## 功能

三个页面（底部导航）：

- **首页**：上传端点开关、自动上传开关、立即上传（增量 / 最近 7 天）与覆盖上传；电量、网络、响铃 / 静音 / 震动、免打扰每 1 秒刷新；最近 7 天屏幕时间；来自 Health Connect 的最新心率、今日步数与最近睡眠。
- **记录**：每次上传的历史，最多保留 24 小时；显示时间、手动 / 自动、增量 / 7 天 / 覆盖，点开可查看当时发送的请求体。
- **设置**：上传端点（地址 + `X-Auth-Token`）、自定义设备名、设备类别（自动 / 手机 / 平板）、自动上传间隔（15–1440 分钟）。

- **屏幕时间**：通过 `UsageStatsManager` 统计最近 7 天每天设备亮屏总时长，只包括亮屏时长，不记录应用明细。
- **健康数据**：通过 Health Connect 读取心率、步数与睡眠，可单独授权；未授权时不上传健康数据。
- **可选上传**：默认关闭，启用后按配置的间隔上传；契约见 [API.md](../API.md)。

## 构建

JDK 17+，Android SDK 37：

```sh
cd android
./gradlew :app:assembleDebug     # Windows: gradlew.bat
./gradlew :app:installDebug      # 安装到已连接设备
./gradlew :app:assembleRelease   # 签名 release APK
./gradlew :app:distRelease       # 构建 release 并复制到 ../build/android/
```

APK 输出到 `app/build/outputs/apk/`；`distRelease` 额外把签名包复制为 `<仓库>/build/android/status-neko-<version>-release.apk`。

## 签名

release 签名材料只保存在本地，已在 `.gitignore` 中排除，**不要提交**：

- `release.jks`：签名密钥，务必另行备份（丢失后无法覆盖升级已发布的应用）。
- `keystore.properties`：

```properties
storeFile=release.jks
storePassword=******
keyAlias=status-neko
keyPassword=******
```

新环境没有这两个文件时，按以下方式生成；`keystore.properties` 的密码填 keytool 时设置的值：

```sh
keytool -genkeypair -keystore release.jks -alias status-neko \
  -keyalg RSA -keysize 2048 -validity 10000
```

缺少 `keystore.properties` 时 `:app:distRelease` 会直接报错，`:app:assembleRelease` 仍可生成未签名 APK。

## 权限

| 权限 | 用途 |
| --- | --- |
| `ACCESS_NETWORK_STATE` | 判断当前网络类型 |
| `INTERNET` | 启用上传后访问用户配置的接口 |
| `PACKAGE_USAGE_STATS` | 读取屏幕使用事件（需用户在系统设置中手动授予「使用情况访问」） |
| `health.READ_HEART_RATE` / `READ_STEPS` / `READ_SLEEP` | 读取 Health Connect 中的心率、步数与睡眠 |
| `health.READ_HEALTH_DATA_IN_BACKGROUND` | 自动上传在后台读取健康数据 |

未授予使用情况访问时，屏幕时间区域会显示提示并提供跳转入口，其余功能正常。健康数据未授权时只影响健康卡片与上传中的 `health` 字段。

## 结构

| 路径 | 职责 |
| --- | --- |
| `app/src/main/java/com/kuriyona/statusneko/MainActivity.java` | 底部导航、页面切换、定时刷新与上传 / 健康授权入口 |
| `.../HomePage.java` | 首页：上传开关、实时数据、屏幕时间、健康数据 |
| `.../RecordsPage.java` | 记录页：一天内的上传历史与请求体查看 |
| `.../SettingsPage.java` | 设置页：端点、设备名、设备类别与上传间隔 |
| `.../Ui.java` | 共用 View 构建片段（卡片、输入框、按钮） |
| `.../Recorder.java` | 电量、网络、声音模式、免打扰、屏幕时间读取 |
| `.../HealthReader.java` | Health Connect 授权状态与心率 / 步数 / 睡眠读取 |
| `.../UploadLogStore.java` | 上传历史持久化（SharedPreferences `upload_logs`，保留 24 小时） |
| `.../Scheduler.java` | 可配置间隔的周期上传任务 |
| `.../UploadConfig.java` | 上传设置与最近结果（SharedPreferences `upload`） |
| `.../Uploader.java` | 构造并发送上传请求，按增量 / 7 天 / 覆盖组织载荷 |
| `.../UploadWorker.java` | 周期上传 Worker |
| `.../HealthPermissionRationaleActivity.java` | Health Connect 权限说明页 |
| `app/src/main/res/` | 主题、字符串与底部导航图标（`values-v31` 使用动态取色） |

## 版本

- `app/build.gradle.kts` 的 `versionName`，发版时与桌面端 `desktop/mygo.json` 的 `version` 保持一致。
- `versionCode` 每次发版递增。
