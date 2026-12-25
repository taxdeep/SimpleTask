# 03 · 行业对标（Industry Benchmarking）

> **浏览器实测更新（2026-12-25）**：Citus 一栏中的快捷键与离开确认已实测。需要更正一点：4.4 节把 `idempotency_key` 列为已做到，但银行、转账、核销没有这层保护，单据重试也不能返回原单据（WEB-004、WEB-005、WEB-013）。
> 环境：隔离测试服务器（v0.37，合成数据：300 客户、2,000 张发票、约 5,200 张凭证、600 笔银行交易），Chrome 159，部分在 Edge 159 重复。问题编号与全文见 [17 问题清单](17-Issue-Register.md)；实施顺序以 [18 路线图](18-Implementation-Roadmap.md) 为准，本章中的顺序只反映单一专题。

## 0. 依据与限制

- **没有实机操作任何一款对标产品。** 没有 QuickBooks Online、Xero、NetSuite、Business Central、ERPNext、Odoo 的账号，全部内容来自 2026-12-25 检索到的公开文档。"文档这样写"不等于"实际好用"，也没有测过速度。
- Business Central 的页面取得了全文；其余页面由抓取工具读取后转述，按键组合照录，说明文字可能是意译。个别长页面只读到前一部分（Odoo 的几页尤其如此）。
- Xero Central（官方帮助中心）的页面由脚本渲染，抓取结果为空。Xero 的快捷键只能取自 Xero 员工在官方 Product Ideas 论坛的回复，**不是完整清单**。
- QuickBooks Online 在 2026-04 宣布新增 50 多个快捷键 [Q3]，但完整清单只在产品内（`Ctrl+Alt+?`）提供。下表的 QBO 按键来自 2026-08 更新的帮助文章 [Q1] 和 2020 年的读屏器文章 [Q2]，后者可能已变。
- 标记：`[Q1]` 等 = 文末"已打开的来源"；〔搜索〕= 只在搜索结果里见到，没有打开原页；〔常识〕= 一般知识，没有来源；"未见记载" = 打开的页面里没有写，不代表产品没有。
- Citus 一栏来自当前源码（v0.37，路径相对 `web/src/`）；快捷键部分已在浏览器中核对。

---

## 1. 快捷键对照（本章重点）

键位均为 Windows。QBO 帮助文章注明部分键在 Firefox / Chrome 中要多按 `Shift`，表中取 Chrome 的写法。

### 1.1 导航与新建

| 动作 | Citus 现状 | Business Central [B1] | QBO | Xero | NetSuite [N1] | Frappe / ERPNext [F1] | Odoo [O1] | Google Sheets [G1] |
|---|---|---|---|---|---|---|---|---|
| 全局搜索 | `Ctrl+K`、`/`（`components/GlobalSearch.tsx:196,200`） | `Alt+Q`（Tell Me） | `Ctrl+Alt+F`（查交易）[Q2] | `/` [X1] | `Alt+G` | `Ctrl+K`、`Ctrl+G` | `Ctrl+K`（命令面板） | `Alt+/`（工具查找） |
| 当前列表内搜索 | 无。`Ctrl+F` 只写在 `ui/SearchBox.tsx:64`，业务页面没有用这个组件 | `F3` | `Ctrl+F` = 浏览器查找 [Q1] | 未见记载 | `Alt+Shift+G` | 未见记载 | `Alt+Q` | `Ctrl+F` |
| 筛选面板 / 按当前单元格的值筛选 | 无 | `Shift+F3` / `Alt+F3` | 未见记载 | 未见记载 | 未见记载 | 未见记载 | 未见记载 | `Ctrl+Alt+R`（筛选下拉） |
| 新建 | `Alt+N` 打开"＋ New"面板（`components/CreateMenu.tsx:51-60`） | `Alt+N`（新建当前页类型的记录） | 未见"打开新建菜单"的键 | "+"菜单各项有快捷键（2026-04 起），键位没取到 [X2] | 未见记载 | 从 Awesomebar 新建 [F2] | `Alt+C` | — |
| 新发票 | 经 `Alt+N` 面板 | 未见专用键 | `Ctrl+Alt+I` [Q2] | `/i` 后选 Create new invoice [X1] | 未见专用键 | 未见专用键 | 未见专用键 | — |
| 新账单 / 费用 / 支票 | 经 `Alt+N` 面板 | 未见专用键 | 费用 `Ctrl+Alt+X`、支票 `Ctrl+Alt+W`；账单未见 [Q2] | 见"新建"行 | 未见专用键 | 未见专用键 | 未见专用键 | — |
| 收款 | 经 `Alt+N` 面板 | 未见专用键 | `Ctrl+Alt+R` [Q2] | 见"新建"行 | 未见专用键 | 未见专用键 | 未见专用键 | — |
| 新日记账凭证 | 经 `Alt+N` 面板 | 未见专用键 | 未见专用键 | 见"新建"行 | 未见专用键 | 未见专用键 | 未见专用键 | — |
| 上一条 / 下一条记录 | 无 | `Ctrl+↑` / `Ctrl+↓` | 未见记载 | 未见记载 | 未见记载 | 未见记载 | `Alt+P` / `Alt+N` | — |
| 切换公司 | 无键，鼠标点 `CompanySwitcher` | `Ctrl+O` | 未见记载 | 未见记载 | 未见记载 | 未见记载 | 未见记载 | — |
| 页面分区间跳转 | 无（规格 UI-KEY-013 的 `F6` 未实现） | `F6` / `Shift+F6` | 未见记载 | 未见记载 | `Alt+Shift+字母`（子页签） | 未见记载 | `Alt+1–9`（菜单） | `Ctrl+Alt+.` / `Ctrl+Alt+,` |
| 查看全部快捷键 | **无** | 按 `Alt` 显示键位提示 | `Ctrl+Alt+?` [Q3] | 未见记载 | 未见记载 | `Shift+/`；按 `Alt` 显示更多 | 按住 `Alt` 显示 | `Ctrl+/` |

