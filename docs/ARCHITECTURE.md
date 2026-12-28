# Timeline 后端目标架构

> **文档状态**：设计基线，持续更新  
> **文档版本**：0.8.1  
> **最近更新**：2026-12-28  
> **需求基线**：[`REQUIREMENTS.md`](REQUIREMENTS.md) 0.39.1  
> **关联文档**：[`DATA_MODEL.md`](DATA_MODEL.md)、[`WORKFLOWS.md`](WORKFLOWS.md)、[`API.md`](API.md)、[`DEPLOYMENT.md`](DEPLOYMENT.md)  
> **用途**：后端分层、依赖边界、数据所有权与架构守卫的权威说明；改造过程细节见仓库根目录 `CODE_QUALITY_REFACTOR_PLAN.md`（过程文档，非长期权威）

## 1. 目标与原则

目标形态是**模块化单体（modular monolith）**：领域边界清晰、依赖方向可静态强制、HTTP/业务/SQL/事务/时间各自归位，同时保持现有 `/api/v1` 契约与权限行为不变。不拆微服务，不引入外部消息队列；跨模块实时事件使用进程内 `platform/eventbus` 信号总线（无业务语义、单实例前提，见 §5），不承担业务编排。

九条原则：

1. **按限界上下文划分模块**，模块内四层：`domain`（纯规则）→ `app`（用例/事务）→ `repo`（SQL）与 `http`（Gin）。
2. **依赖方向单向**：`cmd → app（组合根）→ server/router/modules → transport/platform/shared`；`transport` 不依赖 `cmd`，`modules` 不依赖 `transport`，`shared` 不依赖任何上层。
3. **编译期强制边界**：模块四层是独立 Go 包；另有 `internal/architecture` 静态守卫（import/SQL/时间函数位置、事务原语、遗留符号与 `cmd/server` import 白名单），越界在 CI 失败。
4. **HTTP 只属于 transport**：业务核心（domain/app）不出现 `gin`、`net/http`、`pgx`、`pool.Begin`、`c.JSON`；Gin 只出现在 `*/http` 与 `transport`。
5. **SQL 只属于 repo**：所有 SQL 字符串、Scan、分页查询、`FOR UPDATE`、计数更新只出现在 `*/repo`；跨模块只读的 admin read-model 是显式例外。
6. **事务由 app 编排**：`platform/db.TxManager.WithTx` 是唯一事务入口；跨模块协作复用外层事务；一个事务只取一次 `clock.Now()`。
7. **时间是应用输入**：写库时间、日界、租约、退避截止时间全部由应用生成并作为参数传入；数据库不提供业务时间默认值、不在 SQL 里做时间运算（`schema_migrations.applied_at` 是唯一白名单）。
8. **跨模块只走端口**：消费者在 `app/port.go` 定义窄接口，生产者 app 类型结构化实现，组合根装配；跨模块命令/查询结构体放 `shared/contracts`；禁止跨模块直接查表。
9. **错误领域化、响应统一化**：`platform/apperr` 表达领域错误；`transport/httpx.Respond` 是唯一 HTTP 映射入口；DTO 在 `*/http/view.go`，不把 JSON 形状带进领域。

## 2. 目录结构

```
cmd/server/main.go                  # 进程生命周期：TZ、配置、日志、信号、启动/优雅关闭、migrate 子命令
internal/
├── app/                            # 组合根：唯一允许 import 全部模块的地方
│   ├── app.go / wire.go            # App、依赖装配与迁移后初始化状态日志（Bootstrap）
│   ├── readers.go                  # 跨模块只读查询适配（概览/统计）
│   ├── adapters.go                 # 平台端口适配器（jobs/audit/realtime 等）
│   └── jobs.go                     # 作业处理器与周期任务注册
├── platform/                       # 技术基座（无业务语义；任何层可依赖）
│   ├── clock/ db/ id/ logging/     # 时钟（唯一 time.Now 来源）、连接池/事务/AfterCommit 提交后回调、雪花 ID、日志
│   ├── migrate/                    # 迁移器 v2（支持 no-transaction 指令）
│   ├── storage/ ratelimit/         # 本地附件卷、单实例固定窗口限频
│   ├── apperr/                     # 领域错误 Kind/Error/构造器
│   ├── jobs/ audit/ settings/      # 分别拥有 background_jobs / admin_audit_logs / system_settings
│   ├── websearch/ aiclient/        # 受控联网搜索、OpenAI 兼容模型客户端（出站适配器）
│   ├── eventbus/                   # 进程内按用户事件总线：SSE 实时信号（Kind：notification/dm/group；单实例前提；非阻塞投递、缓冲 16 满/无订阅者即丢弃；每用户并发 ≤3、全局 ≤2000 连接）
│   └── config/
├── shared/                         # 共享内核（无 IO）
│   ├── model/ access/ contracts/   # 跨上下文数据结构、纯授权策略、跨模块发布语言
│   ├── page/ richtext/ chat/       # 游标分页、富文本/Markdown 清洗与链接化、聊天文本公共限制（dm/group 共用）
│   └── format/ view/               # 雪花 ID/北京时间/附件 URL 纯格式化、跨模块响应 DTO
├── transport/
│   ├── httpx/                      # JSON 错误/解码/ID/时间/分页/上下文读取
│   ├── middleware/                 # Ready、Recovery、Security、AccessLog、RequestID
│   └── router/                     # 唯一注册路由的地方：Policy + 声明式路由表
├── server/                         # Gin 引擎、健康检查、前端静态托管（不含业务路由）
├── architecture/                   # 静态架构守卫测试（go/parser 扫描）
├── testkit/                        # 集成测试脚手架：隔离 schema + 组合根服务 + Cookie/CSRF 客户端
└── modules/
    ├── auth/     # 账号、会话、角色/超管、注册引导、CSRF
    ├── content/  # 帖子、草稿、版本、发布、时间线、标签、搜索
    ├── social/   # 关注/申请、点赞、评论、转发
    ├── notice/   # 通知、提及
    ├── dm/       # 1:1 私信会话、消息、已读、撤回（管理后台不可见）
    ├── group/    # 群聊：群、成员（两级角色）、消息、已读/隐藏游标、解散只读（管理后台不可见）
    ├── realtime/ # SSE 实时推送通道（GET /api/v1/events）：特例，仅 app+http 两层——纯传输通道，无 SQL、无状态机，故无 domain/repo
    ├── media/    # 附件、个人网盘文件夹/文件、衍生文件、配额与清理
    ├── ai/       # 预设、AI 身份/行为、记忆、运行时
    ├── agent/    # 调度、决策、动作、调用记录、AI 管理接口
    └── admin/    # 审核/概览/任务/审计查询（编排型上下文，无自有实体）
```

