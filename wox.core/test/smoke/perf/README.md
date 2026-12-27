# UI performance baselines

`baselines.json` stores the median of historical per-run `p95_ms` values for each OS and scenario, in milliseconds rounded to three decimal places. The scheduled workflow compares new samples against these fixed references.

Local smoke runs double the maximum frame phase timings when Go reports a `GOMAXPROCS` value of four or less. This approximates available CPU capacity, including container quotas on Linux. Set `WOX_PERF_LOW_CPU=0` to force strict timings or `WOX_PERF_LOW_CPU=1` to select the doubled limits on a slower machine. GitHub Actions keeps its existing 5× timing limits regardless of this setting. Local interaction P95 limits, work counters, dropped-frame checks and raw measurements stay unchanged.

The December 2026 calibration used the `ui-perf-*` artifacts from scheduled runs on `master`. Each included platform passed the native smoke step and produced all 13 scenario measurements. The subsequent soak step measures different resources.

| Platform | GitHub-hosted runner image | Calibration runs |
| --- | --- | --- |
| Linux | `ubuntu-26.04` · Ubuntu 26.04.1 LTS | [Dec 2][dec2], [Dec 3][dec3], [Dec 4][dec4], [Dec 5][dec5], [Dec 6][dec6] |
| macOS | `macos-26-arm64` · macOS 26.7.2 (25G332) | [Dec 2][dec2], [Dec 3][dec3], [Dec 4][dec4], [Dec 5][dec5] |
| Windows | `windows-2025-vs2026` · Windows Server 2025 Datacenter (10.0.26100) | [Dec 2][dec2], [Dec 3][dec3], [Dec 5][dec5] |

Dates are in UTC. The [December 7 run][dec7] was held out to verify the comparison.

[dec2]: https://github.com/Wox-launcher/Wox/actions/runs/46942020495
[dec3]: https://github.com/Wox-launcher/Wox/actions/runs/47175044471
[dec4]: https://github.com/Wox-launcher/Wox/actions/runs/47397808900
[dec5]: https://github.com/Wox-launcher/Wox/actions/runs/47553483894
[dec6]: https://github.com/Wox-launcher/Wox/actions/runs/47685053596
[dec7]: https://github.com/Wox-launcher/Wox/actions/runs/47890768076
