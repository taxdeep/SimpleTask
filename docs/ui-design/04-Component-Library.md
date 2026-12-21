# 04 · Component Library（组件库总则与索引）

> 每个组件的完整规范在 `components/` 目录。本文件定义所有组件共同遵守的规则与组件清单。
> 组件规范与本文件冲突时，以**组件规范**为准（继承规则见 [AI-IMPLEMENTATION-RULES.md](AI-IMPLEMENTATION-RULES.md) §3）。

## 1. 组件清单

实现目录：`web/src/ui/`（新建，一组件一文件，文件名 = 下表「实现文件」）。业务选择器放 `web/src/ui/selectors/`。

| 组件 ID | 名称 | 规范 | 实现文件 | 复用 / 替换现有实现 |
|---|---|---|---|---|
| C-BUTTON | Button | [components/01-buttons.md](components/01-buttons.md) | `Button.tsx` | 替换 `.primary` `.ghost` `.pill` `.btn-danger` `.btn-secondary` `.linkish` |
| C-ICONBUTTON | IconButton | 同上 | `IconButton.tsx` | 替换 `.linegrid-del`、`.combo-clear` 等 |
| C-MENU | Menu（含 More Actions） | 同上 | `Menu.tsx` | 新增 |
| C-SEGMENTED | SegmentedControl | 同上 | `Segmented.tsx` | 替换 `.lang-switch`、`.scope-tabs` |
| C-FIELD | Field（标签 + 控件 + 错误） | [components/02-inputs.md](components/02-inputs.md) | `Field.tsx` | 替换各页手写 `<label>` 结构 |
| C-INPUT | Input | 同上 | `Input.tsx` | 替换裸 `<input>` |
| C-SELECT | Select | 同上 | `Select.tsx` | 替换裸 `<select>` |
| C-COMBOBOX | ComboBox | 同上 | `Combobox.tsx` | **改造**现有 `components/Combobox.tsx`（保留搜索与键盘逻辑） |
| C-DATEPICKER | DatePicker | 同上 | `DatePicker.tsx` | 替换 `<input type="date">` |
| C-CHECKBOX | Checkbox | 同上 | `Checkbox.tsx` | 替换裸 `<input type="checkbox">`、未定义的 `.check` |
| C-SEARCHBOX | SearchBox | 同上 | `SearchBox.tsx` | **改造** `components/ListFilter.tsx`（保留 `useListFilter` 的 `?q=`） |
| C-MONEY | MoneyInput | [components/03-accounting-inputs.md](components/03-accounting-inputs.md) | `MoneyInput.tsx` | 新增（现为普通 input） |
| C-CURRENCY | CurrencySelector | 同上 | `selectors/CurrencySelector.tsx` | 封装 C-COMBOBOX `freeText` + `lib/currencies.ts` |
| C-RATE | ExchangeRateInput | 同上 | `RateInput.tsx` | 新增 |
| C-ACCOUNT | AccountSelector | 同上 | `selectors/AccountSelector.tsx` | 封装 C-COMBOBOX + `accountOptions()` |
| C-CUSTOMER | CustomerSelector | 同上 | `selectors/PartySelector.tsx` | 封装 C-COMBOBOX + `partyOptions()` |
| C-VENDOR | VendorSelector | 同上 | 同上（`kind="vendor"`） | 同上 |
| C-TAX | TaxCodeSelector | 同上 | `selectors/TaxCodeSelector.tsx` | 封装 C-COMBOBOX + `taxOptions()` |
| C-ITEM | ItemSelector | 同上 | —（**预留，本期不实现**，见 OQ-06） | — |
| C-TABS | Tabs | [components/04-navigation.md](components/04-navigation.md) | `Tabs.tsx` | 替换用 `.pill` 做的页签 |
| C-FILTERBAR | FilterBar | 同上 | `FilterBar.tsx` | 新增 |
| C-DATAGRID | DataGrid（只读表格） | [05-Data-Grid.md](05-Data-Grid.md) §A | `DataGrid.tsx` | 替换各页手写 `<table>` |
| C-EDITGRID | EditableDataGrid | [05-Data-Grid.md](05-Data-Grid.md) §B | `EditGrid.tsx` | **替换** `components/LineGrid.tsx`（保留粘贴 / 填充的数据接口） |
| C-DOCLAYOUT | DocumentLayout | [components/05-document.md](components/05-document.md) | `DocumentLayout.tsx` | 替换 `.entry-doc` |
| C-DOCHEADER | DocumentHeader | 同上 | `DocumentHeader.tsx` | 替换 `.entry-head` |
| C-TOTALS | TotalsPanel | 同上 | `TotalsPanel.tsx` | 替换 `.entry-total` |
| C-ACTIONBAR | ActionBar | 同上 | `ActionBar.tsx` | 替换 `.entry-actions` |
| C-BADGE | StatusBadge | 同上 | `Badge.tsx` | **改造** `components/StatusBadge.tsx`（保留状态判定逻辑） |
| C-PANEL | Panel | 同上 | `Panel.tsx` | 替换 `.card` |
| C-DIALOG | Dialog | [components/06-overlays.md](components/06-overlays.md) | `Dialog.tsx` | 新增 |
| C-CONFIRM | ConfirmDialog | 同上 | `confirm.tsx` | 替换 `window.confirm` |
| C-DRAWER | Drawer | 同上 | `Drawer.tsx` | 新增（实例：T-DOC 右侧栏与会计分录、T-AGING 明细，见业务线） |
| C-TOAST | Toast | 同上 | `toast.tsx` | 替换各页 `.ok` 消息 |
| C-TOOLTIP | Tooltip | 同上 | `Tooltip.tsx` | 替换 `title` 属性 |
| C-MESSAGEBAR | MessageBar | [components/07-feedback.md](components/07-feedback.md) | `MessageBar.tsx` | 替换各页 `.error` 块 |
| C-LOADING | Loading | 同上 | `Loading.tsx` | 替换「加载中…」文字 |
| C-EMPTY | EmptyState | 同上 | `EmptyState.tsx` | 替换 `.empty` |
| C-ERROR | ErrorState | 同上 | `ErrorState.tsx` | 新增 |
| C-SPLITBUTTON | SplitButton | [components/08-business-line.md](components/08-business-line.md) | `SplitButton.tsx` | 新增（业务线） |
| C-DATERANGE | DateRangePicker | 同上 | `DateRange.tsx` | 新增（业务线） |
| C-FLOW | ProcessFlow | 同上 | `Flow.tsx` | 新增（业务线） |
| C-TIMELINE | Timeline | 同上 | `Timeline.tsx` | 新增（业务线） |
| C-SHELL | AppShell（Rail / TopBar / StatusBar） | [03-Layout-System.md](03-Layout-System.md) | `shell/AppShell.tsx` | **改造** `components/AppShell.tsx` |
| C-PAGE | Page（PageHeader / Toolbar / Body 骨架） | [03-Layout-System.md](03-Layout-System.md) | `shell/Page.tsx` | 新增 |

