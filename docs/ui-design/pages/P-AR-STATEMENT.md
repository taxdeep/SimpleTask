# P-AR-STATEMENT · 对账单

**必读最小文档集合**：[AI-IMPLEMENTATION-RULES.md](../AI-IMPLEMENTATION-RULES.md) → [business-lines/BL-00-Overview.md](../business-lines/BL-00-Overview.md)（§3、§4、§10）→ [business-lines/BL-01-Backend-Requirements.md](../business-lines/BL-01-Backend-Requirements.md) §2.11（`statement_note`）、§2.12、§2.13 → [templates/T-AGING.md](../templates/T-AGING.md) §4（对账单变体）→ [templates/T-DOC.md](../templates/T-DOC.md) §10（打印版式）→ [components/08-business-line.md](../components/08-business-line.md)（C-DATERANGE）→ [09-Accounting-Display.md](../09-Accounting-Display.md) → 本文件。

## 1. Page ID

`P-AR-STATEMENT`。阶段 BL-4。子视图：

| 子视图 | 路由 | 说明 |
|---|---|---|
| A 预览 `P-AR-STATEMENT-PREVIEW` | `/c/:id/ar/statements?party=&from=&to=&kind=activity\|balance` | 带外壳；Body 为纸张预览 |
| B 打印 `P-AR-STATEMENT-PRINT` | `/c/:id/ar/statements/print?party=<id>&from=&to=&kind=` 或 `?all=1&from=&to=&kind=` | 不带外壳（UI-BL-025）；加载完成后自动 `window.print()` 一次 |

AP 不出对账单（DD-BL-07）。

## 2. 页面名称

对账单（Customer statements）。Rail 子项与页面标题新增 key `nav.ar.statements`。打印版式标题 `stmt.docTitle`「对账单 / Statement」。

## 3. 当前源文件路径

不适用：现有系统没有对账单功能。目标文件：`web/src/pages/statements/StatementPage.tsx`（A）、`StatementPrintPage.tsx`（B）、`StatementSheet.tsx`（A 与 B 共用的版式组件，预览即打印）。API 客户端：`getStatement(companyID, partyId, { from, to, kind })`（BL-01 §2.13）、`getAging(companyID, 'ar', …)`（客户导航列表，§12）、`getArSettings(companyID)`（`statement_note`，BL-01 §2.11）。账套抬头取 `useCompany().company`（`Name` `Address` `TaxID`，UI-PAGE-005）。

## 4. 继承的页面模板

T-AGING §4（对账单变体）；纸张版式遵守 T-DOC §10（UI-TPL-DOC-070～074）。

## 5. 使用的公共组件

C-PAGE、C-FILTERBAR、C-CUSTOMER、C-ICONBUTTON、C-DATERANGE、C-SEGMENTED、C-BUTTON、C-CONFIRM、C-TOOLTIP、C-MESSAGEBAR、C-LOADING、C-EMPTY、C-ERROR；版式组件 `StatementSheet`（页面私有，非公共组件）。

## 6. 页面结构示意图

### A 预览

