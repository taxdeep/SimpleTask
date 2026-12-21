# P-AP-PAYMENT · 付款（列表 / 新建 / 详情）

**必读最小文档集合**：[AI-IMPLEMENTATION-RULES.md](../AI-IMPLEMENTATION-RULES.md) → [business-lines/BL-00-Overview.md](../business-lines/BL-00-Overview.md)（§2.3、§4、§5、§6.4、§7、§9、§10）→ [business-lines/BL-01-Backend-Requirements.md](../business-lines/BL-01-Backend-Requirements.md)（§1、§2.1、§2.2、§2.4、§2.5、§2.6、§2.9、§2.10）→ [templates/T-DOCLIST.md](../templates/T-DOCLIST.md) → [templates/T-DOC.md](../templates/T-DOC.md)（重点 §8）→ [components/08-business-line.md](../components/08-business-line.md) → [components/03-accounting-inputs.md](../components/03-accounting-inputs.md)（C-MONEY、C-CURRENCY、C-VENDOR）→ [09-Accounting-Display.md](../09-Accounting-Display.md) → [P-AR-RECEIPT.md](P-AR-RECEIPT.md)（镜像页，本文件 §12～§14 引用其流程）→ 本文件。

本页与 P-AR-RECEIPT **结构、布局、快捷键、算法完全相同**（UI-BL-001、UI-ACC-042）。下文给出本页完整的字段与列定义；流程与状态描述按 §16 的名词替换表引用 P-AR-RECEIPT，替换后逐字适用。

## 1. Page ID

`P-AP-PAYMENT`。子视图：

| 子视图 ID | 路由 | 模板 | 阶段 |
|---|---|---|---|
| P-AP-PAYMENT-LIST | `/c/:id/ap/payments` | T-DOCLIST | BL-1 |
| P-AP-PAYMENT-NEW | `/c/:id/ap/payments/new`（`?party=` `?doc=`） | T-DOC `NEW` + §8 | BL-1（贷项行 BL-2） |
| P-AP-PAYMENT-VIEW | `/c/:id/ap/payments/:docId` | T-DOC `VIEW` + §8 | BL-1（作废、会计分录 BL-2） |

## 2. 页面名称

付款（Payments / Pay Bills）。

| 位置 | key | 中文 | English |
|---|---|---|---|
| Rail 子项、列表标题、详情返回链接 | `pay.title`（新增） | 付款 | Payments |
| 新建页标题、列表「新建」按钮 | `pay.new`（新增） | 新建付款 | New payment |
| 详情页标题 | 单号（数据） | — | — |

## 3. 当前源文件路径

被取代：`web/src/pages/ApPage.tsx`（状态 `payNo` `payVendorId` `payAmount` `payDate` `currency` `lastBillID` `allocFor` `allocAuto`；函数 `handlePayment` `openAlloc` `reloadDocs`；派生 `allocPayment` `lastBill` `applyToLast` `shownPayments`）、`web/src/components/AllocationPanel.tsx`（`mod="ap"`）。复用：`components/StatusBadge.tsx` 的 `AllocStatusBadge`；`lib/api.ts` 的 `postAPPayment` `listAPPayments` `listAllocations` `allocate` `unallocate` `listBankAccounts` `listChartAccounts`；类型 `PaymentListItem`（字段 `vendor_id` `vendor_name`）。

新实现文件（建议）：`web/src/pages/ap/PaymentList.tsx`、`PaymentDoc.tsx`；核销表复用 `components/biz/AllocTable.tsx`（`mod="ap"`）。

## 4. 继承的页面模板

同 P-AR-RECEIPT §4（T-DOCLIST；T-DOC `NEW` / `VIEW` + §8；无 `EDIT`）。例外 E-BL-160～163 同样适用于本页（登记于 P-AR-RECEIPT §7）。

## 5. 使用的公共组件

同 P-AR-RECEIPT §5，C-CUSTOMER 换为 C-VENDOR。

## 6. 页面结构示意图

### A. 列表

