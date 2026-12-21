# P-AP-BILL · 账单（列表 / 新建 / 详情）

**必读最小文档集合**：[AI-IMPLEMENTATION-RULES.md](../AI-IMPLEMENTATION-RULES.md) → [business-lines/BL-00-Overview.md](../business-lines/BL-00-Overview.md)（§2.3、§4、§5、§6.3、§7、§9、§10）→ [business-lines/BL-01-Backend-Requirements.md](../business-lines/BL-01-Backend-Requirements.md) → [templates/T-DOCLIST.md](../templates/T-DOCLIST.md) → [templates/T-DOC.md](../templates/T-DOC.md) → [templates/T-TXN.md](../templates/T-TXN.md) → [05-Data-Grid.md](../05-Data-Grid.md) §B → [09-Accounting-Display.md](../09-Accounting-Display.md) → [P-AR-INVOICE.md](P-AR-INVOICE.md)（**母版**，本文件只给完整的字段 / 列 / 按钮表与差异，流程与状态引用母版，UI-PAGE-006）→ 本文件。

> 本文件取代旧版 P-AP-BILL（单页 `?view=bill` 录入 Tab）与 P-AP-DOCS 中的账单列表部分。旧版单页 Tab 结构、账单 / 付款同页切换、过账后预填付款表单均**由业务线取代，见 BL-00**。
>
> 子视图：**A** 列表、**B** 新建（B1 普通、B3 由采购订单转换、B4 复制；AP 没有报价，故无 B2，DD-BL-05）、**C** 详情、**D** 打印：**不适用**（BL-00 §4 未给账单打印路由：账单是收到的单据，无需本公司打印）。

## 0. 与母版的替换表

| P-AR-INVOICE | P-AP-BILL |
|---|---|
| 发票 / `inv.*` | 账单 / `bill.*` |
| 客户 / C-CUSTOMER / `party.customer` / `listParties('customer')` | 供应商 / C-VENDOR / `party.vendor` / `listParties('vendor')` |
| `inv.no` 发票号 | `ap.billNo` 账单号 |
| `doc.date` 日期 | `ap.billDate` 账单日 |
| `bl.reference` 参考号 | `bill.vendorRef` 供应商发票号（同一位置、同一宽度，DD-BL-144） |
| `ar.incomeAcct` 收入科目；选项 income + expense；兜底 `4000` | `ap.expenseAcct` 费用科目；选项 expense + asset；兜底 `6000` |
| `doc.paid` 已收 | `ap.paid` 已付（UI-ACC-022） |
| `ar.total` 总额 | `ap.total` 总额 |
| `ar.postInvoice` 过账发票 | `ap.postBill` 过账账单 |
| 登记收款 → `/ar/receipts/new` | 登记付款 → `/ap/payments/new` |
| 开具贷项通知 → `/ar/credits/new?from=invoice:` | 开具供应商贷项 → `/ap/credits/new?from=bill:` |
| 由销售订单转换 `?from=so:`；「已开票」「本次开票」 | 由采购订单转换 `?from=po:`；「已收票」「本次收票」（BL-00 §6.2 AP 文案） |
| 信用额度检查（UI-BL-052） | 无（AP 无信用额度） |
| 应收设置 | 应付设置 |
| `postARInvoice`：`invoice_no` `contact_id` `issue_date`，幂等键 `ar:inv:<号>` | `postAPBill`：`bill_no` `vendor_id` `bill_date`，幂等键 `ap:bill:<号>` |

## 1. Page ID

`P-AP-BILL`（子视图：`P-AP-BILL-LIST`、`P-AP-BILL-NEW`、`P-AP-BILL-VIEW`）。

## 2. 页面名称

账单（Bills）。Rail 子项 `nav.ap.bills`（新增，「账单 / Bills」），`nav.group.ap` 第 4 项。标题：A `bill.list.title`；B `bill.new`；C 单号 + 徽标。

## 3. 当前源文件路径

| 子视图 | 路由 | 现有源码 | 目标源码 |
|---|---|---|---|
| A | `/c/:companyID/ap/bills` | `web/src/pages/ApPage.tsx` 账单列表（`listAPBills`、`rank`） | `web/src/pages/ap/BillListPage.tsx` |
| B | `/c/:companyID/ap/bills/new`（`?party=` `?from=po:<id>` `?copy=<id>`） | `ApPage.tsx` 账单录入（`billNo` `vendorId` 账单日 `dueDate` `currency` `lines`、`mkLine` `handleBill`） | `web/src/pages/ap/BillEditPage.tsx` |
| C | `/c/:companyID/ap/bills/:docId` | 无 | `web/src/pages/ap/BillViewPage.tsx` |

