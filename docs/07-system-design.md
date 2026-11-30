# 07 系统设计：按 10 万用户推演

> 这是学习项目，但按“10 万注册开发者”来设计，逼自己学到真正的规模问题。
> **原则：阶段 1 保持简单。** 每个规模手段都标了“从哪个阶段开始做”，汇总在 §11。没到那个阶段，只需要理解，不需要实现。
> 标记：**[假设]** 是我定的推演前提，不是事实；**[已核对]** 指对照 go-zero v1.11.0 源码或真实环境验证过；**[估算]** 是推算值，阶段 6 用压测替换成实测。

## 1. 目标与非目标

**目标**
- 读接口：可用性 99.9%/月，缓存命中时 p99 < 50 ms（服务端），在 §2 的负载下成立。
- 数据新鲜度：上游发布后 6 小时内对外可见。
- 公平：任何单个用户都不能拖垮其他人（限流、额度、降载）。
- 可观测：出问题时 5 分钟内能定位到是哪一层。

**非目标**：多区域部署、强一致的实时计费、付费结算、毫秒级数据推送。

## 2. 规模假设与容量估算

| 编号 | 假设 [假设] | 值 |
|---|---|---|
| A1 | 注册开发者（目标上限） | 100,000 |
| A2 | 月活用户 | 20%（20,000） |
| A3 | 日活用户 | 5%（5,000） |
| A4 | 每个日活用户每天请求数（脚本轮询为主） | 200 |
| A5 | 日内高峰 / 平均 | 5× |
| A6 | 发布时刻突发：大量 cron 在周四 00:00 前后同一分钟触发 | 月活的 10% 在 10 秒内各请求 1–3 次 |
| A7 | 平均响应大小 | 2 KB（history 满页约 8 KB） |
| A8 | 读 : 写（对外请求） | 几乎 100% 读；数据写入每周一次 |

**推算 [估算]**

| 指标 | 计算 | 结果 |
|---|---|---|
| 日请求量 | 5,000 × 200 | 1,000,000 次/天 |
| 平均 QPS | 1,000,000 / 86,400 | ≈ 12 rps |
| 日内高峰 | 12 × 5 | ≈ 60 rps |
| 发布突发 | 20,000 × 10% × 2 / 10 s | ≈ 400 rps，持续数秒 |
| 出口流量 | 1,000,000 × 2 KB | ≈ 2 GB/天，≈ 60 GB/月 |
| 数据写入 | 每周 ~16 行燃油价 | 可忽略 |
| 对外请求带来的“写” | 每请求 1–2 次 Redis（每分钟限流 + 日额度）；用量计数在进程内，不进 Redis | = 读 QPS 的 1–2 倍（在 Redis，不在 MySQL） |

**设计目标（故意放大，留出学习空间）**：持续 **1,000 rps**、突发 **3,000 rps** 持续 60 秒、MySQL 每秒查询 < 100（其余靠缓存）。这比推算高峰高 15 倍以上，阶段 6 用压测找出单机极限在哪。

## 3. 关键洞察（先想清楚再设计）

1. **数据极小，变化极慢。** 燃油价全量 < 1 MB、每周变一次。热数据整个能放进每个进程的内存。缓存不是“优化”，而是主路径。
2. **真正的热路径是“每个请求都要做的事”**：解析 key、查 key、两次限流判断、计数。这些在阶段 3 之后比查数据贵得多。
3. **流量形状是尖峰**：脚本在整点/整分钟同时触发，发布时刻更集中。要设计的是尖峰，不是平均值。
4. **单写者**：数据只有 ingest 写，每周一次。读写冲突几乎不存在，难点是“写完以后所有缓存层都及时失效”。

## 4. 缓存策略（阶段 2 起）

### 4.1 多层缓存

