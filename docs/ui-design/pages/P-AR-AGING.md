# P-AR-AGING · 账龄与催收

**必读最小文档集合**：[AI-IMPLEMENTATION-RULES.md](../AI-IMPLEMENTATION-RULES.md) → [business-lines/BL-00-Overview.md](../business-lines/BL-00-Overview.md)（§3、§4、§9、§11）→ [business-lines/BL-01-Backend-Requirements.md](../business-lines/BL-01-Backend-Requirements.md) §2.12、§2.14 → [templates/T-AGING.md](../templates/T-AGING.md)（账龄变体）→ [templates/T-REPORT.md](../templates/T-REPORT.md) → [components/08-business-line.md](../components/08-business-line.md)（C-TIMELINE）→ [components/06-overlays.md](../components/06-overlays.md)（C-DRAWER）→ [09-Accounting-Display.md](../09-Accounting-Display.md) → 本文件。

## 1. Page ID

`P-AR-AGING`。路由 `/c/:id/ar/aging?as_of=&basis=&cur=&q=&overdue=`。阶段 BL-4。对称页：[P-AP-AGING.md](P-AP-AGING.md)。

## 2. 页面名称

账龄与催收（AR aging & collections）。Rail 子项与页面标题新增 key `nav.ar.aging`。

## 3. 当前源文件路径

不适用：现有系统没有账龄或催收功能（现有只有发票列表的余额列）。目标文件：`web/src/pages/aging/AgingPage.tsx`（AR / AP 共用，`kind` 参数）、`AgingTable.tsx`、`AgingDrawerAr.tsx`；催收组件 `web/src/pages/parties/CollectionNotes.tsx`（与 P-AR-CUSTOMER「催收记录」Tab 共用）。API 客户端新增 `getAging(companyID, 'ar', params)`、`getAgingDetail(companyID, 'ar', partyId, params)`、`listCollectionNotes`、`createCollectionNote`、`deleteCollectionNote`（`lib/api.ts`，对应 BL-01 §2.12、§2.14）。

## 4. 继承的页面模板

T-AGING（账龄变体，§1～§2）。

## 5. 使用的公共组件

C-PAGE、C-FILTERBAR、C-DATEPICKER、C-SEGMENTED、C-CURRENCY、C-SEARCHBOX、C-CHECKBOX、C-DATAGRID（树形行）、C-BADGE、C-DRAWER（内嵌形态）、C-TIMELINE、C-FIELD、C-INPUT（多行）、C-MONEY、C-BUTTON、C-ICONBUTTON、C-CONFIRM、C-TOAST、C-TOOLTIP、C-MESSAGEBAR、C-LOADING、C-EMPTY、C-ERROR。

## 6. 页面结构示意图

```
┌ PageHeader：账龄与催收                                       [导出 CSV] [打印]  ┐
├ Toolbar：截止日 [2026-12-20] 依据 (到期日│单据日期) 币种 [CAD] [🔍 客户…] ☐ 只看逾期 ┤
├ MessageBar ─────────────────────────────────────────────────────────────────────┤
├ Body ───────────────────────────────────────────────────────────────────────────┤
│ ┌ 表格 Panel (flex) ─────────────────────────────────────────┐ ┌ 抽屉 480 ─────────┐│
│ │ 客户         │未到期│ 1–30│31–60│61–90│ >90 │ 合计 │未核销│最近收款│ │ ACME Ltd.     [X] ││
│ │ ▸ ACME Ltd.  │2,000 │1,000│     │     │3,000│6,000 │ -500 │11-30  │ │ 合计 6,000 · 逾期 4,000││
│ │ ▾ Beta Corp  │      │  800│     │     │     │  800 │      │12-01  │ │ 打开客户 · 生成对账单 ││
│ │   INV-0120   │      │  800│     │     │     │  800 │      │       │ │ ─ 新增催收记录 ─   ││
│ │   2026-10-20 · 到期 2026-11-19                                     │ │ (电话│邮件│拜访│其他) ││
│ │ …（唯一滚动区）                                                     │ │ 日期 [2026-12-20]   ││
│ │ 合计         │…                                                    │ │ 内容 [2 行        ] ││
│ │ 占比         │40%  │20% …                                          │ │ 承诺日 [   ] 金额[ ]││
│ └────────────────────────────────────────────────────────────────────┘ │      [添加 Ctrl+Enter]││
│                                                                        │ ─ 记录 ─            ││
│                                                                        │ ● 12-18 · ☎ · 张三   ││
│                                                                        │   答应月底付 3,000   ││
│                                                                        └─────────────────────┘│
├ StatusBar：共 42 位客户 · 逾期 9 位 · 截止 2026-12-20              CAD · FY2026 · v  ┤
```

