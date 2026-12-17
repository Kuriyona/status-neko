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
| `platform` | 客户端判断 | `windows-desktop` / `windows-laptop` / `android-phone` / `android-tablet` |
| `deviceName` | 自动获取 | Windows 主机名；Android `Build.MODEL` |
| `customName` | 用户配置，可选 | 仅用于展示；不参与设备标识 |

`customName` 非空时展示它，否则展示 `deviceName`。主机名或型号改变会被视为新设备。Android 默认按 `WindowSizeClass` 的宽度类别判断：Medium 及以上（`>= 600dp`）为 `android-tablet`，否则为 `android-phone`；用户可在设置中手动指定，切换后会改变设备键。

## 请求

```json
{
  "schemaVersion": 2,
  "client": "status-neko-desktop",
  "version": "<客户端版本>",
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
| `schemaVersion` | 是 | integer | 桌面端与 Android 均为 `2`；服务端拒绝高于自身支持的版本 |
| `client` | 是 | string | `status-neko-desktop` 或 `status-neko-android` |
| `version` | 是 | string | 客户端版本，与发布版本一致 |
| `platform` | 是 | string | 见上表 |
| `deviceName` | 是 | string | 1–512 字符 |
| `customName` | 否 | string | 为空或省略时不参与展示 |
| `sentAt` | 是 | string | RFC 3339 带时区，客户端发送时间 |
| `mode` | 否 | string | `merge`（默认）或 `overwrite` |
| `payload` | 是 | object | 按 `platform` 定义的负载 |

时间统一为 RFC 3339 带时区。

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
  "audio": {
    "ringMode": "vibrate",
    "doNotDisturb": false
  },
  "screenUsage": [
    { "date": "2026-12-04", "screenOnSec": 18342 },
    { "date": "2026-12-05", "screenOnSec": 20117 },
    { "date": "2026-12-06", "screenOnSec": 9540 },
    { "date": "2026-12-07", "screenOnSec": 17220 },
    { "date": "2026-12-08", "screenOnSec": 21003 },
    { "date": "2026-12-09", "screenOnSec": 19980 },
    { "date": "2026-12-10", "screenOnSec": 7200 }
  ],
  "health": {
    "days": [
      {
        "date": "2026-12-04",
        "steps": 18342,
        "heartRate": [
          { "bpm": 72, "at": "2026-12-04T08:00:00+08:00" },
          { "bpm": 81, "at": "2026-12-04T08:15:00+08:00" }
        ],
        "sleep": [
          {
            "start": "2026-12-03T23:20:00+08:00",
            "end": "2026-12-04T07:10:00+08:00",
            "minutes": 470,
            "stages": [
              { "stage": "light", "start": "2026-12-03T23:20:00+08:00", "end": "2026-12-04T00:05:00+08:00" },
              { "stage": "deep", "start": "2026-12-04T00:05:00+08:00", "end": "2026-12-04T01:40:00+08:00" }
            ]
          }
        ]
      }
    ]
  }
}
```

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `battery.percent` | integer \| null | `0..100`；读不到时为 `null` |
| `battery.charging` | boolean | 是否正在充电 |
| `network.type` | string | `wifi` / `cellular` / `ethernet` / `vpn` / `bluetooth` / `other` / `none` |
| `audio.ringMode` | string | `ring` / `vibrate` / `silent`（响铃 / 震动 / 静音） |
| `audio.doNotDisturb` | boolean | 免打扰是否开启 |
| `screenUsage` | array \| null | 按 `date` 升序，最后一项为今天；无使用情况权限时为 `null` |
| `screenUsage[].date` | string | 设备本地日期 `YYYY-MM-DD` |
| `screenUsage[].screenOnSec` | integer | 当日亮屏秒数，`>= 0` |
| `health` | object \| 省略 | Health Connect 数据；无权限或不可用时整段省略 |
| `health.days` | array | 按 `date` 升序的每日健康数据，最多 7 项 |
| `health.days[].date` | string | 设备本地日期 `YYYY-MM-DD` |
| `health.days[].steps` | integer | 当日累计步数，`>= 0`；无步数权限时省略 |
| `health.days[].heartRate` | array | 当日全部心率样本，按 `at` 升序；无心率权限时省略，无样本时为 `[]` |
| `health.days[].heartRate[].bpm` | integer | 每分钟心跳数，`> 0` |
| `health.days[].heartRate[].at` | string | 该次测量时间 |
| `health.days[].sleep` | array | 当日醒来的睡眠会话，按 `start` 升序；无睡眠权限时省略，无数据时为 `[]` |
| `health.days[].sleep[].start` | string | 入睡时间 |
| `health.days[].sleep[].end` | string | 醒来时间 |
| `health.days[].sleep[].minutes` | integer | 该会话分钟数，`>= 0` |
| `health.days[].sleep[].stages` | array | 该会话的睡眠阶段；无阶段数据时为 `[]` |
| `health.days[].sleep[].stages[].stage` | string | `unknown` / `awake` / `sleeping` / `out_of_bed` / `light` / `deep` / `rem` / `awake_in_bed` |
| `health.days[].sleep[].stages[].start` | string | 阶段开始时间 |
| `health.days[].sleep[].stages[].end` | string | 阶段结束时间 |

