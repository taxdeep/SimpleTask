# 组件 · Dialog / ConfirmDialog / Drawer / Toast / Tooltip

> 必读：[02-Design-Tokens.md](../02-Design-Tokens.md)、[03-Layout-System.md](../03-Layout-System.md) §11、[07-Action-System.md](../07-Action-System.md) §5。

## C-DIALOG · Dialog

| 项 | 规范 |
|---|---|
| 1 ID | `C-DIALOG` |
| 2 用途 | 模态小表单与 Lookup（使用边界见 UI-LAYOUT-100）。 |
| 3 禁止用途 | 单据录入；带明细表格的表单；纯信息提示（用 Toast / MessageBar）；Dialog 之上再开 Dialog（唯一例外：Dialog 内触发 C-CONFIRM）。 |
| 4 尺寸 | 宽 `--dialog-w-sm` / `-md` / `-lg`（页面文档指定，默认 `md`）；位置与最大高度 UI-LAYOUT-103；圆角 `--radius-lg`；阴影 `--shadow-dialog`；遮罩 `--color-overlay`；层级 `--z-dialog`。标题栏高 `--page-header-h`，左右内边距 `--space-4`，下边框；内容区内边距 `--space-4`，可纵向滚动；底栏高 `--actionbar-h`，背景 `--color-surface-alt`，上边框，按钮右对齐。 |
| 5 结构 | Portal → 遮罩 → `<div role="dialog" aria-modal="true" aria-labelledby>` → 标题栏（`h2` 标题 `--text-md` + 右端 C-ICONBUTTON `X`）→ 内容（`<form>`，字段用 `Field layout="left"`）→ 底栏（左：可选危险按钮；右：`[取消] [主操作]`，主操作最右）。 |
| 6 状态 | 打开 / 关闭（opacity 过渡 `--motion-fast`，无位移 / 缩放动画）；`busy`（提交中：字段 Read-only，主按钮 Loading，取消与 `X` Disabled）。 |
| 7 鼠标 | 点击 `X` 或「取消」关闭。**点击遮罩不关闭**（防止误触丢失输入）。Dialog 不可拖动、不可调整大小。 |
| 8 键盘 | `Esc` = 取消（内部有打开的菜单时先关菜单）；`Enter`：焦点在单行输入控件上时 = 主操作；`Ctrl+Enter` 在任何位置 = 主操作；`Tab` / `Shift+Tab` 在 Dialog 内循环（焦点陷阱）。调用方可通过 `onKeyDown` 追加键盘处理（见项 12）。 |
| 9 焦点 | 打开时焦点移到第一个可编辑字段（无字段则主按钮）；关闭后焦点**必须**回到触发它的元素；若该元素已不存在，回到页面的初始焦点元素。 |
| 10 校验 | 点主操作时校验；错误显示在字段下（`layout="left"` 预留行）与 Dialog 内容区顶部的 C-MESSAGEBAR（后端错误）；焦点移到第一个错误字段。有未保存改动时按 `Esc` / 取消：直接关闭不确认（字段 ≤ 8 个，重填成本低）。 |
| 11 Loading / Error | 打开时需要加载数据 → 内容区显示 C-LOADING；失败 → C-ERROR + 重试。 |
| 12 props | `open`；`title`；`size: 'sm' \| 'md' \| 'lg'`；`onClose`；`primary: { label; onClick; loading?; variant?: 'primary' \| 'danger' }`；`cancelLabel?`（默认 `t('action.cancel')`）；`dangerLeft?: { label; onClick }`；`busy?`；`error?: string`；`onKeyDown?: (e: KeyboardEvent<HTMLDivElement>) => void`（追加键盘处理）；`children`。 |
| 13 组合 | 背后页面设为 `inert`（不可聚焦、不可滚动）。同一时间最多一个 Dialog（加一个其上的 C-CONFIRM）。 |
| 14 现有实现 | 无（现有页面把小表单直接平铺在页面顶部）。 |
| 15 验收 | ①焦点陷阱有效；②关闭后焦点回到触发元素；③Esc 关闭、点遮罩不关闭；④内容超高时仅内容区滚动；⑤1024×600 下完整可见。 |

## C-CONFIRM · ConfirmDialog

