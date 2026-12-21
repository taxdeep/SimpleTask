# P-AR-QUOTE · 报价单

**必读最小文档集合**：[AI-IMPLEMENTATION-RULES.md](../AI-IMPLEMENTATION-RULES.md) → [business-lines/BL-00-Overview.md](../business-lines/BL-00-Overview.md) §4、§5、§6.1、§7、§9、§10 → [business-lines/BL-01-Backend-Requirements.md](../business-lines/BL-01-Backend-Requirements.md) §2.1～§2.4、§2.7、§2.11 → [templates/T-DOCLIST.md](../templates/T-DOCLIST.md) → [templates/T-DOC.md](../templates/T-DOC.md) → [templates/T-TXN.md](../templates/T-TXN.md) → [05-Data-Grid.md](../05-Data-Grid.md) §B → [components/08-business-line.md](../components/08-business-line.md) → [09-Accounting-Display.md](../09-Accounting-Display.md) → [07-Action-System.md](../07-Action-System.md) §5～§7 → 本文件。

阶段：BL-3（BL-00 §11）。后端前置：BL-01 §2.1（列表）、§2.2（详情）、§2.3（报价 CRUD 与状态迁移）、§2.4（编号）、§2.7（税额预览）、§2.8（往来单位摘要）、§2.11（设置中的 `quote_valid_days`）。

子视图记号：**A** = 列表（`/c/:id/ar/quotes`）；**B** = 新建 / 编辑（`/ar/quotes/new`、`/ar/quotes/:docId` 的 `EDIT` 模式）；**C** = 详情（`/ar/quotes/:docId` 的 `VIEW` 模式）；**D** = 打印版式（`/ar/quotes/:docId/print`）。

## 1. Page ID

`P-AR-QUOTE`（子视图 ID：`P-AR-QUOTE-LIST`、`P-AR-QUOTE-EDIT`、`P-AR-QUOTE-VIEW`、`P-AR-QUOTE-PRINT`）。

## 2. 页面名称

报价单（Quote）。Rail 子项文案 `nav.ar.quotes`（报价单 / Quotes）；单据类型名 `doc.type.quote`（报价单 / Quote）。
- A 标题：`quote.list.title`（报价单 / Quotes）
- B 标题：`NEW` → `quote.new`（新建报价单）；`EDIT` → `quote.edit` + 单号（编辑报价单 QT-000012）
- C 标题：单号 + 状态徽标 + 派生徽标（UI-TPL-DOC-001）

## 3. 当前源文件路径

无（新页面，现有系统没有报价单）。实现文件：`web/src/pages/ar/QuoteListPage.tsx`、`web/src/pages/ar/QuotePage.tsx`（B / C 共用，按模式切换）、`web/src/pages/ar/QuotePrintPage.tsx`。明细表的行为与默认值沿用 `web/src/pages/ArPage.tsx` 的发票明细（`mkLine`、`pasteGrid`、`fillDown`、`incomeOptions`），实现时 MUST 抽到共享模块（如 `web/src/pages/ar/lines.ts`）供发票、报价、订单、贷项共用，MUST NOT 复制粘贴。

## 4. 继承的页面模板

- A：T-DOCLIST（继承 T-LIST）
- B：T-DOC `NEW` / `EDIT`（录入区继承 T-TXN）
- C：T-DOC `VIEW`
- D：T-DOC §10 打印版式

## 5. 使用的公共组件

C-PAGE、C-SEGMENTED、C-FILTERBAR、C-SEARCHBOX、C-DATERANGE、C-CUSTOMER、C-CURRENCY、C-DATAGRID、C-BADGE、C-DOCLAYOUT、C-DOCHEADER、C-FIELD、C-INPUT、C-DATEPICKER、C-EDITGRID（列编辑器：C-ACCOUNT、文本、C-MONEY、C-TAX）、C-TOTALS、C-ACTIONBAR、C-BUTTON、C-SPLITBUTTON、C-MENU、C-ICONBUTTON、C-PANEL、C-DRAWER（右侧栏 < 1440）、C-TIMELINE（活动，紧凑形态）、C-CONFIRM、C-TOAST、C-MESSAGEBAR、C-LOADING、C-EMPTY、C-ERROR、C-TOOLTIP。

## 6. 页面结构示意图

### A 列表

```
┌ PageHeader：报价单                                         [导出 ▾] [+ 新建报价单] ┐
├ 状态条：全部 48 │ 草稿 5 │ 已发送 7 │ 已接受 3 │ 已过期 2 │ 已拒绝 6 │ 已转换 25 ┤
├ Toolbar：[🔍 单号、客户、参考号…] [日期 本年 ▾] [客户 ▾] [币种 ▾] 清除筛选  48 条 ┤
├ Body ─────────────────────────────────────────────────────────────────────────┤
│ 单号 ▼    │ 日期       │ 客户            │ 有效期至   │ 状态             │ 总额      │ 参考号 │
│ QT-000048 │ 2026-12-18 │ ACME Ltd.       │ 2027-01-17 │ [已发送]         │ 4,200.00 │ RFQ-77 │
│ QT-000047 │ 2026-12-01 │ Beta Corp       │ 2026-12-15 │ [已发送][已过期] │   900.00 │        │
│ …                                                                                         │
│ 合计（CAD）                                                     │ 52,300.00 │          │
├ StatusBar：共 48 条                                              CAD · FY2026 · v      ┤
```

### B 新建 / 编辑

