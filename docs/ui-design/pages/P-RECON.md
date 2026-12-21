# P-RECON · 银行对账

**必读最小文档集合**：[AI-IMPLEMENTATION-RULES.md](../AI-IMPLEMENTATION-RULES.md) → [02-Design-Tokens.md](../02-Design-Tokens.md) → [templates/T-RECON.md](../templates/T-RECON.md) → [templates/T-DIALOG.md](../templates/T-DIALOG.md) → [05-Data-Grid.md](../05-Data-Grid.md) §0、§A → [components/03-accounting-inputs.md](../components/03-accounting-inputs.md) → [09-Accounting-Display.md](../09-Accounting-Display.md) §1 → [07-Action-System.md](../07-Action-System.md) §4、§5、§7 → 本文件。

## 1. Page ID

`P-RECON`

## 2. 页面名称

银行对账（Bank Reconciliation）。导航项 `nav.reconcile`；页面标题 `recon.title`。

## 3. 当前源文件路径

`web/src/pages/ReconcilePage.tsx`（状态 `accountID` `stmtDate` `stmtBal` `serviceCharge` `serviceAccount` `interest` `interestAccount` `history` `report` `hideAfter`；函数 `reload` `input` `begin` `saveStatement` `tick` `complete` `discard` `undoLast` `lastMonthEnd`；子组件 `ReconColumn`）。路由 `/c/:companyID/reconcile`，查询参数 `?account=<银行账户 id>`（保持）。
`web/src/components/BankReconciliation.tsx` 是未被引用的旧实现，不作为依据（TASK-090 删除）。

## 4. 继承的页面模板

T-RECON（三种模式 `HOME` / `EDIT` / `VIEW`）。对话框 D-RECON-BEGIN 遵守 T-DIALOG。

模式判定（现有逻辑，保持）：`report === null` → `HOME`；`report.status === 'draft'` → `EDIT`；`report.status === 'completed'` → `VIEW`。`reload()` 在未指定 id 时会自动打开该账户的草稿对账（`list.find(r => r.status === 'draft')`）—— 因此**账户存在草稿时进入页面直接是 `EDIT`**，`HOME` 只在没有草稿时出现。

## 5. 使用的公共组件

C-PAGE、C-COMBOBOX、C-CHECKBOX、C-PANEL、C-DATAGRID、C-BADGE、C-ACTIONBAR、C-BUTTON、C-DIALOG、C-FIELD、C-DATEPICKER、C-MONEY、C-ACCOUNT、C-CONFIRM、C-TOAST、C-MESSAGEBAR、C-LOADING、C-EMPTY、C-ERROR、C-TOOLTIP。

## 6. 页面结构示意图

同 T-RECON §2（三种模式的完整示意）。D-RECON-BEGIN：

```
┌ 开始对账                                              [X] ┐
├───────────────────────────────────────────────────────────┤
│ 对账单日期 *     [2026-11-30]                             │
│ 期初余额          12,345.00 CAD        （计算，只读）      │
│ 期末余额 *       [      13,200.00]  CAD                   │
│ 服务费           [          15.00]  CAD                   │
│   费用科目       [6200 · 银行手续费            ▾]         │
│                  银行已扣但账面未记的费用，完成时自动…     │
│ 利息收入         [           2.10]  CAD                   │
│   收入科目       [4900 · 利息收入              ▾]         │
│                  银行已付但账面未记的利息，完成时自动…     │
├───────────────────────────────────────────────────────────┤
│                                    [取消]  [开始对账]     │
└───────────────────────────────────────────────────────────┘
```

## 7. 布局及尺寸

同 T-RECON §2–§3。汇总 Panel 的项目与顺序见 §8.3。

## 8. 字段定义表

### 8.1 Toolbar

| 字段名称 | 所属区域 | 顺序 | 控件类型 | 宽度 | 对齐 | 默认值来源 | 必填 | 可编辑 | Tab 序 | 验证规则来源 |
|---|---|---|---|---|---|---|---|---|---|---|
| `recon.selectAccount` 账户 | Toolbar | 1 | C-COMBOBOX（`required`；选项 label `{account_number} · {name}`，hint 币种） | xl | 左 | 现有：`?account=` → `localStorage['citus.recon.lastAccount.<companyID>']` → 第一个账户；变化时写回 localStorage | 是 | 仅 `HOME`；`EDIT` / `VIEW` 为 Read-only（UI-TPL-RECON-001） | 1 | 无 |
| `recon.hideAfter` 隐藏对账单日期之后的交易 | Toolbar（`EDIT` / `VIEW`） | 2 | C-CHECKBOX | — | 左 | `false`（`hideAfter`） | — | 是 | 2 | 无；过滤规则现有：`l.date <= report.statement_date` |

