# P-AR-INVOICE · 发票（列表 / 新建 / 详情 / 打印）

**必读最小文档集合**：[AI-IMPLEMENTATION-RULES.md](../AI-IMPLEMENTATION-RULES.md) → [business-lines/BL-00-Overview.md](../business-lines/BL-00-Overview.md)（§4、§5、§6.3、§7、§9、§10）→ [business-lines/BL-01-Backend-Requirements.md](../business-lines/BL-01-Backend-Requirements.md)（§1、§2.1、§2.2、§2.4、§2.5、§2.7、§2.10）→ [templates/T-DOCLIST.md](../templates/T-DOCLIST.md) → [templates/T-DOC.md](../templates/T-DOC.md) → [templates/T-TXN.md](../templates/T-TXN.md) → [05-Data-Grid.md](../05-Data-Grid.md) §B → [components/08-business-line.md](../components/08-business-line.md) → [09-Accounting-Display.md](../09-Accounting-Display.md) → [07-Action-System.md](../07-Action-System.md) §3、§5 → 本文件。

> 本文件取代旧版 P-AR-INVOICE（单页 `?view=invoice` 录入 Tab）与 P-AR-DOCS 中的发票列表部分。旧版的单页 Tab 结构、发票 / 收款同页切换（C-SEGMENTED）、过账后预填收款表单均**由业务线取代，见 BL-00**（DD-BL-01、DD-BL-02）。
>
> 子视图记号：**A** = 列表（T-DOCLIST）；**B** = 新建（T-DOC `NEW`，含 B1 普通新建、B2 由报价转换、B3 由销售订单转换、B4 复制）；**C** = 详情（T-DOC `VIEW`，含会计分录抽屉、作废）；**D** = 打印版式（T-DOC §10）。

## 1. Page ID

`P-AR-INVOICE`（子视图 ID：`P-AR-INVOICE-LIST`、`P-AR-INVOICE-NEW`、`P-AR-INVOICE-VIEW`、`P-AR-INVOICE-PRINT`）。

## 2. 页面名称

发票（Invoices）。Rail 子项文案 `nav.ar.invoices`（新增，「发票 / Invoices」），位于 `nav.group.ar` 的第 5 项（BL-00 UI-BL-015）。

| 子视图 | PageHeader 标题 |
|---|---|
| A | `inv.list.title`（新增：发票 / Invoices） |
| B | `inv.new`（新增：新建发票 / New invoice） |
| C | 单号（`mono` 600）+ 状态徽标 + 派生徽标（UI-TPL-DOC-001） |
| D | 无外壳；纸面标题 `inv.print.title`（新增：发票 / INVOICE） |

## 3. 当前源文件路径

| 子视图 | 路由（BL-00 §4） | 现有源码 | 目标源码 |
|---|---|---|---|
| A | `/c/:companyID/ar/invoices` | `web/src/pages/ArPage.tsx` 的发票列表（`invoices` `shownInvoices`、`listARInvoices`、`rank`） | `web/src/pages/ar/InvoiceListPage.tsx`（新增） |
| B | `/c/:companyID/ar/invoices/new`（`?party=` `?from=quote:<id>` `?from=so:<id>` `?copy=<id>`） | `ArPage.tsx` 发票录入部分（`invNo` `contactId` `invDate` `dueDate` `currency` `lines`、`mkLine` `handleInvoice`） | `web/src/pages/ar/InvoiceEditPage.tsx`（新增） |
| C | `/c/:companyID/ar/invoices/:docId` | 无（现有系统没有发票详情） | `web/src/pages/ar/InvoiceViewPage.tsx`（新增） |
| D | `/c/:companyID/ar/invoices/:docId/print` | 无 | `web/src/pages/ar/InvoicePrintPage.tsx`（新增） |

旧路由 `/c/:companyID/ar?view=invoice` → `replace` 到 B；`?view=docs` → A（UI-BL-022）。旧全局搜索链接 `/c/:cid/ar?q=<单号>`（`components/GlobalSearch.tsx` 第 221 行）的处理见 §16。

## 4. 继承的页面模板

| 子视图 | 模板 |
|---|---|
| A | T-DOCLIST（继承 T-LIST） |
| B | T-DOC `NEW`（明细区继承 T-TXN） |
| C | T-DOC `VIEW` |
| D | T-DOC §10 打印版式 |

## 5. 使用的公共组件

- A：C-PAGE、C-SEGMENTED（状态条）、C-FILTERBAR、C-SEARCHBOX、C-DATERANGE、C-CUSTOMER、C-CURRENCY、C-DATAGRID、C-BADGE、C-BUTTON、C-MENU（导出）、C-MESSAGEBAR、C-LOADING、C-EMPTY、C-ERROR。
- B：C-PAGE、C-DOCLAYOUT、C-DOCHEADER、C-FIELD、C-INPUT、C-CUSTOMER、C-DATEPICKER、C-CURRENCY、C-EDITGRID（列编辑器：C-ACCOUNT、文本、C-MONEY、C-TAX）、C-TOTALS、C-ACTIONBAR、C-BUTTON、C-PANEL（右侧栏）、C-DRAWER（< 1440 时右侧栏）、C-MESSAGEBAR、C-TOAST、C-CONFIRM、C-LOADING、C-ERROR、C-TOOLTIP。
- C：B 的全部（C-EDITGRID 换为 C-DATAGRID）+ C-BADGE、C-MENU（更多）、C-TIMELINE（`compact`，活动面板）、C-DRAWER（会计分录）。不使用 C-SPLITBUTTON（每个状态至多一个转换目标）。
- D：只用 C-BUTTON（非打印工具栏）。

## 6. 页面结构示意图

**A 列表**

```
┌ PageHeader ─────────────────────────────────────────────────────────────────────┐
│ 发票                                                        [导出 ▾] [+ 新建发票] │
├ 状态条 ─────────────────────────────────────────────────────────────────────────┤
│ 全部 1,024 │ 未结清 95 │ 已逾期 12 │ 已结清 905 │ 已作废 24                      │
├ Toolbar ────────────────────────────────────────────────────────────────────────┤
│ [🔍 单号、客户、参考号…] [日期 本财年 ▾] [客户 ▾        ] [币种 ▾] 清除筛选  95 条 │
├ Body ───────────────────────────────────────────────────────────────────────────┤
│ 单号 ▼    │ 日期      │ 客户      │ 参考号 │ 到期日    │ 状态                  │  总额  │ 已收  │ 余额  │
│ INV-000123│2026-12-01│ ACME Ltd. │ PO-778 │2026-12-17│[部分结清][已逾期 3 天]│1,000.00│400.00│600.00│
│ …                                                                                │
│ 合计（CAD）                                                     │ 12,000.00 │ …   │ …     │
├ StatusBar：共 1,024 条 · 已筛选 95 条                          CAD · FY2026 · v   ┤
```

