# P-AR-SETTINGS · 应收设置

**必读最小文档集合**：[AI-IMPLEMENTATION-RULES.md](../AI-IMPLEMENTATION-RULES.md) → [business-lines/BL-00-Overview.md](../business-lines/BL-00-Overview.md) §5、§5.1、§8、§9（UI-BL-050）、§11 → [business-lines/BL-01-Backend-Requirements.md](../business-lines/BL-01-Backend-Requirements.md) §2.4、§2.9、§2.11 → [templates/T-SETTINGS.md](../templates/T-SETTINGS.md) → [components/02-inputs.md](../components/02-inputs.md)（C-INPUT 多行形态、C-FIELD）→ [components/03-accounting-inputs.md](../components/03-accounting-inputs.md)（C-ACCOUNT、C-TAX）→ [templates/T-DOC.md](../templates/T-DOC.md) §10（页脚说明的使用处）→ [07-Action-System.md](../07-Action-System.md) §6

## 1. Page ID

`P-AR-SETTINGS`

## 2. 页面名称

应收设置（Receivables settings）。页面标题与 Rail 子项文案 `nav.ar.settings`（新增，P-AR-HUB §2 登记：「应收设置」/ "Receivables settings"）。

## 3. 当前源文件路径

不存在（新增）。实现：`web/src/pages/ar/SettingsPage.tsx`，与 P-AP-SETTINGS 共用 `web/src/pages/shared/LineSettings.tsx`（`line='ar'`）。路由 `/c/:companyID/ar/settings`。起始阶段 BL-2（BL-00 §11）：BL-2 之前该路由、Rail 子项、工作台的「应收设置」按钮都不存在。

## 4. 继承的页面模板

T-SETTINGS。例外：「单据编号」面板是带行内输入的表格（E-BL-100）。

## 5. 使用的公共组件

C-PAGE、C-PANEL、C-FIELD、C-INPUT（含多行形态）、C-ACCOUNT、C-TAX、C-COMBOBOX、C-DATAGRID（行内 C-INPUT，E-BL-100）、C-ACTIONBAR、C-BUTTON、C-TOAST、C-MESSAGEBAR、C-LOADING、C-ERROR、C-CONFIRM（放弃更改）。

## 6. 页面结构示意图

```
┌ PageHeader：应收设置 ─────────────────────────────────────────────────────────┐
├ MessageBar ──────────────────────────────────────────────────────────────────┤
├ Body（纵向滚动）───────────────────────────────────────────────────────────────┤
│ ┌ Panel「单据编号」（宽 100%，最大 960）──────────────────────────────────────┐ │
│ │ 单据类型        │ 前缀      │ 位数 │ 下一个号   │ 示例                       │ │
│ │ 报价单          │ [QT-    ] │ [6 ] │ [1       ] │ QT-000001                  │ │
│ │ 销售订单        │ [SO-    ] │ [6 ] │ [1       ] │ SO-000001                  │ │
│ │ 发票            │ [INV-   ] │ [6 ] │ [124     ] │ INV-000124                 │ │
│ │ 收款单          │ [RCPT-  ] │ [6 ] │ [57      ] │ RCPT-000057                │ │
│ │ 贷项通知单      │ [CN-    ] │ [6 ] │ [1       ] │ CN-000001                  │ │
│ │ 新建单据时预填「下一个号」；用户手改的单号不推进序列。                        │ │
│ └────────────────────────────────────────────────────────────────────────────┘ │
│ ┌ Panel「交易默认值」（--form-max-w）──────────────────────────────────────────┐ │
│ │ 默认账期（天）  [30 ]   客户未设置账期时，到期日 = 单据日期 + 此天数          │ │
│ │ 默认收入科目    [4000 · 销售收入          ▾]                                │ │
│ │ 默认税码        [无税                     ▾]                                │ │
│ │ 默认收款账户    [1010 · 商业银行          ▾]                                │ │
│ └────────────────────────────────────────────────────────────────────────────┘ │
│ ┌ Panel「报价」────────────────────────────────────────────────────────────────┐ │
│ │ 报价有效天数    [30 ]                                                        │ │
│ └────────────────────────────────────────────────────────────────────────────┘ │
│ ┌ Panel「打印」────────────────────────────────────────────────────────────────┐ │
│ │ 页脚说明        [______________________________________________]            │ │
│ │                 [______________________________________________]  0/500    │ │
│ └────────────────────────────────────────────────────────────────────────────┘ │
├ ActionBar：                          有未保存的更改          [取消] [保存]     ┤
├ StatusBar                                                                       ┤
```

