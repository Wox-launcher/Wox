# 快捷键

Wox 有一个主启动热键，也可以再为准备好的查询绑定快捷键。在 **设置 -> 热键** 中修改。

## 主热键

默认切换快捷键：

| 平台 | 默认 |
| --- | --- |
| Windows | `Alt + Space` |
| macOS | `Command + Space` |
| Linux | `Ctrl + Space`（Omarchy 上为 `Alt + Space`） |

选中文本或文件后，按 **选中查询热键** 将选中内容传给 Wox。按主热键只会打开或隐藏 Wox，不会读取选区。Wayland 下，选中查询支持 KDE Plasma 和 Omarchy 的 Hyprland 会话。

在 macOS 上，如果录制热键时提示权限，需要授予辅助功能权限。在 Linux Wayland 上，`Ctrl + Space` 这类普通组合使用当前桌面的快捷键后端；双修饰键和 CapsLock 组合需要额外输入权限。见 [Wayland 常见问题](../faq.md#wayland-double-modifier-hotkeys)。

## 全屏应用

开启 **设置 -> 热键 -> 全屏时忽略快捷键** 后，前台窗口全屏时不会响应主热键、选中热键和查询快捷键。此选项默认关闭，普通最大化窗口不受影响。插件热键独立于此启动器设置。

全屏检测支持 Windows、安装了 `xprop` 的 Linux X11 和安装了 `hyprctl` 的 Hyprland。macOS 不显示此选项。其他 Wayland 桌面或缺少所需 Linux 命令时，开关不可用。检测失败时快捷键仍可用。

此选项只阻止 Wox 执行动作，不注销快捷键，因此不保证前台应用能够收到这些按键。

## 快捷键查询

快捷键查询把一个快捷键绑定到一段查询。不用先打开 Wox 再输入 `x ` 或 `window group Work`，按一下就能执行。

打开 **设置 -> 热键 -> 快捷键查询**，新增一行，并从预设开始：

| 预设 | 用途 |
| --- | --- |
| 普通查询 | 显示启动器并执行查询 |
| 预览查询 | 隐藏查询框和工具栏，适合 WebView 面板和文件预览 |
| 静默执行 | 查询只返回一个结果时，直接执行默认动作，不显示启动器 |
| 自定义 | 保留预设默认值，再覆盖位置、宽度、结果数或界面元素 |

之后仍可以覆盖窗口位置、宽度、结果数，以及查询框和工具栏是否显示。

编辑快捷键查询时，点击 **测试此查询** 即可试运行。

### 示例

| 查询 | 快捷键会做什么 |
| --- | --- |
| `app launchpad` | 打开应用网格 |
| `x ` | 打开紧凑的 X 面板（先在网页搜索中配置固定网址、启用默认 WebView，并保留关键词后的空格） |
| `window group Work` | 恢复已保存的工作区 |
| `ai translate {wox:selected_text}` | 翻译当前选中文本 |

静默翻译也是同一套做法：先创建一个 AI 命令，再用 **静默执行** 预设绑定快捷键。见 [AI 命令](../ai/commands.md)。

## 托盘查询

在 **设置 → 通用 → 托盘查询** 中添加图标和查询。点击托盘或菜单栏图标，Wox 就会在图标附近打开并执行查询。

Linux 仅在 Omarchy 的 Hyprland 会话中支持托盘查询，且 `DESKTOP_SESSION` 需为 `omarchy`。

常见用途包括打开仪表盘、WebView 站点、剪贴板历史（`cb`）或已启用的[笔记插件](/zh/features/notes)（`note`）。

## 其他内置热键

| 功能 | 位置 |
| --- | --- |
| 打开操作面板 | 默认 `Ctrl+K`（macOS 上为 `Cmd+K`）；可在 **设置 -> 热键** 中修改 |
| 切换预览 | `Ctrl+P`（macOS 上为 `Cmd+P`），从 v2.5.2-beta.1 起可在热键设置中修改 |
| 召回上一条查询（开发版） | `Ctrl+Shift+H`（macOS 上为 `Cmd+Shift+H`），重复按可依次查看最近的查询 |
| 清除查询（开发版） | 默认未绑定，可在 **设置 → 热键** 中配置 |
| 在 WebView 中打开网页搜索 | 结果操作 `Ctrl+Enter`（macOS 上为 `Cmd+Enter`）；查询框保持可见；Escape 把焦点交回查询框 |
| 关闭当前 WebView 网页 | Windows/macOS 操作面板 `Ctrl+W`（macOS 上为 `Cmd+W`）；销毁页面以释放内存 |
| 隐藏后台 WebView 网页 | Windows/macOS 操作面板 `Ctrl+H`（macOS 上为 `Cmd+H`）；仅在启用了后台运行的快捷键全预览窗口中出现 |
| 插件全局热键 | 在插件设置中配置 |
| 截图 | 在 **设置 → 热键 → 快捷键查询** 中用 **静默执行** 预设绑定 `screenshot new`，即可一键截图。输入 `screenshot` 浏览历史 |
| 热键总览 | 查询 `hotkeys` 查看已注册快捷键 |
