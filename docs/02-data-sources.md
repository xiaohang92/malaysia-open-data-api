# 02 数据源

> **上游事实的唯一来源。** 规则（怎么处理这些事实）在 [01](01-business-rules.md)。
> 标记：✅ 已实测（2026-11-28 从这台机器真实请求）｜📄 只看过官方文档｜❓ 推测或未核对。
> 核对时间统一为 **2026-11-28 09:30 前后（马来西亚时间，UTC+8）**。下次接入或排错前请重新核对。

## 1. 平台通用事实

| 项 | 内容 | 状态 |
|---|---|---|
| 开放数据 API 基址 | `https://api.data.gov.my`（data-catalogue、opendosm、weather 等） | ✅ |
| 限流 | Data Catalogue / OpenDOSM / Weather 等 **每分钟 4 次**，超出返回 429 | 📄 https://developer.data.gov.my/rate-limit |
| 查询参数 | `filter=<值>@<列>`、`ifilter`、`contains`、`range`、`sort=-col`、`date_start=<YYYY-MM-DD>@<列>`、`date_end`、`limit`、`include`、`exclude`、`meta=true` | 📄 https://developer.data.gov.my/request-query；✅ 实测 filter/sort/date_start/date_end/include/limit/meta |
| 重定向 | `https://api.data.gov.my/data-catalogue?id=…` 返回 301 到带斜杠的 `/data-catalogue/?id=…`；HTTP 客户端要跟随重定向 | ✅ |
| 静态文件 | `storage.data.gov.my`、`storage.dosm.gov.my` 是 S3 + CloudFront，返回 `ETag`、`Last-Modified`，支持 `If-None-Match` / `If-Modified-Since` → 304 | ✅ |
| 静态文件限流 | 文档里没有写，**不要假设没有** | ❓ |

## 2. 燃油价 `fuelprice`（阶段 1）

### 2.1 基本信息

| 项 | 内容 | 状态 |
|---|---|---|
| 名称 | Price of Petroleum & Diesel | ✅ |
| 页面 | https://data.gov.my/data-catalogue/fuelprice | ✅ |
| 提供方 | Ministry of Finance (MOF)；原始公告：MOF 每周新闻稿 | ✅ 页面 |
| 全量 CSV | https://storage.data.gov.my/commodities/fuelprice.csv | ✅ 200，56,216 字节 |
| 全量 Parquet | https://storage.data.gov.my/commodities/fuelprice.parquet | 📄 页面链接，未下载 |
| JSON API | `https://api.data.gov.my/data-catalogue/?id=fuelprice` | ✅ 见 §3 |
| 许可 | CC BY 4.0（页面原文：“This data is made open under the Creative Commons Attribution 4.0 International License (CC BY 4.0)”） | ✅ 页面 |
| 更新 | WEEKLY；`last_updated 2026-11-25 23:59`，`data_as_of 2026-11-26 00:01`，`next_update 2026-12-02 23:59`（API `meta=true` 返回） | ✅ |
| 署名建议文本 | `Ministry of Finance, Malaysia via data.gov.my`，许可 `CC BY 4.0` | — |

### 2.2 实测表头（✅ 与旧文档**不一致**，已更正）

```text
series_type,date,ron95,ron97,diesel,diesel_eastmsia,ron95_budi95,ron95_skps,diesel_skds,diesel_budi
```

旧文档只列了前 8 列；真实文件多了 **`diesel_skds`、`diesel_budi`** 两列。数据集页面的 “Variable definitions” 截至核对时**仍只定义 8 列**，页面文档落后于数据。

页面对已定义列的说明（原文要点）：

| 列 | 类型 | 页面定义 |
|---|---|---|
| `series_type` | categorical | Price in RM (`level`), or weekly change in RM (`change_weekly`) |
| `date` | Date | The date of effect of the price, YYYY-MM-DD |
| `ron95` / `ron97` | Float | Price per litre, RM |
| `diesel` | Float | Diesel in Peninsular Malaysia, RM/litre |
| `diesel_eastmsia` | Float | Diesel in East Malaysia, RM/litre |
| `ron95_budi95` | Float | RON95 under BUDI 95 subsidy |
| `ron95_skps` | Float | RON95 under the Subsidised Petrol Control System (SKPS) |