**B 新建（B3：由销售订单转换）**

```
┌ PageHeader：← 发票   新建发票 ───────────────────────────────────────────────────────┐
├ MessageBar（信用额度超额等）────────────────────────────────────────────────────────┤
│ ┌ C-DOCLAYOUT ─────────────────────────────────────────────┐ ┌ 客户摘要 ───────────┐ │
│ │ 来源：销售订单 SO-000045 [部分开票]                        │ │ 余额     12,000.00  │ │
│ │ 发票号*     客户(只读)   日期*      到期日     币种 参考号  │ │ 其中逾期  3,000.00  │ │
│ │ [INV-000124][ACME Ltd. ][2026-12-20][2027-01-19][CAD][    ]│ │ 未核销      500.00  │ │
│ │ 备注 [                                                   ]│ │ 信用额度 20,000.00  │ │
│ ├──────────────────────────────────────────────────────────┤ │ 可用      8,000.00  │ │
│ │ #│收入科目 │说明 │订单数量│已开票│本次开票│单价│税码│税额│金额│🗑│ │ 最近未结单据 …      │ │
│ │ 1│4000 ·…  │咨询 │    10 │    4 │     6 │100.00│GST5│30.00│600.00│ │ 查看客户 →        │ │
│ │ *│         │     │       │      │       │      │    │     │      │ └─────────────────────┘ │
│ │  │合计     │     │       │      │       │      │    │30.00│600.00│                         │
│ ├──────────────────────────────────────────────────────────┤                         │
│ │ 可从 Excel 粘贴多行 · Ctrl+D 向下填充 …  │ 小计 600.00 · 税额 30.00 · 总计 630.00 CAD │
│ └──────────────────────────────────────────────────────────┘                         │
├ ActionBar：                                   Ctrl+Enter 过账      [取消] [过账发票] ┤
```

B1 / B4 无来源行、明细为普通列（「数量」列，无「订单数量」「已开票」）、左按钮为「清空」；B2 来源为报价、明细为普通列。

**C 详情**

```
┌ PageHeader：← 发票  INV-000123 [部分结清][已逾期 3 天]          [复制] [打印] [更多 ▾] ┐
├ Body ──────────────────────────────────────────────────────────────────────────────────┤
│ ┌ C-DOCLAYOUT（只读）─────────────────────────────────────────┐ ┌ 客户摘要 ─────────┐ │
│ │ 来源：销售订单 SO-000045                                     │ ├ 相关单据 ─────────┤ │
│ │ 发票号 INV-000123  客户 ACME  日期 …  到期日 …  币种 CAD  参考号 │ │ 来源 ↑ SO-000045   │ │
│ │ 备注 …                                                       │ │ 核销 ↓ RCPT-210 400│ │
│ ├──────────────────────────────────────────────────────────────┤ ├ 活动 ─────────────┤ │
│ │ #│收入科目│说明│数量│单价│税码│税额│金额                     │ │ 12-01 创建 · 张三  │ │
│ ├──────────────────────────────────────────────────────────────┤ └───────────────────┘ │
│ │ 创建于 2026-12-01 10:20 · 张三     │ 小计 · 税额 · 总计 · 已收 · 余额                 │
│ └──────────────────────────────────────────────────────────────┘                         │
├ ActionBar：[作废]                                            [开具贷项通知] [登记收款 ▸] ┤
```

**D 打印**：T-DOC §10 的版式，差异见 §7.D。

## 7. 布局及尺寸

**A**：同 T-DOCLIST §1～§2；列宽见 §9.A。

**B / C**：同 T-DOC §2～§5。单据头 6 个字段在 ≥ 1440 宽时排成 1 行的宽度核算（Compact）：主区可用宽 = 1440 − `--rail-w` 176 − 2×`--page-pad` 12 − `--doc-aside-w` 320 − `--section-gap` 12 − 2×`--panel-pad` 12 = 884px；字段 md 128 + lg 200 + md 128 + md 128 + xs 64 + md 128 = 776，加 5 个 `--field-gap-x` 12 = 836 ≤ 884。因此「客户」字段宽 `lg`（旧版为 `xl`，DD-BL-140）。1280–1439（右侧栏进抽屉，主区更宽）同样 1 行；1024–1279 允许 2 行：第 1 行 发票号、客户、参考号；第 2 行 日期、到期日、币种。「备注」始终独占一行（C 中为空时不渲染）。

Footer 高度：B = C-TOTALS 3 行（小计、税额、总计）；C = 5 行（小计、税额、总计、已收、余额）。同一子视图内高度恒定。

**D**：纸面标题「发票 / INVOICE」；单据信息块：发票号、日期、到期日、参考号（为空不打印）。往来单位块：「开票给」`inv.print.billTo` + 客户名称、联系人、地址、税号；「送货至」`inv.print.shipTo` + 送货地址（为空整块不打印）。明细：说明、数量、单价、税码、金额（不打印科目）。合计块：小计、按税码分列的税额、总计、已收、余额（600）。页脚：应收设置 `statement_note` + 页码。

## 8. 字段定义表

### 8.A 列表筛选

