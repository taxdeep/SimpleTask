# P-AR-RECEIPT · 收款（列表 / 新建 / 详情）

**必读最小文档集合**：[AI-IMPLEMENTATION-RULES.md](../AI-IMPLEMENTATION-RULES.md) → [business-lines/BL-00-Overview.md](../business-lines/BL-00-Overview.md)（§4、§5、§6.4、§7、§9、§10）→ [business-lines/BL-01-Backend-Requirements.md](../business-lines/BL-01-Backend-Requirements.md)（§1、§2.1、§2.2、§2.4、§2.5、§2.6、§2.9、§2.10）→ [templates/T-DOCLIST.md](../templates/T-DOCLIST.md) → [templates/T-DOC.md](../templates/T-DOC.md)（全部，重点 §8）→ [components/08-business-line.md](../components/08-business-line.md) → [components/03-accounting-inputs.md](../components/03-accounting-inputs.md)（C-MONEY、C-CURRENCY、C-CUSTOMER）→ [09-Accounting-Display.md](../09-Accounting-Display.md)（UI-ACC-001、003、040、042、045）→ [07-Action-System.md](../07-Action-System.md) §4、§5 → 本文件。
镜像页面：[P-AP-PAYMENT.md](P-AP-PAYMENT.md)（结构完全相同，差异见该文件 §16）。

## 1. Page ID

`P-AR-RECEIPT`。子视图：

| 子视图 ID | 路由 | 模板 | 阶段 |
|---|---|---|---|
| P-AR-RECEIPT-LIST | `/c/:id/ar/receipts` | T-DOCLIST | BL-1 |
| P-AR-RECEIPT-NEW | `/c/:id/ar/receipts/new`（`?party=` `?doc=`） | T-DOC `NEW` + §8 核销一体化 | BL-1（贷项行 BL-2） |
| P-AR-RECEIPT-VIEW | `/c/:id/ar/receipts/:docId` | T-DOC `VIEW` + §8 | BL-1（作废、会计分录 BL-2） |

## 2. 页面名称

收款（Receipts / Receive Payment）。

| 位置 | key | 中文 | English |
|---|---|---|---|
| Rail 子项、列表标题、详情返回链接 | `rcpt.title`（新增） | 收款 | Receipts |
| 新建页标题、列表「新建」按钮 | `rcpt.new`（新增） | 新建收款 | New receipt |
| 详情页标题 | 单号（数据） | — | — |

## 3. 当前源文件路径

被取代的现有实现（业务线上线后删除其收款部分，DD-BL-02）：

- `web/src/pages/ArPage.tsx`：状态 `rcptNo` `rcptContactId` `rcptAmount` `rcptDate` `currency` `lastInvoiceID` `allocFor` `allocAuto`；函数 `handleReceipt` `openAlloc` `reloadDocs`；派生 `allocReceipt` `lastInvoice` `applyToLast` `shownReceipts`。
- `web/src/components/AllocationPanel.tsx`：`candidates` `unallocated` `entered` `left` `overDoc` `badInput` `canSubmit` `fill` `submit` `remove`、自动填入 `useEffect`。
- `web/src/components/StatusBadge.tsx`：`AllocStatusBadge`（保留并复用）。
- `web/src/lib/api.ts`：`postARReceipt` `listARReceipts` `listAllocations` `allocate` `unallocate` `listBankAccounts` `listChartAccounts`；类型 `ReceiptListItem` `Allocation` `BankAccount`（`lib/types.ts`）。

新实现文件（建议）：`web/src/pages/ar/ReceiptList.tsx`、`ReceiptDoc.tsx`；核销表抽为 `web/src/components/biz/AllocTable.tsx`（与 P-AP-PAYMENT 共用，`mod: 'ar' | 'ap'`）。

## 4. 继承的页面模板

- LIST：T-DOCLIST（全部规则）。
- NEW / VIEW：T-DOC，使用 §8「收付款变体」。本页**没有** `EDIT` 模式（收款过账即生效，BL-00 §5）。
- 例外：见 §7 末尾 E-BL-160～163。

## 5. 使用的公共组件

C-PAGE、C-SEGMENTED、C-FILTERBAR、C-SEARCHBOX、C-DATERANGE、C-CUSTOMER、C-CURRENCY、C-DATAGRID、C-PANEL、C-DOCLAYOUT、C-DOCHEADER、C-FIELD、C-INPUT、C-DATEPICKER、C-MONEY、C-COMBOBOX（存入账户）、C-SELECT（方式）、C-CHECKBOX（核销表）、C-TOTALS、C-ACTIONBAR、C-BUTTON、C-MENU、C-BADGE（`AllocStatusBadge`、发票状态 / 逾期徽标）、C-DRAWER（右侧栏 < 1440、会计分录）、C-CONFIRM、C-TOAST、C-MESSAGEBAR、C-LOADING、C-EMPTY、C-ERROR、C-TOOLTIP、C-TIMELINE（`compact`，活动面板）。

## 6. 页面结构示意图

### A. 列表（P-AR-RECEIPT-LIST）

```
┌ PageHeader：收款                                            [导出 ▾] [+ 新建收款] ┐
├ 状态条：全部 214 │ 有未核销余额 7 │ 已全部核销 203 │ 已作废 4                   ┤
├ Toolbar：[🔍 单号、客户、参考号…] [日期 本年 ▾] [客户 ▾] [币种 ▾] 清除筛选  7 条 ┤
├ Body ────────────────────────────────────────────────────────────────────────────┤
│ 单号 ▼    │ 日期       │ 客户          │ 存入账户      │ 方式 │ 状态      │  金额   │ 已核销 │ 未核销 │
│ RCPT-0210 │ 2026-12-18 │ ACME Ltd.     │ 招行 · 1010   │ 转账 │ [部分核销]│ 1,000.00│ 600.00 │ 400.00 │
│ …                                                                                 │
│ 合计（CAD）                                                     │12,000.00│ … │ 900.00 │
├ StatusBar：共 214 条 · 已筛选 7 条                               CAD · FY2026 · v ┤
```

### B. 新建（P-AR-RECEIPT-NEW）

