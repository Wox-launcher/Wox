# WoxView JSON protocol

WoxView renders a versioned JSON tree with Wox widgets. It is independent of a
particular plugin language or React. Plugin windows accept the serialized tree as
`WindowContent{Type: "woxview", Data: json}`. `Content.Update` replaces the tree
without replacing the document; `Content.Set` replaces the document and its state.
The window must be focusable and activated for keyboard input. Window content is
WoxView-only; use `text` and `markdown` nodes to display those formats.

### Settings dialogs

Wox 2.5.5 and later can open a WoxView as a modal in Settings. Declare a static entry in
`plugin.json`. Existing `dynamic` placeholders still resolve to individual fields.

```json
{
  "MinWoxVersion": "2.5.5",
  "SettingDefinitions": [
    {
      "Type": "woxview",
      "Value": {
        "Key": "catalog",
        "Label": "i18n:catalog",
        "ActionLabel": "i18n:manage",
        "Size": "medium",
        "Tooltip": "i18n:catalog_hint"
      }
    }
  ]
}
```

`Key` identifies the registered page. `Label` supplies the row and dialog title.
Both are required. `Tooltip` and `ActionLabel` are optional. The latter defaults
to the localized Open action. The entry contributes no value to the settings
form. Use separate keys for explicit plugin writes.

Omit `Size` for `medium`. The preferred panel widths in logical units are
`small` (440), `medium` (640) and `large` (880). Wox keeps the panel inside
the window with 20 units of clearance on each side. Height follows the content
up to 85% of the window height. Only the body scrolls. Esc or the title bar's
close button dismisses the dialog and preserves the underlying settings form,
including its scroll position.

Register during initialization and check the result. Each visit has its own
document and callbacks. For example, a Node.js plugin can subscribe to a
plugin-owned catalog whose `subscribe` returns an unsubscribe function.

```ts
const result = await api.RegisterSettingPage(ctx, {
  Key: "catalog",
  OnOpen: () => ({
    Page: createWoxView({
      render: () => Column({ children: [
        Text({ text: catalog.status }),
        Button({ label: "Refresh", onPress: () => catalog.refresh() })
      ] }),
      onError: reportError
    }).asSettingPage({
      onMount: session => catalog.subscribe(() => session.invalidate())
    })
  })
})
if (!result.Success) throw new Error(result.ErrMsg)
```

Node.js also accepts `Page: { render, onError, onMount }` for a host-created
session. In Python use `register_setting_page`, `OpenSettingPageResult` and
`create_wox_view(...).as_setting_page(on_mount=...)`. Unregister a factory to
retire its visits before plugin unload.

Go and Rust factories return a serialized version-1 tree. Wait for the
`ready` event before publishing changes. Send a complete tree for the visit's
`DocumentID` with an increasing `Sequence` starting at 2. Only commit new
handlers when the update succeeds. Wox rejects stale or closed documents.
Leaving disposes the view and its subscriptions. Keep long-running operations
in plugin state and read their current status on the next open.

WASM calls are serialized. Use the existing Core `start_download`,
`get_download_status` and `cancel_download` APIs and return from the handler
promptly. The normal download limits still apply. A keep-alive lease delays
idle shutdown and does not run guest code in the background.

### Built-in Go artwork

A host can pass a fresh Go node tree to `NewDecoration`. It shares validation
and compilation with `ParseDecoration` and takes ownership of the tree.
Use `MemoryImage(img)` as the source of an `ImageProps` or `SpriteProps`
to bind an immutable image or atlas already owned by the application.
The host owns the texture budget. This source is only available in Go
decorations and adds no image types to the wire protocol.

For a document owned by a single playback, call `Replace(root)` on the UI
thread between paints when the artwork changes. Failed validation leaves
the mounted tree intact. Use `Seek(elapsed)` for a synchronized surface
whose playhead is advanced by another clock. This holds the pose until
the next seek and suppresses independent ticks and native composition.
Replacing the tree resumes normal playback. Keep shared documents immutable.

Built-in artwork can bind individual properties to the decoration clock.
These helpers are available to Go decorations only. They add no JSON fields
or SDK types. Bindings run on the painting thread and must leave application
state unchanged. Use one binding per actor and keep shared poses local to
one playback.

- Use a regular `sprite` with a `SpriteClip` for a looping atlas animation.
  `SampledSprite` adds moving bounds and an optional reveal clip in logical
  coordinates. Empty bounds hide the actor. The clip selects a portion of
  the original cell without stretching it. A selected atlas clip supplies
  the frame, otherwise the pose supplies it. Use a parent for transforms.
- `SampledLabel` takes one already translated, measured line. Its pose
  supplies logical bounds, optional clipping and color. For example, two
  labels on a moving gauge can track the same marker.
- `SampledParticles` binds one immutable atlas with rows for variants and
  columns for increasing opacity. The provided emitter is scoped to the
  sample. `Emit` places a particle by logical center and radius. `Trail`
  samples earlier points on a curved path with optional gravity.
  `DriftingParticles` loops a field of individual particles with optional
  sway, spin, horizontal travel, fading and a live opacity multiplier.
  This can animate both falling flakes and rotating leaves.

These nodes retain layout and sample on the host. A held document uses
the same clock for all its descendants and requests no additional frames.

### Window title bar

For an application window, place `window-titlebar` at the root or as the first child
of the root `column`. Wox reserves space for the platform window controls and
uses empty header space for dragging and double-click zoom when enabled. The
`title` follows display translation and can change on each tree update. Up to
two optional children provide leading and trailing action slots, in that order.
Give each action slot an explicit `style.width` in logical units. For trailing
actions alone, use an empty `spacer` as the first child.

A project inspector can use just a title:

```json
{"type":"window-titlebar","props":{"title":"Project inspector"}}
```

A two-pane editor can put its navigation toggle and document actions in the header:

```json
{"type":"window-titlebar","props":{"title":"Release checklist"},"children":[
  {"type":"icon-button","props":{"label":"Sidebar","icon":"control.sidebar","onPress":{"$handler":"sidebar"},"style":{"width":32}}},
  {"type":"icon-button","props":{"label":"Actions","icon":"control.menu","style":{"width":32},"menuOnPress":true,
    "contextMenu":[{"label":"Export","onPress":{"$handler":"export"}}]}}
]}
```

### Dragging between nodes

A keyed node with `props.dragType` is a drag source. A destination in the same
document can set `props.dropTarget` with `accept` rules and an `onDrop` handler.
For example, a board column can accept tasks anywhere within it:

```json
{"type":"column","key":"done","props":{"dropTarget":{"accept":[{"type":"task"}],"onDrop":{"$handler":"move-task"}}}}
```

To reorder tabs, each tab can be both a source and a destination:

```json
{"type":"button","key":"overview","props":{"label":"Overview","dragType":"tab","dropTarget":{"horizontal":true,"accept":[{"type":"tab","positions":["before","after"]}],"onDrop":{"$handler":"move-tab"}}}}
```

Positions are `before`, `inside` (the default), and `after`. Wox shows the
proposed insertion line or destination border during a drag. On release, the
destination receives `Args: [sourceKey, position]` and its own `Key`. Use
document-wide unique source keys when the same type appears under multiple
parents. An ordinary click still runs the source's press action.

Set `dragAutoScroll: true` on a scroll container to scroll its own axis while
dragging near either edge. A drop target with `onHoverInside` receives the
source key once after a 600 ms dwell over an accepted inside position. For
example, a file browser can open a folder and a task board can expand a lane.
Moving to another target or insertion position starts a fresh dwell interval.
A scroll node can restore its logical offset on mount with `initialOffset`. Its
optional `onOffsetChange` receives the current offset in the same units.

### Editing Markdown

Use `markdown-editor` in a focusable plugin window. Its value is the initial Markdown
string. A structured `document` can be supplied instead to retain block IDs, Unicode
style spans, tables, tasks and image references. Keep the node key and `revision`
stable across unrelated tree updates, and avoid resending large unchanged `value` or
`document` payloads on unrelated `Content.Update` calls while `revision` is unchanged.
Increment `revision` to replace the content and reset local history. `sourceMode` selects
the initial representation, `readOnly` disables editing actions and mutations, and
`showToolbar` defaults to true. `onChange` receives the Markdown string followed by
the structured document, and `changeDebounce` (0–60000 ms, default 0) coalesces
projection and delivery to the trailing edge. `onLinkPress` receives the link target. Window close
events include final edits in `Data.Editors`, with `Key`, `Markdown`, and `Document`
for each changed editor with an onChange handler.

`contentPadding` sets the inner text insets. `edgeFade` sets the length of the
vertical scroll-edge fade in logical units and defaults to zero. `toolbarAlign`
accepts `start` (default), `center` or `end`; narrower viewports scroll the
actions horizontally. Set `showSourceToggle: false` to put source switching in
an external menu while keeping the formatting actions visible.

Set `zoom` to restore the editor scale (0.75–2, default 1). When `zoom` or
`onZoomChange` is provided, Ctrl/Cmd with +, − or 0 adjusts or resets the
scale in either representation. The callback receives the resulting number
for persistence. Applying a saved scale preserves selection and undo history. Set
`showCharacterCount: true` to show a localized count in the toolbar when it
fits alongside the formatting buttons.

A README editor can start with this tree:

```json
{"version":1,"root":{"type":"markdown-editor","key":"readme","props":{"value":"# README","sourceMode":true,"onChange":{"$handler":"save"}}}}
```

To handle plugin-specific link schemes (such as `notebook-wiki:`), declare `customLinkSchemes` alongside `onLinkPress`. Only explicitly allowlisted custom schemes are styled and dispatched to `onLinkPress`; unlisted schemes and dangerous schemes are rejected.

Both `markdown` and `markdown-editor` accept `linkStyles` to customize paint-only link appearance (`color`, `fontWeight`, `fontFamily`, `italic`, `underline`, `backgroundColor`, `borderColor`, `borderWidth`, `borderRadius`) and clickability (`interactive: false` renders a styled non-clickable span). Every custom scheme in `linkStyles` must still be listed in `customLinkSchemes`. Colors reuse WoxView `$token` and `{light, dark}` adaptive colors.

For example, a note plugin can style wikilinks, tags, and highlights:

```json
{
  "type": "markdown",
  "props": {
    "content": "See [Architecture](notebook-wiki:Arch), [#wasm](notebook-tag:wasm), and [key point](notebook-mark:key).",
    "customLinkSchemes": ["notebook-wiki", "notebook-tag", "notebook-mark"],
    "linkStyles": [
      { "scheme": "notebook-wiki", "style": { "color": "$accent", "underline": false } },
      { "scheme": "notebook-tag", "style": { "color": "$accent", "backgroundColor": { "light": "#3b82f61f", "dark": "#60a5fa2e" }, "borderColor": "$border", "borderWidth": 1, "borderRadius": "$radiusSm", "underline": false } },
      { "scheme": "notebook-mark", "interactive": false, "style": { "backgroundColor": { "light": "#facc1555", "dark": "#eab30840" }, "borderRadius": 3, "underline": false } }
    ],
    "onLinkPress": { "$handler": "openLink" }
  }
}
```

An issue tracker plugin can reuse the same contract for ticket badges and mentions:

```json
{
  "type": "markdown-editor",
  "key": "comment",
  "props": {
    "value": "Linked [WOX-42](issue:WOX-42) and [@alice](mention:alice).",
    "customLinkSchemes": ["issue", "mention"],
    "linkStyles": [
      { "scheme": "issue", "style": { "color": "$warningText", "backgroundColor": "$surface", "borderColor": "$border", "borderWidth": 1, "fontFamily": "monospace", "underline": false } },
      { "scheme": "mention", "style": { "color": "$accent", "fontWeight": "semibold", "underline": false } }
    ],
    "onLinkPress": { "$handler": "openEntity" }
  }
}
```

### Custom block slots

Both `markdown` and `markdown-editor` accept optional direct `children` where every child has a unique non-empty `key` (nesting `markdown-editor` inside `markdown-editor` is rejected; nesting `markdown` inside a custom slot is allowed). Reference a slot in Markdown using a fenced code block whose info string is `wox-block:<key>`. The fence body is optional `fallbackText`.

Custom block parsing is only enabled when the node supplies `children` (or the editor receives a structured `document` containing a `type: "custom"` block), so ordinary documents containing example fences render as normal code blocks.

