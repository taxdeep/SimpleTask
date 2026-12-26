# 06 · Keyboard Interaction（全局键盘与焦点规则）

> 表格内的按键见 [05-Data-Grid.md](05-Data-Grid.md) §B.5；各控件自身的按键见 `components/`。本文件规定**跨组件**的快捷键、焦点管理与冲突处理，是快捷键分配的唯一来源。

## 1. 原则

| 编号 | 级别 | 规则 |
|---|---|---|
| UI-KEY-001 | MUST | 每个页面的主流程（录入并提交 / 查找并打开一条记录 / 修改并保存）MUST 能只用键盘完成。 |
| UI-KEY-002 | MUST | 快捷键只能使用 §2 的全局表与页面文档「快捷键」一节列出的组合；MUST NOT 另行发明。页面专属快捷键只能用 `Alt+字母`，并登记在页面文档中。 |
| UI-KEY-003 | MUST NOT | 不得占用浏览器 / 系统的关键组合：`Ctrl+T/W/N/R/L/P/H/J`、`Ctrl+Tab`、`Ctrl+1…9`、`Ctrl++/-/0`、`F5`、`F11`、`F12`、`Alt+←/→`、`Alt+F4`、`Alt+D`、`Alt+E`、`Alt+F`。 |
| UI-KEY-004 | MUST | 全局快捷键在 `document` 上用 `keydown` 监听；处理后 `preventDefault()`。在输入法组字期间（`isComposing`）一律不处理。 |
| UI-KEY-005 | MUST | Dialog / ConfirmDialog 打开时，除 `Esc`、`Enter`、`Ctrl+Enter`、`Tab` 外，所有全局与页面快捷键失效。 |
| UI-KEY-006 | MUST | 每个带快捷键的按钮在其 Tooltip 中显示快捷键（C-BUTTON `shortcut`）。 |
| UI-KEY-007 | MUST | 快捷键注册通过统一钩子 `useShortcut(combo, handler, { enabled })`（`web/src/ui/shortcuts.ts`），内部维护一张表以便检测重复注册（开发模式下重复注册 `console.error`）。 |

## 2. 全局快捷键表

| 编号 | 按键 | 作用 | 生效范围 | 备注 |
|---|---|---|---|---|
| UI-KEY-010 | `Ctrl+Enter` | 执行当前页面 / Dialog 的**主操作**（ActionBar 或 Dialog 底栏最右的主按钮） | 有主操作的页面与 Dialog；焦点在任何位置 | 主操作按钮 Disabled 或 Loading 时无效 |
| UI-KEY-011 | `Ctrl+S` | 执行「保存」类主操作：在主操作文案为「保存」的页面（T-MASTER、T-SETTINGS）等同 `Ctrl+Enter`；在主操作为「过账」的页面**无动作但仍 `preventDefault`**（阻止浏览器另存网页；系统没有草稿，见 OQ-01） | 全部页面 | — |
| UI-KEY-012 | `Alt+1` … `Alt+9` | 切换到当前页面的第 N 个 Tab | 有 C-TABS 的页面 | 切换后焦点到新面板的初始焦点 |
| UI-KEY-013 | `F6` / `Shift+F6` | 焦点在页面区域间循环：Toolbar → Body 内各区域（页面文档给出顺序）→ ActionBar → Toolbar | 全部页面 | 到达区域时聚焦该区域的「初始焦点」元素 |
| UI-KEY-014 | `Ctrl+K` 或 `/` | 聚焦全局搜索（保持现有行为；`/` 仅在焦点不在任何输入控件内时生效） | 全部使用 Shell 的页面 | — |
| UI-KEY-015 | `Ctrl+F` | 聚焦本页 Toolbar 的 SearchBox；页面没有 SearchBox 时不拦截（浏览器查找）。未实现，v0.42 一律是浏览器查找 | 有 SearchBox 的页面 | — |
| UI-KEY-016 | `Ctrl+B` | 展开 / 折叠 Rail（UI-LAYOUT-014） | 使用 Shell 的页面，视口宽 ≥ 1280px | — |
| UI-KEY-017 | `Alt+N` | 「新建」（PageHeader 上的新建按钮，或把录入表单重置为空白新单据） | 定义了「新建」动作的页面 | 有未保存内容时先走 UI-BUTTON-050 的放弃确认 |
| UI-KEY-018 | `Esc` | 按以下顺序取第一个适用项：①关闭打开的菜单 / 日历 / Tooltip ②取消单元格编辑 ③关闭 Dialog ④关闭 T-MASTER 的编辑面板（有改动时走放弃确认）⑤清空聚焦中的 SearchBox ⑥无动作 | 全部 | MUST NOT 用 `Esc` 离开页面或清空录入中的单据 |
| UI-KEY-019 | `F8` / `Shift+F8` | 跳到下一个 / 上一个校验错误（表格内错误格，以及表单中的 Invalid 字段，按 DOM 顺序） | 有校验错误时 | — |

