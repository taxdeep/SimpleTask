# P-AR-ORDER · 销售订单

**必读最小文档集合**：[AI-IMPLEMENTATION-RULES.md](../AI-IMPLEMENTATION-RULES.md) → [business-lines/BL-00-Overview.md](../business-lines/BL-00-Overview.md) §4、§5、§6.2、§7、§9、§10 → [business-lines/BL-01-Backend-Requirements.md](../business-lines/BL-01-Backend-Requirements.md) §2.1～§2.4、§2.7、§2.8 → [templates/T-DOCLIST.md](../templates/T-DOCLIST.md) → [templates/T-DOC.md](../templates/T-DOC.md) → [templates/T-TXN.md](../templates/T-TXN.md) → [05-Data-Grid.md](../05-Data-Grid.md) §B → [components/08-business-line.md](../components/08-business-line.md) → [09-Accounting-Display.md](../09-Accounting-Display.md) → [07-Action-System.md](../07-Action-System.md) §5～§7 → [P-AR-QUOTE.md](P-AR-QUOTE.md)（明细列与状态按钮写法的范本）→ 本文件。

阶段：BL-3。后端前置：BL-01 §2.1、§2.2、§2.3（订单 CRUD、状态迁移、转换时的 `invoiced_qty` 更新）、§2.4、§2.7、§2.8。

子视图记号：**A** 列表 `/c/:id/ar/orders`；**B** 新建 / 编辑 `/ar/orders/new`、`/ar/orders/:docId`（`EDIT`）；**C** 详情 `/ar/orders/:docId`（`VIEW`）；**D** 打印 `/ar/orders/:docId/print`。

## 1. Page ID

`P-AR-ORDER`（子视图 ID：`P-AR-ORDER-LIST`、`P-AR-ORDER-EDIT`、`P-AR-ORDER-VIEW`、`P-AR-ORDER-PRINT`）。

## 2. 页面名称

销售订单（Sales order）。Rail 子项 `nav.ar.orders`（销售订单 / Sales orders）；单据类型名 `doc.type.so`（销售订单 / Sales order）。
- A 标题：`so.list.title`
- B 标题：`NEW` → `so.new`（新建销售订单）；`EDIT` → `so.edit` + 单号
- C 标题：单号 + 状态徽标（UI-TPL-DOC-001）

## 3. 当前源文件路径

无（新页面）。实现文件：`web/src/pages/ar/OrderListPage.tsx`、`web/src/pages/ar/OrderPage.tsx`（B / C）、`web/src/pages/ar/OrderPrintPage.tsx`。明细行模块与 P-AR-QUOTE §3 所述共享模块相同（来源：`web/src/pages/ArPage.tsx` 的 `mkLine` `pasteGrid` `fillDown` `incomeOptions`）。

## 4. 继承的页面模板

- A：T-DOCLIST
- B：T-DOC `NEW` / `EDIT`（录入区继承 T-TXN）
- C：T-DOC `VIEW`
- D：T-DOC §10

## 5. 使用的公共组件

同 P-AR-QUOTE §5（C-SPLITBUTTON 不使用：本页转换目标只有一个，用 C-BUTTON，UI-TPL-DOC-036）。

## 6. 页面结构示意图

### A 列表

```
┌ PageHeader：销售订单                                       [导出 ▾] [+ 新建销售订单] ┐
├ 状态条：全部 64 │ 未完成 9 │ 部分开票 4 │ 已完成 48 │ 已取消 3                       ┤
├ Toolbar：[🔍 单号、客户、参考号…] [日期 本年 ▾] [客户 ▾] [币种 ▾] 清除筛选   64 条  ┤
├ Body ────────────────────────────────────────────────────────────────────────────┤
│ 单号 ▼    │ 日期       │ 客户         │ 交货日     │ 状态       │   总额    │ 未开票    │ 参考号  │
│ SO-000064 │ 2026-12-19 │ ACME Ltd.    │ 2027-01-05 │ [部分开票] │ 8,400.00 │ 2,100.00 │ PO-5512 │
│ …                                                                                              │
│ 合计（CAD）                                                │ 60,000.00 │ 9,300.00 │         │
├ StatusBar ───────────────────────────────────────────────────────────────────────┤
```

