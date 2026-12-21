# 加拿大销售税（GST/HST/PST/QST）设计与 Recoverable / Non-Recoverable Tax 方案

> 面向记账系统的消费税设计。核心结论：**一张发票可以同时携带「可抵扣」与「不可抵扣」两种税**，必须拆成独立税行，且各自落到不同科目。本文给出税率基准、可抵扣性判定树、数据模型、记账分录、状态机与落地分阶段方案。

---

## 1. 税制全景（2026 年基准）

| 税种 | 管辖机关 | 一般税率 | 可抵扣性 | 机制 | 申报表 |
|---|---|---|---|---|---|
| 联邦 GST | CRA | 5%（全国） | 是，视商业用途 | ITC | GST34 |
| HST（联邦 5% + 省部分） | CRA 单一合并管理 | ON 13% / NS 14% / NB·NL·PE 15% | 是（整笔一并） | ITC | GST34 |
| BC PST | BC 财政厅 | 7% | **否** | NONE | BC PST |
| SK PST | SK 财政厅 | 6% | **否** | NONE | SK PST |
| MB RST | MB 财政厅 | 7% | **否** | NONE | MB RST |
| QC QST | Revenu Québec | 9.975% | 是（与大企业 ITR 限制已于 2021 脱钩） | ITR | QST |

### 1.1 税率表（GST/HST 联邦+省）

| 省/地区 | 税制 | 联邦 | 省部分 | 合计 | 参加 HST |
|---|---|---|---|---|---|
| AB / YT / NT / NU | 仅 GST | 5% | — | 5% | 否 |
| ON | HST | 5% | 8% | 13% | 是 |
| NS | HST | 5% | 9% | 14%（2025-04-01 由 15% 降至 14%） | 是 |
| NB / NL / PE | HST | 5% | 10% | 15% | 是 |
| BC | GST + PST | 5% | 7% | 12% | 否 |
| SK | GST + PST | 5% | 6% | 11% | 否 |
| MB | GST + RST | 5% | 7% | 12% | 否 |
| QC | GST + QST | 5% | 9.975% | 14.975% | 否（独立管理） |

### 1.2 四个系统层面的关键规则

1. **HST 发票只显示一个合计税率**（13%/14%/15%），不单列 5% 联邦部分。系统若拆成「5% GST + 8% ON」会违反 CRA 发票披露要求。
2. **GST / PST / QST 都基于税前价各自独立计算，互不叠加**（QC：$100 → GST $5.00 + QST $9.98 = $114.98，QST 不按 $105 计）。
3. **税率按 place of supply（供应地）定**，不是按卖方注册地：同一张发票发货到 ON 按 13%，发货到 AB 只按 5%。
4. **HST 省的省部分不是单独申报的税**，它与联邦 GST 由 CRA 在同一张 GST34 表内合并处理；QST 由 Revenu Québec 独立申报。

---

## 2. 可抵扣性（Recoverability）判定

### 2.1 判定树（产出 recoverable_pct）

```
输入: registrant? | supply_type(taxable/zero_rated/exempt) | expense_category |
      business_use_pct | 资产类型(capital_personal / passenger_vehicle / real_property / operating)
      | 纳税人类型(small/regular/PSB/charity/LFI) | 计税方式(regular/quick/simplified)
      | jurisdiction | 是否转售 | 是否餐饮娱乐

Step 1  未登记 → recoverable_pct = 0（全部计入成本）
Step 2  用于豁免供应或个人消费 → 按应税分摊比例；exempt → 0
Step 3  按类别套用上限：
        - 餐饮娱乐(M&E) → min(50%, business_use)   [例外白名单 → 100%]
        - 俱乐部会员费 → 0
        - 资本性动产 → business_use > 50% ? 100% : 0   [primary-use test]
        - 乘用车 → 按 CCA 商业比例与资本上限
        - 长期住宅租金/保险/利息/工资 → 0（本身无税）
        - PST/RST → 0，除非 resale/manufacturing 豁免命中 → 不计税
        - QST → 与 GST 同规则（2021 后无大企业限制），走 ITR
Step 4  计税方式覆盖：Quick Method → 经营费用 ITC = 0，但资本性财产保留 Step 3
Step 5  PSB/Charity → 使用 rebate_factor（不是 ITC）
Step 6  输出 recoverable_pct，并拆分 recoverable_amount / non_recoverable_amount
```

