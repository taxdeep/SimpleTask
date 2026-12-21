# 组件 · MoneyInput / ExchangeRateInput / CurrencySelector / 业务选择器

> 必读：[02-Design-Tokens.md](../02-Design-Tokens.md)、[components/02-inputs.md](02-inputs.md)（控件通用外观与 C-COMBOBOX）、[09-Accounting-Display.md](../09-Accounting-Display.md)。
> **这些组件只负责输入与显示，MUST NOT 做任何换算、取整入账、税额或本位币金额计算**（UI-CMP-011）。

## C-MONEY · MoneyInput

| 项 | 规范 |
|---|---|
| 1 ID | `C-MONEY` |
| 2 用途 | 输入金额、单价：借方、贷方、单价、收款金额、期初余额、对账单余额、工资金额等一切货币数值。 |
| 3 禁止用途 | 汇率（C-RATE）；数量 / 工时 / 天数（C-INPUT `int` 或页面文档指定的 `decimal` 模式）；百分比。 |
| 4 尺寸 | 控件通用外观；推荐宽 `md`；文字右对齐；应用 UI-FONT-002。无币种符号前缀（币种用相邻的 C-CURRENCY 或列标题表达，见 UI-ACC-010）。 |
| 5 结构 | `<input type="text" inputmode="decimal">`。 |
| 6 状态 | 标准控件状态 + Calculated（UI-STATE-003，`calculated` prop：只读且背景为计算色）。 |
| 7 鼠标 | 点击聚焦并全选。MUST NOT 响应鼠标滚轮改值。 |
| 8 键盘 | 允许键入的字符：`0-9`、`.`、`,`、`-`（仅 `allowNegative` 且在首位）。其他可见字符在输入时被拒绝。`↑` `↓` 不改值（留给表格）。调用方可通过 `onKeyDown` 追加键盘处理（见项 12）。 |
| 9 焦点 | **聚焦时**：显示无千分位的原始值（如 `1234.5`），全选。**失焦时**：做 10 的解析，合法则显示格式化值。 |
| 10 校验 | 解析（失焦 / Enter / Tab 时，以及粘贴后）：去首尾空白 → 去掉 `,`、空格、`$`、`¥`、`€`、`£` → 形如 `(123.45)` 视为 `-123.45` → 必须匹配 `^-?\d*\.?\d*$` 且至少一位数字。结果：①空串 → 值 `''`；②合法 → `onChange` 输出规范化的十进制字符串（无千分位、去掉多余前导零，小数位原样保留，不补零不截断）；③不合法 → Invalid，保留原文，文案 `ui.money.invalid`。限制：小数位数 > `maxDecimals` → Invalid，文案 `ui.money.tooManyDecimals`（含 `{n}`）—— **MUST NOT 静默四舍五入或截断**；整数位 > 13 位 → Invalid，文案 `ui.money.tooLarge`；负数且 `allowNegative=false` → Invalid，文案 `ui.money.negative`。显示（失焦态）：`fmtUnits(toUnits(value), d)`，其中 `d = clamp(实际小数位数, minDecimals, maxDecimals)`。值为 `''` 时显示空（不显示 `0.00`）。 |
| 11 Loading / Error | 无 Loading。 |
| 12 props | `value: string`；`onChange(value: string)`；`minDecimals`（默认 2）；`maxDecimals`（默认 2；单价列为 4）；`allowNegative`（默认 `false`）；`zeroAsEmpty`（默认 `false`；借 / 贷列为 `true`：提交值为 0 时把值置为 `''`）；`calculated?` `readOnly?` `disabled?` `invalid?` `placeholder?`（默认不设）；`ariaLabel?`；`inGrid?`；`onKeyDown?: (e: KeyboardEvent<HTMLInputElement>) => void`（追加键盘处理）。 |
| 13 组合 | 表单中包在 C-FIELD；表格中作为 `money` 列编辑器。与币种的搭配见 UI-ACC-010。 |
| 14 现有实现 | 现为普通 `<input>`，值原样传给后端。本组件输出的字符串格式与现有提交格式兼容（十进制字符串）。合计计算改用 `lib/money.ts` 的 `toUnits` / `sumUnits`，MUST NOT 用 `parseFloat` / `parseAmount`。 |
| 15 验收 | ①输入 `1234.5` 失焦显示 `1,234.50`，再聚焦显示 `1234.5`；②`maxDecimals=2` 输入 `1.005` → Invalid 且原文保留；③输入 `abc` 被拒绝；④粘贴 `$1,200.00` → 值 `1200.00`；⑤粘贴 `(50)` 且 `allowNegative` → `-50`；⑥空值不显示 `0.00`；⑦滚轮不改值。 |

## C-RATE · ExchangeRateInput

