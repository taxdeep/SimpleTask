# 03 · Layout System（全局布局）

> 尺寸全部引用 [02-Design-Tokens.md](02-Design-Tokens.md) 的 Token。本文件是区域结构、滚动、溢出规则的唯一定义处。
> 分辨率与缩放的逐档表现见 [10-Responsive-Design.md](10-Responsive-Design.md)。

## 1. Application Shell

```
┌────────┬──────────────────────────────────────────────────────────┐
│        │ TopBar            --topbar-h                             │
│  Rail  ├──────────────────────────────────────────────────────────┤
│        │ PageHeader        --page-header-h                        │
│ --rail │ Tabs / Toolbar    --toolbar-h      （可选，0～2 条）      │
│  -w    │ MessageBar        自适应高度        （仅有消息时出现）     │
│        │ ┌──────────────────────────────────────────────────────┐ │
│        │ │ Body（唯一可伸缩区域；内部滚动规则由页面模板决定）     │ │
│        │ └──────────────────────────────────────────────────────┘ │
│        │ ActionBar         --actionbar-h    （仅录入类页面）       │
│        │ StatusBar         --statusbar-h                          │
└────────┴──────────────────────────────────────────────────────────┘
```

| 编号 | 级别 | 规则 | 验收 |
|---|---|---|---|
| UI-LAYOUT-001 | MUST | Shell 占满视口：`html, body, #root { height: 100%; overflow: hidden }`。`body` 永不滚动。 | 任意页面任意数据量下 `document.scrollingElement.scrollHeight === clientHeight`。 |
| UI-LAYOUT-002 | MUST | Shell 是两列 CSS Grid：`grid-template-columns: var(--rail-w) minmax(0, 1fr)`（折叠时第一列 `--rail-w-collapsed`）。右列是纵向 flex：TopBar、Page（`flex: 1; min-height: 0`）。 | — |
| UI-LAYOUT-003 | MUST | Page 是纵向 flex，子区域自上而下固定为：PageHeader → Tabs → Toolbar → MessageBar → Body → ActionBar → StatusBar。只有 Body 是 `flex: 1 1 0; min-height: 0`，其余 `flex: none`。页面 MUST NOT 改变这个顺序。 | DOM 顺序与此一致。 |
| UI-LAYOUT-004 | MUST | 所有固定区域（TopBar、PageHeader、Tabs、Toolbar、ActionBar、StatusBar）在任何滚动位置都可见，靠 UI-LAYOUT-003 的结构实现，MUST NOT 用 `position: sticky/fixed` 实现它们。 | 滚动 Body 时上述区域的 `getBoundingClientRect().top` 不变。 |
| UI-LAYOUT-005 | MUST | 视口小于 `--app-min-w` × `--app-min-h` 时，`#root` 设 `min-width / min-height` 为该值，并允许 `html` 出现滚动条（这是 `body` 允许滚动的唯一情形）。 | 1000×560 视口出现整页滚动条且布局不塌陷。 |
| UI-LAYOUT-006 | MUST NOT | 页面代码不得调用 `window.scrollTo`、`element.scrollIntoView({behavior:'smooth'})`。需要让某行可见时只用 `scrollIntoView({block:'nearest'})`。 | `grep -n "scrollTo\|behavior: 'smooth'" web/src` 无结果。 |
| UI-LAYOUT-007 | MUST | 登录页与初始化页不使用 Shell（模板 T-AUTH）。`/`、`/companies`、`/admin` 使用 Shell 但导航只显示「全局」分组（见 §2）。 | — |

## 2. Rail（左侧导航）

结构（自上而下）：

