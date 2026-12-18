# 会计期间与年结结转

> 补上 ADR 阶段 1 第 7 项的核心缺口：**期间状态机**（开放 → 锁定 → 关闭）与**年结结转**。
> 数据库触发器早已强制"向关闭/锁定期间过账会被拒绝"，但**没有任何 API 能改变期间状态**，
> 也没有年结结转。没有这两项，"月结、年结、出表"无法完成。

---

## 1. 期间状态机

### 状态流转

```
open ──→ locked ──→ closed
  │          │          │
  │  可过账    │  只允许 adjusting  完全禁止过账
  └───────────┴──────────┴── 只能前进，不能回退
```

- `open`：正常过账
- `locked`：月结进行中，只允许 `adjusting` 类型的调整凭证
- `closed`：完全禁止过账

**只能前进一步**，不能跳级、不能回退。数据库层已有触发器兜底
（`gl.fn_check_period_open`），应用层再校验一次并返回明确错误。

### 接口

| 方法 | 路径 | 说明 |
|---|---|---|
| `GET` | `/api/c/{id}/gl/periods` | 全部期间，按财年、期间号排序 |
| `PUT` | `/api/c/{id}/gl/periods/{periodID}/status` | 前进一步（body: `{"status":"locked"}`） |

### 实现要点

`SetPeriodStatus` 先 `SELECT ... FOR UPDATE` 读当前状态，避免并发跳变；
状态推进必须是 `rank(new) == rank(cur) + 1`，否则拒绝。

---

## 2. 年结结转

### 接口

| 方法 | 路径 | 说明 |
|---|---|---|
| `POST` | `/api/c/{id}/gl/periods/year-end-close?fiscal_year=YYYY` | 结转并关闭全年期间 |

### 逻辑

1. 取该年度**最后一个期间**（结转凭证的落点，必须仍为 open）。
2. 读出全部 `income` / `expense` 科目的净额（`debit_total - credit_total`）：
   - 收入科目通常贷方余额（net < 0）→ 用**借方**冲平
   - 费用科目通常借方余额（net > 0）→ 用**贷方**冲平
3. `3200` 留存收益（或第一个 equity 科目）作为平衡行吸收差额。
4. 过账为一条 `closing` 类型凭证（复用 `Service.Post`，含借贷平衡校验、幂等键
   `gl:year-end:<年>`）。
5. 把该年度**全部期间**推进到 `closed`（open → locked → closed，已推进的跳过）。

幂等：该年收入费用已平衡时，无行可结转，返回空凭证、不产生分录。

### 为什么用 `closing` 类型

`gl_entry_type` 已有 `closing` 值，触发器只按期间状态判断，不阻碍结转。
结转后期间全部关闭，后续过账被数据库触发器拒绝——这正是"月结/年结"要的效果。

### 多币种（本位币非 CAD 的公司）

年结与月结的凭证币种**都不是硬编码**，而是公司的**功能货币（本位币）**：

1. `Service.YearEndClose` 先调 `store.BaseCurrency` 读 `tenancy.companies.base_currency`
   （同库、同 `InTx`、RLS `SELECT USING (true)` 已放行）。
2. `gl.balances` 的金额列存的是**折算后的本位币金额**（`Post` 里
   `BalanceDelta{Currency: l.Currency, Debit: l.BaseDebit}`：`l.Currency` 是行币种，
   `l.BaseDebit` 是折算后的本位币），因此 `YearEndRows` 跨币种求和直接得到本位币净额，
   年结时**无需再做任何汇率折算**。
3. closing 凭证的每一行 `Currency` 设为本位币、`Rate = 1`，`BaseDebit/BaseCredit`
   等于金额本身——符合 ADR D15「汇率在过账时固定」。

因此 USD 本位币公司年结出的凭证行币种是 USD，EUR 公司是 EUR，以此类推。

---

## 3. 月结（MonthlyClose）

单个期间的月结：把**该期间**的收入/费用结转到 **3100 本年利润**，过账一条 `closing`
凭证，然后**锁定**该期间（此后只允许 `adjusting` 凭证）。与年结的区别：

| | 月结 | 年结 |
|---|---|---|
| 范围 | 单个期间 | 整个财年 |
| 取数 | `PeriodIncomeRows`（按 `period_id`） | `YearEndRows`（按 `fiscal_year`） |
| 结转目标 | **3100 Current Year Earnings** | **3200 Retained Earnings** |
| 结束状态 | `locked`（只允许 adjusting） | `closed`（完全禁止过账） |
| 幂等键 | `gl:month-end:<年>:<月>` | `gl:year-end:<年>` |
| 重复执行 | 期间已 locked，被拒绝 | 该年 P&L 已结平，无行可结转 |

月结**只锁定不关闭**，所以后续仍可补 adjusting 凭证；期间已锁定再月月结会被拒绝。
该月 P&L 已结平（无行）时只锁定、不产生凭证。

`Service.MonthlyClose` 与 `YearEndClose` 共用 `buildClosingLines`，币种取自公司本位币
（见「多币种」一节）。

### 两级结转（P&L 分开控制）

月结与年结**各自结转到不同的权益科目**，因此资产负债表能区分「本年利润」与
「上年留存」：

