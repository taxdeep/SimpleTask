# P-AP-ORDER · 采购订单

**必读最小文档集合**：[AI-IMPLEMENTATION-RULES.md](../AI-IMPLEMENTATION-RULES.md) → [business-lines/BL-00-Overview.md](../business-lines/BL-00-Overview.md) §2.3、§4、§5、§6.2、§7、§9、§10 → [business-lines/BL-01-Backend-Requirements.md](../business-lines/BL-01-Backend-Requirements.md) §2.1～§2.4、§2.7、§2.8 → [templates/T-DOCLIST.md](../templates/T-DOCLIST.md) → [templates/T-DOC.md](../templates/T-DOC.md) → [templates/T-TXN.md](../templates/T-TXN.md) → [05-Data-Grid.md](../05-Data-Grid.md) §B → [09-Accounting-Display.md](../09-Accounting-Display.md) → [P-AR-ORDER.md](P-AR-ORDER.md)（对称页面，流程与状态部分以它为准）→ 本文件。

本页与 P-AR-ORDER 镜像（BL-00 UI-BL-001、UI-PAGE-006）。字段、列、按钮表在下文完整给出；流程与状态表现写「同 P-AR-ORDER §n」时，按下列**名词替换表**替换：

| P-AR-ORDER | 本页 |
|---|---|
| 销售订单 / `so.*` / `doc.type.so` | 采购订单 / `po.*` / `doc.type.po` |
| 客户 / C-CUSTOMER / `party.customer` | 供应商 / C-VENDOR / `party.vendor` |
| 收入科目 `ar.incomeAcct`（income + expense，默认 `4000`） | 费用科目 `ap.expenseAcct`（expense + asset，默认 `6000`，来源 `web/src/pages/ApPage.tsx` 的 `expenseOptions`、`mkLine`） |
| 交货日 | 预计到货日 |
| 部分开票 / 已开票 / 未开票 | 部分收票 / 已收票 / 未收票 |
| 转为发票 → `/ar/invoices/new?from=order:` | 转为账单 → `/ap/bills/new?from=po:` |
| 应收设置 / `/ar/*` | 应付设置 / `/ap/*` |
| 客户采购单号 | 供应商报价单号 |

AP 不设询价单（DD-BL-05），因此本页**没有**「由报价转换」的入口与来源行（`?from=` 对本页无效，仅支持 `?party=`、`?copy=`）；也没有信用额度检查（BL-00 §8：AP 无信用额度）。

阶段：BL-3。后端前置：同 P-AR-ORDER（路径前缀 `/ap`）。

子视图：**A** 列表 `/c/:id/ap/orders`；**B** 新建 / 编辑 `/ap/orders/new`、`/ap/orders/:docId`（`EDIT`）；**C** 详情 `/ap/orders/:docId`；**D** 打印 `/ap/orders/:docId/print`。

## 1. Page ID

`P-AP-ORDER`（子视图 ID：`P-AP-ORDER-LIST`、`P-AP-ORDER-EDIT`、`P-AP-ORDER-VIEW`、`P-AP-ORDER-PRINT`）。

## 2. 页面名称

采购订单（Purchase order）。Rail 子项 `nav.ap.orders`（采购订单 / Purchase orders）；单据类型名 `doc.type.po`。A 标题 `po.list.title`；B 标题 `po.new` / `po.edit` + 单号；C 标题 单号 + 状态徽标。

## 3. 当前源文件路径

无（新页面）。实现文件：`web/src/pages/ap/PurchaseOrderListPage.tsx`、`web/src/pages/ap/PurchaseOrderPage.tsx`、`web/src/pages/ap/PurchaseOrderPrintPage.tsx`。明细行模块与 AP 账单共享（来源 `web/src/pages/ApPage.tsx` 的 `mkLine` `pasteGrid` `fillDown` `expenseOptions`，抽到 `web/src/pages/ap/lines.ts`），MUST NOT 复制粘贴；AR 与 AP 的行模块可进一步合并为一个参数化模块（科目过滤与默认科目为参数）。

## 4. 继承的页面模板

A：T-DOCLIST；B：T-DOC `NEW` / `EDIT`；C：T-DOC `VIEW`；D：T-DOC §10。

