# P-AP-HUB · 采购与应付工作台

**必读最小文档集合**：[AI-IMPLEMENTATION-RULES.md](../AI-IMPLEMENTATION-RULES.md) → [business-lines/BL-00-Overview.md](../business-lines/BL-00-Overview.md) §2.2、§2.3、§4、§5、§10、§11 → [business-lines/BL-01-Backend-Requirements.md](../business-lines/BL-01-Backend-Requirements.md) §2.1、§2.15 → [templates/T-HUB.md](../templates/T-HUB.md) → [pages/P-AR-HUB.md](P-AR-HUB.md)（镜像页，本页多处引用）→ [components/08-business-line.md](../components/08-business-line.md) → [09-Accounting-Display.md](../09-Accounting-Display.md) UI-ACC-015、UI-ACC-042

## 1. Page ID

`P-AP-HUB`

## 2. 页面名称

采购与应付工作台（Purchases & Payables hub）。页面标题 = `nav.group.ap`（新增 key，BL-00 UI-BL-010：「采购与应付」/ "Purchases & Payables"）。Rail 子项文案 `nav.ap.hub`（新增：「工作台」/ "Overview"）。

本页登记的 AP Rail 子项 key：

| key | 中文 | English | 页面 |
|---|---|---|---|
| `nav.ap.hub` | 工作台 | Overview | P-AP-HUB |
| `nav.ap.settings` | 应付设置 | Payables settings | P-AP-SETTINGS |

与 P-AR-HUB 的差异（BL-00 UI-BL-001 允许的全部差异；表外 MUST 相同）：

| 项 | P-AR-HUB | P-AP-HUB |
|---|---|---|
| 流程节点 | 报价单 → 销售订单 → 发票 → 收款；贷项挂发票 | 采购订单 → 账单 → 付款；供应商贷项挂账单（无询价，DD-BL-05） |
| KPI 3 / 4 | 本月开票 / 本月收款 | 本月收票 / 本月付款 |
| 待办 B 标题 | 7 天内到期 | 本周应付（窗口同为今天起 7 天，DD-BL-103） |
| 待办 C | 已接受待转换的报价 | 未完成的采购订单 |
| 「新建」菜单 | 报价 Q、订单 O、发票 I、收款 R、贷项 C | 采购订单 O、账单 B、付款 P、批量付款 M、供应商贷项 C |
| 「新建」主体 | 新建发票 | 新建账单（DD-BL-102） |
| 往来单位列 | 客户 `party.customer` | 供应商 `party.vendor` |

## 3. 当前源文件路径

不存在（新增）。实现：`web/src/pages/ap/HubPage.tsx`，与 P-AR-HUB 共用 `web/src/pages/shared/LineHub.tsx`（`line='ap'`）。路由 `/c/:companyID/ap`（无子路径、无 `?view=`）。现有 `ApPage.tsx` 由 UI-BL-022 重定向取代。

## 4. 继承的页面模板

T-HUB。

## 5. 使用的公共组件

同 P-AR-HUB §5。

## 6. 页面结构示意图

```
┌ PageHeader：采购与应付                                  [应付设置] [新建 ▾ Alt+N]   ┐
├ MessageBar（仅新账套）                                                               ┤
├ Body                                                                                 ┤
│ ┌ KPI：应付余额 │ 已逾期 │ 本月收票 │ 本月付款 │ 未核销付款/贷项 ───────────────────┐ │
│ ┌ 流程 ──────────────────────────────────────────────────────────────────────────┐ │
│ │ [采购订单 + ]──▶[账单 + ]──▶[付款 + ]                                            │ │
│ │   3 未完成        41 未结清    1 未核销                                          │ │
│ │                      └──▶[供应商贷项 + ] 2 未使用                                │ │
│ └────────────────────────────────────────────────────────────────────────────────┘ │
│ ┌ 已逾期账单 (5)          查看全部 → ┐ ┌ 本周应付 (9)              查看全部 → ┐       │
│ ┌ 未完成的采购订单 (3)    查看全部 → ┐ ┌ 未核销的付款与贷项 (3)    查看全部 → ┐       │
├ StatusBar                                                                            ┤
```

