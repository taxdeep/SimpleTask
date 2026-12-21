# BL-00 · 业务线总纲（销售与应收 / 采购与应付）

> 本文是「业务线」设计的**唯一权威来源**：单据类型、状态机、路由、导航、单据转换、编号、阶段划分都以本文为准。
> 必读顺序：本文 → [BL-01-Backend-Requirements.md](BL-01-Backend-Requirements.md)（后端缺口）→ 新模板 [T-DOCLIST](../templates/T-DOCLIST.md)、[T-DOC](../templates/T-DOC.md)、[T-HUB](../templates/T-HUB.md)、[T-PARTY360](../templates/T-PARTY360.md)、[T-AGING](../templates/T-AGING.md) → 各页面文档 → [BL-02-Tasks.md](BL-02-Tasks.md)。
> 本文之外的全局规范（00～13）继续有效；冲突时按 [AI-IMPLEMENTATION-RULES.md](../AI-IMPLEMENTATION-RULES.md) 的冲突规则处理，本文的规则属于「模块级规范」，优先级高于模板、低于全局 MUST。

## 1. 为什么要改

现有「应收 AR」「应付 AP」各是一个页面：上半部分录入发票（账单），右侧录入收款（付款），下方两张只读列表。问题：

| # | 问题 | 后果 |
|---|---|---|
| BL-A1 | 没有单据详情：过账后的发票无法打开查看明细、核销记录、会计分录 | 客户来电询问某张发票时无从查询 |
| BL-A2 | 没有更正手段：开错的发票只能靠手工凭证冲回 | 应收子账与总账脱节风险 |
| BL-A3 | 没有上游环节：报价、订单不在系统内 | 销售过程不可追溯，开票靠手工抄录 |
| BL-A4 | 没有下游环节：对账单、账龄、催收 | 收款管理无工具 |
| BL-A5 | 客户与应收分属两个导航分组，客户页只是一张资料表 | 看不到客户的余额、逾期、往来历史 |
| BL-A6 | 单号手工输入（`INV-001`），无自动编号 | 重号、跳号 |
| BL-A7 | 客户没有账期，到期日全靠手填 | 逾期统计不可靠 |
| BL-A8 | 收款固定记入科目 `1000`（后端 `DefaultCashAccount`），无法选择存入的银行账户 | 多银行账户的账套无法正确记账 |

业务线把每条线拆成「工作台 + 往来单位 360 + 每种单据各自的列表 / 录入 / 详情 + 报告」，单据之间可转换、可追溯。

## 2. 范围

### 2.1 销售与应收（AR）

```
                      ┌─────────────────── 工作台 P-AR-HUB ───────────────────┐
                      │  KPI · 流程图（每个节点显示待办数）· 待办清单            │
                      └───────────────────────────────────────────────────────┘
  报价单 ──转换──▶ 销售订单 ──转换（可部分）──▶ 发票 ──────▶ 收款
 P-AR-QUOTE        P-AR-ORDER                 P-AR-INVOICE   P-AR-RECEIPT
     │                                           │  ▲            │
     └──────────────转换（跳过订单）──────────────┘  │核销        │核销 / 未用余额
                                                 ▼  │            ▼
                                             贷项通知单 ◀──── 客户预收（未核销收款）
                                             P-AR-CREDIT
  客户 360 P-AR-CUSTOMER · 对账单 P-AR-STATEMENT · 账龄与催收 P-AR-AGING · 应收设置 P-AR-SETTINGS
```

### 2.2 采购与应付（AP，镜像结构）

```
  采购订单 ──转换（可部分）──▶ 账单 ──────▶ 付款（单笔 P-AP-PAYMENT / 批量 P-AP-PAYBILLS）
  P-AP-ORDER                P-AP-BILL  ▲核销
                               │       │
                               ▼       │
                          供应商贷项通知 P-AP-CREDIT
  工作台 P-AP-HUB · 供应商 360 P-AP-VENDOR · 账龄与付款计划 P-AP-AGING · 应付设置 P-AP-SETTINGS
```

### 2.3 镜像对照（UI-BL-001，MUST）

两条线的页面一一对应，**同一模板、同一布局、同一快捷键**；差异只有下表列出的这些（MUST NOT 出现表外差异）。

