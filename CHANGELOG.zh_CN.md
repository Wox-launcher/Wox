# Changelog

## v2.5.4 - 2026-12-23

在 Wox 中搜索 `2026`，看看这一年你最常打开哪些应用，又在哪个时段最忙。年度回顾在你的设备上生成。祝你圣诞快乐！🎄

![Wox v2.5.4 Year in Review cover](https://raw.githubusercontent.com/Wox-launcher/Wox/refs/heads/master/screenshots/changelog-v2.5.4-year-in-review.png)

- Add
  - [`Year in Review`] 按小时查看 Wox 唤起次数，对比工作日和周末的使用习惯，还可以给 2027 年的自己留句话。2026 年度回顾开放至 2027 年 1 月 15 日。
    ![2026 Year in Review](https://raw.githubusercontent.com/Wox-launcher/Wox/refs/heads/master/screenshots/year-in-review-2026.png)
  - [`Hotkeys`] Wox 会为经常手动输入的查询推荐最多三个可用快捷键。你可以直接采用、修改按键组合，或关闭推荐。
  - [`Cloud Sync`] 可在 **云空间** 中查看和恢复插件配置备份。

- Improve
  - [`Privacy`] **Wox 在意你的隐私。** 这个版本中，我们继续加强隐私保护，改进了插件权限管理、沙盒外插件安装提醒、离线模式下的联网限制和剪贴板敏感内容过滤。详情请看[《有了 WASM 插件，Wox 能怎样保护你的隐私？》](https://www.woxlauncher.com/zh/blog/plugin-privacy.html)
  - [`Plugins`] 安装插件时，如果插件申请定时运行权限，Wox 会默认勾选该项。后台运行仍需手动允许。
  - [`Cloud Sync`] 安装插件后立即同步其设置。
  - [`Hotkeys`] 再次按下同一个快捷键，可以收起当前聚焦的独立预览窗口，或将后台的预览窗口调到前台。
  - [`Plugin Indicator`] 带有独立图标和描述的触发词会单独列出，方便搜索和辨认。 [#4882](https://github.com/Wox-launcher/Wox/issues/4882) [#4880](https://github.com/Wox-launcher/Wox/issues/4880)
  - [`Web Search`] 可以选择已安装的浏览器，打开自定义协议链接和浏览器扩展链接。将图标留空，保存时即可自动获取网站图标。 [#4877](https://github.com/Wox-launcher/Wox/issues/4877) [#4884](https://github.com/Wox-launcher/Wox/issues/4884)
  - [`Homepage Widgets`] 将鼠标悬停在图表上，即可在标题栏查看对应的数值。
  - [`Settings`] 打开和滚动包含大量图标的设置表格更流畅。 [#4878](https://github.com/Wox-launcher/Wox/issues/4878)
  - 长篇 Markdown 文档滚动更流畅，插件窗口可用 `Cmd+W` 或 `Ctrl+W` 关闭。
  - 更新阿拉伯语翻译。 [#4888](https://github.com/Wox-launcher/Wox/pull/4888) [@moamen-ui](https://github.com/moamen-ui)

- Fix
  - [`Notes`] 修复编辑和保存笔记时 Markdown 原文、嵌套下划线、图片周围的格式以及链接和图片地址可能被改写的问题。
  - [`Shell`] 修复预览未使用等宽字体导致列对不齐的问题。 [#4876](https://github.com/Wox-launcher/Wox/issues/4876)
  - [`Images`] 修复 JPEG 照片方向错误、ICO 图标不显示和部分 SVG 图标渐变丢失的问题。 [#4881](https://github.com/Wox-launcher/Wox/issues/4881) [#4890](https://github.com/Wox-launcher/Wox/issues/4890)
  - [`Updater`] 检查更新失败后自动重试，连接恢复后清除临时错误提示。 [#4849](https://github.com/Wox-launcher/Wox/issues/4849)
  - [`macOS`] 修复使用全屏应用时「显示桌面」命令失效的问题。
  - [`Linux`] 修复注销或关机时误报崩溃和反复重启的问题。 [#4840](https://github.com/Wox-launcher/Wox/issues/4840)

- Store
  - Plugin
    - [SoundSwitch](https://github.com/dragonish/Wox.Plugin.SoundSwitch) 切换播放和录音设备、切换麦克风静音、触发 SoundSwitch 配置 [@dragonish](https://github.com/dragonish) [#4867](https://github.com/Wox-launcher/Wox/pull/4867)
    - [青龙](https://github.com/dragonish/Wox.Plugin.Qinglong) 在 Wox 中查看、运行和管理自托管青龙的定时任务。 [@dragonish](https://github.com/dragonish) [#4874](https://github.com/Wox-launcher/Wox/pull/4874)
    - [Ladder Scout 排位查询](https://github.com/Jiawen-Zhang111/Wox.Plugin.LadderScout) 搜索 battle.training 装甲排行榜，从任意一方查看近期战绩，打开对局回放。 [@Jiawen-Zhang111](https://github.com/Jiawen-Zhang111) [#4879](https://github.com/Wox-launcher/Wox/pull/4879)

## v2.5.3 - 2026-12-19

现在可以把[实时小组件](https://www.woxlauncher.com/zh/blog/homepage-widgets.html)放在 Wox 首页，也可以直接在预览面板里使用交互式终端。云同步支持通过端到端加密同步收藏的剪贴板图片和笔记附件。

![Wox v2.5.3 Homepage Widgets cover](https://raw.githubusercontent.com/Wox-launcher/Wox/refs/heads/master/screenshots/changelog-v2.5.3-homepage-widgets.png)

- Add
  - [`Homepage Widgets`] 在启动器首页常用结果上方编排实时卡片网格（最多 5 行、20 张卡片），也可关闭常用结果打造纯粹的小组件起始页。在 **设置 > 通用 > 起始页**（或直接搜索 `widgets`）中拖拽、调整大小和配置卡片，内置系统负载、内存、世界时钟、汇率、目标日期、剪贴板收藏、媒体控制、已保存 Shell 命令与插件进程小组件，同时支持第三方插件小组件、键盘导航与自动翻页。
    ![Homepage Widgets](https://raw.githubusercontent.com/Wox-launcher/Wox/refs/heads/master/screenshots/homepage_widgets.webp)
  - [`Interactive Shell`] 在 Shell 预览（`> `）中直接运行交互式终端，支持 Bash、Zsh、PowerShell 以及 Python、Node.js 等交互式解释器。浏览结果时会话持续保持运行，历史记录按日期分组保存，可重新打开继续操作，并支持文本搜索、选择与全屏查看。
    ![Interactive Shell](https://raw.githubusercontent.com/Wox-launcher/Wox/refs/heads/master/screenshots/interactive_shell.webp)
  - [`Local API`] 在设置中可选开启带访问令牌保护的本地 API，方便脚本和本地工具向 Wox 发起查询、执行操作或安装插件，且不会污染启动器历史与剪贴板记录。 [#4813](https://github.com/Wox-launcher/Wox/issues/4813)

- Improve
  - [`Wox Doctor`] 在 Linux 上显示 `gtk-layer-shell` 加载失败的原因。
  - [`Cloud Sync`] 支持对收藏的剪贴板图片及插件附件（如笔记附件）进行端到端加密同步与按需下载，并可在设置的 **云空间** 中查看用量和按插件清理文件。云同步设置现已支持试用、一次性时长通行证与兑换码，进一步强化同步加密与本地隐私边界，并将跨平台快捷键同步拆分为启动、查询/结果、启动器内三个独立开关。
    ![Cloud Storage](https://raw.githubusercontent.com/Wox-launcher/Wox/refs/heads/master/screenshots/cloud_sync_storage.webp)
  - [`AI`] 支持为每个 AI 命令配置自定义 JSON 请求参数，在 OpenAI 官方接口上支持 Responses 格式，并在 AI 聊天中显示模型能力与上下文用量估算，支持手动和自动压缩对话历史。 [#4814](https://github.com/Wox-launcher/Wox/issues/4814)
  - [`Plugin Store`] 在 `wpm install` 中可按运行环境或 **小组件** 筛选插件，支持一键重置已选筛选条件，并在插件详情中展示星标数、下载量、运行环境与小组件标识及小组件布局预览；`wpm update` 升级完成后会立即显示完成勾选标记。
  - [`Preview`] 原生支持预览 PDF、音频和视频文件，并在 Markdown 笔记与文档中以卡片形式展示文件附件。
  - [`Quick Jump`] 在文件对话框中可独立关闭输入即搜或隐藏搜索提示栏，同时保留 Quick Jump 快捷键功能。 [#4837](https://github.com/Wox-launcher/Wox/issues/4837)
  - [`Converter`] 新增默认单位制设置（**自动**、**公制**、**英制**），未指定目标单位时自动按首选单位制换算。 [#4826](https://github.com/Wox-launcher/Wox/issues/4826)
  - [`Calculator`] 支持科学计数法表达式，例如 `2.7e4` 和 `1.5e-3`。 [#4843](https://github.com/Wox-launcher/Wox/issues/4843)
  - [`Browser`] 通过浏览器原生消息机制直接连接扩展，在 macOS 和 Linux 上仅向已安装的浏览器注册，并在浏览器不受支持或处于沙盒环境时显示清晰的状态提示。
  - [`Feedback`] 提交问题反馈时可预览并附带脱敏后的崩溃摘要，无需分享原始日志或内存转储文件。 [#4769](https://github.com/Wox-launcher/Wox/issues/4769)
  - [`Settings`] 可在 **设置 > 关于 > 开源许可** 中离线查看内置开源许可协议，并加宽设置窗口，为插件和主题列表提供更充裕的展示空间。
  - [`Performance`] 降低 Linux 启动器输入与结果重绘延迟，并消除 Windows 上 Shell 预览历史较长时的输入卡顿。
  - [`macOS`] macOS 最低系统版本要求提升至 macOS 13。

- Fix
  - [`Notes`] 重新打开笔记时，保留下划线、转义标点和网址中带括号的链接。 [#4857](https://github.com/Wox-launcher/Wox/pull/4857) [#4861](https://github.com/Wox-launcher/Wox/pull/4861) [#4863](https://github.com/Wox-launcher/Wox/pull/4863) [@FranprzDev](https://github.com/FranprzDev)
  - [`Calculator`] 正确识别 `pow(2,1000)` 等表达式中用于分隔参数的逗号，修复中文等字符后方的报错位置偏移。 [#4850](https://github.com/Wox-launcher/Wox/pull/4850) [@farisbasha](https://github.com/farisbasha) [#4852](https://github.com/Wox-launcher/Wox/pull/4852) [@751836594](https://github.com/751836594)
  - [`Cloud Sync`] 登录过期后暂停同步，对无权限的账户隐藏云空间管理入口，并避免读取损坏的加密附件时崩溃。 [#4854](https://github.com/Wox-launcher/Wox/pull/4854) [@751836594](https://github.com/751836594)
  - [`SVG`] 修复使用磅、厘米等单位的图标尺寸显示错误，并忽略不完整的 RGB 颜色值。 [#4855](https://github.com/Wox-launcher/Wox/pull/4855) [@FranprzDev](https://github.com/FranprzDev) [#4853](https://github.com/Wox-launcher/Wox/pull/4853) [@751836594](https://github.com/751836594)
  - [`macOS`] 恢复安装包中的媒体播放控制功能，减少已授予「完全磁盘访问权限」时的误报。
  - [`Homepage Widgets`] 修复点击添加按钮时误拖动小组件的问题。
  - [`Updater`] 恢复获取版本信息后，及时刷新更新预览。
  - [`Quick Jump`] 提升 macOS 打开/保存对话框路径跳转的可靠性，确认前先校验目标路径并加固对话框检测以防崩溃。 [#4830](https://github.com/Wox-launcher/Wox/issues/4830) [#4844](https://github.com/Wox-launcher/Wox/issues/4844)
  - [`Windows`] 移除 Windows 快捷方式图标周围多余的资源管理器边框，在系统占用时仍支持将 `Ctrl+Esc` 设为快捷键，防止后台命令闪烁空白控制台窗口，并修复 Windows 上笔记本地 Markdown 图片的预览与打开问题。 [#4836](https://github.com/Wox-launcher/Wox/issues/4836)
  - [`Linux`] 在断连或休眠恢复后自动重新授权 GNOME 剪贴板门户，修复 KDE Wayland 快捷键重启丢失并清理过期项，在 Wox Doctor 中识别原生 Hyprland 快捷键，按当前桌面会话合并去重应用入口，停止反复重复扫描应用，并及时回收退出的辅助进程。 [#4817](https://github.com/Wox-launcher/Wox/issues/4817) [#4819](https://github.com/Wox-launcher/Wox/issues/4819) [#4835](https://github.com/Wox-launcher/Wox/issues/4835) [#4841](https://github.com/Wox-launcher/Wox/issues/4841)
  - [`Hotkey`] 保存查询快捷键前先验证是否可成功注册，并允许重新录制当前已绑定的快捷键而不误报冲突。
  - [`UI`] 消除小组件图表与仪表盘中的绘制接缝，将节日装饰限制在主启动器窗口内，并修复交互式预览中按 `Esc` 后焦点恢复异常的问题。
  - [`Plugin`] 允许插件自动将其关注事项标记为已读，修复本地插件在启动阶段偶发安装失败的问题，并限制操作历史记录上限以避免超出云同步单条记录限制。

- Store
  - Plugin
    - [Raindrop.io](https://github.com/YeeChak/wox-plugins) 毫秒级本地索引搜索、浏览、星标并收藏网页到 Raindrop.io。 [#4828](https://github.com/Wox-launcher/Wox/pull/4828) [@YeeChak](https://github.com/YeeChak)
    - [Window Walker](https://github.com/YeeChak/wox-plugins) 极速窗口切换：拼音搜索、UWP 识别、快捷槽位、原生筛选器、就地窗口操作、DWM 实时预览及跨虚拟桌面。 [#4828](https://github.com/Wox-launcher/Wox/pull/4828) [@YeeChak](https://github.com/YeeChak)
    - [智能路由](https://github.com/YeeChak/wox-plugins) 使用 SubQ 和 Liquid 识别自然语言指令，支持全局路由、dr 与 ask 触发词，以及可选的上下文识别。 [#4828](https://github.com/Wox-launcher/Wox/pull/4828) [@YeeChak](https://github.com/YeeChak)
    - [Memos 本地增强版](https://github.com/YeeChak/wox-plugins) 本地秒搜、零阻力速记与轻量编辑的 Memos 插件。 [#4828](https://github.com/Wox-launcher/Wox/pull/4828) [@YeeChak](https://github.com/YeeChak)
    - [Argus](https://github.com/dragonish/Wox.Plugin.Argus) 查询 Argus 任务管理器：系统概览、进程、历史记录、服务和启动项。 [#4833](https://github.com/Wox-launcher/Wox/pull/4833) [@dragonish](https://github.com/dragonish)
    - [Gofer](https://github.com/dragonish/Wox.Plugin.Gofer) 查看 Gofer 未读邮件、搜索邮件，新邮件推送到关注事项。 [#4838](https://github.com/Wox-launcher/Wox/pull/4838) [@dragonish](https://github.com/dragonish)

## v2.5.3-beta.1 - 2026-12-17

Wox 现已支持在启动器顶部编排实时「首页小组件」，并在预览面板内置交互式终端。云同步也新增了加密附件与图片同步及云空间管理，同时带来可选的本地 API 与 AI 聊天升级。了解更多请查看[《介绍首页小组件》](https://www.woxlauncher.com/zh/blog/homepage-widgets.html)。

![Wox v2.5.3-beta.1 Homepage Widgets cover](https://raw.githubusercontent.com/Wox-launcher/Wox/refs/heads/master/screenshots/changelog-v2.5.3-beta.1-homepage-widgets.webp)

- Add
  - [`Homepage Widgets`] 在启动器首页常用结果上方编排实时卡片网格（最多 5 行、20 张卡片），也可关闭常用结果打造纯粹的小组件起始页。在 **设置 > 通用 > 起始页**（或直接搜索 `widgets`）中拖拽、调整大小和配置卡片，内置系统负载、内存、世界时钟、汇率、目标日期、剪贴板收藏、媒体控制、已保存 Shell 命令与插件进程小组件，同时支持第三方插件小组件、键盘导航与自动翻页。
    ![Homepage Widgets](https://raw.githubusercontent.com/Wox-launcher/Wox/refs/heads/master/screenshots/homepage_widgets.webp)
  - [`Interactive Shell`] 在 Shell 预览（`> `）中直接运行交互式终端，支持 Bash、Zsh、PowerShell 以及 Python、Node.js 等交互式解释器。浏览结果时会话持续保持运行，历史记录按日期分组保存，可重新打开继续操作，并支持文本搜索、选择与全屏查看。
    ![Interactive Shell](https://raw.githubusercontent.com/Wox-launcher/Wox/refs/heads/master/screenshots/interactive_shell.webp)
  - [`Local API`] 在设置中可选开启带访问令牌保护的本地 API，方便脚本和本地工具向 Wox 发起查询、执行操作或安装插件，且不会污染启动器历史与剪贴板记录。 [#4813](https://github.com/Wox-launcher/Wox/issues/4813)

- Improve
  - [`Cloud Sync`] 支持对收藏的剪贴板图片及插件附件（如笔记附件）进行端到端加密同步与按需下载，并可在设置的 **云空间** 中查看用量和按插件清理文件。云同步设置现已支持试用、一次性时长通行证与兑换码，进一步强化同步加密与本地隐私边界，并将跨平台快捷键同步拆分为启动、查询/结果、启动器内三个独立开关。
    ![Cloud Storage](https://raw.githubusercontent.com/Wox-launcher/Wox/refs/heads/master/screenshots/cloud_sync_storage.webp)
  - [`AI`] 支持为每个 AI 命令配置自定义 JSON 请求参数，在 OpenAI 官方接口上支持 Responses 格式，并在 AI 聊天中显示模型能力与上下文用量估算，支持手动和自动压缩对话历史。 [#4814](https://github.com/Wox-launcher/Wox/issues/4814)
  - [`Plugin Store`] 在 `wpm install` 中可按运行环境或 **小组件** 筛选插件，支持一键重置已选筛选条件，并在插件详情中展示星标数、下载量、运行环境与小组件标识及小组件布局预览；`wpm update` 升级完成后会立即显示完成勾选标记。
  - [`Preview`] 原生支持预览 PDF、音频和视频文件，并在 Markdown 笔记与文档中以卡片形式展示文件附件。
  - [`Quick Jump`] 在文件对话框中可独立关闭输入即搜或隐藏搜索提示栏，同时保留 Quick Jump 快捷键功能。 [#4837](https://github.com/Wox-launcher/Wox/issues/4837)
  - [`Converter`] 新增默认单位制设置（**自动**、**公制**、**英制**），未指定目标单位时自动按首选单位制换算。 [#4826](https://github.com/Wox-launcher/Wox/issues/4826)
  - [`Calculator`] 支持科学计数法表达式，例如 `2.7e4` 和 `1.5e-3`。 [#4843](https://github.com/Wox-launcher/Wox/issues/4843)
  - [`Browser`] 通过浏览器原生消息机制直接连接扩展，在 macOS 和 Linux 上仅向已安装的浏览器注册，并在浏览器不受支持或处于沙盒环境时显示清晰的状态提示。
  - [`Feedback`] 提交问题反馈时可预览并附带脱敏后的崩溃摘要，无需分享原始日志或内存转储文件。 [#4769](https://github.com/Wox-launcher/Wox/issues/4769)
  - [`Settings`] 可在 **设置 > 关于 > 开源许可** 中离线查看内置开源许可协议，并加宽设置窗口，为插件和主题列表提供更充裕的展示空间。
  - [`Performance`] 降低 Linux 启动器输入与结果重绘延迟，并消除 Windows 上 Shell 预览历史较长时的输入卡顿。
  - [`macOS`] macOS 最低系统版本要求提升至 macOS 13。

- Fix
  - [`Quick Jump`] 提升 macOS 打开/保存对话框路径跳转的可靠性，确认前先校验目标路径并加固对话框检测以防崩溃。 [#4830](https://github.com/Wox-launcher/Wox/issues/4830) [#4844](https://github.com/Wox-launcher/Wox/issues/4844)
  - [`Windows`] 移除 Windows 快捷方式图标周围多余的资源管理器边框，在系统占用时仍支持将 `Ctrl+Esc` 设为快捷键，防止后台命令闪烁空白控制台窗口，并修复 Windows 上笔记本地 Markdown 图片的预览与打开问题。 [#4836](https://github.com/Wox-launcher/Wox/issues/4836)
  - [`Linux`] 在断连或休眠恢复后自动重新授权 GNOME 剪贴板门户，修复 KDE Wayland 快捷键重启丢失并清理过期项，在 Wox Doctor 中识别原生 Hyprland 快捷键，按当前桌面会话合并去重应用入口，停止反复重复扫描应用，并及时回收退出的辅助进程。 [#4817](https://github.com/Wox-launcher/Wox/issues/4817) [#4819](https://github.com/Wox-launcher/Wox/issues/4819) [#4835](https://github.com/Wox-launcher/Wox/issues/4835) [#4841](https://github.com/Wox-launcher/Wox/issues/4841)
  - [`Hotkey`] 保存查询快捷键前先验证是否可成功注册，并允许重新录制当前已绑定的快捷键而不误报冲突。
  - [`UI`] 消除小组件图表与仪表盘中的绘制接缝，将节日装饰限制在主启动器窗口内，并修复交互式预览中按 `Esc` 后焦点恢复异常的问题。
  - [`Plugin`] 允许插件自动将其关注事项标记为已读，修复本地插件在启动阶段偶发安装失败的问题，并限制操作历史记录上限以避免超出云同步单条记录限制。

- Store
  - Plugin
    - [Raindrop.io](https://github.com/YeeChak/wox-plugins) 毫秒级本地索引搜索、浏览、星标并收藏网页到 Raindrop.io。 [#4828](https://github.com/Wox-launcher/Wox/pull/4828) [@YeeChak](https://github.com/YeeChak)
    - [Window Walker](https://github.com/YeeChak/wox-plugins) 极速窗口切换：拼音搜索、UWP 识别、快捷槽位、原生筛选器、就地窗口操作、DWM 实时预览及跨虚拟桌面。 [#4828](https://github.com/Wox-launcher/Wox/pull/4828) [@YeeChak](https://github.com/YeeChak)
    - [智能路由](https://github.com/YeeChak/wox-plugins) 使用 SubQ 和 Liquid 识别自然语言指令，支持全局路由、dr 与 ask 触发词，以及可选的上下文识别。 [#4828](https://github.com/Wox-launcher/Wox/pull/4828) [@YeeChak](https://github.com/YeeChak)
    - [Memos 本地增强版](https://github.com/YeeChak/wox-plugins) 本地秒搜、零阻力速记与轻量编辑的 Memos 插件。 [#4828](https://github.com/Wox-launcher/Wox/pull/4828) [@YeeChak](https://github.com/YeeChak)
    - [Argus](https://github.com/dragonish/Wox.Plugin.Argus) 查询 Argus 任务管理器：系统概览、进程、历史记录、服务和启动项。 [#4833](https://github.com/Wox-launcher/Wox/pull/4833) [@dragonish](https://github.com/dragonish)
    - [Gofer](https://github.com/dragonish/Wox.Plugin.Gofer) 查看 Gofer 未读邮件、搜索邮件，新邮件推送到关注事项。 [#4838](https://github.com/Wox-launcher/Wox/pull/4838) [@dragonish](https://github.com/dragonish)

## v2.5.2 - 2026-12-14

Wox 现在支持沙盒插件，安装前可以查看插件需要访问哪些内容。你还可以把常用结果保存到启动器首页、查看各个插件占用的内存和 CPU，并在节日期间开启启动器节日装饰。了解更多沙盒插件介绍，请查看[《为什么 Wox 要引入 WASM 插件》](https://www.woxlauncher.com/zh/blog/wasm-plugins.html)。

![Wox v2.5.2 Sandboxed Plugins and Plugin Processes cover](https://raw.githubusercontent.com/Wox-launcher/Wox/refs/heads/master/screenshots/changelog-v2.5.2-sandboxed-plugins.png)

- Add
  - [`Sandboxed Plugins`] 支持安装 WebAssembly 沙盒插件。此类插件默认无法直接访问文件或网络。安装时可以查看必需权限、选择授予哪些可选权限，也可以在设置中管理文件和网站访问权限。
  - [`Plugin Processes`] 现有的 Node.js 和 Python 插件现在支持按需启动，空闲一段时间后会自动退出。在单个插件的设置中开启 **后台运行**，即可让它持续运行。在 **插件进程** 中可以查看正在运行的插件及其内存和 CPU 占用，并单独停止或重启插件。
    ![Plugin Processes](https://raw.githubusercontent.com/Wox-launcher/Wox/refs/heads/master/screenshots/plugin_processes.png)
  - [`Homepage`] 通过 **添加到首页** 保存支持的结果，与常用项目一起显示。清空搜索框即可打开这些项目，支持实时刷新的结果会自动更新。
  - [`Action Panel`] 可以直接在其他插件的相关结果上使用已安装插件提供的操作。例如，在文件结果上运行已保存的 Shell 命令。
  - [`Holiday Decorations`] 节日期间在启动器窗口上沿显示对应的节日装饰，冬季提供包含飘雪与生长冰柱的「冬日飘雪」效果，打开 Wox 时成熟冰柱还会偶尔掉落并重新长出。该功能默认开启，可在 **设置 > 界面 > 节日装饰** 中关闭。

- Improve
  - [`Launcher`] 自定义结果与操作的导航键、清空搜索框快捷键，以及更改或清除显示和隐藏预览面板的快捷键。 [#4804](https://github.com/Wox-launcher/Wox/issues/4804) [#4812](https://github.com/Wox-launcher/Wox/pull/4812) [@Tyarel8](https://github.com/Tyarel8)
  - [`Plugin`] 可开启沙盒插件自动更新，无需新增权限的版本会在后台安装；重新安装本地 `.wox` 插件且权限未变化时也可直接完成安装。快速输入时搜索响应更及时，插件闲置停止后，插件自定义的触发词仍然有效。
  - [`Language`] 在设置中可按需下载阿拉伯语语言包。 [#4783](https://github.com/Wox-launcher/Wox/pull/4783) [@moamen-ui](https://github.com/moamen-ui)
  - [`AI`] 支持在 Wox 中使用 Antigravity CLI（`agy`）作为 AI 提供方。 [#4789](https://github.com/Wox-launcher/Wox/pull/4789) [@Autumn-Whisper](https://github.com/Autumn-Whisper)
  - [`Clipboard`] 仅在预览面板显示已复制的网址时获取网页信息。关闭 **网页预览** 后，只显示复制的文字。
  - [`Converter`] 货币换算支持常见货币名称，例如 `10k yen to eur` 和 `10 cad to yuan`。 [#4805](https://github.com/Wox-launcher/Wox/issues/4805)
  - [`Media Player`] 在媒体播放器中控制支持的插件播放的音频，并可选择是否在全局搜索中显示正在播放的图标。
  - [`Notes`] 笔记改为独立插件。Wox 会保留已有的笔记附件，供独立插件继续使用。
  - [`Performance`] 降低 macOS 上截图、处理剪贴板图片和识别文字时的内存占用。
  - [`Hotkey`] 在 KDE Wayland 上可单独长按 Delete 触发快捷键，短按仍可正常删除。

- Fix
  - [`Plugin`] 沙盒插件更新失败时自动回退到先前可用的版本，保持插件定时提醒在重启后可靠运行，并修复部分 Node.js 插件启动后丢失状态的问题。
  - [`File Search`] 在 Windows 上正确显示常见文件类型的图标，保留文件自带的图标，并在快速索引无法读取文件变更时自动重建。 [#4766](https://github.com/Wox-launcher/Wox/pull/4766) [#4803](https://github.com/Wox-launcher/Wox/pull/4803) [#4802](https://github.com/Wox-launcher/Wox/pull/4802) [@THUzxj](https://github.com/THUzxj) [@qianlifeng](https://github.com/qianlifeng) [@yiumanlenong](https://github.com/yiumanlenong)
  - [`Paste`] 使用剪贴板和 AI 命令粘贴文本时，更可靠地送达先前使用的窗口。
  - [`Screenshot`] 修复录屏倒计时出现在录制视频中的问题，并在截图失败且系统返回错误时显示失败原因。
  - [`Privacy`] 在隐私模式下再次打开 Wox 时，已运行的 Wox 可以继续正常使用。
  - [`macOS`] 在 macOS 上点击 `wox://` 链接时，由已运行的 Wox 窗口处理。
  - [`Linux`] 在未安装 `libfuse2` 的发行版上也能运行 AppImage；修复 GNOME 剪贴板和截图历史记录问题，记住 GNOME 截图上次选择的显示器，并在 GNOME 支持背景模糊时让 Glass 工具栏与启动器背景保持一致。 [#4735](https://github.com/Wox-launcher/Wox/issues/4735)

- Store
  - Plugin
    - [Desearch](https://github.com/Desearch-ai/desearch-wox) Search the web and open ranked sources with matching passages. [#4786](https://github.com/Wox-launcher/Wox/pull/4786) [@Desearch-ai](https://github.com/Desearch-ai) [@Chkhikvadze](https://github.com/Chkhikvadze)
    - [1Password](https://github.com/Autumn-Whisper/Wox.Plugin.1Password) 搜索 1Password 保险库，通过官方 CLI 安全复制密码、用户名与 2FA 验证码。 [#4791](https://github.com/Wox-launcher/Wox/pull/4791) [@Autumn-Whisper](https://github.com/Autumn-Whisper)
    - [Antigravity](https://github.com/Autumn-Whisper/Wox.Plugin.Antigravity) 全文搜索 Antigravity 对话，查看正在运行的任务，打开工作区、产物、技能和插件。 [#4792](https://github.com/Wox-launcher/Wox/pull/4792) [@Autumn-Whisper](https://github.com/Autumn-Whisper)
    - [Giky Quote Planner](https://github.com/shisan12323/giky-quote-planner-wox) Estimate complete media outputs from a recorded USD quote and a budget reserve. [#4795](https://github.com/Wox-launcher/Wox/pull/4795) [@shisan12323](https://github.com/shisan12323)
    - [ZCode](https://github.com/Autumn-Whisper/Wox.Plugin.ZCode) 搜索 ZCode 项目、任务、未读与待接管收件箱、定时自动化任务和远程主机。 [#4796](https://github.com/Wox-launcher/Wox/pull/4796) [@Autumn-Whisper](https://github.com/Autumn-Whisper)
    - [笔记](https://github.com/qianlifeng/Wox.Plugin.Note) 支持富文本和云同步的轻量浮动笔记。 [@qianlifeng](https://github.com/qianlifeng)
    - [Obsidian Quick Capture](https://github.com/Archetype444/Obsidian-Quick-Capture) Capture logs, text and tasks into daily notes; search note titles and contents. Optional TaskNotes integration adds native tasks and natural-language parsing. [#4809](https://github.com/Wox-launcher/Wox/pull/4809) [@Archetype444](https://github.com/Archetype444) [@qianlifeng](https://github.com/qianlifeng)
    - [Raindrop.io](https://github.com/Tyarel8/Wox.Plugin.Raindrop) 搜索、保存和管理你的 Raindrop.io 书签。 [#4811](https://github.com/Wox-launcher/Wox/pull/4811) [@Tyarel8](https://github.com/Tyarel8)
    - [WordReference](https://github.com/tomsquest/Wox.Plugin.WordReference) 使用 WordReference 词典翻译单词。 [#4816](https://github.com/Wox-launcher/Wox/pull/4816) [@tomsquest](https://github.com/tomsquest)
    - [Lua Scripts](https://github.com/Tyarel8/Wox.Plugin.LuaScripts) Custom commands written in Lua, with full access to the Wox API. [#4824](https://github.com/Wox-launcher/Wox/pull/4824) [@Tyarel8](https://github.com/Tyarel8)
    - [Todoist](https://github.com/Tyarel8/Wox.Plugin.Todoist) Search, add and manage your Todoist tasks. [#4825](https://github.com/Wox-launcher/Wox/pull/4825) [@Tyarel8](https://github.com/Tyarel8)
  - Theme
    - [夜空中最亮的星](https://github.com/dragonish/Wox.Theme.BrightestStar) 深蓝夜空配星形边角，底部是大海，操作菜单是一扇金色的门。 [#4782](https://github.com/Wox-launcher/Wox/pull/4782) [@dragonish](https://github.com/dragonish)
    - [小雨天气](https://github.com/dragonish/Wox.Theme.RainyDay) 阴天配雨滴与水洼涟漪，选中结果是一把黄伞，操作菜单是一扇沾着雨滴的窗。 [#4784](https://github.com/Wox-launcher/Wox/pull/4784) [@dragonish](https://github.com/dragonish)
    - [Gruvbox Dark](https://github.com/aroum/wox-theme-gruvbox) 暖炭灰底色、奶油色文字与金色选中高亮。Gruvbox 的非官方移植。 [#4788](https://github.com/Wox-launcher/Wox/pull/4788) [@aroum](https://github.com/aroum)
    - [Gruvbox Light](https://github.com/aroum/wox-theme-gruvbox) 暖纸色底色、炭灰色文字与焦橙色选中高亮。Gruvbox 的非官方移植。 [#4788](https://github.com/aroum/wox-theme-gruvbox) [@aroum](https://github.com/aroum)
    - [立体盒子](https://github.com/dragonish/Wox.Theme.3DBox) 启动器像放在桌面上的立体盒子，正面深色、顶部浅色，右侧是深蓝色。 [#4797](https://github.com/Wox-launcher/Wox/pull/4797) [@dragonish](https://github.com/dragonish)
    - [外星飞船](https://github.com/dragonish/Wox.Theme.AlienSpaceship) 深紫色太空风格，启动器上方悬着飞碟，操作菜单里有一个小外星人。 [#4800](https://github.com/Wox-launcher/Wox/pull/4800) [@dragonish](https://github.com/dragonish)

## v2.5.2-beta.2 - 2026-12-09

此测试版修复了在 macOS 上运行沙盒插件时导致应用崩溃的问题。

![Wox v2.5.2-beta.2 macOS Stability cover](https://raw.githubusercontent.com/Wox-launcher/Wox/refs/heads/master/screenshots/changelog-v2.5.2-beta.2-macos-fix.png)

- Fix
  - [`macOS`] 修复在 macOS 上运行沙盒插件时 Wox 崩溃的问题。

## v2.5.2-beta.1 - 2026-12-09

Wox 现在支持沙盒插件，安装前可以查看插件需要访问哪些内容。你还可以把常用结果保存到启动器首页，并查看各个插件占用的内存和 CPU。

![Wox v2.5.2-beta.1 Sandboxed Plugins cover with an illustrated permission prompt](https://raw.githubusercontent.com/Wox-launcher/Wox/refs/heads/master/screenshots/changelog-v2.5.2-beta.1-sandboxed-plugins.png)

- Add
  - [`Sandboxed Plugins`] 支持安装 WebAssembly 沙盒插件。此类插件默认无法直接访问文件或网络。安装时可以查看必需权限、选择授予哪些可选权限，也可以在设置中管理文件和网站访问权限。
  - [`Plugin Processes`] 现有的 Node.js 和 Python 插件现在支持按需启动，空闲一段时间后会自动退出。在单个插件的设置中开启 **后台运行**，即可让它持续运行。在 **插件进程** 中可以查看正在运行的插件及其内存和 CPU 占用，并单独停止或重启插件。
  - [`Homepage`] 通过 **添加到首页** 保存支持的结果，与常用项目一起显示。清空搜索框即可打开这些项目，支持实时刷新的结果会自动更新。
  - [`Action Panel`] 可以直接在其他插件的相关结果上使用已安装插件提供的操作。例如，在文件结果上运行已保存的 Shell 命令。
  - [`Holiday Decorations`] 节日期间在启动器窗口上沿显示对应的节日装饰，冬季提供包含飘雪与冰柱的「冬日飘雪」效果。该功能默认开启，可在 **设置 > 界面 > 节日装饰** 中关闭。

- Improve
  - [`Launcher`] 自定义结果和操作的导航键，也可以更改或清除显示和隐藏预览面板的快捷键。 [#4804](https://github.com/Wox-launcher/Wox/issues/4804)
  - [`Plugin`] 可开启沙盒插件自动更新，无需新增权限的版本会在后台安装。快速输入时搜索响应更及时，插件闲置停止后，插件自定义的触发词仍然有效。
  - [`Language`] 在设置中可按需下载阿拉伯语语言包。 [#4783](https://github.com/Wox-launcher/Wox/pull/4783) [@moamen-ui](https://github.com/moamen-ui)
  - [`AI`] 支持在 Wox 中使用 Antigravity CLI（`agy`）作为 AI 提供方。 [#4789](https://github.com/Wox-launcher/Wox/pull/4789) [@Autumn-Whisper](https://github.com/Autumn-Whisper)
  - [`Clipboard`] 仅在预览面板显示已复制的网址时获取网页信息。关闭 **网页预览** 后，只显示复制的文字。
  - [`Converter`] 货币换算支持常见货币名称，例如 `10k yen to eur` 和 `10 cad to yuan`。 [#4805](https://github.com/Wox-launcher/Wox/issues/4805)
  - [`Media Player`] 在媒体播放器中控制支持的插件播放的音频，并可选择是否在全局搜索中显示正在播放的图标。
  - [`Notes`] 笔记改为独立插件。Wox 会保留已有的笔记附件，供独立插件继续使用。
  - [`Performance`] 降低 macOS 上截图、处理剪贴板图片和识别文字时的内存占用。
  - [`Hotkey`] 在 KDE Wayland 上可单独长按 Delete 触发快捷键，短按仍可正常删除。

- Fix
  - [`File Search`] 在 Windows 上正确显示常见文件类型的图标，保留文件自带的图标，并在快速索引无法读取文件变更时自动重建。 [#4766](https://github.com/Wox-launcher/Wox/pull/4766) [#4803](https://github.com/Wox-launcher/Wox/pull/4803) [#4802](https://github.com/Wox-launcher/Wox/pull/4802) [@THUzxj](https://github.com/THUzxj) [@qianlifeng](https://github.com/qianlifeng) [@yiumanlenong](https://github.com/yiumanlenong)
  - [`Paste`] 使用剪贴板和 AI 命令粘贴文本时，更可靠地送达先前使用的窗口。
  - [`Screenshot`] 截图失败且系统返回错误时，在提示中显示失败原因。
  - [`Privacy`] 在隐私模式下再次打开 Wox 时，已运行的 Wox 可以继续正常使用。
  - [`macOS`] 在 macOS 上点击 `wox://` 链接时，由已运行的 Wox 窗口处理。
  - [`Linux`] 在未安装 `libfuse2` 的发行版上也能运行 AppImage。 [#4735](https://github.com/Wox-launcher/Wox/issues/4735)

- Store
  - Plugin
    - [Desearch](https://github.com/Desearch-ai/desearch-wox) Search the web and open ranked sources with matching passages. [#4786](https://github.com/Wox-launcher/Wox/pull/4786) [@Desearch-ai](https://github.com/Desearch-ai) [@Chkhikvadze](https://github.com/Chkhikvadze)
    - [1Password](https://github.com/Autumn-Whisper/Wox.Plugin.1Password) 搜索 1Password 保险库，通过官方 CLI 安全复制密码、用户名与 2FA 验证码。 [#4791](https://github.com/Wox-launcher/Wox/pull/4791) [@Autumn-Whisper](https://github.com/Autumn-Whisper)
    - [Antigravity](https://github.com/Autumn-Whisper/Wox.Plugin.Antigravity) 全文搜索 Antigravity 对话，查看正在运行的任务，打开工作区、产物、技能和插件。 [#4792](https://github.com/Wox-launcher/Wox/pull/4792) [@Autumn-Whisper](https://github.com/Autumn-Whisper)
    - [Giky Quote Planner](https://github.com/shisan12323/giky-quote-planner-wox) Estimate complete media outputs from a recorded USD quote and a budget reserve. [#4795](https://github.com/Wox-launcher/Wox/pull/4795) [@shisan12323](https://github.com/shisan12323)
    - [ZCode](https://github.com/Autumn-Whisper/Wox.Plugin.ZCode) 搜索 ZCode 项目、任务、未读与待接管收件箱、定时自动化任务和远程主机。 [#4796](https://github.com/Wox-launcher/Wox/pull/4796) [@Autumn-Whisper](https://github.com/Autumn-Whisper)
  - Theme
    - [夜空中最亮的星](https://github.com/dragonish/Wox.Theme.BrightestStar) 深蓝夜空配星形边角，底部是大海，操作菜单是一扇金色的门。 [#4782](https://github.com/Wox-launcher/Wox/pull/4782) [@dragonish](https://github.com/dragonish)
    - [小雨天气](https://github.com/dragonish/Wox.Theme.RainyDay) 阴天配雨滴与水洼涟漪，选中结果是一把黄伞，操作菜单是一扇沾着雨滴的窗。 [#4784](https://github.com/Wox-launcher/Wox/pull/4784) [@dragonish](https://github.com/dragonish)
    - [Gruvbox Dark](https://github.com/aroum/wox-theme-gruvbox) 暖炭灰底色、奶油色文字与金色选中高亮。Gruvbox 的非官方移植。 [#4788](https://github.com/Wox-launcher/Wox/pull/4788) [@aroum](https://github.com/aroum)
    - [Gruvbox Light](https://github.com/aroum/wox-theme-gruvbox) 暖纸色底色、炭灰色文字与焦橙色选中高亮。Gruvbox 的非官方移植。 [#4788](https://github.com/Wox-launcher/Wox/pull/4788) [@aroum](https://github.com/aroum)
    - [立体盒子](https://github.com/dragonish/Wox.Theme.3DBox) 启动器像放在桌面上的立体盒子，正面深色、顶部浅色，右侧是深蓝色。 [#4797](https://github.com/Wox-launcher/Wox/pull/4797) [@dragonish](https://github.com/dragonish)
    - [外星飞船](https://github.com/dragonish/Wox.Theme.AlienSpaceship) 深紫色太空风格，启动器上方悬着飞碟，操作菜单里有一个小外星人。 [#4800](https://github.com/Wox-launcher/Wox/pull/4800) [@dragonish](https://github.com/dragonish)

## v2.5.1 - 2026-12-03

Wox 启动和搜索更快、占用内存更低，安装包体积也明显减小。现在还可以直接把图片粘贴到搜索框、按需下载包括西班牙语在内的语言包、对选中的文件运行已保存的 Shell 命令，并在 Wox Doctor 中查看实时速度与运行状态。

![Wox v2.5.1 Faster & Lighter cover with a Wox Doctor performance preview](https://raw.githubusercontent.com/Wox-launcher/Wox/refs/heads/master/screenshots/changelog-v2.5.1-performance.png)

- Improve
  - [`性能`] Windows 上唤起 Wox 更快，输入搜索、截图以及后台记录剪贴板图片时占用更少内存，安装包体积也明显减小。
  - [`稳定性`] 当单个插件卡顿或响应过慢时保持全局搜索流畅，插件被暂停时会弹出提示并可直接跳转到 Wox Doctor 查看。备份、数据恢复、插件更新以及系统休眠唤醒后的恢复也更可靠。
  - [`Wox Doctor`] 将内存监控整合进 Wox Doctor，支持通过 `doctor perf` 查看启动器和插件的实时耗时，在空闲工具栏提醒未解决的健康检查并支持按项关闭提醒，提供更清晰的 macOS 权限指引，并可导出便于分享的诊断报告。
  - [`隐私`] 避免在日志和公开反馈包中记录搜索内容、文件路径和剪贴板等个人隐私，收紧本地日志权限与保留策略，并将原始崩溃数据与公开诊断报告分开保存。 [#4769](https://github.com/Wox-launcher/Wox/issues/4769)
  - [`云同步`] 遇到同步冲突时保留双方内容而不再静默覆盖，并支持按需开启跨平台快捷键同步。
  - [`语言`] 新增西班牙语支持；除英语和简体中文外，其余语言包改为按需下载并支持离线缓存，可在设置中查看进度或重新下载。 [#4720](https://github.com/Wox-launcher/Wox/issues/4720)
  - [`启动器`] 支持直接将复制的图片或图片文件粘贴到搜索框中交给支持的插件处理；对过长的文件路径采用中间省略以保留末尾目录，在文件和文件夹预览中显示路径标签，并在悬停时显示被省略的完整标题或副标题。 [#4756](https://github.com/Wox-launcher/Wox/issues/4756) [#4775](https://github.com/Wox-launcher/Wox/issues/4775)
  - [`搜索`] 一键清除当前所有筛选条件，并可更方便地更新或取消已保存的默认筛选。
  - [`文件搜索`] 加快 Windows 上的索引搜索和最近文件加载速度，消除 Windows 文件索引服务的后台空闲 CPU 占用，并在全局搜索的文件结果达到上限时提供「搜索更多」选项。
  - [`Shell`] 支持直接对选中的文件或文本以及当前文件管理器所在目录运行已保存的 Shell 命令，新增的预设命令默认启用。 [#4772](https://github.com/Wox-launcher/Wox/issues/4772)
  - [`剪贴板`] 安装 LocalSend 插件后，可直接从剪贴板历史中通过 LocalSend 发送文本和图片。
  - [`浏览器书签`] 在 macOS 上支持搜索 Safari 书签。
  - [`设置`] 新增「大号（120%）」界面尺寸，在没有弹窗或输入框处于活动状态时按 Escape 可关闭设置窗口，并可在内置插件设置中直接打开对应语言的使用指南。 [#4715](https://github.com/Wox-launcher/Wox/issues/4715) [#4736](https://github.com/Wox-launcher/Wox/issues/4736) [#4737](https://github.com/Wox-launcher/Wox/issues/4737)
  - [`AI Chat`] 支持设置单条消息的最大工具调用轮数，达到上限时会提醒并保留已有回复，方便继续对话。 [#4729](https://github.com/Wox-launcher/Wox/issues/4729)
  - [`文件夹`] 支持使用 Ctrl+Enter（macOS 为 Cmd+Enter）直接打开文件所在目录。 [#4749](https://github.com/Wox-launcher/Wox/issues/4749)
  - [`插件`] `wpm install` 和 `wpm update` 支持通过快捷键按下载数、星标数、名称或最近更新时间排序，安装或卸载插件后保留列表位置；`wpm create` 改为一键复制用于 AI 创建插件的提示词。
  - [`快捷键`] 在 Windows、macOS 和 Linux 上支持将小键盘数字键作为独立快捷键使用，不再与主键盘数字键混淆。 [#4716](https://github.com/Wox-launcher/Wox/issues/4716)
  - [`Linux`] 在 KDE Wayland 上支持选中文本查询，并识别通过 Homebrew 安装的 AppImage，让更新继续由 Homebrew 管理。 [#4735](https://github.com/Wox-launcher/Wox/issues/4735)
  - [`安装`] 支持在 Windows、macOS 和 Linux 上使用单条命令快速安装 Wox。 [#4734](https://github.com/Wox-launcher/Wox/issues/4734)

- Fix
  - [`文件搜索`] 修复 Windows 快速索引未遵循忽略规则的问题，修改规则后无需重新扫描磁盘即可生效。 [#4759](https://github.com/Wox-launcher/Wox/issues/4759)
  - [`Quick Jump`] 修复 macOS 文件对话框卡顿的问题，并在点击提示按钮时保持焦点正常。 [#4761](https://github.com/Wox-launcher/Wox/issues/4761)
  - [`启动器`] 修复常规唤起 Wox 时误触发选中内容读取导致的延迟；修复 macOS 上光标位于密码输入框时 Wox 无法输入的问题，避免中文等输入法组合期间按 Escape 直接关闭 Wox，并修复搜索框选中高亮、光标位置偏移及多余滚动条与结果抖动。 [#4710](https://github.com/Wox-launcher/Wox/issues/4710) [#4743](https://github.com/Wox-launcher/Wox/issues/4743)
  - [`快捷键`] 修复首次设置时解除快捷键冲突后重新录制主快捷键未能重新注册的问题，并优化冲突提示引导。 [#4764](https://github.com/Wox-launcher/Wox/issues/4764)
  - [`剪贴板`] 修复 KDE Wayland 上反复弹出权限授权提示的问题，在目标窗口恢复焦点后再执行粘贴，并避免 Linux X11 上复制的图片被误识别为文本。 [#4714](https://github.com/Wox-launcher/Wox/issues/4714) [#4745](https://github.com/Wox-launcher/Wox/issues/4745)
  - [`截图`] 修复在 Windows 上截取已关闭或受限窗口时导致崩溃的问题，减少 Windows 录屏掉帧，确保全屏录制时控制按钮始终可见，并取消多余的截图成功提示。 [#4771](https://github.com/Wox-launcher/Wox/issues/4771)
  - [`OCR`] Windows 系统 OCR 不再调用 PowerShell，避免受限于安全策略时无法识别文字。 [#4721](https://github.com/Wox-launcher/Wox/issues/4721)
  - [`浏览器书签`] 恢复 Linux 上 Flatpak 浏览器与 Firefox 书签索引，并修复 Chromium 书签标题被文件夹名称覆盖的问题。 [#4712](https://github.com/Wox-launcher/Wox/issues/4712) [#4754](https://github.com/Wox-launcher/Wox/issues/4754)
  - [`应用`] 修复 Windows 设置项和 UWP 应用出现无关误匹配的问题。 [#4728](https://github.com/Wox-launcher/Wox/issues/4728)
  - [`AI Chat`] 修复流式回复在保活连接下卡住的问题。 [#4709](https://github.com/Wox-launcher/Wox/pull/4709) [@dragonish](https://github.com/dragonish)
  - [`Notes`] 修复 Windows 上最小化后无法继续输入的问题，并避免侧边栏按钮与 macOS 窗口控制按钮重叠。 [#4746](https://github.com/Wox-launcher/Wox/issues/4746)
  - [`设置`] 修复设置页面、下拉框、插件/主题列表以及主题详情中过长名称被裁切的问题。 [#4715](https://github.com/Wox-launcher/Wox/issues/4715) [#4751](https://github.com/Wox-launcher/Wox/issues/4751)
  - [`Linux`] 提升 Linux 文字渲染清晰度，修复 KDE 多显示器定位与截图问题，在窗口调整大小时保持工具栏高度，并修复更新后 Wayland 快捷键已生效时 Wox Doctor 仍误报警告的问题。 [#4711](https://github.com/Wox-launcher/Wox/issues/4711) [#4713](https://github.com/Wox-launcher/Wox/issues/4713)
  - [`Windows`] 在 Windows 上更新 `PATH` 环境变量后无需重启 Wox 即可生效，并修复窗口挂钩文件被占用时阻塞启动的问题。 [#4741](https://github.com/Wox-launcher/Wox/issues/4741) [#4774](https://github.com/Wox-launcher/Wox/issues/4774)

- Store
  - Plugin
    - [天气](https://gist.github.com/nanhaiya/7c624486991cdc91954c37e8af2c20d0) 使用 itab 天气接口查询中国城市当前天气和 7 天预报。 [#4708](https://github.com/Wox-launcher/Wox/pull/4708) [@nanhaiya](https://github.com/nanhaiya)
    - [Dictionary](https://github.com/skulltrail/Wox.Plugin.Dictionary) Look up word definitions directly in Wox. [#4724](https://github.com/Wox-launcher/Wox/pull/4724) [@skulltrail](https://github.com/skulltrail)
    - [Stickies](https://github.com/dragonish/Wox.Plugin.Stickies) 通过 Wox 创建、浏览、搜索和管理 Stickies 便签。 [#4730](https://github.com/Wox-launcher/Wox/pull/4730) [@dragonish](https://github.com/dragonish)
    - [portkill](https://gist.github.com/raphaelabl/38f5c43e8ebb4ea108c3bac3b142f1eb) Find processes listening on TCP/UDP ports and kill them after confirmation [#4760](https://github.com/Wox-launcher/Wox/pull/4760) [@raphaelabl](https://github.com/raphaelabl)
    - [Docker](https://gist.github.com/raphaelabl/37ee78251e9505523f1065235e2f0edd) Manage Docker containers, images, compose projects, volumes and networks, and start common dev services (Postgres, Keycloak, Redis, …) in one step [#4760](https://github.com/Wox-launcher/Wox/pull/4760) [@raphaelabl](https://github.com/raphaelabl)
    - [Projects](https://gist.github.com/raphaelabl/95d1871d1f5a147f99ea9651ccbecb06) Keep code projects in one folder: open them in the right IDE, start/end work sessions, archive and restore them, or store them on GitHub and clone them back [#4760](https://github.com/Wox-launcher/Wox/pull/4760) [@raphaelabl](https://github.com/raphaelabl)
    - [Docs](https://gist.github.com/raphaelabl/2327085e7fd421bbef328d1f34e35b55) Personal Markdown docs: create, search, quick-edit in Wox, open in Obsidian or VS Code, and hand them to Claude Code [#4760](https://github.com/Wox-launcher/Wox/pull/4760) [@raphaelabl](https://github.com/raphaelabl)
    - [Zen Browser](https://github.com/Autumn-Whisper/Wox.Plugin.Zen) 搜索 Zen 浏览器的 Spaces、Essentials、固定标签、文件夹、打开的标签页、书签与历史记录 [#4780](https://github.com/Wox-launcher/Wox/pull/4780) [@Autumn-Whisper](https://github.com/Autumn-Whisper)
  - Theme
    - [像素夜航](https://github.com/Wox-launcher/Wox.Theme.8bit) 深蓝底色、阶梯形像素边框，点缀冰蓝、薄荷绿和金黄。 [@Wox-launcher](https://github.com/Wox-launcher)
    - [粉色浪漫](https://github.com/dragonish/Wox.Theme.PinkRomance) 梦幻粉色浪漫，玫瑰花瓣与柔光环绕，配粉白内容区、玫瑰工具栏与深玫红选中。 [#4719](https://github.com/Wox-launcher/Wox/pull/4719) [@dragonish](https://github.com/dragonish)
    - [复古终端](https://github.com/dragonish/Wox.Theme.RetroTerminal) 复古终端绿配黑：等宽字体、青色链接，阶梯像素边框配 >█ 标签。 [#4726](https://github.com/Wox-launcher/Wox/pull/4726) [@dragonish](https://github.com/dragonish)
    - [东京之夜](https://gist.github.com/dragonish/f097c25e33c793b0fe10d923025436fb) Tokyo Night 配色的 Wox 移植：深蓝黑底、柔和蓝白文字，蓝灰选中配紫色指示条。非官方移植，与原作者无关。 [#4731](https://github.com/Wox-launcher/Wox/pull/4731) [@dragonish](https://github.com/dragonish)
    - [东京之夜浅色](https://gist.github.com/dragonish/8724090b5bbbdad6383644afb8e44305) Tokyo Night Light 配色的 Wox 移植：浅灰底、深蓝灰文字，浅灰选中配紫色指示条。非官方移植，与原作者无关。 [#4731](https://github.com/Wox-launcher/Wox/pull/4731) [@dragonish](https://github.com/dragonish)
    - [Joy-Con](https://github.com/dragonish/Wox.Theme.SwitchJoyCon) 炭黑平板框架，左侧为霓虹蓝色，右侧为霓虹红色：白色文本、黄绿色链接与选中状态。 [#4768](https://github.com/Wox-launcher/Wox/pull/4768) [@dragonish](https://github.com/dragonish)
    - [DualSense](https://github.com/dragonish/Wox.Theme.DualSense) DualSense 白底：四个彩色按键符号落在蓝线内侧的四个角，细蓝线点缀，选中行黑底白字。 [#4773](https://github.com/Wox-launcher/Wox/pull/4773) [@dragonish](https://github.com/dragonish)
    - [Xbox](https://github.com/dragonish/Wox.Theme.Xbox) Xbox Series 风格：黑底、白色正文、Xbox 绿点缀，接近直角的外框配一条绿色顶边。 [#4779](https://github.com/Wox-launcher/Wox/pull/4779) [@dragonish](https://github.com/dragonish)

## v2.5.1-beta.1 - 2026-11-28

Wox 启动和搜索更快、占用内存更低，安装包体积也明显减小。现在还可以直接把图片粘贴到搜索框、按需下载包括西班牙语在内的语言包，并在 Wox Doctor 中查看实时速度与运行状态。

![Wox v2.5.1-beta.1 Faster & Lighter cover with a Wox Doctor performance preview](https://raw.githubusercontent.com/Wox-launcher/Wox/refs/heads/master/screenshots/changelog-v2.5.1-beta.1-performance.png)

- Improve
  - [`性能`] Windows 上唤起 Wox 更快，输入搜索和截图时占用更少内存，安装包体积也明显减小。
  - [`稳定性`] 当单个插件卡顿或响应过慢时保持全局搜索流畅，插件被暂停时会弹出提示并可直接跳转到 Wox Doctor 查看。备份、数据恢复、插件更新以及系统休眠唤醒后的恢复也更可靠。
  - [`Wox Doctor`] 将内存监控整合进 Wox Doctor，支持通过 `doctor perf` 查看启动器和插件的实时耗时，并可导出便于分享的诊断报告。
  - [`云同步`] 遇到同步冲突时保留双方内容而不再静默覆盖，并支持按需开启跨平台快捷键同步。
  - [`语言`] 新增西班牙语支持；除英语和简体中文外，其余语言包改为按需下载并支持离线缓存，可在设置中查看进度或重新下载。 [#4720](https://github.com/Wox-launcher/Wox/issues/4720)
  - [`启动器`] 支持直接将复制的图片或图片文件粘贴到搜索框中，交给支持的插件处理。 [#4756](https://github.com/Wox-launcher/Wox/issues/4756)
  - [`搜索`] 一键清除当前所有筛选条件，并可更方便地更新或取消已保存的默认筛选。
  - [`文件搜索`] 加快 Windows 上的索引搜索和最近文件加载速度，消除 Windows 文件索引服务的后台空闲 CPU 占用，并在全局搜索的文件结果达到上限时提供「搜索更多」选项。
  - [`剪贴板`] 安装 LocalSend 插件后，可直接从剪贴板历史中通过 LocalSend 发送文本和图片。
  - [`浏览器书签`] 在 macOS 上支持搜索 Safari 书签。
  - [`设置`] 新增「大号（120%）」界面尺寸，在没有弹窗或输入框处于活动状态时按 Escape 可关闭设置窗口，并可在内置插件设置中直接打开对应语言的使用指南。 [#4715](https://github.com/Wox-launcher/Wox/issues/4715) [#4736](https://github.com/Wox-launcher/Wox/issues/4736) [#4737](https://github.com/Wox-launcher/Wox/issues/4737)
  - [`AI Chat`] 支持设置单条消息的最大工具调用轮数，达到上限时会提醒并保留已有回复，方便继续对话。 [#4729](https://github.com/Wox-launcher/Wox/issues/4729)
  - [`文件夹`] 支持使用 Ctrl+Enter（macOS 为 Cmd+Enter）直接打开文件所在目录。 [#4749](https://github.com/Wox-launcher/Wox/issues/4749)
  - [`插件`] `wpm install` 和 `wpm update` 支持通过快捷键按下载数、星标数、名称或最近更新时间排序，安装或卸载插件后保留列表位置；`wpm create` 改为一键复制用于 AI 创建插件的提示词。
  - [`快捷键`] 在 Windows、macOS 和 Linux 上支持将小键盘数字键作为独立快捷键使用，不再与主键盘数字键混淆。 [#4716](https://github.com/Wox-launcher/Wox/issues/4716)
  - [`Linux`] 在 KDE Wayland 上支持选中文本查询，并识别通过 Homebrew 安装的 AppImage，让更新继续由 Homebrew 管理。 [#4735](https://github.com/Wox-launcher/Wox/issues/4735)
  - [`安装`] 支持在 Windows、macOS 和 Linux 上使用单条命令快速安装 Wox。 [#4734](https://github.com/Wox-launcher/Wox/issues/4734)

- Fix
  - [`文件搜索`] 修复 Windows 快速索引未遵循忽略规则的问题，修改规则后无需重新扫描磁盘即可生效。 [#4759](https://github.com/Wox-launcher/Wox/issues/4759)
  - [`Quick Jump`] 修复 macOS 文件对话框卡顿的问题，并在点击提示按钮时保持焦点正常。 [#4761](https://github.com/Wox-launcher/Wox/issues/4761)
  - [`启动器`] 修复 macOS 上光标位于密码输入框时 Wox 无法输入的问题，避免中文等输入法组合期间按 Escape 直接关闭 Wox，并修复搜索框选中高亮、光标位置偏移及多余滚动条与结果抖动。 [#4710](https://github.com/Wox-launcher/Wox/issues/4710) [#4743](https://github.com/Wox-launcher/Wox/issues/4743)
  - [`剪贴板`] 修复 KDE Wayland 上反复弹出权限授权提示的问题，并在目标窗口恢复焦点后再执行粘贴。 [#4714](https://github.com/Wox-launcher/Wox/issues/4714) [#4745](https://github.com/Wox-launcher/Wox/issues/4745)
  - [`截图`] 减少 Windows 录屏掉帧，确保全屏录制时控制按钮始终可见，并取消多余的截图成功提示。
  - [`OCR`] Windows 系统 OCR 不再调用 PowerShell，避免受限于安全策略时无法识别文字。 [#4721](https://github.com/Wox-launcher/Wox/issues/4721)
  - [`浏览器书签`] 恢复 Linux 上 Flatpak 浏览器与 Firefox 书签索引，并修复 Chromium 书签标题被文件夹名称覆盖的问题。 [#4712](https://github.com/Wox-launcher/Wox/issues/4712) [#4754](https://github.com/Wox-launcher/Wox/issues/4754)
  - [`应用`] 修复 Windows 设置项和 UWP 应用出现无关误匹配的问题。 [#4728](https://github.com/Wox-launcher/Wox/issues/4728)
  - [`AI Chat`] 修复流式回复在保活连接下卡住的问题。 [#4709](https://github.com/Wox-launcher/Wox/pull/4709) [@dragonish](https://github.com/dragonish)
  - [`Notes`] 修复 Windows 上最小化后无法继续输入的问题，并避免侧边栏按钮与 macOS 窗口控制按钮重叠。 [#4746](https://github.com/Wox-launcher/Wox/issues/4746)
  - [`设置`] 修复设置页面、下拉框及插件/主题列表中文字被裁切的问题。 [#4715](https://github.com/Wox-launcher/Wox/issues/4715) [#4751](https://github.com/Wox-launcher/Wox/issues/4751)
  - [`Linux`] 提升 Linux 文字渲染清晰度，修复 KDE 多显示器定位与截图问题，并在窗口调整大小时保持工具栏高度。 [#4711](https://github.com/Wox-launcher/Wox/issues/4711) [#4713](https://github.com/Wox-launcher/Wox/issues/4713)
  - [`Windows`] 修复窗口挂钩文件被占用时阻塞 Wox 启动的问题。 [#4741](https://github.com/Wox-launcher/Wox/issues/4741)

- Store
  - Plugin
    - [天气](https://gist.github.com/nanhaiya/7c624486991cdc91954c37e8af2c20d0) 使用 itab 天气接口查询中国城市当前天气和 7 天预报。 [#4708](https://github.com/Wox-launcher/Wox/pull/4708) [@nanhaiya](https://github.com/nanhaiya)
    - [Dictionary](https://github.com/skulltrail/Wox.Plugin.Dictionary) Look up word definitions directly in Wox. [#4724](https://github.com/Wox-launcher/Wox/pull/4724) [@skulltrail](https://github.com/skulltrail)
    - [Stickies](https://github.com/dragonish/Wox.Plugin.Stickies) 通过 Wox 创建、浏览、搜索和管理 Stickies 便签。 [#4730](https://github.com/Wox-launcher/Wox/pull/4730) [@dragonish](https://github.com/dragonish)
    - [portkill](https://gist.github.com/raphaelabl/38f5c43e8ebb4ea108c3bac3b142f1eb) Find processes listening on TCP/UDP ports and kill them after confirmation [#4760](https://github.com/Wox-launcher/Wox/pull/4760) [@raphaelabl](https://github.com/raphaelabl)
    - [Docker](https://gist.github.com/raphaelabl/37ee78251e9505523f1065235e2f0edd) Manage Docker containers, images, compose projects, volumes and networks, and start common dev services (Postgres, Keycloak, Redis, …) in one step [#4760](https://github.com/Wox-launcher/Wox/pull/4760) [@raphaelabl](https://github.com/raphaelabl)
    - [Projects](https://gist.github.com/raphaelabl/95d1871d1f5a147f99ea9651ccbecb06) Keep code projects in one folder: open them in the right IDE, start/end work sessions, archive and restore them, or store them on GitHub and clone them back [#4760](https://github.com/Wox-launcher/Wox/pull/4760) [@raphaelabl](https://github.com/raphaelabl)
    - [Docs](https://gist.github.com/raphaelabl/2327085e7fd421bbef328d1f34e35b55) Personal Markdown docs: create, search, quick-edit in Wox, open in Obsidian or VS Code, and hand them to Claude Code [#4760](https://github.com/Wox-launcher/Wox/pull/4760) [@raphaelabl](https://github.com/raphaelabl)
  - Theme
    - [像素夜航](https://github.com/Wox-launcher/Wox.Theme.8bit) 深蓝底色、阶梯形像素边框，点缀冰蓝、薄荷绿和金黄。 [@Wox-launcher](https://github.com/Wox-launcher)
    - [粉色浪漫](https://github.com/dragonish/Wox.Theme.PinkRomance) 梦幻粉色浪漫，玫瑰花瓣与柔光环绕，配粉白内容区、玫瑰工具栏与深玫红选中。 [#4719](https://github.com/Wox-launcher/Wox/pull/4719) [@dragonish](https://github.com/dragonish)
    - [复古终端](https://github.com/dragonish/Wox.Theme.RetroTerminal) 复古终端绿配黑：等宽字体、青色链接，阶梯像素边框配 >█ 标签。 [#4726](https://github.com/Wox-launcher/Wox/pull/4726) [@dragonish](https://github.com/dragonish)
    - [东京之夜](https://gist.github.com/dragonish/f097c25e33c793b0fe10d923025436fb) Tokyo Night 配色的 Wox 移植：深蓝黑底、柔和蓝白文字，蓝灰选中配紫色指示条。非官方移植，与原作者无关。 [#4731](https://github.com/Wox-launcher/Wox/pull/4731) [@dragonish](https://github.com/dragonish)
    - [东京之夜浅色](https://gist.github.com/dragonish/8724090b5bbbdad6383644afb8e44305) Tokyo Night Light 配色的 Wox 移植：浅灰底、深蓝灰文字，浅灰选中配紫色指示条。非官方移植，与原作者无关。 [#4731](https://github.com/Wox-launcher/Wox/pull/4731) [@dragonish](https://github.com/dragonish)

## v2.5.0 - 2026-11-09

插件现在可以打开原生窗口，也可以让你直接在搜索结果的预览中操作。计时器和听写改为独立插件，可在 Wox 商店按需安装，查看[此博客](https://www.woxlauncher.com/zh/blog/a-smaller-core-with-plugins.html)了解我们为什么这么做。

![Wox v2.5.0 Native UI for Plugins cover with an illustrated chart preview](https://raw.githubusercontent.com/Wox-launcher/Wox/refs/heads/master/screenshots/changelog-v2.5.0-woxview.png)

- Add
  - [`WoxView`] 使用 WoxView 的插件可以在独立窗口或搜索结果预览里提供表单、选项和实时图表，你可以直接填写、调整和查看。
  - [`文本片段`] 保存和搜索常用文本，可从 Wox 复制，也可设置为输入关键词时自动展开。片段还能插入当天日期或当前剪贴板文本等内容。 [#4702](https://github.com/Wox-launcher/Wox/issues/4702)

- Improve
  - [`计时器`和`听写`] 可以在 Wox 商店按需安装这两个插件。升级时，Wox 会迁移已有的插件设置。
  - [`截图`] 用荧光笔标记截图，之后还可以编辑笔迹。可选择预设宽高比，并在调整截图区域大小时锁定比例。 [#4704](https://github.com/Wox-launcher/Wox/issues/4704)
  - [`AI Chat`] 支持通过 LM Studio 连接本地模型，并在等待回复时显示提示。 [#4692](https://github.com/Wox-launcher/Wox/issues/4692)
  - [`Quick Jump`] 在 Directory Opus 中直接打字即可搜索，搜索框会显示在当前窗格旁。 [#4688](https://github.com/Wox-launcher/Wox/pull/4688) [@momadacoding](https://github.com/momadacoding)
  - [`转换器`] 使用 `to datetime` 或 `to dt` 把 Unix 时间戳转换为本地日期和时间。 [#4685](https://github.com/Wox-launcher/Wox/issues/4685)
  - [`快捷键`] 可单独使用 Insert 或 Delete 作为快捷键，也可在 Windows、macOS 和 Hyprland 上长按受支持的按键触发快捷键。
  - [`搜索`] 可以搜索筛选选项，并为各个插件命令保存默认筛选条件。
  - [`插件`] 在工具栏查看插件安装和更新进度，也可以直接在插件通知里执行操作。
  - [`插件商店`] 查看下载数和 GitHub 星标数，并按下载数、星标数、名称或最近更新时间排序。

- Fix
  - [`剪贴板`] 在 Wayland 上读取最新的剪贴板内容，避免在原有文本末尾额外添加换行。
  - [`Notes`] 在 Markdown 和预览之间切换时保留空行，并修复标题文字被裁切的问题。
  - [`设置`] 保存插件设置后刷新页面时，保留当前输入框的焦点和选中的内容。
  - [`Quick Jump`] 修复启用打字搜索时，文件资源管理器右键菜单的快捷键失效的问题。 [#4698](https://github.com/Wox-launcher/Wox/pull/4698) [@yiumanlenong](https://github.com/yiumanlenong)

- Store
  - Plugin
    - [计时器](https://github.com/Wox-launcher/Wox.Plugin.Timer) 创建和管理倒计时 [@Wox-launcher](https://github.com/Wox-launcher)
    - [听写](https://github.com/Wox-launcher/Wox.Plugin.Dictation) 离线语音识别、AI 润色与自定义动作。 [@Wox-launcher](https://github.com/Wox-launcher)
    - [MultiTranslate for Wox](https://github.com/designstudio/MultiTranslate-for-Wox) Multi-provider translation for Wox. Google, Microsoft, DeepL and more. UI follows the Wox language automatically. [#4694](https://github.com/Wox-launcher/Wox/pull/4694) [@designstudio](https://github.com/designstudio)
    - [SiYuan](https://gist.github.com/hsopex/64693eab1cf4e4e62fa200faae087976) 搜索 SiYuan 笔记并快速创建闪念速记 [#4699](https://github.com/Wox-launcher/Wox/pull/4699) [@hsopex](https://github.com/hsopex)
    - [JetBrains Projects](https://github.com/tomsquest/Wox.Plugin.JetBrainsProjects) Search the recent projects of your JetBrains IDEs and open them [#4701](https://github.com/Wox-launcher/Wox/pull/4701) [@tomsquest](https://github.com/tomsquest)
    - [电台](https://github.com/qianlifeng/Wox.Plugin.Radio) 在 Wox 中收听网络电台 [@qianlifeng](https://github.com/qianlifeng)

## v2.4.9 - 2026-10-31

支持导入Raycast的设置以及插件；AI Chat支持项目；增强Omarchy系统适配，新增Omarchy Auto主题，可以跟随Omarchy的主题。


![Wox v2.4.9: Raycast import and Omarchy support](https://raw.githubusercontent.com/Wox-launcher/Wox/refs/heads/master/screenshots/changelog-v2.4.9.png)

- Add
  - [`Raycast`] 在设置过程中导入 Raycast 导出文件，带入受支持的设置、快捷键、笔记、剪贴板历史等数据。还可以导入本机已安装的兼容扩展，在 Wox 中使用其命令。
  - [`Omarchy`] 自动跟随当前桌面主题，并在 Wox 中搜索 Omarchy 菜单命令。详情参考：[https://www.woxlauncher.com/blog/wox-launcher-loves-omarchy.html](https://www.woxlauncher.com/blog/wox-launcher-loves-omarchy.html)

- Improve
  - [`Notes`] 在侧边栏整理和置顶笔记，搜索笔记，并在打开的笔记中查找文字。
  - [`AI Chat`] 搜索对话历史，并在设置中测试服务商连接。并支持项目分组。
  - [`Linux`] 在 Hyprland 上唤起已运行的应用窗口，包括切换到其他工作区，并可选择窗口截图。应用结果可显示 CPU 和内存占用。Omarchy 上可使用选中的文字搜索。
  - [`Web Search`] 可直接在 Wox 中打开保存的网站和搜索，并选择让页面在后台运行。**已有 WebView 网站会迁移到 Web Search**。查询热键可打开不带结果列表的预览。 [#4659](https://github.com/Wox-launcher/Wox/issues/4659)
  - [`Hotkey`] 可选择使用 Emacs 或 Vim 风格按键浏览结果和操作面板，并自定义筛选快捷键。 [#4682](https://github.com/Wox-launcher/Wox/issues/4682)
  - [`Screenshot`] 压缩 MP4 录制文件，并在保存时显示进度。
  - [`Quick Jump`] 切换文件对话框到已打开的文件夹时，支持使用 Directory Opus。 [#4670](https://github.com/Wox-launcher/Wox/pull/4670) [@momadacoding](https://github.com/momadacoding)
  - [`Plugin`] 可使用 `wpm update` 更新命令更新已安装的插件。

- Fix
  - [`Clipboard`] 修复剪贴板历史较大时搜索响应缓慢，包括含有大量图片或长文本的历史。
  - [`Query`] 修复零散字母匹配排在紧密匹配之前，以及不相关的历史搜索影响结果排序。
  - [`Launcher`] 修复显示器缩放比例不同时启动器出现在错误屏幕，并更可靠地恢复窗口位置。 [#4680](https://github.com/Wox-launcher/Wox/issues/4680)
  - [`Screenshot`] 修复编辑工具栏出现在其他屏幕，以及 Linux 录制画面包含录制边框。
  - [`Windows`] 恢复可调整大小的 Wox 窗口的贴靠功能，并修复启用软件渲染时隐藏 Wox 导致卡死。 [#4637](https://github.com/Wox-launcher/Wox/issues/4637)
  - [`Browser`] 修复 Windows 上 Wox 链接未使用默认浏览器打开。 [#4674](https://github.com/Wox-launcher/Wox/issues/4674)

- Store
  - Plugin
    - [Asyntai AI Chatbot](https://asyntai.com/documentation/integrations/wox/) Read your website chats, leads and tickets, and ask your Asyntai AI chatbot, right from Wox. [#4672](https://github.com/Wox-launcher/Wox/pull/4672) [@asyntai](https://github.com/asyntai)
    - [TOTP Codes](https://github.com/sqlwwx/Wox.Plugin.Totp) TOTP 验证码查询/复制，本地存储，支持 otpauth:// 添加 [#4676](https://github.com/Wox-launcher/Wox/pull/4676) [@sqlwwx](https://github.com/sqlwwx)
    - [Window Pin](https://gist.github.com/qianlifeng/03c57db33077eda40b352dc6aa67c039) Keep Windows applications above other windows [@qianlifeng](https://github.com/qianlifeng)
  - Theme
    - [西方油画](https://github.com/dragonish/Wox.Theme.WesternOilPainting) 鼠尾草绿、赭金与天青笔触的油画外框，配暖白画布内容区、粉色搜索框、金色工具栏与深焦茶选中。 [#4678](https://github.com/Wox-launcher/Wox/pull/4678) [@dragonish](https://github.com/dragonish)

## v2.4.8 - 2026-10-25

文件搜索更快，也更省内存。现在可以用 Ctrl/Cmd+Enter 打开应用新窗口，并自行选择截图保存位置。
![](https://raw.githubusercontent.com/Wox-launcher/Wox/refs/heads/master/screenshots/filesearch.png)

- Improve
  - [`File Search`] 加快文件名和路径搜索，整理文件列表时更省内存。改进拼音匹配，匹配程度相同时优先显示较短名称，回收站中的文件排在最后。可设置不带 `f` 关键词搜索时显示的文件数量。
  - [`App`] 支持用 Ctrl/Cmd+Enter 请求打开应用新窗口 [#4657](https://github.com/Wox-launcher/Wox/issues/4657)。Windows 上可搜索并打开控制面板项目和任务。减少扫描，同时保持应用列表及时更新。
  - [`Folder`] 支持用 `cd` 或自定义的 Folder 关键词浏览文件夹，从文件搜索按 Shift+Enter 进入时也会沿用该关键词。预览默认收起，需要时再打开。
  - [`Screenshot`] 可将截图保存到自选文件夹，包括 OneDrive 文件夹。已有截图会自动迁移，迁移期间仍可搜索。Windows 上支持使用通过 Scoop 安装的 FFmpeg 录制，且不会弹出控制台窗口。
  - [`Preview`] 支持插件预览实时更新，同时保留滚动位置、选中文字和动画。重新唤起 Wox 时刷新预览内容。
  - [`Settings`] 支持使用软件渲染来绕过显卡驱动问题，并提供「重启 Wox」按钮使更改生效。也可直接搜索「重启 Wox」命令 [#4637](https://github.com/Wox-launcher/Wox/issues/4637)。
  - [`Feedback`] 可重启进入调试模式，收集更详细的崩溃和卡顿信息。开启时会显示调试模式标签。
  - [`Linux`] 改善设置中输入和滚动时的响应速度。

- Fix
  - [`File Search`] 修复文件变化后结果缺失或未及时更新。macOS 系统最近文件列表为空或不可用时，改为显示最近修改的文件。
  - [`Quick Jump`] 确保当前文件夹中的文件排在其他位置的匹配结果之前。
  - [`Query`] 备用搜索始终排在普通匹配结果之后，即使经常使用也不会抢占前排。
  - [`App`] 修复 Windows 应用图标缺失，以及快捷方式未显示自定义图标 [#4665](https://github.com/Wox-launcher/Wox/issues/4665)。Linux 上，修复其他应用启动项不可用时，新安装的应用迟迟不出现。
  - [`Plugin`] 修复上级文件夹中的无关文件导致 Node.js 插件无法启动。启动失败时及时显示实际原因，避免长时间等待连接超时 [#4651](https://github.com/Wox-launcher/Wox/issues/4651)。
  - [`Settings`] 修复插件多选设置丢失已有选项、插件提供的设置未显示，以及设置实时刷新时丢失编辑内容或按钮失效。 [#4644](https://github.com/Wox-launcher/Wox/pull/4644) [@stmluyuer](https://github.com/stmluyuer) [#4647](https://github.com/Wox-launcher/Wox/pull/4647) [@dragonish](https://github.com/dragonish)
  - [`AI Chat`] 修复 Windows 上启动器隐藏时，对话窗口有时不显示回答 [#4646](https://github.com/Wox-launcher/Wox/issues/4646)。
  - [`Windows`] 修复启用软件渲染时隐藏 Wox 导致卡死 [#4637](https://github.com/Wox-launcher/Wox/issues/4637)。修复长时间使用后窗口空白、图标缺失和文件选择器无法打开 [#4639](https://github.com/Wox-launcher/Wox/issues/4639)。

- Store
  - Plugin
    - [端口生成器](https://github.com/dragonish/Wox.Plugin.PortGenerator) 检查端口占用 / 生成随机可用端口。 [#4635](https://github.com/Wox-launcher/Wox/pull/4635) [@dragonish](https://github.com/dragonish)
    - [ASCII 艺术字生成器](https://github.com/dragonish/Wox.Plugin.ASCIIArtGenerator) 生成 ASCII 艺术字符串。 [#4655](https://github.com/Wox-launcher/Wox/pull/4655) [@dragonish](https://github.com/dragonish)
    - [颜文字](https://github.com/dragonish/Wox.Plugin.Kaomoji) 搜索并复制颜文字。 [#4662](https://github.com/Wox-launcher/Wox/pull/4662) [@dragonish](https://github.com/dragonish)
  - Theme
    - [Dracula](https://gist.github.com/dragonish/c6118868fc93e7519ef1d11b2a5b0248) A dark theme inspired by the Dracula palette: near-black background, soft-white text, purple selection and cyan accents. Unofficial, not affiliated with Dracula Theme. [#4640](https://github.com/Wox-launcher/Wox/pull/4640) [@dragonish](https://github.com/dragonish)
    - [墨分五色](https://gist.github.com/dragonish/2cf9d018af5fd48991be9de497128d81) 宣纸背景，配以五种墨色——焦墨、浓墨、重墨、淡墨和清墨——并以一枚朱砂印章作为点缀。 [#4641](https://github.com/Wox-launcher/Wox/pull/4641) [@dragonish](https://github.com/dragonish)
    - [黛](https://gist.github.com/dragonish/9278791e2a2e09ee4281f97a45545730) 深邃的蓝黑色黛底，月白色的文字，矿物淡石青的点缀，以及一道朱砂印章笔触。 [#4642](https://github.com/Wox-launcher/Wox/pull/4642) [@dragonish](https://github.com/dragonish)

## v2.4.7 - 2026-10-15

此版本带来离线模式，便携支持，并支持在 Windows 上从 Flow Launcher 导入快捷键、主题和插件。

![](https://raw.githubusercontent.com/Wox-launcher/Wox/refs/heads/master/screenshots/import_from_flow_launcher.png)

- Add
  - [`Privacy`] 开启离线模式可暂停 Wox 的联网功能和所有第三方插件，同时继续使用本地搜索。
  - [`Portable Mode`] 只需要在Wox可执行文件旁边新建`wox-user`目录，Wox下次启动的时候就会默认使用这个配置目录。这种方式允许您将Wox以及配置复制到任何地方启动，同时保留配置。
  - [`Flow Launcher`] Windows 首次设置时可导入热键、查询别名、常规设置、当前主题和已安装插件，继续沿用熟悉的快捷键和插件。

- Improve
  - [`Screenshot`] 可选中指针下的按钮或窗口内其他区域，用滚轮选择更大的上层区域。可拖动编辑工具栏，更快粘贴截图，保存的截图也会跟随自定义用户数据目录。
  - [`App`] 支持将 macOS 应用移到废纸篓来卸载。更新应用列表时更省 CPU，Windows 应用网格的列表更简洁，图标更清晰。
  - [`File Search`] 无需输入 `f` 关键词，也能在搜索中找到文件。
  - [`Converter`] 可选择默认显示货币，或跟随系统地区，货币计算时不必再指定目标货币。 [#4619](https://github.com/Wox-launcher/Wox/pull/4619) [@mtsgsr](https://github.com/mtsgsr)
  - [`Notes`] 可在结果旁预览笔记及其中的图片，并查看最后更新时间。
  - [`Hotkey`] 用 Ctrl/Cmd+, 打开设置，用 Ctrl/Cmd+W 关闭当前窗口或内嵌网页。从笔记或 AI 对话中打开设置时，会直接进入对应插件的设置页。
  - [`Query`] 撤销或重做查询时，恢复之前选中的结果。
  - [`Data`] 在可执行文件旁创建 `wox-user` 文件夹，即可将设置、插件、主题及其他用户数据保存在这份 Wox 旁边。
  - [`Backup`] 开启自动备份后，Wox 运行期间每天备份一次。可在设置中删除旧备份，查看备份进度，已有备份进行时不会重复启动。
  - [`Cloud Sync`] 夜间清理旧同步历史，减少磁盘占用。

- Fix
  - [`Query`] 置顶结果显示在所有分组之前，且仅对保存置顶时的查询生效。刷新时保留可见结果，备用搜索也不再等待响应较慢的插件。
  - [`Clipboard`] 修复从 Wox 复制的文字和图片没有出现在剪贴板历史中 [#4620](https://github.com/Wox-launcher/Wox/issues/4620)。
  - [`Plugin`] 修复使用相同入口文件名的 Python 插件互相干扰 [#4628](https://github.com/Wox-launcher/Wox/issues/4628)。
  - [`Backup`] 修复恢复备份时文件仍被占用的问题，并防止恢复的数据被较旧的云端数据覆盖。跳过无法读取的插件文件，避免整个备份中断。
  - [`Notes`] 修复输入 `- [ ] ` 没有创建待办事项。 [#4618](https://github.com/Wox-launcher/Wox/pull/4618) [@lmgarret](https://github.com/lmgarret)
  - [`Settings`] 文本输入框在焦点移开后保存，关闭代理后正确应用更改，并恢复 macOS 设置窗口的拖动。
  - [`Theme`] 修复主题包含其他 Wox 版本的选项时无法加载。
  - [`Windows`] 修复关闭网页预览并隐藏 Wox 后，内存仍未释放。

- Store
  - Plugin
    - [Wox.Plugin.Manasikāra](https://github.com/Archetype444/Wox.Plugin.Manasikara) Continuous focus and deep focus, three Pomodoro variants, meditation and countdown timers with configurable singing-bowl chimes and activity prompts. [#4621](https://github.com/Wox-launcher/Wox/pull/4621) [@Archetype444](https://github.com/Archetype444)
    - [Nbnhhsh](https://github.com/dragonish/Wox.Plugin.Nbnhhsh) 「能不能好好说话？」拼音首字母缩写翻译工具 [#4624](https://github.com/Wox-launcher/Wox/pull/4624) [@dragonish](https://github.com/dragonish)
    - [PowerToys](https://github.com/dragonish/Wox.Plugin.PowerToys) 允许用户从 Wox 启动某些 PowerToys 程序。 [#4626](https://github.com/Wox-launcher/Wox/pull/4626) [@dragonish](https://github.com/dragonish)
    - [QRCode](https://github.com/dragonish/Wox.Plugin.QRCode) 生成二维码 / 截图识别二维码。 [#4630](https://github.com/Wox-launcher/Wox/pull/4630) [@dragonish](https://github.com/dragonish)

## v2.4.6 - 2026-10-06

此版本主要增强了截图插件，Folder插件以及其他BUG修复。同时我们还微调了Wox的内置主题样式。您现在也可以使用`Ctrl/Cmd + P`来暂时隐藏/显示预览面板。
![](https://raw.githubusercontent.com/Wox-launcher/Wox/refs/heads/master/screenshots/guide/plugin_screenshot_show_background.png)

- Improve
  - [`Screenshot`] 可截取窗口或任意区域，在图上涂写，并保存为 PNG 或 GIF、WebP、MP4 短动画。按 Space 把壁纸铺在选区后面，也可从历史或剪贴板再次编辑。
  - [`Folder`] 文件夹列表以 `..` 开头，Enter 返回上一级。Shift+Enter 在 Wox 里打开文件夹，或文件所在的文件夹。
  - [`Clipboard`] 再次复制链接后，搜索时显示网页标题和图片。Hyprland、X11 和 Plasma 上，复制的文字可以显示来源应用。未开启「默认显示收藏项」时，普通列表不显示收藏，`cb fav` 按使用次数排序 [#4592](https://github.com/Wox-launcher/Wox/issues/4592)。
  - [`Converter`] 支持 156 种货币，并区分 Mbps 和 MBps。
  - [`Calculator`] 计算时可使用数字分隔符，例如 `1,000` 或 `1_000`。
  - [`Preview`] 可用 Ctrl/Cmd+P 打开收起的预览，源代码文件显示为带颜色的代码。
  - [`Launcher`] 界面大小也用于聊天、设置和其他窗口 [#4586](https://github.com/Wox-launcher/Wox/issues/4586)。可选择启动器出现在哪块屏幕 [#4597](https://github.com/Wox-launcher/Wox/issues/4597)。工具栏只保留主要操作。
  - [`Hotkey`] 可单独用 Windows 键唤起启动器，开始菜单保持关闭 [#4595](https://github.com/Wox-launcher/Wox/issues/4595)。
  - [`Theme`] 在桌面支持时模糊启动器背景，并可调节工具栏的磨砂程度。
  - [`Cloud Sync`] 同步状态显示 Free 或 Pro、等待同步的数量，以及每次同步的大小。
  - [`AI Chat`] 可跨段落、列表和代码选中并复制回答。
  - [`Plugin`] 密码输入会遮住内容。卸载插件时可以选择保留缓存。
  - [`Feedback`] 可只用内置插件重启来排查问题。提示会一直显示，直到正常启动并恢复其他插件。

- Fix
  - [`Query`] 修复没有结果时搜索一直转圈：已禁用的插件仍会被询问 [#4615](https://github.com/Wox-launcher/Wox/issues/4615)。粘贴的查询会去掉开头和结尾的空行。
  - [`AI Chat`] 修复从选中内容、文件或历史打开聊天时，自定义关键词不生效 [#4611](https://github.com/Wox-launcher/Wox/issues/4611)。
  - [`App`] 修复同一个 Windows 程序同时以快捷方式和可执行文件出现时列出多条 [#4599](https://github.com/Wox-launcher/Wox/issues/4599)。
  - [`Screenshot`] 修复钉住的截图被其他窗口挡住。
  - [`Launcher`] 修复从开始页移除一项后启动器关闭，以及清空热键或链接带入的查询后不回到最近使用。
  - [`Notes`] 修复在预览中插入文字后标题级别跑到别的行，以及图片滚出屏幕后高度变化。
  - [`Color`] 修复搜索过的颜色没有记入历史。
  - [`Hotkey`] 修复 Wox 无法接管的 Windows 键组合，Win+L 仍会锁定电脑 [#4604](https://github.com/Wox-launcher/Wox/issues/4604)。GNOME 上，Wox 注册热键后，残留的自定义快捷键不再抢走按键。
  - [`Onboarding`] 修复 macOS 首次引导跳过权限步骤 [#4603](https://github.com/Wox-launcher/Wox/issues/4603)。
  - [`Plugin`] 修复插件重新连接后操作没有反应 [#4588](https://github.com/Wox-launcher/Wox/issues/4588)。修复 Windows 上插件文件解压到错误目录，以及从开始页打开插件时使用了 `*` 而不是关键词。
  - [`Icon`] 修复部分应用图标变成纯黑，例如 Code - OSS。

- Store
  - Plugin
    - [股票](https://gist.github.com/qianlifeng/a99f529ece21561ff7b73d872e72998c) 查询 A 股、港股和美股报价。 [@qianlifeng](https://github.com/qianlifeng)
    - [Stopwatch](https://github.com/lmgarret/wox-stopwatch-plugin) Stopwatch with laps, live in the launcher [@lmgarret](https://github.com/lmgarret)
    - [天气](https://gist.github.com/qianlifeng/25d66a91de168cb7e210f2cf756960c2) 用 wttr.in 查看当前天气和未来几天。 [@qianlifeng](https://github.com/qianlifeng)
    - [词数统计](https://gist.github.com/qianlifeng/bf1b14e74b6cbecd6fcc8fc6ede94f7f) 统计查询文本或选中文本中的词数及文本信息 [@qianlifeng](https://github.com/qianlifeng)
    - [游戏](https://github.com/Wox-launcher/Wox.Plugin.Games) 搜索 Steam、Epic、GOG、Ubisoft Connect、EA、Battle.net、Xbox 和 itch.io 里已安装的游戏。 [@Wox-launcher](https://github.com/Wox-launcher)
    - [IMDB](https://gist.github.com/qianlifeng/dc6511115bdde92b3976369c4b675ebe) Search TMDB movies and TV, with posters and ratings [@qianlifeng](https://github.com/qianlifeng)
    - [Clash Verge](https://gist.github.com/qianlifeng/db55c71d2bef5359af515f309be4d23d) 查看本机 Clash Verge 运行状态，并切换代理节点。 [@qianlifeng](https://github.com/qianlifeng)

## v2.4.5 - 2026-09-23

此版本新增给任意结果设置全局快捷键或者搜索别名。
![](https://raw.githubusercontent.com/Wox-launcher/Wox/refs/heads/master/screenshots/result_hotkey_alias.png)

- Improve
  - [`Theme`] 新增 `.wox-theme`主题格式
  - [`Web Search`] 用 Ctrl/Cmd+Enter 在启动器里打开搜到的网页 [#4574](https://github.com/Wox-launcher/Wox/issues/4574)。
  - [`Launcher`] 可从工具栏或 Ctrl/Cmd+Shift+K 打开关于菜单。
    ![](https://raw.githubusercontent.com/Wox-launcher/Wox/refs/heads/master/screenshots/about_panel.png)
  - [`AI Chat`] 在对话里用 @ 提及插件。
    ![](https://raw.githubusercontent.com/Wox-launcher/Wox/refs/heads/master/screenshots/ai_chat_ask_plugin.png)
  - [`Shell`] 用 Ctrl/Cmd+T 在系统终端打开当前命令。
  - [`Hotkey`] 全屏时忽略启动器热键 [#4573](https://github.com/Wox-launcher/Wox/issues/4573)，COSMIC 支持全局快捷键 [#4576](https://github.com/Wox-launcher/Wox/issues/4576)。
  - [`Folder`] 可预览文件夹内容，并复制路径或名称。
  - [`Screenshot`] 可将截图发送到 AI 对话，便于你快速向AI询问/总结图片内容
  - [`Clipboard`] 用 `cb fav` 筛选收藏。
  - [`Settings`] 将热键设置独立出去。优化插件设置页面，将插件说明、设置和关键词显示在同一页。
  - [`App`] 可复制应用名称。隐藏后更省内存。
  - [`Preview`] HTML 预览跟随启动器颜色。
  - [`Confetti`] 用 `wox://confetti` 播放彩纸。

- Fix
  - [`Shell`] 修复命令输出无法选中复制 [#4581](https://github.com/Wox-launcher/Wox/issues/4581)。
  - [`App`] 修复 `.exe` 忽略规则隐藏快捷方式 [#4580](https://github.com/Wox-launcher/Wox/issues/4580)。
  - [`Launcher`] 修复拖入文件被最近列表替换，多屏缩放时位置错误 [#4572](https://github.com/Wox-launcher/Wox/issues/4572)。
  - [`Query`] 修复 `wox://` 链接打开空白启动器。
  - [`Clipboard`] 修复收藏不出现在开始页。
  - [`Settings`] 修复错误提示错位、下拉标签截断和插件路径空白。
  - [`Hotkey`] 修复按住组合键、Caps Lock 查询热键和录制误触。
  - [`Selection`] 修复按住快捷键时读不到选中内容。
  - [`Screenshot`] 修复截图里的中日韩文字变成方框。
  - [`Cloud Sync`] 修复付款链接打开错误页面。
  - [`Preview`] 修复无 `.svg` 后缀的图标不显示。
  - [`Attention`] 修复未读数缺少图标。
  - [`Linux`] 修复首次引导主题列表一直加载。

- Store
  - Plugin
    - [Stremio Search](https://github.com/NubPlayz/Stremio.Search.Wox.Plugin) Fast local library search & catalog lookup for Stremio [@NubPlayz](https://github.com/NubPlayz)
    - [JSON 格式化](https://gist.github.com/qianlifeng/0a8440a902dad5308dd3465e634a4428) 从查询、选中内容或文件格式化、压缩并校验 JSON [@qianlifeng](https://github.com/qianlifeng)
    - [随机数据生成](https://gist.github.com/qianlifeng/8299ba9cd0478ef75a22537b9ffd5353) 生成随机数字、UUID、密码、邮箱、姓名、颜色等。可指定数量，例如 random number 10 [@qianlifeng](https://github.com/qianlifeng)
    - [YouTube](https://gist.github.com/qianlifeng/04a9609de66eaa582a473f5852450ede) 搜索 YouTube 视频并在浏览器中打开 [@qianlifeng](https://github.com/qianlifeng)
  - Theme
    - [织](https://github.com/qianlifeng/Wox.Theme.Knit) 蓝灰与奶油白交织的毛衣边框，让工作空间温暖而清爽。 [@qianlifeng](https://github.com/qianlifeng)
      ![](https://raw.githubusercontent.com/Wox-launcher/Wox/refs/heads/master/screenshots/theme_knit.png)


## v2.4.4 - 2026-09-16

此版本带来新的 Jade 系统主题，并在 macOS 26 上使用 Liquid Glass。设置窗口使用独立外观，主题不再影响设置窗口。

![](https://raw.githubusercontent.com/Wox-launcher/Wox/refs/heads/master/screenshots/theme_jade.png)

- Improve
  - [`Theme`] 增加 Jade 主题，在 macOS 26+ 上使用 Liquid Glass，主题预览和实际启动器一致。主题还可以自定义窗口圆角、工具栏颜色和磨砂面板。
  - [`Settings`] 设置和首次引导使用独立外观，启动器主题不再影响这些窗口，插件目录筛选改为一次只选一个下拉条件
  - [`Query`] 命令可以提示补全并用 Tab 接受，可用 Ctrl/Cmd+Z 撤销查询改动，文件搜索、剪贴板和反馈不再显示多余的命令提示
  - [`Clipboard`] 可用 `cb paste` 一条一条粘贴历史记录，可为图片收藏和改名，复制的链接会显示网站图标，并可打开文件所在文件夹 [参见视频](https://raw.githubusercontent.com/Wox-launcher/Wox/refs/heads/master/screenshots/sequential_paste.mp4)
  - [`Converter`] 能理解更多日常计算说法，可解码粘贴的 Base64 或把文本编码为 Base64，支持 `now` / `now in` 问时间，并更可靠地处理播放速度、四舍五入、计圈时间
  ![](https://raw.githubusercontent.com/Wox-launcher/Wox/refs/heads/master/screenshots/converter_now_in_JP.jpg)
  - [`AI`] 支持将 SiliconFlow 作为聊天提供商
  - [`AI Chat`] 可把文件和图片粘贴或拖进对话 [#4566](https://github.com/Wox-launcher/Wox/issues/4566)，模型和技能列表打开更快，弹出的聊天窗口可用 Escape 关闭，流式回复更顺畅
  - [`File Search`] 文件名需要包含你输入的每个词才会匹配 [#4560](https://github.com/Wox-launcher/Wox/issues/4560)，并更可靠地搜索 PDF 里的文字 [#4564](https://github.com/Wox-launcher/Wox/issues/4564)
  - [`App`] 能找到 Windows 商店和「应用」文件夹里的应用，并更快发现新安装的应用 [#4565](https://github.com/Wox-launcher/Wox/issues/4565)
  - [`Web Search`] 支持在隐私/无痕窗口中打开搜索
  - [`Plugin`] 打开 `.wox` 文件即可安装插件，能找到 mise 安装的 Node.js 和 Python 且不必重启 Wox [#4569](https://github.com/Wox-launcher/Wox/issues/4569)，从结果里拖出文件后启动器保持打开，Attention 未读数重新显示，并可从通知打开对应插件设置
  - [`Notes`] 在预览和 Markdown 之间切换时不再跑掉光标，粘贴图片和文本更可靠，并显示字数
  - [`Launcher`] 可用 Ctrl（macOS 上为 Option）加上下方向键在结果分组间跳转，列表滚动时仍能看到底部工具栏，收藏用星标、置顶用图钉，操作列表会先显示最匹配的项
  - [`Hotkey`] Windows 上可以把 Win+Space 录成 Wox 热键
  - [`Browser Bookmark`] 可用 `b` 搜索书签，在该命令下标题和网址匹配更宽松
  - [`Folder`] 可从文件夹结果打开上一级文件夹
  - [`Selection`] 更可靠地读取当前选中的文本和文件，包括 Wox 自己的窗口 [#4561](https://github.com/Wox-launcher/Wox/issues/4561) [#4558](https://github.com/Wox-launcher/Wox/issues/4558)
  - [`Font`] 字体选择器能列出已安装的 Windows 字体 [#4554](https://github.com/Wox-launcher/Wox/issues/4554)
  - [`Updater`] 更新预览显示中文发布说明，更新成功后播放彩纸

- Fix
  - [`File Search`] 修复新加入的文件夹搜不到
  - [`IME`] 修复在微信输入法等中文输入法下，Windows 英文输入无效
  - [`UI`] 修复透明窗口上光标不闪烁，以及模糊面板挡住结果列表
  - [`Clipboard`] 修复粘贴目标显示很长的窗口标题，而不是应用名
  - [`AI`] 修复无法选中 AI 回答
  - [`Media Player`] 修复在 Windows 上打开媒体播放器要等很久
  - [`Attention`] 修复一打字未读角标就消失
  - [`Screenshot`] 修复录制快捷键被拆成多个按键，而不是一个组合

- Store
  - Plugin
    - [锁定键盘](https://gist.github.com/qianlifeng/a46c95ef4bd0e5f782e873260ed72491) 锁定键盘，方便擦拭按键且不会误触快捷键 [@qianlifeng](https://github.com/qianlifeng)
    - [Droppy](https://gist.github.com/qianlifeng/b27ea5c3cc3f78d2f526c9b481ad9c24) 随时打开的文件盒子：拖进去暂存，再到别处拖出去。 [@qianlifeng](https://github.com/qianlifeng)
  - Theme
    - [Omarchy](https://github.com/basecamp/omarchy) Omarchy 默认 Walker 菜单风格：炭灰卡片、米色描边、整行灰色选中，以及柔和青绿的激活图标。 [@qianlifeng](https://github.com/qianlifeng)
    - Ocean Glass 蓝灰内容面板、原生材质边框和暖黄色强调色。 [@qianlifeng](https://github.com/qianlifeng)
    - [Wox Saffron](https://github.com/Wox-launcher/Wox) 暖象牙色浅色主题，青绿文字，查询框底部有一条藏红花色下划线。 [@qianlifeng](https://github.com/qianlifeng)

## v2.4.3 - 2026-09-09

此版本增加查询提示，让网页搜索等命令可以用 Tab 收集多个具名输入，而不再只有一个自由文本框。

![](https://raw.githubusercontent.com/Wox-launcher/Wox/refs/heads/master/screenshots/query_hint.jpg)


- Add
  - [`Query`] 为命令模板增加查询提示，用户可以用参数芯片、幽灵占位符和 Tab 补全填写多段命令。网页搜索模板可以收集多个具名输入，包括启动器获得焦点前已选中的文本和剪贴板文本。
  - [`Feedback`] 增加内置反馈插件，用于导出诊断信息、查看崩溃报告、在复现前清理日志，以及打开 GitHub issue 或功能请求。  
  ![](https://raw.githubusercontent.com/Wox-launcher/Wox/refs/heads/master/screenshots/feedback.jpg)

- Improve
  - [`AI`] 将提供商下拉框分为 API 和已安装 CLI，为本地 CLI 提供商品牌图标，并支持搜索列表
  - [`AI Chat`] 支持把对话弹出到独立窗口，启动器隐藏后仍保留未发送草稿；可附加选中文本、文件和图片且不混入指令；将 `{wox:...}` 占位符作为 token 编辑 [#4543](https://github.com/Wox-launcher/Wox/issues/4543)，并将输入框从一行扩展到最多五行自动换行
  - [`File Search`] 空查询时显示操作系统最近文件，使用 Windows Jump Lists、macOS Spotlight 最近使用日期和 Linux recently-used.xbel
  - [`Quick Jump`] 将文件资源管理器搜索重命名为 Quick Jump（`jump`），按操作系统保存路径，跳过已忽略应用，可在 Wox 自己的 Windows 选择器中导航，并注入 32 位窗口钩子，使 Foxmail、Office 等 32 位宿主可用 [#4511](https://github.com/Wox-launcher/Wox/issues/4511)
  - [`App`] 支持从搜索中隐藏，可用通配符或已选应用的忽略规则，并提供匹配预览 [#4537](https://github.com/Wox-launcher/Wox/issues/4537)，同时支持日语（ja_JP）
  - [`Clipboard`] 支持将剪贴板图片和 emoji 粘贴到当前窗口 [#4538](https://github.com/Wox-launcher/Wox/issues/4538)
  - [`Plugin`] 支持查询精炼和静态 HTML 预览、运行时注册触发关键词，以及在 WPM 中复制用于创建插件的 AI 提示
  - [`Launcher`] 支持从操作面板重置结果的使用排名，对系统操作分组，并校验查询需求表单的必填字段
  - [`Hotkey`] 改进 macOS 热键录制，在缺少辅助功能权限时提示授权，并在全局录制不可用时回退到本地录制 [#4548](https://github.com/Wox-launcher/Wox/issues/4548)
  - [`Preview`] 将大型文本、Office 和 PDF 预览推迟到先显示详情之后，避免快速选择时触发沉重读取
  - [`Browser`] 改进浏览器窗口识别，使标签页结果始终限定在当前浏览器 [#4542](https://github.com/Wox-launcher/Wox/issues/4542)
  - [`Converter`] 将单位、货币、日期和百分比查询扩展为类型化表达式，让嵌套换算、小费、工作日和时区句子可以在一条查询中组合，并提供格式化、原始和问答结果的复制操作
    ![](https://raw.githubusercontent.com/Wox-launcher/Wox/refs/heads/master/screenshots/converter_time.jpg)
  - [`Query`] 支持从操作面板将当前查询保存为快捷方式，并在设置中为查询热键、快捷方式和托盘查询增加查询测试按钮
  - [`Folder`] 支持在文件夹路径中使用 Windows 环境变量，例如 `%LOCALAPPDATA%`
  - [`Notes`] 支持拖动末尾手柄重新排序清单任务

- Fix
  - [`App`] 修复图标直接放在 XDG 数据图标目录中的 Linux 应用显示默认图标的问题
  - [`Quick Jump`] 修复 Windows「移动项目」文件夹选择器，并缩短卡住的窗口钩子等待，避免拖慢对话框导航 [#4511](https://github.com/Wox-launcher/Wox/issues/4511)
  - [`UI`] 修复 Windows 内存压缩时销毁已隐藏 WebView 渲染器的问题，并裁剪覆盖层下的原生文件预览以匹配圆角
  - [`Launcher`] 修复长查询文本的光标位置
  - [`AI Chat`] 修复应用目录扫描刷新查询时对话大约每 30 秒重置的问题 [#4551](https://github.com/Wox-launcher/Wox/issues/4551)，并在隐藏/显示后保持全屏聊天

- Store
  - Plugin
    - [Linkding](https://github.com/Myraxion/Wox.Plugin.Linkding) 在 Linkding 中搜索、保存和管理书签 [@Myraxion](https://github.com/Myraxion)
    - [GitHub](https://github.com/Wox-launcher/Wox.Plugin.Github) 管理 GitHub 的 issues 和通知 [@Wox-launcher](https://github.com/Wox-launcher)
    - [Notion](https://github.com/lmgarret/wox-notion-plugin) 在启动器中搜索 Notion 页面和数据库、跳转到最近页面，并快速记录笔记 [@lmgarret](https://github.com/lmgarret)

## v2.4.2 - 2026-09-03

此版本通过可选的 NTFS 服务加速 Windows 文件搜索，让大容量磁盘无需完整遍历也能保持索引最新。

![](https://raw.githubusercontent.com/Wox-launcher/Wox/refs/heads/master/screenshots/fast_file_index.jpg)

- Improve
  - [`File Search`] 支持在 Windows 上安装服务，通过 MFT 和 USN 为 NTFS 卷建立可选的快速索引；内容搜索目录可与文件名搜索根目录分开配置；全局查询中的文件结果会分组，并支持只显示内容匹配
  - [`Confetti`] 通过 Confetti 命令显示全屏彩纸动画，可尝试查询 `confetti`
    ![](https://raw.githubusercontent.com/Wox-launcher/Wox/refs/heads/master/screenshots/confetti.png)
  - [`AI Chat`] 支持在设置中用服务器表格配置 MCP 服务器，可导入完整 mcpServers JSON、使用 OAuth，以及按服务器查看工具 [#4529](https://github.com/Wox-launcher/Wox/issues/4529)
  - [`Wox Memory`] 增加内置内存诊断，可查看 Wox 进程组成，包括 Go 堆、原生和按进程分解，以及实时 Glance
  - [`Clipboard`] 支持按 OCR 文本搜索剪贴板图片 [#4525](https://github.com/Wox-launcher/Wox/issues/4525)，并改进 macOS 对远程文件 URL 的处理 [#4532](https://github.com/Wox-launcher/Wox/issues/4532)
  - [`Folder`] 支持对子名称模糊匹配，并在输入时补全父目录路径
  - [`Shell`] 在历史记录中为正在运行的命令显示运行指示
  - [`Launcher`] 改进操作面板搜索别名，使本地化操作仍可通过英文名称和额外词找到
  - [`Explorer`] 在输入搜索时优先匹配当前目录 [#4527](https://github.com/Wox-launcher/Wox/issues/4527)
  - [`Indicator`] 支持按描述和名称匹配插件
  - [`Settings`] 支持从插件设置帮助文本打开链接
  - [`Screenshot`] 将默认截图历史保留天数从 30 天降为 15 天
  - [`UI`] 支持在结果和预览中播放 GIF 动画，不再压成静态图
  - [`App`] 支持韩语（ko_KR），并在索引路径缺失时核对 Windows 应用目录
  - [`Plugin`] 展示插件初始化失败，增加商店插件健康检查，并允许用户在设置中刷新 Python 和 Node.js 运行时

- Fix
  - [`Notes`] 修复新笔记默认不被置顶的问题
  - [`Explorer`] 修复输入搜索对话框提示在焦点交接时过早关闭
  - [`Launcher`] 将启动器高度限制在显示器工作区内 [#4527](https://github.com/Wox-launcher/Wox/issues/4527)
  - [`Clipboard`] 修复 Wox 自己的剪贴板写入被记为新历史条目
  - [`Linux`] 通过超时剪贴板命令，修复 X11 剪贴板读取卡住
  - [`App`] 在 Wox 隐藏后释放 GPU 和数据库缓存，并改进诊断中的原生内存统计
  - [`UI`] 修复滚动视图中滚动条覆盖层可见性，以及结果列表缩短时的错误更新

- Store
  - Plugin
    - [need](https://github.com/zzedbot/wox-plugin-need) 存储并快速检索本地键值笔记 [@zzedbot](https://github.com/zzedbot)
    - [Nextcloud 密码](https://github.com/zzedbot/wox-plugin-nextcloud-password) 搜索、查看、复制和修改 Nextcloud Passwords 中保存的密码 [@zzedbot](https://github.com/zzedbot)
    - [Timestamp](https://gist.github.com/qianlifeng/31363d95905325e9969d93d999e94b07) 在 Unix 时间戳和日期时间字符串之间转换 [@qianlifeng](https://github.com/qianlifeng)
    - [Scoop](https://gist.github.com/qianlifeng/75ee2660ab0bd347623a752b0f2d4cd9) 用 Scoop 搜索和管理 Windows 应用 [@qianlifeng](https://github.com/qianlifeng)
    - [视频下载](https://gist.github.com/qianlifeng/c6b0e26b0db6efa9e9e9cd6a9252e08b) 用 yt-dlp 从 1000+ 网站下载视频和音频 [@qianlifeng](https://github.com/qianlifeng)
    - [Hacker News](https://gist.github.com/qianlifeng/5505503cf2ab741e2073e8bc120fba77) 浏览 Hacker News 首页、话题和讨论 [@qianlifeng](https://github.com/qianlifeng)
    - [Speedtest](https://gist.github.com/qianlifeng/dd2735f0aedb12b99c0aa0e226771a8f) 通过 HTTP 下载、上传和延迟测试网速 [@qianlifeng](https://github.com/qianlifeng)
    - [声音切换](https://gist.github.com/qianlifeng/bb270f4d9d36053d6750244445e5bfc9) 快速切换音频输入和输出设备 [@qianlifeng](https://github.com/qianlifeng)
    - [GIF 搜索](https://gist.github.com/qianlifeng/ab5524eecdf36a9484265cd94b22f359) 从 GIPHY 和 The Finer Gifs Club 搜索 GIF 动图 [@qianlifeng](https://github.com/qianlifeng)

## v2.4.1 - 2026-08-28

此版本增加内置浮动笔记，可在独立窗口中记录文本、表格和图片，从启动器搜索并置顶，还能把剪贴板、截图等插件中的选中内容保存为笔记。

![](https://raw.githubusercontent.com/Wox-launcher/Wox/refs/heads/master/screenshots/note.png)


- Add
  - [`Notes`] 增加内置浮动笔记，无需离开当前工作流即可快速记录：可从启动器创建和搜索笔记，在独立窗口中编辑富文本、表格和图片附件，置顶笔记（包括跨 macOS Spaces），恢复最近笔记，导出 Markdown、文本或 HTML，通过云同步同步笔记文本并将图片保留在本机，以及从剪贴板、资源管理器、文件搜索、截图、选中内容和 Shell 把文本、文件或图片保存到笔记。

- Improve
  - [`Launcher`] 支持用 Alt（Windows/Linux）或 Command（macOS）加 1–9 运行当前可见结果，在较长的插件消息旁保持工具栏快捷键可见，并在结果尾部显示提示 #4513
  - [`App`] 支持从启动器结果卸载 Windows 应用，包括 UWP 包
  - [`Glance`] 默认启用 Glance，使当前时间等信息显示在查询框旁
  - [`Onboarding`] 将首次设置移到独立窗口，启动器隐藏后仍可用；用户可在开始使用前设置查询热键、入门插件和主题，并更可靠地完成 macOS 权限流程
  - [`File Search`] 支持在忽略规则中使用绝对文件夹路径，并在设置中显示索引大小、条目数和上次索引耗时 #4518
  - [`Screenshot`] 改进编辑器：可输入像素宽高（点击尺寸芯片或按 S）、锁定比例和宽高对调；颜色检查器更易读，在 macOS 上可复制所选颜色；JPEG 导出保留原始像素
  - [`Shell`] 支持默认和按命令的工作目录（主目录、上次使用或自定义），并提供目录选择器
  - [`Linux`] 通过 `ext-background-effect-v1` 支持合成器背景模糊，提供 Hyprland 专用深色/浅色主题变体，可在启动器上方显示 overlay HUD，并支持 layer-shell 窗口拖动
    ![](https://raw.githubusercontent.com/Wox-launcher/Wox/refs/heads/master/screenshots/linux_ext-background-effect-v1.png)
  - [`Theme`] 统一 Windows acrylic、macOS vibrancy 和 Linux 模糊的窗口材质，并让 overlay 控件在原生背景上保持可读
  - [`Preview`] 改进预览标签滚动、图片缩放平移，以及更新预览 Markdown 中 issue 引用的自动链接
  - [`Hotkey`] 在设置和引导中展示主热键注册失败
  - [`Updater`] 清理过期的 Windows 更新备份文件
  - [`Plugin`] 为卡住的插件下载设置超时

- Fix
  - [`Timer`] 修复删除计时器后仍残留过期 overlay
  - [`Preview`] 修复延迟的图片、WebView 和文件预览显示占位文本而不是加载指示
  - [`Settings`] 修复新安装时「切换输入法」默认开启
  - [`Linux`] 修复隐藏启动器时的 GTK 崩溃

## v2.4.0 - 2026-08-23

此正式版用嵌入式原生 UI 替换 Flutter UI，日常内存大约减半，并增加离线听写、文件内容搜索、倒计时和隐私模式，同时汇总 v2.4.0 beta 中的稳定性和跨平台改进。

![](https://raw.githubusercontent.com/Wox-launcher/Wox/refs/heads/master/screenshots/timer.png)

- Add
  - [`UI`] 用嵌入式原生 UI 替换 Flutter UI，在进程内管理窗口、焦点、控件和 GPU 渲染，去掉独立 Flutter 进程，日常内存大约减半到约 150 MB，并在 Windows、macOS 和 Linux 上保持启动器与设置流程一致。
  - [`Dictation`] 增加本地语音转文字听写，支持可下载离线模型、可配置麦克风和模型加载、单击/双击/长按热键、实时状态 overlay、音频闪避、可搜索历史（保留原始和 AI 润色转写，可回放音频），以及用 AI 润色、输入到当前窗口、显示 overlay 或打开 AI Chat 的自定义操作。
  - [`File Search`] 增加可选的文件内容索引和搜索，可按文件内文字查找支持的文本、PDF 和 Office 文件；可选择索引扩展名、跟踪索引进度、使用带引号短语，并受益于更快的并行索引和更可靠的索引核对；预览跟随主题，并有明确的大文件限制。
  - [`Timer`] 增加内置倒计时，支持暂停/继续、可选备注、无障碍桌面 overlay，以及重启后持久化。可从启动器输入 `timer 5m` 或 `timer 1h meeting` 开始计时。 #4495
  - [`Privacy`] 增加供共用电脑临时使用的隐私模式：启用后，Wox 退出时清除本地数据，同时保留语言和热键等非敏感设置。

- Improve
  - [`AI Chat`] 改进 AI Chat：可复用本地和远程技能、内置工具、行内模型和技能选择、可配置工具使用、可取消的流式输出、摘要对话历史，以及回退搜索操作。
  - [`OCR`] 在系统 OCR 之外支持可下载的离线 PaddleOCR 模型，截图和剪贴板可分别选择模型。
  - [`Screenshot`] 改进捕获、标注和录制：包含光标、编号标记、带阴影的置顶 overlay、按显示器缩放的编辑器控件、更清晰的滚动截图边框，以及更一致的跨平台录制控件。
  - [`Preview`] 改进原生文件和 WebView 预览：可拖动的标题栏控件、用户代理预设、URL 校验、圆角、鼠标按键导航、Markdown、可滚动元数据，以及更清晰的窗口控件。
  - [`Launcher`] 改进查询编辑：多行输入、剪贴板操作、上下文菜单、次要点击操作、输入时稳定的结果布局，以及慢查询的加载指示。
  - [`Query`] 增加限定查询，可将结果固定到指定插件并显示范围图标；自动把计算器、转换器等仅展示结果记入查询历史。
  - [`Hotkey`] 改进热键录制和注册：左右侧修饰键、多键长按、F 键，更可靠的单击/双击/长按和 Caps Lock 组合，更清晰的注册回退提示，以及更多录制器提示位置 #4496
  - [`Media Player`] 改进正在播放结果：封面、专用预览、实时进度、播放控件、打开完整媒体播放器视图的操作，以及 Linux MPRIS 支持。
  - [`Explorer`] 改进输入搜索：可索引当前文件夹以外的结果，更快地在 Windows 打开/保存对话框中导航和选择，macOS 上的 Cmd+G 提示，以及资源管理器/Finder 与打开/保存对话框之间的快速切换 #4511
  - [`Overlay`] 改进可移动 overlay：可拖动标题栏、跟随宿主窗口，以及更清晰的关闭按钮和焦点行为。
  - [`Onboarding`] 扩展首次引导：主热键、选中热键、平台托盘设置、交互演示，以及引导式 macOS 权限流程。
  - [`Window Manager`] 改进工作区恢复：分辨率变化后更可靠的显示器匹配，以及更快放置新启动的应用。
  - [`Cloud Sync`] 改进登录后的设置指引，并使每项同步进度更清晰。
  - [`Converter`] 改进时间和时长结果：本地化星期和单位、24 小时格式、更可靠的日期和时区计算，以及获取加密货币价格前确认 #4480
  - [`AI`] 支持 Ollama Cloud 及其默认端点，并改进与 OpenAI 兼容中继的兼容性 #4473
  - [`Indicator`] 允许插件结果直接打开对应插件设置。
  - [`Theme`] 改进 AI 生成主题的 JSON 提取和预览指引。
  - [`Settings`] 改进设置控件尺寸、悬停反馈、禁用表格状态、对话框操作，以及各设置页的表单布局一致性 #4503
  - [`Clipboard`] 允许用户从剪贴板历史中排除应用，并改进 Linux Wayland 和 X11 下的文本和图片剪贴板处理。
  - [`Shell`] 支持在 Windows 上以管理员身份通过 UAC 提升运行 Shell 命令。
  - [`App`] 支持从启动器结果以管理员身份运行 Windows 应用 #4498
  - [`Diagnostic`] 为错误报告捕获崩溃事件，Windows 崩溃产物更可靠。
  - [`Plugin`] 用看门狗恢复不健康的插件宿主进程，提高宿主可靠性。
  - [`Linux`] 改进 Hyprland 和 GTK 渲染、指针和滚动捕获、逐像素透明和指针穿透、窗口内提示、设置控件对齐，以及 `.deb` 和 `.rpm` 包分发。
  - [`Windows`] 改进 CJK 文本渲染、任务管理器应用分组、背景和深色外观同步，以及 DPI 切换稳定性。
  - [`macOS`] 改进隐藏窗口的内存释放，并使管理窗口在 Spaces 间保持可用。

- Fix
  - [`Calculator`] 通过在表达式中保留精确运算，修复浮点显示伪影 #4497
  - [`Input`] 修复打开启动器时 IME 模式被重置 #4493
  - [`Updater`] 修复下载的可执行文件与 Wox 安装不在同一驱动器时的 Windows 更新 #4471
  - [`Launcher`] 修复切换启动模式时预览面板尺寸和查询状态 #4474
  - [`Settings`] 修复 macOS 关闭设置窗口后内存累积、插件列表导航滚到错误位置，以及 Hyprland 上的设置渲染。
  - [`Linux`] 通过在 GTK 之前初始化 Xlib 线程支持修复启动崩溃，并修复 Hyprland 热键和剪贴板、X11 窗口可见性 #4505，以及无障碍更新期间的查询光标移动。
  - [`Windows`] 修复显示设备移除后的 GPU 渲染器恢复，并在 Wox 长时间隐藏后释放渲染器资源 #4502
  - [`Explorer`] 修复 Windows 上输入搜索的功能键处理和文件对话框窗口检测 #4504
  - [`Bookmark`] 修复 Chromium 书签加载 #4501
  - [`Cloud Sync`] 修复更新检查阻塞恢复流程。
  - [`Plugin`] 修复已禁用系统插件仍出现在结果中、没有显式图标的工具栏消息、插件宿主恢复，以及回收站删除可靠性。
  - [`Overlay`] 修复文本 overlay 尺寸。
  - [`Emoji`] 修复默认开启思考的模型下的 AI emoji 匹配。
  - [`URL`] 修复缺少 favicon 的 URL 历史条目。

## v2.4.0-beta.3 - 2026-08-16

此 beta 稳定了 beta.2 引入的原生 UI，修复 Flutter UI 替换后出现的设置渲染、控件交互、overlay、预览和显示器恢复问题。

- Improve
  - [`Settings`] 改进设置控件尺寸、悬停反馈、禁用表格状态、对话框操作，以及各设置页的表单布局一致性。 #4503
  - [`Preview`] 改进 AI Chat 预览，增加可拖动标题栏控件和更清晰的窗口控件。
  - [`Launcher`] 改进查询编辑，使查询文本变化时插件结果布局保持稳定。
  - [`Overlay`] 改进可移动 overlay：可拖动标题栏并跟随宿主窗口，移动窗口时 overlay 仍对齐。
  - [`Screenshot`] 改进截图编辑器 UI 缩放、滚动截图边框和屏幕录制控件。
  - [`Hotkey`] 改进主热键注册，在快捷键无法注册时给出更清晰的回退提示。
  - [`Onboarding`] 扩展首次引导，增加主热键、选中热键和平台托盘设置步骤。
  - [`Query`] 改进启动器查询路由，支持将结果固定到指定插件，并在查询界面显示范围图标。
  - [`Shell`] 支持在 Windows 上以管理员身份通过 UAC 提升运行 Shell 命令。
  - [`Linux`] 增加 `.deb` 和 `.rpm` 包构建，并更新安装文档。

- Fix
  - [`Settings`] 修复 Hyprland 上的设置页渲染。
  - [`Windows`] 修复显示设备移除后的 GPU 渲染器恢复 #4502
  - [`Linux`] 修复 Hyprland 热键注册和剪贴板处理。
  - [`Explorer`] 修复 Windows 上输入搜索的功能键处理和文件对话框窗口检测 #4504
  - [`Bookmark`] 修复 Chromium 书签加载 #4501
  - [`Plugin`] 修复插件宿主恢复和回收站删除可靠性。

## v2.4.0-beta.2 - 2026-08-11

此 beta 用嵌入式原生 UI 替换 Flutter UI，使启动器和设置在同一进程中运行，日常内存大约减半到约 150 MB，并增加倒计时和供临时会话使用的隐私模式。  

![](https://raw.githubusercontent.com/Wox-launcher/Wox/refs/heads/master/screenshots/timer.png)

- Add
  - [`UI`] 用嵌入式原生 UI 替换 Flutter UI，在进程内管理窗口、焦点、控件和 GPU 渲染，去掉独立 Flutter 进程，日常内存大约减半到约 150 MB，并在 Windows、macOS 和 Linux 上保持启动器与设置流程一致。
  - [`Timer`] 增加内置倒计时，支持暂停/继续、可选备注、桌面 overlay，以及重启后持久化。可从启动器输入 `timer 5m` 或 `timer 1h meeting` 开始计时。 #4495
  - [`Privacy`] 增加供共用电脑临时使用的隐私模式：启用后，Wox 退出时清除本地数据，同时保留语言和热键等非敏感设置。

- Improve
  - [`OCR`] 在系统 OCR 之外支持可下载的离线 PaddleOCR 模型，截图和剪贴板可分别选择模型。
  - [`Screenshot`] 改进跨平台捕获和标注：包含光标、编号标记和带阴影的置顶 overlay。
  - [`Preview`] 改进原生文件预览和带标题栏控件的 WebView 预览，增加用户代理预设、URL 校验、圆角和鼠标按键导航，以及 Markdown 和可滚动元数据。
  - [`Dictation`] 改进历史预览的音频回放控件。
  - [`Launcher`] 改进查询编辑：多行输入、剪贴板操作、上下文菜单、次要点击操作，以及慢查询的加载指示。
  - [`Query`] 自动把计算器、转换器等仅展示结果记入查询历史。
  - [`Hotkey`] 注册热键时支持 F 键，并增加中左/中右录制器提示位置 #4496
  - [`App`] 支持从启动器结果以管理员身份运行 Windows 应用 #4498
  - [`Converter`] 获取加密货币价格前先确认网络请求 #4480
  - [`Diagnostic`] 为错误报告捕获崩溃事件，Windows 崩溃产物更可靠。
  - [`Plugin`] 用看门狗恢复不健康的插件宿主进程，提高宿主可靠性。
  - [`Linux`] 改进 Hyprland layer-shell 启动器渲染、指针和滚动捕获、窗口内提示，以及云同步/设置控件对齐。
  - [`Windows`] 改进 CJK 文本渲染、任务管理器应用分组、背景和深色外观同步，以及 DPI 切换稳定性。
  - [`macOS`] 改进隐藏窗口的内存释放，并使管理窗口在 Spaces 间保持可用。

- Fix
  - [`Calculator`] 通过在表达式中保留精确运算，修复浮点显示伪影 #4497
  - [`Input`] 修复打开启动器时 IME 模式被重置 #4493
  - [`Linux`] 通过在 GTK 之前初始化 Xlib 线程支持修复启动崩溃 #4481
  - [`Launcher`] 修复切换启动模式时预览面板尺寸和查询状态 #4474
  - [`Settings`] 修复 macOS 关闭设置窗口后内存累积
  - [`Cloud Sync`] 修复更新检查阻塞恢复流程
  - [`Plugin`] 修复已禁用系统插件仍出现在结果中

## v2.4.0-beta.1 - 2026-07-14

此 beta 引入本地离线听写，便于快速语音转文字，同时增加文件内容搜索，并增强 AI Chat。
![](https://raw.githubusercontent.com/Wox-launcher/Wox/refs/heads/master/screenshots/dictation_setting.png)


- Add
  - [`Dictation`] 增加本地语音转文字听写，支持可下载离线模型、可配置麦克风和模型加载、单击/双击/长按热键、实时状态 overlay、音频闪避、可搜索历史（保留原始和 AI 润色转写），以及用 AI 润色、输入到当前窗口、显示 overlay 或打开 AI Chat 的自定义操作。  

    ![](https://raw.githubusercontent.com/Wox-launcher/Wox/refs/heads/master/screenshots/dictation.png)
  - [`File Search`] 增加可选的文件内容索引和搜索，可按文件内文字查找支持的文本、PDF 和 Office 文件；可选择索引扩展名、跟踪索引进度、使用带引号短语，并受益于更快的并行索引和更可靠的索引核对；预览跟随主题，并有明确的大文件限制。  

    ![](https://raw.githubusercontent.com/Wox-launcher/Wox/refs/heads/master/screenshots/file_content_search.png)

- Improve
  - [`AI Chat`] 改进 AI Chat：可复用本地和远程技能、内置工具、行内模型和技能选择、可配置工具使用、可取消的流式输出、摘要对话历史，以及回退搜索操作。
    ![](https://raw.githubusercontent.com/Wox-launcher/Wox/refs/heads/master/screenshots/ai_chat.mp4)
  - [`Hotkey`] 改进热键录制和注册：左右侧修饰键、多键长按，以及更可靠的单击/双击/长按和 Caps Lock 组合。
  - [`Media Player`] 改进正在播放结果：封面、专用预览、实时进度、播放控件，以及打开完整媒体播放器视图的操作，并通过 MPRIS 扩展 Linux 支持。
  - [`Explorer`] 改进输入搜索：可索引当前文件夹以外的结果，更快地在 Windows 打开/保存对话框中导航和选择，以及 macOS 上的 Cmd+G 搜索提示。
  - [`Window Manager`] 改进工作区恢复：分辨率变化后更可靠的显示器匹配，以及更快放置新启动的应用。
  - [`Cloud Sync`] 改进登录后的设置指引，并使每项同步进度更清晰。
  - [`Converter`] 改进时间和时长结果：本地化星期和单位、24 小时格式，以及更可靠的日期和时区计算。
  - [`AI`] 支持 Ollama Cloud 及其默认端点，并改进与 OpenAI 兼容中继的兼容性 #4473
  - [`Indicator`] 允许插件结果直接打开对应插件设置。
  - [`Theme`] 改进 AI 生成主题的 JSON 提取和预览指引。

- Fix
  - [`Updater`] 修复下载的可执行文件与 Wox 安装不在同一驱动器时的 Windows 更新 #4471
  - [`Plugin`] 修复没有显式图标的工具栏消息，回退到插件图标。
  - [`Overlay`] 修复文本 overlay 尺寸，并改进关闭按钮和焦点行为。
  - [`Settings`] 修复直接导航到插件时插件列表滚到错误位置。
  - [`Emoji`] 修复默认开启思考的模型下的 AI emoji 匹配。

## v2.3.0 - 2026-07-04

此正式版为 Wox 引入云同步，并增加工作区布局，同时汇总 v2.3.0 beta 中的 Linux、预览、文件搜索、热键、设置和稳定性改进。

![](https://raw.githubusercontent.com/Wox-launcher/Wox/refs/heads/master/screenshots/cloud_sync.png)

![](https://raw.githubusercontent.com/Wox-launcher/Wox/refs/heads/master/screenshots/windows_workspace.png)

- Add
  - [`Cloud Sync`] 为设置、已安装插件和主题增加加密云同步，包括恢复码设置、本地快照、同步历史、账户套餐和设备管理、设备加入与撤销、法律协议检查、自动同步、部分成功历史，以及更清晰的服务器错误反馈。
  - [`Window Manager`] 增加工作区布局，可跨显示器保存应用，通过启动器命令或查询热键恢复，启动缺失应用，把窗口放到已保存布局，并以去重标签页方式打开浏览器 URL。

- Improve
  - [`Linux`] 改进 Wayland 和 Hyprland 支持：wlroots layer-shell 检测、Hyprland 热键、KDE 图片剪贴板、桌面启动环境修复、可拖动窗口状态、截图显示器捕获、Caps Lock 组合热键的 uinput 诊断检查、本地化 Wayland 热键帮助，以及关闭窗口动画的 FAQ 指引 #4458
  - [`Hotkey`] 扩展 Linux 热键：双击 Ctrl、Caps Lock 组合键、Backspace 注入、更好的输入权限检查和更清晰的诊断。同时在各平台支持反引号和波浪号热键。
  - [`Preview`] 改进文件预览：按需加载、macOS Quick Look、PDF 和大文件处理，以及控制文件搜索是否显示预览的设置 #4463
  - [`File Search`] 改进索引性能、全新全量索引批量同步、直接条目插入和用户主目录路径规范化，使搜索更快更可靠。
  - [`Shell`] 改进选中文件夹工作流：可在选中位置运行 Shell 命令，并规范化用户主目录路径。
  - [`Window`] 改进 Windows 显示器检测、按 DPI 缩放的窗口定位、启动器焦点诊断，以及设置/引导过渡 #4436
  - [`App`] 改进 Windows 应用搜索的 UWP 元数据获取和图标处理。
  - [`MRU`] 改进查询排名：按命令和上下文计分，使重复操作和已保存布局更可预期地出现。
  - [`Settings`] 改进响应式设置布局、标签处理、运行时语言更新、平台相关设置同步行为，以及云同步配置说明，使调整大小、切换语言或同步后设置页仍清晰可读。
  - [`Doctor`] 改进诊断检查的严重级别处理，使更新和环境检查能区分警告和阻塞问题 #4459
  - [`Theme`] 改进 macOS 壁纸获取和缓存，便于壁纸感知的主题预览。

- Fix
  - [`Linux`] 通过动态加载而不是启动时要求库，修复没有 `gtk-layer-shell` 的系统无法启动。
  - [`Clipboard`] 修复 KDE Wayland 桌面会话的图片粘贴，并改进 Windows 剪贴板历史键兼容性 #4467
  - [`Hotkey`] 修复重复按下修饰键触发误报热键事件 #4465
  - [`Calculator`] 修复表达式排名，使计算器结果优先匹配预期表达式 #4469
  - [`Launcher`] 修复启动器生命周期过渡期间的焦点和操作处理。

## v2.3.0-beta.2 - 2026.07-01

此 beta 改进 Linux 和 Wayland 可靠性，并扩展文件预览、文件搜索控件和选中文件夹的 Shell 工作流。

- Improve
  - [`Linux`] 改进 Wayland 和 Hyprland 支持：wlroots layer-shell 检测、Hyprland 热键、KDE 图片剪贴板、桌面启动环境修复、可拖动窗口状态、截图显示器捕获，以及关闭窗口动画的 FAQ 指引 #4458
  - [`Hotkey`] 扩展 Linux 热键：双击 Ctrl、Caps Lock 组合键、Backspace 注入、更好的输入权限检查和更清晰的诊断。同时在各平台支持反引号和波浪号热键。
  - [`Preview`] 改进文件预览：按需加载、macOS Quick Look、PDF 和大文件处理，以及控制文件搜索是否显示预览的设置 #4463
  - [`File Search`] 改进索引性能、全新全量索引批量同步、直接条目插入和用户主目录路径规范化，使搜索更快更可靠。
  - [`Window`] 改进 Windows 显示器检测、按 DPI 缩放的窗口定位，以及启动器焦点诊断 #4436
  - [`Cloud Sync`] 改进账户令牌恢复和过期会话反馈，使同步操作更清楚地处理刷新失败。
  - [`Settings`] 改进响应式设置布局、标签处理和运行时语言更新，使调整大小或切换语言后设置页仍可读。
  - [`Doctor`] 改进诊断检查的严重级别处理，使更新和环境检查能区分警告和阻塞问题 #4459
  - [`Theme`] 改进 macOS 壁纸获取和缓存，便于壁纸感知的主题预览。

- Fix
  - [`Clipboard`] 修复 KDE Wayland 桌面会话的图片粘贴。

## v2.3.0-beta.1 - 2026-06-20

此 beta 引入云同步，为设置、已安装插件和主题提供跨设备加密备份与恢复。  

![](https://raw.githubusercontent.com/Wox-launcher/Wox/refs/heads/master/screenshots/cloud_sync.png)

- Add
  - [`Cloud Sync`] 为设置、已安装插件和主题增加加密云同步，包括恢复码设置、本地快照、同步历史、账户套餐和设备管理、设备加入与撤销，以及按套餐的自动同步。
    

## v2.2.0 - 2026-06-18

此正式版汇总 v2.1.2 beta 的工作，并额外改进主题编辑器、Linux Wayland、Caps Lock 热键、更新和稳定性。

![](https://raw.githubusercontent.com/Wox-launcher/Wox/refs/heads/master/screenshots/theme-editor.png)

- Add
  - [`Theme Editor`] 增加主题编辑器，带实时启动器预览、颜色控件、另存为和覆盖流程、平台变体，以及壁纸感知预览，便于自定义 Wox 主题 #4421 #4415
  - [`Window Manager Plugin`] 增加窗口管理插件，可通过启动器命令移动、调整、最小化、最大化、还原活动窗口，并在显示器之间发送。
  - [`Selection`] 在 Windows 上增加空格 Quick Look，可在文件资源管理器或打开/保存对话框中按空格预览选中文件。
  - [`Result Drag`] 为启动器结果增加原生文件拖出，使剪贴板和插件中的文件结果可直接拖到文件夹或其他应用。
  - [`Update`] 增加发布通道和通道切换，用户可停留在正式版或选择 beta 预发布。
  - [`Hotkey`] 增加 Caps Lock 组合热键和热键总览预览，可分配基于 Caps Lock 的快捷键并查看已注册的 Wox 快捷键。受平台限制，此功能在 Linux 上不可用。
  - [`Folder`] 增加收藏文件夹，支持添加、编辑、删除，以及直接全局搜索。
  - [`System`] 增加任务视图和平台相关音量控制命令。

- Improve
  - [`Linux`] 改进原生 Wayland 支持：基于 portal 的全局热键、portal 剪贴板、GTK 后端选择、窗口定位和调整、桌面项启动指引，以及 Wayland 相关设置可用性 #4451
  - [`Preview`] 扩展文件预览，覆盖代码、可执行文件、图片、Markdown、PDF、快捷方式、视频、zip、Office、音频、字体、日历/联系人、分隔数据、RDP、文件夹和媒体文件，带标签式预览元数据和更宽的默认预览面板。
  - [`Media Player`] 改进 Windows 媒体会话集成，可在 Wox 中查看当前曲目、封面，并用播放、暂停、下一首、上一首控制播放。
  - [`Explorer`] 改进打开/保存对话框工作流：输入搜索提示、更快的对话框路径检测、快速跳转文件夹，以及在当前对话框中高亮选中项。
  - [`Query Hotkey`] 改进查询热键设置：专用对话框、名称、提示、预设文档、变量编辑，以及更清晰的热键可用性检查。
  - [`Hotkey`] 改进各平台热键录制、显示和 Caps Lock 处理，包括更好的快捷键芯片布局和过期修饰键清理。
  - [`Search`] 改进短文本和拼音输入的模糊匹配，对齐更好，并能处理不完整音节。
  - [`Clipboard`] 改进文件剪贴板记录：支持多个文件路径、可拖动文件载荷，以及感知收藏的查询行为。
  - [`Shell`] 改进 Shell 命令：后台执行、更丰富的命令历史元数据、耗时通知，以及更安全的 Windows 打开行为。
  - [`Update`] 改进手动检查更新和更新预览，使发布通道操作在检查后刷新。
  - [`Settings`] 改进打开设置时的设置搜索焦点。
  - [`WebView`] 改进嵌入预览导航：自定义鼠标按键处理，以及更可靠的 URL 和 HTML 会话处理。
  - [`Logging`] 改进日志文件命名、滚动、保留和错误报告指引，便于查找并上传 `wox.log` #4438 #4446

- Fix
  - [`UI`] 修复 Windows GPU 恢复处理，使 Wox 能重启 UI，而不是在 GPU 恢复后留下空白窗口 #4437
  - [`Linux`] 修复 Linux 托盘图标菜单无响应。
  - [`Shell`] 修复 Windows 打开和在资源管理器中显示，改为使用原生 Shell API，避免阻塞启动，并防止构造的文件路径被当成命令。
  - [`Hotkey`] 修复方向键热键识别，以及热键录制期间过期的 Windows 修饰键状态。
  - [`Screenshot`] 用本地化通知修复权限被拒绝时的捕获反馈 #4433
  - [`Launcher`] 修复视图过渡和 Windows 失活时的调整大小与焦点边界情况。

## v2.1.2-beta.2 - 2026-06-10

- Improve
  - [`Media Player`] 改进 Windows 媒体会话集成，可在 Wox 中查看当前曲目、封面，并用播放、暂停、下一首、上一首控制播放。
  - [`Explorer`] 改进打开/保存对话框工作流：输入搜索提示、更快的对话框路径检测、快速跳转文件夹，以及在当前对话框中高亮选中项。
  - [`Preview`] 在 AI Command、剪贴板、选中内容、Shell、更新、媒体播放器和 Node.js 插件 SDK 预览中使用标签式药丸展示元数据。
  - [`PDF`] 通过共享 WebView 预览路径渲染 PDF 文件预览。
  - [`System`] 为系统命令增加复制版本操作，便于快速分享当前 Wox 版本。
  - [`Update`] 改进手动检查更新，使可见的更新预览和发布通道操作在检查后刷新。
  - [`Logging`] 改进日志文件命名和错误报告指引，便于查找并上传 `wox.log` #4446

- Fix
  - [`Shell`] 修复 Windows 打开操作，直接使用 ShellExecute，避免启动文件、URL 或文件夹时阻塞。
  - [`Hotkey`] 修复热键录制，避免过期的 Windows 修饰键状态泄漏到下一次录制。

## v2.1.2-beta.1 - 2026-06-05

- Add
  - [`Theme`] 增加主题编辑器，带实时启动器预览、颜色控件、另存为和覆盖流程，以及壁纸感知预览，便于自定义 Wox 主题 #4421
  - [`Window Manager`] 增加窗口管理插件，可通过启动器命令移动、调整、最小化、最大化、还原活动窗口，并在显示器之间发送。
  - [`Selection`] 在 Windows 上增加空格 Quick Look，可在文件资源管理器或打开/保存对话框中按空格预览选中文件。
  - [`Attention`] 增加持久 Attention 项，插件可用未读徽章和收件箱展示后续任务，直到用户打开或标记已读。
  - [`Result Drag`] 为启动器结果增加原生文件拖出，使剪贴板和插件中的文件结果可直接拖到文件夹或其他应用。
  - [`Update`] 增加更新通道，用户可停留在正式版或选择 beta 预发布。

- Improve
  - [`Preview`] 扩展文件预览，覆盖代码、可执行文件、图片、Markdown、PDF、快捷方式、视频、zip、Office、音频、字体、日历/联系人、分隔数据和 RDP 文件，并加宽默认预览面板。
  - [`Query Hotkey`] 改进查询热键设置：专用对话框、名称、提示、预设文档，以及更清晰的变量编辑。
  - [`Converter`] 改进存储和时间换算：十进制和二进制字节别名、单位符号尾注，以及更广的时区别名。
  - [`Search`] 用最优对齐计分改进短文本模糊匹配。
  - [`Query Box`] 改进不同界面尺寸下的文本输入和布局一致性 #4423
  - [`Clipboard`] 改进文件剪贴板记录：支持多个文件路径和可拖动文件载荷。
  - [`Image`] 改进 emoji 和 URL 图片加载，支持缓存和下载。
  - [`Update`] 改进各语言下「有更新」通知的措辞。

- Fix
  - [`Screenshot`] 用本地化通知修复权限被拒绝时的捕获反馈 #4433
  - [`Hotkey`] 修复平台报告备用键名时的方向键热键识别。
  - [`Security`] 修复 Windows 在资源管理器中显示文件的行为，改为使用 Windows Shell API，而不是插值的 PowerShell 命令文本，避免打开所在文件夹时把构造的文件路径当成命令。

## v2.1.1 - 2026-05-24

- Add
  - [`Settings`] 增加设置搜索，用户可按本地化文本查找内置和插件设置，无需逐页浏览。
    ![](https://raw.githubusercontent.com/Wox-launcher/Wox/refs/heads/master/screenshots/setting_search.png)
  - [`AI Command`] 增加 AI 命令模板对话框和默认操作选择器，并内置翻译和摘要命令模板，便于更快设置。
    ![](https://raw.githubusercontent.com/Wox-launcher/Wox/refs/heads/master/screenshots/ai_command_templates.png)
  - [`Bug Report`] 增加内置诊断收集和工具栏指示，便于用相关运行时上下文准备错误报告 #4416

- Improve
  - [`AI`] 改进 AI 模型选择器加载，缓存提供商资源，使设置表单能更可靠地复用模型数据。
  - [`Screenshot`] 改进 Windows 捕获：原生选区 overlay、感知悬停的区域选择、延迟图片加载、按方向拼接滚动截图，以及更可靠的图片缓存清理。
  - [`WebView`] 改进嵌入预览会话：焦点支持、挂起和恢复处理，以及隐藏 Wox 的工具栏操作。
  - [`Overlay`] 改进 overlay 行为：保留位置、最大高度和跟随滚动选项，适用于 AI 命令结果窗口等工作流。
  - [`Runtime`] 改进 Windows 启动诊断，检测缺失的 Microsoft Visual C++ Redistributable，并显示本地化恢复指引。
  - [`Runtime`] 改进 Node.js 和 Python 可执行文件校验，在运行时设置和宿主发现中强制最低支持版本，并为不支持的运行时提供更清晰的升级指引 #4414
  - [`Hotkey`] 改进热键显示：平台相关修饰键标签，以及在网格、工具栏操作、精炼控件和录制器中更一致的渲染 #4413
  - [`Query Hotkey`] 改进查询热键编辑，插入占位变量时保留光标位置。
  - [`App`] 改进应用搜索和图标：更好的全局匹配选择、本地化 macOS 应用名、Windows 设置项，以及图标缓存失效。
  - [`Theme`] 改进主题行为，为 Windows、macOS 和 Linux 提供平台覆盖。
  - [`Plugin`] 用感知布局的尺寸打磨结果，使插件结果在列表和网格视图中间距更一致。
  - [`Preview`] 改进预览内容：元数据标签和可选中文本，使 OCR、截图、剪贴板和富预览更易检查和复制。
  - [`File Search`] 改进遍历性能、符号链接处理、扫描速率状态消息和索引诊断，使排查文件搜索时更容易理解被跳过的根目录和扫描进度 #4417
  - [`Clipboard`] 改进剪贴板 URL 处理：链接精炼类型和更稳健的 URL 解析。
  - [`WPM`] 改进插件商店交互，支持全局查询。
  - [`Usage`] 在使用统计设置页增加按日分解。
  - [`Navigation`] 改进键盘导航，在列表和启动器结果中支持 Ctrl+N 和 Ctrl+P。 #4420
  - [`Memory`] 改进内存用量报告，在 Windows 和 Linux 上使用平台相关获取方式。
  - [`Image`] 改进大图标和 PNG 处理：延迟栅格加载、感知元数据的解码，以及透明填充，使预览更干净并降低内存压力。

- Fix
  - [`Clipboard`] 修复剪贴板类型精炼热键，使过滤后的剪贴板查询保持预期热键逻辑。
  - [`OCR`] 修复 Windows 和 macOS 上的 OCR 语言处理，使请求的语言被规范化并更可靠地识别。
  - [`Settings`] 修复设置搜索和 Escape 键处理，使导航和搜索状态保持一致。
  - [`Image`] 修复 SVG 加载错误处理，使损坏的矢量图更优雅地失败。
  - [`Logging`] 修复崩溃诊断和 Flutter 日志行为，使启动和运行时错误被更一致地捕获。
  - [`Launcher`] 修复 Flutter 帧时序问题，并改进设置窗口响应。
  - [`Updater`] 修复更新时 Linux 可执行文件替换逻辑。

## v2.1.0 - 2026-05-18

此版本增加多项新功能和改进。希望你会喜欢，并祝一周愉快！

- Add
  - [`Glance`] 在查询框增加 Glance，无需输入查询即可看到时间、日期、电池、CPU 和内存等轻量实时信息。插件可提供 Glance 元数据，用户可选择 Glance 项，或隐藏 Glance 图标以保持查询框简洁。
    ![](https://raw.githubusercontent.com/Wox-launcher/Wox/refs/heads/master/screenshots/glance.png)
  - [`Screenshot`] 扩展截图：滚动捕获、置顶截图 overlay、插件截图 API，以及可配置的历史保留。可捕获长页面或窗口，把截图钉在其他窗口上作为参考，自动清理旧截图文件，并让插件以隐藏工具栏和自动确认启动直接捕获 #4394
    ![](https://raw.githubusercontent.com/Wox-launcher/Wox/refs/heads/master/screenshots/screenshot_pin.png)
  - [`Preview`] 重新设计预览 UI，增加列表预览和图片 overlay 预览，使结果预览更干净一致；图片较多的结果（包括剪贴板和截图）可在轻量 overlay 中打开，而不只在启动器预览面板内。
    ![](https://raw.githubusercontent.com/Wox-launcher/Wox/refs/heads/master/screenshots/preview_image_click.png)
    ![](https://raw.githubusercontent.com/Wox-launcher/Wox/refs/heads/master/screenshots/new_preview.png)
  - [`Query Refinement`] 增加精炼控件，插件可直接在启动器中暴露过滤和排序。文件搜索可按文件或文件夹过滤，并按相关度、名称、修改时间或大小排序；剪贴板和 WPM 可暴露各自的类型和安装状态过滤。
    ![](https://raw.githubusercontent.com/Wox-launcher/Wox/refs/heads/master/screenshots/query_refinement.png)
  - [`AI Command`] 为静默查询热键工作流增加默认操作和「运行并粘贴」。可在任意应用中选中文本，按热键让 AI 命令优化或翻译，并在最终答案就绪后原地替换原文。详见 [https://www.woxlauncher.com/blog/did-you-know-ai-command-silent-translation-query-hotkey](https://www.woxlauncher.com/blog/did-you-know-ai-command-silent-translation-query-hotkey)。
    ![](https://raw.githubusercontent.com/Wox-launcher/Wox/refs/heads/master/screenshots/ai_command_run_paste_query_hotkey.mp4)
  - [`WebView`] 增加在系统浏览器中打开预览页和清除已保存 WebView 状态的操作，便于检查、重置和恢复嵌入网站预览中的过期会话数据。
    ![](https://raw.githubusercontent.com/Wox-launcher/Wox/refs/heads/master/screenshots/webview_open_in_browser.png)
  - [`Usage`] 为使用统计增加分享到 X，可从使用页直接发布 Wox 使用摘要。
    ![](https://raw.githubusercontent.com/Wox-launcher/Wox/refs/heads/master/screenshots/usage_share_x.png)
  - [`Onboarding`] 增加首次运行流程，更清晰地设置权限、热键、外观、插件、主题、托盘查询和 Glance。
    ![](https://raw.githubusercontent.com/Wox-launcher/Wox/refs/heads/master/screenshots/onboarding.png)
  - [`Glass dark theme`] 增加新的默认 Glass 深色主题，带 acrylic 模糊、透明面板和浅色文本图标，提高深色模式下的可见性。新默认主题也改进了对比度和无障碍，同时保留可自定义强调色。
    ![](https://raw.githubusercontent.com/Wox-launcher/Wox/refs/heads/master/screenshots/theme_glass_dark.png)
  - [`Color Plugin`] 增加颜色插件，可按名称和十六进制搜索并预览颜色，并复制多种格式的颜色值。
    ![](https://raw.githubusercontent.com/Wox-launcher/Wox/refs/heads/master/screenshots/20260518_new_color_plugin.png)

- Improve
  - [`File Search`] 改进索引性能、动态根目录管理、隐藏/系统路径处理和增量更新，使大根目录刷新更快，并避免重复或不安全的索引路径。
  - [`Launcher`] 改进查询运行状态、结果缓存和并发处理，使快速变更查询时仍保持正确的结果会话和预览状态 #4411
  - [`Query Box`] 改进多行查询换行、粘贴文本处理、按词边界删除，以及 Linux 回车处理 #4397 #4410
  - [`Settings`] 重新设计设置页：更清晰的分区、更一致的表单控件，以及通用、数据、UI、插件、AI、网络、隐私、运行时、使用和关于页的更干净间距。插件提供的像素样式已弃用，以便设置保持视觉一致，同时保留各设置的行为和校验。
    ![](https://raw.githubusercontent.com/Wox-launcher/Wox/refs/heads/master/screenshots/settings_redesign.png)
  - [`Plugin Store`] 改进安装进度、插件详情状态、安装状态过滤和最低 Wox 版本检查，更早阻止不兼容插件 #4401
  - [`Linux`] 改进 Wayland 热键、窗口移动、`.desktop` 应用索引和启动、上下文菜单，以及文件图标解析 #4400 #4404 #4405
  - [`App`] 改进 macOS 应用图标处理、默认图标检测、应用目录跟踪和精确应用索引更新 #4402
  - [`Converter`] 改进货币换算：更广的法币支持、汇率刷新回退、感知区域的默认货币，以及更清晰的汇率新鲜度显示。
  - [`AI`] 改进 OpenAI 兼容流式输出，将带标记的推理内容与答案文本分开。
  - [`Memory`] 通过延迟加载 Emoji 数据，并在使用后释放原生 macOS 图标，降低启动和核心进程内存。
  - [`File Explorer Search`] 改进从启动器查询路由到输入搜索

- Fix
  - [`Plugin Store`] 修复插件安装：尽可能在安装前启动所需运行时宿主 #4395
  - [`Plugin Setting`] 修复触发关键词校验，使多个插件可以使用全局 `*` 查询
  - [`Launcher`] 修复 Windows 焦点重试可能在用户输入时选中已有查询文本。
  - [`Shell`] 修复 Windows 命令输出编码，使 Shell 结果保留预期文本 #4409

## v2.0.3 - 2026-04-26

- Add
  - [`Screenshot`] 增加截图插件，支持标注、历史、导出路径、交给剪贴板、键盘确认和多显示器处理。启动项里又可以少一个应用了！  
     ![](https://raw.githubusercontent.com/Wox-launcher/Wox/refs/heads/master/screenshots/screenshot.png)  
    **提示**：配合查询热键，可用一个快捷键截图
  - [`WebView`] 增加可配置的网站预览，带导航操作、预览工具栏、缓存控件和 Windows 支持。  
     ![](https://raw.githubusercontent.com/Wox-launcher/Wox/refs/heads/master/screenshots/webview_with_hotkey.png)  
    **提示**：配合查询热键，可用一个快捷键打开常用网站，例如 Ctrl+Shift+I 快速查看 Instagram 后再隐藏
  - [`Converter`] 增加长度、重量和温度单位换算 #4390
  - [`File Search`] 增加原生索引文件搜索：基于数据库的扫描、通配符搜索、增量 changefeed 同步、启动恢复和跨平台提供商。Everything 插件已移至 [这里](https://github.com/qianlifeng/Wox.Plugin.Everything)
  - [`Toolbar`] 增加插件工具栏消息 API，使长时间任务可在启动器中显示进度和操作
  - [`App`] 为应用索引增加可自定义忽略规则 #4375
  - [`System`] 增加带确认提示的关机和重启命令
  - [`Query Hotkey`] 增加每个热键的位置、查询框、工具栏、宽度和结果数量选项
  - [`Tray`] 为托盘查询增加上下文菜单和可配置结果数量

- Improve
  - [`Launcher`] 改进查询结果处理、高度保持和调整时机，减少闪烁和输入延迟
  - [`Query`] 改进临时查询恢复、防抖的插件回退和结果跟踪，使查询过渡更稳定
  - [`Plugin`] 改进卸载进度报告和宿主清理
  - [`File Icon`] 改进 Windows 文件图标获取，回退到关联文件类型
  - [`Updater`] 改进 macOS 应用替换和 Linux 更新日志
  - [`Settings`] 改进设置和 AI 模型数据加载

- Fix
  - [`Launcher`] 修复调整大小回归、首条结果绘制闪烁，以及 Windows 上延迟隐藏窗口
  - [`Tray`] 修复托盘查询结果只有预览时的预览内边距
  - [`App`] 修复应用索引问题和查询处理边界情况

## v2.0.2 - 2026-03-23

- Add
  - [`Plugin`] 增加从查询结果直接打开插件设置的操作
  - [`Clipboard`] 增加从剪贴板结果直接打开目录路径的操作
  - [`AI`] 增加 MiniMax 提供商支持
  - [`Privacy`] 增加可选的匿名使用统计和隐私控件
  - [`Hotkey`] 为全局热键增加忽略应用列表 #4372
  - [`Tray`] 为托盘查询增加「显示查询框」选项

- Improve
  - [`App`] 改进 macOS 和 Windows 上的应用搜索元数据和索引，包括 System32 应用、Windows `.url` 快捷方式和更干净的 Windows 图标 #4291 #4367
  - [`Plugin Setting`] 改进插件表格中的必填校验，并使 AI 模型选择回退到可用的提供商配置 #4365
  - [`AI`] 改进提供商设置：默认主机配置和更清晰的提供商图标
  - [`URL`] 改进 URL 结果，使用动态网站图标
  - 改进 Wox 隐藏时恢复先前活动窗口，并改进 Windows 上的托盘交互和快速选择行为
  - 改进选择应用语言时的区域检测 #4371
  - 改进切换到已有窗口时按窗口标题更可靠地匹配

- Fix
  - 修复 Windows 上目标包含 `&` 或引号时打开 URL 和文件路径 #4360
  - [`Clipboard`] 修复跨平台文本、图片和文件路径的剪贴板处理 #4309
  - 修复 Windows DWM 刷新和 acrylic 调整抖动
  - 修复 Linux 发布包，使捆绑的共享库能正确解析打包依赖 #4347
  - [`Python Plugin`] 通过要求更新的 Python 运行时，修复现代 macOS 上的兼容性 #4374

## v2.0.1 - 2026-03-07

- Add
  - 增加托盘查询。用户可把自定义查询加到托盘菜单以便快速访问
    ![](https://raw.githubusercontent.com/Wox-launcher/Wox/refs/heads/master/screenshots/tray_query.png)
  - 增加「应用字体」设置，可为 Wox 界面选择系统字体 #4335
  - [`Plugin Setting`] 为插件表格图片字段增加图片 emoji 选择器
  - [`Plugin Setting`] 在插件表格设置值中支持 `maxHeight` 属性 #4339
  - [`Plugin Store`] 为插件增加过滤和升级指示 #4356
  - [`Browser Bookmarks`] 增加 Firefox 支持 #4354
  - [`Script Plugin`] 增加缺失运行时通知和安装操作 #4357
  - 在网格和列表视图中为条目操作增加次要点击支持 #4358
  - [`Web Search`] 允许用户选择自定义浏览器 #3597
  - [`Setting`] 增加日志管理，包括清理日志和更改日志级别
  - [`File Explorer Search`] 增加快速跳转路径，并增强文件对话框交互

- Improve
  - [`Shell`] 增强 Shell 插件终端预览，支持搜索/全屏/滚动加载
  - 改进查询热键提示，并在设置中增加 Wox Chrome 扩展链接 #4333
  - 改进关闭 Wox 时的应用进程退出处理 #4338
  - 改进插件设置页布局
  - [`Plugin Setting`] 改进焦点管理和校验
  - 改进预览功能和本地操作
  - 改进 Windows 开始菜单处理：打开 Wox 时关闭开始菜单 #4341
  - [`Calculator`] 改进历史管理，并将显示的历史限制为最近 100 条 #4340
  - 改进列表视图渲染性能

- Fix
  - [`File Explorer Search`] 修复文件资源管理器搜索插件无法在打开/保存对话框中导航
  - [`Clipboard`] 修复剪贴板监视自我触发 #4309
  - 修复 Windows 热键录制，使 Win 键和修饰键组合能被正确捕获
  - 修复 Wox 设置表格值有时无法保存
  - 修复应用可见性变化时查询结果未正确清空
  - 修复 Windows 上显示 Wox 窗口时的短暂失焦 #4346
  - 修复图片预览中的 Base64 JPEG 解码
  - [`Plugin Setting`] 修复插件表格设置中对空和空 JSON 响应的处理
  - [`File`] 修复获取文件图标时 Windows 手机连接自动下载 #4352
  - [`Web Search`] 修复转义搜索文本的查询 URL 格式 #4360
  - 修复图片视图中的图片加载错误处理

## v2.0.0 - 2026-02-09

是时候发布正式 2.0 了！日常使用已经没有大问题。感谢所有测试 beta 并反馈的用户！

- Add
  - [`Calculator`] 在计算器插件中支持逗号分隔符 #4325
  - [`File Explorer Search`] 增加输入搜索功能（实验性，默认关闭，可在插件设置中启用）。启用后，可在 Finder/资源管理器窗口中输入过滤。
    ![](https://raw.githubusercontent.com/Wox-launcher/Wox/refs/heads/master/screenshots/typetosearch.png)
    ![](https://raw.githubusercontent.com/Wox-launcher/Wox/refs/heads/master/screenshots/typetosearch_setting.png)

- Improve
  - [`File`] 改进 Everything SDK 集成稳定性（支持 1.5a） #4317

- Fix
  - [`File Explorer Search`] 修复文件资源管理器搜索插件设置不加载 #4326
  - [`Clipboard`] 修复剪贴板插件无法粘贴到当前窗口 #4328
  - [`Wpm`] 修复 WPM 无法创建脚本插件 #4330

## v2.0.0-beta.8 — 2026-01-10

- Add
  - [`Emoji`] 为 Emoji 插件增加 AI 搜索（需先在设置中启用 AI）
    ![](https://raw.githubusercontent.com/Wox-launcher/Wox/refs/heads/master/screenshots/emoji_ai_search.png)
  - 增加自动主题，按系统浅色/深色模式切换主题
    ![](https://raw.githubusercontent.com/Wox-launcher/Wox/refs/heads/master/screenshots/auto_theme.png)
  - [`Explorer`] 增加 Explorer 插件，可在打开/保存对话框中快速切换路径 #3259，详见 [Explorer 插件指南](https://www.woxlauncher.com/guide/plugins/system/explorer)
  - 在获取插件元数据时为查询框增加加载动画，改善体验

- Improve
  - 改进 Markdown 预览渲染性能和稳定性
  - 关键删除操作改为进入回收站，避免误删数据 #3958
  - 改进文档网站 [https://www.woxlauncher.com/guide/introduction](https://www.woxlauncher.com/guide/introduction)
  - 查询输入框支持多行文本 #3797
    ![](https://github.com/user-attachments/assets/64040d63-5d9b-46b4-93a8-449becf70762)
  - 改进数据库恢复机制，避免云盘同步（iCloud、OneDrive、Dropbox 等）导致数据库损坏

- Fix
  - 修复剪贴板历史导致 Windows 复制异常 #4309
  - 修复切换应用总是打开新窗口而不是聚焦已有窗口 #1922
  - 修复 Windows 上 lnk 文件解析 #4315
  - 修复插件升级后丢失插件配置

## v2.0.0-beta.7 — 2025-12-19

- Add
  - 为 Wox 插件开发增加 MCP Server（默认在端口 29867 启用，可在设置中配置）
  - 在计算器插件中为数字增加千分位分隔符 `#4299`
  - 增加 Windows 设置搜索
  - 在设置中增加使用统计页
    ![](screenshots/usage.png)

- Improve
  - 基于 fzf 算法改进模糊匹配
  - 改进 Windows 上的应用搜索

- Fix
  - 修复工作目录问题，为命令执行上下文增加 getWorkingDirectory，关闭 `#4161`
  - 修复执行脚本插件时显示命令行窗口
  - [`AI Chat`] 修复渲染问题
  - [`Emoji`] 修复 Windows 上复制大图不生效
  - [`Clipboard`] 修复 Windows 上剪贴板图片粘贴
  - 修复 beta.6 发布的主题回归：无效主题颜色会导致崩溃 `#4302`

## v2.0.0-beta.6 — 2025-12-05

- Add
  - 增加 Emoji 插件
  - 增加启动模式和起始页设置

- Improve
  - UI 现在使用安全颜色解析（`safeFromCssColor`），主题颜色无效时优雅回退，避免崩溃并标出配置错误的主题。

## v2.0.0-beta.5 — 2025-09-24

- Fix
  - 修复 beta.4 上部分设置无法更改的回归 @yougg

## v2.0.0-beta.4 — 2025-08-24

- Add
  - 快速选择：用数字/字母选择结果
  - 查询模式的 MRU，打开 Wox 时可显示最近使用结果
  - 上次查询模式选项（保留上次查询或始终重新开始，#4234）
  - 自定义 Python 和 Node.js 路径配置（#4220）
  - 跨平台加载 Edge 书签
  - 计算器插件：支持幂运算符（^）

- Improve
  - 将设置从 JSON 迁移到统一、类型安全的 SQLite 存储
  - 降低剪贴板内存占用
  - Windows 体验：应用显示详情、Unicode 处理，以及 UWP 图标获取

- Fix
  - 按住 Ctrl 并重复按其他键时的按键冲突
  - 重启后未恢复「上次显示位置」
  - Windows 应用扩展名检查（不区分大小写，#4251）
  - 图片视图中的图片加载错误处理

## v2.0.0-beta.3 — 2025-06-23

- Add
  - Chat 插件：支持在单次请求中同时执行多个工具调用
  - Chat 插件：支持自定义 agent
  - 支持 ScriptPlugin

- Fix
  - Windows 有时无法获得焦点（#4198）

## v2.0.0-beta.2 — 2025-04-18

- Add
  - Chat 插件（支持 MCP）
  - 双修饰键热键（例如双击 Ctrl）
  - [Windows] Everything（文件插件）

- Improve
  - 设置界面现在跟随主题色
  - [Windows] 优化透明显示效果

- Fix
  - [Windows] 焦点未返回（#4144, #4166）

## v2.0.0-beta.1 — 2025-02-27

- Add
  - 跨平台重写（macOS、Windows、Linux），单一可执行文件
  - 现代 UI/UX 和新预览面板；可接入 AI 的命令
  - 插件系统（JavaScript 和 Python）；改进的插件商店；更好的操作过滤和结果计分
  - AI 集成（增强的 AI 命令处理；AI 主题创建）
  - 设置国际化
  - 增强的深度链接
