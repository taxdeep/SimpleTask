# P-AP-AGING · 账龄与付款计划

**必读最小文档集合**：[P-AR-AGING.md](P-AR-AGING.md)（本页的对称页，账龄视图以它为准）→ [business-lines/BL-00-Overview.md](../business-lines/BL-00-Overview.md)（§2.3）→ [business-lines/BL-01-Backend-Requirements.md](../business-lines/BL-01-Backend-Requirements.md) §2.12、§2.14 → [templates/T-AGING.md](../templates/T-AGING.md)（§1～§3）→ 本文件。

> 按 UI-PAGE-006：账龄视图与 P-AR-AGING 是同一组件（`kind="ap"`），本页给出完整的字段 / 列 / 按钮表；流程与状态写「同 P-AR-AGING 第 n 节」。AP 独有的「付款计划」视图在本页完整定义。

## 1. Page ID

`P-AP-AGING`。路由 `/c/:id/ap/aging?mode=aging|plan&…`。阶段 BL-4。子视图：

| 子视图 | `?mode=` | 参数 |
|---|---|---|
| A 账龄 `P-AP-AGING-AGING` | `aging`（默认） | `as_of` `basis` `cur` `q` `overdue`（同 P-AR-AGING） |
| B 付款计划 `P-AP-AGING-PLAN` | `plan` | `from`（起始周一）`weeks`（4 / 8 / 13）`cur` `q` |

## 2. 页面名称

账龄与付款计划（AP aging & payment plan）。Rail 子项与标题新增 key `nav.ap.aging`。

## 3. 当前源文件路径

不适用：现有系统没有应付账龄。目标文件：`web/src/pages/aging/AgingPage.tsx`（与 P-AR-AGING 共用，`kind="ap"`）、`AgingTable.tsx`、`AgingDrawerAp.tsx`、`PaymentPlanTable.tsx`。API 客户端：`getAging(companyID, 'ap', …)`、`getAgingDetail(companyID, 'ap', …)`、`getPaymentPlan(companyID, { from, weeks, currency })`（BL-01 §2.12、§2.14）。

## 4. 继承的页面模板

T-AGING：A 为账龄变体（§1～§2），B 为付款计划视图（§3）。

## 5. 使用的公共组件

同 P-AR-AGING §5，去掉 C-TIMELINE、C-INPUT、C-MONEY（AP 抽屉无表单）。

## 6. 页面结构示意图

### A 账龄

```
┌ PageHeader：账龄与付款计划                                   [导出 CSV] [打印]  ┐
├ Toolbar：(账龄│付款计划) 截止日 [2026-12-20] 依据 (到期日│单据日期) 币种 [CAD] [🔍 供应商…] ☐ 只看逾期 ┤
│ 供应商        │未到期│ 1–30│31–60│61–90│ >90 │ 合计 │未核销│最近付款│ ┌ 抽屉 480 ────────────┐
│ ▸ Delta Supply│3,400 │  900│     │     │     │4,300 │      │12-05  │ │ Delta Supply      [X] │
│ …                                                                  │ │ 合计 4,300 · 逾期 900 │
│ 合计 / 占比                                                         │ │ 打开供应商 · 批量付款 │
│                                                                    │ │ 单号    到期日   余额  │
│                                                                    │ │ BILL-88 11-30  900.00 │
│                                                                    │ │ BILL-91 12-28 3,400.00│
│                                                                    │ │        [登记付款 ▸]    │
│                                                                    │ └───────────────────────┘
```

### B 付款计划

```
├ Toolbar：(账龄│付款计划) 起始周 [2026-12-14] 周数 (4│8│13) 币种 [CAD] [🔍 供应商…]           ┤
│ 供应商 (固定) │ 已逾期  │ 12-14 │ 12-21 │ 12-28 │ 01-04 │ … │ 合计    │
│ Delta Supply  │  900.00 │       │       │3,400.00│      │   │ 4,300.00│
│ …                                                                    │
│ 合计          │  …                                                   │
```

## 7. 布局及尺寸