```
┌ PageHeader：付款                                            [导出 ▾] [+ 新建付款] ┐
├ 状态条：全部 188 │ 有未核销余额 5 │ 已全部核销 180 │ 已作废 3                    ┤
├ Toolbar：[🔍 单号、供应商、参考号…] [日期 本年 ▾] [供应商 ▾] [币种 ▾]   5 条     ┤
│ 单号 ▼   │ 日期       │ 供应商       │ 付款账户     │ 方式 │ 状态      │ 金额 │ 已核销 │ 未核销 │
│ PAY-0188 │ 2026-12-18 │ Bolt Supply  │ 招行 · 1010  │ 转账 │ [已核销]  │ …    │ …      │ 0.00   │
```

### B. 新建

```
┌ PageHeader：← 付款  新建付款                                                       ┐
│┌ C-DOCLAYOUT ──────────────────────────────────────────────┐┌ 右侧栏：供应商摘要 ┐│
││ 单号*      供应商            付款日*     付款账户*           ││ 余额 / 逾期 /       ││
││ 币种*  金额          方式       参考号                       ││ 未核销（预付）      ││
││ 备注                                                         ││ 最近未结单据        ││
│├ 待核销单据 ────────────────────────────────────────────────┤│                     ││
││ ☑│单号     │供应商发票号│类型│日期│到期日│状态│原额│余额│本次付款 ││                     ││
│├────────────────────────────────────────────────────────────┤│                     ││
││ 未分配提示                                  │ 付款金额 / 已分配 / 贷项抵减 / 未分配 ││
│└────────────────────────────────────────────────────────────┘└─────────────────────┘│
├ ActionBar：[按到期日自动分配 Alt+A][清除分配]   Ctrl+Enter 过账   [清空][过账付款] ┤
```

### C. 详情

同 P-AR-RECEIPT §6 C（「收款」→「付款」，「客户」→「供应商」，「存入账户」→「付款账户」，待核销表多「供应商发票号」列）。

## 7. 布局及尺寸

同 P-AR-RECEIPT §7（含单据头 2 行规则与 E-BL-160～163）。核销表比 AR 多一列「供应商发票号」（120），该列在 1280–1439 时隐藏（与「日期」一起），以保持与 AR 相同的最小宽度。

## 8. 字段定义表

### 8.1 NEW 单据头

| 字段名称 | 所属区域 | 顺序 | 控件类型 | 宽度 | 对齐 | 默认值来源 | 必填 | 可编辑 | Tab 序 | 验证规则来源 |
|---|---|---|---|---|---|---|---|---|---|---|
| `ap.paymentNo` 付款单号 | 单据头 | 1 | C-INPUT（`maxLength=40`，`mono`） | md | 左 | `next-number?type=payment`（UI-BL-030） | 是 | 是 | 1 | 空 → `ap.err.noPayNo`；唯一性 → `bl.err.numberTaken` |
| `party.vendor` 供应商 | 单据头 | 2 | C-VENDOR（`emptyLabel = t('party.select')`，选项 `vendor` / `both` 且 `is_active`） | xl | 左 | `?party=`；`?doc=` 时取该账单的 `vendor_id` | 否 | 是 | 2 | 已停用 → `bl.err.partyInactive` |
| `ap.paymentDate` 付款日 | 单据头 | 3 | C-DATEPICKER | md | 左 | 今天；过账后保留 | 是 | 是 | 3 | 空 / 非法 → Invalid |
| `pay.account` 付款账户 | 单据头 | 4 | C-COMBOBOX（选项同 UI-PAGE-AR-RECEIPT-005，现金项文案 `pay.cashAccount`） | lg | 左 | 应付设置 `default_bank_account` → `1000` → 第一项（同 UI-PAGE-AR-RECEIPT-006）；过账后保留 | 是 | 是 | 4 | 后端校验科目类型 |
| `ledger.currency` 币种 | 单据头 | 5 | C-CURRENCY | xs | 左 | UI-BL-050；`?doc=` 时 = 账单币种且 Read-only | 是 | 是（`?doc=` 时否） | 5 | C-CURRENCY 项 10 |
| `doc.amount` 金额 | 单据头 | 6 | C-MONEY（`maxDecimals=2`，不允许负数） | md | 右 | 空；`?doc=` 时 = 账单余额 | 否（空时按分配合计补填） | 是 | 6 | 同 P-AR-RECEIPT（错误 key `ap.err.noPayAmount`） |
| `rcpt.method` 方式 | 单据头 | 7 | C-SELECT（`bl.method.*`） | sm | 左 | `transfer`；过账后保留 | 否 | 是 | 7 | — |
| `bl.reference` 参考号 | 单据头 | 8 | C-INPUT（`maxLength=60`，placeholder `rcpt.referencePh`） | lg | 左 | 空 | 否 | 是 | 8 | — |
| `bl.memo` 备注 | 单据头末行 | 9 | C-INPUT（`maxLength=500`） | fill | 左 | 空 | 否 | 是 | 9 | — |

