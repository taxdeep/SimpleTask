# T-RECON · 银行对账页模板

> 必读：[03-Layout-System.md](../03-Layout-System.md)、[05-Data-Grid.md](../05-Data-Grid.md) §0 与 §A、[components/05-document.md](../components/05-document.md)（C-TOTALS）、[07-Action-System.md](../07-Action-System.md)、[09-Accounting-Display.md](../09-Accounting-Display.md)、[templates/T-DIALOG.md](T-DIALOG.md)。
> 现有流程（**保持不变**）：选择银行账户 → 填写对账单日期、期末余额与银行手续费 / 利息 → 开始对账 → 在「支出」「存入」两栏勾选已清算的交易，直到差额为 0 → 完成对账。可放弃进行中的对账，可撤销最近一次已完成的对账，可查看历史对账。所有余额、差额都来自后端的对账报告。

## 1. 三种模式

| 模式 | 条件（现有判定） | Body 内容 | ActionBar |
|---|---|---|---|
| `HOME` | 当前账户没有打开的对账（`report === null`） | 历史对账列表（T-LIST 形态） | 不渲染 |
| `EDIT` | `report.status === 'draft'` | 对账工作区（可勾选） | 渲染 |
| `VIEW` | 打开了一条已完成的对账 | 对账工作区（只读） | 渲染（仅「关闭」） |

## 2. 结构

```
┌ PageHeader ───────────────────────────────────────────────────────────┐
│ 银行对账  [进行中]  对账单日期 2026-11-30              [开始对账]       │
├ Toolbar ──────────────────────────────────────────────────────────────┤
│ 银行账户 [1010 · 支票账户 ▾]   上次对账至 2026-10-31                    │
│   EDIT/VIEW 追加： ☐ 隐藏对账单日期之后的交易   [全部勾选] [全部取消]   │
├ MessageBar ───────────────────────────────────────────────────────────┤
├ Body ─ HOME ──────────────────────────────────────────────────────────┤
│ ┌ Panel fill「对账历史」C-DATAGRID ─────────────────────────────────┐ │
│ │ 对账单日期 │ 对账单余额 │ 状态 │ [继续 / 查看]                      │ │
│ └──────────────────────────────────────────────────────────────────┘ │
├ Body ─ EDIT / VIEW ───────────────────────────────────────────────────┤
│ ┌ 支出 Panel (flex 1) ──────────┐ ┌ 存入 Panel (flex 1) ────────────┐ │
│ │ ☑ │日期│凭证│摘要│金额         │ │ ☑ │日期│凭证│摘要│金额          │ │
│ │ …（各自滚动）                  │ │ …（各自滚动）                   │ │
│ │ 已勾选 12 笔        4,200.00   │ │ 已勾选 8 笔         9,800.00    │ │
│ └────────────────────────────────┘ └─────────────────────────────────┘ │
│ ┌ 汇总 Panel（高度固定，横向排列 C-TOTALS 各项）────────────────────┐ │
│ │ 期初余额 │ 已清算合计 │ 手续费 │ 利息 │ 已清算余额 │ 对账单余额 │ 差额 │ │
│ └──────────────────────────────────────────────────────────────────┘ │
├ ActionBar（EDIT）─────────────────────────────────────────────────────┤
│ [放弃对账]      差额 0.00 · 可以完成对账      [修改对账单…] [完成对账]  │
├ StatusBar ────────────────────────────────────────────────────────────┤
```

## 3. 规则

