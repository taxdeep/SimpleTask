# P-REPORTS · 报表

**必读最小文档集合**：[AI-IMPLEMENTATION-RULES.md](../AI-IMPLEMENTATION-RULES.md) → [02-Design-Tokens.md](../02-Design-Tokens.md) → [templates/T-REPORT.md](../templates/T-REPORT.md) → [05-Data-Grid.md](../05-Data-Grid.md) §0、§A → [09-Accounting-Display.md](../09-Accounting-Display.md) §1、§3 → [components/04-navigation.md](../components/04-navigation.md)（C-TABS）→ 本文件。

## 1. Page ID

`P-REPORTS`。四个 Tab（`?view=`）：`trial` 试算平衡（默认）｜`balance` 资产负债表｜`income` 利润表｜`detail` 科目明细。

## 2. 页面名称

报表（Reports）。导航项与页面标题 `nav.reports`。Tab 标签（现有 key）：`ledger.trial`、`report.balance`、`report.income`、`report.detail`。

## 3. 当前源文件路径

`web/src/pages/ReportsPage.tsx`（状态 `tab` `tb` `sheet` `income` `detail` `detailCode`；函数 `load` `loadDetail` `natural` `creditNatural` `rowKey` `sectionTable`；子组件 `BalanceCheck`）。路由 `/c/:companyID/reports`；现有查询参数 `?account=<科目代码>`（打开即钻取到科目明细，全局搜索使用）保持；新增 `?view=`。

## 4. 继承的页面模板

T-REPORT。无例外。

| 编号 | 级别 | 规则 |
|---|---|---|
| UI-PAGE-REPORTS-001 | MUST | 当前 Tab：URL 有 `account` → `detail`（现有行为：`wantedAccount` 触发 `loadDetail`）；否则取 `view`；都没有 → `trial`。 |
| UI-PAGE-REPORTS-002 | MUST | 财年与日期来自现有 `useFiscalYear(companyID)` 的 `year`、`today`；页面没有年度 / 期间 / 日期选择控件（OQ-13）。 |

## 5. 使用的公共组件

C-PAGE、C-TABS、C-PANEL、C-DATAGRID、C-ACCOUNT、C-BADGE、C-BUTTON、C-MESSAGEBAR、C-LOADING、C-EMPTY、C-ERROR、C-TOOLTIP。

## 6. 页面结构示意图

```
┌ PageHeader：报表   2026 · 截至 2026-12-19 ────────────────────────────┐
├ Tabs：[试算平衡] 资产负债表  利润表  科目明细 ─────────────────────────┤
├ Toolbar：损益类科目为本年发生额（不含结转）…              [✓ 借贷平衡] ┤
├ MessageBar（仅不平衡时）──────────────────────────────────────────────┤
│ ┌ Panel ────────────────────────────────────────────────────────────┐│
│ │ 科目  │ 名称              │ 类型 │      借方 │      贷方 │      净额 ││
│ │ 1000  │ 现金              │ 资产 │ 12,345.00 │           │ 12,345.00 ││
│ │ 4000  │ 销售收入          │ 收入 │           │ 20,000.00 │-20,000.00 ││
│ │ …                                                                  ││
│ │       │ 合计              │      │ 32,345.00 │ 32,345.00 │      0.00 ││
│ └───────────────────────────────────────────────────────────────────┘│
├ StatusBar：共 42 个科目                             CAD · FY2026 · v… ┤

科目明细 Tab 的 Toolbar：
│ [← 返回]  科目 [1000 · 现金            ▾]                              │
```

## 7. 布局及尺寸

同 T-REPORT §1–§2。金额列 144px、代码列 96px、名称列 `flex`（min 240）（UI-TPL-REPORT-007）。

## 8. 字段定义表

