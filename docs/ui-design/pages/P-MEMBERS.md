# P-MEMBERS · 账套成员

**必读最小文档集合**：[AI-IMPLEMENTATION-RULES.md](../AI-IMPLEMENTATION-RULES.md) → [02-Design-Tokens.md](../02-Design-Tokens.md) → [templates/T-LIST.md](../templates/T-LIST.md) → [05-Data-Grid.md](../05-Data-Grid.md) §0、§A → [templates/T-DIALOG.md](../templates/T-DIALOG.md) → [components/02-inputs.md](../components/02-inputs.md)（C-SELECT、C-INPUT、C-FIELD）→ [components/06-overlays.md](../components/06-overlays.md)（C-DIALOG、C-CONFIRM、C-TOAST）→ [07-Action-System.md](../07-Action-System.md) §5、§7 → 本文件。

## 1. Page ID

`P-MEMBERS`

## 2. 页面名称

成员（Members）。导航项 `nav.members`；页面标题 `mem.title`。

## 3. 当前源文件路径

`web/src/pages/MembersPage.tsx`（状态 `members` `error` `ok` `busy` `email` `role`；函数 `refresh` `handleAdd` `changeRole` `handleRemove`；常量 `ROLE_LABEL`）。路由 `/c/:companyID/members`。

## 4. 继承的页面模板

T-LIST。新建方式：UI-TPL-LIST-003 ①（对话框 D-MEMBER-ADD）。

## 5. 使用的公共组件

C-PAGE、C-FILTERBAR、C-SEARCHBOX、C-PANEL、C-DATAGRID、C-SELECT（行内）、C-BADGE、C-BUTTON、C-DIALOG、C-FIELD、C-INPUT、C-CONFIRM、C-TOAST、C-MESSAGEBAR、C-EMPTY、C-ERROR、C-LOADING。

## 6. 页面结构示意图

```
┌ PageHeader：公司成员                                        [+ 添加成员] ┐
├ Toolbar：[🔍 搜索邮箱…]                                          共 4 人 ┤
├ MessageBar ─────────────────────────────────────────────────────────────┤
│ ┌ Panel fill ────────────────────────────────────────────────────────┐ │
│ │ 用户邮箱                       │ 角色          │ 状态     │         │ │
│ │ amy@acme.com                   │ [所有者    ▾] │          │ 移除    │ │
│ │ bob@acme.com                   │ [会计      ▾] │ [已停用] │ 移除    │ │
│ └────────────────────────────────────────────────────────────────────┘ │
├ StatusBar：共 4 人                                    CAD · v0.04        ┤

D-MEMBER-ADD（sm）
┌ 添加成员                                   [X] ┐
│ 用户邮箱 *   [______________________]          │
│              用户需先由系统管理员创建。         │
│ 角色 *       [会计 ▾]                          │
├────────────────────────────────────────────────┤
│                            [取消]  [添加]      │
└────────────────────────────────────────────────┘
```

## 7. 布局及尺寸

同 T-LIST §1。现有页面顶部平铺的「添加成员」表单卡片移入 D-MEMBER-ADD（T-DIALOG 实例登记表）。现有标题里的人数 `（{members.length}）` 移到 Toolbar 计数与 StatusBar。

## 8. 字段定义表

Toolbar：

| 字段名称 | 所属区域 | 顺序 | 控件类型 | 宽度 | 对齐 | 默认值来源 | 必填 | 可编辑 | Tab 序 | 验证规则来源 |
|---|---|---|---|---|---|---|---|---|---|---|
| `mem.search` 搜索 | Toolbar 左 | 1 | C-SEARCHBOX（placeholder `mem.searchPh`） | 240px | 左 | URL `?q=` | 否 | 是 | 1 | 无；前端 `rank()` 过滤邮箱 |

D-MEMBER-ADD（`Field layout="left"`）：

| 字段名称 | 所属区域 | 顺序 | 控件类型 | 宽度 | 对齐 | 默认值来源 | 必填 | 可编辑 | Tab 序 | 验证规则来源 |
|---|---|---|---|---|---|---|---|---|---|---|
| `mem.email` 用户邮箱 | 对话框 | 1 | C-INPUT（`type="email"`，placeholder `user@example.com`，`maxLength=254`）；`hint` = `mem.hint` | fill | 左 | 空串（现有 `email`；每次打开为空，UI-TPL-DIALOG-005） | 是 | 是 | 1 | 现有：HTML `required` + `type="email"`。新设计：为空 → `mem.err.emailRequired`；不含 `@` → `mem.err.emailInvalid`；用户是否存在由后端裁决 |
| `mem.role` 角色 | 对话框 | 2 | C-SELECT，选项 = `ROLES`（`lib/api.ts`：`owner` `admin` `accountant` `viewer`），label = `t('role.' + r)` | lg | 左 | `'accountant'`（现有 `useState('accountant')`） | 是 | 是 | 2 | 无（固定选项） |

