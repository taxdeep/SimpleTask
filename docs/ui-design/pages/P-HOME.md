# P-HOME · 首页（我的账本）

**必读最小文档集合**：[AI-IMPLEMENTATION-RULES.md](../AI-IMPLEMENTATION-RULES.md) → [02-Design-Tokens.md](../02-Design-Tokens.md) → [03-Layout-System.md](../03-Layout-System.md) §1–§6、§9 → [templates/T-LIST.md](../templates/T-LIST.md) → [05-Data-Grid.md](../05-Data-Grid.md) §0、§A → [components/04-navigation.md](../components/04-navigation.md)（C-FILTERBAR）→ [components/01-buttons.md](../components/01-buttons.md)（C-SEGMENTED）→ [components/07-feedback.md](../components/07-feedback.md) → 本文件。

## 1. Page ID

`P-HOME`

## 2. 页面名称

首页（Home）。导航项与页面标题 `nav.root`。

## 3. 当前源文件路径

`web/src/pages/HomePage.tsx`（状态 `companies` `loading` `error` `scope`；常量 `ROLE_KEY`）。路由 `/`（`App.tsx`：`<AppShell isSysadmin><HomePage isSysadmin /></AppShell>`，不在账套内）。

## 4. 继承的页面模板

T-LIST。例外：没有「新建」按钮（现有首页无创建入口）。

## 5. 使用的公共组件

C-PAGE、C-FILTERBAR、C-SEARCHBOX、C-SEGMENTED、C-PANEL、C-DATAGRID、C-BADGE、C-EMPTY、C-ERROR、C-LOADING。

## 6. 页面结构示意图

```
┌ PageHeader：首页   选择一个账本来开始工作 ─────────────────────────────┐
├ Toolbar：[🔍 搜索账本名称…]  [我的账本|全部账本]（仅 sysadmin）   共 3 个 ┤
├ MessageBar ───────────────────────────────────────────────────────────┤
│ ┌ Panel fill ──────────────────────────────────────────────────────┐ │
│ │ 名称                         │ 本位币 │ 区域   │ 我的角色          │ │
│ │ ACME Ltd.                    │ CAD    │ en-CA  │ [所有者]          │ │
│ │ Bolt Inc.                    │ USD    │ en-US  │ [系统管理员]      │ │
│ └──────────────────────────────────────────────────────────────────┘ │
├ StatusBar：共 3 个账本                                          v0.04 ┤
```

## 7. 布局及尺寸

同 T-LIST §1。PageHeader 说明文字 = 现有 `home.subtitle`。StatusBar 右段只有版本号（不在账套内，UI-LAYOUT-081）。

| 编号 | 级别 | 规则 |
|---|---|---|
| UI-PAGE-HOME-001 | MUST | 现有卡片网格（`.company-grid` / `.company-card`）改为 C-DATAGRID（UI-LAYOUT-064）。 |
| UI-PAGE-HOME-002 | MUST | 现有问候语区（`home.greeting` 大标题）删除；`home.subtitle` 保留为 PageHeader 说明。 |
| UI-PAGE-HOME-003 | MUST | 现有 sysadmin 专属的「系统管理」入口卡片（含 emoji ⚙️）删除：Rail 底部已有「系统管理」项（UI-LAYOUT §2，显示条件同为 `isSysadmin`），入口未丢失（DD-061）。 |
| UI-PAGE-HOME-004 | MUST | 标题固定为 `nav.root`，不随 `scope` 变化（UI-LAYOUT-033）；范围由 C-SEGMENTED 的选中段表达。 |

## 8. 字段定义表

筛选控件（Toolbar，无标签，用 `aria-label`）：

| 字段名称 | 所属区域 | 顺序 | 控件类型 | 宽度 | 对齐 | 默认值来源 | 必填 | 可编辑 | Tab 序 | 验证规则来源 |
|---|---|---|---|---|---|---|---|---|---|---|
| `home.search` 搜索 | Toolbar 左 | 1 | C-SEARCHBOX（placeholder `home.searchPh`） | 240px（组件固定） | 左 | URL `?q=`，缺省空 | 否 | 是 | 1 | 无；前端按名称、本位币做 `rank()` 过滤（新增的纯前端过滤，UI-TPL-LIST-002） |
| `home.scope`（新增 key：范围 / Scope，仅作 C-SEGMENTED 的 `aria-label`，不显示可见标签） | Toolbar 左 | 2 | C-SEGMENTED：`mine` = `home.books`，`all` = `home.booksAll` | 内容宽 | — | `'mine'`（现有 `useState('mine')`） | — | 是 | 2 | 仅 `isSysadmin` 渲染（现有条件）；普通用户不渲染且恒为 `mine` |

新增文案：

| key | 中文 | English |
|---|---|---|
| `home.search` | 搜索账本 | Search books |
| `home.searchPh` | 搜索账本名称… | Search by name… |
| `co.col.name` | 名称 | Name |
| `co.col.locale` | 区域 | Locale |
| `co.col.myRole` | 我的角色 | My role |
| `co.count` | 共 {n} 个账本 | {n} books |
| `home.err.load` | 加载失败 | Failed to load |

