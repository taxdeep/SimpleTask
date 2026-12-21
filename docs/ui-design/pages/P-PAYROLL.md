# P-PAYROLL · 工资（工资单 / 员工 / 科目设置）

**必读最小文档集合**：[AI-IMPLEMENTATION-RULES.md](../AI-IMPLEMENTATION-RULES.md) → [02-Design-Tokens.md](../02-Design-Tokens.md) → 按所做部分选读模板：§A 列表 [templates/T-LIST.md](../templates/T-LIST.md) + [templates/T-DIALOG.md](../templates/T-DIALOG.md)；§A 工资单 [templates/T-TXN.md](../templates/T-TXN.md)（仅骨架）+ [05-Data-Grid.md](../05-Data-Grid.md) §0、§A；§B [templates/T-MASTER.md](../templates/T-MASTER.md)；§C [templates/T-SETTINGS.md](../templates/T-SETTINGS.md) → [components/02-inputs.md](../components/02-inputs.md) → [components/03-accounting-inputs.md](../components/03-accounting-inputs.md) → [components/05-document.md](../components/05-document.md) → [07-Action-System.md](../07-Action-System.md) → [09-Accounting-Display.md](../09-Accounting-Display.md) §1、§5 → 本文件。

> 本文件覆盖一个路由的四个页面。每一节内按 **§A 工资单（A1 列表 / A2 单张工资单）**、**§B 员工**、**§C 科目设置** 分小节。
> 工资计算（CPP / CPP2 / EI / 联邦税 / 省税 / 实发 / 雇主缴纳 / 应缴 CRA）**全部在后端**；界面只显示后端返回的数字，MUST NOT 在前端计算任何一项（UI-ACC-000）。

## 1. Page ID

| Page ID | 内容 | URL |
|---|---|---|
| `P-PAYROLL-RUNS` | 工资单列表 | `/c/:companyID/payroll`（`?view=runs`，缺省） |
| `P-PAYROLL-RUN` | 单张工资单（查看 / 调整 / 定稿） | `?view=runs&run=<id>` |
| `P-PAYROLL-EMPLOYEES` | 员工 | `?view=employees` |
| `P-PAYROLL-SETTINGS` | 科目设置 | `?view=settings` |

对话框：`D-PAYRUN-NEW`、`D-PAYRUN-ADD-EMP`。

## 2. 页面名称

工资（Payroll）。导航项与页面标题 `nav.payroll`。Tab 标签（现有 key）：`payroll.tab.runs`（发薪）｜`payroll.tab.employees`（员工）｜`payroll.tab.settings`（科目设置）。PageHeader 说明文字：`payroll.disclaimer` + 空格 + `payroll.adminOnly`（单行省略，C-TOOLTIP 给全文）。

## 3. 当前源文件路径

`web/src/pages/PayrollPage.tsx`：`PayrollPage`（Tab 容器）、`RunsTab`（新建表单 + 列表）、`RunDetail`（单张工资单）、`StatusTag`、`EmployeesTab`、`YTDForm`、`SettingsTab`；常量 `PROVINCES`、`FREQUENCIES`、`YTD_FIELDS`、`blankEmployee()`。路由 `/c/:companyID/payroll`（`App.tsx`）。API（`lib/api.ts`）：`listPayRuns` `getPayRun` `createPayRun` `deletePayRun` `addPayRunEmployee` `updatePayLine` `removePayLine` `payRunAction`；`listEmployees` `getEmployee` `createEmployee` `updateEmployee` `setYTDOpening`；`getPayrollSettings` `updatePayrollSettings`；错误码映射 `PAYROLL_ERRORS`。类型：`PayRun` `PayLine` `PayRunTotals` `Employee` `YTDOpening` `PayrollSettings`。

现有 Tab 只存在于组件状态；本设计写入 `?view=`（UI-LAYOUT-043）。现有「打开的工资单」显示在列表上方的同一页面；本设计改为 Tab 内的子视图并写入 `?run=`（DD-055）。

## 4. 继承的页面模板

| 页面 | 模板 | 说明 |
|---|---|---|
| P-PAYROLL-RUNS | T-LIST | 「新建」→ D-PAYRUN-NEW（T-DIALOG） |
| P-PAYROLL-RUN | T-TXN 的骨架（PageHeader / Body 内单个 C-DOCLAYOUT / ActionBar / StatusBar），但明细用 **C-DATAGRID + 行内 C-MONEY**，不是 C-EDITGRID（DD-055） | 现有交互是「改一个数 → 失焦即调用 `updatePayLine` → 后端重算整张工资单」，每行只有一个可改字段，符合 C-EDITGRID 项 3 的禁止用途 |
| P-PAYROLL-EMPLOYEES | T-MASTER | 面板内含「期初累计」子表单（DD-053） |
| P-PAYROLL-SETTINGS | T-SETTINGS | 有 ActionBar |

所在路由带 C-TABS（三个 Tab）；面板常驻挂载（C-TABS 项 5）。P-PAYROLL-RUN 是 `runs` Tab 面板内的子视图：`run` 参数存在时显示工资单，否则显示列表；二者不同时显示。

## 5. 使用的公共组件

C-PAGE、C-TABS、C-FILTERBAR、C-SEARCHBOX、C-PANEL、C-DATAGRID、C-BADGE、C-DOCLAYOUT、C-DOCHEADER（只读形态）、C-TOTALS、C-ACTIONBAR、C-FIELD、C-INPUT、C-SELECT、C-COMBOBOX、C-DATEPICKER、C-MONEY、C-CHECKBOX、C-ACCOUNT、C-DIALOG、C-CONFIRM、C-BUTTON、C-ICONBUTTON、C-TOAST、C-MESSAGEBAR、C-LOADING、C-EMPTY、C-ERROR、C-TOOLTIP。

## 6. 页面结构示意图

### A1 · P-PAYROLL-RUNS

```
┌ PageHeader：工资   按 CRA T4127 公式（选项 1）计算；… 仅管理员…  [+ 新建工资单] ┐
├ Tabs：[发薪] 员工  科目设置 ───────────────────────────────────────────────────┤
├ Toolbar：[🔍 搜索发薪日、期间、备注…  ]                               共 24 条  ┤
├ MessageBar ───────────────────────────────────────────────────────────────────┤
│ ┌ Panel padding=none fill ───────────────────────────────────────────────────┐│
│ │ 发薪日     │ 期间                    │ 发薪频率│人数│   应发  │   实发  │应缴 CRA│状态  ││
│ │ 2026-12-18 │ 2026-12-01 – 2026-12-14 │ 每两周  │  3 │9,000.00│6,800.00│3,100.00│[草稿]││
│ │ 2026-12-04 │ 2026-11-17 – 2026-11-30 │ 每两周  │  3 │9,000.00│6,800.00│3,100.00│[已定稿]│
│ └────────────────────────────────────────────────────────────────────────────┘│
├ StatusBar：共 24 条                                         CAD · FY2026 · v   ┤
```

### A2 · P-PAYROLL-RUN

