# P-DASHBOARD · 账套概览

**必读最小文档集合**：[AI-IMPLEMENTATION-RULES.md](../AI-IMPLEMENTATION-RULES.md) → [02-Design-Tokens.md](../02-Design-Tokens.md) → [03-Layout-System.md](../03-Layout-System.md) §1–§4、§7、§9 → [templates/T-DASH.md](../templates/T-DASH.md) → [05-Data-Grid.md](../05-Data-Grid.md) §0、§A → [09-Accounting-Display.md](../09-Accounting-Display.md) §1–§3 → [components/07-feedback.md](../components/07-feedback.md) → 本文件。

## 1. Page ID

`P-DASHBOARD`

## 2. 页面名称

概览（Dashboard）。导航项与页面标题 `nav.home`。

## 3. 当前源文件路径

`web/src/pages/DashboardPage.tsx`（状态 `tb` `income` `sheet` `year` `asOf` `error` `loading`；函数 `load`、`totals`（useMemo）、`cash`（useMemo）、`fmt`、`barWidth`、`expenseTop`）。路由 `/c/:companyID`。

## 4. 继承的页面模板

T-DASH。

## 5. 使用的公共组件

C-PAGE、C-PANEL、C-DATAGRID、C-BUTTON、C-MENU（仅窄屏收纳快捷按钮时）、C-TOOLTIP、C-LOADING、C-EMPTY、C-ERROR。

## 6. 页面结构示意图

```
┌ PageHeader ─────────────────────────────────────────────────────────────┐
│ 首页   ACME Ltd. · 2026                [新建发票] [新建账单] [记一笔]    │
├ MessageBar ─────────────────────────────────────────────────────────────┤
│ ┌ KPI 条（64px，4 格等分）────────────────────────────────────────────┐ │
│ │ 净利润 · 2026    │ 收入 · 2026     │ 费用 · 2026     │ 1000 现金 余额 │ │
│ │ 21,000.00 CAD    │ 58,200.00 CAD   │ 37,200.00 CAD   │ 12,345.00 CAD →│ │
│ └────────────────────────────────────────────────────────────────────┘ │
│ ┌ Panel fill：报表 · 试算平衡                              查看全部 → ┐ │
│ │ 科目   │ 名称                              │      借方 │      贷方   │ │
│ │ 1000   │ 现金                              │ 12,345.00 │             │ │
│ │ …（唯一滚动区）                                                     │ │
│ └────────────────────────────────────────────────────────────────────┘ │
├ StatusBar：共 42 个科目                             CAD · 2026 · v0.04   ┤
```

## 7. 布局及尺寸

同 T-DASH §1–§2。KPI 4 格。

| 编号 | 级别 | 规则 |
|---|---|---|
| UI-PAGE-DASHBOARD-001 | MUST | 删除现有问候语（`dash.greeting` + `dash.afternoon`，后者恒为「下午好」与实际时间无关）、`dash.glance.title` 小标题、三张带阴影的卡片、占比条形（`barWidth`）、圆点列表（UI-TPL-DASH-005）。 |
| UI-PAGE-DASHBOARD-002 | MUST | 现有三张卡片的**数值**全部迁移为 KPI 格（§8）。现有「支出」卡片中的「费用最高的 3 个科目」列表与「利润与亏损」卡片中的收入 / 费用占比条**不保留**（T-DASH 只允许一行 KPI + 一张表；同样的信息在 P-REPORTS 损益表中完整可见，DD-063）。 |
| UI-PAGE-DASHBOARD-003 | MUST | 现有「支出」卡片副标题 `dash.exp.period`（「近 30 天」）与其数据不符（数据是**当前财年**的 `incomeStatement`）。MUST NOT 再显示「近 30 天」；费用 KPI 的标签用财年（§8）。 |
| UI-PAGE-DASHBOARD-004 | MUST | 币种：现有 `const cur = 'CAD'` 改为 `useCompany().BaseCurrency`（UI-ACC-014，显示修正）。 |
| UI-PAGE-DASHBOARD-005 | MUST | 现金 KPI 的取数规则**保持现有**：资产负债表中 `AccountCode === '1000'` 的行，值 = 借 − 贷；找不到该行 → `0.00`。科目代码 `1000` 写死属业务逻辑，本期不改（OQ-14）。标签：现有写死的 `1000 现金` 改为 `1000 {该行 AccountName}`（找不到该行时只显示 `1000`）+ `dash.bank.balance`。 |
| UI-PAGE-DASHBOARD-006 | MUST | 财年：现有 `load()` 内再次调用 `myCompanies()` 只为取 `FiscalYearStart`；改为 `currentFiscalYear(useCompany())`（UI-PAGE-005），`currentFiscalYear` 函数本身不改。`company` 未就绪前不发报表请求。 |
| UI-PAGE-DASHBOARD-007 | MUST | 所有求和改用 `lib/money.ts`（UI-ACC-000 允许的显示层修正）：收入 = Σ(`toUnits(Credit) − toUnits(Debit)`)（`AccountType === 'income'`）；费用 = Σ(`toUnits(Debit) − toUnits(Credit)`)（`'expense'`）；净利润 = 收入 − 费用；现金 = `netUnits(row)`。算法与现有 `totals` / `cash` 相同，仅把 `parseFloat` 换成整数运算；显示用 `fmtUnits`（取代 `toLocaleString(undefined, …)`，后者随浏览器区域变化）。 |

