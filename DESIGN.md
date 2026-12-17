---
version: alpha
name: Sun-Panel Next
description: 自托管个人导航站的深色优先玻璃质感设计系统：克制的蓝色强调、统一的圆角与间距节奏、对等的浅色主题令牌。
---

# Sun-Panel Next 设计系统

## Overview

Sun-Panel Next 是单用户的自托管导航站，界面由三部分组成：**首页**（壁纸/纯色背景之上的应用卡片、系统监控、便签、搜索）、**应用中心**（管理微应用与站点设置）和**系统管理面板**（账号、站点、壁纸、数据）。

视觉风格命名为 **Midnight Glass**（午夜玻璃）：

- **深色优先**：深蓝黑底（`#0b1018`）+ 冷白文字（`#dbe3f0`），浅色主题（`#f3f5fa`）是一套对等的完整令牌，不是简单反色。
- **克制的强调色**：全站只有一个蓝色强调色（深色 `#6f9bff` / 浅色 `#2f5ee0`），只用于主操作、选中态、焦点与链接；危险操作用珊瑚红，状态提示用青绿与琥珀。
- **玻璃只出现在该出现的地方**：首页组件与浮层使用半透明表面 + 背景模糊；管理界面用不透明表面 + 发丝边框，保证长时间阅读清晰。
- **紧凑但留白**：13px 基准字号、34px 控件高度、8px 间距刻度，信息密度偏高，但区块之间保持 24–36px 的呼吸空间。

设计原则（按优先级）：

1. **令牌先行**：任何颜色、圆角、阴影、时长都从本文件定义的令牌取值，组件样式不写字面量。
2. **一个强调色**：同一屏只保留一个主操作；其余操作降级为次级、幽灵或危险样式。
3. **层级靠表面与发丝边框**：阴影只用来表达「浮在内容之上」，不用于日常分区。
4. **固定刻度**：圆角、间距、字号只落在既定刻度上，不出现 9px、11px、14px 这类游离值。
5. **可访问性兜底**：所有可交互元素都有 `:focus-visible` 焦点环，尊重 `prefers-reduced-motion`，文本对比度不低于 WCAG AA。

## Colors

调色板围绕一个蓝色强调色与中性灰阶构建，并按 `light` / `dark` 两个主题分组。所有颜色在 `frontend/src/style.css` 中一一对应为 CSS 变量（如 `--bg`、`--accent`、`--glass`）。

- **Primary（深色 `#6f9bff` / 浅色 `#2f5ee0`）**：强调色，用于主按钮、选中态、焦点环与链接；悬停提亮或加深一档（深色 `#84abff`，浅色 `#264fd0`）。浅色值特意压深，保证白字在其上达到 4.5:1 以上。
- **On Primary（深色 `#081226` / 浅色 `#ffffff`）**：强调色上的文字色。深色主题用深蓝黑而非纯白，在 `#6f9bff` 上对比度约 8:1。
- **Danger（深色 `#f06a78` / 浅色 `#d13c4a`）**：删除、停用、失效标记等破坏性操作。
- **Success（深色 `#4fc99a` / 浅色 `#1f9d6b`）与 Warning（深色 `#e6b15c` / 浅色 `#c07a1a`）**：状态提示，只用于小面积（徽标、提示条、进度点）。
- **Surface 系列**：`surface`（页面底）、`surface-raised`（浮起表面：对话框、菜单）、`surface-sunken`（凹陷区）、`input`（输入框底）。深色主题靠明度差区分层级。
- **Text 系列**：`on-surface-strong`（标题）、`on-surface`（正文）、`on-surface-muted`（辅助说明）、`on-surface-faint`（占位符与弱提示），四级足够。
- **Border 系列**：`border`（常规描边）、`border-strong`（悬停/强调描边）、`border-subtle`（分隔线），全部为带透明度的中性色，自动适配两个主题。
- **Glass 系列**：首页专用。`glass`（常规玻璃）、`glass-strong`（悬停/浮层玻璃）、`glass-border`、`glass-hover`、`on-glass`、`on-glass-muted`；浅色主题下自动变为白玻璃 + 深字。

