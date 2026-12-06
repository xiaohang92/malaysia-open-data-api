# 燃油价格存储与缓存

`malaysia-open-data-api_storage` 对应 `internal/model`。它以 MySQL 保存燃油价格和采集运行记录，为 HTTP 层提供带 Redis 缓存的最新价格和历史价格查询，并在采集事务提交后切换查询缓存版本。本文覆盖 [阶段 2](../04-stages.md) 的实现。请求参数和响应规则见 [HTTP 模块](malaysia-open-data-api_http.md)，数据获取、变更比较与重试见 [采集模块](malaysia-open-data-api_ingest.md)。

## 架构与组件职责

`NewServiceContext` 通过 `sqlx.NewMysql` 创建共享的 MySQL 连接对象，并把同一个 `customFuelPriceModel` 注入为 `svc.FuelPriceModel` 和 `svc.FuelQueryModel`。另一个 `customIngestRunModel` 提供运行记录查询。模型方法沿用调用方的 `context.Context`。[服务依赖装配](../../internal/svc/service_context.go)

```mermaid
flowchart LR
    H["HTTP 燃油查询逻辑"] --> Q["svc.FuelQueryModel"]
    S["采集 Store"] --> P["svc.FuelPriceModel"]
    I["采集 Ingestor"] --> P
    I --> R["svc.IngestRunModel"]
    T["健康检查逻辑"] --> R
    Q --> F["customFuelPriceModel"]
    P --> F
    R --> G["customIngestRunModel"]
    F -->|嵌入| A["defaultFuelPriceModel"]
    G -->|嵌入| B["defaultIngestRunModel"]
    A --> C["sqlc.CachedConn"]
    B --> C
    C --> D["MySQL 燃油价格与采集记录"]
    C --> E["Redis 行缓存与查询结果缓存"]
    F -->|读取及切换数据版本| E
```

- `fuelPriceModel` 与 `ingestRunModel` 由 goctl 生成，提供单行增删改查。价格模型支持按主键和业务唯一键查找，运行记录模型支持按主键查找。生成代码中的行缓存键前缀分别为 `cache:fuelPrice:id:`、`cache:fuelPrice:effectiveDate:seriesType:fuelCode:` 和 `cache:ingestRun:id:`。[价格生成模型](../../internal/model/fuel_price_model_gen.go) · [采集记录生成模型](../../internal/model/ingest_run_model_gen.go)
- `FuelPriceModel` 扩展生成接口，提供直接读取、结果缓存查询、批量写入和采集事务。手写查询集中在 `fuel_price_model.go` 和 `fuel_query.go`。[价格模型](../../internal/model/fuel_price_model.go) · [结果查询](../../internal/model/fuel_query.go)
- `IngestRunModel` 扩展生成接口，按数据集查询最新一次运行或最新一次成功类运行。两个查询均走 MySQL，按 `finished_at DESC, id DESC` 取首条。前者供健康检查查看最近一次尝试，后者供健康检查计算新鲜度，也供采集器读取上游条件请求和变更检测所需的历史信息。[运行记录模型](../../internal/model/ingest_run_model.go)

## 数据结构与索引

- `fuel_price` 每行表示一个生效日期、一种价格序列和一个燃油代码。自增 `id` 是主键，`uk_date_series_fuel` 为 `(effective_date, series_type, fuel_code)` 提供唯一约束，`idx_fuel_series_date` 对应按燃油和序列筛选日期的访问方式。`effective_date` 表示马来西亚日历日期。数据库以定点小数存储 `value_rm`，goctl 将其映射为 `float64`。采集比较使用整数分，金额处理规则见 [业务规则 R2](../01-business-rules.md)。[建表迁移](../../sql/001_init.sql)
- `ingest_run` 按运行保存 `dataset_id`、状态（`success`、`unchanged`、`failed`）、UTC 起止时间、可空的上游响应信息、行数统计、警告和内部错误信息。`idx_dataset_finished` 索引支持按数据集和完成时间读取运行记录。[建表迁移](../../sql/001_init.sql) · [数据库设计](../06-database.md)

## 查询流程

`LatestResult` 在指定 `series_type` 和燃油代码范围内查找共同的最新生效日期，返回该日期上匹配的价格，`Total` 固定为 0。燃油列表为空或没有匹配价格时返回 `ErrNotFound`。`HistoryResult` 按单个燃油代码和序列筛选，起止日期均为可选的包含边界，按生效日期降序分页。`Total` 表示分页前的匹配总数，空页仍返回总数与可用元数据。分页、燃油和序列参数由 HTTP 逻辑层校验。

两个方法返回 `FuelQueryResult`。其中 `Rows` 只填充 `FuelPrice` 的日期、燃油代码和金额，`DataAsOf` 是整张价格表的最大生效日期，`IngestedAt` 是 `fuelprice` 最新一条 `success` 或 `unchanged` 记录的完成时间。两个时间均可为空。缓存未命中时，带公共表表达式的单条 SQL 读取价格、总数和元数据，使用常量行左连接确保空页时也能读取元数据。[结果查询](../../internal/model/fuel_query.go)