### B 新建 / 编辑

```
┌ PageHeader：← 销售订单  新建销售订单                                                  ┐
├ MessageBar：⚠ 超出信用额度 1,200.00 CAD（不阻止保存）                                  ┤
├ 来源：报价单 QT-000048 [已接受]          （仅由报价转换时）                              ┤
│ 订单号*     客户*                 日期*     交货日     币种*   参考号（客户采购单号）  │ 右侧栏：客户摘要 │
│ 备注 [                                                         ]                    │               │
│ # │ 收入科目 │ 说明 │ 数量 │ 单价 │ 税码 │ 税额 │ 金额 │ 🗑                         │               │
│ 小计 · 税额 · 总计                                                                     │               │
├ ActionBar：                                      [清空] [保存]                        ┤
```

### C 详情

```
┌ PageHeader：← 销售订单  SO-000064 [部分开票]                    [复制] [打印] [▤]    ┐
│ 订单号 │ 客户 │ 日期 │ 交货日 │ 币种 │ 参考号（只读）                                │ 客户摘要 │
│ # │ 收入科目 │ 说明 │ 数量 │ 单价 │ 税码 │ 税额 │ 金额 │ 已开票 │ 剩余 │             │ 相关单据 │
│ 1 │ 4000     │ 设备 │   10 │ …    │      │      │ …    │      6 │    4 │             │ ↑ QT-48  │
│                                                                                       │ ↓ INV-210 │
├ ActionBar：[手动关闭]                                            [转为发票 ›]         ┤
```

## 7. 布局及尺寸

- A：T-DOCLIST §1～§2；状态条 5 项。
- B / C：T-DOC §2～§4；单据头 6 字段 + 备注整行，宽度档位同 P-AR-QUOTE §7（「交货日」md 替代「有效期至」）。
- C 明细：在 B 的列之后（原「删除」列位置及其右侧）追加只读列「已开票」「剩余」，左侧各列位置与 B 相同（UI-TPL-DOC-005「列不跳动」）。
- C-TOTALS：三行（小计、税额、总计）；订单不过账，无已收 / 余额。C 中 footerLeft 在「创建于…」之后追加 `so.invoicedSummary`「已开票 {invoiced} / 总计 {total}」（金额按行 `已开票数量 × 单价` 求和，前端 BigInt；不含税，见 §16 依赖 ③）。

## 8. 字段定义表

### A 列表筛选

同 P-AR-QUOTE §8 A（搜索 placeholder `so.list.searchPh`），状态条各项：

| 项 | `?status=` 值 | 文案 key | 计数来源 |
|---|---|---|---|
| 全部 | （空） | `bl.status.all` | `total_count` |
| 未完成 | `open` | `so.status.open` | `status_counts.open` |
| 部分开票 | `partial` | `so.status.partial` | `status_counts.partial` |
| 已完成 | `closed` | `so.status.closed` | `status_counts.closed` |
| 已取消 | `cancelled` | `so.status.cancelled` | `status_counts.cancelled` |

### B 新建 / 编辑

