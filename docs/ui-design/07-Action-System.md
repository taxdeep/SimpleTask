# 07 · Action System（按钮与操作规则）

> 本文件是按钮位置、顺序、文案、颜色、快捷键、禁用 / 隐藏条件、确认与操作后行为的唯一来源。
> 按钮外观见 [components/01-buttons.md](components/01-buttons.md)。实现时集中在 `web/src/ui/actions.ts`，页面只声明「我有哪些动作、各自的处理函数与可用条件」，由该模块生成 ActionBar 内容，从而保证顺序一致。

## 1. 变体选择（UI-BUTTON-001～009）

| 编号 | 级别 | 规则 |
|---|---|---|
| UI-BUTTON-001 | MUST | `primary`：一个区域内**唯一**的提交动作（保存、过账、完成对账、登录）。每个 ActionBar / Dialog 底栏 / T-MASTER 面板底栏 / PageHeader 最多 1 个。 |
| UI-BUTTON-002 | MUST | `secondary`：其余有文字的动作（取消、新建、自动分配、刷新…）。 |
| UI-BUTTON-003 | MUST | `danger`：只用于 C-CONFIRM 内的危险确认按钮。页面上的破坏性入口（删除、撤销对账、重开…）一律 `danger-ghost`，不得用实心红。 |
| UI-BUTTON-004 | MUST | 文字按钮最小宽 64px；主按钮最小宽 88px（保证「过账」「Post」与 Loading 图标并存时宽度不变）。 |
| UI-BUTTON-005 | MUST | `ghost`：Toolbar / Panel 标题栏内的低强调动作；`link`：表格单元格内的动作。 |
| UI-BUTTON-006 | MUST | 文案：动词或动宾短语，中文 ≤ 6 字，英文 ≤ 3 词，首字母大写其余小写（Sentence case：`Save and new`）。同一动作在全系统只有一种文案，取自 §3 的 i18n key。MUST NOT 使用「确定 / OK / 提交 / Submit」。 |
| UI-BUTTON-007 | MUST | 图标：只有 §3 表中标明图标的动作带图标；ActionBar 内的主按钮不带图标（仅 Loading 时出现 `Loader2`）。 |
| UI-BUTTON-008 | MUST | 尺寸：ActionBar、Dialog 底栏、PageHeader、表单内用 `md`；Toolbar、Panel 标题栏、表格行内用 `sm`。 |

## 2. 位置与顺序

| 编号 | 级别 | 规则 |
|---|---|---|
| UI-BUTTON-010 | MUST | **PageHeader 右侧**：页面级的「新建」（T-LIST、T-MASTER；`primary`，带 `Plus` 图标，是 UI-BUTTON-007 的唯一例外）与其他页面级次要动作。顺序：次要动作在左，「新建」最右。 |
| UI-BUTTON-030 | MUST | **ActionBar 顺序**（自左向右；不存在的动作不占位，但相对顺序不变）：<br>左组：`删除` → `作废` → `冲销` → `更多 ▾`<br>右组：`关闭 / 取消` → `保存并新建` → `保存并关闭` → `保存` → `过账 / 页面主操作`<br>**主操作永远在最右。** |
| UI-BUTTON-031 | MUST | **Dialog 底栏顺序**：左组 `删除`（如有）；右组 `取消` → 主操作。 |
| UI-BUTTON-032 | MUST | **T-MASTER 编辑面板底栏**：左组 `删除 / 停用`；右组 `取消` → `保存`。 |
| UI-BUTTON-033 | MUST | **按钮不跳动**：某个动作在该页面的某些状态下不可用时 → **Disabled**（保留位置）+ `disabledReason`；只有当该动作对这个页面 / 这类记录 / 这个角色**永远**不存在时才不渲染。同一页面内，状态切换前后 ActionBar 中每个按钮的 x 坐标 MUST 不变（为此，右组按钮宽度固定由文案决定且 Loading 不改宽度）。 |
| UI-BUTTON-034 | MUST | 权限：当前角色无权执行的动作不渲染（保持现状：后端裁决，前端依据 `company.Role` / `isSysadmin` 隐藏入口；具体条件由页面文档逐项列出）。 |

