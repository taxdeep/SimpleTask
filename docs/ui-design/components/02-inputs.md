# 组件 · Field / Input / Select / ComboBox / DatePicker / Checkbox / SearchBox

> 必读：[02-Design-Tokens.md](../02-Design-Tokens.md)、[04-Component-Library.md](../04-Component-Library.md) §2、[03-Layout-System.md](../03-Layout-System.md) §10。
> 这些控件放进表格单元格时的差异（无边框、无圆角、键盘归表格管）统一在 [05-Data-Grid.md](../05-Data-Grid.md) §B.6 规定，本文件描述的是**表单中**的形态。

## 控件通用外观（C-INPUT / C-SELECT / C-COMBOBOX / C-DATEPICKER / C-MONEY / C-RATE 共用）

| 编号 | 级别 | 规则 |
|---|---|---|
| UI-INPUT-001 | MUST | 高 `--control-h`；左右内边距 `--control-px`；字号 `--text-base`；圆角 `--radius-md`；边框 `--border-width` `--color-control-border`；背景按状态 UI-STATE-001/002/009/010；无阴影、无内阴影。 |
| UI-INPUT-002 | MUST | Hover（非 Disabled）：边框 `--color-control-border-hover`。Focus：UI-STATE-008。Invalid：UI-STATE-010；Invalid + Focus：焦点环颜色改为 `--color-error-solid`。 |
| UI-INPUT-003 | MUST | 聚焦文本类控件时**全选**已有内容（`onFocus → select()`），鼠标点击聚焦时也全选（第二次点击才定位光标）。SearchBox 例外：不全选。 |
| UI-INPUT-004 | MUST | 宽度由父级（C-FIELD 的 `width`）决定，控件自身 `width: 100%`。 |
| UI-INPUT-005 | MUST | placeholder 只用于格式示例（如 `YYYY-MM-DD`）或搜索提示，颜色 `--color-text-placeholder`；MUST NOT 用作标签或必填提示。 |
| UI-INPUT-006 | MUST | 右侧附属图标（下拉箭头、日历、清除）位于控件内右侧，距右边 `--space-1-5`，尺寸 16px，颜色 `--color-text-muted`；有附属图标时文字右内边距增至 28px。 |

## C-FIELD · Field

| 项 | 规范 |
|---|---|
| 1 ID | `C-FIELD` |
| 2 用途 | 给一个控件配上标签、必填标记、说明、错误文字，并决定其宽度。表单中每个控件 MUST 包在 C-FIELD 里。 |
| 3 禁止用途 | 不用于表格单元格；不用于 Toolbar 里的筛选控件（筛选控件用 `aria-label`，不显示标签，除非页面文档指定）。 |
| 4 尺寸 | `layout="top"`：标签 `--text-sm`，标签与控件间距 `--label-gap`，总高 = 16 + gap + `--control-h`。`layout="left"`：标签列 `--label-w`，控件列按 `width`；标签垂直居中于首行控件；控件下方预留 16px 错误行（UI-LAYOUT-093）。 |
| 5 结构 | `<div class="field">` → `<label for>`（文字 + 可选 `*`）→ 控件 → 可选说明 `hint`（`--text-sm` `--color-text-muted`）→ 错误文字（`role="alert"`）。有错误时错误文字替换说明文字（同一位置）。 |
| 6 状态 | 透传给控件：`invalid`（有 `error` 时自动为真）、`readOnly`、`disabled`。Disabled 时标签颜色 `--color-text-disabled`。 |
| 7 鼠标 | 点击标签聚焦控件。 |
| 8 键盘 | 无自身键盘行为（透传给子控件的 `onKeyDown`，见项 12）。 |
| 9 焦点 | 无。 |
| 10 校验 | 显示页面传入的 `error` 字符串；不自己校验。`layout="top"` 时不显示错误文字，改为把 `error` 作为控件的 Tooltip（控件聚焦或悬停时显示）。 |
| 11 Loading / Error | 无。 |
| 12 props | `label: string`；`required?: boolean`；`hint?: string`；`error?: string`；`layout: 'top' \| 'left'`（由模板决定，页面不选）；`width: 'xs' \| 'sm' \| 'md' \| 'lg' \| 'xl' \| 'fill'`（对应 UI-SIZE-050～055）；`onKeyDown?`（透传给子控件追加键盘处理）；`children`（单个控件）。 |
| 13 组合 | 多个 Field 放在 C-DOCHEADER（top）或 `FormGrid`（left，C-FIELD 文件内导出的简单容器：纵向排列，行间距 `--field-gap-y`）。 |
| 14 现有实现 | 替换 `.entry-field`、`.party-form label`、`.bank-tx-form label` 等手写结构。 |
| 15 验收 | ①`label` 与控件 `id` 关联；②出现 / 清除错误时 `layout="left"` 的表单高度不变；③宽度档与 Token 一致。 |

