# Plugin management, queries and result processing

Manager coordinates the public entry points, query planning and business
processing. Internal owners manage plugin lifetimes, UI callbacks, query timing
and result retention. These responsibilities remain in the plugin package.

System plugin implementations with their own feature state live in dedicated
packages under `system/`, such as `app`, `chat`, `doctor`, and `screenshot`,
with their tests and documentation. `main.go` explicitly imports those packages
for registration.
AI Chat owns conversation lifecycle, project storage, runtime context, and
plugin mentions in [`system/chat`](system/chat/README.md); the manager accesses
it through the shared capability contracts rather than its concrete type.

The [widget guide](widgets.md) covers manifest declarations, template payloads, refresh and actions.

## Cross-plugin result actions

Producers publish optional typed subjects in `QueryResult.Payloads`. External plugins declare execute or form actions in the manifest. In-process consumers and legacy plugins can register at initialization with `RegisterResultAction`. Core matches the declared types and filters in memory for ordinary results, partial updates and MRU restores. Selection queries use the plugin's `querySelection` feature.

An exact match takes precedence over a projection. A local image can supply a file, a file can supply a one-element file list, and a URL can supply text. A matcher with only source plugin IDs receives the source title and an empty custom payload. Custom payloads match by their declared custom type.

Only invoking or submitting a matching action delivers its selected payload and source to the consumer. Re-registering the same ID replaces the descriptor and callback together. Unregistering or unloading invalidates previously displayed callbacks. The Action Panel lists injected actions below native actions, and their ranking history stays on the device.

### Built-in result payloads

| Producer | Payload available to an injected action |
| --- | --- |
| App | A desktop entry publishes its indexed path as `file` or, for a macOS application bundle, `directory`. Virtual Windows applications and system settings entries publish no payload. |
| File Search, Folder, QuickJump | `file` or `directory` for path results |
| Browser, Browser Bookmarks, URL | `url` for web links. Browser tabs exclude non-HTTP(S) pages and URLs containing user information. |
| Calculator, Converter, Color, Emoji | `text` containing the formatted answer, HEX color or emoji character |
| Screenshot | `image` for saved captures |
| Clipboard | The available subjects depend on the record, including text, links, paths, file lists and images. |

Use `"Matcher": {"Types": ["file"], "FileExtensions": ["lnk"]}` to receive a Windows shortcut in `Payload.Path`. Resolve its target in the handler if needed. Add `SourcePluginIds` to restrict the action to specific producers.

## Pasting into the last recorded window

`Paste` accepts the same text and image content as `Copy`. It uses the latest
active window recorded by Wox when processing the call. Showing the launcher
or triggering a plugin hotkey can update this window. The context follows the
standard plugin API convention and is independent of the paste target.

Core verifies focus before sending the shortcut. By default it writes the
clipboard before hiding the launcher. Clipboard History can hide first while
restoring files, text and cached images. When the image provider requires
focus, as on KDE Wayland, the launcher stays visible until publication finishes.
Emoji, Snippets search results and AI Command keep the default ordering.
If focus or shortcut delivery fails after the write, the content remains
available for manual paste.

## Plugin and host lifecycle

`pluginLifecycle` owns the installed instance list, snapshot lock, per-plugin
load locks, offline transition lock, file watchers, reload timers, and host
watchdog/restart state. It has no Manager reference. `manager_lifecycle.go`
preserves the public entry points and keeps UI refreshes in the coordinator.

- `plugin_loader.go` discovers plugins and performs host loading and Init.
- `plugin_lifecycle.go` owns registration, enable/disable, unload and shutdown.
- `process_pool.go` hands off a connected, empty Node.js or Python host to one
  plugin. Each runtime has at most one standby. Hidden idle launchers release it.
- `process_lifecycle.go` owns wake-up, task leases, idle expiry, scheduled runs
  and per-plugin crash recovery. `process_manifest.go` indexes static handlers
  before the first wake. `process_resources.go` samples the native process group
  or job and exposes snapshots and manual controls to the Plugin Processes settings page (`Settings > Plugins > Plugin Processes`), while per-plugin permissions remain in `Installed Plugins`.
