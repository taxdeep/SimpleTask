# BL-01 · 业务线的后端需求

> 本文列出业务线界面依赖、而后端**目前没有**的能力，给出建议的接口契约，供后端设计确认。
> 性质：**需求说明，不是 UI 规范**。接口路径、字段名在后端实现时可调整；调整后 MUST 同步更新本文与引用它的页面文档（以后端最终实现为准）。
> 前端任务 MUST NOT 在对应后端能力上线前开工（BL-02 每个任务都列出了后端前置依赖）。

## 1. 现有能力（2026-12 代码核对）

| 能力 | 接口 | 说明 |
|---|---|---|
| 过账发票 | `POST /api/c/{cid}/ar/invoices` | 体：`invoice_no` `contact_id` `currency` `issue_date` `due_date` `idempotency_key` `lines[]{account_code,description,qty,unit_price,tax_code_id}` |
| 发票列表 | `GET /api/c/{cid}/ar/invoices` | 返回 `id invoice_no contact_id contact_name currency issue_date due_date status total amount_paid balance`；**无筛选、无分页、无明细** |
| 收款 | `POST /api/c/{cid}/ar/receipts` | 体含 `allocations[]{doc_id,amount}`（或 `invoice_id`）；借方**固定科目 `1000`**（`DefaultCashAccount`） |
| 收款列表 | `GET /api/c/{cid}/ar/receipts` | 返回 `… amount allocated unallocated status` |
| 核销 | `GET …/ar/allocations?payment_id=|doc_id=`、`POST …/ar/receipts/{id}/allocations`、`DELETE …/ar/allocations/{aid}` | settle 包，AR / AP 共用 |
| AP | 同上，路径 `bills` `payments` | 结构对称 |
| 往来单位 | `core/parties` | 字段：`type name email phone address tax_reg_no currency notes is_active` |
| 税码 | `listTaxCodes`（只读） | 税额只在过账时由后端计算 |

数据库已有但未使用：`ar.invoices.status` 注释含 `draft|posted|void|paid`。

## 2. 需要新增的能力

记号：`{L}` = `ar` 或 `ap`；往来单位字段名沿用各线现有命名（AR `contact_id`，AP `vendor_id`），下文统一写作 `contact_id` 时，AP 接口一律读作 `vendor_id`（OQ-BL-163）；`{doc}` = 该线的单据集合路径（`invoices` `receipts` `credits` `quotes` `orders` / `bills` `payments` `credits` `orders`）。所有金额为十进制字符串（与现有一致）。

### 2.1 列表的筛选、排序、分页（阶段 BL-1）〔已实现，与本节的差异见 §4.1〕

`GET /api/c/{cid}/{L}/{doc}?q=&status=&from=&to=&party=&currency=&sort=&cursor=&limit=`

| 参数 | 含义 |
|---|---|
| `q` | 匹配单号、往来单位名称、备注、参考号（不区分大小写，包含匹配） |
| `status` | 逗号分隔的状态值；另接受派生值 `overdue`（发票 / 账单：到期日 < 今天且余额 > 0）、`unallocated`（收付款 / 贷项：未核销 > 0）、`allocated`（收付款 / 贷项：未核销 = 0 且非作废；OQ-BL-161） |
| `from` `to` | 单据日期闭区间 |
| `due_from` `due_to` | 到期日闭区间（工作台「7 天内到期」「本周应付」使用；OQ-BL-100） |
| `party` | 往来单位 ID |
| `currency` | 币种 |
| `sort` | `date` `-date`（默认）`number` `-number` `due` `-due` `total` `-total` `balance` `-balance` `party` `-party` |
| `cursor` `limit` | 游标分页，`limit` 默认 100、最大 500 |

响应：`{ items: [...], next_cursor: string|null, total_count: number, totals: [{ currency, total, balance }] }`。`totals` 为**整个筛选结果**（不只是当前页）按币种的合计。另返回 `status_counts: { <status>: n }`（同一筛选条件、不含 `status` 参数时各状态的条数，**包含派生状态** `overdue` / `unallocated` 的计数），用于状态筛选条上的计数。收款、付款、贷项列表的 `totals[].balance` = 未核销 / 未使用金额合计（OQ-BL-101）；`totals` 与 `status_counts` 均不计入 `void` 单据（OQ-22）。

