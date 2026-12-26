# 组件 · Button / IconButton / Menu / SegmentedControl

> 必读：[02-Design-Tokens.md](../02-Design-Tokens.md)、[04-Component-Library.md](../04-Component-Library.md) §2。
> 按钮在页面中的位置、顺序、文案、快捷键不在这里，见 [07-Action-System.md](../07-Action-System.md)。

## C-BUTTON · Button

| 项 | 规范 |
|---|---|
| 1 ID | `C-BUTTON` |
| 2 用途 | 触发一个操作（提交、打开对话框、切换视图内容）。 |
| 3 禁止用途 | 不用于页面跳转（用 `Link`，见下方 `variant="link"`）；不用于页签（C-TABS）；不用于二选一开关（C-SEGMENTED / C-CHECKBOX）。 |
| 4 尺寸 | 高 `--control-h`（`size="sm"` 为 `--control-h-sm`）；左右内边距 `--button-px`（sm：`--space-2`）；最小宽度 64px（sm：无最小宽度）；图标与文字间距 `--space-1-5`；字号 `--text-base`；圆角 `--radius-md`；边框 `--border-width`。 |
| 5 结构 | `<button type="button">` → 可选前置图标（16px）→ 文字（单行不换行）→ 可选快捷键提示（仅 Tooltip 中显示，不在按钮内）。 |
| 6 状态 | 见下方「变体与状态表」。 |
| 7 鼠标 | 单击触发 `onClick`；按下时显示 Active 状态；Disabled / Loading 时点击无效，光标 `not-allowed` / `progress`。 |
| 8 键盘 | 聚焦时 `Enter` 或 `Space` 触发。全局快捷键（如 `Ctrl+S`）由页面注册，不由按钮注册；按钮通过 `shortcut` prop 仅用于在 Tooltip 中显示。作为组合组件（如 C-MENU）的触发器时，可通过 `onKeyDown` prop 透传键盘事件（见项 12）；按钮自身不因此注册全局快捷键。 |
| 9 焦点 | 可 Tab 聚焦（Disabled 除外）；焦点环 UI-STATE-008（主按钮与危险主按钮的焦点环 `outline-offset: 1px`，以便在深色底外可见）。点击后焦点留在按钮上。 |
| 10 校验 | 无。提交按钮 MUST NOT 因表单未填完而 Disabled（见 UI-BUTTON-020），校验在点击后进行。 |
| 11 Loading / Error | `loading` 时：前置图标位显示旋转的 `Loader2`，文字不变，宽度不变，`aria-busy="true"`，忽略点击。无 Error 状态（错误显示在 MessageBar）。 |
| 12 props | `variant: 'primary' \| 'secondary' \| 'ghost' \| 'danger' \| 'danger-ghost' \| 'link'`（默认 `secondary`）；`size: 'md' \| 'sm'`（默认 `md`）；`icon?: LucideIcon`；`loading?: boolean`；`disabled?: boolean`；`disabledReason?: string`（Disabled 时 Tooltip 显示的原因，Disabled 时 MUST 提供）；`shortcut?: string`；`type?: 'button' \| 'submit'`；`onClick`；`onKeyDown?: (e: KeyboardEvent<HTMLButtonElement>) => void`（键盘事件处理，供 C-MENU 等组合组件注入 ↑/↓ 打开逻辑；按钮自身不注册全局快捷键，见项 8）；`children`（文字）。 |
| 13 组合 | 一组按钮间距 `--space-2`；同一视觉区域（一个 ActionBar、一个 Dialog 底栏、一个 PageHeader）内 `primary` 或 `danger` 实心按钮合计最多 1 个。 |
| 14 现有实现 | 替换 `styles.css` 中 `.primary`、`.ghost`、`.pill`（作按钮用时）、`.btn-danger`、`.btn-secondary`、`.linkish`、`.toolbar-link`。 |
| 15 验收 | ①六种变体四种状态与下表色值一致；②Loading 前后宽度不变；③Disabled 按钮悬停显示 `disabledReason`；④键盘 Enter / Space 可触发；⑤Compact 高 28px、Comfortable 高 32px。 |

变体与状态表（背景 / 文字 / 边框）：