- Toolbar 第一个控件为模式切换 C-SEGMENTED（`aging.mode.aging`「账龄」/ `aging.mode.plan`「付款计划」，`?mode=`，快捷键 `Alt+1` / `Alt+2`）。切换模式时其余 Toolbar 控件替换为该模式的控件，Toolbar 高度不变。
- A：同 P-AR-AGING §7；抽屉内容见 §7.1。
- B：表格 Panel 占满 Body；供应商列冻结在左，合计列冻结在右；周列总宽超出时横向滚动。
- 付款计划没有抽屉。

### 7.1 A 的抽屉（AP 版）

自上而下：①摘要行（合计、其中逾期）②链接行：`aging.openVendor`「打开供应商」→ `/ap/vendors/<id>?tab=open`；`aging.payBills`「批量付款」→ `/ap/pay-bills?party=<id>` ③小标题 `aging.openBills` ④C-DATAGRID（紧凑，不滚动时最多显示全部行；抽屉内部滚动）列：单号 120（link）· 到期日 104 · 余额 128（右对齐）；数据 = 该供应商的账龄明细（与父行展开所用接口相同，共用缓存）⑤底部右对齐 primary「登记付款」（`ap.registerPayment`，尾图标 `ChevronRight`）→ `/ap/payments/new?party=<id>`。

## 8. 字段定义表

### 8.1 A 账龄 Toolbar

| 字段名称 | 所属区域 | 顺序 | 控件类型 | 宽度 | 对齐 | 默认值来源 | 必填 | 可编辑 | Tab 序 | 验证规则来源 |
|---|---|---|---|---|---|---|---|---|---|---|
| `aging.mode` 模式 | Toolbar | 1 | C-SEGMENTED（账龄 / 付款计划） | 内容宽 | 左 | `?mode=`，缺省 `aging` | 是 | 是 | 3 | 无 |
| `aging.asOf` 截止日 | Toolbar | 2 | C-DATEPICKER | md | 左 | `?as_of=`，缺省今天 | 是 | 是 | 4 | 同 P-AR-AGING §8.1 |
| `aging.basis` 依据 | Toolbar | 3 | C-SEGMENTED（到期日 / 单据日期） | 内容宽 | 左 | `?basis=`，缺省 `due` | 是 | 是 | 5 | 无 |
| `party.currency` 币种 | Toolbar | 4 | C-CURRENCY（必选） | xs | 左 | `?cur=`，缺省账套本位币 | 是 | 是 | 6 | C-CURRENCY 项 10 |
| 搜索 | Toolbar | 5 | C-SEARCHBOX，placeholder `aging.searchPhVendor` | 240 | 左 | `?q=` | 否 | 是 | 7 | 无（前端过滤） |
| `aging.overdueOnly` 只看逾期 | Toolbar | 6 | C-CHECKBOX | 内容宽 | 左 | `?overdue=1` | 否 | 是 | 8 | 无（前端过滤） |

### 8.2 B 付款计划 Toolbar

| 字段名称 | 所属区域 | 顺序 | 控件类型 | 宽度 | 对齐 | 默认值来源 | 必填 | 可编辑 | Tab 序 | 验证规则来源 |
|---|---|---|---|---|---|---|---|---|---|---|
| `aging.mode` 模式 | Toolbar | 1 | C-SEGMENTED | 内容宽 | 左 | `plan` | 是 | 是 | 3 | 无 |
| `payplan.from` 起始周 | Toolbar | 2 | C-DATEPICKER（选中任意日期后自动归一为该日所在周的星期一，字段显示归一后的日期） | md | 左 | `?from=`，缺省本周一（以浏览器本地日期计算，周一为一周第一天） | 是 | 是 | 4 | 新增：归一规则 UI-PAGE-AP-AGING-001 |
| `payplan.weeks` 周数 | Toolbar | 3 | C-SEGMENTED：4 / 8 / 13 | 内容宽 | 左 | `?weeks=`，缺省 8 | 是 | 是 | 5 | 无 |
| `party.currency` 币种 | Toolbar | 4 | C-CURRENCY（必选） | xs | 左 | `?cur=`，缺省账套本位币 | 是 | 是 | 6 | C-CURRENCY 项 10 |
| 搜索 | Toolbar | 5 | C-SEARCHBOX，placeholder `aging.searchPhVendor` | 240 | 左 | `?q=` | 否 | 是 | 7 | 无（前端过滤） |

