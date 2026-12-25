# Cross-plugin result actions

A bookmark plugin can publish a URL once. Any enabled plugin can then offer an action for that URL, such as copying its hostname. Clipboard, Browser Bookmark, File Search, Folder, QuickJump and Screenshot already publish typed payloads. Shell and Notes are examples of consumers.

## Choose the entry point

| User or caller intent | Plugin API |
| --- | --- |
| Run the primary operation on a row your plugin returns | Add a native action to `Result.Actions` / `Result.actions`. |
| Offer an operation in the Action Panel of other plugins' rows | Call `RegisterResultAction` / `register_result_action` during initialization. |
| Handle text selected in another app or files dropped onto Wox | Declare `querySelection` and handle the selection in `query`. |
| Let another plugin invoke an operation programmatically | Register a [Plugin Tool](plugin_tools.md). |

A plugin can support several entry points and share the underlying operation. For example, Notes accepts selected text directly and also registers “Save to Notes” for Clipboard results. Wox skips cross-plugin matching for selection queries and the consumer's own rows.

## Publish a result

Return an ordered list in `Payloads` (Python `payloads`) containing the subjects a user can act on. For example, a clipboard row can publish both its full text and a parsed URL. Keep the payload on the result returned by an MRU restore as well. Use full values even when the row title is shortened for display.

| Type | Node.js fields | Python fields |
| --- | --- | --- |
| `text` | `Text` | `text` |
| `url` | `URL` | `url` |
| `file`, `directory` | `Path` | `path` |
| `files` | Nonempty `Paths` list | Nonempty `paths` list |
| `image` | Local `Path`, remote `URL`, or both | `path`, `url`, or both |
| `custom` | `CustomType`, optional JSON object `Data` | `custom_type`, optional `data` dictionary |

Supply a nonempty value for the subject. Use absolute local paths for filesystem items and a stable custom type name agreed on with consumers. Any payload can include a suggested `Title` / `title` or JSON metadata. Publish only what the consumer needs to carry out the action.

When a live subject changes, patch your own result with `UpdateResult` / `update_result`. Omitting the payload field retains its current value. An empty list clears its typed subjects. Wox rematches the row. `GetUpdatableResult` / `get_updatable_result` returns the producer's editable actions, so only send native actions in an action update.

## Match and invoke

Give each descriptor a stable `Id` within your plugin, a display `Name`, and a `Matcher`. IDs can contain letters, digits, underscores, periods and hyphens, and start with a letter, digit or underscore. Re-registering an ID replaces its descriptor and callback. Withdrawing it with `UnregisterResultAction` / `unregister_result_action` is idempotent. Wox clears registrations when a plugin unloads, including during a reload.

- `Types` lists standard subject types. `CustomTypes` lists accepted custom names. Declaring `custom` in `Types` also requires `CustomTypes`.
- `FileExtensions` filters `file` and every path in `files`. Both `"md"` and `".md"` match case-insensitively. `URLSchemes` filters `url` case-insensitively. Pair a filter with the subject type it applies to.
- `SourcePluginIds` restricts matches to the listed producer IDs. Used alone, it also matches rows without payloads and delivers an empty `custom` subject with the source plugin ID and row title.
- The first matching exact subject wins. If none matches, a local image can supply a file or single-element file list, a file can supply a single-element file list, and a URL can supply its text. A `.png` file alone matches file consumers. A remote-only image matches image consumers. Each registration appears at most once per row.

The default action type is `execute` with a `Handler` / `handler`. For `form`, declare one or more `Form` / `form` fields and supply `OnSubmit` / `on_submit`. The submitting callback gets a string value per field key in `Values` / `values`. Check the registration result's `Success` and `ErrMsg` (Python `success` and `err_msg`).

Core matches descriptors locally during queries. Only execution or form submission delivers the one matched payload and `Source.PluginId` and `Source.Title` (Python `source.plugin_id` and `source.title`). The consumer can use its callback context to copy, open its own window, show a Toast or change the query. The producer retains ownership of its result ID and editable row.

## Action Panel behavior

Wox lists matching actions between native and system actions. It adds the consumer's logo as the trailing icon and its name as a search alias. Set the descriptor's optional `Icon` to a [bundled monochrome verb](icons.md#bundled-action-verbs) for both execute and form actions. Wox defaults to the lightning glyph when omitted. For example, a note consumer can use `edit.svg` for Save to Notes and leave the only colored logo on the right. The consumer owns this choice, including for WASM manifest actions. Use `SearchAliases` for additional terms and `PreventHideAfterAction` to keep the launcher open. The consumer's catalog supplies translations for the action name and form fields. Enter and shortcut assignments belong to native actions.

Users can disable a consumer's actions in its plugin settings with the built-in `AllowActionInjection` switch. Wox ranks the group by use count and recency for the source, then global use count and plugin/action names. This usage history stays on the device.

## Examples and verification

- [Node.js producer and execute callback](sdk_nodejs.md#cross-plugin-result-actions)
- [Python producer and form callback](sdk_python.md#cross-plugin-result-actions)

The same APIs serve packaged and single-file SDK plugins. For an optional integration on older hosts, feature-detect the registration method in `init` (`typeof api.RegisterResultAction === "function"` or `callable(getattr(api, "register_result_action", None))`). In Python, import the new SDK models inside that supported path if the plugin must also load with older SDKs.

Verify with separate producer and consumer plugins. Open the panel on a matching result, search for the consumer's name, then execute or submit and check the received subject. Try an unmatched result, an MRU restore if supported, and an update that clears the payloads. Toggle the consumer's setting and confirm its matching actions disappear and return.
