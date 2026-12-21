# T-REPORT · 报表页模板

> 必读：[03-Layout-System.md](../03-Layout-System.md)、[05-Data-Grid.md](../05-Data-Grid.md) §0 与 §A、[09-Accounting-Display.md](../09-Accounting-Display.md) §3、[components/04-navigation.md](../components/04-navigation.md)。

## 1. 结构

```
┌ PageHeader ───────────────────────────────────────────────────────────┐
│ 报表   FY2026 · 截至 2026-12-19                                        │
├ Tabs ─────────────────────────────────────────────────────────────────┤
│ 试算平衡 │ 资产负债表 │ 损益表 │ 科目明细                               │
├ Toolbar ──────────────────────────────────────────────────────────────┤
│ 报表参数（若有）   说明文字（一行，muted）                 ✓ 已平衡     │
├ MessageBar（不平衡时：error，不可关闭）────────────────────────────────┤
├ Body ─────────────────────────────────────────────────────────────────┤
│ ┌ Panel padding=none fill ─────────────────────────────────────────┐ │
│ │ 表头（固定）  代码 │ 名称 │ … │ 借方 │ 贷方 │ 余额                │ │
│ │ ▌分组标题行（heading）                                            │ │
│ │   数据行（代码可点击钻取）                                         │ │
│ │   小计行（subtotal）                                              │ │
│ │ …（唯一滚动区）                                                   │ │
│ │ 合计行（tfoot，固定，total）                                      │ │
│ └──────────────────────────────────────────────────────────────────┘ │
├ StatusBar ────────────────────────────────────────────────────────────┤
```

没有 ActionBar。

## 2. 规则

| 编号 | 级别 | 规则 |
|---|---|---|
| UI-TPL-REPORT-001 | MUST | 每个报表是一个 Tab；Tab 写入 `?view=`（取值 `trial` `balance` `income` `detail`）。每个 Tab 面板内只有一个 C-DATAGRID（报表行型用 `rowKind`，样式见 UI-ACC-020）。 |
| UI-TPL-REPORT-002 | MUST | 报表内容、分组、小计、合计、平衡判定的**算法全部沿用现有代码**（`natural()`、`netUnits()`、`sumUnits()` 等）；本模板只规定呈现。 |
| UI-TPL-REPORT-003 | MUST | Toolbar 左侧：该报表的参数控件（本期各报表都没有用户可选参数 —— 财年取自 `useFiscalYear`；「科目明细」有一个 C-ACCOUNT 用于切换科目 —— 这是新增的入口控件，选项取已加载的试算平衡行，选中后调用现有 `loadDetail`；见 DD-014），其后是一行说明（现有 `report.*Hint` 文案，`--text-sm` `--color-text-muted`，单行省略 + Tooltip）。Toolbar 右侧：平衡状态（有平衡校验的报表）：平衡 → C-BADGE `success` + 现有文案；不平衡 → C-BADGE `error` + 差额，同时 MessageBar 显示现有不平衡文案与差额（UI-ACC-021）。 |
| UI-TPL-REPORT-004 | MUST | PageHeader 说明文字：`{财年标签} · {t('report.asOf')} {date}`（沿用现有显示的 `year` 与 `today`）。 |
| UI-TPL-REPORT-005 | MUST | 钻取：科目代码单元格是 `link` 按钮；点击 / 在 Current 行按 `Enter` → 切到「科目明细」Tab 并加载该科目（现有 `loadDetail`），URL 写入 `?view=detail&account={code}`。「科目明细」Tab 的 Toolbar 左侧有 `返回` 按钮（`ghost`，`ArrowLeft`，回到进入前的 Tab；直接打开时回到试算平衡）。 |
| UI-TPL-REPORT-006 | MUST | 报表表格不可排序（顺序有会计含义）；不显示行 Hover 以外的交互暗示；计算行按 UI-ACC-020。 |
| UI-TPL-REPORT-007 | MUST | 金额列宽 144px；代码列 96px；名称列 `flex`（`minWidth` 240）。多个合计（如「资产合计」「负债与权益合计」）都放在 `<tfoot>` 中固定显示。 |
| UI-TPL-REPORT-008 | MUST | 三张主报表的数据在进入页面时一次并行加载（现有行为），切换 Tab 不重新请求。「科目明细」按科目请求。 |
| UI-TPL-REPORT-009 | MUST NOT | 本期没有打印 / 导出 / 自定义期间 / 比较期（OQ-04、OQ-13）；不得渲染这些控件。 |

## 3. 焦点顺序

初始焦点：当前 Tab 的表格（第一条数据行）。Tab 序列：Tabs → Toolbar 控件 → 表格。表格内 ↑↓ 移动，`Enter` 钻取。`Alt+1…4` 切换报表。

## 4. 响应式

| 视口宽 | 表现 |
|---|---|
| ≥ 1280 | 标准。表格占满宽度，名称列吸收剩余。 |
| 1024–1279 | 试算平衡的「类型」列隐藏；其余不变。 |

## 5. 状态

首次加载：`skeleton-table`。加载失败：C-ERROR。无数据：C-EMPTY（文案 `report.empty`「本财年还没有已过账的凭证」）。科目明细未选科目：C-EMPTY（现有文案 `report.noDetail`）。

## 6. 使用的组件

C-PAGE、C-TABS、C-PANEL、C-DATAGRID、C-ACCOUNT、C-BADGE、C-BUTTON、C-MESSAGEBAR、C-LOADING、C-EMPTY、C-ERROR、C-TOOLTIP。

## 7. 验收

1. 各报表的每个数字与改造前逐一相同（用同一账套对照）。
2. 200 个科目时表头与全部合计行固定可见。
3. 切换 Tab 无请求、无闪烁；刷新后停留在同一 Tab（及同一科目）。
4. 不平衡时同时出现红色徽标与 MessageBar。
