# HTTP 接口与服务运行

`malaysia-open-data-api_http` 是马来西亚开放数据平台的公共读取入口。它通过 go-zero 提供四个 `/v1` 接口，供客户端查询油品目录、最新燃油价、历史燃油价和数据新鲜度。采集模块定期写入价格及运行记录，HTTP 模块通过共享的服务上下文取得数据并生成响应。本文描述[阶段 2](../04-stages.md) 的实现，字段定义和外部语义以 [API 定义](../../api/mydata.api)与 [API 规范](../05-api-spec.md)为准。

## 架构与依赖

```mermaid
flowchart LR
    Client["客户端"] --> Routes["go-zero 路由 RegisterHandlers"]
    Routes --> Handlers["请求处理器"]
    Handlers --> Fuel["燃油查询逻辑"]
    Handlers --> Health["健康检查逻辑"]
    Handlers --> Errors["统一错误处理 errorx.Handler"]
    Fuel --> Domain["领域规则与油品目录"]
    Health --> Domain
    Fuel -->|结果查询| Context["共享依赖 ServiceContext"]
    Health -->|价格日期与采集记录| Context
    Runner["后台采集 Runner"] -->|写入价格与运行记录| Context
    Context --> Storage["存储模型"]
    Storage --> Mysql["MySQL 数据"]
    Storage --> Redis["Redis 查询缓存"]
```

- [`RegisterHandlers`](../../internal/handler/routes.go) 为处理器注入同一个 `ServiceContext`，按 `/v1` 前缀注册燃油与系统路由。处理器解析请求、传递请求上下文并写入响应。业务逻辑负责校验、调用模型和组装接口类型。
- [`ServiceContext`](../../internal/svc/service_context.go) 用 `Mysql.DataSource` 建立共享 SQL 连接。同一个价格模型实现同时提供 `FuelPriceModel` 和 `FuelQueryModel`，采集运行模型通过 `IngestRunModel` 提供运行记录。Redis 查询版本、结果缓存和 SQL 实现见[存储模块](malaysia-open-data-api_storage.md)。
- `Runner` 和 REST 服务由同一个进程管理。上游下载、解析、重试与入库规则见[采集模块](malaysia-open-data-api_ingest.md)。

## 启动与配置

```mermaid
flowchart TD
    Start["解析 -f 并加载配置"] --> Setup["安装错误处理器并创建 REST 服务"]
    Setup --> Wire["创建 ServiceContext 并注册路由"]
    Wire --> Group["创建服务组并加入 REST 服务"]
    Group --> Enabled{"Ingest.Enabled 是否开启"}
    Enabled -->|开启| Add["创建采集器和 Runner 并加入服务组"]
    Enabled -->|关闭| Run["启动服务组"]
    Add --> Run
    Run --> Stop["退出时停止服务组"]
```

[`main`](../../mydata.go) 用 `conf.MustLoad` 读取 `-f` 指定的文件，默认使用 `etc/mydata-api.yaml`。随后通过 `httpx.SetErrorHandlerCtx` 安装统一错误处理器，通过 `rest.MustNewServer` 初始化 HTTP 服务，并以 `service.NewServiceGroup` 管理生命周期。启用采集时，`Ingest.IntervalMinutes` 转换为任务间隔，创建 `Runner` 失败由 `logx.Must` 处理。

- [`go.mod`](../../go.mod) 声明 Go `1.25.0` 与 go-zero `v1.11.0`。
- [`etc/mydata-api.yaml`](../../etc/mydata-api.yaml) 的本地示例监听 `0.0.0.0:8888`，请求超时为 `3000` 毫秒。示例开启采集，间隔为 `360` 分钟，新鲜度阈值为 `192` 小时。查询结果、缓存版本和 HTTP 响应的新鲜度分别由 `FuelCache.ResultTTLSeconds`、`FuelCache.VersionTTLSeconds` 和 `FuelCache.HTTPMaxAgeSeconds` 控制，示例值分别为 `86400`、`300` 和 `300`。
- [`docker-compose.yml`](../../docker-compose.yml) 默认启动本地 MySQL 与 Redis，宿主机端口分别为 `127.0.0.1:13306` 和 `127.0.0.1:16379`。HTTP 进程由 `make run` 在宿主机启动。