| AR 页面 | AP 页面 | 模板 | 差异 |
|---|---|---|---|
| P-AR-HUB 工作台 | P-AP-HUB 工作台 | T-HUB | AP 流程图没有「报价」节点；AP 待办清单为「本周应付」「逾期账单」「未完成采购订单」「未核销付款与贷项」 |
| P-AR-CUSTOMER 客户 | P-AP-VENDOR 供应商 | T-DOCLIST + T-PARTY360 | AP 无「信用额度」；AP 多「默认费用科目」 |
| P-AR-QUOTE 报价单 | —（DD-BL-05） | T-DOCLIST + T-DOC | AP 不设询价单 |
| P-AR-ORDER 销售订单 | P-AP-ORDER 采购订单 | T-DOCLIST + T-DOC | 无 |
| P-AR-INVOICE 发票 | P-AP-BILL 账单 | T-DOCLIST + T-DOC | 账单的「供应商发票号」（`vendor_ref`）**占据参考号的位置**（账单不另设参考号，DD-BL-144），列表该列标题随之不同；AP 无打印版式 |
| P-AR-RECEIPT 收款 | P-AP-PAYMENT 付款 | T-DOCLIST + T-DOC（核销变体 §T-DOC 8） | 「存入账户」↔「付款账户」 |
| — | P-AP-PAYBILLS 批量付款 | T-DOC（批量变体 §T-DOC 9） | AR 不设批量收款（DD-BL-06） |
| P-AR-CREDIT 贷项通知单 | P-AP-CREDIT 供应商贷项通知 | T-DOCLIST + T-DOC | 无 |
| P-AR-STATEMENT 对账单 | —（DD-BL-07） | T-AGING（对账单变体） | AP 不出对账单 |
| P-AR-AGING 账龄与催收 | P-AP-AGING 账龄与付款计划 | T-AGING | AP 的「催收记录」换成「付款计划」视图（按到期周汇总） |
| P-AR-SETTINGS 应收设置 | P-AP-SETTINGS 应付设置 | T-SETTINGS | 字段不同（见各页） |

## 3. 导航（UI-BL-010～016）

本节取代 [03-Layout-System.md](../03-Layout-System.md) §2 导航表中「应收 AR / 应付 AP / 客户 / 供应商」四项（03 已改为引用本节）。

| 编号 | 级别 | 规则 | 验收 |
|---|---|---|---|
| UI-BL-010 | MUST | Rail 在「首页」之后、`nav.group.daily` 之前插入两个**可折叠分组**：`nav.group.ar`（新增 key：销售与应收 / Sales & Receivables，图标 `FileText`）与 `nav.group.ap`（新增 key：采购与应付 / Purchases & Payables，图标 `Receipt`）。`nav.group.daily` 中去掉「应收 AR」「应付 AP」两项；`nav.group.master` 中去掉「客户」「供应商」两项（它们进入业务线分组）。 | 分组顺序：首页 → 销售与应收 → 采购与应付 → 日常 → 资料 → 报表与期间 → 设置 |
| UI-BL-011 | MUST | 可折叠分组的标题行：高 `--rail-item-h`，图标 + 文字 + 右侧 `ChevronDown`（展开）/ `ChevronRight`（折叠）12px；点击标题行或在其上按 `Enter` / `Space` 切换展开；`→` 展开、`←` 折叠。标题行本身**也是链接**：点击文字区域跳转工作台并展开；点击 Chevron 只切换展开。 | 键盘可完成展开、折叠、进入 |
| UI-BL-012 | MUST | 子项：高 `--rail-item-h`，**无图标**，文字左缘与父项文字左缘对齐（左内边距 = `--space-3` + 16px 图标 + `--space-2`），其余样式同 UI-LAYOUT-011/012。当前子项高亮时，父标题行文字用 `--color-rail-active-text` 但不加背景与指示条。 | 同一时刻只有一个高亮背景 |
| UI-BL-013 | MUST | 展开状态：当前路由所在分组**始终展开**（不可折叠，Chevron 隐藏）；其余分组的展开状态存 `localStorage['citus.ui.rail.groups']`（JSON：`{ "ar": true, "ap": false }`），默认全部折叠。 | 进入 `/c/x/ap/bills` 时 AP 组展开、AR 组保持上次状态 |
| UI-BL-014 | MUST | Rail 折叠态（48px）：分组只显示图标；hover 或聚焦后 `→` 在右侧弹出 C-MENU（标题 = 分组名，项 = 子项），`Esc` 关闭并回到图标。 | 1024 宽下能从折叠 Rail 进入任一子页面 |
| UI-BL-015 | MUST | 子项清单（顺序即显示顺序；文案为新增 key，见各页面文档 §2）：AR：工作台、客户、报价单、销售订单、发票、收款、贷项通知、对账单、账龄与催收、应收设置。AP：工作台、供应商、采购订单、账单、付款、批量付款、供应商贷项、账龄与付款计划、应付设置。 | — |
| UI-BL-017 | MUST | 分阶段渲染：前端常量 `BL_STAGE`（1～4，`web/src/pages/bl/stage.ts`）决定哪些子项、流程节点、待办区块、按钮出现；子项所属阶段见 §11（如「应收设置」BL-2 起、「报价单」BL-3 起）。未到阶段的子项不渲染、路由返回 404 页（不显示「即将推出」）。不做运行时接口探测（DD-BL-101）。 | `BL_STAGE=1` 时 AR 分组只有工作台、客户、发票、收款 |
| UI-BL-018 | MUST | 分组与子项文案（唯一来源；客户、供应商沿用现有 key，其余为新增）见下表。 | — |
| UI-BL-016 | MUST | `Ctrl+K` 全局搜索的「跳转到页面」结果包含全部子项；单据搜索结果直接打开单据详情路由（§4）。 | — |

