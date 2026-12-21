# P-AP-CREDIT · 供应商贷项通知（列表 / 新建 / 详情）

**必读最小文档集合**：[AI-IMPLEMENTATION-RULES.md](../AI-IMPLEMENTATION-RULES.md) → [business-lines/BL-00-Overview.md](../business-lines/BL-00-Overview.md)（§2.3、§5、§6.5、§7、§9）→ [business-lines/BL-01-Backend-Requirements.md](../business-lines/BL-01-Backend-Requirements.md)（§2.6）→ [templates/T-DOCLIST.md](../templates/T-DOCLIST.md) → [templates/T-DOC.md](../templates/T-DOC.md) → [P-AR-CREDIT.md](P-AR-CREDIT.md)（**母版**；本文件给完整字段 / 列 / 按钮表与差异，流程与状态引用母版，UI-PAGE-006）→ [P-AP-BILL.md](P-AP-BILL.md) → 本文件。

> 新页面。子视图：**A** 列表；**B** 新建（B1 普通、B2 由账单开具 `?from=bill:<id>`、B4 复制）；**C** 详情（含会计分录抽屉、作废、核销对话框 `D-VCREDIT-APPLY`）；**D** 打印：**不适用**（BL-00 §4 未给供应商贷项打印路由；该单据由供应商开出）。

## 0. 与母版的替换表

| P-AR-CREDIT | P-AP-CREDIT |
|---|---|
| 贷项通知单 / `credit.*` | 供应商贷项通知 / `vcredit.*` |
| 客户 / C-CUSTOMER / `party.customer` | 供应商 / C-VENDOR / `party.vendor` |
| `credit.no` 贷项单号（前缀 `CN-`，`type=credit`） | `vcredit.no` 贷项单号（前缀 `VC-`，`type=vcredit`） |
| `credit.sourceInvoice` 原发票（发票） | `vcredit.sourceBill` 原账单（账单） |
| `bl.reference` 参考号 | `vcredit.vendorRef` 供应商贷项单号（同一位置、同一宽度，DD-BL-144 同理） |
| 收入科目；income + expense；兜底 `4000` | 费用科目 `ap.expenseAcct`；expense + asset；兜底 `6000` |
| `POST /ar/credits`；幂等键 `ar:cn:<号>` | `POST /ap/credits`；幂等键 `ap:vc:<号>`（DD-BL-146） |
| 会计：借收入 / 税金，贷应收控制 | 会计：借应付控制，贷费用 / 可抵扣税金（BL-01 §3） |
| D-CREDIT-APPLY → 核销到发票 | D-VCREDIT-APPLY → 核销到账单 |
| 打印 | 无 |

## 1. Page ID

`P-AP-CREDIT`（子视图：`P-AP-CREDIT-LIST`、`P-AP-CREDIT-NEW`、`P-AP-CREDIT-VIEW`；对话框 `D-VCREDIT-APPLY`）。

## 2. 页面名称

供应商贷项通知（Vendor credits）。Rail 子项 `nav.ap.credits`（新增，「供应商贷项 / Vendor credits」），`nav.group.ap` 第 7 项。标题：A `vcredit.list.title`；B `vcredit.new`；C 单号 + 徽标。

## 3. 当前源文件路径

| 子视图 | 路由 | 现有源码 | 目标源码 |
|---|---|---|---|
| A | `/c/:companyID/ap/credits` | 无 | `web/src/pages/ap/VendorCreditListPage.tsx` |
| B | `/c/:companyID/ap/credits/new`（`?party=` `?from=bill:<id>` `?copy=<id>`） | 无 | `web/src/pages/ap/VendorCreditEditPage.tsx` |
| C | `/c/:companyID/ap/credits/:docId` | 无（核销逻辑复用 `components/AllocationPanel.tsx`） | `web/src/pages/ap/VendorCreditViewPage.tsx`、`VendorCreditApplyDialog.tsx` |

## 4. 继承的页面模板

A：T-DOCLIST；B：T-DOC `NEW`；C：T-DOC `VIEW` + T-DIALOG（`D-VCREDIT-APPLY`，`lg`）。

