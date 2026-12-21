# 05 · Data Grid（只读表格与可编辑表格）

> 本文件是 C-DATAGRID 与 C-EDITGRID 的**唯一**规范。键盘行为矩阵（§B.5）是全系统最高优先级的交互规范，实现 MUST 逐格符合。
> 必读：[02-Design-Tokens.md](02-Design-Tokens.md)、[09-Accounting-Display.md](09-Accounting-Display.md)、[components/02-inputs.md](components/02-inputs.md)、[components/03-accounting-inputs.md](components/03-accounting-inputs.md)。

## §0 两种表格共用的外观（UI-GRID-001～019）

| 编号 | 级别 | 规则 | 验收 |
|---|---|---|---|
| UI-GRID-001 | MUST | 用 `<table>` + `<colgroup>` + `table-layout: fixed` 实现；容器 `<div class="grid-scroll">` 是唯一滚动元素（`overflow: auto`）。表格宽度 = max(容器宽, 各列最小宽度之和)。 | 数据变化时列宽不变。 |
| UI-GRID-002 | MUST | 数据行高 `--row-h`；表头行与合计行高 `--header-row-h`；单元格左右内边距 `--cell-px`，上下内边距 0，内容垂直居中、单行、不换行。 | Compact 下 1080p 屏幕一屏显示 ≥ 28 行数据（T-LIST）。 |
| UI-GRID-003 | MUST | 字体：单元格 `--text-base` + UI-FONT-002；表头 `--text-sm`、600、`--color-text-secondary`；合计行 600。 | — |
| UI-GRID-004 | MUST | 表头 `position: sticky; top: 0`；合计行（`<tfoot>`）`position: sticky; bottom: 0`；两者 `z-index: --z-sticky`，背景不透明。 | 滚动到任何位置表头与合计行都可见。 |
| UI-GRID-005 | MUST | 线条：行与行之间 1px `--color-border`（`border-bottom`）；表头下边 1px `--color-border-strong`；合计行上边 1px `--color-border-strong`。C-DATAGRID **无**竖线；C-EDITGRID **有**竖线（列与列之间 1px `--color-border`）。表格外框由所在 C-PANEL 提供。 | — |
| UI-GRID-006 | MUST | 背景：表头、合计行 `--color-surface-alt`；数据行 `--color-surface`；**不使用斑马纹**。行 / 单元格状态色见 UI-STATE-xxx 及其优先级。 | — |
| UI-GRID-007 | MUST | 对齐由列类型决定：文本、日期、代码、徽标 **左对齐**；金额、数量、汇率、整数、百分比 **右对齐**；勾选框、行号、行操作 **居中**。表头与其列同向对齐。MUST NOT 逐页覆盖。 | — |
| UI-GRID-008 | MUST | 列宽：每列在页面文档中有固定的 `width`（px）；每个表格**恰好一列**标记为 `flex`（吸收剩余宽度，带 `minWidth`）。本期不提供用户调整列宽、列排序拖拽、列显示 / 隐藏。 | — |
| UI-GRID-009 | MUST | 金额类列的自适应加宽：数据加载后，若该列任一格式化后的值的文本宽度 + 2×`--cell-px` 超过列 `width`，则把该列宽度设为所需宽度（用 `canvas.measureText` 按 UI-FONT-001 13px 量取，向上取整）。每次数据集变化只算一次，MUST NOT 在滚动 / 编辑按键时重算。金额 MUST NOT 被截断或省略（UI-ACC-030）。 | 输入 9,999,999,999,999.99 完整可见。 |
| UI-GRID-010 | MUST | 文本列溢出：省略号 + C-TOOLTIP 显示全文（仅在实际溢出时）。 | — |
| UI-GRID-011 | MUST | 横向溢出时出现横向滚动条；行号列 / 勾选列 `sticky left`，行操作列 `sticky right`；C-DATAGRID 的第一数据列也 `sticky left`。固定列与滚动区交界处画 1px `--color-border-strong`。 | 1024px 宽下宽表可横向滚动且关键列不动。 |
| UI-GRID-012 | MUST | 加载、空、错误状态由表格自身按 [components/07-feedback.md](components/07-feedback.md) 渲染：`loading` 首次 → `skeleton-table`；重新加载 → `bar`；`error` → C-ERROR；无行 → C-EMPTY。这些状态下表头始终保留。 | — |
| UI-GRID-013 | MUST | 空值显示遵守 UI-ACC-003（文本空 = 空白；金额 null = 空白或「—」，按列规则）。 | — |
| UI-GRID-014 | MUST | 表格语义：C-DATAGRID 用 `role="grid"`（可键盘移动行）；`aria-rowcount`、`aria-colcount`；排序列 `aria-sort`。C-EDITGRID 用 `role="grid"`，当前单元格 `aria-selected`，只读格 `aria-readonly`，错误格 `aria-invalid` + `aria-describedby`。 | — |

---

## §A · C-DATAGRID（只读表格）

