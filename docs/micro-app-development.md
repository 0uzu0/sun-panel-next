# 微应用开发指南

本文面向想为 Sun-Panel Next 开发微应用的人：从目录结构、`manifest.json`、平台 SDK、打包上传，到调试和排错，给出可以直接照做的流程。仓库中还有一个可上传运行的完整示例：[`examples/hello-counter`](../examples/hello-counter/)。

> 本文描述当前版本（`1.6.1`）的实际行为。微应用是**纯静态前端包**：没有服务端入口，不能运行 Node、Go 等后端代码，也不能直接访问网络或后端数据库。需要的数据通过宿主提供的 `postMessage` SDK 获取。

## 1. 运行模型

- 管理员上传一个 ZIP，里面必须包含 `manifest.json` 和入口 HTML（默认 `index.html`）。
- 用户在「系统管理 → 应用」中安装并启用微应用。内置应用（搜索、便签、系统状态）与上传的微应用都在同一个管理页中，但它们是两套不同机制。
- 已启用的微应用显示在「系统管理 → 应用」页的 `已启用微应用` 区域，宿主用一个 `sandbox="allow-scripts"` 的 iframe 加载：
  `/api/v1/micro-apps/<安装包 id>/content/<入口文件>`。
- iframe 没有同源权限、没有 `allow-forms` / `allow-popups` / `allow-same-origin`。因此：
  - **不能**用 `localStorage`、`sessionStorage`、Cookie 或 IndexedDB 持久化数据，应使用 SDK 的 `storage`；
  - **不能**通过 `fetch` / XHR / WebSocket 访问外部或后端接口，CSP 为 `connect-src 'none'`；需要联网的微应用通过 `sunPanel.network.*` 走平台代理（见 4.0 节）；
  - **不能**提交表单、打开新窗口或嵌套 iframe；
  - 脚本和样式只能来自包内资源或宿主 `APP_BASE_URL` 同源地址，不能引用 CDN；图片、字体也不能引用外部地址（内嵌 `data:` 除外）。
- 每个用户对每个安装包有独立的 `storage` 数据和设置值。上传新版本会生成新的安装包 ID，**不会继承旧版本的用户存储/设置**。

## 2. 最小目录结构

```text
hello-counter/
├── manifest.json
├── index.html
├── app.css
└── app.js
```

ZIP 解压后 `manifest.json` 必须位于根目录。不要把外层文件夹一起打包。

## 3. 写 manifest.json

一个带个人计数器和每用户设置的 v2 manifest：

```json
{
  "manifest_version": 2,
  "key": "hello-counter",
  "name": "Hello Counter",
  "version": "1.0.0",
  "description": "一个演示持久化存储和每用户设置的最小微应用。",
  "entry": "index.html",
  "size": "2x1",
  "icon": "🧮",
  "author": "Your Name",
  "forms": ["widget"],
  "permissions": ["micro_app.storage"],
  "settings": [
    {
      "key": "start",
      "label": "初始值",
      "type": "number",
      "default": 0
    },
    {
      "key": "step",
      "label": "步长",
      "type": "select",
      "default": "1",
      "options": ["1", "5", "10"]
    }
  ]
}
```

### 3.1 字段说明

| 字段 | 必填 | 说明 |
| --- | --- | --- |
| `key` | 是 | 微应用唯一标识，`^[a-z][a-z0-9-]{1,79}$`；与 `version` 组合唯一 |
| `name` | 是 | 展示名称，最多 120 字符 |
| `version` | 是 | 版本号，格式 `X.Y.Z`，可带 `+build` 或 `-prerelease` |
| `description` | 否 | 简介，最多 500 字符 |
| `entry` | 否 | 入口 HTML 相对路径，默认 `index.html`，必须是包内真实存在的文件 |
| `size` | 否 | 卡片尺寸，默认 `1x1`；可选 `1x1`、`2x1`、`1x2`、`2x2`、`2x4`、`full` |
| `icon` | 否 | 文本/emoji 图标，最多 64 字符；当前用作卡片标题前缀，不是图片 URL |
| `author` / `homepage` | 否 | 作者最多 120 字符；主页最多 500 字符且必须为 http/https |
| `permissions` | 否 | 所需平台能力，见下节；自动去重后最多 8 项，未知权限会被拒绝 |
| `network_domains` | `network` 必填 | 允许通过平台代理访问的主机列表，最多 20 项：`api.example.com`（精确主机）、`*.example.com`（子域通配，一层或多层）、`example.com:8443`（锁定端口，不带端口则该主机任意端口均可）。仅声明 `network` 权限的清单可以携带；域名大小写不敏感，存储时统一转小写去重 |
| `min_platform_version` | 否 | 例如 `1.2.0`；高于当前系统版本时上传会被拒绝 |
| `manifest_version` | 否 | 默认 `1`；只有 `2` 可以声明 `forms`、`sizes`、`settings` |
| `forms` | 否（v2） | 最多 2 个且不重复：`widget`（默认）/ `page` |
| `sizes` | 否（v2） | 尺寸列表取尺寸集合的子集，且必须包含 `size`；默认 `[size]` |
| `settings` | 否（v2） | 每用户设置 schema，最多 12 项，见第 5 节 |

