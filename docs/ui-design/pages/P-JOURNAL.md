# P-JOURNAL · 凭证录入

**必读最小文档集合**：[AI-IMPLEMENTATION-RULES.md](../AI-IMPLEMENTATION-RULES.md) → [02-Design-Tokens.md](../02-Design-Tokens.md) → [templates/T-TXN.md](../templates/T-TXN.md)（含 §7 T-JOURNAL）→ [05-Data-Grid.md](../05-Data-Grid.md) §B → [components/05-document.md](../components/05-document.md) → [components/03-accounting-inputs.md](../components/03-accounting-inputs.md) → [09-Accounting-Display.md](../09-Accounting-Display.md) §1–§3 → [07-Action-System.md](../07-Action-System.md) §3、§7 → 本文件。

## 1. Page ID

`P-JOURNAL`

## 2. 页面名称

凭证录入（Journal Entry）。导航项 `nav.entries`；页面标题 `ledger.title`。

## 3. 当前源文件路径

`web/src/pages/LedgerPage.tsx`（状态 `date` `memo` `currency` `lines` `rows`；函数 `mkLine` `handlePost` `pasteGrid` `fillDown`；子组件 `ReportTable`）。路由 `/c/:companyID/entries`，无查询参数。

## 4. 继承的页面模板

T-JOURNAL（[templates/T-TXN.md](../templates/T-TXN.md) §7）。无 Tabs。

例外（DD-040）：PageHeader 右侧有一个 `secondary` 按钮「试算平衡」，跳转到 `/c/:companyID/reports?view=trial`。它取代现有页面下方内嵌的「报表速览 / 试算平衡」表（`ReportTable`），该表在新设计中**移除**（UI-TPL-TXN-001；报表页已提供同一数据）。

## 5. 使用的公共组件

C-PAGE、C-DOCLAYOUT、C-DOCHEADER、C-FIELD、C-DATEPICKER、C-INPUT、C-CURRENCY、C-EDITGRID（列编辑器：C-ACCOUNT、C-MONEY、C-CURRENCY、C-RATE）、C-TOTALS、C-ACTIONBAR、C-BUTTON、C-MESSAGEBAR、C-TOAST、C-CONFIRM、C-LOADING、C-ERROR、C-TOOLTIP。

## 6. 页面结构示意图

```
┌ PageHeader：凭证录入                                        [试算平衡] ┐
├ MessageBar ───────────────────────────────────────────────────────────┤
│ ┌ DocumentLayout ────────────────────────────────────────────────────┐│
│ │ 日期*        摘要                                         默认币种   ││
│ │ [2026-12-19] [业务摘要_______________________________]    [CAD ▾]   ││
│ ├───┬────────────────────────────┬───────────┬───────────┬──────┬────────┬──┤
│ │ # │ 科目                        │ 借方       │ 贷方       │ 币种 │ 汇率    │  ││
│ │ 1 │ 1000 · 现金                 │  1,000.00 │           │ CAD  │ 1.0000 │🗑││
│ │ 2 │ 4000 · 销售收入             │           │  1,000.00 │ CAD  │ 1.0000 │🗑││
│ │ * │                            │           │           │ CAD  │ 1.0000 │  ││
│ │   │ 合计                        │  1,000.00 │  1,000.00 │      │        │  ││
│ ├───┴────────────────────────────┴───────────┴───────────┴──────┴────────┴──┤
│ │ 可从 Excel 粘贴多行 · Ctrl+D 向下填充 …           借方合计    1,000.00   ││
│ │                                                   贷方合计    1,000.00   ││
│ │                                                   差额      ✓     0.00   ││
│ └────────────────────────────────────────────────────────────────────┘│
├ ActionBar：              Ctrl+Enter 过账                 [清空] [过账]  ┤
├ StatusBar：第 1 行 / 共 2 行                         CAD · FY2026 · v0.04┤
```

## 7. 布局及尺寸

同 T-TXN §1–§2 与 §7。单据头在任何支持宽度（≥ 1024）下都是 1 行（日期 `md` + 摘要 `fill` + 默认币种 `xs`）。Footer 高度 = C-TOTALS 三行（恒定）。科目列为 `flex` 列（本表没有文本说明列）。

## 8. 字段定义表

