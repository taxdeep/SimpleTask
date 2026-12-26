# P-AR-CUSTOMER · 客户（列表 / 360 / 新建）

**必读最小文档集合**：[AI-IMPLEMENTATION-RULES.md](../AI-IMPLEMENTATION-RULES.md) → [business-lines/BL-00-Overview.md](../business-lines/BL-00-Overview.md)（§3、§4、§8、§9、§11）→ [business-lines/BL-01-Backend-Requirements.md](../business-lines/BL-01-Backend-Requirements.md) §2.1、§2.8、§2.13、§2.14 → [templates/T-DOCLIST.md](../templates/T-DOCLIST.md)（及其引用的 [T-LIST.md](../templates/T-LIST.md)）→ [templates/T-PARTY360.md](../templates/T-PARTY360.md) → [templates/T-SETTINGS.md](../templates/T-SETTINGS.md) → [components/02-inputs.md](../components/02-inputs.md)、[components/03-accounting-inputs.md](../components/03-accounting-inputs.md)、[components/08-business-line.md](../components/08-business-line.md) → [09-Accounting-Display.md](../09-Accounting-Display.md) → 本文件。

> 本页与 [P-AP-VENDOR.md](P-AP-VENDOR.md) 是同一组组件的两个实例（`kind="customer"` / `kind="vendor"`），实现 MUST 是**一套**组件（`PartyListPage` + `Party360Page`），差异只按 P-AP-VENDOR §16 的替换表参数化（UI-ACC-042、UI-BL-001）。
> 本页取代 [P-CUSTOMERS.md](P-CUSTOMERS.md)：原 T-MASTER 的「列表 + 停靠编辑面板」布局**由业务线取代，见 DD-BL-04**；原文档中仍成立的字段、校验、提交体与行为已全部带入本文 §8 与 §17。

## 1. Page ID

`P-AR-CUSTOMER`。子视图：

| 子视图 | 路由 | 模板 | 阶段 |
|---|---|---|---|
| A 列表 `P-AR-CUSTOMER-LIST` | `/c/:id/ar/customers` | T-DOCLIST（往来单位变体） | BL-1 |
| B 360 `P-AR-CUSTOMER-360` | `/c/:id/ar/customers/:partyId?tab=activity\|open\|orders\|notes\|profile` | T-PARTY360 `VIEW` | BL-1（`orders` Tab BL-3，`notes` Tab BL-4） |
| C 新建 `P-AR-CUSTOMER-NEW` | `/c/:id/ar/customers/new` | T-PARTY360 `NEW` | BL-1 |

## 2. 页面名称

客户（Customers）。Rail 子项与列表标题沿用现有 `nav.customers`「客户」。360 标题 = 客户名称；新建标题 `party.new.customer`「新增客户」。

## 3. 当前源文件路径

现有：`web/src/pages/PartiesPage.tsx`（`kind="customer"`；状态 `parties` `form` `editingId` `q`；函数 `refresh` `handleSubmit` `handleEdit` `handleDelete` `resetForm`；常量 `emptyForm`；搜索 `rank(parties, q, p => [p.name, p.email, p.phone, p.tax_reg_no, p.address, p.notes])`）。API（`lib/api.ts`）：`listParties(companyID, kind)`（`GET /parties?kind=`，后端只返回 `is_active = TRUE` 的记录）、`createParty`（`POST`）、`updateParty`（`PATCH`）、`deleteParty`（`DELETE`，后端 `parties.Service.Deactivate`：**软停用**，置 `is_active = FALSE`）。类型 `Party`、`PartyInput`（`lib/types.ts`）。

目标：`web/src/pages/parties/PartyListPage.tsx`、`Party360Page.tsx`、`PartyProfileForm.tsx`、`PartyActivityTab.tsx`、`PartyOpenTab.tsx`、`PartyOrdersTab.tsx`、`CollectionNotes.tsx`（AR 专用，P-AR-AGING 复用）。`PartiesPage.tsx` 在 BL-1 完成后删除；`/c/:id/customers` 按 UI-BL-022 重定向到 `/c/:id/ar/customers`，**保留查询串**（`/customers?q=acme` → `/ar/customers?q=acme`）。

## 4. 继承的页面模板

A：T-DOCLIST（往来单位变体，差异见 §7.A 与 E-BL-180）。B：T-PARTY360 `VIEW`；其「交易」「未结单据」「报价与订单」Tab 的表格遵守 T-DOCLIST 的表格规则，「资料」Tab 遵守 T-SETTINGS 的表单规则。C：T-PARTY360 `NEW`。

## 5. 使用的公共组件

C-PAGE、C-SEGMENTED、C-FILTERBAR、C-SEARCHBOX、C-DATERANGE、C-CURRENCY、C-DATAGRID、C-BADGE、C-PANEL、C-TABS、C-FIELD、C-INPUT（含多行形态）、C-MONEY、C-ACCOUNT、C-TAX、C-CHECKBOX、C-DATEPICKER、C-SPLITBUTTON、C-MENU、C-BUTTON、C-ICONBUTTON、C-TIMELINE、C-ACTIONBAR、C-CONFIRM、C-TOAST、C-TOOLTIP、C-MESSAGEBAR、C-LOADING、C-EMPTY、C-ERROR。

## 6. 页面结构示意图

### A 列表

```
┌ PageHeader：客户                                         [导出 ▾] [+ 新增客户] ┐
├ 状态条：全部 128 │ 有余额 42 │ 已逾期 9 │ 已停用 6                              ┤
├ Toolbar：[🔍 名称、联系人、邮箱、电话、税号…] [币种 ▾]  清除筛选         42 条 ┤
├ MessageBar ─────────────────────────────────────────────────────────────────┤
│ ┌ Panel ────────────────────────────────────────────────────────────────────┐│
│ │ 名称 ▲            │ 联系人   │ 电话     │ 邮箱        │币种│账期│  余额  │  逾期  ││
│ │ ACME Ltd.         │ 王五     │ 555-0101 │ ap@acme.com │CAD │ 30 │ 6,000.00│3,000.00││
│ │ Bolt Inc. [客户+供应商] │    │          │             │USD │    │   800.00│        ││
│ │ …（唯一滚动区）                                                             ││
│ │ 合计（CAD）                                                 │ 48,200.00│6,100.00││
│ └────────────────────────────────────────────────────────────────────────────┘│
├ StatusBar：共 128 条 · 已筛选 42 条                         CAD · FY2026 · v  ┤
```

### B 360

```
┌ PageHeader：← 客户  ACME Ltd. [客户+供应商]          [对账单] [新建 ▾ Alt+N]   ┐
├ KPI：余额 6,000.00 CAD │ 已逾期 3,000.00 │ 未核销 500.00 │ 可用额度 14,000.00 / 20,000.00 │ 本年销售 80,000.00 │ 最近收款 2026-11-30 ┤
├ Tabs：交易 │ 未结单据 │ 报价与订单 │ 催收记录 │ 资料                           ┤
├ Toolbar（随 Tab，见 §7.B）────────────────────────────────────────────────────┤
├ MessageBar ─────────────────────────────────────────────────────────────────┤
├ Body（当前 Tab）                                                              │
│ 交易 Tab：                                                                   │
│ 日期 ▲  │ 类型  │ 单号      │ 参考号  │ 状态      │   借方   │   贷方   │  余额   │
│ 2026-11-01│发票 │ INV-000120│ PO 778  │ [部分结清]│ 1,000.00 │          │ 1,000.00│
│ 2026-11-15│收款 │ RCPT-00210│ CHQ 112 │ [已核销]  │          │   400.00 │   600.00│
│ …（打开时滚动到最后一行）                                                     │
├ ActionBar（仅「资料」Tab）：[停用]                       有未保存的更改 [取消] [保存] ┤
├ StatusBar ──────────────────────────────────────────────────────────────────┤
```

