# AI Commands

AI Commands turn a saved prompt into a reusable Wox command. They are useful when you often send the same kind of text to a model: rewrite selected text, summarize a diff, translate a paragraph, or explain an error.

Configure [AI Settings](./settings.md) first.

![An AI Command in Wox](/images/guide/plugin_aicommand.jpg)

## Create a Command

1. Open **Settings -> Plugins -> AI Command**.
2. Open the command list.
3. Add a command with a name, query keyword, model, and prompt.
4. Use `{wox:input_text}` in the prompt where Wox should insert your input. Existing `%s` prompts remain supported.

To pass the current selection, use a query such as `ai translate {wox:selected_text}` in a Query Hotkey. The command receives that text through `{wox:input_text}`.

## Model parameters

Each command can use different settings for the same model. **Thinking Mode** appears for providers with a separate on/off switch. Turning thinking off clears the command’s reasoning effort.

**Reasoning Effort** appears when the provider or [cached model catalog](../plugins/system/chat.md#model-information) lists levels supported by the selected model and its Wox adapter. Wox shows the levels in the order received. **Provider Default** leaves the effort unset, so the provider’s settings apply. If the model catalog has no levels, you can still set parameters for API models under **Advanced → Additional request parameters (JSON)**.

Enter a JSON object or leave the field blank. For example, an endpoint that supports both fields can receive:

```json
{
  "reasoning_effort": "high",
  "thinking": { "type": "enabled" }
}
```

Wox preserves JSON types. With the [Responses API](settings.md#openai-and-compatible-hosts), Wox maps `reasoning_effort` to `reasoning.effort` and `max_tokens` or `max_completion_tokens` to `max_output_tokens`. Use only one spelling per parameter. Wox manages `input`, `instructions`, `store` and conversation state. Check your endpoint’s parameter names when changing models. Installed CLI providers do not use this field.

Wox rejects fields it already sets, including explicit thinking or effort choices. To set one of those fields in JSON, first return its control to **Provider Default**. You can specify other `reasoning` fields alongside the selected effort. The keys `model`, `messages`, `stream`, `tools`, `tool_choice`, `functions`, and `function_call` are always reserved. The provider can reject unsupported parameters when you run the command.

## Example: Commit Message From a Diff

Command settings:

| Field | Value |
| --- | --- |
| Name | `git commit msg` |
| Query | `commit` |
| Vision | `No` |

Prompt:

```text
Write a Git commit message for this diff.

Rules:
- First line: imperative mood, 50 characters or fewer.
- Then a blank line.
- Then 2-3 bullet points explaining the concrete changes.
- Output only the commit message.

Diff:
{wox:input_text}
```

Add a macOS shell helper:

```bash
commit() {
  local input
  input="$(cat)"
  python3 -c 'import sys, urllib.parse; print("wox://query?q=ai%20commit%20" + urllib.parse.quote(sys.stdin.read()))' <<< "$input" | xargs open
}
```

Use it from a Git repository:

```bash
git diff | commit
```

Wox opens with the diff in the query box. Press `Enter` to run the command.

## Silent Commands

Set the AI command’s **Default Action** to **Run And Show** to see the answer in an overlay. Create a [Query Hotkey](../usage/hotkeys.md#query-hotkeys), choose **Silent Run**, and include the input in the query.

- For a selected diff, use `ai commit {wox:selected_text}`.
- For a copied diff, use `ai commit {wox:clipboard_text}`.

`ai commit` alone prompts for input. The same pattern works for translation with `ai translate {wox:selected_text}`.

## Good Command Prompts

- Say what the output should be.
- Say what should not be included.
- Keep reusable rules in the saved prompt and pass only the changing input at runtime.
- Do not pass private content to online providers unless that is acceptable for your workflow.
