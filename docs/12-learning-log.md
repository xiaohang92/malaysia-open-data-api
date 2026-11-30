# 12 学习日志

记录做项目过程中**意料之外的事**、原因、谁的问题、学到了什么。每遇到一件就追加一条，格式见末尾。

最后更新：2026-11-30（做到阶段 1 任务 1.3 的 model 层，尚未提交）

---

## 一、做到哪里了

| # | 做了什么 | 状态 |
|---|---|---|
| 0 | 在 GitHub 建公开仓库 `malaysia-open-data-api`，加 MIT、`.gitignore` | 完成 |
| 1 | 发现本机有"两层嵌套的 Git 仓库"，把文件并到外层，删掉内层 | 完成 |
| 2 | 把文档包（v3）复制进仓库，首次提交并推送 | 完成 |
| 3 | 补 `.gitignore`（`testdata/*_full.csv`、二进制名、`coverage.out`） | 完成 |
| 4 | `go mod init github.com/xiaohang92/malaysia-open-data-api` | 完成 |
| 5 | 安装 `goctl v1.11.0`，环境检查通过 | 完成 |
| 6 | 修 Makefile（macOS make 3.81 不认 `.RECIPEPREFIX`）→ 改 Tab | 完成 |
| 7 | 任务 1.2：`make gen-api` 生成骨架，`go mod tidy` + `build` + `vet` 通过 | 完成，已推送 |
| 8 | 任务 1.3：`make gen-model` 生成 model，补自定义查询（upsert 等） | **代码已写，未提交，未对真实 MySQL 验证** |

---

## 二、意外事件与责任归属

判断标准：**文档/建议错**＝内容本身不对；**正常流程**＝Go/goctl 本来就这样，不是错误；**环境问题**＝工具运行环境导致，与项目无关。