「资料」Tab Body：

```
│ ┌ 基本信息 ───────────────────────────────┐                                 │
│ │ 名称 *     [ACME Ltd.                  ] │                                 │
│ │ 联系人     [王五          ]              │                                 │
│ │ 币种 *     [CAD]                         │                                 │
│ │ 税号       [123456789RT   ]              │                                 │
│ ├ 联系方式 ────────────────────────────────┤                                 │
│ │ 邮箱       [ap@acme.com          ]       │                                 │
│ │ 电话       [555-0101   ]                 │                                 │
│ ├ 地址 ───────────────────────────────────┤                                 │
│ │ 账单地址   [3 行                        ]│                                 │
│ │ 送货地址   [3 行                        ]│                                 │
│ ├ 交易默认值 ─────────────────────────────┤                                 │
│ │ 账期       [30] 天                       │                                 │
│ │ 信用额度   [20,000.00] CAD               │                                 │
│ │ 默认收入科目 [4000 · Sales     ▾]        │                                 │
│ │ 默认税码   [GST · 5%  ▾]                 │                                 │
│ ├ 备注 ───────────────────────────────────┤                                 │
│ │ 备注       [2 行                        ]│                                 │
│ └──────────────────────────────────────────┘                                 │
```

### C 新建

与 B 的「资料」Tab 相同的表单；无 KPI 条、无 Tabs 条（UI-TPL-P360-001）；PageHeader：`← 客户  新增客户`；ActionBar：右组 `取消` → `保存`。

## 7. 布局及尺寸

### 7.A 列表

同 T-DOCLIST §1，差异（E-BL-180）：

| 区域 | 本页 |
|---|---|
| 状态条 | 4 项：`全部`（`status` 为空）/ `有余额`（`status=has_balance`：余额 ≠ 0，含负余额 = 预收）/ `已逾期`（`status=overdue`：逾期金额 > 0）/ `已停用`（`status=inactive`）。除「已停用」外其余各项只统计启用的客户。 |
| Toolbar | C-SEARCHBOX（宽 280）→ C-CURRENCY 筛选（宽 96，`?cur=`）→ 清除筛选 → 计数。**没有**日期范围与往来单位筛选（往来单位主数据没有单据日期；本身就是往来单位列表）。 |
| 合计行 | 余额、逾期两列按币种合计（UI-TPL-DOCLIST-006）。 |
| 新建 | PageHeader 右 primary + `Plus`，`party.new.customer`，`Alt+N` → 路由 C。 |

### 7.B 360

同 T-PARTY360 §1。KPI 条 6 格（本页定义，UI-TPL-P360-002），每格最小宽 160，等分：

| # | 标签 key | 数值来源（BL-01 §2.8 `summary`） | 色 | 点击 |
|---|---|---|---|---|
| 1 | `party.kpi.balance` 余额 | `balance` + 客户币种 | 负数按 UI-ACC-004 | 切到「未结单据」Tab |
| 2 | `party.kpi.overdue` 已逾期 | `overdue` | > 0 时 `--color-error` | 切到「未结单据」Tab 并勾选「只看逾期」（`?tab=open&overdue=1`） |
| 3 | `party.kpi.unallocated` 未核销 | `unallocated`（未核销的收款与未用完的贷项之和，显示为正数） | — | 切到「未结单据」Tab，类型条选「收款与贷项」 |
| 4 | `party.kpi.credit` 可用额度 / 信用额度 | `available_credit` / `credit_limit`；`credit_limit` 为空 → 显示 `party.kpi.noLimit`「不限」，无斜杠 | `available_credit < 0` 时 `--color-error` | 切到「资料」Tab 并聚焦信用额度字段 |
| 5 | `party.kpi.ytdSales` 本年销售 | `ytd_sales`（当前财年，不含已作废） | — | 切到「交易」Tab，类型 = 发票，日期范围 = 本财年 |
| 6 | `party.kpi.lastReceipt` 最近收款 | `last_payment_date`（`YYYY-MM-DD`；无 → `—`） | — | 不可点击 |

各 Tab 的 Toolbar：

| Tab | Toolbar（高 `--toolbar-h`） |
|---|---|
| 交易 `activity` | 类型条 C-SEGMENTED（全部 / 发票 / 收款 / 贷项通知；`?type=`；贷项通知在 BL-2 前不渲染）→ C-SEARCHBOX（单号、参考号、备注，宽 240，前端过滤已加载数据）→ C-DATERANGE（默认「全部」，`?from=&to=`）→ 右侧计数 |
| 未结单据 `open` | 类型条（全部 / 发票 / 收款与贷项；`?type=`）→ C-CHECKBOX「只看逾期」（`?overdue=1`）→ 右侧 primary `ar.registerReceipt`「登记收款」（`Alt+R`）|
| 报价与订单 `orders` | 类型条（全部 / 报价单 / 销售订单）→ 右侧计数 |
| 催收记录 `notes` | 无 Toolbar（新增表单在 Body 顶部，UI-TPL-P360-007）|
| 资料 `profile` | 无 Toolbar |

Tabs 在其阶段之前**不渲染**（不是 Disabled）：BL-1 时只有「交易」「未结单据」「资料」三项，`Alt+1`…`Alt+n` 按可见顺序编号；`?tab=orders` / `?tab=notes` 在未上线时按 `activity` 处理。

「资料」Tab：T-SETTINGS 的表单（UI-TPL-SETTINGS-001/002）：5 个 C-PANEL（基本信息 / 联系方式 / 地址 / 交易默认值 / 备注），宽 `min(100%, --form-max-w)`，左对齐，`Field layout="left"`，标签列 144。字段下预留错误行（UI-LAYOUT-093，本页不登记例外）。

### 7.C 新建

同「资料」Tab 的表单；Body 为 T-SETTINGS 布局。

## 8. 字段定义表

### 8.1 列表 Toolbar（子视图 A）

| 字段名称 | 所属区域 | 顺序 | 控件类型 | 宽度 | 对齐 | 默认值来源 | 必填 | 可编辑 | Tab 序 | 验证规则来源 |
|---|---|---|---|---|---|---|---|---|---|---|
| 状态条 | 状态条 | 1 | C-SEGMENTED（4 项，带计数） | 内容宽 | 左 | `?status=`，缺省「全部」 | — | 是 | 3（组内 ←→） | 无 |
| 搜索 | Toolbar | 2 | C-SEARCHBOX，placeholder `party.searchPh` | 280 | 左 | `?q=`（全局搜索带入，现有 `useListFilter`） | 否 | 是 | 4 | 无。匹配字段（服务端 `q`）：名称、联系人、邮箱、电话、税号、地址、备注 —— 现有 `rank` 的字段 + 联系人 |
| 币种 | Toolbar | 3 | C-CURRENCY（筛选形态，空 = 全部） | xs（96） | 左 | `?cur=`，缺省空 | 否 | 是 | 5 | 无 |
| 清除筛选 | Toolbar | 4 | link `search.clear` | — | — | 任一筛选非默认时渲染 | — | — | 6 | — |