In `markdown-editor`, custom blocks follow explicit structural semantics:
- **Character count**: `fallbackText` contributes visible non-whitespace characters.
- **Select all / copy**: `SelectEntireDocument` includes custom blocks; `ToMarkdown` exports the `wox-block:<key>` fence losslessly with dynamic backtick fence length.
- **Find**: `Cmd/Ctrl+F` searches `fallbackText` and reveals the matching custom block.
- **Source mode**: toggling to source mode lets users edit the `wox-block:<key>` fence and `fallbackText`; toggling back preserves the custom block.
- **Missing slots**: when no child matches `key`, a degraded fallback card displays `fallbackText` (or `[key]`) and can be focused, deleted with `Backspace`/`Delete` or its delete button, and restored with undo.
- **Live slot updates**: updating a keyed child (such as collapsing a callout) without incrementing `revision` preserves the editing session and re-measures heights so scroll ranges and caret overlays below the block converge automatically.

A collapsible callout card inside `markdown-editor`:

```json
{
  "type": "markdown-editor",
  "key": "note",
  "props": {
    "value": "Intro\n\n```wox-block:callout-0\n[!tip]+ Daily\nUse curves gently\n```\n\nAfter",
    "revision": 1,
    "onChange": { "$handler": "save" }
  },
  "children": [
    {
      "type": "column",
      "key": "callout-0",
      "props": { "style": { "backgroundColor": "$surface", "borderRadius": "$radiusMd", "padding": 12, "gap": 6 } },
      "children": [
        { "type": "button", "key": "toggle", "props": { "label": "Daily", "variant": "text", "onPress": { "$handler": "toggleCallout" } } },
        { "type": "markdown", "key": "body", "props": { "content": "Use curves gently" } }
      ]
    }
  ]
}
```

A read-only status summary embedding a keyed metric card:

```json
{
  "type": "markdown",
  "props": {
    "content": "## Release\n\n```wox-block:build-status\nBuild green\n```"
  },
  "children": [
    {
      "type": "row",
      "key": "build-status",
      "props": { "style": { "gap": 8, "alignItems": "center" } },
      "children": [
        { "type": "badge", "key": "state", "props": { "label": "Passing" } }
      ]
    }
  ]
}
```

The structured document format is defined by [markdowndoc.Document](../../util/markdowndoc/document.go). Its version, block IDs, styles and attachment references are also used in editor events.

For a rich-text notebook, supply `document` and set `attachmentDirectory` to
`attachments`. This one relative directory name enables file drops and clipboard
image imports under the owning plugin's durable data folder. The Markdown and JSON
representations keep attachment IDs independent of the machine's absolute paths.

To provide inline autocomplete (such as `[[` wikilinks or `#` tags), pass
`triggers` (`[{ "id": "wikilink", "prefix": "[[" }]`) and `onTriggerChange`.
When the caret enters an active trigger, `onTriggerChange` receives
`{ "active": true, "triggerId": "...", "query": "..." }` (and `{ "active": false }`
when dismissed or exited). Supply matching candidates in `completions`
(`[{ "id": "...", "label": "...", "subtitle": "...", "insertText": "...", "insertLink": { "text": "...", "url": "..." } }]`).
The editor renders a caret-anchored popover, handles `Up`/`Down`/`Enter`/`Tab`/`Esc`,
atomically replaces the trigger text while preserving undo history, and emits
`onCompletionSelect`.

Launcher results can also set `PreviewType` to `woxview` and `PreviewData` to a
serialized tree. Interactive previews need a unique `WoxViewID` and a callback
owned by the result's query. The Node `asPreview()` and Python `as_preview()`
adapters create and bind this session, dispatch events with their arguments,
and publish invalidations through `UpdateResult`. Result replacement or query
release discards the old callbacks. A query response can set `ResultPreviewWidthRatio`
to `0` for a full-width preview.

The adapters also accept show, hide and dispose hooks. Each visible period has
a cancellation signal (Node `AbortSignal`, Python `asyncio.Event`); it is
triggered before hide, and disposal hides a still-visible session first. Hooks
must arrange cleanup of plugin-owned timers and tasks, and should return promptly.

```json
{
  "version": 1,
  "root": {
    "type": "form",
    "props": { "style": { "padding": 16, "gap": 8 }, "onSubmit": { "$handler": "save" } },
    "children": [
      { "type": "text-field", "key": "title", "props": { "name": "title", "label": "Title", "onChange": { "$handler": "titleChanged" } } },
      { "type": "select", "key": "priority", "props": { "name": "priority", "label": "Priority", "value": "normal", "options": [
        { "value": "normal", "label": "Normal" }, { "value": "high", "label": "High" }
      ], "onChange": { "$handler": "priorityChanged" } } },
      { "type": "checkbox", "key": "enabled", "props": { "name": "enabled", "label": "Enabled", "value": true } },
      { "type": "submit", "key": "save", "props": { "label": "Save", "variant": "primary" } }
    ]
  }
}
```

## Tree and layout

Each node has `type`, optional `key`, optional `props`, and optional `children`.
Unknown types, fields, enum values and invalid child placement are rejected with
a path. Trees are limited to 4 MiB, 64 levels and 5,000 nodes; handler IDs are
1–128 bytes and keys at most 256 bytes. Sibling keys must be unique. Keep keys
stable across updates: identity includes parent, key and node type; unkeyed nodes
use type and position. Removal, type changes and document replacement discard
retained state. An update that fails validation leaves the previous tree intact.

`view`, `column`, `row`, `grid`, `stack`, `scroll`, `lazy-list`, and `form` accept children.
`text` accepts only direct `span` children; spans and other nodes are leaves.
View and column lay out vertically; row is horizontal. Stack
uses child `style.top`, `left`, `right`, `bottom`; opposite anchors stretch.
Scroll is vertical by default, or horizontal when `horizontal: true`.
`spacer` takes optional `size`, or expands when omitted in a flex layout.

`row.wrap: true` uses natural-size children and starts a new line when the
available logical width is exhausted. `style.gap` controls both item and line
gaps. Flex weights, expanding spacers, and main/cross-axis alignment apply to
ordinary rows; wrapped runs currently use the widget's start alignment.

`grid` requires `columns` (1-5000) and accepts `gap` (0-16384 logical units) for
both columns and rows. Each column has equal width; row height comes from its
tallest child. `style.padding` reduces the space available to cells, and
`style.alignItems` controls alignment within each row. Use `grid.gap` for grid
spacing; `style.gap` remains the flex/wrap spacing property. Supply a bounded
width, such as `style.width` when placing a grid inside a horizontal scroller.

A scroll node fills its available viewport unless `style.width` / `style.height`
is set; use `style.flex: 1` inside a column when it should take the remaining
height. Horizontal scroll lays children in a row and vertical scroll in a column.
Standalone horizontal scroll maps an ordinary wheel to its X axis. Inside another
scroller, it uses horizontal wheel/trackpad deltas and lets vertical wheel movement
reach its ancestor.

`stickToEnd` defaults to false. When enabled, initial layout starts at the trailing
edge and follows content/viewport size changes while the reader stays within one
logical unit of that edge. Scrolling away pauses following; returning to the edge
resumes it. Changing false to true explicitly moves to the current end. Switching
scroll axes resets the offset and uses the newly measured axis geometry.

`onEndReached` emits `[]` after layout when the distance to the trailing edge is
at most `endThreshold` (0-16384 logical units, default 0). It also fires for empty
or undersized content, allowing initial loading. It fires once per visit, rearming
when the reader leaves the threshold, the scroll range or direct child count
changes, or the handler ID changes. Repeated frames and identical tree updates
do not resend it. Remove the handler while loading or when there are no more
items; appending a short page can immediately request another page to fill the
viewport.

Every node accepts `props.style` (spans accept only the inline subset below).
Sizes are logical units. Layout fields are
`width`, `height`, `minWidth`, `maxWidth`, `minHeight`, `maxHeight`, `flex`,
`padding`, `margin`, `gap`, `alignItems` (`start`, `center`, `end`, `stretch`),
`alignSelf` (the same values, overriding the parent Flex alignment for this child),
and `justifyContent` (`start`, `center`, `end`, `space-between`). Padding and
margin accept a number, dimension token, or an object of `top`, `right`, `bottom`, `left`,
`horizontal`, `vertical`; explicit sides override shorthand. Decoration fields
are `backgroundColor`, `borderColor`, `borderWidth`, `borderRadius`; text fields
are `color`, `fontSize`, `fontWeight` (`regular`, `semibold`, `bold`),
`fontFamily` (`ui`, `monospace`), `italic`, `lineHeight`, `maxLines`, and
`textAlign` (`start`, `center`). Fields apply where meaningful for a component.
Colors accept `#RGB`, `#RRGGBB`, `#RRGGBBAA`, or theme tokens `$text`,
`$textSecondary`, `$accent`, `$accentText`, `$background`, `$surface`, `$border`,
`$success`, `$warning`, `$error`, `$hover`, `$selected`, `$selectedText`, `$focus`,
`$disabled`, `$link`, `$overlay`, and `$warningText`. Zero sizes use component defaults.

Dimensional values accept numbers in 0-16384 or the following tokens. The Go
contract uses `Size{Value: n}` or `Size{Token: SizeSpace2}`; JSON keeps numbers and
strings, including when the document is serialized again.

| Token | Normal-density logical size |
| --- | --- |
| `$radiusSm`, `$radiusMd` | 4, 8 |
| `$space1`, `$space2`, `$space3`, `$space4` | 4, 8, 12, 16 |
| `$fontSm`, `$fontMd`, `$fontLg`, `$fontTitle` | 12, 13, 16, 22 |

Tokens apply to style dimensions, anchors, gaps, padding/margin sides, borders,
font size and line height, as well as `grid.gap`, `spacer.size`,
`scroll.endThreshold`, `lazy-list.itemHeight`, and table column `width`.
`lazy-list.itemHeight` must remain positive. Ratios, flex weights, opacity,
counts and data values remain numeric; tokens are not CSS expressions.
Explicit zero sides override padding/margin shorthand or the shared border width.

Tokens resolve on each build from `BuildProps.Theme.DensityScale`, including live
Interface size changes. Geometry uses rounded logical units; display DPI is a
separate renderer conversion. Numeric geometry retains its existing logical-unit
behavior. Font size tokens supply normal-density bases, and the owning text
widget or shared control scales them once, as it already does for numeric fonts.
Line-height tokens follow density once as well; numeric line heights preserve
the existing behavior of their text component. Resolving a token never changes
the source document or resets field values. Virtual-row commands use the current
resolved row extent, including when density changes after a command is queued.

Every color prop, including a span color, also accepts a complete light/dark pair:
`{"light":"#222","dark":"#eee"}`. Each branch accepts a literal or token; both
must be nonempty and valid, and pairs cannot nest. A scalar keeps its existing
behavior; omission, an empty string, or null uses the component fallback. Explicit
transparent literals remain transparent. The pair is selected from
`BuildProps.Theme.Dark` on every build, then its token is resolved from that same
theme. The tree and locally edited field values survive appearance changes.

`$selected`/`$selectedText` use the control selection pair; `$focus` is the focus
color, `$disabled` is disabled foreground, `$hover` is hover fill, `$link` is link
foreground, and `$overlay` is overlay fill. `$warning` is a warning badge fill
and `$warningText` its contrasting foreground. A token changes paint only; it
does not select, disable, focus, or otherwise change the node's behavior.
Plugin windows supply the current overlay appearance and Wox theme palette;
other embedders explicitly supply their surface's `ControlTheme` (Dark defaults
to false). Settings keeps its independent fixed dark palette.

Plugin-window status roles come from the optional Wox theme fields `SuccessColor`,
`WarningColor`, `WarningTextColor`, and `ErrorColor`. Unauthored values use the
theme's appearance-aware status defaults; token resolution never writes settings.

Plugin windows also emit `theme_changed` with `Data: {"Dark": bool}` and their
current `DocumentID`. It is a window event, not a node handler. Use it when image
assets need to change; colors and tokens already resolve from the current theme.
The notification covers hidden windows and same-appearance palette changes.
Creation emits only `ready`. Document replacement and close revoke stale
notifications. See the
[window event contract](../pluginwindow/README.md) for SDK payload details.
`alignSelf` applies to ordinary row/column/view/form/scroll Flex children and
combines with `flex` weights. Omission inherits the parent; `start` explicitly
opts out of a parent's stretch. Wrapped rows, grids, and stacks retain their own
layout rules. Stretch fills a bounded cross axis; an unbounded axis keeps the
child's intrinsic extent.

