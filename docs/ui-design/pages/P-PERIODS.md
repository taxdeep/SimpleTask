# P-PERIODS · 会计期间

**必读最小文档集合**：[AI-IMPLEMENTATION-RULES.md](../AI-IMPLEMENTATION-RULES.md) → [02-Design-Tokens.md](../02-Design-Tokens.md) → [templates/T-SETTINGS.md](../templates/T-SETTINGS.md) → [templates/T-DIALOG.md](../templates/T-DIALOG.md) → [05-Data-Grid.md](../05-Data-Grid.md) §0、§A → [components/06-overlays.md](../components/06-overlays.md)（C-DIALOG、C-CONFIRM）→ [07-Action-System.md](../07-Action-System.md) §5、§7 → [09-Accounting-Display.md](../09-Accounting-Display.md) §5 → 本文件。

## 1. Page ID

`P-PERIODS`（含对话框 `D-PERIOD-OPEN-YEAR`）

## 2. 页面名称

会计期间（Accounting Periods）。导航项 `nav.periods`；页面标题 `period.title`。

## 3. 当前源文件路径

`web/src/pages/PeriodsPage.tsx`（状态 `periods` `closeYear` `openYear`；函数 `refresh` `handleAdvance` `handleYearEnd` `handleMonthClose` `handleOpenYear` `advanceKey`；派生 `years`）。路由 `/c/:companyID/periods`。API：`listPeriods`、`setPeriodStatus`、`monthEndClose`、`yearEndClose`、`openFiscalYear`。类型 `PeriodInfo`。当前财年来自 `useFiscalYear(companyID).year`。

## 4. 继承的页面模板

T-SETTINGS，按 UI-TPL-SETTINGS-005：本页**只有立即生效的命令，没有可保存字段，因此不渲染 ActionBar**。
例外（DD-051）：期间表格所在 C-PANEL 为 `fill`、由表格自身滚动（Body 不整体滚动），以保证表头与上方的年结面板固定可见 —— 这偏离 UI-TPL-SETTINGS-001「Body 纵向滚动」。

## 5. 使用的公共组件

C-PAGE、C-PANEL、C-FIELD、C-SELECT、C-INPUT（`int`）、C-DATAGRID、C-BADGE、C-BUTTON、C-DIALOG、C-CONFIRM、C-TOAST、C-MESSAGEBAR、C-LOADING、C-EMPTY、C-ERROR、C-TOOLTIP。

## 6. 页面结构示意图

```
┌ PageHeader：会计期间                                           [开启财年…] ┐
├ MessageBar ───────────────────────────────────────────────────────────────┤
│ ┌ Panel「年结结转」（高度固定）────────────────────────────────────────────┐│
│ │ 财年 [2026 ▾]  [年结结转]   把当年收入费用结转到留存收益，并关闭该年度…  ││
│ └──────────────────────────────────────────────────────────────────────────┘│
│ ┌ Panel padding=none fill ─────────────────────────────────────────────────┐│
│ │ 财年 │ 期间 │ 起始       │ 结束       │ 状态     │ 操作                  ││
│ │ 2027 │    1 │ 2027-01-01 │ 2027-01-31 │ [开放]   │ 月结   锁定           ││
│ │ 2026 │   12 │ 2026-12-01 │ 2026-12-31 │ [开放]   │ 月结   锁定           ││
│ │ 2026 │   11 │ 2026-11-01 │ 2026-11-30 │ [锁定]   │        关闭           ││
│ │ 2026 │   10 │ 2026-10-01 │ 2026-10-31 │ [关闭]   │                       ││
│ │ …（唯一滚动区）                                                          ││
│ └──────────────────────────────────────────────────────────────────────────┘│
├ StatusBar：共 36 个期间                              CAD · FY2026 · v0.04   ┤

D-PERIOD-OPEN-YEAR（sm）
┌ 开启财年                                   [X] ┐
│ 财年 *         [2024    ]                      │
│                本财年和下一财年会自动创建；…    │
├────────────────────────────────────────────────┤
│                          [取消]  [开启财年]    │
└────────────────────────────────────────────────┘
```

## 7. 布局及尺寸

Body 为纵向 flex，间距 `--section-gap`：①「年结结转」C-PANEL（标题 `period.yearEnd`，宽 100%，内容一行：C-FIELD `layout="top"` 省略 —— 这里用**内联标签**排法：标签 `period.year`（`--text-sm` `--color-text-secondary`）+ C-SELECT（`sm` 96px）+ 按钮 + 说明文字 `period.yearEndHint`（`--text-sm` `--color-text-muted`，单行省略 + Tooltip），控件间距 `--space-2`）；②期间表格 C-PANEL（`padding="none"` `fill`）。现有源码中的内联样式（`style={{ marginBottom: 12, alignItems: 'center' }}`、`style={{ width: 96 }}`）全部删除。