（「方式」「参考号」的文案 key 与 AR 共用 `rcpt.method`、`rcpt.referencePh`：这两个词在收付款中相同。）

### 8.2 核销表行内字段

同 P-AR-RECEIPT §8.2，列头文案：账单行 `pay.alloc.thisPayment`（本次付款）、贷项行 `rcpt.alloc.creditUse`（本次使用）；VIEW 待核销段列头 `alloc.thisTime`。脏判断规则同 P-AR-RECEIPT。

### 8.3 页面规则

| 编号 | 级别 | 规则 |
|---|---|---|
| UI-PAGE-AP-PAYMENT-001 | MUST | P-AR-RECEIPT 的 UI-PAGE-AR-RECEIPT-001～016 按 §16 名词替换表**逐条适用**于本页，编号对应为本页 001～016（例如本页 008 = 自动分配，沿用 `fill()`）。下列 017～019 为本页补充。 |
| UI-PAGE-AP-PAYMENT-017 | MUST | 过账请求体（一次 `postAPPayment`）：`payment_no`、`vendor_id: 供应商 || undefined`（**沿用现有 AP 字段名 `vendor_id`**，不是 `contact_id`）、`currency`、`payment_date`、`amount`、`allocations: [{ doc_id, amount: plainUnits(toUnits(v), 4) }]`、`account_code`、`method`、`reference`、`memo`、`credit_applications`（BL-2）、`idempotency_key: 'ap:pay:' + payment_no`（现有规则）；不再发送 `bill_id`。 |
| UI-PAGE-AP-PAYMENT-018 | MUST | 候选账单来源：`GET /ap/bills?party=&currency=&status=posted,partial&sort=due&limit=500`；贷项来源：`GET /ap/credits?party=&currency=&status=unallocated`（BL-2）。前端仍执行现有 `candidates` 判定（`vendor_id` 对 `partyId`）。 |
| UI-PAGE-AP-PAYMENT-019 | MUST | 核销 / 撤销调用 `allocate(companyID, 'ap', payment.id, items)`、`unallocate(companyID, 'ap', a.id)`、`listAllocations(companyID, 'ap', { payment_id })`（现有）。作废：`POST /ap/payments/{id}/void`（BL-01 §2.5）。 |

## 9. 表格列定义表

### 9.1 LIST

数据：`GET /ap/payments?…`；默认 `-date`；`rowMuted = status === 'void'`。状态条同 P-AR-RECEIPT §9.1（key `pay.status.unallocated`「有未核销余额」、`pay.status.allocated`「已全部核销」、`bl.status.all`、`status.void`；`allocated` 依赖 OQ-BL-161）。搜索 placeholder `pay.searchPh`。

| 列名称 | 顺序 | 默认宽 | 最小宽 | 最大宽 | 自适应 | 数据类型 | 编辑方式 | 对齐 | 数字格式 | 冻结 | 可见性 |
|---|---|---|---|---|---|---|---|---|---|---|---|
| `ap.paymentNo` 单号 | 1 | 120 | 120 | 120 | 固定；`sortable` | `code`（link → 详情） | 只读 | 左 | — | 左 | 始终 |
| `ap.paymentDate` 日期 | 2 | 104 | 104 | 104 | 固定；`sortable` | `date` | 只读 | 左 | UI-ACC-050 | — | 始终 |
| `party.vendor` 供应商（`vendor_name`） | 3 | — | 200 | — | flex；`sortable` | `text`（空 → `—`） | 只读 | 左 | — | — | 始终 |
| `pay.account` 付款账户 | 4 | 160 | 160 | 160 | 固定 | `text`（同 AR 规则） | 只读 | 左 | — | — | < 1440 隐藏 |
| `rcpt.method` 方式 | 5 | 72 | 72 | 72 | 固定 | `text` | 只读 | 左 | — | — | < 1440 隐藏 |
| `doc.status` 状态 | 6 | 160 | 160 | 160 | 固定 | `badge`（`AllocStatusBadge`） | 只读 | 左 | — | — | 始终 |
| `ledger.currency` 币种 | 7 | 64 | 64 | 64 | 固定 | `code` | 只读 | 左 | — | — | 仅 `totals.length > 1` |
| `doc.amount` 金额 | 8 | 128 | 128 | — | 金额自适应；`sortable` | `money` | 只读 | 右 | UI-ACC-001 | — | 始终 |
| `alloc.allocated` 已核销 | 9 | 128 | 128 | — | 金额自适应 | `money` | 只读 | 右 | UI-ACC-001 | — | 始终 |
| `alloc.unallocated` 未核销 | 10 | 128 | 128 | — | 金额自适应；`sortable` | `money` | 只读 | 右 | UI-ACC-001 | — | 始终 |

