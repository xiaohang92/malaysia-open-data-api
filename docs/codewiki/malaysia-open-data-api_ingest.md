# 燃油价格数据摄取

`malaysia-open-data-api_ingest` 定期从 data.gov.my 获取马来西亚每周燃油价格 CSV，将宽表转成按生效日期、序列类型和燃油编码组织的价格记录，并把价格变更与运行结果写入 MySQL。当前处于阶段 2，摄取与 REST 服务在同一进程中运行。价格查询使用摄取后的数据，健康接口根据运行记录判断数据是否过期。业务依据见[业务规则 R1–R6](../01-business-rules.md)和[阶段与任务](../04-stages.md)。

## 架构与依赖

`mydata.go` 通过 go-zero 的 `conf.MustLoad` 读取配置，由 `svc.NewServiceContext` 构建共享模型，再把 REST 服务加入 `service.ServiceGroup`。若 `Ingest.Enabled` 为 `true`，入口创建 `Ingestor`，将其作为 `Task` 交给 `Runner`，并把 `Runner` 加入同一服务组。

```mermaid
flowchart LR
    C["服务配置"] --> A["mydata.go"]
    A -->|构造共享模型| S["ServiceContext"]
    A -->|启用摄取时注册| R["Runner"]
    A -->|注册 REST 服务| H["价格查询与健康接口"]
    R -->|执行 Task.Run| I["Ingestor"]
    I -->|读取最近成功运行| M["存储模型"]
    I --> F["Fetcher"]
    F -->|条件 GET| U["data.gov.my 燃油价格 CSV"]
    I -->|解析变更后的响应体| P["Parse"]
    P -->|校验日期、系列和金额| D["燃油价格领域规则"]
    P -->|输出 Record| T["Store"]
    I -->|提交解析结果| T
    T -->|读取历史价格并提交差异| M
    S -->|提供模型| M
    H -->|查询价格和运行记录| M
    M --> B["MySQL"]
    M -->|提交后更新缓存版本| V["Redis"]
```

- `Runner`（`internal/ingest/runner.go`）负责调度和取消，任务接口只有 `Run(context.Context) error`。
- `Ingestor`（`internal/ingest/fuelprice/ingestor.go`）协调读取上次结果、获取 CSV、判断变化、解析和保存运行状态。它通过 `previousRunReader` 读取最近成功运行，只要求模型实现 `LatestSuccessfulForDataset`。
- `Fetcher`、`Parse` 和 `Store` 分别处理 HTTP、CSV 校验和价格差异。文件位于 `internal/ingest/fuelprice/`。 `Store` 通过 `storeModel` 调用 `ListAllForDataset` 和 `ApplyIngest`。领域校验集中在 `internal/domain/fuelprice.go`。
- `ServiceContext`（`internal/svc/service_context.go`）以同一个价格模型实例提供 `FuelPriceModel` 和 `FuelQueryModel`，另以 `IngestRunModel` 提供运行记录读取。查询契约和缓存细节分别见 [HTTP 模块](malaysia-open-data-api_http.md)和[存储模块](malaysia-open-data-api_storage.md)。

## 调度与获取

`NewRunner` 拒绝空任务和非正数间隔。`Start` 通过 `sync.Once` 启动阻塞循环，先执行一次任务，再创建定时器。单个 `Runner` 串行执行任务，失败由 `logx` 记录，后续仍按定时器触发。`Stop` 取消上下文，若循环已启动则等待退出。这个串行约束仅覆盖当前实例，多副本部署时由配置指定一个实例启用摄取。

`Fetcher.Fetch` 发出带上下文的 `GET`，设置 `User-Agent`，有上次 `ETag` 时才设置 `If-None-Match`。`200` 读取完整响应体，`304` 返回未修改标记。网络错误、读响应体失败、`429` 和 `5xx` 可重试。构造请求失败和其余非预期 HTTP 状态直接返回错误。重试最多 `MaxRetries` 次，另有一次初始请求。退避从 1 秒开始翻倍，上限 64 秒，等待可被上下文取消。HTTP 状态错误由 `FetchError` 携带状态码。

## 单次运行流程

```mermaid
flowchart TD
    A["创建 fuelprice 运行记录并读取最近成功记录"] --> B{"读取遇到数据库错误？"}
    B -->|是，且并非无记录| Z["直接返回错误"]
    B -->|否或首次运行| C["获取 CSV，可携带上次 ETag"]
    C --> D{"获取结果"}
    D -->|失败| F["尝试写入 failed 运行记录"]
    D -->|304| U["沿用上次正文哈希，写入 unchanged"]
    D -->|200| E["计算正文 SHA-256"]
    E --> G{"哈希与上次相同？"}
    G -->|是| H["写入 unchanged"]
    G -->|否或无上次哈希| I["解析 CSV 并保留列结构警告"]
    I -->|解析失败| F
    I -->|解析成功| J["读取已存价格并计算差异"]
    J -->|读取或比较失败| F
    J -->|比较成功| K["在同一事务写入价格差异和 success 记录"]
    K -->|事务失败| F
    K -->|提交成功| L["记录修订和上游缺失日志"]
```