### 1.2 保存与过账

| 动作 | Citus 现状 | Business Central [B1] | QBO | Xero | NetSuite | Frappe | Odoo | Sheets |
|---|---|---|---|---|---|---|---|---|
| 保存 / 提交 | `Ctrl+Enter` = 过账（`components/DocForm.tsx:277`、`pages/JournalEntryPage.tsx:466`、`pages/ChequeFormPage.tsx:269`、`pages/DocPaymentPage.tsx:203`） | `Ctrl+Enter` = 保存并关闭；`F9` = 过账 | `Alt+Shift+S` 保存 [Q1]；`Ctrl+Alt+D` 保存并关闭 [Q2] | `Ctrl+Alt+A` 批准 [X3]；`Alt+Shift+C` 保存并关闭 [X1] | 未见记载 | `Ctrl+S`（当前页主操作） | `Alt+S` | `Ctrl+S`（本来就自动保存） |
| 保存 / 过账并新建 | `Ctrl+Shift+Enter`（同上四处） | `Alt+Shift+N`（OK & New）；`Alt+F9`（过账并新建） | `Ctrl+Alt+S` [Q2] | `Ctrl+Alt+O`（批准并再建一张）[X3] | 未见记载 | 未见记载 | 未见记载 | — |
| 过账并打印 | 无 | `Shift+F9` | 打印 `Ctrl+Alt+P` [Q2] | `Ctrl+Alt+R`（批准并打印 PDF）[X3] | 未见记载 | 未见记载 | 未见记载 | `Ctrl+P` |
| 放弃修改 | 无键；离开时确认（`lib/leaveGuard.ts`） | `Esc` 关闭页面 | `Ctrl+Alt+C` 取消 [Q2] | 未见记载 | 未见记载 | 未见记载 | `Alt+J` | `Ctrl+Z` |

### 1.3 明细行录入

| 动作 | Citus 现状（`components/LineGrid.tsx`） | Business Central [B1] | QBO [Q1] | Xero | NetSuite [N1] | Sheets [G1] |
|---|---|---|---|---|---|---|
| 新增行 | 末行按 `Enter` 自动加行（`:251` 起） | `Ctrl+Insert`；可编辑列表 `Alt+N` | 未见记载 | 无键，Tab 到"Add new line"再按 Enter〔搜索〕 | `Enter` = 保存该行并到下一行 | `Ctrl+Alt+=` |
| 在中间插入行 | 只有日记账：`Ctrl+Insert`（`pages/JournalEntryPage.tsx:340`） | `Ctrl+Insert` | 未见记载 | 未见记载 | 未见记载 | `Ctrl+Alt+=` |
| 删除行 | **无键，只能点 ✕**（`:353-359`） | `Ctrl+Delete` | 未见记载 | 未见记载 | 未见记载 | `Ctrl+Alt+-` |
| 复制上一行同列的值 | 无键；有鼠标填充柄 | `F8` | 未见记载 | 未见记载 | 未见记载 | `Ctrl+D`（向下填充） |
| 复制整行 | 只有日记账：`Ctrl+D`（`JournalEntryPage.tsx:335`） | 行复制粘贴 `Ctrl+C` / `Ctrl+V` | 批量录入页的行菜单有 Duplicate [Q5] | 未见记载 | 未见记载 | `Ctrl+C` / `Ctrl+V` |
| 行上移 / 下移 | 只有日记账：`Ctrl+Shift+↑/↓` | 未见记载 | 未见记载 | 未见记载 | 未见记载 | 未见记载 |
| 上下行同列移动 | `↑` / `↓` | `↑` / `↓` | 凭证行 `↑` / `↓` | 未见记载 | 未见记载 | `↑` / `↓` |
| 打开下拉 | `Alt+↓`（`components/Combobox.tsx`） | `Alt+↓` | `Alt+↓` | 未见记载 | `↓`（多选按钮） | — |
| 明细区最大化 | 无 | `Ctrl+Shift+F12` | 未见记载 | 未见记载 | 未见记载 | `Ctrl+Shift+F`（收起工具栏） |

Frappe 子表的行间移动键 `Ctrl+↑/↓` 只见于 2015 年的社区帖 [F3]，官方快捷键页 [F1] 没有列出任何表格键。Odoo 的快捷键页 [O1] 也没有明细行的键。

### 1.4 日期与金额

| 产品 | 日期快捷输入 | 金额框算式 |
|---|---|---|
| Citus | `ui/DatePicker.tsx:283-296`：`T` 今天、`+` / `-` 前后一天、`MMDD`、只输入日。但约 26 处仍是原生 `type="date"`，没有这些键（银行、转账、对账、税务、工资页） | 日记账与工资可以输入 `1200/12`（`lib/calc.ts`）；发票、账单、支票、收付款不行（`DocForm.tsx`、`ui/MoneyInput.tsx` 未引用 `evalAmount`） |
| Business Central [B2] | `t` 今天、`w` 工作日期、`p2` 第 2 个会计期间、两位数 = 日、四位数 = 日月 | 数量框可写 `19+19` |
| QBO [Q1] | `+` / `-`、`T` 今天、`W` / `K` 周首 / 周末、`M` / `H` 月首 / 月末、`Y` / `R` 年首 / 年末 | Amount、Rate 框 `+ - * / ( )`，Tab 计算 |
| Xero | `t` 或 `+0` 今天；到期日 `+30`〔搜索〕 | 未见记载 |
| NetSuite [N1] | `Alt+T` 今天、`Alt+Y` 昨天、`Alt+M` 本月末、`Alt+L` 上月末、`Alt+Home` / `Alt+End` 所选月首 / 末 | 金额框四则运算 |
| Sheets [G1] | `Ctrl+;` 插入今天 | 公式 |

