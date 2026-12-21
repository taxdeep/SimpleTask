# P-ADMIN · 系统管理

**必读最小文档集合**：[AI-IMPLEMENTATION-RULES.md](../AI-IMPLEMENTATION-RULES.md) → [02-Design-Tokens.md](../02-Design-Tokens.md) → [templates/T-LIST.md](../templates/T-LIST.md) → [05-Data-Grid.md](../05-Data-Grid.md) §0、§A → [components/04-navigation.md](../components/04-navigation.md)（C-TABS、C-FILTERBAR）→ [templates/T-DIALOG.md](../templates/T-DIALOG.md) → [components/02-inputs.md](../components/02-inputs.md)（C-INPUT、C-CHECKBOX、C-DATEPICKER）→ [components/03-accounting-inputs.md](../components/03-accounting-inputs.md)（C-CURRENCY）→ [components/06-overlays.md](../components/06-overlays.md) → [07-Action-System.md](../07-Action-System.md) §5、§7 → 本文件。

## 1. Page ID

`P-ADMIN`（两个 Tab：`P-ADMIN-USERS`、`P-ADMIN-COMPANIES`）

## 2. 页面名称

系统管理（System administration）。导航项 `nav.admin`；页面标题 `admin.title`。

## 3. 当前源文件路径

`web/src/pages/AdminPage.tsx`（状态 `users` `companies` `error` `ok` `busy`、新建用户表单 `email` `password` `sysadmin`、新建账套表单 `companyName` `currency`；函数 `refresh` `handleCreateUser` `handleCreateCompany` `toggleActive` `handleSetFiscalYearStart`）。路由 `/admin`（`App.tsx`：非 sysadmin → `<Navigate to="/companies" replace />`）。

## 4. 继承的页面模板

T-LIST ×2，经 C-TABS 组合（UI-TPL-002）：`用户`（`?view=users`，缺省）｜`公司`（`?view=companies`）。两个 Tab 带计数。新建方式：UI-TPL-LIST-003 ①（D-USER-NEW / D-COMPANY-NEW）。

## 5. 使用的公共组件

C-PAGE、C-TABS、C-FILTERBAR、C-SEARCHBOX、C-PANEL、C-DATAGRID、C-BADGE、C-BUTTON、C-DATEPICKER（行内）、C-DIALOG、C-FIELD、C-INPUT、C-CHECKBOX、C-CURRENCY、C-CONFIRM、C-TOAST、C-MESSAGEBAR、C-EMPTY、C-ERROR、C-LOADING。

## 6. 页面结构示意图

```
┌ PageHeader：系统管理                                            [+ 新建] ┐
├ Tabs：[用户 (5)]  公司 (12) ────────────────────────────────────────────┤
├ Toolbar：[🔍 搜索邮箱…]                                          共 5 个 ┤
├ MessageBar ─────────────────────────────────────────────────────────────┤
│ 用户 Tab                                                                │
│ │ 用户邮箱                    │ 系统管理员 │ 状态     │                │ │
│ │ amy@acme.com                │ 是         │          │ 停用           │ │
│ │ bob@acme.com                │ —          │ [已停用] │ 启用           │ │
│ 公司 Tab                                                                │
│ │ 名称              │ 本位币 │ 财年起始     │ 角色       │              │ │
│ │ ACME Ltd.         │ CAD    │ [2026-01-01] │ [所有者]   │ 成员  进入账本│ │
├ StatusBar：共 5 个用户                                            v0.04 ┤
```

## 7. 布局及尺寸

每个 Tab 同 T-LIST §1。现有四宫格（两个新建表单卡片 + 两张列表卡片 + 底部消息区）拆为：两个列表 Tab + 两个对话框；消息统一走 MessageBar / Toast（UI-FB 总表）。

