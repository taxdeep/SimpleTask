# P-AP-PAYBILLS · 批量付款

**必读最小文档集合**：[AI-IMPLEMENTATION-RULES.md](../AI-IMPLEMENTATION-RULES.md) → [business-lines/BL-00-Overview.md](../business-lines/BL-00-Overview.md)（§2.2、§2.3、§4、§9、§11、DD-BL-06）→ [business-lines/BL-01-Backend-Requirements.md](../business-lines/BL-01-Backend-Requirements.md)（§2.1、§2.4、§2.9、§2.16）→ [templates/T-DOC.md](../templates/T-DOC.md)（§2～§5、§8、§9、§11、§12）→ [P-AP-PAYMENT.md](P-AP-PAYMENT.md)（付款账户、方式、核销算法）→ [components/08-business-line.md](../components/08-business-line.md) → [09-Accounting-Display.md](../09-Accounting-Display.md) → 本文件。阶段 **BL-4**（依赖 BL-01 §2.16）。

## 1. Page ID

`P-AP-PAYBILLS`。路由 `/c/:id/ap/pay-bills`；可选参数 `?party=<供应商 ID>`（只预选该供应商）、`?due_to=<YYYY-MM-DD>`（到期日上限，来自 P-AP-AGING 付款计划）。本页只有一个子视图（录入），提交成功后在同一路由切换为「结果」状态（不改 URL）。

## 2. 页面名称

批量付款（Pay Bills）。key `paybills.title`（新增）：批量付款 / Pay bills。Rail 子项文案同此 key。

## 3. 当前源文件路径

无（新页面）。复用：`lib/api.ts` 的 `listBankAccounts`、`listChartAccounts`；核销表组件 `components/biz/AllocTable.tsx`（分组形态，见 §9）；付款账户选择器与 P-AP-PAYMENT 共用。新文件（建议）：`web/src/pages/ap/PayBills.tsx`。

## 4. 继承的页面模板

T-DOC `NEW`，使用 §9「批量付款变体」；核销相关规则继承 §8（UI-TPL-DOC-050～058）中与单张付款相同的部分。差异：

| 例外 | 上层规则 | 内容 | 理由 |
|---|---|---|---|
| E-BL-164 | T-DOC §2（单据头有单号、往来单位） | 单据头只有「付款日」「付款账户」「方式」「币种」「参考号」；单号与供应商在明细分组行上 | 一次生成多张付款单 |
| E-BL-165 | T-DOC §4（右侧栏） | 不渲染右侧栏；改为 Body 底部「付款汇总」条（§7） | 涉及多个供应商，单一往来单位摘要无意义 |
| E-BL-166 | 07 §5（只有表内动作需确认） | 「执行批量付款」需 C-CONFIRM（非 danger） | 一次生成多张付款单且金额大，需二次核对数量与合计 |
| E-BL-167 | UI-BL-032（前端不自增编号） | 分组行显示的「预计单号」由前端在 `next-number` 结果上按顺序递增推算，**只用于显示、不提交**；实际单号由后端分配并在结果中显示 | 让用户提交前看到将生成几张、大致编号 |

## 5. 使用的公共组件

C-PAGE、C-PANEL、C-DOCLAYOUT、C-DOCHEADER、C-FIELD、C-DATEPICKER、C-COMBOBOX（付款账户）、C-SELECT（方式）、C-CURRENCY、C-INPUT（参考号）、C-FILTERBAR、C-VENDOR（供应商筛选）、C-CHECKBOX（含三态）、C-DATAGRID（分组形态）、C-MONEY、C-BADGE、C-ACTIONBAR、C-BUTTON、C-CONFIRM、C-TOAST、C-MESSAGEBAR、C-LOADING、C-EMPTY、C-ERROR、C-TOOLTIP。

## 6. 页面结构示意图

### A. 录入