| 编号 | 级别 | 规则 |
|---|---|---|
| UI-TPL-RECON-001 | MUST | 银行账户用 Toolbar 中的 C-COMBOBOX 选择（选项 label `账号 · 名称`，`required`）；`EDIT` / `VIEW` 模式下 Read-only（先关闭或放弃当前对账才能换账户）。记住上次账户的 localStorage 逻辑与 `?account=` 参数保持现状。其右显示现有文案 `recon.lastReconciled`（有已完成对账时）。 |
| UI-TPL-RECON-002 | MUST | 「开始对账」（PageHeader 右，`primary`；仅 `HOME` 模式渲染）打开 **D-RECON-BEGIN**（T-DIALOG，`md`）：对账单日期、期初余额（Calculated 显示）、期末余额、手续费 + 费用科目、利息 + 收入科目。确认 → 现有 `startReconciliation` → 进入 `EDIT`。字段定义见 P-RECON 页面文档。 |
| UI-TPL-RECON-003 | MUST | `EDIT` 模式修改对账单信息：ActionBar「修改对账单…」打开同一个对话框（预填当前值；确认 → 现有 `updateReconciliation`）。现有页面的「内嵌编辑行 + 保存对账单按钮」由此取代，因此不再存在「对账单已修改但未保存」的中间状态。修改时只有「对账单日期」「期末余额」可编辑；手续费、利息及其科目为 Read-only（现有界面在草稿阶段只回传这四项的原值，能否修改见 OQ-33）。 |
| UI-TPL-RECON-004 | MUST | 两栏各是一个 C-PANEL（`padding="none"`，`fill`，标题 = 现有 `recon.chequesPayments` / `recon.depositsCredits`）+ C-DATAGRID（`selection`）。两栏等宽，间距 `--section-gap`。列：勾选（`--check-col-w`）、日期 96、凭证号 88、摘要 `flex`（min 120）、金额 120。金额一律显示绝对值（现有行为）。表头勾选框 = 本栏全选 / 全不选（现有逻辑：有未勾选 → 全选；否则全不选）。每栏 `<tfoot>`：`已勾选 {n} 笔` + 本栏已勾选金额合计（从行数据用 `sumUnits` 汇总，仅作显示）。 |
| UI-TPL-RECON-005 | MUST | 勾选交互：点击行任意位置或 `Space` 切换。**乐观更新**：立即改变该行勾选显示 → 后台调用现有 `setReconciliationCleared` → 用返回后重新获取的报告刷新汇总；请求期间汇总 Panel 显示 C-LOADING `bar`，两栏保持可操作；连续勾选的请求按顺序串行发送。失败 → 回滚该行显示并在 MessageBar 报错。MUST NOT 在每次勾选时清空或重绘整张表、MUST NOT 丢失滚动位置。 |
| UI-TPL-RECON-006 | MUST | 已勾选的行背景 UI-STATE-005（现有 `row-active` 的含义）。行的排序与分栏沿用现有逻辑（按日期、凭证号；金额 < 0 进支出栏、> 0 进存入栏）。 |
| UI-TPL-RECON-007 | MUST | 汇总 Panel：一行横向排列的若干「标签 + 数值」项（标签 `--text-sm` `--color-text-secondary` 在上，数值 `--text-md` 在下，等宽数字，项间距 `--space-6`），内容与显示条件沿用现有 `recon-totals`：期初余额、已清算合计、（仅 `EDIT`）手续费、利息、已清算余额、对账单余额（现有界面未显示此项；取报告的 `statement_balance`，属于新增的只读显示）、**差额**。差额项：= 0 → `--color-success` + `CheckCircle2`；≠ 0 → `--color-negative` + `XCircle`，字重 700。全部数值来自后端报告字段，MUST NOT 在前端推算。 |
| UI-TPL-RECON-008 | MUST | ActionBar（`EDIT`）：左组 `放弃对账`（`danger-ghost`，C-CONFIRM）；提示区：差额 = 0 → `recon.balanced` 现有文案（`success`）；≠ 0 → `差额 {x}`（`error`）；右组 `修改对账单…`（`secondary`）→ `完成对账`（`primary`，现有 `recon.reconcileNow`；差额 ≠ 0 时 Disabled，`disabledReason = t('recon.reason.diff')`「差额必须为 0.00」）。ActionBar（`VIEW`）：右组仅 `关闭`（沿用现有 `recon.leave` 的行为 = 调用 `reload()`：该账户有草稿对账时进入该草稿的 `EDIT`，否则回 `HOME`）。 |
| UI-TPL-RECON-009 | MUST | `HOME` 模式的历史列表（账户存在草稿对账时现有逻辑会自动打开它，因此 `HOME` 下通常只有已完成的记录；仍按下述规则处理 draft 行以防万一）：行动作 `继续`（draft）/ `查看`（completed）为 `link` 按钮，也是行的 `onRowActivate`。「撤销最近一次对账」（现有 `recon.undoLast`）放在**最近一条已完成**记录的行操作列（`danger-ghost` `link`），其余行不显示该动作。 |
| UI-TPL-RECON-010 | MUST | PageHeader：标题 `recon.title`；`EDIT` → C-BADGE `warning`（进行中）+ 说明 `recon.forPeriod`；`VIEW` → C-BADGE `success`（已完成）+ 同样说明。现有页面右上角的「← 银行」链接删除（Rail 已提供导航）。 |
| UI-TPL-RECON-011 | MUST | Toolbar 的「隐藏对账单日期之后的交易」C-CHECKBOX 与「全部勾选 / 全部取消」（`secondary` `sm`，仅 `EDIT`）保持现有行为。 |
| UI-TPL-RECON-012 | MUST | 现有「开始」界面上的 `recon.locateDiff` 按钮实际行为只是清空期末余额输入框，名不副实；本设计不保留该按钮（DD-023）。 |