## 5. 使用的公共组件

同 P-AR-CREDIT §5，C-CUSTOMER 换为 C-VENDOR；C 不使用打印。

## 6. 页面结构示意图

同 P-AR-CREDIT §6，名词按 §0 替换；C 的 PageHeader 无「打印」；B 第 4 位为「原账单」、第 6 位为「供应商贷项单号」。

## 7. 布局及尺寸

同 P-AR-CREDIT §7（A、B、C、对话框）。D 不适用。

## 8. 字段定义表

### 8.A 列表筛选

| 字段名称 | 所属区域 | 顺序 | 控件类型 | 宽度 | 对齐 | 默认值来源 | 必填 | 可编辑 | Tab 序 | 验证规则来源 |
|---|---|---|---|---|---|---|---|---|---|---|
| 状态条 | 状态条 | 0 | C-SEGMENTED：全部 `bl.status.all` / 未用完 `vcredit.filter.open`（`unallocated`）/ 已作废 `status.void` | 内容宽 | 左 | `?status=` | — | 是 | 1 | UI-TPL-DOCLIST-001 |
| `search.filter` 搜索（placeholder `vcredit.searchPh`） | Toolbar | 1 | C-SEARCHBOX | 280 | 左 | `?q=` | 否 | 是 | 2 | 无 |
| `bl.filter.date` 日期 | Toolbar | 2 | C-DATERANGE | 200 | 左 | 本财年 | 否 | 是 | 3 | C-DATERANGE 项 10 |
| `party.vendor` 供应商 | Toolbar | 3 | C-VENDOR | 240 | 左 | `?party=` | 否 | 是 | 4 | 无 |
| `ledger.currency` 币种 | Toolbar | 4 | C-CURRENCY（筛选形态） | 96 | 左 | `?cur=` | 否 | 是 | 5 | 无 |

### 8.B 新建：单据头

| 字段名称 | 所属区域 | 顺序 | 控件类型 | 宽度 | 对齐 | 默认值来源 | 必填 | 可编辑 | Tab 序 | 验证规则来源 |
|---|---|---|---|---|---|---|---|---|---|---|
| `vcredit.no` 贷项单号 | 单据头 | 1 | C-INPUT（`maxLength=40`，`mono`） | md | 左 | `next-number?type=vcredit` | 是 | 是 | 1 | 空 → `vcredit.err.noNo`；唯一性 → `bl.err.numberTaken` |
| `party.vendor` 供应商 | 单据头 | 2 | C-VENDOR（只列启用者） | lg | 左 | `?party=`；B2 取原账单 `vendor_id`；B4 取来源 | 否（OQ-BL-142） | B2：Read-only；其余是 | 2 | 已停用 → 清空 + `bl.err.partyInactive` |
| `doc.date` 日期 | 单据头 | 3 | C-DATEPICKER | md | 左 | `todayStr()` | 是 | 是 | 3 | 空或非法 → Invalid |
| `vcredit.sourceBill` 原账单 | 单据头 | 4 | B2：Read-only 文本（单号 link）；B1 / B4：C-COMBOBOX（所选供应商、当前币种、状态 ∈ {`posted` `partial` `paid`} 的账单，label `单号 · 账单日 · 余额`，`emptyLabel = vcredit.noSourceBill`）；未选供应商时 Disabled | md | 左 | B2：`?from=bill:<id>`；其余空 | 否 | B2：否；B1 / B4：是 | 4 | 选中即关联并触发自动核销，不改明细（DD-BL-145） |
| `ledger.currency` 币种 | 单据头 | 5 | C-CURRENCY | xs | 左 | 供应商 `currency` → 本位币；B2 / B4 取来源 | 是 | B2 或已选原账单：Read-only；其余是 | 5 | C-CURRENCY 项 10 |
| `vcredit.vendorRef` 供应商贷项单号 | 单据头 | 6 | C-INPUT（`maxLength=60`） | md | 左 | 空 | 否 | 是 | 6 | 无 |
| `bl.memo` 备注 | 单据头（独占一行） | 7 | C-INPUT（`maxLength=500`，placeholder `credit.memoPh`） | fill | 左 | 空 | 否 | 是 | 7 | 无 |