```
┌──────────────────────┐
│ [C] Citus        [⇤] │  品牌行，高 --topbar-h
├──────────────────────┤
│ ▸ 当前账套名称        │  账套切换行，高 --rail-item-h（仅在账套内）
├──────────────────────┤
│ 概览                  │
│ ── 日常 ──            │  分组标题，高 24px，--text-xs，--color-rail-group
│ 销售发票              │
│ 采购账单              │
│ 凭证                  │
│ 银行                  │
│ 银行对账              │
│ 工资                  │
│ ── 资料 ──            │
│ 客户 / 供应商 / 科目表 │
│ ── 报表与期间 ──      │
│ 报表 / 会计期间        │
│ ── 设置 ──            │
│ 账套设置 / 成员        │
│        （弹性空白）    │
│ 全部账套              │
│ 系统管理              │
└──────────────────────┘
```

导航项定义（唯一来源；顺序即显示顺序）：

| 分组 (i18n key) | 项 | 路由 | i18n key | 图标 | 显示条件 |
|---|---|---|---|---|---|
| —（无标题） | 首页 | `/` | `nav.root` | `LayoutDashboard` | 不在账套内 |
| — | 首页 | `/c/:id` | `nav.home` | `LayoutDashboard` | 在账套内 |
| `nav.group.ar`（可折叠，新增 key） | 销售与应收（子项见 BL-00 UI-BL-015） | `/c/:id/ar` 及其子路由 | 见 BL-00 §3 | `FileText` | 在账套内 |
| `nav.group.ap`（可折叠，新增 key） | 采购与应付（子项见 BL-00 UI-BL-015） | `/c/:id/ap` 及其子路由 | 见 BL-00 §3 | `Receipt` | 在账套内 |
| `nav.group.daily` | 凭证录入 | `/c/:id/entries` | `nav.entries` | `BookOpen` | 在账套内 |
| | 银行 | `/c/:id/bank` | `nav.bank` | `Landmark` | 在账套内 |
| | 对账 | `/c/:id/reconcile` | `nav.reconcile` | `ListChecks` | 在账套内 |
| | 工资 | `/c/:id/payroll` | `nav.payroll` | `Banknote` | 在账套内且角色 ∈ {owner, admin, sysadmin}（现有逻辑，保持） |
| `nav.group.master` | 科目表 | `/c/:id/chart` | `nav.chart` | `ListTree` | 在账套内 |
| `nav.group.reports` | 报表 | `/c/:id/reports` | `nav.reports` | `BarChart3` | 在账套内 |
| | 期间 | `/c/:id/periods` | `nav.periods` | `CalendarRange` | 在账套内 |
| `nav.group.settings` | 账套设置 | `/c/:id/profile` | `nav.profile` | `Building2` | 在账套内 |
| | 成员 | `/c/:id/members` | `nav.members` | `UserCog` | 在账套内 |
| 底部固定 | 账套 | `/companies` | `nav.companies` | `Library` | 始终 |
| 底部固定 | 系统管理 | `/admin` | `nav.admin` | `Settings` | `isSysadmin` |

> 「项」一列是各 key 在 `i18n.tsx` 中**现有的中文译文**；导航文字 MUST 取自这些现有 key，MUST NOT 改动其译文（上方示意图中的文字仅为示意）。业务线（销售与应收、采购与应付）的分组、子项、折叠规则与旧路由重定向以 [business-lines/BL-00-Overview.md](business-lines/BL-00-Overview.md) §3～§4 为准（UI-BL-010～027）；客户、供应商已并入业务线分组。