```
┌ PageHeader：← 付款  批量付款                                                              ┐
├ Toolbar：到期日至 [2026-12-27] [供应商 ▾ 全部] ☐ 只看逾期 [🔍 账单号、供应商发票号…]  23 张 ┤
├ MessageBar ──────────────────────────────────────────────────────────────────────────────┤
│┌ C-DOCLAYOUT ─────────────────────────────────────────────────────────────────────────┐│
││ 付款日*      付款账户*            方式      币种*   参考号                              ││
││ [2026-12-20] [招行 · 1010      ▾] [转账 ▾]  [CAD▾]  [BATCH-1220    ]                    ││
│├ 待付账单（按供应商分组）─────────────────────────────────────────────────────────────┤│
││ ☑ │ ▾ Bolt Supply        3 张  预计 PAY-000189      余额 4,200.00   本次付款 4,200.00   ││
││ ☑ │     BILL-0301 │ V-7781 │ 2026-11-01 │ 2026-12-01 │ [已逾期 19 天] │ 2,000 │ 2,000.00 ││
││ ☑ │     BILL-0305 │ V-7790 │ 2026-11-15 │ 2026-12-15 │ [已逾期 5 天]  │ 1,200 │ 1,200.00 ││
││ ☑ │     BILL-0311 │ V-7802 │ 2026-11-27 │ 2026-12-27 │ [未结清]       │ 1,000 │ 1,000.00 ││
││ ◐ │ ▾ Acme Paper         2 张  预计 PAY-000190      余额 1,500.00   本次付款   500.00   ││
││ ☑ │     BILL-0299 │ …                                                     │   500.00 ││
││ ☐ │     BILL-0310 │ …                                                     │          ││
││ ☐ │ ▸ Cargo Ltd          1 张  （可用贷项 300.00，本页不使用）  余额 900.00            ││
││ 合计：供应商 2 家 · 账单 4 张                                       本次付款 4,700.00   ││
│├──────────────────────────────────────────────────────────────────────────────────────┤│
││ 付款汇总：将生成 2 张付款单 · 付款账户余额 12,000.00 · 付后余额 7,300.00               ││
│└──────────────────────────────────────────────────────────────────────────────────────┘│
├ ActionBar：[全选显示的账单 Alt+A][清除选择]   2 张付款单 · 4,700.00 CAD   [执行批量付款] ┤
├ StatusBar：已选 4 张 / 共 23 张                                         CAD · FY2026 · v ┤
```

### B. 结果（提交成功后）

```
├ MessageBar（success，不可关闭）：已生成 2 张付款单，合计 4,700.00 CAD ──────────────────┤
│┌ 结果 ────────────────────────────────────────────────────────────────────────────────┐│
││ 付款单号    │ 供应商       │ 账单数 │ 金额      │ 状态                               ││
││ PAY-000189  │ Bolt Supply  │ 3      │ 4,200.00  │ [已核销]                           ││
││ PAY-000190  │ Acme Paper   │ 1      │   500.00  │ [已核销]                           ││
│└──────────────────────────────────────────────────────────────────────────────────────┘│
├ ActionBar：                                          [查看付款列表] [继续批量付款]      ┤
```

## 7. 布局及尺寸

- PageHeader、Toolbar、MessageBar、ActionBar、StatusBar：标准高度（03）。
- Toolbar（C-FILTERBAR）：到期日至 C-DATEPICKER（md）→ 供应商 C-VENDOR（`--w-xl`，空 = 全部）→「只看逾期」C-CHECKBOX → C-SEARCHBOX（宽 240，前端过滤已加载账单）→ 右侧计数。
- C-DOCLAYOUT 占满 Body，自上而下：单据头（1 行，5 个字段；1024–1279 时 2 行）→ 分组表标题条（高 28）→ 分组表（唯一滚动区，最小 8 行）→ 合计行（固定）→ 付款汇总条（高 32，`--text-sm`，左对齐，内边距 `--panel-pad`，顶部 1px 边框）。
- 不渲染右侧栏（E-BL-165）。
- 结果状态：单据头与分组表替换为一个 C-PANEL（`fill`）内的结果表；Toolbar 不渲染。

## 8. 字段定义表

### 8.1 Toolbar（筛选，不提交）

| 字段名称 | 所属区域 | 顺序 | 控件类型 | 宽度 | 对齐 | 默认值来源 | 必填 | 可编辑 | Tab 序 | 验证规则来源 |
|---|---|---|---|---|---|---|---|---|---|---|
| `paybills.dueTo` 到期日至 | Toolbar | 1 | C-DATEPICKER | md | 左 | `?due_to=`；否则今天 + 7 天 | 是 | 是 | 1 | 空 → 恢复默认 |
| `party.vendor` 供应商 | Toolbar | 2 | C-VENDOR（`emptyLabel = t('paybills.allVendors')`） | xl | 左 | `?party=`；否则空（全部） | 否 | 是 | 2 | — |
| `paybills.overdueOnly` 只看逾期 | Toolbar | 3 | C-CHECKBOX | 内容宽 | 左 | 否 | — | 是 | 3 | — |
| 搜索 | Toolbar | 4 | C-SEARCHBOX（placeholder `paybills.searchPh`） | 240 | 左 | 空 | 否 | 是 | 4 | — |

