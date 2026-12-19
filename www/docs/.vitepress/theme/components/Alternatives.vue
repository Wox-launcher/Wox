<script setup lang="ts">
import { computed, nextTick, onMounted, reactive, ref, watch } from "vue";
import { useData, withBase } from "vitepress";
import catalog from "./alternatives.json";
import HomeInstall from "./HomeInstall.vue";
import WoxRunQuery from "./WoxRunQuery.vue";

type AlternativeEntry = {
  apps: Record<string, string[]>;
  title: { en: string; zh: string };
  task: { en: string; zh: string };
  detail: { en: string; zh: string };
  query?: string;
  plugin?: string;
  plugins?: { id: string; name: string }[];
  guide?: string;
  image?: string;
};

const entries = catalog as AlternativeEntry[];
const { lang } = useData();
const zh = computed(() => lang.value.startsWith("zh"));
const locale = computed(() => zh.value ? "zh" : "en");
const search = ref("");
const platform = ref("");
const platforms = ["", "Windows", "macOS", "Linux"];
const brokenIcons = reactive(new Set<string>());
const brokenPreviews = reactive(new Set<string>());

function itemKey(item: AlternativeEntry) {
  return item.guide || item.plugin || item.title.en;
}

function itemSlug(item: AlternativeEntry) {
  return item.title.en.toLowerCase().replace(/[^a-z0-9]+/g, "-").replace(/^-|-$/g, "");
}

const openGuides = reactive(new Set<string>(entries[0] ? [itemKey(entries[0])] : []));
let urlReady = false;

function appIcon(name: string) {
  const slug = name.toLowerCase().replace(/[^a-z0-9]+/g, "-").replace(/^-|-$/g, "");
  return withBase(`/images/alternatives/${slug}.webp`);
}

