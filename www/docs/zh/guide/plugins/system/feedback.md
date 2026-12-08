# 反馈插件

反馈插件可以导出诊断信息、查看崩溃报告、清理日志，并打开 GitHub issue 或功能请求。

![反馈插件](/images/guide/plugin_feedback.jpg)

## 快速开始

```text
feedback
```

复现问题后选择提交 GitHub 缺陷。Wox 会打开 issue 表单，并在本机显示新生成的 `wox-feedback-*.zip`。打开其中的 `summary.json`，可以核对平台与大版本号、宿主状态、渲染模式和查询耗时。书签索引完成后，摘要还会按来源显示最近一次读取的条数（去重前）和错误类型。内置插件会显示标识，第三方插件只显示统计值。你可以自行决定是否将摘要附在公开的 issue 中。

若要反馈崩溃，输入 `feedback crash`，在对应事件上选择提交 GitHub 问题。摘要包含该次崩溃的版本、时间、退出码、可识别的信号和进程运行时长。单独的本地详细包（`wox-crash-*.zip`）可能含当前会话原始日志和进程内存，请保存在本机，切勿直接上传到公开的 GitHub issue。

## 排查与隐私操作

- **清理日志**：出于隐私保护或复现问题前，清空本地现有及历史日志（包括 `wox.log`、历史轮转日志、`crash.log`、`supervisor.log`、`log/hosts/*.log` 以及 supervisor 面包屑记录）。
- **开启调试模式并重启**：开启仅限本次会话的调试模式（不修改已保存的设置）。启用后会开启 `DEBUG` 日志（记录第三方插件日志和子进程输出），并在 Windows 下采集包含完整进程内存的崩溃/卡死转储。正常退出并重新打开 Wox 即可退出调试模式。
- **重启 Wox，不加载第三方插件**：在不改动插件配置的情况下临时只加载内置插件，用于排查是否由第三方插件引起问题。

有关本地日志、诊断包字段与保留策略的完整清单，请参阅 [DATA_AND_PRIVACY.md](https://github.com/Wox-launcher/Wox/blob/master/DATA_AND_PRIVACY.md)。
