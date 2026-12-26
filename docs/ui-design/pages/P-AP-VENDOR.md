# P-AP-VENDOR · 供应商（列表 / 360 / 新建）

**必读最小文档集合**：[P-AR-CUSTOMER.md](P-AR-CUSTOMER.md)（本页的对称页，流程与状态以它为准）→ [business-lines/BL-00-Overview.md](../business-lines/BL-00-Overview.md)（§2.3、§8）→ [templates/T-DOCLIST.md](../templates/T-DOCLIST.md) → [templates/T-PARTY360.md](../templates/T-PARTY360.md) → [templates/T-SETTINGS.md](../templates/T-SETTINGS.md) → [09-Accounting-Display.md](../09-Accounting-Display.md) → 本文件。

> 本页与 P-AR-CUSTOMER 是**同一组组件**（`PartyListPage` + `Party360Page`，`kind="vendor"`）。按 UI-PAGE-006，本页给出完整的字段 / 列 / 按钮表；流程、状态、异常写「同 P-AR-CUSTOMER 第 n 节」，名词按 §16 替换表替换。
> 本页取代 [P-VENDORS.md](P-VENDORS.md)：原 T-MASTER 布局**由业务线取代，见 DD-BL-04**；原文档中仍成立的字段、校验、提交体与行为已带入 §8 与 §17。

## 1. Page ID

`P-AP-VENDOR`。子视图：

| 子视图 | 路由 | 模板 | 阶段 |
|---|---|---|---|
| A 列表 `P-AP-VENDOR-LIST` | `/c/:id/ap/vendors` | T-DOCLIST（往来单位变体，E-BL-180） | BL-1 |
| B 360 `P-AP-VENDOR-360` | `/c/:id/ap/vendors/:partyId?tab=activity\|open\|orders\|profile` | T-PARTY360 `VIEW` | BL-1（`orders` Tab BL-3） |
| C 新建 `P-AP-VENDOR-NEW` | `/c/:id/ap/vendors/new` | T-PARTY360 `NEW` | BL-1 |

AP **没有**「催收记录」Tab（BL-00 §2.3、UI-TPL-P360-007）。

## 2. 页面名称

供应商（Vendors）。Rail 子项与列表标题沿用现有 `nav.vendors`「供应商」。360 标题 = 供应商名称；新建标题 `party.new.vendor`「新增供应商」。

## 3. 当前源文件路径

现有：`web/src/pages/PartiesPage.tsx`，`kind="vendor"`（其余同 P-AR-CUSTOMER §3）。目标文件同 P-AR-CUSTOMER §3（同一组件；`CollectionNotes.tsx` 不用于本页）。`/c/:id/vendors`（含查询串）按 UI-BL-022 重定向到 `/c/:id/ap/vendors`。

**v0.43 已实现**，与客户页共用一套组件；与设计不一致处见 [P-AR-CUSTOMER §20](P-AR-CUSTOMER.md)。路由保留 `/vendors…`，`PartiesPage.tsx` 已删除。v0.45 起可以打印和导出名单、交易与未结单据。

## 4. 继承的页面模板

同 P-AR-CUSTOMER §4。

## 5. 使用的公共组件

同 P-AR-CUSTOMER §5，去掉 C-TIMELINE。

## 6. 页面结构示意图

### A 列表

```
┌ PageHeader：供应商                                       [导出 ▾] [+ 新增供应商] ┐
├ 状态条：全部 64 │ 有余额 18 │ 已逾期 3 │ 已停用 2                               ┤
├ Toolbar：[🔍 名称、联系人、邮箱、电话、税号…] [币种 ▾]  清除筛选         18 条 ┤
│ 名称 ▲          │ 联系人 │ 电话     │ 邮箱          │币种│账期│   余额   │  逾期    │
│ Delta Supply    │ 赵六   │ 555-0199 │ ar@delta.com  │CAD │ 45 │ 4,300.00 │   900.00 │
│ 合计（CAD）                                                  │ 21,000.00│ 2,400.00 │
```

### B 360

```
┌ PageHeader：← 供应商  Delta Supply                              [新建 ▾ Alt+N] ┐
├ KPI：余额 4,300.00 CAD │ 已逾期 900.00 │ 未核销 0.00 │ 本年采购 52,000.00 │ 最近付款 2026-12-05 ┤
├ Tabs：交易 │ 未结单据 │ 采购订单 │ 资料                                        ┤
│ 交易 Tab：日期 ▲ │ 类型 │ 单号 │ 参考号 │ 状态 │ 借方（付款/贷项）│ 贷方（账单）│ 余额 │
├ ActionBar（仅「资料」Tab）：[停用]                                  [取消] [保存] ┤
```