| 编号 | 级别 | 规则 | 验收 |
|---|---|---|---|
| UI-LAYOUT-010 | MUST | Rail 宽 `--rail-w`，背景 `--color-rail-bg`，纵向 flex。中间导航区 `overflow-y: auto`（细滚动条），品牌行与底部固定项不滚动。 | 视口高 600 时底部两项仍可见。 |
| UI-LAYOUT-011 | MUST | 导航项：高 `--rail-item-h`，左内边距 `--space-3`，图标与文字间距 `--space-2`，文字 `--text-base`、`--color-rail-text`，单行，溢出省略号。hover：背景 `--color-rail-hover`、文字 `--color-rail-active-text`。 | — |
| UI-LAYOUT-012 | MUST | 当前项：背景 `--color-rail-hover`、文字 `--color-rail-active-text`、字重 600、左侧 `--indicator-width` 宽 `--color-rail-indicator` 指示条（用 `box-shadow: inset`，不占布局）。判定方式保持现状：`location.pathname === to` 精确匹配。 | 在 `/c/x/ar` 时只有 `nav.ar` 一项高亮。 |
| UI-LAYOUT-013 | MUST | 折叠态宽 `--rail-w-collapsed`：只显示图标（水平居中），隐藏文字、分组标题（改为 1px `--n-800` 分隔线，上下各 `--space-1`）、账套名。每项提供 Tooltip（右侧出现）。 | — |
| UI-LAYOUT-014 | MUST | 折叠状态来源：①用户点品牌行的 `PanelLeft` 按钮或按 `Ctrl+B`，保存到 `localStorage['citus.ui.rail']`（`expanded` / `collapsed`）；②视口宽 < 1280px 时强制折叠且忽略①（按钮禁用）。 | 1279px 宽强制折叠；1280px 恢复用户选择。 |
| UI-LAYOUT-015 | MUST | 品牌行：左侧 20×20px 圆角 `--radius-md`、背景 `--color-primary` 的方块内白色字母 `C`（600，`--text-sm`），其后文字 `Citus`（`--text-md`，白色）。MUST NOT 再使用「账」字或 emoji。 | — |
| UI-LAYOUT-016 | MUST | 账套切换行显示当前账套名称（单行省略），点击跳到 `/companies`。不在账套内时不渲染该行。 | — |
| UI-LAYOUT-017 | MUST | 导航项是 `<a>`（`Link`），可 Tab 聚焦；焦点环见 UI-STATE-008（在深色底上焦点环用 `--color-rail-indicator`）。 | — |
| UI-LAYOUT-018 | MUST NOT | 导航不显示当前账套不可用的模块。本期所有模块对所有账套可用；「模块按账套启用」属于待确认项 OQ-07，不实现。 | — |

## 3. TopBar

```
┌───────────────────────────────────────────────────────────────────────────┐
│ 账套名称 · FY2026        [ 🔍 搜索…                Ctrl+K ]      中/EN  (👤)▾ │
└───────────────────────────────────────────────────────────────────────────┘
  左：上下文（flex none）   中：GlobalSearch（居中，宽 360px）   右：工具（flex none）
```

| 编号 | 级别 | 规则 |
|---|---|---|
| UI-LAYOUT-020 | MUST | 高 `--topbar-h`，背景 `--color-surface`，下边框 `--border-width` `--color-border`，左右内边距 `--space-3`。三段 flex：左（上下文）、中（搜索，`flex: 1` 内居中）、右（工具）。 |
| UI-LAYOUT-021 | MUST | 右侧工具自左向右：语言切换（两段式 SegmentedControl「中 / EN」，只改当前浏览器，不写入公司；公司默认语言在公司资料里设置，WEB-104）、当前用户邮箱（v0.40 起显示；做用户菜单后移入菜单首行）、用户菜单（IconButton `CircleUser` + `ChevronDown`）。用户菜单项依次：显示密度·紧凑、显示密度·舒适（单选）、分隔线、退出登录（`LogOut`）。 |
| UI-LAYOUT-022 | MUST | 左侧上下文：在账套内显示账套名称（`--text-md`，最大宽 280px，省略号）；不在账套内显示 `nav.companies` 文案。现有工具栏里的「成员」「系统管理」文字链接删除（它们已在 Rail 中）。 |
| UI-LAYOUT-023 | MUST | GlobalSearch 输入框宽 360px（视口宽 < 1280px 时 240px），高 `--control-h`。行为保持现状（`Ctrl+K` 或 `/` 聚焦、分组结果、↑↓ Enter Esc），只按 C-SEARCHBOX 重做外观。 |
| UI-LAYOUT-024 | MUST NOT | TopBar 不放页面级操作按钮、不放面包屑、不放通知铃铛（无此功能）。 |