当前已知的运行时限制：

- 当前宿主只提供「系统管理 → 应用」页的卡片宿主。`forms` 中的 `page` 可以上传，但**还没有独立的页面宿主**；所有已启用的微应用都显示在卡片区域。
- `sizes` 目前作为元数据保存；管理界面还没有让用户选择尺寸的操作，实际生效的是 `size`。

### 3.2 权限白名单

| 权限 | 解锁的 SDK 方法 |
| --- | --- |
| （无需权限） | `settings.get()`（只能读当前包、当前用户的设置） |
| `micro_app.storage` | `storage.list/get/set/remove` |
| `notes.read` | `notes.list()`，最多返回当前用户最近 200 条便签 |
| `dashboard.read` | `dashboard.get()`，返回当前用户的导航分组与卡片只读数据 |
| `network` | `network.fetch(url, options)` / `network.json(url, options)`，通过平台代理访问 `network_domains` 白名单内的主机 |

`notes.write` 目前也在白名单中，但 SDK 尚未提供便签写入方法；不需要时请不要声明。权限不足时调用会失败并返回 `micro_app_permission_denied`。

## 4. 引入平台 SDK 并调用

在入口 HTML 中先引入宿主的 SDK（相对路径不会自动找到它，必须用绝对路径）：

```html
<script src="/api/v1/micro-apps/sdk.js"></script>
<script src="app.js"></script>
```

SDK 挂到 `window.sunPanel`，方法均返回 Promise：

| 方法 | 返回值 | 说明 |
| --- | --- | --- |
| `sunPanel.onReady(cb)` | 无 | 宿主初始化时调用一次 `cb(context)`；`context` 是 `{id,key,name,version,forms,settings}`，`settings` 是当前用户已覆盖的设置值 |
| `sunPanel.app` | context 对象或 `null` | 最近一次初始化信息 |
| `sunPanel.settings.get()` | `Record<string, unknown>` | 带默认值合并后的当前用户设置值 |
| `sunPanel.storage.list()` | `Record<string, unknown>` | 当前用户、当前包的全部存储键值 |
| `sunPanel.storage.get(key)` | 任意 JSON 值；不存在时为 `undefined` | — |
| `sunPanel.storage.set(key, value)` | `true` | `value` 会被 JSON 序列化，单个值 ≤16 KB |
| `sunPanel.storage.remove(key)` | `true` | 删除不存在的键也成功 |
| `sunPanel.notes.list()` | `QuickNote[]` | 需要 `notes.read` |
| `sunPanel.dashboard.get()` | `{id,name,groups:[...]}` | 需要 `dashboard.read` |
| `sunPanel.network.fetch(url, options)` | `{status, headers, body}` | 需要 `network`；`options` 为 `{method, headers, body}`，`body` 是字符串，返回的 `body` 为 base64 |
| `sunPanel.network.json(url, options)` | 解析后的 JSON（空响应为 `null`） | 需要 `network`；`fetch` 的便捷封装，响应体必须是 JSON |

存储限制：每个用户每个微应用最多 100 个键，单值 JSON 序列化后不能超过 16 KB。键名必须匹配 `^[a-z][a-z0-9-]{0,39}$`（小写字母开头，后面可跟小写字母、数字或中划线）。

### 4.0 通过平台代理联网（network 权限）

iframe 沙箱禁止直接联网（`connect-src 'none'`）。需要访问外部 API 的微应用：

