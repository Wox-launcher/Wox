# URL history misses the first batch on macOS

**Finding** — [URL history](../plugin/system/url.go) validates each saved icon before
checking the [local favicon cache](../plugin/system/util.go). For an absolute path,
[IsValid](../common/image.go) calls `os.Stat`. One matching entry pointed into the
macOS `auto_home` mount. The failed lookup repeated on every match even though the
favicon already existed in the local cache.

**Live evidence** — In a 17-second window, seven four-row URL queries took 19–29 ms
and thirteen three-row queries took 0–2 ms. In the 19 ms case, the first batch
flushed at 14.54 ms. The four URL rows shared one plugin call and arrived in batch
two at 21 ms. Result finalization took another 0.47 ms within that total.

**Reproduction** — macOS 27.3 (26C62), arm64, AC power, Go 1.26.5, revision
`519d59d40`. Use a temporary Go test overlay in `plugin/system` and call
`UrlPlugin.Query` directly. Load a read-only snapshot of 21 history entries,
use a two-letter substring matching four, and copy the fourth favicon to an
isolated image cache. Verify the stale path falls under `auto_home` with `mount`.
Run 15 rounds in the order below without warm-up. Only change the fourth icon
in memory. Check that all three queries return four rows and the same fourth
icon path. Measure elapsed wall time around each call separately.

| Operation | Median ms | Range ms |
| --- | ---: | ---: |
| Query with saved path | 12.005 | 9.106–24.276 |
| Query with empty icon and local cache hit | 0.039 | 0.021–0.103 |
| Query with valid local path | 0.012 | 0.007–0.028 |
| Saved icon IsValid alone | 12.066 | 8.646–22.473 |

**Decision** — Use the [local SVG or PNG cache](../util/websiteicon/website_icon.go)
first, then an embedded icon or the default glyph. This adds local file checks
for embedded icons. [Migrate saved paths](../migration/m20261226_url_history_icons.go)
and ignore paths that older devices may sync later. Keep network requests out
of history queries and restores.

**Verification** — With the fix and the same unmodified input, the 15-round
probe measured 0.056 ms median (0.030–0.131 ms) for the saved-path case.
The separate stale-path check still took 8.47 ms median. Automount latency
varies between runs. After restarting the development build and applying the
migration, five local query API requests each returned four URL rows in
0–3 ms of logged plugin time. These requests do not measure UI latency.