```
┌ PageHeader：← 收款  新建收款                                                      ┐
├ MessageBar ───────────────────────────────────────────────────────────────────────┤
│┌ C-DOCLAYOUT ──────────────────────────────────────────────┐┌ 右侧栏 320 ─────────┐│
││ 单号*      客户              收款日*     存入账户*           ││ 客户摘要            ││
││ [RCPT-000211][ACME Ltd.   ▾] [2026-12-20] [招行 · 1010   ▾] ││ 余额   12,000.00    ││
││ 币种*  金额          方式       参考号                       ││ 其中逾期 3,000.00   ││
││ [CAD▾] [  1,000.00] [转账 ▾]   [TT20261220-01  ]             ││ 未核销     500.00   ││
││ 备注 [                                                    ]  ││ 信用额度 20,000.00  ││
│├ 待核销单据 ────────────────────────────────────────────────┤│ 可用      8,000.00  ││
││ ☑│单号     │类型│日期      │到期日    │状态      │ 原额   │ 余额  │本次收款 ││ 最近未结单据        ││
││ ☑│INV-0120 │发票│2026-10-01│2026-10-31│[已逾期50天]│1,000.00│600.00│  600.00││  INV-0120 …         ││
││ ☑│INV-0123 │发票│2026-11-20│2026-12-20│[未结清]  │  800.00│800.00│  400.00││ 查看客户 →          ││
││ ☐│CN-0012  │贷项│2026-12-01│—        │[未使用]  │ -100.00│-100.00│        ││                     ││
││ 已选 2 张                                              │1,400.00│1,000.00││                     ││
│├────────────────────────────────────────────────────────────┤│                     ││
││ 未分配的 0.00 将作为预收款…（仅 > 0 时）   │ 收款金额 1,000.00 ││                     ││
││                                            │ 已分配   1,000.00 ││                     ││
││                                            │ 贷项抵减     0.00 ││                     ││
││                                            │ 未分配       0.00 ││                     ││
│└────────────────────────────────────────────────────────────┘└─────────────────────┘│
├ ActionBar：[按到期日自动分配 Alt+A][清除分配]   Ctrl+Enter 过账   [清空][过账收款] ┤
├ StatusBar：已选 2 张 / 共 3 张                                   CAD · FY2026 · v ┤
```

### C. 详情（P-AR-RECEIPT-VIEW）

```
┌ PageHeader：← 收款  RCPT-000210 [部分核销]                                 [更多 ▾] ┐
├ MessageBar ───────────────────────────────────────────────────────────────────────┤
│┌ C-DOCLAYOUT ──────────────────────────────────────────────┐┌ 右侧栏 ─────────────┐│
││ 单号 RCPT-000210 · 客户 ACME · 收款日 · 存入账户 · 币种 …   ││ 客户摘要            ││
││（只读形态）                                                ││ 相关单据            ││
│├ 已核销 ────────────────────────────────────────────────────┤│  核销：INV-0120 600 ││
││ 单号     │日期      │核销金额 │核销时间         │           ││ 活动                ││
││ INV-0120 │2026-10-01│  600.00 │2026-12-18 10:02 │ 撤销      ││  12-18 创建 · 张三   ││
│├ 待核销单据（仅未核销 > 0）─────────────────────────────────┤│                     ││
││ ☐│单号     │类型│日期│到期日│状态│原额│余额│本次核销         ││                     ││
│├────────────────────────────────────────────────────────────┤│                     ││
││ 创建于 2026-12-18 10:02 · 张三            │ 金额   1,000.00   ││                     ││
││                                            │ 已核销   600.00   ││                     ││
││                                            │ 未核销   400.00   ││                     ││
│└────────────────────────────────────────────────────────────┘└─────────────────────┘│
├ ActionBar：[作废] │ [按到期日自动分配][清除分配]    本次 400.00 · 剩余 0.00  [确认核销] ┤
```

## 7. 布局及尺寸

- LIST：同 T-DOCLIST §1、UI-TPL-DOCLIST-012。
- NEW / VIEW：同 T-DOC §2；主区 C-DOCLAYOUT 自上而下：单据头（含备注行）→「待核销单据」面板标题行（高 28，`--text-sm` 600，C-DOCLAYOUT 内的分隔条，`--color-surface-alt` 背景）→ 核销表（唯一滚动区，最小高度 5 行）→ 合计行 → Footer。
- VIEW：核销区分两段：「已核销」（高度 = min(行数, 6) × `--row-h` + 表头，内容超过 6 行时该段内部滚动）与「待核销单据」（剩余高度，唯一主滚动区）。未核销 ≤ 0 或已作废时「待核销单据」段不渲染，「已核销」段占满剩余高度。
- 单据头换行：≥ 1920 时 1 行排完（除备注）；1440–1919 时固定 2 行——第 1 行：单号、客户、收款日、存入账户；第 2 行：币种、金额、方式、参考号；1024–1439（右侧栏已进抽屉）同 2 行。这是对 UI-TPL-DOC-004「≥ 1440 宽 1 行」的登记例外 **E-BL-160**：收付款单据头有 8 个字段，加上 320 的右侧栏后 1440 宽下无法 1 行排完。

| 例外 | 上层规则 | 内容 | 理由 |
|---|---|---|---|
| E-BL-160 | UI-TPL-DOC-004 | 单据头 1440–1919 为 2 行（见上） | 8 个字段 + 右侧栏 |
| E-BL-161 | UI-TPL-DOC-002 | VIEW 的 PageHeader 右侧只有「更多」菜单，**没有**「复制」「打印」 | 复制收款无业务意义；BL-00 §4 未定义收款打印路由 |
| E-BL-162 | UI-TPL-DOC-031 | VIEW 的 ActionBar 左组除破坏性动作「作废」外，还放「按到期日自动分配」「清除分配」（两组之间 1px 竖分隔线，高 20，`--color-border`，左右间距 `--space-2`） | T-DOC §8 示意图即如此；这两个按钮只作用于本页输入，不是业务动作 |
| E-BL-163 | UI-TPL-DOC-007 | NEW 的 footerLeft 不显示表格提示 `ui.grid.hint`，改为「未分配提示」（UI-PAGE-AR-RECEIPT-012） | 核销表不是 C-EDITGRID，不支持粘贴 / 填充 |

## 8. 字段定义表

### 8.1 NEW 单据头