```
┌ PageHeader：对账单                         [打印全部有余额的客户] [打印 Ctrl+P] ┐
├ Toolbar：客户 [ACME Ltd.        ▾] [◀][▶] 3 / 42 │ 期间 [上月 ▾] │ (交易明细│未结余额) ┤
├ MessageBar ─────────────────────────────────────────────────────────────────────┤
├ Body（--color-surface-alt 背景，纵向滚动，纸张水平居中，上下边距 --space-6）─────┤
│            ┌──────────────── 794 × 1123（A4 @96dpi）──────────────────┐          │
│            │ Citus Demo Ltd.                               对账单      │          │
│            │ 100 Main St, Toronto                期间 2026-11-01 ~ 11-30│          │
│            │ 税号 123456789RT                    打印日期 2026-12-20    │          │
│            │                                                           │          │
│            │ 客户：ACME Ltd.（联系人 王五）              币种：CAD      │          │
│            │ 3 Queen St, Toronto                                        │          │
│            │ ┌──────┬──────┬──────────┬──────────┬───────┬───────┬────────┐│          │
│            │ │ 日期 │ 类型 │ 单号     │ 说明      │  借方 │  贷方 │  余额  ││          │
│            │ │      │      │          │ 期初余额  │       │       │5,000.00││          │
│            │ │11-03 │ 发票 │INV-000120│ PO 778    │1,000.00│      │6,000.00││          │
│            │ │11-15 │ 收款 │RCPT-00210│ CHQ 112   │       │400.00 │5,600.00││          │
│            │ │      │      │          │ 期末余额  │1,000.00│400.00│5,600.00││          │
│            │ └──────┴──────┴──────────┴──────────┴───────┴───────┴────────┘│          │
│            │ 账龄（截至 2026-11-30）                                     │          │
│            │ 未到期 2,000 │ 1–30 1,000 │ 31–60 — │ 61–90 — │ >90 2,600 │ 合计 5,600 │
│            │ 请于收到本对账单后 10 日内核对，如有疑问请联系……（statement_note）│          │
│            │                                               第 1 页 / 共 1 页│          │
│            └───────────────────────────────────────────────────────────┘          │
├ StatusBar：ACME Ltd. · 2 笔交易 · 期末余额 5,600.00                CAD · FY2026 · v  ┤
```

「未结余额」类型的表格列：单号 · 日期 · 到期日 · 原额 · 已收 · 余额 · 逾期天数；无期初 / 期末行，末行为「合计」。

### B 打印

无外壳；屏幕上与 A 的纸张相同，顶部一条非打印工具栏（`打印` primary、`关闭` secondary → 回到 A，带同样参数；批量时另显示进度「正在生成 n / m」）。批量时每位客户一张（或多张）纸，客户之间强制分页。

## 7. 布局及尺寸

- Toolbar 控件（左→右）：客户 C-CUSTOMER（xl 280）→ `◀` `▶` C-ICONBUTTON（`ChevronLeft` / `ChevronRight`，`size="sm"`）→ 位置文字「{i} / {n}」（`--text-sm` muted；客户不在导航列表中时不显示）→ 竖分隔线 → 期间 C-DATERANGE（200）→ 竖分隔线 → 类型 C-SEGMENTED。
- Body：背景 `--color-surface-alt`；纸张宽 794px（210mm @96dpi）、最小高 1123px，白底，`--shadow`，内边距 57px（15mm）；多页时纸张纵向堆叠，间距 `--space-6`。分页在预览中模拟：按打印时同样的规则（UI-TPL-DOC-073）用 `break-before` 计算不可行，因此**预览不分页**，只显示一张连续纸张，纸张高度随内容增长；页码文字只在打印时出现（DD-BL-185）。
- 纸张内字号（打印与预览相同，pt 换算为 px 按 1pt = 1.333px）：抬头账套名 14pt 600；文档标题「对账单」18pt 600；正文 10pt；表格 9pt；页脚 8pt `--n-500`。颜色只用黑与灰（UI-TPL-DOC-074）。
- 纸张内表格列宽（按纸张内容宽 680px = 180mm 分配）：

| 类型 | 列与宽度（px / mm） |
|---|---|
| 交易明细 `activity` | 日期 76 / 20 · 类型 64 / 17 · 单号 100 / 26.5 · 说明 flex（最小 120）· 借方 96 / 25.5 · 贷方 96 / 25.5 · 余额 104 / 27.5 |
| 未结余额 `balance` | 单号 100 / 26.5 · 日期 76 / 20 · 到期日 76 / 20 · 原额 104 / 27.5 · 已收 96 / 25.5 · 余额 104 / 27.5 · 逾期天数 flex（最小 64，右对齐） |
| 账龄脚注 | 6 等分：未到期 · 1–30 · 31–60 · 61–90 · >90 · 合计 |