| 项 | 规范 |
|---|---|
| 1 ID | `C-RATE` |
| 2 用途 | 输入或显示汇率。本期唯一可编辑实例：凭证明细行的「汇率」列（P-JOURNAL）。 |
| 3 禁止用途 | 金额；税率；工资费率。 |
| 4 尺寸 | 控件通用外观；宽 `sm`；右对齐；UI-FONT-002。 |
| 5 结构 | `<input type="text" inputmode="decimal">`。表单形态下控件右侧外部显示方向说明文字（`--text-sm` `--color-text-muted`）：`1 {外币} = ? {本位币}`（见 UI-ACC-012）；表格形态不显示（由列标题 Tooltip 说明）。 |
| 6 状态 | 标准控件状态 + Calculated。行币种 = 本位币时：值固定为 `1`，Read-only。 |
| 7 鼠标 | 同 C-MONEY。 |
| 8 键盘 | 允许字符：`0-9`、`.`。调用方可通过 `onKeyDown` 追加键盘处理（见项 12）。 |
| 9 焦点 | 聚焦显示原始值并全选；失焦格式化。 |
| 10 校验 | 必须 > 0；小数位 ≤ 10（后端精度 `NUMERIC(20,10)`）；整数位 ≤ 6。违反 → Invalid，文案分别为 `ui.rate.positive`、`ui.rate.tooManyDecimals`、`ui.rate.tooLarge`。MUST NOT 截断或四舍五入用户输入。显示：最少 4 位小数、最多 10 位，去掉第 4 位之后的尾随零（`1` → `1.0000`；`1.3652` → `1.3652`；`0.00731200` → `0.007312`）；无千分位。空值提交时由页面按现有逻辑处理（P-JOURNAL 现状为按 `1` 发送，保持）。 |
| 11 Loading / Error | 无。 |
| 12 props | `value` `onChange` `foreignCurrency?` `baseCurrency?`（用于方向说明）`calculated?` `readOnly?` `disabled?` `invalid?` `inGrid?`；`onKeyDown?: (e: KeyboardEvent<HTMLInputElement>) => void`（追加键盘处理）。 |
| 13 组合 | 总是紧跟在对应的币种控件 / 币种列之后。 |
| 14 现有实现 | 现为 LineGrid 的 `amount` 类型单元格。 |
| 15 验收 | ①`1` 显示 `1.0000`；②`0` → Invalid；③11 位小数 → Invalid 不截断；④本位币行只读且为 `1.0000`。 |

## C-CURRENCY · CurrencySelector

| 项 | 规范 |
|---|---|
| 1 ID | `C-CURRENCY` |
| 2 用途 | 选择 / 输入 ISO 4217 三字母币种代码。 |
| 3 禁止用途 | 显示币种（只读显示直接用文字）。 |
| 4 尺寸 | 宽 `xs`（表格列宽 64px）；菜单宽 280px（显示代码 + 中英文名称 hint）。 |
| 5 结构 | C-COMBOBOX，`freeText=true`，`options` = `allowed`（传入时）否则 `lib/currencies.ts` 的 `currencyOptions`。 |
| 6 状态 | 同 C-COMBOBOX。 |
| 7 鼠标 | 同 C-COMBOBOX。 |
| 8 键盘 | 同 C-COMBOBOX（含 `onKeyDown` 追加键盘处理）。输入时即时规范化：`normCurrency()`（转大写、只留 A–Z、最多 3 位）—— 保持现有行为。 |
| 9 焦点 | 同 C-COMBOBOX。 |
| 10 校验 | 失焦时长度 ≠ 3 且非空 → Invalid，文案 `ui.currency.invalid`。是否限制为账套「允许币种」之内：现有界面不限制（任意三字母代码都可输入，由后端裁决），保持；见 OQ-10。 |
| 11 Loading / Error | 无。 |
| 12 props | `value` `onChange` `allowed?: string[]` `readOnly?` `disabled?` `invalid?` `inGrid?` `ariaLabel?`；`onKeyDown?: (e: KeyboardEvent<HTMLInputElement>) => void`（追加键盘处理）。 |
| 13 组合 | 金额字段与币种字段的相对位置见 UI-ACC-010。 |
| 14 现有实现 | 封装现有用法 `<Combobox freeText options={currencyOptions} onChange={x => set(normCurrency(x))}>`。`currencyOptions` 的 `hint` 当前写死中英混合文字，保持不变。 |
| 15 验收 | ①输入 `usd` 显示 `USD`；②输入 `US` 失焦 → Invalid；③可输入列表外的 `NZD`。 |

## 业务选择器（C-ACCOUNT / C-CUSTOMER / C-VENDOR / C-TAX）

四者都是 C-COMBOBOX 的薄封装，差异只在选项来源与文案。共同规则：

