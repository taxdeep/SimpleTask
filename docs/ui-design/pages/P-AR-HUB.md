# P-AR-HUB · 销售与应收工作台

**必读最小文档集合**：[AI-IMPLEMENTATION-RULES.md](../AI-IMPLEMENTATION-RULES.md) → [business-lines/BL-00-Overview.md](../business-lines/BL-00-Overview.md) §2、§4、§5、§10、§11 → [business-lines/BL-01-Backend-Requirements.md](../business-lines/BL-01-Backend-Requirements.md) §2.1、§2.15 → [templates/T-HUB.md](../templates/T-HUB.md) → [templates/T-DASH.md](../templates/T-DASH.md)（UI-TPL-DASH-001）→ [components/08-business-line.md](../components/08-business-line.md)（C-FLOW、C-SPLITBUTTON）→ [09-Accounting-Display.md](../09-Accounting-Display.md) §1、UI-ACC-015、UI-ACC-040

## 1. Page ID

`P-AR-HUB`

## 2. 页面名称

销售与应收工作台（Sales & Receivables hub）。页面标题 = 分组名 `nav.group.ar`（新增 key，BL-00 UI-BL-010：「销售与应收」/ "Sales & Receivables"）。Rail 子项文案 `nav.ar.hub`（新增：「工作台」/ "Overview"）。

本页定义的 AR 业务线 Rail 子项 key（BL-00 UI-BL-015 要求各页面文档给出；其余子项由对应页面文档给出，本表只登记本页负责的两项）：

| key | 中文 | English | 页面 |
|---|---|---|---|
| `nav.ar.hub` | 工作台 | Overview | P-AR-HUB |
| `nav.ar.settings` | 应收设置 | Receivables settings | P-AR-SETTINGS |

## 3. 当前源文件路径

不存在（新增页面）。实现文件：`web/src/pages/ar/HubPage.tsx`（与 P-AP-HUB 共用 `web/src/pages/shared/LineHub.tsx`，以 `line: 'ar' | 'ap'` 参数区分，见 UI-PAGE-AR-HUB-001）。路由 `/c/:companyID/ar`（无子路径、无 `?view=`）。

现有 `web/src/pages/ArPage.tsx` 在业务线上线后由 BL-00 UI-BL-022 的重定向取代：`/ar?view=…` 跳到对应的新路由；`/ar` 不带 `view` 时渲染本页。

## 4. 继承的页面模板

T-HUB（全部规则）。本页只写模板未规定的内容：KPI 定义、流程节点、待办清单、数据请求、分阶段渲染。

## 5. 使用的公共组件

C-PAGE、C-PANEL、C-FLOW、C-SPLITBUTTON、C-MENU、C-BUTTON、C-DATAGRID、C-BADGE、C-MESSAGEBAR、C-LOADING、C-EMPTY、C-ERROR、C-TOOLTIP。

## 6. 页面结构示意图

阶段 BL-4（完整）：

```
┌ PageHeader：销售与应收                                  [应收设置] [新建 ▾ Alt+N]   ┐
├ MessageBar（仅新账套时：从新建客户或发票开始 …  [×]）                                ┤
├ Body（纵向滚动，内容最大宽 1600 居中）                                               ┤
│ ┌ KPI ───────────────────────────────────────────────────────────────────────────┐ │
│ │ 应收余额         │ 已逾期          │ 本月开票        │ 本月收款       │ 未核销收款/贷项 │ │
│ │ 48,200.00  CAD   │ 6,100.00  CAD   │ 12,300.00 CAD   │ 9,800.00  CAD  │ 1,200.00  CAD  │ │
│ └────────────────────────────────────────────────────────────────────────────────┘ │
│ ┌ 流程 ──────────────────────────────────────────────────────────────────────────┐ │
│ │ [报价单 + ]──▶[销售订单 + ]──▶[发票 + ]──▶[收款 + ]                              │ │
│ │  5 待处理       2 未完成         86 未结清    2 未核销                            │ │
│ │                                   └──▶[贷项通知 + ] 1 未使用                     │ │
│ └────────────────────────────────────────────────────────────────────────────────┘ │
│ ┌ 已逾期发票 (12)        查看全部 → ┐ ┌ 7 天内到期 (8)            查看全部 → ┐       │
│ │ 单号     │ 客户   │ 逾期  │ 余额   │ │ 单号     │ 客户   │ 到期日 │ 余额  │       │
│ └──────────────────────────────────┘ └──────────────────────────────────────┘       │
│ ┌ 已接受待转换的报价 (3) 查看全部 → ┐ ┌ 未核销的收款与贷项 (3)    查看全部 → ┐       │
│ │ 单号     │ 客户   │ 有效期至│ 金额 │ │ 单号 [类型] │ 客户 │ 日期  │ 未核销 │       │
│ └──────────────────────────────────┘ └──────────────────────────────────────┘       │
├ StatusBar                                                                            ┤
```

