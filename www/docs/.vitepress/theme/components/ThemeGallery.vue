<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from "vue";
import { useData, withBase } from "vitepress";
import ThemeSwatch from "./ThemeSwatch.vue";
import WoxViewLayersIcon from "./WoxViewLayersIcon.vue";
import {
  THEME_TYPE_ORDER,
  filterStoreThemes,
  isWoxViewTheme,
  matchesThemeQuery,
  matchesThemeType,
  normalizeThemeType,
  sortStoreThemes,
} from "./themeSort.mjs";
import { englishThemeName, fetchStoreThemes, hasThemeSwatch, localizeTheme, themeDetailPath, type LocalizedStoreThemeManifest } from "./themeStore";

const searchQuery = ref("");
const selectedType = ref("all");
const sortOrder = ref("newest");
const sortMenu = ref<HTMLDetailsElement | null>(null);
const sortTrigger = ref<HTMLElement | null>(null);
const { lang } = useData();

const uiText = computed(() => {
  const normalizedLang = (lang.value || "").toLowerCase();

  if (normalizedLang.startsWith("zh")) {
    return {
      searchPlaceholder: "搜索主题...",
      by: "作者",
      install: "安装",
      source: "官网",
      empty: "没有找到匹配的主题。",
      resetFilters: "重置筛选",
      sort: "排序方式",
      newestSort: "最新上架",
      updatedSort: "最近更新",
      nameSort: "名称",
      typeFilter: "按主题类型筛选",
      allTypes: "全部",
      typeLabels: {
        woxview: "WoxView",
        standard: "普通",
        image: "贴图",
      } as Record<string, string>,
      woxviewTag: "WoxView",
      woxviewTooltipTitle: "WoxView 主题",
      woxviewTooltipDesc: "支持矢量绘制与动态效果，可能比普通主题占用更多内存。",
    };
  }

  return {
    searchPlaceholder: "Search themes...",
    by: "by",
    install: "Install",
    source: "Website",
    empty: "No themes match your search.",
    resetFilters: "Reset filters",
    sort: "Sort by",
    newestSort: "Newest",
    updatedSort: "Recently updated",
    nameSort: "Name",
    typeFilter: "Filter by theme type",
    allTypes: "All",
    typeLabels: {
      woxview: "WoxView",
      standard: "Standard",
      image: "Image",
    } as Record<string, string>,
    woxviewTag: "WoxView",
    woxviewTooltipTitle: "WoxView Theme",
    woxviewTooltipDesc: "Supports vector graphics and smooth animations. May use more memory than a standard theme.",
  };
});

const sortOptions = computed(() => [
  { value: "newest", label: uiText.value.newestSort },
  { value: "updated", label: uiText.value.updatedSort },
  { value: "name", label: uiText.value.nameSort },
]);
const selectedSortLabel = computed(() => sortOptions.value.find((option) => option.value === sortOrder.value)?.label || uiText.value.newestSort);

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

const themes = computed<LocalizedStoreThemeManifest[]>(() => {
  return fetchStoreThemes().map((theme) => localizeTheme(theme, lang.value));
});

const queryMatchedThemes = computed(() => {
  return themes.value.filter((theme) => matchesThemeQuery(theme, searchQuery.value, lang.value));
});

const typeOptions = computed(() => {
  return [
    {
      value: "all",
      label: uiText.value.allTypes,
      count: queryMatchedThemes.value.length,
      isWoxView: false,
    },
    ...THEME_TYPE_ORDER.map((typeKey) => ({
      value: typeKey,
      label: uiText.value.typeLabels[typeKey] || typeKey,
      count: queryMatchedThemes.value.filter((theme) => matchesThemeType(theme, typeKey)).length,
      isWoxView: typeKey === "woxview",
    })),
  ];
});

