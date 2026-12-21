# T-ALLOC · 收付款与核销页模板

> **已被取代**：应收 / 应付业务线中的收付款页改用 [T-DOC.md](T-DOC.md) §8（核销一体化，DD-BL-02）。本模板不再有使用者，仅作为现有行为（候选单据逻辑、自动分配算法、撤销核销）的参考，新页面文档按需引用其中的条目。

> 必读：[03-Layout-System.md](../03-Layout-System.md)、[05-Data-Grid.md](../05-Data-Grid.md) §0 与 §A、[components/03-accounting-inputs.md](../components/03-accounting-inputs.md)、[components/05-document.md](../components/05-document.md)、[07-Action-System.md](../07-Action-System.md)、[09-Accounting-Display.md](../09-Accounting-Display.md)。
> 本模板中出现的中文按钮名仅为示意；实际文案一律取现有 `alloc.*` key 的现有译文（UI-ACC-041）。
> 现有业务流程（**保持不变**）：先过账一张收款 / 付款（单号、往来单位、日期、金额）；过账时可直接应用到「刚过账的那张发票 / 账单」；未用完的余额再逐张核销到未结清单据；已核销的分配可以逐条取消。核销规则由后端裁决，前端的检查只为解释按钮状态（现有 `AllocationPanel` 的逻辑原样保留）。

## 1. 结构

```
├ Body（左右两栏，间距 --section-gap）───────────────────────────────────────┤
│ ┌ 左栏 Panel (--side-panel-w) ─┐ ┌ 右栏 (flex 1, min 600) ───────────────┐ │
│ │ 收款单            [+ 新建]   │ │ 【模式 NEW：登记收款】                  │ │
│ │ ─────────────────────────── │ │ Panel: C-DOCHEADER                     │ │
│ │ 单号   客户    未核销  状态  │ │  单号│客户│日期│金额│币种               │ │
│ │ RCPT-9 ACME   200.00 部分   │ │  ⓘ 将直接应用到发票 INV-001            │ │
│ │ RCPT-8 Bolt     0.00 已核销 │ │ Panel fill: C-EMPTY「过账后可在此核销」 │ │
│ │ …（滚动）                   │ │─────────────────────────────────────────│ │
│ │                             │ │ 【模式 ALLOC：核销已过账的收款】         │ │
│ │                             │ │ 摘要条: RCPT-9 · ACME · 金额 · 已核销 · 未核销│
│ │                             │ │ Panel fill「待核销单据」C-DATAGRID      │ │
│ │                             │ │  单号│客户│日期│到期│未收│本次核销[____] │ │
│ │                             │ │ Panel「已核销记录」C-DATAGRID（高度固定）│ │
│ │                             │ │  单号│日期│金额│取消核销                │ │
│ └─────────────────────────────┘ └─────────────────────────────────────────┘ │
├ ActionBar ─────────────────────────────────────────────────────────────────┤
│ NEW  :                                                [清空] [过账收款]     │
│ ALLOC: [自动填入] [清除输入]  本次 150.00 · 剩余 50.00   [关闭] [确认核销]   │
├ StatusBar ─────────────────────────────────────────────────────────────────┤
```

## 2. 规则

