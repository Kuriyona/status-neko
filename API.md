# Status Neko 上传 API

Status Neko 客户端把设备状态上传到自建接口。本文是服务端与客户端的共同契约，客户端实现见
[`desktop/internal/upload`](desktop/internal/upload) 与 [`android/app/src/main/java/com/kuriyona/statusneko`](android/app/src/main/java/com/kuriyona/statusneko)。

## 传输与鉴权

| 项目 | 约定 |
| --- | --- |
| 方法 / 路径 | `POST /status/v1` |
| 请求体 | UTF-8 JSON |
| 鉴权 | 请求头 `X-Auth-Token: <token>` |
| 响应 | UTF-8 JSON，`Cache-Control: no-store` |
| 协议 | http 与 https 均可；token 在 http 下为明文，建议部署 HTTPS |

客户端上传地址由用户完整配置（例如 `https://status.example.com/status/v1`）。
服务端应使用常量时间比较 token，且不得把 token 写入日志或错误响应。

## 设备标识

不发送独立的设备 ID。服务端以 **`platform` + `deviceName`** 作为设备主键。

| 字段 | 来源 | 说明 |
| --- | --- | --- |
| `platform` | 客户端判断 | `windows-desktop` / `windows-laptop` / `android` |
| `deviceName` | 自动获取 | Windows 主机名；Android `Build.MODEL` |
| `customName` | 用户配置，可选 | 仅用于展示；不参与设备标识 |

`customName` 非空时展示它，否则展示 `deviceName`。主机名或型号改变会被视为新设备。

## 请求

```json
{
  "schemaVersion": 1,
  "client": "status-neko-desktop",
  "version": "0.2.0",
  "platform": "windows-desktop",
  "deviceName": "DESKTOP-7QK2",
  "customName": "书房主机",
  "sentAt": "2026-12-10T21:30:00+08:00",
  "mode": "merge",
  "payload": {}
}
```

| 字段 | 必填 | 类型 | 说明 |
| --- | --- | --- | --- |
| `schemaVersion` | 是 | integer | 当前为 `1`；服务端拒绝高于自身支持的版本 |
| `client` | 是 | string | `status-neko-desktop` 或 `status-neko-android` |
| `version` | 是 | string | 客户端版本，与发布版本一致 |
| `platform` | 是 | string | 见上表 |
| `deviceName` | 是 | string | 1–512 字符 |
| `customName` | 否 | string | 为空或省略时不参与展示 |
| `sentAt` | 是 | string | RFC 3339 带时区，客户端发送时间 |
| `mode` | 否 | string | `merge`（默认）或 `overwrite` |
| `payload` | 是 | object | 按 `platform` 定义的负载 |

时间统一为 RFC 3339 带时区。数组按时间升序发送。

## payload：Android

```json
{
  "battery": {
    "percent": 82,
    "charging": true
  },
  "network": {
    "type": "wifi"
  },
  "screenUsage": [
    { "date": "2026-12-04", "screenOnSec": 18342 },
    { "date": "2026-12-05", "screenOnSec": 20117 },
    { "date": "2026-12-06", "screenOnSec": 9540 },
    { "date": "2026-12-07", "screenOnSec": 17220 },
    { "date": "2026-12-08", "screenOnSec": 21003 },
    { "date": "2026-12-09", "screenOnSec": 19980 },
    { "date": "2026-12-10", "screenOnSec": 7200 }
  ]
}
```

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `battery.percent` | integer \| null | `0..100`；读不到时为 `null` |
| `battery.charging` | boolean | 是否正在充电 |
| `network.type` | string | `wifi` / `cellular` / `ethernet` / `vpn` / `bluetooth` / `other` / `none` |
| `screenUsage` | array \| null | 7 项，按 `date` 升序，最后一项为今天；无使用情况权限时为 `null` |
| `screenUsage[].date` | string | 设备本地日期 `YYYY-MM-DD` |
| `screenUsage[].screenOnSec` | integer | 当日亮屏秒数，`>= 0` |

`screenUsage: null` 表示无法读取；`[]` 或全 0 表示确实没有亮屏记录。

## payload：Desktop

```json
{
  "media": {
    "app": "Spotify.exe",
    "title": "夜に駆ける",
    "artist": "YOASOBI",
    "album": "THE BOOK",
    "status": "playing",
    "at": "2026-12-10T21:29:45+08:00"
  },
  "resource": {
    "cpuPct": 12.4,
    "memUsedBytes": 8589934592,
    "memTotalBytes": 17179869184,
    "gpuPct": 3.1,
    "at": "2026-12-10T21:29:45+08:00"
  },
  "foreground": [
    {
      "app": "Code.exe",
      "title": "API.md - status-neko",
      "startedAt": "2026-12-10T21:20:11+08:00",
      "endedAt": "2026-12-10T21:28:02+08:00"
    }
  ]
}
```

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `media` | object \| null | 当前媒体会话；无会话时为 `null` |
| `media.status` | string | `playing` / `paused` / `stopped` / `opened` / `changing` / `closed` |
| `media.at` | string | 采样时间 |
| `resource` | object | 最近一次资源采样 |
| `resource.cpuPct` | number | `0..100` |
| `resource.memUsedBytes` | integer | 已用内存字节数 |
| `resource.memTotalBytes` | integer | 总内存字节数 |
| `resource.gpuPct` | number | `0..100`；无计数器时为 `0` |
| `resource.at` | string | 采样时间 |
| `foreground` | array | 已闭合的前台区间，按 `startedAt` 升序；不含进行中的区间 |
| `foreground[].app` | string | 应用名 |
| `foreground[].title` | string | 窗口标题，可能为空 |
| `foreground[].startedAt` | string | 进入时间 |
| `foreground[].endedAt` | string | 退出时间 |