抽屉关闭时表格占满 Body。

## 7. 布局及尺寸

- PageHeader 高 `--page-header-h`；Toolbar 高 `--toolbar-h`，控件顺序与宽度见 §8.1。
- Body：表格 Panel（`padding="none"`, `fill`）+ 抽屉（≥ 1440：内嵌栏，宽 480，与表格间距 `--section-gap`；1280–1439：覆盖层，无遮罩，`--z-drawer`）。抽屉内部纵向滚动；抽屉标题栏高 `--toolbar-h`（名称单行省略 + `X`）。
- 合计行、占比行固定在表格底部（UI-TPL-AGING-005）。
- 抽屉内容自上而下：①摘要行（`--text-sm`：合计、其中逾期，金额 600）②链接行（`aging.openParty`「打开客户」→ `/ar/customers/<id>?tab=notes`；`aging.makeStatement`「生成对账单」→ `/ar/statements?party=<id>&to=<as_of>`）③分隔线 + 小标题 `collect.newTitle` ④新增表单（§8.3，Field `layout="top"`，单列；承诺日与承诺金额并排两列等宽）⑤分隔线 + 小标题 `collect.listTitle` ⑥C-TIMELINE。

## 8. 字段定义表

### 8.1 Toolbar

| 字段名称 | 所属区域 | 顺序 | 控件类型 | 宽度 | 对齐 | 默认值来源 | 必填 | 可编辑 | Tab 序 | 验证规则来源 |
|---|---|---|---|---|---|---|---|---|---|---|
| `aging.asOf` 截止日 | Toolbar | 1 | C-DATEPICKER | md | 左 | `?as_of=`，缺省今天（浏览器本地日期，UI-BL-055） | 是 | 是 | 3 | C-DATEPICKER 项 10；空值 → 恢复为今天 |
| `aging.basis` 依据 | Toolbar | 2 | C-SEGMENTED：`aging.basis.due` 到期日（`due`，默认）/ `aging.basis.date` 单据日期（`date`） | 内容宽 | 左 | `?basis=`，缺省 `due` | 是 | 是 | 4 | 无 |
| `party.currency` 币种 | Toolbar | 3 | C-CURRENCY（必选一种，不可清空） | xs | 左 | `?cur=`，缺省账套本位币 `useCompany().company.BaseCurrency` | 是 | 是 | 5 | C-CURRENCY 项 10 |
| 搜索 | Toolbar | 4 | C-SEARCHBOX，placeholder `aging.searchPh` | 240 | 左 | `?q=` | 否 | 是 | 6 | 无（前端按名称包含匹配过滤已加载行，不请求） |
| `aging.overdueOnly` 只看逾期 | Toolbar | 5 | C-CHECKBOX | 内容宽 | 左 | `?overdue=1` | 否 | 是 | 7 | 无（前端过滤：隐藏 1–30 + 31–60 + 61–90 + >90 = 0 的行） |

前三项变化立即重新请求 `GET /ar/aging`；后两项只过滤。

### 8.2 表格行内

无可编辑字段。

### 8.3 催收记录新增表单（抽屉；P-AR-CUSTOMER「催收记录」Tab 使用同一组件与同一字段表）

