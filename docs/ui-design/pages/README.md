# pages/ · 逐页设计文档的约定与索引

## 1. 页面清单（路由 → Page ID → 文档）

| 路由 | 源文件（`web/src/pages/`） | Page ID | 模板 | 文档 |
|---|---|---|---|---|
| （未登录） | `LoginPage.tsx` | P-LOGIN | T-AUTH | [P-LOGIN.md](P-LOGIN.md) |
| （首次运行） | `SetupPage.tsx` | P-SETUP | T-AUTH | [P-SETUP.md](P-SETUP.md) |
| `/` | `HomePage.tsx` | P-HOME | T-LIST | [P-HOME.md](P-HOME.md) |
| `/companies` | `CompanyPage.tsx` | P-COMPANIES | T-LIST | [P-COMPANIES.md](P-COMPANIES.md) |
| `/c/:id` | `DashboardPage.tsx` | P-DASHBOARD | T-DASH | [P-DASHBOARD.md](P-DASHBOARD.md) |
| `/c/:id/entries` | `LedgerPage.tsx` | P-JOURNAL | T-JOURNAL | [P-JOURNAL.md](P-JOURNAL.md) |
| `/c/:id/bank?view=accounts`（默认） | `BankPage.tsx` | P-BANK-ACCOUNTS | T-LIST | [P-BANK.md](P-BANK.md) §A |
| `/c/:id/bank?view=entry` | `BankPage.tsx` | P-BANK-ENTRY | T-TXN | [P-BANK.md](P-BANK.md) §B |
| `/c/:id/bank?view=tx` | `BankPage.tsx` | P-BANK-TX | T-LIST | [P-BANK.md](P-BANK.md) §C |
| `/c/:id/reconcile` | `ReconcilePage.tsx` | P-RECON | T-RECON | [P-RECON.md](P-RECON.md) |
| `/c/:id/chart` | `ChartAccountPage.tsx` | P-CHART | T-MASTER | [P-CHART.md](P-CHART.md) |
| `/c/:id/reports` | `ReportsPage.tsx` | P-REPORTS | T-REPORT | [P-REPORTS.md](P-REPORTS.md) |
| `/c/:id/periods` | `PeriodsPage.tsx` | P-PERIODS | T-SETTINGS | [P-PERIODS.md](P-PERIODS.md) |
| `/c/:id/payroll?view=runs`（默认） | `PayrollPage.tsx` | P-PAYROLL-RUNS / P-PAYROLL-RUN | T-LIST / T-TXN | [P-PAYROLL.md](P-PAYROLL.md) §A |
| `/c/:id/payroll?view=employees` | `PayrollPage.tsx` | P-PAYROLL-EMPLOYEES | T-MASTER | [P-PAYROLL.md](P-PAYROLL.md) §B |
| `/c/:id/payroll?view=settings` | `PayrollPage.tsx` | P-PAYROLL-SETTINGS | T-SETTINGS | [P-PAYROLL.md](P-PAYROLL.md) §C |
| `/c/:id/members` | `MembersPage.tsx` | P-MEMBERS | T-LIST | [P-MEMBERS.md](P-MEMBERS.md) |
| `/c/:id/profile` | `ProfilePage.tsx` | P-PROFILE | T-SETTINGS | [P-PROFILE.md](P-PROFILE.md) |
| `/admin` | `AdminPage.tsx` | P-ADMIN | T-LIST | [P-ADMIN.md](P-ADMIN.md) |
| —（不存在） | — | P-ITEMS、P-FX、P-TAX | — | [RESERVED.md](RESERVED.md) |

业务线之外的路由本身**不变**（`App.tsx` 的 `<Route>` 列表保持）；新增的只有查询参数 `view`。业务线路由见 §1.1。原有的 `?q=`、`?account=` 保持。

### 1.1 业务线页面（销售与应收 / 采购与应付）

路由、导航、单据状态、转换的唯一来源是 [../business-lines/BL-00-Overview.md](../business-lines/BL-00-Overview.md)。以下页面取代原来的 P-AR-INVOICE（单页）、P-AR-RECEIPT、P-AR-DOCS、P-AP-BILL（单页）、P-AP-PAYMENT、P-AP-DOCS、P-CUSTOMERS、P-VENDORS；旧路由按 UI-BL-022 重定向。