- `offline.go` suspends external processes while preserving installed metadata and grants.

### Periodic plugin work

`periodic.go` uses one resettable timer for Scheduled handlers and periodic
homepage and desktop widgets. The watchdog still checks health, resources
and idle expiry. Alarms keep their independent durable scheduler.

- An authorized Scheduled handler keeps its exact clock. For legacy plugins, regular widgets
  whose periods divide or are multiples of that interval join its slots.
  Otherwise, the shortest compatible active widget interval sets the clock. Only delay
  a normal refresh, by at most half its period or 30 seconds per correction,
  whichever is smaller. A successful refresh anchors the next period at the
  corrected slot. Do not move retries, initial loads or explicit requests.
- After alignment, `scheduler` intersects same-owner deadlines. Regular
  homepage refreshes have up to 1 second of dispatch slack when visible
  or 5 seconds in the background. Desktop cards have 2 seconds. A stable
  per-owner offset spreads unrelated work. Recent queries can defer
  flexible work for 250 ms within that same window.
- A clear shows cached homepage cards immediately. During the 250 ms after an
  interactive query, defer automatic open requests and keep periodic work
  subject to background grants. Leaving before the timer fires drops the open.
  A normal open outside this window starts immediately.
- When the last homepage view closes, an automatic batch can finish only if
  every card has a positive refresh interval and background permission. Keep
  its claims until the provider updates the cache or the retry deadline.
  Cancel foreground batches and reject late replies even if the view reopens.
  Revoking a grant or changing provider inputs invalidates both kinds of work.
- Only one periodic batch per plugin can run. Admit up to two owners when
  hidden and one while visible. Busy slots can delay dispatch. Replan on
  completion, visibility, permission and layout changes, and system wake.