- 视口宽 < 1280 时纸张按容器宽缩放：`transform: scale(min(1, (容器宽 − 48) / 794))`，最小 0.8（UI-TPL-AGING §6）；小于 0.8 时出现横向滚动。

## 8. 字段定义表

### 8.1 Toolbar

| 字段名称 | 所属区域 | 顺序 | 控件类型 | 宽度 | 对齐 | 默认值来源 | 必填 | 可编辑 | Tab 序 | 验证规则来源 |
|---|---|---|---|---|---|---|---|---|---|---|
| `stmt.customer` 客户 | Toolbar | 1 | C-CUSTOMER（选项 = 全部客户，含已停用者；停用者带 `status.inactive` 标记） | xl | 左 | `?party=`（客户 360 / 账龄抽屉带入）；缺省空 | 是（预览与打印的前提） | 是 | 3 | C-CUSTOMER 项 10 |
| 上一位 / 下一位 | Toolbar | 2 | C-ICONBUTTON ×2 | 28×28 | — | — | — | — | 4、5 | 无 |
| `stmt.period` 期间 | Toolbar | 3 | C-DATERANGE（预设同组件默认，另加「截至今天」= 本财年起 ~ 今天） | 200 | 左 | `?from=&to=`；缺省上个自然月（`from` = 上月 1 日，`to` = 上月末日） | 是 | 是 | 6 | C-DATERANGE 项 10 |
| `stmt.kind` 类型 | Toolbar | 4 | C-SEGMENTED：`stmt.kind.activity` 交易明细（`activity`，默认）/ `stmt.kind.balance` 未结余额（`balance`） | 内容宽 | 左 | `?kind=`，缺省 `activity` | 是 | 是 | 7 | 无。`balance` 时只使用 `to`（截止日），`from` 保留在 URL 但不参与请求，期间控件的文字后加 `stmt.balanceUsesTo`（「未结余额只用结束日」）Tooltip |

### 8.2 纸张内容（只读，字段来源）

| 字段名称 | 所属区域 | 顺序 | 控件类型 | 宽度 | 对齐 | 默认值来源 | 必填 | 可编辑 | Tab 序 | 验证规则来源 |
|---|---|---|---|---|---|---|---|---|---|---|
| 账套名称 | 抬头左 | 1 | 文本 | — | 左 | `useCompany().company.Name` | — | 否 | — | — |
| 账套地址 | 抬头左 | 2 | 文本（保留换行） | — | 左 | `company.Address`（空则不显示该行） | — | 否 | — | — |
| 税号 | 抬头左 | 3 | 文本 `stmt.taxId` + 值 | — | 左 | `company.TaxID`（空则不显示） | — | 否 | — | — |
| 标题 | 抬头右 | 4 | 文本 `stmt.docTitle` | — | 右 | — | — | 否 | — | — |
| 期间 / 截止日 | 抬头右 | 5 | `activity`：`stmt.periodLabel`「期间 {from} ~ {to}」；`balance`：`stmt.asOfLabel`「截至 {to}」 | — | 右 | URL | — | 否 | — | — |
| 打印日期 | 抬头右 | 6 | `stmt.printedOn` + 今天 | — | 右 | 浏览器本地日期 | — | 否 | — | — |
| 客户名称 / 联系人 | 客户块 | 7 | `stmt.to`「客户：」+ 名称 +（联系人非空时）「（`party.contact` {contact_name}）」 | — | 左 | 接口 `party` | — | 否 | — | — |
| 客户地址 | 客户块 | 8 | 文本（保留换行） | — | 左 | `party.address`（账单地址） | — | 否 | — | — |
| 币种 | 客户块右 | 9 | `stmt.currency` + 代码 | — | 右 | 接口返回的币种（OQ-BL-187） | — | 否 | — | — |
| 页脚说明 | 页脚 | 10 | 文本（保留换行，8pt） | — | 左 | 应收设置 `statement_note`（空则不显示） | — | 否 | — | — |

### 8.3 新增文案