```
┌ PageHeader：← 报价单  新建报价单                                                   ┐
├ MessageBar ────────────────────────────────────────────────────────────────────────┤
├ Body ─────────────────────────────────────────────────┬ 右侧栏（--doc-aside-w）────┤
│ 报价单号*   客户*                  日期*      有效期至   币种*   参考号             │ 客户摘要      │
│ [QT-000049][ACME Ltd.          ▾] [12-20]   [01-19]   [CAD▾]  [RFQ-77    ]        │ 余额 …        │
│ 备注 [                                                              ]              │ 逾期 …        │
├───┬──────────────┬──────────┬────┬───────┬──────┬──────┬────────┬──┤             │ 最近未结单据   │
│ # │ 收入科目      │ 说明     │数量│ 单价  │ 税码 │ 税额 │ 金额    │  │             │               │
│ 1 │ 4000 · 销售   │ 咨询服务 │  2 │500.00 │ GST5 │ 50.00│1,000.00│🗑│             │               │
│ * │               │          │    │       │      │      │        │  │             │               │
│   │ 合计          │          │    │       │      │ 50.00│1,000.00│  │             │               │
├────────────────────────────────────────────────────────────────────┤             │               │
│ 可从 Excel 粘贴多行 …                     小计 1,000.00 · 税额 50.00 · 总计 1,050.00 CAD           │
├ ActionBar：                     Ctrl+S 保存                   [清空] [保存]         ┤
```

`EDIT` 模式：标题「编辑报价单 QT-000048」，ActionBar 右组为 `[取消] [保存]`。

### C 详情

```
┌ PageHeader：← 报价单  QT-000048 [已接受]                    [复制] [打印] [▤]      ┐
├ Body ─────────────────────────────────────────────────┬ 右侧栏 ─────────────────────┤
│ 报价单号 QT-000048 │ 客户 ACME Ltd. │ 日期 … │ 有效期至 … │ 币种 CAD │ 参考号 RFQ-77 │ 客户摘要   │
│ 备注：含首年维护                                                       │ 相关单据   │
│ #│ 收入科目 │ 说明 │ 数量 │ 单价 │ 税码 │ 税额 │ 金额 （只读 C-DATAGRID）            │  ↓ SO-000045 │
│ 创建于 2026-12-18 10:02 · 张三          小计 · 税额 · 总计                       │ 活动        │
├ ActionBar：[标记为已拒绝]                                [转为销售订单 ▾] ─────────┤
```

## 7. 布局及尺寸

- A：同 T-DOCLIST §1～§2。状态条 7 项（含「全部」）。
- B / C：同 T-DOC §2～§4。单据头 6 个字段 + 备注整行；≥ 1440 宽时 6 个字段 1 行排完（宽度合计 md 128 + xl 280 + md 128 + md 128 + xs 64 + lg 200 + 5 × `--field-gap-x`）。右侧栏：B 显示「客户摘要」；C 显示「客户摘要」「相关单据」「活动」。
- C-TOTALS：B 与 C 均为三行（小计、税额、总计）—— 报价单不过账，没有「已收 / 余额」行（T-DOC UI-TPL-DOC-006 中「过账类」的规定不适用）。Footer 高度恒定。
- D：同 T-DOC §10。

## 8. 字段定义表

### A 列表筛选

| 字段名称 | 所属区域 | 顺序 | 控件类型 | 宽度 | 对齐 | 默认值来源 | 必填 | 可编辑 | Tab 序 | 验证规则来源 |
|---|---|---|---|---|---|---|---|---|---|---|
| 状态条 | 状态条 | 1 | C-SEGMENTED（项见下表） | 内容宽 | 左 | `?status=`，缺省 = 全部 | 否 | 是 | 1 | 无 |
| `quote.list.search` 搜索 | Toolbar | 2 | C-SEARCHBOX（placeholder `quote.list.searchPh`） | 280 | 左 | `?q=` | 否 | 是 | 2 | 无 |
| `bl.filter.date` 日期 | Toolbar | 3 | C-DATERANGE | 200 | 左 | `?from=&to=`，缺省 = 本财年 | 否 | 是 | 3 | C-DATERANGE 项 10 |
| `party.customer` 客户 | Toolbar | 4 | C-CUSTOMER | 240 | 左 | `?party=` | 否 | 是 | 4 | 无 |
| `ledger.currency` 币种 | Toolbar | 5 | C-CURRENCY（允许空 = 全部） | 96 | 左 | `?cur=` | 否 | 是 | 5 | 无 |

状态条各项（顺序固定）：

| 项 | `?status=` 值 | 文案 key | 计数来源 |
|---|---|---|---|
| 全部 | （空） | `bl.status.all` | `total_count`（无 `status` 时） |
| 草稿 | `draft` | `quote.status.draft` | `status_counts.draft` |
| 已发送 | `sent` | `quote.status.sent` | `status_counts.sent` |
| 已接受 | `accepted` | `quote.status.accepted` | `status_counts.accepted` |
| 已过期 | `expired`（派生） | `quote.status.expired` | `status_counts.expired` |
| 已拒绝 | `declined` | `quote.status.declined` | `status_counts.declined` |
| 已转换 | `converted` | `quote.status.converted` | `status_counts.converted` |

「已过期」为派生筛选：`valid_until < 今天` 且状态 ∈ {`draft`, `sent`}。BL-01 §2.1 目前只列出 `overdue` 与 `unallocated` 两个派生值，需由后端同时支持 `expired`（见 §16 依赖）。

### B 新建 / 编辑

