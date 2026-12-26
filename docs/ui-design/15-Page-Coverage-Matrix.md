# 15 · Page Coverage Matrix（页面覆盖清单）

> 用途：确认「每一个真实存在的页面都有设计文档、有迁移任务」，以及「需求中提到但系统不存在的页面如何处理」。
> 页面清单的权威来源是 `web/src/App.tsx` 的路由表与 `web/src/pages/` 目录（提交 `7ea359f`）。

## 1. 真实页面覆盖

| # | 路由 | 源文件 | Page ID | 模板 | 设计文档 | 迁移任务 | 对话框 |
|---|---|---|---|---|---|---|---|
| 1 | （未登录） | `LoginPage.tsx` | P-LOGIN | T-AUTH | [pages/P-LOGIN.md](pages/P-LOGIN.md) | TASK-054 | — |
| 2 | （首次运行） | `SetupPage.tsx` | P-SETUP | T-AUTH | [pages/P-SETUP.md](pages/P-SETUP.md) | TASK-054 | — |
| 3 | `/` | `HomePage.tsx` | P-HOME | T-LIST | [pages/P-HOME.md](pages/P-HOME.md) | TASK-052 | — |
| 4 | `/companies` | `CompanyPage.tsx` | P-COMPANIES | T-LIST | [pages/P-COMPANIES.md](pages/P-COMPANIES.md) | TASK-052 | 见页面文档 |
| 5 | `/c/:id` | `DashboardPage.tsx` | P-DASHBOARD | T-DASH | [pages/P-DASHBOARD.md](pages/P-DASHBOARD.md) | TASK-051 | — |
| 12 | `/c/:id/entries` | `LedgerPage.tsx` | P-JOURNAL | T-JOURNAL | [pages/P-JOURNAL.md](pages/P-JOURNAL.md) | TASK-040 | — |
| 13 | `/c/:id/bank` · `view=accounts` | `BankPage.tsx` | P-BANK-ACCOUNTS | T-LIST | [pages/P-BANK.md](pages/P-BANK.md) §A | TASK-043 | D-BANK-ACCOUNT-NEW |
| 14 | `/c/:id/bank` · `view=entry` | `BankPage.tsx` | P-BANK-ENTRY | T-TXN | [pages/P-BANK.md](pages/P-BANK.md) §B | TASK-043 | — |
| 15 | `/c/:id/bank` · `view=tx` | `BankPage.tsx` | P-BANK-TX | T-LIST | [pages/P-BANK.md](pages/P-BANK.md) §C | TASK-043 | — |
| 16 | `/c/:id/reconcile` | `ReconcilePage.tsx` | P-RECON | T-RECON | [pages/P-RECON.md](pages/P-RECON.md) | TASK-044 | D-RECON-BEGIN |
| 17 | `/c/:id/chart` | `ChartAccountPage.tsx` | P-CHART | T-MASTER | [pages/P-CHART.md](pages/P-CHART.md) | TASK-045 | — |
| 20 | `/c/:id/reports` | `ReportsPage.tsx` | P-REPORTS（4 个报表 Tab） | T-REPORT | [pages/P-REPORTS.md](pages/P-REPORTS.md) | TASK-047 | — |
| 21 | `/c/:id/periods` | `PeriodsPage.tsx` | P-PERIODS | T-SETTINGS | [pages/P-PERIODS.md](pages/P-PERIODS.md) | TASK-048 | 见页面文档 |
| 22 | `/c/:id/payroll` · `view=runs` | `PayrollPage.tsx` | P-PAYROLL-RUNS、P-PAYROLL-RUN | T-LIST、T-TXN | [pages/P-PAYROLL.md](pages/P-PAYROLL.md) §A | TASK-050 | 见页面文档 |
| 23 | `/c/:id/payroll` · `view=employees` | `PayrollPage.tsx` | P-PAYROLL-EMPLOYEES | T-MASTER | [pages/P-PAYROLL.md](pages/P-PAYROLL.md) §B | TASK-050 | — |
| 24 | `/c/:id/payroll` · `view=settings` | `PayrollPage.tsx` | P-PAYROLL-SETTINGS | T-SETTINGS | [pages/P-PAYROLL.md](pages/P-PAYROLL.md) §C | TASK-050 | — |
| 25 | `/c/:id/members` | `MembersPage.tsx` | P-MEMBERS | T-LIST | [pages/P-MEMBERS.md](pages/P-MEMBERS.md) | TASK-053 | D-MEMBER-ADD |
| 26 | `/c/:id/profile` | `ProfilePage.tsx` | P-PROFILE | T-SETTINGS | [pages/P-PROFILE.md](pages/P-PROFILE.md) | TASK-049 | — |
| 27 | `/admin` | `AdminPage.tsx` | P-ADMIN | T-LIST | [pages/P-ADMIN.md](pages/P-ADMIN.md) | TASK-053 | D-USER-NEW、D-COMPANY-NEW |
| — | `*` | — | （重定向到 `/`） | — | 不需要设计 | — | — |

