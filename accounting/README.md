# Accounting 会计系统（骨架）

按《Go + TS 会计软件技术规划》v2 与《会计软件技术决策记录（ADR）》搭建的可编译骨干。

**模块**：`citus/accounting`（独立于现有 Citus 的 `citus` module）。

## 结构

```
cmd/server/                   入口：装配引擎 + 模块，启动 HTTP
internal/
  engine/                     核心引擎（不 import 任何功能模块）
    platform/                 事务入口 InTx / Tx、money、事件、HTTP 中间件契约
      migrations/             platform schema（audit/outbox/attachments/sessions）
    currency/api/             币种、汇率表、折算接口（ADR D15）
    currency/migrations/      汇率表 DDL（只追加）
    gl/api/                   glapi.Poster / Accounts / Periods（功能模块唯一可 import 的 gl 包）
    gl/domain/                总账领域纯函数（借贷平衡、行侧校验）
    gl/service/               过账服务（应用层校验 + 委托 store）
    gl/migrations/            gl schema + RLS + 触发器（0001/0002）
    contracts/                扩展点：TaxCalculator / RateSource
    engineapi/                功能模块依赖的能力面 + Module/Registrar 契约
    engine.go / engine_access.go  引擎聚合：InTx / GL / Currency / Tax / RateSource
  modules/
    reporting/                第一个功能模块（验证引擎接口够用）
      migrations/
```

## 接口契约（模块间只经引擎）

- `engineapi.Engine`：功能模块拿到的能力面（InTx / Outbox / GL / Currency / Tax / RateSource）。
- `engineapi.Module` + `engineapi.Registrar`：模块注册（Name/Migrations/Permissions/Register），
  含 `Provide`/`Require` 扩展点，启动时校验缺失依赖。
- `glapi.Poster`：`Post` / `Reverse`，过账唯一入口（含期初余额导入，ADR D10）。
- `currencyapi.Rates`：`Lookup` / `Record`，缺汇率拒绝过账（ADR D15）。
- `contracts.TaxCalculator` / `contracts.RateSource`：扩展点，由 tax / fx 模块实现。

## 关键设计（见 ADR）

- **D2 不用浮点数**：`platform.Money` 封装 `shopspring/decimal`；舍入只在此处（`RoundToMinorUnits`）。
- **D5 事务唯一入口**：服务层调 `Engine.InTx(ctx, companyID, fn)`；`Tx` 不暴露 Commit/Rollback。
- **D4/D6 模块化**：功能模块只 import `engine/**`，模块间不直接调用，经扩展点 + 事件。
- **公司隔离**：所有业务表带 `company_id` 首列 + RLS `FORCE`；`InTx` 执行 `SET LOCAL app.company_id`。
- **账务不变量**：借贷平衡、凭证不可变、期间状态、可过账科目、统驭科目，均有 DB 触发器兜底（0002）。

## 迁移

每个模块 / 引擎各自拥有 goose 迁移目录与版本表（ADR D14 第 0 步要验证）。应用时由
`goose.UpContext(db, "gl", glFS)` 逐模块执行，顺序无关。

## 测试

```
go build ./...
go test ./...
go vet ./...
```

- `platform`：Money 解析 / 算术 / 舍入。
- `gl/domain`：借贷平衡、行侧校验、求和。
- `engine`：模块注册、缺失扩展点报错、缺 GL poster 启动失败。

## 下一步

- 第 0 步技术验证（ADR 第八节）：`sqlc` 每模块独立配置、`river` 与 RLS 共存、`goose` 每模块
  版本表、期间共享锁 + 计数器行锁的 50 并发吞吐。
- 实现 `gl/store`（pgx + sqlc 查询），把 `Post` 的持久化真正跑通。
- 实现 `engine` 的 outbox（写 `platform.outbox`）。
- 接入 `ar`/`ap`/`tax` 模块（阶段 2）。