| 字段名称 | 所属区域 | 顺序 | 控件类型 | 宽度 | 对齐 | 默认值来源 | 必填 | 可编辑 | Tab 序 | 验证规则来源 |
|---|---|---|---|---|---|---|---|---|---|---|
| 状态条 | 状态条 | 0 | C-SEGMENTED；项见下表 | 内容宽 | 左 | `?status=`，缺省「全部」 | — | 是 | 1 | UI-TPL-DOCLIST-001 |
| `search.filter` 搜索（placeholder `inv.searchPh`） | Toolbar | 1 | C-SEARCHBOX | 280 | 左 | `?q=`（沿用现有 `useListFilter` 的 `?q=` 参数名） | 否 | 是 | 2 | 无 |
| `bl.filter.date` 日期 | Toolbar | 2 | C-DATERANGE | 200 | 左 | `?from=&to=`，缺省「本财年」 | 否 | 是 | 3 | C-DATERANGE 项 10 |
| `party.customer` 客户 | Toolbar | 3 | C-CUSTOMER | 240 | 左 | `?party=` | 否 | 是 | 4 | 无 |
| `ledger.currency` 币种 | Toolbar | 4 | C-CURRENCY（筛选形态，空 = 全部） | 96 | 左 | `?cur=` | 否 | 是 | 5 | 无 |

状态条项（顺序固定）：

| 项 | 文案 key | `?status=` 值 | 计数来源（BL-01 §2.1 `status_counts`） |
|---|---|---|---|
| 全部 | `bl.status.all` | （空） | 各状态之和 |
| 未结清 | `inv.filter.open`（新增） | `posted,partial` | `posted + partial` |
| 已逾期 | `inv.filter.overdue`（新增） | `overdue` | `overdue` |
| 已结清 | `status.doc.paid`（现有） | `paid` | `paid` |
| 已作废 | `status.void`（现有） | `void` | `void` |

### 8.B 新建：单据头

| 字段名称 | 所属区域 | 顺序 | 控件类型 | 宽度 | 对齐 | 默认值来源 | 必填 | 可编辑 | Tab 序 | 验证规则来源 |
|---|---|---|---|---|---|---|---|---|---|---|
| `inv.no` 发票号 | 单据头 | 1 | C-INPUT（`maxLength=40`，`mono`） | md | 左 | 新增 UI-BL-030：`next-number?type=invoice`；失败则空；过账成功后重新请求（UI-BL-032） | 是 | 是 | 1 | 现有 `handleInvoice`：`!invNo` → `ar.err.noInvNo`；唯一性：后端唯一约束 → `bl.err.numberTaken`（UI-BL-031） |
| `party.customer` 客户 | 单据头 | 2 | C-CUSTOMER（`listParties(companyID,'customer')`，只列启用者） | lg | 左 | `?party=`；B2 / B3 / B4 取来源 `contact_id`；否则空（现有 `contactId` 初值） | 否（现有允许为空，OQ-BL-140） | B2 / B3：Read-only（DD-BL-141）；B1 / B4：是 | 2 | 来源客户已停用 → 清空 + `bl.err.partyInactive`（UI-BL-048） |
| `doc.date` 日期 | 单据头 | 3 | C-DATEPICKER | md | 左 | `todayStr()`（现有）；过账成功后保留 | 是 | 是 | 3 | 新增 UI-PAGE-AR-INVOICE-003：空或格式非法 → Invalid；期间是否开放由后端裁决 |
| `doc.due` 到期日 | 单据头 | 4 | C-DATEPICKER | md | 左 | 新增 UI-BL-050：日期 + 客户 `payment_terms_days` → 日期 + 应收设置 `default_terms_days` → 日期 + 1 个月（现有 `addMonths(todayStr(), 1)` 作最后兜底）；手改后停止自动重算，直到客户再次变化 | 否 | 是 | 4 | 新增：格式非法 → Invalid。不校验早于日期（现有无此规则） |
| `ledger.currency` 币种 | 单据头 | 5 | C-CURRENCY | xs | 左 | 客户 `currency` → 账套本位币（UI-BL-050、UI-ACC-014；现有初值写死 `'CAD'` 改掉）；B2 / B3 / B4 取来源；过账成功后保留 | 是 | B2 / B3：Read-only（UI-BL-047）；B1 / B4：是 | 5 | C-CURRENCY 项 10 |
| `bl.reference` 参考号 | 单据头 | 6 | C-INPUT（`maxLength=60`） | md | 左 | 空；B2 / B3 取来源 `reference`；B4 不复制（DD-BL-143） | 否 | 是 | 6 | 无 |
| `bl.memo` 备注 | 单据头（独占一行） | 7 | C-INPUT（单行，`maxLength=500`） | fill | 左 | 空；B2 / B3 取来源 `memo`；B4 不复制 | 否 | 是 | 7 | 无 |

本页没有汇率字段：汇率由后端在过账时按日期查找（现有行为；外币收款汇差见 OQ-BL-01）。MUST NOT 增加汇率输入。

**计入脏判断**（UI-BUTTON-050）：客户（用户手动改变时）、到期日（手改时）、参考号、备注、任一非空明细行。系统预填的值（单号、参数 / 来源预填）不算脏；B3 中用户修改「本次开票」算脏。

### 8.C 详情：单据头（只读）

字段、顺序、宽度与 8.B 相同（切换模式时字段位置不跳动），全部为 UI-STATE-002 Read-only 形态。值来自 BL-01 §2.2：`invoice_no`、`contact_name`（link → `/ar/customers/:contact_id`；为空显示 `—`）、`issue_date`、`due_date`（空 → `—`）、`currency`、`reference`（空 → `—`）、`memo`（空则整行不渲染）。

### 新增文案

| key | 中文 | English |
|---|---|---|
| `nav.ar.invoices` | 发票 | Invoices |
| `inv.list.title` | 发票 | Invoices |
| `inv.new` | 新建发票 | New invoice |
| `inv.searchPh` | 单号、客户、参考号… | Number, customer, reference… |
| `inv.filter.open` | 未结清 | Open |
| `inv.filter.overdue` | 已逾期 | Overdue |
| `inv.empty` | 还没有发票 | No invoices yet |
| `inv.emptyHint` | 开具第一张发票后，这里会列出全部发票及其收款状态。 | Invoices and their payment status will be listed here. |
| `inv.posted` | 发票 {no} 已过账 · 总计 {total} {cur} | Invoice {no} posted · Total {total} {cur} |
| `inv.voided` | 发票 {no} 已作废 | Invoice {no} voided |
| `inv.voidedAt` | 已于 {date} 作废 · {reason} | Voided on {date} · {reason} |
| `inv.void.title` | 作废发票 {no}？ | Void invoice {no}? |
| `inv.void.body` | 系统将以原发票日期生成冲销分录，作废后不可恢复。 | A reversing entry will be posted on the invoice date. This cannot be undone. |
| `inv.registerReceipt` | 登记收款 | Register receipt |
| `inv.createCredit` | 开具贷项通知 | Create credit note |
| `inv.print.title` | 发票 | INVOICE |
| `inv.print.billTo` | 开票给 | Bill to |
| `inv.print.shipTo` | 送货至 | Ship to |
| `inv.col.orderedQty` | 订单数量 | Ordered |
| `inv.col.invoicedQty` | 已开票 | Invoiced |
| `inv.col.thisQty` | 本次开票 | This invoice |
| `ar.err.noInvNo` | 请填写发票号 | Enter an invoice number |
| `ar.err.lineIncomplete` | 需要科目与单价 | Account and unit price are required |

