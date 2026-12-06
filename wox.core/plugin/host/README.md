# Plugin host RPC

`host_websocket.go` owns the host connection, incoming envelopes and outgoing
Core-to-plugin calls. `plugin_request.go` resolves plugin callers, propagates
launcher/query context, dispatches plugin-to-Core calls and writes one response
per completed request. Unknown methods, missing callers, invalid required
arguments and API panics produce error responses rather than leaving host
promises unresolved. A result that cannot be serialized also receives an error.
Disconnected transports can only log a failed send; this is not a delivery guarantee.

Operation handlers live with related protocol behavior:

- `plugin_request_app.go`: app visibility, clipboard, screenshot, appearance,
  notifications, logging and toolbar messages.
- `plugin_request_query.go`: query changes, query commands, plugin information,
  trigger keywords and incremental results.
- `plugin_request_settings.go`: setting reads and both setting-write contracts.
- `plugin_request_callbacks.go`: callback registrations and callback payloads.
- `plugin_request_tools.go`: plugin tool options, structured errors and callback
  invocation ownership.
- `plugin_request_ai.go`: AI stream startup and stream status callbacks.

Handlers decode the existing string-valued parameters into plugin API types and
return `(result, error)`. They never write a response directly. Required string
parameters distinguish absence from an empty value. Keep method names, parameter
keys, response field casing and the following compatibility behavior unchanged:

- Void calls acknowledge with `""`; missing updatable results return `null`.
  Present updatable results remain JSON encoded inside a string.
- Screenshot/theme options retain their existing defaults. Optional query hints
  and clipboard image decoration retain their existing fallback behavior.
- `SaveSetting` remains supported, including its boolean string conversion.
  `RefreshQuery` accepts both selected-result key spellings.
- Trigger registration and plugin tools retain errors inside their named result
  structs. AI stream startup failures retain an empty acknowledgement and report
  the failure through `onLLMStream` when a callback ID is available.
- Callback registration replies and later callback RPCs are separate messages.

Both Node and Python SDKs keep their published signatures and wire format.

Core starts each Python or Node host with a fresh random secret in
`WOX_HOST_SECRET`. The host removes it from its environment, listens only on
IPv4 loopback, and accepts a single connection whose `X-Wox-Host-Secret`
handshake header matches and whose request has no `Origin` header. The response
must include `X-Wox-Host-Protocol: 1` so Core refuses outdated host bundles.
Core keeps the secret for reconnects; restarting a host creates a new one.
Build Core and both host bundles together. This protects the host from network
and browser connections, not from plugins or other code running with the user's
privileges. Authenticated Core requests may load plugins from user-configured
development directories.

`ShowToastMsg` sends an optional one-shot action ID. The host retains its
callback until core sends `toastMsgAction` to invoke or release it; failed
requests and plugin unload also release the host callback. Legacy `Notify`
requests keep their existing route.

For toolbar messages, bundled hosts retain action callbacks as a private snapshot
per message, independently of public action IDs. Core retires the snapshot when
its message is replaced, rejected, cleared, expires, or leaves the session;
in-flight actions finish first. A discarded pending message is retired too.
System toolbar messages only cover plugin messages and do not retire snapshots.
Cleanup retries while the same host reconnects and stops when that host is replaced.
Older hosts without managed snapshots retain the existing wire behavior.

Core-to-host query and MRU requests carry the optional internal `ManagedQuery`
flag. Core releases those callbacks with `releaseQueryResults`, scoped by the
envelope's `SessionId` and `QueryId`, after evicting the result set. This message
applies to all plugins in that host and does not invoke plugin code. Core permits
this cleanup while offline mode blocks ordinary plugin calls. Hosts retain
callbacks by session, query, result and action IDs; publishing a later query
never clears another query's callbacks. An explicit scope miss never falls back.
Unscoped legacy access requires an unambiguous result, and hosts retain at most
32 queries per session for older Core builds without managed lifetimes.

Query, push, update, form and MRU paths use the same host-owned callback store.
Released buckets reject late responses, while plugin unload invalidates the
store held by that plugin's API. Update patches preserve omitted callbacks of
the same type and remove omitted actions when the action list is replaced.
An update with actions logs a warning if its callback scope is missing, ambiguous
or already released. Asynchronous plugins should preserve the query Context.

This boundary does not impose a new deadline on plugin-to-Core calls; operations
such as screenshot selection may wait for user interaction. It prevents the
dispatcher's silent exits from stranding requests while the connection is alive.