| 项 | 规范 |
|---|---|
| 1 ID | `C-CONFIRM` |
| 2 用途 | 危险或不可撤销操作前的确认。哪些操作需要确认由 UI-BUTTON-040 的表唯一规定。 |
| 3 禁止用途 | 不用于可撤销操作、不用于普通保存 / 过账（除非 UI-BUTTON-040 列出）、不用于展示错误。 |
| 4 尺寸 | `--dialog-w-sm`；无 `X` 按钮；内容区：标题 `--text-md`（一句话说明将发生什么，含对象名称）、正文 `--text-base` `--color-text-secondary`（说明后果，最多 3 行）。 |
| 5 结构 | `role="alertdialog"`；底栏 `[取消] [确认动作]`。确认按钮文案 MUST 是具体动词（「删除」「撤销对账」「关闭年度」），MUST NOT 是「确定」「是」。危险操作确认按钮 `variant="danger"`，否则 `primary`。 |
| 6 状态 | 同 C-DIALOG；确认后进入 `busy` 直到操作结束再关闭。 |
| 7 鼠标 | 点遮罩不关闭。 |
| 8 键盘 | `Esc` = 取消。**`Enter` 的目标 = 当前聚焦的按钮**；危险确认的初始焦点在「取消」，因此直接按 Enter 是取消；非危险确认的初始焦点在确认按钮。调用方可通过 `onKeyDown` 追加键盘处理（见项 12）。 |
| 9 焦点 | 见 8；关闭后回到触发元素。 |
| 10 校验 | 无。本期不使用「输入名称以确认」。 |
| 11 Loading / Error | 操作失败：关闭 ConfirmDialog，错误进页面 MessageBar。 |
| 12 props / API | 命令式：`confirm({ title, body, confirmLabel, danger?: boolean }): Promise<boolean>`（`ui/confirm.tsx` 导出；内部用一个挂在根节点的宿主组件）。宿主组件支持 `onKeyDown?: (e: KeyboardEvent<HTMLDivElement>) => void`（追加键盘处理，与 `Esc` / `Enter` 共存）。 |
| 13 组合 | 可出现在 Dialog 之上。 |
| 14 现有实现 | 替换全部 `window.confirm`（ReconcilePage、PeriodsPage、PayrollPage、MembersPage 等）。 |
| 15 验收 | ①`grep -rn "window.confirm\|confirm(" web/src/pages` 只剩 `ui/confirm` 的调用；②危险确认默认焦点在「取消」；③按钮文案是具体动词。 |

## C-DRAWER · Drawer

| 项 | 规范 |
|---|---|
| 1 ID | `C-DRAWER` |
| 2 用途 | 从右侧滑出的**只读**上下文详情（UI-LAYOUT-101）。实例：T-DOC 右侧栏（< 1440 时）、T-DOC 会计分录（宽 640，有遮罩，E-BL-05）、T-AGING 明细（含催收新增表单，E-BL-04）。 |
| 3 禁止用途 | 编辑表单（用 T-MASTER 的停靠面板或 Dialog）；确认；导航。 |
| 4 尺寸 | 宽 `--drawer-w`，高 = 视口高；贴右边；无圆角；阴影 `--shadow-dialog`；层级 `--z-drawer`；**无遮罩**（背后页面仍可操作）。标题栏与内容区规格同 C-DIALOG。 |
| 5 结构 | Portal → `<aside role="complementary" aria-labelledby>` → 标题栏（标题 + `X`）→ 内容（可滚动）。无底栏。 |
| 6 状态 | 打开 / 关闭（仅 opacity 过渡）。 |
| 7 鼠标 | 点 `X` 关闭；点击页面其他位置不关闭。 |
| 8 键盘 | `Esc`（焦点在 Drawer 内时）关闭；不设焦点陷阱。调用方可通过 `onKeyDown` 追加键盘处理（见项 12）。 |
| 9 焦点 | 打开时焦点移到标题栏的 `X`；关闭后回到触发元素。 |
| 10～11 | 内容加载用 C-LOADING / C-ERROR。 |
| 12 props | `open` `title` `onClose` `children`；`onKeyDown?: (e: KeyboardEvent<HTMLDivElement>) => void`（追加键盘处理）。 |
| 13 组合 | 同一时间最多一个；与 Dialog 不同时出现。 |
| 14 现有实现 | 无。 |
| 15 验收 | 本期无实例，不验收。 |