## 5. 使用的公共组件

同 P-AR-ORDER §5，以 C-VENDOR 替换 C-CUSTOMER。

## 6. 页面结构示意图

### A 列表

```
┌ PageHeader：采购订单                                       [导出 ▾] [+ 新建采购订单] ┐
├ 状态条：全部 22 │ 未完成 4 │ 部分收票 2 │ 已完成 15 │ 已取消 1                       ┤
├ Toolbar：[🔍 单号、供应商、参考号…] [日期 本年 ▾] [供应商 ▾] [币种 ▾] 清除筛选 22 条 ┤
│ 单号 ▼    │ 日期       │ 供应商       │ 预计到货日 │ 状态       │   总额    │ 未收票    │ 参考号  │
│ PO-000022 │ 2026-12-15 │ 华东五金     │ 2026-12-30 │ [部分收票] │ 3,000.00 │ 1,000.00 │ Q-8812  │
│ 合计（CAD）                                                │ 28,000.00 │ 4,200.00 │         │
```

### B 新建 / 编辑

```
┌ PageHeader：← 采购订单  新建采购订单                                                  ┐
│ 订单号*     供应商*               日期*     预计到货日   币种*   参考号（供应商报价单号）│ 右侧栏：供应商摘要 │
│ 备注 [                                                         ]                     │                 │
│ # │ 费用科目 │ 说明 │ 数量 │ 单价 │ 税码 │ 税额 │ 金额 │ 🗑                          │                 │
│ 小计 · 税额 · 总计                                                                      │                 │
├ ActionBar：                                      [清空] [保存]                         ┤
```

### C 详情

```
┌ PageHeader：← 采购订单  PO-000022 [部分收票]                    [复制] [打印] [▤]    ┐
│ # │ 费用科目 │ 说明 │ 数量 │ 单价 │ 税码 │ 税额 │ 金额 │ 已收票 │ 剩余 │              │ 供应商摘要 │
├ ActionBar：[手动关闭]                                            [转为账单 ›]         ┤
```

## 7. 布局及尺寸

同 P-AR-ORDER §7（名词替换）。右侧栏「供应商摘要」按 UI-TPL-DOC-021，但**不显示**信用额度与可用额度两行（AP 无信用额度）。

## 8. 字段定义表

### A 列表筛选

| 字段名称 | 所属区域 | 顺序 | 控件类型 | 宽度 | 对齐 | 默认值来源 | 必填 | 可编辑 | Tab 序 | 验证规则来源 |
|---|---|---|---|---|---|---|---|---|---|---|
| 状态条 | 状态条 | 1 | C-SEGMENTED（项见下） | 内容宽 | 左 | `?status=` | 否 | 是 | 1 | 无 |
| `po.list.search` 搜索 | Toolbar | 2 | C-SEARCHBOX（placeholder `po.list.searchPh`） | 280 | 左 | `?q=` | 否 | 是 | 2 | 无 |
| `bl.filter.date` 日期 | Toolbar | 3 | C-DATERANGE | 200 | 左 | `?from=&to=`，缺省本财年 | 否 | 是 | 3 | C-DATERANGE 项 10 |
| `party.vendor` 供应商 | Toolbar | 4 | C-VENDOR | 240 | 左 | `?party=` | 否 | 是 | 4 | 无 |
| `ledger.currency` 币种 | Toolbar | 5 | C-CURRENCY（允许空） | 96 | 左 | `?cur=` | 否 | 是 | 5 | 无 |

状态条：全部（`bl.status.all`）｜未完成 `open`（`po.status.open`）｜部分收票 `partial`（`po.status.partial`）｜已完成 `closed`（`po.status.closed`）｜已取消 `cancelled`（`po.status.cancelled`）；计数来源同 P-AR-ORDER §8 A。

### B 新建 / 编辑

