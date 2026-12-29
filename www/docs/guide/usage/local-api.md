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

## Preview a theme

Send an authenticated `POST /api/v1/themes/preview` with the absolute local
path to a JSON theme, a directory with `theme.json`, or a `.wox-theme` archive.
This renders a synthetic launcher using the host platform and bundled assets.
It never installs, selects, syncs or edits a theme, starts a query or captures
the desktop. Installation with `apply: false` still persists the theme.

```sh
curl --fail-with-body --noproxy '*' http://127.0.0.1:34989/api/v1/themes/preview \
  -H "Authorization: Bearer $WOX_API_TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{"path":"/Users/me/my-theme/theme.json","state":"actions","width":800,"scale":1.25,"timeMs":500,"seed":42}' \
  -o actions.png
```

| Field | Accepted values | Default |
| --- | --- | --- |
| `state` | `idle`, `widgets`, `home-results`, `home-mixed`, `searching`, `actions`, `preview` | `searching` |
| `width` | 320..1600 logical units before outer insets | 800 |
| `scale` | 1..3 physical pixels per logical unit | 1 |
| `timeMs` | 0..600000 integer milliseconds after entering the scene | 0 |
| `seed` | Unsigned 64-bit integer for interval positions, playback and choices | 0 |
| `appearance` | `light` or `dark` for appearance-dependent WoxView colors | Theme-derived |
| `reducedMotion` | Boolean | false |
| `diagnostics` | Boolean | false |
| `events` | Up to 32 synthetic interactions in chronological order | Empty |

Use `idle` for a blank homepage, `widgets` for a dense card grid,
`home-results` for results only and `home-mixed` for a row of cards above
the results. All four have empty input. The last two include a selected
result and accept `Select` without a preceding `Query`. To see a moving
selection just after switching rows, send these options with the theme path.

```json
{
  "state": "widgets", "timeMs": 1250, "diagnostics": true,
  "events": [
    {"at": 0, "action": "Show"},
    {"at": 200, "action": "Compose", "text": "sh"},
    {"at": 400, "action": "Query", "text": "书"},
    {"at": 1200, "action": "Select", "index": 2},
    {"at": 2000, "action": "Clear"}
  ]
}
```

Each request renders one frame. The renderer replays events up to and
including `timeMs` on the same animation clock. Times are absolute integer
milliseconds from opening (0..600000). Ties use array order. Future events
are validated and have no effect on the frame. A nonempty list adds
`replay: true` to the diagnostics response.

- Optional `Show` must come first at 0. It opens the configured
  homepage or `idle` for a search or panel state. Without `Show` the
  requested initial state applies.
- `Query` and `Compose` replace the whole input with committed or in-progress
  text (up to 512 UTF-8 bytes) and select the first sample result. Empty
  text or `Clear` restores the homepage.
- `Select` requires a zero-based `index` from 0 to 5. It requires results,
  as do `OpenActions`, `CloseActions`, `OpenPreview` and `ClosePreview`.
  Panels are mutually exclusive. Closing returns to the results list.

The default response is `image/png`. The canvas includes all declared
exterior insets and is bounded to 12 Mi pixels. With `diagnostics: true`
the response is JSON containing `png` (base64), physical `width`, `height`,
`imageBytes` charged to the theme cache, and `diagnostics`. Each diagnostic
has a `code`, `target` and optional numeric `value`.

- `lowContrast` estimates a text/background ratio below 4.5 using resolved
  colors. Check the rendered artwork and actual desktop separately.
- `outsideCanvas`, `clipped` and `hiddenLayer` flag conservative paint bounds
  or insufficient free space. A crop can be intentional.
- `hostAnimation` and `largeAnimatedLayer` indicate potential redraw work.
  `imageBudget` signals at least 90% of the theme image allowance.

Use the same time, seed, platform and size to compare designs. The preview
uses sample results and simulated window material. Native embedded views,
desktop blur, real plugin content and compositor performance need live checks.
Only one preview runs at once. Busy requests return 409. Invalid options
return 400, theme or render errors return 422, and the timeout is 30 seconds.

## Install a theme

Send `POST /api/v1/themes/install` with the same authorization header and a JSON object containing an absolute local `path` and optional `apply` boolean (defaults to `true`). The path may be a `.json` theme file (sibling assets are loaded when referenced), a `.wox-theme` archive, or a directory containing `theme.json`.

```sh
curl --noproxy '*' http://127.0.0.1:34989/api/v1/themes/install \
  -H "Authorization: Bearer $WOX_API_TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{"path":"/Users/me/my-theme/theme.json","apply":true}'
```

The response contains `themeId`, `name`, `version`, `schemaVersion` and `applied`. On validation failure (HTTP 422), the error object includes a `message` field describing the exact schema, version, or asset issue so scripts and AI agents can fix and retry.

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
