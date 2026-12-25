# 02 页面与组件清单

> **浏览器实测更新（2026-12-25）**：31 个路由逐一打开，均能正常显示，没有控制台错误。
> 环境：隔离测试服务器（v0.37，合成数据：300 客户、2,000 张发票、约 5,200 张凭证、600 笔银行交易），Chrome 159，部分在 Edge 159 重复。问题编号与全文见 [17 问题清单](17-Issue-Register.md)；实施顺序以 [18 路线图](18-Implementation-Roadmap.md) 为准，本章中的顺序只反映单一专题。

统计由脚本解析 import 与 JSX 得到（排除 `UiShowcasePage`）。JSX 次数用正则计数，个别可能落在注释里。权限取自 `core/http/guard.go:53-88`。

## 1. 路由表

`App.tsx` 共 46 条路径，另有仅开发环境的 `/__ui`（521 行）。下表省略前缀 `/c/:companyID`。

| 行 | 路径 | 页面与参数 |
|--:|---|---|
| 113 | `/`（无前缀） | HomePage |
| 121 | `/companies`（无前缀） | CompanyPage |
| 129 | （公司首页） | DashboardPage |
| 137 / 193 | `ar` / `ap` | DocListPage mod=ar / ap |
| 145 / 201 | `ar/invoices/new` / `ap/bills/new` | DocFormPage kind=docs |
| 153 / 209 | `ar/credits/new` / `ap/credits/new` | DocFormPage kind=credits |
| 161 / 217 | `ar/receipts/new` / `ap/payments/new` | DocPaymentPage |
| 169 / 225 | `ar/invoices/:docID` / `ap/bills/:docID` | DocDetailPage kind=docs |
| 177 / 233 | `ar/receipts/:docID` / `ap/payments/:docID` | DocDetailPage kind=payments |
| 185 / 241 | `ar/credits/:docID` / `ap/credits/:docID` | DocDetailPage kind=credits |
| 249 / 257 / 265 | `entries`、`entries/new`、`entries/:entryID` | JournalPage、JournalEntryPage、JournalDetailPage |
| 273 / 281 | `members`、`profile` | MembersPage、ProfilePage |
| 289 / 297 / 305 / 313 | `cheques`、`cheques/new`、`cheques/print`、`cheques/:docID` | ChequesPage、ChequeFormPage、ChequePrintPage、ChequeDetailPage |
| 321 / 329 | `numbering`、`numbering/check` | NumberingPage、NumberCheckPage |
| 337 / 345 | `customers`、`vendors` | PartiesPage kind=customer / vendor |
| 353 / 361 / 369 | `bank`、`bank/transfer`、`reconcile` | BankPage、BankTransferPage、ReconcilePage |
| 377 | `payroll` | PayrollPage，标签 runs / employees / remit / t4 / roe / settings |
| 385 | `chart` | ChartAccountPage |
| 393 | `reports` | ReportsPage；?tab=income / balance / trial / detail / ar_aging / ap_aging，无 tab 时为 ReportsHome |
| 401 / 409 / 417 / 457 | `periods`、`tax`、`rates`、`revaluation` | PeriodsPage、TaxPage、RatesPage、RevaluationPage |
| 425 | `ai` | AIPage |
| 433 / 441 / 449 | `intake`、`intake/merchants`、`intake/:docID` | IntakePage、MerchantsPage、IntakeDocPage |
| 465 | `/admin`（无前缀） | AdminPage |
| 476 | `*` | 跳到 `/` |

## 2. 页面 → 组件 → API → 权限

带前缀的函数来自对应的 `lib/<前缀>.ts`，其余来自 `lib/api.ts`。“写”是后端要求的最低角色；页面本身是否提示见 `WEB-023`。

