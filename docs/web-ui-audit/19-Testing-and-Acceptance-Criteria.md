# 19 测试与验收标准

> 每条问题自己的验收标准在 [17 问题清单](17-Issue-Register.md)。本章是跨问题的测试方法、固定用例和发布门槛。

## 1. 测试环境

| 项 | 要求 |
|---|---|
| 服务器 | 独立进程、独立数据库。**不得用正式账套测试。** `npm run dev` 默认连本机 8081 端口的后端；用 `VITE_API_PORT` 换端口，用 `VITE_API_TARGET` 换服务器，**不要指向正式服务器** |
| 数据 | 至少 300 客户、2,000 张发票、1,000 张账单、1,200 笔收款、5,000 张凭证、600 笔银行交易；一个外币；一个带税码的账套；三种角色账号（owner、accountant、viewer） |
| 前端 | 生产构建（`npm run build`），由 Go 服务提供 |
| 浏览器 | Chrome、Edge 必测；Firefox 与 Safari 在阶段 8、12 补测 |

## 2. 测试分层

| 层 | 工具（不新增依赖） | 覆盖 |
|---|---|---|
| Go 单元与集成 | 现有 `go test ./...` | 防重、并发、金额、取整、权限 |
| 前端纯函数 | `node --test`（Node 自带） | `parseMoney`、`pasteGrid`、格式化。运行：在 `web/` 下 `npm test` |
| 浏览器 | Chrome DevTools 协议脚本，放 `web/tools/` | §3、§5 |
| 无障碍 | axe-core，以临时脚本方式运行，不写入 `package.json` | 26 个页面 |
| 人工 | 本章清单 | 打印版式、中文输入法、屏幕阅读器 |

## 3. 故障与并发用例

做法：在浏览器协议层让请求到达服务器后再丢弃响应（不是断网），才能重现“已入账但用户不知道”。

### 3.1 网络与会话

| 编号 | 步骤 | 期望 | 当前结果 |
|---|---|---|---|
| F-01 | 发票：响应丢失 → 再点过账 | 只有一张发票，显示原单据 | 通过（v0.38）；原先提示刷新重试 |
| F-02 | 收款、付款、贷项、支票：同 F-01 | 同上 | 通过（v0.38）；原先失败 |
| F-03 | 银行批量三行：第二行响应丢失 → 再点 | 三行各一笔 | 通过（v0.38）；原先重复 |
| F-04 | 银行拆分、转账：响应丢失 → 再点 | 各一笔 | 通过（v0.38）；原先重复 |
| F-05 | 凭证：响应丢失 → 再点 | 一张，跳到详情 | 通过 |
| F-06 | 核销 40.00：响应丢失 → 再点 | 已核销 40.00 | 通过（v0.38）；原先 80.00 |
| F-07 | 录入到一半会话失效 → 过账 → 重新登录 | 内容仍在，可继续过账 | 通过（v0.39）：五行凭证，登录后过账一次；原先内容丢失 |
| F-08 | 断网时过账 | 中文提示，内容保留 | 通过（v0.38）；v0.39 起分清断网、超时、连不上 |
| F-09 | `/api/me` 返回 500 | 显示连接错误与重试 | 通过（v0.39）：重试后回到原页面；原先显示登录页 |
| F-10 | 税额预览返回 500 → 过账 | 阻止过账 | **失败**：可过账 |
| F-11 | 报表换期间时返回 500 | 不显示旧数字，不能导出 | 通过（v0.38） |
| F-12 | 对账页快速切换账户，前一个响应晚到 | 标题与内容属于同一账户 | 通过（v0.38） |

### 3.2 多人

| 编号 | 步骤 | 期望 | 当前结果 |
|---|---|---|---|
| M-01 | 并行把一笔收款核销到两张发票，各为全额，重复 20 组 | 每组恰好一个成功 | 通过（v0.38），改为确定性并发测试；原先 12 组中 6 组都成功 |
| M-02 | 并行用三笔收款核销同一张发票 | 不超过发票余额 | 通过 |
| M-03 | 甲、乙打开同一客户，先后保存不同字段 | 后者收到冲突提示，输入保留 | 通过（v0.40）：客户、科目、银行账户、税码、公司资料、编号规则各测一遍；原先直接覆盖 |
| M-04 | 两人同时建同一期间的常规工资单并定稿 | 第二张须明确确认 | 通过（v0.40）：建单提示，定稿再确认一次；并发建单只有一张成功 |
| M-05 | 定稿前另一人改了明细 | 定稿被拒，显示新数字 | 通过（v0.40）：改税务资料后定稿，没有过账，回到核对步骤 |
| M-06 | 唯一所有者把自己改为只读 | 被拒 | 通过（v0.38） |
| M-07 | 只读账号逐页打开 | 没有任何写操作按钮 | **失败**：8 个以上页面 |
| M-08 | 一人切换语言，另一人刷新 | 不受影响 | 通过（v0.40）：只改当前浏览器，公司设置不变 |

## 4. 金额解析与粘贴

`parseMoney` 样例（`digits = 2`）：

