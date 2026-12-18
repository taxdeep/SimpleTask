# 会计系统开发计划

- **日期**：2026-12-15
- **依据**：《会计软件技术决策记录（ADR）》v2（D1–D15）
- **代码位置**：`W:\Coding\Citus\accounting`（独立 module `citus/accounting`）
- **技术栈**：Go 1.23+ / PostgreSQL 16 / pgx+sqlc / goose / river / chi / React 19 + TS

---

## 一、当前进度

| 项 | 状态 | 说明 |
|---|---|---|
| 工程骨架（目录 + 接口契约） | ✅ 完成 | `engine/platform`、`engineapi`、`gl/api`、`currency/api`、`contracts`、`modules/reporting`、`cmd/server` |
| gl 迁移（schema + 约束 + RLS + 触发器） | ✅ 完成 | 0001 建表/RLS，0002 五个触发器（不可变、借贷平衡、可过账科目、期间、统驭科目） |
| `platform.Money` / `InTx` / 重试 | ✅ 完成 | 无 float；`SET LOCAL app.company_id`；40001/40P01 重试 |
| `gl/store` 持久化 | 🔄 90% | 6 个查询全部实现；集成测试 3/4 通过 |
| 过账闭环（Post 落库 + 余额更新） | 🔄 差最后一步 | 见「立即要修」 |
| `gl/store` 集成测试 | 🔄 3/4 | `TestPostBalancedEntry` 因触发器 RLS 问题失败 |
| outbox / audit / identity / tenancy | ⬜ 未开始 | 表已建，服务未写 |
| reporting 报表 | ⬜ 骨架 | 仅接口，未实现查询 |
| 前端 | ⬜ 未开始 | ADR 已定，代码未建 |

### 立即要修（阻塞项）

1. **触发器 RLS 干扰**：`fn_check_balance_on_post` 在 `posted` 状态更新时读不到 lines（RLS 生效导致），报"少于两行"。
   → 给 0002 全部触发器函数加 `SECURITY DEFINER`，让内部一致性校验以 owner 权限读取。
2. 修完重跑 `TEST_DATABASE_URL=... go test ./internal/engine/gl/store/...` 至 4/4。

---

## 二、阶段 0：技术验证（1–2 周，D14）

写业务前必须先打通的四个假设，**任一项不通过先改 ADR**。

| # | 假设 | 通过标准 | 不通过则 |
|---|---|---|---|
| 0.1 | `sqlc` 每模块独立配置 | 引用别的模块 schema 时生成失败 | 改 CI 脚本按 schema 名检查 SQL |
| 0.2 | `river` 与 RLS + `InTx` 共存 | 任务表放无 RLS 的 `platform` schema；入队与业务同事务 | 改用 outbox 自建任务表 |
| 0.3 | `goose` 每模块独立版本表 | 引擎 + 2 模块各自迁移，顺序无关、可重跑 | 改单序列 + 文件名前缀 |
| 0.4 | 期间 `FOR SHARE` + 计数器行锁吞吐 | 同公司 50 并发过账无死锁、无断号 | 调加锁方案并修订 ADR 6.1 |

**产出**：一份结果记录 + 对 ADR 的修订（如有）。

---

## 三、阶段 1：引擎（核心，最重）

交付物是引擎本身 + 第一个功能模块 `reporting`，用于验证引擎接口够用。

### 1.1 平台层

| 任务 | 验收 |
|---|---|
| `platform.InTx` 完善（只读也走 InTx） | 只读查询有 RLS 变量、无行锁 |
| outbox 实现（写 `platform.outbox`） | 业务事务内发布，提交后可见 |
| event_inbox 去重 + 投递轮询 | 至少一次投递、消费幂等 |
| `platform/money` 补齐舍入函数集 | 币种小数位驱动，属性测试 |
| `BlobStore` + 附件元数据 | 哈希寻址、过账后不可移除 |
| 清理任务（2.9 表） | outbox 7 天 / inbox 30 天 / 幂等键 24h |
| 结构化日志 + 请求 ID | 带 company/user/request |
| HTTP 中间件：会话→公司→权限 | 未设公司变量即报错 |

### 1.2 identity / tenancy / audit

| 任务 | 验收 |
|---|---|
| Argon2id + TOTP + 服务端会话 | HttpOnly/Secure/SameSite=Lax；可即时吊销 |
| org / company / user / 成员 / 角色 | 权限点 `模块.资源.动作` 注册 |
| RLS 策略模板 | 新表一行接入 |
| 审计只追加 | 触发器拒 UPDATE/DELETE |

### 1.3 currency（引擎内，D15）

| 任务 | 验收 |
|---|---|
| 币种表 + 小数位 | JPY=0、CAD=2 |
| 汇率只追加 + `Lookup`/`Record` | 缺失/过期返回 `ErrRateMissing`，**不默认 1** |
| 折算 + 舍入 | 尾差进"汇兑舍入"科目 |
| `Convert` 纯函数 | 属性测试覆盖 |