## 路由与返回数据

| 路由 | 处理器与逻辑 | 输入与输出 |
| --- | --- | --- |
| `GET /v1/fuel/codes` | `FuelCodesHandler` → `FuelCodesLogic` | 无查询参数。从 `domain.FuelCodes()` 生成 `FuelCodesResp`，包含油品代码、显示名称、固定单位 `RM/litre`、数据起始日期、可选备注及署名。 |
| `GET /v1/fuel/latest` | `FuelLatestHandler` → `FuelLatestLogic` | 解析 `FuelLatestReq`，查询选定序列和油品集合在同一个最新生效日的价格，返回 `FuelLatestResp`。 |
| `GET /v1/fuel/history` | `FuelHistoryHandler` → `FuelHistoryLogic` | 解析 `FuelHistoryReq`，查询单个油品的日期区间，按生效日倒序分页，返回 `FuelHistoryResp`。 |
| `GET /v1/health` | `HealthHandler` → `HealthLogic` | 无查询参数。返回 `HealthResp`，包含整体状态及 `fuelprice` 数据集的新鲜度。 |

### 最新价

`series` 默认为 `level`，另支持 `change_weekly`。省略 `fuel` 或传空值时查询全部油品。显式传入时按逗号拆分，逐项去除首尾空白并校验，随后去重并按领域目录的固定顺序组织。该顺序同时用于查询和组装响应。

`LatestResult` 在所选油品与序列的匹配记录中取最大 `effective_date`。`FuelLatestLogic` 只输出这一天有值的油品，并将日期格式化为 `YYYY-MM-DD`。完全无匹配时，模型的 `ErrNotFound` 映射为 `40401`。

### 历史价

`fuel` 必填且只接受一个油品代码。可选的 `from`、`to` 按 `YYYY-MM-DD` 解析，两个边界均包含在查询范围内，同时提供时要求 `from <= to`。`page` 默认为 `1`，范围为 `1` 至 `10000`。`page_size` 默认为 `50`，范围为 `1` 至 `200`。接口类型声明默认值和范围，逻辑层再次校验页码和页大小，并校验领域值和日期。

`HistoryResult` 返回当前页及符合过滤条件的总数 `total`。没有匹配记录或页码超过结果范围时，接口返回 `200` 与空 `items` 数组。后一种情况下仍保留匹配总数。

### 价格元数据

`fuelMeta` 将 `FuelQueryResult` 中的元数据映射为 `Meta`。`data_as_of` 表示库中最新价格生效日，可能晚于当前查询结果的日期。`ingested_at` 表示最近一次 `success` 或 `unchanged` 运行的完成时间，采用 UTC 的 RFC3339 格式。缺失时间以空字符串表示。目录接口用 `FuelCodesMeta` 返回同样的 `source` 和 `license` 两个署名字段。

## 查询、条件请求与错误处理

```mermaid
sequenceDiagram
    participant C as 客户端
    participant H as 价格处理器
    participant L as 燃油查询逻辑
    participant M as FuelQueryModel
    C->>H: 请求价格并可携带 If-None-Match
    H->>H: 使用 httpx.Parse 解析查询参数
    alt 参数解析失败
        H-->>C: 返回 400 与 40001
    else 参数解析成功
        H->>L: 传入请求上下文与解析结果
        L->>L: 校验并规范化参数
        opt 参数通过校验
            L->>M: 调用 LatestResult 或 HistoryResult
            M-->>L: 返回查询结果或错误
        end
        L-->>H: 返回响应对象或错误
        alt 查询或校验失败
            H-->>C: 写入统一错误响应
        else 取得响应对象
            H->>H: 序列化 JSON 并计算弱 ETag
            alt 条件匹配
                H-->>C: 返回 304 及缓存头
            else 条件未匹配
                H-->>C: 返回 200、缓存头及 JSON
            end
        end
    end
```