| 编号 | 级别 | 规则 |
|---|---|---|
| UI-PAGE-MEMBERS-001 | MUST | 角色文案一律用现有 key `role.owner` / `role.admin` / `role.accountant` / `role.viewer`；删除源码常量 `ROLE_LABEL`（写死中文）。 |
| UI-PAGE-MEMBERS-002 | MUST | 现有 `changeRole` 成功文案 `` `${m.Email} 的{t('mem.role')}已改为 …` `` 中 `{t('mem.role')}` 未加 `$`，会原样显示花括号文本；迁移为 Toast 文案 `mem.toast.roleChanged` 时一并消除（属文案修正）。 |
| UI-PAGE-MEMBERS-003 | MUST | 状态徽标：现有写死英文 `active` / `disabled`。按 UI-ACC-040：启用不显示徽标；停用显示 `neutral` 徽标 `status.inactive`，且整行 Muted（UI-ACC-044）。 |

新增文案：

| key | 中文 | English | 取代的硬编码 |
|---|---|---|---|
| `mem.search` | 搜索成员 | Search members | — |
| `mem.searchPh` | 搜索邮箱… | Search by email… | — |
| `mem.count` | 共 {n} 人 | {n} members | 标题中的 `（n）` |
| `mem.addSubmit` | 添加 | Add | —（对话框主按钮，UI-TPL-DIALOG-003） |
| `mem.err.emailRequired` | 请填写用户邮箱 | Enter the user's email | 浏览器原生提示 |
| `mem.err.emailInvalid` | 邮箱格式不正确 | Enter a valid email | 同上 |
| `mem.toast.added` | 已添加 {email} 为{role} | Added {email} as {role} | `已添加 … 为 …` |
| `mem.toast.roleChanged` | {email} 的角色已改为{role} | {email} is now {role} | 见 UI-PAGE-MEMBERS-002 |
| `mem.toast.removed` | 已移除 {email} | Removed {email} | `已移除 …` |
| `mem.removeConfirm` | 移除成员 {email}？ | Remove {email} from this company? | —（现有无确认） |
| `mem.removeConfirm.body` | 该用户将无法再进入此账套。用户账号本身不会被删除。 | They will no longer be able to open this company. The user account itself is not deleted. | — |
| `mem.empty` | 还没有成员 | No members yet | `doc.empty` |
| `mem.err.load` / `mem.err.add` / `mem.err.role` / `mem.err.remove` | 加载失败 / 添加成员失败 / 修改角色失败 / 移除失败 | Failed to load / add / change role / remove | 同文兜底文案 |
| `status.inactive` | 已停用 | Inactive | `disabled`（若 09 已新增同名 key 则复用） |

复用：`mem.title`、`mem.add`、`mem.email`、`mem.role`、`mem.status`、`mem.remove`、`mem.hint`（取代现有写死的较长说明「用户需先由系统管理员创建。添加后，该用户即可切换到此公司，并拥有下面指定的角色。」——以已存在的 key 文案为准）、`role.*`、`action.cancel`。

## 9. 表格列定义表

C-DATAGRID，行类型 `Member { UserID, Email, Role, Active }`，`rowKey = m.UserID`。默认排序：后端返回顺序；邮箱列可排序。`rowMuted = !m.Active`。

| 列名称 | 顺序 | 默认宽 | 最小宽 | 最大宽 | 自适应 | 数据类型 | 编辑方式 | 对齐 | 数字格式 | 冻结 | 可见性 |
|---|---|---|---|---|---|---|---|---|---|---|---|
| `mem.email` 用户邮箱 | 1 | — | 240 | — | flex | `text` | 只读 | 左 | — | 左 | 始终 |
| `mem.role` 角色 | 2 | 160 | 160 | 160 | 固定 | `custom` | **行内 C-SELECT**（`size` 随行高，选项同 D-MEMBER-ADD；C-DATAGRID 项 3 允许的单一行内控件） | 左 | — | — | 始终 |
| `mem.status` 状态 | 3 | 96 | 96 | 96 | 固定 | `badge` | 只读 | 左 | — | — | 始终 |
| （操作） | 4 | 72 | 72 | 72 | 固定 | `actions` | `link` 按钮「移除」 | 左 | — | 右 | 始终 |

行内角色 C-SELECT：选择即提交（现有 `onChange → changeRole`，无确认、无保存按钮，保持）。提交期间该行的 Select 为 Read-only 并显示 C-LOADING `inline`；失败 → 值回滚为原角色 + MessageBar。行内控件外观按 05 §B.6 的单元格内控件外观（无边框，行 Hover / Current 时显示边框）。

## 10. 按钮定义表

