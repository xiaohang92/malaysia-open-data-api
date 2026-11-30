# 03 架构

> 本文件讲**结构**：有哪些组件、代码怎么分层、请求和抓取怎么流动。
> 规模与容量的推演在 [07-system-design.md](07-system-design.md)，表结构在 [06-database.md](06-database.md)，技术选型理由在 [11-decisions.md](11-decisions.md)。
> 阅读提示：阶段 1 描述单体服务的目标结构；阶段 2–6 是后续阶段的目标形态，不代表代码已经全部实现。当前进度以 [04-stages.md](04-stages.md) 为准。

## 1. 技术栈总览

| 层 | 选择 | 从哪个阶段开始 | 理由（详见 11） |
|---|---|---|---|
| 语言 / 框架 | Go + **go-zero**（rest、zrpc、sqlx/sqlc、cache、limit、logx） | 1 | 学习目标；自带降载、熔断、限流、缓存，正好对应 100k 规模要学的东西 |
| 代码生成 | goctl（`.api` → REST 骨架；DDL → model；`.proto` → zRPC） | 1 | 契约先行，生成代码与手写代码分开 |
| 数据库 | MySQL 8.4 LTS | 1 | goctl model 支持最成熟（D7） |
| 缓存 / 计数 | Redis 7 | 2 | sqlc 缓存、限流脚本、用量计数都基于 Redis |
| 服务发现 | etcd | 4 | go-zero zRPC 原生支持 |
| 指标 / 追踪 | Prometheus（DevServer `/metrics`）+ OpenTelemetry → Jaeger | 6 | go-zero 内置，不用自己埋 HTTP 指标 |
| 本地编排 | Docker Compose（按阶段 profile） | 1 | 一条命令起依赖 |
| 前端（可选） | 见 [08-ui-design.md](08-ui-design.md) | 可选 | 不是学习主线 |

## 2. 阶段 1：单体

先把图分成两条路线看。**客户端读数据**时，请求从 `/v1/*` 进入 handler，再交给 logic；logic 调用 domain 做业务校验、调用 model 查 MySQL，最后把结果返回客户端。**后台更新数据**不经过 HTTP 请求：runner 按计划启动抓取，拿到 CSV 后解析，再通过 model 写 MySQL。阶段 1 里这些组件都在同一个进程中。

```mermaid
flowchart LR
  subgraph Upstream[上游]
    CSV[storage.data.gov.my<br/>fuelprice.csv]
  end
  subgraph App[mydata-api 单进程]
    ING[ingest runner<br/>启动即跑 + Ticker]
    H[handler<br/>goctl 生成]
    L[logic]
    D[domain<br/>白名单/校验]
    M[model]
  end
  DB[(MySQL)]
  C[客户端]

  CSV -->|GET + If-None-Match| ING
  ING -->|事务写入变化行| M
  C -->|/v1/*| H --> L --> M --> DB
  L --> D
  ING --> D
```

`ingest runner` 实现 `Start()/Stop()`，和 rest server 一起放进 `service.ServiceGroup` 同进程启停（09 §3）。

## 3. 代码分层与目录

```text
mydata-api/
├── mydata.go                 # goctl 生成的 main（服务名 mydata-api → mydata.go）
├── etc/mydata-api.yaml
├── internal/
│   ├── config/               # 手写：Config 结构体（RestConf + 自定义字段）
│   ├── handler/              # goctl 生成；routes.go 每次重新生成，其余“Safe to edit”
│   ├── logic/                # goctl 生成骨架，手写业务（R6、R7）
│   ├── types/                # goctl 生成，禁止手改
│   ├── svc/                  # 手写：ServiceContext，装配所有依赖
│   ├── model/                # goctl 生成 *_gen.go（禁止手改）+ 手写 *_model.go（自定义查询）
│   ├── domain/               # 手写：fuel_code 白名单、数值/日期解析（纯函数，最好测）
│   ├── ingest/               # 手写：runner、fetcher、各数据集 parser/store
│   ├── errorx/               # 手写：业务错误类型（code + HTTP 状态）
│   └── middleware/           # 阶段 3：ApiKeyAuth 等
└── testdata/
```

依赖方向：`handler → logic → (domain, model)`，`ingest → (domain, model)`；`logic` 与 `ingest` 互不依赖。所有依赖经 `svc.ServiceContext` 注入，便于测试时替换 model 接口。

可以把各层记成：handler 负责 HTTP 输入输出；logic 编排一次业务操作；domain 放不依赖数据库的规则和校验；model 写 SQL 并读写 MySQL；ingest 负责获取、解析和整理上游数据。`ServiceContext` 是装配处：程序启动时创建数据库连接和 model，再交给 handler、logic 与 ingest 使用。这样测试 logic 时可以换成假 model，不必连真实数据库。

## 4. 抓取时序（R3–R5）

```mermaid
sequenceDiagram
  participant R as runner
  participant F as fetcher
  participant P as parser
  participant S as store(model)
  participant DB as MySQL
  R->>S: 上次 success 的 etag / sha256
  R->>F: Fetch(ctx, If-None-Match)（超时 + 重试）
  alt 304 Not Modified
    R->>S: ingest_run = unchanged
  else 200
    F-->>R: body, etag
    alt sha256 与上次相同
      R->>S: ingest_run = unchanged
    else 有变化
      R->>P: Parse(body)（表头校验、宽转长、四舍五入）
      alt 解析失败
        R->>S: ingest_run = failed（不写数据）
      else 成功
        R->>S: 读出现有行 → 内存比较
        R->>S: ApplyIngest(ctx, changes, run)
        S->>DB: BEGIN
        S->>DB: 批量写 insert/update 行
        S->>DB: 写 ingest_run = success（计数、warnings）
        S->>DB: COMMIT
      end
    end
  end
```