| 字段名称 | 所属区域 | 顺序 | 控件类型 | 宽度 | 对齐 | 默认值来源 | 必填 | 可编辑 | Tab 序 | 验证规则来源 |
|---|---|---|---|---|---|---|---|---|---|---|
| `collect.kind` 方式 | 新增表单 | 1 | C-SEGMENTED：`collect.kind.call` 电话（`call`，图标 `Phone`）/ `collect.kind.email` 邮件（`email`，`Mail`）/ `collect.kind.visit` 拜访（`visit`，`MapPin`）/ `collect.kind.other` 其他（`other`，`MessageSquare`） | fill | 左 | `call`；添加成功后保留上次值 | 是 | 是 | 1 | 无 |
| `collect.date` 日期 | 新增表单 | 2 | C-DATEPICKER | md | 左 | 今天；添加成功后保留 | 是 | 是 | 2 | C-DATEPICKER 项 10；空 → `ui.field.required` |
| `collect.content` 内容 | 新增表单 | 3 | C-INPUT 多行（`rows=2`，`maxLength=500`；DD-BL-183） | fill | 左 | `''`；添加成功后清空 | 是 | 是 | 3 | 新增：`trim() === ''` → `collect.err.content` |
| `collect.promiseDate` 承诺付款日 | 新增表单（成对左） | 4 | C-DATEPICKER | fill（半宽） | 左 | 空；添加成功后清空 | 否 | 是 | 4 | 新增：承诺金额非空而本项为空 → `collect.err.promiseDate` |
| `collect.promiseAmount` 承诺金额 | 新增表单（成对右） | 5 | C-MONEY（`maxDecimals=2`，不允许负数与 0；后缀 = 当前币种 `?cur=`；在客户 360 中 = 客户币种） | fill（半宽） | 右 | 空；添加成功后清空 | 否 | 是 | 5 | 新增：填写时须 > 0 → `collect.err.promiseAmount` |

多行内容中 `Enter` 换行；`Ctrl+Enter` = 添加（UI-KEY-001 的局部主操作）。

### 8.4 新增文案

| key | 中文 | English |
|---|---|---|
| `nav.ar.aging` | 账龄与催收 | Aging & collections |
| `aging.asOf` | 截止日 | As of |
| `aging.basis` | 依据 | Based on |
| `aging.basis.due` | 到期日 | Due date |
| `aging.basis.date` | 单据日期 | Document date |
| `aging.searchPh` | 搜索客户 | Search customers |
| `aging.searchPhVendor` | 搜索供应商 | Search vendors |
| `aging.overdueOnly` | 只看逾期 | Overdue only |
| `aging.col.party` | 客户 | Customer |
| `aging.col.current` | 未到期 | Current |
| `aging.col.d1_30` | 1–30 天 | 1–30 days |
| `aging.col.d31_60` | 31–60 天 | 31–60 days |
| `aging.col.d61_90` | 61–90 天 | 61–90 days |
| `aging.col.d90plus` | 90 天以上 | Over 90 days |
| `aging.col.total` | 合计 | Total |
| `aging.col.unallocated` | 未核销 | Unapplied |
| `aging.col.lastReceipt` | 最近收款 | Last receipt |
| `aging.row.total` | 合计 | Total |
| `aging.row.share` | 占比 | Share |
| `aging.child.due` | 到期 {date} | Due {date} |
| `aging.openParty` | 打开客户 | Open customer |
| `aging.makeStatement` | 生成对账单 | Statement |
| `aging.drawer.summary` | 合计 {total} · 其中逾期 {overdue} | Total {total} · overdue {overdue} |
| `aging.status.summary` | 共 {n} 位客户 · 逾期 {m} 位 · 截止 {date} | {n} customers · {m} overdue · as of {date} |
| `aging.empty` | 截止日没有未结单据 | Nothing outstanding as of this date |
| `aging.emptyFiltered` | 没有逾期的客户 | No overdue customers |
| `aging.print.title` | 应收账龄表 | Receivables aging |
| `aging.export.fileName` | 应收账龄_{date}.csv | ar-aging-{date}.csv |
| `collect.newTitle` | 新增催收记录 | Add a note |
| `collect.listTitle` | 记录 | Notes |
| `collect.kind` | 方式 | Method |
| `collect.kind.call` | 电话 | Call |
| `collect.kind.email` | 邮件 | Email |
| `collect.kind.visit` | 拜访 | Visit |
| `collect.kind.other` | 其他 | Other |
| `collect.date` | 日期 | Date |
| `collect.content` | 内容 | Note |
| `collect.promiseDate` | 承诺付款日 | Promised date |
| `collect.promiseAmount` | 承诺金额 | Promised amount |
| `collect.promise` | 承诺 {date} 付 {amount} | Promised {amount} by {date} |
| `collect.add` | 添加 | Add |
| `collect.added` | 已添加催收记录 | Note added |
| `collect.delete` | 删除 | Delete |
| `collect.deleteConfirm` | 删除这条催收记录？ | Delete this note? |
| `collect.empty` | 还没有催收记录 | No notes yet |
| `collect.err.content` | 请填写内容 | Enter a note |
| `collect.err.promiseDate` | 填写承诺金额时须填写承诺付款日 | Enter the promised date |
| `collect.err.promiseAmount` | 承诺金额须大于 0 | Amount must be greater than 0 |

