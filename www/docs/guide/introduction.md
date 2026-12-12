# Introduction

Wox is a keyboard-first launcher for Windows, macOS, and Linux. Use it to open apps, find files, take screenshots, search the web, reuse clipboard history, talk to AI models, and extend the launcher with plugins.

Read [Rediscover Wox v2](/blog/rediscover-wox-v2) for the story behind the rewrite and a look at what Wox can do today.

The core app stays small. Built-in plugins cover daily work; the store and SDKs add the rest.

## What Wox is good at

- **Opening things quickly**: apps, folders, files, bookmarks, URLs, and system actions.
- **Act on search results** by copying text, revealing a file, or opening it in another app. With the [Notes plugin](/features/notes) enabled, you can also save supported results to a note.
- **Keeping local workflows close**: clipboard history, calculator, converter, file search, screenshots, and window layouts are built in.
- **Letting plugins do the custom work**: install community plugins, or ask an AI agent to [create one](/development/).
- **Staying portable**: Wox stores user data under `~/.wox` on macOS/Linux and `%USERPROFILE%\.wox` on Windows.

## How queries work

Wox routes what you type to plugins.

Some plugins listen globally. App search, calculator, converter, and web search can show results without a keyword. Other plugins use an explicit trigger:

| Example | What it does |
| --- | --- |
| `f invoice` | Search files |
| `cb token` | Search clipboard history |
| `wpm install` | Search the plugin store |
| `chat explain this` | Start an AI chat |

When a result is selected, press `Enter` for the primary action or open the [Action Panel](./usage/action-panel.md) for more choices.

Scripts can use a [deep link](./usage/deep-link.md) to show a query in Wox. Development builds also provide a [Local HTTP API](./usage/local-api.md) to get results as JSON and run actions.

## Recommended first pass

1. [Install Wox](./installation.md).
2. Open Wox with the default hotkey: `Alt + Space` on Windows, `Command + Space` on macOS, or `Ctrl + Space` on Linux (`Alt + Space` on Omarchy).
3. Type an application name to confirm app search.
4. Read [Querying](./usage/querying.md) for keywords, query hints, and fallback results.
5. Open **Settings -> Plugins**, or pick a built-in plugin from the sidebar, when you want to tune a workflow.