| key | 中文 | English |
|---|---|---|
| `nav.ar.statements` | 对账单 | Statements |
| `stmt.customer` | 客户 | Customer |
| `stmt.prev` | 上一位有余额的客户 | Previous customer with a balance |
| `stmt.next` | 下一位有余额的客户 | Next customer with a balance |
| `stmt.position` | {i} / {n} | {i} of {n} |
| `stmt.period` | 期间 | Period |
| `stmt.kind` | 类型 | Type |
| `stmt.kind.activity` | 交易明细 | Activity |
| `stmt.kind.balance` | 未结余额 | Open items |
| `stmt.balanceUsesTo` | 未结余额只使用结束日 | Open items uses the end date only |
| `stmt.pickCustomer` | 选择客户以生成对账单 | Choose a customer to see the statement |
| `stmt.printAll` | 打印全部有余额的客户 | Print all customers with a balance |
| `stmt.printAllConfirm.title` | 打印 {n} 位客户的对账单？ | Print statements for {n} customers? |
| `stmt.printAllConfirm.body` | 将依次生成 {n} 份对账单，可能需要一些时间。 | {n} statements will be generated. This may take a while. |
| `stmt.printAllConfirm.ok` | 开始生成 | Generate |
| `stmt.printAll.none` | 所选截止日没有有余额的客户 | No customers have a balance at this date |
| `stmt.generating` | 正在生成 {i} / {n} | Generating {i} of {n} |
| `stmt.generateFailed` | {n} 位客户的对账单生成失败：{names} | Statements failed for {n} customers: {names} |
| `stmt.docTitle` | 对账单 | Statement |
| `stmt.taxId` | 税号 | Tax ID |
| `stmt.periodLabel` | 期间 {from} ~ {to} | Period {from} to {to} |
| `stmt.asOfLabel` | 截至 {to} | As of {to} |
| `stmt.printedOn` | 打印日期 {date} | Printed {date} |
| `stmt.to` | 客户： | To: |
| `stmt.currency` | 币种： | Currency: |
| `stmt.col.date` | 日期 | Date |
| `stmt.col.type` | 类型 | Type |
| `stmt.col.number` | 单号 | Number |
| `stmt.col.memo` | 说明 | Description |
| `stmt.col.debit` | 借方 | Charges |
| `stmt.col.credit` | 贷方 | Payments |
| `stmt.col.balance` | 余额 | Balance |
| `stmt.col.dueDate` | 到期日 | Due date |
| `stmt.col.original` | 原额 | Amount |
| `stmt.col.paid` | 已收 | Paid |
| `stmt.col.daysOverdue` | 逾期天数 | Days overdue |
| `stmt.row.opening` | 期初余额 | Opening balance |
| `stmt.row.closing` | 期末余额 | Closing balance |
| `stmt.row.total` | 合计 | Total |
| `stmt.row.noActivity` | 本期没有交易 | No activity in this period |
| `stmt.aging.title` | 账龄（截至 {date}） | Aging as of {date} |
| `stmt.page` | 第 {n} 页 / 共 {m} 页 | Page {n} of {m} |
| `stmt.status.summary` | {name} · {n} 笔交易 · 期末余额 {amount} | {name} · {n} transactions · closing {amount} |

英文的借方 / 贷方列用 Charges / Payments（对客户的单据不使用会计术语 Debit / Credit），属文案选择，不影响 UI-ACC-016 的列序（借方在左）。复用现有：`party.contact`（P-AR-CUSTOMER 新增）、`aging.col.*`（P-AR-AGING 新增，账龄脚注）、`doc.type.*`（BL-00 §5）、`bl.print`、`status.inactive`。

## 9. 表格列定义表

纸张中的表格不是 C-DATAGRID（是打印用的 `<table>`，无交互、无排序、无虚拟滚动）。列定义：

### 9.1 交易明细（`kind=activity`，行 = 接口 `lines[]`，按日期升序、同日按单号升序 —— 接口顺序）

