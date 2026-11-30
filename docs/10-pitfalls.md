# 10 注意事项（踩坑清单）

> 每条只写一次；数据相关的事实细节在 [02](02-data-sources.md)，规则在 [01](01-business-rules.md)，这里只说“会怎么踩、怎么避”。
> 标 ✅ 的已实测或对照 go-zero v1.11.0 源码核对过。

## 上游数据

- **P1 页面文档落后于数据。** ✅ fuelprice 页面只定义 8 列，真实文件有 10 列。解析器按表头名取列，不按位置；未知列 warn 不崩（R3）。
- **P2 浮点噪声。** ✅ `change_weekly` 里有 `-0.029999999999999805`。按十进制字符串解析再四舍五入（R2），不要 `strconv.ParseFloat` 后直接存。
- **P13 data.gov.my API 每分钟 4 次。** ✅（文档）开发时别写循环狂刷；`api.data.gov.my/data-catalogue?…` 会 301 到带斜杠的地址，HTTP 客户端要跟随重定向（Go 默认会跟随 GET 重定向）。
- **P21 HTTP 客户端没有默认超时。** Go 的 `http.DefaultClient` 不设超时；用自己的 `http.Client{Timeout: …}` 并把 `ctx` 传进 `NewRequestWithContext`。
- **P22 CSV 解析。** 用 `encoding/csv`，先读表头建“列名 → 下标”映射；不要假设行顺序（02 §2.4）。
- **P26 “每周”不是每 7 天。** ✅ 生效日有周四、周六、月初和政策日。任何“上周”逻辑都用“上一条记录”，不是 `date - 7`。

## go-zero / goctl

- **P3 解析错误和业务错误走同一个错误处理器。** ✅ 生成的 handler 里 `httpx.Parse` 失败和 logic 返回错误都调 `httpx.ErrorCtx`。在 handler（“Safe to edit”）里把 Parse 错误包成你的 `40001` 业务错误，错误处理器里未知错误一律 `50001`。
- **P4 内置中间件的响应不经过你的错误处理器。** ✅ 降载、熔断、超时直接写 503，body 不是 `{code,message}`。调用方要按 HTTP 状态处理；05 §4 已注明。
- **P5 加 `-c` 重新生成 model 会编译失败。** ✅ `*_model_gen.go` 被覆盖、构造函数多了 `cache.CacheConf`，你的 `*_model.go` 不会更新，要手动改 `NewXxxModel`。
- **P6 goctl 把 `decimal` 映射成 `float64`。** ✅ 比较“值是否变了”时转成整数仙：`int64(math.Round(v*100))`；不要对价格做浮点累加。
- **P9 SingleFlight 只在进程内。** ✅ N 个实例冷启动时最多 N 次回源（阶段 2 完成标志 1）。
- **P10 Redis 故障时缓存不会回源 DB。** ✅ `cachenode.doTake` 遇到 Redis 错误直接返回错误（防止把灾难传给数据库）。要降级得自己包一层。
- **P11 连接池预算。** ✅ `sqlx` 每进程默认 64 个连接，MySQL 默认 `max_connections = 151`。第 3 个实例就可能连不上。
- **P12 配置里的 `${ENV}` 默认不展开。** ✅ 用 `conf.MustLoad(path, &c, conf.UseEnv())`。
- **P16 goctl 不支持联合主键。** ✅ 报 `unexpected join primary key`。`usage_daily` 因此带 `goctl:skip`、手写 model；Makefile 会跳过。
- **P17 `TokenLimiter` 的 key 在构造时固定。** ✅ 不能一个实例服务所有用户；按用户限流用 `PeriodLimit.TakeCtx(ctx, key)`。
- **P8 `limit.Align()` 用进程本地时区。** ✅ 官方镜像和多数容器默认 UTC → 日额度会在马来西亚时间 08:00 重置。运行环境设 `TZ=Asia/Kuala_Lumpur`，或自己算 key 里的日期。
- **P19 goctl model 默认忽略 `created_at` / `updated_at`。** ✅（`-i` 默认值）插入/更新时不会写这两列，由 MySQL 默认值负责——这正是我们要的，但别奇怪为什么设了不生效。
- **P27 改 `.api` 后忘了重新生成。** `types.go` 与 `.api` 不一致时编译不一定报错；改完 `.api` 就 `make gen-api`，CI 里加 `goctl api validate`。

## MySQL

- **P7 `ON DUPLICATE KEY UPDATE` 的影响行数。** ✅ 实测（MySQL 8.4，默认不开 CLIENT_FOUND_ROWS）：插入记 1、真的更新记 2、值没变记 0。批量写时 `RowsAffected = 插入数 + 2 × 更新数`，分不出各多少 → 所以 R3 用内存比较（D9）。`VALUES(col)` 写法已弃用，用行别名 `… AS new ON DUPLICATE KEY UPDATE col = new.col`（8.0.19+）。
- **P14 时区。** DSN 用 `parseTime=true&loc=UTC`；`DATE` 列读出来是 UTC 零点的 `time.Time`，格式化 `effective_date` 时用 `.UTC().Format("2006-01-02")`，别 `.Local()`。
- **P15 初始化脚本只跑一次。** ✅ `./sql` 顶层文件只在数据卷为空时执行，`sql/planned/` 子目录被官方入口脚本忽略。新迁移要手动执行或 `make reset-db`。
- **P24 用 MySQL 8.4。** 8.0 已于 2026-04 停止支持。8.4 默认禁用 `mysql_native_password`，go-sql-driver 支持默认的 `caching_sha2_password`，无需改动。
- **P25 `history` 每页都 `COUNT(*)`。** 数据小没事；阶段 2 起把 `total` 与结果一起缓存。

## 安全与运营

- **P20 key 不进 URL、不进日志。** 只接受 `X-API-Key` 头；日志只记前缀。
- **P18 多副本重复抓取。** 不加锁时每个实例都会跑 ingest（07 §6）。
- **P23 测试不联网。** fetcher 用 `httptest.Server` 返回 `testdata/` 的文件，包括 304 和 5xx 场景。