```
┌ PageHeader：工资 ─────────────────────────────────────────────────────────────┐
├ Tabs：[发薪] 员工  科目设置 ───────────────────────────────────────────────────┤
├ Toolbar：[← 工资单]  发薪日 2026-12-18 [草稿]                                  ┤
├ MessageBar ───────────────────────────────────────────────────────────────────┤
│ ┌ DocumentLayout ────────────────────────────────────────────────────────────┐│
│ │ 发薪日      期间开始     期间结束     发薪频率   备注               （只读）││
│ │ 2026-12-18  2026-12-01   2026-12-14   每两周     12 月上半月                ││
│ ├────────────────────────────────────────────────────────────────────────────┤│
│ │ 员工            │省份│ 工时 │    应发 │  CPP │ CPP2│   EI │联邦税│ 省税│   实发 │雇主缴纳│   ││
│ │ E001 · 王 小明  │ ON │  —   │[3,000.00]│150.00│ 0.00│ 49.20│320.00│160.00│2,320.80│ 218.88│移出││
│ │ E002 · Li Hua   │ BC │[80.00]│ 2,400.00│118.00│ 0.00│ 39.36│240.00│ 96.00│1,906.64│ 173.10│移出││
│ │ 合计 (2)        │    │      │ 5,400.00│268.00│ 0.00│ 88.56│560.00│256.00│4,227.44│ 391.98│   ││
│ ├────────────────────────────────────────────────────────────────────────────┤│
│ │ 扣缴表版本：T4127 122nd · 已过账凭证 ✓              应发       5,400.00     ││
│ │                                                     实发       4,227.44     ││
│ │                                                     雇主缴纳     391.98     ││
│ │                                                     应缴 CRA   1,564.54 CAD ││
│ └────────────────────────────────────────────────────────────────────────────┘│
├ ActionBar：[删除草稿][撤销定稿]            [关闭][加入员工…][重新计算][定稿并过账] ┤
├ StatusBar：共 2 人                                           CAD · FY2026 · v   ┤
```

### B · P-PAYROLL-EMPLOYEES

```
├ Tabs：发薪 [员工] 科目设置 ───────────────────────────────── [+ 新增员工]（PageHeader）
├ Toolbar：[🔍 搜索编号、姓名、省份…  ]                               共 12 条  ┤
│ ┌ 列表 Panel (flex) ─────────────────────────────────┐ ┌ 编辑面板 360 ──────┐│
│ │ 编号│员工     │省份│发薪频率│计薪方式│年薪/时薪 │入职日期  │状态│ │ 王 小明          [X]││
│ │ E001│王 小明  │ ON │每两周  │年薪制  │78,000.00 │2025-03-01│    │ │ 编号*     邮箱      ││
│ │ E009│Old Joe  │ BC │每月    │时薪制  │    30.00 │2022-01-10│[离职]│ │ 名*       姓*       ││
│ │ …                                                   │ │ 工作省份* 发薪频率* ││
│ │                                                     │ │ 计薪方式*           ││
│ │                                                     │ │ 年薪 / 时薪 / 默认工时││
│ │                                                     │ │ TD1 联邦 / TD1 省   ││
│ │                                                     │ │ 安省受抚养人数      ││
│ │                                                     │ │ ☐ 免缴 CPP ☐ 免缴 EI ││
│ │                                                     │ │ 入职日期* 离职日期  ││
│ │                                                     │ │ ── 期初累计 ──      ││
│ │                                                     │ │ 年度 + 8 个金额     ││
│ │                                                     │ │ [保存期初累计]      ││
│ │                                                     │ │ ─────────────────── ││
│ │                                                     │ │       [取消] [保存] ││
│ └─────────────────────────────────────────────────────┘ └────────────────────┘│
```

### C · P-PAYROLL-SETTINGS

```
├ Tabs：发薪  员工 [科目设置] ──────────────────────────────────────────────────┤
│ ┌ Panel「科目设置」(max 720) ────────────────────────────────────────────────┐│
│ │ 定稿时：借 工资费用 + 雇主缴纳；贷 应缴 CRA + 应付工资。…（说明，muted）    ││
│ │ 工资费用科目 *         [6100 · 工资费用          ▾]                         ││
│ │ 雇主缴纳费用科目 *     [6110 · 雇主缴纳          ▾]                         ││
│ │ 应缴 CRA 款项科目 *    [2300 · 应缴 CRA          ▾]                         ││
│ │ 应付工资科目 *         [2310 · 应付工资          ▾]                         ││
│ │ 已内置的 CRA T4127 扣缴表：122nd · 123rd · 124th （只读文字）               ││
│ └────────────────────────────────────────────────────────────────────────────┘│
├ ActionBar：        有未保存的更改                          [取消] [保存]      ┤
```

## 7. 布局及尺寸

- **A1**：同 T-LIST §1–§2。
- **A2**：Toolbar 左侧为 `返回` 按钮（`ghost` + `ArrowLeft`，文案 `payroll.runs`）+ 标题文字（`payroll.payDate` + 日期，`--text-md`）+ 状态徽标；Body 内一个 C-DOCLAYOUT：单据头为只读摘要（C-DOCHEADER `readOnly`，5 个字段，≥ 1280 宽 1 行）；明细为 C-DATAGRID（竖线按 C-DATAGRID 规则：无）；Footer 左侧一行说明文字、右侧 C-TOTALS（4 行，恒定）。
- **B**：同 T-MASTER §1–§2。面板内成对字段：编号 + 邮箱；名 + 姓；工作省份 + 发薪频率；年薪（单独一行）；时薪 + 每期默认工时；TD1 联邦 + TD1 省；入职日期 + 离职日期。期初累计区：标题 `h3`（`payroll.ytdTitle`，上方 1px `--color-border` 分隔 + `--space-3`），说明 `payroll.ytdHint`，年度单独一行，其后 8 个金额两两并排。
- **C**：同 T-SETTINGS §1–§2，一个 C-PANEL。现有 `YTDForm` 上的内联样式 `style={{ marginTop: 24, borderTop: …, paddingTop: 12 }}` 删除。

## 8. 字段定义表

### A1 · D-PAYRUN-NEW（新建工资单，`sm`；取代现有 `RunsTab` 顶部的新建表单）

| 字段名称 | 所属区域 | 顺序 | 控件类型 | 宽度 | 对齐 | 默认值来源 | 必填 | 可编辑 | Tab 序 | 验证规则来源 |
|---|---|---|---|---|---|---|---|---|---|---|
| `payroll.frequency` 发薪频率 | 对话框 | 1 | C-SELECT，选项 `FREQUENCIES = [52, 26, 24, 12]`，label `payroll.freq.<值>` | lg | 左 | `26`（现有 `freq` 初值） | 是 | 是 | 1 | 无 |
| `payroll.periodStart` 期间开始 | 对话框 | 2 | C-DATEPICKER | md | 左 | `''` | 是 | 是 | 2 | 现有 HTML `required` → 空 / 非法 → `payroll.err.dateRequired` |
| `payroll.periodEnd` 期间结束 | 对话框 | 3 | C-DATEPICKER | md | 左 | `''` | 是 | 是 | 3 | 同上；不做「晚于开始」的前端校验（现有无；后端裁决） |
| `payroll.payDate` 发薪日 | 对话框 | 4 | C-DATEPICKER | md | 左 | `todayStr()`（现有） | 是 | 是 | 4 | 同上；该年份无扣缴表 → 后端 `run.no_rates` |
| `payroll.memo` 备注 | 对话框 | 5 | C-INPUT（`maxLength=200`） | fill | 左 | `''` | 否 | 是 | 5 | 无 |

