# 14 model 层讲解（任务 1.3）

对象：`internal/model/fuel_price_model.go`、`internal/model/ingest_run_model.go`。
说明：本文解释 model 层代码和已知取舍。`make test-integration` 已对真实 MySQL 验证 fuel_price 的核心查询与写入；抓取编排本身仍待阶段 1.7 实现。

---

## 一、先分清：哪些是 goctl 的脚手架，哪些是手写的

| 部分 | 谁写的 | 作用 |
|---|---|---|
| `var _ FuelPriceModel = (*customFuelPriceModel)(nil)` | 脚手架 | 编译期检查：这个结构体是否实现了接口 |
| `FuelPriceModel` 接口里的 `fuelPriceModel` | 脚手架 | 嵌入**生成的接口**（Insert / FindOne / Update 等） |
| `customFuelPriceModel` 结构体 | 脚手架 | 嵌入 `*defaultFuelPriceModel`，继承生成的全部方法 |
| `NewFuelPriceModel(conn)` | 脚手架 | 构造函数，传入数据库连接 |
| `withSession` | 脚手架 | 让同一个 model 在事务里使用（见第四节第 2 点） |
| `LatestDate` / `ListByDate` / `History` / `ListAllForDataset` / `BatchUpsert` | **手写（Codex）** | 业务需要的自定义查询 |
| `inPlaceholders` / `stringArgs` | **手写（Codex）** | 辅助函数 |
| `LatestForDataset` / `LatestSuccessfulForDataset`（ingest_run） | **手写** | 分别查询最近任意状态、最近成功或未变化的运行记录 |

这套"接口嵌入 + 结构体嵌入"是 goctl 的设计：生成的代码在 `*_model_gen.go`，会被重新生成覆盖；你的自定义方法在 `*_model.go`，不会被覆盖。

---

## 二、逐个方法讲解

### fuel_price

**`LatestDate(ctx, seriesType, fuelCodes)`**
- 作用：求"包含至少一个所请求油品"的最大 `effective_date`（对应 R7 的 `latest`）。
- SQL：`select max(effective_date) ... where series_type = ? and fuel_code in (...)`。
- 为什么用带 `db` 标签结构体包住 `sql.NullTime`：表为空时 `max()` 仍返回一行，值是 NULL，需要保留有效性标记；go-zero 的 `QueryRowCtx` 不支持把裸 `sql.NullTime` 当作标量扫描目标。
- 空结果返回 `ErrNotFound`，上层映射成 404 / `40401`。
- 传入空的 `fuelCodes` 直接返回 `ErrNotFound`，避免生成 `in ()` 这种非法 SQL。

**`ListByDate(ctx, date, seriesType, fuelCodes)`**
- 作用：取某一天、某个系列、若干油品的全部行，按 `fuel_code` 排序。
- 配合 `LatestDate`：先查最新日期，再查这一天的行，对应 `latest` 接口。
- 空 `fuelCodes` 返回空切片，不查库。

**`History(ctx, fuelCode, seriesType, from, to, page, pageSize)`**
- 作用：历史分页，对应 `history` 接口。
- 动态拼 `where`：`from`、`to` 是指针，`nil` 表示不限。条件字符串是固定片段，**值全部走 `?` 占位符**，不会 SQL 注入。
- 先 `count(*)` 求 `total`，再 `order by effective_date desc limit ? offset ?`。
- 顺序有讲究：`args` 先用于 count，之后才追加 `pageSize` 和 offset，所以两条查询的参数不会混。
- `page < 1 || pageSize < 1` 返回普通错误：**参数范围的业务校验应在 logic 层做**（R7），这里只是兜底。

**`ListAllForDataset(ctx)`**
- 作用：把整张 `fuel_price` 读进内存。
- 用途：R3 / D9 要求"值真的变了才算 updated"，而 `ON DUPLICATE KEY UPDATE` 的影响行数分不出插入和更新，所以入库前先读出旧数据，在内存里比较。
- 现在表只有几千行，可以接受。名字叫 "ForDataset"，但没有按数据集过滤，因为这张表只存燃油价。