| 分组 / 子项 | key | 中文 | English | 阶段 |
|---|---|---|---|---|
| AR 分组 | `nav.group.ar` | 销售与应收 | Sales & Receivables | BL-1 |
| 工作台 | `nav.ar.hub` | 工作台 | Overview | BL-1 |
| 客户 | `nav.customers`（现有） | 客户 | Customers | BL-1 |
| 报价单 | `nav.ar.quotes` | 报价单 | Quotes | BL-3 |
| 销售订单 | `nav.ar.orders` | 销售订单 | Sales orders | BL-3 |
| 发票 | `nav.ar.invoices` | 发票 | Invoices | BL-1 |
| 收款 | `nav.ar.receipts` | 收款 | Receipts | BL-1 |
| 贷项通知 | `nav.ar.credits` | 贷项通知 | Credit notes | BL-2 |
| 对账单 | `nav.ar.statements` | 对账单 | Statements | BL-4 |
| 账龄与催收 | `nav.ar.aging` | 账龄与催收 | Aging & collections | BL-4 |
| 应收设置 | `nav.ar.settings` | 应收设置 | Receivables settings | BL-2 |
| AP 分组 | `nav.group.ap` | 采购与应付 | Purchases & Payables | BL-1 |
| 工作台 | `nav.ap.hub` | 工作台 | Overview | BL-1 |
| 供应商 | `nav.vendors`（现有） | 供应商 | Vendors | BL-1 |
| 采购订单 | `nav.ap.orders` | 采购订单 | Purchase orders | BL-3 |
| 账单 | `nav.ap.bills` | 账单 | Bills | BL-1 |
| 付款 | `nav.ap.payments` | 付款 | Payments | BL-1 |
| 批量付款 | `nav.ap.payBills` | 批量付款 | Pay bills | BL-4 |
| 供应商贷项 | `nav.ap.credits` | 供应商贷项 | Vendor credits | BL-2 |
| 账龄与付款计划 | `nav.ap.aging` | 账龄与付款计划 | Aging & payment plan | BL-4 |
| 应付设置 | `nav.ap.settings` | 应付设置 | Payables settings | BL-2 |

## 4. 路由（UI-BL-020～027）

前缀：AR = `/c/:id/ar`，AP = `/c/:id/ap`（沿用现有前缀，不改名）。

| 页面 | 列表 | 新建 | 详情 / 编辑 | 其他 |
|---|---|---|---|---|
| P-AR-HUB | `/ar` | — | — | — |
| P-AR-CUSTOMER | `/ar/customers` | `/ar/customers/new` | `/ar/customers/:partyId`（`?tab=`） | — |
| P-AR-QUOTE | `/ar/quotes` | `/ar/quotes/new` | `/ar/quotes/:docId` | `/ar/quotes/:docId/print` |
| P-AR-ORDER | `/ar/orders` | `/ar/orders/new` | `/ar/orders/:docId` | `/ar/orders/:docId/print` |
| P-AR-INVOICE | `/ar/invoices` | `/ar/invoices/new` | `/ar/invoices/:docId` | `/ar/invoices/:docId/print` |
| P-AR-RECEIPT | `/ar/receipts` | `/ar/receipts/new` | `/ar/receipts/:docId` | — |
| P-AR-CREDIT | `/ar/credits` | `/ar/credits/new` | `/ar/credits/:docId` | `/ar/credits/:docId/print` |
| P-AR-STATEMENT | `/ar/statements` | — | — | `/ar/statements/print?…` |
| P-AR-AGING | `/ar/aging` | — | — | — |
| P-AR-SETTINGS | `/ar/settings` | — | — | — |
| P-AP-HUB | `/ap` | — | — | — |
| P-AP-VENDOR | `/ap/vendors` | `/ap/vendors/new` | `/ap/vendors/:partyId` | — |
| P-AP-ORDER | `/ap/orders` | `/ap/orders/new` | `/ap/orders/:docId` | `/ap/orders/:docId/print` |
| P-AP-BILL | `/ap/bills` | `/ap/bills/new` | `/ap/bills/:docId` | — |
| P-AP-PAYMENT | `/ap/payments` | `/ap/payments/new` | `/ap/payments/:docId` | — |
| P-AP-PAYBILLS | — | `/ap/pay-bills` | — | — |
| P-AP-CREDIT | `/ap/credits` | `/ap/credits/new` | `/ap/credits/:docId` | — |
| P-AP-AGING | `/ap/aging` | — | — | — |
| P-AP-SETTINGS | `/ap/settings` | — | — | — |