`aspectRatio` is an optional positive width/height ratio, at most 16384. A supplied
width derives height, or a supplied height derives width. With neither, it fits
the available width and then height; a horizontal scroller's unbounded width
instead uses its bounded height. Both explicit dimensions take precedence over
the ratio. Min/max and parent constraints remain authoritative; conflicting
constraints can prevent the preferred ratio. Fully unbounded boxes without
dimensions retain natural sizing. The ratio describes the box including padding
and excluding margin. Scroll and lazy-list use the resulting box as their viewport.

`overflow` accepts `visible` (default) or `hidden`. Hidden clips painting and input
to the node's laid-out box, before outer margin, without changing its natural
size. This is rectangular clipping; `borderRadius` still describes box chrome.
Visible overflow does not enlarge ancestor pointer bounds.

`floating: true` uses the native floating-material container treatment. It keeps
ordinary layout and sibling ordering; use a stack or a popup control to compose
an overlay. It does not create a window or move content outside ancestor clipping.

`borderTopWidth`, `borderRightWidth`, `borderBottomWidth`, and `borderLeftWidth`
are optional widths in 0-16384 logical units. An explicit zero removes that side;
other sides inherit `borderWidth` (default 0). With no side overrides, the existing
one-unit default for a supplied `borderColor` still applies. All sides use
`borderColor`, falling back to the theme border. Side borders paint inside the
rounded silhouette and above content, with horizontal edges owning corners to
avoid double alpha blending. These box properties also apply to shared leaf
controls; their existing control appearance remains the default.

### Interaction-state styles

All nodes, including inline spans, accept optional `hoverStyle`, `pressedStyle`, `focusStyle`, and
`disabledStyle` paint patches. Each patch accepts only `color`, `backgroundColor`,
`borderColor`, `borderWidth`, `borderRadius`, the four side border widths, and
`opacity`. Layout, typography, clipping and floating properties are rejected.
Colors and dimensions accept the same literal/token forms as ordinary style.
Omission/null leaves a property unchanged; explicit transparent colors and zero
opacity/borders/radius remain meaningful.

Active patches overlay the base style in hover, pressed, then focus order.
Disabled applies only its own patch, suppressing the other states, and follows
the control's existing disabled rules, including inherited form disabled and
submit availability. These properties do not themselves disable a control.
Focus tracks entry into the node's subtree. Press currently tracks primary-pointer
input, including input consumed by descendants, and cancels on release, window
leave/blur, drag handoff or removal. State updates stay in Core and emit no plugin
events unless the producer separately supplied event handlers.

Mounted state is retained by node identity. Changing/removing paint props does
not reset field values; the source tree remains immutable. Local updates dirty
cached ancestor boundaries. Patches resolve against the current theme each build.
Buttons, links, icon buttons, text/number fields, select triggers, toggles, sliders,
hotkey recorders, code blocks, tables, and tags use explicit shared-control paint
so hover defaults do not replace an authored state color. Explicit fills are
painted once even when the outer style supplies borders. Choice groups and inline
lists paint their group fill behind transparent unselected rows; selected rows
retain their selection surface and check marks. Table state borders affect the
outer frame; internal grid separators keep their existing theme and thickness.
State decorations preserve control layout, keyboard focus, and activation when
paint wrappers or the state-style props themselves are added or removed.

Inline spans share state across their measured, wrapped fragments. Empty space
between fragments does not count as a hover target. Span backgrounds and borders
follow each fragment's line box; opacity composites its glyphs and decorations
together. Fragment observers do not intercept text selection or copying, and
state remains local to the paragraph's keyed WoxView state. Removing/reordering
spans retains only live keys. A declared span action without an event delivery
callback uses its disabled patch, matching the existing link availability policy.
Native selection colors take precedence over span backgrounds, borders and text
colors so selection remains legible. Span opacity still applies to selected
glyphs; selection highlighting and keyboard focus indicators remain native UI.

`opacity` accepts 0-1, defaults to 1, and applies once to the combined paint of
the node and its descendants. Overlapping children do not accumulate the group's
alpha independently; nested groups multiply. It preserves visible overflow,
ancestor clipping, layout dimensions, retained field state, and input/focus.
At zero the subtree is not painted, but it still participates in layout and
interaction. Disable controls separately when they should not accept input.
Native popup surfaces managed outside the document subtree retain their own
appearance. Opacity changes are local rendering state, not additional RPC events.

`shadow` accepts `sm`, `md`, or `lg`; omission or the empty string means none.
These fixed outer-shadow presets use density-scaled softness and vertical offset
(2/1, 4/2, and 8/4 normal-density logical units), with a 25% black tint. The
silhouette follows `borderRadius`. Shadows do not consume layout space or expand
hit targets. They surround the border box before margin, remain visible outside
the node's own `overflow: "hidden"`, respect ancestor clipping, and participate
in group opacity. A transparent box keeps a transparent interior. This does not
open a popup or change stacking order; later siblings can paint over the shadow.

Block-node styles and timeline keyframes accept `translateX`, `translateY`,
`translateXPercent`, `translateYPercent`, `scale`, `scaleX`, `scaleY`, `flipX`,
`flipY` and `rotate`. Percentages are numeric, based on the root view's
logical width and height (zero for an unbounded axis), and add to absolute
offsets. For example, `{"translateXPercent":50,"translateX":-8}` centers a
16-unit marker starting at the left edge. Axis factors in [0,100] default
to 1 and multiply the uniform factor. A true flip reverses that axis before
rotation. Flip values step at the destination keyframe. Numeric channels
interpolate independently and omitted channels hold their previous values.
Paint transforms preserve layout. Block styles accept `transformOriginX`
and `transformOriginY` in [0, 1], each defaulting to 0.5. Zero means the left
or top border. For example, a pendulum uses `{"transformOriginY":0}` and a
bar growing from its base uses `{"transformOriginY":1,"scaleY":0.6}`.
Axis scales, mirrors and percentage offsets use host sampling in decorations.
Custom pivots work on both the retained and native paths.
Translations are signed logical units (-16384 to 16384) or dimension tokens;
numeric values do not follow Interface size, while tokens do. `scale` defaults to
1, accepts signed factors in the same numeric range, and explicit 0 collapses
paint. `rotate` is clockwise degrees, defaults to 0, and accepts -16384 to 16384.
Scale and rotation apply around the border-box pivot, excluding outer margin,
followed by translation. Nested transforms compose locally inside their parents.
They include child paint, shadow and focus chrome without changing layout, input,
scroll extents or accessibility geometry. In particular, use disabled controls to
stop input; moving or collapsing paint does not disable the original target.
Ancestor clips remain fixed and transformed clips retain their exact silhouette.
Inline span styles and interaction-state patches do not accept transform fields.

Nodes can declare implicit transitions, driven entirely by Core:

```json
"transition": {
  "properties": ["opacity", "backgroundColor", "width", "height", "translateX", "translateY", "scale"],
  "duration": 200,
  "curve": "easeInOut"
}
```

`properties` is a nonempty, unique subset of these seven names. Duration defaults
to 200 milliseconds, accepts 0 through 60000, and explicit 0 applies immediately.
Curves are `linear`, `easeOutBack`, and `easeInOut` (the default cubic curve).
The first mount starts at the target; subsequent changes with the same node
identity interpolate from the current sample, including mid-flight retargets.
Changing the key or removing and later remounting a node starts a fresh timeline.
Removing the transition cancels it. Timing changes apply to the next target
change. A new View never inherits another View's timelines in the same Host.

Transitions consume the effective local hover/press/focus/disabled style, resolve
theme colors and dimension tokens before sampling, and leave the document
immutable. RGBA channels interpolate independently. Back-curve overshoot is
clamped for opacity/color channels and kept positive for explicit dimensions.
Numeric dimensions remain logical units; tokens follow Interface size. Width and
height interpolate between explicit positive sizes; zero/omitted natural sizes
snap and reset their channel. Parent layout constraints still apply. Transforms
retain their paint-only semantics throughout the transition.

Inline spans support `opacity` and `backgroundColor` transitions through their
state styles. All wrapped fragments share one timeline, including selectable
text; selection retains its native foreground and highlight.

Shared controls resolve their own native background before interpolation, including
hover, selection, disabled state and theme changes. When `backgroundColor` is in
the transition, an authored fill targets that control's surface; omitting it
returns smoothly to the control-owned fill. Transparent input defaults remain
transparent. Outer decoration does not composite the same fill a second time.
Table headers and bodies retain their different native fills; choice groups keep
selected rows distinct.

All nodes, including spans, accept `enter: "fade"`, `enter: "slideUp"`, or
`enter: "scale"`. The object spelling adds timing:

```json
"enter": {"type": "slideUp", "duration": 200}
```

Duration defaults to 200 milliseconds and accepts 0 through 60000; zero displays
the target immediately. Entry uses the Core ease-in-out cubic curve. All three
presets fade from zero to the effective opacity. `slideUp` also moves upward from
12 density-scaled logical units below the target. `scale` starts at 95% of the
effective scale. Existing transforms and opacity compose with this temporary
pose, after implicit transitions and before loop presets. Layout, focus and hit
geometry stay at their target positions, even while paint is transparent.

Only the first mount starts an entry. Echoing or changing its declaration on an
already-mounted key does not restart or retime it; remove/reinsert the node or
change its key to replay. Removing `enter` cancels it immediately. Adding it to
an already-mounted node does not start an animation. Lazy-list rows enter when
mounted in the visible viewport. Inline fragments share one timeline and retain
the paragraph clip and selection behavior.

`exit` accepts the same shorthand/object presets and timing as `enter`:

```json
"exit": {"type": "fade", "duration": 200}
```

When a node disappears from the tree, View retains its last painted commands and
immutable images until the exit finishes. The removed control immediately leaves
layout, focus and interaction; its snapshot paints above current content without
intercepting input. Event capabilities are revoked when the tree changes, even if
another live node uses the same handler ID. Old callbacks cannot become valid
again when a key is reinserted.

`fade` reduces the snapshot's existing opacity to zero. `slideUp` also moves it
upward by 12 density-scaled logical units; `scale` shrinks it to 95% around its
captured paint bounds. Clips, internal ancestor opacity and the current pose of
entry/loop/transition animations are frozen in the snapshot. Display scaling and
the embedding surface's outer clip/transform remain live. Inline fragments share
one exit clock and composite together in their original order, including the
editor's selection background. Scale uses their combined paint bounds. Removed
nodes form foreground layers ordered by removal batch and first capture. Backdrop materials use their
recorded style and the renderer's current backdrop.

If an exiting parent already contains a removed child, that child's separate exit
is suppressed. Reintroducing the same node identity cancels its previous exit.
Deleting another node does not restart existing exits. Only nodes painted in the
last frame have snapshots: deleting an unmounted lazy-list row or a fully hidden
subtree cannot resurrect earlier visible content. Zero duration skips capture;
removing `exit` from a live node disables its future exit. Document replacement,
namespace changes and View unmount release pending snapshots immediately.

All nodes, including spans, support one looping preset:

```json
"animation": {"type": "pulse", "duration": 1200}
```

`type` is required and accepts `pulse`, `spin`, or `shimmer`. Duration defaults to
1200 milliseconds and accepts 1 through 60000. Remove `animation` (or set it to
null) to stop immediately. No keyframes or per-frame plugin events are exposed.

- `pulse` smoothly multiplies the effective opacity from 1 down to 0.65 and back.
- `spin` adds one clockwise revolution per period to the effective rotation,
  around the same border-box pivot used by static transforms.
- `shimmer` sweeps a soft neutral band across the border box, excluding margin.
  It uses a dark band in light appearance and a light band in dark appearance.
  The band obeys node opacity, transforms and ancestor clipping.

Presets compose after implicit transitions. A continuing key keeps its phase
across document updates; changing the key, preset type or duration restarts it.
Deleting/remounting a node starts a fresh timeline, including lazy-list rows
unmounted outside the viewport. Core schedules local repaint regions and stops
the timeline when the node disappears. Layout, scrolling, focus and input
geometry retain their existing behavior throughout playback.

Wrapped span fragments share one phase. Each fragment spins around its own
center within the paragraph clip; shimmer skips selected text, preserving native
selection colors. Pulse composes with span state opacity.