| 字段名称 | 所属区域 | 顺序 | 控件类型 | 宽度 | 对齐 | 默认值来源 | 必填 | 可编辑 | Tab 序 | 验证规则来源 |
|---|---|---|---|---|---|---|---|---|---|---|
| `quote.no` 报价单号 | 单据头 | 1 | C-INPUT（`maxLength=40`，`mono`） | md | 左 | `NEW`：`GET /ar/next-number?type=quote`（UI-BL-030）；`?copy=` 时同样重新取号；`EDIT`：单据现值 | 是 | 是 | 1 | 空 → `quote.err.noNumber`；唯一性 → 后端（UI-BL-031，`bl.err.numberTaken`） |
| `party.customer` 客户 | 单据头 | 2 | C-CUSTOMER（仅启用的客户与 `both`） | xl | 左 | `?party=` / `?copy=` 来源单据的客户；否则空 | 是 | 是 | 2 | 新增：UI-PAGE-AR-QUOTE-001；停用客户 → `bl.err.partyInactive`（UI-BL-048） |
| `doc.date` 日期 | 单据头 | 3 | C-DATEPICKER | md | 左 | `todayStr()`；`EDIT`：现值 | 是 | 是 | 3 | 空或非法 → Invalid（同 P-AR-INVOICE UI-PAGE-AR-INVOICE-003） |
| `quote.validUntil` 有效期至 | 单据头 | 4 | C-DATEPICKER | md | 左 | 日期 + 应收设置 `quote_valid_days`（BL-01 §2.11）；设置未取到或为空时 + 30 天（待确认，OQ-BL-120）；重算规则见 UI-PAGE-AR-QUOTE-002 | 否 | 是 | 4 | 早于日期 → `quote.err.validBeforeDate`（新增：UI-PAGE-AR-QUOTE-003） |
| `ledger.currency` 币种 | 单据头 | 5 | C-CURRENCY | xs | 左 | 客户币种 → 账套本位币（UI-BL-050）；`EDIT`：现值 | 是 | 是 | 5 | C-CURRENCY 项 10 |
| `bl.reference` 参考号 | 单据头 | 6 | C-INPUT（`maxLength=60`，placeholder `quote.referencePh`「客户询价单号」） | lg | 左 | 空；`?copy=` 时不复制 | 否 | 是 | 6 | 无 |
| `bl.memo` 备注 | 单据头第 2 行 | 7 | C-INPUT（`maxLength=500`） | fill（整行） | 左 | 空；`?copy=` 时复制 | 否 | 是 | 7 | 长度由 `maxLength` 约束 |

**计入脏判断的字段**（UI-BUTTON-050）：`NEW` —— 客户、参考号、备注、任一非空明细行（单号、日期、有效期至、币种为预填值，不单独构成脏）；`EDIT` —— 任一字段或明细与加载值不同。

### C 详情

单据头全部字段只读（C-DOCHEADER 只读形态，值为纯文本，单号 `mono`）；字段顺序与 B 相同；备注为空时整行不渲染（UI-TPL-DOC-004）。客户名为 link → `/ar/customers/:partyId`。

### 本页规则

| 编号 | 级别 | 规则 |
|---|---|---|
| UI-PAGE-AR-QUOTE-001 | MUST | 报价单的客户必填（打印需要「报价给」，转换需要客户）。空 → 字段 Invalid，`quote.err.noCustomer`。 |
| UI-PAGE-AR-QUOTE-002 | MUST | 有效期至的自动计算：日期或客户变化时，有效期至 = 日期 + `quote_valid_days`；用户手动修改过有效期至后不再自动重算，直到客户再次变化（与 UI-BL-050 的到期日规则同构）。`EDIT` 模式载入时视为「已手动设置」，不自动重算。 |
| UI-PAGE-AR-QUOTE-003 | MUST | 有效期至 < 日期 → `quote.err.validBeforeDate`，阻止保存。 |
| UI-PAGE-AR-QUOTE-004 | MUST | `EDIT` 仅在 `draft` / `sent` 可进入；保存时若后端返回状态已变（409 `quote.bad_transition`）→ 按 §14 处理。 |

### 新增文案