列表项新增字段：发票 `reference`（参考号）、`memo`；账单 `vendor_ref`（供应商发票号）、`memo`；收付款 `account_code`、`reference`。**过账接口**（`POST invoices` / `POST bills`）相应接受 `reference` / `vendor_ref`、`memo`、`source_type`、`source_id`、行 `source_line_id`（均可选，旧调用不受影响）。

### 2.2 单据详情（BL-1）〔已实现，见 §4.2〕

`GET /api/c/{cid}/{L}/{doc}/{id}` → 单据头全部字段 + `lines[]`（含 `id`、`account_code`、`account_name`、`description`、`qty`、`unit_price`、`amount`、`tax_code_id`、`tax_amount`）+ `subtotal` `tax_total` `tax_breakdown[]{tax_code_id,name,amount}`（打印按税码分列）`total` `amount_paid` `balance` + `source: {type,id,number}|null` + `derived: [{type,id,number,status}]` + `gl_entry_id` + `created_at` `created_by_name` + `version`。

### 2.3 报价单、销售 / 采购订单与转换（BL-3）

| 接口 | 说明 |
|---|---|
| `POST /{L}/quotes`、`PUT /{L}/quotes/{id}`（带 `version`，乐观锁）、`DELETE /{L}/quotes/{id}`（仅 `draft`） | 报价单 CRUD；字段：`quote_no contact_id currency issue_date valid_until reference memo lines[]` |
| `POST /{L}/quotes/{id}/status` 体 `{to}` | 状态迁移，合法迁移见 BL-00 §6.1；非法迁移 → 409 `quote.bad_transition`。报价列表另接受派生状态 `expired`（有效期至 < 今天且状态 ∈ {draft, sent}） |
| `POST/PUT /{L}/orders` | 订单 CRUD；头字段 `order_no contact_id currency issue_date delivery_date`（AP 为 `expected_date`）`reference memo lines[]`；行含 `qty` 与只读 `invoiced_qty`；`partial` 之后 PUT → 409 `order.locked`。列表项与详情另返回 `uninvoiced`（未开票金额，不含税，OQ-BL-124），列表 `totals` 含其合计 |
| `POST /{L}/orders/{id}/status` 体 `{to}` | `to` 为目标状态值：`cancelled`（仅无转换）/ `closed`；非法迁移 → 409 `order.bad_transition` |
| 目标单据创建时的 `source_type` `source_id`、行级 `source_line_id` | 过账发票 / 账单、保存订单时可带；后端在同一事务内更新来源状态与行 `invoiced_qty`；超量 → 422 `order.qty_exceeds` |

报价、订单**不生成凭证**。

### 2.4 自动编号（BL-1）〔已实现，见 §4.3〕

`GET /{L}/next-number?type=<类型码>` → `{ number: "INV-000123" }`（只读预览，不占号）。过账 / 保存时如果单号等于预览号，后端占号并推进序列；用户手改的单号不推进序列。编号格式 = 前缀 + 左补零到位数（设置页维护）。

### 2.5 作废（BL-2）〔已实现，见 §5.2〕

`POST /{L}/{doc}/{id}/void` 体 `{ reason }`：

| 单据 | 前提（后端校验） | 会计处理 |
|---|---|---|
| 发票 / 账单 | 无任何核销；原单据日期所在期间为 `open` | 以原单据日期生成原分录的**完全冲销分录**；状态 → `void` |
| 收款 / 付款 / 贷项 | 无任何核销（须先撤销） | 同上 |

错误：`doc.has_allocations`（409）、`period.not_open`（409，沿用现有期间错误码）。

### 2.6 贷项通知单（BL-2）〔已实现，见 §5.1〕

