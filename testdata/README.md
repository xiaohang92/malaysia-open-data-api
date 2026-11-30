# testdata

规则：`fuelprice_*` 是**真实下载**的上游数据，原样未改；`synthetic_*` 是从真实样本**改动一处**构造的边界用例，改了什么写在下表。两类不混用。测试不联网（AGENTS.md）。

## 真实样本：fuelprice_sample.csv

| 项 | 内容 |
|---|---|
| 来源 | https://storage.data.gov.my/commodities/fuelprice.csv |
| 下载时间 | 2026-11-28 09:32（马来西亚时间，UTC+8） |
| 上游快照 | 977 行、56,216 字节、SHA-256 `5a50ba62…46346479`（完整值见 docs/02 §2.4），数据日期到 2026-11-26 |
| 许可 | CC BY 4.0，Ministry of Finance, Malaysia via data.gov.my（数据集页面原文核对） |
| 内容 | 表头 + 52 行原样摘取（保持上游的行顺序：先 `level` 后 `change_weekly`）：最早 20 行 `level`，加边界日期 2017-04-06/13、2018-11-01 ~ 2019-01-05（按月公布）、2024-06-06/10/13（柴油取消补贴）、2025-09-25/30、2025-10-09（RON95 三档）、2026-06-25、2026-07-01/09（东马转 BUDI Diesel）、2026-11-19/26（最新）两种序列 |
| 统计 | `level` 35 行、`change_weekly` 17 行、非空单元格 260 个 = 解析后应得 260 条长表记录 |
| SHA-256 | `6cc8fc506102570f695c31e583ba727e07f9f820aaec0168985630a74c22180c` |

它覆盖的真实特征：浮点噪声（`-0.1499999999999999`）、1 位小数（`4.0`）、空单元格、新列从中途开始有值、2017-03-30 只有 `level`、非周四的生效日。

要完整文件做对账时自己下载（`.gitignore` 已忽略 `*_full.csv`）：

```bash
curl -fsS -A "mydata-api-dev" -o testdata/fuelprice_full.csv https://storage.data.gov.my/commodities/fuelprice.csv
head -1 testdata/fuelprice_full.csv    # 与 docs/02 §2.2 对比；不一致先改文档
```

## 构造用例：synthetic_*

除 `synthetic_shuffled.csv` 外，都以样本中 4 行真实数据为底：`level` 2026-11-19、2026-11-26，`change_weekly` 2026-11-19、2026-11-26（32 个非空单元格）。

| 文件 | 相对真实数据改了什么 | 预期（规则） |
|---|---|---|
| `synthetic_empty_cell.csv` | `level` 2026-11-26 的 `ron97` 清空 | 解析出 31 条；该格不产出行（R2） |
| `synthetic_revised.csv` | `level` 2026-11-19 的 `ron95` 3.72 → 3.73 | 先用 `fuelprice_sample.csv` 入库，再入这个：`rows_updated = 1`、`rows_inserted = 0`、`rows_unchanged = 31`、`rows_missing_upstream = 228`，并有一条 warn 日志 3.72→3.73（R3） |
| `synthetic_extra_column.csv` | 表头末尾加 `ron100`，每行值 4.99 | 成功；仍是 32 条；`warnings` 含 `ron100`（R3） |
| `synthetic_bad_date.csv` | `level` 2026-11-26 的日期改为 `2026-11-31` | 整次 `failed`，不写任何行（R3、D8） |
| `synthetic_header_missing.csv` | 删掉 `ron97` 整列 | 整次 `failed`（必需列缺失，R3） |
| `synthetic_precision_3dp.csv` | `level` 2026-11-26 的 `ron95` 3.47 → 3.475 | 整次 `failed`（与 2 位小数差 ≥ 0.001，R2） |
| `synthetic_shuffled.csv` | `fuelprice_sample.csv` 的 52 行用固定种子 42 打乱顺序 | 结果与原样本完全相同（R2：不依赖顺序） |

以后要加新用例：从真实样本复制，改**一处**，在上表登记。新数据集的样本命名为 `<dataset>_sample.*`，并补一张同样的来源表。
