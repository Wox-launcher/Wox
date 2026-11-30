# Feedback Plugin

Feedback exports diagnostics, reviews crash reports, clears logs, and opens GitHub issues or feature requests.

![The Feedback plugin](/images/guide/plugin_feedback.jpg)

## Quick Start

```text
feedback
```

After reproducing the issue, choose **Submit a GitHub bug**. Wox opens the issue form and reveals a new `wox-feedback-*.zip` on your device. Open its `summary.json` to review the platform and build, host status, rendering mode and query timing metrics. After bookmark indexing completes, the summary also shows the number of entries read from each source before deduplication and the types of indexing errors. Built-in plugins can be identified in the summary. Third-party timings are anonymous. Attaching the ZIP to the public issue is optional.

For a crash, run `feedback crash` and choose the GitHub action on the affected event. The attachment contains the selected crash’s release, time, exit code, recognized signal and process duration when available. The separate private package may contain raw logs and process memory. Keep this package local or share it privately if needed.
