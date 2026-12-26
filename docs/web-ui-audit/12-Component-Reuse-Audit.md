# 12 组件复用审计

> **浏览器实测更新（2026-12-25）**：搜索框跳光标与中文输入法问题已重现；切换页面时应用壳保留，重复请求次数已测出（WEB-065）。
> 环境：隔离测试服务器（v0.37，合成数据：300 客户、2,000 张发票、约 5,200 张凭证、600 笔银行交易），Chrome 159，部分在 Edge 159 重复。问题编号与全文见 [17 问题清单](17-Issue-Register.md)；实施顺序以 [18 路线图](18-Implementation-Roadmap.md) 为准，本章中的顺序只反映单一专题。

统计口径同 02 章；每个文件的明细见 02 章第 5 节。

## 1. 结论

1. **领域层复用做得好，控件层没有做完。** AR/AP 四个页面共用一套（`lib/docs.ts`）；日期、下拉、确认、提示已开始迁到 `ui/`；按钮、输入框、表格仍以原生元素为主。
2. **重复代码已带来错误。** 金额解析五套规则、幂等键各写各的，直接产生两个 P0（`WEB-004`、`WEB-002`）。这两处要先统一，视觉统一排在后面。
3. **不需要更多抽象。** 该抽的是小函数和 hook（幂等键、金额解析、表格行操作、URL 筛选、权限、公司上下文），不是页面模板。

## 2. 数字

| 类别 | 原生 | ui 组件 JSX |
|---|--:|--:|
| 按钮 | 287 | Button 5、IconButton 8 |
| 输入框（含 checkbox、date） | 202 | Input 0、MoneyInput 0、Checkbox 8 |
| 其中 `type="date"` | 26 | DatePicker 22 |
| 下拉 | 60 | Select 20、Combobox 6 |
| 表格 | 77 | DataGrid 0 |
| 提示 | `.error` 44、`.ok` 16 | MessageBar 22、toast 15 |

原生元素最多的文件（迁移收益最大）：

| 文件 | button | input | select | table |
|---|--:|--:|--:|--:|
| `components/payroll/EmployeesTab.tsx` | 8 | 30 | 8 | 2 |
| `pages/BankPage.tsx` | 19 | 19 | 2 | 2 |
| `components/payroll/ROETab.tsx` | 14 | 16 | 6 | 1 |
| `components/payroll/RunWizard.tsx` | 18 | 5 | 5 | 4 |
| `pages/TaxPage.tsx` | 13 | 11 | 3 | 5 |
| `components/IntakeLineEditor.tsx` | 15 | 8 | 0 | 3 |
| `pages/ReconcilePage.tsx` | 10 | 9 | 3 | 2 |
| `pages/IntakeReviewPage.tsx` | 15 | 5 | 3 | 1 |
| `components/payroll/T4Tab.tsx` | 16 | 4 | 1 | 2 |
| `components/admin/AISettings.tsx` | 11 | 6 | 1 | 3 |

## 3. 重复与近似重复

| 重复项 | 位置 | 处理 | 问题 |
|---|---|---|---|
| 幂等键 | 8 处生成，两种生命周期 | 合并为 `lib/idempotency.ts` | `WEB-004` |
| 金额解析 | `parseAmount`、`evalAmount`、`isNumber`×2、`toUnits`、`ui/MoneyInput` | 合并为 `lib/calc.ts` 的 `parseMoney` | `WEB-002` |
| Combobox | `components/` 与 `ui/` | 保留 ui 版（v0.42 完成） | `WEB-046` |
| 录入网格的粘贴、填充、Ctrl+Enter | DocForm、ChequeFormPage、JournalEntryPage、BankPage | 抽 hook，保留各自校验 | `WEB-066` |
| 列表筛选与 URL | DocListPage、JournalPage、ReportsPage | 抽 hook | `WEB-080` |
| 搜索框写 URL | DocListPage、JournalPage、ListFilter、ui/SearchBox | 抽 `useUrlText`（v0.42 完成） | `WEB-017` |
| 权限判断 | 18 处 | `lib/roles.ts` | `WEB-023` |
| 当前公司 | 11 个文件调用 `myCompanies` | context | `WEB-065` |
| 金额、日期格式化 | 约 14 个文件 | `lib/money.ts`、`lib/dates.ts` | `WEB-072` |
| 状态徽标 | StatusBadge、ui/Badge、裸 class | 保留 ui 版（v0.42 完成） | `WEB-120` |
| 弹出层关闭逻辑 | 5 处 | `ui/useDismiss` | `WEB-047` |
| 错误解析 | `request`、`saveFile` | 共用 `readError` | `WEB-033` |
| 核销表 | DocPaymentPage（新建时）、AllocationPanel（事后） | 见第 5 节 | — |
| 单据详情版式 | DocDetailPage、ChequeDetailPage、JournalDetailPage | 见第 5 节 | — |
| 忙碌与错误处理 | 54 处 `setBusy(true)`；`run()` 已在 ReconcilePage:130、TaxPage:150 自写 | 抽 `lib/useAction.ts`：`{busy, error, run}`，新代码和被改动的页面使用，不做全站替换 | — |

