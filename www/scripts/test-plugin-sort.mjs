import assert from "node:assert/strict";
import { test } from "node:test";
import {
  buildWasmPermissionItems,
  filterStorePlugins,
  formatPluginRuntime,
  getPluginRuntimeKeys,
  hasWidgets,
  isWasmPlugin,
  sortStorePlugins,
} from "../docs/.vitepress/theme/components/pluginSort.mjs";

test("sorts by localized name and newest update, leaving missing dates last", () => {
  const plugins = [
    { LocalizedName: "Zebra", DateUpdated: "2025-01-01 12:00:00" },
    { LocalizedName: "Alpha", DateUpdated: "invalid" },
    { LocalizedName: "Beta", DateUpdated: "2026-01-01 12:00:00" },
  ];
  assert.deepEqual(sortStorePlugins(plugins, "name", "en-US").map((item) => item.LocalizedName), ["Alpha", "Beta", "Zebra"]);
  assert.deepEqual(sortStorePlugins(plugins, "updated", "en-US").map((item) => item.LocalizedName), ["Beta", "Zebra", "Alpha"]);
  assert.deepEqual(plugins.map((item) => item.LocalizedName), ["Zebra", "Alpha", "Beta"]);
});

test("keeps known zero counts ahead of unknown counts", () => {
  const plugins = [{ LocalizedName: "unknown" }, { LocalizedName: "zero", StarCount: 0 }, { LocalizedName: "high", StarCount: 2 }];
  assert.deepEqual(sortStorePlugins(plugins, "stars", "en").map((item) => item.LocalizedName), ["high", "zero", "unknown"]);
});

test("recommended sort promotes WASM plugins ahead of other runtimes", () => {
  const plugins = [
    { LocalizedName: "Everything", Runtime: "nodejs", DownloadCount: 5000, StarCount: 10 },
    { LocalizedName: "Timer", Runtime: "WASM", DownloadCount: 20, StarCount: 0 },
    { LocalizedName: "Obsidian", Runtime: "wasm", DownloadCount: 2000, StarCount: 5 },
    { LocalizedName: "Notes", Runtime: "wasm" },
    { LocalizedName: "DeepL", Runtime: "python", DownloadCount: 3000, StarCount: 2 },
  ];
  assert.deepEqual(
    sortStorePlugins(plugins, "recommended", "en-US").map((item) => item.LocalizedName),
    ["Obsidian", "Timer", "Notes", "Everything", "DeepL"],
  );
  assert.equal(isWasmPlugin(plugins[1]), true);
  assert.equal(isWasmPlugin(plugins[2]), true);
  assert.equal(isWasmPlugin(plugins[0]), false);
});

test("filters plugins by runtime case-insensitively and combines with search query", () => {
  const plugins = [
    { LocalizedName: "Obsidian", LocalizedDescription: "Notes", Author: "qianlifeng", Runtime: "WASM" },
    { LocalizedName: "Notes", LocalizedDescription: "Floating notes", Author: "Wox", Runtime: "wasm" },
    { LocalizedName: "Everything", LocalizedDescription: "File search", Author: "qianlifeng", Runtime: "nodejs" },
    { LocalizedName: "Scripts", LocalizedDescription: "Helper", Author: "dev", Runtime: "script" },
  ];

  assert.deepEqual(getPluginRuntimeKeys(plugins), ["wasm", "nodejs", "script"]);
  assert.deepEqual(
    filterStorePlugins(plugins, { runtime: "wasm" }).map((item) => item.LocalizedName),
    ["Obsidian", "Notes"],
  );
  assert.deepEqual(
    filterStorePlugins(plugins, { runtime: "wasm", query: "obsidian" }).map((item) => item.LocalizedName),
    ["Obsidian"],
  );
  assert.deepEqual(
    filterStorePlugins(plugins, { runtime: "all", query: "脚本", lang: "zh-CN" }).map((item) => item.LocalizedName),
    ["Scripts"],
  );
  assert.equal(formatPluginRuntime("nodejs", "en-US"), "Node.js");
  assert.equal(formatPluginRuntime("wasm", "zh-CN"), "WASM");
  assert.equal(formatPluginRuntime("script", "zh-CN"), "脚本");
});