阶段 BL-1（最小）：流程只有「发票 ──▶ 收款」两个节点；待办区只有「已逾期发票」「7 天内到期」两格一行 +「未核销的收款」一格跨两列；PageHeader 无「应收设置」。

## 7. 布局及尺寸

同 T-HUB §1–§2。本页补充：

| 区域 | 尺寸 / 规则 |
|---|---|
| KPI 条 | 5 格，等宽（UI-TPL-DASH-001），每格最小 200。 |
| 流程图 | 高 112；节点按阶段渲染（UI-PAGE-AR-HUB-004）；节点宽见 T-HUB §4。 |
| 待办区 | 2 列网格。可见格数为奇数时，**最后一格跨两列**（`grid-column: 1 / -1`）（UI-PAGE-AR-HUB-006）。每格表格最多 10 行，不滚动；面板高度随行数变化（0 行时为空态一行高）。 |

### 7.1 页面规则

| 编号 | 级别 | 规则 | 验收 |
|---|---|---|---|
| UI-PAGE-AR-HUB-001 | MUST | P-AR-HUB 与 P-AP-HUB 由同一组件 `LineHub`（`line` 参数）渲染；两页的差异全部来自一份按 `line` 区分的配置对象（KPI、节点、待办、菜单），组件内 MUST NOT 出现 `if (line === 'ap')` 式的布局分支。 | 代码审查：布局 JSX 无 `line` 判断 |
| UI-PAGE-AR-HUB-002 | MUST | KPI 金额显示按 §8.1「KPI 数值显示」：BL-1～BL-3 只显示本位币项 + 外币附注；BL-4 显示 `hub` 折算值。任何阶段不得把不同币种相加。 | §19 第 3 条 |
| UI-PAGE-AR-HUB-003 | MUST | 同一请求被多个区块使用（如 R2 供 KPI 2 与待办 A；R5 供 KPI 5、节点、待办 D）时只发一次；该请求失败时所有使用它的区块同时显示错误，重试一次刷新全部。 | 网络面板每个 R 只出现一次 |
| UI-PAGE-AR-HUB-004 | MUST | 节点、待办格、「新建」菜单项、「应收设置」按钮按 §13 阶段表渲染；判定只看 `BL_STAGE`（DD-BL-101）。 | §19 第 1、2 条 |
| UI-PAGE-AR-HUB-005 | MUST | 逾期天数、「本月」、「7 天内」都以浏览器本地日期为「今天」计算（UI-BL-055）；`today+6` 指今天之后第 6 天（含今天共 7 天）。 | — |
| UI-PAGE-AR-HUB-006 | MUST | 待办区可见格为奇数时最后一格跨两列；视口 < 1280（单列）时不适用。 | 阶段 BL-1 截图 |

## 8. 字段定义表

不适用：本页没有可编辑字段（UI-TPL-HUB-010）。

### 8.1 KPI 定义（取代字段表，说明每一格的数据与交互）

「本月」= 浏览器本地日期所在的**自然月**（1 日至今天），不是会计期间。`monthStart` = 本月 1 日，`today` = 今天（UI-BL-055）。