## C-INPUT · Input

| 项 | 规范 |
|---|---|
| 1 ID | `C-INPUT` |
| 2 用途 | 单行自由文本：名称、摘要、单据号、邮箱、电话、密码、整数。 |
| 3 禁止用途 | 金额（C-MONEY）、汇率（C-RATE）、日期（C-DATEPICKER）、币种（C-CURRENCY）、有固定选项的值（C-SELECT / C-COMBOBOX）。多行形态（`rows` 属性，DD-050）只用于页面文档明确指定的自由文本字段（现有：往来单位备注 2 行、公司地址 3 行；业务线：往来单位送货地址 3 行、催收记录内容 2 行、应收设置「对账单页脚说明」3 行），其他字段 MUST NOT 使用。 |
| 4 尺寸 | 控件通用外观。 |
| 5 结构 | `<input>`。`type="password"` 时右侧无显隐按钮。**多行形态**：传入 `rows`（2～4 的整数）时渲染 `<textarea>`，高度 = `rows` × `--line-height-base` + 2×控件纵向内边距 + 2px 边框，`resize: none`，内容超出时控件内部纵向滚动；其余外观、状态、校验与单行相同。多行形态中 `Enter` = 换行（不触发 UI-KEY-020 的保存），`Ctrl+Enter` = 页面 / 面板主操作（UI-KEY-001），`Tab` 正常移出；聚焦时不全选（UI-INPUT-003 的例外，E-15）。 |
| 6 状态 | 标准控件状态。 |
| 7 鼠标 | 点击聚焦并全选（UI-INPUT-003）。 |
| 8 键盘 | 浏览器原生文本编辑。在 `<form>` 内按 `Enter` 触发表单的主操作（由模板规定，见 UI-KEY-020）。调用方可通过 `onKeyDown` 追加键盘处理（见项 12）。 |
| 9 焦点 | 聚焦全选。 |
| 10 校验 | `maxLength` 到达后不再接受输入（不提示）。`type="int"`：只接受 `0-9`（`allowNegative` 时首位可 `-`），其他字符在输入时被拒绝（不进入值）；失焦时去掉前导零。必填 / 格式错误由页面在提交时判定并通过 C-FIELD 显示。 |
| 11 Loading / Error | 无 Loading。Error = Invalid 状态。 |
| 12 props | `value`；`onChange(value: string)`；`type: 'text' \| 'password' \| 'email' \| 'int'`（默认 `text`）；`maxLength?`；`placeholder?`；`readOnly?`；`disabled?`；`invalid?`；`autoFocus?`；`align?: 'left' \| 'right'`（`int` 默认 `right`）；`ariaLabel?`；`onEnter?`；`onKeyDown?: (e: KeyboardEvent<HTMLInputElement>) => void`（追加键盘处理）。 |
| 13 组合 | 表单中包在 C-FIELD 内。 |
| 14 现有实现 | 替换所有裸 `<input>`（type text/password/email/number）。`type="number"` 一律不再使用（滚轮改值、浮点显示问题）。 |
| 15 验收 | ①无任何 `<input type="number">`；②`int` 类型输入字母无反应；③聚焦全选。 |

