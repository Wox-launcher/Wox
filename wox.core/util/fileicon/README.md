# Native file icons

Windows file-type icons use an extension-only Shell query:
`SHGetFileInfoW(extension, FILE_ATTRIBUTE_NORMAL, ..., SHGFI_ICON | SHGFI_USEFILEATTRIBUTES | sizeFlags)`.
No temporary document is created, and Wox does not parse default-app icon
locations or package resource references on this path.

`filetype_shell_windows.go` owns a lazily started COM STA worker. Requests are
serialized, cancelable while queued, and return decoded images. Every returned
HICON is released on the worker. Cancellation cannot interrupt an active Windows
call; buffered replies prevent canceled callers from blocking subsequent work.
Canceled queries do not create negative cache entries. Failed Shell requests
retain the shared generic fallback and its bounded negative-cache lifetime.
Successful icons are published through a completed temporary PNG and a
non-replacing move. Concurrent publishers reuse the first completed file, so
Windows readers never encounter partial writes or replacement sharing conflicts.

Sizes passed to fileicon are physical pixels. Shell small/large flags select
system artwork rather than guaranteeing the exact requested dimensions. The
existing rendering pipeline sizes the actual returned image. Cache version v8
invalidates artwork from the previous implementation, including shortcut icons
that the Shell wrapped in a translucent Explorer frame. Shortcut icons now read
their icon resource directly and only fall back to the Shell, which unframes
such artwork by using its 48px rendition.

Windows EXE, DLL and ICO search results retain lazy per-file extraction.
Native file-resource extraction runs within the Wox process.
File Search also defers ordinary type icons and image thumbnails. Type sources
retain extension identity, so they reuse shared OS artwork rather than probing
every source file. Built-in folder icons require no native extraction. macOS
app-bundle sources use the same deferred per-file path.
For ordinary type sources, the plugin converter checks completed processed
artifacts before querying this package. `FileTypeIconCachePath` predicts only
the versioned PNG location and performs no source I/O; a fallback or Linux theme
asset can have a different path and continues through normal native resolution.

## Cold-cache performance probes (Windows)

The opt-in `wox_fileicon_perf` build tag enables a Shell reader injection hook,
shared fixtures and two performance tests. Normal application builds contain
none of this hook. Production loading and caching behavior is unchanged.
Do not run these tests in parallel within a package: the worker and Wox location
are process globals. Each sample gets a new temporary data directory and worker;
no existing image cache is deleted and file associations are never modified.
Query-side tests require the project's normal Windows CGO/C++ build environment
(`CGO_ENABLED=1` and a compatible MinGW toolchain). The standalone fileicon
package can also run with `CGO_ENABLED=0`.

From the repository root, run the default simulated matrix:

```powershell
.\scripts\test-fileicon-performance.ps1 -CsvDirectory .\output\fileicon-perf
```

Defaults: 100 generated result paths, 1/10/30 distinct extensions, 0ms/20ms per
Shell extraction, one caller and three independent cold/warm sample pairs.
The runner disables Go's test-result cache with `-count=1`.

```powershell
# Expose duplicate work between concurrent queries of the same cold type.
.\scripts\test-fileicon-performance.ps1 -Types '1' -Delays '20ms' -Callers 16

# Measure actual installed associations, rather than arbitrary unknown types.
.\scripts\test-fileicon-performance.ps1 -Mode native -ExtensionSet common -Types '1,10,30' -Samples 20 -CsvDirectory .\output\fileicon-native

# Include first worker/COM initialization in a fresh test process per point.
.\scripts\test-fileicon-performance.ps1 -FreshProcess -Types '1,10' -Samples 3

# Optionally create the generated empty files before measurement.
.\scripts\test-fileicon-performance.ps1 -CreateFiles -Files 200 -Types '1,20,50'
```

`-GoExecutable` accepts an explicit Go executable. `-ColdWorker` starts a new,
uninitialized worker for every sample without restarting the test process.
`-FreshProcess` implies `-ColdWorker` and runs each type/delay/sample point in a
new test process. Process launch, package initialization, logger initialization,
fixture creation and compilation remain outside the recorded interval; this is
not application startup latency. Fresh-process runs produce separate CSVs; pool
their raw rows when calculating statistics across processes.