| 编号 | 级别 | 规则 |
|---|---|---|
| UI-BL-020 | MUST | 新建路由接受预填参数，**只有下列参数**：`?party=<partyId>`（预选往来单位）；`?from=<type>:<docId>`（由源单据转换，type 取 §5 的类型码：`quote` `so` `invoice` `po` `bill`；请求体的 `source_type` 用同一组类型码；P-AP-ORDER 不接受 `?from=`，收到时忽略、不报错）；`?copy=<docId>`（复制同类单据）；收付款另接受 `?doc=<docId>`（预勾选该发票 / 账单）；批量付款页另接受 `?party=` 与 `?due_to=<YYYY-MM-DD>`（预选该供应商、到期日不晚于该日的账单，由付款计划视图进入）。参数非法或引用的单据不存在 → MessageBar `error`（`bl.err.sourceNotFound`）并按无参数打开。 |
| UI-BL-021 | MUST | 列表页的筛选状态全部写入 URL（`?q=&status=&from=&to=&party=&cur=&sort=`，见 T-DOCLIST），可收藏、可回退。 |
| UI-BL-022 | MUST | 旧路由重定向（`replace`）：`/ar` 无子路径且带 `?view=invoice` → `/ar/invoices/new`；`?view=receipt` → `/ar/receipts/new`；`?view=docs` → `/ar/invoices`；`/ar?q=<词>`（无 `view`，全局搜索旧链接）→ `/ar/invoices?q=<词>`；`/customers` → `/ar/customers`；`/vendors` → `/ap/vendors`；AP 同理（`bill` → `/ap/bills/new`，`payment` → `/ap/payments/new`，`docs` → `/ap/bills`）。`/ar` 不带 `view` 时为工作台。 |
| UI-BL-023 | MUST | 详情路由 `:docId` 为后端 UUID；页面标题显示单号，URL 不显示单号。 |
| UI-BL-024 | MUST | 从列表打开详情后按浏览器后退 / `Alt+←` / PageHeader 的返回链接，回到列表并**恢复**筛选、排序、滚动位置与 Current 行（列表状态存 `sessionStorage['citus.ui.list.<pageId>']`）。 |
| UI-BL-025 | MUST | 打印路由（`…/print`）渲染不带外壳的打印版式（T-DOC §10），加载完成后自动调用 `window.print()` 一次；页面内另有「打印」按钮。 |
| UI-BL-026 | MUST | 所有业务线路由都是 C-SHELL 嵌套路由的子路由（外壳只挂载一次，UI-PAGE-001）。 |
| UI-BL-027 | MUST NOT | 不得用 `?view=` Tab 承载业务线的不同单据类型（与全局 DD-030 的区别：DD-030 仅适用于业务线之外仍保留 Tab 的页面）。 |

## 5. 单据类型（唯一来源）

| 类型码 | 线 | 名称（新增 key `doc.type.<码>`） | 默认编号前缀 | 过账（生成凭证） | 可编辑 | 页面 |
|---|---|---|---|---|---|---|
| `quote` | AR | 报价单 / Quote | `QT-` | 否 | 草稿、已发送时 | P-AR-QUOTE |
| `so` | AR | 销售订单 / Sales order | `SO-` | 否 | 未开票时 | P-AR-ORDER |
| `invoice` | AR | 发票 / Invoice | `INV-` | 是 | 永不（过账即生效，OQ-01 已决：不设草稿） | P-AR-INVOICE |
| `receipt` | AR | 收款单 / Receipt | `RCPT-` | 是 | 永不；核销可增减 | P-AR-RECEIPT |
| `credit` | AR | 贷项通知单 / Credit note | `CN-` | 是 | 永不；核销可增减 | P-AR-CREDIT |
| `po` | AP | 采购订单 / Purchase order | `PO-` | 否 | 未转账单时 | P-AP-ORDER |
| `bill` | AP | 账单 / Bill | `BILL-` | 是 | 永不 | P-AP-BILL |
| `payment` | AP | 付款单 / Payment | `PAY-` | 是 | 永不；核销可增减 | P-AP-PAYMENT |
| `vcredit` | AP | 供应商贷项通知 / Vendor credit | `VC-` | 是 | 永不；核销可增减 | P-AP-CREDIT |

