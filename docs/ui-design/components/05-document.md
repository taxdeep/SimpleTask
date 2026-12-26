# 组件 · DocumentLayout / DocumentHeader / TotalsPanel / ActionBar / StatusBadge / Panel

> 必读：[02-Design-Tokens.md](../02-Design-Tokens.md)、[03-Layout-System.md](../03-Layout-System.md)、[07-Action-System.md](../07-Action-System.md)、[09-Accounting-Display.md](../09-Accounting-Display.md)。

## C-DOCLAYOUT · DocumentLayout

| 项 | 规范 |
|---|---|
| 1 ID | `C-DOCLAYOUT` |
| 2 用途 | 单据录入界面的骨架：单据头 + 明细表格 + 汇总区，占满 Body；配合 ActionBar。用于 T-TXN、T-JOURNAL，以及嵌在 Tab 面板内的批量录入（银行交易）。 |
| 3 禁止用途 | 不用于主数据编辑（T-MASTER）与设置（T-SETTINGS）。 |
| 4 尺寸 | 占满父容器高度；三段纵向 flex：Header（`flex: none`）、Grid（`flex: 1 1 0; min-height: calc(var(--header-row-h) + 3 * var(--row-h) + var(--header-row-h))`）、Footer（`flex: none`，高度 = TotalsPanel 高度，无 TotalsPanel 时不渲染）。段间距 0，用 1px `--color-border` 分隔。 |
| 5 结构 | 一个 C-PANEL（无内边距）包住三段：`<DocumentHeader>` / `<EditGrid>` / `<footer>`（左：备注类字段或提示，右：`<TotalsPanel>`）。 |
| 6 状态 | `mode: 'edit' \| 'readonly'`。`readonly` 时把所有子控件设为 Read-only（不是 Disabled），表格不显示尾部空行与删除列。本期所有实例都是 `edit`（系统没有查看已过账单据的界面，见 OQ-02）。 |
| 7 鼠标 | 无自身行为。 |
| 8 键盘 | `F6` / `Shift+F6` 在 Header ↔ Grid ↔ ActionBar 之间循环移动焦点（UI-KEY-013）。调用方可通过 `onKeyDown` 追加键盘处理（见项 12）。 |
| 9 焦点 | 页面打开时初始焦点 = 页面文档指定的字段（默认 Header 第一个可编辑字段）。 |
| 10 校验 | 汇集子区域的错误数给 ActionBar 显示（UI-LAYOUT-073）。 |
| 11 Loading / Error | 选项数据（科目、往来单位等）首次加载期间：整个 DocumentLayout 显示 C-LOADING 骨架形态；加载失败：C-ERROR（带重试）。提交中：Header 与 Grid 变为 Read-only，ActionBar 主按钮 Loading。 |
| 12 props | `header: ReactNode`；`grid: ReactNode`；`footerLeft?: ReactNode`；`totals?: ReactNode`；`mode`；`busy?: boolean`；`onKeyDown?: (e: KeyboardEvent<HTMLDivElement>) => void`（追加键盘处理）。 |
| 13 组合 | 放在 Body（或 tabpanel）中且是唯一子元素。 |
| 14 现有实现 | 替换 `.card.entry-card` / `.entry-doc` 结构。 |
| 15 验收 | ①任何行数下 Header 与 Footer 位置不动，只有 Grid 内部滚动；②视口高 600px 时 Grid 至少显示 3 行；③`busy` 时不可编辑。 |

## C-DOCHEADER · DocumentHeader

