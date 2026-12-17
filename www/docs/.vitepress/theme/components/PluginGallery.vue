<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from "vue";
import { useData, withBase } from "vitepress";
import {
  filterStorePlugins,
  formatPluginRuntime,
  getPluginRuntimeKeys,
  hasWidgets,
  isWasmPlugin,
  matchesPluginQuery,
  normalizePluginRuntime,
  sortStorePlugins,
} from "./pluginSort.mjs";
import { englishPluginName, useStorePlugins, localizePlugin, pluginDetailPath, type LocalizedStorePluginManifest } from "./pluginStore";
import WasmShieldIcon from "./WasmShieldIcon.vue";

const searchQuery = ref("");
const selectedRuntime = ref("all");
const widgetsOnly = ref(false);
const sortOrder = ref("recommended");
const sortMenu = ref<HTMLDetailsElement | null>(null);
const sortTrigger = ref<HTMLElement | null>(null);
const brokenIconIds = ref<Record<string, boolean>>({});
const { lang } = useData();

const uiText = computed(() => {
  const normalizedLang = (lang.value || "").toLowerCase();

  if (normalizedLang.startsWith("zh")) {
    return {
      searchPlaceholder: "搜索插件...",
      by: "作者",
      install: "安装",
      source: "官网",
      empty: "没有找到匹配的插件。",
      resetFilters: "重置筛选",
      sort: "排序方式",
      recommendedSort: "推荐排序",
      recommendedSortHint: "WASM 优先",
      nameSort: "名称",
      updatedSort: "更新时间",
      starsSort: "Star 数量",
      stars: "GitHub star 数量",
      downloadsSort: "下载量",
      downloads: "下载量",
      runtimeFilter: "按运行时筛选",
      allRuntimes: "全部",
      widgetsFilter: "小组件",
      widgetsFilterAria: "仅显示支持小组件的插件",
      widgetsTag: "小组件",
      recommendedTag: "推荐",
      runtimeTooltips: {
        wasm: {
          title: "WebAssembly 沙箱",
          description: "运行在隔离的 WebAssembly 沙箱中，默认无文件和网络权限，无需安装 Node.js 或 Python。",
        },
        nodejs: {
          title: "Node.js 插件",
          description: "基于本地 Node.js 运行时执行，具备常规系统权限，需要本机已安装 Node.js。",
        },
        python: {
          title: "Python 插件",
          description: "基于本地 Python 运行时执行，具备常规系统权限，需要本机已安装 Python。",
        },
        script: {
          title: "脚本插件",
          description: "单文件脚本插件，触发时直接通过本地解释器按需执行。",
        },
      } as Record<string, { title: string; description: string }>,
      runtimeTooltipFallback: (label: string) => ({
        title: `${label} 运行时`,
        description: `基于 ${label} 插件运行时执行。`,
      }),
      widgetsTooltipTitle: "首页小组件",
      widgetsTooltipDesc: "提供可固定到 Wox 首页的小组件。",
      widgetsTooltipIncludes: "包含：",
      widgetsListSeparator: "、",
    };
  }

  return {
    searchPlaceholder: "Search plugins...",
    by: "by",
    install: "Install",
    source: "Website",
    empty: "No plugins match your search.",
    resetFilters: "Reset filters",
    sort: "Sort by",
    recommendedSort: "Recommended",
    recommendedSortHint: "WASM first",
    nameSort: "Name",
    updatedSort: "Recently updated",
    starsSort: "Stars",
    stars: "GitHub stars",
    downloadsSort: "Downloads",
    downloads: "Downloads",
    runtimeFilter: "Filter by runtime",
    allRuntimes: "All",
    widgetsFilter: "Widgets",
    widgetsFilterAria: "Show only plugins with widgets",
    widgetsTag: "Widgets",
    recommendedTag: "Recommended",
    runtimeTooltips: {
      wasm: {
        title: "WebAssembly Sandbox",
        description: "Runs in an isolated WebAssembly sandbox with zero default file or network access — no Node.js or Python needed.",
      },
      nodejs: {
        title: "Node.js Plugin",
        description: "Runs on the local Node.js runtime with standard system access and requires Node.js installed.",
      },
      python: {
        title: "Python Plugin",
        description: "Runs on the local Python runtime with standard system access and requires Python installed.",
      },
      script: {
        title: "Script Plugin",
        description: "Single-file script executed directly on demand using its local interpreter.",
      },
    } as Record<string, { title: string; description: string }>,
    runtimeTooltipFallback: (label: string) => ({
      title: `${label} Runtime`,
      description: `Runs using the ${label} plugin runtime.`,
    }),
    widgetsTooltipTitle: "Homepage Widgets",
    widgetsTooltipDesc: "Provides widgets you can pin to the Wox homepage.",
    widgetsTooltipIncludes: "Includes: ",
    widgetsListSeparator: ", ",
  };
});

