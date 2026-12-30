# Controlled Wox measurements

Use this reference for a controlled workload. For a live observation preserve the current process. Run the examples from `wox.core` in the same shell. Use a fresh output directory per build. Keep the driver and its data directory aligned with the Wox instance being measured.

## Prepare the drivers

Build only the drivers you need, before warm-up. The [CPU driver](../scripts/cpu/run-cpu-workload.go) supports CPU, stats and query latency. The [memory driver](../scripts/memory/run-query-workload.go) supports counted query blocks, settings cycles and heap profiles. Both read the same authenticated `-info` file.

### macOS

```bash
scripts="$PWD/../.agents/skills/wox-performance/scripts"
runDir=$(mktemp -d "${TMPDIR:-/tmp}/wox-perf.XXXXXXXX")
info="$runDir/automation.json"
cpu="$runDir/cpu"
memory="$runDir/memory"
go build -o "$cpu" "$scripts/cpu/run-cpu-workload.go"
go build -o "$memory" "$scripts/memory/run-query-workload.go"
```

### Windows

```powershell
$scripts = (Resolve-Path ..\.agents\skills\wox-performance\scripts).Path
$runDir = Join-Path $env:TEMP ("wox-perf-" + [guid]::NewGuid().ToString("N"))
New-Item -ItemType Directory -Path $runDir | Out-Null
$info = Join-Path $runDir "automation.json"
$cpu = Join-Path $runDir "cpu.exe"
$memory = Join-Path $runDir "memory.exe"
go build -o $cpu "$scripts\cpu\run-cpu-workload.go"
go build -o $memory "$scripts\memory\run-query-workload.go"
```

## Select the launcher

For an existing `wox_automation` build, set `$info` to its actual info file and skip launch. A local `make run` normally writes `wox.core/.wox-automation.json`. For a controlled debug run, use the real launcher with the same dependencies and tags in each build. For an isolated replay, point `WOX_TEST_DATA_DIR` and `WOX_TEST_USER_DIR` at separate copies of the same synthetic fixture for each build. Set both in the launcher and driver shells. If another process already owns the selected profile, choose the intended endpoint or a separate profile.

On macOS, set `info` in a second terminal in `wox.core` to the same absolute path as in the driver shell. Run `continue` at its prompt. Keep the debugger running freely throughout the measurement.

```bash
WOX_AUTOMATION_INFO_FILE="$info" dlv debug . --build-flags=-tags=sqlite_fts5,wox_automation
```

On Windows, disable the debug heap before launch for comparable allocation behavior. Start Delve in a dedicated shell with a free loopback port.

```powershell
$env:_NO_DEBUG_HEAP = "1"
$env:CGO_ENABLED = "1"
$env:WOX_AUTOMATION_INFO_FILE = $info
$delve = Start-Process -FilePath (Get-Command dlv).Source `
  -ArgumentList @("debug", ".", "--headless", "--listen=127.0.0.1:43001", "--api-version=2", "--accept-multiclient", "--continue", "--build-flags=-tags=sqlite_fts5,wox_automation", "--output=`"$runDir\__debug_bin_wox.exe`"") `
  -WorkingDirectory (Get-Location).Path -WindowStyle Hidden -PassThru
```

Wait for startup, plugin initialization and the info file. Confirm the `pid` from `perf.runtime_stats` matches the launcher executable. The following commands set `$woxPid` if you built the CPU driver. With only the memory driver use the verified debuggee PID. Exclude Delve, debugserver and any supervisor. Stop only processes started for this run.

```bash
woxPid=$("$cpu" -info "$info" -mode stats | python3 -c 'import json,sys; print(json.load(sys.stdin)["pid"])')
ps -p "$woxPid" -o pid,ppid,comm
```

```powershell
$woxPid = (& $cpu -info $info -mode stats | ConvertFrom-Json).pid
Get-CimInstance Win32_Process -Filter "ProcessId=$woxPid" | Select-Object ProcessId, ParentProcessId, Name
```

Check `memProfileRate` before heap profiling. If disabled, start both profiling runs with `GODEBUG=memprofilerate=524288` and establish fresh baselines.

## Warm the selected workload

Use the row for the measurement at hand. The two query drivers use different pacing. Keep the same driver, inputs, seeds and timing on both sides. The examples use shell syntax. In PowerShell invoke a driver with `& $cpu` or `& $memory` and use `Start-Sleep -Seconds` for waits.

| Measurement | Warm-up | First checkpoint |
| --- | --- | --- |
| Process CPU | `"$cpu" -info "$info" -mode queries -duration 15s -seed 1` | The driver hides Wox. Wait 10 seconds. |
| Query memory | `"$memory" -info "$info" -mode queries -count 20 -seed 1`, then repeat with `-seed 2` | Wait for hidden memory to settle after each block. Record the baseline after both blocks. |
| Settings cleanup | `"$memory" -info "$info" -mode settings -count 1` | Verify helper exit and record the settled closed-settings baseline separately. |
| Query latency | `"$cpu" -info "$info" -mode latency -query-count 40 -seed 1 -output "$runDir/warmup.json"` | Discard warm-up timings and use the latency run below. |

For settled hidden memory wait 10 seconds on macOS or 45 seconds on Windows after the last hide. Windows has [staged releases](../../../../wox.core/ui/README.md#windows-hidden-memory-lifecycle). Confirm the primary window stayed hidden via `window.state` with `{"instanceName":"primary"}`. Use the same delay on every matching checkpoint. A short CPU window immediately after hide measures different activity.

Both query drivers set and clear synthetic queries without activating results. Use `-query terminal` as a fixed control when mixed inputs obscure the owner. The drivers hide at block end. To measure a visible view, hold the desired input and verify completion, result count and preview state separately.

## Query latency

```bash
"$cpu" -info "$info" -mode latency -query-count 160 -seed 11 -output "$runDir/latency.json"
```

`latency` waits for the previous clear to complete and uses `perf.query_state` to match each new query generation. It measures dispatch to the first current result and to completion. Polling every 5 ms adds scheduling and RPC overhead. Native presentation and image decoding can finish later. The fixed waits in `queries` mode cannot measure responsiveness.

Compare nearest-rank P50/P95 overall and by query family. Report first-result sample count because zero-result queries contribute only to completion. Discard a failed series, including a query that exceeds the 10-second wait. For first use after hidden cleanup, time a separate first query at the matched checkpoint before a mixed block warms the UI.
