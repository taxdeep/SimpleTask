# 12 · Implementation Guide（实施指南与任务清单）

> 本文件只是计划，**不包含任何已完成的开发**。执行者先读 [AI-IMPLEMENTATION-RULES.md](AI-IMPLEMENTATION-RULES.md)。
> 每个任务可以交给一个独立的开发 AI；任务之间只通过「前置依赖」耦合。

## 1. 阶段与顺序

```
阶段 0  基础        TASK-001 → TASK-002
阶段 1  公共组件    TASK-010 … TASK-019      （依赖阶段 0；彼此按依赖列并行）
阶段 2  可编辑表格  TASK-020 → TASK-021 → TASK-022
阶段 3  外壳与模板  TASK-030 → TASK-031 / TASK-032
阶段 4  模块迁移    TASK-040 … TASK-054      （依赖阶段 1–3；彼此独立，可并行）
阶段 5  收尾        TASK-080 → TASK-090 → TASK-091
```

## 2. 目录结构（目标状态）

```
web/src/
├── ui/                      新公共组件（04 §1 的「实现文件」）
│   ├── shell/               AppShell.tsx  Page.tsx  StatusBar.tsx  CompanyContext.tsx
│   ├── selectors/           AccountSelector.tsx  PartySelector.tsx  TaxCodeSelector.tsx  CurrencySelector.tsx
│   ├── grid/                DataGrid.tsx  EditGrid.tsx  及其内部模块（editors.ts  clipboard.ts  history.ts  measure.ts）
│   ├── actions.ts           标准动作定义（07 §3）
│   ├── shortcuts.ts         useShortcut（UI-KEY-007）
│   ├── viewport.ts          useViewport（10 §1）
│   ├── density.ts           密度读写（UI-DENSITY-001）
│   ├── confirm.tsx  toast.tsx  …其余组件一文件一个
│   └── index.ts             统一导出
├── styles/
│   ├── tokens.css           02 的全部 Token（含 [data-density] 覆盖）
│   ├── base.css             reset、html/body、字体、.num 工具类
│   ├── ui-*.css             每个组件一份
│   ├── pg-*.css             页面专属样式（尽量为空）
│   └── index.css            @import 汇总
├── pages/                   页面（迁移后只组合 ui/ 组件）
│   └── settle/              AR / AP 共用的发票、收付款、单据列表面板（TASK-041）
├── components/              旧组件（迁移完成后只剩 GlobalSearch、Highlight；其余在 TASK-090 删除）
├── lib/                     不动（AI-RULE-002）
└── styles.css               旧样式（TASK-090 删除）
```

## 3. 编码约定

| 编号 | 约定 |
|---|---|
| UI-IMPL-001 | 组件为函数组件 + TypeScript；props 接口与规范「可配置项」同名同义；用 `forwardRef` 暴露规范写明的命令式句柄（如 `EditGridHandle`）。 |
| UI-IMPL-002 | CSS 类名：`ui-<组件>`、`ui-<组件>__<部件>`、`ui-<组件>--<状态或变体>`；状态优先用 `data-*` / `aria-*` 属性选择器（`[aria-invalid="true"]`、`[data-state="nav"]`）。 |
| UI-IMPL-003 | 不使用 CSS-in-JS、CSS Modules、Tailwind。动态尺寸（列宽、弹层定位）用内联 `style` 并注释 `/* ui-exception: dynamic */`。 |
| UI-IMPL-004 | 组件内部不请求数据；数据由页面传入（UI-SEL-001）。 |
| UI-IMPL-005 | 页面状态用 React 自带的 `useState` / `useReducer` / Context；不引入状态库。 |
| UI-IMPL-006 | 每个公共组件在开发专用路由 `/__ui`（仅 `import.meta.env.DEV` 时注册，TASK-019）中有一个展示区，列出其全部变体与状态，供验收截图。生产构建不包含该路由。 |

## 4. 迁移策略