## C-SELECT · Select

| 项 | 规范 |
|---|---|
| 1 ID | `C-SELECT` |
| 2 用途 | 从 **≤ 12 个、固定且用户熟知** 的选项中选一个：科目类型、角色、省份、发薪周期、月份、对账状态筛选。 |
| 3 禁止用途 | 选项来自业务数据（科目、客户、供应商、税码、币种、银行账户、员工）或超过 12 个 → 用 C-COMBOBOX。 |
| 4 尺寸 | 控件通用外观；右侧 `ChevronDown`。菜单规格同 C-MENU（项高 `--menu-item-h`，最大高 `--menu-max-h`，宽 = max(控件宽, 160px)）。 |
| 5 结构 | 自绘：`<button role="combobox" aria-haspopup="listbox">`（显示当前项文字）+ Portal `role="listbox"`。MUST NOT 用原生 `<select>`（外观随系统变化且无法统一高度）。 |
| 6 状态 | 标准控件状态；菜单项状态同 C-MENU，当前值项前置 `Check`。未选值时显示 `placeholder`（`--color-text-placeholder`）。 |
| 7 鼠标 | 点击开 / 关；点击项选中并关闭。 |
| 8 键盘 | 关闭时：`Enter` / `Space` / `Alt+↓` / `↓` / `↑` 打开；输入字母直接切到首个以该字母开头的选项（不打开菜单）。打开时：`↑` `↓` 移动，`Home` / `End`，`Enter` / `Space` / `Tab` 选中高亮项并关闭（`Tab` 随后移到下一控件），`Esc` 关闭不改值。调用方可通过 `onKeyDown` 追加键盘处理（见项 12）。 |
| 9 焦点 | 焦点始终在触发按钮上；关闭后保持。 |
| 10 校验 | 必填由页面判定。 |
| 11 Loading / Error | 无（选项是静态的）。 |
| 12 props | `value`；`onChange`；`options: Array<{ value: string; label: string; disabled? }>`；`placeholder?`；`readOnly?`；`disabled?`；`invalid?`；`ariaLabel?`；`onKeyDown?: (e: KeyboardEvent<HTMLButtonElement>) => void`（追加键盘处理）。 |
| 13 组合 | 包在 C-FIELD 内，或放在 Toolbar / 表格单元格。 |
| 14 现有实现 | 替换所有原生 `<select>`。 |
| 15 验收 | ①全键盘可操作；②字母键快速选择；③Read-only 时不可打开但可聚焦。 |

## C-COMBOBOX · ComboBox