```yaml
colors:
  primary: "#6f9bff"
  primary-hover: "#84abff"
  on-primary: "#081226"
  light:
    primary: "#2f5ee0"
    primary-hover: "#264fd0"
    on-primary: "#ffffff"
    accent-soft: "rgba(47, 94, 224, 0.12)"
    accent-text: "#2c58cf"
    surface: "#f3f5fa"
    surface-raised: "#ffffff"
    surface-sunken: "#eef1f7"
    input: "#f8fafc"
    on-surface: "#1b2333"
    on-surface-strong: "#0d1421"
    on-surface-muted: "#5d6b82"
    on-surface-faint: "#93a0b4"
    border: "rgba(15, 23, 42, 0.10)"
    border-strong: "rgba(15, 23, 42, 0.18)"
    border-subtle: "rgba(15, 23, 42, 0.06)"
    tint: "rgba(15, 23, 42, 0.05)"
    tint-weak: "rgba(15, 23, 42, 0.03)"
    tint-strong: "rgba(15, 23, 42, 0.09)"
    danger: "#d13c4a"
    danger-soft: "rgba(209, 60, 74, 0.10)"
    on-danger: "#ffffff"
    success: "#1f9d6b"
    success-soft: "rgba(31, 157, 107, 0.12)"
    warning: "#c07a1a"
    overlay: "rgba(15, 23, 42, 0.38)"
    glass: "rgba(255, 255, 255, 0.58)"
    glass-strong: "rgba(255, 255, 255, 0.80)"
    glass-border: "rgba(15, 23, 42, 0.12)"
    glass-hover: "rgba(15, 23, 42, 0.07)"
    on-glass: "#111827"
    on-glass-muted: "rgba(17, 24, 39, 0.62)"
  dark:
    accent-soft: "rgba(111, 155, 255, 0.16)"
    accent-text: "#9db9ff"
    surface: "#0b1018"
    surface-raised: "#121924"
    surface-sunken: "#080c12"
    input: "#0e141e"
    on-surface: "#dbe3f0"
    on-surface-strong: "#f3f7ff"
    on-surface-muted: "#93a1b8"
    on-surface-faint: "#5f6d84"
    border: "rgba(255, 255, 255, 0.10)"
    border-strong: "rgba(255, 255, 255, 0.18)"
    border-subtle: "rgba(255, 255, 255, 0.06)"
    tint: "rgba(255, 255, 255, 0.06)"
    tint-weak: "rgba(255, 255, 255, 0.035)"
    tint-strong: "rgba(255, 255, 255, 0.10)"
    danger: "#f06a78"
    danger-soft: "rgba(240, 106, 120, 0.14)"
    on-danger: "#081226"
    success: "#4fc99a"
    success-soft: "rgba(79, 201, 154, 0.14)"
    warning: "#e6b15c"
    overlay: "rgba(2, 6, 14, 0.62)"
    glass: "rgba(20, 26, 38, 0.50)"
    glass-strong: "rgba(30, 38, 54, 0.66)"
    glass-border: "rgba(255, 255, 255, 0.14)"
    glass-hover: "rgba(255, 255, 255, 0.10)"
    on-glass: "#f4f7fc"
    on-glass-muted: "rgba(233, 240, 252, 0.66)"
```

## Typography

字体栈以系统字体为主，不加载网络字体：`Inter` → `SF Pro Text` → `Segoe UI` → `PingFang SC` → `Hiragino Sans GB` → `Microsoft YaHei` → `system-ui`。中文与西文共用一套字号刻度。

- **Display（30px / 750）**：首页站点 Logo 文本，只在首页出现一次。
- **Headline（26px / 19px / 700–750）**：首页时钟、对话框标题。紧字距（-0.01em 到 -0.02em）。
- **Title（14px / 650）**：区块标题、卡片分组标题。
- **Body（13px / 400 / 1.55）**：全局正文与控件文字。项目整体密度偏紧凑，因此基准字号是 13px 而非 16px。
- **Body Small（12px / 400 / 1.55）**：辅助说明、列表副标题。
- **Label（12px / 600、11px / 600）**：表单标签、按钮、分段控件、徽标。
- **Overline（10.5px / 700 / 0.14em）**：全大写小标题，只用于分组眉标（如「自定义搜索引擎」）。
- **Caption（11px / 400）**：时间戳、提示、弱说明。
- **Mono（11.5px）**：导入导出 JSON 文本域、命令行片段。

