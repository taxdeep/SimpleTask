# P-AP-SETTINGS · 应付设置

**必读最小文档集合**：[AI-IMPLEMENTATION-RULES.md](../AI-IMPLEMENTATION-RULES.md) → [business-lines/BL-00-Overview.md](../business-lines/BL-00-Overview.md) §5、§5.1、§8、§9、§11 → [business-lines/BL-01-Backend-Requirements.md](../business-lines/BL-01-Backend-Requirements.md) §2.4、§2.9、§2.11 → [templates/T-SETTINGS.md](../templates/T-SETTINGS.md) → [pages/P-AR-SETTINGS.md](P-AR-SETTINGS.md)（镜像页，本页引用其规则）→ [components/03-accounting-inputs.md](../components/03-accounting-inputs.md)

## 1. Page ID

`P-AP-SETTINGS`

## 2. 页面名称

应付设置（Payables settings）。页面标题与 Rail 子项文案 `nav.ap.settings`（P-AP-HUB §2 登记）。

与 P-AR-SETTINGS 的差异（表外 MUST 相同）：

| 项 | P-AR-SETTINGS | P-AP-SETTINGS |
|---|---|---|
| 编号表的行 | 报价单（BL-3）、销售订单（BL-3）、发票、收款单、贷项通知单 | 采购订单（BL-3）、账单、付款单、供应商贷项通知 |
| 默认科目 | 默认收入科目（income + expense） | 默认费用科目（expense + asset，与现有 `ApPage.tsx` `expenseAccounts` 一致） |
| 默认账户 | 默认收款账户 | 默认付款账户 |
| 「报价」面板 | 有（BL-3 起） | 无 |
| 「打印」面板（页脚说明） | 有 | 无（BL-01 §2.11：`statement_note` 仅 AR） |
| 账单号说明 | — | 编号表说明行追加：「账单号是本公司内部编号；供应商的发票号在账单上另行填写」 |

## 3. 当前源文件路径

不存在（新增）。实现：`web/src/pages/ap/SettingsPage.tsx` + 共用 `web/src/pages/shared/LineSettings.tsx`（`line='ap'`）。路由 `/c/:companyID/ap/settings`。起始阶段 BL-2。

## 4. 继承的页面模板

T-SETTINGS（例外 E-BL-100、E-BL-102，见 P-AR-SETTINGS 附表）。

## 5. 使用的公共组件

C-PAGE、C-PANEL、C-FIELD、C-INPUT、C-ACCOUNT、C-TAX、C-COMBOBOX、C-DATAGRID（行内 C-INPUT）、C-ACTIONBAR、C-BUTTON、C-TOAST、C-MESSAGEBAR、C-LOADING、C-ERROR、C-CONFIRM。

## 6. 页面结构示意图

```
┌ PageHeader：应付设置 ─────────────────────────────────────────────────────────┐
├ Body                                                                          ┤
│ ┌ Panel「单据编号」────────────────────────────────────────────────────────────┐ │
│ │ 单据类型          │ 前缀      │ 位数 │ 下一个号   │ 示例                     │ │
│ │ 采购订单          │ [PO-    ] │ [6 ] │ [1       ] │ PO-000001                │ │
│ │ 账单              │ [BILL-  ] │ [6 ] │ [88      ] │ BILL-000088              │ │
│ │ 付款单            │ [PAY-   ] │ [6 ] │ [40      ] │ PAY-000040               │ │
│ │ 供应商贷项通知    │ [VC-    ] │ [6 ] │ [1       ] │ VC-000001                │ │
│ │ 新建单据时预填「下一个号」… 账单号是本公司内部编号；供应商的发票号另行填写。 │ │
│ └────────────────────────────────────────────────────────────────────────────┘ │
│ ┌ Panel「交易默认值」──────────────────────────────────────────────────────────┐ │
│ │ 默认账期（天）  [30 ]                                                        │ │
│ │ 默认费用科目    [6000 · 一般费用          ▾]                                │ │
│ │ 默认税码        [无税                     ▾]                                │ │
│ │ 默认付款账户    [1010 · 商业银行          ▾]                                │ │
│ └────────────────────────────────────────────────────────────────────────────┘ │
├ ActionBar：                          有未保存的更改          [取消] [保存]     ┤
```

## 7. 布局及尺寸

同 P-AR-SETTINGS §7（只有「单据编号」「交易默认值」两个面板）。

## 8. 字段定义表

| 字段名称 | 所属区域 | 顺序 | 控件类型 | 宽度 | 对齐 | 默认值来源 | 必填 | 可编辑 | Tab 序 | 验证规则来源 |
|---|---|---|---|---|---|---|---|---|---|---|
| `bl.set.terms` 默认账期（天） | 交易默认值 | 1 | C-INPUT（整数） | xs | 右 | `GET /ap/settings` → `default_terms_days` | 是 | 是 | 编号表之后第 1 位 | UI-PAGE-AR-SETTINGS-003（0～365） |
| `apset.defaultAccount` 默认费用科目 | 交易默认值 | 2 | C-ACCOUNT（`listChartAccounts()` 过滤 `type ∈ {expense, asset}` 且 `is_active` 且 `is_postable`） | lg | 左 | `default_account` | 否 | 是 | 2 | 选择器保证存在 |
| `bl.set.defaultTax` 默认税码 | 交易默认值 | 3 | C-TAX（`emptyLabel = t('doc.noTax')`） | lg | 左 | `default_tax_code` | 否 | 是 | 3 | 选择器保证存在 |
| `apset.defaultBank` 默认付款账户 | 交易默认值 | 4 | C-COMBOBOX（选项规则同 UI-PAGE-AR-SETTINGS-004） | lg | 左 | `default_bank_account` | 是 | 是 | 4 | 选项内选择；`hint` = `apset.defaultBank.hint` |