自动核销提示同 P-AR-CREDIT §8.B，key 换为 `vcredit.autoApply` / `vcredit.autoApplyNone`（`credit.autoApplyTaxNote` 复用）。

### 8.C 详情（只读）

同母版 §8.C；值 `credit_no`、`vendor_name`（link → `/ap/vendors/:id`）、`issue_date`、`source`（原账单 link → `/ap/bills/:id`）、`currency`、`vendor_ref`、`memo`。

### 8.D D-VCREDIT-APPLY

同 P-AR-CREDIT §8.D。

### 新增文案

| key | 中文 | English |
|---|---|---|
| `nav.ap.credits` | 供应商贷项 | Vendor credits |
| `vcredit.list.title` | 供应商贷项通知 | Vendor credits |
| `vcredit.new` | 新建供应商贷项 | New vendor credit |
| `vcredit.no` | 贷项单号 | Credit # |
| `vcredit.searchPh` | 单号、供应商、原账单、供应商贷项单号… | Number, vendor, bill, vendor credit #… |
| `vcredit.filter.open` | 未用完 | Unused balance |
| `vcredit.sourceBill` | 原账单 | Original bill |
| `vcredit.noSourceBill` | 不关联账单 | No bill |
| `vcredit.vendorRef` | 供应商贷项单号 | Vendor credit # |
| `vcredit.autoApply` | 过账后将自动核销到 {bill}：核销额 = 本单总计与账单余额 {bal} 中较小者；超出部分保留为供应商贷项余额。 | On posting, this will be applied to {bill} up to its balance of {bal}; any excess stays as vendor credit. |
| `vcredit.autoApplyNone` | {bill} 已结清，本单金额将全部保留为供应商贷项余额，可在详情中核销到其他账单。 | {bill} is fully paid; the whole amount stays as vendor credit and can be applied later. |
| `vcredit.post` | 过账供应商贷项 | Post vendor credit |
| `vcredit.posted` | 供应商贷项 {no} 已过账 · 总计 {total} {cur} | Vendor credit {no} posted · Total {total} {cur} |
| `vcredit.postedApplied` | 供应商贷项 {no} 已过账，已核销 {amt} 到 {bill} | Vendor credit {no} posted; {amt} applied to {bill} |
| `vcredit.manageAlloc` | 核销到账单 | Apply to bills |
| `vcredit.apply.title` | 核销供应商贷项 {no} | Apply vendor credit {no} |
| `vcredit.apply.nothing` | 请勾选要核销的账单 | Select at least one bill |
| `vcredit.voided` | 供应商贷项 {no} 已作废 | Vendor credit {no} voided |
| `vcredit.void.title` | 作废供应商贷项 {no}？ | Void vendor credit {no}? |
| `vcredit.empty` | 还没有供应商贷项 | No vendor credits yet |
| `vcredit.emptyHint` | 收到供应商的贷项通知（退货、折让）时，从账单详情「开具供应商贷项」。 | When a vendor issues a credit, use "Create vendor credit" on the bill. |
| `vcredit.err.noNo` | 请填写贷项单号 | Enter a credit number |

复用母版的 `credit.used` `credit.unused` `credit.apply.summary` `credit.allocDate` `credit.voidedAt` `credit.void.body` `credit.memoPh`、徽标 `credit.usage.*`、`alloc.*`。

## 9. 表格列定义表

### 9.A 列表