| 字段名称 | 所属区域 | 顺序 | 控件类型 | 宽度 | 对齐 | 默认值来源 | 必填 | 可编辑 | Tab 序 | 验证规则来源 |
|---|---|---|---|---|---|---|---|---|---|---|
| `ledger.account` 科目 | Toolbar（仅 `detail` Tab） | 1 | C-ACCOUNT（`accounts` = 已加载的试算平衡行 `tb`，经 `accountOptions` 过滤掉计算行；`required`） | xl | 左 | `detailCode`（来自钻取或 `?account=`）；直接打开该 Tab 时为空 | 否 | 是 | 2（在「返回」之后） | 无；选中即调用现有 `loadDetail(code)` 并把 URL 写为 `?view=detail&account=<code>` |

其他 Tab 没有任何字段。Toolbar 说明文字：`trial` → `report.trialHint`；`balance` → `report.balanceHint`；`income` → `report.incomeHint`；`detail` → 无。

PageHeader 说明：`{year} · {t('report.asOf')} {today}`（现有显示为 `{year} · {asOf}`）。

新增文案：

| key | 中文 | English | 取代的硬编码 |
|---|---|---|---|
| `report.asOf` | 截至 | as of | — |
| `report.empty` | 本财年还没有已过账的凭证 | No posted entries in this fiscal year | — |
| `report.pickAccount` | 选择一个科目查看各期间的发生额与余额 | Pick an account to see its activity and balance by period | — |
| `report.count` | 共 {n} 个科目 | {n} accounts | — |
| `report.periodCount` | 共 {n} 个期间 | {n} periods | — |
| `report.col.activityDebit` | 本期发生 · 借方 | Activity · Debit | 现有拼接 `` `${t('report.activity')} · ${t('ledger.debit')}` ``（改为独立 key，译文不变） |
| `report.col.activityCredit` | 本期发生 · 贷方 | Activity · Credit | 同上 |
| `report.col.closingDebit` | 结转 · 借方 | Closing · Debit | 同上 |
| `report.col.closingCredit` | 结转 · 贷方 | Closing · Credit | 同上 |
| `report.sectionTotal` | {type}合计 | Total {type} | 现有拼接 `` `${类型} · ${t('report.total')}` `` |

其余硬编码：`'加载失败'` → `ui.error.load`；`✓` / `⚠` 字符 → 图标（C-BADGE / C-MESSAGEBAR 自带）。

## 9. 表格列定义表

四张表都是 C-DATAGRID，不可排序（UI-TPL-REPORT-006），无勾选、无行操作列。行数据与全部合计的算法沿用现有代码（UI-TPL-REPORT-002）：`fmt = fmtUnits(toUnits(v))`；`netUnits(r)` = 借 − 贷；`natural(r)` = 贷方性质类型（liability / equity / income）取 `−netUnits`，其余取 `netUnits`。

科目代码单元格（四表通用，现有 `codeCell` / `nameCell`）：普通行 → `link` 按钮（文字 = `AccountCode`，点击 = 钻取）；计算行（`r.Computed`）→ 代码格显示 `—`、名称 = `t('report.computed.<Computed>')`，两格带 Tooltip `report.computedHint`，行样式按 UI-ACC-020 计算行。`rowKey` = 现有 `rowKey(r)`。

### 9.1 试算平衡（`trial`；数据 `tb` = `trialBalance(companyID, year)`）

| 列名称 | 顺序 | 默认宽 | 最小宽 | 最大宽 | 自适应 | 数据类型 | 编辑方式 | 对齐 | 数字格式 | 冻结 | 可见性 |
|---|---|---|---|---|---|---|---|---|---|---|---|
| `ledger.account` 科目 | 1 | 96 | 96 | 96 | 固定 | `link`（代码） | 只读 | 左 | — | 左 | 始终 |
| `doc.name` 名称 | 2 | — | 240 | — | flex | `text` | 只读 | 左 | — | — | 始终 |
| `chart.type` 类型 | 3 | 88 | 88 | 88 | 固定 | `text`：`t('chart.type.' + AccountType)` | 只读 | 左 | — | — | 宽 < 1280 时隐藏 |
| `ledger.debit` 借方 | 4 | 144 | 144 | — | 金额自适应 | `money`：`r.Debit` | 只读 | 右 | UI-ACC-001；0 → 空白（UI-ACC-003①） | — | 始终 |
| `ledger.credit` 贷方 | 5 | 144 | 144 | — | 金额自适应 | `money`：`r.Credit` | 只读 | 右 | 同上 | — | 始终 |
| `chart.net` 净额 | 6 | 144 | 144 | — | 金额自适应 | `money`：`netUnits(r)`，`negativeRed` | 只读 | 右 | UI-ACC-001；0 → `0.00`（UI-ACC-003②） | — | 始终 |