**`BatchUpsert(ctx, rows)`**
- 作用：一条语句批量写入，冲突时更新 `value_rm`。
- 生成的 SQL 形如：`insert into fuel_price (...) values (?,?,?,?),(?,?,?,?) as new on duplicate key update value_rm = new.value_rm`。
- `as new` 是行别名写法，需要 MySQL 8.0.19+（与 `docs/06` 的约定一致）。
- 唯一键 `(effective_date, series_type, fuel_code)` 决定"冲突"。
- **它自己不开事务，也不返回插入/更新数**（见第四节）。

**`inPlaceholders(n)` / `stringArgs`**
- 生成 `?,?,?` 和把 `[]string` 转成 `[]any`。`in (...)` 的条数是动态的，数据库驱动不能直接绑定切片，所以要手工展开。

### ingest_run

**`LatestForDataset(ctx, datasetID)`**
- 作用：取该数据集最近一条运行记录，不限 `success`、`unchanged` 或 `failed`，供 health 展示最近运行状态。
- 按 `finished_at DESC, id DESC` 排序；没有记录时返回 `ErrNotFound`。

**`LatestSuccessfulForDataset(ctx, datasetID)`**
- 作用：取最近一次 `success` 或 `unchanged` 的运行记录。
- 对应 R6：`ingested_at` 取这类运行的 `finished_at`；也用于变更检测时读上一次的 `body_sha256`（R4）。
- 没有记录时把 `sqlx.ErrNotFound` 换成包内的 `ErrNotFound`，用 `errors.Is` 判断底层错误。

---

## 三、和你熟悉的纯 Go（`database/sql`）有什么差别

go-zero 的 `sqlx` 底层仍是 `database/sql` + MySQL 驱动，不是 ORM，**SQL 还是你自己写**。差别主要在样板代码和横切能力。

| 事情 | 纯 Go | go-zero |
|---|---|---|
| 查多行 | `rows, err := db.QueryContext(...)`，`for rows.Next() { rows.Scan(&a,&b,...) }`，`defer rows.Close()`，再查 `rows.Err()` | `conn.QueryRowsCtx(ctx, &rows, query, args...)`，按结构体的 `db:"列名"` 标签自动填充切片 |
| 查单行 / 单个值 | `db.QueryRowContext(...).Scan(&x)` | `conn.QueryRowCtx(ctx, &x, query, args...)`；使用受支持的标量，或带 `db` 标签的结构体。裸 `sql.NullTime` 不受支持，见第四节第 7 点 |
| 没有行 | `sql.ErrNoRows` | `sqlx.ErrNotFound`（goctl 在 `vars.go` 里起了别名 `ErrNotFound`） |
| 事务 | 手写 `BeginTx` / `defer Rollback` / `Commit` | `conn.TransactCtx(ctx, func(ctx, session) error {...})`，函数返回 error 自动回滚，否则自动提交 |
| 列清单 | 自己写 `select a,b,c`，容易漏列 | 生成的常量 `fuelPriceRows` |
| 基础 CRUD | 每张表自己写 | goctl 生成 `Insert`、`FindOne`、`FindOneBy唯一键`、`Update`、`Delete` |
| 超时/取消 | 传 `ctx` | 同样传 `ctx`；每个方法都有带 `Ctx` 的版本，用带 `Ctx` 的 |
| 依赖传递 | 常见是全局 `db` 变量 | 构造函数注入：`NewFuelPriceModel(conn)`，在 `ServiceContext` 里装配 |

据我所知，go-zero 的 `sqlx` 还内置了熔断、慢查询日志和链路追踪/指标钩子，这是纯 `database/sql` 没有的。具体行为请读 `core/stores/sqlx` 的源码确认，我这次没有重新核对 v1.11 的实现。

### 同一件事的对照

纯 Go 查多行：

```go
rows, err := db.QueryContext(ctx, q, args...)
if err != nil { return nil, err }
defer rows.Close()
var out []FuelPrice
for rows.Next() {
    var r FuelPrice
    if err := rows.Scan(&r.Id, &r.EffectiveDate, &r.SeriesType, &r.FuelCode, &r.ValueRm /* ... */); err != nil {
        return nil, err
    }
    out = append(out, r)
}
return out, rows.Err()
```

go-zero：

```go
var out []FuelPrice
err := m.conn.QueryRowsCtx(ctx, &out, q, args...)
```

纯 Go 事务：

```go
tx, err := db.BeginTx(ctx, nil)
if err != nil { return err }
defer tx.Rollback()
// ... tx.ExecContext(...)
return tx.Commit()
```

