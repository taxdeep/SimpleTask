# 01 · UI Audit（现有系统审查）

> 审查对象：`web/`（提交 `7ea359f`，Citus v0.04）。本文件只陈述现状与结论，不含规则。每个问题都标出由哪条规范 / 哪个任务解决。

## 1. 技术栈

| 项 | 现状 | 结论 |
|---|---|---|
| 框架 | React 19.1、TypeScript 5.8、Vite 6.3、react-router-dom 7.6 | **保留** |
| UI 库 / 表格库 / 状态库 / 图标库 / 日期库 | 全部没有（`package.json` 仅 3 个运行时依赖） | **保持不引入**；仅新增 `lucide-react`（UI-CMP-012） |
| 样式 | 单一全局文件 `src/styles.css`（600 行），10 个 CSS 变量（`--bg --card --text --muted --border --accent --accent-hover --danger --ok --shadow`） | **替换**为 Token + 按组件拆分的 CSS（02、UI-PERF-013） |
| 国际化 | `lib/i18n.tsx`：`useLang()` / `t(key)`，zh / en 字典；语言存于账套（后端）与 `localStorage['workbuddy.lang']` | **保留**机制；补齐缺失的 key |
| 金额 | API 以十进制字符串传金额；`lib/money.ts` 用 BigInt 以 1/10000 为单位精确运算 | **保留并推广**到所有合计 |
| 搜索 | `lib/search.ts` 的 `rank` / `matchScore`，供 Combobox、列表过滤、全局搜索共用 | **保留** |
| 后端 | Go 单体，REST `/api/...`，账套级 `/api/c/{companyID}/...`；后端裁决一切会计规则 | 不在本次范围，**不得改动** |

## 2. 路由与页面清单

见 [15-Page-Coverage-Matrix.md](15-Page-Coverage-Matrix.md)（唯一清单）。共 18 个页面组件（`pages/*.tsx`），16 条路由 + 登录 / 初始化两个路由外页面。

## 3. 现有公共组件

| 组件（`src/components/`） | 行数 | 作用 | 结论 |
|---|---|---|---|
| `AppShell.tsx` | 117 | 左侧深色导航（168px，emoji 图标）+ 顶部工具条（账套名、全局搜索、语言切换、成员 / 管理链接、退出） | **改造**为 C-SHELL：保留导航项与显示条件、语言切换逻辑；改结构与样式（03） |
| `LineGrid.tsx` | 350 | 明细录入表格：每格恒为 `<input>`；Enter 下一行首格、Tab 逐格、↑↓ 同列；TSV 多格粘贴；拖拽填充；行号；页脚合计 | **替换**为 C-EDITGRID；其键盘 / 粘贴 / 填充行为作为新表格的子集保留（05 §B 项 14） |
| `Combobox.tsx` | 281 | 可输入过滤的选择器，Portal 菜单、自动翻转、`freeText`、`emptyLabel`、`arrowOpens` | **保留并改造**为 C-COMBOBOX（搜索与键盘逻辑不动） |
| `GlobalSearch.tsx` | 410 | Ctrl+K / `/` 全局搜索：页面、发票、账单、往来单位、科目、收付款、银行账户、其他账套；15 秒缓存 | **保留**；仅换外观类与图标 |
| `ListFilter.tsx` | 80 | 列表过滤框 + `useListFilter()`（`?q=`） | **改造**为 C-SEARCHBOX；钩子保留 |
| `Highlight.tsx` | 12 | 高亮命中文字 | **保留** |
| `StatusBadge.tsx` | 29 | `DocStatusBadge`、`AllocStatusBadge` | **改造**为 C-BADGE 的业务封装；判定逻辑保留 |
| `AllocationPanel.tsx` | 241 | 收付款核销：已核销明细（可撤销）、候选单据与本次金额、自动分配、双击填满 | **保留逻辑**，按 T-ALLOC 重排 |
| `BankReconciliation.tsx` | 347 | 旧版对账组件 | **删除**：无任何引用的死代码（已被 `ReconcilePage` 取代） |

