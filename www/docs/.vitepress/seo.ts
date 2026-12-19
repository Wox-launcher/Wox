import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";
import type { PageData } from "vitepress";

const SITE = "https://www.woxlauncher.com";
const DOCS_ROOT = path.resolve(fileURLToPath(new URL("..", import.meta.url)));

export function canonicalUrl(relativePath: string): string {
  if (relativePath === "index.md") {
    return `${SITE}/`;
  }
  if (relativePath.endsWith("/index.md")) {
    return `${SITE}/${relativePath.slice(0, -"index.md".length)}`;
  }
  return `${SITE}/${relativePath.replace(/\.md$/, ".html")}`;
}

/** Add canonical, Open Graph, and paired hreflang tags for a docs page. */
export function applySeo(pageData: PageData): void {
  // Static hosting has no server redirect rules; retain old pages as noindex
  // redirects whose canonical URL points at the new article.
  const redirect = pageData.frontmatter.redirect;
  const canonical = redirect ? new URL(redirect, SITE).href : canonicalUrl(pageData.relativePath);
  const isHome = pageData.relativePath === "index.md" || pageData.relativePath === "zh/index.md";
  const title = isHome || pageData.frontmatter.titleTemplate === false ? pageData.title : `${pageData.title} | Wox`;
  const description = String(pageData.description || pageData.frontmatter.description || "");

  pageData.frontmatter.head ??= [];
  const head = pageData.frontmatter.head as Array<[string, Record<string, string>, string?]>;
  head.push(["link", { rel: "canonical", href: canonical }]);
  if (/^(?:zh\/)?store\/(?:plugin|theme)\.md$/.test(pageData.relativePath)) {
    head.push(["meta", { name: "robots", content: "noindex, follow" }]);
  }
  if (redirect) {
    head.push(["meta", { name: "robots", content: "noindex, follow" }]);
    head.push(["meta", { "http-equiv": "refresh", content: `0; url=${redirect}` }]);
    return;
  }
  const image = new URL(String(pageData.frontmatter.socialImage || pageData.frontmatter.cover || "/images/poster.png"), SITE).href;
  const imageAlt = String(pageData.frontmatter.coverAlt || title);
  head.push(["meta", { property: "og:type", content: /^(?:zh\/)?blog\//.test(pageData.relativePath) ? "article" : "website" }]);
  head.push(["meta", { property: "og:site_name", content: "Wox" }]);
  head.push(["meta", { property: "og:image", content: image }]);
  head.push(["meta", { property: "og:image:alt", content: imageAlt }]);
  head.push(["meta", { name: "twitter:card", content: "summary_large_image" }]);
  head.push(["meta", { name: "twitter:title", content: title }]);
  head.push(["meta", { name: "twitter:image", content: image }]);
  head.push(["meta", { name: "twitter:image:alt", content: imageAlt }]);
  head.push(["meta", { property: "og:title", content: title }]);
  head.push(["meta", { property: "og:url", content: canonical }]);
  if (description) {
    head.push(["meta", { property: "og:description", content: description }]);
    head.push(["meta", { name: "twitter:description", content: description }]);
  }

  const alternate = alternateRelativePath(pageData.relativePath);
  if (!alternate || (!pageData.params?.id && !pageExists(alternate))) {
    return;
  }

  const englishPath = pageData.relativePath.startsWith("zh/") ? alternate : pageData.relativePath;
  const chinesePath = pageData.relativePath.startsWith("zh/") ? pageData.relativePath : alternate;
  const englishUrl = canonicalUrl(englishPath);
  const chineseUrl = canonicalUrl(chinesePath);
  head.push(["link", { rel: "alternate", hreflang: "en-US", href: englishUrl }]);
  head.push(["link", { rel: "alternate", hreflang: "zh-CN", href: chineseUrl }]);
  head.push(["link", { rel: "alternate", hreflang: "x-default", href: englishUrl }]);

  if (pageData.relativePath === "alternatives/index.md" || pageData.relativePath === "zh/alternatives/index.md") {
    applyAlternativesJsonLd(head, pageData.relativePath.startsWith("zh/"), canonical, title, description);
  }
}

interface AlternativeCatalogEntry {
  apps: Record<string, string[]>;
  title: { en: string; zh: string };
  task: { en: string; zh: string };
}

// Emit CollectionPage + ItemList + SoftwareApplication JSON-LD so search engines
// can associate Wox directly with every replaceable utility category and app name.
function applyAlternativesJsonLd(
  head: Array<[string, Record<string, string>, string?]>,
  isZh: boolean,
  canonical: string,
  title: string,
  description: string,
): void {
  const catalogPath = path.resolve(DOCS_ROOT, ".vitepress/theme/components/alternatives.json");
  const entries = JSON.parse(fs.readFileSync(catalogPath, "utf8")) as AlternativeCatalogEntry[];
  const locale = isZh ? "zh" : "en";
  const woxId = `${SITE}/#wox`;

  const graph = {
    "@context": "https://schema.org",
    "@graph": [
      {
        "@type": "SoftwareApplication",
        "@id": woxId,
        name: "Wox",
        applicationCategory: "UtilitiesApplication",
        operatingSystem: "Windows, macOS, Linux",
        url: `${SITE}/`,
        license: "https://github.com/Wox-launcher/Wox/blob/master/LICENSE",
        offers: {
          "@type": "Offer",
          price: "0",
          priceCurrency: "USD",
        },
      },
      {
        "@type": "CollectionPage",
        name: title,
        description,
        url: canonical,
        inLanguage: isZh ? "zh-CN" : "en-US",
        about: { "@id": woxId },
        mainEntity: {
          "@type": "ItemList",
          numberOfItems: entries.length,
          itemListElement: entries.map((entry, index) => {
            const slug = entry.title.en.toLowerCase().replace(/[^a-z0-9]+/g, "-").replace(/^-|-$/g, "");
            return {
              "@type": "ListItem",
              position: index + 1,
              name: `${entry.title[locale]} (${Object.keys(entry.apps).join(", ")})`,
              description: entry.task[locale],
              url: `${canonical}#${slug}`,
            };
          }),
        },
      },
    ],
  };

  head.push([
    "script",
    { type: "application/ld+json" },
    JSON.stringify(graph).replace(/</g, "\\u003c"),
  ]);
}

function alternateRelativePath(relativePath: string): string | null {
  if (relativePath === "zh/index.md") {
    return "index.md";
  }
  if (relativePath.startsWith("zh/")) {
    return relativePath.slice(3);
  }
  if (relativePath === "index.md") {
    return "zh/index.md";
  }
  return `zh/${relativePath}`;
}

function pageExists(relativePath: string): boolean {
  return fs.existsSync(path.join(DOCS_ROOT, relativePath));
}
