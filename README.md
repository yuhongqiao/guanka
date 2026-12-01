# Guanka（关卡）

**关卡：AI 干活，人守关。** 按阶段推进的项目管理系统：需求 → 原型 → 方案 → 开发 → 测试 → 上线，每个阶段由人验收通过才进入下一阶段。AI 通过 MCP 登记需求、认领任务、更新状态，但不能验收。文档留在你自己的 git 仓库里。

**Guanka: AI does the work, humans guard the gates.** Phase-gated project management for teams that build with AI agents. Agents claim tasks and report progress over MCP; only people can approve a phase. Your docs stay in your own git repository. One binary, plus PostgreSQL.

> 状态：开发中（M1），还不能使用。Status: pre-alpha, under development.

## 开发 / Development

需要 Go 1.27、Node 24、pnpm 12、Docker。Requires Go 1.27, Node 24, pnpm 12 and Docker.

```bash
nvm use                                   # Node 24
make setup                                # web dependencies
cp .env.example .env
docker compose -f compose.dev.yml up -d   # PostgreSQL 17
make dev-server                           # API on :3000
make dev-web                              # web app on :5173 (second terminal)
make check                                # run before every commit
```

## 直接运行 / Run the binary

当前不构建应用镜像。数据库用本机的 PostgreSQL；开发机上用 compose 只启动数据库。网页已经打进 `bin/guanka`。

The app image is not part of the current install. PostgreSQL stays on the machine; the compose file starts only the database. The web app is inside `bin/guanka`.

```bash
docker compose -f compose.dev.yml up -d   # database only
cp .env.example .env                      # skip if .env already exists
make build
set -a; . ./.env; set +a
./bin/guanka                              # http://localhost:3000
```

必填是 `DATABASE_URL`、`PUBLIC_URL` 和 `APP_SECRET`（至少 32 个字符，用来加密系统设置里的密码和密钥）。`PUBLIC_URL` 必须是 http 或 https 的绝对地址，没有默认值。`HOST` 默认 `0.0.0.0`，局域网可以直接访问；同机有反向代理时设为 `127.0.0.1`。库里还没有用户时，`ADMIN_EMAIL` 和 `ADMIN_PASSWORD` 都留空会创建 `admin@guanka.local`，随机密码写在启动日志里，只出现一次，登录后必须修改；两个都填就用你给的邮箱和密码（至少 12 个字符）。只设一个，或格式不对，启动会失败。自助注册默认关闭，以后台设置为准；`ALLOW_SIGNUP=true` 会强制打开，后台不能关掉。打开后登录页显示注册入口，注册出来的是普通用户；关闭时注册接口返回 403。`TRUSTED_PROXIES` 是逗号分隔的 IP 或网段，用来信任反向代理发来的 `X-Forwarded-For`。上传文件存在 `DATA_DIR`（默认 `./data`），单文件不超过 `MAX_UPLOAD_MB`（默认 20）。

Required: `DATABASE_URL`, `PUBLIC_URL`, and `APP_SECRET` (at least 32 characters; it encrypts passwords and keys stored in system settings). `PUBLIC_URL` is an absolute http or https URL and has no default. `HOST` defaults to `0.0.0.0` so the LAN can reach the app; set `127.0.0.1` when a reverse proxy on the same machine terminates TLS. When the database has no users, leave both `ADMIN_EMAIL` and `ADMIN_PASSWORD` empty to create `admin@guanka.local` and print a random password once in the log; set both to choose the address and password (at least 12 characters). Setting only one, or an invalid pair, refuses to start. Self-service registration is off unless an administrator turns it on, or `ALLOW_SIGNUP=true` forces it on (the setting cannot turn that off). The sign-in page then shows the register link, and a registration is an ordinary user. When it is off, the register API returns 403. `TRUSTED_PROXIES` is a comma-separated list of IPs or CIDRs allowed to set `X-Forwarded-For`. Uploads go to `DATA_DIR` (default `./data`) and one file cannot exceed `MAX_UPLOAD_MB` (default 20).

## 文档 / Docs

- [项目看板](docs/README.md)
- [系统设计](docs/3_方案/总体方案.md)
- [开发规范](docs/3_方案/开发规范.md)

## 许可 / License

待定 / To be decided.