| 路由（前缀 `/c/:id`） | 现有源文件 | Page ID | 模板 | 文档 |
|---|---|---|---|---|
| `/ar` | `ArPage.tsx`（被取代） | P-AR-HUB | T-HUB | [P-AR-HUB.md](P-AR-HUB.md) |
| `/customers…`（设计为 `/ar/customers…`） | `PartyListPage` `PartyPage` `PartyNewPage`（v0.43，v0.45 加导出） | P-AR-CUSTOMER | T-DOCLIST + T-PARTY360 | [P-AR-CUSTOMER.md](P-AR-CUSTOMER.md) |
| `/ar/quotes…` | —（新） | P-AR-QUOTE | T-DOCLIST + T-DOC | [P-AR-QUOTE.md](P-AR-QUOTE.md) |
| `/ar/orders…` | —（新） | P-AR-ORDER | T-DOCLIST + T-DOC | [P-AR-ORDER.md](P-AR-ORDER.md) |
| `/ar/invoices…` | `ArPage.tsx` | P-AR-INVOICE | T-DOCLIST + T-DOC | [P-AR-INVOICE.md](P-AR-INVOICE.md) |
| `/ar/receipts…` | `ArPage.tsx`、`AllocationPanel.tsx` | P-AR-RECEIPT | T-DOCLIST + T-DOC §8 | [P-AR-RECEIPT.md](P-AR-RECEIPT.md) |
| `/ar/credits…` | —（新） | P-AR-CREDIT | T-DOCLIST + T-DOC | [P-AR-CREDIT.md](P-AR-CREDIT.md) |
| `/ar/statements` | `StatementsPage`（v0.44） | P-AR-STATEMENT | T-AGING（对账单变体） | [P-AR-STATEMENT.md](P-AR-STATEMENT.md) |
| `/ar/aging` | —（新） | P-AR-AGING | T-AGING | [P-AR-AGING.md](P-AR-AGING.md) |
| `/ar/settings` | —（新） | P-AR-SETTINGS | T-SETTINGS | [P-AR-SETTINGS.md](P-AR-SETTINGS.md) |
| `/ap` | `ApPage.tsx`（被取代） | P-AP-HUB | T-HUB | [P-AP-HUB.md](P-AP-HUB.md) |
| `/vendors…`（设计为 `/ap/vendors…`） | 同上（v0.43） | P-AP-VENDOR | T-DOCLIST + T-PARTY360 | [P-AP-VENDOR.md](P-AP-VENDOR.md) |
| `/ap/orders…` | —（新） | P-AP-ORDER | T-DOCLIST + T-DOC | [P-AP-ORDER.md](P-AP-ORDER.md) |
| `/ap/bills…` | `ApPage.tsx` | P-AP-BILL | T-DOCLIST + T-DOC | [P-AP-BILL.md](P-AP-BILL.md) |
| `/ap/payments…` | `ApPage.tsx`、`AllocationPanel.tsx` | P-AP-PAYMENT | T-DOCLIST + T-DOC §8 | [P-AP-PAYMENT.md](P-AP-PAYMENT.md) |
| `/ap/pay-bills` | —（新） | P-AP-PAYBILLS | T-DOC §9 | [P-AP-PAYBILLS.md](P-AP-PAYBILLS.md) |
| `/ap/credits…` | —（新） | P-AP-CREDIT | T-DOCLIST + T-DOC | [P-AP-CREDIT.md](P-AP-CREDIT.md) |
| `/ap/aging` | —（新） | P-AP-AGING | T-AGING | [P-AP-AGING.md](P-AP-AGING.md) |
| `/ap/settings` | —（新） | P-AP-SETTINGS | T-SETTINGS | [P-AP-SETTINGS.md](P-AP-SETTINGS.md) |

## 2. 页面文档的固定结构（19 节，标题与顺序不得改动）

每份页面文档开头先给「必读最小文档集合」，然后依次为：