| 字段名称 | 所属区域 | 顺序 | 控件类型 | 宽度 | 对齐 | 默认值来源 | 必填 | 可编辑 | Tab 序 | 验证规则来源 |
|---|---|---|---|---|---|---|---|---|---|---|
| `ar.receiptNo` 收款单号 | 单据头 | 1 | C-INPUT（`maxLength=40`，`mono`） | md | 左 | BL-01 §2.4 `next-number?type=receipt`（UI-BL-030）；请求失败留空 | 是 | 是 | 1 | 空 → `ar.err.noRcptNo`；唯一性后端裁决 → `bl.err.numberTaken`（UI-BL-031） |
| `party.customer` 客户 | 单据头 | 2 | C-CUSTOMER（`emptyLabel = t('party.select')`，现有选项来源 `partyOptions`，只含 `customer` / `both` 且 `is_active`） | xl | 左 | `?party=`；`?doc=` 时取该发票的 `contact_id`；否则空 | 否（UI-PAGE-AR-RECEIPT-003） | 是 | 2 | 已停用客户 → `bl.err.partyInactive`（UI-BL-048） |
| `ar.receiptDate` 收款日 | 单据头 | 3 | C-DATEPICKER | md | 左 | 今天；过账成功后保留 | 是 | 是 | 3 | 空 / 非法 → Invalid `ui.field.required`；期间由后端裁决 |
| `rcpt.account` 存入账户 | 单据头 | 4 | C-COMBOBOX（选项见 UI-PAGE-AR-RECEIPT-005） | lg | 左 | UI-PAGE-AR-RECEIPT-006；过账成功后保留 | 是 | 是 | 4 | 必须是选项之一；后端校验科目类型（BL-01 §2.9） |
| `ledger.currency` 币种 | 单据头 | 5 | C-CURRENCY | xs | 左 | UI-BL-050：客户币种 → 账套本位币；`?doc=` 时 = 该发票币种且 **Read-only**（UI-BL-047） | 是 | 是（`?doc=` 时否） | 5 | C-CURRENCY 项 10 |
| `doc.amount` 金额 | 单据头 | 6 | C-MONEY（`maxDecimals=2`，不允许负数） | md | 右 | 空；`?doc=` 时 = 该发票余额 | 否（为空时按 UI-TPL-DOC-054 用分配合计补填） | 是 | 6 | 格式按 C-MONEY 项 10；金额 < 已分配合计 → `bl.err.allocOverAmount`；金额与分配合计都为 0 且无贷项抵减 → `ar.err.noRcptAmount`；金额须 > 0 由后端裁决（OQ-20 已决：前端不拦截） |
| `rcpt.method` 方式 | 单据头 | 7 | C-SELECT（`cash` `cheque` `transfer` `card` `other`，文案 `bl.method.*`） | sm | 左 | `transfer`；过账成功后保留 | 否 | 是 | 7 | 选项即约束 |
| `bl.reference` 参考号 | 单据头 | 8 | C-INPUT（`maxLength=60`，placeholder `rcpt.referencePh`「支票号 / 流水号」） | lg | 左 | 空 | 否 | 是 | 8 | 无 |
| `bl.memo` 备注 | 单据头第 2（或 3）行，占满 | 9 | C-INPUT（`maxLength=500`） | fill | 左 | 空 | 否 | 是 | 9 | 无 |

### 8.2 NEW / VIEW 核销表行内字段

| 字段名称 | 所属区域 | 顺序 | 控件类型 | 宽度 | 对齐 | 默认值来源 | 必填 | 可编辑 | Tab 序 | 验证规则来源 |
|---|---|---|---|---|---|---|---|---|---|---|
| 勾选 | 核销表第 1 列 | 每行 1 个 | C-CHECKBOX | 40 | 中 | 未勾；`?doc=` 指定的发票行预勾选 | — | 是 | 表格内（`Space`） | — |
| `rcpt.alloc.thisReceipt` 本次收款（发票行）/ `rcpt.alloc.creditUse` 本次使用（贷项行） | 核销表最后一列 | 每行 1 个 | C-MONEY（`maxDecimals=2`，不允许负数，`inGrid`） | 128 | 右 | UI-TPL-DOC-051；`?doc=` 行 = min(余额, 金额)，金额为空时 = 余额 | 否 | 是 | 表格内 | 发票行：本次收款 + 贷项抵减 > 余额 → `bl.err.allocExceeds`（现有 `overDoc` 语义）；贷项行：本次使用 > 贷项可用额 → 同一文案 |

VIEW 的「待核销单据」段使用同一组行内字段，列头文案改为现有 `alloc.thisTime`（本次核销），且**没有贷项行**（贷项的使用在 P-AR-CREDIT 详情中操作）。

**计入脏判断**：NEW —— 客户、金额、参考号、备注任一非空，或任一行已勾选；VIEW —— 「待核销单据」任一本次核销非空。单号（预填）、日期、存入账户、方式、币种的默认值不计入。

### 8.3 页面规则