| 编号 | 级别 | 规则 |
|---|---|---|
| UI-PAGE-AP-AGING-001 | MUST | 起始周归一：`from = date − ((date.getDay() + 6) % 7)` 天（周一 = 0）。URL 中的 `from` 若不是周一，同样归一后 `replace` URL。 |
| UI-PAGE-AP-AGING-002 | MUST | 付款计划的数据来自 BL-01 §2.14 `GET /ap/payment-plan?from=&weeks=&currency=`；后端返回按周汇总，前端把 `weeks[].bills[]` 按供应商透视为行（每个单元格 = 该供应商该周到期的账单余额之和，用 `sumUnits` 精确求和）。「已逾期」列 = 到期日 < `from` 且余额 > 0 的账单（后端需在响应中单列 `overdue`，见 OQ-BL-185）。 |
| UI-PAGE-AP-AGING-003 | MUST | 模式切换不丢失另一模式的参数：两组参数同时保留在 URL 中（例如 `?mode=plan&from=…&weeks=8&as_of=…&basis=due`），切回时直接使用。 |

### 8.3 新增文案（P-AR-AGING §8.4 之外）

| key | 中文 | English |
|---|---|---|
| `nav.ap.aging` | 账龄与付款计划 | Aging & payment plan |
| `aging.mode` | 视图 | View |
| `aging.mode.aging` | 账龄 | Aging |
| `aging.mode.plan` | 付款计划 | Payment plan |
| `aging.col.vendor` | 供应商 | Vendor |
| `aging.col.lastPayment` | 最近付款 | Last payment |
| `aging.openVendor` | 打开供应商 | Open vendor |
| `aging.payBills` | 批量付款 | Pay bills |
| `aging.openBills` | 未结账单 | Open bills |
| `aging.status.summaryVendor` | 共 {n} 位供应商 · 逾期 {m} 位 · 截止 {date} | {n} vendors · {m} overdue · as of {date} |
| `aging.print.titleAp` | 应付账龄表 | Payables aging |
| `aging.export.fileNameAp` | 应付账龄_{date}.csv | ap-aging-{date}.csv |
| `payplan.from` | 起始周 | Starting week |
| `payplan.weeks` | 周数 | Weeks |
| `payplan.col.overdue` | 已逾期 | Overdue |
| `payplan.col.week` | {date} 周 | Week of {date} |
| `payplan.empty` | 所选期间没有到期的账单 | No bills due in this period |
| `payplan.print.title` | 付款计划 | Payment plan |
| `payplan.status.summary` | {n} 位供应商 · {from} 起 {weeks} 周 | {n} vendors · {weeks} weeks from {from} |
| `payplan.note.gross` | 未扣除未核销付款与贷项 | Unapplied payments and credits not deducted |

## 9. 表格列定义表

### 9.A 账龄

与 P-AR-AGING §9 相同，替换：第 1 列标题 `aging.col.vendor`；第 9 列标题 `aging.col.lastPayment`（最近付款日）；子行单号 link → `/ap/bills/<docId>`（或付款 / 供应商贷项详情）。

### 9.B 付款计划（行类型 `PlanRow`，`rowKey = party_id`；默认按合计降序，列头可排序）