旧路由 `/ap?view=bill` → B；`?view=docs` → A；`/ap?q=<号>`（`GlobalSearch.tsx` 第 230 行）→ `/ap/bills?q=<号>`（E-BL-140）；全局搜索新链接 `/ap/bills/<id>`。

## 4. 继承的页面模板

A：T-DOCLIST；B：T-DOC `NEW`（明细继承 T-TXN）；C：T-DOC `VIEW`。

## 5. 使用的公共组件

同 P-AR-INVOICE §5，C-CUSTOMER 换为 C-VENDOR；C 的 PageHeader 不渲染「打印」。

## 6. 页面结构示意图

```
A ┌ 账单                                                     [导出 ▾] [+ 新建账单] ┐
  │ 全部 │ 未结清 │ 已逾期 │ 已结清 │ 已作废                                       │
  │ [🔍 单号、供应商、供应商发票号…] [日期 ▾] [供应商 ▾] [币种 ▾]          n 条    │
  │ 账单号 │ 账单日 │ 供应商 │ 供应商发票号 │ 到期日 │ 状态 │ 总额 │ 已付 │ 余额  │
B ┌ ← 账单  新建账单 ─────────────────────────────────────────────────────────────┐
  │ 来源：采购订单 PO-000012（仅 B3）                           │ 供应商摘要        │
  │ 账单号* │ 供应商 │ 账单日* │ 到期日 │ 币种 │ 供应商发票号   │ 余额 / 逾期 /     │
  │ 备注                                                       │ 未核销 / 最近未结 │
  │ # │ 费用科目 │ 说明 │ 数量 │ 单价 │ 税码 │ 税额 │ 金额 │ 🗑 │                   │
  │ 提示                             │ 小计 · 税额 · 总计      │                   │
  │                                                   [清空] [过账账单]           │
C ┌ ← 账单  BILL-000045 [未结][已逾期 5 天]                     [复制] [更多 ▾]  ┐
  │ （只读单据头 + 明细；C-TOTALS：小计 · 税额 · 总计 · 已付 · 余额）             │
  │ [作废]                                    [开具供应商贷项] [登记付款 ▸]       │
```

## 7. 布局及尺寸

同 P-AR-INVOICE §7（A、B、C）：单据头宽度核算相同（供应商 `lg`、供应商发票号 `md`，≥ 1440 一行）。D 不适用。

## 8. 字段定义表

### 8.A 列表筛选

| 字段名称 | 所属区域 | 顺序 | 控件类型 | 宽度 | 对齐 | 默认值来源 | 必填 | 可编辑 | Tab 序 | 验证规则来源 |
|---|---|---|---|---|---|---|---|---|---|---|
| 状态条 | 状态条 | 0 | C-SEGMENTED：全部 `bl.status.all` / 未结清 `bill.filter.open`（`posted,partial`）/ 已逾期 `bill.filter.overdue`（`overdue`）/ 已结清 `status.doc.paid` / 已作废 `status.void` | 内容宽 | 左 | `?status=` | — | 是 | 1 | UI-TPL-DOCLIST-001 |
| `search.filter` 搜索（placeholder `bill.searchPh`） | Toolbar | 1 | C-SEARCHBOX | 280 | 左 | `?q=` | 否 | 是 | 2 | 无 |
| `bl.filter.date` 日期 | Toolbar | 2 | C-DATERANGE | 200 | 左 | `?from=&to=`，缺省本财年 | 否 | 是 | 3 | C-DATERANGE 项 10 |
| `party.vendor` 供应商 | Toolbar | 3 | C-VENDOR | 240 | 左 | `?party=` | 否 | 是 | 4 | 无 |
| `ledger.currency` 币种 | Toolbar | 4 | C-CURRENCY（筛选形态） | 96 | 左 | `?cur=` | 否 | 是 | 5 | 无 |

### 8.B 新建：单据头