| 项 | 规范 |
|---|---|
| 1 ID | `C-COMBOBOX` |
| 2 用途 | 从业务数据中搜索并选择一项（可输入过滤）。是所有业务选择器的基础。 |
| 3 禁止用途 | 固定短列表用 C-SELECT；多选（本期没有多选需求）。页面 MUST NOT 直接用 C-COMBOBOX 选科目 / 客户 / 供应商 / 税码 / 币种，必须用对应的业务选择器。 |
| 4 尺寸 | 控件通用外观；右侧 `ChevronDown`（聚焦且有值且非必填时变为清除按钮 `X`）。菜单：宽 = max(控件宽, 280px)，最大 480px；项高 `--menu-item-h`；最大高 `--menu-max-h`；项结构：左 `label`（省略号），右 `hint`（`--text-sm` `--color-text-muted`，最大占 40% 宽）；命中文字用 `--color-highlight` 背景（现有 `Highlight` 组件）。 |
| 5 结构 | `<input role="combobox" aria-autocomplete="list" aria-expanded aria-controls aria-activedescendant>` + Portal `<ul role="listbox">`。 |
| 6 状态 | 标准控件状态。菜单：有结果 / 无匹配（显示一行 `ui.combo.noMatch`，不可选）/ 选项加载中（显示一行 C-LOADING 行内形态）/ 选项加载失败（显示一行错误文字 + 「重试」link 按钮）。 |
| 7 鼠标 | 点击输入框：聚焦、全选、打开菜单并显示全部选项（未输入时不按当前值过滤 —— 保持现有 `dirty` 逻辑）。点击项：选中并关闭。点击清除：值置空，保持聚焦。点击外部：关闭；若已输入但未选，恢复为原值（`freeText` 除外）。 |
| 8 键盘 | **保持现有行为**：输入即过滤并打开；`↓` / `↑` 移动高亮（关闭时：`arrowOpens=true` 则打开，`false` 则交给外层）；`Alt+↓` 打开；`Enter` 选中高亮项并关闭（焦点留在输入框；菜单关闭时 `Enter` 交给外层）；`Esc` 关闭并恢复原值（菜单已关闭时 `Esc` 交给外层）；`Tab`：若已输入则选中高亮项，然后正常移到下一控件；`Backspace` 清空到空串时值置空（仅非必填）。新增：`PageUp` / `PageDown` 移动 8 项；`Home` / `End` 在菜单打开时移到首 / 尾项。调用方可通过 `onKeyDown` 追加键盘处理（见项 12）。 |
| 9 焦点 | 焦点始终在 `<input>`。选中后全选文本。 |
| 10 校验 | 非 `freeText`：失焦时文本若不对应任何选项 → 恢复为原值（不产生错误）。必填由页面判定。输入唯一精确匹配某选项的 `value`（如科目代码 `4000`）后直接按 `Tab` / `Enter` → 选中该项（现有 `rank` 的精确匹配排第一，保持）。 |
| 11 Loading / Error | `loading` prop 为真时菜单显示加载行；`error` prop 有值时显示错误行与重试（调用 `onRetry`）。 |
| 12 props | 现有：`value` `onChange` `options: ComboOption[]` `placeholder` `freeText` `emptyLabel` `arrowOpens` `maxItems`（默认 60）`disabled` `ariaLabel` `noMatchText`。新增：`readOnly` `invalid` `required`（为真时不显示清除按钮且 Backspace 不清空值）`loading` `error` `onRetry` `inGrid`（见 05 §B.6）`onKeyDown`（追加键盘处理）。删除：`className`（改由 C-FIELD 定宽）。 |
| 13 组合 | 只被业务选择器与 C-CURRENCY 封装使用。 |
| 14 现有实现 | **已完成（v0.42）**：全部页面用 `ui/Combobox.tsx`，旧文件已删除。原计划：改造 `components/Combobox.tsx`，移到 `ui/Combobox.tsx`。**保留**：`rank()` 搜索、`dirty` 逻辑、Portal 定位与翻转、`freeText`、`emptyLabel`。**修改**：样式类改用 Token；增加上列新 props。 |
| 15 验收 | ①现有键盘行为逐条不变（对照上表）；②表格最后一行打开菜单向上翻转不被裁剪；③输入 `4000` 后 Tab 选中科目 4000；④无匹配时 Enter 不改值；⑤60 项以上时继续输入可缩小结果。 |

## C-DATEPICKER · DatePicker

