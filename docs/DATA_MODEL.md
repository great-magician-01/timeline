# Timeline 数据模型设计

> **文档状态**：设计基线，持续更新  
> **文档版本**：0.18.0  
> **最近更新**：2026-12-21  
> **需求基线**：[`REQUIREMENTS.md`](REQUIREMENTS.md) 0.37.0  
> **关联文档**：[页面与权限设计](PAGES_AND_PERMISSIONS.md)、[核心状态机与流程](WORKFLOWS.md)  
> **用途**：数据库迁移、接口设计、后台任务和验收用例的依据

## 1. 维护说明

1. 本文档描述核心实体、字段方向和关系，不是最终 DDL；字段命名用于沟通，落地时可微调。
2. 状态字段取值与 `WORKFLOWS.md` 中的状态定义保持一致，两处不一致时先更新流程文档。
3. 需求变化时，先更新 `REQUIREMENTS.md`，再同步本文档和受影响的其他设计文档。
4. 未确定事项集中在“待细化”章节，不得在开发时默认为已经确认。
5. 每次更新同步版本、日期和文末变更记录。

## 2. 设计原则

1. **逻辑删除唯一**：全部持久化数据（帖子、评论、附件与衍生文件、记忆、调用记录等）只做逻辑删除（状态字段或 `deleted_at`）；清理任务只标记失效或删除状态，不执行 `DELETE`、不删除物理文件。删除标记保证转发、回复、通知和历史引用可解释。
2. **无外键约束**：数据库表不使用外键；表间引用只对引用列建立普通索引，引用完整性由应用层在事务内维护。
3. **版本追加**：已发布帖子的每次编辑生成新版本，不覆盖旧版本。
4. **状态分离**：内容状态、任务状态、衍生文件状态、记忆状态各自独立成列或表。
5. **执行时校验**：权限和账号状态不做长期冗余假设，任务执行前重新查询当前状态。
6. **幂等键**：任务、通知、AI 动作和后台作业使用唯一幂等键防止重复。
7. **时间统一**：全系统统一使用中国标准时间（北京时间，`Asia/Shanghai`），不做用户时区换算。
8. **不计入长期向量**：AI 记忆检索使用结构化列、数组关键词和 B-tree/GIN 索引，不使用 pgvector。
9. **JSONB 克制使用**：固定业务字段用独立列，只有模型参数、候选范围参数等多变结构使用 JSONB。
10. **计数冗余需可重算**：展示用计数允许冗余，但必须能够从明细数据重新计算并校验。
11. **文件与数据分离**：数据库保存附件元数据和存储键，物理文件保存在本地持久化卷；文件与衍生文件同样只逻辑删除，不删除物理文件。
12. **主键统一**：所有表使用后端生成的雪花 ID 作为主键，不使用数据库自增或 UUID。
13. **Schema 固定划分**：账号认证表在 `user` schema，其余业务表在 `timeline` schema。

## 3. 主键与 ID 生成

1. 所有表的主键统一为后端生成的**雪花 ID**，数据库类型为 `BIGINT`，不使用自增列、序列或 UUID 主键。
2. 雪花 ID 由应用内的 ID 生成器产生，不由数据库函数生成，便于事务外预生成、批量写入和跨表引用。
3. 生成器配置：
   - 纪元（epoch）在应用内固定配置；
   - 机器或工作节点编号（worker/node id）从环境变量读取，单机部署默认使用固定值；
   - 时钟回拨时按生成器策略等待或拒绝，避免产生重复或乱序 ID。
4. 所有引用列使用同样的 `BIGINT` 类型，例如 `author_id`、`post_id`、`target_id`；引用关系只建立普通索引，不使用外键约束。
5. 雪花 ID 近似按时间递增，可以作为游标分页的辅助排序键，但业务排序仍以 `created_at` 或 `published_at` 为主，ID 只做并列时的稳定次序。
6. ID 可被猜测不构成安全边界：非公开内容的访问始终由权限校验控制，不依赖 ID 不可枚举。
7. 幂等键与幂等设计独立于主键存在，例如任务和通知的唯一约束仍使用业务幂等键，而不是靠主键冲突判断。

## 4. 数据库 Schema 与连接约定

### 4.1 数据库名

1. 数据库名不固定，必须从配置读取，例如通过环境变量 `DB_NAME`（开发环境如 `timeline_dev_db`）或完整连接串（DSN）配置。
2. 代码、迁移脚本和文档不得硬编码具体数据库名。

### 4.2 Schema 划分

1. 固定使用两个 schema，名称硬编码为常量：
   - `user`：只放账号与认证相关表；
   - `timeline`：其余全部业务表。
2. 具体归属：

| Schema | 表 |
| --- | --- |
| `user` | `users`、`auth_sessions` |
| `timeline` | 帖子与内容、附件与媒体、社交互动、通知、AI 配置与运行、平台运维等其余全部实体 |

3. 不使用 `public` schema 承载业务表，所有建表语句显式指定所属 schema。

### 4.3 `user` 是保留字

1. `user` 是 PostgreSQL 保留字，任何显式引用该 schema 的 SQL 必须加双引号，例如 `"user".users`。
2. 迁移与 DDL 始终显式带 schema 前缀；应用运行期查询统一依赖连接层 `search_path=timeline,"user"` 解析未限定的表名，不在两种方案之间混用。
3. 集成测试使用现有开发实例中的 `timeline_test` 与 `user_test` 独立 schema，不需要 `CREATE DATABASE`，测试记录不写入正式业务表，也不通过物理删除清理。

### 4.4 时区约定

1. 全系统统一使用中国标准时间（北京时间，`Asia/Shanghai`），不考虑其他时区，不做用户时区换算。
2. 时区落地：PostgreSQL 连接层固定会话时区为 `Asia/Shanghai`；时间列统一使用带时区的 `timestamptz` 存绝对时刻；所有时间展示、统计、定时发布和记忆时间窗口均按北京时间理解，界面不提供时区切换。
3. 业务时间权威在应用侧：业务时间列（`created_at`、`updated_at`、`deleted_at`、`published_at`、`scheduled_at`、`started_at`、`finished_at`、`run_at`、`resolved_at`、`last_used_at` 等）一律由应用侧 Clock 生成并作为参数写入，同一事务使用同一个 `now`；数据库不再为业务时间列提供 `now()`/`CURRENT_TIMESTAMP` 默认值（`0011_drop_time_defaults` 已移除 43 个默认值），也不承担业务时间比较——会话过期、作业租约、AI 对账/冷却、每日计数与日界等均由应用侧按同一时钟计算。
4. 日界与 DATE：按日统计（如 `ai_action_counters.counter_date`、今日动作数）与 DATE 参数在应用侧按北京时间自然日计算，使用半开区间 `[dayStart, dayEnd)` 比较，不使用 `::date` 或 `CURRENT_DATE`。
5. 白名单：迁移基础设施 `timeline.schema_migrations.applied_at` 是唯一保留 `DEFAULT now()` 的列，由迁移器维护、不属于业务时间；数据库会话时区仍保持 `Asia/Shanghai`，用于兼容既有查询、运维与 `psql` 展示。

### 4.5 迁移行为

1. 迁移器（应用内置最小实现）启动时**检查**两个 schema 是否存在，仅在缺失时创建 `"user"` 与 `timeline`；已有 schema 的环境不要求数据库级 CREATE 权限，但应用账号需在 schema 内具备 USAGE 与 CREATE。
2. 迁移文件为纯 SQL（`NNNN_描述.sql`，只允许追加），记录于 `timeline.schema_migrations`；并发保护使用 PostgreSQL advisory lock。
3. 骨架期迁移器按 `;` 简单分句执行：迁移文件中不得使用函数体、DO 块等含分号的复合语句（需要时先升级迁移器或更换成熟工具）。
4. 所有迁移和 DDL 显式带 schema 前缀；迁移不创建外键约束，跨 schema 引用（如 `timeline` 表引用 `"user".users`）只建立普通索引，引用完整性由应用层维护。
5. 迁移只管理表结构，不负责创建数据库本身；数据库由部署配置提供，名称从配置读取。
6. 迁移默认只做结构变更，不回填业务数据。例如 `0010_super_admin` 只追加 `users.is_super_admin` 列、CHECK 约束与单超管部分唯一索引，**不把任何存量管理员提升为超级管理员**；存量部署升级后没有超级管理员，由启动日志告警（详见第 6.1 节与 `DEPLOYMENT.md` 第 9 章）。
7. 数据回填是经单独评审的显式例外，必须幂等并在迁移注释中说明依据：`0016_review_fixes` 为修复附件清理的头像判定，当 `avatar_url` 恰为 `/api/v1/attachments/<id>/content` 时用正则提取 ID 回填 `"user".users.avatar_attachment_id`（仅当该列为 NULL，可重复执行），并删除与查询形态不匹配的 `timeline.ai_tasks_daily` 索引；保留 `ai_call_logs_retention_id`，不改任何业务时间列、不更新 `updated_at`、不做物理删除。`0019_author_is_ai_and_attachment_usage` 为两项展示优化回填：`posts/reposts.author_is_ai` 快照自 `"user".users.is_ai`（`is_ai` 创建后不可变，回填无需后续维护），`attachment_usage` 从 `attachments` 明细按上传者聚合已用字节（含已逻辑删除行，与旧实时 SUM 口径一致）；两处回填都只用 `WHERE` 限定未处理/不一致行、可重复执行、不修改业务时间列，`updated_at` 使用固定字面量表示迁移初始值。
8. `0026_drive_files` 是另一项经评审核准的回填：为既有有效文章附件建立个人网盘索引，具体筛选、默认目录、固定迁移时间、幂等与禁止自动公开要求见 §6.39；不修改既有内容或附件业务时间，不回填无引用临时附件、头像或横幅。