test("builds structured permission items for WASM plugins and omits non-WASM plugins", () => {
  const obsidian = {
    Runtime: "WASM",
    Permissions: {
      Capabilities: ["open_url", "filesystem_read", "open_folder", "clipboard_write"],
      AllowCustomFilesystem: true,
      URLSchemes: ["obsidian"],
    },
  };
  const obsidianItems = buildWasmPermissionItems(obsidian, "en-US");
  assert.deepEqual(
    obsidianItems.map((item) => item.key),
    ["network-none", "url-schemes", "custom-filesystem", "cap:clipboard_write", "cap:open_url", "cap:filesystem_read", "cap:open_folder"],
  );
  assert.equal(obsidianItems[0].tone, "safe");
  assert.deepEqual(obsidianItems[1].entries, ["obsidian"]);

  const iconifyZh = buildWasmPermissionItems(
    {
      Runtime: "wasm",
      Permissions: {
        Network: ["registry.npmjs.org", "*.npmmirror.com"],
        Capabilities: ["clipboard_write"],
      },
    },
    "zh-CN",
  );
  assert.deepEqual(iconifyZh.map((item) => item.key), ["network", "cap:clipboard_write"]);
  assert.equal(iconifyZh[0].title, "网络访问");
  assert.deepEqual(iconifyZh[0].entries, ["registry.npmjs.org", "*.npmmirror.com"]);
  assert.equal(iconifyZh[1].title, "写入剪贴板");

  assert.deepEqual(buildWasmPermissionItems({ Runtime: "nodejs", Permissions: { Network: ["example.com"] } }, "en-US"), []);
});

test("explains query environment access in both store languages", () => {
  const plugin = { Runtime: "wasm", Permissions: { Capabilities: ["query_env"] } };
  const en = buildWasmPermissionItems(plugin, "en-US").find((item) => item.key === "cap:query_env");
  const zh = buildWasmPermissionItems(plugin, "zh-CN").find((item) => item.key === "cap:query_env");
  assert.equal(en.title, "Access to the current query environment");
  assert.match(en.description, /browser URL/);
  assert.equal(zh.title, "访问当前查询的环境信息");
  assert.match(zh.description, /浏览器当前网址/);
});

test("filters plugins by widget support alone and combined with runtime and query", () => {
  const plugins = [
    {
      LocalizedName: "Spotify",
      LocalizedDescription: "Music player",
      Author: "Wox",
      Runtime: "WASM",
      Widgets: [{ Id: "now-playing", Name: "Now Playing", Description: "Control playback" }],
      LocalizedWidgets: [{ Id: "now-playing", Name: "正在播放", Description: "控制音乐播放" }],
    },
    {
      LocalizedName: "Obsidian",
      LocalizedDescription: "Notes",
      Author: "qianlifeng",
      Runtime: "WASM",
    },
    {
      LocalizedName: "Weather",
      LocalizedDescription: "Forecast",
      Author: "dev",
      Runtime: "nodejs",
      Widgets: [{ Id: "forecast", Name: "Forecast", Description: "Daily weather" }],
      LocalizedWidgets: [{ Id: "forecast", Name: "Forecast", Description: "Daily weather" }],
    },
  ];

  assert.equal(hasWidgets(plugins[0]), true);
  assert.equal(hasWidgets(plugins[1]), false);
  assert.deepEqual(
    filterStorePlugins(plugins, { widgetsOnly: true }).map((item) => item.LocalizedName),
    ["Spotify", "Weather"],
  );
  assert.deepEqual(
    filterStorePlugins(plugins, { runtime: "wasm", widgetsOnly: true }).map((item) => item.LocalizedName),
    ["Spotify"],
  );
  assert.deepEqual(
    filterStorePlugins(plugins, { query: "小组件", lang: "zh-CN" }).map((item) => item.LocalizedName),
    ["Spotify", "Weather"],
  );
  assert.deepEqual(
    filterStorePlugins(plugins, { query: "正在播放", lang: "zh-CN" }).map((item) => item.LocalizedName),
    ["Spotify"],
  );
});

test("matches English store metadata while browsing in Chinese", () => {
  const plugin = {
    Name: "i18n:plugin_name",
    Description: "i18n:plugin_description",
    Author: "qianlifeng",
    Runtime: "script",
    LocalizedName: "股票",
    LocalizedDescription: "查询行情",
    Widgets: [{ Id: "chart", Name: "i18n:widget_chart", Description: "i18n:widget_chart_description" }],
    LocalizedWidgets: [{ Id: "chart", Name: "股票图表", Description: "价格走势" }],
    I18n: {
      en_US: { plugin_name: "Stock", plugin_description: "Look up quotes", widget_chart: "Stock chart", widget_chart_description: "Price history" },
      zh_CN: { plugin_name: "股票" },
    },
  };
  const match = (query) => filterStorePlugins([plugin], { query, lang: "zh-CN" }).length === 1;
  assert.equal(match("stock"), true);
  assert.equal(match("look up"), true);
  assert.equal(match("price history"), true);
  assert.equal(match("script"), true);
  assert.equal(match("股票"), true);
  assert.equal(match("i18n"), false);
  assert.equal(match("plugin_name"), false);
});
