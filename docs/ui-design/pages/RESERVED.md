# RESERVED · 需求提到但系统中不存在的页面与功能

> 本文件登记「被要求关注、但在当前源码中不存在」的页面与功能。对每一项给出：现状证据、本期禁令、将来实现时必须遵守的模板与规则、对应的待确认项（OQ，全文见 [14-Design-Decisions.md](../14-Design-Decisions.md) §2）。
>
> **总规则**
>
> | 编号 | 级别 | 规则 |
> |---|---|---|
> | UI-PAGE-RESERVED-001 | MUST NOT | 本文件列出的任何页面、导航项、按钮、字段，本期一律不得实现、不得渲染占位（包括 Disabled 的按钮、「即将推出」字样、空页面、Rail 中的灰色项）。 |
> | UI-PAGE-RESERVED-002 | MUST | 将来实现其中任何一项之前，MUST 先：①确认对应 OQ 已有结论并写回 14-Design-Decisions；②按 [pages/README.md](README.md) §2 的 19 节结构补写该页的页面文档；③在 [15-Page-Coverage-Matrix.md](../15-Page-Coverage-Matrix.md) 更新状态。MUST NOT 跳过文档直接实现。 |
> | UI-PAGE-RESERVED-003 | MUST | 将来的页面只能套用 [08-Page-Templates.md](../08-Page-Templates.md) 的现有模板，使用 [04-Component-Library.md](../04-Component-Library.md) 的现有组件；不得为它们新造布局或组件。 |
> | UI-PAGE-RESERVED-004 | MUST NOT | 不得为了让这些页面「可用」而在前端虚构数据、在前端实现本应由后端完成的计算（税额、汇率换算、冲销分录等）。 |

证据核对日期：2026-12-19（对 `web/src` 与 Go 源码用 grep 核对）。

---

## 1. P-ITEMS · 商品与服务（Products and Services）

| 项 | 内容 |
|---|---|
| 现状证据 | 前端：`web/src/lib/api.ts`、`lib/types.ts` 中没有任何 item / product 相关的类型或函数；`pages/` 无对应页面；`App.tsx` 无对应路由。后端：没有商品 / 库存模块（`modules/` 下只有 `accounting`、`payroll`）。发票 / 账单明细行（`ARLine`：`account_code` `description` `qty` `unit_price` `tax_code_id`）直接选科目，没有商品字段。 |
| 本期 | MUST NOT 实现页面、路由、导航项；MUST NOT 实现 C-ITEM（[components/03-accounting-inputs.md](../components/03-accounting-inputs.md) C-ITEM 一节）；发票 / 账单明细 MUST NOT 增加「商品」列。 |
| 将来必须遵守 | 页面模板 T-MASTER（Page ID `P-ITEMS`，路由建议 `/c/:id/items`，Rail 归入 `nav.group.master` 分组、位于「供应商」之后）。列表 + 停靠面板字段按 T-MASTER；单价字段用 C-MONEY（`maxDecimals=4`，UI-ACC-005）；默认科目用 C-ACCOUNT；默认税码用 C-TAX。发票 / 账单中引用商品时用 C-ITEM（C-COMBOBOX 封装），选中后由页面把默认科目 / 单价 / 税码写入同一行，行金额仍按 UI-ACC-024 显示、税额仍由后端计算（UI-ACC-023）。 |
| 待确认 | OQ-06（是否需要商品主数据；是否与未来的库存模块合并设计）。 |

## 2. P-FX · 外币与汇率（Foreign Currency）

| 项 | 内容 |
|---|---|
| 现状证据 | 前端：`lib/api.ts` 中没有任何汇率相关函数（grep `fx` / `exchange` / `rates` 无结果）；无汇率页面、无路由。界面上与外币有关的只有：单据 / 凭证上的币种输入（C-CURRENCY，任意三字母代码）、凭证明细行的 `rate` 列（用户手填，原样提交）、P-PROFILE 的本位币与允许币种。AR / AP 录入界面没有汇率字段。后端：`core/currency` 提供汇率表与查找；**工作区内有尚未提交的改动**（非本设计任务产生）：`modules/accounting/fx`（从 ECB 获取每日参考汇率的模块）、`core/currency/service.go`（查找不到时回填）、`modules/accounting/ar/poster.go` 与 `ap/ap.go`（过账时按日期取汇率）。这些改动尚未合并，也没有对应的前端 API 客户端；`modules/accounting/fx` 与 `core/currency` 下未发现注册的 HTTP 路由。 |
| 本期 | MUST NOT 实现汇率页面 / 路由 / 导航项；MUST NOT 在 P-AR-* / P-AP-* 增加汇率输入或汇率显示；MUST NOT 在前端做任何换算。P-JOURNAL 的 `rate` 列保持现状（C-RATE）。 |
| 将来必须遵守 | 页面模板 T-LIST（Page ID `P-FX`，路由建议 `/c/:id/fx`，Rail 归入 `nav.group.settings`）：汇率记录列表（日期、外币、汇率、来源）；若允许手工录入，用 T-DIALOG（字段 ≤ 8）。汇率显示与录入只用 C-RATE；方向按 UI-ACC-012（1 外币 = x 本位币，以届时后端定义为准并写明）；精度按 UI-ACC-013（不截断 `NUMERIC(20,10)`）；币种与金额分开（UI-ACC-010）；交易币种与本位币金额区分（UI-ACC-011）。单据上若显示后端解析出的汇率，MUST 是 Calculated 只读字段，位于币种之后（C-DOCHEADER 项 5 的固定顺序）。 |
| 待确认 | OQ-06（是否需要汇率页面）；OQ-09（汇率方向）；OQ-08（凭证本位币金额）；OQ-10（币种是否限制为账套允许币种）；**OQ-52**（见文末）。 |

