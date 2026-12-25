# 01 当前架构

> **浏览器实测更新（2026-12-25）**：切换页面时应用壳不会重建，原先“每次换页重建外壳”的判断不成立；但账套列表仍会重复请求（WEB-065）。
> 环境：隔离测试服务器（v0.37，合成数据：300 客户、2,000 张发票、约 5,200 张凭证、600 笔银行交易），Chrome 159，部分在 Edge 159 重复。问题编号与全文见 [17 问题清单](17-Issue-Register.md)；实施顺序以 [18 路线图](18-Implementation-Roadmap.md) 为准，本章中的顺序只反映单一专题。

基线：v0.37，提交 6a503ab。除标注“推断”外，均来自源码。问题详情见 [17 问题清单](17-Issue-Register.md)。

## 1. 技术栈

| 层 | 现状 | 位置 |
|---|---|---|
| 框架 | React 19、react-router-dom 7（data router）、lucide-react 图标 | `web/package.json` |
| 构建 | Vite 6、TypeScript 5.8 strict（含 noUnusedLocals / noUnusedParameters） | `web/vite.config.ts`、`web/tsconfig*.json` |
| 运行时依赖 | 共 4 个（react、react-dom、react-router-dom、lucide-react） | `web/package.json` |
| 状态与取数 | 无全局 store、无 query 库，各页 `useState` + `useEffect` | `web/src/pages/*` |
| 样式 | 手写 CSS，两层：`styles/*`（token 与 `ui-*`）和旧的 `styles.css` | `web/src/main.tsx:5-6` |
| 测试、lint | 前端没有；脚本只有 dev / build / preview（`WEB-048`） | `web/package.json:6-10` |
| 后端 | Go + chi，一个进程同时提供 API 与 SPA | `cmd/citus/main.go` |

依赖少是优点。xlsx、pdf、csv 导出都是自写实现，没有第三方库（`lib/exportSheet.ts`、`lib/pdf.ts`）。本次建议都不要求新增依赖。

## 2. 入口与启动顺序

1. `web/index.html` → `src/main.tsx`：首屏前执行 `initDensity()`、`initViewport()`，避免闪烁。
2. `createBrowserRouter([{ path: '*', element: <App /> }])`：用 data router 只是为了 `useBlocker`（离开保护）。真正的路由表是 `App.tsx` 里的 `<Routes>`。
3. `App.tsx:487-505`：`GET /me` → 失败则 `GET /setup` → 显示 `SetupPage`、`LoginPage` 或 `AppRoutes`。
4. `ToastHost`、`ConfirmHost` 在每个分支都已挂载。
5. `/__ui`（组件展示页）只在开发环境存在，且不经过登录（`App.tsx:45-48,515-533`）。

没有 ErrorBoundary，也没有 `errorElement`（`WEB-045`）。

## 3. 路由与应用壳

- 46 条路径：42 条公司内路径 `/c/:companyID/...`，加上 `/`、`/companies`、`/admin`、`*`。完整表见 02 章。
- 公司路由链：`CompanyRoute`（按 `companyID` 设 key）→ `CompanyShell`（取公司、设语言）→ `AppShell`（侧栏、顶栏）→ 页面。**切换公司时整棵树重建**，不会残留上一家公司的数据，这个设计应保留。
- 每条路由重复写一次包装（`WEB-124`）。
- 导航组成：`components/AppShell.tsx`（分组侧栏，折叠状态存 localStorage）、`CompanySwitcher`、`CreateMenu`（Alt+N）、`GlobalSearch`。
- 深链接：列表筛选、报表设置、薪资步骤都存在 URL 里；`lib/urlTab.ts` 管标签；`lib/createIntent.ts` 用 `?new=` 把“新建”菜单带到对应表单并聚焦。

## 4. 状态与数据获取

页面的固定写法是 `useEffect` → API 函数 → `setState`，用 `let live = true` 丢弃过期结果。