QBO 与 NetSuite 都提供"月末"键，对会计最有用：分录、对账单日期、计提多半落在月末。

### 1.5 从对照得出的键位结论

1. **Citus 的 `Ctrl+Enter` / `Ctrl+Shift+Enter` 应保留。** 与 Business Central 的 `Ctrl+Enter` 一致，浏览器不占用，四种录入页已经统一。不必改成 `Ctrl+S`。
2. **不要学 QBO / Xero 的 `Ctrl+Alt+字母`。** 在加拿大法语、Multilingual Standard 等键盘上，`Ctrl+Alt` 等同于 `AltGr`，用来输入 `@ [ ] { }` 等字符，会误触发〔常识〕。Citus 的用户在加拿大，风险实际存在。规格"页面专属键只能用 `Alt+字母`"（`docs/ui-design/06-Keyboard-Interaction.md` UI-KEY-002）更稳妥。
3. **补 `Ctrl+Delete` 删除行。** Business Central 有此键，Citus 自己的规格也写了（`05-Data-Grid.md` UI-GRID-071），但实现里没有。`LineGrid.tsx:21` 的注释称"空格按 Backspace 删除行"，文件中没有对应代码。
4. **`Ctrl+D` 有两种含义，要统一。** 规格 UI-GRID-073 与 Google Sheets 都是"向下填充"，日记账实现却是"复制整行"（`JournalEntryPage.tsx:335`，提示文字 `lib/i18n.tsx:778`），而 `lib/i18n.tsx:2032` 的提示又写"向下填充"。建议 `Ctrl+D` 归向下填充，复制整行另选键。已有用户习惯，改动前需要确认。
5. **单字母键只在字段内使用。** `T`、`M`、`H` 这类键放在日期框内没有问题；放在全局则受 WCAG 2.1.4 约束（要能关闭、能改键，或只在组件获得焦点时有效）[W1]。现有的全局 `/` 属于这一类：它在输入框外生效，按该条款应能关闭或改键，不过已有等价的 `Ctrl+K`。
6. **应有一处列出全部快捷键。** QBO、Frappe、Sheets 都有一个键打开清单，Odoo 与 Business Central 在界面上直接显示键位。Citus 只在按钮的 `title` 和日记账底部的提示里写了一部分。

---

## 2. 各产品要点

### 2.1 QuickBooks Online

- **导航与新建**：`+ Create` 菜单；2025-11 起悬停展开、误点不关闭，可以固定应用、书签可在新标签页打开 [Q4]。Citus 的"＋ New"面板已经是同一思路，按 Sales / Purchases / Bank / Other 分四列。
- **批量录入**：Batch transactions 只在 Advanced 版提供；一次只能录一种类型（账单或费用），行菜单可复制，按 Save 一次保存全部 [Q5]。产品页称可以从 Excel 直接粘贴 [Q6]，但帮助文章没有写到，社区里有相反的回答〔搜索〕，实际能力存疑。
- **银行流水**：页签 Pending / Posted / Excluded；付款方和科目可以在行内改；匹配用绿 / 蓝两级表示把握程度；高把握的交易成组，展开 Review 后可以整组过账 [Q7]。每页最多 300 条，支持冻结列与斑马纹 [Q4]。
- **对账**：勾选交易直到差额为 0，可以保存后续做，按科目查看历史 [Q8]。这与 Citus 的 `ReconcilePage` 是同一模式，Citus 还多了"撤销上一次"。
- **自动保存**：2026-02 的发布说明写明，销售、费用、会计表单在误关浏览器或离开页面时保护未保存的数据 [Q4]。但 2026-08 官方社区经理仍答复"没有自动保存或草稿" [Q9]。**两处互相矛盾**，可能是分批开放，无法判定。
- **会话**：无操作默认 1 小时登出，可以设为 1 / 2 / 3 小时 [Q9]。
- **密度**：只有会计科目表有 Compact 选项。社区里有会计抱怨报表"五条菜单栏，只剩约 10 行"，官方答复是布局固定 [Q10]。这是**反例**：信息密度是专业用户真实的不满点。

### 2.2 Xero

- **导航**：`/` 打开搜索，再输入字母直达（`/i` 发票 [X1]；`/b` 账单、`/c` 联系人、`/d` 仪表盘〔搜索〕）。
- **批准按钮带后续动作**：Approve、Approve & add another、Approve & print PDF、Approve & email，各有快捷键 [X3]。对照：Citus 有"过账"和"过账并新建"。
- **Cash coding**：表格形式批量给银行流水定科目，每次最多 200 行，只在较高的套餐提供 [X4]；用全选框再取消个别行，或用 Shift 点击选一段 [X5]。
- **Find & Recode**：按科目、税率、日期等条件找出交易行，批量改科目；仅限 Adviser 角色，改动留有记录。用户抱怨不能撤销〔以上均为搜索，来自第三方与论坛〕。
- **自动保存的反面教训**：新版发票选定客户后每隔几秒自动存草稿 [X6]。"允许关闭自动保存"的建议有 487 票，投诉包括：产生重复发票、发票号被改写、草稿被别人改动后看不到原版本、历史记录写着"两分钟编辑 100 次"；Xero 答复没有取消的计划 [X7]。
- **一键批量 OK**：2023 年称没有开发计划，2025-11 改称开发中 [X8]。

### 2.3 NetSuite

- **全局搜索前缀**：`cu:max` 只查客户，`inv:115` 查发票；前缀首字母大写（`In:115`）直接以编辑状态打开；数字默认精确匹配，用 `%` 模糊匹配 [N2]。
- **列表**：保存的搜索可以设为列表的 View 供他人选用，按角色限制 [N3]；可以自定义列、顺序、标签和筛选字段 [N4]；列表工具栏有行内编辑开关，可导出 CSV / Excel / PDF [N5]。
- **单据关系**：多数记录有 Related Records 子页签，带链接；System Information 下有 System Notes，记录修改明细 [N6]。
- **并发**：自定义记录可启用乐观锁，冲突时提示 "Record was changed by a different user. Please reload and try again." [N7]。标准交易页面的提示未见专页说明。
- **银行匹配**：Match Bank Data 页分为 Match Suggestions / Transactions to Match / Excluded Transactions，提交后再到 Reconcile 页 [N8]。