**进程生命周期与 SSE 关闭**：`cmd/server` 启动完整 handler 后调用 `App.Start(ctx)` 布防退出信号监听；ctx 取消（SIGTERM/SIGINT）时先 `eventbus.Broker.Close()` 断开全部 SSE 订阅，再由 main 执行 `http.Server.Shutdown`，长连接不会拖满优雅关闭窗口；关闭回调经 `sync.Once` 幂等（与 `App.Close()` 共用同一入口）。

各层只做/绝不做：

| 位置 | 只做 | 绝不做 |
| --- | --- | --- |
| `platform/*` | 通用技术能力（时钟、DB、事务、ID、日志、存储、限流、配置、迁移、事件总线、外部客户端） | 业务规则、HTTP 路由 |
| `shared/*` | 共享类型、纯策略、contracts、游标、富文本纯函数 | SQL、IO、Gin、依赖 modules |
| `modules/*/domain` | 实体不变式、状态机、纯校验与策略 | SQL、IO、Gin、依赖其它模块 |
| `modules/*/app` | 用例编排、事务边界、时钟取时、端口调用、审计/通知/入队协作 | SQL、Gin、`net/http`、`pgx` |
| `modules/*/repo` | 唯一 SQL 层：查询、Scan、`FOR UPDATE`、批量载入 | 业务规则、HTTP、取时钟（`now` 由 app 传入） |
| `modules/*/http` | Gin handler、参数解析、错误映射、DTO 组装、本域中间件 | SQL、`pgx`、`pool.Begin` |
| `transport/router` | 路由表、策略组、路径/方法注册 | 业务逻辑、SQL |
| `server` | Gin 引擎、全局中间件、健康检查、前端托管 | 业务路由、服务构造 |
| `app` | 构造全部依赖、装配端口、注册作业 | 业务规则、SQL |

`modules/realtime` 是模块四层划分的唯一特例：它是纯传输通道（SSE 信号分发），没有实体、状态机与任何 SQL，因此不设 `domain`/`repo` 层，仅保留 `app`（包装 `platform/eventbus` 的 Broker，把每用户/全局连接超限错误映射为领域 `unavailable`）与 `http`（SSE 协议：`text/event-stream`、`Cache-Control: no-cache`、`X-Accel-Buffering: no`、首行 `retry: 3000`、每 25 秒 `: ping` 心跳、`event:`/`data:` 帧、雪花 ID 字符串化）。

## 3. 依赖方向与允许 import

```
cmd/server ──▶ internal/app
                 ├─▶ internal/server ──▶ transport/middleware
                 ├─▶ internal/transport/router ──▶ modules/*/http ──▶ modules/*/app ──▶ modules/*/repo
                 ├─▶ modules/*/app ──▶ modules/*/repo
                 ├─▶ platform/*
                 └─▶ shared/*
```

- `server` 不 import `modules/*` 与 `transport/router`；`router` 不 import `modules/*` 的 app/repo/domain（只依赖各模块 `http` 的 Handler）。
- `shared`、`platform` 不 import `modules/*`、`transport/*`、`server`。
- 模块之间互不 import；跨模块协作只能通过 `app/port.go` 端口 + `shared/contracts` 类型。
- `cmd/server` 只 import `internal/app`、`internal/platform/{config,db,id,logging,migrate,storage}`、`internal/server` 与标准库/第三方（含 `time/tzdata`）；不 import `modules/*`、`transport/router` 或其它平台业务包（组合根负责其余装配），该白名单由架构守卫规则 9 断言。

## 4. 数据所有权

| 所有者 | 表 |
| --- | --- |
| `modules/auth` | `"user".users`、`"user".auth_sessions` |
| `modules/content` | `posts`、`post_drafts`、`post_versions`、`post_version_attachments`、`post_draft_attachments`、`tags`、`post_tags`、`post_search` |
| `modules/social` | `follows`、`follow_requests`、`likes`、`comments`、`reposts`、`bookmarks`、`bookmark_folders` |
| `modules/notice` | `notifications`、`mentions` |
| `modules/dm` | `dm_conversations`、`dm_messages` |
| `modules/group` | `group_conversations`、`group_members`、`group_messages` |
| `modules/media` | `attachments`、`attachment_derivatives`、`attachment_usage`、`drive_folders`、`drive_files` |
| `modules/ai` | `model_providers`、`ai_profiles`、`ai_model_settings`、`ai_behavior_settings`、`ai_memories`、`ai_memory_sources` |
| `modules/agent` | `ai_tasks`、`ai_task_memory_refs`、`ai_call_logs`、`ai_action_counters` |
| `modules/admin` | 无自有实体；只读 read-model 跨表 JOIN/聚合，不写任何表 |
| `modules/realtime` | 无自有实体：进程内事件总线与 SSE 通道，不读写任何表 |
| `platform/jobs` | `background_jobs` |
| `platform/audit` | `admin_audit_logs` |
| `platform/settings` | `system_settings` |
| `platform/migrate` | `schema_migrations` |

规则：一张表只有一个写所有者；其它模块需要读写时通过所有者 app 的端口。`media` 更新头像与主页横幅、`admin` 停用/重置密码等 `users` 写操作都经 `auth/app` 端口完成。`users.avatar_attachment_id` 与 `users.banner_attachment_id`（`0024`，横幅经 `UserWriter.SetBanner` 双写，移除由 auth 自身用例清空）由 auth 拥有、media 通过端口双写；历史头像的旧数据由迁移 `0016_review_fixes` 一次性回填，用于替代附件清理里拼 URL 的跨表条件。`users.dm_policy`（`0021`）由 auth 拥有并读写；`dm` 模块通过 `auth` 的 `UserReader` 读取策略与账号状态、通过 `social` 的 `RelationReader` 读取关注关系，`dm` 不向其它模块暴露能力（私信不进通知中心、管理后台不可见）。