Run `go test ./plugin/host` from `wox.core` for protocol tests. The WebSocket tests
cover error delivery, correlation, legacy defaults and callback behavior without
launching plugin processes or changing user settings.

Legacy plugin `Notify` requests and script `notify` actions display a Toast via
`ShowToastMsg`; they do not replace or depend on the launcher toolbar message.

Each external host accepts one plugin load over its lifetime, including failed
imports. Core binds inbound calls to the dedicated process and plugin ID.
An empty standby receives no plugin privileges. Native process groups on Unix
and Job Objects on Windows define helper cleanup and resource attribution.
The `scheduled`, `onInvokePluginTool`, `onExecuteResultAction` and
`onSubmitResultActionForm` requests resolve the public manifest handler on the
loaded plugin. Core validates declarative metadata before assigning a host.

## Isolated host lifetime

A dispatched action, form submission, toolbar action, hotkey or deep link carries a private
`TaskCompletionId`. The host acknowledges dispatch after looking up the callback and sends a
second response when its asynchronous work settles. Core releases the activity on completion
or disconnect of the dispatch socket, and on interpreter exit. This keeps the RPC deadline independent of the user's task.

On Windows, ordinary helper processes inherit the plugin job. Python adds
`CREATE_BREAKAWAY_FROM_JOB` to explicit `DETACHED_PROCESS` launches. For Node's asynchronous
`spawn(..., { detached: true })`, a Windows Node-API module creates the application with breakaway and
returns its actual PID directly. Node retains its ChildProcess streams and events.
The build stages the architecture-specific module beside the host. A missing module
reports an unsupported detached launch while ordinary plugin helpers remain usable.

## Embedded WASM host

In ABI v1, a Rust SDK action may send an optional `HostCallbackId` alongside its
public `Id`. Core caches the binding on the result row and echoes it when executing
the action or submitting its form. Plugins continue to receive their public action
IDs and context data. When an older Core omits the binding, the SDK can dispatch a
public ID only if it identifies one callback in the supplied session and query.
Query eviction, plugin preview events and releases, and managed toolbar snapshot
retirement all target the guest generation that published the resource. Queued
cleanup may finish after recovery, even if the new guest reuses a document or
snapshot ID. Only the original live guest receives the cleanup.

The WASM PR workflow builds the Rust fixture and runs `TestRustToastActionContract`
against the Go host. `ShowToastMsgOption::with_action` registers one callback
when the toast is shown. A click consumes it and delivers the action's context
data. Dismissal, replacement and a failed show discard it. A plain toast omits
the action field.

### Continuous typing benchmarks

Build the fixture from `wox.plugin.rust` with
`cargo +stable build --locked --release --target wasm32-wasip1 -p test-fixture-wasm`.
Run the benchmarks separately from `wox.core` to avoid competing for CPU.

```sh
go test -tags sqlite_fts5 ./plugin/host/wasm -run '^$' -bench '^BenchmarkWasmTyping$' -benchtime=100x
go test -tags sqlite_fts5 ./test/wasmtyping -run '^$' -bench '^BenchmarkTypingFirstBatch$' -benchtime=100x
```

Each sample sends four edits 20 ms apart. The host benchmark measures the final
edit through the guest's first result batch, gate waits across all four edits,
successful module rebuilds per burst and time spent replaying Init (including
interrupted attempts). The queued case holds the gate until the final edit.
The executing cases give intermediate prefixes 150 ms of guest work. The indexed
fixture constructs and sorts 50,000 strings on each Init.

The UI benchmark uses the same guest through CoreServices, the query scheduler
and result batching. It measures the final edit until the view receives the first
snapshot with that edit's result, before native rendering. In development logs,
join `query_timing stage=wasm_query` to `record_flush_batch` by query ID to
compare gate wait, rebuild count and recovery Init time with the first visible flush.
The indexed debounce control runs the same search with the fixture command's
`DebounceMs` set to 35.

In a 100-burst run per scenario on an Apple M3 Max (macOS arm64), canceling three
queued prefixes caused zero rebuilds. Interrupting the guest on the same cadence
averaged three rebuilds per burst. With the 50,000-entry index, recovery Init
took 157 ms at P95. The UI first-batch P95 was 5.6 ms with a warm index, 166 ms
when typing interrupted the guest, and 41 ms with the 35 ms command debounce.
These results support keeping immediate cancellation as the default and tuning
debounce per command when rebuilding expensive plugin state dominates latency.