### 2.2 支出类别默认可抵比例表

| 支出类别 | 默认可抵 | 说明 |
|---|---|---|
| 一般经营费用 | business_use% | ≤10% → 0；10–90% → 按比例；≥90% → 100% |
| 餐饮娱乐（M&E） | 50% | ETA s.236；长途中途卡车司机 80% |
| 资本性动产 | business_use > 50% → 100%，否则 0 | primary-use test |
| 俱乐部会员费 | 0 | 法定排除 |
| 长期住宅租金/保险/利息/工资 | 0 | 本身豁免无税 |
| BC/SK/MB PST、RST | 0 | 非增值税，无 ITC |

### 2.3 凭证门槛（2021-04-20 起）

| 采购含税 | 发票必须显示 |
|---|---|
| < $100 | 供应商名、日期、总额 |
| $100–$499.99 | 以上 + 供应商 GST/HST 号、税额、混合发票应税标注 |
| ≥ $500 | 以上 + 买方名、商品简述、付款条款 |

### 2.4 申报时限

- 一般企业 **4 年**（可后补报，无需改原表）
- 列表金融机构 / 年应税销售额 >$600 万（除章程或 90% 应税者）：**2 年**

### 2.5 特殊税率/豁免

- `zero_rated`（0%，**可**正常计算 ITC）≠ `exempt`（不征税且**不可** ITC）——必须用独立 `supply_type`，不能只看金额是否为 0。
- BC PST 2026-10-01 扩展：会计/记账、建筑/工程/地球科学、非住宅不动产服务、安保等纳入 7% PST（建筑工程类按费用 30% 基数计），是**新增不可退成本**。

---

## 3. 数据模型

### 3.1 实体关系

```
purchase_line
   └── tax_line (tax_code, jurisdiction, rate, tax_amount, base_amount, recoverable_pct)
         ├── recoverable_amount     = tax_amount × recoverable_pct      → 进项税应收（ITC/ITR）
         └── non_recoverable_amount = tax_amount − recoverable_amount   → 费用/资产（含税成本）
```

**关键建模原则**
1. 税行是独立实体，不能把税并进「含税价」——BC 发票必须能拆出 5% GST（可抵）与 7% PST（计入成本）两条税行。
2. `recoverable_pct` **不是税种的固定属性**，由「税种 × 费用类别 × 用途比例 × 纳税人类型 × 计税方式」共同决定。
3. `non_recoverable_amount` 必须落到成本/资产科目（影响存货与 CCA 折旧）；`recoverable_amount` 挂在进项税应收科目，申报时抵减销项。
4. **进项抵扣与销项税是两套科目**，最终在 `tax_return` 上报销：净额 = 销项 − 可抵进项。

### 3.2 字段（最小可用集）

**tax_code（税码主数据）**
- `code`、`name`、`jurisdiction`(CRA/BC/SK/MB/QC)、`tax_type`(GST/HST/PST/RST/QST)
- `rate`、`effective_from`、`effective_to`、`is_compound`（是否基于税前价）
- `recoverable_default_pct`、`reporting_form`(GST34/QST/PST)
- `creditable_mechanism`：`ITC | ITR | NONE | SELF_ASSESS | REBATE`
- `requires_registration_no`（用于供应商登记号核验）

**tax_line（发票税行）**
- `tax_code_id`、`base_amount`、`tax_amount`、`recoverable_pct`、`recoverable_amount`、`non_recoverable_amount`
- `expense_category`、`business_use_pct`、`asset_class`、`documentation_level`（按金额自动）
- `claim_period`、`claim_deadline`（4 年/2 年窗口）
- `is_self_assessed`、`self_assess_line`（如 line 405）
- `status`：`CLAIMED | DEFERRED | AT_RISK | RECAPTURED`

