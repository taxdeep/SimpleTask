# 02 · Design Tokens（设计参数的唯一权威来源）

> 本文件是全部颜色、字体、尺寸、间距、圆角、阴影、层级参数的**唯一定义处**。
> 其他文档只能用编号或 Token 名引用，MUST NOT 重新写出数值。
> 实现位置：`web/src/styles/tokens.css`（见 TASK-001）。Token 以 CSS 自定义属性实现。

## 规则

| 编号 | 级别 | 规则 |
|---|---|---|
| UI-TOKEN-001 | MUST | 组件与页面样式里的颜色、字号、间距、高度、圆角、阴影、z-index 只能写 `var(--token)`，MUST NOT 写字面值（`0`、`1px` 边框宽度、`100%`、`auto` 除外）。 |
| UI-TOKEN-002 | MUST NOT | 不得新增本文件未列出的 Token。确需新增时先改本文件并在 [14-Design-Decisions.md](14-Design-Decisions.md) 记录。 |
| UI-TOKEN-003 | MUST | 密度切换只通过 `<html data-density="compact|comfortable">` 改变 §4 的 Token 值；组件内 MUST NOT 判断密度。 |
| UI-TOKEN-004 | MUST NOT | 不使用渐变、`text-transform: uppercase`、`letter-spacing`、`filter`、`backdrop-filter`。 |

## 1. 颜色

### 1.1 基础色板（只用于定义语义 Token，组件 MUST NOT 直接引用色板）

| 色板 | 值 | | 色板 | 值 |
|---|---|---|---|---|
| `--n-0` | `#FFFFFF` | | `--b-50` | `#EFF6FF` |
| `--n-50` | `#F8FAFC` | | `--b-100` | `#DBEAFE` |
| `--n-100` | `#F1F5F9` | | `--b-200` | `#BFDBFE` |
| `--n-200` | `#E2E8F0` | | `--b-500` | `#3B82F6` |
| `--n-300` | `#CBD5E1` | | `--b-600` | `#2563EB` |
| `--n-400` | `#94A3B8` | | `--b-700` | `#1D4ED8` |
| `--n-500` | `#64748B` | | `--b-800` | `#1E40AF` |
| `--n-600` | `#475569` | | `--g-50` `#F0FDF4` · `--g-200` `#BBF7D0` · `--g-700` `#15803D` | |
| `--n-700` | `#334155` | | `--y-50` `#FEFCE8` · `--y-200` `#FDE68A` · `--y-700` `#A16207` | |
| `--n-800` | `#1E293B` | | `--r-50` `#FEF2F2` · `--r-200` `#FECACA` · `--r-600` `#DC2626` · `--r-700` `#B91C1C` | |
| `--n-900` | `#0F172A` | | | |

### 1.2 语义颜色（UI-COLOR-xxx）