## 3. 标准动作定义表

> 本表的 i18n key 是规范中的**逻辑名**。其中一部分在 `i18n.tsx` 中已有同义 key，实现时 MUST 使用现有 key，对应关系见 [12-Implementation-Guide.md](12-Implementation-Guide.md) §5「逻辑名 → 现有 key」表（例如 `action.save` → `common.save`）。状态列为「预留」的动作，其 key 与译文在该动作真正实现时才加入字典，本期 MUST NOT 加入。

「本期」列：✔ = 系统已有对应功能，按此实现；预留 = 后端 / 业务尚无此功能，**MUST NOT 渲染**，此处定义仅为将来保持一致（对应待确认项见 [14-Design-Decisions.md](14-Design-Decisions.md) §2）。

| 动作 ID | i18n key | 中文 / English | 变体 | 图标 | 位置 | 快捷键 | 本期 |
|---|---|---|---|---|---|---|---|
| `new` | `action.new` | 新建 / New | primary（PageHeader）或 secondary | `Plus` | PageHeader 右 | `Alt+N` | ✔ |
| `edit` | `action.edit` | 编辑 / Edit | link（行内）| — | 表格行内 / 行 Enter | `Enter`（Current 行） | ✔ |
| `save` | `action.save` | 保存 / Save | primary | — | ActionBar 右 / 面板底栏 | `Ctrl+S`、`Ctrl+Enter` | ✔ |
| `saveNew` | `action.saveNew` | 保存并新建 / Save and new | secondary | — | 面板底栏右组（`cancel` 与 `save` 之间） | —（`Ctrl+Shift+S` 被 Edge 占用，不分配） | ✔（仅 T-MASTER 新建态） |
| `saveClose` | `action.saveClose` | 保存并关闭 / Save and close | secondary | — | ActionBar 右 | — | 预留 |
| `post` | `action.post` | 过账 / Post | primary | — | ActionBar 最右 | `Ctrl+Enter` | ✔ |
| `approve` | `action.approve` | 审批 / Approve | primary | — | ActionBar 最右 | — | 预留（OQ-05） |
| `cancel` | `action.cancel` | 取消 / Cancel | secondary | — | 右组最左 | `Esc`（Dialog / 面板） | ✔ |
| `clear` | `action.clear` | 清空 / Clear | secondary | — | ActionBar 右组最左（录入页代替 `cancel`） | — | ✔ |
| `close` | `action.close` | 关闭 / Close | secondary | — | 右组最左 | `Esc` | ✔ |
| `delete` | `action.delete` | 删除 / Delete | danger-ghost | `Trash2` | 左组 | —（表格行内为 `Ctrl+Delete`） | ✔ |
| `deactivate` | `action.deactivate` | 停用 / Deactivate | danger-ghost | `Ban` | 左组 | — | ✔（科目） |
| `void` | `action.void` | 作废 / Void | danger-ghost | `Ban` | 左组 | — | 预留（OQ-02）；**业务线单据 ✔**：位置为 T-DOC ActionBar 左组（UI-TPL-DOC-031），文案 `bl.void.ok` |
| `reverse` | `action.reverse` | 冲销 / Reverse | danger-ghost | `Undo2` | 左组 | — | 预留（OQ-03）；业务线以「作废」生成冲销分录，不单独提供 `reverse` |
| `print` | `action.print` | 打印 / Print | secondary | `Printer` | 更多菜单 | — | 预留（OQ-04）；**业务线 ✔**：单据详情在 PageHeader 右组（UI-TPL-DOC-002，页面级动作，UI-LAYOUT-032），`Ctrl+P`（E-BL-06） |
| `export` | `action.export` | 导出 / Export | secondary | `Download` | 更多菜单 | — | 预留（OQ-04）；**业务线列表 ✔**：PageHeader 右组菜单（UI-TPL-DOCLIST-010） |
| `attach` | `action.attach` | 附件 / Attach | secondary | `Paperclip` | 更多菜单 | — | 预留（OQ-04） |
| `more` | `action.more` | 更多 / More | secondary + `ChevronDown` | — | 左组最右 | — | 预留（当前没有任何页面有可收纳项；C-MENU 规则：空菜单不渲染） |
| `retry` | `ui.action.retry` | 重试 / Retry | secondary | — | C-ERROR 内 | — | ✔ |
| `refresh` | `action.refresh` | 刷新 / Refresh | ghost | — | Toolbar 右 | — | SHOULD NOT 使用：操作后列表自动刷新；仅 P-REPORTS 可用 |

