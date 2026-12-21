# T-DOCLIST · 业务单据列表模板（T-LIST 的扩展）

> 必读：[T-LIST.md](T-LIST.md)（本模板继承其全部规则，只写差异）、[business-lines/BL-00-Overview.md](../business-lines/BL-00-Overview.md) §4～§6、[05-Data-Grid.md](../05-Data-Grid.md) §A、[09-Accounting-Display.md](../09-Accounting-Display.md)、[components/08-business-line.md](../components/08-business-line.md)（C-DATERANGE、C-SPLITBUTTON）。
> 使用者：P-AR-QUOTE / ORDER / INVOICE / RECEIPT / CREDIT、P-AP-ORDER / BILL / PAYMENT / CREDIT 的列表子视图，以及 P-AR-CUSTOMER / P-AP-VENDOR 的列表子视图。

## 1. 结构

```
┌ PageHeader ─────────────────────────────────────────────────────────────────────┐
│ 发票                                                          [导出 ▾] [+ 新建发票] │
├ 状态条（C-SEGMENTED，计数）─────────────────────────────────────────────────────┤
│ 全部 1,024 │ 未结清 86 │ 已逾期 12 │ 部分结清 9 │ 已结清 905 │ 已作废 12          │
├ Toolbar (C-FILTERBAR) ──────────────────────────────────────────────────────────┤
│ [🔍 单号、客户、参考号…] [日期 本年 ▾] [客户 ▾        ] [币种 ▾]  清除筛选   86 条 │
├ MessageBar ─────────────────────────────────────────────────────────────────────┤
├ Body ───────────────────────────────────────────────────────────────────────────┤
│ ┌ Panel padding=none fill ─────────────────────────────────────────────────────┐ │
│ │ 单号 ▼│ 日期 │ 客户            │ 到期日 │ 状态     │   总额 │  已收 │   余额  │ │
│ │ INV-… │      │                 │        │ [已逾期] │        │       │         │ │
│ │ …（唯一滚动区，滚到底自动加载下一页）                                          │ │
│ │ 合计（CAD）                                                 │ 12,000 │ … │ …   │ │
│ │ 合计（USD）                                                 │  3,400 │ … │ …   │ │
│ └───────────────────────────────────────────────────────────────────────────────┘ │
├ StatusBar ──────────────────────────────────────────────────────────────────────┤
│ 共 1,024 条 · 已筛选 86 条 · 已加载 86 条                       CAD · FY2026 · v  │
└─────────────────────────────────────────────────────────────────────────────────┘
```

与 T-LIST 的差异：多一条**状态条**（高 `--toolbar-h`，位于 PageHeader 与 Toolbar 之间，属于 Toolbar 区域的第一行）；合计行按币种可有多行；数据由服务端筛选分页。

## 2. 规则

