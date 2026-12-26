# 用户、公司与角色模型

> 一个用户可以属于多个公司，并在**每个公司持有不同的角色**。
> 例如：用户 A 是公司 B 的**管理员**，同时是公司 A 的**会计**。

---

## 1. 三层结构

```
Organization（组织，计费单位）
  └── Company（公司 / 账套，一套账）
        └── Company Member（用户 + 在本公司的角色）
```

| 概念 | 说明 |
|---|---|
| **Organization** | 计费与配额单位，可含多个公司。 |
| **Company** | 一套独立的账：科目、凭证、AR/AP、税码、期间互不共享。 |
| **Membership** | `(company_id, user_id, role)` —— 角色是**每公司独立**的。 |

**关键点**：角色不存在于 `users` 表上，而存在于 `company_members` 上。因此同一用户在
不同公司可有完全不同的权限，互不影响。

---

## 2. 角色

| 角色 | 权限 |
|---|---|
| `owner` | 公司全部权限，含管理成员 |
| `admin` | 管理成员与配置，日常记账 |
| `accountant` | 记账、开票、收付款、看报表 |
| `viewer` | 只读 |

角色存于 `tenancy.company_members.role`，由 CHECK 约束限制为上述四值。

### 2.1 系统管理员（sysadmin）

`identity.users.is_sysadmin = TRUE`，与公司角色**正交**：

- 首次启动创建的第一个账号**自动成为 sysadmin**，并是其首个公司的 `owner`。
- sysadmin 可：创建用户、创建公司、在**任意公司**分配角色、停用用户。
- sysadmin **不需要**成为某公司成员即可管理它（列表里角色显示为 `sysadmin`）。

**为什么分开**：sysadmin 是"平台运维"身份（跨租户），`owner/admin` 是"业务"身份（租户内）。
把运维权限混进公司角色，会导致某公司的管理员能碰别人的账。

---

## 3. 首次启动

```
GET  /api/setup   → {needs_setup: true}    仅当库中无任何活跃用户
POST /api/setup   → 创建 sysadmin + 组织 + 首家公司 + owner 成员关系
                    并自动初始化：科目表、加拿大税码、当年 12 个期间
```

一旦存在用户，`POST /api/setup` 永久返回 `409 setup.already` —— **系统没有开放注册**。
新用户只能由 sysadmin 创建，这是记账系统的合规要求（谁创建了凭证必须可追溯）。

---

## 4. 管理 API

### 4.1 sysadmin 专属

| 方法 | 路径 | 说明 |
|---|---|---|
| `GET` | `/api/admin/users` | 列出所有用户 |
| `POST` | `/api/admin/users` | 创建用户（邮箱、初始密码、是否 sysadmin） |
| `PATCH` | `/api/admin/users/{id}` | 启用/停用用户 |
| `POST` | `/api/admin/companies` | 创建公司（自动初始化科目/税码/期间，创建者为 owner） |

### 4.2 公司 owner / admin 或 sysadmin

| 方法 | 路径 | 说明 |
|---|---|---|
| `GET` | `/api/c/{id}/members` | 成员列表（含角色） |
| `POST` | `/api/c/{id}/members` | 按邮箱添加成员并指定角色 |
| `PATCH` | `/api/c/{id}/members/{uid}` | 修改成员角色 |
| `DELETE` | `/api/c/{id}/members/{uid}` | 移除成员 |

### 4.3 所有已登录用户

| 方法 | 路径 | 说明 |
|---|---|---|
| `GET` | `/api/me` | `{user_id, is_sysadmin}` |
| `GET` | `/api/me/companies` | 我可见的公司，**每项带 `Role`**；sysadmin 看到全部 |

---

## 5. 鉴权实现

```
requireSysadmin      → identity.users.is_sysadmin
requireCompanyAdmin  → sysadmin OR company_members.role IN (owner, admin)
```

**不做缓存**：每次请求重新查库（ADR 认证/授权：授权按当前公司重新判定）。
角色变更**立即生效**，无需重新登录。