个人网盘仍归 `media`，不新增 `modules/drive`，避免复制上传、存储、配额与衍生文件链路。`drive_folders`/`drive_files` 只由 media repo 读写；content 不直接查询这两张表。文章附件关联的事实来源仍是 content 拥有的 `post_draft_attachments`/`post_version_attachments`，media 通过自身 `ContentPort` 获取批量引用与当前可见性判断；`attachments.post_id` 仅为兼容字段，不得继续作为授权、清理或后台关联筛选依据。文章可见性降级/删除与撤销网盘公开、公开设置与全部引用复核、精确解除单篇关联都在 app 编排的同一外层事务内协作，不跨模块写 SQL。

## 5. 端口与 contracts

- 外部 Agent MCP 传输（`internal/transport/mcpserver`）：在根路径 `/mcp` 提供 Streamable HTTP（无状态、JSON 响应），组合根经 `mcpserver.Mount` 显式挂载，不进入 `transport/router` 路由表与 Session/CSRF 中间件。该包只依赖 `shared/contracts` 的窄端口（`ExternalActions`、`AgentCredentialAuthenticator`、`AIAgentDirectory`）与 `platform/ratelimit`，不 import 任何 `modules/*`；身份只来自 Bearer 凭证，业务门槛全部在 `agent` 模块的外部动作用例中执行。`/mcp` 前缀在 `internal/server` 的 `isAPIRequest` 中按接口处理，避免落入 SPA 回退。迁移 `0029_external_agent_mcp` 增加 `ai_profiles.agent_mode`、`ai_tasks` 外部动作列与 `ai_agent_credentials` 表。


- 消费者在 `modules/<x>/app/port.go` 定义窄接口（如 `content/app` 的 `PostReader`、`social/app` 的 `Notifier`、`auth/app` 的 `UserWriter`）；生产者由组合根传入，不反向 import。
- 跨模块命令/查询/结果结构放 `shared/contracts`（如 `ActorPostInput`、`CommentInput`、`NotificationInput`、`AuditEntry`、`JobEnqueue`、`SystemSettings`）；跨模块读取端口同样内嵌在发布接口里（如 `SocialService` 内嵌 `RelationReader` 与 `BookmarkReader`，content 经后者读取收藏 refs、social 持有收藏表）。群聊批次（`0025`）新增 `contracts/group.go`：`GroupAITrigger`（group→agent，群消息 @提及 成员 AI，事务提交后调用）、`GroupReader`（agent 侧读取 AI 的有效群成员资格/群快照/活跃群 ID 列表）、`GroupMessageWriter.WriteFromAI`（AI 群发言写入）；行为开关经 `contracts.BehaviorSettings.AllowGroupMessage` 传递；聊天文本公共限制（2000 字/64KiB/2 分钟撤回窗/预览截断）抽为 `internal/shared/chat` 纯函数，dm 与 group domain 共同引用。
- 网盘协作沿用窄端口：`media/app.ContentPort` 增加按附件集合读取草稿/版本引用、按访问者与当前文章状态判断附件可读性、检查非公开/删除引用及精确解除等能力，由 content app 实现；`contracts.MediaService` 对 content 提供归属/用途/公开冲突校验与文章降级后的批量撤销公开。批量清理通过端口取回全部有效引用，不直接 JOIN content 表；管理后台附件关联只读投影同步改为基于草稿/版本关联。
- 平台端口同样以接口注入：`platform/jobs.Runner`（入队/领取）、`platform/audit.Writer`、`platform/settings.Reader/Writer`、`platform/clock.Clock`；`shared/contracts.RealtimePublisher`（`PublishNotification(recipientID)` / `PublishDM(userID, conversationID)` / `PublishGroup(userID, groupID)`）由组合根以 `realtimeAdapter` 适配 `platform/eventbus` 注入，notice、dm 与 group 模块 app 消费（模式同 audit/jobs 适配器）。
- 实时推送链路（发布-订阅）：notice `CreateNotification`（实际写入且接收者为活跃人类时发布，幂等跳过不发）、dm `SendMessage`/`RecallMessage`（成功后向会话双方发布，撤回幂等重放不发）与 group 的发送/撤回/成员变更/解散（成功后向全部有效成员发布）在用例中经 `db.AfterCommit` 注册回调，事务提交成功后调用 `RealtimePublisher` 把 `{Kind, ConversationID}` 信号（`group` 事件的 `ConversationID` 字段携带群 ID）投递到 `platform/eventbus`，由 `modules/realtime/http` 的 `GET /api/v1/events` SSE 订阅消费；回滚或提交失败不发布。事件总线是信号语义（缓冲满/无订阅者即丢弃），客户端保留轮询兜底。
- **单实例边界**：`platform/eventbus` 的订阅与投递都在进程内存中，不跨实例广播——SSE 实时推送不支持多实例负载均衡部署。未来水平扩展时替换 Broker 实现（如 PostgreSQL `LISTEN/NOTIFY` 或 Redis pub/sub），`RealtimePublisher` 消费端口与 SSE 协议不变。
- 模块间**禁止**直接 `SELECT/UPDATE` 对方表；`admin/repo/read_model.go` 是只读例外，且可见性/权限条件由 app 传入。

## 6. 事务、错误与时间规范

**事务**

- 唯一入口：`platform/db.TxManager.WithTx(ctx, fn)`；ctx 内传播事务，嵌套调用合并为外层事务。
- 提交后回调：`db.AfterCommit(ctx, fn)` 在事务内注册回调，Commit 成功后按注册顺序执行（嵌套事务共享同一队列）；回滚或提交失败不执行，无事务时立即执行。回调 ctx 不随请求取消，契约是「不得阻塞、不得 panic」，用于「写库成功后对外发布事件」（如 notice/dm 的实时信号）。
- app 用例是事务边界：注册初始化、发帖（帖子+草稿+版本+附件+标签+搜索+通知+作业）、评论/点赞（事件+计数+通知）、用户停用、AI 动作、管理员授权等。
- handler/http 不出现 `pool.Begin/Commit/Rollback`；repo 通过 `db.ExecutorFrom(ctx, pool)` 自动复用当前事务或连接池。