缺失的公共组件（现由各页面手写，因而各不相同）：按钮、输入框、下拉、日期、复选框、表单字段、只读表格、页签、对话框、确认框、消息条、提示、加载、空状态、错误状态、页面骨架。全部由 04 的清单补齐。

## 4. 现有主要业务流程（全部保留）

| 流程 | 现状 | 新设计中的承载 |
|---|---|---|
| 开发票 → 过账 → 登记收款（可直接应用到刚过账的发票）→ 余额核销 | `ArPage`：一个长页面自上而下排列发票录入、收款表单、核销面板、发票列表、收款列表 | 同一路由三个 Tab：P-AR-INVOICE / P-AR-RECEIPT / P-AR-DOCS；跨 Tab 的预填与「直接应用」联动保留 |
| 采购账单 → 过账 → 登记付款 → 核销 | `ApPage`：`ArPage` 的近似复制 | P-AP-BILL / P-AP-PAYMENT / P-AP-DOCS，与 AR 对称 |
| 手工凭证过账 | `LedgerPage`：日期 / 摘要 / 默认币种 + 明细（科目、借、贷、币种、汇率）+ 下方试算表 | P-JOURNAL；试算表移除（报表页已有） |
| 银行账户、交易批量录入、交易记录 | `BankPage`：新建账户表单 + 账户按钮组 + 批量录入表格 + 已过账交易表 | P-BANK 三个 Tab |
| 银行对账（两步：开始 → 勾选至差额为 0 → 完成；可放弃、可撤销上一次） | `ReconcilePage` | P-RECON（T-RECON）；「开始」改为对话框 |
| 科目表、客户、供应商维护 | 顶部表单卡片 + 过滤 + 表格；点「编辑」后页面滚回顶部 | T-MASTER：列表 + 停靠编辑面板 |
| 报表：试算平衡、资产负债、损益、科目明细（钻取） | `ReportsPage`：胶囊形页签 | P-REPORTS（T-REPORT） |
| 会计期间：月结、锁定 / 关闭、年结、开启财年 | `PeriodsPage` | P-PERIODS |
| 工资：工资单（草稿 → 定稿过账 → 可重开）、员工、设置 | `PayrollPage`：三个页签 | P-PAYROLL |
| 账套资料、财年起始、本位币、允许币种 | `ProfilePage` | P-PROFILE |
| 成员与角色 | `MembersPage` | P-MEMBERS |
| 系统管理：用户、账套 | `AdminPage` | P-ADMIN |
| 账套选择 | `HomePage`（`/`）、`CompanyPage`（`/companies`） | P-HOME、P-COMPANIES |
| 登录、首次初始化 | `LoginPage`、`SetupPage` | P-LOGIN、P-SETUP |
| 全局搜索、列表 `?q=` 过滤、对账页记住上次账户 | 各处 | 保留 |

## 5. 不一致之处

