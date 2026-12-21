# 08 · 业务线新增组件

> 业务线（[business-lines/BL-00-Overview.md](../business-lines/BL-00-Overview.md)）引入的 4 个组件。格式同 [04-Component-Library.md](../04-Component-Library.md) §3 的 15 项。实现文件放 `web/src/ui/`。

## C-SPLITBUTTON · SplitButton

| 项 | 规范 |
|---|---|
| 1 ID | `C-SPLITBUTTON` |
| 2 用途 | 一个默认动作 + 同类备选动作（T-DOC 的转换按钮 UI-TPL-DOC-036、T-HUB / T-PARTY360 的「新建」菜单）。 |
| 3 禁止用途 | 互不相关的动作集合（用 C-MENU「更多」）；只有一个动作时（用 C-BUTTON）。 |
| 4 尺寸 | 主体同 C-BUTTON 对应 variant；右侧箭头段宽 = `--control-h`（正方形），与主体之间 1px 分隔线（primary：`--color-primary-active`；secondary：`--color-border`）。 |
| 5 结构 | `[主体文案][▾]`，两段共用外圆角；菜单为 C-MENU，左对齐于整个按钮，最小宽度 = 按钮宽。 |
| 6 状态 | 两段分别 hover / active；Disabled 作用于整个按钮；Loading 时主体显示 spinner、箭头段 Disabled。 |
| 7 键盘 | 主体 `Enter` / `Space` = 默认动作；箭头段可单独 Tab 聚焦，`Enter` / `↓` 打开菜单；在主体上按 `Alt+↓` 也打开菜单。菜单项支持加速键（项文案后的下划线字母或页面文档指定字母）。调用方可通过 `onKeyDown` 追加键盘处理（见项 12）。 |
| 8 鼠标 | 点击主体 = 默认动作；点击箭头 = 打开菜单。 |
| 9 焦点 | 菜单关闭后焦点回到被点击的段。 |
| 10 校验 | — |
| 11 Loading / Error | 同 C-BUTTON。 |
| 12 props | `variant` `label` `onClick` `items: { key, label, accel?, disabled?, reason?, onSelect }[]` `shortcut?` `menuShortcut?` `loading?` `disabled?` `onKeyDown?`（追加键盘处理） |
| 13 组合 | 放在 PageHeader 右组或 ActionBar 右组最右。 |
| 14 现有实现 | 无，新增 `SplitButton.tsx`（内部复用 C-MENU）。 |
| 15 验收 | 只用键盘可执行默认动作与任一备选动作；菜单项 Disabled 时 Tooltip 显示原因。 |

## C-DATERANGE · DateRangePicker

| 项 | 规范 |
|---|---|
| 1 ID | `C-DATERANGE` |
| 2 用途 | 列表筛选与报表参数中的日期区间（T-DOCLIST、对账单）。 |
| 3 禁止用途 | 单据上的单个日期（用 C-DATEPICKER）。 |
| 4 尺寸 | 收起态为一个按钮样式控件，宽 200，显示预设名（「本年」）或 `YYYY-MM-DD ~ YYYY-MM-DD`。 |
| 5 结构 | 点击展开弹层（宽 360，`--shadow-popover`）：左侧预设列表（本月、上月、本季度、上季度、本财年、上财年、全部、自定义），右侧两个 C-DATEPICKER（开始、结束）+「应用」primary sm。 |
| 6 状态 | 标准控件状态；值非默认时控件文字 `--color-primary`。 |
| 7 键盘 | `Enter` / `↓` 展开；预设列表 `↑` `↓` 选择、`Enter` 立即应用并关闭；Tab 进入日期输入，`Enter` 在结束日期中 = 应用；`Esc` 关闭不应用。调用方可通过 `onKeyDown` 追加键盘处理（见项 12）。 |
| 8 鼠标 | 点预设立即应用；点外部关闭不应用。 |
| 9 焦点 | 关闭后回到控件。 |
| 10 校验 | 开始 > 结束 → 结束日期 Invalid `ui.range.invalid`，「应用」不可执行（这是控件内约束，不涉及业务提交，因此允许禁用）。 |
| 11 Loading / Error | 无。 |
| 12 props | `value: { from?: string; to?: string; preset?: string }` `onChange` `presets?`（默认上述 8 个）`fiscalYearStart`（来自 `useCompany()`，用于本财年 / 上财年）`onKeyDown?`（追加键盘处理） |
| 13 组合 | C-FILTERBAR 第二个控件。 |
| 14 现有实现 | 无，新增 `DateRange.tsx`。 |
| 15 验收 | 财年起始 4 月 1 日的账套选「本财年」= `2026-04-01 ~ 2027-03-31`（今天 2026-12-20）。 |

