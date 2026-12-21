# P-AR-CREDIT · 贷项通知单（列表 / 新建 / 详情 / 打印）

**必读最小文档集合**：[AI-IMPLEMENTATION-RULES.md](../AI-IMPLEMENTATION-RULES.md) → [business-lines/BL-00-Overview.md](../business-lines/BL-00-Overview.md)（§5、§6.5、§7、§9、§10）→ [business-lines/BL-01-Backend-Requirements.md](../business-lines/BL-01-Backend-Requirements.md)（§2.1、§2.2、§2.4、§2.5、§2.6、§2.10）→ [templates/T-DOCLIST.md](../templates/T-DOCLIST.md) → [templates/T-DOC.md](../templates/T-DOC.md)（含 §8 核销规则 UI-TPL-DOC-050～056）→ [templates/T-DIALOG.md](../templates/T-DIALOG.md) → [P-AR-INVOICE.md](P-AR-INVOICE.md)（**母版**：明细列、单据头前 3 个字段与第 5～7 个字段、C-TOTALS 前 3 行、校验、录入行为相同）→ 本文件。

> 新页面，现有系统没有贷项通知单。
>
> 子视图：**A** 列表；**B** 新建（B1 普通新建、B2 由发票开具 `?from=invoice:<id>`、B4 复制 `?copy=<id>`；无 B3）；**C** 详情（含会计分录抽屉、作废、核销对话框 D-CREDIT-APPLY）；**D** 打印。

## 1. Page ID

`P-AR-CREDIT`（子视图：`P-AR-CREDIT-LIST`、`P-AR-CREDIT-NEW`、`P-AR-CREDIT-VIEW`、`P-AR-CREDIT-PRINT`；对话框 `D-CREDIT-APPLY`）。

## 2. 页面名称

贷项通知单（Credit notes）。Rail 子项 `nav.ar.credits`（新增，「贷项通知 / Credit notes」），`nav.group.ar` 第 7 项。标题：A `credit.list.title`；B `credit.new`；C 单号 + 徽标；D 纸面标题 `credit.print.title`。

## 3. 当前源文件路径

| 子视图 | 路由 | 现有源码 | 目标源码 |
|---|---|---|---|
| A | `/c/:companyID/ar/credits` | 无 | `web/src/pages/ar/CreditListPage.tsx` |
| B | `/c/:companyID/ar/credits/new`（`?party=` `?from=invoice:<id>` `?copy=<id>`） | 无（录入行为复用发票页的 C-EDITGRID 配置） | `web/src/pages/ar/CreditEditPage.tsx` |
| C | `/c/:companyID/ar/credits/:docId` | 无（核销对话框复用 `components/AllocationPanel.tsx` 的候选 / 自动分配逻辑，见 §17） | `web/src/pages/ar/CreditViewPage.tsx`、`web/src/pages/ar/CreditApplyDialog.tsx` |
| D | `/c/:companyID/ar/credits/:docId/print` | 无 | `web/src/pages/ar/CreditPrintPage.tsx` |

## 4. 继承的页面模板

A：T-DOCLIST；B：T-DOC `NEW`；C：T-DOC `VIEW` + T-DIALOG（`D-CREDIT-APPLY`，`lg`）；D：T-DOC §10。

## 5. 使用的公共组件

- A：同 P-AR-INVOICE §5 A。
- B：同 P-AR-INVOICE §5 B（另加 C-COMBOBOX 用于「原发票」选择）。
- C：同 P-AR-INVOICE §5 C + C-DIALOG、C-CHECKBOX、C-MONEY、C-CONFIRM（撤销核销）。
- D：同 P-AR-INVOICE §5 D。

## 6. 页面结构示意图

**B 新建（B2：由发票开具）**

```
┌ PageHeader：← 贷项通知   新建贷项通知单 ─────────────────────────────────────────────┐
├ MessageBar（info，常驻）：过账后将自动核销到 INV-000123（余额 600.00）……            ┤
│ ┌ C-DOCLAYOUT ─────────────────────────────────────────────┐ ┌ 客户摘要 ───────────┐ │
│ │ 来源：发票 INV-000123 [部分结清]                           │ │ …                   │ │
│ │ 贷项单号*   客户(只读)   日期*      原发票(只读) 币种 参考号 │ │                     │ │
│ │ [CN-000012][ACME Ltd. ][2026-12-20][INV-000123][CAD][    ] │ │                     │ │
│ │ 备注 [退货：咨询服务减少 1 天                             ] │ │                     │ │
│ ├──────────────────────────────────────────────────────────┤ └─────────────────────┘ │
│ │ # │ 收入科目 │ 说明 │ 数量 │ 单价 │ 税码 │ 税额 │ 金额 │ 🗑 │                         │
│ │ 1 │ 4000 ·…  │ 咨询 │    1 │100.00│ GST5 │ 5.00 │100.00│    │                         │
│ ├──────────────────────────────────────────────────────────┤                         │
│ │ 提示                          │ 小计 100.00 · 税额 5.00 · 总计 105.00 CAD │           │
│ └──────────────────────────────────────────────────────────┘                         │
├ ActionBar：                                   Ctrl+Enter 过账   [取消] [过账贷项通知] ┤
```