### 8.2 360「资料」Tab / 新建表单（子视图 B、C）

表单状态 = 现有 `PartyInput` + BL-00 §8 扩展字段（下称 `PartyForm`）。`VIEW` 的初值来自 `GET /parties/{id}`（§12 依赖 D-1）；`NEW` 的初值见「默认值来源」。

| 字段名称 | 所属区域 | 顺序 | 控件类型 | 宽度 | 对齐 | 默认值来源 | 必填 | 可编辑 | Tab 序 | 验证规则来源 |
|---|---|---|---|---|---|---|---|---|---|---|
| `party.name` 名称 | 基本信息 | 1 | C-INPUT（`maxLength=120`，placeholder `party.namePh`） | fill | 左 | `NEW`：`''`（现有 `emptyForm.name`）；`VIEW`：`party.name` | 是 | 是 | 1 | 现有 `<input required>` → 保存时校验：`name.trim() === ''` → `party.err.nameRequired` |
| `party.contact` 联系人 | 基本信息 | 2 | C-INPUT（`maxLength=80`） | lg | 左 | `''` / `party.contact_name` | 否 | 是 | 2 | 新增：BL-00 §8（≤ 80） |
| `party.currency` 币种 | 基本信息 | 3 | C-CURRENCY | xs | 左 | `NEW`：账套本位币 `useCompany().company.BaseCurrency`（UI-ACC-014；现有写死 `'CAD'`）；`VIEW`：`party.currency` | 是 | 是（已有单据后是否可改由后端裁决，前端不预判） | 3 | C-CURRENCY 项 10；现有 `normCurrency` |
| `party.taxNo` 税号 | 基本信息 | 4 | C-INPUT（`maxLength=40`） | lg | 左 | `''` / `party.tax_reg_no` | 否 | 是 | 4 | 无 |
| `party.email` 邮箱 | 联系方式 | 5 | C-INPUT `type="email"`（`maxLength=120`） | xl | 左 | `''` / `party.email` | 否 | 是 | 5 | 现有 `type="email"` → 保存时校验：非空且不匹配 `^[^@\s]+@[^@\s]+\.[^@\s]+$` → `party.err.email` |
| `party.phone` 电话 | 联系方式 | 6 | C-INPUT（`maxLength=40`） | md | 左 | `''` / `party.phone` | 否 | 是 | 6 | 无 |
| `party.billingAddress` 账单地址（现有字段 `address`；现有标签 `party.address`「地址」，本页改用新 key 区分两种地址） | 地址 | 7 | C-INPUT 多行（`rows=3`，`maxLength=300`；DD-BL-181） | fill | 左 | `''` / `party.address` | 否 | 是 | 7 | 无 |
| `party.shippingAddress` 送货地址 | 地址 | 8 | C-INPUT 多行（`rows=3`，`maxLength=300`） | fill | 左 | `''` / `party.shipping_address` | 否 | 是 | 8 | 新增：BL-00 §8 |
| `party.terms` 账期 | 交易默认值 | 9 | C-INPUT（`inputMode="numeric"`，只接受数字，右侧后缀文字 `party.termsUnit`「天」）；placeholder = 应收设置默认账期（`{n}`，如「30」，取 BL-01 §2.11 `default_terms_days`，未加载到时无 placeholder） | xs | 右 | `''`（空 = 使用应收设置的默认账期）/ `party.payment_terms_days` | 否 | 是 | 9 | 新增：整数 0～365，否则 `party.err.terms` |
| `party.creditLimit` 信用额度 | 交易默认值 | 10 | C-MONEY（`maxDecimals=2`，不允许负数；后缀 = 当前「币种」字段值） | md | 右 | `''`（空 = 不限）/ `party.credit_limit` | 否 | 是 | 10 | 新增：≥ 0，否则 `party.err.creditLimit`；`hint` = `party.creditLimitHint` |
| `party.defaultAccount` 默认收入科目 | 交易默认值 | 11 | C-ACCOUNT（选项 = 可过账的收入类科目，按 `type === 'income'` 过滤；可清空） | lg | 左 | `''` / `party.default_account` | 否 | 是 | 11 | 选项本身约束；`hint` = `party.defaultAccountHint` |
| `party.defaultTax` 默认税码 | 交易默认值 | 12 | C-TAX（`emptyLabel = t('doc.noTax')`；可清空） | lg | 左 | `''` / `party.default_tax_code` | 否 | 是 | 12 | 选项本身约束 |
| `party.notes` 备注 | 备注 | 13 | C-INPUT 多行（`rows=2`，`maxLength=500`；现有 `<textarea rows={2}>`；DD-050） | fill | 左 | `''` / `party.notes` | 否 | 是 | 13 | 无 |

说明：
- 表单中**没有**「类型」字段：提交时 `type` 固定为 `'customer'`（现有 `payload = { ...form, type: kind }`，OQ-41 已决：保持）。类型为 `both` 的客户，「资料」Tab 顶部（第一个 Panel 之上）显示一行 `--text-sm` `--color-warning` 提示 `party.bothWarn`；该提示只告知现有行为，不改变提交。**〔2026-12-26 改写〕** 以 OQ-41 的新决定为准：保留原类型，用勾选框“同时是供应商”设置 `both`，不显示该提示。
- 多行字段内 `Enter` 换行；`Ctrl+Enter` / `Ctrl+S` 保存（DD-050、E-15）。单行字段内 `Enter` = 保存（UI-KEY-020）。
- 请求体：`{ type: 'customer', name, contact_name, email, phone, address: billingAddress, shipping_address, tax_reg_no, currency, payment_terms_days: 空 → null 否则整数, credit_limit: 空 → null 否则十进制字符串, default_account: 空 → null, default_tax_code: 空 → null, notes }`。现有 7 个字段的取值方式与现有 `handleSubmit` 一致：均按用户输入原样提交（现有代码不 trim 任何字段；`name.trim()` 只用于必填校验，见 §19-2）。

### 8.3 「未结单据」与「交易」Tab 的筛选字段

| 字段名称 | 所属区域 | 顺序 | 控件类型 | 宽度 | 对齐 | 默认值来源 | 必填 | 可编辑 | Tab 序 | 验证规则来源 |
|---|---|---|---|---|---|---|---|---|---|---|
| 类型条（交易） | Toolbar | 1 | C-SEGMENTED | 内容宽 | 左 | `?type=`，缺省「全部」 | — | 是 | Tab 序 | 无 |
| 搜索（交易） | Toolbar | 2 | C-SEARCHBOX，placeholder `party.activity.searchPh` | 240 | 左 | `?q=`（本 Tab 内） | 否 | 是 | — | 无 |
| 日期范围（交易） | Toolbar | 3 | C-DATERANGE | 200 | 左 | `?from=&to=`，缺省「全部」 | 否 | 是 | — | C-DATERANGE 项 10 |
| 类型条（未结） | Toolbar | 1 | C-SEGMENTED | 内容宽 | 左 | `?type=`，缺省「全部」 | — | 是 | — | 无 |
| `party.open.overdueOnly` 只看逾期 | Toolbar | 2 | C-CHECKBOX | 内容宽 | 左 | `?overdue=1` | 否 | 是 | — | 无 |