| 项 | 规范 |
|---|---|
| 1 ID | `C-DATAGRID` |
| 2 用途 | 展示记录列表与报表：单据列表、主数据列表、报表、历史记录、对账勾选列表、核销列表。 |
| 3 禁止用途 | 单元格内自由文本 / 金额编辑（用 C-EDITGRID）。允许的「行内可操作」仅限：勾选框、`link` 按钮、行操作 IconButton、以及页面文档明确声明的**单一**行内控件（如成员角色 C-SELECT、核销金额 C-MONEY —— 见各页文档）。 |
| 4 尺寸 | §0。 |
| 5 结构 | Panel(`padding="none"`, `fill`) → `.grid-scroll` → `<table role="grid">` → `<thead>` / `<tbody>` / 可选 `<tfoot>`。 |
| 6 状态 | 行：Default / Hover（UI-STATE-004）/ Current（UI-STATE-005，键盘或点击设定，同时只有一行）/ Selected（勾选，多行；背景同 UI-STATE-005）/ Muted（停用、作废记录：文字 `--color-text-muted`）。表格：loading / reloading / empty / filtered-empty / error。 |
| 7 鼠标 | 单击行：设为 Current 行并触发 `onRowSelect`。双击行：触发 `onRowActivate`（若定义）。点击表头（`sortable` 列）：升序 → 降序 → 恢复默认排序，表头显示 12px 箭头（`ChevronDown` 旋转）。点击勾选列任意位置：切换该行勾选（不改变 Current 行以外的状态）。点击 `link` / IconButton：执行其动作且**不**触发行的 select / activate。 |
| 8 键盘 | 表格整体占一个 Tab 位（焦点在 Current 行；无 Current 行时进入即设第一行）。`↑` `↓`：移动 Current 行（触发 `onRowSelect`）；`PageUp` / `PageDown`：移动一屏；`Home` / `End`（或 `Ctrl+Home` / `Ctrl+End`）：首 / 末行；`Enter`：`onRowActivate`；`Space`：有勾选列时切换 Current 行勾选；`Ctrl+A`：有勾选列且允许全选时全选；`←` `→`：横向滚动 40px；行内有可操作控件时，`Tab` 依次进入 Current 行内的控件，再 `Tab` 离开表格；`Esc`：从行内控件回到行。 |
| 9 焦点 | DOM 焦点在 Current 行的 `<tr tabindex="0">`（roving tabindex）；焦点环画在整行（`outline-offset: -2px`）。数据重新加载后，若原 Current 行（按 `rowKey`）仍存在则保持，否则落到原位置序号的行；滚动位置保持。 |
| 10 校验 | 无。 |
| 11 Loading / Error | UI-GRID-012。 |
| 12 props | `columns: DataGridColumn<T>[]`；`rows: T[]`；`rowKey: (row) => string`；`loading?` `reloading?` `error?` `onRetry?`；`empty: { title; description?; action? }`；`filtered?: boolean` + `onClearFilter?`；`currentKey?` `onRowSelect?` `onRowActivate?`；`selection?: { selectedKeys: Set<string>; onChange; selectAll?: boolean }`；`footer?: (col) => ReactNode \| null`；`rowMuted?: (row) => boolean`；`defaultSort?: { columnId; dir }`；`highlight?: string`（把匹配文字用 `Highlight` 标出）；`groupLevel?: (row) => 0 \| 1 \| 2`（报表缩进：每级首列左内边距增加 `--space-4`）；`rowKind?: (row) => 'data' \| 'subtotal' \| 'total' \| 'heading'`（报表行型，样式见 UI-ACC-020）。 |
| 列定义 | `DataGridColumn<T>`：`id`；`header: string`；`headerTooltip?`；`type: 'text' \| 'code' \| 'date' \| 'money' \| 'qty' \| 'int' \| 'badge' \| 'link' \| 'check' \| 'actions' \| 'custom'`；`width: number`；`flex?: boolean`；`minWidth?`；`sortable?: boolean`；`sortValue?: (row) => string \| bigint`（`money` 列默认按 `toUnits` 排序，`date` / `text` 按字符串）；`render: (row) => ReactNode`（返回已按 09 格式化的内容）；`negativeRed?: boolean`（UI-ACC-004）。 |
| 13 组合 | 放在 `Panel padding="none" fill`。超过 200 行时 MUST 启用窗口化渲染（只渲染可视区上下各多 10 行，行高固定因此用简单的 `scrollTop / rowH` 计算，不引入库）。 |
| 14 现有实现 | 替换各页手写的 `<table className="report">` / `.data-table`。 |
| 15 验收 | ①1000 行滚动流畅（见 UI-PERF-003）；②表头 / 合计行固定；③键盘 ↑↓ Enter 可用；④重新加载后 Current 行与滚动位置保持；⑤排序三态循环；⑥金额列右对齐且不截断。 |

DataGrid 行操作列规则：

| 编号 | 级别 | 规则 |
|---|---|---|
| UI-GRID-020 | MUST | 行操作列在最右，宽度 = 按钮数 × `--control-h-sm` + 间距 + 2×`--cell-px`；≤ 2 个操作用 C-ICONBUTTON（`size="sm"`）或 `link` 按钮直接显示；> 2 个时显示 1 个最常用操作 + `MoreHorizontal` 菜单。 |
| UI-GRID-021 | MUST | 行操作按钮始终渲染并可见（不做「悬停才出现」，避免键盘用户找不到）。对某行不可用的操作：若因**状态**不可用 → Disabled + `disabledReason`；若该类记录永远不适用 → 该行留空。 |

---

## §B · C-EDITGRID（可编辑表格）