| 编号 | 级别 | 规则 |
|---|---|---|
| UI-PAGE-AR-RECEIPT-001 | MUST | 候选单据（NEW 与 VIEW 的「待核销单据」）沿用现有 `candidates` 判定：同币种、余额 > 0、客户相同或**一方为空**；排序：`due || date` 升序，再按单号升序（现有 `key()` 与 `localeCompare`）。数据来源由现有「前端加载全部发票后过滤」改为服务端筛选：`GET /ar/invoices?party=<客户>&currency=<币种>&status=posted,partial&sort=due&limit=500`（BL-01 §2.1）；返回后**前端仍执行上述判定与排序**（防御，且保证与现有算法一致）。超过 500 张时在表尾显示一行 `rcpt.alloc.tooMany`（「仅显示最早到期的 500 张」）。 |
| UI-PAGE-AR-RECEIPT-002 | MUST | 贷项行（阶段 BL-2 起）：`GET /ar/credits?party=&currency=&status=unallocated`，可用额 = 该贷项未核销额；排在发票行之后，按日期升序。贷项抵减按 UI-TPL-DOC-053 分摊到已勾选发票（按核销表顺序），以 `credit_applications` 随收款同一请求提交。 |
| UI-PAGE-AR-RECEIPT-003 | MUST | 客户可空（保留现有能力：登记未指定客户的收款）。NEW 中未选客户时核销表显示 C-EMPTY 行内 `bl.alloc.pickParty`（UI-TPL-DOC-050），此时只能过账「全部未分配」的收款。**VIEW** 中打开一张没有客户的历史收款：「待核销单据」按现有规则列出**全部客户**同币种的未结发票（一方为空），并在段标题下显示现有 `alloc.noParty` 说明行；此时表格增加「客户」列（flex，min 160，插在单号之后）。 |
| UI-PAGE-AR-RECEIPT-004 | MUST | 客户或币种变化：重新加载候选；已有的勾选与本次输入全部清除；若清除前存在任何输入 → Toast `info` `rcpt.allocCleared`。客户变化时按 UI-BL-050 重设币种（用户已手动改过币种除外）。 |
| UI-PAGE-AR-RECEIPT-005 | MUST | 「存入账户」选项 = ① `listBankAccounts(companyID)` 中 `is_active` 的账户：label `{name} · {gl_code}`，hint `{currency} · 尾号 {account_number 后 4 位}`（账号为空时不显示尾号），值 = `gl_code`；② 固定一项现金科目 `1000`：label `1000 · {科目名}`，科目名取自 `listChartAccounts` 中代码 `1000` 的名称，取不到时用 `rcpt.cashAccount`（「现金」）；若科目表中不存在 `1000` 或其已停用则不提供此项。排序：币种 = 当前收款币种的银行账户（按名称）→ 现金 → 其他币种的银行账户。 |
| UI-PAGE-AR-RECEIPT-006 | MUST | 「存入账户」默认值：应收设置 `default_bank_account`（BL-01 §2.11，阶段 BL-2）且在选项中 → 用它；否则 `1000`（与现有后端 `DefaultCashAccount` 一致）；`1000` 也不在选项中 → 第一个选项。选项加载失败 → 控件显示 C-ERROR 行内（Tooltip 后端文案）+ 值固定 `1000`，仍可过账（后端缺省同为 `1000`）。 |
| UI-PAGE-AR-RECEIPT-007 | MUST | 存入账户币种（银行账户的 `currency`）≠ 收款币种 → MessageBar `warning` `rcpt.acctCurrencyMismatch`，**不阻止**过账（是否允许由后端裁决，OQ-BL-160）。 |
| UI-PAGE-AR-RECEIPT-008 | MUST | 自动分配（`Alt+A`）沿用现有 `fill()` 算法：`rest` = 金额（NEW；金额为空时 = 全部候选发票余额之和，即「全额收清」）或该收款未核销额（VIEW）；按候选顺序 `amt = min(余额, rest)` 依次填入，`rest ≤ 0` 停止；只填发票行、不用贷项。已有输入时先 C-CONFIRM `bl.alloc.overwrite`（T-DOC UI-TPL-DOC-055）。 |
| UI-PAGE-AR-RECEIPT-009 | MUST | 双击（或在行上按 `=`）某行的本次收款：填入 min(该行余额 − 贷项抵减, 剩余未分配)，剩余未分配 ≤ 0 时填该行余额（保留现有「双击用剩余金额结清」，原提示 `alloc.dblHint` 作为该列表头 Tooltip）。 |
| UI-PAGE-AR-RECEIPT-010 | MUST | 过账请求体（一次 `postARReceipt`）：`payment_no`、`contact_id: 客户 || undefined`、`currency`、`payment_date`、`amount`（为空时 = 分配合计，并在字段显示 hint `bl.alloc.amountFromAlloc`）、`allocations: [{ doc_id, amount: plainUnits(toUnits(v), 4) }]`（本次收款 > 0 的发票行）、`account_code`、`method`、`reference`、`memo`、`credit_applications`（BL-2）、`idempotency_key: 'ar:rcpt:' + payment_no`（现有规则）。**不再发送** `invoice_id`（由 `allocations` 取代，BL-01 §1 中后端在有 `allocations` 时忽略 `invoice_id`）。MUST NOT 先过账再逐张核销。 |
| UI-PAGE-AR-RECEIPT-011 | MUST | 过账成功：Toast `rcpt.posted`（单号、金额、币种）+ ` · ` + `alloc.allocated` `{res.Allocated}`；未分配 > 0 时追加现有 `alloc.leftAfter`；Toast 内 link「查看」→ 详情。然后：由 `?doc=` 打开的新建页 → 跳转该收款详情（`replace`，DD-BL-160）；否则表单重置（保留收款日、存入账户、方式、币种；客户、金额、参考号、备注、核销表清空；单号重新预填 UI-BL-032），焦点到客户字段。 |
| UI-PAGE-AR-RECEIPT-012 | MUST | NEW 的 footerLeft：未分配 > 0 时显示 `Info` 图标 + `rcpt.unappliedHint`（`{amt}` = 未分配）；未分配 = 0 时为空白；该行**始终占位**（高 20）。 |
| UI-PAGE-AR-RECEIPT-013 | MUST | VIEW「确认核销」：沿用现有 `submit()`：`allocate(companyID, 'ar', receipt.id, items)`，`items` = 本次核销 > 0 的行 `{ doc_id, amount: plainUnits(toUnits(v), 4) }`；可用条件沿用现有 `canSubmit`（非提交中、合计 > 0、合计 ≤ 未核销、无超额行），Disabled 原因：合计 = 0 → 现有 `alloc.reason.none`（若无则新增）；超额 → `alloc.overTotal` / `alloc.overBalance`。成功：Toast `alloc.done` + ` {合计} {币种}`；清空输入；重新加载详情与已核销列表（保留滚动）。 |
| UI-PAGE-AR-RECEIPT-014 | MUST | VIEW「撤销」：沿用现有 `remove()`：C-CONFIRM（标题现有 `alloc.removeConfirm`，正文 `{doc_no} · {金额}`，确认按钮 `alloc.remove`，danger）→ `unallocate(companyID, 'ar', a.id)` → 重新加载。 |
| UI-PAGE-AR-RECEIPT-015 | MUST | VIEW「作废」（阶段 BL-2）：已核销额 > 0 → Disabled，原因 `bl.void.hasAlloc`（「请先撤销全部核销」）；否则 C-CONFIRM（`rcpt.voidConfirm`，必填原因 C-INPUT ≤ 200 字，确认按钮 `rcpt.void`，danger，UI-TPL-DOC-035）→ `POST /ar/receipts/{id}/void { reason }` → Toast `rcpt.voided`，刷新为作废状态。后端返回 `doc.has_allocations` / `period.not_open` → MessageBar `error`（映射文案）。 |
| UI-PAGE-AR-RECEIPT-016 | MUST | `?doc=<invoiceId>`：加载该发票详情；发票不存在 / 已作废 / 余额 = 0 → MessageBar `error` `bl.err.sourceNotFound` 并按无参数打开（UI-BL-020）。发票有客户则客户字段预填且候选按该客户加载，该发票行预勾选并滚入视野（不置顶，顺序仍按 UI-PAGE-AR-RECEIPT-001）。 |

## 9. 表格列定义表

### 9.1 LIST（C-DATAGRID，服务端分页）

数据：`GET /ar/receipts?…`（BL-01 §2.1）；`rowKey = id`；默认排序 `-date`；`rowMuted = status === 'void'`。状态条（UI-TPL-DOCLIST-001）项：`bl.status.all` 全部 / `rcpt.status.unallocated` 有未核销余额（`status=unallocated`）/ `rcpt.status.allocated` 已全部核销（`status=allocated`，**需 BL-01 §2.1 增补派生值，OQ-BL-161**）/ `status.void` 已作废（`status=void`）。

