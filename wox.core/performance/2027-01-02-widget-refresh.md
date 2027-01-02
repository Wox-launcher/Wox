# Widget snapshot writes on macOS

**Decision** — Keep the last successful snapshot and its freshness timestamp in
the same local write. Encode into a reusable buffer and bind the bytes as TEXT.
Only pool buffers up to 128 KiB. The refresh schedule, write count and Cloud Sync
projection stay unchanged. The largest measured benefit was lower allocation
volume during bursts. Steady physical memory savings remain uncertain.

**Setup** — MAC-ARM64-01, Apple M3 Max, macOS 27.3 (26C62), arm64, AC,
Go 1.26.5, CGO, sqlite_fts5, 14 logical workers. Optimized plugin test binaries
from f91d4b359 with the same local theme work and benchmark. Replaced only
setting/store.go with its original version for the baseline. No windows.
Each process used a fresh temporary SQLite file and synthetic lists.

**Reproduce** — Run from wox.core with the [benchmark](../plugin/widget_refresh_benchmark_test.go)
present in both builds.

```sh
go test -tags sqlite_fts5 ./plugin -run '^$' -bench '^BenchmarkWidgetRefresh$' -benchtime=300x -benchmem
```

Alternate ABBA three times. The timed portion begins with provider results already
available. It includes preparation, validation, layout cloning, storage and cache
publication. It excludes provider execution, rendering, setup and reload checks.
The changing cases increment the provider timestamp on every snapshot. The repeat
cases still advance the host timestamp. No sleeps between iterations.

**Evidence** — Medians of six processes per build. Allocation ranges in parentheses.

| Workload | Bytes/op before | Bytes/op after | µs/op before → after |
| --- | --- | --- | --- |
| Homepage, 12 cards, 77.8 kB, one repeated | 290,000 (288,594–291,312) | 15,988 (14,853–16,072) | 389 → 339 |
| Homepage, one changed | 291,525 (288,472–292,891) | 15,990 (15,127–16,281) | 396 → 346 |
| Homepage, four changed | 320,503 (318,266–324,453) | 48,881 (48,545–50,333) | 421 → 376 |
| Desktop, five cards, 16.8 kB, one repeated | 70,346 (69,717–70,676) | 8,086 (7,862–8,087) | 276 → 250 |
| Desktop, one changed | 69,955 (69,722–70,374) | 7,975 (7,862–8,086) | 300 → 267 |
| Single small card | 9,361 (9,346–9,441) | 2,780 (2,779–2,787) | 240 → 214 |

A separate 200-iteration allocation profile attributed about 77% of sampled
baseline bytes directly to json.Marshal, SerializeValue and SQLite string binding.
The driver converts string parameters back to bytes. With the new write path
cloning list items was the largest remaining sampled owner. Keep private copies
because providers can reuse their slices.

**Pool sensitivity** — In a temporary overlay, stop the benchmark timer and run
two GCs before each of 30 repeat writes. Six processes per build. Homepage bytes
per write fell from 535,264 to 368,164 (31%), desktop from 141,749 to 101,780
(28%). Desktop median time was effectively unchanged at 301–302 µs. The
[observed background refreshes](2027-01-02-theme-catalog.md#background-activity)
can span multiple collections, so burst savings may overstate real background gains.

**Process memory** — Another overlay sampled 1,000 consecutive homepage repeats,
six processes per version. Median GC count during the loop fell from 119 (117–121)
to 7 (7–7). Median process footprint immediately afterward fell from 15.15 to
14.14 MiB. After two FreeOSMemory calls and 120 ms, footprint was 13.96
(12.39–15.08) versus 13.68 (12.27–14.19) MiB. The ranges overlap. These
measurements exclude the full launcher and its other goroutines.

**Alternative** — A diagnostic SQLite json_set update for a known identical
first card checked the ID and only advanced UpdatedAt. Across three runs of 300
writes, median allocation was 13,435 B on the homepage and 7,699 B on desktop.
This optimistic probe omitted equality checks, arbitrary positions and batches.
The modest additional savings did not justify a second persistence path.