`<tfoot>`（`total` 行）：名称列 `report.total`；借方 = `tbDebit`；贷方 = `tbCredit`；净额 = `tbDiff`（三者为现有变量；合计行 0 显示 `0.00`）。
平衡校验（现有 `BalanceCheck diff={tbDiff}`）：`tbDiff === 0n` → Toolbar 右侧 C-BADGE success `report.balanced`；否则 C-BADGE error + MessageBar `error`（不可关闭）：`{t('report.unbalanced')} {fmtUnits(|tbDiff|)}`。

### 9.2 资产负债表（`balance`；数据 `sheet` = `balanceSheet(companyID, year)`）

行序（现有 `bsSections` + `sectionTable`）：对 `asset`、`liability`、`equity` 依次输出：`heading` 行（`t('chart.type.<type>')`）→ 该类型的数据行（`groupLevel = 1`）→ `subtotal` 行（标签 `report.sectionTotal`，值 = `sumUnits(rows.map(natural))`）。

| 列名称 | 顺序 | 默认宽 | 最小宽 | 最大宽 | 自适应 | 数据类型 | 编辑方式 | 对齐 | 数字格式 | 冻结 | 可见性 |
|---|---|---|---|---|---|---|---|---|---|---|---|
| `ledger.account` 科目 | 1 | 96 | 96 | 96 | 固定 | `link` | 只读 | 左 | — | 左 | 始终 |
| `doc.name` 名称 | 2 | — | 240 | — | flex | `text` | 只读 | 左 | — | — | 始终 |
| `report.endBalance` 期末余额 | 3 | 144 | 144 | — | 金额自适应 | `money`：`natural(r)`，`negativeRed` | 只读 | 右 | UI-ACC-001；0 → `0.00` | — | 始终 |

`<tfoot>` 两行 `total`：`report.totalAssets` = `totalAssets`；`report.totalLiabEquity` = `totalLiabEquity`。
平衡校验：`bsDiff = totalAssets − totalLiabEquity`；= 0 → 徽标 `report.balanced`；≠ 0 → 徽标 error + MessageBar：`{t('report.bsUnbalanced')} {fmtUnits(|bsDiff|)}`。

### 9.3 利润表（`income`；数据 `income` = `incomeStatement(companyID, year)`）

行序（现有 `isSections`）：`income`、`expense` 两段，结构同 9.2；小计标签沿用现有专用 key：`report.totalIncome`、`report.totalExpense`。

| 列名称 | 顺序 | 默认宽 | 最小宽 | 最大宽 | 自适应 | 数据类型 | 编辑方式 | 对齐 | 数字格式 | 冻结 | 可见性 |
|---|---|---|---|---|---|---|---|---|---|---|---|
| `ledger.account` 科目 | 1 | 96 | 96 | 96 | 固定 | `link` | 只读 | 左 | — | 左 | 始终 |
| `doc.name` 名称 | 2 | — | 240 | — | flex | `text` | 只读 | 左 | — | — | 始终 |
| `report.activity` 本期发生 | 3 | 144 | 144 | — | 金额自适应 | `money`：`natural(r)`，`negativeRed` | 只读 | 右 | UI-ACC-001；0 → `0.00` | — | 始终 |

`<tfoot>` 一行 `total`：`report.netIncome` = `netIncome`（收入合计 − 费用合计；为负时 `--color-negative`，UI-ACC-004）。无平衡校验（Toolbar 右侧为空）。

### 9.4 科目明细（`detail`；数据 `detail.Periods` = `accountDetail(companyID, code)`）