| 字段名称 | 所属区域 | 顺序 | 控件类型 | 宽度 | 对齐 | 默认值来源 | 必填 | 可编辑 | Tab 序 | 验证规则来源 |
|---|---|---|---|---|---|---|---|---|---|---|
| `so.no` 订单号 | 单据头 | 1 | C-INPUT（`maxLength=40`，`mono`） | md | 左 | `NEW`：`GET /ar/next-number?type=so`（UI-BL-030）；`EDIT`：现值 | 是 | 是 | 1 | 空 → `so.err.noNumber`；唯一 → 后端（UI-BL-031） |
| `party.customer` 客户 | 单据头 | 2 | C-CUSTOMER | xl | 左 | `?party=`；`?from=quote:` → 报价客户；`?copy=` → 来源订单客户 | 是 | 是；由报价转换时 **Read-only**（UI-PAGE-AR-ORDER-002） | 2 | 空 → `so.err.noCustomer`（UI-PAGE-AR-ORDER-001）；停用 → UI-BL-048 |
| `doc.date` 日期 | 单据头 | 3 | C-DATEPICKER | md | 左 | `todayStr()`（转换、复制时也为今天）；`EDIT`：现值 | 是 | 是 | 3 | 空或非法 → Invalid |
| `so.deliveryDate` 交货日 | 单据头 | 4 | C-DATEPICKER | md | 左 | 空（无自动计算） | 否 | 是 | 4 | 早于日期 → `so.err.deliveryBeforeDate`（UI-PAGE-AR-ORDER-003） |
| `ledger.currency` 币种 | 单据头 | 5 | C-CURRENCY | xs | 左 | 客户币种 → 本位币（UI-BL-050）；`?from=` → 来源币种 | 是 | 是；`?from=` 时 Read-only（UI-BL-047） | 5 | C-CURRENCY 项 10 |
| `bl.reference` 参考号 | 单据头 | 6 | C-INPUT（`maxLength=60`，placeholder `so.referencePh`「客户采购单号」） | lg | 左 | `?from=quote:` → 报价参考号；否则空 | 否 | 是 | 6 | 无 |
| `bl.memo` 备注 | 单据头第 2 行 | 7 | C-INPUT（`maxLength=500`） | fill | 左 | `?from=` / `?copy=` → 来源备注；否则空 | 否 | 是 | 7 | `maxLength` |

**计入脏判断的字段**：`NEW` —— 客户（非预填时）、交货日、参考号、备注、任一非空明细行；由 `?from=` 打开时整张单据从打开起视为脏（离开前需确认，避免误丢转换内容）；`EDIT` —— 任一与加载值不同。

### C 详情

单据头只读，顺序同 B；交货日为空显示 `—`；客户名 link → 360。

### 本页规则

| 编号 | 级别 | 规则 |
|---|---|---|
| UI-PAGE-AR-ORDER-001 | MUST | 客户必填（与报价同理）。 |
| UI-PAGE-AR-ORDER-002 | MUST | 由报价转换（`?from=quote:<id>`）时：客户、币种 Read-only（UI-BL-047；客户也锁定，因为来源状态更新以同一客户为前提）；明细全部预填且可改、可删、可加行；来源行显示（UI-TPL-DOC-003）；保存体带 `source_type='quote'`、`source_id`（UI-BL-043）；保存成功 → 跳转新订单详情（UI-TPL-DOC-034）。 |
| UI-PAGE-AR-ORDER-003 | MUST | 交货日 < 日期 → `so.err.deliveryBeforeDate`，阻止保存。 |
| UI-PAGE-AR-ORDER-004 | MUST | 信用额度提示（UI-BL-052）：客户摘要返回 `credit_limit` 非空且 `balance + 本单总计 > credit_limit` 时，MessageBar `warning` 常驻显示 `bl.credit.over`（超出金额 = 差额，币种 = 客户币种）；本单总计取税额预览的 `total`，预览不可用时取小计。条件消失时自动移除。不阻止保存；不弹确认。客户币种 ≠ 单据币种时不做此检查（无法比较，见 OQ-BL-123）。 |
| UI-PAGE-AR-ORDER-005 | MUST | `EDIT` 只允许在 `open` 进入；`partial` 及之后不可编辑（BL-00 §6.2）。后端返回 409 `order.locked`（例如他人刚开过票）→ MessageBar `error` `so.err.locked`，回到 `VIEW` 并重新加载。 |
| UI-PAGE-AR-ORDER-006 | MUST | 「剩余」= `qty − invoiced_qty`（BigInt，`plainUnits` 显示，UI-ACC-005）；剩余 = 0 的行在 C 中整行文字 `--color-text-muted`。 |

### 新增文案