Toolbar 文字：有已完成对账时，在账户选择器右侧显示 `recon.lastReconciled`（`{date}` = `latestCompleted.statement_date`）。

### 8.2 D-RECON-BEGIN（T-DIALOG，`md`）

两种用途：**开始**（`HOME`；标题 `recon.begin.title`，主按钮 `recon.start`）与**修改**（`EDIT`；标题 `recon.editStatement`，主按钮 `common.save`）。

| 字段名称 | 所属区域 | 顺序 | 控件类型 | 宽度 | 对齐 | 默认值来源 | 必填 | 可编辑 | Tab 序 | 验证规则来源 |
|---|---|---|---|---|---|---|---|---|---|---|
| `recon.statementDate` 对账单日期 | 对话框 | 1 | C-DATEPICKER | md | 左 | 开始：`lastMonthEnd(todayStr())`（现有）；修改：`report.statement_date` | 是 | 是 | 1 | 现有 `disabled={!stmtDate}` → 改为点击后字段错误 `ui.field.required`；其余由后端裁决 |
| `recon.beginning` 期初余额 | 对话框 | 2 | 只读文本（Calculated 样式，UI-STATE-003）+ 币种代码 | md | 右 | 开始：`latestCompleted?.statement_balance ?? '0'`（现有）；修改：`report.opening_balance` | — | 否 | —（`tabIndex=-1`） | — |
| `recon.ending` 期末余额 | 对话框 | 3 | C-MONEY（`allowNegative`）；控件右侧显示账户币种代码（UI-ACC-010，取代现有写在标签里的 `(CAD)`） | md | 右 | 开始：空（`stmtBal`）；修改：`plainUnits(toUnits(report.statement_balance))` | 否（空按 `'0'` 提交：现有 `stmtBal.trim() \|\| '0'`） | 是 | 2 | C-MONEY 项 10 |
| `recon.serviceCharge` 服务费 | 对话框 | 4 | C-MONEY；右侧币种代码 | md | 右 | 开始：空；修改：现有 `reload` 规则（非 0 → `plainUnits`，否则空） | 否（空按 `'0'`） | 开始：是；修改：Read-only（OQ-33） | 3 | C-MONEY 项 10 |
| `recon.serviceAccount`（新增）费用科目 | 对话框 | 5 | C-ACCOUNT；选项 = `listChartAccounts` 中 `type === 'expense' && is_postable`（现有 `expenseAccounts`）；`hint` = `recon.serviceChargeHint` | xl | 左 | 开始：空；修改：`report.service_charge_account ?? ''` | 否（服务费 > 0 而未选科目时是否允许由后端裁决，现有前端不校验） | 同服务费 | 4 | 无 |
| `recon.interestEarned` 利息收入 | 对话框 | 6 | C-MONEY；右侧币种代码 | md | 右 | 同服务费规则（`interest`） | 否（空按 `'0'`） | 同服务费 | 5 | C-MONEY 项 10 |
| `recon.interestAccount`（新增）收入科目 | 对话框 | 7 | C-ACCOUNT；选项 = `type === 'income' && is_postable`（现有 `incomeAccounts`）；`hint` = `recon.interestHint` | xl | 左 | 开始：空；修改：`report.interest_account ?? ''` | 否 | 同服务费 | 6 | 无 |

提交体（现有 `input()`，保持）：`{ statement_date, statement_balance: stmtBal.trim() || '0', service_charge: serviceCharge.trim() || '0', service_charge_account, interest_earned: interest.trim() || '0', interest_account }`。开始 → `startReconciliation(companyID, accountID, input)` 后 `reload(r.id)`；修改 → `updateReconciliation(companyID, report.id, input)` 后 `reload(report.id)`。

UI-PAGE-RECON-001（MUST）：修改模式下服务费、利息及其科目四个字段 Read-only —— 现有 `EDIT` 界面只允许改对账单日期与期末余额（其余四项原值回传）。是否开放修改见 OQ-33。

### 8.3 汇总 Panel（只读，全部来自 `report`，UI-TPL-RECON-007）