A1 Toolbar：C-SEARCHBOX（DD-058；placeholder `payroll.runs.searchPh`；`?q=`；`rank(runs, q, r => [r.pay_date, r.period_start, r.period_end, r.memo, t('payroll.status.'+r.status)])`）。现有列表没有筛选，这是 T-LIST 的标准配置（UI-TPL-LIST-002）。

### A2 · 工资单摘要（全部只读，来自 `run`）

| 字段名称 | 所属区域 | 顺序 | 控件类型 | 宽度 | 对齐 | 默认值来源 | 必填 | 可编辑 | Tab 序 | 验证规则来源 |
|---|---|---|---|---|---|---|---|---|---|---|
| `payroll.payDate` 发薪日 | 单据头 | 1 | C-INPUT Read-only | md | 左 | `run.pay_date` | — | 否 | 1 | — |
| `payroll.periodStart` 期间开始 | 单据头 | 2 | C-INPUT Read-only | md | 左 | `run.period_start` | — | 否 | 2 | — |
| `payroll.periodEnd` 期间结束 | 单据头 | 3 | C-INPUT Read-only | md | 左 | `run.period_end` | — | 否 | 3 | — |
| `payroll.frequency` 发薪频率 | 单据头 | 4 | C-INPUT Read-only | sm | 左 | `t('payroll.freq.'+run.pay_frequency)` | — | 否 | 4 | — |
| `payroll.memo` 备注 | 单据头 | 5 | C-INPUT Read-only | fill | 左 | `run.memo`（空 → 空白） | — | 否 | 5 | — |

工资单创建后其日期、频率、备注不可修改（现有无此接口）。

### A2 · D-PAYRUN-ADD-EMP（加入员工，`sm`；取代现有「下拉 + 加入员工」）

| 字段名称 | 所属区域 | 顺序 | 控件类型 | 宽度 | 对齐 | 默认值来源 | 必填 | 可编辑 | Tab 序 | 验证规则来源 |
|---|---|---|---|---|---|---|---|---|---|---|
| `payroll.employee` 员工 | 对话框 | 1 | C-COMBOBOX（`required`）；选项 = 现有 `addable`（`status === 'active'` 且 `pay_frequency === run.pay_frequency` 且不在本单中），`value = e.id`，label `{employee_no} · {first_name} {last_name}`，hint = 省份 | fill | 左 | `''` | 是 | 是 | 1 | 空 → `payroll.err.pickEmployee`；后端 `run.frequency_mismatch` / `run.duplicate_employee` |

### B · 员工编辑面板（表单状态 = 现有 `form: Partial<Employee>`，初值 `blankEmployee()`）

| 字段名称 | 所属区域 | 顺序 | 控件类型 | 宽度 | 对齐 | 默认值来源 | 必填 | 可编辑 | Tab 序 | 验证规则来源 |
|---|---|---|---|---|---|---|---|---|---|---|
| `payroll.empNo` 编号 | 面板（成对左） | 1 | C-INPUT（`maxLength=20`） | 半宽 | 左 | `''` | 是 | 是 | 1 | 现有 `required` → `employee.number_required` 的文案；重复 → 后端 `employee.duplicate_number` |
| `payroll.email` 邮箱 | 面板（成对右） | 2 | C-INPUT `type="email"` | 半宽 | 左 | `''` | 否 | 是 | 2 | 非空且格式不符 → `party.err.email`（复用） |
| `payroll.firstName` 名 | 面板（成对左） | 3 | C-INPUT（`maxLength=60`） | 半宽 | 左 | `''` | 是 | 是 | 3 | 现有 `required`；后端 `employee.name_required` |
| `payroll.lastName` 姓 | 面板（成对右） | 4 | C-INPUT（`maxLength=60`） | 半宽 | 左 | `''` | 是 | 是 | 4 | 同上 |
| `payroll.province` 工作省份 | 面板（成对左） | 5 | C-SELECT，选项 `PROVINCES`（12 项，不含 QC）；`hint` = `payroll.quebecNote` | 半宽 | 左 | `'ON'` | 是 | 是 | 5 | 后端 `employee.quebec_unsupported` |
| `payroll.frequency` 发薪频率 | 面板（成对右） | 6 | C-SELECT，`FREQUENCIES` | 半宽 | 左 | `26` | 是 | 是 | 6 | 无 |
| `payroll.payType` 计薪方式 | 面板 | 7 | C-SELECT：`salary` → `payroll.salary`，`hourly` → `payroll.hourly` | fill | 左 | `'salary'` | 是 | 是 | 7 | 无 |
| `payroll.annualSalary` 年薪 | 面板 | 8 | C-MONEY（`maxDecimals=2`） | fill | 右 | `''` | `pay_type === 'salary'` 时必填 | `salary` 时可编辑；`hourly` 时 **Disabled**（DD-054） | 8 | 现有条件 `required`；后端 `employee.bad_salary` |
| `payroll.hourlyRate` 时薪 | 面板（成对左） | 9 | C-MONEY（`maxDecimals=4`） | 半宽 | 右 | `''` | `hourly` 时必填 | `hourly` 时可编辑；否则 Disabled | 9 | 现有条件 `required`；后端 `employee.bad_rate` |
| `payroll.defaultHours` 每期默认工时 | 面板（成对右） | 10 | C-MONEY（`minDecimals=0 maxDecimals=2`，数量格式 UI-ACC-005） | 半宽 | 右 | `''` | 否 | `hourly` 时可编辑；否则 Disabled | 10 | 无 |
| `payroll.fedClaim` TD1 联邦申报额 | 面板（成对左） | 11 | C-MONEY；placeholder `payroll.claimDefault`；`hint` = `payroll.claimHint`（两字段共用一条，置于该行下） | 半宽 | 右 | `null`（显示为空） | 否 | 是 | 11 | 空 → 提交 `null`（现有 `=== '' ? null`） |
| `payroll.provClaim` TD1 省申报额 | 面板（成对右） | 12 | C-MONEY；placeholder `payroll.claimDefault` | 半宽 | 右 | `null` | 否 | 是 | 12 | 同上 |
| `payroll.dependants` 安省受抚养人数 | 面板 | 13 | C-INPUT `type="int"`（非负） | xs | 右 | `0` | 否 | `province === 'ON'` 时可编辑；否则 Disabled（DD-054；现有为条件渲染） | 13 | 现有 `min={0}`；空 → `0` |
| `payroll.cppExempt` 免缴 CPP | 面板（成对左） | 14 | C-CHECKBOX | — | 左 | `false` | — | 是 | 14 | 无 |
| `payroll.eiExempt` 免缴 EI | 面板（成对右） | 15 | C-CHECKBOX | — | 左 | `false` | — | 是 | 15 | 无 |
| `payroll.hireDate` 入职日期 | 面板（成对左） | 16 | C-DATEPICKER | 半宽 | 左 | `todayStr()` | 是 | 是 | 16 | 现有 `required`；后端 `employee.bad_hire_date` |
| `payroll.termDate` 离职日期 | 面板（成对右） | 17 | C-DATEPICKER | 半宽 | 左 | `''` | 否 | 是 | 17 | 后端 `employee.bad_termination_date` |

