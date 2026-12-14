# 会计系统技术验证工程

这是 [ADR](../docs/accounting-system-tech-decisions.md) 第八节第 0 步的验证工程。它只有引擎的最小实现和自动化测试，没有 HTTP 接口和界面。结果见 [RESULTS.md](RESULTS.md)。

这是一个独立的 Go 模块（`acctspike`），不影响仓库根目录的 `simpletask` 模块。

## 运行

```sh
cd spike
go test ./verify/ -count=1 -v
```

- 不需要 Docker，也不需要预装 PostgreSQL。测试会启动一个嵌入式 PostgreSQL 16（端口 54329），首次运行会下载数据库二进制并缓存到用户目录。
- 全部测试约 70 秒。
- `TestSqlcRejectsCrossModuleQuery` 需要 `sqlc` 在 `PATH` 中，否则跳过：
  `CGO_ENABLED=0 go install github.com/sqlc-dev/sqlc/cmd/sqlc@latest`

修改 `modules/ar/queries.sql` 后在 `modules/ar` 目录下执行 `sqlc generate`。

## 结构

```text
engine/
  platform/     InTx 与 Tx、按模块迁移（goose）、事务内入队（river）
  tenancy/      公司表
  audit/        只追加的审计表
  gl/           总账表、触发器、Poster（Post / Reverse）
modules/
  ar/           最小的功能模块：一张发票表，经引擎过账
    sqlc_negative/   故意跨模块的查询，用来证明 sqlc 会拒绝
verify/         验证测试
```

## 测试与 ADR 的对应

| 测试 | 验证的内容 |
|---|---|
| `TestIsolation` | 公司隔离由数据库强制（第三节） |
| `TestDatabaseRefusesBypass` | 绕过 `Poster` 的写入被触发器拒绝；修复模式（2.1、2.2、2.7） |
| `TestPosterBasics` | 过账、幂等重放、冲销、期间关闭 |
| `TestLedgerInvariantsUnderRandomOperations` | 随机操作后试算平衡、余额表与分录一致 |
| `TestConcurrentPosting` | 50 并发：无死锁、凭证号连续（6.1） |
| `TestPostingLatencyAtFixedRate`、`TestSequentialPostingLatency` | 延迟目标（6.3） |
| `TestClosingExcludesPosting` | 关账与过账互斥 |
| `TestModulePostsThroughEngineAtomically` | 功能模块经引擎记账，同事务（4.4） |
| `TestJobQueueWithRLS` | 后台任务与 RLS、`InTx` 共存 |
| `TestMigrationsPerModule` | 每模块独立迁移历史 |
| `TestSqlcRejectsCrossModuleQuery` | sqlc 拦截跨模块查询（第五节第 2 道） |
| `TestAuditInSameTransactionCost`、`TestAuditLogIsAppendOnly` | 同事务审计的代价；审计表只追加（2.5） |
| `TestEveryModuleTableHasForcedRLS` | 每张模块表都配置了强制 RLS（第三节） |