筛选变化（到期日至、供应商、币种）重新加载账单；已勾选的账单若仍在新结果中则保留勾选与金额，否则丢弃，丢弃了任何已勾选项时 Toast `info` `paybills.selectionTrimmed`。「只看逾期」与搜索只做前端过滤：被隐藏的已勾选账单**仍计入**合计与提交，StatusBar 追加 ` · 另有 {n} 张已选账单被筛选隐藏`（`paybills.hiddenSelected`）。

### 8.2 单据头（提交）

| 字段名称 | 所属区域 | 顺序 | 控件类型 | 宽度 | 对齐 | 默认值来源 | 必填 | 可编辑 | Tab 序 | 验证规则来源 |
|---|---|---|---|---|---|---|---|---|---|---|
| `ap.paymentDate` 付款日 | 单据头 | 1 | C-DATEPICKER | md | 左 | 今天 | 是 | 是 | 5 | 空 / 非法 → Invalid；期间由后端裁决 |
| `pay.account` 付款账户 | 单据头 | 2 | C-COMBOBOX（选项与默认值同 P-AP-PAYMENT §8.1；选项 hint 追加账户余额 `balance`） | lg | 左 | 同 P-AP-PAYMENT | 是 | 是 | 6 | 后端校验 |
| `rcpt.method` 方式 | 单据头 | 3 | C-SELECT（`bl.method.*`） | sm | 左 | `transfer` | 否 | 是 | 7 | — |
| `ledger.currency` 币种 | 单据头 | 4 | C-CURRENCY | xs | 左 | 付款账户为银行账户时 = 该账户币种；否则账套本位币 | 是 | 是 | 8 | 变化时重新加载账单（UI-PAGE-AP-PAYBILLS-002） |
| `bl.reference` 参考号 | 单据头 | 5 | C-INPUT（`maxLength=60`，placeholder `paybills.referencePh`「批次号，可空」） | lg | 左 | 空 | 否 | 是 | 9 | 写入每张生成的付款单 |

### 8.3 分组表行内字段

| 字段名称 | 所属区域 | 顺序 | 控件类型 | 宽度 | 对齐 | 默认值来源 | 必填 | 可编辑 | Tab 序 | 验证规则来源 |
|---|---|---|---|---|---|---|---|---|---|---|
| 分组勾选 | 分组行第 1 列 | 每组 1 个 | C-CHECKBOX 三态（全选 / 部分 ◐ / 未选） | 40 | 中 | 由子行推导 | — | 是 | 表格内 | — |
| 账单勾选 | 账单行第 1 列 | 每行 1 个 | C-CHECKBOX | 40 | 中 | 未勾（`?party=` 时该供应商在到期日范围内的账单全部预勾选） | — | 是 | 表格内 | — |
| `pay.alloc.thisPayment` 本次付款 | 账单行最后一列 | 每行 1 个 | C-MONEY（`maxDecimals=2`，不允许负数，`inGrid`） | 128 | 右 | 勾选时 = 该账单余额（全额付清） | 勾选时是 | 是 | 表格内 | > 余额 → `bl.err.allocExceeds`；勾选但为空或 0 → `paybills.err.zeroLine` |

**计入脏判断**：任一账单勾选。

### 8.4 页面规则

