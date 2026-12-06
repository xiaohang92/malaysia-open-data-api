# 04 阶段与任务

CURRENT_STAGE: 2

> **任务清单与完成标志的唯一来源。** 没有时间表：一个阶段的“完成标志”全部达成才进入下一阶段；允许回头重构。
> AI 助手只处理 `CURRENT_STAGE` 的范围。进入下一阶段时：改上面这一行，把 `sql/planned/` 里对应的迁移移到 `sql/` 顶层。
> 每个阶段的“规模视角”链接到 [07-system-design.md](07-system-design.md) 对应小节：先理解为什么，再动手。

---

## 阶段 1：单体跑通（燃油价）

**目标**：一个 go-zero api 服务，自带定时抓取，MySQL 存储，4 个接口可用，幂等入库，测试从第一天就有。

**任务**
- [x] 1.1 环境：Go 1.25.0、goctl v1.11.0（环境检查通过）、`make up` 起 MySQL 并确认能连接
- [x] 1.2 初始化模块 `github.com/xiaohang92/malaysia-open-data-api`，`make gen-api` 生成骨架；`make run` 后访问 `/v1/health` 返回 HTTP 200
- [x] 1.3 `make gen-model`，确认生成 `fuel_price`、`ingest_run` 的 model；在**非 `_gen` 文件**里补自定义查询：`LatestDate`、`ListByDate`、`History`（分页 + 计数）、`ListAllForDataset`、批量写入、`ingest_run` 读写；已用 `make test-integration` 对真实 MySQL 验证
- [x] 1.4 `internal/config`：加 `Mysql`、`Ingest` 结构体，对上 `etc/mydata-api.yaml`
- [x] 1.5 读 `testdata/README.md`，用已提交的真实样本写解析测试；自己下载一次完整 CSV，对一遍表头（02 §2.2）
- [x] 1.6 `internal/domain`：fuel_code 白名单（01 §2.1）、十进制解析与四舍五入（R2）、日期解析
- [x] 1.7 `internal/ingest/fuelprice`：fetcher（超时、重试、User-Agent、If-None-Match）、parser（表头校验、宽转长、空单元格不产出行）、store（内存比较 + 事务写入，R3）
- [x] 1.8 `internal/ingest` runner：启动先跑一次 + `time.Ticker`；实现 `Start()/Stop()`，用 `service.ServiceGroup` 与 rest server 同进程启停
- [x] 1.9 实现 4 个 logic：`FuelCodes`、`FuelLatest`、`FuelHistory`、`Health`（R6、R7）
- [x] 1.10 统一错误：`internal/errorx` 业务错误类型；`httpx.SetErrorHandlerCtx` 映射到 `{code,message}`；在 handler 里把 `httpx.Parse` 的错误包成 `40001`（10 P3）
- [x] 1.11 响应里的 `meta`（R6、R9）
- [x] 1.12 测试：parser（真实样本 + `synthetic_*` 边界）、四舍五入、内存比较的三分类、logic（mock model 接口）
- [x] 1.13 README 补“如何运行”和 `make smoke` 的输出示例

**完成标志**
1. 空库启动后一次运行内表被填充；`fuel_price` 行数 = 上游非空单元格数（2026-11-28 快照是 4,452；写个小脚本对账你下载的那一份）。
2. 再跑一次 → `ingest_run.status = unchanged`（304 或哈希相同），库无变化；把 `synthetic_revised.csv` 喂给 parser+store → `rows_updated = 1`。
3. 4 个接口的响应与 [05](05-api-spec.md) 一致；非法参数得到正确的 400 与 code。
4. `go vet ./... && go test ./...` 通过，且**不联网**。
5. 把 `Ingest.Fuelprice.URL` 指到不可达地址：服务照常提供旧数据；把 `StaleAfterHours` 调小后 `/v1/health` 显示 `stale=true`。

**2026-12-06 验收记录（隔离 MySQL 8.4.13）**