1. `styles/index.css` 与旧 `styles.css` 同时加载；新样式全部带 `ui-` / `pg-` 前缀，不与旧类冲突。`base.css` 中对 `html, body, #root` 的规则（UI-LAYOUT-001）在 TASK-030 外壳切换时才启用（在此之前旧页面仍需页面滚动）。
2. TASK-030 切换外壳后，尚未迁移的旧页面被包在一个临时容器 `pg-legacy`（`height: 100%; overflow: auto; padding: var(--page-pad)`）里继续工作；每迁移一个页面就去掉它的 `pg-legacy` 包裹。TASK-090 删除该容器。
3. 页面迁移任务（阶段 4）每个只动一个路由的页面文件，可任意顺序、可并行。推荐顺序即任务编号顺序（先凭证，验证表格；再 AR / AP）。

## 5. i18n key 命名与公共 key 清单

命名：`<域>.<对象>.<含义>`，小驼峰。域：`ui`（公共组件）、`action`（标准动作）、`acc`（会计显示）、`nav`、以及各页面已有的域（`ar` `ap` `ledger` `bank` `recon` `chart` `party` `period` `payroll` `report` `admin` `members` `profile` …）。页面新增 key 见各页面文档第 8 节「新增文案」。

**逻辑名 → 现有 key**（规范中写左列的地方，实现时 MUST 使用右列的现有 key，MUST NOT 新增左列）：

| 规范中的逻辑名 | 实际使用的现有 key | 现有译文 |
|---|---|---|
| `action.save` | `common.save` | 保存 / Save |
| `action.cancel` | `common.cancel` | 取消 / Cancel |
| `action.back` | `common.back` | 返回 / Back |
| `action.post` | `doc.post` | 过账 / Post |
| `ui.loading` | `common.loading` | 加载中… / Loading… |
| `ui.combo.noMatch` | `search.noMatch` | 无匹配项 / No match |
| `ui.filter.clear` | `search.clear` | 清除筛选 / Clear filter |

现有 `i18n.tsx` 中**没有**任何 `action.*`、`ui.*`、`acc.*`、`nav.group.*` key；下表全部为新增。导航项文字使用现有 `nav.*` key 的现有译文（见 03 §2），MUST NOT 修改任何现有译文。

公共 key（TASK-002 一次性加入 `i18n.tsx`；已存在同义 key 时复用现有 key 并在任务报告中列出对应关系）：