| 编号 | 级别 | 规则 |
|---|---|---|
| UI-PAGE-ADMIN-001 | MUST | PageHeader 只有一个「新建」按钮，位置不随 Tab 变化；其目标随当前 Tab：用户 Tab → D-USER-NEW，公司 Tab → D-COMPANY-NEW（Tooltip 相应为 `admin.newUser` / `admin.newCompany`）。 |
| UI-PAGE-ADMIN-002 | MUST | 两个列表的数据在进入页面时一次并行加载（现有 `Promise.all([listUsers(), myCompanies()])`，保持）；任一操作后执行现有 `refresh()`。Tab 计数 = 各自总数。 |
| UI-PAGE-ADMIN-003 | MUST | 公司表的「财年起始」保留为**行内可编辑控件**（现有交互：行内日期框，失焦且值有变化时保存；失败回滚为已保存值）。它是该表的单一行内控件（C-DATAGRID 项 3）。控件由 `<input type="date">` 换为 C-DATEPICKER；提交时机 = 失焦或 `Enter`，条件沿用现有：值非空且 ≠ `c.FiscalYearStart` 才调用 API；值非法（Invalid）或为空 → 不提交，失焦时恢复为已保存值。提交中该格 Read-only + C-LOADING `inline`。成功 → Toast `admin.toast.fySaved`；失败 → 回滚 + MessageBar（现有回滚逻辑）。不加确认（现有无确认；该修改的后果由后端校验，且 P-PROFILE 也可修改同一设置）。记为 DD-064。 |

## 8. 字段定义表

Toolbar（两个 Tab 各一个 SearchBox）：

| 字段名称 | 所属区域 | 顺序 | 控件类型 | 宽度 | 对齐 | 默认值来源 | 必填 | 可编辑 | Tab 序 | 验证规则来源 |
|---|---|---|---|---|---|---|---|---|---|---|
| `admin.search` 搜索 | Toolbar 左 | 1 | C-SEARCHBOX（placeholder：用户 Tab `admin.searchUserPh`；公司 Tab `admin.searchCoPh`） | 240px | 左 | URL `?q=`（切换 Tab 时清空） | 否 | 是 | 1 | 无；前端 `rank()`：用户按邮箱，公司按名称、本位币 |

**D-USER-NEW**（`sm`，标题 `admin.newUser`，`Field layout="left"`）：

| 字段名称 | 所属区域 | 顺序 | 控件类型 | 宽度 | 对齐 | 默认值来源 | 必填 | 可编辑 | Tab 序 | 验证规则来源 |
|---|---|---|---|---|---|---|---|---|---|---|
| `mem.email` 用户邮箱 | 对话框 | 1 | C-INPUT（`type="email"`，placeholder `user@example.com`） | fill | 左 | 空串（`email`） | 是 | 是 | 1 | 现有：`required` + `type="email"`。为空 → `admin.err.emailRequired`；不含 `@` → `admin.err.emailInvalid` |
| `admin.password` 初始密码（至少 10 位） | 对话框 | 2 | C-INPUT（`type="password"`，`autoComplete="new-password"`） | fill | 左 | 空串（`password`） | 是 | 是 | 2 | 现有：`required minLength={10}`。长度 < 10 → `admin.err.pwShort` |
| `admin.isSysadmin` 系统管理员 | 对话框 | 3 | C-CHECKBOX（控件列；标签列留空，文字作为 Checkbox 的 `label`） | — | 左 | `false`（`sysadmin`） | 否 | 是 | 3 | 无 |

说明：对话框控件列可用宽为 `sm`（400 − 32 − 144 − 12 = 212px），两个输入取 `fill`。现有标签 `admin.password` 的文案已含「至少 10 位」，不再另加 hint。

**D-COMPANY-NEW**（`md`，标题 `admin.newCompany`；本定义同时供 P-COMPANIES 使用）：

| 字段名称 | 所属区域 | 顺序 | 控件类型 | 宽度 | 对齐 | 默认值来源 | 必填 | 可编辑 | Tab 序 | 验证规则来源 |
|---|---|---|---|---|---|---|---|---|---|---|
| `admin.companyName` 公司名称 | 对话框 | 1 | C-INPUT（`maxLength=120`）；`hint` = `admin.provisionHint` | xl | 左 | 空串（`companyName`） | 是 | 是 | 1 | 现有：`required`。为空 → `admin.err.nameRequired` |
| `admin.currency` 本位币 | 对话框 | 2 | C-CURRENCY（现有为普通 `<input className="w-60">`） | xs | 左 | `'CAD'`（现有 `useState('CAD')`；不在账套内，无本位币可取，保留，DD-065） | 是 | 是 | 2 | 现有：`required`；C-CURRENCY 项 10；合法性由后端裁决 |

现有公司名称占位符 `如 Acme Ltd`（写死中文）删除（UI-INPUT-005）。

