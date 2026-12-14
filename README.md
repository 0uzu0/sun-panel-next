# Sun-Panel Next

独立增强版个人导航与应用管理平台。统一工作台模式，支持桌面与移动端、SQLite/MySQL、用户与角色权限、内置工具、隔离微应用和受控 Docker 管理。

## 技术栈
- 前端：Vue 3、TypeScript、Vite、Pinia
- 后端：Go 1.27.5、Gin、GORM
- 数据库：SQLite / MySQL 8.4
- 部署：Docker Compose、GitHub Actions、GHCR

## SQLite 快速部署

```bash
git clone https://github.com/0uzu0/sun-panel-next.git
cd sun-panel-next
cp .env.example .env
openssl rand -hex 32
```

编辑 .env，至少将 BOOTSTRAP_TOKEN 设置为刚生成的随机值，并按实际访问域名修改 APP_BASE_URL。正式部署默认保持 COOKIE_SECURE=true 并使用 HTTPS 反向代理；只有本地临时 HTTP 测试时才设为 false。首次启动前创建并授权持久化目录（容器以 UID/GID 10001 非 root 用户运行）：

```bash
mkdir -p data
sudo chown -R 10001:10001 data
```

建议 PUBLISH_ADDRESS=127.0.0.1，仅由 Caddy/Nginx 提供 HTTPS。若需要获取真实客户端 IP，在 TRUSTED_PROXIES 中只填写反向代理的固定 IP/CIDR，不要填写 0.0.0.0/0。

```bash
docker compose up -d
docker compose ps
docker compose logs -f sun-panel
```


### 使用 GHCR 预构建镜像

如果不想在服务器本地编译，可使用 GitHub Container Registry 已发布的镜像。在 `.env` 中设置 `SUN_PANEL_IMAGE=ghcr.io/0uzu0/sun-panel-next:latest`。私有镜像需要先用具有 `read:packages` 权限的 GitHub Personal Access Token 登录：

```bash
docker login ghcr.io -u YOUR_GITHUB_USERNAME
docker compose pull sun-panel
docker compose up -d --no-build
```

若希望从当前源码构建，则执行 `docker compose up -d --build`。发布 tag 后，GHCR 会同时提供版本 tag、SHA tag 和 `latest`。

默认本机地址 http://127.0.0.1:3002，健康检查 GET /api/v1/health。

首次管理员初始化：打开首页点击“首次初始化管理员”，填写 .env 中的 BOOTSTRAP_TOKEN、邮箱、显示名称和至少 12 位密码。初始化成功后自动登录，bootstrap 随即关闭。也可使用 POST /api/v1/auth/bootstrap。不要将 token 提交到代码仓库。

### 单文件 SQLite 部署

不想维护 .env 和覆盖文件、也不需要从源码构建时，使用仓库根目录的整合式部署文件。它已包含 SQLite、持久化目录和 /var/run/docker.sock 挂载，可以直接粘贴到 NAS 的 Compose 项目里：

```bash
mkdir -p data && sudo chown -R 10001:10001 data
BOOTSTRAP_TOKEN="$(openssl rand -hex 32)" docker compose -f docker-compose.sqlite.yml up -d
```

可选变量：`SUN_PANEL_IMAGE`、`SUN_PANEL_DATA_DIR`（默认 `./data`）、`PUBLISH_ADDRESS`、`PUBLISH_PORT`、`APP_BASE_URL`、`COOKIE_SECURE`、`TRUSTED_PROXIES`、`DOCKER_GID`、`DOCKER_SOCKET_PATH`。未设置 `BOOTSTRAP_TOKEN` 时 compose 会直接报错，避免启动一个无法初始化的实例。

## MySQL 部署

在 .env 设置 DB_MYSQL_USER、DB_MYSQL_PASSWORD、DB_MYSQL_ROOT_PASSWORD 和 DB_MYSQL_DATABASE，然后执行：

```bash
docker compose -f docker-compose.yml -f docker-compose.mysql.yml up -d
```

SQLite 和 MySQL 使用统一 GORM 模型和版本化 migration。首次部署自动建表。不支持旧版 Sun-Panel 数据库或配置导入。

## Docker 集成（高权限，默认已挂载、默认关闭）

`/var/run/docker.sock` 现在由 `docker-compose.yml` 和 `docker-compose.sqlite.yml` 直接挂进容器，启用 Docker 集成不再需要额外的部署文件；旧的 `docker-compose.docker.yml` 保留为空操作兼容层，原有命令仍然可用。

