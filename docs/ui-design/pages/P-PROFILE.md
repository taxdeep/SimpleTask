# P-PROFILE · 账套设置

**必读最小文档集合**：[AI-IMPLEMENTATION-RULES.md](../AI-IMPLEMENTATION-RULES.md) → [02-Design-Tokens.md](../02-Design-Tokens.md) → [templates/T-SETTINGS.md](../templates/T-SETTINGS.md) → [03-Layout-System.md](../03-Layout-System.md) §10 → [components/02-inputs.md](../components/02-inputs.md) → [07-Action-System.md](../07-Action-System.md) §4、§6、§7 → [pages/README.md](README.md) §4（UI-PAGE-005）→ 本文件。

## 1. Page ID

`P-PROFILE`

## 2. 页面名称

账套设置（Company Settings）。导航项 `nav.profile`；页面标题 `profile.title`；PageHeader 说明文字 `profile.subtitle` + ` · ` + 账套 ID 前 8 位（现有 `company.ID.slice(0, 8)`）。

## 3. 当前源文件路径

`web/src/pages/ProfilePage.tsx`（状态 `name` `address` `taxID` `fiscalMonth` `fiscalDay` `baseCurrency` `allowed` `extraCurrency` `canEdit`；函数 `handleSave` `toggleCurrency` `addTypedCurrency` `splitFiscalStart` `fiscalStartValue` `daysInMonth`；常量 `BASE_CURRENCIES` `MONTH_NAMES_ZH/EN` `FISCAL_SEED_YEAR`）。路由 `/c/:companyID/profile`。API：`updateCompanyProfile(companyID, CompanyProfileInput)`；账套数据现由 `myCompanies()` 取得，改为 `useCompany()`（UI-PAGE-005）。

## 4. 继承的页面模板

T-SETTINGS（有 ActionBar：一个保存）。

## 5. 使用的公共组件

C-PAGE、C-PANEL、C-FIELD、C-INPUT（含多行形态，DD-050）、C-SELECT、C-CHECKBOX、C-ACTIONBAR、C-BUTTON、C-TOAST、C-MESSAGEBAR、C-LOADING、C-ERROR、C-TOOLTIP。

## 6. 页面结构示意图

```
┌ PageHeader：账套设置   管理公司资料、财年与币种 · 3f2a9c1e ────────────────┐
├ MessageBar（只读角色：info「只有管理员或所有者可修改账套设置」，不可关闭）──┤
│ Body（纵向滚动）                                                           │
│ ┌ Panel「公司资料」(max 720) ───────────────────────────────────────────┐ │
│ │ 公司名称 *     [Acme Technology Ltd.            ]                      │ │
│ │ 税号           [123456789 RT0001   ]                                   │ │
│ │ 公司地址       [街道、城市、省/州、邮编、国家   ]                      │ │
│ │                [                                ]（3 行）              │ │
│ └────────────────────────────────────────────────────────────────────────┘ │
│ ┌ Panel「财年与期间」───────────────────────────────────────────────────┐ │
│ │ 财年起始月     [1 月 ▾]                                                │ │
│ │ 财年起始日     [1 ▾]                                                   │ │
│ │                选择财年开始的月份和日期…；记账后不可修改               │ │
│ └────────────────────────────────────────────────────────────────────────┘ │
│ ┌ Panel「币种设置」─────────────────────────────────────────────────────┐ │
│ │ 本位币 *       [CAD ▾]                                                 │ │
│ │                账务的本位币，所有报表以此币种汇总；记账后不可修改      │ │
│ │ 允许的外币     ☑ USD  ☐ EUR  ☐ GBP  ☑ CNY                              │ │
│ │                ☐ HKD  ☐ JPY  ☐ AUD  ☐ MXN                              │ │
│ │                ☐ CHF  ☐ SGD                                            │ │
│ │                勾选允许用于交易的外币（本位币始终可用，无需勾选）      │ │
│ └────────────────────────────────────────────────────────────────────────┘ │
├ ActionBar：        有未保存的更改                       [取消] [保存]      ┤
├ StatusBar：                                             CAD · FY2026 · v   ┤
```

## 7. 布局及尺寸