| # | 标签 key | 中文 / English | BL-1～BL-3 数据来源 | BL-4 数据来源 | 点击目标 | 起始阶段 |
|---|---|---|---|---|---|---|
| 1 | `arhub.kpi.balance` | 应收余额 / Receivables | R1：`GET /ar/invoices?status=posted,partial&limit=1` → `totals[].balance` | `hub.kpis.balance` | `/ar/invoices?status=posted,partial` | BL-1 |
| 2 | `arhub.kpi.overdue` | 已逾期 / Overdue | R2：`GET /ar/invoices?status=overdue&sort=due&limit=10` → `totals[].balance`（同一请求也供待办 A） | `hub.kpis.overdue` | `/ar/invoices?status=overdue` | BL-1 |
| 3 | `arhub.kpi.invoicedMtd` | 本月开票 / Invoiced this month | R3：`GET /ar/invoices?from={monthStart}&to={today}&status=posted,partial,paid&limit=1` → `totals[].total`（不含已作废） | `hub.kpis.invoiced_mtd` | `/ar/invoices?from={monthStart}&to={today}` | BL-1 |
| 4 | `arhub.kpi.receivedMtd` | 本月收款 / Received this month | R4：`GET /ar/receipts?from={monthStart}&to={today}&status=posted&limit=1` → `totals[].total` | `hub.kpis.received_mtd` | `/ar/receipts?from={monthStart}&to={today}` | BL-1 |
| 5 | `arhub.kpi.unallocated` | 未核销收款 / 贷项 / Unapplied receipts & credits | R5：`GET /ar/receipts?status=unallocated&sort=date&limit=10` → `totals[].balance`；BL-2 起加 R6：`GET /ar/credits?status=unallocated&sort=date&limit=10` → `totals[].balance`，同币种相加（BigInt，`sumUnits`） | `hub.kpis.unallocated` | `/ar/receipts?status=unallocated` | BL-1（BL-2 起含贷项） |

KPI 数值显示（UI-PAGE-AR-HUB-002、DD-BL-100）：
- BL-1～BL-3：只显示 `totals` 中 `currency = 账套本位币` 那一项的金额（无此项 = `0.00`），币种代码 = 本位币；若 `totals` 还含其他币种，数值下方加一行 `--text-xs` muted 文字 `bl.hub.moreCurrencies`（「另有 {n} 种外币未计入」），整格点击目标不变。**不得**把不同币种相加（UI-ACC-015）。
- BL-4：显示 `hub.kpis.*`（后端已折算为本位币），不显示上述附注行。

### 8.2 流程节点定义（C-FLOW `nodes`）

| key | 类型名（label） | 计数含义 key | BL-1～BL-3 计数来源 | BL-4 计数来源 | 节点点击目标 | `+` 新建目标 | `parent` | 起始阶段 |
|---|---|---|---|---|---|---|---|---|
| `quote` | `doc.type.quote` 报价单 | `bl.flow.pending` 待处理 | R7：`GET /ar/quotes?limit=1` → `status_counts.draft + .sent + .accepted` | `hub.flow.quote_open + hub.flow.quote_accepted` | `/ar/quotes?status=draft,sent,accepted` | `/ar/quotes/new` | — | BL-3 |
| `so` | `doc.type.so` 销售订单 | `bl.flow.open` 未完成 | R8：`GET /ar/orders?limit=1` → `status_counts.open + .partial` | `hub.flow.so_open` | `/ar/orders?status=open,partial` | `/ar/orders/new` | — | BL-3 |
| `invoice` | `doc.type.invoice` 发票 | `bl.flow.unpaid` 未结清 | R1 → `total_count` | `hub.flow.invoice_open` | `/ar/invoices?status=posted,partial` | `/ar/invoices/new` | — | BL-1 |
| `receipt` | `doc.type.receipt` 收款单 | `bl.flow.unallocated` 未核销 | R5 → `total_count` | `hub.flow.receipt_unallocated` | `/ar/receipts?status=unallocated` | `/ar/receipts/new` | — | BL-1 |
| `credit` | `doc.type.credit` 贷项通知单 | `bl.flow.unused` 未使用 | R6 → `total_count` | `hub.flow.credit_unused` | `/ar/credits?status=unallocated` | `/ar/credits/new` | `invoice` | BL-2 |

节点数组顺序即上表顺序；未到起始阶段的节点不放进数组（C-FLOW 自动调整连线，UI-TPL-HUB-004）。节点第二行：`{count} {计数含义}`；count 为 `null`（加载中）时显示 inline Loading；对应请求失败时显示 `—` 并在节点 Tooltip 显示 `ui.error.load`。

### 8.3 新增文案