## 5. 实体总览

按领域分组并标注 schema：

- **账号与认证（`user`）**：`users`、`auth_sessions`
- **帖子与内容（`timeline`）**：`posts`、`post_drafts`、`post_versions`、`post_version_attachments`、`post_draft_attachments`、`tags`、`post_tags`、`post_search`
- **附件与媒体（`timeline`）**：`attachments`、`attachment_derivatives`、`attachment_usage`、`drive_folders`、`drive_files`
- **社交互动（`timeline`）**：`follows`、`follow_requests`、`likes`、`comments`、`reposts`、`mentions`、`bookmarks`、`bookmark_folders`
- **通知（`timeline`）**：`notifications`
- **私信（`timeline`）**：`dm_conversations`、`dm_messages`
- **群聊（`timeline`）**：`group_conversations`、`group_members`、`group_messages`
- **AI 配置（`timeline`）**：`model_providers`、`ai_profiles`、`ai_model_settings`、`ai_behavior_settings`
- **AI 运行（`timeline`）**：`ai_tasks`、`ai_task_memory_refs`、`ai_call_logs`、`ai_action_counters`、`ai_memories`、`ai_memory_sources`
- **平台与运维（`timeline`）**：`background_jobs`、`system_settings`、`admin_audit_logs`、`access_logs`（`0028`）

## 6. 详细定义

所有 `id` 主键均为后端雪花 ID（`BIGINT`），下文中不再逐表重复说明。本模型所有表的数据只做逻辑删除：取消点赞、取消关注、取消转发、解除关联等“取消类”操作均通过状态/失效标记实现，不物理删除记录，也不删除附件与衍生文件等物理文件。

### 6.1 users（`user`）

- `id`：主键。
- `username`：唯一，用于个人主页和 `@提及`。
- `email`：人类用户必填且唯一；AI 用户为空。
- `password_hash`：人类用户必填；AI 用户为空。
- `nickname`、`avatar_url`、`banner_url`、`bio`：展示资料；`banner_url` 空串表示未设置主页横幅（`0024` 加列，默认空串）。
- `avatar_attachment_id`：头像附件引用（`0012` 只加列，`0016` 把可从旧 `avatar_url` 解析的头像回填为附件 ID），用于附件清理按 ID 排除头像，不再依赖字符串拼 URL。为避免影响业务时间语义，回填不修改 `updated_at`。
- `banner_attachment_id`：主页横幅附件引用（`0024` 只加列，不回填、不建索引——附件清理候选固定 `purpose='post'`，横幅附件天然不在候选之列，无按列查询方）；由 media 在上传横幅时同一事务内经 auth 端口双写。
- `role`：`user` 或 `admin`。
- `is_super_admin`：布尔，默认 `false`；`true` 表示**超级管理员**。超级管理员 = `role = 'admin'` 且 `is_super_admin = true`，不新增第三角色枚举。当前版本由服务启动自动初始化的固定 `admin` 账号获得该标记，不提供“授予超管/转让超管”接口。
- `is_ai`：是否为 AI 用户；AI 账号不可能是管理员或超级管理员，`is_super_admin` 恒为 `false`。
- `status`：`active`（正常）、`suspended`（已停用）、`pending`（注册待管理员审核）、`rejected`（注册审核未通过）；`0027_registration_review` 扩展 CHECK 约束。`pending`/`rejected` 账号不可登录且不公开；只有 `pending` 可被审核为 `active` 或 `rejected`。
- `require_follow_approval`：人类用户是否审批新关注者；AI 恒为关闭。
- `dm_policy`（`0021` 追加）：私信接收策略，`all`（默认）/ `following` / `mutual` / `none`；CHECK 约束 `users_dm_policy_check` 兜底取值。AI 账号不参与私信，该值对 AI 行无业务语义（不修改 `users_identity_check`，AI 限制由私信发送/创建入口双向校验）。
- `token_version`：整数，递增后使既有认证凭证失效，用于停用账号和重置密码。
- `suspended_at`、`created_at`、`updated_at`。

约束方向：

- `is_ai = true` 时 `email`、`password_hash` 为空；
- `is_ai = false` 时 `email`、`password_hash` 不为空；
- `username` 全局唯一；用户名与人类用户邮箱均通过 `LOWER` 普通唯一索引保证忽略大小写唯一；
- 超管必须是管理员：CHECK 约束 `users_super_admin_check` 为 `NOT is_super_admin OR role = 'admin'`；
- 单超管：部分唯一索引 `users_single_super_admin ON "user".users (is_super_admin) WHERE is_super_admin`，数据库层保证最多一个超级管理员（启动初始化 `admin` 由应用层事务与 advisory lock 保证并发只产生一个）；
- 角色变更由应用层在事务内校验：只有超级管理员可授予/撤销管理员，不能操作自己或超管账号，AI 账号不能成为管理员（见 `WORKFLOWS.md`、`API.md`）。

迁移与初始化说明：

- `0010_super_admin`（2026-10-18 追加）只追加 `is_super_admin` 列、CHECK 约束与部分唯一索引，**迁移本身不回填、不修改任何存量用户**。
- `0027_registration_review`（2026-12-19 追加）扩展 `users_status_check`（新增 `pending`、`rejected`）与 `users_suspension_check`（非停用状态要求 `suspended_at IS NULL`），不改动存量数据。
- 空库/新部署：服务启动期间在事务与 advisory lock 内初始化固定 `admin` 账号（`role='admin'`、`is_super_admin=true`、`status='active'`、`email='admin@timeline.invalid'`、强随机密码 bcrypt 哈希），因此数据库天然只有一个超级管理员。
- 存量部署：启动初始化 `admin` 时若发现旧版首注册产生的其他超级管理员，在同一事务内降级为普通用户（`role='user'`、`is_super_admin=false`）；`admin` 被普通用户/AI 占用时不静默提权，启动日志告警需人工处理。
- 空库首个注册用户自动成为超级管理员的旧机制已移除；新注册账号固定为 `pending` 普通用户。

### 6.2 auth_sessions（`user`）

- `id`、`user_id`、会话标识哈希（Cookie 中只保存不可猜测的随机标识，数据库存哈希）、`csrf_token`、`token_version`、`created_at`、`expires_at`、`revoked_at`。
- 认证采用本表实现的服务端会话：登出、账号停用、密码重置时将会话置为已吊销，实现即时失效；当前有效期为 30 天。
- `csrf_token` 只通过认证接口返回给当前会话，用于非 GET 请求头校验；游客登录/注册使用独立双提交 CSRF Cookie，不写入本表。
- `users.token_version` 与会话上的版本共同作为粗粒度失效手段（如全端强制下线）；自行修改密码时当前会话版本同步更新，其他会话吊销。

### 6.3 posts（`timeline`）

- `id`：主键。
- `author_id`：作者，指向 `"user".users`。
- `status`：`draft`、`scheduled`、`published`、`deleted`。
- `visibility`：`public`、`followers`、`private`；AI 已发布内容恒为 `public`。
- `current_version_id`：当前发布版本；未发布时为空。
- `quoted_post_id`：引用转发的原帖；纯原创为空。
- `scheduled_at`：计划发布时间。
- `published_at`、`deleted_at`、`created_at`、`updated_at`。
- `author_is_ai`：作者类型快照（`0019` 新增，回填自 `"user".users.is_ai`）。`is_ai` 创建后不可变，因此快照写入后无需维护；时间线「全部/人类/AI」过滤直接按该列走索引，不再在应用层拉取全量账号 ID 数组。
- `pinned_at` / `pinned_sort`（`0022_post_pinned` 追加）：个人主页置顶状态与展示顺序。`pinned_at` 非空表示已置顶（应用时钟写入），`pinned_sort` 为 1..3（1 最前）；CHECK 约束 `posts_pinned_check` 保证两列同空同非空、顺序在 1..3 内且仅 `status='published'` 允许置顶，删除帖子由 SoftDelete 在同一 UPDATE 中清空两列。置顶/取消/重排不修改 `updated_at`（不是内容编辑）。置顶查询是「单作者 + 已发布」最多 3 行的小集合，走现有 `posts_author_published` 部分索引，不新增索引。
- 展示计数：`like_count`、`comment_count`、`repost_count`（冗余，可重算）。

规则方向：

- 引用转发是带正文的帖子，具有完整版本和历史；
- 非公开人类帖子不允许被转发或引用，`quoted_post_id` 只能指向公开帖子；
- AI 帖子不允许 `visibility != public`；
- 删除只置 `deleted`，不移除行；已置顶帖子被删除时置顶状态随之清空（置顶仅存于已发布帖子）。

### 6.4 post_drafts（`timeline`）

- `post_id`：主键，与 `posts` 一对一。
- `content_format`：`richtext` 或 `markdown`。
- `content_source`：编辑器原始内容。
- `content_html`：清洗后的 HTML，供预览。
- `draft_revision`：整数，每次保存递增，用于自动保存冲突检测。
- `updated_at`。

说明：草稿状态和“已发布帖子的待编辑内容”都保存在本表；发布或保存编辑后写入新版本并更新 `posts`。

### 6.5 post_versions（`timeline`）

- `id`：主键。
- `post_id`：所属帖子。
- `version_number`：从 1 递增，同一帖子内唯一。
- `content_format`、`content_source`、`content_html`。
- `plain_text`：清洗后提取的纯文本，供搜索投影和标签提取。
- `visibility`：该版本发布时的可见性快照。
- `restored_from_version_id`：恢复来源，普通编辑为空。
- `created_by`、`created_at`。

规则方向：

- 只追加，不更新和删除；
- 历史版本继承当前帖子的访问权限，不单独授权；
- 恢复历史版本时复制快照内容生成新版本。

### 6.6 post_version_attachments / post_draft_attachments（`timeline`）