`useAction` 值得做，因为 `RemittancesTab`、`MembersPage` 就是漏写了 busy（`WEB-013`、`WEB-007`）。

## 4. 目标组件对照表

判定：**用现有** = 已有，推广即可；**合并** = 有多份；**抽取** = 需从页面提出；**不需要** = 说明理由。

### 4.1 基础组件

| 组件 | 现有位置 | 现用量 | 判定与说明 |
|---|---|---|---|
| Button | `ui/Button`、`ui/IconButton` | 5 + 8 | 用现有。旧类 `.primary/.ghost/.danger/.link/.act` 对应到 variant |
| Input | `ui/Input`、`ui/Field` | 0 | 用现有。先用于表单页，录入网格单元格不套 Field |
| Select | `ui/Select` | 20 | 用现有。表格内几十行的下拉可保留原生 select，更轻 |
| Combobox | `ui/Combobox`、`components/Combobox` | 6 + 9 个文件 | 合并到 ui（`WEB-046`） |
| DatePicker | `ui/DatePicker` | 22 | 用现有。替换 26 处原生 date；LineGrid 日期列可后做 |
| Checkbox | `ui/Checkbox` | 8 | 用现有 |
| Dialog | `ui/Dialog` | 3 + confirm | 用现有 |
| Drawer | 无 | 0 | 不需要。目前没有“边看列表边看详情”的流程；详情都有独立 URL，更利于多标签工作 |
| Dropdown | `ui/Menu`、`ui/popover` | 1 + 1 | 用现有；自制菜单只共用关闭逻辑（`WEB-047`） |
| Tabs | `ui/Tabs`；`.pill` 按钮 | 1 | 用现有。PayrollPage、AdminPage、TaxPage、BankPage、ReportsPage 改用它，可顺带得到方向键 |
| Toolbar | `.page-head`、`.list-head` 样式 | 全站 | 不需要组件。它只是 flex 容器，统一 CSS 类即可 |
| DataGrid | `ui/DataGrid` | 0 | 先试点 DocListPage，再决定推广或删除（`WEB-052`） |
| SearchBox | `ui/SearchBox`、`components/ListFilter` | 0 + 2 | 合并（`WEB-017`、`WEB-120`） |
| FilterBar | `ui/FilterBar`、`.report-filters` | 0 | 与 `useUrlFilters` 一起用于三个列表页 |
| Pagination | “加载更多” | 2 页 | 不需要页码组件。`usePagedList` 统一加载更多；会计主要靠筛选定位 |
| Toast | `ui/toast` | 15 | 用现有。`.ok` 横条逐步换成 toast |
| ConfirmationDialog | `ui/confirm` | 39 | 已达标；补 MembersPage、系统科目（`WEB-007`） |
| LoadingIndicator / Skeleton | `ui/Loading`（含 skeleton 变体） | 1 | 用现有。32 处“加载中”文字可按页替换；优先级低 |
| ErrorBoundary | 无 | 0 | 新增（`WEB-045`） |

### 4.2 会计组件