页面主操作的专用文案（都占 `post` 的位置与样式；`Ctrl+Enter` 触发）：

| 页面 | i18n key | 文案 |
|---|---|---|
| P-AR-INVOICE | `ar.postInvoice`（已有） | 过账发票 |
| P-AR-RECEIPT | `ar.postReceipt`（已有） | 过账收款 |
| P-AP-BILL | `ap.postBill`（已有，以 i18n 文件为准） | 过账账单 |
| P-AP-PAYMENT | `ap.postPayment`（已有） | 过账付款 |
| P-JOURNAL | `ledger.post`（已有） | 过账 |
| P-BANK-ENTRY | `bank.post`（已有） | 以现有译文为准 |
| P-RECON 进行中 | `recon.reconcileNow`（已有，译文「立即对账」） | 立即对账 |
| P-PAYROLL 工资单 | `payroll.finalize`（以现有 key 为准） | 定稿并过账 |

> 「以现有 key 为准」：实现前在 `web/src/lib/i18n.tsx` 中查找现有 key 并复用；不存在时按 [12-Implementation-Guide.md](12-Implementation-Guide.md) §5 的命名规则新增。

## 4. 禁用规则

| 编号 | 级别 | 规则 |
|---|---|---|
| UI-BUTTON-020 | MUST | 提交类主按钮（保存 / 过账 / 完成…）MUST NOT 因「表单尚未填完或存在校验错误」而 Disabled。用户点击后进行校验并指出错误（UI-FB-003）。理由：Disabled 的按钮不能告诉用户缺什么。 |
| UI-BUTTON-021 | MUST | 提交类主按钮只在以下情形 Disabled：①请求进行中（此时为 Loading）②所需的基础数据加载失败 ③页面文档列出的**状态性**前提不满足（例：对账差额 ≠ 0 时「完成对账」Disabled，`disabledReason` =「差额必须为 0.00」—— 这是保持现有行为）。每个 Disabled 条件 MUST 配 `disabledReason`。 |
| UI-BUTTON-022 | MUST | `save`（T-MASTER / T-SETTINGS）：表单无改动时 Disabled，`disabledReason = t('ui.action.noChanges')`。 |
| UI-BUTTON-023 | MUST | 提交进行中：同一 ActionBar / 底栏内其余按钮全部 Disabled（`ui.action.busy`），表单 / 表格只读。 |
| UI-BUTTON-024 | MUST | 防重复提交：主操作处理函数在入口处检查 `busy` 标志并直接返回；`Ctrl+Enter` 走同一入口。现有的幂等键（`idempotency_key`）逻辑保持不变。 |

## 5. 确认规则（UI-BUTTON-040）

需要 C-CONFIRM 的动作**仅限下表**（MUST）；表外的动作 MUST NOT 弹确认（包括普通的保存、过账）。