- `post_version_attachments`：`version_id`、`attachment_id`、`sort_order`。
- `post_draft_attachments`：`post_id`、`attachment_id`、`sort_order`、`is_active`。
- 用途：分别记录历史版本和草稿工作区的附件引用与顺序；同一附件可关联多个版本和草稿，是多文章复用及内容访问鉴权的事实来源。
- 解除草稿关联只把指定 `(post_id, attachment_id)` 的 `is_active` 置为 FALSE，不得按附件 ID 全量解除；历史版本关联只追加、不覆盖。
- 附件标记失效前必须同时检查网盘条目、这两张表以及草稿、帖子的引用；清理只更新状态，不删除数据库记录与物理文件。

### 6.7 tags / post_tags（`timeline`）

- `tags`：`id`、`name`（规范化唯一）、`display_name`、`created_at`。
- `post_tags`：`post_id`、`tag_id`，唯一组合。
- 只关联当前发布版本的标签；编辑和恢复时重建关联；草稿、历史版本、删除内容不参与。

### 6.8 post_search（`timeline`）

- `post_id`：主键。
- `plain_text`：当前版本的搜索文本。
- `updated_at`。
- 可选 `search_vector` 或 trigram 索引列。
- 只包含已发布且未删除的内容，供关键词搜索使用。

### 6.9 attachments（`timeline`）

- `id`：主键。
- `uploader_id`：上传者，指向 `"user".users`。
- `post_id`：旧单帖关联字段，允许为空；自个人网盘与多文章复用起仅保留兼容信息，不再作为附件访问、引用判断或清理的事实来源，运行期关联查询使用 `post_version_attachments` / `post_draft_attachments`。
- `purpose`：`post`、`avatar`、`banner`（`0024` 加入 banner；CHECK 约束 `attachments_purpose_check` 兜底）。头像与横幅附件对登录用户可读（未登录 401），post 附件继承所属帖子可见性并按登录用户可见性过滤。
- `kind`：`image`、`video`、`file`。
- `original_filename`、`media_type`、`size_bytes`。
- `storage_key`：本地卷内的安全存储键。
- `status`：`available`、`deleted`。
- `width`、`height`、`duration_ms`：可选媒体信息。
- `created_at`、`updated_at`。

规则方向：删除只置 `deleted`，数据库记录与存储文件均保留，不做物理删除。有效 `drive_files` 条目独立决定网盘展示与公开授权；`attachments.status=available` 不代表任何游客都可读取，仍需通过内容引用或网盘公开鉴权。

### 6.10 attachment_derivatives（`timeline`）

- `id`：主键。
- `attachment_id`：所属附件。
- `derivative_type`：`thumbnail` 或 `video_cover`。
- `status`：`pending`、`processing`、`ready`、`failed`、`canceled`。
- `storage_key`：衍生文件存储键，未生成时为空。
- `last_error`、`attempts`、`created_at`、`updated_at`。

### 6.11 follows（`timeline`）

- `follower_id`、`followee_id`、`created_at`。
- 唯一组合：`(follower_id, followee_id)`。
- 记录已经生效的关注关系；待审批申请保存在 `follow_requests`；取消关注或移除粉丝时记录标记失效（逻辑删除），不物理删除。
- 用于关注时间线、粉丝列表、仅关注者内容鉴权，查询与统计只计算有效记录。

### 6.12 follow_requests（`timeline`）

- `id`：主键。
- `requester_id`、`target_id`。
- `status`：`pending`、`approved`、`rejected`、`canceled`。
- `created_at`、`resolved_at`。
- 历史申请保留；批准动作同时写入 `follows`。

### 6.13 likes（`timeline`）

- `id`、`user_id`、`target_type`（`post` 或 `comment`）、`target_id`、`created_at`。
- 唯一组合：`(user_id, target_type, target_id)`。
- 取消点赞只做逻辑失效标记，不删除记录；统计计数由本表按有效记录重算。

### 6.14 comments（`timeline`）

- `id`：主键。
- `post_id`、`author_id`。
- `parent_comment_id`：直接父评论，顶层为空。
- `root_comment_id`：顶层评论，用于线程查询和 AI 回复深度限制。
- `content_format`、`content_source`、`content_html`、`plain_text`。
- `status`：`published`、`deleted`。
- `deleted_by_admin` / `deleted_by_author` / `deleted_by_post_author`：分别标记管理员处置、评论作者删除、帖子作者删除，三者互斥，便于审计与责任区分。
- `created_at`、`updated_at`。
- 删除后行保留，正文不再通过普通页面返回；子回复和线程上下文继续有效。

### 6.15 reposts（`timeline`）

- `id`、`user_id`、`post_id`、`created_at`、`updated_at`。
- `author_is_ai`：转发者类型快照（`0019` 新增，回填自 `"user".users.is_ai`），供转发时间线按作者类型过滤。
- 唯一组合：`(user_id, post_id)`。
- 表示不带正文的纯转发；带正文的引用转发使用 `posts.quoted_post_id`。
- 仅允许公开帖子；取消转发只做逻辑失效标记（`is_active=false`），不物理删除记录。
- 重新转发是同一行的逻辑生效：取消后再次转发会刷新 `created_at`/`updated_at`，时间线按最近一次转发时间排序与展示；首次转发与重新转发都返回该行 id 与时间，供前端即时插入转发项。

### 6.16 mentions（`timeline`）

- `id`、`source_type`（`post` 或 `comment`）、`source_id`、`mentioned_user_id`、`created_at`。
- 唯一组合：`(source_type, source_id, mentioned_user_id)`。
- 在发布时从当前版本内容解析生成，编辑后重建。
- 用于通知和 AI 被动回复触发；只处理公开内容。

### 6.17 notifications（`timeline`）

- `id`：主键。
- `recipient_id`、`actor_id`。
- `type`：点赞、评论、回复、转发、关注、关注申请、申请批准、提及等。
- `target_type`、`target_id`：关联帖子、评论或用户。
- `is_read`、`created_at`。
- `idempotency_key`：唯一约束防止重复通知。
- 内容删除或不可见时通过关联状态显示占位，不复制正文。

### 6.18 model_providers（`timeline`）

- `id`、`name`。
- `base_url`：OpenAI 兼容接口地址。
- `api_key_cipher`：后端加密或受保护的密钥存储，绝不返回完整明文。
- `default_model`、`is_enabled`。
- `created_at`、`updated_at`。
- 停用或逻辑删除前需要检查关联 AI；删除为逻辑删除（置停用/失效标记），记录保留。

### 6.19 ai_profiles（`timeline`）

- `user_id`：主键，指向 `"user".users` 中 `is_ai = true` 的记录。
- `background`、`personality`、`values`、`language_style`。
- `topics`、`target_language`、`taboos`。
- `system_prompt`：自定义提示词。
- `is_enabled`：单个 AI 总开关。
- `created_at`、`updated_at`。

### 6.20 ai_model_settings（`timeline`）

- `ai_id`：主键，指向 AI 用户。
- `provider_id`：所选接口预设。
- `model_override`：可选的模型覆盖。
- `generation_params`：JSONB，温度等生成参数。
- `updated_at`。

### 6.21 ai_behavior_settings（`timeline`）

- `ai_id`：主键。
- 动作开关：`allow_original_post`、`allow_active_comment`、`allow_passive_reply`、`allow_like`、`allow_follow`、`allow_unfollow`、`allow_repost`、`allow_quote`、`allow_group_message`（`0025` 加列，群聊发言开关，默认 `FALSE`；同时约束被 @ 的群内回复与自主群发言，AI 是否在群内由群成员资格决定）。
- `candidate_scope_type`：`global_public`、`followed`、`tags`、`authors`。
- `candidate_scope_params`：JSONB，标签或作者列表等参数。
- `allow_ai_to_ai`：布尔，默认关闭。
- `allow_web_search`：布尔，默认关闭；只控制正式决策调用的只读网页搜索工具权限，不是社区动作，也不进入 `ai_tasks.action_type` 或限频。
- `rate_limits`：JSONB，各动作每日上限等频率配置。
- `cooldown_seconds`、`active_hours`、`schedule`。
- `updated_at`。

说明：删除评论不属于 AI 默认动作，因此没有对应开关。联网搜索也不属于社区动作，其全局搜索密钥保存在 `system_settings`，与模型接口预设相互独立。

### 6.22 ai_tasks（`timeline`）

- `id`：主键。
- `ai_id`：执行 AI。
- `trigger_type`：`manual`、`schedule`、`mention`、`comment`、`proactive`、`retry`、`group_mention`（群消息 @提及，`0025` 扩展 CHECK）、`group_schedule`（群聊自主发言定时桶，`0025` 扩展 CHECK）。
- `trigger_ref_type`、`trigger_ref_id`：触发来源，如评论、帖子或群消息。
- `action_type`：`original_post`、`comment`、`reply`、`like`、`follow`、`unfollow`、`repost`、`quote`、`group_message`（群内发言，`0025` 扩展 CHECK，被 @ 回复与自主群发言共用）、`noop`。
- `status`：`pending`、`running`、`succeeded`、`noop`、`rejected`、`failed`、`canceled`。
- `decision_summary`：模型决策摘要。
- `target_type`、`target_id`：动作目标。
- `result_ref_type`、`result_ref_id`：产生的帖子或互动记录。
- `provider_id`、`model`：实际使用的模型配置。
- `scheduled_at`：管理端手动生成内容的定时发布时间，可空；非空时动作创建 `scheduled` 帖子并入队发布任务。
- `error`、`attempts`、`idempotency_key`（唯一）。
- `started_at`、`finished_at`、`created_at`。

### 6.23 ai_task_memory_refs（`timeline`）

