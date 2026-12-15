# 部署文件（NAS / 反向代理场景）

`deploy/compose.yml` 是“后端 + 静态前端”的两容器部署：前端容器监听 `HTTP_PORT`（默认 8080），把 `/api` 反向代理到后端；后端只在内网 `expose` 3002，不直接对外。

## 前置

```sh
cp ../.env.example .env
```

`deploy/.env` 中至少需要填写：

| 变量 | 说明 |
| --- | --- |
| `BOOTSTRAP_TOKEN` | 首次管理员初始化令牌，`openssl rand -hex 32` 生成，未设置时 Compose 直接报错 |
| `APP_BASE_URL` | 用户实际访问的完整地址（如 `https://panel.example.com`）。微应用资源与严格 CSP 都锚定这个来源，填错会导致微应用白屏 |
| `COOKIE_SECURE` | 通过 HTTPS 访问时保持 `true`；纯 HTTP 内网测试时改为 `false`，否则登录后 Cookie 不会回传 |
| `TRUSTED_PROXIES` | 前面还有反向代理时填写其固定 IP/CIDR，用于识别真实客户端 IP；不要填 `0.0.0.0/0` |
| `HTTP_PORT` | 前端容器对外端口，默认 `8080` |

## SQLite（默认）

```sh
docker compose --env-file .env -f compose.yml up -d --build
```

访问 `http://SERVER:8080`（或自定义的 `HTTP_PORT`），健康检查走 `GET /api/v1/health`。生产环境请在 8080 前再加一层 TLS 反向代理，或直接由 NAS 自带的反向代理提供 HTTPS。

首次管理员：打开首页点击“首次初始化管理员”，填写 `BOOTSTRAP_TOKEN`、邮箱、显示名称和至少 12 位密码；初始化成功后入口关闭，也可直接 `POST /api/v1/auth/bootstrap`。

## MySQL

在 `deploy/.env` 中设置 `DB_DRIVER=mysql`、`DB_MYSQL_PASSWORD`、`DB_MYSQL_ROOT_PASSWORD`（可另设 `DB_MYSQL_USER`、`DB_MYSQL_DATABASE`），然后：

```sh
docker compose --env-file .env -f compose.yml --profile mysql up -d --build
```

`mysql` 服务只在 `mysql` profile 下启动，后端通过 `service_healthy` 等待数据库就绪。生产环境请替换示例密码、限制数据库网络访问范围，并做异地备份。

## 数据与备份

- SQLite 数据库与微应用文件在卷 `sun_panel_data`（容器内 `/app/data`，UID/GID 10001）。
- MySQL 数据在卷 `mysql_data`。
- 在仓库根目录用维护脚本备份/恢复本部署：

  ```sh
  COMPOSE_FILES=deploy/compose.yml sudo ./scripts/backup.sh
  COMPOSE_FILES=deploy/compose.yml sudo ./scripts/restore.sh ./backups/sun-panel-backup-YYYYMMDD-HHMMSS.tar.gz
  ```

  升级前先备份。脚本在 SQLite 模式下会短暂停止 `backend` 服务以保证文件一致。

## Docker 集成（可选，高权限）

socket 挂载在 `backend.volumes` 中以注释形式保留：取消注释即启用，重新注释即关闭，不需要额外的部署文件。

1. 宿主机执行 `stat -c '%g' /var/run/docker.sock` 取得 socket 组 GID（socket 为 `0666` 时可跳过）。
2. 在 `deploy/.env` 设置 `DOCKER_GID=<该 GID>`。
3. 取消 `deploy/compose.yml` 中 socket 挂载那一行的注释，`docker compose --env-file .env -f compose.yml up -d`。
4. 管理员在系统设置中开启 Docker Integration。

`group_add` 常驻文件，默认值 `100` 是镜像内 `app` 组自身的 GID（等同不额外授权）。开启后可查看并管理宿主机上的全部容器与镜像（不再依赖 `sunpanel.managed` 标签）。Docker API 权限等同宿主机 root，只读挂载 socket 并不能限制写操作，请仅在可信管理环境启用。

## 升级

```sh
git pull
docker compose --env-file .env -f compose.yml up -d --build
docker compose --env-file .env -f compose.yml logs --tail=200 backend
```