| 接口 | 说明 |
|---|---|
| `POST /{L}/credits` | 字段同发票（`credit_no contact_id currency issue_date reference memo lines[]`）+ 可选 `source_id`（原发票 / 账单）。会计：AR 贷项 = 借收入（按行科目）、借应交税金、贷应收控制科目；AP 相反 |
| 列表 / 详情 | 字段同发票，另含 `source_id` `source_number`、`allocated`、`unallocated`（未使用）；列表派生状态 `unallocated`（未使用 / 部分使用）、`allocated`（已用完）；往来单位字段名按线（AR `contact_id`、AP `vendor_id`） |
| 自动核销 | 带 `source_id` 时同一事务内核销到原单据，金额 = min(贷项总额, 原单据余额) |
| `POST /{L}/credits/{id}/allocations`、`GET /{L}/allocations?credit_id=` | 复用 settle 机制：贷项与收付款一样是「可分配的贷方单据」；`settle.Spec` 需扩展为支持多种可分配单据类型 |

### 2.7 税额预览（BL-3）

`POST /{L}/tax-preview` 体 `{ currency, issue_date, lines[]{account_code,qty,unit_price,tax_code_id} }` → `{ lines[]{tax_amount}, subtotal, tax_total, total, tax_breakdown[]{tax_code_id,name,amount} }`。与过账时使用**同一计算函数**，保证预览与过账结果一致。

### 2.8 往来单位扩展字段（BL-1）〔已实现；带余额的列表与摘要的**路径已改**，见 §4.4〕

`parties` 增加 `contact_name` `payment_terms_days` `credit_limit` `shipping_address` `default_account` `default_tax_code`（含义见 BL-00 §8）。另增：

`GET /api/c/{cid}/parties/{id}/summary?as_of=` → `{ balance, overdue, unallocated, credit_limit, available_credit, ytd_sales, last_payment_date, open_docs: [前 5 张未结单据] }`（按往来单位币种；`as_of` 默认今天）。

`GET /api/c/{cid}/parties?kind=customer|vendor&with=balance` 列表附带 `balance` `overdue`（用于往来单位列表的金额列），并支持 §2.1 的 `q` `status`（`active` `inactive` `has_balance` `overdue`）`sort` `cursor` `limit` 与 `status_counts`；**须能返回已停用记录**（现有列表只返回启用的）。

另增（OQ-BL-180，经核对现有 `DELETE /parties/{id}` 为软停用 `is_active=false`）：
- `GET /api/c/{cid}/parties/{id}`：单条查询，含已停用记录；
- `POST /api/c/{cid}/parties/{id}/activate`：重新启用。

### 2.9 收付款账户（BL-1）〔已实现，见 §4.5；`credit_applications` 见 §5.5〕

收款 / 付款请求体增加 `account_code`（必须是银行 / 现金类科目），缺省时沿用 `1000`（兼容现有调用）。另增 `reference`（支票号 / 转账流水号）、`method`（`cash` `cheque` `transfer` `card` `other`）、`memo`。

另增 `credit_applications[]{credit_id, doc_id, amount}`：在同一事务内把指定贷项通知单（供应商贷项）核销到指定发票（账单）；与 `allocations` 一并校验「同一发票的收款分配 + 贷项核销 ≤ 余额」；任一失败整笔回滚。也允许 `amount = 0` 的收款只做贷项核销（「只用贷项冲抵」场景）。

### 2.10 单据的会计分录（BL-2）〔已实现，**响应结构已改**，见 §5.3〕

`GET /api/c/{cid}/{L}/{doc}/{id}/gl` → `{ entry_id, entry_no, date, lines[]{account_code,account_name,debit,credit,base_debit,base_credit,rate,memo} }`；作废后返回原分录与冲销分录两组。

### 2.11 业务线设置（BL-2）〔已实现，见 §5.4〕

`GET/PUT /api/c/{cid}/{L}/settings` → `{ numbering: [{type,prefix,digits,next}], default_terms_days, default_account, default_tax_code, default_bank_account, quote_valid_days (AR), statement_note (AR) }`。

### 2.12 账龄（BL-4）

`GET /{L}/aging?as_of=&basis=due|date&currency=` → `{ rows: [{ party_id, party_name, current, d1_30, d31_60, d61_90, d90_plus, total, unallocated, last_payment_date }], totals }`；`GET /{L}/aging/{partyId}?…` → 该往来单位的未结单据明细（含所在区间）。区间固定为 0 / 1–30 / 31–60 / 61–90 / >90（`basis=due` 按到期日，`date` 按单据日期）。

### 2.13 对账单（BL-4，仅 AR）〔已实现（v0.44），响应已改，见本节末〕

