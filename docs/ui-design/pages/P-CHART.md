# P-CHART · 科目表

**必读最小文档集合**：[AI-IMPLEMENTATION-RULES.md](../AI-IMPLEMENTATION-RULES.md) → [02-Design-Tokens.md](../02-Design-Tokens.md) → [templates/T-MASTER.md](../templates/T-MASTER.md)（及其引用的 [T-LIST.md](../templates/T-LIST.md)）→ [05-Data-Grid.md](../05-Data-Grid.md) §0、§A → [components/02-inputs.md](../components/02-inputs.md) → [components/03-accounting-inputs.md](../components/03-accounting-inputs.md)（C-CURRENCY）→ [07-Action-System.md](../07-Action-System.md) §5–§7 → [09-Accounting-Display.md](../09-Accounting-Display.md) §1、§5 → 本文件。

## 1. Page ID

`P-CHART`

## 2. 页面名称

科目表（Chart of Accounts）。导航项 `nav.chart`；页面标题 `chart.title`。

## 3. 当前源文件路径

`web/src/pages/ChartAccountPage.tsx`（状态 `accounts` `form` `editingCode`；函数 `refresh` `handleSubmit` `handleEdit` `handleDeactivate` `resetForm` `net`；常量 `emptyForm`）。路由 `/c/:companyID/chart`。API：`listChartAccounts` `createChartAccount` `updateChartAccount` `deactivateChartAccount`。类型：`ChartAccount`、`ChartInput`（`lib/types.ts`）。

## 4. 继承的页面模板

T-MASTER。无 Tabs。

## 5. 使用的公共组件

C-PAGE、C-FILTERBAR、C-SEARCHBOX、C-PANEL、C-DATAGRID、C-BADGE、C-FIELD、C-INPUT、C-SELECT、C-CURRENCY、C-CHECKBOX、C-BUTTON、C-ICONBUTTON、C-CONFIRM、C-TOAST、C-MESSAGEBAR、C-LOADING、C-EMPTY、C-ERROR、C-TOOLTIP。

## 6. 页面结构示意图

```
┌ PageHeader：科目表                                            [+ 新增科目] ┐
├ Toolbar：[🔍 搜索代码、名称、类型…        ]                      共 86 条  ┤
├ MessageBar ───────────────────────────────────────────────────────────────┤
│ ┌ 列表 Panel (flex) ─────────────────────────────────┐ ┌ 编辑面板 360 ─────┐│
│ │ 代码 │ 名称        │ 类型│币种│可过账│控制模块│  净额 │ │ 4000 · 销售收入 [X]││
│ │ 1000 │ 现金        │ 资产│CAD │ 是   │ —      │ 500.00│ │ 科目代码*          ││
│ │ 1100 │ 应收账款    │ 资产│CAD │ 是   │ ar     │ 820.00│ │ [4000      ]（只读）││
│ │ 4000 │ 销售收入    │ 收入│CAD │ 是   │ —      │-900.00│ │ 科目名称*          ││
│ │ 6999 │ 旧科目 [已停用]…（整行 muted）              │ │ [销售收入        ] ││
│ │                                                     │ │ 类型*      币种*   ││
│ │                                                     │ │ [收入 ▾]   [CAD▾]  ││
│ │                                                     │ │ ☑ 可过账           ││
│ │                                                     │ │ ───────────────── ││
│ │                                                     │ │ [停用]  [取消][保存]││
│ └─────────────────────────────────────────────────────┘ └───────────────────┘│
├ StatusBar：共 86 条                                        CAD · v0.04      ┤
```

## 7. 布局及尺寸

同 T-MASTER §1–§2。面板内「类型」「币种」两个字段并排（两列等宽，UI-TPL-MASTER-002 的成对字段）；其余字段单列。

## 8. 字段定义表

编辑面板字段（表单状态 = 现有 `form: ChartInput`）：