## 7. 布局及尺寸

同 P-AR-HUB §7。

## 8. 字段定义表

不适用（无可编辑字段）。

### 8.1 KPI 定义

「本月」定义同 P-AR-HUB §8.1。

| # | 标签 key | 中文 / English | BL-1～BL-3 数据来源 | BL-4 数据来源 | 点击目标 | 起始阶段 |
|---|---|---|---|---|---|---|
| 1 | `aphub.kpi.balance` | 应付余额 / Payables | Q1：`GET /ap/bills?status=posted,partial&limit=1` → `totals[].balance` | `hub.kpis.balance` | `/ap/bills?status=posted,partial` | BL-1 |
| 2 | `aphub.kpi.overdue` | 已逾期 / Overdue | Q2：`GET /ap/bills?status=overdue&sort=due&limit=10` → `totals[].balance` | `hub.kpis.overdue` | `/ap/bills?status=overdue` | BL-1 |
| 3 | `aphub.kpi.billedMtd` | 本月收票 / Billed this month | Q3：`GET /ap/bills?from={monthStart}&to={today}&status=posted,partial,paid&limit=1` → `totals[].total` | `hub.kpis.invoiced_mtd` | `/ap/bills?from={monthStart}&to={today}` | BL-1 |
| 4 | `aphub.kpi.paidMtd` | 本月付款 / Paid this month | Q4：`GET /ap/payments?from={monthStart}&to={today}&status=posted&limit=1` → `totals[].total` | `hub.kpis.received_mtd` | `/ap/payments?from={monthStart}&to={today}` | BL-1 |
| 5 | `aphub.kpi.unallocated` | 未核销付款 / 贷项 / Unapplied payments & credits | Q5：`GET /ap/payments?status=unallocated&sort=date&limit=10` → `totals[].balance`；BL-2 起加 Q6：`GET /ap/credits?status=unallocated&sort=date&limit=10`，同币种 `sumUnits` 相加 | `hub.kpis.unallocated` | `/ap/payments?status=unallocated` | BL-1（BL-2 起含贷项） |

本位币显示规则同 P-AR-HUB §8.1（DD-BL-100）。BL-4 字段名沿用 BL-01 §2.15 的 AR 命名，映射见 OQ-BL-102。

### 8.2 流程节点

| key | 类型名 | 计数含义 | BL-1～BL-3 计数来源 | BL-4 计数来源 | 节点点击目标 | `+` 新建目标 | `parent` | 起始阶段 |
|---|---|---|---|---|---|---|---|---|
| `po` | `doc.type.po` 采购订单 | `bl.flow.open` 未完成 | Q7：`GET /ap/orders?limit=1` → `status_counts.open + .partial` | `hub.flow.so_open` | `/ap/orders?status=open,partial` | `/ap/orders/new` | — | BL-3 |
| `bill` | `doc.type.bill` 账单 | `bl.flow.unpaid` 未结清 | Q1 → `total_count` | `hub.flow.invoice_open` | `/ap/bills?status=posted,partial` | `/ap/bills/new` | — | BL-1 |
| `payment` | `doc.type.payment` 付款单 | `bl.flow.unallocated` 未核销 | Q5 → `total_count` | `hub.flow.receipt_unallocated` | `/ap/payments?status=unallocated` | `/ap/payments/new` | — | BL-1 |
| `vcredit` | `doc.type.vcredit` 供应商贷项通知 | `bl.flow.unused` 未使用 | Q6 → `total_count` | `hub.flow.credit_unused` | `/ap/credits?status=unallocated` | `/ap/credits/new` | `bill` | BL-2 |

### 8.3 新增文案