| 动作 | 页面 | 标题（i18n key，现有的复用） | 确认按钮文案 | danger |
|---|---|---|---|---|
| 停用往来单位（接口名为 `deleteParty`，现有文案 `party.delete` 的译文是「停用」，图标 `Ban`；软删还是硬删未确认，OQ-45） | P-AR-CUSTOMER / P-AP-VENDOR（360「资料」Tab） | `party.delete` + 名称 | `party.delete`（停用） | 是 |
| 停用科目 | P-CHART | `chart.deactivate` + 代码 名称 | 停用 | 是 |
| 移除成员（现有流程无确认，属新增交互，DD-016） | P-MEMBERS | `mem.removeConfirm`（新增）+ 邮箱 | 移除 | 是 |
| 撤销核销（移除一条分配） | P-AR-RECEIPT / P-AP-PAYMENT | `alloc.removeConfirm` + 单号 · 金额 | `alloc.remove`（现有译文「撤销」） | 是 |
| 放弃进行中的对账 | P-RECON | `recon.discardConfirm` | 放弃对账 | 是 |
| 撤销最近一次对账 | P-RECON | `recon.reopenConfirm`（含日期） | 撤销对账 | 是 |
| 期间状态推进（`open` → `locked`、`locked` → `closed`；现有接口与界面都没有「重新打开」，MUST NOT 渲染该入口，OQ-43） | P-PERIODS | 期间标签 + 旧状态 → 新状态（状态文案取 `period.status.*`） | 目标状态动词（锁定 / 关闭，key 见 P-PERIODS） | 锁定为否；关闭为是 |
| 月结 | P-PERIODS | `period.monthClose` + 期间标签 | 执行月结 | 否 |
| 年结 | P-PERIODS | `period.yearEnd` + 年度 | 执行年结 | 是 |
| 删除工资单（草稿） | P-PAYROLL | `payroll.deleteConfirm` | `payroll.delete`（删除草稿） | 是 |
| 工资单定稿并过账 | P-PAYROLL | `payroll.finalizeConfirm` | `payroll.finalize`（定稿并过账） | 否 |
| 撤销工资单定稿 | P-PAYROLL | `payroll.reopenConfirm` | `payroll.reopen`（撤销定稿） | 是 |
| 停用 / 启用用户（现有流程无确认，属新增交互，DD-016） | P-ADMIN | `admin.userToggleConfirm.disable` / `.enable`（新增）+ 邮箱 | 停用 / 启用 | 停用为是 |
| 作废发票 / 账单 / 收付款 / 贷项（业务线；确认框内必填原因） | T-DOC VIEW | `bl.void.title` + 单号 | `bl.void.ok`（作废） | 是 |
| 删除报价单（仅草稿） | P-AR-QUOTE | `quote.deleteConfirm` + 单号 | `bl.delete`（新增：删除 / Delete） | 是 |
| 标记报价为已拒绝 | P-AR-QUOTE | `quote.declineConfirm` | `quote.markDeclined` | 是 |
| 取消订单 / 手动关闭订单 | P-AR-ORDER / P-AP-ORDER | `so.cancelConfirm` / `so.closeConfirm`（AP 用 `po.*`） | `so.cancel` / `so.close`（AP 用 `po.*`） | 取消为是；关闭为否 |
| 停用 / 启用往来单位（业务线 360「资料」Tab，取代上方「停用往来单位」行的入口位置，语义不变） | P-AR-CUSTOMER / P-AP-VENDOR | 同「停用往来单位」 | 同左 | 停用为是 |
| 删除催收记录（作者本人 24 小时内） | P-AR-CUSTOMER / P-AR-AGING | `notes.deleteConfirm` | `bl.delete` | 是 |
| 执行批量付款（E-BL-166） | P-AP-PAYBILLS | `paybills.confirm.title`（含供应商数、总额、币种） | `paybills.confirm.ok` | 否 |
| 批量打印超过 50 位客户的对账单 | P-AR-STATEMENT | `stmt.bulkConfirm`（含数量） | `stmt.printAll` | 否 |
| 放弃未保存的更改 | 见 UI-BUTTON-050 | `ui.confirm.discard.title` | 放弃更改 | 是 |

表外动作的明示举例（MUST NOT 确认，与现有行为一致）：从草稿工资单移除一名员工、修改工资单明细金额、修改成员角色。

## 6. 未保存更改（UI-BUTTON-050～053）