### 5.1 编号（UI-BL-030～033）

| 编号 | 级别 | 规则 |
|---|---|---|
| UI-BL-030 | MUST | 新建单据时单号字段预填后端给出的下一个编号（BL-01 `GET …/next-number?type=`），字段可编辑。预填请求失败 → 字段留空、不报错（单号仍可手填）。 |
| UI-BL-031 | MUST | 单号唯一性由后端裁决；冲突时后端返回现有的唯一约束错误 → 单号字段 Invalid，文案 `bl.err.numberTaken`（「单号已被使用」），焦点回到单号字段。 |
| UI-BL-032 | MUST | 过账 / 保存成功后，下一张新单的预填编号重新向后端请求（不在前端自增）。 |
| UI-BL-033 | MUST | 前缀、位数、下一个号在 P-AR-SETTINGS / P-AP-SETTINGS 维护。 |

## 6. 状态机（唯一来源）

状态值为后端字段值；徽标色调与文案在 [09-Accounting-Display.md](../09-Accounting-Display.md) UI-ACC-040 的「业务线」部分（09 已引用本节）。

### 6.1 报价单 `quote`

```
  draft 草稿 ──发送──▶ sent 已发送 ──接受──▶ accepted 已接受 ──转换──▶ converted 已转换
     │                   │  └──拒绝──▶ declined 已拒绝
     └──────接受─────────┘
  派生：有效期至 < 今天 且状态 ∈ {draft, sent} → 额外显示「已过期」徽标（warning）；状态值不变。
```

| 状态 | 允许的动作 |
|---|---|
| `draft` | 编辑、保存、标记为已发送、标记为已接受、删除、复制、打印 |
| `sent` | 编辑、保存、标记为已接受、标记为已拒绝、复制、打印 |
| `accepted` | 转为销售订单、转为发票、标记为已拒绝、复制、打印 |
| `declined` | 重新打开（→ `draft`）、复制、打印 |
| `converted` | 复制、打印；详情显示目标单据链接 |

「标记为已发送」只改状态（本期不发邮件，OQ-BL-03）。删除只允许 `draft`（物理删除，需确认）。

### 6.2 销售订单 `so` / 采购订单 `po`

```
  open 未完成 ──部分转换──▶ partial 部分开票 ──全部转换──▶ closed 已完成
     │                         │
     ├──取消（未有任何转换）──▶ cancelled 已取消
     └─────────手动关闭────────┴──▶ closed 已完成（剩余数量不再开票）
```

| 状态 | 允许的动作 |
|---|---|
| `open` | 编辑、保存、转为发票（账单）、取消订单、复制、打印 |
| `partial` | 转为发票（账单）（默认带出剩余数量）、手动关闭、复制、打印；**不可编辑**（已有开票的行不能改） |
| `closed` | 复制、打印 |
| `cancelled` | 复制、打印 |

AP 的采购订单文案：「部分开票」→「部分收票」（`po.status.partial`），「转为发票」→「转为账单」。

### 6.3 发票 `invoice` / 账单 `bill`

```
  posted 未结清 ──核销（收款 / 贷项）──▶ partial 部分结清 ──▶ paid 已结清
     │
     └──作废（仅无任何核销、所在期间开放）──▶ void 已作废
  派生：到期日 < 今天 且余额 > 0 → 额外显示「已逾期 N 天」徽标（danger）。
```

| 状态 | 允许的动作 |
|---|---|
| `posted` | 登记收款（付款）、开具贷项通知、作废、复制、打印、查看会计分录 |
| `partial` | 登记收款、开具贷项通知、复制、打印、查看会计分录 |
| `paid` | 开具贷项通知（形成客户贷项余额）、复制、打印、查看会计分录 |
| `void` | 复制、打印（版式加「已作废」水印）、查看会计分录 |

作废的会计处理：后端以原单据日期生成**冲销分录**（BL-01 §3）；作废前提由后端校验（无核销、期间开放），前端只在明显不满足时 Disabled 并给出原因（有核销 → `bl.void.hasAlloc`）。已有核销或期间已锁定的更正一律走贷项通知单。

### 6.4 收款单 `receipt` / 付款单 `payment`

```
  posted ──（核销程度为派生）── 未核销 / 部分核销 / 已核销
     └──作废（须先撤销全部核销）──▶ void 已作废
```

