# P-BANK · 银行（§A 账户 · §B 录入交易 · §C 交易记录）

**必读最小文档集合**：[AI-IMPLEMENTATION-RULES.md](../AI-IMPLEMENTATION-RULES.md) → [02-Design-Tokens.md](../02-Design-Tokens.md) → [templates/T-LIST.md](../templates/T-LIST.md)（§A、§C）→ [templates/T-TXN.md](../templates/T-TXN.md) + [05-Data-Grid.md](../05-Data-Grid.md) §B（§B）→ [templates/T-DIALOG.md](../templates/T-DIALOG.md)（§A 的对话框）→ [components/03-accounting-inputs.md](../components/03-accounting-inputs.md) → [09-Accounting-Display.md](../09-Accounting-Display.md) §1–§2 → [07-Action-System.md](../07-Action-System.md) §3、§7 → 本文件。

## 1. Page ID

| Tab（`?view=`） | Page ID |
|---|---|
| `accounts` | `P-BANK-ACCOUNTS`（§A） |
| `entry` | `P-BANK-ENTRY`（§B） |
| `tx` | `P-BANK-TX`（§C） |

## 2. 页面名称

银行（Bank）。导航项 `nav.bank`；页面标题 `bank.title`。Tab 标签：`bank.account`（银行账户）｜`bank.tab.entry`（录入交易）｜`bank.tab.tx`（交易记录）。

## 3. 当前源文件路径

`web/src/pages/BankPage.tsx`（单文件含三块：新建账户表单 `handleCreateAccount`；账户按钮列表；交易批量录入表格 `txLines` / `handlePostTx` / `pasteGrid` / `fillDown` + 已过账交易表 `txs`）。路由 `/c/:companyID/bank`。现有查询参数 `?account=<id>`（全局搜索用来预选账户）保持。

## 4. 继承的页面模板

带 C-TABS 的路由：§A → T-LIST；§B → T-TXN；§C → T-LIST。三个面板常驻挂载，共享 `accounts`、`selectedId`、`glAccounts`。

| 编号 | 级别 | 规则 |
|---|---|---|
| UI-PAGE-BANK-001 | MUST | 当前 Tab 的判定：URL 有 `view` → 用它；没有 `view` 但有 `account` → `tx`（全局搜索点银行账户的落点，DD-046）；都没有 → `accounts`。 |
| UI-PAGE-BANK-002 | MUST | **当前账户**（`selectedId`）是 §B 与 §C 共享的页面状态，初值与现有逻辑一致：`?account=` 指定且存在 → 它；否则第一个账户。切换时用 `replace` 写回 `?account=`。 |
| UI-PAGE-BANK-003 | MUST | §B 与 §C 的 Toolbar 相同（DD-042：§B 是 T-TXN「没有 Toolbar」的例外，因为录入必须先确定银行账户）：左侧 C-FIELD 内联标签 `bank.account` + C-COMBOBOX（`required`，宽 `xl`；选项 label = `{account_number} · {name}`，账号为空时只显示名称；hint = 币种）→ 文字 `{t('bank.balance')} {fmt(balance)} {currency}`（`--text-sm`，UI-ACC-001）。右侧 `ghost` `sm` 按钮 `nav.reconcile` → 跳转 `/c/:id/reconcile?account=<selectedId>`（保留现有入口）。 |
| UI-PAGE-BANK-004 | MUST | §B 存在未过账的录入行时切换当前账户：**不**弹放弃确认，也不清空已录入的行（行与账户无关；现有行为：行保留，过账时才使用 `selectedId`）。切换账户不算离开页面。 |

## 5. 使用的公共组件

C-PAGE、C-TABS、C-FILTERBAR、C-SEARCHBOX、C-COMBOBOX、C-PANEL、C-DATAGRID、C-BADGE、C-DIALOG、C-FIELD、C-INPUT、C-CURRENCY、C-MONEY、C-DOCLAYOUT、C-EDITGRID（列编辑器：C-DATEPICKER、文本、C-MONEY、C-ACCOUNT）、C-TOTALS、C-ACTIONBAR、C-BUTTON、C-MESSAGEBAR、C-TOAST、C-CONFIRM、C-LOADING、C-EMPTY、C-ERROR。

## 6. 页面结构示意图

### §A 账户