`screenUsage: null` 表示无法读取；`[]` 或全 0 表示确实没有亮屏记录。增量上传时
`screenUsage` 与 `health.days` 只包含尚未上传成功的日期（各自最多 7 项），不要求固定 7 项。
`health.days` 额外包含上次成功上传日期的前一天，用于补齐跨午夜开始或延迟同步的睡眠会话；
服务端按 `date` upsert，重复上传同一天是幂等的。

`health` 整段省略表示 Health Connect 不可用；`health.days[].steps` / `heartRate` / `sleep`
按权限分别省略，表示该类数据当前不可用，合并时应保留服务端已有值。

## payload：Desktop

```json
{
  "media": {
    "app": "Spotify",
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
  "apps": {
    "编辑器": "2026-12-10T21:28:02+08:00",
    "Spotify": "2026-12-10T21:29:45+08:00"
  }
}
```

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `media` | object \| null | 当前媒体会话；无会话或媒体应用未启用时为 `null` |
| `media.app` | string | 媒体应用的显示名称（用户在面板中配置，缺省为媒体应用名） |
| `media.status` | string | `playing` / `paused` / `stopped` / `opened` / `changing` / `closed` |
| `media.at` | string | 采样时间 |
| `resource` | object | 最近一次资源采样 |
| `resource.cpuPct` | number | `0..100` |
| `resource.memUsedBytes` | integer | 已用内存字节数 |
| `resource.memTotalBytes` | integer | 总内存字节数 |
| `resource.gpuPct` | number | `0..100`；无计数器时为 `0` |
| `resource.at` | string | 采样时间 |
| `apps` | object | 显示名称 → 最后使用时间；只含用户启用的应用，最多 n 个，显示名称相同的应用合并为一项 |
| `apps.*` | string | RFC 3339 带时区 |

不包含 `memPct`，由服务端按 `memUsedBytes / memTotalBytes` 计算。

## 合并与覆盖

### `merge`（默认）

按 `platform` + `deviceName` 定位设备，逐段应用：

| 数据 | 规则 |
| --- | --- |
| `battery` / `network` / `audio` | 以 `sentAt` 为时间戳，不早于已存时间才覆盖 |
| `resource` / `media` | 以各自 `at` 为时间戳，不早于已存时间才覆盖；`media: null` 表示当前无会话或媒体应用未启用 |
| `apps` | 以显示名称为键 upsert，新时间不早于已存时间才覆盖 |
| `screenUsage` | 以 `date` 为键 upsert，同一天覆盖旧值 |
| `health.days` | 以 `date` 为键 upsert；出现的天内 `steps` / `heartRate` / `sleep` 分别覆盖，未出现的日期或字段保留旧值 |
| 设备元信息 | `version`、`deviceName`、`customName` 直接覆盖 |
| `lastSeenAt` | 取 `max(旧值, sentAt)` |
| 未出现的字段 | 保留服务端已有数据 |

重复上传是幂等的：时间戳比较、键去重和同日 upsert 保证重试结果不变。

### `overwrite`

先清空该设备（`platform` + `deviceName`）的 `payload`，再写入本次 `payload`，设备元信息照常更新。

- 只由用户显式触发，客户端在操作前提示会清空服务端历史。
- 桌面端发送启用应用中的最近 n 个（键为显示名称）及其最后使用时间，以及当前媒体 / 资源状态；媒体应用未启用时 `media` 为 `null`。
- Android 发送完整的电量、网络、声音模式、免打扰、7 天屏幕时间与 7 天 Health Connect 数据（按天的步数、全部心率样本、睡眠会话与阶段）。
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
    "apps": 3,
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
| 413 | `payload_too_large` | 请求体超过 1 MiB |
| 429 | `rate_limited` | 请求过于频繁，可重试 |
| 500 | `internal` | 服务端内部错误，可重试 |

