# Citus

Citus 是一套多公司的业务系统：一个核心（Core）加若干可按公司开关的功能模块。
目前包含会计模块（含银行、信用卡、支票、销售税、报表）、工资模块（payroll）、智能录入模块（intake）和供各模块共用的 AI 模块（ai）；库存（inventory）将作为新模块加入。

设计依据见 [docs/accounting-system-tech-decisions.md](docs/accounting-system-tech-decisions.md)（ADR）。

## 结构

```text
core/                  平台层，所有模块共用（不 import 任何功能模块）
  platform/            事务入口 InTx / Tx、Money（decimal）、事件、HTTP 契约
  identity/ tenancy/   账号、会话、公司、成员与角色
  http/                登录、公司、资料等平台路由，CompanyGuard 鉴权中间件
  gl/                  总账引擎：科目、期间、过账（Poster）、余额、报表查询
  currency/            币种与汇率
  parties/             往来单位（客户 / 供应商），各模块共用的主数据
  engine/ engineapi/   引擎装配，以及模块依赖的能力面和 Module / Registrar 契约
  fieldcrypt/          敏感字段加密（员工 SIN、AI 密钥），密钥来自 CITUS_FIELD_KEY
  attachments/         上传文件的存储
  ops/                 服务器运行情况、数据库与上传文件的备份
  contracts/           扩展点接口（由模块提供实现）
  migrate/ provision/ setup/ audit/ outbox/ testdb/
modules/
  accounting/          会计模块：ar 应收、ap 应付、settle 核销、bank 银行账户、信用卡与对账、
                       cheques 支票号登记与打印、tax 税、fx 汇率抓取与外币重估、reporting 报表、
                       numcheck 编号检查；bizdoc 单据列表与编号、purchase 采购行与税额
                       （后两个是共用代码）；books 供 intake 使用的接口实现
  ai/                  AI：服务商、模型分配、公司开关与额度、用量、操作接口与记录（docs/ai.md）
  intake/              智能录入：对账单和供应商账单的上传、识别、查重、审核、过账（docs/intake.md）
  payroll/             工资模块（加拿大，魁北克除外）：员工、工资单，定稿时经 Poster 过账
    calc/              纯计算：CPP/CPP2/EI、联邦/省所得税，按 CRA T4127 各版扣缴表
cmd/
  citus/               唯一的服务程序：装配 core 和启用的模块，提供 API 和前端
  migrate/ seed/       开发工具：单独跑迁移、写入演示数据（SEED_PASSWORD 必填）
web/                   前端（React + TypeScript + Vite）
docs/                  ADR、各功能设计说明与规划书、界面规范（ui-design/）
spike/                 ADR 第 0 步技术验证（独立 Go module）
```

依赖方向只能是 `modules → core`；模块之间不直接调用，只经过总账接口、扩展点和事件。

## 关键约定

- **金额不用浮点数**：数据库 `NUMERIC`，Go 用 `platform.Money`（shopspring/decimal），API 传字符串。
- **事务唯一入口**：`InTx(ctx, companyID, fn)`；`Tx` 不暴露 Commit / Rollback。
- **公司隔离**：每张业务表带 `company_id`，并启用 `FORCE ROW LEVEL SECURITY`。
- **账务不变量**：借贷平衡、凭证不可变、期间状态、可过账科目、统驭科目（`control_module`），
  在 Go 和数据库触发器两处同时校验。
- **迁移**：每个 schema 一个 goose 迁移目录和版本表，服务启动时自动执行。

## 开发

```bash
go build ./...
go vet ./...

# 集成测试需要 PostgreSQL 16（本地可把 PostgreSQL 二进制放在 .tmp-pg/pgsql）
TEST_DATABASE_URL="postgres://postgres@127.0.0.1:55432/postgres?sslmode=disable" go test -p 1 ./...

# 前端
cd web && npm ci && npx tsc -b && npx vite build
```

运行服务：

```bash
DATABASE_URL=postgres://... LISTEN_ADDR=:8081 WEB_DIST=web/dist go run ./cmd/citus
```

其他环境变量都可不设：`CITUS_FIELD_KEY`（保存员工 SIN 和 AI 密钥必需，丢失后已存的无法恢复）；
`BACKUP_DIR`、`BACKUP_DATABASE_URL`、`PG_DUMP`（备份，见 [docs/server-ops.md](docs/server-ops.md)）；
`ATTACHMENTS_DIR`、`PDFTOTEXT`、`PDFTOPPM`（智能录入，见 [docs/intake.md](docs/intake.md)）；
`AI_*`（页面上没有选默认模型时用的 AI 模型，见 [docs/ai.md](docs/ai.md)）。

`GET /api/version` 返回当前版本，`GET /healthz` 用于健康检查。

## 旧程序

原主程序（SimpleTask / Citus Core，SQLite，含旧版工资功能）已从仓库移除。
最后一版保存在 git 标签 `legacy-simpletask-v0.02`，工资模块迁移时从那里取参考代码。