## 7. 布局及尺寸

同 T-SETTINGS §1–§2。补充：

| 区域 | 规则 |
|---|---|
| 「单据编号」面板 | 含表格的面板（UI-TPL-SETTINGS-001 允许宽 100%），本页限定 `max-width: 960px`；表格不滚动（行数 ≤ 5）、无合计行；表格下方一行 `--text-sm` muted 说明 `arset.numbering.hint`。 |
| 其余面板 | `--form-max-w`，`Field layout="left"`，标签列 144。 |
| 面板顺序 | 单据编号 → 交易默认值 → 报价（BL-3 起渲染）→ 打印。 |

## 8. 字段定义表

「单据编号」面板的字段见 §9（表格列）。

| 字段名称 | 所属区域 | 顺序 | 控件类型 | 宽度 | 对齐 | 默认值来源 | 必填 | 可编辑 | Tab 序 | 验证规则来源 |
|---|---|---|---|---|---|---|---|---|---|---|
| `bl.set.terms` 默认账期（天） | 交易默认值 | 1 | C-INPUT（`inputMode="numeric"`，整数） | xs | 右 | `GET /ar/settings` → `default_terms_days` | 是 | 是 | 编号表之后第 1 位 | 新增 UI-PAGE-AR-SETTINGS-003：整数 0～365，否则 `bl.set.err.terms`；`hint` = `bl.set.terms.hint` |
| `arset.defaultAccount` 默认收入科目 | 交易默认值 | 2 | C-ACCOUNT（`accounts` = `listChartAccounts()` 过滤 `type ∈ {income, expense}` 且 `is_active` 且 `is_postable`；与发票明细的科目范围一致，见现有 `ArPage.tsx` `incomeAccounts`） | lg | 左 | `default_account` | 否 | 是 | 2 | 选择器保证科目存在；空 = 不设（`hint` = `arset.defaultAccount.hint`） |
| `bl.set.defaultTax` 默认税码 | 交易默认值 | 3 | C-TAX（`codes` = `listTaxCodes()`；`emptyLabel = t('doc.noTax')`） | lg | 左 | `default_tax_code`（空 = 无税） | 否 | 是 | 3 | 选择器保证税码存在 |
| `arset.defaultBank` 默认收款账户 | 交易默认值 | 4 | C-COMBOBOX（选项见 UI-PAGE-AR-SETTINGS-004） | lg | 左 | `default_bank_account` | 是 | 是 | 4 | 选项内选择；`hint` = `arset.defaultBank.hint` |
| `arset.quoteValidDays` 报价有效天数 | 报价 | 5 | C-INPUT（整数） | xs | 右 | `quote_valid_days` | 是 | 是 | 5 | 新增 UI-PAGE-AR-SETTINGS-003：整数 1～365，否则 `bl.set.err.validDays`；`hint` = `arset.quoteValidDays.hint`。BL-3 前不渲染（值原样回传） |
| `arset.statementNote` 页脚说明 | 打印 | 6 | C-INPUT 多行形态（`rows=3`，`maxLength=500`，右下计数 `{n}/500`；E-BL-101） | fill | 左 | `statement_note` | 否 | 是 | 6 | `maxLength` 截断；`hint` = `arset.statementNote.hint` |

### 8.1 页面规则