### 2.3 页面未定义的两列（❓ 含义是推测）

| 列 | 实测 | 推测含义 |
|---|---|---|
| `diesel_skds` | 2024-06-10 起有值，一直是 2.15 | 柴油补贴管制系统（SKDS，合资格物流/商用车）价格 |
| `diesel_budi` | 2026-07-01 起有值，一直是 2.10 | BUDI Diesel 补贴方案价格（东马 2026-07-01 起转入此方案） |

在官方补充定义前，API 文档要写明“含义为推测”。看到页面更新后改这里和 01 §2.1。

### 2.4 文件格式实测（✅，影响解析器）

| 项 | 实测 |
|---|---|
| 编码 | ASCII/UTF-8，无 BOM，LF 换行，末尾有换行，无引号 |
| 行数 | 977 数据行：`level` 489 行（2017-03-30 → 2026-11-26），`change_weekly` 488 行（2017-04-06 → 2026-11-26） |
| 顺序 | 先全部 `level`（日期升序），再全部 `change_weekly`（日期升序）。**不要依赖这个顺序**（R2） |
| 最早日期 | 2017-03-30 只有 `level` 行，没有 `change_weekly` |
| 空值 | 空字符串；没有 `NA`、`null` 等占位。JSON API 里是 `null` |
| 非空单元格 | 4,452 个 = 长表行数（阶段 1 完成标志的对账数字，**仅对此快照成立**） |
| 小数 | `level` 最多 2 位，有时只写 1 位（`4.0`、`2.1`）；`change_weekly` 带浮点噪声（`-0.029999999999999805`、`0.15000000000000036`），四舍五入到 2 位后与 `level` 差值完全一致（0 处不符） |
| 负数 | `change_weekly` 有负数 |
| 日期规律 | `level` 生效日：周四 369 次、周六 113 次（2021-03 前公告在周五）、另有周一/二/三与 2018 年底按月（每月 1 日）。2024-06-10（周一）、2025-09-30（周二）、2026-07-01（周三）是政策日。**不能假设每 7 天一行** |
| 重复键 | 无重复 `(series_type, date)` |
| 快照指纹 | SHA-256 `5a50ba6269b94a1b1263b979a99761bda712ff386714c653ebd07ddb46346479`，`ETag "12eeb19aba3e9fea5a7e5bc17d592e96"`，`Last-Modified: Wed, 25 Nov 2026 10:31:07 GMT` |

### 2.5 断点与含义变化（✅ 页面 caveat + 数据实测）

- 2018-06-01 GST 归零、2018-09-01 实施 SST：燃油价受管制，不受影响（页面原文）。
- 2018 年底短暂按月公布（实测 2018-10-01、11-01、12-01、2019-01-01）。
- 2021-03-03 起公告日由周五改为周三。
- 2024-06-10 半岛柴油取消补贴，RM2.15 → RM3.35；同日出现 `diesel_skds`=2.15。页面写 2024-06-13 起半岛/东马分开公布；**实测** `diesel` 与 `diesel_eastmsia` 从 2024-06-10 的行就已经不同（3.35 vs 2.15）。
- 2024-06-10 之前，`diesel_eastmsia` 与 `diesel` **每一行都相同**（实测）。
- 2025-09-30 RON95：一般市场价 RM2.60，BUDI 95 RM1.99（每月上限 300 升，合资格个人），SKPS RM2.05。
- 2026-07-01 东马转入 BUDI Diesel 方案：**实测 `diesel_eastmsia` 没有变空**，而是从 2.15 跳到与半岛 `diesel` 相同（3.97），之后每行都与 `diesel` 相同；同日出现 `diesel_budi`=2.10。旧文档“之后预期为空”的推测是错的，已更正。

## 3. JSON API 实测（✅）

