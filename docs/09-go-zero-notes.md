# 09 go-zero 笔记

> **go-zero / goctl 名称的唯一来源。** 下面标 ✅ 的名称已在 **go-zero v1.11.0 / goctl 1.11.0** 源码或命令帮助里核对（2026-11-28）。
> API 名称会随版本变化（例如早期的 `SharedCalls` 现在叫 `syncx.SingleFlight`）。**以你实际安装的版本为准**：`goctl --version`，查 `go.mod` 里的 go-zero 版本，不确定就看 `$(go env GOMODCACHE)/github.com/zeromicro/go-zero@<版本>/` 的源码。

## 1. 工具

```bash
go install github.com/zeromicro/go-zero/tools/goctl@latest   # 2026-11-28 装到的是 1.11.0
goctl env check --install --verbose    # 检查并安装 protoc、protoc-gen-go、protoc-gen-go-grpc（加 --force 免确认）
```

旧文档里的 `goctl env check --install --verify` 是错的：没有 `--verify` 参数。✅

## 2. 常用命令 ✅

| 目的 | 命令 |
|---|---|
| 校验 `.api` | `goctl api validate --api api/mydata.api` |
| 格式化 `.api` | `goctl api format --dir api` |
| 由 `.api` 生成 REST 骨架 | `goctl api go --api api/mydata.api --dir . --style go_zero` |
| 由 `.api` 生成 OpenAPI | `goctl api swagger …`（子命令存在，参数用 `--help` 看） |
| 由 DDL 生成 model | `goctl model mysql ddl --src sql/001_init.sql --dir internal/model --style go_zero` |
| 同上，带缓存（阶段 2） | 加 `-c` |
| 由 `.proto` 生成 zRPC（阶段 4） | `goctl rpc protoc x.proto --go_out=. --go-grpc_out=. --zrpc_out=. --style go_zero` |

已用本仓库的文件实测：`mydata.api`、阶段 3 草案 `.api`、`001/002/004` 的 DDL、两个 `.proto` 草案都能生成并 `go build` 通过（生成的代码没有放进本包）。

`--style go_zero` 生成蛇形文件名（`fuel_price_model.go`、`fuel_latest_logic.go`）；默认 `gozero` 是连写（`fuelpricemodel.go`）。本项目统一用 `go_zero`。

## 3. 重新生成时什么会被覆盖 ✅（实测）

| 文件 | 重新生成时 |
|---|---|
| `internal/handler/routes.go`、`internal/types/types.go` | **覆盖**（头部 “DO NOT EDIT”） |
| `internal/model/*_model_gen.go` | **覆盖** |
| handler、logic、`*_model.go`、`config.go`、`service_context.go`、`etc/*.yaml`、main | 已存在则**不覆盖**（handler 头部写 “Safe to edit”） |

后果：加 `-c` 重新生成后，`*_model_gen.go` 的构造函数多了 `cache.CacheConf` 参数，而你的 `*_model.go` 不会更新 → 编译失败，要手动改（10 P5）。

## 4. 配置字段 ✅（`rest.RestConf` 与相关结构）

| 字段 | 默认 | 说明 |
|---|---|---|
| `Name`、`Mode` | Mode=`pro` | Mode 可选 dev/test/rt/pre/pro |
| `Host` / `Port` | 0.0.0.0 / — | |
| `Timeout` | 3000（毫秒） | 超时中间件 |
| `MaxConns` | 10000 | 并发连接上限 |
| `MaxBytes` | 1048576 | 请求体上限 |
| `CpuThreshold` | 900 | 自适应降载阈值（千分比） |
| `Middlewares.*` | 全部 true | Trace、Log、Prometheus、MaxConns、Breaker、Shedding、Timeout、Recover、Metrics、MaxBytes、Gunzip |
| `Log` | — | `logx.LogConf`（Encoding、Level、Mode 等） |
| `DevServer` | Port 6060、`/metrics`、`/healthz`、pprof | 替代已标记 Deprecated 的 `Prometheus` 字段；建议显式写 `Enabled: true` |
| `Telemetry` | Batcher=`otlpgrpc`，Sampler=1.0 | 可选 zipkin/otlpgrpc/otlphttp/file |
| zRPC 客户端 `BalancerName` | `p2c_ewma` | `RpcClientConf`；另有 `Endpoints`（直连）、`Etcd`、`Timeout`=2000 |
| `redis.RedisConf` | Type=`node` | `Host`、`Type`(node/cluster)、`Pass`、`Tls` |
| `sqlx` 连接池 | 64 open / 64 idle / 1 分钟寿命 | 每个进程；见 07 §6 的连接池预算 |

自定义字段（`Mysql`、`Ingest` 等）直接加在 `internal/config/config.go` 的 `Config` 里，与 yaml 键同名。环境变量展开需要 `conf.MustLoad(path, &c, conf.UseEnv())` ✅。

## 5. 各阶段用到的 API ✅

