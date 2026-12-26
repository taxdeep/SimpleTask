# 18 实施路线图

> 状态：**待负责人批准**。批准前不改任何源码。
> 工作量为人日估计，由一名熟悉本仓库的开发者完成，含测试，不含评审与部署。问题全文见 [17 问题清单](17-Issue-Register.md)，规格见 [15](15-Web-Design-System.md)、[16](16-Component-Architecture.md) 章，用例见 [19](19-Testing-and-Acceptance-Criteria.md) 章。

## 1. 建议

1. **先做阶段 0（约 11.5 人日）**，再考虑其他。它修的是错账、重复入账和错误数字，与外观无关。
2. **把阶段 9、10 提到设计阶段之前。** 需求原定顺序从设计 token 开始；审计发现可靠性问题比外观问题严重，而且这两个阶段不依赖设计阶段。
3. 全部完成约 143 人日。阶段 0、9、10 做完时，全部 P0 和 34 条 P1 中的 20 条已经解决，可以在那里停下来再评估。
4. 每个阶段单独发布一个小版本，沿用现有的备份、部署、校验流程。

## 2. 阶段总览

| 阶段 | 内容 | 问题数 | 工作量 | 依赖 | 建议次序 |
|---|---|--:|--:|---|--:|
| [0](#p0) | 止血 | 16 | 11.5 人日 | 无 | 1 |
| [1](#p1) | Design Tokens | 10 | 4.8 人日 | 阶段 0 | 4 |
| [2](#p2) | 基础组件 | 16 | 21.6 人日 | 阶段 1 | 5 |
| [3](#p3) | 导航与应用壳 | 19 | 19 人日 | 阶段 2 | 6 |
| [4](#p4) | 共用数据表格 | 10 | 18.8 人日 | 阶段 2、3 | 7 |
| [5](#p5) | 会计组件 | 12 | 11.6 人日 | 阶段 0、4；★ 项须单独批准 | 8 |
| [6](#p6) | 页面模板 | 8 | 9.5 人日 | 阶段 3、4 | 9 |
| [7](#p7) | 模块迁移 | 10 | 15.8 人日 | 阶段 1–6 | 10 |
| [8](#p8) | 响应式 | 3 | 2.7 人日 | 阶段 3、4 | 11 |
| [9](#p9) | 网络与状态 | 12 | 8.5 人日 | 阶段 0 | 2 |
| [10](#p10) | 多人使用 | 10 | 8.3 人日 | 阶段 0；WEB-023 见阶段 3 | 3 |
| [11](#p11) | 性能与无障碍 | 5 | 6.1 人日 | 阶段 3、4、9 | 12 |
| [12](#p12) | 回归与最终验收 | 0 | 5 人日 | 全部 | 13 |

“建议次序”与阶段编号不同：0 → 9 → 10 → 1 → 2 → 3 → 4 → 5 → 6 → 7 → 8 → 11 → 12。

**跨阶段依赖的处理**：个别问题提到了后面阶段的问题，按以下约定不会互相阻塞。

| 情况 | 处理 |
|---|---|
| WEB-004、WEB-005 提到 WEB-033 的“结果未知”文字 | 阶段 0 先用固定文字“可能已经入账，请先核对列表”，阶段 9 换成统一分类 |
| WEB-039 提到嵌套路由 | 阶段 10 先给两条路由加 `key`，阶段 3 改造时保留 |
| WEB-023 属于阶段 3，但是多人问题 | 需要 WEB-065 的账套上下文；若要提前，可先只加 `can()` 与隐藏按钮 |
| WEB-098 提到账套上下文 | 阶段 9 先显示错误与重试，不依赖上下文 |
| WEB-020 与 WEB-111 | 同一处 CSS，做 WEB-020 时一并设 `scroll-padding` |

## 3. 各阶段

<a id="p0"></a>

### 阶段 0 · 止血

> **已完成（v0.38）。** 16 条全部修复，没有改表结构，没有新增依赖。验证结果见 [19 章](19-Testing-and-Acceptance-Criteria.md)。

**目标**：先消除会造成错账、重复入账、显示错误数字的问题。不改外观。

| 问题 | 优先级 | 内容 | 工作量 |
|---|---|---|--:|
| [WEB-001](17-Issue-Register.md#web-001) | P0 | 银行录入表格的“✕”删行按钮会提交表单并直接过账 | 0.5 人日 |
| [WEB-002](17-Issue-Register.md#web-002) | P0 | 银行批量 / 分拆录入静默丢行、误读金额：过账结果可以与屏幕合计不一致 | 2 人日 |
| [WEB-003](17-Issue-Register.md#web-003) | P0 | 新建银行账户：期初余额带千分位时静默按 0 入账 | 0.3 人日 |
| [WEB-004](17-Issue-Register.md#web-004) | P0 | 银行交易、拆分、转账 / 信用卡还款每次点击都换新的幂等键：响应丢失后重试会在总账重复入账 | 1 人日 |
| [WEB-005](17-Issue-Register.md#web-005) | P0 | 发票、账单、收付款、贷项用同一个键重试时，后端不返回原单据，而是报“号码已用 / 内容不同”，把用户引向重新录入 | 1.5 人日 |
| [WEB-006](17-Issue-Register.md#web-006) | P0 | 两人同时核销同一笔收款 / 付款 / 贷项时，付款端的未分配额按旧数据判断，可以超额分配 | 0.5 人日 |
| [WEB-007](17-Issue-Register.md#web-007) | P1 | 成员改角色立即生效，且能把唯一的所有者降级 | 1 人日 |
| [WEB-008](17-Issue-Register.md#web-008) | P1 | 切换银行账户时保留的草稿会过到新选中的账户 | 0.5 人日 |
| [WEB-009](17-Issue-Register.md#web-009) | P1 | 供应商税额调整输入框会被改写，调整值难以输入且可能丢失 | 0.5 人日 |
| [WEB-010](17-Issue-Register.md#web-010) | P1 | 报表加载失败或日期无效时，新期间标题下显示旧期间的数字，并可打印和导出 | 0.5 人日 |
| [WEB-011](17-Issue-Register.md#web-011) | P1 | 单价超过 4 位小数时，表单金额与过账金额不同 | 0.5 人日 |
| [WEB-012](17-Issue-Register.md#web-012) | P1 | 首页数字口径与报表不一致，加载中或失败时显示 0.00 | 0.5 人日 |
| [WEB-013](17-Issue-Register.md#web-013) | P1 | 核销接口不是幂等的：响应丢失后再点一次会把同一笔核销再加一遍 | 1.5 人日 |
| [WEB-014](17-Issue-Register.md#web-014) | P1 | 开发服务器的 API 代理写死指向生产机：本地 `npm run dev` 的每次操作都写入正式账套 | 0.1 人日 |
| [WEB-015](17-Issue-Register.md#web-015) | P1 | 对账页切换账户没有防止旧响应覆盖：可能在 B 账户标题下显示并完成 A 的对账 | 0.5 人日 |
| [WEB-016](17-Issue-Register.md#web-016) | P1 | 账套设置里财年起始日的中文标签写成“年结日”，容易选错且记账后不能改 | 0.1 人日 |

**建议分四次提交**，每次可单独上线：

1. 银行录入：WEB-004、WEB-002、WEB-001、WEB-008、WEB-003。都在 `BankPage.tsx`、`BankTransferPage.tsx`、`LineGrid.tsx`、`bank/http.go`。
2. 单据与核销后端：WEB-005、WEB-006、WEB-013。先写能重现的 Go 测试，再改。
3. 显示错误的数字：WEB-009、WEB-010、WEB-011、WEB-012、WEB-015、WEB-016。
4. 其他：WEB-014、WEB-007。

**上线前先查现有数据**：19 章 §6 的只读 SQL，找出已经存在的重复入账和超额核销。这一步不修改数据；查到后由负责人决定如何更正。

**涉及文件**（48 个现有文件；行号见各问题）：

- `core/gl/service/`：`poster.go`
- `core/http/`：`admin.go`
- `modules/accounting/ap/`：`ap.go`、`credits.go`、`http.go`、`lines.go`
- `modules/accounting/ar/`：`credits.go`、`http.go`、`lines.go`、`poster.go`
- `modules/accounting/bank/`：`cheque.go`、`http.go`、`moves.go`、`numbers.go`
- `modules/accounting/fx/`：`revalue.go`
- `modules/accounting/settle/`：`http.go`、`settle.go`
- `modules/intake/`：`bill.go`
- `web/src/`：`App.tsx`
- `web/src/components/`：`AllocationPanel.tsx`、`DocForm.tsx`、`DocTax.tsx`、`LineGrid.tsx`
- `web/src/components/payroll/`：`RemittancesTab.tsx`
- `web/src/lib/`：`api.ts`、`calc.ts`、`i18n.tsx`、`money.ts`
- `web/src/pages/`：`AdminPage.tsx`、`BankPage.tsx`、`BankTransferPage.tsx`、`ChartAccountPage.tsx`、`ChequeDetailPage.tsx`、`ChequeFormPage.tsx`、`DashboardPage.tsx`、`DocDetailPage.tsx`、`DocListPage.tsx`、`DocPaymentPage.tsx`、`IntakePage.tsx`、`IntakeReviewPage.tsx`、`MembersPage.tsx`、`PartiesPage.tsx`、`ProfilePage.tsx`、`ReconcilePage.tsx`、`ReportsPage.tsx`、`RevaluationPage.tsx`
- `web/src/ui/`：`MoneyInput.tsx`
- `web/`：`vite.config.ts`

**新增文件**：`web/src/lib/idempotency.ts`、`web/src/lib/calc.ts` 中的 `parseMoney`、对应的 `node --test` 测试文件

- **范围**：银行录入与转账的防重和校验；单据重试返回原单据；付款端并发锁；核销预期值；期初余额解析；唯一所有者保护；报表期间与数据绑定；首页银行余额；财年标签；开发代理。
- **不包含**：任何样式统一；折扣行、外币尾差、小数位规则（阶段 5，须单独批准）。
- **依赖**：无
- **工作量**：11.5 人日
- **风险**：WEB-005、WEB-006 在过账路径上，改错会影响所有单据。用测试覆盖：同键同内容、同键不同内容、并行同键、并行核销。WEB-012 改变首页数字含义，与 OQ-14 的已有决定不同。
- **测试**：Go：上述并发与重试用例；前端：`parseMoney` 样例；浏览器：19 章 §3 的 F-01 至 F-06、F-11、F-12、M-01、M-06 通过。
- **验收**：六个 P0 的验收标准全部满足；故障注入下没有任何重复入账；现有 Go 测试全部通过。
- **回滚**：每次提交可单独 `git revert` 并重新部署；没有表结构改动。WEB-005 回退后恢复旧提示，不影响已入账数据。

<a id="p1"></a>

### 阶段 1 · Design Tokens

> **已完成（v0.41）。** 10 条中 8 条全部修复；WEB-041 的逐页替换留给阶段 7，WEB-042 的密度开关等阶段 2。阶段 2 的 WEB-018 随层级变更一并修复。只改样式和前端，没有改表结构，没有新增依赖。验证结果见 [19 章](19-Testing-and-Acceptance-Criteria.md) 第 8 节。

**目标**：让新旧样式取同一套值，修正对比度，不改布局。

| 问题 | 优先级 | 内容 | 工作量 |
|---|---|---|--:|
| [WEB-041](17-Issue-Register.md#web-041) | P2 | 两套样式并存：旧 styles.css 完全不用设计 token | 0.5 人日 |
| [WEB-042](17-Issue-Register.md#web-042) | P2 | 密度设置没有入口，开了也只影响少数控件 | 1 人日 |
| [WEB-043](17-Issue-Register.md#web-043) | P2 | 多组文字对比度低于 4.5:1 | 0.5 人日 |
| [WEB-044](17-Issue-Register.md#web-044) | P2 | 输入框和复选框边框对比度只有 1.26–1.48 | 0.5 人日 |
| [WEB-114](17-Issue-Register.md#web-114) | P3 | 旧 label 元素样式泄漏到 ui 复选框，靠逐页补丁修正 | 0.5 人日 |
| [WEB-115](17-Issue-Register.md#web-115) | P3 | 破坏性动作的颜色不统一，悬停时红色消失 | 0.3 人日 |
| [WEB-116](17-Issue-Register.md#web-116) | P3 | 表头和字段标签 11px，图标多为 14px | 0.5 人日 |
| [WEB-117](17-Issue-Register.md#web-117) | P3 | 样式文件中的错误与未启用代码 | 0.3 人日 |
| [WEB-118](17-Issue-Register.md#web-118) | P3 | 账套设置等页面用内联样式写死尺寸和颜色 | 0.5 人日 |
| [WEB-119](17-Issue-Register.md#web-119) | P3 | 没有遵守“减少动态效果”设置 | 0.3 人日 |

**涉及文件**（24 个现有文件；行号见各问题）：

- `web/src/components/`：`AppShell.tsx`、`CompanySwitcher.tsx`、`CreateMenu.tsx`、`ListFilter.tsx`
- `web/src/components/payroll/`：`EmployeesTab.tsx`
- `web/src/lib/`：`createIntent.ts`、`i18n.tsx`、`reportCatalog.ts`
- `web/src/`：`main.tsx`、`styles.css`
- `web/src/pages/`：`BankPage.tsx`、`ChartAccountPage.tsx`、`HomePage.tsx`、`PartiesPage.tsx`、`PeriodsPage.tsx`、`ProfilePage.tsx`、`UiShowcasePage.tsx`
- `web/src/styles/`：`base.css`、`tokens.css`、`ui-checkbox.css`、`ui-datagrid.css`、`ui-loading.css`、`ui-showcase.css`
- `web/src/ui/`：`density.ts`

- **范围**：`tokens.css` 的六项变更；`styles.css` 顶部变量改为别名；标签样式泄漏；危险色；减少动态效果；密度开关的前置条件。
- **不包含**：逐页改写旧样式（阶段 7）；密度开关在阶段 2 控件高度统一后才放出。
- **依赖**：阶段 0
- **工作量**：4.8 人日
- **风险**：全站颜色轻微变化；支票、T4 票面不得变化。
- **测试**：32 个页面改动前后截图逐张比对；支票与 T4 打印预览比对；对比度脚本。
- **验收**：`styles.css` 的 `:root` 没有十六进制颜色；文字对比度全部 ≥ 4.5（禁用除外），控件边框 ≥ 3；票面像素不变。
- **回滚**：只涉及 CSS，回退一个提交即可。

<a id="p2"></a>

### 阶段 2 · 基础组件

> **已完成（v0.42）。** 16 条中 14 条全部修复（WEB-018 已在 v0.41 先行上线）。没有改表结构，没有改后端逻辑，没有新增依赖。验证结果见 [19 章](19-Testing-and-Acceptance-Criteria.md) 第 5、8 节。留下的部分：
>
> - ESLint（WEB-048）：需要新增开发依赖，等单独批准。
> - 其余 ui 组件的逐页采用（WEB-052）：随阶段 4 至 7。
> - 录入表格里的原生日期格，以及窄屏下银行批量表格的说明列：阶段 4。
> - 密度开关（WEB-042）：控件高度已统一，可以做，尚未排期。
>
> 客户与供应商页面的重做（[P-AR-CUSTOMER](../ui-design/pages/P-AR-CUSTOMER.md)、[P-AP-VENDOR](../ui-design/pages/P-AP-VENDOR.md)）不在本路线图各阶段内，已作为 v0.43 单独完成，与设计的差别见 [P-AR-CUSTOMER §20](../ui-design/pages/P-AR-CUSTOMER.md)。同一版本修正了所有选项卡文字偏低的问题，并给录入表格的文字格补上读屏名称。

**目标**：每个概念只剩一个组件，并补上错误边界和前端测试。

| 问题 | 优先级 | 内容 | 工作量 |
|---|---|---|--:|
| [WEB-017](17-Issue-Register.md#web-017) | P1 | 搜索框直接绑定 URL 参数，输入可能跳光标、打断中文输入法 | 0.5 人日 |
| [WEB-018](17-Issue-Register.md#web-018) | P1 | 打印对话框里的下拉列表画在对话框后面 | 0.5 人日 |
| [WEB-019](17-Issue-Register.md#web-019) | P1 | 工资申报与记录的删除类动作没有确认 | 1 人日 |
| [WEB-045](17-Issue-Register.md#web-045) | P2 | 没有 ErrorBoundary，任一组件渲染出错整页不可用 | 0.5 人日 |
| [WEB-046](17-Issue-Register.md#web-046) | P2 | 两个 Combobox 并存，同一张表单上行为不同 | 1.5 人日 |
| [WEB-047](17-Issue-Register.md#web-047) | P2 | 弹出菜单各写一套：4 个自制，旁边已有 ui/Menu 与 usePopover | 1 人日 |
| [WEB-048](17-Issue-Register.md#web-048) | P2 | 前端没有自动化测试和 lint | 1 人日 |
| [WEB-049](17-Issue-Register.md#web-049) | P2 | 确认框正文最多显示三行，超出部分直接截断 | 0.3 人日 |
| [WEB-050](17-Issue-Register.md#web-050) | P2 | 同一行、同类控件的高度与外观不一致 | 2 人日 |
| [WEB-051](17-Issue-Register.md#web-051) | P2 | 成功、错误、加载、空状态各有两种以上表现 | 1.5 人日 |
| [WEB-052](17-Issue-Register.md#web-052) | P2 | 11 个 ui 组件没有被业务页使用，三处重复实现 | 10 人日 |
| [WEB-053](17-Issue-Register.md#web-053) | P2 | 作废单据、合并商户的对话框打开时焦点没有进入 | 0.3 人日 |
| [WEB-120](17-Issue-Register.md#web-120) | P3 | 状态徽标与列表筛选框新旧两份 | 0.5 人日 |
| [WEB-121](17-Issue-Register.md#web-121) | P3 | 死代码与多余导出 | 0.3 人日 |
| [WEB-122](17-Issue-Register.md#web-122) | P3 | DatePicker 的 ARIA 用法不完整 | 0.5 人日 |
| [WEB-123](17-Issue-Register.md#web-123) | P3 | 少数按钮小于 24×24 像素 | 0.3 人日 |

WEB-052（10 人日）是随阶段 4 至 7 逐页采用的累计工作量，不是本阶段一次完成；本阶段只做决定与示范页。WEB-017 与 WEB-018 改动小、影响每天使用，可以提前到阶段 0 之后单独上线。

**涉及文件**（42 个现有文件；行号见各问题）：

- `web/`：`package.json`
- `web/src/`：`App.tsx`、`main.tsx`、`styles.css`
- `web/src/components/`：`ChequeTag.tsx`、`Combobox.tsx`、`CompanySwitcher.tsx`、`CompareMenu.tsx`、`CreateMenu.tsx`、`DocForm.tsx`、`GlobalSearch.tsx`、`ListFilter.tsx`、`ReportActions.tsx`、`StatusBadge.tsx`
- `web/src/components/payroll/`：`ROETab.tsx`、`RemittancesTab.tsx`、`RunWizard.tsx`、`T4Tab.tsx`
- `web/src/lib/`：`api.ts`、`calc.ts`、`fiscalYear.ts`、`money.ts`
- `web/src/pages/`：`BankPage.tsx`、`ChartAccountPage.tsx`、`DocDetailPage.tsx`、`DocListPage.tsx`、`JournalPage.tsx`、`MembersPage.tsx`、`MerchantsPage.tsx`、`UiShowcasePage.tsx`
- `web/src/styles/`：`tokens.css`、`ui-confirm.css`、`ui-dialog.css`、`ui-loading.css`、`ui-select.css`
- `web/src/ui/`：`Badge.tsx`、`Combobox.tsx`、`DatePicker.tsx`、`Dialog.tsx`、`SearchBox.tsx`、`confirm.tsx`、`viewport.ts`

**新增文件**：`web/src/ui/ErrorBoundary.tsx`、`web/src/ui/useDismiss.ts`、`web/src/lib/useUrlText.ts`、`web/src/lib/useAction.ts`

- **范围**：合并 Combobox；弹层层级与关闭逻辑；对话框焦点；确认框；控件高度统一；消息、加载、空状态；搜索框输入修正；ErrorBoundary；`npm test`。
- **不包含**：一次性替换所有原生控件；DataGrid 推广（阶段 4）。
- **依赖**：阶段 1
- **工作量**：21.6 人日
- **风险**：Combobox 合并影响所有录入表格的键盘行为。
- **测试**：键盘矩阵（19 章 §5）在四个录入页逐项比对；中文输入法；`npm test`。
- **验收**：`components/Combobox.tsx` 删除；所有下拉在对话框内可见可点；中文搜索不出现多余字母。
- **回滚**：Combobox 按页面分次替换，单页可回退；旧文件在最后一页迁完后才删除。

<a id="p3"></a>

### 阶段 3 · 导航与应用壳

**目标**：外壳只加载一次账套信息；页面标题、权限、返回行为一致。

| 问题 | 优先级 | 内容 | 工作量 |
|---|---|---|--:|
| [WEB-020](17-Issue-Register.md#web-020) | P1 | “固定在底部”的过账栏实际不固定；其他录入页根本没有固定 | 1.5 人日 |
| [WEB-021](17-Issue-Register.md#web-021) | P1 | 银行、对账、支票等页面的状态不在网址中，后退 / 刷新 / 收藏会丢失 | 1.5 人日 |
| [WEB-022](17-Issue-Register.md#web-022) | P1 | 关联单据之间缺少链接，追溯需要手工抄号再搜索 | 2.5 人日 |
| [WEB-023](17-Issue-Register.md#web-023) | P1 | 约十个页面不按角色显示操作：只读成员和会计能看到完整的录入、结账、申报、成员管理按钮，点了才被拒 | 1.5 人日 |
| [WEB-054](17-Issue-Register.md#web-054) | P2 | 页头有五种写法，字号 14–26px | 2 人日 |
| [WEB-055](17-Issue-Register.md#web-055) | P2 | 一半以上页面的浏览器标签标题都是 “Citus” | 0.5 人日 |
| [WEB-056](17-Issue-Register.md#web-056) | P2 | 地标结构：main 嵌套、没有跳转链接、当前页未标记 | 0.5 人日 |
| [WEB-057](17-Issue-Register.md#web-057) | P2 | 标题层级不完整 | 0.5 人日 |
| [WEB-058](17-Issue-Register.md#web-058) | P2 | 公司切换菜单和比较菜单的键盘焦点几乎看不见 | 0.3 人日 |
| [WEB-059](17-Issue-Register.md#web-059) | P2 | 后退到列表时丢失滚动位置和已加载的页 | 1 人日 |
| [WEB-060](17-Issue-Register.md#web-060) | P2 | 不存在的网址和无权访问的账套没有任何提示 | 0.5 人日 |
| [WEB-061](17-Issue-Register.md#web-061) | P2 | 全局搜索：聚焦即加载 10 个完整列表；搜不到凭证号、摘要、支票号；结果不能在新标签页打开 | 2 人日 |
| [WEB-062](17-Issue-Register.md#web-062) | P2 | 一些目标是按钮而不是链接，不能新标签页打开、也不能复制网址 | 0.8 人日 |
| [WEB-063](17-Issue-Register.md#web-063) | P2 | 详情页的「返回」丢掉列表筛选 | 0.3 人日 |
| [WEB-064](17-Issue-Register.md#web-064) | P2 | 壳层不显示会计期间状态；表单中只有凭证提示期间已锁 | 0.6 人日 |
| [WEB-065](17-Issue-Register.md#web-065) | P2 | 公司资料每页重复请求 2 到 4 次；读取失败时写操作按钮无声消失 | 2 人日 |
| [WEB-124](17-Issue-Register.md#web-124) | P3 | App.tsx 每条路由重复包一层 CompanyRoute | 0.5 人日 |
| [WEB-125](17-Issue-Register.md#web-125) | P3 | 侧栏在支票子页面不显示当前位置，规则靠白名单维护 | 0.2 人日 |
| [WEB-126](17-Issue-Register.md#web-126) | P3 | 切换账套总是回到仪表盘 | 0.3 人日 |

WEB-023 会改变 OQ-15 的已有决定（只读角色不隐藏按钮），须负责人确认。WEB-022 分两步：先做不需要后端的链接。

**涉及文件**（54 个现有文件；行号见各问题）：

- `core/http/`：`guard.go`
- `modules/accounting/bizdoc/`：`void.go`
- `modules/accounting/settle/`：`fx.go`
- `web/src/`：`App.tsx`、`main.tsx`、`styles.css`
- `web/src/components/`：`AgingReport.tsx`、`AppShell.tsx`、`CompanySwitcher.tsx`、`CreateMenu.tsx`、`DocEntries.tsx`、`DocForm.tsx`、`GlobalSearch.tsx`、`StatementTable.tsx`
- `web/src/components/payroll/`：`ROETab.tsx`、`RunWizard.tsx`
- `web/src/lib/`：`accounts.ts`、`api.ts`、`currencies.ts`、`docs.ts`、`pageTitle.ts`、`useCompany.ts`、`useFiscalYear.ts`
- `web/src/pages/`：`AIPage.tsx`、`BankPage.tsx`、`BankTransferPage.tsx`、`ChartAccountPage.tsx`、`ChequeDetailPage.tsx`、`ChequeFormPage.tsx`、`ChequesPage.tsx`、`DashboardPage.tsx`、`DocDetailPage.tsx`、`DocListPage.tsx`、`DocPaymentPage.tsx`、`IntakeBillPage.tsx`、`IntakePage.tsx`、`IntakeReviewPage.tsx`、`JournalDetailPage.tsx`、`JournalEntryPage.tsx`、`JournalPage.tsx`、`MembersPage.tsx`、`MerchantsPage.tsx`、`NumberingPage.tsx`、`PartiesPage.tsx`、`PayrollPage.tsx`、`PeriodsPage.tsx`、`ProfilePage.tsx`、`RatesPage.tsx`、`ReconcilePage.tsx`、`ReportsHome.tsx`、`ReportsPage.tsx`、`RevaluationPage.tsx`、`TaxPage.tsx`
- `web/src/styles/`：`ui-datagrid.css`

**新增文件**：`web/src/lib/companyContext.tsx`、`web/src/lib/roles.ts`、`web/src/components/PageHead.tsx`、`NotFound` 页面

- **范围**：嵌套路由与 CompanyContext；`can()` 权限函数；PageHead；粘性表头与底栏；网址状态；单据互链；全局搜索；404 页面。
- **不包含**：侧栏折叠（阶段 8）；改变任何现有网址。
- **依赖**：阶段 2
- **工作量**：19 人日
- **风险**：路由改造可能丢失用于区分应收、应付的 `key`，导致切换时状态串页。
- **测试**：46 条路由逐一打开；AR↔AP、客户↔供应商、账套 A↔B 切换后表单为空；三种角色各走一遍（用例 M-07）；后退恢复滚动与筛选。
- **验收**：同账套内切换页面，账套列表请求 0 次；每页有唯一的 h1 与标题；只读角色看不到任何写操作；底栏与表头在长页面中可见。
- **回滚**：路由改造单独一个提交；网址不变，回退后书签仍有效。

<a id="p4"></a>

### 阶段 4 · 共用数据表格

**目标**：列表与录入表各用一个可靠的公共实现。

| 问题 | 优先级 | 内容 | 工作量 |
|---|---|---|--:|
| [WEB-024](17-Issue-Register.md#web-024) | P1 | 明细表格是键盘陷阱：Tab 出不去（WCAG 2.1.2） | 0.5 人日 |
| [WEB-025](17-Issue-Register.md#web-025) | P1 | 从 Excel 粘贴：四个表单行为各不相同，未识别的内容没有提示 | 2 人日 |
| [WEB-026](17-Issue-Register.md#web-026) | P1 | 银行登记簿一次读出并渲染全部历史，没有日期、搜索、导出 | 2.5 人日 |
| [WEB-066](17-Issue-Register.md#web-066) | P2 | 四个录入表各写一套粘贴、下拉填充、校验和快捷键 | 3 人日 |
| [WEB-067](17-Issue-Register.md#web-067) | P2 | 带边框的行内按钮把列表行高从 26–29px 撑到 38px | 1 人日 |
| [WEB-068](17-Issue-Register.md#web-068) | P2 | 若干列表在后端截断而界面不说明 | 1 人日 |
| [WEB-069](17-Issue-Register.md#web-069) | P2 | 有一个完整的 DataGrid 没有使用，生产中是约 75 处手写表格 | 4 人日 |
| [WEB-070](17-Issue-Register.md#web-070) | P2 | 列表的排序与翻页方式不统一：凭证无排序，且用偏移翻页 | 2.5 人日 |
| [WEB-071](17-Issue-Register.md#web-071) | P2 | LineGrid 缺少错误标记、撤销和键盘填充；行内没有放弃修改 | 2 人日 |
| [WEB-127](17-Issue-Register.md#web-127) | P3 | 列宽固定，部分表格截断文字且没有提示全文 | 0.3 人日 |

先做 WEB-024、WEB-071、WEB-025（同一文件），再做 WEB-070、WEB-026，最后 WEB-069 试点。试点不通过就删除 DataGrid。

**涉及文件**（23 个现有文件；行号见各问题）：

- `core/gl/store/`：`journal.go`
- `modules/accounting/bank/`：`manage.go`、`moves.go`
- `modules/accounting/bizdoc/`：`list.go`
- `modules/accounting/fx/`：`http.go`、`revalue.go`
- `modules/intake/`：`service.go`
- `web/src/components/`：`DocForm.tsx`、`LineGrid.tsx`
- `web/src/pages/`：`BankPage.tsx`、`BankTransferPage.tsx`、`ChequeFormPage.tsx`、`ChequesPage.tsx`、`DocListPage.tsx`、`DocPaymentPage.tsx`、`IntakePage.tsx`、`JournalEntryPage.tsx`、`JournalPage.tsx`、`RatesPage.tsx`、`ReconcilePage.tsx`、`RevaluationPage.tsx`
- `web/src/`：`styles.css`
- `web/src/ui/`：`DataGrid.tsx`

**新增文件**：`web/src/lib/pasteGrid.ts`、`web/src/lib/useLineRows.ts`、`web/src/lib/useSubmitKeys.ts`、`web/src/lib/usePagedList.ts`

- **范围**：LineGrid 的 Tab、错误标记、撤销、键盘填充；统一粘贴；`usePagedList`；DataGrid 试点；登记簿分页；截断提示。
- **不包含**：区域选择、公式、合并单元格、多级撤销；报表树并入 DataGrid。
- **依赖**：阶段 2、3
- **工作量**：18.8 人日
- **风险**：录入表是使用最频繁的部分，键盘行为的任何变化用户都会察觉。登记簿分页后余额必须仍按全历史计算。
- **测试**：键盘矩阵；Excel 粘贴样例（19 章 §4）；登记簿任一页的余额与全量计算一致；第 501 张支票可见。
- **验收**：Tab 可离开表格；粘贴后报告未识别的格数；登记簿首屏响应 ≤ 50 KB；四个列表同一组件或 DataGrid 已删除。
- **回滚**：LineGrid 与列表分开提交。登记簿接口不带新参数时保持旧行为，前端可单独回退。

<a id="p5"></a>

### 阶段 5 · 会计组件

**目标**：屏幕显示、提交、入账三个数始终相等。

| 问题 | 优先级 | 内容 | 工作量 |
|---|---|---|--:|
| [WEB-027](17-Issue-Register.md#web-027) | P1 | 发票与账单不能过账负数行（折扣），报错为「借贷不平衡」 | 1 人日 |
| [WEB-028](17-Issue-Register.md#web-028) | P1 | 过账前后没有核对用户看到的总额与汇率；税额预览未完成或失败时仍可过账 | 2 人日 |
| [WEB-029](17-Issue-Register.md#web-029) | P1 | 外币手工凭证因本位币折算尾差被拒，并要求用户改原币金额 | 0.8 人日 |
| [WEB-072](17-Issue-Register.md#web-072) | P2 | 金额与日期小函数在页面里反复定义，仪表盘用浮点 | 1 人日 |
| [WEB-073](17-Issue-Register.md#web-073) | P2 | 银行收支选含税税码时，过账前看不到净额与税额，也不能按票面调整税额 | 1 人日 |
| [WEB-074](17-Issue-Register.md#web-074) | P2 | 报表与科目表不写明金额币种 | 0.3 人日 |
| [WEB-075](17-Issue-Register.md#web-075) | P2 | 所有币种固定按两位小数取整，与 currencies.minor_places 不符 | 2 人日 |
| [WEB-076](17-Issue-Register.md#web-076) | P2 | 收付款与核销接受不足一分的金额，单据显示欠 0.01 而实际为 0.005 | 0.5 人日 |
| [WEB-077](17-Issue-Register.md#web-077) | P2 | 核销日期显示的是录入时间；「今天」混用浏览器时间与数据库时间 | 0.7 人日 |
| [WEB-078](17-Issue-Register.md#web-078) | P2 | 无法识别的金额在多处静默按 0 处理 | 1 人日 |
| [WEB-079](17-Issue-Register.md#web-079) | P2 | 前端重复实现的金额规则没有任何自动化测试 | 1 人日 |
| [WEB-128](17-Issue-Register.md#web-128) | P3 | 若干标注与格式的小问题 | 0.3 人日 |

★ WEB-027、WEB-028、WEB-029、WEB-075 会改动过账或取整逻辑。请逐项批准；未批准的项目保留现有拒绝行为，只改提示文字。

**涉及文件**（43 个现有文件；行号见各问题）：

- `core/gl/domain/`：`entry.go`
- `core/gl/http/`：`http.go`
- `modules/accounting/ap/`：`ap.go`、`http.go`、`lines.go`
- `modules/accounting/ar/`：`http.go`、`lines.go`、`poster.go`
- `modules/accounting/bank/`：`moves.go`
- `modules/accounting/bizdoc/`：`detail.go`、`party.go`
- `modules/accounting/purchase/`：`purchase.go`
- `modules/accounting/settle/`：`settle.go`
- `modules/accounting/tax/`：`returns.go`、`tax.go`
- `web/`：`package.json`
- `web/src/components/`：`AIRecords.tsx`、`AllocationPanel.tsx`、`DocForm.tsx`、`DocTax.tsx`、`LineGrid.tsx`
- `web/src/components/admin/`：`Backups.tsx`
- `web/src/components/payroll/`：`RunWizard.tsx`、`filing.tsx`
- `web/src/lib/`：`money.ts`
- `web/src/pages/`：`BankPage.tsx`、`BankTransferPage.tsx`、`ChartAccountPage.tsx`、`ChequeDetailPage.tsx`、`ChequeFormPage.tsx`、`ChequePrintPage.tsx`、`DashboardPage.tsx`、`DocDetailPage.tsx`、`DocListPage.tsx`、`DocPaymentPage.tsx`、`IntakePage.tsx`、`JournalDetailPage.tsx`、`JournalEntryPage.tsx`、`PayrollPage.tsx`、`RatesPage.tsx`、`ReconcilePage.tsx`、`ReportsPage.tsx`、`TaxPage.tsx`

- **范围**：负数行；`expected_total` 核对；外币尾差；币种小数位；日期来源；银行含税拆分的净额与税额；统一格式化函数。
- **不包含**：新的税务或汇兑规则；过账前分录预览。
- **依赖**：阶段 0、4；★ 项须单独批准
- **工作量**：11.6 人日
- **风险**：最高的一个阶段：影响总账数字。
- **测试**：Go 单元与集成测试覆盖每个新规则的正常、边界、拒绝三种情况；用现有测试账套重算试算表，改动前后一致；用例 F-10。
- **验收**：改动前后，已有凭证与报表数字逐项相同；新规则的样例与手工计算一致；显示、提交、入账总额三者相等。
- **回滚**：后端按规则分提交。回退不影响已入账凭证，因为凭证保存的是结果而不是规则。

<a id="p6"></a>

### 阶段 6 · 页面模板

**目标**：同类页面操作方式一致。

| 问题 | 优先级 | 内容 | 工作量 |
|---|---|---|--:|
| [WEB-080](17-Issue-Register.md#web-080) | P2 | 列表页的筛选、URL 参数、分页逻辑重复 | 1.5 人日 |
| [WEB-081](17-Issue-Register.md#web-081) | P2 | 同类动作的位置和顺序不固定 | 1 人日 |
| [WEB-082](17-Issue-Register.md#web-082) | P2 | 同一概念用了多个名称 | 1 人日 |
| [WEB-083](17-Issue-Register.md#web-083) | P2 | 标签页和切换按钮的语义不全 | 1 人日 |
| [WEB-084](17-Issue-Register.md#web-084) | P2 | 多数错误和成功信息不会被播报 | 0.5 人日 |
| [WEB-085](17-Issue-Register.md#web-085) | P2 | 表单校验没有指出出错的字段 | 1.5 人日 |
| [WEB-086](17-Issue-Register.md#web-086) | P2 | 打开表单与「过账并新建」后的焦点、保留内容不统一 | 1 人日 |
| [WEB-087](17-Issue-Register.md#web-087) | P2 | 快捷键分散在各处实现，与登记表和规范不一致，且有几处冲突 | 2 人日 |

WEB-087 中 `Ctrl+D` 的含义需要负责人确认（见 §4）。

**涉及文件**（17 个现有文件；行号见各问题）：

- `web/src/components/`：`CreateMenu.tsx`、`DocForm.tsx`、`GlobalSearch.tsx`
- `web/src/lib/`：`createIntent.ts`、`i18n.tsx`
- `web/src/pages/`：`ChequeFormPage.tsx`、`DocFormPage.tsx`、`DocListPage.tsx`、`DocPaymentPage.tsx`、`JournalEntryPage.tsx`、`JournalPage.tsx`、`PartiesPage.tsx`、`ReportsHome.tsx`、`ReportsPage.tsx`
- `web/src/ui/`：`Dialog.tsx`、`shortcuts.ts`、`toast.tsx`

**新增文件**：`web/src/lib/useUrlFilters.ts`

- **范围**：操作区顺序；术语；页签语义；错误播报与定位；首字段焦点；保留日期；快捷键统一登记；列表筛选 hook。
- **不包含**：通用 ListPage、DetailPage 大组件。
- **依赖**：阶段 3、4
- **工作量**：9.5 人日
- **风险**：按钮位置与快捷键变化需要用户适应。
- **测试**：19 章 §5 键盘矩阵；中英文术语检查；axe。
- **验收**：主按钮都是操作区最后一个；连续录三张发票不用鼠标；术语表中的概念在界面上只有一种叫法。
- **回滚**：文字、顺序、快捷键分开提交。

<a id="p7"></a>

### 阶段 7 · 模块迁移

**目标**：逐个模块迁到统一组件，拆掉最大的文件。

| 问题 | 优先级 | 内容 | 工作量 |
|---|---|---|--:|
| [WEB-030](17-Issue-Register.md#web-030) | P1 | 银行对账逐笔勾选：每勾一次 3 个请求，期间整表禁用，且没有键盘与筛选辅助 | 2 人日 |
| [WEB-088](17-Issue-Register.md#web-088) | P2 | BankPage 单文件 1,003 行、36 个 useState | 2 人日 |
| [WEB-089](17-Issue-Register.md#web-089) | P2 | api.ts 与 i18n.tsx 单文件过大 | 1.5 人日 |
| [WEB-090](17-Issue-Register.md#web-090) | P2 | 智能录入“选择数据起始行”只能用鼠标 | 0.3 人日 |
| [WEB-091](17-Issue-Register.md#web-091) | P2 | 对账页：勾选会丢弃未保存的期末余额修改；「查找差异」按钮实际是清空余额 | 0.5 人日 |
| [WEB-092](17-Issue-Register.md#web-092) | P2 | 录入单据时不能就地新建客户、供应商或科目 | 1.5 人日 |
| [WEB-093](17-Issue-Register.md#web-093) | P2 | 银行、转账、对账表单与其他录入页的操作标准不同 | 1 人日 |
| [WEB-094](17-Issue-Register.md#web-094) | P2 | 只有报表能导出；所有业务列表、登记簿、工资表都不能导出或打印 | 2 人日 |
| [WEB-095](17-Issue-Register.md#web-095) | P2 | 账龄在前端用全量列表计算，只能看今天，也不与应收应付控制科目核对 | 3 人日 |
| [WEB-129](17-Issue-Register.md#web-129) | P3 | 列表没有多选与批量操作 | 2 人日 |

| 次序 | 模块 | 页面 | 主要工作 |
|---|---|---|---|
| 1 | 银行 | BankPage、BankTransferPage、ReconcilePage | 拆文件（WEB-088）；录入标准（WEB-093）；对账勾选排队（WEB-030、WEB-091） |
| 2 | 应收应付 | DocListPage、DocForm、DocPaymentPage、DocDetailPage、AllocationPanel | 控件替换；账龄移到后端（WEB-095）；列表导出（WEB-094） |
| 3 | 总账 | JournalPage、JournalEntryPage、ChartAccountPage、PeriodsPage | 控件替换；PageHead |
| 4 | 主数据 | PartiesPage、RatesPage、RevaluationPage、NumberingPage | Field、错误位置 |
| 5 | 支票 | ChequesPage、ChequeFormPage | 批量打印（WEB-129） |
| 6 | 税务、报表 | TaxPage、ReportsPage、ReportsHome | 页签、导出 |
| 7 | 工资 | PayrollPage 与 components/payroll/* | 只换控件，不改流程 |
| 8 | 智能录入、AI | Intake*、AIPage、MerchantsPage | 键盘缺口（WEB-090） |
| 9 | 设置、管理 | ProfilePage、MembersPage、AdminPage、CompanyPage | Field、ui/Select |

WEB-092（就地新建往来单位）会改变 OQ-11 的已有决定，未批准则跳过。

**涉及文件**（18 个现有文件；行号见各问题）：

- `modules/accounting/fx/`：`balances.go`
- `web/src/components/`：`AgingReport.tsx`、`DocForm.tsx`、`IntakeColumns.tsx`、`ReportActions.tsx`
- `web/src/lib/`：`aging.ts`、`api.ts`、`exportSheet.ts`、`i18n.tsx`、`types.ts`
- `web/src/pages/`：`BankPage.tsx`、`BankTransferPage.tsx`、`ChequesPage.tsx`、`DocListPage.tsx`、`DocPaymentPage.tsx`、`JournalEntryPage.tsx`、`JournalPage.tsx`、`ReconcilePage.tsx`

**新增文件**：`web/src/components/BankEntryForm.tsx`、`web/src/components/BankRegister.tsx`、`web/src/components/DocTotals.tsx`

- **范围**：见下表。
- **不包含**：重写工资向导（已是最好的批量交互样本）；改变任何业务流程。
- **依赖**：阶段 1–6
- **工作量**：15.8 人日
- **风险**：范围最大，容易混入行为改动。
- **测试**：每页迁移前后截图；该模块的浏览器用例；`styles.css` 行数只减不增。
- **验收**：`BankPage.tsx` ≤ 400 行；每勾一笔对账只发 1 个请求且不禁用其他行；非票面规则的颜色字面值 < 20 处。
- **回滚**：一页一个提交，可单页回退。

<a id="p8"></a>

### 阶段 8 · 响应式

**目标**：1024 宽与 125% 缩放下录入不需要横向滚动。

| 问题 | 优先级 | 内容 | 工作量 |
|---|---|---|--:|
| [WEB-096](17-Issue-Register.md#web-096) | P2 | 侧栏在窄窗口不会收起，已有规范没有实现 | 1.5 人日 |
| [WEB-097](17-Issue-Register.md#web-097) | P2 | 录入表格最小宽度 960px，放大显示时被迫横向滚动，凭证的摘要列被压成一个字宽 | 1 人日 |
| [WEB-130](17-Issue-Register.md#web-130) | P3 | 手机宽度没有设计，页面仍显示但不可用 | 0.2 人日 |

**涉及文件**（7 个现有文件；行号见各问题）：

- `web/`：`index.html`
- `web/src/components/`：`AppShell.tsx`、`LineGrid.tsx`
- `web/src/pages/`：`JournalEntryPage.tsx`
- `web/src/`：`styles.css`
- `web/src/styles/`：`tokens.css`
- `web/src/ui/`：`viewport.ts`

- **范围**：侧栏折叠；录入表列宽；低于 1024 的整页滚动。
- **不包含**：手机版界面。
- **依赖**：阶段 3、4
- **工作量**：2.7 人日
- **风险**：折叠后的图标需要可访问名称与提示。
- **测试**：08 章视口矩阵重跑；Firefox、Safari 补测。
- **验收**：1152×720 与 1024×768 下四种录入表没有横向滚动；≥1280 外观不变。
- **回滚**：侧栏折叠由一个状态控制，回退一个提交即可。

<a id="p9"></a>

### 阶段 9 · 网络与状态

> **已完成（v0.39）。** 12 条全部修复，没有改表结构，没有新增依赖。验证结果见 [19 章](19-Testing-and-Acceptance-Criteria.md)。

**目标**：网络或会话出问题时不丢录入，并如实告诉用户结果。

| 问题 | 优先级 | 内容 | 工作量 |
|---|---|---|--:|
| [WEB-031](17-Issue-Register.md#web-031) | P1 | 保存过程中会话失效：整页跳走，录入内容和当前地址都丢失，离开保护也恰好关闭 | 1 人日 |
| [WEB-032](17-Issue-Register.md#web-032) | P1 | 数据库或服务器瞬时错误被当成“未登录”：接口返回 401，页面整页跳走；启动时一次失败就显示登录页 | 0.5 人日 |
| [WEB-033](17-Issue-Register.md#web-033) | P1 | 请求没有超时，也不认断网：等待可无限长，错误直接显示浏览器英文原文，且不告诉用户结果未知 | 1 人日 |
| [WEB-034](17-Issue-Register.md#web-034) | P1 | 代扣款缴纳记录可被双击重复保存，删除也不确认 | 0.5 人日 |
| [WEB-035](17-Issue-Register.md#web-035) | P1 | 每个请求都用 argon2id（64 MiB）计算会话令牌，且在占用数据库连接的事务内 | 0.3 人日 |
| [WEB-036](17-Issue-Register.md#web-036) | P1 | 银行录入、转账、资料类表单没有离开保护：误点菜单会丢掉整表录入 | 1.5 人日 |
| [WEB-098](17-Issue-Register.md#web-098) | P2 | 24 处 .catch(() => {}) 吞掉加载错误，选择器变空且没有说明 | 1 人日 |
| [WEB-099](17-Issue-Register.md#web-099) | P2 | 靠状态锁防重的写操作在响应丢失后报“已定稿 / 期间重叠 / 已作废”，且页面不刷新，用户无法看出上一次已经成功 | 0.5 人日 |
| [WEB-100](17-Issue-Register.md#web-100) | P2 | 服务器错误把数据库原文显示给用户；重名往来单位显示 SQL 错误；saveFile 是第二套没有会话处理的请求代码 | 0.7 人日 |
| [WEB-101](17-Issue-Register.md#web-101) | P2 | HTTP 服务没有任何超时和优雅停机，健康检查不查数据库 | 0.5 人日 |
| [WEB-102](17-Issue-Register.md#web-102) | P2 | 静态资源不压缩、无缓存策略；发版后旧资源地址返回 index.html（200） | 0.5 人日 |
| [WEB-103](17-Issue-Register.md#web-103) | P2 | 会话固定 7 天到期不续期，也不提前提醒；过期会话从不清理 | 0.5 人日 |

次序：WEB-032 → WEB-031 → WEB-033（都在 `api.ts` 与 `App.tsx`，建议一次完成）→ WEB-035（全体用户重新登录一次，放在 WEB-031 之后就不会丢录入）→ WEB-102 → 其余。WEB-033 的“再点一次是安全的”必须在阶段 0 上线之后才能显示。

**涉及文件**（39 个现有文件；行号见各问题）：

- `cmd/citus/`：`main.go`
- `core/http/`：`guard.go`、`http.go`
- `core/identity/`：`identity.go`
- `core/identity/store/`：`store.go`
- `core/parties/`：`http.go`
- `modules/payroll/`：`remittances.go`、`runs.go`
- `web/`：`index.html`
- `web/src/`：`App.tsx`
- `web/src/components/`：`AppShell.tsx`、`DocForm.tsx`
- `web/src/components/payroll/`：`EmployeesTab.tsx`、`RemittancesTab.tsx`、`RunWizard.tsx`
- `web/src/lib/`：`accounts.ts`、`api.ts`、`cheques.ts`、`currencies.ts`、`leaveGuard.ts`
- `web/src/pages/`：`BankPage.tsx`、`BankTransferPage.tsx`、`ChartAccountPage.tsx`、`ChequeDetailPage.tsx`、`ChequeFormPage.tsx`、`DocDetailPage.tsx`、`DocPaymentPage.tsx`、`IntakeBillPage.tsx`、`IntakePage.tsx`、`IntakeReviewPage.tsx`、`JournalEntryPage.tsx`、`MerchantsPage.tsx`、`PartiesPage.tsx`、`PeriodsPage.tsx`、`ProfilePage.tsx`、`ReconcilePage.tsx`、`ReportsHome.tsx`、`ReportsPage.tsx`、`TaxPage.tsx`

**新增文件**：`web/src/components/ReloginHost.tsx`

- **范围**：错误分类与超时；会话失效对话框；离开保护；会话令牌哈希；缴款防重；压缩与缓存；服务器超时与停机；会话续期。
- **不包含**：离线录入；写请求自动重试；本地保存单据草稿（OQ-01）。
- **依赖**：阶段 0
- **工作量**：8.5 人日
- **风险**：WEB-035 使所有会话失效一次。WEB-102 若缓存头写错，用户会停在旧版本：`index.html` 必须 `no-cache`。
- **测试**：故障注入 F-07 至 F-09，并重跑 F-01 至 F-06；断网、慢响应、500、401 四种情况在五种表单上各走一遍；请求不存在的 `/assets/x.js` 返回 404。
- **验收**：会话失效后重新登录，表单内容完整且能继续过账；`/api/me` 500 时不出现登录页；简单接口中位耗时 ≤ 20 ms；JS 传输 ≤ 400 KB。
- **回滚**：前端与后端分开提交。WEB-035 回退会再次让会话失效一次。

<a id="p10"></a>

### 阶段 10 · 多人使用

> **已完成（v0.40）。** 10 条全部修复，没有改表结构，没有新增依赖；★ 项已由负责人单独批准。验证结果见 [19 章](19-Testing-and-Acceptance-Criteria.md)。

**目标**：两个人同时工作时不覆盖、不重复、不误导。

| 问题 | 优先级 | 内容 | 工作量 |
|---|---|---|--:|
| [WEB-037](17-Issue-Register.md#web-037) | P1 | 同一期间可以建两张工资单并都定稿，没有任何警告：工资费用和代扣款会重复入账 | 1 人日 |
| [WEB-038](17-Issue-Register.md#web-038) | P1 | 工资单定稿时重新计算并直接过账，不核对用户刚才复核的数字；明细编辑后写覆盖先写 | 1 人日 |
| [WEB-039](17-Issue-Register.md#web-039) | P1 | 客户 / 供应商页保存时强制把类型写成当前页：编辑“兼有”的单位会使其从另一方消失；编辑中切换页面会把客户改成供应商 | 0.5 人日 |
| [WEB-040](17-Issue-Register.md#web-040) | P1 | 公司资料、往来单位、科目、银行账户、税码、编号规则保存时整条覆盖，不检查是否已被他人修改 | 2 人日 |
| [WEB-104](17-Issue-Register.md#web-104) | P2 | 界面语言存在公司上：任何成员（包括只读）切换语言，会改变所有人下次打开时的语言 | 0.5 人日 |
| [WEB-105](17-Issue-Register.md#web-105) | P2 | 看不到别人的改动：没有焦点刷新、没有推送，详情页和对账页也不提示数据已过期 | 1 人日 |
| [WEB-106](17-Issue-Register.md#web-106) | P2 | 申报销售税时按提交时刻重算，可能与用户预览并确认的数字不同 | 0.5 人日 |
| [WEB-107](17-Issue-Register.md#web-107) | P2 | 多标签页共用一个会话：在一个标签换人登录后，其他标签仍显示原来的公司和角色，但写入记在新用户名下；界面任何位置都不显示当前用户 | 0.5 人日 |
| [WEB-108](17-Issue-Register.md#web-108) | P2 | 非成员的系统管理员通过了公司守卫，却在公司资料、财年起始日、语言三个接口被拒 | 0.3 人日 |
| [WEB-109](17-Issue-Register.md#web-109) | P2 | 存入银行与作废收款之间没有共同的锁，理论上可同时成功 | 1 人日 |

★ WEB-037、WEB-038、WEB-109 改动工资定稿或过账核心，须单独批准。WEB-039 会改变 OQ-41 的已有决定。WEB-104 把语言存到用户上：先存 localStorage，不改表。

**涉及文件**（28 个现有文件；行号见各问题）：

- `core/gl/store/`：`chart.go`
- `core/http/`：`guard.go`、`guard_test.go`、`http.go`
- `core/parties/`：`parties.go`
- `core/tenancy/store/`：`store.go`
- `core/tenancy/`：`tenancy.go`
- `modules/accounting/bank/`：`manage.go`、`moves.go`
- `modules/accounting/bizdoc/`：`numbering.go`、`void.go`
- `modules/accounting/fx/`：`revalue.go`
- `modules/accounting/tax/`：`returns.go`
- `modules/accounting/tax/store/`：`store.go`
- `modules/payroll/`：`http.go`、`runs.go`
- `web/src/`：`App.tsx`
- `web/src/components/`：`AppShell.tsx`
- `web/src/components/payroll/`：`RunWizard.tsx`
- `web/src/lib/`：`accounts.ts`
- `web/src/pages/`：`IntakeBillPage.tsx`、`IntakePage.tsx`、`IntakeReviewPage.tsx`、`PartiesPage.tsx`、`PayrollPage.tsx`、`ProfilePage.tsx`、`ReconcilePage.tsx`、`TaxPage.tsx`

- **范围**：工资期间重叠与定稿核对；主数据版本检查；往来单位类型；个人语言；焦点刷新；多标签换用户；存款与作废的锁。
- **不包含**：实时推送；多人同时编辑同一单据。
- **依赖**：阶段 0；WEB-023 见阶段 3
- **工作量**：8.3 人日
- **风险**：版本检查若漏传会误报冲突；规定缺省 version 时保持旧行为。
- **测试**：两个会话交错编辑每类主数据；同期间并发建工资单与定稿；19 章 §3 的 M-02 至 M-05、M-08（M-07 随阶段 3）。
- **验收**：后保存者看到“已被他人修改”且输入仍在；同期第二张工资单必须明确确认；一人切换语言不影响他人。
- **回滚**：版本检查按实体分提交；接口向后兼容，前端可先回退。

<a id="p11"></a>

### 阶段 11 · 性能与无障碍

**目标**：远程首次打开不超过 3 秒；补齐无障碍名称。

| 问题 | 优先级 | 内容 | 工作量 |
|---|---|---|--:|
| [WEB-110](17-Issue-Register.md#web-110) | P2 | 部分输入框和图标按钮没有可访问名称 | 1 人日 |
| [WEB-111](17-Issue-Register.md#web-111) | P2 | 滚动时获得焦点的控件可能被固定工具栏遮住 | 0.1 人日 |
| [WEB-112](17-Issue-Register.md#web-112) | P2 | 多处为得到几个数字或未清单据而下载完整列表 | 3.5 人日 |
| [WEB-113](17-Issue-Register.md#web-113) | P2 | 38 个页面打成一个 1.17 MB 的 JS 包，没有按路由拆分 | 1 人日 |
| [WEB-131](17-Issue-Register.md#web-131) | P3 | 数据表格没有名称，部分表头为空 | 0.5 人日 |

**涉及文件**（14 个现有文件；行号见各问题）：

- `web/`：`index.html`、`vite.config.ts`
- `web/src/`：`App.tsx`、`styles.css`
- `web/src/components/`：`AgingReport.tsx`、`AllocationPanel.tsx`、`GlobalSearch.tsx`、`LineGrid.tsx`
- `web/src/components/payroll/`：`T4Compare.tsx`
- `web/src/lib/`：`aging.ts`、`exportSheet.ts`、`pdf.ts`
- `web/src/pages/`：`DocPaymentPage.tsx`、`ReportsHome.tsx`

- **范围**：按路由拆包；只取需要的数据；控件名称；焦点遮挡；表格名称。
- **不包含**：服务端渲染、Service Worker、请求库。
- **依赖**：阶段 3、4、9
- **工作量**：6.1 人日
- **风险**：发版后旧标签页找不到旧分包，必须先完成 WEB-102 与 WEB-045。
- **测试**：13 章的测量方法重跑；axe 26 页；键盘走查；屏幕阅读器抽查（NVDA）。
- **验收**：13 章 §7 的目标全部达到；axe 的 critical 与 serious 为 0。
- **回滚**：拆包只改 `App.tsx` 的 import 方式，回退一个提交。

<a id="p12"></a>

### 阶段 12 · 回归与最终验收

**目标**：确认没有回归，并把检查固化下来。

**新增文件**：`web/tools/ui-check.mjs`（静态检查，不加依赖）；更新 `docs/ui-design/02、06、10、14`

- **范围**：全量浏览器用例；Firefox、Safari 实测；会计回归；检查脚本；更新 `docs/ui-design/` 中已变更的条目。
- **不包含**：新功能。
- **依赖**：全部
- **工作量**：5 人日（含 5 人日的阶段公共工作）
- **风险**：Safari 需要 macOS 设备，目前没有。
- **测试**：19 章全部。
- **验收**：19 章的发布门槛全部通过；17 章每条问题标注“已修复 / 不做（理由）”。
- **回滚**：不适用；发现回归时回退对应阶段的提交。

## 4. 需要负责人决定

| # | 问题 | 现有决定 | 审计建议 | 影响 |
|---|---|---|---|---|
| 1 | 是否先做阶段 0，并把 9、10 提前 | 需求中的 1–12 顺序 | 同意调整 | 全部排期 |
| 2 | 是否允许对正式库运行只读检查，查找已有的重复入账、超额核销、期初为 0 的账户 | 无 | 允许；只读，不修改 | 阶段 0 |
| 3 | 首页银行余额改为所有银行账户合计 | OQ-14：只取科目 1000 | 改 | WEB-012 |
| 4 | 只读角色隐藏写操作按钮 | OQ-15：不隐藏 | 改 | WEB-023 |
| 5 | “客户兼供应商”编辑后保留原类型 | OQ-41：覆盖为当前页类型 | 改（已批准，v0.40：保留原类型并加勾选框） | WEB-039 |
| 6 | 录入单据时就地新建客户、供应商 | OQ-11：不做 | 只做往来单位，不做科目 | WEB-092 |
| 7 | `Ctrl+D`：凭证页现为“复制整行”，规范 UI-GRID-073 为“向下填充” | 规范与实现不一致 | 统一为向下填充，复制行改用 `Ctrl+Shift+D` | WEB-087 |
| 8 | 发票、账单允许负数行（折扣），整单仍须大于 0 | 现在拒绝 | 允许 | WEB-027 ★ |
| 9 | 外币凭证的折算尾差（每行不超过 0.01）自动计入最大一行 | 现在拒绝 | 允许并显示 | WEB-029 ★ |
| 10 | 过账前核对用户看到的总额，不一致则停下 | 不核对 | 加 | WEB-028 ★ |
| 11 | 按币种小数位取整（日元 0 位） | 一律 2 位 | 只有启用这类币种时才做 | WEB-075 ★ |
| 12 | 同一期间允许第二张常规工资单吗 | 不检查 | 提示并要求确认（已批准，v0.40） | WEB-037 ★ |

★ 会改动过账或核销逻辑。阶段 0 中的 WEB-005、WEB-006、WEB-013、WEB-007 也属于这一类：不改计算规则，但改动过账、核销、成员管理的接口行为，批准阶段 0 即视为批准这四项。

## 5. 给实施者（含 AI）的规则

1. 开工前读本章对应阶段、17 章相关问题全文、16 章对应规格。行号以提交 6a503ab 为准，改动前先确认代码没有变化。
2. 一个提交只解决一组相关问题，提交说明写 WEB 编号。
3. 先写能重现问题的测试或用例，再改。
4. 不新增依赖，不改表结构；需要时停下来请示。
5. 不改过账、取整、税额规则，除非该项已标明批准。
6. 界面文字同时加中文和英文（`lib/i18n.tsx`）。
7. 完成后在 17 章对应问题下加一行“状态：已修复，版本 x.y，提交 …”。
