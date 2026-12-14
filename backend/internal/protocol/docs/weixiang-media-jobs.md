# 微象 Media Jobs 视频协议

微象开放平台使用“素材上传 → 创建任务 → 轮询任务 → 下载成片”的异步媒体任务合同。它不是 OpenAI `/v1/videos` 兼容线，参考素材必须先上传取得 `assetId`，创建任务时用 `referenceAssetIds` 引用，成片再按任务返回的 `assetId` 下载。

## 接口

{{OPERATIONS}}

补充端点：

- 上传参考素材：`POST /assets/reference?name=<文件名>`，`Content-Type: application/octet-stream`，请求体为原始文件字节。
- 下载成片：`GET /assets/{assetId}/content?download=1`，继续使用同一个 Bearer 密钥。
- 型号目录：`GET /models`，返回当前账号可见的 `models` 数组、`generationSpec` 和 `inputDefinition`。

所有请求都需要 `Authorization: Bearer <渠道密钥>`，并带 `X-Weixiang-Contract: 2`。创建任务和素材上传还需要每次操作稳定的 `Idempotency-Key`；宿主会把同一任务的幂等键复用于创建请求。

## 模型

模型标识来自微象 `GET /models` 返回的 `id`，例如 `model-05-8f8273e01dc501a7d93658e1`。`displayName`、`kind`、`generationSpec` 仅用于后台展示和参数选项，不在适配器里硬编码型号能力。

当前协议按视频能力接入。上游型号声明的时长、分辨率、比例和参考素材上限由渠道模型配置与画布参数共同约束；适配器只发送当前请求明确选择的字段，不根据型号名称猜价格或能力。

## 参数

{{PARAMETERS}}

创建请求固定发送 `acceptPricing: true`，表示同意按微象型号公开计费规则提交。参考素材按图片、视频、音频顺序上传，取得的 `assetId` 写入 `referenceAssetIds`，原始名称写入 `referenceNames`。`negativePrompt` 和 `facePrivacy` 仅在请求提供时发送。

上游返回的 `job.state` 映射为宿主任务状态：`queued/preparing_references/submitting` 等待，`running/importing` 处理中，`succeeded` 且 `assetAvailable=true` 成功，`failed/cancelled` 失败。成功响应只把 `assetId` 放进媒体 metadata，由结果接口再下载，不把 `assetId` 当成媒体 URL。

## 官方

微象官方文档：<https://weixiangapi.com/#docs?section=videos>。接口字段、错误码、报价和保留期以该文档及当前账号实际返回为准。常见错误包括 `binary_required`（素材必须是原始字节）、`json_required`（创建必须是 JSON）、`upload_busy`（上传暂未受理）和计费/权限相关错误。

微象还提供 `POST /media/quotes` 先核价、再按 `quoteId` 和 `approvedAmountFen` 创建任务的严格报价流程。本适配器当前走 `acceptPricing: true` 直接创建，以避免在画布下单链路中增加第二次确认；需要核对上游真实价格时，应在后台单独做报价预检，不把报价请求混入每次生成。

## 宿主运行时合同

- Base URL 填写微象开放平台根地址，例如 `https://weixiangapi.com/api/v1/openapi`；适配器使用 `DirectPath` 直接拼接 `/assets/reference`、`/media/jobs` 和 `/assets/{assetId}/content`，不会再补 `/v1`。
- 密钥只保存在渠道配置中，由宿主注入 Bearer 请求头；不写入任务正文、日志或插件清单。
- `X-Weixiang-Contract: 2` 由适配器统一添加。缺少该头时，微象可能按旧合同返回不同字段，宿主不应依赖旧字段猜测。
- 素材上传使用原始字节，不使用 multipart。图片、视频、音频分别按 `UploadKinds` 触发前置上传；恢复已有任务时不会重复上传。
- 创建任务的 `Idempotency-Key` 来自宿主请求元数据，超时后保留原键核对，不自动换键重发收费请求。
- 轮询只按原 `job.id` 查询；成功但没有 `assetId`、`assetAvailable=false`、失败或待核对状态都必须如实返回，不能生成伪结果。
- 下载使用成功任务的 `assetId`，并继续带同一个 Bearer 和合同版本头；下载失败按宿主媒体保存错误处理，不降级为空结果。
- 当前实现覆盖上传、创建、轮询、取消和按 `assetId` 下载；未实现微象的报价确认、多图 `resultAssets` 批量下载和夜间队列取消界面，这些能力需要后续单独补适配和测试。