复用现有：`party.currency`、`ui.field.required`、`ui.action.retry`、`ui.error.load`、`common.cancel`。

## 9. 表格列定义表

C-DATAGRID 树形：父行类型 `AgingRow`（BL-01 §2.12 `rows[]`，`rowKey = party_id`），子行类型 `AgingDocRow`（`rowKey = party_id + ':' + doc_id`）。默认排序：合计降序（UI-TPL-AGING-004）。

| 列名称 | 顺序 | 默认宽 | 最小宽 | 最大宽 | 自适应 | 数据类型 | 编辑方式 | 对齐 | 数字格式 | 冻结 | 可见性 |
|---|---|---|---|---|---|---|---|---|---|---|---|
| `aging.col.party` 客户（父行：展开图标 + 名称，停用客户后跟 `status.inactive` 徽标；子行：缩进 24px，单号 link（`mono`）+ 次行 `--text-xs` muted「`YYYY-MM-DD` · `aging.child.due`」） | 1 | — | 220 | — | flex，sortable（`party`） | `text` | 只读 | 左 | UI-ACC-050（子行日期） | 左 | 始终 |
| `aging.col.current` 未到期 | 2 | 128 | 128 | — | 金额自适应，sortable | `money`（0 → 空白） | 只读 | 右 | UI-ACC-001/003 | — | 始终 |
| `aging.col.d1_30` 1–30 天 | 3 | 128 | 128 | — | 金额自适应，sortable | `money` | 只读 | 右 | UI-ACC-001/003 | — | 始终 |
| `aging.col.d31_60` 31–60 天 | 4 | 128 | 128 | — | 金额自适应，sortable | `money` | 只读 | 右 | UI-ACC-001/003 | — | 始终 |
| `aging.col.d61_90` 61–90 天 | 5 | 128 | 128 | — | 金额自适应，sortable | `money`；> 0 → `--color-warning` | 只读 | 右 | UI-ACC-001/003 | — | 始终 |
| `aging.col.d90plus` 90 天以上 | 6 | 128 | 128 | — | 金额自适应，sortable | `money`；> 0 → `--color-error` | 只读 | 右 | UI-ACC-001/003 | — | 始终 |
| `aging.col.total` 合计 | 7 | 128 | 128 | — | 金额自适应，sortable（默认降序） | `money`，600 | 只读 | 右 | UI-ACC-001 | — | 始终 |
| `aging.col.unallocated` 未核销 | 8 | 128 | 128 | — | 金额自适应，sortable | `money`：后端 `unallocated` 以负数显示；子行空白 | 只读 | 右 | UI-ACC-001/002/004 | — | 宽 < 1280 时隐藏 |
| `aging.col.lastReceipt` 最近收款 | 9 | 104 | 104 | 104 | 固定，sortable | `date`（无 → 空白；子行空白） | 只读 | 左 | UI-ACC-050 | — | 宽 < 1280 时隐藏 |

- 子行在父行之下，按到期日升序（`basis=date` 时按单据日期升序）；排序只作用于父行，子行随父行移动。
- 合计行：各金额列求和（只含当前过滤后可见的父行；StatusBar 注明过滤状态）；「最近收款」空白。
- 占比行：区间合计 / 合计列总和，整数百分比（四舍五入），「合计」列显示 100%，「未核销」与「最近收款」空白。合计列总和为 0 时占比行不渲染。
- 搜索或「只看逾期」过滤后，合计与占比按可见行重算（前端 `sumUnits`，BigInt 精确）。

## 10. 按钮定义表

