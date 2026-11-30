# CHANGES

## v3 — 2026-11-28

- **统一用量计数写法**：R14、04 3.7、D14、03、07 原来互相矛盾。现统一为“进程内聚合 → 每 60 秒各实例加法 upsert 落库”，不经 Redis（D14 记了变更与理由）。
- **docker-compose 端口只绑定 127.0.0.1**：原先 MySQL（root/root）、Redis（无密码）等对同网络的其他机器开放。
- 更正：v2 的说明里“v1 是 16 个文件”是对的；此前口头说的 17 个是计入了一个空目录条目。

## v2 — 2026-11-28

相对输入的 v1 文档包（16 个文件）的改动。核对均在 2026-11-28 上午（马来西亚时间）完成。

### 用真实数据核对后的更正
- **燃油价表头不一致**：真实 CSV 有 10 列，多了 `diesel_skds`、`diesel_budi`（页面定义仍只有 8 列）。已更新 02、01 白名单、SQL 注释。
- **`diesel_eastmsia` 2026-07-01 后不是空的**：实测与半岛 `diesel` 相同。v1 的“预期为空”推测已删除，改为 R8 的三段含义说明。
- **浮点噪声**：`change_weekly` 带 `-0.029999999999999805` 这类值。新增 R2 的十进制解析与四舍五入规则、精度检查。
- **文件格式事实**：行顺序（先 level 后 change_weekly）、首日只有 level、空值写法、不规则生效日等写入 02 §2.4。
- **JSON API 参数已核对**（v1 写“未核对”）：filter/sort/date_start/date_end/include/limit/meta 实测可用；平台限流 4 次/分钟。D6 改为基于实测（ETag/304 与限流）继续选 CSV。
- **CPI / 汇率 / 天气候选已抽查**：三个接口都实测 200，字段与许可写入 02 §4；BNM `/public` 旧路由正在退役、许可条款未核对，已标明。
- **命令更正**：`goctl env check --install --verify` → `--install --verbose`（没有 `--verify`）。
- **go-zero 名称更正与补充**：保留 `SharedCalls → syncx.SingleFlight`；`Prometheus` 配置字段已弃用，改用 `DevServer`；`TokenLimiter` 的 key 在构造时固定；`limit.Align()` 用进程本地时区；Redis 故障时缓存不回源；`sqlx` 连接池默认 64。全部对照 v1.11.0 源码。
- **MySQL 8.0 → 8.4 LTS**（8.0 已停止支持）；upsert 改用行别名语法。
- AGENTS.md 里的示例文件名 `fuelpricemodel.go` 与 `--style go_zero` 不符，已改。

### 新增
- `docs/06-database.md`：全部阶段的 ER 图、表设计理由、容量估算、读写分离（v1 的 ER 草图从 03 移来并扩展）。
- `docs/07-system-design.md`：按 10 万用户推演的系统设计（假设与估算、缓存、限流、扩展、故障模式、安全、SLO、成本、阶段对照、压测计划）。
- `docs/08-ui-design.md`：可选的文档页与开发者控制台设计。
- `docs/10-pitfalls.md`：踩坑清单 P1–P27（多数已实测）。
- 规则 R11–R14（账号、key、额度按用户、用量），错误码补全（05 §4）。
- 决定 D9–D18。
- `sql/planned/002–005`：阶段 3、5、6 的 DDL（v1 只有阶段 1）。
- `api/drafts/stage3-account.api`、`proto/drafts/query.proto`、`proto/drafts/userkey.proto`。
- 新接口 `GET /v1/fuel/codes`；history 分页用 tag `range=[…]` 由框架校验。
- `ingest_run` 增加 `http_status`、`http_etag`、`rows_unchanged`、`rows_missing_upstream`、`warnings`。
- `testdata/fuelprice_sample.csv`（真实样本，52 行）与 7 个 `synthetic_*` 用例，来源与预期写在 testdata/README.md。
- `docker-compose.yml` 按阶段 profile 加 etcd、Prometheus、Jaeger；`deploy/prometheus.yml`；`.gitignore`。
- Makefile：`gen-model` 自动跳过 `goctl:skip` 文件，支持 `CACHE=1`；新增 `reset-db`、`fmt-api`、`smoke`。

### 重组（去重）
- 文件改名：`01-business-logic.md` → `01-business-rules.md`，`06-go-zero-notes.md` → `09-go-zero-notes.md`，`07-decisions.md` → `11-decisions.md`。
- 每个主题只保留一个权威文件（README 文档地图），其他文件只引用编号（R/D/P、§）。
- 错误码只在 05；表结构只在 `sql/` + 06；go-zero 名称只在 09；阶段任务只在 04。

### 验证方式
- SQL：5 个文件在真实 MySQL 8.4.10 上按顺序执行成功（含分区）；用真实快照写入 4,452 行验证 upsert 行为与 `EXPLAIN`。
- `.api`：`goctl api validate` 通过；`goctl api go` 生成后 `go build` + `go vet` 通过（阶段 1 与阶段 3 草案）。
- `goctl model`：001/002/004 生成并编译通过（含 `-c`）；003 联合主键确认 goctl 不支持。
- `.proto`：`goctl rpc protoc` 生成两个服务并 `go build` 通过。
- YAML：三个 YAML 可解析；`etc/mydata-api.yaml` 用 go-zero `conf.MustLoad` 加载成功。
- Mermaid 图与文档内链接：脚本检查（见交付说明）。
- 生成的 Go 代码只用于验证，**没有放进本包**。
