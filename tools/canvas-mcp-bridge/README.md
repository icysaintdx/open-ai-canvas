# Canvas MCP Bridge

把影策画布（`https://canvas.isaint.cc`）的 Canvas MCP 入站连接器桥接为 **stdio MCP Server**，让 Codex、WorkBuddy、Antigravity、Gemini、豆包等任意支持 MCP 的编程 Agent 直接操作画布：

- 批量创建画布、节点与连线（`canvas_create` / `canvas_add_nodes` / `canvas_apply_ops`）
- 查询模型目录（`model_catalog`）
- 批量提交生图 / 生视频任务（`generate_media` / `generate_batch`）并等待结果自动回写画布节点（`task_status` / `task_wait`）
- 上传本机图片、视频、音频到资源库并登记素材库（`canvas_upload_file` / `canvas_upload_files`）

## 环境要求

- Node.js 18 或更高版本
- 零第三方依赖，单文件即可运行

## 获取脚本

```bash
curl -fsSL https://canvas.isaint.cc/mcp/canvas-mcp-bridge.mjs -o canvas-mcp-bridge.mjs
```

也可以直接在画布「设置 → 外部 Agent 接入」中点击「下载本地桥接脚本」。

## 创建 Canvas API Token

1. 打开画布 `设置 → 外部 Agent 接入`
2. 填写 Token 名称，选择有效期并点击「创建 Token」
3. 立即复制只显示一次的明文 Token（形如 `yc_...`）

Token 在后端仅保存 SHA-256 摘要，可随时在设置页单独吊销。

## 配置 MCP 客户端

### Codex CLI

```bash
codex mcp add yingce-canvas -- node /path/to/canvas-mcp-bridge.mjs --url https://canvas.isaint.cc --token yc_你的Token
```

### 通用 `mcpServers` JSON

```json
{
  "mcpServers": {
    "yingce-canvas": {
      "command": "node",
      "args": ["/path/to/canvas-mcp-bridge.mjs"],
      "env": {
        "CANVAS_API_URL": "https://canvas.isaint.cc",
        "CANVAS_API_TOKEN": "yc_你的Token"
      }
    }
  }
}
```

也支持命令行参数 `--url <画布站点地址>`、`--token <Token>`，或环境变量 `CANVAS_API_URL`、`CANVAS_API_TOKEN`。

## 本机素材上传

`canvas_upload_file` 的实现步骤：

1. 通过画布分片上传接口上传本地文件到资源库
2. 自动登记为素材库 Asset（返回 `assetId`）
3. 返回 `storageKey`（`resource:<id>`）、`assetId`、`url` 以及图片/视频尺寸

作为生成参考图时，把 `storageKey` 直接放进 `generate_media.referenceImages` 即可。

写入画布图片 / 视频节点时，推荐只传 `type`、`title`、`storageKey`，服务端会自动补齐 `assetId`、`content`、`naturalWidth`、`naturalHeight`、`mimeType`、`bytes` 和 `status=success`；也可以显式传 `assetId` 或完整 `metadata`。

## 远端工具

| 工具 | 说明 |
| --- | --- |
| `canvas_list` | 列出当前账号的画布 |
| `canvas_get` | 读取画布完整节点与连线 |
| `canvas_create` | 创建画布并批量建节点/连线 |
| `canvas_add_nodes` | 向已有画布批量追加节点与连线 |
| `canvas_apply_ops` | 执行 create/patch/remove 等底层操作 |
| `model_catalog` | 查询可用图片/视频模型与参数 |
| `generate_media` | 提交单个生图/生视频任务并自动回写节点 |
| `generate_batch` | 一次提交最多 50 个生成任务 |
| `task_status` | 查询任务状态与产物 |
| `task_wait` | 等待任务完成并触发节点回写 |
| `task_list` | 列出画布最近任务 |

本地桥额外提供：

| 工具 | 说明 |
| --- | --- |
| `canvas_upload_file` | 上传本机单个文件并登记素材库 |
| `canvas_upload_files` | 批量上传多个文件或整个目录中的媒体（默认 50，最大 200） |

## 工作流示例

在任意已接入的 Agent 中直接下达任务：

> 读取本地的分镜脚本和参考图，在「短剧第 1 集」画布里批量创建 6 个镜头节点并连线，按 9:16 批量生图；全部提交后等待结果，把失败项列给我。

Agent 会依次调用 `canvas_upload_files` → `canvas_add_nodes` → `generate_batch` → `task_wait`，生成结果会自动写回对应节点。