## 4. PageHeader

```
┌───────────────────────────────────────────────────────────────────────────┐
│ 页面标题  [状态徽标]  次要说明文字                       [次要操作] [次要操作] │
└───────────────────────────────────────────────────────────────────────────┘
```

| 编号 | 级别 | 规则 |
|---|---|---|
| UI-LAYOUT-030 | MUST | 高 `--page-header-h`，背景 `--color-surface`，下边框 `--color-border`，左右内边距 `--page-pad`，子项垂直居中，间距 `--space-2`。 |
| UI-LAYOUT-031 | MUST | 左侧：`h1` 页面标题（`--text-lg`，单行）；可选状态徽标（C-BADGE）；可选说明（`--text-sm`、`--color-text-muted`，单行省略）。 |
| UI-LAYOUT-032 | MUST | 右侧只放**页面级次要操作**（例如「新建」「刷新」），按钮用 `--control-h`。提交类主操作（保存 / 过账）MUST 放在 ActionBar，不放这里。列表类页面的「新建」是这里唯一允许的主按钮（见 UI-BUTTON-010）。 |
| UI-LAYOUT-033 | MUST | 标题文字来自 i18n；标题不随数据变化（例如编辑态不改标题，改用徽标或说明文字表达）。 |

## 5. Tabs 与 Toolbar

| 编号 | 级别 | 规则 |
|---|---|---|
| UI-LAYOUT-040 | MUST | Tabs 条与 Toolbar 高度均为 `--toolbar-h`，背景 `--color-surface`，下边框 `--color-border`，左右内边距 `--page-pad`。同一页面最多一条 Tabs + 一条 Toolbar。 |
| UI-LAYOUT-041 | MUST | Toolbar 左侧放筛选（SearchBox、Select、DatePicker、Checkbox），右侧放与当前列表相关的次要操作与记录数（`--text-sm` `--color-text-muted`）。控件用 `--control-h`，间距 `--space-2`。 |
| UI-LAYOUT-042 | MUST | Toolbar 内容溢出时不换行：右侧操作保持；左侧筛选从最右一个开始收进「筛选」下拉按钮（`MoreHorizontal`）。本期页面在 1024px 下均不触发（筛选项 ≤ 4 个），此规则为兜底。 |
| UI-LAYOUT-043 | MUST | Tab 切换的状态写入 URL 查询参数（参数名由页面文档规定），刷新后保持；切换 Tab MUST NOT 触发整页重新加载或 Shell 重新挂载。 |

## 6. MessageBar（页面级消息）

| 编号 | 级别 | 规则 |
|---|---|---|
| UI-LAYOUT-050 | MUST | 位置固定在 Toolbar 之下、Body 之上，占满宽度，`flex: none`。所有页面的错误信息都显示在这里（字段级错误除外），MUST NOT 各页自定位置。 |
| UI-LAYOUT-051 | MUST | 样式：内边距 `--space-2` `--page-pad`，左侧 `--indicator-width` 色条，背景 / 文字按语义色（error / warning / info / success），图标 16px，文字 `--text-base`，右端 `X` 关闭按钮。多行文字自动换行，最多显示 3 行，超出部分可滚动。 |
| UI-LAYOUT-052 | MUST | 同一时间最多一条。新消息替换旧消息。错误消息一直保留到：用户关闭、或同一操作再次提交、或离开页面。成功消息 MUST NOT 用 MessageBar，用 Toast（C-TOAST）。 |
| UI-LAYOUT-053 | MUST | MessageBar 的出现 / 消失会改变 Body 高度，这是唯一被允许的布局位移；Body 内的滚动位置 MUST 保持不变。 |