| key | 中文 | English |
|---|---|---|
| `nav.ar.orders` | 销售订单 | Sales orders |
| `doc.type.so` | 销售订单 | Sales order |
| `so.list.title` | 销售订单 | Sales orders |
| `so.list.searchPh` | 单号、客户、参考号… | Number, customer, reference… |
| `so.new` | 新建销售订单 | New sales order |
| `so.edit` | 编辑销售订单 | Edit sales order |
| `so.no` | 订单号 | Order # |
| `so.deliveryDate` | 交货日 | Delivery date |
| `so.referencePh` | 客户采购单号 | Customer PO # |
| `so.status.open` | 未完成 | Open |
| `so.status.partial` | 部分开票 | Partially invoiced |
| `so.status.closed` | 已完成 | Closed |
| `so.status.cancelled` | 已取消 | Cancelled |
| `so.col.uninvoiced` | 未开票 | Uninvoiced |
| `so.col.invoicedQty` | 已开票 | Invoiced |
| `so.col.remainingQty` | 剩余 | Remaining |
| `so.invoicedSummary` | 已开票 {invoiced} / 总计 {total}（不含税） | Invoiced {invoiced} of {total} (before tax) |
| `so.empty` | 还没有销售订单 | No sales orders yet |
| `so.emptyHint` | 销售订单不记账；可分批转为发票 | Sales orders do not post; they can be invoiced in parts |
| `so.err.noNumber` | 请填写订单号 | Enter an order number |
| `so.err.noCustomer` | 请选择客户 | Select a customer |
| `so.err.deliveryBeforeDate` | 交货日不能早于订单日期 | Delivery date cannot be before the order date |
| `so.err.locked` | 该订单已开票，不能再修改 | This order has been invoiced and can no longer be edited |
| `so.err.badTransition` | 订单状态已变化，请刷新后重试 | The order's status has changed. Refresh and try again. |
| `so.toInvoice` | 转为发票 | Convert to invoice |
| `so.cancel` | 取消订单 | Cancel order |
| `so.cancelConfirm` | 取消订单 {no}？取消后不能再开票。 | Cancel order {no}? It can no longer be invoiced. |
| `so.close` | 手动关闭 | Close order |
| `so.closeConfirm` | 关闭订单 {no}？剩余 {n} 行未开票的数量将不再开票。 | Close order {no}? The remaining quantities on {n} lines will not be invoiced. |
| `so.saved` | 销售订单 {no} 已保存 | Sales order {no} saved |
| `so.toast.status` | 销售订单 {no}：{status} | Sales order {no}: {status} |
| `so.closedHint` | 订单已完成 | This order is closed |
| `so.cancelledHint` | 订单已取消 | This order is cancelled |
| `so.print.shipTo` | 送货至 | Ship to |
| `so.print.billTo` | 客户 | Customer |
| `bl.credit.over` | 该客户余额加本单将超出信用额度 {amount} {cur}（不阻止保存） | The customer's balance plus this document exceeds the credit limit by {amount} {cur} (saving is still allowed) |

`bl.*` 通用 key 与 P-AR-QUOTE §8 末段相同（以 BL-00 主线登记为准）。

## 9. 表格列定义表

### A 列表（默认排序 `-date`）

| 列名称 | 顺序 | 默认宽 | 最小宽 | 最大宽 | 自适应 | 数据类型 | 编辑方式 | 对齐 | 数字格式 | 冻结 | 可见性 |
|---|---|---|---|---|---|---|---|---|---|---|---|
| `so.no` 订单号 | 1 | 120 | 120 | 120 | 固定，sortable（`number`） | `text`（`mono`，link） | 只读 | 左 | — | 左（1024–1279） | 始终 |
| `doc.date` 日期 | 2 | 104 | 104 | 104 | 固定，sortable（`date`） | `date` | 只读 | 左 | UI-ACC-007 | — | 始终 |
| `party.customer` 客户 | 3 | — | 200 | — | flex，sortable（`party`） | `text` | 只读 | 左 | — | — | 始终 |
| `so.deliveryDate` 交货日 | 4 | 104 | 104 | 104 | 固定，sortable（`due`） | `date`（空 → 空白） | 只读 | 左 | UI-ACC-007 | — | 始终 |
| `doc.status` 状态 | 5 | 160 | 160 | 160 | 固定 | `badge` | 只读 | 左 | — | — | 始终 |
| `ledger.currency` 币种 | 6 | 64 | 64 | 64 | 固定 | `text` | 只读 | 左 | — | — | 仅 `totals.length > 1` |
| `doc.total` 总额 | 7 | 128 | 128 | — | 金额自适应，sortable（`total`） | `money` | 只读 | 右 | UI-ACC-001 | — | 始终 |
| `so.col.uninvoiced` 未开票 | 8 | 128 | 128 | — | 金额自适应，sortable（`balance`） | `money`（后端字段 `uninvoiced`，见 §16 依赖 ①；`cancelled` / `closed` 行显示空白） | 只读 | 右 | UI-ACC-001、UI-ACC-003 | — | 始终 |
| `bl.reference` 参考号 | 9 | 140 | 140 | 140 | 固定 | `text` | 只读 | 左 | — | — | 视口宽 < 1440 时隐藏 |