| 编号 | 级别 | 规则 |
|---|---|---|
| UI-PAGE-AP-PAYBILLS-001 | MUST | 账单来源：`GET /ap/bills?status=posted,partial&currency=<币种>&party=<供应商?>&sort=due&limit=500`，前端再按「到期日 ≤ 到期日至，或无到期日且账单日期 ≤ 到期日至」过滤（后端 §2.1 无到期日筛选参数，OQ-BL-164）；余额 ≤ 0 的不显示。超过 500 张 → 表尾一行 `paybills.tooMany`（「仅显示最早到期的 500 张，请缩小筛选范围」）。 |
| UI-PAGE-AP-PAYBILLS-002 | MUST | 一批只付**一种币种**（`currency` 单据头字段）；币种变化时清空全部勾选（有勾选时先 C-CONFIRM `paybills.currencyChangeConfirm`）。 |
| UI-PAGE-AP-PAYBILLS-003 | MUST | 分组：按 `vendor_id` 分组，组按供应商名称升序；组内账单按到期日（无则账单日期）升序、再按单号；没有供应商的账单归入一个「未指定供应商」组（`paybills.noVendor`），该组**不可勾选**（Tooltip `paybills.noVendorReason`：「批量付款需要指定供应商；请在付款页单独处理」）。分组行可折叠（`←` / `→`；默认展开前 20 组、其余折叠）。 |
| UI-PAGE-AP-PAYBILLS-004 | MUST | 勾选规则：勾选账单 → 本次付款 = 余额；取消勾选 → 清空；在本次付款中输入 > 0 的金额 → 自动勾选；勾选分组行 → 该组全部账单勾选且金额 = 余额（已手工改过金额的行保持其金额）；取消分组行 → 该组全部清空；部分勾选时分组复选框为 ◐。 |
| UI-PAGE-AP-PAYBILLS-005 | MUST | 分组行显示：展开图标 · 供应商名称（600）· `paybills.billCount`（「{n} 张」）· 预计单号（仅该组本次付款 > 0 时，`paybills.expectedNo`「预计 {no}」，E-BL-167）· 余额合计 · 本次付款合计（600）；该供应商有未用贷项时追加次要文字 `paybills.creditAvailable`（「可用贷项 {amt}，本页不使用」，OQ-BL-165）。 |
| UI-PAGE-AP-PAYBILLS-006 | MUST | 预计单号：页面加载时请求一次 `next-number?type=payment` 得 `N`；本次付款 > 0 的组按组的显示顺序依次显示 `N`、`N+1`…（数字部分递增、位数与前缀保持）。请求失败时不显示预计单号。预计单号 MUST NOT 放入请求体。 |
| UI-PAGE-AP-PAYBILLS-007 | MUST | 「全选显示的账单」（`Alt+A`）：勾选当前**可见**的全部账单（排除不可勾选组），金额 = 余额；「清除选择」清空全部勾选（含被筛选隐藏的）。 |
| UI-PAGE-AP-PAYBILLS-008 | MUST | 合计与汇总：合计行 = 已选供应商数、已选账单数、本次付款合计；付款汇总条 = `paybills.summary`（「将生成 {n} 张付款单」）· 付款账户余额（银行账户取 `listBankAccounts` 的 `balance`；现金科目不显示余额）· 付后余额。付后余额 < 0 → 汇总条该数字 `--color-error` + MessageBar `warning` `paybills.overdraft`，**不阻止**提交。 |
| UI-PAGE-AP-PAYBILLS-009 | MUST | 提交前校验（顺序）：付款日 → 付款账户 → 币种 → 至少一张勾选（`paybills.err.none`）→ 各行金额（超余额 / 为 0）。有错按 UI-KEY-031 定位（F8 在各错误行间跳转）。 |
| UI-PAGE-AP-PAYBILLS-010 | MUST | 「执行批量付款」：校验通过后 C-CONFIRM（E-BL-166）：标题 `paybills.confirmTitle`（「执行批量付款？」），正文 `paybills.confirmBody`（「将为 {n} 家供应商生成 {n} 张付款单，共 {m} 张账单，合计 {amt} {cur}，从「{account}」付出。」），确认按钮 `paybills.execute`，非 danger。 |
| UI-PAGE-AP-PAYBILLS-011 | MUST | 请求：一次 `POST /ap/payments/batch`（BL-01 §2.16）：`payment_date`、`account_code`、`method`、`idempotency_key`、`items[]` —— 每个本次付款合计 > 0 的供应商一项：`{ contact_id: vendor_id, currency, amount: 组合计（plainUnits(…, 4)）, allocations: [{ doc_id, amount: plainUnits(toUnits(v), 4) }], reference }`（字段名以后端为准，OQ-BL-163），**不传** `payment_no`（后端分配）。`idempotency_key = 'ap:batch:' + batchKey`，`batchKey` 为页面进入时生成的 UUID（`crypto.randomUUID()`），提交失败重试时**不变**，成功后或用户「继续批量付款」时重新生成。 |
| UI-PAGE-AP-PAYBILLS-012 | MUST | 失败（后端全部回滚）：MessageBar `error`，标题 `paybills.err.rolledBack`（「批量付款未执行，没有生成任何付款单」），正文为后端文案映射；若后端错误指明某张账单或某个供应商（错误体中的 `doc_id` / `contact_id`，以后端为准），对应账单行 / 分组行标为 Invalid 并以 Tooltip 显示错误，焦点移到第一个出错行。所有勾选与金额保留，可修改后重试。 |
| UI-PAGE-AP-PAYBILLS-013 | MUST | 成功：Toast `paybills.done`（「已生成 {n} 张付款单」）；页面切换为结果状态：MessageBar `success`（不可关闭）`paybills.resultBanner`（「已生成 {n} 张付款单，合计 {amt} {cur}」）+ 结果表（§9.2，数据取自响应）。离开页面无需确认。 |
| UI-PAGE-AP-PAYBILLS-014 | MUST | 结果状态「继续批量付款」：回到录入状态，重新加载账单（已付清的不再出现），勾选清空，付款日 / 付款账户 / 方式 / 币种保留，参考号清空，重新生成 `batchKey` 与预计单号。 |