| 项 | 规范 |
|---|---|
| 1 ID | `C-EDITGRID` |
| 2 用途 | 单据与凭证明细行的批量键盘录入：凭证分录、发票 / 账单明细、银行交易批量录入。 |
| 3 禁止用途 | 只读数据展示（C-DATAGRID）；每行只有一个可改字段的列表（用 C-DATAGRID + 行内控件）。 |
| 4 尺寸 | §0，另有固定列：行号列 `--row-num-w`（最左）、行操作列 `--row-action-w`（最右）。 |
| 5 结构 | `.grid-scroll` → `<table role="grid">`：`<thead>`（行号列表头为空）→ `<tbody>`（数据行 + **恒有一行尾部空行**）→ 可选 `<tfoot>` 合计行。 |
| 6～11 | 见 §B.1～§B.8。 |
| 12 props | 见 §B.9。 |
| 13 组合 | 只作为 C-DOCLAYOUT 的 `grid`。一个页面同一时刻最多一个可见的 C-EDITGRID。 |
| 14 现有实现 | 替换 `components/LineGrid.tsx`。**保留的行为**：Enter 跳到下一行第一个可编辑格；Tab / Shift+Tab 逐格移动；↑ ↓ 同列移动；多格 TSV 粘贴并自动加行；拖拽填充柄向下填充（可拖出末行以加行）；行号列；合计行。**改变的行为**（均记录于 14-Design-Decisions）：区分导航 / 编辑两种状态；非活动单元格渲染为文本而非 `<input>`；Tab 在最后一格不再被困住；新增尾部空行、插入行、区域选择、复制、撤销、错误导航。 |
| 15 验收 | §B.10。 |

### §B.1 模型与术语

| 编号 | 级别 | 规则 |
|---|---|---|
| UI-GRID-040 | MUST | **活动单元格**：表格内同一时刻恰有 0 或 1 个。焦点在表格内时恰有 1 个。 |
| UI-GRID-041 | MUST | 活动单元格有三种**状态**：`NAV`（导航：选中但未改动）、`QUICK`（快速编辑：由直接键入触发，原内容被替换）、`FULL`（完整编辑：由 `F2` 或双击触发，光标在文本内可移动）。`QUICK` 与 `FULL` 合称「编辑状态」。 |
| UI-GRID-042 | MUST | **实现要求**：活动单元格若可编辑，则**始终挂载其编辑器 `<input>` 并持有 DOM 焦点**；`NAV` 状态下编辑器内容全选、`caret-color: transparent`。这样直接键入（包括中文输入法的组字）自然替换内容并进入 `QUICK`。非活动单元格只渲染格式化后的文本（不挂载 `<input>`）。活动单元格若只读，则 DOM 焦点在 `<td tabindex="0">` 上。 |
| UI-GRID-043 | MUST | **提交（commit）**：把编辑器文本交给该列类型的解析器（§B.6）。合法 → 写入行数据（`onRowsChange`）并记入撤销栈；不合法 → 文本作为该格的**草稿**保留并标记 Invalid（§B.7），行数据中该字段保持旧值。**取消（cancel）**：丢弃编辑器文本，恢复进入编辑前的显示。 |
| UI-GRID-044 | MUST | **空行**：页面提供 `isBlankRow(row)`。**尾部空行不变式**：任何数据变更后，若最后一行不是空行，表格立即调用 `createRow()` 追加一行空行；若删除后行数为 0，追加一行空行。尾部空行：行号显示为 `*`，不显示删除按钮，不参与校验、合计与提交。页面在提交时 MUST 用 `rows.filter(r => !isBlankRow(r))`（中间的空行同样被忽略）。 |
| UI-GRID-045 | MUST | **可编辑性**逐格判定：`column.set` 存在且 `column.editable?.(row) !== false` 且表格 `readOnly !== true`。不可编辑的格称「只读格」，其中 `column.calculated === true` 的称「计算格」。背景见 UI-STATE-001/002/003。 |
| UI-GRID-046 | MUST | 「下一个可编辑格」按行主序（先左到右，再下一行）跳过所有只读格。 |
| UI-GRID-047 | MUST | 输入法：`event.isComposing === true`（或 `keyCode === 229`）期间，表格 MUST 忽略所有按键处理（尤其是 Enter 用于确认候选词时不得提交单元格）。 |
| UI-GRID-048 | MUST NOT | 不支持：行拖拽排序、列排序、单元格合并、多行文本单元格、公式输入。 |

### §B.2 鼠标交互