### 2.4 Microsoft Dynamics 365 Business Central

文档最完整，也最接近"专业会计整天录入"的场景。

- **Tell Me**（`Alt+Q`）：一处查找页面、报表、**当前页的动作**、业务数据和帮助；直接按 Enter 打开第一项 [B3]。
- **Quick Entry**：`Enter` 只在"要填的字段"间移动，`Tab` 走全部字段；哪些字段算在内由用户自己定；`Ctrl+Shift+Enter` 跳出明细表 [B1][B2]。
- **Excel 粘贴**：可编辑列表直接 `Ctrl+V`，列必须**完全一致**，遇到无效值就停下并报错 [B4]。Citus 从焦点所在的列开始填、列数不必一致（`LineGrid.tsx:219-243`），在这一点上更宽松。
- **Edit in Excel**：通过 Excel 加载项编辑，再 Publish 回系统；需要安装加载项，Mac 桌面版 Excel 不支持 [B5]。
- **列表**：筛选可以存为 View，跟随用户跨设备 [B6]；筛选语法 `1100..2100`、`1200|1300`、`<>0` 可以直接输入 [B7]；个人可以改列宽、列显示、顺序和冻结列，不影响他人 [B8]。
- **保存**：没有保存按钮，离开字段即存，右上角显示 Saving / Saved / Not Saved [B9]。单据仍须另外过账。
- **过账预览**：Preview Posting 显示将要产生的分录，不真正过账 [B10]。
- **并发**：第二个保存者看到 "Another user has modified the record for this <Table Name> after you retrieved it from the database." 需要重新输入 [B11]。
- **会话**：网页客户端默认空闲 20 分钟关闭 [B12]。
- **对账**：左右两栏，左为银行对账单行，右为账面分录；自动匹配、手动匹配、只看未匹配；已匹配的行变绿；有测试报表；过账后可以 Undo [B13]。
- **关联查询**：Find Entries（`Ctrl+Alt+Q`）按单据号与日期列出全部相关单据和分录 [B14]。
- **移动端**：手机上没有工作表页面和多选，手机与平板都没有 Tell Me 与按列筛选 [B15]。微软也承认密集的会计操作不适合手机。

### 2.5 ERPNext / Frappe

- **单据状态**：Draft → Submitted → Cancelled。提交后关键字段锁定；要改就先取消，再 Amend 生成新草稿，用 "Amended From" 关联原单，原单留在审计记录中 [F4]。Citus 的"更正凭证"（冲销并重做，`JournalDetailPage.tsx:108-111,159-162`）已有同样的可追溯性。
- **Connections**：表单上显示关联的单据类型，可以从那里直接新建 [F5]。
- **Awesomebar**：同一输入框负责跳转、搜索、新建，还能算数 [F2]。
- **保存筛选**：列表侧栏可以命名保存筛选 [F6]。
- **银行对账**：只有参考号相同才自动匹配；文档强调"先找现有单据，再新建"以免重复付款 [F7]。
- **并发**：保存过期的表单会报 "Document has been modified after you have opened it" [F8]，靠修改时间戳判断。这是社区帖，没有找到官方说明。

### 2.6 Odoo

- **Smart buttons**：表单顶部的按钮显示相关记录，点击查看 [O2]。
- **收藏的搜索**：筛选加分组可以命名保存，设为默认或共享 [O3]。
- **发票**：草稿不影响账务；确认后生成分录与编号；修改需要 Reset to draft；Journal Items 页签直接看分录 [O4]。
- **银行匹配**：每行最多两个建议按钮；对账模型以按钮形式出现，点一下生成对方分录 [O5]。
- **导入**：先 Test 再 Import；导入不可撤销；用 External ID 避免重复建记录 [O6]。
- **并发**：论坛帖称两人改同一字段时后保存者覆盖前者，且没有提示；另有回答称 9.0 起有检查机制 [O7]。没有官方结论，按**反例**看待。
- **自动保存**：16 版起离开表单自动保存〔搜索〕。

### 2.7 Google Sheets

- 只借鉴**表格键盘习惯**：`Ctrl+D` 向下填充、`Ctrl+Enter` 填满所选区域、`Ctrl+Alt+=` / `Ctrl+Alt+-` 增删行、`Ctrl+Shift+V` 只粘贴值、`Ctrl+Z`、`Shift+Space` 选整行、`Ctrl+/` 快捷键清单 [G1]。注意 `Ctrl+Enter` 与 Citus 的"过账"冲突，不可照搬。
- 实时共同编辑和单元格编辑历史 [G2] 适合表格，不适合会计单据。

---

## 3. 横向比较

### 3.1 草稿、提交、作废

| 产品 | 未过账的单据 | 过账后修改 | 未保存内容的保护 |
|---|---|---|---|
| Citus | 没有草稿（既定决策 OQ-01，`14-Design-Decisions.md:134`）；对账、工资、智能录入有草稿 | 作废生成冲销；凭证可以"更正" | 站内离开和关闭页面时确认（`lib/leaveGuard.ts`） |
| Business Central | 未过账单据，逐字段保存 | 过账后以冲销 / 贷项处理〔常识〕 | 字段级自动保存 |
| QBO | 官方说法不一（2.1） | 可以直接编辑已保存的交易（`Alt+E` [Q1]） | 2026-02 发布说明称有 |
| Xero | Draft / Submitted / Authorised〔搜索，开发者文档〕 | 编辑或作废〔常识〕 | 每隔几秒存草稿 |
| ERPNext | Draft | 取消后 Amend | 未见记载 |
| Odoo | Draft | Reset to draft，锁账期后不行〔搜索〕 | 离开即存〔搜索〕 |