| 层 | 内容 | TTL / 失效 | 阶段 |
|---|---|---|---|
| L0 客户端 / CDN | `ETag` + `Cache-Control: public, max-age=300` | 304 协商；数据变了 ETag 就变 | 2（CDN 可选，阶段 6） |
| L1 进程内 | `collection.Cache`（LRU，带上限）存 latest/history 结果 | 短 TTL（如 30 s）+ 版本号 | 3（热点保护时再加） |
| L2 Redis | `sqlc.CachedConn` 缓存查询结果 | 长 TTL（框架默认 7 天，**改短**为 1 天）+ ingest 后主动删除 | 2 |
| L3 MySQL | 真实数据 | — | 1 |

ETag 可以直接用 `data_as_of` + `ingest_run.id` 计算，不用对响应体做哈希。
阶段 3 起有 API key：带 key 的响应要加 `Vary: X-API-Key` 或 `Cache-Control: private`，否则 CDN 会把 A 的响应给 B（这里数据本身公开，泄露风险低，但限流/计数会被 CDN 绕过）。所以 CDN 只适合匿名接口。

### 4.2 缓存 key 设计

```text
mydata:v1:fuel:latest:{series}:{fuels_sorted|all}:{data_version}
mydata:v1:fuel:history:{fuel}:{series}:{from|-}:{to|-}:{page}:{size}:{data_version}
mydata:v1:dataver:fuelprice          -> 当前 data_version（ingest 成功后 INCR）
```

- `fuels` 排序后拼接，保证 `ron97,ron95` 与 `ron95,ron97` 命中同一个 key。
- 白名单校验在拼 key **之前**，非法参数不会产生 key（防止被刷出无限多 key）。
- 带 `data_version` 后不需要逐个删除旧 key：版本一变旧 key 自然不再被访问，等 TTL 过期即可。

### 4.3 失效

- 方案 A（简单，阶段 2 先做）：ingest 成功后 `DelCacheCtx` 已知的 latest key；history key 太多就靠短 TTL。
- 方案 B（推荐，阶段 2 进阶）：§4.2 的版本号。一次 `INCR` 让所有相关 key 失效，也顺带解决读副本延迟问题（06 §5）。
- 多实例 L1：版本号存在 Redis，L1 每次读前比较版本（多一次 Redis GET），或订阅 pub/sub 通知清空。

### 4.4 穿透、击穿、雪崩

| 问题 | 在本项目里的样子 | 手段 | 状态 |
|---|---|---|---|
| 穿透（查不存在的数据） | `fuel=xxx`、大量不同的 `from/to` | 白名单在缓存前拦截；空结果也缓存——go-zero 用 `*` 占位，默认 1 分钟 | [已核对] `cachenode.go` `notFoundPlaceholder`、`defaultNotFoundExpiry` |
| 击穿（热 key 过期瞬间大量回源） | 发布时刻 latest key 被删，上千请求同时到达 | `syncx.SingleFlight` 把同进程的并发回源合并成一次 | [已核对] `cachenode.doTake` 用 `barrier.DoEx`；**只在进程内**，N 个实例最多 N 次回源 |
| 雪崩（大量 key 同时过期） | 所有 key 同一时刻写入、同一 TTL | TTL 自动加 ±5% 抖动 | [已核对] `expiryDeviation = 0.05` |
| Redis 整体故障 | — | go-zero 默认**直接返回错误、不回源 DB**（源码注释：避免把灾难传给数据库） | [已核对]；要不要自己加降级见阶段 2.5 |

history 用 offset 分页：数据小时没问题；表变大后 `OFFSET` 很深会变慢，改成游标（`before=<effective_date>`）。阶段 5 的天气数据才可能需要。

## 5. 鉴权与限流的规模化（阶段 3 起）

### 5.1 每个请求的成本预算

| 步骤 | 朴素做法 | 优化后 |
|---|---|---|
| 查 key | 每次查 MySQL | 进程内 LRU（TTL 30 s），命中率 > 99%；吊销靠 pub/sub |
| 每分钟限流 | 1 次 Redis EVAL | 同左（`PeriodLimit.TakeCtx`） |
| 日额度 | 1 次 Redis EVAL | 同左；或与上一步合并成一个自写 Lua，1 次往返 |
| 用量计数 | 1 次 Redis INCR / 甚至写 MySQL | 进程内 map 累加，每 60 s 各实例批量 upsert 到 MySQL（`requests = requests + new`，多实例安全），不经过 Redis |
| 合计 | 3 次 Redis + 可能 1 次 MySQL | 1–2 次 Redis，0 次 MySQL |