2xx 以外的响应应尽量返回上面的错误结构；客户端在网络错误、5xx、408、429 时重试，其余 4xx 不重试。

## 限制与校验

- 请求体上限 1 MiB。
- `screenUsage` 与 `health.days` 最多各 7 项；`apps` 只包含用户启用的应用，键为显示名称，最多 n 个。
- 字符串字段最长 512 字符，服务端可选择拒绝超长值。
- `sentAt`、`at` 以及 `apps` 的时间值必须带时区；允许客户端时钟偏差 ±24 小时。
- `screenOnSec >= 0`；`battery.percent` 为 `null` 或 `0..100`。
- `health.days[].date` 为 `YYYY-MM-DD`；`steps >= 0`；`heartRate[].bpm > 0`；`sleep[].minutes >= 0`。
- 服务端应按设备键保存；屏幕使用与健康数据按天保留 7 天，标量只保留最新值。
- 未知字段应被忽略，便于客户端先行升级。

## 客户端行为

### Desktop

- 默认关闭上传；可保存多个上传端点（地址 + token），分别启用后同一份数据会发送到所有启用的端点。自定义设备名与上传间隔为全局设置。
- 上传间隔默认 60 秒，可配置范围 10–3600 秒；与采样间隔解耦。
- `platform` 由系统电池判断：有电池为 `windows-laptop`，否则 `windows-desktop`。
- 每次上传发送当前快照：只含已启用的媒体应用（`app` 为显示名称）与资源状态，以及已启用应用中的最近 n 个（键为显示名称）；不做增量。
- 应用列表与媒体应用列表分开配置：每个应用默认关闭，可自定义显示名称；显示名称留空时使用应用名（媒体应用为媒体会话应用名）。显示名称相同的应用在上传时合并为一项。
- 启用或设置显示名称后该应用配置长期保留；未配置的应用随本地使用记录按保留天数清理。
- `apps` 数量上限 n 默认 5，可配置范围 1–100，只作用于 `apps`；媒体每次只上传当前会话。
- 当前前台应用即使本地尚无使用记录，只要已启用也按 `sentAt` 记为刚使用。
- 所有启用的端点都必须接受；任一端点失败即视为本次失败，下次重传（服务端按时间戳与键去重，重传幂等）。
- 面板提供「立即上传」（`merge`）与「覆盖上传」（`overwrite`）。

### Android

- 默认关闭上传；可保存多个上传端点（地址 + token），在首页分别启用，同一份数据会依次发送到所有启用的端点。自定义设备名与上传间隔在设置页配置。
- 自动上传默认关闭，间隔默认 15 分钟、可配置 15–1440 分钟（受 WorkManager 限制）；手动上传不受自动上传开关限制。
- 「立即上传」在 `merge` 下可选增量或最近 7 天：增量只发送自上次成功上传当天起的屏幕日期与健康日期（各自最多 7 天），最近 7 天全量重发；「覆盖上传」先弹确认框，再使用 `overwrite` 发送完整 7 天数据。
- 电量、网络、声音模式与免打扰每次发送当前值；健康数据来自 Health Connect，按天发送步数、全部心率样本、睡眠会话及阶段，未授权或不可用时省略 `health` 或相应字段。
- `platform` 默认按 `WindowSizeClass` 宽度类别发送 `android-phone` 或 `android-tablet`（Medium 及以上为平板）；设置页可手动指定，手动值优先。
- 每次上传（手动 / 自动）记录到本地上传历史，最多保留 24 小时；记录包含时间、触发方式、增量 / 7 天 / 覆盖与当时发送的请求体。
- 无「使用情况访问」权限时发送 `screenUsage: null`。

## 版本与兼容

- `schemaVersion` 独立于客户端版本。新增可选字段不升级版本；破坏性变更才升级。
- 桌面端当前为 `2`（载荷用 `apps`）；Android 当前为 `2`（`health` 改为按天的 `days`，Android `1` 的单项健康字段不再发送）。
- 发布新的 `schemaVersion` 前，服务端应先兼容旧客户端；新客户端不得依赖旧服务端理解新增的可选字段。