期初累计子表单（仅 `edit` 态渲染；状态 = 现有 `ytd: YTDOpening`；独立保存）：

| 字段名称 | 所属区域 | 顺序 | 控件类型 | 宽度 | 对齐 | 默认值来源 | 必填 | 可编辑 | Tab 序 | 验证规则来源 |
|---|---|---|---|---|---|---|---|---|---|---|
| `payroll.taxYear` 年度 | 期初累计 | 1 | C-INPUT `type="int"`（`maxLength=4`） | sm | 右 | 当前日历年 `Number(todayStr().slice(0,4))`；改变年度时整组重置为该年已有记录或全 0（现有 `blank(y)`） | 是 | 是 | 18 | 4 位整数，否则 `period.openYearBad`（复用） |
| `payroll.gross` 应发 | 期初累计 | 2 | C-MONEY | 半宽 | 右 | `employee.ytd_openings` 中该年记录，否则 `'0'` | 否 | 是 | 19 | 空 → 按 `'0'` 提交；后端 `ytd.locked` |
| `payroll.pensionable` 养老金计缴收入 | 期初累计 | 3 | C-MONEY | 半宽 | 右 | 同上 | 否 | 是 | 20 | 同上 |
| `payroll.insurable` EI 计缴收入 | 期初累计 | 4 | C-MONEY | 半宽 | 右 | 同上 | 否 | 是 | 21 | 同上 |
| `payroll.cpp` CPP | 期初累计 | 5 | C-MONEY | 半宽 | 右 | 同上 | 否 | 是 | 22 | 同上 |
| `payroll.cpp2` CPP2 | 期初累计 | 6 | C-MONEY | 半宽 | 右 | 同上 | 否 | 是 | 23 | 同上 |
| `payroll.ei` EI | 期初累计 | 7 | C-MONEY | 半宽 | 右 | 同上 | 否 | 是 | 24 | 同上 |
| `payroll.fedTax` 联邦税 | 期初累计 | 8 | C-MONEY | 半宽 | 右 | 同上 | 否 | 是 | 25 | 同上 |
| `payroll.provTax` 省税 | 期初累计 | 9 | C-MONEY | 半宽 | 右 | 同上 | 否 | 是 | 26 | 同上 |

B Toolbar：C-SEARCHBOX（placeholder `payroll.emp.searchPh`；`rank(list, q, e => [e.employee_no, e.first_name, e.last_name, e.email, e.province])`）。

### C · 科目设置（状态 = 现有 `s: PayrollSettings`）

| 字段名称 | 所属区域 | 顺序 | 控件类型 | 宽度 | 对齐 | 默认值来源 | 必填 | 可编辑 | Tab 序 | 验证规则来源 |
|---|---|---|---|---|---|---|---|---|---|---|
| `payroll.wagesAcct` 工资费用科目 | 设置面板 | 1 | C-ACCOUNT（`required`）；选项来自 `listChartAccounts(companyID)` 中 `is_active && is_postable` 的科目，`value = code`，label `代码 · 名称` | xl | 左 | `s.wages_expense_account` | 是 | 是 | 1 | 现有 `required`；后端 `settings.bad_account` / `settings.account_not_found` |
| `payroll.employerAcct` 雇主缴纳费用科目 | 设置面板 | 2 | 同上 | xl | 左 | `s.employer_expense_account` | 是 | 是 | 2 | 同上 |
| `payroll.remitAcct` 应缴 CRA 款项科目 | 设置面板 | 3 | 同上 | xl | 左 | `s.remittance_payable_account` | 是 | 是 | 3 | 同上 |
| `payroll.netAcct` 应付工资科目 | 设置面板 | 4 | 同上 | xl | 左 | `s.net_pay_payable_account` | 是 | 是 | 4 | 同上 |

| 编号 | 级别 | 规则 |
|---|---|---|
| UI-PAGE-PAYROLL-001 | MUST | 科目设置的四个字段由现有的「手输科目代码」改为 C-ACCOUNT。提交值仍是科目代码字符串，`updatePayrollSettings(companyID, s)` 的请求体不变（整个 `s` 对象，含 `version` 与 `editions`）。前端**不**按类型（费用 / 负债）或是否控制科目过滤选项 —— 这些规则由后端裁决（`settings.bad_account`）；只过滤掉停用与不可过账的科目。科目列表加载失败时选择器按 C-COMBOBOX 项 11 显示错误行，已保存的代码仍原样显示（UI-SEL-003）。 |
| UI-PAGE-PAYROLL-002 | MUST | 面板顶部说明 `payroll.settingsHint`；底部只读文字 `payroll.editions` + `: ` + `s.editions.join(' · ')`（`--text-sm` `--color-text-muted`）。 |

### 新增文案

| key | 中文 | English |
|---|---|---|
| `payroll.runs.searchPh` | 搜索发薪日、期间、备注 | Search pay date, period, memo |
| `payroll.emp.searchPh` | 搜索编号、姓名、省份 | Search number, name, province |
| `payroll.err.dateRequired` | 请填写有效日期 | Enter a valid date |
| `payroll.err.pickEmployee` | 请选择员工 | Select an employee |
| `payroll.addEmployee.none` | 没有可加入的员工（需在职且发薪频率相同） | No employees to add (must be active and on the same pay frequency) |
| `payroll.reason.finalized` | 工资单已定稿 | The pay run is finalized |
| `payroll.reason.draft` | 工资单尚未定稿 | The pay run is not finalized |
| `payroll.reason.empty` | 工资单中没有员工 | The pay run has no employees |
| `payroll.toast.created` | 工资单已创建并计算 · 发薪日 {date} | Pay run created and calculated · Pay date {date} |
| `payroll.toast.finalized` | 工资单 {date} 已定稿并过账 | Pay run {date} finalized and posted |
| `payroll.toast.reopened` | 工资单 {date} 已撤销定稿 | Pay run {date} reopened |
| `payroll.toast.deleted` | 草稿工资单 {date} 已删除 | Draft pay run {date} deleted |
| `payroll.toast.recalculated` | 已重新计算 | Recalculated |
| `payroll.toast.empSaved` | 员工 {name} 已保存 | Employee {name} saved |
| `payroll.toast.ytdSaved` | {year} 年期初累计已保存 | Opening year-to-date for {year} saved |
| `payroll.count.people` | 共 {n} 人 | {n} employees |
| `payroll.rowActions` | 操作 | Actions |
| `payroll.finalize.body` | 定稿后将按科目设置生成记账凭证。 | Finalizing posts a journal entry using the account settings. |
| `payroll.reopen.body` | 将冲销该工资单已生成的凭证；只能撤销最近一次定稿的工资单。 | This reverses its journal entry. Only the most recently finalized pay run can be reopened. |

