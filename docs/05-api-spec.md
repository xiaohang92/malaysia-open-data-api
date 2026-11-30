# 05 API 规格

> 字段与 tag 的权威定义是 `.api` 文件（阶段 1：[api/mydata.api](../api/mydata.api)；阶段 3 草案：[api/drafts/stage3-account.api](../api/drafts/stage3-account.api)）。
> 本文件补充：语义、示例、HTTP 头、**错误码（唯一来源）**。规则编号指向 [01](01-business-rules.md)。
> 示例数值取自 2026-11-28 下载的真实快照（数据日期 2026-11-26）。

## 1. 通用约定

| 项 | 约定 |
|---|---|
| Base path | `/v1`；破坏性变更才升 `/v2` |
| 成功 | 直接返回资源 JSON（带 `meta`），不包统一信封（D5） |
| 失败 | `{"code": <int>, "message": "<string>"}` + 对应 HTTP 状态；`message` 不暴露 SQL 或上游错误 |
| 时间 | 日期 `YYYY-MM-DD`；时间戳 RFC3339 UTC（R10） |
| 金额 | JSON 数字，2 位小数，单位 RM |
| 署名 | 数据接口都带 `meta.source`、`meta.license`（R9） |
| 请求 ID | go-zero 的 trace 中间件会把 trace 上下文注入响应头（W3C `traceparent`；以实测为准），排错时让调用方提供 |
| 缓存（阶段 2 起） | 数据接口返回 `ETag`、`Cache-Control: public, max-age=300`；带 `If-None-Match` 命中返回 304 |
| 鉴权（阶段 3 起） | 数据接口：`X-API-Key`；账号接口：`Authorization: Bearer <JWT>` |
| 限流头（阶段 3 起） | 429 响应带 `Retry-After`（秒）。`X-RateLimit-*` 头暂不做（PeriodLimit 不返回剩余次数，要做得自己写 Lua） |

## 2. 阶段 1 接口

### GET /v1/fuel/codes

返回 01 §2.1 的白名单（静态，不查库）。

```json
{
  "items": [
    { "code": "ron95", "label": "RON95", "unit": "RM/litre", "available_from": "2017-03-30",
      "note": "Since 2025-09-30: general market price" },
    { "code": "diesel_eastmsia", "label": "Diesel (East Malaysia)", "unit": "RM/litre", "available_from": "2017-03-30",
      "note": "Meaning changed on 2024-06-10 and 2026-07-01, see docs" }
  ],
  "meta": { "source": "Ministry of Finance, Malaysia via data.gov.my", "license": "CC BY 4.0",
            "data_as_of": "2026-11-26", "ingested_at": "2026-11-28T01:35:02Z" }
}
```

### GET /v1/fuel/latest

| 参数 | 必填 | 默认 | 说明 |
|---|---|---|---|
| `fuel` | 否 | 全部 | 逗号分隔 fuel_code，如 `ron95,ron97`；去重；任何一个不在白名单 → 400 `40002` |
| `series` | 否 | `level` | `level` 或 `change_weekly` |

```json
{
  "effective_date": "2026-11-26",
  "series": "level",
  "prices": [
    { "fuel": "ron95", "value_rm": 3.47 },
    { "fuel": "ron97", "value_rm": 3.75 },
    { "fuel": "diesel", "value_rm": 4.47 }
  ],
  "meta": { "source": "Ministry of Finance, Malaysia via data.gov.my", "license": "CC BY 4.0",
            "data_as_of": "2026-11-26", "ingested_at": "2026-11-28T01:35:02Z" }
}
```

`prices` 按白名单顺序排列。语义见 R7。

### GET /v1/fuel/history

| 参数 | 必填 | 默认 | 说明 |
|---|---|---|---|
| `fuel` | **是** | — | 单个 fuel_code |
| `series` | 否 | `level` | 同上 |
| `from` / `to` | 否 | 不限 | `YYYY-MM-DD`，闭区间 |
| `page` | 否 | 1 | 1–10000 |
| `page_size` | 否 | 50 | 1–200 |

```json
{
  "fuel": "ron95",
  "series": "level",
  "items": [
    { "effective_date": "2026-11-26", "value_rm": 3.47 },
    { "effective_date": "2026-11-19", "value_rm": 3.72 }
  ],
  "page": 1,
  "page_size": 2,
  "total": 489,
  "meta": { "source": "…", "license": "CC BY 4.0", "data_as_of": "2026-11-26", "ingested_at": "…" }
}
```