合计行：「总额」= `totals[].total`；「未开票」= `totals[].balance`（后端以 `uninvoiced` 填入 `balance` 槽位，见 §16 依赖 ①）。

### B 新建 / 编辑（C-EDITGRID）

与 P-AR-QUOTE §9 B **完全相同**（列 0～8：行号、收入科目、说明、数量、单价、税码、税额、金额、删除；同宽同编辑器同默认值同校验）。由报价转换时预填行的 `account`、`description`、`qty`、`unit_price`、`tax` 取自报价行。

### C 详情（C-DATAGRID 只读）

| 列名称 | 顺序 | 默认宽 | 最小宽 | 最大宽 | 自适应 | 数据类型 | 编辑方式 | 对齐 | 数字格式 | 冻结 | 可见性 |
|---|---|---|---|---|---|---|---|---|---|---|---|
| （行号） | 0 | 36 | 36 | 36 | 固定 | — | 只读 | 中 | — | 左 | 始终 |
| `ar.incomeAcct` 收入科目 | 1 | 220 | 220 | 220 | 固定 | `account`（显示 `代码 · 名称`） | 只读 | 左 | — | — | 始终 |
| `ar.desc` 说明 | 2 | — | 160 | — | flex | `text` | 只读 | 左 | — | — | 始终 |
| `doc.qty` 数量 | 3 | 72 | 72 | 72 | 固定 | `qty` | 只读 | 右 | UI-ACC-005 | — | 始终 |
| `doc.price` 单价 | 4 | 112 | 112 | — | 金额自适应 | `money` | 只读 | 右 | UI-ACC-005 | — | 始终 |
| `doc.tax` 税码 | 5 | 140 | 140 | 140 | 固定 | `tax` | 只读 | 左 | — | — | 始终 |
| `doc.taxAmount` 税额 | 6 | 104 | 104 | — | 金额自适应 | `money`（详情 `lines[].tax_amount`） | 只读 | 右 | UI-ACC-001 | — | 始终 |
| `doc.amount` 金额 | 7 | 120 | 120 | — | 金额自适应 | `money` | 只读 | 右 | UI-ACC-001 | — | 始终 |
| `so.col.invoicedQty` 已开票 | 8 | 72 | 72 | 72 | 固定 | `qty`（`invoiced_qty`） | 只读 | 右 | UI-ACC-005；0 → 空白（UI-ACC-003） | — | 始终 |
| `so.col.remainingQty` 剩余 | 9 | 72 | 72 | 72 | 固定 | `qty`（计算 UI-PAGE-AR-ORDER-006） | 计算 | 右 | UI-ACC-005；0 → 空白 | — | 状态为 `cancelled` 时隐藏 |

合计行：同 P-AR-QUOTE（税额、金额两列）；「已开票」「剩余」列合计不显示（不同行的数量不可相加）。

## 10. 按钮定义表

### A 列表

| 按钮 | 位置 | 变体 | 文案 key | 快捷键 | 可用条件 | 确认 | 操作后 |
|---|---|---|---|---|---|---|---|
| 新建销售订单 | PageHeader 右组最右 | primary + `Plus` | `so.new` | `Alt+N` | 始终 | 无 | `/ar/orders/new`（带 `?party=`） |
| 导出 | PageHeader 右组 | secondary + `ChevronDown` | `bl.export` | — | BL-2 起 | UI-TPL-DOCLIST-010 | 同左 |
| 清除筛选 | Toolbar | link | `search.clear` | — | 任一筛选非默认 | 无 | 恢复默认 |

### B 新建 / 编辑

与 P-AR-QUOTE §10 B 相同（保存 `common.save` `Ctrl+S` / `Ctrl+Enter`；`NEW` 清空、`EDIT` 取消；删除行；返回列表），差异：保存调用 `POST /ar/orders` / `PUT /ar/orders/:id`；成功 Toast `so.saved`；由 `?from=quote:` 打开时「清空」**不渲染**（清空会丢失来源关联；要放弃转换请用返回）。