| 页面 | 主要组件 | 直接调用的 API 函数 | 读 | 写 |
|---|---|---|---|---|
| `HomePage` | 无 | `myCompanies` | 登录 | — |
| `CompanyPage` | 无 | `myCompanies` | 登录 | — |
| `DashboardPage` | 无 | `balanceSheet` `incomeStatement` `myCompanies` `trialBalance` `currencies.useCompanyCurrencies` | viewer | — |
| `DocListPage` | StatusBadge、ui(Combobox DatePicker Select) | `listParties` `docs.newPath` `docs.pageDocs` `docs.useDocText` | viewer | accountant |
| `DocFormPage` | DocForm → LineGrid、Combobox（旧）、ui/Combobox、DocNumberField、DocTax、ExchangeRate | `docs.getDoc` `docs.useDocText` | viewer | accountant |
| `DocPaymentPage` | DocNumberField、ExchangeRate、ui(Combobox DatePicker Select)、手写核销表 | `listParties` `docs.openDocs` `docs.postPayment` `docs.useDocText` `accounts.cashAccounts` `accounts.payFromAccounts` `accounts.roleAccount` `accounts.useChartAccounts` `cheques.nextCheque` `cheques.useChequeBooks` `currencies.useCompanyCurrencies` | viewer | accountant |
| `DocDetailPage` | StatusBadge、AllocationPanel、DocEntries、ui/Dialog | `unallocate` `docs.getDoc` `docs.getDocEntries` `docs.openDocs` `docs.useDocText` `docs.voidDoc` `cheques.printPath` | viewer | accountant |
| `JournalPage` | ui(Combobox DatePicker Select) | `listJournal` `accounts.useChartAccounts` `journal.entryNo` `journal.entrySource` `journal.linkedNo` `journal.sourceNo` | viewer | — |
| `JournalEntryPage` | LineGrid、Combobox（旧）、ui/DatePicker | `correctEntry` `currencyRate` `getJournalEntry` `listParties` `listPeriods` `listTaxCodes` `nextEntryNo` `postEntry` `accounts.postableOptions` `accounts.useChartAccounts` `currencies.useCompanyCurrencies` `journal.entryNo` `journal.isEditableContent` | viewer | accountant |
| `JournalDetailPage` | ui/DatePicker | `getJournalEntry` `listParties` `listPeriods` `reverseEntry` `intake.entrySources` `journal.entryNo` `journal.entrySource` `journal.isEditableContent` `journal.linkedNo` `journal.sourceNo` | viewer | accountant |
| `MembersPage` | 无 | `addMember` `listMembers` `removeMember` `setMemberRole` | admin（处理函数内检查，admin.go:282） | admin |
| `ProfilePage` | ui/DatePicker | `myCompanies` `updateCompanyProfile` `currencies.currencyOptions` `currencies.normCurrency` | viewer | admin |
| `ChequesPage` | ui(Button DatePicker Select) | `cheques.listCheques` `cheques.listChequeBooks` `cheques.releaseCheque` `cheques.setNextCheque` `cheques.spoilCheque` | viewer | accountant；支票本与取消作废 admin |
| `ChequeFormPage` | LineGrid、Combobox（旧）、ui/Combobox、DocTax、ExchangeRate | `listBankAccounts` `listParties` `listTaxCodes` `cheques.getCheque` `cheques.nextCheque` `cheques.useChequeBooks` `cheques.writeCheque` `docs.newPath` `docs.openDocs` `accounts.postableOptions` `accounts.useChartAccounts` `currencies.useCompanyCurrencies` | viewer | accountant |
| `ChequePrintPage` | ui(Checkbox Select) | `cheques.getChequePrint` | viewer | — |
| `ChequeDetailPage` | DocEntries | `voidBankTransaction` `cheques.getCheque` `cheques.getChequeEntries` `cheques.printPath` | viewer | accountant |
| `NumberingPage` | ui(Button Checkbox Select) | `nextEntryNo` `journal.entryNo` `numbering.formatNumber` `numbering.getNumbering` `numbering.putNumbering` | viewer | admin |
| `NumberCheckPage` | 无 | `numbering.checkNumbers` | viewer | — |
| `PartiesPage` | ListFilter、Combobox（旧） | `createParty` `deleteParty` `listParties` `listTaxCodes` `updateParty` `search.rank` `currencies.useCompanyCurrencies` | viewer | accountant |
| `BankPage` | LineGrid、Combobox（旧）、ExchangeRate、ChequeTag | `bankRegister` `createBankAccount` `listUndeposited` `postBankDeposit` `deactivateBankAccount` `listBankAccounts` `postBankTransaction` `reactivateBankAccount` `updateBankAccount` `voidBankTransaction` `listTaxCodes` `journal.entryNo` `journal.sourceNo` `currencies.useCompanyCurrencies` `accounts.postableOptions` `accounts.useChartAccounts` `cheques.nextCheque` `cheques.useChequeBooks` `payroll.chequeNumbers` | viewer | accountant |
| `BankTransferPage` | 无 | `listBankAccounts` `listBankTransfers` `postBankTransfer` `voidBankTransaction` | viewer | accountant |
| `ReconcilePage` | ChequeTag | `completeReconciliation` `discardReconciliation` `getReconciliation` `listBankAccounts` `listChartAccounts` `listReconciliations` `reopenReconciliation` `setReconciliationCleared` `startReconciliation` `updateReconciliation` `accounts.postableAccounts` `journal.entryNo` | viewer | accountant |
| `PayrollPage` | EmployeesTab、RunWizard（PayStubs、RunExtras）、RemittancesTab、T4Tab（T4Compare、T4Slips）、ROETab、FilingDetails | `createPayRun` `getPayrollSettings` `listPayRuns` `updatePayrollSettings` `payroll.nextPeriod` | admin | admin |
| `ChartAccountPage` | ListFilter | `createChartAccount` `deactivateChartAccount` `listAccountRoles` `listChartAccounts` `reactivateChartAccount` `setAccountRole` `updateChartAccount` `search.rank` `currencies.useCompanyCurrencies` | viewer | admin |
| `ReportsPage` | ReportsHome、StatementTable、CompareMenu、AgingReport、ReportActions、ui(Combobox DatePicker Select Checkbox IconButton) | `accountLedger` `balanceSheetAsOf` `listChartAccounts` `profitLoss` `trialBalanceAsOf` `journal.entryNo` | viewer | — |
| `PeriodsPage` | 无 | `listPeriods` `setPeriodStatus` `yearEndClose` `monthEndClose` `openFiscalYear` `journal.entryNo` `revaluation.revaluationDue` | viewer | admin |
| `TaxPage` | Combobox（旧） | `createTaxCode` `fileTaxReturn` `listChartAccounts` `listTaxCodes` `listTaxReturns` `payTaxReturn` `previewTaxReturn` `unfileTaxReturn` `updateTaxCode` `currencies.useCompanyCurrencies` `accounts.postableOptions` `journal.entryNo` | viewer | admin |
| `RatesPage` | ui/DatePicker | `listRates` `ratesStatus` `currencies.currencyChoices` | viewer | —（只读页） |
| `AIPage` | AIRecords、ui/MessageBar | `friendlyError` `ai.aiName` `ai.aiOverview` `ai.saveAISettings` `ai.tokens` `ai.usd` | viewer | admin |
| `IntakePage` | ui(Segmented MessageBar) | `friendlyError` `listBankAccounts` `intake.discardIntake` `intake.intakeOverview` `intake.isReading` `intake.listIntake` `intake.retryIntake` `intake.uploadIntake` | viewer | accountant |
| `MerchantsPage` | Combobox（旧）、ui(Dialog MessageBar) | `accounts.postableOptions` `accounts.useChartAccounts` `listTaxCodes` `intake.adoptMerchants` `intake.deleteMerchantRule` `intake.mergeMerchants` `intake.merchantCandidates` `intake.merchantMemory` `intake.saveMerchantRule` `intake.splitMerchantName` | viewer | accountant |
| `IntakeDocPage` | 按类型分到 IntakeReviewPage 或 IntakeBillPage | `intake.getIntake` `intake.retryIntake` | viewer | accountant |
| `IntakeReviewPage` | IntakeColumns、IntakeLineEditor、IntakeOriginal、Combobox（旧）、ui(Tabs DatePicker MessageBar) | `accounts.postableOptions` `accounts.useChartAccounts` `friendlyError` `listBankAccounts` `listParties` `listTaxCodes` `intake.addIntakeLine` `intake.deleteIntakeLine` `intake.discardIntake` `intake.editIntakeLine` `intake.getIntake` `intake.intakeFileURL` `intake.isBlocked` `intake.isReading` `intake.isVisual` `intake.postIntake` `intake.refreshIntake` `intake.retryIntake` `intake.setIntakeHeader` `intake.setIntakeLayout` `intake.tickIntake` `intake.undoIntake` | viewer | accountant |
| `IntakeBillPage` | DocForm、IntakeOriginal、ui/MessageBar | `friendlyError` `intake.discardIntake` `intake.getIntake` `intake.intakeFileURL` `intake.isReading` `intake.isVisual` `intake.postIntakeBill` `intake.refreshIntake` `intake.retryIntake` `intake.undoIntakeBill` | viewer | accountant |
| `RevaluationPage` | ui(DatePicker MessageBar) | `revaluation.getRevaluation` `revaluation.listRevaluations` `revaluation.postRevaluation` `revaluation.previewRevaluation` `revaluation.sumGain` `revaluation.undoRevaluation` | viewer | admin |
| `AdminPage` | ServerStatus、Backups、AISettings | `createCompany` `createUser` `listUsers` `myCompanies` `setCompanyFiscalYearStart` `setUserActive` | sysadmin | sysadmin |
| `ReportsHome` | 无（由 ReportsPage 渲染） | `balanceSheetAsOf` `listAPBills` `listARInvoices` `profitLoss` | viewer | — |
| `LoginPage` | 无 | `login` | 未登录 | — |
| `SetupPage` | 无 | `createSetup` | 未登录 | 首次安装 |