| key | 中文 | English |
|---|---|---|
| `action.new` | 新建 | New |
| `action.edit` | 编辑 | Edit |
| `action.saveNew` | 保存并新建 | Save and new |
| `action.clear` | 清空 | Clear |
| `action.close` | 关闭 | Close |
| `action.delete` | 删除 | Delete |
| `action.refresh` | 刷新 | Refresh |
| `action.deactivate` | 停用 | Deactivate |
| `ui.action.retry` | 重试 | Retry |
| `ui.action.busy` | 正在处理，请稍候 | Working, please wait |
| `ui.action.loading` | 数据加载中 | Data is still loading |
| `ui.action.noChanges` | 没有需要保存的更改 | No changes to save |
| `ui.action.unsaved` | 有未保存的更改 | Unsaved changes |
| `ui.action.hintPost` | Ctrl+Enter 过账 | Ctrl+Enter to post |
| `ui.action.hintFinalize` | Ctrl+Enter 定稿并过账 | Ctrl+Enter to finalize & post |
| `ui.action.noChanges` | 没有需要保存的更改 | No changes to save |
| `month.1` … `month.12` | 1 月 … 12 月 | Jan … Dec（内容取自 `ProfilePage.tsx` 现有的 `MONTH_NAMES_ZH` / `MONTH_NAMES_EN` 数组） |
| `ui.saved` | 已保存 | Saved |
| `ui.field.required` | 必填 | Required |
| `ui.confirm.discard.title` | 放弃未保存的更改？ | Discard unsaved changes? |
| `ui.confirm.discard.body` | 当前录入的内容尚未保存，放弃后无法恢复。 | What you have entered has not been saved and cannot be recovered. |
| `ui.confirm.discard.ok` | 放弃更改 | Discard changes |
| `ui.loading.slow` | 仍在加载… | Still loading… |
| `ui.empty.filtered` | 没有符合筛选条件的记录 | No records match the filter |
| `ui.filter.total` | 共 {total} 条 | {total} records |
| `ui.filter.count` | {shown} / {total} 条 | {shown} of {total} |
| `ui.status.selected` | 已选 {n} 条 | {n} selected |
| `ui.status.rowOf` | 第 {r} 行 / 共 {n} 行 | Row {r} of {n} |
| `ui.status.rows` | 共 {n} 行 | {n} rows |
| `ui.error.load` | 无法加载数据 | Could not load data |
| `ui.error.forbidden` | 没有权限查看此内容 | You do not have permission to view this |
| `ui.error.generic` | 操作失败，请重试。 | Something went wrong. Try again. |
| `ui.sel.noAccounts` | 还没有可用的科目 | No accounts yet |
| `ui.sel.noCustomers` | 还没有客户 | No customers yet |
| `ui.sel.noVendors` | 还没有供应商 | No vendors yet |
| `ui.sel.noTaxCodes` | 还没有税码 | No tax codes yet |
| `ui.date.invalid` | 日期无效，格式为 YYYY-MM-DD | Invalid date. Use YYYY-MM-DD |
| `ui.date.outOfRange` | 日期超出允许范围 | Date is out of range |
| `ui.date.today` | 今天 | Today |
| `ui.money.invalid` | 不是有效的金额 | Not a valid amount |
| `ui.money.tooManyDecimals` | 最多 {n} 位小数 | At most {n} decimal places |
| `ui.money.tooLarge` | 金额超出可录入范围 | Amount is too large |
| `ui.money.negative` | 不能为负数 | Cannot be negative |
| `ui.rate.positive` | 汇率必须大于 0 | Rate must be greater than 0 |
| `ui.rate.tooManyDecimals` | 汇率最多 10 位小数 | At most 10 decimal places |
| `ui.rate.tooLarge` | 汇率超出可录入范围 | Rate is too large |
| `ui.currency.invalid` | 币种代码为 3 个字母 | Currency code is 3 letters |
| `ui.grid.hint` | 可从 Excel 粘贴多行 · Ctrl+D 向下填充 · Ctrl+Delete 删除行 | Paste rows from Excel · Ctrl+D fill down · Ctrl+Delete delete row |
| `ui.grid.errorSummary` | {n} 处错误 · 按 F8 定位 | {n} errors · F8 to jump |
| `ui.grid.needOneRow` | 至少需要录入一行 | Enter at least one line |
| `ui.grid.pasteTooLarge` | 一次最多粘贴 2000 行 | Paste at most 2000 rows at a time |
| `ui.grid.tooLong` | 内容过长 | Text is too long |
| `ui.grid.intOnly` | 只能输入整数 | Whole numbers only |
| `ui.grid.noSuchAccount` | 没有这个科目 | No such account |
| `ui.grid.noSuchTax` | 没有这个税码 | No such tax code |
| `ui.grid.noSuchParty` | 没有这个往来单位 | No such customer or vendor |
| `ui.grid.insertAbove` | 在上方插入行 | Insert row above |
| `ui.grid.insertBelow` | 在下方插入行 | Insert row below |
| `ui.grid.deleteRow` | 删除行 | Delete row |
| `ui.grid.clearCells` | 清空内容 | Clear contents |
| `ui.master.idle` | 选择一条记录，或点击新建 | Select a record, or click New |
| `ui.density.label` | 显示密度 | Density |
| `ui.density.compact` | 紧凑 | Compact |
| `ui.density.comfortable` | 舒适 | Comfortable |
| `ui.density.forcedCompact` | 窗口高度不足，已使用紧凑密度 | Window is too short; using compact density |
| `ui.rail.toggle` | 展开 / 折叠导航 | Toggle navigation |
| `ui.user.menu` | 用户菜单 | User menu |
| `nav.group.daily` | 日常 | Daily |
| `nav.group.master` | 资料 | Lists |
| `nav.group.reports` | 报表与期间 | Reports and periods |
| `nav.group.settings` | 设置 | Settings |
| `acc.balanced` | 已平衡 | Balanced |
| `acc.unbalanced` | 未平衡 | Out of balance |
| `acc.difference` | 差额 | Difference |
| `acc.totalDebit` | 借方合计 | Total debit |
| `acc.totalCredit` | 贷方合计 | Total credit |
| `acc.rate.hint` | 1 单位该行币种 = 多少本位币 | 1 unit of the line currency = how much base currency |
| `acc.mixedCurrency` | 含多种币种，不合计 | Mixed currencies, not totalled |
| `acc.taxOnPost` | 税额在过账时由系统计算 | Tax is calculated when the document is posted |
| `doc.taxAmount` | 税额 | Tax |
| `status.inactive` | 已停用 | Inactive |
| `party.bothMark` | （客户+供应商） | (customer + vendor) |