| 编号 | 级别 | 规则 |
|---|---|---|
| UI-PAGE-AR-SETTINGS-001 | MUST | 进入页面并行请求：`GET /ar/settings`（BL-01 §2.11）、`listChartAccounts`、`listTaxCodes`、`listBankAccounts`。`settings` 到达前 Body `center` Loading；其余三项失败只影响对应选择器（C-COMBOBOX 项 11）。 |
| UI-PAGE-AR-SETTINGS-002 | MUST | 一次保存：`PUT /ar/settings`，请求体 = 完整设置对象（基线对象 + 本页改动）。**当前阶段未渲染的字段**（如 BL-2 时的报价、销售订单编号行与报价有效天数）原样回传基线值，MUST NOT 省略或置空。 |
| UI-PAGE-AR-SETTINGS-003 | MUST | 前端校验（点击保存或 `Ctrl+S` 时执行，错误显示在字段下方预留行 / 表格单元格错误）：前缀 0～10 字符且只含 `A-Z a-z 0-9 - _ / .`（`bl.set.err.prefix`）；位数整数 1～10（`bl.set.err.digits`）；下一个号整数 1～999,999,999（`bl.set.err.next`）；账期 0～365；报价有效天数 1～365。任一失败 → 不发请求，按 UI-KEY-031 定位第一个错误。 |
| UI-PAGE-AR-SETTINGS-004 | MUST | 「默认收款账户」选项：第 1 项固定为科目 `1000`（后端现有的 `DefaultCashAccount`，BL-01 §2.9 缺省值），其后为 `listBankAccounts()` 中 `is_active` 的账户，按 `gl_code` 升序。label = `{gl_code} · {科目名称}`（科目名称从 `listChartAccounts()` 按代码查；查不到时用银行账户 `name`）；hint = 银行账户 `account_number` 后 4 位（如有）。当前值不在选项中（账户已停用）时，该值作为首项显示，label 后加 `（{search.inactive}）`。 |
| UI-PAGE-AR-SETTINGS-005 | MUST | 「示例」列 = 前缀 + 下一个号左补零到「位数」（下一个号位数多于「位数」时不截断）；随输入实时更新；前缀或位数非法时显示 `—`。这只是字符串格式化，不涉及业务计算。 |
| UI-PAGE-AR-SETTINGS-006 | MUST | 两个以上单据类型使用相同前缀时，相关前缀单元格显示 warning 样式 + Tooltip `bl.set.warn.dupPrefix`，**不阻止保存**（OQ-BL-103）。 |
| UI-PAGE-AR-SETTINGS-007 | MUST | 保存成功：Toast `ui.saved`；用响应体更新基线（「下一个号」可能已被他人推进，以响应为准）。保存失败：MessageBar `error`（`lib/api.ts` 映射后的文案）；改动保留。 |
| UI-PAGE-AR-SETTINGS-008 | MUST | 权限：前端不按角色禁用（OQ-15 已决）；`PUT` 返回 403 → MessageBar `error` `ui.error.forbidden`。这与 UI-TPL-SETTINGS-007 的差异登记为 E-BL-102。 |

### 8.2 新增文案

