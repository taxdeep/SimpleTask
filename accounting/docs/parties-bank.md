# 客户 / 供应商 / 银行模块

> 在既有技术线路上新增两个功能模块：`parties`（客户与供应商）和 `bank`（银行账户与交易）。
> 沿用现有约定：每个模块有自己的 schema + goose 迁移 + `engineapi.Module` + `http.go` 路由，
> 全部通过 `gl.Poster` 过账，RLS 按 `app.company_id` 隔离。

---

## 1. parties 模块（客户 / 供应商）

### 为什么是一张表

AR 发票引用客户（`ar.invoices.contact_id`），AP 账单引用供应商（`ap.bills.vendor_id`）。
一家公司可能**既是客户又是供应商**，所以用一张 `parties.parties` 表加 `party_type` 标签，
而不是两张表：

| `party_type` | 含义 | AR 客户列表 | AP 供应商列表 |
|---|---|---|---|
| `customer` | 我们的客户（开票给他们） | ✅ | — |
| `vendor` | 我们的供应商（向他们付款） | — | ✅ |
| `both` | 两边都是 | ✅ | ✅ |

### 表结构

```sql
CREATE TABLE parties.parties (
    id, company_id, party_type ('customer'|'vendor'|'both'),
    name, email, phone, address, tax_reg_no, currency,
    is_active, notes, created_at, created_by, updated_at, version
);
CREATE UNIQUE INDEX ux_parties_company_name ON parties.parties (company_id, name)
    WHERE is_active = TRUE;
```

**停用而非删除**：`DELETE` 实际是 `is_active = FALSE`，因为历史单据仍引用该联系人。

### 接口

| 方法 | 路径 | 说明 |
|---|---|---|
| `GET` | `/api/c/{id}/parties?kind=customer\|vendor\|all` | 列表（`both` 同时出现在客户与供应商） |
| `POST` | `/api/c/{id}/parties` | 新建 |
| `PATCH` | `/api/c/{id}/parties/{partyID}` | 编辑 |
| `DELETE` | `/api/c/{id}/parties/{partyID}` | 停用（软删除） |

非法 `type` 返回 `400 parties.invalid`。

### 前端

- `/c/:id/customers`、`/c/:id/vendors` 共用 `PartiesPage`（`kind` 区分）。
- 左侧导航新增「🤝 客户」「🏭 供应商」。
- **发票 / 账单表单已接上下拉**：AR 开票表单新增「客户」下拉，AP 登记账单表单新增「供应商」下拉。
- **收款 / 付款表单也已接上下拉**：AR 收款新增「客户」，AP 付款新增「供应商」。
- **单据列表显示名称**：`/ar/invoices`、`/ap/bills`、`/ar/receipts`、`/ap/payments`
  全部 `LEFT JOIN parties` 返回 `contact_name` / `vendor_name`，列表新增名称列。
- 下拉只列出对应的 `customer` / `vendor` 类型（`both` 两边都出现）。

> **踩过的坑：JSON 字段名大小写。** Go 结构体默认按字段名导出为 JSON（`ID`、`Name`），
> 而前端 TypeScript 类型用的是小写（`id`、`name`），导致 `p.name` 全部是 `undefined`，
> 下拉框空无一物、银行账户名空白。所有对外结构体必须显式写 `json:"..."` 标签。
> 这也是本项目既有代码（AR/AP 的 `InvoiceListItem` 等）的惯例。

---

## 2. bank 模块（银行账户与交易）

### 关键设计：每个账户一个独立科目

最初实现让所有银行账户复用现金科目 `1000`，结果**每个账户显示的都是公司全部现金余额**
（实测：新建期初 1000 的账户，显示 3299 —— 因为它把 AR/AP 的现金流水全算进去了）。

修正后：**每个银行账户自动分配一个专属资产科目**（`1010`、`1011`…，`control_module='bank'`），
余额只取该科目的净额，账户之间互不影响。

```sql
CREATE TABLE bank.accounts (
    id, company_id, name, account_number, currency,
    gl_account_id  -- 指向专属的 gl.accounts（asset, control_module='bank'）
    is_active, opening_balance, ...
);
CREATE TABLE bank.transactions (
    id, company_id, account_id, tx_date, description,
    amount,  -- 有符号：+ 存入 / − 支出
    status, gl_entry_id, idempotency_key, ...
);
```

### 过账方向

| 方向 | GL 分录 |
|---|---|
| 存入（`amount > 0`） | 借：银行科目 / 贷：对方科目 |
| 支出（`amount < 0`） | 借：对方科目 / 贷：银行科目 |

**对方科目必填**，由前端从科目表下拉选择 —— 不猜默认值，因为一笔银行流水对应哪一方
（销售、费用、转账）取决于业务事实。

### 期初余额

创建账户时若期初非零，自动过账到 GL：

```
借：银行专属科目    贷：3200 Opening Balance Equity（不存在则自动创建）
```

- 记账日期 = **当前财年起始日**（由数据库 `CURRENT_DATE` + 公司 `fiscal_year_start` 计算），
  保证落在已存在的期间内，且早于所有交易。