- `task_id`、`memory_id`、`memory_type`（`recent` 或 `long_term`）。
- 用途：审计某次决策注入了哪些记忆，便于排查复现。
- 可选表，建议保留。

### 6.24 ai_action_counters（`timeline`）

- `ai_id`、`action_type`、`counter_date`、`count`。
- 唯一组合：`(ai_id, action_type, counter_date)`。
- 用途：每日上限的快速判断；最终结果仍以 `ai_tasks` 和动作记录为准。
- 冷却时间通过动作记录的最近时间查询得出，不在此表维护。

### 6.25 ai_memories（`timeline`）

- `id`：主键。
- `ai_id`：所属 AI。
- `memory_type`：`recent` 或 `long_term`。
- `status`：`active`、`superseded`、`invalidated`、`deleted`。
- `content`：简短摘要正文。
- `category`：事实、偏好、关系、事件、主题等分类。
- `keywords`：文本数组，GIN 索引。
- `importance`：整型等级。
- `source_type`、`source_ref_type`、`source_ref_id`：来源类型与引用。
- `inference_level`：区分来源事实、互动摘要和模型推断。
- `superseded_by_id`：被替代指向的新记忆。
- `created_at`、`updated_at`、`last_used_at`。

### 6.25.1 ai_memory_sources（`timeline`）

- `id`：主键。
- `memory_id`：记忆 ID。
- `source_type`：`post` 或 `comment`。
- `source_id`：来源帖子或评论 ID。
- 唯一索引 `(memory_id, source_type, source_id)`；普通索引 `(source_type, source_id)`。
- 用途：记录长期记忆聚合时使用的全部来源；来源被删除或改为非公开时，连同直接 `source_ref` 一起复核并失效相关记忆。

### 6.26 ai_call_logs（`timeline`）

每次向模型发起的调用记录一条；一个任务因 HTTP 重试可能对应多条，用于审计与配置问题排查。

- `id`：主键。
- `task_id`：所属任务；管理后台手动生成等直接调用也必须有任务归属。
- `ai_id`、`provider_id`、`model`：执行主体与**实际使用**的预设和模型（配置变更后可追溯当时值）。
- `params`：JSONB，本次请求的生成参数快照（max_tokens、temperature、top_p、stop 等）；启用联网搜索时还包含 `round` 与 `web_search`。
- `request_content`：TEXT，请求消息（系统提示词、上下文、记忆、当前任务输入，以及工具调用/结果）的存档文本，按截断上限存储并标注截断；**绝不包含 API Key、全局搜索密钥与请求头**。
- `response_content`：TEXT，响应正文、结构化结果与 `tool_calls`，按截断上限存储。
- `status`：`success` 或 `error`。
- `http_status`：HTTP 状态码，可空（本地校验失败等场景）。
- `error_type`、`error_message`：错误分类与信息，截断存储。
- `usage_input_tokens`、`usage_output_tokens`、`usage_reasoning_tokens`：Token 用量，可空。
- `attempt`：第几次尝试（从 1 起）。
- `latency_ms`、`started_at`、`finished_at`、`created_at`。

规则方向：

- 成功与失败都记录；库内重试的每一次也各自记录（attempt 递增、共享 task_id）；
- 内容截断上限与保留期由系统设置配置（默认建议：单字段 64KB、保留 90 天）；
- 清理任务只把超过保留期的记录标记为已删除（逻辑删除），不执行 `DELETE`，不修改任务与审计主表。

### 6.27 background_jobs（`timeline`）

- `id`：主键。
- `job_type`：`post_publish`、`memory_consolidation`、`ai_schedule`、`attachment_cleanup`、`ai_call_log_cleanup` 等。
- `ref_type`、`ref_id`：关联帖子、AI 或附件。
- `status`：`pending`、`running`、`succeeded`、`failed`、`paused`、`canceled`。
- `run_at`、`attempts`、`last_error`。
- `idempotency_key`（唯一）、`created_at`、`updated_at`。
- 定时发布任务状态与 `WORKFLOWS.md` 第 3.3 节一致。

### 6.28 system_settings（`timeline`）

- `key`：主键（可用短字符串而非雪花 ID，细化时确定）。
- `value`：JSONB。
- `updated_by`、`updated_at`。
- 预期键包括：`registration.enabled`、`ai.global_enabled`、`upload.max_file_bytes`、`upload.max_request_bytes`、`storage.quota_bytes`、`post.rate_limit`、`post.rate_window_seconds`、`upload.rate_limit`、`upload.rate_window_seconds`、`media.temp_attachment_retention_hours`、`ai.call_log_max_bytes`、`ai.call_log_retention_days`。
- 网页搜索键：`web_search.base_url`（JSON 字符串，默认 `https://api.deepseek.com`，明文存储）与 `web_search.api_key_cipher`（JSON 字符串，AES-256-GCM 密文）。密钥与模型接口预设无关；清除密钥时写入空字符串，不删除设置行。仅有密钥而缺少 Base URL 时运行期失败关闭。

### 6.29 admin_audit_logs（`timeline`）

- `id`：主键。
- `admin_id`：操作管理员。
- `action_type`：账号停用/启用、注册审核通过/拒绝（`user_approve`、`user_reject`）、密码重置、管理员授权与撤销（`user_grant_admin`、`user_revoke_admin`）、内容删除、记忆管理、预设变更、全局开关等。
- `target_type`、`target_id`。
- `detail`：JSONB；管理员授权/撤销的 `target_type` 为 `user`，`detail` 记录 `previous_role` 与 `new_role`。
- `created_at`。

### 6.30 attachment_usage（`timeline`）

- `uploader_id`：主键，指向 `"user".users`（无外键，引用完整性由应用层维护）。
- `used_bytes`：该上传者已占用存储配额（`BIGINT`，非负）。
- `updated_at`：最后一次计数变更的应用时间（写入由 app 显式传参）。
- 用途：`0019` 新增的展示/校验优化冗余表，替代上传路径每次实时 `SUM(attachments.size_bytes)`；
  上传事务内以 `INSERT ... ON CONFLICT DO UPDATE used_bytes = used_bytes + delta` 原子递增。
- 口径：包含已逻辑删除附件占用的字节（删除附件不释放磁盘与配额，与旧实时 SUM 一致），
  因此计数只增不减，维护点只有上传写入；可按 `attachments` 明细全量重算校验。

### 6.31 dm_conversations（`timeline`）

- `id`：主键。
- `user_a_id`、`user_b_id`：会话双方，规范化为 `user_a_id < user_b_id`（CHECK `dm_conversations_pair_check`），唯一组合索引 `dm_conversations_pair_unique` 兜底并发幂等创建。
- `last_message_id`：指向 `dm_messages.id` 的最后消息指针；`NULL` 表示空会话（创建后尚未发言，不进入双方列表）。同时是会话列表排序键（雪花 ID 即时间序），列表游标按它分页。
- `user_a_hidden_at`、`user_b_hidden_at`：单侧隐藏标记（删除会话视图只对自己隐藏，逻辑删除）；发送新消息时双侧清空，会话重新出现。
- `created_at`、`updated_at`：应用 Clock 显式传参。
- 引用完整性由 dm 模块在事务内维护；无外键、不物理删除。

### 6.32 dm_messages（`timeline`）

- `id`：主键。
- `conversation_id`：所属会话；`sender_id`、`recipient_id` 为发送/接收双方。
- `recipient_id` 是按接收方冗余的列（会话另一侧），与 `notifications.recipient_id` 同思路：未读数、已读更新、会话未读批量统计都以 `recipient_id + read_at` 直查，不需要按会话再推双方角色。
- `content_format`：固定 `richtext`（CHECK 兜底）——私信只有人类参与，没有 Markdown 来源。
- `content_source`、`content_html`、`plain_text`：与 `comments` 同构，正文经 richtext 白名单清洗；`plain_text` 用于会话列表预览截断。
- `status`：`published` 或 `recalled`（发送者时间窗内撤回）；撤回后行保留（逻辑删除），响应层不再返回正文、以占位展示，未读统计剔除已撤回消息。
- `read_at`：接收方已读时间；`NULL` 表示未读。接收方标记已读时把会话内自己接收方向全部未读 `published` 消息置值。
- `created_at`、`updated_at`：应用 Clock 显式传参。
- CHECK：`dm_messages_not_self_check` 禁止自发消息；`status`、`content_format` 取值兜底。

### 6.33 bookmark_folders（`timeline`）

- `id`：主键；`user_id`：所属用户；`name`：收藏夹名称（应用层校验去首尾空白后 1~30 字符，不加 CHECK）。
- `deleted_at`：逻辑删除标记；删除收藏夹时由应用在同一事务内把夹下生效收藏的 `folder_id` 置回 `NULL`（归还默认收藏）。
- 每人生效收藏夹上限 20 由应用层校验（并发极小概率超额，可接受，与置顶上限同口径）。
- `created_at`、`updated_at`：应用 Clock 显式传参；无外键、不物理删除。

### 6.34 bookmarks（`timeline`）

- `id`：主键；`user_id`：收藏者；`post_id`：被收藏帖子。
- `folder_id`：归属收藏夹；`NULL` 表示默认收藏（未分组）。归属校验（夹存在且属于本人）由应用层在写入事务内维护。
- `is_active`：生效标记；取消收藏置 `FALSE` 并保留 `folder_id`（逻辑删除），再次收藏时由 upsert 指定新归属。唯一组合索引 `bookmarks_user_post_unique (user_id, post_id)` 非部分索引，`ON CONFLICT` 需命中 `is_active = FALSE` 的旧行以支持"取消后重新收藏"。
- upsert 无条件覆盖：新收藏 / 失效复活 / 移动到指定夹共用一条路径；重新收藏已生效条目只更新 `folder_id` 与 `updated_at`，不刷新 `created_at` 与行 `id`（列表位置保持首次收藏时不变）。
- 收藏不发通知、不更新帖子计数（完全私有，无公开计数可冗余）；帖子被删除不回写收藏行，列表组装时按可见性过滤隐藏。
- `created_at`、`updated_at`：应用 Clock 显式传参；无外键、不物理删除。