| 项 | 规范 |
|---|---|
| 1 ID | `C-DATEPICKER` |
| 2 用途 | 输入一个日历日期（单据日期、到期日、对账单日期、发薪日）。 |
| 3 禁止用途 | 日期范围（用两个 DatePicker）；月份 / 年度（用 C-SELECT / C-INPUT `int`）；时间。 |
| 4 尺寸 | 控件通用外观，推荐宽 `md`；右侧 `Calendar` 图标按钮。日历面板：宽 232px；每格 28×28px；标题行高 32px；`--shadow-popover`；圆角 `--radius-md`。 |
| 5 结构 | `<input type="text" inputmode="numeric">` + 图标按钮（`tabIndex=-1`）+ Portal 日历面板（标题：`‹` 年月 `›`；星期行；6×7 日期格；底部「今天」link 按钮）。MUST NOT 使用 `<input type="date">`。 |
| 6 状态 | 标准控件状态。日历格：今天（1px `--color-primary` 边框）、选中（背景 `--color-primary` 白字）、Hover（`--color-hover`）、非本月（`--color-text-muted`）。 |
| 7 鼠标 | 点击输入框：聚焦全选，不自动打开面板。点击图标：开 / 关面板。点击日期：写入并关闭，焦点回输入框。 |
| 8 键盘 | 输入框内：直接键入（见 10 的解析规则）；`T` = 今天；`+` / `=` = 加一天；`-` = 减一天（仅当输入框内容被全选或为空时作为快捷键，否则 `-` 作为分隔符输入）；`Alt+↓` 打开面板；`Enter` / `Tab` 提交解析结果。面板打开时：`←` `→` 前后一天，`↑` `↓` 前后一周，`PageUp` / `PageDown` 前后一月，`Home` / `End` 本周首 / 末日，`Enter` 选中并关闭，`Esc` 关闭不改值。调用方可通过 `onKeyDown` 追加键盘处理（见项 12）。 |
| 9 焦点 | DOM 焦点始终在输入框（面板用 `aria-activedescendant`）。 |
| 10 校验 | 值的内部与 API 格式恒为 `YYYY-MM-DD`，显示格式也是 `YYYY-MM-DD`（两种语言相同）。失焦 / Enter / Tab 时解析输入（先去除首尾空白，分隔符 `-` `/` `.` 等价）：①`YYYY-MM-DD` 或 `YYYYMMDD` → 原样；②`MM-DD` 或 `MMDD`（4 位数字）→ 年取 `defaultYear`（默认今年）；③`D` 或 `DD`（1～2 位数字）→ 年月取当前值的年月，当前值为空则取今天的年月；④空串 → 空值。解析失败或不是有效日期（如 02-30）→ 保留用户输入的原文，控件进入 Invalid，`onChange` 不触发，错误文案 `ui.date.invalid`。`min` / `max` 越界 → Invalid，文案 `ui.date.outOfRange`。MUST NOT 自动把无效日期改成相近的有效日期。 |
| 11 Loading / Error | 无 Loading。 |
| 12 props | `value: string`（`YYYY-MM-DD` 或 `''`）；`onChange(value)`；`min?` `max?`；`defaultYear?: number`；`readOnly?` `disabled?` `invalid?` `ariaLabel?` `inGrid?` `onKeyDown?`（追加键盘处理）。 |
| 13 组合 | 包在 C-FIELD；或作为表格 `date` 列编辑器。 |
| 14 现有实现 | **已完成（v0.42）**：`ui/DatePicker.tsx`；只剩录入表格里的日期格是原生控件。日期没写完整时输入框标 `aria-invalid`，页面保存前用 `hasBadDate()` 拦住。 |
| 15 验收 | ①输入 `0315` + Tab → `{今年}-03-15`；②输入 `7` + Tab（当前值 2026-05-20）→ `2026-05-07`；③输入 `0230` → Invalid 且原文保留；④`T` 得到今天；⑤面板全键盘可操作；⑥两种语言显示格式相同。 |

## C-CHECKBOX · Checkbox