- With [unifiedRefresh](widgets.md#unified-refresh), each accepted snapshot restarts
  its fallback interval. An approved Scheduled tick also claims eligible regular
  cards with the same interval, so the time spent fetching data cannot push them
  into a separate call. Earlier fallbacks still run on time. Other intervals,
  retry backoff and manual requests keep their own deadlines. Never replay
  legacy handlers on error.
- For legacy plugins, recheck grants before dispatch. Run Scheduled first, then request due
  snapshots separately per surface under a shared activity pin. Hiding the
  launcher cannot cancel the desktop request. Each surface retains its own
  timeout, revision and refresh reason. Manual and resize events bypass the
  periodic queue. Initial loads and retries have no alignment delay.
- Advance from planned slots and skip missed periods. Keep snapshot timestamps
  factual and in-memory scheduling state separate from saved widget layouts.

### WASM upgrades and alarms

Core loads persisted alarms before starting asynchronous discovery. Registering
or resuming an owner wakes the scheduler. Only explicit uninstall clears all
of its alarms. Failed startup or a failed database update defers the same
deadline for one minute. A successful dispatch consumes the one-shot or advances
the repeat **before** calling the handler, allowing the handler to reuse the name.
Handler errors do not automatically replay an event. This also means a crash
after consumption can lose that delivery. Queued and running alarms pin their
host until the callbacks return.

When replacing an enabled on-demand WASM plugin, Core starts it once within the
upgrade transaction. Compilation, ABI validation or Init failure restores the
old package. The rollback covers plugin files, so plugins should keep Init
idempotent and avoid irreversible writes. After validation Core retires the
instance if idle. Fresh installs retain lazy startup and disabled plugins stay
disabled.

### External plugin declarations

Use the same JSON in a package manifest or the opening comment block of a
single-file plugin. Handler names identify public methods on the exported plugin
object. A scheduled method receives the SDK context. A tool also receives the
usual handler option. A result action receives its action or form context.

```json
{
  "Lifecycle": { "Mode": "scheduled", "Reason": "Refresh saved feeds", "IntervalSeconds": 900, "Handler": "refresh" },
  "PluginTools": [
    { "Name": "list_feeds", "Description": "List saved feeds", "InputSchema": { "type": "object", "properties": {} }, "OutputSchema": { "type": "object" }, "Handler": "listFeeds" }
  ],
  "ResultActions": [
    { "Id": "save_text", "Name": "Save text", "Matcher": { "Types": ["text"] }, "Handler": "saveText" }
  ]
}
```

The default mode is `on_demand`. Core retires an idle process after five minutes.
In `continue` mode the latest hidden non-MRU query retains its result providers; MRU
start-page and snapshot-restored rows never pin plugin processes, and if a process exits
before a snapshot action runs, Core wakes it and re-restores the action transparently.
A stopped interpreter invalidates its ordinary callbacks. Only restorable results
(`QueryResult.Restore != nil`) and result bindings retain offline snapshots (presentation
plus serialized `Actions` metadata) that rebuild without waking the plugin.
Scheduled execution requires user approval, a minimum interval of 1 second
and completion within 60 seconds. Store refresh results in the plugin cache
or local settings so the next process can read them. Persistent services declare
`background` and a user-facing reason. Check `BackgroundAllowed` (Python
`background_allowed`) in the initialization parameters before starting a listener. Wildcard triggers
require background permission. Core renders saved offline snapshots (title, subtitle,
icon, display tails, and plugin actions) on Homepage and Result Aliases with zero process
wakeups or pinning; when `Restore.Dynamic` is true, Core wakes each due plugin once on
open to refresh live rows and retires idle `on_demand` processes immediately, surfacing
an `Expired` badge only on refresh failure, timeout, offline state, or stopped/suspended plugin.

Plugin minimum Wox versions are validated on install and load. Development
builds allow a future minimum version, while release builds enforce it.

`plugin_presentation.go` owns Glance/Toolbar callback stores and active query-session
routing, using instance lookup and a live UI getter rather than a Manager pointer
or a duplicate UI reference.
Manager wires its release callback into the lifecycle owner. Unload, disable,
offline suspension, failed Init, successful host replacement and shutdown discard
the affected plugin's cached UI actions and clear its visible Toolbar message.
Other plugins and query-session routing are preserved. Existing Glance refresh,
Toolbar replacement and session-leave cleanup remain in this owner; result-query
callbacks remain in the result store.

Toolbar messages are session-owned and expire 10 seconds after being shown or
updated by default. `IsPersist` keeps a message until it is explicitly cleared;
each plugin has one current message per window, and any new ID replaces the old
message. Clear only affects the matching current ID. Indeterminate progress takes
precedence over a percentage; percentages are clamped to 0–100. Leaving the plugin
context clears either kind. A trigger or single-plugin scoped query owns a
context directly; global and other multi-plugin queries use the selected result's
owner, including `*`-only plugins. A change of owner keeps the old toolbar message
for at most 1.2 seconds while selection settles. Returning to the same plugin keeps
its message; otherwise the old message is cleared and the new owner's latest queued
message is shown at the deadline. Enter and leave callbacks still follow the actual
selection immediately. In global text searches, plugin messages require an action
on that plugin's result before they can appear; selecting a result alone stays quiet.
Messages are scoped to the window and plugin rather than the
query that started an operation; object-specific status should identify that object.

`PushAttention` stores a persistent item. After a service confirms an external read,
call `MarkAttentionRead(ctx, MarkAttentionReadOption{Key: key})` with the original key.
Core derives the owner from the caller, retains history and refreshes the badge
without executing the item action. Missing and already read items succeed.
Blank keys and write failures return `Success: false`. The SDK wire fields are
`key` and `success`.

`ShowToastMsg` displays one independent transient overlay. Its optional action
is invalidated on dismissal, replacement, or plugin unload and runs outside the
UI thread. Existing Node.js and Python plugins keep the legacy `Notify` wire
method through their runtime hosts; it is not part of the Go plugin API.

Lifecycle, watchdog and presentation tests use fake hosts and UI capabilities;
no real plugin process or native window is needed for these regressions.

## Query hints

Use `DefaultQueryHint` in plugin metadata for guidance shared across explicit
triggers, including names configured by the user. Use `TriggerQueryHints` for
per-trigger exceptions. See [trigger defaults and highlighting](../ui/launcher/QUERY_HINT.md#trigger-defaults).

## Query scheduling

`query_scheduler.go` owns session/plugin debounce timers, per-query executions,
fallback/final completion counters, result delivery latency and first-flush
deadline calculation. Manager selects eligible plugins and supplies three
callbacks: execute a plugin query, observe its response for history, and restore
result aliases. Neither execution nor scheduler holds a Manager reference.
Alias matching, restoration and polishing stay in `result_binding.go`; their
goroutine, delivery and completion are owned by the scheduler.

All jobs are counted before any starts. Debounced jobs count toward `Done` but
do not block fallback; stopping a replaced timer completes its old job. Timer
keys include session and plugin IDs so separate windows do not cancel each other.
Replacing a delayed query with an immediate query also stops its pending timer.
Shared maps must use `util.HashMap` rather than a feature-local mutex plus map.
Timer replacement and conditional removal use `HashMap.Compute` to keep each
compound operation atomic; separate thread-safe map calls do not provide that
guarantee. Extend the shared utility when an atomic operation is missing.
Finished timers are removed. Ordinary plugin responses are delivered
before completion even when their context was canceled; alias restoration keeps
its cancellation checks and cancellable send. The public `QueryExecution`
channels, buffering, completion ordering and 12-20 ms first-flush policy are
unchanged. This extraction adds no cancellation on window hide, session teardown
or Manager stop, and does not change panic recovery.

Input queries resolve debounce from the most specific declaration:
`Commands[].DebounceMs`, then runtime `RegisterTriggerKeywordOption.DebounceMs`,
then `TriggerDebounceMs[keyword]`, then plugin-wide `Features.debounce.IntervalMs`.
Omission inherits the next level; zero runs immediately; positive milliseconds
wait for idle input. Trigger and command overrides do not require the plugin-wide
feature. Selection queries and unscoped global input retain the plugin default.
Scoped input uses the resolved command and primary trigger. A command override
starts only after the query parser recognizes the command, not while typing its prefix.

For example, these fields can be included in `plugin.json` or inline metadata:

```json
{
  "TriggerKeywords": ["web", "local"],
  "Features": [{"Name": "debounce", "Params": {"IntervalMs": 200}}],
  "TriggerDebounceMs": {"web": 500, "local": 0},
  "Commands": [
    {"Command": "remote", "Description": "Search online", "DebounceMs": 800},
    {"Command": "now", "Description": "Run immediately", "DebounceMs": 0},
    {"Command": "default", "Description": "Use the trigger default"}
  ]
}
```

`web words` waits 500 ms; `local words` runs immediately; `web remote words`
waits 800 ms; `web now words` runs immediately. Trigger keys are exact concrete
keywords, not `*`; changing a keyword requires updating its map entry.

Python and Node SDKs expose optional command debounce on `MetadataCommand`
(`debounce_ms` in Python), including `RegisterQueryCommands`. Existing duplicate
command precedence is unchanged: metadata commands win over runtime commands.
Runtime trigger omission or unregistration restores the static trigger policy.
Negative scoped values reject metadata loading or registration; rejected command
registration retains the previous command list and logs the error. Runtime commands
and their debounce values are copied before publication and read under a shared lock.

`API.GetTriggerKeywords(ctx, GetTriggerKeywordsOption{})` returns a copied list in
`GetTriggerKeywordsResult.TriggerKeywords`. It contains the calling plugin's
effective triggers in configured order: user overrides replace metadata defaults,
and runtime registrations follow. The global trigger `*` is included. To continue
a global search inside the plugin, choose the first non-empty trigger other than
`*` and build `trigger + " " + command + " " + search`, omitting an empty command.
When there is no concrete trigger, omit that navigation action.

The existing alias-job deadline test lives in `query_scheduler_test.go`.
Query planning, fallback, result binding and UI smoke coverage continue to
exercise the Manager entry point.

## Result processing

An empty response still resolves the layout, query context and empty state.
Only batches with rows prepare default actions. Each `Manager.Query` execution
shares one lazy homepage membership snapshot across its initial plugin batches.
The first eligible result loads it using the search context so a single plugin
timing out cannot cancel the read for its peers. Keep this snapshot out of the
result cache. Later action updates need current membership after a user adds
or removes a homepage item.

Result presentation is organized within the same package:

- `result_polish.go` owns initial result processing, ranking, remote preview
  wrapping, cache publication and the existing per-stage timing diagnostics.
- `result_update.go` owns incremental patches and exporting cached results through
  `GetUpdatableResult`, including restoring system actions and callback merging.
- `result_normalize.go` contains rules used by both paths: action identity/type
  defaults, action icon and tail-icon conversion, default action selection,
  platform hotkeys, action/form translation, tail translation and query-pin tails.
  It also owns action proxies and drag-payload normalization.
- `query_result_store.go` owns result storage, scoped and legacy lookups, retention
  and cached diagnostic fields. The per-session limit remains 32 queries.
- `query_result_icons.go` owns lazy-token registration, expiry and hydration,
  including the existing plugin-image lock through publication.
- `query_result_access.go` keeps the public Manager methods and plugin lifecycle
  callbacks separate from store operations. `result_icon.go` chooses image sizing
  and delegates deferred ownership to the store.

Explicit session/query lookups never fall back to another query's result. Calls
without that scope retain the legacy lookup behavior. Starting a query preserves
other retained result sets so responses can finish out of order; storing a result
does not recreate an evicted set. Hiding keeps the newest set and its tokens.
Destroying a session invokes the existing plugin-leave flow before releasing the
results and tokens. Silent-query and temporary result-hotkey sessions also release
both together after the action finishes or the query exits.

External host callbacks share this retention lifetime. Query and MRU execution
contexts carry a small cleanup registry without retaining the result set itself.
Hosts register cleanup after their RPC finishes (including cancellation), so
eviction during an in-flight request triggers cleanup on completion. Pruning,
hide trimming and session destruction release the corresponding host query
callbacks. Registration and release are synchronized; transport cleanup runs
outside store locks and does not block the UI.

The store intentionally retains the existing shared result pointers, map locks
and alias-precedence lock. This extraction does not introduce immutable snapshots,
new scheduling/cancellation rules, or synchronization around incremental fields.
Sorting and UI snapshot construction remain presentation responsibilities.

The two entry points deliberately keep separate orchestration. An omitted patch
field retains its cached value; supplied empty strings or collections still pass
through the existing update rules. In particular, replacing actions regenerates
system actions, and replacing tails regenerates system decorations. MRU updates
reuse their restore-owned system callbacks. Host updates recover callbacks by
action ID, unchanged result icons remain no-ops, and WebView script updates do not
replace the cached HTML preview.

Initial polish retains batch icon caches and per-result lazy-icon ownership.
Incremental polish uses the same action image converter for both `Icon` and
`TailIcon`, including plugin-relative paths. Normalization does not add deadlines,
change published plugin API types, rerank incremental results, or write settings.

Existing cache lifecycle and scope tests live in `query_result_store_test.go`;
lazy-image tests also remain in `image_cache_test.go` and `manager_test.go`.
Other result coverage lives in `query_polish_test.go`, `manager_test.go`,
`result_binding_test.go`, `query_fallback_test.go` and `webview_update_test.go`.
Run `go test ./plugin` from `wox.core`, then the repository's core, Go UI unit and
native smoke suites for end-to-end validation.