| 项 | 规范 |
|---|---|
| 1 ID | `C-DOCHEADER` |
| 2 用途 | 单据头字段区：一组上置标签的 C-FIELD，横向排列自动换行。 |
| 3 禁止用途 | 不放按钮；不放明细；不放合计。 |
| 4 尺寸 | 内边距 `--panel-pad`；字段水平间距 `--field-gap-x`、换行后垂直间距 `--field-gap-y`；背景 `--color-surface`。字段宽度取 UI-SIZE-050～055；最多允许换成 2 行（1280px 宽时），页面文档 MUST 给出 1024 / 1280 / 1920 三档下的换行结果。 |
| 5 结构 | `<div class="doc-header" role="group" aria-label>` → 多个 `<Field layout="top">`。字段顺序固定为（存在的才出现）：**单据号 → 往来单位 → 单据日期 → 到期日 → 币种 → 汇率 → 参考 / 摘要**。页面文档可声明例外。 |
| 6 状态 | `readOnly`：所有字段 Read-only。 |
| 7 鼠标 | 无。 |
| 8 键盘 | Tab 顺序 = DOM 顺序。最后一个字段按 `Tab` → 焦点进入明细表格第 1 行第 1 个可编辑单元格（自然 Tab 序即可实现）。任一字段按 `Enter` → 移到下一个字段（等同 Tab；最后一个字段进入表格）。菜单打开的 ComboBox / Select 中 `Enter` 先用于选中。调用方可通过 `onKeyDown` 追加键盘处理（见项 12）。 |
| 9 焦点 | 见 8。 |
| 10 校验 | 字段错误：控件 Invalid + Tooltip 文案（C-FIELD `layout="top"` 规则），并计入 ActionBar 错误摘要。 |
| 11 Loading / Error | 由 C-DOCLAYOUT 统一处理。 |
| 12 props | `children: Field[]`；`readOnly?`；`ariaLabel`；`onKeyDown?: (e: KeyboardEvent<HTMLDivElement>) => void`（追加键盘处理）。 |
| 13 组合 | 只作为 C-DOCLAYOUT 的 `header`。 |
| 14 现有实现 | 替换 `.entry-head` + `.fld`。 |
| 15 验收 | ①Enter 逐字段前进并最终进入表格；②出现字段错误时高度不变；③换行结果与页面文档一致。 |

## C-TOTALS · TotalsPanel

| 项 | 规范 |
|---|---|
| 1 ID | `C-TOTALS` |
| 2 用途 | 单据底部的金额汇总：小计 / 税额 / 合计；或 借方合计 / 贷方合计 / 差额；或 对账的各项余额。 |
| 3 禁止用途 | 不放可编辑字段；不放按钮。 |
| 4 尺寸 | 宽 `--totals-w`，贴 C-DOCLAYOUT Footer 右侧；内边距 `--space-2` `--panel-pad`；每行高 20px，行间距 `--space-0-5`；标签左对齐 `--text-sm` `--color-text-secondary`，数值右对齐 `--text-base` + UI-FONT-002；**最终合计行**：上方 1px `--color-border-strong` 分隔，标签与数值 `--text-md`、字重 700；币种代码紧跟在最终合计数值之后（间距 `--space-1`，`--text-sm` `--color-text-secondary`）。 |
| 5 结构 | `<dl>`：每行 `<dt>` 标签 + `<dd>` 数值。行由页面文档按顺序定义。 |
| 6 状态 | 每行可带 `tone`: `default` / `success`（平衡、差额为 0）/ `error`（不平衡）/ `muted`（暂不可用，值显示「—」）。`error` / `success` 行数值前带 16px 图标（`XCircle` / `CheckCircle2`）—— MUST NOT 只用颜色表达。 |
| 7 鼠标 | 数值可选中复制。 |
| 8 键盘 | 不可聚焦。 |
| 9 焦点 | 无。 |
| 10 校验 | 无。 |
| 11 Loading / Error | 数值来自前端对当前录入的即时汇总（用 `lib/money.ts`）；来自后端的值未到达时显示「—」。 |
| 12 props | `rows: Array<{ id; label; value: string; tone?; grand?: boolean }>`；`currency?: string`。 |
| 13 组合 | 数值宽度变化不得推动布局：面板宽度固定，数值过长时面板向左扩展（`min-width: --totals-w; width: max-content`），不得省略。 |
| 14 现有实现 | 替换 `.entry-actions .totals`。 |
| 15 验收 | ①金额格式符合 UI-ACC-001；②不平衡时有图标 + 红色；③13 位整数金额完整显示。 |

## C-ACTIONBAR · ActionBar

