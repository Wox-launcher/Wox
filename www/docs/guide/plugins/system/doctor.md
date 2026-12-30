# Wox Doctor Plugin

Doctor checks common setup problems: permissions, runtimes, update state, and platform-specific requirements.

![The Doctor plugin](/images/guide/plugin_doctor.jpg)

## Quick Start

```text
doctor
```

Follow the listed items. On Linux Wayland, Doctor also reports `input` and `uinput` permissions needed for double-modifier and CapsLock hotkeys. See the [Wayland FAQ](../../faq.md#wayland-double-modifier-hotkeys).

## Performance diagnostics

If opening Wox or searching feels slow, repeat the slow operation a few times and run `doctor perf`. Check launcher wake time, rendering phases, plugin host status, and each plugin’s query times and timeout count. Compare the median (P50) with the 95th percentile (P95) and maximum to see whether only a few queries are slow.

## Idle Monitor

Type `doctor idle` and press Enter. Switch to the view you want to measure or hide Wox. After two seconds without launcher input, Wox measures five seconds of activity. Input or a focus change restarts the wait. The monitor gives up after one minute.

Return to `doctor idle` to read the latest successful sample or copy it as Markdown. The report stays in memory and excludes search text and result contents.

- CPU is a percentage of one core for the Wox process. Memory shows the start, end and highest observed value at 250 ms intervals. Go allocation rate includes memory that can be collected during the sample.
- The launcher and its decoration window have separate totals. Compare redraw requests, frames with layout work and renderer submissions. The requested area can differ from the area the renderer updates.
- Each source lists a request count and code location. Only frames preceded by one request contribute to a source's average area. Averages include any surface repairs. Combined requests contribute to the window total.

## Memory diagnostics

Use `doctor memory` to see how much memory Wox and its helper processes use. Open a result to drill down, or type a command directly.

- `doctor memory go` shows retained Go memory by category.
- `doctor memory native` shows native allocations by component.
- `doctor memory processes` lists plugin hosts and helper processes.
- `doctor memory profile` opens the action to save a Go heap profile locally (keep heap profiles local unless requested privately for memory debugging).

You can select **Wox Memory** as your primary Glance to see the current memory footprint.

## Diagnostic Export

Use `doctor export` to preview, copy as Markdown, or save a JSON diagnostic report locally under `~/.wox/diagnostics/` (up to 5 newest reports are retained).

The report excludes search queries, file contents, and raw error strings, and includes Wox version, OS/display layout, host statuses, process/GPU memory, per-plugin query timings (including installed plugin IDs and English names), and database/backup/Cloud Sync resilience metadata (including unsupported plugin IDs from sync history). Review the report before sharing it publicly; see [DATA_AND_PRIVACY.md](https://github.com/Wox-launcher/Wox/blob/master/DATA_AND_PRIVACY.md).