**C 详情**

```
┌ PageHeader：← 贷项通知  CN-000012 [部分使用]                    [复制] [打印] [更多 ▾] ┐
│ ┌ 只读单据头 + 明细 ──────────────────────────────────────────┐ ┌ 客户摘要 ─────────┐ │
│ │ 来源：发票 INV-000123                                        │ ├ 相关单据 ─────────┤ │
│ │ …                                                            │ │ 来源 ↑ INV-000123 │ │
│ │ 创建于 …         │ 小计 · 税额 · 总计 ─ 已使用 · 未使用       │ │ 核销 ↓ INV-123 105│ │
│ └──────────────────────────────────────────────────────────────┘ └───────────────────┘ │
├ ActionBar：[作废]                                                    [核销到发票 ▸]   ┤
```

**D-CREDIT-APPLY（lg）**

```
┌ 核销贷项 CN-000012 ────────────────────────────────────────────────────── [X] ┐
│ 总计 105.00 CAD · 已使用 60.00 · 未使用 45.00 · 本次 45.00 · 剩余 0.00          │
│ 已核销明细                                                                      │
│ 单号      │ 日期      │ 核销额 │ 核销日    │                                     │
│ INV-0123  │2026-12-01 │  60.00 │2026-12-20 │ 撤销                                │
│ 可核销单据                                                                      │
│ ☐ │ 单号     │ 日期 │ 到期日 │ 状态     │  原额   │  余额  │ 本次核销 │          │
│ ☑ │ INV-0130 │      │        │ [已逾期] │  800.00 │ 800.00 │   45.00  │          │
├────────────────────────────────────────────────────────────────────────────────┤
│ [按到期日自动分配]                                         [取消] [确认核销]    │
└────────────────────────────────────────────────────────────────────────────────┘
```

A 与 P-AR-INVOICE §6 A 同构，列见 §9.A。D 与发票打印同构，差异见 §7.D。

## 7. 布局及尺寸

**A**：同 T-DOCLIST。

**B / C**：同 P-AR-INVOICE §7：6 个单据头字段的位置与宽度与发票一致，其中第 4 位「到期日」（md）换为「原发票」（md）——贷项通知单没有到期日。≥ 1440 一行；1024–1279 两行（第 1 行 单号、客户、参考号；第 2 行 日期、原发票、币种）。Footer：B = 3 行（小计、税额、总计）；C = 5 行（小计、税额、总计、已使用、未使用；T-DOC UI-TPL-DOC-006 对贷项规定的是「金额、已核销、未核销」三行，本页因有明细与税额而采用 5 行，E-BL-142）。

**D-CREDIT-APPLY**：`--dialog-w-lg`；内容区上下两个 C-DATAGRID，「已核销明细」最多显示 5 行高（超出滚动），「可核销单据」占剩余高度（最小 6 行）；对话框最大高度按 UI-LAYOUT-103。摘要行高 28px，`--text-sm`，金额 `tabular-nums`。

**D**：纸面标题「贷项通知单 / CREDIT NOTE」；单据信息块：单号、日期、原发票号（无则不打印）、参考号；往来单位块：「客户」`credit.print.customer` + 名称、地址、税号（无送货地址块）；明细：说明、数量、单价、税码、金额（金额以正数打印）；合计块：小计、按税码税额、总计（600）；无「已收 / 余额」；备注；页脚同发票；作废水印同发票。

## 8. 字段定义表

### 8.A 列表筛选

| 字段名称 | 所属区域 | 顺序 | 控件类型 | 宽度 | 对齐 | 默认值来源 | 必填 | 可编辑 | Tab 序 | 验证规则来源 |
|---|---|---|---|---|---|---|---|---|---|---|
| 状态条 | 状态条 | 0 | C-SEGMENTED：全部 `bl.status.all`（空）/ 未用完 `credit.filter.open`（`unallocated`）/ 已作废 `status.void`（`void`） | 内容宽 | 左 | `?status=` | — | 是 | 1 | UI-TPL-DOCLIST-001 |
| `search.filter` 搜索（placeholder `credit.searchPh`） | Toolbar | 1 | C-SEARCHBOX | 280 | 左 | `?q=` | 否 | 是 | 2 | 无 |
| `bl.filter.date` 日期 | Toolbar | 2 | C-DATERANGE | 200 | 左 | 缺省本财年 | 否 | 是 | 3 | C-DATERANGE 项 10 |
| `party.customer` 客户 | Toolbar | 3 | C-CUSTOMER | 240 | 左 | `?party=` | 否 | 是 | 4 | 无 |
| `ledger.currency` 币种 | Toolbar | 4 | C-CURRENCY（筛选形态） | 96 | 左 | `?cur=` | 否 | 是 | 5 | 无 |

（「已用完」没有独立筛选项：BL-01 §2.1 只提供派生值 `unallocated`，见 §16 缺口。）

### 8.B 新建：单据头