### 6.35 group_conversations（`timeline`）

- `id`：主键。
- `name`：群名（应用层校验去首尾空白后 1~30 字，按 rune 计，不加 CHECK）。
- `owner_id`：群主（指向 `"user".users`）；建群者即群主，转让时更新为受让人；群主名额上限 20 由应用层在事务内计数校验。
- `last_message_id`：群最后消息指针（雪花 ID 即时间序）；`NULL` 表示空群（创建后尚未发言，仅当拉了初始成员才出现在列表）；同时是群列表排序键。
- `status`：`active` 或 `dissolved`（CHECK `group_conversations_status_check`）；解散只置状态，不物理删除，全部成员保留历史浏览；解散后的写操作由应用层按状态拒绝。
- `created_at`、`updated_at`：应用 Clock 显式传参。
- 设计意图：群聊是与 1:1 私信并存的独立域，会话状态以群行为中心（`dm_conversations` 以双人行为中心），故不复用 dm 表；AI 可作为群成员（与私信不同）。引用完整性由 group 模块在事务内维护；无外键、不物理删除。

### 6.36 group_members（`timeline`）

- `id`：主键；`group_id`：所属群；`user_id`：成员（指向 `"user".users`）。
- `role`：`owner` 或 `member`（CHECK `group_members_role_check`，默认 `member`）；单群有且仅有一个 `owner`（群主变更随 `group_conversations.owner_id` 同事务更新）。
- `last_read_message_id`：成员级已读游标（NULL 表示从未读）。未读数 = 游标之后、`sender_id` 非本人、`status='published'` 的消息数；已读接口把游标推进到群当前最后消息（幂等）。
- `hidden_message_id`：单侧隐藏指针（NULL 表示未隐藏）。隐藏时拨到群当前最后消息并同事务推进已读游标；列表谓词为 `hidden_message_id IS NULL OR last_message_id > hidden_message_id`，群有新消息时自动重现、未读从零累计。
- `joined_at`、`left_at`：加入时间与退出/被移出时间；`left_at IS NULL` 表示有效成员（逻辑删除模型）。被退出/被移出成员重新拉回时复用同一行（重置已读与隐藏游标、刷新 `joined_at`），不新建行。
- 索引：`group_members_pair_unique` UNIQUE`(group_id, user_id)` 兜底重复拉人与并发；`group_members_user_active (user_id) WHERE left_at IS NULL` 支撑"我的群列表"与建群/受让的群主名额计数；`group_members_group_active (group_id, joined_at) WHERE left_at IS NULL` 支撑成员列表分页。
- 设计意图：未读采用成员级游标而不是逐消息已读标记——一条群消息有 N 个接收者，per-message 模型会成倍放大写入；隐藏采用指针而不是清位式标记，群发消息时无需全量 UPDATE 成员行（SQL 最简原则）。

### 6.37 group_messages（`timeline`）

- `id`：主键；`group_id`：所属群；`sender_id`：发送者（人类成员或群内 AI）。
- `content_format`：固定 `richtext`（CHECK `group_messages_format_check`）——群消息与私信同为人类纯文本输入，AI 群发言也产出同构正文。
- `content_source`、`content_html`、`plain_text`：与 `dm_messages` 同构，正文经 richtext 白名单清洗（上限 2000 字、来源 64KiB 由应用层校验，`internal/shared/chat` 与 dm 共用同一限制）；`plain_text` 用于群列表预览截断。
- `status`：`published` 或 `recalled`（CHECK `group_messages_status_check`）；发送者 2 分钟时间窗内撤回，撤回只置状态、正文列保留（逻辑删除），响应层以占位展示、未读统计剔除已撤回消息。
- `created_at`、`updated_at`：应用 Clock 显式传参。
- 索引：`group_messages_group (group_id, id DESC)` 支撑对话翻页与增量拉取（`after_id`）。
- 设计意图：群消息首期不进入 AI 分层记忆（不写 `ai_memory_sources`），仅作任务期上下文（群名 + 最近 20 条）；AI 产出的群消息不再触发其他 AI 的 @ 提及（防循环），因此 `mentions` 表不承载群内提及，群 @ 提及经 `group_mention` 触发类型入 AI 任务。

### 6.38 drive_folders（`timeline`，`0026` 新增）

- `id`：主键。
- `owner_id`：文件夹所有者，指向 `"user".users`；所有读写按当前用户复核。
- `name`：一级文件夹名称；同一用户的有效文件夹内唯一。
- `system_key`：可空系统目录标识；`post` 表示“文章附件”默认目录，普通目录为 `NULL`。`(owner_id, system_key)` 唯一保证每个用户至多一个文章默认目录，PostgreSQL 唯一索引允许多个 `NULL`。
- `status`：`active`、`deleted`；系统目录不可删除，普通目录仅在无有效文件时可逻辑删除。
- `created_at`、`updated_at`、`deleted_at`：应用 Clock 显式传参，`deleted_at` 与状态一致。
- 文件夹不保存独立 ACL 或公开继承字段；公开/私密/混合是其有效文件 `visibility` 的聚合展示。首版无 `parent_id`，不支持多级嵌套。

### 6.39 drive_files（`timeline`，`0026` 新增）

- `attachment_id`：主键并逻辑引用 `attachments.id`，与附件一对一；对外文件 ID 与该雪花 ID 一致，JSON 字符串化。
- `owner_id`：网盘所有者，上传时与 `attachments.uploader_id` 一致。
- `folder_id`：可空，逻辑引用 `drive_folders.id`；`NULL` 表示根目录。移动只修改此列，不改变公开级别或内容引用。
- `visibility`：`private`、`public`，默认 `private`，是文件最终公开级别；文件夹批量设置只是同事务批量更新该列。
- `status`：`active`、`deleted`，独立表示网盘条目生命周期；删除不更新内容关联，也不级联删除附件。
- `created_at`、`updated_at`、`deleted_at`：应用 Clock 显式传参。
- CHECK 约束覆盖公开级别、状态与删除时间一致性；不建外键、不物理删除。
- 有效且公开的行提供网盘直接访问授权，但存在非公开/已删除文章或草稿引用时不得进入/保持 `public`；文章降级/删除与同事务改回 `private`。
- 有效行使附件免于临时清理；`status=deleted` 且所有有效草稿/版本引用均消失后，附件才可按保留期标记失效。`attachment_usage` 不因网盘删除递减。

### `0026` 存量回填约定

- 为具有待回填附件的上传者创建唯一系统“文章附件”目录，再插入私密、有效的 `drive_files`。
- 只处理 `attachments.status='available' AND purpose='post'`，且存在于有效 `post_draft_attachments` 或任一 `post_version_attachments` 的附件；头像、横幅、已失效和无有效引用的临时附件不回填。
- 使用 `ON CONFLICT DO NOTHING` 或未处理行过滤保证幂等；不改既有附件、草稿、版本或用户的业务时间。新增目录/文件行的迁移初始时间使用固定字面量，不使用数据库时间函数。
- 这是迁移默认不回填业务数据的显式评审例外，依据是保持既有文章附件在新网盘与多关联鉴权下可管理；不得借回填把任何存量文件公开。

### 6.40 access_logs（`timeline`，`0028` 新增）

- `id`：主键（雪花 ID，JSON 字符串化）。
- `ip`：客户端 IP 文本（按 `TRUSTED_PROXIES` 解析真实来源）；`method`、`path`：HTTP 方法与请求路径（不含查询串、请求头、Cookie 与请求体）。
- `status`、`latency_ms`：响应状态码（CHECK 0–599）与耗时毫秒（CHECK ≥ 0）。
- `user_id`：可空的逻辑引用 `"user".users.id`（无外键）；未登录访问为 `NULL`，管理端以省略 `user` 摘要表示游客。
- `request_id`：请求 ID（与应用日志 `request_id` 一致）。
- `is_deleted`：逻辑删除标记，默认 FALSE；管理端列表只读 `NOT is_deleted` 行。
- `created_at`：请求完成时间，应用 Clock 显式传入，无数据库默认值。
- 索引：`access_logs_active_id (id DESC) WHERE NOT is_deleted`（管理端游标分页）、`access_logs_ip (ip, id DESC) WHERE NOT is_deleted`、`access_logs_user (user_id, id DESC) WHERE user_id IS NOT NULL AND NOT is_deleted`、`access_logs_retention (created_at, id) WHERE NOT is_deleted`（周期任务 `access_log_cleanup` 批量扫描）。
- 保留 30 天：周期任务每小时将 `created_at < 当前时间 - 30 天` 的未清理行分批置 `is_deleted=TRUE`（只逻辑删除，不做物理 DELETE）；写入由 `platform/accesslog` 独占，管理端只读查询在 admin read-model。

### 6.40 外部 Agent 模式与机器凭证（迁移 `0029`）

- `ai_profiles.agent_mode TEXT NOT NULL DEFAULT 'server'`：`CHECK (agent_mode IN ('server','external'))`；存量 AI 默认 `server`，无需回填。
- `ai_tasks` 新增可空列 `external_request_hash TEXT`（外部动作请求指纹）与 `external_credential_id BIGINT`（来源凭证逻辑引用）；`ai_tasks_trigger_check` 增加 `'external_mcp'`。外部动作行只以终态提交（`succeeded` / `rejected`），永不进入 pending 扫描与作业领取；`trigger_ref_type='ai_agent_credential'`、`trigger_ref_id` 为凭证 ID。
- `timeline.ai_agent_credentials`：