| 顺序 | 标签 key | 值 | 显示条件 |
|---|---|---|---|
| 1 | `recon.beginning` | `report.opening_balance` | 始终 |
| 2 | `recon.itemsCleared` | `toUnits(cleared_deposits) − toUnits(cleared_withdrawals)`（现有算式） | 始终 |
| 3 | `recon.serviceCharge` | `service_charge`；非 0 时显示为负数（现有在前面加 `-`） | 仅 `EDIT` |
| 4 | `recon.interestEarned` | `interest_earned` | 仅 `EDIT` |
| 5 | `recon.clearedBalanceShort` | `report.adjusted_balance` | 始终 |
| 6 | `recon.statementBalance` | `report.statement_balance` | 始终（现有界面未在此显示；字段已在报告中，T-RECON 模板要求） |
| 7 | `recon.differenceShort` | `report.difference`（= 0 → success；≠ 0 → error，700） | 始终 |

新增文案：

| key | 中文 | English | 取代的硬编码 |
|---|---|---|---|
| `recon.editStatement` | 修改对账单 | Edit statement | — |
| `recon.serviceAccount` | 费用科目 | Expense account | 无标签的 `<select>` |
| `recon.interestAccount` | 收入科目 | Income account | 无标签的 `<select>` |
| `recon.reason.diff` | 差额必须为 0.00 | The difference must be 0.00 | — |
| `recon.diffIs` | 差额 {x} | Difference {x} | — |
| `recon.tickedCount` | 已勾选 {n} 笔 | {n} cleared | — |
| `recon.noAccounts` | 还没有银行账户 | No bank accounts yet | — |
| `recon.goBank` | 前往银行 | Go to Bank | — |
| `recon.noHistory` | 还没有对账记录 | No reconciliations yet | — |
| `recon.toast.started` | 已开始对账 · 对账单日期 {date} | Reconciliation started · statement date {date} | — |
| `recon.toast.discarded` | 已放弃本次对账 | Reconciliation discarded | — |
| `recon.toast.reopened` | 已撤销 {date} 的对账 | Reconciliation of {date} undone | — |
| `recon.confirm.discardBtn` | 放弃对账 | Discard | — |
| `recon.confirm.reopenBtn` | 撤销对账 | Undo reconciliation | — |

其余硬编码：`'加载失败'` → `ui.error.load`；表头凭证号格式 `{fiscal_year}-{entry_no}` 保持。不再使用的现有 key（保留不删）：`recon.begin.intro`、`recon.locateDiff`（DD-023）、`recon.saveStatement`、`recon.hint`、`recon.cancel`。

## 9. 表格列定义表

### 9.1 `HOME` · 对账历史（C-DATAGRID；数据 `listReconciliations(companyID, accountID)`；`rowKey = id`；接口返回顺序，不可排序）

| 列名称 | 顺序 | 默认宽 | 最小宽 | 最大宽 | 自适应 | 数据类型 | 编辑方式 | 对齐 | 数字格式 | 冻结 | 可见性 |
|---|---|---|---|---|---|---|---|---|---|---|---|
| `recon.statementDate` 对账单日期 | 1 | 128 | 128 | 128 | 固定 | `date` | 只读 | 左 | UI-ACC-050 | 左 | 始终 |
| `recon.statementBalance` 对账单余额 | 2 | 144 | 144 | — | 金额自适应 | `money` | 只读 | 右 | UI-ACC-001 | — | 始终 |
| `doc.status` 状态 | 3 | 96 | 96 | 96 | 固定 | `badge`：`draft` → warning `recon.draft`；`completed` → success `recon.done` | 只读 | 左 | — | — | 始终 |
| （弹性空列） | 4 | — | 0 | — | flex | `custom`（空） | — | — | — | — | 始终 |
| `doc.actions` 操作 | 5 | 200 | 200 | 200 | 固定 | `actions`：`link` `recon.continue`（draft）/ `recon.view`（completed）；仅**最近一条已完成**记录（现有 `history.find(r => r.status === 'completed')`）追加 `link` `recon.undoLast`（错误色） | — | 左 | — | 右 | 始终 |

行主动作 = 继续 / 查看（现有 `reload(r.id)`）。实际上 `HOME` 下不会出现 draft 行（§4），`recon.continue` 分支仅为健壮性保留。

### 9.2 `EDIT` / `VIEW` · 支出栏与存入栏（两个 C-DATAGRID，列相同）