## 9. 表格列定义表

### 9.1 分组表（C-DATAGRID 分组形态 + 行内控件）

分组行跨列显示 §8.4 UI-PAGE-AP-PAYBILLS-005 的内容，金额落在「余额」「本次付款」两列下对齐；以下为账单行的列。

| 列名称 | 顺序 | 默认宽 | 最小宽 | 最大宽 | 自适应 | 数据类型 | 编辑方式 | 对齐 | 数字格式 | 冻结 | 可见性 |
|---|---|---|---|---|---|---|---|---|---|---|---|
| 勾选 | 1 | 40 | 40 | 40 | 固定 | `custom` | C-CHECKBOX | 中 | — | 左 | 始终 |
| `ap.billNo` 账单号 | 2 | 120（分组行时该位置起为供应商名称，缩进 `--space-4`） | 120 | 120 | 固定 | `code`（link → 账单详情，离开前脏检查） | 只读 | 左 | — | 左 | 始终 |
| `bill.vendorRef` 供应商发票号 | 3 | 120 | 120 | 120 | 固定 | `text`（空 → `—`） | 只读 | 左 | — | — | < 1440 隐藏 |
| `ap.billDate` 账单日 | 4 | 104 | 104 | 104 | 固定 | `date` | 只读 | 左 | UI-ACC-050 | — | < 1280 隐藏 |
| `doc.due` 到期日 | 5 | 104 | 104 | 104 | 固定 | `date`（空 → `—`） | 只读 | 左 | UI-ACC-050 | — | 始终 |
| `doc.status` 状态 | 6 | — | 160 | — | flex | `badge`（账单状态 + 已逾期 N 天，UI-TPL-DOCLIST-011） | 只读 | 左 | — | — | 始终 |
| `doc.owing` 余额 | 7 | 128 | 128 | — | 金额自适应 | `money` | 只读 | 右 | UI-ACC-001 | — | 始终 |
| `pay.alloc.thisPayment` 本次付款 | 8 | 128 | 128 | — | 金额自适应 | `custom` | C-MONEY | 右 | UI-ACC-001；空 = 空白 | 右 | 始终 |

合计行：账单号列 `paybills.totalLine`（「供应商 {v} 家 · 账单 {b} 张」），本次付款列 = 总合计（600）。分组行背景 `--color-surface-alt`，高 `--row-h`。

### 9.2 结果表（C-DATAGRID，只读）

数据：BL-01 §2.16 响应（生成的付款单列表）；顺序 = 响应顺序。

| 列名称 | 顺序 | 默认宽 | 最小宽 | 最大宽 | 自适应 | 数据类型 | 编辑方式 | 对齐 | 数字格式 | 冻结 | 可见性 |
|---|---|---|---|---|---|---|---|---|---|---|---|
| `ap.paymentNo` 付款单号 | 1 | 120 | 120 | 120 | 固定 | `code`（link → `/ap/payments/:id`） | 只读 | 左 | — | 左 | 始终 |
| `party.vendor` 供应商 | 2 | — | 200 | — | flex | `text` | 只读 | 左 | — | — | 始终 |
| `paybills.col.billCount` 账单数 | 3 | 72 | 72 | 72 | 固定 | `number` | 只读 | 右 | 整数 | — | 始终 |
| `doc.amount` 金额 | 4 | 128 | 128 | — | 金额自适应 | `money` | 只读 | 右 | UI-ACC-001 | — | 始终 |
| `doc.status` 状态 | 5 | 160 | 160 | 160 | 固定 | `badge`（`AllocStatusBadge`） | 只读 | 左 | — | — | 始终 |

合计行：金额列合计。行 `Enter` / 双击打开付款详情。

## 10. 按钮定义表