```
┌ PageHeader：银行                                        [+ 新建账户] ┐
├ Tabs：[银行账户] 录入交易  交易记录 ──────────────────────────────────┤
├ Toolbar：[🔍 搜索账户名、账号…]                              共 3 条  ┤
│ ┌ Panel ────────────────────────────────────────────────────────────┐│
│ │ 账户名            │ 账号          │ 币种 │        余额 │ 操作       ││
│ │ 支票账户          │ 1234-567      │ CAD  │   12,345.00 │ 对账       ││
│ │ 美元账户          │ 8899          │ USD  │    3,000.00 │ 对账       ││
│ └───────────────────────────────────────────────────────────────────┘│
├ StatusBar：共 3 条 ───────────────────────────────────────────────────┤
```

### §B 录入交易

```
├ Tabs：银行账户 [录入交易] 交易记录 ───────────────────────────────────┤
├ Toolbar：银行账户 [1234-567 · 支票账户 ▾]  余额 12,345.00 CAD   [对账] ┤
├ MessageBar（info，可关闭）：应收收款和应付付款记在 1000 现金 …         ┤
│ ┌ DocumentLayout（无单据头）────────────────────────────────────────┐│
│ ├───┬────────────┬──────────────────┬──────────┬──────────┬──────────────┬──┤
│ │ # │ 日期        │ 说明              │ 存入      │ 支出      │ 对方科目      │  ││
│ │ 1 │ 2026-12-19 │ 客户汇款          │ 1,000.00 │          │ 1000 · 现金   │🗑││
│ │ * │ 2026-12-19 │                  │          │          │              │  ││
│ │   │ 合计        │                  │ 1,000.00 │     0.00 │              │  ││
│ ├───┴────────────┴──────────────────┴──────────┴──────────┴──────────────┴──┤
│ │ 可从 Excel 粘贴多行 …                        存入合计   1,000.00        ││
│ │                                              支出合计       0.00  CAD   ││
│ └───────────────────────────────────────────────────────────────────┘│
├ ActionBar：          Ctrl+Enter 过账                    [清空] [过账]   ┤
```

### §C 交易记录

```
├ Tabs：银行账户  录入交易 [交易记录] ──────────────────────────────────┤
├ Toolbar：银行账户 [… ▾] 余额 …  [🔍 搜索说明…]        42 条     [对账] ┤
│ ┌ Panel ────────────────────────────────────────────────────────────┐│
│ │ 日期       │ 说明                    │     存入 │     支出 │ 状态   ││
│ │ 2026-12-18 │ 客户汇款                │ 1,000.00 │          │ …      ││
│ └───────────────────────────────────────────────────────────────────┘│
```

## 7. 布局及尺寸

§A、§C：同 T-LIST §1。§B：同 T-TXN §1，差异：有 Toolbar（UI-PAGE-BANK-003）；C-DOCLAYOUT 的 `header` 不渲染（本表没有单据头字段 —— 账户在 Toolbar，日期在每行）；Footer = C-TOTALS 两行（恒定）。

## 8. 字段定义表

### §A · 对话框 D-BANK-ACCOUNT-NEW（T-DIALOG，`md`；标题 `bank.addAccount`；主按钮 `bank.dlg.create`）

| 字段名称 | 所属区域 | 顺序 | 控件类型 | 宽度 | 对齐 | 默认值来源 | 必填 | 可编辑 | Tab 序 | 验证规则来源 |
|---|---|---|---|---|---|---|---|---|---|---|
| `bank.name` 账户名 | 对话框 | 1 | C-INPUT（`maxLength=100`） | fill | 左 | 空（`accName`） | 是 | 是 | 1 | 现有 `<input required>` → 空则字段错误 `ui.field.required` |
| `bank.number` 账号 | 对话框 | 2 | C-INPUT（`maxLength=50`） | lg | 左 | 空（`accNo`） | 否 | 是 | 2 | 无 |
| `bank.currency` 币种 | 对话框 | 3 | C-CURRENCY | xs | 左 | 账套本位币（UI-ACC-014；现有 `accCur` 初值写死 `'CAD'`） | 是 | 是 | 3 | C-CURRENCY 项 10 |
| `bank.opening` 期初余额 | 对话框 | 4 | C-MONEY（`allowNegative`） | md | 右 | `'0.00'`（`opening` 初值） | 否（空按 `'0'` 提交 —— 见下） | 是 | 4 | C-MONEY 项 10 |

