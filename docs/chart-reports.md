# Chart of Accounts 与报表

> 补上两类功能：**科目表（Chart of Accounts）** 的管理与展示，以及**独立的报表页面**。
> 此前 GL 引擎只有凭证过账与冲销路由，科目表完全没有 HTTP 接口；报表后端虽有 4 个接口，
> 但前端只把试算平衡显示在首页，没有独立页面。

---

## 1. Chart of Accounts（科目表）

### 后端

新增 `glapi.Chart` 接口 + `gl_store` 实现 + `gl_http.ChartServer` 路由，挂载在
`/api/c/{companyID}/gl/accounts`：

| 方法 | 路径 | 说明 |
|---|---|---|
| `GET` | `/api/c/{id}/gl/accounts` | 全部科目，按 code 排序，含当年净额 |
| `POST` | `/api/c/{id}/gl/accounts` | 新建科目 |
| `PUT` | `/api/c/{id}/gl/accounts/{code}` | 编辑名称/类型/币种/可过账 |
| `DELETE` | `/api/c/{id}/gl/accounts/{code}` | 停用（软删除，`is_active=false`） |

**要点**：
- 列表返回 `debit`/`credit`（当年累计）与 `net`，供前端直接显示；字段统一 `json` 小写标签。
- **停用是软删除**：`gl.balances` 与 `gl.journal_lines` 保持不可变，历史数据不受影响；
  停用科目在列表里保留但标记 `is_active=false`（前端用 `muted` 行显示）。
- 新建/编辑在事务内执行，受 RLS 隔离（`app.company_id`）。

### 前端

- `/c/:id/chart`（导航「📊 科目表」）：左侧新建/编辑表单（代码、名称、类型、币种、可过账），
  下方为科目表（代码/名称/类型/币种/可过账/控制模块/净额 + 操作）。
- 停用科目整行灰显，无操作按钮。

### 验证（CDP 实测）

```
新建 5300 Test Account → 列表出现 5300，计数 11 → 12   ✅
停用 5300 → 保留显示且 is_active=false（灰显）          ✅
API: POST/PUT/DELETE 均返回正确 JSON，List 含净额        ✅
```

---

## 2. 报表页面

### 后端（已有，未改动）

`/api/c/{id}/reporting/` 下已有 4 个接口：`trial-balance`、`balance-sheet`、
`income-statement`、`accounts/{code}/detail`。本页直接复用。

### 前端

- `/c/:id/reports`（导航「📈 报表」）：四个标签页

| 标签 | 数据来源 | 内容 |
|---|---|---|
| 试算平衡 | `trial-balance` | 全部科目，借方/贷方/净额 |
| 资产负债表 | `balance-sheet` | 资产/负债/权益，净额 |
| 利润表 | `income-statement` | 收入/费用，净额 |
| 科目明细 | `accounts/{code}/detail` | 某科目分期间余额 |

- 试算平衡/资产负债表/利润表里的**科目代码可点击**，跳转该科目明细。
- 顶部显示会计年度与「截至」日期（来自 `useFiscalYear`，跟随公司财年）。

### 验证（CDP 实测）

```
试算平衡：1000 Cash 净额 2,489.00 正确                 ✅
资产负债表：8 行（资产/负债/权益）                      ✅
利润表：Sales / Service Income / Expenses                ✅
标签切换：试算 → 资产负债表 → 利润表 均正常              ✅
科目明细：点击 1000 → 分期间余额                        ✅
```

---

## 3. 相关修复

- 科目表与报表接口的年份默认值来自数据库 `CURRENT_DATE`（见 `reporting.parseYear`），
  不再硬编码 `2026`，保证任何时间部署都取当前财年。
- 报表页 `useFiscalYear` 从公司 `fiscal_year_start` 推导财年，避免硬编码。

---

## 4. 部署注意

新增 GL 科目表路由必须在 `cmd/server/main.go` 挂载：

```go
gl_http.NewServer(glSvc, db).Register(r)
gl_http.NewChartServer(glStore, db).Register(r)   // 新增
```

漏挂载的症状：访问 `/c/:id/chart` 时科目列表请求 404。

---

## 5. 验证汇总

- `go build` / `go vet` / `go test ./internal/...`（12 个包，含新增 `TestChartLifecycle` 集成测试）全部通过。
- 前端 `tsc` 通过、`vite build` 成功。
- 无头 Chrome（CDP）逐页检查 `/chart`、`/reports` 无 JS 异常，数据正确渲染。
- 服务器实测：科目表列表含净额、新建/编辑/停用正常；报表四标签切换正常。
