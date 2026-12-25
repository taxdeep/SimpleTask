# AI 模块（v0.35，操作接口 v0.37）

`modules/ai` 是系统里唯一与 AI 服务打交道的地方。它管服务商、密钥、模型、开关、额度和用量，不知道 AI 被拿去做什么；要用 AI 的功能（现在是智能录入）通过 `core/contracts` 的 `AI` 接口提问，不关心用的是哪家、哪个模型。

## 原则

1. AI 负责理解、分析、建议和发起操作。
2. 核心（Go 代码）负责金额计算、汇率、税额和借贷平衡。AI 给出的数字只是“单据上印的是多少”，要由核心重算核对。
3. AI 与前端共用同一套业务服务。
4. AI 不能直接修改数据库：没有 SQL、没有表，只有各模块登记的操作。
5. 正式过账必须由登录的、有相应权限的人批准。
6. 所有 AI 操作都留下记录。

这些原则由代码保证，不靠提示词，见下面“AI 操作”。

## 设置

**系统管理员**在 系统管理 › AI：

1. 添加服务商：名称、接口地址（到 `/v1` 为止）、API 密钥。任何兼容 OpenAI `chat/completions` 的服务都可以，包括本机运行的模型。
2. 添加模型：从服务商列出的模型里选，或直接输入。价格（每百万 token 的美元价）可不填，只用来估算费用。
3. 点“测试”：分别用文字和图片各问一次，记下模型能不能看图。
4. 用途分配：每个用途可以单独选模型和备用模型，不选就用默认的。第一个添加的模型自动成为默认。

修改立即生效，不用重启。

**公司管理员**在 设置 › AI：阅读说明后启用，设置每月 token 上限（默认 2,000,000，所有功能共用），可以单独关闭某项功能。页面列出每个用途的内容会发给哪家服务商、哪个模型，以及本月用量。公司默认不启用。

| 环境变量 | 说明 |
|---|---|
| `CITUS_FIELD_KEY` | 加密 API 密钥用（与员工 SIN 相同）。没有它就不能在页面上保存密钥 |
| `AI_BASE_URL`、`AI_API_KEY`、`AI_MODEL` | 可选。页面上没有选默认模型时使用 |
| `AI_PRICE_INPUT`、`AI_PRICE_OUTPUT` | 可选，上面这个模型的价格 |

## 规则

- **顺序**：该用途的模型，没有就用默认模型；再是备用模型。服务繁忙时同一模型最多试三次，仍失败才换备用。要发图片时跳过测试过不能看图的模型。都失败时报告首选模型的问题。
- **额度**：每次提问前检查。本月用量到上限就不再提问；最后一次提问可能略微超出。
- **密钥**：用 `core/fieldcrypt` 加密后存入 `ai.providers`，页面和接口只给末四位，日志和错误信息里会抹掉。把服务商的地址改到另一台服务器时必须重新输入密钥，以免密钥被发往别处。
- **遮盖**：用户内容里的长账号、卡号、电话先遮盖，只留末四位。图片无法遮盖，按原样发送。
- **记录**：`ai.usage` 每次提问一行：公司、用途、模型、token、估算费用、耗时、错误码。不保存发送和返回的内容。AI 提出和执行的操作另记在 `ai.actions`。
- **权限**：`/api/admin/ai/…` 只有系统管理员能用；`/api/c/{公司}/ai` 成员可看，管理员可改。`ai.companies` 和 `ai.usage` 有行级隔离（RLS）。

## AI 操作

让 AI 做事而不只是回答问题时，用 `contracts.AIActions`（`core/contracts/ai_action.go`）。模块把自己的业务服务登记成一个操作，分三级：

| 级别 | 能做什么 | 怎么执行 |
|---|---|---|
| `read` | 查询 | 立即执行，在数据库只读事务里，写不了任何东西 |
| `draft` | 保存不属于账目的内容，如草稿、备注 | 立即执行；其中若想过账，总账会拒绝 |
| `post` | 改变账目 | 只留下一条建议，由人批准后才执行 |

几道关卡：

- **权限不超过当事人**：`Call` 以发起人的身份运行，他做不了的 AI 也做不了。
- **只有人能批准**：`Approve` 要求请求来自登录用户（`platform.ContextAsPerson`，只由 `core/http` 的守卫设置）且有操作要求的角色。每条建议只能批准一次。
- **总账再把一道关**：标为 AI 的请求（`platform.ContextAsAI`）过账、冲销或开关期间时，`core/gl` 返回 `gl.needs_approval`，绕过上面的流程也没用。
- **输入严格**：多出不认识的字段就拒绝。