数字（时钟、监控数值、进度百分比）必须启用 `font-variant-numeric: tabular-nums`，避免跳动。

```yaml
typography:
  display:
    fontFamily: 'Inter, "SF Pro Text", "Segoe UI", "PingFang SC", "Hiragino Sans GB", "Microsoft YaHei", system-ui, sans-serif'
    fontSize: 30px
    fontWeight: 750
    lineHeight: 1.1
    letterSpacing: -0.02em
  headline-lg:
    fontFamily: 'Inter, "SF Pro Text", "Segoe UI", "PingFang SC", "Hiragino Sans GB", "Microsoft YaHei", system-ui, sans-serif'
    fontSize: 26px
    fontWeight: 700
    lineHeight: 1.15
    letterSpacing: -0.01em
  headline-md:
    fontFamily: 'Inter, "SF Pro Text", "Segoe UI", "PingFang SC", "Hiragino Sans GB", "Microsoft YaHei", system-ui, sans-serif'
    fontSize: 19px
    fontWeight: 750
    lineHeight: 1.3
    letterSpacing: -0.01em
  title:
    fontFamily: 'Inter, "SF Pro Text", "Segoe UI", "PingFang SC", "Hiragino Sans GB", "Microsoft YaHei", system-ui, sans-serif'
    fontSize: 14px
    fontWeight: 650
    lineHeight: 1.4
    letterSpacing: 0.01em
  body:
    fontFamily: 'Inter, "SF Pro Text", "Segoe UI", "PingFang SC", "Hiragino Sans GB", "Microsoft YaHei", system-ui, sans-serif'
    fontSize: 13px
    fontWeight: 400
    lineHeight: 1.55
  body-sm:
    fontFamily: 'Inter, "SF Pro Text", "Segoe UI", "PingFang SC", "Hiragino Sans GB", "Microsoft YaHei", system-ui, sans-serif'
    fontSize: 12px
    fontWeight: 400
    lineHeight: 1.55
  label:
    fontFamily: 'Inter, "SF Pro Text", "Segoe UI", "PingFang SC", "Hiragino Sans GB", "Microsoft YaHei", system-ui, sans-serif'
    fontSize: 12px
    fontWeight: 600
    lineHeight: 1.4
  label-sm:
    fontFamily: 'Inter, "SF Pro Text", "Segoe UI", "PingFang SC", "Hiragino Sans GB", "Microsoft YaHei", system-ui, sans-serif'
    fontSize: 11px
    fontWeight: 600
    lineHeight: 1.4
  overline:
    fontFamily: 'Inter, "SF Pro Text", "Segoe UI", "PingFang SC", "Hiragino Sans GB", "Microsoft YaHei", system-ui, sans-serif'
    fontSize: 10.5px
    fontWeight: 700
    lineHeight: 1.2
    letterSpacing: 0.14em
  caption:
    fontFamily: 'Inter, "SF Pro Text", "Segoe UI", "PingFang SC", "Hiragino Sans GB", "Microsoft YaHei", system-ui, sans-serif'
    fontSize: 11px
    fontWeight: 400
    lineHeight: 1.5
  mono:
    fontFamily: 'ui-monospace, SFMono-Regular, Menlo, Consolas, monospace'
    fontSize: 11.5px
    fontWeight: 400
    lineHeight: 1.5
```

## Layout

页面为单栏流式布局，内容最大宽度 **1180px**，两侧留白 24px（移动端 14px）；首页底部固定预留 120px 给悬浮按钮区。

- **间距刻度**：以 4px 为最小步进、8px 为基础刻度：4 / 8 / 12 / 16 / 24 / 32 / 48。组件内边距常用 12–16px，区块间距 24–36px，表单控件间距 8px。
- **首页**：顶栏（Logo + 时钟 + 搜索）→ 系统监控网格（桌面 3 列，≤960px 2 列，≤720px 1 列，行高最小 88px）→ 便签网格（`auto-fill minmax(260px, 1fr)`）→ 应用卡片网格（`auto-fill minmax(190px, 1fr)`，行高最小 120px，图标壳 48px）。卡片支持 `1x1 / 1x2 / 2x1 / 2x2 / 2x4 / full` 六种尺寸，宽卡与竖卡内容均居中。
- **应用中心**：桌面为 1060×760 的双栏弹窗（左 200px 导航，右内容），≤720px 变为上下结构。
- **管理面板**：单列表单流，设置行「左侧说明 + 右侧控件」两端对齐，移动端折成上下两行。
- **触控目标**：按钮高度 34px（小号 28px、图标按钮 28px），输入框 36px；卡片图标壳 48px。移动端所有悬停才出现的操作按钮（编辑、删除、拖拽手柄）常显。