### 3.2 并发修改

| 产品 | 做法 |
|---|---|
| Business Central | 提示记录已被改，要求重新输入 |
| NetSuite | 可选的乐观锁，提示重新载入 |
| Frappe | 时间戳不符即拒绝保存 |
| Odoo | 有静默覆盖的报告，无官方结论 |
| Citus | **不一致**：工资的 UPDATE 带 `version = $n` 条件（如 `modules/payroll/employees.go:444`、`payroll.go:206`、`roe.go:687`）；会计模块的表也有 `version` 列，但只见 `version = version + 1`（如 `modules/accounting/bank/manage.go:154,163`），没有找到比较它的条件。作废、对账等状态操作用了 `FOR UPDATE` 行锁（如 `bizdoc/void.go:49`）。哪些主数据编辑会静默覆盖，由后端相关章节定论 |

### 3.3 会话与重新登录

QBO 默认 1 小时、Business Central 默认 20 分钟空闲后结束。Citus 固定 7 天（`cmd/citus/main.go:111`），打断少得多。但到期后任一请求返回 401 会直接跳到 `/`（`lib/api.ts:583-585`），正在录入的单据没有保存，推断会丢失（浏览器可能先弹离开确认）。

### 3.4 密度与移动端

- 对标产品很少把密度做成全局选项：QBO 只有科目表，Business Central 是宽 / 窄视图切换（`Ctrl+F12`）。Citus 默认 Compact，已经实现两档密度（`ui/density.ts`），但**切换入口只在 `UiShowcasePage` 里**，正式界面没有。默认值正确，入口可以低优先级补上。
- Citus 只支持桌面、最小 1024 宽（`docs/ui-design/10-Responsive-Design.md`）。Business Central 对手机的删减说明这个选择合理。

---

## 4. 模式 → 是否值得 Citus 采用

评判标准：能否减少会计每天的按键、差错或来回翻页。**不采用**装饰性仪表盘、可拖动的小组件、大号指标卡、动画、欢迎语等做法；QBO 近年的可调整首页小组件 [Q11] 也在此列。

### 4.1 值得采用

| 模式 | 谁在用 | 价值 | 为什么 / 怎样用在 Citus |
|---|---|---|---|
| 键盘删除明细行 `Ctrl+Delete`，所有明细表都有 `Ctrl+Insert` | Business Central | 高 | 现在删除只能用鼠标，插入只在日记账。放进 `LineGrid.handleKey`，发票、账单、支票、银行录入同时受益，工作量小 |
| 复制上一行同列的值 | BC `F8`；Sheets `Ctrl+D` | 高 | 多行同科目、同税码很常见。规格已有 UI-GRID-073；先解决 `Ctrl+D` 的冲突（1.5 第 4 点） |
| 所有金额框都能写算式 | QBO、NetSuite、BC（数量框） | 高 | `lib/calc.ts` 已有 `evalAmount`，日记账、工资在用，扩展到单据、支票、收付款即可。税额仍由后端计算 |
| 所有日期框同一套快捷键，并加"月末 / 月首" | QBO、NetSuite | 高 | 把约 26 处原生 `type="date"` 换成 `ui/DatePicker`，再加 `M` / `H`。对账单日期、计提、GST 期间多落在月末 |
| 保存时检查记录版本，冲突时明确提示并保留用户输入 | BC、NetSuite、Frappe | 高 | 工资已经这样做，会计模块的 `version` 列现成。提示要说明"谁、何时改过"，不要像 BC 那样让人全部重输 |
| 过账前预览分录 | Business Central | 中高 | Citus 过账即生效、没有草稿，预览的价值比别家更大。必须由后端用与过账相同的代码计算，前端不得自行推算。先用于外币、多税码和收付款核销 |
| 快捷键清单 | QBO、Frappe、Sheets | 中 | 一个对话框，内容取自 `ui/shortcuts.ts` 的注册表。前提是把各页自写的 `onKeyDown` 收拢进注册表，现在业务页面大多没有用 `useShortcut` |
| 列表搜索键 | BC `F3` | 中 | `Ctrl+F` 的实现已在 `ui/SearchBox.tsx:64`，业务列表改用该组件即可；会截住浏览器查找，应只在有搜索框的列表页生效 |
| 详情页上一张 / 下一张 | BC `Ctrl+↑/↓`；Odoo | 中 | 逐张复核账单时省去来回列表。规格已登记 `[` / `]`；它们是单字符键，要受 WCAG 2.1.4 约束，用 `Ctrl+↑/↓` 更稳妥。顺序取列表 URL 中的筛选与排序 |
| 银行匹配：一页显示建议，按把握程度分级，可整组确认 | QBO、NetSuite、Odoo、Xero | 中 | 智能录入（`IntakeReviewPage`）已有逐行勾选、`↑↓ / 空格 / Enter` 键盘操作。再加"只选高把握行"和把握程度的**文字**标记（不能只靠颜色）。**整组确认必须由人触发，不做自动入账** |
| 对账页"只看未勾选"与按金额查找 | Business Central（Show Nonmatched） | 中 | `ReconcilePage` 已有左右两栏、全选、隐藏截止日后。查差额时最需要的是按金额过滤，改动小 |
| 会话到期时不离开当前页 | —（各产品未见记载；QBO 的抱怨说明有此需要） | 中 | 401 时弹出登录框，登录成功后留在原页，不清空表单。比做自动保存便宜得多 |

### 4.2 有条件采用（先验证需求）