| 列名称 | 顺序 | 默认宽 | 最小宽 | 最大宽 | 自适应 | 数据类型 | 编辑方式 | 对齐 | 数字格式 | 冻结 | 可见性 |
|---|---|---|---|---|---|---|---|---|---|---|---|
| `stmt.col.date` 日期 | 1 | 76 | 76 | 76 | 固定 | `date` | 只读 | 左 | UI-ACC-050 | — | 始终 |
| `stmt.col.type` 类型 | 2 | 64 | 64 | 64 | 固定 | `text`（`doc.type.*`） | 只读 | 左 | — | — | 始终 |
| `stmt.col.number` 单号 | 3 | 100 | 100 | 100 | 固定 | `code` | 只读 | 左 | — | — | 始终 |
| `stmt.col.memo` 说明 | 4 | — | 120 | — | flex | `text`：参考号；无则备注；期初 / 期末行显示 `stmt.row.opening` / `stmt.row.closing`（600） | 只读 | 左 | — | — | 始终 |
| `stmt.col.debit` 借方 | 5 | 96 | 96 | 96 | 固定 | `money`：发票 | 只读 | 右 | UI-ACC-001/003（空白） | — | 始终 |
| `stmt.col.credit` 贷方 | 6 | 96 | 96 | 96 | 固定 | `money`：收款、贷项通知 | 只读 | 右 | UI-ACC-001/003 | — | 始终 |
| `stmt.col.balance` 余额 | 7 | 104 | 104 | 104 | 固定 | `money`：接口 `lines[].balance`（**不**在前端累计） | 只读 | 右 | UI-ACC-001/002（负数不着色，打印只用黑灰） | — | 始终 |

首行「期初余额」（只有余额列有值 = `opening_balance`）；末行「期末余额」（借方、贷方列为本期合计，余额 = `closing_balance`，上边框 1px 黑）。期间内无交易时，两行之间插入一行 `stmt.row.noActivity`（说明列，muted）。作废的单据不出现（由后端排除，OQ-BL-186）。

### 9.2 未结余额（`kind=balance`，行 = 截止日余额 ≠ 0 的发票与未核销收款 / 贷项，按到期日升序）

| 列名称 | 顺序 | 默认宽 | 最小宽 | 最大宽 | 自适应 | 数据类型 | 编辑方式 | 对齐 | 数字格式 | 冻结 | 可见性 |
|---|---|---|---|---|---|---|---|---|---|---|---|
| `stmt.col.number` 单号 | 1 | 100 | 100 | 100 | 固定 | `code` | 只读 | 左 | — | — | 始终 |
| `stmt.col.date` 日期 | 2 | 76 | 76 | 76 | 固定 | `date` | 只读 | 左 | UI-ACC-050 | — | 始终 |
| `stmt.col.dueDate` 到期日 | 3 | 76 | 76 | 76 | 固定 | `date`（收款 / 贷项空白） | 只读 | 左 | UI-ACC-050 | — | 始终 |
| `stmt.col.original` 原额 | 4 | 104 | 104 | 104 | 固定 | `money`（收款 / 贷项为负数） | 只读 | 右 | UI-ACC-001/002 | — | 始终 |
| `stmt.col.paid` 已收 | 5 | 96 | 96 | 96 | 固定 | `money`（0 → 空白） | 只读 | 右 | UI-ACC-001/003 | — | 始终 |
| `stmt.col.balance` 余额 | 6 | 104 | 104 | 104 | 固定 | `money` | 只读 | 右 | UI-ACC-001/002 | — | 始终 |
| `stmt.col.daysOverdue` 逾期天数 | 7 | — | 64 | — | flex | `int`（≤ 0 → 空白） | 只读 | 右 | 整数 | — | 始终 |

末行「合计」：余额列 = 各行之和（应 = `closing_balance`；不等时以接口 `closing_balance` 为准显示，并在控制台记录警告，不在纸面提示）。