业务线通用 key（`bl.*`，如 `bl.reference` `bl.memo` `bl.status.all` `bl.filter.date` `bl.source` `bl.copy` `bl.print` `bl.void` `bl.void.hasAlloc` `bl.void.hasAllocErr` `bl.gl.view` `bl.gl.title` `bl.viewParty` `bl.export` `bl.export.csv` `bl.err.*` `bl.overdueDays` `bl.credit.over` `bl.credit.overEstimate` `bl.tax.previewFail` `bl.convert.notAllowed.*`）由 BL-00 / 模板统一登记译文，本页只引用。旧版新增的 `ar.tab.invoice` `ar.tab.receipt` `ar.tab.docs` `ar.toast.goReceipt` 不再使用（由业务线取代）；`ar.toast.posted` 由 `inv.posted` 取代。

## 9. 表格列定义表

### 9.A 列表（C-DATAGRID，`rowKey = id`，`rowMuted = status === 'void'`）

默认排序 `-date`（后端再按单号降序）。行主动作（`Enter` / 双击 / 单号 link）：打开 C（UI-TPL-DOCLIST-007）。

| 列名称 | 顺序 | 默认宽 | 最小宽 | 最大宽 | 自适应 | 数据类型 | 编辑方式 | 对齐 | 数字格式 | 冻结 | 可见性 |
|---|---|---|---|---|---|---|---|---|---|---|---|
| `inv.no` 发票号 | 1 | 120 | 120 | 120 | 固定，sortable（`number`） | `code`（`mono`，link） | 只读 | 左 | — | 左 | 始终 |
| `doc.date` 日期 | 2 | 104 | 104 | 104 | 固定，sortable（`date`） | `date` | 只读 | 左 | UI-ACC-050 | — | 始终 |
| `party.customer` 客户 | 3 | — | 200 | — | flex，sortable（`party`） | `text`（空 → `—`） | 只读 | 左 | — | — | 始终 |
| `bl.reference` 参考号 | 4 | 140 | 140 | 140 | 固定 | `text` | 只读 | 左 | — | — | 视口宽 < 1440 时隐藏 |
| `doc.due` 到期日 | 5 | 104 | 104 | 104 | 固定，sortable（`due`） | `date`（空 → `—`；逾期着色 UI-ACC-045） | 只读 | 左 | UI-ACC-050 | — | 始终 |
| `doc.status` 状态 | 6 | 160 | 160 | 160 | 固定 | `badge`：`DocStatusBadge`（现有判定，UI-ACC-040）+ 派生 `bl.overdueDays`（条件同 UI-ACC-045） | 只读 | 左 | — | — | 始终 |
| `ledger.currency` 币种 | 7 | 64 | 64 | 64 | 固定 | `code` | 只读 | 左 | — | — | 仅当 `totals.length > 1`（UI-TPL-DOCLIST-012） |
| `ar.total` 总额 | 8 | 128 | 128 | — | 金额自适应，sortable（`total`） | `money` | 只读 | 右 | UI-ACC-001 | — | 始终 |
| `doc.paid` 已收 | 9 | 128 | 128 | — | 金额自适应 | `money` | 只读 | 右 | UI-ACC-001 | — | 视口宽 < 1440 时隐藏 |
| `doc.owing` 余额 | 10 | 128 | 128 | — | 金额自适应，sortable（`balance`） | `money`（0 显示 `0.00`） | 只读 | 右 | UI-ACC-001 | — | 始终 |

合计行（UI-TPL-DOCLIST-006）：标签在第 3 列；总额 / 已收 / 余额 = BL-01 返回的 `totals`（后端不计作废单据，与 OQ-22 结论「不计入」一致）。

### 9.B 新建：明细（C-EDITGRID）

行类型 `DraftLine { id, account, description, qty, unit_price, tax, source_line_id?, ordered_qty?, invoiced_qty? }`（在现有 `DraftLine` 上增加 3 个可选字段，仅 B3 使用）。`createRow` = 现有 `mkLine()`，但 `account` 默认值：客户 `default_account` → 应收设置 `default_account` → `'4000'`（现有兜底）；`tax` 默认：客户 `default_tax_code` → 应收设置 `default_tax_code` → 空；`qty: '1'`。`isBlankRow(row)` = `row.description === '' && row.unit_price === '' && row.tax === <当前默认税码> && !row.source_line_id`（科目、数量、税码保持默认值的行视为空行）。

**B1 / B2 / B4 列**

| 列名称 | 顺序 | 默认宽 | 最小宽 | 最大宽 | 自适应 | 数据类型 | 编辑方式 | 对齐 | 数字格式 | 冻结 | 可见性 |
|---|---|---|---|---|---|---|---|---|---|---|---|
| （行号） | 0 | 36 | 36 | 36 | 固定 | — | 只读 | 中 | — | 左 | 始终 |
| `ar.incomeAcct` 收入科目 | 1 | 220 | 220 | 220 | 固定 | `account` | C-ACCOUNT；选项 = `accountOptions(rows.filter(类型 ∈ income, expense))`（现有 `incomeOptions`） | 左 | — | — | 始终 |
| `ar.desc` 说明 | 2 | — | 160 | — | flex | `text`（`maxLength=200`） | 文本 | 左 | — | — | 始终 |
| `doc.qty` 数量 | 3 | 72 | 72 | 72 | 固定 | `qty` | C-MONEY（`minDecimals=0 maxDecimals=4`） | 右 | UI-ACC-005 | — | 始终 |
| `doc.price` 单价 | 4 | 112 | 112 | — | 金额自适应 | `money`（`minDecimals=2 maxDecimals=4`） | C-MONEY | 右 | UI-ACC-005 | — | 始终 |
| `doc.tax` 税码 | 5 | 140 | 140 | 140 | 固定 | `tax` | C-TAX（`listTaxCodes`） | 左 | — | — | 始终 |
| `doc.taxAmount` 税额 | 6 | 104 | 104 | — | 金额自适应 | `readonly`，`calculated`（税额预览 `lines[].tax_amount`，UI-BL-054） | 计算（后端） | 右 | UI-ACC-001；无预览 / 失败 → `—` | — | 阶段 BL-3 起显示；之前不渲染 |
| `doc.amount` 金额 | 7 | 120 | 120 | — | 金额自适应 | `readonly`，`calculated` | 计算：UI-ACC-024（数量 × 单价，税前） | 右 | UI-ACC-001 | — | 始终 |
| （删除） | 8 | 32 | 32 | 32 | 固定 | — | C-ICONBUTTON | 中 | — | 右 | 始终 |

