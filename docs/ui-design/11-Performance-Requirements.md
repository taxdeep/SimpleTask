# 11 · Performance Requirements（性能与稳定性要求）

> 目标：消除现有界面的卡顿、闪烁、布局跳动。每条要求都有可测量的验收方法。
> 测量环境：Chrome 最新稳定版，开发者工具 Performance 面板，CPU 4× 降速，生产构建（`vite build` + 实际服务）。

## 1. 现有问题与成因（来自源码审查，详见 [01-UI-Audit.md](01-UI-Audit.md) §6）

| 现象 | 成因 |
|---|---|
| 每次路由切换整个外壳重新挂载、全局搜索缓存靠模块变量兜底 | 每个 `<Route>` 各自包一层 `<AppShell>`（`App.tsx`），切换路由即卸载重建 |
| 进入账套页面时语言先中文后切换、账套名晚出现 | `CompanyRoute` 每次挂载都重新请求 `myCompanies()` |
| 过账 / 核销 / 勾选后列表整体闪一下、滚动位置丢失 | 操作后把状态清空再整表重载；对账页每勾一行就 `reload()` 整份报告并整体重绘 |
| 页面自己滚动、被 `scrollIntoView({behavior:'smooth'})` 拉着跑 | 页面级滚动 + 多处平滑滚动定位（ListFilter、ArPage/ApPage 的核销面板、主数据页编辑时 `scrollTo` 顶部） |
| 明细表格行多时输入发涩 | LineGrid 每个单元格都是受控 `<input>`，任意一格输入触发整表重渲染；每行各自渲染带 Portal 的 Combobox |
| 出现错误 / 成功消息时下方内容下移 | 消息块插在内容流中且位置各页不同 |
| 按钮文字在提交时变化导致宽度跳动 | `busy ? '过账中…' : '过账'` |
| 合计出现 0.30000000000000004 类误差的风险 | 用 `parseFloat` / `parseAmount` 做合计 |
| 加载时「加载中…」文字与真实内容高度不同 | 无骨架，占位高度与内容不一致 |

## 2. 结构性要求