| 字段名称 | 所属区域 | 顺序 | 控件类型 | 宽度 | 对齐 | 默认值来源 | 必填 | 可编辑 | Tab 序 | 验证规则来源 |
|---|---|---|---|---|---|---|---|---|---|---|
| `chart.code` 科目代码 | 面板 | 1 | C-INPUT（`maxLength=20`，placeholder `1100`） | fill | 左 | `new`：`''`（`emptyForm.code`）；`edit`：`a.code` | 是 | `new` 可编辑；`edit` **Read-only**（现有 `disabled={!!editingCode}`，改为 Read-only，UI-CMP-005） | 1 | 现有 HTML `required` → 改为保存时前端校验，空 → `chart.err.codeRequired`；其余由后端裁决（重复代码等） |
| `chart.name` 科目名称 | 面板 | 2 | C-INPUT（`maxLength=120`，placeholder `chart.namePh`） | fill | 左 | `''` / `a.name` | 是 | 是 | 2 | 现有 `required` → 空 → `chart.err.nameRequired` |
| `chart.type` 类型 | 面板（成对左） | 3 | C-SELECT，选项顺序 `asset, liability, equity, income, expense`，label `chart.type.<值>`（现有 `typeLabel` 键序） | fill（半宽） | 左 | `'asset'` / `a.type` | 是 | 是（见 OQ-40） | 3 | 无前端规则 |
| `chart.currency` 币种 | 面板（成对右） | 4 | C-CURRENCY | fill（半宽） | 左 | `new`：账套本位币（UI-ACC-014；现有写死 `'CAD'`）；`edit`：`a.currency` | 是 | 是（见 OQ-40） | 4 | C-CURRENCY 项 10；现有 `normCurrency` |
| `chart.postable` 可过账 | 面板 | 5 | C-CHECKBOX（带 label） | — | 左 | `true` / `a.is_postable` | — | 是 | 5 | 无 |

只读信息（仅 `edit` 态，显示在字段区末尾，`--text-sm` `--color-text-secondary`，不是表单字段）：`chart.control`：`a.control_module || '—'`；`chart.net`：净额（格式同列表）。

Toolbar：C-SEARCHBOX（placeholder `chart.searchPh`；`?q=`；搜索字段沿用现有 `rank(accounts, q, a => [a.code, a.name, a.type, a.currency, a.control_module])`）。无其他筛选。

新增文案：

| key | 中文 | English |
|---|---|---|
| `chart.searchPh` | 搜索代码、名称、类型 | Search code, name, type |
| `chart.err.codeRequired` | 请填写科目代码 | Enter an account code |
| `chart.err.nameRequired` | 请填写科目名称 | Enter an account name |
| `chart.toast.created` | 科目 {code} 已创建 | Account {code} created |
| `chart.toast.saved` | 科目 {code} 已保存 | Account {code} saved |
| `chart.toast.deactivated` | 科目 {code} 已停用 | Account {code} deactivated |
| `chart.deactivate.body` | 停用后不能再用于新凭证；历史凭证不受影响。 | It can no longer be used in new entries. Existing entries are kept. |
| `chart.reason.inactive` | 该科目已停用 | This account is inactive |
| `status.inactive` | 已停用 | Inactive |
| `ui.master.idle` | 选择一条记录，或点击新建 | Select a record, or click New |

现有源码中写死的中文（改为 key 或由通用机制取代）：`'加载失败'`、`'操作失败'`、`'停用失败'`（作为兜底错误文案 → `ui.error.generic`）；成功提示 `t('common.save') + ' ✓'` / `t('chart.add') + ' ✓'` → 上表 Toast。

## 9. 表格列定义表

C-DATAGRID，行类型 `ChartAccount`，`rowKey = a.id`，`rowMuted = !a.is_active`。默认排序：后端返回顺序（见 UI-PAGE-CHART-003）。

| 列名称 | 顺序 | 默认宽 | 最小宽 | 最大宽 | 自适应 | 数据类型 | 编辑方式 | 对齐 | 数字格式 | 冻结 | 可见性 |
|---|---|---|---|---|---|---|---|---|---|---|---|
| `chart.code` 科目代码 | 1 | 96 | 96 | 96 | 固定 | `code`，sortable | 只读 | 左 | — | 左（横向滚动时） | 始终 |
| `chart.name` 科目名称 | 2 | — | 200 | — | flex | `text`，sortable；停用行在名称后带 C-BADGE `neutral` `status.inactive` | 只读 | 左 | — | — | 始终 |
| `chart.type` 类型 | 3 | 88 | 88 | 88 | 固定 | `text`（`t('chart.type.'+a.type)`），sortable | 只读 | 左 | — | — | 始终 |
| `chart.currency` 币种 | 4 | 64 | 64 | 64 | 固定 | `code` | 只读 | 左 | — | — | 始终 |
| `chart.postable` 可过账 | 5 | 72 | 72 | 72 | 固定 | `text`（`common.yes` / `common.no`） | 只读 | 左 | — | — | 宽 < 1280 时隐藏 |
| `chart.control` 控制模块 | 6 | 96 | 96 | 96 | 固定 | `text`（`a.control_module`，空 → `—`） | 只读 | 左 | — | — | 宽 < 1280 时隐藏 |
| `chart.net` 净额 | 7 | 128 | 128 | — | 金额自适应 | `money`，sortable，`negativeRed`（UI-ACC-004 余额列） | 只读 | 右 | UI-ACC-001；值 = `fmtUnits(toUnits(a.debit) - toUnits(a.credit))` | — | 始终 |