新增文案：

| key | 中文 | English | 取代的硬编码 |
|---|---|---|---|
| `admin.search` | 搜索 | Search | — |
| `admin.searchUserPh` | 搜索邮箱… | Search by email… | — |
| `admin.searchCoPh` | 搜索公司名称… | Search by name… | — |
| `admin.count.users` | 共 {n} 个用户 | {n} users | 标题中的 `（n）` |
| `admin.count.companies` | 共 {n} 个公司 | {n} companies | 同上 |
| `admin.err.emailRequired` | 请填写用户邮箱 | Enter an email | 浏览器原生提示 |
| `admin.err.emailInvalid` | 邮箱格式不正确 | Enter a valid email | 同上 |
| `admin.err.pwShort` | 初始密码至少 10 位 | Initial password must be at least 10 characters | 同上（`minLength`） |
| `admin.err.nameRequired` | 请填写公司名称 | Enter a company name | 同上 |
| `admin.toast.userCreated` | 用户 {email} 已创建 | User {email} created | `用户 … 已创建` |
| `admin.toast.companyCreated` | 公司 {name} 已创建（含科目、税码、期间） | Company {name} created (with chart, tax codes and periods) | `公司 … 已创建（含科目、税码、期间）` |
| `admin.toast.userDisabled` | 已停用 {email} | Disabled {email} | —（现有无成功反馈） |
| `admin.toast.userEnabled` | 已启用 {email} | Enabled {email} | — |
| `admin.toast.fySaved` | {name} 的财年起始日已改为 {date} | Fiscal year start of {name} set to {date} | — |
| `admin.userToggleConfirm.disable` | 停用用户 {email}？ | Disable {email}? | —（现有无确认；07 §5 的 `admin.userToggleConfirm` 拆为两条） |
| `admin.userToggleConfirm.disable.body` | 该用户将无法登录，直到重新启用。 | They will not be able to sign in until re-enabled. | — |
| `admin.userToggleConfirm.enable` | 启用用户 {email}？ | Enable {email}? | — |
| `admin.empty.users` | 还没有用户 | No users yet | `doc.empty` |
| `admin.empty.companies` | 还没有公司 | No companies yet | —（现有公司表无空状态） |
| `admin.err.load` / `admin.err.createUser` / `admin.err.createCompany` / `admin.err.toggle` / `admin.err.save` | 加载失败 / 创建用户失败 / 创建公司失败 / 操作失败 / 保存失败 | Failed to load / create user / create company / update / save | 同文兜底文案 |

复用：`admin.title`、`admin.newUser`、`admin.newCompany`、`admin.users`、`admin.companies`、`admin.isSysadmin`、`admin.active`（启用）、`admin.disable`（停用）、`admin.create`（两个对话框的主按钮；现有文案「创建」是具体动词，符合 UI-TPL-DIALOG-003）、`admin.password`、`admin.currency`、`admin.companyName`、`admin.provisionHint`、`admin.fiscalYear`、`admin.enter`、`mem.email`、`mem.role`、`mem.status`、`doc.name`、`nav.members`、`common.yes`、`role.*`、`status.inactive`、`action.new`、`action.cancel`。

## 9. 表格列定义表

### 9.1 用户表（P-ADMIN-USERS）

C-DATAGRID，行类型 `AdminUser { ID, Email, IsSysadmin, Active }`，`rowKey = u.ID`，`rowMuted = !u.Active`。默认顺序：后端返回；邮箱可排序。

| 列名称 | 顺序 | 默认宽 | 最小宽 | 最大宽 | 自适应 | 数据类型 | 编辑方式 | 对齐 | 数字格式 | 冻结 | 可见性 |
|---|---|---|---|---|---|---|---|---|---|---|---|
| `mem.email` 用户邮箱 | 1 | — | 240 | — | flex | `text` | 只读 | 左 | — | 左 | 始终 |
| `admin.isSysadmin` 系统管理员（`IsSysadmin` → `common.yes`，否则 `—`；现有写死 `'是'`） | 2 | 112 | 112 | 112 | 固定 | `text` | 只读 | 左 | UI-ACC-003 ③（`—`） | — | 始终 |
| `mem.status` 状态（启用 → 空；停用 → `status.inactive` neutral 徽标；现有写死 `active` / `disabled`） | 3 | 96 | 96 | 96 | 固定 | `badge` | 只读 | 左 | — | — | 始终 |
| （操作） | 4 | 72 | 72 | 72 | 固定 | `actions` | `link` 按钮：启用中 → `admin.disable`（danger 文字色）；已停用 → `admin.active` | 左 | — | 右 | 始终 |

