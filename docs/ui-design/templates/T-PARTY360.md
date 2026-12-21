# T-PARTY360 · 往来单位 360 视图模板

> 必读：[T-DOCLIST.md](T-DOCLIST.md)（交易 Tab 的列表规则）、[T-SETTINGS.md](T-SETTINGS.md)（资料 Tab 的表单规则）、[business-lines/BL-00-Overview.md](../business-lines/BL-00-Overview.md) §8、§9、[components/04-navigation.md](../components/04-navigation.md)（C-TABS）。
> 使用者：P-AR-CUSTOMER、P-AP-VENDOR 的详情 / 新建子视图。取代这两个对象原来的 T-MASTER 用法（DD-BL-04）。

## 1. 结构

```
┌ PageHeader ──────────────────────────────────────────────────────────────────────────┐
│ ← 客户  ACME 有限公司 [已停用]                [对账单] [新建 ▾ Alt+N]                  │
├ KPI 条（单行，高 56）──────────────────────────────────────────────────────────────────┤
│ 余额 12,000.00 CAD │ 已逾期 3,000.00 │ 未核销 500.00 │ 信用额度 20,000 / 可用 8,000 │ 本年销售 80,000 │
├ Tabs ────────────────────────────────────────────────────────────────────────────────┤
│ 交易 │ 未结单据 │ 报价与订单 │ 催收记录 │ 资料                                        │
├ Toolbar（随 Tab）─────────────────────────────────────────────────────────────────────┤
├ MessageBar ──────────────────────────────────────────────────────────────────────────┤
├ Body（当前 Tab 面板）─────────────────────────────────────────────────────────────────┤
├ ActionBar（仅「资料」Tab：[停用]              [取消] [保存]）──────────────────────────┤
├ StatusBar ───────────────────────────────────────────────────────────────────────────┤
```

## 2. 规则

| 编号 | 级别 | 规则 | 验收 |
|---|---|---|---|
| UI-TPL-P360-001 | MUST | 两种模式：`VIEW`（`/:partyId`）与 `NEW`（`/new`）。`NEW` 时：无 KPI 条、Tabs 只有「资料」一项且不渲染 Tabs 条、标题 `<page>.new`；保存成功 → `replace` 到 `/:partyId?tab=profile`，Toast。 | — |
| UI-TPL-P360-002 | MUST | KPI 条：高 56，C-PANEL `padding="none"` 贴 PageHeader 下方（与 PageHeader 之间无间距，下边框 1px），各格 `padding: 0 var(--space-4)`、竖分隔线；每格上行标签 `--text-xs` muted、下行数值 `--text-md` 600 `tabular-nums` + 币种（`--text-xs`）。格子与含义由页面文档定义；数据来自 BL-01 §2.8 `summary`。点击「已逾期」→ 切到「未结单据」Tab 并筛选逾期。 | — |
| UI-TPL-P360-003 | MUST | Tabs 写入 `?tab=`（`activity` 默认、`open`、`orders`、`notes`、`profile`）；面板保持挂载（DD-032 同理）；`Alt+1`…`Alt+5` 切换。 | — |
| UI-TPL-P360-004 | MUST | 「交易」Tab：T-DOCLIST 的表格与 Toolbar（无往来单位筛选；状态条换成类型条：全部 / 发票 / 收款 / 贷项 / …，按线定义），列：日期 104 · 类型 96 · 单号 120 · 参考号 140 · 状态 160 · 借方（增加应收）128 · 贷方（减少应收）128 · 余额（滚动余额，仅「全部」且按日期升序时显示，其余情况隐藏）128。数据：并行请求各类型列表（`party=` 筛选）后前端按日期合并；BL-4 起改为对账单接口 `kind=activity`。行 `Enter` 打开单据。 | — |
| UI-TPL-P360-005 | MUST | 「未结单据」Tab：余额 > 0 的发票（账单）与未用完的收款 / 贷项，列同交易 Tab 加「到期日」「逾期天数」；ActionBar 无；PageHeader 的「新建」菜单不变；Toolbar 右侧 primary「登记收款」（AP：「登记付款」）→ 收付款新建页带 `?party=`。 | — |
| UI-TPL-P360-006 | MUST | 「报价与订单」Tab（AP 为「采购订单」）：未完成的报价（`draft` `sent` `accepted`）与订单（`open` `partial`），类型条切换。 | — |
| UI-TPL-P360-007 | MUST | 「催收记录」Tab（AR；AP 无此 Tab）：左 C-TIMELINE（时间倒序，每条：日期 · 方式图标 · 作者 · 内容 · 承诺付款日期与金额（若有））；顶部一个内联新增表单（方式 C-SEGMENTED · 日期 C-DATEPICKER 默认今天 · 内容 C-INPUT 多行 rows=2 · 承诺日期 · 承诺金额 · 「添加」secondary），`Ctrl+Enter` 添加。阶段 BL-4 起渲染。 | — |
| UI-TPL-P360-008 | MUST | 「资料」Tab：T-SETTINGS 的表单布局（分区 C-PANEL：基本信息 / 联系方式 / 地址 / 交易默认值），字段由页面文档定义；ActionBar：左「停用 / 启用」（`danger` / secondary，确认）、右「取消」→「保存」（`Ctrl+S`）。脏检查覆盖：切换 Tab、离开页面。 | 改名后切到「交易」Tab 时弹出放弃确认 |
| UI-TPL-P360-009 | MUST | PageHeader 右：`对账单`（AR，secondary，→ `/ar/statements?party=`；AP 无）→「新建」split（`Alt+N`，菜单 = 该线全部单据类型，所有新建路由带 `?party=`）。往来单位已停用时「新建」Disabled（原因 `bl.err.partyInactive`）。 | — |
| UI-TPL-P360-010 | MUST | 标题：名称（单行省略，最大宽 480）+ 停用徽标（若停用）+ 类型为 `both` 时 `party.both` 徽标（neutral）。 | — |

## 3. 焦点顺序

`VIEW` 初始焦点：Tabs 当前项。Tab：PageHeader → KPI 格 → Tabs → 当前面板（Toolbar → 表格 / 表单）→ ActionBar。`NEW` 初始焦点：「名称」字段。

## 4. 响应式

| 视口宽 | 表现 |
|---|---|
| ≥ 1280 | 如图。 |
| 1024–1279 | KPI 条横向滚动（不换行）；「资料」表单单列。 |

## 5. 状态

`VIEW` 加载：KPI skeleton + 当前 Tab skeleton；往来单位不存在 → C-ERROR `bl.err.notFound` + 返回列表；各 Tab 数据独立加载与报错。
