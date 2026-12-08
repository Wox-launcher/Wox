# Wox 诊断插件

诊断插件检查常见配置问题：权限、运行时、更新状态，以及各平台的特殊要求。

![诊断插件](/images/guide/plugin_doctor.jpg)

## 快速开始

```text
doctor
```

按列表逐项处理。在 Linux Wayland 上，诊断也会提示双修饰键和 CapsLock 热键需要的 `input`、`uinput` 权限。见 [Wayland 常见问题](../../faq.md#wayland-double-modifier-hotkeys)。

## 内存诊断

输入 `doctor memory` 查看 Wox 和辅助进程的内存占用。可以从结果进入明细，也可以直接输入命令。

- `doctor memory go` 按类别查看 Go 运行时保留的内存。
- `doctor memory native` 按组件查看原生内存占用。
- `doctor memory processes` 查看插件宿主和辅助进程。
- `doctor memory profile` 打开在本地保存 Go 堆分析文件的操作（堆分析文件可能包含运行时内存信息，请保留在本地，仅在需要私下排查内存问题时提供）。

将 **Wox 内存** 选为主 Glance，即可查看当前内存占用。

## 导出诊断报告

输入 `doctor export` 可以预览、复制 Markdown 报告，或在 `~/.wox/diagnostics/` 中保存 JSON 诊断报告（最多保留最近 5 份）。

该报告不包含搜索查询、文件内容或原始报错字符串，但会包含 Wox 版本、系统与显示器布局、宿主状态、进程/GPU 内存、各插件查询耗时统计（含已安装插件 ID 和英文名称）以及数据库/备份/云同步恢复元数据（含同步历史中不支持的插件 ID）。公开分享前请先核对内容，详见 [DATA_AND_PRIVACY.md](https://github.com/Wox-launcher/Wox/blob/master/DATA_AND_PRIVACY.md)。