const filteredThemes = computed(() => {
  const matching = filterStoreThemes(themes.value, {
    query: searchQuery.value,
    type: selectedType.value,
    lang: lang.value,
  });
  return sortStoreThemes(matching, sortOrder.value, lang.value);
});

const hasActiveFilters = computed(() => selectedType.value !== "all" || searchQuery.value.trim().length > 0);

function syncFiltersToUrl() {
  if (typeof window === "undefined") return;
  const url = new URL(window.location.href);
  if (selectedType.value === "all") {
    url.searchParams.delete("type");
  } else {
    url.searchParams.set("type", selectedType.value);
  }
  window.history.replaceState(window.history.state, "", url.toString());
}

function selectType(type: string) {
  const normalized = normalizeThemeType(type);
  selectedType.value = THEME_TYPE_ORDER.includes(normalized) ? normalized : "all";
  syncFiltersToUrl();
}

function resetFilters() {
  searchQuery.value = "";
  selectedType.value = "all";
  syncFiltersToUrl();
}

function syncFiltersFromUrl() {
  if (typeof window === "undefined") return;
  const params = new URLSearchParams(window.location.search);
  const requested = normalizeThemeType(params.get("type"));
  if (requested && THEME_TYPE_ORDER.includes(requested)) {
    selectedType.value = requested;
  }
}

onMounted(() => {
  syncFiltersFromUrl();
  document.addEventListener("pointerdown", dismissSortMenu);
});
onUnmounted(() => document.removeEventListener("pointerdown", dismissSortMenu));

function themeDetailHref(themeId: string) {
  return withBase(themeDetailPath(themeId, lang.value));
}

