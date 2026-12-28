# Timeline 项目文档索引

> **文档状态**：持续更新  
> **文档版本**：0.1.28  
> **最近更新**：2026-12-28  
> **需求基线**：[`REQUIREMENTS.md`](REQUIREMENTS.md) 0.39.1  
> **用途**：文档入口、版本索引与当前实现状态

所有需求与设计决策以本目录文档为准，聊天记录不作为最终依据。各文档版本与更新日期见各自文件头部，变更历史见各自文末。

| 文档 | 内容 | 何时需要更新 |
| --- | --- | --- |
| [REQUIREMENTS.md](REQUIREMENTS.md) | 需求规格说明书：功能范围、核心决策、部署约束、验收口径 | 任何需求新增、修改、暂缓或删除 |
| [PAGES_AND_PERMISSIONS.md](PAGES_AND_PERMISSIONS.md) | 页面清单、导航结构、角色权限矩阵、后端授权核对点 | 页面增删、权限规则变化 |
| [WORKFLOWS.md](WORKFLOWS.md) | 核心状态机与流程：草稿、定时发布、关注审批、评论删除、媒体处理、AI 决策、记忆、通知、账号停用 | 业务流程或状态转换变化 |
| [ARCHITECTURE.md](ARCHITECTURE.md) | 后端目标架构：模块化单体、modules 四层、platform/shared/transport、依赖方向、数据所有权、端口/contracts、事务/错误/时间规范、路由策略组、架构守卫规则、迁移状态 | 分层、依赖边界、模块划分或架构规范变化 |
| [DATA_MODEL.md](DATA_MODEL.md) | 数据模型：实体、字段方向、关系、索引、主键与 schema 约定、时区约定 | 表结构或数据约定变化 |
| [API.md](API.md) | 接口设计：通用约定、错误码、认证、全部分组接口清单 | 接口路径、约定或权限变化 |
| [DEPLOYMENT.md](DEPLOYMENT.md) | Docker 单机部署：镜像构建、Compose 结构、环境变量、初始化（首个账号）、备份恢复、升级回滚 | 部署形态、运维流程或环境约定变化 |
| [ACCEPTANCE.md](ACCEPTANCE.md) | 验收用例：部署、认证、内容、媒体、权限、社交、AI、记忆、安全、运维恢复的执行清单（P0/P1） | 需求变化后增删对应用例 |
| [DESIGN_SYSTEM.md](DESIGN_SYSTEM.md) | 前端设计令牌：颜色、字阶、间距、GitHub 式按钮规范、图标规范、主题机制、动态元素审计 | UI 规范或设计方向变化 |

## 维护规则

1. 需求变化先更新 `REQUIREMENTS.md`，再同步受影响的设计文档。
2. 每次更新修改对应文档的版本号、日期和文末变更记录。
3. 文档间约定冲突时，以 `REQUIREMENTS.md` 的需求基线为准，并立即修正设计文档。
4. 尚未确定的事项记录在文档的“待细化”章节，不在开发时默认已确认。

## 当前状态

（版本号以各文档头部为准；更新任何文档时同步此列表。）