组件内的 API 调用：

| 组件 | 直接调用的 API 函数 |
|---|---|
| `admin/AISettings.tsx` | `friendlyError` `ai.aiConfig` `ai.aiName` `ai.aiUsageOfAll` `ai.chooseAIModels` `ai.deleteAIModel` `ai.deleteAIProvider` `ai.offeredModels` `ai.saveAIModel` `ai.saveAIProvider` `ai.testAIModel` `ai.tokens` `ai.usd` |
| `admin/Backups.tsx` | `backupURL` `createBackup` `deleteBackup` `listBackups` |
| `admin/ServerStatus.tsx` | `getServerStatus` |
| `AgingReport.tsx` | `aging.aging` `aging.openDocs` |
| `AIRecords.tsx` | `ai.aiActions` `ai.aiChanges` `ai.aiName` `friendlyError` `listParties` |
| `AllocationPanel.tsx` | `allocate` `listAllocations` `unallocate` |
| `AppShell.tsx` | `logout` |
| `Combobox.tsx` | `search.rank` |
| `CompanySwitcher.tsx` | `myCompanies` |
| `CreateMenu.tsx` | `listBankAccounts` |
| `DocEntries.tsx` | `journal.entryNo` |
| `DocForm.tsx` | `createParty` `listParties` `listTaxCodes` `docs.pageDocs` `docs.postDoc` `docs.useDocText` `accounts.postableOptions` `accounts.useChartAccounts` `currencies.useCompanyCurrencies` |
| `DocNumberField.tsx` | `docs.nextNumber` `docs.useDocText` `numbering.formatNumber` `numbering.runningNumber` |
| `DocTax.tsx` | `calculateTax` |
| `ExchangeRate.tsx` | `currencyRate` |
| `GlobalSearch.tsx` | `listAPBills` `listAPCredits` `listAPPayments` `listARCredits` `listARInvoices` `listARReceipts` `listBankAccounts` `listChartAccounts` `listJournal` `listParties` `myCompanies` `journal.entryNo` `journal.entrySource` `search.amountQuery` `search.matchScore` `search.queryAmount` |
| `Highlight.tsx` | `search.highlightSegments` |
| `IntakeLineEditor.tsx` | `intake.lineChoices` |
| `IntakeOriginal.tsx` | `intake.intakeFileURL` |
| `payroll/EmployeesTab.tsx` | `createEmployee` `getEmployee` `getPayrollSettings` `listEmployees` `revealSIN` `setYTDOpening` `updateEmployee` `payroll.missingForT4` `payroll.nextEmployeeNo` `payroll.vacationRateLow` |
| `payroll/FilingDetails.tsx` | `getFilingDetails` `saveFilingDetails` |
| `payroll/PayStubs.tsx` | `getPayStubs` |
| `payroll/RemittancesTab.tsx` | `addRemittance` `deleteRemittance` `getRemittances` |
| `payroll/ROETab.tsx` | `amendROE` `createROE` `deleteROE` `downloadROE` `getROE` `listEmployees` `listROEs` `saveROE` |
| `payroll/RunExtras.tsx` | `payroll.datesBetween` `payroll.isBad` `payroll.isEmployee` |
| `payroll/RunWizard.tsx` | `addPayRunEmployee` `deletePayRun` `getPayRun` `listEmployees` `payRunAction` `removePayLine` `setPayDays` `setPayDeductions` `setPayEarnings` `setPayments` `cheques.nextCheque` `cheques.useChequeBooks` `payroll.chequeNumbers` `payroll.isBad` `payroll.isEmployee` |
| `payroll/T4Compare.tsx` | `getT4Comparison` `saveT4Comparison` |
| `payroll/T4Tab.tsx` | `discardT4` `downloadT4` `getT4` `markT4Filed` `prepareT4` `printT4` `setT4Adjustments` |