| 字段名称 | 所属区域 | 顺序 | 控件类型 | 宽度 | 对齐 | 默认值来源 | 必填 | 可编辑 | Tab 序 | 验证规则来源 |
|---|---|---|---|---|---|---|---|---|---|---|
| `po.no` 订单号 | 单据头 | 1 | C-INPUT（`maxLength=40`，`mono`） | md | 左 | `NEW`：`GET /ap/next-number?type=po`；`EDIT`：现值 | 是 | 是 | 1 | 空 → `po.err.noNumber`；唯一 → 后端（UI-BL-031） |
| `party.vendor` 供应商 | 单据头 | 2 | C-VENDOR | xl | 左 | `?party=`；`?copy=` → 来源订单供应商；否则空 | 是 | 是 | 2 | 空 → `po.err.noVendor`（UI-PAGE-AP-ORDER-001）；停用 → UI-BL-048 |
| `doc.date` 日期 | 单据头 | 3 | C-DATEPICKER | md | 左 | `todayStr()`；`EDIT`：现值 | 是 | 是 | 3 | 空或非法 → Invalid |
| `po.expectedDate` 预计到货日 | 单据头 | 4 | C-DATEPICKER | md | 左 | 空 | 否 | 是 | 4 | 早于日期 → `po.err.expectedBeforeDate`（UI-PAGE-AP-ORDER-002） |
| `ledger.currency` 币种 | 单据头 | 5 | C-CURRENCY | xs | 左 | 供应商币种 → 本位币（UI-BL-050） | 是 | 是 | 5 | C-CURRENCY 项 10 |
| `bl.reference` 参考号 | 单据头 | 6 | C-INPUT（`maxLength=60`，placeholder `po.referencePh`「供应商报价单号」） | lg | 左 | 空；`?copy=` 不复制 | 否 | 是 | 6 | 无 |
| `bl.memo` 备注 | 单据头第 2 行 | 7 | C-INPUT（`maxLength=500`） | fill | 左 | 空；`?copy=` 复制 | 否 | 是 | 7 | `maxLength` |

**计入脏判断的字段**：`NEW` —— 供应商、预计到货日、参考号、备注、任一非空明细行；`EDIT` —— 任一与加载值不同。

### C 详情

单据头只读，顺序同 B；预计到货日为空显示 `—`；供应商名 link → `/ap/vendors/:partyId`。

### 本页规则

| 编号 | 级别 | 规则 |
|---|---|---|
| UI-PAGE-AP-ORDER-001 | MUST | 供应商必填。 |
| UI-PAGE-AP-ORDER-002 | MUST | 预计到货日 < 日期 → `po.err.expectedBeforeDate`，阻止保存。 |
| UI-PAGE-AP-ORDER-003 | MUST | `EDIT` 只允许在 `open`；409 `order.locked` → MessageBar `po.err.locked`，回到 `VIEW` 并重新加载（同 UI-PAGE-AR-ORDER-005）。 |
| UI-PAGE-AP-ORDER-004 | MUST | 「剩余」= `qty − invoiced_qty`（后端字段名与 AR 相同；BigInt；剩余 = 0 的行文字 muted），同 UI-PAGE-AR-ORDER-006。 |
| UI-PAGE-AP-ORDER-005 | MUST NOT | 不做信用额度检查；`?from=` 参数忽略（无来源单据类型）。带 `?from=` 打开时按无参数处理，不报错。 |

### 新增文案