| # | 问题 | 证据 | 解决 |
|---|---|---|---|
| A-01 | 图标用 emoji，随操作系统字体变化 | `AppShell.tsx` 的 `icon: '🏠'` 等 16 处 | UI-ICON-001 |
| A-02 | 控件尺寸三套并存 | 全局 `input` 5×8 内边距 / 13px；`.party-form` 8×10 / 14px；`.bank-tx-form` 另一套 | UI-INPUT-001、UI-SIZE-001 |
| A-03 | 圆角 11 种取值 | `styles.css`：0、2、4、5、6、8、9、10、16、20px、50% | UI-RADIUS-001～004 |
| A-04 | 字号 10 种取值（11～28px） | `styles.css` | UI-FONT-010～015 |
| A-05 | 胶囊按钮 `.pill` 既当页签又当按钮又当快捷入口 | `ReportsPage`、`ReconcilePage`、`DashboardPage`、Home / Company 的范围切换 | C-TABS、C-SEGMENTED、C-BUTTON 各司其职 |
| A-06 | 按钮样式类 7 种且语义重叠 | `.primary .ghost .pill .link .linkish .btn-danger .btn-secondary .toolbar-link` | C-BUTTON 六个变体 |
| A-07 | 被使用但没有定义的样式类 | `badge-warn`（`StatusBadge.tsx`、`ReconcilePage.tsx`；CSS 只定义了 `-ok/-info/-muted`，因此「部分结清」「进行中」徽标无底色）、`check`（`PayrollPage.tsx`）、`dash-top` `dash-bottom` `entry-card` `recon-history` `recon-sheet` | C-BADGE 五种 tone；页面改用组件后不再手写类名 |
| A-08 | 宽度工具类只在特定父级下生效 | `.w-80/.w-120` 仅定义在 `.entry-head` 之下，`PayrollPage`、`AllocationPanel` 中使用时无效 | 宽度档位 UI-SIZE-050～055 由 C-FIELD 统一施加 |
| A-09 | 内联样式 | `ProfilePage` 13 处、`PeriodsPage` 4 处、`DashboardPage` 2 处、`BankPage` / `HomePage` / `PayrollPage` / `Combobox` 各 1 处 | UI-CMP-001 |
| A-10 | 错误 / 成功消息位置每页不同 | AR / AP 在收款卡片底部；凭证在录入卡片底部；对账在页面最底部；报表在页签下方 | UI-LAYOUT-050、UI-FB-001/002 |
| A-11 | 确认用 `window.confirm` | 12 处（科目、往来单位、工资、期间、对账、核销） | C-CONFIRM、07 §5 |
| A-12 | 界面文字写死中文，英文界面下混杂中文 | 非注释含中文的代码行数：`GlobalSearch` 14、`MembersPage` 13、`SetupPage` 12、`AdminPage` 10、`LedgerPage` 10、`ArPage` 9、`ApPage` 9、`BankPage` 8、`LoginPage` 6、`PeriodsPage` 6，另有 `PartiesPage` 3、`ChartAccountPage` 3、`ReportsPage` 2、`DashboardPage` 2、`ProfilePage` 2、`LineGrid` 2、`AppShell` 2、`App` 1、`HomePage` 1、`CompanyPage` 1、`ReconcilePage` 1、`partyLabel.ts` 1（其中部分是 `e.message` 的兜底文案） | UI-FONT-025、UI-PAGE-002、TASK-080 |
| A-13 | 金额显示未统一格式化 | AR / AP 发票列表的 `total / amount_paid / balance`、凭证页试算表、银行交易直接输出后端字符串（如 `1050.0000`）；同页的收款列表却已格式化 | UI-ACC-001 |
| A-14 | 合计用浮点 | `parseFloat` / `parseAmount`：`LedgerPage` 2 处、`ArPage` 2、`ApPage` 2、`BankPage` 5、`DashboardPage` 5、`ChartAccountPage` 1；凭证平衡判定为 `Math.abs(d - c) < 0.005` | UI-ACC-000 允许的显示层修正（DD-012）、UI-ACC-017 |
| A-15 | 默认币种写死 `'CAD'` | `ArPage`、`ApPage`、`LedgerPage`、`DashboardPage` | UI-ACC-014 |
| A-16 | AR 与 AP 是两份几乎相同的 400 行文件，差异靠手工同步 | `ArPage.tsx` / `ApPage.tsx` | 两页共用 `pages/settle/` 下的同一组面板组件，以配置区分（TASK-041、TASK-042） |
| A-17 | Home 与 Company 两个页面内容高度重复（卡片网格 + 我的 / 全部） | `HomePage.tsx` / `CompanyPage.tsx` | 各自改为 T-LIST；是否合并见待确认项 |
| A-18 | 主数据页「表单在上、列表在下」，编辑时滚回顶部，看不到正在编辑的行 | `PartiesPage`、`ChartAccountPage` | T-MASTER |
| A-19 | 日期用原生 `<input type="date">`，各浏览器外观与键盘行为不同，表格内方向键被其占用 | 多页 | C-DATEPICKER |
| A-20 | 下拉既有原生 `<select>` 又有 Combobox，同类数据（科目）在对账页用原生 `<select>`、在其他页用 Combobox | `ReconcilePage` | C-SELECT / C-COMBOBOX 的使用边界 |
| A-21 | 页签状态不进 URL，刷新后回到第一个 | `ReportsPage`、`PayrollPage` | UI-LAYOUT-043 |
| A-22 | 加载状态是一行文字，高度与内容不同；多处请求失败被 `.catch(() => {})` 吞掉，界面无任何提示 | 多页 | C-LOADING、C-ERROR |
| A-23 | 提交按钮文字随状态变化（「过账中…」） | `LedgerPage`、`ArPage`、`ApPage` | UI-CMP-006 |
| A-24 | 工具条里的「成员」「系统管理」链接与左侧导航重复 | `AppShell.tsx` | UI-LAYOUT-022 |
| A-25 | 品牌标识是写死的「账」字，`title` 兜底为 `'Ledger'` | `AppShell.tsx` | UI-LAYOUT-015 |
| A-26 | 仪表盘文案与数据不符 | `DashboardPage`：「支出」卡片标注「近 30 天」，实际是当前财年数据；问候语 `dash.afternoon` 恒为「下午好」；`dash.actions.showAll` 是没有任何行为的 `<span>` | P-DASHBOARD |
| A-27 | 成功提示模板字符串缺 `$` | `MembersPage`：`{t('mem.role')}` 被原样显示为花括号文本 | P-MEMBERS |
| A-28 | 登录页邮箱初值是开发残留 | `LoginPage`：初值写死为一个示例邮箱 | P-LOGIN（DD-060） |
| A-29 | AP 列表误用 AR 的文案 key | `ApPage`：「已付」列用了 `doc.paid`（译文「已收」），「到期」列用了 `ar.due` | P-AP-DOCS（DD-031） |

