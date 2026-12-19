# Sun-Panel Next

基于 Vue 3 + Go 的个人导航与应用管理工作台：桌面/移动端自适应布局、分组导航与便签、用户与角色权限、公开工作台、隔离运行的静态微应用。支持 SQLite 单文件与 MySQL 两种持久化方式，随仓库提供 Docker Compose 部署文件与 GHCR 多架构镜像。

## 项目来源与致谢

- 本项目的产品定位与界面形态源自 [Sun-Panel](https://github.com/hslr-s/sun-panel)（作者 [hslr-s](https://github.com/hslr-s) 及贡献者），感谢原项目提供的设计思路与使用体验参考。原项目以 MIT 许可发布。
- 本项目是**独立重写实现**（后端 Go + Gin + GORM，前端 Vue 3 + TypeScript），并非原项目的 fork，代码库中不包含原项目源码。
- 两者**数据与配置互不兼容**：不支持导入旧版 Sun-Panel 的数据库或配置文件，也不能与原版共用同一数据目录。
- 如果你只需要原版已有的功能，请优先使用原项目；本项目面向的是需要更强权限模型、微应用隔离与容器管理能力的场景。

## 功能特性

- **工作台布局**：分组导航卡片、站内筛选搜索、便签与系统状态小组件，桌面与移动端自适应；卡片可选 `1x1`、`2x1`、`1x2`、`2x2`、`2x4`、`full` 尺寸并支持拖拽右下角调整，系统状态小组件支持拖拽排序与调整大小；默认使用原版风格的星空壁纸，也可自定义站点标题（≤40 字符）、图片或渐变壁纸；深色/浅色主题一键切换，界面支持中文/英文切换。
- **卡片能力**：同一张卡片可维护多个地址（每个地址带标签与 scope），并兼容旧的内网/外网/通用三地址写法；「自动」模式按访客所在网络选择地址，也可手动锁定内网或外网，管理员可在导航页顶栏维护基于 Host 的「网络规则」来覆盖默认线路。右键菜单支持新标签页打开、当前页打开、复制链接、编辑、删除，并列出每个地址的打开与内嵌预览入口；卡片支持同组排序与跨分组拖拽。
- **文本卡片**：卡片类型可选“文本”，无需网址，点击卡片弹出详情查看说明与备注；说明与备注支持多行文本（≤500 字符），2x1 以上尺寸的卡片正面会直接展示说明。
- **图标**：内置表情与 Iconify 图标检索，也可上传自定义图标（PNG/JPEG/WebP/GIF/ICO/SVG，≤512KB；SVG 拒绝脚本与外部引用，保留原始颜色）。
- **账户与权限**：首个管理员通过 bootstrap token 初始化，之后关闭初始化入口；也可通过 `SUN_PANEL_ADMIN_USERNAME` / `SUN_PANEL_ADMIN_PASSWORD` 在首次启动时直接创建管理员；Session 使用随机 opaque token，数据库仅存哈希；后端强制 RBAC，普通用户的数据按所有者隔离。
- **公开工作台**：`/public` 默认关闭，管理员开启后只展示被明确勾选为公开的卡片，无需登录即可访问。
- **微应用**：管理员在「系统管理 → 应用」中上传 ZIP 静态包（manifest.json + index.html），校验路径、符号链接、文件类型、数量与展开大小，运行时以 sandbox iframe + 严格 CSP 隔离；manifest 可声明卡片尺寸、入口文件、图标与能力清单。
- **统一的系统管理面板**：工作台右下角的入口打开同一个「系统管理」面板，左侧导航分为「个人与设置」「应用」「系统设置」「用户与角色」「数据导入」（后三项仅管理员可见）。个人设置里直接修改本机密码，应用分区统一管理内置应用与微应用（安装、启停、设置、预览、发布与可信来源）；分组与便签只在工作台首页管理。
- **数据导入**：导入浏览器书签 HTML（Chrome/Edge/Firefox 导出）或 Sun-Panel V1 JSON，自动创建分组与卡片并跳过重复链接。
- **Lucky 同步**：连接 Lucky 后台，把反向代理 Web 服务规则同步为导航卡片（外网域名/内网地址自动写入），支持手动/定时同步、失效卡片标记与已删除规则防复活。
- **持久化**：SQLite 单文件或 MySQL 8.4，统一 GORM 模型与版本化 migration，首次启动自动建表。
- **运维**：健康检查 `/api/v1/health`、备份/恢复脚本、CI 校验与 GHCR amd64/arm64 镜像。

## 技术栈

| 层 | 选型 |
| --- | --- |
| 前端 | Vue 3、TypeScript、Vite（无状态库，组件内 `ref` 管理状态） |
| 后端 | Go 1.27.5、Gin、GORM |
| 数据库 | SQLite（默认）/ MySQL 8.4 |
| 部署 | Docker Compose、GitHub Actions、GHCR |

## 系统要求

- Docker 24+ 与 Compose v2（`docker compose` 子命令）。
- amd64 或 arm64；1 vCPU / 1 GB 内存可运行，建议 2 GB 以上。
- 容器以非 root 用户 UID/GID `10001` 运行，`./data` 需提前授权。
- 生产环境建议放在 HTTPS 反向代理（Caddy/Nginx）之后。

## 快速开始（SQLite）

```bash
git clone https://github.com/0uzu0/sun-panel-next.git
cd sun-panel-next
cp .env.example .env
openssl rand -hex 32        # 生成 BOOTSTRAP_TOKEN
```

编辑 `.env`，至少设置 `BOOTSTRAP_TOKEN`，并把 `APP_BASE_URL` 改成实际访问地址。正式部署保持 `COOKIE_SECURE=true` 并通过 HTTPS 访问；只在本地 HTTP 临时测试时改成 `false`，否则浏览器不会回传 Cookie，登录会表现为“登录后立刻掉线”。

```bash
mkdir -p data
sudo chown -R 10001:10001 data
docker compose up -d
docker compose ps
docker compose logs -f sun-panel
```

默认访问 `http://127.0.0.1:3002`，健康检查 `GET /api/v1/health`。建议 `PUBLISH_ADDRESS=127.0.0.1`，仅由反向代理对外提供 HTTPS。

首次管理员初始化：打开首页点击“首次初始化管理员”，填写 `.env` 中的 `BOOTSTRAP_TOKEN`、邮箱、显示名称和至少 12 位密码。初始化成功后自动登录，bootstrap 入口随即关闭；也可直接调用 `POST /api/v1/auth/bootstrap`。不要把 token 提交到仓库。

### 镜像与更新

镜像由 GitHub Actions 在推送 `main` 或 tag 时构建并推送到 GHCR，本地无需构建。默认拉取 `ghcr.io/0uzu0/sun-panel-next:latest`，也可在 `.env` 中通过 `SUN_PANEL_IMAGE` 固定版本（如 `ghcr.io/0uzu0/sun-panel-next:v1.8.0`；私有镜像需先 `docker login ghcr.io`）：

```bash
docker compose pull sun-panel
docker compose up -d
```

推送 tag 后 GHCR 同时提供版本 tag、SHA tag 与 `latest`。

### 整合式单文件部署

`docker-compose.yml` 自带 SQLite、持久化目录与健康检查，不需要覆盖文件或源码检出，可直接粘贴进 NAS 的 Compose 项目：

```bash
mkdir -p data && sudo chown -R 10001:10001 data
BOOTSTRAP_TOKEN="$(openssl rand -hex 32)" docker compose up -d
```

可选变量：`SUN_PANEL_IMAGE`、`SUN_PANEL_DATA_DIR`（默认 `./data`）、`PUBLISH_ADDRESS`、`PUBLISH_PORT`、`APP_BASE_URL`、`COOKIE_SECURE`。未设置 `BOOTSTRAP_TOKEN` 时 Compose 会直接报错，避免启动一个永远无法初始化的实例。

### 可选：把 Docker socket 挂进容器

需要在容器内访问宿主机 Docker API 时，不需要额外的部署文件，取消 `docker-compose.yml` 里 `sun-panel` 服务 `volumes` 下方的注释即可：

```yaml
    volumes:
      - "${SUN_PANEL_DATA_DIR:-./data}:/app/data"
      - /var/run/docker.sock:/var/run/docker.sock
```

重新创建容器使挂载生效：`docker compose up -d --force-recreate sun-panel`。

> 挂载 socket 等于把宿主机的 Docker 控制权交给容器内进程，可读写任意容器、挂载宿主目录，接近 root 权限。请只在受信任的环境中开启，并在反向代理上限制访问来源。v1.7.0 起内置的 Docker 容器卡片与容器管理页已下线，socket 本身不会自动开启任何功能，仅为你自行接入的外部工具提供通道。

## MySQL 部署

仍使用同一个 `docker-compose.yml`：删除 `sun-panel` 服务里 `#depends_on:` 两行开头的 `#`，并取消文件末尾「MySQL 模式」整段的注释，把 `.env` 中的 `DB_DRIVER` 改为 `mysql`，设置 `DB_MYSQL_USER`、`DB_MYSQL_PASSWORD`、`DB_MYSQL_ROOT_PASSWORD`、`DB_MYSQL_DATABASE`，然后：

```bash
docker compose up -d
```

MySQL 段会等待数据库健康后再启动后端；`DB_MYSQL_PASSWORD` 与 `DB_MYSQL_ROOT_PASSWORD` 必填。SQLite 与 MySQL 使用同一套 GORM 模型和版本化 migration，首次部署自动建表。

## 微应用包

管理员可上传 ZIP 静态微应用包，必须包含 `manifest.json` 与入口文件（默认 `index.html`）。manifest 字段：

| 字段 | 必填 | 说明 |
| --- | --- | --- |
| `key` | 是 | 小写字母/数字/短横线，≤80 字符，与版本共同唯一 |
| `name` | 是 | 展示名称，≤120 字符 |
| `version` | 是 | 版本号，如 `1.0.0` |
| `description` | 否 | ≤500 字符 |
| `entry` | 否 | 包内入口 HTML 相对路径，缺省 `index.html`；必须是包内真实存在的文件 |
| `size` | 否 | 微应用卡片尺寸：`1x1`（默认）、`2x1`、`1x2`、`2x2`、`2x4`、`full`；当前用于「系统管理 → 应用」中的微应用卡片 |
| `icon` | 否 | ≤64 字符，可用 emoji 或文本 |
| `author` / `homepage` | 否 | 作者 ≤120 字符；主页需为 http/https URL |
| `permissions` | 否 | 能力声明白名单：`dashboard.read`、`notes.read`、`notes.write`、`micro_app.storage`、`network`，最多 8 项。只有声明并通过宿主的微应用才能调用对应的平台 API（见下文「平台 API」） |
| `network_domains` | `network` 必填 | 允许通过平台代理访问的主机列表，最多 20 项，每项如 `api.example.com`、`*.example.com`（子域通配）或 `example.com:8443`（锁定端口）；未声明 `network` 权限的清单不能携带该字段 |
| `min_platform_version` | 否 | 例如 `1.2.0`，高于当前平台版本时拒绝上传 |
| `manifest_version` | 否 | 清单版本，缺省为 1；只有 `2` 可以声明下面四个 v2 字段，v1 清单声明它们会被拒绝 |
| `forms` | 否（v2） | 呈现形态，取值 `widget`（「系统管理 → 应用」中的微应用卡片，默认）/ `page`，最多 2 项且不可重复；当前宿主只渲染 `widget` 区域，未提供独立 `page` 页面 |
| `sizes` | 否（v2） | 可选尺寸列表（同 `size` 取值集合），必须包含默认 `size`，默认 `[size]` |
| `settings` | 否（v2） | 每用户设置 schema，最多 12 项：`{key,label,type,default,options}`；`key` 为 `^[a-z][a-z0-9-]{0,39}$`，`type` 为 `string`/`number`/`boolean`/`select`，默认值必须与类型匹配（`select` 的默认值必须在 `options` 内），`select` 选项 1–20 个，`label` ≤80 字符 |

允许的文件类型：HTML/CSS/JS/JSON、PNG/JPEG/WebP、WOFF2、ICO、TXT。上传时会检查压缩包路径、符号链接、文件类型、文件数量与展开大小。包以随机目录存储，运行时通过 sandbox iframe 与严格 CSP 隔离，禁止任意 API 连接、表单提交和弹窗；需要联网的微应用必须声明 `network` 权限与 `network_domains` 白名单，由后端代理转发（目标主机校验 + 内网地址拦截 + 1 MB 响应上限）。仅上传可信代码包。

### 平台 API（manifest v2）

完整的开发、打包、上传、调试与排错流程见 [docs/micro-app-development.md](docs/micro-app-development.md)，仓库中附有可直接上传的最小示例 [examples/hello-counter](examples/hello-counter/)。微应用运行在 `sandbox="allow-scripts"` 的 iframe 中（无同源权限），不能直接调用后端接口；宿主页面通过 `postMessage` 桥接代为调用，并按「已安装 + 已启用 + manifest 声明的权限」逐次校验。在微应用页面引入 SDK：

```html
<script src="/api/v1/micro-apps/sdk.js"></script>
<script>
  sunPanel.onReady(async (app) => {
    // app: {id, key, name, version, forms, settings}
    await sunPanel.storage.set('theme', {mode: 'dark'})
    console.log(await sunPanel.storage.list())
    console.log(await sunPanel.settings.get())
    // 需要声明对应权限：
    // notes.read     -> sunPanel.notes.list()
    // dashboard.read -> sunPanel.dashboard.get()
    // network        -> sunPanel.network.fetch('/…')，目标主机必须在 manifest 的 network_domains 内
  })
</script>
```

| 平台方法 | 所需权限 | 后端接口 |
| --- | --- | --- |
| `settings.get` | 无需声明 | `GET /api/v1/micro-apps/:id/settings`（当前用户/当前微应用） |
| `storage.list/get/set/remove` | `micro_app.storage` | `GET / PUT / DELETE /api/v1/micro-apps/:id/data[/:key]` |
| `notes.list` | `notes.read` | `GET /api/v1/micro-apps/:id/platform/notes` |
| `dashboard.get` | `dashboard.read` | `GET /api/v1/micro-apps/:id/platform/dashboard` |
| `network.fetch` / `network.json` | `network` | `POST /api/v1/micro-apps/:id/network`（平台代理转发） |

数据按（用户、微应用包、key）隔离，key 必须匹配 `^[a-z][a-z0-9-]{0,39}$`，单值 JSON 序列化后 ≤16 KB，每个用户每个微应用最多 100 个 key；设置值按 schema 校验并覆盖默认值。未安装或未启用时返回 403 `micro_app_not_installed`，权限未声明返回 403 `micro_app_permission_denied`。宿主页面同样为已安装微应用提供设置表单（`details` 折叠区），修改后会再次发送 `init` 消息，修改后即时刷新共享设置。

管理员也可登记 HTTPS 可信发布页，来源目录只提供外部下载入口；平台不会自动抓取第三方 URL，以避免 SSRF。

## 数据导入

管理员在「系统管理 → 数据导入」中：

- **浏览器书签**：上传 Chrome/Edge/Firefox 导出的 HTML 书签文件。文件夹会转成分组（嵌套文件夹归到最外层非空文件夹，根级链接归入「书签栏」），书签转成快捷卡片；`javascript:` 等非 http/https 链接与重复链接会被跳过。单次最多新建 500 个分组、5000 张卡片。
- **Sun-Panel V1 数据**：粘贴 V1 的 JSON（`{"items":[...]}`、`{"data":[...]}` 或裸数组均可），每项识别 `name|title`、`url|href`、`desc|description`、`icon|logo`；带 `items` 子数组的对象按分组处理。

导入是增量操作：同名分组会复用，重复链接（同分组同 URL）自动跳过，不会删除已有数据。

## Lucky 反向代理同步

管理员在「系统管理 → Lucky 反向代理同步」中填写 Lucky 后台地址（如 `http://192.168.1.10:16601`）和「安全」页的 OpenToken，即可把 Lucky 的 Web 服务规则同步成导航卡片：

- 每条启用中的反向代理规则生成一张卡片：外网域名作为默认/外网地址，后端地址作为内网地址，标题取备注（无备注时取域名首段）。
- 支持手动「立即同步」与后台自动同步（最小间隔 15 分钟），按规则 ID 幂等更新，不会重复创建卡片。
- Lucky 中删除的规则不会删除卡片，只标记为「失效」（卡片虚线弱化并显示失效角标），可在管理面板一键清理。
- 手动删除的 Lucky 卡片会被记录，后续同步不会再次创建；点击「恢复已跳过规则并同步」可清空该记录并重新生成。

## 主题与语言

顶栏提供主题与语言开关，选择保存在浏览器 `localStorage`（`sunpanel.theme`、`sunpanel.lang`），不同设备可各自设置。主题通过 `<html data-theme="light">` 切换，样式全部由 CSS 变量驱动；语言默认中文，可切换英文。管理员面板目前保持中文。

## 备份与恢复

SQLite 数据库与微应用文件都在 `./data`。容器以 UID/GID `10001` 运行，手动备份与恢复建议用 root 执行维护脚本：

```bash
sudo ./scripts/backup.sh                                              # 输出到 ./backups/sun-panel-backup-<UTC时间>.tar.gz
sudo ./scripts/restore.sh ./backups/sun-panel-backup-YYYYMMDD-HHMMSS.tar.gz
```

- 备份脚本在 SQLite 模式下短暂停止应用以保证数据库文件一致，MySQL 模式使用 `mysqldump --single-transaction`；生成后立即用 `tar -tzf` 校验归档完整性，失败即报错而不是留下半成品。
- 恢复脚本会先为当前状态生成一份备份，恢复失败时尝试自动回滚；恢复后会把 `./data` 重新 `chown` 到 `10001:10001`，并在 MySQL 模式下等待数据库就绪后再导入。
- 可用环境变量：`BACKUP_DIR`（默认 `./backups`）、`RETENTION_DAYS`（默认 14 天，`0` 表示不清理）、`COMPOSE_FILES`（默认 `docker-compose.yml`）。
- 备份文件包含 `.env`（内含密钥），脚本以 `umask 077` 和 `600` 权限写入，请勿放进 Web 根目录。

宿主机 cron 示例（每天 2:30，保留 14 天，请替换为实际路径并确保备份目录仅管理员可读）：

```cron
30 2 * * * cd /opt/sun-panel-next && BACKUP_DIR=/var/backups/sun-panel ./scripts/backup.sh >> /var/log/sun-panel-backup.log 2>&1
```

建议定期把备份复制到异机或对象存储，并在独立环境演练恢复。

## 更新

```bash
docker compose pull sun-panel
docker compose up -d --no-build
docker compose logs --tail=200 sun-panel
```

升级前先备份。GitHub Actions 在 PR 上执行后端测试、格式与 vet 检查、前端构建、Compose 校验和容器 smoke test；推送到 `main` 或 `vX.Y.Z` tag 时全部通过后才发布 GHCR amd64/arm64 镜像。`main` 更新发布 `main`、SHA 与 `latest`；版本 tag 额外创建 GitHub Release。

## 版本与发布

版本号遵循语义化版本，唯一来源是根目录 [`VERSION`](VERSION)，发布标签为附注标签 `vX.Y.Z`，预发布使用 `vX.Y.Z-rc.N`。

- **MAJOR**：破坏性变更，例如 `/api/v1` 路径或响应结构不兼容、数据库需要手工迁移、环境变量改名或删除、部署文件被移除。
- **MINOR**：向后兼容的新功能，例如新接口、新设置项、新增部署文件。
- **PATCH**：向后兼容的修复、文档与依赖更新。

发布步骤：

1. 更新 `VERSION`、`CHANGELOG.md`，并同步 `frontend/package.json` 的 `version`；
2. 把功能改动、版本号与 `CHANGELOG.md` 合并成单个提交，提交信息为 `feat: vX.Y.Z <描述>`（修复类可用 `fix:`），不再单独提交 `chore(release)`；
3. 在该提交上打附注标签 `git tag -a vX.Y.Z -m "vX.Y.Z"`，推送分支与标签；
4. 标签流水线验证通过后发布 GHCR 镜像（`vX.Y.Z`、`sha-*`、`latest`）与 GitHub Release。

运行中的版本可用 `curl http://127.0.0.1:3002/api/v1/health` 查看 `version` 字段。

## 常见问题

**登录成功后立刻回到登录页。** `COOKIE_SECURE=true` 但通过 HTTP 访问时浏览器不会回传 Cookie。改用 HTTPS，或仅在本地测试时把 `COOKIE_SECURE` 设为 `false`。

**初始化入口不见了 / 提示 bootstrap 已关闭（409 `bootstrap_closed`）。** 只有数据库中还没有用户时 bootstrap 才可用；一旦初始化成功就永久关闭，不提供后门。

**初始化返回 401 `invalid_bootstrap_token`。** `BOOTSTRAP_TOKEN` 不匹配，检查 `.env` 与实际容器环境变量是否一致（修改 `.env` 后需要重建容器）。

**管理员忘记密码。** 管理员可在「系统管理 → 用户与角色」中点击目标账号的「重置密码」按钮重置（也可用 `PUT /api/v1/admin/users/:id/password`，需 `system.admin` 权限，body `{"password":"至少12位"}`），被重置账号的现有会话会立即失效。若连一个可用管理员都没有，只能通过直接修改数据库恢复，请务必提前保留至少两个管理员账号。

**容器启动失败，日志提示 `permission denied`。** `./data` 所有者不对，执行 `sudo chown -R 10001:10001 data`。

**端口被占用。** 修改 `PUBLISH_PORT`（或 `HTTP_PORT`），默认 `3002`。

**微应用上传被拒绝。** 检查是否包含 `manifest.json` 与 `index.html`、`permissions` 是否只包含白名单权限且不超过 8 项、是否混入不允许的文件类型或符号链接、是否超出大小与数量限制。

**微应用能打开但白屏 / 资源被拦截。** `APP_BASE_URL` 与实际访问地址不一致。微应用的资源地址和严格 CSP 都锚定该来源，请把它设置成浏览器里实际使用的 `scheme://host[:port]`，修改后重建容器。

**公开页 404。** `/public` 默认关闭，需管理员开启公开访问并勾选要公开的卡片。

## 已知限制

- 不支持导入旧版 Sun-Panel 的数据库或配置，两者不能共用数据目录；V1 仅支持通过 JSON 导入导航数据。
- 微应用仅支持静态包，没有后端运行时；平台能力通过宿主 `postMessage` 桥接按声明权限开放（存储、自身设置、便签与工作台只读数据）。`forms: ["page"]` 尚未提供独立页面宿主，`sizes` 仅保存元数据，当前没有用户切换卡片尺寸的界面。
- 界面英文翻译覆盖工作台与「系统管理」面板外壳，管理员分区的具体内容仍为中文。
- 系统状态小组件是容器视角（`/proc`、容器根文件系统、容器网络累计流量）加 Go 进程指标，不等同于宿主机完整监控。
- 面向单实例部署，没有集群与高可用；MySQL 模式下微应用文件仍保存在本地卷，多实例共享存储未做验证。
- 没有组织/多租户模型：用户数据按所有者隔离，管理员统一管理用户与系统设置。
- 登录限速是进程内计数：单实例有效，多副本时每个副本各自计数。
- 数据库迁移在启动时执行，没有跨进程锁；MySQL 模式下请避免多个副本同时首次启动。
- 用户与便签列表没有分页，数据量很大时响应会变慢。

## 开发

后端（需要 Go 1.27 或更高；SQLite 驱动是纯 Go 实现，`CGO_ENABLED=0` 也能编译并跑全部测试，无需 gcc）：

```bash
cd backend
BOOTSTRAP_TOKEN="$(openssl rand -hex 32)" go run ./cmd/server
```

前端：

```bash
cd frontend
npm install
npm run dev
```

提交前建议执行：

```bash
cd backend && gofmt -l . && go vet ./... && go test ./...
cd frontend && npm run build
```

界面样式以仓库根目录的 [DESIGN.md](DESIGN.md) 为唯一规范（令牌、圆角、间距、动效与组件清单），`frontend/src/style.css` 中的令牌与之一一对应；改样式前先改规范，再同步 CSS。

## 目录结构

```text
backend/                 Go 服务（cmd/server、internal/{config,database,httpapi,security}）
frontend/                Vue 3 前端（src/{App.vue,AdminSections.vue,api.ts,i18n.ts}）
scripts/                 backup.sh、restore.sh、smoke-test.sh
docs/                    部署与微应用开发文档（micro-app-development.md）
examples/hello-counter/  可上传的最小微应用示例
DESIGN.md                界面设计规范（令牌 / 组件 / 动效）
docker-compose.yml       单容器部署（默认 SQLite，取消末尾注释启用 MySQL）
```

## 安全说明

- 首次管理员通过 bootstrap token 初始化，不提供固定默认密码。
- Session 使用随机 opaque token，数据库只存 hash；密码使用安全哈希。
- 登录限速、跨来源写请求拦截、HttpOnly/Secure/SameSite Cookie。
- 后端强制 RBAC；用户、便签与导航数据按所有者隔离。
- 公开访问默认关闭；微应用仅在 sandbox iframe 中运行。
- 建议始终通过 HTTPS 反向代理访问，并限制管理端网络范围。

## 许可与致谢

- 原项目 [Sun-Panel](https://github.com/hslr-s/sun-panel) 使用 MIT 许可，本项目在 README 中保留对其的致谢与链接。
- 本仓库目前尚未附带 `LICENSE` 文件；在补充许可证之前，请勿默认其可自由再分发或商用。