The synthetic set generates `.wox-perf-000`, `.wox-perf-001`, etc. The common set
contains 50 document/archive/media/code extensions, excluding image thumbnails
and EXE/DLL/ICO containers. Types must not exceed files (or 50 for the common
set). Paths are distributed round-robin and need not exist for type lookup.
Optional empty files are fixtures, not valid documents for thumbnail testing.

### What is timed

- `query_icons`: the actual `resolveFileSearchResultIcon` loop, with a new local
  type cache per caller/query. Index search, result actions, manager image
  conversion, lazy hydration and UI drawing are excluded.
- `fileicon`: repeated `GetFileTypeIconWithSize` calls through the real disk
  cache, serialized COM worker, image conversion and PNG publication. There is
  no query-local type cache at this layer.
- `query_icons_hydration`: resolves all unique deferred sources through
  `common.ConvertPluginIcon`, including native extraction, crop/resize and
  plugin artifact caching. It runs after each query phase and finishes before
  the warm phase. This is a synthetic all-types batch, not viewport scheduling,
  token registration or UI drawing. Query-return and hydration times are
  separate; deferral removes the wait from queries, not the extraction work.

Every caller processes the entire generated result set. `elapsed_ms` is batch
wall time until all callers complete, not individual-request latency. A fresh
query-local map is used even in the warm phase. Native call counts exclude the
separate worker-warmup extension. Cached PNG decoding is verified after timing.
Normal samples warm COM before timing; `cold` therefore means cold Wox disk
cache for the measured extensions. Native mode cannot flush the Windows Shell
or filesystem cache. Unknown synthetic associations may be much cheaper than
installed application associations; keep those results separate.

Terminal output contains raw samples and median batch times for each case;
P95 uses nearest rank and is printed only with at least 20 samples. CSVs contain
mode, extension set, files/types/callers, configured delay, worker state, phase,
elapsed time, total Shell entries, per-extension counts and successful/failed/
canceled caller batches. A successful generic fallback is a successful batch,
not a failed native extraction. Simulated delays are not native measurements.
There are no machine-dependent millisecond pass/fail thresholds. Warm samples
must make zero additional Shell calls. Duplicate concurrent cold work is
reported, not asserted away before request coalescing exists.

### Deterministic checks and direct invocation

```powershell
cd wox.core
go test -tags=wox_fileicon_perf ./util/fileicon ./plugin/system/file_search -run 'TestShellProbe|TestFileSearchIconProbe' -count=1 -timeout=2m
go test -tags=wox_fileicon_perf ./util/fileicon ./plugin/system/file_search -run '^(TestFileTypeIconPerformance|TestFileSearchIconPerformance)$' -count=1 -v
```

Deterministic checks cover generated-type query deduplication, disk reuse across
queries, size-specific caching, shared failure fallback, cancellation followed by
retry, and lazy containers returning without entering a blocked Shell reader.
They also cover ordinary documents and thumbnails, and a new lazy query being
polished while a previous icon is blocked inside Shell extraction. Native work
must run outside the plugin image-cache artifact lock to keep this path responsive.
`internal/fileiconperf.Simulator` also supports extension-specific delays,
failures, an extraction-start notification and a release channel for future
lifecycle tests. Active simulated extraction deliberately ignores cancellation,
matching an already executing Windows call.

Direct invocation reads `WOX_ICON_PERF_MODE`, `WOX_ICON_PERF_SET`,
`WOX_ICON_PERF_FILES`, `WOX_ICON_PERF_TYPES`, `WOX_ICON_PERF_DELAYS`,
`WOX_ICON_PERF_CALLERS`, `WOX_ICON_PERF_SAMPLES`, `WOX_ICON_PERF_CREATE_FILES`,
`WOX_ICON_PERF_COLD_WORKER`, and `WOX_ICON_PERF_CSV_DIR`. Lists are comma-separated;
delays use Go duration syntax; booleans accept `0`/`1`. The PowerShell runner
restores all these environment variables on exit.

References:
- [SHGetFileInfoW contract](https://learn.microsoft.com/en-us/windows/win32/api/shellapi/nf-shellapi-shgetfileinfow)