go-zero 事务：

```go
err := conn.TransactCtx(ctx, func(ctx context.Context, s sqlx.Session) error {
    // 用 s.ExecCtx(...) 或 model.withSession(s)
    return nil // 返回 error 就回滚
})
```

### 两个容易混淆的名字

- `QueryRowCtx`（单数 Row）：一行或一个标量。
- `QueryRowsCtx`（复数 Rows）：多行，填充切片。

---

## 四、我读代码发现的、需要核实或注意的地方

按重要程度排序。

**1. 日期与时区。**
`effective_date` 是无时区的日期（R10）。测试用 `time.Parse("2006-01-02", "1999-01-01")` 写入并读回，真实 MySQL 往返后日期仍正确。日期输入继续用 `time.Parse`，不要用 `time.Now()` 或按马来西亚时区构造日期再直接传给 DATE 列。

**2. 事务边界：设计已定，实现待做。**
R3 要求变化的 `fuel_price` 行和对应 `ingest_run` 在同一事务中写入。D19 已决定由导出的 `model.ApplyIngest(ctx, rows, run)` 在 model 包内调用 `TransactCtx` 和 `withSession` 完成；不导出 `withSession`。该方法目前尚未实现，属于阶段 1.7 的 store 工作。

**3. 金额舍入与比较：规则已定，实现待做。**
R2 / D20 要求 parser 先检查精度：原值与两位小数的差达到 `0.001` 就报解析失败，否则舍入到两位。R3 比较时转成整数仙，避免直接比较 `float64`。这属于尚未实现的 parser/store 工作；`BatchUpsert` 不负责舍入。

**4. 批量 upsert 没有分批。**
每行 4 个占位符。MySQL 预处理语句的占位符上限是 65535，即约 16000 行。现在全量数据约五六千行，够用；表变大后要分批（例如每批 500 行）。

**5. `ingest_run` 查询。**
health 所需的任意状态查询已由 `LatestForDataset` 提供；R4/R6 仍用 `LatestSuccessfulForDataset` 取最近成功或未变化记录。无调用方且无上限的 ingest_run `ListAllForDataset` 已删除；fuel_price 的 `ListAllForDataset` 仍保留给 R3 内存比较使用。

**6. R4 哈希记录：规则已定，实现待做。**
D21 已决定：200 响应即使判为 `unchanged`，也写入本次 `body_sha256`；304 没有响应体时沿用最近一次已知哈希（若有）。设置哈希的责任在 ingest 编排层，目前等待阶段 1.7 实现。

**7. go-zero 标量扫描限制（已修复）。**
go-zero v1.11.0 的 `QueryRowCtx` 不把裸 `sql.NullTime` 当作标量；真实 MySQL 测试曾因此失败。`LatestDate` 现在给 `MAX(effective_date)` 起列别名，并用带 `db` 标签的结构体包住 `sql.NullTime`，空表返回 `ErrNotFound`。`LatestSuccessfulForDataset` 也已用 `errors.Is` 判断未找到错误。

---

## 五、真实 MySQL 集成验证

测试位于 `internal/model/fuel_price_model_integration_test.go`，使用 `//go:build integration` 隔离。`MYDATA_TEST_DSN` 未设置时会跳过；设置时只接受 `mydata_test`，每个测试开始前重建该库并执行 `sql/001_init.sql`。缓存版 model 的集成测试需要 `MYDATA_TEST_REDIS_ADDR` 指向独立测试 Redis。普通 `make test` 不会连接外部服务。

运行方式：

```sh
MYDATA_TEST_REDIS_ADDR=127.0.0.1:16379 \
MYDATA_TEST_DSN='user:password@tcp(127.0.0.1:13306)/mydata_test?charset=utf8mb4&parseTime=true&loc=UTC&multiStatements=true' make test-integration
make test
```

已验证 `BatchUpsert` 幂等与 `updated_at`、`LatestDate`、`ListByDate` 排序、`History` 闭区间和分页统计、日期往返；两个命令均通过。测试不会写开发库 `mydata`。

## 六、接下来要实现

- 阶段 1.6：parser 实现 R2 精度检查、舍入与日期解析。
- 阶段 1.7：fetcher/parser/store/runner；由 `ApplyIngest` 事务写入价格与运行记录，并落实 R4 的 `body_sha256` 记录规则。