数据（现有 `lines` 逻辑，保持）：`EDIT` = `report.lines ∪ report.outstanding`；`VIEW` = `report.lines`；按 `hideAfter` 过滤；排序 `date` 升序、再 `entry_no` 升序；`toUnits(amount) < 0` → 支出栏（标题 `recon.chequesPayments`），`> 0` → 存入栏（`recon.depositsCredits`）。`rowKey = line_id`。不可排序。

| 列名称 | 顺序 | 默认宽 | 最小宽 | 最大宽 | 自适应 | 数据类型 | 编辑方式 | 对齐 | 数字格式 | 冻结 | 可见性 |
|---|---|---|---|---|---|---|---|---|---|---|---|
| （勾选；表头为本栏全选框） | 0 | 32 | 32 | 32 | 固定 | `check`（`l.cleared`） | C-CHECKBOX（乐观更新，UI-TPL-RECON-005） | 中 | — | 左 | 仅 `EDIT` |
| `bank.date` 日期 | 1 | 96 | 96 | 96 | 固定 | `date` | 只读 | 左 | UI-ACC-050 | — | 始终 |
| `recon.entry` 凭证 | 2 | 88 | 88 | 88 | 固定 | `code`：`{fiscal_year}-{entry_no}` | 只读 | 左 | — | — | 宽 < 1280 时隐藏 |
| `bank.desc` 说明 | 3 | — | 120 | — | flex | `text`（`l.memo`） | 只读 | 左 | — | — | 始终 |
| `bank.amount` 金额 | 4 | 120 | 120 | — | 金额自适应 | `money`：绝对值（现有 `amountOf`） | 只读 | 右 | UI-ACC-001 | — | 始终 |

`<tfoot>`：`recon.tickedCount`（本栏 `cleared` 行数）+ 金额列 = 本栏已勾选行绝对值之和（`sumUnits`，仅显示）。`VIEW` 模式下 `<tfoot>` 显示 `report.total` + 本栏全部行合计。
已勾选行背景 UI-STATE-005（仅 `EDIT`，对应现有 `l.cleared && editing`）。
表头全选框逻辑（现有）：`checked = 本栏无未勾选行且行数 > 0`；点击勾选 → 对本栏未勾选行调用 `tick(ids, true)`；取消 → 对本栏全部行 `tick(ids, false)`；本栏无行时 Disabled。

## 10. 按钮定义表

| 按钮 | 模式 | 位置 | 变体 | 文案 key | 快捷键 | 可用条件 | 确认 | 操作后 |
|---|---|---|---|---|---|---|---|---|
| 开始对账 | `HOME` | PageHeader 右 | primary | `recon.start` | `Alt+N` | 有当前账户（现有 `!accountID` 时禁用） | 无 | 打开 D-RECON-BEGIN（开始） |
| 开始对账（对话框主按钮） | — | 对话框底栏 | primary | `recon.start` | `Enter` / `Ctrl+Enter` | 非提交中 | 无 | `begin()`：成功 → 关闭、Toast `recon.toast.started`、进入 `EDIT`，焦点到支出栏；失败 → 对话框内 MessageBar |
| 继续 / 查看 | `HOME` | 历史行内 | link | `recon.continue` / `recon.view` | 行 `Enter` | 非忙 | 无 | `reload(r.id)` → `EDIT` / `VIEW` |
| 撤销上次对账 | `HOME` | 最近已完成行内 | link（错误色） | `recon.undoLast` | — | 非忙 | C-CONFIRM：标题 `recon.reopenConfirm`（`{date}`），确认按钮 `recon.confirm.reopenBtn`，danger | `reopenReconciliation(companyID, latestCompleted.id)` → `reload(latestCompleted.id)` → 进入 `EDIT`；Toast `recon.toast.reopened` |
| 全部标记 | `EDIT` | Toolbar 右 | secondary `sm` | `recon.markAll` | — | 非忙且有行 | 无 | `tick(两栏全部 line_id, true)`（现有） |
| 取消全部标记 | `EDIT` | Toolbar 右 | secondary `sm` | `recon.unmarkAll` | — | 同上 | 无 | `tick(两栏全部 line_id, false)` |
| 放弃对账 | `EDIT` | ActionBar 左组 | danger-ghost | `recon.discard` | — | 非忙 | C-CONFIRM：标题 `recon.discardConfirm`，确认 `recon.confirm.discardBtn`，danger | `discardReconciliation` → `reload()` → `HOME`；Toast `recon.toast.discarded` |
| 修改对账单… | `EDIT` | ActionBar 右组 | secondary | `recon.editStatement` + `…` | `Alt+R` | 非忙 | 无 | 打开 D-RECON-BEGIN（修改），焦点在期末余额 |
| 保存（对话框，修改） | — | 对话框底栏 | primary | `common.save` | `Enter` / `Ctrl+Enter` | 有改动（UI-BUTTON-022） | 无 | `updateReconciliation` → `reload(report.id)`；关闭；Toast `ui.saved` |
| 完成对账 | `EDIT` | ActionBar 最右 | primary | `recon.reconcileNow` | `Ctrl+Enter` | `toUnits(report.difference) === 0n` 且无进行中的勾选请求；否则 Disabled，`disabledReason = recon.reason.diff`（现有 `diff !== 0n` 禁用） | 无（07 §5 表外） | `completeReconciliation` → `reload(report.id)` → `VIEW`；Toast `recon.completed` |
| 关闭 | `VIEW` | ActionBar 右组 | secondary | `action.close`（取代 `recon.leave`） | `Esc` | 始终 | 无 | 现有 `reload()`：回 `HOME`，或该账户有草稿时进入该草稿的 `EDIT` |