| 按钮 | 位置 | 变体 | 文案 key | 快捷键 | 可用条件 | 确认 | 操作后 |
|---|---|---|---|---|---|---|---|
| 添加成员 | PageHeader 右 | primary + `Plus` | `mem.add` | `Alt+N` | 列表加载成功（无权限时不渲染） | 无 | 打开 D-MEMBER-ADD |
| 添加（对话框主操作） | D-MEMBER-ADD 底栏右 | primary | `mem.addSubmit` | `Enter` / `Ctrl+Enter` | 非提交中 | 无 | `addMember(companyID, email, role)`；成功 UI-BUTTON-068：Toast `mem.toast.added`，`refresh()`，新成员设为 Current 行 |
| 取消 | D-MEMBER-ADD 底栏 | secondary | `action.cancel` | `Esc` | 非提交中 | 无 | 关闭 |
| 移除 | 行操作列 | link（`danger` 文字色） | `mem.remove` | — | 非该行提交中 | C-CONFIRM：标题 `mem.removeConfirm`，正文 `mem.removeConfirm.body`，确认按钮 `mem.remove`，danger（07 §5；现有无确认，新增） | `removeMember(companyID, m.UserID)`；UI-BUTTON-065：Toast `mem.toast.removed`，列表刷新 |

## 11. Tab 顺序及默认焦点

默认焦点：SearchBox。顺序：添加成员 → SearchBox → 表格（Current 行）→ 行内角色 Select → 移除。表格内 ↑↓ 换行；`Tab` 进入当前行的角色 Select（`Alt+↓` / `Enter` 打开）；`Esc` 回到行。

## 12. 用户操作流程

1. 进入：`listMembers(companyID)` → `r.members`（现有 `refresh`）。
2. 添加：`Alt+N` → 输入邮箱 → Tab → 选角色 → Enter → Toast，列表刷新。
3. 改角色：选中行 → Tab → 打开 Select → 选中 → `setMemberRole(companyID, m.UserID, next)` → Toast `mem.toast.roleChanged` → `refresh()`。选择与当前相同的角色不发请求。
4. 移除：点「移除」→ 确认 → `removeMember` → Toast → `refresh()`。

## 13. 不同业务状态下的页面表现

| 情形 | 表现 |
|---|---|
| 成员启用 | 正常行，状态列空 |
| 成员账号已停用（`Active=false`） | 行 Muted + `status.inactive` 徽标；角色 Select 与「移除」仍可用（现有如此） |
| 当前用户角色无权管理成员（API 仅 owner / admin / sysadmin 可用） | `listMembers` 返回 403 → C-ERROR forbidden；不渲染「添加成员」 |
| 后端拒绝的变更（如移除 / 降级最后一位所有者） | MessageBar 显示后端映射文案；行内 Select 回滚 |

## 14. 加载、空数据及异常状态

| 情形 | 表现 |
|---|---|
| 首次加载 | `skeleton-table` |
| 操作后刷新 | 旧数据 + `bar`，保留 Current 行与滚动位置 |
| 无成员 | C-EMPTY `none`：`mem.empty` + 按钮 `mem.add` |
| 筛选无结果 | C-EMPTY `filtered` |
| 加载失败 | C-ERROR + 重试 |
| 添加失败（用户不存在、已是成员等） | 对话框内 MessageBar，保持打开，输入保留 |

## 15. 不同窗口尺寸下的表现

同 T-LIST §4。列最小宽之和 240+160+96+72 = 568px，任何支持宽度下无横向滚动、不隐藏列。

## 16. 与其他页面的一致性要求

- 角色文案与 P-HOME / P-COMPANIES / P-ADMIN 的角色徽标使用同一组 `role.*` key。
- 状态徽标规则与 P-ADMIN 用户表相同。
- 对话框结构与 D-USER-NEW 相同（同为 `sm`）。

## 17. 必须保留的现有功能

1. 按邮箱添加已存在的用户为成员，并指定角色（默认会计）。
2. 成员列表：邮箱、角色、状态。
3. 行内直接修改角色，选择即生效。
4. 移除成员。
5. 提示「用户需先由系统管理员创建」。
6. 每次操作后刷新列表并给出结果反馈。

## 18. 禁止修改的内容

- `listMembers` / `addMember` / `setMemberRole` / `removeMember` 的调用与请求体（`{ email, role }`、`{ role }`）。
- `ROLES` 常量与角色取值；权限判定（后端）。
- 路由 `/c/:companyID/members`；后端任何代码。

## 19. 验收标准

1. T-LIST §7 适用项通过；T-DIALOG §7 对 D-MEMBER-ADD 通过。
2. 纯键盘完成：添加成员、修改角色。
3. 修改角色后 Toast 文案不含花括号残留（UI-PAGE-MEMBERS-002）。
4. 点击「移除」出现确认，默认焦点在「取消」。
5. 切到 EN：角色、状态、提示均为英文（无 `所有者`、无 `active/disabled` 原文）。
6. 无权限角色访问：显示无权限状态且无「添加成员」。
7. 相同操作下 4 个 API 的请求与改造前一致。
