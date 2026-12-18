# ISaint 画布：主仓、外挂与部署总说明

本文件是 `D:\open-ai-canvas` 根目录的总入口。它说明这个仓库里哪些是上游主项目、哪些是 ISaint 自己的修改、哪些东西不应该进主仓，以及本地、fork、生产服务器怎么保持同一版本。

更细的改动分类和提 PR 建议见：`ISaint画布改动分类与PR建议.md`。

## 1. 三层结构

```text
① 主仓（本目录）
   open-ai-canvas fork
   ├─ 上游代码：backend / web / docs / plugin-packages
   ├─ ISaint 内建修改：画布交互、资产、提示词库、渠道、计费、后台
   └─ 扩展骨架：yingce-agent

② 外挂 / 中间层（独立仓库或独立目录）
   ├─ D:\ohlao-ops        OHLao 统一供给网关
   ├─ D:\sub2api          Sub2API 上游聚合（外部项目，固定版本）
   └─ D:\isaint-platform  脱敏部署胶水、manifest、版本锚点

③ 生产环境
   /opt/yingce/src        源码
   /opt/yingce/backend    后端二进制 + migrate-sqlite-postgres
   /opt/yingce/web        前端静态文件
   /opt/yingce/data       连接配置、OHLao token、SQLite 回滚快照、上传
   PostgreSQL 15          127.0.0.1:5432，业务主库
   Redis 7                127.0.0.1:6379，限流/并发/租约/广播，AOF everysec
```

请求链路：

```text
浏览器 → Nginx 5180
  ├─ /        → /opt/yingce/web
  ├─ /api/    → 127.0.0.1:8095（本仓后端）
  └─ /newapi/ → 127.0.0.1:3002（Sub2API / New API）
                     │
                     ▼
             OHLao :8418（统一渠道与模型供给）
```

后端通过 `OHLAO_BASE_URL` 和 `OHLAO_TOKEN` 访问 OHLao；OHLao 再去接 Sub2API 和各视频上游。画布本身不直接维护一堆视频上游 Key。

## 2. 目录说明

| 路径 | 作用 | 是否上游 |
|---|---|---|
| `backend/` | Go 后端：认证、画布、资产、渠道、计费、插件运行时 | 上游 + ISaint 修改 |
| `web/` | React 前端：画布、资产视图、提示词库、后台 | 上游 + ISaint 修改 |
| `plugin-packages/` | 官方 `.yingce-plugin` 插件包 | 上游 + 自建插件 |
| `yingce-agent/` | 内置扩展/Agent 骨架 | ISaint |
| `docs/` | 上游文档 | 上游 |
| `docker/`、`docker-compose*.yml` | 容器与部署编排 | 上游 + ISaint |
| `scripts/` | 构建、检查脚本 | 上游 |
| `.local/` | 本地临时脚本、工具链、构建产物 | 不入库 |
| `dist-upload.zip` | 本地构建/上传包 | 不入库 |

`.local/` 里真正有复用价值的胶水已经脱敏迁到 `D:\isaint-platform\glue`；其余是临时文件、Go 工具链、二进制和上传包，不作为源码管理。

## 3. 修改分类

### A. 应该留在主仓的内建修改

这些是产品能力，和画布强耦合，外挂做不了或做了体验会碎：

- 画布节点交互、工具栏、资产视图、提示词库、Agent 形象。
- 渠道/模型管理、价格与计费口径、任务状态、资产同步。
- 后台与画布共用的接口、权限、数据模型。
- 官方插件运行时和插件包格式。

要求：集中提交、提交信息写清业务原因；能对应上游 PR 的，标注 PR 号，方便以后回提。

### B. 应该做插件/扩展的修改

这些可以走扩展点，不应该散改上游：

- 单个模型/渠道的接入适配。
- 单个节点的特殊能力、公司内部工具。
- 只影响某个租户或某套部署的 UI 小改动。

现状：`yingce-agent/` 是骨架，`plugin-packages/` 是官方插件目录；后续新增能力优先走插件。

### C. 必须外挂/中间层的修改

这些跨进程、跨仓库，或者带部署环境信息，进主仓会污染上游：

- OHLao 渠道、模型、Key、路由策略。
- Sub2API 的部署与配置。
- Nginx、systemd、证书、域名、端口。
- 渠道初始化、token 写入、模型补齐脚本。
- PostgreSQL / Redis 的安装、调参、迁移、备份与连接配置。
- 密钥、备份、构建产物。

这些统一放 `D:\isaint-platform` 或各自仓库，主仓只保留调用接口。

## 4. 版本与分支

- `isaint/integration`：唯一集成分支，日常开发和部署都从这里出。
- `vendor/upstream-batch1`：本轮接收 8 个上游 PR 的批次分支。
- `upstream/main`：上游主线，只读，不直接提交。

当前锚点：

