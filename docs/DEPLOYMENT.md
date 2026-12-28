# Timeline Docker 单机部署

> **文档状态**：部署基线，与当前实现同步  
> **文档版本**：0.5.1  
> **最近更新**：2026-12-28  
> **需求基线**：[`REQUIREMENTS.md`](REQUIREMENTS.md) 0.39.1  
> **关联文档**：[接口设计](API.md)、[数据模型设计](DATA_MODEL.md)、[验收用例](ACCEPTANCE.md)  
> **用途**：部署脚本与 Compose 实现、运维操作和验收用例的依据

## 1. 维护说明

1. 本文档描述部署结构与运维约定；`Dockerfile`、`docker-compose.yml`、`.env.example`、`deploy/scripts/` 已按本文档落地。文档与文件不一致时，先以实际文件为准修正本文档，再检查需求基线。
2. 部署形态变化（新增容器、拆分服务、改用对象存储等）必须先更新 `REQUIREMENTS.md` 第 17 章，再更新本文档。
3. 每次更新同步版本、日期和文末变更记录。

## 2. 部署目标与约束（来自需求基线）

1. 单机 Docker 部署；**本部署只包含应用容器**（Go 后端 + 前端静态资源托管 + AI 后台任务能力）。
2. 前端在构建时编译，由 Go 后端直接托管，同源访问，不使用独立前端或 Nginx 容器。
3. **PostgreSQL 为独立实例**（另行部署的容器或独立主机），不属于本部署的 compose、镜像和生命周期；应用只通过连接配置访问。
4. 附件存本部署的本地持久化卷；PostgreSQL 数据由数据库实例自行管理；两边必须配套备份。
5. 数据库名从配置读取（`DB_NAME`），schema 固定为 `user` 与 `timeline`。
6. 全系统时区 `Asia/Shanghai`，数据库会话与应用一致。
7. 单应用实例，不拆分独立 worker；任务状态持久化在数据库，重启可恢复。
8. 数据库迁移由应用发布流程管理，迁移对象是外部数据库实例。
9. 非公开附件不能通过免鉴权静态路径访问；上传目录不作为静态站点目录暴露。
10. 提供健康检查、日志、备份说明；容器重建后数据不丢失。
11. **服务器时钟必须 NTP 同步**：应用侧时钟是业务时间权威（写库时间、定时发布触发、作业租约/退避、日界统计），数据库不提供业务时间默认值。宿主机必须运行 `chrony`、`systemd-timesyncd` 等时间同步服务并保持正常；容器使用宿主机内核时钟，无需在容器内单独配置 NTP。时钟漂移会直接改变业务时间与任务触发时间，属于部署阻断项。

## 3. 镜像设计

### 3.1 应用镜像（多阶段构建）

| 阶段 | 基础镜像 | 任务 |
| --- | --- | --- |
| 前端构建 | `node:22-alpine` | 安装依赖、执行 Vue 前端构建，产出静态产物 |
| 后端构建 | `golang:1.25-alpine` | 编译 Go 二进制；通过 `go:embed` 将前端产物嵌入二进制 |
| 运行镜像 | `alpine:3.20`（锁定版本） | 仅含二进制、ffmpeg、tzdata、CA 证书 |

运行镜像要求：

1. 安装 `ffmpeg`：视频封面提取的后台任务依赖它；同时需要 `tzdata` 保证 `Asia/Shanghai` 时区可用，并安装 CA 证书供模型接口 HTTPS 调用。
2. `CGO_ENABLED=0` 静态编译；可执行文件包含前端静态资源，镜像内不需要单独的 `dist` 目录。
3. 以非 root 用户运行（固定 UID/GID `10001`）。镜像内预创建 `/data/uploads` 与 `/data/logs` 并 `chown 10001:10001`，宿主机绑定目录由 `prepare.sh` 准备。
4. 构建参数 `APP_VERSION`（默认 `dev`）通过 `-ldflags "-X main.appVersion=${APP_VERSION}"` 注入二进制；Compose 的 `build.args.APP_VERSION` 取 `IMAGE_TAG`，启动日志输出 `version` 字段，便于确认实际运行版本。
5. 运行镜像基础版本在 Dockerfile 中锁定，不使用 `latest`。
6. 备选方案：如 ffmpeg 的 codec 兼容性在 alpine 上有问题，改用 `debian:*-slim` 基础镜像，其余不变。
7. 前端构建参数 `NPM_REGISTRY`（默认 `https://registry.npmmirror.com`）用于把 `package-lock.json` 的下载源替换为该 registry；本地/国内构建默认镜像，GitHub CI 传 `https://registry.npmjs.org` 规避镜像 502/504。仅影响构建阶段的依赖下载，不改变运行时。

### 3.2 数据库（外部独立实例，不属于本镜像与 compose）

1. 数据库**不包含在本部署的 compose 中**，不由本部署创建、停止、升级或迁移数据目录。
2. 建议使用官方 `postgres` 镜像并锁定主版本（如 16 或 17），但该选择由数据库实例的管理方决定，不影响应用代码。
3. 数据库本身与数据库账号需要**预先创建并授权**（`DB_NAME`、`DB_USER`、`DB_PASSWORD`）；应用迁移只创建两个 schema 和表结构，不创建数据库实例。
4. 数据库的数据目录、参数调优与实例级备份策略由该实例的管理方负责；本系统在第 8 章给出配套的 `pg_dump` 备份与恢复建议。
5. 应用镜像不包含 PostgreSQL 服务；数据库实例不包含应用业务代码或迁移产物。

## 4. Compose 结构

目录布局（仓库根目录）：

```
├── Dockerfile
├── docker-compose.yml
├── .env.example
├── .github/
│   └── workflows/
│       └── ci.yml            # Go 测试/vet、PostgreSQL 集成、前端测试/构建、应用镜像构建
├── deploy/
│   ├── data/
│   │   ├── uploads/         # 附件与衍生文件，首次部署前由 prepare.sh 创建并赋权
│   │   └── logs/            # 应用日志，按天目录（yyyyMMdd）自动创建
│   └── scripts/
│       ├── prepare.sh       # 创建并授权数据目录（可重复执行）
│       ├── backup.sh
│       └── restore.sh
└── ...
```

GitHub Actions 将默认 Go 测试与静态检查、前端 Vitest/类型检查/生产构建、真实 PostgreSQL 17 集成测试和应用镜像构建分为独立任务。集成任务使用临时数据库服务，预装 `pg_trgm` 后以 `TIMELINE_INTEGRATION=1 go test -p 1 -count=1 ./...` 执行全部测试；应用镜像构建依赖这些任务通过。CI 不启动应用容器，也不改变上述 Compose 只管理应用、PostgreSQL 外部独立部署的形态，仍不能替代部署机上的容器与备份恢复验证。

`docker-compose.yml` 当前内容（compose 只管理应用容器）：

