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

登录还没做，`APP_SECRET` 可以先空着。Login is not built yet, so `APP_SECRET` may be left empty.

## 文档 / Docs

- [项目看板](docs/README.md)
- [系统设计](docs/3_方案/总体方案.md)
- [开发规范](docs/3_方案/开发规范.md)

## 许可 / License

待定 / To be decided.