## 7. Body（工作区）

| 编号 | 级别 | 规则 |
|---|---|---|
| UI-LAYOUT-060 | MUST | Body 背景 `--color-bg`，内边距 `--page-pad`，`overflow: hidden`。内部如何分区、哪个区域滚动，由页面模板（[08-Page-Templates.md](08-Page-Templates.md)）规定。 |
| UI-LAYOUT-061 | MUST | 同一页面在同一时刻**纵向滚动容器最多一个可见**（左右分栏模板 T-MASTER / T-ALLOC / T-RECON 每栏各一个）。MUST NOT 出现滚动容器嵌套滚动容器（下拉菜单、Dialog 内部除外）。 |
| UI-LAYOUT-062 | MUST | 表格是 Body 的直接分区时占满可用高度（`flex: 1; min-height: 0`），由表格自身滚动，表头与合计行固定（UI-GRID-004）。 |
| UI-LAYOUT-063 | MUST | Panel（面板）：背景 `--color-surface`，边框 `--border-width` `--color-border`，圆角 `--radius-md`，无阴影，内边距 `--panel-pad`。Panel 标题是 `h2`（`--text-md`），与内容间距 `--space-2`。Panel 之间间距 `--section-gap`。 |
| UI-LAYOUT-064 | MUST NOT | 不使用「卡片网格」承载数据列表（现有 Home / Company 的卡片网格改为表格，见页面文档）。不使用 Panel 嵌套 Panel。 |
| UI-LAYOUT-065 | MUST | 内容宽度：表格与录入页占满 Body 宽度；T-SETTINGS 表单左对齐、最大宽 `--form-max-w`；MUST NOT 把内容整体居中留两侧空白（T-AUTH 除外）。 |

## 8. ActionBar

```
┌───────────────────────────────────────────────────────────────────────────┐
│ [删除] [更多 ▾]      提示/校验摘要文字                [取消] [次要] [主操作] │
└───────────────────────────────────────────────────────────────────────────┘
  左：破坏性与低频         中：状态提示（flex 1）          右：提交类，主操作最右
```

| 编号 | 级别 | 规则 |
|---|---|---|
| UI-LAYOUT-070 | MUST | 高 `--actionbar-h`，背景 `--color-surface-alt`，上边框 `--color-border-strong`，左右内边距 `--page-pad`，按钮间距 `--space-2`。位置固定在 Body 之下、StatusBar 之上。 |
| UI-LAYOUT-071 | MUST | 只有「有可提交内容」的模板使用 ActionBar：T-TXN、T-JOURNAL、T-ALLOC、T-RECON（对账进行中）、T-SETTINGS。其他模板不渲染 ActionBar。 |
| UI-LAYOUT-072 | MUST | 按钮顺序、文案、快捷键由 [07-Action-System.md](07-Action-System.md) 规定；页面 MUST NOT 自定顺序。 |
| UI-LAYOUT-073 | MUST | 中间提示区单行，`--text-sm`；显示内容优先级：①校验错误摘要（`--color-error`，例如「3 行有错误 · F8 定位」）②未保存更改提示 ③快捷键提示（`--color-text-muted`）。 |
| UI-LAYOUT-074 | MUST | T-MASTER 的右侧编辑面板与 Dialog / Drawer 有各自的底部操作条，结构与本节相同，高度同 `--actionbar-h`。 |

## 9. StatusBar

| 编号 | 级别 | 规则 |
|---|---|---|
| UI-LAYOUT-080 | MUST | 高 `--statusbar-h`，背景 `--color-surface-alt`，上边框 `--color-border`，`--text-sm`、`--color-text-secondary`，左右内边距 `--page-pad`，各段之间用 ` · ` 分隔。所有使用 Shell 的页面都渲染。 |
| UI-LAYOUT-081 | MUST | 左段（页面上下文，页面文档指定），例如「共 128 条 · 已选 3 条」「第 4 行 / 共 12 行」。右段固定为：本位币代码（在账套内）· 当前财年标签（在账套内且页面与期间有关）· 版本号 `v{version}`（来自 `/api/version`，启动时取一次）。 |
| UI-LAYOUT-082 | MUST NOT | StatusBar 不放可点击控件，不显示错误。 |