| # | 现象 | 原因 | 归属 | 学到什么 |
|---|---|---|---|---|
| 1 | 出现内外两个 Git 仓库 | 怎么嵌套的我不清楚，大概率是创建/克隆时工作区开在了子目录。修复本身是对的 | 操作问题，原因未查明 | 开工第一件事：`git rev-parse --show-toplevel` 确认仓库根在哪 |
| 2 | 我以为 `testdata/docs/...` 已在外层仓库里 | 我看截图**猜**的，外层 `git status` 证明猜错了 | **我的建议错** | 让工具输出事实（`git status`），别靠截图推断 |
| 3 | 我说 v1 是 17 个文件 | 打包脚本把一个空目录条目也算进去，实际 16 个 | **我的错**（小） | 数文件用 `git ls-files \| wc -l`，别靠压缩包计数 |
| 4 | 我说包里没有 `.gitignore`，提交后是 40 个文件 | 包里其实有，实际 39 个；`cp -Rn` 保留了你原来的那份，包里的 3 条规则没进来 | **我的错** | `cp -n` 不会合并内容，只会跳过同名文件；同名文件要手动 diff |
| 5 | 我猜的二进制名 `/mydata-api` 拦不住真正的二进制 | `go build` 的默认产物名取自 **module 路径最后一段**，是 `malaysia-open-data-api` | **我的错** | 默认二进制名 = module 最后一段；更好的做法是 `go build -o bin/xxx` |
| 6 | `make` 报 `missing separator` | 我用了 `.RECIPEPREFIX`（GNU make ≥ 3.82 才有），macOS 自带 3.81。v2/v3 沿用了它 | **我的错**，文档继承 | macOS 的 make 很老；Makefile 用标准 Tab 最稳 |
| 7 | 我给的 `goctl env check --install --verify` 不对 | `--verify` 不是有效参数。v3 文档写的是 `--verbose`，**文档是对的，我的聊天建议错了** | **我的建议错** | 命令参数以 `goctl xxx --help` 为准，不要凭记忆 |
| 8 | 同一条命令卡在重复提示 `input 'y' for yes` | 没有终端可以输入确认；加 `--force` 跳过提示 | 环境问题（Codex 非交互执行） | 需要确认的命令，在自动化环境里要找"跳过提示"的开关 |
| 9 | `goctl: command not found` | `~/go/bin` 不在 PATH 里。非交互 shell **不读** `~/.zshrc`，所以 Codex 里要临时加 PATH | 正常流程 + 环境问题 | `go install` 装到 `$(go env GOPATH)/bin`；交互与非交互 shell 的 PATH 可能不同 |
| 10 | 首次 `go install goctl` 好像没装上，第二次才成功 | 原因不明，第一次输出只有下载日志，可能被中断 | 未查明 | 失败后先 `ls $(go env GOPATH)/bin` 确认，再重试 |
| 11 | 我早先建议 `goctl@latest`，文档要求 `@v1.11.0` | goctl 版本要与 `go.mod` 里的 go-zero 版本匹配，生成的代码依赖具体版本 | **我的建议不严谨**，文档对 | 代码生成器要**固定版本** |
| 12 | `go build` 报 `missing go.sum entry` | 生成的代码 import 了 go-zero，但 `go.mod` 里还没有这个依赖。**两次都出现**（骨架一次，model 引入 MySQL 驱动又一次） | **正常流程** | 新增 import 后先 `go mod tidy`；`go.mod` 是随代码长出来的 |
| 13 | `git diff --check` 提示两个 `.api` 文件末尾多一个空行 | 包里的文件格式小瑕疵 | 文档包的小问题，无害 | 可用 `goctl api format` 统一格式 |
| 14 | `Hook failed: No such file or directory` | 看起来是 Codex 自己的钩子脚本找不到文件，与仓库无关 | 环境问题 | 可忽略；一直出现再去查 Codex 配置 |
| 15 | Codex 读不到、写不了外层目录/Go 缓存 | Codex 的可写根目录还指向**已被删除**的内层目录 | 环境问题（嵌套仓库的后遗症） | 改了目录结构后，要重新在新位置打开工具 |
| 16 | v2 包里用量计数写了三种互相矛盾的方案；compose 端口开在所有网卡上 | Grok 的 v2 包与我的 v1 都有 | **文档错**（v2），compose 问题**两边都有** | 一条规则只能写在一个地方，别处引用编号 |
| 17 | v1 文档里的 `SharedCalls` | 已改名为 `syncx.SingleFlight` | **我的错**（Grok 查源码发现） | go-zero 的名字会随版本变，以源码为准 |
| 18 | 提交前 `go.sum` 多了 go-sqlmock 校验和，`go.mod` 没有该条目 | go-zero v1.11.0 的 sqlx 测试依赖 sqlmock；tidy 解析完整依赖图时记录了它的校验和 | 正常流程（此前说“go.sum 只会多 MySQL 驱动”说得太死） | 用 `go mod why -m github.com/DATA-DOG/go-sqlmock`、`go mod graph &#124; grep go-sqlmock`、`go mod verify` 查明；`go.mod` 管依赖，`go.sum` 管校验和，不要手改 go.sum |
| 19 | `git push` 报 `cannot lock ref`，但远程已更新 | 原因未查明，推测是服务器更新引用时的竞态 | 环境问题 / 未查明 | 对比 `git ls-remote origin refs/heads/main` 与 `git rev-parse HEAD`，再 `git fetch` 并看 `git status -sb`；推送报错不等于失败，以提交哈希核实 |
| 20 | goctl model 生成的文件（goctl api 生成的没有这个问题）出现 `100755` 权限 | 观察到 goctl model 生成的文件带可执行权限，原因没有深究 | 工具行为，无害但不整洁 | 用 `git ls-files -s` 检查 mode；已用单独的权限提交修复。重新生成代码可能再次带来权限变化，避免把权限修正和内容改动混在一起 |
| 21 | 真实 MySQL 集成测试中 `TestLatestDate` 的空表断言失败 | 预期 `ErrNotFound`，实际得到 `not matching destination to scan`；go-zero `QueryRowCtx` 不会把裸 `sql.NullTime` 当作可扫描标量 | 已确认的 model bug，已修复 | 用带 `db` 标签的小结构体接收别名列，再检查 `sql.NullTime.Valid`；真实 MySQL 集成测试现已通过 |

### 结论：是谁的问题？

- **我的建议/文档错误**：2、3、4、5、6、7、11、17，以及 16 的一部分。这是大头，别把它们当成"go-zero 难用"。
- **Go / goctl 的正常流程**（不是错误）：9、12。这些是你最该学的东西，见下一节。
- **环境与工具问题**：8、14、15，以及 1、10 原因未查明。
- **Codex 本身**：整体表现是谨慎的：删除前先检查、先读文档、**发现了我的 4 处错误**（make 版本、`--verify`、包里已有 `.gitignore`、文件数）。它不是错误的来源。
- **Grok 的 v2 包**：质量高，但有 16 中提到的内部矛盾。

**真正的教训：** 对任何 AI（包括我）给的命令、文件数、参数名，都用工具验证（`--help`、`git status`、`ls`、源码）。多个来源互相核对，抓出了好几处错。

---

## 三、go-zero 学习点

### 1. goctl 生成了什么（任务 1.2）

`make gen-api` 从 `api/mydata.api` 生成：

| 路径 | 作用 | 能手改吗 |
|---|---|---|
| `mydata.go` | 入口：读配置、建 `ServiceContext`、起服务 | 可以，但少改 |
| `internal/config` | 配置结构体 | **要改**（任务 1.4 加 `Mysql`、`Ingest`） |
| `internal/handler/routes.go` | 路由表 | **不能**，会被覆盖 |
| `internal/handler/*handler.go` | 薄的处理器 | 一般不改 |
| `internal/logic/**` | **业务逻辑，你写代码的地方** | 要写 |
| `internal/svc/service_context.go` | 依赖装配（以后放 model、Redis） | 要改 |
| `internal/types/types.go` | 请求/响应结构体 | **不能**，改 `.api` 再生成 |