| key | 中文 | English |
|---|---|---|
| `arset.panel.numbering` | 单据编号 | Document numbering |
| `arset.panel.defaults` | 交易默认值 | Transaction defaults |
| `arset.panel.quote` | 报价 | Quotes |
| `arset.panel.print` | 打印 | Printing |
| `arset.numbering.hint` | 新建单据时自动预填「下一个号」；手动修改的单号不推进序列。 | New documents are pre-filled with the next number; numbers you type yourself do not advance the sequence. |
| `arset.defaultAccount` | 默认收入科目 | Default income account |
| `arset.defaultAccount.hint` | 客户未设置默认科目时，新单据第一行使用此科目 | Used on the first line of new documents when the customer has no default account |
| `arset.defaultBank` | 默认收款账户 | Default deposit account |
| `arset.defaultBank.hint` | 新建收款单时预选的存入账户 | Pre-selected deposit account for new receipts |
| `arset.quoteValidDays` | 报价有效天数 | Quote valid for (days) |
| `arset.quoteValidDays.hint` | 新报价的「有效期至」= 报价日期 + 此天数 | A new quote's "valid until" date = quote date + this many days |
| `arset.statementNote` | 页脚说明 | Footer note |
| `arset.statementNote.hint` | 打印在报价单、销售订单、发票、贷项通知单和对账单底部 | Printed at the bottom of quotes, sales orders, invoices, credit notes and statements |
| `bl.set.col.type` | 单据类型 | Document type |
| `bl.set.col.prefix` | 前缀 | Prefix |
| `bl.set.col.digits` | 位数 | Digits |
| `bl.set.col.next` | 下一个号 | Next number |
| `bl.set.col.example` | 示例 | Example |
| `bl.set.terms` | 默认账期（天） | Default payment terms (days) |
| `bl.set.terms.hint` | 往来单位未设置账期时，到期日 = 单据日期 + 此天数 | When the contact has no terms, due date = document date + this many days |
| `bl.set.defaultTax` | 默认税码 | Default tax code |
| `bl.set.err.prefix` | 前缀最多 10 个字符，只能包含字母、数字和 - _ / . | Prefix: up to 10 letters, digits or - _ / . |
| `bl.set.err.digits` | 位数应为 1～10 的整数 | Digits must be a whole number from 1 to 10 |
| `bl.set.err.next` | 下一个号应为 1～999,999,999 的整数 | Next number must be a whole number from 1 to 999,999,999 |
| `bl.set.err.terms` | 账期应为 0～365 的整数 | Terms must be a whole number from 0 to 365 |
| `bl.set.err.validDays` | 有效天数应为 1～365 的整数 | Days must be a whole number from 1 to 365 |
| `bl.set.warn.dupPrefix` | 与其他单据类型的前缀相同，单号可能不易区分 | Same prefix as another document type; numbers may be hard to tell apart |

复用：`nav.ar.settings`、`doc.type.quote/so/invoice/receipt/credit`（BL-00 §5）、`doc.noTax`、`search.inactive`、`common.save`、`common.cancel`、`ui.saved`、`ui.action.unsaved`、`ui.action.noChanges`、`ui.error.forbidden`、`ui.confirm.discard.*`。

## 9. 表格列定义表

「单据编号」表（C-DATAGRID，`rowKey = type`，行内控件，E-BL-100）。行 = BL-00 §5 中 AR 的单据类型，按 `quote`、`so`、`invoice`、`receipt`、`credit` 顺序；`quote`、`so` 两行在阶段 BL-3 起渲染。行数据 = `settings.numbering[]` 中 `type` 相同的项；后端缺少某类型的项时该行用 BL-00 §5 的默认前缀、位数 6、下一个号 1 显示，保存时作为新项提交。

| 列名称 | 顺序 | 默认宽 | 最小宽 | 最大宽 | 自适应 | 数据类型 | 编辑方式 | 对齐 | 数字格式 | 冻结 | 可见性 |
|---|---|---|---|---|---|---|---|---|---|---|---|
| `bl.set.col.type` 单据类型 | 1 | 200 | 200 | 200 | 固定 | `text`（`doc.type.<type>`） | 只读 | 左 | — | — | 始终 |
| `bl.set.col.prefix` 前缀 | 2 | 128 | 128 | 128 | 固定 | `code` | C-INPUT（`maxLength=10`，`mono`） | 左 | — | — | 始终 |
| `bl.set.col.digits` 位数 | 3 | 80 | 80 | 80 | 固定 | `number` | C-INPUT（整数） | 右 | 整数，无千分位 | — | 始终 |
| `bl.set.col.next` 下一个号 | 4 | 128 | 128 | 128 | 固定 | `number` | C-INPUT（整数） | 右 | 整数，无千分位（编号不是金额） | — | 始终 |
| `bl.set.col.example` 示例 | 5 | flex | 160 | — | flex | `code` | 计算（UI-PAGE-AR-SETTINGS-005） | 左 | — | — | 始终 |

表格内键盘：`Tab` / `Shift+Tab` 在行内输入框间顺序移动（前缀 → 位数 → 下一个号 → 下一行前缀）；`↑` `↓` 在同列输入框间移动；`Enter` = 保存（UI-KEY-020，同 T-SETTINGS §3）。

