# 09 · Accounting Display（会计数据显示规则）

> **总则（UI-ACC-000，MUST）**：界面只负责**显示与录入**。金额、汇率、税额、本位币金额、单据状态、余额的**计算与判定一律来自后端返回值或现有 `web/src/lib/` 的函数**；实现本规范时 MUST NOT 修改任何现有的计算、取整、换算、状态判定逻辑，也 MUST NOT 在界面层新增此类逻辑。发现现有逻辑疑似有误时，记录到 [14-Design-Decisions.md](14-Design-Decisions.md) §2「待确认」，不得顺手修改。
>
> 唯一允许的计算方式变更：把界面上用浮点数做的**显示用合计**（`parseFloat` / `parseAmount` 求和）改为 `lib/money.ts` 的精确整数运算（`toUnits` / `sumUnits` / `fmtUnits`）。这不改变提交给后端的任何值（见 DD-012）。

## 1. 金额格式

| 编号 | 级别 | 规则 | 验收 |
|---|---|---|---|
| UI-ACC-001 | MUST | 金额显示：千分位逗号 + 固定 2 位小数，`fmtUnits(toUnits(s))`。例：`1,234.50`。两种界面语言格式相同。所有金额应用 UI-FONT-002 并右对齐。 | 页面上不存在未格式化的金额（如 `1234.5`、`1050.0000`）。 |
| UI-ACC-002 | MUST | 负数：前置半角减号 `-1,234.50`。MUST NOT 用括号、红字代替减号、或尾随 `CR` / `DR`。 | — |
| UI-ACC-003 | MUST | 零与空值：<br>① **借方 / 贷方 / 存入 / 支出**这类成对的方向列：值为 0 或空 → 显示**空白**（报表中同样适用；现有报表在这些列显示 `0.00`，改为空白属于显示变更，见 DD-015）。<br>② 合计行、小计行、TotalsPanel、余额列、单一金额列（合计、已付、未付、金额）：0 → 显示 `0.00`。<br>③ 值不存在 / 不适用（null、未加载、该行不适用此列）→ 显示 `—`（U+2014，`--color-text-muted`，与列同向对齐）。<br>④ 可编辑单元格与输入框的空值 → 空白（不显示 `0.00`，不用 placeholder）。 | — |
| UI-ACC-004 | MUST | 负数着色：**仅**在以下位置用 `--color-negative`：差额 / 未平衡金额、余额列（余额为负时）、净额列（如损益表净利润为负）、对账差额。交易金额本身（发票金额、付款金额、借贷发生额）为负时不着色。正数永不着色（不用绿色表示正数）。 | — |
| UI-ACC-005 | MUST | 数量：`fmtUnits(toUnits(s), d)`，`d` = 实际小数位数（0～4）。单价：最少 2 位、最多 4 位小数。百分比（税率）：按后端返回的字符串原样加 `%`，不重新计算。 | — |
| UI-ACC-006 | MUST | 后端返回的金额字符串可能带 4 位小数（`NUMERIC(20,4)`）。显示统一 2 位（`fmtUnits` 的四舍五入规则：half away from zero，现有实现）。**例外**：若某值的第 3、4 位小数不为 0（如单价 `0.1250`），在允许 4 位的列（单价、数量）显示全部有效位；在 2 位金额列显示四舍五入值，并在单元格 Tooltip 给出完整值。 | — |
| UI-ACC-007 | MUST NOT | 不得在界面上对金额做「万 / K / M」缩写；不得省略小数；不得用科学计数法。 | — |

## 2. 币种与汇率