| 模式 | 谁在用 | 建议 | 条件 |
|---|---|---|---|
| 命名保存的筛选 | BC、NetSuite、Odoo、Frappe | 先不建表 | `DocListPage`、`JournalPage` 的筛选已经写在 URL 里，**浏览器书签就是保存的视图**。确有多人共享的需要再做，并存在服务器端 |
| 个人列设置（宽度、显示、顺序） | BC、NetSuite、QBO | 只做列显示与宽度，不做拖动排序 | 现行规格 UI-GRID-008 明确不提供。先统一到一个列表组件，否则每页各做一遍 |
| 搜索前缀（`inv:`、`ven:`） | NetSuite、Odoo（`/ @ # ?`） | 低优先级 | `GlobalSearch` 已按类型分组，每组 5 条。单据量大到结果拥挤时再加 |
| 搜索框里可以执行动作（"新建发票"、"打印"） | BC Tell Me、Frappe | 只加"新建"类动作 | `Alt+N` 面板已覆盖大部分，重复价值有限 |
| 过账 + 后续动作（过账并打印） | Xero、BC `Shift+F9` | 支票可以做 | 支票过账后通常马上打印；发票需要先有邮件发送功能 |
| 批量录入多张账单 / 费用 | QBO Advanced、Xero cash coding | 由智能录入承担 | 对账单读入后逐行定科目，已是 cash coding 的等价物；"多张账单一张表"会牵动税与编号规则，没有明确需求不做 |
| 批量改科目（Find & Recode） | Xero | 仅限 owner / admin，且要先设计撤销 | 对审计影响大：应为每张凭证生成"更正"（现有机制），不能直接改分录；关账期间与已对账行必须拒绝。Xero 用户抱怨的正是不能撤销 |
| `Enter` 只走常用字段（Quick Entry） | Business Central | 用固定顺序，不做个人配置 | 每张单据事先定好顺序即可，个人化配置的维护成本不值得 |
| 明细区最大化 | Business Central | 视 1366×768 下的可见行数决定 | 先压缩单据头，仍不够再做 |

### 4.3 不采用

| 模式 | 谁在用 | 为什么不 |
|---|---|---|
| 每隔几秒自动存草稿到服务器 | Xero | 487 票的投诉说明代价：占用单号、重复单据、历史噪声、静默覆盖他人内容。也与 OQ-01"不做草稿"冲突。若要防丢失，只在本机浏览器暂存未过账的输入并在返回时询问；注意公用电脑，不含工资数据 |
| 离开字段即保存、没有保存按钮 | Business Central、Odoo | 适合主数据卡片，不适合"过账即生效"的单据。会引入大量半成品记录与更多并发冲突 |
| 静默的"后保存者覆盖" | Odoo（论坛报告） | 会丢失他人修改 |
| 已过账单据直接改 | QBO | Citus 用作废与更正保留痕迹，审计上更好，不要退回 |
| AI 高把握自动对账 | Xero JAX [X4]、NetSuite（设置可选，〔搜索〕） | 错配会直接进账。保持"建议 + 人工确认" |
| Edit in Excel 双向回写 | Business Central | 需要加载项与专门的接口、冲突处理，成本远大于收益。粘贴录入和导出已经够用 |
| 实时共同编辑同一张单据 | Google Sheets | 会计单据需要明确的提交人 |
| 整套手机界面 | QBO、BC 应用 | 用户在桌面录入；BC 在手机上也去掉了工作表、多选和高级筛选 |
| `Ctrl+Alt+字母` 快捷键 | QBO、Xero | 与 `AltGr` 冲突（1.5 第 2 点） |
| 可拖动的首页小组件、大号指标卡、浮动助手按钮 | QBO 等 | 占用录入面积，不减少任何一步操作 |

### 4.4 Citus 已经做到、不要改掉的

- "＋ New"面板：`Alt+N` 打开，方向键移动，分四列。
- 日记账的 `=` 自动填平、Excel 多行粘贴、行操作键。前述各产品的文档页没有写到"按键填入差额"。
- 过账并新建、每张表单固定的 `idempotency_key`（`DocForm.tsx:104,265`）、离开确认。防重复只在凭证上完整生效，例外见本章开头。
- 对账两栏勾选，差额实时显示，可以撤销上一次完成的对账。
- 单据详情直接显示分录与核销（`DocDetailPage.tsx:205-249`），凭证有冲销 / 更正 / 来源文件的双向链接。这已覆盖 Related Records / smart buttons 的主要用途，无需再加一排按钮。
- 筛选、页签、排序写入 URL，返回列表不丢失。
- 默认紧凑密度。

---

## 5. 许可证边界

- ERPNext 是 GPL-3.0 [L1]；Odoo 19 Community 是 LGPLv3 [L2]，其 Enterprise 版本为专有许可〔常识〕。
- 对这些产品**只参考公开文档描述的行为**（键位、流程、提示的含义），不查看、不复制、不改写其源代码、样式、图标或界面文案。本章没有打开它们的源代码文件。
- 其余产品为专有软件，同样只参考公开文档；不仿制其商标、配色与图标。

---

## 6. 来源

### 已打开的来源