Windows and Linux affine rendering have offscreen native coverage; macOS source
still requires native compilation and execution before the cross-platform
completion gate can pass.

Text capability audit: portable `runtime.TextStyle` supports size, weight, family,
and italic. It has no ellipsis, noWrap, underline, strikethrough, or letterSpacing
fields, so those names are not accepted in the general style contract. Ordinary
text uses the existing `maxLines` wrapping/truncation behavior; `span` separately
supports underline through the shared rich-text component. This avoids advertising
font features the runtime cannot consistently measure and render.

## Components

| Type | Props besides `style` |
| --- | --- |
| `view`, `column`, `stack` | `label`, `onPress` for an accessible clickable container |
| `row` | Container props plus `wrap` (default false); wrapped runs use `style.gap` |
| `grid` | Container props plus required `columns` and optional `gap` |
| `scroll` | Container props plus `horizontal`, `dragAutoScroll`, `initialOffset`, `onOffsetChange`, `stickToEnd`, `onEndReached`, `endThreshold` |
| `lazy-list` | Container props plus required positive `itemHeight`, `stickToEnd`, `onEndReached`; each child requires a stable key |
| `text` | `text`, `selectable`, optional direct `span` children |
| `span` | `text`, `onPress`; inline style subset and common interactions; only allowed inside `text` |
| `markdown` | `content`, `customLinkSchemes`, `linkStyles`, `onLinkPress`, optional keyed `children` for `wox-block:<key>` slots; built-in `http`/`https`/`mailto` links open externally only when `onLinkPress` is absent |
| `window-titlebar` | `title`, optional leading and trailing children with explicit widths |
| `markdown-editor` | `value` or `document`, `revision`, `readOnly`, `changeDebounce` (0–60000 ms, default 0), `zoom`, `onZoomChange`, `showCharacterCount`, `sourceMode`, `showToolbar`, `showSourceToggle`, `toolbarAlign`, `contentPadding`, `edgeFade`, `attachmentDirectory`, `customLinkSchemes`, `linkStyles`, `triggers`, `completions`, `onChange`, `onLinkPress`, `onTriggerChange`, `onCompletionSelect`, `onAttachmentAdd`, `onAttachmentMissing`, `onAttachmentPress`, optional keyed `children` for `wox-block:<key>` slots |
| `image` | exactly one of `icon` (Wox catalog name) or `source` (`imageType`, `imageData`); `fit`: `contain`, `cover`, `fill`. Sources support `base64`, `svg`, `absolute`; catalog icons accept `iconColorMode` |
| `line-chart` | `values`: up to 4096 evenly spaced numbers in −1e100..1e100; optional `pointLabels` supplies one label per value for the hover readout and X axis; optional accessible `label`. `chart` configures axes, grid, fill and hover; see below. `style.color` sets the line color and `style.height` defaults to 160 logical units |
| `bar-chart` | `values` and optional `pointLabels` describe categories. Supports positive and negative bars, a zero baseline, configurable axes, colors and local hover. |
| `scatter-chart` | `points`: numeric `{x, y, label?}` observations in any order; supports configurable axes, colors and local nearest-point hover. |
| `pie-chart` | Nonnegative `values` and optional `pointLabels` describe parts of a whole. Supports per-slice colors, a donut hole and local slice hover. |
| `particles` | `shape`, `density`, `maxCount`, `seed`, `velocity`, `length`, `thickness`, `variation`, `color`, `paused` |
| [`drawing`](#vector-drawings) | `width`, `height`, `items`, `symbols`, `clipPath`, `repeat` |
| `path` | `path` (one array of normalized commands for a filled outline) |
| `path-deform` | `layers`, `keyframes`, `progress` bend multiple fills along one animated spine |
| `morph-path` | `keyframes`, `progress`, `duration`, `curve`; filled vector outlines interpolated by Core |
| `spacer` | `size` |
| `button` | `label`, optional catalog `icon` and `iconColorMode`, `variant` (`secondary`, `primary`, `outline`, `text`, `surface`), `disabled`, `onPress` |
| `icon-button` | `icon`, optional `iconColorMode`, accessible `label`, `disabled`, `onPress` with optional `confirmLabel` or `menuOnPress` with `contextMenu` |
| `text-field` | `name`, accessible `label`, `value`, `placeholder`, `maxLines`, `disabled`, `autofocus`, `password`, `onChange`, `onSubmit`, `changeDebounce` (0–60000 ms, default 0) |
| `number-field` | `name`, accessible `label`, numeric `value`, optional `min`/`max`, `step` (default 1), `placeholder`, `disabled`, `autofocus`, `onChange`, `onSubmit` |
| `hotkey` | `name`, accessible `label`, `placeholder`, shortcut-string `value` (default empty), `disabled`, `onChange`; records normal local key combinations without global registration |
| `switch`, `checkbox` | `name`, accessible `label`, boolean `value`, `disabled`, `onChange` |
| `slider` | `name`, accessible `label`, `value`, `min`, `max`, `step`, `disabled`, `onChange`; range defaults to 0–1 and value is clamped to the range |
| `select`, `list` | `name`, accessible `label`, string `value`, `disabled`, `onChange`, `options`: up to 500 `{value, label, disabled?}` objects with unique nonempty values. Empty value means no selection; select options open in a floating, scrollable menu |
| `radio-group` | Same field props and `options` as `select`; renders equal-width segments |
| `tabs` | `name`, accessible `label`, string `value`, `disabled`, `onChange`, `items`: up to 500 `{value, label, disabled?}` objects. The producer renders content according to the selected value; the tab strip accepts no children |
| `multi-select`, `tags` | `name`, accessible `label`, string-array `value` (default `[]`), `disabled`, `onChange`, `options` as above; wrapping selectable tags with a check indicator. Values must be unique members of `options` |
| `tag`, `badge` | Translatable `text`; use `style.color` for a semantic color. `tag` uses shared metadata sizing and `badge` uses the compact table status tier |
| `table` | Accessible `label`, `columns`: `{key,label,width?}`, `rows`: `{key,cells,actions?}`, `disabled`; each action has `{key,label,icon?,disabled?,onPress}`. Cells are strings in column order; row actions receive `[rowKey]` |
| `code` | Literal `code`, optional display `language`; native monospace selection and a local copy button that preserves source bytes |
| `link` | Required absolute `url` (`http`, `https`, `mailto`), optional translated `label`, `disabled`, `onPress`; handler overrides external opening and receives `[]` |
| `form` | `onSubmit`, `disabled`, `submitting`, children; named descendant fields have unique names. Nested forms are rejected |
| `submit` | Button props except `onPress`; must be inside a form and invokes its `onSubmit` |
| `progress` | `value` clamped to 0–1, `indeterminate` |
| `loading` | Rotating ring; `style.width` sets its diameter (default 16 logical units), `style.color` sets its color (default `$text`) |
| `divider` | `vertical` |

For a Windows transparent plugin window using `PassThroughTransparent`, any
node can opt its bounds into the native pointer region with `inputRegion: true`.
This adds no visible paint and permits interactions in intentionally empty space;
ordinary transparent pixels remain click-through.

### Line charts

The optional `chart` object changes only the options it specifies. Omitting it
keeps the original two-unit line, no axes or fill, and the local hover crosshair,
point, and top readout. Values remain evenly spaced; `pointLabels`, when given,
must have the same length as `values`.

| Option | Meaning and default |
| --- | --- |
| `showGrid`, `gridLines`, `gridColor` | Horizontal grid; off by default. Line count defaults to 5 (2–12); color defaults to `$border`. |
| `showXAxis`, `xTicks` | Sample labels from `pointLabels` below the plot; off by default. Maximum ticks defaults to 5 (2–12) and is reduced for narrow plots. |
| `yAxis`, `yAxisWidth` | `none` (default), `left`, or `right`; labels use the data minimum and maximum. Width defaults to 80 density-scaled logical units and can be set from 0–512 logical units. Labels are clipped to the reserved width. |
| `lineWidth`, `showPoints` | Width in logical units (default 2, greater than 0 and at most 16); individual points are off by default. The line uses `style.color`. |
| `fill`, `fillColor` | Gradient area below the line; off by default. The default is the line color at 22% opacity; an authored color may include its own alpha. |
| `plotPadding` | Plot inset in logical units (0–128); defaults to 2. Axis space is reserved separately. Use `style.padding` for space outside the component. |
| `hover`, `crosshair`, `hoverPoint`, `tooltip` | Independently enable or disable hover and its visual elements. Each defaults to true; `hover: false` disables the entire hover interaction. |
| `tooltipPosition` | `top` (default, original readout) or `floating` (near the selected point). |
| `valueDecimals`, `valuePrefix`, `valueSuffix` | Numeric labels use 2 decimals by default; choose 0–6 decimals and optional prefix/suffix (up to 32 characters each). Very large or small values use scientific notation when formatted. |

```json
{
  "type": "line-chart",
  "props": {
    "values": [130.03, 125.10, 122.40, 124.68, 123.62],
    "pointLabels": ["09:30", "11:00", "12:00", "12:45", "16:00"],
    "label": "Price",
    "style": {"height": 220, "color": "#ee6065"},
    "chart": {"showGrid": true, "showXAxis": true, "yAxis": "right", "fill": true, "tooltipPosition": "floating", "valueSuffix": " USD"}
  }
}
```

Time-range controls are composed separately, for example with `tabs` or
`radio-group`. The plugin handles their change event and supplies the selected
range's values and labels; the chart does not fetch or aggregate data.

### Other chart types

Charts use `label` for image accessibility, `style.height` (default 160 logical
units), and `style.color` (default `$accent`). Hover is local and does not send
events to the producer. Empty data draws nothing. `colors`, when supplied and
nonempty, must have exactly one WoxView color per value or point; colors accept
the same literals, theme tokens and light/dark pairs as `style.color`.

`bar-chart` accepts up to 4096 finite `values` in −1e100..1e100 and optional
`pointLabels`, one per value. Categories occupy equal-width slots, and the Y
domain includes zero even when all values have the same sign. `chart` supports
the line chart's grid, axes, padding, hover, crosshair, hover point, tooltip and
value formatting options. `barWidth` is the fraction of each slot occupied by
the bar (greater than 0 and at most 1; default 0.7); `colors` overrides
`style.color` per category. Hover follows the category under the pointer.

```json
{"type":"bar-chart","props":{"label":"Monthly change","values":[-4,0,8],"pointLabels":["Jan","Feb","Mar"],"chart":{"showGrid":true,"showXAxis":true,"yAxis":"left","barWidth":0.65,"colors":["$error","$textSecondary","$accent"],"tooltipPosition":"floating"}}}
```

`scatter-chart` accepts up to 4096 `points`, each with required numeric `x` and
`y` in −1e100..1e100 and an optional `label` of up to 128 characters. Points
may be unordered or share coordinates. Its `chart` accepts the same shared
Cartesian options as the bar chart, plus `pointRadius` (1–16 logical units,
default 4 density-scaled logical units) and per-point `colors`. X and Y axes use their independent data
ranges. The X-axis and hover X value can be formatted independently with
`xValueDecimals` (0–6), `xValuePrefix` and `xValueSuffix` (up to 32 characters
each); the line chart's `value*` options format Y. Hover selects the closest
point within the hit radius and displays X followed by Y.

Optional `pointRadii` supplies one radius in logical units per point, from 0 to 16.
Zero hides a marker from paint and hover while keeping its coordinates in the axis
domain. Omit the array or supply an empty array to use `chart.pointRadius`.

```json
{"type":"scatter-chart","props":{"label":"Duration and distance","points":[{"x":2,"y":120,"label":"Walk"},{"x":0.5,"y":320,"label":"Run"}],"chart":{"showGrid":true,"showXAxis":true,"yAxis":"right","xValueSuffix":" h","valueSuffix":" m","tooltipPosition":"floating"}}}
```

`pie-chart` accepts up to 128 finite nonnegative `values` and matching optional
`pointLabels`. Slices start at 12 o'clock and proceed clockwise; zero values
occupy no angle and an all-zero total draws nothing. Its `chart` supports
`colors`, `innerRadius` (0–0.9 of the outer radius; default 0 for a pie),
`hover`, `highlight`, `tooltip`, `tooltipPosition`, and the line chart's
`valueDecimals`, `valuePrefix` and `valueSuffix`. Without `colors`, slice shades
are derived from the chart color and the active theme. Hover highlights the
slice under the pointer; the donut hole and space outside the pie are not hits.

```json
{"type":"pie-chart","props":{"label":"Storage usage","values":[65,25,10],"pointLabels":["Documents","Photos","Free"],"chart":{"innerRadius":0.55,"colors":["#628fdb","#ce9270","#77ad95"],"valueSuffix":" GB","tooltipPosition":"floating"}}}
```

The chart does not create legends or aggregate data; plugins can compose labels,
controls and data preparation around it. Existing `line-chart` defaults remain
unchanged.

### Updating live chart data

After a plugin-owned WoxView preview sends its `show` event, `UpdatePluginPreviewData`
can replace the data of one chart without sending a new document. The node key
must be unique in that document. The caller must own the visible preview in the
current launcher session. The same document can stay active across queries.

```ts
await api.UpdatePluginPreviewData(ctx, {
  WoxViewID: preview.WoxViewID,
  WoxViewNodeKey: "cpu-usage",
  WoxViewData: { values: [13, 27, 31] }
})

await api.UpdatePluginPreviewData(ctx, {
  WoxViewID: preview.WoxViewID,
  WoxViewNodeKey: "observations",
  WoxViewData: { pointRadii: [2, 0, 4] }
})
```

`line-chart` accepts `values` and `pointLabels`. `scatter-chart` accepts `points`
and `pointRadii`. Each supplied array replaces that field; omitted fields retain
their latest values. An empty labels or radii array clears the corresponding
override. When a data update changes the number of observations, aligned labels,
radii and authored colors must still match. Layout, handlers, and appearance stay
in the document. A full document replacement resets its node data.

The Python API is `update_plugin_preview_data(ctx, UpdatePluginPreviewDataOption(...))`.
`Success` (`success` in Python) means Wox accepted the snapshot. It does not wait
for presentation. Multiple snapshots accepted before paint leave the latest data
in the retained chart. Plugins can use the same `UpdatePluginPreview` fallback
when running on a host without the data API.

### Vector drawings

Use a `drawing` leaf for a static illustration, icon or patterned surface.
A document can combine drawings in a stack and animate each layer with
its own timeline. The canvas is rasterized at display density. The
compositor can move, rotate or fade the resulting image as a unit.

This example draws a gauge with an open stroke and two instances of the
same marker. The partial arc uses positive clockwise degrees from +X.

```json
{"type":"drawing","props":{
  "width":100,"height":60,
  "symbols":[{"name":"tick","width":6,"height":6,"items":[
    {"kind":"circle","x":3,"y":3,"radius":2}
  ]}],
  "items":[
    {"kind":"arc","x":50,"y":50,"radius":40,"start":180,"sweep":135,
     "stroke":{"color":"$accent","width":6,"cap":"round"}},
    {"kind":"use","symbol":"tick","x":47,"y":47,"scale":1.5,"tint":"$accent"},
    {"kind":"use","symbol":"tick","x":47,"y":7}
  ]
}}
```

For a path, circle, ellipse or arc, replace the solid fill with one
`linearGradient` or `radialGradient`. Omit `fill` and `pattern` on that item.
A stroke is independent. Coordinates are absolute logical units in the local
canvas or symbol. Coordinates default to zero and range from -4096 to 4096.
Linear endpoints must be at least 0.001 apart. Radius is 0.001..4096.
Specify 2..16 color stops with strictly increasing offsets in [0, 1].
The first offset defaults to zero. Colors accept tokens and appearance pairs.
Endpoint colors extend beyond the stops. Interpolation uses premultiplied
alpha. Gradients share the drawing raster cache, mask and pixel budget.

```json
{"type":"drawing","props":{"width":100,"height":48,"items":[
  {"kind":"ellipse","x":50,"y":24,"radiusX":50,"radiusY":24,
   "linearGradient":{"x2":100,"stops":[{"offset":0,"color":"#324089"},{"offset":1,"color":"$accent"}]}},
  {"kind":"circle","x":24,"y":20,"radius":18,
   "radialGradient":{"x":24,"y":20,"radius":18,"stops":[{"offset":0,"color":"#ffefab"},{"offset":1,"color":"#ffefab00"}]}}
]}}
```

This badge tiles a vector motif inside an ellipse. Its curved clip applies
to the final group including strokes. A symbol may also have its own clip.

```json
{"type":"drawing","props":{
  "width":80,"height":40,
  "clipPath":[{"op":"M","values":[0,0]},{"op":"L","values":[80,0]},
              {"op":"L","values":[80,40]},{"op":"Q","values":[40,27,0,40]}],
  "symbols":[{"name":"grain","width":8,"height":8,"items":[
    {"kind":"path","path":[{"op":"M","values":[1,6]},{"op":"L","values":[7,2]}],
     "stroke":{"width":1,"color":"#89583155","cap":"round"}}
  ]}],
  "items":[{"kind":"ellipse","x":40,"y":20,"radiusX":38,"radiusY":18,
            "fill":"#fff3df","pattern":"grain","stroke":{"width":1,"color":"#895831"}}]
}}
```

- Use integer canvas `width` and `height` from 1 to 2048. Coordinates are
  **absolute logical units** in that box, with +Y down. `style.width` and
  `style.height` set the outer size. The drawing stretches to fit by default.
  Use `repeat: true` for a fixed-size motif repeated across a changing layout.
  The bottom and right tiles are cropped. Extremely small motifs spanning
  over 4096 tiles fall back to a single stretched image.
- Supply 1–2048 ordered `items` per canvas. A `path` item and `clipPath`
  accept 1–4096 commands using the M/L/Q/C/Z grammar below, with coordinates
  in −4096…4096. A fill or clip closes open contours and uses nonzero winding.
  Only an explicit Z closes a stroked path. Begin a new contour with M.
- The center of a `circle`, `ellipse` or `arc` is (`x`, `y`), defaulting to
  (0, 0). Supply a positive `radius`, or `radiusX` and `radiusY` for an ellipse,
  up to 2048. Arcs start at `start` (default 0) and take a nonzero signed
  `sweep` up to one turn (±360). A partial filled arc closes along the chord.
- Paint order is `fill`, `pattern`, then `stroke`. With no paint, the fill
  uses `style.color` or the theme text color. A stroke alone leaves the
  interior clear. Stroke `width` must be positive and at most 256. Its
  optional `color` defaults to the same ink. Use `cap` of `butt` (default),
  `round` or `square` and `join` of `miter` (default), `round` or `bevel`.
- Define up to 64 uniquely named `symbols` with their own size and items.
  Symbols only contain geometry. No nested references or external resources
  are permitted. A `pattern` repeats a named symbol from the canvas origin.
  A `use` item places its `symbol` at top-left (`x`, `y`). Uniform `scale`
  accepts 1/64–16 (omitted or zero means 1). `rotate` turns clockwise around
  the scaled center. `tint` replaces RGB while preserving coverage.
- Batch axis-aligned marks of one color with `{"kind":"rects","rects":[0,4,2,4,3,1,2,7],"fill":"#3678ad"}`
  for two bars, or `{"kind":"rects","rects":[0,0,1,1,1,1,1,1]}` for a checker
  motif. Supply 1–4096 groups of four numbers in x, y, width, height order.
  Coordinates range from −4096 to 4096. Extents must be positive and at
  most 4096. Only `fill` is supported. Edges snap to shared raster pixels,
  including at fractional scale. Overlaps composite in order and count
  separately toward the work budget.
- Use `{"kind":"grain","fill":"#85431021","grain":{"count":900,"width":0.6,"length":3,"angle":-25,"spread":15,"seed":7}}`
  for a repeatable field of fibers. Use length zero for stippling, for
  example `{"kind":"grain","grain":{"count":72,"width":1.3}}`. Marks wrap
  around the local canvas, including inside symbols. `count` is 1–65536,
  `width` is greater than zero and at most 16. Optional `length` (0–32)
  varies from 30% to 100% of the specified value. `angle` is clockwise
  (−360…360 degrees) and `spread` is the maximum deviation (0–180).
  `seed` is an unsigned 32-bit integer. Optional numbers default to zero.
  Only `fill` is accepted as paint. The raster budget includes all marks.
- Each definition is rendered at most once per drawing raster. Instance
  transforms sample the shared image. Give detailed symbols sufficient
  source size. The completed canvas shares the image cache and its budget.
  Sampling is capped at 4×, 2048 pixels per side and a bounded work estimate.
  Items, path complexity and covered area count toward the tree work limit.
  Split independently animated content into separate nodes.

### Static and morphing vector paths

Use `path` for a fixed silhouette, including shapes moved or faded by a
timeline. The command format, fill color and logical dimensions are shared
with `morph-path`. A fixed outline needs no keyframes or animation clock.

```json
{"type":"path","props":{
  "path":[{"op":"M","values":[0,0]},{"op":"L","values":[1,0.5]},{"op":"L","values":[0,1]},{"op":"Z"}],
  "style":{"width":16,"height":16,"color":"$accent"}
}}
```

`morph-path` and [`path-deform`](#bending-several-fills-along-a-spine) support a `progress` channel in `timeline.keyframes`.
This lets plugins and passive theme layers animate outlines using a single
clock. The following trace moves between two curves and returns to its start.

```json
{"type":"morph-path","props":{
  "style":{"width":96,"height":30,"color":"$accent"},
  "keyframes":[
    {"at":0,"path":[{"op":"M","values":[0,1]},{"op":"Q","values":[0.5,0.6,1,1]},{"op":"Z"}]},
    {"at":1,"path":[{"op":"M","values":[0,1]},{"op":"Q","values":[0.5,-0.6,1,1]},{"op":"Z"}]}
  ],
  "timeline":{"duration":2000,"loop":true,"keyframes":[
    {"at":0,"progress":0},{"at":1000,"progress":1},{"at":2000,"progress":0}
  ]}
}}
```

Outline `at` values are normalized positions. Timeline `at` values are
milliseconds. The timeline interpolates `progress` in [0, 1] using the incoming curve.
An omitted channel holds its previous value, initially `props.progress`.
If any timeline keyframe sets progress, the timeline drives the shape directly
and bypasses the implicit `duration` and `curve` transition.
Without this channel a plugin can still update `props.progress` as described below.


`morph-path` is a decorative, filled outline that interpolates matching path
commands as `progress` changes. Coordinates use a normalized 1×1 view box:
`M` and `L` take `[x,y]`, `Q` takes `[cx,cy,x,y]`, `C` takes
`[cx1,cy1,cx2,cy2,x,y]`, and `Z` closes the current subpath. All paths must
have the same 1–128 commands, with identical operations and arities, and begin
with `M`; coordinates must be between -4 and 4. Start another subpath with `M`
after `Z`. The fill implicitly closes any open subpath. The node has no stroke.

`keyframes` contains 2–18 outlines as `{at, path}`. Positions must be strictly
increasing, beginning at 0 and ending at 1, with positions at least 1e-7 apart.
With three or more keyframes,
coordinates use monotone cubic interpolation to keep velocity continuous without
overshooting keyframes. With two keyframes, coordinates interpolate linearly.

```json
{
  "type": "morph-path", "key": "shape",
  "props": {
    "keyframes": [
      {"at":0,"path":[{"op":"M","values":[0,0]}, {"op":"L","values":[1,0]}, {"op":"L","values":[0.5,1]}, {"op":"Z"}]},
      {"at":1,"path":[{"op":"M","values":[0,0]}, {"op":"L","values":[1,0]}, {"op":"L","values":[1,1]}, {"op":"Z"}]}
    ],
    "progress": 1, "duration": 200, "curve": "easeInOut",
    "style": {"width": 32, "height": 32, "color": "$accent"}
  }
}
```

`progress` is 0–1 and defaults to 0. A first mount renders the target immediately;
later updates with the same key interpolate from the current progress, including
mid-animation retargeting. `duration` defaults to 200 ms, accepts 0–60000, and
the curve uses the same `linear`, `easeInOut`, and `easeOutBack` values as
transitions. Overshoot is clipped to 0–1. A change to the paths themselves takes
effect immediately; keep paths stable while retargeting progress. Fill uses
`style.color` (including theme tokens and light/dark pairs), defaulting to text.
The outline is rasterized locally; its longest raster dimension is capped at
1024 pixels. Very large sizes may appear softer. This is a paint-only shape:
its interaction and accessibility bounds remain rectangular. Overlay a keyed
button when the shape is a control.

### Bending several fills along a spine

Use `path-deform` for artwork whose details follow the same bend, such as a
striped ribbon or the veins of a leaf. Author the flat fills once. Each pose
supplies only a centerline. This ribbon rises in the middle and returns.

```json
{"type":"path-deform","props":{
  "style":{"width":100,"height":50,"color":"$accent"},
  "layers":[
    {"path":[{"op":"M","values":[0,0.38]},{"op":"L","values":[1,0.38]},
             {"op":"L","values":[1,0.62]},{"op":"L","values":[0,0.62]}]},
    {"color":"#ffffff","path":[{"op":"M","values":[0.45,0.4]},{"op":"L","values":[0.55,0.4]},
                               {"op":"L","values":[0.55,0.6]},{"op":"L","values":[0.45,0.6]}]}
  ],
  "keyframes":[
    {"at":0,"points":[{"x":0.1,"y":0.5},{"x":0.5,"y":0.5},{"x":0.9,"y":0.5}]},
    {"at":1,"points":[{"x":0.1,"y":0.5},{"x":0.5,"y":0.2},{"x":0.9,"y":0.5}]}
  ],
  "timeline":{"duration":1600,"loop":true,"keyframes":[
    {"at":0,"progress":0},{"at":800,"progress":1},{"at":1600,"progress":0}
  ]}
}}
```

- Supply 1–16 layers in paint order. Each uses the filled path commands above.
  A layer without `color` inherits `style.color`, which defaults to the text color.
- For every endpoint and control point, x in [0, 1] selects a position along
  the spine. Consecutive knots span equal fractions of x, regardless of length.
  A y of 0.5 lies on the spine. A y of 0.6 extends 10% of the logical box
  height along the local normal, downward for a rightward spine. Keep y in
  [-4, 4]. Straight edges and implicit closing lines bend too.
- Each of the 2–18 poses has the same number of points (2–32). Point x and y
  use the normalized box, default to zero and range from -4 to 4. The engine
  interpolates corresponding points over time as for `morph-path` and fits
  a Catmull–Rom curve through the resulting points in logical coordinates.
  Keep neighboring points distinct and bends gentle to avoid folded fills.
- Pose `at` runs from 0 to 1. Set `progress` directly for a fixed pose (default
  0), or animate it with a timeline in milliseconds. Use `pathProgress`
  independently to move the entire drawing along a `motionPath`.
- Core subdivides the outlines once, with a combined limit of 8,192 vertices.
  Each pose draws into one image clipped to the box. A tight box reduces the
  cost of host rendering. Size and interaction bounds follow the path rules above.
- In retained theme decorations, neighboring `morph-path` and `path-deform`
  children can [share one image](../launcher/theme_motion.md#playback) when their
  bounds and progress clocks match. The children retain their own outlines
  and spine poses.
- Independent theme layers can pre-render up to 64 distinct poses per
  deformation. The timeline samples the atlas at about 60 Hz and can reuse
  cells during holds and reversals. All deformation atlases in a scene
  share a 2 MiB limit within the existing image budget. Long, complex or
  oversized clips fall back to host painting.

### Icons and images

Catalog icons preserve their authored colors and gradients by default (or with
`iconColorMode: "original"`). The explicit Wox SVG theme variable still resolves
to white in dark themes and black in light themes. Set `iconColorMode: "tint"`
for a single-color glyph that follows the control's foreground. Disabled
original-color button icons fade without losing their colors. `iconColorMode`
does not apply to image `source`, which already preserves authored colors.

SVG sources retain their view-box aspect ratio before `fit` is applied. Rasterization
uses twice the logical size, capped at 2048 pixels on the longest side; larger boxes
may appear softer. Source SVG theme variables follow the explicit surface appearance,
independently of custom foreground colors. Local image files are limited to 32 MiB;
bitmap headers must fit 16384 pixels per side and 16,777,216 pixels in total before
decoding. Inline sources still share the document's 4 MiB limit. Each View retains
at most 64 MiB of image pixels. Images exceeding the current frame's budget show
an empty box and are retried when other images are removed. Unused rasters are
released, and repeated bitmap sources share pixels across display sizes.

All value fields (`text-field`, `switch`, `checkbox`, `slider`, `select`, `list`,
`radio-group`, `tabs`, `multi-select`, `tags`, `number-field`, `hotkey`)
also accept `revision` (unsigned integer, default 0), `required` (default false),
and `error` (default empty). `required` adds a visible label and `*` to the
accessible name; it does not block submission. `error` appears below the control
in `$error`. The producer validates submitted values and returns field errors in
the next tree.

Radio groups, tabs, and selectable tags support arrow keys, Home/End, and initial-letter
navigation, skipping disabled choices. Enter/Space activates the focused item; navigation
alone does not change the value. Multi-select/tags append new selections to the value
array and remove deselected values while preserving the order of the others. Removing
an option prunes it from local selections, including offscreen fields; it does not
discard unrelated selections. Use `revision` to force an empty array or another selection.
Option labels are translated, while option values and event values remain literal.

Number fields keep incomplete drafts (such as `-`) in the native editor without emitting
invalid values. Finite in-range edits emit `[number]`. Enter or focus loss clamps to the
range and snaps to `step` using `min` (or zero) as the origin; invalid drafts revert to
the last accepted value. Up/Down steps the value. Enter invokes the field's `onSubmit`
with `[number]`, or submits the enclosing form. Range changes also clamp retained
offscreen values. `min`/`max` are optional, and `step: 0` uses the default of 1.

Hotkey fields accept the shared normal Wox shortcut grammar. While focused, recording
owns matching keys before ancestor shortcuts. Escape or plain Enter ends recording;
Tab/Shift+Tab moves focus; Backspace clears the value. Modified navigation keys can be
recorded, while composition, repeats, and modifier-only events do not produce changes.
This is local combination entry; native hold/double-modifier triggers and global
availability checks are outside the field's contract.

Tables require 1–64 columns, at most 1000 rows and 10000 cells, and at most 32 actions
per row. Column keys and row keys are unique within their collections; action keys are
unique within a row, and all keys are nonempty and at most 256 UTF-8 bytes. Each row has
exactly one string per column. Missing column widths share available space with a
120-unit density-scaled minimum; wide tables scroll horizontally. `style.height` bounds
the vertical viewport while the header stays fixed. Action labels appear as tooltips,
and omitted action icons use `action.execute`. Labels and cell text can use `i18n:`;
row keys, handlers, URLs, hotkey values, and code source remain literal.

A form's `disabled` disables every descendant field and submit control.
`submitting` disables submit controls and shows a loading indicator while leaving
fields editable. Both states suppress implicit keyboard submission. Single-line
fields with no own `onSubmit` submit their enclosing form on Enter; multiline
fields use Cmd+Enter on macOS and Ctrl+Enter elsewhere, keeping plain Enter for
newlines. An explicit field `onSubmit` takes precedence and still sends `[string]`.

## Events and updates

An event handler is an opaque `{ "$handler": "id" }` owned by the producer;
no code is executed from JSON. A plugin window emits `woxview_event` with
`WindowID`, `DocumentID`, and `Data: {"Handler":"id","Args":[...],"Key":"node-key"}`.
`Key` is the triggering node's explicit key (empty for an unkeyed node).
Press and end-reached events send `[]`, text change or submit sends `[string]`, switch/checkbox sends
`[boolean]`, slider/number-field send `[number]`, and select/list/radio-group/tabs/hotkey send `[string]`.
Multi-select/tags send `[["value1", "value2"]]` (one array-valued argument). Form
submit sends `[{"fieldName": value, ...}]` containing all named descendant
fields, including disabled fields, with their current UI values. Field change
handlers are optional. Validation and persistence are plugin responsibilities.

Fields update locally while callbacks travel to the plugin. Values live in the
View rather than being discovered during Build, so cached subtrees still submit
the user's edits. Removed field identities are discarded by `SetTree`.
Removal starts a new lifetime even if the same key is inserted again before the
next frame. The replacement gets fresh widget state and entry animations; queued
commands for the removed lifetime fail instead of targeting its replacement.

- Controlled mode: echo `onChange` values in subsequent trees. With the same
  `revision`, recent delayed echoes acknowledge edits without rewinding newer text.
- Uncontrolled mode: leave `value` unchanged to retain local edits.
- Reset/force mode: increment that field's `revision` and send the desired `value`.
  For example, `{ "value": "", "revision": 1 }` clears an edited text field even
  if its initial value was already empty. This clears pending echo history and
  moves the caret to the end without emitting `onChange`.

A field's `name` affects the form snapshot; `key` controls retained widget
identity. Keep revision values in subsequent echoes and serialize updates (or
use `Sequence` below), since revision is a reset signal, not an ordering token.

Callbacks are serialized per window and delivered off the UI thread. A bounded
queue can drop events if the callback is too slow; an `error` event reports this
when delivery resumes, so the plugin can rebuild or ask the user to retry. Closing
or replacing a document invalidates its queued events. Updating a tree also drops
queued WoxView callbacks whose handler ID no longer appears in the current tree.
To prevent an asynchronous
result from updating a replacement document, pass its `DocumentID` to
`WindowContentUpdate`. Producers that may complete updates out of order can pass
monotonically increasing nonzero `Sequence` values per document; stale and
unsequenced updates are rejected once sequencing starts. Invalid or stale updates
return an error and leave the current tree unchanged.

Window and launcher-preview inboxes use the same bounded coalescing mechanism.
Pending value changes retain the latest value without crossing discrete events
such as clicks and submissions. Preview overflow of nonreplaceable events is
reported in the Core log. Preview updates carry their validated immutable tree
through the UI handoff, so layout does not parse an accepted update again.

## SDK wire types

Node.js and Python expose types generated from this schema. Both use the exact
JSON property names and values, including `onPress`, `$handler` and `version`.
These describe serializable protocol data; callback functions and application
state remain in the plugin. The same [counter fixture](testdata/sdk-counter.json)
is used by the Go parser and both SDK tests.

TypeScript imports `WoxViewTree`, `WoxViewNode`, `WoxViewHandler`,
`WoxViewEventData`, and component-specific types from `@wox-launcher/wox-plugin`:

```typescript
import type { WoxViewTree, WoxViewEventData } from "@wox-launcher/wox-plugin"

const tree: WoxViewTree = {
  version: 1,
  root: { type: "column", children: [
    { type: "text", props: { text: "Count: 0" } },
    { type: "button", key: "increment", props: { label: "Add", onPress: { $handler: "increment" } } }
  ] }
}
const data = JSON.stringify(tree)
// Pass data in CreateWindow's { Type: "woxview", Data: data }.
// In OnEvent, inspect `event.Type === "woxview_event"` and cast
// `event.Data` to WoxViewEventData before dispatching its Handler and Args.
```

Python uses the same object and wire spelling:

```python
import json
from wox_plugin import WoxViewTree

tree: WoxViewTree = {
    "version": 1,
    "root": {"type": "column", "children": [
        {"type": "text", "props": {"text": "Count: 0"}},
        {"type": "button", "key": "increment", "props": {"label": "Add", "onPress": {"$handler": "increment"}}},
    ]},
}
data = json.dumps(tree, ensure_ascii=False)
# Pass data in WindowContent(WindowContentType.WOXVIEW, data).
```

Python exports `WoxViewTree`, `WoxViewNode`, `WoxViewHandler` and
`WoxViewEventData` from `wox_plugin`; all component prop types are available
from `wox_plugin.models.woxview`. Types support Python 3.10 and newer.

For either language, install the window callback during creation, dispatch events
by `Handler`, and pass `Args` to the plugin's own callback. `ready` may arrive
before creation returns. Keep each document's handler registry and state scoped
to its window, discard them on close or replacement, and avoid running slow work
in the event callback. For tree changes use `Content.Update` / `content.update`,
with that document's ID and increasing sequence; check the result. `Content.Set`
replaces the document instead. These SDK types do not install callbacks, manage
state or perform runtime validation automatically.

Single-file Python plugins can import these types when the host includes the
updated SDK. Single-file JavaScript can use the identical plain object without
any runtime package dependency. For editor type checking, a development-only SDK
installation can supply `/** @typedef {import("@wox-launcher/wox-plugin").WoxViewTree} WoxViewTree */`
and `/** @type {WoxViewTree} */`; type-only JSDoc is not a runtime import.

Regenerate SDK declarations after changing the Go catalog or props with
`python wox.core/ui/woxview/generate_sdk_types.py` from the repository root;
pass `--check` to verify checked-in output. The script runs
`go run ./ui/woxview/cmd/schema` from `wox.core`, so Go and the dependencies
required to build WoxView must be installed. Both generation and checking
use Ruff from the Python SDK's virtual environment or PATH. Run
`uv sync --extra dev` in `wox.plugin.python` to use its locked version.
The script reads `JSONSchema()` directly,
without reading the checked-in test fixture. Static types do not express every
schema or cross-node constraint: for example, Python cannot express the lazy-list
child-key intersection. Core validates all trees, including limits, identities,
forms, ranges and catalog icons. See Schema and compatibility below.

## Debounced changes

Text fields and `markdown-editor` nodes can set `changeDebounce: 200` to emit only
the latest `onChange` after 200 ms without another edit. The local editor and form
value update immediately; zero retains immediate delivery. Blur and submit flush
pending `text-field` changes before their subsequent events, so no delayed edit
arrives after its form submission. Pending debounced `markdown-editor` changes
flush immediately on editor blur, window focus loss or hide, and before discrete
user actions in the same view, while `EditorSnapshots()` continues to return the
latest unsaved snapshot on close. Virtualizing a row does not discard its value or
notification. Removing a field or editor, changing its handler, `readOnly` state, or
debounce interval, disabling a field or its form, applying a revision reset or
authoritative value, replacing the document, or unmounting the View cancels that
node's pending notification. Stale value echoes do not cancel newer local edits.
Core owns the timer; no per-frame RPC is involved.

## Content commands

`window.Content.Command(ctx, {DocumentID?, Command, Key})` in Go/Node, or
`window.content.command(ctx, WindowContentCommandOption(...))` in Python, queues
an operation on the current WoxView document. `Command` is one of:

| Command | Behavior |
|---|---|
| `focus` | Focus the first enabled focusable control in the keyed node's subtree |
| `scrollTo` | Minimally scroll ancestors to reveal the keyed node, without requesting focus |
| `selectAll` | Focus and select all text in the first enabled text control in that subtree, including read-only code |

`Key` is the explicit JSON node key, not an internal widget path. It must identify
exactly one node across this document; duplicate keys in separate branches remain
legal for rendering but are ambiguous command targets. Lazy rows are materialized
from the outermost list inward. Commands follow stable keys across row reordering;
moving a node to another parent or changing its type replaces the target.

`Success` means accepted. Commands run FIFO after layout, including commands from
the initial ready callback before the first frame. At most 64 may be pending.
Hidden windows execute on their next layout. Unknown commands, missing/ambiguous
keys, stale `DocumentID`, unsupported content, and a full queue fail immediately.
Execution failures (removed/disabled targets, no suitable control, or an active
modal menu) emit `error` with that document's ID and `Data: {Command, Key}`.
`Content.Set` and close discard the previous document's deferred work. Omitting
`DocumentID` targets the current document at acceptance, never a later replacement.

Focus and selection require `Focusable: true` and do not activate the native
window; use `Show({Activate: true})` when activation is intended. `scrollTo` also
works in nonfocusable windows. Coordinates and lazy row extents remain logical
units at every display scale. Commands are RPC options, not JSON tree props.

## Translation

Embedders may supply `BuildProps.Translate func(string) string`. During Build,
WoxView passes display strings starting with `i18n:` to this function, including
the prefix. Supported display props are `text`, `label`, `placeholder`,
`options.label`, and `error`. Literal strings (including whitespace) remain
unchanged. With no hook, the original string is displayed. Missing-key fallback
belongs to the embedding translator.

Translation uses a copy of presentation props; it never mutates the validated
tree or translates field values, names, option values, node keys, handler IDs,
Markdown content, or event arguments. Rebuilding with another locale updates
labels without resetting local edits. Hosts using `widget.Boundary` must include
the locale or translation revision in Boundary props so a locale change rebuilds
the cached subtree.

Plugin windows receive their owner's existing plugin/Wox translation lookup
through the internal window factory. Future settings embedders can supply
Wox's translator without coupling WoxView to plugin or global i18n state.

## Schema and compatibility

`JSONSchema()` generates Draft 2020-12 JSON Schema from the Go catalog, props
tags and event structure, which define the protocol. `testdata/woxview.schema.json` is a golden test
fixture for detecting contract changes, not the SDK generator's input. Tests
compare it byte-for-byte; after an intentional contract change, regenerate it from
`wox.core` with `WOX_UPDATE_SCHEMA=1 go test ./ui/woxview -run TestJSONSchemaGolden`
(PowerShell: `$env:WOX_UPDATE_SCHEMA='1'; go test ./ui/woxview -run TestJSONSchemaGolden`).
Unset the variable before ordinary verification.

`Parse` and `NewTree` return `*ValidationError` on validation failure. Use
`errors.As(err, &validation)` to inspect `Path` and `Message`. Paths follow the
existing diagnostic notation, for example `root/column[0]/text.props`; `$` denotes
the document, and `version` / `root` identify document fields. `Message` contains
the complete existing diagnostic (including any path prefix), and `Error()`
returns it unchanged. Plugin window `ErrMsg` therefore keeps its original text.

The schema describes canonical JSON field names, types, enums and local bounds.
Core validation additionally checks catalog icon names, unique sibling keys and
option values, selected-option membership, range relationships, form ownership,
unique field names, byte limits and recursive depth/node limits. Go's decoder
also accepts legacy case-insensitive field spelling. Schema length constraints
count Unicode characters; Core's key/handler limits count UTF-8 bytes.

Backward-compatible additions with defaults that preserve existing behavior stay
on `version: 1`. An incompatible change requires version 2 and a Core decoder
that supports both versions during migration.

To add a component, register its props/build function in `catalog.go`, implement
`handlerOwner` for callback props and `fieldOwner` for form values, and add enum
values where applicable. Update this component table and the schema golden, then
cover invalid input and rendering/interaction. `Tree.handlerSet` is built during
validation, so queued-event ownership is a constant-time lookup on the UI thread.

## Virtual lists

`lazy-list` is a vertical viewport with fixed `itemHeight` in logical units
(greater than 0, at most 16384). Every direct child must have a nonempty unique
key. Only visible items and the widget's small overscan region are built; rows
are clipped to the declared height. Set `style.height` or give the list bounded
space in its parent. `stickToEnd` and `onEndReached` share scroll-node behavior.

Field values and their pending producer echoes belong to the document, not to
visible widgets. Scrolling a field out of view and back preserves its edit.
Producer updates, including revision resets, also apply to offscreen fields and
form snapshots. Removing a field from the tree discards its value and echo state.

## Inline rich text

`text` concatenates its own `text` with each direct `span` child's translated
`text`, preserving spaces and newlines without inserting separators. A span
cannot be a root, appear inside another container, or contain children. Its
`style` accepts only `color`, `fontWeight`, `fontFamily`, `italic`, and `underline`.
Unspecified color, weight, family, and italic inherit from the parent text;
explicit `regular`, `ui`, or `false` can override inherited traits.

```json
{"type":"text","props":{"text":"Read ","selectable":true},"children":[
  {"type":"span","props":{"text":"the guide","style":{"fontWeight":"semibold"}}},
  {"type":"span","key":"details","props":{"text":" or open details","onPress":{"$handler":"details"}}}
]}
```

An `onPress` span is a link: it defaults to underline and, when no explicit
parent/span color is supplied, the accent color. `underline: false` overrides
that default. Click or Enter/Space emits `[]` with the span's `Data.Key`; the
handler decides what to open. A wrapped link has one keyboard focus stop and
separate pointer regions for its visible fragments. Fully clipped links cannot
receive focus. Common tooltips, shortcuts, and context menus also apply to spans.

The parent owns wrapping, line height, centering, and `maxLines` clipping.
`selectable: true` uses the same font measurements for text, selection, and links;
dragging from ordinary text selects across styled spans. Copy preserves the
concatenated text, including whitespace and Unicode. Select-all includes clipped
text without scrolling the text away from its link regions.

## Confirmation dialogs

For compact row actions such as removing a bookmark or restoring a backup, Wox
2.5.5+ supports in-place confirmation on an `icon-button`. Set `label`,
`confirmLabel` and `onPress`. The first press shows a red check in the same
slot. Only the second press dispatches `onPress`. Pointer leave, blur, Escape
and disabling the action cancel confirmation. Use a stable key per target and
change it when the target changes. The two labels supply tooltips unless an
explicit `tooltip` overrides them. Omit `confirmLabel` for single-press actions.

```json
{"type":"icon-button","key":"restore-17","props":{"icon":"control.undo","label":"Restore","confirmLabel":"Confirm restore","onPress":{"$handler":"restore"}}}
```

Place a `confirm-dialog` as the last child of a full-window `stack`. Keep the
workspace mounted as the first child and include the dialog only while awaiting
a decision. For a workspace with a `window-titlebar`, set the base column's
`left`, `top`, `right`, and `bottom` style insets to zero so its native captions
remain anchored to the window.

The centered dialog takes a title, optional message, and two labeled actions.
The cancel button receives initial focus. Escape and a backdrop click invoke
`onCancel`. On either action the producer removes the dialog from the next
tree. Labels and text support the usual `i18n:` lookup. `destructive` defaults
to false. For example, a publish confirmation can use the normal accent:

```json
{"type":"confirm-dialog","key":"publish","props":{"title":"Publish this draft?","message":"Readers will be able to open it.","cancelLabel":"Cancel","confirmLabel":"Publish","onCancel":{"$handler":"cancel"},"onConfirm":{"$handler":"publish"}}}
```

For deletion, set `destructive: true` to use the theme's destructive action
color and describe what will happen in the message.

## Common interactions

Every node accepts `tooltip`, `onHoverChange`, `onDoubleTap`, `onContextMenu`,
and `onFocusChange` alongside its component-specific props. Tooltip display text
uses the same `i18n:` translation hook as labels. A hint appears after the pointer
stays over its trigger for 300 ms. Moving to another trigger starts a new delay.
Set `tooltipOnlyWhenTruncated: true` alongside `tooltip` to show the hint only
when text within the trigger is ellipsized by the current layout. For example,
a file-list row can show a full filename, or a two-line summary can reveal the
rest of its text. The default is false.
Hints use a window-level floating
surface, flip above their trigger when needed, stay inside the logical viewport,
and preserve the trigger's layout, click handling, and keyboard focus. They do
not replace an existing interactive overlay.

Hover and focus events send `[boolean]`; double-tap and context-menu events send
`[]`. Containers observe descendant hover, double-taps, and secondary presses
without replacing child control behavior. Focus reports entry/exit of the subtree,
so moving between two fields in the same observed group does not blur that group.
Merely adding a focus listener does not create another Tab stop. `onLinkPress`
on Markdown sends `[url]` and suppresses automatic external opening.

## Choice menus, context menus, and shortcuts

Select menus render above the window content and never expand the document layout
or inherit an ancestor's scroll clipping. Arrow keys skip disabled rows; Home/End
jump to the first/last enabled row. Typing an initial letter cycles matching labels.
Enter/Space activates the focused row. Escape, Tab, or an outside click dismisses
the popup without selecting; focus returns to the trigger. Long menus scroll the
focused row into view. Inline `list` uses the same row navigation; give it
`style.height` for a bounded scrollable viewport. Removing/disabling a select
closes its menu; updating options or translations refreshes an open menu.

Every node accepts `contextMenu: [{label, icon?, iconColor?, onPress, disabled?}]` (up to 500
items). Labels and handlers are required. Icons use the Wox catalog. If any item has
an icon, all labels share one inset. The popup fits the translated labels and icon
column within the window. An enabled item's icon follows its label color by default.
Set `iconColor` to a WoxView color, such as `"$error"` for Delete or `"$success"` for
Approve, to tint just the glyph. Disabled items use their muted foreground. Labels pass
through the `i18n:` display translation hook. Secondary click opens a local Wox
popup; only activating an enabled item emits its `onPress` with `[]`. The event's
`Key` identifies the node owning the context menu. An optional `onContextMenu`
event still reports the secondary press. Open menus update with the tree and
cannot outlive their owner. An `icon-button` with `menuOnPress: true` also opens its
menu on primary activation (pointer, keyboard or accessibility). Supply a nonempty
`contextMenu` and omit the button's `onPress`; each menu item has its own handler.

Every node also accepts `shortcuts: [{key, onPress}]` (at most 128 entries).
Shortcut syntax reuses Wox's normal hotkey parser; `mod` means Command on macOS
and Control elsewhere. Equivalent duplicate keys in one scope are rejected.
Shortcuts fire on key-down, outside IME composition, while focus is in the node's
subtree. The nearest matching scope wins before ordinary control key handling.
Root shortcuts also work when no control has focus. Modal popups isolate their
keys from background scopes. Matching emits `[]` with the declaring node's `Key`;
no additional focus stop is created.

## Pending change delivery

Value changes are marked internally as coalescible. When a plugin callback is
slow, pending changes to the same handler and keyed node in the same document
are replaced by their latest value before queue capacity is checked. Different
nodes and documents remain independent. Discrete events such as press and submit
are ordering barriers: an edit after submit never overwrites an edit queued before
it. In-flight callbacks are not cancelled. The queue remains bounded, and capacity
failures for new, nonmergeable events still report an error. These internal hints
are not serialized into the public event payload.


## Particles

Use one `particles` node per field. A bounded parent supplies its size. Set
`style.width` and `style.height` for a smaller field or an unbounded layout.
Coordinates start at the top left. Positive x moves right and positive y moves
down. The field clips to its box and ignores pointer input by default.
In a retained theme decoration, particles sample the host or subtree clock
at paint time. Moving particles can share a layout with static siblings
without rebuilding the tree on every frame.

Floating dots inside a status card can move up and to the right.

```json
{"type":"particles","key":"dots","props":{
  "style":{"width":320,"height":100},"shape":"point","density":2.5,
  "seed":23,"velocity":{"x":5,"y":-12},"thickness":3,"variation":0.4,
  "color":{"light":"#406482","dark":"$accent"}
}}
```

For diagonal streaks, give the field a line length and a downward velocity.

```json
{"type":"particles","props":{
  "shape":"line","density":2,"maxCount":144,"seed":7,
  "velocity":{"x":-18,"y":165},"length":8,"thickness":1,
  "variation":0.25,"color":"#B9DFFF42"
}}
```

| Property | Default | Meaning |
| --- | --- | --- |
| `shape` | `point` | `point` or `line`. Lines follow velocity and stand upright at rest. |
| `thickness` | 1 | Point diameter or line width in logical units, positive through 32. |
| `length` | 8 | Line length in logical units, positive through 128. |
| `velocity` | zero | Logical units per second. Each axis accepts −2048 through 2048. |
| `density` | 1 | Expected count per 100 × 100 logical units, 0–64 including fractions. |
| `maxCount` | 64 | Maximum simultaneously visible particles, 1–256. Crowded fields thin out across the whole viewport. |
| `seed` | 0 | Integer in 0–4294967295. Position and variation are deterministic. |
| `variation` | 0 | 0–1. Quantized size and opacity factors range from 1 − variation to 1. |
| `color` | `$accent` | WoxView color, theme token or light/dark pair. |
| `paused` | false | Hold the field at its current phase until resumed. |

Keep a stable key across updates to pause and resume a field. Resizing a sparse
field reveals new world cells. Near `maxCount`, fixed slots wrap outside the
visible edges so that raster and native playback agree between updates. This
dense pattern adapts to the viewport and may redistribute on resize.
Zero velocity and zero density
request no animation frames. [Theme surfaces](../launcher/theme_motion.md)
also support this node with a shared draw cap and a host-supplied clock.

## Sprite, timeline and timer

`sprite` samples row-major cells from one static `source` image. `columns` and
`rows` are required (1–64 each); `frame` defaults to 0. Logical `style.width` and
`height` determine the displayed cell size, independently of source pixels and
DPI. `flipX` mirrors around the cell center. Keep transparent padding and the
same foot position in each frame to define a stable character anchor.

Named `clips` contain `{name, frames, fps, loop?}`. Select one with `clip`;
otherwise `frame` is used. Clips accept 1–256 frames and 1–60 fps. A finite clip
holds its last frame and stops requesting animation frames. `paused` preserves
the current phase. Image identity remains stable across frame and clip changes.

Every block node accepts a native `timeline` with `duration` in milliseconds,
`keyframes`, optional `loop`, `paused`, `playbackId`, and `elapsed`. Keyframes
start at `at: 0`, end at `at: duration`, and have strictly increasing times.
The destination keyframe selects `curve` for the segment leading to it.
The first curve has no incoming segment. Omit it. Available values are
`linear` (default), cubic `easeIn` and `easeOut`, smoothstep `easeInOut`,
overshooting `easeOutBack` and `step` (hold until the destination time).
For example, `[{"at":0},{"at":500,"curve":"step","rotate":20},{"at":900,"curve":"easeOut","rotate":0}]`
waits 500 ms before snapping to 20 degrees and unwinding over 400 ms.
Opacity, path progress and shape progress stay in [0, 1]. Omitted channels hold their
previous value, initially the node style.
[Morphing paths](#static-and-morphing-vector-paths) and [deformed paths](#bending-several-fills-along-a-spine) also accept `progress`.
They affect paint, not layout or hit testing. Timelines have at most 256
keyframes and last at most 600,000ms. Existing implicit transitions apply first,
then the timeline, then any pulse/spin preset. Inline `span` does not support
this block timeline contract.

```json
{"type":"sprite","key":"character","props":{
  "source":{"imageType":"absolute","imageData":"/path/to/atlas.png"},
  "columns":4,"rows":4,
  "clips":[{"name":"walk","frames":[1,2],"fps":5,"loop":true}],
  "clip":"walk","playbackId":"trip-1",
  "timeline":{"playbackId":"trip-1","duration":2400,"keyframes":[
    {"at":0,"translateX":0,"translateY":0},
    {"at":1200,"translateX":80,"translateY":0},
    {"at":2400,"translateX":80,"translateY":60}
  ]},
  "style":{"width":56,"height":56}
}}
```

**Following a curve.** Add `motionPath` to a block timeline and set
`pathProgress` in at least one keyframe. Each of the 2–64 points is a displacement
from the ordinary position. Combine logical `x` and `y` with percentages
`xPercent` and `yPercent` of the view canvas. Coordinates default to zero and
range from −16384 to 16384. The path adds to style or keyframed translations.
Two points make a line. More points define a uniform Catmull–Rom spline through
the points. A curve can extend beyond its waypoints.

A marker travels a curved route, turns with the tangent and slows near the end.

```json
{"type":"view","props":{
  "style":{"width":16,"height":6,"backgroundColor":"$accent"},
  "timeline":{"duration":2000,
    "motionPath":{"points":[{"y":30},{"xPercent":35,"y":4},{"xPercent":100,"x":-16,"y":40}],
      "orientToPath":true,"paced":true},
    "keyframes":[{"at":0,"pathProgress":0},{"at":2000,"pathProgress":1,"curve":"easeOut"}]}
}}
```

Progress starts at zero, holds across omitted channels and can run backwards.
On a `morph-path` or `path-deform`, `progress` controls the shape independently.
All three path options default to false.

- `closed` connects the last point back to the first with a continuous tangent.
  Use at least three points without duplicating the first. `loop` controls replay.
- `paced` maps progress to approximate distance using 16 samples per segment.
  Linear progress gives roughly constant speed. By default each segment gets
  the same fraction of progress regardless of length.
- `orientToPath` adds the forward tangent angle to `rotate`. Artwork pointing
  right needs no correction. Reversing progress preserves the forward heading.
  The angle is zero at a stationary tangent.

For example, a floating badge can stay upright on a closed loop with
`"motionPath":{"closed":true,"points":[{},{"x":32,"y":8},{"y":24}]}`
and a looping timeline from `pathProgress` 0 to 1. Canvas resize recomputes
the path in logical units at the current phase. Eligible theme decorations
can play the sampled path on a native layer, including tangent rotation
and a separate shape animation. See [theme playback](../launcher/theme_motion.md#playback).

For both sprites and timelines, `elapsed` initializes playback on mount/replay;
it is not a seek command on every tree echo. Change `playbackId` to replay or
seek. Same-key updates preserve the current phase. Changing timeline duration
or loop mode also restarts it; changing a sprite clip starts that clip. All
clocks use the Host's single frame timestamp, so simultaneously mounted clips
and dust timelines with the same elapsed offset stay synchronized. These clocks
schedule no producer callbacks. Window hiding stops rendering; elapsed time
catches up when shown. Use `paused` when playback must remain frozen.

`timer` is a native stopwatch or countdown. It can represent task duration,
workout intervals, a Pomodoro session, or any other elapsed/remaining time.
It has no application-specific labels or business behavior.

| Prop | Meaning |
| --- | --- |
| `direction` | `"up"` (default) or `"down"`. |
| `format` | `"MM:SS"` (default), `"HH:MM:SS"`, `"HH:MM"`, `"HH"`, `"MM"`, `"SS"`, `"SS.SSS"`, `"MM:SS.SSS"`, or `"HH:MM:SS.SSS"`. |
| `elapsed` | Time already consumed, in milliseconds; defaults to 0 in either direction. Initializes a new playback. |
| `duration` | Optional endpoint in milliseconds. Required for countdown or `onComplete`; also caps a count-up timer. Zero means already complete. |
| `running` | Defaults to false: display the supplied elapsed value without a native clock or completion events. True advances natively. |
| `paused` | Freezes a running clock at its current position; false resumes from that position. |
| `playbackId` | Change to restart/seek from the supplied elapsed value. Same-key updates do not restart the clock. |
| `animate` | Defaults to false. True slides/fades changed digits in either direction. |
| `onComplete` | Optional handler, emitted once per mounted playback with `Args: []` when elapsed reaches duration. Never emitted while paused or `running: false`. |

The largest displayed unit is cumulative: `MM:SS` may show `90:00`, `SS` may
show `5400`, and hours never wrap at 24. Units have at least two digits; `SSS`
after the decimal point is three-digit milliseconds. Count-up rounds down to
the displayed precision; countdown rounds up so it never shows zero early.
A countdown clamps at zero, and a bounded count-up clamps at its duration.
Both stop requesting animation frames at the endpoint; completion can occur
between displayed ticks. Millisecond formats sample the frame clock, not a
1,000 Hz producer loop. This is a display component, not a background alarm:
hidden windows stop rendering, catch up when shown, and deliver any completion
then. Removing the timer cancels its pending playback.

Changing format, style, animation, handlers, or an elapsed echo preserves the
clock and does not re-emit completion. Changing direction or duration starts a
new playback, as does changing `playbackId`. To pause and continue, keep
`running: true` and toggle `paused`; `running: false` switches to a producer-owned
snapshot. Use a new `playbackId` when starting another run. `elapsed` and
`duration` accept integer milliseconds from 0 to 31,536,000,000 (365 days);
this bounds input offsets, not the lifetime of an unbounded stopwatch.

Font and color use normal style props, with monospace as the default family and
fixed digit cells. Labels and prefixes belong in adjacent text nodes. Defaults
preserve the original count-up `MM:SS` behavior, including Mole's elapsed display.

Stopwatch with hours and a subsecond initial offset:

```json
{"type":"timer","key":"stopwatch","props":{
  "direction":"up","format":"HH:MM:SS","elapsed":1234,
  "running":true,"playbackId":"session-1","animate":true
}}
```

A 25-minute Pomodoro countdown, resumed with two minutes already consumed:

```json
{"type":"timer","key":"pomodoro","props":{
  "direction":"down","format":"MM:SS","duration":1500000,"elapsed":120000,
  "running":true,"paused":false,"playbackId":"focus-1",
  "onComplete":{"$handler":"focus-complete"}
}}
```

It starts at `23:00`. Toggle `paused` to freeze/resume, or change `playbackId`
and set `elapsed: 0` to start another 25-minute interval. The producer only sends
these state changes; Core owns all ticks. JSON Schema and Core enforce the
duration requirement; SDK types expose the optional fields and format enums.

The Windows renderer retains a shared 32 MiB / 128-entry image LRU, including
medium and large images. Actual native creates/uploads/hits/evictions are
reported in frame metrics; repeated frame regions reuse the atlas texture.
Cache trimming and device recreation release these resources. The source-region
contract is implemented in Windows, macOS, Linux, and the reference renderer.