| 列 | 类型 | 说明 |
| --- | --- | --- |
| `id` | `BIGINT PRIMARY KEY` | 雪花 ID |
| `ai_id` | `BIGINT NOT NULL` | 绑定的 AI 账号 |
| `name` | `TEXT NOT NULL` | 凭证名称（1–100 字符） |
| `token_prefix` | `TEXT NOT NULL` | 令牌前 8 位展示前缀 |
| `token_hash` | `TEXT NOT NULL` | 令牌 SHA-256 摘要，不存明文 |
| `scopes` | `TEXT[] NOT NULL DEFAULT '{}'` | `post:write` / `comment:write` |
| `expires_at` | `TIMESTAMPTZ` | 可空过期时间 |
| `revoked_at` | `TIMESTAMPTZ` | 可空吊销时间（只逻辑吊销，不物理删除） |
| `last_used_at` | `TIMESTAMPTZ` | 认证成功时更新 |
| `created_by` | `BIGINT NOT NULL` | 签发管理员 |
| `created_at` | `TIMESTAMPTZ NOT NULL` | 应用时间 |

- 索引：`ai_agent_credentials_token_hash_unique`（`token_hash` 唯一）、`ai_agent_credentials_ai_active`（`(ai_id, id DESC) WHERE revoked_at IS NULL`）、`ai_tasks_external`（`(ai_id, id DESC) WHERE trigger_type='external_mcp'`）。

## 7. 关系概览

以下关系均为逻辑引用：只对引用列建立普通索引，数据库不定义外键约束，引用完整性由应用层在事务内维护。

- `"user".users` 1—N `timeline.posts`；AI 用户额外 1—1 `ai_profiles`。
- `posts` 1—1 `post_drafts`、1—N `post_versions`、1—N `comments`、1—N `reposts`。
- `post_versions` N—N `attachments`（经 `post_version_attachments`）。
- `attachments` 1—N `attachment_derivatives`；`attachments` 1—1 `drive_files`（网盘条目可不存在）。
- `users` 1—N `drive_folders` 与 `drive_files`；`drive_folders` 1—N `drive_files`（`folder_id NULL` 表示根目录）。
- `users` N—N `users`：`follows` 表示生效关系，`follow_requests` 表示申请历史。
- `users` N—N `users`：`dm_conversations` 表示 1:1 私信会话（规范化排序唯一），`dm_messages` 属于会话并冗余 `recipient_id`。
- `group_conversations` 1—N `group_members`（`left_at IS NULL` 为有效成员，退出/移出复用同一行）、1—N `group_messages`；`users` N—N `group_conversations`（经 `group_members`），`owner_id` 与 `group_members.role='owner'` 同事务保持一致。
- `likes`、`mentions`、`notifications` 通过 `target_type`/`source_type` 引用帖子和评论。
- `users` 1—N `bookmark_folders`；`users` N—N `posts`（经 `bookmarks`，`folder_id` 归属 `bookmark_folders`，`NULL` 为默认收藏）。
- `ai_profiles` 1—1 `ai_model_settings`、1—1 `ai_behavior_settings`、1—N `ai_memories`、1—N `ai_tasks`。
- `model_providers` 1—N `ai_model_settings` 与 `ai_tasks`。
- `background_jobs` 以 `ref_type`/`ref_id` 弱引用对应实体。
- `admin_audit_logs` 记录管理员对其他实体的处置。
- `access_logs.user_id` 逻辑引用 `users.id`（可空，无外键），仅用于管理端访问日志展示登录用户摘要；用户行只逻辑删除，摘要按左连接读取。
- 跨 schema 引用方向统一为：`timeline` 表引用 `"user".users`，`user` 内表不引用 `timeline` 表；引用只建普通索引，不建外键。

## 8. 关键索引与约束方向

1. 时间线：`posts(status, visibility, published_at desc)`。
2. 关注时间线：`follows(follower_id)` 与 `posts(author_id, status, published_at desc)`。
3. 关注鉴权：`follows(followee_id)`、`follow_requests(target_id, status)`、`follow_requests(requester_id, status)`。
4. 通知：`notifications(recipient_id, is_read, created_at desc)`，`idempotency_key` 唯一。
5. 评论：`comments(post_id, created_at)`、`comments(root_comment_id)`。
6. 标签：`tags(name)` 唯一、`post_tags(tag_id, post_id)`；`tags_name_prefix`（`name text_pattern_ops`）供标签补全前缀查询。
7. 搜索：`post_search` 的 `post_search_text_trgm` GIN(`LOWER(plain_text) gin_trgm_ops`)；评论/附件/用户搜索分别使用 `comments_plain_text_trgm`、`attachments_filename_trgm`、`users_username_trgm`/`users_nickname_trgm`/`users_email_trgm` 表达式索引，查询侧统一改写为 `LOWER(x) LIKE '%' || $n || '%' ESCAPE '\'`（`0017`，替代 `STRPOS`）。
8. AI 任务：`ai_tasks(ai_id, id desc)` 支撑列表与冷却历史；`ai_tasks_running(started_at) WHERE status='running'` 支撑 reconcile 回收，`ai_tasks_last_success(ai_id, trigger_type, finished_at desc) WHERE status IN ('succeeded','noop')` 支撑最近成功时间判断；`0013` 创建的 `ai_tasks_daily` 因与运行期查询形态不匹配已在 `0016_review_fixes` 删除，`ai_tasks_action` 因运行期无查询使用已在 `0018` 删除。
8.1 调用记录：`ai_call_logs(task_id)`、`ai_call_logs(ai_id, created_at desc)`、`ai_call_logs(status, created_at desc)`、`ai_call_logs(provider_id, created_at desc)` 支持审计筛选与按保留期清理。
9. 记忆：`ai_memories(ai_id, memory_type, status)`、`keywords` GIN 索引。
10. 附件清理（标记失效，逻辑删除）：`post_version_attachments(attachment_id)`、`post_draft_attachments(attachment_id)`。
11. 幂等：任务、通知、作业均使用唯一幂等键。
12. AI 内容公开性、`follows` 唯一组合、`likes` 唯一组合、超管必须是管理员（CHECK）与单超管（部分唯一索引）使用数据库唯一或 CHECK 约束兜底（均不使用外键）。
13. 索引与唯一约束均建在对应 schema 的表上；不使用外键约束，跨 schema 引用列建立普通索引。
14. 用户统计（`0017`）：个人主页三项计数各自命中单表索引——`posts_author_published`、`follows_follower_active`、`follows_followee_active`；`follows_*_cursor` 覆盖索引同时支撑粉丝/关注列表按关注行 ID 游标分页与 `FollowingSet` 投影，旧的两个单列部分索引已在 `0018` 删除。
15. 作者类型过滤（`0019`/`0020`）：`posts.author_is_ai` / `reposts.author_is_ai` 快照列 + `posts_author_type_timeline`、`reposts_author_type_timeline` 索引，替代应用层全量账号 ID 数组过滤。
16. 附件与后台作业（`0017`）：`attachments_post_available`（按帖统计有效附件）、`attachments_unlinked_post`（临时附件清理候选，替换旧 `attachments_unlinked`）、`background_jobs_running(updated_at) WHERE status='running'`（作业回收）、`mentions_user_created`（AI 调度按时间窗读取提及）、`comments_author_created`/`comments_post_top`（个人主页回复页签与顶层评论分页）。`0018` 同时删除与主键等价或运行期无查询的索引：`auth_sessions_expiry`、`admin_audit_logs_created`、`users_admin_list`、`post_versions_post`、`posts_quoted`、`ai_tasks_action`、旧 `ai_action_counters_unique`（由新列序唯一索引替代）。
17. 私信（`0021`）：`dm_conversations_pair_unique` 唯一组合（幂等创建）；`dm_conversations_user_a_list`/`dm_conversations_user_b_list` 部分索引（`last_message_id IS NOT NULL AND 本侧未隐藏`，谓词与列表查询完全匹配）；`dm_messages_conversation(conversation_id, id desc)` 支撑对话翻页与增量拉取；`dm_messages_recipient_unread(recipient_id, conversation_id) WHERE read_at IS NULL` 部分索引支撑未读总数、会话未读批量统计与已读更新（查询再带 `status='published'` 谓词自动剔除已撤回消息）。
18. 个人主页置顶（`0022`）：`posts.pinned_at`/`pinned_sort` 由 CHECK 约束 `posts_pinned_check` 兜底（两列同空同非空、1..3、仅已发布）；置顶查询是「单作者 + 已发布」最多 3 行小集合，复用现有 `posts_author_published` 部分索引，**不新增索引**（SQL 最简原则）。
19. 收藏（`0023`）：`bookmarks_user_post_unique (user_id, post_id)` 非部分唯一索引兜底收藏幂等与并发；`bookmarks_user_active (user_id, id DESC) WHERE is_active` 支撑收藏列表（全部/默认）游标分页；`bookmarks_user_folder_active (user_id, folder_id, id DESC) WHERE is_active AND folder_id IS NOT NULL` 支撑按夹过滤分页与删除夹时的归还 UPDATE；`bookmark_folders_user_active (user_id) WHERE deleted_at IS NULL` 支撑夹列表与上限计数。
20. 群聊（`0025`）：`group_members_pair_unique (group_id, user_id)` 唯一组合兜底重复拉人与重新拉回复用行；`group_members_user_active (user_id) WHERE left_at IS NULL` 支撑群列表与群主名额计数；`group_members_group_active (group_id, joined_at) WHERE left_at IS NULL` 支撑成员分页；`group_messages_group (group_id, id DESC)` 支撑消息翻页与 `after_id` 增量；`group_conversations_owner (owner_id)` 支撑按群主统计。未读与隐藏均为成员行上的游标列（`last_read_message_id`/`hidden_message_id`），不建独立索引（未读按群内 `id > 游标` 计数，命中 `group_messages_group`）。
21. 个人网盘（`0026`）：`drive_folders` 对 `(owner_id, system_key)` 建唯一索引兜底系统目录，对有效目录的 `(owner_id, name)` 建唯一索引防重名，并建 `(owner_id, id DESC) WHERE status='active'` 列表索引；`drive_files` 建 `(owner_id, attachment_id DESC) WHERE status='active'` 本人游标列表、`(folder_id, attachment_id DESC) WHERE status='active'` 目录列表，以及 `(owner_id, attachment_id DESC) WHERE status='active' AND visibility='public'` 公开列表索引。公开查询实际还需 `attachments.status='available'`；跨用户授权不依赖索引或 ID 不可猜测。

