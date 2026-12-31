# First Space press in the screenshot editor

The interactive helper now starts decoding the wallpaper before taking the
desktop snapshot. The editor fits the preview when the selection settles and
keeps it hidden until Space. Resizing reuses the decoded image. This extends
the existing macOS behavior to Windows and Linux.

## Linux replay

On 2026-12-31, LINUX-7840-01 ran Arch Linux x86-64 (kernel 7.3.7-arch1-1,
GNOME Wayland, Ryzen 7 7840 series, 30 GiB usable RAM, desktop with no battery
reported, balance_performance). The replay used Go 1.27.5, revision
`02cd12503` with the preload change, and an optimized `go test -c -tags sqlite_fts5` build of the screenshot package. The desktop input was a
synthetic 1920 × 1080 RGBA frame at 1×. The wallpaper was a 6000 × 4002 JPEG.

An initial on-demand replay (PID 273259, five samples per size after warm-up)
measured median JPEG decode times of 304–306 ms and resizing times of
237–277 ms. Finding and opening the wallpaper took about 6 ms. The desktop
capture had already finished before the key event.

For the comparison, one test process (PID 306838) created a fresh editor per
sample. Rotate the order of the three cases below, warm each size and case
once, then repeat five times. Allow 750 ms from capture start to the first
settled selection frame. Pass the helper's preload to the editor in the two
preloaded cases and leave it nil to exercise the original on-demand path.
Send Space immediately after that frame or 350 ms later. Measure from key
dispatch through background readiness and building the next display list.
GPU upload, presentation, input delivery and helper startup are outside the
measurement.

Median key-to-display-list time in milliseconds, with ranges in parentheses.

| Selection | On demand after 350 ms | Preloaded after 350 ms | Preloaded immediately |
| --- | ---: | ---: | ---: |
| 800 × 450 | 600.70 (582.45–639.51) | 0.107 (0.092–0.149) | 253.52 (251.71–263.55) |
| 1500 × 844 | 686.96 (610.34–693.48) | 0.095 (0.089–0.141) | 297.27 (291.69–303.68) |

All ten delayed presses found a ready preview with preloading. All ten
immediate presses still waited for it. The first selection display list took
0.078–0.231 ms across the measured cases.

## Tradeoffs

Decoding and fitting spend CPU and temporarily retain pixels even for a plain
capture. The helper cancels unused work and releases the wallpaper on exit.
The replay checked that the loader dropped its pixels. Peak memory and CPU
contention during native capture remain unmeasured. The original resampler
and export path are unchanged. Synthetic 1× and 2× offscreen frames matched
pixel for pixel before and after enabling the background in both paths.

An immediate keypress can still wait for scaling. Very fast selection can also
overlap decoding. Repeat on Windows hardware before drawing conclusions about
its timing. See [screenshot ownership](../ui/screenshot/README.md).
