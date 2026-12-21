# T-TXN · 单据录入页模板（含 T-JOURNAL 变体）

> 必读：[03-Layout-System.md](../03-Layout-System.md)、[05-Data-Grid.md](../05-Data-Grid.md) §0 与 §B（全部）、[components/05-document.md](../components/05-document.md)、[07-Action-System.md](../07-Action-System.md)、[09-Accounting-Display.md](../09-Accounting-Display.md)、[06-Keyboard-Interaction.md](../06-Keyboard-Interaction.md)。

## 1. 结构

```
┌ PageHeader ───────────────────────────────────────────────────────────┐
│ 标题                                                                   │
├ Tabs（若该路由有多个 Tab）─────────────────────────────────────────────┤
├ MessageBar ───────────────────────────────────────────────────────────┤
├ Body ─────────────────────────────────────────────────────────────────┤
│ ┌ C-DOCLAYOUT（一个 Panel，padding=none，占满 Body）───────────────┐ │
│ │ C-DOCHEADER：单号 │ 往来单位 │ 日期 │ 到期日 │ 币种 │ 摘要       │ │
│ ├──────────────────────────────────────────────────────────────────┤ │
│ │ C-EDITGRID  # │ 列 … │ 列 … │ 金额 │ 🗑                          │ │
│ │             1 │                                                  │ │
│ │             2 │            （唯一滚动区）                         │ │
│ │             * │                                                  │ │
│ │ 合计行（固定）                                                    │ │
│ ├──────────────────────────────────────────────────────────────────┤ │
│ │ footerLeft：提示文字                      │ C-TOTALS（右，280）   │ │
│ └──────────────────────────────────────────────────────────────────┘ │
├ ActionBar ────────────────────────────────────────────────────────────┤
│                    3 处错误 · 按 F8 定位               [清空] [过账]    │
├ StatusBar ────────────────────────────────────────────────────────────┤
│ 第 2 行 / 共 5 行                                      CAD · FY2026 · v │
└───────────────────────────────────────────────────────────────────────┘
```

没有 Toolbar（录入页不筛选）。

## 2. 规则

| 编号 | 级别 | 规则 |
|---|---|---|
| UI-TPL-TXN-001 | MUST | Body 内只有一个 C-DOCLAYOUT。页面 MUST NOT 在录入区下方再放列表或报表（现有 AR / AP / 凭证页下方的列表与试算表移到独立 Tab 或其他页面，见各页面文档）。 |
| UI-TPL-TXN-002 | MUST | 单据头字段顺序遵守 C-DOCHEADER 项 5。单据头在 ≥ 1280 宽时 MUST 排成 1 行；1024 宽时最多 2 行。 |
| UI-TPL-TXN-003 | MUST | 明细用 C-EDITGRID；列定义由页面文档给出（恰好一列 `flex`）。合计行显示页面文档指定的列合计。 |
| UI-TPL-TXN-004 | MUST | Footer：左侧 `footerLeft` 显示一行操作提示（`--text-sm` `--color-text-muted`，key `ui.grid.hint`：「可从 Excel 粘贴多行 · Ctrl+D 向下填充 · Ctrl+Delete 删除行」）；右侧 C-TOTALS。Footer 高度由 C-TOTALS 行数决定且在页面生命周期内恒定（行数不随状态增减）。 |
| UI-TPL-TXN-005 | MUST | ActionBar：右组 `清空`（`clear`）→ 主操作（`post` 位）。左组本期为空（无删除 / 作废 / 冲销，见 07 §3）。提示区按 UI-LAYOUT-073。 |
| UI-TPL-TXN-006 | MUST | 主操作流程：①`grid.validate()` 与单据头校验 → 有错则按 UI-GRID-144 / UI-KEY-031 处理并终止 ②`busy = true`（C-DOCLAYOUT `busy`）③调用现有 API（请求体的构造方式与字段保持现有代码不变，仅行来源改为 `rows.filter(r => !isBlankRow(r))`）④成功 → UI-BUTTON-060；失败 → MessageBar，内容保留。 |
| UI-TPL-TXN-007 | MUST | 校验规则以现有页面的校验为准（页面文档逐条列出其现有规则与对应的错误位置）；MUST NOT 新增后端没有的业务限制。新增的只有：「至少一行非空行」（`ui.grid.needOneRow`）。 |
| UI-TPL-TXN-008 | MUST | 过账成功后保留的字段由页面文档指定（通常：日期、币种保留；单号、往来单位、明细清空）。 |
| UI-TPL-TXN-009 | MUST | StatusBar 左段：`第 {r} 行 / 共 {n} 行`（`r` = 活动格所在行，`n` = 非空行数；表格无焦点时只显示 `共 {n} 行`）。 |
| UI-TPL-TXN-010 | MUST | 初始行数：页面文档指定的初始行（现有页面的初始行数与默认值保持）+ 尾部空行不变式（UI-GRID-044）。若初始行本身按 `isBlankRow` 即为空行，则只保留一行空行。 |

