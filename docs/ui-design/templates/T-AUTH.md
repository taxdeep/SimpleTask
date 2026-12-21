# T-AUTH · 登录 / 初始化页模板

> 必读：[02-Design-Tokens.md](../02-Design-Tokens.md)、[components/02-inputs.md](../components/02-inputs.md)、[components/01-buttons.md](../components/01-buttons.md)。
> 这是唯一不使用 Application Shell、且内容居中的模板。

## 1. 结构

```
（整个视口，背景 --color-bg）

                 ┌ Panel（宽 360px，水平居中，顶部距视口 max(48px, 18vh)）┐
                 │ [C] Citus                                             │
                 │ 登录                                    （h1，--text-lg）│
                 │                                                       │
                 │ 邮箱                                                  │
                 │ [___________________________________]                 │
                 │ 密码                                                  │
                 │ [___________________________________]                 │
                 │ （MessageBar：登录失败时）                             │
                 │ [               登录                ]                 │
                 └───────────────────────────────────────────────────────┘
                              中 / EN                v0.04
```

## 2. 规则

| 编号 | 级别 | 规则 |
|---|---|---|
| UI-TPL-AUTH-001 | MUST | 单个 C-PANEL，宽 360px，内边距 `--space-6`；无阴影。品牌行同 UI-LAYOUT-015（深色文字版：方块 + `Citus`，文字用 `--color-text`、`--text-xl`）。 |
| UI-TPL-AUTH-002 | MUST | 字段用 `Field layout="top"`，宽度 100%，间距 `--field-gap-y`（此处固定取 12px）；控件高度固定取 Comfortable 值 32px（本模板不随密度变化）。 |
| UI-TPL-AUTH-003 | MUST | 主按钮 `primary`，宽度 100%，高 32px，位于最后一个字段之下 `--space-4`。任一字段 `Enter` = 提交。 |
| UI-TPL-AUTH-004 | MUST | 错误：Panel 内、主按钮上方的 C-MESSAGEBAR（`error`，不可关闭，再次提交时清除）。预留其高度会造成空白，因此这里允许出现时把按钮下推（UI-LAYOUT-053 同类例外）。 |
| UI-TPL-AUTH-005 | MUST | Panel 下方 `--space-3` 处一行：左为 C-SEGMENTED 语言切换（中 / EN，写入现有 `localStorage['workbuddy.lang']`），右为版本号（`--text-sm` `--color-text-muted`）。 |
| UI-TPL-AUTH-006 | MUST | 所有文案走 i18n（现有 LoginPage / SetupPage 的中文硬编码全部改为 key）。 |
| UI-TPL-AUTH-007 | MUST NOT | 不出现插画、背景图、营销文案、第三方登录、「记住我」、「忘记密码」（系统无此功能）。 |

## 3. 焦点顺序

初始焦点：第一个字段。序列：字段 → 主按钮 → 语言切换。

## 4. 响应式

任意视口下保持 360px 宽并水平居中；视口高 < 600 时顶部距离取 24px。

## 5. 状态

就绪 / 提交中（字段只读，按钮 Loading）/ 失败（MessageBar，密码字段清空并获得焦点，其余字段保留）/ 应用启动检查中（`App.tsx` 的 `loading`：整页 C-LOADING `center`）。

## 6. 使用的组件

C-PANEL、C-FIELD、C-INPUT、C-BUTTON、C-MESSAGEBAR、C-SEGMENTED、C-LOADING。

## 7. 验收

1. 纯键盘：输入邮箱 → Tab → 密码 → Enter 登录。
2. 切换语言后所有文字变化，无残留中文 / 英文。
3. 登录失败后焦点在密码框且密码已清空。