| 编号 | 级别 | 规则 |
|---|---|---|
| UI-ACC-010 | MUST | **币种与金额分开显示**：金额单元格 / 输入框内只有数字。币种通过以下方式之一表达（按优先级）：①独立的「币种」列 / 字段，位于金额**之前**；②整张表同币种时，写在列标题里：`金额 (CAD)`；③TotalsPanel 最终合计后的币种代码（C-TOTALS 项 4）。MUST NOT 使用货币符号（`$`、`¥`、`CA$`）。 |
| UI-ACC-011 | MUST | **交易币种与本位币区分**：凡同时出现两种金额处，交易币种金额在前、本位币金额在后，本位币列标题带「本位币」字样与代码（`本位币金额 (CAD)`），且本位币列为 Calculated 样式（UI-STATE-003）。本期界面中只有后端返回本位币金额的地方才显示（现有界面没有任何页面同时显示两者；P-JOURNAL 的本位币金额见 OQ-08，本期**不显示**本位币列）。 |
| UI-ACC-012 | MUST | **汇率方向**：全系统统一为「1 单位外币 = x 单位本位币」。界面上凡出现汇率处，就近给出方向说明：表单用 C-RATE 的说明文字 `1 USD = ? CAD`；表格列标题 Tooltip 用 `acc.rate.hint`（「1 单位该行币种 = 多少本位币」）。实现前 MUST 以后端为准核对方向；当前前端把用户输入的 `rate` 原样提交，方向由后端解释 —— 若与本条不符，按 OQ-09 处理，MUST NOT 在前端取倒数。 |
| UI-ACC-013 | MUST | **汇率精度**：显示规则见 C-RATE 项 10（最少 4 位、最多 10 位小数）。MUST NOT 截断后端返回的汇率。 |
| UI-ACC-014 | MUST | 本位币来源：`company.base_currency`（账套设置）。界面中 MUST NOT 写死 `'CAD'`（现有 `DashboardPage`、`ArPage`、`ApPage`、`LedgerPage` 的默认币种初始值 `'CAD'` 改为取账套本位币；这是显示 / 默认值来源的修正，不改变提交逻辑）。本位币尚未加载时币种字段为空并处于 Loading。 |
| UI-ACC-015 | MUST | 不同币种的金额 MUST NOT 相加显示。列表合计行在行内币种不一致时，该合计格显示 `—` 并带 Tooltip `acc.mixedCurrency`（「含多种币种，不合计」）。 |

## 3. 借贷与报表

| 编号 | 级别 | 规则 |
|---|---|---|
| UI-ACC-016 | MUST | 借方列永远在贷方列**左侧**，两列等宽（默认 128px），标题为 `借方` / `贷方`（EN：`Debit` / `Credit`），右对齐。同一行借贷都非 0 时两格都显示（不合并为净额）。 |
| UI-ACC-017 | MUST | **凭证平衡显示**（P-JOURNAL 的 TotalsPanel）：三行 —— `借方合计`、`贷方合计`、`差额`（= 借 − 贷）。差额 = 0：`tone="success"`，显示 `0.00` + `CheckCircle2` + 文案 `acc.balanced`（已平衡）。差额 ≠ 0：`tone="error"`，显示带符号的差额 + `XCircle` + 文案 `acc.unbalanced`（未平衡）。判定用整数运算：`sumUnits(debits) === sumUnits(credits)`（现有代码的 `Math.abs(d - c) < 0.005` 改为此判定，属于 UI-ACC-000 允许的显示层修正；过账与否仍由后端裁决）。 |
| UI-ACC-018 | MUST | 余额列（单列带符号）：标题 `余额`；正负号的含义沿用现有各页面的算法（如 `netUnits` = 借 − 贷），不改变。 |
| UI-ACC-019 | MUST | 报表中的科目：`代码` 列（`type="code"`，宽 96px）+ `名称` 列（flex）。计算行（`Computed`）代码列为空，名称取 `t('report.computed.<key>')`（现有逻辑）。 |
| UI-ACC-020 | MUST | 报表行型样式（C-DATAGRID `rowKind`）：`heading`（分组标题：600，背景 `--color-surface-alt`，金额格空白）；`data`（常规）；`subtotal`（600，上边 1px `--color-border-strong`）；`total`（700，上边 1px `--color-border-strong` + 下边 `3px double --color-border-strong`）；计算行（`Computed`）：正体、文字 `--color-text-secondary`、背景 `--color-surface-calc`。 |
| UI-ACC-021 | MUST | 报表平衡校验结果（试算平衡借贷相等、资产 = 负债 + 权益）沿用现有判定，显示在报表合计行下方的状态行：平衡 → `success` 徽标 + 文案；不平衡 → C-MESSAGEBAR `error`（不可关闭）并给出差额。 |

## 4. 税额与单据合计