| 编号 | 级别 | 规则 | 验收 |
|---|---|---|---|
| UI-TPL-DOCLIST-001 | MUST | 状态条：C-SEGMENTED，`size="sm"`，左对齐，左内边距 `--page-pad`。第一项「全部」，其后各项由页面文档按顺序列出（可含派生状态，如「已逾期」「未核销」）。每项文案后跟计数（`--text-sm` `--color-text-muted`，千分位），计数来自 BL-01 §2.1 的 `status_counts`。选中项写入 `?status=`。URL 中的 `status` 允许逗号分隔多个值（由工作台等入口跳入，如 `status=posted,partial`）：此时若该组合不等于任何单个分段，状态条不选中任何分段、Toolbar 显示「清除筛选」，请求原样携带多值。快捷键：焦点不在输入框时 `Alt+1`…`Alt+9` 选第 n 项（与 UI-KEY 中 Tabs 的 `Alt+数字` 同义，本页无 Tabs）。 | 点击「已逾期」后 URL 含 `status=overdue`、计数与表格行数一致 |
| UI-TPL-DOCLIST-002 | MUST | Toolbar 控件顺序固定：C-SEARCHBOX（宽 280，placeholder 由页面文档指定）→ C-DATERANGE（`?from=&to=`，默认「本年」= 当前财年起止）→ 往来单位 C-CUSTOMER / C-VENDOR（宽 240，`?party=`；往来单位列表页没有此项）→ C-CURRENCY 筛选（宽 96，空 = 全部币种，`?cur=`）→ 「清除筛选」link（任一筛选非默认时显示）→ 右侧计数。这是对 UI-TPL-LIST-002「最多 3 个筛选控件」的登记例外（E-BL-01）。 | — |
| UI-TPL-DOCLIST-003 | MUST | 数据由服务端筛选、排序、分页（BL-01 §2.1）。搜索框输入 300ms 防抖后请求；其他筛选变化立即请求。新请求发出时取消上一个未完成的请求（`AbortController`）。 | 快速输入时网络面板中只有最后一个请求完成 |
| UI-TPL-DOCLIST-004 | MUST | 分页：首屏 `limit=100`；表格滚动到距底部 ≤ 10 行时自动请求下一页（`cursor`），请求中在表格末尾显示一行 C-LOADING `inline`；没有更多时不显示任何结束提示。StatusBar 追加 ` · 已加载 {n} 条`（仅当已加载 < 筛选结果总数时）。 | 1,000 条数据滚动到底共发出 10 次请求，滚动不跳动 |
| UI-TPL-DOCLIST-005 | MUST | 排序：点击可排序列头切换 `升序 → 降序`（不出现「无排序」第三态）；排序写入 `?sort=`；默认 `-date`（日期降序，后端再按单号降序）。可排序的列由页面文档在列定义表「自适应规则」栏标注 `sortable`。 | — |
| UI-TPL-DOCLIST-006 | MUST | 合计行：固定在表格底部，显示 BL-01 返回的 `totals`（整个筛选结果，非已加载部分）。每个币种一行，标签 `bl.list.totalFor` + 币种代码；超过 3 个币种时只显示 3 行，第 4 行为 `bl.list.moreCurrencies`（「另有 {n} 种币种，请按币种筛选」）。合计行的金额列与表格金额列对齐。 | — |
| UI-TPL-DOCLIST-007 | MUST | 行主动作（`Enter` / 双击 / 单号列的 link）：打开详情路由（BL-00 §4）。打开前把列表状态（筛选、排序、已加载页数、滚动位置、Current 行 ID）存入 `sessionStorage['citus.ui.list.<pageId>']`；返回时恢复（UI-BL-024），恢复时一次请求 `limit = 已加载条数`（上限 500）。 | 从第 300 行打开详情再返回，Current 行仍为该行且可见 |
| UI-TPL-DOCLIST-008 | MUST | 行内不放操作按钮；列表右键菜单不提供。对单据的操作全部在详情页进行（单一入口）。 | — |
| UI-TPL-DOCLIST-009 | MUST | 「新建」按钮：PageHeader 右侧 primary + `Plus`，文案 `<page>.new`（如「新建发票」），快捷键 `Alt+N`，跳转新建路由；当 `?party=` 存在时新建路由带上同一 `?party=`。 | 在筛选了客户 A 的列表按 `Alt+N`，新建页客户已选 A |
| UI-TPL-DOCLIST-010 | MUST | 「导出」：PageHeader 右侧 secondary `ChevronDown` 菜单，项 = 「导出为 CSV」（当前筛选结果全部，非仅已加载，前端循环分页请求后拼接；超过 5,000 条时 MessageBar `warning` 提示 `bl.export.tooMany` 并只导出前 5,000 条）。CSV：UTF-8 带 BOM，列 = 当前可见列，金额为不带千分位的纯数字，日期 `YYYY-MM-DD`。阶段 BL-2 起提供；之前不渲染。 | Excel 打开中文不乱码 |
| UI-TPL-DOCLIST-011 | MUST | 状态列：C-BADGE，按 09 UI-ACC-040；派生徽标（已逾期 N 天 / 已过期）与状态徽标并排，间距 `--space-1`，派生徽标在后。状态列宽 160。 | — |
| UI-TPL-DOCLIST-012 | MUST | 列宽规则：单号 120（`mono`）、日期 / 到期日 104、往来单位 `flex`（min 200）、状态 160、币种 64（仅当未按币种筛选且结果含多币种时显示 —— 由 `totals.length > 1` 判定）、金额列 128（自动加宽规则 UI-GRID-013）。 | — |
| UI-TPL-DOCLIST-013 | MUST | 空状态：无筛选时 C-EMPTY（标题 `<page>.empty`，说明 `<page>.emptyHint`，按钮 = 新建）；有筛选时 C-EMPTY 行内形态 `ui.empty.filtered` + 「清除筛选」link。 | — |

## 3. 焦点顺序

初始焦点：SearchBox。Tab：PageHeader（导出 → 新建）→ 状态条（作为一个 Tab 位，组内 `←` `→` 移动）→ SearchBox → 日期范围 → 往来单位 → 币种 → 清除筛选 → 表格。`F6` 区域：状态条与 Toolbar → 表格 → PageHeader。SearchBox 中 `↓` 进入表格第一行；表格第一行按 `↑` 回到 SearchBox。

## 4. 响应式

| 视口宽 | 表现 |
|---|---|
| ≥ 1440 | 全部列显示。 |
| 1280–1439 | 页面文档可指定最多 2 个「< 1440 隐藏列」（不得是单号、往来单位、状态、余额 / 未核销列）。 |
| 1024–1279 | 状态条超出宽度时横向滚动（不换行，左右各有渐隐遮罩 16px）；Toolbar 中币种筛选收入「更多筛选」C-MENU；表格横向滚动、单号列固定。 |

## 5. 状态

T-LIST §5 全部状态 + ：加载下一页中（表尾行内 Loading）/ 下一页加载失败（表尾一行 C-ERROR 行内形态 + 「重试」link，已加载数据保留）/ 合计加载中（合计行金额位显示 C-LOADING `inline`）。