| 列名称 | 顺序 | 默认宽 | 最小宽 | 最大宽 | 自适应 | 数据类型 | 编辑方式 | 对齐 | 数字格式 | 冻结 | 可见性 |
|---|---|---|---|---|---|---|---|---|---|---|---|
| `ar.receiptNo` 单号 | 1 | 120 | 120 | 120 | 固定；`sortable`（`number`） | `code`（link → 详情） | 只读 | 左 | — | 左 | 始终 |
| `ar.receiptDate` 日期 | 2 | 104 | 104 | 104 | 固定；`sortable`（`date`） | `date` | 只读 | 左 | UI-ACC-050 | — | 始终 |
| `party.customer` 客户 | 3 | — | 200 | — | flex；`sortable`（`party`） | `text`（空 → `—`） | 只读 | 左 | — | — | 始终 |
| `rcpt.account` 存入账户 | 4 | 160 | 160 | 160 | 固定 | `text`（`{账户名} · {代码}`；名称来自 UI-PAGE-AR-RECEIPT-005 的选项映射，取不到时只显示代码；历史收款无 `account_code` 时显示 `1000`） | 只读 | 左 | — | — | < 1440 隐藏 |
| `rcpt.method` 方式 | 5 | 72 | 72 | 72 | 固定 | `text`（`bl.method.*`；空 → `—`） | 只读 | 左 | — | — | < 1440 隐藏 |
| `doc.status` 状态 | 6 | 160 | 160 | 160 | 固定 | `badge`（`AllocStatusBadge`，UI-ACC-040） | 只读 | 左 | — | — | 始终 |
| `ledger.currency` 币种 | 7 | 64 | 64 | 64 | 固定 | `code` | 只读 | 左 | — | — | 仅 `totals.length > 1`（UI-TPL-DOCLIST-012） |
| `doc.amount` 金额 | 8 | 128 | 128 | — | 金额自适应；`sortable`（`total`） | `money` | 只读 | 右 | UI-ACC-001 | — | 始终 |
| `alloc.allocated` 已核销 | 9 | 128 | 128 | — | 金额自适应 | `money` | 只读 | 右 | UI-ACC-001 | — | 始终 |
| `alloc.unallocated` 未核销 | 10 | 128 | 128 | — | 金额自适应；`sortable`（`balance`） | `money`（0 显示 `0.00`） | 只读 | 右 | UI-ACC-001 | — | 始终 |

合计行（UI-TPL-DOCLIST-006）：金额列 = `totals[].total`，未核销列 = `totals[].balance`，已核销列 = 二者之差（前端 BigInt 计算）。搜索框 placeholder：`rcpt.searchPh`。

### 9.2 NEW 核销表（C-DATAGRID + 行内控件）

数据：UI-PAGE-AR-RECEIPT-001/002；`rowKey = id`；不可排序；不分页。

| 列名称 | 顺序 | 默认宽 | 最小宽 | 最大宽 | 自适应 | 数据类型 | 编辑方式 | 对齐 | 数字格式 | 冻结 | 可见性 |
|---|---|---|---|---|---|---|---|---|---|---|---|
| 勾选 | 1 | 40 | 40 | 40 | 固定 | `custom` | C-CHECKBOX | 中 | — | 左 | 始终 |
| `bl.col.number` 单号 | 2 | 120 | 120 | 120 | 固定 | `code`（link → 发票 / 贷项详情，新标签页之外的普通导航，离开前脏检查） | 只读 | 左 | — | 左 | 始终 |
| `bl.col.type` 类型 | 3 | 64 | 64 | 64 | 固定 | `text`（`doc.type.invoice` / `doc.type.credit`） | 只读 | 左 | — | — | 始终 |
| `doc.date` 日期 | 4 | 104 | 104 | 104 | 固定 | `date` | 只读 | 左 | UI-ACC-050 | — | < 1440 隐藏 |
| `doc.due` 到期日 | 5 | 104 | 104 | 104 | 固定 | `date`（空 → `—`） | 只读 | 左 | UI-ACC-050 | — | 始终 |
| `doc.status` 状态 | 6 | — | 160 | — | flex | `badge`（发票状态 + 派生「已逾期 N 天」，UI-TPL-DOCLIST-011；贷项：`credit.status.*`） | 只读 | 左 | — | — | 始终 |
| `rcpt.col.original` 原额 | 7 | 128 | 128 | — | 金额自适应 | `money`（贷项为负数，UI-ACC-002 负数规则） | 只读 | 右 | UI-ACC-001 | — | < 1280 隐藏 |
| `doc.owing` 余额 | 8 | 128 | 128 | — | 金额自适应 | `money`（贷项为负数）；有贷项抵减时下方次要文字 `rcpt.alloc.withCredit` | 只读 | 右 | UI-ACC-001 | — | 始终 |
| 本次收款 / 本次使用 | 9 | 128 | 128 | — | 金额自适应 | `custom` | C-MONEY（§8.2） | 右 | UI-ACC-001；空 = 空白 | 右 | 始终 |

合计行：单号列 `rcpt.alloc.selected`（「已选 {n} 张」），余额列 = 已勾选发票行余额合计，末列 = 发票行本次收款合计。

### 9.3 VIEW「已核销」（C-DATAGRID）

数据：现有 `listAllocations(companyID, 'ar', { payment_id })`；顺序 = 后端返回；不可排序。

| 列名称 | 顺序 | 默认宽 | 最小宽 | 最大宽 | 自适应 | 数据类型 | 编辑方式 | 对齐 | 数字格式 | 冻结 | 可见性 |
|---|---|---|---|---|---|---|---|---|---|---|---|
| `inv.no` 发票号（`doc_no`） | 1 | — | 160 | — | flex | `code`（link → 发票详情） | 只读 | 左 | — | — | 始终 |
| `doc.date` 日期（`doc_date`） | 2 | 104 | 104 | 104 | 固定 | `date` | 只读 | 左 | UI-ACC-050 | — | 始终 |
| `alloc.amount` 核销金额 | 3 | 128 | 128 | — | 金额自适应 | `money` | 只读 | 右 | UI-ACC-001 | — | 始终 |
| `rcpt.col.allocatedAt` 核销时间（`created_at`） | 4 | 144 | 144 | 144 | 固定 | `datetime`（`YYYY-MM-DD HH:mm`） | 只读 | 左 | — | — | < 1280 隐藏 |
| （操作） | 5 | 72 | 72 | 72 | 固定 | `actions`（link `alloc.remove`，`--color-error`） | — | 右 | — | 右 | 收款未作废时 |

### 9.4 VIEW「待核销单据」

列同 9.2，去掉「类型」列（只有发票），末列表头 `alloc.thisTime`；没有客户的收款按 UI-PAGE-AR-RECEIPT-003 增加「客户」列。合计行同 9.2。

### 9.5 会计分录抽屉

同 T-DOC UI-TPL-DOC-040/041。

## 10. 按钮定义表

