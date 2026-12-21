# T-LIST · 列表页模板

> 必读：[03-Layout-System.md](../03-Layout-System.md)、[05-Data-Grid.md](../05-Data-Grid.md) §0 与 §A、[components/04-navigation.md](../components/04-navigation.md)（C-FILTERBAR）、[components/07-feedback.md](../components/07-feedback.md)。

## 1. 结构

```
┌ PageHeader ───────────────────────────────────────────────────────────┐
│ 标题                                                    [次要] [+ 新建] │
├ Toolbar (C-FILTERBAR) ────────────────────────────────────────────────┤
│ [🔍 搜索…        ] [筛选 ▾] [筛选 ▾]  清除筛选          128 / 1,024 条 │
├ MessageBar（仅有消息时）───────────────────────────────────────────────┤
├ Body ─────────────────────────────────────────────────────────────────┤
│ ┌ Panel padding=none fill ─────────────────────────────────────────┐ │
│ │ 表头（固定）                                                       │ │
│ │ 行 …（唯一滚动区）                                                 │ │
│ │ 合计行（固定，可选）                                               │ │
│ └──────────────────────────────────────────────────────────────────┘ │
├ StatusBar ────────────────────────────────────────────────────────────┤
│ 共 1,024 条 · 已筛选 128 条                          CAD · FY2026 · v0.04│
└───────────────────────────────────────────────────────────────────────┘
```

没有 ActionBar。

## 2. 规则

| 编号 | 级别 | 规则 |
|---|---|---|
| UI-TPL-LIST-001 | MUST | Body 内只有一个 C-PANEL（`padding="none"`, `fill`），其中只有一个 C-DATAGRID。一个列表页只展示**一类**记录；需要并列展示两类记录时（如发票与收款）用 Toolbar 的 C-SEGMENTED 切换，MUST NOT 上下叠放两个表格。 |
| UI-TPL-LIST-002 | MUST | Toolbar 用 C-FILTERBAR：第一个控件是 C-SEARCHBOX（`?q=`）；其后最多 3 个筛选控件；右侧是计数。 |
| UI-TPL-LIST-003 | MUST | 「新建」在 PageHeader 右侧（UI-BUTTON-010）。新建的承载方式由页面文档三选一：①打开 T-DIALOG（字段 ≤ 8）②切换到同页的录入 Tab ③跳转路由。 |
| UI-TPL-LIST-004 | MUST | 行的主动作（`onRowActivate`：Enter / 双击）由页面文档指定；没有主动作的列表不响应 Enter / 双击。 |
| UI-TPL-LIST-005 | MUST | 默认排序由页面文档指定；用户改变的排序与筛选在同一会话内切走再回来时保留（存于组件外的模块级变量，按 `companyID + pageId` 作键），刷新页面后恢复默认（`?q=` 除外，它在 URL 中）。 |
| UI-TPL-LIST-006 | MUST | 操作（删除、状态变更）完成后列表后台刷新：保留滚动位置与 Current 行（C-DATAGRID 项 9），显示 C-LOADING `bar`，MUST NOT 清空表格再重绘。 |
| UI-TPL-LIST-007 | MUST | StatusBar 左段：`共 {total} 条`；有筛选时追加 ` · 已筛选 {shown} 条`；有勾选时追加 ` · 已选 {n} 条`。 |

## 3. 焦点顺序

初始焦点：SearchBox。Tab 序列：PageHeader 按钮（左→右）→ SearchBox → 其他筛选 → 清除筛选 → 表格（Current 行）→ 行内控件。`F6` 区域：Toolbar → 表格 → PageHeader。SearchBox 内 `↓` 直接进入表格第一行。

## 4. 响应式

| 视口宽 | 表现 |
|---|---|
| ≥ 1920 | flex 列吸收全部剩余宽度；不增加列。 |
| 1280–1919 | 标准。 |
| 1024–1279 | Rail 折叠。列总宽超过容器时横向滚动，第一数据列固定（UI-GRID-011）。页面文档可指定「< 1280 时隐藏的列」（最多 2 列，且不得是金额、状态列）。 |

## 5. 状态

| 状态 | 表现 |
|---|---|
| 首次加载 | 表格 `skeleton-table`；Toolbar 控件可用；计数显示 `—`。 |
| 重新加载 | 旧数据 + `bar`。 |
| 空（无数据） | 表头 + C-EMPTY `none`（文案与按钮由页面文档提供）。 |
| 空（筛选无结果） | 表头 + C-EMPTY `filtered`。 |
| 加载失败 | 表头 + C-ERROR。 |
| 无权限（403） | C-ERROR forbidden 形态；PageHeader 的「新建」不渲染。 |

## 6. 使用的组件

C-PAGE、C-FILTERBAR、C-SEARCHBOX、C-SELECT、C-SEGMENTED、C-PANEL、C-DATAGRID、C-BADGE、C-BUTTON、C-ICONBUTTON、C-MENU、C-EMPTY、C-ERROR、C-LOADING、C-MESSAGEBAR、C-TOAST、C-CONFIRM。

## 7. 验收

1. 1000 条记录：只有表格滚动，PageHeader / Toolbar / StatusBar 不动。
2. 1920×1080、Compact：表格可见数据行 ≥ 30。
3. 搜索时逐字过滤无闪烁；计数实时更新。
4. 删除一行后滚动位置不变。
5. 四种空 / 错状态各自正确呈现。