| 按钮 | 位置 | 变体 | 文案 key | 快捷键 | 可用条件 | 确认 | 操作后 |
|---|---|---|---|---|---|---|---|
| 导出 CSV | PageHeader 右 | secondary + `Download` | `bl.export.csv`（T-DOCLIST 页定义的「导出为 CSV」） | — | 数据已加载且非空 | 无 | 下载 `aging.export.fileName`：父行（可见行），列 = 客户、各区间、合计、未核销、最近收款；格式同 UI-TPL-DOCLIST-010 |
| 打印 | PageHeader 右 | secondary + `Printer` | `bl.print`（T-DOC 页定义的「打印」） | `Ctrl+P` | 数据已加载 | 无 | `window.print()`，打印样式见 §12-6（本页不另开打印路由） |
| 展开 / 折叠 | 父行首格 | C-ICONBUTTON `ChevronRight` / `ChevronDown`（16px） | Tooltip `aging.expand`（展开 / Expand）/ `aging.collapse`（折叠 / Collapse） | `→` / `←` / `Enter`（行上） | 始终 | 无 | UI-TPL-AGING-003 |
| 打开抽屉 | 父行 | 双击 / `Ctrl+Enter` | — | `Ctrl+Enter` | 父行 | 无 | UI-TPL-AGING-007 |
| 关闭抽屉 | 抽屉标题栏 | C-ICONBUTTON `X` | `action.close` | `Esc` | 始终 | 新增表单有输入时 UI-BUTTON-051 | 焦点回到原行 |
| 添加 | 抽屉新增表单下 | secondary | `collect.add` | `Ctrl+Enter`（焦点在表单内） | 非提交中 | 无 | `POST /ar/parties/<id>/notes` `{ date, kind, content, promise_date?, promise_amount? }` → 新条目插入时间线顶部，清空内容 / 承诺字段，焦点回内容，Toast `collect.added` |
| 删除记录 | 时间线条目末尾 | link `danger` | `collect.delete` | — | 仅作者本人且创建 ≤ 24 小时（后端返回的 `can_delete`，见 OQ-BL-183） | C-CONFIRM `collect.deleteConfirm`，danger | `DELETE /ar/notes/<nid>` → 移除条目 |
| 打开客户 / 生成对账单 | 抽屉链接行 | link | `aging.openParty` / `aging.makeStatement` | — | 始终 | 新增表单有输入时 UI-BUTTON-051 | 导航（§7） |
| 单号 | 子行 | link | — | 子行上 `Enter` | 始终 | 无 | → `/ar/invoices/<docId>`（或收款 / 贷项详情） |

## 11. Tab 顺序及默认焦点

默认焦点：截止日。Tab：导出 CSV → 打印 → 截止日 → 依据 → 币种 → 搜索 → 只看逾期 → 表格（Current 行）→ 抽屉（打开时：关闭 → 打开客户 → 生成对账单 → 方式 → 日期 → 内容 → 承诺付款日 → 承诺金额 → 添加 → 时间线中的删除 link）。`F6`：Toolbar → 表格 → 抽屉 → PageHeader。

## 12. 用户操作流程

1. 进入：`GET /ar/aging?as_of=<today>&basis=due&currency=<base>` → 父行；默认合计降序；Current 行 = 第一行。
2. 改参数：截止日 / 依据 / 币种 → 重新请求，展开状态清空，抽屉若打开则保持（指向同一客户，其摘要按新数据刷新；客户不在新结果中 → 关闭抽屉）。
3. 查看明细：`→` 展开 → `GET /ar/aging/<partyId>?as_of&basis&currency`（每个客户只请求一次，参数变化后失效）→ 子行。子行 `Enter` → 单据详情；返回时恢复参数（URL）与 Current 行（`sessionStorage['citus.ui.list.P-AR-AGING']`，同 UI-BL-024）。
4. 催收：父行 `Ctrl+Enter` → 抽屉 → `GET /ar/parties/<id>/notes` → 时间线；填写 → `Ctrl+Enter` 添加。
5. 生成对账单：抽屉「生成对账单」→ P-AR-STATEMENT（客户、截止日已带入）。
6. 打印：`Ctrl+P` → 浏览器打印当前页面，`@media print`：隐藏 Rail、TopBar、Toolbar、抽屉、StatusBar；A4 横向（`@page { size: A4 landscape; margin: 12mm }`）；页眉（打印专用，屏幕不显示）：账套名称 · `aging.print.title` · 截止日 · 依据 · 币种；表格全部行（含已展开子行）、合计、占比；表头每页重复。
7. 导出 CSV：§10。

## 13. 不同业务状态下的页面表现

| 状态 | 表现 |
|---|---|
| 客户只有未核销收款、无未结发票 | 父行各区间空白、合计空白（0）、未核销为负数；「只看逾期」时隐藏 |
| 客户已停用但仍有余额 | 父行显示，名称后 `status.inactive` 徽标，整行不 muted（余额仍需催收） |
| 有承诺付款记录 | 时间线该条第三行 `collect.promise`（`--color-primary`）；承诺日 < 今天且仍有逾期时该行文字改为 `--color-warning` |
| 截止日早于所有单据 | 空态 `aging.empty` |
| 截止日在未来 | 允许；后端按该日计算（逾期天数可能变大） |

