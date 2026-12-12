# Browser Plugin

Browser searches and switches tabs from connected browsers when browser integration is available. The explicit `browser` query works regardless of the foreground app; global tab results appear when a supported browser is focused and may include tabs from other connected browsers.

![The Browser plugin](/images/guide/plugin_browser.png)

## Quick Start

Install a browser extension that matches your Wox version.

- **Development builds** use native messaging. Enable **Connect browser extensions** in the Browser plugin settings and use an extension that supports native messaging. The extension connects automatically even if you open the browser before starting Wox.
- **Wox v2.5.1 and v2.5.2-beta.2** use WebSocket. Use a WebSocket-compatible extension and make sure it uses the same port as the Browser plugin.

```text
browser github
```

You can also type part of a tab title while a supported browser is focused. Select a result to activate that tab.

## Notes

If tab results do not appear, install the Wox browser extension from the [Chrome Web Store](https://chromewebstore.google.com/detail/wox/bjbkdpjdnagiongdfemjhepkkglnailh) or [Firefox Add-ons](https://addons.mozilla.org/en-US/firefox/addon/wox/). Bookmark search is a separate plugin: [Browser Bookmark](./browser-bookmark.md).