提交：`createBankAccount(companyID, { name, account_number, currency, opening_balance })`，与现有 `handleCreateAccount` 相同。现有代码把 `opening` 原样提交（用户清空时提交 `''`）；本设计在值为空时仍提交 `''`（**不**替换为 `'0'`，保持请求体不变；后端如何处理空串见 OQ-32）—— 上表「必填」列以此为准：非必填。

### §B · 录入交易

无表单字段（Toolbar 的账户选择器见 UI-PAGE-BANK-003；它不计入脏判断）。脏 = 存在非空行。

### §C · 交易记录

无表单字段。筛选：C-SEARCHBOX（`?q=`，placeholder `bank.searchTx`；匹配 日期、说明、金额）。

### Toolbar 账户选择器（§B、§C 共用）

| 字段名称 | 所属区域 | 顺序 | 控件类型 | 宽度 | 对齐 | 默认值来源 | 必填 | 可编辑 | Tab 序 | 验证规则来源 |
|---|---|---|---|---|---|---|---|---|---|---|
| `bank.account` 银行账户 | Toolbar | 1 | C-COMBOBOX（`required`） | xl | 左 | UI-PAGE-BANK-002 | 是 | 是 | 1 | 无账户时 Disabled（`disabledReason = t('bank.empty')`） |

新增文案：

| key | 中文 | English | 取代的硬编码 |
|---|---|---|---|
| `bank.tab.entry` | 录入交易 | Enter transactions | — |
| `bank.tab.tx` | 交易记录 | Transactions | — |
| `bank.dlg.create` | 创建账户 | Create account | — |
| `bank.toast.accountCreated` | 银行账户 {name} 已创建 | Bank account {name} created | `t('bank.addAccount') + ' ✓'` |
| `bank.toast.posted` | 已过账 {n} 笔交易 | {n} transactions posted | `` t('bank.post') + ' ✓ ' + done + ' 笔' `` |
| `bank.err.needOne` | 请至少填写一行：金额与对方科目 | Enter at least one line with an amount and a counter account | 同文中文 |
| `bank.err.partial` | 过账中断：已过账 {done} 笔，剩余 {left} 笔未过账。{msg} | Posting stopped: {done} posted, {left} not posted. {msg} | `` `过账失败（已过 ${done} 笔）` `` |
| `bank.err.noAmount` | 请填写存入或支出金额 | Enter a deposit or withdrawal amount | —（见 DD-041） |
| `bank.err.noCounter` | 请选择对方科目 | Select a counter account | —（见 DD-041） |
| `bank.err.noDate` | 请填写日期 | Enter a date | — |
| `bank.totalDeposit` | 存入合计 | Total deposits | — |
| `bank.totalWithdraw` | 支出合计 | Total withdrawals | — |
| `bank.searchAccounts` | 搜索账户名、账号 | Search name or account # | — |
| `bank.searchTx` | 搜索日期、说明、金额 | Search date, description or amount | — |
| `bank.emptyHint` | 新建一个银行账户后即可录入交易与对账 | Create a bank account to enter transactions and reconcile | — |
| `bank.needAccount` | 请先在「银行账户」中新建账户 | Create a bank account first | — |

其余硬编码：`'加载失败'` `'操作失败'` → `ui.error.load` / `ui.error.generic`；`'过账中…'` 不再使用；提示行 → `ui.grid.hint`。现有未使用的 `bank.amountPh`、`bank.select` 保留不动。

## 9. 表格列定义表

### §A · 账户列表（C-DATAGRID；数据 `listBankAccounts`；`rowKey = id`；默认排序：接口返回顺序，不提供列排序以外的默认排序）