| key | 中文 | English |
|---|---|---|
| `nav.group.ap` | 采购与应付 | Purchases & Payables |
| `nav.ap.hub` | 工作台 | Overview |
| `nav.ap.settings` | 应付设置 | Payables settings |
| `aphub.kpi.balance` | 应付余额 | Payables |
| `aphub.kpi.overdue` | 已逾期 | Overdue |
| `aphub.kpi.billedMtd` | 本月收票 | Billed this month |
| `aphub.kpi.paidMtd` | 本月付款 | Paid this month |
| `aphub.kpi.unallocated` | 未核销付款 / 贷项 | Unapplied payments & credits |
| `aphub.list.overdue` | 已逾期账单 | Overdue bills |
| `aphub.list.dueSoon` | 本周应付 | Due this week |
| `aphub.list.openOrders` | 未完成的采购订单 | Open purchase orders |
| `aphub.list.unallocated` | 未核销的付款与贷项 | Unapplied payments and credits |
| `aphub.empty.overdue` | 没有逾期账单 | No overdue bills |
| `aphub.empty.dueSoon` | 未来 7 天没有到期的账单 | No bills due in the next 7 days |
| `aphub.empty.openOrders` | 没有未完成的采购订单 | No open purchase orders |
| `aphub.empty.unallocated` | 没有未核销的付款或贷项 | No unapplied payments or credits |
| `aphub.getStarted.party` | 新建供应商 | a new vendor |
| `aphub.getStarted.doc` | 新建账单 | a new bill |
| `bl.col.orderTotal` | 订单金额 | Order total |

复用：`bl.flow.*`、`bl.hub.*`、`bl.col.*`、`bl.days`（P-AR-HUB §8.3 定义）；现有 `party.vendor`、`doc.due`、`doc.date`、`doc.owing`、`ui.error.load`、`ui.action.retry`。

## 9. 表格列定义表

列宽、通用行为同 P-AR-HUB §9（UI-ACC-042：AR 与 AP 同列宽）。

### 9.1 A · 已逾期账单（Q2 `items`；BL-4 `hub.lists.overdue`）

| 列名称 | 顺序 | 默认宽 | 最小宽 | 最大宽 | 自适应 | 数据类型 | 编辑方式 | 对齐 | 数字格式 | 冻结 | 可见性 |
|---|---|---|---|---|---|---|---|---|---|---|---|
| `bl.col.number` 单号 | 1 | 120 | 120 | 120 | 固定 | `code`（`bill_no`） | 只读 | 左 | — | — | 始终 |
| `party.vendor` 供应商 | 2 | flex | 120 | — | flex | `text`（`contact_name`） | 只读 | 左 | — | — | 始终 |
| `bl.col.daysOverdue` 逾期 | 3 | 96 | 96 | 96 | 固定 | `number`（前端计算） | 计算 | 右 | `bl.days`；> 60 天 `--color-error` | — | 始终 |
| 币种 | 4 | 48 | 48 | 48 | 固定 | `code` | 只读 | 左 | — | — | 仅当有行币种 ≠ 本位币 |
| `doc.owing` 余额 | 5 | 128 | 128 | — | 金额自适应 | `money`（`balance`） | 只读 | 右 | UI-ACC-001 | — | 始终 |

### 9.2 B · 本周应付（Q8：`GET /ap/bills?status=posted,partial&due_from={today}&due_to={today+6}&sort=due&limit=10`；BL-4 `hub.lists.due_soon`）

| 列名称 | 顺序 | 默认宽 | 最小宽 | 最大宽 | 自适应 | 数据类型 | 编辑方式 | 对齐 | 数字格式 | 冻结 | 可见性 |
|---|---|---|---|---|---|---|---|---|---|---|---|
| `bl.col.number` 单号 | 1 | 120 | 120 | 120 | 固定 | `code` | 只读 | 左 | — | — | 始终 |
| `party.vendor` 供应商 | 2 | flex | 120 | — | flex | `text` | 只读 | 左 | — | — | 始终 |
| `doc.due` 到期日 | 3 | 96 | 96 | 96 | 固定 | `date`（= 今天时 `--color-warning`） | 只读 | 左 | — | — | 始终 |
| 币种 | 4 | 48 | 48 | 48 | 固定 | `code` | 只读 | 左 | — | — | 同 9.1 |
| `doc.owing` 余额 | 5 | 128 | 128 | — | 金额自适应 | `money` | 只读 | 右 | UI-ACC-001 | — | 始终 |