const sortOptions = computed(() => [
  { value: "recommended", label: uiText.value.recommendedSort, hint: uiText.value.recommendedSortHint },
  { value: "downloads", label: uiText.value.downloadsSort, hint: "" },
  { value: "stars", label: uiText.value.starsSort, hint: "" },
  { value: "updated", label: uiText.value.updatedSort, hint: "" },
  { value: "name", label: uiText.value.nameSort, hint: "" },
]);
const selectedSortLabel = computed(() => sortOptions.value.find((option) => option.value === sortOrder.value)?.label || uiText.value.recommendedSort);

function closeSortMenu(restoreFocus = false) {
  if (sortMenu.value) sortMenu.value.open = false;
  if (restoreFocus) sortTrigger.value?.focus();
}

function onSortOptionClick(event: MouseEvent) {
  if (event.detail > 0) closeSortMenu(true);
}

function dismissSortMenu(event: PointerEvent) {
  if (event.target instanceof Node && !sortMenu.value?.contains(event.target)) closeSortMenu();
}

function onSortFocusOut(event: FocusEvent) {
  if (event.relatedTarget instanceof Node && !sortMenu.value?.contains(event.relatedTarget)) closeSortMenu();
}

const storePlugins = useStorePlugins();
const plugins = computed(() => storePlugins.value.map((plugin) => localizePlugin(plugin, lang.value)));

const availableRuntimeKeys = computed(() => getPluginRuntimeKeys(plugins.value));

const queryMatchedPlugins = computed(() => {
  return plugins.value.filter((plugin) => matchesPluginQuery(plugin, searchQuery.value, lang.value));
});

const runtimeCountBase = computed(() => {
  return widgetsOnly.value ? queryMatchedPlugins.value.filter((plugin) => hasWidgets(plugin)) : queryMatchedPlugins.value;
});

const runtimeOptions = computed(() => {
  const counts = new Map<string, number>();
  for (const plugin of runtimeCountBase.value) {
    const key = normalizePluginRuntime(plugin.Runtime);
    if (key) counts.set(key, (counts.get(key) || 0) + 1);
  }

  return [
    {
      value: "all",
      label: uiText.value.allRuntimes,
      count: runtimeCountBase.value.length,
      isWasm: false,
    },
    ...availableRuntimeKeys.value.map((runtimeKey) => ({
      value: runtimeKey,
      label: formatPluginRuntime(runtimeKey, lang.value),
      count: counts.get(runtimeKey) || 0,
      isWasm: runtimeKey === "wasm",
    })),
  ];
});

const widgetCount = computed(() => {
  return filterStorePlugins(queryMatchedPlugins.value, {
    runtime: selectedRuntime.value,
    widgetsOnly: true,
    lang: lang.value,
  }).length;
});

const filteredPlugins = computed(() => {
  const matching = filterStorePlugins(plugins.value, {
    query: searchQuery.value,
    runtime: selectedRuntime.value,
    widgetsOnly: widgetsOnly.value,
    lang: lang.value,
  });
  return sortStorePlugins(matching, sortOrder.value, lang.value);
});

const hasActiveFilters = computed(() => selectedRuntime.value !== "all" || widgetsOnly.value || searchQuery.value.trim().length > 0);

function syncFiltersToUrl() {
  if (typeof window === "undefined") return;
  const url = new URL(window.location.href);
  if (selectedRuntime.value === "all") {
    url.searchParams.delete("runtime");
  } else {
    url.searchParams.set("runtime", selectedRuntime.value);
  }
  if (widgetsOnly.value) {
    url.searchParams.set("widgets", "1");
  } else {
    url.searchParams.delete("widgets");
  }
  window.history.replaceState(window.history.state, "", url.toString());
}

function selectRuntime(runtime: string) {
  const normalized = normalizePluginRuntime(runtime) || "all";
  selectedRuntime.value = normalized;
  syncFiltersToUrl();
}

function toggleWidgetsFilter() {
  widgetsOnly.value = !widgetsOnly.value;
  syncFiltersToUrl();
}

function resetFilters() {
  searchQuery.value = "";
  selectedRuntime.value = "all";
  widgetsOnly.value = false;
  syncFiltersToUrl();
}

function syncFiltersFromUrl() {
  if (typeof window === "undefined") return;
  const params = new URLSearchParams(window.location.search);
  const requested = normalizePluginRuntime(params.get("runtime"));
  if (requested && availableRuntimeKeys.value.includes(requested)) {
    selectedRuntime.value = requested;
  }
  const requestedWidgets = (params.get("widgets") || "").trim().toLowerCase();
  widgetsOnly.value = requestedWidgets === "1" || requestedWidgets === "true";
}