| 字段名称 | 所属区域 | 顺序 | 控件类型 | 宽度 | 对齐 | 默认值来源 | 必填 | 可编辑 | Tab 序 | 验证规则来源 |
|---|---|---|---|---|---|---|---|---|---|---|
| `ap.billNo` 账单号 | 单据头 | 1 | C-INPUT（`maxLength=40`，`mono`） | md | 左 | `next-number?type=bill`（UI-BL-030）；失败则空 | 是 | 是 | 1 | 现有 `handleBill`：`!billNo` → `ap.err.noBillNo`；唯一性 → `bl.err.numberTaken` |
| `party.vendor` 供应商 | 单据头 | 2 | C-VENDOR（`listParties(companyID,'vendor')`，只列启用者） | lg | 左 | `?party=`；B3 / B4 取来源 `vendor_id`；否则空（现有 `vendorId`） | 否（现有可空，OQ-BL-140） | B3：Read-only（DD-BL-141）；其余是 | 2 | 来源供应商已停用 → 清空 + `bl.err.partyInactive` |
| `ap.billDate` 账单日 | 单据头 | 3 | C-DATEPICKER | md | 左 | `todayStr()`（现有）；过账后保留 | 是 | 是 | 3 | 新增 UI-PAGE-AP-BILL-003：空或非法 → Invalid |
| `doc.due` 到期日 | 单据头 | 4 | C-DATEPICKER | md | 左 | UI-BL-050：账单日 + 供应商账期 → + 应付设置默认账期 → + 1 个月（现有兜底） | 否 | 是 | 4 | 格式非法 → Invalid |
| `ledger.currency` 币种 | 单据头 | 5 | C-CURRENCY | xs | 左 | 供应商 `currency` → 本位币；B3 / B4 取来源 | 是 | B3：Read-only；其余是 | 5 | C-CURRENCY 项 10 |
| `bill.vendorRef` 供应商发票号 | 单据头 | 6 | C-INPUT（`maxLength=60`） | md | 左 | 空；B3 / B4 不预填（每张供应商发票号不同） | 否 | 是 | 6 | 无（重复不拦截，OQ-BL-141） |
| `bl.memo` 备注 | 单据头（独占一行） | 7 | C-INPUT（`maxLength=500`） | fill | 左 | 空；B3 取来源 `memo`；B4 不复制 | 否 | 是 | 7 | 无 |

本页没有汇率字段（后端按日期查找）。脏判断同母版 §8.B（供应商发票号代替参考号）。

### 8.C 详情：单据头（只读）

同母版 §8.C；值：`bill_no`、`vendor_name`（link → `/ap/vendors/:vendor_id`）、`bill_date`、`due_date`、`currency`、`vendor_ref`、`memo`。

### 新增文案

| key | 中文 | English |
|---|---|---|
| `nav.ap.bills` | 账单 | Bills |
| `bill.list.title` | 账单 | Bills |
| `bill.new` | 新建账单 | New bill |
| `bill.searchPh` | 单号、供应商、供应商发票号… | Number, vendor, vendor invoice #… |
| `bill.filter.open` | 未结清 | Open |
| `bill.filter.overdue` | 已逾期 | Overdue |
| `bill.vendorRef` | 供应商发票号 | Vendor invoice # |
| `bill.empty` | 还没有账单 | No bills yet |
| `bill.emptyHint` | 登记第一张供应商账单后，这里会列出全部账单及其付款状态。 | Bills and their payment status will be listed here. |
| `bill.posted` | 账单 {no} 已过账 · 总计 {total} {cur} | Bill {no} posted · Total {total} {cur} |
| `bill.voided` | 账单 {no} 已作废 | Bill {no} voided |
| `bill.voidedAt` | 已于 {date} 作废 · {reason} | Voided on {date} · {reason} |
| `bill.void.title` | 作废账单 {no}？ | Void bill {no}? |
| `bill.void.body` | 系统将以原账单日期生成冲销分录，作废后不可恢复。 | A reversing entry will be posted on the bill date. This cannot be undone. |
| `bill.registerPayment` | 登记付款 | Register payment |
| `bill.createCredit` | 开具供应商贷项 | Create vendor credit |
| `bill.col.orderedQty` | 订单数量 | Ordered |
| `bill.col.billedQty` | 已收票 | Billed |
| `bill.col.thisQty` | 本次收票 | This bill |
| `ap.err.noBillNo` | 请填写账单号 | Enter a bill number |
| `ap.err.lineIncomplete` | 需要科目与单价 | Account and unit price are required |

旧版 `ap.tab.*` `ap.toast.goPayment` 不再使用；`ap.toast.posted` 由 `bill.posted` 取代。

## 9. 表格列定义表

### 9.A 列表（`rowMuted = status === 'void'`，默认排序 `-date`，行主动作 → C）

