# 常见问题

## 启动和日志

### Wox 启动不了，先看哪里？

先打开 core 日志：

| 平台 | Core 日志 |
| --- | --- |
| Windows | `%USERPROFILE%\.wox\log\wox.log` |
| macOS | `~/.wox/log/wox.log` |
| Linux | `~/.wox/log/wox.log` |

优先看 `wox.log` 中最新的记录。插件 API 日志也写入这个文件，并带有插件标识。运行时启动或插件 host 出错时，还应检查 `log/hosts` 目录。

> **隐私提示：** 请勿直接把原始 `wox.log` 或 `log/hosts` 文件上传到公开的 GitHub issue（尤其在开启过 `DEBUG` 日志或调试模式后，其中可能包含第三方插件输出或本地路径）。请使用 `feedback` 生成可公开分享的 `summary.json` 摘要包，也可随时通过 `feedback` -> `清理日志` 删除旧日志。详见 [DATA_AND_PRIVACY.md](https://github.com/Wox-launcher/Wox/blob/master/DATA_AND_PRIVACY.md)。

### 如何重置 Wox？

先创建[备份](./plugins/system/backup.md)，并复制到待删除目录之外。退出 Wox 前，确认实际用户数据位置，以及下面的本机数据目录：

| 平台 | 本机数据目录 |
| --- | --- |
| Windows | `%USERPROFILE%\.wox` |
| macOS | `~/.wox` |
| Linux | `~/.wox` |

默认用户数据位于上述目录内的 `wox-user`。如果可执行文件旁存在 `wox-user` 文件夹，会优先使用这份便携数据；否则，`.wox/.userdata.location` 记录实际用户数据路径，该路径也可能指向自定义位置。

退出 Wox，再删除本机数据目录，可以清除其中的日志、缓存、本地备份和默认用户数据。若要完全重置，还需删除位于 `.wox` 之外的实际便携或自定义用户数据目录。只删除 Wox 的数据文件夹，不要删除共用的上级目录。该文件夹中的设置、已安装插件、插件数据和笔记都会丢失。另行配置在外部位置的文件不会随 `.wox` 一起删除。

## 搜索

### 为什么应用、文件或书签搜不到？

- 新安装的应用可能需要几秒钟才完成索引。
- 常规文件索引搜索配置的根目录；Windows Fast Index 搜索已索引的 NTFS 卷，不受文件名根目录限制；内容搜索有独立的根目录。请在文件插件设置中检查当前模式和索引状态。
- 浏览器书签来自受支持的浏览器 profile，浏览器同步可能有延迟。
- 打开对应插件设置，确认插件处于启用状态。

### 为什么结果太杂？

明确使用插件关键字。例如 `f report` 搜文件，`cb report` 搜剪贴板。全局查询会让多个插件一起回答，这是预期行为。

## 插件

### 如何安装下载的 `.wox` 插件？

双击 `.wox` 文件。Wox 会打开插件安装界面，由你确认安装、升级、重装或降级。也可以先选中该文件再按 **选中查询热键**，走的是同一套安装器。

Windows 和 Linux 上，安装或更新 Wox 后需要先启动一次，才会注册 `.wox` 文件关联。

### 插件安装失败怎么办？

1. 确认能访问插件商店和插件 release 地址。
2. 检查插件是否需要 Node.js 或 Python。
3. 打开 Wox 日志目录，查看最新 core 日志和 plugin host 日志。
4. 如果刚安装运行时，重启 Wox 后再执行一次 `wpm`。

### 如何更新插件？

运行 `wpm update` 列出可用更新，然后单独更新插件，或选择全部更新结果。也可以在 **设置 -> 插件 -> 已安装插件** 中管理插件。

## 文件搜索

### Wox 必须安装 Everything 吗？

不必须。Wox 有自己的 File 插件。在 Windows 上可以开启 **Fast Indexing**，技术和 [Everything](https://www.voidtools.com/) 一样，都是读 NTFS 的 MFT 和 USN 日志，因此可以索引整块磁盘，而不必遍历每个文件夹。macOS 和 Linux 仍使用常规的根目录索引。

只有当你想在 Wox 之外也使用 Everything 时，才需要安装 Everything。Fast Index 的设置见 [文件搜索](./plugins/system/file.md#快速索引-windows)。

### macOS 文件搜索为什么提示权限？

macOS 可能会限制 Desktop、Documents、Downloads、外置磁盘等位置。若搜索状态或日志提示权限问题，在 **系统设置 -> 隐私与安全性** 中给 Wox 对应的文件访问权限。

## 自定义

### 如何修改主题？

在 Wox 中运行 `theme`，或打开 **设置 -> 主题**。

### 如何修改快捷键？

打开 **设置 → 热键**，修改主热键、选中查询热键和快捷键查询。支持托盘查询的平台可在 **设置 → 通用** 中配置托盘查询。见[快捷键](./usage/hotkeys.md)。

### Explorer 去哪了？

文件资源管理器搜索已改名为 **快速跳转**，触发关键字是 `jump`。在资源管理器、Finder 或打开/保存对话框中打开 Wox，输入即可跳转。详见 [快速跳转](./plugins/system/explorer.md)。

### 如何反馈问题？

查询 `feedback` 可以生成可分享的诊断摘要、查看崩溃报告、清理日志，或打开 GitHub issue。也可以查询 `doctor` 做常见配置检查。

如果你发现了安全或隐私漏洞，请按 [SECURITY.md](https://github.com/Wox-launcher/Wox/blob/master/SECURITY.md) 指引私密报告，切勿直接提交公开 issue。

## Wayland

### 在 Wayland 下如何使用双修饰键热键或 CapsLock 组合键？ {#wayland-double-modifier-hotkeys}

在 Wayland 下，Wox 无法像在 X11 上那样通过显示服务器全局拦截原始按键事件。为了启用双修饰键热键（如 `ctrl+ctrl`、`shift+shift`）和 CapsLock 组合键热键（如 `capslock+a`），Wox 会直接从 Linux evdev 接口读取键盘事件。

所需权限取决于你要使用哪种热键：

#### 双修饰键热键（如 `ctrl+ctrl`）— 只需要 `input` 组

这授予对 `/dev/input/event*` 设备的读权限。Wox 被动监听键盘事件，不会 grab 或重映射键盘。

```bash
sudo usermod -aG input $USER
```

保存工作后，**重启电脑**，让新增的组成员资格生效，然后打开 Wox。运行 `id -nG`，确认当前会话包含 `input`。

注销并重新登录后，`systemd --user` 仍可能沿用旧的用户组。由这个用户服务管理器启动的桌面和应用，即使在重新登录后也可能继承旧权限。重启电脑可以确保它们使用更新后的组成员资格。

#### CapsLock 组合键（如 `capslock+a`）— 需要 `input` 组，推荐 `uinput` 组

CapsLock 组合键需要 `input` 组（evdev 读取权限）来检测组合键。`uinput` 组**不是**注册或触发热键的必需条件——它仅在组合键触发后用于恢复 CapsLock 状态并删除多打的组合字符。

当 CapsLock 被用作组合键前缀时，由于 Wox 在 Wayland 下无法拦截原始事件，系统会切换 CapsLock 状态。Wox 通过 uinput 虚拟键盘注入一个 CapsLock 按键事件来撤销这个切换。如果没有 uinput，热键仍会触发，但大小写灯可能被切换，并可能在当前输入框里多输入一个字符。

要启用完整的 CapsLock 状态恢复，以普通用户打开终端，复制并运行下面整个代码块即可。它会添加所需的用户组、配置设备权限、加载 `uinput` 并设置开机自动加载。如果某条命令失败，脚本会停止，请先检查错误再继续。

```bash
sudo bash -s -- "$USER" <<'EOF'
set -eu
getent group uinput >/dev/null || groupadd -r uinput
usermod -aG input,uinput "$1"
echo 'KERNEL=="uinput", MODE="0660", GROUP="uinput"' > /etc/udev/rules.d/80-uinput.rules
echo uinput > /etc/modules-load.d/uinput.conf
udevadm control --reload-rules
modprobe uinput
udevadm trigger --action=change /sys/class/misc/uinput
udevadm settle
EOF
```

脚本成功执行后，保存工作并**重启电脑**，让新增的组成员资格生效，然后检查：

```bash
id -nG
ls -l /dev/uinput
test -w /dev/uinput && echo "uinput writable"
```

`id -nG` 应包含 `input` 和 `uinput`，设备应显示 `crw-rw---- root uinput`，最后一条命令应输出 `uinput writable`。确认后打开 Wox，运行 `doctor` 检查权限。

遇到错误时：

- **`udevadm trigger` 报 `No such device`**：先执行 `sudo modprobe uinput`。检查 `/sys/class/misc/uinput` 是否存在，再触发上面的 udev 命令；仅创建组或写入规则不会加载模块。
- **`modprobe` 报 `Module uinput not found`**：检查当前内核是否提供该模块。如果刚升级过内核，先重启到新内核再重试。
- **设备仍是 `root:root` 或没有组写权限**：检查 udev 规则是否保存正确，重新加载规则、触发设备事件并等待 `udevadm settle` 完成。
- **设备权限正确但仍不可写**：用不带用户名的 `id -nG` 检查当前会话的组。`id -nG "$USER"` 显示的是账户配置中的组，可能与当前会话实际生效的组不同。如果账户配置包含 `input` 和 `uinput`，但当前会话没有，请重启电脑；只重开终端或注销后重新登录仍可能沿用旧的用户组。如果当前会话已包含所需的组，只是修改设备权限，则重启 Wox 即可，无需重启电脑。

设置完成后，单独按下 CapsLock 时正常切换大小写；将 CapsLock 用作组合键前缀时，系统的 CapsLock 切换会被自动撤销。普通组合键热键（如 `ctrl+space`）使用当前桌面对应的快捷键后端，不需要上述 evdev 配置。各桌面使用的后端见 [Linux 与 Wayland](../features/linux-wayland.md)。

> **注意：** 上述系统配置需要 `sudo`，但 Wox 本身以普通用户运行，无需额外的系统守护进程。在 CapsLock 组合键流程中，Wox 被动读取 evdev 事件，并通过 uinput 恢复大小写状态、删除多打的组合字符。没有 uinput 时热键仍能触发，但这些恢复操作无法完成。