## 8. 字段定义表

本页没有输入字段。KPI 格定义（只读显示项，按字段表格式给出）：

| 字段名称 | 所属区域 | 顺序 | 控件类型 | 宽度 | 对齐 | 默认值来源 | 必填 | 可编辑 | Tab 序 | 验证规则来源 |
|---|---|---|---|---|---|---|---|---|---|---|
| `dash.pnl.net` 净利润 · {year} | KPI 条 | 1 | KPI 格（非链接） | 1fr | 左 | `incomeStatement(companyID, fy)` → UI-PAGE-DASHBOARD-007；负数按 UI-ACC-004 着色 | — | 否 | — | — |
| `dash.pnl.income` 收入 · {year} | KPI 条 | 2 | KPI 格（非链接） | 1fr | 左 | 同上 | — | 否 | — | — |
| `dash.pnl.expense` 费用 · {year} | KPI 条 | 3 | KPI 格（非链接） | 1fr | 左 | 同上 | — | 否 | — | — |
| `1000 {AccountName}` `dash.bank.balance` | KPI 条 | 4 | KPI 格（**链接**，目标 `/c/:id/entries`，Tooltip `dash.bank.all` —— 现有卡片底部链接「前往总账 »」的去向，保持） | 1fr | 左 | `balanceSheet(companyID, fy)` → UI-PAGE-DASHBOARD-005 | — | 否 | 快捷按钮之后 | — |

每格数值后跟币种代码（UI-TPL-DASH-001）。标签中的 `{year}` 是 `currentFiscalYear` 返回的数字，以 ` · ` 连接。

新增文案：

| key | 中文 | English |
|---|---|---|
| `dash.viewAll` | 查看全部 | View all |
| `dash.empty` | 还没有已过账的凭证 | No posted entries yet |
| `dash.count` | 共 {n} 个科目 | {n} accounts |
| `dash.err.load` | 加载失败 | Failed to load |

复用：`nav.home`、`dash.actions.invoice`、`dash.actions.bill`、`dash.actions.entry`、`dash.pnl.net`、`dash.pnl.income`、`dash.pnl.expense`、`dash.bank.balance`、`dash.bank.all`、`dash.report.title`、`ledger.trial`、`ledger.account`、`doc.name`、`ledger.debit`、`ledger.credit`、`report.computed.*`、`report.computedHint`。不再使用：`dash.greeting`、`dash.afternoon`、`dash.glance.title`、`dash.pnl.title`、`dash.exp.title`、`dash.exp.period`、`dash.exp.spent`、`dash.bank.title`、`dash.actions.showAll`（现为无行为的 `<span>`，删除）。

## 9. 表格列定义表

C-DATAGRID，行类型 `BalanceRow`，数据 `trialBalance(companyID, fy)`，`rowKey = r.AccountCode || 'computed:' + r.Computed`（现有）。不可排序（保持后端顺序）。Panel 标题 `{dash.report.title} · {ledger.trial}`。

| 列名称 | 顺序 | 默认宽 | 最小宽 | 最大宽 | 自适应 | 数据类型 | 编辑方式 | 对齐 | 数字格式 | 冻结 | 可见性 |
|---|---|---|---|---|---|---|---|---|---|---|---|
| `ledger.account` 科目（`r.AccountCode`；计算行为空） | 1 | 96 | 96 | 96 | 固定 | `code` | 只读 | 左 | — | 左 | 始终 |
| `doc.name` 名称（`r.Computed ? t('report.computed.' + r.Computed) : r.AccountName`） | 2 | — | 240 | — | flex | `text` | 只读 | 左 | — | — | 始终 |
| `ledger.debit` 借方（`r.Debit`） | 3 | 144 | 144 | — | 金额自适应 | `money` | 只读 | 右 | UI-ACC-001、UI-ACC-003 ①（0 → 空白） | — | 始终 |
| `ledger.credit` 贷方（`r.Credit`） | 4 | 144 | 144 | — | 金额自适应 | `money` | 只读 | 右 | 同上 | — | 始终 |