| 编号 | 级别 | 规则 |
|---|---|---|
| UI-BUTTON-050 | MUST | 「脏」的定义：T-MASTER 面板 / T-SETTINGS —— 任一字段值 ≠ 加载时的值；T-TXN / T-JOURNAL —— 存在至少一个非空行，或单据头中页面文档标为「计入脏判断」的字段非空。 |
| UI-BUTTON-051 | MUST | 脏状态下以下动作先弹 C-CONFIRM（标题 `ui.confirm.discard.title`「放弃未保存的更改？」，正文 `ui.confirm.discard.body`，确认按钮「放弃更改」，danger）：`clear` / `cancel` / `new`、T-MASTER 中选择另一条记录、关闭面板。用户取消则一切保持原样。 |
| UI-BUTTON-052 | MUST | 脏状态下的应用内路由跳转（点击 Rail、全局搜索结果、链接）：同样先确认（用 react-router 的 `useBlocker`）。浏览器刷新 / 关闭标签页：注册 `beforeunload`。切换同页 Tab **不**算离开（内容保留，UI-CMP C-TABS 项 10）。 |
| UI-BUTTON-053 | MUST | 脏状态指示：ActionBar 提示区显示 `ui.action.unsaved`（「有未保存的更改」，`--color-text-muted`），优先级见 UI-LAYOUT-073。 |

## 7. 操作后行为（UI-BUTTON-060～069）

| 编号 | 动作 | 成功后 | 失败后 |
|---|---|---|---|
| UI-BUTTON-060 | `post`（单据 / 凭证 / 银行交易） | ①Toast（含单号与关键金额，文案见页面文档）②表单重置为新的空白单据（保留页面文档指明要保留的字段，如日期、币种）③表格 `reset()` ④焦点回到单据头第一个可编辑字段 ⑤相关列表在后台刷新（UI-PERF-005）⑥停留在当前页面与当前 Tab | MessageBar 显示错误；所有录入内容原样保留；焦点不动（UI-KEY-033） |
| UI-BUTTON-061 | `save`（T-MASTER 新建） | Toast；列表刷新并把新记录设为 Current 行（滚动可见）；面板切换为该记录的编辑态；焦点留在面板第一个字段 | MessageBar（面板内）；内容保留 |
| UI-BUTTON-062 | `save`（T-MASTER 编辑） | Toast；列表中该行就地更新；面板保持打开，脏状态清除 | 同上 |
| UI-BUTTON-063 | `saveNew`（T-MASTER） | Toast；列表刷新；面板重置为空白新建态；焦点到面板第一个字段 | 同上 |
| UI-BUTTON-064 | `save`（T-SETTINGS） | Toast；表单以返回值重置基线（脏状态清除）；焦点不动 | MessageBar；内容保留 |
| UI-BUTTON-065 | `delete` / `deactivate` / 移除 | Toast；列表刷新；若被删记录正在面板中打开 → 关闭面板；Current 行落到原位置的下一行 | MessageBar；列表不变 |
| UI-BUTTON-066 | `cancel` / `close`（面板、Dialog） | 关闭；焦点回触发元素 / 列表 Current 行 | — |
| UI-BUTTON-067 | `clear`（录入页） | 表单与表格重置为空白（经 UI-BUTTON-051 确认）；焦点到单据头第一个字段 | — |
| UI-BUTTON-068 | Dialog 主操作 | 关闭 Dialog；Toast；相关数据刷新；焦点回触发元素 | Dialog 内 MessageBar；Dialog 保持打开 |
| UI-BUTTON-069 | 状态变更类（期间关闭、完成对账、工资定稿等） | Toast；当前页面数据刷新并保持滚动位置与 Current 行 | MessageBar |

## 8. 验收

1. 任一页面在其所有状态间切换，ActionBar 截图叠加比对：同名按钮位置重合。
2. 全系统搜索按钮文案：同一动作只有一种写法；不存在「确定 / OK / 提交」。
3. 每个 ActionBar / Dialog 底栏内 `primary` 按钮数 ≤ 1，且在最右。
4. 空表单直接点「过账」：按钮可点，出现校验错误而非无反应。
5. 连续快速按两次 `Ctrl+Enter`：只发出一个请求。
6. §5 表中每个动作都出现 C-CONFIRM，且危险项默认焦点在「取消」；表外动作无确认。
7. 脏状态下点击 Rail 其他页面：出现放弃确认；取消后仍在原页且内容完好。