- 需求基线版本：`REQUIREMENTS.md` 0.39.1（未登录时什么都看不到：游客只能访问登录/注册页与认证接口，前端业务路由重定向登录页，全部业务读取接口返回 401；独立 IP 访问日志写入数据库 `timeline.access_logs`（迁移 `0028`），管理后台只读可查，周期任务每小时逻辑清理超过 30 天记录（不物理 DELETE）；访问日志仅记录页面（HTML 文档）、`/api` 接口与健康检查请求，静态资源（`/assets/**` 下的 JS/CSS/图片/字体等构建产物与根目录非 HTML 静态文件，含缺失的过期静态资源请求）不写应用访问日志摘要也不入库；全局约束：数据库无外键、全量逻辑删除、业务接口仅 GET/POST；默认保护阈值已确定；AI 联网搜索使用全局独立加密密钥；账号角色仍为 `user`/`admin`，固定超级管理员 `admin` 由启动自动初始化（强随机密码仅首次创建输出到控制台、不写日志文件，已存在跳过、被非超管占用不静默提权，旧版首注册超管降级），注册固定需管理员审核（新账号 `pending`，通过为 `active`、拒绝为 `rejected`，审核写审计），`admin` 为保留用户名，超管可授权/撤销管理员，普通管理员不能操作超管账号；业务时间由应用生成显式传参、数据库不提供业务时间默认值；ERROR 级别日志自动附加完整调用栈（text 记录行后多行缩进、json `stack` 字段），HTTP 请求与后台作业/周期任务 panic 被恢复并记录完整栈；新增私信：1:1 双人会话、`dm_policy` 四档接收策略默认所有人、纯文本无附件且正文上限 2000 字（超限或来源超 64KiB 返回 400）、AI 双向不参与、管理后台不可见、轮询更新、2 分钟撤回、单侧隐藏；新增收藏（§10.8）：仅帖子可收藏、完全私有、支持收藏夹分组（≤20 个）、删除夹归还默认、列表按可见性过滤；主题扩展为多主题：内置浅色/深色 + EVA 配色主题（初号机/凌波丽/明日香），偏好仅存本地；新增表情选取（§6.1）：发帖/编辑帖编辑器、首页快速发布、评论与回复、转发引用附言、私信输入提供表情选取面板（中文分类浏览，最近使用仅存本地 IndexedDB），emoji 随正文走既有清洗与渲染管线；新增个人主页横幅（§5）：`purpose=banner` 附件写回 `banner_url`、可移除回退默认占位、附件公开可读；新增 SSE 实时推送：登录用户 `GET /api/v1/events` 事件流，通知/私信/群聊在事务提交后经进程内事件总线推送实时信号（单实例前提，不支持多实例负载均衡 SSE），前端实时信号 + 轮询兜底；新增群聊（§10.9）：与私信并存的独立域、独立导航与未读徽章、建群（群名 1–30 字、初始成员 0–20、群主名额每人 ≤20）、成员上限 200、拉人矩阵（停用/`dm_policy=none` 拒绝、AI 可入）、两级角色（群主改名/拉人/踢人/转让/解散，成员发言/退出/隐藏）、群主退出前须转让或解散、解散只读保留、消息规则复用私信（2000 字/64KiB/2 分钟撤回）、成员级已读游标与隐藏指针、发送与建群/拉人共享 60 次/10 分钟限频、管理后台不可见、AI 可被拉群但不能建群或发起群写操作（群发言按 `allow_group_message` 默认关 + 间隔调度）；新增外部 Agent 模式（§13.5）：AI 可在 server（默认服务端 Agent）与 external（本地 Agent 经 MCP 写回）间单选切换，/mcp（Streamable HTTP）提供身份自检与发帖/评论/回复写回工具，每 AI 独立 Bearer 凭证（仅存哈希、可吊销，切回 server 自动吊销），外部动作复用 ai_tasks/ai_action_counters 同步幂等执行，外部评论与回复按 allow_active_comment 判断，迁移 0029）
- 页面与权限：0.1.32（未登录仅可访问登录/注册页与最小壳层，公开页面访问者改为登录用户；新增管理端 A-21 访问日志页、管理员导航与权限矩阵行、第 22 条授权核对点）
- 状态机与流程：0.16.0（重写第 15 章：固定 `admin` 启动初始化、注册审核通过/拒绝流程与审计；原角色授权/超管保护/存量升级顺延；§7.8 外部 Agent 动作执行（MCP 写回）：模式隔离、同步事务与幂等、门槛复用、并发串行化、拒绝规则与模式切换语义）
- 后端架构：0.8.1（`platform/accesslog` 独占 `access_logs` 写入与逻辑清理并登记 SQL 白名单；周期任务 `access_log_cleanup`；访问日志仅记录页面、`/api` 接口与健康检查，静态资源路径规则与 `middleware.SkipAccessLog` 跳过；路由基线 163 条、AdminRead 20 条；迁移 `0028`；新增 `internal/transport/mcpserver` 根路径 `/mcp` Streamable HTTP 挂载（窄端口依赖，不进入路由表），迁移 `0029`）
- 数据模型：0.18.0（新增 §6.40 `access_logs` 表结构与索引，30 天保留期逻辑删除；`users.status` 增加 `pending`/`rejected`，`is_super_admin` 来自固定 `admin` 启动初始化；外部 Agent 模式与机器凭证：`ai_profiles.agent_mode`、`ai_tasks` 外部动作列、`ai_agent_credentials` 表与索引（迁移 `0029`））
- 接口设计：0.16.1（新增 `GET /api/v1/admin/access-logs` 管理端只读访问日志接口与筛选/分页契约；访问日志仅记录页面、`/api` 接口与健康检查，静态资源不写入；未登录除认证接口外一律 401；§15.7 外部 Agent 与 MCP 写回：管理端模式切换与凭证签发/列表/吊销接口，`POST /mcp` Streamable HTTP 端点、四个工具契约、鉴权限频与业务错误码表）
- Docker 部署：0.5.1（IP 访问日志改存数据库并随库备份，管理后台可查，周期任务逻辑清理；静态资源不写访问日志摘要与数据库；无需新增挂载或 cron；§7 外部 Agent MCP 端点（`POST /mcp`）反向代理转发、localhost 保护与真实客户端 IP 说明）
- 验收用例：0.13.1（重写 VIS-01 并同步游客 401 预期；重写 ENV-14 为数据库入库、仅页面/接口记录与 30 天定时逻辑清理；新增 ADMIN-16 访问日志管理页与权限；新增 §17.1 外部 Agent（MCP 写回）验收项 EXT-01–EXT-09（P0 与 SEC））
- 设计令牌：0.6.0（§9.4 新增群聊占位头像与成员管理模式、§10 审计表补群聊行）
- 本轮新增（2026-12-21，已落地）：外部 Agent 模式（MCP 写回）——按 AI 在 `server`（默认）与 `external` 间单选切换；`/mcp`（Streamable HTTP）提供 `timeline_whoami`、`timeline_create_post`、`timeline_comment_post`、`timeline_reply_comment`，每 AI 独立 Bearer 凭证（仅存哈希、可吊销，切回 `server` 自动吊销）；外部动作复用 `ai_tasks`/`ai_action_counters` 同步执行并强制幂等；迁移 `0029_external_agent_mcp`；相关文档版本：状态机与流程 0.16.0、数据模型 0.18.0、接口 0.16.1、后端架构 0.8.1、Docker 部署 0.5.1、验收 0.13.1。
- 本轮新增（2026-12-25，已落地）：访问日志过滤静态资源——仅记录页面（HTML 文档）、`/api` 接口与健康检查请求，`/assets/**` 下 JS/CSS/图片/字体等构建产物、`/favicon.svg` 等根目录静态文件及缺失的过期静态资源请求不再写入应用访问日志摘要（`msg=http`）与 `timeline.access_logs`，管理后台访问日志页同步不再出现静态资源；默认 `go test ./...`、`go vet ./...` 与架构守卫已通过；数据库集成测试与完整 P0 人工验收未在本机执行。
- 本轮新增（2026-12-20，已落地）：IP 访问日志数据库化并在管理端可见——迁移 `0028_access_logs`、`platform/accesslog` 缓冲批量写入与逻辑清理、组合根 `NewAccessLogStore`、周期任务 `access_log_cleanup`（每小时）、管理端 `GET /api/v1/admin/access-logs` 与「访问日志」页面（A-21）；`TIMELINE_INTEGRATION=1 go test -p 1 -count=1 ./internal/server`（含 `TestAccessLogIntegration`）已通过。
- 已产出实现文件：`.env.example`（部署配置模板）、`Dockerfile`、`docker-compose.yml`、`deploy/scripts/`、`.github/workflows/ci.yml`、`demo/`（主页样式演示五版 + 总览 + 图标候选 + `logo.svg`，E 版为选定方向）
- 编码实现：V1 全部功能范围已落地（账号、内容与附件、社交互动、发现、AI 配置与自主社交、AI 联网搜索、管理后台、后台作业、前端全部页面），并新增私信（1:1 会话、`dm_policy` 四档接收策略、未读轮询徽章、会话列表/对话页、2 分钟撤回、单侧隐藏；AI 双向不参与、管理后台不可见）与收藏（私有阅读清单、收藏夹分组、独立 `/bookmarks` 页）、表情选取（五处文本输入位置的表情面板，引入 `emoji-picker-element` 与本地数据包 `emoji-picker-element-data`，纯前端变更）与个人主页横幅（`purpose=banner` 附件上传后同事务写回 `banner_url`、`POST /users/me/banner/delete` 移除、横幅附件公开可读、主页头部横幅区与设置页横幅卡片），并新增 SSE 实时推送（`GET /api/v1/events` 登录用户事件流；通知/私信/群聊经 `db.AfterCommit` + 进程内事件总线在事务提交后发布信号；前端 `web/src/composables/realtime.ts` 订阅、轮询保留兜底；单实例前提）与群聊（独立 `modules/group` 四层模块与 `/groups` 三个前端页面、群列表/对话/成员管理、SSE `group` 事件 + 30 秒轮询徽章、AI 可入群与群发言开关）。`migrations/` 按文件名顺序追加执行，开发库已应用现有迁移（至 `0025`）。默认 Go 测试、`go vet`、`npm run build` 与隔离 schema 集成测试（账号、内容、CSRF 路由覆盖、全局 AI 开关、AI 管理、私信 `TestDMIntegration`、置顶 `TestPinIntegration`、收藏 `TestBookmarkIntegration`、横幅 `TestBannerIntegration`、群聊 `TestGroupIntegration`）已通过；`TestBootstrapIntegration`、`TestAdminGrantIntegration` 与 `TestRequireSuperAdminRoleMatrix` 单测继续通过。
- 本轮新增（2026-12-19，已落地）：固定 `admin` 管理员启动自动初始化（强随机密码仅首次创建直接输出到控制台、不写日志文件；已存在跳过、被非超管占用不静默提权、旧版首注册超管降级；`admin` 保留用户名）；移除首注册超管机制与 `bootstrap_required`；注册固定需管理员审核（`pending`/`active`/`rejected`，登录错误码 `account_pending`/`account_rejected`，公开不可见，管理端通过/拒绝接口与界面、审计 `user_approve`/`user_reject`）；迁移 `0027_registration_review` 与配套文档。`go test ./...`、`go vet ./...`、架构守卫与前端 `npm test`、`npm run build` 已通过；数据库集成测试（`TIMELINE_INTEGRATION=1`）与完整 P0 人工验收未在本机执行，开发库是否已应用 `0027` 以实际部署/验收记录为准。
- 测试与 CI（2026-10-24）：前端新增 Vitest `npm test`，覆盖 SSE 启动防重、停止关闭、幂等与重建及错误生命周期，并修复 `realtime.ts` 连接句柄遮蔽导致的停止泄漏；GitHub Actions 新增独立 PostgreSQL 17 集成任务，预装 `pg_trgm` 后无缓存串行执行全部 Go 测试，前端任务增加 `npm test`，应用镜像构建依赖全部测试任务。此处仅记录实现与 CI 配置，托管 CI 结果以实际运行记录为准。
- 后端结构改造（`refactor/target-architecture` 分支）：已按 `docs/ARCHITECTURE.md` 完成——`cmd/server` 只保留进程生命周期，业务装配在 `internal/app` 组合根，路由由 `transport/router` 声明式注册，九个业务模块按 `domain/app/repo/http` 四层实现（外加 `realtime` 仅 app+http 的实时推送通道）；`platform/*`、`shared/*`（model/access/contracts/page/richtext/format/view/search）、迁移器 v2、架构守卫 `internal/architecture`（覆盖新树、`cmd/`、`internal/server`，`internal/testkit` 为显式测试基础设施例外）与 `ARCHITECTURE.md` 已建立，`migrations/0011–0021` 已追加；旧 `internal/*` 业务包已从仓库删除，集成测试迁移到 `internal/testkit` + `internal/server`/模块 `http` harness。后端审查修复项、SQL 最简原则改造与私信模块均已落地并补默认测试与集成测试。
- 未完成：`docs/ACCEPTANCE.md` 中 P0 清单的完整人工验收（含本轮新增的初始化与角色授权用例）。开发机已用临时 PostgreSQL 实例完成 Docker 镜像构建、容器启动、健康检查/前端托管/基础 API 冒烟，以及一次备份/恢复演练（含附件属主修正）；部署机仍应按 `docs/DEPLOYMENT.md` 第 11 章复演。

