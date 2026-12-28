# macOS footprint after large Settings images

**Decision** — Keep the existing hidden cleanup schedule. Core owns URL
downloads and returns the [original cache path](../ui/interaction_overlay_services.go).
The Settings process owns [decoding and resizing](../ui/launcher/image.go)
and full-size preview windows. The [previous full-app comparison](2026-12-26-macos-untagged.md)
found no overall benefit from switching process creation to `posix_spawn`.

## Launcher observation

On 2026-12-28, MBP-M3Max-01, Mac15,11, 36 GiB, AC, macOS 27.3 (26C62)
arm64, Go 1.26.5, use the running development launcher built from
`2b45b7f63` with local changes, `sqlite_fts5,wox_automation,wox_ghostty`,
`-gcflags="all=-N -l"` and 512 KiB heap sampling. The display configuration
and initial state were uncontrolled. Compare the same process throughout.

After about 54 minutes, sample the hidden launcher three times at two-second
intervals. Pair `perf.memory_snapshot` with `PROC_PIDREGIONINFO` for the
contiguous writable Go arena inferred from the VM layout. Its 112 MiB
matched HeapSys plus StackInuse. Subtract HeapReleased from that total
and compare with dirty plus swapped pages in the same range. The differences
were 29.60, 29.48 and 29.44 MiB, with 132.14 MiB physical footprint.
The range included about 28 MiB swapped, including an entirely swapped
20 MiB copy-on-write mapping. Swap counts describe logical pages. They
cannot be equated with additional resident RAM or with specific released pages.

The Settings RPC path through CoreServices.ResolveImage accounted for
242.5 MiB of sampled cumulative Go allocation. No retained samples remained
on that path. Three pairs of large PNG decode and horizontal resize allocations
matched the source dimensions and a 1150-pixel target width after Go page
rounding. The largest pair used 19.16 and 8.89 MiB. A subsequent short
search raised IOSurface residency from 4.8 to 18.7 MiB and it returned
to 4.8 MiB within one second of hide.

The profile contains no historical mapping addresses. OS access to the
live Go scavenged bitmap was unavailable and launch logs did not identify
a particular fork during image handling. Attribution to these images and
the exact timing of any fork remain hypotheses.

## Controlled probes

Map 20 MiB privately between two guard pages, fill it, then call
`madvise(MADV_FREE_REUSABLE)` over five descending 4 MiB chunks twice.
Check return values, physical footprint and `mach_vm_page_range_query`.
In five fresh processes per case, both passes succeeded. With no child
or with `posix_spawn` and wait, 20 MiB became reusable. With a fork and
wait between filling and release, all 20 MiB stayed dirty and the mapping
remained copy-on-write. Writing the first 16 KiB again after the child
exited and before release restored reuse of all 20 MiB in this probe.

In a separate Go program using the same debug flags and four Go processors,
decode a synthetic 2480 × 2025 RGBA PNG with imaging.Open, fit within
1150 × 1150 using Lanczos and keep both images live through the selected
child launch. Drop references, call debug.FreeOSMemory and sample after
100 ms. Repeat the release, then repeat the image operation without a
child and release again. Run five fresh processes per case in interleaved
order. Values are whole-probe physical footprint in MiB.

| Child timing | First median (range) | Second median | After reuse median |
| --- | ---: | ---: | ---: |
| No child | 4.69 (4.55–8.47) | 4.75 | 5.11 |
| os/exec after resize | 17.83 (7.77–36.89) | 17.88 | 7.30 |
| posix_spawn after resize | 5.83 (5.45–7.92) | 5.91 | 6.17 |
| os/exec before resize | 5.63 (4.84–6.92) | 5.67 | 5.84 |

In the highest run HeapAlloc was 0.26 MiB. Footprint went from 36.89 to
36.94 MiB on repeated release and to 5.73 MiB after reuse. Timing and
allocation layout matter. These probes establish a mechanism, with no
estimate of savings in the launcher.