`writeFuelResponse` 对完整 JSON 字节计算 SHA-256，并用 `W/` 标记弱 `ETag`，因为 gzip 可改变传输表示。完整响应包含元数据，因此仅元数据变化也会改变标签。处理器写入 `ETag` 与 `Cache-Control: public, max-age=<秒数>`，随后检查每行 `If-None-Match`。 `matchesETag` 支持通配符 `*`、逗号分隔标签和弱比较。匹配时保留两项缓存头、返回 `304` 且响应体为空，其余成功请求返回 `200` 和 `application/json; charset=utf-8`。该判断发生在模型读取和响应组装之后。目录和健康检查使用 `httpx.OkJsonCtx`。

`errorx.Handler` 通过 `errors.As` 识别 `*errorx.Error`，按内部状态码生成 HTTP 状态和带 `code`、`message` 的 JSON 对象。未知错误通过请求上下文记录，客户端收到通用消息。错误场景见[接口错误规范第 4 节](../05-api-spec.md)。

| HTTP 状态 | 应用码 | 触发条件 |
| --- | --- | --- |
| `400` | `40001` | 参数解析失败、日期无效、日期区间反转或分页参数越界。 |
| `400` | `40002` | 油品代码或序列值不在白名单内。 |
| `404` | `40401` | 最新价没有匹配记录。 |
| `503` | `50301` | 查询模型返回 `ErrFuelQueryUnavailable`，逻辑层记录原始错误，处理器附加 `Retry-After: 1`。 |
| `500` | `50001` | 统一处理器收到未知错误，例如响应序列化失败。 |

## 健康检查与数据新鲜度

```mermaid
flowchart TD
    Start["接收健康检查请求"] --> Dates["读取两个序列的最新价格日期并取较晚值"]
    Dates --> Run["读取 fuelprice 最近一次运行"]
    Run --> Success["读取最近一次 success 或 unchanged 运行"]
    Success --> Check{"读取发生异常、缺少成功记录或超过阈值"}
    Check -->|是| Degraded["标记 stale 并设置 degraded"]
    Check -->|否| Ok["设置 ok"]
    Degraded --> Return["返回 HTTP 200 与 HealthResp"]
    Ok --> Return
```

`HealthLogic` 通过 `FuelPriceModel.LatestDate` 分别读取 `level` 和 `change_weekly` 在整个油品目录中的最新日期，通过 `IngestRunModel` 分别读取最新运行与最新成功运行。前者提供 `last_run_status`，后者的完成时间提供 `ingested_at`，并与 `Ingest.StaleAfterHours` 比较。最近一次运行即使是 `failed`，只要仍有阈值内的成功记录且查询无异常，整体状态仍为 `ok`。

`ErrNotFound` 作为缺失数据处理，其他读取错误会记录日志并将数据集标记为 `stale`。即使状态为 `degraded`，处理器仍返回 `200`，监控端应读取 `status` 或 `datasets[].stale`。

## 本地运行、生成与验证

以下目标由 [`Makefile`](../../Makefile) 定义，应从仓库根目录执行。

| 命令 | 用途 |
| --- | --- |
| `make help` | 列出可用目标。 |
| `make up`、`make down` | 启动或停止本地 Compose 服务。 |
| `make run` | 执行 `go run . -f etc/mydata-api.yaml`。 |
| `make fmt-api`、`make gen-api` | 格式化 API 定义并以 `go_zero` 风格生成接口代码。修改契约时应从 `api/mydata.api` 开始，重新生成 `internal/handler/routes.go` 和 `internal/types/types.go`。处理器和逻辑的脚手架可手工维护。 |
| `make gen-model` | 根据 `sql/` 顶层中未标记 `goctl:skip` 的文件生成存储模型。带缓存的生成和构造函数处理见[存储模块](malaysia-open-data-api_storage.md)与[已知问题 P5](../10-pitfalls.md)。 |
| `make test` | 执行 `go vet ./... && go test ./...`。 |
| `make test-integration` | 使用 `integration` 标签运行 `internal/model` 的集成测试。 |
| `make smoke` | 对已运行的本地服务请求健康、最新价和历史价接口。 |
| `make reset-db` | 删除本地数据卷并重建服务，会丢失本地数据。MySQL 仅在空数据卷初始化时自动执行挂载的顶层 SQL。 |