**错误**

- `platform/apperr`：`Kind`（NotFound/Forbidden/Unauthenticated/Invalid/Validation/Conflict/Suspended/RateLimited/Unavailable）+ `Code/Message/Details/RetryAfter`。
- `transport/httpx.Respond` 是唯一 HTTP 映射入口；handler/中间件共用；未知错误 → 500 并记录日志。
- ERROR 级别日志自动附加完整调用栈：`platform/logging` 在最外层 handler 统一包装（跳过 slog/logging 内部帧，首帧为业务调用点），text 格式在记录行后缩进多行输出、json 格式为带 `\n` 转义的 `stack` 字符串字段；WARN/INFO 与访问日志不附加，调用方显式传入 stack（panic 恢复、作业 panic）时原样保留、不重复采集。HTTP 请求处理 panic 由 `transport/middleware.Recovery`（全局中间件最外层，替换 `gin.Recovery`）用 slog 记录完整栈（`debug.Stack()`，含 goroutine 头）并返回统一 500 `internal_error`，响应已写出不覆盖，客户端断开按 WARN 记录摘要且不打印栈；后台作业/周期任务 panic 同样记录完整栈。
- 错误码、状态码、JSON 字段保持 `docs/API.md` 契约不变；公开用户 DTO 不含 `is_super_admin`。
- 独立 IP 访问日志（数据库）：表 `timeline.access_logs` 由 `platform/accesslog` 独占写入与逻辑清理；`internal/app.NewAccessLogStore` 在组合根创建进程唯一实例（`cmd/server` 不直接依赖该平台包），同时注入 bootstrap/full 两个 `server.New`（作为 `middleware.AccessSink`）与周期任务。`transport/middleware.AccessLog` 在请求完成后写应用日志并通过 `Store.Write` 非阻塞入队（`accesslog.Entry`：ip/method/path/status/latency_ms/user_id/request_id/at）；后台协程按「满 100 条或 1 秒」批量 `CopyFrom` 写入，队列（4096）满或数据库不可用时丢弃并计入 `Dropped()`，写入失败限频告警（每分钟最多一条），绝不阻塞请求；`Store.Close` 排空队列并冲刷缓冲，`main` 在关闭连接池之前调用。`internal/app/jobs.go` 注册周期任务 `access_log_cleanup`（每 1 小时，首次在启动 1 小时后运行），调用 `Store.CleanupExpired(ctx, now)` 分批把 `created_at < now-30天` 的未清理行置 `is_deleted=TRUE`（只逻辑删除，不物理 DELETE）。`AccessLog` 仅记录页面（HTML 文档）、`/api` 接口与健康检查请求（`/health`、`/healthz`、`/readyz`）：请求路径命中静态资源规则（`/assets/**`、根目录单段非 HTML 静态文件，含缺失/过期静态资源）或处理方调用 `middleware.SkipAccessLog(c)`（`server/frontend.go` 提供非 HTML 的 dist 静态文件时标记）时，`c.Next()` 后直接返回，既不写应用访问日志摘要也不调用 `Store.Write`。管理端列表只读查询由 `modules/admin/repo`（显式只读跨表例外）完成，`NOT is_deleted` 过滤；本包是 `TestSQLLocation` 的平台表白名单例外（与 audit/settings 同模式）。

**时间**

- `platform/clock`：`Clock.Now()`、`System()`、`Fake`、`DayStart`（固定 `Asia/Shanghai`），是 `time.Now()` 的唯一来源（例外：平台 ID 雪花时钟、日志按日目录、access log 耗时）。
- 写库时间由 app 取一次 `now` 显式传参；同一事务所有 `created_at/updated_at/published_at/deleted_at/resolved_at/run_at/started_at/finished_at/last_used_at/suspended_at` 使用同一值。
- SQL 不出现 `now()`、`CURRENT_DATE`、`::date`、`interval` 运算；会话过期、作业租约、AI reconcile、清理 cutoff、日统计窗口全部参数化。
- 首次发布：`published_at = COALESCE(published_at, $n)`，保持“不覆盖首次发布时间”。
- 日期列（如 `ai_action_counters.counter_date`）与日界统计用 `clock.DayStart` 生成 `[dayStart, dayEnd)`；`TZ=UTC` 下测试也应通过。
- `timeline.schema_migrations.applied_at` 保留 `DEFAULT now()`，是数据库时间函数唯一白名单。

## 7. 路由策略组

路由由 `transport/router` 的**声明式路由表**统一注册，每条路由只声明 `Method/Path/Policy/Handler`，中间件链由 Policy 决定：

| Policy | 链（外→内） | 适用 |
| --- | --- | --- |
| `Public` | `Ready` | `/healthz`、`/readyz`、`GET /auth/config` 等无需身份的入口 |
| `Optional` | `Ready → ResolveSession` | 仅 `GET /auth/csrf`（登录/注册前签发双提交 CSRF；游客可读） |
| `Login` | `… → RequireLogin` | 全部业务只读（未登录什么都看不到，统一 401）：`/auth/me`、`/me/*`、通知、关注申请、关注时间线、SSE 事件流（`GET /api/v1/events`），以及时间线、搜索、标签、帖子与历史、评论、个人主页、关注/粉丝、公开网盘、附件与衍生文件 |
| `HumanWrite` | `… → RequireLogin → RequireCSRF` | 业务写 POST |
| `AdminRead` | `… → RequireLogin → RequireAdmin` | 管理后台 GET |
| `AdminWrite` | `AdminRead → RequireCSRF` | 普通管理 POST |
| `SuperAdminWrite` | `AdminWrite → RequireSuperAdmin` | `grant-admin` / `revoke-admin`（CSRF 在超管校验之前，保持现有错误语义） |
| `GuestWrite` | `Ready → GuestCSRF` | `POST /auth/register`、`POST /auth/login` |

