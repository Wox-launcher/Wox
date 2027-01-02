# Inactive theme documents on macOS

**Decision** — Keep resolved swatches and classification flags for file-backed themes.
Validate documents at discovery, then retain a single selected document for layout.
Settings reloads the selected preview independently. The first selection pays for parsing.

**Setup** — MAC-ARM64-01, macOS 27.3 (26C62), AC, Go 1.26.5 arm64, CGO,
`sqlite_fts5`, optimized UI test binary, GOMAXPROCS 4. Compared f91d4b359 with the
catalog changes via Go overlays. No windows or renderer. CPU model and RAM unrecorded.
The separate running debug launcher was left untouched.

**Reproduce** — In a temporary UI probe register five built-ins and seven local theme
documents (about 3.7 MB total), validating assets and calling StoreTheme. Select the
configured built-in, list the catalog, select each file-backed theme in ID order with
assets, then return to the built-in. Follow each file selection with 100 layout reads.
Use six fresh processes per version in ABBA order repeated three times. Call FreeOSMemory
twice at initial and final checkpoints, once after listing. Wait 120 ms before sampling
MemStats and proc_pid_rusage. The probe and local documents are outside the repository.

**Evidence** — Medians in MiB, with min–max for the process metric.

| State | HeapAlloc before → after | Sys − HeapReleased before → after | Physical footprint before → after |
| --- | --- | --- | --- |
| Initial | 7.37 → 2.25 | 20.72 → 13.90 | 25.34 (24.89–30.70) → 19.17 (18.49–22.28) |
| Catalog listed | 7.41 → 2.28 | 20.73 → 13.90 | 25.32 (24.89–30.70) → 19.15 (18.50–22.28) |
| Returned to built-in | 7.39 → 2.26 | 20.73 → 14.01 | 25.31 (24.89–30.70) → 19.30 (18.86–24.17) |

Final HeapAlloc ranged from 7.383–7.390 to 2.255–2.263 MiB. An earlier run without
the repeated layout reads saved 5.13 MiB of live heap and 3.03 MiB of physical footprint
after the cycle. The process delta varies more than the heap delta. Neither run measures
whole-launcher savings or startup peaks.

**Tradeoff** — Across 42 first selections per build, median selectedTheme duration
rose from 0.005 ms to 69.89 ms (0.40–158.75 ms after). Repeated layout batches averaged
a median 1.17 → 0.46 µs per read. These exclude frame submission. Check interactive
switch latency before expanding synchronous reads.

## Background activity

A separate four-minute observation sampled persisted widget timestamps every 500 ms.
Eight homepage instances committed 49 updates and three desktop instances committed 12.
In 23 updates the snapshot content matched the previous sample. Freshness timestamps
still advanced. A separate three-minute sample of direct child PIDs (1,348 polls)
observed at least 13 launches, including one Node and six Perl processes. Neither
sampling method identifies the caller or its retained pages. Keep refresh deadlines
unchanged pending a controlled comparison with equivalent freshness.
