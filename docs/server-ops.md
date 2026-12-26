# 服务器运行情况与数据库备份（v0.22）

系统管理 › 运行情况 / 数据库备份。只有系统管理员（sysadmin）能看：备份含所有公司的数据。

## 运行情况

`GET /api/admin/status`（`core/ops`），页面每 5 秒刷新一次。

- CPU、负载、内存、磁盘读自 `/proc` 和文件系统，是**整台服务器**的，含同机的其他程序；只在 Linux 上有数字。
- 内存“已用”不含系统文件缓存。CPU、内存 ≥ 90%，磁盘 ≥ 85%，数据库连接 ≥ 80% 时标“偏高”。
- 附件：汇总 `platform.attachments`，即智能录入上传的文件（v0.34 起，见 [intake.md](intake.md)）。

## 启停与健康检查（v0.39）

- `GET /healthz`：数据库 2 秒内有回应返回 200，否则 503。
- 停止服务时先等进行中的请求完成，最多 30 秒，因此升级重启不会打断正在过账的人。
- 前端资源带哈希，缓存一年；升级后，已打开的页面在重新获得焦点时提示“有新版本”，由用户点击刷新。
- 升级到 v0.39 时所有人需重新登录一次（会话令牌的保存方式变了）。

## 备份

- 每天服务器时间 2 点后自动备份一次，保留最近 14 份；失败后每小时重试，页面显示原因。手动备份不自动删除。
- 用 `pg_dump` 自定义格式；写完后用 `pg_restore` 完整读一遍，通过才算成功。
- 上传的文件不在数据库备份里：每次备份时把新文件复制到 `BACKUP_DIR/files`。文件按内容命名、不会改变，所以每个只存一份；原件删除后副本再留 30 天。
- 下载、删除、手动备份写入服务日志（含用户 id）。

### 配置

| 环境变量 | 说明 |
|---|---|
| `BACKUP_DIR` | 存放目录，服务账号要能写 |
| `BACKUP_DATABASE_URL` | 只读、`BYPASSRLS` 的数据库账号。服务自己的账号受行级隔离限制，`pg_dump` 会拒绝运行 |
| `PG_DUMP` | 可选，`pg_dump` 的路径 |

前两项缺一项就没有备份功能，其余照常。正式服务器：账号 `accounting_backup`（`pg_read_all_data`），目录 `/var/lib/simpletask-accounting/backups`，由 systemd 的 `StateDirectory` 建立。

### 还原

页面上不提供还原。先停服务，还原到新库，核对后再切换 `DATABASE_URL`：

```sh
createdb -O accounting_app accounting_restored
pg_restore --exit-on-error -d accounting_restored citus-YYYYMMDD-HHMMSS-auto.dump
```

- 上传的文件：在备份页下载 `citus-files.tar`（或直接用 `BACKUP_DIR/files`），解到 `ATTACHMENTS_DIR`，归服务账号所有。
- 目标服务器要先有 `accounting_app` 账号。
- **员工 SIN 是加密的，密钥 `CITUS_FIELD_KEY` 不在备份里**，必须另外保存；丢了就读不出已存的 SIN。AI 服务商的 API 密钥也用它加密，丢了要在 系统管理 › AI 里重新输入。
- 备份与数据库在同一台机器上，机器坏了会一起丢，要定期下载到别处。

测试：`core/ops/backup_integration_test.go` 用同样权限的账号备份，再还原到另一个库核对。