1. 在 manifest 中声明 `"permissions": ["network"]` 和 `"network_domains"` 白名单；
2. 通过 `sunPanel.network.fetch/json` 发请求，平台会校验目标主机是否在白名单内后由后端代理转发：

```js
const data = await sunPanel.network.json('https://api.example.com/v1/weather', {
  method: 'POST',
  headers: { 'X-API-Key': '…' },
  body: JSON.stringify({ city: 'hangzhou' })
})
```

代理的约束：仅支持 http/https 与白名单主机（含重定向的每一跳）、请求体 ≤64 KB、响应 ≤1 MB、超时 15 秒；`Cookie` 头不会转发；解析到内网/回环地址的域名会被拒绝；错误码为 `micro_app_network_domain_denied`（主机不在白名单）、`micro_app_network_request_failed`（请求失败）、`micro_app_network_response_too_large`（响应超限）。API Key 等敏感值建议放进每用户设置，由用户自己填写，而不是硬编码在包里。

### 4.1 调试时页面如何收到数据

- iframe 加载完成时，宿主发送一条 `{source:'sun-panel-host', type:'init', app:{...}, ...}` 消息。
- 管理员在「系统管理 → 应用 → 应用设置」中保存设置后，宿主会**再次**发送 `init`；SDK 的 `onReady` 只在首次触发，因此需要即时响应设置变化的应用应监听原生 `message` 事件并重新调用 `sunPanel.settings.get()`。

```js
window.addEventListener('message', (event) => {
  const data = event.data
  if (data?.source === 'sun-panel-host' && data.type === 'init') {
    // 首次 init 也会到达；可在 onReady 完成初始化后，仅在再次收到 init 时刷新
  }
})
```

### 4.2 完整示例脚本（examples/hello-counter）

```html
<!doctype html>
<html lang="zh-CN">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <link rel="stylesheet" href="app.css">
  <title>Hello Counter</title>
</head>
<body>
  <main class="app">
    <p class="eyebrow">MICRO APP</p>
    <h1>Hello Counter</h1>
    <p id="status" class="status">正在连接宿主…</p>
    <div class="counter">
      <button id="dec" type="button">−</button>
      <output id="value">0</output>
      <button id="inc" type="button">＋</button>
    </div>
    <p id="settings" class="hint"></p>
  </main>
  <script src="/api/v1/micro-apps/sdk.js"></script>
  <script src="app.js"></script>
</body>
</html>
```

```css
:root { color-scheme: light dark; }
html, body { margin: 0; min-height: 100%; }
body {
  font: 14px/1.5 system-ui, -apple-system, "Segoe UI", sans-serif;
  background: transparent;
  color: #172033;
  padding: 14px;
}
@media (prefers-color-scheme: dark) { body { color: #e8eef9; } }
.app { display: flex; flex-direction: column; min-height: calc(100% - 28px); }
.eyebrow { margin: 0 0 4px; font-size: 10px; letter-spacing: .14em; color: #6f7f98; }
h1 { margin: 0 0 8px; font-size: 18px; }
.status { margin: 0 0 14px; color: #b45309; min-height: 1.5em; }
.counter { display: flex; align-items: center; justify-content: center; gap: 16px; flex: 1; }
.counter button {
  width: 32px; height: 32px; border-radius: 8px; border: 1px solid #0002;
  background: #00000008; color: inherit; font-size: 18px; cursor: pointer;
}
.counter output { min-width: 48px; text-align: center; font-size: 32px; font-variant-numeric: tabular-nums; }
.hint { margin: 10px 0 0; font-size: 11px; color: #8499b8; }
```

