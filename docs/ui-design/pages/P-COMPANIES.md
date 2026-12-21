# P-COMPANIES · 账套列表

**必读最小文档集合**：[AI-IMPLEMENTATION-RULES.md](../AI-IMPLEMENTATION-RULES.md) → [02-Design-Tokens.md](../02-Design-Tokens.md) → [03-Layout-System.md](../03-Layout-System.md) §1–§6、§9 → [templates/T-LIST.md](../templates/T-LIST.md) → [05-Data-Grid.md](../05-Data-Grid.md) §0、§A → [templates/T-DIALOG.md](../templates/T-DIALOG.md) → [components/04-navigation.md](../components/04-navigation.md) → [components/01-buttons.md](../components/01-buttons.md) → [pages/P-HOME.md](P-HOME.md) §9（共享表格定义）→ [pages/P-ADMIN.md](P-ADMIN.md) §8（D-COMPANY-NEW 字段）→ 本文件。

## 1. Page ID

`P-COMPANIES`

## 2. 页面名称

账套（Companies）。导航项（Rail 底部「全部账套」）与页面标题 `nav.companies`。

## 3. 当前源文件路径

`web/src/pages/CompanyPage.tsx`（状态 `companies` `loading` `error` `scope`）。路由 `/companies`（`App.tsx`，不在账套内）。`/admin` 对非 sysadmin 的重定向目标也是本页。

## 4. 继承的页面模板

T-LIST。新建方式：T-LIST UI-TPL-LIST-003 ①（对话框 D-COMPANY-NEW），仅 sysadmin。

## 5. 使用的公共组件

C-PAGE、C-FILTERBAR、C-SEARCHBOX、C-SEGMENTED、C-PANEL、C-DATAGRID、C-BADGE、C-BUTTON、C-DIALOG（D-COMPANY-NEW）、C-TOAST、C-EMPTY、C-ERROR、C-LOADING。

## 6. 页面结构示意图

```
┌ PageHeader：账套                                   [+ 新建]（仅 sysadmin）┐
├ Toolbar：[🔍 搜索账套名称…]  [我的账套|全部账套]（仅 sysadmin）    共 12 个 ┤
├ MessageBar ─────────────────────────────────────────────────────────────┤
│ ┌ Panel fill ────────────────────────────────────────────────────────┐ │
│ │ 名称                         │ 本位币 │ 区域   │ 我的角色            │ │
│ │ …                                                                  │ │
│ └────────────────────────────────────────────────────────────────────┘ │
├ StatusBar：共 12 个账套                                           v0.04 ┤
```

## 7. 布局及尺寸

同 T-LIST §1 与 P-HOME §7（UI-PAGE-HOME-001、004 同样适用：卡片改表格；标题固定为 `nav.companies`，不随范围变化）。

**现有两页的差异（如实记录）**：

| 项 | `HomePage`（P-HOME） | `CompanyPage`（P-COMPANIES） |
|---|---|---|
| 问候语 + 副标题 | 有 | 无 |
| sysadmin 默认范围 | `mine` | `all` |
| 范围文案 key | `home.books` / `home.booksAll` | `co.my` / `co.all` |
| 空状态说明 | 恒为 `co.memberHint` | `scope === 'all'` → `co.adminHint`，否则 `co.memberHint` |
| 系统管理入口卡片 | 有（sysadmin） | 无 |
| 卡片内容 | 名称、本位币 · 区域、角色徽标 | 完全相同 |

## 8. 字段定义表

筛选控件：

| 字段名称 | 所属区域 | 顺序 | 控件类型 | 宽度 | 对齐 | 默认值来源 | 必填 | 可编辑 | Tab 序 | 验证规则来源 |
|---|---|---|---|---|---|---|---|---|---|---|
| `co.search` 搜索 | Toolbar 左 | 1 | C-SEARCHBOX（placeholder `co.searchPh`） | 240px | 左 | URL `?q=` | 否 | 是 | 1 | 无；前端 `rank()` 过滤名称、本位币 |
| `co.scope`（新增 key：范围 / Scope，仅作 C-SEGMENTED 的 `aria-label`，不显示可见标签） | Toolbar 左 | 2 | C-SEGMENTED：`mine` = `co.my`，`all` = `co.all` | 内容宽 | — | `isSysadmin ? 'all' : 'mine'`（现有 `useState`） | — | 是 | 2 | 仅 `isSysadmin` 渲染 |

对话框 D-COMPANY-NEW 的字段：见 [P-ADMIN.md](P-ADMIN.md) §8（唯一定义处；本页只是第二个调用入口）。

新增文案：

