<h1 align="center"><img src="./www/docs/public/logo.png" width="28" height="28" alt=""> Wox</h1>

<p align="center"><strong>Your desktop, one shortcut away.</strong></p>

<p align="center">
  An open-source, cross-platform alternative to Raycast and Alfred for <strong>Windows</strong>, <strong>macOS</strong>, and <strong>Linux</strong>.<br>
  Native GPU rendering · ~150 MB typical memory · 100+ plugins with WebAssembly sandboxing
</p>

<p align="center">
  <a href="https://trendshift.io/repositories/746?utm_source=repository-badge&amp;utm_medium=badge&amp;utm_campaign=badge-repository-746" target="_blank" rel="noopener noreferrer"><img src="https://trendshift.io/api/badge/repositories/746" alt="Wox on Trendshift" width="168" height="37"/></a>
</p>

<p align="center">
  <a href="https://github.com/Wox-launcher/Wox/actions"><img src="https://github.com/Wox-launcher/Wox/actions/workflows/build.yml/badge.svg?branch=master" alt="Build status"></a>
  <a href="https://github.com/Wox-launcher/Wox/releases"><img src="https://img.shields.io/github/v/release/Wox-launcher/wox" alt="GitHub release"></a>
  <a href="https://github.com/Wox-launcher/Wox/releases"><img src="https://img.shields.io/github/downloads/Wox-launcher/Wox/total.svg" alt="Downloads"></a>
</p>

<p align="center">
  <strong><a href="https://github.com/Wox-launcher/Wox/releases/latest">Download Wox</a></strong> ·
  <a href="#install">Quick install</a> ·
  <a href="https://www.woxlauncher.com/store/plugins">Explore 100+ plugins</a> ·
  <a href="https://www.woxlauncher.com/">Documentation</a>
</p>

<p align="center">
  <strong>English</strong> · <a href="./README.zh_CN.md">简体中文</a> · <a href="./README.ja_JP.md">日本語</a>
</p>

<p align="center">
  <img src="./screenshots/readme-widgets.webp" width="840" alt="Wox homepage with stock charts, music controls, AI usage gauges, a world clock, and Hacker News">
</p>

<p align="center">
  <sub>Customize your start page with live <a href="https://www.woxlauncher.com/blog/homepage-widgets.html">Homepage Widgets</a> — check stocks, media, AI usage, world clocks, or Hacker News before you even type.</sub>
</p>

## Why Wox

- **True cross-platform, native speed** — One consistent keyboard-first launcher across Windows, macOS, and Linux, built with native GPU rendering (~150 MB typical memory, no Electron overhead).
- **Live Homepage Widgets** — Pin a customizable grid of live cards (stocks, system load, media controls, AI usage gauges, world clocks, and third-party plugin cards) right above your frequent results.
- **Power tools built in, no paywalls** — Search 2M+ files with native previews, browse clipboard & screenshot history with OCR, run an interactive terminal inline, and chat with any AI model using your own keys.
- **100+ plugins with a WebAssembly sandbox** — Review every domain and capability a sandboxed plugin can access before installing, with on-demand execution and per-plugin CPU/memory monitoring.

## See Wox in action

https://github.com/user-attachments/assets/15ad1370-bbc0-4f96-8729-56fcc769c41c

## Everyday workflows

<table>
  <tr>
    <td width="50%" valign="top">
      <strong>Search 2M+ files with native preview</strong>
      <p>Type <code>f *.jpeg</code> and arrow through matches with instant previews for images, PDFs, audio, and video.</p>
      <img src="./screenshots/readme-file-preview.webp" alt="Instant search across 2.39 million files with a live preview of the selected wallpaper">
    </td>
    <td width="50%" valign="top">
      <strong>Run an interactive terminal inline</strong>
      <p>Type <code>&gt; htop</code> (or Bash, Zsh, PowerShell, Python, Node) to run live sessions right in the preview pane with saved history.</p>
      <img src="./screenshots/interactive_shell.webp" alt="Interactive htop terminal session running live inside the Wox preview pane">
    </td>
  </tr>
  <tr>
    <td width="50%" valign="top">
      <strong>Clipboard &amp; screenshot history with OCR</strong>
      <p>Type <code>cb</code> or <code>screenshot</code> to search copied links, text, and images—even text inside images via OCR—then press <kbd>Enter</kbd> to paste directly.</p>
      <img src="./screenshots/readme-clipboard.webp" alt="Clipboard history showing images, text, and a rich link preview card for GitHub">
    </td>
    <td width="50%" valign="top">
      <strong>Bring-your-own-key AI chat</strong>
      <p>Type <code>chat</code> to talk to OpenAI, Claude, Gemini, DeepSeek, or local models—use <code>/</code> for skills and <code>@</code> to attach files or invoke plugins.</p>
      <img src="./screenshots/readme-chat.webp" alt="Wox AI chat answering a live weather query for London with formatted Markdown">
    </td>
  </tr>
  <tr>
    <td width="50%" valign="top">
      <strong>Launch &amp; monitor apps</strong>
      <p>Type <code>app</code> to switch or open apps with live CPU and memory badges, or type <code>time in new york</code> and <code>100 usd to eur</code> for instant answers.</p>
      <img src="./screenshots/readme-app.webp" alt="Wox showing live CPU and memory usage for running apps on macOS">
    </td>
    <td width="50%" valign="top">
      <strong>Emoji picker &amp; instant utilities</strong>
      <p>Type <code>emoji</code> for a fast visual grid, alongside built-in calculator, unit &amp; currency converter, and file-dialog Quick Jump.</p>
      <img src="./screenshots/readme-emoji.webp" alt="Wox emoji picker with frequently used emoji above the full grid">
    </td>
  </tr>