覆盖结论：`pages/` 目录下 18 个页面组件全部有设计文档与迁移任务；16 条路由全部覆盖。`ArPage.tsx`、`ApPage.tsx`、`PartiesPage.tsx`（原第 6～11、18、19 行）由下表的业务线页面取代。

### 1.1 业务线页面（[business-lines/BL-00-Overview.md](business-lines/BL-00-Overview.md)）

| # | 路由（前缀 `/c/:id`） | 取代 / 来源 | Page ID | 模板 | 设计文档 | 任务 | 阶段 |
|---|---|---|---|---|---|---|---|
| B1 | `/ar` | `ArPage.tsx` | P-AR-HUB | T-HUB | [pages/P-AR-HUB.md](pages/P-AR-HUB.md) | TASK-105、145 | BL-1 / BL-4 |
| B2 | `/customers…`（设计为 `/ar/customers…`） | `PartyListPage` `PartyPage` `PartyNewPage`（v0.43 已实现，v0.45 加导出） | P-AR-CUSTOMER | T-DOCLIST + T-PARTY360 | [pages/P-AR-CUSTOMER.md](pages/P-AR-CUSTOMER.md) | TASK-104、143 | BL-1 |
| B3 | `/ar/quotes…` | 新 | P-AR-QUOTE | T-DOCLIST + T-DOC | [pages/P-AR-QUOTE.md](pages/P-AR-QUOTE.md) | TASK-131 | BL-3 |
| B4 | `/ar/orders…` | 新 | P-AR-ORDER | T-DOCLIST + T-DOC | [pages/P-AR-ORDER.md](pages/P-AR-ORDER.md) | TASK-132 | BL-3 |
| B5 | `/ar/invoices…` | `ArPage.tsx` 发票 + 列表 | P-AR-INVOICE | T-DOCLIST + T-DOC | [pages/P-AR-INVOICE.md](pages/P-AR-INVOICE.md) | TASK-102 | BL-1 |
| B6 | `/ar/receipts…` | `ArPage.tsx` 收款、`AllocationPanel.tsx` | P-AR-RECEIPT | T-DOCLIST + T-DOC §8 | [pages/P-AR-RECEIPT.md](pages/P-AR-RECEIPT.md) | TASK-103 | BL-1 |
| B7 | `/ar/credits…` | 新 | P-AR-CREDIT | T-DOCLIST + T-DOC | [pages/P-AR-CREDIT.md](pages/P-AR-CREDIT.md) | TASK-121 | BL-2 |
| B8 | `/ar/statements` | `StatementsPage`（v0.44 已实现） | P-AR-STATEMENT | T-AGING | [pages/P-AR-STATEMENT.md](pages/P-AR-STATEMENT.md) | TASK-142 | BL-4 |
| B9 | `/ar/aging` | 新 | P-AR-AGING | T-AGING | [pages/P-AR-AGING.md](pages/P-AR-AGING.md) | TASK-141、143 | BL-4 |
| B10 | `/ar/settings` | 新 | P-AR-SETTINGS | T-SETTINGS | [pages/P-AR-SETTINGS.md](pages/P-AR-SETTINGS.md) | TASK-124 | BL-2 |
| B11 | `/ap` | `ApPage.tsx` | P-AP-HUB | T-HUB | [pages/P-AP-HUB.md](pages/P-AP-HUB.md) | TASK-115、145 | BL-1 / BL-4 |
| B12 | `/vendors…`（设计为 `/ap/vendors…`） | 同 B2（v0.43 已实现） | P-AP-VENDOR | T-DOCLIST + T-PARTY360 | [pages/P-AP-VENDOR.md](pages/P-AP-VENDOR.md) | TASK-114 | BL-1 |
| B13 | `/ap/orders…` | 新 | P-AP-ORDER | T-DOCLIST + T-DOC | [pages/P-AP-ORDER.md](pages/P-AP-ORDER.md) | TASK-133 | BL-3 |
| B14 | `/ap/bills…` | `ApPage.tsx` 账单 + 列表 | P-AP-BILL | T-DOCLIST + T-DOC | [pages/P-AP-BILL.md](pages/P-AP-BILL.md) | TASK-112 | BL-1 |
| B15 | `/ap/payments…` | `ApPage.tsx` 付款、`AllocationPanel.tsx` | P-AP-PAYMENT | T-DOCLIST + T-DOC §8 | [pages/P-AP-PAYMENT.md](pages/P-AP-PAYMENT.md) | TASK-113 | BL-1 |
| B16 | `/ap/pay-bills` | 新 | P-AP-PAYBILLS | T-DOC §9 | [pages/P-AP-PAYBILLS.md](pages/P-AP-PAYBILLS.md) | TASK-144 | BL-4 |
| B17 | `/ap/credits…` | 新 | P-AP-CREDIT | T-DOCLIST + T-DOC | [pages/P-AP-CREDIT.md](pages/P-AP-CREDIT.md) | TASK-121 | BL-2 |
| B18 | `/ap/aging` | 新 | P-AP-AGING | T-AGING | [pages/P-AP-AGING.md](pages/P-AP-AGING.md) | TASK-141、144 | BL-4 |
| B19 | `/ap/settings` | 新 | P-AP-SETTINGS | T-SETTINGS | [pages/P-AP-SETTINGS.md](pages/P-AP-SETTINGS.md) | TASK-124 | BL-2 |