## 2026-10-17 部署与文档修复范围

本轮修复针对上一轮审计发现的部署/文档漂移，范围如下：

1. `Dockerfile`：运行镜像预创建 `/data/uploads` 与 `/data/logs` 并 `chown 10001:10001`；新增 `ARG APP_VERSION=dev`，通过 `-ldflags "-X main.appVersion=..."` 注入版本；保留 ffmpeg/tzdata/CA、非 root 与 `EXPOSE 5070`。
2. `docker-compose.yml`：`build.args.APP_VERSION` 取 `IMAGE_TAG`；标准输出增加 `json-file` 日志轮转（`max-size: 10m`、`max-file: 3`）；仍只管理 `app` 服务，外部 PostgreSQL 与 healthcheck 不变。
3. `deploy/scripts/prepare.sh`：创建并授权宿主机数据目录，可重复执行；首次部署清单已引用。
4. `deploy/scripts/backup.sh`：新增 `PG_CLIENT_IMAGE`（默认 `postgres:17-alpine`）、独立备份 `ENCRYPTION_KEY`（`encryption-key.txt`，权限 600、不回显）、产物非空与压缩包校验、保留份数与 cron 说明。
5. `deploy/scripts/restore.sh`：使用 `PG_CLIENT_IMAGE`，增加目标库版本检查、恢复确认、附件属主/权限恢复；旧附件目录先移走而不是直接 `rm -rf`。
6. `.env.example`：补充 `PG_CLIENT_IMAGE`、备份密钥、目录准备与系统设置默认值说明。
7. `.github/workflows/ci.yml`：Go 1.25 测试/`vet`、Node 22 前端构建、`docker build`（不启动容器），启用 Go/npm 缓存。
8. 文档：同步 `README.md`、`AGENTS.md`、`docs/README.md`、`PAGES_AND_PERMISSIONS.md`、`DEPLOYMENT.md`、`REQUIREMENTS.md`、`ACCEPTANCE.md` 的版本、Compose 示例、外部数据库操作、默认阈值与未验证状态。