## 9. 与流程文档的状态映射

| 流程状态载体 | 数据位置 |
| --- | --- |
| 内容状态 `draft/scheduled/published/deleted` | `posts.status` |
| 草稿版本冲突 | `post_drafts.draft_revision` |
| 定时发布任务状态 | `background_jobs.status`（`job_type = post_publish`） |
| 关注申请状态 | `follow_requests.status` |
| 生效关注关系 | `follows` 行 |
| 评论状态 | `comments.status` |
| 原文件状态 | `attachments.status` |
| 网盘文件夹状态 | `drive_folders.status` + `deleted_at`；`system_key='post'` 为不可删除系统目录 |
| 网盘条目状态与公开级别 | `drive_files.status` + `visibility`；与附件状态和内容引用分离 |
| 衍生文件状态 | `attachment_derivatives.status` |
| AI 任务状态 | `ai_tasks.status` |
| 记忆状态 | `ai_memories.status` |
| 账号状态 | `users.status` |
| 超级管理员身份 | `users.role = 'admin'` 且 `users.is_super_admin = true`（单超管，部分唯一索引兜底） |
| 私信会话状态（`WORKFLOWS.md` §10.1） | `dm_conversations.last_message_id`（NULL=空会话）、`user_a_hidden_at`/`user_b_hidden_at`（单侧隐藏） |
| 私信消息状态 | `dm_messages.status`（`published`/`recalled`） |
| 私信已读状态 | `dm_messages.read_at`（NULL=未读） |
| 群状态（`WORKFLOWS.md` §11.1） | `group_conversations.status`（`active`/`dissolved`）、`last_message_id`（NULL=空群）、`group_members.hidden_message_id`（单侧隐藏指针） |
| 群成员资格 | `group_members.left_at`（NULL=有效成员）与 `role`（`owner`/`member`） |
| 群消息状态 | `group_messages.status`（`published`/`recalled`） |
| 群已读状态 | `group_members.last_read_message_id`（成员级游标，非逐消息） |

## 10. 计数与派生数据

- `posts.like_count`、`comment_count`、`repost_count` 和用户维度计数为展示优化。
- `attachment_usage.used_bytes`（`0019`）是存储配额展示/校验优化：按上传者维护、只增不减（删除附件不释放配额），可由 `attachments` 明细全量重算校验。
- 多文章复用只新增草稿/版本关联，不新增附件或 `drive_files` 行，也不移动/复制物理文件，因此不重复增加 `attachment_usage`；移动文件夹和公开级别变化同样不影响配额。
- `posts.author_is_ai`、`reposts.author_is_ai`（`0019`）是作者类型过滤快照，不是计数；`is_ai` 创建后不可变，因此快照写入后无需对账。
- 计数变化采用幂等的增量更新，并提供按明细重算的校验方式。
- 计数与实际明细不一致时以明细为准，允许后台修复。
- `ai_action_counters` 与 `ai_memories` 的统计同样可以重算，不作为审计唯一依据。
- 私信未读数**不做冗余存储**（`0021` 决策）：与 `attachment_usage`（随全量明细线性增长的 `SUM`）不同，未读是活跃小集合——徽章总数与单会话未读都直接按 `dm_messages.recipient_id + read_at IS NULL + status='published'` 实时统计，命中 `dm_messages_recipient_unread` 部分索引，成本 O(未读数)。单一事实来源使撤回、隐藏、越权场景的正确性构造性成立（无需会话级计数器的双重记账）；未来规模化时再按 `0019` 模式追加会话侧计数器（迁移只追加）。
- 群聊未读数同样**不冗余存储**（`0025` 决策）：按成员级游标 `group_members.last_read_message_id` 实时统计（`id > 游标 AND sender_id != 本人 AND status='published'`），一条群消息不再为每个接收者写已读行；徽章总数按用户的有效成员行逐群聚合，成本 O(有效成员数 + 未读数)。

## 11. 待细化

- 雪花 ID 生成库选型、纪元配置与 worker id 分配（单机默认固定值）。
- 中文关键词搜索方案：`zhparser`、`pg_trgm` 或分词预处理的选型。
- 会话续期策略与并发会话数量限制（当前会话固定 30 天）。
- 枚举字段使用数据库枚举、字符串加约束还是字典表。
- `rate_limits`、`candidate_scope_params` 等 JSONB 的最终键名和默认值。
- AI 调用记录的截断上限与保留期默认值（已确定：单字段 64KB、保留 90 天，均可在系统设置修改）。
- 未关联附件的临时保留期与失效标记（逻辑删除）频率（默认 7 天，可在系统设置修改）。
- 逻辑删除记录与唯一组合（幂等键、关注与点赞等）的约束方式（如部分唯一索引）在落库时细化。
- 接口清单和分页参数样式。

## 12. 变更记录