| 列名称 | 顺序 | 默认宽 | 最小宽 | 最大宽 | 自适应 | 数据类型 | 编辑方式 | 对齐 | 数字格式 | 冻结 | 可见性 |
|---|---|---|---|---|---|---|---|---|---|---|---|
| `vcredit.no` 贷项单号 | 1 | 120 | 120 | 120 | 固定，sortable | `code`（link） | 只读 | 左 | — | 左 | 始终 |
| `doc.date` 日期 | 2 | 104 | 104 | 104 | 固定，sortable | `date` | 只读 | 左 | UI-ACC-050 | — | 始终 |
| `party.vendor` 供应商 | 3 | — | 200 | — | flex，sortable | `text` | 只读 | 左 | — | — | 始终 |
| `vcredit.sourceBill` 原账单 | 4 | 120 | 120 | 120 | 固定 | `code` | 只读 | 左 | — | — | 始终 |
| `vcredit.vendorRef` 供应商贷项单号 | 5 | 140 | 140 | 140 | 固定 | `text` | 只读 | 左 | — | — | 视口宽 < 1440 时隐藏 |
| `doc.status` 状态 | 6 | 160 | 160 | 160 | 固定 | `badge`（同母版） | 只读 | 左 | — | — | 始终 |
| `ledger.currency` 币种 | 7 | 64 | 64 | 64 | 固定 | `code` | 只读 | 左 | — | — | 仅 `totals.length > 1` |
| `doc.total` 总计 | 8 | 128 | 128 | — | 金额自适应，sortable | `money` | 只读 | 右 | UI-ACC-001 | — | 始终 |
| `credit.used` 已使用 | 9 | 128 | 128 | — | 金额自适应 | `money` | 只读 | 右 | UI-ACC-001 | — | 视口宽 < 1440 时隐藏 |
| `credit.unused` 未使用 | 10 | 128 | 128 | — | 金额自适应，sortable | `money` | 只读 | 右 | UI-ACC-001 | — | 始终 |

### 9.B 新建：明细

同 P-AP-BILL §9.B 的普通列（费用科目 expense + asset、兜底 `6000`；错误 key `ap.err.lineIncomplete`）。B2 预填原账单全部行。

### 9.C 详情

同母版 §9.C。

### 9.D D-VCREDIT-APPLY

同 P-AR-CREDIT §9.D：「发票号」列换为 `ap.billNo` 账单号，「原额」列 key 换为 `ap.total`；候选 = 同供应商、同币种、余额 > 0 的账单；接口 `GET /ap/allocations?credit_id=`、`POST /ap/credits/:id/allocations`、`DELETE /ap/allocations/:aid`。

## 10. 按钮定义表

### 10.A 列表

| 按钮 | 位置 | 变体 | 文案 key | 快捷键 | 可用条件 | 确认 | 操作后 |
|---|---|---|---|---|---|---|---|
| 新建供应商贷项 | PageHeader 右最右 | primary + `Plus` | `vcredit.new` | `Alt+N` | 始终 | 无 | 跳 B（带 `?party=`） |
| 导出 | PageHeader 右 | secondary 菜单 | `bl.export` | — | BL-2 起 | 见 UI-TPL-DOCLIST-010 | CSV |
| 清除筛选 | Toolbar | link | `search.clear` | — | 筛选非默认 | 无 | 恢复默认 |

### 10.B 新建

| 按钮 | 位置 | 变体 | 文案 key | 快捷键 | 可用条件 | 确认 | 操作后 |
|---|---|---|---|---|---|---|---|
| 返回 | PageHeader 左 | link + `ArrowLeft` | `vcredit.list.title` | `Alt+←` | 始终 | 脏时确认 | 回 A |
| 清空 / 取消（B2） | ActionBar 右组 | secondary | `action.clear` / `common.cancel` | — | 非提交中 | 脏时确认 | 同母版 |
| 过账供应商贷项 | ActionBar 右组最右 | primary | `vcredit.post` | `Ctrl+Enter` | 同母版 | 无 | 同母版 §12.B 步骤 7（`vcredit.posted` / `vcredit.postedApplied`） |
| 删除行 | 表格行内 | danger-ghost 图标 | `ui.grid.deleteRow` | `Ctrl+Delete` | 非尾部空行 | 无 | UI-GRID-057 |

### 10.C 详情

