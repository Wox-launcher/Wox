<p align="center">
  <a href="https://trendshift.io/repositories/746?utm_source=repository-badge&amp;utm_medium=badge&amp;utm_campaign=badge-repository-746" target="_blank" rel="noopener noreferrer"><img src="https://trendshift.io/api/badge/repositories/746" alt="Wox-launcher%2FWox | Trendshift" width="250" height="55"/></a>
</p>

<p align="center">
<a href="https://github.com/Wox-launcher/Wox/actions"><img src="https://github.com/Wox-launcher/Wox/actions/workflows/build.yml/badge.svg?branch=master" alt="Build status"></a>
<a href="https://github.com/Wox-launcher/Wox/releases"><img src="https://img.shields.io/github/v/release/Wox-launcher/wox" alt="GitHub release"></a>
<a href="https://github.com/Wox-launcher/Wox/releases"><img src="https://img.shields.io/github/downloads/Wox-launcher/Wox/total.svg" alt="Downloads"></a>
</p>

<p align="center"><strong>Latest: v2.5.1 · Dec 2026</strong> · Windows, macOS, and Linux.</p>

![Confetti](./screenshots/confetti.png)

Wox is a **fully native**, open-source launcher for Windows, macOS, and Linux — with GPU rendering on every platform. It is an open-source Raycast / Alfred alternative. Everyday use typically stays around **~150 MB of memory**, so it can live in the background without feeling like another heavy desktop app.

Local search, keyboard-first actions, and an extensible plugin system stay in one focused input.

[Download Wox](https://github.com/Wox-launcher/Wox/releases) · [Browse plugins](https://www.woxlauncher.com/store/plugins) · [Read the docs](https://www.woxlauncher.com/)

https://github.com/user-attachments/assets/15ad1370-bbc0-4f96-8729-56fcc769c41c

## Why Wox

| Feature | Description |
| --- | --- |
| **Fully native** | Full native GPU rendering on macOS, Linux, and Windows — not Electron, not a browser shell. |
| **150 MB memory** | Built to stay light while idle and during everyday queries, so the launcher can stay resident without taxing the machine. |
| **Keyboard-first** | Open apps, find files, run actions, and finish the next step without leaving the input. |
| **Plugin-driven** | Start with built-ins, then extend with Node.js, Python, or script plugins from the store. |

## Install

### Install with a script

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

### Package managers and downloads

| Platform | Method | Command or instructions |
| --- | --- | --- |
| macOS, Linux x64 | Homebrew | `brew install --cask wox` |
| Windows | Winget | `winget install -e --id Wox.Wox` |
| Windows | Scoop | `scoop install extras/wox` |
| Windows | Chocolatey | `choco install wox` |
| Arch Linux | AUR | `yay -S wox-bin` |
| All | Manual | Download the latest stable package from [Releases](https://github.com/Wox-launcher/Wox/releases) and run it directly |

## Documentation

- [Project documentation](https://www.woxlauncher.com/)
- [Plugin store](https://www.woxlauncher.com/store/plugins)
- [Theme store](https://www.woxlauncher.com/store/themes)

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