```yaml
spacing:
  base: 8px
  xxs: 2px
  xs: 4px
  sm: 8px
  md: 12px
  lg: 16px
  xl: 24px
  2xl: 32px
  3xl: 48px
  gutter: 12px
  page-margin: 24px
  page-margin-mobile: 14px
  content-max: 1180px
```

## Elevation & Depth

层级通过**表面 + 发丝边框 + 低对比阴影**三层叠加表达，而不是重投影。

- **Level 0（页面底）**：`surface` / `surface-sunken`，无阴影。
- **Level 1（面板、卡片）**：`surface-raised` 或 `tint-weak` 表面 + `border-subtle` 1px 描边，无阴影；悬停时描边提到 `border-strong`。
- **Level 2（浮起控件：下拉菜单、右键菜单、Toast）**：`surface-raised` + `border` + `shadow`（`0 10px 30px` 深色 / `0 8px 24px` 浅色）。
- **Level 3（对话框、应用中心）**：`surface-raised` + `shadow-lg`（`0 28px 70px` 深色 / `0 24px 60px` 浅色），背景遮罩 `overlay` 再叠 8px 背景模糊。
- **Glass（首页专属）**：`glass` / `glass-strong` 半透明表面 + 16px 背景模糊 + `glass-border` 描边 + `glass-shadow`。玻璃表面上的文字一律使用 `on-glass` / `on-glass-muted`，不直接使用正文色。
- 焦点环：统一 `0 0 0 3px accent-soft`，不额外加 outline。

## Shapes

圆角刻度收敛为 7 级，禁止在组件里写游离数值：

- **xs（8px）**：缩略图、拖拽/缩放手柄、地址行小按钮、文件选择按钮、卡片图标图片。
- **sm（10px）**：按钮、图标按钮、分段控件选项、上下文菜单项、图标预览、应用图标壳、内嵌 iframe、emoji 选择格。
- **md（12px）**：输入框、下拉框、文本域、提示条、分段控件容器、嵌入框、图标库卡片。
- **lg（16px）**：面板、监控卡片、便签、应用卡片、搜索框、右键菜单、信任来源块、账号卡片。
- **xl（20px）**：首页 48px 图标壳、添加卡片按钮、移动端应用中心弹窗。
- **2xl（24px）**：对话框、应用中心弹窗。
- **pill（999px）**：徽标、Toast、悬浮按钮、状态点。

```yaml
rounded:
  none: 0px
  xs: 8px
  sm: 10px
  md: 12px
  lg: 16px
  xl: 20px
  2xl: 24px
  pill: 999px
```

## Motion & Micro-interactions

动效只用于**状态反馈**，不做装饰性循环动画。

- **状态变化（160ms，ease `cubic-bezier(.2,.7,.3,1)`）**：按钮/图标按钮/菜单项的悬停与按下、输入框聚焦、分段切换、卡片悬停抬升（`translateY(-2px)`）。
- **表面进入/退出**：对话框、菜单、Toast 以 240ms 减速进入，140ms 加速退出；首页卡片拖拽时降透明度到 0.5。
- **进度**：监控条宽度变化 500ms 缓动，不使用回弹。
- **按下反馈**：主按钮按下时 `translateY(1px)`，避免只靠变色。
- **克制**：尊重 `prefers-reduced-motion: reduce`（全局把时长压到 0.01ms），只动 `transform`、`opacity`、`background`、`border-color`、`box-shadow`，不动布局属性。

```yaml
motion:
  state-change:
    duration: 160ms
    delay: 0ms
    timingFunction: cubic-bezier(0.2, 0.7, 0.3, 1)
  surface-enter:
    duration: 240ms
    delay: 0ms
    timingFunction: cubic-bezier(0.2, 0.7, 0.3, 1)
  surface-exit:
    duration: 140ms
    delay: 0ms
    timingFunction: cubic-bezier(0.4, 0, 1, 1)
  progress:
    duration: 500ms
    delay: 0ms
    timingFunction: cubic-bezier(0.2, 0.7, 0.3, 1)
```