## 3. web/src/ui（设计系统组件）

“业务文件 / 次数”不含展示页与 ui 内部引用。

| 组件 | 行数 | 业务文件 / 次数 | 用途与说明 |
|---|--:|--:|---|
| Button | 85 | 2 / 5 | 主次危险按钮、loading；ChequesPage、NumberingPage |
| IconButton | 65 | 3 / 8 | 图标按钮，自带 Tooltip |
| Checkbox | 64 | 5 / 8 | 含 indeterminate |
| Select | 239 | 10 / 20 | 自绘下拉 |
| Combobox | 396 | 6 / 6 | 可搜索选择，见 `WEB-046` |
| DatePicker | 459 | 14 / 22 | ISO 日期输入与日历 |
| Dialog | 242 | 3 / 3 | 模态框，焦点锁定；confirm 也用它 |
| Menu | 251 | 1 / 1 | ReportActions 导出菜单 |
| Segmented | 81 | 1 / 1 | IntakePage |
| Tabs | 130 | 1 / 1 | IntakeReviewPage；其他页用 `.pill` 按钮 |
| MessageBar | 56 | 9 / 22 | 页内提示 |
| confirm | 181 | 24 / 39 | 二次确认，已全站使用 |
| toast | 132 | 13 / 15 | 成功提示 |
| Loading | 100 | 1 / 1 | 含 skeleton 变体；业务中仅开发 fallback |
| popover | 65 | 1 / 1 | CompareMenu；ui 内 4 处 |
| shortcuts | 154 | 0 | 快捷键注册；ui 内 confirm、Dialog、SearchBox、Tabs 使用 |
| density / viewport | 57 / 63 | main.tsx | 启动初始化；writeDensity 只有展示页调用 |
| Tooltip | 165 | 0（间接） | 由 Button、IconButton、Field、DataGrid 使用 |
| **Field / FormGrid** | 125 | 0 | 仅展示页 |
| **Input** | 144 | 0 | 仅展示页 |
| **MoneyInput** | 248 | 0 | 仅展示页；括号表示负数，与 evalAmount 规则不同 |
| **RateInput** | 224 | 0 | 仅展示页；业务用 components/ExchangeRate |
| **DataGrid** + grid/measure | 616 + 42 | 0 | 仅展示页；排序、键盘、超过 200 行虚拟化、合计行 |
| **SearchBox** | 98 | 0 | 仅展示页；内含一份未用的 useListFilter |
| **FilterBar** | 42 | 0 | 仅展示页 |
| **EmptyState / ErrorState / Panel** | 29 / 46 / 30 | 0 | 经 DataGrid 引用 |
| **Badge**（及 Doc/Alloc/Period/Active） | 70 | 0 | 仅展示页；与 components/StatusBadge 重复 |
| **AccountSelector** | 62 | 0 | 仅展示页 |
| **PartySelector** | 63 | 0 | 仅展示页 |
| **TaxCodeSelector** | 58 | 0 | 仅展示页 |
| **CurrencySelector** | 53 | 0 | 仅展示页 |