同 T-SETTINGS §1–§2。三个 C-PANEL，标题依次 `profile.general`、`profile.fiscal`、`profile.currency`。「允许的外币」控件列内为 4 列网格的 C-CHECKBOX（每格宽 72px，行间距 `--space-1`，列间距 `--space-3`）。现有源码中的全部内联样式（`style={{ marginBottom: 14 }}`、textarea 的整段 `style`、`minWidth` / `width`、flex 容器样式）删除。

## 8. 字段定义表

| 字段名称 | 所属区域 | 顺序 | 控件类型 | 宽度 | 对齐 | 默认值来源 | 必填 | 可编辑 | Tab 序 | 验证规则来源 |
|---|---|---|---|---|---|---|---|---|---|---|
| `profile.name` 公司名称 | 公司资料 | 1 | C-INPUT（`maxLength=120`，placeholder `profile.namePh`） | fill | 左 | `c.Name ?? ''` | 是 | `canEdit` | 1 | 现有 `handleSave`：`!name.trim()` → `profile.nameRequired`（显示在字段下） |
| `profile.taxId` 税号 | 公司资料 | 2 | C-INPUT（`maxLength=40`，placeholder `profile.taxIdPh`） | xl | 左 | `c.TaxID ?? ''` | 否 | `canEdit` | 2 | 无 |
| `profile.address` 公司地址 | 公司资料 | 3 | C-INPUT 多行形态（`rows=3`，`maxLength=300`，placeholder `profile.addressPh`；现有 `<textarea rows={3}>`） | fill | 左 | `c.Address ?? ''` | 否 | `canEdit` | 3 | 无 |
| `profile.fiscalStartMonth`（新 key；现有 `profile.fiscalStart` 的中文译文「年结日 · 月份」与字段实际含义「财年起始月」不符，现有 key 及译文不修改、本页不再引用，见 OQ-46） 财年起始月 | 财年与期间 | 4 | C-SELECT，12 个选项，值 `'1'…'12'`，label 取现有 `MONTH_NAMES_ZH` / `MONTH_NAMES_EN`（改为 i18n key `month.1`…`month.12`） | sm | 左 | `splitFiscalStart(c.FiscalYearStart)[0]`（缺省 `'1'`） | 是 | `canEdit` | 4 | 现有联动：改月份后若 `fiscalDay > daysInMonth(m)` 则把日置为该月最大日 |
| `profile.fiscalStartDay`（新 key；现有 `profile.fiscalDay`「日期」的 key 及译文不修改、本页不再引用） 财年起始日 | 财年与期间 | 5 | C-SELECT，选项 `1…daysInMonth(fiscalMonth)`（最多 31 项，DD-052：超过 12 项仍用 C-SELECT 的登记例外）；`hint` = `profile.fiscalHint` | xs | 左 | `splitFiscalStart(c.FiscalYearStart)[1]`（缺省 `'1'`） | 是 | `canEdit` | 5 | 选项本身即约束 |
| `profile.baseCurrency` 本位币 | 币种设置 | 6 | C-SELECT，选项 = 现有 `baseOptions`（`BASE_CURRENCIES`；当前值不在其中时置于首位），label = 代码；`hint` = `profile.baseCurrencyHint` | sm | 左 | `c.BaseCurrency ?? 'CAD'` | 是 | `canEdit` | 6 | 后端裁决：已记账后修改返回 `company.base_currency_locked`（`lib/api.ts` 已有映射文案）→ MessageBar |
| `profile.allowed` 允许的外币 | 币种设置 | 7 | 一组 C-CHECKBOX（DD-056）：选项集合 = `(BASE_CURRENCIES ∪ allowed)` 去掉当前 `baseCurrency`，按 `BASE_CURRENCIES` 顺序，其后是列表外的已有代码；label = 代码；`hint` = `profile.allowedHint`；一个都未勾选时 `hint` 前加 `profile.noneAllowed` | fill | 左 | `c.AllowedCurrencies ?? []` | 否 | `canEdit` | 7…（每个复选框一个 Tab 位） | 无 |