| 列名称 | 顺序 | 默认宽 | 最小宽 | 最大宽 | 自适应 | 数据类型 | 编辑方式 | 对齐 | 数字格式 | 冻结 | 可见性 |
|---|---|---|---|---|---|---|---|---|---|---|---|
| `bank.name` 账户名（停用账户其后带 C-BADGE `status.inactive`） | 1 | — | 200 | — | flex | `text`，可排序 | 只读 | 左 | — | 左 | 始终 |
| `bank.number` 账号 | 2 | 180 | 180 | 180 | 固定 | `code`，可排序 | 只读 | 左 | — | — | 始终 |
| `bank.currency` 币种 | 3 | 64 | 64 | 64 | 固定 | `code` | 只读 | 左 | — | — | 始终 |
| `bank.balance` 余额 | 4 | 144 | 144 | — | 金额自适应 | `money`（`negativeRed`，UI-ACC-004 余额列），可排序 | 只读 | 右 | UI-ACC-001（取代现有未格式化的 `a.balance`） | — | 始终 |
| `doc.actions` 操作 | 5 | 72 | 72 | 72 | 固定 | `actions`：`link` 按钮 `nav.reconcile` → `/c/:id/reconcile?account=<id>` | — | 左 | — | 右 | 始终 |

无合计行（各账户币种可能不同，UI-ACC-015）。`rowMuted = !is_active`。行主动作（Enter / 双击）：设为当前账户并切到 `?view=tx&account=<id>`。

### §B · 交易录入（C-EDITGRID；行类型 `DraftTx { id, date, desc, dir, amount, counter }`，现有）

`createRow` = 现有 `mkTx(txDate)`（`txDate` = 页面挂载时的 `todayStr()`；`dir: 'in'`，其余空）。`isBlankRow(row)` = `row.desc === '' && row.amount === '' && row.counter === ''`（日期保持默认值的行视为空行）。

| 列名称 | 顺序 | 默认宽 | 最小宽 | 最大宽 | 自适应 | 数据类型 | 编辑方式 | 对齐 | 数字格式 | 冻结 | 可见性 |
|---|---|---|---|---|---|---|---|---|---|---|---|
| （行号） | 0 | 36 | 36 | 36 | 固定 | — | 只读 | 中 | — | 左 | 始终 |
| `bank.date` 日期 | 1 | 128 | 128 | 128 | 固定 | `date` | C-DATEPICKER | 左 | UI-ACC-050 | — | 始终 |
| `bank.desc` 说明 | 2 | — | 160 | — | flex | `text`（`maxLength=200`） | 文本 | 左 | — | — | 始终 |
| `bank.deposit` 存入 | 3 | 128 | 128 | — | 金额自适应 | `money`（`maxDecimals=2`，`zeroAsEmpty`，不允许负数） | C-MONEY | 右 | UI-ACC-001、UI-ACC-003① | — | 始终 |
| `bank.withdraw` 支出 | 4 | 128 | 128 | — | 金额自适应 | `money`（同上） | C-MONEY | 右 | 同上 | — | 始终 |
| `bank.counter` 对方科目 | 5 | 220 | 220 | 220 | 固定 | `account` | C-ACCOUNT；选项 = `accountOptions(glAccounts)`（`trialBalance(companyID, year)`，现有 `counterOptions`） | 左 | — | — | 始终 |
| （删除） | 6 | 32 | 32 | 32 | 固定 | — | C-ICONBUTTON | 中 | — | 右 | 始终 |

存入 / 支出两列映射到同一对字段 `dir` + `amount`（现有模型，保持）：

```ts
// 存入列
get: r => (r.dir === 'in' ? r.amount : ''),
set: (r, v) => v === '' ? (r.dir === 'in' ? { ...r, amount: '' } : r) : { ...r, dir: 'in', amount: v },
// 支出列
get: r => (r.dir === 'out' ? r.amount : ''),
set: (r, v) => v === '' ? (r.dir === 'out' ? { ...r, amount: '' } : r) : { ...r, dir: 'out', amount: v },
```

即：在一侧输入金额会**替换**另一侧（一行只有一个方向，现有行为）；清空一侧的空单元格不影响另一侧（现有 LineGrid 在此情形会误清另一侧，属修正）。粘贴列序 = 日期、说明、存入、支出、对方科目（与现有 `pasteGrid` 一致；日期为空时保留该行原日期：日期列 `set(r, v) => v === '' ? r : { ...r, date: v }`）。

合计行：第 1 数据列 `report.total`；存入列 = `dir==='in'` 非空行之和；支出列 = `dir==='out'` 非空行之和（`sumUnits`，取代现有 `parseAmount` + `toFixed(2)`）。
C-TOTALS：`bank.totalDeposit`、`bank.totalWithdraw`（最后一行后显示当前账户币种）。