| 编号 | 动作 | 结果 |
|---|---|---|
| UI-GRID-050 | 单击某格 | 先提交当前活动格（若在编辑状态）；该格成为活动格，状态 `NAV`；清除区域选择。 |
| UI-GRID-051 | 单击**已是活动格**的可编辑格，或双击任一可编辑格 | 进入 `FULL`，光标落在点击位置。 |
| UI-GRID-052 | 单击选择器格（账户 / 税码 / 币种 / 下拉）右侧的 `ChevronDown`（仅活动格显示） | 进入 `FULL` 并打开菜单显示全部选项。 |
| UI-GRID-053 | 在某格按下并拖到另一格；或 `Shift`+单击 | 选中矩形区域（UI-STATE-007）；活动格为起点。 |
| UI-GRID-054 | 单击行号 | 选中整行（该行所有格成为区域）；活动格 = 该行第一个可编辑格。`Shift`+单击行号扩展为多行。 |
| UI-GRID-055 | 右键单击任一格或行号 | 若该行不在已选行内，先按 UI-GRID-054 选中该行；然后打开行菜单（C-MENU）：`在上方插入行`（`Ctrl+Insert`）、`在下方插入行`、`删除行`（`Ctrl+Delete`，危险项）、分隔线、`清空内容`（`Delete`）。尾部空行上「删除行」Disabled。 |
| UI-GRID-056 | 拖动活动格右下角的填充柄（6×6px，`--color-primary`，仅 `NAV` 状态的可编辑格显示）向下 | 沿用现有行为：松开时把起始格的值写入同列第 `start+1…end` 行；可拖出末行以追加行；拖动中用 UI-STATE-007 预览范围。目标行中该列为只读的格跳过。整体作为一步撤销。 |
| UI-GRID-057 | 单击行操作列的删除按钮（`Trash2`，`danger-ghost`，`size="sm"`，`tabIndex=-1`） | 删除该行（无确认，可用撤销恢复）；活动格移到下一行同列（没有下一行则上一行）。 |
| UI-GRID-058 | 单击表格外任意位置 | 提交当前活动格；活动格清除（下次 Tab 进入时见 UI-GRID-061）；区域选择清除。 |
| UI-GRID-059 | 鼠标滚轮 | 只滚动表格，MUST NOT 改变任何单元格的值。 |

删除按钮可见性：每行都渲染（占位恒定），默认 `opacity: 0`，在行 Hover 或该行含活动格时 `opacity: 1`。尾部空行不渲染。

### §B.3 焦点进出

| 编号 | 级别 | 规则 |
|---|---|---|
| UI-GRID-060 | MUST | 表格内只有活动格在 Tab 序列中；行号、删除按钮、填充柄、表头都 `tabIndex=-1`。 |
| UI-GRID-061 | MUST | `Tab` 从表格之前的控件进入：活动格 = 第 1 行第 1 个可编辑格（若表格之前有过活动格且该格仍存在，则回到它）。`Shift+Tab` 从表格之后进入：活动格 = 尾部空行的第 1 个可编辑格。 |
| UI-GRID-062 | MUST | 离开表格的方式：①在**尾部空行**的最后一个可编辑格按 `Tab` → 焦点到表格之后的第一个可聚焦元素；②在第 1 行第 1 个可编辑格按 `Shift+Tab` → 表格之前的最后一个可聚焦元素；③在尾部空行（且仍为空行）按 `Enter` → 焦点到 ActionBar 主按钮（「空行上回车 = 结束录入」）；④`F6` / `Shift+F6`（UI-KEY-013）；⑤`Ctrl+Enter` 直接执行主操作（UI-KEY-010），焦点不动。表格 MUST NOT 以任何方式困住焦点。 |
| UI-GRID-063 | MUST | 活动格移动到可视区外时，表格滚动使其完整可见（`scrollIntoView({ block: 'nearest', inline: 'nearest' })`，无动画），且不被 sticky 的表头 / 合计行 / 固定列遮挡（滚动容器设置 `scroll-padding`）。 |

### §B.4 行操作与撤销

| 编号 | 级别 | 规则 |
|---|---|---|
| UI-GRID-070 | MUST | 插入行：`Ctrl+Insert` 在活动行**上方**插入 `createRow()`，活动格移到新行第一个可编辑格。选中多行时插入相同数量的行。 |
| UI-GRID-071 | MUST | 删除行：`Ctrl+Delete` 删除活动行或所有选中行（尾部空行除外）。无确认。删除后活动格落在原位置的下一行同列。 |
| UI-GRID-072 | MUST | 清空：`NAV` 状态下 `Delete` 或 `Backspace` 清空活动格 / 选中区域内所有可编辑格（值置 `''`，经列的 `set`）。`Backspace` 清空后进入 `QUICK`（空内容），`Delete` 保持 `NAV`。 |
| UI-GRID-073 | MUST | 向下填充：`Ctrl+D` —— 选中区域为多行时，把区域第一行各列的值填入区域内其余行；只有单格时，把**上一行同列**的值复制到活动格。 |
| UI-GRID-074 | MUST | 撤销 / 重做：`NAV` 状态下 `Ctrl+Z` / `Ctrl+Y`（及 `Ctrl+Shift+Z`）。撤销单位 = 一次提交、一次粘贴、一次填充、一次插入 / 删除行、一次清空。栈深 100，存整表行快照（含草稿）。编辑状态下 `Ctrl+Z` 是输入框原生撤销。页面提交成功并重置表格后栈清空。撤销后活动格移到被恢复的格。 |
| UI-GRID-075 | MUST | 复制：`Ctrl+C` 把活动格 / 选中区域写入剪贴板为 TSV（`\t` 分列、`\n` 分行）。取值为各列 `get(row)` 的**原始值**（金额无千分位；选择器列为其值，如科目代码），以便粘回本表或 Excel。剪切 `Ctrl+X` = 复制 + UI-GRID-072 清空。 |
| UI-GRID-076 | MUST | 粘贴：`Ctrl+V`。解析剪贴板文本：`\r\n` / `\r` → `\n`，去掉末尾一个空行，按 `\t` 分列。①单个值且存在多格选区 → 填满选区内所有可编辑格；②否则以活动格为左上角，按**可见列顺序**逐列对应；落在只读列上的值被丢弃（不移位）；超出最右列的值丢弃；行数不足时追加 `createRow()`。每个值经该列解析器（§B.6）：合法写入，不合法成为草稿并标 Invalid（整次粘贴不因个别错误而中止）。粘贴完成后：选区 = 被粘贴的矩形，活动格不变，整体为一步撤销；若存在 Invalid，ActionBar 错误摘要更新。编辑状态（`QUICK` / `FULL`）下粘贴**单个值**时交给输入框原生处理；粘贴多格内容时先取消当前编辑再按上述规则处理。 |
| UI-GRID-077 | MUST | 一次粘贴 / 填充最多处理 2000 行；超过时不执行，MessageBar 显示 `ui.grid.pasteTooLarge`。 |