| key | 中文 | English |
|---|---|---|
| `nav.group.ar` | 销售与应收 | Sales & Receivables |
| `nav.ar.hub` | 工作台 | Overview |
| `nav.ar.settings` | 应收设置 | Receivables settings |
| `arhub.kpi.balance` | 应收余额 | Receivables |
| `arhub.kpi.overdue` | 已逾期 | Overdue |
| `arhub.kpi.invoicedMtd` | 本月开票 | Invoiced this month |
| `arhub.kpi.receivedMtd` | 本月收款 | Received this month |
| `arhub.kpi.unallocated` | 未核销收款 / 贷项 | Unapplied receipts & credits |
| `arhub.list.overdue` | 已逾期发票 | Overdue invoices |
| `arhub.list.dueSoon` | 7 天内到期 | Due in 7 days |
| `arhub.list.acceptedQuotes` | 已接受待转换的报价 | Accepted quotes to convert |
| `arhub.list.unallocated` | 未核销的收款与贷项 | Unapplied receipts and credits |
| `arhub.empty.overdue` | 没有逾期发票 | No overdue invoices |
| `arhub.empty.dueSoon` | 未来 7 天没有到期的发票 | No invoices due in the next 7 days |
| `arhub.empty.acceptedQuotes` | 没有待转换的报价 | No quotes waiting to be converted |
| `arhub.empty.unallocated` | 没有未核销的收款或贷项 | No unapplied receipts or credits |
| `bl.flow.pending` | 待处理 | to handle |
| `bl.flow.open` | 未完成 | open |
| `bl.flow.unpaid` | 未结清 | unpaid |
| `bl.flow.unallocated` | 未核销 | unapplied |
| `bl.flow.unused` | 未使用 | unused |
| `bl.flow.new` | 新建{type} | New {type} |
| `bl.hub.new` | 新建 | New |
| `bl.hub.viewAll` | 查看全部 | View all |
| `bl.hub.moreCurrencies` | 另有 {n} 种外币未计入 | {n} other currencies not included |
| `bl.hub.getStarted` | 还没有任何单据。可以从{party}或{doc}开始。 | Nothing here yet. Start with {party} or {doc}. |
| `bl.hub.getStarted.party` | 新建客户 | a new customer |
| `bl.hub.getStarted.doc` | 新建发票 | a new invoice |
| `bl.col.number` | 单号 | Number |
| `bl.col.daysOverdue` | 逾期 | Overdue |
| `bl.col.validUntil` | 有效期至 | Valid until |
| `bl.col.unallocated` | 未核销 | Unapplied |
| `bl.days` | {n} 天 | {n} d |

复用现有：`party.customer`（客户）、`doc.due`（到期日）、`doc.date`（日期）、`doc.owing`（余额）、`doc.amount`（金额）、`ui.error.load`、`ui.action.retry`。`doc.type.*` 由 BL-00 §5 定义。

## 9. 表格列定义表

四个待办表共用 T-HUB UI-TPL-HUB-006 的列宽；下表逐表列出。所有表：不排序、不滚动、最多 10 行，`rowKey = id`，行 `Enter` / 双击 → 单据详情路由（BL-00 §4）。

### 9.1 A · 已逾期发票（R2 的 `items`；BL-4：`hub.lists.overdue`）

排序：到期日升序（逾期最久在前，R2 `sort=due`）。

| 列名称 | 顺序 | 默认宽 | 最小宽 | 最大宽 | 自适应 | 数据类型 | 编辑方式 | 对齐 | 数字格式 | 冻结 | 可见性 |
|---|---|---|---|---|---|---|---|---|---|---|---|
| `bl.col.number` 单号 | 1 | 120 | 120 | 120 | 固定 | `code`（`invoice_no`） | 只读 | 左 | — | — | 始终 |
| `party.customer` 客户 | 2 | flex | 120 | — | flex | `text`（`contact_name`，空 → `—`） | 只读 | 左 | — | — | 始终 |
| `bl.col.daysOverdue` 逾期 | 3 | 96 | 96 | 96 | 固定 | `number`（`today − due_date` 天数，前端计算） | 计算 | 右 | `bl.days`；> 60 天 `--color-error` | — | 始终 |
| 币种（无标题文字，`aria-label` = `ledger.currency`） | 4 | 48 | 48 | 48 | 固定 | `code`（`currency`） | 只读 | 左 | — | — | 仅当表内有任一行币种 ≠ 本位币 |
| `doc.owing` 余额 | 5 | 128 | 128 | — | 金额自适应 | `money`（`balance`） | 只读 | 右 | UI-ACC-001 | — | 始终 |

### 9.2 B · 7 天内到期（R9；BL-4：`hub.lists.due_soon`）