### 9.2 公司表（P-ADMIN-COMPANIES）

C-DATAGRID，行类型 `Company`，`rowKey = c.ID`，数据 = `myCompanies()`（无 `scope`，sysadmin 得到全部）。名称可排序。行主动作（`Enter` / 双击）= 进入账本。

| 列名称 | 顺序 | 默认宽 | 最小宽 | 最大宽 | 自适应 | 数据类型 | 编辑方式 | 对齐 | 数字格式 | 冻结 | 可见性 |
|---|---|---|---|---|---|---|---|---|---|---|---|
| `doc.name` 名称 | 1 | — | 240 | — | flex | `text` | 只读 | 左 | — | 左 | 始终 |
| `admin.currency` 本位币 | 2 | 96 | 96 | 96 | 固定 | `code` | 只读 | 左 | — | — | 始终 |
| `admin.fiscalYear` 财年起始（`c.FiscalYearStart`） | 3 | 144 | 144 | 144 | 固定 | `custom` | **行内 C-DATEPICKER**（UI-PAGE-ADMIN-003） | 左 | UI-ACC-050 | — | 始终 |
| `mem.role` 角色（`c.Role`） | 4 | 128 | 128 | 128 | 固定 | `badge` | 只读 | 左 | — | — | 宽 < 1280 隐藏 |
| （操作） | 5 | 168 | 168 | 168 | 固定 | `actions` | 两个 `link` 按钮：`nav.members`、`admin.enter` | 左 | — | 右 | 始终 |

角色徽标：现有直接输出原始值（如 `sysadmin`）且恒为 `badge-info`；改为 `t('role.' + c.Role)`，tone 同 P-HOME §9（`sysadmin` → info，其余 → neutral）；`c.Role` 为空 → `—`。

## 10. 按钮定义表

| 按钮 | 位置 | 变体 | 文案 key | 快捷键 | 可用条件 | 确认 | 操作后 |
|---|---|---|---|---|---|---|---|
| 新建 | PageHeader 右 | primary + `Plus` | `action.new` | `Alt+N` | 始终 | 无 | UI-PAGE-ADMIN-001 |
| 创建（D-USER-NEW） | 对话框底栏右 | primary | `admin.create` | `Enter` / `Ctrl+Enter` | 非提交中 | 无 | `createUser({ email, password, is_sysadmin: sysadmin })`；UI-BUTTON-068：Toast `admin.toast.userCreated`，`refresh()`，新用户为 Current 行 |
| 创建（D-COMPANY-NEW） | 对话框底栏右 | primary | `admin.create` | 同上 | 非提交中 | 无 | `createCompany({ name: companyName, base_currency: currency })`；Toast `admin.toast.companyCreated`（`name` = 返回的 `c.Name`），`refresh()`，新公司为 Current 行 |
| 取消 | 两个对话框底栏 | secondary | `action.cancel` | `Esc` | 非提交中 | 无 | 关闭 |
| 停用 / 启用 | 用户表行操作 | link | `admin.disable` / `admin.active` | — | 非该行提交中 | C-CONFIRM（07 §5）：停用 → 标题 `admin.userToggleConfirm.disable` + 正文，确认按钮 `admin.disable`，danger；启用 → 标题 `admin.userToggleConfirm.enable`，确认按钮 `admin.active`，非 danger | `setUserActive(u.ID, !u.Active)`；Toast；`refresh()`（UI-BUTTON-069） |
| 成员 | 公司表行操作 | link | `nav.members` | — | 始终 | 无 | 跳转 `/c/:id/members`（现有） |
| 进入账本 | 公司表行操作 / 行 `Enter` / 双击 | link | `admin.enter` | `Enter` | 始终 | 无 | 跳转 `/c/:id`（现有） |

## 11. Tab 顺序及默认焦点

