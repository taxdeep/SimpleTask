# 16 组件架构

> 实施用规格。原则：**推广已有的，合并重复的，只在同一逻辑有三处以上时才抽新的**。现状与逐项判定见 [12 章](12-Component-Reuse-Audit.md)；视觉规则见 [15 章](15-Web-Design-System.md)。
> 不新增运行时依赖，不引入请求库、表单库、UI 库。

## 1. 分层

```
styles/tokens.css            取值
   ↓
ui/*                         基础组件：不认识账套、科目、税码
   ↓
ui/selectors/*、components/* 会计组件：认识业务类型，不发写请求（除非组件本身就是一个动作）
   ↓
pages/*                      取数、校验、提交、路由
```

| 规则 | 说明 |
|---|---|
| 依赖方向 | 只能向下引用。`ui/` 不得 import `components/`、`lib/api.ts` |
| 过账与金额规则 | 只在 `lib/` 的纯函数和后端；组件不自行计算税或汇兑 |
| 写请求 | 由页面或明确的动作组件发出；必须带幂等键或预期值（§5.1） |
| 权限 | 一律 `can(role, action)`；不在页面里写角色字符串 |

## 2. 目标目录（只列新增与变化）

```
web/src/
  ui/
    Combobox.tsx          合并 components/Combobox.tsx（加 arrowOpens）
    ErrorBoundary.tsx     新
    useDismiss.ts         新：外部点击 / Esc / 焦点还原
    shortcuts.ts          扩展：Mod、e.code、shortcutLabel()
  components/
    PageHead.tsx          新：标题、返回、状态、操作；内部设置 document.title
    ReloginHost.tsx       新：会话失效时的登录对话框
    BankEntryForm.tsx     从 BankPage 拆出
    BankRegister.tsx      从 BankPage 拆出
    DocTotals.tsx         只读合计，单据与支票详情共用
    LineGrid.tsx          修 Tab、invalid、键盘填充
    Combobox.tsx          删除（迁移完成后）
  lib/
    idempotency.ts        新
    calc.ts               加 parseMoney
    pasteGrid.ts          新
    useLineRows.ts        新
    useSubmitKeys.ts      新
    useUrlText.ts         新
    useUrlFilters.ts      新
    usePagedList.ts       新
    useAction.ts          新
    companyContext.tsx    新
    roles.ts              新
```

## 3. 基础组件

| 组件 | 状态 | 需要的改动 | 问题 |
|---|---|---|---|
| Button、IconButton | 用现有 | 行内 `size="sm"` 实际点击区 ≥ 24×24；danger 悬停保持红色 | WEB-115、WEB-123 |
| Input、Field | 用现有 | 表单页采用；`error` 接到 `aria-describedby` | WEB-085 |
| Select | 用现有 | 只改边框 token | WEB-044 |
| Combobox | 合并 | 加 `arrowOpens?: boolean`（表格内为 false）；选项类型移入 `ui/` | WEB-046 |
| DatePicker | 用现有 | 去掉输入框上不允许的 ARIA 属性；加 `M` 月末、`H` 月首 | WEB-122 |
| Dialog | 用现有 | 打开时聚焦第一个字段，没有则聚焦标题；接受 ⌘Enter | WEB-053 |
| confirm | 用现有 | 正文不限三行，超出时滚动 | WEB-049 |
| Tabs、Segmented | 用现有 | 替换 `.pill` 按钮组 | WEB-083 |
| DataGrid | 试点 | §4.1 | WEB-069 |
| Toast | 用现有 | 容器常驻 `aria-live="polite"` | WEB-084 |
| ErrorBoundary | 新增 | 见下 | WEB-045 |

```ts
// ui/ErrorBoundary.tsx —— 放在 AppShell 的内容区外层，key 为 location.pathname
interface ErrorBoundaryProps { children: ReactNode; fallback: (retry: () => void) => ReactNode }
```
行为：渲染出错时外壳与菜单仍可用，内容区显示“这个页面出错了”，提供“重试”和“刷新页面”。错误信息匹配动态分包加载失败时，文字改为“系统已更新，请刷新”。

```ts
// ui/useDismiss.ts
function useDismiss(refs: RefObject<HTMLElement | null>[], open: boolean, onClose: () => void): void;
```
行为：点击 refs 之外、按 Esc、焦点移出时关闭；Esc 关闭后焦点回到第一个 ref（触发按钮）。使用者：Menu、Select、CreateMenu、CompanySwitcher、CompareMenu。

## 4. 会计组件