这段时序从“先问上次结果”开始：304 表示上游没变，可以记一次 `unchanged` 后结束；收到 200 时再比较响应体哈希，相同也可以跳过解析。内容有变化才解析 CSV、读取库里的旧行并按整数仙比较。解析失败只记录 `failed`，保留旧价格；成功时把变化行和 `ingest_run` 交给 model 的 `ApplyIngest`，由它在一个事务里一起提交，避免价格已写入但运行记录没写入的半完成状态。

## 5. 各阶段的目标形态

### 5.1 阶段 2：读路径加缓存

```mermaid
sequenceDiagram
  participant C as 客户端
  participant L as logic
  participant K as sqlc.CachedConn
  participant RD as Redis
  participant DB as MySQL
  C->>L: GET /v1/fuel/latest?series=level
  L->>K: QueryRowCtx(key=fuel:latest:level:<fuels>)
  K->>RD: GET
  alt 命中
    RD-->>K: 值
  else 未命中（同进程并发请求经 SingleFlight 合并为一次回源）
    K->>DB: SELECT
    K->>RD: SET（TTL 带 ±5% 抖动）
  end
  K-->>L: 结果
  L-->>C: 200
  Note over K,RD: ingest 成功写入后 DelCacheCtx 相关 key
  Note over K,RD: Redis 出错时 go-zero 默认直接返回错误，不回源 DB（09 §5）
```

阶段 2 的读流程是在 MySQL 前加一层缓存：logic 先向 `CachedConn` 查询；缓存命中就直接返回，未命中才查 MySQL 并把结果存入 Redis。成功抓取并更新数据后要删掉对应缓存键，避免客户端继续读到旧价格。缓存查询出错时按当前设计返回错误，不自动绕过 Redis 查库。

### 5.2 阶段 3：鉴权、限流、计数

```mermaid
flowchart LR
  C[客户端<br/>X-API-Key] --> MW[ApiKeyAuth 中间件]
  MW -->|1 本地缓存查 key| LC[(进程内 LRU<br/>TTL 30s)]
  MW -->|2 未命中| DB[(MySQL api_keys)]
  MW -->|3 每分钟限流| RL[PeriodLimit<br/>Redis Lua]
  MW -->|4 日额度| RL
  MW -->|5 计数 内存聚合| AGG[用量聚合器]
  AGG -->|每 60s 批量| DB
  MW --> L[logic]
  PS[[Redis pub/sub<br/>key 吊销通知]] -.清本地缓存.-> LC
```

阶段 3 的请求先验证 API key：先查进程内短期缓存，未命中再查 MySQL；通过后经过 Redis 限流和日额度检查。请求用量先在进程内累计，每 60 秒批量写 MySQL。管理员吊销 key 时发通知，让各实例清掉本地缓存中的旧 key 状态。

### 5.3 阶段 4–5：gateway + rpc + 独立 ingest

```mermaid
flowchart LR
  C[客户端] --> LB[负载均衡]
  LB --> GW1[gateway ×N<br/>api 服务]
  GW1 -->|zRPC p2c_ewma| UK[userkey rpc ×M]
  GW1 -->|zRPC| Q[query rpc ×M]
  UK --> DBW[(MySQL 主)]
  Q --> DBR[(MySQL 只读副本)]
  Q --> RD[(Redis)]
  GW1 --> RD
  IG[ingest 服务 ×1<br/>DataSource 适配器 × N] --> DBW
  IG -->|DEL 缓存 / 发布更新| RD
  UP[上游开放数据] --> IG
  ETCD[(etcd)] -.服务发现.- GW1
  ETCD -.- UK
  ETCD -.- Q
```

内部接口草案：[proto/drafts/query.proto](../proto/drafts/query.proto)、[proto/drafts/userkey.proto](../proto/drafts/userkey.proto)。拆分规则：

- 对外 HTTP 契约不变（`api/mydata.api`），用阶段 4.1 的黄金文件回归。
- gateway 只做协议转换、鉴权、限流、计数；业务逻辑在 rpc 服务里。
- 每张表只归一个服务写：`fuel_price`/`ingest_run`/阶段 5 数据表 → ingest 写、query 读；`users`/`api_keys`/`usage_daily` → userkey。
- 内部金额用整数“仙”（`value_sen`）传输，gateway 转回 RM。

阶段 4 起把单体拆成 gateway 和多个 RPC 服务：客户端仍访问同一套 HTTP API，gateway 负责接请求、鉴权和协议转换；query 服务读数据，userkey 服务管理用户与 key，ingest 服务从上游抓取并写数据。etcd 帮 gateway 找到可用的 RPC 实例，MySQL 主库和只读副本分别承接写入与查询。

### 5.4 阶段 6：可观测性

```mermaid
flowchart LR
  S1[gateway] -->|/metrics :6060| PM[Prometheus]
  S2[query rpc] --> PM
  S3[userkey rpc] --> PM
  S4[ingest] --> PM
  S1 -->|OTLP| J[Jaeger]
  S2 --> J
  S3 --> J
  PM --> AL[告警规则<br/>07 §9 的 SLO]
```

阶段 6 为服务补运行状况信息：Prometheus 定期读取各服务的指标，用于看请求量、错误和延迟并触发告警；OpenTelemetry 把请求经过哪些服务、每段花多久记录成 trace，再交给 Jaeger 查看。它们帮助定位问题，不改变对外 API 的业务结果。
