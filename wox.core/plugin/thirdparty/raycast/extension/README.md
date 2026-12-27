# Local Raycast extensions

Wox runs locally built CommonJS commands through its existing Node resolver, plugin manager, native forms and launcher results. The compatibility layer has no store, menu bar or interval scheduler. A local extension runs with the user's Node permissions. Import only trusted code.

`getApplications()` uses Wox's indexed desktop applications, including macOS bundle identifiers. Concurrent lookups share an in-flight request. On macOS, `getDefaultApplication(target)` resolves a file or URL through Launch Services without opening it. Enumerating all handlers for a specific file is unavailable.

## Import and run

1. Build the hosts with `make host`. For runtime development use `make -C wox.core/plugin/thirdparty/raycast/extension/runtime build` and restart Wox to extract the updated bundle.
2. Keep the local extension directory, its manifest, compiled command files, assets and dependencies available. The backup contains references to those files. Wox never runs an npm installer or build script during import.
3. In the onboarding migration wizard, select Raycast and unlock the backup. The preview joins the backup UUID to the local manifest, verifies identity and platform, and lists commands that need setup or were skipped. It also flags potentially missing external packages. Static checks cannot prove runtime compatibility.
4. Choose extensions and optionally their aliases and shortcuts. A binding depends on successful activation. Wox looks up the current command and trigger again before writing and preserves conflicting user assignments.
5. With one command, enter `example search text`. With multiple commands, enter `example list search text`. When the default is already taken, Wox tries `rc-example` and then `rc-example-2`, keeping the extension identity and any user-defined triggers intact. The plugin's current trigger replaces `example` if the user changed it. Delete the command to return to discovery. Clear the input to leave the plugin.
6. Confirm required preferences in Save and Continue. Imported values skip this step. Required dropdowns without a valid default suggest the first choice for confirmation. Edit remaining preferences in plugin settings.
7. Single text arguments use the search box. Optional text in a view goes to live search without submitting a launch argument. A view with optional text and an optional dropdown also opens directly. Other structured arguments use the existing action form. Selecting a headless command in discovery fills the query before the user runs it.

An unavailable entry, disabled command, interval, unsupported command mode or invalid local field excludes that command. Invalid identities, duplicate commands, unsafe files and unsupported extension-wide preferences can prevent installation. An extension with no usable commands is shown as unavailable. The installer validates the staged directory, rejects links and special files, and limits copies to 20,000 files and 256 MiB. It can roll back the code and preference transaction together.

## Icon mapping

`runtime/src/icons.json` maps the Icon keys of @raycast/api 2.18.1 to pairs of serialized SDK values and Wox catalog names. Keep deprecated aliases on the same mapping. Add reusable geometry to `common/icons` and run the host and extension tests when updating the table. The catalog uses Wox artwork and adapted Lucide symbols (see `cmd/licensecatalog/notices/lucide.txt`), so related glyphs can share a visual equivalent. Unknown row symbols use the extension icon.

The host resolves the nine built-in colors and CSS values for the current appearance. Use a dynamic color with `adjustContrast: false` for exact swatches. Wox uses its own foreground palette and tail styling. Explicit tints use the alpha of static bitmaps and opt-in theme paints in SVG. Animated rasters and fixed SVG artwork retain their original colors. Detail metadata uses the existing Markdown preview.

## Interaction

| Raycast feature | Wox behavior |
| --- | --- |
| List and Grid | Results, sections, grid layout, ordered accessories, selection callbacks and Wox fuzzy matching for local filtering |
| Icons and colors | Built-in symbols, light/dark image sources, local and remote images, emoji, file icons, CSS colors, dynamic contrast and colored accessories |
| Dropdown | Single-choice refinement with a conflict-checked shortcut, section labels, option search, defaults and optional persistence |
| Pagination | Load near the measured end of a list or grid, once per input generation and item count. A manual action retries failed or stalled pages |
| Detail | Markdown preview and metadata |
| EmptyView | Empty-state icon and actions with root panel fallback. Slow views show a loading state and refresh the same session when rows arrive |
| ActionPanel | Row actions take precedence over page actions. Sections and submenus share Wox's flat panel |
| Form | Enter the native action form on arrival. Edit text, passwords, multiline text, checkboxes or dropdowns. Validation can return focus to an invalid field |
| Navigation | Keyed React pages retain component state. Back, Escape and pop restore the prior page. Only the top page supplies handlers |
| Copy and paste | Text, numbers and text-bearing objects. Completion callbacks follow host success. Paste checks the recorded window before using Wox's focus restoration |
| Open and reveal | Default application, explicit application or native file picker. An invalid explicit application fails without opening the default |
| Selection | Prefer the query snapshot. Targeted reads require a matching window. Finder paths and macOS text lookup require Accessibility access |
| macOS permissions | Recognized access errors provide a shortcut to Privacy & Security. A missing database can also reflect absent data, so retry remains available |
| Alerts | The invoking row shows confirmation and cancellation actions. Leaving, changing the query, or unloading cancels the prompt. Remembered choices are unsupported |