在 1,000 rps 下优化后约 2,000 Redis ops/s，单个 Redis 节点完全够用（单节点通常能做到每秒数万到十万级简单操作，阶段 6 实测）。[估算]

### 5.2 go-zero 限流器的选型 [已核对 v1.11.0 源码]

| 限流器 | 构造 | 特点 | 用在哪 |
|---|---|---|---|
| `limit.PeriodLimit` | `limit.NewPeriodLimit(period, quota, store, keyPrefix, opts...)`；`TakeCtx(ctx, key)` 返回 `Allowed / HitQuota / OverQuota` | 固定窗口；**key 在调用时传入**，一个实例可服务所有用户；`limit.Align()` 让窗口对齐**进程本地时区**的整点/整日 | 每用户每分钟、每用户每日、每 IP |
| `limit.TokenLimiter` | `limit.NewTokenLimiter(rate, burst, store, key)`；`AllowCtx(ctx)` | 令牌桶，允许突发；**key 在构造时固定**；Redis 故障时自动退化为进程内 `x/time/rate` 限流 | 全局或单接口的总闸，不适合按用户（10 万个实例不现实） |

- 每个套餐一个 `PeriodLimit` 实例（quota 在构造时固定），key 用 `user_id`。
- 固定窗口的边界问题：用户可在 00:59 和 01:00 各打满一次，瞬时 2 倍。可以接受；想学滑动窗口就自己写 Lua（阶段 6 可选）。
- **Redis 故障时**：`PeriodLimit` 返回 error。选择 fail-open（放行，保护可用性）还是 fail-closed（拒绝，保护后端）。本项目建议 fail-open + 依赖 go-zero 的自适应降载兜底，写进 11。

### 5.3 吊销的一致性

R12 要求 ≤ 1 秒。做法：吊销时写 MySQL → `PUBLISH mydata:key-revoked <prefix>` → 各实例删除本地缓存项。pub/sub 消息可能丢（实例重连期间），所以本地缓存 TTL（30 s）是兜底上限。

## 6. 水平扩展

- **api / gateway 无状态**：所有状态在 MySQL / Redis；负载均衡后可以随意加实例。
- **zRPC**：客户端默认 `p2c_ewma` 负载均衡 [已核对 `RpcClientConf.BalancerName` 默认值]；服务发现用 etcd（阶段 4）。
- **连接池陷阱**：go-zero `sqlx` 每个进程默认最多 64 个连接 [已核对 `sqlmanager.go`]；MySQL 默认 `max_connections = 151` [已核对 8.4.10]。3 个实例就会超过。阶段 4 起要么调大 MySQL 上限，要么在代码里调小每个进程的连接池，并把公式写进 README：`实例数 × 每实例连接数 < max_connections × 0.8`。
- **单写者（ingest）**：多实例时只能有一个在抓。
  - 阶段 1：单进程，天然满足。
  - 阶段 2–4：只在一个实例上 `Ingest.Enabled: true`，或用 Redis 锁 `SET mydata:lock:ingest:fuelprice <instance> NX PX 600000`，释放时用 Lua 校验持有者再删。
  - 阶段 5：独立 ingest 服务，1 个实例 + 同一把锁（防止滚动发布时短暂双开）。
- **数据库**：一主一从足够（06 §4）。不分库分表——数据量不需要；理解“什么时候才需要”比做出来更重要。

## 7. 故障模式与降级