### 9.3 账龄脚注（两种类型都有）

一行 6 格表格：标签行（`aging.col.current` … `aging.col.d90plus`、`aging.col.total`，9pt 600）+ 数值行（接口 `aging{}`，0 显示 `—`）。标题 `stmt.aging.title`（日期 = `to`）。

## 10. 按钮定义表

| 按钮 | 位置 | 变体 | 文案 key | 快捷键 | 可用条件 | 确认 | 操作后 |
|---|---|---|---|---|---|---|---|
| 打印 | A PageHeader 最右 | primary + `Printer` | `bl.print` | `Ctrl+P`（拦截浏览器默认打印） | 已选客户且预览已加载 | 无 | 打开 B（同窗口导航，`?party=&from=&to=&kind=`） |
| 打印全部有余额的客户 | A PageHeader 右 | secondary + `Printer` | `stmt.printAll` | — | 导航列表已加载且 n > 0；n = 0 时 Disabled，Tooltip `stmt.printAll.none` | n > 50 时 C-CONFIRM（`stmt.printAllConfirm.*`，非 danger）；n ≤ 50 直接执行 | 打开 B（`?all=1&from=&to=&kind=`） |
| 上一位 | A Toolbar | C-ICONBUTTON `ChevronLeft`，Tooltip `stmt.prev` | — | `Alt+↑` | 当前客户在导航列表中且不是第一位；不在列表中时 = 跳到列表第一位 | 无 | `?party=` 换为上一位，重新加载预览 |
| 下一位 | A Toolbar | C-ICONBUTTON `ChevronRight`，Tooltip `stmt.next` | — | `Alt+↓` | 不是最后一位；不在列表中时 = 跳到第一位 | 无 | 同上 |
| 打印（B 工具栏） | B 顶部非打印工具栏 | primary | `bl.print` | `Ctrl+P` | 全部已生成 | 无 | `window.print()` |
| 关闭（B 工具栏） | B 顶部非打印工具栏 | secondary | `action.close` | `Esc` | 始终 | 无 | → A（单客户：同参数；批量：`?from=&to=&kind=`，客户为空） |

## 11. Tab 顺序及默认焦点

A：默认焦点 客户（`?party=` 已带入时为「打印」）。Tab：打印全部 → 打印 → 客户 → 上一位 → 下一位 → 期间 → 类型 → 纸张（纸张作为一个可聚焦区域 `tabIndex=0`，`↑` `↓` `PageUp` `PageDown` 滚动 Body）。B：默认焦点 打印；Tab：打印 → 关闭。

## 12. 用户操作流程

1. 进入 A（从 Rail、客户 360「对账单」、账龄抽屉「生成对账单」）。
2. 导航列表：进入页面及 `to` 变化时请求 `GET /ar/aging?as_of=<to>&basis=due`（不带 `currency`，期望返回全部币种，见 OQ-BL-186），取 `total + unallocated ≠ 0` 的客户，按名称升序去重 → 导航列表（`n` 位）。
3. 选客户 / 改期间 / 改类型 → `GET /ar/statements/<partyId>?from=&to=&kind=` → 渲染纸张；同时（首次）`GET /ar/settings` 取 `statement_note`（失败时不显示页脚说明，不报错）。新请求发出时取消旧请求。
4. `Alt+↓` 逐位查看；`Ctrl+P` → B → 自动弹出打印对话框。
5. 批量：「打印全部有余额的客户」→（> 50 位先确认）→ B `?all=1`：B 先请求导航列表（同第 2 步），再以并发 4 依次请求每位客户的对账单，进度文字 `stmt.generating`；全部完成后渲染并自动 `window.print()` 一次。某位客户失败：跳过该客户，完成后 B 工具栏下方 MessageBar `warning` `stmt.generateFailed`（列出名称，最多 10 个，其余以「等」省略），已生成的照常打印。
6. 打印版式：`@page { size: A4 portrait; margin: 15mm }`；客户之间 `break-before: page`；表格表头每页重复、行不断开（UI-TPL-DOC-073）；页码用 CSS 计数器 `counter(page)` / `counter(pages)`（`stmt.page`）放在每页页脚；批量打印时页码按整个打印作业连续计数（浏览器限制，见 DD-BL-185）。