| 列名称 | 顺序 | 默认宽 | 最小宽 | 最大宽 | 自适应 | 数据类型 | 编辑方式 | 对齐 | 数字格式 | 冻结 | 可见性 |
|---|---|---|---|---|---|---|---|---|---|---|---|
| `ap.billNo` 账单号 | 1 | 120 | 120 | 120 | 固定，sortable | `code`（`mono`，link） | 只读 | 左 | — | 左 | 始终 |
| `ap.billDate` 账单日 | 2 | 104 | 104 | 104 | 固定，sortable | `date` | 只读 | 左 | UI-ACC-050 | — | 始终 |
| `party.vendor` 供应商 | 3 | — | 200 | — | flex，sortable | `text`（空 → `—`） | 只读 | 左 | — | — | 始终 |
| `bill.vendorRef` 供应商发票号 | 4 | 140 | 140 | 140 | 固定 | `text` | 只读 | 左 | — | — | 视口宽 < 1440 时隐藏 |
| `doc.due` 到期日 | 5 | 104 | 104 | 104 | 固定，sortable | `date`（逾期着色 UI-ACC-045） | 只读 | 左 | UI-ACC-050 | — | 始终 |
| `doc.status` 状态 | 6 | 160 | 160 | 160 | 固定 | `badge`（`DocStatusBadge` + `bl.overdueDays`） | 只读 | 左 | — | — | 始终 |
| `ledger.currency` 币种 | 7 | 64 | 64 | 64 | 固定 | `code` | 只读 | 左 | — | — | 仅 `totals.length > 1` |
| `ap.total` 总额 | 8 | 128 | 128 | — | 金额自适应，sortable | `money` | 只读 | 右 | UI-ACC-001 | — | 始终 |
| `ap.paid` 已付 | 9 | 128 | 128 | — | 金额自适应 | `money` | 只读 | 右 | UI-ACC-001 | — | 视口宽 < 1440 时隐藏 |
| `doc.owing` 余额 | 10 | 128 | 128 | — | 金额自适应，sortable | `money` | 只读 | 右 | UI-ACC-001 | — | 始终 |

合计行同母版 §9.A。

### 9.B 新建：明细（C-EDITGRID）

行类型、`createRow`、`isBlankRow` 同母版 §9.B（`account` 兜底 `'6000'`，现有 `mkLine()`）。

| 列名称 | 顺序 | 默认宽 | 最小宽 | 最大宽 | 自适应 | 数据类型 | 编辑方式 | 对齐 | 数字格式 | 冻结 | 可见性 |
|---|---|---|---|---|---|---|---|---|---|---|---|
| （行号） | 0 | 36 | 36 | 36 | 固定 | — | 只读 | 中 | — | 左 | 始终 |
| `ap.expenseAcct` 费用科目 | 1 | 220 | 220 | 220 | 固定 | `account` | C-ACCOUNT；选项 = `accountOptions(rows.filter(类型 ∈ expense, asset))`（现有 `expenseOptions`） | 左 | — | — | 始终 |
| `ar.desc` 说明（现有 AP 代码即复用此 key） | 2 | — | 160 | — | flex | `text`（`maxLength=200`） | 文本 | 左 | — | — | 始终 |
| `doc.qty` 数量 | 3 | 72 | 72 | 72 | 固定 | `qty` | C-MONEY（`minDecimals=0 maxDecimals=4`） | 右 | UI-ACC-005 | — | 始终（B3 被替换，见下） |
| `doc.price` 单价 | 4 | 112 | 112 | — | 金额自适应 | `money` | C-MONEY（`minDecimals=2 maxDecimals=4`） | 右 | UI-ACC-005 | — | 始终 |
| `doc.tax` 税码 | 5 | 140 | 140 | 140 | 固定 | `tax` | C-TAX | 左 | — | — | 始终 |
| `doc.taxAmount` 税额 | 6 | 104 | 104 | — | 金额自适应 | `readonly`，`calculated`（预览） | 计算（后端） | 右 | UI-ACC-001 | — | BL-3 起 |
| `doc.amount` 金额 | 7 | 120 | 120 | — | 金额自适应 | `readonly`，`calculated` | UI-ACC-024 | 右 | UI-ACC-001 | — | 始终 |
| （删除） | 8 | 32 | 32 | 32 | 固定 | — | C-ICONBUTTON | 中 | — | 右 | 始终 |

B3 替换列（第 3 列「数量」→ 三列）：

