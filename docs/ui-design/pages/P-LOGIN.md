# P-LOGIN · 登录

**必读最小文档集合**：[AI-IMPLEMENTATION-RULES.md](../AI-IMPLEMENTATION-RULES.md) → [02-Design-Tokens.md](../02-Design-Tokens.md) → [templates/T-AUTH.md](../templates/T-AUTH.md) → [components/02-inputs.md](../components/02-inputs.md)（C-FIELD、C-INPUT）→ [components/01-buttons.md](../components/01-buttons.md)（C-BUTTON、C-SEGMENTED）→ [components/07-feedback.md](../components/07-feedback.md)（C-MESSAGEBAR、C-LOADING）→ 本文件。

## 1. Page ID

`P-LOGIN`

## 2. 页面名称

登录（Sign in）。标题 key `auth.login.title`（新增）。

## 3. 当前源文件路径

`web/src/pages/LoginPage.tsx`（状态 `email` `password` `error` `busy`，函数 `handleSubmit`）。无路由：由 `web/src/App.tsx` 在 `!userId && !needsFirstRun` 时直接渲染（`<LanguageProvider><LoginPage onLogin={handleLogin} /></LanguageProvider>`），浏览器地址不变。

## 4. 继承的页面模板

T-AUTH。不使用 Application Shell。

## 5. 使用的公共组件

C-PANEL、C-FIELD（`layout="top"`）、C-INPUT、C-BUTTON、C-MESSAGEBAR、C-SEGMENTED、C-LOADING。

## 6. 页面结构示意图

```
（视口，背景 --color-bg）
              ┌ Panel 360 ────────────────────────────┐
              │ [C] Citus                             │
              │ 登录                            (h1)  │
              │ 登录以管理你的账套              (muted)│
              │ 邮箱                                  │
              │ [__________________________________]  │
              │ 密码                                  │
              │ [__________________________________]  │
              │ ⊗ 邮箱或密码不正确   （仅失败时）      │
              │ [              登录               ]   │
              └───────────────────────────────────────┘
                 [中|EN]                       v0.04
```

## 7. 布局及尺寸

同 T-AUTH §1–§2（UI-TPL-AUTH-001～005）。标题下方一行说明文字（`--text-sm` `--color-text-muted`，与标题间距 `--space-1`，与第一个字段间距 `--space-4`）。

## 8. 字段定义表

| 字段名称 | 所属区域 | 顺序 | 控件类型 | 宽度 | 对齐 | 默认值来源 | 必填 | 可编辑 | Tab 序 | 验证规则来源 |
|---|---|---|---|---|---|---|---|---|---|---|
| `auth.email` 邮箱 | Panel | 1 | C-INPUT（`type="email"`，`autoComplete="email"`，`maxLength=254`） | fill（100%） | 左 | 空串（见 UI-PAGE-LOGIN-001；现有 `useState('lei@example.com')` 是开发残留） | 是 | 是 | 1 | 现有：HTML `required`。新设计：提交时为空 → 字段 Invalid，MessageBar `auth.err.required` |
| `auth.password` 密码 | Panel | 2 | C-INPUT（`type="password"`，`autoComplete="current-password"`） | fill | 左 | 空串（`password`）；登录失败后清空 | 是 | 是 | 2 | 同上（`required`） |

| 编号 | 级别 | 规则 |
|---|---|---|
| UI-PAGE-LOGIN-001 | MUST | 邮箱初值为空串。MUST NOT 在源码中保留任何预填邮箱（DD-060）。 |
| UI-PAGE-LOGIN-002 | MUST | 用 `<form onSubmit>` 包裹，`noValidate`（不用浏览器原生气泡提示，统一走 MessageBar）；控件带 `name="email"` / `name="password"` 以便浏览器密码管理器工作。 |
| UI-PAGE-LOGIN-003 | MUST | 语言：登录前没有账套，语言取 `LanguageProvider` 的现有来源（`localStorage['workbuddy.lang']`）；C-SEGMENTED 切换即调用现有 `setLang`。 |

新增文案（现有源码全部写死中文）：