**B3（由销售订单转换）列**：第 3 列「数量」替换为下列三列，其余列与顺序不变。

| 列名称 | 顺序 | 默认宽 | 最小宽 | 最大宽 | 自适应 | 数据类型 | 编辑方式 | 对齐 | 数字格式 | 冻结 | 可见性 |
|---|---|---|---|---|---|---|---|---|---|---|---|
| `inv.col.orderedQty` 订单数量 | 3a | 80 | 80 | 80 | 固定 | `qty`，`readonly` | 只读（来源行 `qty`；非来源行空白） | 右 | UI-ACC-005 | — | 仅 B3 |
| `inv.col.invoicedQty` 已开票 | 3b | 80 | 80 | 80 | 固定 | `qty`，`readonly` | 只读（来源行 `invoiced_qty`；非来源行空白） | 右 | UI-ACC-005 | — | 仅 B3 |
| `inv.col.thisQty` 本次开票 | 3c | 88 | 88 | 88 | 固定 | `qty` | C-MONEY（`minDecimals=0 maxDecimals=4`，不允许负数）；来源行默认 = `qty − invoiced_qty`；新增行默认 1 | 右 | UI-ACC-005 | — | 仅 B3 |

B3 允许用户追加非来源行（如运费），这些行没有 `source_line_id`，「订单数量」「已开票」空白，「本次开票」即普通数量（DD-BL-142）。来源行可删除（= 本次不开该行）。

合计行：第 1 列 `report.total`；「税额」列 = 预览 `tax_total`；「金额」列 = 非空行金额之和（`sumUnits`）。

列业务校验（点击过账后生效，UI-GRID-141）：
- 收入科目为空或单价为空 → 该格 `ar.err.lineIncomplete`（对应现有 `lines.some(l => !l.account || !l.unit_price)`）。
- 数量为空 → 按现有逻辑以 `'1'` 提交，不报错；B3 来源行「本次开票」为空视为 0。
- B3：来源行「本次开票」> `qty − invoiced_qty` → `bl.err.qtyExceeds`（UI-BL-042）；「本次开票」= 0 的来源行在提交时忽略；忽略后没有非空行 → `ui.grid.needOneRow`。
- 至少一行非空行（UI-TPL-TXN-007）。

C-TOTALS（B）：`doc.subtotal` = 合计行金额；`doc.taxAmount` = 预览 `tax_total`（BL-3 前：`—` + Tooltip `acc.taxOnPost`，UI-ACC-023）；`doc.total` = 预览 `total`（BL-3 前：`—`）+ 币种代码。

### 9.C 详情：明细（C-DATAGRID，只读）

列与 9.B 的 B1 列相同（去掉删除列；「税额」列始终显示，值 = 详情 `lines[].tax_amount`）。科目列显示 `account_code · account_name`。合计行同 9.B。C-TOTALS：小计 `subtotal`、税额 `tax_total`、总计 `total`（grand）、分隔线、已收 `amount_paid`（`doc.paid`）、余额 `balance`（`doc.owing`，600）。

会计分录抽屉：列同 UI-TPL-DOC-040，无本页差异。

## 10. 按钮定义表

### 10.A 列表

| 按钮 | 位置 | 变体 | 文案 key | 快捷键 | 可用条件 | 确认 | 操作后 |
|---|---|---|---|---|---|---|---|
| 新建发票 | PageHeader 右最右 | primary + `Plus` | `inv.new` | `Alt+N` | 始终 | 无 | 跳 B，带当前 `?party=`（UI-TPL-DOCLIST-009） |
| 导出 | PageHeader 右 | secondary + `ChevronDown`（C-MENU 项 `bl.export.csv`） | `bl.export` | — | 阶段 BL-2 起渲染 | 超 5,000 条见 UI-TPL-DOCLIST-010 | 下载 CSV |
| 清除筛选 | Toolbar | link | `search.clear` | — | 任一筛选非默认时渲染 | 无 | 恢复默认筛选 |

### 10.B 新建

| 按钮 | 位置 | 变体 | 文案 key | 快捷键 | 可用条件 | 确认 | 操作后 |
|---|---|---|---|---|---|---|---|
| 返回 | PageHeader 左 | link + `ArrowLeft` | `inv.list.title` | `Alt+←` | 始终 | 脏时 UI-BUTTON-051 | 回 A（恢复列表状态） |
| 清空（B1 / B4）/ 取消（B2 / B3） | ActionBar 右组 | secondary | `action.clear` / `common.cancel` | — | 非提交中 | 脏时 UI-BUTTON-051 | 清空：UI-BUTTON-067，单号重新预填；取消：返回来源单据详情 |
| 过账发票 | ActionBar 右组最右 | primary | `ar.postInvoice`（现有） | `Ctrl+Enter` | 科目、税码、客户选项就绪且来源预填完成且非提交中；否则 Disabled（原因 `common.loading`）/ Loading | 无 | §12.B 步骤 7 |
| 删除行 | 表格行内 | danger-ghost 图标 | `ui.grid.deleteRow` | `Ctrl+Delete` | 非尾部空行 | 无 | UI-GRID-057 |

### 10.C 详情（全集与顺序固定；按状态渲染，UI-TPL-DOC-032）

