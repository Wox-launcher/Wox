---
title: "Why Wox Is Adding WebAssembly Plugins"
description: "Built-in WebAssembly plugins bring zero-setup installs, enforced sandbox permissions, and lighter memory use without replacing Node.js or Python."
date: 2026-12-07
category: product
cover: /images/blog/wasm-plugins.webp
coverDark: /images/blog/wasm-plugins-dark.webp
coverAlt: "A flat illustration of a modular plugin tile inside a protective shield next to a launcher search bar"
---

# Why Wox Is Adding WebAssembly Plugins

In [Keeping Wox Simple](/blog/a-smaller-core-with-plugins), we talked about leaving specialized features to plugins so the everyday launcher stays focused.

When plugins take on more of that work, relying only on Node.js and Python runs into three practical barriers:

1. **Runtime setup**: Installing a small plugin for currency conversion, RSS feeds, or icon search often requires setting up Node.js or Python first and dealing with versions and dependencies.
2. **Broad host trust**: Node.js and Python plugins run with the same filesystem, environment, and network access as your system account. As more community plugins appear, it is hard to tell which files a plugin reads or which servers it contacts.
3. **Process overhead**: Even with per-plugin process isolation and on-demand startup, each active plugin still carries a separate Node.js or Python interpreter process.

Starting with `v2.5.2-beta.1`, Wox includes a built-in **Wox WASM** (WebAssembly) plugin runtime.

## Zero setup and lighter on-demand execution

WASM plugins run inside Wox's embedded `wazero` runtime. There is no external Node.js or Python runtime to install, no extra interpreter process to spawn, and consistent behavior across Windows, macOS, and Linux.

For everyday use, two things change right away:

- **Ready after download**: Installing a WASM plugin does not depend on local developer tools. You can filter by `Wox WASM` in the plugin catalog to find plugins that need no external runtime.
- **Lighter footprint with clear accounting**: WASM plugins start on demand and go back to sleep when idle, using a local compilation cache for faster wake-ups. In **Wox Doctor**, active and peak memory for in-process WASM plugins are tracked per plugin rather than hidden inside a shared host total.

## A default-zero sandbox with visible permissions

WASM plugins run in a stripped-down WASI environment where direct host filesystem access, environment variables, and raw network sockets are turned off by default. Everything a plugin wants to reach must be declared under `Permissions` in `plugin.json` and enforced by Wox Core:

- **Domain allowlists** apply to every HTTP request and redirect. Plugins declare hosts such as `api.example.com` or `*.example.com` in `Permissions.Network`. Plugins that declare `Permissions.AllowCustomNetwork` can also ask you to approve additional hosts at runtime. Wox blocks requests to hosts outside these two lists.
- **Explicit capabilities**: Sensitive actions—writing to the clipboard, opening URLs, playing audio, scheduling alarms, opening custom windows, or reading and opening user-selected folders—must be declared individually.
- **Folder access** is limited to paths you specify in plugin settings or approve at runtime. `filesystem_read` allows reading and `open_folder` allows opening a folder. Neither grants write access. Default paths in `plugin.json` grant no access on their own.
- **Safe custom URL schemes**: Plugins can declare app schemes such as `obsidian` in `URLSchemes`, while dangerous or script schemes like `file` and `javascript` are rejected.

You can verify these boundaries directly in the Wox UI:

- In the Plugin Store and Installed list, WASM plugins display a green **Sandboxed** shield badge.

![Wox Installed Plugins list highlighting the green Sandboxed shield icon and Wox WASM runtime label](/images/blog/wasm-green-icon.png)

- In a plugin's **Privacy** section, you can inspect the **WebAssembly Sandbox** notice, declared network domains, capabilities, and any custom domains or paths you approved at runtime, with a **Revoke** button next to each custom grant.

![The Privacy section in Iconify's plugin details showing WebAssembly Sandbox isolation and allowed network domains](/images/blog/wasm-privacy.png)

If you also want launcher-wide controls over offline usage and local history, this pairs naturally with the options covered in [How Wox Protects Your Privacy](/blog/wox-privacy-settings).

## Safer background auto-upgrades

Silent auto-updates are risky when a plugin has full host access, because a new release could start contacting an unfamiliar server or reading new local paths without notice.

Because WASM permissions are enforced by Wox Core, updates split cleanly into two paths:

- **No new permissions**: When **Auto upgrade plugins** is enabled, Wox can update enabled WASM plugins in the background automatically.
- **New permissions requested**: If a new version asks for an additional domain, capability, or path access, Wox holds the update for your manual confirmation.

You get routine bug fixes and updates without losing control over what a plugin is allowed to touch.

## What fits inside the sandbox—and what stays outside

A strict sandbox does not mean plugins are limited to toy lookups. Wox provides a controlled set of built-in capabilities for WASM plugins:

- **Isolated storage and cache**: Each plugin gets its own sandboxed SQLite database and machine-local rebuildable cache for search indexes, icon catalogs, or offline data.
- **Resumable downloads and archive reading**: Plugins can run background downloads from allowlisted domains and read `.zip` or `.tar.gz` archives sequentially without touching the host filesystem.
- **UI, schedules, and audio**: Plugins can render `WoxView` previews, open custom windows, run scheduled tasks, set persistent alarms across restarts, and play sound effects or ambient audio.
- **AI tools and authorized folders**: Plugins can declare static `PluginTools` for AI Chat and read notes or config files inside folders you explicitly authorize.

At the same time, WASM does not replace Node.js or Python. Each runtime has a clear role:

| Comparison | Wox WASM plugins | Node.js / Python plugins |
| --- | --- | --- |
| Runtime setup | Built into Wox; no external dependencies | Requires a local or managed Node.js / Python runtime |
| Permissions & isolation | Default-zero sandbox enforced by Wox Core | Runs with full user-account host privileges |
| Auto-upgrades | Supported in background when no new permissions are added | Updates require trusting full host-level code |
| Best suited for | API queries, RSS readers, icon/color search, audio/alarms, authorized-folder notes | Arbitrary disk access, local CLI tools (e.g. `git`, `ffmpeg`), OS-specific native APIs |

Plugins that invoke local CLI tools, operate across arbitrary directories, or rely on native system libraries continue to belong in Node.js or Python. Plugins that do not need full host access are simpler to install and safer to trust in WASM.

## What comes next

Heading into `v2.5.2`, our Rust WASM SDK (`wox.plugin.rust`, targeting `wasm32-wasip1`) is now the default recommendation for new packaged plugins whose features fit inside the sandbox. Existing Node.js and Python plugins remain supported and will continue working as before.

Over time, we also plan to gradually migrate suitable official plugins to WASM, so more everyday plugins work out of the box with clear, inspectable permissions.