「资料」Tab：Panel 基本信息（名称、联系人、币种、税号）/ 联系方式（邮箱、电话）/ 地址（地址，仅一项）/ 交易默认值（账期、默认费用科目、默认税码）/ 备注。

### C 新建

同 B 的「资料」表单；无 KPI、无 Tabs。

## 7. 布局及尺寸

### 7.A 列表

同 P-AR-CUSTOMER §7.A（状态条 4 项、Toolbar、合计、新建），新建按钮文案 `party.new.vendor`。

### 7.B 360

KPI 条 5 格（每格最小 180，等分）：

| # | 标签 key | 数值来源（`summary`） | 色 | 点击 |
|---|---|---|---|---|
| 1 | `party.kpi.payableBalance` 余额（应付） | `balance` | 负数（预付）按 UI-ACC-004 | 切到「未结单据」Tab |
| 2 | `party.kpi.overdue` 已逾期 | `overdue` | > 0 时 `--color-error` | 「未结单据」Tab + 只看逾期 |
| 3 | `party.kpi.unallocated` 未核销 | `unallocated`（未核销付款 + 未用完的供应商贷项） | — | 「未结单据」Tab，类型「付款与贷项」 |
| 4 | `party.kpi.ytdPurchases` 本年采购 | `ytd_sales`（后端对供应商返回本年账单合计；字段名沿用 BL-01 §2.8，见 OQ-BL-182） | — | 「交易」Tab，类型 = 账单，日期 = 本财年 |
| 5 | `party.kpi.lastPayment` 最近付款 | `last_payment_date` | — | 不可点击 |

各 Tab 的 Toolbar：

| Tab | Toolbar |
|---|---|
| 交易 | 类型条（全部 / 账单 / 付款 / 供应商贷项；`?type=`；供应商贷项 BL-2 起）→ SearchBox（240）→ C-DATERANGE → 计数 |
| 未结单据 | 类型条（全部 / 账单 / 付款与贷项）→「只看逾期」→ 右侧 primary `ap.registerPayment`「登记付款」（`Alt+R`） |
| 采购订单 | 无类型条（只有一种单据）；状态条（全部 / 未完成 / 部分收票，`?status=`）→ 计数 |
| 资料 | 无 |

「资料」Tab：4 个 C-PANEL 中「地址」只有一个字段；其余同 P-AR-CUSTOMER §7.B。

## 8. 字段定义表

### 8.1 列表 Toolbar

同 P-AR-CUSTOMER §8.1（字段、顺序、宽度完全相同）。

### 8.2 360「资料」Tab / 新建表单