### C 详情 —— 按钮全集与顺序

PageHeader 右组：复制（`bl.copy`，→ `/ar/orders/new?copy=:docId`）→ 打印（`bl.print`，`Ctrl+P`，E-BL-06）→ 右侧栏开关（< 1440，`Ctrl+.`）。「更多」菜单无项，不渲染。

ActionBar（某状态下不允许的按钮**不渲染**）：

| 序号 | 按钮 | 组 | 变体 | 文案 key | 快捷键 | open | partial | closed | cancelled | 确认 | 操作后 |
|---|---|---|---|---|---|---|---|---|---|---|---|
| L1 | 取消订单 | 左 | danger secondary | `so.cancel` | — | ✓ | — | — | — | C-CONFIRM danger `so.cancelConfirm` | `POST /ar/orders/:id/status {to:'cancelled'}` → 刷新，Toast `so.toast.status` |
| L2 | 手动关闭 | 左 | secondary（非 danger：不删除数据，但不可逆） | `so.close` | — | — | ✓ | — | — | C-CONFIRM（非 danger）`so.closeConfirm`（`{n}` = 剩余 > 0 的行数） | `POST …/status {to:'closed'}` → 刷新，Toast |
| R1 | 编辑 | 右 | secondary + `Pencil` | `action.edit` | `F2`（焦点不在输入框） | ✓ | — | — | — | 无 | 进入 `EDIT` |
| R2 | 转为发票 | 右 | **primary** + 尾图标 `ChevronRight`（推荐下一步） | `so.toInvoice` | `Alt+C`（单一目标时直接执行，UI-TPL-DOC-036） | ✓ | ✓ | — | — | 无 | 跳转 `/ar/invoices/new?from=order:<docId>`（UI-BL-040） |

各状态实际渲染：
- `open`：[取消订单] ……… [编辑] [**转为发票 ›**]
- `partial`：[手动关闭] ……… [**转为发票 ›**]
- `closed`：两组为空；提示区 `so.closedHint`
- `cancelled`：两组为空；提示区 `so.cancelledHint`

「转为发票」的可用条件即状态 ∈ {`open`, `partial`}（这两种状态下必有剩余数量 > 0 的行，由后端状态机保证）；不存在需要 Disabled 的临时条件。

确认框登记：「取消订单」「手动关闭」需补登到 07 §5（由主线补登）。

## 11. Tab 顺序及默认焦点

- A：同 T-DOCLIST §3。
- B `NEW`：默认焦点客户；`?party=` 打开 → 明细第一格；`?from=quote:` 打开 → 交货日（客户、币种已锁定，交货日是唯一需要补填的头字段）。顺序：订单号 → 客户 → 日期 → 交货日 → 币种 → 参考号 → 备注 → 表格 → 清空 → 保存（Read-only 字段仍在 Tab 序列中，UI-CMP-005）。
- B `EDIT`：默认焦点订单号；末尾 取消 → 保存。
- C：默认焦点推荐下一步（`open` / `partial`：转为发票；`closed` / `cancelled`：明细表）。`F2` 编辑（仅 `open`）；`[` `]` 上一张 / 下一张。

## 12. 用户操作流程

**A**：同 P-AR-QUOTE §12 A（接口 `GET /ar/orders`）。

**B 新建**
1. 进入：并行请求 编号、科目、税码、客户、应收设置；`?from=quote:<id>` → 报价详情（报价状态 ≠ `accepted` → MessageBar `error` `bl.err.sourceNotFound`，按空白新建打开；客户已停用 → UI-BL-048）；`?copy=` → 订单详情。
2. 选客户 → UI-BL-050 默认值；右侧栏客户摘要；信用额度检查 UI-PAGE-AR-ORDER-004。
3. 明细录入、税额预览：同 P-AR-QUOTE §12 B 3。
4. 保存校验顺序：订单号 → 客户 → 日期 → 交货日 → 表格格式 → 行业务（`ar.err.lineIncomplete`）→ 至少一行。
5. `POST /ar/orders`，体：`{ so_no, contact_id, currency, issue_date, delivery_date, reference, memo, source_type?, source_id?, lines[]: { account_code, description, qty || '1', unit_price || '0', tax_code_id || undefined } }`。状态由后端置为 `open`；来源报价由后端置为 `converted`。
6. 成功 → 跳转详情（UI-TPL-DOC-034）。

