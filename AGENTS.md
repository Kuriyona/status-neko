# Status Neko（Monorepo）

单一仓库，两个相互独立的客户端。

| 目录 | 项目 | 语言 / 构建 | 文档 |
| --- | --- | --- | --- |
| `desktop/` | Windows 状态采集器 | Go 1.27 + MyGo | [desktop/AGENTS.md](desktop/AGENTS.md) |
| `android/` | Android 状态查看 / 记录 | Java + Gradle | [android/AGENTS.md](android/AGENTS.md) |

## 命令

各自在子目录中执行，互不依赖：

| 目录 | 命令 | 说明 |
| --- | --- | --- |
| 根目录 | `.\scripts\build.ps1` | 构建两端，产物汇总到 `build/`（`-Target desktop\|android` 可只构建一端） |
| `desktop/` | `go test ./...` | 面板逻辑与格式化测试，无需窗口 |
| `desktop/` | `go build ./...`、`go vet ./...` | 编译与静态检查 |
| `desktop/` | `go tool mygo dev` / `go tool mygo build` | 开发运行 / 打包 |
| `android/` | `./gradlew :app:assembleDebug` | 构建 Debug APK |
| `android/` | `./gradlew :app:lintDebug` | Android Lint |

改动后至少跑所属子项目的那组检查。未经明确要求不要启动 GUI 或浏览器验证。

## 版本

修改版本号时同步两处：

- `desktop/mygo.json` 的 `version`
- `android/app/build.gradle.kts` 的 `versionName`

## 文档

- 改动上传协议（字段、`schemaVersion`、鉴权、错误码、合并 / 覆盖规则）时，同步更新 `API.md`。
- `API.md` 不写死客户端版本号。

## 结构约束

- 两端代码不共享构建系统；不要在仓库根目录放置 Go 或 Gradle 构建脚本。
- 生成产物不提交：`desktop/build/`、`android/build/`、`android/app/build/`、`android/.gradle/`、`android/local.properties`。
- 默认不联网：上传仅在用户启用后访问配置的地址；新增依赖前确认不需要额外的网络权限。