### 4.1 DataGrid（共用列表）

在现有 props 上增加：

```ts
interface DataGridProps<T> {
  // …现有
  sort?: { columnId: string; dir: 'asc' | 'desc' };      // 受控排序，由服务器排序
  onSortChange?: (s: { columnId: string; dir: 'asc' | 'desc' }) => void;
  more?: { hasMore: boolean; loading: boolean; onMore: () => void; shown: number; total?: number };
  rowHref?: (row: T) => string;                          // 首个标识列渲染成 <a>
  caption: string;                                       // 表格名称，屏幕阅读器用
}
```

试点顺序：`DocListPage` → `JournalPage` → 银行登记簿 → `ChequesPage`。第一页试点通过（行高差 ≤ 2px、键盘与现状一致、2,000 行滚动流畅）后再继续；**通不过就删除 DataGrid**，不保留两套。

### 4.2 LineGrid（多行录入）

不重写。改动：

| 项 | 规格 |
|---|---|
| Tab | 先算目标格；目标存在才 `preventDefault`。末格 Tab 离开表格到下一个控件；首格 Shift+Tab 到前一个控件 |
| 行按钮 | `type="button"`，`tabIndex={-1}`；键盘删除用 `Ctrl+Delete` |
| 错误 | `invalid?: (row: number, col: string) => string \| undefined`；红框、`aria-invalid`、`title` 为原因 |
| 名称 | 每格 `aria-label` = “第 n 行 列名” |
| 填充 | `Mod+D` 取上一行同列；下拉列也有填充柄 |
| 撤销 | 粘贴、填充、删行后 Toast 带“撤销”，一级 |
| 输入法 | `e.nativeEvent.isComposing` 时忽略按键 |
| 金额 | 不再导出 `parseAmount`；改用 `parseMoney` |

### 4.3 选择器

`ui/selectors` 的 AccountSelector、PartySelector、TaxCodeSelector 接入 DocForm、ChequeForm、JournalEntry、BankEntryForm，数据来自账套上下文，同一页面不重复请求。**不建** CustomerSelector、VendorSelector 两个组件，用 `PartySelector kind`。**不建** ItemSelector：系统没有商品主数据。

### 4.4 其他

| 组件 | 决定 |
|---|---|
| ExchangeRateInput | 用 `components/ExchangeRate`；删除 `ui/RateInput` |
| MoneyInput | 用 `ui/MoneyInput`，内部改用 `parseMoney`；用于转账、对账、收付款、税额调整 |
| AmountDisplay | 不做组件；函数 `fmtMoney(amount, currency?)` |
| PaymentAllocationGrid | 保持 DocPaymentPage 与 AllocationPanel 两份；只共用按到期日分配的纯函数 |
| JournalEntryPreview | 已过账分录用 `DocEntries`。过账前预览需要后端接口，属新功能，不在本计划内 |
| DocumentHeader、DocumentFooter | 不做组件；统一 CSS 类与按钮顺序 |

## 5. 共用逻辑

### 5.1 防重复提交

```ts
// lib/idempotency.ts
/** 一张表单一个键：失败不换，用户改内容也不换，成功后调用 renew()。 */
function useSubmitKey(prefix: string): { key: () => string; renew: () => void };
```

| 写操作 | 前端 | 后端 |
|---|---|---|
| 发票、账单、贷项、收付款、支票 | 已有每表单键 | 取得编号锁后先按键查；同一内容返回原单据 200，不同内容 409（WEB-005） |
| 凭证 | 已正确 | 不改 |
| 银行交易、批量、拆分、存款、转账 | 每草稿行一个键 / `useSubmitKey` | 同上：命中时返回原交易（WEB-004） |
| 核销 | 发送 `expected_unallocated` | 锁内比较，不等返回 `alloc.changed`（WEB-013） |
| 缴款记录 | busy 锁 | 重复检查（WEB-034） |
| 工资定稿 | 发送 `expected` 三个合计 | 不等返回 `run.changed`（WEB-038） |
| 过账类单据的总额 | 发送 `expected_total` | 不等返回 `doc.changed` 与新总额（WEB-028） |

### 5.2 金额解析

```ts
// lib/calc.ts
type Money = { ok: true; units: bigint } | { ok: false; reason: 'empty' | 'invalid' | 'negative' | 'too_large' };
function parseMoney(text: string, opt?: { negative?: boolean; digits?: number }): Money;
```