| key | 中文 | English |
|---|---|---|
| `nav.ap.orders` | 采购订单 | Purchase orders |
| `doc.type.po` | 采购订单 | Purchase order |
| `po.list.title` | 采购订单 | Purchase orders |
| `po.list.searchPh` | 单号、供应商、参考号… | Number, vendor, reference… |
| `po.new` | 新建采购订单 | New purchase order |
| `po.edit` | 编辑采购订单 | Edit purchase order |
| `po.no` | 订单号 | PO # |
| `po.expectedDate` | 预计到货日 | Expected date |
| `po.referencePh` | 供应商报价单号 | Vendor quote # |
| `po.status.open` | 未完成 | Open |
| `po.status.partial` | 部分收票 | Partially billed |
| `po.status.closed` | 已完成 | Closed |
| `po.status.cancelled` | 已取消 | Cancelled |
| `po.col.unbilled` | 未收票 | Unbilled |
| `po.col.billedQty` | 已收票 | Billed |
| `po.col.remainingQty` | 剩余 | Remaining |
| `po.billedSummary` | 已收票 {billed} / 总计 {total}（不含税） | Billed {billed} of {total} (before tax) |
| `po.empty` | 还没有采购订单 | No purchase orders yet |
| `po.emptyHint` | 采购订单不记账；收到供应商账单后可分批转为账单 | Purchase orders do not post; convert them to bills in parts as vendor bills arrive |
| `po.err.noNumber` | 请填写订单号 | Enter a PO number |
| `po.err.noVendor` | 请选择供应商 | Select a vendor |
| `po.err.expectedBeforeDate` | 预计到货日不能早于订单日期 | Expected date cannot be before the order date |
| `po.err.locked` | 该订单已收票，不能再修改 | This order has been billed and can no longer be edited |
| `po.err.badTransition` | 订单状态已变化，请刷新后重试 | The order's status has changed. Refresh and try again. |
| `po.toBill` | 转为账单 | Convert to bill |
| `po.cancel` | 取消订单 | Cancel order |
| `po.cancelConfirm` | 取消采购订单 {no}？取消后不能再转为账单。 | Cancel purchase order {no}? It can no longer be converted to a bill. |
| `po.close` | 手动关闭 | Close order |
| `po.closeConfirm` | 关闭采购订单 {no}？剩余 {n} 行未收票的数量将不再转为账单。 | Close purchase order {no}? The remaining quantities on {n} lines will not be billed. |
| `po.saved` | 采购订单 {no} 已保存 | Purchase order {no} saved |
| `po.toast.status` | 采购订单 {no}：{status} | Purchase order {no}: {status} |
| `po.closedHint` | 订单已完成 | This order is closed |
| `po.cancelledHint` | 订单已取消 | This order is cancelled |
| `po.print.vendor` | 供应商 | Vendor |
| `po.print.deliverTo` | 收货地址 | Deliver to |

## 9. 表格列定义表

### A 列表（默认排序 `-date`）

| 列名称 | 顺序 | 默认宽 | 最小宽 | 最大宽 | 自适应 | 数据类型 | 编辑方式 | 对齐 | 数字格式 | 冻结 | 可见性 |
|---|---|---|---|---|---|---|---|---|---|---|---|
| `po.no` 订单号 | 1 | 120 | 120 | 120 | 固定，sortable（`number`） | `text`（`mono`，link） | 只读 | 左 | — | 左（1024–1279） | 始终 |
| `doc.date` 日期 | 2 | 104 | 104 | 104 | 固定，sortable（`date`） | `date` | 只读 | 左 | UI-ACC-007 | — | 始终 |
| `party.vendor` 供应商 | 3 | — | 200 | — | flex，sortable（`party`） | `text` | 只读 | 左 | — | — | 始终 |
| `po.expectedDate` 预计到货日 | 4 | 104 | 104 | 104 | 固定，sortable（`due`） | `date` | 只读 | 左 | UI-ACC-007 | — | 始终 |
| `doc.status` 状态 | 5 | 160 | 160 | 160 | 固定 | `badge` | 只读 | 左 | — | — | 始终 |
| `ledger.currency` 币种 | 6 | 64 | 64 | 64 | 固定 | `text` | 只读 | 左 | — | — | 仅 `totals.length > 1` |
| `doc.total` 总额 | 7 | 128 | 128 | — | 金额自适应，sortable（`total`） | `money` | 只读 | 右 | UI-ACC-001 | — | 始终 |
| `po.col.unbilled` 未收票 | 8 | 128 | 128 | — | 金额自适应，sortable（`balance`） | `money`（后端 `uninvoiced`；`closed` / `cancelled` 空白） | 只读 | 右 | UI-ACC-001、UI-ACC-003 | — | 始终 |
| `bl.reference` 参考号 | 9 | 140 | 140 | 140 | 固定 | `text` | 只读 | 左 | — | — | 视口宽 < 1440 时隐藏 |

### B 新建 / 编辑（C-EDITGRID）

行类型 `DraftLine`（与账单共享）。`createRow` = AP 共享 `mkLine()`；科目默认：供应商 `default_account` → 应付设置 `default_account` → `'6000'`；税码默认：供应商 `default_tax_code` → 设置 → 空。`isBlankRow` 同 P-AR-INVOICE §9。