现有源码中写死的文字：成功提示的 `' ✓'` 拼接（`payroll.saved + ' ✓'`、`payroll.status.finalized + ' ✓'`、`payroll.reopen + ' ✓'`）；`RunDetail` 里用 `·`、`–` 拼接的标题；除此之外本文件已全部走 i18n。

## 9. 表格列定义表

### A1 · 工资单列表（C-DATAGRID，行类型 `PayRun`，`rowKey = r.id`；默认排序 = 后端返回顺序；`onRowActivate` = 打开该工资单）

| 列名称 | 顺序 | 默认宽 | 最小宽 | 最大宽 | 自适应 | 数据类型 | 编辑方式 | 对齐 | 数字格式 | 冻结 | 可见性 |
|---|---|---|---|---|---|---|---|---|---|---|---|
| `payroll.payDate` 发薪日 | 1 | 104 | 104 | 104 | 固定 | `link`（点击 = 打开），sortable | 只读 | 左 | UI-ACC-050 | 左（横向滚动时） | 始终 |
| `payroll.period` 期间 | 2 | — | 200 | — | flex | `text`：`{period_start} – {period_end}` | 只读 | 左 | — | — | 始终 |
| `payroll.frequency` 发薪频率 | 3 | 96 | 96 | 96 | 固定 | `text`（`payroll.freq.*`） | 只读 | 左 | — | — | 宽 < 1280 时隐藏 |
| `payroll.employees` 人数 | 4 | 64 | 64 | 64 | 固定 | `int`（`r.totals.employees`） | 只读 | 右 | — | — | 始终 |
| `payroll.gross` 应发 | 5 | 120 | 120 | — | 金额自适应 | `money`（`r.totals.gross`） | 只读 | 右 | UI-ACC-001 | — | 始终 |
| `payroll.net` 实发 | 6 | 120 | 120 | — | 金额自适应 | `money`（`r.totals.net`） | 只读 | 右 | UI-ACC-001 | — | 始终 |
| `payroll.remittance` 应缴 CRA | 7 | 120 | 120 | — | 金额自适应 | `money`（`r.totals.remittance`） | 只读 | 右 | UI-ACC-001 | — | 始终 |
| `payroll.status` 状态 | 8 | 88 | 88 | 88 | 固定 | `badge`：`draft` → warning、`finalized` → success；文案 `payroll.status.*`（UI-ACC-040） | 只读 | 左 | — | — | 始终 |

无合计行、无行操作列。

### A2 · 工资单明细（C-DATAGRID，行类型 `PayLine`，`rowKey = l.id`；排序 = 后端返回顺序，不可排序）

| 列名称 | 顺序 | 默认宽 | 最小宽 | 最大宽 | 自适应 | 数据类型 | 编辑方式 | 对齐 | 数字格式 | 冻结 | 可见性 |
|---|---|---|---|---|---|---|---|---|---|---|---|
| `payroll.employee` 员工 | 1 | — | 180 | — | flex | `text`：`{employee_no} · {employee_name}`；Tooltip 追加该行 `edition`（现有 `title={l.edition}`） | 只读 | 左 | — | 左 | 始终 |
| `payroll.province` 省份 | 2 | 64 | 64 | 64 | 固定 | `code` | 只读 | 左 | — | — | 始终 |
| `payroll.hours` 工时 | 3 | 72 | 72 | 72 | 固定 | `qty` | `draft` 且 `pay_type === 'hourly'`：行内 C-MONEY（`minDecimals=0 maxDecimals=2`）；`hourly` 且非草稿：只读显示 `l.hours`；`salary`：`—`（UI-ACC-003 ③） | 右 | UI-ACC-005 | — | 始终 |
| `payroll.gross` 应发 | 4 | 112 | 112 | — | 金额自适应 | `money` | `draft` 且 `pay_type === 'salary'`：行内 C-MONEY；其余只读 | 右 | UI-ACC-001 | — | 始终 |
| `payroll.cpp` CPP | 5 | 88 | 88 | — | 金额自适应 | `money` | 只读（后端计算） | 右 | UI-ACC-001 | — | 始终 |
| `payroll.cpp2` CPP2 | 6 | 88 | 88 | — | 金额自适应 | `money` | 只读 | 右 | UI-ACC-001 | — | 始终 |
| `payroll.ei` EI | 7 | 88 | 88 | — | 金额自适应 | `money` | 只读 | 右 | UI-ACC-001 | — | 始终 |
| `payroll.fedTax` 联邦税 | 8 | 96 | 96 | — | 金额自适应 | `money` | 只读 | 右 | UI-ACC-001 | — | 始终 |
| `payroll.provTax` 省税 | 9 | 96 | 96 | — | 金额自适应 | `money` | 只读 | 右 | UI-ACC-001 | — | 始终 |
| `payroll.net` 实发 | 10 | 112 | 112 | — | 金额自适应 | `money`，字重 600（现有 `<b>`） | 只读 | 右 | UI-ACC-001 | — | 始终 |
| `payroll.employerCost` 雇主缴纳 | 11 | 104 | 104 | — | 金额自适应 | `money`：`employer_cpp + employer_cpp2 + employer_ei`（现有 `employer(l)`，`toUnits` 相加） | 只读 | 右 | UI-ACC-001 | — | 始终 |
| `payroll.rowActions` 操作 | 12 | 56 | 56 | 56 | 固定 | `actions`：`link` 按钮 `payroll.remove`（`--color-error`） | — | 中 | — | 右 | 始终（非草稿时按钮 Disabled，UI-GRID-021） |

合计行（`<tfoot>`，沿用现有算法）：第 1 列 `{payroll.total} ({lines.length})`；应发、CPP、CPP2、EI、联邦税、省税、实发 = 各行之和（`toUnits` 累加，现有 `sum()`）；雇主缴纳 = `run.totals.employer_cost`（后端值，现有）；工时列为空。

C-TOTALS（Footer 右；全部取后端 `run.totals`）：`payroll.gross` 应发 = `totals.gross`；`payroll.net` 实发 = `totals.net`；`payroll.employerCost` 雇主缴纳 = `totals.employer_cost`；`payroll.remittance` 应缴 CRA = `totals.remittance`（`grand`）+ 币种 `CAD`（工资固定以 CAD 过账，后端 `run.currency`；此处的 `CAD` 取账套本位币显示）。
Footer 左：`{payroll.edition}: {lines[0].edition}`（有行时）；`run.gl_entry_id` 非空时追加 ` · {payroll.glEntry}` + `CheckCircle2` 图标（取代现有的 `✓` 字符）。