| 字段名称 | 所属区域 | 顺序 | 控件类型 | 宽度 | 对齐 | 默认值来源 | 必填 | 可编辑 | Tab 序 | 验证规则来源 |
|---|---|---|---|---|---|---|---|---|---|---|
| `credit.no` 贷项单号 | 单据头 | 1 | C-INPUT（`maxLength=40`，`mono`） | md | 左 | `next-number?type=credit`（UI-BL-030）；失败则空 | 是 | 是 | 1 | 新增 UI-PAGE-AR-CREDIT-001：空 → `credit.err.noNo`；唯一性 → `bl.err.numberTaken` |
| `party.customer` 客户 | 单据头 | 2 | C-CUSTOMER（只列启用者） | lg | 左 | `?party=`；B2 取原发票 `contact_id`；B4 取来源 | 否（OQ-BL-142） | B2：Read-only；其余是 | 2 | 来源客户已停用 → 清空 + `bl.err.partyInactive` |
| `doc.date` 日期 | 单据头 | 3 | C-DATEPICKER | md | 左 | `todayStr()`；过账后保留 | 是 | 是 | 3 | 空或非法 → Invalid；期间由后端裁决 |
| `credit.sourceInvoice` 原发票 | 单据头 | 4 | B2：Read-only 文本（单号 link，`mono`）；B1 / B4：C-COMBOBOX（选项 = 所选客户、当前币种下状态 ∈ {`posted` `partial` `paid`} 的发票，label `单号 · 日期 · 余额`，可空，`emptyLabel = credit.noSourceInvoice`）；未选客户时 Disabled（原因 `bl.aside.pickParty`） | md | 左 | B2：`?from=invoice:<id>`；B1 / B4：空 | 否 | B2：否；B1 / B4：是 | 4 | 选中即建立关联并触发过账后的自动核销；**不改变明细**（DD-BL-145） |
| `ledger.currency` 币种 | 单据头 | 5 | C-CURRENCY | xs | 左 | 客户 `currency` → 本位币；B2 / B4 取来源 | 是 | B2：Read-only（UI-BL-047）；B1 / B4：是（已选原发票时 Read-only） | 5 | C-CURRENCY 项 10 |
| `bl.reference` 参考号 | 单据头 | 6 | C-INPUT（`maxLength=60`） | md | 左 | 空 | 否 | 是 | 6 | 无 |
| `bl.memo` 备注 | 单据头（独占一行） | 7 | C-INPUT（`maxLength=500`，placeholder `credit.memoPh`「贷项原因，例如退货、折让」） | fill | 左 | 空；B4 不复制 | 否 | 是 | 7 | 无 |

脏判断：客户（手改）、原发票（B1 / B4 手选）、参考号、备注、任一非空明细行；B2 中修改任何明细（数量、删行）也算脏。

**自动核销提示**（B2，及 B1 / B4 已选原发票时）：MessageBar `info`，不可关闭，内容随原发票余额与本单总计实时更新：

| 条件 | 文案 key |
|---|---|
| 原发票余额 > 0 | `credit.autoApply`：「过账后将自动核销到 {inv}：核销额 = 本单总计与发票余额 {bal} 中较小者；超出部分保留为客户贷项余额。」 |
| 原发票余额 = 0（`paid`） | `credit.autoApplyNone`：「{inv} 已结清，本单金额将全部保留为客户贷项余额，可在详情中核销到其他发票。」 |
| BL-3 前（无税额预览）且余额 > 0 | 同第一行，追加 `credit.autoApplyTaxNote`：「（含税总计在过账后确定）」 |

### 8.C 详情：单据头（只读）

字段与位置同 8.B，Read-only；值：`credit_no`、`contact_name`（link）、`issue_date`、`source`（原发票单号 link → `/ar/invoices/:id`；无则 `—`）、`currency`、`reference`、`memo`（空则整行不渲染）。

### 8.D D-CREDIT-APPLY 对话框字段

| 字段名称 | 所属区域 | 顺序 | 控件类型 | 宽度 | 对齐 | 默认值来源 | 必填 | 可编辑 | Tab 序 | 验证规则来源 |
|---|---|---|---|---|---|---|---|---|---|---|
| 勾选 | 可核销单据表 | 1 | C-CHECKBOX（每行） | 32 | 中 | 未勾选 | 否 | 是 | 表格内 | UI-TPL-DOC-051 |
| `alloc.thisTime` 本次核销 | 可核销单据表 | 2 | C-MONEY（`maxDecimals=2`，不允许负数） | 128 | 右 | 勾选时 = min(该行余额, 剩余未使用) | 否 | 是 | 表格内 | > 该行余额 → `alloc.overBalance`；合计 > 未使用 → `alloc.overTotal`（显示在对话框底栏摘要） |

### 新增文案