Docker Socket 的访问权限通常等同于宿主机 root，因此后端在管理员于系统设置中开启 Docker Integration 之前，对所有 Docker 接口一律返回 403；开启后也只管理带 Docker label `sunpanel.managed=true` 的容器和镜像。启用步骤：

1. 在宿主机执行 `stat -c '%g' /var/run/docker.sock` 取得 socket 的组 GID（socket 为 0666 时可跳过）。
2. 在 .env 设置 `DOCKER_GID=<该 GID>`，然后 `docker compose up -d`。
3. 管理员在系统设置中主动开启 Docker Integration。

不需要 Docker 集成时，用硬化覆盖文件移除挂载（需要 Docker Compose v2.24.4+ 的 `!override` / `!reset` 支持）：

```bash
docker compose -f docker-compose.yml -f docker-compose.no-docker.yml up -d
```

也可以直接注释掉 compose 文件中的 socket 挂载行。只读挂载 Socket 不会限制 Docker API 写操作；请只在可信的管理环境启用。

## 微应用包

管理员可上传 ZIP 静态微应用包。必须包含 manifest.json 和 index.html。Manifest 字段包括 key、name、version、description、permissions；目前 permissions 必须为空数组。仅允许 HTML/CSS/JS/JSON、PNG/JPEG/WebP、WOFF2、ICO、TXT。上传检查压缩包路径、符号链接、文件类型、文件数量和展开大小。包使用随机目录存储，并通过 sandbox iframe 和严格 CSP 隔离；禁止任意 API 连接、表单提交和弹窗。仅上传可信代码包。管理员可登记 HTTPS 可信发布页，来源目录只提供外部下载入口；平台不自动抓取第三方 URL，以避免 SSRF。

## 备份与恢复

SQLite 数据库和微应用文件位于 ./data。容器以 UID/GID 10001 运行，手动备份与恢复建议使用 root 权限调用维护脚本：

```bash
sudo ./scripts/backup.sh
sudo ./scripts/restore.sh ./backups/sun-panel-backup-YYYYMMDD-HHMMSS.tar.gz
```

备份脚本会在 SQLite 模式短暂停止应用，MySQL 模式使用 mysqldump；恢复脚本会先生成当前状态备份，并在恢复失败时尝试回滚。MySQL 模式同时备份数据库和 ./data 中的微应用文件。备份文件不要放在 Web 根目录。

自动定时备份可使用宿主机 cron（以下示例每天凌晨 2:30 执行，备份保留 14 天；请将目录替换为实际部署路径，并确保备份目录仅管理员可读）：

```cron
30 2 * * * cd /opt/sun-panel-next && BACKUP_DIR=/var/backups/sun-panel ./scripts/backup.sh >> /var/log/sun-panel-backup.log 2>&1
```

SQLite 备份会短暂停止应用以确保数据库文件一致；MySQL 使用 `mysqldump --single-transaction`。建议将备份定期复制到异机或对象存储，并定期在独立环境演练恢复。

## 更新

```bash
docker compose pull sun-panel
docker compose up -d --no-build
docker compose logs --tail=200 sun-panel
```

GitHub Actions 在 PR 上执行验证；推送到 main 或 `vX.Y.Z` tag 时，会先执行后端测试、前端构建、Compose 校验和容器 smoke test，全部通过后才发布 GHCR amd64/arm64 镜像。main 更新发布 `main`、SHA 和 `latest`；版本 tag 额外创建 GitHub Release。

## 开发

```bash
cd backend
BOOTSTRAP_TOKEN="$(openssl rand -hex 32)" go run ./cmd/server
```

另开终端：

```bash
cd frontend
npm install
npm run dev
```

## 安全说明
- 首次管理员 bootstrap，不提供固定默认密码。
- Session 使用随机 opaque token，数据库只存 hash；密码采用安全哈希。
- 登录限速、跨来源写请求拦截、HttpOnly/Secure/SameSite Cookie。
- 后端强制 RBAC；用户、便签和导航数据按所有者隔离。
- 公开访问默认关闭；Docker 集成默认关闭。
- 微应用仅以 sandbox iframe 运行。
- 建议始终通过 HTTPS 反向代理访问，并限制管理端网络范围。

公开工作台通过 /public 访问，默认关闭；管理员开启后，只展示用户明确勾选为公开的导航卡片。系统状态小组件显示容器可见的运行环境指标（Linux `/proc`、容器根文件系统和容器网络累计流量）以及 Go 服务进程指标，不等同于宿主机完整监控。