## 4. 焦点顺序

`HOME`：初始焦点 = 银行账户选择器 → 开始对账 → 历史列表。
`EDIT`：初始焦点 = 支出栏表格 → 存入栏表格 → ActionBar。`F6` 在 支出栏 ↔ 存入栏 ↔ ActionBar 间切换。两栏内 ↑↓ 移动、`Space` 勾选、`Ctrl+A` 本栏全选。`Alt+R` 打开「修改对账单…」并聚焦期末余额。
`VIEW`：同 `EDIT`，无勾选。

## 5. 响应式

| 视口 | 表现 |
|---|---|
| 宽 ≥ 1280 | 两栏并排。 |
| 宽 1024–1279 | 两栏并排；「凭证号」列隐藏。 |
| 高 < 720 | 汇总 Panel 的标签与数值改为同一行（标签在左），高度减半。 |

## 6. 状态

首次加载（账户与科目）：Body `center`。没有银行账户：Body C-EMPTY（文案 `recon.noAccounts` + 按钮「前往银行」跳转 `/c/:id/bank`）。`HOME` 无历史：C-EMPTY（`recon.noHistory`「还没有对账记录」+ 按钮「开始对账」）。栏内无交易：C-EMPTY 行内（现有 `recon.noLines`）。完成对账成功：Toast（现有 `recon.completed`），模式变为 `VIEW`。

## 7. 使用的组件

C-PAGE、C-COMBOBOX、C-CHECKBOX、C-PANEL、C-DATAGRID、C-BADGE、C-ACTIONBAR、C-BUTTON、C-DIALOG、C-FIELD、C-DATEPICKER、C-MONEY、C-ACCOUNT、C-CONFIRM、C-TOAST、C-MESSAGEBAR、C-LOADING、C-EMPTY、C-ERROR。

## 8. 验收

1. 连续快速勾选 10 行：每行立即显示勾选，最终汇总与后端一致，无整表闪烁，滚动位置不变。
2. 差额 ≠ 0 时「完成对账」Disabled 并能看到原因；= 0 时可用。
3. 500 笔交易：两栏各自滚动，汇总与 ActionBar 固定。
4. 所有发往后端的请求（start / update / setCleared / complete / discard / reopen）与改造前参数一致。
5. 仅键盘可完成一次完整对账。
