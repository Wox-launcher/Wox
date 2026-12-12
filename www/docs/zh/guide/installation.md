# 安装

优先选择你平时管理桌面应用的方式。包管理器更适合后续升级；Release 可执行文件更适合需要便携目录的场景。Wox 默认使用稳定版更新通道。

## 使用脚本安装 {#install-script}

### Windows x64

在 PowerShell 中运行。

```powershell
irm https://raw.githubusercontent.com/Wox-launcher/Wox/master/scripts/install/windows.ps1 | iex
```

安装完成后，从开始菜单打开 Wox。可执行文件位于 `%LOCALAPPDATA%\Programs\Wox`。

### macOS 12 或更高版本

```bash
curl -q -fsSL --proto-redir '=https' https://raw.githubusercontent.com/Wox-launcher/Wox/master/scripts/install/macos.sh | bash
```

安装完成后，从 `~/Applications` 打开 `Wox.app`。

### Linux x64

```bash
curl -q -fsSL --proto-redir '=https' https://raw.githubusercontent.com/Wox-launcher/Wox/master/scripts/install/linux.sh | bash
```

安装完成后，从应用菜单打开 Wox。脚本会在安装前检查 Wox 所需的系统库。若提示缺库，可以试用同一版本的 AppImage。脚本使用 `$XDG_DATA_HOME`，默认为 `~/.local/share`。

通过脚本安装后，在 Wox 中输入 `update` 即可检查并安装更新。

## 包管理器