### 9.2 NEW 核销表

| 列名称 | 顺序 | 默认宽 | 最小宽 | 最大宽 | 自适应 | 数据类型 | 编辑方式 | 对齐 | 数字格式 | 冻结 | 可见性 |
|---|---|---|---|---|---|---|---|---|---|---|---|
| 勾选 | 1 | 40 | 40 | 40 | 固定 | `custom` | C-CHECKBOX | 中 | — | 左 | 始终 |
| `bl.col.number` 单号 | 2 | 120 | 120 | 120 | 固定 | `code`（link） | 只读 | 左 | — | 左 | 始终 |
| `bill.vendorRef` 供应商发票号（`vendor_ref`，P-AP-BILL 定义的 key） | 3 | 120 | 120 | 120 | 固定 | `text`（空 → `—`；贷项行 `—`） | 只读 | 左 | — | — | < 1440 隐藏 |
| `bl.col.type` 类型 | 4 | 64 | 64 | 64 | 固定 | `text`（`doc.type.bill` / `doc.type.vcredit`） | 只读 | 左 | — | — | 始终 |
| `doc.date` 日期 | 5 | 104 | 104 | 104 | 固定 | `date` | 只读 | 左 | UI-ACC-050 | — | < 1440 隐藏 |
| `doc.due` 到期日 | 6 | 104 | 104 | 104 | 固定 | `date`（空 → `—`） | 只读 | 左 | UI-ACC-050 | — | 始终 |
| `doc.status` 状态 | 7 | — | 160 | — | flex | `badge`（账单状态 + 已逾期；贷项状态见 P-AP-CREDIT） | 只读 | 左 | — | — | 始终 |
| `rcpt.col.original` 原额 | 8 | 128 | 128 | — | 金额自适应 | `money`（贷项为负） | 只读 | 右 | UI-ACC-001 | — | < 1280 隐藏 |
| `doc.owing` 余额 | 9 | 128 | 128 | — | 金额自适应 | `money`（贷项为负；含贷项抵减次要文字） | 只读 | 右 | UI-ACC-001 | — | 始终 |
| 本次付款 / 本次使用 | 10 | 128 | 128 | — | 金额自适应 | `custom` | C-MONEY | 右 | UI-ACC-001 | 右 | 始终 |

合计行同 P-AR-RECEIPT §9.2。

### 9.3 VIEW「已核销」

同 P-AR-RECEIPT §9.3，第 1 列表头 `ap.billNo`（账单号），`listAllocations(companyID, 'ap', …)`。

### 9.4 VIEW「待核销单据」

同 §9.2，去掉「类型」列，末列表头 `alloc.thisTime`；无供应商的历史付款增加「供应商」列并显示 `alloc.noParty`。

### 9.5 会计分录抽屉

同 T-DOC UI-TPL-DOC-040/041。

## 10. 按钮定义表