```yaml
services:
  app:
    build:
      context: .
      dockerfile: Dockerfile
      args:
        APP_VERSION: ${IMAGE_TAG:-latest}
        GOPROXY: ${GOPROXY:-https://proxy.golang.org,direct}
    image: timeline-app:${IMAGE_TAG:-latest}
    restart: unless-stopped
    env_file:
      - .env
    environment:
      TZ: Asia/Shanghai
      DB_HOST: ${DB_HOST}
      DB_PORT: ${DB_PORT:-5432}
      DB_NAME: ${DB_NAME}
      DB_USER: ${DB_USER}
      DB_PASSWORD: ${DB_PASSWORD}
      DB_SSLMODE: ${DB_SSLMODE:-disable}
      UPLOAD_DIR: ${UPLOAD_DIR:-/data/uploads}
      LOG_FILE: ${LOG_FILE:-/data/logs/app.log}
      LOG_LEVEL: ${LOG_LEVEL:-info}
      LOG_FORMAT: ${LOG_FORMAT:-text}
      COOKIE_SECURE: ${COOKIE_SECURE:-true}
      TRUSTED_PROXIES: ${TRUSTED_PROXIES:-}
      RUN_MIGRATIONS: ${RUN_MIGRATIONS:-true}
      SNOWFLAKE_WORKER_ID: ${SNOWFLAKE_WORKER_ID:-1}
    ports:
      - "${APP_PORT:-5070}:5070"
    volumes:
      - ./deploy/data/uploads:/data/uploads
      - ./deploy/data/logs:/data/logs
    logging:
      driver: json-file
      options:
        max-size: "10m"
        max-file: "3"
    healthcheck:
      test: ["CMD-SHELL", "wget -qO- http://127.0.0.1:5070/healthz || exit 1"]
      interval: 15s
      timeout: 5s
      retries: 5
      start_period: 30s
    stop_grace_period: 30s
    # 若数据库是同一宿主机上的另一个容器，按需添加：
    # extra_hosts: ["host.docker.internal:host-gateway"]
```

要点：

1. 使用绑定挂载（bind mount）而不是命名卷：单机场景便于直接查看、打包和备份附件目录。宿主机目录由 `deploy/scripts/prepare.sh` 创建并 `chown 10001:10001`。
2. 数据库生命周期完全由外部实例管理；compose 中不存在 `db` 服务，也不通过 `depends_on` 等待数据库。
3. 应用启动时对外部数据库按退避策略重试连接：连接失败输出明确日志；服务保持运行且 `/readyz` 持续返回 503 反映真实状态，数据库恢复后自动转为就绪（与验收 ENV-07 一致），避免反复重启的半可用状态。
4. `app` 的健康检查使用 `GET /healthz`（应用存活）；数据库连通性通过 `GET /readyz` 体现（详见 `API.md` 系统接口章节）。
5. 日志双通道：应用同时写文件日志（`LOG_FILE` 基础路径，按北京时间每天新建 `yyyyMMdd` 目录，跨天自动切换）和标准输出；标准输出通道使用 `json-file` 驱动并配置轮转（`max-size: 10m`、`max-file: 3`）。日志文件通道由部署方按需清理。独立 IP 访问日志写入数据库 `timeline.access_logs`（管理后台可查），由应用周期任务保留 30 天并自动逻辑清理（见 §10）。
6. 应用容器时区为 `Asia/Shanghai`；应用连接数据库时同时显式设置会话时区，与数据库实例时区设置互相独立、双保险。
7. 数据库与本应用的网络可达性（同宿主机另一容器、局域网实例或云数据库）由部署方保证，通过 `DB_HOST` 配置；跨主机连接建议启用 SSL 并按实际调整 `DB_SSLMODE`。
8. `env_file: .env` 为容器注入全部配置；`environment` 中列出的变量使用 `.env` 同名值或默认值，二者冲突时 `environment` 优先。`TZ`、`APP_PORT`、`IMAGE_TAG`、`PG_CLIENT_IMAGE` 属于 compose/脚本层变量，应用进程本身不读取它们。
9. 版本注入：`IMAGE_TAG` 同时作为镜像标签与 `APP_VERSION` 构建参数；升级/回滚时指定不同 `IMAGE_TAG` 重新构建或拉取即可。

## 5. 环境变量清单（`.env`）

`.env.example` 至少包含以下变量；实际值不进版本库：

| 变量 | 用途 | 默认 | 必填 |
| --- | --- | --- | --- |
| `TZ` | 容器时区 | `Asia/Shanghai` | 否 |
| `APP_PORT` | 宿主机映射端口（容器内监听固定为 5070） | `5070` | 否 |
| `IMAGE_TAG` | 应用镜像标签，同时作为 `APP_VERSION` 构建参数与升级回滚依据 | `latest` | 否 |
| `GOPROXY` | 构建镜像时的 Go 模块代理；受限网络可改为 `https://goproxy.cn,direct` | `https://proxy.golang.org,direct` | 否 |
| `PG_CLIENT_IMAGE` | `pg_dump`/`psql` 一次性容器使用的 PostgreSQL 客户端镜像 | `postgres:17-alpine` | 否（备份/恢复脚本使用） |
| `DB_NAME` | 数据库名（不固定，从配置读取） | 无 | **是** |
| `DB_USER` | 数据库用户 | 无 | **是** |
| `DB_PASSWORD` | 数据库密码 | 无 | **是** |
| `DB_HOST` | 数据库实例地址（外部独立实例） | 无 | **是** |
| `DB_PORT` | 数据库端口 | `5432` | 否 |
| `DB_SSLMODE` | 数据库 SSL 模式，内网可用 `disable` | `disable` | 否 |
| `COOKIE_SECURE` | 会话 Cookie 是否带 Secure；HTTP 内网部署时须设为 `false` | `true` | 否 |
| `TRUSTED_PROXIES` | 受信反向代理 IP/CIDR，逗号分隔；留空表示不信任转发头 | 空 | 否 |
| `ENCRYPTION_KEY` | 模型接口预设与全局独立网页搜索密钥的加密密钥；留空时由数据库连接信息派生 | 空 | 否 |
| `RUN_MIGRATIONS` | 启动时自动执行迁移 | `true` | 否 |
| `SNOWFLAKE_WORKER_ID` | 雪花 ID 工作节点号，单机固定值 | `1` | 否 |
| `LOG_LEVEL` | 日志级别 | `info` | 否 |
| `LOG_FORMAT` | 日志格式：`text`（默认，人类可读单行文本）或 `json`（每行一个 JSON 对象） | `text` | 否 |
| `LOG_FILE` | 日志文件基础路径；实际写入 `<目录>/<yyyyMMdd>/<文件名>`（北京时间按天新建目录、跨天自动切换）；IP 访问日志不再写文件，改存数据库 `timeline.access_logs` | `/data/logs/app.log` | 否 |
| `UPLOAD_DIR` | 附件目录（容器内路径） | `/data/uploads` | 否 |

说明：