| 编号 | Token | 值 | 用途 | 禁止 |
|---|---|---|---|---|
| UI-COLOR-001 | `--color-primary` | `--b-600` | 主按钮背景、链接、选中 Tab 下划线、焦点环、当前导航指示条 | 不用于大面积背景、不用于正数金额 |
| UI-COLOR-002 | `--color-primary-hover` | `--b-700` | 主按钮 hover、链接 hover | — |
| UI-COLOR-003 | `--color-primary-active` | `--b-800` | 主按钮按下 | — |
| UI-COLOR-004 | `--color-primary-soft` | `--b-50` | 当前行、下拉高亮项、选中列表项背景 | 不用于按钮 |
| UI-COLOR-005 | `--color-primary-soft-strong` | `--b-100` | 表格多选区域、拖拽填充预览 | — |
| UI-COLOR-010 | `--color-bg` | `--n-100` | 应用工作区底色（Workspace 背后） | 不用于表格 |
| UI-COLOR-011 | `--color-surface` | `--n-0` | 面板、表格、对话框、输入框（可编辑） | — |
| UI-COLOR-012 | `--color-surface-alt` | `--n-50` | 表头、行号列、工具栏、ActionBar、StatusBar、只读输入框 | — |
| UI-COLOR-013 | `--color-surface-calc` | `--n-100` | 自动计算单元格、汇总行 | — |
| UI-COLOR-014 | `--color-border` | `--n-200` | 面板边框、表格行分隔线 | 不用于可操作控件 |
| UI-COLOR-015 | `--color-border-strong` | `--n-300` | 表头下边线、合计行上边线、分区分隔线 | — |
| UI-COLOR-017 | `--color-control-border` / `--color-control-border-hover` | `#7C8BA1` / `--n-500` | 输入框、下拉、日期、复选框、分段控件的边框与悬停 | 对白底与页面底色 ≥ 3:1；不用于分隔线 |
| UI-COLOR-016 | `--color-hover` | `--n-50` | 行 hover、次要按钮 hover、菜单项 hover | — |
| UI-COLOR-020 | `--color-text` | `--n-900` | 正文、金额、输入值 | — |
| UI-COLOR-021 | `--color-text-secondary` | `--n-600` | 字段标签、表头文字、次要信息 | — |
| UI-COLOR-022 | `--color-text-muted` | `#5B6B82` | 说明文字、行号、空值「—」、停用项 | 不用于需要阅读的金额 |
| UI-COLOR-023 | `--color-text-placeholder` | `--n-500` | placeholder | 不用于任何真实数据 |
| UI-COLOR-024 | `--color-text-disabled` | `--n-400` | 禁用控件文字 | — |
| UI-COLOR-025 | `--color-text-on-primary` | `--n-0` | 主按钮文字 | — |
| UI-COLOR-030 | `--color-success` / `-bg` / `-border` | `--g-700` / `--g-50` / `--g-200` | 已结清、已平衡、成功提示 | 不用于正数金额着色 |
| UI-COLOR-031 | `--color-warning` / `-bg` / `-border` | `--y-700` / `--y-50` / `--y-200` | 部分结清、草稿、已锁定、需注意 | — |
| UI-COLOR-032 | `--color-error` / `-bg` / `-border` | `--r-700` / `--r-50` / `--r-200` | 校验错误、不平衡、危险操作文字 | — |
| UI-COLOR-033 | `--color-error-solid` | `--r-600` | 危险主按钮背景、错误单元格内描边 | — |
| UI-COLOR-034 | `--color-info` / `-bg` / `-border` | `--b-700` / `--b-50` / `--b-200` | 已过账未结、信息提示 | — |
| UI-COLOR-035 | `--color-neutral-badge` / `-bg` | `--n-600` / `--n-100` | 作废、已关闭、停用徽标 | — |
| UI-COLOR-040 | `--color-focus-ring` | `--b-600` | 所有焦点环（2px） | — |
| UI-COLOR-041 | `--color-negative` | `--r-700` | 负数金额（仅 [09](09-Accounting-Display.md) UI-ACC-004 指定的列） | 其他位置的负数不着色 |
| UI-COLOR-042 | `--color-highlight` | `#FEF08A` | 搜索命中文字背景 | — |
| UI-COLOR-050 | `--color-rail-bg` | `--n-900` | 左侧导航背景 | — |
| UI-COLOR-051 | `--color-rail-text` | `--n-300` | 导航文字、图标 | — |
| UI-COLOR-052 | `--color-rail-hover` | `--n-800` | 导航 hover 与当前项背景 | — |
| UI-COLOR-053 | `--color-rail-active-text` | `--n-0` | 导航 hover/当前项文字 | — |
| UI-COLOR-054 | `--color-rail-indicator` | `--b-500` | 当前项左侧 3px 指示条 | — |
| UI-COLOR-055 | `--color-rail-group` | `--n-400` | 导航分组标题 | — |
| UI-COLOR-060 | `--color-overlay` | `rgba(15,23,42,0.40)` | Dialog / Drawer 遮罩 | — |

### 1.3 单元格与控件状态色（UI-STATE-xxx）