`GET /ar/statements/{partyId}?from=&to=&kind=balance|activity` → `{ party, company, opening_balance, lines[]{date,type,number,debit,credit,balance}, closing_balance, aging{…} }`。`kind=balance`：只列截止日未结单据；`activity`：列期间内全部交易并逐行滚动余额。

实现（v0.44）：

- `GET /ar/statements/{partyId}?from=&to=` → `{ party{id,name,contact_name,address}, from, to, sections[] }`。没有 `kind`：明细与未结单据一起返回。每个币种一段，客户自己的币种在前，至少一段：`{ currency, opening_balance, debit, credit, closing_balance, lines[]{kind,number,date,due_date,reference,debit,credit,balance}, open_items[]{kind,number,date,due_date,reference,total,settled,balance,days_overdue}, aging{current,d1_30,d31_60,d61_90,d90_plus,unapplied} }`。
- **一切以 `to` 当天为准**：之后的收款、贷项既不列出，也不冲减当时的欠款；只有双方日期都不晚于 `to` 的核销才计入。因此任何时候补打，过去月份的对账单都相同，并且期初 + 应收 − 付款 = 期末 = 未结单据合计 = 账龄合计。作废单据不计。
- `GET /ar/statements?to=` → 当天余额不为零的客户 `[{id,name,balances[]{currency,balance}}]`，按名称排序，包括已停用的。
- 日期缺失、无效或 `from` 晚于 `to` → 400 `ar.bad_query`；不是本账套的客户 → 404 `ar.not_found`。所有角色可读。

### 2.14 催收记录 / 付款计划（BL-4）

| 接口 | 说明 |
|---|---|
| `GET/POST /ar/parties/{id}/notes`、`DELETE /ar/notes/{nid}`（仅作者本人、24 小时内） | 催收记录：`{ id, date, kind(call|email|visit|other), content, promise_date?, promise_amount?, author_id, author_name, created_at, can_delete }`（`can_delete` 由后端按「作者本人且 24 小时内」计算，OQ-BL-183） |
| `GET /ap/payment-plan?from=&weeks=` | 按到期周汇总的应付：`[{ week_start, total, bills:[…] }]` |

### 2.15 工作台汇总（BL-4；BL-1 期间前端用列表接口的 `totals` / `status_counts` 拼出 KPI）

`GET /{L}/hub?as_of=` → `{ kpis: { balance, overdue, invoiced_mtd, received_mtd, unallocated }, flow: { quote_open, quote_accepted, so_open, invoice_open, receipt_unallocated, credit_unused }, lists: { overdue: [...10], due_soon: [...10], accepted_quotes: [...10], open_orders: [...10], unallocated: [...10] } }`，金额为账套本位币折算（汇率规则由后端定，OQ-BL-01）。AP 调用同一路径 `/ap/hub`，字段名相同、含义按线映射：`invoiced_mtd` = 本月收到账单，`received_mtd` = 本月付款，`quote_*` 恒为 0，`accepted_quotes` 为空，`due_soon` = 7 天内到期账单（映射表见 P-AP-HUB §8，OQ-BL-102）。

### 2.16 批量付款（BL-4，仅 AP）

`POST /ap/payments/batch` 体 `{ payment_date, account_code, method, items: [{ contact_id, currency, amount, allocations[], payment_no?, reference? }], idempotency_key }`：同一事务内为每个供应商生成一张付款单并核销；任一失败则全部回滚；响应为生成的付款单列表。

## 3. 记账规则一览（供后端核对）

| 单据 | 借 | 贷 |
|---|---|---|
| 发票 | 应收控制科目（总计） | 收入科目（各行金额）、应交税金（税额） |
| 收款 | 收款账户 `account_code` | 应收控制科目 |
| 贷项通知单 | 收入科目、应交税金 | 应收控制科目 |
| 账单 | 费用 / 资产科目、可抵扣税金 | 应付控制科目 |
| 付款 | 应付控制科目 | 付款账户 |
| 供应商贷项 | 应付控制科目 | 费用 / 资产科目、可抵扣税金 |
| 作废 | 原分录全部借贷对调 | — |
| 报价、订单 | 不记账 | — |

核销本身不记账（同币种同控制科目之间的匹配）；跨汇率的汇兑差额见 OQ-BL-01。