### 9.3 C · 未完成的采购订单（Q9：`GET /ap/orders?status=open,partial&sort=-date&limit=10`；BL-4 `hub.lists.open_orders`；起始阶段 BL-3）

| 列名称 | 顺序 | 默认宽 | 最小宽 | 最大宽 | 自适应 | 数据类型 | 编辑方式 | 对齐 | 数字格式 | 冻结 | 可见性 |
|---|---|---|---|---|---|---|---|---|---|---|---|
| `bl.col.number` 单号 | 1 | 120 | 120 | 120 | 固定 | `code`（`po_no`）+ `partial` 时 C-BADGE `sm`（状态文案由 P-AP-ORDER 定义） | 只读 | 左 | — | — | 始终 |
| `party.vendor` 供应商 | 2 | flex | 120 | — | flex | `text` | 只读 | 左 | — | — | 始终 |
| `doc.date` 日期 | 3 | 96 | 96 | 96 | 固定 | `date` | 只读 | 左 | — | — | 始终 |
| 币种 | 4 | 48 | 48 | 48 | 固定 | `code` | 只读 | 左 | — | — | 同 9.1 |
| `bl.col.orderTotal` 订单金额 | 5 | 128 | 128 | — | 金额自适应 | `money`（`total`） | 只读 | 右 | UI-ACC-001 | — | 始终 |

### 9.4 D · 未核销的付款与贷项（Q5 ∪ Q6；BL-4 `hub.lists.unallocated`）

列与合并规则同 P-AR-HUB §9.4，往来单位列换为 `party.vendor`，贷项行徽标文案 `doc.type.vcredit`，行主动作：付款 → `/ap/payments/:id`，贷项 → `/ap/credits/:id`。

## 10. 按钮定义表

| 按钮 | 位置 | 变体 | 文案 key | 快捷键 | 可用条件 | 确认 | 操作后 |
|---|---|---|---|---|---|---|---|
| 新建 | PageHeader 右组最右 | primary C-SPLITBUTTON（主体 = 新建账单） | `bl.hub.new`；菜单项 `doc.type.po` / `.bill` / `.payment` / `nav.ap.payBills`（批量付款，key 见 BL-00 UI-BL-018；原定由 P-AP-PAYBILLS 定义）/ `doc.type.vcredit` | `Alt+N`；加速键 O、B、P、M、C | 始终 | 无 | 跳转 `/ap/orders/new`、`/ap/bills/new`、`/ap/payments/new`、`/ap/pay-bills`、`/ap/credits/new`；只列已上线类型 |
| 应付设置 | PageHeader 右组，「新建」左侧 | secondary + `Settings` | `nav.ap.settings` | — | 阶段 ≥ BL-2 | 无 | `/ap/settings` |
| KPI 格（5） | KPI 条 | 整格 link | §8.1 | — | 始终 | 无 | §8.1 目标 |
| 流程节点主体 | 流程图 | C-FLOW 节点 | §8.2 | `Enter` | 始终 | 无 | §8.2 |
| 流程节点「+」 | 节点右上角 | C-ICONBUTTON 16 `Plus` | Tooltip `bl.flow.new` | `+` | 始终 | 无 | §8.2 |
| 查看全部（4） | 待办面板标题栏右 | link | `bl.hub.viewAll` | — | 始终 | 无 | A → `/ap/bills?status=overdue&sort=due`；B → `/ap/bills?status=posted,partial&due_from={today}&due_to={today+6}&sort=due`；C → `/ap/orders?status=open,partial`；D → `/ap/payments?status=unallocated` |
| 重试 | 失败区块内 | link | `ui.action.retry` | — | 区块失败 | 无 | 重发该区块请求 |