| 故障 | 影响 | 设计的行为 | 阶段 |
|---|---|---|---|
| 上游不可达 / 返回错误 | 无新数据 | 重试后记 `failed`，继续服务旧数据；超过 `StaleAfterHours` → health `degraded` | 1 |
| 上游表头变化 | 解析失败或丢列 | 必需列缺失 → `failed`；新列 → warn 并写 `warnings`（真实发生过） | 1 |
| 上游 429（4 次/分钟） | 抓取失败 | 不重试风暴：尊重 `Retry-After`，指数退避 | 1 |
| MySQL 不可用 | 回源失败 | 缓存命中照常；未命中返回 503 `50301`；go-zero sqlx 自带熔断，避免持续打死 DB | 2 |
| Redis 不可用 | 缓存、限流失效（用量计数不依赖 Redis，不受影响） | 缓存：默认快速失败（可自加降级）；限流：fail-open + 降载 | 2–3 |
| 某 rpc 服务挂掉 | gateway 调用失败 | zRPC 客户端熔断 + 超时；gateway 返回 503；health 显示 | 4 |
| etcd 不可用 | 新实例无法注册 | 已建立的连接继续工作（客户端缓存了地址）[未核对，阶段 4 演练] | 4 |
| 发布时刻突发 | CPU 飙升、延迟上升 | 缓存 + SingleFlight；go-zero 自适应降载（`CpuThreshold` 默认 900 = 90%）直接返回 503，保护已在处理的请求 | 2、6 |
| 单个用户滥用 | 抢占资源 | 每用户限流 + 日额度；IP 级限流兜底 | 3 |
| 慢请求堆积 | 连接耗尽 | `Timeout` 默认 3000 ms、`MaxConns` 默认 10000 [已核对 `RestConf`]；下游调用的超时要比上游短 | 1 |

**背压与降载**：go-zero rest 默认开启 `Shedding`、`Breaker`、`Timeout`、`MaxConns`、`MaxBytes` 等中间件 [已核对 `MiddlewaresConf` 默认值]。你要做的是：理解它们何时触发，给每个下游调用设置更短的超时，并在压测里观察 503 的比例。

## 8. 安全

| 主题 | 做法 | 阶段 |
|---|---|---|
| API key 存储 | 只存 HMAC-SHA256(pepper, key)；常量时间比较；明文只显示一次；日志里只记前缀 | 3 |
| 密码 | argon2id（或 bcrypt cost ≥ 12）；新增 `golang.org/x/crypto` 依赖需记入 11 | 3 |
| JWT | go-zero `jwt: Auth`（`rest.WithJwt`）；短有效期（1 小时）；密钥轮换用 `rest.WithJwtTransition` [已核对函数存在] | 3 |
| 暴力破解 | 登录/注册按 IP 和按邮箱限流（`42903`）；登录失败不区分“邮箱不存在”与“密码错” | 3 |
| key 枚举 | 前缀不存在与哈希不符走相同路径、相同错误码；按 IP 统计 401 次数，超阈值临时封禁 | 3 |
| 注册滥用 | 邮箱验证后才能创建 key（可选）；每用户最多 5 个 key；额度按用户算 | 3 |
| 输入 | `.api` tag 校验 + 白名单；`MaxBytes` 默认 1 MB；SQL 一律参数化（goctl model 已是） | 1 |
| 传输 | 公网只开 443，TLS 在负载均衡终止；内部 rpc 在私网 | 6 |
| 密钥管理 | 配置里用 `${ENV}`，`conf.MustLoad(path, &c, conf.UseEnv())` 展开 [已核对 `conf.UseEnv`]；不提交 `.env` | 3 |
| CORS | 文档页“试一试”需要时用 `rest.WithCors(origin)` 只放行自己的域名 [已核对函数存在] | 3（可选） |
| 上游礼貌 | 可识别的 User-Agent、条件请求、遵守 4 次/分钟 | 1 |
| 许可 | 每个响应署名（R9）；README 写明数据来源与许可 | 1 |

## 9. 可观测性与 SLO（阶段 6，部分从阶段 1 开始）

**SLO（建议值，阶段 6 前可调）**