| 按钮 | 位置 | 变体 | 文案 key | 快捷键 | 渲染条件（状态） | 可用条件 / Disabled 原因 | 确认 | 操作后 |
|---|---|---|---|---|---|---|---|---|
| 复制 | PageHeader 右 1 | secondary + `Copy` | `bl.copy` | — | 全部 | — | 无 | 跳 B4 `…/new?copy=<id>` |
| 打印 | PageHeader 右 2 | secondary + `Printer` | `bl.print` | `Ctrl+P`（E-BL-06） | 全部（BL-2 起） | — | 无 | 打开 D |
| 更多 | PageHeader 右 3 | secondary + `ChevronDown`（C-MENU） | `bl.more` | — | 全部 | — | — | 项：①`bl.gl.view` 查看会计分录（`Alt+G`，BL-2 起）②`bl.viewParty` 查看客户（`contact_id` 为空时不渲染） |
| 作废 | ActionBar 左组 | danger secondary | `bl.void` | — | `posted` | `amount_paid > 0` → Disabled，原因 `bl.void.hasAlloc`；提交中 Disabled | C-CONFIRM danger：标题 `inv.void.title`、正文 `inv.void.body`、原因必填（UI-TPL-DOC-035） | `POST …/invoices/:id/void`；Toast `inv.voided`；刷新 C |
| 开具贷项通知 | ActionBar 右组 1 | secondary；`paid` 时为 primary + `ChevronRight` | `inv.createCredit` | `Alt+C`（本页唯一转换目标，直接执行） | `posted` `partial` `paid` | — | 无 | 跳 `/ar/credits/new?from=invoice:<id>` |
| 登记收款 | ActionBar 右组 2（最右） | primary + `ChevronRight` | `inv.registerReceipt` | `Alt+R` | `posted` `partial` | — | 无 | 跳 `/ar/receipts/new?party=<contact_id>&doc=<id>`（`contact_id` 为空时只带 `doc`） |

`void` 状态：ActionBar 左右组均为空，提示区显示 `inv.voidedAt`。

## 11. Tab 顺序及默认焦点

**A**：同 T-DOCLIST §3，默认焦点 SearchBox。

**B**：默认焦点：B1 无参数 → 客户；B1 带 `?party=` → 明细第 1 行「收入科目」；B2 / B3 → 明细第 1 行第一个可编辑格（B3 为「本次开票」）；B4 → 客户。Tab 序列：发票号 → 客户 → 日期 → 到期日 → 币种 → 参考号 → 备注 → 表格（收入科目 → 说明 → 数量 / 本次开票 → 单价 → 税码，逐行）→ 清空 / 取消 → 过账发票。Read-only 字段（B2 / B3 的客户、币种）留在 Tab 序列中（UI-STATE-002）。右侧栏不在 Tab 序列中（`F6` 进入）。`Alt+L` 跳入表格。

**C**：默认焦点 = 推荐下一步按钮（`posted` `partial`：登记收款；`paid`：开具贷项通知；`void`：返回链接）。Tab：返回 → 复制 → 打印 → 更多 → 明细表 → 作废 → 开具贷项通知 → 登记收款 → 右侧栏链接。`[` `]` 上一张 / 下一张（BL-00 §10）。

## 12. 用户操作流程

### 12.A 列表

1. 进入：解析 URL 筛选 → `GET /ar/invoices?…&limit=100`（BL-01 §2.1）。
2. 状态条、搜索、日期、客户、币种变化 → 重新请求（UI-TPL-DOCLIST-003）；滚动到底 → 下一页。
3. `Enter` / 双击 / 单号 link → C；返回后恢复（UI-BL-024）。
4. `Alt+N` → B（带 `?party=`）。

### 12.B 新建

1. 进入：并行请求 `trialBalance(companyID, year)`（科目选项，现有）、`listTaxCodes`、`listParties('customer')`、`next-number?type=invoice`、应收设置（BL-01 §2.11，BL-2 起；之前用兜底默认值）；带 `?from=` / `?copy=` 时另请求来源详情（BL-01 §2.2）。
2. 预填：
   - B2（`?from=quote:<id>`）：来源状态 MUST 为 `accepted`，否则 MessageBar `error` `bl.convert.notAllowed` 并按 B1 打开。预填客户、币种、参考号、备注、全部行（科目、说明、数量、单价、税码）；日期 = 今天；到期日按 UI-BL-050。
   - B3（`?from=so:<id>`）：来源状态 MUST 为 `open` 或 `partial`。预填客户、币种、参考号、备注；明细 = 来源中 `qty − invoiced_qty > 0` 的行，每行带 `source_line_id`、`ordered_qty`、`invoiced_qty`，「本次开票」= 剩余数量。
   - B4（`?copy=<id>`）：预填客户、币种、全部行（数量为原数量）；单号、日期重新取；参考号、备注不复制（DD-BL-143）；来源客户已停用 → 客户清空 + `bl.err.partyInactive`。
   - 来源不存在 → MessageBar `bl.err.sourceNotFound`，按 B1 打开（UI-BL-020）。预填完成前主按钮 Disabled。
3. 选定客户 → 币种、到期日、新行默认科目 / 税码按 UI-BL-050 联动；右侧栏客户摘要加载（UI-TPL-DOC-021）；信用额度检查（UI-BL-052）：`summary.balance + 本单总计 > credit_limit` → MessageBar `warning` `bl.credit.over`（含超出金额）；BL-3 前本单总计用小计近似，文案改用 `bl.credit.overEstimate`（注明按税前金额估算）。不阻止过账。
4. 录入明细：Enter 换行、Tab 逐格、↑↓ 同列、Excel 粘贴自动加行、`Ctrl+D` / 拖拽填充（现有能力）。BL-3 起明细或税码变化 400ms 后请求税额预览（UI-BL-054）。
5. 主操作（`Ctrl+Enter` / 尾部空行 `Enter` → 按钮 / 点击）。
6. 校验顺序：发票号必填 → 日期 → 表格格式错误 → 行业务校验 → 至少一行非空行。失败按 UI-KEY-031 / UI-GRID-144。
7. 提交 `postARInvoice`。请求体在现有字段**之上追加**新字段，现有字段构造方式不变：
   - 现有：`invoice_no`、`contact_id: contactId || undefined`、`currency`、`issue_date`、`due_date`、`idempotency_key: 'ar:inv:' + invNo`、`lines[]`：`account_code`、`description`、`qty: qty || '1'`、`unit_price: unit_price || '0'`、`tax_code_id: tax || undefined`。
   - 追加：`reference`、`memo`（BL-01，见 §16 缺口说明）；B2 / B3：`source_type`（`quote` / `so`）、`source_id`（BL-01 §2.3）；B3 来源行另带 `source_line_id`，该行 `qty` = 「本次开票」。