### 8.4 「催收记录」Tab 新增表单

与 P-AR-AGING §8.3 完全相同（同一组件 `CollectionNotes`），本页不重复；字段表以 P-AR-AGING 为准。

### 8.5 新增文案

| key | 中文 | English |
|---|---|---|
| `party.searchPh` | 搜索名称、联系人、邮箱、电话、税号 | Search name, contact, email, phone, tax number |
| `party.new.customer` | 新增客户 | New customer |
| `party.status.all` | 全部 | All |
| `party.status.hasBalance` | 有余额 | With balance |
| `party.status.overdue` | 已逾期 | Overdue |
| `party.status.inactive` | 已停用 | Inactive |
| `party.contact` | 联系人 | Contact |
| `party.billingAddress` | 账单地址 | Billing address |
| `party.shippingAddress` | 送货地址 | Shipping address |
| `party.terms` | 账期 | Payment terms |
| `party.termsUnit` | 天 | days |
| `party.termsDefault` | 默认（{n} 天） | Default ({n} days) |
| `party.creditLimit` | 信用额度 | Credit limit |
| `party.creditLimitHint` | 留空表示不限。超出额度时开票会提示，但不阻止。 | Leave blank for no limit. Exceeding it shows a warning but does not block. |
| `party.defaultAccount` | 默认收入科目 | Default income account |
| `party.defaultAccountHint` | 新单据第一行的科目默认值 | Used as the account on the first line of new documents |
| `party.defaultTax` | 默认税码 | Default tax code |
| `party.panel.basic` | 基本信息 | Details |
| `party.panel.contact` | 联系方式 | Contact details |
| `party.panel.address` | 地址 | Addresses |
| `party.panel.defaults` | 交易默认值 | Transaction defaults |
| `party.panel.notes` | 备注 | Notes |
| `party.err.nameRequired` | 请填写名称 | Enter a name |
| `party.err.email` | 邮箱格式不正确 | Enter a valid email address |
| `party.err.terms` | 账期须为 0～365 的整数 | Terms must be a whole number from 0 to 365 |
| `party.err.creditLimit` | 信用额度不能为负数 | Credit limit cannot be negative |
| `party.bothWarn` | 该往来单位同时是客户和供应商；在此保存会将其类型改为“客户”。 | This contact is both a customer and a vendor. Saving here changes its type to customer. |
| `party.toast.created` | {name} 已创建 | {name} created |
| `party.toast.saved` | {name} 已保存 | {name} saved |
| `party.toast.deleted` | {name} 已停用 | {name} deactivated |
| `party.toast.activated` | {name} 已启用 | {name} reactivated |
| `party.delete.body` | 停用后不能再用于新单据；已有单据不受影响。 | It can no longer be used on new documents. Existing documents are kept. |
| `party.activate` | 启用 | Reactivate |
| `party.activate.title` | 启用 {name}？ | Reactivate {name}? |
| `party.tab.activity` | 交易 | Transactions |
| `party.tab.open` | 未结单据 | Open items |
| `party.tab.orders` | 报价与订单 | Quotes and orders |
| `party.tab.notes` | 催收记录 | Collection notes |
| `party.tab.profile` | 资料 | Profile |
| `party.kpi.balance` | 余额 | Balance |
| `party.kpi.overdue` | 已逾期 | Overdue |
| `party.kpi.unallocated` | 未核销 | Unapplied |
| `party.kpi.credit` | 可用额度 / 信用额度 | Available / limit |
| `party.kpi.noLimit` | 不限 | No limit |
| `party.kpi.ytdSales` | 本年销售 | Sales this year |
| `party.kpi.lastReceipt` | 最近收款 | Last receipt |
| `party.col.contact` | 联系人 | Contact |
| `party.col.terms` | 账期 | Terms |
| `party.col.balance` | 余额 | Balance |
| `party.col.overdue` | 逾期 | Overdue |
| `party.col.date` | 日期 | Date |
| `party.col.type` | 类型 | Type |
| `party.col.number` | 单号 | Number |
| `party.col.reference` | 参考号 | Reference |
| `party.col.debit` | 借方 | Debit |
| `party.col.credit` | 贷方 | Credit |
| `party.col.runningBalance` | 余额 | Balance |
| `party.col.dueDate` | 到期日 | Due date |
| `party.col.daysOverdue` | 逾期天数 | Days overdue |
| `party.col.original` | 原额 | Original |
| `party.col.validUntil` | 有效期至 / 交货日 | Valid until / delivery |
| `party.activity.searchPh` | 搜索单号、参考号、备注 | Search number, reference, memo |
| `party.activity.truncated` | 仅显示最近 500 条，请用日期范围缩小 | Showing the latest 500 only. Narrow the date range. |
| `party.activity.typeAll` | 全部 | All |
| `party.open.typeCash` | 收款与贷项 | Receipts and credits |
| `party.open.overdueOnly` | 只看逾期 | Overdue only |
| `party.orders.empty` | 没有进行中的报价或订单 | No open quotes or orders |
| `party.activity.empty` | 该客户还没有交易 | No transactions for this customer yet |
| `party.open.empty` | 没有未结单据 | Nothing outstanding |
| `party.empty.customer` | 还没有客户 | No customers yet |
| `party.emptyHint.customer` | 新增客户后即可为其开具发票、登记收款。 | Add a customer to start invoicing and recording receipts. |
| `party.inactiveBanner` | 该客户已停用，不能用于新单据。 | This customer is inactive and cannot be used on new documents. |
| `party.err.notFound` | 找不到该往来单位，可能已被删除或你无权查看。 | This contact was not found or you do not have access. |

复用现有：`nav.customers`、`party.name` `party.namePh` `party.email` `party.phone` `party.taxNo` `party.currency` `party.notes` `party.delete`（「停用」）`party.both` `party.bothMark` `party.empty`、`status.inactive`、`status.doc.*`、`status.alloc.*`、`status.void`、`doc.noTax`、`ar.registerReceipt`、`common.save` `common.cancel`、`search.clear`、`ui.action.unsaved` `ui.action.noChanges`、`ui.empty.filtered`、`ui.error.generic`、`ui.error.load`、`ui.action.retry`。类型名 `doc.type.invoice` `doc.type.receipt` `doc.type.credit` `doc.type.quote` `doc.type.so` 由 BL-00 §5 定义。

现有源码中写死的中文 `'加载失败'` `'操作失败'` `'删除失败'` → `ui.error.load` / `ui.error.generic`；`t('common.save') + ' ✓'` / `t('party.add') + ' ✓'` → Toast `party.toast.saved` / `party.toast.created`。

## 9. 表格列定义表

### 9.A 客户列表（C-DATAGRID，行类型 `PartyListRow` = `Party` + `balance` `overdue`，`rowKey = id`，`rowMuted = !is_active`）

