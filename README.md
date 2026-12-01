# mydata-api

用 **go-zero** 构建的**马来西亚公开数据 API 平台**：定时抓取官方开放数据（data.gov.my / OpenDOSM / BNM），清洗入库，以自己的公开 API 提供查询，逐步加上缓存、API key、限流、用量统计、微服务拆分与可观测性。

这是一个**学习 go-zero 的作品项目**：代码由本人独立实现；规划与文档由 AI 助手辅助产出。虽然是学习用，设计按 **10 万注册开发者**推演（[docs/07](docs/07-system-design.md)），每个阶段只实现该阶段需要的部分。

## 当前进度

以 [docs/04-stages.md](docs/04-stages.md) 顶部的 `CURRENT_STAGE` 为准。没有时间表，达到“完成标志”才进入下一阶段。

## 文档地图

每个主题只有一个权威文件，其他地方只链接不复制。

| 文件 | 读者 | 唯一负责的内容 |
|---|---|---|
| [docs/01-business-rules.md](docs/01-business-rules.md) | 人 + AI | 业务规则 R1–R14、fuel_code 白名单、套餐额度 |
| [docs/02-data-sources.md](docs/02-data-sources.md) | 人 + AI | 上游事实（实测表头、格式、断点、API 参数、候选数据集核对结果） |
| [docs/03-architecture.md](docs/03-architecture.md) | 人 | 技术栈、组件图、代码分层、时序图（各阶段） |
| [docs/04-stages.md](docs/04-stages.md) | 人 + AI | `CURRENT_STAGE`、6 个阶段的任务与完成标志 |
| [docs/05-api-spec.md](docs/05-api-spec.md) | 人 + AI | 接口语义、示例、HTTP 头、错误码 |
| [docs/06-database.md](docs/06-database.md) | 人 + AI | ER 图（全部阶段）、表设计理由、容量估算、读写分离 |
| [docs/07-system-design.md](docs/07-system-design.md) | 人 | 10 万用户推演：容量、缓存、限流、扩展、故障、安全、SLO、成本、阶段对照 |
| [docs/08-ui-design.md](docs/08-ui-design.md) | 人 | 可选：文档页与开发者控制台 |
| [docs/09-go-zero-notes.md](docs/09-go-zero-notes.md) | 人 + AI | go-zero / goctl 名称与命令（已对 v1.11.0 核对） |
| [docs/10-pitfalls.md](docs/10-pitfalls.md) | 人 + AI | 踩坑清单 P1–P27 |
| [docs/11-decisions.md](docs/11-decisions.md) | 人 + AI | 设计决定 D1–D21 |
| [AGENTS.md](AGENTS.md) / [CLAUDE.md](CLAUDE.md) | AI | AI 助手工作规则（Cursor、Claude Code 等会自动读） |
| [CHANGES.md](CHANGES.md) | 人 | 文档包版本变化 |
| `api/mydata.api` | 人 + goctl | 阶段 1 对外契约（goctl 输入） |
| `api/drafts/`、`proto/drafts/` | 人 | 阶段 3 的 `.api`、阶段 4 的 `.proto` 草案（已验证可生成，暂不生成） |
| `sql/`、`sql/planned/` | 人 + goctl | 已启用 / 按阶段计划的 DDL |
| `etc/mydata-api.yaml` | 人 | 配置样例（按阶段注释） |
| `testdata/` | 人 + AI | 真实样本与构造用例（来源、日期、许可见其 README） |
| `docker-compose.yml`、`deploy/` | 人 | 本地依赖（按阶段 profile） |

**建议阅读顺序**：本文件 → 01 → 02 → 04（阶段 1）→ 05 → 03 → 10 → 09。07 可以先粗读 §2–§3，到对应阶段再细读。

## 快速开始（阶段 1）

需要 Go 1.25+ 和 Docker Compose。仓库已包含 `go.mod` 和生成代码；普通运行不需要重新初始化模块或运行 goctl。

启动依赖与 API：

```bash
make up       # MySQL 映射到 127.0.0.1:13306
make run
```

`make run` 会启动 API 并立即执行一次燃油价抓取；服务监听 `localhost:8888`。另开一个终端运行 `make smoke` 检查 health、latest 和 history：

```text
$ make smoke
curl -fsS localhost:8888/v1/health && echo
{"status":"ok","datasets":[{"id":"fuelprice","data_as_of":"2026-11-26","ingested_at":"2026-11-28T01:35:02Z","last_run_status":"unchanged","stale":false}]}
curl -fsS 'localhost:8888/v1/fuel/latest?fuel=ron95,diesel' && echo
{"effective_date":"2026-11-26","series":"level","prices":[{"fuel":"ron95","value_rm":3.47},{"fuel":"diesel","value_rm":4.47}],"meta":{"source":"Ministry of Finance, Malaysia via data.gov.my","license":"CC BY 4.0","data_as_of":"2026-11-26","ingested_at":"2026-11-28T01:35:02Z"}}
curl -fsS 'localhost:8888/v1/fuel/history?fuel=ron95&page_size=3' && echo
{"fuel":"ron95","series":"level","items":[{"effective_date":"2026-11-26","value_rm":3.47},{"effective_date":"2026-11-19","value_rm":3.72},{"effective_date":"2026-11-12","value_rm":3.87}],"page":1,"page_size":3,"total":489,"meta":{"source":"Ministry of Finance, Malaysia via data.gov.my","license":"CC BY 4.0","data_as_of":"2026-11-26","ingested_at":"2026-11-28T01:35:02Z"}}
```

示例响应对应 2026-11-28 的上游快照；实际日期和 `ingested_at` 会随数据更新。运行普通单元测试与静态检查：

```bash
make test
```

只有修改 `.api` 或 `sql/` DDL 时才需要安装 goctl 并运行 `make gen-api` 或 `make gen-model`；goctl 版本和生成步骤见 [docs/09-go-zero-notes.md](docs/09-go-zero-notes.md)。

## 待你决定

开工前或到对应阶段时决定；决定后记进 [docs/11](docs/11-decisions.md)。

| # | 事项 | 默认（我先定的） | 何时要定 |
|---|---|---|---|
| 1 | 是否开放匿名访问 | 开放，每 IP 每分钟 10 次（R13） | 阶段 3 |
| 2 | 套餐数字 | free 60/分、1,000/日；pro 600/分、50,000/日（R13） | 阶段 3 |
| 3 | Redis 故障时缓存怎么办 | go-zero 默认快速失败；是否自己加“降级到 DB” | 阶段 2 |
| 4 | Redis 故障时限流怎么办 | fail-open（D16） | 阶段 3 |
| 5 | 密码哈希库 | argon2id（`golang.org/x/crypto`，新增依赖） | 阶段 3 |
| 6 | 解析失败策略 | 单行失败 = 整次失败（D8） | 现在可改 |
| 7 | `diesel_skds`、`diesel_budi` 是否对外提供 | 提供，并标注“含义为推测”（02 §2.3） | 阶段 1 |
| 8 | UI 做不做、用什么 | 不做；要做时见 08 | 任意 |
| 9 | 阶段 2 起是否支持读副本、用哪种缓存失效方案 | 版本号方案（07 §4.3） | 阶段 2/4 |

## 数据来源与许可

燃油价数据来自马来西亚财政部（Ministry of Finance），经 data.gov.my 以 **CC BY 4.0** 开放。使用必须署名；本项目每个数据响应都带 `meta.source` 与 `meta.license`。其他数据集的来源与许可见 [docs/02](docs/02-data-sources.md)。
