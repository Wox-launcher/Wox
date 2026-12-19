import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { resolve } from "node:path";

const dist = resolve("docs/.vitepress/dist");
const catalog = JSON.parse(readFileSync("docs/.vitepress/theme/components/alternatives.json", "utf8"));
const sitemap = readFileSync(resolve(dist, "sitemap.xml"), "utf8");

function slugify(value) {
  return value.toLowerCase().replace(/[^a-z0-9]+/g, "-").replace(/^-|-$/g, "");
}

const expectedSlugs = catalog.map((item) => slugify(item.title.en));
assert.equal(new Set(expectedSlugs).size, catalog.length, "scenario slugs must be unique");

const expectedIcons = catalog.flatMap((item) => Object.keys(item.apps)).map(
  (name) => `/images/alternatives/${slugify(name)}.webp`,
);

const pages = [
  {
    path: "alternatives/index.html",
    canonical: "https://www.woxlauncher.com/alternatives/",
    title: "Replace 90 Apps Like Raycast, Paste, Rectangle &amp; Everything | Wox",
    descriptionIncludes: "Replace 90 everyday tools on Windows, macOS, and Linux",
    inLanguage: "en-US",
  },
  {
    path: "zh/alternatives/index.html",
    canonical: "https://www.woxlauncher.com/zh/alternatives/",
    title: "替代 90 款常用软件（Paste、Snipaste、Raycast、Everything 等） | Wox",
    descriptionIncludes: "替代 90 款常用软件",
    inLanguage: "zh-CN",
  },
];

for (const page of pages) {
  const html = readFileSync(resolve(dist, page.path), "utf8");
  const head = html.match(/<head>([\s\S]*?)<\/head>/)?.[1] || "";

  assert.ok(head.includes(`<title>${page.title}</title>`), `${page.path}: unexpected <title>`);
  assert.ok(head.includes(page.descriptionIncludes), `${page.path}: description missing expected phrase`);
  assert.ok(head.includes(`rel="canonical" href="${page.canonical}"`), `${page.path}: canonical mismatch`);
  assert.ok(head.includes('rel="alternate" hreflang="en-US" href="https://www.woxlauncher.com/alternatives/"'), `${page.path}: missing en-US hreflang`);
  assert.ok(head.includes('rel="alternate" hreflang="zh-CN" href="https://www.woxlauncher.com/zh/alternatives/"'), `${page.path}: missing zh-CN hreflang`);
  assert.ok(head.includes('rel="alternate" hreflang="x-default" href="https://www.woxlauncher.com/alternatives/"'), `${page.path}: missing x-default hreflang`);
  assert.ok(sitemap.includes(`<loc>${page.canonical}</loc>`), `${page.path}: missing from sitemap.xml`);

  const jsonLdMatch = head.match(/<script type="application\/ld\+json">([\s\S]*?)<\/script>/);
  assert.ok(jsonLdMatch, `${page.path}: missing JSON-LD script`);
  const jsonLd = JSON.parse(jsonLdMatch[1]);
  assert.equal(jsonLd["@context"], "https://schema.org");
  const graph = jsonLd["@graph"];
  assert.ok(Array.isArray(graph), `${page.path}: JSON-LD @graph must be an array`);
  const software = graph.find((node) => node["@type"] === "SoftwareApplication");
  const collection = graph.find((node) => node["@type"] === "CollectionPage");
  assert.ok(software && software.name === "Wox", `${page.path}: missing SoftwareApplication node`);
  assert.ok(collection && collection.inLanguage === page.inLanguage, `${page.path}: CollectionPage inLanguage mismatch`);
  assert.equal(collection.mainEntity?.["@type"], "ItemList");
  assert.equal(collection.mainEntity?.numberOfItems, catalog.length);
  assert.equal(collection.mainEntity?.itemListElement?.length, catalog.length);
  for (let i = 0; i < catalog.length; i++) {
    assert.equal(collection.mainEntity.itemListElement[i].url, `${page.canonical}#${expectedSlugs[i]}`);
  }

  const h2Count = (html.match(/<h2 class="feature-title"/g) || []).length;
  assert.equal(h2Count, catalog.length, `${page.path}: expected ${catalog.length} semantic h2 headings`);
  for (const slug of expectedSlugs) {
    assert.ok(html.includes(`<details id="${slug}"`), `${page.path}: missing <details id="${slug}">`);
  }

  for (const src of expectedIcons) {
    assert.ok(html.includes(`src="${src}"`), `${page.path}: missing icon ${src}`);
  }
  assert.ok(!/\/undefined\.html|\/store\/plugins\/undefined\.html/.test(html), `${page.path}: found undefined link`);
}

console.log("Alternatives SEO build checks passed.");