默认排序：`party`（名称升序）—— 与单据列表的 `-date` 不同（往来单位没有日期，E-BL-180）。

| 列名称 | 顺序 | 默认宽 | 最小宽 | 最大宽 | 自适应 | 数据类型 | 编辑方式 | 对齐 | 数字格式 | 冻结 | 可见性 |
|---|---|---|---|---|---|---|---|---|---|---|---|
| `party.name` 名称（`type === 'both'` 时名称后跟 C-BADGE `sm` neutral `party.both`；停用时后跟 C-BADGE `sm` neutral `status.inactive`；名称本身是 link → B） | 1 | — | 220 | — | flex，sortable | `text` | 只读 | 左 | — | 左 | 始终 |
| `party.col.contact` 联系人 | 2 | 140 | 140 | 140 | 固定 | `text`（空 → 空白） | 只读 | 左 | — | — | 宽 < 1440 时隐藏 |
| `party.phone` 电话 | 3 | 128 | 128 | 128 | 固定 | `text`（空 → 空白） | 只读 | 左 | — | — | 始终 |
| `party.email` 邮箱 | 4 | 200 | 200 | 200 | 固定 | `text`（空 → 空白） | 只读 | 左 | — | — | 宽 < 1440 时隐藏 |
| `party.currency` 币种 | 5 | 64 | 64 | 64 | 固定 | `code` | 只读 | 左 | — | — | 始终 |
| `party.col.terms` 账期 | 6 | 64 | 64 | 64 | 固定 | `int`（空 → 空白，表示使用默认） | 只读 | 右 | 整数 | — | 始终 |
| `party.col.balance` 余额 | 7 | 128 | 128 | — | 金额自适应，sortable（`balance`） | `money` | 只读 | 右 | UI-ACC-001/002/004（负数 = 预收，着色） | — | 始终 |
| `party.col.overdue` 逾期 | 8 | 128 | 128 | — | 金额自适应，sortable（`overdue`） | `money`（0 → 空白，UI-ACC-003） | 只读 | 右 | UI-ACC-001；> 0 时 `--color-error` | — | 始终 |

原「类型」列取消（`both` 用名称后的徽标表达；`customer` 为本页默认，无需显示），见 DD-BL-182。1280 宽时可见列最小宽之和 = 220 + 128 + 64 + 64 + 128 + 128 = 732px ≤ Body 可用宽（1280 − 176 − 2×`--page-pad`）。

### 9.B1 「交易」Tab（C-DATAGRID，行类型 `PartyTxnRow`，`rowKey = type + ':' + id`，`rowMuted = status === 'void'`）

默认排序 `date` **升序**（DD-BL-180），同日按单号升序；首次加载完成后滚动到最后一行（Current 行 = 最后一行）。

| 列名称 | 顺序 | 默认宽 | 最小宽 | 最大宽 | 自适应 | 数据类型 | 编辑方式 | 对齐 | 数字格式 | 冻结 | 可见性 |
|---|---|---|---|---|---|---|---|---|---|---|---|
| `party.col.date` 日期 | 1 | 104 | 104 | 104 | 固定，sortable | `date` | 只读 | 左 | UI-ACC-050 | 左 | 始终 |
| `party.col.type` 类型 | 2 | 96 | 96 | 96 | 固定 | `text`（`doc.type.*`） | 只读 | 左 | — | — | 始终 |
| `party.col.number` 单号 | 3 | 120 | 120 | 120 | 固定，sortable | `code`（link → 单据详情） | 只读 | 左 | — | — | 始终 |
| `party.col.reference` 参考号 | 4 | — | 140 | — | flex | `text` | 只读 | 左 | — | — | 始终 |
| `doc.status` 状态 | 5 | 160 | 160 | 160 | 固定 | `badge`（UI-ACC-040；发票带派生「已逾期」，UI-TPL-DOCLIST-011） | 只读 | 左 | — | — | 始终 |
| `party.col.debit` 借方 | 6 | 128 | 128 | — | 金额自适应 | `money`：发票总额 | 只读 | 右 | UI-ACC-001/003（空白） | — | 始终 |
| `party.col.credit` 贷方 | 7 | 128 | 128 | — | 金额自适应 | `money`：收款金额、贷项总额 | 只读 | 右 | UI-ACC-001/003 | — | 始终 |
| `party.col.runningBalance` 余额 | 8 | 128 | 128 | — | 金额自适应 | `money`：自第一行起累计 借 − 贷（作废行不计入，余额格显示上一行的值并 muted） | 只读 | 右 | UI-ACC-001/002/004 | — | 仅当 类型 = 全部 且 排序 = `date` 升序 且 日期范围 = 全部（BL-4 起任意日期范围，起点为对账单接口的 `opening_balance`）且 结果为单一币种 时渲染；否则整列不渲染 |

合计行：借方合计、贷方合计（按币种分行，UI-ACC-015），余额列显示最后一行余额。

### 9.B2 「未结单据」Tab（行类型 `PartyOpenRow`，`rowKey = type + ':' + id`）

默认排序：到期日升序（无到期日的收款 / 贷项排最后），再按单号。

| 列名称 | 顺序 | 默认宽 | 最小宽 | 最大宽 | 自适应 | 数据类型 | 编辑方式 | 对齐 | 数字格式 | 冻结 | 可见性 |
|---|---|---|---|---|---|---|---|---|---|---|---|
| `party.col.type` 类型 | 1 | 96 | 96 | 96 | 固定 | `text` | 只读 | 左 | — | 左 | 始终 |
| `party.col.number` 单号 | 2 | 120 | 120 | 120 | 固定，sortable | `code`（link） | 只读 | 左 | — | 左 | 始终 |
| `party.col.date` 日期 | 3 | 104 | 104 | 104 | 固定，sortable | `date` | 只读 | 左 | UI-ACC-050 | — | 始终 |
| `party.col.dueDate` 到期日 | 4 | 104 | 104 | 104 | 固定，sortable | `date`（收款 / 贷项为空白） | 只读 | 左 | UI-ACC-045（逾期着色） | — | 始终 |
| `party.col.daysOverdue` 逾期天数 | 5 | 88 | 88 | 88 | 固定，sortable | `int`：`今天 − 到期日`，≤ 0 → 空白 | 只读 | 右 | 「{n} 天」；> 60 用 `--color-error` | — | 始终 |
| `party.col.reference` 参考号 | 6 | — | 140 | — | flex | `text` | 只读 | 左 | — | — | 始终 |
| `party.col.original` 原额 | 7 | 128 | 128 | — | 金额自适应 | `money`：发票总额；收款 / 贷项金额显示为**负数** | 只读 | 右 | UI-ACC-001/002 | — | 宽 < 1440 时隐藏 |
| `party.col.balance` 余额 | 8 | 128 | 128 | — | 金额自适应，sortable | `money`：发票余额；收款未核销 / 贷项未使用显示为负数 | 只读 | 右 | UI-ACC-001/002/004 | — | 始终 |

合计行：余额按币种求和（正负相抵 = 净应收）。

### 9.B3 「报价与订单」Tab（BL-3）