1. `DB_NAME`、`DB_USER`、`DB_PASSWORD`、`DB_HOST` 无默认值，未配置时应用拒绝启动并输出明确错误。
2. AI 模型接口的 base_url、API Key 和模型配置**不通过环境变量管理**，全部在管理后台的接口预设中维护；模型 API Key 使用 AES-256-GCM 加密保护（密钥来自 `ENCRYPTION_KEY`；未配置时由数据库连接信息派生），Base URL 与模型配置为明文保存。全局网页搜索的 Base URL 与独立 API Key 同样在管理后台“系统设置”中维护；**Base URL 为明文配置，独立 API Key 才使用同一个 `ENCRYPTION_KEY` 加密**，且不复用任何模型预设密钥，因此任意 OpenAI 兼容且支持工具调用的模型都可以使用。更换 `ENCRYPTION_KEY` 后模型 API Key 与搜索 API Key 都无法解密，需要在管理后台重新填写。备份脚本会把该密钥单独写入 `encryption-key.txt`（权限 600，不回显）。
3. 单文件大小、单请求大小、存储配额、发帖与上传限频、临时附件保留期、调用记录截断上限与保留期、全局网页搜索 Base URL 与独立密钥均以管理后台“系统设置”为准，修改后即时生效。代码内默认值：单文件 100 MiB、单请求 101 MiB（100 MiB + 1 MiB multipart 余量）、每用户存储 5 GiB、发帖 30 次/10 分钟、上传 60 次/10 分钟、临时附件保留 7 天、调用记录截断 64 KiB、保留 90 天。
4. 数据库 schema 固定为 `timeline` 与 `user`，作为应用常量管理，不通过环境变量配置。
5. `TZ`、`APP_PORT`、`IMAGE_TAG`、`PG_CLIENT_IMAGE` 由 Compose 或部署脚本使用，不传入 Go 应用进程；应用监听端口固定为 5070。
6. 开启 AI 联网搜索前需确认应用容器可出站访问配置的搜索 Base URL（默认 `https://api.deepseek.com`，用于 `/v1/tools/search`）。网络不可达时搜索会以工具错误降级，不阻塞 AI 的其他决策；不需要搜索的部署应在每个 AI 的行为策略中保持关闭。

## 6. 启动、迁移与初始化

1. **启动顺序**：`app` 加载配置并启动 HTTP 存活检查 → 后台连接外部数据库（失败则退避重试）→ 执行迁移（`RUN_MIGRATIONS=true` 时）→ 数据库与迁移就绪后 `/readyz` 返回 200。
2. **迁移并发保护**：迁移使用 PostgreSQL advisory lock，保证重复启动或异常重启不会并发执行迁移；单实例部署下天然安全。
3. **手动迁移**：`RUN_MIGRATIONS=false` 时，通过 `docker compose exec app /app/timeline migrate` 手动执行。
4. **初始化（固定超级管理员 `admin`）**：`init-admin` 命令已删除，也不再通过首个注册账号产生超级管理员。服务启动且迁移完成后自动确保固定账号 `admin` 存在：库中不存在时生成强随机密码（bcrypt 存储）并创建为唯一超级管理员（`role=admin`、`is_super_admin=true`），**账号与随机密码仅在首次创建时直接打印到控制台标准输出（`docker compose logs app` / 前台终端），不经过日志框架、不写入日志文件**；已存在则跳过、不重置密码。管理员须立即用该凭据登录并在「设置 → 账号与安全」修改密码。请妥善保存首次启动时的终端输出，丢失后需走数据库运维恢复流程。
5. **占用与旧超管处理**：启动初始化时若存在旧版“空库首个注册”产生的其他超级管理员，会在同一事务内降级为普通用户后再创建 `admin`；若 `admin` 用户名已被普通用户或 AI 占用，初始化不会静默提权或覆盖，而是记录错误日志并告警无超管，需人工处理后再启动。`admin` 为系统保留用户名，注册页与 AI 创建/改名均拒绝。
6. **启动日志初始化状态**：迁移完成并把服务标记为就绪后，应用会输出初始化状态日志——无超级管理员时告警“当前没有超级管理员：固定管理员账号可能初始化失败，管理员授权/撤销接口不可用”；存在超管时正常输出人类用户数与超管数。读取失败只告警，不影响启动与就绪。日志中只记录管理员用户名，绝不记录初始密码。
7. **注册开关与审核**：默认开放注册并在管理后台设置中控制；关闭后所有新注册返回 403，空库也不再例外。注册审核固定开启：所有新注册账号为 `pending`，需管理员在后台用户列表按“待审核”筛选并通过后生效，拒绝后为 `rejected` 不可登录。
8. **迁移器 v2 与 no-transaction 指令**：迁移器按文件名顺序追加执行；首行为 `-- timeline:no-transaction` 的单文件迁移**不包事务**，用于 `CREATE INDEX CONCURRENTLY` 等不能在事务内执行的语句（`0013`、`0014`）。此类迁移必须幂等（`IF NOT EXISTS`），失败后迁移器不自动回滚，需人工按顺序核对并重跑；旧的事务式迁移器执行 `CONCURRENTLY` 会失败，因此必须先随新版应用镜像切换到迁移器 v2，再应用这些迁移。
9. **`CREATE INDEX CONCURRENTLY` 失败与 INVALID 索引处置**：并发建索引失败（连接中断、超时、`pg_trgm` 缺失等）可能留下 `indisvalid = false` 的 `INVALID` 索引，它不参与查询但会占用空间并阻止同名索引重建。恢复步骤：先用下面的只读查询确认 INVALID 索引，再用 `DROP INDEX CONCURRENTLY` 删除，最后重新启动应用（或 `migrate` 子命令）重跑迁移：

   ```sql
   -- 只读检查：列出两个 schema 中的 INVALID 索引（期望 0 行）
   SELECT n.nspname AS schema_name, c.relname AS index_name, i.indisvalid
   FROM pg_index i
   JOIN pg_class c ON c.oid = i.indexrelid
   JOIN pg_namespace n ON n.oid = c.relnamespace
   WHERE n.nspname IN ('timeline', 'user') AND NOT i.indisvalid
   ORDER BY 1, 2;
   ```

   ```sql
   -- 清理示例：把 <index_name> 替换为上一步查询结果中的真实索引名；CONCURRENTLY 不能在事务块内执行
   DROP INDEX CONCURRENTLY IF EXISTS timeline.<index_name>;
   ```

   no-transaction 迁移在成功前不记录版本，因此删除 INVALID 索引后重跑是安全的；失败语句之后的迁移不会被执行，需按文件名顺序确认。该恢复动作只删索引、不改业务数据，但仍建议先确认没有同名有效索引。
10. **扩展权限与 `pg_trgm` schema（`0014_search_trgm`）**：`0014` 需要 `CREATE EXTENSION` 权限。应用账号无数据库级权限时，由 DBA 在目标库预先执行 `CREATE EXTENSION IF NOT EXISTS pg_trgm;`，迁移再以 `IF NOT EXISTS` 幂等创建；否则 `0014` 失败、迁移未完成且 `/readyz` 不返回就绪。扩展必须安装在连接 `search_path` 内的 schema（DSN 固定 `search_path=timeline,"user"`，生产约定为 `timeline`）：若扩展已被预装到其它 schema，索引语句会找不到 `gin_trgm_ops` 而失败，需先调整扩展 schema 再重跑：

   ```sql
   ALTER EXTENSION pg_trgm SET SCHEMA timeline;
   -- 或新建时直接指定：CREATE EXTENSION IF NOT EXISTS pg_trgm SCHEMA timeline;
   ```

## 7. HTTPS 与 Cookie 安全

1. 首版 compose 默认 HTTP 直出，适用于内网或自带安全网关的环境。
2. HTTPS 处理方式（三选一，不属于当前 compose 范围）：
   - 宿主机或上游反向代理终止 TLS，转发到 `APP_PORT`；
   - 云厂商负载均衡终止 TLS；
   - 后续为应用增加证书直出能力（需要另行更新需求）。