| 字段名称 | 所属区域 | 顺序 | 控件类型 | 宽度 | 对齐 | 默认值来源 | 必填 | 可编辑 | Tab 序 | 验证规则来源 |
|---|---|---|---|---|---|---|---|---|---|---|
| `ledger.date` 日期 | 单据头 | 1 | C-DATEPICKER | md | 左 | `todayStr()`（`date` 初值）；过账成功后**保留** | 是 | 是 | 1 | 新增 UI-PAGE-JOURNAL-001：空或格式非法 → Invalid；期间是否开放由后端裁决 |
| `ledger.memo` 摘要 | 单据头 | 2 | C-INPUT（`maxLength=200`，placeholder `ledger.memoPh`） | fill | 左 | 空（`memo`）；过账成功后清空（现有） | 否 | 是 | 2 | 无（现有不校验） |
| `ledger.defaultCurrency` 默认币种 | 单据头 | 3 | C-CURRENCY | xs | 左 | 账套本位币（UI-ACC-014；现有初值写死 `'CAD'`）；过账成功后保留 | 是 | 是 | 3 | C-CURRENCY 项 10 |

字段语义（**现有行为，必须保持**）：表头「币种」不是凭证的币种，只是**新增行的默认币种** —— 现有 `addLine` 用 `ls[0]?.currency || currency`，过账后重置用 `mkLine(currency)`。因此标签由现有的 `ledger.currency`（币种）改为新增 key `ledger.defaultCurrency`（默认币种），标签带 C-TOOLTIP `ledger.defaultCurrencyHint`（单据头为上置标签，不显示 `hint` 行）。修改该字段**不**改写已有行的币种（现有行为）。

UI-PAGE-JOURNAL-002（MUST）：`createRow()` = `mkLine(rows[0]?.currency || 表头默认币种)`，与现有 `addLine` 一致；过账成功后的重置 = 表头默认币种（与现有 `setLines([mkLine(currency), mkLine(currency)])` 一致，再经 UI-TPL-TXN-010 折叠为一行尾部空行）。

**计入脏判断的单据头字段**：摘要。

本页没有：凭证号输入（后端生成，成功后在 Toast 显示 `#entry_no`）、凭证类型选择（固定提交 `entry_type: 'normal'`）、行摘要、本位币金额列（OQ-08）。

新增文案：

| key | 中文 | English | 取代的硬编码 |
|---|---|---|---|
| `ledger.defaultCurrency` | 默认币种 | Default currency | — |
| `ledger.defaultCurrencyHint` | 新增行使用的币种；不会改变已有行 | Currency for new lines; existing lines are not changed | — |
| `ledger.err.unbalanced` | 借贷不平衡：借方合计与贷方合计必须相等 | Out of balance: total debits must equal total credits | `handlePost` 中同文中文 |
| `ledger.err.noAccount` | 请选择科目 | Select an account | `'每行都必须选择科目'` |
| `ledger.toast.posted` | 凭证 #{no} 已过账 | Entry #{no} posted | `` `过账成功 · 凭证号 #${res.entry_no}` `` |
| `ledger.viewTrial` | 试算平衡 | Trial balance | — |
| `acc.totalDebit` | 借方合计 | Total debits | 页脚 `'借'` |
| `acc.totalCredit` | 贷方合计 | Total credits | 页脚 `'贷'` |
| `acc.difference` | 差额 | Difference | — |
| `acc.balanced` | 已平衡 | Balanced | `'✓ 平衡'` |
| `acc.unbalanced` | 未平衡 | Out of balance | `'✗ 不平衡'` |
| `acc.rate.hint` | 1 单位该行币种 = 多少本位币 | Base-currency units per 1 unit of the line currency | — |

其余硬编码：页脚 `'合计'` → 现有 `report.total`；`'过账'` → 现有 `ledger.post`；`'过账中…'` 不再使用（UI-CMP-006）；`'过账失败'` → `ui.error.generic`；提示行 `'可从 Excel 直接粘贴多行…'` → `ui.grid.hint`。

## 9. 表格列定义表

C-EDITGRID，行类型 `DraftLine { id, account, debit, credit, currency, rate }`（现有）。`createRow` 见 UI-PAGE-JOURNAL-002（`account: ''`, `debit: ''`, `credit: ''`, `rate: '1'`）。`isBlankRow(row)` = `row.account === '' && row.debit === '' && row.credit === ''`（币种与汇率保持默认值的行视为空行）。现有初始 2 行 `mkLine` 均为空行，按 UI-TPL-TXN-010 初始只显示一行尾部空行。