| 列名称 | 顺序 | 默认宽 | 最小宽 | 最大宽 | 自适应 | 数据类型 | 编辑方式 | 对齐 | 数字格式 | 冻结 | 可见性 |
|---|---|---|---|---|---|---|---|---|---|---|---|
| `aging.col.vendor` 供应商 | 1 | 220 | 220 | 320 | 固定（横向滚动时冻结；无横向滚动时吸收剩余宽度至 320） | `text` | 只读 | 左 | — | 左 | 始终 |
| `payplan.col.overdue` 已逾期 | 2 | 128 | 128 | — | 金额自适应，sortable | `money`（> 0 → `--color-error`；0 → 空白） | 只读 | 右 | UI-ACC-001/003 | — | 始终 |
| 第 k 周（k = 1…weeks；标题 `payplan.col.week`，日期格式 `MM-DD`，Tooltip 为完整起止日期 `YYYY-MM-DD ~ YYYY-MM-DD`） | 3…(2+weeks) | 112 | 112 | — | 金额自适应，sortable | `money`（0 → 空白） | 只读 | 右 | UI-ACC-001/003 | — | 始终 |
| `aging.col.total` 合计 | 最后 | 128 | 128 | — | 金额自适应，sortable（默认降序） | `money`，600 | 只读 | 右 | UI-ACC-001 | 右 | 始终 |

合计行固定在底部：各列求和。13 周时总宽 = 220 + 128 + 13×112 + 128 = 1932px，超出时横向滚动（供应商列、合计列冻结）。

## 10. 按钮定义表

| 按钮 | 位置 | 变体 | 文案 key | 快捷键 | 可用条件 | 确认 | 操作后 |
|---|---|---|---|---|---|---|---|
| 导出 CSV | PageHeader 右 | secondary + `Download` | `bl.export.csv` | — | 数据非空 | 无 | A：同 P-AR-AGING，文件名 `aging.export.fileNameAp`；B：列 = 供应商、已逾期、各周（列名用完整周起始日期）、合计 |
| 打印 | PageHeader 右 | secondary + `Printer` | `bl.print` | `Ctrl+P` | 数据已加载 | 无 | 同 P-AR-AGING §12-6；B 的页眉标题 `payplan.print.title`，A4 横向 |
| 展开 / 折叠、打开抽屉、关闭抽屉、单号 | A | 同 P-AR-AGING §10 | 同 | 同 | 同 | 无（AP 抽屉无表单，关闭不做脏检查） | 同 |
| 打开供应商 / 批量付款 | A 抽屉链接行 | link | `aging.openVendor` / `aging.payBills` | — | 始终 | 无 | §7.1 |
| 登记付款 | A 抽屉底部 | primary + 尾图标 `ChevronRight` | `ap.registerPayment` | `Alt+R`（焦点在抽屉内） | 供应商启用（停用时 Disabled，`bl.err.partyInactive`） | 无 | → `/ap/payments/new?party=<id>` |
| 单元格钻取 | B 金额单元格 | 双击 / `Enter`（Current 单元格） | — | `Enter` | 单元格金额 > 0 | 无 | 周列 → `/ap/pay-bills?party=<id>&due_to=<该周星期日>`；已逾期列 → `/ap/pay-bills?party=<id>&due_to=<from − 1 天>`；合计列 → `/ap/pay-bills?party=<id>&due_to=<最后一周星期日>`（参数约定见 OQ-BL-184） |

B 的表格为**单元格导航**（`←` `→` 在金额单元格间移动，Current 单元格有焦点框）；这是 C-DATAGRID 行导航之外的形态，由 T-AGING §3 引入，实现为 C-DATAGRID 的 `cellNavigation` 选项（见 OQ-BL-184）。

## 11. Tab 顺序及默认焦点

A：默认焦点 截止日；Tab：导出 → 打印 → 模式 → 截止日 → 依据 → 币种 → 搜索 → 只看逾期 → 表格 → 抽屉（关闭 → 打开供应商 → 批量付款 → 账单表 → 登记付款）。
B：默认焦点 起始周；Tab：导出 → 打印 → 模式 → 起始周 → 周数 → 币种 → 搜索 → 表格（Current 单元格 = 第一行「已逾期」列）。

## 12. 用户操作流程

A：同 P-AR-AGING §12 第 1～3、6、7 步（接口 `/ap/aging`），第 4、5 步改为：父行 `Ctrl+Enter` → 抽屉列出未结账单 → 「登记付款」或「批量付款」。