| 按钮 | 位置 | 变体 | 文案 key | 快捷键 | 可用条件 | 确认 | 操作后 |
|---|---|---|---|---|---|---|---|
| 新建收款 | LIST PageHeader 右 | primary + `Plus` | `rcpt.new` | `Alt+N` | 始终 | — | 跳转 `/ar/receipts/new`（带当前 `?party=`，UI-TPL-DOCLIST-009） |
| 导出 | LIST PageHeader 右 | secondary + `ChevronDown` | `bl.export` | — | BL-2 起渲染 | — | UI-TPL-DOCLIST-010 |
| 按到期日自动分配 | NEW / VIEW ActionBar 左组 | secondary | `alloc.auto` | `Alt+A` | 非提交中、已选客户（VIEW：收款未作废且未核销 > 0）、有候选发票；Disabled 原因：无候选 → `alloc.noOpen`；VIEW 未核销 ≤ 0 → `status.alloc.full` | 有输入时 `bl.alloc.overwrite` | UI-PAGE-AR-RECEIPT-008 |
| 清除分配 | NEW / VIEW ActionBar 左组 | secondary | `rcpt.clearAlloc` | — | 非提交中且有勾选或输入 | 无 | 清空勾选与本次输入 |
| 清空 | NEW ActionBar 右组 | secondary | `action.clear` | — | 非提交中 | 脏时 UI-BUTTON-051 | 同 UI-PAGE-AR-RECEIPT-011 的重置（保留项相同），焦点到客户 |
| 过账收款 | NEW ActionBar 右组最右 | primary | `ar.postReceipt` | `Ctrl+Enter` | 非提交中（不因未填完禁用，UI-BUTTON-020） | 无 | 校验 → UI-PAGE-AR-RECEIPT-010/011 |
| 作废 | VIEW ActionBar 左组第一个 | secondary `danger` | `rcpt.void` | — | BL-2 起；收款 `posted`；Disabled 见 UI-PAGE-AR-RECEIPT-015 | 是（含原因） | UI-PAGE-AR-RECEIPT-015 |
| 确认核销 | VIEW ActionBar 右组最右 | primary | `alloc.confirm` | `Ctrl+Enter` | 收款 `posted` 且未核销 > 0 时渲染；可用条件 UI-PAGE-AR-RECEIPT-013 | 无 | UI-PAGE-AR-RECEIPT-013 |
| 新建收款（VIEW） | VIEW ActionBar 右组最右 | primary | `rcpt.new` | `Alt+N` | 收款已全部核销或已作废时渲染（取代「确认核销」位置，推荐下一步） | — | 跳转 `/ar/receipts/new?party=<该客户>` |
| 撤销 | VIEW「已核销」行内 | link（危险色） | `alloc.remove` | — | 非提交中且收款未作废 | 是 | UI-PAGE-AR-RECEIPT-014 |
| 更多 → 查看会计分录 | VIEW PageHeader 右 | C-MENU 项 | `bl.gl.view` | `Alt+G` | BL-2 起 | — | 打开会计分录抽屉 |
| 右侧栏开关 | NEW / VIEW PageHeader 右端（< 1440） | IconButton `PanelRight` | Tooltip `bl.aside.toggle` | `Ctrl+.` | 视口 < 1440 | — | UI-TPL-DOC-024 |

本页没有：编辑、复制、打印、删除、退款（OQ-BL-07）。

## 11. Tab 顺序及默认焦点

| 子视图 | 默认焦点 | Tab 序列 |
|---|---|---|
| LIST | SearchBox | 同 T-DOCLIST §3 |
| NEW（无参数） | 客户 | 单号 → 客户 → 收款日 → 存入账户 → 币种 → 金额 → 方式 → 参考号 → 备注 → 核销表（Current 行；行内 `Space` 勾选、`Enter` 编辑本次收款）→ ActionBar（自动分配 → 清除分配 → 清空 → 过账收款） |
| NEW（`?party=`） | 金额 | 同上 |
| NEW（`?doc=`） | 该发票行的「本次收款」 | 同上（这是对 T-DOC §7「→ 明细表第一个可编辑格」的细化：第一个有意义的格即预勾选行） |
| VIEW（未核销 > 0） | 「待核销单据」第一行本次核销 | PageHeader（返回 → 更多）→ 已核销表 → 待核销表 → ActionBar（作废 → 自动分配 → 清除分配 → 确认核销）→ 右侧栏链接 |
| VIEW（其他） | ActionBar「新建收款」 | 同上（无待核销表） |

核销表键盘：UI-TPL-DOC-056（`Space` 勾选、`Enter` 确认输入并移到下一行、`↑` `↓`、`=` 见 UI-PAGE-AR-RECEIPT-009）。金额字段 `Enter` → 焦点进入核销表第一行。`F6`：单据头 → 核销表 → ActionBar → 右侧栏。VIEW 下 `[` `]` 上一张 / 下一张（BL-00 §10）。

## 12. 用户操作流程

**流程 1：客户付款，核销到发票（最常见）**
1. 工作台 / 收款列表按 `Alt+N`，或发票详情点「登记收款」（`?doc=`）。
2. 选客户 → 币种按客户自动带出 → 输入金额 → `Enter` 进入核销表 → `Alt+A` 自动分配（或逐行 `Space` 勾选 / 输入）。
3. `Ctrl+Enter` → 校验（顺序：单号 → 收款日 → 存入账户 → 币种 → 金额格式 → 各行超额 → 金额 ≥ 分配合计）→ 有错按 UI-KEY-031 定位第一个错误 → 无错发送 UI-PAGE-AR-RECEIPT-010 请求。
4. 成功按 UI-PAGE-AR-RECEIPT-011；失败 MessageBar `error`（后端文案映射；单号冲突时焦点回单号），表单保留。

**流程 2：预收款（无发票）**：选客户、输入金额、不勾选任何行 → footerLeft 显示未分配提示 → 过账。之后在该收款详情或开票后再核销。

**流程 3：用贷项冲抵（BL-2）**：勾选贷项行与发票行，金额可为 0 → 过账即同时完成贷项核销（BL-01 §2.9）。

**流程 4：后续核销 / 撤销**：列表筛「有未核销余额」→ 打开详情 → 「待核销单据」输入 → `Ctrl+Enter`「确认核销」；已核销行「撤销」→ 确认。

**流程 5：作废（BL-2）**：先撤销全部核销 → 「作废」→ 填原因 → 确认。

## 13. 不同业务状态下的页面表现

| 状态（UI-ACC-040） | 标题徽标 | 已核销段 | 待核销段 | ActionBar |
|---|---|---|---|---|
| `posted`，未核销 = 金额 | `info` 未核销 | C-EMPTY 行内 `alloc.none` | 显示 | 作废 │ 自动分配、清除分配 … 确认核销 |
| `posted`，0 < 未核销 < 金额 | `warning` 部分核销 | 显示 | 显示 | 同上（作废 Disabled：`bl.void.hasAlloc`） |
| `posted`，未核销 ≤ 0 | `success` 已核销 | 显示 | 不渲染 | 作废（Disabled）│（无自动分配 / 清除分配）… 新建收款 |
| `void` | `neutral` 作废 | 显示（通常为空），无「撤销」列 | 不渲染 | 仅「新建收款」 |

NEW 的业务状态：未选客户（核销表空态）/ 已选客户无候选（C-EMPTY 行内 `alloc.noOpen`）/ 客户已停用（UI-BL-048）/ 账户币种不一致（UI-PAGE-AR-RECEIPT-007）/ 超信用额度不适用（收款减少余额）。