`LatestSuccessfulForDataset` 接受 `success` 和 `unchanged`，以完成时间排序，同一时间以记录 ID 打破平局。没有历史记录时执行首次获取。若 `304` 响应省略 `ETag`，采集器沿用上次值。`200` 则使用本次响应头和原始字节计算出的哈希。即便 CSV 内容改变后逐项比较仍无价格差异，只要解析、比较和提交完成，状态也是 `success`。

## CSV 转换与差异处理

`Parse` 按列名定位字段，要求 `series_type`、`date`、`ron95`、`ron97` 和 `diesel`。其余燃油列以 `domain.FuelCodes()` 为准。未知列和缺失的可选列产生警告。每个非空的已知燃油单元格生成一条 `Record`，包含 `EffectiveDate`、`SeriesType`、`FuelCode` 和 `ValueCents`。空白字段仅在值为空字符串时跳过，显式的零值会保留。

日期必须严格符合 `YYYY-MM-DD`，生效日期本身无时区。序列仅接受 `level` 和 `change_weekly`，两个系列均直接取自上游 CSV。金额先按十进制字符串解析，以远离零的方式处理舍入中点并转换为整数仙。若原值与两位小数的差值达到 RM 0.001，或结果超出整数范围，则拒绝该值。缺失或重复表头、缺少必需列、行字段数错误、非法值和重复业务键都会使整次解析失败。来源字段及历史变化见[数据来源](../02-data-sources.md)。

`Store.Apply` 读取当前全部燃油价格，按 `(effective_date, series_type, fuel_code)` 建索引，并复核新记录的业务键。它将模型中的金额换算成整数仙比较，只把新增和更新项转换成 `model.FuelPrice` 供模型写入。

- 新键计入 `RowsInserted`，已存在但金额改变的键计入 `RowsUpdated`。
- 金额相同的键计入 `RowsUnchanged`，跳过价格写入。
- 已存但本次上游未提供的键计入 `RowsMissingUpstream`，保留历史价格。
- `RowsParsed` 统计展开后的价格记录数。已提交的价格修订与上游缺失情况由 `Store` 写入结构化日志。

## 提交、读侧与排查

```mermaid
sequenceDiagram
    participant I as 摄取协调器
    participant M as 存储模型
    participant B as MySQL
    participant R as Redis
    I->>M: ApplyIngest(ctx, changes, run)
    M->>B: 同一事务内批量写入价格差异和运行记录
    alt 事务回滚
        M-->>I: 返回事务错误
    else 事务提交
        B-->>M: 已提交
        opt 状态为 success 或 unchanged
            M->>R: 刷新价格查询缓存版本
        end
        M-->>I: 返回提交结果
    end
```

`unchanged` 和 `failed` 通过空价格批次写入运行记录，价格计数为零。获取、解析或存储失败时，`Ingestor.fail` 使用同一上下文尝试写入 `failed`。若该次写入也失败，返回合并后的错误。初始历史读取异常会直接返回，`unchanged` 记录写入失败也会直接返回。运行起止时间使用 UTC，列警告和错误信息各最多保留 1024 字节。缓存版本刷新失败会写日志，已提交的数据库数据仍有效，旧缓存版本可能保留到过期。

`/v1/health` 的 `last_run_status` 取最新运行状态，`ingested_at` 取最近一次 `success` 或 `unchanged` 的完成时间，`data_as_of` 取已存价格的最新生效日期。没有成功记录、超过 `Ingest.StaleAfterHours` 或存储查询异常时，健康接口将数据集标记为过期。排查时可结合运行状态、完成时间、HTTP 状态、`ETag`、正文哈希及各行计数定位失败环节。表结构与缓存版本机制见[存储模块](malaysia-open-data-api_storage.md)。

## 本地运行与阶段边界

- [`etc/mydata-api.yaml`](../../etc/mydata-api.yaml) 默认启用摄取，每 360 分钟执行一次，新鲜度阈值为 192 小时。上游配置位于 `Ingest.Fuelprice`，客户端超时为 30 秒，最多重试 3 次。MySQL 连接由 `Mysql.DataSource` 提供，查询缓存由 `CacheRedis` 与 `FuelCache` 配置。
- [`docker-compose.yml`](../../docker-compose.yml) 默认启动 MySQL 8.4 和 Redis 7，分别映射到 `127.0.0.1:13306` 和 `127.0.0.1:16379`。顶层 `sql/*.sql` 在 MySQL 数据卷首次初始化时执行。
- [`Makefile`](../../Makefile) 提供 `make up`、`make run`、`make test` 和 `make smoke`。摄取单元测试位于 `internal/ingest/`，覆盖调度、模拟 HTTP 响应、CSV 解析、运行状态和价格差异。
- 阶段 4 的 [`proto/drafts/query.proto`](../../proto/drafts/query.proto) 和 [`proto/drafts/userkey.proto`](../../proto/drafts/userkey.proto) 是内部 RPC 草案。Compose 的 `stage4` 配置组提供 etcd，`stage6` 配置组提供 Prometheus 和 Jaeger。[`deploy/prometheus.yml`](../../deploy/prometheus.yml) 定义阶段 6 每 15 秒抓取 `host.docker.internal:6060` 的配置。当前摄取链路通过进程内接口调用存储模型。