核销程度判定沿用现有 `AllocStatusBadge`（UI-ACC-040）。作废生成冲销分录（BL-01 §3）。

### 6.5 贷项通知单 `credit` / 供应商贷项 `vcredit`

```
  posted ──（使用程度为派生）── 未使用 / 部分使用 / 已使用
     └──作废（须先撤销全部核销）──▶ void 已作废
```

贷项通知单的「核销」与收款单相同：把贷项金额分配到发票上（后端复用 settle 机制，BL-01 §2.6）。由某张发票开出的贷项通知单，过账时**自动核销到该发票**，核销额 = min(贷项总额, 该发票余额)。

## 7. 单据转换（UI-BL-040～048）

| 来源 → 目标 | 入口 | 预填 | 来源状态变化（后端完成） |
|---|---|---|---|
| 报价 → 销售订单 | 报价详情「转为订单」 | 往来单位、币种、全部行、备注；日期 = 今天 | `accepted` → `converted` |
| 报价 → 发票 | 报价详情「转为发票」 | 同上；到期日按客户账期计算 | `accepted` → `converted` |
| 销售订单 → 发票 | 订单详情「转为发票」 | 往来单位、币种、**未开票的行**，每行「本次开票数量」默认 = 剩余数量 | 按已开票数量 → `partial` / `closed` |
| 采购订单 → 账单 | 同上（AP） | 同上 | 同上 |
| 发票 → 贷项通知单 | 发票详情「开具贷项通知」 | 往来单位、币种、全部行（可改数量 / 删行）；关联原发票 | 原发票余额按自动核销减少 |
| 账单 → 供应商贷项 | 同上（AP） | 同上 | 同上 |
| 发票 → 收款 | 发票详情「登记收款」 | 客户、币种；核销表中预勾选该发票，本次收款 = 余额 | — |
| 账单 → 付款 | 同上（AP） | 同上 | — |
| 任意 → 同类新单 | 详情「复制」 | 往来单位、币种、全部行；单号、日期重新取 | — |

| 编号 | 级别 | 规则 |
|---|---|---|
| UI-BL-040 | MUST | 转换打开的是**目标类型的新建页**（URL `…/new?from=<type>:<docId>`），用户可修改后再保存 / 过账；转换本身不产生任何数据，直到目标单据保存 / 过账成功。 |
| UI-BL-041 | MUST | 新建页由转换打开时，单据头上方显示「来源」行：`bl.source` + 来源类型名 + 单号（链接，新标签页之外的普通导航，离开前走脏检查）。 |
| UI-BL-042 | MUST | 订单转发票时，明细表增加只读列「订单数量」「已开票」，可编辑列「本次开票数量」（替代「数量」列）；「本次开票数量」> 剩余数量 → 单元格错误 `bl.err.qtyExceeds`；= 0 的行在提交时忽略。 |
| UI-BL-043 | MUST | 目标单据提交时请求体携带 `source_type` + `source_id`（订单转换还携带每行的 `source_line_id`），由后端更新来源状态（BL-01 §2.3）。前端 MUST NOT 另发请求改来源状态。 |
| UI-BL-044 | MUST | 转换按钮按来源状态决定是否**渲染**（§6 表，UI-TPL-DOC-032：状态不允许 → 不渲染）；状态允许但存在临时条件（如提交中、数据加载中）→ Disabled + Tooltip 原因。 |
| UI-BL-045 | MUST | 转换中途离开（目标单据未保存）不影响来源单据。 |
| UI-BL-046 | MUST | 单据详情的「相关单据」面板（T-DOC §6）列出整条链：来源（向上）与派生单据（向下）、核销对象，每项可点击打开。 |
| UI-BL-047 | MUST | 币种不同的单据之间不能核销、不能转换后改币种：由转换打开的新建页中「币种」字段 Read-only。 |
| UI-BL-048 | MUST | 由已停用的往来单位发起的转换 / 复制：往来单位字段清空并提示 `bl.err.partyInactive`。 |

## 8. 往来单位扩展字段

业务线需要的客户 / 供应商字段（后端新增，BL-01 §2.8）。现有字段（`name` `email` `phone` `address` `tax_reg_no` `currency` `notes` `is_active`）保持不变。

| 字段 | AR | AP | 类型 | 用途 |
|---|---|---|---|---|
| `contact_name` 联系人 | ✓ | ✓ | 文本 ≤ 80 | 单据打印、列表 |
| `payment_terms_days` 账期（天） | ✓ | ✓ | 整数 0～365，空 = 使用应收 / 应付设置的默认账期 | 到期日 = 单据日期 + 账期 |
| `credit_limit` 信用额度 | ✓ | — | 金额（往来单位币种），空 = 不限 | 录入发票 / 订单时超额提示（不阻止，UI-BL-052） |
| `shipping_address` 送货地址 | ✓ | — | 多行 ≤ 300 | 报价、订单、发票打印 |
| `default_account` 默认收入 / 费用科目 | ✓ | ✓ | 科目代码 | 新单据第一行的科目默认值 |
| `default_tax_code` 默认税码 | ✓ | ✓ | 税码 ID | 新行的税码默认值 |