| 列名称 | 顺序 | 默认宽 | 最小宽 | 最大宽 | 自适应 | 数据类型 | 编辑方式 | 对齐 | 数字格式 | 冻结 | 可见性 |
|---|---|---|---|---|---|---|---|---|---|---|---|
| `party.col.type` 类型 | 1 | 96 | 96 | 96 | 固定 | `text` | 只读 | 左 | — | 左 | 始终 |
| `party.col.number` 单号 | 2 | 120 | 120 | 120 | 固定，sortable | `code`（link） | 只读 | 左 | — | 左 | 始终 |
| `party.col.date` 日期 | 3 | 104 | 104 | 104 | 固定，sortable（默认降序） | `date` | 只读 | 左 | UI-ACC-050 | — | 始终 |
| `party.col.validUntil` 有效期至 / 交货日 | 4 | 104 | 104 | 104 | 固定 | `date`（报价 = `valid_until`，订单 = 交货日；空 → 空白） | 只读 | 左 | UI-ACC-050 | — | 始终 |
| `party.col.reference` 参考号 | 5 | — | 140 | — | flex | `text` | 只读 | 左 | — | — | 始终 |
| `doc.status` 状态 | 6 | 160 | 160 | 160 | 固定 | `badge`（报价含派生「已过期」） | 只读 | 左 | — | — | 始终 |
| `doc.total` 金额 | 7 | 128 | 128 | — | 金额自适应 | `money` | 只读 | 右 | UI-ACC-001 | — | 始终 |

## 10. 按钮定义表

| 按钮 | 位置 | 变体 | 文案 key | 快捷键 | 可用条件 | 确认 | 操作后 |
|---|---|---|---|---|---|---|---|
| 导出 | A PageHeader 右 | secondary + `ChevronDown` 菜单（项「导出为 CSV」） | `bl.export`（由 T-DOCLIST 页统一定义） | — | 阶段 BL-2 起渲染 | 无 | UI-TPL-DOCLIST-010 |
| 新增客户 | A PageHeader 右 | primary + `Plus` | `party.new.customer` | `Alt+N` | 始终 | 无 | → C |
| 对账单 | B PageHeader 右 | secondary + `FileText` | `nav.ar.statements`（BL-00 §3 子项文案「对账单」） | — | 阶段 BL-4 起渲染 | 无 | → `/ar/statements?party=<id>` |
| 新建 ▾ | B PageHeader 最右 | C-SPLITBUTTON primary：主体 = 新建发票；菜单 = 报价单 `Q`、销售订单 `O`、发票 `I`、收款 `R`、贷项通知 `C`（未上线阶段的项不渲染） | `action.new` | `Alt+N`（打开菜单） | 客户启用；停用时 Disabled，Tooltip `bl.err.partyInactive` | 无 | 对应新建路由 + `?party=<id>` |
| 登记收款 | B「未结单据」Toolbar 右 | primary | `ar.registerReceipt` | `Alt+R` | 客户启用 | 无 | → `/ar/receipts/new?party=<id>` |
| 保存 | B「资料」ActionBar 右最右 / C ActionBar 右最右 | primary | `common.save` | `Ctrl+S`；单行输入内 `Enter`；多行内 `Ctrl+Enter` | 脏且非提交中（非脏 → Disabled + `ui.action.noChanges`，UI-TPL-SETTINGS-004） | 无 | B：`updateParty(companyID, id, body)` → 基线更新，KPI 与标题刷新，Toast `party.toast.saved`；C：`createParty(companyID, body)` → `replace` 到 `/ar/customers/<newId>?tab=profile`，Toast `party.toast.created` |
| 取消 | B「资料」ActionBar 右 / C ActionBar 右 | secondary | `common.cancel` | `Esc`（焦点在表单内且无弹层时） | B：脏时可用；C：始终 | C 脏时 UI-BUTTON-051 | B：还原为基线；C：返回 A（`navigate(-1)`，无历史时 → A） |
| 停用 | B「资料」ActionBar 左 | secondary `danger` + `Ban` | `party.delete`（「停用」） | — | 客户启用时渲染 | C-CONFIRM：标题 `{party.delete} {name}？`，正文 `party.delete.body`，确认按钮 `party.delete`，danger | `deleteParty(companyID, id)`（软停用）→ 留在 B，标题出现停用徽标，MessageBar `info` `party.inactiveBanner`（不可关闭），「新建」Disabled，Toast `party.toast.deleted` |
| 启用 | B「资料」ActionBar 左（与停用同一位置，二者只渲染其一） | secondary + `RotateCcw` | `party.activate` | — | 客户停用时渲染；**依赖 D-3**，后端未提供前不渲染 | C-CONFIRM：标题 `party.activate.title`，确认按钮 `party.activate`，非 danger | `POST /parties/{id}/activate` → 刷新，Toast `party.toast.activated` |
| 返回 | B / C PageHeader 左 | link + `ArrowLeft` | `nav.customers` | `Alt+←` | 始终 | 脏时 UI-BUTTON-051 | → A（恢复列表状态，UI-BL-024） |

## 11. Tab 顺序及默认焦点

| 子视图 | 默认焦点 | Tab 序列 |
|---|---|---|
| A | SearchBox | 导出 → 新增客户 → 状态条 → SearchBox → 币种 → 清除筛选 → 表格 |
| B | Tabs 当前项（从 KPI 点击跳入时为目标 Tab 的第一个控件） | 返回 → 对账单 → 新建 → KPI 格（1～5，可点击者）→ Tabs → 当前 Tab 的 Toolbar → 表格 / 表单字段（§8.2 Tab 序 1～13）→ ActionBar（停用 / 启用 → 取消 → 保存） |
| C | 名称 | 返回 → 表单字段 1～13 → 取消 → 保存 |

`F6` 区域：A 同 T-DOCLIST §3；B：PageHeader → KPI → Tabs → Toolbar → Body → ActionBar。

## 12. 用户操作流程

**后端依赖**（除 BL-01 已列出的 §2.1、§2.8、§2.13、§2.14 外，本页另需以下 3 项，BL-01 尚未列出，见 OQ-BL-180）：

| # | 依赖 | 用途 |
|---|---|---|
| D-1 | `GET /parties/{id}`（含已停用记录）→ `Party` + 扩展字段 | B 的标题与「资料」Tab 初值（现有只有列表接口） |
| D-2 | `GET /ar/customers`（BL-01 §4.4；不是 `/parties`）：`q` `status=has_balance\|overdue\|inactive` `currency` `sort` `cursor` `limit`，返回 `items` `totals` `status_counts`；`status=inactive` 返回停用记录 | A 的状态条、分页、合计 |
| D-3 | `POST /parties/{id}/activate` | B 的「启用」 |