onMounted(() => {
  syncFiltersFromUrl();
  document.addEventListener("pointerdown", dismissSortMenu);
});
onUnmounted(() => document.removeEventListener("pointerdown", dismissSortMenu));

function markIconBroken(pluginId: string) {
  brokenIconIds.value = { ...brokenIconIds.value, [pluginId]: true };
}

function pluginDetailHref(pluginId: string) {
  return withBase(pluginDetailPath(pluginId, lang.value));
}

function installHref(plugin: LocalizedStorePluginManifest) {
  return `wox://query?q=${encodeURIComponent(`wpm install ${englishPluginName(plugin)}`)}`;
}

function runtimeTooltip(runtime: string | undefined) {
  const normalized = normalizePluginRuntime(runtime);
  return uiText.value.runtimeTooltips[normalized] || uiText.value.runtimeTooltipFallback(formatPluginRuntime(runtime, lang.value));
}

function widgetTooltipSummary(plugin: LocalizedStorePluginManifest) {
  const names = (plugin.LocalizedWidgets || []).map((widget) => widget.Name).filter(Boolean);
  return names.join(uiText.value.widgetsListSeparator);
}
</script>

<template>
  <div class="gallery-container">
    <div class="search-bar">
      <input v-model="searchQuery" type="search" :placeholder="uiText.searchPlaceholder" :aria-label="uiText.searchPlaceholder" class="search-input" />
      <details ref="sortMenu" class="sort-menu" @keydown.esc.stop.prevent="closeSortMenu(true)" @focusout="onSortFocusOut">
        <summary ref="sortTrigger" class="sort-trigger">
          <svg class="sort-icon" viewBox="0 0 20 20" fill="none" aria-hidden="true"><path d="M3 5h14M3 10h9M3 15h5" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" /></svg>
          <span class="sr-only">{{ uiText.sort }}: </span>
          <span class="sort-value">{{ selectedSortLabel }}</span>
          <svg class="sort-chevron" viewBox="0 0 16 16" fill="none" aria-hidden="true"><path d="m4 6 4 4 4-4" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round" /></svg>
        </summary>
        <fieldset class="sort-options">
          <legend class="sr-only">{{ uiText.sort }}</legend>
          <span class="sort-heading" aria-hidden="true">{{ uiText.sort }}</span>
          <label v-for="option in sortOptions" :key="option.value" class="sort-option" :class="{ selected: sortOrder === option.value }">
            <input v-model="sortOrder" type="radio" name="plugin-sort" :value="option.value" :aria-label="option.label" @click="onSortOptionClick" @keyup.space="closeSortMenu(true)" @keydown.enter.prevent="closeSortMenu(true)" />
            <span class="sort-option-label">
              <span>{{ option.label }}</span>
              <span v-if="option.hint" class="sort-option-hint">{{ option.hint }}</span>
            </span>
            <svg v-if="sortOrder === option.value" class="sort-check" viewBox="0 0 16 16" fill="none" aria-hidden="true"><path d="m3.5 8 3 3 6-6" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" /></svg>
          </label>
        </fieldset>
      </details>
    </div>

    <div class="runtime-filter-bar" role="group" :aria-label="uiText.runtimeFilter">
      <button
        v-for="option in runtimeOptions"
        :key="option.value"
        type="button"
        class="runtime-pill"
        :class="{ active: selectedRuntime === option.value, 'runtime-pill-wasm': option.isWasm }"
        :aria-pressed="selectedRuntime === option.value"
        :title="option.value !== 'all' ? runtimeTooltip(option.value).description : undefined"
        @click="selectRuntime(option.value)"
      >
        <WasmShieldIcon v-if="option.isWasm" :size="15" />
        <span>{{ option.label }}</span>
        <span v-if="option.isWasm" class="runtime-pill-badge">{{ uiText.recommendedTag }}</span>
        <span class="runtime-pill-count">{{ option.count }}</span>
      </button>

      <span class="filter-divider" aria-hidden="true"></span>

      <button
        type="button"
        class="runtime-pill widget-filter-pill"
        :class="{ active: widgetsOnly }"
        :aria-pressed="widgetsOnly"
        :aria-label="uiText.widgetsFilterAria"
        :title="uiText.widgetsTooltipDesc"
        @click="toggleWidgetsFilter"
      >
        <svg class="widget-pill-icon" viewBox="0 0 24 24" fill="none" aria-hidden="true">
          <rect x="3" y="3" width="8" height="10" rx="2" fill="currentColor" />
          <rect x="13" y="3" width="8" height="6" rx="2" fill="currentColor" opacity="0.65" />
          <rect x="13" y="11" width="8" height="10" rx="2" fill="currentColor" />
          <rect x="3" y="15" width="8" height="6" rx="2" fill="currentColor" opacity="0.65" />
        </svg>
        <span>{{ uiText.widgetsFilter }}</span>
        <span class="runtime-pill-count">{{ widgetCount }}</span>
      </button>

      <button
        v-if="hasActiveFilters"
        type="button"
        class="filter-reset-btn"
        @click="resetFilters"
      >
        <svg class="filter-reset-icon" viewBox="0 0 16 16" fill="none" aria-hidden="true">
          <path d="M3.5 6.5A5 5 0 1 1 4.4 11.2M3.5 3.5v3h3" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round" />
        </svg>
        <span>{{ uiText.resetFilters }}</span>
      </button>
    </div>

    <div v-if="filteredPlugins.length" class="grid">
      <article
        v-for="plugin in filteredPlugins"
        :key="plugin.Id"
        class="card"
        :class="{ 'card-wasm': isWasmPlugin(plugin) }"
        tabindex="0"
        @keydown.enter="() => (window.location.href = pluginDetailHref(plugin.Id))"
      >
        <a :href="pluginDetailHref(plugin.Id)" class="card-link" :aria-label="plugin.LocalizedName"></a>

        <div class="card-header">
          <img
            v-if="plugin.IconUrl && !brokenIconIds[plugin.Id]"
            :src="plugin.IconUrl"
            class="icon"
            alt="plugin icon"
            @error="markIconBroken(plugin.Id)"
          />
          <div v-else class="icon-placeholder">{{ plugin.IconEmoji || "🧩" }}</div>

          <div class="title-area">
            <div class="name-row">
              <h3 class="name">{{ plugin.LocalizedName }}</h3>
            </div>
            <div class="author-row">
              <span class="author">{{ uiText.by }} {{ plugin.Author }}</span>
            </div>
            <div v-if="plugin.Runtime || hasWidgets(plugin)" class="tag-row">
              <span
                v-if="plugin.Runtime"
                class="runtime-tag"
                :class="{ 'runtime-tag-wasm': isWasmPlugin(plugin) }"
                tabindex="0"
                :aria-label="`${runtimeTooltip(plugin.Runtime).title}: ${runtimeTooltip(plugin.Runtime).description}`"
                @click.stop
              >
                <WasmShieldIcon v-if="isWasmPlugin(plugin)" :size="12" />
                <span>{{ formatPluginRuntime(plugin.Runtime, lang) }}</span>
                <span class="tag-tooltip" role="tooltip">
                  <strong>{{ runtimeTooltip(plugin.Runtime).title }}</strong>
                  <span>{{ runtimeTooltip(plugin.Runtime).description }}</span>
                </span>
              </span>
              <span
                v-if="hasWidgets(plugin)"
                class="widget-tag"
                tabindex="0"
                :aria-label="`${uiText.widgetsTooltipTitle}: ${uiText.widgetsTooltipDesc}`"
                @click.stop
              >
                <svg class="widget-tag-icon" viewBox="0 0 24 24" fill="none" aria-hidden="true">
                  <rect x="3" y="3" width="8" height="10" rx="2" fill="currentColor" />
                  <rect x="13" y="3" width="8" height="6" rx="2" fill="currentColor" opacity="0.65" />
                  <rect x="13" y="11" width="8" height="10" rx="2" fill="currentColor" />
                  <rect x="3" y="15" width="8" height="6" rx="2" fill="currentColor" opacity="0.65" />
                </svg>
                <span>{{ uiText.widgetsTag }}</span>
                <span class="tag-tooltip tag-tooltip-widget" role="tooltip">
                  <strong>{{ uiText.widgetsTooltipTitle }}</strong>
                  <span>{{ uiText.widgetsTooltipDesc }}</span>
                  <span v-if="widgetTooltipSummary(plugin)" class="tag-tooltip-meta">{{ uiText.widgetsTooltipIncludes }}{{ widgetTooltipSummary(plugin) }}</span>
                </span>
              </span>
            </div>
          </div>
        </div>

        <p class="description">{{ plugin.LocalizedDescription }}</p>

        <div class="footer">
          <div class="card-meta">
            <span class="version">v{{ plugin.Version }}</span>
            <span v-if="plugin.StarCount !== undefined" class="stars" :aria-label="`${uiText.stars}: ${plugin.StarCount}`"><span aria-hidden="true">★</span> {{ plugin.StarCount.toLocaleString("en-US") }}</span>
            <span v-if="plugin.DownloadCount !== undefined" class="downloads" :aria-label="`${uiText.downloads}: ${plugin.DownloadCount}`" :title="uiText.downloads"><span aria-hidden="true">↓</span> {{ plugin.DownloadCount.toLocaleString("en-US") }}</span>
          </div>

          <div class="actions">
            <a v-if="plugin.Website" :href="plugin.Website" class="secondary-btn" target="_blank" rel="noreferrer" @click.stop>
              {{ uiText.source }}
            </a>
            <a :href="installHref(plugin)" class="primary-btn" @click.stop>{{ uiText.install }}</a>
          </div>
        </div>
      </article>
    </div>

    <div v-else class="empty-state">
      <p>{{ uiText.empty }}</p>
      <button v-if="hasActiveFilters" type="button" class="reset-btn" @click="resetFilters">
        {{ uiText.resetFilters }}
      </button>
    </div>
  </div>