## 6. 卡顿、闪烁与布局跳动的成因

见 [11-Performance-Requirements.md](11-Performance-Requirements.md) §1（唯一陈述处）。要点：外壳随路由重挂载；账套信息每页重取；操作后整表重载；页面级滚动 + 平滑滚动定位；明细表格每格受控 `<input>`；消息块挤占内容流；按钮文字变化；无骨架。

## 7. 现有界面**没有**的功能（MUST NOT 在界面实现中自行添加）

| 功能 | 现状证据 | 待确认项 |
|---|---|---|
| 单据草稿（发票 / 账单 / 凭证先存后过） | 只有 `post*` 接口，无保存草稿接口；工资单是唯一有草稿的单据 | OQ-01 |
| 查看 / 编辑 / 作废已过账的发票、账单、收付款 | 无详情接口、无作废接口；列表只读 | OQ-02 |
| 凭证列表与冲销界面 | `api.ts` 有 `reverseEntry` 但无调用处；无凭证列表接口 | OQ-03 |
| 打印、导出、附件 | 无 | OQ-04 |
| 审批流 | `Company.RequireApproval` 字段存在，界面无任何审批操作 | OQ-05 |
| 商品与服务、汇率维护页、税码设置页 | 无对应页面；税码只有 `listTaxCodes` | OQ-06 |
| 模块按账套启用 / 停用 | 无 | OQ-07 |
| 报表自定义期间、比较期 | 报表固定取当前财年 | OQ-13 |

## 8. 保留 / 优化 / 合并 / 替换 总表

| 类别 | 对象 |
|---|---|
| **保留（不动）** | 全部 `lib/*`（`api.ts`、`money.ts`、`search.ts`、`i18n.tsx` 机制、`fiscalYear.ts`、`useFiscalYear.ts`、`partyLabel.ts`、`currencies.ts`、`types.ts`）；路由路径；`GlobalSearch` 逻辑；`Highlight`；所有业务流程与请求体 |
| **优化（保留逻辑，改呈现）** | `Combobox`、`ListFilter`、`StatusBadge`、`AllocationPanel`、`AppShell`；全部 18 个页面 |
| **合并** | `ArPage` 与 `ApPage` 的重复实现 → 共用面板组件；各页手写的表单 / 表格 / 按钮 / 消息 → 公共组件；7 种按钮类 → C-BUTTON |
| **替换** | `LineGrid` → C-EDITGRID；`styles.css` → Token + 组件 CSS；原生 `<select>`、`<input type="date|number">`、`window.confirm`、emoji 图标、`.pill` 页签 |
| **删除** | `components/BankReconciliation.tsx`；`styles.css` 中迁移后不再被引用的类；凭证页下方的试算表；对账页的 `recon.locateDiff` 按钮；工具条中重复的链接 |
