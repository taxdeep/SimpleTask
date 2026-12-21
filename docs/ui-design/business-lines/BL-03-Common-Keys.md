# BL-03 · 业务线通用文案（`bl.*`）

> **唯一来源**：业务线页面共用的 `bl.*` 文案以本表为准（UI-BL-058）。页面文档中出现的同名 key 表格仅为核对清单；与本表不一致时以本表为准。页面专属文案（`quote.*` `so.*` `po.*` `inv.*` `bill.*` `rcpt.*` `pay.*` `credit.*` `vcredit.*` `paybills.*` `cust.*` `vend.*` `aging.*` `stmt.*` `arhub.*` `aphub.*` `arset.*` `apset.*` 等）在各页面文档中定义。
> 同义 key 已统一（2026-12-20）：`bl.filter.all` / `bl.list.all` → `bl.status.all`；`bl.field.memo` → `bl.memo`；`bl.field.reference` → `bl.reference`；`bl.col.docNo` → `bl.col.number`；`action.more` → `bl.more`；`bl.convert.notAllowed.<state>` → `bl.convert.notAllowed`（带 `{status}` 参数）。

| key | 中文 | English | 首次定义处 |
|---|---|---|---|
| `bl.alloc.amountFromAlloc` | 金额已按本次收（付）款合计自动填入 | Amount filled from the applied total | 本表新增 |
| `bl.alloc.overwrite` | 自动分配将覆盖已输入的金额，继续？ | Auto-apply will replace the amounts you entered. Continue? | 本表新增 |
| `bl.alloc.pickParty` | 选择往来单位后显示可核销的单据 | Pick a contact to see documents to apply | 本表新增 |
| `bl.aside.pickParty` | 选择往来单位后显示其余额与未结单据 | Pick a contact to see its balance and open documents | 本表新增 |
| `bl.aside.toggle` | 显示 / 隐藏侧栏（Ctrl+.） | Show / hide side panel (Ctrl+.) | 本表新增 |
| `bl.col.daysOverdue` | 逾期 | Overdue | pages/P-AR-HUB.md |
| `bl.col.number` | 单号 | Number | pages/P-AR-HUB.md |
| `bl.col.orderTotal` | 订单金额 | Order total | pages/P-AP-HUB.md |
| `bl.col.type` | 类型 | Type | 本表新增 |
| `bl.col.unallocated` | 未核销 | Unapplied | pages/P-AR-HUB.md |
| `bl.col.validUntil` | 有效期至 | Valid until | pages/P-AR-HUB.md |
| `bl.convert.notAllowed` | 来源单据当前状态（{status}）不允许转换 | The source document status ({status}) does not allow conversion | 本表新增 |
| `bl.copy` | 复制 | Copy | pages/P-AR-QUOTE.md |
| `bl.credit.over` | 该客户余额加本单将超出信用额度 {amount} {cur}（不阻止保存） | The customer's balance plus this document exceeds the credit limit by {amount} {cur} (saving is still allowed) | pages/P-AR-ORDER.md |
| `bl.credit.overEstimate` | 按预估总额，本单将超出信用额度 {amount} {cur}（不阻止保存） | At the estimated total this document exceeds the credit limit by {amount} {cur} (saving is still allowed) | 本表新增 |
| `bl.days` | {n} 天 | {n} d | pages/P-AR-HUB.md |
| `bl.delete` | 删除 | Delete | 本表新增 |
| `bl.err.allocExceeds` | 超过该单据的余额 | Exceeds the document balance | 本表新增 |
| `bl.err.allocOverAmount` | 已分配合计超过金额 | Applied total exceeds the amount | 本表新增 |
| `bl.err.conflict` | 该单据已被他人修改，请重新加载 | This document was changed by someone else. Reload it | 本表新增 |
| `bl.err.notFound` | 单据不存在或已被删除 | Document not found or deleted | 本表新增 |
| `bl.err.numberTaken` | 单号已被使用 | Number already in use | 本表新增 |
| `bl.err.partyInactive` | 该往来单位已停用 | This contact is inactive | 本表新增 |
| `bl.err.qtyExceeds` | 超过剩余数量 {n} | Exceeds the remaining quantity {n} | 本表新增 |
| `bl.err.sourceNotFound` | 找不到来源单据，已按空白单据打开 | Source document not found; opened a blank document | 本表新增 |
| `bl.export` | 导出 | Export | pages/P-AR-QUOTE.md |
| `bl.export.csv` | 导出为 CSV | Export to CSV | 本表新增 |
| `bl.export.tooMany` | 结果超过 5,000 条，只导出前 5,000 条 | More than 5,000 rows; only the first 5,000 are exported | 本表新增 |
| `bl.filter.date` | 日期 | Date | pages/P-AR-QUOTE.md |
| `bl.flow.new` | 新建{type} | New {type} | pages/P-AR-HUB.md |
| `bl.flow.open` | 未完成 | open | pages/P-AR-HUB.md |
| `bl.flow.pending` | 待处理 | to handle | pages/P-AR-HUB.md |
| `bl.flow.unallocated` | 未核销 | unapplied | pages/P-AR-HUB.md |
| `bl.flow.unpaid` | 未结清 | unpaid | pages/P-AR-HUB.md |
| `bl.flow.unused` | 未使用 | unused | pages/P-AR-HUB.md |
| `bl.gl.title` | 会计分录 | Journal entry | 本表新增 |
| `bl.gl.view` | 查看会计分录 | View journal entry | 本表新增 |
| `bl.hub.getStarted` | 还没有任何单据。可以从{party}或{doc}开始。 | Nothing here yet. Start with {party} or {doc}. | pages/P-AR-HUB.md |
| `bl.hub.getStarted.doc` | 新建发票 | a new invoice | pages/P-AR-HUB.md |
| `bl.hub.getStarted.party` | 新建客户 | a new customer | pages/P-AR-HUB.md |
| `bl.hub.moreCurrencies` | 另有 {n} 种外币未计入 | {n} other currencies not included | pages/P-AR-HUB.md |
| `bl.hub.new` | 新建 | New | pages/P-AR-HUB.md |
| `bl.hub.viewAll` | 查看全部 | View all | pages/P-AR-HUB.md |
| `bl.list.moreCurrencies` | 另有 {n} 种币种，请按币种筛选 | {n} more currencies; filter by currency | 本表新增 |
| `bl.list.totalFor` | 合计 | Total | 本表新增 |
| `bl.memo` | 备注 | Memo | pages/P-AR-QUOTE.md |
| `bl.method.card` | 银行卡 | Card | 本表新增 |
| `bl.method.cash` | 现金 | Cash | 本表新增 |
| `bl.method.cheque` | 支票 | Cheque | 本表新增 |
| `bl.method.other` | 其他 | Other | 本表新增 |
| `bl.method.transfer` | 转账 | Transfer | 本表新增 |
| `bl.more` | 更多 | More | 本表新增 |
| `bl.overdueDays` | 已逾期 {n} 天 | {n} days overdue | 本表新增 |
| `bl.print` | 打印 | Print | pages/P-AR-QUOTE.md |
| `bl.reference` | 参考号 | Reference | pages/P-AR-QUOTE.md |
| `bl.rel.allocations` | 核销 | Applications | 本表新增 |
| `bl.rel.derived` | 后续单据 | Follow-up documents | 本表新增 |
| `bl.rel.source` | 来源 | Source | 本表新增 |
| `bl.set.col.digits` | 位数 | Digits | pages/P-AR-SETTINGS.md |
| `bl.set.col.example` | 示例 | Example | pages/P-AR-SETTINGS.md |
| `bl.set.col.next` | 下一个号 | Next number | pages/P-AR-SETTINGS.md |
| `bl.set.col.prefix` | 前缀 | Prefix | pages/P-AR-SETTINGS.md |
| `bl.set.col.type` | 单据类型 | Document type | pages/P-AR-SETTINGS.md |
| `bl.set.defaultTax` | 默认税码 | Default tax code | pages/P-AR-SETTINGS.md |
| `bl.set.err.digits` | 位数应为 1～10 的整数 | Digits must be a whole number from 1 to 10 | pages/P-AR-SETTINGS.md |
| `bl.set.err.next` | 下一个号应为 1～999,999,999 的整数 | Next number must be a whole number from 1 to 999,999,999 | pages/P-AR-SETTINGS.md |
| `bl.set.err.prefix` | 前缀最多 10 个字符，只能包含字母、数字和 - _ / . | Prefix: up to 10 letters, digits or - _ / . | pages/P-AR-SETTINGS.md |
| `bl.set.err.terms` | 账期应为 0～365 的整数 | Terms must be a whole number from 0 to 365 | pages/P-AR-SETTINGS.md |
| `bl.set.err.validDays` | 有效天数应为 1～365 的整数 | Days must be a whole number from 1 to 365 | pages/P-AR-SETTINGS.md |
| `bl.set.terms` | 默认账期（天） | Default payment terms (days) | pages/P-AR-SETTINGS.md |
| `bl.set.terms.hint` | 往来单位未设置账期时，到期日 = 单据日期 + 此天数 | When the contact has no terms, due date = document date + this many days | pages/P-AR-SETTINGS.md |
| `bl.set.warn.dupPrefix` | 与其他单据类型的前缀相同，单号可能不易区分 | Same prefix as another document type; numbers may be hard to tell apart | pages/P-AR-SETTINGS.md |
| `bl.source` | 来源： | Source: | 本表新增 |
| `bl.status.all` | 全部 | All | pages/P-AR-QUOTE.md |
| `bl.tax.previewFail` | 税额暂时无法计算，过账时由系统计算 | Tax could not be estimated; it will be calculated on posting | 本表新增 |
| `bl.viewParty` | 查看往来单位 | View contact | 本表新增 |
| `bl.void` | 作废 | Void | 本表新增 |
| `bl.void.hasAlloc` | 已有核销，请先撤销核销或改开贷项通知单 | Has applications; remove them first or issue a credit note | 本表新增 |
| `bl.void.hasAllocErr` | 该单据已有核销，不能作废 | This document has applications and cannot be voided | 本表新增 |
| `bl.void.ok` | 作废 | Void | 本表新增 |
| `bl.void.reason` | 作废原因 | Reason | 本表新增 |
| `bl.void.title` | 作废 {no}？将以原日期生成冲销分录。 | Void {no}? A reversing entry is posted on the original date. | 本表新增 |