### §B.5 键盘行为矩阵（UI-GRID-080～099）

列含义 —— **NAV**：导航状态；**QUICK**：快速编辑；**FULL**：完整编辑；**MENU**：活动格的下拉菜单 / 日历面板处于打开状态（此时该格必为编辑状态）。
「提交」= UI-GRID-043 的 commit。「→下一格」= UI-GRID-046。标「同左」表示与左侧一列相同。标「—」表示不处理（浏览器默认或无效果）。

| 编号 | 按键 | NAV | QUICK | FULL | MENU |
|---|---|---|---|---|---|
| UI-GRID-080 | 可打印字符 | 进入 QUICK，内容被该字符替换；选择器格同时打开菜单并过滤；勾选格：见 `Space` | 输入 | 输入 | 输入并过滤菜单 |
| UI-GRID-081 | `F2` | 进入 FULL，光标在文本末尾 | 切到 FULL（方向键改为移动光标） | 切到 QUICK | — |
| UI-GRID-082 | `Enter` | 移到**下一行第一个可编辑格**（NAV）。在尾部空行上：UI-GRID-062③ | 提交，然后同 NAV | 同 QUICK | 选中高亮项并提交；**活动格不移动**，回到 NAV（再按一次 Enter 才换行 —— 保持现有行为） |
| UI-GRID-083 | `Shift+Enter` | 移到**上一行第一个可编辑格**；第 1 行时不动 | 提交，然后同 NAV | 同 QUICK | 同 `Enter`（MENU 列） |
| UI-GRID-084 | `Tab` | →下一格（NAV）。行末 → 下一行第一格。尾部空行最后一格：UI-GRID-062① | 提交，然后同 NAV | 同 QUICK | 若已键入则选中高亮项；提交；→下一格 |
| UI-GRID-085 | `Shift+Tab` | →上一个可编辑格。第 1 行第 1 格：UI-GRID-062② | 提交，然后同 NAV | 同 QUICK | 关闭菜单，取消本次编辑，→上一格 |
| UI-GRID-086 | `↓` | 同列下一行（任何格，含只读格）；末行时不动 | 提交，然后同 NAV | 同 QUICK | 高亮下一项 |
| UI-GRID-087 | `↑` | 同列上一行；首行时不动 | 提交，然后同 NAV | 同 QUICK | 高亮上一项 |
| UI-GRID-088 | `→` | 同行右侧一格（含只读格）；行末不动（不换行） | 提交，然后同 NAV | 光标右移；不离开单元格 | 光标右移（文本内） |
| UI-GRID-089 | `←` | 同行左侧一格；行首不动 | 提交，然后同 NAV | 光标左移；不离开单元格 | 光标左移 |
| UI-GRID-090 | `Shift+方向键` | 扩展 / 收缩选区（活动格为锚点） | 提交，回 NAV，然后扩展选区 | 文本内选择 | — |
| UI-GRID-091 | `Home` / `End` | 本行第一个 / 最后一个可编辑格 | 光标到文本首 / 尾（转为 FULL） | 光标到文本首 / 尾 | 高亮首 / 末项 |
| UI-GRID-092 | `Ctrl+Home` / `Ctrl+End` | 第 1 行第 1 个可编辑格 / 尾部空行第 1 个可编辑格 | 提交，然后同 NAV | 同 QUICK | — |
| UI-GRID-093 | `PageDown` / `PageUp` | 同列向下 / 上移动一屏（可视行数 − 1） | 提交，然后同 NAV | 同 QUICK | 高亮移动 8 项 |
| UI-GRID-094 | `Ctrl+↑` `Ctrl+↓` `Ctrl+←` `Ctrl+→` | 移到该方向的边缘格 | 提交，然后同 NAV | `Ctrl+←/→` 按词移动光标；`Ctrl+↑/↓` 同 QUICK | — |
| UI-GRID-095 | `Esc` | 有多格选区：收为单格。无选区：不处理（**不离开表格、不关闭页面**） | 取消，回 NAV | 取消，回 NAV | 关闭菜单并取消本次编辑，回 NAV（恢复原值） |
| UI-GRID-096 | `Delete` | UI-GRID-072 清空，保持 NAV | 删除光标后字符 | 同 QUICK | 同 QUICK |
| UI-GRID-097 | `Backspace` | UI-GRID-072 清空并进入 QUICK | 删除光标前字符 | 同 QUICK | 同 QUICK，并重新过滤 |
| UI-GRID-098 | `Alt+↓` 或 `F4` | 选择器 / 日期格：进入 FULL 并打开菜单（显示全部选项 / 日历）；其他格：— | 打开菜单 | 打开菜单 | 关闭菜单（保持编辑状态） |
| UI-GRID-099 | `Space` | 勾选格：切换；选择器格：进入 FULL 并打开菜单；其他：按可打印字符处理 | 输入空格 | 输入空格 | 输入空格 |