| key | 中文 | English |
|---|---|---|
| `nav.ar.quotes` | 报价单 | Quotes |
| `doc.type.quote` | 报价单 | Quote |
| `quote.list.title` | 报价单 | Quotes |
| `quote.list.searchPh` | 单号、客户、参考号… | Number, customer, reference… |
| `quote.new` | 新建报价单 | New quote |
| `quote.edit` | 编辑报价单 | Edit quote |
| `quote.no` | 报价单号 | Quote # |
| `quote.validUntil` | 有效期至 | Valid until |
| `quote.referencePh` | 客户询价单号 | Customer RFQ # |
| `quote.status.draft` | 草稿 | Draft |
| `quote.status.sent` | 已发送 | Sent |
| `quote.status.accepted` | 已接受 | Accepted |
| `quote.status.declined` | 已拒绝 | Declined |
| `quote.status.converted` | 已转换 | Converted |
| `quote.status.expired` | 已过期 | Expired |
| `quote.empty` | 还没有报价单 | No quotes yet |
| `quote.emptyHint` | 报价单不记账，接受后可转为销售订单或发票 | Quotes do not post; once accepted they can become a sales order or invoice |
| `quote.err.noNumber` | 请填写报价单号 | Enter a quote number |
| `quote.err.noCustomer` | 请选择客户 | Select a customer |
| `quote.err.validBeforeDate` | 有效期不能早于报价日期 | Valid-until date cannot be before the quote date |
| `quote.err.badTransition` | 报价单状态已变化，请刷新后重试 | The quote's status has changed. Refresh and try again. |
| `quote.markSent` | 标记为已发送 | Mark as sent |
| `quote.markAccepted` | 标记为已接受 | Mark as accepted |
| `quote.markDeclined` | 标记为已拒绝 | Mark as declined |
| `quote.reopen` | 重新打开 | Reopen |
| `quote.toOrder` | 转为销售订单 | Convert to sales order |
| `quote.toInvoice` | 转为发票 | Convert to invoice |
| `quote.delete` | 删除报价单 | Delete quote |
| `quote.deleteConfirm` | 删除报价单 {no}？删除后无法恢复。 | Delete quote {no}? This cannot be undone. |
| `quote.declineConfirm` | 将报价单 {no} 标记为已拒绝？ | Mark quote {no} as declined? |
| `quote.saved` | 报价单 {no} 已保存 | Quote {no} saved |
| `quote.deleted` | 报价单 {no} 已删除 | Quote {no} deleted |
| `quote.toast.status` | 报价单 {no}：{status} | Quote {no}: {status} |
| `quote.expiredHint` | 该报价已过有效期（{date}）。接受前请与客户确认价格，或编辑有效期。 | This quote expired on {date}. Confirm prices with the customer or edit the valid-until date before accepting. |
| `quote.convertedTo` | 已转换为 {type} {no} | Converted to {type} {no} |
| `quote.print.validity` | 本报价有效期至 {date}。 | This quote is valid until {date}. |
| `quote.print.to` | 报价给 | Quote to |
| `bl.status.all` | 全部 | All |
| `bl.filter.date` | 日期 | Date |
| `bl.reference` | 参考号 | Reference |
| `bl.memo` | 备注 | Memo |
| `bl.copy` | 复制 | Copy |
| `bl.print` | 打印 | Print |
| `bl.export` | 导出 | Export |

`bl.*` 为业务线通用 key：若 BL-00 主线已统一登记同名 key，以主线为准，本表仅作实现时的核对清单。另需使用的 `bl.*` key（文案由 BL-00 / T-DOC 定义，本页不重复）：`bl.source`、`bl.err.numberTaken`、`bl.err.partyInactive`、`bl.err.conflict`、`bl.err.notFound`、`bl.err.sourceNotFound`、`bl.tax.previewFail`、`bl.aside.pickParty`、`bl.aside.toggle`、`bl.rel.source`、`bl.rel.derived`、`bl.list.totalFor`、`bl.list.moreCurrencies`、`bl.export.tooMany`。

## 9. 表格列定义表

### A 列表（C-DATAGRID，`rowKey = id`，默认排序 `-date`）

| 列名称 | 顺序 | 默认宽 | 最小宽 | 最大宽 | 自适应 | 数据类型 | 编辑方式 | 对齐 | 数字格式 | 冻结 | 可见性 |
|---|---|---|---|---|---|---|---|---|---|---|---|
| `quote.no` 报价单号 | 1 | 120 | 120 | 120 | 固定，sortable（`number`） | `text`（`mono`，link → C） | 只读 | 左 | — | 左（1024–1279） | 始终 |
| `doc.date` 日期 | 2 | 104 | 104 | 104 | 固定，sortable（`date`） | `date` | 只读 | 左 | UI-ACC-007 | — | 始终 |
| `party.customer` 客户 | 3 | — | 200 | — | flex，sortable（`party`） | `text` | 只读 | 左 | — | — | 始终 |
| `quote.validUntil` 有效期至 | 4 | 104 | 104 | 104 | 固定，sortable（`due`） | `date` | 只读 | 左 | UI-ACC-007 | — | 始终 |
| `doc.status` 状态 | 5 | 160 | 160 | 160 | 固定 | `badge`（状态徽标 + 「已过期」派生徽标，UI-TPL-DOCLIST-011） | 只读 | 左 | — | — | 始终 |
| `ledger.currency` 币种 | 6 | 64 | 64 | 64 | 固定 | `text` | 只读 | 左 | — | — | 仅 `totals.length > 1`（UI-TPL-DOCLIST-012） |
| `doc.total` 总额 | 7 | 128 | 128 | — | 金额自适应，sortable（`total`） | `money`（含税总计） | 只读 | 右 | UI-ACC-001 | — | 始终 |
| `bl.reference` 参考号 | 8 | 140 | 140 | 140 | 固定 | `text` | 只读 | 左 | — | — | 视口宽 < 1440 时隐藏 |

合计行：`bl.list.totalFor` + 币种；「总额」列 = 后端 `totals[].total`（整个筛选结果）。

### B 新建 / 编辑（C-EDITGRID）

行类型 `DraftLine { id, account, description, qty, unit_price, tax }`（与发票共享，见 §3）。`createRow` = 共享的 `mkLine()`，科目默认值按 UI-BL-050：客户 `default_account` → 应收设置 `default_account` → `'4000'`（现有 `mkLine` 的值）；税码默认：客户 `default_tax_code` → 设置 `default_tax_code` → 空。`isBlankRow` 与 P-AR-INVOICE §9 相同（说明、单价、税码均为空）。