行业务校验（点击过账后生效；DD-041）：非空行的日期为空 → `bank.err.noDate`；金额为空或为 0 → 存入格 `bank.err.noAmount`；对方科目为空 → `bank.err.noCounter`。现有代码对「缺金额或缺对方科目」的行是**静默跳过**；新设计改为标错并阻止过账，避免用户以为已过账（提交的有效行集合规则 `amount && amount ≠ 0 && counter` 不变）。

### §C · 交易记录（C-DATAGRID；数据 `listBankTransactions(companyID, selectedId)`；`rowKey = id`；默认排序：接口返回顺序）

| 列名称 | 顺序 | 默认宽 | 最小宽 | 最大宽 | 自适应 | 数据类型 | 编辑方式 | 对齐 | 数字格式 | 冻结 | 可见性 |
|---|---|---|---|---|---|---|---|---|---|---|---|
| `bank.date` 日期 | 1 | 104 | 104 | 104 | 固定 | `date`，可排序 | 只读 | 左 | UI-ACC-050 | 左 | 始终 |
| `bank.desc` 说明 | 2 | — | 200 | — | flex | `text` | 只读 | 左 | — | — | 始终 |
| `bank.deposit` 存入 | 3 | 128 | 128 | — | 金额自适应 | `money`：`amount > 0` 时显示 `amount`，否则空白 | 只读 | 右 | UI-ACC-001、UI-ACC-003① | — | 始终 |
| `bank.withdraw` 支出 | 4 | 128 | 128 | — | 金额自适应 | `money`：`amount < 0` 时显示绝对值，否则空白 | 只读 | 右 | 同上 | — | 始终 |
| `doc.status` 状态 | 5 | 96 | 96 | 96 | 固定 | `badge`：见 OQ-31 | 只读 | 左 | — | — | 宽 < 1280 时隐藏 |

DD-043：现有为单列带符号金额 + 红 / 绿着色（未格式化）；改为存入 / 支出两列绝对值，与 §B 录入表及 P-RECON 一致，不着色（UI-ACC-004）。正负判定用 `toUnits(amount)`（取代 `parseFloat`）。
合计行（`<tfoot>`）：`report.total` + 存入合计 + 支出合计（对**当前筛选结果**用 `sumUnits`；单一账户必为同币种）。无行主动作、无行操作列。

## 10. 按钮定义表

| 按钮 | Tab | 位置 | 变体 | 文案 key | 快捷键 | 可用条件 | 确认 | 操作后 |
|---|---|---|---|---|---|---|---|---|
| 新建账户 | 全部 Tab 可见 | PageHeader 右 | primary + `Plus` | `bank.addAccount` | `Alt+N` | 始终 | 无 | 打开 D-BANK-ACCOUNT-NEW |
| 创建账户 | 对话框 | 底栏最右 | primary | `bank.dlg.create` | `Enter` / `Ctrl+Enter` | 非提交中 | 无 | UI-BUTTON-068：Toast `bank.toast.accountCreated`；`refresh()`；`selectedId = acc.id`（现有）；Tab 不变 |
| 取消 | 对话框 | 底栏 | secondary | `action.cancel` | `Esc` | 非提交中 | 无 | 关闭 |
| 对账（行内） | §A | 行操作列 | link | `nav.reconcile` | — | 始终 | 无 | 跳转对账页并带 `?account=` |
| 对账 | §B、§C | Toolbar 右 | ghost `sm` | `nav.reconcile` | — | 有当前账户 | 无（§B 脏时经 UI-BUTTON-052） | 跳转 `/c/:id/reconcile?account=<selectedId>` |
| 过账 | §B | ActionBar 最右 | primary | `bank.post` | `Ctrl+Enter` | 有当前账户（无 → Disabled，`bank.needAccount`；对应现有 `disabled={busy \|\| !selectedId}`）；科目数据就绪；非提交中 | 无 | §12-B |
| 清空 | §B | ActionBar 右组 | secondary | `action.clear` | — | 非提交中 | 脏时 UI-BUTTON-051 | UI-BUTTON-067 |
| 删除行 | §B | 表格行内 | danger-ghost（图标） | `ui.grid.deleteRow` | `Ctrl+Delete` | 非尾部空行 | 无 | UI-GRID-057 |

本页没有：编辑 / 停用 / 删除银行账户（无 API）、作废或冲销银行交易、导入对账单。MUST NOT 渲染。现有「+ 加一行」按钮与页面底部 pill 形「✅ 对账 »」链接删除（后者由 Toolbar / 行内的「对账」取代）。