## 3. P-TAX · 税码设置（Tax）

| 项 | 内容 |
|---|---|
| 现状证据 | 前端：只有 `listTaxCodes(companyID)`（`GET /api/c/{id}/tax/codes`）与类型 `TaxCode`，用于发票 / 账单明细的税码下拉；没有税码的新建 / 修改 / 停用函数，没有税码页面与路由。字典中存在未被任何页面使用的 key `nav.tax`。后端：`modules/accounting/tax/http.go` 只注册了 `GET /codes` 一个路由；税码在新建账套时自动生成（`admin.provisionHint`）。 |
| 本期 | MUST NOT 实现税码页面 / 路由 / 导航项；MUST NOT 在前端按税率计算税额（UI-ACC-023）。 |
| 将来必须遵守 | 只读列表 → T-LIST；可维护 → T-MASTER（Page ID `P-TAX`，路由建议 `/c/:id/tax`，Rail 归入 `nav.group.settings`）。税率按后端字符串原样 + `%` 显示（UI-ACC-005）；停用税码按 UI-ACC-044；选择器继续用 C-TAX。 |
| 待确认 | OQ-06（是否需要税码设置页；税码是否允许用户维护）；OQ-12（录入时的税额预览）。 |

## 4. 单据草稿（Draft）

| 项 | 内容 |
|---|---|
| 现状证据 | 前端：发票、账单、收付款、凭证、银行交易都是「填写后立即过账」，没有保存草稿的 API 函数或按钮。后端：AR / AP 单据表的 `status` 列注释含 `draft`（`modules/accounting/ar/migrations/0001_ar.sql`、`ap/migrations/0001_ap.sql`），但默认值为 `posted`，且没有创建草稿的路由。唯一有草稿状态的业务对象是工资单（P-PAYROLL）与进行中的银行对账（P-RECON），二者已有各自的界面。 |
| 本期 | MUST NOT 在 T-TXN / T-JOURNAL / T-ALLOC 页面渲染「保存」「保存草稿」「保存并新建」「保存并关闭」；`Ctrl+S` 在这些页面只 `preventDefault`（UI-KEY-011）。 |
| 将来必须遵守 | 动作定义用 07 §3 的 `save` / `saveNew` / `saveClose`，位置按 UI-BUTTON-030（在 `post` 左侧）；状态徽标用 UI-ACC-040 的预留行（`draft` → warning）；草稿列表并入对应的 `*-DOCS` 列表页并增加状态筛选。 |
| 待确认 | OQ-01。 |

## 5. 查看 / 编辑 / 作废已过账单据

> **业务线改写（2026-12-20）**：应收 / 应付单据的查看与作废已由业务线设计（[../business-lines/BL-00-Overview.md](../business-lines/BL-00-Overview.md) §6、[../templates/T-DOC.md](../templates/T-DOC.md)）。本节只对业务线以外的单据（凭证、银行交易、工资单）继续有效；「编辑已过账单据」对所有单据仍不提供。

| 项 | 内容 |
|---|---|
| 现状证据 | 前端：`listARInvoices` / `listARReceipts` / `listAPBills` / `listAPPayments` 只返回列表字段（无明细行）；没有「按 ID 取单据」「修改」「作废」函数；列表行没有打开动作。`status === 'void'` 的显示逻辑存在（`DocStatusBadge`），但没有任何界面能产生作废状态。 |
| 本期 | MUST NOT 给单据列表行添加打开 / 编辑 / 作废动作（P-AR-DOCS / P-AP-DOCS 的行无 `onRowActivate`，除其文档明确规定的「核销」跳转外）；MUST NOT 渲染 `void` 按钮。 |
| 将来必须遵守 | 查看界面用 T-TXN + C-DOCLAYOUT `mode="readonly"`（UI-ACC-043）：字段 UI-STATE-002、PageHeader 状态徽标、ActionBar 右组仅「关闭」、左组为该状态允许的 `void` / `reverse`（`danger-ghost`，需 C-CONFIRM 并登记到 07 §5 的表）。已过账单据 MUST NOT 提供直接编辑（更正只能通过作废 / 冲销后重开，除非 OQ-02 另有结论）。 |
| 待确认 | OQ-02。 |

## 6. 凭证冲销（Reverse）与凭证列表