| 按钮 | 位置 | 变体 | 文案 key | 快捷键 | 可用条件 | 确认 | 操作后 |
|---|---|---|---|---|---|---|---|
| 返回（付款） | PageHeader 左 | link + `ArrowLeft` | `pay.title` | `Alt+←` | 始终 | 脏时 UI-BUTTON-051 | `/ap/payments` |
| 全选显示的账单 | ActionBar 左组 | secondary | `paybills.selectAll` | `Alt+A` | 非提交中且有可勾选账单 | 无 | UI-PAGE-AP-PAYBILLS-007 |
| 清除选择 | ActionBar 左组 | secondary | `paybills.clearSel` | — | 非提交中且有勾选 | 无 | 清空全部勾选 |
| 执行批量付款 | ActionBar 右组最右 | primary | `paybills.execute` | `Ctrl+Enter` | 非提交中（不因未选而禁用，提交时校验） | 是（UI-PAGE-AP-PAYBILLS-010） | UI-PAGE-AP-PAYBILLS-011～013 |
| 查看付款列表 | 结果状态 ActionBar 右组 | secondary | `paybills.viewList` | — | 结果状态 | — | `/ap/payments` |
| 继续批量付款 | 结果状态 ActionBar 右组最右 | primary | `paybills.again` | `Ctrl+Enter` | 结果状态 | — | UI-PAGE-AP-PAYBILLS-014 |

ActionBar 提示区：录入状态显示 `paybills.hint`（「{n} 张付款单 · {amt} {cur}」，n = 0 时为空）。

## 11. Tab 顺序及默认焦点

- 录入：默认焦点 = 分组表第一行（有 `?party=` 时为该组第一张账单的「本次付款」）。Tab 序列：返回 → Toolbar（到期日至 → 供应商 → 只看逾期 → 搜索）→ 单据头（付款日 → 付款账户 → 方式 → 币种 → 参考号）→ 分组表（Current 行）→ ActionBar（全选 → 清除选择 → 执行批量付款）。
- 分组表键盘：`↑` `↓` 移行（分组行与账单行都可成为 Current 行）；`Space` 切换当前行勾选（分组行 = 整组）；`→` / `←` 展开 / 折叠分组；`Enter` 在账单行进入本次付款编辑，再按 `Enter` 确认并移到下一账单行；`Ctrl+Enter` 执行。
- `F6`：Toolbar → 单据头 → 分组表 → ActionBar。
- 结果状态：默认焦点「继续批量付款」；Tab：结果表 → 查看付款列表 → 继续批量付款。

## 12. 用户操作流程

1. 入口：P-AP-HUB「新建」菜单（加速键 `M`）、P-AP-PAYMENT 列表「批量付款」、P-AP-AGING 付款计划单元格双击（`?party=&due_to=`）、Rail 子项。
2. 设定到期日至（默认一周内到期）与付款账户（币种随之确定）→ 账单按供应商分组列出。
3. 逐组 `Space` 勾选或 `Alt+A` 全选；需要部分付款的账单修改本次付款。
4. 核对合计与付款汇总（付后余额）→ `Ctrl+Enter` → 确认框核对 → 确认。
5. 成功：结果表列出生成的付款单（每家供应商一张、已核销到所选账单）→ 可逐张打开或继续下一批。
6. 失败：没有生成任何付款单；按 MessageBar 与出错行修正后重试（同一幂等键）。

## 13. 不同业务状态下的页面表现

| 情形 | 表现 |
|---|---|
| 账单 `posted` / `partial`，未逾期 | 状态徽标 info / warning |
| 已逾期 | 追加「已逾期 N 天」danger 徽标 |
| 供应商已停用 | 分组行名称后 `status` neutral 徽标「已停用」；仍可勾选（停用不影响付清既有账单） |
| 无供应商账单 | UI-PAGE-AP-PAYBILLS-003：组不可勾选 |
| 有未用贷项的供应商 | 分组行次要文字（UI-PAGE-AP-PAYBILLS-005） |
| 付后余额为负 | 警告不阻止（UI-PAGE-AP-PAYBILLS-008） |
| 结果状态 | §6 B |

## 14. 加载、空数据及异常状态

| 情形 | 表现 |
|---|---|
| 首次加载 | 分组表 skeleton 8 行；单据头可用；预计单号不显示直到 `next-number` 返回 |
| 付款账户选项加载失败 | 同 P-AR-RECEIPT UI-PAGE-AR-RECEIPT-006（固定 `1000`，不显示余额） |
| 账单加载失败 | 表内 C-ERROR + 重试 |
| 无待付账单 | C-EMPTY：标题 `paybills.empty`（「到期日前没有待付的账单」），说明 `paybills.emptyHint`（「可调整到期日或供应商」），按钮「到期日延后 30 天」（把到期日至 +30 天） |
| 筛选后无可见账单 | C-EMPTY 行内 `ui.empty.filtered` + 清除筛选 |
| 提交中 | C-DOCLAYOUT `busy`；主按钮 Loading；其余 Disabled；离开页面先 C-CONFIRM `paybills.leaveWhileBusy` |
| 提交失败 | UI-PAGE-AP-PAYBILLS-012 |
| 403 | MessageBar `error` |