## 13. 不同业务状态下的页面表现

| 状态 | 表现 |
|---|---|
| 客户本期无交易、余额 0 | 纸张照常渲染：期初 0、`stmt.row.noActivity`、期末 0；可打印（不在批量列表中） |
| 客户余额为负（预收） | 余额显示负数（黑色）；账龄脚注各区间按接口值 |
| 客户已停用 | 可选、可打印；Toolbar 客户选择器中有停用标记；纸张上不显示停用状态 |
| 客户有多币种单据 | 按 OQ-BL-187 处理：接口返回多个币种段时，每个币种一段（各自的币种行、表格、账龄脚注），段之间空 `--space-6`、打印时不强制分页 |
| `kind=balance` 且 `from` 存在 | `from` 不参与请求（§8.1） |

## 14. 加载、空数据及异常状态

| 情形 | 表现 |
|---|---|
| 未选客户 | Body 中央 C-EMPTY `stmt.pickCustomer`（无按钮）；「打印」Disabled |
| 预览加载中 | 纸张位置显示 C-LOADING `skeleton`（纸张轮廓 + 8 行） |
| 预览加载失败 | 纸张位置 C-ERROR + 重试 |
| 客户不存在（404） | C-ERROR `party.err.notFound`；客户选择器清空 |
| 导航列表加载失败 | `◀` `▶` 与「打印全部」Disabled，Tooltip `ui.error.load`；预览不受影响 |
| B 批量生成中 | 纸张区域显示进度文字与 C-LOADING `bar`；「打印」Disabled |
| B 全部失败 | MessageBar `error` + 「关闭」 |

## 15. 不同窗口尺寸下的表现

| 视口宽 | 表现 |
|---|---|
| ≥ 1280 | 纸张 794px 居中 |
| 1024–1279 | 纸张缩放（最小 0.8，§7）；Toolbar 中位置文字「{i} / {n}」隐藏 |
| 任意高度 | Body 纵向滚动；Toolbar 不滚动 |

## 16. 与其他页面的一致性要求

- 纸张版式（字号、页边距、颜色、表头重复、作废水印规则）与单据打印版式 T-DOC §10 一致；抬头布局与发票打印版式相同（左账套、右文档标题）。
- 账龄区间名称与 P-AR-AGING 相同（复用 `aging.col.*`）。
- 客户 360（P-AR-CUSTOMER）「对账单」按钮与账龄抽屉「生成对账单」都进入本页 A 并带 `?party=`；从账龄进入时还带 `?to=<as_of>`（`from` 缺省为 `to` 所在月的 1 日）。

## 17. 必须保留的现有功能

不适用：现有系统没有对账单功能，本页为新增。

## 18. 禁止修改的内容

- 对账单内容（期初、逐行余额、期末、账龄）**只由后端计算**（BL-01 §2.13）；前端 MUST NOT 用发票 / 收款列表自行拼对账单或累计余额。
- 不提供邮件发送（OQ-BL-03、UI-TPL-AGING-024）；不提供版式自定义（UI-TPL-DOC-075）。
- 不修改客户资料、单据。
- 现有 i18n key 的译文。

## 19. 验收标准

1. T-AGING UI-TPL-AGING-020～024 全部通过。
2. 预览与打印输出逐像素一致（除页码只在打印中出现）。
3. 期初 + 本期借方 − 本期贷方 = 期末，且与接口返回一致；余额列取自接口。
4. `Alt+↓` 连按：在有余额的客户间按名称顺序切换，位置文字随之变化；到最后一位时「下一位」Disabled。
5. 从客户 360 点「对账单」进入：客户已选、期间为上月、预览已加载，按 `Ctrl+P` 进入打印页并自动弹出打印对话框。
6. 批量打印 60 位客户：先出现确认框；生成完成后每位客户从新页开始；表头跨页重复。
7. 无交易且余额为 0 的客户：纸张显示「本期没有交易」，不出现在批量打印中。
8. EN 界面：借贷列为 Charges / Payments，无中文残留。
9. 1024 宽：纸张缩放显示且无横向滚动条（缩放 ≥ 0.8 时）。