## 4. 实现记录（阶段 BL-1，2026-12-20）

后端 TASK-B101～B105 已实现（`credit_applications` 除外）。下列各条**以实现为准**，覆盖 §2 中的对应描述；前端按此调用。共用代码在 `modules/accounting/bizdoc`（AR / AP 以配置区分，UI-BL-001），集成测试在 `modules/accounting/bizdoc/bizdoc_integration_test.go`。

### 4.1 列表（§2.1）

- 路径：`GET /api/c/{cid}/ar/invoices`、`/ar/receipts`、`/ap/bills`、`/ap/payments`。
- **兼容规则**：请求带 `limit` 或 `cursor` 时返回分页信封 `{ items, next_cursor, total_count, totals, status_counts }`；两者都不带时仍返回旧的裸数组（所有匹配行，筛选参数照常生效），现有前端调用不受影响。新页面 MUST 始终带 `limit`（UI-TPL-DOCLIST-004 首屏 `limit=100`）。
- `cursor` 是不透明字符串，原样回传；`limit` 超过 500 按 500 处理。
- `status_counts` 含各状态值（含 `void`）、派生状态（发票 / 账单 `overdue`；收付款 `unallocated` `allocated`）以及 `all`（全部条数，含作废，对应状态条「全部」）。`totals` 不计 `void`。
- 发票 / 账单状态值：`posted` `partial` `paid` `void`；收付款：`posted` `void`。未知状态或排序键 → 400 `{L}.bad_query`；日期格式错误同。
- 排序键：发票 / 账单 `date` `number` `due` `total` `balance` `party`（可加 `-`）；收付款无 `due`，`balance` = 未核销金额。同值时按单号排序（方向同主键）。
- 列表项新增字段：发票 `reference` `memo`；账单 `vendor_ref` `memo`；收付款 `account_code` `reference` `method` `memo`。`q` 匹配单号、往来单位名称、`memo`、`reference` / `vendor_ref`。
- 过账接口新增可选字段：发票 `reference` `memo` `source_type` `source_id`、行 `source_line_id`；账单 `vendor_ref`（不是 `reference`）及其余同名字段。转换逻辑本身属 BL-3，目前只存储。

### 4.2 详情（§2.2）

- 路径：`GET /ar/invoices/{id}`、`/ar/receipts/{id}`、`/ap/bills/{id}`、`/ap/payments/{id}`；不存在或 id 不是 UUID → 404 `{L}.not_found`。
- 发票 / 账单：表头字段沿用列表命名（AR `invoice_no` `contact_id` `contact_name` `issue_date` `reference`；AP `bill_no` `vendor_id` `vendor_name` `bill_date` `vendor_ref`），另有 `status`（显示状态）、`overdue`（布尔）、`memo`、`lines[]`、`subtotal` `tax_total` `tax_breakdown[]` `total` `amount_paid` `balance`、`allocations[]`（与 `GET …/allocations` 同结构）、`source`（无来源时 `null`；有来源时 `{type,id,number}`，`number` 在 BL-3 填充）、`derived`（BL-3 前恒为 `[]`）、`gl_entry_id` `created_at` `created_by_name` `version`。
- `tax_breakdown[]` = `{ code, name, amount }`（按税种代码合计；`name` 为税种类型，如 `GST` `PST`），AP 另有 `recoverable`（可抵扣部分）。**本次上线前过账的单据没有分税明细**：`tax_breakdown` 为空、行 `tax_amount` 为 0，但 `tax_total` 正确；打印版式须能处理空明细。
- `created_by_name` 为创建人的登录邮箱（用户表没有姓名字段）；未知时为空串。
- 收付款：`payment_no` `contact_id`/`vendor_id` `contact_name`/`vendor_name` `currency` `payment_date` `status` `amount` `allocated` `unallocated` `account_code` `account_name` `reference` `method` `memo` `allocations[]` `gl_entry_id` `created_at` `created_by_name` `version`。

### 4.3 编号（§2.4）