```mermaid
sequenceDiagram
    participant H as HTTP 查询逻辑
    participant M as 价格模型
    participant R as Redis
    participant D as MySQL
    H->>M: LatestResult 或 HistoryResult
    M->>R: 读取燃油数据版本
    opt 版本不存在
        M->>R: SetnxExCtx 尝试写入带有效期的随机版本
        opt 其他请求已写入
            M->>R: 重读版本
        end
    end
    M->>R: 按查询参数和版本读取结果
    alt 缓存命中
        R-->>M: 返回缓存结果
    else 缓存未命中
        M->>D: 执行单条 SQL 查询价格与元数据
        D-->>M: 返回查询结果
        M->>R: 缓存查询结果
    end
    M-->>H: 返回 FuelQueryResult 或错误
```

版本键为 `mydata:v1:dataver:fuelprice`。结果键从 `mydata:v1:fuel:` 开始，依次包含查询类型、参数和版本。最新价键包含序列和燃油列表，历史价键包含燃油、序列、日期边界、页码和页大小，缺省日期以 `-` 表示。版本读取或初始化失败，以及结果查询中除 `ErrNotFound` 外的错误，都会以 `ErrFuelQueryUnavailable` 返回。直接读取方法 `LatestDate`、`ListByDate`、`History` 和 `ListAllForDataset` 则使用无缓存 SQL。采集比较使用 `ListAllForDataset`，读取按日期、序列、燃油代码排列的全量记录。独立的 `History` 分别执行计数和分页查询，并要求页码与页大小均为正数。[价格模型](../../internal/model/fuel_price_model.go) · [未找到错误定义](../../internal/model/vars.go)

## 采集事务与缓存失效

`Store` 将待新增或修订的价格及运行统计交给 `ApplyIngest`。该方法在同一 `TransactCtx` 中调用绑定事务会话的 `BatchUpsert`，随后用 `session.ExecCtx` 直接插入 `ingest_run`。直接插入避免生成方法在事务提交前删除 Redis 行缓存键。批量写入使用 MySQL 8.4 的 `AS new ON DUPLICATE KEY UPDATE` 语法，业务键冲突时只更新 `value_rm`。空价格批次会跳过该语句，事务仍记录这次运行。[价格模型](../../internal/model/fuel_price_model.go)

```mermaid
flowchart TD
    A["ApplyIngest 接收价格变更与运行记录"] --> B["开启 MySQL 事务"]
    B --> C["批量插入或更新价格，空批次跳过"]
    C --> D["同一事务插入 ingest_run"]
    C -->|写入失败| E["回滚并返回错误"]
    D -->|写入失败| E
    D --> F{"事务提交成功？"}
    F -->|否| G["返回事务错误"]
    F -->|是| H{"状态为 success 或 unchanged？"}
    H -->|否| I["结束"]
    H -->|是| J["在 Redis 写入带有效期的新随机版本"]
    J -->|成功| I
    J -->|失败| K["记录错误，保留已提交的数据"]
```

新版本使后续查询使用新键，旧结果靠各自的有效期回收。`unchanged` 也会切换版本，因为最近成功完成时间会变化。MySQL 提交和 Redis 更新之间存在间隔，更新失败时旧版本可继续使用到期满。生成的单行 CRUD 使用各自的行缓存键，查询结果的版本切换集中在 `ApplyIngest`。

## 本地运行与验证

- `CacheRedis` 提供 go-zero 缓存配置，版本键使用其首个节点。`FuelCache.ResultTTLSeconds` 和 `FuelCache.VersionTTLSeconds` 在示例配置中分别为 86400 秒和 300 秒。`FuelCache.HTTPMaxAgeSeconds` 由 [HTTP 模块](malaysia-open-data-api_http.md) 使用。[服务配置](../../etc/mydata-api.yaml)
- `make up` 启动 MySQL 8.4 和 Redis 7，本机端口分别为 13306 和 16379。MySQL 数据卷为空时才会自动执行 `sql/` 顶层初始化脚本。`make reset-db` 会删除本地数据卷。[容器编排](../../docker-compose.yml) · [构建入口](../../Makefile)
- 项目使用 Go 1.25.0 和 go-zero v1.11.0。`make gen-model CACHE=1` 从 `sql/` 顶层未标记 `goctl:skip` 的迁移生成带缓存的模型。业务扩展保存在手写文件中，重新生成时按 [容器与模型使用陷阱 P5](../10-pitfalls.md) 核对构造函数。`make test` 执行静态检查和常规测试，`make test-integration` 运行模型集成测试。[依赖清单](../../go.mod) · [构建入口](../../Makefile)
- `scripts/bench-fuel-cache.sh` 使用 `hey` 请求 `/v1/fuel/latest?fuel=ron95,diesel`。在已加载测试数据、关闭采集的专用本地环境中，设置 `MYSQL_CONTAINER`、`REDIS_CONTAINER`，按需设置 `API_URL` 和 `SECOND_API_URL`。脚本删除版本键制造冷缓存，依次测量单实例冷缓存、可选的共享缓存双实例冷缓存、单实例热缓存。每组校验预期数量的 HTTP 200，并报告 MySQL 全局 `Com_select` 增量。该计数也包含同期其他连接的查询，脚本只报告增量，没有设定数据库查询次数的通过阈值。[压测脚本](../../scripts/bench-fuel-cache.sh)