Panel 标题：`{AccountCode} {AccountName}`（未加载完时显示 `detailCode`）。`rowKey` = `{FiscalYear}-{PeriodNo}`。

| 列名称 | 顺序 | 默认宽 | 最小宽 | 最大宽 | 自适应 | 数据类型 | 编辑方式 | 对齐 | 数字格式 | 冻结 | 可见性 |
|---|---|---|---|---|---|---|---|---|---|---|---|
| `report.period` 期间 | 1 | — | 260 | — | flex | `text`：`{FiscalYear}-P{PeriodNo 补零 2 位}` + ` · {StartDate} ~ {EndDate}`（后半段 `--color-text-muted`；现有格式） | 只读 | 左 | — | 左 | 始终 |
| `report.col.activityDebit` | 2 | 136 | 136 | — | 金额自适应 | `money`：`p.Debit` | 只读 | 右 | UI-ACC-001；0 → 空白 | — | 始终 |
| `report.col.activityCredit` | 3 | 136 | 136 | — | 金额自适应 | `money`：`p.Credit` | 只读 | 右 | 同上 | — | 始终 |
| `report.col.closingDebit` | 4 | 136 | 136 | — | 金额自适应 | `money`：`p.ClosingDebit` | 只读 | 右 | 同上 | — | 宽 < 1280 时隐藏 |
| `report.col.closingCredit` | 5 | 136 | 136 | — | 金额自适应 | `money`：`p.ClosingCredit` | 只读 | 右 | 同上 | — | 宽 < 1280 时隐藏 |
| `report.endBalance` 期末余额 | 6 | 144 | 144 | — | 金额自适应 | `money`：`p.Balance`（借 − 贷，后端值），`negativeRed` | 只读 | 右 | UI-ACC-001；0 → `0.00` | — | 始终 |

无 `<tfoot>`（现有无合计；各期间余额为滚动余额，不可相加）。无钻取（后端没有凭证明细查询接口，OQ-03）。

说明：现有三张主报表的借 / 贷零值显示为 `0.00`；按 UI-ACC-003① 改为方向列零值留空，这是全局显示规则的应用，数值不变。

## 10. 按钮定义表

| 按钮 | Tab | 位置 | 变体 | 文案 key | 快捷键 | 可用条件 | 确认 | 操作后 |
|---|---|---|---|---|---|---|---|---|
| 科目代码（钻取） | trial / balance / income | 代码单元格 | link | — | Current 行 `Enter` | 非计算行 | 无 | 现有 `loadDetail(code)`：切到 `detail`、清空旧明细并请求；URL → `?view=detail&account=<code>`；记住来源 Tab |
| 返回 | detail | Toolbar 最左 | ghost + `ArrowLeft` | `common.back` | — | 始终 | 无 | 回到来源 Tab（直接打开时回 `trial`；现有固定回 `trial`）；URL 去掉 `account` |
| 重试 | 任意 | C-ERROR 内 | secondary | `ui.action.retry` | — | — | 无 | 重新 `load()` / `loadDetail()` |

本页没有：打印、导出、刷新按钮、期间 / 年度选择、比较列（UI-TPL-REPORT-009；OQ-04、OQ-13）。数据在进入页面时加载；账套或财年变化时重新加载（现有 `useEffect([companyID, year])`）。

## 11. Tab 顺序及默认焦点

默认焦点：当前 Tab 表格的第一条数据行（`detail` 且未选科目时 = 科目选择器）。顺序：Tabs →（`detail`：返回 → 科目选择器）→ 表格。`Alt+1…4` 切换。表格内 ↑↓、`Enter` 钻取。

## 12. 用户操作流程

1. 进入：并行加载 `trialBalance`、`balanceSheet`、`incomeStatement`（现有 `Promise.all`；任一失败视为整体失败）。若 URL 带 `account` → 同时 `loadDetail`。
2. 浏览试算平衡 → `Alt+2` / `Alt+3` 切换（无请求）。
3. 在任一报表的科目行按 `Enter` → 科目明细；在明细 Toolbar 可直接换科目；「返回」回到来源报表，表格滚动位置与 Current 行保持（面板常驻）。