无行操作列（UI-TPL-MASTER-009：选中即编辑；「停用」在面板底栏）。无合计行（不同币种 / 类型的净额不相加）。

| 编号 | 级别 | 规则 |
|---|---|---|
| UI-PAGE-CHART-001 | MUST | 净额显示改用精确运算（上表公式），取代现有 `parseFloat(debit) - parseFloat(credit)).toFixed(2)`；含义不变（借 − 贷）。属于 UI-ACC-000 允许的显示层修正。 |
| UI-PAGE-CHART-002 | MUST | 停用的科目仍显示在列表中（现有行为），整行 Muted；选中后面板所有字段 Read-only、底栏只渲染 `取消`（现有界面对停用科目不提供编辑与停用按钮）。 |
| UI-PAGE-CHART-003 | MUST | 默认排序 = 后端返回顺序（现有行为）；仅当用户点击表头时才按该列排序，第三次点击恢复后端顺序。 |

## 10. 按钮定义表

| 按钮 | 位置 | 变体 | 文案 key | 快捷键 | 可用条件 | 确认 | 操作后 |
|---|---|---|---|---|---|---|---|
| 新增科目 | PageHeader 右 | primary + `Plus` | `chart.add` | `Alt+N` | 始终 | 面板脏时 UI-BUTTON-051 | 面板 → `new`，焦点到科目代码 |
| 保存 | 面板底栏最右 | primary | `action.save` | `Ctrl+S` / `Ctrl+Enter` / 输入框内 `Enter` | 脏且非提交中（UI-BUTTON-022）；停用科目不渲染 | 无 | `new` → `createChartAccount(companyID, form)`，UI-BUTTON-061，Toast `chart.toast.created`；`edit` → `updateChartAccount(companyID, editingCode, form)`，UI-BUTTON-062，Toast `chart.toast.saved` |
| 保存并新建 | 面板底栏 | secondary | `action.saveNew` | — | 仅 `new` 态渲染 | 无 | UI-BUTTON-063 |
| 取消 | 面板底栏 | secondary | `action.cancel` | `Esc` | 始终 | 无（取消本身即放弃） | UI-TPL-MASTER-005 |
| 停用 | 面板底栏左 | danger-ghost + `Ban` | `chart.deactivate` | — | 仅 `edit` 态且 `a.is_active` 时渲染 | C-CONFIRM：标题 `{chart.deactivate} {code} {name}？`，正文 `chart.deactivate.body`，确认按钮 `chart.deactivate`，danger（07 §5） | `deactivateChartAccount(companyID, a.code)` → UI-BUTTON-065（记录仍在列表，变为 Muted；面板回 `idle`），Toast `chart.toast.deactivated` |
| 关闭面板 | 面板标题栏 | C-ICONBUTTON `X` | `action.close` | `Esc` | 始终 | 脏时 UI-BUTTON-051 | 面板 → `idle` |

本页没有：删除（只有停用，软删除）、重新启用（无 API）、导入 / 导出、打印。

## 11. Tab 顺序及默认焦点

默认焦点：SearchBox。顺序：新增科目 → SearchBox → 列表（Current 行）→ 面板：科目代码（`edit` 态为 Read-only，仍可聚焦）→ 科目名称 → 类型 → 币种 → 可过账 → 停用 → 取消 → 保存并新建 → 保存 → `X`。列表中 `Enter` → 焦点到面板第一个**可编辑**字段（`edit` 态为科目名称）。

## 12. 用户操作流程