## 15. 不同窗口尺寸下的表现

| 视口宽 | 表现 |
|---|---|
| ≥ 1440 | 全部列；单据头 1 行 |
| 1280–1439 | 隐藏「供应商发票号」 |
| 1024–1279 | 另隐藏「账单日」；单据头 2 行（付款日、付款账户、方式 / 币种、参考号）；Toolbar 搜索框收进「更多筛选」 |

宽度核对（1024，Rail 折叠）：Body ≈ 1024 − 48 − 2×`--page-pad` ≈ 944；40 + 120 + 104 + 160 + 128 + 128 = 680 ≤ 944，无横向滚动。

## 16. 与其他页面的一致性要求

- 付款账户、方式、币种、本次付款控件与 P-AP-PAYMENT 完全相同（共用组件与 key）。
- 账单状态 / 逾期徽标与 P-AP-BILL 列表一致。
- 生成的付款单在 P-AP-PAYMENT 详情中与单笔录入的付款单无任何区别（参考号为批次号）。
- 勾选 + 本次金额的交互与 P-AR-RECEIPT / P-AP-PAYMENT 核销表一致（同一组件的分组形态）。

## 17. 必须保留的现有功能

不适用：本页为新页面，现有系统没有批量付款。需沿用的现有算法：核销金额以 `plainUnits(toUnits(v), 4)` 提交；超余额判定同现有 `overDoc`；金额计算全部用 `lib/money.ts` 的 BigInt 函数。

## 18. 禁止修改的内容

- `lib/money.ts` 等 `lib/` 函数；现有单笔付款与核销接口。
- 不得用多次调用单笔付款接口来实现批量付款（必须一次请求、全部成功或全部回滚）；后端 §2.16 上线前本页不渲染（Rail 子项、入口按钮都不渲染）。
- 不得把前端推算的预计单号提交给后端。

## 19. 验收标准

1. 选 3 家供应商共 6 张账单（其中 1 张部分付款）→ `Ctrl+Enter` → 确认：网络面板只有一个 `POST …/ap/payments/batch`，`items` 3 项，每项 `amount` = 其 `allocations` 之和，`idempotency_key` 以 `ap:batch:` 开头，无 `payment_no`。
2. 后端返回错误：MessageBar 显示「没有生成任何付款单」，勾选与金额保持；立即重试时 `idempotency_key` 与上次相同。
3. 成功后结果表显示 3 张付款单号（后端实际编号）；点任一单号打开付款详情，已核销段列出对应账单。
4. 「继续批量付款」后已付清的账单不再出现，`idempotency_key` 已变化。
5. 分组复选框三态正确；`Space` 在分组行切换整组；`←` `→` 折叠展开。
6. 只看逾期隐藏了已勾选账单：合计不变，StatusBar 提示隐藏的已选数量。
7. 付后余额为负：数字红色、MessageBar 警告，仍可提交。
8. 「未指定供应商」组不可勾选，Tooltip 给出原因。
9. 预计单号按组顺序连续显示；`next-number` 失败时不显示且不影响提交。
10. 全程可只用键盘完成；界面无硬编码中文。

### 新增文案

