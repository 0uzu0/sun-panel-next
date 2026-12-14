# 变更日志

本项目遵循[语义化版本](https://semver.org/lang/zh-CN/)。版本号的唯一来源是仓库根目录的 [`VERSION`](VERSION)，发布标签为 `vX.Y.Z`。

## [1.1.0] - 2026-12-14

### 新增

- Docker 集成改为**一行注释开关**：`docker-compose.yml`、`docker-compose.sqlite.yml`、`deploy/compose.yml` 中取消注释 `# - ${DOCKER_SOCKET_PATH:-/var/run/docker.sock}:/var/run/docker.sock` 即把宿主机 socket 挂进容器，不再需要单独的覆盖文件。
- `docker-compose.sqlite.yml`：自包含的单文件 SQLite 部署，内置 bootstrap token、cookie 安全开关与 socket 路径默认值。
- 管理员重置密码接口 `PUT /api/v1/admin/users/:id/password`，并在管理界面「用户列表」提供按钮；重置后该账号的全部会话立即失效。
- `GET /api/v1/health` 返回 `version` 字段，便于确认线上实际版本。
- `.env.example` 增加 `DOCKER_SOCKET_PATH`、`DOCKER_GID` 说明。

### 变更

- 后端全仓 `gofmt`，补齐 `go.sum`；前端提交 `package-lock.json`，Dockerfile 与 CI 改用 `npm ci`。
- 部署脚本改为 POSIX `sh`，可在 BusyBox 与不同 shell 下运行。
- 移除未使用的 `pinia` 依赖。

### 修复

- MySQL 下 `RowsAffected == 0` 被误判为 404：分组、卡片、微应用安装状态、微应用包状态改为先读后写；`UpdateSetting` 只更新已存在的键。
- Docker 代理复用 `http.Client`（避免每次请求泄漏连接与 fd）、传递请求 context 并加 10s 超时、限制响应体大小并在超限时返回 502。
- 登录对未知邮箱同样执行一次哈希校验，消除账号枚举的时序差异；bootstrap token 改为定长摘要比较。
- 登录限速的过期清理由每请求扫描改为每分钟一次。
- 错误码细分：重复邮箱 409、未知角色 400、未知权限 400、角色不存在 404。
- 前端 204/空响应不再抛 `SyntaxError`；请求增加 20s 超时，避免加载动画永久卡死。
- 前端链接统一走 http(s) 白名单；上传前校验 12 MB 上限；增加防重复提交与防陈旧响应覆盖。
- 系统指标磁盘统计按平台拆分，非 Linux 平台可编译。

### 移除

- `docker-compose.docker.yml` 与 `docker-compose.no-docker.yml`（被注释开关取代）。

## [1.0.0] - 2026-12-14

首个可发布版本：Go + Vue 3 单体服务，SQLite/MySQL 双后端，登录与 RBAC、导航看板、便签、微应用（静态包 + sandbox iframe）、Docker 集成（标签白名单）、公开访问页、备份恢复脚本，以及 GHCR 多架构发布流水线。