## 8. 字段定义表

| 字段名称 | 所属区域 | 顺序 | 控件类型 | 宽度 | 对齐 | 默认值来源 | 必填 | 可编辑 | Tab 序 | 验证规则来源 |
|---|---|---|---|---|---|---|---|---|---|---|
| `period.year` 财年（年结对象） | 「年结结转」面板 | 1 | C-SELECT；选项 = 现有逻辑 `years.includes(currentYear) ? years : [currentYear, ...years]`（降序），label = 年份数字 | sm | 左 | `closeYear ?? currentYear`（现有） | 是 | 是 | 2 | 无（必有值） |
| `period.year` 财年（开启对象） | D-PERIOD-OPEN-YEAR | 1 | C-INPUT `type="int"`（`maxLength=4`；placeholder = `String((years[years.length-1] ?? currentYear) - 1)`，现有）；`hint` = `period.openYearHint` | sm | 右 | `''`（每次打开为空，UI-TPL-DIALOG-005） | 是 | 是 | 1 | 现有 `handleOpenYear`：`!Number.isInteger(y) \|\| y < 1900` → `period.openYearBad`（显示在字段下） |

年份较多（> 12）时「年结对象」仍用 C-SELECT（选项是用户熟知的连续年份；登记为 DD-052 的同类例外）。

新增文案：

| key | 中文 | English |
|---|---|---|
| `period.actions` | 操作 | Actions |
| `period.count` | 共 {n} 个期间 | {n} periods |
| `period.label` | {year}-P{no} | {year}-P{no} |
| `period.confirm.advance.title` | 将 {label} 由“{from}”改为“{to}”？ | Change {label} from "{from}" to "{to}"? |
| `period.confirm.lock.body` | 锁定后普通凭证不能再记入该期间。 | Regular entries can no longer be posted to this period. |
| `period.confirm.close.body` | 关闭后该期间不能再记入任何凭证，且无法在此页面重新打开。 | No entries can be posted to this period, and it cannot be reopened from this page. |
| `period.confirm.month.title` | 对 {label} 执行月结？ | Run month-end close for {label}? |
| `period.confirm.year.title` | 对 {year} 财年执行年结结转？ | Run year-end close for fiscal year {year}? |
| `period.run.month` | 执行月结 | Run month-end |
| `period.run.year` | 执行年结 | Run year-end |
| `period.toast.advanced` | {label} 已{to} | {label} is now {to} |
| `period.toast.monthEntry` | {label} 月结完成 · 凭证 {no} | Month-end close done for {label} · Entry {no} |
| `period.toast.monthNothing` | {label} 月结完成（无可结转） | Month-end close done for {label} (nothing to close) |
| `period.toast.yearEntry` | {year} 年结完成 · 凭证 {no} | Year-end close done for {year} · Entry {no} |
| `period.toast.yearNothing` | {year} 年结完成（无可结转） | Year-end close done for {year} (nothing to close) |
| `period.toast.opened` | 已开启 {year} 财年（{n} 个期间） | Fiscal year {year} opened ({n} periods) |

现有源码中写死的文字：`'加载失败'`、`'操作失败'`、`'年结失败'`、`'月结失败'`、成功文案中的 `凭证`、确认框里直接显示的英文状态值（`statusLabel` 的 `open` / `locked` / `closed`，应为 `t('period.status.*')`）。

## 9. 表格列定义表

C-DATAGRID，行类型 `PeriodInfo`，`rowKey = p.id`。排序固定（不可排序）：财年降序，财年内按后端返回顺序（现有 `years` 降序 + `periods.filter`）。无合计行。

