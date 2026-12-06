# 11 设计决定（ADR）

> 改主意时：在对应条目下追加“变更：日期 + 原因”，不要删旧内容。AI 助手不要重新争论这里已定的事，除非你要求。
> “待你决定”的事项在 [README](../README.md#待你决定)。

## D1 先单体，再拆服务
每天时间有限，一开始就上 etcd + protobuf + 多服务，时间会花在基础设施上。单体里先分清 logic / ingest / model 的边界，阶段 4 再拆，用黄金文件回归保证对外行为不变。

## D2 长表存储
上游是宽表。存成 `(effective_date, series_type, fuel_code)` 长表：按油品查历史自然；上游新增油品列（真实发生过：`diesel_skds`、`diesel_budi`）不用改表；与其他数据集形态统一。代价：入库要宽转长，`latest` 要多行聚合。

## D3 两种 series 都存
`level` 与 `change_weekly` 上游都提供，按 R1 忠实镜像。

## D4 抓取用 `time.Ticker`，不引入 cron 库
数据每周才变，“启动即跑 + 固定间隔”加 R3/R4 已足够。需要“周三 23:59 后立刻抓”时，可改为读上游 `meta.next_update`（02 §3）安排下一次，不必引入 cron。

## D5 成功返回资源 JSON，失败返回 `{code,message}`
不做统一信封，符合常见 REST 习惯；go-zero 里实现简单。

## D6 阶段 1 用全量 CSV，不用 JSON API
- 2026-11-28 已核对 JSON API 参数（02 §3），两者数据相同。
- 仍选 CSV：静态文件支持 ETag/304（实测），API 返回 `cache-control: private`、没有 ETag；API 限流 4 次/分钟，静态文件文档未写限流；CSV 一次一个请求拿全量。
- JSON API 留作备选和 `meta.next_update` 的来源。
变更：2026-11-28 由“未核对 API 参数”改为“已核对，基于 ETag 与限流选择 CSV”。

## D7 MySQL 8.4 LTS
`goctl model mysql` 最成熟，缓存路径最顺。8.0 已停止支持，改用 8.4。若想用 PostgreSQL，go-zero 也支持，需改方言（`ON CONFLICT`）与 goctl 命令。
变更：2026-11-28 版本由 8.0 改为 8.4。

## D8 单行解析失败 = 整次运行失败
半份数据比旧数据更危险。若以后发现上游偶发脏行很常见，再改为“跳过坏行并告警”。

## D9 入库用“内存比较 + 只写变化行”
批量 upsert 的影响行数分不出插入和更新各多少（10 P7，实测）。数据量小（4,452 行），整表读进内存比较只要毫秒级，还能顺便记录“旧值 → 新值”。写入仍在一个事务里，用行别名语法的批量 `INSERT … ON DUPLICATE KEY UPDATE`。

## D10 两道变更检测：ETag 优先，SHA-256 兜底
ETag/304 省带宽（实测上游支持）；SHA-256 防止上游重新上传相同内容导致 ETag 变化时白做一次解析。

## D11 上游缺失的行不删除
上游临时出错可能返回不完整文件；自动删除会清掉历史。记 `rows_missing_upstream` + 告警，由人决定。

## D12 不建外键约束
阶段 4 后表分属不同服务；外键也会增加锁竞争与迁移难度。一致性由应用保证（删除用户时同时吊销 key 等）。

## D13 套餐额度放配置，不放数据库
只有 2–3 个套餐、很少改；放配置无需查库、改动可审查。`users.plan` 只存套餐名。

## D14 用量“允许丢失最多 60 秒”
请求路径不写 MySQL，也不为计数访问 Redis：进程内聚合，每 60 秒各实例批量做加法 upsert 落库（`requests = requests + new`，可交换，多实例安全）。实例崩溃会丢最近一个周期的计数。这是免费数据 API，不做精确计费，换来请求路径零数据库写入、零额外 Redis 往返。要精确计费时改成 Redis 计数 + 落库对账。
变更：2026-11-28 统一 R14 / 04 3.7 / 07 / 03 的写法；放弃“进程内 → Redis → MySQL”三层，因为加法 upsert 已能保证多实例安全，Redis 中间层只增加复杂度。

## D15 阶段 5 每个数据集一张强类型表
不做通用 EAV（`dataset, key, field, value`）表：强类型表能用正确的类型、索引和唯一键，goctl 也能生成 model。代价是每个数据集一个迁移文件，可以接受。

## D16 按用户限流用 `PeriodLimit`，Redis 故障时放行
`TokenLimiter` 的 key 构造时固定，不适合 10 万用户（10 P17）。每个套餐一个 `PeriodLimit`。Redis 故障时 fail-open，靠 go-zero 自适应降载保护服务。阶段 3 可推翻。

## D17 API key 用 HMAC-SHA256 + pepper，不用 bcrypt
key 是 ≥190 bit 随机数，不怕字典攻击；每个请求都要验证，慢哈希会把 CPU 打满。pepper 不进数据库。

## D18 goctl 统一用 `--style go_zero`
蛇形文件名更易读；Makefile 与文档统一。

## D19 用 model 方法封装完整入库事务
由 `model.ApplyIngest` 在 model 包内开启事务，并在同一事务中写入变化的 `fuel_price` 行和对应的 `ingest_run`。事务边界对调用方表现为一次完整操作，`withSession` 保持包内实现细节。

## D20 按 R2 在解析后舍入，按整数仙比较
解析上游价格时按 R2 舍入到两位小数；超出 R2 精度容差则整次运行失败。R3 的变更分类将金额转成整数仙比较，不直接比较 `float64`，model 写入已按规则处理的值。

## D21 `unchanged` 运行记录保留响应体哈希
200 响应即使判定为 `unchanged`，也将本次计算的 `body_sha256` 写入运行记录，保证后续哈希比较可继续使用。304 没有响应体时沿用最近一次已知哈希（若存在）；哈希的设置由 ingest 编排层负责。

## D22 燃油查询缓存按数据版本失效

`latest` 和 `history` 在参数校验后使用规范化参数和 Redis 数据版本组成缓存 key。每个 API 进程通过 SingleFlight 合并同一冷 key 的并发回源，单条 SQL 同时读取价格、总数（仅 history）和数据时效。空历史结果正常缓存，无最新价格时由 go-zero 写入未找到占位。

每次 `success` 或 `unchanged` 的 MySQL 事务提交后更换 Redis 版本，因为两种结果都更新 `meta.ingested_at`。并发读取旧版本时只会填充旧 key。版本用随机值并设 300 秒 TTL，版本过期或 Redis 重新启动后不会复用旧 key。查询结果 TTL 默认一天，由 go-zero 加抖动。

Redis 读取失败时，`latest` 和 `history` 返回 HTTP 503 / `50301`，不回源 MySQL。价格抓取和健康检查继续使用 MySQL。如果事务已提交但版本更新失败，记录错误并保留提交，旧版本最多存活到原有的 300 秒 TTL。
