<h1 align="center"><img src="./www/docs/public/logo.png" width="26" height="26" alt=""> Wox</h1>

<p align="center"><strong>Your desktop, one shortcut away.</strong></p>

<p align="center">
  <a href="https://trendshift.io/repositories/746?utm_source=repository-badge&amp;utm_medium=badge&amp;utm_campaign=badge-repository-746" target="_blank" rel="noopener noreferrer"><img src="https://trendshift.io/api/badge/repositories/746" alt="Wox on Trendshift" width="168" height="37"/></a>
</p>

<p align="center">
  <a href="https://github.com/Wox-launcher/Wox/actions"><img src="https://github.com/Wox-launcher/Wox/actions/workflows/build.yml/badge.svg?branch=master" alt="Build status"></a>
  <a href="https://github.com/Wox-launcher/Wox/releases"><img src="https://img.shields.io/github/v/release/Wox-launcher/wox" alt="GitHub release"></a>
  <a href="https://github.com/Wox-launcher/Wox/releases"><img src="https://img.shields.io/github/downloads/Wox-launcher/Wox/total.svg" alt="Downloads"></a>
</p>

<p align="center">A native, open-source launcher for Windows, macOS, and Linux.</p>

<p align="center">
  <strong><a href="https://github.com/Wox-launcher/Wox/releases/latest">Download Wox</a></strong> ·
  <a href="https://www.woxlauncher.com/store/plugins">Explore plugins</a> ·
  <a href="https://www.woxlauncher.com/">Documentation</a>
</p>

<p align="center">
  <img src="./screenshots/readme-launcher.webp" width="840" alt="Wox showing matching plugin projects for the query wox in a snow-topped launcher">
</p>

## Try it in 30 seconds

Open Wox and type `time in new york` to check the local time before a call. Press <kbd>Enter</kbd> to copy the result.

<p align="center">
  <img src="./screenshots/readme-time.webp" width="840" alt="Wox showing the current time in New York and its UTC offset">
</p>

<table>
  <tr>
    <td width="50%" valign="top">
      <strong>Find and preview images</strong>
      <p>Type <code>f *.jpeg</code> and use the arrow keys to preview each match.</p>
      <img src="./screenshots/readme-file-preview.webp" alt="JPEG search results with a preview of the selected blue wallpaper">
    </td>
    <td width="50%" valign="top">
      <strong>Start an AI chat</strong>
      <p>Once you’ve set up an AI provider, type <code>chat</code> and ask a question.</p>
      <img src="./screenshots/readme-chat.webp" alt="A new Wox chat with controls to select a model or attach a file">
    </td>
  </tr>
  <tr>
    <td width="50%" valign="top">
      <strong>Launch an app</strong>
      <p>Type <code>app</code> to search only applications, then press Enter to open one.</p>
      <img src="./screenshots/readme-app.webp" alt="Wox showing CPU and memory usage for running apps on macOS">
    </td>
    <td width="50%" valign="top">
      <strong>Find an emoji</strong>
      <p>Type <code>emoji</code> to browse the grid, or try <code>emoji smile</code> to narrow it down.</p>
      <img src="./screenshots/readme-emoji.webp" alt="Wox emoji picker with frequently used emoji above the full grid">
    </td>
  </tr>
  <tr>
    <td width="50%" valign="top">
      <strong>Find something you copied</strong>
      <p>Type <code>cb</code> to browse recent images, links, and text. Press Enter to paste.</p>
      <img src="./screenshots/readme-clipboard.webp" alt="Clipboard history with a preview of a copied image">
    </td>
    <td width="50%" valign="top">
      <strong>Reuse a screenshot</strong>
      <p>Type <code>screenshot</code> to preview recent captures. Press Enter to copy one.</p>
      <img src="./screenshots/readme-screenshots.webp" alt="Wox showing recent captures and a preview of the selected screenshot">
    </td>
  </tr>
</table>

## Homepage widgets

Check a teammate’s local time, pause your music, or scan Hacker News before you type a query. Search for `widgets` in Wox to [customize your homepage](https://www.woxlauncher.com/blog/homepage-widgets).

<p align="center">
  <img src="./screenshots/readme-widgets.webp" width="840" alt="Wox homepage with stock charts, music controls, AI usage gauges, a world clock, and Hacker News">
</p>

## Extend Wox with plugins

Plugins bring your tools into Wox with searchable results, previews, and keyboard actions. Type `wpm install` to explore the [plugin store](https://www.woxlauncher.com/store/plugins).

**Look for the green Sandboxed shield.** These plugins run in Wox’s built-in WebAssembly sandbox with no direct access to your files or network by default. Before installing, you can review required permissions and choose which optional ones to grant.

For example, the [GitHub plugin](https://github.com/Wox-launcher/Wox.Plugin.Github) can fetch issues from `api.github.com` and write a link to your clipboard. Wox blocks requests to domains outside the plugin’s allowed list.

<p align="center">
  <img src="./screenshots/readme-github-issues.webp" width="720" alt="The GitHub plugin in Wox showing assigned issues and actions to reply, copy a link, or close an issue">
</p>

Open a sandboxed plugin’s **Privacy** settings to review allowed domains and revoke access to websites or folders you added.

[How the sandbox works](https://www.woxlauncher.com/blog/wasm-plugins.html) · [Build your own plugin](https://www.woxlauncher.com/development/)

## Themes

<p align="center">
  <img src="./screenshots/readme-theme-green.webp" width="31.5%" alt="Dark green theme with mint borders">
  <img src="./screenshots/readme-theme-knit.webp" width="30.88%" alt="Light Knit theme with a patterned border">
  <img src="./screenshots/readme-theme-dark.webp" width="33.44%" alt="Dark slate theme with a teal selection">
</p>

[Browse themes](https://www.woxlauncher.com/store/themes)

## See Wox in action

https://github.com/user-attachments/assets/15ad1370-bbc0-4f96-8729-56fcc769c41c

## Install

[**Download Wox for Windows, macOS, or Linux**](https://github.com/Wox-launcher/Wox/releases/latest) · Latest: v2.5.2 · Dec 2026

Wox is an open-source alternative to Raycast and Alfred. It uses native GPU rendering on all three platforms and typically uses around 150 MB of memory in everyday use.

<details><summary>Install with a package manager</summary>

| Platform | Method | Command |
| --- | --- | --- |
| macOS, Linux x64 | Homebrew | `brew install --cask wox` |
| Windows | Winget | `winget install -e --id Wox.Wox` |
| Windows | Scoop | `scoop install extras/wox` |
| Windows | Chocolatey | `choco install wox` |
| Arch Linux | AUR | `yay -S wox-bin` |

</details>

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
- [Discord](https://discord.gg/WcPAXtY6h)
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
