# 06 数据库设计

> DDL 的权威版本在 `sql/`（已启用）和 `sql/planned/`（按阶段计划）。本文件是 ER 图、设计理由和容量估算，不重复列字段细节。
> 2026-11-28 已在真实 MySQL 8.4.10 上按顺序执行全部 5 个文件（含分区），并用真实快照验证了写入与查询计划。

## 1. 迁移文件

| 文件 | 阶段 | goctl model | 内容 |
|---|---|---|---|
| [sql/001_init.sql](../sql/001_init.sql) | 1 | 是 | `fuel_price`、`ingest_run` |
| [sql/planned/002_auth.sql](../sql/planned/002_auth.sql) | 3 | 是 | `users`、`api_keys` |
| [sql/planned/003_usage.sql](../sql/planned/003_usage.sql) | 3 | **否**（`goctl:skip`） | `usage_daily`（联合主键） |
| [sql/planned/004_datasets.sql](../sql/planned/004_datasets.sql) | 5 | 是 | `dataset`、`cpi_index`、`fx_rate`、`weather_forecast` |
| [sql/planned/005_usage_partitioning.sql](../sql/planned/005_usage_partitioning.sql) | 6 | 否 | `usage_daily` 按月分区 |

规则：
- 已执行过的迁移文件不再修改，改动写新文件。
- 进入某阶段时把对应文件从 `planned/` 移到 `sql/` 顶层；`make gen-model` 只处理顶层且不含 `goctl:skip` 的文件。
- docker-compose 只在数据卷为空时自动执行顶层 `*.sql`（官方镜像入口脚本会忽略子目录，已核对）。
- 不建外键约束：一致性由应用保证；阶段 4 拆服务后这些表分属不同服务（D12）。

## 2. ER 图（全部阶段）

```mermaid
erDiagram
  FUEL_PRICE {
    bigint id PK
    date effective_date "UK1"
    varchar series_type "UK1"
    varchar fuel_code "UK1"
    decimal value_rm
  }
  INGEST_RUN {
    bigint id PK
    varchar dataset_id
    varchar status
    datetime finished_at
    varchar http_etag
    char body_sha256
    int rows_inserted
    int rows_updated
  }
  DATASET {
    varchar id PK
    varchar source_name
    varchar license
    varchar frequency
  }
  CPI_INDEX {
    bigint id PK
    date period "UK"
    varchar division "UK"
    decimal index_value
  }
  FX_RATE {
    bigint id PK
    date rate_date "UK"
    char session "UK"
    char currency_code "UK"
    decimal buying_rate
    decimal selling_rate
  }
  WEATHER_FORECAST {
    bigint id PK
    varchar location_id "UK"
    date forecast_date "UK"
    tinyint min_temp
    tinyint max_temp
  }
  USERS {
    bigint id PK
    varchar email "UK"
    varchar password_hash
    varchar plan
    varchar status
  }
  API_KEYS {
    bigint id PK
    bigint user_id
    char key_prefix "UK"
    char key_hash
    varchar status
  }
  USAGE_DAILY {
    date day PK
    bigint api_key_id PK
    varchar route PK
    bigint user_id
    bigint requests
    bigint rejected
  }
  DATASET ||--o{ INGEST_RUN : "阶段5 起逻辑关联"
  DATASET ||--o{ FUEL_PRICE : "fuelprice"
  DATASET ||--o{ CPI_INDEX : "cpi_headline"
  DATASET ||--o{ FX_RATE : "fx_rate"
  DATASET ||--o{ WEATHER_FORECAST : "weather_forecast"
  USERS ||--o{ API_KEYS : owns
  API_KEYS ||--o{ USAGE_DAILY : accrues
  USERS ||--o{ USAGE_DAILY : "冗余 user_id"
```

阶段：`FUEL_PRICE`、`INGEST_RUN` = 1；`USERS`、`API_KEYS`、`USAGE_DAILY` = 3；`DATASET` 和三张数据表 = 5。关系都是逻辑关系，没有外键约束。

## 3. 表设计要点

### fuel_price（阶段 1）
- **长表**（D2）：一个 `(effective_date, series_type, fuel_code)` 一行。上游宽表 977 行 → 长表 4,452 行（实测）。
- `uk_date_series_fuel` 保证 R2 的自然键唯一；`idx_fuel_series_date` 服务 `history`（实测 `EXPLAIN`：range + Backward index scan，不排序）和 `latest` 的 `MAX(effective_date)`（实测用覆盖索引）。
- `value_rm decimal(8,2)`：goctl 会映射成 `float64`（实测），所以“值是否变化”要转成整数仙再比较（R3、10 P6）。
- 增长：每周约 16 行（8 油品 × 2 序列），一年 < 1,000 行。**永远不需要分区或分库**。