| 列名称 | 顺序 | 默认宽 | 最小宽 | 最大宽 | 自适应 | 数据类型 | 编辑方式 | 对齐 | 数字格式 | 冻结 | 可见性 |
|---|---|---|---|---|---|---|---|---|---|---|---|
| （行号） | 0 | 36 | 36 | 36 | 固定 | — | 只读 | 中 | — | 左 | 始终 |
| `ar.incomeAcct` 收入科目 | 1 | 220 | 220 | 220 | 固定 | `account` | C-ACCOUNT（选项 = 现有 `incomeOptions`：income + expense） | 左 | — | — | 始终 |
| `ar.desc` 说明 | 2 | — | 160 | — | flex | `text`（`maxLength=200`） | 文本 | 左 | — | — | 始终 |
| `doc.qty` 数量 | 3 | 72 | 72 | 72 | 固定 | `qty` | C-MONEY（`minDecimals=0 maxDecimals=4`） | 右 | UI-ACC-005 | — | 始终 |
| `doc.price` 单价 | 4 | 112 | 112 | — | 金额自适应 | `money`（`minDecimals=2 maxDecimals=4`） | C-MONEY | 右 | UI-ACC-005 | — | 始终 |
| `doc.tax` 税码 | 5 | 140 | 140 | 140 | 固定 | `tax` | C-TAX | 左 | — | — | 始终 |
| `doc.taxAmount` 税额 | 6 | 104 | 104 | — | 金额自适应 | `readonly`（来自税额预览 `lines[].tax_amount`，UI-BL-054） | 只读 | 右 | UI-ACC-001；预览未返回时 `—` | — | 始终 |
| `doc.amount` 金额 | 7 | 120 | 120 | — | 金额自适应 | `readonly`，`calculated` | 计算：UI-ACC-024（数量 × 单价，前端 BigInt，与现有一致） | 右 | UI-ACC-001 | — | 始终 |
| （删除） | 8 | 32 | 32 | 32 | 固定 | — | C-ICONBUTTON | 中 | — | 右 | 始终 |

合计行：第 1 列 `doc.total`；「税额」列 = 预览 `tax_total`；「金额」列 = `sumUnits`（不含税小计）。

列业务校验（点击保存后生效，UI-GRID-141）：收入科目为空或单价为空 → `ar.err.lineIncomplete`（与发票相同）。数量为空按 `'1'` 提交（与发票相同）。

C-TOTALS：`doc.subtotal` 小计 = 合计行金额；`doc.taxAmount` 税额 = 预览 `tax_total`；`doc.total` 总计 = 预览 `total` + 币种。预览进行中：税额与总计显示 C-LOADING `inline`；失败：显示 `—`，C-TOTALS 下方 `bl.tax.previewFail`（UI-BL-054）。**MUST NOT 前端计算税额。**

### C 详情（C-DATAGRID 只读）

列与 B 完全相同（顺序、宽度），去掉「删除」列（UI-TPL-DOC-005）；数据来自详情接口 `lines[]`，「税额」取 `lines[].tax_amount`（不再调用预览）。合计行同 B。C-TOTALS 三行取详情的 `subtotal` `tax_total` `total`。

## 10. 按钮定义表

### A 列表

| 按钮 | 位置 | 变体 | 文案 key | 快捷键 | 可用条件 | 确认 | 操作后 |
|---|---|---|---|---|---|---|---|
| 新建报价单 | PageHeader 右组最右 | primary + `Plus` | `quote.new` | `Alt+N` | 始终 | 无 | 跳转 `/ar/quotes/new`（带当前 `?party=`，UI-TPL-DOCLIST-009） |
| 导出 | PageHeader 右组 | secondary + `ChevronDown`（C-MENU：导出为 CSV） | `bl.export` | — | 阶段 BL-2 起渲染 | 超 5,000 条时提示 | UI-TPL-DOCLIST-010 |
| 清除筛选 | Toolbar | link | `search.clear` | — | 任一筛选非默认 | 无 | 恢复默认筛选 |

### B 新建 / 编辑

| 按钮 | 位置 | 变体 | 文案 key | 快捷键 | 可用条件 | 确认 | 操作后 |
|---|---|---|---|---|---|---|---|
| 保存 | ActionBar 右组最右 | primary | `common.save` | `Ctrl+S`、`Ctrl+Enter` | 非提交中；`?copy=` 预填加载完成 | 无 | `NEW`：`POST /ar/quotes` 成功 → `replace` 到 `/ar/quotes/:docId`（`VIEW`），Toast `quote.saved`（UI-TPL-DOC-034）；`EDIT`：`PUT /ar/quotes/:id`（带 `version`）→ 回到 `VIEW`，Toast 同上；409 → UI-TPL-DOC-034 |
| 清空 | ActionBar 右组（仅 `NEW`） | secondary | `action.clear` | — | 非提交中 | 脏时 UI-BUTTON-051 | UI-BUTTON-067；单号重新预填 |
| 取消 | ActionBar 右组（仅 `EDIT`） | secondary | `common.cancel` | `Esc`（焦点不在打开的下拉中时） | 非提交中 | 脏时 UI-BUTTON-051 | 回到 `VIEW`，丢弃修改 |
| 删除行 | 表格行内 | danger-ghost（图标） | `ui.grid.deleteRow` | `Ctrl+Delete` | 非尾部空行 | 无 | UI-GRID-057 |
| 返回列表 | PageHeader 左 | link + `ArrowLeft` | `quote.list.title` | `Alt+←` | 始终 | 脏时 UI-BUTTON-052 | 回列表并恢复状态（UI-BL-024） |

### C 详情 —— 按钮全集与顺序（UI-TPL-DOC-031/032）

PageHeader 右组（顺序固定）：