R9：`GET /ar/invoices?status=posted,partial&due_from={today}&due_to={today+6}&sort=due&limit=10`（`due_from` / `due_to` 为 BL-01 §2.1 需补充的参数，见 §13 缺口说明 OQ-BL-100）。列：单号、客户、`doc.due` 到期日（`date`，104，固定）、币种（同 9.1）、余额（同 9.1）。列宽与 9.1 相同，只把第 3 列换成到期日；到期日 = 今天的行该单元格文字 `--color-warning`。

### 9.3 C · 已接受待转换的报价（R10：`GET /ar/quotes?status=accepted&sort=-date&limit=10`；BL-4：`hub.lists.accepted_quotes`；起始阶段 BL-3）

列：单号（`quote_no`）、客户、`bl.col.validUntil` 有效期至（`date`，104；已过期时追加 C-BADGE `sm` warning「已过期」，文案 key 由 P-AR-QUOTE 定义）、币种、`doc.amount` 金额（`total`）。

### 9.4 D · 未核销的收款与贷项（R5 ∪ R6 的 `items`；BL-4：`hub.lists.unallocated`）

合并规则：R5 与 R6 的 `items` 合并后按日期升序（最早的未核销在前）取前 10；标题计数 = R5.`total_count` + R6.`total_count`。BL-1 时只有 R5。

| 列名称 | 顺序 | 默认宽 | 最小宽 | 最大宽 | 自适应 | 数据类型 | 编辑方式 | 对齐 | 数字格式 | 冻结 | 可见性 |
|---|---|---|---|---|---|---|---|---|---|---|---|
| `bl.col.number` 单号 | 1 | 120 | 120 | 120 | 固定 | `code`（收款 `payment_no` / 贷项 `credit_no`）+ 贷项行在单号后加 C-BADGE `sm` neutral `doc.type.credit` | 只读 | 左 | — | — | 始终 |
| `party.customer` 客户 | 2 | flex | 120 | — | flex | `text` | 只读 | 左 | — | — | 始终 |
| `doc.date` 日期 | 3 | 96 | 96 | 96 | 固定 | `date` | 只读 | 左 | — | — | 始终 |
| 币种 | 4 | 48 | 48 | 48 | 固定 | `code` | 只读 | 左 | — | — | 同 9.1 |
| `bl.col.unallocated` 未核销 | 5 | 128 | 128 | — | 金额自适应 | `money`（`unallocated`） | 只读 | 右 | UI-ACC-001 | — | 始终 |

行主动作：收款行 → `/ar/receipts/:id`；贷项行 → `/ar/credits/:id`。

## 10. 按钮定义表

| 按钮 | 位置 | 变体 | 文案 key | 快捷键 | 可用条件 | 确认 | 操作后 |
|---|---|---|---|---|---|---|---|
| 新建 | PageHeader 右组最右 | primary C-SPLITBUTTON（主体 = 新建发票） | `bl.hub.new`（主体文案）；菜单项 = 各 `doc.type.*` | `Alt+N` 打开菜单；菜单内加速键 报价 `Q`、订单 `O`、发票 `I`、收款 `R`、贷项 `C`（UI-TPL-HUB-007） | 始终 | 无 | 跳转对应 `…/new`；菜单只列已上线类型（§13） |
| 应收设置 | PageHeader 右组，「新建」左侧 | secondary + `Settings` | `nav.ar.settings` | — | 阶段 ≥ BL-2 时渲染 | 无 | 跳转 `/ar/settings` |
| KPI 格（5 个） | KPI 条 | 整格 link | §8.1 | — | 始终 | 无 | §8.1 点击目标 |
| 流程节点主体 | 流程图 | C-FLOW 节点 | §8.2 | `Enter` | 始终 | 无 | §8.2 节点目标 |
| 流程节点「+」 | 节点右上角 | C-ICONBUTTON 16 `Plus` | Tooltip `bl.flow.new`（`{type}` = 类型名） | 节点聚焦时 `+` | 始终 | 无 | §8.2 新建目标 |
| 查看全部（4 个） | 各待办面板标题栏右 | link | `bl.hub.viewAll` | — | 始终 | 无 | §12 步骤 4 的目标 |
| 重试 | 失败区块内 | link | `ui.action.retry` | — | 该区块请求失败 | 无 | 仅重发该区块的请求 |

「新建」主体（点击主体而非箭头）= 新建发票（AR 最常用单据，DD-BL-102）。

## 11. Tab 顺序及默认焦点