默认焦点：SearchBox。顺序：新建 → Tabs → SearchBox → 表格（Current 行）→ 行内控件（公司表：财年起始 → 成员 → 进入账本；用户表：停用 / 启用）。`Alt+1` / `Alt+2` 切换 Tab，切换后焦点到该 Tab 的 SearchBox。

## 12. 用户操作流程

1. 进入：`Promise.all([listUsers(), myCompanies()])`。
2. 新建用户：`Alt+N`（用户 Tab）→ 邮箱 → 初始密码 → （勾选系统管理员）→ Enter。
3. 停用 / 启用用户：行操作 → 确认 → `setUserActive`。
4. 新建公司：`Alt+2` → `Alt+N` → 名称 → 本位币 → Enter。后端自动生成科目表、税码与期间（`admin.provisionHint`）。
5. 修改财年起始：公司表选中行 → Tab 到日期格 → 输入新日期 → Enter / 失焦 → `setCompanyFiscalYearStart(c.ID, value)`（`PATCH …/fiscal-year-start`，请求体 `{ start }`）。
6. 进入账本 / 管理成员：行操作链接。

## 13. 不同业务状态下的页面表现

| 情形 | 表现 |
|---|---|
| 非 sysadmin | 路由层重定向到 `/companies`（现有），本页不渲染 |
| 用户已停用 | 行 Muted + 徽标；操作为「启用」 |
| 后端拒绝（如停用自己 / 最后一个 sysadmin、财年起始日造成期间冲突） | MessageBar 显示后端映射文案；财年格回滚 |

## 14. 加载、空数据及异常状态

| 情形 | 表现 |
|---|---|
| 首次加载 | 两个 Tab 的表格均 `skeleton-table`；Tab 计数不显示 |
| 操作后刷新 | 旧数据 + `bar` |
| 加载失败（`Promise.all` 整体失败） | 两个 Tab 均 C-ERROR + 重试 |
| 无用户 / 无公司 | C-EMPTY `none`：`admin.empty.users` / `admin.empty.companies` + 按钮「新建」 |
| 筛选无结果 | C-EMPTY `filtered` |
| 创建失败（邮箱已存在、币种非法等） | 对话框内 MessageBar，保持打开 |

## 15. 不同窗口尺寸下的表现

同 T-LIST §4。公司表 < 1280 时隐藏「角色」列；隐藏后最小宽之和 240+96+144+168 = 648px，无横向滚动。

## 16. 与其他页面的一致性要求

- D-COMPANY-NEW 与 P-COMPANIES 共用。
- 财年起始日在 P-PROFILE 也可修改（同一 API）；两处的日期控件与格式一致。是否在本页保留该行内编辑：OQ-51。
- 用户状态徽标、角色文案与 P-MEMBERS 一致。

## 17. 必须保留的现有功能

1. 新建用户：邮箱、初始密码（≥ 10 位）、是否系统管理员。
2. 用户列表：邮箱、是否系统管理员、状态；停用 / 启用。
3. 新建公司：名称、本位币（默认 CAD）；提示自动生成科目、税码、期间。
4. 公司列表：名称、本位币、财年起始（行内修改，失败回滚）、角色；跳转成员页、进入账本。
5. 仅 sysadmin 可访问。

## 18. 禁止修改的内容

- `listUsers` / `createUser` / `setUserActive` / `createCompany` / `myCompanies` / `setCompanyFiscalYearStart` 的调用与请求体。
- 初始密码最小长度 10；`/admin` 的 sysadmin 守卫与重定向。
- 财年起始日修改的后端校验与期间生成逻辑；后端任何代码。

## 19. 验收标准

1. T-LIST §7 适用项对两个 Tab 分别通过；T-DIALOG §7 对两个对话框通过。
2. 切换 Tab：「新建」按钮位置不变，目标对话框随 Tab 变化；刷新后停留在同一 Tab。
3. 密码 9 位：不发请求，字段下显示 `admin.err.pwShort`。
4. 停用用户出现确认（默认焦点「取消」）；启用用户出现非危险确认。
5. 财年起始：改为新日期失焦 → 发出 `PATCH`；改回原值或清空 → 不发请求；后端拒绝 → 格内恢复原值且 MessageBar 出现。
6. 切到 EN：无 `是`、`停用`、`启用`、`active`、`disabled`、`如 Acme Ltd` 等写死文本。
7. 相同操作下各 API 请求与改造前一致。