**B 编辑**：仅 `open`；`PUT /ar/orders/:id`（体同上，不含 `source_*`，含 `version`）；409 `order.locked` → UI-PAGE-AR-ORDER-005。

**C 详情**
1. `GET /ar/orders/:id`（含 `lines[].invoiced_qty`、`source`、`derived`）；右侧栏客户摘要。
2. 转为发票 → 发票新建页（转入侧规则见 §16）。发票过账成功后发票页跳到发票详情（UI-TPL-DOC-033）；回到本订单时重新加载，状态与「已开票」列更新。
3. 取消 / 关闭 → 状态迁移；409 `quote.bad_transition` 同类错误（`order.bad_transition`）→ MessageBar `so.err.badTransition` + 重新加载。

## 13. 不同业务状态下的页面表现

### 状态徽标

| 状态 | tone | 文案 key |
|---|---|---|
| `open` | info | `so.status.open` |
| `partial` | warning | `so.status.partial` |
| `closed` | success | `so.status.closed` |
| `cancelled` | neutral | `so.status.cancelled` |

（09 UI-ACC-040 补登业务线部分后以 09 为准，两者 MUST 一致。）

### C 各状态

| 状态 | 明细 | ActionBar | 相关单据 |
|---|---|---|---|
| `open` | 「已开票」全为空白，「剩余」= 数量 | §10 open | 来源报价（若有） |
| `partial` | 部分行剩余 > 0 | §10 partial | 来源报价 + 派生发票（每张：单号、状态、金额） |
| `closed` | 剩余可能 > 0（手动关闭时）或全为 0 | 空 + `so.closedHint` | 同上 |
| `cancelled` | 「剩余」列隐藏 | 空 + `so.cancelledHint` | 来源报价 |

### D 打印版式（与 UI-TPL-DOC-071 的差异）

| 项 | 规则 |
|---|---|
| 单据类型名 | `doc.type.so` |
| 右上信息 | 单号、日期、交货日（为空不显示该行）、参考号（客户采购单号，为空不显示） |
| 往来单位块 | 左：`so.print.billTo` 客户名称、联系人、地址；右：`so.print.shipTo` 送货地址（为空不显示） |
| 明细 | 说明、数量、单价、税码、金额（不打印已开票 / 剩余） |
| 合计块 | 小计、税额、总计；无已收、余额 |
| 水印 | `cancelled` → 水印 `so.status.cancelled` |

## 14. 加载、空数据及异常状态

同 P-AR-QUOTE §14，名词替换（报价单 → 销售订单，`quote.*` → `so.*`），另加：

| 情形 | 表现 |
|---|---|
| `?from=quote:` 的报价不是 `accepted`（例如已被他人转换） | MessageBar `error` `bl.err.sourceNotFound`；按空白新建打开（不预填） |
| 客户摘要请求失败 | 右侧栏摘要面板 C-ERROR 行内 + 重试；信用额度检查跳过（不显示警告） |
| `EDIT` 保存 409 `order.locked` | UI-PAGE-AR-ORDER-005 |

## 15. 不同窗口尺寸下的表现

- A：T-DOCLIST §4；1280–1439 隐藏「参考号」。
- B：同 P-AR-QUOTE §15。
- C：明细列最小宽之和 = 36+220+160+72+112+140+104+120+72+72 = 1108px；视口 < 1280（Body 可用约 1208px，右侧栏已进抽屉）时 1280 宽无横向滚动；1024 宽出现横向滚动，行号列固定。

## 16. 与其他页面的一致性要求

