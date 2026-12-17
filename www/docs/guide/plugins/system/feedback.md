# Feedback Plugin

Feedback exports diagnostics, reviews crash reports, clears logs, and opens GitHub issues or feature requests.

![The Feedback plugin](/images/guide/plugin_feedback.jpg)

## Quick Start

```text
feedback
```

After reproducing the issue, choose **Submit a GitHub bug**. Wox opens the issue form and reveals a new `wox-feedback-*.zip` on your device. Open its `summary.json` to review the platform and coarse build, host status, rendering mode and query timing metrics. After bookmark indexing completes, the summary also shows the number of entries read from each source before deduplication and the types of indexing errors. Built-in plugins can be identified in the summary. Third-party timings are anonymous. Attaching the ZIP to the public issue is optional.

For a crash, run `feedback crash` and choose the GitHub action on the affected event. Wox prefills the issue title and description with a crash fingerprint and a short sanitized stack summary, and generates an attachment containing the selected crash’s release, time, exit code, recognized signal, process duration, debug mode flag, and sanitized stack trace (function names, relative source files/basenames, and line numbers without local paths, argument values, or arbitrary panic messages) when available. The separate private package (`wox-crash-*.zip`) stays local and may contain active session logs and process memory — keep it on your device and do not upload it to public GitHub issues unless explicitly requested through a private channel.

## Troubleshooting & Privacy Actions

- **Clear logs**: Clears active and historical local logs (including `wox.log`, rotated logs, `crash.log`, `supervisor.log`, `log/hosts/*.log`, and supervisor breadcrumbs) for privacy or before reproducing a clean issue.
- **Enable debug mode and restart**: Starts a session-only diagnostic mode without changing saved settings. While active, Wox enables `DEBUG` logging (capturing third-party plugin log output and child process output) and, on Windows, enables full-memory crash and hang dumps. Quit and reopen Wox normally to exit debug mode.
- **Restart Wox with no third-party plugins**: Temporarily isolates built-in plugins to rule out third-party plugin issues without changing your plugin settings.

For a complete inventory of local logs, diagnostic packages, and retention rules, see [DATA_AND_PRIVACY.md](https://github.com/Wox-launcher/Wox/blob/master/DATA_AND_PRIVACY.md).