| 模式 | 数量（不含展示页） |
|---|--:|
| `useEffect(` | 137 |
| `let live` / `let alive` 标志 | 42 处，35 个文件 |
| `setBusy(true)` | 54 处 |
| `e instanceof Error ? e.message : …` | 约 95 处，47 个文件 |
| `className="error"` / `className="ok"` | 44 / 16 处 |
| 吞掉错误的 `.catch(() => {})` | 24 处（`WEB-098`） |

- 共享 hook 有 4 个：`useCompany`（17 个引用文件）、`useCompanyCurrencies`（12）、`useChartAccounts`（10）、`useFiscalYear`（1）。它们各自发请求，没有缓存或去重（`WEB-065`）。
- 不缓存也有好处：余额和列表每次打开都是最新的。建议只对科目、税码、往来单位去重。
- 表单草稿只在内存中；离开保护由 `lib/leaveGuard.ts` 提供（`useBlocker` + `beforeunload`，5 个使用者）。

## 5. 前后端通信

- `lib/api.ts`（1,783 行，69 个引用文件）：错误文案、`request()`、约 150 个接口函数、类型转出口。
- 后来的模块已分文件并复用 `request` / `json`：`lib/docs.ts`、`cheques.ts`、`intake.ts`、`ai.ts`、`numbering.ts`、`revaluation.ts`、`journal.ts`。
- `lib/docs.ts` 把 AR 与 AP 归一成同一数据形状（`Mod`、`DocKind`），因此列表、表单、收付款、详情四个页面各写一份就同时服务两边。这是全站复用最好的部分。
- 错误：后端返回 `{code, message}`，`friendlyError()` 按 code 给中英文案，未知 code 显示后端原文。
- `request()` 没有超时、取消和断网文案；`saveFile()` 另写一套（`WEB-033`）。
- 金额以十进制字符串传输，前端用 `lib/money.ts` 的 BigInt（1/10000 单位）合计；例外见 `WEB-002`、`WEB-072`。
- 幂等：AR/AP 单据、收付款、支票、日记账每张表单一个键；银行页是每次点击一个键（`WEB-004`）；核销没有键（`WEB-013`）。

## 6. 认证与会话

| 项目 | 现状 | 位置 |
|---|---|---|
| Cookie | `session`，HttpOnly、SameSite=Lax，HTTPS 时加 Secure；没有 MaxAge（关闭浏览器即失效） | `core/http/http.go:327-334` |
| 服务端有效期 | 7 天 | `cmd/citus/main.go:111` |
| 401 | 除 `/me`、`/auth/login` 外，一律整页跳到 `/` | `lib/api.ts:583-585` |
| 登录后返回原页 | 没有 | `WEB-033` |
| 退出 | 调 logout 后跳 `/` | `components/AppShell.tsx:215` |

## 7. 权限

后端是唯一的权限边界：`core/http/guard.go:53-88` 的 `requiredRank` 在所有路由之前执行，并有 `guard_policy_test.go`、`guard_test.go` 覆盖。

| 操作 | 最低角色 |
|---|---|
| 全部 GET（薪资、成员列表除外），税额试算，切换语言 | viewer |
| 普通录入、过账、作废、对账、导入 | accountant |
| 薪资（含读取）、科目与系统科目、期间、税务、汇率写入与重估、成员（含读取）、公司资料、编号、AI 设置、支票本与取消作废 | admin |
| `/api/admin/*` | sysadmin |

前端只做显示层判断，写法重复，且 12 个页面不判断（`WEB-023`）。

## 8. 多语言

- `lib/i18n.tsx`（2,680 行）：一个 `dict` 对象，中英成对，`TKey` 由类型推导，缺键在编译时报错。这一点应保留。
- 语言是公司属性，写入后端；本地另存 `workbuddy.lang`（旧名，`WEB-042`）。
- 错误文案不在 i18n 里，在 `api.ts:53-560`，按 `document.documentElement.lang` 选语言（`WEB-089`）。

## 9. 样式

- `styles/index.css` 依次引入 `tokens.css`、`base.css` 和各 `ui-*.css`；随后加载 `styles.css`（1,423 行），同优先级时旧样式胜出。
- 未使用组件的 CSS 也进入产物。
- 密度：`ui/density.ts` 支持紧凑与宽松，但只有展示页能切换（`WEB-042`）。
- 断点：`ui/viewport.ts` 在 `<html>` 写属性。

