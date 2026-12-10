# Status Neko

跨平台的本地状态采集工具集，当前版本 **0.4.0**。默认只把数据保存在设备本地；可选择上传到自建接口，契约见 [API.md](API.md)。

| 组件 | 平台 | 技术栈 | 采集内容 |
| --- | --- | --- | --- |
| [`desktop/`](desktop/) | Windows 10+ | Go 1.27 + [MyGo](https://mygo.run) 原生 UI | SMTC 媒体播放、CPU / 内存 / GPU、前台应用使用区间 |
| [`android/`](android/) | Android 8.0+（API 26） | Java + Material 3 + WorkManager | 电量、网络、声音模式、免打扰、屏幕使用时间、Health Connect 健康数据、上传历史 |

## 仓库结构

```text
status-neko/
├── API.md                  # 上传接口契约
├── assets/icon.svg         # 图标母版（所有客户端由此生成）
├── scripts/build.ps1       # 统一构建脚本（两端 → build/）
├── desktop/                # Windows 桌面端（Go，模块根目录）
│   ├── main.go             # 启动装配：单实例锁、托盘、窗口、开机自启
│   ├── panel.go            # MyGo 管理面板
│   ├── internal/           # 采集、配置、事件模型、bbolt 日志、引擎
│   ├── resources/          # 图标
│   └── mygo.json           # 打包配置（名称、identifier、版本）
└── android/                # Android 客户端（Gradle 根目录）
    ├── app/                # 应用模块（Java 源码与资源）
    ├── gradle/             # Gradle Wrapper
    └── build.gradle.kts
```

## 快速开始

### 一键构建

```powershell
.\scripts\build.ps1                 # 构建两端，产物汇总到 build\
.\scripts\build.ps1 -Target android # 只构建 Android
.\scripts\build.ps1 -Target desktop # 只构建桌面端
```

产物：`build\desktop\`（桌面端打包目录）与 `build\android\status-neko-<version>-release.apk`（签名 release APK）。

### Windows 桌面端

```sh
cd desktop
go test ./...        # 面板逻辑与格式化测试，无需窗口
go build ./...       # 编译检查
go tool mygo dev     # 开发运行（热重载）
go tool mygo build   # 打包到 desktop/build/<os>-<arch>/
```

配置与日志位于 `%AppData%\Status Neko\`：`config.json`（0600）与 `journal.db`。详见 [desktop/README.md](desktop/README.md)。

### Android

```sh
cd android
./gradlew :app:assembleDebug    # Windows 上用 gradlew.bat
```

安装后可执行 `./gradlew :app:installDebug` 装到已连接的设备。屏幕使用时间需要手动授予「使用情况访问」权限；心率、步数与睡眠需要 Health Connect 授权。详见 [android/README.md](android/README.md)。

## 版本

当前为 `0.4.0`，两个组件的版本号需要同步维护：

- 桌面端：`desktop/mygo.json` 的 `version`
- Android：`android/app/build.gradle.kts` 的 `versionName`（`versionCode` 为单调递增整数）

## 开发约定

仓库级约定见 [AGENTS.md](AGENTS.md)，桌面端的采集不变量见 [desktop/AGENTS.md](desktop/AGENTS.md)，Android 端见 [android/AGENTS.md](android/AGENTS.md)。

## TODO

- 桌面端 Windows 服务模式（当前为登录后常驻进程）。
- 桌面端媒体封面与播放进度（当前只有元数据与状态）。