## Voice & Content Strategy

- **语气**：简洁、务实、零客套。像运维工具而非营销页面：不写感叹号，不写「轻松搞定」「一键开启」这类夸张措辞。
- **大小写**：中文界面使用标准中文标点；英文界面（`i18n.ts` 的 `en` 文案）使用句首大写（Sentence case），按钮与标签同样句首大写。
- **术语**：固定一套词汇——「应用」（站点卡片）、「分组」、「微应用」（内嵌 widget/iframe）、「系统监控」、「便签」、「应用中心」、「系统管理」、「反向代理规则」、「失效标记」。同一概念不混用近义词。
- **按钮与操作标签**：用动词短语点明结果，如「保存设置」「添加应用」「导入配置」「退出登录」；不写「确定」「提交」这类空泛词。破坏性操作必须写明对象（如「删除分组」）。
- **空、加载、错误状态**：空状态说明这里应该出现什么并给出直接入口（如「还没有应用，点这里添加」）；错误信息说明失败原因 + 下一步（如「同步失败：请检查 Lucky 地址与令牌」）；加载中不显示空白，保留骨架或已有内容。
- **数字、日期、单位**：时间用 24 小时制 `HH:mm`，日期用 `YYYY-MM-DD`；监控百分比统一写作 `42%`；数量与单位保持同一行不折行。

## Components

组件以 `frontend/src/style.css` 中的类名为准，模板不写行内颜色与圆角。完整样式见 `@frontend/src/style.css`。

- **按钮** → `.btn` + `.btn-primary` / `.btn-secondary` / `.btn-ghost` / `.btn-danger`；小号 `.btn-sm`，图标 `.btn-icon`，整宽 `.btn-block`，文字链接 `.btn-link`。同一屏只有一个 `.btn-primary`。
- **图标按钮** → `.icon-btn`（28×28，透明底，悬停出现 `tint` 底）。所有悬停才出现的操作按钮在 `hover: none` 设备上常显。
- **表单** → `.field`（标签 + 控件）、`.form-row`（横向排列）、`.check-field`（复选/单选）、`.setting-row`（左说明右控件）。
- **分段控件** → `.segmented` + `.segment`（`.active` 为选中项）。
- **列表** → `.list` + `.list-row`（`.meta` 放主副文案，`.list-actions` 放操作）。
- **面板** → `.panel`（`tint-weak` 底 + `border-subtle` 描边 + 16px 圆角）。
- **玻璃表面** → `.glass` / `.glass-strong`，只用于首页与浮层。
- **对话框** → `.modal-backdrop` + `.dialog`（宽 460px，`.dialog-wide` 660px），`.dialog-actions` 右对齐按钮组。
- **菜单与提示** → `.context-menu`（右键菜单）、`.toast`（底部居中轻提示）、`.alert` + `.alert-error/info/success`（行内提示条）。
- **徽标** → `.badge`（胶囊形，20px 高，只放计数或短标签）。
- **首页专属** → `.sun-search`（54px 玻璃搜索框）、`.sun-metric`（监控卡片）、`.sun-card-shell`（48px 图标壳）、`.sun-add-card`、`.sun-fab`（右下角悬浮按钮）、`.app-tile` / `.app-icon`（应用中心卡片）。
- **图标** → 统一使用 `AppIcon.vue`（24×24 线性图标，描边 1.8，`currentColor`），不混用 emoji 作为功能图标；emoji 只允许出现在用户自选的应用图标中。

`components` 中的每个条目都以深色主题为默认值，带 `-light` 后缀的条目是浅色主题下的同名组件变体；`hover` / `-hover` 条目是悬停态。分割线与焦点环用 `divider*` / `focus-ring` 表达，因为规范里的组件属性不包含 `borderColor`。