- `GET /ar/next-number?type=invoice|receipt`、`GET /ap/next-number?type=bill|payment` → `{ number }`；其他类型码随对应单据实现时加入，未知类型 → 400 `{L}.bad_type`。
- 默认前缀 `INV-` `RCPT-` `BILL-` `PAY-`，6 位。某类型首次使用时，下一个号 = 已有「前缀 + 数字」单号的最大数字 + 1（OQ-BL-105）。
- 过账时单号等于当前号 → 推进；手填的其他单号不推进；当前号已被手填单号占用时自动跳过。**过账请求的单号为空时由后端取当前号**（新增行为，旧调用总是传单号）。
- 单号已被使用 → 409 `{L}.number_taken`（UI-BL-031）；并发过账同一预览号时一张成功、另一张得到此错误。
- 设置页通过 `PUT /{L}/settings` 的 `numbering` 修改前缀 / 位数 / 下一个号（§5.4）；序列存于 `ar.doc_sequences` / `ap.doc_sequences`。贷项类型码见 §5.1。

### 4.4 往来单位（§2.8）

分层约束：`core/parties` 不能依赖应收 / 应付模块，所以**与余额有关的接口放在 AR / AP 下**，路径与 §2.8 不同：

| §2.8 原写法 | 实际路径 |
|---|---|
| `GET /parties?kind=customer&with=balance` | `GET /ar/customers?…`（客户 = 类型 `customer` 或 `both`） |
| `GET /parties?kind=vendor&with=balance` | `GET /ap/vendors?…`（`vendor` 或 `both`） |
| `GET /parties/{id}/summary` | `GET /ar/customers/{id}/summary?as_of=`、`GET /ap/vendors/{id}/summary?as_of=` |

- `/ar/customers` `/ap/vendors`：参数 `q`（名称、邮箱、电话、联系人）、`status`（`active` 缺省、`inactive`、`has_balance`、`overdue`；后两者只计启用的往来单位）、`currency`、`sort`（`party` 缺省、`balance`、`overdue`，可加 `-`）、`cursor` `limit`。总是返回信封；`totals[]` = `{ currency, balance, overdue }`；`status_counts` = `{ all, active, inactive, has_balance, overdue }`，其中 `all` = 启用的条数（状态条「全部」，P-AR-CUSTOMER §9）。行字段：`id type name contact_name email phone currency is_active payment_terms_days credit_limit balance overdue unallocated`。
- v0.43 起：列表行与 `summary` 增加 `others`（`[{currency, balance, overdue}]`，往来单位币种以外的余额）；`totals`、`has_balance`、`overdue`、`currency` 都包括其他币种；`q` 另外匹配税号、两个地址和备注。行另有 `address` `shipping_address` `tax_reg_no` `notes`（v0.45，供导出使用）。
- 余额口径：只计**往来单位币种**的单据与收付款；`balance` = 未结单据余额 − 未核销收付款 − 未使用贷项（BL-2 起；负数 = 预收 / 预付）；`overdue` = 到期日早于今天的未结余额；作废单据不计。
- `summary`：`{ party_id, currency, as_of, balance, overdue, unallocated, credit_limit, available_credit, ytd_from, ytd_sales, last_payment_date, open_docs[≤5]{id,number,date,due_date,total,balance,status} }`。`as_of` 只排除其后日期的单据与收付款，核销按当前状态计（近似值）；`ytd_sales` 自 `as_of` 所在财年首日（按总账期间；无期间时取 1 月 1 日）起累计，AP 同名字段表示本年采购（OQ-BL-182 按此处理）；无信用额度时 `credit_limit` `available_credit` 为 `null`。非本线类型的往来单位 → 404 `{L}.not_found`。
- `core/parties` 自身：`GET /parties/{id}`（含已停用）；`POST /parties/{id}/activate`（名称已被其他启用记录占用 → 409 `parties.name_conflict`）；`GET /parties?kind=` 带 `limit` 或 `cursor` 时返回信封并支持 `q` `status`（`active` 缺省 / `inactive` / `all`）`sort`（`name` / `-name`），不带时仍为旧的启用记录数组。
- 扩展字段：`contact_name`（≤80）`payment_terms_days`（0～365，`null` = 用设置页默认）`credit_limit`（≥0 的十进制字符串，`null` = 不限）`shipping_address`（≤300）`default_account` `default_tax_code`。`POST` / `PATCH` 中**省略**这些字段 = 不修改（旧调用不受影响），显式 `null` = 清空；校验失败 → 400 `parties.invalid`。