## 10. 打印与导出

| 功能 | 实现 | 使用处 |
|---|---|---|
| 报表打印 | 生成 PDF 放入 iframe 打印，失败时改用 `window.open` | `components/ReportActions.tsx:50-67` |
| 导出 xlsx / csv / pdf | `lib/exportSheet.ts`、`lib/pdf.ts` | `ReportsPage`、`AgingReport` |
| 页面打印 | `window.print()` 加 `.no-print` | `ChequePrintPage:76`、`JournalDetailPage:116`、`PayStubs:39`、`ROETab:184`、`T4Compare:119`、`T4Slips:19` |
| 政府报送文件 | 后端生成，`saveFile` 下载 | T4、ROE |

AR/AP 列表、日记账、银行登记簿目前没有导出；发票没有打印或 PDF 输出。属于功能缺口，不是缺陷。

## 11. 构建、开发与部署

- `web/vite.config.ts:15` 把开发代理写死到生产服务器，`:7` 的 `apiPort` 没有使用（`WEB-014`，P1）。
- `emptyOutDir: false`：保留旧 chunk，避免旧标签页 404；代价是 `dist` 只增不减。
- 38 个页面全部静态 import，生成一个主包；仅展示页 lazy。
- `cmd/citus/main.go:220-229` 从 `WEB_DIST`（默认 `web/dist`）提供静态文件。`spaFallback`（284-308）：`/api/`、`/healthz` 返回 404，存在的文件直接输出，其余返回 `index.html`。没有路由白名单，新增前端路由不用改后端。
- 没有压缩与缓存头，`ListenAndServe` 没有设超时（`WEB-102`）。`docs/server-ops.md` 没有提到反向代理。
- 界面版本号来自 `/api/version`；`package.json` 仍为 0.1.0。

## 12. 浏览器依赖

| 能力 | 使用处 | 备注 |
|---|---|---|
| localStorage | `i18n.tsx:5`、`AppShell:102,109`、`CompanySwitcher`、`CreateMenu:71`、`BankPage:182`、`ChequeFormPage:107`、`IntakeOriginal:9`、`IntakePage:38,122`、`ReconcilePage:151,163`、`chequePrint.ts:30,38`、`reportCatalog.ts:59-73`、`ReportsHome:95,166`、`density.ts:16,24` | 只存界面偏好，不存业务数据；部分没有 try/catch（`WEB-042`） |
| 剪贴板 | `LineGrid:223-244` 粘贴、薪资 `RunExtras`、`ui/MoneyInput` | 只读 `paste` 事件，不需要授权；没有主动写剪贴板 |
| Blob 下载 | `exportSheet.ts:41`、`api.ts:1691`、`ReportActions:52` | |
| `beforeunload` / `useBlocker` | `lib/leaveGuard.ts` | |
| ResizeObserver、canvas `measureText` | `ui/DataGrid`、`lib/pdf.ts:74` | 现代浏览器均支持 |
| `CSS.escape` | `lib/createIntent.ts:40` | |
| `navigator.platform` | `GlobalSearch:162` | 已弃用，只用于显示快捷键 |
| 文件上传、拖放 | `IntakePage`（全站唯一） | |
| 原生 `type="date"` | 26 处加 LineGrid 日期列 | 显示格式随浏览器语言变化 |
| `AbortSignal`、Service Worker、WebSocket | 未使用 | 智能录入每 2 秒轮询，只在读取中进行 |

## 13. 应保留的设计

后端集中权限；AR/AP 归一（`lib/docs.ts`）；BigInt 金额；公司切换整树重建；筛选入 URL；离开保护；错误码翻译；带类型的词条；`confirm()` / `toast` 统一宿主；无白名单的 SPA fallback；极少的依赖。

## 14. 验证状态

- 已测：包体、请求数、加载时间、路由切换耗时，见 [13 性能审计](13-Performance-Audit.md)。
- 未测：生产环境前面是否有反向代理；React 重渲染次数没有用 Profiler 逐组件统计。