| 列名称 | 顺序 | 默认宽 | 最小宽 | 最大宽 | 自适应 | 数据类型 | 编辑方式 | 对齐 | 数字格式 | 冻结 | 可见性 |
|---|---|---|---|---|---|---|---|---|---|---|---|
| （行号） | 0 | 36 | 36 | 36 | 固定 | — | 只读 | 中 | — | 左 | 始终 |
| `ap.expenseAcct` 费用科目 | 1 | 220 | 220 | 220 | 固定 | `account` | C-ACCOUNT（选项 = 现有 `expenseOptions`：expense + asset） | 左 | — | — | 始终 |
| `ar.desc` 说明 | 2 | — | 160 | — | flex | `text`（`maxLength=200`） | 文本 | 左 | — | — | 始终 |
| `doc.qty` 数量 | 3 | 72 | 72 | 72 | 固定 | `qty` | C-MONEY（`minDecimals=0 maxDecimals=4`） | 右 | UI-ACC-005 | — | 始终 |
| `doc.price` 单价 | 4 | 112 | 112 | — | 金额自适应 | `money`（`minDecimals=2 maxDecimals=4`） | C-MONEY | 右 | UI-ACC-005 | — | 始终 |
| `doc.tax` 税码 | 5 | 140 | 140 | 140 | 固定 | `tax` | C-TAX | 左 | — | — | 始终 |
| `doc.taxAmount` 税额 | 6 | 104 | 104 | — | 金额自适应 | `readonly`（预览 `lines[].tax_amount`，`POST /ap/tax-preview`） | 只读 | 右 | UI-ACC-001；未返回 `—` | — | 始终 |
| `doc.amount` 金额 | 7 | 120 | 120 | — | 金额自适应 | `readonly`，`calculated` | 计算：UI-ACC-024 | 右 | UI-ACC-001 | — | 始终 |
| （删除） | 8 | 32 | 32 | 32 | 固定 | — | C-ICONBUTTON | 中 | — | 右 | 始终 |

「说明」列沿用现有 `ar.desc`（现有 ApPage 明细同样使用该 key，不新增）。合计行、行业务校验（科目或单价为空 → `ap.err.lineIncomplete`，若该 key 未在 P-AP-BILL 中登记，则复用 `ar.err.lineIncomplete`）、C-TOTALS 规则同 P-AR-QUOTE §9 B。

### C 详情（C-DATAGRID 只读）

列 0～7 与 B 相同（只读，去掉删除列），之后追加：

| 列名称 | 顺序 | 默认宽 | 最小宽 | 最大宽 | 自适应 | 数据类型 | 编辑方式 | 对齐 | 数字格式 | 冻结 | 可见性 |
|---|---|---|---|---|---|---|---|---|---|---|---|
| `po.col.billedQty` 已收票 | 8 | 72 | 72 | 72 | 固定 | `qty`（`invoiced_qty`） | 只读 | 右 | UI-ACC-005；0 → 空白 | — | 始终 |
| `po.col.remainingQty` 剩余 | 9 | 72 | 72 | 72 | 固定 | `qty`（UI-PAGE-AP-ORDER-004） | 计算 | 右 | UI-ACC-005；0 → 空白 | — | 状态 `cancelled` 时隐藏 |

## 10. 按钮定义表

### A 列表

| 按钮 | 位置 | 变体 | 文案 key | 快捷键 | 可用条件 | 确认 | 操作后 |
|---|---|---|---|---|---|---|---|
| 新建采购订单 | PageHeader 右组最右 | primary + `Plus` | `po.new` | `Alt+N` | 始终 | 无 | `/ap/orders/new`（带 `?party=`） |
| 导出 | PageHeader 右组 | secondary + `ChevronDown` | `bl.export` | — | BL-2 起 | UI-TPL-DOCLIST-010 | 同左 |
| 清除筛选 | Toolbar | link | `search.clear` | — | 任一筛选非默认 | 无 | 恢复默认 |

### B 新建 / 编辑