本页没有：打印对账报告、导入银行对账单、在对账页直接新增银行交易（OQ-04 等）。现有 `recon.locateDiff` 按钮不保留（DD-023）；现有「← 银行」链接删除（UI-TPL-RECON-010）。

## 11. Tab 顺序及默认焦点

同 T-RECON §4。补充：`HOME` 无账户时默认焦点 = C-EMPTY 的「前往银行」按钮。D-RECON-BEGIN：开始 → 默认焦点 对账单日期；修改 → 默认焦点 期末余额。对话框 Tab 序：日期 → 期末余额 → 服务费 → 费用科目 → 利息收入 → 收入科目 → 取消 → 主按钮。

## 12. 用户操作流程

1. 进入页面：并行 `listBankAccounts` + `listChartAccounts`；按 §8.1 选定账户；`reload()`。
2. 无草稿（`HOME`）：`Alt+N` → 填日期、期末余额（及服务费 / 利息）→ Enter → `EDIT`。
3. `EDIT`：在支出栏 ↑↓ + `Space` 逐笔勾选（或 `Ctrl+A` 全选）；`F6` 到存入栏继续；汇总随每次勾选由后端结果刷新；差额为 0 时 ActionBar 提示 `recon.balanced`。
4. 对账单录错：`Alt+R` 修改日期 / 期末余额 → 保存。
5. 差额为 0：`Ctrl+Enter` 完成 → `VIEW`（只显示已清算分录）→ 关闭回 `HOME`。
6. 放弃：`放弃对账` → 确认 → `HOME`。
7. 撤销最近一次：`HOME` 历史中该行「撤销上次对账」→ 确认 → 该对账变回 `EDIT`。

勾选请求：`setReconciliationCleared(companyID, report.id, ids, cleared)` 后 `reload(report.id)`（现有）；乐观更新、串行、失败回滚按 UI-TPL-RECON-005。批量（全选 / 全部标记）是**一次**请求（传全部 ids，现有）。

## 13. 不同业务状态下的页面表现

| 对账状态 | 模式 | PageHeader | 可做 |
|---|---|---|---|
| 无打开的对账 | `HOME` | 标题 | 开始对账；查看历史；撤销最近一次已完成 |
| `draft` | `EDIT` | 标题 + C-BADGE warning `recon.draft` + 说明 `recon.forPeriod` | 勾选、修改对账单、放弃、完成（差额 = 0） |
| `completed` | `VIEW` | 标题 + C-BADGE success `recon.done` + `recon.forPeriod` | 只读查看；关闭 |

`VIEW` 模式：无勾选列、无 Toolbar 标记按钮、汇总不显示服务费 / 利息两项（完成后它们已入账并计入已清算项，现有注释）。

## 14. 加载、空数据及异常状态

