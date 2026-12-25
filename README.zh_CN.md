<h1 align="center"><img src="./www/docs/public/logo.png" width="28" height="28" alt=""> Wox</h1>

<p align="center"><strong>你的桌面，一键直达。</strong></p>

<p align="center">
  面向 <strong>Windows</strong>、<strong>macOS</strong> 和 <strong>Linux</strong> 的开源跨平台效率启动器（Raycast / Alfred 替代方案）。<br>
  原生 GPU 渲染 · 日常约 150 MB 内存 · 100+ 插件生态与 WebAssembly 沙盒隔离
</p>

<p align="center">
  <a href="https://trendshift.io/repositories/746?utm_source=repository-badge&amp;utm_medium=badge&amp;utm_campaign=badge-repository-746" target="_blank" rel="noopener noreferrer"><img src="https://trendshift.io/api/badge/repositories/746" alt="Wox on Trendshift" width="168" height="37"/></a>
</p>

<p align="center">
  <a href="https://github.com/Wox-launcher/Wox/actions"><img src="https://github.com/Wox-launcher/Wox/actions/workflows/build.yml/badge.svg?branch=master" alt="Build status"></a>
  <a href="https://github.com/Wox-launcher/Wox/releases"><img src="https://img.shields.io/github/v/release/Wox-launcher/wox" alt="GitHub release"></a>
  <a href="https://github.com/Wox-launcher/Wox/releases"><img src="https://img.shields.io/github/downloads/Wox-launcher/Wox/total.svg" alt="Downloads"></a>
</p>

<p align="center">
  <strong><a href="https://github.com/Wox-launcher/Wox/releases/latest">下载 Wox</a></strong> ·
  <a href="#安装">快速安装</a> ·
  <a href="https://www.woxlauncher.com/zh/store/plugins">探索 100+ 插件</a> ·
  <a href="https://www.woxlauncher.com/zh/">官方文档</a>
</p>

<p align="center">
  <a href="./README.md">English</a> · <strong>简体中文</strong> · <a href="./README.ja_JP.md">日本語</a>
</p>

<p align="center">
  <img src="./screenshots/readme-widgets.webp" width="840" alt="Wox 首页小组件，展示实时股票曲线、音乐控制、AI 用量仪表盘、世界时钟和 Hacker News">
</p>

<p align="center">
  <sub>使用可自定义的实时<a href="https://www.woxlauncher.com/zh/blog/homepage-widgets.html">首页小组件</a>打造你的启动器起始页——无需输入，打开即可查看行情、音乐、AI 额度、世界时钟与 Hacker News。</sub>
</p>

## 为什么选择 Wox

- **真正跨平台，原生极速** —— 在 Windows、macOS 和 Linux 上提供一致的键盘优先体验；采用原生 GPU 渲染（无 Electron 负担），日常使用内存约 150 MB。
- **实时首页小组件** —— 在常用结果上方自由编排实时卡片网格（股票行情、系统负载、媒体控制、AI 额度、世界时钟及第三方插件卡片）。
- **核心能力开箱即用，无订阅墙** —— 200 万+ 文件毫秒检索与原生预览、支持 OCR 的剪贴板与截图历史、预览区内置交互式终端，以及自带密钥的 AI 聊天。
- **100+ 插件与 WebAssembly 沙盒** —— 安装前即可审查沙盒插件所需的网络域名与权限，支持按需启动、空闲自动休眠及单插件 CPU/内存监控。

## 动态演示

https://github.com/user-attachments/assets/15ad1370-bbc0-4f96-8729-56fcc769c41c

## 日常高频场景

<table>
  <tr>
    <td width="50%" valign="top">
      <strong>200 万+ 文件毫秒搜索与原生预览</strong>
      <p>输入 <code>f *.jpeg</code> 并用方向键浏览结果，原生即时预览图片、PDF、音频与视频。</p>
      <img src="./screenshots/readme-file-preview.webp" alt="在 239 万个文件中毫秒检索并实时预览选中壁纸">
    </td>
    <td width="50%" valign="top">
      <strong>在预览区直接运行交互式终端</strong>
      <p>输入 <code>&gt; htop</code>（支持 Bash、Zsh、PowerShell、Python、Node）直接在预览面板运行实时终端会话并自动保存历史。</p>
      <img src="./screenshots/interactive_shell.webp" alt="在 Wox 预览面板中实时运行的交互式 htop 终端">
    </td>
  </tr>
  <tr>
    <td width="50%" valign="top">
      <strong>支持 OCR 的剪贴板与截图历史</strong>
      <p>输入 <code>cb</code> 或 <code>screenshot</code> 检索历史链接、文本与图片——甚至直接搜索图片里的文字（OCR），按 <kbd>Enter</kbd> 一键粘贴到当前窗口。</p>
      <img src="./screenshots/readme-clipboard.webp" alt="剪贴板历史，展示图片、文本与 GitHub 富链接预览卡片">
    </td>
    <td width="50%" valign="top">
      <strong>自带密钥（BYOK）的 AI 聊天</strong>
      <p>输入 <code>chat</code> 接入 OpenAI、Claude、Gemini、DeepSeek 或本地模型——用 <code>/</code> 调用技能，用 <code>@</code> 附加文件或联动插件。</p>
      <img src="./screenshots/readme-chat.webp" alt="Wox AI 聊天实时回答伦敦天气并以 Markdown 格式展示">
    </td>
  </tr>
  <tr>
    <td width="50%" valign="top">
      <strong>启动应用与实时资源监控</strong>
      <p>输入 <code>app</code> 快速切换或启动应用，直观查看实时 CPU 与内存占用；直接输入 <code>time in new york</code> 或 <code>100 usd to eur</code> 即刻得出结果。</p>
      <img src="./screenshots/readme-app.webp" alt="在 macOS 上搜索应用并显示实时 CPU 与内存占用">
    </td>
    <td width="50%" valign="top">
      <strong>Emoji 选择器与内置小工具</strong>
      <p>输入 <code>emoji</code> 在网格中快速挑选表情，同时内置科学计算器、单位与汇率换算，以及文件对话框快速跳转（Quick Jump）。</p>
      <img src="./screenshots/readme-emoji.webp" alt="Wox Emoji 选择器，顶部展示常用表情">
    </td>
  </tr>