## 6. 任务清单

每个任务的固定栏目：**目标 / 前置依赖 / 必读文档 / 涉及源文件 / 允许修改 / 禁止修改 / 实施要求 / 验收标准 / 回归范围 / 完成条件**。
所有任务默认的「禁止修改」= AI-IMPLEMENTATION-RULES §2 全部；下面只写额外限制。所有任务默认的「完成条件」= AI-IMPLEMENTATION-RULES §7；下面不重复。

### 阶段 0 · 基础

#### TASK-001 设计 Token 与样式骨架
- **目标**：建立 `styles/tokens.css`、`base.css`、`index.css`；密度切换；安装图标库。
- **前置依赖**：无。
- **必读文档**：02（全文）、10 §1、§3、11 UI-PERF-013。
- **涉及源文件**：`web/package.json`、`web/src/main.tsx`、`web/src/styles.css`（只读）。
- **允许修改**：新增 `web/src/styles/*`、`web/src/ui/density.ts`、`web/src/ui/viewport.ts`；`main.tsx` 增加一行 `import './styles/index.css'` 与启动时的密度 / 视口初始化；`package.json` 增加 `lucide-react`；`styles.css` 仅在 `:root` 中追加 02 §7 的旧变量别名（旧变量名指向新 Token）——**若这会改变任何旧页面的颜色，则不加别名**，保持旧变量原值。
- **禁止修改**：任何页面与组件文件；`styles.css` 的其他内容。
- **实施要求**：①`tokens.css` 定义 02 §1–§4 全部 Token，`[data-density="comfortable"]` 覆盖 §4 的 F 列；②`density.ts`：读写 `localStorage['citus.ui.density']`、设置 `<html data-density>`、处理 UI-DENSITY-004；③`viewport.ts`：`useViewport()` 与 `<html data-vw data-vh>`（10 §1）；④`base.css`：字体族、`.num`、`box-sizing`；UI-LAYOUT-001 的全局规则写好但用 `html[data-shell="v2"]` 限定（TASK-030 才打开）。
- **验收标准**：①`getComputedStyle(document.documentElement).getPropertyValue('--row-h')` 在两种密度下分别为 `28px` / `34px`；②逐一核对 02 表中 Token 存在且值相同（写一个开发期脚本或手工列表）；③所有旧页面外观无变化（逐页截图对比）；④`npm run build` 通过。
- **回归范围**：全部页面外观（不应有任何变化）。

#### TASK-002 基础设施：快捷键、i18n 公共 key
- **目标**：`ui/shortcuts.ts`（UI-KEY-007）与 §5 的公共 key。
- **前置依赖**：TASK-001。
- **必读文档**：06 §1–§2、本文件 §5。
- **涉及源文件**：`web/src/lib/i18n.tsx`。
- **允许修改**：新增 `ui/shortcuts.ts`；向 `i18n.tsx` 字典追加 key。
- **禁止修改**：`i18n.tsx` 的现有 key、现有译文与机制。
- **实施要求**：①`useShortcut(combo, handler, { enabled, allowInInput })`：解析 `'Ctrl+Enter'` 这类字符串；`isComposing` 时忽略；Dialog 打开时按 UI-KEY-005 屏蔽（提供 `pushShortcutScope()` / `popShortcutScope()` 供 Dialog 使用）；开发模式下重复注册报错。②加入 §5 全部 key；已有同义 key 的不重复添加。
- **验收标准**：①单元级手测：注册 `Ctrl+S`，浏览器保存对话框不出现；②i18n 字典中 §5 每个 key 都能取到中英文；③TypeScript 的 `TKey` 类型包含新 key。
- **回归范围**：语言切换；全局搜索的 `Ctrl+K` 与 `/`。

