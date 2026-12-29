# Creating Themes with AI Agents

Wox uses external AI coding agents to design, validate, and install themes — the same workflow used for plugins.

1. Run `theme create` in Wox (optionally followed by your idea, e.g. `theme create monochrome ink paper`) and press Enter to copy the creation prompt.
2. Paste the prompt into your AI coding agent. It guides the agent to fetch the latest `wox-theme-creator` skill (with a fallback to the copy bundled in your Wox data directory).
3. Enable **Settings → General → Developer → Local HTTP API**. On supported builds, have the agent render the draft with `scripts/preview_wox_theme.py ./theme.json ./preview.png --state searching --time-ms 500 --seed 42`. Compare idle, search, actions and preview scenes before installing. Examine the PNG and the diagnostic hints together.
4. Once the draft is ready, use `scripts/install_wox_theme.py` or `POST /api/v1/themes/install` to install and apply it. Check live transparency and interaction on the target desktop.

See [Local HTTP API](../usage/local-api.md#preview-a-theme) for request and response details.

The built-in Settings Theme Editor and `theme ai` command have been removed. Use **Settings → Installed Themes** to browse, apply, and create Auto (light/dark) theme pairs.
