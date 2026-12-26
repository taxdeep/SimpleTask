# 组件 · MessageBar / Loading / EmptyState / ErrorState

> 必读：[02-Design-Tokens.md](../02-Design-Tokens.md)、[03-Layout-System.md](../03-Layout-System.md) §6、[11-Performance-Requirements.md](../11-Performance-Requirements.md)。

## 反馈渠道总表（唯一来源）

| 情形 | 渠道 | 规则编号 |
|---|---|---|
| 操作成功 | C-TOAST | UI-FB-001 |
| 操作失败（后端返回错误、网络错误） | 页面 C-MESSAGEBAR `error`（Dialog 内的操作 → Dialog 内的 MessageBar） | UI-FB-002 |
| 提交前校验失败 | 字段 / 单元格 Invalid + ActionBar 错误摘要；若错误不属于任何字段（如借贷不平衡）→ MessageBar `error` | UI-FB-003 |
| 页面级持续性提醒（如「本期间已锁定」「账套尚未设置本位币」） | C-MESSAGEBAR `warning` / `info`，不可关闭 | UI-FB-004 |
| 首次加载数据 | C-LOADING（骨架 / 居中形态） | UI-FB-005 |
| 重新加载（筛选变化、操作后刷新） | 保留旧数据 + C-LOADING 覆盖条 | UI-FB-006 |
| 没有数据 | C-EMPTY | UI-FB-007 |
| 加载失败 | C-ERROR（带重试） | UI-FB-008 |
| 需要确认 | C-CONFIRM | UI-FB-009 |

以上每一行都是 MUST。MUST NOT 用其他方式表达这些情形（尤其是：不得用 `alert`、不得把成功信息写进页面正文、不得把错误显示成 Toast）。

## C-MESSAGEBAR · MessageBar

| 项 | 规范 |
|---|---|
| 1 ID | `C-MESSAGEBAR` |
| 2 用途 | 见总表 UI-FB-002/003/004。 |
| 3 禁止用途 | 成功信息；字段级错误；营销 / 引导内容。 |
| 4 尺寸 | UI-LAYOUT-051。 |
| 5 结构 | `<div role="alert">`（`error`）或 `role="status"`（其他）→ 图标（`XCircle` / `AlertTriangle` / `Info`）→ 文字 → 可选动作（`link` 按钮，最多 1 个）→ 可选 `X`。 |
| 6 状态 | tone：`error` / `warning` / `info`（色值 UI-COLOR-032 / 031 / 034）。 |
| 7 鼠标 | 点 `X` 关闭（`dismissible` 时）。 |
| 8 键盘 | `X` 可 Tab 聚焦。出现时不抢焦点（焦点按 UI-KEY-031 移到第一个错误字段，而不是 MessageBar）。调用方可通过 `onKeyDown` 追加键盘处理（见项 12）。 |
| 9 焦点 | 见 8。 |
| 10 校验 | — |
| 11 Loading / Error | — |
| 12 props | `tone`；`children`（文字）；`action?: { label, onClick }`；`dismissible?: boolean`（`error` 默认 `true`，其余默认 `false`）；`onDismiss?`；`onKeyDown?: (e: KeyboardEvent<HTMLDivElement>) => void`（追加键盘处理）。 |
| 13 组合 | 位置与数量规则见 UI-LAYOUT-050～053。后端错误文案沿用 `lib/api.ts` 已有的错误码 → 文案映射，MUST NOT 把原始英文异常或 `String(e)` 直接显示给用户；未映射的错误显示 `ui.error.generic`（「操作失败，请重试。」）并附后端 `message`（若有）。 |
| 14 现有实现 | 替换各页位置不一的 `.error` 块。 |
| 15 验收 | ①所有页面错误出现在同一位置；②出现时 Body 滚动位置不变；③再次提交时旧错误先清除。 |

## C-LOADING · Loading

| 项 | 规范 |
|---|---|
| 1 ID | `C-LOADING` |
| 2 用途 | 表达「数据正在到来」。四种形态，按情形选择，页面不得自创。 |
| 3 禁止用途 | 整页遮罩；阻塞式 spinner 覆盖已有数据；用文字「加载中…」单独占一行（现有写法）。 |
| 4 形态与尺寸 | **`skeleton-table`**（UI-CMP-LOADING-001）：表格首次加载。渲染真实表头 + 8 行占位行（行高 `--row-h`，每格一条高 8px、宽为列宽 60% 的 `--n-200` 圆角条，无闪动动画）。**`center`**（UI-CMP-LOADING-002）：非表格区域首次加载。区域内垂直水平居中：`Loader2` 16px + 文字 `ui.loading`，`--color-text-muted`。**`bar`**（UI-CMP-LOADING-003）：重新加载。在目标区域顶边覆盖一条 2px 高的 `--color-primary` 不确定进度条（左右往返，`1.2s linear infinite`），区域内容保持可见且可滚动但不可编辑。**`inline`**（UI-CMP-LOADING-004）：按钮内、ComboBox 菜单内。`Loader2` 16px（菜单内加文字）。 |
| 5 结构 | 容器 `aria-busy="true"`；`center` / `inline` 带 `role="status"`。 |
| 6 状态 | 延迟显示：`skeleton-table`、`center`、`bar` 在请求开始 **200ms 后**才显示（200ms 内返回则完全不显示），显示后至少保持 300ms，避免闪烁。 |
| 7～10 | 无交互。 |
| 11 | 超过 10 秒仍未返回：`center` 形态的文字改为 `ui.loading.slow`（「仍在加载…」）；不自动取消请求。 |
| 12 props | `variant: 'skeleton-table' \| 'center' \| 'bar' \| 'inline'`；`columns?`（skeleton 用，取真实列定义）；`label?`。 |
| 13 组合 | C-DATAGRID / C-EDITGRID 通过自身的 `loading` prop 使用，页面不直接渲染 skeleton。 |
| 14 现有实现 | 替换 `App.tsx` 的 `<div className="center">加载中…</div>` 及各页同类文字。 |
| 15 验收 | ①快速响应（<200ms）不出现任何 loading 视觉；②骨架行高与真实行高一致，数据到达时表头与列宽不变（无布局位移）；③重新加载时旧数据保持可见。 |