| 按钮 | 变体 | 文案 key | 快捷键 | 渲染条件 | 确认 | 操作后 |
|---|---|---|---|---|---|---|
| 复制 | secondary + `Copy` | `bl.copy` | — | 所有状态 | 无 | 跳转 `/ar/quotes/new?copy=:docId` |
| 打印 | secondary + `Printer` | `bl.print` | `Ctrl+P`（E-BL-06） | 所有状态 | 无 | 打开 D 路由 |
| 更多 | secondary + `ChevronDown`（C-MENU） | `bl.more` | — | 本页菜单无项 → **不渲染**（报价不过账，没有「查看会计分录」） | — | — |
| 右侧栏开关 | C-ICONBUTTON `PanelRight` | Tooltip `bl.aside.toggle` | `Ctrl+.` | 视口宽 < 1440 | 无 | UI-TPL-DOC-024 |

ActionBar（左组 → 右组，序号即位置；某状态下不允许的按钮**不渲染**）：

| 序号 | 按钮 | 组 | 变体 | 文案 key | 快捷键 | draft | sent | accepted | declined | converted | 确认 | 操作后 |
|---|---|---|---|---|---|---|---|---|---|---|---|---|
| L1 | 删除报价单 | 左 | danger secondary | `quote.delete` | — | ✓ | — | — | — | — | C-CONFIRM danger：`quote.deleteConfirm` | `DELETE /ar/quotes/:id` → 跳回列表（`replace`），Toast `quote.deleted`，列表刷新 |
| L2 | 标记为已拒绝 | 左 | danger secondary | `quote.markDeclined` | — | — | ✓ | ✓ | — | — | C-CONFIRM danger：`quote.declineConfirm`（无原因输入；UI-TPL-DOC-035 的「原因」仅适用于作废） | `POST …/status {to:'declined'}` → 刷新，Toast `quote.toast.status` |
| R1 | 编辑 | 右 | secondary + `Pencil` | `action.edit` | `F2`（焦点不在输入框） | ✓ | ✓ | — | — | — | 无 | 进入 `EDIT` 模式（URL 不变） |
| R2 | 重新打开 | 右 | primary（该状态的推荐下一步） | `quote.reopen` | — | — | — | — | ✓ | — | 无 | `POST …/status {to:'draft'}` → 刷新，Toast |
| R3 | 标记为已接受 | 右 | draft：secondary；sent：**primary** | `quote.markAccepted` | — | ✓ | ✓ | — | — | — | 无 | `POST …/status {to:'accepted'}` → 刷新，Toast；焦点到 R5 |
| R4 | 标记为已发送 | 右 | draft：**primary** | `quote.markSent` | — | ✓ | — | — | — | — | 无 | `POST …/status {to:'sent'}` → 刷新，Toast（不发邮件，OQ-BL-03） |
| R5 | 转换 | 右 | **primary** C-SPLITBUTTON + 尾图标 `ChevronRight`：主体 `quote.toOrder`，菜单项 ①转为销售订单（加速键 `O`）②转为发票（加速键 `I`） | 菜单 `Alt+C` | — | — | ✓ | — | — | 无 | 主体 → `/ar/orders/new?from=quote:<docId>`；菜单②→ `/ar/invoices/new?from=quote:<docId>`（UI-BL-040） |

各状态的 ActionBar 实际渲染（左 → 右；**粗体**为推荐下一步，位于最右）：
- `draft`：[删除报价单] ……… [编辑] [标记为已接受] [**标记为已发送**]
- `sent`：[标记为已拒绝] ……… [编辑] [**标记为已接受**]
- `accepted`：[标记为已拒绝] ……… [**转为销售订单 ▾**]
- `declined`：……… [**重新打开**]
- `converted`：ActionBar 左右两组均为空；提示区显示 `quote.convertedTo`（目标类型名 + 单号 link，取详情 `derived[0]`）

派生「已过期」（`valid_until < 今天` 且 `draft` / `sent`）：按钮集合**不变**；MessageBar `warning` 显示 `quote.expiredHint`（不可关闭，仅提示，不阻止「标记为已接受」—— 是否应阻止见 OQ-BL-121）。

确认框的登记：「删除报价单」「标记为已拒绝」两个确认需补登到 07 §5 确认表（由主线补登）。

转换的可用性：BL-00 UI-BL-044 写「不可用时 Disabled + Tooltip」，而 UI-TPL-DOC-032 规定由**状态**导致的不可用按钮不渲染。本页按 UI-TPL-DOC-032 执行：非 `accepted` 状态下转换按钮不渲染；`bl.convert.notAllowed` 本页不使用（矛盾已提交主线）。

## 11. Tab 顺序及默认焦点

- A：同 T-DOCLIST §3。默认焦点 SearchBox。
- B `NEW`：默认焦点 客户（T-DOC §7）；由 `?party=` 打开 → 明细表第一个可编辑格；由 `?copy=` 打开 → 客户字段（复制的客户可能需更换）。顺序：报价单号 → 客户 → 日期 → 有效期至 → 币种 → 参考号 → 备注 → 表格（收入科目 → 说明 → 数量 → 单价 → 税码，逐行；税额、金额只读不进 Tab）→ 清空 → 保存。
- B `EDIT`：默认焦点 报价单号（第一个可编辑字段）；顺序同 `NEW`，末尾为 取消 → 保存。
- C：默认焦点 推荐下一步按钮（`converted` 时无推荐按钮 → 焦点到明细表）。顺序：返回 → 复制 → 打印 →（右侧栏开关）→ 明细表 → ActionBar 左组 → 右组 → 右侧栏链接。`F2` 进入编辑；`[` `]` 切换上一张 / 下一张（BL-00 §10）。
- `F6` 区域、`Alt+L` 跳入表格：同 T-DOC §7。

## 12. 用户操作流程

