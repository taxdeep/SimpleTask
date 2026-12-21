# P-SETUP · 首次初始化

**必读最小文档集合**：[AI-IMPLEMENTATION-RULES.md](../AI-IMPLEMENTATION-RULES.md) → [02-Design-Tokens.md](../02-Design-Tokens.md) → [templates/T-AUTH.md](../templates/T-AUTH.md) → [components/02-inputs.md](../components/02-inputs.md) → [components/03-accounting-inputs.md](../components/03-accounting-inputs.md)（C-CURRENCY）→ [components/01-buttons.md](../components/01-buttons.md) → [components/07-feedback.md](../components/07-feedback.md) → 本文件。

## 1. Page ID

`P-SETUP`

## 2. 页面名称

首次初始化（First-run setup）。标题 key `auth.setup.title`（新增）。

## 3. 当前源文件路径

`web/src/pages/SetupPage.tsx`（状态 `email` `password` `password2` `company` `currency` `error` `busy`，函数 `handleSubmit`）。无路由：`App.tsx` 在 `!userId && needsFirstRun` 时渲染。

## 4. 继承的页面模板

T-AUTH。

## 5. 使用的公共组件

C-PANEL、C-FIELD（`layout="top"`）、C-INPUT、C-CURRENCY、C-BUTTON、C-MESSAGEBAR、C-SEGMENTED。

## 6. 页面结构示意图

```
              ┌ Panel 360 ────────────────────────────┐
              │ [C] Citus                             │
              │ 初始化系统                      (h1)  │
              │ 首次启动，请设置系统管理员账号。该账号 │
              │ 可以创建公司、创建用户，并在任意公司   │
              │ 分配角色。                     (muted)│
              │ 系统管理员邮箱 *                      │
              │ [__________________________________]  │
              │ 密码 *            至少 10 位 (hint)   │
              │ [__________________________________]  │
              │ 确认密码 *                            │
              │ [__________________________________]  │
              │ 账套名称 *                            │
              │ [My Company________________________]  │
              │ 本位币 *                              │
              │ [CAD ▾]                               │
              │ ⊗ 错误信息（仅出错时）                │
              │ [           创建并进入            ]   │
              └───────────────────────────────────────┘
                 [中|EN]                       v0.04
```

## 7. 布局及尺寸

同 T-AUTH §1–§2。说明段落：`--text-sm` `--color-text-muted`，最多 3 行，正体（现有 `<strong>` 强调去掉，UI-FONT-022）。本位币字段宽 `xs`，其余 100%。视口高不足以容纳 Panel 时，由 UI-LAYOUT-005 的整页滚动兜底（Panel 自身不滚动）。

## 8. 字段定义表

| 字段名称 | 所属区域 | 顺序 | 控件类型 | 宽度 | 对齐 | 默认值来源 | 必填 | 可编辑 | Tab 序 | 验证规则来源 |
|---|---|---|---|---|---|---|---|---|---|---|
| `auth.setup.email` 系统管理员邮箱 | Panel | 1 | C-INPUT（`type="email"`，`autoComplete="email"`，placeholder `you@example.com`） | fill | 左 | 空串（`email`） | 是 | 是 | 1 | 现有：HTML `required`；改为提交时为空 → Invalid + `auth.setup.err.required` |
| `auth.password` 密码 | Panel | 2 | C-INPUT（`type="password"`，`autoComplete="new-password"`）；C-FIELD `hint` = `auth.setup.pwHint` | fill | 左 | 空串 | 是 | 是 | 2 | 现有 `handleSubmit`：`password.length < 10` → 错误（key `auth.setup.err.pwShort`） |
| `auth.setup.password2` 确认密码 | Panel | 3 | C-INPUT（`type="password"`，`autoComplete="new-password"`） | fill | 左 | 空串 | 是 | 是 | 3 | 现有：`password !== password2` → 错误（key `auth.setup.err.pwMismatch`） |
| `auth.setup.company` 账套名称 | Panel | 4 | C-INPUT（`maxLength=120`） | fill | 左 | `'My Company'`（现有初值，保留） | 是 | 是 | 4 | 现有：`required` |
| `common.currency` 本位币 | Panel | 5 | C-CURRENCY | xs | 左 | `'CAD'`（现有初值；此时尚无账套，无法取本位币，保留该默认值，属 UI-ACC-014 的例外 DD-065） | 是 | 是 | 5 | C-CURRENCY 项 10（现有为不校验的普通输入框；后端裁决合法性） |

校验顺序（保持现有顺序，在其前增加必填检查）：必填 → 密码长度 → 两次密码一致。第一个失败的规则：对应字段 Invalid，MessageBar 显示其文案，焦点到该字段，不发请求。现有密码占位符 `••••••••••` 删除（UI-INPUT-005）。

新增文案（现有源码全部写死中文）：

