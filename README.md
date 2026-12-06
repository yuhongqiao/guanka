<img src="web/public/logo.svg" width="64" height="64" alt="Guanka">

# Guanka（关卡）

**关卡：AI 干活，人守关。** 按阶段推进的项目管理系统：需求 → 原型 → 方案 → 开发 → 测试 → 上线，每个阶段由人验收通过才进入下一阶段。AI 通过 MCP 登记需求、认领任务、更新状态，但不能验收。文档留在你自己的 git 仓库里。

**Guanka: AI does the work, humans guard the gates.** Phase-gated project management for teams that build with AI agents. Agents claim tasks and report progress over MCP; only people can approve a phase. Your docs stay in your own git repository. One binary, plus PostgreSQL.

> 状态：开发中（M1）。可以按安装说明在自己的服务器上跑起来。Status: in development. You can run it by following the install guide.

- 安装：[安装说明](docs/6_上线/安装说明.md)（Linux 上从源码构建、环境变量、systemd、反向代理、备份和核验）
- 使用：[使用手册](docs/6_上线/使用手册.md)
- 升级和回滚：[迁移与回滚](docs/6_上线/迁移与回滚.md)

Install: [安装说明](docs/6_上线/安装说明.md). Day-to-day use: [使用手册](docs/6_上线/使用手册.md). Upgrade and rollback: [迁移与回滚](docs/6_上线/迁移与回滚.md).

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

## 文档 / Docs

- [项目看板](docs/README.md)
- [系统设计](docs/3_方案/总体方案.md)
- [开发规范](docs/3_方案/开发规范.md)

## 许可 / License

MIT，见 [LICENSE](LICENSE)。/ MIT. See [LICENSE](LICENSE).