`ResolveSession` 每请求最多查一次会话并把 `model.Viewer`/`model.Session` 放入上下文；`RequireLogin/Admin/SuperAdmin` 只读上下文不查库。路由表是纯数据，`routes_test.go` 无数据库断言总数、Method+Path 唯一、非 GET 必须写策略、`/admin` 必须是 Admin/SuperAdmin 策略等。当前基线为 163 条（GET 62 / POST 101），策略计数为 Public 1（`/auth/config`）、Optional 1（`/auth/csrf`）、GuestWrite 2（登录/注册）、Login 40、HumanWrite 63、AdminRead 20（新增 `GET /admin/access-logs`）、AdminWrite 34、SuperAdminWrite 2，已由 `routes_test.go` 的方法分布、策略计数与「游客仅可访问认证接口」断言核对；未登录访问其余 `/api/v1` 路由一律 401 `unauthenticated`。

## 8. 架构守卫

`internal/architecture/architecture_test.go` 用 `go/parser` 静态扫描目标结构源码（新树、`cmd/`、`internal/server`、`internal/transport/router` 与显式例外的 `internal/testkit`），CI 通过 `go test ./internal/architecture` 执行（`go test ./...` 也会运行）：

| # | 规则 |
| --- | --- |
| 1 | 模块四层 import 限制：`modules/*/domain` 不 import gin/net/http/pgx/database/sql；`app` 不 import gin/net/http/pgx 且字符串字面量不含 SQL 关键字；`repo` 不 import gin/net/http；`http` 不 import pgx/database/sql |
| 2 | 模块互斥：`internal/modules/x/**` 不 import `internal/modules/y`（x≠y） |
| 3 | 依赖方向：`server` 不 import modules/transport-router；`transport/router` 不 import modules；`shared`/`platform` 不 import modules/transport/server |
| 4 | SQL 位置：SQL 关键字只允许 `modules/*/repo/**`、`platform/{jobs,audit,settings,migrate,accesslog}/**` 与 `internal/testkit/**`（`accesslog` 独占 `access_logs` 表写入/清理，与 audit/settings 同模式；新增例外必须在此登记并说明理由） |
| 5 | Gin 位置：`gin.Context` 只允许 `modules/*/http/**`、`transport/**`、`server` |
| 6 | 时间位置：`time.Now()` 只允许 `platform/{clock,id,logging}/**` 与 `transport/middleware/accesslog.go`；SQL 时间函数只允许 `platform/migrate/**` |
| 7 | 事务原语：`Begin/Commit/Rollback` 只允许 `platform/{db,migrate,jobs}`（迁移器与作业运行器需要自管理事务；业务层必须走 `db.TxManager.WithTx`） |
| 8 | 遗留符号：`app`/`domain`/`repo` 中 `c.JSON`、`internalError(c)`、`access.Querier` 为 0（`http` handler 的 `c.JSON` 是合法的 DTO 输出方式，不在规则范围） |
| 9 | `cmd/server` import 白名单：只允许 `internal/app`、`internal/server`、`platform/{config,db,id,logging,migrate,storage}` 与标准库/第三方；业务服务构造必须在组合根 |

守卫自带覆盖性自检（`TestGuardCoversNewTree` 断言新树、`cmd/` 与 `internal/testkit` 的文件数均非零，避免扫描不到文件时“假通过”）。旧 `internal/` 顶层业务包已全部从仓库删除，守卫不再维护旧包白名单；需要对照历史实现时用 `git show b6fed97:<path>`。

## 9. 迁移状态