| 列名称 | 顺序 | 默认宽 | 最小宽 | 最大宽 | 自适应 | 数据类型 | 编辑方式 | 对齐 | 数字格式 | 冻结 | 可见性 |
|---|---|---|---|---|---|---|---|---|---|---|---|
| `bill.col.orderedQty` 订单数量 | 3a | 80 | 80 | 80 | 固定 | `qty`，`readonly` | 只读 | 右 | UI-ACC-005 | — | 仅 B3 |
| `bill.col.billedQty` 已收票 | 3b | 80 | 80 | 80 | 固定 | `qty`，`readonly` | 只读 | 右 | UI-ACC-005 | — | 仅 B3 |
| `bill.col.thisQty` 本次收票 | 3c | 88 | 88 | 88 | 固定 | `qty` | C-MONEY（不允许负数），默认剩余数量 | 右 | UI-ACC-005 | — | 仅 B3 |

粘贴 / 填充列顺序同现有 `pasteGrid` / `fillDown`：account, description, qty, unit_price, tax。列业务校验同母版 §9.B（错误 key 换为 `ap.err.lineIncomplete`；超量 `bl.err.qtyExceeds`）。C-TOTALS 同母版。

### 9.C 详情

同母版 §9.C；C-TOTALS「已付」用 `ap.paid`。

## 10. 按钮定义表

### 10.A 列表

| 按钮 | 位置 | 变体 | 文案 key | 快捷键 | 可用条件 | 确认 | 操作后 |
|---|---|---|---|---|---|---|---|
| 新建账单 | PageHeader 右最右 | primary + `Plus` | `bill.new` | `Alt+N` | 始终 | 无 | 跳 B（带 `?party=`） |
| 导出 | PageHeader 右 | secondary 菜单 | `bl.export` | — | BL-2 起 | 见 UI-TPL-DOCLIST-010 | 下载 CSV |
| 清除筛选 | Toolbar | link | `search.clear` | — | 筛选非默认 | 无 | 恢复默认 |

### 10.B 新建

| 按钮 | 位置 | 变体 | 文案 key | 快捷键 | 可用条件 | 确认 | 操作后 |
|---|---|---|---|---|---|---|---|
| 返回 | PageHeader 左 | link + `ArrowLeft` | `bill.list.title` | `Alt+←` | 始终 | 脏时 UI-BUTTON-051 | 回 A |
| 清空（B1 / B4）/ 取消（B3） | ActionBar 右组 | secondary | `action.clear` / `common.cancel` | — | 非提交中 | 脏时确认 | 同母版 |
| 过账账单 | ActionBar 右组最右 | primary | `ap.postBill`（现有） | `Ctrl+Enter` | 同母版 | 无 | 同母版 §12.B 步骤 8（Toast `bill.posted`，动作「查看」「登记付款」） |
| 删除行 | 表格行内 | danger-ghost 图标 | `ui.grid.deleteRow` | `Ctrl+Delete` | 非尾部空行 | 无 | UI-GRID-057 |

### 10.C 详情

| 按钮 | 位置 | 变体 | 文案 key | 快捷键 | 渲染条件 | 可用条件 / Disabled 原因 | 确认 | 操作后 |
|---|---|---|---|---|---|---|---|---|
| 复制 | PageHeader 右 1 | secondary + `Copy` | `bl.copy` | — | 全部 | — | 无 | B4 |
| 更多 | PageHeader 右 2 | secondary 菜单 | `bl.more` | — | 全部 | — | — | `bl.gl.view`（`Alt+G`，BL-2 起）、`bl.viewParty` |
| 作废 | ActionBar 左组 | danger secondary | `bl.void` | — | `posted` | `amount_paid > 0` → Disabled `bl.void.hasAlloc` | C-CONFIRM danger：`bill.void.title` / `bill.void.body`，原因必填 | `POST …/bills/:id/void`；Toast `bill.voided` |
| 开具供应商贷项 | ActionBar 右组 1 | secondary；`paid` 时 primary + `ChevronRight` | `bill.createCredit` | `Alt+C` | `posted` `partial` `paid` | — | 无 | `/ap/credits/new?from=bill:<id>` |
| 登记付款 | ActionBar 右组 2 | primary + `ChevronRight` | `bill.registerPayment` | `Alt+R` | `posted` `partial` | — | 无 | `/ap/payments/new?party=<vendor_id>&doc=<id>` |

不渲染「打印」（D 不适用），`Ctrl+P` 在本页不拦截（保持浏览器默认）。