## 10. 按钮定义表

| 按钮 | 位置 | 变体 | 文案 key | 快捷键 | 可用条件 | 确认 | 操作后 |
|---|---|---|---|---|---|---|---|
| 保存 | ActionBar 右组最右 | primary | `common.save` | `Ctrl+S`；单行输入内 `Enter` | 脏且非提交中；否则 Disabled（原因 `ui.action.noChanges` / `ui.action.busy`） | 无 | UI-PAGE-AR-SETTINGS-002/007 |
| 取消 | ActionBar 右组 | secondary | `common.cancel` | — | 脏且非提交中 | 无（还原到基线，不弹确认；同 UI-TPL-SETTINGS-004） | 全部字段还原为基线值 |

本页没有命令型按钮（UI-TPL-SETTINGS-005 不适用）。

## 11. Tab 顺序及默认焦点

默认焦点：编号表第一可见行的「前缀」。顺序：编号表（逐行：前缀 → 位数 → 下一个号）→ 默认账期 → 默认收入科目 → 默认税码 → 默认收款账户 → 报价有效天数（BL-3 起）→ 页脚说明 → 取消 → 保存。页脚说明为多行：其中 `Enter` 换行、`Ctrl+Enter` / `Ctrl+S` 保存（DD-050）。

## 12. 用户操作流程

1. 进入：UI-PAGE-AR-SETTINGS-001 的四个请求；`settings` 就绪后渲染表单并记为基线。
2. 修改编号：输入前缀 / 位数 / 下一个号，「示例」实时更新；重复前缀出现 warning。
3. 修改默认值：选择科目、税码、收款账户；输入账期、有效天数、页脚说明。
4. 保存（`Ctrl+S`）：前端校验（UI-PAGE-AR-SETTINGS-003）→ `PUT /ar/settings` → 成功 Toast、更新基线；失败 MessageBar。
5. 离开页面时若脏 → UI-BUTTON-051 放弃确认。
6. 保存后的影响（由其他页面实现，此处仅说明）：新建单据的单号预填（UI-BL-030）、到期日计算（UI-BL-050）、新行科目 / 税码默认值、收款单「存入账户」默认值、报价「有效期至」、打印页脚。已存在的单据不受影响。

## 13. 不同业务状态下的页面表现

| 状态 | 表现 |
|---|---|
| 阶段 BL-2 | 编号表 3 行（发票、收款单、贷项通知单）；无「报价」面板 |
| 阶段 BL-3 起 | 编号表 5 行；「报价」面板渲染 |
| 未改动 | 保存、取消 Disabled |
| 脏 | ActionBar 提示 `ui.action.unsaved` |
| 保存中 | 字段只读，保存 Loading |
| 有重复前缀 | 相关单元格 warning + Tooltip，可保存 |

## 14. 加载、空数据及异常状态

同 T-SETTINGS §5。补充：

| 情形 | 表现 |
|---|---|
| `GET /ar/settings` 失败 | Body C-ERROR + 重试 |
| `GET /ar/settings` 返回 404（后端尚未初始化该账套的设置） | 按 OQ-BL-105 的初始值显示表单并标记为脏（ActionBar 提示 `ui.action.unsaved`），用户保存后创建 |
| 科目 / 税码 / 银行账户加载失败 | 对应选择器菜单内错误行 + 重试；其余字段可编辑 |
| 没有银行账户 | 「默认收款账户」只有 `1000` 一项 |
| 403（保存） | MessageBar `ui.error.forbidden` |

## 15. 不同窗口尺寸下的表现

同 T-SETTINGS §4。编号表最小总宽 = 200 + 128 + 80 + 128 + 160 = 696px，1024 宽（Body 可用约 952px）下不滚动。

## 16. 与其他页面的一致性要求

- 与 P-AP-SETTINGS 同一实现组件、同一布局；差异见 P-AP-SETTINGS §2。
- 与 P-PROFILE 同为 T-SETTINGS：ActionBar、脏检查、Toast 行为相同。
- 多行输入的键盘行为与 P-PROFILE「公司地址」相同（DD-050）。