| key | 中文 | English |
|---|---|---|
| `nav.ar.credits` | 贷项通知 | Credit notes |
| `credit.list.title` | 贷项通知单 | Credit notes |
| `credit.new` | 新建贷项通知单 | New credit note |
| `credit.no` | 贷项单号 | Credit note # |
| `credit.searchPh` | 单号、客户、原发票、参考号… | Number, customer, invoice, reference… |
| `credit.filter.open` | 未用完 | Unused balance |
| `credit.sourceInvoice` | 原发票 | Original invoice |
| `credit.noSourceInvoice` | 不关联发票 | No invoice |
| `credit.memoPh` | 贷项原因，例如退货、折让 | Reason, e.g. return or discount |
| `credit.autoApply` | 过账后将自动核销到 {inv}：核销额 = 本单总计与发票余额 {bal} 中较小者；超出部分保留为客户贷项余额。 | On posting, this will be applied to {inv} up to its balance of {bal}; any excess stays as customer credit. |
| `credit.autoApplyNone` | {inv} 已结清，本单金额将全部保留为客户贷项余额，可在详情中核销到其他发票。 | {inv} is fully paid; the whole amount stays as customer credit and can be applied later. |
| `credit.autoApplyTaxNote` | （含税总计在过账后确定） | (total including tax is determined on posting) |
| `credit.post` | 过账贷项通知 | Post credit note |
| `credit.posted` | 贷项通知单 {no} 已过账 · 总计 {total} {cur} | Credit note {no} posted · Total {total} {cur} |
| `credit.postedApplied` | 贷项通知单 {no} 已过账，已核销 {amt} 到 {inv} | Credit note {no} posted; {amt} applied to {inv} |
| `credit.used` | 已使用 | Applied |
| `credit.unused` | 未使用 | Unapplied |
| `credit.manageAlloc` | 核销到发票 | Apply to invoices |
| `credit.apply.title` | 核销贷项 {no} | Apply credit {no} |
| `credit.apply.summary` | 总计 {total} · 已使用 {used} · 未使用 {unused} · 本次 {now} · 剩余 {left} | Total {total} · Applied {used} · Unapplied {unused} · Now {now} · Left {left} |
| `credit.voided` | 贷项通知单 {no} 已作废 | Credit note {no} voided |
| `credit.voidedAt` | 已于 {date} 作废 · {reason} | Voided on {date} · {reason} |
| `credit.void.title` | 作废贷项通知单 {no}？ | Void credit note {no}? |
| `credit.void.body` | 系统将以原日期生成冲销分录，作废后不可恢复。 | A reversing entry will be posted on the original date. This cannot be undone. |
| `credit.empty` | 还没有贷项通知单 | No credit notes yet |
| `credit.emptyHint` | 退货、折让或开错发票时，从发票详情「开具贷项通知」。 | For returns, discounts or invoice errors, use "Create credit note" on the invoice. |
| `credit.err.noNo` | 请填写贷项单号 | Enter a credit note number |
| `credit.print.title` | 贷项通知单 | CREDIT NOTE |
| `credit.print.customer` | 客户 | Customer |

徽标文案（色调见 09 UI-ACC-040；文案在此定义）：`credit.usage.none` 未使用 / Unused、`credit.usage.partial` 部分使用 / Partly used、`credit.usage.full` 已使用 / Used。核销相关复用现有 `alloc.*`（`alloc.existing` `alloc.none` `alloc.openDocs` `alloc.noOpen` `alloc.thisTime` `alloc.auto` `alloc.confirm` `alloc.remove` `alloc.removeConfirm` `alloc.done` `alloc.overBalance` `alloc.overTotal`）。

## 9. 表格列定义表

### 9.A 列表（`rowMuted = status === 'void'`，默认排序 `-date`，行主动作 → C）

| 列名称 | 顺序 | 默认宽 | 最小宽 | 最大宽 | 自适应 | 数据类型 | 编辑方式 | 对齐 | 数字格式 | 冻结 | 可见性 |
|---|---|---|---|---|---|---|---|---|---|---|---|
| `credit.no` 贷项单号 | 1 | 120 | 120 | 120 | 固定，sortable | `code`（`mono`，link） | 只读 | 左 | — | 左 | 始终 |
| `doc.date` 日期 | 2 | 104 | 104 | 104 | 固定，sortable | `date` | 只读 | 左 | UI-ACC-050 | — | 始终 |
| `party.customer` 客户 | 3 | — | 200 | — | flex，sortable | `text`（空 → `—`） | 只读 | 左 | — | — | 始终 |
| `credit.sourceInvoice` 原发票 | 4 | 120 | 120 | 120 | 固定 | `code`（`mono`；无则空白） | 只读 | 左 | — | — | 始终 |
| `bl.reference` 参考号 | 5 | 140 | 140 | 140 | 固定 | `text` | 只读 | 左 | — | — | 视口宽 < 1440 时隐藏 |
| `doc.status` 状态 | 6 | 160 | 160 | 160 | 固定 | `badge`：`void` → `status.void`；否则按使用程度 `credit.usage.*`（判定同现有 `AllocStatusBadge`：`unallocated = total` → none，`0 < unallocated < total` → partial，`unallocated ≤ 0` → full） | 只读 | 左 | — | — | 始终 |
| `ledger.currency` 币种 | 7 | 64 | 64 | 64 | 固定 | `code` | 只读 | 左 | — | — | 仅 `totals.length > 1` |
| `doc.total` 总计 | 8 | 128 | 128 | — | 金额自适应，sortable | `money` | 只读 | 右 | UI-ACC-001 | — | 始终 |
| `credit.used` 已使用 | 9 | 128 | 128 | — | 金额自适应 | `money` | 只读 | 右 | UI-ACC-001 | — | 视口宽 < 1440 时隐藏 |
| `credit.unused` 未使用 | 10 | 128 | 128 | — | 金额自适应，sortable（`balance`） | `money`（0 显示 `0.00`） | 只读 | 右 | UI-ACC-001 | — | 始终 |