### 1.4 gl 总账（重点）

| 任务 | 验收 |
|---|---|
| `Poster.Post` 完整落库 | 借贷平衡、连续编号、余额更新、outbox 事件同事务 |
| `Poster.Reverse` | 冲销记入冲销日期期间，`reverses_id` 指向原凭证 |
| 提交审核（D9） | `require_approval` 开时制单人不能过自己的账 |
| 期间 `open/locked/closed` + 年结 `closing` | 关闭期拒一切过账 |
| 统驭科目写入限制 | 只有所属模块能过 |
| 期初导入（D10） | 一律经 Poster，`opening` 凭证 + 平衡科目 |
| 批量导入 | 暂存→预检→整批过账，幂等键 `import:<批次>:<行号>` |
| 修复模式（D11） | `app.repair_ticket` 放行 + 审计，禁 `DISABLE TRIGGER` |

### 1.5 reporting

| 任务 | 验收 |
|---|---|
| 试算平衡表 / 资产负债表 / 利润表 / 明细账 | 只经 gl 查询接口取数 |
| 与真实账套核对 | 数字与原系统一致 |

### 阶段 1 验收关口

1. 真实账套：录入→过账→月结→年结→出表，结果一致
2. 属性测试：随机过账/冲销/关账后试算平衡、余额=分录行重算
3. 触发器测试：直连 SQL 改已过账、向关闭期插入、插不平凭证，全部被拒
4. 租户隔离：遍历 OpenAPI 路由，两家公司互相探测零泄漏
5. 并发：50 并发过账无死锁、编号连续
6. 性能：过账 P99 ≤ 200ms；十万行试算平衡 ≤ 1s
7. 审核 / 导入 / 外汇 / 修复模式各自的专项测试

---

## 四、阶段 2：应收应付与税务

| 模块 | 任务 |
|---|---|
| `contacts` | 客户/供应商档案（简单 CRUD） |
| `ar` | 销售发票、收款、账龄；过账调 `glapi.Poster` |
| `ap` | 采购账单、付款、账龄 |
| `tax` | 税码/税率/税额计算；首个实现 **GST/HST**（D8）；策略接口按 `locale` 选 |

**验收**：AR/AP 统驭科目与明细账每晚校验一致；税额与 PDOC 对账一致。

---

## 五、阶段 3：银行对账与外汇

| 模块 | 任务 |
|---|---|
| `banking` | 银行账户、流水导入、对账 |
| `fx` | 自动取汇率（`contracts.RateSource`）、期末重估 + 自动冲回、外汇报表 |

**验收**：重估+冲回净影响为零；一单据开票到结清，各期已实现+未实现=总汇兑差额。

---

## 六、阶段 4：Payroll（不参与验收关口，D3）

- 现 `payroll/` 引擎重构为 `decimal`（去 float64）
- 作为功能模块接入，调 `glapi.Poster` 生成工资凭证
- 修断链：`github.com/imlei/prworks/...` → `citus/...`

---

## 七、前端（与后端并行）

| 任务 | 验收 |
|---|---|
| 外壳：登录/双因素/公司切换/权限守卫/i18n | 中英双语 |
| `shared`：Money(decimal.js)、日期、表格、科目选择器、附件上传 | 禁 `Number()`/`parseFloat` 操作金额 |
| `gl`：科目表、凭证录入、提交审核、冲销、期间管理 | 500 行凭证按键响应 ≤ 50ms |
| 公司启用向导 | 科目导入、期初、预检报告 |
| `reporting` | 四表 + 下钻凭证 |
| 契约 | 类型全由 OpenAPI 生成，CI 校验一致 |

---

## 八、工程纪律（贯穿全程）

| 纪律 | 手段 |
|---|---|
| 模块间只经引擎（D4） | `depguard`：`engine/**` 不 import `modules/**`；`modules/X` 只 import `engine/**` + 别人的 `events` |
| 跨模块不建外键 | 每模块一个 schema；例外仅 `tenancy.companies`/`identity.users` |
| 事务唯一入口（D5） | `platform.Tx` 不暴露 Commit/Rollback |
| 不可变 / 平衡 / 期间 | 数据库触发器兜底 |
| 金额无 float（D2） | lint + review |

---

## 九、近期排期建议（按依赖顺序）

1. **本周**：修触发器 RLS（SECURITY DEFINER）→ 过账 4/4 测试通过 → 实现 `Reverse`
2. **下周**：阶段 0 技术验证（sqlc/river/goose/并发吞吐）
3. **其后**：outbox + audit + identity/tenancy（可跑通"登录→选公司→录凭证→过账"最小闭环）
4. **再后**：currency + 期初导入 + reporting
5. **阶段 1 验收** → 进入 AR/AP

> 工期取决于人力，人力确定后再排具体日期。