**tax_return / reconciliation**
- `return_type`、`period`、`output_tax`、`input_tax_recoverable`、`addbacks`（M&E recapture）、`net_tax`、`source`（tax_line 聚合，保证账表一致）

### 3.3 记账分录（AR/AP 过账时）

```
发票/账单行（含税分解）:
  借: 费用/资产（不含税）            = 净额
  借: 可抵扣进项税（ITC/ITR 应收）    = tax_amount × recoverable_pct      ← 资产科目
  借: 费用/资产（不可抵扣税）         = tax_amount × (1 − recoverable_pct) ← 成本
  贷: 应付(AP) / 应收(AR)           = 含税总额
```

示例：BC 客户采购含税 $112（税前 $100）
- 5% GST = $5 → `recoverable_pct = 1.0` → 借 进项税应收 $5.00；借 费用 $100.00
- 7% PST = $7 → `recoverable_pct = 0` → 借 费用 $7.00（不可退，计入成本）
- 贷 AP $112.00

### 3.4 特殊流程状态机

| 场景 | 处理 | 状态转换 |
|---|---|---|
| 餐饮娱乐年末加回 | 原申报 100%，年末按 ETA s.236 加回 50% | `CLAIMED → RECAPTURED` |
| 资本动产用途商业→个人 | 按 basic tax content 冲回 | `CLAIMED → CHANGE_IN_USE` |
| 用途个人→商业 | 补报 ITC | `NON_RECOVERABLE → CLAIMED` |
| 自评税（跨省省部分、进口服务） | 先在 line 405 自评，再按商用比例申 ITC | `SELF_ASSESS` + 可抵部分 |
| 误收税（供应商未登记/简化注册者） | 不得申报 ITC，标记 AT_RISK 并记录追回请求 | `AT_RISK` |
| Quick Method 切换 | 关闭经营费用 ITC，保留资本性财产 ITC | 模式切换锁定 |

---

## 4. 落地分阶段方案

### Phase 1（建议先做，成本最低、收益最大）

**目标**：让每张 AR/AP 单据能正确拆出 GST（可抵）与 PST（不可抵），账目立刻干净。

1. **`tax_codes` 主数据表**（按 `company_id` 隔离）+ seed 默认税码：
   `GST5`、`HST13_ON`、`HST14_NS`、`HST15_NB_NL_PE`、`PST7_BC`、`PST6_SK`、`RST7_MB`、`QST9.975`、`ZERO`（零税率可抵）、`EXEMPT`（不可抵）。
2. **实现 `contracts.TaxCalculator`**（引擎已有该扩展点，当前无 provider）：
   ```go
   // TaxRequest:  Amount(不含税), TaxCodeID, Date, Jurisdiction(供应地)
   // TaxResult:   []TaxLine{ TaxCodeID, Jurisdiction, TaxType, Rate,
   //                         TaxAmount, RecoverablePct,
   //                         RecoverableAmount, NonRecoverableAmount }
   ```
   - 计算器按 `tax_code` 解析 `rate` 与 `recoverable_default_pct`，拆分可抵/不可抵。
   - **PST/RST 永远 `recoverable_default_pct = 0`**；`HST` 的省部分与联邦部分**不拆开**（一条 HST 税行）。
3. **AR/AP 过账处调用 `eng.Tax()`**（ADR D8 已预留）：
   - `RecoverableAmount` → 记入「进项税应收」科目（`mechanism = ITC/ITR`）；
   - `NonRecoverableAmount` → 计入对应费用/资产科目（含税成本）。
4. **`gl.Tax` 税种字段落到 `journal_lines`**（新增 `tax_code_id`），供日后按税种出报表。

### Phase 2：可抵扣性判定引擎
- `expense_category` + `business_use_pct` → 自动算 `recoverable_pct`（M&E 50%、资本 primary-use、俱乐部 0%、PST 0%、Quick Method 覆盖）。
- `documentation_level` 按金额自动判定（<$100 / $100–$499.99 / ≥$500）。