8. 成功：
   - B1 / B4：Toast `inv.posted`（`total` = `fmtUnits(toUnits(res.Total))`），带两个动作：「查看」→ C；`inv.registerReceipt` → `/ar/receipts/new?party=<客户>&doc=<res.ID>`（取代旧版「过账后预填收款表单」）。表单重置（保留日期、币种；单号重新预填；客户、到期日手改标记、参考号、备注、明细清空），焦点回客户（UI-TPL-DOC-033）。
   - B2 / B3：`replace` 跳转 `/ar/invoices/<res.ID>`，Toast `inv.posted`。
9. 失败：MessageBar `error`（现有 `e.message`，由 `lib/api.ts` 映射）；单号冲突 → 单号字段 Invalid + `bl.err.numberTaken` + 焦点到单号；`order.qty_exceeds`（422）→ MessageBar + 重新请求订单详情、刷新「已开票」列并按新剩余数量标错；录入内容保留。

### 12.C 详情

1. 进入：`GET /ar/invoices/:id`（BL-01 §2.2）；成功后右侧栏并行请求客户摘要（BL-01 §2.8）。
2. 「登记收款」→ 收款新建页，核销表中该发票已勾选、本次收款 = 余额（BL-00 §7）。
3. 「开具贷项通知」→ P-AR-CREDIT B2（`?from=invoice:<id>`）。
4. 「作废」→ 确认（原因必填）→ `POST /ar/invoices/:id/void {reason}` → 成功刷新；`doc.has_allocations` → MessageBar `bl.void.hasAllocErr`；`period.not_open` → 现有期间错误文案；状态不变。
5. 「查看会计分录」（`Alt+G`）→ 抽屉，`GET /ar/invoices/:id/gl`（BL-01 §2.10）；作废单据显示两组（UI-TPL-DOC-041）。
6. 「打印」→ D。

### 12.D 打印

`GET /ar/invoices/:id` + `useCompany()` 账套信息 + 应收设置 `statement_note` → 渲染 → 自动 `window.print()` 一次（UI-BL-025）。

## 13. 不同业务状态下的页面表现

| 状态（BL-00 §6.3） | C 标题徽标 | C ActionBar | 打印 | 列表 |
|---|---|---|---|---|
| `posted` | `status.doc.posted`（info）；逾期时追加 `bl.overdueDays`（error） | 左：作废；右：开具贷项通知、登记收款（primary） | 正常 | 正常行 |
| `partial` | `status.doc.partial`（warning）+ 逾期派生 | 左：空；右：开具贷项通知、登记收款（primary） | 正常 | 正常行 |
| `paid` | `status.doc.paid`（success） | 右：开具贷项通知（primary） | 正常 | 正常行 |
| `void` | `status.void`（neutral） | 无按钮；提示区 `inv.voidedAt` | 加水印（UI-TPL-DOC-072） | `rowMuted` |

`partial` 必然已有核销，作废前提不可能满足，因此不渲染（状态性条件）；`posted` 但 `amount_paid > 0` 的不一致数据按 Disabled 防御。新建（B）只有「新建并立即过账」一种业务状态（OQ-01 已决：不设草稿）。

## 14. 加载、空数据及异常状态

| 子视图 | 情形 | 表现 |
|---|---|---|
| A | 首次加载 / 下一页 / 合计加载 / 失败 | 同 T-DOCLIST §5 |
| A | 无任何发票 | C-EMPTY：`inv.empty` + `inv.emptyHint` + 「新建发票」按钮 |
| A | 筛选无结果 | C-EMPTY 行内 `ui.empty.filtered` + 清除筛选 |
| B | 科目 / 税码 / 客户加载中 | C-DOCLAYOUT `center` Loading；主按钮 Disabled |
| B | 科目（`trialBalance`）失败 | C-ERROR + 重试（现有为 `setError(String(e))`） |
| B | 税码或客户失败 | 录入区可用；对应选择器菜单显示错误行与重试（C-COMBOBOX 项 11） |
| B | `next-number` 失败 | 单号留空，不报错（UI-BL-030） |
| B | 来源不存在 / 状态不允许 | MessageBar `error`，按 B1 打开（UI-BL-020） |
| B | 税额预览失败 | 税额 `—` + `bl.tax.previewFail`；不阻止过账 |
| B | 无客户 / 无税码 | 选择器菜单 `ui.sel.noCustomers` / 仅「无税」+ `ui.sel.noTaxCodes` |
| C | 加载 / 404 / 失败 | T-DOC §11 |
| C | 客户摘要或会计分录失败 | 所在面板 / 抽屉内 C-ERROR 行内 + 重试；其余正常 |
| 全部 | 无权限（403） | MessageBar `error`（OQ-15 已决：不按角色隐藏） |

## 15. 不同窗口尺寸下的表现

| 视口宽 | A | B / C |
|---|---|---|
| ≥ 1920 | 全部列；客户列吸收宽度 | 说明列吸收宽度；右侧栏并排 |
| 1440–1919 | 全部列 | 右侧栏并排；单据头 1 行（§7）；B1 明细列宽之和 BL-3 前 892 / BL-3 起 996，主区 884（1440 宽时）→ 横向滚动，行号列与删除列固定（T-DOC §12）；1600 宽起无滚动 |
| 1280–1439 | 隐藏「参考号」「已收」 | 右侧栏进抽屉（`Ctrl+.`）；主区约 1056，B1 明细无横向滚动；B3（1172）横向滚动 |
| 1024–1279 | T-DOCLIST §4 | Rail 折叠；单据头 2 行（§7）；明细横向滚动 |

## 16. 与其他页面的一致性要求