## 17. 必须保留的现有功能

不适用（新增页面）。注意：现有收款固定记入 `1000`；本页「默认收款账户」的初始值 MUST 为 `1000`（OQ-BL-105），保证上线前后收款的记账科目不变。

## 18. 禁止修改的内容

- `lib/api.ts` 现有函数；新增 `getArSettings` / `putArSettings` 两个函数。
- 现有 i18n key 的译文。
- 发票 / 收款现有请求体（默认值只影响界面预填，不改变已有字段的含义）。

## 19. 验收标准

1. 修改发票前缀为 `F-`、位数 4、下一个号 9 → 示例显示 `F-0009`；保存后进入 `/ar/invoices/new`，单号预填 `F-0009`。
2. 位数输入 `0` → 点保存：位数单元格出现错误、焦点到该单元格、无网络请求。
3. 发票与贷项通知单前缀都设为 `INV-` → 两个单元格 warning，仍可保存。
4. 阶段 BL-2 保存后检查请求体：`numbering` 中 `quote`、`so` 两项与加载时完全相同，`quote_valid_days` 与加载时相同。
5. 默认收款账户下拉第一项为 `1000`；停用一个已被选为默认的银行账户后重新进入，该值仍显示并带「已停用」。
6. 页脚说明输入多行文字，`Enter` 换行、`Ctrl+S` 保存；打开任一发票的打印路由，页脚显示该文字（保留换行）。
7. 改动后点 Rail 其他项 → 放弃确认；取消则留在本页且改动仍在。
8. 切换 EN 无中文残留；1024×600 下 ActionBar 始终可见、只有 Body 滚动。

## 附：本页提出的待确认 / 决策 / 例外

| 编号 | 类型 | 内容 |
|---|---|---|
| OQ-BL-103 | 待确认 | 同一业务线内不同单据类型能否使用相同前缀？（唯一约束按单据表分别生效，技术上不冲突。）本期处理：允许，前端只提示 warning（UI-PAGE-AR-SETTINGS-006）。 |
| OQ-BL-104 | 待确认 | 「下一个号」能否改小到已用号以下？本期处理：前端不拦截，由后端裁决；后端拒绝时 MessageBar 显示其错误文案。 |
| OQ-BL-105 | 待确认 | 新账套（或后端首次上线时已有账套）的设置初始值。本期处理（要求后端按此初始化）：编号前缀按 BL-00 §5、位数 6、下一个号 1（若该类型已有形如「前缀+数字」的单号，则取最大数字 + 1）；默认账期 30（与现有「到期日 = 日期 + 1 个月」最接近的整数天数）；默认收入科目 `4000`（现有 `ArPage` 默认）；默认税码空；默认收款账户 `1000`（现有 `DefaultCashAccount`）；报价有效天数 30；页脚说明空。 |
| DD-BL-104 | 决策 | 「下一个号」示例由前端按「前缀 + 左补零」实时显示，正式编号仍以后端 `next-number` 为准。理由：帮助用户在保存前看到结果；格式规则与 BL-01 §2.4 一致。 |
| E-BL-100 | 例外 | 上层：UI-TPL-SETTINGS-002（设置页用 `FormGrid` + `Field`）、C-DATAGRID 只读。本页「单据编号」用 C-DATAGRID + 行内 C-INPUT。理由：5 种单据 × 3 个字段，表格比 15 个独立字段更易比较、录入。P-AP-SETTINGS 同。 |
| E-BL-101 | 例外 | 上层：DD-050 / components/02 C-INPUT 多行形态只列出往来单位备注与公司地址两处。本页「页脚说明」使用多行形态（rows=3）。理由：页脚说明是多行自由文本，打印时保留换行。需在 DD-050 的允许清单中追加此字段。 |
| E-BL-102 | 例外 | 上层：UI-TPL-SETTINGS-007（无权限角色只读）。本页不按角色只读，保存被拒时显示 403。理由：OQ-15 已决（前端不按角色隐藏），且后端未提供「当前用户能否修改设置」的查询。P-AP-SETTINGS 同。 |