| 平台 | 方式 | 命令 |
| --- | --- | --- |
| macOS、Linux x64 | Homebrew | `brew install --cask wox` |
| Windows | Winget | `winget install -e --id Wox.Wox` |
| Windows | Scoop | `scoop install extras/wox` |
| Arch Linux | AUR | `yay -S wox-bin` |
| Debian / Ubuntu | `.deb` | 从 [Releases](https://github.com/Wox-launcher/Wox/releases) 下载 `wox-linux-amd64.deb`，然后执行 `sudo apt install ./wox-linux-amd64.deb` |
| Fedora / RHEL | `.rpm` | 从 [Releases](https://github.com/Wox-launcher/Wox/releases) 下载 `wox-linux-amd64.rpm`，然后执行 `sudo dnf install ./wox-linux-amd64.rpm` |
| openSUSE | `.rpm` | 从 [Releases](https://github.com/Wox-launcher/Wox/releases) 下载 `wox-linux-amd64.rpm`，然后执行 `sudo zypper install ./wox-linux-amd64.rpm` |

在 Linux x64 上，Homebrew 默认将 AppImage 安装到 `~/Applications/Wox.AppImage`。Homebrew 7.0.12 或更高版本还会将 Wox 添加到应用菜单。[Homebrew 7.0.12 发布说明](https://github.com/Homebrew/brew/releases/tag/7.0.12)

通过 Homebrew 安装 Wox 后，运行 `brew upgrade --cask wox` 即可更新。

安装完成后，从应用启动器打开 Wox，或运行一次已安装的可执行文件。首次启动时 Wox 会创建用户数据目录。

## 手动下载

如果你的平台暂时没有包管理器入口，或你希望把 Wox 放在固定目录中运行，可以从 [GitHub Releases](https://github.com/Wox-launcher/Wox/releases) 下载最新稳定版安装包。

## 更新通道

Wox 默认只接收稳定版。要试用测试版，请打开 **设置 → 更新 → 更新通道**，选择 **测试版通道**。此通道也会收到后续的稳定版。

Linux 上由 Homebrew 管理的 AppImage 不提供应用内通道切换。输入 `update` 可复制升级命令 `brew upgrade --cask wox`，在终端执行即可。

### Windows

1. 从 Releases 下载 `wox-windows-amd64.exe`。
2. 将它放到你自己管理的目录，例如 `C:\Tools\Wox`。
3. 运行下载的可执行文件。

如果希望设置和插件跟着这份副本走，请在第一次启动前，在可执行文件旁边建一个 `wox-user` 文件夹。见[便携用户数据](#便携用户数据)。

如果 Windows SmartScreen 弹出确认，请先确认文件来自官方 Wox Release 页面。

### macOS

Wox 要求 macOS 13 Ventura 或更高版本。macOS 12 Monterey 用户可使用 [Wox 2.4.9](https://github.com/Wox-launcher/Wox/releases/tag/v2.4.9)。

1. 从 Releases 下载 macOS 磁盘镜像。
2. 打开镜像，把 Wox 拖入 `Applications`。
3. 从 `Applications` 启动 Wox。

如果 macOS 第一次阻止启动，可以在 Finder 中右键 Wox，选择 **打开**，再在确认弹窗中继续。

### Linux

1. 优先使用安装包：
   - Debian / Ubuntu：从 Releases 下载 `.deb`，执行 `sudo apt install ./wox-linux-amd64.deb`
   - Fedora / RHEL：从 Releases 下载 `.rpm`，执行 `sudo dnf install ./wox-linux-amd64.rpm`
   - openSUSE：从 Releases 下载 `.rpm`，执行 `sudo zypper install ./wox-linux-amd64.rpm`
   - Arch Linux：从 AUR 安装 `wox-bin`
   - AppImage：下载 `wox-linux-amd64.AppImage`，赋予执行权限后直接运行
2. 也可以从 Releases 下载 `wox-linux-amd64`，放到稳定目录中，赋予执行权限后运行。

如果二进制或 AppImage 没有执行权限：

```bash
chmod +x ./wox-linux-amd64
# 或
chmod +x ./wox-linux-amd64.AppImage
```

## 用户数据

默认情况下，Wox 使用以下本机数据目录：

| 平台 | 本机数据目录 | Core 日志 |
| --- | --- | --- |
| Windows | `%USERPROFILE%\.wox` | `%USERPROFILE%\.wox\log\wox.log` |
| macOS | `~/.wox` | `~/.wox/log/wox.log` |
| Linux | `~/.wox` | `~/.wox/log/wox.log` |

设置、插件和用户数据库默认位于本机数据目录内的 `wox-user`。自定义用户数据路径记录在 `.wox/.userdata.location`；便携模式优先使用可执行文件旁的 `wox-user`。迁移前请确认实际使用的目录，操作步骤见[备份与恢复](./plugins/system/backup.md)。

### 便携用户数据

在启动某一份 Wox 之前，先在可执行文件旁边建一个 `wox-user` 目录。Wox 会把设置、插件、主题和用户数据库放在这个目录里。

日志、插件 host、缓存、模型和文件索引仍留在上面的本机数据目录中。这些文件换一台电脑通常不能共用。Wox 不会自己在可执行文件旁边创建 `wox-user`。退出 Wox 后，将该目录移走或重命名，便会回到普通的用户数据位置，同时保留便携数据。

## 卸载

先删除应用本体，再决定是否保留用户数据。完全重置前，请按照[常见问题中的重置步骤](./faq.md)备份并确认实际用户数据路径；只删除 `.wox` 不会清除外部的便携或自定义用户数据。

### Windows

- 如果通过脚本安装，请删除 `%LOCALAPPDATA%\Programs\Wox\wox.exe` 和当前用户开始菜单中的 Wox 快捷方式。重新安装前请移除空的 `Wox` 目录。
- Winget：`winget uninstall -e --id Wox.Wox`
- Scoop：`scoop uninstall wox`
- 手动安装：删除下载的可执行文件
- 清理本机数据：备份后删除 `%USERPROFILE%\.wox`

### macOS

- 如果通过脚本安装，请移除 `~/Applications/Wox.app`。
- Homebrew：`brew uninstall --cask wox`
- 手动安装：从 `Applications` 删除 Wox
- 清理本机数据：备份后删除 `~/.wox`

### Linux

- 如果通过脚本安装，请从 `$XDG_DATA_HOME`（默认 `~/.local/share`）删除 `wox/wox`、`applications/io.github.WoxLauncher.Wox.desktop` 和 `icons/hicolor/256x256/apps/io.github.WoxLauncher.Wox.png`。重新安装前请移除空的 `wox` 目录。
- Homebrew：`brew uninstall --cask wox`
- AUR：用你的 AUR helper 或包管理器移除 `wox-bin`
- Debian / Ubuntu：`sudo apt remove wox`
- Fedora / RHEL：`sudo dnf remove wox`
- openSUSE：`sudo zypper remove wox`
- 手动或 AppImage 安装：删除二进制或 AppImage 文件
- 清理本机数据：备份后删除 `~/.wox`