### 4.5 收付款账户（§2.9）

- `account_code` 缺省为 `1000`（已有收付款也已回填为 `1000`）。必须是启用、可过账、非控制科目的资产类科目，否则 422 `{L}.bad_account`。
- `method` ∈ `cash` `cheque` `transfer` `card` `other` 或空串，否则 422 `{L}.bad_method`。`reference` `memo` 为自由文本。
- `account_code` 缺省值改为业务线设置的 `default_bank_account`（未保存设置时仍为 `1000`），见 §5.4。
- `credit_applications` 见 §5.5。

## 5. 实现记录（阶段 BL-2，2026-12-20）

后端 TASK-B111～B114 及 B105 的 `credit_applications` 已实现，规则同 §4：**以实现为准**，覆盖 §2 的对应描述。集成测试在 `modules/accounting/bizdoc/bl2_integration_test.go`。迁移：`ar/migrations/0004_ar_credits_void_settings.sql`、`ap/migrations/0004_ap_credits_void_settings.sql`。

### 5.1 贷项通知单（§2.6）

| 接口 | AR | AP |
|---|---|---|
| 过账 | `POST /ar/credits` | `POST /ap/credits` |
| 列表 / 详情 | `GET /ar/credits`、`/ar/credits/{id}` | `GET /ap/credits`、`/ap/credits/{id}` |
| 核销 / 撤销 | `POST /ar/credits/{id}/allocations`、`DELETE /ar/allocations/{aid}` | `POST /ap/credits/{id}/allocations`、`DELETE /ap/allocations/{aid}` |
| 查询核销 | `GET /ar/allocations?credit_id=` | `GET /ap/allocations?credit_id=` |

- 请求体：AR `credit_no contact_id currency issue_date reference memo source_id idempotency_key lines[]`；AP 为 `vendor_id`、`vendor_ref`（不是 `reference`），其余同名。行字段同发票 / 账单。**两条线的日期字段都叫 `issue_date`**（AP 账单是 `bill_date`，贷项不同）。
- `credit_no` 为空时取序列当前号。类型码：AR `credit`（前缀 `CN-`），AP `vcredit`（前缀 `VC-`），可用于 `next-number` 与设置页。
- `source_id`：原发票 / 账单。往来单位与币种缺省取原单据的值；显式传入且与原单据不同、原单据不存在或已作废 → 422 `{L}.bad_source`。过账后同一事务内自动核销到原单据，金额 = min(贷项总额, 原单据余额)。
- 其他错误：无行 → 422 `{L}.no_lines`；总额 ≤ 0 → 422 `{L}.bad_amount`；单号重复 → 409 `{L}.number_taken`。
- 响应 201：`{ id, credit_no, total, allocated, status, gl_entry_id }`。
- 列表：参数同发票列表（`q` `status` `party` `currency` `from` `to` `sort` `cursor` `limit`）。行字段 `id credit_no contact_id/vendor_id contact_name/vendor_name currency issue_date status total allocated unallocated reference/vendor_ref memo source_id source_number`。状态值 `posted` `void`，派生状态 `unallocated`（未用完）和 `allocated`（已用完）。排序键 `date` `number` `total` `balance`（未使用金额）`party`。
- 详情：结构同发票详情，但没有 `due_date` `overdue` `amount_paid` `balance`，改为 `allocated` `unallocated`，并另有扁平的 `source_id` `source_number`（`source` 对象仍保留）。`allocations[]` 为本贷项的核销记录。
- 核销复用 settle 机制。每条核销记录新增 `kind` 字段：`receipt` / `payment`（收付款）、`credit` / `vcredit`（贷项）。发票 / 账单详情的 `allocations[]` 与 `GET /{L}/allocations?doc_id=` 会**合并**收付款与贷项两种核销，前端按 `kind` 区分显示。按 `payment_id` 查询只返回收付款核销，按 `credit_id` 只返回贷项核销。
- 发票 / 账单的 `amount_paid` `balance` `status` 同时计入收付款核销与贷项核销。

### 5.2 作废（§2.5）