| 按钮 | 位置 | 变体 | 文案 key | 快捷键 | 可用条件 | 确认 | 操作后 |
|---|---|---|---|---|---|---|---|
| 新建付款 | LIST PageHeader 右 | primary + `Plus` | `pay.new` | `Alt+N` | 始终 | — | `/ap/payments/new`（带 `?party=`） |
| 批量付款 | LIST PageHeader 右（新建付款之前） | secondary | `paybills.title` | — | BL-4 起渲染 | — | `/ap/pay-bills`（带 `?party=`） |
| 导出 | LIST PageHeader 右 | secondary + `ChevronDown` | `bl.export` | — | BL-2 起 | — | UI-TPL-DOCLIST-010 |
| 按到期日自动分配 | NEW / VIEW ActionBar 左组 | secondary | `alloc.auto` | `Alt+A` | 同 P-AR-RECEIPT | 有输入时确认 | `fill()` |
| 清除分配 | NEW / VIEW ActionBar 左组 | secondary | `rcpt.clearAlloc` | — | 同 P-AR-RECEIPT | 无 | 清空 |
| 清空 | NEW ActionBar 右组 | secondary | `action.clear` | — | 非提交中 | 脏时 UI-BUTTON-051 | 重置（保留付款日、付款账户、方式、币种） |
| 过账付款 | NEW ActionBar 右组最右 | primary | `ap.postPayment` | `Ctrl+Enter` | 非提交中 | 无 | UI-PAGE-AP-PAYMENT-017 + 011 |
| 作废 | VIEW ActionBar 左组第一个 | secondary `danger` | `pay.void` | — | BL-2；同 P-AR-RECEIPT | 是（含原因，标题 `pay.voidConfirm`） | 同 P-AR-RECEIPT |
| 确认核销 | VIEW ActionBar 右组最右 | primary | `alloc.confirm` | `Ctrl+Enter` | 同 P-AR-RECEIPT | 无 | `allocate(…,'ap',…)` |
| 新建付款（VIEW） | VIEW ActionBar 右组最右 | primary | `pay.new` | `Alt+N` | 已全部核销或已作废 | — | `/ap/payments/new?party=<该供应商>` |
| 撤销 | VIEW 已核销行内 | link（危险色） | `alloc.remove` | — | 同 P-AR-RECEIPT | 是 | `unallocate(…,'ap',…)` |
| 更多 → 查看会计分录 | VIEW PageHeader 右 | C-MENU 项 | `bl.gl.view` | `Alt+G` | BL-2 | — | 抽屉 |
| 右侧栏开关 | PageHeader 右端（< 1440） | IconButton `PanelRight` | `bl.aside.toggle` | `Ctrl+.` | < 1440 | — | UI-TPL-DOC-024 |

「批量付款」入口是 AP 相对 AR 的唯一按钮差异（BL-00 §2.3：AP 设批量付款，DD-BL-06）。

## 11. Tab 顺序及默认焦点

同 P-AR-RECEIPT §11（「客户」→「供应商」，「存入账户」→「付款账户」）。

## 12. 用户操作流程

同 P-AR-RECEIPT §12 流程 1～5，按 §16 替换名词；请求按 UI-PAGE-AP-PAYMENT-017。另有：

**流程 6：一次付多家供应商** → 列表「批量付款」进入 P-AP-PAYBILLS（BL-4）。

## 13. 不同业务状态下的页面表现

同 P-AR-RECEIPT §13（徽标映射相同，`AllocStatusBadge`）。

## 14. 加载、空数据及异常状态

同 P-AR-RECEIPT §14；空状态文案 `pay.empty`、`pay.emptyHint`。

## 15. 不同窗口尺寸下的表现

同 P-AR-RECEIPT §15，另：1280–1439 时核销表隐藏「日期」「供应商发票号」两列。

## 16. 与其他页面的一致性要求

名词替换表（P-AR-RECEIPT → 本页）：

| P-AR-RECEIPT | P-AP-PAYMENT |
|---|---|
| 收款 / 收款单 / 收款日 | 付款 / 付款单 / 付款日 |
| 客户 `party.customer`、C-CUSTOMER、`contact_id` / `contact_name` | 供应商 `party.vendor`、C-VENDOR、`vendor_id` / `vendor_name` |
| 发票 `inv.no`、`/ar/invoices` | 账单 `ap.billNo`、`/ap/bills` |
| 贷项通知单 `/ar/credits` | 供应商贷项 `/ap/credits` |
| 存入账户 `rcpt.account` | 付款账户 `pay.account` |
| 本次收款 `rcpt.alloc.thisReceipt` | 本次付款 `pay.alloc.thisPayment` |
| 预收款 | 预付款 |
| `postARReceipt`、`'ar'`、`ar:rcpt:` | `postAPPayment`、`'ap'`、`ap:pay:` |
| `rcpt.*`（标题、空态、Toast、作废） | `pay.*` |
| 发票详情「登记收款」（`?doc=`） | 账单详情「登记付款」（`?doc=`） |
| — | 列表 PageHeader「批量付款」；核销表「供应商发票号」列 |