| 列名称 | 顺序 | 默认宽 | 最小宽 | 最大宽 | 自适应 | 数据类型 | 编辑方式 | 对齐 | 数字格式 | 冻结 | 可见性 |
|---|---|---|---|---|---|---|---|---|---|---|---|
| （行号） | 0 | 36 | 36 | 36 | 固定 | — | 只读 | 中 | — | 左 | 始终 |
| `ledger.account` 科目 | 1 | — | 220 | — | flex | `account` | C-ACCOUNT；选项 = `accountOptions(rows)`（全部可过账科目，`rows` = `trialBalance(companyID, year)`，现有） | 左 | — | — | 始终 |
| `ledger.debit` 借方 | 2 | 128 | 128 | — | 金额自适应 | `money`（`maxDecimals=2`，`zeroAsEmpty`，不允许负数） | C-MONEY | 右 | UI-ACC-001、UI-ACC-003① | — | 始终 |
| `ledger.credit` 贷方 | 3 | 128 | 128 | — | 金额自适应 | `money`（同上） | C-MONEY | 右 | 同上 | — | 始终 |
| `ledger.currency` 币种 | 4 | 64 | 64 | 64 | 固定 | `currency` | C-CURRENCY | 左 | — | — | 始终 |
| `ledger.rate` 汇率（表头 Tooltip `acc.rate.hint`） | 5 | 96 | 96 | — | 金额自适应 | `rate` | C-RATE；行币种 = 账套本位币时该格只读且显示 `1.0000`（C-RATE 项 6；值保持 `'1'`） | 右 | UI-ACC-013 | — | 始终 |
| （删除） | 6 | 32 | 32 | 32 | 固定 | — | C-ICONBUTTON | 中 | — | 右 | 始终 |

粘贴 / 填充的列顺序 = 科目、借方、贷方、币种、汇率（与现有 `pasteGrid` 的 0–4 列映射一致）。粘贴的币种为空时保留该行原币种、汇率为空时取 `'1'`（现有 `pasteGrid` 行为）。为此两列的 `set` 定义为：币种 `set(row, v) => v === '' ? row : { ...row, currency: normCurrency(v) }`；汇率 `set(row, v) => ({ ...row, rate: v === '' ? '1' : v })`。

合计行：第 1 列 `report.total`；借方、贷方列 = 各非空行之和（`sumUnits`，取代现有 `parseFloat` 求和，DD-012）。币种、汇率列为空。

列业务校验（点击过账后生效）：`科目` 为空的非空行 → `ledger.err.noAccount`（对应现有 `lines.some(l => !l.account)`）。**不**校验「借贷只能填一边」「金额不能都为空」（现有无此规则，UI-TPL-JOURNAL-005）。

C-TOTALS：`acc.totalDebit`、`acc.totalCredit`、`acc.difference`（UI-ACC-017；不显示币种代码 —— 各行币种可能不同，合计是对录入数字的直接相加，这是现有行为，见 OQ-08）。

## 10. 按钮定义表

| 按钮 | 位置 | 变体 | 文案 key | 快捷键 | 可用条件 | 确认 | 操作后 |
|---|---|---|---|---|---|---|---|
| 过账 | ActionBar 右组最右 | primary | `ledger.post` | `Ctrl+Enter` | 科目数据就绪且非提交中（不平衡时**仍可点**，UI-TPL-JOURNAL-004） | 无 | §12 步骤 5 |
| 清空 | ActionBar 右组 | secondary | `action.clear` | — | 非提交中 | 脏时 UI-BUTTON-051 | UI-BUTTON-067 |
| 试算平衡 | PageHeader 右 | secondary | `ledger.viewTrial` | — | 始终 | 脏时经 UI-BUTTON-052 | 跳转 `/c/:id/reports?view=trial` |
| 删除行 | 表格行内 | danger-ghost（图标） | `ui.grid.deleteRow` | `Ctrl+Delete` | 非尾部空行 | 无 | UI-GRID-057 |

本页没有：冲销（`reverseEntry` API 存在但界面未使用，且无凭证列表 API —— OQ-03，MUST NOT 渲染；现有未使用的 key `ledger.reverse` `ledger.reverseLast` 保留不动）、草稿、打印、附件。现有「+ 加一行」按钮删除。

## 11. Tab 顺序及默认焦点

默认焦点：日期。顺序：试算平衡 → 日期 → 摘要 → 默认币种 → 表格（科目 → 借方 → 贷方 → 币种 → 汇率（可编辑时），逐行）→ 清空 → 过账。`Alt+L` 跳入表格。尾部空行借 / 贷格按 `=` 自动补平（UI-TPL-JOURNAL-006）。

## 12. 用户操作流程