步骤：去首尾空格 → 空则 `empty` → 去 `$`、千分位逗号、空格 → 整体为 `(数字)` 时取负 → 只含数字与一个小数点时走 `toUnits` 精确解析 → 否则走 `evalAmount`，结果舍入到 `digits`（默认 2，一半向远离零方向）→ 负数且不允许时 `negative` → 整数部分超过 13 位时 `too_large`。样例见 [19 章](19-Testing-and-Acceptance-Criteria.md) §4。

替换：`LineGrid.parseAmount`、页面里的 `isNumber`、`ui/MoneyInput` 的私有解析。`toUnits` 只用于解析后端返回的数字。

### 5.3 列表与网址

```ts
function useUrlText(param: string, delay?: number): [string, (v: string) => void];       // 本地 state，延迟写 URL，组字期间不写
function useUrlFilters<T>(spec: Record<keyof T, string>): [T, (patch: Partial<T>) => void]; // replace，不产生历史
function usePagedList<T>(load: (cursor: string | null, signal: AbortSignal) => Promise<{ items: T[]; next: string | null; total?: number }>, key: string):
  { items: T[]; total?: number; hasMore: boolean; loading: boolean; error: string | null; more: () => void; reload: () => void };
```
`usePagedList`：`key` 变化时取消旧请求并丢弃晚到的响应；按 id 去重；`more` 失败保留已有数据。

### 5.4 动作与会话

```ts
function useAction(): { busy: boolean; error: string | null; run: <T>(f: () => Promise<T>) => Promise<T | undefined> };
function can(role: Role, action: 'record' | 'configure'): boolean;   // record ≥ accountant，configure ≥ admin
interface CompanyCtx { company: Company | null; role: Role; loaded: boolean; error: string | null; reload(): Promise<void> }
```

`ReloginHost`：`request()` 收到 401 时不跳转，把请求判为失败并打开登录框。登录成功且是同一用户 → 关闭，提示“已重新登录，请再点一次过账”；不同用户 → 整页回首页。用户主动退出仍走整页跳转。

`RequestError` 增加 `status`，并定义 `net.offline`、`net.timeout`、`net.failed`、`net.bad_response`。读 30 秒、写 60 秒超时；上传、备份、AI 由调用方放宽。**写请求不自动重试。**

## 6. 页面模板

不做大模板组件。用“约定 + 小组件”：

| 类型 | 组成 | 参考实现 |
|---|---|---|
| 列表 | PageHead + 页签 + 筛选条 + DataGrid + `useUrlFilters` + `usePagedList` | DocListPage |
| 详情 | PageHead（返回列表时带回筛选）+ facts + 明细 + DocTotals + DocEntries | DocDetailPage |
| 单据录入 | PageHead + 头部字段 + LineGrid + 合计 + 固定操作栏 + `useLeaveGuard` + `useSubmitKey` | DocForm、JournalEntryPage |
| 主数据 | 列表 + 表单；错误在表单旁；保存带 `version` | PartiesPage（改造后） |
| 收付款 | DocPaymentPage 已同时服务收款与付款 | DocPaymentPage |
| 对账 | 单独实现；勾选立即生效、排队提交 | ReconcilePage（仿 IntakeReviewPage） |
| 报表 | ReportsPage 框架；数据与期间绑定显示 | ReportsPage |
| 设置 | PageHead + Field 分组 + 保存 | ProfilePage |

录入页必备清单（新页面与迁移都按此验收）：打开即聚焦首字段；全键盘完成；`Mod+Enter` 过账；`Mod+Shift+Enter` 过账并新建且保留日期；错误定位到格；离开确认；固定键；失败保留输入；无权限时不显示表单。

## 7. 路由

```tsx
<Route path="/c/:companyID" element={<CompanyLayout/>}>   {/* 取账套一次，提供 CompanyCtx，渲染 AppShell + Outlet */}
  <Route path="ar" element={<DocListPage kind="ar" key="ar"/>}/>
  …
  <Route path="*" element={<NotFound/>}/>
</Route>
```
`CompanyLayout` 以 `companyID` 为 key。现有页面上用于区分 AR / AP 的 `key` 必须保留，客户与供应商两条路由要补上 `key`（WEB-039）。所有现有网址不变。

## 8. 迁移规则

1. 一次只迁移一个页面；同一提交不混入行为改动与样式改动。
2. 旧实现在最后一个使用者迁走的同一提交里删除。
3. 迁移前后各截一张图，附在提交说明里。
4. 每次迁移后跑 [19 章](19-Testing-and-Acceptance-Criteria.md) 对应的页面用例。
