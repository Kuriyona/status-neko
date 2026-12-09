# Status Neko for Android

Android 端的本地状态记录器，版本 **0.1.0**。界面用原生 View + Material 3 构建，无 WebView、不联网。

## 功能

- **实时数据**：读取当前电量、充电状态与网络类型（Wi-Fi / 移动网络 / 以太网 / VPN 等），前台每 2 秒刷新。
- **屏幕时间**：通过 `UsageStatsManager` 统计最近 7 天每天设备亮屏总时长，只包括亮屏时长，不记录应用明细。
- **自动记录**：可选的 WorkManager 周期任务，每 15 分钟把电量与网络状态写入本地历史。
- **历史记录**：最近 200 条记录保存在 `SharedPreferences`，界面显示最近 50 条，可清空。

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
| `PACKAGE_USAGE_STATS` | 读取屏幕使用事件（需用户在系统设置中手动授予「使用情况访问」） |

未授予使用情况访问时，屏幕时间区域会显示提示并提供跳转入口，其余功能正常。

## 结构

| 路径 | 职责 |
| --- | --- |
| `app/src/main/java/com/kuriyona/statusneko/MainActivity.java` | 界面与刷新调度 |
| `.../Recorder.java` | 电量、网络、屏幕时间读取 |
| `.../LogStore.java` | 历史记录持久化（SharedPreferences，上限 200 条） |
| `.../Scheduler.java` | 15 分钟周期任务开关 |
| `.../LogWorker.java` | 周期任务的 Worker 入口 |
| `app/src/main/res/` | 主题与字符串（`values-v31` 使用动态取色） |

## 版本

- `app/build.gradle.kts` 的 `versionName = "0.1.0"`，`versionCode = 1`。
- 发版时 `versionName` 与桌面端 `desktop/mygo.json` 保持一致，`versionCode` 每次递增。