| 按钮 | 位置 | 变体 | 文案 key | 快捷键 | 可用条件 | 确认 | 操作后 |
|---|---|---|---|---|---|---|---|
| 保存 | ActionBar 右组最右 | primary | `common.save` | `Ctrl+S`、`Ctrl+Enter` | 非提交中 | 无 | `NEW`：`POST /ap/orders` → `replace` 到详情，Toast `po.saved`；`EDIT`：`PUT /ap/orders/:id`（含 `version`）→ 回 `VIEW`；409 冲突 UI-TPL-DOC-034 / `order.locked` UI-PAGE-AP-ORDER-003 |
| 清空 | ActionBar 右组（仅 `NEW`） | secondary | `action.clear` | — | 非提交中 | 脏时 UI-BUTTON-051 | UI-BUTTON-067；单号重新预填 |
| 取消 | ActionBar 右组（仅 `EDIT`） | secondary | `common.cancel` | `Esc` | 非提交中 | 脏时 UI-BUTTON-051 | 回 `VIEW` |
| 删除行 | 表格行内 | danger-ghost | `ui.grid.deleteRow` | `Ctrl+Delete` | 非尾部空行 | 无 | UI-GRID-057 |
| 返回列表 | PageHeader 左 | link + `ArrowLeft` | `po.list.title` | `Alt+←` | 始终 | 脏时 UI-BUTTON-052 | UI-BL-024 |

### C 详情 —— 按钮全集与顺序

PageHeader 右组：复制（`bl.copy` → `/ap/orders/new?copy=:docId`）→ 打印（`bl.print`，`Ctrl+P`，E-BL-06）→ 右侧栏开关（< 1440，`Ctrl+.`）。「更多」无项，不渲染。

| 序号 | 按钮 | 组 | 变体 | 文案 key | 快捷键 | open | partial | closed | cancelled | 确认 | 操作后 |
|---|---|---|---|---|---|---|---|---|---|---|---|
| L1 | 取消订单 | 左 | danger secondary | `po.cancel` | — | ✓ | — | — | — | C-CONFIRM danger `po.cancelConfirm` | `POST /ap/orders/:id/status {to:'cancelled'}` → 刷新，Toast `po.toast.status` |
| L2 | 手动关闭 | 左 | secondary | `po.close` | — | — | ✓ | — | — | C-CONFIRM（非 danger）`po.closeConfirm` | `POST …/status {to:'closed'}` → 刷新，Toast |
| R1 | 编辑 | 右 | secondary + `Pencil` | `action.edit` | `F2`（焦点不在输入框） | ✓ | — | — | — | 无 | 进入 `EDIT` |
| R2 | 转为账单 | 右 | **primary** + 尾图标 `ChevronRight` | `po.toBill` | `Alt+C`（单一目标直接执行） | ✓ | ✓ | — | — | 无 | `/ap/bills/new?from=po:<docId>` |

各状态实际渲染：`open`：[取消订单] … [编辑] [**转为账单 ›**]；`partial`：[手动关闭] … [**转为账单 ›**]；`closed`：空 + `po.closedHint`；`cancelled`：空 + `po.cancelledHint`。

确认框「取消订单」「手动关闭」需补登到 07 §5（由主线补登）。

## 11. Tab 顺序及默认焦点

- A：T-DOCLIST §3。
- B `NEW`：默认焦点供应商；`?party=` → 明细第一格；顺序：订单号 → 供应商 → 日期 → 预计到货日 → 币种 → 参考号 → 备注 → 表格（费用科目 → 说明 → 数量 → 单价 → 税码）→ 清空 → 保存。
- B `EDIT`：默认焦点订单号；末尾 取消 → 保存。
- C：默认焦点推荐下一步（`open` / `partial`：转为账单；其他：明细表）。`F2`、`[` `]` 同 P-AR-ORDER §11。

## 12. 用户操作流程

同 P-AR-ORDER §12（名词替换），差异：
- B 1：无 `?from=` 分支。
- B 2：选供应商 → UI-BL-050 默认值；右侧栏供应商摘要；**无**信用额度检查。
- B 5：`POST /ap/orders`，体：`{ po_no, contact_id, currency, issue_date, expected_date, reference, memo, lines[]: { account_code, description, qty || '1', unit_price || '0', tax_code_id || undefined } }`。
- C 2：转为账单 → 账单新建页；转入侧规则由 P-AP-BILL 负责（§16）。

## 13. 不同业务状态下的页面表现

### 状态徽标

| 状态 | tone | 文案 key |
|---|---|---|
| `open` | info | `po.status.open` |
| `partial` | warning | `po.status.partial` |
| `closed` | success | `po.status.closed` |
| `cancelled` | neutral | `po.status.cancelled` |