| 编号 | 状态 | 背景 | 文字 | 边框 / 描边 |
|---|---|---|---|---|
| UI-STATE-001 | Editable（可编辑） | `--color-surface` | `--color-text` | 控件：`--color-border`；单元格：无 |
| UI-STATE-002 | Read-only（只读） | `--color-surface-alt` | `--color-text` | 同上 |
| UI-STATE-003 | Calculated（自动计算） | `--color-surface-calc` | `--color-text` | 同上 |
| UI-STATE-004 | Hover（行 / 项） | `--color-hover` | 不变 | 不变 |
| UI-STATE-005 | Current row（当前行） | `--color-primary-soft` | 不变 | 不变 |
| UI-STATE-006 | Selected cell（当前单元格） | 保持自身状态背景 | 不变 | `outline: 2px solid --color-focus-ring; outline-offset: -2px` |
| UI-STATE-007 | Selected range（多选区域） | `--color-primary-soft-strong` | 不变 | 不变 |
| UI-STATE-008 | Focus（非表格控件） | 不变 | 不变 | `outline: 2px solid --color-focus-ring; outline-offset: -1px`；边框色变透明 |
| UI-STATE-009 | Disabled | `--color-surface-alt` | `--color-text-disabled` | `--color-border`；`cursor: not-allowed` |
| UI-STATE-010 | Invalid（校验错误） | `--color-error-bg` | `--color-text` | 控件：边框 `--color-error-solid`；单元格：`box-shadow: inset 0 0 0 1px --color-error-solid` |
| UI-STATE-011 | Active（按下） | 见各组件 | — | — |

优先级（同一单元格多个状态同时成立时取最靠前者的**背景**）：Invalid > Selected range > Current row > Hover > 自身状态（001/002/003）。Selected cell 的 outline 与任何背景叠加。

## 2. 字体（UI-FONT-xxx）

| 编号 | Token | 值 |
|---|---|---|
| UI-FONT-001 | `--font-family` | `"Segoe UI", -apple-system, BlinkMacSystemFont, "PingFang SC", "Microsoft YaHei UI", "Microsoft YaHei", "Noto Sans CJK SC", sans-serif` |
| UI-FONT-002 | `--font-numeric` | `font-variant-numeric: tabular-nums lining-nums`（以工具类 `.num` 及所有表格单元格、金额控件应用；不换字体） |
| UI-FONT-003 | `--font-weight-regular` / `-semibold` / `-bold` | `400` / `600` / `700` |

字号 / 行高（不随密度变化）：

| 编号 | Token | 字号 / 行高 / 字重 | 用途 |
|---|---|---|---|
| UI-FONT-010 | `--text-xs` | 11px / 16px / 400 | 行号、键盘提示、徽标内文字（徽标用 600） |
| UI-FONT-011 | `--text-sm` | 12px / 16px / 400 | 字段标签、表头（600）、说明文字、StatusBar |
| UI-FONT-012 | `--text-base` | 13px / 20px / 400 | 正文、输入值、表格单元格、按钮（按钮用 400，主按钮 600） |
| UI-FONT-013 | `--text-md` | 14px / 20px / 600 | 分区标题（Section title）、Dialog 标题、公司名 |
| UI-FONT-014 | `--text-lg` | 16px / 24px / 600 | 页面标题（Page title） |
| UI-FONT-015 | `--text-xl` | 20px / 28px / 600 | 仪表盘 KPI 数字、登录页产品名（仅此两处） |

| 编号 | 级别 | 规则 |
|---|---|---|
| UI-FONT-020 | MUST | 标题层级只有三级：页面标题 `--text-lg`、分区标题 `--text-md`、小节标题 `--text-base` + 600。HTML 标签分别用 `h1` / `h2` / `h3`，每页恰好一个 `h1`。 |
| UI-FONT-021 | MUST | 所有数字列、金额、日期、单据号、科目代码应用 UI-FONT-002。 |
| UI-FONT-022 | MUST | 合计行、小计行文字用 600；最终合计（Total / Net income / 总资产等）用 700。除此之外正文 MUST NOT 加粗整段文字。 |
| UI-FONT-023 | MUST | 中英文混排：中文与紧邻的英文单词、数字之间不手工插入空格（由字体自然间距处理）；标点使用所在语言的标点；`·`（U+00B7，两侧各一个半角空格）是唯一允许的行内分隔符。 |
| UI-FONT-024 | MUST NOT | 不使用斜体（现有 `em` 计算行改为 `--color-text-secondary` 正体，见 UI-ACC-020）。不使用 12px 以下的可读正文。 |
| UI-FONT-025 | MUST | 界面文字全部来自 `lib/i18n.tsx`，中文与英文都必须提供；MUST NOT 在组件里写死任何语言的文字。 |