```yaml
components:
  button-primary:
    backgroundColor: "{colors.primary}"
    textColor: "{colors.on-primary}"
    typography: "{typography.label}"
    rounded: "{rounded.sm}"
    height: 34px
    padding: 0 14px
  button-primary-hover:
    backgroundColor: "{colors.primary-hover}"
  button-primary-light:
    backgroundColor: "{colors.light.primary}"
    textColor: "{colors.light.on-primary}"
    typography: "{typography.label}"
    rounded: "{rounded.sm}"
    height: 34px
    padding: 0 14px
  button-primary-light-hover:
    backgroundColor: "{colors.light.primary-hover}"
  button-secondary:
    backgroundColor: "{colors.dark.tint}"
    typography: "{typography.label}"
    rounded: "{rounded.sm}"
    height: 34px
  button-secondary-hover:
    backgroundColor: "{colors.dark.tint-strong}"
  button-secondary-light:
    backgroundColor: "{colors.light.tint}"
    typography: "{typography.label}"
    rounded: "{rounded.sm}"
    height: 34px
  button-secondary-light-hover:
    backgroundColor: "{colors.light.tint-strong}"
  button-danger:
    backgroundColor: "{colors.dark.danger-soft}"
    typography: "{typography.label}"
    rounded: "{rounded.sm}"
    height: 34px
  button-danger-hover:
    backgroundColor: "{colors.dark.danger}"
    textColor: "{colors.dark.on-danger}"
  button-danger-light:
    backgroundColor: "{colors.light.danger-soft}"
    typography: "{typography.label}"
    rounded: "{rounded.sm}"
    height: 34px
  button-danger-light-hover:
    backgroundColor: "{colors.light.danger}"
    textColor: "{colors.light.on-danger}"
  button-sm:
    typography: "{typography.label-sm}"
    rounded: "{rounded.xs}"
    height: 28px
    padding: 0 10px
  icon-button:
    textColor: "{colors.dark.on-surface-muted}"
    rounded: "{rounded.sm}"
    size: 28px
  icon-button-light:
    textColor: "{colors.light.on-surface-muted}"
    rounded: "{rounded.sm}"
    size: 28px
  link:
    textColor: "{colors.dark.accent-text}"
    typography: "{typography.body-sm}"
  link-light:
    textColor: "{colors.light.accent-text}"
    typography: "{typography.body-sm}"
  heading:
    textColor: "{colors.dark.on-surface-strong}"
    typography: "{typography.title}"
  heading-light:
    textColor: "{colors.light.on-surface-strong}"
    typography: "{typography.title}"
  placeholder:
    textColor: "{colors.dark.on-surface-faint}"
    typography: "{typography.body-sm}"
  placeholder-light:
    textColor: "{colors.light.on-surface-faint}"
    typography: "{typography.body-sm}"
  focus-ring:
    backgroundColor: "{colors.dark.accent-soft}"
    rounded: "{rounded.pill}"
    size: 3px
  focus-ring-light:
    backgroundColor: "{colors.light.accent-soft}"
    rounded: "{rounded.pill}"
    size: 3px
  page:
    backgroundColor: "{colors.dark.surface}"
  page-light:
    backgroundColor: "{colors.light.surface}"
  page-sunken:
    backgroundColor: "{colors.dark.surface-sunken}"
  page-sunken-light:
    backgroundColor: "{colors.light.surface-sunken}"
  input:
    backgroundColor: "{colors.dark.input}"
    textColor: "{colors.dark.on-surface}"
    typography: "{typography.body-sm}"
    rounded: "{rounded.md}"
    height: 36px
    padding: 0 12px
  input-light:
    backgroundColor: "{colors.light.input}"
    textColor: "{colors.light.on-surface}"
    typography: "{typography.body-sm}"
    rounded: "{rounded.md}"
    height: 36px
    padding: 0 12px
  select:
    backgroundColor: "{colors.dark.input}"
    textColor: "{colors.dark.on-surface}"
    typography: "{typography.body-sm}"
    rounded: "{rounded.md}"
    height: 36px
  select-light:
    backgroundColor: "{colors.light.input}"
    textColor: "{colors.light.on-surface}"
    typography: "{typography.body-sm}"
    rounded: "{rounded.md}"
    height: 36px
  textarea:
    backgroundColor: "{colors.dark.input}"
    textColor: "{colors.dark.on-surface}"
    typography: "{typography.body-sm}"
    rounded: "{rounded.md}"
  textarea-light:
    backgroundColor: "{colors.light.input}"
    textColor: "{colors.light.on-surface}"
    typography: "{typography.body-sm}"
    rounded: "{rounded.md}"
  segmented:
    backgroundColor: "{colors.dark.tint-weak}"
    typography: "{typography.label}"
    rounded: "{rounded.md}"
    height: 38px
  segmented-light:
    backgroundColor: "{colors.light.tint-weak}"
    typography: "{typography.label}"
    rounded: "{rounded.md}"
    height: 38px
  segment-active:
    backgroundColor: "{colors.dark.surface-raised}"
    textColor: "{colors.dark.on-surface-strong}"
    typography: "{typography.label}"
    rounded: "{rounded.sm}"
    height: 30px
  segment-active-light:
    backgroundColor: "{colors.light.surface-raised}"
    textColor: "{colors.light.on-surface-strong}"
    typography: "{typography.label}"
    rounded: "{rounded.sm}"
    height: 30px
  badge:
    backgroundColor: "{colors.dark.tint}"
    typography: "{typography.label-sm}"
    rounded: "{rounded.pill}"
    height: 20px
  badge-light:
    backgroundColor: "{colors.light.tint}"
    typography: "{typography.label-sm}"
    rounded: "{rounded.pill}"
    height: 20px
  panel:
    backgroundColor: "{colors.dark.tint-weak}"
    rounded: "{rounded.lg}"
  panel-light:
    backgroundColor: "{colors.light.tint-weak}"
    rounded: "{rounded.lg}"
  dialog:
    backgroundColor: "{colors.dark.surface-raised}"
    textColor: "{colors.dark.on-surface}"
    rounded: "{rounded.2xl}"
    padding: 26px
  dialog-light:
    backgroundColor: "{colors.light.surface-raised}"
    textColor: "{colors.light.on-surface}"
    rounded: "{rounded.2xl}"
    padding: 26px
  dialog-backdrop:
    backgroundColor: "{colors.dark.overlay}"
  dialog-backdrop-light:
    backgroundColor: "{colors.light.overlay}"
  context-menu:
    backgroundColor: "{colors.dark.surface-raised}"
    textColor: "{colors.dark.on-surface}"
    typography: "{typography.body-sm}"
    rounded: "{rounded.lg}"
  context-menu-light:
    backgroundColor: "{colors.light.surface-raised}"
    textColor: "{colors.light.on-surface}"
    typography: "{typography.body-sm}"
    rounded: "{rounded.lg}"
  toast:
    backgroundColor: "{colors.dark.surface-raised}"
    textColor: "{colors.dark.on-surface}"
    typography: "{typography.body-sm}"
    rounded: "{rounded.pill}"
  toast-light:
    backgroundColor: "{colors.light.surface-raised}"
    textColor: "{colors.light.on-surface}"
    typography: "{typography.body-sm}"
    rounded: "{rounded.pill}"
  glass:
    backgroundColor: "{colors.dark.glass}"
    rounded: "{rounded.lg}"
  glass-light:
    backgroundColor: "{colors.light.glass}"
    rounded: "{rounded.lg}"
  glass-strong:
    backgroundColor: "{colors.dark.glass-strong}"
    rounded: "{rounded.lg}"
  glass-strong-light:
    backgroundColor: "{colors.light.glass-strong}"
    rounded: "{rounded.lg}"
  glass-outline:
    backgroundColor: "{colors.dark.glass-border}"
    height: 1px
  glass-outline-light:
    backgroundColor: "{colors.light.glass-border}"
    height: 1px
  glass-button-hover:
    backgroundColor: "{colors.dark.glass-hover}"
    rounded: "{rounded.sm}"
    size: 28px
  glass-button-hover-light:
    backgroundColor: "{colors.light.glass-hover}"
    rounded: "{rounded.sm}"
    size: 28px
  text-on-glass:
    textColor: "{colors.dark.on-glass}"
    typography: "{typography.body-sm}"
  text-on-glass-light:
    textColor: "{colors.light.on-glass}"
    typography: "{typography.body-sm}"
  sun-empty-text:
    textColor: "{colors.dark.on-glass-muted}"
    typography: "{typography.body-sm}"
  sun-empty-text-light:
    textColor: "{colors.light.on-glass-muted}"
    typography: "{typography.body-sm}"
  divider:
    backgroundColor: "{colors.dark.border}"
    height: 1px
  divider-light:
    backgroundColor: "{colors.light.border}"
    height: 1px
  divider-strong:
    backgroundColor: "{colors.dark.border-strong}"
    height: 1px
  divider-strong-light:
    backgroundColor: "{colors.light.border-strong}"
    height: 1px
  divider-subtle:
    backgroundColor: "{colors.dark.border-subtle}"
    height: 1px
  divider-subtle-light:
    backgroundColor: "{colors.light.border-subtle}"
    height: 1px
  text-danger:
    textColor: "{colors.dark.danger}"
    typography: "{typography.body-sm}"
  text-danger-light:
    textColor: "{colors.light.danger}"
    typography: "{typography.body-sm}"
  text-success:
    textColor: "{colors.dark.success}"
    typography: "{typography.body-sm}"
  text-success-light:
    textColor: "{colors.light.success}"
    typography: "{typography.body-sm}"
  text-warning:
    textColor: "{colors.dark.warning}"
    typography: "{typography.body-sm}"
  text-warning-light:
    textColor: "{colors.light.warning}"
    typography: "{typography.body-sm}"
  alert-error:
    backgroundColor: "{colors.dark.danger-soft}"
    rounded: "{rounded.md}"
  alert-error-light:
    backgroundColor: "{colors.light.danger-soft}"
    rounded: "{rounded.md}"
  alert-info:
    backgroundColor: "{colors.dark.accent-soft}"
    rounded: "{rounded.md}"
  alert-info-light:
    backgroundColor: "{colors.light.accent-soft}"
    rounded: "{rounded.md}"
  alert-success:
    backgroundColor: "{colors.dark.success-soft}"
    rounded: "{rounded.md}"
  alert-success-light:
    backgroundColor: "{colors.light.success-soft}"
    rounded: "{rounded.md}"
  sun-search:
    backgroundColor: "{colors.dark.glass}"
    rounded: "{rounded.lg}"
    height: 54px
  sun-search-light:
    backgroundColor: "{colors.light.glass}"
    rounded: "{rounded.lg}"
    height: 54px
  sun-card-shell:
    backgroundColor: "{colors.dark.glass}"
    rounded: "{rounded.xl}"
    size: 48px
  sun-card-shell-light:
    backgroundColor: "{colors.light.glass}"
    rounded: "{rounded.xl}"
    size: 48px
  sun-metric:
    backgroundColor: "{colors.dark.glass}"
    rounded: "{rounded.lg}"
  sun-metric-light:
    backgroundColor: "{colors.light.glass}"
    rounded: "{rounded.lg}"
  sun-fab:
    backgroundColor: "{colors.dark.glass-strong}"
    rounded: "{rounded.pill}"
    size: 40px
  sun-fab-light:
    backgroundColor: "{colors.light.glass-strong}"
    rounded: "{rounded.pill}"
    size: 40px
  app-tile:
    backgroundColor: "{colors.dark.tint-weak}"
    rounded: "{rounded.lg}"
    padding: 14px
  app-tile-light:
    backgroundColor: "{colors.light.tint-weak}"
    rounded: "{rounded.lg}"
    padding: 14px
```