计算行（`r.Computed`）样式按 UI-ACC-020。无合计行（现有无；完整的带合计试算表在 P-REPORTS）。现有直接输出原始字符串（如 `1050.0000`）→ 按 UI-ACC-001 格式化。

## 10. 按钮定义表

| 按钮 | 位置 | 变体 | 文案 key | 快捷键 | 可用条件 | 确认 | 操作后 |
|---|---|---|---|---|---|---|---|
| 新建发票 | PageHeader 右，第 1 | secondary | `dash.actions.invoice` | — | 始终 | 无 | 跳转 `/c/:id/ar`（现有） |
| 新建账单 | PageHeader 右，第 2 | secondary | `dash.actions.bill` | — | 始终 | 无 | 跳转 `/c/:id/ap` |
| 记一笔 | PageHeader 右，第 3 | secondary | `dash.actions.entry` | — | 始终 | 无 | 跳转 `/c/:id/entries` |
| 查看全部 | 试算平衡 Panel 标题栏右 | link | `dash.viewAll` | — | 始终 | 无 | 跳转 `/c/:id/reports`（新增的便捷链接，T-DASH-004 允许） |
| 现金 KPI 格 | KPI 条第 4 格 | 整格链接 | — | `Enter` | 始终 | 无 | 跳转 `/c/:id/entries` |

快捷按钮只有现有的三个真实入口；现有文案后的 ` +` 去掉。它们是导航（`Link` 渲染为按钮外观）。本页没有主按钮、没有 ActionBar。

## 11. Tab 顺序及默认焦点

默认焦点：不设（UI-KEY-030）。顺序：新建发票 → 新建账单 → 记一笔 → 现金 KPI 格 → 查看全部 → 表格。

## 12. 用户操作流程

1. 进入：`company` 就绪 → `fy = currentFiscalYear(company)` → 并行 `trialBalance`、`incomeStatement`、`balanceSheet`（现有 `Promise.all`，保持）。
2. 阅读 KPI 与试算平衡；点击快捷按钮进入录入页。

本页不提交任何数据。

## 13. 不同业务状态下的页面表现

| 情形 | 表现 |
|---|---|
| 新账套（无凭证） | KPI 全部 `0.00`；表格 C-EMPTY |
| 净利润为负 | 净利润数值 `-x`，`--color-negative` |
| 账套无 1000 科目 | 现金 KPI 标签 `1000`，数值 `0.00`（现有行为） |
| viewer 角色 | 快捷按钮仍显示（现有如此；录入页由后端 403 裁决，OQ-15） |

## 14. 加载、空数据及异常状态

| 情形 | 表现 |
|---|---|
| 首次加载 | KPI 数值 `—`；表格 `skeleton-table` |
| 加载失败（现有三个请求用同一个 `Promise.all`，一个失败即全部失败） | KPI 数值 `—`（Tooltip 为错误文案）；表格 C-ERROR + 重试（重试 = 重新执行 `load`） |
| 无数据 | 表格 C-EMPTY `none`：标题 `dash.empty`，按钮 `dash.actions.entry` → `/c/:id/entries` |

## 15. 不同窗口尺寸下的表现

同 T-DASH §4。3 个快捷按钮在 1024 宽下可完整显示，不触发收纳。

## 16. 与其他页面的一致性要求

- 试算平衡表的列、格式与 P-REPORTS 试算平衡 Tab 的同名列一致（本页少「类型」「净额」列与合计行）。
- 净利润的算法与 P-REPORTS 损益表的 `netIncome` 结果必须相同（同一数据源、同一算法）。

## 17. 必须保留的现有功能

1. 当前财年的净利润、收入、费用。
2. 科目 1000 的余额（借 − 贷）。
3. 三个快捷入口：新建发票、新建账单、记一笔。
4. 试算平衡表（科目、名称、借方、贷方，含计算行的翻译名称）。
5. 财年取自账套的 `FiscalYearStart`（`currentFiscalYear`）。
6. 去总账页的链接。

## 18. 禁止修改的内容

- `trialBalance` / `incomeStatement` / `balanceSheet` 的调用与参数；`lib/fiscalYear.ts`。
- 净利润、收入、费用、现金的算法（只允许 UI-PAGE-DASHBOARD-007 的精确化）；现金科目代码 `1000`。
- 路由 `/c/:companyID`；后端任何代码。

## 19. 验收标准

1. T-DASH §7 全部通过。
2. 同一账套下，4 个 KPI 数值与改造前卡片上的对应数值相同（四舍五入到分）。
3. 页面无「你好 / 下午好」、无「近 30 天」、无 emoji、无条形图。
4. 本位币为 USD 的账套：KPI 与 StatusBar 显示 `USD`。
5. 试算平衡金额全部为 `1,234.56` 格式，借贷为 0 的格为空白。
6. 进入页面只产生 3 个报表请求（不再额外调用 `myCompanies`）。