### 阶段 1 · 公共组件

> 阶段 1 的每个任务：**允许修改** = 新增 `web/src/ui/<组件>.tsx`、`web/src/styles/ui-<组件>.css`、`ui/index.ts` 的导出、（TASK-019 之后）`/__ui` 展示页中本组件的展示区；**禁止修改** = 所有现有页面与旧组件（除任务明确说明者）。**验收标准**默认 = 对应组件规范的第 15 项全部通过 + UI-CMP-001～012。**回归范围**默认 = 无（不接入页面）。下面只写差异。

| Task | 目标（组件） | 前置 | 必读文档 | 特别要求 |
|---|---|---|---|---|
| TASK-010 | C-BUTTON、C-ICONBUTTON、C-TOOLTIP | 001、002 | components/01、components/06（C-TOOLTIP）、07 §1 | Tooltip 支持 Disabled 目标 |
| TASK-011 | C-FIELD（含 `FormGrid`）、C-INPUT、C-CHECKBOX、C-SEGMENTED | 010 | components/02、components/01（C-SEGMENTED）、03 §10 | — |
| TASK-012 | C-MENU、C-SELECT（共用弹层定位模块 `ui/popover.ts`） | 010 | components/01（C-MENU）、components/02（C-SELECT）、UI-CMP-007 | 定位逻辑从现有 `Combobox.tsx` 的 `place()` 提取为独立函数，**不修改** `Combobox.tsx` |
| TASK-013 | C-COMBOBOX、C-ACCOUNT、C-CUSTOMER / C-VENDOR、C-TAX、C-CURRENCY | 011、012 | components/02（C-COMBOBOX）、components/03 | 复制 `components/Combobox.tsx` 到 `ui/Combobox.tsx` 再改造；旧文件保留至 TASK-090。允许按 AI-RULE-002 ② 修改 `partyLabel.ts` 的写死文字。验收追加：C-COMBOBOX 项 15 ① 逐条对照旧组件 |
| TASK-014 | C-DATEPICKER | 011、012 | components/02（C-DATEPICKER） | 日期运算不引入库；复用 `lib/fiscalYear.ts` 中已有的日期工具（只读调用） |
| TASK-015 | C-MONEY、C-RATE | 011 | components/03、09 §1–§2 | 只用 `lib/money.ts` 做解析与格式化 |
| TASK-016 | C-DIALOG、C-CONFIRM、C-TOAST（C-DRAWER 不实现） | 010、011、002 | components/06、06 UI-KEY-005、03 §11 | 在应用根部挂载 Toast 与 Confirm 的宿主（改 `main.tsx` 或 `App.tsx` 最外层，仅增加宿主节点） |
| TASK-017 | C-MESSAGEBAR、C-LOADING、C-EMPTY、C-ERROR、C-BADGE、C-PANEL、C-TABS、C-SEARCHBOX、C-FILTERBAR | 010、011 | components/07、components/05（C-BADGE、C-PANEL）、components/04、09 §5 | C-BADGE 的业务封装从 `components/StatusBadge.tsx` 复制判定逻辑；`useListFilter` 复制到 `ui/SearchBox.tsx` 并去掉平滑滚动 |
| TASK-018 | C-DATAGRID | 017 | 05 §0、§A、09、11 UI-PERF-003 | 含窗口化、排序、选择、`rowKind`、金额列自适应（`ui/grid/measure.ts`）。验收追加 UI-PERF-003 |
| TASK-019 | 开发专用组件展示页 `/__ui` | 010–018 | 本文件 UI-IMPL-006 | 允许修改 `App.tsx`：仅在 `import.meta.env.DEV` 时注册该路由。展示 04 §1 每个已实现组件的全部变体与状态 |

### 阶段 2 · 可编辑表格