不改动、原样保留的现有模块：`components/GlobalSearch.tsx`（仅换样式类与图标）、`components/Highlight.tsx`、`components/AllocationPanel.tsx`（按 T-ALLOC 重排版，逻辑不变）、`lib/*` 全部。
删除：`components/BankReconciliation.tsx`（未被任何页面引用的死代码，TASK-090）。

## 2. 通用规则（所有组件）

| 编号 | 级别 | 规则 | 验收 |
|---|---|---|---|
| UI-CMP-001 | MUST | 页面 MUST 只使用 §1 清单内的组件构建界面；MUST NOT 在页面文件里写裸 `<button>`、`<input>`、`<select>`、`<table>`、内联 `style`（动态列宽 / 定位除外）。 | `grep -n "<button\|<input\|<select\|<table\|style={{" web/src/pages` 无结果（动态定位除外须注释 `/* ui-exception: 原因 */`）。 |
| UI-CMP-002 | MUST | 每个组件只接受规范「可配置项」列出的 props。MUST NOT 暴露 `style`；`className` 只允许用于布局（宽度、flex），不得覆盖颜色 / 高度 / 字号。 | 代码审查。 |
| UI-CMP-003 | MUST | 所有可交互组件可用键盘到达并操作，焦点可见（UI-STATE-008）。MUST NOT 用 `outline: none` 而不提供替代焦点样式。 | 仅用键盘可完成每个页面的主流程。 |
| UI-CMP-004 | MUST | 组件尺寸只由 Token 决定；同一组件在所有页面外观一致。唯一尺寸变体是 `size="sm"`（`--control-h-sm`），只允许用于：表格行内、Toolbar 内的次要按钮。 | — |
| UI-CMP-005 | MUST | Disabled 与 Read-only 是两个不同状态。Read-only：可聚焦、可选中复制、不可改、背景 UI-STATE-002。Disabled：不可聚焦、UI-STATE-009。已过账单据的字段用 Read-only，不用 Disabled。 | — |
| UI-CMP-006 | MUST | 加载中的按钮保持原宽度（文字不变，左侧图标位换成 `Loader2`，没有图标位的在文字左侧加），并设为 `aria-busy` + 不可重复点击。MUST NOT 用改文案（如「保存中…」）导致宽度变化。 | 点击前后按钮 `offsetWidth` 差 ≤ 0（见 UI-BUTTON-004 的最小宽度）。 |
| UI-CMP-007 | MUST | 弹出层（Menu、ComboBox 菜单、DatePicker 面板、Tooltip）一律用 `createPortal` 渲染到 `document.body`，`position: fixed`，随滚动 / 缩放重新定位；下方空间 < 菜单高度且上方更大时翻到上方（沿用现有 Combobox 的 `place()` 逻辑）。 | 表格底部行打开下拉不被裁剪。 |
| UI-CMP-008 | MUST | 文字溢出：单行控件与单元格一律 `white-space: nowrap; overflow: hidden; text-overflow: ellipsis`，并在溢出时提供 Tooltip 显示全文。**金额、汇率、数量不允许省略号**（见 UI-ACC-030）。 | — |
| UI-CMP-009 | MUST | 所有文案通过 `t(key)`。组件自带文案的 key 前缀为 `ui.`（清单见 [12-Implementation-Guide.md](12-Implementation-Guide.md) §5）。 | 切到 EN 后界面无中文残留。 |
| UI-CMP-010 | MUST | 可访问性最低要求：表单控件有关联 `<label>` 或 `aria-label`；Dialog 有 `role="dialog"` `aria-modal` `aria-labelledby`；错误控件 `aria-invalid="true"` + `aria-describedby` 指向错误文字；图标按钮有 `aria-label`。 | — |
| UI-CMP-011 | MUST NOT | 组件不得自带业务逻辑（金额计算、汇率换算、税额计算、状态判定）。这些只来自现有 `lib/` 与后端返回值。 | — |
| UI-CMP-012 | MUST | 组件 MUST NOT 引入第三方 UI / 表格 / 日期 / 状态管理库。唯一允许新增的依赖是 `lucide-react`（UI-ICON-001）。 | `package.json` dependencies 仅多 `lucide-react`。 |

## 3. 组件规范的统一格式

每个组件按以下 15 项描述（表格行的固定顺序）：

1. **ID** 2. **用途** 3. **禁止用途** 4. **尺寸** 5. **结构** 6. **状态** 7. **鼠标交互** 8. **键盘交互** 9. **焦点行为** 10. **校验行为** 11. **Loading / Error** 12. **可配置项（props）** 13. **组合规则** 14. **现有实现** 15. **验收标准**

「状态」一项若写「标准控件状态」，指 UI-STATE-001/002/008/009/010 全部适用。