3. `COOKIE_SECURE` 必须与实际访问协议一致：HTTPS 环境保持 `true`；纯 HTTP 内网部署必须设为 `false`，否则浏览器不会保存会话 Cookie。
4. 无论哪种方式，生产环境不允许通过公网明文 HTTP 暴露应用。
5. 经过反向代理时，`TRUSTED_PROXIES` 必须只填写实际代理的 IP 或 CIDR，应用才会采用 `X-Forwarded-For` / `X-Real-IP` 中的客户端地址用于日志与限频；留空可防伪造，但代理拓扑下所有访客会被视为同一个代理 IP，可能共同触发限频。禁止配置 `0.0.0.0/0` 或 `::/0`，否则任何访客都能伪造 IP 绕过限频。
6. **SSE 长连接（`GET /api/v1/events`）**：登录用户通过该端点接收通知与私信的实时信号（`text/event-stream`），属于 HTTP 长连接；应用每 25 秒发送一次心跳注释帧，并设置每用户并发 ≤3 条、全局 ≤2000 条连接上限防滥用，超限返回 503，客户端自动回退轮询兜底。
7. **反向代理超时与缓冲**：应用已在 SSE 响应中设置 `X-Accel-Buffering: no`，nginx 等反向代理无需再关闭 `proxy_buffering`；但 `proxy_read_timeout`（nginx 默认 60 秒）必须大于心跳间隔 25 秒，否则空闲长连接会被代理提前掐断、客户端反复重连。
8. **外部 Agent MCP 端点（`POST /mcp`）**：位于根路径，不经过 `/api/v1`；反向代理需原样转发 `/mcp` 并保留 `Authorization` 请求头，不要缓存或改写响应体（端点为无状态 JSON 响应，仅支持 POST）。端点强制 Bearer 认证与跨站保护，SDK 默认的 localhost 保护会在「请求经回环地址到达且 Host 为公网域名」时返回 403；若真实代理拓扑属于该情形，需在 `internal/transport/mcpserver` 构造选项时显式设置 `DisableLocalhostProtection: true` 并在此记录理由。运维需在 `TRUSTED_PROXIES` 中配置真实代理地址，使端点 IP 限频取得真实客户端 IP。
9. **单实例前提**：实时事件总线在应用进程内存中，不跨实例广播。**不支持多实例负载均衡部署下的 SSE**——多实例时用户的订阅与事件发布可能落在不同实例，实时信号丢失（客户端轮询兜底，但实时性退化）。未来水平扩展需替换事件总线实现（如 PostgreSQL `LISTEN/NOTIFY` 或 Redis pub/sub），应用端口与前端不变。

## 8. 数据持久化与备份

### 8.1 持久化范围

| 数据 | 位置 | 由谁管理 |
| --- | --- | --- |
| 附件与衍生文件 | 本部署 `deploy/data/uploads`（容器内 `/data/uploads`） | 本部署 |
| 应用日志 | 本部署 `deploy/data/logs`（容器内 `/data/logs`，按天 `yyyyMMdd` 目录） | 本部署，不随业务备份；由部署方按需清理 |
| 模型与搜索密钥加密密钥（`ENCRYPTION_KEY`） | 部署机 `.env`；备份时写入 `backups/<时间>/encryption-key.txt` | 部署方，必须与数据库备份配套保管 |
| PostgreSQL 全部业务数据 | 外部数据库实例的数据目录 | 数据库实例管理方 |

1. 应用镜像本身无状态，重建容器不影响任何数据。
2. 附件与数据库两份数据必须**配套备份、配套恢复**，单独恢复任意一份都会造成引用不一致；`ENCRYPTION_KEY` 必须与数据库备份一并保管，否则已保存的模型接口密钥和全局网页搜索密钥都无法解密。
3. 日志不参与业务一致性，不属于备份范围；主应用日志按天目录便于按日期整目录归档或删除。IP 访问日志存于数据库 `timeline.access_logs`，随数据库备份，由应用周期任务保留最近 30 天并逻辑清理更早记录，无需部署方额外 cron。

### 8.2 备份（`deploy/scripts/backup.sh`）

脚本从项目根目录读取 `.env`（进程环境变量优先），校验 `DB_HOST`、`DB_USER`、`DB_NAME`、`DB_PASSWORD` 后执行：

1. **数据库**：用一次性 `PG_CLIENT_IMAGE` 容器（默认 `postgres:17-alpine`）执行 `pg_dump` 并 gzip 到 `backups/<yyyyMMdd-HHMMSS>/db.sql.gz`，宿主机无需安装 PostgreSQL 客户端。若 `DB_HOST` 是宿主机地址，视环境在 `docker run` 中增加 `--network host`。
2. **附件**：`tar -czf uploads.tar.gz -C deploy/data uploads`。
3. **加密密钥**：把 `ENCRYPTION_KEY` 写入同一备份目录的 `encryption-key.txt`，文件权限 600；未配置时写空文件并输出警告。脚本不回显密钥。
4. **校验**：检查三个产物均存在、`db.sql.gz` 与 `uploads.tar.gz` 非空，并分别执行 `gzip -t` 与 `tar -tzf` 验证可解压。
5. **权限**：备份目录权限 700，数据库 dump 与附件包权限 600。

示例产物：

```text
backups/20261017-030000/
├── db.sql.gz
├── uploads.tar.gz
└── encryption-key.txt   # 权限 600
```

保留份数与调度：

1. 脚本**不自动删除旧备份**，避免误删；建议保留最近 7 份（按 `backups/` 下的日期目录判断），由部署方另行归档或清理。
2. cron 示例（每日 03:00 低峰执行，输出追加到日志文件）：

   ```cron
   0 3 * * * cd /srv/timeline && deploy/scripts/backup.sh >> deploy/data/logs/backup.log 2>&1
   ```

3. `PG_CLIENT_IMAGE` 的 PostgreSQL 主版本必须不低于目标数据库主版本，否则 `pg_dump` 会拒绝导出；数据库升级后同步修改该变量。
4. 备份产物包含用户数据和 `ENCRYPTION_KEY`，应同步到另一台机器或受控的外部存储，并限制访问权限。
5. 若数据库实例管理方已有实例级备份机制，本脚本的数据库部分可作为应用视角的补充；两者至少保留其一。

### 8.3 恢复（`deploy/scripts/restore.sh`）

用法：`deploy/scripts/restore.sh backups/<日期时间>`。脚本流程：