- **P-AP-BILL**（UI-ACC-042、UI-BL-001）：字段、列、按钮、流程一一对应，差异只有 P-AP-BILL §0 替换表所列。
- **P-AR-CREDIT**：以本页为母版；明细列、单据头前 6 个字段的位置与宽度、C-TOTALS 前 3 行相同。
- **P-AR-ORDER（转出侧，另一文档定义）约定**：订单详情「转为发票」跳转 `/ar/invoices/new?from=so:<orderId>`；本页读取订单详情 `lines[].id` 作为 `source_line_id`、`lines[].qty` 作为订单数量、`lines[].invoiced_qty` 作为已开票；过账请求体每个来源行携带 `source_line_id`；订单状态由后端更新（UI-BL-043），本页 MUST NOT 另发请求。
- **P-AR-QUOTE 约定**：报价详情「转为发票」跳转 `/ar/invoices/new?from=quote:<quoteId>`；请求体携带 `source_type: 'quote'`、`source_id`，无行级来源。
- **P-AR-RECEIPT**：「登记收款」跳转 `/ar/receipts/new?party=&doc=`，收款页负责预勾选。
- **P-AR-CUSTOMER**：客户 360「新建 ▾ → 发票」跳转本页 B 带 `?party=`；客户链接 → `/ar/customers/:id`。
- **全局搜索**：`GlobalSearch.tsx` 的发票结果链接改为 `/c/:cid/ar/invoices/<id>`（UI-BL-016）。旧格式 `/ar?q=<单号>`（无 `view`）若被访问，重定向到 `/ar/invoices?q=<单号>` 而不是工作台（对 UI-BL-022 的补充，E-BL-140）。
- **后端缺口（已报告主线程）**：BL-01 §2.3 只规定了 `source_type` `source_id` `source_line_id`；发票 `POST` 接受 `reference`、`memo` 未在 BL-01 中明示（§2.1 只列了列表返回字段）。在后端确认前，前端不发送这两个字段、单据头不渲染这两个字段。
- 表格行为与 P-JOURNAL、P-BANK-ENTRY 相同（同一个 C-EDITGRID）；Toast / MessageBar / 确认的用法同 07。

## 17. 必须保留的现有功能

1. 发票号、客户（可空）、日期、到期日、币种五个字段（到期日默认值改为按账期计算，「+1 个月」保留为最后兜底）。
2. 明细行：收入科目（可选 income 与 expense 类科目；无客户 / 设置默认值时默认 4000）、说明、数量（默认 1）、单价、税码（可空）、行金额 = 数量 × 单价。
3. 从 Excel 多行粘贴并自动加行；拖拽填充柄 / `Ctrl+D` 向下填充（可拖出末行加行）；粘贴列顺序 = 收入科目、说明、数量、单价、税码（现有 `pasteGrid`）。
4. Enter 换行、Tab 逐格、↑↓ 同列移动。
5. 过账后显示发票号与后端返回的合计（Toast）。
6. 过账后可一步进入该发票的收款（旧：预填收款表单 + 直接应用；新：Toast 动作「登记收款」→ 收款页预勾选该发票）。
7. 幂等键 `ar:inv:<发票号>`。
8. 列表：发票号、客户、日期、到期、状态、总额、已收、余额；逾期发票到期日标红（UI-ACC-045）。
9. 列表 `?q=` 文本过滤（改为服务端匹配，BL-01 §2.1）；匹配数 / 总数显示。
10. 过账后列表刷新（返回列表时重新请求）。
11. `DocStatusBadge` 的状态判定与现有状态译文（`status.doc.*`、`status.void`）。

由业务线取代（见 BL-00）：单页三 Tab 结构与面板常驻挂载；P-AR-DOCS 的发票 / 收款 C-SEGMENTED 切换；发票列表的前端 `rank()` 过滤与前端合计（改由服务端）；过账后预填收款单号 `RCPT-<发票号>`（收款单号改由自动编号）。

## 18. 禁止修改的内容

- `postARInvoice` 现有字段的构造方式与 `idempotency_key` 规则（只允许追加 §12.B 步骤 7 所列新字段）。
- 税额、合计、汇率的计算：全部在后端；前端只显示预览结果（UI-BL-054），MUST NOT 按税率自行计算。
- 科目选项过滤条件（income + expense）、兜底默认科目 `4000`、默认数量 `1`。
- `lib/money.ts`、`lib/partyLabel.ts`、`lib/currencies.ts`、`lib/search.ts`、`lib/fiscalYear.ts` 的现有函数；`DocStatusBadge` 判定逻辑。
- `lib/api.ts` 的后端错误码映射；现有 i18n key 的译文。
- 路由前缀 `/c/:companyID/ar`。
- 后端代码（后端改动按 BL-01 由后端任务完成，不属本页任务）。

## 19. 验收标准

1. T-DOCLIST、T-DOC、T-TXN 各自的验收项全部通过。
2. 相同输入下，`postARInvoice` 请求体中现有字段与改造前逐字段相同；新增字段只有 §12.B 步骤 7 所列。
3. 录入 `数量 3`、`单价 0.1`：行金额 `0.30`、小计 `0.30`（无浮点误差）。
4. 选择账期 30 天的客户、日期 `2026-12-20`：到期日自动为 `2027-01-19`；手改到期日后再改日期，到期日不变；再换客户，到期日重算。
5. 由订单（某行数量 10、已开票 4）转换：「本次开票」默认 6；输入 7 → 单元格报错；输入 6 过账 → 跳到发票详情，来源行显示该订单；订单无其他剩余行时状态变为「已完成」。
6. 详情：`posted` 无核销时「作废」可用；核销 1 笔收款后（`partial`）「作废」不渲染；`paid` 时推荐按钮为「开具贷项通知」。
7. 作废后：列表行灰显；详情无按钮且提示区显示作废日期与原因；打印版式有「已作废」水印；会计分录抽屉显示原分录与冲销分录两组，各自借贷平衡。
8. 1440×900：单据头 1 行、右侧栏并排。1366×768：右侧栏收进抽屉，`Ctrl+.` 开关；无页面级滚动条。
9. 列表第 300 行打开详情再 `Alt+←`：筛选、排序、Current 行恢复。
10. 打印预览 A4：20 行明细一页内；超出时第二页重复表头；不打印科目列。
11. 访问 `/c/<id>/ar?q=INV-000123`：落在发票列表且搜索框为 `INV-000123`。
12. 切 EN 后界面无中文。
