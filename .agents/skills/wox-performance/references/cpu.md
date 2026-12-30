# CPU attribution

Use the [controlled setup and CPU warm-up](controlled-runs.md) for replay. The examples use the variables defined there.

## Measure process CPU

Run `queries` and `hidden` separately. The driver writes its ready file after the input is available or the launcher has hidden. Use a fresh ready path for each run. In hidden mode wait two more seconds before sampling. Record how many queries completed and keep one-core units, where multiple cores can exceed 100%.

### macOS

Set `mode=hidden` for the hidden run. The same 35-second workload allows a 30-second process sample in either mode.

```bash
mode=queries
ready=$(mktemp "$runDir/ready.XXXXXXXX")
"$cpu" -info "$info" -mode "$mode" -duration 35s -seed 11 -ready-file "$ready" &
workloadPid=$!
while [[ ! -s "$ready" ]] && kill -0 "$workloadPid" 2>/dev/null; do sleep 0.1; done
if [[ -s "$ready" ]]; then
  if [[ "$mode" == hidden ]]; then sleep 2; fi
  "$scripts/cpu/sample-wox-cpu-macos.sh" --pid "$woxPid" --samples 30 --interval 1
fi
wait "$workloadPid"
```

When Go samples leave process CPU unexplained, repeat the block with this command in place of the sampler. Inspect CoreText, CoreGraphics, AppKit, image decoding, cgo and event-loop stacks.

```bash
/usr/bin/sample "$woxPid" 30 -file "$runDir/$mode-native.txt"
```

### Windows

Switch `$mode` to `"hidden"` for the second run. The sampler computes deltas of `TotalProcessorTime`. Scheduler accounting can quantize one-second samples, so check the median and repeated spikes.

```powershell
$mode = "queries"
$ready = Join-Path $runDir ([guid]::NewGuid().ToString("N") + ".ready")
$workload = Start-Process -FilePath $cpu -PassThru -NoNewWindow `
  -ArgumentList @("-info", "`"$info`"", "-mode", $mode, "-duration", "35s", "-seed", "11", "-ready-file", "`"$ready`"")
while (-not (Test-Path $ready) -and -not $workload.HasExited) { Start-Sleep -Milliseconds 100 }
if (-not (Test-Path $ready)) { throw "Workload exited before sampling" }
if ($mode -eq "hidden") { Start-Sleep -Seconds 2 }
& "$scripts\cpu\sample-wox-cpu-windows.ps1" `
  -ProcessId $woxPid -Samples 30 -IntervalSeconds 1 -CsvPath "$runDir\$mode.csv"
$workload.WaitForExit()
if ($workload.ExitCode -ne 0) { throw "Discard the failed CPU window" }
```

For unexplained CPU, capture ETW sampled stacks with Windows Performance Recorder/Analyzer in a separate run. Filter to the debuggee and verify symbols before assigning DirectComposition, Direct2D, DirectWrite, Win32, image decoding or cgo costs. Report any missing native evidence.

## Attribute Go CPU

Run each profile separately from process and native sampling. The driver activates Wox's built-in 30-second CPU profiler and sustains the selected state through its deadline.

```bash
"$cpu" -info "$info" -mode profile-queries -seed 11 -output "$runDir/queries.prof"
go tool pprof -top -nodecount=30 "$runDir/queries.prof"
go tool pprof -top -cum -nodecount=30 "$runDir/queries.prof"
```

For hidden attribution use `-mode profile-hidden -output "$runDir/hidden.prof"` and inspect both reports for that file. Activation briefly shows Wox. Check whether a suspect recurs in settled native samples or dominates well beyond the activation and hide transition. Use `go tool pprof -list '<pattern>'` on stable owners.

- On macOS and Linux, `Total samples / Duration` estimates average effective core use.
- On Windows, validate that ratio against process CPU. Go can charge blocked `runtime.cgocall`, `syscall.syscalln`, `GetMessage` or `GetQueuedCompletionStatus` paths. Prefer process deltas for magnitude and verify owners with recurring application stacks.
- A stalled query can leave a complete `cpu.prof` in Wox's data directory despite a partial workload. Record the failing set or clear transition, discard the affected process window and retry with a fixed query. Never average the idle tail into query CPU.

## Classify the result

| Signal | Evidence |
| --- | --- |
| Expected query work | Plugin queries, fuzzy matching, lookup, adaptation, layout, text, image decoding or rendering stop after hide. |
| Query hotspot candidate | An owner repeatedly dominates flat or cumulative samples and scales with query frequency. |
| No hidden CPU signal | Median near sampler noise, isolated spikes and no recurring application stack in a 30-second native sample. |
| Possible hidden regression | Elevated CPU across three settled windows or recurring timer, frame scheduling, renderer, Glance, cleanup, indexing, GC or reload work. |
| Strong hidden regression | The same owner recurs after another warm run and disappears when the feature stops or its lifecycle ends. |

For an isolated spike, capture two further 30-second windows. Report average, median and maximum CPU per state, profile sample time versus duration, top flat and cumulative Go owners, native owners and any wait artifacts. Use targeted `util.GetLogger()` diagnostics when profiles narrow the owner but cannot explain its lifecycle.

## Check CPU optimizations

- Prefer eliminating duplicate work, coalescing invalidations, stopping unnecessary scheduling and reusing bounded resources. Specify limits and release paths for caches, pools, queues and native surfaces.
- Compare process footprint and Go retained heap for changes to lifetime, images, buffers or caching. Include hide and close behavior. A repeatable increase above 10 MiB or 5% of warmed process footprint warrants rework unless the user accepts the tradeoff. Native and helper memory can grow outside the Go heap.
- For startup GOMAXPROCS comparisons, hold GOGC fixed and alternate order across at least three pairs. Measure [latency](controlled-runs.md#query-latency), process CPU under `queries` and settled hidden memory in separate windows. On Windows distinguish private working set, total working set, private commit and Go retained memory.
