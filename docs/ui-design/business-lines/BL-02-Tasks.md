# BL-02 · 业务线任务清单

> 取代 [12-Implementation-Guide.md](../12-Implementation-Guide.md) §6 中的 TASK-041、TASK-042、TASK-046（这三个任务已标为「由业务线取代」）。其余全局任务不变。
> 固定栏目与默认约定同 12 §6：所有任务默认的「禁止修改」= [AI-IMPLEMENTATION-RULES.md](../AI-IMPLEMENTATION-RULES.md) §2 全部；默认「完成条件」= AI-IMPLEMENTATION-RULES §7。
> 任务编号：后端 `TASK-B1xx`，前端 `TASK-1xx`。前端任务的**后端前置依赖未完成时不得开工**（不得用前端模拟数据或临时接口代替）。

## 1. 依赖总览

```
全局阶段 0–3（Token、公共组件、EditGrid、外壳与模板骨架）完成
        │
        ├─ TASK-100 业务线组件与模板骨架（C-SPLITBUTTON / C-DATERANGE / C-FLOW / C-TIMELINE，T-DOCLIST / T-DOC / T-HUB / T-PARTY360 / T-AGING 骨架）
        │
BL-1 ── TASK-B101～B105（后端）──▶ TASK-101 导航与路由 ─▶ TASK-102 发票 ─▶ TASK-103 收款 ─▶ TASK-104 客户 360 ─▶ TASK-105 工作台（BL-1 版）
                                                       └▶ TASK-112 账单 ─▶ TASK-113 付款 ─▶ TASK-114 供应商 360 ─▶ TASK-115 工作台（AP）
BL-2 ── TASK-B111～B114 ──▶ TASK-121 贷项通知（AR/AP）、TASK-122 作废与会计分录、TASK-123 打印版式、TASK-124 设置页（AR/AP）、TASK-125 列表导出
BL-3 ── TASK-B121～B122 ──▶ TASK-131 报价单、TASK-132 销售订单、TASK-133 采购订单、TASK-134 税额预览接入
BL-4 ── TASK-B131～B135 ──▶ TASK-141 账龄（AR/AP）、TASK-142 对账单、TASK-143 催收记录、TASK-144 付款计划与批量付款、TASK-145 工作台完整版
收尾 ── TASK-190 旧页面下线与清理、TASK-191 业务线验收
```

AR 与 AP 的同名任务可由两个实现者并行，但 AP 任务 MUST 复用 AR 任务产出的组件（以配置区分），不得复制粘贴出第二套实现（UI-BL-001）。

## 2. 后端任务

状态（2026-12-20）：✔ 已完成（集成测试覆盖，接口以 BL-01 §4、§5 为准）。

| Task | 目标 | 对应 BL-01 | 前置 | 验收（后端集成测试必须覆盖） |
|---|---|---|---|---|
| TASK-B101 ✔ | 列表筛选、排序、游标分页、`totals`、`status_counts` | §2.1 | — | 1,000 张发票按每个参数组合返回正确条数与合计；`overdue` 派生状态正确 |
| TASK-B102 ✔ | 单据详情接口（AR / AP 全部已有单据类型） | §2.2 | — | 返回行明细、`tax_amount`、核销对象 |
| TASK-B103 ✔ | 自动编号（`next-number`、过账时推进） | §2.4 | — | 并发两次过账使用同一预览号：一次成功、一次唯一约束错误 |
| TASK-B104 ✔ | 往来单位扩展字段 + `summary` + 列表 `with=balance` | §2.8 | — | 现有往来单位接口的旧调用不受影响 |
| TASK-B105 ✔ | 收付款 `account_code` `reference` `method` `memo` `credit_applications` | §2.9 | TASK-B111（`credit_applications` 部分） | 不传 `account_code` 时仍记 `1000`；`credit_applications` 失败整笔回滚 |
| TASK-B111 ✔ | 贷项通知单（AR / AP）+ settle 扩展 | §2.6 | TASK-B102 | 由发票开出时自动核销；贷项可分配到其他发票 |
| TASK-B112 ✔ | 作废（冲销分录） | §2.5 | TASK-B102 | 有核销时拒绝；期间锁定时拒绝；冲销后总账余额回到作废前 |
| TASK-B113 ✔ | 单据会计分录接口 | §2.10 | — | 作废单据返回两组分录 |
| TASK-B114 ✔ | 业务线设置 | §2.11 | TASK-B103 | 修改前缀后 `next-number` 立即反映 |
| TASK-B121 | 报价单、订单 CRUD、状态迁移、转换回写 | §2.3 | TASK-B102 | 非法状态迁移 409；部分开票后订单 PUT 409 |
| TASK-B122 | 税额预览 | §2.7 | — | 与过账结果逐分一致（同一测试数据对比） |
| TASK-B131 | 账龄 | §2.12 | TASK-B101 | 两种依据、截止日回溯正确 |
| TASK-B132 | 对账单 | §2.13 | TASK-B131 | 期初 + 借 − 贷 = 期末 |
| TASK-B133 | 催收记录 | §2.14 | — | 非作者删除 403 |
| TASK-B134 | 付款计划、批量付款 | §2.14、§2.16 | TASK-B105 | 批量中任一失败全部回滚 |
| TASK-B135 | 工作台汇总 | §2.15 | TASK-B101 | 数值与各列表接口一致 |