功能键（各状态相同，编辑状态下先提交再执行）：

| 编号 | 按键 | 行为 |
|---|---|---|
| UI-GRID-100 | `Ctrl+Insert` | 插入行（UI-GRID-070） |
| UI-GRID-101 | `Ctrl+Delete` | 删除行（UI-GRID-071） |
| UI-GRID-102 | `Ctrl+D` | 向下填充（UI-GRID-073）；MUST `preventDefault`（浏览器默认是加书签） |
| UI-GRID-103 | `Ctrl+C` / `Ctrl+X` / `Ctrl+V` | UI-GRID-075 / 076。QUICK / FULL 状态下且未涉及多格时为输入框原生行为 |
| UI-GRID-104 | `Ctrl+Z` / `Ctrl+Y` / `Ctrl+Shift+Z` | UI-GRID-074 |
| UI-GRID-105 | `Ctrl+A` | NAV：选中全部单元格；FULL / QUICK：全选文本 |
| UI-GRID-106 | `F8` / `Shift+F8` | 提交当前格，活动格跳到下一个 / 上一个 Invalid 格（行主序，循环）；没有错误时不动 |
| UI-GRID-107 | `Ctrl+Enter` | 提交当前格，执行页面主操作（UI-KEY-010） |
| UI-GRID-108 | `F6` / `Shift+F6` | 提交当前格，焦点移到下一个 / 上一个区域（UI-KEY-013） |
| UI-GRID-109 | `Ctrl+S` | 提交当前格，执行页面的保存动作（若页面定义了，UI-KEY-010） |

特殊位置（**最后一格 / 最后一行**）汇总：

| 编号 | 位置 | 按键 | 行为 |
|---|---|---|---|
| UI-GRID-110 | 某数据行的最后一个可编辑格 | `Tab` | 提交 → 下一行第一个可编辑格（因不变式 UI-GRID-044，数据行之后必有一行） |
| UI-GRID-111 | 最后一个**数据行**（非空行）任意格 | `Enter` | 提交 → 尾部空行第一个可编辑格 |
| UI-GRID-112 | 尾部空行，编辑后使其不再为空 | 任意提交键 | 提交后表格自动追加新的尾部空行，然后按该键的常规规则移动 |
| UI-GRID-113 | 尾部空行（仍为空）最后一个可编辑格 | `Tab` | 离开表格到其后的第一个可聚焦元素 |
| UI-GRID-114 | 尾部空行（仍为空）任意格 | `Enter` | 焦点到 ActionBar 主按钮 |
| UI-GRID-115 | 尾部空行任意格 | `↓` | 不动 |
| UI-GRID-116 | 第 1 行第 1 个可编辑格 | `Shift+Tab` | 离开表格到其前的最后一个可聚焦元素 |
| UI-GRID-117 | 行末格 / 行首格 | `→` / `←`（NAV） | 不动，不换行 |

校验错误时（**活动格的草稿不合法**）：

| 编号 | 级别 | 规则 |
|---|---|---|
| UI-GRID-120 | MUST | 提交不合法的输入**不阻止**任何移动键：`Tab` / `Enter` / 方向键照常移动，离开的格保留草稿文本并标 Invalid。MUST NOT 弹出对话框，MUST NOT 把焦点拉回，MUST NOT 清空用户输入。 |
| UI-GRID-121 | MUST | 活动格为 Invalid 时：格下方（空间不足则上方）显示 `tone="error"` 的 C-TOOLTIP 文案；`aria-describedby` 指向它。离开后 Tooltip 消失，格保持 Invalid 外观，鼠标悬停再显示。 |
| UI-GRID-122 | MUST | 对 Invalid 格按 `Esc`（编辑状态）恢复为进入本次编辑前的显示（若之前已是草稿，则仍是那个草稿）；在 NAV 状态对 Invalid 格按 `Delete` 清除草稿与错误，值置空。 |
| UI-GRID-123 | MUST | 再次进入 Invalid 格编辑时，编辑器内容 = 草稿文本（不是旧的合法值）。 |

### §B.6 列类型与单元格编辑器

所有编辑器在单元格内的共同外观：无边框、无圆角、背景透明、高度 = 行高、内边距 = `--cell-px`、字体同单元格（编辑前后文字位置 MUST 不发生 1px 位移）。活动格描边见 UI-STATE-006。