- **月结** → `3100 Current Year Earnings`：每月把该月 P&L 结平到这里，年中资产负债表
  上 3100 显示**本年累计利润**。
- **年结** → `3200 Retained Earnings`：把 3100（本年累计）**加上**尚未月结的收入/费用
  一并结转到 3200，此时 3100 归零，3200 成为最终归宿（含上年留存 + 本年净利）。

**不重复结转**：月结把 `income/expense` 冲平进 3100 后，年结的 `YearEndRows` 只查
剩余非零的 `income/expense`（已月结的为 0，不重复）**并额外查 3100 的年度余额**作为
一行，所以年结恰好把「月结已进 3100 的部分 + 尚未月结的部分」全部收进 3200。

默认科目表含 `3100 Current Year Earnings` 与 `3200 Retained Earnings`（见 provision.go）；
两者都存在时用精确代码，缺一个时回退到第一个 `equity` 科目（`equityTargets`）。

---

## 4. 前端

`/c/:id/periods`（导航「🗓️ 期间」）：

- 顶部「年结结转」按钮，附说明文字
- 期间表：财年、期间号、起止、状态徽章（开放=绿 / 锁定=黄 / 关闭=灰）
- 每行操作：
  - **开放**期间：显示「月结」+「锁定」两个按钮
  - **锁定**期间：显示「关闭」按钮
  - **关闭**期间：无按钮
- 「月结」只对该期间做 P&L 结转并锁定；「锁定」只改状态不结转；「关闭」为最终关闭

---

## 5. 验证

**集成测试**（真实 PostgreSQL，服务器）：

```
TestPeriodStatusTransition  12 个期间；open→locked→closed 通过；closed→open 被拒  ✅
TestYearEndClose            本位币 USD：过账 USD 销售 500 → 年结 →
                            生成结转凭证且行币种为 USD（非硬编码 CAD）→ 12 期间全 closed ✅
TestMonthlyClose            过账 CAD 300（P1）→ 月结 P1 → 生成月结凭证 →
                            P1 变为 locked（仅 adjusting）且 P2 保持 open        ✅
```

`go test ./internal/...` 全部 11 个包通过。

**服务器实测**（`http://192.168.2.97:8081`）：

```
Demo Books（CAD）：期间列表 12 个 → 锁定 P1 → 关闭 P1 → closed→open 被拒(422) ✅
Demo Books（CAD）：年结 2026 → 凭证 #32，12 期间全 closed                   ✅
USD Test Books（USD，新建）：过账 USD 销售 500 → 年结 → 凭证 #2            ✅
USD Test Books：closing 凭证行币种 = USD（直接查 gl.journal_lines 确认）      ✅
USD Test Books：Sales 结平 D=500/C=500，3200 吸收 C=500，12 期间全 closed   ✅
EUR Verify Books（EUR）：过账 EUR 销售 800 → 月结 P1 → 凭证 #2              ✅
EUR Verify Books：月结凭证行币种 = EUR；P1 locked / P2 open                 ✅
EUR Verify Books：月结后 4000 结平、3200 吸收 C=800                        ✅
```

**混合凭证验证**（Mixed Books，CAD：AR 发票 + AP 账单 + 手工凭证）：

收入/费用行由不同模块产生，全部被两级结转覆盖，**无漏结转**。`YearEndRows` 只结
`type IN ('income','expense')` 的行；资产/负债（含税额 1300/2200、现金、AR/AP 控制科目）
不进 P&L，**不结转**——这是正确的。

```
Mixed Books：AR 收入 1000（P1）+ AP 费用 400（P1）+ 手工收入 250（P2）
月结 P1 → 凭证 #5；月结 P2 → 凭证 #6；年结 2026 → 凭证 #7                  ✅
4000 Sales      D=2250 / C=2250（结平）                                     ✅
6000 Expenses   D=400  / C=400 （结平）                                      ✅
3100 CurrYrEarn D=1850 / C=1850（结平，月结已归零）                          ✅
3200 Retained   C=1850（= 收入 2250 − 费用 400，全年净利）                    ✅
1000 Cash / 1200 AR / 2100 AP：未结平（资产/负债不进 P&L，正确）             ✅
1300 / 2200（税额）：D=C=0（资产/负债，不结转，正确）                         ✅
```

净利率对账：2250 − 400 = **1850** = 3200 的 credit，完全吻合。

**旧公司兼容**：Demo Books（仅 3200，无 3100）年结 → 4000/5100/6000 全结平，3200 吸收
C=5822（旧版单科目行为，不回归）。

**前端**（无头 Chrome）：`/periods` 无 JS 异常；开放期间显示「月结」「锁定」，
锁定期间显示「关闭」，关闭期间无按钮；导航含「🗓️ 期间」。

---

## 6. 已知限制

- 月结/年结都不生成下一年度的期初凭证（`opening` 类型），那属于公司启用流程（7a）。
- 月结**只锁定**不关闭，后续仍可补 `adjusting` 凭证；要完全封死需再执行「关闭」。
- 结转到 3200 只依赖科目表里存在任意 `equity` 科目；默认科目表已含 `3200 Retained
  Earnings`（见 provision.go），所以新公司从创建起即可年结/月结。