## 14. 加载、空数据及异常状态

| 情形 | 表现 |
|---|---|
| LIST 各状态 | 同 T-DOCLIST §5、UI-TPL-DOCLIST-013（空标题 `rcpt.empty`，说明 `rcpt.emptyHint`） |
| NEW 预填单号加载中 | 单号字段行内 Loading；失败留空不报错 |
| NEW 候选加载中 | 核销表 skeleton 5 行；失败 → 表内 C-ERROR 行内 + 重试 |
| NEW 存入账户选项加载失败 | UI-PAGE-AR-RECEIPT-006 |
| NEW `?doc=` 加载中 | 主按钮 Disabled（原因 `ui.loading`），单据头可用 |
| VIEW 加载 / 404 / 失败 | T-DOC §11 |
| VIEW 已核销列表加载失败 | 该段内 C-ERROR 行内 + 重试 |
| 核销 / 撤销被后端拒绝（如 `currency_mismatch`、超额） | MessageBar `error`，`lib/api.ts` 已映射文案；输入保留 |
| 403 | MessageBar `error`（OQ-15：按钮不隐藏） |

## 15. 不同窗口尺寸下的表现

| 视口宽 | LIST | NEW / VIEW |
|---|---|---|
| ≥ 1920 | 全部列 | 单据头 1 行；右侧栏并排 |
| 1440–1919 | 全部列 | 单据头 2 行（E-BL-160）；右侧栏并排 |
| 1280–1439 | 隐藏「存入账户」「方式」 | 右侧栏进抽屉；核销表隐藏「日期」 |
| 1024–1279 | 同上 + T-DOCLIST §4 | 同上 + 隐藏「原额」、「核销时间」；核销表横向滚动时勾选列、单号列、末列固定 |

宽度核对（1280，抽屉收起）：Body ≈ 1280 − 176 − 2×`--page-pad` ≈ 1080；核销表固定列 40+120+64+104+128+128 = 584 + 状态 flex ≥ 160 = 744 ≤ 1080，无横向滚动。

## 16. 与其他页面的一致性要求

- 与 P-AP-PAYMENT 完全镜像（UI-BL-001、UI-ACC-042）。
- 状态徽标与 P-AR-INVOICE 列表一致；金额格式与发票一致。
- 新建入口：工作台流程图「收款」节点 `+`、P-AR-INVOICE 详情「登记收款」（`?doc=`，`Alt+R`）、P-AR-CUSTOMER「未结单据」Tab「登记收款」与「新建」菜单（`?party=`）。
- 核销表组件与 P-AP-PAYMENT、P-AP-PAYBILLS（分组形态）共用同一实现。

## 17. 必须保留的现有功能

| # | 现有功能 | 在业务线中的位置 |
|---|---|---|
| 1 | 登记收款：收款单号、客户（可空）、收款日、金额、币种 | NEW 单据头（§8.1） |
| 2 | 候选单据规则：同币种、余额 > 0、客户相同或一方为空；按 `due||date`、单号升序 | UI-PAGE-AR-RECEIPT-001、003 |
| 3 | 按到期日自动分配（`fill()` 算法） | UI-PAGE-AR-RECEIPT-008 |
| 4 | 双击用剩余金额结清该单据 | UI-PAGE-AR-RECEIPT-009 |
| 5 | 本次合计、剩余未核销即时显示；超单据余额 / 超未核销额的提示与禁止提交（`overDoc`、`left < 0`、`canSubmit`） | §8.2、UI-PAGE-AR-RECEIPT-013 |
| 6 | 已核销明细查看与逐条撤销（带确认） | VIEW「已核销」、UI-PAGE-AR-RECEIPT-014 |
| 7 | 对任一已过账收款后续核销 | VIEW「待核销单据」 |
| 8 | 作废收款不可核销（`status === 'void'`） | §13 |
| 9 | 幂等键 `ar:rcpt:<收款单号>`；核销金额以 4 位小数字符串提交 | UI-PAGE-AR-RECEIPT-010、013 |
| 10 | 过账后 Toast 显示已核销额与剩余未核销提示（`alloc.leftAfter`） | UI-PAGE-AR-RECEIPT-011 |
| 11 | 核销状态徽标判定（`AllocStatusBadge`） | 列表、详情标题 |
| 12 | 列表搜索（单号、客户、日期、状态、金额 → 现由服务端 `q` 匹配单号、客户、参考号、备注） | LIST |

**由业务线取代**（DD-BL-02）：「发票过账后预填 `RCPT-<发票号>` 与金额」与「`applyToLast` 直接应用到刚过账发票（`invoice_id`）」→ 由发票详情「登记收款」（`?doc=`）+ 自动编号取代；「过账后有未核销余额自动打开核销面板并自动填入」→ 核销在过账前于同一页面完成；收款与发票共用 `currency` 状态（DD-030）→ 不再适用（独立页面）；左栏收款单列表 + 右栏两模式（T-ALLOC）→ LIST + VIEW；`?rcpt=` 参数 → 详情路由 `/ar/receipts/:docId`（旧参数按 UI-BL-022 重定向：`/ar?view=receipt&rcpt=<id>` → `/ar/receipts/<id>`）。

## 18. 禁止修改的内容

- 现有接口 `allocate`、`unallocate`、`listAllocations` 的调用方式与请求体；`postARReceipt` 现有字段的含义（新字段按 BL-01 §2.9 追加）。
- 候选判定、`fill()`、超额判定、`canSubmit` 的算法（可搬移文件、可改呈现）。
- `AllocStatusBadge` 判定逻辑；`lib/money.ts` 等 `lib/` 函数；幂等键规则。
- 不得在前端计算或改变任何记账结果；不得在后端能力（BL-01）上线前调用尚不存在的接口（相关控件按阶段不渲染）。

## 19. 验收标准

1. T-DOCLIST §2、T-DOC §13 中适用于收付款的条目全部通过。
2. 选客户 → 输金额 → `Enter` → `Alt+A` → `Ctrl+Enter`：全程无鼠标；网络面板只有一个 `POST …/ar/receipts`，其 `allocations` 与自动分配结果一致，`idempotency_key = ar:rcpt:<单号>`，无 `invoice_id`。
3. 金额 1,000、两张发票余额 600 / 800：自动分配结果 600 / 400；未分配 0；footerLeft 空白且不位移。
4. 金额为空、手工勾选两张发票（600 / 800）：过账请求 `amount = 1400.00`，金额字段显示 hint `bl.alloc.amountFromAlloc`。
5. 某行本次收款 > 余额：单元格 Invalid，过账被阻止，F8 定位到该格。
6. 从发票详情「登记收款」进入：客户、币种（只读）、该行勾选且本次收款 = 余额，焦点在该格；过账后跳到新收款详情，相关单据面板显示该发票。
7. 详情：部分核销的收款「确认核销」请求体与改造前 `allocate` 逐字段相同；撤销后已核销段与标题徽标即时更新。
8. 打开一张无客户的历史收款：待核销段列出所有客户的同币种未结发票，带「客户」列与 `alloc.noParty` 说明。
9. 存入账户选了 USD 银行账户而收款为 CAD：出现 warning，仍可过账。
10. 1366×768：无页面级滚动条；`Ctrl+.` 开关右侧栏；单据头 2 行。
11. 旧链接 `/c/x/ar?view=receipt` 重定向到 `/c/x/ar/receipts/new`。
12. 界面无硬编码中文；所有新文案见 §19 后附表。

