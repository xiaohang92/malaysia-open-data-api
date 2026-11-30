# 14 model 层讲解（任务 1.3）

对象：`internal/model/fuel_price_model.go`、`internal/model/ingest_run_model.go`。
说明：以下是**只读代码**得出的讲解与审查，代码尚未对真实 MySQL 运行过。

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
| `LatestSuccessfulForDataset` / `ListAllForDataset`（ingest_run） | **手写（Codex）** | 抓取运行记录的查询 |

这套"接口嵌入 + 结构体嵌入"是 goctl 的设计：生成的代码在 `*_model_gen.go`，会被重新生成覆盖；你的自定义方法在 `*_model.go`，不会被覆盖。

---

## 二、逐个方法讲解

### fuel_price

**`LatestDate(ctx, seriesType, fuelCodes)`**
- 作用：求"包含至少一个所请求油品"的最大 `effective_date`（对应 R7 的 `latest`）。
- SQL：`select max(effective_date) ... where series_type = ? and fuel_code in (...)`。
- 为什么用 `sql.NullTime`：表为空时 `max()` 仍返回一行，值是 NULL，所以要能表示"没有值"。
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

**`LatestSuccessfulForDataset(ctx, datasetID)`**
- 作用：取最近一次 `success` 或 `unchanged` 的运行记录。
- 对应 R6：`ingested_at` 取这类运行的 `finished_at`；也用于变更检测时读上一次的 `body_sha256`（R4）。
- 找不到时把 `sqlx.ErrNotFound` 换成包内的 `ErrNotFound`。

**`ListAllForDataset(ctx, datasetID)`**
- 作用：列出某数据集的全部运行记录。**这个方法不是必需的，而且没有数量上限**（见第四节第 5 点）。

---

## 三、和你熟悉的纯 Go（`database/sql`）有什么差别

go-zero 的 `sqlx` 底层仍是 `database/sql` + MySQL 驱动，不是 ORM，**SQL 还是你自己写**。差别主要在样板代码和横切能力。

| 事情 | 纯 Go | go-zero |
|---|---|---|
| 查多行 | `rows, err := db.QueryContext(...)`，`for rows.Next() { rows.Scan(&a,&b,...) }`，`defer rows.Close()`，再查 `rows.Err()` | `conn.QueryRowsCtx(ctx, &rows, query, args...)`，按结构体的 `db:"列名"` 标签自动填充切片 |
| 查单行 / 单个值 | `db.QueryRowContext(...).Scan(&x)` | `conn.QueryRowCtx(ctx, &x, query, args...)`，`x` 可以是结构体、`int64`、`sql.NullTime` |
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

**1. 日期与时区（会导致差一天的 bug）。**
`date`、`from`、`to` 以 `time.Time` 传给驱动。据我所知，MySQL 驱动会按连接串里的 `loc` 转换时间（你的配置是 `loc=UTC`）。如果某处用 `time.Now()` 或 `ParseInLocation(..., KualaLumpur)` 生成日期，转换后就会差一天，对不上 DATE 列。
做法：日期一律用 `time.Parse("2006-01-02", s)`（得到 UTC 零点）。这对应 R10：`effective_date` 是无时区的日期。

**2. 事务边界：`withSession` 是小写，包外调不到。**
R3 要求"写 `fuel_price` 和写 `ingest_run` 在同一个事务里"。`BatchUpsert` 自己没有事务；而事务要用到的 `withSession` 是未导出的，`internal/ingest` 这类其他包不能调用。
解决思路（选一个，写进决定记录）：
- 在 `model` 包里再加一个**导出方法**，例如 `ApplyIngest(ctx, rows, run)`，里面用 `TransactCtx` + `withSession` 完成两张表的写入。
- 或者把 `withSession` 导出。

