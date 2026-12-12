# Local HTTP API

Local scripts can search Wox, run actions, and install plugins over HTTP.

> This API is available in development builds. Wox v2.5.1 and v2.5.2-beta.2 do not include it. To show a query in the launcher, you can use a [deep link](./deep-link.md).

Open **Settings → General → Developer** and turn on **Local HTTP API**. The API is off by default. It listens only on `127.0.0.1`, on port `34989` unless you choose another port. Enabling **Settings → Privacy → Clear local data on exit** disables the API.

Copy the token in Developer settings and provide it to your client as a secret. Anyone holding it can run plugin actions and install executable code. The token stays on this device across restarts. Regenerating it immediately invalidates the previous token and all query handles. Turning the API off closes the listener and releases the handles.

## Query

Send `POST /api/v1/queries` with your search text. This example assumes you have set `WOX_API_TOKEN` in your shell. Replace the port if you changed it.

```sh
curl --noproxy '*' http://127.0.0.1:34989/api/v1/queries \
  -H "Authorization: Bearer $WOX_API_TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{"query":"23+19","limit":5,"timeoutMs":3000}'
```

Send a nonempty `query` or the equivalent `{"queryType":"input","queryText":"23+19"}`. The optional `limit` defaults to the Wox result count and accepts up to 1,000. The default timeout is 5,000 ms and the maximum is 15,000 ms.

The response contains `queryId`, `expiresAt`, `timedOut` and an ordered array of `results`. A timeout returns the available results with `timedOut: true`. Each result includes `id`, `pluginId`, `title`, `subtitle`, `score` and `actions`. Optional `icon` and `preview` objects contain `type` and `data`. Icons can be emoji, SVG or base64. Previews can be text or Markdown. Treat plugin content as untrusted. Wox omits native views, internal media URLs and local file references from these fields.

Each query runs in its own session, uses the last active window snapshot, skips typing debounce, and tries normal fallback results when no plugin matches. Wox ignores changes to the launcher window. API queries and actions do not update the launcher’s query history, recent items, or ranking weights. Plugins can still perform external operations and save their own data. For example, the Color plugin records colors you look up.

## Run an action

Choose an action from a returned row. Each action has `id`, `name`, `isDefault` and `requiresInteraction`. URL-encode the three IDs individually. Send a POST with the same authorization header and no body.

```text
/api/v1/queries/{queryId}/results/{resultId}/actions/{actionId}/execute
```

A successful dispatch returns `{"executed":true}`. Asynchronous plugins may still be working. Handles are reusable for 60 seconds within that query. Run actions sequentially. Wox retains up to 64 simultaneous requests and live query sessions. Run interactive actions in the launcher.

## Install a package

Send `POST /api/v1/plugins/install` with the same authorization header and a JSON object containing an absolute local path, for example `{"path":"/Users/me/Example.wox"}`. The response contains `pluginId`, `name`, `version`, `runtime` and `triggerKeywords`. If new permissions require review, open the [interactive installer](./deep-link) to approve them.

## Errors

Use a local HTTP client. Wox rejects any request with an `Origin` header. The `Host` header must contain `127.0.0.1` or `localhost` and the configured port, such as `127.0.0.1:34989`. Request bodies are limited to 64 KiB. Errors use a JSON object such as `{"error":{"code":"expired"}}`.

| HTTP status | Meaning |
| --- | --- |
| 400 | Check the body, query options or absolute package path. |
| 401 / 403 | Check the bearer token, host and origin. |
| 404 / 405 | Check the route, method and action IDs. |
| 409 | Another operation is busy or user interaction is required. |
| 410 | Run the query again to get fresh handles. |
| 422 | The action or installation failed. |
| 429 | Wait for existing query sessions to expire. |
| 504 | Check the operation’s effects before retrying an action or installation. |
