# URL matching in the clipboard link filter

Use `MatchString` and slice the bare host before its first port or path delimiter.
This avoids allocating captures for every matching record in a clipboard history scan.
Explicit HTTP and HTTPS links need no suffix lookup.

On 2026-12-28, a temporary Go benchmark compared `util.IsUrl` at `b8a2b9394`
with the local change in the same process on MBP-M3Max-01 (macOS 27.3 arm64,
Go 1.26.5). Run each input through each function in a `testing.B.Loop` with
`-benchmem -benchtime=200ms -count=3`. Times are medians with observed ranges.

| Input | Merged ns/op | Updated ns/op | Allocations per call |
| --- | --- | --- | --- |
| `https://example.com/docs?a=1` | 516 (512–525) | 393 (391–394) | 2 → 0 |
| `example.com` | 393 (390–395) | 283 (281–286) | 2 → 0 |
| `example.social` | 614 (605–615) | 475 (466–475) | 3 → 1 |
| `report.markdown` | 671 (664–673) | 531 (527–534) | 3 → 1 |
| `hello world. text with a dot` | 262 (261–264) | 225 (225–231) | 0 → 0 |

Both classifiers agreed on 52,800 combinations of scheme, host, suffix, port
and path. Bare suffixes longer than five letters still cost 48 bytes per
lookup. The benchmark excludes database reads, preview loading and rendering.