| 组件 | 现有位置 | 现用量 | 判定与说明 |
|---|---|---|---|
| AccountSelector | `ui/selectors/AccountSelector`；业务用 `useChartAccounts` + `postableOptions` + Combobox | 0 | 接入 DocForm、ChequeForm、JournalEntry、Bank。需先支持网格单元格和 `arrowOpens={false}` |
| CustomerSelector / VendorSelector | `ui/selectors/PartySelector` | 0 | 一个 PartySelector 用 `kind` 区分即可，不拆两个。DocForm 的“就地新建客户”要并入 |
| ItemSelector | 无 | — | 不需要。系统没有商品或服务主数据，单据行直接选科目 |
| CurrencySelector | `ui/selectors/CurrencySelector`；业务用 `useCompanyCurrencies` + Select | 0 | 接入或删除。选项只有几个，直接用 Select 也够 |
| TaxCodeSelector | `ui/selectors/TaxCodeSelector` | 0 | 接入 8 个加载税码的文件，同时消除重复请求 |
| ExchangeRateInput | `components/ExchangeRate`（hook + RateField）、`ui/RateInput` | 4 + 0 | 保留 ExchangeRate：带取牌价、本位币换算和校验。删除 `ui/RateInput`，或仅把其输入框外观并入 |
| MoneyInput | `ui/MoneyInput` | 0 | 先统一解析规则（`WEB-002`），再用于 DocPayment、转账、对账等单个金额框；网格单元格不用 |
| AmountDisplay | `fmtUnits(toUnits())` 包装 | 约 10 份 | 不做组件，做函数 `fmtMoney`；对齐由 `.num` 负责 |
| JournalEntryGrid / TransactionLineGrid | `components/LineGrid` | 4 | 用现有。同一网格、不同列定义；抽 `useLineRows`（`WEB-066`） |
| PaymentAllocationGrid | DocPaymentPage、AllocationPanel 各一 | 2 | 暂不合并，见第 5 节 |
| TransactionSummary | `components/DocTax`、`.doc-tax` 标记 | 2 + 2 | 只读版可从 DocDetailPage:189-195 与 ChequeDetailPage:109-118 抽 `DocTotals`（约 20 行），小而值得 |
| DocumentHeader / DocumentFooter | `.entry-head`、`.entry-actions` | 4 页 | 不需要组件。字段各不相同，统一 CSS 与按钮顺序即可 |
| TransactionStatus | `components/StatusBadge`、`ui/Badge` | 2 + 0 | 合并（`WEB-120`） |
| JournalEntryPreview | `components/DocEntries` | 2 | 用现有，展示已过账分录。过账前预览需后端接口，属新功能，不在本次范围 |

### 4.3 页面模板

| 模板 | 现状 | 判定与说明 |
|---|---|---|
| ListPage | DocListPage、JournalPage 相近；其余列表各异 | 不做组件。用 `useUrlFilters` + `usePagedList` + DataGrid（试点通过后） |
| DetailPage | 三个详情页同版式、共用 CSS 类 | 抽薄壳 `components/DetailSheet`（返回链接、操作区、标题、facts、加载与错误），约 40 行；正文仍各写 |
| TransactionEntryPage | DocForm 已覆盖 AR/AP 四种单据 | 不再上抽。支票、日记账规则不同，共用 hook 即可 |
| MasterDataForm | PartiesPage、ChartAccountPage、BankPage 账户、EmployeesTab | 不抽。字段和规则差别大；统一用 Field、按钮顺序、提示位置（PartiesPage:224-227 的提示在页面底部，应移到表单旁） |
| PaymentPage | DocPaymentPage 已同时服务收款与付款 | 已达标 |
| ReconciliationPage | 只有一个 | 不需要模板 |
| ReportPage | ReportsPage 已用一个框架承载四种报表，AgingReport 单独 | 基本达标。TaxPage 预览与 NumberCheckPage 可改用 ReportActions 获得导出 |
| SettingsPage | Profile、Numbering、AI、Members | 不抽。统一版式和保存提示即可 |

## 5. 不值得抽取或合并

| 项目 | 理由 |
|---|---|
| StatementTable 并入 DataGrid | 报表是可折叠的树，列由比较设置动态生成，打印与导出共用同一结构；DataGrid 是平面行 |
| LineGrid 并入 DataGrid | 一个是多行录入、粘贴和填充，一个是浏览与选择；合并会拖累两边 |
| DocPaymentPage 与 AllocationPanel 的核销表 | 语义不同：前者的金额决定收付款总额并可反推客户，后者受已有未核销额限制。可共用纯函数（按到期日分配 `fill`），表格各留一份 |
| GlobalSearch 并入 Menu 或 Combobox | 命令面板，多类型分组、异步、计分；仅此一处 |
| AR、AP 再拆成两套页面 | 当前归一有效，差异由 `useDocText` 处理 |
| RunWizard 立即拆分 | 薪资流程步骤强相关，子表已拆出；等有功能改动时再做 |
| 引入 query 库、表单库、UI 库 | 现有规模下，一个 context 加请求合并就能解决已发现的问题 |

## 6. 巨型文件

| 文件 | 行数 | 处理 |
|---|--:|---|
| `lib/i18n.tsx` | 2,680 | 按模块拆词条（`WEB-089`） |
| `lib/api.ts` | 1,783 | 拆错误、传输、各模块（`WEB-089`） |
| `styles.css` | 1,423 | 随页面迁移逐段删除，不单独重写 |
| `lib/types.ts` | 1,058 | 随 api 拆分；只有类型，优先级低 |
| `pages/BankPage.tsx` | 1,003 | 拆五块（`WEB-088`） |
| `components/payroll/RunWizard.tsx` | 763 | 暂不动 |
| `pages/JournalEntryPage.tsx` | 643 | 接入 `WEB-066` 的 hook 后自然变小 |
| `App.tsx` | 572 | layout route（`WEB-124`） |

## 7. 建议顺序