### Phase 3：申报对账
- `tax_return` 聚合 `tax_line`：`output_tax − input_tax_recoverable + addbacks = net_tax`。
- 按 `mechanism` 分表：`ITC` → GST34；`ITR` → QST；`NONE` → 各省 PST（无抵扣，仅登记）。
- M&E 年末 recapture、资本用途变动冲回。

### Phase 4：进阶
- PSB/Charity rebate 系数、Quick/Simplified Method 切换、自评税（line 405）、供应商登记号核验。

---

## 5. 易错清单（系统校验项）

1. **HST 不单列 5% 联邦部分**，系统必须输出单一 HST 税行。
2. **PST/RST 的「转售豁免」是购买端免除，不是 ITC 抵扣**（持 PST 号向供应商声明免税）。
3. **QST 自 2021-01-01 起与大企业 ITR 限制脱钩（100%）**，不要再按 2018–2020 的 25/50/75% 过渡比例设置；但乘用车 $30,000 上限与餐饮 50% 限制保留。
4. **`zero_rated` ≠ `exempt`**：前者可抵，后者不可抵。
5. **$100 / $500 凭证阈值驱动 `documentation_level`**，缺 GST/HST 号的 ≥$100 发票应标记 `AT_RISK`。
6. **PST 省外登记门槛 ≠ GST 的 $30,000**：BC 约 $10,000、MB 约 $30,000、SK 近乎无门槛。
7. **BC PST 2026-10-01 专业服务扩展**是新增不可退成本（会计、工程、非住宅物业、安保）。
8. **跨省销售按 place of supply 定税率**，不是按卖方注册地。
9. **自评 ≠ ITC**：自评税额进 line 405，ITC 是对已付税的抵扣，不要混成一条记录。
10. **PST/RST 不可退，但 GST/HST 的销项与进项必须分省申报**（HST 省由 CRA 合并，QST 由 Revenu Québec 独立）。

---

## 6. 参考资料

- CRA《GST/HST rates and place-of-supply rules》：https://www.canada.ca/en/revenue-agency/services/tax/businesses/topics/gst-hst-businesses/charge-collect-place-supply.html
- CRA《Input tax credits》（凭证阈值、期限）：https://www.canada.ca/en/revenue-agency/services/tax/businesses/topics/gst-hst-businesses/charge-collect-input-tax-credits.html
- CRA《Self-Assessment of the HST (B-079)》：https://www.canada.ca/en/revenue-agency/services/forms-publications/publications/b-079/self-assessment-hst-on-supplies-brought-into-a-participating-province.html
- CRA《Quick Method of Accounting for GST/HST (RC4058)》：https://www.canada.ca/en/revenue-agency/services/forms-publications/publications/rc4058/quick-method-accounting-gst-hst.html
- CRA《Public Service Bodies' rebate》：https://canada.ca/en/revenue-agency/services/tax/businesses/topics/gst-hst-businesses/gst-hst-rebates/public-service-bodies.html
- ETA s.236（餐饮娱乐 ITC recapture）：https://laws-lois.justice.gc.ca/eng/acts/E-15/section-236.html
- Revenu Québec《Input Tax Credits and Input Tax Refunds》：https://www.revenuquebec.ca/en/businesses/consumption-taxes/gsthst-and-qst/itcs-and-itrs/
- BC Ministry of Finance《Provincial Sales Tax Act / PST 指南》：https://www2.gov.bc.ca/assets/gov/taxes/sales-taxes/publications/pst-109-printers-publishers.pdf
- PwC Worldwide Tax Summaries: Canada：https://taxsummaries.pwc.com/canada/individual/other-taxes
- EY Global Tax News: Québec eliminates QST ITR restrictions：https://globaltaxnews.ey.com/news/2021-5049-canada-quebec-eliminates-qst-itr-restrictions-for-large-businesses

---

## 7. 实现状态（Citus v0.09）

本节记录已落地的部分；上文的 Phase 2（按费用类别自动判定可抵比例）与 Phase 4 仍未实现。