#### TASK-020 C-EDITGRID 核心：渲染、导航、编辑状态
- **目标**：`ui/grid/EditGrid.tsx`：列类型渲染、活动格、NAV / QUICK / FULL 三态、键盘矩阵、尾部空行不变式、焦点进出。
- **前置依赖**：TASK-013、014、015、018。
- **必读文档**：05 §0、§B.1–§B.3、§B.5、§B.6、§B.9；components/02、03；06。
- **涉及源文件**：`web/src/components/LineGrid.tsx`（只读，了解现有行为）。
- **允许修改**：新增 `ui/grid/EditGrid.tsx`、`ui/grid/editors.ts`、`styles/ui-editgrid.css`、`/__ui` 展示区。
- **禁止修改**：`LineGrid.tsx` 及任何页面。
- **实施要求**：UI-GRID-040～063、080～099、105、107～117、130～133、151～153；Props 严格按 §B.9。展示区提供一个与 P-JOURNAL 列相同的示例表与一个与 P-AR-INVOICE 列相同的示例表（使用假数据）。
- **验收标准**：05 §B.10 的第 1、2、3、6、10、11、12 项；UI-PERF-004 的「按键 ≤ 50ms（500 行）」。
- **回归范围**：无。

#### TASK-021 C-EDITGRID：区域选择、剪贴板、填充、行操作、撤销
- **前置依赖**：TASK-020。
- **必读文档**：05 §B.2（053–057）、§B.4、§B.5（090、100–105）。
- **允许修改**：`ui/grid/*`、展示区。
- **实施要求**：UI-GRID-053～057、070～077、090、100～105。
- **验收标准**：05 §B.10 第 4、7 项；粘贴 200×5 ≤ 500ms。
- **回归范围**：TASK-020 的验收项重测。

#### TASK-022 C-EDITGRID：校验、错误导航、合计行
- **前置依赖**：TASK-021。
- **必读文档**：05 §B.7、§B.8、§B.5（106、120–123）。
- **允许修改**：`ui/grid/*`、展示区。
- **实施要求**：UI-GRID-106、120～123、140～145、150、154；`EditGridHandle`。
- **验收标准**：05 §B.10 第 5、8、9 项，以及全部 12 项回归通过。
- **回归范围**：TASK-020、021 的验收项。

### 阶段 3 · 外壳与模板

#### TASK-030 Application Shell、嵌套路由、账套上下文、页面骨架
- **目标**：C-SHELL（Rail / TopBar / StatusBar）、C-PAGE、`useCompany()`；外壳只挂载一次。
- **前置依赖**：TASK-010、011、012、016、017。
- **必读文档**：03（全文）、10、11 UI-PERF-001、002、UI-PAGE-005、02 §6、本文件 §4。
- **涉及源文件**：`web/src/App.tsx`、`web/src/components/AppShell.tsx`、`web/src/components/GlobalSearch.tsx`、`web/src/main.tsx`。
- **允许修改**：新增 `ui/shell/*`、`styles/ui-shell.css`；改写 `App.tsx` 的路由组织为嵌套布局路由（**路径集合不变**）；`GlobalSearch.tsx` 仅替换样式类名与图标（把 `icon` 字段从 emoji 改为 Lucide 组件引用），逻辑不动；打开 `html[data-shell="v2"]`；用 `pg-legacy` 包裹所有尚未迁移的页面。
- **禁止修改**：各页面文件的内部实现；`GlobalSearch` 的搜索 / 缓存 / 键盘逻辑；导航项的显示条件；语言切换与 `setCompanyLanguage` 逻辑；登录 / 初始化判断流程。
- **实施要求**：UI-LAYOUT-001～024、080～082；导航项表逐项实现；用户菜单（密度、退出）；`CompanyContext` 提供现有 `company` 对象与 `isSysadmin`；版本号取 `/api/version`（若 `api.ts` 没有对应函数，在 `ui/shell/` 内用 `fetch` 实现，不改 `api.ts`）。
- **验收标准**：①03 表中的验收列；②UI-PERF-001、002 的验收；③每个旧页面在 `pg-legacy` 中功能照常（逐页走主流程）；④1279 / 1280 宽度下 Rail 行为；⑤键盘 `Ctrl+B`、`Ctrl+K`。
- **回归范围**：**全部页面的全部主流程**（本任务影响面最大）。