## 3. 间距、圆角、阴影、层级（不随密度变化）

| 编号 | Token | 值 | 用途 |
|---|---|---|---|
| UI-SPACE-001 | `--space-0-5` `--space-1` `--space-1-5` `--space-2` `--space-3` `--space-4` `--space-6` `--space-8` | 2 / 4 / 6 / 8 / 12 / 16 / 24 / 32 px | 全部 margin / padding / gap 只能取这 8 个值或 0 |
| UI-RADIUS-001 | `--radius-0` | 0 | 表格、单元格、单元格内控件、ActionBar、StatusBar、TopBar、Rail |
| UI-RADIUS-002 | `--radius-sm` | 2px | 徽标、Tooltip、键盘提示 |
| UI-RADIUS-003 | `--radius-md` | 4px | 按钮、输入框、下拉菜单、面板（Panel）、Toast、MessageBar |
| UI-RADIUS-004 | `--radius-lg` | 6px | Dialog、Drawer 不用圆角（贴边）；仅 Dialog 用 6px |
| UI-SHADOW-001 | `--shadow-none` | `none` | 面板、表格、按钮、输入框（一律无阴影） |
| UI-SHADOW-002 | `--shadow-popover` | `0 4px 12px rgba(15,23,42,0.12)` | 下拉菜单、DatePicker、Tooltip、Toast、全局搜索面板 |
| UI-SHADOW-003 | `--shadow-dialog` | `0 12px 32px rgba(15,23,42,0.20)` | Dialog、Drawer |
| UI-BORDER-001 | `--border-width` | 1px | 所有边框与分隔线 |
| UI-BORDER-002 | `--focus-width` | 2px | 焦点环、当前单元格描边 |
| UI-BORDER-003 | `--indicator-width` | 3px | 导航当前项指示条、MessageBar 左侧色条 |
| UI-Z-001 | `--z-sticky` `--z-shell` `--z-drawer` `--z-dialog` `--z-popover` `--z-toast` `--z-tooltip` | 10 / 20 / 200 / 300 / 350 / 400 / 500 | 只能用这 7 层 |
| UI-MOTION-001 | `--motion-fast` | `100ms linear` | 仅用于 hover 背景色、Drawer / Dialog / Toast 的出现（opacity）。其他一律无过渡 |

## 4. 尺寸（随密度变化，UI-SIZE-xxx）

默认密度 **Compact**（UI-DENSITY-001）。下表「C」= Compact，「F」= Comfortable。