- 迁移文件按文件名追加执行，记录于 `timeline.schema_migrations`；当前仓库包含 `0001`–`0028`，其中 `0026_drive_files`、`0027_registration_review`、`0028_access_logs` 已在隔离测试 schema 成功执行；部署实例是否已应用以实际执行记录为准。
- SSE 实时推送（`platform/eventbus` + `modules/realtime`）为进程内存结构与 SSE 通道，不涉及任何表结构变更，本轮无新增迁移（`0001`–`0024` 不变）。
- 迁移器 v2（`platform/migrate`）支持首行 `-- timeline:no-transaction`：该文件语句不包事务，用于 `CREATE INDEX CONCURRENTLY`；此类迁移必须幂等（`IF NOT EXISTS`），失败后按顺序人工核对重跑，迁移器不自动回滚。`CONCURRENTLY` 失败留下的 INVALID 索引处置见 `DEPLOYMENT.md` 第 6 章。
- `0011_drop_time_defaults`：移除 43 个业务时间列的 `DEFAULT now()`，`schema_migrations.applied_at` 为唯一白名单；必须在应用侧“所有写路径显式传时间”上线后执行。
- `0012_add_avatar_attachment_id`：只加 `users.avatar_attachment_id` 与索引，不回填；回填完成前清理 SQL 不得依赖该列非空。
- `0013_timeline_and_task_indexes`：`reposts_timeline`、`ai_tasks_daily`、`ai_call_logs_retention_id`、`attachments_status_deleted`，no-transaction + `CONCURRENTLY`。
- `0014_search_trgm`：`pg_trgm` 扩展 + `post_search_text_trgm` GIN(`LOWER(plain_text) gin_trgm_ops`)，no-transaction + `CONCURRENTLY`；查询需改写为 `LOWER(plain_text) LIKE '%' || $n || '%'` 才能命中索引，且扩展必须位于连接 `search_path` 内的 schema（生产为 `timeline`）。
- `0015_drop_unused_indexes`：删除未使用索引 `post_search_updated`。
- `0016_review_fixes`（普通事务）：当 `avatar_url` 恰为 `/api/v1/attachments/<id>/content` 时用正则提取 ID，回填 `"user".users.avatar_attachment_id`（仅当列为 `NULL`、可重复执行、不改 `updated_at`/业务时间列），并删除与运行期查询形态不匹配的 `timeline.ai_tasks_daily` 索引；保留 `ai_call_logs_retention_id`。这是“迁移默认不回填业务数据”的评审例外，详见 `DATA_MODEL.md` §4.5。
- `0017_sql_review_indexes`（no-transaction + `CONCURRENTLY`）：SQL 最简原则改造的查询索引批次——关注游标覆盖索引、评论作者/顶层/trigram、附件文件名 trigram/有效附件/清理候选、提及时间窗、`background_jobs` running、`ai_tasks` running/last_success、用户与标签搜索表达式索引、引用帖部分索引、`ai_action_counters` 新列序唯一索引。
- `0018_drop_redundant_indexes`（no-transaction + `CONCURRENTLY`）：删除被 `0017` 覆盖或运行期无查询/与主键等价的索引（`auth_sessions_expiry`、`admin_audit_logs_created`、`users_admin_list`、`post_versions_post`、`posts_quoted`、`ai_tasks_action`、旧 `ai_action_counters_unique`、旧 follows/attachments 被替换索引）；保留 `comments_author`（管理端评论审核按作者过滤时不带 status，新部分索引不能替代）。
- `0019_author_is_ai_and_attachment_usage`（普通事务）：新增 `posts/reposts.author_is_ai` 快照列并回填 `users.is_ai`；新增 `attachment_usage` 配额冗余计数表并从 `attachments` 明细回填。这是“迁移默认不回填业务数据”的评审例外，依据与幂等条件见文件头注释与 `DATA_MODEL.md` §4.5。
- `0020_author_is_ai_indexes`（no-transaction + `CONCURRENTLY`）：作者类型时间线索引（`posts`、`reposts`）。
- `0021_direct_messages`（普通事务）：新增 `"user".users.dm_policy`（默认 `all`，CHECK 兜底）与 `timeline.dm_conversations`、`timeline.dm_messages` 及配套索引；无回填（新列默认值生效，AI 限制由 dm 入口校验）、无 `CONCURRENTLY`。
- `0022_post_pinned`（普通事务）：`posts` 新增 `pinned_at`/`pinned_sort` 与 CHECK 约束；无回填、无新索引（复用 `posts_author_published`）。
- `0023_bookmarks`（普通事务）：新增 `timeline.bookmark_folders`（收藏夹，`deleted_at` 逻辑删除）与 `timeline.bookmarks`（`is_active` 失效 + `folder_id NULL` 默认收藏）及配套部分索引；`(user_id, post_id)` 唯一索引非部分以支撑 upsert 复活；无回填、无 `CONCURRENTLY`。
- `0024_user_banner`（普通事务）：`"user".users` 新增 `banner_url`/`banner_attachment_id`，`attachments_purpose_check` 重建为含 `banner`；无回填、不建 `banner_attachment_id` 索引。
- `0025_group_chat`（普通事务）：新增 `timeline.group_conversations`（owner/`status` CHECK `active|dissolved`/`last_message_id`）、`timeline.group_members`（两级角色 CHECK、成员级 `last_read_message_id`/`hidden_message_id` 游标、`left_at` 逻辑删除；UNIQUE`(group_id, user_id)` + 两个 `left_at IS NULL` 部分索引）与 `timeline.group_messages`（`richtext` 固定格式、`published|recalled` CHECK、`(group_id, id DESC)` 索引）；`ai_behavior_settings` 加 `allow_group_message`（默认 FALSE）；`ai_tasks` 的 `trigger_type` CHECK 扩展 `group_mention`/`group_schedule`、`action_type` CHECK 扩展 `group_message`（DROP+ADD 同名约束）。无外键、无业务时间默认值、无物理删除、无回填。
- `0026_drive_files`（普通事务）：新增 `timeline.drive_folders` 与 `timeline.drive_files` 及约束/索引；系统目录 `(owner_id, system_key='post')` 唯一，文件默认私密、根目录 `folder_id NULL`；按评审约定只回填有效且仍被草稿/版本引用的 `post` 附件到上传者默认文章目录，统一私密、幂等、固定迁移初始时间，不改既有业务时间，不回填头像/横幅/无引用临时附件；无外键、无物理删除、无业务时间默认值。
- `0028_access_logs`（普通事务）：新增 `timeline.access_logs`（ip/method/path/status/latency_ms/user_id/request_id/is_deleted/created_at，status 与 latency_ms CHECK；无外键、无时间默认值）及 `active_id`/`ip`/`user`/`retention` 四个部分索引；管理端只读查询与周期任务逻辑清理共用。
- **执行顺序**：先切换迁移器 v2（支持 no-transaction），再应用 `0013`/`0014`；旧的事务式迁移器执行 `CREATE INDEX CONCURRENTLY` 会失败。单个升级窗口内按文件名顺序执行；当前仓库迁移至 `0026`，失败时按 `DEPLOYMENT.md` 第 6、9 章人工核对。

## 10. 当前改造进度（refactor 分支）

- 目标架构已全部落地并接管运行路径：`cmd/server`（进程生命周期）→ `internal/app`（组合根）→ `transport/router`（声明式路由）→ `modules/*` 十域四层（外加 `realtime` 仅 app+http 的实时推送特例）；`platform/*`、`shared/*`（model/access/contracts/page/richtext/chat/format/view）、`transport/{httpx,middleware}`、slim `internal/server`、`internal/testkit` 集成测试脚手架、迁移器 v2 与架构守卫均已完成。旧 `internal/*` 业务包已从仓库删除，集成测试迁移到 testkit + `internal/server`/模块 `http` harness。
- 迁移：`0001`–`0026` 已追加（`0016` 头像回填与不匹配索引清理；`0017`–`0020` 为 SQL 最简原则改造的查询索引、冗余计数表与作者类型快照列；`0021` 为私信会话/消息与 `users.dm_policy`；`0022`–`0024` 为置顶列、收藏两表与用户横幅列；`0025` 为群聊三表与 AI 群聊开关/任务枚举扩展；`0026` 为网盘两表与存量文章附件私密回填）；新树 SQL 不再使用 `now()`/`CURRENT_DATE`/`::date`/`interval` 等数据库时间权威。
- 新增 SSE 实时推送（2026-10-23）：`platform/db.AfterCommit` 提交后回调、`platform/eventbus` 进程内按用户事件总线、`shared/contracts.RealtimePublisher` 端口与 `modules/realtime`（仅 app+http）承载 Login 策略的 `GET /api/v1/events`；notice/dm 在事务提交后发布实时信号，前端保留轮询兜底；单实例前提（不支持多实例负载均衡 SSE，扩展路径为替换 Broker 实现），无新增迁移。
- 架构守卫：`go test ./internal/architecture` 全绿；扫描范围含新树、`cmd/`、`internal/server` 与 `internal/testkit` 显式例外，新增 `cmd/server` import 白名单、事务原语与遗留符号规则（详见第 8 章）。
- 本次行为修复（审查问题）：AI 候选范围/目标作者二次授权、任务失败自动重试与 reconcile、记忆沉淀合法值与来源失效复核、`model_override`、联网搜索有限工具轮次、`global_public` 候选与评论/回复开关语义、停机二次校验与暂停范围、发帖限频兜底、搜索 trigram 查询形态、附件/引帖校验事务化、附件清理两步端口流程与头像兜底、作业 Reactivate/人工重试 500/GetJob 404、bootstrap `/api` 503、路由注册竞态、审计单写、资料统计口径、登录标识索引写法、架构守卫扩展与 `0016` 迁移。
- 个人网盘（2026-11-10）已落地：现有 media 内增加 `drive_folders`/`drive_files` 目录与文件元数据、默认文章目录和公开控制，多文章附件鉴权/清理/后台关联投影已切换到 content 的草稿与版本关联；前端 `/drive`、`/users/:username/drive` 与文章网盘选择器已实现，`TestDriveIntegration` 覆盖上传自动入库、公开冲突、文章降级撤销公开、跨用户隔离、网盘删除保留引用与精确解除。路由基线 163 条、单元/集成测试与前端构建均已通过；完整 P0 人工验收仍待执行。
- 待完成：SQL/索引性能验证（`EXPLAIN`、对账任务）；完整 P0/SEC 人工验收与部署机复演（`docs/ACCEPTANCE.md`、`docs/DEPLOYMENT.md`）。

