# Plugin host RPC

## Testing WASM plugins

Host contract tests use the in-tree Rust fixture. For a specific plugin, keep
`tests/wasm_integration_test.go` in its own repository, use `package wasm`, and
prefix tests with `TestExternalPlugin`. Read the checkout path from
`WOX_TEST_PLUGIN_DIR`. Build the plugin first, then run
`python3 scripts/run_wasm_plugin_tests.py /path/to/plugin` from the Wox root.
The runner uses a temporary Go overlay and isolated data directories. Only
run suites you trust, since Go tests execute as native code.

## Transport

Core creates a per-process Unix socket or current-user Windows named pipe before
launching a Node.js or Python host. The child connects to that address and sends
the one-time `WOX_HOST_SECRET` as its first frame. Core closes the listener after
authentication. Each frame is a four-byte little-endian length followed by up
to 64 MiB of UTF-8 data. Subsequent frames carry JSON RPC envelopes. Interpreters
can log to stdout and stderr independently of the connection.

`ipc.go` owns the stream and `host_ipc.go` owns incoming envelopes and outgoing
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

Each Python or Node host removes `WOX_HOST_SECRET` from its environment
before loading plugin code. Each new host gets a fresh address and secret.
Build Core and both host bundles together. The stream is scoped to one local
user. Only run trusted plugins and development packages on that account.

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

Node.js and Python start each incoming query even while a previous asynchronous
query for that session is still running, up to 4 concurrent queries per plugin
and session (returning `QuerySkipped` once that cap is full so uncooperative
plugins cannot accumulate tasks without bound). Core stops waiting for a
superseded RPC and sends `cancelQuery` with its request ID. The host aborts
that query's signal (Node.js) or cancels its task (Python). New input can run
before the cancellation arrives or while the old query is cleaning up.
Synchronous work that blocks the plugin's event loop delays all incoming
requests to that process.

Query, push, update, form and MRU paths use the same host-owned callback store.
Released buckets reject late responses, while plugin unload invalidates the
store held by that plugin's API. Update patches preserve omitted callbacks of
the same type and remove omitted actions when the action list is replaced.
An update with actions logs a warning if its callback scope is missing, ambiguous
or already released. Asynchronous plugins should preserve the query Context.

This boundary does not impose a new deadline on plugin-to-Core calls; operations
such as screenshot selection may wait for user interaction. It prevents the
dispatcher's silent exits from stranding requests while the connection is alive.

Run `go test ./plugin/host` from `wox.core` for protocol tests. The in-memory stream tests
cover error delivery, correlation, legacy defaults and callback behavior without
launching plugin processes or changing user settings.

Legacy plugin `Notify` requests and script `notify` actions display a Toast via
`ShowToastMsg`; they do not replace or depend on the launcher toolbar message.

Each external host accepts one plugin load over its lifetime, including failed
imports. Core binds inbound calls to the dedicated process and plugin ID.
An empty standby receives no plugin privileges. Native process groups on Unix
and Job Objects on Windows define helper cleanup and resource attribution.
Windows samples only the PIDs in each host job and queries their image names
and parent PIDs directly. This keeps the five-second resource check independent
of the number of unrelated processes on the machine.

The `unifiedRefresh` RPC passes one JSON `Option` to the opt-in `refresh`
provider and expects a `Snapshots` array in the result. The legacy
`scheduled`, `onInvokePluginTool`, `onExecuteResultAction` and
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

On macOS, Linux and Windows each guest reserves its bounded linear address
space. macOS and Linux use a private anonymous mapping. Windows reserves
the range with VirtualAlloc and commits only the initial pages and each
newly requested suffix. Growth exposes zeroed pages without copying the
previous heap. The configured memory limit and the reported logical
size still come from wazero. Cancellation may close a module while a host
callback is unwinding, so the call gate owns the mapping through the last
guest frame. Failure, replacement and unload release the old mapping before
a new guest can use the slot.