| key | 中文 | English |
|---|---|---|
| `co.search` | 搜索账套 | Search companies |
| `co.searchPh` | 搜索账套名称… | Search by name… |
| `co.count.all` | 共 {n} 个账套 | {n} companies |

复用：`nav.companies`、`co.my`、`co.all`、`co.empty`、`co.adminHint`、`co.memberHint`、`co.col.*`（P-HOME 新增）、`role.*`、`action.new`、`admin.newCompany`。

## 9. 表格列定义表

与 [P-HOME.md](P-HOME.md) §9 **完全相同**（共享 `CompanyTable`：名称 flex min 240 冻结左 / 本位币 96 / 区域 96（< 1280 隐藏）/ 我的角色 144 徽标）。此处不重复列出，实现 MUST 复用同一定义，MUST NOT 另写一份列。

## 10. 按钮定义表

| 按钮 | 位置 | 变体 | 文案 key | 快捷键 | 可用条件 | 确认 | 操作后 |
|---|---|---|---|---|---|---|---|
| 新建 | PageHeader 右 | primary + `Plus` | `action.new`（Tooltip `admin.newCompany`） | `Alt+N` | 仅 `isSysadmin` 渲染（其他角色永远不存在此动作，UI-BUTTON-034） | 无 | 打开 D-COMPANY-NEW；成功后 UI-BUTTON-068：Toast、列表刷新并把新账套设为 Current 行 |
| 打开账套 | 名称 `link` / 行 `Enter` / 双击 | link | 账套名称 | `Enter` | 始终 | 无 | `navigate('/c/' + c.ID)` |
| 清除筛选 | Toolbar | link | `ui.filter.clear` | — | `q` 非空 | 无 | 清空 `?q=` |

说明：现有 CompanyPage 没有创建入口（创建只在 `/admin`）；「新建」是把**已有功能**（`createCompany`，sysadmin 专属）多放一个入口，并替代现有空状态文案「前往系统管理新建公司」所要求的跳转（DD-066）。

## 11. Tab 顺序及默认焦点

默认焦点：SearchBox。顺序：新建 → SearchBox → 范围切换 → 表格。

## 12. 用户操作流程

1. 进入：`myCompanies(isSysadmin && scope === 'all' ? undefined : 'mine')`（现有）。
2. 过滤 / 切换范围 / ↑↓ + Enter 进入账套。
3. sysadmin：`Alt+N` → D-COMPANY-NEW → 创建 → 新账套出现在列表并为 Current 行 → Enter 进入。

## 13. 不同业务状态下的页面表现

| 角色 | 表现 |
|---|---|
| 普通用户 | 无范围切换、无「新建」 |
| sysadmin | 范围切换默认「全部账套」；有「新建」 |

## 14. 加载、空数据及异常状态

| 情形 | 表现 |
|---|---|
| 首次加载 / 重新加载 | 同 P-HOME §14 |
| 无账套，范围 `all` | C-EMPTY `none`：标题 `co.empty`，说明 `co.adminHint`，按钮「新建」（`action.new` → D-COMPANY-NEW） |
| 无账套，范围 `mine` | C-EMPTY `none`：标题 `co.empty`，说明 `co.memberHint`，无按钮 |
| 筛选无结果 | C-EMPTY `filtered` |
| 加载失败 | C-ERROR + 重试 |

## 15. 不同窗口尺寸下的表现

同 P-HOME §15。

## 16. 与其他页面的一致性要求

- 与 P-HOME 共享表格定义（P-HOME §16）。
- D-COMPANY-NEW 与 P-ADMIN 调用的是同一个对话框组件。
- 合并两页的建议：OQ-50（本期不合并）。

## 17. 必须保留的现有功能

1. 账套列表：名称、本位币、区域、角色；点击进入。
2. sysadmin 范围切换，默认「全部」。
3. 空状态按范围给出不同提示。
4. 非 sysadmin 访问 `/admin` 被重定向到本页（`App.tsx`）。

## 18. 禁止修改的内容

- `myCompanies()` 调用参数规则；`createCompany()` 的请求体（`{ name, base_currency }`）。
- 路由 `/companies` 与 `/admin` 的重定向。
- 后端任何代码。

## 19. 验收标准

1. T-LIST §7 适用项通过。
2. sysadmin 进入时默认选中「全部账套」，请求 `/me/companies`（无 `scope`）。
3. 非 sysadmin：DOM 中不存在「新建」按钮与范围切换。
4. sysadmin 新建账套后，列表出现该行并为 Current 行，Toast 出现。
5. 两种范围下的空状态文案分别为 `co.adminHint` / `co.memberHint`。