默认焦点：「新建」按钮主体（T-HUB §3）。Tab：应收设置 → 新建（主体 → 箭头）→ KPI 1…5 → 流程节点（按 §8.2 顺序，每节点 主体 → `+`）→ 待办 A 表格 → A 查看全部 → B 表格 → B 查看全部 → C … → D。`F6`：PageHeader → KPI → 流程图 → 待办区。表格内 `↑` `↓` 移行，`Enter` 打开单据。

## 12. 用户操作流程

1. 进入 `/ar`：阶段 BL-1～BL-3 并行发出 §8 / §9 列出的请求（R1～R10，按阶段取子集；同一请求被多个区块使用时只发一次）；BL-4 只发 `GET /ar/hub?as_of={today}`。
2. 各区块数据到达即渲染（UI-TPL-HUB-008），互不等待。
3. 用户点 KPI / 节点 / 待办行 → 跳转；按浏览器后退回到本页时重新请求（UI-TPL-HUB-009）。
4. 「查看全部」目标：A → `/ar/invoices?status=overdue&sort=due`；B → `/ar/invoices?status=posted,partial&due_from={today}&due_to={today+6}&sort=due`；C → `/ar/quotes?status=accepted`；D → `/ar/receipts?status=unallocated`。
5. 新账套提示：当 R1、R5（BL-2 起含 R6）均 `total_count = 0` 且 R3 无数据（BL-4：`hub.flow.*` 全为 0 且 `kpis.balance = 0`）时，MessageBar `info` 显示 `bl.hub.getStarted`，其中 `{party}` 为 link（`bl.hub.getStarted.party` → `/ar/customers/new`），`{doc}` 为 link（`bl.hub.getStarted.doc` → `/ar/invoices/new`）；可关闭，关闭状态存 `localStorage['citus.ui.hint.hub.ar']`。

## 13. 不同业务状态下的页面表现

按阶段渲染（UI-PAGE-AR-HUB-004；BL-00 §11）：

| 阶段 | KPI | 流程节点 | 待办区 | PageHeader | 「新建」菜单项 |
|---|---|---|---|---|---|
| BL-1 | 5 格（第 5 格只含收款） | 发票 → 收款 | A、B 一行；D 跨两列（只含收款，标题仍用 `arhub.list.unallocated`） | 新建 | 发票、收款 |
| BL-2 | 5 格（第 5 格含贷项） | 发票 → 收款；贷项挂在发票下 | 同 BL-1，D 含贷项 | 应收设置、新建 | 发票、收款、贷项通知单 |
| BL-3 | 同 BL-2 | 报价 → 订单 → 发票 → 收款；贷项挂在发票下 | A、B、C、D 2×2 | 同 BL-2 | 报价单、销售订单、发票、收款、贷项通知单 |
| BL-4 | 同 BL-3，数据来自 `hub` | 同 BL-3 | 同 BL-3 | 同 BL-2 | 同 BL-3 |

阶段由前端常量 `BL_STAGE`（`web/src/lib/featureStage.ts`，新增）决定，**不**做运行时探测（DD-BL-101）。未上线的节点、待办格、菜单项**不渲染**，不显示「即将推出」（BL-00 §11）。

数据状态：

| 情形 | 表现 |
|---|---|
| 某 KPI 值为 0 | 显示 `0.00`（KPI 不适用 UI-ACC-003 的空白规则：KPI 是汇总值，空白会被误读为未加载） |
| 已逾期 > 0 | 数值 `--color-error`（UI-TPL-HUB-002） |
| 待办表行数 = 0 | 面板内 C-EMPTY 行内形态，文案 `arhub.empty.*` |
| 逾期天数 > 60 | 该单元格 `--color-error` |

## 14. 加载、空数据及异常状态

同 T-HUB §5。补充：

| 情形 | 表现 |
|---|---|
| R1 失败 | KPI 1 显示 `—` + 格内 `retry` link；流程「发票」节点计数 `—` |
| R2 失败 | KPI 2 `—`；待办 A 面板内 C-ERROR 行内 + 重试 |
| R5 或 R6 失败 | KPI 5 `—`（不显示部分和）；待办 D C-ERROR；对应节点计数 `—` |
| 全部请求失败 | MessageBar `error` `ui.error.load` + 「重试」（重发全部） |
| BL-4 `hub` 请求失败 | 所有区块 C-ERROR / `—`；MessageBar 同上 |
| 403 | MessageBar `error` `ui.error.forbidden`（UI-FB-002；OQ-15：不按角色隐藏入口） |