function installHref(theme: LocalizedStoreThemeManifest) {
  return `wox://query?q=${encodeURIComponent(`theme ${englishThemeName(theme)}`)}`;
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
            <input v-model="sortOrder" type="radio" name="theme-sort" :value="option.value" :aria-label="option.label" @click="onSortOptionClick" @keyup.space="closeSortMenu(true)" @keydown.enter.prevent="closeSortMenu(true)" />
            <span class="sort-option-label">
              <span>{{ option.label }}</span>
            </span>
            <svg v-if="sortOrder === option.value" class="sort-check" viewBox="0 0 16 16" fill="none" aria-hidden="true"><path d="m3.5 8 3 3 6-6" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" /></svg>
          </label>
        </fieldset>
      </details>
    </div>

    <div class="type-filter-bar" role="group" :aria-label="uiText.typeFilter">
      <button
        v-for="option in typeOptions"
        :key="option.value"
        type="button"
        class="type-pill"
        :class="{ active: selectedType === option.value, 'type-pill-woxview': option.isWoxView }"
        :aria-pressed="selectedType === option.value"
        :title="option.isWoxView ? uiText.woxviewTooltipDesc : undefined"
        @click="selectType(option.value)"
      >
        <WoxViewLayersIcon v-if="option.isWoxView" :size="15" />
        <span>{{ option.label }}</span>
        <span class="type-pill-count">{{ option.count }}</span>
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

    <div v-if="filteredThemes.length" class="grid">
      <article v-for="theme in filteredThemes" :key="theme.Id" class="card" :class="{ 'card-woxview': isWoxViewTheme(theme) }">
        <a :href="themeDetailHref(theme.Id)" class="card-link" :aria-label="theme.LocalizedName"></a>

        <div class="card-header">
          <ThemeSwatch v-if="hasThemeSwatch(theme.IconColors)" class="icon" :colors="theme.IconColors" :size="56" />
          <div v-else class="icon-placeholder">◐</div>

          <div class="title-area">
            <div class="name-row">
              <h3 class="name">{{ theme.LocalizedName }}</h3>
            </div>
            <div class="author-row">
              <span class="author">{{ uiText.by }} {{ theme.Author }}</span>
            </div>
            <div v-if="isWoxViewTheme(theme)" class="tag-row">
              <span
                class="woxview-tag"
                tabindex="0"
                :aria-label="`${uiText.woxviewTooltipTitle}: ${uiText.woxviewTooltipDesc}`"
                @click.stop
              >
                <WoxViewLayersIcon :size="12" />
                <span>{{ uiText.woxviewTag }}</span>
                <span class="tag-tooltip" role="tooltip">
                  <strong>{{ uiText.woxviewTooltipTitle }}</strong>
                  <span>{{ uiText.woxviewTooltipDesc }}</span>
                </span>
              </span>
            </div>
          </div>
        </div>

        <p class="description">{{ theme.LocalizedDescription }}</p>

        <div class="footer">
          <span class="version">v{{ theme.Version }}</span>

          <div class="actions">
            <a v-if="theme.Website" :href="theme.Website" class="secondary-btn" target="_blank" rel="noreferrer" @click.stop>
              {{ uiText.source }}
            </a>
            <a :href="installHref(theme)" class="primary-btn" @click.stop>{{ uiText.install }}</a>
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

.type-pill:focus-visible,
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

.type-filter-bar {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
  margin-bottom: 22px;
}

.type-pill {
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

.type-pill:hover {
  border-color: color-mix(in srgb, var(--vp-c-brand-1) 45%, var(--vp-c-divider));
  color: var(--vp-c-text-1);
}

.type-pill.active {
  border-color: var(--vp-c-brand-1);
  background: var(--vp-c-brand-1);
  color: var(--vp-c-bg);
}

.type-pill-woxview {
  border-color: var(--wox-woxview-accent-border);
  background: color-mix(in srgb, #14b8a6 9%, var(--vp-c-bg-soft));
  color: var(--vp-c-text-1);
}

.type-pill-woxview :deep(.woxview-layers-svg) {
  color: var(--wox-woxview-accent);
}

.type-pill-woxview:hover {
  border-color: color-mix(in srgb, #14b8a6 65%, var(--vp-c-divider));
  background: color-mix(in srgb, #14b8a6 15%, var(--vp-c-bg-soft));
}

.type-pill-woxview.active {
  border-color: #0d9488;
  background: #0d9488;
  color: #ffffff;
}

.type-pill-woxview.active :deep(.woxview-layers-svg) {
  color: #ffffff;
}

.type-pill-count {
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

.type-pill.active .type-pill-count {
  background: color-mix(in srgb, var(--vp-c-bg) 20%, transparent);
}

.type-pill-woxview.active .type-pill-count {
  background: rgba(255, 255, 255, 0.22);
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
  width: max(100%, 240px);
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

.card-woxview {
  border-color: color-mix(in srgb, #14b8a6 28%, var(--vp-c-divider));
  background:
    radial-gradient(circle at top right, rgba(20, 184, 166, 0.15), transparent 38%),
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

.card-woxview:hover {
  border-color: color-mix(in srgb, #14b8a6 55%, var(--vp-c-divider));
}

.card-link {
  position: absolute;
  inset: 0;
  z-index: 2;
  border-radius: inherit;
}

.card-link:focus-visible {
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

.woxview-tag {
  position: relative;
  z-index: 3;
  display: inline-flex;
  align-items: center;
  gap: 4px;
  min-height: 20px;
  padding: 0 7px;
  border-radius: 999px;
  background: var(--wox-woxview-accent-bg);
  color: var(--wox-woxview-accent);
  font-size: 11px;
  font-weight: 600;
  line-height: 1;
  cursor: help;
}

.woxview-tag:focus-visible {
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
  border: 1px solid var(--wox-woxview-accent-border);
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
  color: var(--wox-woxview-accent);
  font-size: 12px;
  font-weight: 700;
}

.woxview-tag:hover .tag-tooltip,
.woxview-tag:focus .tag-tooltip,
.woxview-tag:focus-visible .tag-tooltip {
  opacity: 1;
  visibility: visible;
  transform: translateY(0);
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