## C-TOAST · Toast

| 项 | 规范 |
|---|---|
| 1 ID | `C-TOAST` |
| 2 用途 | **成功**结果的短暂反馈（「发票 INV-001 已过账」「已保存」）。 |
| 3 禁止用途 | 错误与警告（用 MessageBar，必须持久可见）；需要用户决策的信息；承载唯一入口的操作（Toast 里最多放一个可选的后续动作链接，且该动作在页面上另有入口）。 |
| 4 尺寸 | 宽 360px；最小高 36px；内边距 `--space-2` `--space-3`；位置：视口右下角，距右 `--space-4`、距底 = `--statusbar-h` + `--space-4`；多条时向上堆叠，间距 `--space-2`，最多同时 3 条（超出时最旧的立即移除）；圆角 `--radius-md`；阴影 `--shadow-popover`；背景 `--color-surface`；边框 `--color-success-border`；左侧 `--indicator-width` 色条 `--color-success`；层级 `--z-toast`。 |
| 5 结构 | `<div role="status" aria-live="polite">` → `CheckCircle2` 图标 → 文字（最多 2 行，省略）→ 可选动作 `link` 按钮 → `X`。 |
| 6 状态 | 出现（opacity）→ 停留 5 秒 → 消失。鼠标悬停或键盘焦点在其内时暂停计时。 |
| 7 鼠标 | 点 `X` 立即关闭。 |
| 8 键盘 | Toast 不抢焦点。 |
| 9 焦点 | 出现 / 消失不改变页面焦点。 |
| 10～11 | 无。 |
| 12 API | 命令式：`toast.success(text, { action?: { label, onClick } })`。只有 `success` 一种。 |
| 13 组合 | 文案 MUST 含对象标识（单号 / 名称）与结果，例如 `发票 INV-001 已过账 · 合计 1,050.00 CAD`。现有各页 `okMsg` 的内容原样迁移为 Toast 文案（改为走 i18n）。 |
| 14 现有实现 | 替换各页 `.ok` 消息块。 |
| 15 验收 | ①5 秒后消失；②悬停暂停；③出现时页面布局与焦点不变；④错误从不以 Toast 出现。 |

## C-TOOLTIP · Tooltip

| 项 | 规范 |
|---|---|
| 1 ID | `C-TOOLTIP` |
| 2 用途 | 图标按钮的名称与快捷键；被省略文字的全文；Disabled 原因；上置标签字段的错误文案；列标题的补充说明。 |
| 3 禁止用途 | 不放可交互内容；不放必须阅读才能完成任务的信息；不超过 2 行（最大宽 280px）。 |
| 4 尺寸 | 内边距 `--space-1` `--space-2`；`--text-sm`；背景 `--n-800`；文字 `--n-0`；圆角 `--radius-sm`；阴影 `--shadow-popover`；与目标间距 4px；层级 `--z-tooltip`。错误类 Tooltip：背景 `--color-error`。 |
| 5 结构 | Portal → `<div role="tooltip" id>`；目标元素 `aria-describedby`。 |
| 6 状态 | 隐藏 / 显示。 |
| 7 鼠标 | 悬停 500ms 后显示；移出立即隐藏；按下鼠标立即隐藏。 |
| 8 键盘 | 目标获得键盘焦点时立即显示；失焦 / `Esc` 隐藏。调用方可通过 `onKeyDown` 追加键盘处理（见项 12）。 |
| 9 焦点 | 不获得焦点。 |
| 10～11 | 无。 |
| 12 props | `content: string`；`shortcut?: string`（以 `--text-xs`、70% 透明度追加在文字后）；`placement: 'top' \| 'bottom' \| 'right'`（默认 `top`，空间不足自动翻转）；`tone?: 'default' \| 'error'`；`onKeyDown?: (e: KeyboardEvent<HTMLSpanElement>) => void`（追加键盘处理，与 `Esc` 隐藏共存）；`children`（单个目标元素）。 |
| 13 组合 | Disabled 按钮也必须能触发 Tooltip（用包一层 `<span>` 监听悬停实现）。 |
| 14 现有实现 | 替换 HTML `title` 属性（`grep 'title=' web/src` 中用于提示的全部替换）。 |
| 15 验收 | ①键盘聚焦显示；②Disabled 按钮可显示原因；③不遮挡目标本身。 |