1. 明细列（B）与 P-AR-QUOTE、P-AR-INVOICE、P-AR-CREDIT 相同；与 P-AP-ORDER 对称（UI-PAGE-006）。
2. **报价 → 订单（转入侧，本页负责）**：见 UI-PAGE-AR-ORDER-002。
3. **订单 → 发票（转出侧本页负责，转入侧 P-AR-INVOICE 负责）**，两页约定如下：
   - 本页只负责：在 `open` / `partial` 渲染「转为发票」，跳转 `/ar/invoices/new?from=order:<docId>`，不发任何请求。
   - 发票页负责（UI-BL-042）：读取订单详情；只预填剩余数量 > 0 的行；明细表中「数量」列替换为可编辑的「本次开票数量」（默认 = 剩余），并增加只读列「订单数量」「已开票」；本次开票数量 > 剩余 → 单元格错误 `bl.err.qtyExceeds`；= 0 的行提交时忽略；每行提交 `source_line_id` = 订单行 `id`；请求体带 `source_type` 与 `source_id`；客户、币种 Read-only；到期日按客户账期计算；过账成功后跳转发票详情。
   - `source_type` 的取值：本页约定为单据类型码 `so`（BL-00 §5），而 URL 中写 `order`（BL-00 UI-BL-020）。两者不同，发票页与后端须按此对应（该不一致已提交主线确认）。
   - 订单行上的单价、税码、说明在发票中是否允许修改、发票中是否允许追加订单外的行：待确认（OQ-BL-122）。本期处理：允许修改单价 / 税码 / 说明（发票是法律单据，以发票为准）；允许追加行，追加行无 `source_line_id`，不影响订单进度。
4. 后端依赖：①列表项字段 `uninvoiced`（未开票金额，不含税）及其在 `totals` 中的合计 —— BL-01 §2.1 未列 ②详情 `lines[].id`、`lines[].invoiced_qty`（§2.3 已列 `invoiced_qty`，`id` 在 §2.2）③已开票金额的口径（含税或不含税）未定义 —— 本页按不含税（`invoiced_qty × unit_price`）计算显示，待后端确认（OQ-BL-124）。

本页待确认事项（由主线登记到 14 / BL-00 §13）：

| 编号 | 问题 | 本期处理 |
|---|---|---|
| OQ-BL-122 | 由订单（采购订单）转入的发票（账单）中，订单行的单价 / 税码 / 说明能否修改？能否追加订单外的行？ | 允许修改；允许追加（无 `source_line_id`，不影响订单进度） |
| OQ-BL-123 | 客户币种与单据币种不同时，信用额度如何比较？ | 不比较，不显示超额警告 |
| OQ-BL-124 | 订单的「已开票 / 未开票金额」按含税还是不含税计算？ | 不含税（`数量 × 单价`）；列表「未开票」以后端返回为准 |

## 17. 必须保留的现有功能

新页面，无现有功能。明细表继承现有发票明细的行为，同 P-AR-QUOTE §17。

## 18. 禁止修改的内容

同 P-AR-QUOTE §18；另：订单状态（含部分开票、已完成）的推进只由后端在发票过账时完成，前端 MUST NOT 自行调用状态接口模拟。

## 19. 验收标准

1. T-DOCLIST、T-DOC 验收项全部通过。
2. 报价（`accepted`）→ 转为销售订单：客户、币种只读，来源行显示报价单号；保存后跳转订单详情，状态「未完成」，「相关单据」来源组显示该报价；报价状态变为「已转换」。
3. `open` 订单可 `F2` 编辑并保存；开出一张部分数量的发票后，订单变为「部分开票」，「已开票」「剩余」列正确，「编辑」按钮不再渲染。
4. 订单 10 件：第一次开票 6 件、第二次发票页默认带出 4 件；第二次填 5 件 → 单元格错误，不能过账；填 4 件过账后订单变为「已完成」，ActionBar 为空。
5. `partial` 订单「手动关闭」：确认框显示剩余行数；关闭后状态「已完成」，剩余数量仍显示。
6. `open` 订单「取消订单」：确认后状态「已取消」，「剩余」列隐藏，打印有「已取消」水印。
7. 客户信用额度 10,000、余额 9,000，录入总计 2,000 的订单 → 出现超额警告（1,000），仍可保存。
8. 各状态 ActionBar 渲染顺序与 §10 一致。
9. 列表「未开票」合计 = 全部筛选结果之和（翻到第 2 页前后合计不变）。
10. 切换 EN 无中文残留。