## 变更记录

| 日期 | 版本 | 变更内容 |
| --- | --- | --- |
| 2026-12-28 | 0.1.28 | 合并 master 的外部 Agent MCP 写回（需求基线 0.39.0）与访问日志跳过静态资源，需求基线更新至 0.39.1：解决 `REQUIREMENTS.md`、`ACCEPTANCE.md`、`API.md`、`ARCHITECTURE.md`、`DEPLOYMENT.md` 的版本头与变更记录冲突；文档版本同步为状态机与流程 0.16.0、数据模型 0.18.0、接口 0.16.1、后端架构 0.8.1、Docker 部署 0.5.1、验收 0.13.1；`go test -count=1 ./...` 与 `go vet ./...` 已通过。 |
| 2026-12-25 | 0.1.27 | 需求基线更新至 0.38.1：访问日志仅记录页面（HTML 文档）、`/api` 接口与健康检查请求，静态资源（`/assets/**` 下的 JS/CSS/图片/字体等构建产物、`/favicon.svg` 等根目录非 HTML 静态文件及缺失的过期静态资源请求）不再写入应用访问日志摘要与数据库 `timeline.access_logs`；文档版本同步：后端架构 0.7.4、接口 0.15.4、Docker 部署 0.4.12、验收 0.12.4；`AGENTS.md` 同步约定。`go test ./...`、`go vet ./...` 与架构守卫已通过；数据库集成测试与完整 P0 人工验收未执行。 |
| 2026-12-20 | 0.1.26 | 需求基线更新至 0.37.0：IP 访问日志由文件改为数据库存储（`timeline.access_logs`，迁移 `0028`），管理端新增「访问日志」只读页面与接口（AdminRead），周期任务 `access_log_cleanup` 每小时逻辑清理超过 30 天记录（不物理 DELETE）；文档版本同步：页面权限 0.1.32、后端架构 0.7.3、数据模型 0.17.0、接口 0.15.3、Docker 部署 0.4.11、验收 0.12.2；`.env.example`、`docker-compose.yml`、`AGENTS.md` 与根 README 同步。`go test ./...`、`go vet ./...`、架构守卫、前端测试/构建与完整 `internal/server` 集成测试已通过；完整 P0 人工验收未执行。 |
| 2026-12-20 | 0.1.25 | 需求基线更新至 0.36.0：未登录时什么都看不到（游客仅可访问登录/注册页与认证接口，业务接口 401，前端最小登录壳层）；新增独立 IP 访问日志 `access/yyyyMMdd/access.log`（JSON Lines 含 IP），保留 30 天并每小时自动清理。同步文档版本：页面权限 0.1.31、后端架构 0.7.2、接口 0.15.2、Docker 部署 0.4.10、验收 0.12.1；`.env.example`、`docker-compose.yml`、`AGENTS.md` 与根 README 同步。默认 Go 测试/vet/架构守卫、前端测试/构建通过；数据库集成测试与完整 P0 人工验收未在本机执行。 |
| 2026-12-19 | 0.1.24 | 需求基线更新至 0.34.0；同步固定 `admin` 启动初始化（随机密码仅控制台、不写日志）、注册固定审核（`pending`/`rejected`）、`admin` 保留用户名；文档版本索引同步：页面权限 0.1.29、流程 0.15.0、数据模型 0.16.0、接口 0.15.0、部署 0.4.9、验收 0.11.0、迁移 README（新增 `0027`）；记录默认 Go/前端构建与单测通过、集成测试与人工验收未执行。 |
| 2026-10-18 | 0.1.10 | 同步 ERROR 日志自动调用栈与 panic 恢复：需求基线 0.24.2；后端架构 0.3.1、Docker 部署 0.4.4、验收 0.2.7 与 `AGENTS.md` 0.2.2 已更新（ERROR 日志记录行后多行缩进栈 / json `stack` 字段，WARN/INFO 与访问日志不附加，HTTP 与后台作业/周期任务 panic 恢复并记录完整栈、统一 500）。未执行：完整 P0 人工验收与部署机复演。 |
| 2026-10-18 | 0.1.9 | SQL 最简原则全仓审查与改造落地（批次 1–3）：后端架构 0.3.0（迁移 0017–0020、`shared/search` 辅助包、数据所有权说明）；数据模型 0.9.0（`0017`/`0018` 索引增删、`0019` `author_is_ai` 快照列与 `attachment_usage` 配额冗余表及回填、`0020` 作者类型索引、个人主页统计收敛为 3 项单表计数、§8/§10 同步）；Docker 部署 0.4.2（`0017`–`0020` 升级运维说明）；`migrations/README.md` 与 `AGENTS.md` 同步。未执行项：真实数据库 `EXPLAIN` 基线与对账、完整 P0 人工验收与部署机复演。 |
| 2026-10-18 | 0.1.8 | 文档同步（重构完成 + 本次行为修复）：后端架构 0.2.0（旧包已删除、集成测试迁移 `internal/testkit`、守卫覆盖 cmd/testkit 与新增规则、迁移 0016、本次行为修复清单）；数据模型 0.8.1（`0016` 头像回填与 `ai_tasks_daily` 索引删除）；接口 0.7.4（修复 §2.6 错误码表截断，契约不变）；Docker 部署 0.4.1（INVALID 索引处置、`pg_trgm` schema 要求、`0016`、`check-time-defaults.sql` 用法）；`docs/README.md` 状态行同步为“旧包已删除、架构守卫全绿、默认与集成测试通过”，删除“待 G5 删除/守卫失败项未清零”过期描述；`AGENTS.md` 0.2.0 与 `migrations/README.md` 同步。完整 P0 人工验收仍未执行。 |
| 2026-10-18 | 0.1.7 | 文档版本索引同步：需求基线 0.24.1、页面权限 0.1.18、流程 0.7.1、后端架构 0.1.1、接口 0.7.3、部署 0.4.0、验收 0.2.6（数据模型 0.8.0 不变）；`ARCHITECTURE.md` 需求基线同步 0.24.1；更新后端结构改造进度（组合根 `internal/app` 与 `transport/router` 已接管运行路径，旧包退出运行路径待删除）；`AGENTS.md` 同步 0.1.1（legacy 标注与目标架构表述修正）。 |
| 2026-10-18 | 0.1.6 | 新增 `ARCHITECTURE.md` 0.1.0（后端目标架构权威：模块化单体、模块四层、依赖方向、数据所有权、端口/contracts、事务/错误/时间规范、路由策略组、架构守卫、迁移状态），文档索引加入该文档；同步数据模型 0.8.0（§4.4 应用侧时间权威、迁移 0011-0015）与后端结构改造进度（新树/旧包 cutover、迁移器 v2）。 |
| 2026-10-18 | 0.1.5 | 需求基线更新至 0.24.0；同步超级管理员改造：页面权限 0.1.17、流程 0.7.0、数据模型 0.7.2、接口 0.7.2、部署 0.3.9、验收 0.2.5；索引状态说明补充首注册超管、授权/撤销管理员、超管保护与存量不迁移；设计令牌版本按实际文件修正为 0.1.9。 |
| 2026-10-16 | 0.1.0 | 首次建立文档索引：维护规则、文档清单与当前状态；明确需求基线与各设计文档的更新顺序。 |
| 2026-10-17 | 0.1.2 | 同步开发机 Docker/备份恢复验证结果、验收 0.2.2 与部署 0.3.6；更新状态机/接口/数据模型版本索引。 |
| 2026-10-18 | 0.1.4 | 同步代码审查修复：搜索密钥可用状态、Base URL 明文说明、候选范围二次授权、搜索失败重试分类与 mock 搜索模式；更新各文档版本索引。 |
| 2026-10-17 | 0.1.3 | 同步 AI 联网搜索：需求基线 0.23.0，页面权限 0.1.15、流程 0.6.0、数据模型 0.7.0、接口 0.7.0、部署 0.3.7、验收 0.2.3；全局搜索密钥独立于模型预设并加密保存，按 AI 默认关闭。 |
| 2026-10-17 | 0.1.1 | 同步本轮部署与文档修复：更新需求基线 0.22.1、页面权限 0.1.14、部署 0.3.6、验收 0.2.1；开发机完成 Docker 构建/容器运行与备份恢复基础验证，未完成清单收敛为完整 P0 人工验收；新增本轮修复范围说明。 |
| 2026-10-19 | 0.1.11 | 新增私信需求与全套设计：需求基线 0.25.0；页面权限 0.1.21、流程 0.8.0、后端架构 0.4.0（`modules/dm` 九域）、数据模型 0.10.0（`dm_conversations`/`dm_messages`/`users.dm_policy`）、接口 0.8.0（第 10 章私信接口）、验收 0.3.0（DM 组 + SEC-10/11）、`AGENTS.md` 0.2.3 与 `migrations/README.md`（`0021_direct_messages`）同步。决策：1:1 纯文本无附件、`dm_policy` 四档默认所有人、AI 双向不参与、管理后台不可见、轮询更新、2 分钟撤回、单侧隐藏恢复、发送与创建共享 60 次/10 分钟限频。 |
| 2026-10-19 | 0.1.12 | 审查修复同步：需求基线 0.25.1（§10.7 私信正文上限 2000 字、来源体积上限 64KiB，超限 400）、接口 0.8.1（§10 规则补长度约束）、验收 0.3.1（DM-12 补超长正文检查点）、`AGENTS.md` 0.2.4；代码侧对齐 admin read-model 的 users 投影（补 `dm_policy`）、dm domain 新增长度校验与测试、对话页补请求序号守卫。 |
| 2026-10-21 | 0.1.13 | 新增个人主页置顶功能：需求基线 0.26.0（§9.1 置顶需求，最多 3 条、仅作者本人、支持调整顺序）；页面权限 0.1.22、流程 0.9.0（§3.6 置顶状态转换）、数据模型 0.11.0（迁移 `0022_post_pinned`：`pinned_at`/`pinned_sort` + `posts_pinned_check`，不新增索引）、接口 0.9.0（pin/unpin/reorder 三接口与 `pinned_posts`/`pinned_at`/`can_pin` 字段）、验收 0.4.0（POST-13～17）、`AGENTS.md` 0.2.5 与 `migrations/README.md` 同步。 |
| 2026-10-21 | 0.1.14 | 新增收藏功能：需求基线 0.27.0（§10.8 私有收藏与收藏夹）；页面权限 0.1.23（U-13 `/bookmarks`）、流程 0.10.0（§11 收藏与收藏夹，原 11–14 章顺延）、后端架构 0.4.2（两表归 social + `BookmarkReader` 端口、迁移至 0023）、数据模型 0.12.0（`0023_bookmarks` 两表与索引）、接口 0.10.0（7 条接口与 `viewer_state.bookmarked`/`bookmark` 字段）、验收 0.5.0（BK-01～07，原章节顺延）、设计令牌 0.2.2（收藏按钮与 `bookmark` 图标）、`AGENTS.md` 0.2.6 与 `migrations/README.md` 同步。 |
| 2026-10-21 | 0.1.15 | 主题机制扩展为多主题：需求基线 0.28.0（§18 前端约定改为多主题配色）；设计令牌 0.3.0（§3.4 EVA 扩展配色主题、§8 主题注册表 + 调色板选择器）；前端实现新增 `ThemePicker.vue` 与 `palette` 图标、`theme.ts` 注册表（`THEMES`/`setTheme`）、`tokens.css` 三套 EVA 令牌块（`eva-01`/`eva-rei`/`eva-asuka`）、`index.html` 首帧白名单校验；纯前端变更，无后端与迁移影响。 |
| 2026-10-22 | 0.1.16 | 新增表情选取：需求基线 0.29.0（§6.1 五处输入位置表情面板）；页面权限 0.1.24、流程 0.11.0、验收 0.6.0（EMOJI-01～06，原章节顺延）、设计令牌 0.4.0（§9.2 组件规范、删除「编辑框无表情」排除项）；前端引入 `emoji-picker-element`（懒加载）与本地数据包 `emoji-picker-element-data`（zh 注记、`data:` URL 注入、无 CDN 外链）；纯前端变更，无 API、数据模型与迁移影响。 |
| 2026-10-23 | 0.1.17 | 新增个人主页横幅：需求基线 0.30.0（§5 用户资料补横幅）；迁移 `0024_user_banner`（users 横幅两列 + `attachments_purpose_check` 加 banner）；后端架构 0.4.3、数据模型 0.13.0、接口 0.11.0（`POST /users/me/banner/delete` 与 `purpose=banner`）、页面权限 0.1.25、验收 0.7.0（MEDIA-07/08）、设计令牌 0.5.0（§9.3）；前端设置页横幅卡片与主页横幅区，`AGENTS.md` 0.2.9 与 `migrations/README.md` 同步。 |
| 2026-10-23 | 0.1.18 | 新增 SSE 实时推送索引同步：需求基线 0.31.0；后端架构 0.5.0（`platform/eventbus`、`db.AfterCommit`、`modules/realtime` 仅 app+http、路由基线 133 条、单实例边界）、接口 0.12.0（`GET /api/v1/events`）、页面权限 0.1.26（U-07/U-12 补实时信号 + 轮询兜底）、Docker 部署 0.4.6（SSE 反向代理与单实例注意事项、先断 SSE 再优雅关闭）、流程 0.12.0 与验收 0.8.0（SSE 实时推送相关更新）；数据模型 0.13.0 与设计令牌 0.5.0 不变（SSE 无表结构与前端令牌变更）；编码实现状态补 SSE 说明。 |
| 2026-10-24 | 0.1.19 | 测试与 CI 同步：前端修复 SSE 连接句柄遮蔽并新增 Vitest 生命周期回归测试；GitHub Actions 新增独立 PostgreSQL 17 集成任务（预装 `pg_trgm`、无缓存串行全量 Go 测试）、前端 `npm test` 与镜像构建门控；`DEPLOYMENT.md` 0.4.7、`AGENTS.md` 0.3.1、根目录与 `web/` README 已同步。需求、API、数据模型与部署结构不变，托管 CI 结果以实际运行记录为准。 |
| 2026-11-10 | 0.1.22 | 新增个人网盘设计与实施索引：需求基线 0.33.0；页面权限 0.1.28、流程 0.14.0、后端架构 0.7.0、数据模型 0.15.0、接口 0.14.0、验收 0.10.0；迁移设计 `0026_drive_files`。当前仅同步需求/设计与实施中状态，不宣称代码、迁移、测试或人工验收已完成。 |
| 2026-11-10 | 0.1.23 | 个人网盘实现状态同步：`0026_drive_files`、网盘后端（目录/文件/公开/移动/删除）、多文章附件鉴权与精确解除、个人/公开网盘页面和文章网盘选择器已落地；路由基线 160 条已核对；单元测试、架构守卫、隔离 schema 集成测试（含 `TestDriveIntegration`）与前端构建/测试通过。开发库迁移应用与完整 P0 人工验收仍未执行。 |
| 2026-10-27 | 0.1.21 | 接口索引同步至 0.13.1：新增 `GET /health` 存活检查别名；`AGENTS.md` 0.3.5 与根目录 README 同步，需求基线及其他设计文档不变。 |
| 2026-10-24 | 0.1.20 | 新增群聊索引同步：需求基线 0.32.0（§10.9 群聊需求）；迁移 `0025_group_chat`（群聊三表 + AI 群聊开关/任务枚举扩展）；后端架构 0.6.0（`modules/group` 四层、`shared/chat`、`contracts/group.go` 三端口、路由基线 149 条）、数据模型 0.14.0（§6.35–§6.37）、接口 0.13.0（第 11 章群聊接口 16 条与 SSE `group` 事件，原 11–17 章顺延）、页面权限 0.1.27（U-14/U-15/U-16）、流程 0.13.0（§11 群聊会话与 AI 群任务，原 11–14 章顺延）、验收 0.9.0（GROUP-01～12 + SEC-12，原 12–22 章顺延）、设计令牌 0.6.0（§9.4）；`AGENTS.md` 0.3.3 与 `migrations/README.md`（`0025_group_chat`）同步。 |