| key | 中文 | English | 取代的硬编码 |
|---|---|---|---|
| `auth.setup.title` | 初始化系统 | Set up Citus | `欢迎使用账本` |
| `auth.setup.intro` | 首次启动，请设置系统管理员账号。该账号可以创建公司、创建用户，并在任意公司分配角色。 | First run: create the system administrator account. It can create companies and users and assign roles in any company. | 同文段落 |
| `auth.setup.email` | 系统管理员邮箱 | Administrator email | `系统管理员邮箱` |
| `auth.setup.pwHint` | 至少 10 位 | At least 10 characters | `密码（至少 10 位）` 中的括注 |
| `auth.setup.password2` | 确认密码 | Confirm password | `确认密码` |
| `auth.setup.company` | 账套名称 | Company name | `账套名称` |
| `auth.setup.submit` | 创建并进入 | Create and continue | `创建并进入` / `创建中…` |
| `auth.setup.err.required` | 请填写所有必填项 | Fill in all required fields | 浏览器原生提示 |
| `auth.setup.err.pwShort` | 密码至少 10 位 | Password must be at least 10 characters | `密码至少 10 位` |
| `auth.setup.err.pwMismatch` | 两次输入的密码不一致 | Passwords do not match | 同文 |
| `auth.setup.err.failed` | 设置失败 | Setup failed | `'设置失败'` |

`auth.password`、`common.currency` 复用（前者在 P-LOGIN 新增，后者已存在）。

## 9. 表格列定义表

不适用：本页没有表格。

## 10. 按钮定义表

| 按钮 | 位置 | 变体 | 文案 key | 快捷键 | 可用条件 | 确认 | 操作后 |
|---|---|---|---|---|---|---|---|
| 创建并进入 | Panel 底部，宽 100% | primary，`type="submit"` | `auth.setup.submit` | 任一单行字段内 `Enter`（本位币菜单打开时 Enter 先选中） | 非提交中 | 无 | 成功：`onDone()`（`App.handleLogin`）进入应用；失败：MessageBar，全部输入保留（密码两项清空，焦点到密码） |
| 语言切换 | Panel 下方左侧 | C-SEGMENTED | — | `←` `→` | 始终 | 无 | 切换语言 |

## 11. Tab 顺序及默认焦点

默认焦点：系统管理员邮箱。顺序：邮箱 → 密码 → 确认密码 → 账套名称 → 本位币 → 创建并进入 → 语言切换。

## 12. 用户操作流程

1. `needsSetup()` 返回 `needs_setup: true` → 渲染本页。
2. 依次填写 5 个字段，Enter 或点击按钮。
3. 前端校验（§8 顺序）。
4. `busy=true`，调用 `createSetup({ email, password, company_name: company, base_currency: currency })`（`POST /api/setup`，与现有一致）。
5. 成功 → `await onDone()`。失败 → MessageBar 显示 `err.message`（兜底 `auth.setup.err.failed`）。

## 13. 不同业务状态下的页面表现

不适用业务状态。页面状态同 T-AUTH §5。系统已初始化后本页不可达（由 `App.tsx` 判定）。

## 14. 加载、空数据及异常状态

| 情形 | 表现 |
|---|---|
| 提交中 | 字段只读，按钮 Loading |
| 后端拒绝（如已初始化、币种非法） | MessageBar 显示映射文案 |
| 网络错误 | MessageBar 显示 `err.message` |

## 15. 不同窗口尺寸下的表现

同 T-AUTH §4。1024×600 下 Panel 高度（约 520px）可完整显示；更矮时整页滚动。

## 16. 与其他页面的一致性要求

与 P-LOGIN 一致（见 P-LOGIN §16）。本位币控件与 D-COMPANY-NEW 的本位币字段相同（C-CURRENCY，`xs`）。

## 17. 必须保留的现有功能

1. 一次性创建系统管理员 + 第一个账套（名称默认 `My Company`，本位币默认 `CAD`）。
2. 密码至少 10 位、两次输入一致的前端校验。
3. 成功后直接进入应用（无需再登录）。

## 18. 禁止修改的内容

- `createSetup()` 的请求体字段名与取值来源；`needsSetup()` 的判定；`App.tsx` 的渲染分支。
- 密码最小长度 10（与后端一致，MUST NOT 调整）。
- 后端任何代码。

## 19. 验收标准

1. T-AUTH §7 通过（字段换成本页 5 个）。
2. 密码 9 位提交：不发请求，密码字段 Invalid，MessageBar 显示 `auth.setup.err.pwShort`。
3. 两次密码不同：确认密码字段 Invalid，显示 `auth.setup.err.pwMismatch`。
4. 本位币输入 `usd` 显示 `USD`；输入 `US` 失焦为 Invalid。
5. 相同输入下 `createSetup` 请求体与改造前逐字段相同。
6. 切到 EN 无中文残留。
