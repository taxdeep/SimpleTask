# T-DASH · 仪表盘模板

> 必读：[03-Layout-System.md](../03-Layout-System.md)、[05-Data-Grid.md](../05-Data-Grid.md) §0 与 §A、[09-Accounting-Display.md](../09-Accounting-Display.md)。
> 定位：仪表盘是**工作入口**，不是营销首页。它用最少的高度给出几个关键数字，其余空间给一张可直接使用的表格。MUST NOT 出现问候语大标题、插画、渐变卡片、图表动画。

## 1. 结构

```
┌ PageHeader ───────────────────────────────────────────────────────────┐
│ 概览   ACME Ltd. · FY2026           [新建发票] [新建账单] [录入凭证]    │
├ MessageBar ───────────────────────────────────────────────────────────┤
├ Body（纵向 flex，不整体滚动）──────────────────────────────────────────┤
│ ┌ KPI 条（一个 Panel，高度固定 64px，内部等分 N 格，竖线分隔）──────┐ │
│ │ 净利润          │ 收入            │ 费用            │ 科目 1000 余额│ │
│ │ 21,000.00 CAD   │ 58,200.00 CAD   │ 37,200.00 CAD   │ 12,345.00 CAD │ │
│ └──────────────────────────────────────────────────────────────────┘ │
│ ┌ Panel fill「试算平衡」C-DATAGRID（唯一滚动区）───────────────────┐ │
│ │ …                                                                │ │
│ └──────────────────────────────────────────────────────────────────┘ │
├ StatusBar ────────────────────────────────────────────────────────────┤
```

没有 Toolbar、没有 ActionBar。示意图中的 KPI 即 P-DASHBOARD 的真实 KPI（由现有代码已有的数据决定；系统没有应收 / 应付汇总数据，MUST NOT 添加）。

## 2. 规则

| 编号 | 级别 | 规则 |
|---|---|---|
| UI-TPL-DASH-001 | MUST | KPI 条：单个 C-PANEL（`padding="none"`），内部 `display: grid; grid-auto-flow: column; grid-auto-columns: 1fr`，格与格之间 1px `--color-border` 竖线。每格内边距 `--space-2` `--space-4`：上为标签（`--text-sm` `--color-text-secondary`），下为数值（`--text-xl`，UI-FONT-002）+ 币种代码（`--text-sm` `--color-text-secondary`，间距 `--space-1`）。数值加载中显示 `—`；负数按 UI-ACC-002，且仅「净利润」类指标按 UI-ACC-004 着色。KPI 格数 3～5，由页面文档定义；每格可选为链接（整格可点击，跳到对应页面；Hover 背景 `--color-hover`；可 Tab 聚焦，`Enter` 跳转）。 |
| UI-TPL-DASH-002 | MUST | KPI 的取数与算法**沿用现有仪表盘代码**（现有三张卡片的数值来源）；本模板只改变呈现。现有代码中写死的币种与科目代码按页面文档处理（见 P-DASHBOARD 与 OQ-14）。 |
| UI-TPL-DASH-003 | MUST | 快捷操作：PageHeader 右侧的 `secondary` 按钮（最多 4 个，文案 = 动宾短语），点击跳转到对应录入页。现有的 pill 形快捷入口由此取代。无权限的入口不渲染。 |
| UI-TPL-DASH-004 | MUST | KPI 条之下恰好一个 `fill` 的 C-PANEL，内含一个 C-DATAGRID（页面文档定义内容；现有仪表盘为试算平衡表）。Panel 标题栏右侧可放一个 `link` 按钮「查看全部」跳到完整页面。 |
| UI-TPL-DASH-005 | MUST NOT | 不使用图表（本期没有图表需求与图表库）；不显示欢迎语；不使用多于一行的 KPI。 |

## 3. 焦点顺序

不设初始焦点。Tab 序列：PageHeader 快捷按钮 → KPI 格（可点击的）→ 表格。

## 4. 响应式

| 视口宽 | 表现 |
|---|---|
| ≥ 1280 | KPI 一行等分。 |
| 1024–1279 | KPI 仍为一行；数值字号保持，格内边距左右减为 `--space-3`；若某数值放不下（UI-ACC-030 禁止截断）→ KPI 条横向滚动。PageHeader 快捷按钮超过可用宽度时，从最左一个开始收进 C-MENU（`更多`）。 |

## 5. 状态

首次加载：KPI 数值 `—`，表格 `skeleton-table`。部分数据失败：失败的 KPI 显示 `—` 并带 Tooltip（错误文案）；表格失败显示 C-ERROR。无数据（新账套）：KPI 显示 `0.00`；表格 C-EMPTY（文案 `dash.empty`「还没有已过账的凭证」+ 按钮「录入凭证」）。

## 6. 使用的组件

C-PAGE、C-PANEL、C-DATAGRID、C-BUTTON、C-MENU、C-TOOLTIP、C-LOADING、C-EMPTY、C-ERROR。

## 7. 验收

1. 1366×768 下 KPI 条 + 表格 ≥ 16 行同时可见，页面不整体滚动。
2. 没有问候语、emoji、阴影卡片。
3. KPI 数值与改造前相同。
4. 13 位整数金额不被截断。