1. Page ID
2. 页面名称
3. 当前源文件路径
4. 继承的页面模板
5. 使用的公共组件
6. 页面结构示意图
7. 布局及尺寸
8. 字段定义表
9. 表格列定义表
10. 按钮定义表
11. Tab 顺序及默认焦点
12. 用户操作流程
13. 不同业务状态下的页面表现
14. 加载、空数据及异常状态
15. 不同窗口尺寸下的表现
16. 与其他页面的一致性要求
17. 必须保留的现有功能
18. 禁止修改的内容
19. 验收标准

某节对该页面不适用时写「不适用」并说明原因，不得省略该节。页面只写**模板未规定或与模板不同**的内容；与模板相同处写「同 T-XXX §n」。

## 3. 表格的列（两种定义表的固定表头）

**字段定义表**（第 8 节）：

| 字段名称 | 所属区域 | 顺序 | 控件类型 | 宽度 | 对齐 | 默认值来源 | 必填 | 可编辑 | Tab 序 | 验证规则来源 |
|---|---|---|---|---|---|---|---|---|---|---|

- 「字段名称」写 i18n key 与中文；「控件类型」写组件 ID；「宽度」写 UI-SIZE 档位名（`xs/sm/md/lg/xl/fill`）；「默认值来源」「验证规则来源」MUST 指向现有源码中的具体位置（状态变量名 / 函数名）或写「新增：规则编号」。

**表格列定义表**（第 9 节）：

| 列名称 | 顺序 | 默认宽 | 最小宽 | 最大宽 | 自适应 | 数据类型 | 编辑方式 | 对齐 | 数字格式 | 冻结 | 可见性 |
|---|---|---|---|---|---|---|---|---|---|---|---|

- 宽度单位 px。「自适应」取值：`固定` / `flex`（吸收剩余宽度）/ `金额自适应`（UI-GRID-009）。「最大宽」：`—` 表示无上限（仅 flex 与金额自适应列）。
- 「数据类型」写 C-DATAGRID / C-EDITGRID 的列 `type`。「编辑方式」：`只读` / `计算` / 编辑器组件 ID。
- 「数字格式」引用 UI-ACC 编号。「冻结」：`左` / `右` / `—`。「可见性」：`始终` 或隐藏条件。

## 4. 通用约定

| 编号 | 级别 | 规则 |
|---|---|---|
| UI-PAGE-001 | MUST | 页面规则编号格式 `UI-PAGE-<页面名>-<三位序号>`，页面名取 Page ID 去掉 `P-` 前缀。 |
| UI-PAGE-002 | MUST | 文案：现有 i18n key 一律复用（页面文档写出 key）；现有源码里写死的中文改为 key；新增 key 列在该页文档第 8 节末尾的「新增文案」表（key、中文、English）。 |
| UI-PAGE-003 | MUST | 「必须保留的现有功能」一节逐条对应现有源码行为；实现后每条都要能在界面上复现。 |
| UI-PAGE-004 | MUST | 「禁止修改的内容」至少包含：该页调用的 API 函数及其请求体构造、`lib/` 下的计算函数、后端错误码映射、幂等键的生成方式、路由路径。 |
| UI-PAGE-005 | MUST | 页面取当前账套信息（本位币、角色、名称）统一通过 `useCompany()`（由 C-SHELL 的 `CompanyRoute` 用 React Context 提供现有的 `company` 对象；纯前端新增，不涉及后端）。页面 MUST NOT 再各自调用 `myCompanies()` 取这些信息。`useCompany()` 返回 `{ company: Company, setCompany(next: Company): void }`；`Company` 即 `lib/types.ts` 的现有类型（含可选的 `AllowedCurrencies?: string[]`）。`setCompany` 只更新上下文中的对象（P-PROFILE 保存成功后调用），不发请求。 |
| UI-PAGE-006 | MUST | AP 类页面（P-AP-*）与对应的 AR 类页面保持对称（UI-ACC-042）；其文档给出完整的字段 / 列 / 按钮表，流程与状态部分可写「同 P-AR-* 第 n 节，名词按替换表替换」。 |