| 编号 | 级别 | 规则 | 验收 |
|---|---|---|---|
| UI-PERF-001 | MUST | **外壳只挂载一次**：路由改为嵌套布局路由（一个带 `<Outlet/>` 的布局路由承载 C-SHELL；`/c/:companyID` 下再一层布局路由承载账套上下文）。切换页面时 Rail、TopBar、StatusBar、GlobalSearch MUST NOT 卸载。路由路径集合保持不变。 | React DevTools：切换导航项时 `AppShell` 无 unmount；GlobalSearch 输入框内容在切换页面后仍在。 |
| UI-PERF-002 | MUST | **账套上下文只加载一次**：`myCompanies()` 在进入某个 `companyID` 时请求一次并经 Context 提供（UI-PAGE-005）；在同一账套内切换页面 MUST NOT 重复请求。语言在首次渲染账套页面前确定（请求返回前显示外壳 + Body `center` loading，不先以默认语言渲染页面内容）。 | Network 面板：同一账套内切换 5 个页面，`/companies`（我的账套）请求只出现 1 次。 |
| UI-PERF-003 | MUST | **列表**：C-DATAGRID 在 1000 行下滚动帧率 ≥ 50fps（4× 降速下 ≥ 30fps）；> 200 行启用窗口化（C-DATAGRID 项 13）。筛选输入每次按键到列表更新 ≤ 50ms（1000 行）。 | Performance 录制滚动与输入。 |
| UI-PERF-004 | MUST | **可编辑表格**：500 行时，任一单元格内按键到字符显示 ≤ 50ms；提交一格到合计行更新 ≤ 100ms；粘贴 200 行 × 5 列 ≤ 500ms。实现约束：只有活动格挂载编辑器（UI-GRID-042）；行组件 `React.memo`，行对象引用不变则不重渲染；`onRowsChange` 用不可变更新（只替换被改的行）；编辑中的文本存在活动格的本地 state，提交时才写入 `rows`。 | Performance 录制；React Profiler：键入时只有活动行（提交前仅活动格）重渲染。 |
| UI-PERF-005 | MUST | **操作后刷新**：成功后先用返回值就地更新界面（或保留旧数据），再后台重新获取列表；重新获取期间显示 `bar` 而非清空（UI-FB-006）；新数据到达后按 `rowKey` 对齐，保留滚动位置与 Current 行。 | 过账一张发票后切到单据 Tab：列表无「空 → 满」的闪烁。 |
| UI-PERF-006 | MUST | **Tab 面板常驻**（C-TABS 项 5）：切换 Tab 不卸载面板、不重新请求数据。隐藏面板内的表格不参与布局（`hidden`）。 | 切换 Tab 无网络请求。 |
| UI-PERF-007 | MUST | **零非预期布局位移**：除 UI-LAYOUT-053（MessageBar 出现 / 消失）、UI-TPL-MASTER-002（面板内错误）、UI-TPL-AUTH-004 外，任何数据到达、校验、状态变化都不得改变已渲染元素的位置。 | Performance 面板 Layout Shift 轨道：页面加载完成后的交互中，CLS 增量 = 0（上述例外除外）。 |
| UI-PERF-008 | MUST | **加载指示防闪**：200ms 延迟显示、最短 300ms（C-LOADING 项 6）。 | 本地环境（响应 < 200ms）下看不到任何骨架或进度条。 |
| UI-PERF-009 | MUST | **对账勾选**乐观更新、请求串行（UI-TPL-RECON-005）。 | 连续点击 10 行：每次点击到勾选显示 ≤ 50ms。 |
| UI-PERF-010 | MUST | **选项数据稳定**：传给选择器 / 表格列的 `options` 数组用 `useMemo`，依赖为源数据；MUST NOT 在渲染函数里 `map` 出新数组直接传入（现有 `ArPage` 的 `incomeAccounts` 每次渲染重算，`useMemo` 的依赖却是 `rows`，需修正为先 memo 过滤结果）。 | React Profiler：与选项无关的状态变化不触发选择器重渲染。 |
| UI-PERF-011 | MUST | **事件监听**：`resize`、`scroll` 监听用 `requestAnimationFrame` 节流并加 `{ passive: true }`；弹层的滚动跟随只在弹层打开期间注册（现有 Combobox 已如此，保持）。 | — |
| UI-PERF-012 | MUST | **无整页滚动与平滑滚动**（UI-LAYOUT-001、006）。 | `grep` 无 `behavior: 'smooth'`、无 `window.scrollTo`。 |
| UI-PERF-013 | MUST | **样式**：不使用运行时 CSS-in-JS；样式为静态 CSS 文件（按组件拆分，由 `web/src/styles/index.css` 汇总 `@import`）；类名前缀 `ui-`（组件）与 `pg-`（页面）。不使用 `*` 选择器做过渡；不对 `width`/`height`/`top`/`left` 做过渡。 | — |
| UI-PERF-014 | MUST | **首屏**：登录后进入任一账套页面，外壳在 ≤ 300ms 内可见（不等数据）；主数据在本地网络下 ≤ 1s 内呈现。JS 入口包 gzip 后增量（相对改造前）≤ 60KB（图标按名引入，UI-ICON-001）。 | `vite build` 输出对比。 |
| UI-PERF-015 | SHOULD | **请求去重**：同一页面内对同一资源的并发请求复用同一个 Promise（现有 GlobalSearch 的 15 秒缓存模式可推广为 `lib/cache.ts` 的简单 TTL 缓存；不引入数据请求库）。操作成功后使相关缓存失效。 | — |
| UI-PERF-016 | MUST NOT | 不得为「看起来流畅」添加人为延迟、淡入淡出序列、骨架闪光动画。 | — |

## 3. 交互响应预算

| 交互 | 预算（从输入到视觉反馈） |
|---|---|
| 按键在输入框 / 单元格中显示 | ≤ 50ms |
| 方向键移动活动格 / Current 行 | ≤ 50ms |
| 打开下拉菜单（数据已在内存） | ≤ 100ms |
| 切换 Tab | ≤ 100ms |
| 路由切换到外壳 + 骨架可见 | ≤ 150ms |
| 点击按钮到出现 Loading 状态 | ≤ 100ms |
| 勾选对账行到显示勾选 | ≤ 50ms |

## 4. 验收流程

1. 构建生产包并启动；准备含 ≥ 1000 张发票、≥ 300 个科目、≥ 500 行对账交易的测试账套（可用现有 `cmd/seed`）。
2. 按 §2 每条的「验收」列执行并记录结果。
3. 录制「进入发票页 → 录 20 行 → 过账 → 切到单据 Tab → 搜索 → 回发票 Tab」的 Performance 轨迹：无 > 50ms 的长任务（4× 降速下 > 200ms 视为失败），Layout Shift 轨道仅有允许的例外。