| 编号 | 级别 | 规则 |
|---|---|---|
| UI-PAGE-PAYROLL-003 | MUST | 行内编辑的提交时机与现有一致：失焦或 `Enter` 时，若 `toUnits(新值) !== toUnits(原值)` 则调用 `updatePayLine(companyID, run.id, l.id, { hours: v })` 或 `{ gross: v }`（`v` 为去掉千分位的字符串，C-MONEY 的输出即满足现有 `value.replace(/,/g, '')`）；相等则不请求。C-MONEY 判为 Invalid 的输入不提交。 |
| UI-PAGE-PAYROLL-004 | MUST | 请求期间：表格顶部 C-LOADING `bar`；所有行内输入与 ActionBar 按钮 Disabled（现有 `busy`）；返回的 `PayRun` 整体替换当前数据（所有计算列随之更新），Current 行、滚动位置保持；焦点按 `Enter` → 下一行的可编辑输入、`Tab` → 下一个可聚焦元素（数据替换后恢复到该目标）。失败：该输入还原为原值，MessageBar 显示映射文案（如 `run.negative_net`）。 |
| UI-PAGE-PAYROLL-005 | MUST | 行内输入的键盘：`↑` `↓` 在各行的可编辑输入之间移动（跳过无输入的行）；`Esc` 还原为原值。 |
| UI-PAGE-PAYROLL-006 | MUST | A2 最小列宽之和 = 180+64+72+112+88×3+96×2+112+104+56 = 1156px。可用宽度不足时（1280 宽且 Rail 展开：1080px；1024 宽：952px）表格横向滚动，「员工」列固定在左、「操作」列固定在右（UI-GRID-011）。金额列 MUST NOT 隐藏。 |

### B · 员工列表（C-DATAGRID，行类型 `Employee`，`rowKey = e.id`，`rowMuted = e.status === 'terminated'`；默认排序 = 后端返回顺序）

| 列名称 | 顺序 | 默认宽 | 最小宽 | 最大宽 | 自适应 | 数据类型 | 编辑方式 | 对齐 | 数字格式 | 冻结 | 可见性 |
|---|---|---|---|---|---|---|---|---|---|---|---|
| `payroll.empNo` 编号 | 1 | 80 | 80 | 80 | 固定 | `code`，sortable | 只读 | 左 | — | 左（横向滚动时） | 始终 |
| `payroll.employee` 员工 | 2 | — | 160 | — | flex | `text`：`{first_name} {last_name}`，sortable | 只读 | 左 | — | — | 始终 |
| `payroll.province` 省份 | 3 | 64 | 64 | 64 | 固定 | `code` | 只读 | 左 | — | — | 始终 |
| `payroll.frequency` 发薪频率 | 4 | 96 | 96 | 96 | 固定 | `text` | 只读 | 左 | — | — | 宽 < 1440 时隐藏 |
| `payroll.payType` 计薪方式 | 5 | 88 | 88 | 88 | 固定 | `text`（`payroll.salary` / `payroll.hourly`） | 只读 | 左 | — | — | 始终 |
| `{payroll.annualSalary} / {payroll.hourlyRate}` 年薪 / 时薪 | 6 | 128 | 128 | — | 金额自适应 | `money`：`salary` → `annual_salary`，`hourly` → `hourly_rate`（现有） | 只读 | 右 | UI-ACC-001 | — | 始终 |
| `payroll.hireDate` 入职日期 | 7 | 104 | 104 | 104 | 固定 | `date` | 只读 | 左 | UI-ACC-050 | — | 宽 < 1440 时隐藏 |
| `payroll.status` 状态 | 8 | 80 | 80 | 80 | 固定 | `badge`：`terminated` → neutral `payroll.terminated`；`active` → 不显示徽标（UI-ACC-040「主数据启用不显示徽标」；现有界面对在职显示绿色徽标） | 只读 | 左 | — | — | 始终 |

### C

不适用（无表格）。

## 10. 按钮定义表

### A1 · P-PAYROLL-RUNS

| 按钮 | 位置 | 变体 | 文案 key | 快捷键 | 可用条件 | 确认 | 操作后 |
|---|---|---|---|---|---|---|---|
| 新建工资单 | PageHeader 右（仅 `runs` Tab 且处于列表子视图时渲染） | primary + `Plus` | `payroll.newRun` | `Alt+N` | 始终 | — | 打开 D-PAYRUN-NEW |
| 创建并计算 | D-PAYRUN-NEW 底栏 | primary | `payroll.create` | `Enter` / `Ctrl+Enter` | 非提交中 | 无 | `createPayRun(companyID, { pay_frequency, period_start, period_end, pay_date, memo })`（与现有一致）→ 关闭对话框，Toast `payroll.toast.created`，列表刷新，**进入该工资单**（`?run=<id>`；现有 `setOpen(r)`） |
| 打开（行） | 列表「发薪日」单元格 / 行 `Enter` / 双击 | link | — | `Enter` | 始终 | 无 | `getPayRun(companyID, r.id)` → A2 |

### A2 · P-PAYROLL-RUN

按 UI-BUTTON-033，草稿与已定稿两种状态下 ActionBar 渲染**同一组**按钮，不可用者 Disabled（DD-057）：

| 按钮 | 位置 | 变体 | 文案 key | 快捷键 | 可用条件（否则 Disabled + 原因） | 确认（07 §5） | 操作后 |
|---|---|---|---|---|---|---|---|
| 返回 | Toolbar 左 | ghost + `ArrowLeft` | `payroll.runs` | `Esc`（无打开的弹层 / 编辑时） | 始终 | 无 | 回到 A1（去掉 `run` 参数），Current 行 = 刚才的工资单 |
| 删除草稿 | ActionBar 左组 | danger-ghost + `Trash2` | `payroll.delete` | — | `draft`；否则 `payroll.reason.finalized` | C-CONFIRM：标题 `payroll.deleteConfirm`，确认按钮 `payroll.delete`，danger | `deletePayRun(companyID, run.id)` → Toast `payroll.toast.deleted`，回到 A1 并刷新 |
| 撤销定稿 | ActionBar 左组 | danger-ghost + `Undo2` | `payroll.reopen` | — | `finalized`；否则 `payroll.reason.draft` | C-CONFIRM：标题 `payroll.reopenConfirm`，正文 `payroll.reopen.body`，确认按钮 `payroll.reopen`，danger | `payRunAction(…, 'reopen')` → Toast `payroll.toast.reopened`；数据替换（状态变为草稿） |
| 关闭 | ActionBar 右组最左 | secondary | `payroll.close` | — | 始终 | 无 | 同「返回」 |
| 加入员工… | ActionBar 右组 | secondary | `payroll.addEmployee` | — | `draft` 且 `addable.length > 0`；否则 `payroll.reason.finalized` 或 `payroll.addEmployee.none` | —（打开 D-PAYRUN-ADD-EMP） | — |
| 加入员工（对话框主操作） | D-PAYRUN-ADD-EMP 底栏 | primary | `payroll.addEmployee` | `Enter` / `Ctrl+Enter` | — | 无 | `addPayRunEmployee(companyID, run.id, employeeID)` → 关闭，数据替换 |
| 重新计算 | ActionBar 右组 | secondary | `payroll.recalc` | — | `draft`；否则 `payroll.reason.finalized` | 无 | `payRunAction(…, 'calculate')` → Toast `payroll.toast.recalculated`；数据替换 |
| 定稿并过账 | ActionBar 右组最右 | primary | `payroll.finalize` | `Ctrl+Enter` | `draft` 且 `lines.length > 0`；否则 `payroll.reason.finalized` / `payroll.reason.empty`（UI-BUTTON-021 ③ 的状态性前提，沿用现有 `disabled`） | C-CONFIRM：标题 `payroll.finalizeConfirm`，正文 `payroll.finalize.body`，确认按钮 `payroll.finalize`，非 danger | `payRunAction(…, 'finalize')` → Toast `payroll.toast.finalized`；数据替换（状态变为已定稿，出现「已过账凭证」） |
| 移出 | 表格行内 | link（error 色） | `payroll.remove` | — | `draft`；否则 Disabled | 无（现有无确认；可重新加入） | `removePayLine(companyID, run.id, l.id)` → 数据替换 |