## 13. 不同业务状态下的页面表现

| 状态 | 表现 |
|---|---|
| 试算平衡 / 资产负债表平衡 | Toolbar 右 C-BADGE success `report.balanced` |
| 不平衡 | C-BADGE error（文案 = 差额绝对值）+ MessageBar（§9.1 / §9.2） |
| 存在计算行（未结转损益等） | 按 UI-ACC-020 计算行样式显示，不可钻取 |

期间是否已关闭不影响本页显示。所有角色只读。

## 14. 加载、空数据及异常状态

| 情形 | 表现 |
|---|---|
| 三张主报表首次加载 | 各 Tab 表格 `skeleton-table`；平衡徽标不显示 |
| 主报表加载失败 | 三个 Tab 均为 C-ERROR + 重试（一次重试重新加载三者） |
| 某报表无行 | C-EMPTY `report.empty`；`<tfoot>` 仍显示（值 `0.00`） |
| `detail` 未选科目 | C-EMPTY `report.pickAccount` |
| `detail` 加载中 | `skeleton-table`（现有为一行「加载中…」） |
| `detail` 加载失败 | C-ERROR + 重试（现有为页面级错误） |
| `detail` 无期间数据 | C-EMPTY `report.noDetail`（现有） |
| `?account=` 指向不存在的科目 | 按「加载失败」处理，显示后端错误文案 |

## 15. 不同窗口尺寸下的表现

同 T-REPORT §4。1024 宽：试算平衡隐藏「类型」列（96+240+144×3 = 768px）；科目明细隐藏两列结转（260+136×2+144 = 676px）。均不横向滚动。

## 16. 与其他页面的一致性要求

- 借 / 贷列标题、顺序、宽度规则与 P-JOURNAL 一致（UI-ACC-016）。
- 科目显示为 `代码` + `名称` 两列（UI-ACC-019），与 P-CHART 一致。
- P-DASHBOARD 内嵌的试算平衡使用与 §9.1 相同的列定义（去掉「类型」列可由该页声明）。
- P-JOURNAL 的「试算平衡」按钮落到 `?view=trial`。

## 17. 必须保留的现有功能

1. 四个报表及其现有算法、分组、小计、合计。
2. 试算平衡与资产负债表的平衡校验及差额提示。
3. 计算行（未结转损益）的名称与提示。
4. 点击科目代码钻取到科目明细；`?account=` 直达科目明细。
5. 科目明细按期间显示：本期借贷发生、结转借贷、期末余额，期间标签含起止日期。
6. 报表说明文字（三条 hint）。
7. 显示当前财年与日期。
8. 进入页面一次加载三张主报表，切换不再请求。

## 18. 禁止修改的内容

- `trialBalance` / `balanceSheet` / `incomeStatement` / `accountDetail` 的调用与参数（`year` 来自 `useFiscalYear`）。
- `natural`、`creditNatural`、`netUnits`、`sumUnits`、各小计与合计、`tbDiff`、`bsDiff`、`netIncome` 的算式与符号约定。
- 行的分段顺序（资产 → 负债 → 权益；收入 → 费用）与段内顺序（接口返回顺序）。
- 路由与 `?account=` 的含义。后端任何代码。

## 19. 验收标准

1. T-REPORT §7 全部通过。
2. 同一账套下，四张报表每个单元格的数值与改造前一致（零值的显示形式按 UI-ACC-003 除外）。
3. `/c/x/reports?account=1000` 直接显示科目 1000 的明细；「返回」到试算平衡。
4. 从资产负债表钻取再「返回」：回到资产负债表且滚动位置不变。
5. 人为构造不平衡数据：红色徽标与 MessageBar 同时出现，差额数值正确。
6. 计算行不可点击、不可 `Enter` 钻取。
7. 1024 宽下各表无横向滚动；金额不被截断。
8. 切 EN 后无中文残留。