粗体合计约 1,950 行，业务代码未使用（`WEB-052`）。

## 4. web/src/components

| 组件 | 行数 | 引用文件 | 用途 |
|---|--:|--:|---|
| AppShell | 224 | 1 | 侧栏、顶栏、用户区 |
| CompanySwitcher | 157 | 1 | 切换公司，含搜索与最近使用 |
| CreateMenu | 187 | 3 | “新建”菜单；BankPage、ChequeFormPage 只引用 lastBankKey |
| GlobalSearch | 496 | 1 | 全局搜索（命令面板） |
| Combobox（旧） | 283 | 13 | 9 个运行时使用，4 个只用类型 |
| LineGrid | 377 | 4 | 可编辑录入网格：DocForm、ChequeForm、JournalEntry、Bank |
| DocForm | 393 | 2 | 发票、账单、贷项通知录入 |
| DocNumberField | 53 | 2 | 单据编号 |
| DocTax | 126 | 2 | 税额试算与覆盖 |
| ExchangeRate | 90 | 4 | useExchangeRate 与 RateField |
| DocEntries | 38 | 2 | 单据的会计分录预览（已过账） |
| AllocationPanel | 248 | 1 | 核销已有收付款 |
| StatusBadge | 29 | 2 | 单据与核销状态 |
| ChequeTag | 7 | 2 | 支票号标签 |
| ListFilter | 80 | 2 | 主数据列表筛选 |
| StatementTable | 236 | 1 | 报表树形表体 |
| CompareMenu | 120 | 1 | 报表比较列选择 |
| AgingReport | 186 | 1 | 账龄表 |
| ReportActions | 105 | 2 | 打印、导出、导出设置 |
| Highlight | 12 | 4 | 搜索命中高亮 |
| AIRecords | 99 | 1 | AI 操作记录 |
| IntakeColumns / IntakeLineEditor / IntakeOriginal | 73 / 247 / 25 | 1 / 1 / 2 | 智能录入：列映射、行编辑、原件 |
| admin/AISettings、Backups、ServerStatus、format.ts | 271 / 86 / 93 / 11 | 1 / 1 / 1 / 2 | 系统管理 |
| payroll/RunWizard | 763 | 1 | 薪资运行步骤 |
| payroll/EmployeesTab | 412 | 6 | 员工；其余 5 个文件只取类型 Say |
| payroll/ROETab、T4Tab、T4Compare、T4Slips | 291 / 233 / 210 / 103 | 1 | 政府报送 |
| payroll/RunExtras、PayStubs、RemittancesTab、FilingDetails | 212 / 142 / 127 / 68 | 1 | 工时与扣款、工资单、扣缴、申报资料 |
| payroll/filing.tsx | 36 | 3 | YearNav、IssueList |