| key | 中文 | English |
|---|---|---|
| `paybills.title` | 批量付款 | Pay bills |
| `paybills.dueTo` | 到期日至 | Due by |
| `paybills.allVendors` | 全部供应商 | All vendors |
| `paybills.overdueOnly` | 只看逾期 | Overdue only |
| `paybills.searchPh` | 账单号、供应商发票号… | Bill no., vendor invoice no.… |
| `paybills.referencePh` | 批次号，可空 | Batch reference (optional) |
| `paybills.groupTitle` | 待付账单（按供应商分组） | Bills to pay (by vendor) |
| `paybills.billCount` | {n} 张 | {n} bills |
| `paybills.expectedNo` | 预计 {no} | Expected {no} |
| `paybills.creditAvailable` | 可用贷项 {amt}，本页不使用 | {amt} credit available (not used here) |
| `paybills.noVendor` | 未指定供应商 | No vendor |
| `paybills.noVendorReason` | 批量付款需要指定供应商；请在付款页单独处理 | Batch payments need a vendor; pay these one by one |
| `paybills.selectionTrimmed` | 部分已选账单不在新的筛选结果中，已取消选择 | Some selected bills are no longer in the list and were deselected |
| `paybills.hiddenSelected` | 另有 {n} 张已选账单被筛选隐藏 | {n} selected bills are hidden by filters |
| `paybills.currencyChangeConfirm` | 更换币种将清除当前选择，继续？ | Changing currency clears the selection. Continue? |
| `paybills.tooMany` | 仅显示最早到期的 500 张，请缩小筛选范围 | Showing the 500 earliest due; narrow the filter |
| `paybills.totalLine` | 供应商 {v} 家 · 账单 {b} 张 | {v} vendors · {b} bills |
| `paybills.summary` | 将生成 {n} 张付款单 | {n} payments will be created |
| `paybills.accountBalance` | 付款账户余额 {amt} | Account balance {amt} |
| `paybills.afterBalance` | 付后余额 {amt} | Balance after {amt} |
| `paybills.overdraft` | 付款合计超过付款账户余额 | Total exceeds the account balance |
| `paybills.hint` | {n} 张付款单 · {amt} {cur} | {n} payments · {amt} {cur} |
| `paybills.selectAll` | 全选显示的账单 | Select all shown |
| `paybills.clearSel` | 清除选择 | Clear selection |
| `paybills.execute` | 执行批量付款 | Pay selected bills |
| `paybills.confirmTitle` | 执行批量付款？ | Pay the selected bills? |
| `paybills.confirmBody` | 将为 {n} 家供应商生成 {n} 张付款单，共 {m} 张账单，合计 {amt} {cur}，从「{account}」付出。 | {n} payments for {n} vendors covering {m} bills, {amt} {cur} in total, from “{account}”. |
| `paybills.err.none` | 请至少选择一张账单 | Select at least one bill |
| `paybills.err.zeroLine` | 本次付款不能为 0 | Amount cannot be zero |
| `paybills.err.rolledBack` | 批量付款未执行，没有生成任何付款单 | Nothing was paid; no payments were created |
| `paybills.done` | 已生成 {n} 张付款单 | {n} payments created |
| `paybills.resultBanner` | 已生成 {n} 张付款单，合计 {amt} {cur} | {n} payments created, {amt} {cur} in total |
| `paybills.col.billCount` | 账单数 | Bills |
| `paybills.viewList` | 查看付款列表 | View payments |
| `paybills.again` | 继续批量付款 | New batch |
| `paybills.empty` | 到期日前没有待付的账单 | No bills due by this date |
| `paybills.emptyHint` | 可调整到期日或供应商 | Change the due date or vendor |
| `paybills.extend30` | 到期日延后 30 天 | Extend by 30 days |
| `paybills.leaveWhileBusy` | 批量付款正在提交，离开后结果仍以后端为准。确定离开？ | The batch is being submitted; the server result stands. Leave anyway? |

共用：`pay.title`、`pay.account`、`pay.alloc.thisPayment`、`rcpt.method`、`ap.billNo`、`ap.billDate`、`ap.paymentNo`、`ap.paymentDate`、`bill.vendorRef`（P-AP-BILL 定义）、`bl.*`。

## 附：本页登记的决策、例外与待确认

| 编号 | 内容 |
|---|---|
| DD-BL-163 | 批量付款一批只付一种币种（由付款账户决定默认值）。 |
| DD-BL-164 | 批量付款不使用供应商贷项（只提示可用额）；贷项抵减在单笔付款页完成。 |
| DD-BL-165 | 提交成功后在同一路由显示结果列表，而不是跳转（一次生成多张单据，没有单一详情页可去）。 |
| E-BL-164～167 | 见 §4。 |
| OQ-BL-163 | 批量付款请求中供应商字段名（`contact_id` vs 现有单笔付款的 `vendor_id`）。 |
| OQ-BL-164 | BL-01 §2.1 列表接口没有「到期日 ≤」筛选参数；本期前端过滤（受 500 张上限影响），建议后端增加 `due_to`。 |
| OQ-BL-165 | 批量付款是否需要支持贷项抵减（BL-01 §2.16 的 `items` 无 `credit_applications`）。本期不支持。 |
| OQ-BL-166 | 后端全部回滚时错误体是否能指明出错的账单 / 供应商（`doc_id` / `contact_id`）。未提供时只显示 MessageBar，不标记行。 |
