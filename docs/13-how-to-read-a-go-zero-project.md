# 13 怎么读一个 go-zero 项目（接手旧项目用）

目标：拿到陌生的 go-zero 项目，**半小时内**弄清它做什么、怎么分层、请求怎么走、依赖了什么。

## 第 1 步：契约（它对外提供什么）

- `*.api`：REST 接口。看每个 `@handler`、路径、请求/响应类型、有没有 `middleware`。
- `*.proto`：RPC 接口。看 `service` 里的方法。
- 这两种文件是**真相来源**，生成的 Go 代码只是它们的投影。

## 第 2 步：配置（它依赖什么）

- `etc/*.yaml` 与 `internal/config/config.go`：数据库、Redis、etcd、第三方地址、限流与超时。
- 配置结构体里有什么字段，就说明项目依赖什么外部系统。

## 第 3 步：装配（谁依赖谁）

- 入口文件（如 `xxx.go`）：读配置、建 `ServiceContext`、注册路由、启动服务。
- `internal/svc/service_context.go`：**最重要的一个文件**。所有依赖（model、Redis、rpc 客户端、中间件）都在这里构造。看完它就知道系统的零件。

## 第 4 步：追一个请求（最有效）

选一个接口，按这条线跟到底：

```text
.api 里的路由 → internal/handler/routes.go → handler → logic → svcCtx.Model / rpc 客户端 → SQL
```

在 logic 里读懂业务规则；在 model 里读懂 SQL。

## 第 5 步：分清"生成的"和"手写的"

- 生成物不用读细节，只要知道它在。手写代码才是项目的价值。
- 列出没有"自动生成、不要编辑"标记的 Go 文件（标记文字以版本为准，先看一个文件的开头确认）：

```bash
grep -rL "DO NOT EDIT" --include='*.go' .
```

- model 层：`*_model_gen.go` 是生成的，`*_model.go` 里才是自定义查询。
- logic 层文件是"生成的脚手架 + 手写逻辑"，要看里面写了什么。

## 第 6 步：后台任务与横切关注点

- `service.ServiceGroup`、`threading`、定时器：有没有跟 HTTP 服务一起启动的后台任务。
- `middleware`：鉴权、限流、日志。
- 缓存：model 里有没有 `sqlc.CachedConn`；缓存 key 怎么设计、何时失效。
- 事务：搜 `TransactCtx`。

## 第 7 步：验证你的理解

```bash
go build ./... && go vet ./...     # 能编译吗
go test ./...                      # 有测试吗，测的是什么
git log --oneline -30              # 最近改了什么、谁改的
```

- 测试名字往往直接说明业务规则。
- 能本地起起来就起，用 `curl` 打几个接口对照 `.api`。

## 读完后写下的东西

- 一张依赖图（谁调谁）
- 外部依赖清单（数据库表、Redis key 前缀、第三方接口）
- 不确定的地方与要问的人