| 项 | 内容 |
|---|---|
| 现状证据 | 前端：`lib/api.ts` 有 `reverseEntry(companyID, entryID, { reverse_date, reason, idempotency_key })`（`POST …/gl/journal-entries/{id}/reverse`），但**没有任何页面调用它**；没有「凭证列表」或「按 ID 取凭证」函数，因此界面上拿不到 `entryID`。后端：`core/gl/http/http.go` 只注册了 `POST /journal-entries` 与 `POST /journal-entries/{id}/reverse`，没有 GET 列表路由。工资单的「重开」由后端内部冲销，不经此入口。 |
| 本期 | MUST NOT 渲染 `reverse` 按钮；MUST NOT 新增凭证列表页；`reverseEntry` 函数保持原样不删。 |
| 将来必须遵守 | 凭证列表 → T-LIST（Page ID `P-JOURNAL-LIST`，作为 `/c/:id/entries` 的第二个 Tab，`?view=list`）；查看凭证 → T-JOURNAL 只读形态；冲销 → ActionBar 左组 `reverse`（07 §3），经 T-DIALOG（`sm`：冲销日期 C-DATEPICKER、原因 C-INPUT）收集 `reverse_date` 与 `reason`，再 C-CONFIRM；状态徽标 `reversed` → neutral（UI-ACC-040 预留行）。 |
| 待确认 | OQ-03。 |

## 7. 打印 / 导出 / 附件

> **业务线改写（2026-12-20）**：业务线单据、对账单、账龄的打印与业务线列表的 CSV 导出已设计（T-DOC §10、T-AGING、UI-TPL-DOCLIST-010）。本节对其余页面与「附件」继续有效。

| 项 | 内容 |
|---|---|
| 现状证据 | 前端源码中没有 `window.print`、文件下载、文件上传的任何代码；`lib/api.ts` 无导出 / 附件函数。后端无对应路由。 |
| 本期 | MUST NOT 渲染 `print` / `export` / `attach` 按钮与「更多」菜单（C-MENU 空菜单不渲染触发器）；MUST NOT 编写打印样式表。 |
| 将来必须遵守 | 三者都收在 ActionBar 左组的 `more` 菜单（07 §3、UI-BUTTON-030）；报表页的导出放 Toolbar 右侧（`secondary` `sm`，`Download`）；导出的金额 MUST 为未截断的完整精度值（UI-ACC-030）。 |
| 待确认 | OQ-04。 |

## 8. 审批（Approve）

| 项 | 内容 |
|---|---|
| 现状证据 | 前端：`Company` 类型有字段 `RequireApproval: boolean`（`lib/types.ts`），但 `web/src` 中除类型定义外**没有任何地方读取它**；没有审批相关页面、按钮、API 函数、状态。后端：`core/tenancy` 的账套表有 `require_approval` 列并随账套返回；未发现基于它的审批流程路由。 |
| 本期 | MUST NOT 渲染 `approve` 按钮、待审批列表或审批状态；MUST NOT 根据 `RequireApproval` 改变任何界面行为；P-PROFILE MUST NOT 新增该开关（除非其文档依据现有源码已有此字段的编辑控件）。 |
| 将来必须遵守 | `approve` 动作占 `post` 的位置与样式（07 §3）；待审批列表 → T-LIST；状态徽标须先在 UI-ACC-040 增加行再使用。 |
| 待确认 | OQ-05。 |

## 9. 模块按账套启用

| 项 | 内容 |
|---|---|
| 现状证据 | Rail 对所有账套显示全部模块；唯一的条件显示是工资（按角色，`AppShell.tsx` 的 `seesPayroll`）。没有「账套启用了哪些模块」的 API 或设置界面。 |
| 本期 | UI-LAYOUT-018：不实现。 |
| 待确认 | OQ-07。 |

---

## 本文件新增的待确认项（供汇入 14-Design-Decisions §2）

| 编号 | 问题 | 现状 | 本期处理 |
|---|---|---|---|
| OQ-50 | `/`（HomePage）与 `/companies`（CompanyPage）内容高度重复，是否合并为一个路由？ | 两页都列出可进入的账套；差异仅为 sysadmin 默认范围（`mine` / `all`）、文案 key、空状态提示、首页的问候语与系统管理入口卡片。 | 不合并：两个路由都保留，共用同一表格定义（P-HOME §16）。 |
| OQ-51 | 财年起始日同时可在 `/admin` 的公司表（行内）与 P-PROFILE 修改，是否只保留一处？ | 两处调用同一 API `setCompanyFiscalYearStart`。 | 两处都保留（P-ADMIN UI-PAGE-ADMIN-003）。 |
| OQ-52 | 工作区中未提交的汇率模块（`modules/accounting/fx`、`core/currency` 的回填）合并后，单据界面是否需要显示后端解析出的汇率、是否允许用户覆盖？是否需要汇率维护页面？ | 前端无任何汇率 API 客户端；后端该改动尚未提交，也未见对外 HTTP 路由。 | 不做任何前端变更（本文件 §2）。 |