### 7.1 税码与科目
- `tax.codes` 每个单一税码带自己的 `sales_account`（销项，负债）和 `purchase_account`（进项，资产；不可抵扣的税留空）。默认科目：
  | 科目 | 用途 |
  |---|---|
  | 1300 GST/HST Input Tax Credit | GST/HST 进项（ITC） |
  | 1310 QST Input Tax Refund | QST 进项（ITR） |
  | 2200 GST/HST Collected | GST/HST 销项 |
  | 2210 QST Payable | QST 销项 |
  | 2220 / 2230 / 2240 | BC PST / SK PST / MB RST 销项 |
- **组合税码**（`is_group`，组成在 `tax.code_parts`）：`GST_PST_BC`、`GST_PST_SK`、`GST_RST_MB`、`GST_QST`。一行单据选一个组合税码，过账时拆成各组成税的独立税行，各进各的科目。组成须为启用的单一税码，且不能有两个税属于同一张申报表（例如 GST + HST 会被拒绝）。
- 启动时 `provision.EnsureAllTaxSetup` 给每个已有账套补建缺少的科目、税码、组合税码和税码科目（幂等，不覆盖用户的设置；默认科目代码已被占用且类型不同时，顺延到下一个空号）。
- 维护（`/tax/codes`，管理员）：名称、科目、生效日 / 失效日、启用状态随时可改；**已被分录使用**的税码，税率、税种、省份、可抵比例、组成不能再改——税率变化时给旧码填失效日，再新建一个。组合税码的组成被停用前须先停用组合。
- 计算时检查启用状态和生效期（单据日期），不符即拒绝（`tax.code_inactive` / `tax.code_not_effective`）。税模块不可用时，带税码的单据直接报错，不再静默不计税。

### 7.2 过账
- **AR**：销项税进税码的 `sales_account`。
- **AP**：可抵部分进 `purchase_account`，不可抵部分（PST/RST）进该行费用科目。账单可按供应商发票调整税额（`tax_overrides`：每个税码一个金额），差额落在该税码最大的组成上，可抵部分按比例重算。这也解决了逐行舍入与供应商按单据合计舍入相差几分钱的问题。
- **银行交易**可带税码，金额视为含税：`净额 = round(金额 / (1 + Σ税率))`，舍入差落在最大的税上；存款的税进销项科目，取款的可抵税进进项科目、不可抵税进对方科目。
- **手工凭证**每行可带税码（只作申报标记，不计算）。
- **外币**：每行本位币金额单独舍入，控制科目（AR/AP）或银行行取其余各行之和的差额，保证本位币借贷平衡。银行开户余额、交易、对账手续费 / 利息都按汇率折算（之前按 1 记账）。

### 7.3 申报（`/tax/returns`，管理员）
- 表：`GST34`（GST/HST）、`QST`、`PST`（按省：BC、SK、MB）。
- 取数：带该表税码的分录行，在资产或负债科目上，`entry_date ≤ 期末`，且尚未被任何申报包含。负债科目的贷减借为销项，资产科目的借减贷为进项；期初之前的行（申报后才补录的往期单据）计入本期，并标为往期补录。
- 销售额：GST34 / QST 为期内全部收入科目行（不含结账凭证）；PST 为带该省 PST 税码（含组合税码）的收入行。
- 申报（file）：与上次申报的期间不得重叠；所含分录行写入 `tax.return_lines`，之后不会再被计入。只能撤销同一表最近一次、尚未付款的申报。
- 付款 / 退款（pay）：按申报所含行冲平各税科目，净额进所选银行 / 现金科目；凭证来源模块为 `tax`，幂等键 `tax:return:<id>:pay`。付款后不能撤销（不支持反付款）。

### 7.4 未做 / 已知限制
- 可抵比例按税码固定，未按费用类别（M&E 50% 等）自动判定。
- 单据仍是逐行计税；按单据合计计税的差额靠 AP 税额调整处理，AR 不提供调整。
- AR/AP 设置里的 `default_tax_code` 未接入；新行默认税码取客户 / 供应商资料上的默认税码。
