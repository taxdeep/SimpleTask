# 多语言与界面布局

> 账户为多语言，**默认中文，可选英文**。界面采用**左右分栏**：左侧为导航，
> 右侧为「上概览 / 下报表」的上下分栏（参考 QuickBooks 仪表盘）。

---

## 1. 多语言（i18n）

### 1.1 模型

- 语言是**账套（公司）属性**，不是用户偏好。存在 `tenancy.companies.language`。
- 取值 `'zh'`（默认）或 `'en'`，由 CHECK 约束限制。
- 因此同一个用户可在 A 公司用中文、B 公司用英文，互不影响。

```
migrations/0003_company_language.sql   ADD COLUMN language TEXT NOT NULL DEFAULT 'zh'
migrations/0004_companies_update_policy.sql  补 companies 的 UPDATE RLS 策略
```

**关键修复**：`companies` 表原本只有 SELECT / INSERT 的 RLS 策略，没有 UPDATE。
任何 `UPDATE tenancy.companies` 都会被静默拦截（返回 0 行 → "company not found"）。
0004 迁移补了 `FOR UPDATE USING(true) WITH CHECK(true)` 策略；授权（是否成员）在
service 层先检查，策略本身保持宽松。

### 1.2 接口

| 方法 | 路径 | 说明 |
|---|---|---|
| `PATCH` | `/api/c/{companyID}/language` | 切换公司语言 `{language:"zh"\|"en"}`，需为公司成员 |
| `GET` | `/api/me/companies` | 每个公司带 `language` 字段 |

非法语言返回 `400 company.invalid_language`；非成员返回 `403`。

### 1.3 前端

- `web/src/lib/i18n.tsx`：`LanguageProvider` + `useLang()` + `t(key)`。
- 字典 `dict` 集中所有文案，`TKey` 为 key 联合类型（编译期检查拼错 key）。
- 切换按钮在顶部工具栏（`中 / EN`），写入 `localStorage` 并调用后端持久化到公司。
- **所有页面**（导航、工具栏、仪表盘、凭证、AR、AP、成员、管理、账套列表）都通过 `t()` 渲染，
  切换语言全站即时生效。

---

## 2. 界面布局（左右分栏）

```
┌──────────┬──────────────────────────────────────┐
│  左侧导航  │  顶部工具栏（搜索 + 语言切换 + 退出）      │
│  (rail)   ├──────────────────────────────────────┤
│  🏠 首页   │  ┌─ 概览卡片（上） ────────────────┐   │
│  📒 凭证   │  │ P&L   支出   银行账户            │   │
│  🧾 AR    │  └─────────────────────────────────┘   │
│  📄 AP    │  ┌─ 报表（下） ─────────────────────┐   │
│  👥 成员   │  │ 试算平衡表 …                     │   │
│  ⚙️ 管理   │  └─────────────────────────────────┘   │
└──────────┴──────────────────────────────────────┘
```

### 2.1 `AppShell`（`web/src/components/AppShell.tsx`）

- **左侧** `shell-rail`：深色导航栏，含「首页 / 凭证 / AR / AP / 成员 / 系统管理」，
  当前项高亮；底部有「账套」入口。无 company 时（`/companies`、`/admin`）隐藏公司项。
- **右侧** `shell-main`：
  - `shell-toolbar` 顶部工具栏：公司名、全局搜索框、语言切换、成员/管理入口、退出。
  - `shell-content` 内容区，由各页面填充。

所有页面都套 `AppShell`，去掉了各自独立的 `topbar`，实现全站统一布局。

### 2.2 仪表盘 `DashboardPage`（路由 `/c/:companyID`，即公司首页）

- **上半**：问候语 + 快捷操作（新建发票 / 新建账单 / 记一笔）+ **业务概览**三张卡片：
  1. **利润与亏损**：净利润（收入 − 费用）+ 收入/费用条形图
  2. **支出**：近 30 天支出总额 + 最大几笔支出
  3. **银行账户**：1000 现金余额 + 前往总账
- **下半**：试算平衡表（科目/名称/借方/贷方），数据来自 `reporting` 接口。

金额保持字符串，仅本地求和展示，不做浮点重格式化（ADR D2）。

---

## 3. 实现文件

| 文件 | 作用 |
|---|---|
| `internal/engine/tenancy/migrations/0003_company_language.sql` | 加 `language` 列（默认 zh，CHECK zh/en） |
| `internal/engine/tenancy/migrations/0004_companies_update_policy.sql` | 补 companies UPDATE RLS 策略 |
| `internal/engine/tenancy/tenancy.go` | `Company.Language`、`SetLanguage`、`IsValidLanguage` |
| `internal/engine/tenancy/store/store.go` | 查询/更新 `language`、`SetLanguage` |
| `internal/engine/http/http.go` | `PATCH /api/c/{id}/language` |
| `web/src/lib/i18n.tsx` | i18n 字典 + Provider + `useLang` |
| `web/src/components/AppShell.tsx` | 左右分栏壳 |
| `web/src/pages/DashboardPage.tsx` | 仪表盘（上概览/下报表） |
| `web/src/pages/{Ledger,Ar,Ap,Members,Admin,Company}Page.tsx` | 全部接入 `t()` |

