# 08 · Page Templates（标准页面模板）

> 每个页面 MUST 由且仅由下列模板之一（或页面文档明确声明的组合）构成。模板规定「区域怎么分、谁滚动、焦点怎么走、按钮在哪」；页面文档只填「有哪些字段 / 列 / 动作」。
> 模板与全局规范冲突时以**模板**为准；页面与模板冲突时以**页面文档中明确声明的例外**为准（例外同时登记到 [14-Design-Decisions.md](14-Design-Decisions.md) §3）。

## 1. 模板清单

| 模板 ID | 名称 | 规范 | 用于的页面 |
|---|---|---|---|
| T-LIST | 列表页 | [templates/T-LIST.md](templates/T-LIST.md) | P-HOME、P-COMPANIES、P-BANK-ACCOUNTS、P-BANK-TX、P-PAYROLL-RUNS、P-MEMBERS、P-ADMIN |
| T-MASTER | 主数据页（列表 + 停靠编辑面板） | [templates/T-MASTER.md](templates/T-MASTER.md) | P-CHART、P-PAYROLL-EMPLOYEES |
| T-TXN | 单据录入页 | [templates/T-TXN.md](templates/T-TXN.md) | P-BANK-ENTRY、（业务线单据经 T-DOC 继承）、P-PAYROLL-RUN |
| T-JOURNAL | 凭证录入页（T-TXN 的变体） | [templates/T-TXN.md](templates/T-TXN.md) §7 | P-JOURNAL |
| T-ALLOC | 收付款与核销页（**已被 T-DOC §8 取代**，DD-BL-02；仅保留作现有行为参考） | [templates/T-ALLOC.md](templates/T-ALLOC.md) | — |
| T-DOCLIST | 业务单据列表（T-LIST 扩展） | [templates/T-DOCLIST.md](templates/T-DOCLIST.md) | 业务线全部单据与往来单位列表 |
| T-DOC | 业务单据页（新建 / 编辑 / 详情 / 打印；含收付款核销变体、批量付款变体） | [templates/T-DOC.md](templates/T-DOC.md) | P-AR-QUOTE / ORDER / INVOICE / RECEIPT / CREDIT、P-AP-ORDER / BILL / PAYMENT / CREDIT / PAYBILLS |
| T-HUB | 业务线工作台 | [templates/T-HUB.md](templates/T-HUB.md) | P-AR-HUB、P-AP-HUB |
| T-PARTY360 | 往来单位 360 | [templates/T-PARTY360.md](templates/T-PARTY360.md) | P-AR-CUSTOMER、P-AP-VENDOR |
| T-AGING | 账龄 / 对账单 | [templates/T-AGING.md](templates/T-AGING.md) | P-AR-AGING、P-AP-AGING、P-AR-STATEMENT |
| T-REPORT | 报表页 | [templates/T-REPORT.md](templates/T-REPORT.md) | P-REPORTS |
| T-RECON | 银行对账页 | [templates/T-RECON.md](templates/T-RECON.md) | P-RECON |
| T-SETTINGS | 设置页 | [templates/T-SETTINGS.md](templates/T-SETTINGS.md) | P-PROFILE、P-PERIODS、P-PAYROLL-SETTINGS、P-AR-SETTINGS、P-AP-SETTINGS |
| T-DASH | 仪表盘 | [templates/T-DASH.md](templates/T-DASH.md) | P-DASHBOARD |
| T-DIALOG | 对话框 / Lookup | [templates/T-DIALOG.md](templates/T-DIALOG.md) | 各页的小表单对话框（清单见该文件） |
| T-AUTH | 登录 / 初始化 | [templates/T-AUTH.md](templates/T-AUTH.md) | P-LOGIN、P-SETUP |

## 2. 所有模板共同遵守

| 编号 | 级别 | 规则 |
|---|---|---|
| UI-TPL-001 | MUST | 骨架固定为 UI-LAYOUT-003：PageHeader → Tabs → Toolbar → MessageBar → Body → ActionBar → StatusBar。模板只决定哪些区域存在以及 Body 内如何分区。 |
| UI-TPL-002 | MUST | 带 Tabs 的页面：每个 Tab 面板各自套用一个模板；Toolbar 与 ActionBar 属于当前 Tab（切换 Tab 时内容随之切换，但这两条区域的**高度与位置不变**；某个 Tab 没有 ActionBar 时，ActionBar 区域不渲染、Body 相应变高 —— 这是允许的）。 |
| UI-TPL-003 | MUST | 每个模板给出 1024 / 1280 / 1920 三档宽度下的表现；页面文档只需写与模板不同之处。 |
| UI-TPL-004 | MUST | 每个模板的「状态」一节列出的状态，页面 MUST 全部实现（首次加载、重新加载、空、错误、提交中、无权限）。 |
| UI-TPL-005 | MUST | 模板中的示意图使用字符画；图中尺寸以文字说明为准。 |

## 3. 组合规则

- 一个路由 = 一个页面（Page ID 以 `P-` 开头）。带 Tabs 的路由，其每个 Tab 也有独立的 Page ID，并各自有一份页面文档或在同一文档内分节。
- T-DIALOG 不是独立页面，它被其他页面调用；它的实例清单与字段在调用页面的文档中定义。
- 模板 MUST NOT 被嵌套（例如 T-MASTER 的编辑面板里不得再放一个 T-TXN）。唯一例外：T-ALLOC 右栏（见该模板）。