## 11. Tab 顺序及默认焦点

同 P-AR-HUB §11（「应收设置」换为「应付设置」）。

## 12. 用户操作流程

同 P-AR-HUB §12，请求编号 R→Q，路径 `ar`→`ap`；新账套提示条件：Q1、Q5（BL-2 起含 Q6）`total_count = 0`；提示文案 `bl.hub.getStarted`，`{party}` = `aphub.getStarted.party`（→ `/ap/vendors/new`），`{doc}` = `aphub.getStarted.doc`（→ `/ap/bills/new`）；关闭状态 `localStorage['citus.ui.hint.hub.ap']`。

## 13. 不同业务状态下的页面表现

| 阶段 | KPI | 流程节点 | 待办区 | PageHeader | 「新建」菜单项 |
|---|---|---|---|---|---|
| BL-1 | 5 格（第 5 格只含付款） | 账单 → 付款 | A、B 一行；D 跨两列 | 新建 | 账单、付款 |
| BL-2 | 第 5 格含贷项 | 账单 → 付款；供应商贷项挂账单 | 同 BL-1，D 含贷项 | 应付设置、新建 | 账单、付款、供应商贷项 |
| BL-3 | 同 BL-2 | 采购订单 → 账单 → 付款；贷项挂账单 | A、B、C、D 2×2 | 同 BL-2 | 采购订单、账单、付款、供应商贷项 |
| BL-4 | 来自 `hub` | 同 BL-3 | 同 BL-3 | 同 BL-2 | 采购订单、账单、付款、批量付款、供应商贷项 |

其余数据状态同 P-AR-HUB §13。

## 14. 加载、空数据及异常状态

同 P-AR-HUB §14（R→Q）。

## 15. 不同窗口尺寸下的表现

同 P-AR-HUB §15。

## 16. 与其他页面的一致性要求

与 P-AR-HUB 同一实现组件；本页 §2 差异表之外的任何差异视为缺陷（UI-BL-001、UI-ACC-042）。

## 17. 必须保留的现有功能

不适用（新增页面）。现有 `ApPage.tsx` 的功能由 P-AP-BILL / P-AP-PAYMENT 承接；旧链接由 UI-BL-022 重定向。

## 18. 禁止修改的内容

同 P-AR-HUB §18（路由前缀 `/c/:companyID/ap`）。

## 19. 验收标准

1. 与 P-AR-HUB 并排截图（同阶段、同数据规模）：KPI、流程图、待办区的位置与尺寸逐像素一致，只有 §2 差异表中的文字与节点不同。
2. 阶段 BL-1：流程只有「账单」「付款」；BL-4：「新建」菜单含「批量付款」，`Alt+N` `M` 进入 `/ap/pay-bills`。
3. 「本周应付」包含今天到期与第 6 天后到期的账单，不包含第 7 天的账单。
4. P-AR-HUB §19 第 3、5、6、7、8、9 条在本页同样成立（名词替换）。

## 附：本页提出的待确认 / 决策 / 例外

| 编号 | 类型 | 内容 |
|---|---|---|
| OQ-BL-102 | 待确认 | BL-01 §2.15 `hub` 的字段名为 AR 命名（`invoiced_mtd` `received_mtd` `so_open` `invoice_open` `receipt_unallocated`），AP 是否沿用同名字段？本期处理：AP 沿用同名字段，含义按本页 §8.1 / §8.2 映射（本月收票、本月付款、采购订单未完成、账单未结清、付款未核销）；`quote_*`、`lists.accepted_quotes` 在 AP 中不存在。 |
| DD-BL-103 | 决策 | AP 待办「本周应付」的时间窗与 AR「7 天内到期」相同（今天起 7 天），不按自然周。理由：两条线同构（UI-BL-001）；自然周在周日会只剩 1 天，信息量随星期几波动。 |