其余一致性要求同 P-AR-RECEIPT §16；核销表组件与 P-AR-RECEIPT、P-AP-PAYBILLS 共用。

## 17. 必须保留的现有功能

同 P-AR-RECEIPT §17 的 12 条（名词按上表替换：`vendor_id`、幂等键 `ap:pay:<付款单号>`、`mod="ap"`）。**由业务线取代**（DD-BL-02）的项目同 P-AR-RECEIPT §17 末段（`PAY-<账单号>` 预填、`applyToLast` / `bill_id`、过账后自动打开核销、共用 `currency`、`?view=payment` 与旧参数重定向到 `/ap/payments/new` 或 `/ap/payments/<id>`）。

## 18. 禁止修改的内容

同 P-AR-RECEIPT §18（接口换为 `postAPPayment`；`vendor_id` 字段名不得改为 `contact_id`）。

## 19. 验收标准

1. P-AR-RECEIPT §19 第 1～11 条按名词替换后全部通过（请求为 `POST …/ap/payments`，`idempotency_key = ap:pay:<单号>`，含 `vendor_id`，无 `bill_id`）。
2. 同一组操作在 P-AR-RECEIPT 与本页截图对比：除名词、「供应商发票号」列与「批量付款」按钮外布局一致。
3. 界面无硬编码中文。

### 新增文案

| key | 中文 | English |
|---|---|---|
| `pay.title` | 付款 | Payments |
| `pay.new` | 新建付款 | New payment |
| `pay.searchPh` | 单号、供应商、参考号… | Number, vendor, reference… |
| `pay.status.unallocated` | 有未核销余额 | With unallocated amount |
| `pay.status.allocated` | 已全部核销 | Fully allocated |
| `pay.empty` | 还没有付款 | No payments yet |
| `pay.emptyHint` | 向供应商付款后在此登记，并核销到账单 | Record vendor payments here and apply them to bills |
| `pay.posted` | 付款 {no} 已过账 · {amt} {cur} | Payment {no} posted · {amt} {cur} |
| `pay.account` | 付款账户 | Pay from |
| `pay.cashAccount` | 现金 | Cash |
| `pay.acctCurrencyMismatch` | 付款账户的币种（{acct}）与付款币种（{cur}）不同，请确认 | The payment account currency ({acct}) differs from the payment currency ({cur}) |
| `pay.alloc.thisPayment` | 本次付款 | Pay now |
| `pay.allocCleared` | 供应商或币种已变更，分配已清空 | Vendor or currency changed; allocations cleared |
| `pay.unappliedHint` | 未分配的 {amt} 将作为预付款保留在付款单上，之后可继续核销 | {amt} stays on the payment as a prepayment and can be applied later |
| `pay.totals.amount` | 付款金额 | Payment amount |
| `pay.void` | 作废付款 | Void payment |
| `pay.voidConfirm` | 作废付款 {no}？将以原日期生成冲销分录。 | Void payment {no}? A reversing entry will be posted on its original date. |
| `pay.voided` | 付款 {no} 已作废 | Payment {no} voided |
| `ap.err.noPayNo` | 请填写付款单号 | Enter a payment number |
| `ap.err.noPayAmount` | 请填写金额，或勾选要核销的单据 | Enter an amount or select documents to apply |

与 P-AR-RECEIPT 共用（定义见该文件）：`rcpt.method`、`rcpt.referencePh`、`rcpt.alloc.creditUse`、`rcpt.alloc.withCredit`、`rcpt.alloc.selected`、`rcpt.alloc.tooMany`、`rcpt.clearAlloc`、`rcpt.col.original`、`rcpt.col.allocatedAt`、`rcpt.totals.allocated`、`rcpt.totals.credit`、`rcpt.totals.unapplied`、`alloc.reason.none` 及全部 `bl.*` key。

## 附：本页登记的决策与待确认

| 编号 | 内容 |
|---|---|
| DD-BL-160～162 | 同样适用于本页（见 P-AR-RECEIPT 附表）。 |
| OQ-BL-160～162 | 同样适用于本页（付款账户币种、`allocated` 派生状态、账户过滤）。 |
| OQ-BL-163 | BL-01 §2.16 批量付款的 `items[].contact_id` 与现有单笔付款的 `vendor_id` 字段名不一致；以后端最终命名为准，本页单笔付款保持 `vendor_id`。 |