**Business Central（Microsoft Learn）**
- [B1] [Keyboard Shortcuts](https://learn.microsoft.com/en-us/dynamics365/business-central/keyboard-shortcuts)（2026-10 更新）
- [B2] [Enter data in Business Central](https://learn.microsoft.com/en-us/dynamics365/business-central/ui-enter-data)
- [B3] [Finding pages and information with Tell Me](https://learn.microsoft.com/en-us/dynamics365/business-central/ui-search)
- [B4] [Copy and paste data FAQ](https://learn.microsoft.com/en-us/dynamics365/business-central/faq-copy-paste)（2024-04 更新）
- [B5] [View and edit data in Excel](https://learn.microsoft.com/en-us/dynamics365/business-central/across-work-with-excel)
- [B6] [Save and personalize list views](https://learn.microsoft.com/en-us/dynamics365/business-central/ui-views)
- [B7] [Sort, search, and filter data](https://learn.microsoft.com/en-us/dynamics365/business-central/ui-enter-criteria-filters)
- [B8] [Personalize your workspace](https://learn.microsoft.com/en-us/dynamics365/business-central/ui-personalization-user)
- [B9] [FAQ about using Business Central（Where is the save button?）](https://learn.microsoft.com/en-us/dynamics365/business-central/across-faq)
- [B10] [Preview posting results](https://learn.microsoft.com/en-us/dynamics365/business-central/ui-how-preview-post-results)
- [B11] [RecordRef.Modify method（并发错误文字）](https://learn.microsoft.com/en-us/dynamics365/business-central/dev-itpro/developer/methods-auto/recordref/recordref-modify-method)
- [B12] [Configure session timeout](https://learn.microsoft.com/en-us/dynamics365/business-central/dev-itpro/administration/understanding-session-timeouts)
- [B13] [Reconcile bank accounts](https://learn.microsoft.com/en-us/dynamics365/business-central/bank-how-reconcile-bank-accounts-separately)
- [B14] [Find related entries for documents](https://learn.microsoft.com/en-us/dynamics365/business-central/ui-find-entries)
- [B15] [Differences and limitations for mobile app pages](https://learn.microsoft.com/en-us/dynamics365/business-central/dev-itpro/developer/devenv-differences-and-limitations-developing-pages-business-central-mobile-app)

**QuickBooks Online（Intuit）**
- [Q1] [Keyboard shortcuts for QuickBooks Online](https://quickbooks.intuit.com/learn-support/en-us/help-article/product-setup/keyboard-shortcuts-quickbooks-online/L49aUqVh2_US_en_US)（2026-08-28 更新）；同内容的[另一篇](https://quickbooks.intuit.com/learn-support/en-us/help-article/small-business-processes/use-shortcuts-quickmath-keyboard-shortcuts/L7PH4ia1K_US_en_US)
- [Q2] [Using QuickBooks Online with a screen reader](https://quickbooks.intuit.com/r/accountant-advice/using-quickbooks-online-with-a-screen-reader/)（2020）
- [Q3] [50+ new keyboard shortcuts are here](https://intuit.canny.io/changelog/more-speed-less-clicking-50-new-keyboard-shortcuts-are-here)（2026-04-03）
- [Q4] [What's new with QuickBooks Online](https://quickbooks.intuit.com/learn-support/en-us/help-article/intuit-subscriptions/new-quickbooks-online/L0cDviRVW_US_en_US)
- [Q5] [Create multiple bills or expenses](https://quickbooks.intuit.com/learn-support/en-us/help-article/pay-bills/create-multiple-bills-expenses-quickbooks-online/L9zalLLbI_US_en_US)
- [Q6] [QuickBooks Online Advanced features](https://quickbooks.intuit.com/accounting/advanced-features-ws/)（营销页）
- [Q7] [Updates to the new AI-powered banking page](https://quickbooks.intuit.com/learn-support/en-us/help-article/matching-rules/learn-updates-new-ai-powered-banking-page/L0hR7A9Zf_US_en_US)
- [Q8] [Reconcile an account（加拿大版）](https://quickbooks.intuit.com/learn-support/en-ca/help-article/reconciliation-reports/reconcile-account-quickbooks-online/L96JWj4je_CA_en_CA)
- [Q9] [社区：Does QuickBooks Online autosave invoices](https://quickbooks.intuit.com/community/reports-and-accounting-5/does-quickbooks-online-autosave-invoices-and-how-do-i-stop-losing-my-work-when-i-m-signed-out-mid-invoice-65347)（官方答复 2026-08-19）
- [Q10] [社区：How can I reduce white space](https://quickbooks.intuit.com/community/other-questions-9/how-can-i-reduce-white-space-and-see-more-on-screen-in-quickbooks-online-84053)
- [Q11] [QuickBooks improvements 2026](https://quickbooks.intuit.com/r/product-update/quickbooks-improvements-2026/)

**Xero**
- [X1] [Product Ideas：New invoicing – Set default for "save"](https://productideas.xero.com/forums/967115-invoices-quotes/suggestions/48640430-new-invoicing-set-default-for-save)（员工答复 2025-01-31）
- [X2] [Product Ideas：More keyboard shortcuts in Xero](https://productideas.xero.com/forums/967121-users-setup/suggestions/44960281-navigation-more-keyboard-shortcuts-in-xero)（员工答复 2026-04-29）
- [X3] [Product Ideas：Select default for "Approve" button](https://productideas.xero.com/forums/967115-invoices-quotes/suggestions/45438514-invoicing-select-default-for-approve-button-e)（员工答复 2025-01-31）
- [X4] [Bank reconciliation（澳大利亚产品页）](https://www.xero.com/au/accounting-software/reconcile-bank-transactions/)
- [X5] [Product Ideas：Cash coding – selecting many transactions](https://productideas.xero.com/forums/967136-banking-chart-of-accounts/suggestions/48783518-cash-coding-selecting-many-transactions-at-once)
- [X6] [Time-saving features exclusive to new invoicing](https://blog.xero.com/product-updates/time-saving-features-new-invoicing/)（2025-10 更新）
- [X7] [Product Ideas：Option to switch autosave off](https://productideas.xero.com/forums/967115-invoices-quotes/suggestions/47696732-new-invoicing-option-to-switch-autosave-off)
- [X8] [Product Ideas：Bulk "OK" for reconciling](https://productideas.xero.com/forums/967136-banking-chart-of-accounts/suggestions/44988634-reconciliation-bulk-ok-for-reconciling-bank-tr)

**NetSuite（Oracle Help Center）**
- [N1] [Keyboard Shortcuts](https://docs.oracle.com/en/cloud/saas/netsuite/ns-online-help/section_N474926.html)
- [N2] [Tips for Effective Global Searches](https://docs.oracle.com/en/cloud/saas/netsuite/ns-online-help/section_N637092.html)
- [N3] [Using a Saved Search as a View](https://docs.oracle.com/en/cloud/saas/netsuite/ns-online-help/section_N679407.html)
- [N4] [Customizing List Views](https://docs.oracle.com/en/cloud/saas/netsuite/ns-online-help/section_N496170.html)
- [N5] [Working with Lists](https://docs.oracle.com/en/cloud/saas/netsuite/ns-online-help/section_N494311.html)
- [N6] [Record Subtabs](https://docs.oracle.com/en/cloud/saas/netsuite/ns-online-help/section_4309567650.html)
- [N7] [Enabling Optimistic Locking for Custom Records](https://docs.oracle.com/en/cloud/saas/netsuite/ns-online-help/section_N2877583.html)
- [N8] [Matching Bank Data](https://docs.oracle.com/en/cloud/saas/netsuite/ns-online-help/article_32131451402.html)

**ERPNext / Frappe**
- [F1] [Keyboard Shortcuts](https://docs.frappe.io/framework/keyboard-shortcuts)
- [F2] [Desk](https://docs.frappe.io/framework/user/en/desk)
- [F3] [论坛：Keyboard shortcuts](https://discuss.frappe.io/t/keyboard-shortcuts/4576)（2015–2019，非官方）
- [F4] [Amending Sales Order after Submit](https://docs.frappe.io/erpnext/amending-sales-order-after-submit)
- [F5] [Actions and Links（Connections）](https://docs.frappe.io/framework/user/en/basics/doctypes/actions-and-links)
- [F6] [Save Filter（v14）](https://docs.frappe.io/erpnext/v14/user/manual/en/using-erpnext/save-filter)
- [F7] [Bank Reconciliation](https://docs.frappe.io/erpnext/bank-reconciliation)
- [F8] [论坛：Document has been modified after you have opened it](https://discuss.frappe.io/t/document-has-been-modified-after-you-have-opened-it/34584)（非官方）

**Odoo**
- [O1] [Keyboard shortcuts 19.0](https://www.odoo.com/documentation/19.0/applications/essentials/keyboard_shortcuts.html)
- [O2] [Contacts 19.0（smart buttons）](https://www.odoo.com/documentation/19.0/applications/essentials/contacts.html)
- [O3] [Search, filter, and group records 19.0](https://www.odoo.com/documentation/19.0/applications/essentials/search.html)
- [O4] [Customer invoices 19.0](https://www.odoo.com/documentation/19.0/applications/finance/accounting/customer_invoices.html)
- [O5] [Bank reconciliation 19.0](https://www.odoo.com/documentation/19.0/applications/finance/accounting/bank/reconciliation.html)
- [O6] [Export and import data 19.0](https://www.odoo.com/documentation/19.0/applications/essentials/export_import_data.html)
- [O7] [论坛：Concurrent updates of a record](https://www.odoo.com/forum/help-1/concurrent-updates-of-a-record-199577)（非官方，日期不明）

**其他**
- [G1] [Keyboard shortcuts for Google Sheets](https://support.google.com/docs/answer/181110?hl=en&co=GENIE.Platform%3DDesktop)
- [G2] [Find what's changed in a file](https://support.google.com/docs/answer/190843?hl=en&co=GENIE.Platform%3DDesktop)
- [W1] [Understanding SC 2.1.4 Character Key Shortcuts](https://www.w3.org/WAI/WCAG22/Understanding/character-key-shortcuts.html)
- [L1] [frappe/erpnext 仓库首页（许可证）](https://github.com/frappe/erpnext)
- [L2] [Odoo 19 Licenses](https://www.odoo.com/documentation/19.0/legal/licenses.html)

### 只在搜索结果中见到（未打开或打不开，引用时须再核实）

- [Xero Community：More keyboard shortcuts](https://community.xero.com/business/discussion/56161)（域名无法解析；`/b` `/c` `/d`、日期 `t` `+30`）
- [Xero Central：Reconcile statement lines in bulk](https://central.xero.com/0/article/Reconcile-using-cash-coding-UK)（打开后内容为空）
- [Xero Developer：Invoices API](https://developer.xero.com/documentation/api/accounting/invoices)（发票状态）
- [Outbooks：Find and Recode in Xero](https://outbooks.co.uk/training-and-support/bookkeeping-vat-return/how-to-use-the-find-and-recode-function-in-xero)、[Product Ideas：Reverse Find & Recode](https://productideas.xero.com/forums/967136-banking-chart-of-accounts/suggestions/47654522-find-recode-reverse-find-recode)
- [ERPNext v13：Keyboard Shortcuts](https://docs.erpnext.com/docs/v13/user/manual/en/using-erpnext/articles/keyboard-shortcuts)（打开时 502）
- [Odoo 论坛：Is there a method to call to save a record manually?](https://www.odoo.com/forum/help-1/is-there-a-method-to-call-to-save-a-record-manually-230033)（16 版自动保存）
- [Odoo 论坛：Resetting to draft multiple journal entries](https://www.odoo.com/forum/help-1/accounting-resetting-to-draft-multiple-journal-entries-at-once-297951)（锁账期）
- [NetSuite：Reviewing Match Suggestions](https://docs.oracle.com/en/cloud/saas/netsuite/ns-online-help/article_202608110102.html)（自动提交精确匹配）
- [QuickBooks 社区：Copy and paste multi-line item invoices from Excel](https://quickbooks.intuit.com/learn-support/en-us/other-questions/copy-and-paste-multi-line-item-invoices-from-excel-to-quickbooks/00/1286803)、[How to generate multiple invoices and bills by copying from Excel](https://quickbooks.intuit.com/learn-support/en-us/account-management/how-to-generate-multiple-invoices-and-bills-in-qb-by-copying/00/1331767)