- `isaint/integration` 代码锚点：`2a08d19f`（PostgreSQL 迁移 upsert 修复 + 回归测试；后续文档提交在其上）
- `vendor/upstream-batch1`：`30132818`（8 个 PR + 本说明）
- 生产源码：`/opt/yingce/src`，已同步到 `origin/isaint/integration`；代码锚点 `2a08d19f`，文档/配置提交以分支 tip 为准
- 生产后端/前端：2026-12-13 已部署本轮构建
- 生产数据层：PostgreSQL 15 + Redis 7（AOF everysec），已切库并验证写入

同步规则：

1. 本地提交并推 fork。
2. 服务器 `git fetch` + `checkout` 同一提交。
3. 构建后端、构建前端、部署、重启、验收。
4. 更新 `D:\isaint-platform\manifest.json` 和 `releases/` 快照。

源码可以三端一致；`.env`、数据库、上传素材、日志、构建产物不要求逐字节一致。

## 5. 构建与部署

### 后端

```bash
cd backend
go build -trimpath -o yingce-server ./cmd/server
```

生产业务库已切到 PostgreSQL 15，连接由 `/opt/yingce/data/database.env` 注入。仓库仍保留 SQLite 驱动和迁移工具，生产构建继续使用 CGO：

```bash
GOOS=linux GOARCH=amd64 CGO_ENABLED=1 go build -trimpath -buildvcs=false -o yingce-server ./cmd/server
```

`CGO_ENABLED=0` 的产物无法运行 SQLite 模式，也无法运行 `migrate-sqlite-postgres`；生产构建和迁移工具都不要用。

### 数据库

生产使用系统级 PostgreSQL 15 和 Redis 7，均只监听 `127.0.0.1`。`yingce.service` 同时加载：

```text
EnvironmentFile=-/opt/yingce/data/ohlao.env
EnvironmentFile=-/opt/yingce/data/database.env
```

`database.env` 关键项：

```text
CANVAS_DATABASE_DRIVER=postgres
DATABASE_URL=postgres://yingce:<password>@127.0.0.1:5432/yingce?sslmode=disable
REDIS_URL=redis://:<password>@127.0.0.1:6379/0
```

SQLite → PostgreSQL 迁移工具在 `backend/cmd/migrate-sqlite-postgres`，要 CGO=1 编译。完整部署、迁移、备份和回滚步骤见 `D:\isaint-platform\deploy\postgresql-redis.md`。

### 前端

```bash
cd web
bun install --frozen-lockfile
bun run build
```

需要 `web/inspiration-content.lock.json` 和 `web/bootstrap/inspiration-content-v1.zip`。构建产物在 `web/dist/`。

### 部署

前端必须通过 `scripts/deploy-web.sh` 部署（不能直接裸 rsync `--delete`，否则会清空 `remote-images` 缓存，且提示词库外链不会自动本地化）：

```bash
# 先在本地把 web/dist 传到服务器 /opt/yingce/web-staging，例如：
#   tar -czf dist.tar.gz -C web dist
#   scp dist.tar.gz root@ai1.isaint.cc:/tmp/
#   ssh root@ai1.isaint.cc 'rm -rf /opt/yingce/web-staging && mkdir -p /opt/yingce/web-staging && tar -xzf /tmp/dist.tar.gz -C /opt/yingce/web-staging --strip-components=1'
# 服务器上执行（脚本会保留 remote-images 缓存，并自动执行 localize-remote-images.py）：
bash scripts/deploy-web.sh /opt/yingce/web-staging
install -m 0755 yingce-server /opt/yingce/backend/yingce-server
systemctl restart yingce
```

服务器常驻副本：`/opt/yingce/backups/deploy-web.sh`、`/opt/yingce/backups/localize-remote-images.py`（cron 每 15 分钟兜底重跑外链本地化）。

Nginx、systemd 模板和 OHLao 脚本在 `D:\isaint-platform\deploy`、`D:\isaint-platform\glue`。

## 6. 本轮接收的上游 PR

| PR | 内容 | 处理 |
|---|---|---|
| #1247 | 文本计费漏计，chat usage 字段对解析 | 全量接收 |
| #657 | 缓存 Token 不重复计入普通输入 | 只取缓存成本修正 |
| #1248 | Gemini 思考 Token | 全量接收 |
| #1250 | 渠道 Key 代理保留分组 | 全量接收 |
| #994 | 排队状态超时显示 running | 全量接收 |
| #918 | 坏素材隔离，分页宽松解析 | 全量接收 |
| #1242 | 外链图片同步死循环 | 全量接收 |
| #626 | 出站保留网段拦截 | 全量接收，需核对内网 Endpoint |

暂不接收：#1241、#955、#1076。

## 7. 提 PR 回上游的原则

优先回提：

- 通用 bug 修复：计费、协议解析、资产同步、出站安全。
- 不依赖 ISaint 渠道/品牌/部署的改动。
- 有测试、能独立说明的改动。

不回提：

- ISaint 品牌、域名、渠道、OHLao 绑定。
- 只对当前部署有意义的 UI/配置。
- 带密钥、内部地址、内部模型的改动。

回提时从 `isaint/integration` 摘独立提交，不把整条集成分支推给上游。