| 编号 | 级别 | 规则 |
|---|---|---|
| UI-PAGE-PROFILE-001 | MUST | 「允许的外币」用复选框组取代现有的「已选标签（带 ×）+ 下拉 + `+` 按钮」。功能等价：现有下拉的可选项也只来自 `BASE_CURRENCIES`（`addable`）。状态仍是数组 `allowed: string[]`；勾选 = 追加到末尾，取消 = 移除（与现有 `toggleCurrency` 相同）。 |
| UI-PAGE-PROFILE-002 | MUST | `allowed` 中若包含当前本位币代码（现有代码不会过滤它），该代码不显示复选框，但**原样保留在提交的数组中**（不改变现有提交内容）。见 OQ-42。 |
| UI-PAGE-PROFILE-003 | MUST | `canEdit` 判定沿用现有：`Role`（转小写）∈ {`owner`, `admin`, `sysadmin`, `''`}。`canEdit === false`：所有字段 Read-only（现有为 Disabled，按 UI-CMP-005 改为 Read-only）、不渲染 ActionBar、MessageBar 显示 `profile.forbidden`（`info`，不可关闭）。 |
| UI-PAGE-PROFILE-004 | MUST | 保存成功后用返回的 `Company` 更新 `useCompany()` 上下文（上下文需提供 `setCompany`），使 TopBar 的账套名称、StatusBar 的本位币、各页默认币种立即一致。 |
| UI-PAGE-PROFILE-005 | MUST | 财年起始日与本位币「记账后不可修改」：前端无从得知是否已记账，字段保持可编辑；保存被后端拒绝时按 UI-FB-002 显示现有映射文案（UI-TPL-SETTINGS-006）。 |

新增文案：

| key | 中文 | English |
|---|---|---|
| `profile.fiscalStartMonth` | 财年起始月 | Fiscal year start month |
| `profile.fiscalStartDay` | 财年起始日 | Fiscal year start day |
| `month.1` … `month.12` | 1 月 … 12 月 | Jan … Dec（沿用现有 `MONTH_NAMES_*` 数组内容） |
| `ui.saved` | 已保存 | Saved |
| `ui.action.unsaved` | 有未保存的更改 | Unsaved changes |
| `ui.action.noChanges` | 没有需要保存的更改 | No changes to save |

复用现有：`profile.saved`（Toast 文案，优先于 `ui.saved`）、`profile.nameRequired`、`profile.loadFail`、`profile.forbidden`。弃用：`profile.save`（改用 `action.save`，UI-BUTTON-006）、`profile.saving`（Loading 不改文案，UI-CMP-006）。

## 9. 表格列定义表

不适用：本页没有表格。

## 10. 按钮定义表

| 按钮 | 位置 | 变体 | 文案 key | 快捷键 | 可用条件 | 确认 | 操作后 |
|---|---|---|---|---|---|---|---|
| 保存 | ActionBar 右组最右 | primary | `action.save` | `Ctrl+S` / `Ctrl+Enter` / 单行输入内 `Enter` | 脏且非提交中（UI-BUTTON-022）；`canEdit` 为假时不渲染 | 无 | 见 §12 步骤 3；UI-BUTTON-064 |
| 取消 | ActionBar 右组 | secondary | `action.cancel` | — | 脏且非提交中 | 无（即还原） | 全部字段还原为基线值 |

本页没有其他按钮（现有的币种「×」「+」按钮由复选框取代）。

## 11. Tab 顺序及默认焦点

默认焦点：公司名称（只读角色：不设焦点）。顺序：公司名称 → 税号 → 公司地址 → 财年起始月 → 财年起始日 → 本位币 → 各外币复选框（行主序）→ 取消 → 保存。公司地址（多行）内 `Enter` 换行；`Ctrl+Enter` 保存。

## 12. 用户操作流程