## 5. 每个文件的控件构成

原生元素与 ui 组件对照，供迁移排期使用。

| 文件 | 行数 | useState | useEffect | button | input | 其中 date | select | table | ui/ 组件（JSX 次数）与函数 |
|---|--:|--:|--:|--:|--:|--:|--:|--:|---|
| `components/admin/AISettings.tsx` | 271 | 15 | 2 | 11 | 6 | 0 | 1 | 3 | confirm |
| `components/admin/Backups.tsx` | 86 | 4 | 1 | 2 | 0 | 0 | 0 | 1 | confirm |
| `components/admin/ServerStatus.tsx` | 93 | 2 | 1 | 0 | 0 | 0 | 0 | 1 | 无 |
| `components/AgingReport.tsx` | 186 | 5 | 1 | 2 | 0 | 0 | 0 | 1 | IconButton×3 |
| `components/AIRecords.tsx` | 99 | 5 | 1 | 2 | 0 | 0 | 0 | 2 | MessageBar×1 |
| `components/AllocationPanel.tsx` | 248 | 5 | 2 | 5 | 1 | 0 | 0 | 2 | confirm |
| `components/AppShell.tsx` | 224 | 2 | 1 | 4 | 0 | 0 | 0 | 0 | 无 |
| `components/Combobox.tsx` | 283 | 6 | 1 | 0 | 1 | 0 | 0 | 0 | 无 |
| `components/CompanySwitcher.tsx` | 157 | 5 | 5 | 1 | 1 | 0 | 1 | 0 | 无 |
| `components/CompareMenu.tsx` | 120 | 1 | 2 | 4 | 0 | 0 | 0 | 0 | usePopover |
| `components/CreateMenu.tsx` | 187 | 2 | 5 | 1 | 0 | 0 | 0 | 0 | 无 |
| `components/DocEntries.tsx` | 38 | 0 | 0 | 0 | 0 | 0 | 0 | 1 | 无 |
| `components/DocForm.tsx` | 393 | 15 | 2 | 4 | 2 | 0 | 0 | 0 | Combobox×1、DatePicker×2、Select×1、confirm、toast |
| `components/DocNumberField.tsx` | 53 | 1 | 1 | 0 | 1 | 0 | 0 | 0 | Checkbox×1 |
| `components/DocTax.tsx` | 126 | 2 | 2 | 1 | 1 | 0 | 0 | 0 | 无 |
| `components/ExchangeRate.tsx` | 90 | 2 | 1 | 1 | 1 | 0 | 0 | 0 | 无 |
| `components/GlobalSearch.tsx` | 496 | 7 | 5 | 0 | 1 | 0 | 0 | 0 | 无 |
| `components/IntakeColumns.tsx` | 73 | 4 | 0 | 2 | 1 | 0 | 2 | 1 | 无 |
| `components/IntakeLineEditor.tsx` | 247 | 12 | 2 | 15 | 8 | 0 | 0 | 3 | DatePicker×1、confirm |
| `components/LineGrid.tsx` | 377 | 1 | 1 | 1 | 1 | 0 | 1 | 2 | 无 |
| `components/ListFilter.tsx` | 80 | 0 | 1 | 1 | 1 | 0 | 0 | 0 | 无 |
| `components/payroll/EmployeesTab.tsx` | 412 | 9 | 4 | 8 | 30 | 4 | 8 | 2 | 无 |
| `components/payroll/filing.tsx` | 36 | 0 | 0 | 2 | 0 | 0 | 0 | 0 | 无 |
| `components/payroll/FilingDetails.tsx` | 68 | 1 | 1 | 1 | 1 | 0 | 1 | 0 | 无 |
| `components/payroll/PayStubs.tsx` | 142 | 2 | 1 | 2 | 0 | 0 | 1 | 2 | 无 |
| `components/payroll/RemittancesTab.tsx` | 127 | 6 | 1 | 5 | 4 | 1 | 0 | 1 | 无 |
| `components/payroll/ROETab.tsx` | 291 | 12 | 2 | 14 | 16 | 5 | 6 | 1 | confirm |
| `components/payroll/RunExtras.tsx` | 212 | 1 | 0 | 3 | 3 | 0 | 1 | 2 | 无 |
| `components/payroll/RunWizard.tsx` | 763 | 16 | 3 | 18 | 5 | 0 | 5 | 4 | confirm |
| `components/payroll/T4Compare.tsx` | 210 | 7 | 1 | 4 | 2 | 0 | 1 | 2 | confirm |
| `components/payroll/T4Slips.tsx` | 103 | 0 | 0 | 2 | 0 | 0 | 0 | 0 | 无 |
| `components/payroll/T4Tab.tsx` | 233 | 8 | 1 | 16 | 4 | 1 | 1 | 2 | 无 |
| `components/ReportActions.tsx` | 105 | 3 | 1 | 0 | 0 | 0 | 0 | 0 | Checkbox×1、Dialog×1、IconButton×2、Menu×1、Select×2 |
| `components/StatementTable.tsx` | 236 | 0 | 0 | 2 | 0 | 0 | 0 | 0 | 无 |
| `pages/AdminPage.tsx` | 236 | 10 | 1 | 4 | 6 | 1 | 0 | 2 | 无 |
| `pages/AIPage.tsx` | 167 | 4 | 1 | 3 | 2 | 0 | 0 | 2 | MessageBar×2、toast |
| `pages/BankPage.tsx` | 1003 | 36 | 6 | 19 | 19 | 3 | 2 | 2 | confirm |
| `pages/BankTransferPage.tsx` | 260 | 12 | 2 | 2 | 5 | 1 | 2 | 1 | confirm |
| `pages/ChartAccountPage.tsx` | 420 | 7 | 2 | 5 | 3 | 0 | 5 | 2 | confirm |
| `pages/ChequeDetailPage.tsx` | 127 | 4 | 1 | 1 | 0 | 0 | 0 | 1 | confirm、toast |
| `pages/ChequeFormPage.tsx` | 378 | 19 | 4 | 3 | 2 | 0 | 0 | 0 | Combobox×1、DatePicker×1、MessageBar×1、Select×2、toast |
| `pages/ChequePrintPage.tsx` | 198 | 5 | 1 | 2 | 2 | 0 | 0 | 1 | Checkbox×4、Select×2 |
| `pages/ChequesPage.tsx` | 205 | 14 | 2 | 3 | 3 | 0 | 0 | 1 | Button×3、DatePicker×1、Select×2、confirm、toast |
| `pages/CompanyPage.tsx` | 88 | 4 | 1 | 2 | 0 | 0 | 0 | 0 | 无 |
| `pages/DashboardPage.tsx` | 197 | 7 | 1 | 0 | 0 | 0 | 0 | 1 | 无 |
| `pages/DocDetailPage.tsx` | 262 | 8 | 1 | 2 | 1 | 0 | 0 | 2 | Dialog×1、confirm、toast |
| `pages/DocListPage.tsx` | 334 | 6 | 2 | 5 | 1 | 0 | 0 | 1 | Combobox×1、DatePicker×2、Select×2 |
| `pages/DocPaymentPage.tsx` | 346 | 16 | 1 | 4 | 6 | 0 | 0 | 1 | Combobox×1、DatePicker×1、Select×3、toast |
| `pages/HomePage.tsx` | 114 | 4 | 1 | 2 | 0 | 0 | 0 | 0 | 无 |
| `pages/IntakeBillPage.tsx` | 248 | 4 | 1 | 5 | 0 | 0 | 0 | 1 | MessageBar×4、confirm、toast |
| `pages/IntakeDocPage.tsx` | 42 | 2 | 1 | 0 | 0 | 0 | 0 | 0 | MessageBar×1 |
| `pages/IntakePage.tsx` | 189 | 8 | 2 | 3 | 1 | 0 | 1 | 1 | MessageBar×4、Segmented×1、confirm |
| `pages/IntakeReviewPage.tsx` | 489 | 17 | 6 | 15 | 5 | 0 | 3 | 1 | DatePicker×1、MessageBar×5、Tabs×1、confirm、toast |
| `pages/JournalDetailPage.tsx` | 222 | 8 | 1 | 4 | 1 | 0 | 0 | 1 | DatePicker×1、toast |
| `pages/JournalEntryPage.tsx` | 643 | 21 | 5 | 8 | 3 | 0 | 2 | 0 | DatePicker×2 |
| `pages/JournalPage.tsx` | 197 | 5 | 2 | 2 | 1 | 0 | 0 | 1 | Combobox×1、DatePicker×2、Select×3 |
| `pages/LoginPage.tsx` | 58 | 4 | 0 | 1 | 2 | 0 | 0 | 0 | 无 |
| `pages/MembersPage.tsx` | 143 | 6 | 1 | 2 | 1 | 0 | 2 | 1 | 无 |
| `pages/MerchantsPage.tsx` | 231 | 8 | 1 | 6 | 4 | 0 | 0 | 2 | Dialog×1、MessageBar×1、confirm、toast |
| `pages/NumberCheckPage.tsx` | 134 | 2 | 1 | 0 | 0 | 0 | 0 | 2 | 无 |
| `pages/NumberingPage.tsx` | 159 | 5 | 1 | 0 | 2 | 0 | 0 | 1 | Button×2、Checkbox×1、Select×1、toast |
| `pages/PartiesPage.tsx` | 231 | 7 | 3 | 4 | 5 | 0 | 1 | 1 | confirm |
| `pages/PayrollPage.tsx` | 290 | 13 | 2 | 4 | 5 | 3 | 2 | 1 | 无 |
| `pages/PeriodsPage.tsx` | 218 | 6 | 1 | 4 | 1 | 0 | 1 | 1 | confirm |
| `pages/ProfilePage.tsx` | 290 | 15 | 1 | 3 | 2 | 0 | 4 | 0 | DatePicker×1 |
| `pages/RatesPage.tsx` | 137 | 6 | 2 | 1 | 0 | 0 | 0 | 2 | DatePicker×2 |
| `pages/ReconcilePage.tsx` | 524 | 16 | 3 | 10 | 9 | 2 | 3 | 2 | confirm |
| `pages/ReportsHome.tsx` | 300 | 5 | 2 | 3 | 1 | 0 | 0 | 0 | 无 |
| `pages/ReportsPage.tsx` | 598 | 7 | 2 | 2 | 0 | 0 | 0 | 2 | Checkbox×1、Combobox×1、DatePicker×4、IconButton×3、Select×2 |
| `pages/RevaluationPage.tsx` | 361 | 11 | 2 | 5 | 2 | 0 | 0 | 2 | DatePicker×1、MessageBar×3、confirm、toast |
| `pages/SetupPage.tsx` | 74 | 7 | 0 | 1 | 5 | 0 | 0 | 0 | 无 |
| `pages/TaxPage.tsx` | 479 | 18 | 4 | 13 | 11 | 5 | 3 | 5 | confirm |
| **合计** | | | | **287** | **202** | **26** | **60** | **77** | **97 次 JSX** |

## 6. 无引用或多余

| 位置 | 名称 | 判断 |
|---|---|---|
| `lib/api.ts:819` | accountDetail | 无引用 |
| `lib/api.ts:1350` | listBankTransactions | 无引用 |
| `lib/fiscalYear.ts:97` | fiscalYearRange | 无引用 |
| `lib/money.ts:23,43` | sumUnits、netUnits | 无引用 |
| `ui/SearchBox.tsx` | useListFilter | 无引用，与 components/ListFilter 重复 |
| `ui/viewport.ts` | useViewport | 无引用 |
| `lib/partyLabel.ts` | accountOptions | 只被未使用的 AccountSelector 引用 |
| `pages/MembersPage.tsx` | 属性 userId | 传入但未使用 |

只在本文件内使用、不必导出：RunWizard STEPS、aging bucketOf、exportSheet toCsv / toXlsx、journal isManual、pdf pdfTextWidth、reportPeriods endOfMonth / shiftMonths、search norm / tokens、ReconcilePage nextStatementDate / lastStatementDay、density readDensity / applyDensity、popover placePopover。处理方式见 `WEB-121`。

`web/tools/cdp_diag.cjs`、`cdp_paste_fill.cjs` 是手工运行的浏览器脚本，不进产物。
