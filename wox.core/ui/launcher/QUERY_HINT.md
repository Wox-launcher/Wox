# Query Hint

## Design principle: continuous input comes first

Query Hint annotates one continuous native text editor. It does not supply query
text or route queries. `text` elements describe fixed spans, `argument` elements
hold freely editable values, and `block` elements are atomic. Invalid annotations
are discarded without rejecting the user's input. Selection, clipboard, undo and
IME use the actual document, never the painted guidance.

## Trigger defaults

Use `DefaultQueryHint` in plugin metadata for shared argument slots, suggestions
and keyword highlighting. It follows user-defined trigger names and aliases.
Global input through `*` never inherits this hint.

Use `TriggerQueryHints` for individual triggers that need a different template.
Each exact hint replaces the entire default. A runtime registration takes over
its trigger's static entry and inherits the default when it omits `QueryHint`.
Unregistering restores the static lookup.

## Keyword highlighting

A trigger or command can declare `Highlights` alone or alongside `Elements`.
This example highlights the operator and colon in `find in:docs`, even if the
user renames `find` to `fs`.

```json
{
  "TriggerKeywords": ["find"],
  "DefaultQueryHint": {
    "Highlights": [
      { "Pattern": "(?i)(?:^|[[:space:]])((?:in|ext):)", "Group": 1, "Kind": "keyword" }
    ]
  }
}
```

Patterns use Go regular expressions on the suffix after the trigger or command.
A matching command with highlights takes priority over its trigger. A paint-only
hint passed directly to `ChangeQuery` matches the complete input. Group zero
(the default) paints the whole match. Empty or unmatched groups are skipped.
Earlier rules win overlaps. Only `keyword` is supported and Wox chooses the
blue for the current theme. Selection takes priority and IME composition
temporarily suspends highlighting. Paint-only rules leave Tab and completion
behavior intact.

Wox considers the first eight rules, up to 512 bytes and 16 capture groups
per pattern, 64 matches per rule and 64 spans per query. Invalid rules are
ignored. Inputs over 8192 UTF-8 bytes skip highlighting.

## Query undo and redo

Query snapshots retain the selected result's exact title, subtitle, and list index.
Undo and redo match that text across new result IDs, preferring the old index
when multiple results match. If no result matches, selection falls back to the
old index, skipping group headers; an unavailable index falls back to the first
selectable result. Partial snapshots and pushed batches keep the target until
the query completes. Explicit result navigation replaces the undo target with
the user's selection. This does not add selection-only undo steps or change the
native text editor's own undo history.

## Suggestions

An argument's optional `Suggestions` list supplies literal, ordered candidate
values. An empty argument displays `created / assigned / search` in the existing
quiet placeholder chip. A nonempty prefix displays the first case-insensitive
match's remaining suffix and the shared Tab glyph. An exact match suppresses
completion even when later candidates extend it. No match leaves input unchanged.

Empty previews contain at most three whole candidates, with ` / …` indicating
more. Reduce the count until the label fits the available logical width. Automatic
command previews sort by Unicode character count, preserving declaration order
for ties; matching always retains the original complete candidate list.

The shared `queryHintSuggestion` decision requires focus, a collapsed selection,
no composition, and the caret at the argument end. The view and key handler use
the same decision. Tab accepts just the suffix as one undoable document edit;
the next Tab navigates arguments normally. Shift+Tab retains backward navigation.

Core-generated command suggestions are the exception: accepting one also appends
a context space and resolves its parameter template, all in one undo step.
The internal `CommandSuggestions` marker survives clones but is not plugin JSON;
ordinary argument suggestions never receive this command-specific behavior.

When there is exactly one command candidate, an empty command value already
offers the entire command as plain ghost text with Tab, without a placeholder
chip. Accepting it still appends a space. Multiple commands and ordinary argument
suggestions require a nonempty prefix before completion is offered.

Paint-only insertion space allows an earlier argument to complete while later
arguments contain text. The view translates pointer positions across that space
before ordinary text hit testing. It never changes the native value, caret or
IME anchor. All measurements are logical units, with the existing viewport clip.
Boundary props contain every paint dependency, including insertion geometry.

## Template resolution

The core first resolves complete commands, then explicit trigger hints. If a
non-global trigger has no explicit hint, its current static and runtime Commands
provide unique primary names in declaration order. Aliases keep their existing
parser behavior. Conflicting trigger owners and global `*` inputs are excluded.

The `disableAutoCommandHint` metadata feature opts a plugin out of generated candidates only.
Explicit trigger and command templates still take precedence. Clipboard opts out;
there is no plugin-specific condition in the shared resolver.

While a trigger hint is active, entering a complete command plus a space can
replace it with a more specific command template. Preserve typed whitespace and
selection through this transition. Existing query generations retain isolated
copies, including suggestion arrays. No persisted-data migration is needed.

See [QueryHint](../../../.agents/skills/wox-plugin-creator/references/query_hint.md)
for declarations, and the focused Query Hint unit and native smoke tests for
editing and paint invariants.