| 编号 | Token | C | F | 用途 |
|---|---|---|---|---|
| UI-SIZE-001 | `--control-h` | 28px | 32px | Input、Select、ComboBox、DatePicker、Button、IconButton（方形）的高度 |
| UI-SIZE-002 | `--control-h-sm` | 24px | 28px | 表格内行操作按钮、Toolbar 内紧凑按钮、徽标所在行内控件 |
| UI-SIZE-003 | `--control-px` | 8px | 10px | Input / Select 左右内边距 |
| UI-SIZE-004 | `--button-px` | 12px | 14px | Button 左右内边距 |
| UI-SIZE-005 | `--row-h` | 28px | 34px | 所有表格数据行高（DataGrid 与 EditableDataGrid 相同） |
| UI-SIZE-006 | `--header-row-h` | 28px | 34px | 表头行高、合计行高 |
| UI-SIZE-007 | `--cell-px` | 8px | 10px | 单元格左右内边距 |
| UI-SIZE-008 | `--topbar-h` | 40px | 44px | TopBar 高度 |
| UI-SIZE-009 | `--page-header-h` | 40px | 44px | PageHeader 高度 |
| UI-SIZE-010 | `--toolbar-h` | 36px | 40px | Toolbar / FilterBar / Tabs 条高度 |
| UI-SIZE-011 | `--actionbar-h` | 44px | 48px | ActionBar 高度 |
| UI-SIZE-012 | `--statusbar-h` | 24px | 24px | StatusBar 高度 |
| UI-SIZE-013 | `--rail-w` | 176px | 192px | 左侧导航展开宽度 |
| UI-SIZE-014 | `--rail-w-collapsed` | 48px | 48px | 左侧导航折叠宽度 |
| UI-SIZE-015 | `--rail-item-h` | 28px | 32px | 导航项高度 |
| UI-SIZE-016 | `--page-pad` | 12px | 16px | Workspace 内容区四周内边距 |
| UI-SIZE-017 | `--section-gap` | 12px | 16px | 同一页面内面板 / 分区之间的间距 |
| UI-SIZE-018 | `--field-gap-x` | 12px | 16px | 表单字段水平间距 |
| UI-SIZE-019 | `--field-gap-y` | 8px | 12px | 表单字段垂直间距 |
| UI-SIZE-020 | `--label-gap` | 2px | 4px | 上置标签与控件的间距 |
| UI-SIZE-021 | `--panel-pad` | 12px | 16px | Panel 内边距 |
| UI-SIZE-022 | `--menu-item-h` | 28px | 32px | 下拉项、菜单项高度 |

不随密度变化的固定尺寸：

| 编号 | Token | 值 | 用途 |
|---|---|---|---|
| UI-SIZE-030 | `--icon-size` | 16px | 图标的默认尺寸（线宽 1.5px）；导航图标同为 16px |
| UI-SIZE-033 | `--icon-size-sm` | 14px | 表格行内、徽标和小按钮里的图标 |
| UI-SIZE-031 | `--row-num-w` | 36px | EditableDataGrid 行号列宽 |
| UI-SIZE-032 | `--row-action-w` | 32px | EditableDataGrid 行删除列宽 |
| UI-SIZE-033 | `--check-col-w` | 32px | 勾选列宽 |
| UI-SIZE-034 | `--checkbox-size` | 14px | Checkbox 方框边长 |
| UI-SIZE-035 | `--label-w` | 144px | 左置标签列宽（T-SETTINGS、Dialog 表单） |
| UI-SIZE-036 | `--side-panel-w` | 360px | T-MASTER 右侧编辑面板、T-ALLOC 左侧单据列表宽度 |
| UI-SIZE-037 | `--drawer-w` | 480px | Drawer 宽度 |
| UI-SIZE-038 | `--dialog-w-sm` / `-md` / `-lg` | 400 / 560 / 800 px | Dialog 宽度三档 |
| UI-SIZE-039 | `--totals-w` | 280px | TotalsPanel 宽度 |
| UI-SIZE-040 | `--menu-max-h` | 280px | 下拉菜单最大高度 |
| UI-SIZE-041 | `--form-max-w` | 720px | T-SETTINGS 表单最大宽度 |
| UI-SIZE-042 | `--app-min-w` / `--app-min-h` | 1024px / 600px | 应用最小可用视口（CSS px） |

固定字段宽度档（表单控件只能取这些宽度，页面文档按名称引用）：

| 编号 | Token | 值 | 典型字段 |
|---|---|---|---|
| UI-SIZE-050 | `--w-xs` | 64px | 币种、天数、人数 |
| UI-SIZE-051 | `--w-sm` | 96px | 年度、科目代码、汇率、工时 |
| UI-SIZE-052 | `--w-md` | 128px | 日期、金额、单据号 |
| UI-SIZE-053 | `--w-lg` | 200px | 账户、类型、短文本 |
| UI-SIZE-054 | `--w-xl` | 280px | 往来单位、名称 |
| UI-SIZE-055 | `--w-fill` | `flex: 1 1 0; min-width: 200px` | 摘要、备注、地址 |
| UI-SIZE-056 | `--doc-aside-w` | 320px（Compact）/ 344px（Comfortable） | 业务单据页右侧栏（T-DOC §4） |