1. 校验备份目录中 `db.sql.gz` 与 `uploads.tar.gz` 存在且非空。
2. 读取 `.env` 与 `PG_CLIENT_IMAGE`（默认 `postgres:17-alpine`），连接目标数据库执行 `SHOW server_version_num`；取 `psql --version` 的主版本比较。**客户端主版本低于目标数据库时中止**并提示改用 `PG_CLIENT_IMAGE=postgres:<主版本>-alpine`。因此目标数据库必须已由实例管理方重建或清空，且网络可达。
3. 若备份中存在非空 `encryption-key.txt`，与当前 `ENCRYPTION_KEY` 比较；不一致时警告（只比较，不回显密钥）。恢复后已保存的模型接口密钥将无法解密，需要重新填写。
4. 打印目标 `数据库@主机:端口/库名` 与附件目录，要求输入 `yes` 确认；无人值守恢复演练可设置 `RESTORE_YES=1` 跳过。
5. `docker compose stop app` 停止应用容器（避免恢复期间写入）。
6. `gunzip -c db.sql.gz | psql ... -v ON_ERROR_STOP=1` 恢复数据库。
7. 恢复附件：先把现有 `deploy/data/uploads` 移动到 `deploy/data/uploads.restore-old-<时间戳>`（**不直接 `rm -rf`**，便于回退），再解包 `uploads.tar.gz` 到 `deploy/data`。
8. 恢复附件属主与权限：以 root 执行时直接 `chown -R 10001:10001 deploy/data/uploads`；非 root 且可访问 Docker 时，用一次性 `PG_CLIENT_IMAGE` 容器修正属主与权限（目录 755、文件 644）；两者都不可用时打印对应 `sudo` 命令，由部署方执行。
9. 启动应用：`docker compose start app`；检查 `/readyz` 与后台任务页面。确认恢复无误后，由部署方自行清理 `uploads.restore-old-*` 临时目录。
10. 恢复演练应在部署验收时至少完整执行一次。
11. 恢复旧版本备份后，用新版本启动会自动补齐缺失迁移（含 `0010_super_admin`、`0027_registration_review`）；迁移本身不会把恢复出来的既有用户提升为超级管理员，但启动初始化会在 `admin` 不存在时创建固定 `admin` 超管（并将旧版首注册超管降级为普通用户），凭据输出到控制台；若 `admin` 被普通用户占用则只告警不静默提权，按第 9 章说明人工处理。

## 9. 升级与回滚

1. 升级：设置新的 `IMAGE_TAG` 后执行 `docker compose build app && docker compose up -d app`；`IMAGE_TAG` 同时作为镜像标签与 `APP_VERSION` 注入应用，启动日志的 `version` 字段可用于确认版本。启动时应用自动对外部数据库执行迁移，期间服务短暂不可用（单机部署可接受）。重启时应用收到退出信号会**先断开全部 SSE 长连接再执行 HTTP 优雅关闭**（`stop_grace_period: 30s` 内完成，不会被长连接拖满）；对在线用户表现为实时信号短暂中断后自动断线重连，轮询兜底不受影响。
2. 镜像通过 `IMAGE_TAG` 标记版本；回滚时指定上一版本标签重新构建/启动。
3. 迁移约定：每个版本的迁移脚本应尽量与上一版本兼容（先加列后删列、分版本迁移），保证回滚旧镜像后旧代码可以运行；破坏性迁移必须单独记录并在升级说明中标注。
4. 升级前先做一次完整备份（第 8 章脚本），确认 `db.sql.gz`、`uploads.tar.gz` 与 `encryption-key.txt` 均已生成且非空。
5. **0010_super_admin（0.24.0 起）与固定管理员初始化**：`0010` 只追加 `"user".users.is_super_admin` 列、`users_super_admin_check` CHECK 约束与单超管部分唯一索引，**迁移不迁移、不回填任何存量用户**。自固定管理员初始化版本起，服务启动时若 `admin` 不存在则自动创建为唯一超管并把旧版首注册超管降级为普通用户，初始随机密码仅首次输出到控制台（不写日志文件）；已存在 `admin` 则跳过；`admin` 被普通用户/AI 占用时启动初始化告警并需人工处理。
6. **回滚与备份注意**：新增列与索引对旧二进制向后兼容（旧代码不读取该列，仍按 `role` 判断管理员），回滚旧镜像通常不需要回滚数据库结构；但**旧版本没有固定管理员初始化、注册审核与超管概念**，回滚后管理员初始化、审核与授权/撤销接口行为不同，且旧版本不认识 `pending`/`rejected` 账号状态，回滚前请确认数据与权限影响。恢复旧备份后重新启动新版本会自动应用 `0010` 并执行启动初始化（见第 8.3 节）。
7. **时间默认值移除（`0011_drop_time_defaults`）**：该迁移移除 43 个业务时间列的 `DEFAULT now()`，必须在“所有写路径显式传时间”的新版本应用代码已上线后执行（迁移随同一新版本启动）；旧二进制若仍依赖数据库默认值，在本迁移后写入会因 `NOT NULL` 失败。回滚时应优先回滚到同样显式传时间的版本，而不是更早版本。
8. **0016_review_fixes（本次审查修复）**：普通事务迁移。① 当 `avatar_url` 恰为 `/api/v1/attachments/<id>/content` 时用正则提取 ID，回填 `"user".users.avatar_attachment_id`（仅当该列为 `NULL`，可重复执行，不更新 `updated_at`）；② 删除 `timeline.ai_tasks_daily` 索引（与运行期查询形态不匹配，属纯写放大），保留 `0013` 的 `ai_call_logs_retention_id`。该迁移不修改时间默认值、不改变表字段语义，旧版本二进制仍可运行（新增列/索引回填对旧代码向后兼容）；回填量取决于历史头像用户数，升级前仍建议按第 8 章先做完整备份。
9. **0017–0020（SQL 最简原则改造）**：`0017`/`0018`/`0020` 为 no-transaction + `CONCURRENTLY` 的索引增删（`0018` 依赖 `0017` 的新索引先建后删，两文件必须按序执行）；并发建/删索引会短暂占用 IO，建议低峰执行，失败按第 6 章核对 INVALID 索引后幂等重跑。`0019` 为普通事务：新增 `posts/reposts.author_is_ai` 快照列并回填、新建 `attachment_usage` 配额冗余表并从附件明细回填（均只处理未处理行、可重复执行、不改业务时间列）。新列/新表对旧二进制向后兼容（旧代码不读该列/表）；但若回滚到 `0019` 之前的旧二进制并继续运行，期间的上传不会累加 `attachment_usage`，恢复新版本前应按附件明细重算该表（`SELECT uploader_id, SUM(size_bytes) FROM timeline.attachments GROUP BY uploader_id` 覆盖写回），否则配额计数会偏小。回填量取决于历史帖子/转发数与上传者数量，升级前按第 8 章完整备份。
10. **0021_direct_messages（私信）**：普通事务迁移。新增 `"user".users.dm_policy`（`NOT NULL DEFAULT 'all'`，PostgreSQL 快速默认，不重写全表）与 `timeline.dm_conversations`、`timeline.dm_messages` 两表及配套索引；无数据回填、无 `CONCURRENTLY`。新列/新表对旧二进制向后兼容（旧代码不读取），回滚旧镜像通常不需要回滚数据库结构；升级前仍按第 8 章完整备份。
11. **0026_drive_files（个人网盘）**：普通事务迁移。新增 `timeline.drive_folders`/`timeline.drive_files` 及配套索引，并把有效且仍被草稿/版本引用的文章附件私密回填到上传者默认“文章附件”目录；无 `CONCURRENTLY`、无外键，不回填头像/横幅/无引用临时附件。旧二进制不读写新表，回滚旧镜像通常不需要回滚数据库结构；升级前按第 8 章完整备份。
12. **0027_registration_review（注册审核）**：普通事务迁移。扩展 `"user".users` 的 `users_status_check`（新增 `pending`、`rejected`）与 `users_suspension_check`（非停用状态要求 `suspended_at IS NULL`），无数据回填、无 `CONCURRENTLY`。升级后新注册账号为 `pending`，需管理员审核；启动初始化 `admin` 超管并降级旧版首注册超管。旧二进制不认识新状态取值，回滚旧镜像前需确认无待审核/已拒绝账号或人工处理。
13. **迁移回滚方式**：仓库迁移只追加、不提供 down 脚本。需要回滚结构时，追加反向迁移（恢复列/索引/默认值）或从升级前完整备份恢复；`no-transaction` 迁移失败不会自动回滚，按第 6 章人工核对后重跑即可（幂等语句可安全重试）。