ActionBar 提示区：`draft` → `ui.action.hintFinalize`（「Ctrl+Enter 定稿并过账」，新增 key）；`finalized` → 空。本页没有「保存」：每次修改即时生效（现有行为），因此没有脏状态与放弃确认。

### B · P-PAYROLL-EMPLOYEES

| 按钮 | 位置 | 变体 | 文案 key | 快捷键 | 可用条件 | 确认 | 操作后 |
|---|---|---|---|---|---|---|---|
| 新增员工 | PageHeader 右（仅 `employees` Tab 渲染） | primary + `Plus` | `payroll.newEmployee` | `Alt+N` | 始终 | 面板脏时 UI-BUTTON-051 | 面板 → `new`（`blankEmployee()`），焦点到编号 |
| 保存 | 面板底栏最右 | primary | `action.save` | `Ctrl+S` / `Ctrl+Enter` / 单行输入内 `Enter` | 脏且非提交中 | 无 | 请求体沿用现有 `handleSubmit`：`{ ...form, annual_salary: form.annual_salary \|\| '0', hourly_rate: form.hourly_rate \|\| '0', default_hours: form.default_hours \|\| '0', federal_claim: '' → null, provincial_claim: '' → null }`；`form.id` 有值 → `updateEmployee`，否则 `createEmployee`。成功：Toast `payroll.toast.empSaved`；`new` → UI-BUTTON-061（并 `getEmployee(saved.id)` 取完整数据）；`edit` → UI-BUTTON-062（现有：`getEmployee` 重新加载） |
| 保存并新建 | 面板底栏 | secondary | `action.saveNew` | — | 仅 `new` 态 | 无 | UI-BUTTON-063 |
| 取消 | 面板底栏 | secondary | `action.cancel` | `Esc` | 始终 | 无 | UI-TPL-MASTER-005 |
| 保存期初累计 | 期初累计区末尾（面板字段区内） | secondary | `payroll.saveYtd` | — | 仅 `edit` 态渲染；非提交中 | 无 | `setYTDOpening(companyID, employee.id, ytd)`（空金额按 `'0'`）→ 用返回的 `Employee` 刷新面板；Toast `payroll.toast.ytdSaved`；失败（如 `ytd.locked`）→ 面板内 MessageBar |
| 关闭面板 | 面板标题栏 | C-ICONBUTTON `X` | `action.close` | `Esc` | 始终 | 脏时 UI-BUTTON-051 | 面板 → `idle` |

本页没有「删除员工」（无 API）；离职通过填写离职日期表达（状态由后端给出）。面板底栏左组为空。「期初累计」有独立的保存按钮，是 T-MASTER「一个面板一个保存」的登记例外（DD-053）：它对应独立的接口与独立的锁定规则；面板的脏判断**不包含**期初累计字段，期初累计有未保存改动时离开同样触发 UI-BUTTON-051。

### C · P-PAYROLL-SETTINGS

| 按钮 | 位置 | 变体 | 文案 key | 快捷键 | 可用条件 | 确认 | 操作后 |
|---|---|---|---|---|---|---|---|
| 保存 | ActionBar 最右 | primary | `action.save` | `Ctrl+S` / `Ctrl+Enter` | 脏且非提交中 | 无 | `updatePayrollSettings(companyID, s)` → 用返回值重置基线，Toast `payroll.saved`（UI-BUTTON-064） |
| 取消 | ActionBar 右组 | secondary | `action.cancel` | — | 脏 | 无 | 还原为基线 |

## 11. Tab 顺序及默认焦点

- **A1**：默认焦点 SearchBox。新建工资单 → Tabs → SearchBox → 列表。D-PAYRUN-NEW：发薪频率 → 期间开始 → 期间结束 → 发薪日 → 备注 → 取消 → 创建并计算。
- **A2**：默认焦点 = 第一行的可编辑输入（草稿）；已定稿或无可编辑输入 → 表格 Current 行。顺序：返回 → 摘要字段（只读，可聚焦）→ 表格（行内输入逐行；`Tab` 进入 Current 行的「移出」）→ 删除草稿 → 撤销定稿 → 关闭 → 加入员工… → 重新计算 → 定稿并过账。`F6`：Toolbar → 表格 → ActionBar。
- **B**：默认焦点 SearchBox。新增员工 → Tabs → SearchBox → 列表 → 面板字段按 §8 的 Tab 序 1–17 → 期初累计 18–26 → 保存期初累计 → 取消 → 保存并新建 → 保存 → `X`。
- **C**：默认焦点 = 工资费用科目。四个字段 → 取消 → 保存。
- `Alt+1/2/3` 切换 Tab，焦点到该 Tab 的默认焦点。

## 12. 用户操作流程

**发薪（主流程，全键盘）**：`Alt+N` → 选频率、填期间与发薪日 → `Enter` 创建（后端同时计算，自动带入符合条件的员工 —— 由后端决定）→ 自动进入工资单 → 逐行按需修改工时 / 应发（`Enter` 提交并到下一行，后端重算）→ 需要时「加入员工…」/「移出」→ `Ctrl+Enter` → 确认 → 定稿并过账（后端生成凭证：借工资费用 + 雇主缴纳，贷应缴 CRA + 应付工资）。
**更正已定稿工资单**：打开 → 撤销定稿（确认；后端冲销凭证；仅最近一次定稿的可撤销，`run.not_latest`）→ 修改 → 再次定稿。
**员工**：新增（必填：编号、名、姓、省份、频率、计薪方式、对应的年薪或时薪、入职日期）→ 保存；年中切换系统时在编辑态填写期初累计并单独保存。
**科目设置**：四个科目 → 保存。
所有后端错误按 `PAYROLL_ERRORS` 的现有映射显示在 MessageBar（对话框内的操作显示在对话框内）。

## 13. 不同业务状态下的页面表现

