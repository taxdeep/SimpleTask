# T-DIALOG · 对话框 / Lookup 模板

> 必读：[components/06-overlays.md](../components/06-overlays.md)（C-DIALOG、C-CONFIRM）、[03-Layout-System.md](../03-Layout-System.md) §10–11、[07-Action-System.md](../07-Action-System.md)。

## 1. 两种形态

### 1.1 表单对话框（Form Dialog）

```
┌ 新建银行账户                                        [X] ┐
├─────────────────────────────────────────────────────────┤
│ （MessageBar：仅后端报错时）                             │
│ 账户名称 *      [____________________________]          │
│                                                         │
│ 账号            [______________]                        │
│                                                         │
│ 币种 *          [CAD ▾]                                 │
│                                                         │
│ 期初余额        [          0.00]                        │
│                                                         │
├─────────────────────────────────────────────────────────┤
│                                    [取消]  [创建账户]   │
└─────────────────────────────────────────────────────────┘
```

### 1.2 Lookup 对话框（本期无实例）

系统当前所有「选择一条记录」的场景都由 C-COMBOBOX 类选择器完成（数据量为几十到几百条，前端内存搜索）。**本期 MUST NOT 新建任何 Lookup 对话框。** 预留约定（将来数据量需要服务端搜索 / 多列比较时）：`lg` 宽；顶部 C-SEARCHBOX（初始焦点）；中部 C-DATAGRID（`↓` 从搜索框进入表格；`Enter` / 双击选中并关闭）；底栏 `取消` → `选择`。

## 2. 规则

| 编号 | 级别 | 规则 |
|---|---|---|
| UI-TPL-DIALOG-001 | MUST | 适用条件：一次性小表单，字段 ≤ 8，无明细表格（UI-LAYOUT-100）。 |
| UI-TPL-DIALOG-002 | MUST | 字段用 `FormGrid` + `Field layout="left"`；标签列 `--label-w`；控件宽度按 UI-SIZE 档位（`md` 对话框内控件列可用宽 = 560 − 32 − 144 − 12 = 372px，因此字段宽度最大取 `xl`（280）或 `fill`；`sm` 对话框内控件列可用宽 = 400 − 32 − 144 − 12 = 212px，因此字段宽度只能取 `xs` / `sm` / `md` / `lg`（200）或 `fill`）。 |
| UI-TPL-DIALOG-003 | MUST | 标题 = 动宾短语（「新建银行账户」「添加成员」「开始对账」）；主按钮文案 = 具体动词（「创建账户」「添加」「开始对账」），MUST NOT 用「确定」。 |
| UI-TPL-DIALOG-004 | MUST | 提交流程：前端校验（错误显示在字段下预留行，焦点到第一个错误字段）→ `busy` → 调用现有 API → 成功：UI-BUTTON-068；失败：对话框内 MessageBar，保持打开，输入保留。 |
| UI-TPL-DIALOG-005 | MUST | 每次打开都以初始值开始（不保留上次未提交的输入），除非页面文档声明预填。 |
| UI-TPL-DIALOG-006 | MUST | 对话框实例 ID 以 `D-` 开头，在调用它的页面文档的「对话框」一节定义字段表。全部实例登记在下表。 |

## 3. 实例登记表

| 实例 ID | 标题 | 尺寸 | 调用页面 | 取代的现有界面 |
|---|---|---|---|---|
| D-BANK-ACCOUNT-NEW | 新建银行账户 | md | P-BANK-ACCOUNTS | BankPage 顶部的新建账户表单 |
| D-RECON-BEGIN | 开始对账 / 修改对账单 | md | P-RECON | ReconcilePage 的「开始对账」整块界面与内嵌的对账单编辑行 |
| D-MEMBER-ADD | 添加成员 | sm | P-MEMBERS | MembersPage 顶部的添加成员表单 |
| D-USER-NEW | 新建用户 | sm | P-ADMIN | AdminPage 的创建用户表单 |
| D-COMPANY-NEW | 新建账套 | md | P-ADMIN、P-COMPANIES（sysadmin） | AdminPage 的创建账套表单 |
| D-PAYRUN-NEW | 新建工资单 | sm | P-PAYROLL-RUNS | PayrollPage 的新建工资单表单（5 个字段，单列，`sm` 足够；期间开始 / 期间结束并排） |
| D-PAYRUN-ADD-EMP | 添加员工到工资单 | sm | P-PAYROLL-RUN | PayrollPage 的添加员工控件 |
| D-PERIOD-OPEN-YEAR | 开启财年 | sm | P-PERIODS | PeriodsPage 的开启财年表单 |
| D-CREDIT-APPLY | 贷项通知单核销到发票 | lg | P-AR-CREDIT | 新增（业务线；含可编辑核销表，E-BL-141） |
| D-VCREDIT-APPLY | 供应商贷项核销到账单 | lg | P-AP-CREDIT | 新增（业务线；同上） |

## 4. 焦点顺序

打开 → 第一个可编辑字段 → 其余字段 → 底栏（左组 → 取消 → 主操作）→ 标题栏 `X` → 循环。

## 5. 响应式

宽度固定为所选档位；视口宽 < 档位 + 32px 时宽度为 `calc(100vw - 32px)`（仅在低于最小支持分辨率时发生）。高度见 UI-LAYOUT-103。

## 6. 状态

打开（就绪）/ 加载选项中（内容区 `center`）/ 校验失败 / 提交中 / 提交失败。

## 7. 验收

C-DIALOG 项 15 全部通过；另：每个实例只用键盘即可完成并提交；`Esc` 关闭后焦点回到触发按钮。