## 11. 架构不变式（DoD 摘录）

1. `*gin.Context` 只出现在 `modules/*/http/**`、`transport/**`、`server`；业务包为 0。
2. SQL 关键字只出现在 `modules/*/repo/**`、`platform/{jobs,audit,settings,migrate}/**` 与显式登记的测试基础设施 `internal/testkit/**`；其余 Go 源码为 0。
3. `c.JSON`、`internalError(c)`、`access.Querier` 在 app/domain/repo 中为 0（`http` handler 的 `c.JSON` 是合法 DTO 输出方式）。
4. `pool.Begin/Commit/Rollback` 只在 `platform/{db,migrate,jobs}`（迁移器与作业运行器自管理事务）；handler 与业务层为 0。
5. `time.Now()` 只在 `platform/{clock,id,logging}` 与 access log；SQL 中 `now()/CURRENT_DATE/::date/interval` 除迁移器白名单为 0。
6. `modules/x` 不 import `modules/y`；`shared`/`platform` 不 import 上层。
7. 路由快照与 `docs/API.md` 的 method/path/状态码/错误码/JSON 字段保持契约不变；策略矩阵由无数据库单测断言。
8. 时间不变量：会话过期、作业租约、AI reconcile、日统计全部使用应用时钟；`information_schema` 无业务 `now()` 默认值；`TZ=UTC` 测试通过。

## 12. 变更记录