</template>

<style scoped>
.gallery-container {
  margin-top: 20px;
}

.runtime-pill:focus-visible,
.filter-reset-btn:focus-visible,
.reset-btn:focus-visible {
  outline: 2px solid var(--vp-c-brand-1);
  outline-offset: 2px;
}

.search-bar {
  display: flex;
  gap: 12px;
  margin-bottom: 14px;
}

.runtime-filter-bar {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
  margin-bottom: 22px;
}

.runtime-pill {
  display: inline-flex;
  align-items: center;
  gap: 7px;
  min-height: 36px;
  padding: 0 13px;
  border: 1px solid var(--vp-c-divider);
  border-radius: 999px;
  background: var(--vp-c-bg-soft);
  color: var(--vp-c-text-2);
  font-size: 13px;
  font-weight: 600;
  cursor: pointer;
  transition:
    border-color 0.18s,
    background-color 0.18s,
    color 0.18s,
    transform 0.18s;
}

.runtime-pill:hover {
  border-color: color-mix(in srgb, var(--vp-c-brand-1) 45%, var(--vp-c-divider));
  color: var(--vp-c-text-1);
}

.runtime-pill.active {
  border-color: var(--vp-c-brand-1);
  background: var(--vp-c-brand-1);
  color: var(--vp-c-bg);
}

