# Attention Plugin

Attention collects notices from plugins that you can come back to later. For example, File Search can leave a notice when an update is available for its Windows indexing service. Unread items stay in Attention after Wox restarts.

![Attention showing a notice for two unread GitHub notifications](/images/system-plugin-attention.png)

## Open Attention

- Type `attention` in Wox to see unread items first, followed by read items. Add a search term after `attention` to filter by title, description, or source plugin.
- When the unread count appears next to the query box, click it or press `Cmd+U` on macOS or `Ctrl+U` on Windows and Linux.

## Handle an Item

If the source plugin syncs read status, notifications you read on the web move to the read list the next time the plugin syncs. Wox updates the unread count without running the item's **Open** action.

If an item offers **Open**, it takes you to a related query or the source plugin's settings and marks the item as read. To change the read status directly, open the [Action Panel](../../usage/action-panel.md) and choose **Mark as read** or **Mark as unread**.