| 对象 | 状态 | 表现 |
|---|---|---|
| 工资单 | `draft` | 徽标 warning `payroll.status.draft`；工时（时薪制行）/ 应发（年薪制行）可改；移出、加入员工、重新计算、删除草稿、定稿可用；撤销定稿 Disabled |
| 工资单 | `finalized` | 徽标 success `payroll.status.finalized`；全部只读；仅「撤销定稿」「关闭」可用；Footer 显示「已过账凭证」 |
| 员工 | `active` | 常规行，无徽标 |
| 员工 | `terminated` | 行 Muted + 徽标 `payroll.terminated`；仍可编辑（现有不限制）；不出现在「加入员工」候选中（现有 `addable`） |
| 计薪方式 | `salary` / `hourly` | 面板中不适用的金额字段 Disabled（DD-054）；工资单明细中可编辑的列不同（§9） |

## 14. 加载、空数据及异常状态

| 情形 | 表现 |
|---|---|
| A1 首次加载 | `skeleton-table` |
| A1 无工资单 | C-EMPTY `none`：标题 `payroll.noRuns`，按钮 `payroll.newRun` |
| A2 加载中（`getPayRun`） | Body C-LOADING `center` |
| A2 `run` 参数无效 / 加载失败 | C-ERROR + 重试 + 「返回」 |
| A2 工资单没有员工 | 表格 C-EMPTY `none`：标题 `payroll.reason.empty`，按钮 `payroll.addEmployee`；「定稿并过账」Disabled |
| A2 员工列表（候选）加载失败（现有静默吞掉） | 「加入员工…」Disabled，原因 = 映射后的错误文案 |
| B 首次加载 / 无员工 | `skeleton-table` / C-EMPTY `none`：`payroll.noEmployees` + `payroll.newEmployee` |
| B 选中行后 `getEmployee` 进行中 | 面板字段区 C-LOADING `center`（期初累计需要完整数据） |
| C 加载中（现有 `if (!s) return null`） | Body C-LOADING `center`；失败 → C-ERROR + 重试 |
| 非 owner / admin / sysadmin 直接访问 URL | Rail 无入口（现有）；后端 403 → 每个 Tab 显示 C-ERROR forbidden 形态，无「新建」、无 ActionBar |

## 15. 不同窗口尺寸下的表现

| 页面 | ≥ 1440 | 1280–1439 | 1024–1279 |
|---|---|---|---|
| A1 | 全部列 | 全部列（最小宽之和 912 ≤ 1080） | 隐藏「发薪频率」（816 ≤ 952） |
| A2 | 无横向滚动（1156 ≤ 1240） | 横向滚动，员工 / 操作列固定（UI-PAGE-PAYROLL-006）；折叠 Rail（`Ctrl+B`）后 1208px 无滚动 | 横向滚动；单据头摘要 2 行 |
| B | 全部列（800 ≤ 868） | 隐藏「发薪频率」「入职日期」（600 ≤ 708） | 面板为覆盖层；两列仍隐藏 |
| C | T-SETTINGS：Panel 最大 720px，任意宽度不变 | 同左 | 同左 |

## 16. 与其他页面的一致性要求

- 员工页与 P-CHART 同为 T-MASTER，面板行为一致。
- 工资单的 ActionBar 顺序遵守 UI-BUTTON-030（主操作最右、破坏性动作在左）。
- 金额、日期格式与全系统一致（UI-ACC-001 / 050）。
- 工资定稿生成的凭证可在 P-REPORTS 中看到其对科目余额的影响；本页不提供凭证跳转（无凭证查看页）。
- 「撤销定稿」是本系统中唯一带「冲销」语义的现有功能，按其现有文案 `payroll.reopen` 呈现，不使用 07 §3 预留的 `reverse` 动作文案。

## 17. 必须保留的现有功能

1. 三个 Tab：发薪、员工、科目设置；页面顶部的计算依据声明与「仅管理员可见」说明。
2. 新建工资单：频率、期间起止、发薪日、备注；创建即计算并打开。
3. 工资单列表：发薪日（可打开）、期间、频率、人数、应发、实发、应缴 CRA、状态。
4. 工资单明细各列与合计行；时薪制行改工时、年薪制行改应发，失焦即提交且值未变不提交；移出员工；加入员工（在职、同频率、未在单中）；重新计算；删除草稿（确认）；定稿并过账（确认，空单不可定稿）；撤销定稿（确认）。
5. 显示应缴 CRA、扣缴表版本、是否已过账凭证。
6. 员工：列表各列；新增 / 编辑全部字段；空金额按 `'0'`、空申报额按 `null` 提交；安省受抚养人数只对 ON 有意义；保存后重新获取该员工。
7. 期初累计：按年度维护 8 个累计数，切换年度时载入该年已有记录或全 0，独立保存。
8. 科目设置：四个科目的保存；显示已内置的扣缴表版本。
9. 全部后端错误码的中英文映射（`PAYROLL_ERRORS`）。

## 18. 禁止修改的内容

- §3 所列全部 API 函数的调用方式与请求体（含 `updatePayLine` 的 `{hours}` / `{gross}` 二选一、`payRunAction` 的三个动作、员工提交体的 `|| '0'` 与 `null` 规则、`setYTDOpening` 的路径年度、`updatePayrollSettings` 提交整个对象）。
- 任何工资计算；合计行中「雇主缴纳」取 `run.totals.employer_cost`、其余列取行合计的现有做法。
- `addable` 的筛选条件；可编辑列的判定（`draft` + `pay_type`）；「值未变不提交」的比较方式（`toUnits`）。
- `PROVINCES`（不含 QC）、`FREQUENCIES`、`PAYROLL_ERRORS`。
- 工资入口的可见性条件（owner / admin / sysadmin）与后端权限。
- 路由 `/c/:companyID/payroll`。
- 不得新增：工资条打印 / 导出、T4 / ROE、批量导入员工、删除员工、修改已创建工资单的日期、手工改扣款金额。
- 后端任何代码。

## 19. 验收标准

1. A1 通过 T-LIST §7；B 通过 T-MASTER §7；C 通过 T-SETTINGS §7；两个对话框通过 T-DIALOG §7。
2. 全键盘完成 §12「发薪」主流程。
3. A2：把某时薪制员工工时由 `80` 改为 `80.00` → 不发请求；改为 `75` → 发出 `PATCH … { hours: "75" }`，返回后整行与合计更新，滚动位置不变。
4. A2：草稿与已定稿两种状态下 ActionBar 截图叠加，同名按钮位置重合；不可用按钮有 Tooltip 原因。
5. A2：前端不出现任何税 / 扣款的计算代码（代码审查）；所有数字与后端返回一致。
6. A2：1280×720 下横向滚动时「员工」列与「操作」列固定，所有金额完整显示。
7. B：切换计薪方式时面板字段不增不减、位置不动，只有可用性变化；提交体与改造前相同。
8. B：期初累计对已有定稿工资单的年度保存 → 面板内显示 `ytd.locked` 的映射文案。
9. C：四个科目可按代码或名称搜索选择；保存请求体与改造前相同（值为科目代码）。
10. 刷新页面后停留在同一 Tab（及同一张工资单）。
11. 文件内无 `window.confirm`、无内联 `style`、无 `type="number"`；切 EN 无中文残留。