| `type` | 显示（非活动 / NAV） | 编辑器 | 解析与校验（提交时） | 对齐 | 粘贴匹配 |
|---|---|---|---|---|---|
| `text` | 原文，溢出省略 | 纯文本输入 | 去首尾空白；超过 `maxLength` → Invalid `ui.grid.tooLong` | 左 | 原文 |
| `money` | UI-ACC-001；空 = 空白 | C-MONEY 逻辑（`inGrid`） | 同 C-MONEY 项 10；`zeroAsEmpty` 时 0 → `''` | 右 | 同 C-MONEY 解析 |
| `qty` | 最少 0 位、最多 4 位小数，千分位；空 = 空白 | C-MONEY 逻辑，`minDecimals=0 maxDecimals=4` | 同上；默认不允许负数 | 右 | 同上 |
| `int` | 整数 | C-INPUT `int` | 非整数 → Invalid `ui.grid.intOnly` | 右 | 同左 |
| `rate` | C-RATE 显示规则 | C-RATE 逻辑 | 同 C-RATE 项 10 | 右 | 同左 |
| `date` | `YYYY-MM-DD` | C-DATEPICKER 逻辑（`inGrid`：图标仅活动格显示） | 同 C-DATEPICKER 项 10 | 左 | 同左 |
| `account` | 选项 label（`代码 · 名称`）；值不在选项中时显示原值 | C-ACCOUNT（`inGrid` → `arrowOpens=false`） | 文本必须对应一个选项，否则 Invalid `ui.grid.noSuchAccount` | 左 | 依次尝试：等于某选项 `value`（不分大小写）→ 等于 label → 等于名称部分；都不中 → Invalid 草稿 |
| `tax` | 选项 label；空 = 空白 | C-TAX | 空合法；非空须对应选项，否则 Invalid `ui.grid.noSuchTax` | 左 | 同 `account` |
| `party` | 名称 | C-CUSTOMER / C-VENDOR | 同 `tax`（文案 `ui.grid.noSuchParty`） | 左 | 等于名称（不分大小写）且唯一 → 选中；否则 Invalid |
| `currency` | 代码 | C-CURRENCY | 同 C-CURRENCY 项 10 | 左 | `normCurrency()` 后校验 |
| `select` | 选项 label | C-SELECT（`inGrid`） | 须为选项之一 | 左 | 等于 `value` 或 label |
| `checkbox` | C-CHECKBOX（居中） | 无编辑状态，`Space` / 点击直接切换 | — | 中 | `1/true/yes/y/是` → 勾选；`0/false/no/n/否/空` → 不勾选 |
| `readonly` | 列的 `get()` 结果（页面负责格式化） | 无 | — | 列定义 `align` | 丢弃 |

| 编号 | 级别 | 规则 |
|---|---|---|
| UI-GRID-130 | MUST | 选择器类编辑器（`account` `tax` `party` `currency` `select`）在表格内：菜单关闭时 `↑` `↓` `Enter` `Esc` 交给表格（按矩阵处理）；只有 `Alt+↓` / `F4` / 键入 / 点击箭头会打开菜单。菜单打开时按键按 MENU 列处理。 |
| UI-GRID-131 | MUST | 选择器格在 QUICK 状态下键入后，若输入文本恰好等于某选项 `value`（不分大小写），按 `Tab` / `Enter` 提交时直接选中该项（支持「敲科目代码 + Tab」的盲打录入）。否则提交时取菜单高亮项；菜单无任何匹配 → Invalid 草稿。 |
| UI-GRID-132 | MUST | 选项数据引用 MUST 稳定（页面用 `useMemo`），所有行共用同一数组；表格 MUST NOT 为每一行各自构造选项。 |
| UI-GRID-133 | MUST | `checkbox` 列的格即使「可编辑」也没有 QUICK / FULL 状态。 |

### §B.7 校验与错误显示

| 编号 | 级别 | 规则 |
|---|---|---|
| UI-GRID-140 | MUST | 两层校验：**格式校验**在单元格提交时即时进行（§B.6）；**业务校验**（必填、行间关系如「借贷只能填一边」、合计关系）在页面执行主操作时由页面调用 `gridRef.validate()` 触发，它对每个非空行执行各列的 `validate(row, rowIndex, rows)` 与表级 `validateRow(row)`，把返回的错误文案挂到对应格。 |
| UI-GRID-141 | MUST | `validate()` 执行过一次之后，表格进入「已校验」状态：此后每次提交单元格都对所在行重新执行业务校验（错误随修正即时消失）。表格重置（提交成功）后回到「未校验」状态。MUST NOT 在用户第一次提交之前就把必填空格标红。 |
| UI-GRID-142 | MUST | Invalid 格外观 UI-STATE-010；含 Invalid 格的行，其行号格文字变为 `--color-error` 并在行号左侧画 `--indicator-width` 的 `--color-error-solid` 竖条。 |
| UI-GRID-143 | MUST | 表格通过 `onErrorCountChange(n)` 报告 Invalid 格总数（格式 + 业务）；页面把它交给 ActionBar 显示 `ui.grid.errorSummary`（「{n} 处错误 · 按 F8 定位」）。 |
| UI-GRID-144 | MUST | 页面执行主操作时若 `validate()` 返回错误数 > 0：不发请求；活动格移到第一个 Invalid 格（NAV 状态）并滚动到可见；ActionBar 显示错误摘要。不属于任何格的错误（如「借贷不平衡」「至少需要一行」）显示在 MessageBar，并让活动格留在原处。 |
| UI-GRID-145 | MUST | 后端返回的错误若能定位到行（现有 API 不返回行号，因此本期一律不能定位）→ 一律显示在 MessageBar，表格内容原样保留供修改。 |

### §B.8 合计行、行号、加载