## 11. Tab 顺序及默认焦点

同母版 §11（名词按 §0 替换）。B3 默认焦点 = 第 1 行「本次收票」。

## 12. 用户操作流程

同母版 §12（名词按 §0 替换），差异：

- B2 不存在；B3 来源为采购订单（`?from=po:<id>`，状态 MUST 为 `open` / `partial`），请求体 `source_type: 'po'`。
- 步骤 3 无信用额度检查。
- 步骤 7 现有字段：`bill_no`、`vendor_id: vendorId || undefined`、`currency`、`bill_date`、`due_date`、`idempotency_key: 'ap:bill:' + billNo`、`lines[]`（同母版）；追加 `vendor_ref`、`memo`（后端缺口同母版 §16）。
- 步骤 8：Toast `bill.posted`，动作「查看」与 `bill.registerPayment`（→ `/ap/payments/new?party=&doc=`）；B3 成功跳转 C。
- 12.C 无打印。

## 13. 不同业务状态下的页面表现

同母版 §13（`ap.paid`、`bill.*` 文案；无打印列）。

## 14. 加载、空数据及异常状态

同母版 §14：`bill.empty` / `bill.emptyHint`；选择器空态 `ui.sel.noVendors`。

## 15. 不同窗口尺寸下的表现

同母版 §15（隐藏列为「供应商发票号」「已付」）。

## 16. 与其他页面的一致性要求

- 与 P-AR-INVOICE 对称（UI-ACC-042），并排截图除名词外布局重合。
- **P-AP-ORDER（转出侧）约定**：采购订单详情「转为账单」跳转 `/ap/bills/new?from=po:<id>`；本页读取 `lines[].id` → `source_line_id`、`lines[].qty` → 订单数量、`lines[].invoiced_qty` → 已收票；请求体每个来源行带 `source_line_id`；订单状态由后端更新。
- P-AP-PAYMENT：「登记付款」→ `/ap/payments/new?party=&doc=`，付款页预勾选。
- P-AP-CREDIT：以本页为母版。
- 全局搜索：账单链接改为 `/ap/bills/<id>`；旧 `/ap?q=` 重定向到 `/ap/bills?q=`。

## 17. 必须保留的现有功能

1. 账单号、供应商（可空）、账单日、到期日（「+1 个月」保留为兜底）、币种。
2. 明细行：费用科目（expense 与 asset 类；兜底默认 6000）、说明、数量（默认 1）、单价、税码（可空）、行金额。
3. Excel 多行粘贴自动加行；拖拽 / `Ctrl+D` 填充；列顺序 account, description, qty, unit_price, tax。
4. Enter 换行、Tab 逐格、↑↓ 同列。
5. 过账后显示账单号与后端返回的合计。
6. 过账后可一步进入该账单的付款（旧：预填付款表单；新：Toast 动作「登记付款」→ 付款页预勾选）。
7. 幂等键 `ap:bill:<账单号>`。
8. 列表：账单号、供应商、账单日、到期、状态、总额、已付、余额；逾期到期日标红；「已付」列用 `ap.paid`（不是 `doc.paid`）。
9. 列表 `?q=` 过滤；匹配数 / 总数显示；过账后刷新。
10. `DocStatusBadge` 判定与现有译文。

由业务线取代：单页三 Tab 结构；P-AP-DOCS 的 C-SEGMENTED 切换与前端 `rank()` 过滤；过账后预填 `PAY-<账单号>`。

## 18. 禁止修改的内容

- `postAPBill` 现有字段构造方式与 `idempotency_key` 规则（只允许追加 §12 所列新字段）。
- 税额、合计、汇率的计算（后端）；科目过滤条件（expense + asset）、兜底默认科目 `6000`、默认数量 `1`。
- `lib/` 现有函数；`DocStatusBadge` 判定；错误码映射；现有译文；路由前缀 `/c/:companyID/ap`；后端代码。

## 19. 验收标准

1. 母版 §19 第 1～9、11、12 条按 §0 替换后全部通过（第 10 条打印不适用）。
2. 相同输入下 `postAPBill` 请求体现有字段与改造前逐字段相同。
3. 中文界面「已付」列标题为「已付」；C-TOTALS 同。
4. 与 P-AR-INVOICE 并排截图（列表、新建、详情各一组）：除名词与「打印」按钮外布局重合。
5. 详情 PageHeader 无「打印」；按 `Ctrl+P` 出现浏览器自带打印（未被拦截）。
