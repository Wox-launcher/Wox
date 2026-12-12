# Querying

Open Wox, type what you want, then act on the selected result. You do not need every plugin keyword, but keywords are useful when you want one plugin to handle the query.

![Querying in Wox](/images/guide/query.jpg)

## Query Types

| Type | Example | Notes |
| --- | --- | --- |
| Global search | `chrome` | Lets global plugins compete, such as apps, calculator, converter, and web search. |
| Keyword query | `f invoice` | Sends the query to a plugin with a trigger keyword. |
| Command query | `wpm install` | Runs a command inside a plugin. |
| Hinted query | `g` then `Tab` | Fills named inputs for a command or web search template. |
| Selection query | Select text or files, then press the **Selection Hotkey** | Passes your selection to plugins that can act on it. |

## Keywords and Commands

A keyword is the first word in the query. If it matches a plugin trigger, Wox sends the rest of the query to that plugin.

```text
wpm install everything
```

| Part | Meaning |
| --- | --- |
| `wpm` | Plugin Manager trigger |
| `install` | Plugin Manager command |
| `everything` | Search term passed to the command |

Common built-in keywords:

| Keyword | Plugin |
| --- | --- |
| `f` | File search |
| `cb` | Clipboard history |
| `screenshot` | Browse saved captures. Use `screenshot new` to take a screenshot. |
| `jump` | Quick Jump |
| `emoji` | Emoji search |
| `chat` | AI chat |
| `ai` | AI Command |
| `wpm`, `store`, `pm` | Plugin Manager |
| `calculator` | Calculator explicit mode |
| `h` | Query history |

## Query Hints

Some commands collect more than one value. After you type the keyword and a space, Wox can show named slots such as `query` or `page`.

![Query hints for a web search template](/images/query-hint.jpg)

- `Tab` / `Shift+Tab` move between slots.
- Each slot can contain spaces.
- Single-input searches still accept the entire text after the keyword.

Web Search templates can insert clipboard text. To pass a selection, use the Selection Hotkey or include `{wox:selected_text}` or `{wox:selected_file}` explicitly in a [Query Hotkey](./hotkeys.md#query-hotkeys). The main hotkey skips selection capture. See [Web Search](../plugins/system/websearch.md).

## Shortcuts

| Shortcut | Description |
| --- | --- |
| Windows: `Alt + Space` | Toggle Wox visibility |
| macOS: `Command + Space` | Toggle Wox visibility |
| Linux: `Ctrl + Space` (`Alt + Space` on Omarchy) | Toggle Wox visibility |
| `Esc` | Hide Wox or go back from a nested view |
| `Up` / `Down` | Move through results |
| `Enter` | Run the selected result's primary action |
| Windows/Linux: `Ctrl + K`; macOS: `Command + K` | Open the Action Panel. Change this in Settings. |
| Windows/Linux: hold `Alt` then `1`-`9`; macOS: hold `Command` then `1`-`9` | Run a visible result by its number |
| `Tab` | Complete a suggested query, or move to the next query hint |
| `Shift+Tab` | Replace the query with the selected result title, such as a calculator result, or move to the previous query hint |

The main hotkey, selection hotkey, query hotkeys, and tray queries are covered in [Hotkeys](./hotkeys.md).