| 列名称 | 顺序 | 默认宽 | 最小宽 | 最大宽 | 自适应 | 数据类型 | 编辑方式 | 对齐 | 数字格式 | 冻结 | 可见性 |
|---|---|---|---|---|---|---|---|---|---|---|---|
| `period.year` 财年 | 1 | 72 | 72 | 72 | 固定 | `int`（不加千分位） | 只读 | 左 | — | — | 始终 |
| `period.no` 期间 | 2 | 64 | 64 | 64 | 固定 | `int` | 只读 | 右 | — | — | 始终 |
| `period.start` 起始 | 3 | 112 | 112 | 112 | 固定 | `date` | 只读 | 左 | UI-ACC-050 | — | 始终 |
| `period.end` 结束 | 4 | 112 | 112 | 112 | 固定 | `date` | 只读 | 左 | UI-ACC-050 | — | 始终 |
| `period.status` 状态 | 5 | 96 | 96 | 96 | 固定 | `badge`：`open` → success、`locked` → warning、`closed` → neutral；文案 `period.status.<值>`（UI-ACC-040） | 只读 | 左 | — | — | 始终 |
| `period.actions` 操作 | 6 | — | 200 | — | flex | `actions`（`link` 按钮，左对齐，间距 `--space-3`） | 见 §10 | 左 | — | — | 始终 |

每个财年的第一行上方画 1px `--color-border-strong`（年度分界；用 `rowKind` 不适用，改为给该行加 `border-top`）。当前财年（`fiscal_year === currentYear`）的行「财年」单元格字重 600。

## 10. 按钮定义表

| 按钮 | 位置 | 变体 | 文案 key | 快捷键 | 可用 / 渲染条件 | 确认（07 §5） | 操作后 |
|---|---|---|---|---|---|---|---|
| 开启财年… | PageHeader 右 | secondary | `period.openYear` | `Alt+N` | 非提交中 | —（打开 D-PERIOD-OPEN-YEAR） | 见下行 |
| 开启财年（对话框主操作） | D-PERIOD-OPEN-YEAR 底栏 | primary | `period.openYear` | `Enter` / `Ctrl+Enter` | — | 无 | `openFiscalYear(companyID, y)`；`res.created > 0` → 关闭，Toast `period.toast.opened`，刷新；`created === 0` → 对话框保持打开，字段下显示 `period.openYearExists`（现有该情形是一条成功样式的提示，这里作为字段提示以便用户改输入） |
| 年结结转 | 「年结结转」面板 | secondary | `period.yearEnd` | — | 非提交中 | C-CONFIRM：标题 `period.confirm.year.title`，正文 `period.yearEndHint`，确认按钮 `period.run.year`，**danger** | `yearEndClose(companyID, closeYear ?? currentYear)`；`res.entry_id` 有值 → Toast `period.toast.yearEntry`（`no = res.entry_no`），否则 `period.toast.yearNothing`；刷新（UI-BUTTON-069） |
| 月结 | 表格行内 | link | `period.monthClose`（Tooltip `period.monthCloseHint`） | — | 仅 `status === 'open'` 的行渲染（现有） | C-CONFIRM：标题 `period.confirm.month.title`，正文 `period.monthCloseHint`，确认按钮 `period.run.month`，非 danger | `monthEndClose(companyID, p.id)` → Toast `period.toast.monthEntry` / `monthNothing`；刷新 |
| 锁定 | 表格行内 | link | `period.advance.locked` | — | 仅 `status === 'open'` 的行渲染 | C-CONFIRM：标题 `period.confirm.advance.title`，正文 `period.confirm.lock.body`，确认按钮 `period.advance.locked`，非 danger | `setPeriodStatus(companyID, p.id, 'locked')` → Toast `period.toast.advanced`；刷新 |
| 关闭 | 表格行内 | link（`--color-error` 文字） | `period.advance.closed` | — | 仅 `status === 'locked'` 的行渲染 | C-CONFIRM：正文 `period.confirm.close.body`，确认按钮 `period.advance.closed`，**danger**（界面上没有重新打开的入口，视为不可撤销） | `setPeriodStatus(companyID, p.id, 'closed')` → 同上 |

行内按钮的排列（UI-GRID-021 的「该类记录永远不适用则留空」）：操作列内固定两个槽位 —— 槽 1「月结」（宽 48px）、槽 2「锁定 / 关闭」；`open` 行：月结 + 锁定；`locked` 行：槽 1 留空 + 关闭；`closed` 行：两槽皆空。这样同一动作在各行的 x 坐标一致。
任一命令执行中（现有 `busy`）：所有命令按钮 Disabled（`ui.action.busy`），表格顶部 C-LOADING `bar`。
本页没有「重新打开期间」（现有界面与 `advanceKey` 都只支持 open → locked → closed；见 OQ-43）。

## 11. Tab 顺序及默认焦点

默认焦点：「年结结转」面板的财年 C-SELECT（T-SETTINGS：第一个可编辑字段）。顺序：开启财年… → 财年 Select → 年结结转 → 表格（Current 行）→ 行内按钮（月结 → 锁定 / 关闭）。表格内 ↑↓ 移动行；`Tab` 进入 Current 行的行内按钮。对话框内：财年 → 取消 → 开启财年。