Run `BenchmarkWasmMemoryGrowth` and `BenchmarkWasmWidgetWakeup` with the
Rust fixture built as described below. The first reuses a compiled module,
grows by 1 MiB sixteen times and writes to each new OS page. The second
includes host startup, loading from the warm compilation cache, a widget
snapshot and shutdown. Go's B/op counts cumulative Go heap allocations
and excludes native mappings. It does not measure resident memory.

In ABI v1, a Rust SDK action may send an optional `HostCallbackId` alongside its
public `Id`. Core caches the binding on the result row and echoes it when executing
the action or submitting its form. Plugins continue to receive their public action
IDs and context data. When an older Core omits the binding, the SDK can dispatch a
public ID only if it identifies one callback in the supplied session and query.
Query eviction, plugin preview events and releases, and managed toolbar snapshot
retirement all target the guest generation that published the resource. Queued
cleanup may finish after recovery, even if the new guest reuses a document or
snapshot ID. Only the original live guest receives the cleanup.

Each query also carries a private `PreviewBindingId`. Core echoes it for events
and release, so a late hide can target a previous installation even if the
session, query and document IDs match. Query eviction releases row callbacks
and unused preview candidates. An installed plugin preview stays live through
its final hide and release. The SDK accepts older hosts that omit the binding.
Plugins need to rebuild with the updated SDK for this isolation.

Interactive tasks can acquire a keep-alive lease. Permission prompts have
their own eligibility checks. Scheduled and alarm handlers cannot start a
lease. A module replacement releases its leases and archive handles before
replaying Init. Committed setting notifications can outlive the submitting
call, with a 30-second delivery deadline and a generation check.

Rust producers can attach `QueryResult::with_payloads`. Omitting payloads from
`UpdatableResult` preserves them and `with_payloads(vec![])` clears them.

### Rust SDK coverage

`TestRustSDKMethodCoverage` checks the literal method names in both directions.
The table lists every exception to the typed Rust SDK surface. It covers names
only. The in-tree guest tests exercise serialization and callback lifetimes.

| Direction | Status | Methods |
| --- | --- | --- |
| To Core | Compatibility entry, use the typed setting writer | `SaveSetting` |
| To Core | Folder paths unavailable in the sandbox | `GetCacheFolder`, `GetDataFolder` |
| To Core | Deprecated, declare Commands in plugin.json | `RegisterQueryCommands` |
| To guest | Rust supports toolbar display only | `retireToolbarSnapshot`, `toolbarMsgAction` |

### Runtime contracts

The [Rust SDK guide](../../../wox.plugin.rust/README.md) covers the typed calls and manifest permissions.
`TestWasmSDK` integration cases exercise the compiled Rust fixture through both ABI directions.
Drag listeners stay registered across events. AI streams use a generation-bound callback and
outlive the initiating guest call. Host shutdown cancels the stream. The SDK drops the callback
on `finished` or `error`. Local image paths and file attachments cannot be resolved by a provider
on behalf of a sandboxed plugin.

A user-selected Glance can wake an idle WASM plugin. Core sends `glance` with the requested
IDs and refresh reason. An optional action routes through `glanceAction` by stable ID and
context data. Only the click is interactive. The plugin can request a refresh with `RefreshGlance`.


The WASM PR workflow builds the Rust fixture and runs `TestRustToastActionContract`
against the Go host. `ShowToastMsgOption::with_action` registers one callback
when the toast is shown. A click consumes it and delivers the action's context
data. Dismissal, replacement and a failed show discard it. A plain toast omits
the action field.

A superseded query cancels its host API context immediately. The guest has a
15 ms grace period to finish unwinding and release the call gate. A clean return
preserves its linear memory and index. The host discards the stale result and
rejects further API calls from that query, except pure host-resource cleanup
(`CloseArchive`, `ReleaseKeepAlive`). If the guest keeps executing WASM past the
grace period, wazero interrupts it and the next call recovers the instance. A
query deadline or host shutdown bypasses the grace period. A blocking Go host
operation must honor its context to return control to wazero.

Rust plugins can poll `ctx.is_canceled()` between batches of CPU work. Size the
batches so the query has time to return within the grace period. This example
checks once per 256 entries.

```rust
for batch in self.index.chunks(256) {
    if ctx.is_canceled() {
        return Ok(QueryResponse::default());
    }
    // Search this batch.
}
```