### ingest_run（阶段 1）
- 每次运行一行，6 小时一次 ≈ 1,500 行/年/数据集。
- `http_etag`、`body_sha256` 支撑 R4 两道变更检测；`warnings` 记录未知列（真实发生过：`diesel_skds`、`diesel_budi`）。
- 查询“上次成功运行”：`WHERE dataset_id=? AND status IN ('success','unchanged') ORDER BY finished_at DESC LIMIT 1`，`idx_dataset_finished` 足够。保留期：可按年清理。

### users、api_keys（阶段 3）
- `api_keys.key_prefix` 唯一：请求时按前缀点查（主键级速度），再用常量时间比较 `key_hash`。不按哈希查，是为了让“前缀不存在”和“前缀存在但密钥错”走同样的路径并能单独限流。
- `key_hash` 是 HMAC-SHA256(pepper, key)：key 本身有 ≥190 bit 熵，不需要 bcrypt 这类慢哈希；pepper 放配置/密钥管理，数据库泄露也无法离线验证 key（07 §8）。
- `last_used_at` 由用量落库任务批量更新，**不在请求路径写**。
- `plan` 在 `users` 上：额度按用户算（R13）。

### usage_daily（阶段 3，阶段 6 分区）
- 主键 `(day, api_key_id, route)`：goctl 不支持联合主键（v1.11.0 实测报错），所以这张表的 model 手写；以 `day` 开头是为了能按 `day` 分区（MySQL 要求分区列出现在每个唯一键里）。
- `idx_key_day` 服务“某 key 的区间用量”（实测分区裁剪到单个分区 + 使用该索引）；`idx_user_day` 服务“某用户的汇总”和日额度对账。
- 写入：每 60 秒一条批量 `INSERT … AS new ON DUPLICATE KEY UPDATE requests = usage_daily.requests + new.requests`（已在 8.4 实测累加正确）。
- 阶段 6：按月 RANGE 分区，过期月份 `DROP PARTITION`，比 `DELETE` 快且不产生大事务。

### 阶段 5 数据表
- 每个数据集一张强类型表（D15），自然键做唯一键，写法与 `fuel_price` 相同（内存比较 + 事务写入）。
- `weather_forecast` 只保留每个地点每天的最新一版（预报每天重发）。要分析“预报修订”再加历史表，现在不做。
- `fx_rate` 的三个汇率可为 NULL（上游 `middle_rate` 实测为 null）。

## 4. 容量估算（假设见 07 §2）

| 表 | 一年新增行数 | 单行约 | 一年约 | 处理 |
|---|---|---|---|---|
| fuel_price | < 1,000 | 100 B | < 1 MB | 无需处理 |
| ingest_run | ~1,500 × 数据集数 | 300 B | < 5 MB | 年度清理 |
| users | 100,000（目标总量） | 300 B | 30 MB | 无需处理 |
| api_keys | ≤ 500,000 | 250 B | 125 MB | 无需处理 |
| usage_daily | 5,000 活跃 key × 3 路由 × 365 ≈ 5.5M | 80 B + 索引 | ~1 GB | 分区，保留 13 个月 |
| weather_forecast | 只保留最新：地点数 × 7（地点数未核对） | 400 B | 小 | 无需处理 |
| fx_rate | 27 币种 × 4 场次 × 250 交易日 ≈ 27,000 | 120 B | 3 MB | 无需处理 |

结论：**数据量不是瓶颈**；瓶颈在每个请求都要做的鉴权、限流、计数（07 §5）。单个 MySQL 主库 + 一个只读副本足以支撑目标规模。

## 5. 读写分离与副本（阶段 4 起可选）

- 读：query 服务读副本；写：ingest、userkey 写主库。
- 复制延迟：ingest 写完立刻删缓存，若下一次回源读的是还没追上的副本，会把旧值重新写进缓存。对策（选一个，写进 11）：
  1. ingest 删缓存后延迟几秒再删一次（延迟双删）；
  2. 缓存 key 带数据版本号（`data_as_of` 或 ingest_run id），写主库时同时更新 Redis 里的版本号（07 §4.3，推荐）；
  3. 回源固定读主库（数据小，代价可接受）。
- 鉴权查 `api_keys` 走主库或带短 TTL 的缓存：刚创建的 key 立刻能用比省一次主库读更重要。