```js
(function () {
  'use strict'
  var panel = window.sunPanel
  var statusEl = document.getElementById('status')
  var valueEl = document.getElementById('value')
  var settingsEl = document.getElementById('settings')
  var count = 0
  var settings = {}
  var sawInit = false

  function showError(error) {
    statusEl.textContent = '加载失败：' + (error && error.message ? error.message : '未知错误')
  }

  function render() {
    valueEl.textContent = String(count)
    settingsEl.textContent = '步长：' + (settings.step || '1')
  }

  async function refreshSettings() {
    settings = await panel.settings.get()
    render()
  }

  async function initialize() {
    settings = await panel.settings.get()
    var saved = await panel.storage.get('count')
    count = typeof saved === 'number' ? saved : Number(settings.start || 0)
    if (!Number.isFinite(count)) count = 0
    statusEl.textContent = ''
    render()
  }

  if (!panel) {
    statusEl.textContent = '未找到 Sun-Panel 微应用 SDK'
    return
  }

  panel.onReady(function () {
    initialize().catch(showError)
  })

  // 管理界面保存设置后宿主会再次发送 init，此时刷新设置值。
  window.addEventListener('message', function (event) {
    var data = event.data
    if (!data || data.source !== 'sun-panel-host' || data.type !== 'init') return
    if (sawInit) {
      refreshSettings().catch(showError)
    } else {
      sawInit = true
    }
  })

  async function change(delta) {
    count += delta * Number(settings.step || 1)
    render()
    try {
      await panel.storage.set('count', count)
    } catch (error) {
      showError(error)
    }
  }

  document.getElementById('inc').addEventListener('click', function () { change(1) })
  document.getElementById('dec').addEventListener('click', function () { change(-1) })
  render()
})()
```

> 说明：第一次 `init` 由 SDK 的 `onReady` 消费；原生 `message` 监听用于后续「应用设置保存」触发的刷新。示例中的计数在每次起步时先读取 `storage.get('count')`，不存在时使用设置项 `start` 作为初始值。

## 5. 每用户设置（manifest v2）

`settings` 是数组，每项包含：

| 字段 | 说明 |
| --- | --- |
| `key` | 必填，`^[a-z][a-z0-9-]{0,39}$`，同一 manifest 内不能重复 |
| `label` | 显示在应用设置表单里的名称，最多 80 字符；留空时使用 `key` |
| `type` | `string`、`number`、`boolean`、`select` 之一 |
| `default` | 该类型的默认值；`select` 的默认值必须在 `options` 中 |
| `options` | 仅 `select` 使用，1–20 个字符串选项 |

- 最多 12 项；当前未声明明确的 `default` 时，字符串为空串、数字为 0、布尔为 false、选项为首项。
- 用户保存时，后端按 schema 校验：`string` 值最长 200 字符，`select` 值必须在选项内；未知 key 会被拒绝。
- 宿主会在「应用管理 → 应用设置」中根据 schema 自动生成表单，无需自己写设置界面。
- v1 manifest 不要写 `settings`、`forms`、`sizes`，否则上传会返回 `invalid_micro_app_manifest`。

## 6. 打包、上传和启用

1. 将 `manifest.json`、`index.html` 及资源放在 ZIP 根目录，确保没有外层目录、反斜杠路径、符号链接和未允许的扩展名。
2. 以管理员账号登录，打开「系统管理 → 系统设置」，开启「微应用上传」（`micro_app_upload_enabled`）。
3. 在「系统管理 → 微应用」选择 ZIP 上传。上传成功会创建该 `key + version` 的新安装包并默认设为启用；同一 `key + version` 第二次上传会返回 `micro_app_version_exists`。
4. 使用需要安装权限的账号打开右下角「系统管理 → 应用」，在内置应用之外找到上传的微应用，点击「安装」，再点击「启用」。
5. 打开「系统管理 → 应用」的「已启用微应用」区域即可看到微应用卡片。管理员或用户可以在同一页的「应用设置」中修改每用户配置。
6. 重新上传新版本时请递增 `version`，然后在应用管理里安装新版本；旧版本可以卸载后删除。新版本不继承旧版本的数据和设置。

打包命令示例（在应用目录内执行）：

```bash
# macOS / Linux
zip -r ../hello-counter.zip . -x '*.DS_Store'
```

```powershell
# Windows PowerShell；示例包只有根目录文件，没有子目录
Compress-Archive -Path manifest.json,index.html,app.js,app.css -DestinationPath ..\hello-counter.zip
```

有子目录时请确认 ZIP 中的路径分隔符是 `/`（`zip`、7-Zip、`python -m zipfile -c` 等工具均可）；使用 PowerShell 打包嵌套目录前建议用 `unzip -l` 或 7-Zip 查看条目名。

限制汇总：