The host advertises `queryCancelProbe: true` in the query envelope. This enables
a scalar probe on the original ABI v1 import: `wox_api(0, 0)` returns 1 for a
canceled query and 0 otherwise, without a JSON round trip or guest allocation.
Both `ctx.is_canceled()` and automatic response-encoding polling use this probe:
the Rust SDK polls at the start, every 16 KiB of JSON output, and before handing
off the completed response, discarding partial output on cancellation and
returning a valid empty query response. Large image and preview strings are fed
to the JSON escaper in UTF-8 chunks. Older hosts omit `queryCancelProbe` (so
`ctx.is_canceled()` returns `false` and encoding uses the ordinary path), and
existing plugin binaries continue to load without bumping `MinWoxVersion`.

Replacement and recovery Init share a host-lifetime context with a 15 s timeout.
While recovery holds the gate, later edits can supersede the triggering query.
After Init completes, stale queries exit and the latest query can use the
initialized instance. Unloading the plugin cancels recovery immediately.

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
The HTTP case blocks each prefix on a loopback server until cancellation. The
short and executing cases give intermediate prefixes 24 ms and 150 ms of guest
CPU work respectively. The indexed fixture constructs and sorts 50,000 strings
on each Init. The cooperative case uses the same 150 ms prefix workload and
checks for cancellation every 256 iterations. The final edit is fast in all
three CPU cases by default. Add `-wasm-slow-final` to the UI benchmark to run
the full 150 ms on the last edit in both the executing and cooperative cases.
Pass `-wasm-query-grace=0ms`, `5ms`, `15ms` or `35ms` to the host
benchmark to compare grace periods with recovery Init protected in every run.

The UI benchmark uses the same guest through CoreServices, the query scheduler
and result batching. It measures the final edit until the view receives the first
snapshot with that edit's result, before native rendering. In development logs,
join `query_timing stage=wasm_query` to `record_flush_batch` by query ID to
compare gate wait, rebuild count and recovery Init time with the first visible flush.
The indexed debounce control runs the same search with the fixture command's
`DebounceMs` set to 35.

The following UI results use an Apple M3 Max (macOS arm64), 60 four-edit bursts
per cell and the 50,000-entry fixture. Each cell shows first-batch P95 in ms and
the total change in module generation over the 60 bursts. The 0 ms control
also uses the new recovery lifetime. No workload in this table uses debounce.

| Grace | Warm | Blocked HTTP | 24 ms CPU prefix | 150 ms CPU prefix |
| --- | --- | --- | --- | --- |
| 0 ms | 5.3 / 0 | 112.9 / 60 | 113.8 / 60 | 112.9 / 60 |
| 5 ms | 4.4 / 0 | 4.2 / 0 | 135.8 / 60 | 115.0 / 60 |
| 15 ms | 4.8 / 0 | 5.5 / 0 | 12.3 / 0 | 127.1 / 60 |
| 35 ms | 3.9 / 0 | 5.2 / 0 | 12.2 / 0 | 146.3 / 60 |

15 ms was the shortest tested grace that kept the index warm through all short
CPU searches. Extending it to 35 ms saved no additional rebuilds and added
19 ms to P95 for the long CPU search.

### Cooperative CPU queries

With the 15 ms grace and the same indexed fixture on the M3 Max, each cell
below covers 100 four-edit bursts. The first three edits each start a 150 ms
CPU search. The latency is measured from the fourth edit to the first matching
UI snapshot. Rebuilds are the change in the host's module generation across
that run.

| Final edit | No polling, P95 | Rebuilds | Poll every 256 iterations, P95 | Rebuilds |
| --- | ---: | ---: | ---: | ---: |
| Fast | 122.7 ms | 100 | 0.79 ms | 0 |
| 150 ms of CPU work | 282.2 ms | 100 | 151.0 ms | 0 |

In each polling run, the fixture retained all 300 early exits in a counter
stored beside its index. A separate 100-burst run without the generation
measurement gave 132.3 ms and 0.81 ms respectively for the fast final edit.