## 15. 不同窗口尺寸下的表现

同 T-HUB §4。补充：1024–1279 待办区为 1 列时，「跨两列」规则不再适用（每格都是整行）。半宽面板在 1280 宽时的内宽 ≈ (1280 − 176 − 2×`--page-pad` − `--section-gap`) / 2 ≈ 530px；五列最小宽之和 = 120 + 120 + 96 + 48 + 128 = 512px，不出现横向滚动。

## 16. 与其他页面的一致性要求

- 与 P-AP-HUB 同构（BL-00 UI-BL-001）：同一实现组件、同一布局、同一快捷键；差异只有 P-AP-HUB §2 表列出的文案与节点。
- 点击目标 URL 的筛选参数必须能被对应列表页（T-DOCLIST）解析：`status` 支持逗号分隔的多个值（见 §13 OQ-BL-100 后的说明）。
- 金额格式、负数、币种显示遵守 09。

## 17. 必须保留的现有功能

不适用（新增页面）。现有 `ArPage.tsx` 的功能由 P-AR-INVOICE / P-AR-RECEIPT 承接；`/ar` 无参数时原为发票录入，现为本页 —— 由 UI-BL-022 的重定向保证带 `?view=` 的旧链接仍到达原功能。

## 18. 禁止修改的内容

- 后端接口与 `lib/api.ts` 现有函数签名；本页新增的请求函数（列表带参数版本、`hub`）作为新函数加入，不改旧函数。
- `lib/money.ts` 的函数（KPI 相加只用 `sumUnits`）。
- 路由前缀 `/c/:companyID/ar`。
- 现有 i18n key 的译文。

## 19. 验收标准

1. 阶段常量设为 BL-1：流程图只有「发票」「收款」两个节点、待办区三格（第三格跨两列）、无「应收设置」按钮、「新建」菜单只有两项。
2. 阶段常量设为 BL-3：4 个节点 + 贷项分支，待办 2×2。
3. 账套本位币 CAD，存在 USD 未结发票时：KPI 1 只显示 CAD 合计并出现「另有 1 种外币未计入」，数值不含 USD 金额。
4. `Alt+N` `I` 两次按键进入 `/ar/invoices/new`；`Alt+N` `R` 进入 `/ar/receipts/new`。
5. 点「已逾期」KPI → `/ar/invoices?status=overdue`，列表行数与工作台待办 A 标题计数一致。
6. 断开 `GET /ar/receipts`（模拟 500）：KPI 5 与待办 D 显示错误，其余区块正常，点重试只重发收款请求。
7. 新账套首次进入显示 getStarted 提示，关闭后刷新不再出现。
8. 切换为 EN 后无中文残留。
9. 1366×768：KPI 一行、无横向滚动；1024×768：KPI 3+2、待办 1 列。

## 附：本页提出的待确认 / 决策 / 例外

| 编号 | 类型 | 内容 |
|---|---|---|
| OQ-BL-100 | 待确认 | 「7 天内到期」需要按到期日筛选，BL-01 §2.1 只有单据日期 `from` / `to`。本期处理：要求列表接口增加 `due_from` / `due_to`（闭区间，按 `due_date`）；该参数上线前待办 B 不渲染（A、D 照常）。 |
| OQ-BL-101 | 待确认 | BL-01 §2.1 的 `totals[].balance` 对收款 / 贷项列表的含义未定义。本期处理：按「未核销金额」解释（与发票的「余额」同为「尚未结清的部分」）；后端若另起字段名，以后端为准并同步本页 §8.1。 |
| DD-BL-100 | 决策 | 阶段 BL-1～BL-3 工作台 KPI 只显示本位币单据的合计，外币以「另有 n 种外币未计入」提示；BL-4 起由 `hub` 接口折算为本位币。理由：前端不做汇率折算（UI-ACC-000），且不同币种不得相加（UI-ACC-015）。 |
| DD-BL-101 | 决策 | 业务线分阶段渲染由前端常量 `BL_STAGE` 控制，不做运行时接口探测。理由：探测会在每次进入时多发请求，且失败与「未上线」无法区分。 |
| DD-BL-102 | 决策 | 工作台「新建」SplitButton 的主体动作 = 新建发票（AR）/ 新建账单（AP）。理由：录入量最大的单据。 |