## 14. 加载、空数据及异常状态

同 T-AGING §7，另：抽屉时间线加载 C-TIMELINE skeleton 3 条；时间线加载失败 → 抽屉内 C-ERROR 行内 + 重试（新增表单仍可用）；添加失败 → 表单上方 C-MESSAGEBAR `error`，输入保留；「只看逾期」后为空 → `aging.emptyFiltered`。

## 15. 不同窗口尺寸下的表现

| 视口宽 | 表现 |
|---|---|
| ≥ 1440 | 抽屉内嵌（表格栏收窄，最小 720；不足时表格横向滚动，首列固定） |
| 1280–1439 | 抽屉为覆盖层 |
| 1024–1279 | 「未核销」「最近收款」列隐藏；Toolbar 中「只看逾期」进入「更多筛选」C-MENU；抽屉覆盖层 |

## 16. 与其他页面的一致性要求

- 与 P-AP-AGING 同一组件（`kind`）；差异见 P-AP-AGING §16。
- 催收表单与时间线与 P-AR-CUSTOMER「催收记录」Tab 为同一组件 `CollectionNotes`（字段表以本页 §8.3 为准）。
- 区间颜色（61–90 warning、>90 error）与 T-HUB 待办表「逾期天数」配色一致（> 60 天 error 是 T-HUB 的阈值；本页按区间着色，二者不冲突）。
- 金额、零值、负数格式遵守 09。

## 17. 必须保留的现有功能

不适用：现有系统没有账龄与催收页面，本页为新增。

## 18. 禁止修改的内容

- 账龄区间的计算（区间划分、逾期天数、未核销金额）**只由后端计算**（BL-01 §2.12）；前端 MUST NOT 根据发票列表自行分桶。前端只做可见行的求和与占比。
- 不得修改单据状态；不得在本页登记收款（收款入口在 P-AR-RECEIPT / 客户 360）。
- 不提供邮件发送、催款函生成、自动催收（OQ-BL-03）。
- 现有 i18n key 的译文。

## 19. 验收标准

1. T-AGING §2 规则 UI-TPL-AGING-001～008 全部通过。
2. 改截止日后各区间金额与后端返回一致；前端合计 = 各父行之和（逐分精确，含 4 位小数输入的四舍五入规则 UI-ACC-006）。
3. 键盘：`↓` 到某客户 → `→` 展开 → `↓` 到某发票 → `Enter` 打开详情 → `Alt+←` 返回，展开状态以外的参数与 Current 行恢复。
4. `Ctrl+Enter` 打开抽屉，输入内容后 `Ctrl+Enter` 添加，新条目出现在顶部，焦点回到内容框；`Esc` 关闭抽屉，焦点回到原行。
5. 填承诺金额不填承诺日 → 显示 `collect.err.promiseDate`，不发请求。
6. 打印预览为 A4 横向，含页眉、已展开子行、合计与占比；Rail 与抽屉不出现。
7. 1366×768：抽屉为覆盖层，表格不出现页面级滚动条。
8. EN 界面无中文残留。

## 本页登记

| 编号 | 类型 | 内容 |
|---|---|---|
| DD-BL-183 | 决策 | 催收记录的「内容」使用 C-INPUT 多行（`rows=2`，≤ 500）；扩展 DD-050 的多行字段清单 |
| DD-BL-184 | 决策 | 账龄的打印直接打印当前页面（`@media print`），不设打印路由；与单据打印（T-DOC §10 打印路由）不同，因为账龄表的内容取决于当前展开状态 |
| E-BL-181 | 例外 | 偏离 C-DRAWER「禁止用途：编辑表单」：账龄抽屉内含催收新增表单（与 BL-00 已登记的 E-BL-04 为同一事项，此处记录页面级细节：表单只有新增，不编辑既有记录） |
| OQ-BL-183 | 待确认 | 催收记录接口（BL-01 §2.14）需返回 `id` `created_at` `author_id` 及 `can_delete`（或前端据 `author_id` 与当前用户、`created_at` 计算）。本期处理：以后端返回的 `can_delete` 为准；后端未返回时不渲染删除 link |