### 新增文案

| key | 中文 | English |
|---|---|---|
| `rcpt.title` | 收款 | Receipts |
| `rcpt.new` | 新建收款 | New receipt |
| `rcpt.searchPh` | 单号、客户、参考号… | Number, customer, reference… |
| `rcpt.status.unallocated` | 有未核销余额 | With unallocated amount |
| `rcpt.status.allocated` | 已全部核销 | Fully allocated |
| `rcpt.empty` | 还没有收款 | No receipts yet |
| `rcpt.emptyHint` | 收到客户付款后在此登记，并核销到发票 | Record customer payments here and apply them to invoices |
| `rcpt.posted` | 收款 {no} 已过账 · {amt} {cur} | Receipt {no} posted · {amt} {cur} |
| `rcpt.account` | 存入账户 | Deposit to |
| `rcpt.cashAccount` | 现金 | Cash |
| `rcpt.acctCurrencyMismatch` | 存入账户的币种（{acct}）与收款币种（{cur}）不同，请确认 | The deposit account currency ({acct}) differs from the receipt currency ({cur}) |
| `rcpt.method` | 方式 | Method |
| `rcpt.referencePh` | 支票号 / 流水号 | Cheque or transaction no. |
| `rcpt.alloc.title` | 待核销单据 | Open documents |
| `rcpt.alloc.thisReceipt` | 本次收款 | Receive now |
| `rcpt.alloc.creditUse` | 本次使用 | Use now |
| `rcpt.alloc.withCredit` | 含贷项 {amt} | Incl. credit {amt} |
| `rcpt.alloc.selected` | 已选 {n} 张 | {n} selected |
| `rcpt.alloc.tooMany` | 仅显示最早到期的 500 张 | Showing the 500 earliest due |
| `rcpt.allocCleared` | 客户或币种已变更，分配已清空 | Customer or currency changed; allocations cleared |
| `rcpt.clearAlloc` | 清除分配 | Clear allocation |
| `rcpt.col.original` | 原额 | Original |
| `rcpt.col.allocatedAt` | 核销时间 | Allocated at |
| `rcpt.totals.amount` | 收款金额 | Receipt amount |
| `rcpt.totals.allocated` | 已分配 | Allocated |
| `rcpt.totals.credit` | 贷项抵减 | Credits applied |
| `rcpt.totals.unapplied` | 未分配 | Unapplied |
| `rcpt.unappliedHint` | 未分配的 {amt} 将作为预收款保留在收款单上，之后可继续核销 | {amt} stays on the receipt as a customer credit and can be applied later |
| `rcpt.void` | 作废收款 | Void receipt |
| `rcpt.voidConfirm` | 作废收款 {no}？将以原日期生成冲销分录。 | Void receipt {no}? A reversing entry will be posted on its original date. |
| `rcpt.voided` | 收款 {no} 已作废 | Receipt {no} voided |
| `ar.err.noRcptNo` | 请填写收款单号 | Enter a receipt number |
| `ar.err.noRcptAmount` | 请填写金额，或勾选要核销的单据 | Enter an amount or select documents to apply |
| `alloc.reason.none` | 请先输入本次核销金额 | Enter an amount to allocate first |

业务线通用 key（本页使用；若 BL 公共文案表已定义，以其为准，此处不重复定义译文的以那里为准）：`bl.status.all` 全部 / All；`bl.export` 导出 / Export；`bl.reference` 参考号 / Reference；`bl.memo` 备注 / Memo；`bl.col.number` 单号 / Number；`bl.col.type` 类型 / Type；`bl.method.cash` 现金 / Cash；`bl.method.cheque` 支票 / Cheque；`bl.method.transfer` 转账 / Transfer；`bl.method.card` 刷卡 / Card；`bl.method.other` 其他 / Other；`bl.alloc.pickParty` 先选择客户（供应商），这里会列出可核销的单据 / Select a customer (vendor) to see open documents；`bl.alloc.amountFromAlloc` 已按分配合计填入 / Filled from the allocated total；`bl.alloc.overwrite` 覆盖当前的分配？/ Replace the current allocation?；`bl.err.allocExceeds` 超过该单据可核销余额 / Exceeds the open balance；`bl.err.allocOverAmount` 分配合计超过金额 / Allocated total exceeds the amount；`bl.err.numberTaken` 单号已被使用 / Number already used；`bl.err.partyInactive` 该往来单位已停用 / This contact is inactive；`bl.err.sourceNotFound` 引用的单据不存在或不可用 / The referenced document is not available；`bl.void.hasAlloc` 请先撤销全部核销 / Remove all allocations first；`bl.gl.view` 查看会计分录 / View journal entry；`bl.aside.toggle` 显示 / 隐藏侧栏 / Toggle side panel；`doc.type.invoice`、`doc.type.credit`（BL-00 §5）。

## 附：本页登记的决策与待确认

| 编号 | 内容 |
|---|---|
| DD-BL-160 | 由 `?doc=` 打开的收款新建页过账成功后跳转收款详情（与 `?from=` 同样视为一次性动作，UI-TPL-DOC-033 的补充）。 |
| DD-BL-161 | NEW 中未选客户时核销表为空（UI-TPL-DOC-050）；「无客户时列出全部客户的未结单据」的现有行为只保留在 VIEW（历史无客户收款），因为 NEW 中先选客户才有意义且避免误核销到他人发票。 |
| DD-BL-162 | 「存入账户」选项 = 活跃银行账户（`listBankAccounts` 的 `gl_code`）+ 现金科目 `1000`；不从科目表按类型筛选（科目表没有「银行 / 现金」类型标记）。 |
| OQ-BL-160 | 存入账户的币种与收款币种不同是否允许？本期：只警告不阻止，由后端裁决。 |
| OQ-BL-161 | 列表状态条「已全部核销」需要后端在 BL-01 §2.1 增加派生状态值 `allocated`（未核销 ≤ 0 且未作废）。本期：后端提供前，状态条不渲染该项。 |
| OQ-BL-162 | `listBankAccounts` 是否应过滤掉 `is_active = false` 以外的不可收款账户（如信用卡账户）？本期：只按 `is_active` 过滤。 |