| 情形 | 表现 |
|---|---|
| 账户 + 科目首次加载（现有 `loading`） | Body C-LOADING `center` |
| 加载失败 | Body C-ERROR + 重试 |
| 没有银行账户 | Body C-EMPTY：`recon.noAccounts` + 按钮 `recon.goBank` → `/c/:id/bank`；PageHeader 无「开始对账」 |
| `HOME` 无历史 | C-EMPTY：`recon.noHistory` + 按钮 `recon.start` |
| 切换账户 | 历史表保留旧数据 + `bar`；到达后替换（若该账户有草稿则进入 `EDIT`） |
| 栏内无分录 | C-EMPTY 行内 `recon.noLines` |
| 勾选请求失败 | 回滚该行；MessageBar 显示 `e.message` |
| 完成 / 放弃 / 撤销 / 保存失败 | MessageBar（对话框内的操作 → 对话框内 MessageBar） |

## 15. 不同窗口尺寸下的表现

同 T-RECON §5。两栏各自最小宽度（`EDIT`，隐藏凭证列后）= 32+96+120+120 = 368px；1024 宽时每栏可用 (952 − 12) / 2 = 470px，不横向滚动。

## 16. 与其他页面的一致性要求

- 账户选择器格式与 P-BANK Toolbar 相同。
- 两栏金额为绝对值、支出 / 存入的拆分与 P-BANK-TX 的两列一致。
- 勾选行、Current 行、徽标用色遵守 UI-STATE / UI-ACC-040。
- D-RECON-BEGIN 遵守 T-DIALOG；金额后置币种代码的写法遵守 UI-ACC-010。

## 17. 必须保留的现有功能

1. 账户选择；`?account=` 预选；按账套记住上次账户（`citus.recon.lastAccount.<companyID>`）。
2. 开始对账：对账单日期（默认上月末）、期初余额显示（上次对账单余额，首次为 0）、期末余额、服务费 + 费用科目、利息 + 收入科目。
3. 账户有草稿对账时进入页面自动继续该草稿。
4. 支出 / 存入两栏；逐笔勾选、栏内全选、两栏「全部标记 / 取消全部标记」。
5. `EDIT` 显示已清算 + 未达分录；`VIEW` 只显示已清算分录；「隐藏对账单日期之后的交易」。
6. 汇总：期初余额、已清算合计、服务费、利息、已清算余额、差额；差额为 0 的提示。
7. 修改草稿的对账单日期与期末余额。
8. 差额为 0 才能完成；完成后提示。
9. 放弃草稿（确认）；撤销最近一次已完成的对账（确认，含日期）。
10. 对账历史列表及继续 / 查看。

## 18. 禁止修改的内容

- `startReconciliation` / `updateReconciliation` / `setReconciliationCleared` / `completeReconciliation` / `discardReconciliation` / `reopenReconciliation` / `getReconciliation` / `listReconciliations` 的调用方式与参数；`input()` 的构造（空值按 `'0'`）。
- 所有余额、差额数值取自后端报告；前端 MUST NOT 推算差额或已清算余额（两栏 `<tfoot>` 的小计仅为栏内显示，不参与任何判断）。
- 分栏、排序、`hideAfter` 过滤、`EDIT` / `VIEW` 取行范围的现有逻辑；`lastMonthEnd`。
- 费用 / 收入科目的选项过滤（`expense` / `income` 且 `is_postable`）。
- localStorage 键名；路由与 `?account=`。后端任何代码。

## 19. 验收标准

1. T-RECON §8 全部通过。
2. 对同一账户重复一次完整对账：每个请求的 URL 与请求体与改造前一致。
3. 账户存在草稿时刷新页面直接进入 `EDIT` 并显示该草稿的勾选状态。
4. 汇总 Panel 的每个数字等于 `getReconciliation` 返回的对应字段（第 2 项为现有算式）。
5. 修改对话框中服务费 / 利息 / 两个科目为只读，提交体中这四项等于报告原值。
6. 差额 ≠ 0：完成按钮 Disabled 且 Tooltip 为 `recon.reason.diff`；`Ctrl+Enter` 无动作。
7. 撤销确认框标题含对账单日期，默认焦点在「取消」。
8. `VIEW` 模式无任何可编辑控件，ActionBar 只有「关闭」。
9. 切 EN 后无中文残留。

---

**本页涉及的待确认项**：OQ-33 —— 草稿对账是否允许修改服务费、利息及其科目。`updateReconciliation` 的入参包含这四项，但现有界面在草稿阶段不提供修改入口（只回传原值）。本设计保持「不可修改」；若确认可改，只需把 D-RECON-BEGIN 修改模式的这四个字段改为可编辑。