## C-EMPTY · EmptyState

| 项 | 规范 |
|---|---|
| 1 ID | `C-EMPTY` |
| 2 用途 | 列表 / 表格 / 面板没有任何数据，或筛选后无匹配。 |
| 3 禁止用途 | 加载中（用 C-LOADING）；出错（用 C-ERROR）。不使用插画、大图标、大号标题。 |
| 4 尺寸 | **表格内**：表头保留，表体区域内居中显示，上下内边距 `--space-6`；一行主文字 `--text-base` `--color-text-secondary` + 可选一行次文字 `--text-sm` `--color-text-muted` + 可选一个 `secondary` 按钮（`size="sm"`），行间距 `--space-2`。**行内形态**（ComboBox 菜单、小面板）：单行文字 `--text-sm` `--color-text-muted`，高 `--menu-item-h`。 |
| 5 结构 | `<div class="empty">` → 文字 → 可选按钮。无图标。 |
| 6 状态 | 两种文案情形 MUST 区分：`none`（本来就没有数据：文案说明这里会出现什么 + 如何创建，可带「新建」按钮）与 `filtered`（有数据但被筛选掉：文案 `ui.empty.filtered` + 「清除筛选」按钮）。 |
| 7～11 | 按钮行为同 C-BUTTON。 |
| 12 props | `kind: 'none' \| 'filtered'`；`title: string`；`description?`；`action?: { label, onClick }`；`inline?: boolean`。 |
| 13 组合 | 由 C-DATAGRID 的 `empty` prop 渲染；页面文档为每个表格给出 `none` 文案的 i18n key。 |
| 14 现有实现 | 替换 `<td colSpan className="muted">` 与 `.empty`。v0.42 起表格内用 `components/EmptyRow.tsx`（包着本组件）；操作失败用 `components/ActionError.tsx`；整页出错由 `ui/ErrorBoundary.tsx` 接住。 |
| 15 验收 | ①空表保留表头；②筛选无结果时出现「清除筛选」；③无插画。 |

## C-ERROR · ErrorState

| 项 | 规范 |
|---|---|
| 1 ID | `C-ERROR` |
| 2 用途 | 某个区域的数据**加载失败**，区域无内容可显示。 |
| 3 禁止用途 | 操作失败（提交 / 删除失败用 MessageBar，页面内容保留）。 |
| 4 尺寸 | 同 C-EMPTY 表格内形态；主文字前带 16px `XCircle`（`--color-error`）。 |
| 5 结构 | `<div role="alert">` → 图标 + 主文字（`ui.error.load`：「无法加载数据」）→ 次文字（映射后的错误文案）→ `secondary` 按钮「重试」（`ui.action.retry`）。 |
| 6 状态 | 重试中：按钮 Loading。 |
| 7 鼠标 | 点重试重新请求。 |
| 8 键盘 | 重试按钮可聚焦；出现时不抢焦点。调用方可通过 `onKeyDown` 追加键盘处理（见项 12）。 |
| 9～11 | — |
| 12 props | `message?: string`；`onRetry: () => void`；`retrying?: boolean`；`inline?: boolean`；`forbidden?: boolean`（403 无权限，默认 `false`）；`onKeyDown?: (e: KeyboardEvent<HTMLDivElement>) => void`（追加键盘处理）。 |
| 13 组合 | `forbidden` 为 `true`（403 无权限）情形：主文字改为 `ui.error.forbidden`（「没有权限查看此内容」），不显示重试按钮。401 由 `App.tsx` 现有逻辑回到登录页，保持。 |
| 14 现有实现 | 现有页面多为 `.catch(() => {})` 静默吞掉或 `setError(String(e))`。迁移时：**主数据区**的加载失败 MUST 显示 C-ERROR；辅助数据（如下拉选项）加载失败 → 对应选择器显示错误行（C-COMBOBOX 项 11）。 |
| 15 验收 | ①断网刷新页面：每个数据区显示 C-ERROR 与重试；②重试成功后恢复正常；③403 不显示重试。 |