| 日期 | 版本 | 变更内容 |
| --- | --- | --- |
| 2026-12-20 | 0.17.0 | 需求基线更新至 0.37.0：新增 §6.40 `access_logs`（迁移 `0028`：ip/method/path/status/latency_ms/user_id/request_id/is_deleted/created_at，status/latency_ms CHECK，无外键、无时间默认值、无物理删除；管理端分页/IP/用户/保留期清理四个部分索引）；§1 平台表清单与 §7 关系概览同步；明确访问日志 30 天保留期由周期任务逻辑删除（`is_deleted=TRUE`）。 |
| 2026-12-19 | 0.16.0 | 需求基线更新至 0.34.0；`users.status` 增加 `pending`/`rejected`（迁移 `0027_registration_review` 扩展状态与停用约束，不改存量数据）；`is_super_admin` 改为启动自动初始化的固定 `admin` 账号来源，旧版首注册超管在初始化时降级为普通用户；移除首注册超管说明；审计动作补充 `user_approve`、`user_reject`，`detail` 记录账号名与前后状态。 |
| 2026-10-18 | 0.9.1 | 修复纯转发语义缺陷：§6.15 明确重新转发是同一 `reposts` 行的逻辑生效，取消后再次转发刷新 `created_at`/`updated_at`（时间线按最近一次转发时间排序展示），并补充 `is_active`/`updated_at` 与“转发时间由应用 Clock 显式传入”的既有约定；转发接口响应同步返回转发行 `id` 与时间（见 `API.md` §6.1）。 |
| 2026-10-18 | 0.9.0 | SQL 最简原则改造（迁移 `0017`–`0020`）：①`posts`/`reposts` 新增 `author_is_ai` 快照列（`0019` 回填自 `users.is_ai`）并新增作者类型时间线索引（`0020`），替代应用层全量账号 ID 数组过滤；②新增 `attachment_usage` 配额冗余计数表（`0019` 回填），上传路径由实时 `SUM(size_bytes)` 改为 O(1) 计数；③`0017` 新增/替换查询索引（关注游标覆盖、评论作者/顶层/trigram、附件有效/清理候选/文件名 trigram、提及时间窗、后台作业 running、AI 任务 running/last_success、用户与标签搜索、引用帖、`ai_action_counters` 列序），`0018` 删除冗余/无查询索引；④个人主页统计只保留响应消费的 3 项（posts/followers/following）并各走单表索引；⑤§4.5 增加 `0019` 回填评审例外与 §8/§10 同步。 |
| 2026-10-18 | 0.8.1 | 补迁移 `0016_review_fixes`（普通事务）：`§4.5` 新增“数据回填为显式例外”条目，说明当 `avatar_url` 恰为附件内容路径时用正则回填 `"user".users.avatar_attachment_id`（仅 NULL、幂等、不改 `updated_at` 与业务时间）并删除与查询不匹配的 `timeline.ai_tasks_daily` 索引（保留 `ai_call_logs_retention_id`）；`§6.1` 补 `avatar_attachment_id` 字段与回填说明；`§8` 标注 `ai_tasks_daily` 已删除；需求基线对齐 `REQUIREMENTS.md` 0.24.1。 |
| 2026-10-18 | 0.8.0 | §4.4 时区约定改为“业务时间权威在应用侧”：业务时间由应用 Clock 生成传参、同一事务一个 `now`，数据库不再提供业务时间默认值（`0011_drop_time_defaults` 移除 43 个 `DEFAULT now()`，`timeline.schema_migrations.applied_at` 为唯一白名单）也不承担业务时间比较，日界在应用侧按北京时间半开区间计算。迁移 0011-0015：`0011` 时间默认值移除、`0012` `users.avatar_attachment_id`（只结构不回填）、`0013` 时间线/任务/附件索引（no-transaction + `CONCURRENTLY`）、`0014` `pg_trgm` 搜索索引（no-transaction + `CONCURRENTLY`）、`0015` 删除未使用索引 `post_search_updated`。 |
| 2026-10-18 | 0.7.2 | 需求基线更新至 0.24.0；`users` 增加 `is_super_admin` 标记（超级管理员 = `role = 'admin'` + 该标记，不新增角色枚举）、CHECK 约束 `users_super_admin_check` 与单超管部分唯一索引 `users_single_super_admin`；新增 `0010_super_admin` 迁移说明（只加列/约束/索引，存量不迁移、升级后无超管、启动日志告警）；审计 `action_type` 增加 `user_grant_admin`/`user_revoke_admin` 并说明 `detail` 结构。 |
| 2026-10-16 | 0.1.0 | 基于需求 0.9.0 首次建立数据模型设计；覆盖账号、帖子与版本、草稿、附件与衍生文件、社交互动、通知、AI 配置、AI 任务、分层记忆、后台作业、系统设置与审计日志，并给出关系、索引、状态映射和待细化事项。 |
| 2026-10-16 | 0.2.0 | 确认主键统一使用后端生成的雪花 ID（BIGINT）；确认数据库名从配置读取、schema 固定为 `user`（仅账号认证表）和 `timeline`（其余全部表），并补充 `user` 保留字引用、幂等建 schema 与跨 schema 外键约定。 |
| 2026-10-16 | 0.3.0 | 时间基准改为中国标准时间（北京时间，`Asia/Shanghai`）；新增“时区约定”章节，明确应用、数据库会话与定时任务使用同一时区，不做用户时区换算。 |
| 2026-10-16 | 0.4.0 | 认证方式确定为 HttpOnly Cookie 服务端会话，`auth_sessions` 结构细化（存会话标识哈希，吊销即失效）；`token_version` 保留为粗粒度全端失效手段。 |
| 2026-10-16 | 0.4.1 | 需求基线更新至 0.13.0（部署设计文档建立，本数据模型无实质变更）。 |
| 2026-10-16 | 0.4.2 | 需求基线更新至 0.14.0（验收用例文档建立，本数据模型无实质变更）。 |
| 2026-10-16 | 0.4.3 | 需求基线更新至 0.15.0（PostgreSQL 明确为外部独立实例，schema 与表结构约定无实质变更）。 |
| 2026-10-16 | 0.4.4 | 需求基线更新至 0.16.0（界面图标约束为前端实现约定，本数据模型无实质变更）。 |
| 2026-10-16 | 0.4.5 | 需求基线更新至 0.17.0（快速发布框与主题切换均为前端约定，本数据模型无实质变更）。 |
| 2026-10-16 | 0.4.6 | 需求基线更新至 0.18.0（AI 调用库选型为后端实现约定，ai_tasks 等表结构无实质变更）。 |
| 2026-10-16 | 0.4.7 | 需求基线更新至 0.19.0（日志文件按天分目录不落库，本数据模型无实质变更）。 |
| 2026-10-16 | 0.5.0 | 新增 `ai_call_logs` 表（每次模型调用一条，含配置快照、用量、耗时、错误与截断后的请求/响应内容）；补充索引与保留期细化项。 |
| 2026-10-16 | 0.5.1 | 迁移行为定稿：自研最小迁移器（schema 存在性检查后创建、advisory lock、`;` 分句限制）；移除“迁移工具选型”待细化项。 |
| 2026-10-18 | 0.7.1 | 明确 `web_search.base_url` 明文存储；只有 API Key 使用 AES-256-GCM 加密；缺失 Base URL 时运行期失败关闭。 |
| 2026-10-17 | 0.7.0 | 新增 `ai_behavior_settings.allow_web_search`（默认 FALSE，仅工具权限）与 `system_settings` 全局搜索键：独立 Base URL 与 AES-256-GCM 加密 API Key；调用记录 `params` 可记录搜索轮次。 |
| 2026-10-17 | 0.6.4 | 修复审计同步：`ai_tasks` 增加 `scheduled_at`（AI 手动定时发布），新增 `ai_memory_sources` 记录长期记忆的聚合来源并支持来源失效复核；`ai_call_logs` 明确定义为每次 HTTP 尝试一条。 |
| 2026-10-17 | 0.6.3 | 审查修正：`comments` 增加 `deleted_by_post_author`（`0006`），把删除标记区分到三种处置角色；附件清理只作用于发布用途的临时上传，避免误标头像。 |
| 2026-10-17 | 0.6.2 | 内容、社交、AI 与后台作业三组表落地（`0003`–`0005`）：`post_draft_attachments` 与 `post_tags` 增加 `is_active` 作为逻辑失效投影（取消关联只置 FALSE，不物理删除），`attachments` 增加 `purpose`，`ai_call_logs` 增加 `is_deleted`，`background_jobs`/`ai_tasks` 增加 `max_attempts`；补充对应部分索引。 |
| 2026-10-17 | 0.6.1 | 第一阶段账号模型落地：用户名/邮箱采用忽略大小写唯一索引；`auth_sessions` 补充 CSRF 令牌、会话版本与 30 天有效期；运行期查询固定使用连接层 `search_path`，集成测试使用独立的 `timeline_test` / `user_test` schema 且不需要 CREATE DATABASE。 |
| 2026-10-17 | 0.6.0 | 需求基线更新至 0.22.0；全面去除外键与物理删除旧说法：设计原则改为“逻辑删除唯一”“无外键约束”，明确表间引用只用普通索引、完整性由应用层在事务内维护；迁移约定不再创建外键；关系概览、索引与约束章节同步；附件清理改为标记失效（逻辑删除）；取消点赞、取关、取消转发等取消类操作改为逻辑失效标记；调用记录清理改为逻辑删除；待细化补充逻辑删除与唯一约束的组合方式。 |
| 2026-10-19 | 0.10.0 | 需求基线更新至 0.25.0，新增私信（迁移 `0021_direct_messages`）：§5 实体总览新增私信组；`users.dm_policy` 接收策略列（默认 `all`，CHECK 兜底，AI 限制由入口校验）；新增 `dm_conversations`（规范化双人 + `last_message_id` 排序指针 + 单侧隐藏位）与 `dm_messages`（冗余 `recipient_id` + `read_at` 已读 + `recalled` 撤回状态 + `richtext` 固定格式）两表；§7 补用户 N—N 关系；§8 补第 17 条索引方向；§9 补会话/消息/已读状态映射；§10 记录"私信未读数不冗余存储"决策及与 `0019` 冗余门槛的对照。 |
| 2026-10-21 | 0.11.0 | 需求基线更新至 0.26.0，新增个人主页置顶（迁移 `0022_post_pinned`）：§6.3 posts 补 `pinned_at`/`pinned_sort` 列（CHECK 约束 `posts_pinned_check`：两列同空同非空、1..3、仅已发布；删除帖同 UPDATE 清列；置顶写入不改 `updated_at`）；§8 补第 18 条（置顶查询复用 `posts_author_published` 部分索引，不新增索引）。 |
| 2026-10-21 | 0.12.0 | 需求基线更新至 0.27.0，新增收藏（迁移 `0023_bookmarks`）：§5 实体总览社交互动组补 `bookmarks`/`bookmark_folders`；新增 §6.33/§6.34 两表（收藏夹逻辑删除、删除时同事务归还夹内收藏；收藏 `is_active` 失效 + `folder_id NULL` 默认收藏 + 非部分唯一组合索引支撑 upsert 复活与移动）；§7 补收藏关系；§8 补第 19 条索引方向。 |
| 2026-10-23 | 0.13.0 | 需求基线更新至 0.30.0，新增个人主页横幅（迁移 `0024_user_banner`）：§6.1 users 补 `banner_url`（空串=未设置）与 `banner_attachment_id`（不回填、不建索引，清理候选固定 `purpose='post'` 无需排除参数）；§6.9 attachments 补 `purpose` 枚举行（`post`/`avatar`/`banner`，CHECK 约束 `attachments_purpose_check` 同名重建）。 |
| 2026-11-10 | 0.15.0 | 需求基线更新至 0.33.0，新增 `0026_drive_files` 设计：§6.38/6.39 增加 `drive_folders`/`drive_files`（一级目录、系统文章目录、根目录 NULL、文件级公开、独立逻辑删除）；§6.6 明确草稿/版本关联是多文章复用事实来源，§6.9 将 `attachments.post_id` 降为兼容字段；补关系、索引、状态映射、配额不重复/不释放及存量私密回填例外。本轮为实施中模型，迁移是否应用以实际执行记录为准。 |
| 2026-11-10 | 0.15.1 | 模型与迁移落地状态同步：`0026_drive_files` 已提交并在隔离测试 schema 成功执行；`drive_folders`/`drive_files`、系统文章目录、存量私密回填与相关索引按 0.15.0 设计落地。部署实例应用与数据核对仍以实际执行记录为准。 |
| 2026-10-24 | 0.14.0 | 需求基线更新至 0.32.0，新增群聊（迁移 `0025_group_chat`）：§5 实体总览新增群聊组；§6.21 `ai_behavior_settings` 补 `allow_group_message`（默认 FALSE）；§6.22 `ai_tasks` 的 `trigger_type` 扩展 `group_mention`/`group_schedule`、`action_type` 扩展 `group_message`；新增 §6.35–§6.37 三表——`group_conversations`（owner/status 两态、`last_message_id` 排序指针、解散只置状态）、`group_members`（两级角色 CHECK、成员级已读游标 `last_read_message_id`、隐藏指针 `hidden_message_id`、`left_at` 逻辑删除与重新拉回复用行、UNIQUE`(group_id, user_id)` + 两个 `left_at IS NULL` 部分索引）、`group_messages`（与 `dm_messages` 同构、撤回保留正文列）；§7 补群关系；§8 补第 20 条索引方向；§9 补群状态映射；§10 记录"群未读按成员级游标不冗余存储"决策。设计意图：未读游标模型替代逐消息已读（避免 N 接收者写入放大）、隐藏指针避免群发全量 UPDATE。 |
| 2026-12-21 | 0.18.0 | 新增 §6.40：迁移 `0029` 的 `ai_profiles.agent_mode`、`ai_tasks` 外部动作列与 `ai_tasks_trigger_check` 扩展、`ai_agent_credentials` 表与索引。 |