| 编号 | 级别 | 规则 |
|---|---|---|
| UI-SEL-001 | MUST | 选项数据由**页面**加载后通过 props 传入（保持现状：每页加载一次，所有行共用同一数组）。选择器自身 MUST NOT 发起请求。 |
| UI-SEL-002 | MUST | 值是业务主键（科目 = `AccountCode`；往来单位 = `id`；税码 = `code`），与现有提交字段一致。 |
| UI-SEL-003 | MUST | 当前值不在选项中时（选项未加载完、或被停用）原样显示该值文本，不清空、不报错（保持现有 Combobox 行为）。 |
| UI-SEL-004 | MUST NOT | 本期不提供「在选择器内新建」（Quick Add）。菜单内不出现「+ 新建」项。见 OQ-11。 |
| UI-SEL-005 | MUST | 选项为空数组且非加载中时，菜单显示一行 C-EMPTY 行内形态文案（各选择器不同，见下）。 |

| | C-ACCOUNT · AccountSelector | C-CUSTOMER · CustomerSelector | C-VENDOR · VendorSelector | C-TAX · TaxCodeSelector |
|---|---|---|---|---|
| 1 ID | `C-ACCOUNT` | `C-CUSTOMER` | `C-VENDOR` | `C-TAX` |
| 2 用途 | 选一个可过账科目 | 选客户 | 选供应商 | 选税码 |
| 3 禁止用途 | 选报表计算行（`Computed` 行已被 `accountOptions()` 过滤，保持） | 选供应商专属往来单位 | 选客户专属往来单位 | — |
| 4 尺寸 | 表单宽 `lg`；表格列默认 220px；菜单宽 max(列宽, 320px) | 表单宽 `xl`；菜单宽 max(控件宽, 320px) | 同左 | 表单宽 `lg`；表格列默认 140px；菜单宽 280px |
| 5 结构 / 选项 | `accountOptions(rows)`：label `代码 · 名称`，keywords = 科目类型。页面可先按类型过滤 `rows`（由页面文档规定）。 | `partyOptions(parties)`：label 名称（`both` 类型带标记），hint 邮箱，keywords 电话 + 税号。 | 同左，`parties` 为供应商列表 | `taxOptions(codes)`：label `代码 · 名称`，hint 辖区。带 `emptyLabel = t('doc.noTax')`。 |
| 6～9 | 同 C-COMBOBOX（含 `onKeyDown` 追加键盘处理） | 同 | 同 | 同 |
| 10 校验 | 必填性由页面决定；失焦时无匹配则恢复原值 | 现状为可空（`emptyLabel = t('party.select')`），保持 | 同左 | 可空（空 = 无税） |
| 11 Loading / Error | 透传 `loading` `error` `onRetry` | 同 | 同 | 同 |
| 12 props | `value` `onChange` `accounts: { code: string; name: string; type?: string }[]`（`BalanceRow` 与 `ChartAccount` 都满足此形状；`BalanceRow` 的 `Computed` 行仍由 `accountOptions()` 过滤）或 `options: ComboOption[]`（页面已自行构造选项时，二者传其一） `required?` `readOnly?` `disabled?` `invalid?` `inGrid?`；`onKeyDown?`（追加键盘处理，`HTMLInputElement`） | `value` `onChange` `parties: Party[]` + 同左通用项（含 `onKeyDown`） | 同左 | `value` `onChange` `codes: TaxCode[]` + 通用项（含 `onKeyDown`） |
| 13 组合 | 表格中 `arrowOpens=false`（`inGrid` 自动设置） | — | — | 同 C-ACCOUNT |
| 14 现有实现 | `lib/partyLabel.ts` 的 `accountOptions` | `partyOptions`（其中 `（客户+供应商）` 是写死的中文，改为 `t('party.bothMark')`，这是允许的 i18n 修正） | 同左 | `taxOptions` |
| 15 验收 | 输入代码或名称片段均可命中；精确代码 + Tab 直接选中 | 同名客户可由邮箱 hint 区分；电话可搜索 | 同左 | 空项「无税」排第一（未输入时） |
| 空选项文案 key | `ui.sel.noAccounts` | `ui.sel.noCustomers` | `ui.sel.noVendors` | `ui.sel.noTaxCodes` |

## C-ITEM · ItemSelector（预留）

系统当前没有商品 / 服务主数据（无数据表、无 API、无页面）。本组件**本期 MUST NOT 实现**，发票明细行继续直接选收入科目（现有流程）。待确认项见 OQ-06。预留约定：将来实现时 MUST 作为 C-COMBOBOX 的封装，选项 label 为 `编码 · 名称`，hint 为单价，选中后由页面把默认科目 / 单价 / 税码写入同一行。