## C-FLOW · ProcessFlow

| 项 | 规范 |
|---|---|
| 1 ID | `C-FLOW` |
| 2 用途 | 工作台的业务流程图（T-HUB UI-TPL-HUB-003/004）。 |
| 3 禁止用途 | 数据图表；任意流程编辑。 |
| 4 尺寸 | 见 UI-TPL-HUB-003。 |
| 5 结构 | `nodes: { key, label, count, countLabel, href, newHref?, parent? }[]`；无 `parent` 的节点按数组顺序排成一行，有 `parent` 的节点画在父节点下方。用 CSS Grid 布局 + 绝对定位的 SVG 连线（`pointer-events: none`）。 |
| 6 状态 | 节点 hover / focus / active；`count` 为 `null` 时显示 C-LOADING `inline`。 |
| 7 键盘 | 节点按流程顺序 Tab；`Enter` 打开列表；`+` 键新建。调用方可通过 `onKeyDown` 追加键盘处理（见项 12）。 |
| 8 鼠标 | 点节点主体 / 点 `+`。 |
| 9 焦点 | 标准焦点环。 |
| 10～11 | 无校验；整体加载失败由所在面板显示 C-ERROR。 |
| 12 props | `nodes` `onKeyDown?`（追加键盘处理） |
| 13 组合 | 放在一个 C-PANEL 内。 |
| 14 现有实现 | 无，新增 `Flow.tsx`。 |
| 15 验收 | 节点数 2～6 时连线不重叠、不出现横向滚动（宽 ≥ 1024）。 |

## C-TIMELINE · Timeline

| 项 | 规范 |
|---|---|
| 1 ID | `C-TIMELINE` |
| 2 用途 | 催收记录（T-PARTY360 UI-TPL-P360-007、T-AGING UI-TPL-AGING-007）、单据活动（T-DOC UI-TPL-DOC-023，紧凑形态）。 |
| 3 禁止用途 | 普通列表（用 C-DATAGRID）。 |
| 4 尺寸 | 左侧 16px 竖线轨道（1px `--color-border`）+ 8px 圆点；条目间距 `--space-3`；紧凑形态无轨道，只有文字行。 |
| 5 结构 | 每条：首行 `日期 · 方式图标 · 作者`（`--text-sm` muted），次行内容（`--text-base`，保留换行），可选第三行（承诺付款：`--color-primary`）；作者本人 24 小时内的条目末尾有「删除」link（确认）。 |
| 6 状态 | 加载 skeleton 3 条；空 C-EMPTY 行内。 |
| 7 键盘 | 条目不可聚焦；「删除」link 可 Tab。调用方可通过 `onKeyDown` 追加键盘处理（见项 12）。 |
| 8 鼠标 | 无额外交互。 |
| 9 焦点 | 删除后焦点到下一条的删除 link，或新增表单的内容框。 |
| 10～11 | 无校验。 |
| 12 props | `items: { id, date, icon?, author, content, extra?, canDelete? }[]` `onDelete?` `compact?` `onKeyDown?`（追加键盘处理，`HTMLDivElement`） |
| 13 组合 | 上方可放新增表单（由页面实现）。 |
| 14 现有实现 | 无，新增 `Timeline.tsx`。 |
| 15 验收 | 内容中的换行原样显示；500 字内容不溢出容器。 |