</table>

> **Also built in:** Snippets, Window Management, Screenshot & screen recording with OCR, AI Commands on selected text, and optional end-to-end encrypted Cloud Sync.

## Extend Wox with 100+ sandboxed plugins

Bring your everyday tools—GitHub, 1Password, Obsidian, Todoist, Raindrop.io, Notes, Translate, and more—into one keyboard workflow. Type `wpm install` to browse the [plugin store](https://www.woxlauncher.com/store/plugins).

**Look for the green Sandboxed shield.** Sandboxed plugins run in Wox’s built-in WebAssembly runtime with no direct access to your files, environment variables, or raw network sockets by default. Review required permissions before installing, inspect or revoke allowed domains anytime in **Privacy** settings, and let idle plugins sleep automatically to save memory.

<table>
  <tr>
    <td width="50%" valign="top">
      <strong>Rich plugin workflows</strong>
      <p>Search GitHub issues, inspect Markdown previews, and reply or close issues from the keyboard—while Wox enforces the plugin’s allowed domains.</p>
      <img src="./screenshots/readme-github-issues.webp" alt="The GitHub plugin in Wox showing assigned issues and actions to reply, copy a link, or close an issue">
    </td>
    <td width="50%" valign="top">
      <strong>Visible permissions &amp; resource control</strong>
      <p>Spot sandboxed WASM plugins by the green shield, monitor live CPU and memory per plugin, and stop idle processes automatically.</p>
      <img src="./screenshots/plugin_processes.png" alt="Wox Plugin Processes settings showing the green Sandboxed shield, per-plugin CPU and memory usage, and idle exit timeout">
    </td>
  </tr>
</table>

Build plugins in **Rust (WebAssembly)**, **Node.js**, or **Python**:
[How the sandbox works](https://www.woxlauncher.com/blog/wasm-plugins.html) · [Explore 100+ plugins](https://www.woxlauncher.com/store/plugins) · [Build your own plugin](https://www.woxlauncher.com/development/)

## Themes

Choose from **22+ themes**—dark, light, translucent glass, and custom borders—or craft your own.

<p align="center">
  <img src="./screenshots/readme-theme-green.webp" width="31.5%" alt="Dark green theme with mint borders">
  <img src="./screenshots/readme-theme-knit.webp" width="30.88%" alt="Light Knit theme with a patterned border">
  <img src="./screenshots/readme-theme-dark.webp" width="33.44%" alt="Dark slate theme with a teal selection">
</p>

[Browse themes](https://www.woxlauncher.com/store/themes)

## Install

[**Download the latest release for Windows, macOS, or Linux**](https://github.com/Wox-launcher/Wox/releases/latest) · Latest: v2.5.4 · Dec 2026

### Package managers

| Platform | Method | Command |
| --- | --- | --- |
| macOS, Linux x64 | Homebrew | `brew install --cask wox` |
| Windows | Winget | `winget install -e --id Wox.Wox` |
| Windows | Scoop | `scoop install extras/wox` |
| Windows | Chocolatey | `choco install wox` |
| Arch Linux | AUR | `yay -S wox-bin` |

<details><summary>Install with a script</summary>

**Windows PowerShell**

```powershell
irm https://raw.githubusercontent.com/Wox-launcher/Wox/master/scripts/install/windows.ps1 | iex
```

**macOS**

```bash
curl -q -fsSL --proto-redir '=https' https://raw.githubusercontent.com/Wox-launcher/Wox/master/scripts/install/macos.sh | bash
```

**Linux x64**

```bash
curl -q -fsSL --proto-redir '=https' https://raw.githubusercontent.com/Wox-launcher/Wox/master/scripts/install/linux.sh | bash
```

See the [installation guide](https://www.woxlauncher.com/guide/installation.html#install-script) for requirements and uninstall steps. [View the scripts on GitHub](scripts/install).

</details>

## Contributing

Contributions are welcome through issues, discussions, and pull requests.

- [Reddit](https://www.reddit.com/r/WoxLauncher/)
- [Discord](https://discord.gg/xHAjaCdu4d)
- [Discussions](https://github.com/Wox-launcher/Wox/discussions)
- [Issues](https://github.com/Wox-launcher/Wox/issues)
- [Pull requests](https://github.com/Wox-launcher/Wox/pulls)

## Security & Privacy

- Please report security vulnerabilities privately via [Security Policy](./SECURITY.md) rather than opening a public issue.
- See [Data and Privacy](./DATA_AND_PRIVACY.md) for what Wox records locally in logs, diagnostic summaries, crash archives, and anonymous usage statistics.

## Sponsors

<table>
  <tr>
    <td width="60" align="center">
      <img src="https://github.com/SignPath.png" width="40" alt="SignPath">
    </td>
    <td>
      Free code signing on Windows provided by <a href="https://signpath.io">SignPath.io</a>, with certificates from <a href="https://signpath.org">SignPath Foundation</a>.
    </td>
  </tr>
</table>

## Project Activity

![Repobeats analytics](https://repobeats.axiom.co/api/embed/1d640adea6ab4acf0b5c7142d256ccd61e97ad30.svg "Repobeats analytics image")
