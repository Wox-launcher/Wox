WoxMR (MediaRemote Dynamic Library Bridge)

Why do we need WoxMR?

- On macOS 15+, Apple restricts the private MediaRemote framework: only processes with bundle ids starting with `com.apple.*` may call it.
- The Wox process is not `com.apple.*`, so calls would be rejected even with dynamic loading from Go/CGO.
- The system `/usr/bin/perl` process has the bundle id `com.apple.perl`, which is permitted to access MediaRemote.
- Therefore we load `libwoxmr.dylib` inside `/usr/bin/perl` and pass results back to Wox via stdout.

How it works

- We compile `wox_mr.m` directly into a standalone Mach-O dylib `libwoxmr.dylib` (`MH_DYLIB`) without Perl XS or `perl.h` ABI coupling.
- In `wox_mr.m` (Objective-C), we dynamically load MediaRemote (`dlopen` + `dlsym`) and call:
  - `MRMediaRemoteGetNowPlayingInfo`
  - `MRMediaRemoteGetNowPlayingApplicationIsPlaying`
  - `MRMediaRemoteGetNowPlayingApplicationPID`
  - `MRMediaRemoteSendCommand`
- Exported entry points (`wox_mr_cli_get`, `wox_mr_cli_toggle`, `wox_mr_cli_play`, `wox_mr_cli_pause`, `wox_mr_cli_next`, `wox_mr_cli_previous`) are installed into Perl via `DynaLoader::dl_load_file` and `DynaLoader::dl_install_xsub`, print JSON to stdout, flush, and `_exit`.
- Wox invokes `/usr/bin/perl -e ... <libwoxmr.dylib> <symbol>` and parses the JSON output.

Build & distribution

- Build happens on macOS via `make -C wox.core woxmr-build` (invoked automatically by `make build`, `make run`, and `make build-go-ui-smoke`).
- Build output is staged outside `go:embed` at:
  - `wox.core/.build/woxmr/libwoxmr.dylib`
- For release/app bundles, `_bundle_mac_app` copies `libwoxmr.dylib` into:
  - `Wox.app/Contents/Frameworks/libwoxmr.dylib`
  and signs it bottom-up with `--options=runtime --timestamp` before signing `Wox.app` and notarizing the DMG so Gatekeeper accepts it.