**阶段 1**
- `conf.MustLoad(path, &c)`；生成的 main 已调用。
- `rest.MustNewServer(c.RestConf)`、`server.AddRoutes`：生成代码已做好。
- `sqlx.NewMysql(dsn)` → `sqlx.SqlConn`；事务 `TransactCtx(ctx, func(ctx, session) error)`。
- `logx.WithContext(ctx)`；logic 里已内嵌 `logx.Logger`。
- `httpx.SetErrorHandlerCtx(func(ctx, err) (int, any))`：统一错误格式；还有 `httpx.SetOkHandler`。
- `service.NewServiceGroup()`、`Add(svc)`、`Start()`、`Stop()`；`Service` = `Start()` + `Stop()`；只有 Start 的用 `service.WithStarter`。
- `.api` tag：`form:"x,optional"`、`default=`、`options=a|b`、`range=[1:200]`（框架校验）。

**阶段 2**
- `sqlc.NewConn(db, cacheConf, opts...)` / `sqlc.NewNodeConn(db, rds, opts...)` → `CachedConn`。
- `CachedConn` 方法：`QueryRowCtx(ctx, v, key, fn)`、`QueryRowIndexCtx`、`QueryRowNoCacheCtx`、`QueryRowsNoCacheCtx`、`ExecCtx(ctx, fn, keys...)`、`DelCacheCtx`、`GetCacheCtx`、`SetCacheCtx`、`SetCacheWithExpireCtx`、`TransactCtx`。注意：**没有缓存多行结果的内置方法**，`QueryRowCtx` 的 `v` 可以是任意可 JSON 序列化的值（包括切片/结构体），用它缓存整个结果。
- 缓存选项：`cache.WithExpiry(d)`（默认 7 天）、`cache.WithNotFoundExpiry(d)`（默认 1 分钟）。
- 内部机制（读 `core/stores/cache/cachenode.go`）：`barrier syncx.SingleFlight`（`DoEx`）、`notFoundPlaceholder = "*"`、`expiryDeviation = 0.05`、Redis 出错直接返回错误。
- `syncx.NewSingleFlight()` → `Do(key, fn)` / `DoEx`；不用缓存时也可以自己用（如合并 ingest 触发）。

**阶段 3**
- `limit.NewPeriodLimit(period, quota, rds, keyPrefix, limit.Align())`；`TakeCtx(ctx, key)` → `limit.Allowed` / `limit.HitQuota` / `limit.OverQuota`（`limit.Unknown` 表示出错）。
- `limit.NewTokenLimiter(rate, burst, rds, key)`；`AllowCtx(ctx)`；Redis 不可用时退化为进程内限流。
- `redis.MustNewRedis(redis.RedisConf{...})`。
- `collection.NewCache(expire, collection.WithLimit(n))`：进程内 LRU + 过期。
- JWT：`.api` 里 `jwt: Auth` → 生成代码使用 `rest.WithJwt(secret)`，配置里要有 `Auth.AccessSecret` / `AccessExpire`（goctl 实测生成 `Auth struct`）；轮换用 `rest.WithJwtTransition`。
- 中间件：`.api` 里 `middleware: ApiKeyAuth` → goctl 生成 `internal/middleware/apikeyauth_middleware.go`（实测文件名）与 `ApiKeyAuthMiddleware.Handle(next http.HandlerFunc) http.HandlerFunc`，在 `ServiceContext` 里构造。
- CORS：`rest.WithCors(origins...)`。

**阶段 4**
- `zrpc.MustNewServer`、`zrpc.MustNewClient(c.XxxRpc)`（生成代码会做）；`RpcServerConf.Etcd`、`RpcClientConf.Etcd/Endpoints`。

**阶段 6**
- `DevServer`、`Telemetry` 配置（§4）；`core/load` 的自适应降载（`load.NewAdaptiveShedder`），rest 已默认使用。

## 6. 值得读的源码

| 路径 | 为什么 |
|---|---|
| `core/stores/cache/cachenode.go` | 缓存读写、SingleFlight、空值占位、TTL 抖动、Redis 故障策略 |
| `core/stores/sqlc/cachedsql.go` | CachedConn 怎么包 sqlx |
| `core/stores/sqlx/sqlmanager.go` | 连接池默认值 |
| `core/syncx/singleflight.go` | 并发合并 |
| `core/limit/periodlimit.go` + `periodscript.lua` | 固定窗口限流、`Align` 的时区逻辑 |
| `core/limit/tokenlimit.go` + `tokenscript.lua` | 令牌桶与 Redis 故障退化 |
| `core/load/adaptiveshedder.go` | 自适应降载 |
| `core/breaker` | 熔断器 |
| `rest/handler/` | 内置中间件：降载、熔断、超时、日志、指标 |

## 7. 参考项目

官方 `go-zero-looklook`（微服务完整示例）：卡住时对照，不要照抄结构，先按本项目阶段推进。
