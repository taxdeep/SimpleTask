# Citus UI/UX 设计规范

本目录是 Citus 前端（`web/`）界面改造的完整设计规范。它面向两类读者：

- **审阅设计的人**：从 [00-Design-Principles.md](00-Design-Principles.md) 与 [01-UI-Audit.md](01-UI-Audit.md) 开始，再看 [14-Design-Decisions.md](14-Design-Decisions.md)（决策、例外、待确认事项）。
- **实现设计的开发 AI**：**先读 [AI-IMPLEMENTATION-RULES.md](AI-IMPLEMENTATION-RULES.md)**，然后只读被分配任务指定的文档（任务在 [12-Implementation-Guide.md](12-Implementation-Guide.md) §6）。

> **与现状的差异（2026-12-24，v0.31）**：规范以 v0.04 为基线，之后界面已多次改动。
> 应收应付已合并为共用的列表、表单和详情页（v0.27），另有报表、凭证、工资、编号、支票等新页面。
> 文中的「现有源文件」「现有行为」和任务状态可能已过时，**以源码为准**；设计原则、Token 和组件规则仍可参考。

## 范围

- 包含：`web/src` 下全部页面与公共组件的外观、布局、交互、键盘行为、状态与验收条件，以及实施任务拆分。
- 不包含：后端、数据库、业务规则、计算逻辑、部署。规范明确禁止实现者改动这些内容。**例外**：应收 / 应付业务线（`business-lines/`）需要新的后端能力，列在 [business-lines/BL-01-Backend-Requirements.md](business-lines/BL-01-Backend-Requirements.md)，由后端任务（TASK-B1xx）实现；前端任务仍不得改后端。
- 目标环境：桌面浏览器，视口 1024×600 及以上；Windows 100% / 125% / 150% 缩放。

## 文档地图

```
README.md                     本文件
AI-IMPLEMENTATION-RULES.md    开发 AI 执行指南：禁令、继承与冲突规则、遇到不确定时怎么办、任务报告格式
00-Design-Principles.md       目标与禁止的风格
01-UI-Audit.md                现状审查：技术栈、组件、流程、不一致、保留/替换结论
02-Design-Tokens.md           颜色 / 字体 / 尺寸 / 间距 / 密度 / 图标 —— 一切数值的唯一来源
03-Layout-System.md           Application Shell、导航、TopBar、PageHeader、Toolbar、Body、ActionBar、StatusBar、表单布局
04-Component-Library.md       组件清单与通用规则
  components/01-buttons.md            Button、IconButton、Menu、SegmentedControl
  components/02-inputs.md             Field、Input、Select、ComboBox、DatePicker、Checkbox、SearchBox
  components/03-accounting-inputs.md  MoneyInput、ExchangeRateInput、CurrencySelector、科目/客户/供应商/税码选择器、ItemSelector（预留）
  components/04-navigation.md         Tabs、FilterBar
  components/05-document.md           DocumentLayout、DocumentHeader、TotalsPanel、ActionBar、StatusBadge、Panel
  components/06-overlays.md           Dialog、ConfirmDialog、Drawer、Toast、Tooltip
  components/07-feedback.md           反馈渠道总表、MessageBar、Loading、EmptyState、ErrorState
  components/08-business-line.md      SplitButton、DateRangePicker、ProcessFlow、Timeline（业务线）
05-Data-Grid.md               只读表格与可编辑表格（含完整键盘行为矩阵）
06-Keyboard-Interaction.md    全局快捷键与焦点管理
07-Action-System.md           按钮的位置、顺序、文案、禁用、确认、操作后行为
08-Page-Templates.md          模板清单与组合规则
  templates/T-LIST.md  T-MASTER.md  T-TXN.md（含 T-JOURNAL）  T-ALLOC.md
  templates/T-REPORT.md  T-RECON.md  T-SETTINGS.md  T-DASH.md  T-DIALOG.md  T-AUTH.md
  templates/T-DOCLIST.md  T-DOC.md  T-HUB.md  T-PARTY360.md  T-AGING.md（业务线）
09-Accounting-Display.md      金额、币种、汇率、借贷、税额、状态、大金额的显示规则
10-Responsive-Design.md       断点、目标分辨率对照表、缩放
11-Performance-Requirements.md  卡顿/闪烁成因与性能指标
12-Implementation-Guide.md    目录结构、编码约定、迁移策略、i18n key、任务清单
13-Acceptance-Checklist.md    验收清单
14-Design-Decisions.md        设计决策记录、待确认事项、例外登记
15-Page-Coverage-Matrix.md    页面覆盖清单
business-lines/BL-00-Overview.md   业务线总纲：单据类型、状态机、路由、导航、转换（销售与应收 / 采购与应付）
business-lines/BL-01-Backend-Requirements.md  业务线需要的后端能力与接口契约
business-lines/BL-02-Tasks.md      业务线任务清单（取代 TASK-041/042/046）
business-lines/BL-03-Common-Keys.md 业务线通用文案 bl.*（唯一来源）
pages/README.md               逐页文档的约定与索引
pages/P-*.md                  每个真实页面一份（19 节固定结构）
pages/RESERVED.md             系统不存在的页面与功能的预留约定
```

## 规范的层次

```
全局规范（00–11） → 组件规范（components/、05） → 页面模板（templates/） → 页面规范（pages/）
```

下层继承上层；更具体的一层在**明确声明例外**时优先。完整规则见 AI-IMPLEMENTATION-RULES §3。所有例外登记在 14 §3。

## 规则的写法

- 每条规则有唯一且稳定的编号（如 `UI-GRID-082`、`UI-BUTTON-030`、`UI-PAGE-AR-INVOICE-003`）。编号一经发布不复用、不改变含义；废弃的规则保留编号并标注「已废弃」。
- 级别：**MUST** 必须；**MUST NOT** 禁止；**SHOULD** 默认执行，偏离须说明；**MAY** 可选。
- 每个参数只在一处定义（02），其余文档用 Token 名或编号引用。
- 组件 ID 以 `C-` 开头，模板 `T-`，页面 `P-`，对话框实例 `D-`，任务 `TASK-`，设计决策 `DD-`，待确认事项 `OQ-`。

## 修改本规范

1. 改数值 → 只改 02。
2. 改组件行为 → 改对应组件文档，并检查引用它的模板与页面。
3. 新增例外 → 在页面 / 模板文档中写明，并登记到 14 §3。
4. 待确认事项有了结论 → 更新 14 §2 的状态，并修改受影响的文档（14 §2 每条都列出了受影响的文档）。
5. 新增页面 → 按 pages/README.md 的 19 节结构写文档，更新 15 与 pages/README.md 的清单，并在 12 增加任务。

## 设计基线

- 源码基线：提交 `7ea359f`（Citus v0.04）。规范中所有「现有行为」均指该提交的行为。
- 基线之后源码有变化时，以 AI-IMPLEMENTATION-RULES AI-RULE-025 处理，并更新相应页面文档。