## 20. 实际实现（v0.44）

源文件：后端 `modules/accounting/ar/statement.go`；前端 `pages/StatementsPage.tsx`、`components/StatementNoteDialog.tsx`、`lib/statements.ts`、`lib/statementPdf.ts`、`lib/usePdfFrame.ts`。版式测试在 `web/tests/statement.test.ts`。

| 项目 | 设计 | 实现 | 原因 |
|---|---|---|---|
| 预览与打印 | 网页纸张预览，另有打印页 B | 预览就是要打印的 PDF，直接在页面里显示；没有单独的打印页 | 预览与打印必然一致，并且能看到真实分页；与报表的打印方式相同。取代 DD-BL-185 |
| 页码 | 批量时连续计数 | 每位客户从第 1 页起计 | 每份对账单要单独寄给客户 |
| 纸张 | A4 | Letter | 加拿大通用纸张，与报表、支票一致 |
| 选客户 | 下拉框 + 上一位 / 下一位 | 左侧列出截止日有余额的客户及金额，点击切换；另有下拉框可选任何客户 | 一眼看到谁欠多少 |
| 批量 | 单独按钮，超过 50 位先确认 | 名单第一项「全部」（`?party=all`），合成一个 PDF；预览后才打印，所以不另确认 | 先看到再打印 |
| 文字语言 | 跟随界面 | 单独选择，默认英文，按账套记在浏览器里 | 读对账单的是客户，不是操作的人 |
| 说明列 | 参考号，没有则用备注 | 类型 · 参考号，发票加到期日；**不含备注** | 备注可能是内部内容 |
| 未结单据的列 | 原额、已收、余额 | 原额、未付，另有逾期天数 | 列太多时说明会被挤掉 |
| 参数 | `kind=activity\|balance` | `type=open`（省略为交易明细）、`period`（与报表相同的期间） | 与报表页一致 |
| 页脚说明 | 只读取 | 可在本页修改（管理员） | 应收设置页尚未做 |

入口：左侧菜单「销售与应收」、客户页「对账单」按钮、应收账龄报表、报表目录。

没有做：邮件发送、`Ctrl+P` 与 `Alt+↑/↓` 快捷键。OQ-BL-186、OQ-BL-187 已按本期处理实现：不带币种、排除作废、每个币种一段。

## 本页登记

| 编号 | 类型 | 内容 |
|---|---|---|
| DD-BL-185 | 决策 | 屏幕预览不模拟分页（连续纸张）；页码只在打印时由 CSS 计数器生成；批量打印的页码按整个打印作业连续计数（浏览器不支持按客户重置 `counter(pages)`）。理由：浏览器无可靠的分页预览 API，模拟分页与实际打印会不一致 |
| DD-BL-186 | 决策 | 对账单英文版借贷列用 Charges / Payments，中文仍为借方 / 贷方 |
| OQ-BL-186 | 待确认 | ①`GET /ar/aging` 不带 `currency` 时是否返回全部币种（对账单导航列表需要「所有有余额的客户」）；②对账单是否排除作废单据。本期处理：按「返回全部币种、排除作废」实现；后端若坚持必带币种，导航列表改为对账套本位币与各客户币种逐一请求后合并 |
| OQ-BL-187 | 待确认 | 客户有多种币种单据时对账单的结构（BL-01 §2.13 响应为单币种）。本期处理：前端支持响应为 `sections[]`（每个币种一段）的扩展形式；后端只返回单币种时按客户币种显示，其他币种单据不出现在对账单上 |
