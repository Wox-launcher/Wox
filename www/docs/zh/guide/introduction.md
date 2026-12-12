# 简介

Wox 是一个面向键盘使用的快速启动器，支持 Windows、macOS 和 Linux。你可以用它打开应用、查找文件、截图、搜索网页、复用剪贴板历史、调用 AI 模型，也可以通过插件把自己的工作流接进来。

可以先读[重新认识 Wox v2](/zh/blog/rediscover-wox-v2)，了解这次重写背后的故事，以及现在的 Wox 能做什么。

Wox 本体保持轻量。日常能力由系统插件提供，其余交给插件商店和 SDK。

## Wox 适合做什么

- **快速打开对象**：应用、文件夹、文件、书签、URL 和系统动作。
- 选中结果后，可以**复制内容、显示文件位置或用其他工具打开文件**。启用[笔记插件](/zh/features/notes)后，还能把支持的结果保存到笔记。
- **覆盖本地常用流程**：剪贴板、计算器、单位转换、文件搜索、截图和窗口布局都可以直接从 Wox 调用。
- **通过插件扩展**：可以安装社区插件，也可以让 AI agent 按官方 skill [创建插件](/zh/development/)。
- **方便排查和迁移**：用户数据默认在 Windows 的 `%USERPROFILE%\.wox`，以及 macOS/Linux 的 `~/.wox`。

## 查询是怎么工作的

Wox 会把你输入的内容路由给插件。

有些插件会监听普通输入，例如应用搜索、计算器、单位转换和网页搜索。另一些插件需要明确触发关键字：

| 示例 | 作用 |
| --- | --- |
| `f invoice` | 搜索文件 |
| `cb token` | 搜索剪贴板历史 |
| `wpm install` | 搜索插件商店 |
| `chat explain this` | 启动 AI 对话 |

选中结果后，按 `Enter` 执行主要动作，或打开 [操作面板](./usage/action-panel.md) 查看其他动作。

脚本可以通过[深度链接](./usage/deep-link.md)在 Wox 窗口中显示查询。开发版还支持通过[本地 HTTP API](./usage/local-api.md)获取 JSON 结果并执行操作。

## 建议的第一次使用路径

1. 先完成 [安装](./installation.md)。
2. 用默认快捷键打开 Wox：Windows 为 `Alt + Space`，macOS 为 `Command + Space`，Linux 为 `Ctrl + Space`（Omarchy 上为 `Alt + Space`）。
3. 先输入一个应用名，确认应用搜索正常。
4. 阅读 [查询](./usage/querying.md)，了解关键字、查询提示和 fallback 结果。
5. 打开 **设置 -> 插件**，或从侧栏选择一个内置插件，按自己的使用习惯调整。