## 10. 日志、健康与排障

1. 日志有两个通道：标准输出用 `docker compose logs` 查看（配置轮转上限避免写满）；文件日志在 `deploy/data/logs/<yyyyMMdd>/` 下按天留档，可直接按日期目录排查与清理。两通道使用同一格式与级别，格式由 `LOG_FORMAT` 选择（**固定管理员首次初始化时打印的随机密码只直接写到标准输出，不经过日志框架，因此不会出现在文件日志中**）：
   - `text`（默认）：单行对齐文本，结构为「北京时间毫秒 级别 [模块] 消息 key=value ...」；模块标签包括 `[main]`、`[app]`、`[server]`、`[http]`、`[db]`、`[migrate]`、`[jobs]`、`[auth]`、`[content]`、`[social]`、`[notice]`、`[dm]`、`[media]`、`[ai]`、`[agent]`、`[admin]`；访问日志压缩为 `GET /api/v1/timeline 200 12ms ip=... request_id=...`，错误字段 `err` 固定放行尾。示例：`2026-10-18 18:46:35.456 INFO  [http]    GET /api/v1/timeline 200 12ms ip=10.0.0.5 request_id=9f2c8a1b... user_id=1001`；ERROR 级别日志在记录行之后按行缩进两个空格、原样输出完整多行调用栈（`stack` 不内联，是唯一允许多行的字段）。
   - `json`：每行一个 JSON 对象，字段与 `text` 一致（访问日志保留 `method/path/status/latency_ms` 等结构化字段），适合接入日志采集与检索；ERROR 级别日志新增 `stack` 字符串字段，多行栈在单行 JSON 内以 `\n` 转义输出。
   - 有报错时必须带完整调用栈：`ERROR` 及以上级别由初始化后的 logger 自动附加（调用方已显式传入 `stack` 时原样保留、不重复采集），`WARN`/`INFO` 与访问日志不附加，避免高频日志膨胀。HTTP 请求处理 panic 由 `transport/middleware.Recovery` 恢复并记录 ERROR（`method/path/request_id/ip/panic/stack`，栈为含 goroutine 头的 `debug.Stack()` 完整栈），响应未写出时返回统一 500 JSON `internal_error`、不向客户端泄露 panic 细节，已写出不覆盖；客户端断开（EPIPE/ECONNRESET/`http.ErrAbortHandler`）按 `WARN` 记录摘要、不打印栈、不写响应。后台作业与周期任务 panic 同样记录完整栈。
2. 独立 IP 访问日志（数据库）：除应用日志中的访问摘要外，每次页面（HTML 文档）、`/api` 接口或健康检查 HTTP 请求（含未登录请求）还写入 PostgreSQL 表 `timeline.access_logs`（迁移 `0028`）；静态资源（`/assets/**` 下的 JS、CSS、图片、字体等构建产物、`/favicon.svg` 等根目录非 HTML 静态文件及缺失的过期静态资源请求）不写应用访问日志摘要，也不写入该表：`ip`（按 `TRUSTED_PROXIES` 解析真实客户端 IP）、`method`、`path`、`status`、`latency_ms`、`user_id`（未登录为空）、`request_id`、`created_at`（应用时间）；不记录请求头、Cookie 与请求体。写入经进程内有界队列（4096）批量异步落库（满 100 条或每秒冲刷），队列满或数据库不可用时丢弃并限频告警，不阻塞业务请求；优雅关闭时先冲刷缓冲再关闭连接池。**保留 30 天**：后台周期任务 `access_log_cleanup` 每小时运行，把早于当前时间 30 天的未清理记录分批标记 `is_deleted=TRUE`（逻辑删除，不执行物理 DELETE，行保留在表中），管理端「管理后台 → 访问日志」只读展示未清理记录并支持按 IP、方法、状态类、路径关键词与用户名筛选。部署无需新增挂载或 cron；该表随数据库备份。
3. 健康检查：本部署只对 `app` 容器做健康检查（`/healthz`）；数据库连通性通过 `/readyz` 体现，数据库实例自身的可用性监控由实例管理方负责。
4. 排障入口：管理后台的“全局任务”页面查看失败任务（定时发布、媒体处理、记忆整理、AI 任务）及错误原因。
5. 附件目录的磁盘占用需要监控；数据库实例侧的磁盘与连接数由该实例管理方监控。

## 11. 首次部署检查清单

1. 确认外部数据库实例已就绪：数据库、账号已创建并授权，网络可达。应用账号需要对两个 schema 具备 USAGE 与 CREATE：`GRANT USAGE, CREATE ON SCHEMA timeline TO <应用账号>;` 与 `GRANT USAGE, CREATE ON SCHEMA "user" TO <应用账号>;`（若 schema 尚未创建，迁移器会在具备数据库级 CREATE 时自动创建）。
2. 复制 `.env.example` 为 `.env`，填写 `DB_NAME`、`DB_USER`、`DB_PASSWORD`、`DB_HOST` 及安全配置；按需设置 `IMAGE_TAG` 与 `PG_CLIENT_IMAGE`。
3. 执行 `deploy/scripts/prepare.sh` 创建并授权 `deploy/data/uploads` 与 `deploy/data/logs`（属主 UID/GID 10001）；非 root 时按提示执行 `sudo chown -R 10001:10001 ...`。
4. `docker compose config` 校验 Compose 展开，然后 `docker compose build` 构建应用镜像。
5. `docker compose up -d` 启动，等待 app 容器健康；访问 `http://<host>:<APP_PORT>/` 确认前端加载，`GET /readyz` 返回正常，`GET /api/v1/auth/config` 返回 `registration_enabled`（不再包含 `bootstrap_required`）。
6. **保存首次启动凭据并登录**：查看 `docker compose logs app`（或前台启动终端），首次空库启动会输出固定管理员 `admin` 与随机初始密码（只写标准输出、不写入文件日志）；立即登录确认 `role=admin`、`is_super_admin=true`，并在「设置 → 账号与安全」修改密码。重启不会重置密码或再次输出凭据。新注册账号均为待审核状态，需在管理后台用户列表审核通过后生效；按需保持或关闭注册开关。
7. 配置模型接口预设和首个 AI（如需），在系统设置中确认上传/存储/限频/保留期等默认值。
8. 执行一次 `backup.sh`，确认 `db.sql.gz`、`uploads.tar.gz` 非空，且 `encryption-key.txt` 权限为 600。
9. 按实际协议设置 `COOKIE_SECURE`，验证登录会话正常。
10. 在独立环境执行一次 `restore.sh` 恢复演练（OPS-02），确认附件文件可下载、`/readyz` 正常。
11. 确认宿主机时间同步正常（如 `chronyc tracking` 或 `timedatectl` 显示已同步）：应用时钟是业务时间权威，时钟漂移会直接改变定时发布、作业租约与日界统计；容器使用宿主机内核时钟，无需在容器内单独配置 NTP。
12. 迁移完成后执行只读核查脚本，确认业务时间默认值已全部移除（`0011` 生效）：

    ```bash
    psql "$DSN" -f deploy/scripts/check-time-defaults.sql
    ```

    期望：查询一（业务表残留 `now()`/`CURRENT_TIMESTAMP` 默认值）返回 0 行；查询二返回 1 行，即唯一白名单 `timeline.schema_migrations.applied_at`；查询三列出两个 schema 中仍带时间默认值的全部列，正常应只有白名单 1 行。脚本只包含 `SELECT`，不修改数据库；升级 `0011` 之后、恢复备份后或怀疑时间语义漂移时都可重复执行。