- ZIP 原始大小 ≤10 MiB，解压后总大小 ≤20 MiB，单文件 ≤2 MiB，文件/目录条目 ≤100 个；
- 允许的扩展名：`.html`、`.css`、`.js`、`.json`、`.png`、`.jpg`、`.jpeg`、`.webp`、`.woff2`、`.ico`、`.txt`；
- 拒绝绝对路径、`..`、反斜杠路径和符号链接；非法的（包括指向清单外的）入口会被拒绝；
- 上传受 `micro_app_upload_enabled` 开关控制，未开启返回 `micro_app_upload_disabled`。

## 7. 本地开发与调试

微应用运行时依赖宿主通过 `postMessage` 提供的桥接，因此不能只把 `index.html` 双击打开来验证完整功能。推荐的循环：

1. **纯界面阶段**：在自己的静态服务器（例如 `npx serve .` 或 Vite）中开发。在 `index.html` 的 SDK 脚本标签**之前**临时插入一个只用于本地预览的 mock，模拟 `window.sunPanel`；上传前删除这段 mock：

   ```html
   <script>
     (function () {
       var store = {}
       window.sunPanel = {
         app: { id: 0, key: 'hello-counter', name: 'Hello Counter', version: '1.0.0', forms: ['widget'], settings: {} },
         onReady: function (callback) { callback(this.app) },
         settings: { get: function () { return Promise.resolve({ start: 0, step: '1' }) } },
         storage: {
           list: function () { return Promise.resolve(store) },
           get: function (key) { return Promise.resolve(store[key]) },
           set: function (key, value) { store[key] = value; return Promise.resolve(true) },
           remove: function (key) { delete store[key]; return Promise.resolve(true) }
         }
       }
     })()
   </script>
   <script src="/api/v1/micro-apps/sdk.js"></script>
   <script src="app.js"></script>
   ```

   宿主的 SDK 检测到 `window.sunPanel` 已存在会直接返回，因此这段 mock 不会和真实 SDK 冲突；但它绝不能进入上传的 ZIP。
2. **联调阶段**：`cd frontend && npm run build`，然后启动后端（见仓库 README 的「开发」章节）；把微应用打成 ZIP，通过「系统管理 → 应用」上传并在同页启用。
3. **打开浏览器开发者工具**：微应用是独立 iframe，控制台上下文要切到对应 iframe；CSP 拦截、404 资源和脚本异常会直接出现在控制台/网络面板。
4. **更新回流**：修改 `manifest.json` 的版本号后重新打包上传；开发中也可以卸载旧包并删除旧版本后再上传同版本（删除有安装记录的包会返回 `micro_app_still_installed`）。
5. 修改 `APP_BASE_URL` 后需要重启后端，它决定 CSP 允许的脚本/样式/资源来源。

### 常见错误

| 现象 / 错误码 | 排查方向 |
| --- | --- |
| 上传返回 `invalid_micro_app_manifest` | ZIP 根目录没有 `manifest.json`；字段/类型/长度不合规；v1 manifest 声明了 v2 字段；`entry` 不存在 |
| `micro_app_version_exists` | 同一 `key` 和 `version` 已存在，递增版本号 |
| `micro_app_upload_disabled` | 管理员尚未在系统设置开启「微应用上传」 |
| `micro_app_requires_newer_platform` | manifest 的 `min_platform_version` 高于当前系统版本 |
| `micro_app_not_installed` / `micro_app_not_available` | 当前用户未安装或未启用该微应用，或宿主页面中的 iframe 不属于该包 |
| `micro_app_permission_denied` | manifest 没有声明对应权限，或调用了未开放的方法 |
| 页面能打开但脚本/样式全被拦截 | `APP_BASE_URL` 与浏览器实际访问的 `scheme://host[:port]` 不一致；引用了外部 CDN/图片/字体；使用了 `fetch` |
| 白屏且控制台提示不允许访问存储 | iframe 是 opaque origin，不能用 `localStorage`/Cookie，应改用 `sunPanel.storage` |
| 设置保存后界面不更新 | `onReady` 只触发一次，需要监听宿主再次发送的 `init` 消息并调用 `sunPanel.settings.get()` |

## 8. 最小可检查示例

仓库内 [`examples/hello-counter`](../examples/hello-counter/) 提供了与本文一致的可运行文件：`manifest.json`、`index.html`、`app.css`、`app.js`。打包该目录（不要包含父目录）后上传即可验证「安装 → 启用 → 设置保存 → 计数持久化」整条流程。