## 11. Tab 顺序及默认焦点

- §A：默认焦点 SearchBox。新建账户 → Tabs → SearchBox → 表格 → 行内「对账」。
- §B：默认焦点 = 表格第 1 行「日期」格（有当前账户时）；无账户时 = PageHeader「新建账户」。顺序：新建账户 → Tabs → 账户选择器 → 对账 → 表格（日期 → 说明 → 存入 → 支出 → 对方科目，逐行）→ 清空 → 过账。`Alt+L` 跳入表格。
- §C：默认焦点 SearchBox。新建账户 → Tabs → 账户选择器 → SearchBox → 对账 → 表格。
- `Alt+1/2/3` 切换 Tab。

## 12. 用户操作流程

**A · 新建账户**：`Alt+N` → 填账户名、账号、币种、期初余额 → Enter → 成功后列表出现新账户并成为当前账户。

**B · 批量录入交易**：
1. 选定账户（默认已选）。逐行：日期（默认今天，可直接 Tab）→ 说明 → 存入**或**支出 → 对方科目（代码 + Tab）。
2. `Ctrl+Enter` 或空行 Enter → 过账。
3. 校验：表格格式错误 / 行业务校验（§9）→ UI-GRID-144；没有任何非空行 → MessageBar `bank.err.needOne`。
4. 提交（与现有 `handlePostTx` 一致）：对每个非空行**按行序逐笔串行**调用 `postBankTransaction(companyID, { account_id: selectedId, date, description: desc, amount, counter_account: counter, idempotency_key })`。`amount` = 带符号两位小数字符串：存入为正、支出为负 —— 用 `plainUnits(dir === 'in' ? u : -u)`（`u = toUnits(row.amount)`）；因 C-MONEY 限制 2 位小数，其结果与现有 `(±parseAmount(amount)).toFixed(2)` 相同。`idempotency_key` = `'bank:web:' + Date.now() + ':' + 随机 6 位`（每笔各自生成，现有）。
5. 全部成功：Toast `bank.toast.posted`；表格重置为一行 `mkTx(txDate)`；后台 `refresh()` + `loadTx(selectedId)`（现有）；焦点回第 1 行日期格。
6. 中途失败（第 k 笔出错）：停止后续请求；MessageBar `bank.err.partial`（`msg` = `e.message`）；**已成功过账的行从表格中移除**，未过账的行（含出错行）保留供修改后重试（DD-045：现有代码保留全部行，重试会因新的幂等键把已成功的行再过账一次）；后台刷新账户余额与交易记录。

**C · 查看交易**：选账户 → 搜索 / 排序 → 只读浏览。

## 13. 不同业务状态下的页面表现

| 状态 | 表现 |
|---|---|
| 没有任何银行账户 | §A：C-EMPTY `none`（标题 `bank.empty`，说明 `bank.emptyHint`，按钮 `bank.addAccount`）。§B / §C：账户选择器 Disabled；Body 为 C-EMPTY（`bank.needAccount` + 按钮 `bank.addAccount`）；§B 无 ActionBar |
| 账户已停用（`is_active === false`） | §A 行 Muted + 徽标；仍可被选为当前账户（现有不区分）；能否过账由后端裁决 |
| 交易状态 `status` | §C 状态列徽标（OQ-31） |

银行交易过账即生效，没有草稿 / 编辑 / 作废界面（OQ-01、OQ-02）。

## 14. 加载、空数据及异常状态

| 情形 | 表现 |
|---|---|
| 账户列表首次加载 | §A `skeleton-table`；§B / §C 账户选择器 `loading` |
| 账户列表加载失败 | §A C-ERROR + 重试；§B / §C Body C-ERROR |
| 科目（`trialBalance`）加载失败（现有静默吞掉） | §B 表格照常可用；对方科目选择器菜单显示错误行与重试 |
| §C 切换账户 | 保留旧数据 + `bar`，到达后替换 |
| §C 无交易 | C-EMPTY `none`（`bank.noTx`）；筛选无结果 → `filtered` |
| §C 加载失败 | C-ERROR + 重试 |
| §B 提示 `recon.depositHint`（现有常驻说明文字） | §B 的 C-MESSAGEBAR `info`，`dismissible`；关闭后写入 `localStorage['citus.ui.hint.bankDeposit'] = '1'`，此后不再显示（DD-044）。有错误消息时错误优先（UI-LAYOUT-052），错误清除后若未被关闭过则恢复显示 |