1. **浏览**：A 打开 → `GET /ar/customers?sort=party&limit=100` → 表格；状态条计数来自 `status_counts`。全局搜索带 `?q=` 进入时已过滤。
2. **新增**：A `Alt+N` → C → 名称 → … → `Ctrl+S` → `createParty` → 进入 B 的「资料」Tab；Toast。
3. **查看客户**：A 行 `Enter` → B（默认「交易」Tab）。并行请求：D-1（标题、资料）、`summary`（KPI，`GET /ar/customers/{id}/summary`，BL-01 §4.4）、当前 Tab 数据。其余 Tab 首次切换时才请求，之后保持挂载（UI-TPL-P360-003）。
4. **交易 Tab 数据**：BL-1～BL-3：并行 `GET /ar/invoices?party=<id>&limit=500`、`GET /ar/receipts?party=<id>&limit=500`（BL-2 起加 `GET /ar/credits?party=<id>`），前端按日期合并；任一类型超过 500 条时表尾显示一行 `--text-sm` muted 提示 `party.activity.truncated`（「仅显示最近 500 条，请用日期范围缩小」）并只保留最近 500 条。BL-4 起改为 `GET /ar/statements/<id>?kind=activity&from=&to=`。
5. **未结单据 Tab**：`GET /ar/invoices?party=<id>&status=posted,partial` + `GET /ar/receipts?party=<id>&status=unallocated`（+ 贷项 `status=unallocated`）。「登记收款」→ `/ar/receipts/new?party=<id>`。
6. **编辑资料**：B「资料」Tab → 修改 → `Ctrl+S` → `updateParty`（现有 `PATCH`，请求体见 §8.2）。成功：基线更新；若改了名称，PageHeader 标题与 Rail 无关处同步；KPI 重新请求（信用额度可能变化）。
7. **停用**：「停用」→ 确认 → `deleteParty`（软停用）→ 停留在 B。
8. **从客户发起单据**：「新建 ▾」→ 选类型 → 新建路由带 `?party=<id>`（UI-BL-020）。
9. **离开**：脏状态下切 Tab、点返回、点 Rail、关闭浏览器 → UI-BUTTON-051 / `beforeunload`。

## 13. 不同业务状态下的页面表现

| 状态 | A 列表 | B 360 |
|---|---|---|
| 启用、无交易 | 余额、逾期空白 | KPI 全为 0 / `—`；交易 Tab 空态 `party.activity.empty` + 按钮「新建发票」 |
| 有逾期 | 逾期列红色 | KPI「已逾期」红色；未结单据 Tab 中逾期行到期日着色 |
| 余额为负（预收） | 余额列负数着色 | KPI 余额负数；未结单据 Tab 收款行为负余额 |
| 超信用额度（`available_credit < 0`） | — | KPI 第 4 格红色；「资料」Tab 信用额度字段 `hint` 后追加 `bl.credit.over` 的文字形式（只读提示） |
| 类型 `both` | 名称后 `party.both` 徽标 | 标题徽标；「资料」Tab 勾选框“同时是供应商”（OQ-41，2026-12-26 改写） |
| 已停用（`is_active = false`） | 仅在「已停用」状态条下出现；整行 muted + 徽标 | 标题徽标；MessageBar `info` `party.inactiveBanner`；「新建」「登记收款」Disabled（`bl.err.partyInactive`）；「资料」可编辑、ActionBar 左为「启用」 |
| 只读角色 | 同上（OQ-15：不按角色隐藏） | 同上；保存 / 停用被后端 403 → UI-FB-002 |

## 14. 加载、空数据及异常状态

| 情形 | 表现 |
|---|---|
| A 首次加载 | T-DOCLIST §5 |
| A 无客户（无筛选） | C-EMPTY：标题 `party.empty.customer`，说明 `party.emptyHint.customer`，按钮 `party.new.customer` |
| A 筛选无结果 | `ui.empty.filtered` + 清除筛选 |
| B 加载中 | KPI skeleton（6 格）+ 当前 Tab skeleton；标题位置 skeleton 宽 240 |
| B 客户不存在 / 404 | Body C-ERROR，标题 `party.err.notFound`，按钮「返回列表」；无 KPI、无 Tabs |
| B `summary` 失败 | KPI 条内一行 C-ERROR 行内 + 重试；其余正常 |
| B 某 Tab 数据失败 | 该 Tab Body 内 C-ERROR + 重试 |
| 交易 Tab 截断 | 表尾 `party.activity.truncated` |
| 保存失败 | MessageBar `error`（后端文案；字段级前端校验显示在字段下）；输入保留、仍为脏 |
| 停用失败 | MessageBar `error`；状态不变 |
| C 保存成功前离开 | UI-BUTTON-051 |

## 15. 不同窗口尺寸下的表现

| 视口宽 | A | B |
|---|---|---|
| ≥ 1440 | 8 列全显示 | KPI 6 格一行；表格全部列 |
| 1280–1439 | 隐藏「联系人」「邮箱」（E-BL-180 范围内的 T-DOCLIST §4 规则） | KPI 6 格一行（每格 ≥ 160）；未结单据隐藏「原额」 |
| 1024–1279 | 状态条横向滚动；币种筛选进「更多筛选」 | KPI 条横向滚动（UI-TPL-P360 §4）；「资料」表单单列（本就单列） |

## 16. 与其他页面的一致性要求

- 与 P-AP-VENDOR 为同一组件；差异只按 P-AP-VENDOR §16 替换表（UI-ACC-042、UI-BL-001）。
- 「交易」「未结单据」Tab 的列宽、徽标、金额格式与 P-AR-INVOICE / P-AR-RECEIPT 列表一致（T-DOCLIST UI-TPL-DOCLIST-011/012）。
- 「资料」Tab 与 P-PROFILE 使用同一 T-SETTINGS 表单布局（标签列 144、Panel 宽 720）。
- 客户在选择器（C-CUSTOMER）中的呈现由 `partyOptions()` 决定：名称、邮箱 hint、电话 / 税号可搜；本页新增的联系人**不**加入选择器关键字（避免改动 `lib/partyLabel.ts`）。
- 「催收记录」Tab 与 P-AR-AGING 的催收抽屉是同一组件 `CollectionNotes`。

## 17. 必须保留的现有功能

1. 列出客户（含类型为 `both` 的往来单位，现有 `listParties(companyID, 'customer')` 行为）。
2. 列表显示名称、邮箱、电话、币种；`both` 类型可辨认（现为「类型」列，改为名称后徽标）。
3. 搜索 `?q=`（名称、邮箱、电话、税号、地址、备注；全局搜索可带入）。
4. 新增 / 编辑字段：名称（必填）、币种（大写归一 `normCurrency`）、邮箱（格式校验）、电话、税号、地址、备注（多行）。
5. 编辑时保留原类型，新建为 `customer`，勾选“同时是供应商”则为 `both`（OQ-41，2026-12-26 改写）。
6. 停用（`deleteParty`，软停用，需确认），文案「停用」（OQ-45 已决）。
7. 操作后列表刷新。
8. 客户与供应商共用同一实现。
9. 旧路由 `/c/:id/customers`（含 `?q=`）仍可访问（重定向）。

## 18. 禁止修改的内容

- `createParty` / `updateParty` / `deleteParty` 的 HTTP 方法与路径；现有 7 个字段（`type name email phone address tax_reg_no currency notes`）在请求体中的取值方式；`type: kind` 覆盖。新增字段只**追加**到请求体（依赖 BL-01 §2.8 上线）。
- `lib/search.ts`、`lib/currencies.ts`、`lib/partyLabel.ts` 的逻辑（`（客户+供应商）` 字面量已由 `party.bothMark` 取代，保持）。
- 现有 i18n key 的译文（`party.delete`「停用」、`party.address`「地址」等）。
- 后端代码（D-1～D-3 与 BL-01 中的能力由后端任务提供，前端任务不得自行实现替代接口）。
- 不得做：硬删除客户、合并客户、批量编辑、客户分组 / 标签、价格表（均不在本期范围）。

