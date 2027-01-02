# Query History Plugin

Query History reruns recent successful queries. The trigger is `h`.

![The Query History plugin](/images/guide/plugin_history.png)

## Quick Start

```text
h
h invoice
```

Both the full list and filtered searches show up to 100 matches, newest first. As in Clipboard, **Today** covers the last 24 hours, **Yesterday** covers the previous 24 hours, and **History** contains older queries.

Once a plugin returns a result, Wox saves your query if you leave the input unchanged for 800 ms. This works for built-in and third-party plugins without running an action. Running an action saves the query immediately.

Empty input, searches with no results, and searches within Query History are skipped. Select a history item to run that query again.

## Delete history

- Select a query and choose **Delete This Entry** or press `⌘D` on macOS or `Ctrl+D` on Windows and Linux. This deletes the selected entry immediately.
- Choose **Clear All Query History…** from the Actions panel to remove every saved query, including those outside the current filter or the 100 displayed matches. Press `⌘Enter` on macOS or `Ctrl+Enter` on Windows and Linux to confirm. The dialog initially focuses **Cancel**. Press `Esc` to dismiss it.