#### TASK-031 单据骨架与动作系统
- **目标**：C-DOCLAYOUT、C-DOCHEADER、C-TOTALS、C-ACTIONBAR、`ui/actions.ts`、脏状态守卫 `useDirtyGuard()`（UI-BUTTON-050～053）。
- **前置依赖**：TASK-022、030。
- **必读文档**：components/05、07（全文）、templates/T-TXN、06 UI-KEY-010～013、020。
- **允许修改**：新增 `ui/DocumentLayout.tsx` 等、`ui/actions.ts`、`ui/dirty.ts`、展示区。
- **实施要求**：`actions.ts` 导出 07 §3 中「本期 ✔」的动作构造函数与 `buildActionBar({ left, right })`（内部强制 UI-BUTTON-030 的顺序）；`useDirtyGuard(isDirty)` 实现路由拦截（`useBlocker`）与 `beforeunload`；`F6` 区域循环。
- **验收标准**：components/05 各组件第 15 项；07 §8 第 1、3、5、7 项（在展示页的示例上验证）。
- **回归范围**：无。

#### TASK-032 主数据骨架
- **目标**：T-MASTER 的布局组件 `ui/MasterLayout.tsx`（列表栏 + 编辑面板三态 + 覆盖层模式 + 面板底栏）。
- **前置依赖**：TASK-018、030、031。
- **必读文档**：templates/T-MASTER、templates/T-LIST、07 §6–7。
- **允许修改**：新增 `ui/MasterLayout.tsx`、样式、展示区。
- **验收标准**：T-MASTER §7（在展示页示例上验证）。
- **回归范围**：无。

### 阶段 4 · 模块迁移

> 阶段 4 的每个任务：**前置依赖** = 阶段 1–3 全部完成（表中只列额外依赖）；**必读文档** = AI-IMPLEMENTATION-RULES + 对应页面文档开头的「必读最小文档集合」；**允许修改** = 表中「源文件」列出的页面文件及其在 `pages/` 下新拆出的子文件、`styles/pg-*.css`、`i18n.tsx`（仅新增该页文档列出的 key）、`App.tsx` 中去掉该页的 `pg-legacy` 包裹；**禁止修改** = 其他页面、`ui/` 公共组件（发现公共组件缺陷 → 任务报告上报，不自行修改）、AI-RULE-002/003；**实施要求** = 页面文档全文；**验收标准** = 页面文档第 19 节 + 所继承模板的验收节 + [13-Acceptance-Checklist.md](13-Acceptance-Checklist.md) §B；**回归范围** = 表中所列。

| Task | 页面 | 源文件 | 额外依赖 | 回归范围 |
|---|---|---|---|---|
| TASK-040 | P-JOURNAL | `pages/LedgerPage.tsx` | — | 过账一张凭证后报表页数字正确 |
| TASK-041 | **由业务线取代，不执行**（见 [business-lines/BL-02-Tasks.md](business-lines/BL-02-Tasks.md)）· P-AR-INVOICE、P-AR-RECEIPT、P-AR-DOCS | `pages/ArPage.tsx`、`components/AllocationPanel.tsx`（逻辑迁入 `pages/settle/`，旧文件保留给尚未迁移的 AP 使用） | — | AP 页面仍可用（仍用旧 `AllocationPanel`）；全局搜索跳转到发票（`?q=`）；仪表盘应收数字 |
| TASK-042 | **由业务线取代，不执行**（见 [business-lines/BL-02-Tasks.md](business-lines/BL-02-Tasks.md)）· P-AP-BILL、P-AP-PAYMENT、P-AP-DOCS | `pages/ApPage.tsx`（复用 TASK-041 的 `pages/settle/` 组件，以配置区分 AR / AP） | TASK-041 | AR 页面全流程；全局搜索跳转到账单 |
| TASK-043 | P-BANK（三个 Tab） | `pages/BankPage.tsx` | — | 对账页能看到新录入的交易；`/reconcile?account=` 跳转 |
| TASK-044 | P-RECON | `pages/ReconcilePage.tsx` | — | 银行页入口；记住上次账户 |
| TASK-045 | P-CHART | `pages/ChartAccountPage.tsx` | TASK-032 | 各录入页科目选择器中出现新建 / 停用后的科目 |
| TASK-046 | **由业务线取代，不执行**（见 [business-lines/BL-02-Tasks.md](business-lines/BL-02-Tasks.md)）· P-CUSTOMERS、P-VENDORS | `pages/PartiesPage.tsx` | TASK-032 | AR / AP 选择器中出现新建的往来单位 |
| TASK-047 | P-REPORTS | `pages/ReportsPage.tsx` | — | 全局搜索 `?account=` 钻取 |
| TASK-048 | P-PERIODS | `pages/PeriodsPage.tsx` | — | 关闭期间后在凭证页过账该期间被后端拒绝并正确提示 |
| TASK-049 | P-PROFILE | `pages/ProfilePage.tsx` | — | 修改本位币 / 财年后其他页面的默认币种与财年标签 |
| TASK-050 | P-PAYROLL（三个 Tab） | `pages/PayrollPage.tsx` | TASK-032 | 定稿后凭证生成（报表数字）；非 admin 看不到导航项 |
| TASK-051 | P-DASHBOARD | `pages/DashboardPage.tsx` | — | 快捷入口跳转 |
| TASK-052 | P-HOME、P-COMPANIES | `pages/HomePage.tsx`、`pages/CompanyPage.tsx` | — | 进入账套；sysadmin 的「全部」范围 |
| TASK-053 | P-MEMBERS、P-ADMIN | `pages/MembersPage.tsx`、`pages/AdminPage.tsx` | — | 新建用户可登录；角色变更后权限生效 |
| TASK-054 | P-LOGIN、P-SETUP | `pages/LoginPage.tsx`、`pages/SetupPage.tsx`、`App.tsx`（仅 `loading` 占位改为 C-LOADING） | — | 登录、退出、首次初始化流程 |