**登录有效期**：7 天内用过就自动延长 7 天，从登录起最多 30 天；连续 7 天不用则结束。
关闭浏览器即退出。会话在录入途中结束时，页面不动，在上面弹出登录框；换了用户登录则回到首页。
同一浏览器的标签页共用一个会话：在一个标签退出或换人登录，其他标签会马上弹出说明（v0.40）。工具栏显示当前用户的邮箱。

**界面语言**（v0.40）：工具栏的中 / EN 只改自己这个浏览器。公司资料里的“默认语言”由管理员设置，
只对还没选过语言的浏览器生效。

**两人改同一条资料**（v0.40）：客户、供应商、科目、银行账户、税码、公司资料、编号规则和工资单草稿，
后保存的人会看到“已被他人修改”，已填内容保留，点“载入最新”才换成对方的内容。

### 5.1 安全约束

- **公司必须保留至少一个 owner** —— 移除、改角色、以较低角色重新添加都会检查，否则公司失去管理者（返回 `409 member.last_owner`）。
- **sysadmin 不能停用自己** —— 避免把自己锁在系统外。
- 界面上改角色、移除、停用都要先确认。
- **添加成员要求用户已存在** —— 不按邮箱自动建号（防钓鱼）。
- **角色白名单校验** —— 非法角色返回 `ErrInvalidRole`。

---

## 6. 数据初始化

新建公司时自动执行 `provision.Company()`（`core/provision`）：

1. **科目表**：1000 现金、1200 应收（control `ar`）、1300 进项税、2100 应付（control `ap`）、2200 销项税、4000 收入、6000 费用
2. **税码**：GST5、HST13/14/15、PST7_BC、PST6_SK、RST7_MB、QST9975、ZERO、EXEMPT
3. **期间**：当年 1–12 月，全部 `open`

首次启动（setup）与 sysadmin 建公司走**同一份**逻辑，避免两条路径产生不同的公司。

---

## 7. 前端

| 页面 | 路由 | 谁能进 |
|---|---|---|
| 首次设置 | 无用户时自动 | 任何人 |
| 登录 | 无会话时自动 | 任何人 |
| 账套列表 | `/companies` | 已登录；卡片显示我在该公司的角色 |
| 系统管理 | `/admin` | sysadmin（其他人重定向到 `/companies`） |
| 公司成员 | `/c/:id/members` | 公司 owner/admin 或 sysadmin |
| 凭证录入 | `/c/:id` | 公司成员 |
| 应收 / 应付 | `/c/:id/ar`、`/c/:id/ap` | 公司成员 |

---

## 8. 验证结果

服务器实测（真实 PostgreSQL）：

```
lei 的 /api/me            → {"is_sysadmin": true}
lei 建用户 alice          → 201
lei 建公司 Beta Ltd       → 201（自动 7 科目 / 10 税码 / 12 期间，lei=owner）

alice 的 /api/me          → {"is_sysadmin": false}
alice 的 /api/me/companies → Beta Ltd:     Role=admin
                             Demo Books:   Role=accountant    ← 核心需求

alice 读 Beta 成员        → 200（她是 admin）
alice 读 Demo 成员        → 403（她只是 accountant）
alice 调 /api/admin/users → 403（非 sysadmin）
```

集成测试 `core/tenancy/store/tenancy_integration_test.go`（5/5 通过）：

| 测试 | 断言 |
|---|---|
| `TestUserHasDifferentRolePerCompany` | 同一用户在两公司角色不同，列表里的 Role 正确 |
| `TestMembershipIsolation` | 在 A 公司是成员，不代表能进 B 公司 |
| `TestRoleChangeTakesEffectImmediately` | 改角色立即生效，无缓存 |
| `TestInvalidRoleRejected` | 非法角色被拒 |
| `TestRemoveMemberRevokesAccess` | 移除成员后立即失去访问权 |

---

## 9. 已知限制

- 用户目前只有 sysadmin 能创建，尚无"邀请链接"流程（需邮件服务）。
- 没有密码重置流程（sysadmin 可停用/重建用户）。
- 角色固定四种，尚不支持自定义角色与细粒度权限点（`tenancy.permissions` 表已预留）。
- 组织层级目前是隐式的：建公司时自动归入创建者所在组织，尚无组织管理界面。