金额以正数显示（贷项通知单本身的金额；是否在客户往来中显示为负由 360 / 对账单决定）。合计行：总计 / 已使用 / 未使用 = `totals`。

### 9.B 新建：明细

完全同 P-AR-INVOICE §9.B 的 B1 列（行号、收入科目、说明、数量、单价、税码、税额、金额、删除；`createRow` / `isBlankRow` / 粘贴 / 填充 / 列业务校验相同，错误 key 复用 `ar.err.lineIncomplete`）。无 B3 列。

B2 预填：原发票全部行（`account_code` `description` `qty` `unit_price` `tax_code_id`），用户可改任一格、删行、加行。前端不限制贷项数量 ≤ 原发票数量（后端无此规则，UI-TPL-TXN-007）。

C-TOTALS（B）：小计、税额（预览或 `—`）、总计（同母版）。

### 9.C 详情：明细

同 P-AR-INVOICE §9.C。C-TOTALS：小计、税额、总计（grand）、分隔线、已使用（`allocated`）、未使用（`unallocated`，600）。

### 9.D D-CREDIT-APPLY 表格

**已核销明细**（C-DATAGRID，数据 `GET /ar/allocations?credit_id=<id>`，BL-01 §2.6）：

| 列名称 | 顺序 | 默认宽 | 最小宽 | 最大宽 | 自适应 | 数据类型 | 编辑方式 | 对齐 | 数字格式 | 冻结 | 可见性 |
|---|---|---|---|---|---|---|---|---|---|---|---|
| `inv.no` 发票号 | 1 | 120 | 120 | 120 | 固定 | `code`（link → 发票详情，先关闭对话框） | 只读 | 左 | — | — | 始终 |
| `doc.date` 日期 | 2 | 104 | 104 | 104 | 固定 | `date` | 只读 | 左 | UI-ACC-050 | — | 始终 |
| `alloc.amount` 核销金额 | 3 | 128 | 128 | — | 金额自适应 | `money` | 只读 | 右 | UI-ACC-001 | — | 始终 |
| `credit.allocDate` 核销日（新增：核销日 / Applied on） | 4 | 104 | 104 | 104 | 固定 | `date`（`created_at` 的日期部分） | 只读 | 左 | UI-ACC-050 | — | 始终 |
| （操作） | 5 | — | 72 | — | flex | `actions`：link `alloc.remove`（danger 文字色） | — | 右 | — | — | 单据非 `void` |

**可核销单据**（C-DATAGRID + 行内 C-CHECKBOX / C-MONEY；候选 = 同客户（贷项无客户时为全部客户）、同币种、余额 > 0 的发票，排序同 UI-TPL-DOC-050；不含贷项行）：

| 列名称 | 顺序 | 默认宽 | 最小宽 | 最大宽 | 自适应 | 数据类型 | 编辑方式 | 对齐 | 数字格式 | 冻结 | 可见性 |
|---|---|---|---|---|---|---|---|---|---|---|---|
| （勾选） | 0 | 32 | 32 | 32 | 固定 | — | C-CHECKBOX | 中 | — | 左 | 始终 |
| `inv.no` 发票号 | 1 | 120 | 120 | 120 | 固定 | `code` | 只读 | 左 | — | — | 始终 |
| `doc.date` 日期 | 2 | 104 | 104 | 104 | 固定 | `date` | 只读 | 左 | UI-ACC-050 | — | 始终 |
| `doc.due` 到期日 | 3 | 104 | 104 | 104 | 固定 | `date`（逾期着色） | 只读 | 左 | UI-ACC-050 | — | 始终 |
| `doc.status` 状态 | 4 | — | 120 | — | flex | `badge` | 只读 | 左 | — | — | 始终 |
| `ar.total` 原额 | 5 | 112 | 112 | — | 金额自适应 | `money` | 只读 | 右 | UI-ACC-001 | — | 始终 |
| `doc.owing` 余额 | 6 | 112 | 112 | — | 金额自适应 | `money` | 只读 | 右 | UI-ACC-001 | — | 始终 |
| `alloc.thisTime` 本次核销 | 7 | 128 | 128 | — | 金额自适应 | `money` | C-MONEY | 右 | UI-ACC-001 | — | 始终 |

合计行：第 1 列 `report.total`；「本次核销」= 输入之和。

## 10. 按钮定义表

### 10.A 列表

同 P-AR-INVOICE §10.A：新建 `credit.new`（`Alt+N`）、导出（BL-2 起）、清除筛选。

