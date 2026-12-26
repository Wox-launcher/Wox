# Plugin Process Isolation, Lifecycle, and Resource Governance

This document defines the target architecture for Node.js and Python plugin isolation, lifecycle modes, permission contracts, static manifest declarations, default on-demand behavior, and resource observability in Wox.

## Goals and Scope

- Replace shared Node.js and Python host processes with **strict one-plugin-per-process isolation** across all Node.js and Python plugins, including single-file plugins.
- Keep resting memory near zero by making **`on_demand` (lazy start + idle exit)** the default lifecycle rather than keeping all installed plugins resident.
- Provide explicit, permission-gated lifecycle modes (`keep_alive`, `scheduled`, `background`) so legitimate long-running or periodic plugins continue to work without forcing every plugin into permanent residency.
- Attribute CPU, physical memory, and non-detached child processes to individual plugins across macOS, Windows, and Linux, surfacing actionable warnings and manual controls instead of opaque host-level totals.
- **Scope exclusions**:
  - Built-in Go system plugins run inside `wox.core` and are outside the per-plugin external process model.
  - Go system plugins and WASM plugins can provide `Glance` items. Node.js and Python hosts do not implement this callback.

## Process Model and Cold-Start Mitigation

### One Plugin Per Process

- Core manages one `IPCHost` instance per active plugin process instead of one shared host per runtime (`Nodejs` / `Python`).
- Each host process loads at most one plugin, authenticating with `WOX_HOST_SECRET` on a Core-owned Unix socket or Windows named pipe.
- When a plugin process exits, the OS reclaims its entire V8/Python heap, C/C++ malloc arenas, fragmentation, and native extension memory immediately.

### Warm Standby Pool

- Core pre-warms one empty host each for Node.js and Python runtimes with enabled plugins. The device preference in Plugin Processes is on by default. Turning it off reclaims the empty hosts and starts plugin hosts on demand.
- A standby host is already spawned and connected over private IPC with no plugin loaded. When a sleeping plugin is triggered, Core dispatches `loadPlugin` + `init` into a standby host, converts that process into the plugin's dedicated host, and replenishes the pool asynchronously if needed.
- When the launcher remains hidden across an idle window, Core reclaims standby hosts so an idle launcher keeps zero unused runtime processes alive.

### Default Idle Exit (`on_demand`)

- `on_demand` plugins start lazily on their first trigger and automatically unload after **5 minutes** of inactivity.
- The idle timer is paused while any of the following is active for that plugin:
  - In-flight `query`, `action`, `formAction`, `pluginTool`, or `resultAction` execution
  - In `continue` launch mode, live results in the latest retained query of a hidden launcher session, except a primary launcher's selection query, which the main hotkey resets
  - Visible ordinary query results (excluding start-page MRU / snapshot-restored rows) or active `WoxView` plugin/result preview
  - Open custom `PluginWindow`
  - Active `AIChatStream`
  - Active `keep_alive` lease
- On idle expiry, Core sends `onUnload`, waits within a bounded grace period, and terminates the plugin process.

### Child-Process Cleanup Boundary

- Plugin processes frequently spawn helper tools (such as `mpv` for audio playback or `yt-dlp` for downloads) as well as external desktop apps (such as Finder or VS Code).
- Stopping or unloading a plugin must terminate non-detached helper children together with the plugin process while preserving `detached` external desktop applications:
  - **Unix (macOS / Linux)**: Run each plugin host in its own process group (`Setpgid`); helper children remain in that group and are terminated with the group on unload/stop, while `detached` launches start a new session/group (`Setsid` / `Setpgid`).
  - **Windows**: Assign each plugin host to a Job Object configured with `JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE` and `JOB_OBJECT_LIMIT_BREAKAWAY_OK` so non-detached children terminate when the job closes while explicitly detached desktop launches can break away.

## Lifecycle Modes and Permission Model

| Mode | Default / Trigger | Permission Required | Lifetime and Constraints |
| --- | --- | --- | --- |
| `on_demand` | Default for all plugins | None | Starts on demand; exits after 5 minutes idle. |
| `keep_alive` | Acquired dynamically during user-initiated tasks | None upfront | Extends lifetime only while an active lease is held; caller must pass a human-readable `Reason` shown in UI with a manual Stop control. Releasing all leases resumes the 5-minute idle countdown. |
| `scheduled` | Declared in manifest (`plugin.json` / single-file header) | User approval at install (and toggleable in Settings) | Core wakes the plugin on schedule, invokes its scheduled handler, and terminates/unloads it once complete. Enforces minimum interval `>= 1s` and per-run timeout `60s` (force-killed on hang). |
| `background` | Declared in manifest or requested by `*` / live MRU | User approval at install (and toggleable in Settings) | Starts with Wox and stays resident until disabled, stopped by user, or suspended after repeated crash loops. |