1. `WEB-014`、`WEB-004`、`WEB-002`、`WEB-007`：安全与正确性，约 3.6 人日。
2. `WEB-048`（在 `WEB-002` 之前或同时）、`WEB-013`、`WEB-017`、`WEB-033`、`WEB-098`、`WEB-045`。
3. `WEB-124` + `WEB-065` + `WEB-023`：同一处改动（布局路由、公司 context、权限）。
4. `WEB-046` → `WEB-066` → `WEB-088`：录入表。
5. `WEB-080`、`WEB-072`、`WEB-047`、`WEB-120`、`WEB-089`、`WEB-102`、`WEB-121`、`WEB-042`。
6. `WEB-052`：按模块迁移控件，贯穿其后各阶段。

## 8. 全部问题

| 编号 | 优先级 | 问题 | 工作量 | 阶段 |
|---|---|---|---|---|
| WEB-002 | P0 | 银行批量 / 分拆录入静默丢行、误读金额：过账结果可以与屏幕合计不一致 | 2 人日 | 0 |
| WEB-004 | P0 | 银行交易、拆分、转账 / 信用卡还款每次点击都换新的幂等键：响应丢失后重试会在总账重复入账 | 1 人日 | 0 |
| WEB-007 | P1 | 成员改角色立即生效，且能把唯一的所有者降级 | 1 人日 | 0 |
| WEB-013 | P1 | 核销接口不是幂等的：响应丢失后再点一次会把同一笔核销再加一遍 | 1.5 人日 | 0 |
| WEB-014 | P1 | 开发服务器的 API 代理写死指向生产机：本地 `npm run dev` 的每次操作都写入正式账套 | 0.1 人日 | 0 |
| WEB-017 | P1 | 搜索框直接绑定 URL 参数，输入可能跳光标、打断中文输入法 | 0.5 人日 | 2 |
| WEB-023 | P1 | 约十个页面不按角色显示操作：只读成员和会计能看到完整的录入、结账、申报、成员管理按钮，点了才被拒 | 1.5 人日 | 3 |
| WEB-033 | P1 | 请求没有超时，也不认断网：等待可无限长，错误直接显示浏览器英文原文，且不告诉用户结果未知 | 1 人日 | 9 |
| WEB-042 | P2 | 密度设置没有入口，开了也只影响少数控件 | 1 人日 | 1 |
| WEB-045 | P2 | 没有 ErrorBoundary，任一组件渲染出错整页不可用 | 0.5 人日 | 2 |
| WEB-046 | P2 | 两个 Combobox 并存，同一张表单上行为不同 | 1.5 人日 | 2 |
| WEB-047 | P2 | 弹出菜单各写一套：4 个自制，旁边已有 ui/Menu 与 usePopover | 1 人日 | 2 |
| WEB-048 | P2 | 前端没有自动化测试和 lint | 1 人日 | 2 |
| WEB-052 | P2 | 11 个 ui 组件没有被业务页使用，三处重复实现 | 10 人日 | 2 |
| WEB-065 | P2 | 公司资料每页重复请求 2 到 4 次；读取失败时写操作按钮无声消失 | 2 人日 | 3 |
| WEB-066 | P2 | 四个录入表各写一套粘贴、下拉填充、校验和快捷键 | 3 人日 | 4 |
| WEB-072 | P2 | 金额与日期小函数在页面里反复定义，仪表盘用浮点 | 1 人日 | 5 |
| WEB-080 | P2 | 列表页的筛选、URL 参数、分页逻辑重复 | 1.5 人日 | 6 |
| WEB-088 | P2 | BankPage 单文件 1,003 行、36 个 useState | 2 人日 | 7 |
| WEB-089 | P2 | api.ts 与 i18n.tsx 单文件过大 | 1.5 人日 | 7 |
| WEB-098 | P2 | 24 处 .catch(() => {}) 吞掉加载错误，选择器变空且没有说明 | 1 人日 | 9 |
| WEB-102 | P2 | 静态资源不压缩、无缓存策略；发版后旧资源地址返回 index.html（200） | 0.5 人日 | 9 |
| WEB-120 | P3 | 状态徽标与列表筛选框新旧两份 | 0.5 人日 | 2 |
| WEB-121 | P3 | 死代码与多余导出 | 0.3 人日 | 2 |
| WEB-124 | P3 | App.tsx 每条路由重复包一层 CompanyRoute | 0.5 人日 | 3 |

## 9. 验证状态

- 已测：搜索框与输入法（WEB-017）、应用壳是否保留、重复请求次数。
- 未测：薪资各标签、AISettings、智能录入的子组件只做了统计和局部阅读，可能还有未列出的重复。
- 组件迁移的视觉差异没有截图对比，由阶段 7 的逐页验收覆盖。