## 10. 表单布局

| 编号 | 级别 | 规则 |
|---|---|---|
| UI-LAYOUT-090 | MUST | 单据头（C-DOCHEADER）与筛选表单用**上置标签**：标签在控件上方，`--text-sm`、`--color-text-secondary`，间距 `--label-gap`。字段横向排列并自动换行，间距 `--field-gap-x` / `--field-gap-y`。 |
| UI-LAYOUT-091 | MUST | 设置类表单（T-SETTINGS）与 Dialog 表单用**左置标签**：标签列宽 `--label-w`、右侧控件列，标签与控件首行基线对齐，行间距 `--field-gap-y`。 |
| UI-LAYOUT-092 | MUST | 必填字段在标签后加红色 `*`（`--color-error`，与标签间隔 `--space-0-5`）。MUST NOT 用 placeholder 代替标签。 |
| UI-LAYOUT-093 | MUST | 字段级错误文字显示在控件正下方，`--text-sm`、`--color-error`，占用预留的 16px 行高 —— 该行**始终保留**（没有错误时为空），以保证出现错误时不发生布局位移。单据头（上置标签布局）为节省高度不预留该行，其字段错误改用控件 Invalid 状态 + Tooltip + MessageBar。 |
| UI-LAYOUT-094 | MUST | 字段宽度只能取 UI-SIZE-050～055 的档位，由页面文档逐字段指定。 |
| UI-LAYOUT-095 | MUST | Tab 顺序等于视觉顺序（先行后列，从左到右、自上而下）；MUST NOT 使用正数 `tabindex`。 |

## 11. Dialog 与 Drawer 的使用边界

| 编号 | 级别 | 规则 |
|---|---|---|
| UI-LAYOUT-100 | MUST | Dialog 只用于：①危险 / 不可撤销操作的确认（C-CONFIRM）②字段 ≤ 8 个的一次性小表单（如新建银行账户、开始对账、添加成员）③Lookup 选择器。MUST NOT 用 Dialog 承载单据录入或带明细表格的表单。 |
| UI-LAYOUT-101 | MUST | Drawer 只用于**只读**的上下文详情（如报表钻取、单据查看）。本期只有 T-REPORT 的科目明细钻取使用 Drawer 的替代方案——页内切换（保持现状），因此本期不实例化 Drawer，组件规范保留备用。 |
| UI-LAYOUT-102 | MUST NOT | 不使用 `window.alert` / `window.confirm` / `window.prompt`。 |
| UI-LAYOUT-103 | MUST | Dialog 垂直位置：顶部距视口 `max(48px, 12vh)`，水平居中；最大高度 `calc(100vh - 96px)`，内容区内部滚动，标题与底部操作条固定。 |

## 12. 区域最小尺寸与显示优先级

当高度不足时，按以下顺序让出空间（序号小的先让）：

1. Body 内的主表格（最少保留 表头 + 3 行 + 合计行）。
2. Body 内的单据头（保持自身高度，不压缩）。
3. 高度仍不足（视口 < `--app-min-h`）→ 触发 UI-LAYOUT-005 的整页滚动。

固定区域（TopBar、PageHeader、Toolbar、ActionBar、StatusBar）永不压缩、永不隐藏。

各区域最小宽度：Rail 折叠 48px；Body ≥ 976px（1024 − 48）；T-MASTER 右侧面板固定 `--side-panel-w`，左侧列表 ≥ 480px，不足时面板改为覆盖层（见 UI-TPL-MASTER-006）。