| 输入 | 期望 | 输入 | 期望 |
|---|---|---|---|
| `100` | 100.00 | `(500)`，允许负数 | -500.00 |
| `1,250.50` | 1250.50 | `(500)`，不允许负数 | 错误 negative |
| `$1,250.50` | 1250.50 | `(1+2)*3` | 9.00 |
| ` 1250.5 ` | 1250.50 | `12abc` | 错误 invalid |
| `.5` | 0.50 | `1.2.3` | 错误 invalid |
| `1200/12` | 100.00 | `10/0` | 错误 invalid |
| `=(50+25)*2` | 150.00 | 空 | 错误 empty |
| `100/3` | 33.33 | `0` | 0.00 |
| `1.005` | 1.01 | `-0.005` | -0.01 |
| `0.1+0.2` | 0.30 | `12345678901234` | 错误 too_large |

粘贴样例（四个录入表格都要跑）：科目写作 `6000`、`6000 Expenses`、`Expenses` 都能识别；日期 `2026-12-25`、`2026/12/5` 识别，`12/5/2026` 标为未识别而不猜；金额 `$1,200.00`、`(35.00)`；空行忽略；未识别的格保留原文、标红，并报告“粘贴 n 行，m 格未识别”。

**银行批量六行**：`1200/12`、`$500`、`(500)`、`1,250.50`、未选科目的 44.00、`12abc`。期望：一笔也不入账，指出第 3、5、6 行。v0.38 通过；原先三笔入账，其余三行消失。

## 5. 键盘矩阵

在发票、凭证、支票、银行批量四个表格上各执行一次：

| 按键 | 期望 | 当前 |
|---|---|---|
| 打开页面 | 焦点在第一个字段 | 直接打开网址时在 BODY |
| Enter | 下一行第一格；末行追加一行 | 凭证通过，其余未逐页测试 |
| Tab，末格 | 离开表格到下一个控件 | **失败**：停在原格 |
| Shift+Tab，首格 | 到表格前一个控件 | **失败** |
| ↑ / ↓ | 同列移动 | 代码支持，未逐页测试 |
| Ctrl+Enter | 过账 | 银行表格没有 |
| Ctrl+Shift+Enter | 过账并新建，焦点回首字段，日期保留 | 凭证：焦点丢失 |
| Esc | 关闭下拉；不清空表单 | 代码支持，未逐页测试 |
| 中文输入法组字中按 Enter | 只确认候选字 | 未逐页测试 |
| Ctrl+K | 打开全局搜索 | 通过 |

“当前”一栏是基线 v0.37 的记录。

**v0.42 的比对**：发票、账单、凭证、支票、银行批量五处，用同一脚本在 v0.41 与 v0.42 上各执行一遍，结果一致。唯一的差别是有意的：输入法组字时按 Enter 只确认候选字，不再跳到下一行。

凭证基准：两行、一借一贷，从首字段到过账完成 **14 次按键**（科目与金额字符计入）。改动后不得增加。

## 6. 上线前检查现有数据（只读）

阶段 0 上线前，在**备份库或正式库的只读事务**中执行一次。已在测试库验证：第一条准确找出并发试验造成的 6 笔超额核销。需要能绕过行级安全的数据库角色；普通应用角色须按账套设置 `app.company_id` 后逐个执行。

```sql
BEGIN TRANSACTION READ ONLY;

-- 1. 超额核销（WEB-006、WEB-013）：结果应为空
SELECT 'ar.receipt' AS kind, p.company_id, p.payment_no AS no, p.amount, sum(a.amount) AS allocated
  FROM ar.payments p JOIN ar.payment_allocations a ON a.payment_id = p.id
 GROUP BY p.id HAVING sum(a.amount) > p.amount
UNION ALL
SELECT 'ar.credit', c.company_id, c.credit_no, c.total, sum(a.amount)
  FROM ar.credits c JOIN ar.credit_allocations a ON a.credit_id = c.id
 GROUP BY c.id HAVING sum(a.amount) > c.total
UNION ALL
SELECT 'ap.payment', p.company_id, p.payment_no, p.amount, sum(a.amount)
  FROM ap.payments p JOIN ap.payment_allocations a ON a.payment_id = p.id
 GROUP BY p.id HAVING sum(a.amount) > p.amount
UNION ALL
SELECT 'ap.credit', c.company_id, c.credit_no, c.total, sum(a.amount)
  FROM ap.credits c JOIN ap.credit_allocations a ON a.credit_id = c.id
 GROUP BY c.id HAVING sum(a.amount) > c.total;

-- 2. 疑似重复的银行交易（WEB-004）：半小时内同账户、同日、同额、同说明
SELECT company_id, account_id, tx_date, amount, description, count(*) AS n,
       min(created_at) AS first_at, max(created_at) AS last_at
  FROM bank.transactions WHERE status = 'posted'
 GROUP BY 1, 2, 3, 4, 5
HAVING count(*) > 1 AND max(created_at) - min(created_at) < interval '30 minutes';

-- 3. 疑似重复的发票与账单（WEB-005）
SELECT company_id, contact_id, issue_date, total, count(*) AS n, array_agg(invoice_no) AS nos
  FROM ar.invoices WHERE status <> 'void'
 GROUP BY 1, 2, 3, 4
HAVING count(*) > 1 AND max(created_at) - min(created_at) < interval '30 minutes';
SELECT company_id, vendor_id, bill_date, total, count(*) AS n, array_agg(bill_no) AS nos
  FROM ap.bills WHERE status <> 'void'
 GROUP BY 1, 2, 3, 4
HAVING count(*) > 1 AND max(created_at) - min(created_at) < interval '30 minutes';

-- 4. 期初余额为 0 的银行账户（WEB-003）：逐个与用户核对是否本应有期初
SELECT company_id, name, currency, created_at FROM bank.accounts WHERE opening_balance = 0;

-- 5. 期间重叠的常规工资单（WEB-037）
SELECT x.company_id, x.period_start, x.period_end, x.id AS run_a, y.id AS run_b, x.status, y.status
  FROM payroll.runs x
  JOIN payroll.runs y ON y.company_id = x.company_id AND y.id > x.id AND y.pay_frequency = x.pay_frequency
   AND daterange(x.period_start, x.period_end, '[]') && daterange(y.period_start, y.period_end, '[]')
 WHERE x.run_type = 'regular' AND y.run_type = 'regular';

-- 6. 没有所有者的账套（WEB-007）
SELECT c.name FROM tenancy.companies c
 WHERE NOT EXISTS (SELECT 1 FROM tenancy.company_members m WHERE m.company_id = c.id AND m.role = 'owner');

ROLLBACK;
```