| key | 中文 | English | 取代的硬编码 |
|---|---|---|---|
| `auth.login.title` | 登录 | Sign in | `<h1>账本</h1>`（产品名改由品牌行 `Citus` 承担） |
| `auth.login.subtitle` | 登录以管理你的账套 | Sign in to manage your books | 同文 |
| `auth.email` | 邮箱 | Email | `邮箱` |
| `auth.password` | 密码 | Password | `密码` |
| `auth.login.submit` | 登录 | Sign in | `登录` / `登录中…`（Loading 不改文案，UI-CMP-006） |
| `auth.err.required` | 请填写邮箱和密码 | Enter your email and password | 浏览器原生 required 提示 |
| `auth.err.failed` | 登录失败 | Sign-in failed | `'登录失败'`（非 Error 对象时的兜底） |
| `ui.loading` | 加载中… | Loading… | `App.tsx` 的 `加载中…`（若 12-Implementation-Guide 已定义同名 key 则复用） |

## 9. 表格列定义表

不适用：本页没有表格。

## 10. 按钮定义表

| 按钮 | 位置 | 变体 | 文案 key | 快捷键 | 可用条件 | 确认 | 操作后 |
|---|---|---|---|---|---|---|---|
| 登录 | Panel 底部，宽 100% | primary，`type="submit"` | `auth.login.submit` | 任一字段内 `Enter` | 非提交中（提交中为 Loading） | 无 | 成功：调用 `onLogin()`（`App.handleLogin` → `me()`）进入应用；失败：见 §12 |
| 语言切换 | Panel 下方左侧 | C-SEGMENTED（中 / EN） | — | `←` `→` | 始终 | 无 | 立即切换界面语言 |

本页没有：注册、忘记密码、记住我、第三方登录（UI-TPL-AUTH-007）。

## 11. Tab 顺序及默认焦点

默认焦点：邮箱。顺序：邮箱 → 密码 → 登录 → 语言切换。

## 12. 用户操作流程

1. 应用启动：`App.tsx` 调 `me()`；失败则调 `needsSetup()`；`needs_setup=false` → 渲染本页。启动检查期间整页 C-LOADING `center`（取代 `<div className="center">加载中…</div>`）。
2. 输入邮箱 → Tab → 输入密码 → Enter。
3. 前端校验：任一为空 → 对应字段 Invalid，MessageBar `auth.err.required`，焦点到第一个空字段，不发请求。
4. `busy=true`：字段只读、按钮 Loading。调用 `login(email, password)`（`POST /api/auth/login`，请求体 `{ email, password }`，与现有一致）。
5. 成功：`await onLogin()`。
6. 失败：MessageBar（`error`，不可关闭）显示 `err.message`（`lib/api.ts` 已映射的文案）；非 Error 时显示 `auth.err.failed`；密码清空并获得焦点，邮箱保留（T-AUTH §5）。再次提交时先清除旧错误。

## 13. 不同业务状态下的页面表现

不适用业务状态。页面状态：就绪 / 提交中 / 失败（T-AUTH §5）。

## 14. 加载、空数据及异常状态

| 情形 | 表现 |
|---|---|
| 启动检查中 | 整页 C-LOADING `center`（200ms 延迟规则适用） |
| 登录请求失败（401 / 网络） | Panel 内 MessageBar，见 §12 步骤 6 |
| 账号被停用 | 同上，显示后端映射文案 |

## 15. 不同窗口尺寸下的表现

同 T-AUTH §4。

## 16. 与其他页面的一致性要求

与 P-SETUP 使用同一 Panel 宽度、品牌行、字段样式、按钮与语言切换位置；两页截图叠加时品牌行与 Panel 左右边缘重合。

## 17. 必须保留的现有功能

1. 邮箱 + 密码登录；`autoComplete` 属性（`email` / `current-password`）。
2. 登录成功后经 `onLogin` 刷新 `me()` 状态进入应用。
3. 失败时显示后端错误文案。
4. 提交中不可重复提交。

## 18. 禁止修改的内容

- `login()` 的调用与请求体；`App.tsx` 中 `me()` → `needsSetup()` → 渲染分支的判定逻辑与 `handleLogin`。
- 会话机制（cookie）、后端任何代码。
- `LanguageProvider` 的语言存储键 `workbuddy.lang`。

## 19. 验收标准

1. T-AUTH §7 全部通过。
2. 初次打开邮箱框为空；`grep -n "example.com" web/src/pages/LoginPage.tsx` 无结果。
3. 空表单按 Enter：不发请求，出现 `auth.err.required`。
4. 错误密码：MessageBar 出现、密码清空且有焦点、邮箱保留。
5. 切到 EN：页面无中文。
6. 提交中连续按 Enter 只发出一个请求。