[Go on Darwin](https://go.dev/src/runtime/mem_darwin.go) advises reusable
pages and [the scavenger](https://go.dev/src/runtime/mgcscavenge.go)
then records the range as released. The [public XNU implementation](https://github.com/apple-oss-distributions/xnu/blob/main/osfmk/vm/vm_map.c#L16120-L16275)
can skip ineligible shared objects and still return success. The exact
kernel revision on this machine was not verified against that source.

## Settings process comparison

Use the same Mac on AC with one 3456 × 2234 Retina display. Build the real
launcher at `607e54d00` and with the local changes using the debug flags above,
without Delve. Keep the developer's running launcher outside the measured
process tree. Give each test launcher new temporary data and user directories,
skip onboarding and disable telemetry and third-party plugins. This focused
probe ran during development with other background activity including builds.

Seed the URL cache with synthetic RGBA PNGs at 2480 × 1853, 2480 × 2025
and 2295 × 1815. A temporary Go build overlay triggered the Settings image
store after opening the real window through automation. Request the three
URLs sequentially at a 1150 physical pixel bound using the normal RPC
connection. Time loading through the pixel checksums, excluding network and
catalog painting. The three outputs measured 1150 × 859, 1150 × 939 and
1150 × 909 and their pixel hashes matched across all runs.

Open Settings twice per launcher with two launchers per build. Sample
physical footprint via `proc_pid_rusage` about every 10 ms during loading.
Take the combined peak from paired samples. Close Settings 400 ms after
loading, verify helper exit, then sample the hidden launcher. Use medians of
four cycles per build, with three samples per cycle around 11 and 32 seconds.

| Metric (MiB unless indicated) | Original | Settings decode |
| --- | ---: | ---: |
| Launcher just before requests | 71.62 | 71.29 |
| Launcher peak during loading | 102.11 | 71.34 |
| Launcher peak increase per cycle | 30.49 | 0.06 |
| Settings peak during loading | 108.10 | 131.29 |
| Combined peak during loading | 209.58 | 203.57 |
| Launcher 1 s after close | 98.40 | 71.20 |
| Launcher 11 s after close | 72.53 | 67.86 |
| Launcher 32 s after close | 68.14 | 67.44 |
| Loading time (ms) | 888 | 338.5 |

The launcher peak increase ranged from 25.85–42.94 MiB before and
0–0.80 MiB after. The helper now absorbs that work. Combined peaks
overlapped (193.72–211.13 and 200.16–217.30 MiB). The main benefit is
avoiding transient buffers in the long-lived launcher and the PNG encode,
RPC transfer and decode of each resized image. Both builds recovered by
32 seconds in this short run. It did not reproduce the long-lived gap in
the earlier launcher or show a permanent 30 MiB reduction.

An intermediate build copied the fitted image into a second pixel buffer.
Run the original and intermediate builds in ABBA order, then the final
build twice. Median cumulative helper allocations during the requests
fell from 106.62 MiB in the intermediate build to 94.72 MiB with in-place
premultiplication. Peak footprint is sensitive to collection timing.

### Opening the full-size preview

In a separate single cycle per build, load the same three images, then open
the 2480 × 2025 URL through the preview controller. Verify the native window
after a frame at 1142 × 973 logical units, close the preview and then close
Settings. The window belonged to the launcher before and the helper after.
The following physical footprints in MiB include thumbnail loading.

| Metric | Original | Settings decode |
| --- | ---: | ---: |
| Launcher before requests | 77.61 | 71.02 |
| Launcher peak | 191.14 | 71.02 |
| Settings peak | 107.60 | 221.20 |
| Combined peak | 288.89 | 292.12 |
| Launcher 1 s after helper exit | 127.45 | 70.92 |
| Launcher 11 s after helper exit | 100.41 | 67.49 |

The full preview still requires substantial memory while open. This check
confirms ownership and lifetime. One pair of runs cannot establish a change
in combined memory cost.