- 官方 CSV 有 4,468 个非空价格单元格，空库首跑插入 4,468 行。再次启动收到 HTTP 304，记录为 `unchanged`，价格表内容不变。
- 导入 `synthetic_revised.csv` 后，更新 1 行、插入 0 行、31 行不变。CSV 未包含的 4,436 行仍保留。
- 4 个接口返回 HTTP 200，覆盖了最新价去重和排序、历史分页和空结果，以及非法参数的 HTTP 400（`40001`、`40002`）。修复后通过 HTTP handler 测试确认 `/v1/fuel/codes` 无需数据库，`meta` 只返回署名与许可。
- `make test` 和 `make test-integration` 通过。上游不可达时仍可读取已有价格。将阈值设为 1 小时，并在隔离库中把最后成功时间回拨 2 小时后，`/v1/health` 返回 HTTP 200、`status=degraded`、`stale=true`。

**会学到**：goctl api / model、`.api` 语法与 tag 校验、`ServiceContext`、`conf.MustLoad`、`logx`、`ServiceGroup`、`sqlx.TransactCtx`、错误处理。
**规模视角**：07 §3（为什么数据这么小却要设计缓存）、07 §10 阶段对照表。
**不做**：缓存、鉴权、限流、RPC、多数据集。

---

## 阶段 2：缓存

**目标**：给读路径加 Redis 缓存，处理穿透、击穿、雪崩，并**用数字证明**。

**任务**
- [x] 2.1 配置 `CacheRedis`；`make gen-model CACHE=1` 重新生成带缓存的 model，并手动改 `*_model.go` 里的构造函数（10 P5）
- [ ] 2.2 设计缓存 key（07 §4.2），`latest` / `history` 用 `CachedConn.QueryRowCtx` 缓存整个结果
- [ ] 2.3 ingest 成功写入后 `DelCacheCtx` 相关 key（或递增版本号，见 07 §4.3）
- [ ] 2.4 读源码：`core/stores/cache/cachenode.go` 的 `doTake`（SingleFlight 合并、`*` 未找到占位、TTL ±5% 抖动、Redis 出错时直接返回错误）
- [ ] 2.5 决定 Redis 故障时的行为（默认快速失败 vs 自己包一层降级到 DB），写进 11
- [ ] 2.6 HTTP 层：`latest`/`history` 返回 `ETag` 与 `Cache-Control: public, max-age=300`，支持 `If-None-Match` → 304（07 §4.1）
- [ ] 2.7 压测脚本（`hey` 或 `k6`）：冷 key 并发、热 key 吞吐；docker-compose 一条命令起 MySQL + Redis

**完成标志**
1. 单实例、冷 key、1000 并发：压测前后 `SHOW GLOBAL STATUS LIKE 'Com_select'` 的差值接近 1（写进 README）。再起第 2 个实例同时压，差值接近 2，并解释为什么（SingleFlight 是进程内的）。
2. ingest 写入新数据后，下一次请求读到新值。
3. 停 Redis 时的行为与 2.5 的决定一致，并有测试或压测记录。
4. 热 key 吞吐、p99 延迟写进 README（单机数字即可）。

**会学到**：`sqlc.CachedConn`、`syncx.SingleFlight`、缓存 key 设计与失效、HTTP 缓存。
**规模视角**：07 §4。

---

## 阶段 3：用户、API key、限流、用量

**目标**：注册、发 key、校验、按用户限流、日额度、用量统计。

**任务**
- [ ] 3.1 确认 01 §4 的数字与匿名策略（README “待你决定”）
- [ ] 3.2 把 `sql/planned/002_auth.sql`、`003_usage.sql` 移到 `sql/`，执行；`make gen-model`（003 带 `goctl:skip`，手写 model）
- [ ] 3.3 把 `api/drafts/stage3-account.api` 合并进 `api/mydata.api`；数据接口加 `middleware: ApiKeyAuth`；账号接口用 `jwt: Auth`
- [ ] 3.4 密码哈希（argon2id 或 bcrypt；新增依赖要先问自己/记进 11）
- [ ] 3.5 `ApiKeyAuth`：解析 key → 本地 LRU（`collection.Cache`）→ MySQL；HMAC 常量时间比较；吊销用 Redis pub/sub 清各实例缓存（R12）
- [ ] 3.6 限流：每个套餐一个 `limit.NewPeriodLimit`（按 user_id 取 key）；日额度用 `limit.Align()` 并让进程时区为 `Asia/Kuala_Lumpur`（10 P8）；匿名按 IP
- [ ] 3.7 用量：进程内聚合 → 每 60 秒批量写 `usage_daily`（R14）
- [ ] 3.8 错误码 `40101 / 40301 / 40901 / 42901 / 42902 / 42903`，带 `Retry-After`