### 10.B 新建

| 按钮 | 位置 | 变体 | 文案 key | 快捷键 | 可用条件 | 确认 | 操作后 |
|---|---|---|---|---|---|---|---|
| 返回 | PageHeader 左 | link + `ArrowLeft` | `credit.list.title` | `Alt+←` | 始终 | 脏时 UI-BUTTON-051 | 回 A |
| 清空（B1 / B4）/ 取消（B2） | ActionBar 右组 | secondary | `action.clear` / `common.cancel` | — | 非提交中 | 脏时确认 | 清空：重置、单号重新预填；取消：返回原发票详情 |
| 过账贷项通知 | ActionBar 右组最右 | primary | `credit.post` | `Ctrl+Enter` | 选项与来源预填就绪且非提交中 | 无 | §12.B 步骤 6 |
| 删除行 | 表格行内 | danger-ghost 图标 | `ui.grid.deleteRow` | `Ctrl+Delete` | 非尾部空行 | 无 | UI-GRID-057 |

### 10.C 详情

| 按钮 | 位置 | 变体 | 文案 key | 快捷键 | 渲染条件 | 可用条件 / Disabled 原因 | 确认 | 操作后 |
|---|---|---|---|---|---|---|---|---|
| 复制 | PageHeader 右 1 | secondary + `Copy` | `bl.copy` | — | 全部 | — | 无 | B4 |
| 打印 | PageHeader 右 2 | secondary + `Printer` | `bl.print` | `Ctrl+P` | 全部（BL-2 起，本页即 BL-2） | — | 无 | D |
| 更多 | PageHeader 右 3 | secondary 菜单 | `bl.more` | — | 全部 | — | — | `bl.gl.view`（`Alt+G`）、`bl.viewParty`（无客户时不渲染） |
| 作废 | ActionBar 左组 | danger secondary | `bl.void` | — | 非 `void` | 已使用 > 0 → Disabled，原因 `bl.void.hasAlloc`（可先在核销对话框撤销，故为临时条件） | C-CONFIRM danger：`credit.void.title` / `credit.void.body`，原因必填 | `POST …/credits/:id/void`；Toast `credit.voided` |
| 核销到发票 | ActionBar 右组最右 | 未使用 > 0：primary + `ChevronRight`；= 0：secondary | `credit.manageAlloc` | —（是默认焦点，`Enter` 即可） | 非 `void` | — | 无 | 打开 D-CREDIT-APPLY |

`void`：ActionBar 为空，提示区 `credit.voidedAt`。

### 10.D D-CREDIT-APPLY

| 按钮 | 位置 | 变体 | 文案 key | 快捷键 | 可用条件 | 确认 | 操作后 |
|---|---|---|---|---|---|---|---|
| 撤销 | 已核销明细行内 | link（danger 文字色） | `alloc.remove` | — | 非提交中 | C-CONFIRM：`alloc.removeConfirm` + 单号 · 金额（07 §5） | `DELETE /ar/allocations/:aid`；两张表与摘要原地刷新；不弹 Toast（摘要数字变化即反馈） |
| 按到期日自动分配 | 底栏左 | secondary | `alloc.auto` | `Alt+A` | 未使用 > 0 且有候选 | 已有输入时 C-CONFIRM `bl.alloc.overwrite` | 按候选顺序分配（UI-TPL-DOC-055） |
| 取消 | 底栏右 | secondary | `common.cancel` | `Esc` | 始终 | 有未提交输入时 UI-BUTTON-051 | 关闭 |
| 确认核销 | 底栏右最右 | primary | `alloc.confirm` | `Ctrl+Enter` | 非提交中（未选任何行时点击 → 摘要处提示 `ui.grid.needOneRow` 风格的 `credit.apply.nothing`「请勾选要核销的发票」，新增） | 无 | `POST /ar/credits/:id/allocations {allocations:[{doc_id, amount}]}`；Toast `alloc.done` + 金额 + 币种；关闭对话框；刷新 C |

新增文案补充：`credit.apply.nothing`（请勾选要核销的发票 / Select at least one invoice）、`credit.allocDate`（核销日 / Applied on）。

## 11. Tab 顺序及默认焦点

**A**：同 T-DOCLIST §3。

**B**：B1 → 客户（带 `?party=` → 明细第 1 行）；B2 → 明细第 1 行「数量」（最常见操作是改数量）；B4 → 客户。序列：贷项单号 → 客户 → 日期 → 原发票 → 币种 → 参考号 → 备注 → 表格 → 清空 / 取消 → 过账。

**C**：默认焦点 = 「核销到发票」（未使用 > 0）或返回链接。序列同 P-AR-INVOICE §11 C（作废 → 核销到发票）。

**D-CREDIT-APPLY**：初始焦点 = 可核销单据表第一行勾选框（无候选时 = 取消）。序列：已核销表撤销 link → 可核销表（`Space` 勾选、`Enter` 编辑本次核销并下移，UI-TPL-DOC-056）→ 自动分配 → 取消 → 确认核销。`Esc` 关闭（UI-KEY-018）。