页面规则：UI-PAGE-AR-SETTINGS-001～008 全部适用（`/ar/` → `/ap/`；001 的并行请求相同；002 中「未渲染字段原样回传」指 BL-2 时的 `po` 编号行）。

### 8.1 新增文案

| key | 中文 | English |
|---|---|---|
| `apset.panel.numbering` | 单据编号 | Document numbering |
| `apset.panel.defaults` | 交易默认值 | Transaction defaults |
| `apset.numbering.hint` | 新建单据时自动预填「下一个号」；手动修改的单号不推进序列。账单号是本公司内部编号，供应商的发票号在账单上另行填写。 | New documents are pre-filled with the next number; numbers you type yourself do not advance the sequence. The bill number is your internal number; enter the vendor's invoice number separately on the bill. |
| `apset.defaultAccount` | 默认费用科目 | Default expense account |
| `apset.defaultAccount.hint` | 供应商未设置默认科目时，新单据第一行使用此科目 | Used on the first line of new documents when the vendor has no default account |
| `apset.defaultBank` | 默认付款账户 | Default payment account |
| `apset.defaultBank.hint` | 新建付款单和批量付款时预选的付款账户 | Pre-selected account for new payments and batch payments |

复用：`nav.ap.settings`、`bl.set.*`（P-AR-SETTINGS §8.2）、`doc.type.po/bill/payment/vcredit`（BL-00 §5）、`doc.noTax`、`search.inactive`、`common.save`、`common.cancel`、`ui.*`。

注：面板标题 `apset.panel.*` 与 `arset.panel.*` 文字相同；如实现选择共用一组 `bl.set.panel.*` key，须同时更新两份文档（不影响界面）。

## 9. 表格列定义表

「单据编号」表：列定义同 P-AR-SETTINGS §9（列、宽度、编辑方式、键盘完全相同）。行 = `po`（BL-3 起渲染）、`bill`、`payment`、`vcredit`，顺序固定。

## 10. 按钮定义表

| 按钮 | 位置 | 变体 | 文案 key | 快捷键 | 可用条件 | 确认 | 操作后 |
|---|---|---|---|---|---|---|---|
| 保存 | ActionBar 右组最右 | primary | `common.save` | `Ctrl+S`；单行输入内 `Enter` | 脏且非提交中 | 无 | `PUT /ap/settings`；同 UI-PAGE-AR-SETTINGS-007 |
| 取消 | ActionBar 右组 | secondary | `common.cancel` | — | 脏且非提交中 | 无 | 还原基线 |

## 11. Tab 顺序及默认焦点

默认焦点：编号表第一可见行的「前缀」。顺序：编号表（逐行）→ 默认账期 → 默认费用科目 → 默认税码 → 默认付款账户 → 取消 → 保存。

## 12. 用户操作流程

同 P-AR-SETTINGS §12（没有报价与页脚说明）。保存后的影响：采购订单 / 账单 / 付款单 / 供应商贷项的单号预填、到期日计算、新行科目与税码默认值、付款单与批量付款的「付款账户」默认值。

## 13. 不同业务状态下的页面表现

| 状态 | 表现 |
|---|---|
| 阶段 BL-2 | 编号表 3 行（账单、付款单、供应商贷项通知） |
| 阶段 BL-3 起 | 编号表 4 行 |
| 其余 | 同 P-AR-SETTINGS §13 |

## 14. 加载、空数据及异常状态

同 P-AR-SETTINGS §14（`/ap/settings`）；404 时初始值见 OQ-BL-105 的 AP 部分（本页 §19 附表）。

## 15. 不同窗口尺寸下的表现

同 P-AR-SETTINGS §15。

## 16. 与其他页面的一致性要求

与 P-AR-SETTINGS 同一实现组件；§2 差异表之外不得有差异（UI-BL-001）。

## 17. 必须保留的现有功能

不适用（新增页面）。现有付款固定记入 `1000`；「默认付款账户」初始值 MUST 为 `1000`。

## 18. 禁止修改的内容

同 P-AR-SETTINGS §18（新增 `getApSettings` / `putApSettings`）。

## 19. 验收标准

1. 与 P-AR-SETTINGS 并排对比：面板宽度、编号表列宽、字段位置一致；只有 §2 差异表中的内容不同。
2. 默认费用科目下拉包含资产类科目（如固定资产），不包含收入类科目。
3. 修改账单前缀为 `AP-` 并保存 → `/ap/bills/new` 单号预填 `AP-…`；供应商发票号字段不受影响。
4. 阶段 BL-2 保存的请求体中 `po` 编号项与加载时完全相同。
5. P-AR-SETTINGS §19 第 2、3、5、7、8 条在本页同样成立。

## 附：本页提出的待确认 / 决策 / 例外

| 编号 | 类型 | 内容 |
|---|---|---|
| OQ-BL-105（AP 部分） | 待确认 | 初始值：编号前缀按 BL-00 §5（`PO-` `BILL-` `PAY-` `VC-`）、位数 6、下一个号规则同 AR；默认账期 30；默认费用科目 `6000`（现有 `ApPage` 默认）；默认税码空；默认付款账户 `1000`。 |
| E-BL-100、E-BL-102 | 例外 | 同 P-AR-SETTINGS。 |