| 请求 | 结果 |
|---|---|
| `/data-catalogue/?id=fuelprice&limit=3` | 200，JSON 数组，键含全部 10 列，空值为 `null` |
| `…&filter=level@series_type&sort=-date&limit=2` | 200，最新两周 `level` |
| `…&date_start=2026-11-01@date&date_end=2026-11-30@date&filter=level@series_type&include=date,ron95` | 200，只返回两列 |
| `…&limit=1&meta=true` | 返回 `{"meta":{…,"data_as_of","last_updated","next_update","update_frequency":"WEEKLY","total"},"data":[…]}` |
| 不带 `limit` | 返回全部 977 行 |
| 数值 | 与 CSV 相同，`change_weekly` 同样有浮点噪声 |
| 页面上的过滤选项写作 `change-weekly`，数据里是 `change_weekly` | 以数据为准 |

结论：API 参数已核对，可以作为备选；阶段 1 仍用 CSV（理由见 [11](11-decisions.md) D6）。`meta=true` 的 `next_update` 很适合以后做“精确调度”。

## 4. 阶段 5 候选数据集（抽查结果）

| 候选 | 来源 | 抽查结果 | 状态 |
|---|---|---|---|
| CPI（按大类，月度） | OpenDOSM API `https://api.data.gov.my/opendosm?id=cpi_headline`；页面 https://open.dosm.gov.my/data-catalogue/cpi_headline；CSV `https://storage.dosm.gov.my/cpi/cpi_2d.csv` | API 200：`date`、`division`（`overall` 或 `01`–`13`）、`index`（2010=100）；MONTHLY，`next_update 2026-12-18 13:00`；CSV 200，表头 `date,division,index`，1980-01-01 起；页面 CC BY 4.0。注意：页面 id 是 `cpi_headline`，但它链接的 CSV 文件名是 `cpi_2d.csv`；`storage.dosm.gov.my/cpi/cpi_headline.csv` 是 404 | ✅ |
| 汇率 | BNM Open API `https://api.bnm.gov.my/public/exchange-rate/USD`，头 `Accept: application/vnd.BNM.API.v1+json` | 200：`{"data":{"currency_code","unit","rate":{"date","buying_rate","selling_rate","middle_rate"}},"meta":{"quote","session","last_updated"}}`；`middle_rate` 可能为 `null`。BNM 文档写 `/public/...` 是**正在退役**的旧路由，新路由 `/v1/...` 要 Bearer token（申请制）；session 为 0900/1130/1200/1700。许可/条款：FAQ 写“免费使用”，**具体许可条款未核对** | ✅ 接口 / 📄 退役说明 https://data.bnm.gov.my/openapi/v1.html / ❓ 许可 |
| 天气预报 | `https://api.data.gov.my/weather/forecast`（MET Malaysia） | 200：`location{location_id,location_name}`、`date`、`morning/afternoon/night/summary_forecast`、`summary_when`、`min_temp`、`max_temp`；7 天预报每天更新；CC BY 4.0（开发者文档）。实测值是 `Tiada Hujan`，文档写 `Tiada hujan`（大小写不一致，不要按枚举硬匹配）。地点总数与是否需要分页**未核对** | ✅ 接口 / 📄 许可 https://developer.data.gov.my/realtime-api/weather |

这三个数据集形态各不相同（月度指数 / 每日多场次 / 每天覆盖的预报），正好逼你把 `DataSource` 抽象设计好（04 阶段 5）。

### 4.1 接入任何新数据集前的核对清单

- [ ] 官方页面 URL、数据集 id、提供方
- [ ] 取数方式：全量文件 / API / 增量参数；是否分页
- [ ] 实测表头或 JSON 键，与页面定义逐列对比（fuelprice 的教训：页面会落后于数据）
- [ ] 类型、单位、小数位、空值写法
- [ ] 更新频率与 `next_update`
- [ ] 许可与署名文本
- [ ] 认证、必需请求头、限流（data.gov.my 是 4 次/分钟）
- [ ] 历史深度、已知断点、含义变化
- [ ] 真实样例存进 `testdata/<dataset>_sample.*`，并在 testdata/README.md 记录来源与日期