## 12. 用户操作流程

1. 进入：`listPeriods(companyID)`。
2. 锁定 / 关闭某期间：选中行 → `Tab` 到按钮 → `Enter` → 确认。
3. 月结：`open` 行的「月结」→ 确认 → 完成后该期间状态由后端更新（现有提示「结平本期收入费用并锁定期间」）。
4. 年结：选择财年 → 「年结结转」→ 确认（默认焦点在「取消」）。
5. 开启财年：`Alt+N` → 输入四位年份 → `Enter`。
6. 所有操作成功后重新 `listPeriods`，保持滚动位置与 Current 行。

## 13. 不同业务状态下的页面表现

| 期间状态 | 徽标 | 行内可用命令 |
|---|---|---|
| `open` | success · `period.status.open` | 月结、锁定 |
| `locked` | warning · `period.status.locked` | 关闭 |
| `closed` | neutral · `period.status.closed` | 无 |

## 14. 加载、空数据及异常状态

| 情形 | 表现 |
|---|---|
| 首次加载 | 表格 `skeleton-table`；年结面板的 Select 只含 `currentYear` |
| 加载失败 | 表格 C-ERROR + 重试 |
| 无期间 | C-EMPTY `none`：标题 `period.empty`，按钮 `period.openYear`（打开对话框） |
| 命令失败（后端拒绝，如存在未过账项、期间顺序不允许等） | 页面 C-MESSAGEBAR 显示 `e.message`；数据不变 |
| 开启财年失败 | 对话框内 C-MESSAGEBAR；保持打开 |
| 无权限角色 | 前端不预判（现有所有角色都能看到按钮）；后端 403 → MessageBar（OQ-43） |

## 15. 不同窗口尺寸下的表现

列最小宽之和 = 72+64+112+112+96+200 = 656px，在 1024 宽（可用 952px）下无横向滚动。表格不限制最大宽度（T-SETTINGS 含表格的 Panel 宽 100%）；「年结结转」面板宽 100%，其说明文字在窄屏下省略并由 Tooltip 给出全文。高 < 720：年结面板高度不变，表格至少显示表头 + 3 行。

## 16. 与其他页面的一致性要求

- 期间标签格式 `{year}-P{no}`（UI-ACC-051，与现有确认 / 提示文字一致；P-REPORTS 科目明细用 `P` 后两位补零的现有格式，各自保持）。
- 状态徽标 tone 与 UI-ACC-040 一致。
- 命令确认方式与 P-RECON、P-PAYROLL 相同（C-CONFIRM）。

## 17. 必须保留的现有功能

1. 列出所有财年的全部期间（财年降序）：财年、期间号、起止日期、状态。
2. 期间状态单向推进：开放 → 锁定 → 关闭（逐期，需确认）。
3. 对开放期间执行月结（需确认），结果提示含凭证号或「无可结转」。
4. 选择财年执行年结结转（需确认），结果提示含凭证号或「无可结转」。
5. 开启（创建）过去或未来某一财年的期间；年份校验（整数且 ≥ 1900）；已存在时提示。
6. 命令执行期间禁止并发操作；完成后刷新。

## 18. 禁止修改的内容

- `listPeriods` / `setPeriodStatus` / `monthEndClose` / `yearEndClose` / `openFiscalYear` 的调用方式与参数。
- 状态推进方向与各按钮的出现条件（`advanceKey`、月结仅 `open`）。
- 年结对象的默认值与选项逻辑；开启财年的校验条件。
- `lib/fiscalYear.ts`、`lib/useFiscalYear.ts`。
- 不得新增：重新打开期间、批量锁定、期间筛选、自定义期间起止日。
- 后端任何代码。

## 19. 验收标准

1. 36 个以上期间时：PageHeader、年结面板、表头固定，只有表格滚动。
2. 每个命令都经 C-CONFIRM；年结与「关闭」的确认默认焦点在「取消」；确认文字中的状态为当前界面语言（不出现 `open` / `locked` 原始值）。
3. 各命令的 API 调用与参数同改造前。
4. 命令成功后表格滚动位置与 Current 行不变，状态徽标更新。
5. 开启财年输入 `19` → 字段下显示 `period.openYearBad`，不发请求；输入已存在年份 → 显示 `period.openYearExists`，对话框不关闭。
6. 同一动作在各行的水平位置一致（「月结」始终在槽 1）。
7. 文件内无内联 `style`、无 `window.confirm`；切 EN 无中文残留。