页面专属快捷键（登记总表；页面文档 MUST 与此一致）：

| 按键 | 页面 | 作用 |
|---|---|---|
| `Alt+A` | P-AR-RECEIPT / P-AP-PAYMENT（核销表） | 按到期日自动分配 |
| `Alt+C` | 业务线单据详情 | 打开「转换」菜单（BL-00 §10） |
| `Alt+G` | 业务线过账类单据详情 | 会计分录抽屉 |
| `Alt+R` | P-AR-INVOICE / P-AP-BILL 详情 | 登记收款 / 付款 |
| `F2` | P-AR-QUOTE / P-AR-ORDER / P-AP-ORDER 详情（可编辑状态） | 进入编辑 |
| `Ctrl+P` | 业务线单据详情、P-AR-STATEMENT、账龄页 | 打印（E-BL-06） |
| `Ctrl+.` | 业务线单据页（< 1440） | 开关右侧栏 |
| `[` / `]` | 业务线单据详情 | 上一张 / 下一张 |
| `Alt+↑` / `Alt+↓` | P-AR-STATEMENT | 上一位 / 下一位客户 |
| `Alt+1…9` | 业务线列表（状态条）、T-PARTY360（Tabs） | 选第 n 项（同 Tabs 规则） |
| `Alt+R` | P-RECON（对账进行中） | 聚焦「对账单期末余额」字段 |
| `Alt+L` | P-JOURNAL、P-AR-INVOICE、P-AP-BILL、P-BANK（交易录入） | 焦点跳到明细表格第 1 行第 1 个可编辑格 |

## 3. 表单内的 Enter 与 Tab

| 编号 | 级别 | 规则 |
|---|---|---|
| UI-KEY-020 | MUST | **单据头（C-DOCHEADER）**：`Enter` = 移到下一个字段（UI-CMP 05 文档 C-DOCHEADER 项 8）。**T-MASTER 编辑面板、T-SETTINGS、Dialog 表单**：焦点在单行输入控件（Input / MoneyInput / DatePicker / 已关闭菜单的 Select、ComboBox）上时 `Enter` = 该表单的主操作（保存）。焦点在按钮上时 `Enter` = 点击该按钮。菜单打开时 `Enter` 永远先用于选中。 |
| UI-KEY-021 | MUST | `Tab` / `Shift+Tab` 顺序 = DOM 顺序 = 视觉顺序。每个页面文档的「焦点顺序」一节给出完整序列，实现 MUST 与之一致。 |
| UI-KEY-022 | MUST | Read-only 控件在 Tab 序列中（可聚焦复制）；Disabled 控件不在。T-TXN / T-JOURNAL 的单据头里，Calculated 字段 `tabIndex=-1`（录入时跳过）。 |

## 4. 焦点管理

| 编号 | 级别 | 规则 |
|---|---|---|
| UI-KEY-030 | MUST | **初始焦点**：页面挂载且首批数据就绪后，焦点自动落在页面文档指定的元素上。列表类页面 = SearchBox；录入类页面 = 单据头第一个可编辑字段；T-MASTER = SearchBox；T-SETTINGS = 第一个可编辑字段；T-DASH = 不设（留在 `body`）。 |
| UI-KEY-031 | MUST | **提交校验失败后**：焦点移到第一个错误所在处（单据头字段优先于表格；表格内为第一个 Invalid 格）。 |
| UI-KEY-032 | MUST | **提交成功后**的焦点由 [07-Action-System.md](07-Action-System.md) 各动作的「操作后行为」规定（例如过账成功后回到单据头第一个字段以便连续录入）。 |
| UI-KEY-033 | MUST | **后端返回错误后**：焦点留在触发提交时所在的位置（不移动），MessageBar 显示错误。 |
| UI-KEY-034 | MUST | 弹层关闭后焦点回到触发元素（Dialog、Menu、ConfirmDialog 各自规范已写明）。 |
| UI-KEY-035 | MUST | 数据重新加载、Toast 出现 / 消失、MessageBar 出现 / 消失 MUST NOT 改变焦点位置。 |
| UI-KEY-036 | MUST | 焦点可见性：所有可聚焦元素有 UI-STATE-008 焦点环；鼠标点击按钮时同样显示（不区分 `:focus-visible`，以保证「当前在哪」始终明确）。 |
| UI-KEY-037 | MUST | 路由切换后（进入新页面）焦点按 UI-KEY-030；MUST NOT 停留在 Rail 的链接上。 |

## 5. 验收

1. 拔掉鼠标，在每个页面完成其文档「主流程」一节的步骤。
2. 在每个页面按 `Ctrl+S`：浏览器「另存为」对话框不出现。
3. 打开任一 Dialog 后按 `Alt+1`、`Ctrl+K`：无反应。
4. 开发模式控制台无「重复注册快捷键」错误。
5. 中文输入法组字期间按 `Enter`、`Esc`、`/` 不触发任何快捷键。