| 项 | 规范 |
|---|---|
| 1 ID | `C-CHECKBOX` |
| 2 用途 | 独立的布尔值（「停用」「显示零余额」）；表格行勾选（对账、核销）。 |
| 3 禁止用途 | 互斥选项（C-SEGMENTED / C-SELECT）；触发立即执行的操作（用 C-BUTTON）。 |
| 4 尺寸 | 方框 `--checkbox-size`，边框 1px `--color-control-border`，圆角 `--radius-sm`；与文字间距 `--space-1-5`；整体可点击区高 `--control-h-sm`。 |
| 5 结构 | `<label>` → 视觉隐藏的 `<input type="checkbox">` + 自绘方框 + 文字。表格中无文字时须 `aria-label`。 |
| 6 状态 | 未选：背景 `--color-surface`；选中：背景与边框 `--color-primary`，白色 `Check`（12px，线宽 2）；半选（`indeterminate`，仅表头全选）：背景 `--color-primary`，白色横线；Hover：边框 `--color-primary`；Disabled：UI-STATE-009；Focus：UI-STATE-008 画在方框上。 |
| 7 鼠标 | 点击方框或文字切换。表格行勾选列：点击该单元格任意位置切换。 |
| 8 键盘 | `Space` 切换。`Enter` 不切换（留给表单 / 表格）。调用方可通过 `onKeyDown` 追加键盘处理（见项 12）。 |
| 9 焦点 | 可 Tab 聚焦。 |
| 10 校验 | 无。 |
| 11 Loading / Error | 无。 |
| 12 props | `checked`；`onChange(checked)`；`label?`；`indeterminate?`；`disabled?`；`ariaLabel?`；`onKeyDown?: (e: KeyboardEvent<HTMLInputElement>) => void`（追加键盘处理）。 |
| 13 组合 | 表单中直接放在 FormGrid 的控件列（标签列留空或写分组名）。 |
| 14 现有实现 | 替换裸 checkbox 与未定义的 `.check` 类。 |
| 15 验收 | ①Space 可切换；②半选态显示正确；③点击文字可切换。 |

## C-SEARCHBOX · SearchBox

| 项 | 规范 |
|---|---|
| 1 ID | `C-SEARCHBOX` |
| 2 用途 | 对当前列表做即时文本过滤（Toolbar 内）；GlobalSearch 的输入框外观。 |
| 3 禁止用途 | 不用于选择值（C-COMBOBOX）。 |
| 4 尺寸 | 高 `--control-h`；宽 240px（GlobalSearch 见 UI-LAYOUT-023）；左侧 `Search` 图标（左内边距 28px）；有值时右侧清除 `X`。 |
| 5 结构 | `<input type="search">`（隐藏浏览器自带清除按钮）+ 图标 + 清除按钮。 |
| 6 状态 | Default / Hover / Focus / 有值。 |
| 7 鼠标 | 点击聚焦（不全选）；点击清除：置空并保持聚焦。 |
| 8 键盘 | 输入即过滤（无防抖，过滤在前端内存中完成）；`Esc`：有值则清空，无值则把焦点交还列表；`↓`：焦点移到列表第一行；`Ctrl+F`（页面级）：聚焦本页的 SearchBox（每页最多一个）。调用方可通过 `onKeyDown` 追加键盘处理（见项 12）。 |
| 9 焦点 | 见 8。 |
| 10 校验 | 无。 |
| 11 Loading / Error | 无。 |
| 12 props | `value`；`onChange`；`placeholder`（必填，说明可搜字段，如「搜索单号、客户」）；`ariaLabel`；`onKeyDown?: (e: KeyboardEvent<HTMLInputElement>) => void`（追加键盘处理）。 |
| 13 组合 | 与 `useListFilter()`（`?q=` URL 参数）配合，保持现有行为；匹配数量显示在 Toolbar 右侧（不在 SearchBox 内）。 |
| 14 现有实现 | **已完成（v0.42）**：`ui/SearchBox.tsx` 加 `lib/useUrlText.ts`（含 `useListFilter`），旧文件已删除；停顿 200 毫秒后写入 `?q=`，组字期间不写。`Ctrl+F` 没有拦截，仍是浏览器查找。原计划：改造 `components/ListFilter.tsx`：保留 `useListFilter` 钩子（去掉其中 `scrollIntoView({behavior:'smooth'})`，改为 `block:'nearest'` 且无 smooth）；外观组件替换为本组件。 |
| 15 验收 | ①`?q=` 刷新后保持；②Esc 清空；③Ctrl+F 聚焦；④从全局搜索跳转带 `?q=` 时列表已过滤。 |