1. 进入：从 `useCompany()` 取当前账套；尚未就绪时 Body `center`；取不到（账套不在列表中）→ C-ERROR，文案 `profile.loadFail`。字段按 §8「默认值来源」初始化，并记为基线。
2. 修改任意字段 → ActionBar 显示 `ui.action.unsaved`。改变本位币时，复选框组立即按 UI-PAGE-PROFILE-001 重新计算（新本位币的复选框消失，旧本位币的复选框出现）。
3. 保存：校验公司名称 → `updateCompanyProfile(companyID, input)`，`input` 与现有 `handleSave` 完全一致：`{ name: name.trim(), address: address.trim(), tax_id: taxID.trim(), base_currency: baseCurrency, fiscal_year_start: fiscalStartValue(fiscalMonth, fiscalDay), allowed_currencies: allowed }`（`fiscal_year_start` 的年份固定为种子年 2000）。**一次请求提交全部字段**（现有即如此，UI-TPL-SETTINGS-003 的多接口分支不适用）。
4. 成功：用返回值重置全部字段与基线（现有逻辑）、更新上下文（UI-PAGE-PROFILE-004）、Toast `profile.saved`。
5. 失败：MessageBar。沿用现有映射：`/role|admin|owner|权限/i.test(msg)` → `profile.forbidden`，否则 `msg`。内容保留。

## 13. 不同业务状态下的页面表现

| 状态 | 表现 |
|---|---|
| 可编辑角色 | 全部可编辑，有 ActionBar |
| 只读角色（accountant / viewer 等） | UI-PAGE-PROFILE-003 |
| 已有凭证的账套 | 界面无差别；修改本位币 / 财年起始被后端拒绝后显示错误（UI-PAGE-PROFILE-005） |

## 14. 加载、空数据及异常状态

| 情形 | 表现 |
|---|---|
| 账套数据未就绪 | Body C-LOADING `center` |
| 账套取不到 / 加载失败 | C-ERROR（`profile.loadFail`）+ 重试 |
| 保存中 | 字段只读；`保存` Loading；`取消` Disabled |
| 保存失败 | MessageBar（见 §12 步骤 5） |
| 没有任何允许的外币 | 复选框全未勾选；hint 显示 `profile.noneAllowed` |

## 15. 不同窗口尺寸下的表现

同 T-SETTINGS §4：三个 Panel 最大宽 720px、左对齐；任意支持宽度下布局不变。高 < 720 时 Body 滚动，ActionBar 固定。

## 16. 与其他页面的一致性要求

- 表单排版与 P-PAYROLL-SETTINGS 相同（T-SETTINGS，左置标签）。
- 本位币是全系统默认币种与 StatusBar 币种的来源（UI-ACC-014）；保存后各处立即一致。
- 币种代码的规范化沿用 `normCurrency`。

## 17. 必须保留的现有功能

1. 查看并修改：公司名称（必填）、税号、公司地址（多行）。
2. 财年起始月 / 日（只有月日生效，年份为固定种子年）；改月份时日自动收敛到该月最大日。
3. 本位币（精选列表 + 当前值）。
4. 允许的外币：增、删（来源为精选列表）。
5. 一次保存全部字段；保存后以返回值刷新。
6. 只读角色可查看不可修改，并有提示；后端权限错误映射为 `profile.forbidden`。
7. 页头显示账套 ID 前 8 位。

## 18. 禁止修改的内容

- `updateCompanyProfile` 的调用方式与 `CompanyProfileInput` 六个字段的构造（含 `trim()`、`fiscalStartValue` 与种子年）。
- `splitFiscalStart` / `fiscalStartValue` / `daysInMonth` 的逻辑；`canEdit` 的判定；错误文案的正则映射。
- `lib/currencies.ts`（`currencyOptions`、`normCurrency`）。
- 路由 `/c/:companyID/profile`。
- 不得新增：Logo 上传、多地址、税种设置、界面语言字段（语言切换在 TopBar，现有）、汇率设置。
- 后端任何代码。

## 19. 验收标准

1. T-SETTINGS §7 全部通过。
2. 相同输入下 `updateCompanyProfile` 的请求体与改造前逐字段相同（含 `allowed_currencies` 的顺序：原有顺序 + 新勾选的追加在末尾）。
3. 把月份从 3 月改为 2 月且原日为 31 → 日自动变为 29。
4. 本位币改为 `USD` 时：USD 复选框消失，CAD 复选框出现；提交数组不被隐式增删。
5. 只读角色：字段只读可复制，无 ActionBar，有 info 提示。
6. 保存成功后 TopBar 账套名与 StatusBar 本位币立即更新，无需刷新页面。
7. 文件内无内联 `style`；切 EN 后月份与全部文字为英文。