For [unified refresh](widgets.md#unified-refresh), the approved schedule is passed to the same call as due cards. Widget permissions remain independent. A widget refresh alone never authorizes the scheduled task.

### `keep_alive` SDK Contract

Following Wox's `context + named option struct + named result struct` public plugin API convention:

- `AcquireKeepAlive(ctx context.Context, option AcquireKeepAliveOption) AcquireKeepAliveResult`
  - `AcquireKeepAliveOption` requires `Reason string` (and optional `LeaseID string` / `Key string` for idempotent replacement).
  - `AcquireKeepAliveResult` returns `Success bool`, `LeaseID string`, and `ErrMsg string`.
- `ReleaseKeepAlive(ctx context.Context, option ReleaseKeepAliveOption) ReleaseKeepAliveResult`
  - Releases the lease by `LeaseID`; Core also exposes a manual Stop action in the UI that revokes all leases and unloads the plugin.

### Activities Gated by `background` Permission

Three capabilities require explicit `background` permission from the user:

1. **Persistent background services**: Listeners, multicast/LAN servers (e.g., LocalSend), or continuous background workers declared with `background` and a human-readable `Reason`.
2. **Wildcard global trigger (`TriggerKeywords: ["*"]`)**: Because `*` invokes the plugin on every ordinary launcher query, plugins declaring `*` (or users adding `*` to a plugin's triggers) must prompt for `background` permission. If the user denies `background`, `*` is disabled and only named trigger keywords remain active.
3. **On-open async refresh for `Restore.Dynamic` results (zero background polling when hidden)**: Opening Homepage or matching Result Aliases never blocks on external plugins and never pins their processes. All external plugins render their durable offline snapshot (title, subtitle, icon, display tails, and serialized action metadata) immediately without waking any process, and wake on demand only when a deferred snapshot action is executed. When a snapshot has `Restore.Dynamic == true`, Core wakes each affected plugin once on open (subject to a short cooldown), calls `RestoreQueryResult` (`restore_query_result` / `restoreQueryResult`), updates the saved snapshot and visible row in place, and retires idle `on_demand` processes immediately. When Wox is hidden, zero background refreshes run. An `Expired` badge with an explanatory tooltip appears only if live restore times out, the refresh fails, Wox is offline, or the plugin is stopped/suspended.

### Dynamic Settings (`OnGetDynamicSetting`)

- `OnGetDynamicSetting` does **not** require `background` permission.
- When the user opens `Settings > Plugins` and selects a sleeping plugin whose settings form includes dynamic fields, Core wakes only that single plugin (via the standby pool when available) to resolve the dynamic setting definition; once settings close, normal 5-minute idle exit applies.

## Static Manifest Declarations (Phase 1)

To ensure sleeping plugins remain discoverable and routable with zero process wake-ups, **Phase 1 moves `PluginTools` and `ResultActions` into static manifest declarations** (`plugin.json` and single-file plugin headers), alongside existing static declarations (`TriggerKeywords`, `Commands`, `DeepLink`, `Hotkeys`, `SettingDefinitions`):

- **AI Plugin Tools (`PluginTools`)** and **Cross-Plugin Result Actions (`ResultActions`)**: Declared statically with a handler identifier (`Handler`). Core indexes and renders tool and action declarations without waking sleeping plugins. **Result Restoration (`QueryResult.Restore`)** needs zero `plugin.json` declaration: every restorable result carries its own `Restore` metadata, Core caches offline snapshots (`ActionsJSON` + `TailsJSON` + `Restore.Data`), and routes deferred execution or `Dynamic` on-open refreshes to `RestoreQueryResult` / `restore_query_result` / `restoreQueryResult`.
- Because static declaration lands together with one-plugin-per-process in Phase 1, there is no fragile interim `init()`-snapshot guessing layer for tools or cross-plugin actions.

## Official Plugin Updates and Default Behavior

### First-Party and Maintained Plugins (`qianlifeng` / `wox-launcher`)

- Update maintained plugins to declare their lifecycle mode (`on_demand`, `scheduled`, or `background` with `Reason`), adopt `AcquireKeepAlive` / `ReleaseKeepAlive` where task-scoped residency is needed (e.g., Radio playback, Timer countdown, Awake, Video Downloader), migrate periodic polling plugins (e.g., Stock, RSS Reader, Crypto Portfolio, AI Quota) to `scheduled`, and declare `PluginTools` / `ResultActions` statically.
- Older Wox builds ignore unknown `plugin.json` fields, so manifest additions can be shipped cleanly ahead of Core enforcement.

### Third-Party Plugins Without Lifecycle Metadata

- Plugins that do not declare `Lifecycle` simply default to **`on_demand`**: they start when needed and exit once idle (60 seconds by default, configurable on the Plugin Processes page).
- On the first launch after upgrading, an ordered migration automatically grants `Background: true` (without showing a blocking startup popup) to installed Node.js/Python plugins without `Lifecycle` that use a `*` trigger (in their manifest or user-configured `TriggerKeywords`), appear in the user's active top-10 MRU list, or belong to the audited store list of background/long-running plugins. All other undeclared plugins start in `on_demand` mode.
- Users can change `Background running` and, for plugins declaring a schedule, `Allow scheduled runs` from the `Process` section of `Settings > Plugins > Installed Plugins`. Cloud Sync carries each switch independently across devices for plugins included in sync.

## Resource Observability, Watchdog, and UI Integration

### Cross-Platform Process-Tree Attribution

- Implement `listDescendantProcesses` on macOS (alongside Windows and Linux) so Core attributes the exact physical footprint and CPU usage of **each plugin host process plus all non-detached child processes** in its subtree.
- Track per-plugin metrics in Core: runtime state (`sleeping`, `standby` / `starting`, `running`, `keep_alive`, `scheduled`, `background`, `warning`, `suspended`), current and peak memory, sustained CPU, active `KeepAlive` reason, child process list, and idle countdown.

### Watchdog and Warn-Only Resource Governance

- **Per-plugin crash handling**:
  - `background` plugins use per-plugin backoff/cooldown restarts on unexpected exit; repeated rapid crashes pause the plugin and notify the user without affecting any other plugin.
  - `on_demand` plugins are never restarted automatically in the background after a crash; the next explicit user trigger starts a fresh process cleanly.
- **Warn-only resource thresholds**:
  - Built-in default thresholds (initial defaults: **> 250 MB** combined memory including non-detached children, or **> 50% CPU** sustained for **30 seconds**) trigger warnings only—**never auto-kill**—so legitimate heavy user operations (downloads, media transcoding, image compression) are not aborted unexpectedly.

### Three Coordinated UI Surfaces

1. **`Settings > Plugins` & `Settings > Plugins > Plugin Processes`**:
   - `Installed Plugins` stays focused on plugin metadata, settings, and simplified per-plugin lifecycle permissions (`background` / `scheduled`) rendered in their own `Process` section, separate from the plugin's own settings).
   - `Plugin Processes` (under `PLUGINS` below `Runtime Settings`) hosts the live task manager (filterable by running/all, sortable by memory/CPU/name) showing PID, child processes, memory/peak/CPU usage, active `KeepAlive` reason, and manual **Stop**, **Restart**, and **Switch to on-demand** actions.
2. **`doctor memory`**:
   - Replaces opaque per-runtime host rows with per-plugin process attribution (host + child processes) and standby pool totals.
3. **Toast / Toolbar Proactive Alerts**:
   - When a plugin exceeds the default memory/CPU threshold or hits a crash loop, Wox surfaces a notification with one-click actions to **Stop**, **Restart**, or **Switch to On-Demand**.

## Implementation Breakdown

1. **Core Process & Host Refactor (`wox.core/plugin`, `wox.core/plugin/host`)**:
   - Decouple `IPCHost` from per-runtime singletons into per-plugin instances plus one optional standby host per runtime.
   - Add Unix process-group (`Setpgid`) and Windows Job Object isolation for non-detached child cleanup.
   - Implement idle-exit timer, `AcquireKeepAlive` / `ReleaseKeepAlive`, `scheduled` runner with 60s timeout, and per-plugin watchdog.
2. **Manifest, SDKs & Hosts (`wox.core/plugin/metadata.go`, `wox.plugin.*`, `wox.plugin.host.*`)**:
   - Add lifecycle/permission schema (`Background`, `Scheduled`, static `PluginTools`, static `ResultActions`) to `plugin.json` and single-file metadata parsers.
   - Expose `AcquireKeepAlive` / `ReleaseKeepAlive`, scheduled callback entrypoint, and static tool/result-action dispatch in Node.js and Python SDKs and hosts.
   - Gate `*` triggers behind `background` permission; serve offline snapshots for external restorable results without pinning or background polling.
3. **Resource Attribution & Watchdog (`wox.core/util/processmemory`, `wox.core/plugin/system/doctor/doctor_memory.go`)**:
   - Implement macOS `listDescendantProcesses` and per-plugin CPU/memory sampler.
   - Add warn-only threshold monitor and update `doctor memory` to report per-plugin + child-process footprints.
4. **UI & Migration (`wox.core/ui`, `wox.core/migration`)**:
   - Build install-time / `*`-enablement permission prompts.
   - Update `Settings > Plugins` list badges, detail resource/permission controls, and Toast/Toolbar alert actions.
5. **Maintained Plugin Migration**:
   - Update official and `qianlifeng` / `wox-launcher` Node.js and Python plugins to declare static manifests and appropriate lifecycle modes.