| 按钮 | 位置 | 变体 | 文案 key | 快捷键 | 渲染条件 | 可用条件 / Disabled 原因 | 确认 | 操作后 |
|---|---|---|---|---|---|---|---|---|
| 复制 | PageHeader 右 1 | secondary + `Copy` | `bl.copy` | — | 全部 | — | 无 | B4 |
| 更多 | PageHeader 右 2 | secondary 菜单 | `bl.more` | — | 全部 | — | — | `bl.gl.view`（`Alt+G`）、`bl.viewParty` |
| 作废 | ActionBar 左组 | danger secondary | `bl.void` | — | 非 `void` | 已使用 > 0 → Disabled `bl.void.hasAlloc` | C-CONFIRM danger：`vcredit.void.title` / `credit.void.body`，原因必填 | `POST /ap/credits/:id/void`；Toast `vcredit.voided` |
| 核销到账单 | ActionBar 右组最右 | 未使用 > 0：primary + `ChevronRight`；= 0：secondary | `vcredit.manageAlloc` | — | 非 `void` | — | 无 | 打开 D-VCREDIT-APPLY |

### 10.D D-VCREDIT-APPLY

同 P-AR-CREDIT §10.D（「请勾选」提示用 `vcredit.apply.nothing`）。

## 11. Tab 顺序及默认焦点

同母版 §11（名词按 §0 替换）。

## 12. 用户操作流程

同母版 §12（名词按 §0 替换），差异：B2 来源为账单（`?from=bill:<id>`，状态 ∈ {`posted` `partial` `paid`}）；请求体字段：`credit_no`、`vendor_id`（与 `postAPBill` 的 `vendor_id` 同名，待后端确认，见 §16）、`currency`、`issue_date`、`vendor_ref`、`memo`、`idempotency_key: 'ap:vc:' + no`、`lines[]`、`source_id`；无打印。

## 13. 不同业务状态下的页面表现

同 P-AR-CREDIT §13（核销按钮文案 `vcredit.manageAlloc`）。

## 14. 加载、空数据及异常状态

同母版 §14：空态 `vcredit.empty` / `vcredit.emptyHint`；选择器空态 `ui.sel.noVendors`。

## 15. 不同窗口尺寸下的表现

同母版 §15（隐藏列：供应商贷项单号、已使用）。

## 16. 与其他页面的一致性要求

- 与 P-AR-CREDIT 对称（UI-ACC-042），并排截图除名词与「打印」外布局重合。
- P-AP-BILL：账单详情「开具供应商贷项」→ 本页 B2；过账后账单余额与状态由后端更新。
- P-AP-PAYMENT / P-AP-PAYBILLS：付款核销表中列出「未使用 > 0」的供应商贷项（T-DOC §8 的贷项抵减）。
- D-VCREDIT-APPLY 需登记到 T-DIALOG 实例表（`lg`，P-AP-CREDIT-VIEW），例外 E-BL-141 同母版。
- 后端缺口：BL-01 §2.6 未区分 AR / AP 请求体中往来单位字段名（AR `contact_id`、现有 AP 账单为 `vendor_id`），也未定义贷项的 `vendor_ref` 字段；本页按 `vendor_id`、`vendor_ref` 设计，待后端确认。

## 17. 必须保留的现有功能

新页面，无现有界面。沿用：C-EDITGRID 录入行为（与 P-AP-BILL 相同的列与默认值）；`AllocationPanel` 的候选与自动分配逻辑；`alloc.removeConfirm` 确认格式；`lib/money.ts` 精确运算。

## 18. 禁止修改的内容

同 P-AR-CREDIT §18（科目过滤改为 expense + asset，兜底 `6000`）。

## 19. 验收标准

1. P-AR-CREDIT §19 第 1～6、8、9 条按 §0 替换后全部通过（第 7 条打印不适用）。
2. 账单详情「开具供应商贷项」→ 过账：账单余额减少，相关单据面板出现本单；本单详情会计分录为借应付控制、贷费用 / 可抵扣税金。
3. 与 P-AR-CREDIT 并排截图：除名词与「打印」按钮外布局重合。
4. 详情无「打印」按钮；`Ctrl+P` 不被拦截。
