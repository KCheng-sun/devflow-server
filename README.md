# devflow-server

DevFlow 团队协作版后端。Go + chi + modernc.org/sqlite（纯 Go 无 cgo），单二进制部署。

## 本地运行

```bash
go run ./cmd/devflow          # 监听 :8080，数据库 ./devflow-server.db
```

不设 `SMTP_HOST` 时使用 LogMailer：邮箱验证链接直接打进日志，本地联调可以照着链接完成验证。

## 环境变量

| 变量 | 默认 | 说明 |
|------|------|------|
| `PORT` | `8080` | 监听端口 |
| `DB_PATH` | `./devflow-server.db` | SQLite 文件路径 |
| `BASE_URL` | `http://localhost:8080` | 对外基地址（验证/邀请链接用它拼） |
| `SMTP_HOST` | 空 | 不设 = 日志邮件模式 |
| `SMTP_PORT` | `587` | |
| `SMTP_USER` / `SMTP_PASS` | 空 | SMTP 凭证 |
| `SMTP_FROM` | `devflow@localhost` | 发件人 |

## 构建

```bash
CGO_ENABLED=0 go build -o devflow-server ./cmd/devflow
```

Linux 交叉编译（Windows 上）：

```bash
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o devflow-server-linux ./cmd/devflow
```

## 重新生成 TS 契约

单一事实来源在 `internal/types/types.go`；生成目标是客户端仓库 `../devflow/src/shared/api-types.ts`（GENERATED 文件，客户端不得手改）：

```bash
cd internal/types && go generate
```

约定：两个仓库目录必须同级摆放（`devflow/` 与 `devflow-server/`），生成路径按相对路径写死。

## 部署（systemd + Caddy）

- `deploy/devflow-server.service`：systemd 单元，`/opt/devflow-server/devflow-server` + `WorkingDirectory=/var/lib/devflow-server`（数据库落这里）
- `deploy/Caddyfile`：反代 `:443` → `127.0.0.1:8080`，自动 HTTPS

```bash
sudo cp deploy/devflow-server.service /etc/systemd/system/
sudo systemctl enable --now devflow-server
```

## API 概览

认证：`Authorization: Bearer <token>`（登录获得，30 天）。

错误体统一 `{"code": "...", "message": "中文提示"}`；限流：每 IP 每分钟 5 次（注册/登录/重发/验证页）。

```
GET  /api/health
POST /api/auth/register        # 注册（不发 token；可带 invite_token 直接入项目）
POST /api/auth/login           # → {token, user}；未验证邮箱 403 email_unverified
POST /api/auth/resend          # 重发验证邮件
POST /api/auth/logout          # 吊销当前 token
GET  /verify/{code}            # 邮箱验证落地页
GET  /join/{token}             # 邀请落地页
POST /api/join/{token}         # 凭邀请加入项目
GET  /api/me                   # 当前用户
GET  /api/me/tasks             # 全部项目中指派给我的任务 + 提醒标志
GET/PUT /api/me/settings       # 提醒提前量等（白名单键）
GET/POST /api/projects         # 项目列表（含我的角色）/ 建项目
PATCH/DELETE /api/projects/:id # 改名/删除（owner）
GET  /api/projects/:id/members
PUT  /api/projects/:id/members/:uid   # 任免 admin（owner）
DELETE /api/projects/:id/members/:uid # 移除成员
POST /api/projects/:id/invites # 生成邀请链接（admin+）
GET/PUT /api/projects/:id/statuses    # 状态表（PUT 整表保存，admin+）
GET  /api/projects/:id/tasks?scope=mine|all&archived=1   # member 强制 mine
POST /api/projects/:id/tasks          # 建卡（member 自动指派自己）
POST /api/projects/:id/tasks/archive  # 批量归档
GET  /api/projects/:id/events?from&to # 事件流（member 只看自己的）
PATCH /api/tasks/:id                  # 编辑（被指派人；改指派 admin+）
POST /api/tasks/:id/move              # 流转 + 可选整列重排
POST /api/tasks/:id/progress          # 进度（打满 100 自动流转）
POST /api/tasks/:id/archive | /unarchive
DELETE /api/tasks/:id
POST /api/tasks/:id/remind/{kind}     # 提醒确认（upcoming|due，仅被指派人）
```