| variant | Default | Hover | Active | Disabled |
|---|---|---|---|---|
| `primary` | `--color-primary` / `--color-text-on-primary` / 同背景 | `--color-primary-hover` | `--color-primary-active` | `--n-200` / `--color-text-disabled` / `--n-200` |
| `secondary` | `--color-surface` / `--color-text` / `--color-border-strong` | 背景 `--color-hover` | 背景 `--n-100` | `--color-surface-alt` / `--color-text-disabled` / `--color-border` |
| `ghost` | 透明 / `--color-text` / 透明 | 背景 `--n-100` | 背景 `--n-200` | 透明 / `--color-text-disabled` / 透明 |
| `danger` | `--color-error-solid` / `--n-0` / 同背景 | 背景 `--color-error` | 背景 `--color-error` | 同 `primary` Disabled |
| `danger-ghost` | 透明 / `--color-error` / 透明 | 背景 `--color-error-bg` | 背景 `--color-error-border` | 同 `ghost` Disabled |
| `link` | 透明 / `--color-primary` / 无；无内边距、高度随行高 | 文字 `--color-primary-hover` + 下划线 | 同 Hover | `--color-text-disabled` |

字重：`primary` 与 `danger` 600，其余 400。

`variant` 的使用规则见 UI-BUTTON-001～005；`link` 变体只用于表格单元格内的「查看 / 钻取」动作。

## C-ICONBUTTON · IconButton

| 项 | 规范 |
|---|---|
| 1 ID | `C-ICONBUTTON` |
| 2 用途 | 空间受限处的单图标操作：表格行删除、清除输入、关闭、折叠导航、更多操作。 |
| 3 禁止用途 | 不用于主操作；不用于含义不能由图标 + Tooltip 明确表达的操作。 |
| 4 尺寸 | 正方形，边长 `--control-h`（`size="sm"`：`--control-h-sm`）；图标 `--icon-size`；圆角 `--radius-md`。 |
| 5 结构 | `<button aria-label>` → 图标。 |
| 6 状态 | 只有 `ghost` 与 `danger-ghost` 两种变体，色值同 C-BUTTON 对应变体。图标默认色 `--color-text-secondary`，Hover 变 `--color-text`（`danger-ghost`：`--color-error`）。 |
| 7 鼠标 | 同 C-BUTTON。悬停 500ms 显示 Tooltip（内容 = `label`，有快捷键时追加）。 |
| 8 键盘 | 同 C-BUTTON（含通过 `onKeyDown` 透传键盘事件）。 |
| 9 焦点 | 同 C-BUTTON。表格行内的 IconButton `tabIndex={-1}`（不进入 Tab 序列，用快捷键代替，见 UI-GRID-060）。 |
| 10 校验 | 无。 |
| 11 Loading / Error | `loading` 时图标换成旋转 `Loader2`。 |
| 12 props | `icon`（必填）；`label: string`（必填，用于 `aria-label` 与 Tooltip）；`variant: 'ghost' \| 'danger-ghost'`；`size`；`loading`；`disabled`；`disabledReason`；`shortcut`；`onClick`；`onKeyDown?: (e: KeyboardEvent<HTMLButtonElement>) => void`（同 C-BUTTON，键盘事件处理）。 |
| 13 组合 | 相邻 IconButton 间距 `--space-1`。 |
| 14 现有实现 | 替换 `.linegrid-del`、`.combo-clear`、ListFilter 的清除按钮。 |
| 15 验收 | ①无 `label` 时 TypeScript 报错；②Tooltip 出现；③尺寸为正方形。 |

## C-MENU · Menu（More Actions）