### C 各状态

同 P-AR-ORDER §13（名词替换；「相关单据」中无来源报价组，派生组为账单）。

### D 打印版式（与 UI-TPL-DOC-071 的差异）

| 项 | 规则 |
|---|---|
| 单据类型名 | `doc.type.po` |
| 右上信息 | 单号、日期、预计到货日（为空不显示）、参考号（为空不显示） |
| 往来单位块 | 左：`po.print.vendor` 供应商名称、联系人、地址；右：`po.print.deliverTo` 账套地址（`useCompany().company.Address`；为空不显示） |
| 明细 | 说明、数量、单价、税码、金额 |
| 合计块 | 小计、税额、总计 |
| 页脚 | 无 `statement_note`（仅 AR，UI-TPL-DOC-071）；只有页码 |
| 水印 | `cancelled` → `po.status.cancelled` |

## 14. 加载、空数据及异常状态

同 P-AR-ORDER §14（名词替换）；空列表 C-EMPTY 用 `po.empty` / `po.emptyHint`；没有任何供应商 → 选择器菜单 `ui.sel.noVendors`。

## 15. 不同窗口尺寸下的表现

同 P-AR-ORDER §15（列宽相同）。

## 16. 与其他页面的一致性要求

1. 与 P-AR-ORDER 对称：字段顺序、列序与宽度、按钮位置与快捷键相同；差异仅限本文件开头的名词替换表与「无报价来源、无信用额度」。
2. 明细列（B）与 P-AP-BILL、P-AP-CREDIT 相同（共享 AP 行模块）。
3. **采购订单 → 账单（转出侧本页负责，转入侧 P-AP-BILL 负责）**：约定与 P-AR-ORDER §16 第 3 条相同，替换为：跳转 `/ap/bills/new?from=po:<docId>`；账单页把「数量」替换为「本次收票数量」（默认 = 剩余），增加只读「订单数量」「已收票」；超量 → `bl.err.qtyExceeds`；行带 `source_line_id`；请求体 `source_type='po'`、`source_id`；供应商、币种 Read-only。账单另有「供应商发票号」（`vendor_ref`）字段由账单页负责，不从采购订单预填（采购订单的参考号是供应商报价单号，含义不同）。订单行在账单中能否改价、能否追加行：同 OQ-BL-122。
4. 后端依赖：同 P-AR-ORDER §16 第 4 条（路径 `/ap`）。

## 17. 必须保留的现有功能

新页面，无现有功能。明细表继承现有账单明细（`web/src/pages/ApPage.tsx`）的行为：Excel 多行粘贴、拖拽向下填充、新行科目默认 `6000`、数量默认 `1`、科目选项为 expense + asset 类科目、行金额 BigInt 计算、C-EDITGRID 键盘行为。

## 18. 禁止修改的内容

- 现有 `postAPBill` 及账单页请求体。
- `lib/money.ts`、`lib/partyLabel.ts`、`lib/currencies.ts`、`lib/fiscalYear.ts` 的现有函数。
- 路由前缀 `/c/:companyID/ap`。
- 税额计算只在后端；状态推进只在后端。
- 后端任何代码。

## 19. 验收标准

1. T-DOCLIST、T-DOC 验收项全部通过。
2. 与 P-AR-ORDER 同分辨率截图对比：除名词外，字段、列、按钮位置一致（偏差 ≤ 1px）。
3. 新建：键盘完成 选供应商 → 录 2 行（科目默认 6000）→ `Ctrl+S`，跳转详情，状态「未完成」。
4. 采购订单 10 件，转为账单收 6 件 → 订单「部分收票」，已收票 6、剩余 4，「编辑」不再渲染；再转一次账单默认带出 4。
5. `partial` 手动关闭、`open` 取消订单：确认框与状态变化同 P-AR-ORDER 验收 5、6。
6. 带 `?from=quote:xxx` 打开新建页：按空白新建处理，无报错、无来源行。
7. 打印：「收货地址」为账套地址；无页脚说明；`cancelled` 有水印。
8. 供应商摘要无信用额度行。
9. 切换 EN 无中文残留。