旧的 `P-AR-DOCS`、`P-AP-DOCS`、`P-CUSTOMERS`、`P-VENDORS` 文档保留为「已被取代」的指引文件，不再有对应任务。

非页面的界面组成部分：

| 组成 | 设计文档 | 任务 |
|---|---|---|
| Application Shell（Rail、TopBar、StatusBar） | [03-Layout-System.md](03-Layout-System.md) | TASK-030 |
| 全局搜索（`GlobalSearch.tsx`） | 03 UI-LAYOUT-023、C-SEARCHBOX；逻辑不变 | TASK-030（外观）、TASK-080（文字） |
| 应用启动加载态（`App.tsx` 的 `loading`） | T-AUTH §5 | TASK-054 |

## 2. 需求中点名的页面 ↔ 本系统的对应

| 需求中的名称 | 本系统对应 | 说明 |
|---|---|---|
| Sales Invoice | P-AR-INVOICE（业务线） | 已覆盖 |
| Purchase Bill | P-AP-BILL（业务线） | 已覆盖 |
| Receive Payment | P-AR-RECEIPT | 已覆盖 |
| Pay Bills | P-AP-PAYMENT、P-AP-PAYBILLS（批量） | 已覆盖 |
| Journal Entry | P-JOURNAL | 已覆盖 |
| Banking | P-BANK（三个 Tab） | 已覆盖 |
| Bank Reconciliation | P-RECON | 已覆盖 |
| Chart of Accounts | P-CHART | 已覆盖 |
| Customers | P-AR-CUSTOMER（列表 + 360） | 已覆盖 |
| Vendors | P-AP-VENDOR（列表 + 360） | 已覆盖 |
| Financial Reports | P-REPORTS | 已覆盖 |
| Settings | P-PROFILE、P-PERIODS、P-MEMBERS、P-ADMIN、P-PAYROLL-SETTINGS | 已覆盖 |
| **Products and Services** | **不存在**（无数据表、无 API、无页面） | 不设计具体页面；[pages/RESERVED.md](pages/RESERVED.md) 记录预留约定；OQ-06 |
| **Foreign Currency** | **不存在前端页面**（后端有汇率查找；工作区另有未提交的自动取汇率模块，不属于本次范围） | 同上；OQ-06。汇率的**显示与录入**规则已在 09 §2 与 C-RATE 定义 |
| （工资 Payroll） | P-PAYROLL | 需求未点名，但系统存在，已覆盖 |
| （税码设置） | **不存在**（只有 `listTaxCodes` 只读接口，税码在各单据中以选择器使用） | [pages/RESERVED.md](pages/RESERVED.md)；OQ-06 |

