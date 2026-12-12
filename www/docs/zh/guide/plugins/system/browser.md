# 浏览器插件

浏览器集成可用时，浏览器插件可以搜索并切换已连接浏览器的标签页。无论前台应用是什么，都可以使用 `browser` 查询；受支持的浏览器处于焦点时也会出现全局标签结果，其中可能包含其他已连接浏览器的标签页。

![浏览器插件](/images/guide/plugin_browser.png)

## 快速开始

请安装与 Wox 版本匹配的浏览器扩展。

- **开发版**使用原生通信。在浏览器插件设置中打开 **连接浏览器扩展**，并使用支持原生通信的扩展。即使先启动浏览器，扩展也会在 Wox 启动后自动连接。
- **v2.5.1 和 v2.5.2-beta.2** 使用 WebSocket。请使用支持 WebSocket 的扩展，并确保扩展配置的端口与浏览器插件的 **服务器端口** 一致。

```text
browser github
```

当受支持的浏览器处于焦点时，也可以直接输入标签标题的一部分。选中结果即可激活对应标签。

## 说明

如果没有标签结果，请从 [Chrome Web Store](https://chromewebstore.google.com/detail/wox/bjbkdpjdnagiongdfemjhepkkglnailh) 或 [Firefox Add-ons](https://addons.mozilla.org/en-US/firefox/addon/wox/) 安装 Wox 浏览器扩展。书签搜索是另一个插件：[浏览器书签](./browser-bookmark.md)。