## 19. 验收标准

1. T-DOCLIST §2（除 E-BL-180 豁免项）与 T-PARTY360 §2 全部规则通过。
2. 对相同输入，create / update / delete 请求中现有 7 个字段与改造前逐字段相同；新增字段为空时分别提交 `null`。
3. 新建时币种默认 = 账套本位币；输入 `usd` 显示 `USD`。
4. 邮箱格式错误、账期 400、信用额度 -1：保存被阻止，对应字段下显示错误，焦点到第一个错误字段；表单其余字段位置不变。
5. 备注、两个地址内 `Enter` 换行；`Ctrl+Enter` / `Ctrl+S` 保存。
6. 从列表第 300 行打开客户，按 `Alt+←` 返回：筛选、排序、滚动、Current 行恢复。
7. 「交易」Tab 默认按日期升序并滚动到最后一行；余额列 = 逐行累计借 − 贷，最后一行余额 = KPI 余额（单一币种且日期范围为全部时）。
8. 点 KPI「已逾期」→ 「未结单据」Tab 只显示逾期发票，URL 为 `?tab=open&overdue=1`。
9. 停用后：标题有徽标、「新建」「登记收款」Disabled 且 Tooltip 说明原因；客户从 A 的「全部」中消失、出现在「已停用」中。
10. 脏状态下切换 Tab 弹出放弃确认；取消后仍在「资料」Tab 且输入保留。
11. 1366×768 下 A、B 均无页面级滚动条（「资料」Tab 的 Body 内部滚动除外）。
12. 与 P-AP-VENDOR 截图叠加：除替换表内容外完全重合。
13. `PartiesPage.tsx` 已删除；`/c/:id/customers?q=x` 重定向到 `/c/:id/ar/customers?q=x`。

## 20. 实际实现（v0.43）

本页已实现，与 P-AP-VENDOR 共用一套组件。**与上文不一致处以本节为准。**

源文件：`pages/PartyListPage.tsx`、`pages/PartyNewPage.tsx`、`pages/PartyPage.tsx`；`components/party/` 下的 `PartyForm`、`PartyActivity`、`PartyOpen`、`Amounts`；`lib/parties.ts`、`lib/partyActivity.ts`。`PartiesPage.tsx` 已删除。

| 项目 | 设计 | 实现 | 原因 |
|---|---|---|---|
| 路由 | `/ar/customers…`、`/ap/vendors…` | 保留 `/customers…`、`/vendors…`；`/customers?new=party` 转到 `/customers/new` | 现有链接与收藏不失效；全站改路由应一次完成 |
| 「交易」Tab 排序 | 日期升序，滚动到最后一行（DD-BL-180） | 日期降序，最新在最上面，每行仍显示当时的余额 | 不用滚动就能看到最近的交易；第一行余额 = 余额卡 |
| 外币余额 | 只按往来单位币种 | 其他币种的余额和逾期另起一行显示；列表合计、「有余额」「有逾期」「币种」筛选都包括它们 | 否则本币客户的美元发票会显示为余额 0 |
| 只看逾期 | `?tab=open&overdue=1` | `?tab=open&late=1` | — |
| 信用额度 | 显示在 360 | 另外在开票时提醒超额，不阻止过账 | — |
| 默认科目、税码 | 保存在资料里 | 新单据的空白行自动带出；供应商页只列费用和资产科目，客户页只列收入科目 | — |
| 交易条数 | — | 每种单据最多读最近 500 张；还有更早的时不显示逐行余额，并给出完整列表的链接 | 缺少更早的单据时，逐行余额会是错的 |

对账单已在 v0.44 完成（[P-AR-STATEMENT §20](P-AR-STATEMENT.md)），客户页右上角有入口。

### 打印与导出（v0.45）

名单页标题右侧，以及「交易」「未结」两个 Tab 的工具栏右侧，都有打印和导出（Excel、PDF、CSV）按钮，与报表共用 `ReportActions`。供应商页相同。表格内容由 `lib/partyExport.ts` 生成。

| 项目 | 规则 |
|---|---|
| 范围 | 当前筛选、搜索和排序下的**全部**记录，不只是已加载的行。名单每次导出都重新读取；「交易」超过每类 500 笔时，导出会把更早的也读完，因此总有余额列。未采用 UI-TPL-DOCLIST-010 的 5,000 条上限：会计用的文件不应缺行 |
| 名单 | 每个往来单位、每个币种一行，末尾按币种合计。Excel / CSV 比屏幕多：账单地址、送货地址、税号、备注，客户另有信用额度（只写在自己币种那一行） |
| 交易 | 列同屏幕，另加币种；Excel / CSV 把参考号与备注分成两列。作废单据保留一行但**不写金额**，这样整列可以直接求和；末尾按币种合计。按类型筛选或搜索时没有余额列 |
| 未结 | 另有逾期天数；未核销的收付款和贷项为负数 |
| CSV | 以 `=`、`@` 等开头、会被 Excel 当成公式的文字前面加 `'`；电话号码（`+1 416…`）不变。对所有 CSV 导出有效 |
| 权限 | 能看到页面的人都可以导出，包括只读成员 |

没有做：「报价与订单」Tab、「催收记录」Tab、`Alt+N`。这些依赖 BL-3、BL-4，或需要另行安排。

## 本页登记

| 编号 | 类型 | 内容 |
|---|---|---|
| DD-BL-180 | 决策 | 360「交易」Tab 默认按日期**升序**并在加载后滚动到最后一行（Current = 最新交易），以便显示滚动余额；这是 T-DOCLIST 默认 `-date` 的页面级覆盖 |
| DD-BL-181 | 决策 | 往来单位的账单地址（现有 `address`）与送货地址改为 C-INPUT 多行（`rows=3`，≤ 300）；扩展 DD-050 的多行字段清单。现有 `address` 为单行 `<input>`，旧数据无换行，显示不受影响 |
| DD-BL-182 | 决策 | 客户 / 供应商列表取消「类型」列，`both` 类型以名称后徽标表达 |
| E-BL-180 | 例外 | 偏离 UI-TPL-DOCLIST-002（Toolbar 固定含日期范围与往来单位）与 -005（默认 `-date`）：往来单位列表没有日期范围与往来单位筛选，默认按名称升序 |
| OQ-BL-180 | 已解决（2026-12-20，后端 D-1～D-3 已上线，D-2 路径为 `/ar/customers`，见 BL-01 §4.4） | 后端需补 D-1（单条查询含停用）、D-2（列表筛选分页 + 停用记录）、D-3（启用接口）。本期处理：D-3 未上线前「启用」不渲染；D-2 未上线前「已停用」状态条项不渲染，其余状态在前端用 `with=balance` 的结果过滤 |
| OQ-BL-181 | 待确认 | 客户已有单据后修改「币种」是否允许？本期处理：前端不限制，后端拒绝时按 UI-FB-002 显示（与 OQ-40 同理） |