按 `effective_date` 降序。区间内无数据 → 200 + 空 `items` + `total: 0`。
（数据量很小，offset 分页够用；数据集变大后换游标分页，见 07 §4.4。）

### GET /v1/health

```json
{
  "status": "ok",
  "datasets": [
    { "id": "fuelprice", "data_as_of": "2026-11-26", "ingested_at": "2026-11-28T01:35:02Z",
      "last_run_status": "unchanged", "stale": false }
  ]
}
```

`status = degraded` 当且仅当任一数据集 `stale = true`。HTTP 状态恒为 200：它描述**数据新鲜度**。进程存活探针用 DevServer 的 `/healthz`（阶段 6，09 §4）。不需要 API key。

## 3. 阶段 3 接口（草案）

| 方法 | 路径 | 鉴权 | 说明 |
|---|---|---|---|
| POST | `/v1/account/register` | 无（IP 限流） | 注册，返回 JWT |
| POST | `/v1/account/login` | 无（IP 限流） | 登录，返回 JWT |
| GET | `/v1/account/me` | JWT | 当前用户、套餐 |
| GET | `/v1/account/keys` | JWT | 列出 key（只有前缀） |
| POST | `/v1/account/keys` | JWT | 创建 key；`secret` 只在这次响应里出现 |
| DELETE | `/v1/account/keys/{id}` | JWT | 吊销；≤ 1 秒生效（R12） |
| GET | `/v1/account/usage?from&to&key_id` | JWT | 按日用量，区间 ≤ 90 天 |

数据接口（`/v1/fuel/*`）从阶段 3 起要求 `X-API-Key`，是否允许匿名见 R13。

`POST /v1/account/keys` 返回 200（go-zero 的 `OkJsonCtx` 默认 200，想要 201 得自己写响应）：

```json
{
  "key": { "id": 42, "name": "my-script", "prefix": "mdk_ab12cd34", "status": "active", "created_at": "2027-01-05T02:00:00Z" },
  "secret": "mdk_ab12cd34_xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx"
}
```

## 4. 错误码（唯一来源）

| HTTP | code | 阶段 | 含义 |
|---|---|---|---|
| 400 | 40001 | 1 | 参数缺失或格式错误（含非法日期、`from > to`、分页越界、框架 tag 校验失败） |
| 400 | 40002 | 1 | 未知的 `fuel` 或 `series` |
| 404 | 40401 | 1 | 库中还没有任何数据（`latest`） |
| 404 | 40402 | 3 | key 不存在或不属于当前用户 |
| 401 | 40101 | 3 | API key 缺失（且不允许匿名）、无效或已吊销 |
| 401 | 40102 | 3 | JWT 缺失、无效或过期 |
| 401 | 40103 | 3 | 邮箱或密码错误（不区分哪一个错） |
| 403 | 40301 | 3 | active key 数量已达上限 |
| 409 | 40901 | 3 | 邮箱已注册 |
| 429 | 42901 | 3 | 触发每分钟限流 |
| 429 | 42902 | 3 | 当日额度用尽 |
| 429 | 42903 | 3 | 匿名访问（按 IP）超限，或注册/登录尝试过多 |
| 500 | 50001 | 1 | 内部错误（细节只进日志） |
| 503 | 50301 | 2 | 依赖不可用或被降载（Redis/DB 故障、go-zero 降载/熔断触发）；带 `Retry-After` |

注：go-zero 内置的降载、熔断、超时中间件直接写 503（v1.11.0 源码已核对），不经过你的错误处理器，body 不是上面的格式。要统一格式得自己处理，阶段 6 再决定（10 P4）。

## 5. 对外文档必须写明的数据说明（R8）

- 2024-06-10：半岛柴油取消补贴，价格不连续；此后半岛/东马柴油不同。
- `diesel_eastmsia` 含义三段变化（R8）；2026-07-01 起与半岛 `diesel` 相同。
- 2025-09-30 起：RON95 有一般价、BUDI 95 价、SKPS 价三档。
- `diesel_skds`、`diesel_budi` 的含义是根据数据推测，上游页面尚未定义（02 §2.3）。
- `change_weekly` 是相对上一期，不一定是 7 天前。