function previewImage(image?: string) {
  if (!image) return "";
  if (/^https?:\/\//.test(image)) return image;
  if (image.startsWith("/")) return withBase(image);
  return withBase(`/images/guide/plugin_${image}`);
}

function syncUrl(hash?: string) {
  if (!urlReady || typeof window === "undefined") return;
  const params = new URLSearchParams();
  const q = search.value.trim();
  if (q) params.set("q", q);
  if (platform.value) params.set("os", platform.value);
  const query = params.toString();
  const nextHash = hash !== undefined ? (hash ? `#${hash}` : "") : window.location.hash;
  const nextUrl = `${window.location.pathname}${query ? `?${query}` : ""}${nextHash}`;
  window.history.replaceState(null, "", nextUrl);
}

function onToggle(item: AlternativeEntry, event: Event) {
  const details = event.target as HTMLDetailsElement | null;
  if (!details) return;
  const key = itemKey(item);
  const slug = itemSlug(item);
  if (details.open) {
    openGuides.add(key);
    syncUrl(slug);
  } else {
    openGuides.delete(key);
    if (typeof window !== "undefined" && window.location.hash === `#${slug}`) {
      syncUrl("");
    }
  }
}

onMounted(async () => {
  const params = new URLSearchParams(window.location.search);
  const q = params.get("q");
  if (q) search.value = q;
  const os = params.get("os");
  if (os) {
    const matchedOs = platforms.find(p => p && p.toLowerCase() === os.toLowerCase());
    if (matchedOs) platform.value = matchedOs;
  }
  const hash = decodeURIComponent(window.location.hash.slice(1)).trim().toLowerCase();
  if (hash) {
    const match = entries.find(entry => itemSlug(entry) === hash);
    if (match) {
      openGuides.add(itemKey(match));
      await nextTick();
      document.getElementById(itemSlug(match))?.scrollIntoView({ block: "start" });
    }
  }
  urlReady = true;
});

// Filter the original apps before grouping them under the same Wox feature.
const results = computed(() => {
  const term = search.value.trim().toLowerCase();
  const exactApp = entries.some(item => Object.keys(item.apps).some(name => name.toLowerCase() === term));
  return entries.flatMap(item => {
    const matchesTask = Object.values(item.title)
      .concat(Object.values(item.task), item.query ? [item.query] : [])
      .some(text => text.toLowerCase().includes(term));
    const apps = Object.entries(item.apps)
      .filter(([name, systems]) => {
        if (platform.value && !systems.includes(platform.value)) return false;
        if (exactApp) return name.toLowerCase() === term;
        return matchesTask || name.toLowerCase().includes(term);
      })
      .map(([name, systems]) => ({ name, systems }));
    return apps.length ? [{ ...item, apps }] : [];
  });
});

watch(results, list => {
  if (list.length === 1) {
    openGuides.add(itemKey(list[0]));
  }
});

watch([search, platform], () => {
  syncUrl();
});
const count = computed(() => results.value.reduce((sum, item) => sum + item.apps.length, 0));
const placeholder = computed(() => zh.value ? "搜索软件或功能，如 Paste、截图" : "Search apps or features");
</script>

<template>
  <main class="wox-home directory">
    <header class="wox-hero">
      <h1>{{ zh ? "一个 Wox，少装几款软件。" : "One Wox. Fewer apps." }}</h1>
      <p class="wox-hero-lede">{{ zh ? "搜一搜常用软件，看看哪些操作能在 Wox 里完成。" : "Find the apps you use and see which everyday tasks you can do in Wox." }}</p>
    </header>

    <div class="tools">
      <label class="search-box">
        <svg class="search-icon" aria-hidden="true" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
          <circle cx="11" cy="11" r="7" />
          <path d="m20 20-3.5-3.5" />
        </svg>
        <input v-model="search" type="search" :placeholder="placeholder" :aria-label="placeholder" />
      </label>
      <div class="filters" role="group" :aria-label="zh ? '原软件支持的平台' : 'Original app platform'">
        <button v-for="os in platforms" :key="os" :aria-pressed="platform === os" @click="platform = os">
          {{ os || (zh ? "全部" : "All") }}
        </button>
      </div>
    </div>
    <div class="meta">
      <span role="status">{{ zh ? `${count} 款软件 · ${results.length} 个场景` : `${count} ${count === 1 ? 'app' : 'apps'} · ${results.length} ${results.length === 1 ? 'task' : 'tasks'}` }}</span>
    </div>

    <details
      v-for="item in results"
      :id="itemSlug(item)"
      :key="itemKey(item)"
      :open="openGuides.has(itemKey(item))"
      @toggle="onToggle(item, $event)"
    >
      <summary>
        <span class="apps">
          <span
            v-for="app in item.apps"
            :key="app.name"
            class="app"
            :title="`${app.name} (${app.systems.join(' / ')})`"
          >
            <img
              v-if="!brokenIcons.has(app.name)"
              :src="appIcon(app.name)"
              alt=""
              width="20"
              height="20"
              loading="lazy"
              decoding="async"
              @error="brokenIcons.add(app.name)"
            />
            <span>{{ app.name }}</span>
          </span>
        </span>
        <span class="arrow" aria-hidden="true">→</span>
        <div class="feature">
          <h2 class="feature-title">{{ item.title[locale] }}</h2>
          <p class="feature-task">{{ item.task[locale] }}</p>
        </div>
        <span class="badge" :class="item.plugin ? 'badge-plugin' : 'badge-builtin'">
          {{ item.plugin ? (zh ? "需安装插件" : "Plugin") : (zh ? "内置" : "Built-in") }}
        </span>
      </summary>
      <div class="preview" :class="{ 'no-image': !item.image || brokenPreviews.has(itemKey(item)) }">
        <div>
          <p>{{ item.detail[locale] }}</p>
          <p class="platforms-note">
            {{ item.apps.map(app => `${app.name} (${app.systems.join(" / ")})`).join(" · ") }}
          </p>
          <WoxRunQuery v-if="item.query" :query="item.query" show="query" />
          <div class="actions">
            <a v-if="item.plugin" class="wox-button" :href="withBase((zh ? '/zh' : '') + '/store/plugins/' + item.plugin + '.html')">{{ zh ? "查看插件" : "View plugin" }}</a>
            <a
              v-for="extra in item.plugins || []"
              :key="extra.id"
              class="wox-button"
              :href="withBase((zh ? '/zh' : '') + '/store/plugins/' + extra.id + '.html')"
            >{{ extra.name }}</a>
            <a v-if="item.guide" class="wox-button" :href="withBase((zh ? '/zh' : '') + item.guide + '.html')">{{ zh ? "使用指南" : "Read guide" }}</a>
          </div>
        </div>
        <a v-if="item.image && !brokenPreviews.has(itemKey(item))" :href="previewImage(item.image)">
          <img
            loading="lazy"
            :src="previewImage(item.image)"
            :alt="'Wox · ' + item.title[locale]"
            @error="brokenPreviews.add(itemKey(item))"
          />
        </a>
      </div>
    </details>
    <div v-if="!count" class="empty">
      <p>{{ zh ? "没有匹配的软件或功能。" : "No matching apps or features." }}</p>
      <button class="wox-button" @click="search = ''; platform = ''">{{ zh ? "清除筛选" : "Clear filters" }}</button>
    </div>
    <section class="wox-section wox-closing cta">
      <h2>{{ zh ? "用一个 Wox，替代桌面上的一堆小工具。" : "Replace a drawer of utilities with Wox." }}</h2>
      <p>{{ zh ? "免费、开源，支持 Windows、macOS 和 Linux。" : "Free and open source for Windows, macOS, and Linux." }}</p>
      <HomeInstall>
        <a class="wox-button" :href="withBase(zh ? '/zh/store/plugins.html' : '/store/plugins.html')">
          {{ zh ? "浏览插件商店" : "Browse Plugin Store" }}
        </a>
      </HomeInstall>
    </section>
  </main>
</template>

<style scoped>
.directory {
  max-width: 1000px;
  padding-bottom: 72px;
}
h1, .wox-hero-lede {
  text-wrap: balance;
}
.tools, .filters, .meta {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
}
.tools {
  margin: 44px 0 16px;
}
.search-box, .filters {
  border: 1px solid var(--wox-home-border);
  border-radius: 12px;
  font-size: 14px;
}
.search-box {
  display: flex;
  align-items: center;
  gap: 10px;
  min-width: 0;
  flex: 1;
  padding: 0 14px;
  background: var(--wox-home-panel);
  transition: border-color 0.15s ease;
}
.search-box:focus-within {
  border-color: var(--vp-c-text-1);
}
.search-box:has(input:focus-visible) {
  outline: 2px solid var(--vp-c-text-1);
  outline-offset: 2px;
}
.search-icon {
  width: 16px;
  height: 16px;
  flex: 0 0 auto;
  color: var(--vp-c-text-3);
}
.search-box input {
  min-width: 0;
  flex: 1;
  padding: 10px 0;
  border: 0;
  background: transparent;
  font-size: 14px;
  line-height: 24px;
  color: inherit;
  outline: none;
}
.search-box input:focus-visible {
  outline: none;
}
.filters {
  gap: 2px;
  padding: 4px;
  background: var(--vp-c-bg-soft);
}
.filters button {
  padding: 6px 14px;
  border-radius: 8px;
  line-height: 24px;
}
.filters button:hover {
  background: var(--vp-c-brand-soft);
}
.filters button[aria-pressed=true] {
  background: var(--vp-c-text-1);
  color: var(--vp-c-bg);
}
.directory :focus-visible {
  outline: 2px solid var(--vp-c-text-1);
  outline-offset: 2px;
}
.meta, .badge {
  font-size: 13px;
  color: var(--vp-c-text-2);
}
.meta {
  padding-bottom: 12px;
  border-bottom: 1px solid var(--wox-home-border);
}
details {
  scroll-margin-top: calc(var(--vp-nav-height, 64px) + 16px);
  border-bottom: 1px solid var(--wox-home-border);
  transition: background 0.15s ease, border-color 0.15s ease;
}
details[open] {
  margin-block: 8px;
  border: 1px solid var(--wox-home-border);
  border-radius: 12px;
  background: var(--vp-c-bg-alt);
}
summary {
  display: grid;
  grid-template-columns: minmax(0, 34%) auto 1fr auto auto;
  align-items: center;
  gap: 20px;
  padding: 20px 12px;
  border-radius: 10px;
  cursor: pointer;
  list-style: none;
  transition: background 0.15s ease;
}
.apps {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px 14px;
}
.app {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  font-weight: 600;
  line-height: 1.3;
}
.app img {
  width: 20px;
  height: 20px;
  border-radius: 5px;
  flex: 0 0 auto;
  object-fit: contain;
  box-shadow: 0 0 0 1px rgba(0, 0, 0, 0.08);
}
:global(.dark) .app img {
  background: rgba(255, 255, 255, 0.08);
  box-shadow: 0 0 0 1px rgba(255, 255, 255, 0.14);
}
summary::-webkit-details-marker {
  display: none;
}
summary:hover {
  background: var(--vp-c-bg-alt);
}
details[open] summary:hover {
  background: transparent;
}
summary::after {
  content: "";
  width: 8px;
  height: 8px;
  margin-top: -3px;
  border: solid currentColor;
  border-width: 0 1.5px 1.5px 0;
  color: var(--vp-c-text-3);
  transform: rotate(45deg);
  transition: transform 0.2s ease, margin-top 0.2s ease;
}
details[open] summary::after {
  margin-top: 3px;
  transform: rotate(225deg);
}
.feature-title {
  margin: 0;
  padding: 0;
  border: 0;
  font-size: 16px;
  font-weight: 700;
  line-height: 1.4;
  letter-spacing: normal;
}
.feature-task, .arrow {
  display: block;
  margin: 0;
  color: var(--vp-c-text-2);
  font-size: 14px;
}
.badge {
  padding: 2px 10px;
  border-radius: 999px;
  font-size: 12px;
  font-weight: 500;
  white-space: nowrap;
}
.badge-builtin {
  color: var(--wox-wasm-accent);
  background: var(--wox-wasm-accent-bg);
  border: 1px solid var(--wox-wasm-accent-border);
}
.badge-plugin {
  color: var(--vp-c-text-2);
  background: var(--vp-c-bg-soft);
  border: 1px solid var(--wox-home-border);
}
.preview {
  display: grid;
  grid-template-columns: 1fr 1fr;
  align-items: center;
  gap: 32px;
  padding: 4px 12px 24px;
}
.preview.no-image {
  grid-template-columns: 1fr;
}
.platforms-note {
  margin: 10px 0 0;
  font-size: 12px;
  color: var(--vp-c-text-3);
}
.preview img {
  max-height: 320px;
  margin: auto;
  border-radius: 10px;
}
.actions {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}
.empty {
  text-align: center;
  margin-top: 32px;
}
.cta {
  margin-top: 64px;
}
@media (max-width: 760px) {
  .wox-hero h1 {
    font-size: clamp(28px, 7.5vw, 36px);
  }
  .tools, .meta {
    align-items: stretch;
    flex-direction: column;
    gap: 8px;
  }
  .search-box {
    flex: auto;
  }
  .search-box input {
    font-size: 16px;
  }
  .filters button {
    flex: 1;
    padding-inline: 4px;
  }
  summary {
    grid-template-columns: 1fr auto auto;
    padding: 18px 4px;
    gap: 8px 12px;
  }
  .apps {
    gap: 6px 12px;
  }
  .arrow {
    display: none;
  }
  .feature {
    grid-area: 2 / 1 / 3 / -1;
    font-size: 14px;
  }
  .feature-title {
    font-size: 14px;
  }
  .preview {
    grid-template-columns: 1fr;
    padding-inline: 4px;
    gap: 20px;
  }
}
</style>
