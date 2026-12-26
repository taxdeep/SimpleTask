# 组件 · Tabs / FilterBar

> 必读：[02-Design-Tokens.md](../02-Design-Tokens.md)、[03-Layout-System.md](../03-Layout-System.md) §5。

## C-TABS · Tabs

| 项 | 规范 |
|---|---|
| 1 ID | `C-TABS` |
| 2 用途 | 在同一页面内切换**互斥的内容分区**（发票 / 收款 / 单据列表；试算平衡 / 资产负债 / 损益 / 明细；工资单 / 员工 / 设置）。 |
| 3 禁止用途 | 不用于筛选同一列表（用 FilterBar 的 C-SELECT / C-SEGMENTED）；不嵌套（一页最多一层 Tabs）；不用于导航到其他路由。 |
| 4 尺寸 | Tabs 条高 `--toolbar-h`；每个 Tab 左右内边距 `--space-3`，Tab 之间无间距；文字 `--text-base`；选中下划线厚 2px，贴 Tabs 条下边框；可选计数徽标（`--text-xs`，圆角 `--radius-sm`，背景 `--n-100`，左间距 `--space-1`）。 |
| 5 结构 | `<div role="tablist">` → `<button role="tab" aria-selected aria-controls>`；内容区 `<div role="tabpanel">`。未选中的面板 **不卸载**：用 `hidden` 属性隐藏，以保留其中未提交的录入内容与滚动位置（UI-PERF-006）。 |
| 6 状态 | 未选：文字 `--color-text-secondary`；Hover：文字 `--color-text`、背景 `--color-hover`；选中：文字 `--color-primary`、字重 600、下划线 `--color-primary`；Disabled：`--color-text-disabled`；Focus：UI-STATE-008。 |
| 7 鼠标 | 点击切换。 |
| 8 键盘 | 整个 tablist 占一个 Tab 位（焦点在选中的 Tab）；`←` `→` 切到相邻 Tab 并立即激活（首尾循环）；`Home` / `End` 首 / 尾。页面级快捷键 `Alt+1`…`Alt+9` 直接切到第 N 个 Tab（UI-KEY-012）。调用方可通过 `onKeyDown` 追加键盘处理（见项 12）。 |
| 9 焦点 | 用快捷键 `Alt+N` 切换后，焦点移到新面板的「初始焦点」元素（页面文档指定）；用方向键切换时焦点留在 Tab 上。 |
| 10 校验 | 切换 Tab 不触发校验、不丢弃未保存内容、不弹确认（内容保留在隐藏面板中）。 |
| 11 Loading / Error | 无（面板内部各自处理）。 |
| 12 props | `tabs: Array<{ id: string; label: string; count?: number; disabled? }>`；`value`；`onChange`；`ariaLabel`；`onKeyDown?: (e: KeyboardEvent<HTMLButtonElement>) => void`（追加键盘处理）。 |
| 13 组合 | 位置固定在 PageHeader 之下（UI-LAYOUT-003）。当前 Tab 写入 URL 查询参数（UI-LAYOUT-043），用 `setSearchParams(..., { replace: true })`。 |
| 14 现有实现 | 替换 ReportsPage 的 pill 页签、PayrollPage 的 tabs。 |
| 15 验收 | ①方向键与 Alt+N 可切换；②切走再切回，未提交的录入仍在；③刷新后停留在同一 Tab；④选中字重变化不引起其他 Tab 位移（粗体占位同 C-SEGMENTED 验收 ③）。 |

## C-FILTERBAR · FilterBar

| 项 | 规范 |
|---|---|
| 1 ID | `C-FILTERBAR` |
| 2 用途 | 列表 / 报表上方的一行筛选条件：SearchBox + 若干 Select / DatePicker / Checkbox + 右侧结果计数与列表级操作。即 Toolbar 的标准内容。 |
| 3 禁止用途 | 不放提交类操作；不放超过 4 个筛选控件（超过说明需要重新设计，先记录到 14-Design-Decisions）。 |
| 4 尺寸 | 高 `--toolbar-h`；控件高 `--control-h`；控件间距 `--space-2`；左右内边距 `--page-pad`。筛选控件带内联标签时，标签在控件左侧，`--text-sm` `--color-text-secondary`，间距 `--space-1-5`。 |
| 5 结构 | `<div role="search">` → 左组（筛选控件，按页面文档顺序）→ 弹性空白 → 右组：计数文字（`ui.filter.count`：「{shown} / {total}」，未过滤时只显示「共 {total} 条」）→ 列表级按钮。 |
| 6 状态 | 有任一筛选条件生效时，在左组末尾显示 `link` 按钮「清除筛选」（`ui.filter.clear`）；无筛选时不占位（它在弹性空白之前，出现时不推动右组）。 |
| 7 鼠标 | 各控件自身行为。 |
| 8 键盘 | Tab 顺序 = 视觉顺序。`Ctrl+F` 聚焦 SearchBox（未实现，v0.42 仍是浏览器查找）。调用方可通过 `onKeyDown` 追加键盘处理（见项 12）。 |
| 9 焦点 | 无特殊。 |
| 10 校验 | 筛选即时生效（前端内存过滤）；需要请求后端的筛选（如报表年度、日期范围）在值变化且合法时立即请求，不设「查询」按钮；请求期间表格保留旧数据并显示 C-LOADING 的覆盖条形态（UI-CMP-LOADING-003）。 |
| 11 Loading / Error | 见 10；错误显示在 MessageBar。 |
| 12 props | `children`（左组控件）；`right?: ReactNode`；`shown?: number`；`total?: number`；`onClear?: () => void`（提供即表示当前有筛选生效）；`onKeyDown?: (e: KeyboardEvent<HTMLDivElement>) => void`（追加键盘处理）。 |
| 13 组合 | 放在 C-PAGE 的 `toolbar` 插槽。筛选状态中，文本搜索写入 `?q=`（保持现状），其他筛选是否写入 URL 由页面文档规定。 |
| 14 现有实现 | 现有 `.list-head` + ListFilter；ReportsPage 的年度 / 日期输入行。 |
| 15 验收 | ①计数正确；②清除筛选恢复全部；③筛选变化时表格不闪烁为空（保留旧数据直到新数据到达）。 |