</table>

> **更多内置能力：** 文本片段（Snippets）、窗口管理、自带 OCR 的截图与录屏、选中文本一键触发 AI 命令，以及可选的端到端加密云同步。

## 100+ 插件生态与 WebAssembly 沙盒

将 GitHub、1Password、Obsidian、Todoist、Raindrop.io、Notes、翻译等常用工具收进同一套键盘工作流。输入 `wpm install` 即可浏览[插件商店](https://www.woxlauncher.com/zh/store/plugins)。

**认准绿色「沙盒隔离」盾牌。** 沙盒插件运行在 Wox 内置的 WebAssembly 运行时中，默认无法直接访问你的本地文件、环境变量或原始网络套接字。你可以在安装前逐项审查所需权限，随时在插件的 **隐私** 设置中查看或撤销已授权的域名与目录，并让空闲插件自动休眠以节省内存。

<table>
  <tr>
    <td width="50%" valign="top">
      <strong>丰富的插件交互工作流</strong>
      <p>直接搜索 GitHub Issues、阅读 Markdown 预览并通过快捷键回复或关闭，同时由 Wox 严格限制插件仅能访问白名单域名。</p>
      <img src="./screenshots/readme-github-issues.webp" alt="GitHub 插件展示分配给自己的 Issue 以及快捷回复、复制链接和关闭等操作">
    </td>
    <td width="50%" valign="top">
      <strong>透明权限与进程资源管控</strong>
      <p>通过绿色盾牌一眼识别 WASM 沙盒插件，实时监控每个插件的 CPU 与内存占用，并自动停止空闲进程。</p>
      <img src="./screenshots/plugin_processes.png" alt="Wox 插件进程设置界面，展示绿色沙盒盾牌、单插件 CPU 与内存用量及空闲退出超时">
    </td>
  </tr>
</table>

支持使用 **Rust (WebAssembly)**、**Node.js** 或 **Python** 开发插件：
[了解沙盒工作原理](https://www.woxlauncher.com/zh/blog/wasm-plugins.html) · [探索 100+ 插件](https://www.woxlauncher.com/zh/store/plugins) · [开发自己的插件](https://www.woxlauncher.com/zh/development/)

## 主题

提供 **22+ 社区主题**——深色、浅色、毛玻璃与个性边框任你挑选，也可以自由定制专属主题。

<p align="center">
  <img src="./screenshots/readme-theme-green.webp" width="31.5%" alt="带薄荷绿边框的深绿主题">
  <img src="./screenshots/readme-theme-knit.webp" width="30.88%" alt="带编织花纹边框的浅色 Knit 主题">
  <img src="./screenshots/readme-theme-dark.webp" width="33.44%" alt="青绿高亮的深灰主题">
</p>

[浏览全部主题](https://www.woxlauncher.com/zh/store/themes)

## 安装

[**下载最新版 Wox（Windows / macOS / Linux）**](https://github.com/Wox-launcher/Wox/releases/latest)

### 包管理器

| 平台 | 方式 | 命令 |
| --- | --- | --- |
| macOS, Linux x64 | Homebrew | `brew install --cask wox` |
| Windows | Winget | `winget install -e --id Wox.Wox` |
| Windows | Scoop | `scoop install extras/wox` |
| Windows | Chocolatey | `choco install wox` |
| Arch Linux | AUR | `yay -S wox-bin` |

<details><summary>使用脚本安装</summary>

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

查看[安装指南](https://www.woxlauncher.com/zh/guide/installation.html#install-script)了解环境要求与卸载方法。[在 GitHub 查看安装脚本](scripts/install)。

</details>

## 参与贡献

欢迎通过 Issue、Discussion 和 Pull Request 参与 Wox 的建设。

- [Reddit](https://www.reddit.com/r/WoxLauncher/)
- [Discord](https://discord.gg/xHAjaCdu4d)
- [Discussions](https://github.com/Wox-launcher/Wox/discussions)
- [Issues](https://github.com/Wox-launcher/Wox/issues)
- [Pull requests](https://github.com/Wox-launcher/Wox/pulls)

## 安全与隐私

- 如发现安全漏洞，请勿公开提交 Issue，请通过 [Security Policy](./SECURITY.md) 私下报告。
- 查看 [数据与隐私说明](./DATA_AND_PRIVACY.md) 了解 Wox 在本地日志、诊断摘要、崩溃归档及匿名使用统计中的记录内容。

## 赞助支持

<table>
  <tr>
    <td width="60" align="center">
      <img src="https://github.com/SignPath.png" width="40" alt="SignPath">
    </td>
    <td>
      Windows 免费代码签名由 <a href="https://signpath.io">SignPath.io</a> 提供，签名证书来自 <a href="https://signpath.org">SignPath Foundation</a>。
    </td>
  </tr>
</table>

## 项目活跃度

![Repobeats analytics](https://repobeats.axiom.co/api/embed/1d640adea6ab4acf0b5c7142d256ccd61e97ad30.svg "Repobeats analytics image")