## 5. 显示密度（UI-DENSITY-xxx）

| 编号 | 级别 | 规则 |
|---|---|---|
| UI-DENSITY-001 | MUST | 默认 Compact。用户选择保存在 `localStorage['citus.ui.density']`（值 `compact` / `comfortable`），启动时写到 `<html data-density>`。 |
| UI-DENSITY-002 | MUST | 切换入口只有一处：TopBar 用户菜单中的「显示密度」两项单选（见 UI-LAYOUT-021）。 |
| UI-DENSITY-003 | MUST | 两种密度只有 §4 表中的 Token 值不同；字号、颜色、圆角、布局结构、列宽、键盘行为完全相同。 |
| UI-DENSITY-004 | MUST | 视口高度 < 720px（CSS px）时强制 Compact，并禁用 Comfortable 选项（Tooltip：`ui.density.forcedCompact`）。 |

## 6. 图标（UI-ICON-xxx）

| 编号 | 级别 | 规则 |
|---|---|---|
| UI-ICON-001 | MUST | 图标统一使用 Lucide 图标集（`lucide-react`，按名称逐个 import）。MUST NOT 使用 emoji、图片或其他图标库作为界面图标（现有导航 emoji 全部替换）。 |
| UI-ICON-002 | MUST | 尺寸 `--icon-size`，表格行内用 `--icon-size-sm`，不用其他尺寸；`stroke-width: 1.5`，颜色 `currentColor`。 |
| UI-ICON-003 | MUST | 只有图标没有文字的按钮必须有 `aria-label` 和 Tooltip（C-TOOLTIP）。 |

图标名称表（唯一来源；未列出的图标 MUST NOT 使用）：

| 用途 | Lucide 名称 | | 用途 | Lucide 名称 |
|---|---|---|---|---|
| 首页 / 概览 | `LayoutDashboard` | | 新建 | `Plus` |
| 凭证 | `BookOpen` | | 保存 | `Save` |
| 销售发票 | `FileText` | | 过账 / 确认 | `Check` |
| 采购账单 | `Receipt` | | 删除 / 删除行 | `Trash2` |
| 客户 | `Users` | | 关闭 / 清除 | `X` |
| 供应商 | `Truck` | | 编辑 | `Pencil` |
| 银行 | `Landmark` | | 搜索 | `Search` |
| 对账 | `ListChecks` | | 下拉箭头 | `ChevronDown` |
| 工资 | `Banknote` | | 展开 / 折叠导航 | `PanelLeft` |
| 科目表 | `ListTree` | | 更多操作 | `MoreHorizontal` |
| 报表 | `BarChart3` | | 日历 | `Calendar` |
| 期间 | `CalendarRange` | | 打印（预留） | `Printer` |
| 成员 | `UserCog` | | 导出（预留） | `Download` |
| 账套设置 | `Building2` | | 附件（预留） | `Paperclip` |
| 系统管理 | `Settings` | | 冲销 / 撤销 | `Undo2` |
| 账套列表 | `Library` | | 作废（预留） | `Ban` |
| 成功 | `CheckCircle2` | | 警告 | `AlertTriangle` |
| 错误 | `XCircle` | | 信息 | `Info` |
| 加载 | `Loader2`（唯一允许旋转的图标，`1s linear infinite`） | | 退出登录 | `LogOut` |
| 用户菜单 | `CircleUser` | | 返回 | `ArrowLeft` |

## 7. 现有变量迁移表

`web/src/styles.css` 的旧变量在迁移期保留为别名，迁移完成后删除（TASK-090）：

| 旧 | 新 |
|---|---|
| `--bg` | `--color-bg` |
| `--card` | `--color-surface` |
| `--text` | `--color-text` |
| `--muted` | `--color-text-muted` |
| `--border` | `--color-border` |
| `--accent` / `--accent-hover` | `--color-primary` / `--color-primary-hover` |
| `--danger` | `--color-error` |
| `--ok` | `--color-success` |
| `--shadow` | `--shadow-none` |