## 3. 模板使用统计

| 模板 | 使用它的页面数 | 页面 |
|---|---|---|
| T-LIST | 7 | P-HOME、P-COMPANIES、P-BANK-ACCOUNTS、P-BANK-TX、P-PAYROLL-RUNS、P-MEMBERS、P-ADMIN |
| T-MASTER | 2 | P-CHART、P-PAYROLL-EMPLOYEES |
| T-TXN | 2（另经 T-DOC 继承） | P-BANK-ENTRY、P-PAYROLL-RUN |
| T-JOURNAL | 1 | P-JOURNAL |
| T-ALLOC | 0（已被 T-DOC §8 取代） | — |
| T-DOCLIST | 11 | 业务线全部单据列表与往来单位列表 |
| T-DOC | 10 | P-AR-QUOTE、ORDER、INVOICE、RECEIPT、CREDIT；P-AP-ORDER、BILL、PAYMENT、CREDIT、PAYBILLS |
| T-HUB | 2 | P-AR-HUB、P-AP-HUB |
| T-PARTY360 | 2 | P-AR-CUSTOMER、P-AP-VENDOR |
| T-AGING | 3 | P-AR-AGING、P-AP-AGING、P-AR-STATEMENT |
| T-REPORT | 1 | P-REPORTS |
| T-RECON | 1 | P-RECON |
| T-SETTINGS | 5 | P-PROFILE、P-PERIODS、P-PAYROLL-SETTINGS、P-AR-SETTINGS、P-AP-SETTINGS |
| T-DASH | 1 | P-DASHBOARD |
| T-AUTH | 2 | P-LOGIN、P-SETUP |
| T-DIALOG | 实例见 [templates/T-DIALOG.md](templates/T-DIALOG.md) §3 | — |

## 4. 规范文档清单

| 文档 | 内容 | 规则编号前缀 |
|---|---|---|
| [README.md](README.md) | 总览与导读 | — |
| [AI-IMPLEMENTATION-RULES.md](AI-IMPLEMENTATION-RULES.md) | 开发 AI 执行指南（首先阅读） | AI-RULE |
| [00-Design-Principles.md](00-Design-Principles.md) | 设计目标与禁止的风格 | UI-PRIN |
| [01-UI-Audit.md](01-UI-Audit.md) | 现状审查 | A-xx（问题编号） |
| [02-Design-Tokens.md](02-Design-Tokens.md) | 颜色、字体、尺寸、间距、密度、图标 | UI-TOKEN、UI-COLOR、UI-STATE、UI-FONT、UI-SPACE、UI-RADIUS、UI-SHADOW、UI-BORDER、UI-Z、UI-MOTION、UI-SIZE、UI-DENSITY、UI-ICON |
| [03-Layout-System.md](03-Layout-System.md) | 外壳与各区域 | UI-LAYOUT |
| [04-Component-Library.md](04-Component-Library.md) + `components/` | 组件 | UI-CMP、UI-INPUT、UI-SEL、UI-FB、UI-CMP-LOADING |
| [05-Data-Grid.md](05-Data-Grid.md) | 表格 | UI-GRID |
| [06-Keyboard-Interaction.md](06-Keyboard-Interaction.md) | 键盘与焦点 | UI-KEY |
| [07-Action-System.md](07-Action-System.md) | 按钮与操作 | UI-BUTTON |
| [08-Page-Templates.md](08-Page-Templates.md) + `templates/` | 页面模板 | UI-TPL |
| [09-Accounting-Display.md](09-Accounting-Display.md) | 会计显示 | UI-ACC |
| [10-Responsive-Design.md](10-Responsive-Design.md) | 分辨率与缩放 | UI-RESP |
| [11-Performance-Requirements.md](11-Performance-Requirements.md) | 性能 | UI-PERF |
| [12-Implementation-Guide.md](12-Implementation-Guide.md) | 实施约定、i18n、任务清单 | UI-IMPL、TASK |
| [13-Acceptance-Checklist.md](13-Acceptance-Checklist.md) | 验收清单 | A1…A8、B、C |
| [14-Design-Decisions.md](14-Design-Decisions.md) | 设计决策、待确认事项、例外登记 | DD、OQ |
| [15-Page-Coverage-Matrix.md](15-Page-Coverage-Matrix.md) | 本文件 | — |
| `pages/` | 逐页设计 | UI-PAGE |