| 编号 | 级别 | 规则 |
|---|---|---|
| UI-GRID-150 | MUST | 合计行（`<tfoot>`）由各列 `footer(rows)` 提供内容，`rows` 为非空行。金额合计 MUST 用 `sumUnits(rows.map(r => toUnits(...)))` + `fmtUnits`，MUST NOT 用浮点。合计行第一数据列显示标签（`t('doc.total')` 或页面指定），字重 600。合计随每次提交即时更新（编辑状态中尚未提交的文本不计入）。 |
| UI-GRID-151 | MUST | 行号从 1 连续编号（空行也占号）；`--text-xs`、`--color-text-muted`、居中；背景 `--color-surface-alt`；尾部空行显示 `*`。 |
| UI-GRID-152 | MUST | `busy`（页面提交中）：表格 `readOnly`，活动格保持但不可编辑，顶部显示 C-LOADING `bar`。 |
| UI-GRID-153 | MUST | `readOnly` 表格：无尾部空行、无删除列、无填充柄；所有格按只读格处理；键盘导航与复制仍可用。 |
| UI-GRID-154 | SHOULD | 500 行以内不做窗口化（只有活动格挂载编辑器，其余为纯文本，成本可控）；性能指标见 UI-PERF-004。 |

### §B.9 Props 与数据接口

```ts
interface EditGridColumn<T> {
  id: string;                         // 稳定 ID；粘贴 / 填充按此定位
  header: string;                     // 已翻译
  headerTooltip?: string;
  type: 'text'|'money'|'qty'|'int'|'rate'|'date'|'account'|'tax'|'party'
      | 'currency'|'select'|'checkbox'|'readonly';
  width: number;                      // px
  flex?: boolean;                     // 每个表格恰好一列为 true
  minWidth?: number;                  // flex 列必填
  align?: 'left'|'right'|'center';    // 仅 readonly 类型需要
  get: (row: T) => string;            // 原始值（未格式化）
  set?: (row: T, value: string) => T; // 返回新行对象（不可变更新）；缺省 = 只读列
  editable?: (row: T) => boolean;     // 逐行可编辑性
  calculated?: boolean;               // 只读且为自动计算
  format?: (row: T) => string;        // readonly 类型的显示文本
  validate?: (row: T, index: number, rows: T[]) => string | null; // 业务校验，返回已翻译文案
  footer?: (rows: T[]) => string | { text: string; tone?: 'error'|'success' } | null;
  // 类型专用：
  options?: ComboOption[] | { value: string; label: string }[]; // account/tax/party/select
  maxLength?: number;                 // text
  minDecimals?: number; maxDecimals?: number; allowNegative?: boolean; zeroAsEmpty?: boolean; // money/qty
}

interface EditGridProps<T> {
  columns: EditGridColumn<T>[];
  rows: T[];
  onRowsChange: (rows: T[]) => void;  // 表格是受控组件；页面持有 rows
  rowKey: (row: T) => string;
  createRow: () => T;                 // 新空行（含页面的默认值）
  isBlankRow: (row: T) => boolean;
  validateRow?: (row: T, index: number, rows: T[]) => Record<string /*columnId*/, string> | null;
  onErrorCountChange?: (n: number) => void;
  onPrimaryAction?: () => void;       // Ctrl+Enter
  onExitForward?: () => void;         // 尾部空行上 Enter：页面把焦点交给 ActionBar 主按钮
  readOnly?: boolean;
  busy?: boolean;
  ariaLabel: string;
}

interface EditGridHandle {
  validate(): number;                 // 执行业务校验，返回错误总数，并聚焦第一个错误格
  focusFirstCell(): void;
  reset(): void;                      // 清空撤销栈、草稿、已校验状态
}
```

与现有 LineGrid 接口的对应：`cols[].set(row, value)`（就地修改）→ `set` 返回新行；`onEnterNewLine` → 由尾部空行不变式取代；`onPasteGrid` / `onFillDown`（页面各自实现列映射）→ 由表格按列 `id` 与 `set` 统一处理，页面中的 `pasteGrid` / `fillDown` 函数删除；`onRemove` → 表格内部处理并经 `onRowsChange` 通知；`footer(col)` → 列的 `footer(rows)`。

### §B.10 验收（全部 MUST 通过）

1. 仅用键盘完成：进入表格 → 录入 5 行（科目代码 + Tab、金额 + Tab…）→ 空行上 Enter → Enter 过账。全程不碰鼠标。
2. §B.5 矩阵中每一格（UI-GRID-080～117）逐项手测通过。
3. 中文输入法下在摘要列输入汉字：用 Enter 选候选词不会提交单元格；直接在 NAV 状态开始打拼音能正常组字。
4. 从 Excel 复制 3 列 × 20 行粘贴到第 3 行：自动加行、只读列不被写入、非法值标红但其余写入；`Ctrl+Z` 一步撤销整次粘贴。
5. 输入非法金额 `12..3` 后按 Tab：焦点正常移到下一格，原格标红并保留 `12..3`；`F8` 能跳回；修正后红色消失、ActionBar 错误计数归零。
6. 最后一格 Tab 不被困住（UI-GRID-113）。
7. 删除行后 `Ctrl+Z` 恢复该行及其内容。
8. 录入 500 行后，在任意格键入字符到显示的延迟 ≤ 50ms（UI-PERF-004）。
9. 合计行在滚动时固定可见，且数值与 `sumUnits` 结果一致（用 0.1 + 0.2 验证显示 0.30）。
10. 表格底部行打开科目下拉，菜单向上翻转且不被裁剪。
11. 编辑前后单元格文字位置无位移（截图比对 NAV 与 FULL 状态，文字基线与左边距一致）。
12. 滚轮在金额格上滚动不改变值。