| 编号 | 级别 | 规则 |
|---|---|---|
| UI-TPL-ALLOC-001 | MUST | 两种模式：`NEW`（默认；左栏无 Current 行）与 `ALLOC`（左栏 Current 行 = 正在核销的收付款单）。切换方式：点击 / ↑↓ 选中左栏一行 → `ALLOC`；点击左栏标题栏「新建」、`Alt+N`、或 ActionBar「关闭」→ `NEW`。 |
| UI-TPL-ALLOC-002 | MUST | 左栏：C-PANEL（标题 = 收款单 / 付款单，标题栏右侧 `新建` 按钮 `size="sm"` `secondary` 带 `Plus`）+ C-DATAGRID。列由页面文档定义。默认排序：日期降序。状态为 `void` 的行 Muted 且不可进入 `ALLOC`（选中时右栏显示 C-EMPTY 行内文案 `alloc.voided`）。左栏上方不设 Toolbar；左栏列表的文本过滤由页面 `?q=` 驱动（全局搜索跳转时生效），本模板内不提供 SearchBox；`q` 非空时左栏标题栏在标题后显示 `link` 按钮「清除筛选」（`search.clear`），点击清除 `q`。 |
| UI-TPL-ALLOC-003 | MUST | `NEW` 模式右栏：上方一个 C-PANEL 内放 C-DOCHEADER（字段由页面文档定义；其中「币种」字段绑定的是与同路由发票 / 账单录入**共用的同一个页面级币种状态**，这是现有代码的事实，MUST NOT 拆成两个状态，见 DD-030）与一行提示（存在「可直接应用的单据」时显示，`--text-sm`，`Info` 图标 + 现有文案 `alloc.applyTo`）；下方 `fill` 的 C-PANEL 显示 C-EMPTY。单据头最后一个字段按 `Enter` → 焦点到 ActionBar 主按钮。 |
| UI-TPL-ALLOC-004 | MUST | `ALLOC` 模式右栏自上而下：①**摘要条**（高 `--toolbar-h`，C-PANEL 无内边距内的一行；内容：单号（600）· 往来单位 · `金额 {amount} {currency}` · `已核销 {x}` · `未核销 {y}`，各段 ` · ` 分隔，金额按 UI-ACC-001）；②「待核销单据」C-PANEL（`fill`，C-DATAGRID，最后一列为行内 C-MONEY「本次核销」—— 这是 C-DATAGRID 项 3 允许的单一行内控件）；③「已核销记录」C-PANEL（固定高度 = 标题栏 + 表头 + 4 行，超出内部滚动；无记录时显示 C-EMPTY 行内形态）。 |
| UI-TPL-ALLOC-005 | MUST | 「待核销单据」的候选范围、排序与现有 `candidates` 逻辑一致（同币种、余额 > 0、往来单位相同或一方为空；优先单据置顶，其后按到期日 / 日期、单号升序）。优先单据行（`preferDocId`）用 UI-STATE-005 背景标出（现有两个页面都没有传 `preferDocId`，因此本期不会出现优先行；保持不传，见 OQ-21）。 |
| UI-TPL-ALLOC-006 | MUST | 「本次核销」输入：C-MONEY（`maxDecimals=2`，不允许负数）。键盘：`↑` `↓` 在各行的该输入之间移动；`Enter` 移到下一行的该输入，最后一行 `Enter` → 焦点到 ActionBar 主按钮；`=` 键 或 **双击** → 填入 `min(该单余额, 剩余可分配 + 本格现值)`（现有双击逻辑，增加键盘等价键）。超过该单余额 → Invalid + Tooltip `alloc.overBalance`（现有）。 |
| UI-TPL-ALLOC-007 | MUST | ActionBar（`ALLOC`）：左组 `alloc.auto`（现有译文「按到期日自动分配」，`secondary`，`Alt+A`；Disabled 条件沿用现有：提交中 / 未核销 ≤ 0 / 无候选）→ `alloc.clear`（现有译文「清空」）。提示区：`本次 {entered} · 剩余 {left}`（`left < 0` 时 `tone="error"` 并显示现有文案 `alloc.overTotal`）。右组：`关闭`（回到 `NEW`）→ `确认核销`（`alloc.confirm`，primary）。主按钮 Disabled 条件沿用现有 `canSubmit`（本次合计 > 0、剩余 ≥ 0、无非法输入、非提交中），`disabledReason` 分别为 `alloc.reason.none`「请先输入本次核销金额」/ `alloc.overTotal` / `alloc.overBalance` —— 这是 UI-BUTTON-021 ③ 的状态性前提。 |
| UI-TPL-ALLOC-008 | MUST | ActionBar（`NEW`）：右组 `清空` → 过账主操作。两种模式的 ActionBar 内容不同属于模板定义的模式切换，是 UI-BUTTON-033 的例外（DD-022）；两种模式下主按钮都在最右且右边缘位置相同。 |
| UI-TPL-ALLOC-009 | MUST | 过账成功后（保持现有流程）：Toast（现有成功文案）；左栏刷新；若该单仍有未核销余额 → 自动选中该单进入 `ALLOC` 并执行一次自动填入（现有 `autoFill`），焦点到第一行「本次核销」；否则留在 `NEW`、表单重置、焦点回单据头第一个字段。 |
| UI-TPL-ALLOC-010 | MUST | 确认核销成功后：Toast（`alloc.done` + 金额 + 币种）；清空本次输入；摘要条、两张表、左栏随刷新更新（保留滚动与 Current 行）；若未核销余额变为 0 → 自动回到 `NEW`。 |
| UI-TPL-ALLOC-011 | MUST | 撤销核销：已核销记录行内 `link` 按钮（文案 `alloc.remove`，现有译文「撤销」；`danger` 文字色）；C-CONFIRM（07 §5）；成功后同 010 的刷新。 |
| UI-TPL-ALLOC-012 | MUST | 模式切换时的脏检查：`NEW` 模式单据头有输入、或 `ALLOC` 模式存在未提交的「本次核销」输入 → 切换前走 UI-BUTTON-051。 |