不包含 `memPct`，由服务端按 `memUsedBytes / memTotalBytes` 计算。

## 合并与覆盖

### `merge`（默认）

按 `platform` + `deviceName` 定位设备，逐段应用：

| 数据 | 规则 |
| --- | --- |
| `battery` / `network` | 以 `sentAt` 为时间戳，不早于已存时间才覆盖 |
| `resource` / `media` | 以各自 `at` 为时间戳，不早于已存时间才覆盖；`media: null` 表示当前无会话 |
| `foreground` | 以 `(app, startedAt)` 为键去重追加；同键保留较大的 `endedAt` |
| `screenUsage` | 以 `date` 为键 upsert，同一天覆盖旧值 |
| 设备元信息 | `version`、`deviceName`、`customName` 直接覆盖 |
| `lastSeenAt` | 取 `max(旧值, sentAt)` |
| 未出现的字段 | 保留服务端已有数据 |

重复上传是幂等的：时间戳比较、键去重和同日 upsert 保证重试结果不变。

### `overwrite`

先清空该设备（`platform` + `deviceName`）的 `payload`，再写入本次 `payload`，设备元信息照常更新。

- 只由用户显式触发，客户端在操作前提示会清空服务端历史。
- 桌面端发送本地保留窗口内的全部前台区间（最多 1000 条）与当前媒体 / 资源状态。
- Android 发送完整的电量、网络与 7 天屏幕时间。
- 不作为失败重试路径。

## 响应

成功：

```json
{
  "ok": true,
  "mode": "merge",
  "platform": "windows-desktop",
  "deviceName": "DESKTOP-7QK2",
  "receivedAt": "2026-12-10T21:30:01+08:00",
  "applied": {
    "foreground": 2,
    "screenUsage": 0
  }
}
```

| 字段 | 说明 |
| --- | --- |
| `ok` | 成功时为 `true` |
| `mode` | 实际应用的写入模式 |
| `platform` / `deviceName` | 服务端定位到的设备键 |
| `receivedAt` | 服务端接收时间 |
| `applied` | 本次实际写入的条数，可按平台省略不相关的键 |

失败：

```json
{
  "ok": false,
  "error": {
    "code": "invalid_payload",
    "message": "payload.screenUsage must contain at most 7 items"
  }
}
```

| HTTP | `code` | 场景 |
| --- | --- | --- |
| 400 | `invalid_json` | 请求体不是合法 JSON |
| 400 | `invalid_payload` | 字段缺失、类型或范围错误 |
| 400 | `unsupported_schema` | `schemaVersion` 高于服务端支持 |
| 401 | `unauthorized` | 缺少或错误的 `X-Auth-Token` |
| 413 | `payload_too_large` | 请求体超过 256 KiB |
| 429 | `rate_limited` | 请求过于频繁，可重试 |
| 500 | `internal` | 服务端内部错误，可重试 |

2xx 以外的响应应尽量返回上面的错误结构；客户端在网络错误、5xx、408、429 时重试，其余 4xx 不重试。

## 限制与校验

- 请求体上限 256 KiB。
- `foreground` 最多 1000 项；`screenUsage` 最多 7 项。
- 字符串字段最长 512 字符，服务端可选择拒绝超长值。
- `sentAt`、`at`、`startedAt`、`endedAt` 必须带时区；允许客户端时钟偏差 ±24 小时。
- `screenOnSec >= 0`；`battery.percent` 为 `null` 或 `0..100`。
- 服务端应按设备键保存；前台区间与屏幕使用保留 7 天，标量只保留最新值。
- 未知字段应被忽略，便于客户端先行升级。

## 客户端行为

### Desktop

- 默认关闭上传；可保存多个上传端点（地址 + token），分别启用后同一份数据会发送到所有启用的端点。自定义设备名与上传间隔为全局设置。
- 上传间隔默认 60 秒，可配置范围 10–3600 秒；与采样间隔解耦。
- `platform` 由系统电池判断：有电池为 `windows-laptop`，否则 `windows-desktop`。
- 以本地事件 `seq` 为游标，每次只发新闭合的前台区间；首次运行从当前序号开始，不补传历史。
- 所有启用的端点都接受后才推进游标；任一端点失败则保留游标，下次重发（服务端按时间戳与键去重）。
- 面板提供「立即上传」（`merge`）与「覆盖上传」（`overwrite`）。

### Android

- 默认关闭上传；可保存多个上传端点（地址 + token），分别启用后同一份数据会依次发送到所有启用的端点。自定义设备名为全局设置。
- 周期任务受 WorkManager 限制，最短 15 分钟；启用后随周期任务上传。
- 「立即上传」使用 `merge`；「覆盖上传」先弹确认框，再使用 `overwrite`。
- 7 天屏幕数据每次全量发送，服务端按日期 upsert；电量与网络发送当前值。
- 无「使用情况访问」权限时发送 `screenUsage: null`。

## 版本与兼容

- `schemaVersion` 独立于客户端版本。新增可选字段不升级版本；破坏性变更升为 `2`。
- 当前客户端版本 `0.2.0`，`schemaVersion` 为 `1`。
- 发布新的 `schemaVersion` 前，服务端应先兼容旧客户端；新客户端不得依赖旧服务端理解新增的可选字段。