> 应收、应付、客户、供应商的迁移改由业务线任务完成：[business-lines/BL-02-Tasks.md](business-lines/BL-02-Tasks.md)（TASK-100～191、TASK-B101～B135）。

### 阶段 5 · 收尾

#### TASK-080 国际化清扫
- **目标**：消除所有残留的写死文字。
- **前置依赖**：TASK-040～054。
- **必读文档**：UI-FONT-025、01 §5 A-12、本文件 §5。
- **涉及源文件**：`components/GlobalSearch.tsx`、`lib/partyLabel.ts`、`lib/currencies.ts`（`hint` 保持现状，不改）、`web/src` 全部。
- **允许修改**：把残留的写死界面文字替换为 `t(key)` 并补 key。
- **禁止修改**：`lib/api.ts` 中的中英文错误映射（它们本身就是双语数据）。
- **验收标准**：脚本扫描 `web/src`（排除注释、`i18n.tsx`、`api.ts` 的错误映射、`currencies.ts` 的 hint）无中文字符；切换 EN 后逐页检查无中文。
- **回归范围**：全部页面的文字显示。

#### TASK-090 删除旧代码
- **目标**：删除旧样式与旧组件。
- **前置依赖**：TASK-080。
- **涉及源文件**：`web/src/styles.css`、`components/LineGrid.tsx`、`components/Combobox.tsx`、`components/ListFilter.tsx`、`components/StatusBadge.tsx`、`components/AllocationPanel.tsx`、`components/AppShell.tsx`、`components/BankReconciliation.tsx`。
- **允许修改**：删除上述文件与 `main.tsx` 中对 `styles.css` 的引入；删除 `pg-legacy`；删除 02 §7 的别名。
- **实施要求**：删除前用全局搜索确认每个文件已无引用。`LineGrid.tsx` 导出的 `parseAmount` / `fmtAmount` 若仍被引用，说明某页面未迁移完，停止并上报。
- **验收标准**：`npm run build` 通过；`grep -rn "parseAmount\|fmtAmount\|window.confirm\|type=\"date\"\|type=\"number\"\|<select" web/src` 无结果；逐页外观与迁移后一致。
- **回归范围**：全部页面。

#### TASK-091 总验收
- **目标**：按 [13-Acceptance-Checklist.md](13-Acceptance-Checklist.md) 全量验收并出具报告。
- **前置依赖**：TASK-090。
- **允许修改**：无（只读验收；发现问题列入报告）。
- **验收标准**：13 全部条目有结论（通过 / 未通过 + 证据）。