| 项 | 规范 |
|---|---|
| 1 ID | `C-MENU` |
| 2 用途 | 收纳低频操作（「更多」按钮）、用户菜单、表格行右键菜单。 |
| 3 禁止用途 | 不用于表单取值（用 C-SELECT / C-COMBOBOX）；不收纳主操作与破坏性主操作（删除在 ActionBar 左侧独立显示）。 |
| 4 尺寸 | 菜单最小宽 160px，最大宽 280px；项高 `--menu-item-h`；项左右内边距 `--space-3`；菜单上下内边距 `--space-1`；与触发器间距 2px；圆角 `--radius-md`；阴影 `--shadow-popover`；边框 `--color-border`；背景 `--color-surface`；层级 `--z-popover`。 |
| 5 结构 | 触发器（C-BUTTON `secondary` + `ChevronDown`，或 C-ICONBUTTON `MoreHorizontal`）→ Portal 菜单 `role="menu"` → 项 `role="menuitem"`（可选前置图标 + 文字 + 右侧快捷键提示 `--text-xs` `--color-text-muted`）→ 分隔线（1px `--color-border`，上下 `--space-1`）。单选项用 `role="menuitemradio"`，选中项前置 `Check` 图标。 |
| 6 状态 | 项：Default；Hover / 键盘高亮 `--color-primary-soft`；Disabled `--color-text-disabled`；危险项文字 `--color-error`。 |
| 7 鼠标 | 点击触发器开 / 关；点击项执行并关闭；点击菜单外关闭。 |
| 8 键盘 | 触发器聚焦时 `Enter` / `Space` / `↓` 打开并高亮第一项；`↑` `↓` 移动（跳过 Disabled，首尾循环）；`Home` / `End` 到首 / 尾；`Enter` / `Space` 执行；`Esc` 关闭；`Tab` 关闭并继续正常 Tab；输入字母跳到首个以该字母开头的项。调用方可通过 `onKeyDown` 追加键盘处理（见项 12）。 |
| 9 焦点 | 打开时焦点进入菜单（`aria-activedescendant` 方式，DOM 焦点留在菜单容器）；关闭后焦点回到触发器。 |
| 10 校验 | 无。 |
| 11 Loading / Error | 无。 |
| 12 props | `trigger: ReactElement`；`items: Array<{ id; label; icon?; shortcut?; danger?; disabled?; disabledReason?; checked?; onSelect } \| 'separator'>`；`align: 'start' \| 'end'`（默认 `start`）；`onKeyDown?: (e: KeyboardEvent<HTMLDivElement>) => void`（追加键盘处理）。 |
| 13 组合 | 菜单内所有项都 Disabled 或 `items` 为空时，触发器 MUST NOT 渲染（没有可用的更多操作就不显示「更多」）。 |
| 14 现有实现 | 无，新增。定位逻辑复用 Combobox 的 `place()`。 |
| 15 验收 | ①全键盘可操作；②关闭后焦点回触发器；③贴近视口底部时向上翻转；④空菜单不渲染触发器。 |

## C-SEGMENTED · SegmentedControl

| 项 | 规范 |
|---|---|
| 1 ID | `C-SEGMENTED` |
| 2 用途 | 2～4 个互斥选项的即时切换，且切换的是**同一内容的呈现方式或范围**（语言 中 / EN；列表范围 我的 / 全部）。 |
| 3 禁止用途 | 不用于切换页面内容分区（用 C-TABS）；不用于超过 4 项（用 C-SELECT）。 |
| 4 尺寸 | 整体高 `--control-h-sm`；每段左右内边距 `--space-2`；字号 `--text-sm`；外边框 `--color-control-border`，圆角 `--radius-md`；段之间 1px 分隔线。 |
| 5 结构 | `role="radiogroup"` → 多个 `role="radio"` 按钮。 |
| 6 状态 | 未选：背景 `--color-surface`、文字 `--color-text-secondary`；Hover：背景 `--color-hover`；选中：背景 `--color-primary-soft`、文字 `--color-primary`、字重 600；Disabled：UI-STATE-009。 |
| 7 鼠标 | 点击某段即选中。 |
| 8 键盘 | 整组占一个 Tab 位（焦点在选中段）；`←` `→` 切换并立即生效。调用方可通过 `onKeyDown` 追加键盘处理（见项 12）。 |
| 9 焦点 | 焦点环画在当前段上。 |
| 10 校验 | 无。 |
| 11 Loading / Error | 无。 |
| 12 props | `value`；`onChange`；`options: Array<{ value; label; disabled? }>`；`ariaLabel`；`onKeyDown?: (e: KeyboardEvent<HTMLButtonElement>) => void`（追加键盘处理）。 |
| 13 组合 | 只出现在 TopBar 与 Toolbar。 |
| 14 现有实现 | 替换 `.lang-switch`、Home / Company 页的 `.scope-tabs`。 |
| 15 验收 | ①方向键可切换；②选中段样式正确；③切换不引起宽度变化（各段宽度由内容决定且选中态字重变化不改变宽度：用 `::after` 隐藏的粗体副本占位）。 |
