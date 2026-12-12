# 本地 HTTP API

本机脚本可以通过 HTTP API 查询 Wox、执行结果操作和安装插件。

> 此接口适用于开发版。v2.5.1 和 v2.5.2-beta.2 尚未提供此功能。若只需在 Wox 窗口中显示查询，可使用[深度链接](./deep-link.md)。

在 **设置 → 通用 → 开发者** 中开启 **本地 HTTP API**。该功能默认关闭，只监听 `127.0.0.1`。默认端口为 `34989`，可以自行修改。开启 **设置 → 隐私 → 退出时清除本地数据** 会关闭 API。

从开发者分组复制访问令牌，妥善保管。持有令牌的程序可以执行插件操作和安装可执行代码。令牌只保存在本机，重启 Wox 后继续有效。重新生成令牌会立即撤销旧令牌和已有查询句柄。关闭 API 会释放端口和查询句柄。

## 查询

使用 `POST /api/v1/queries` 发送查询文本。以下示例假设已将令牌存入环境变量 `WOX_API_TOKEN`。如果修改过端口，请替换示例中的端口号。

```sh
curl --noproxy '*' http://127.0.0.1:34989/api/v1/queries \
  -H "Authorization: Bearer $WOX_API_TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{"query":"23+19","limit":5,"timeoutMs":3000}'
```

传入非空的 `query`，也可以使用 `{"queryType":"input","queryText":"23+19"}`。可选参数 `limit` 默认沿用 Wox 的结果数量设置，最大为 1000。`timeoutMs` 默认值为 5000，最大为 15000。

响应包含 `queryId`、`expiresAt`、`timedOut` 和已排序的 `results`。超时会返回已收集的结果并标记 `timedOut: true`。每条结果包含 `id`、`pluginId`、`title`、`subtitle`、`score` 和 `actions`。可选的 `icon` 和 `preview` 包含 `type` 和 `data`。图标支持 emoji、SVG 和 base64，预览支持文本和 Markdown。客户端应当把插件内容当作不可信输入。Wox 不在这些字段中提供原生视图、内部媒体地址或本地文件引用。

每次查询使用独立会话和最近的活动窗口快照，跳过输入防抖，无匹配项时尝试常规兜底结果。Wox 会忽略针对主窗口的操作。通过 API 查询和执行动作时，启动器不会自动记录查询历史、更新最近使用列表或调整排序权重。插件仍可执行外部操作或保存自己的数据，例如颜色插件会记录查询过的颜色。

## 执行操作

从查询结果中选择操作。每个操作包含 `id`、`name`、`isDefault` 和 `requiresInteraction`。对三个 ID 分别做 URL 编码，使用同一个授权头发送 POST 请求，无需请求体。

```text
/api/v1/queries/{queryId}/results/{resultId}/actions/{actionId}/execute
```

分发成功会返回 `{"executed":true}`。异步插件可能仍在执行。句柄在同一次查询中可重复使用，有效期 60 秒。请按顺序执行操作。进行中和保留的查询会话合计最多 64 个。需要交互的动作请在 Wox 窗口执行。

## 安装插件

使用同一授权头调用 `POST /api/v1/plugins/install`，请求体为包含本机绝对路径的 JSON，例如 `{"path":"/Users/me/Example.wox"}`。响应包含 `pluginId`、`name`、`version`、`runtime` 和 `triggerKeywords`。如需审核新增权限，请使用[交互安装入口](./deep-link)。

## 错误处理

请使用本机 HTTP 客户端。Wox 拒绝所有带 `Origin` 请求头的请求。`Host` 必须为 `127.0.0.1` 或 `localhost` 加上实际监听端口，例如 `127.0.0.1:34989`。请求体最大为 64 KiB。错误以 JSON 返回，例如 `{"error":{"code":"expired"}}`。

| HTTP 状态码 | 处理方式 |
| --- | --- |
| 400 | 检查请求体、查询参数或插件包绝对路径。 |
| 401 / 403 | 检查令牌、主机名和来源。 |
| 404 / 405 | 检查路径、请求方法和操作 ID。 |
| 409 | 另一个操作正在执行，或需要用户交互。 |
| 410 | 重新查询以获取有效句柄。 |
| 422 | 操作执行或插件安装失败。 |
| 429 | 等待已有查询会话到期。 |
| 504 | 操作或安装超时，请先确认是否已生效再重试。 |