**记录**（`ai.actions`，设置 › AI › AI 操作记录）：时间、操作、模型、建议的内容、批准的内容、谁发起、谁决定、生成的单据和分录、失败原因。状态有待批准、已执行、失败、未采用、已撤销。数据库触发器不允许删除，也不允许改动建议和批准的内容；每一步同时写入 `platform.audit_log`（`ai.action.*`）。只有管理员能做的操作，其记录只给管理员看。

目前登记的操作：`bill.post`（录入供应商账单或贷项，`modules/accounting/books/bills.go`），用在智能录入。

### 登记一个操作

```go
func (s *Service) Actions() []contracts.AIAction {
    return []contracts.AIAction{{
        ID: "bill.post", Level: contracts.AIPost, Role: "accountant",
        About: "Post a vendor bill …",     // 给模型看的说明
        Input: billSchema,                  // JSON Schema
        Run: func(ctx context.Context, tx platform.Tx, r contracts.AIRun) (contracts.AIOutcome, error) {
            var in contracts.BillPosting
            if err := r.Decode(&in); err != nil { … }
            // 调用界面用的同一个业务服务，r.Key 作幂等键
        },
    }}
}
```

在 `cmd/citus/main.go` 用 `aiSvc.Offer(...)` 登记，在 i18n 加 `ai.action.<ID>`。然后：

- 功能自己的流程里产生的建议用 `Propose`，用户在该功能的页面上批准，页面的接口调用 `Approve`（例：`modules/intake/bill.go`）。没人要的建议用 `Close` 关闭。
- 让模型自己挑操作时，用 `Tools(levels...)` 取说明和 JSON Schema 交给模型，再用 `Call` 执行它要的操作。

### 预留、尚未实现

- 对话助手：把 `Tools` 交给模型、循环执行 `Call` 的那一层还没有，现在没有功能需要它。
- 统一的“批准”页面：现在每个功能在自己的审核页批准。

### 参考

设计时看过 ERPNext / Frappe 生态的做法，只参考规则，没有使用其代码：操作带名称、说明、输入结构和所需权限，以当前用户的权限执行并记录（Frappe Assistant Core）；读取、草稿、提交分级，提交要人批准；批准只能由人作出且只能用一次（Frappe 论坛上 AgentReady 和 pacioli 的介绍）。

## 增加一个使用 AI 的功能

以“分析财务报表”为例（尚未实现）：

1. 在自己的模块里声明功能和用途。用途是一类问题，管理员可以给它单独选模型：

   ```go
   var AIFeature = contracts.AIFeature{ID: "reports", Purposes: []contracts.AIPurpose{{ID: "reports.explain"}}}
   ```

2. 在 `cmd/citus/main.go` 登记，并把 `aiSvc` 传给模块：

   ```go
   aiSvc := ai.NewService(db, cipher, auditSvc, serverModel(), intake.AIFeature, reports.AIFeature)
   ```

3. 提问。`Ready` 说明能不能用以及为什么；`Ask` 自己开短事务，**不要在事务里调用**，一次回答可能要几分钟：

   ```go
   a, err := s.ai.Ask(ctx, company, contracts.AIQuestion{
       Purpose: "reports.explain",
       System:  prompt, // 只放指令，不放数据
       Turns:   []contracts.AITurn{{Parts: []contracts.AIPart{{Text: figures}}}},
       JSON:    true,
   })
   if err != nil { return err } // *contracts.AIError，错误码 ai.*
   err = a.Decode(&answer)      // 然后逐项校验
   ```

   回答不能用时，把它作为 `AITurn{Model: true}` 连同问题一起再问一次，见 `modules/intake/read.go`。

4. 在 `web/src/lib/i18n.tsx` 加文字：`ai.feature.reports`、`ai.purpose.reports.explain`，以及 `ai.about.reports`（向用户说明会发送什么）。错误用 `friendlyError` 显示，`ai.*` 已有中英文。

开关、额度、备用模型、用量统计和页面都不用再写。新功能对已启用 AI 的公司默认是打开的；如果它发送的内容与以往不同，应在上线说明里告诉用户。

## 代码

- `core/contracts/ai.go`：接口。
- `modules/ai/service.go`：选模型、检查、提问、记录。`client.go`：OpenAI 格式和各家差异（不支持 `response_format` 时自动去掉）。`mask.go`：遮盖。`actions.go`：操作的登记、执行、批准和记录。
- `core/platform/actor.go`：请求来自人、AI 还是程序。
- `modules/ai/company.go`、`admin.go`、`http.go`：公司设置、系统管理和路由。
- 前端：`pages/AIPage.tsx`、`components/AIRecords.tsx`、`components/admin/AISettings.tsx`、`lib/ai.ts`。
- 从 v0.34 升级：智能录入原来的开关、上限和用量由 `modules/intake/migrations/0002_ai_module.sql` 移到 `ai`。
