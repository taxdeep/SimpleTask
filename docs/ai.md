# AI 模块（v0.35）

`modules/ai` 是系统里唯一与 AI 服务打交道的地方。它管服务商、密钥、模型、开关、额度和用量，不知道 AI 被拿去做什么；要用 AI 的功能（现在是智能录入）通过 `core/contracts` 的 `AI` 接口提问，不关心用的是哪家、哪个模型。

AI 只提建议。提问的模块必须用普通代码校验回答，过账前必须有人确认。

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
- **记录**：`ai.usage` 每次提问一行：公司、用途、模型、token、估算费用、耗时、错误码。不保存发送和返回的内容。
- **权限**：`/api/admin/ai/…` 只有系统管理员能用；`/api/c/{公司}/ai` 成员可看，管理员可改。`ai.companies` 和 `ai.usage` 有行级隔离（RLS）。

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
- `modules/ai/service.go`：选模型、检查、提问、记录。`client.go`：OpenAI 格式和各家差异（不支持 `response_format` 时自动去掉）。`mask.go`：遮盖。
- `modules/ai/company.go`、`admin.go`、`http.go`：公司设置、系统管理和路由。
- 前端：`pages/AIPage.tsx`、`components/admin/AISettings.tsx`、`lib/ai.ts`。
- 从 v0.34 升级：智能录入原来的开关、上限和用量由 `modules/intake/migrations/0002_ai_module.sql` 移到 `ai`。
