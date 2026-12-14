import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { sortStorePlugins } from "../docs/.vitepress/theme/components/pluginSort.mjs";

const dist = resolve("docs/.vitepress/dist");
const plugins = JSON.parse(readFileSync("../store-plugin.json", "utf8"));
const sitemap = readFileSync(resolve(dist, "sitemap.xml"), "utf8");
const sample = plugins.find((plugin) => plugin.Name === "Obsidian");
assert.ok(sample);

for (const prefix of ["", "zh/"]) {
  const lang = prefix ? "zh-CN" : "en-US";
  const path = `${prefix}store/plugins/${sample.Id}.html`;
  const html = readFileSync(resolve(dist, path), "utf8");
  assert.match(html, /<h1[^>]*>Obsidian<\/h1>/);
  assert.ok(html.includes(`rel="canonical" href="https://www.woxlauncher.com/${path}"`));
  assert.ok(html.includes("Wox plugin to manage obsidian vault notes"));
  assert.ok(html.includes("#22C55E"), "WASM plugin detail page should render the green shield icon");
  assert.ok(html.includes("widget-template-thumb"), "widget plugin detail page should render template thumbnail");
  assert.ok(html.includes('data-widget-template="'), "widget template thumbnail should expose template attribute");
  assert.ok(html.includes(prefix ? "WebAssembly 沙箱隔离" : "WebAssembly Sandbox"));
  assert.ok(html.includes(prefix ? "所需权限" : "Required Permissions"));
  assert.ok(html.includes(prefix ? "读取选定目录" : "Read selected folders"));
  assert.match(html, /<code[^>]*>obsidian<\/code>/);
  for (const [label, count] of [[prefix ? "Star 数量" : "Stars", sample.StarCount], [prefix ? "下载量" : "Downloads", sample.DownloadCount]]) {
    if (count !== undefined) {
      const formatted = count.toLocaleString("en-US");
      assert.match(html, new RegExp(`<dt[^>]*>${label}</dt><dd[^>]*>${formatted}</dd>`));
    }
  }
  assert.ok(sitemap.includes(`https://www.woxlauncher.com/${path}`));
  const gallery = readFileSync(resolve(dist, `${prefix}store/plugins.html`), "utf8");
  const topRecommended = sortStorePlugins(plugins, "recommended", lang)[0];
  const firstPluginLink = gallery.match(/<article class="card[^"]*"[^>]*><a href="([^"]+)"/);
  assert.ok(firstPluginLink, "the gallery should render a plugin card");
  assert.equal(firstPluginLink[1], `/${prefix}store/plugins/${topRecommended.Id}.html`);
  assert.ok(gallery.includes(`/${path}`));
  assert.ok(gallery.includes("#22C55E"), "the gallery should render the green shield icon for WASM plugins");
  assert.ok(gallery.includes("Node.js") && gallery.includes("Python") && gallery.includes("WASM"));
  assert.ok(gallery.includes(prefix ? "小组件" : "Widgets"), "the gallery should render the widgets filter button");
  assert.ok(!gallery.includes("wasm-spotlight"), "the gallery should not render the removed top WASM banner");
  const legacy = readFileSync(resolve(dist, `${prefix}store/plugin.html`), "utf8");
  assert.ok(legacy.includes('name="robots" content="noindex, follow"'));
  assert.ok(!sitemap.includes(`https://www.woxlauncher.com/${prefix}store/plugin.html`));
}
console.log("Plugin SEO build checks passed.");