| 字段名称 | 所属区域 | 顺序 | 控件类型 | 宽度 | 对齐 | 默认值来源 | 必填 | 可编辑 | Tab 序 | 验证规则来源 |
|---|---|---|---|---|---|---|---|---|---|---|
| `party.name` 名称 | 基本信息 | 1 | C-INPUT（`maxLength=120`，placeholder `party.namePh`） | fill | 左 | `''` / `party.name` | 是 | 是 | 1 | 现有 `required` → `party.err.nameRequired` |
| `party.contact` 联系人 | 基本信息 | 2 | C-INPUT（`maxLength=80`） | lg | 左 | `''` / `party.contact_name` | 否 | 是 | 2 | 新增：BL-00 §8 |
| `party.currency` 币种 | 基本信息 | 3 | C-CURRENCY | xs | 左 | `NEW`：账套本位币（UI-ACC-014）；`VIEW`：`party.currency` | 是 | 是 | 3 | C-CURRENCY 项 10；`normCurrency` |
| `party.taxNo` 税号 | 基本信息 | 4 | C-INPUT（`maxLength=40`） | lg | 左 | `''` / `party.tax_reg_no` | 否 | 是 | 4 | 无 |
| `party.email` 邮箱 | 联系方式 | 5 | C-INPUT `type="email"`（`maxLength=120`） | xl | 左 | `''` / `party.email` | 否 | 是 | 5 | 现有 `type="email"` → `party.err.email` |
| `party.phone` 电话 | 联系方式 | 6 | C-INPUT（`maxLength=40`） | md | 左 | `''` / `party.phone` | 否 | 是 | 6 | 无 |
| `party.address` 地址（AP 只有一种地址，沿用现有 key「地址」） | 地址 | 7 | C-INPUT 多行（`rows=3`，`maxLength=300`；DD-BL-181） | fill | 左 | `''` / `party.address` | 否 | 是 | 7 | 无 |
| `party.terms` 账期 | 交易默认值 | 8 | C-INPUT 数字 + 后缀 `party.termsUnit`；placeholder = 应付设置默认账期 | xs | 右 | `''` / `party.payment_terms_days` | 否 | 是 | 8 | 新增：0～365 整数 → `party.err.terms` |
| `party.defaultExpenseAccount` 默认费用科目 | 交易默认值 | 9 | C-ACCOUNT（选项 = 可过账的费用类与资产类科目，`type ∈ {expense, asset}`；可清空） | lg | 左 | `''` / `party.default_account` | 否 | 是 | 9 | 选项本身约束；`hint` = `party.defaultAccountHint` |
| `party.defaultTax` 默认税码 | 交易默认值 | 10 | C-TAX（`emptyLabel = t('doc.noTax')`） | lg | 左 | `''` / `party.default_tax_code` | 否 | 是 | 10 | 选项本身约束 |
| `party.notes` 备注 | 备注 | 11 | C-INPUT 多行（`rows=2`，`maxLength=500`；DD-050） | fill | 左 | `''` / `party.notes` | 否 | 是 | 11 | 无 |

没有信用额度、送货地址（BL-00 §8）。请求体：`{ type: 'vendor', name, contact_name, email, phone, address, tax_reg_no, currency, payment_terms_days, default_account, default_tax_code, notes }`（空值规则同 P-AR-CUSTOMER §8.2；**不**发送 `credit_limit` 与 `shipping_address`）。`both` 类型保留原值，用勾选框“同时是客户”设置（OQ-41，2026-12-26 改写）。

### 8.3 Tab 筛选字段

同 P-AR-CUSTOMER §8.3，类型条选项按 §7.B 替换。

### 8.4 新增文案（P-AR-CUSTOMER §8.5 之外）

| key | 中文 | English |
|---|---|---|
| `party.new.vendor` | 新增供应商 | New vendor |
| `party.defaultExpenseAccount` | 默认费用科目 | Default expense account |
| `party.bothWarnVendor` | 该往来单位同时是客户和供应商；在此保存会将其类型改为“供应商”。 | This contact is both a customer and a vendor. Saving here changes its type to vendor. |
| `party.kpi.payableBalance` | 余额 | Balance |
| `party.kpi.ytdPurchases` | 本年采购 | Purchases this year |
| `party.kpi.lastPayment` | 最近付款 | Last payment |
| `party.tab.purchaseOrders` | 采购订单 | Purchase orders |
| `party.open.typeCashAp` | 付款与贷项 | Payments and credits |
| `party.activity.emptyVendor` | 该供应商还没有交易 | No transactions for this vendor yet |
| `party.empty.vendor` | 还没有供应商 | No vendors yet |
| `party.emptyHint.vendor` | 新增供应商后即可登记账单、安排付款。 | Add a vendor to start entering bills and scheduling payments. |
| `party.inactiveBannerVendor` | 该供应商已停用，不能用于新单据。 | This vendor is inactive and cannot be used on new documents. |
| `party.orders.emptyVendor` | 没有进行中的采购订单 | No open purchase orders |

复用现有：`nav.vendors`、`ap.registerPayment`，其余同 P-AR-CUSTOMER §8.5。

## 9. 表格列定义表

### 9.A 列表

与 P-AR-CUSTOMER §9.A 完全相同（列、宽度、格式、可见性）。

### 9.B1 「交易」Tab

列与 P-AR-CUSTOMER §9.B1 相同，金额方向按应付科目的会计方向：