- 因此**银行页余额 = 总账余额**，两者永远一致（集成测试断言）。

### 接口

| 方法 | 路径 | 说明 |
|---|---|---|
| `GET` | `/api/c/{id}/bank/accounts` | 账户列表（含 GL 净额余额） |
| `POST` | `/api/c/{id}/bank/accounts` | 新建账户（自动建 GL 科目 + 期初过账） |
| `GET` | `/api/c/{id}/bank/accounts/{accountID}/transactions` | 某账户的交易 |
| `POST` | `/api/c/{id}/bank/transactions` | 记录并过账一笔交易 |

### 前端

- `/c/:id/bank`：左侧新建账户表单 + 账户列表（点击切换），下方为该账户的交易与录入表单。
- 金额用「方向下拉（存入 + / 支出 −）+ 正数」录入，避免用户输入负数出错。
- 对方科目从科目表下拉选择。

---

## 3. 日期格式与期间问题（本轮修复）

在实现银行功能时暴露出一批日期相关的缺陷，一并修复：

| 问题 | 影响 | 修复 |
|---|---|---|
| 种子数据只建了 `2026-01` 一个期间 | 12 月过账报 `gl_store: not found` | 种子改为建当年 12 个月；新增 `provision.EnsureAllPeriods` 在**每次启动**幂等补齐 |
| `platform.NewDate` 用 `t.UTC()` | 跨午夜时记账日期偏移一天 | 改为 `t.Format(...)`，按原有位置格式化 |
| `reporting.parseYear` 默认硬编码 `2026` | 漏传参数时返回错误年份的余额 | 默认改为**数据库的当前年份** |
| 前端 `new Date().toISOString().slice(0,10)` | 晚间（UTC 偏移为负时）显示成前一天 | 改用本地 `todayStr()` |
| 前端 `addMonths` 用 `setMonth` 溢出 | 1/31 + 1 月 → 3/3（AR/AP 到期日错月） | 改为钳制到目标月最后一天：1/31 → 2/28，闰年 → 2/29 |
| 前端 `fiscalYearRange` 闰日 | 2/29 财年终点偏移一个月 | 只推进年份并钳制日 |

验证（Node 跑真实实现）：

```
addMonths(2026-01-31, 1) = 2026-02-28  ✅
addMonths(2024-01-31, 1) = 2024-02-29  ✅
addMonths(2026-03-31, -1) = 2026-02-28 ✅
addMonths(2026-12-31, 1) = 2027-01-31  ✅
```

---

## 4. 部署注意

新增模块必须登记在 **两处**，否则表不会被创建、路由也不会挂载：

1. `internal/engine/migrate/migrate.go` 的 `All()` —— 迁移清单
2. `cmd/server/main.go` 的 `eng.Use(...)` 与 `*.NewServer(...).Register(r)` —— 模块与路由

漏掉第 1 处的症状：服务能启动，但访问新页面直接 500（schema 不存在）。

---

## 5. 验证结果

服务器实测（`http://192.168.2.97:8081`，Demo Books）：

```
客户   Acme Ltd 新建 → 列表可见，供应商列表为空          ✅
供应商 Office Depot 新建                                  ✅
银行   Operating(期初1000) + Savings(期初250)            ✅
       → GL 科目自动分配 1010 / 1011，余额互不串账
存入   500（对方 4000） → Operating = 1500                ✅
支出   200（对方 6000） → Operating = 1300，Savings = 250  ✅
交易列表 两笔，状态 posted，均有 gl_entry_id              ✅
```

**客户/供应商在 AR/AP 中的闭环**（端到端）：

```
AR 开票表单 → 客户下拉选 Acme Ltd → 过账 INV-E2E-1（300.00）   ✅
AP 账单表单 → 供应商下拉选 Office Depot → 过账 BILL-E2E-1（120.00） ✅
数据库核对：INV-E2E-1 → contact_id = Acme Ltd                  ✅
           BILL-E2E-1 → vendor_id = Office Depot               ✅
列表接口：/ar/invoices 返回 contact_name="Acme Ltd"            ✅
         /ap/bills 返回 vendor_name="Office Depot"             ✅
```

- 无头 Chrome（CDP）逐页检查 `/ar`、`/ap`、`/customers`、`/vendors`、`/bank`：
  全部 **无 JS 异常**，且真实数据已渲染（下拉含 Acme Ltd / Office Depot，银行页显示 1300 / 250）。
- `go build` / `go vet` / `go test ./internal/...`（11 个包，含真实 PG 集成测试）全部通过。
- 前端 `tsc` 通过。

---

## 6. 已知限制

- 银行账户编码按 `1010+` 递增；并发创建两个账户可能撞码（有唯一索引保护，会报错而非脏数据），
  重试即可。
- 银行交易暂不支持编辑/作废，需更正时用凭证页冲销对应 GL 分录。
- 单据列表会显示客户/供应商名称（四个列表均已 `LEFT JOIN parties`）；
  历史单据若没有 `contact_id` / `vendor_id`，该列显示 `—`。