.runtime-pill-wasm {
  border-color: color-mix(in srgb, #22c55e 38%, var(--vp-c-divider));
  background: color-mix(in srgb, #22c55e 9%, var(--vp-c-bg-soft));
  color: var(--vp-c-text-1);
}

.runtime-pill-wasm:hover {
  border-color: color-mix(in srgb, #22c55e 65%, var(--vp-c-divider));
  background: color-mix(in srgb, #22c55e 15%, var(--vp-c-bg-soft));
}

.runtime-pill-wasm.active {
  border-color: #16a34a;
  background: #16a34a;
  color: #ffffff;
}

.runtime-pill-badge {
  display: inline-flex;
  align-items: center;
  padding: 2px 7px;
  border-radius: 999px;
  background: var(--wox-wasm-accent-bg);
  color: var(--wox-wasm-accent);
  font-size: 11px;
  font-weight: 700;
  line-height: 1.2;
}

.runtime-pill-wasm.active .runtime-pill-badge {
  background: rgba(255, 255, 255, 0.22);
  color: #ffffff;
}

.runtime-pill-count {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  min-width: 20px;
  padding: 1px 6px;
  border-radius: 999px;
  background: color-mix(in srgb, var(--vp-c-text-1) 8%, transparent);
  font-size: 12px;
  font-weight: 600;
  line-height: 1.3;
}

.runtime-pill.active .runtime-pill-count {
  background: color-mix(in srgb, var(--vp-c-bg) 20%, transparent);
}

.runtime-pill-wasm.active .runtime-pill-count {
  background: rgba(255, 255, 255, 0.22);
  color: #ffffff;
}

.filter-divider {
  width: 1px;
  height: 20px;
  margin: 0 2px;
  background: var(--vp-c-divider);
}

.widget-filter-pill {
  border-color: color-mix(in srgb, #4f7cff 38%, var(--vp-c-divider));
  background: color-mix(in srgb, #4f7cff 8%, var(--vp-c-bg-soft));
  color: var(--vp-c-text-1);
}

.widget-filter-pill:hover {
  border-color: color-mix(in srgb, #4f7cff 65%, var(--vp-c-divider));
  background: color-mix(in srgb, #4f7cff 14%, var(--vp-c-bg-soft));
}

.widget-filter-pill.active {
  border-color: #4f7cff;
  background: #4f7cff;
  color: #ffffff;
}

.widget-filter-pill.active .runtime-pill-count {
  background: rgba(255, 255, 255, 0.22);
  color: #ffffff;
}

.widget-pill-icon {
  width: 14px;
  height: 14px;
  flex-shrink: 0;
  color: #4f7cff;
}

.widget-filter-pill.active .widget-pill-icon {
  color: #ffffff;
}

.filter-reset-btn {
  margin-left: auto;
  display: inline-flex;
  align-items: center;
  gap: 6px;
  min-height: 36px;
  padding: 0 12px;
  border: 1px solid transparent;
  border-radius: 999px;
  background: transparent;
  color: var(--vp-c-text-2);
  font-size: 13px;
  font-weight: 600;
  cursor: pointer;
  transition:
    border-color 0.18s,
    background-color 0.18s,
    color 0.18s;
}

.filter-reset-btn:hover {
  border-color: var(--vp-c-divider);
  background: var(--vp-c-bg-soft);
  color: var(--vp-c-text-1);
}

.filter-reset-icon {
  width: 14px;
  height: 14px;
  flex-shrink: 0;
}

.sort-menu {
  position: relative;
  z-index: 4;
  flex: 0 0 224px;
  min-width: 0;
}

.sort-trigger {
  display: flex;
  align-items: center;
  gap: 10px;
  min-height: 100%;
  margin: 0;
  padding: 14px 16px;
  border: 1px solid var(--vp-c-divider);
  border-radius: 14px;
  background: linear-gradient(180deg, rgba(255, 255, 255, 0.04), transparent), var(--vp-c-bg-alt);
  color: var(--vp-c-text-1);
  cursor: pointer;
  font-size: 14px;
  font-weight: 600;
  list-style: none;
  transition: border-color 0.2s, box-shadow 0.2s;
}

.sort-trigger::-webkit-details-marker {
  display: none;
}

.sort-trigger:hover,
.sort-menu[open] .sort-trigger {
  border-color: color-mix(in srgb, var(--vp-c-brand-1) 45%, var(--vp-c-divider));
}

.sort-trigger:focus-visible {
  outline: 2px solid var(--vp-c-brand-1);
  outline-offset: 2px;
}

.sort-icon,
.sort-chevron,
.sort-check {
  flex: none;
  width: 16px;
  height: 16px;
}

.sort-icon,
.sort-chevron {
  color: var(--vp-c-text-2);
}

.sort-value {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.sort-menu[open] .sort-chevron {
  transform: rotate(180deg);
}

.sort-options {
  position: absolute;
  top: calc(100% + 8px);
  right: 0;
  width: max(100%, 260px);
  margin: 0;
  padding: 8px;
  border: 1px solid var(--vp-c-divider);
  border-radius: 16px;
  background: var(--vp-c-bg-soft);
  box-shadow: 0 16px 40px rgba(0, 0, 0, 0.2);
}

.sort-heading {
  display: block;
  padding: 7px 10px 6px;
  color: var(--vp-c-text-3);
  font-size: 11px;
  font-weight: 700;
  letter-spacing: 0.05em;
  text-transform: uppercase;
}

.sort-option {
  position: relative;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  min-height: 42px;
  padding: 0 10px;
  border-radius: 10px;
  color: var(--vp-c-text-2);
  cursor: pointer;
  font-size: 14px;
  font-weight: 500;
}

.sort-option-label {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
}

.sort-option-hint {
  display: inline-flex;
  align-items: center;
  padding: 2px 6px;
  border-radius: 999px;
  background: var(--wox-wasm-accent-bg);
  color: var(--wox-wasm-accent);
  font-size: 11px;
  font-weight: 700;
  line-height: 1.2;
  white-space: nowrap;
  flex-shrink: 0;
}

.sort-option:hover {
  background: var(--vp-c-bg-mute);
  color: var(--vp-c-text-1);
}

.sort-option.selected {
  background: color-mix(in srgb, var(--vp-c-brand-1) 12%, var(--vp-c-bg-mute));
  color: var(--vp-c-text-1);
}

.sort-option:focus-within {
  outline: 2px solid var(--vp-c-brand-1);
  outline-offset: -2px;
}

.sort-option input,
.sr-only {
  position: absolute;
  width: 1px;
  height: 1px;
  padding: 0;
  overflow: hidden;
  clip-path: inset(50%);
  white-space: nowrap;
}

.sort-check {
  color: var(--vp-c-brand-1);
}

@media (max-width: 640px) {
  .search-bar {
    flex-wrap: wrap;
  }

  .sort-menu {
    flex: 1 0 100%;
  }

  .sort-trigger {
    min-height: 48px;
  }

  .sort-options {
    left: 0;
    right: auto;
    width: 100%;
  }
}

.search-input {
  flex: 1;
  min-width: 0;
  width: 100%;
  padding: 14px 16px;
  border: 1px solid var(--vp-c-divider);
  border-radius: 14px;
  background: linear-gradient(180deg, rgba(255, 255, 255, 0.04), transparent), var(--vp-c-bg-alt);
  color: var(--vp-c-text-1);
  font-size: 16px;
  transition:
    border-color 0.2s,
    box-shadow 0.2s;
}

.search-input:focus {
  border-color: var(--vp-c-brand-1);
  outline: none;
  box-shadow: 0 0 0 4px color-mix(in srgb, var(--vp-c-brand-1) 18%, transparent);
}

.grid {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 20px;
}

@media (max-width: 1024px) {
  .grid {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}

@media (max-width: 640px) {
  .grid {
    grid-template-columns: 1fr;
  }
}

.card {
  position: relative;
  display: flex;
  flex-direction: column;
  min-height: 280px;
  padding: 22px;
  border: 1px solid color-mix(in srgb, var(--vp-c-divider) 84%, white 16%);
  border-radius: 22px;
  background:
    radial-gradient(circle at top right, rgba(100, 108, 255, 0.12), transparent 34%), linear-gradient(180deg, rgba(255, 255, 255, 0.04), transparent 32%), var(--vp-c-bg-soft);
  cursor: pointer;
  transition:
    transform 0.2s,
    border-color 0.2s,
    box-shadow 0.2s;
}

.card-wasm {
  border-color: color-mix(in srgb, #22c55e 26%, var(--vp-c-divider));
  background:
    radial-gradient(circle at top right, rgba(34, 197, 94, 0.14), transparent 38%),
    linear-gradient(180deg, rgba(255, 255, 255, 0.04), transparent 32%),
    var(--vp-c-bg-soft);
}

.card:hover,
.card:focus-within {
  z-index: 12;
}

.card:hover {
  transform: translateY(-3px);
  border-color: color-mix(in srgb, var(--vp-c-brand-1) 45%, var(--vp-c-divider));
  box-shadow: 0 18px 34px rgba(15, 23, 42, 0.1);
}

.card-wasm:hover {
  border-color: color-mix(in srgb, #22c55e 52%, var(--vp-c-divider));
}

.card-link {
  position: absolute;
  inset: 0;
  z-index: 2;
  border-radius: inherit;
}

.card:focus-visible {
  outline: 2px solid var(--vp-c-brand-1);
  outline-offset: 3px;
}

.actions,
.actions a {
  position: relative;
  z-index: 3;
}

.card-header {
  display: flex;
  align-items: center;
  margin-bottom: 14px;
}

.icon,
.icon-placeholder {
  width: 56px;
  height: 56px;
  border-radius: 16px;
  margin-right: 14px;
  flex-shrink: 0;
}

.icon {
  object-fit: cover;
  box-shadow: 0 12px 24px rgba(15, 23, 42, 0.14);
}

.icon-placeholder {
  display: flex;
  align-items: center;
  justify-content: center;
  background: color-mix(in srgb, var(--vp-c-brand-1) 22%, var(--vp-c-bg-mute));
  font-size: 28px;
}

.title-area {
  flex: 1;
  min-width: 0;
}

.name-row {
  display: flex;
  align-items: center;
  gap: 7px;
  min-width: 0;
}

.name {
  margin: 0;
  color: var(--vp-c-text-1);
  font-size: 19px;
  font-weight: 700;
  line-height: 1.2;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.author-row {
  margin-top: 4px;
  min-width: 0;
}

.author {
  display: block;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  color: var(--vp-c-text-2);
  font-size: 13px;
  line-height: 1.3;
}

.tag-row {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 6px;
  margin-top: 6px;
}

.runtime-tag {
  position: relative;
  z-index: 3;
  display: inline-flex;
  align-items: center;
  gap: 4px;
  min-height: 20px;
  padding: 0 7px;
  border-radius: 999px;
  background: color-mix(in srgb, var(--vp-c-text-1) 7%, transparent);
  color: var(--vp-c-text-2);
  font-size: 11px;
  font-weight: 600;
  line-height: 1;
  cursor: help;
}

.runtime-tag-wasm {
  background: var(--wox-wasm-accent-bg);
  color: var(--wox-wasm-accent);
}

.widget-tag {
  position: relative;
  z-index: 3;
  display: inline-flex;
  align-items: center;
  gap: 4px;
  min-height: 20px;
  padding: 0 7px;
  border-radius: 999px;
  background: color-mix(in srgb, #4f7cff 14%, transparent);
  color: #4f7cff;
  font-size: 11px;
  font-weight: 600;
  line-height: 1;
  cursor: help;
}

.dark .widget-tag {
  color: #8aa8ff;
}

.runtime-tag:focus-visible,
.widget-tag:focus-visible {
  outline: 2px solid var(--vp-c-brand-1);
  outline-offset: 2px;
}

.tag-tooltip {
  position: absolute;
  left: 0;
  bottom: calc(100% + 10px);
  z-index: 30;
  display: flex;
  flex-direction: column;
  gap: 4px;
  width: 248px;
  max-width: min(248px, calc(100vw - 48px));
  padding: 10px 12px;
  border: 1px solid var(--vp-c-divider);
  border-radius: 12px;
  background: var(--vp-c-bg-elv, var(--vp-c-bg));
  color: var(--vp-c-text-2);
  font-size: 12px;
  font-weight: 400;
  line-height: 1.45;
  white-space: normal;
  text-align: left;
  box-shadow: 0 14px 32px rgba(0, 0, 0, 0.24);
  opacity: 0;
  visibility: hidden;
  transform: translateY(4px);
  pointer-events: none;
  transition:
    opacity 0.14s ease,
    transform 0.14s ease,
    visibility 0.14s ease;
}

.tag-tooltip strong {
  color: var(--vp-c-text-1);
  font-size: 12px;
  font-weight: 700;
}

.runtime-tag-wasm .tag-tooltip {
  border-color: var(--wox-wasm-accent-border);
}

.runtime-tag-wasm .tag-tooltip strong {
  color: var(--wox-wasm-accent);
}

.tag-tooltip-widget {
  border-color: color-mix(in srgb, #4f7cff 36%, var(--vp-c-divider));
}

.tag-tooltip-widget strong {
  color: #4f7cff;
}

.dark .tag-tooltip-widget strong {
  color: #8aa8ff;
}

.tag-tooltip-meta {
  color: var(--vp-c-text-1);
  font-size: 11px;
  line-height: 1.4;
}

.runtime-tag:hover .tag-tooltip,
.runtime-tag:focus .tag-tooltip,
.runtime-tag:focus-visible .tag-tooltip,
.widget-tag:hover .tag-tooltip,
.widget-tag:focus .tag-tooltip,
.widget-tag:focus-visible .tag-tooltip {
  opacity: 1;
  visibility: visible;
  transform: translateY(0);
}

.widget-tag-icon {
  width: 11px;
  height: 11px;
  flex-shrink: 0;
}

.description {
  flex: 1;
  margin: 0 0 16px;
  color: var(--vp-c-text-2);
  font-size: 14px;
  line-height: 1.6;
  display: -webkit-box;
  -webkit-box-orient: vertical;
  -webkit-line-clamp: 3;
  overflow: hidden;
}

.card-meta {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 8px;
}

.stars,
.downloads {
  color: var(--vp-c-text-2);
  white-space: nowrap;
  font-size: 12px;
}

.stars span {
  color: #bb8417;
}

.version {
  display: inline-flex;
  align-items: center;
  min-height: 28px;
  padding: 0 10px;
  border-radius: 999px;
  background: color-mix(in srgb, var(--vp-c-brand-1) 10%, var(--vp-c-bg-mute));
  color: var(--vp-c-text-2);
  font-size: 12px;
}

.footer {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  margin-top: auto;
}

.actions {
  display: flex;
  flex-wrap: wrap;
  justify-content: flex-end;
  gap: 10px;
}

.primary-btn,
.secondary-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  min-height: 34px;
  padding: 0 14px;
  border-radius: 999px;
  text-decoration: none;
  font-size: 13px;
  font-weight: 600;
  transition:
    transform 0.2s,
    background-color 0.2s,
    border-color 0.2s;
}

.primary-btn {
  background: var(--vp-c-brand-1);
  color: var(--vp-c-bg);
}

.primary-btn:hover {
  background: var(--vp-c-brand-2);
  color: var(--vp-c-bg);
}

.secondary-btn {
  border: 1px solid var(--vp-c-divider);
  background: var(--vp-c-bg);
  color: var(--vp-c-text-1);
}

.secondary-btn:hover,
.primary-btn:hover {
  transform: translateY(-1px);
}

.secondary-btn:hover {
  color: var(--vp-c-text-1);
}

.empty-state {
  padding: 48px 24px;
  border: 1px dashed var(--vp-c-divider);
  border-radius: 20px;
  color: var(--vp-c-text-2);
  text-align: center;
}

.empty-state p {
  margin: 0;
}

.reset-btn {
  margin-top: 14px;
  min-height: 36px;
  padding: 0 16px;
  border: 1px solid var(--vp-c-divider);
  border-radius: 999px;
  background: var(--vp-c-bg);
  color: var(--vp-c-text-1);
  font-size: 13px;
  font-weight: 600;
  cursor: pointer;
}

.reset-btn:hover {
  border-color: var(--vp-c-brand-1);
}
</style>