## 3. 焦点顺序

`NEW`：初始焦点 = 单据头第一个字段 → 其余字段 → ActionBar（清空 → 过账）→ 左栏「新建」→ 左栏列表。
`ALLOC`：进入时焦点 = 第一行「本次核销」→ 各行「本次核销」→ 已核销记录的「取消核销」→ ActionBar（自动填入 → 清除输入 → 关闭 → 确认核销）→ 左栏。
`F6` 区域：左栏列表 → 右栏主区 → ActionBar。

## 4. 响应式

| 视口宽 | 表现 |
|---|---|
| ≥ 1280 | 两栏并排。 |
| 1024–1279 | 左栏宽度减为 280px，并隐藏页面文档标记为「窄屏隐藏」的列（保留：单号、未核销、状态）。 |
| 高 < 720 | 「已核销记录」固定高度减为 标题栏 + 表头 + 2 行。 |

## 5. 状态

左栏：同 T-LIST §5（空文案由页面文档提供）。
右栏 `NEW`：就绪 / 提交中（字段只读，主按钮 Loading）/ 失败（MessageBar，内容保留）。
右栏 `ALLOC`：加载已核销记录中（该面板 `skeleton-table`）/ 无候选单据（「待核销单据」C-EMPTY，文案 `alloc.noOpen`；往来单位为空时在其上方加现有提示 `alloc.noParty`）/ 提交中 / 失败。

## 6. 使用的组件

C-PAGE、C-TABS、C-PANEL、C-DATAGRID、C-DOCHEADER、C-FIELD、C-INPUT、C-DATEPICKER、C-CUSTOMER / C-VENDOR、C-MONEY、C-CURRENCY、C-BADGE、C-ACTIONBAR、C-BUTTON、C-CONFIRM、C-TOAST、C-MESSAGEBAR、C-EMPTY、C-ERROR、C-LOADING。

## 7. 验收

1. 全键盘：登记一笔收款 → 自动进入核销 → `Enter` 逐行确认 → 最后一行 `Enter` → `Enter` 确认核销。
2. 「本次合计 / 剩余」随输入即时更新且与 `toUnits` 精确一致（0.1 + 0.2 = 0.30）。
3. 超额输入：该格标红，主按钮 Disabled 且 Tooltip 说明原因。
4. 核销 / 取消核销后，左栏的未核销金额与状态徽标同步更新，滚动位置不变。
5. 提交给 `allocate` / `unallocate` / 过账 API 的请求体与改造前一致。
6. AR 与 AP 两个页面截图叠加：除名词外布局完全重合（UI-ACC-042）。