## Do's and Don'ts

- Do 用 `var(--...)` 令牌写样式；新增颜色/圆角/时长先在本文件登记，再在 `style.css` 定义对应变量。
- Do 同一屏只保留一个 `.btn-primary`；其余操作降级为 `.btn-secondary` / `.btn-ghost`。
- Do 所有可交互元素都提供 `:focus-visible` 焦点环（`0 0 0 3px var(--accent-soft)`）。
- Do 在玻璃表面上使用 `--glass-text` / `--glass-muted`，不直接用 `--text`。
- Do 图标统一走 `AppIcon.vue`，尺寸 14 / 16 / 18px 三档为主。
- Don't 在组件里写十六进制颜色、`rgba()` 或 px 圆角；需要新值时回到令牌。
- Don't 在同一个视图里混用不同圆角档位表达同一层级（例如对话框 16px、菜单 12px）。
- Don't 用阴影区分普通分区；普通分区用 `border-subtle` 或留白。
- Don't 用 emoji 当功能图标（用户自选的应用图标除外）。
- Don't 让动效超过 250ms，也不要让循环动画出现在非进度元素上。
- Don't 引入第三种字体家族；等宽字体只用于代码与 JSON 文本域。
- Don't 把浅色主题做成简单反色：浅色主题的边框、玻璃与阴影使用独立的 `light.*` 令牌。