---

## 4. 验证

服务器实测（`http://192.168.2.97:8081`）：

```
PATCH /api/c/.../language {"language":"en"} → {"Language":"en"}    ✓
PATCH /api/c/.../language {"language":"zh"} → {"Language":"zh"}    ✓
PATCH {"language":"fr"} → 400 company.invalid_language             ✓
```

- 所有路由（`/`、`/companies`、`/c/:id`、`/c/:id/ar`、`/c/:id/ap`、`/c/:id/members`、`/admin`）→ 200。
- 未登录 `/api/me` → 401。
- 前端 bundle 含全部布局类与双语文案（`shell-rail`、`dash-cards`、`Business at a glance`、
  `New invoice`、`Accounts Receivable`、`Journal entry`、`Company members`、`New user` 等）。
- 集成测试（tenancy / identity / gl / ar / ap / tax）全部通过。

---

## 5. 已知限制

- 搜索框仅为 UI 占位，尚未接后端搜索。
- 语言按公司持久化；首次未登录（登录页/设置页）用 `localStorage` 记忆，登录后以公司为准。
- ~~仪表盘「2026」「2026-12-15」硬编码~~ 已改为**当前会计年度**：后端在 `Company`
  暴露 `fiscal_year_start`，前端 `useFiscalYear()` 据此推导当前财年（`web/src/lib/fiscalYear.ts`），
  仪表盘与报表接口均传该年，单据默认日期用今天/下月。非日历财年（如 4 月 1 日）也能正确推导。

## 6. 会计年度接入

- **后端**：`tenancy.Company.FiscalYearStart`（`YYYY-MM-DD`），`CompaniesForUser`/`CompanyByID`/
  `AllCompanies`/`CreateCompany`/`SetLanguage` 均返回。
- **前端**：
  - `web/src/lib/fiscalYear.ts`：`currentFiscalYear()`（按财年月日锚定，今天在财年内 → 今年，
    否则去年）、`todayStr()`、`addMonths()`、`fiscalYearRange()`。
  - `web/src/lib/useFiscalYear.ts`：hook，读取公司 `fiscal_year_start` 计算当前财年。
  - 仪表盘 / 凭证 / AR / AP 的报表请求都传 `year`；单据默认日期改为今天（到期 +1 月）。
- **验证**：日历财年（01-01）与 4 月 1 日财年的边界（4/1 属新财年、3/31 属旧财年）均正确；
  公司接口返回 `FiscalYearStart: "2026-01-01"`。

## 8. 空白页修复（AR/AP 列表返回 null 导致崩溃）

**现象**：`/c/:id/ap`、`/c/:id/ar` 等页面在**没有单据的公司**（如 Beta Ltd）整页白屏，
其它页面正常。诊断（无头 Chrome + CDP 抓 `Runtime.exceptionThrown`）报：

```
Uncaught TypeError: Cannot read properties of null (reading 'length')
```

**根因**：后端 `listBills`/`listPayments`/`listInvoices`/`listReceipts`/tax `codes` 在无数据时
用 `var out []T`（nil slice），`writeJSON` 把 nil slice 序列化为 **`null`** 而非 `[]`。
前端 `setBills(null)` 后，JSX `bills.length === 0` 访问 `null.length` → React 崩溃 → 白屏。

**修复**（双保险）：
1. **后端**：`internal/modules/{ap,ar,tax}/http.go` 的列表函数改用
   `out := make([]T, 0)`，保证 JSON 输出 `[]` 而非 `null`。
2. **前端**：`ArPage`/`ApPage` 所有 `.then(setXxx)` 加 `?? []` 兜底，防御其它接口也返回 null。

**验证**：无头 Chrome 逐路由确认无 `exceptionThrown`，`/ap`、`/ar`、首页、成员、管理、
账套全部正常渲染；`/api/c/:id/ap/bills` 对空公司返回 `[]`（原为 `null`）。

## 7. 财年起始可配置

- **后端**：`PATCH /api/c/{companyID}/fiscal-year-start`，请求体 `{"start":"YYYY-MM-DD"}`。
  `Service.SetFiscalYearStart` 校验日期格式；非法日期返回 `400 company.invalid_fiscal_year_start`。
  任何公司成员可改；授权在 service 层先校验。
- **前端**：系统管理（`AdminPage`）公司表格新增「财年起始」列，`<input type="date">`
  失焦即保存（`setCompanyFiscalYearStart`）。
- **效果**：改财年起始后，`useFiscalYear()` 自动重算当前财年，仪表盘/报表/单据日期随之切换
  （如设为 04-01，则 4/1 前属上一财年，4/1 起属新财年）。
