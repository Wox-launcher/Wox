# QueryHint

`QueryHint` is optional semantic background guidance for `input` queries. It can carry actual argument values, but must never turn continuous input into a mandatory form. Preserve normal caret movement, cross-element selection, deletion, clipboard, undo and IME behavior. Tab is optional. When editing invalidates a semantic boundary, keep the user's text and discard unreliable metadata rather than blocking input.

- Declare suffix elements in `Commands[].QueryHint` (`Aliases` share the same trigger). Wox inserts the matched command prefix with reserved ID `command`. Static metadata and `RegisterQueryCommands` / `register_query_commands` use the same model.
- Declare `TriggerQueryHints` in `plugin.json` (map from trigger keyword to `QueryHint`) when a trigger keyword needs inline hints directly without a separate `Command`.
- `ChangeQuery` always requires `QueryType` and complete `QueryText` for input, or complete `QuerySelection` for selection. `QueryHint` is optional visual enhancement, never a replacement for query content. An input hint must describe exactly the supplied text, including trigger keyword, command, separators and values. An invalid or mismatching hint is ignored; the supplied `QueryText` is used unchanged. Explicit `QueryText: ""` remains valid for clearing. Python uses `ChangeQueryParam(query_type=QueryType.INPUT, query_text="set volume 50", query_hint=QueryHint(elements=[...]))`; `QueryHint` and `QueryElement` are SDK exports.
- Elements have nonempty, unique `Id` values. `text` uses `Text` (including explicit separators); `argument` uses `Value`, optional `Placeholder`, optional `Required`, and optional `Suggestions`; `block` uses atomic `Value`. A highlighted argument remains freely editable.
- `Suggestions` is an optional ordered list of literal candidate values for an `argument`. When the argument is empty, Wox displays up to three candidates (for example `created / assigned / search`, adding ` / …` when more exist) inside the quiet placeholder chip. When the user types a non-empty prefix, Wox shows the first case-insensitive match's remaining suffix with a Tab glyph and accepts that suffix in one undoable edit. An exact match suppresses completion even when later candidates extend it.
- Placeholders support `i18n:` and never enter the query value or clipboard. `Required` is descriptive: validate empty values and business constraints before offering or executing actions. Querying itself must not perform the action.
- Read values by ID from `query.QueryHint.Elements` (Node.js) or `query.query_hint.elements` (Python). Keep legacy `Search` / `search` parsing when the hint is absent; an empty argument is not an absent hint. Wox supplies a lossy plain-text projection in existing query fields; do not reconstruct boundaries from it.
- Complete commands preview hints; space or Tab activates the template. Whole-command paste into ordinary text is not parsed into arguments. Reopening selects the entire query for replacement; undo and history preserve hints when possible.
- Keep the list flat; no nested elements, dropdowns, custom rendering or inline markup. Hints never carry plugin identity or create a scope. Routing uses the normal query text and explicit `QueryScope`; complete instances must include the trigger keyword when needed (for example `gh issues `). If both text and a hint are passed to `ChangeQuery`, the explicit query text remains authoritative; the hint must match it.
- **Runtime note**: Rust's `QueryHintElement` currently does not expose a `suggestions` field and has no dynamic command registration API. Rust/WASM plugins declare `Commands[].QueryHint`, `TriggerQueryHints`, and `Suggestions` statically in `plugin.json`.
- Use SDK or single-file SDK APIs. Verify the first supporting Wox/SDK release before setting distribution requirements; the single-file runtime version floor alone is insufficient.
- Validate blank/valid/invalid arguments, multiple arguments, whole-query replacement after reopen, undo and the legacy path. Set Volume is the first built-in example.

Example command suffix (Wox adds the command text):

```json
{
  "Command": "set-volume",
  "Aliases": ["set volume", "volume"],
  "QueryHint": {
    "Elements": [
      { "Id": "volume", "Kind": "argument", "Placeholder": "Volume (0–100)", "Required": true }
    ]
  }
}
```

Example `TriggerQueryHints` with ordered `Suggestions` (no extra `Command` required):

```json
{
  "TriggerKeywords": ["gh"],
  "TriggerQueryHints": {
    "gh": {
      "Elements": [
        {
          "Id": "filter",
          "Kind": "argument",
          "Placeholder": "Filter",
          "Suggestions": ["created", "assigned", "review"]
        }
      ]
    }
  }
}
```