## 3. 前端任务

每个任务的**必读文档** = AI-IMPLEMENTATION-RULES + BL-00 + 对应页面文档开头的「必读最小文档集合」（下表只列额外项）。**允许修改** 默认 = 该页面的新文件（`web/src/pages/ar/*`、`web/src/pages/ap/*`、`web/src/pages/bl/*` 共用件）、`lib/api.ts` 中新增对应接口函数与类型、`lib/types.ts` 新增类型、`i18n.tsx` 追加页面文档列出的新 key；**禁止修改** 默认 = 现有 key 的译文、现有接口函数的签名与请求体构造（只能新增函数）、其他页面文件。

| Task | 目标 | 页面文档 | 前置（前端 / 后端） | 额外允许修改 | 验收 | 回归范围 |
|---|---|---|---|---|---|---|
| TASK-100 | 业务线组件与 5 个模板骨架，加入 `/__ui` 展示页 | components/08、T-DOCLIST、T-DOC、T-HUB、T-PARTY360、T-AGING | 全局阶段 1–3 | `web/src/ui/*` 新组件 | 各组件文档第 15 项；各模板「验收」节在展示页上验证 | 全局组件展示页 |
| TASK-101 | Rail 业务线分组、嵌套路由、旧路由重定向、列表状态恢复工具 | BL-00 §3～§4 | TASK-100 | `shell/Rail.tsx`、`App.tsx` 路由表 | UI-BL-010～027 逐条；旧书签 `/ar?view=receipt` 打开收款新建页 | 全部导航项；全局搜索跳转 |
| TASK-102 | 发票：列表、新建、详情（BL-1 范围：不含作废、贷项、打印、转换入口） | P-AR-INVOICE | TASK-101 / B101 B102 B103 B104 | — | 页面文档 §19 中标注 BL-1 的条目 | 过账后报表页数字正确；全局搜索打开发票 |
| TASK-103 | 收款：列表、新建（核销一体化）、详情（已核销 / 待核销、撤销） | P-AR-RECEIPT | TASK-102 / B105 | — | T-DOC §13 第 4 条；页面文档 §19 | 发票余额与状态随收款变化 |
| TASK-104 | 客户：列表、360（交易、未结单据、资料）、新建 | P-AR-CUSTOMER | TASK-103 / B104 | — | 页面文档 §19（BL-1 条目） | 新建客户后在发票客户选择器中出现 |
| TASK-105 | 应收工作台（BL-1 版：KPI + 发票 / 收款两节点 + 待办 A/B/D） | P-AR-HUB | TASK-104 | — | 页面文档 §19（BL-1 条目） | — |
| TASK-112～115 | AP 对应页面（账单、付款、供应商 360、应付工作台 BL-1 版） | P-AP-BILL、P-AP-PAYMENT、P-AP-VENDOR、P-AP-HUB | 对应 AR 任务 | — | 同 AR | 同 AR |
| TASK-121 | 贷项通知单（AR / AP）；发票 / 账单详情的「开具贷项通知」；收款核销表中的贷项行 | P-AR-CREDIT、P-AP-CREDIT | TASK-103、113 / B111 | 发票、账单、收付款页面文件 | 页面文档 §19 | 发票余额、账龄（若已上线） |
| TASK-122 | 作废与会计分录抽屉（全部过账类单据） | T-DOC §5～§6 及各单据页 | TASK-121 / B112 B113 | 同上 | UI-TPL-DOC-035、040～042 | 报表数字在作废后复原 |
| TASK-123 | 打印版式路由（发票、贷项、报价、订单） | T-DOC §10 | TASK-122 | — | T-DOC §13 第 5 条 | — |
| TASK-124 | 应收 / 应付设置页 | P-AR-SETTINGS、P-AP-SETTINGS | TASK-101 / B114 | — | 页面文档 §19 | 新建单据的预填编号 |
| TASK-125 | 列表导出 CSV（v0.45：客户、供应商已完成，另有 Excel 与 PDF；单据列表未做） | UI-TPL-DOCLIST-010 | TASK-102 | 全部业务线列表 | Excel 打开不乱码 | — |
| TASK-131 | 报价单（列表、新建、编辑、详情、状态动作、转换出口） | P-AR-QUOTE | TASK-123 / B121 B122 | — | 页面文档 §19 | — |
| TASK-132 | 销售订单 + 发票页的「由订单转入」明细列 | P-AR-ORDER、P-AR-INVOICE（转入部分） | TASK-131 | 发票页面文件 | BL-00 §7 转换表逐行 | 订单状态随开票变化 |
| TASK-133 | 采购订单 + 账单页的「由订单转入」 | P-AP-ORDER、P-AP-BILL（转入部分） | TASK-132 | 账单页面文件 | 同上 | 同上 |
| TASK-134 | 税额预览接入全部录入页（取代过账前显示 —） | UI-BL-054 | TASK-131 / B122 | 全部业务线录入页 | 改数量 400ms 后税额更新；预览失败显示提示 | 过账结果与预览一致 |
| TASK-141 | 账龄（AR / AP） | P-AR-AGING、P-AP-AGING | TASK-104、114 / B131 | — | T-AGING §2 | — |
| TASK-142 | 对账单（单个、批量打印） | P-AR-STATEMENT | TASK-141 / B132 | — | 期初 + 借 − 贷 = 期末（界面数值） | — |
| TASK-143 | 催收记录（360 Tab、账龄抽屉） | P-AR-CUSTOMER、P-AR-AGING | TASK-141 / B133 | 两页文件 | UI-TPL-P360-007 | — |
| TASK-144 | 付款计划视图、批量付款 | P-AP-AGING、P-AP-PAYBILLS | TASK-141 / B134 | — | 页面文档 §19 | 生成的付款单在付款列表中出现 |
| TASK-145 | 工作台完整版（全部节点与待办，切换到 hub 接口） | P-AR-HUB、P-AP-HUB | TASK-131～144 / B135 | — | 页面文档 §19（全部） | — |
| TASK-190 | 删除旧 `ArPage.tsx`、`ApPage.tsx`、`PartiesPage.tsx` 中不再使用的代码与样式 | — | TASK-101～145 | 删除上述文件及 `styles.css` 中仅它们使用的规则 | `rg ArPage` 无引用；构建通过 | 全部业务线页面 |
| TASK-191 | 业务线验收（AR / AP 镜像一致性） | BL-00 UI-BL-001 | 全部 | 只改缺陷 | 逐页对照 §2.3 镜像表：同一操作的快捷键、按钮位置、列宽一致 | 全部 |

## 4. 每个任务的报告

按 AI-IMPLEMENTATION-RULES 的任务报告格式；另须列出：使用的后端接口（路径 + 方法）、新增 i18n key 清单、对应页面文档 §19 中通过 / 未通过的条目编号。
