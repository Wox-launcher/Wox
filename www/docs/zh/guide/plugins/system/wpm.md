# 插件管理器

插件管理器负责安装、更新和查看插件。触发关键字是 `wpm`、`store` 和 `pm`。

![插件管理器](/images/guide/plugin_wpm.jpg)

## 快速开始

```text
wpm
wpm install
wpm install everything
```

| 查询 | 用途 |
| --- | --- |
| `wpm` | 列出安装、更新、卸载和创建命令 |
| `wpm install` | 浏览商店插件 |
| `wpm install <name>` | 搜索商店并安装 |
| `wpm update` | 列出可更新插件，可单独更新或全部更新 |
| `wpm uninstall` | 列出已安装插件以供卸载 |
| `wpm create [想法]` | 复制提示词并粘贴给 AI 编程助手（可选附带你的插件想法） |
| 双击 `.wox` 文件 | 打开同一个本地安装器 |

动作可以安装、更新、卸载、打开插件网站，或复制用于创建插件的 AI prompt。

## 运行时和自动更新

Node.js 和 Python 插件需要对应运行时。如果刚安装了解释器，可以打开 **设置 -> 插件 -> 运行时设置** 刷新状态，或配置其可执行文件路径。

从 v2.5.2-beta.1 起，Node.js 和 Python 插件可以按需启动，空闲后退出。需要持续监听事件的插件可在插件设置中开启 **后台运行**。

这个版本还内置了 WebAssembly（WASM）运行时。安装 [WASM 插件](/zh/blog/wasm-plugins)时，无需另装运行环境，请检查插件申请的域名和权限。

在 **设置 → 插件 → 已安装插件 → Wox 插件管理器** 中可开启 **自动升级插件**，默认关闭。开启后，Wox 只会自动升级已启用且无需新增权限的 WASM 插件。若更新需要新权限，请用 `wpm update` 查看并手动确认。

见 [插件商店](/zh/store/plugins) 和 [如何创建插件](/zh/development/)。