| 列名称 | 顺序 | 默认宽 | 最小宽 | 最大宽 | 自适应 | 数据类型 | 编辑方式 | 对齐 | 数字格式 | 冻结 | 可见性 |
|---|---|---|---|---|---|---|---|---|---|---|---|
| `party.col.date` 日期 | 1 | 104 | 104 | 104 | 固定，sortable | `date` | 只读 | 左 | UI-ACC-050 | 左 | 始终 |
| `party.col.type` 类型 | 2 | 96 | 96 | 96 | 固定 | `text`（`doc.type.bill` / `payment` / `vcredit`） | 只读 | 左 | — | — | 始终 |
| `party.col.number` 单号 | 3 | 120 | 120 | 120 | 固定，sortable | `code`（link） | 只读 | 左 | — | — | 始终 |
| `party.col.reference` 参考号（账单显示供应商发票号 `vendor_ref`，其余显示 `reference`） | 4 | — | 140 | — | flex | `text` | 只读 | 左 | — | — | 始终 |
| `doc.status` 状态 | 5 | 160 | 160 | 160 | 固定 | `badge` | 只读 | 左 | — | — | 始终 |
| `party.col.debit` 借方 | 6 | 128 | 128 | — | 金额自适应 | `money`：付款金额、供应商贷项总额（减少应付） | 只读 | 右 | UI-ACC-001/003 | — | 始终 |
| `party.col.credit` 贷方 | 7 | 128 | 128 | — | 金额自适应 | `money`：账单总额（增加应付） | 只读 | 右 | UI-ACC-001/003 | — | 始终 |
| `party.col.runningBalance` 余额 | 8 | 128 | 128 | — | 金额自适应 | `money`：累计 贷 − 借（正数 = 欠供应商） | 只读 | 右 | UI-ACC-001/002/004 | — | 同 P-AR-CUSTOMER §9.B1 |

### 9.B2 「未结单据」Tab

同 P-AR-CUSTOMER §9.B2（列、宽度完全相同；付款 / 供应商贷项的原额与余额显示为负数）。

### 9.B3 「采购订单」Tab（BL-3）

| 列名称 | 顺序 | 默认宽 | 最小宽 | 最大宽 | 自适应 | 数据类型 | 编辑方式 | 对齐 | 数字格式 | 冻结 | 可见性 |
|---|---|---|---|---|---|---|---|---|---|---|---|
| `party.col.number` 单号 | 1 | 120 | 120 | 120 | 固定，sortable | `code`（link） | 只读 | 左 | — | 左 | 始终 |
| `party.col.date` 日期 | 2 | 104 | 104 | 104 | 固定，sortable（默认降序） | `date` | 只读 | 左 | UI-ACC-050 | — | 始终 |
| `party.col.validUntil` 交货日 | 3 | 104 | 104 | 104 | 固定 | `date` | 只读 | 左 | UI-ACC-050 | — | 始终 |
| `party.col.reference` 参考号 | 4 | — | 140 | — | flex | `text` | 只读 | 左 | — | — | 始终 |
| `doc.status` 状态 | 5 | 160 | 160 | 160 | 固定 | `badge`（`po.status.*`） | 只读 | 左 | — | — | 始终 |
| `doc.total` 金额 | 6 | 128 | 128 | — | 金额自适应 | `money` | 只读 | 右 | UI-ACC-001 | — | 始终 |

此 Tab 的列比 AR「报价与订单」少「类型」列（只有一种单据），属于 §16 替换表登记的差异。「交货日」列标题用 `po.expectedDate`（由 P-AP-ORDER 定义）。

## 10. 按钮定义表

| 按钮 | 位置 | 变体 | 文案 key | 快捷键 | 可用条件 | 确认 | 操作后 |
|---|---|---|---|---|---|---|---|
| 导出 | A PageHeader 右 | secondary 菜单 | `bl.export` | — | BL-2 起 | 无 | UI-TPL-DOCLIST-010 |
| 新增供应商 | A PageHeader 右 | primary + `Plus` | `party.new.vendor` | `Alt+N` | 始终 | 无 | → C |
| 新建 ▾ | B PageHeader 最右 | C-SPLITBUTTON primary：主体 = 新建账单；菜单 = 采购订单 `O`、账单 `B`、付款 `P`、批量付款 `M`、供应商贷项 `C` | `action.new` | `Alt+N` | 供应商启用 | 无 | 对应新建路由 + `?party=<id>`（批量付款为 `/ap/pay-bills?party=<id>`） |
| 登记付款 | B「未结单据」Toolbar 右 | primary | `ap.registerPayment` | `Alt+R` | 供应商启用 | 无 | → `/ap/payments/new?party=<id>` |
| 保存 / 取消 / 停用 / 启用 / 返回 | 同 P-AR-CUSTOMER §10 | 同 | 同（返回文案 `nav.vendors`） | 同 | 同 | 同 | `type: 'vendor'`；停用后 MessageBar 用 `party.inactiveBannerVendor` |