## 9. 跨页通用规则（UI-BL-050～058）

| 编号 | 级别 | 规则 |
|---|---|---|
| UI-BL-050 | MUST | 选定往来单位后：币种默认 = 往来单位币种（为空则账套本位币）；到期日 = 单据日期 + 账期（日期或往来单位变化时重算，**除非**用户手动改过到期日：此后不再自动重算，直到往来单位再次变化）；新行科目 / 税码默认取往来单位默认值，其次取设置页默认值。 |
| UI-BL-051 | MUST | 录入页右侧「往来单位摘要」（T-DOC §6）在选定往来单位后加载并显示：余额、逾期金额、未核销金额（预收 / 预付）、信用额度与可用额度（AR）、最近 5 张未结单据。 |
| UI-BL-052 | MUST | AR 信用额度：发票 / 订单的（往来单位现有余额 + 本单总计）> 信用额度 → MessageBar `warning`（`bl.credit.over`，带超出金额），**不阻止**提交。 |
| UI-BL-053 | MUST | 所有业务线单据的金额显示、负数、币种规则遵守 09；列表的合计只在当前筛选结果为单一币种时显示，多币种时按币种分行（T-DOCLIST §5）。 |
| UI-BL-054 | MUST | 税额：非过账单据（报价、订单）与过账前的发票 / 账单，税额与含税总计通过后端税额预览接口（BL-01 §2.7）计算并显示；预览请求在明细或税码变化后 400ms 防抖发送；预览失败时税额显示 `—` 并在 C-TOTALS 下方显示 `bl.tax.previewFail`。**前端 MUST NOT 自行计算税额**（取代 OQ-12 的「过账前显示 —」）。 |
| UI-BL-055 | MUST | 「已逾期」「即将到期（7 天内）」的判断以浏览器本地日期为「今天」；账龄报告以用户选定的截止日为准。 |
| UI-BL-056 | MUST | 每个详情页的 PageHeader 左侧标题前有返回链接（`ArrowLeft` + 列表名），快捷键 `Alt+←`（浏览器默认行为，无需额外实现）。 |
| UI-BL-057 | MUST | 权限：读写区分沿用后端（OQ-15 已决：前端不按角色隐藏）；后端 403 按 UI-FB-002 显示。 |
| UI-BL-058 | MUST | 所有新增文案使用新 key；不得修改现有 key 的译文（AI-RULE 全局约束）。新 key 的命名：页面专属 `<page>.*`（如 `quote.*` `so.*` `credit.*` `aging.*` `stmt.*`），业务线通用 `bl.*`，其译文的唯一来源是 [BL-03-Common-Keys.md](BL-03-Common-Keys.md)。 |

## 10. 业务线专用快捷键（在 06 的基础上新增）

| 键 | 作用域 | 动作 |
|---|---|---|
| `Alt+N` | 列表页 / 工作台 / 360 | 列表页：新建该类单据；工作台、360：打开「新建」菜单（C-MENU，项 = 该线全部可新建的单据类型，每项带首字母加速键） |
| `Alt+C` | 单据详情 | 打开「转换」菜单（无可用转换时无效） |
| `Ctrl+P` | 单据详情 / 对账单 / 账龄 | 打印（打开本系统的打印版式路由，再由该页调用浏览器打印；语义与浏览器打印相同。属 UI-KEY-003 的登记例外 E-BL-06） |
| `F2` | 单据详情（报价、订单可编辑状态；焦点不在输入框） | 进入编辑（`Alt+E` 被浏览器占用，UI-KEY-003） |
| `Alt+G` | 单据详情（过账类单据） | 打开「会计分录」抽屉 |
| `Alt+R` | 发票 / 账单详情 | 登记收款 / 付款（页面专属；与 P-RECON 的 `Alt+R` 不在同一页面，不冲突） |
| `[` / `]` | 单据详情（焦点不在输入框） | 上一张 / 下一张（按来源列表的当前排序；无来源列表时无效） |
| `Ctrl+.` | 单据页（视口 < 1440） | 开关右侧栏（UI-TPL-DOC-024） |
| `Alt+↑` / `Alt+↓` | 对账单 | 上一位 / 下一位客户 |