macOS supports concealed and transient text. Windows uses the clipboard monitor exclusion marker. Unsupported privacy modes and history offsets fail explicitly. Desktop capabilities vary with permissions and active window support. A missing selection never falls back to the launcher's editor.

## Runtime and data

The Go host owns installation, preferences, lifecycle and one view process per launcher window. The runtime owns React and emits Wox result snapshots and optional control metadata over the existing JSON Lines connection. Wox attaches internal callbacks to the query layout. They never enter the public SDK wire format. Go publishes stable row updates through `UpdateResult` and structural changes through `RefreshQuery`. New input invalidates late renders. Unload closes pending callbacks, OAuth listeners and command processes.

The runtime handles common legacy aliases, classic and automatic JSX, async functions and bundled utilities. Supply `@raycast/utils` with the extension. Only implemented underlying capabilities are available. Unsupported optional actions report errors at invocation. Unsupported input fields prevent incomplete submissions. Restarting a failed view starts a new command without replaying its last action.

`launchCommand` resolves installed commands by owner and extension. It carries arguments, launch context, type and fallback text. Background launches require a no-view command. Explicit launches get fresh identities and recursive chains are rejected. A command opening a matching `raycast://extensions/…` link must obtain confirmation. Unknown routes retain their OS handler. The Wox plugin deep link accepts a command name for discovery. Wox does not take ownership of the Raycast URL scheme.

| Data | Lifetime and migration |
| --- | --- |
| Preferences | Explicit backed-up fields and supported platform defaults are validated against the local manifest. Existing overrides win. Password fields and device paths use local-only Wox settings. The local database still holds these values in plaintext |
| LocalStorage | Local-only Wox settings, serialized across commands in an extension, limited to 2 MiB of encoded JSON |
| Cache | Per-extension and per-namespace cache files. Writers lock and reread before atomic replacement. Capacity defaults to 10 MiB with least-recently-used eviction. The host signals other commands of the extension to reread the namespace. Subscribers deduplicate by commit version. Rapid remote changes may coalesce |
| supportPath | Durable `plugin-data/<id>/support`. An ordered migration copies ordinary files from the former cache location, skips recognized cache files, preserves existing edits and retains originals for rollback. Uninstall with settings retained keeps support files |
| OAuth | Provider-scoped tokens use the OS credential store. Login state, Raycast LocalStorage and private application databases are not imported |

Constructing a PKCE client does not start login. Reading absent tokens returns `undefined`. Wox supports an explicit `OAuth.RedirectMethod.Loopback` for clients registered to accept a dynamic `http://127.0.0.1:<port>/callback` redirect. The authorization endpoint must use HTTPS. The listener checks the callback path and state, accepts a single response and expires after three minutes. The extension exchanges the returned code and refreshes its tokens.

Other redirect methods are recognized for compatibility only. Foreground views offer a masked action for a provider-issued access token. Saving restarts the command so it can read the token. Supply tokens only to trusted extensions. Wox does not import sessions, register third-party URL schemes, substitute client IDs, or route authorization through Raycast. A manual token must match the extension's format and scopes. Wox cannot renew it automatically. Removing tokens clears local credentials only.

See the Raycast [manifest](https://developers.raycast.com/information/manifest), [command](https://developers.raycast.com/api-reference/command), [OAuth](https://developers.raycast.com/api-reference/oauth) and [cache](https://developers.raycast.com/api-reference/cache) contracts and [RFC 8252 §7.3](https://www.rfc-editor.org/rfc/rfc8252#section-7.3).

## Verification

```sh
make -C wox.core/plugin/thirdparty/raycast/extension/runtime test
cd wox.core
go test -tags sqlite_fts5 ./plugin/thirdparty/raycast/... ./plugin/thirdparty/migrate ./migration ./ui/launcher
```

The repository-owned `testdata/example` and synthetic fixtures exercise Node processes, query events, asynchronous views, forms, credential storage contracts and loopback callbacks. The isolated installation test runs an import, checks rollback on a failed preference write, replaces a running command and uninstalls it. Process tests require Node and the built host bundle. Tests for desktop operations use synthetic inputs and do not establish live provider or cross-platform compatibility.
