# Plugin Manager

Plugin Manager installs, updates, and inspects plugins. Triggers are `wpm`, `store`, and `pm`.

![The Plugin Manager](/images/guide/plugin_wpm.jpg)

## Quick Start

```text
wpm
wpm install
wpm install everything
```

| Query | Use |
| --- | --- |
| `wpm` | List commands: install, update, uninstall, and create |
| `wpm install` | Browse store plugins |
| `wpm install <name>` | Search the store and install |
| `wpm update` | List available plugin updates; update one or all |
| `wpm uninstall` | List installed plugins for removal |
| `wpm create [idea]` | Copy the prompt into your AI coding agent (optionally including your plugin idea) |
| Double-click a `.wox` file | Open the same local installer |

Actions can install, update, uninstall, open the plugin website, or copy an AI prompt for creating a plugin.

## Runtimes and automatic updates

Node.js and Python plugins need those runtimes. If an interpreter was just installed, open **Settings -> Plugins -> Runtime Settings** and refresh its status, or configure its executable path.

Starting with v2.5.2-beta.1, Node.js and Python plugins can start on demand and stop when idle. For plugins that need to keep listening for events, enable **Background running** in their settings.

This release also includes a WebAssembly (WASM) runtime. [WASM plugins](/blog/wasm-plugins) require no extra setup. Review the requested domains and permissions during installation.

Under **Settings → Plugins → Installed Plugins → Wox Plugin Manager**, turn on **Auto upgrade plugins** to update enabled WASM plugins in the background. This option is off by default. Updates that request additional permissions always need your approval. Review them with `wpm update`.

See the [plugin store](/store/plugins) and [how to create a plugin](/development/).