| 日期 | 版本 | 变更内容 |
| --- | --- | --- |
| 2026-12-28 | 0.8.1 | 需求基线更新至 0.39.1：访问日志仅记录页面、`/api` 接口与健康检查——`transport/middleware.AccessLog` 对 `/assets/**` 与根目录非 HTML 静态文件跳过（缺失/过期静态资源同样不记录），`server/frontend.go` 在提供非 HTML 静态文件时调用 `middleware.SkipAccessLog` 标记跳过应用访问日志与独立 IP 访问日志；页面、`/api` 接口、健康检查与未登录请求保持记录；架构结构不变。 |
| 2026-12-21 | 0.8.0 | §5 新增外部 Agent MCP 传输说明：`internal/transport/mcpserver` 根路径 `/mcp` 挂载、窄端口依赖、迁移 `0029`。 |
| 2026-12-20 | 0.7.3 | 需求基线更新至 0.37.0：IP 访问日志由文件改为数据库存储——新增 `platform/accesslog`（独占 `timeline.access_logs` 写入、批量 CopyFrom、有界队列、逻辑清理）、`app.NewAccessLogStore` 组合根工厂与周期任务 `access_log_cleanup`（每小时，30 天前记录 `is_deleted=TRUE`，不物理 DELETE）；§6 错误规范日志条目改为数据库方案，§8 规则 4 登记 `platform/accesslog` 白名单；§7 路由基线更新为 163 条（GET 62 / AdminRead 20，新增 `GET /admin/access-logs`）；§9 补 `0028_access_logs`。 |
| 2026-12-20 | 0.7.2 | 需求基线更新至 0.36.0：§7 路由策略同步未登录门禁——Optional 仅保留 `GET /auth/csrf`，Login 扩为全部业务只读（时间线、搜索、标签、帖子与历史、评论、主页、关注/粉丝、公开网盘、附件与衍生文件），游客仅可访问 `/auth/config`、`/auth/csrf`、`/auth/login`、`/auth/register`；路由基线 162 条与策略计数更新；§6 补充独立 IP 访问日志（`LOG_FILE` 同级 `access/yyyyMMdd/access.log`，JSON Lines，含 IP，保留 30 天，启动时与每小时自动清理过期目录）。 |
| 2026-10-18 | 0.3.1 | 同步 ERROR 日志调用栈与 panic 恢复：§2 目录结构 `transport/middleware` 补 `Recovery`；§6 错误规范补充 ERROR 日志自动带完整调用栈（text 记录后多行缩进 / json `stack` 字段、首帧为业务调用点、WARN/INFO 与访问日志不附加）、HTTP 请求 panic 由 `transport/middleware.Recovery` 记录完整栈并返回统一 500 `internal_error`（已写出不覆盖、客户端断开按 WARN 无栈）、后台作业/周期任务 panic 记录完整栈；分层、依赖边界与数据所有权不变。 |
| 2026-10-18 | 0.3.0 | SQL 最简原则改造同步：§9 迁移状态更新到 `0001`–`0020` 并说明 `0017`–`0020`（查询索引批次、冗余/无效索引删除、`author_is_ai` 快照列 + 回填、`attachment_usage` 配额冗余表）；§10 进度更新迁移范围；数据所有权与依赖边界不变（新增 `shared/search` 纯函数辅助包；`attachment_usage` 归 media、`author_is_ai` 随所属内容表由 content/social 写）。 |
| 2026-10-18 | 0.2.0 | 重构完成 + 本次行为修复同步：§2 目录按实际结构修正（`app` 无独立 `bootstrap.go`，Bootstrap 在 `app.go`；补 `readers.go`/`adapters.go`、`shared/format`、`shared/view`、`internal/architecture`、`internal/testkit`）；§3 修正 `cmd/server` 实际 import 白名单（`app`、`platform/{config,db,id,logging,migrate,storage}`、`server`）；§8 守卫改为覆盖新树/`cmd/`/`internal/server` 与 `internal/testkit` 例外，新增 import 白名单、事务原语与遗留符号规则，删除“旧包待删除”表述；§9 迁移补 `0016_review_fixes` 并明确 INVALID 索引处置与 `pg_trgm` schema 要求；§10 进度更新为“目标架构完成 + 本次行为修复清单 + 待完成项”。 |
| 2026-10-18 | 0.1.1 | 版本/基线同步（不改变架构结构）：需求基线更新至 `REQUIREMENTS.md` 0.24.1；§10 改造进度更新为当前状态（`internal/app` 组合根与 `transport/router` 已接管运行路径、八域模块四层实现完成、旧包退出运行路径仅剩删除与测试迁移、G6–G8 收尾项）。 |
| 2026-10-18 | 0.1.0 | 首次建立后端目标架构文档：模块化单体与九条原则、目录结构、模块四层职责、依赖方向与允许 import、数据所有权、端口与 contracts、事务/错误/时间规范、路由策略组、架构守卫（`internal/architecture`）、迁移状态（0001–0015，含 no-transaction 与时间默认值移除）与当前改造进度。 |
| 2026-10-19 | 0.4.0 | 需求基线更新至 0.25.0，新增私信模块：§2 目录结构新增 `modules/dm`（会话/消息/已读/撤回，管理后台不可见）；§4 数据所有权新增 `dm_conversations`、`dm_messages` 归 dm，`users.dm_policy` 归 auth（dm 只经 UserReader/RelationReader 读取，不向其它模块暴露能力）；§9 迁移状态补 `0021_direct_messages`（普通事务、无回填）；§10 八域改九域、迁移范围到 0021。 |
| 2026-10-21 | 0.4.2 | 需求基线更新至 0.27.0，新增收藏：§4 数据所有权补 `bookmarks`/`bookmark_folders` 归 social（content 仅经 `BookmarkReader` 读 refs 组装列表，不触收藏表）；§5 端口说明补 `SocialService` 内嵌 `BookmarkReader` 先例；§9 迁移范围 0001–0023 并补 `0022_post_pinned`（上轮置顶未记录）与 `0023_bookmarks` 两条说明。 |
| 2026-10-23 | 0.4.3 | 需求基线更新至 0.30.0，新增个人主页横幅：§4 数据所有权补 `users.banner_attachment_id`（media 经 `UserWriter.SetBanner` 双写、auth 提供 ClearBanner 移除用例）；§9 迁移范围 0001–0024 并补 `0024_user_banner` 说明（users 横幅列 + `attachments_purpose_check` 放宽，清理候选固定 `purpose='post'` 无需清理侧改动）。 |
| 2026-10-23 | 0.5.0 | 需求基线更新至 0.31.0，新增 SSE 实时推送：§1 原则微调（不引入外部消息队列，进程内 eventbus 仅作信号通道）；§2 platform 树补 `eventbus`（进程内按用户事件总线：无业务语义、单实例前提、缓冲满/无订阅者即丢弃、每用户 ≤3/全局 ≤2000 连接）与 `db` 的 `AfterCommit` 注释，模块树新增 `modules/realtime`（仅 app+http 特例：纯传输通道无 SQL 无状态机），并补进程生命周期（`App.Start` 布防退出信号、先断 SSE 再 `http.Server.Shutdown`、`sync.Once` 幂等关闭）；§4 补 realtime 无自有实体；§5 补 notice/dm → AfterCommit → `RealtimePublisher` → eventbus → SSE 订阅的发布-订阅链路与单实例边界（不支持多实例负载均衡，扩展路径替换 Broker：LISTEN/NOTIFY 或 Redis，端口不变）；§6 事务补 AfterCommit 契约；§7 路由基线 133 条（GET 53/POST 80）、Login 补 `/api/v1/events`；§9 注明无新增迁移；§10 进度同步。 |
| 2026-11-10 | 0.7.0 | 需求基线更新至 0.33.0，个人网盘仍归 media：§2/§4 增加 `drive_folders`/`drive_files` 数据所有权；§5 明确 content/media 窄端口、多文章关联鉴权、公开撤销与精确解除事务协作；§7 给出新增 11 条后的目标路由 160 条（待实现核对）；§9/§10 增加实施中的 `0026_drive_files` 与迁移回填边界，不宣称已落地或通过测试。 |
| 2026-11-10 | 0.7.1 | 个人网盘落地状态同步：§7 路由基线 160 条已由测试核对；§9 迁移范围更新为 `0001`–`0026` 并注明测试 schema 已验证；§10 记录后端、前端、清理/鉴权改造与 `TestDriveIntegration` 已落地，完整 P0 人工验收仍未执行。 |
| 2026-10-24 | 0.6.0 | 需求基线更新至 0.32.0，新增群聊模块：§2 模块树新增 `modules/group`（四层，正常特例非 realtime 型）、shared 树补 `chat/`（聊天文本公共限制，dm/group 共用）、eventbus 注释补 Kind `group`；§4 数据所有权补 `group_conversations`/`group_members`/`group_messages` 归 group；§5 补 `contracts/group.go` 三端口（`GroupAITrigger`/`GroupReader`/`GroupMessageWriter`）、`BehaviorSettings.AllowGroupMessage` 与 `RealtimePublisher.PublishGroup`（group 发送/撤回/成员变更/解散经 AfterCommit 向全部有效成员发布）；§7 路由基线 149 条（GET 58/POST 91，群聊 16 条）；§9 迁移范围 `0001`–`0025` 并补 `0025_group_chat` 说明；§10 进度同步（十域四层、迁移到 0025）。 |