**3. 浮点舍入必须在比较之前做。**
上游的 `change_weekly` 有 `-0.029999999999999805` 这种值，`value_rm` 在 Go 里是 `float64`。如果解析后不先舍入到两位小数，就拿去和库里的 `-0.03` 比较，**每次运行都会被判为"有变化"**，`rows_updated` 就永远不是 0，幂等验收（完成标志 2）过不了。
做法：parser 里先舍入，或者全程用"分"（整数）比较。`BatchUpsert` 本身不负责这件事。

**更正（Codex 的回答比我的建议更准确）：** 据 Codex 引用，`docs/01` 的 R2 规定：原值与两位小数相差 ≥ 0.001 要当作**解析失败**，不能静默舍入。所以正确做法是"先判断差值，再舍入"，而不是无条件 `round`。夹具 `synthetic_precision_3dp.csv` 就是用来测这个的。请到 `docs/01` 核对 R2 的原文。

**4. 批量 upsert 没有分批。**
每行 4 个占位符。MySQL 预处理语句的占位符上限是 65535，即约 16000 行。现在全量数据约五六千行，够用；表变大后要分批（例如每批 500 行）。

**5. `ingest_run` 缺一个方法，多了一个不必要的方法。**
- 缺：`/v1/health` 要返回 `last_run_status`（含 `failed`），而 `LatestSuccessfulForDataset` 只看 success 和 unchanged，所以需要"最近一次任意状态"的查询。
- 多：`ListAllForDataset` 无上限，每 6 小时一条，一年约 1460 条，会越读越多。除非有明确用途，否则删掉或加 `limit`。

**6. R4 要核实：`unchanged` 的运行记录是否也写了 `body_sha256`？**
`LatestSuccessfulForDataset` 会返回 `unchanged` 的记录。如果这类记录的哈希是 NULL，下一次比较时就拿到 NULL，变更检测会失效。核对 `docs/01` 的 R4 和 `docs/06`，并确保写入逻辑一致。

**7. 小问题。**
`err == sqlx.ErrNotFound` 建议写成 `errors.Is(err, sqlx.ErrNotFound)`，更稳妥。

---

## 五、怎么验证（`build` 和 `vet` 通过不代表对）

对真实 MySQL 跑一遍：

1. `make up`，等 MySQL 健康；确认两张表已创建。
2. 写一个临时测试或小程序，对 `BatchUpsert` 做以下检查：
   - 空表写入 N 行 → `select count(*)` 等于 N。
   - **同样的 N 行再写一遍** → 行数不变，`updated_at` 不变。
   - 改其中 1 行的值再写 → 只有那 1 行变化。
3. 对 `LatestDate`：空表应返回 `ErrNotFound`；有数据时返回正确日期；传入多个油品时取到的是并集里的最大日期。
4. 对 `History`：`from > to`、`page` 越界、区间内无数据，都要有明确结果。
5. 做一次日期往返：写入一个**不会和真实数据冲突的日期**（如 `1999-01-01`），读出来再格式化，仍是同一天，不是前一天。

**测试数据隔离：** 不要往开发库 `mydata` 里写测试数据。真实数据里很可能已经有 `2026-01-01`（它是周四，而上游按周四生效），拿它当测试键会覆盖真实行。用单独的库（如 `mydata_test`）；并且集成测试要和普通单元测试分开（例如加 `//go:build integration` 标签，或没设置数据库地址就 `t.Skip`），因为 `AGENTS.md` 规定 `make test` 不依赖外部服务。

验收标准：这五步能重复跑通。

---

## 六、可以直接问 Codex 的问题

```text
请针对 internal/model 做以下几件事，先回答，不要改代码：
1. R3 要求 fuel_price 与 ingest_run 在同一个事务里写入，但 withSession 是未导出的。你建议怎么设计？给出两种方案和取舍。
2. 浮点值 -0.029999999999999805 在入库和比较时，你计划在哪一层舍入？
3. health 接口需要最近一次任意状态的运行记录，现在的 model 里没有，是否要新增？
4. unchanged 的运行记录会写 body_sha256 吗？写入点在哪里？
5. 用一个对真实 MySQL 的验证计划回答第五节的五个检查，列出命令。
等我确认后再动手。
```