1. 进入页面：加载 `trialBalance(companyID, year)` 作为科目选项来源（现有）。
2. 日期（Enter）→ 摘要（Enter）→ 默认币种（Enter）→ 进入表格。
3. 逐行：科目代码 + Tab → 借方或贷方金额 → Tab 经过币种、汇率 → 下一行。TotalsPanel 即时显示借贷合计与差额。
4. 尾部空行上 Enter → 过账按钮 → Enter；或 `Ctrl+Enter`。
5. 校验（顺序与现有一致）：①借贷平衡（`sumUnits(debit) === sumUnits(credit)`，UI-ACC-017）不满足 → MessageBar `ledger.err.unbalanced`，终止；②表格格式错误 / 科目必填 → UI-GRID-144；③至少一行非空行（`ui.grid.needOneRow`）；④日期合法。
6. 调用 `postEntry`，请求体与现有 `handlePost` 逐字段一致：`entry_date`、`entry_type: 'normal'`、`memo`、`idempotency_key: 'web:' + Date.now() + ':' + 随机 6 位`、`lines[]`：`account_code`、`debit: l.debit || '0'`、`credit: l.credit || '0'`、**`base_debit: l.debit || '0'`、`base_credit: l.credit || '0'`**、`currency`、`rate: l.rate || '1'`。
7. 成功：Toast `ledger.toast.posted`；明细重置、摘要清空，日期与默认币种保留；后台重新加载 `trialBalance`（现有）；焦点回日期。
8. 失败：MessageBar 显示 `e.message`；内容保留。

## 13. 不同业务状态下的页面表现

只有「新建并立即过账」一种业务状态（无草稿 OQ-01；无已过账凭证的查看 / 冲销界面 OQ-02、OQ-03）。页面状态同 T-TXN §5。差额显示：= 0 → `success`；≠ 0 → `error`（UI-ACC-017）；尚无任何金额时差额为 `0.00` 且按 `success` 显示。

## 14. 加载、空数据及异常状态

| 情形 | 表现 |
|---|---|
| 科目首次加载中 | C-DOCLAYOUT 内 `center`；过账 Disabled（`ui.action.loading`） |
| 科目加载失败（现有 `setError(String(e))`） | C-ERROR + 重试 |
| 账套没有任何科目 | 科目选择器菜单显示 `ui.sel.noAccounts` |
| 过账被后端拒绝（期间已锁、汇率 / 本位币金额不符、无权限等） | MessageBar 显示映射后的文案；内容保留 |

## 15. 不同窗口尺寸下的表现

同 T-TXN §4。列最小宽度之和 = 36+220+128+128+64+96+32 = 704px < 952px（1024 宽时的可用宽度），不出现横向滚动；宽屏下多余宽度全部给科目列。

## 16. 与其他页面的一致性要求

- 表格行为与 P-AR-INVOICE、P-AP-BILL、P-BANK-ENTRY 相同（同一 C-EDITGRID）。
- 借贷列的宽度、标题、对齐与 P-REPORTS 试算平衡一致（UI-ACC-016）。
- 科目选择器的选项标签格式与全系统一致（`代码 · 名称`）。

## 17. 必须保留的现有功能

1. 日期、摘要、默认币种（只影响新行）。
2. 明细行：科目（全部可过账科目）、借方、贷方、币种、汇率（默认 1）。
3. 同一行借贷可同时有值（由后端裁决）。
4. Excel 多行粘贴（列序：科目、借、贷、币种、汇率）与自动加行；拖拽向下填充。
5. Enter 换行、Tab 逐格、↑↓ 同列移动。
6. 实时借贷合计与平衡提示；不平衡时不能过账（点击后报错）。
7. 过账成功显示凭证号；清空明细与摘要；刷新科目余额数据。
8. 幂等键 `web:<时间戳>:<随机串>`。

## 18. 禁止修改的内容

- `postEntry` 的调用与请求体；**尤其是 `base_debit = debit`、`base_credit = credit`（不乘汇率）这一现有逻辑 —— 见 OQ-08，未经确认 MUST NOT 改为「金额 × 汇率」，也 MUST NOT 在界面上显示推算的本位币金额。**
- `entry_type: 'normal'`；幂等键生成方式。
- 汇率的方向与含义（原样提交用户输入，OQ-09）。
- `lib/` 下所有现有函数；`accountOptions` 的过滤规则。
- 路由 `/c/:companyID/entries`。后端任何代码。

## 19. 验收标准

1. T-TXN §8 全部通过。
2. 相同输入下 `postEntry` 请求体与改造前逐字段相同（含 `base_debit` / `base_credit`）。
3. 借 `0.1` + `0.2`、贷 `0.3`：差额显示 `0.00` 且为已平衡（整数运算）。
4. 不平衡时点过账：按钮可点、MessageBar 出现 `ledger.err.unbalanced`、无网络请求。
5. 修改表头默认币种为 USD：已有行币种不变；之后的新行规则符合 UI-PAGE-JOURNAL-002。
6. 行币种 = 本位币时汇率格只读显示 `1.0000`；改为外币后可编辑，输入 `0` → Invalid。
7. 页面上不再有内嵌试算平衡表；「试算平衡」按钮跳到报表页对应 Tab。
8. 切 EN 后无中文残留。