**完成标志**：不同套餐额度不同；超限返回正确状态码、code 与 `Retry-After`；同一用户多个 key 共享额度；吊销后 ≤ 1 秒失效；用量能按 key、按日查询；压测下鉴权 + 限流的额外延迟写进 README。
**会学到**：中间件、JWT、`core/limit`、`collection.Cache`、pub/sub、批量落库。
**规模视角**：07 §5、07 §8。

---

## 阶段 4：拆 RPC

**目标**：query 与 userkey 拆成 rpc 服务，api 变 gateway；**对外接口行为不变**。

**任务**
- [ ] 4.1 拆之前：把阶段 1–3 的真实响应存成黄金文件（对外契约回归基线）
- [ ] 4.2 以 `proto/drafts/*.proto` 为起点定稿，`goctl rpc protoc` 生成服务
- [ ] 4.3 gateway 用 zRPC 客户端调用；先直连（`Endpoints`），再换 etcd（`docker compose --profile stage4 up -d`）
- [ ] 4.4 把 logic 迁到 rpc 服务，gateway 只留鉴权、限流、计数、协议转换
- [ ] 4.5 给 rpc 调用设超时；验证 go-zero 客户端熔断的行为

**完成标志**：黄金文件回归零差异；任一 rpc 服务重启期间的行为（报错还是降级）有文档；gateway 可起 2 个实例并在负载均衡后正常工作。
**会学到**：goctl rpc、protobuf、zRPC、etcd、p2c 负载均衡、熔断。
**规模视角**：07 §6、07 §7。

---

## 阶段 5：独立 ingest 与多数据源

**目标**：ingest 独立成服务，新增数据集只写一个 adapter。

**任务**
- [ ] 5.1 抽象 `DataSource`（草图见下），把 fuelprice 改写成它的一个实现
- [ ] 5.2 `sql/planned/004_datasets.sql` 移到 `sql/`；`dataset` 表成为署名的唯一来源（R9）
- [ ] 5.3 选 1–2 个数据集（02 §4），**先走 02 §4.1 清单**再接入
- [ ] 5.4 通用的运行记录、条件请求、哈希、重试、分布式锁提到公共层
- [ ] 5.5 新数据集的 API（先写进 `.api` 和 05，再写代码）

```go
// 草图，可改。关键：把“怎么取”和“怎么解析”分开，其余（条件请求、哈希、重试、事务、运行记录、锁）共用。
type DataSource interface {
    ID() string
    Fetch(ctx context.Context, prev FetchState) (Raw, error) // prev 带上次的 ETag 等
    Parse(raw Raw) ([]Record, error)
    Store(ctx context.Context, tx sqlx.Session, recs []Record) (Counts, error)
}
```

**完成标志**：新增数据集不改 runner；上游字段变化只改对应 adapter；一个数据集失败不影响其他；ingest 服务起 2 个实例也只有一个在抓（锁生效）。
**规模视角**：07 §6（单写者）、07 §7（上游故障）。

---

## 阶段 6：工程化与极限

- [ ] 6.1 `DevServer` 暴露 `/metrics`；自定义指标（07 §9）；`Telemetry` 接 Jaeger（`--profile stage6`）
- [ ] 6.2 docker-compose 一条命令起整套（含所有服务）
- [ ] 6.3 核心 logic 覆盖率目标自定，写进 README
- [ ] 6.4 `sql/planned/005_usage_partitioning.sql`：按月分区与保留任务
- [ ] 6.5 极限压测：按 07 §2 的目标（1,000 rps 持续、3,000 rps 突发）压整套，记录瓶颈在哪、怎么解决
- [ ] 6.6 故障演练：按 07 §7 的表逐项停组件，记录实际行为
- [ ] 6.7 可选：CI（vet + test + `goctl api validate`）
- [ ] 6.8 作品展示：README 放架构图、压测数字、设计取舍

**完成标志**：陌生人 clone 后按 README 能起整套并通过冒烟测试；压测与故障演练有书面结果。
**规模视角**：07 全文。