没有「对账单」按钮（DD-BL-07）。

## 11. Tab 顺序及默认焦点

同 P-AR-CUSTOMER §11；B 的 PageHeader 序列为 返回 → 新建；「资料」字段 Tab 序 1～11。

## 12. 用户操作流程

同 P-AR-CUSTOMER §12（后端依赖 D-1～D-3 同样适用），替换：`/ar/customers` → `/ap/vendors`（含 `…/{id}/summary`）、`/ar/invoices` → `/ap/bills`、`/ar/receipts` → `/ap/payments`、`/ar/credits` → `/ap/credits`、「登记收款」→「登记付款」。BL-4 起「交易」Tab 的数据源：AP 没有对账单接口，继续使用各类型列表接口合并（OQ-BL-182）。

## 13. 不同业务状态下的页面表现

同 P-AR-CUSTOMER §13，去掉「超信用额度」行；余额为负表示预付。

## 14. 加载、空数据及异常状态

同 P-AR-CUSTOMER §14，空态文案用 `party.empty.vendor` / `party.emptyHint.vendor` / `party.activity.emptyVendor`。

## 15. 不同窗口尺寸下的表现

同 P-AR-CUSTOMER §15（KPI 5 格，每格 ≥ 180）。

## 16. 与其他页面的一致性要求

替换表（P-AR-CUSTOMER → P-AP-VENDOR；除此之外两页完全相同）：

| 项 | P-AR-CUSTOMER | P-AP-VENDOR |
|---|---|---|
| `kind` / 提交的 `type` | `customer` | `vendor` |
| 路由前缀 | `/ar/customers` | `/ap/vendors` |
| 标题 / Rail | `nav.customers`（Rail 图标无，子项） | `nav.vendors` |
| 新增按钮、空态 | `party.new.customer`、`party.empty.customer` | `party.new.vendor`、`party.empty.vendor` |
| KPI | 6 格（含信用额度、本年销售、最近收款） | 5 格（无信用额度；本年采购；最近付款） |
| Tabs | 交易、未结单据、报价与订单、催收记录、资料 | 交易、未结单据、采购订单、资料 |
| 「资料」字段 | 含送货地址、信用额度；账单地址用 `party.billingAddress`；默认收入科目 | 无送货地址、无信用额度；地址用 `party.address`；默认费用科目 |
| 交易方向 | 发票 = 借方，收款 / 贷项 = 贷方，余额 = 借 − 贷 | 账单 = 贷方，付款 / 贷项 = 借方，余额 = 贷 − 借 |
| PageHeader 次要按钮 | 对账单 | 无 |
| 新建菜单 | 报价单 Q、销售订单 O、发票 I、收款 R、贷项通知 C | 采购订单 O、账单 B、付款 P、批量付款 M、供应商贷项 C |
| `both` 提示 | `party.bothWarn` | `party.bothWarnVendor` |
| 收付款按钮 | `ar.registerReceipt` | `ap.registerPayment` |

## 17. 必须保留的现有功能

同 P-AR-CUSTOMER §17，其中第 5 条为「提交时类型固定为 `vendor`」，第 9 条为 `/c/:id/vendors` 重定向。

## 18. 禁止修改的内容

同 P-AR-CUSTOMER §18。

## 19. 验收标准

同 P-AR-CUSTOMER §19（第 7 条余额 = 累计 贷 − 借），另加：

1. 「资料」Tab 没有信用额度与送货地址；请求体中不出现 `credit_limit` 与 `shipping_address`。
2. 默认费用科目的选项只含费用类与资产类可过账科目。
3. 与 P-AR-CUSTOMER 截图叠加：差异只在 §16 替换表所列项。

## 本页登记

| 编号 | 类型 | 内容 |
|---|---|---|
| OQ-BL-182 | 待确认 | `summary.ytd_sales` 对供应商的含义（本年账单合计）与 AP「交易」Tab 在 BL-4 的数据源（AP 无对账单接口）。本期处理：前端把 `ytd_sales` 显示为「本年采购」；「交易」Tab 始终用列表接口合并。需后端确认字段语义，或另增 `ytd_purchases` |