| 编号 | 级别 | 规则 |
|---|---|---|
| UI-ACC-022 | MUST | 单据金额层次的固定顺序与标签：`小计`（Subtotal，税前）→ `税额`（Tax）→ `合计`（Total，含税）→（仅列表 / 核销处）`已付 / 已收`（Paid）→ `未付 / 未收`（Balance）。key：`doc.subtotal`、`doc.total`、`doc.owing` 为现有 key；`doc.taxAmount` 为新增；「已收」用现有 `doc.paid`（译文「已收」），AP 侧「已付」用现有 `ap.paid`，MUST NOT 在 AP 页面使用 `doc.paid`。 |
| UI-ACC-023 | MUST | **录入中的税额**：税额由后端在过账时计算，前端当前不计算、不预览税额（现有行为）。因此 P-AR-INVOICE / P-AP-BILL 录入时的 TotalsPanel：`小计` = 各行 数量 × 单价 之和（现有前端算法，改用精确运算）；`税额` 行 `tone="muted"` 显示 `—` 并带 Tooltip `acc.taxOnPost`（「税额在过账时由系统计算」）；`合计` 行同样显示 `—`。过账成功后 Toast 显示后端返回的含税合计。MUST NOT 在前端按税率自行计算税额（见 OQ-12）。 **业务线**：阶段 BL-3 起业务线录入页按 UI-BL-054 用后端预览显示税额，本条对业务线不再适用（BL-1、BL-2 期间仍按本条显示 `—`）。 |
| UI-ACC-024 | MUST | 行金额（数量 × 单价）是 Calculated 列，用 `toUnits` 精确计算：`amountUnits = qtyUnits * priceUnits / 10000n`，按「half away from zero」取整到 2 位后显示（与 `fmtUnits` 一致）。这只是显示值，提交给后端的仍是数量与单价（现有行为）。 |

## 5. 状态显示

| 编号 | 级别 | 规则 |
|---|---|---|
| UI-ACC-040 | MUST | 状态 → 徽标映射表（唯一来源）： |

| 对象 | 状态值（后端） | tone | i18n key（现有的复用） | 中文 |
|---|---|---|---|---|
| 发票 / 账单 | `posted` | info | `status.doc.posted` | 未结清 |
| | `partial` | warning | `status.doc.partial` | 部分结清 |
| | `paid` | success | `status.doc.paid` | 已结清 |
| | `void` | neutral | `status.void` | 已作废 |
| 收款 / 付款（核销程度，现有 `AllocStatusBadge` 判定） | `unallocated ≤ 0` | success | `status.alloc.full` | 已核销 |
| | `0 < unallocated < amount` | warning | `status.alloc.partial` | 部分核销 |
| | `unallocated = amount` | info | `status.alloc.none` | 未核销 |
| | `void` | neutral | `status.void` | 已作废 |
| 会计期间 | `open` | success | `period.status.open` | 开放 |
| | `locked` | warning | `period.status.locked` | 锁定 |
| | `closed` | neutral | `period.status.closed` | 关闭 |
| 银行对账 | 进行中（draft / in_progress，以现有值为准） | warning | 现有 `recon.*` key | 进行中 |
| | 已完成 | success | 同上 | 已完成 |
| 工资单 | `draft` | warning | `payroll.status.draft` | 草稿 |
| | `finalized` | success | `payroll.status.finalized` | 已定稿 |
| 员工 | `active` | success | `payroll.active` | 在职 |
| | `terminated` | neutral | `payroll.terminated` | 离职 |
| 银行交易 | `posted` | info | 现有 key（见 P-BANK） | 已过账 |
| | `void` | neutral | `status.void` | 作废 |
| | 其他值 | neutral | 原样显示后端字符串（OQ-31） | — |
| 报表平衡校验 | 平衡 | success | `report.balanced` | 以现有译文为准 |
| | 不平衡 | error | `report.unbalanced` / `report.bsUnbalanced` | 以现有译文为准 |
| 主数据（科目 / 员工 / 用户） | 启用 | —（不显示徽标） | — | — |
| | 停用 | neutral | `status.inactive` | 已停用 |
| 草稿 / 已冲销（单据） | `draft` / `reversed` | warning / neutral | `status.draft` / `status.reversed` | 草稿 / 已冲销（**预留**：现有单据没有这两个状态，见 OQ-01、OQ-03） |
| 报价单（业务线，BL-00 §6.1） | `draft` / `sent` / `accepted` / `declined` / `converted` | neutral / info / success / neutral / neutral | `quote.status.*`（新增） | 草稿 / 已发送 / 已接受 / 已拒绝 / 已转换 |
| | 派生：已过期 | warning | `quote.expired`（新增） | 已过期 |
| 销售 / 采购订单（BL-00 §6.2） | `open` / `partial` / `closed` / `cancelled` | info / warning / success / neutral | `so.status.*` / `po.status.*`（新增） | 未完成 / 部分开票（采购：部分收票）/ 已完成 / 已取消 |
| 发票 / 账单派生（BL-00 §6.3） | 已逾期 N 天 | error | `bl.overdueDays`（新增，含 `{n}`） | 已逾期 {n} 天 |
| 贷项通知单（BL-00 §6.5） | 未使用 / 部分使用 / 已使用 / `void` | info / warning / success / neutral | `credit.usage.*`（新增）/ `status.void` | 未使用 / 部分使用 / 已使用 / 已作废 |