1. 进入：`listChartAccounts(companyID)` → 列表；面板 `idle`。
2. 新建：`Alt+N` → 代码 → 名称 → 类型 → 币种 → 可过账 → `Enter` 保存。请求体 = `form`（`{ code, name, type, currency, is_postable }`，与现有完全一致）。成功后列表刷新并定位到新科目。
3. 编辑：在 SearchBox 输入代码 / 名称片段 → `↓` 进入列表 → 选中行（面板即显示该科目）→ `Enter` 进入面板 → 修改 → `Enter` 保存。请求 = `updateChartAccount(companyID, editingCode, form)`（`form.code` 不变）。
4. 停用：选中科目 → 面板「停用」→ 确认。
5. 从全局搜索跳入（`/c/:id/chart?q=4000`）：列表按 `q` 过滤（现有行为）；不自动选中行。

与现有行为的差异（登记为 DD-059）：现有保存成功后表单重置为「新增」；本设计按 UI-BUTTON-061/062 保持在该记录的编辑态。

## 13. 不同业务状态下的页面表现

| 记录状态 | 列表 | 面板 |
|---|---|---|
| 启用（`is_active`） | 常规 | 可编辑；底栏：停用 / 取消 / 保存 |
| 停用 | Muted + 徽标 | 全部 Read-only；标题后带徽标；底栏仅取消 |
| 控制科目（`control_module` 非空） | 控制模块列显示模块名 | 与普通科目相同（前端不额外限制；后端裁决，OQ-40） |

## 14. 加载、空数据及异常状态

| 情形 | 表现 |
|---|---|
| 首次加载 | 列表 `skeleton-table`；面板 `idle` |
| 加载失败（现有 `setError`） | 列表 C-ERROR + 重试 |
| 无科目 | C-EMPTY `none`：标题 `chart.empty`，按钮 `chart.add` |
| 筛选无结果 | C-EMPTY `filtered`（现有文案 `search.noMatch` 的位置） |
| 保存 / 停用失败 | 面板内（保存）或页面（停用）C-MESSAGEBAR，显示 `e.message`；输入保留 |
| 无权限修改的角色 | 前端不预判（现有如此）；后端 403 → MessageBar |

## 15. 不同窗口尺寸下的表现

同 T-MASTER §4。≥ 1280：列表可用宽 ≥ 1280 − 176 − 24 − 12 − 360 = 708px ≥ 列最小宽之和 96+200+88+64+72+96+128 = 744px？不满足，因此 **1280–1439 宽时同样隐藏「可过账」「控制模块」两列**（最小宽之和 576px）；≥ 1440 全部显示。< 1280：面板为覆盖层，列表占满，两列仍隐藏。

## 16. 与其他页面的一致性要求

- 面板行为、底栏顺序与 P-PAYROLL-EMPLOYEES 相同（T-MASTER；客户、供应商已改用 T-PARTY360，DD-BL-04）。
- 科目的显示格式 `代码 · 名称` 与所有 C-ACCOUNT 一致（面板标题同此格式）。
- 类型文案 `chart.type.*` 与 P-REPORTS 分组标题一致。

## 17. 必须保留的现有功能

1. 列出全部科目（含停用，停用行灰显），显示代码、名称、类型、币种、可过账、控制模块、当年净额（借 − 贷）。
2. `?q=` 过滤（代码、名称、类型、币种、控制模块），全局搜索可直达。
3. 新增科目：代码、名称、类型、币种（任意三字母代码，`normCurrency`）、可过账。
4. 编辑启用中的科目（代码不可改）。
5. 停用科目（软删除，需确认）；停用后不可再编辑。
6. 操作后刷新列表。

## 18. 禁止修改的内容

- `listChartAccounts` / `createChartAccount` / `updateChartAccount` / `deactivateChartAccount` 的调用方式与请求体（`ChartInput` 五个字段）。
- 净额的含义（借 − 贷，取自 `a.debit` / `a.credit`）。
- `lib/search.ts` 的 `rank`、`lib/currencies.ts`、`lib/money.ts`。
- 路由 `/c/:companyID/chart` 与 `?q=`。
- 不得新增「删除」「重新启用」「上级科目 / 层级」等系统没有的功能。
- 后端任何代码。

## 19. 验收标准

1. T-MASTER §7 全部通过。
2. 相同输入下 create / update / deactivate 的请求与改造前逐字段相同。
3. 净额：借 `0.1` + `0.2`、贷 `0` 的科目显示 `0.30`；负净额带减号并为 `--color-negative`。
4. 停用科目：行灰显带徽标；面板只读且无「保存」「停用」。
5. `edit` 态科目代码不可修改但可选中复制。
6. 新建时币种默认 = 账套本位币。
7. `window.confirm` / `window.scrollTo` 不再出现于该文件。
8. 切 EN 后无中文残留。