- 路径：`POST /ar/{invoices|receipts|credits}/{id}/void`、`POST /ap/{bills|payments|credits}/{id}/void`，请求体 `{ reason }`，成功返回 200 `{ id, status: "void" }`。
- `reason` 为空 → 422 `{L}.void_reason_required`。
- 已作废 → 409 `doc.already_void`；仍有核销 → 409 `doc.has_allocations`；单据日期所在期间不是 `open`（或不存在）→ 409 `period.not_open`。这三个错误码**没有** `{L}.` 前缀。不存在 → 404 `{L}.not_found`。
- 作废时以原单据日期生成完全冲销分录。单据上记录 `void_reason` `voided_at` `voided_by` `void_entry_id`；详情接口返回 `void_reason` `voided_at`（未作废时为 `null`）。
- 作废后列表的 `totals` 与往来单位余额不再计入该单据。作废的单号仍占用，不会被重新使用。

### 5.3 单据的会计分录（§2.10）

- 路径：`GET /ar/{invoices|receipts|credits}/{id}/gl`、`GET /ap/{bills|payments|credits}/{id}/gl`。
- **响应结构与 §2.10 不同**，一律返回数组：

```
{ entries: [ { kind: "original" | "reversal", entry_id, entry_no, fiscal_year, date, memo,
               lines: [ { account_code, account_name, debit, credit, base_debit, base_credit,
                          currency, rate, tax_code } ] } ] }
```

- 未作废时 `entries` 只有一项（`original`），作废后有两项（`original`、`reversal`）。行按先借后贷、再按科目代码排序。`rate` 为行汇率，没有 `memo` 字段（总账行没有行备注）。

### 5.4 业务线设置（§2.11）

- 路径：`GET /ar/settings`、`PUT /ar/settings`、`GET /ap/settings`、`PUT /ap/settings`。
- GET 总是返回 200（**不会 404**），所以页面文档里「设置不存在」的分支不会出现。未保存过时返回缺省值，并带 `saved: false`、`version: 0`。
- 字段与缺省值：

| 字段 | AR | AP | 约束 |
|---|---|---|---|
| `default_terms_days` | 30 | 30 | 0～365 |
| `default_account` | `4000` | `6000` | 空串，或启用的可过账科目 |
| `default_tax_code` | 空串 | 空串 | ≤80 字符 |
| `default_bank_account` | `1000` | `1000` | 必填；规则同收付款的 `account_code` |
| `quote_valid_days` | 30 | — | 1～365 |
| `statement_note` | 空串 | — | ≤500 字符 |
| `numbering[]` | `invoice` `receipt` `credit` | `bill` `payment` `vcredit` | `{type, prefix(≤20), digits(1～18), next(≥1)}` |

- PUT 是**部分更新**：省略的字段保持原值；`numbering` 只修改其中列出的类型。修改后 `next-number` 立即反映新值。
- 并发控制：PUT 带 `version` 且与当前值不同 → 409 `{L}.settings_changed`。不带 `version` 则不做此检查。成功返回保存后的完整设置（`version` + 1，`saved: true`）。
- 校验失败 → 422 `{L}.invalid_settings`，`message` 以字段名开头。
- `default_bank_account` 是收付款请求未传 `account_code` 时使用的账户。`default_terms_days` `default_account` `default_tax_code` 目前只存储，由前端在新建单据时预填；后端过账不读取它们。

### 5.5 收付款核销贷项（§2.9 `credit_applications`）

- 收款 / 付款请求体可选 `credit_applications: [{ credit_id, doc_id, amount }]`。贷项必须属于同一往来单位与币种，否则 422 `{L}.credit_mismatch`。
- 先核销贷项，再处理本笔收付款自己的 `allocations` / `invoice_id`（`bill_id`），因此同一张发票的「贷项核销 + 收款分配 ≤ 余额」会自然校验。任一失败整笔回滚。
- `amount` 为 `0` 且带 `credit_applications` 时只核销贷项，**不生成收付款单、不记账**。
- 响应沿用旧的收付款响应（字段名是 Go 风格，如 `ID` `PaymentNo` `Status`），新增 `CreditApplied`（本次贷项核销合计）。只核销贷项时 `Status` 为 `"credit_only"`，`ID` 为空串。
- 撤销贷项核销用 `DELETE /{L}/allocations/{aid}`，与撤销收付款核销相同。
