# Data and Privacy

This document summarizes the local logs, diagnostic exports, and telemetry data Wox generates, how they are retained, and how to clear them.

## AI model metadata

For supported cloud providers using their official endpoints, Wox downloads public provider files from `https://models.dev/experimental/v2.0/providers/{provider-id}.json`. The site can see the provider ID, IP address and standard HTTP headers including the catalog ETag. Wox sends no account credentials, selected model IDs, configured aliases, prompts or attachments to Models.dev. Requests to your configured AI provider are separate.

The application ships without a bundled model directory. Wox caches the parsed metadata and refresh time under `cache/models.dev/v2-protocols` in its local cache. It checks for changes after 24 hours and retains the last valid response on failure. Offline mode skips network refreshes. Removing these files while Wox is closed clears the cache.

## AI connection tests

When you enter an OpenAI test model and click **Test connection**, Wox sends the model ID and a short fixed prompt to the configured host. Auto checks both API formats. A pinned format checks only that endpoint. No conversation or attachments are included. The preferred format is cached in memory for up to 24 hours, keyed by a fingerprint of the connection and the model ID. Wox uses `store: false` for Responses and holds the provider’s encrypted reasoning items only for the active tool loop.

## 1. Local Log Files

Logs are stored locally under `~/.wox/log/` (`%USERPROFILE%\.wox\log\` on Windows) with restricted file permissions where supported. Nothing in `~/.wox/log/` leaves your device automatically.

| File | Purpose | Retention & Bounds |
| --- | --- | --- |
| `wox.log` (and `wox.YYYYMMDD.log`) | Wox core, UI, and system plugin logs | Rotated daily; expired logs older than 5 days are removed automatically |
| `crash.log` | Go runtime panic / fatal crash output | Truncated when older than 5 days or cleared via **Clear Logs** |
| `supervisor.log` | Background supervisor lifecycle and Windows WER helper stages | Capped at 5 MiB on supervisor startup; truncated when older than 5 days or cleared via **Clear Logs** |
| `update.log` | Auto-updater script progress | Removed after 5 days or cleared via **Clear Logs** |
| `log/hosts/node.log`, `log/hosts/python.log` | Node.js and Python plugin host runtime logs | Size-rotated (5 MiB, up to 2 archives); default `INFO` level; cleared via **Clear Logs** and expired after 5 days |
| `diagnostics/breadcrumbs.jsonl` | Supervisor startup/exit/export lifecycle events | Bounded locally (trimmed above 256 KiB); cleared via **Clear Logs** |

### Log Levels (`INFO` vs `DEBUG` vs Debug Mode)

- **`INFO` (default)**: Logs operational counts, timings, path classifications (`empty`, `network`, `absolute`, `relative`), and error categories. Default logs do **not** record search queries, installed application lists, user file paths, clipboard contents, or third-party plugin log/stdout/stderr text. Platform diagnostics at `INFO` record only OS family/major version, coarse Windows build number, display adapter count, and software-rendering state.
- **`DEBUG` (Settings → Data → Log Level)**: **Persists across restarts** until switched back to `INFO`. Records third-party plugin `API.Log()` messages, plugin host/child process stdout and stderr, detailed Windows build/display driver metadata, and finer internal troubleshooting events.
- **Debug Mode (`feedback` → Enable debug mode and restart)**: Session-only diagnostic mode (cleared after a normal quit and relaunch). Temporarily enables `DEBUG` logging and, on Windows, enables full-memory crash and hang dumps for local diagnosis.

## 2. Diagnostic Exports

### Public Feedback Package (`wox-feedback-*.zip` via `feedback`)

Generated in `~/.wox/diagnostics/exports/shareable/` (up to 5 most recent kept) when you choose **Submit a GitHub bug** or an event under `feedback crash`. It contains a single file, `summary.json`, built strictly from an allowlist:

- **Top-level fields**: `schemaVersion`, `reporterVersion`, `reporterOS`, `reporterArch`, `reporterWindowsBuild` (major build number only, without patch UBR).
- **Normal session (`session`)**:
  - `debugMode`: whether session Debug Mode was active
  - `hosts`: runtime host status codes and startup failure stages (no paths or stderr)
  - `renderMode`, `presentedFrames`: UI rendering mode and frame count
  - `bookmarkIndex`: per-source bookmark file counts, pre-dedup entry counts, and boolean error categories (when bookmark indexing has run)
  - `pluginQueries`: query counts, slow/timeout/panic counts, and P50/P95 latencies (`systemPluginId` is included only for built-in Wox plugins; third-party plugins are anonymous)
- **Crash summary (`crash`)**: `version` (validated release string), `detectedAt`, `exitCode`, `signal` (recognized POSIX signal only), `durationMs`, `debugMode`, and an allowlisted `trace` when available (`source`, `kind`, `fingerprint` [8-character hash for grouping identical crashes], strictly allowlisted runtime/stdlib/signal `reason` or `reasonRedacted: true`, `signal`, `goVersion`, `osVersion`, and up to 8 goroutines / 32 stack frames with function names, repository/module/stdlib-relative source files or basenames, line numbers, hex offsets, and module basenames—including best-effort Windows minidump module/offset stacks). Arbitrary panic messages, local user directory paths, function argument values, macOS `asi` strings, and memory contents are excluded. The GitHub crash issue URL also prefills the crash fingerprint and a short sanitized stack summary in `description`.

Raw logs, memory dumps, breadcrumbs, file paths, and third-party plugin identities are **excluded** from `wox-feedback-*.zip`. Attaching it to a GitHub issue is optional.

### Private Crash Package (`wox-crash-*.zip` under `~/.wox/diagnostics/crashes/reports/`)

Generated locally by the supervisor when an abnormal exit or UI hang is detected (up to 5 newest packages and dumps retained). Contains:

- Active session logs (`wox.log`, `crash.log`, `supervisor.log`, `ui.log` if present; rotated historical daily logs are excluded)
- `diagnostics/state.json`, `diagnostics/breadcrumbs.jsonl`, `diagnostics/metadata.json` (version, OS/arch, build info, state)
- Platform crash artifacts: macOS `DiagnosticReports` (`wox*.ips` / `wox*.crash`) or Windows minidumps (`.dmp`)

> **Warning**: Private crash packages may contain process memory (especially in Debug Mode) and local diagnostic details. Keep them on your device and **do not** attach them to public GitHub issues.

### `doctor export` (Markdown / JSON)

Generated in `~/.wox/diagnostics/` (up to 5 newest kept) or copied to your clipboard. It excludes search queries, file contents, and raw error strings, but **does include**:

- Wox version, OS/arch, Linux desktop/display protocol, Doctor check pass/fail/ignored flags
- UI performance metrics and connected display layout (logical/pixel bounds, scale, primary flag)
- Runtime host status codes, process memory, and GPU memory totals
- Per-plugin query latency/count rankings **including plugin IDs and English names** (including third-party plugins)
- Database check/recovery status, latest backup timestamp/size, Cloud Sync pending/conflict counts, and unsupported-OS plugin IDs from sync history

### `doctor memory profile`

Writes a Go heap profile locally for memory debugging. Keep it local unless specifically requested in a private troubleshooting channel.

## 3. Anonymous Usage Statistics & Privacy Settings

- **Anonymous Usage Statistics (`Settings → Privacy`)**: Enabled by default (opt-out) and paused automatically when **Offline mode** is enabled. Sends an HTTPS POST containing 5 fields: `schema_version`, `install_hash` (SHA-256 of the local installation ID), `os_family`, `wox_version`, and `sent_at`. No search text, personal data, or installed plugin/app lists are included in the payload. As with any HTTPS request, the network connection exposes your source IP address to the Cloudflare Workers endpoint at the transport layer; IP addresses are not included in the payload or stored by Wox.
- **Clear local data on exit (`Settings → Privacy`)**: Deletes `~/.wox` on exit (and re-checks at startup) except `~/.wox/privacy.json`, which preserves non-sensitive settings (such as language, hotkeys, UI density, offline mode, and usage-stats preference) as well as the local `DeviceID` and `TelemetryState` (`InstallID`, last-sent timestamp/version) used for preferences and telemetry deduplication.

## 4. Clearing Logs & Diagnostic Data for Privacy

- Run `feedback` → **Clear logs**, or open **Settings → Data → Clear Logs**. This rotates/clears `wox.log`, historical `wox.*.log` files, `crash.log`, `update.log`, `supervisor.log`, `log/hosts/*.log`, and `diagnostics/breadcrumbs.jsonl`.
- If you previously switched **Settings → Data → Log Level** to `DEBUG`, switch it back to `INFO` after troubleshooting.
- To remove local crash archives, minidumps, or previously exported ZIP/JSON reports, delete `~/.wox/diagnostics/crashes/` and `~/.wox/diagnostics/exports/`.