**A 列表**
1. 进入：按 URL 参数请求 `GET /ar/quotes?…&limit=100`（BL-01 §2.1）；状态条计数取 `status_counts`。
2. 筛选 / 排序 / 分页：UI-TPL-DOCLIST-001～006。
3. `Enter` / 双击 / 单号 link → C（UI-TPL-DOCLIST-007，存列表状态）。

**B 新建**
1. 进入：并行请求 下一个编号、科目（现有 `trialBalance`）、税码、客户列表、应收设置（取 `quote_valid_days`、默认科目、默认税码）；`?copy=` 时另请求来源报价详情。
2. 选客户 → 币种默认、新行默认科目 / 税码按 UI-BL-050 更新（已录入的行不改）；右侧栏加载客户摘要（UI-TPL-DOC-021）。不做信用额度检查（UI-BL-052 仅针对发票 / 订单）。
3. 录入明细 → 400ms 防抖后 `POST /ar/tax-preview`（UI-BL-054）。
4. `Ctrl+S` / `Ctrl+Enter`：校验（顺序）报价单号 → 客户 → 日期 → 有效期至 → 表格格式错误 → 行业务校验 → 至少一行非空行（`ui.grid.needOneRow`）；失败按 UI-KEY-031 / UI-GRID-144。
5. `POST /ar/quotes`，体：`{ quote_no, contact_id, currency, issue_date, valid_until, reference, memo, lines[]: { account_code, description, qty || '1', unit_price || '0', tax_code_id || undefined } }`（行的构造与发票现有 `handleInvoice` 相同，`rows.filter(r => !isBlankRow(r))`）。状态由后端置为 `draft`。
6. 成功 → UI-TPL-DOC-034；失败 → MessageBar（后端文案），单号冲突 → 单号字段 Invalid 并聚焦。

**B 编辑**：C 中按「编辑」/ `F2` → 字段变为可编辑（预填现值）→ 保存 `PUT /ar/quotes/:id`（体同上 + `version`）→ 回到 C。状态不因编辑改变（`sent` 编辑后仍为 `sent`）。

**C 详情**
1. 进入：`GET /ar/quotes/:id`；右侧栏并行请求客户摘要。
2. 状态动作：按 §10 表；状态迁移成功后重新请求详情（不在前端推算状态）。
3. 转换：点「转为销售订单」或经菜单「转为发票」→ 目标新建页（UI-BL-040）；本页不发任何请求。目标单据保存 / 过账成功后，后端把报价置为 `converted`（UI-BL-043）。

**D 打印**：见 §13 D。

## 13. 不同业务状态下的页面表现

### 状态徽标（报价单）

| 状态 | tone | 文案 key |
|---|---|---|
| `draft` | neutral | `quote.status.draft` |
| `sent` | info | `quote.status.sent` |
| `accepted` | success | `quote.status.accepted` |
| `declined` | neutral | `quote.status.declined` |
| `converted` | neutral | `quote.status.converted` |
| 派生 `expired` | warning | `quote.status.expired` |

09 UI-ACC-040 尚无「业务线」部分时，以本表为准；主线补登后以 09 为准（两者 MUST 一致）。

### C 各状态

| 状态 | 单据头 / 明细 | ActionBar | 右侧栏「相关单据」 |
|---|---|---|---|
| `draft` | 只读 | §10 draft 行 | 通常为空 → 面板不渲染 |
| `sent` | 只读 | §10 sent 行 | 同上 |
| `accepted` | 只读 | §10 accepted 行 | 同上 |
| `declined` | 只读 | §10 declined 行 | 同上 |
| `converted` | 只读 | 两组为空，提示区 `quote.convertedTo` | 「派生」组：目标订单 / 发票（单号 link + 状态徽标 + 金额） |
| 任一状态 + 派生已过期 | 只读；「有效期至」值 `--color-warning` | 不变 | 不变 |

### D 打印版式（与 T-DOC UI-TPL-DOC-071 的差异）

| 项 | 规则 |
|---|---|
| 单据类型名 | `doc.type.quote`（报价单） |
| 右上信息 | 单号、日期、**有效期至**（替代到期日） |
| 往来单位块 | 标题 `quote.print.to`（报价给）+ 客户名称、联系人（`contact_name`）、地址；「送货至」= 客户 `shipping_address`（为空不显示） |
| 合计块 | 小计、按税码的税额（来自详情的 `tax_breakdown`；若详情不返回则只显示一行税额合计 —— 见 §16 依赖）、总计；**无**已收、余额 |
| 备注之后 | 一行 `quote.print.validity` |
| 水印 | `declined` 状态打印加斜向水印 `quote.status.declined`（规则同 UI-TPL-DOC-072）；其他状态无水印 |

## 14. 加载、空数据及异常状态

| 情形 | 表现 |
|---|---|
| A 首次加载 / 下一页 / 合计 | T-DOCLIST §5 |
| A 无任何报价 | C-EMPTY：标题 `quote.empty`，说明 `quote.emptyHint`，按钮「新建报价单」 |
| A 有筛选无结果 | `ui.empty.filtered` + 清除筛选 |
| B 下一个编号请求失败 | 单号留空，不报错（UI-BL-030） |
| B 应收设置请求失败 | 有效期按 + 30 天（OQ-BL-120），默认科目回落到 `'4000'`；不报错 |
| B `?copy=` 来源不存在 | MessageBar `error` `bl.err.sourceNotFound`，按空白新建打开（UI-BL-020） |
| B 来源客户已停用 | 客户字段清空 + `bl.err.partyInactive`（UI-BL-048） |
| B 税额预览失败 | UI-BL-054 |
| B 没有任何客户 | 客户选择器菜单 `ui.sel.noCustomers` |
| C 404 / 加载失败 | T-DOC §11 |
| C 状态迁移被后端拒绝（409 `quote.bad_transition`，例如另一用户已转换） | MessageBar `error` `quote.err.badTransition` + 自动重新请求详情 |
| 403 | MessageBar `error`；按钮照常渲染（OQ-15） |