以上快捷键同时登记在 [06-Keyboard-Interaction.md](../06-Keyboard-Interaction.md) 的页面专属快捷键总表。

## 11. 阶段划分

| 阶段 | 内容 | 后端依赖（BL-01） |
|---|---|---|
| BL-1 基础 | 导航重组、旧路由重定向；发票 / 账单列表 + 新建 + 详情；收付款列表 + 新建（核销表一体化）+ 详情；往来单位列表 + 360（交易、资料两个 Tab）；自动编号；账期 | §2.1 列表筛选分页、§2.2 详情、§2.4 编号、§2.8 往来单位扩展、§2.9 收付款账户 |
| BL-2 更正与输出 | 贷项通知单、作废、会计分录抽屉、打印版式、应收 / 应付设置 | §2.5 作废、§2.6 贷项、§2.10 分录、§2.11 设置 |
| BL-3 上游 | 报价单、销售订单、采购订单、转换、税额预览 | §2.3 报价订单与转换、§2.7 税额预览 |
| BL-4 下游 | 账龄、对账单、催收记录、付款计划、批量付款、工作台完整版 | §2.12 账龄、§2.13 对账单、§2.14 催收、§2.15 工作台汇总 |

每个阶段结束时系统可独立使用：阶段 BL-1 完成后旧的单页 AR / AP 即可下线（路由重定向生效）。工作台在 BL-1 只显示 KPI（由列表接口汇总）与流程图中已上线的节点，未上线节点不渲染（不显示「即将推出」）。

## 12. 本节决策（DD-BL）

| 编号 | 决策 | 理由 |
|---|---|---|
| DD-BL-01 | 业务线取代单页 AR / AP；客户、供应商并入各自业务线 | 以往来单位和单据为中心组织应收应付工作 |
| DD-BL-02 | 收付款录入改为「单据头 + 待核销单据表」一体化（T-DOC §8），T-ALLOC 不再用于 AR / AP | 后端 `RecordReceipt` 已支持 `Allocations`，一次过账即可完成核销；与 Sage 50 / QuickBooks 收款窗口一致 |
| DD-BL-03 | 过账类单据不可编辑；更正 = 作废（无核销且期间开放）或贷项通知单 | 会计上过账即生效；与 OQ-01（不设草稿）一致 |
| DD-BL-04 | 往来单位页由 T-MASTER（列表 + 停靠面板）改为 T-DOCLIST + T-PARTY360 | 需要展示余额、往来历史、催收，停靠面板容纳不下 |
| DD-BL-05 | AP 不设询价单 | 小型企业采购很少走正式询价；需要时可先建采购订单 |
| DD-BL-06 | AR 不设批量收款，AP 设批量付款 | 收款由客户逐笔到账，付款由本公司集中安排 |
| DD-BL-07 | AP 不出对账单 | 对账单由供应商发出；核对供应商对账单的功能列入 OQ-BL-06 |
| DD-BL-08 | 打印用浏览器打印 + 专用打印版式路由，不生成服务器端 PDF | 无需新依赖；用户可「打印为 PDF」 |
| DD-BL-09 | 税额由后端预览接口计算 | 税务规则只在后端实现一处，避免前后端不一致 |

以上决策同时登记在 [14-Design-Decisions.md](../14-Design-Decisions.md) §1.6。

## 13. 本节待确认事项（OQ-BL）

| 编号 | 问题 | 本期处理 |
|---|---|---|
| OQ-BL-01 | 外币发票收款时汇率与开票时不同，汇兑损益如何记账？ | 由后端（工作区中的 FX 模块）决定；前端在收款详情的会计分录抽屉中如实显示后端返回的分录，不另行展示 |
| OQ-BL-02 | 是否需要商品 / 服务（Item）主数据，使单据行选择商品而非科目？ | 不实现；单据行仍选科目。T-DOC 明细预留 `item` 列位置（不渲染） |
| OQ-BL-03 | 是否需要从系统直接发送邮件（报价、发票、对账单）？ | 不实现；「标记为已发送」只改状态 |
| OQ-BL-04 | 报价 / 订单是否需要折扣列、运费行？ | 不实现；需要时用单独一行表示 |
| OQ-BL-05 | 客户预收款（无发票时的收款）是否需要独立的「预收款单」类型？ | 不设；未核销的收款即预收，在 360 与账龄中以「未核销」显示 |
| OQ-BL-06 | 是否需要核对供应商对账单的功能？ | 不实现 |
| OQ-BL-07 | 未核销的收款 / 贷项是否需要「退款」功能（把余额退给客户）？ | 不实现；需要时用银行交易 + 手工核销处理（后端无对应机制） |