B：
1. 切到「付款计划」：`GET /ap/payment-plan?from=<本周一>&weeks=8&currency=<base>` → 透视成表。
2. 改起始周 / 周数 / 币种 → 重新请求。
3. 双击某供应商某周金额 → P-AP-PAYBILLS，已预选该供应商到期日 ≤ 该周日的账单。
4. 打印 / 导出。

## 13. 不同业务状态下的页面表现

A：同 P-AR-AGING §13（「承诺付款」行不适用）。B：

| 状态 | 表现 |
|---|---|
| 供应商只有逾期账单 | 仅「已逾期」与「合计」有值 |
| 账单无到期日 | 后端按单据日期计入（OQ-BL-185）；前端不特殊处理 |
| 未核销付款 / 供应商贷项 | 付款计划**不**扣减（计划显示应付账单余额）；StatusBar 追加 `--text-sm` muted 说明 `payplan.note.gross`（「未扣除未核销付款与贷项」） |

追加文案：`payplan.note.gross`：未扣除未核销付款与贷项 / Unapplied payments and credits not deducted。

## 14. 加载、空数据及异常状态

A：同 P-AR-AGING §14（无催收部分）。B：首次加载表格 skeleton（列数 = 2 + weeks + 1）；空 → C-EMPTY `payplan.empty`；失败 → C-ERROR + 重试。

## 15. 不同窗口尺寸下的表现

A：同 P-AR-AGING §15。B：所有宽度下供应商列与合计列冻结；1024–1279 时 13 周模式横向滚动距离最大，其余不变。

## 16. 与其他页面的一致性要求

替换表（P-AR-AGING → P-AP-AGING 账龄视图）：

| 项 | P-AR-AGING | P-AP-AGING |
|---|---|---|
| 接口 | `/ar/aging`、`/ar/aging/{id}` | `/ap/aging`、`/ap/aging/{id}` |
| 首列 | 客户 | 供应商 |
| 末列 | 最近收款 | 最近付款 |
| 抽屉 | 催收记录（新增表单 + 时间线）、打开客户、生成对账单 | 未结账单、打开供应商、批量付款、登记付款 |
| Toolbar | 无模式切换 | 首位为模式切换（账龄 / 付款计划） |
| 额外视图 | — | 付款计划 |

- 付款计划的双击目标页 P-AP-PAYBILLS 须接受 `?party=&due_to=`（见 OQ-BL-184）。

## 17. 必须保留的现有功能

不适用：现有系统没有应付账龄与付款计划页面，本页为新增。

## 18. 禁止修改的内容

同 P-AR-AGING §18（AP 版：不在本页登记付款，只跳转）；付款计划的金额只由后端按周汇总的账单余额透视而来，前端不按到期日自行分周。

## 19. 验收标准

1. A：P-AR-AGING §19 第 1～3、6～8 条（AP 版）通过。
2. B：起始周选择 2026-12-17（周四）→ 字段与 URL 显示 2026-12-14。
3. B：13 周时供应商列与合计列冻结、横向滚动平滑；合计行各列 = 各行之和。
4. B：双击某周单元格进入批量付款页，预选账单的到期日都 ≤ 该周星期日。
5. 模式来回切换后两组参数均保留在 URL 中。
6. 与 P-AR-AGING 截图叠加（账龄视图）：差异只在 §16 替换表所列项。

## 本页登记

| 编号 | 类型 | 内容 |
|---|---|---|
| OQ-BL-184 | 待确认（上游矛盾） | ①T-AGING §3 与本页使用 `/ap/pay-bills?party=&due_to=`，但 BL-00 UI-BL-020 规定新建路由「只有」`party` `from` `copy` `doc` 四个参数，需在 UI-BL-020 中为 P-AP-PAYBILLS 增补 `due_to`；②付款计划需要「单元格导航」，C-DATAGRID 规范（05 §A）目前只有行导航，需增补 `cellNavigation` 选项。本期处理：按本页实现，待上游文档补登 |
| OQ-BL-185 | 待确认 | `payment-plan` 接口需单列「已逾期」（到期日 < `from`）并明确无到期日账单的归属。本期处理：前端期望响应含 `overdue: { total, bills[] }`；无到期日的账单由后端按单据日期归周 |