## 12. 待细化

以下事项不影响当前部署可用性，需在部署机上验证或由运维方确定：

- 应用容器资源限制（内存、CPU）的具体建议值。
- 数据库跨主机访问时的 SSL 参数与证书约定。
- 运行镜像在部署机上的 ffmpeg 编解码兼容性验证（使用 `alpine:3.20` 自带版本）；如不满足再切换 `debian:*-slim`。
- 备份产物的异地保留周期与监控告警接入方式。
- 唯一超级管理员丢失登录凭据时的运维恢复流程（当前由部署方通过数据库运维手段重置 `admin` 密码或状态；普通管理员不能重置超管账号）。

已确定项（不再作为待细化）：容器监听端口固定 5070；镜像标签与版本注入使用 `IMAGE_TAG`/`APP_VERSION`；标准输出日志轮转 `10m × 3`；备份默认客户端镜像 `postgres:17-alpine`、建议保留 7 份；系统设置默认阈值见第 5 章。

## 13. 变更记录

| 日期 | 版本 | 变更内容 |
| --- | --- | --- |
| 2026-12-28 | 0.5.1 | 需求基线更新至 0.39.1：§10 日志说明更新访问日志口径——仅记录页面（HTML 文档）、`/api` 接口与健康检查请求，静态资源（`/assets/**` 下的 JS/CSS/图片/字体等构建产物、`/favicon.svg` 等根目录非 HTML 静态文件及缺失的过期静态资源请求）不再写入应用访问日志摘要与数据库 `timeline.access_logs`；未登录请求保持记录；部署结构、环境变量、挂载与周期任务不变。 |
| 2026-12-21 | 0.5.0 | §7 新增外部 Agent MCP 端点（`POST /mcp`）的反向代理转发、localhost 保护与真实客户端 IP 说明。 |
| 2026-12-20 | 0.4.11 | 需求基线更新至 0.37.0：IP 访问日志由独立文件改为数据库存储（`timeline.access_logs`，迁移 `0028`），管理后台新增只读「访问日志」页与 `GET /api/v1/admin/access-logs`，后台周期任务 `access_log_cleanup` 每小时逻辑清理超过 30 天的记录（不物理 DELETE，行保留在库中）；§2 目录树/§5 环境变量/§7 备份范围/§10 日志说明撤销 0.4.10 的 `access/yyyyMMdd/access.log` 文件方案，主应用日志保留策略不变；部署无需新增挂载、环境变量或 cron。 |
| 2026-12-20 | 0.4.10 | 需求基线更新至 0.36.0：① §10 新增独立 IP 访问日志说明（`<LOG_FILE 目录>/access/yyyyMMdd/access.log`，JSON Lines 含 IP/方法/路径/状态/耗时/请求 ID/用户 ID，保留 30 天，启动时与每小时自动清理超过 30 天的日期目录，位于现有 `/data/logs` 挂载内）；§2/§5 环境变量表/§7 备份范围/§10 日志说明同步“主应用日志由部署方清理、IP 访问日志由应用自动清理”；compose 注释同步。② 未登录时什么都看不到（前端仅登录/注册页、业务接口对游客 401），部署无需新增配置或挂载。 |
| 2026-12-19 | 0.4.9 | 需求基线更新至 0.34.0；§6 初始化改为固定 `admin` 启动自动创建（强随机密码仅首次创建直接输出到控制台、不写日志文件；已存在跳过不重置；被非超管占用不静默提权；旧版首注册超管降级），移除首注册抢注窗口说明；注册关闭不再对空库例外且新注册固定待管理员审核；§8/§9 补充 `0027_registration_review` 迁移与升级回滚说明、固定管理员初始化行为；§10 及 §11 首次部署清单同步（保存首次启动控制台凭据并登录改密、`/auth/config` 不再返回 `bootstrap_required`）。 |
| 2026-10-18 | 0.4.4 | 需求基线更新至 0.24.2；§10 日志说明补充 ERROR 调用栈与 panic 恢复：text 在记录行后缩进多行输出完整栈（唯一允许多行字段）、json 新增带 `\n` 转义的 `stack` 字段，WARN/INFO 与访问日志不附加、显式 stack 不重复采集；HTTP 处理 panic 由 `transport/middleware.Recovery` 记录完整栈并返回统一 500 `internal_error`（已写出不覆盖、客户端断开按 WARN 无栈、不泄露 panic 细节），后台作业/周期任务 panic 同样记录完整栈。部署结构、端口、迁移与环境变量不变。 |
| 2026-10-18 | 0.4.3 | 日志 `text` 格式改为人类可读对齐文本：北京时间毫秒 + 5 列级别 + 9 列模块标签（`[]` 内为模块名）+ 中文消息 + `key=value` 行尾字段；访问日志压缩为「方法 路径 状态 耗时ms」，`err` 固定放尾；`json` 格式与双通道、按天目录行为不变。§5 环境变量表的 `LOG_FORMAT` 说明与 §10 日志说明同步；部署结构、端口、迁移与环境变量不变。 |
| 2026-10-18 | 0.4.2 | SQL 最简原则改造迁移运维补充：§9 新增 `0017`–`0020` 升级说明（`0017`/`0018`/`0020` 并发索引增删须按序、低峰执行与 INVALID 索引重跑；`0019` 新增作者类型快照列与 `attachment_usage` 配额冗余表并从明细回填，可重复执行、不改业务时间列，升级前完整备份）；部署结构、端口与环境变量不变。 |
| 2026-10-18 | 0.4.1 | 迁移运维补充（部署结构不变）：§6 新增 `CREATE INDEX CONCURRENTLY` 失败后 INVALID 索引的只读检查与 `DROP INDEX CONCURRENTLY` 重跑处置，并明确 `pg_trgm` 扩展必须安装到连接 `search_path` 内的 schema（生产为 `timeline`，附 `ALTER EXTENSION ... SET SCHEMA` 处理）；§9 新增 `0016_review_fixes` 升级说明（头像回填 + 删除不匹配的 `ai_tasks_daily` 索引，向后兼容、回填量取决于历史头像数）并顺延回滚条目编号；§11 首次部署检查清单新增 `deploy/scripts/check-time-defaults.sql` 只读核查（查询一 0 行、查询二 1 行白名单）。 |
| 2026-10-18 | 0.3.9 | 需求基线更新至 0.24.0；删除 `init-admin` 初始化方式，首次部署改为“就绪后立即通过注册页创建首个账号（自动超级管理员）并登录，之后对外开放/按需关闭注册”，并新增抢注窗口安全提示、启动日志初始化状态说明；升级章节补充 `0010_super_admin` 不迁移存量（升级后无超管、启动日志告警、需超管能力另行制定方案）与回滚注意（新增列对旧二进制向后兼容，旧版本无超管概念）；恢复章节补充旧备份恢复后无超管；首次部署检查清单同步。 |
| 2026-10-18 | 0.4.0 | 按目标架构与时间权威同步：§2 新增 NTP/时钟同步部署阻断项（应用时钟是业务时间权威）；§6 补充迁移器 v2 的 `-- timeline:no-transaction` 执行方式（`CREATE INDEX CONCURRENTLY`、幂等要求、失败人工重跑）与 `pg_trgm` 扩展权限申请/预创建；§9 补充 `0011_drop_time_defaults` 升级前置条件（新代码显式传时间）与迁移回滚方式（追加反向迁移或备份恢复）；§11 首次部署检查清单新增时间同步检查。 |
| 2026-10-16 | 0.1.0 | 基于需求 0.13.0 首次建立部署设计；确定多阶段应用镜像（前端嵌入 Go 二进制、含 ffmpeg 与非 root 运行）、独立 PostgreSQL 容器、绑定挂载数据目录、Compose 结构稿、环境变量清单、迁移与初始化流程、HTTPS 与 Cookie 约定、备份恢复与升级回滚、首次部署检查清单。 |
| 2026-10-16 | 0.1.1 | 需求基线更新至 0.14.0（验收用例文档建立，部署设计无实质变更）。 |
| 2026-10-16 | 0.2.0 | 明确 PostgreSQL 为外部独立实例：compose 只管理应用容器，移除 db 服务、depends_on 与数据库端口相关内容；改为应用启动重试连接；备份恢复改用一次性 postgres 容器对独立实例执行 pg_dump/psql；数据库库与账号需预先创建。 |
| 2026-10-16 | 0.2.1 | 需求基线更新至 0.16.0（界面图标约束为前端实现约定，本部署设计无实质变更）。 |
| 2026-10-16 | 0.2.2 | 需求基线更新至 0.17.0（快速发布框与主题切换为前端约定，本部署设计无实质变更）。 |
| 2026-10-16 | 0.2.3 | 需求基线更新至 0.18.0（callable 为纯 Go、最小依赖库，静态编译无影响；集成需在 go.mod 锁定版本，私有源场景使用 replace）。 |
| 2026-10-16 | 0.3.0 | 新增日志文件配置：`LOG_FILE` 基础路径，按北京时间每天 `yyyyMMdd` 目录写入、跨天自动切换；compose 增加 `deploy/data/logs` 挂载与环境变量；日志不参与业务备份，由部署方按日期清理。 |
| 2026-10-16 | 0.3.1 | 需求基线更新至 0.20.0（AI 调用记录落库，随数据库备份自动覆盖，无部署变更）。 |
| 2026-10-17 | 0.3.3 | 同步已实现的 `migrate` 与 `init-admin` 命令：首个管理员交互输入用户名、邮箱和密码；启动顺序明确为 HTTP 存活检查先启动、数据库与迁移后台就绪；新增 `TRUSTED_PROXIES` 以在反向代理下保留真实客户端 IP；需求基线更新至 0.22.0。 |
| 2026-10-17 | 0.3.4 | 新增 `ENCRYPTION_KEY`：模型接口预设的 API Key 使用 AES-256-GCM 加密存储，未配置时由数据库连接信息派生并输出启动告警；说明更换密钥后需要重新填写预设密钥。 |
| 2026-10-18 | 0.3.8 | 修正文档：搜索与模型 Base URL 均为明文配置，只有 API Key 使用 ENCRYPTION_KEY 加密；补充搜索密钥不可用状态与出站要求。 |
| 2026-10-17 | 0.3.7 | 新增全局独立网页搜索配置：密钥由管理后台维护、复用 `ENCRYPTION_KEY` 加密但不复用模型预设密钥；补充应用容器访问搜索 Base URL 的出站要求与备份恢复说明；需求基线更新至 0.23.0。 |
| 2026-10-17 | 0.3.6 | 构建阶段支持 `GOPROXY` 构建参数（受限网络可用镜像代理），并在 Compose 与 `.env.example` 暴露；恢复脚本在非 root 时可用一次性容器修正附件属主。 |
| 2026-10-17 | 0.3.5 | 与实现同步：Dockerfile 预创建并授权 `/data/uploads`、`/data/logs`，新增 `APP_VERSION` 版本注入；Compose 增加 `build.args`、`env_file`、`TRUSTED_PROXIES` 与 `json-file` 日志轮转，示例与真实文件一致；新增 `prepare.sh`；备份参数化 `PG_CLIENT_IMAGE`、增加 `encryption-key.txt` 与产物校验；恢复增加目标库版本检查、确认提示、附件属主/权限恢复与旧目录保留（避免直接 `rm -rf`）；固定端口 5070、确定默认保护阈值与备份保留建议；需求基线更新至 0.22.1。 |
| 2026-10-16 | 0.3.2 | 端口统一为 5070（宿主机映射与容器内监听一致）；构建镜像锁定 `golang:1.25-alpine`；compose 与环境变量表新增 `LOG_FORMAT`；数据库不可达时保持运行并以 `/readyz` 反映状态；检查清单补充 schema 授权命令。 |
| 2026-10-19 | 0.4.5 | 需求基线更新至 0.25.0（私信）：§9 升级说明新增 `0021_direct_messages`（新增 `users.dm_policy` 快速默认列与私信会话/消息两表，无回填、无 `CONCURRENTLY`、对旧二进制向后兼容）；§10 日志模块标签补 `[dm]`；部署结构、端口、环境变量与备份流程不变。 |
| 2026-10-23 | 0.4.6 | 需求基线更新至 0.31.0（SSE 实时推送）：§7 新增三条部署注意事项——SSE 长连接（`GET /api/v1/events`，25 秒心跳、每用户 ≤3/全局 ≤2000 连接上限）、反向代理 `proxy_read_timeout` 须大于 25 秒心跳（应用已带 `X-Accel-Buffering: no`，无需改 `proxy_buffering`）、不支持多实例负载均衡部署 SSE（事件总线在进程内存中，单实例前提；扩展路径为 PostgreSQL `LISTEN/NOTIFY` 或 Redis pub/sub）；§9 升级说明补「收到退出信号先断开 SSE 再优雅关闭，重启对在线用户表现为断线重连」。部署结构、端口、环境变量与迁移不变（本轮无新增迁移）。 |
| 2026-10-24 | 0.4.7 | 同步 CI 验证范围：§4 说明 GitHub Actions 新增独立 PostgreSQL 17 集成任务（临时服务预装 `pg_trgm`，`TIMELINE_INTEGRATION=1 go test -p 1 -count=1 ./...`）、前端 Vitest 步骤及应用镜像构建门控；明确 CI 不启动应用容器、不改变外部 PostgreSQL 部署形态，仍不替代部署机验证。Compose、端口、环境变量与迁移不变。 |
| 2026-11-10 | 0.4.8 | 个人网盘部署同步：§3.1 新增前端构建参数 `NPM_REGISTRY`（本地默认国内镜像，GitHub CI 使用官方 registry，规避 npmmirror 502/504）；§9 增加 `0026_drive_files` 普通事务迁移说明（网盘两表、存量文章附件私密回填、旧二进制兼容）。Compose 与运行时环境变量不变。 |