## 12. 用户操作流程

### 12.A 列表

同 P-AR-INVOICE §12.A（`GET /ar/credits`）。

### 12.B 新建

1. 进入：并行请求科目（`trialBalance`）、税码、客户、`next-number?type=credit`、应收设置；B2 请求原发票详情（BL-01 §2.2），B4 请求来源贷项详情。
2. 预填：
   - B2（`?from=invoice:<id>`）：原发票状态 MUST ∈ {`posted` `partial` `paid`}；`void` → MessageBar `bl.convert.notAllowed`，按 B1 打开。预填客户、币种、原发票、全部行；日期 = 今天。显示来源行（UI-TPL-DOC-003）与自动核销提示（§8.B）。
   - B4（`?copy=<id>`）：客户、币种、全部行；原发票、参考号、备注不复制（DD-BL-143）。
   - B1 带 `?party=`：预选客户。
3. B1 / B4 选择客户后，「原发票」选项加载该客户发票（`GET /ar/invoices?party=&currency=&status=posted,partial,paid&limit=50`，按日期降序，可输入单号搜索）。选中原发票 → 币种变为 Read-only，显示自动核销提示；清空原发票 → 恢复。
4. 录入明细（同发票：Excel 粘贴、填充、键盘）；BL-3 起税额预览（`POST /ar/tax-preview`）。
5. 主操作 → 校验：单号必填 → 日期 → 表格错误 → 行业务校验 → 至少一行非空行。
6. 提交 `POST /ar/credits`（BL-01 §2.6）：`credit_no`、`contact_id: 客户 || undefined`、`currency`、`issue_date`、`reference`、`memo`、`idempotency_key: 'ar:cn:' + creditNo`（DD-BL-146，与发票规则同构）、`lines[]`（构造方式同发票：`qty || '1'`、`unit_price || '0'`、`tax_code_id || undefined`）、`source_id`（有原发票时）。
7. 成功：
   - 有原发票（B2，或 B1 / B4 选了原发票）：`replace` 跳转 C；Toast `credit.postedApplied`（`{amt}` 取详情中对原发票的核销额；核销额为 0 时改用 `credit.posted`）。
   - 无原发票：Toast `credit.posted` + 动作「查看」；表单重置（保留日期、币种，单号重新预填），焦点回客户。
8. 失败：MessageBar（后端文案）；单号冲突 → 单号 Invalid + 焦点；内容保留。

### 12.C 详情

1. `GET /ar/credits/:id`（含 `allocated` `unallocated`、`source`）；右侧栏客户摘要；相关单据面板「核销」组列出已核销发票。
2. 「核销到发票」→ D-CREDIT-APPLY：并行请求已核销明细与候选发票。勾选、输入、自动分配规则同 UI-TPL-DOC-050～056（只含发票行，金额上限 = 未使用）。确认 → POST → 关闭并刷新。撤销 → DELETE → 对话框内刷新（对话框保持打开）。
3. 「作废」：已使用 = 0 时可用 → 确认（原因）→ `POST /ar/credits/:id/void` → 刷新；后端 `doc.has_allocations` → MessageBar `bl.void.hasAllocErr`。
4. 「查看会计分录」→ 抽屉（`GET /ar/credits/:id/gl`）：借收入 / 应交税金、贷应收控制科目（BL-01 §3），作废显示两组。
5. 「打印」→ D。

### 12.D 打印

同 P-AR-INVOICE §12.D（`GET /ar/credits/:id`）。

## 13. 不同业务状态下的页面表现

| 状态（BL-00 §6.5） | C 标题徽标 | C ActionBar | 列表 |
|---|---|---|---|
| `posted` · 未使用 | `credit.usage.none`（info） | 左：作废（可用）；右：核销到发票（primary） | 正常 |
| `posted` · 部分使用 | `credit.usage.partial`（warning） | 左：作废（Disabled，`bl.void.hasAlloc`）；右：核销到发票（primary） | 正常 |
| `posted` · 已使用 | `credit.usage.full`（success） | 左：作废（Disabled）；右：核销到发票（secondary，用于撤销） | 正常 |
| `void` | `status.void`（neutral） | 无按钮；提示区 `credit.voidedAt` | `rowMuted` |

新建只有「新建并立即过账」一种业务状态（OQ-01）。

## 14. 加载、空数据及异常状态

| 子视图 | 情形 | 表现 |
|---|---|---|
| A | 无任何贷项 | C-EMPTY：`credit.empty` + `credit.emptyHint`（按钮「新建贷项通知单」） |
| A | 其余 | 同 T-DOCLIST §5 |
| B | 选项 / 来源加载 | 同 P-AR-INVOICE §14 B |
| B | 原发票选项加载失败 | 原发票选择器菜单显示错误行 + 重试；不阻止过账（原发票可空） |
| B | 原发票为 `void` / 不存在 | MessageBar `error`，按 B1 打开 |
| C | 加载 / 404 / 失败 | T-DOC §11 |
| D-CREDIT-APPLY | 候选加载中 / 失败 | 表格 skeleton / C-ERROR 行内 + 重试；确认按钮 Disabled（原因 `common.loading`） |
| D-CREDIT-APPLY | 无候选 | 可核销表 C-EMPTY 行内 `alloc.noOpen`；自动分配 Disabled |
| D-CREDIT-APPLY | 已核销为空 | 已核销表 C-EMPTY 行内 `alloc.none` |
| D-CREDIT-APPLY | 提交失败（如余额已被其他收款核销） | 对话框内 MessageBar `error`（后端文案）；重新请求候选；输入保留但超额行标错 |