规则：改接口 → 改 `.api` → 重新生成；`etc/*.yaml` 已存在时不会被覆盖。

### 2. goctl model 的"三个文件"模式（任务 1.3）

| 文件 | 作用 | 能手改吗 |
|---|---|---|
| `xxx_model_gen.go` | 生成的基础 CRUD 与按唯一键查询 | **不能**，会被覆盖 |
| `xxx_model.go` | **自定义查询放这里**（接口里加方法，在 `customXxxModel` 上实现） | 能，重新生成不会覆盖 |
| `vars.go` | 公共变量，如 `ErrNotFound` | 少改 |

这就是"生成部分"和"手写部分"分开的设计，目的是重新生成时不丢你的代码。

### 3. 其他要记住的

- 复合唯一键（如 `(effective_date, series_type, fuel_code)`）会生成按这个键查的方法；但 goctl 不支持**联合主键**，用量表的 model 要手写（见 `docs/10-pitfalls.md`）。
- upsert 用完整写法：`INSERT … AS new ON DUPLICATE KEY UPDATE col = new.col`（MySQL 8.0.19+）。`VALUES(col)` 已弃用。
- `ON DUPLICATE KEY UPDATE` 的影响行数：插入记 1、真的更新记 2、值没变记 0，所以**不能**用它区分"插了几行、更新了几行"（`R3` 靠内存比较）。
- `ServiceContext` 是依赖装配点，不要用全局变量。

### 4. 通用工具链知识

- `go install pkg@版本` 装到 `$(go env GOPATH)/bin`，不一定在 PATH 里。
- 交互式 shell 读 `~/.zshrc`；Makefile 里的 `/bin/sh`、自动化工具里的 shell 通常不读。
- `go mod tidy` 按代码里的 import 补依赖，生成代码后、新加 import 后都要跑。
- `cp -Rn` 只跳过同名文件，不会合并内容。
- macOS 自带 make 是 3.81。
- 默认二进制名取 module 路径最后一段。

---

## 四、协作规则（从这些事里总结）

1. **代码由 agent 写，你负责读懂。** 目标是理解它做了什么、遇到了什么问题，以后能在工作中做新项目、接手旧项目。所以每个任务都要求 agent 给"任务报告"（见第六节），你按清单读 diff、能解释每个文件和函数，才算这个任务做完。
2. **每次新环境先确认事实**：`git rev-parse --show-toplevel`、`go version`、`goctl --version`、`which make`。
3. **命令参数以 `--help` 为准**；版本固定（`goctl@v1.11.0`）。
4. **未验证的东西要说清楚**：model 代码目前只通过了 `build` 和 `vet`，没对真实 MySQL 跑过。
5. **一条规则只写一处**，其他地方引用编号。

---

## 五、下一步（任务 1.3 剩余）

- [ ] 读懂 model 代码里的每个自定义方法（把 `git diff` 或文件贴给 Claude 逐行讲解，并核对 `R3` 与 `docs/06`）
- [ ] 起 MySQL（`make up`），对真实表跑一次 upsert，确认 inserted/updated 统计符合 `R3`
- [ ] 提交 model 层（单独一个 commit）
- [ ] 继续任务 1.4：配置结构体

---

## 追加格式

```text
### N. 一句话描述现象
- 现象：
- 原因：
- 归属：我的建议错 / 文档错 / 正常流程 / 环境问题 / 未查明
- 怎么发现、怎么修：
- 学到什么：
```

---

## 六、给 agent 的工作方式（每个任务开头贴给 Codex）

```text
本任务按以下流程做，不要跳步：
1. 先说明：本任务的目标、打算改哪些文件、为什么。等我回复"开始"再动手。
2. 每执行一步，用三行说明：做了什么 / 为什么 / 结果。
3. 遇到报错或意外：先解释原因，再修。并标明归属：代码问题 / 文档问题 / 环境问题 / 正常流程。
4. 不要擅自 commit 或 push，改完先给我看 git diff 的文件清单。
5. 完成后给"任务报告"：
   - 改动文件清单，以及每个文件的作用
   - 关键设计与取舍（为什么这样写，而不是别的写法）
   - 遇到的问题与解决方式
   - 哪些没有验证（没跑、没连真实数据库、没写测试）
   - 我应该学会的 3 个概念
6. 把任务报告里的"问题与学到的"追加到 docs/12-learning-log.md。
```

### 你验收一个任务时检查什么

- [ ] 能说出每个新增/修改文件是做什么的
- [ ] 能说出每个新函数：输入是什么、输出是什么、失败时怎样
- [ ] 知道哪些文件是生成的（不能手改）、哪些是手写的
- [ ] 知道哪些东西**没被验证**
- [ ] 至少运行过一次（`make run` + `curl`，或跑测试）
- [ ] 提交粒度合理（生成物与手写代码分开提交）