## 3. 焦点顺序

初始焦点：单据头第一个可编辑字段。
序列：单据头字段（左→右）→ 表格（第 1 行第 1 个可编辑格 … 尾部空行最后一格）→ ActionBar（`清空` → 主操作）。
快捷路径：`Alt+L` 跳入表格；尾部空行上 `Enter` → 主操作按钮；`Ctrl+Enter` 任意位置执行主操作；`F6` 区域：单据头 → 表格 → ActionBar。

## 4. 响应式

| 视口 | 表现 |
|---|---|
| 宽 ≥ 1920 | 表格 flex 列（通常是摘要 / 描述）吸收剩余宽度；单据头字段宽度不变，右侧留白。 |
| 宽 1280–1919 | 标准；单据头 1 行。 |
| 宽 1024–1279 | Rail 折叠；单据头允许 2 行；表格列总宽超出时横向滚动（行号列、删除列固定）。 |
| 高 < 720 | 强制 Compact；表格最少显示 3 行数据 + 表头 + 合计行（C-DOCLAYOUT 项 4）。 |

1366×768（Compact）下 MUST 至少可见 12 行明细（计算：768 − TopBar 40 − PageHeader 40 − Tabs 36 − Body 上下内边距 24 − 单据头 70 − 表头 28 − 合计行 28 − Footer 76 − ActionBar 44 − StatusBar 24 = 358px ≈ 12 行 × 28px）。

## 5. 状态

| 状态 | 表现 |
|---|---|
| 首次加载（选项数据未就绪） | C-DOCLAYOUT 内 C-LOADING `center`；ActionBar 主按钮 Disabled（`ui.action.loading`）。 |
| 选项数据加载失败 | C-ERROR + 重试。 |
| 就绪（空白单据） | 初始焦点；ActionBar 提示区显示快捷键提示 `ui.action.hintPost`（「Ctrl+Enter 过账」）。 |
| 录入中（脏） | 提示区 `ui.action.unsaved`。 |
| 校验失败 | Invalid 格 / 字段 + 提示区错误摘要；非字段错误 → MessageBar。 |
| 提交中 | 单据头与表格只读；主按钮 Loading；表格顶部 `bar`。 |
| 提交成功 | UI-BUTTON-060。 |
| 提交失败 | MessageBar `error`；内容保留。 |
| 无权限 | 整个 Body 为 C-ERROR forbidden；无 ActionBar。 |

## 6. 使用的组件

C-PAGE、C-TABS、C-DOCLAYOUT、C-DOCHEADER、C-FIELD、C-INPUT、C-DATEPICKER、C-CUSTOMER / C-VENDOR、C-CURRENCY、C-EDITGRID（及其列编辑器）、C-TOTALS、C-ACTIONBAR、C-MESSAGEBAR、C-TOAST、C-CONFIRM、C-LOADING、C-ERROR。

## 7. T-JOURNAL 变体（凭证录入）

与 T-TXN 的差异仅以下几点，其余完全相同：

| 编号 | 级别 | 规则 |
|---|---|---|
| UI-TPL-JOURNAL-001 | MUST | 单据头字段：日期 → 摘要（`fill`）→ 默认币种。没有往来单位与到期日。 |
| UI-TPL-JOURNAL-002 | MUST | 表格必有相邻的 `借方`、`贷方` 两列（UI-ACC-016），二者 `zeroAsEmpty`；合计行显示借方合计与贷方合计。 |
| UI-TPL-JOURNAL-003 | MUST | C-TOTALS 固定三行：借方合计 / 贷方合计 / 差额（UI-ACC-017）。 |
| UI-TPL-JOURNAL-004 | MUST | 借贷不平衡时点击过账：不发请求，MessageBar 显示现有文案（借贷不平衡），焦点留在原处。主按钮 MUST NOT 因不平衡而 Disabled（UI-BUTTON-020）。 |
| UI-TPL-JOURNAL-005 | MUST | 在借方格输入非零金额并提交时，**不**自动清空同行贷方（反之亦然）—— 保持现有行为（现有页面允许同行借贷都有值，由后端裁决）。 |
| UI-TPL-JOURNAL-006 | SHOULD | 活动格位于尾部空行的借方或贷方格且该格为空时，按 `=` 键：填入使凭证平衡所需的金额（差额为正填贷方、为负填借方；当前格方向不符时不动作）。这是纯录入辅助，等价于用户手工键入该数字。 |

## 8. 验收

1. [05-Data-Grid.md](../05-Data-Grid.md) §B.10 全部通过。
2. 100 行明细时：单据头、合计行、Footer、ActionBar 全部固定可见，只有表格滚动。
3. 过账成功后 200ms 内焦点回到单据头第一个字段，可立即录下一张。
4. 过账失败后录入内容一字不丢。
5. 1366×768 下可见明细行数 ≥ 12。
6. 提交的请求体与改造前对同样输入产生的请求体逐字段相同（空行被忽略除外）。