## 15. 不同窗口尺寸下的表现

A、B、C 同 P-AR-INVOICE §15（隐藏列：参考号、已使用）。D-CREDIT-APPLY：视口宽 1024–1279 时「状态」列最小 120 保持、表格横向滚动不出现（列宽之和 32+120+104+104+120+112+112+128 = 832 ≤ `--dialog-w-lg` 内宽）。视口高 < 720：已核销表最多 3 行高。

## 16. 与其他页面的一致性要求

- **P-AR-INVOICE（母版 / 来源）**：发票详情「开具贷项通知」→ 本页 B2；本页过账后原发票的余额、状态（`partial` / `paid`）由后端更新，发票详情相关单据面板「派生」组出现本单。
- **P-AR-RECEIPT**：收款新建的核销表中列出本页「未使用 > 0」的贷项行（UI-TPL-DOC-050、053）；那里的贷项抵减与本页 D-CREDIT-APPLY 是同一后端核销记录，两处撤销效果一致。
- **P-AP-CREDIT**：与本页对称（UI-ACC-042）。
- **核销交互**：D-CREDIT-APPLY 的勾选、输入、自动分配、键盘与 T-DOC §8（UI-TPL-DOC-050～056）一致；候选排序与现有 `AllocationPanel` 的 `candidates` 逻辑一致（同币种、余额 > 0、往来单位相同或一方为空）。
- **登记**：D-CREDIT-APPLY 需登记到 T-DIALOG 实例表（`lg`，P-AR-CREDIT-VIEW）；对话框内含可编辑表格属于 T-DIALOG 规则之外的用法，登记为 E-BL-141（由主线程写入 14）。
- **后端缺口（已报告主线程）**：BL-01 §2.6 未给出贷项列表 / 详情的返回字段，本页假定与收款列表一致（`total` `allocated` `unallocated` `status`）外加 `source{type,id,number}`；`status` 派生筛选只有 `unallocated`，无「已用完」。

## 17. 必须保留的现有功能

本页为新页面，无现有界面。沿用的现有能力：

1. C-EDITGRID 的录入行为（Excel 粘贴自动加行、`Ctrl+D` / 拖拽填充、Enter / Tab / ↑↓）与发票明细完全一致。
2. 核销候选规则与「按到期日自动分配」算法沿用现有 `components/AllocationPanel.tsx`（`candidates`、`autoFill`）。
3. 撤销核销的确认文案沿用现有 `alloc.removeConfirm`（含单号 · 金额，现有格式 `${t('alloc.removeConfirm')}\n${doc_no} · ${amount}`）。
4. `lib/money.ts` 的精确金额运算用于本次核销合计、剩余金额。

## 18. 禁止修改的内容

- 税额、合计、汇率的计算（后端）；前端只显示预览结果。
- `AllocationPanel` 的候选判定与自动分配算法（复用，不改语义）；settle 接口的请求体格式 `{allocations:[{doc_id, amount}]}`。
- 科目选项过滤（income + expense）、兜底默认科目 `4000`、默认数量 `1`（与发票相同）。
- `lib/` 现有函数；错误码映射；现有译文；路由前缀；后端代码。

## 19. 验收标准

1. T-DOCLIST、T-DOC、T-TXN 验收项全部通过。
2. 发票 INV（总计 630、已收 400、余额 230）→ 开具贷项通知（明细改为 1 行 100 + 税 5 = 105）→ 过账：跳转贷项详情，Toast「已核销 105.00 到 INV」；发票余额变为 125、状态 `partial`；贷项状态「已使用」。
3. 同一发票再开 300 的贷项：自动核销 125，发票变 `paid`，贷项「部分使用」、未使用 175。
4. 在 D-CREDIT-APPLY 中把 175 用「按到期日自动分配」分到另一张发票并确认：贷项「已使用」；撤销其中一笔后回到「部分使用」，作废按钮 Disabled 并显示原因。
5. 已结清发票开具贷项：自动核销提示为 `credit.autoApplyNone`；过账后贷项「未使用」= 总计。
6. 作废未使用的贷项：列表灰显；会计分录抽屉显示两组且各自平衡。
7. 打印：标题「贷项通知单」，金额为正数，无已收 / 余额行，有原发票号。
8. D-CREDIT-APPLY 只用键盘完成：进入详情后 `Enter` 打开 → `Space` 勾选 → `Enter` 改金额 → `Ctrl+Enter` 确认；`Esc` 在有输入时先询问放弃。
9. 切 EN 后界面无中文。