## 15. 不同窗口尺寸下的表现

- A：T-DOCLIST §4；1280–1439 隐藏「参考号」列（已在 §9 定义）。
- B / C：T-DOC §12。明细列最小宽之和 = 36+220+160+72+112+140+104+120+32 = 996px；1024 宽（Rail 折叠）可用约 952px → 出现横向滚动，行号列与删除列固定（T-DOC §12 允许）。≥ 1280 宽无横向滚动。
- 单据头：≥ 1440 一行（6 字段）+ 备注行；1280–1439 两行（第 1 行 单号、客户、日期、有效期至；第 2 行 币种、参考号）；1024–1279 不超过三行。

## 16. 与其他页面的一致性要求

1. 明细列（顺序、宽度、编辑器、默认值、校验文案）与 P-AR-INVOICE、P-AR-ORDER、P-AR-CREDIT 完全一致（共享行模块，§3）。
2. 报价 → 订单 / 发票的转换约定（目标页负责）：目标新建页读取 `?from=quote:<id>` 后，预填客户、币种（Read-only，UI-BL-047）、全部行、备注；日期 = 今天；发票的到期日按客户账期计算；目标单据提交时携带 `source_type='quote'`、`source_id`（UI-BL-043）。报价页**不**发送状态迁移请求来表示「已转换」。
3. 状态动作按钮的样式、确认框、Toast 写法与 P-AR-ORDER、P-AP-ORDER 一致。
4. 后端依赖（实现前须确认 BL-01 已覆盖，否则按 AI-IMPLEMENTATION-RULES 的停止并报告流程处理）：①列表派生状态 `expired`（BL-01 §2.1 目前未列）②详情中按税码的税额明细 `tax_breakdown`（BL-01 §2.2 未列，§2.7 预览接口有）③报价 `PUT` 的 `version` 乐观锁（§2.3 已列）。

本页待确认事项（由主线登记到 14 / BL-00 §13）：

| 编号 | 问题 | 本期处理 |
|---|---|---|
| OQ-BL-120 | 应收设置的 `quote_valid_days` 为空或取不到时，报价有效期默认多少天？ | 按 30 天计算 |
| OQ-BL-121 | 已过有效期的报价是否允许「标记为已接受」与转换？ | 允许，只显示 `quote.expiredHint` 警告 |

## 17. 必须保留的现有功能

报价单为新页面，没有现有功能需要保留。以下从现有发票明细继承的行为 MUST 在本页同样可用：
1. 从 Excel 多行粘贴并自动加行；拖拽填充柄向下填充（现有 `pasteGrid`、`fillDown`）。
2. 新行科目默认 `4000`（在无客户 / 设置默认值时）、数量默认 `1`；科目选项为 income + expense 类科目（现有 `incomeOptions`）。
3. 行金额 = 数量 × 单价，前端 BigInt 精确计算（现有 `lib/money.ts`）。
4. Enter 换行、Tab 逐格、↑↓ 同列移动（C-EDITGRID）。

## 18. 禁止修改的内容

- 现有 `postARInvoice` 及发票页的请求体（转换由发票页按其文档实现，报价页不得改动它）。
- `lib/money.ts`、`lib/partyLabel.ts`、`lib/currencies.ts`、`lib/fiscalYear.ts` 的现有函数。
- 现有路由 `/c/:companyID/ar` 的前缀（BL-00 §4）。
- 税额计算（只在后端）；前端 MUST NOT 计算税额或含税总计。
- 状态迁移的合法性判定（只在后端）；前端只按 §10 表决定渲染哪些按钮。
- 后端任何代码。

## 19. 验收标准

1. T-DOCLIST、T-DOC 各自的验收项全部通过。
2. 新建：只用键盘完成 选客户 → 录 2 行 → `Ctrl+S`，跳转到详情，状态徽标「草稿」，单号 = 预填编号。
3. 有效期：日期改为 2026-12-25 → 有效期自动变为 2027-01-24（设置 30 天）；手动改有效期后再改日期 → 有效期不再变化；换客户后恢复自动计算。
4. 税额：修改单价后 ≤ 1 秒内税额与总计刷新；断开预览接口 → 税额显示 `—` 且出现 `bl.tax.previewFail`，仍可保存。
5. 状态：`draft` → 标记已发送 → 标记已接受 → 转为销售订单 → 保存订单后回到报价详情，状态为「已转换」，「相关单据」显示该订单，ActionBar 为空。
6. 各状态下 ActionBar 渲染的按钮及其从左到右顺序与 §10「各状态实际渲染」逐一一致；推荐下一步始终在最右且为 primary。
7. `valid_until` 早于今天的 `sent` 报价：列表同时显示「已发送」「已过期」两个徽标；状态条「已过期」计数包含它；详情显示 `quote.expiredHint`。
8. 编辑冲突：两个窗口同时编辑同一报价，后保存者看到 `bl.err.conflict` 与「重新加载」。
9. 删除：仅 `draft` 出现删除按钮；确认后回到列表且该行消失。
10. 打印：A4 预览显示「报价给」「有效期至」与有效期说明行；不显示已收 / 余额；`declined` 报价有水印。
11. 在详情按 `F2`（`draft` / `sent`）进入编辑；`accepted` 状态下 `F2` 无效。
12. 切换 EN：界面无中文残留。
