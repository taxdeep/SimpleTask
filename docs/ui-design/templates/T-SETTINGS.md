# T-SETTINGS · 设置页模板

> 必读：[03-Layout-System.md](../03-Layout-System.md) §10、[components/02-inputs.md](../components/02-inputs.md)、[07-Action-System.md](../07-Action-System.md) §4、§6、§7。

## 1. 结构

```
┌ PageHeader ───────────────────────────────────────────────────────────┐
│ 账套设置                                                               │
├ MessageBar ───────────────────────────────────────────────────────────┤
├ Body（overflow-y: auto，唯一滚动区）───────────────────────────────────┤
│ ┌ Panel「基本信息」（max-width --form-max-w，左对齐）───────────────┐ │
│ │ 标签列 144        控件列                                          │ │
│ │ 公司名称 *        [__________________________]                    │ │
│ │                   （错误 / 说明行，预留 16px）                     │ │
│ │ 税号              [____________]                                  │ │
│ └──────────────────────────────────────────────────────────────────┘ │
│ ┌ Panel「财年」────────────────────────────────────────────────────┐ │
│ │ …                                                                │ │
│ └──────────────────────────────────────────────────────────────────┘ │
├ ActionBar ────────────────────────────────────────────────────────────┤
│                 有未保存的更改                       [取消] [保存]     │
├ StatusBar ────────────────────────────────────────────────────────────┤
```

## 2. 规则

| 编号 | 级别 | 规则 |
|---|---|---|
| UI-TPL-SETTINGS-001 | MUST | Body 纵向滚动；内容为若干 C-PANEL，每个 Panel 一个主题、带 `h2` 标题；Panel 宽度 `min(100%, --form-max-w)`，左对齐，间距 `--section-gap`。含表格的 Panel（如期间列表）宽度可为 100%（页面文档声明）。 |
| UI-TPL-SETTINGS-002 | MUST | 表单用 `FormGrid` + `Field layout="left"`（UI-LAYOUT-091 / 093）。字段宽度按 UI-SIZE-050～055。字段的补充说明用 C-FIELD `hint`。 |
| UI-TPL-SETTINGS-003 | MUST | **一个页面一个保存**：页面内所有可编辑字段共用 ActionBar 的 `保存`（一次提交全部改动）。若现有后端把这些字段分属不同 API（如账套资料与财年起始日是两个接口），保存时按页面文档给出的顺序依次调用**仅有改动的**那些接口；任一失败则停止、MessageBar 报错并保留未成功部分的脏状态，已成功的部分更新基线。 |
| UI-TPL-SETTINGS-004 | MUST | ActionBar：右组 `取消`（还原为基线值；非脏时 Disabled）→ `保存`（非脏时 Disabled，UI-BUTTON-022）。提示区：脏 → `ui.action.unsaved`。 |
| UI-TPL-SETTINGS-005 | MUST | **立即生效的动作**（不是字段保存，而是命令：如「关闭期间」「执行年结」「开启新财年」）不走 ActionBar：它们是所在 Panel 内或表格行内的按钮，按 07 §5 确认后立即执行。只含这类动作、没有可保存字段的设置页**不渲染 ActionBar**。 |
| UI-TPL-SETTINGS-006 | MUST | 被后端锁定而不可修改的字段（如已有凭证后的本位币）：Read-only + `hint` 说明原因（现有错误文案对应的说明）。是否锁定以后端返回 / 现有前端判断为准；前端无法预知时保持可编辑，保存被拒后按 UI-FB-002 显示现有错误文案。 |
| UI-TPL-SETTINGS-007 | MUST | 无修改权限的角色：所有字段 Read-only，不渲染 ActionBar 与命令按钮。 |

## 3. 焦点顺序

初始焦点：第一个可编辑字段。Tab 序列：各 Panel 字段自上而下 → Panel 内命令按钮 → ActionBar（取消 → 保存）。任一单行输入内 `Enter` = 保存（UI-KEY-020）；`Ctrl+S` = 保存。

## 4. 响应式

| 视口宽 | 表现 |
|---|---|
| 任意 ≥ 1024 | 表单 Panel 最大 720px，左对齐，不居中、不分两栏。含表格的 Panel 占满宽度。 |

## 5. 状态

首次加载：Body `center`。加载失败：C-ERROR。保存中：字段只读、`保存` Loading。保存成功：Toast `ui.saved`（「已保存」），基线更新。保存失败：MessageBar；字段级错误（前端校验）显示在字段下方预留行。只读角色：见 007。

## 6. 使用的组件

C-PAGE、C-PANEL、C-FIELD、C-INPUT、C-SELECT、C-COMBOBOX、C-CURRENCY、C-DATEPICKER、C-CHECKBOX、C-MONEY、C-DATAGRID、C-BADGE、C-ACTIONBAR、C-BUTTON、C-CONFIRM、C-TOAST、C-MESSAGEBAR、C-LOADING、C-ERROR。

## 7. 验收

1. 出现 / 清除字段错误时，表单高度与各字段位置不变。
2. 未改动时「保存」Disabled 并显示原因；改动后可用；保存后恢复 Disabled。
3. 脏状态下离开页面出现放弃确认。
4. ActionBar 始终可见，长表单只有 Body 滚动。