| 项 | 规范 |
|---|---|
| 1 ID | `C-ACTIONBAR` |
| 2 用途 | 页面底部固定的操作条（UI-LAYOUT-070）。 |
| 3 禁止用途 | 不放筛选、不放导航链接、不放输入控件。 |
| 4 尺寸 | UI-LAYOUT-070。 |
| 5 结构 | `<div role="toolbar" aria-label>` → `left` 插槽 → `hint` 区（`flex: 1`，文字居左，单行省略）→ `right` 插槽。 |
| 6 状态 | 由内部按钮体现。 |
| 7 鼠标 | — |
| 8 键盘 | 内部按钮按 DOM 顺序进入 Tab 序列（左组 → 右组）。页面快捷键见 07。调用方可通过 `onKeyDown` 追加键盘处理（见项 12）。 |
| 9 焦点 | `F6` 到达 ActionBar 时聚焦主按钮。 |
| 10 校验 | `hint` 区按 UI-LAYOUT-073 显示错误摘要。 |
| 11 Loading / Error | 提交中：主按钮 `loading`，其余按钮 Disabled（`disabledReason = t('ui.action.busy')`）。 |
| 12 props | `left?: ReactNode`；`right: ReactNode`；`hint?: { tone: 'error' \| 'warning' \| 'muted'; text: string }`；`onKeyDown?: (e: KeyboardEvent<HTMLDivElement>) => void`（追加键盘处理）。 |
| 13 组合 | 按钮集合与顺序 MUST 用 07 的标准定义（`ui/actions.ts` 导出的构造函数），页面不得手写顺序。 |
| 14 现有实现 | 替换 `.entry-actions`。 |
| 15 验收 | ①按钮顺序符合 UI-BUTTON-030；②提交中不可重复提交；③任何状态下按钮位置不变。 |

## C-BADGE · StatusBadge

| 项 | 规范 |
|---|---|
| 1 ID | `C-BADGE` |
| 2 用途 | 显示记录的状态（单据状态、核销状态、期间状态、对账状态、启用 / 停用、角色）。 |
| 3 禁止用途 | 不可点击；不用于计数；不用于普通标签分类以外的装饰。 |
| 4 尺寸 | 高 18px；左右内边距 `--space-1-5`；`--text-xs`，字重 600；圆角 `--radius-sm`；边框 1px。最小宽度：无；文字不换行。 |
| 5 结构 | `<span class="badge badge--{tone}">文字</span>`。无图标、无圆点。 |
| 6 状态 | tone 五种（文字 / 背景 / 边框）：`success` = UI-COLOR-030；`warning` = UI-COLOR-031；`error` = UI-COLOR-032；`info` = UI-COLOR-034；`neutral` = `--color-neutral-badge` / `--color-neutral-badge-bg` / `--color-border`。 |
| 7～11 | 无交互、无校验、无 Loading。 |
| 12 props | `tone`；`children`（文字）。业务封装：`DocStatusBadge({status})`、`AllocStatusBadge({status, amount, unallocated})`（保持现有判定逻辑）、`PeriodStatusBadge`、`ActiveBadge`。状态 → tone / 文案的映射表唯一来源是 UI-ACC-040。 |
| 13 组合 | 表格的状态列；PageHeader 标题旁。同一单元格只放一个徽标。 |
| 14 现有实现 | **已完成（v0.42）**：`ui/Badge.tsx`，旧文件已删除。原计划：改造 `components/StatusBadge.tsx`（保留 `switch` 与 BigInt 判定逻辑），样式类 `.badge-ok/.badge-warn/.badge-info/.badge-muted` 换成 tone；补上未定义的 `.badge` 用法。 |
| 15 验收 | ①映射与 UI-ACC-040 一致；②中英文下均不换行；③五种 tone 色值正确。 |

## C-PANEL · Panel

| 项 | 规范 |
|---|---|
| 1 ID | `C-PANEL` |
| 2 用途 | Body 内的一个有边框分区（UI-LAYOUT-063）。 |
| 3 禁止用途 | 不嵌套；不用作可点击卡片；不加阴影。 |
| 4 尺寸 | UI-LAYOUT-063。可选标题栏：高 `--toolbar-h`，左右内边距 `--panel-pad`，下边框 `--color-border`，左侧 `h2` 标题，右侧可放 1～2 个 `size="sm"` 按钮。 |
| 5 结构 | `<section aria-labelledby>` → 可选标题栏 → 内容。 |
| 6 状态 | 无。 |
| 7～11 | 无。 |
| 12 props | `title?: string`；`actions?: ReactNode`；`padding: 'default' \| 'none'`（放表格时用 `none`）；`fill?: boolean`（`flex: 1; min-height: 0`，内容自身滚动）；`children`。 |
| 13 组合 | 表格放进 Panel 时 `padding="none"`，表格自身不再画外边框。 |
| 14 现有实现 | 替换 `.card`。 |
| 15 验收 | 无阴影、圆角 4px、边框 1px。 |