| 编号 | 级别 | 规则 |
|---|---|---|
| UI-ACC-041 | MUST | 文案以 `i18n.tsx` 现有译文为准；上表「中文」列与现有译文不一致时**以现有译文为准**并保留（不借机改词）。 |
| UI-ACC-042 | MUST | **AR 与 AP 完全对称**：两个模块同一概念使用相同的 tone、相同的列顺序、相同的列宽、相同的页面结构；只有名词不同（客户 ↔ 供应商、发票 ↔ 账单、收款 ↔ 付款、已收 ↔ 已付）。P-AP-* 文档以 P-AR-* 为母版，只列差异表。 |
| UI-ACC-043 | MUST | **已过账单据只读**：过账后的单据在界面上没有编辑入口；更正只能作废或开具贷项通知单（BL-00 DD-BL-03）。任何将来新增的「查看已过账单据」界面 MUST 用 C-DOCLAYOUT `mode="readonly"`：所有字段 UI-STATE-002，PageHeader 标题旁显示状态徽标，ActionBar 右组只有 `关闭`，左组为该状态允许的动作（作废 / 冲销，预留）。 **业务线**：单据详情的 ActionBar 以 T-DOC UI-TPL-DOC-031 为准（左组破坏性动作、右组业务动作），本条「右组只有关闭」对业务线不适用。 |
| UI-ACC-044 | MUST | 作废 / 停用的记录在列表中：整行文字 `--color-text-muted`（C-DATAGRID `rowMuted`），金额不加删除线。 |
| UI-ACC-045 | MUST | 逾期：发票 / 账单列表中，`status ∈ {posted, partial}` 且 `due_date < 今天` 的行，其「到期日」单元格文字用 `--color-error`（仅此一格，不整行标红）。这是纯显示规则，用现有字段比较日期字符串即可。 业务线列表在状态列另显示派生徽标「已逾期 N 天」（UI-TPL-DOCLIST-011），两者并存：到期日单元格红字 + 状态列徽标。 |

## 6. 大金额与溢出

| 编号 | 级别 | 规则 | 验收 |
|---|---|---|---|
| UI-ACC-030 | MUST | 金额、数量、汇率、合计在任何位置 MUST NOT 被截断、省略号、换行或缩小字号。表格用 UI-GRID-009 自适应加宽；TotalsPanel 用 C-TOTALS 项 13 向左扩展；KPI 数字（T-DASH）所在面板 `min-width: max-content`。 | 用 `9,999,999,999,999.99` 测试每个金额位置。 |
| UI-ACC-031 | MUST | 录入上限：整数位 ≤ 13 位（C-MONEY 项 10）。后端 `NUMERIC(20,4)` 可容纳，界面限制只为保证可读；超限时 Invalid，不静默截断。 |

## 7. 日期与期间

| 编号 | 级别 | 规则 |
|---|---|---|
| UI-ACC-050 | MUST | 日期显示与录入格式统一 `YYYY-MM-DD`（两种语言相同），左对齐，等宽数字。MUST NOT 显示为本地化长格式或相对时间。 |
| UI-ACC-051 | MUST | 财年 / 期间标签沿用现有显示方式（`lib/fiscalYear.ts` 与各页现有格式，如 `2026-P3`）。 |
| UI-ACC-052 | MUST | 录入日期落在已锁定 / 已关闭期间时：是否允许由后端裁决（现状）；前端不预先阻止，后端拒绝后按 UI-FB-002 显示错误。 |
