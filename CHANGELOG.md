# 变更日志

本项目遵循[语义化版本](https://semver.org/lang/zh-CN/)。版本号的唯一来源是仓库根目录的 [`VERSION`](VERSION)，发布标签为 `vX.Y.Z`。

## [Unreleased]

### 移除

- **前后端分离部署文件**：删除 `deploy/` 目录（`compose.yml`、`Dockerfile.backend`、`Dockerfile.frontend`、`nginx.conf`、`README.md`）。前端已由根目录 `Dockerfile` 构建进后端静态资源，前后端始终在同一个容器中运行，不再保留两容器部署方式。
- **本地构建**：`docker-compose.yml` 移除 `build` 配置，Compose 只使用 GHCR 镜像，不再在本地构建；镜像由 GitHub Actions 在推送 `main` 或 tag 时构建发布。
- **多余的 Compose 文件**：删除 `docker-compose.sqlite.yml` 与 `docker-compose.mysql.yml`，只保留 `docker-compose.yml`。SQLite 仍是默认模式；切换 MySQL 只需删除 `sun-panel` 服务里 `#depends_on:` 两行开头的 `#`，并取消文件末尾「MySQL 模式」整段的注释，无需再准备覆盖文件。

### 变更

- **首页卡片改为宽卡布局**：导航卡片由竖排方块改为「图标 + 标题」横排宽卡（图标在左、标题与描述在右），分组标题保持左对齐，整体排布对齐原版 Sun-Panel；外链图标被防盗链拦截时回退为箭头符号，不再出现破图占位。
- **界面细节打磨**：首页头部、搜索框、设置项、系统管理面板统一到同一套设计令牌；修复搜索框在居中头部下被拉伸成超长竖条、渐变壁纸预设行被 flex 换行挤成多行的问题；搜索引擎图标加载失败时回退为文字缩写，不再留下空白。
- **CI 与发布流程同步**：两个工作流改为只校验 `docker-compose.yml`，并额外校验取消注释后的 MySQL 变体；Docker socket 检查收敛到唯一部署文件。
- **Docker socket 挂载回到单一部署文件**：`docker-compose.yml` 的 `volumes` 中提供 `/var/run/docker.sock` 的可选挂载行（默认注释），需要时取消注释即可，无需额外的 Compose 文件；README 补充开启方式与权限风险说明。

## [1.8.0] - 2026-12-16

### 新增

- **Lucky 反向代理同步**：系统设置中配置 Lucky 后台地址与 OpenToken 后，可把 Lucky 的 Web 服务规则同步为导航卡片（外网域名作为访问地址、后端地址作为内网地址）；支持手动同步与后台定时同步（最小 15 分钟），按规则 ID 幂等更新；Lucky 中删除的规则会把卡片标记为「失效」而不是删除，手动删除的卡片会记录并防止再次创建，可一键恢复已跳过规则。
- **壁纸管理**：支持在系统设置中上传、删除壁纸并设为首页背景，可调节壁纸遮罩浓度（0–80%）。
- **站点 Logo 与标题开关**：可上传站点 Logo（或填写图片地址），并可分别开关 Logo 与标题的显示。
- **主题模式与界面缩放**：主题支持浅色、深色、跟随系统三档；个人设置中可调整界面缩放（90%–150%）。
- **卡片简洁模式**：个人设置中可开启仅显示图标的卡片简洁模式。
- **自定义搜索引擎**：顶部搜索框支持添加、移除自定义搜索引擎（保存在当前浏览器），并保留原有内置引擎。

### 变更

- **界面统一重设计**：新增 `DESIGN.md` 设计规范，全局样式全面改用设计令牌，统一圆角、间距、动效与焦点环，修复浅色主题下玻璃组件的对比度问题。

## [1.7.0] - 2026-12-15

### 移除

- **Docker 集成整体下线**：删除 `/api/v1/admin/docker/*` 全部接口、`docker_integration_enabled` 系统开关、`DOCKER_SOCKET_PATH`/`DOCKER_GID` 配置、容器卡片类型（`kind=docker`）、前端容器管理页以及镜像入口脚本的降权逻辑；`docker-compose.yml`、`docker-compose.sqlite.yml`、`docker-compose.mysql.yml` 与 `deploy/compose.yml` 不再挂载 `/var/run/docker.sock`，`.env.example` 同步删除相关变量。迁移 18 `remove_docker_integration` 会把已有容器卡片转换为私有文本卡片并保留标题、图标与备注。
- **反向代理相关配置**：移除 `TRUSTED_PROXIES` 与 Gin 的可信代理设置，服务端只使用直连对端地址，不再解析 `X-Forwarded-For` 等客户端伪造的转发头。

### 新增

- **统一的「系统管理」面板**：工作台右下角入口打开同一个面板，左侧导航分为「个人与设置」「应用」「系统设置」「用户与角色」「数据导入」（后三项仅管理员可见）；个人设置内可直接修改本机密码，应用分区统一管理内置应用与微应用（安装、启停、设置、预览、发布与可信来源）。
- **SQLite 一体化部署文件**：`docker-compose.sqlite.yml` 保持单文件可粘贴部署（镜像直出、SQLite 单文件数据目录、只读根文件系统、丢弃全部 capabilities），无需 `.env`、覆盖文件或源码检出。

### 变更

- **分组与便签只在首页管理**：分组的新建、重命名、删除与便签编辑从管理面板移除，统一在工作台首页完成；管理员面板不再包含分组管理区块。
- **卡片说明与备注**：快捷卡片的说明（description）与备注（note）现在可编辑、可检索，并在卡片尺寸大于 `1x1` 时显示说明文字；文本卡片点击后展开完整内容。

### 测试

- CI 中原先「验证 Docker socket 已挂载」的步骤改为反向校验：任何部署文件一旦出现 `docker.sock` 引用即判定失败。

## [1.6.1] - 2026-12-15

### 修复

- **卡片尺寸不生效**：卡片编辑器中创建的 `1x1`、`2x1`、`1x2`、`2x2`、`2x4`、`full` 尺寸现在会实际应用到工作台网格与卡片外壳；卡片右下角支持拖拽调整大小，点击或键盘回车/空格可循环切换尺寸，布局保存失败时回滚并提示。
- **系统状态小组件布局固定**：系统状态标题下新增拖拽排序、前移/后移按钮与右下角拖拽调整大小；CPU、内存、磁盘的顺序和尺寸按用户保存到数据库（migration 17），刷新后保持。
- **移动端布局**：窄屏下监控小组件强制单列，避免大尺寸卡片挤出隐式列；触屏设备始终显示卡片与系统状态的调整手柄。

### 移除

- **自动获取网站图标**：完整删除 `POST /api/v1/icons/fetch`、抓取实现与测试、前端「自动获取」页签与 API 错误码、相关 README 说明；图标选择器保留表情、Iconify 与上传三种方式。

### 测试

- 新增系统状态布局后端测试，覆盖默认创建、合法布局持久化、顺序与尺寸回读，以及缺失、重复或非法尺寸的校验；前端布局入口已通过浏览器验证尺寸应用、拖拽/点击调整、刷新后持久化与移动端渲染；后端全量测试、前端构建通过。

## [1.6.0] - 2026-12-15

### 新增

- **自动获取网站图标**：卡片编辑器的图标选择器新增「自动获取」页签，也可直接使用卡片已填写的网站地址；后端 `POST /api/v1/icons/fetch` 抓取页面声明的 `icon`/`apple-touch-icon`/`msapplication-TileImage`，未找到时回退 `/favicon.ico`，校验为 PNG/JPEG/WebP/GIF/ICO 后存入图标库并返回站内图标地址，同一图片自动去重。应用入口填写的 URL 同样适用，可直接获取应用图标。
- **抓取安全限制**：仅允许登录用户显式触发；只接受 `http`/`https`，拒绝 userinfo；单请求 8 秒、总时长 20 秒、最多 5 次重定向与 12 个候选；页面最多读取 512KB、图标最多 512KB；允许 NAS 常用的局域网地址，拒绝回环、链路本地、组播、CGNAT、协议保留与保留网段，宿主机解析后按 IP 直连并禁用代理，防止借卡片地址探测本机或云元数据端点。
- **微应用开发指南与示例**：新增 `docs/micro-app-development.md` 与可上传的 `examples/hello-counter`，说明 manifest 约束、平台 API、设置推送与常见故障排查；README 同步更新尺寸与呈现形态的当前能力边界。

### 修复

- **图标上传响应**：`POST /api/v1/uploads/icons` 上传成功后前端按顶层 `IconUploaded` 解析，修复选择上传图标后不生效的问题；图标选择器现在也接受 ICO 上传。
- **图标接口错误提示**：补充自动获取、上传与删除相关错误码的中文说明。
- **本地开发代理**：Vite `/api` 代理不再改写 Host，修复 `npm run dev` 下 POST 请求被后端同源校验拒绝的问题。

### 变更

- **移除分享链接**：删除 `/share/:token` 页面、分享 API 与管理入口，迁移 `remove_share_links` 清理已废弃的分享数据表。
- **图标选择器界面**：改用统一的对话框容器与深浅主题变量，补齐按钮 `type`、可访问性标签与窄屏布局。

### 测试

- 新增抓取测试：页面声明图标（含 `<base>` 相对地址）入库与去重、`/favicon.ico` 回退、缺失/非法 URL、回环与 localhost 拦截、SVG 与超限图片拒绝、URL 规范化与保留地址过滤；新增微应用示例与文档测试；后端全量测试、前端构建通过。

## [1.5.3] - 2026-12-15

### 新增

- **自定义站点标题**：系统管理「外观与壁纸」新增站点标题设置（最多 40 个字符），公开设置接口向访客下发；首页与公开工作台顶部及浏览器标题实时更新，留空恢复默认 `Sun-Panel`。
- **首页便签小组件**：已启用便签应用时，工作台首页直接展示便签列表并支持添加与删除，无需先打开应用中心。

### 修复

- **默认首页背景**：内置原版风格星空壁纸 `frontend/public/sun-panel-default-bg.webp`，未配置自定义壁纸时使用该背景；首页文字在深色与浅色主题下保持白色与深色遮罩，对比度一致。
- **搜索下拉框**：修复搜索设置弹层中复选框被全局输入框宽度与高度撑大的问题，选项按钮与「新窗口打开搜索结果」还原为紧凑布局。
- **长站点标题**：顶栏标题在窄屏下自动省略，分隔线与时钟保持完整不被挤压。

### 变更

- **系统设置注册表**：后端以 `settingDefinitions` 统一声明可写设置的类型、是否公开与默认值，新增设置项无需修改 `PublicSettings` 的键列表；写入设置时自动创建缺失的设置行，并对站点标题长度做服务端校验。
- **管理面板**：站点标题保存按钮根据未保存更改状态启用，避免重复提交。

## [1.5.2] - 2026-12-15

### 变更

- **工作台回归原版布局**：顶部统一为 Sun-Panel 标志与时钟，下方依次是搜索框、服务运行状态和分组图标墙；移除了首页标题栏、底部页脚链接与卡片内常驻操作按钮，操作入口统一收进右键菜单和分组悬停工具。首页背景在浅色主题下仍保持深色，文字和图标对比度与原版一致。
- **公开工作台**：复用登录后的头部与图标墙样式，公开页也支持站内筛选搜索；空分组不再占用页面，搜索无结果时显示明确提示。
- **系统应用**：弹窗改为原版风格的居中圆角卡片，左侧导航区分个人设置、应用管理、便签与微应用、系统管理、修改密码和退出；分组的新建、重命名和删除入口集中在「应用管理」中，首页只在没有分组时提供新建分组按钮。
- **应用中心职责**：应用中心只负责应用的安装、启停与管理；已启用的时钟、搜索、服务状态、便签与微应用小组件直接展示在工作台首页，登录后自动加载。

### 修复

- 搜索状态和分组视图联动：输入关键词时实时过滤卡片与分组，清空或按 Esc 后恢复；切换主题、语言或窗口尺寸时布局保持稳定。

## [1.5.1] - 2026-12-15

### 修复

- **图标保存失败**：卡片图标字段上限由 32 字符放宽到 512 字符，覆盖数据库列、接口校验、导入与卡片表单；新增数据库迁移 15 放宽列宽，使 `/api/v1/uploads/icons/...` 上传的图标地址可以正常保存。
- **Docker 数据加载**：Compose 部署默认挂载 `/var/run/docker.sock`，容器入口脚本自动识别 socket 组并降权到非 root 用户；Docker 相关错误码补充明确提示，不再只显示“请求失败”。
- **管理面板颜色不跟随主题**：管理面板样式改用全局主题变量，深浅色切换立即生效。

### 变更

- **应用中心与工作台**：应用中心只负责安装、启停与管理；已启用的时钟、搜索、系统状态、便签与微应用小组件显示在工作台首页。登录后自动加载小组件，无需先打开应用中心。
- **部署文件**：`docker-compose.yml`、`docker-compose.sqlite.yml`、`deploy/compose.yml` 默认包含 Docker socket 挂载，SQLite 一体化部署文件保持独立可用。

### 测试

- 新增图标地址长度回归测试（90 字符地址可保存、513 字符被拒绝）；后端测试、前端构建与 Compose 配置校验通过。

## [1.5.0] - 2026-12-15

### 新增

- **卡片多地址**：卡片新增 `addresses` 字段（`[{label, scope, url}]`，最多 20 个），数据库新增 `card_addresses` 表并保留旧 URL 列的镜像兼容；旧卡片读取时自动合成为地址列表。
- **网络规则**：新增 `GET/PUT /api/v1/network-rules`，管理员可配置按 Host 匹配的线路覆盖规则（`default`/`lan`/`wan`），导航页「自动」模式优先使用规则结果。
- **右键多地址菜单与内嵌预览**：右键菜单逐个列出卡片地址，可新标签打开、当前页打开或在新弹窗内嵌预览（sandbox iframe）。
- **Docker 导航卡片**：卡片类型新增 `docker`，点击后弹出宿主机容器列表，支持启动、停止、重启与刷新。
- **环境变量初始化管理员**：首次启动时可通过 `SUN_PANEL_ADMIN_USERNAME` / `SUN_PANEL_ADMIN_PASSWORD` 创建首个管理员（已存在用户时忽略）。
- **登录页忘记密码提示**：登录对话框增加忘记密码入口与提示文案。

### 测试

- 新增卡片地址、网络规则与环境变量初始化的后端测试；前端类型检查与构建通过。

## [1.4.0] - 2026-12-15

### 变更

- **Docker 集成管理全部容器与镜像**：不再按 `sunpanel.managed=true` 标签过滤，开启后在系统设置中可查看宿主机上的全部容器与镜像，并对任意容器执行启动、停止、重启、查看资源与日志；容器不存在时错误码改为 `docker_container_not_found`。

## [1.3.0] - 2026-12-15

### 新增

- **微应用清单 v2**：manifest 新增 `manifest_version`、`forms`（`widget`/`page`，默认 `widget`）、`sizes`（必须包含默认 `size`）、`settings`（每用户设置 schema：`{key,label,type,default,options}`，最多 12 项，按类型校验默认值），与 v1 清单严格区分；v1 清单声明 v2 字段会被拒收。
- **微应用平台 API**：新增 `GET /api/v1/micro-apps/sdk.js`（iframe 内 `window.sunPanel` SDK，postMessage 桥接）、`GET/PUT/DELETE /api/v1/micro-apps/:id/data[/:key]`（`micro_app.storage` 权限，单值 ≤16 KB、每用户每应用最多 100 个 key）、`GET/PUT /api/v1/micro-apps/:id/settings`（按 schema 合并默认值）、`GET /api/v1/micro-apps/:id/platform/notes`（`notes.read`）与 `/platform/dashboard`（`dashboard.read`）。所有调用都要求微应用已安装且已启用，且只允许声明过的权限。
- **微应用设置 UI**：工作台卡片为已安装微应用渲染设置表单（select/checkbox/number/text），保存后同步刷新 iframe。

### 修复

- 无。

## [1.2.0] - 2026-12-14

### 新增

- **卡片多地址**：卡片支持 `url`（通用）、`url_lan`（内网）、`url_wan`（外网）三个地址与 `note` 备注；新增 `PUT /api/v1/cards/:cardId/move` 支持跨分组移动。
- **地址自动选路**：顶栏「自动/内网/外网」开关，自动模式按访客所在网络（RFC1918/回环判定）选择地址，选择保存在本地。
- **卡片交互**：右键菜单（新标签页/当前页打开、复制链接、分享、编辑、删除）、跨分组拖拽、同组排序、复制成功提示。
- **分享链接**：`POST /api/v1/shares` 为分组或卡片生成只读链接 `/share/<token>`，支持可选访问密码（argon2id）与有效期；公开端点 `GET /api/v1/share/:token`，密码错误限流 5 次/15 分钟。
- **图标库**：`GET /api/v1/icons` 列出已上传图标，`POST /api/v1/uploads/icons` 上传（≤512KB，magic byte 判型，拒绝 SVG），`GET /api/v1/uploads/icons/:name` 带 ETag 缓存服务；前端图标选择器支持表情、Iconify 检索与上传。
- **数据导入**：`POST /api/v1/import/bookmarks`（Netscape 书签 HTML）与 `POST /api/v1/import/v1`（Sun-Panel V1 JSON），事务写入、自动建分组、跳过重复与非法链接。
- **主题与语言**：深色/浅色主题（CSS 变量 + `data-theme`）与中文/英文界面切换，偏好保存在 `localStorage`。
- **微应用清单**：manifest 新增 `entry`、`size`、`icon`、`author`、`homepage`、`permissions`（白名单声明）、`min_platform_version`；入口文件按清单解析。

### 变更

- SQLite 驱动改为纯 Go 的 `glebarez/sqlite`，`CGO_ENABLED=0` 即可编译与测试，容器镜像不再需要 gcc/musl-dev。
- 卡片与分组更新改为「先读后写」并按 `user_id` 过滤，`ReorderCards`/`ReorderGroups` 校验 ID 集合完整且不重复。

### 修复

- 微应用 `ServeContent` 访问根路径时改为服务 manifest 的 `entry`，不再硬编码 `index.html`。
- 前端请求统一 `AbortController` 超时与陈旧响应丢弃，避免快速切换分组时旧数据覆盖新数据。

### 迁移

- 启动时自动执行新增迁移：`share_links`、`icon_assets`、卡片地址与备注字段；微应用包表自动补列，无需手工操作。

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