第 2、3 条只是线索：同一天确实可能有两笔相同金额，须人工核对。

## 7. 会计回归

每次改动过账路径（阶段 0、5、10）前后，用同一份测试库：

1. 导出全部账户的试算表、利润表、资产负债表，改动前后**逐项相同**。
2. 应收、应付明细合计等于控制科目余额。
3. 银行登记簿期末余额等于对应科目余额。
4. 每张凭证借贷相等（本位币与原币）。
5. 新规则用手工算例核对，算例写进 Go 测试。
6. 对账已完成的账单，其已勾选行不变。

## 8. 视觉与响应式

- 32 个地址 × 5 个视口（1920×1080、1440×900、1280×720、1152×720、1024×768）截图，改动前后比对。
- 没有整页横向滚动；没有重叠、裁切；阶段 8 之后录入表格没有横向滚动。
- 打印：发票、支票、T4、四种报表各打印预览一次，与改动前比对。

### 阶段 1（v0.41）的结果

| 检查 | 结果 |
|---|---|
| 71 个页面和状态，1440 与 1024 宽，改动前后截图 | 没有页面变宽；高度变化不超过 9px，来自表头 11 → 12px |
| 文字对比度、控件边框 | 低于标准的为 0（禁用除外） |
| 支票、T4 打印画面 | 与 v0.40 逐像素相同 |
| 危险动作默认与悬停的颜色 | 9 类按钮都是 `--color-error` |
| 打印对话框里的下拉 | 选项全部可点 |
| 减少动态效果 | 滚动直接到位，对话框能打开和关闭 |
| 语言键迁移、禁用站点存储 | 语言保留；58 个页面都能打开 |

### 阶段 2（v0.42）的结果

| 检查 | 结果 |
|---|---|
| 搜索框：中间插字、连续输入、中文组字、后退 | 光标不动；连续输入只发 1 次列表请求；组字不被打断；后退恢复 |
| 下拉与菜单：鼠标点选、点外面、Esc | 选项都能点；关闭后焦点回到按钮 |
| 工资与申报的确认框 | 取消不发请求；正文写明对象 |
| 无效日期 | 各录入页拦住保存并指出 |
| 某个页面渲染出错 | 侧栏与顶栏可用；换页恢复 |
| 控件高度 | 输入框、下拉、日期、按钮都是 28px；例外为卡片、拖放区、分节标题和日期框内的图标 |
| 支票、T4、工资单、T4 对数、全部报表的打印画面 | 与 v0.41 逐像素相同 |
| axe | 打开的日历 0 违规；其余页面没有新增违规，剩下的属于阶段 3、4、11 |
| `npm test`、类型检查、后端回归 | 14 个前端测试、28 个后端包通过；备份测试按惯例跳过 |

## 9. 性能门槛

用 [13 章](13-Performance-Audit.md) 的方法与数据量重测，结果不得差于该章 §7 的“现状”；阶段 11 之后须达到“目标”。

## 10. 发布门槛

每个版本发布前全部满足：

| # | 门槛 |
|---|---|
| 1 | `go vet`、`go test ./...`、`npm run build` 通过；阶段 2 之后加 `npm test` |
| 2 | 本版本涉及的 F、M 用例全部通过 |
| 3 | 涉及过账时 §7 全部通过 |
| 4 | axe 的 critical、serious 数量不增加；阶段 11 之后为 0 |
| 5 | 改动页面的中英文界面各看一遍 |
| 6 | 部署前备份数据库；部署后核对版本号、校验和、数据条数 |
| 7 | 17 章对应问题已标注状态 |
| 8 | 涉及决定变更的，已同步 `docs/ui-design/14-Design-Decisions.md` |
