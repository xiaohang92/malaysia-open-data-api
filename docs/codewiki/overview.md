# 马来西亚开放数据接口系统

`mydata-api` 是一个基于 go-zero 的马来西亚开放数据服务。它定期从 data.gov.my 获取官方燃油价格，通过 MySQL 保存价格和采集记录，并以公开 REST API 提供油品目录、最新价格、历史价格和数据健康状态。当前仓库处于阶段 2，燃油查询已接入 Redis 和 HTTP 条件缓存。 [阶段与任务](../04-stages.md)

## 系统架构

```mermaid
flowchart LR
    A["接口调用方"] -->|请求公开接口| B["接口处理与业务逻辑"]
    C["官方燃油价格数据"] -->|提供燃油价格文件| D["后台定时采集"]
    E["服务入口与依赖装配"] -->|注册路由| B
    E -->|按配置启用| D
    B -->|查询价格及运行状态| F["数据模型"]
    D -->|事务写入价格和运行记录| F
    F -->|读写持久数据| G["MySQL"]
    F -->|读取查询缓存及更新版本| H["Redis"]
```

接口服务与采集任务通过 go-zero 的 `service.ServiceGroup` 在同一进程中管理。请求路径读取本地数据，后台任务独立访问上游。入口 `main` 通过 `-f` 读取配置，注册统一错误处理器，再构建 `ServiceContext` 并注册路由。 `Ingest.Enabled` 控制是否加入采集任务。 [服务入口](../../mydata.go) · [依赖装配](../../internal/svc/service_context.go) · [配置结构](../../internal/config/config.go)

## 组成与职责

- **公开接口与服务运行**负责路由、参数校验、响应组装、统一错误处理与数据新鲜度检查。 [接口与服务运行](malaysia-open-data-api_http.md)
- **燃油价格采集**负责调度、上游条件请求、CSV 转换和价格差异分类。 [燃油价格采集](malaysia-open-data-api_ingest.md)
- **持久化与查询缓存**封装 MySQL 查询和事务，将价格结果、分页总数与数据时效统一缓存，并在采集提交后更新数据版本。 [持久化与查询缓存](malaysia-open-data-api_storage.md)

## 本地开发与验证

- [模块清单](../../go.mod) 声明 Go 1.25.0 和 go-zero v1.11.0。仓库使用 goctl v1.11.0 生成路由、接口类型和模型骨架。
- `make up` 启动 MySQL 8.4 和 Redis 7，宿主机端口分别为 `127.0.0.1:13306` 和 `127.0.0.1:16379`。MySQL 仅在数据卷为空时执行 `sql/` 顶层迁移。 `make down` 停止容器，`make reset-db` 会删除本地数据卷并重新初始化。 [容器配置](../../docker-compose.yml) · [构建任务](../../Makefile)
- `make run` 加载本地配置并启动 API，默认监听 `0.0.0.0:8888`。启用采集时启动后立即执行首轮采集，随后每 360 分钟运行一次。 [本地配置](../../etc/mydata-api.yaml)
- `make gen-api` 从 `api/mydata.api` 生成代码，`make fmt-api` 格式化接口定义。 `make gen-model CACHE=1` 为未标记 `goctl:skip` 的顶层 SQL 生成缓存模型。修改生成文件应从源定义入手，自定义查询与构造函数在手写模型中维护。 [构建任务](../../Makefile) · [go-zero 笔记](../09-go-zero-notes.md)
- `make test` 执行 `go vet ./...` 和 `go test ./...`，`make test-integration` 运行模型集成测试。服务启动后，`make smoke` 请求健康、最新价格和历史价格接口。 [构建任务](../../Makefile)

## 后续阶段草案

阶段 3 规划账户、API 密钥、限流与使用量统计。阶段 4 规划将公开网关、查询服务和用户密钥服务拆分，`Query` 与 `UserKey` 定义内部 RPC 草案，`stage4` 配置可启动用于服务发现的 etcd。 [阶段任务](../04-stages.md) · [查询草案](../../proto/drafts/query.proto) · [用户密钥草案](../../proto/drafts/userkey.proto)

阶段 6 规划指标与链路追踪。 `stage6` 配置包含 Prometheus 和 Jaeger，Prometheus 草案每 15 秒抓取 `host.docker.internal:6060`，对应未来启用的 `DevServer`。 [容器配置](../../docker-compose.yml) · [指标抓取配置](../../deploy/prometheus.yml) · [本地配置](../../etc/mydata-api.yaml)

## 相关设计

- [业务规则](../01-business-rules.md)与[上游数据说明](../02-data-sources.md)
- [对外接口字段](../../api/mydata.api)与[接口语义及错误码](../05-api-spec.md)
- [数据库设计](../06-database.md)与[已应用的迁移](../../sql/001_init.sql)
- [整体架构](../03-architecture.md)与[系统设计](../07-system-design.md)
