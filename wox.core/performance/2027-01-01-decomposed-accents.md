# Copied accents can lose matches

**Decision.** Compose only Latin accent pairs that Wox already folds. A
synthetic decomposed query for Česká pošta missed its precomposed name
entirely. In reverse it scored 97 instead of 200. The scorer now returns
the same exact score for both. Across five names in three forms each,
23 of 45 name/query combinations had mismatches on the base, zero after.

**Setup.** WIN-R53600-01, Ryzen 5 3600, 32 GiB, Windows 11 Pro 26300 amd64,
AC, 1920 × 1080 at 143 Hz. Go 1.26.12, standard test build. Compare
`3502a1e9bfe8` with this change. Each operation scores one synthetic name
with a prepared query and pinyin enabled. No index or UI is involved.

**Reproduce.** Copy just [BenchmarkAccentSearch](../util/fuzzymatch/accent_test.go)
to a test file in the original package. From `wox.core`, build one test
binary for each version, then run each from `util/fuzzymatch`.

```sh
go test -c -o matcher.test ./util/fuzzymatch
(cd util/fuzzymatch && ../../matcher.test -test.run='^$' -test.bench='^BenchmarkAccentSearch$' -test.benchmem -test.benchtime=140ms -test.cpu=1)
```

**Evidence.** After one warm-up per binary, alternate the order for eight
pairs. The table shows median ns/op [min, max]. All six fixtures reported
zero allocations/op. Whole-string NFC conversion in an early experiment
cost 616 B and three allocations per decomposed name.

| Case | Base | Change | Faster pairs |
| --- | ---: | ---: | ---: |
| ASCII | 21.57 [20.55, 24.18] | 24.985 [23.73, 29.57] | 0/8 |
| Precomposed | 206.2 [198.8, 223.2] | 217.2 [201.7, 237.6] | 2/8 |
| Decomposed | 750.2 [737.3, 852.4] | 188.7 [178.7, 213.3] | 8/8 |
| CopiedQuery | 204.5 [197.6, 226.7] | 212.1 [204.2, 279.7] | 1/8 |
| Miss | 405.6 [391.8, 436.2] | 441.7 [434.4, 482.8] | 0/8 |
| Pinyin | 510 [485.5, 598.5] | 503.9 [468.7, 564.8] | 5/8 |

**Limits.** Decomposed names now take the exact-match path. The ASCII
control and the longer miss were slower in all eight pairs. The ASCII path
does not run the composition code. These results do not establish a general
speedup. CopiedQuery previously returned a miss. Building the accent table
at package initialization is outside the timer.
This change applies to fuzzy matching. Quoted and wildcard searches, pinyin
readings, and the higher score for literal path substrings keep their own rules.
The timings predate the follow-up for accent aliases and dotted I. When another
mark follows a dotted I, the matcher keeps the dot so that both cases score alike.

**Next check.** Replay a mixed directory index on an idle host before
drawing conclusions about search latency.