| SLI | SLO | 测量 |
|---|---|---|
| 可用性 | 读接口非 5xx 比例 ≥ 99.9%/30 天（约 43 分钟误差预算） | go-zero 内置 HTTP 指标 |
| 延迟 | 服务端 p99 < 50 ms（缓存命中）、< 200 ms（全部） | 同上，按路由 |
| 新鲜度 | `now - ingested_at` < 8 天（`StaleAfterHours`）；上游 `last_updated` 到本地可见 < 6 小时 | 自定义指标 + health |
| 抓取 | 连续 `failed` ≤ 3 次 | `ingest_run` 指标 |

**指标**：go-zero 的 HTTP/RPC 指标经 `DevServer`（默认端口 6060、路径 `/metrics`）暴露；旧的 `Prometheus` 配置字段在 v1.11.0 已标记弃用 [已核对]。自定义：`ingest_runs_total{dataset,status}`、`ingest_rows_changed{dataset}`、`data_age_seconds{dataset}`、`ratelimit_rejected_total{plan,reason}`、`apikey_cache_hit_ratio`、`usage_flush_lag_seconds`。
**日志**：`logx` JSON；不记录 key 明文、密码、JWT。
**追踪**：`Telemetry` 配置（OTLP gRPC → Jaeger），采样率 0.1。
**告警**（最少集）：误差预算消耗过快；`data_age_seconds` 超阈值；连续抓取失败；限流拒绝率突增（可能是滥用）。

## 10. 成本意识 [估算，价格以你选的供应商为准]

- 目标负载下，一台 4 vCPU / 8 GB 的云主机就能跑全部组件（api×2、MySQL、Redis）；拆分是为了学习，不是为了扛量。
- 最贵的通常是**出口流量**和**托管数据库**，不是计算。ETag/304 与 gzip（go-zero 默认解压请求体，响应压缩需自己在负载均衡或中间件做）能显著减少出口。
- 日志按 7 天保留，不把请求日志写进 MySQL。
- 学习阶段全部在本地 Docker；只有作品展示需要公网时再上一台小机器。

## 11. 阶段演进对照表

| 规模手段 | 1 | 2 | 3 | 4 | 5 | 6 |
|---|---|---|---|---|---|---|
| 超时、重试、条件请求、幂等写入 | ✅ | | | | | |
| go-zero 默认降载/熔断/超时（只需理解） | ✅ | | | | | |
| Redis 缓存 + SingleFlight + 空值缓存 | | ✅ | | | | |
| HTTP ETag / 304 | | ✅ | | | | |
| 缓存版本号失效 | | ✅ | | | | |
| 单写者锁（多实例时） | | ✅ | | | ✅ | |
| API key 本地缓存 + pub/sub 吊销 | | | ✅ | | | |
| 按用户限流、日额度、IP 限流 | | | ✅ | | | |
| 用量本地聚合 + 批量落库 | | | ✅ | | | |
| gateway 多实例 + zRPC + etcd | | | | ✅ | | |
| 读写分离、连接池预算 | | | | ✅ | | |
| 独立 ingest、多数据源 | | | | | ✅ | |
| 指标、追踪、SLO、告警 | | | | | | ✅ |
| 分区与保留 | | | | | | ✅ |
| 极限压测、故障演练 | | | | | | ✅ |

## 12. 压测计划（阶段 2 起逐步做，阶段 6 做全套）

| 场景 | 工具 | 关注 |
|---|---|---|
| 冷 key 并发 1000 | hey / k6 | `Com_select` 增量（阶段 2 完成标志） |
| 热 key 持续 1,000 rps | k6 | p50/p99、CPU、Redis ops |
| 发布突发：10 秒内 3,000 rps + 同时 ingest 写入 | k6 | 503 比例、降载是否触发、缓存失效后的回源次数 |
| 大量不同 key（模拟 2 万用户） | k6 | 限流正确性、Redis 内存、本地缓存命中率 |
| 故障注入：停 Redis / 停 MySQL / 停一个 rpc | 手动 + k6 | 行为是否与 §7 一致 |

每次压测记录：机器配置、并发、持续时间、结果、瓶颈、改了什么。写进 README 就是作品的亮点。