复用：`nav.root`、`home.subtitle`、`home.books`、`home.booksAll`、`common.currency`（本位币列标题）、`role.owner/admin/accountant/viewer/sysadmin`、`co.empty`、`co.memberHint`。不再使用：`home.greeting`、`home.admin`、`home.adminDesc`、`home.adminOpen`、`home.showAll`、`home.showMine`（保留在字典中不删，TASK-090 统一清理）。

## 9. 表格列定义表

C-DATAGRID，行类型 `Company`（`lib/types.ts`），`rowKey = c.ID`。默认排序：后端返回顺序（不排序）；名称列可排序。

| 列名称 | 顺序 | 默认宽 | 最小宽 | 最大宽 | 自适应 | 数据类型 | 编辑方式 | 对齐 | 数字格式 | 冻结 | 可见性 |
|---|---|---|---|---|---|---|---|---|---|---|---|
| `co.col.name` 名称（`c.Name`，`link` 样式文字） | 1 | — | 240 | — | flex | `link` | 只读 | 左 | — | 左 | 始终 |
| `common.currency` 本位币（`c.BaseCurrency`） | 2 | 96 | 96 | 96 | 固定 | `code` | 只读 | 左 | — | — | 始终 |
| `co.col.locale` 区域（`c.Locale`） | 3 | 96 | 96 | 96 | 固定 | `code` | 只读 | 左 | — | — | 宽 < 1280 隐藏 |
| `co.col.myRole` 我的角色（`c.Role`） | 4 | 144 | 144 | 144 | 固定 | `badge` | 只读 | 左 | — | — | 始终 |

角色徽标：文案 = `t(ROLE_KEY[c.Role])`，无映射时显示原值（现有逻辑）；`c.Role` 为空时单元格空白。tone：`sysadmin` → `info`，其余 → `neutral`（现有用 `badge-ok` 绿色表示成员角色，属语义色误用，改为中性，DD-062）。

## 10. 按钮定义表

| 按钮 | 位置 | 变体 | 文案 key | 快捷键 | 可用条件 | 确认 | 操作后 |
|---|---|---|---|---|---|---|---|
| 打开账本（行主动作） | 名称单元格 `link` / 行 `Enter` / 双击 | link | 账本名称 | `Enter` | 始终 | 无 | `navigate('/c/' + c.ID)`（现有 `<Link to>`） |
| 清除筛选 | Toolbar | link | `ui.filter.clear` | — | `q` 非空 | 无 | 清空 `?q=` |

没有新建、删除、行操作列。

## 11. Tab 顺序及默认焦点

默认焦点：SearchBox。顺序：SearchBox → 范围切换（sysadmin）→ 表格。SearchBox 内 `↓` 进入表格；表格 `Enter` 打开账本。

## 12. 用户操作流程

1. 进入：`myCompanies(isSysadmin && scope === 'all' ? undefined : 'mine')`（现有调用，原样保留）。
2. （可选）输入名称过滤；sysadmin 可切换范围 → 重新请求（UI-FB-006：保留旧数据 + `bar`）。
3. ↑↓ 选中行，Enter 进入 `/c/:id`。

## 13. 不同业务状态下的页面表现

| 角色 | 表现 |
|---|---|
| 普通用户 | 无范围切换；列表 = 自己是成员的账套 |
| sysadmin | 有范围切换，默认「我的账本」（现有默认 `mine`） |

## 14. 加载、空数据及异常状态

| 情形 | 表现 |
|---|---|
| 首次加载 | `skeleton-table` |
| 切换范围重新加载 | 旧数据 + `bar` |
| 无账套 | C-EMPTY `none`：标题 `co.empty`，说明 `co.memberHint`（现有：两种范围下都用 memberHint，保持），无按钮 |
| 筛选无结果 | C-EMPTY `filtered` |
| 加载失败 | C-ERROR + 重试（现有为 `.error` 文本，无重试） |

## 15. 不同窗口尺寸下的表现

同 T-LIST §4；< 1280 时隐藏「区域」列。

## 16. 与其他页面的一致性要求

与 P-COMPANIES 使用**同一个表格组件实例定义**（列、宽度、徽标规则完全相同，实现为共享的 `CompanyTable`），二者只在 §13 所列默认范围、文案 key、空状态说明、是否有「新建」上不同。两页是否合并为一个路由：待确认 OQ-50，本期 MUST NOT 合并或重定向。

## 17. 必须保留的现有功能

1. 列出当前用户可进入的账套：名称、本位币、区域、角色。
2. 点击进入账套概览 `/c/:id`。
3. sysadmin 可在「我的账本 / 全部账本」间切换，默认「我的」。
4. 无账套时提示联系管理员。
5. sysadmin 可到达系统管理（经 Rail）。

## 18. 禁止修改的内容

- `myCompanies()` 的调用参数规则（`scope` 与 `isSysadmin` 的组合）。
- 路由 `/`、`/c/:companyID`；`App.tsx` 的路由表。
- `ROLE_KEY` 映射与角色取值；后端任何代码。

## 19. 验收标准

1. T-LIST §7 适用项通过。
2. 页面无卡片网格、无问候大标题、无 emoji。
3. 普通用户看不到范围切换；sysadmin 默认选中「我的账本」，切换后请求 URL 为 `/me/companies`（全部）或 `/me/companies?scope=mine`。
4. 键盘：输入过滤 → `↓` → `Enter` 进入账套。
5. 与 P-COMPANIES 截图叠加，表格列位置重合。
