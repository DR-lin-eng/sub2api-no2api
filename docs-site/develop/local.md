# 本地运行与测试

修业务页面时可单独运行前端和后端。需要复查最终嵌入的网页和启动行为时，用 Docker 从源码构建。只写文档可独立运行 VitePress。三条路径互不依赖正在运行的生产站点。

<ol class="steps">
  <li><strong>准备环境</strong><br>确认工具版本与测试数据</li>
  <li><strong>启动所需服务</strong><br>整栈或分开调试</li>
  <li><strong>运行回归</strong><br>功能、协议、浏览器</li>
  <li><strong>交付前检查</strong><br>生产构建与数据隔离</li>
</ol>

## 从源码起一个 Docker 实例

在全新的项目副本中，从仓库根目录执行。开发 Compose 使用固定容器名称，运行前确认没有另一个同名开发栈。准备独立端口和目录，避免复用生产数据库、OAuth、支付通知与备份存储。

```bash
cd deploy
docker compose version
test -f .env || cp .env.example .env
chmod 600 .env
```

编辑 `deploy/.env`。设置专用 `POSTGRES_PASSWORD`、Redis 密码、管理员邮箱和独立的 JWT、TOTP 与支付签名密钥。开发机建议 `BIND_HOST=127.0.0.1`。继续在 **deploy/** 执行，默认示例端口为 8080。

```bash
docker compose -f docker-compose.dev.yml config --quiet
docker compose -f docker-compose.dev.yml up -d --build
docker compose -f docker-compose.dev.yml ps
curl -fsS http://127.0.0.1:8080/ready
```

等待 `ready=true` 后打开站点。按[管理员入门](/admin/start)用演示用户和隔离上游检查。开发栈从当前工作区构建，改源码后需要重新构建。完成后在相同目录以 `docker compose -f docker-compose.dev.yml stop` 停止此次开发栈。保留需要继续调试的数据。

## 前端热更新与后端分开调试

先核对 `backend/go.mod` 和前端的 `packageManager`。当前版本用 Go 1.26.12、Node.js 24 和 pnpm 11.17.0。准备独立的 PostgreSQL、Redis。第一个终端从仓库根目录开始，首次生成配置后用编辑器填入本地连接与开发密钥，已有配置不覆盖。

```bash
test -f backend/config.yaml || cp deploy/config.example.yaml backend/config.yaml
# 先检查并编辑 backend/config.yaml，再启动
cd backend
go run ./cmd/server
```

第二个终端从仓库根目录启动 Vite。Vite 会代理 `/api`、`/v1`、`/setup`。默认服务端口 3000，默认后端为 `http://localhost:8080`。请只在受控开发网络运行。

```bash
cd frontend
pnpm install --frozen-lockfile
VITE_DEV_PORT=3000 VITE_DEV_PROXY_TARGET=http://127.0.0.1:8080 pnpm run dev
```

如果页面有数据、生产构建却失败，检查 `docs/legal/` 是否与 frontend 并列，构建需要读取该目录。生产前端构建输出到 `backend/internal/transport/webassets/dist/`，不要手改这个生成目录。

## 只预览文档

从根目录执行。启动后使用终端给出的本地地址，修改 Markdown 可直接预览。生产构建和子路径验证见[发布检查](/develop/release)。

```bash
pnpm --dir docs-site install --frozen-lockfile
pnpm --dir docs-site run dev
```

## 按改动选择回归

| 改动 | 执行目录 | 验证命令 |
| --- | --- | --- |
| 仓库文档和临时文件 | 根目录 | `make check-docs`、`make check-repository-hygiene`、`git diff --check` |
| 前端单个功能 | `frontend/` | `pnpm exec vitest run src/features/media-studio`，将目录替换为目标功能 |
| 前端整体 | `frontend/` | `pnpm run lint:check`、`pnpm run typecheck`、`pnpm run test:run`、`pnpm run build` |
| 后端单元与模块 | `backend/` | `make check-layout`、`make test-unit` |
| 数据库、Redis 和迁移 | `backend/` | `make test-integration`，需 Docker 或项目约定的隔离测试服务 |
| 提交前的项目检查 | 根目录 | `make test`，另跑独立的 `make build-docs-site` |

根目录 `make test-frontend` 覆盖 lint、类型和关键 Vitest，完整测试使用 `pnpm run test:run`。后端 `make test` 还需要 golangci-lint。长任务可限制 Vitest 的 `--maxWorkers 2` 和 Go 的 `-p 2`，分别记录跳过或未实际连接的依赖。[完整开发说明](https://github.com/DR-lin-eng/sub2api-no2api/blob/main/DEV_GUIDE.md)