## 15. 不同窗口尺寸下的表现

- §A：同 T-LIST §4；最小宽度之和 200+180+64+144+72 = 660px，不横向滚动。
- §B：同 T-TXN §4；最小宽度之和 36+128+160+128+128+220+32 = 832px < 952px，1024 宽下不横向滚动。Toolbar 在 1024 宽下：账户选择器宽度减为 `lg`。
- §C：宽 < 1280 时隐藏「状态」列。

## 16. 与其他页面的一致性要求

- §B 表格行为与 P-JOURNAL、P-AR-INVOICE 相同；存入 / 支出列与 P-JOURNAL 借 / 贷列同宽同规则。
- 账户选择器的选项格式（`账号 · 名称`）与 P-RECON Toolbar 相同（UI-TPL-RECON-001）。
- §C 存入 / 支出的拆分方式与 P-RECON 两栏的含义一致（负数 = 支出）。
- 新建对话框遵守 T-DIALOG。

## 17. 必须保留的现有功能

1. 新建银行账户：账户名（必填）、账号、币种、期初余额；创建后自动选中新账户。
2. 账户列表显示名称、账号、币种、余额。
3. `?account=<id>` 预选账户；指定的账户不存在时回退到第一个账户。
4. 交易批量录入：日期（默认今天）、说明、存入 / 支出（互斥）、对方科目（全部可过账科目）。
5. Excel 多行粘贴（列序：日期、说明、存入、支出、对方科目）与自动加行；拖拽向下填充。
6. 逐笔过账、每笔独立幂等键；存入为正、支出为负。
7. 过账后刷新账户余额与交易记录。
8. 存入 / 支出实时合计。
9. 已过账交易列表（日期、说明、金额、状态）。
10. 说明文字 `recon.depositHint` 与到对账页的入口（带当前账户）。

## 18. 禁止修改的内容

- `createBankAccount`、`postBankTransaction`、`listBankAccounts`、`listBankTransactions` 的调用方式与请求体；金额符号约定；幂等键生成方式；逐笔串行提交的方式。
- 有效行规则（金额非 0 且有对方科目）。
- `lib/` 下现有函数；`accountOptions` 过滤规则。
- 路由 `/c/:companyID/bank` 与 `?account=` 的含义。
- 后端任何代码。

## 19. 验收标准

1. §A、§C 通过 T-LIST §7；§B 通过 T-TXN §8 与 05 §B.10。
2. 相同输入下，`createBankAccount` 与每一笔 `postBankTransaction` 的请求体与改造前逐字段相同。
3. 在「存入」输入 100 后再在同行「支出」输入 40：存入格变空、支出格 `40.00`，提交金额 `-40.00`。
4. 一行只填了说明：点过账 → 该行存入格与对方科目格标错，无请求发出。
5. 3 行中第 2 行被后端拒绝：第 1 行从表格消失且出现在交易记录中，第 2、3 行保留，MessageBar 显示「已过账 1 笔，剩余 2 笔」。
6. `/c/x/bank?account=<id>`（无 `view`）落在「交易记录」Tab 且该账户被选中。
7. 余额、交易金额全部为千分位两位小数；交易金额不着色。
8. 无银行账户时三个 Tab 的空状态正确，§B 无法过账。
9. 切 EN 后无中文残留。

---

**本页涉及的待确认项与设计决策**（由总表 [14-Design-Decisions.md](../14-Design-Decisions.md) 收录）：OQ-30、OQ-31、OQ-32；DD-041～DD-046。

- OQ-30：`postBankTransaction` 的 `counter_account` 在 API 类型中是可选的，但现有界面要求必填。本设计保持「必填」。是否需要支持不填对方科目的交易（后端此时如何入账）待确认。
- OQ-31：`BankTransaction.status` 的取值集合与含义未在前端定义（现有界面原样显示字符串）。确认前：`posted` → C-BADGE `info` + 现有 `doc.posted`；`void` → `neutral` + `status.void`；其他值 → `neutral` + 原始字符串。
- OQ-32：新建银行账户时期初余额为空串，后端的处理（按 0 / 报错）未确认；本设计原样提交。
