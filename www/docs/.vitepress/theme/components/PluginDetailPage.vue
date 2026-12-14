<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from "vue";
import { useData, withBase } from "vitepress";
import { englishPluginName, useStorePlugins, formatStoreDate, localizePlugin, normalizeOsLabel, pluginDetailPath, type LocalizedStorePluginManifest } from "./pluginStore";
import { buildWasmPermissionItems, formatPluginRuntime, hasWidgets, isWasmPlugin, normalizePluginRuntime } from "./pluginSort.mjs";
import WasmShieldIcon from "./WasmShieldIcon.vue";
import WidgetTemplateThumbnail from "./WidgetTemplateThumbnail.vue";

const { lang, params } = useData();
const storePlugins = useStorePlugins();
const plugins = computed(() => storePlugins.value.map((item) => localizePlugin(item, lang.value)));
const isLoading = ref(!params.value?.id);
const activeScreenshot = ref(0);
const currentPluginId = ref(String(params.value?.id || ""));
const brokenIconIds = ref<Record<string, boolean>>({});
const lastPluginStorageKey = "wox-store:last-plugin-id";
const pluginDetailBodyClass = "plugin-detail-page";

const uiText = computed(() => {
  const normalizedLang = (lang.value || "").toLowerCase();

  if (normalizedLang.startsWith("zh")) {
    return {
      backToStore: "返回插件商店",
      pluginStore: "插件商店",
      install: "安装插件",
      source: "Website",
      share: "分享",
      screenshots: "截图预览",
      noScreenshots: "这个插件还没有上传截图。",
      metadata: "元信息",
      compatibility: "兼容平台",
      author: "作者",
      version: "版本",
      stars: "Star 数量",
      downloads: "下载量",
      runtime: "运行时",
      minWoxVersion: "最低 Wox 版本",
      minWoxShort: "最低 Wox",
      pluginId: "插件 ID",
      created: "创建时间",
      updated: "更新时间",
      more: "更多插件",
      notFoundTitle: "没有找到这个插件",
      notFoundDescription: "当前链接里的插件 ID 不存在，或者该插件已经从商店移除。",
      loading: "正在加载插件详情...",
      sandboxedLabel: "沙箱隔离",
      sandboxTitle: "WebAssembly 沙箱隔离",
      sandboxDesc: "此插件运行在隔离的 WebAssembly 沙箱中，默认无文件系统、环境变量和网络权限，且无需安装 Node.js 或 Python 环境。",
      whyWasm: "了解 WASM 沙箱机制",
      permissions: "所需权限",
      widgetsLabel: "小组件",
      widgetsTitle: "首页小组件",
      widgetsDesc: "安装后可在「设置 → 界面 → 管理小组件」中将以下小组件添加到首页。",
      widgetsIncludes: "包含：",
      widgetsListSeparator: "、",
    };
  }

  return {
    backToStore: "Back to plugin store",
    pluginStore: "Plugin Store",
    install: "Install Plugin",
    source: "Website",
    share: "Share",
    screenshots: "Screenshots",
    noScreenshots: "This plugin does not provide screenshots yet.",
    metadata: "Metadata",
    compatibility: "Compatibility",
    author: "Author",
    version: "Version",
    stars: "Stars",
    downloads: "Downloads",
    runtime: "Runtime",
    minWoxVersion: "Min Wox Version",
    minWoxShort: "Min Wox",
    pluginId: "Plugin ID",
    created: "Created",
    updated: "Updated",
    more: "More plugins",
    notFoundTitle: "Plugin not found",
    notFoundDescription: "The plugin ID in this link does not exist or is no longer published in the store.",
    loading: "Loading plugin details...",
    sandboxedLabel: "Sandboxed",
    sandboxTitle: "WebAssembly Sandbox",
    sandboxDesc: "This plugin runs in an isolated WebAssembly sandbox with zero default filesystem, environment, or network access — no Node.js or Python setup required.",
    whyWasm: "Learn about WASM sandboxing",
    permissions: "Required Permissions",
    widgetsLabel: "Widgets",
    widgetsTitle: "Homepage Widgets",
    widgetsDesc: "After installing, add these widgets to your homepage from Settings → UI → Manage widgets.",
    widgetsIncludes: "Includes: ",
    widgetsListSeparator: ", ",
  };
});

const plugin = computed(() => {
  return plugins.value.find((item) => item.Id === currentPluginId.value) || null;
});

const screenshotUrls = computed(() => {
  return plugin.value?.ScreenshotUrls?.filter(Boolean) || [];
});

const platformItems = computed(() => {
  return (plugin.value?.SupportedOS || []).map((os) => {
    const normalizedOs = normalizeOsLabel(os);
    const iconKey = normalizedOs.toLowerCase();

    return {
      key: iconKey,
      label: normalizedOs,
    };
  });
});

const isSandboxed = computed(() => isWasmPlugin(plugin.value));

const widgetItems = computed(() => {
  return plugin.value && hasWidgets(plugin.value) ? plugin.value.LocalizedWidgets : [];
});

const widgetSummary = computed(() => widgetItems.value.map((widget) => widget.Name).filter(Boolean).join(uiText.value.widgetsListSeparator));

const permissionItems = computed(() => {
  return plugin.value ? buildWasmPermissionItems(plugin.value, lang.value) : [];
});

const formattedRuntime = computed(() => {
  return plugin.value?.Runtime ? formatPluginRuntime(plugin.value.Runtime, lang.value) : "";
});

const wasmBlogHref = computed(() => {
  const path = (lang.value || "").toLowerCase().startsWith("zh") ? "/zh/blog/wasm-plugins" : "/blog/wasm-plugins";
  return withBase(path);
});

const relatedPlugins = computed(() => {
  if (!plugin.value) return [];
  const currentRuntime = normalizePluginRuntime(plugin.value.Runtime);

  return plugins.value
    .filter((item) => item.Id !== plugin.value!.Id)
    .sort((left, right) => {
      const leftScore = Number(left.Author === plugin.value!.Author) * 2 + Number(normalizePluginRuntime(left.Runtime) === currentRuntime);
      const rightScore = Number(right.Author === plugin.value!.Author) * 2 + Number(normalizePluginRuntime(right.Runtime) === currentRuntime);
      return rightScore - leftScore;
    })
    .slice(0, 3);
});

const metadataRows = computed(() => {
  if (!plugin.value) return [];

  return [
    { label: uiText.value.author, value: plugin.value.Author },
    { label: uiText.value.version, value: plugin.value.Version ? `v${plugin.value.Version}` : "" },
    { label: uiText.value.stars, value: plugin.value.StarCount?.toLocaleString("en-US") ?? "" },
    { label: uiText.value.downloads, value: plugin.value.DownloadCount?.toLocaleString("en-US") ?? "" },
    { label: uiText.value.runtime, value: formattedRuntime.value },
    { label: uiText.value.minWoxVersion, value: plugin.value.MinWoxVersion || "" },
    { label: uiText.value.pluginId, value: plugin.value.Id },
    { label: uiText.value.created, value: formatStoreDate(plugin.value.DateCreated, lang.value) },
    { label: uiText.value.updated, value: formatStoreDate(plugin.value.DateUpdated, lang.value) },
  ].filter((item) => item.value);
});

const pluginStoreHref = computed(() => {
  const prefix = (lang.value || "").toLowerCase().startsWith("zh") ? "/zh/store/plugins.html" : "/store/plugins.html";
  return withBase(prefix);
});

const shareText = computed(() => {
  if (!plugin.value || typeof window === "undefined") return "";

  const pluginUrl = window.location.href;
  const description = plugin.value.LocalizedDescription?.trim();
  const normalizedLang = (lang.value || "").toLowerCase();

  if (normalizedLang.startsWith("zh")) {
    const summary = description ? `\n${description}` : "";
    return `我发现了一个很好用的 Wox 插件：${plugin.value.LocalizedName}${summary}\n\n#Wox #WoxLauncher #WoxLauncherPlugin\n${pluginUrl}`;
  }

  const summary = description ? `\n${description}` : "";
  return `I found a great Wox plugin: ${plugin.value.LocalizedName}${summary}\n\n#Wox #WoxLauncher #WoxLauncherPlugin\n${pluginUrl}`;
});

const shareHref = computed(() => {
  if (!shareText.value) return "";

  const shareIntentUrl = new URL("https://x.com/intent/post");
  shareIntentUrl.searchParams.set("text", shareText.value);
  return shareIntentUrl.toString();
});

function markIconBroken(pluginId: string) {
  brokenIconIds.value = { ...brokenIconIds.value, [pluginId]: true };
}

function pluginDetailHref(pluginId: string) {
  return withBase(pluginDetailPath(pluginId, lang.value));
}

function installHref(plugin: LocalizedStorePluginManifest) {
  return `wox://query?q=${encodeURIComponent(`wpm install ${englishPluginName(plugin)}`)}`;
}

function platformIconPath(osKey: string) {
  if (osKey === "windows") {
    return "M3 4.2 11 3v8.5H3zm9.5-1.3L21 1.6v9.1h-8.5zM3 12.9h8v8.6L3 20.3zm9.5 0H21v9.5l-8.5-1.2z";
  }

  if (osKey === "macos") {
    return "M16.1 11.8c0-2.2 1.8-3.3 1.9-3.4-1-1.6-2.7-1.8-3.2-1.8-1.3-.1-2.5.8-3.2.8-.7 0-1.7-.8-2.7-.8-1.5 0-2.9.9-3.7 2.2-1.6 2.8-.4 6.9 1.2 9.1.8 1.1 1.7 2.3 3 2.2 1.2 0 1.6-.7 3-.7 1.4 0 1.8.7 3 .7 1.3 0 2.1-1.1 2.9-2.2.9-1.3 1.3-2.7 1.3-2.8-.1 0-3.5-1.4-3.5-5.3Zm-2.2-6.7c.6-.8 1-1.8.9-2.8-.9 0-2 .6-2.6 1.4-.6.7-1.1 1.8-.9 2.8 1 0 2-.5 2.6-1.4Z";
  }

  // Linux icon from Material Design Icons (Apache-2.0).
  return "M14.62,8.35C14.2,8.63 12.87,9.39 12.67,9.54C12.28,9.85 11.92,9.83 11.53,9.53C11.33,9.37 10,8.61 9.58,8.34C9.1,8.03 9.13,7.64 9.66,7.42C11.3,6.73 12.94,6.78 14.57,7.45C15.06,7.66 15.08,8.05 14.62,8.35M21.84,15.63C20.91,13.54 19.64,11.64 18,9.97C17.47,9.42 17.14,8.8 16.94,8.09C16.84,7.76 16.77,7.42 16.7,7.08C16.5,6.2 16.41,5.3 16,4.47C15.27,2.89 14,2.07 12.16,2C10.35,2.05 9,2.81 8.21,4.4C8,4.83 7.85,5.28 7.75,5.74C7.58,6.5 7.43,7.29 7.25,8.06C7.1,8.71 6.8,9.27 6.29,9.77C4.68,11.34 3.39,13.14 2.41,15.12C2.27,15.41 2.13,15.7 2.04,16C1.85,16.66 2.33,17.12 3.03,16.96C3.47,16.87 3.91,16.78 4.33,16.65C4.74,16.5 4.9,16.6 5,17C5.65,19.15 7.07,20.66 9.24,21.5C13.36,23.06 18.17,20.84 19.21,16.92C19.28,16.65 19.38,16.55 19.68,16.65C20.14,16.79 20.61,16.89 21.08,17C21.57,17.09 21.93,16.84 22,16.36C22.03,16.1 21.94,15.87 21.84,15.63";
}

function syncCurrentPluginIdFromUrl(replaceHistory = false) {
  if (typeof window === "undefined") return;

  const queryPluginId = new URLSearchParams(window.location.search).get("id") || "";
  if (queryPluginId) {
    currentPluginId.value = queryPluginId;
    window.sessionStorage.setItem(lastPluginStorageKey, queryPluginId);
    return;
  }

  const lastPluginId = window.sessionStorage.getItem(lastPluginStorageKey) || "";
  currentPluginId.value = lastPluginId;

  if (!lastPluginId) return;

  const currentUrl = new URL(window.location.href);
  currentUrl.searchParams.set("id", lastPluginId);
  if (replaceHistory) {
    window.history.replaceState({}, "", currentUrl.toString());
  }
}

function loadPlugins() {
  if (params.value?.id) return;

  syncCurrentPluginIdFromUrl(true);
  isLoading.value = false;
  if (plugin.value) {
    window.location.replace(pluginDetailHref(plugin.value.Id));
  }
}

watch(params, (value) => {
  if (value?.id) {
    currentPluginId.value = String(value.id);
    activeScreenshot.value = 0;
  }
});

function handlePopState() {
  if (!params.value?.id) syncCurrentPluginIdFromUrl();
  activeScreenshot.value = 0;
}

onMounted(() => {
  if (typeof document !== "undefined") {
    document.body.classList.add(pluginDetailBodyClass);
  }

  if (typeof window !== "undefined") {
    window.addEventListener("popstate", handlePopState);
  }

  loadPlugins();
});

onUnmounted(() => {
  if (typeof document !== "undefined") {
    document.body.classList.remove(pluginDetailBodyClass);
  }

  if (typeof window !== "undefined") {
    window.removeEventListener("popstate", handlePopState);
  }
});
</script>

<template>
  <div v-if="isLoading" class="status-shell">
    <div class="status-card">{{ uiText.loading }}</div>
  </div>

  <div v-else-if="plugin" class="plugin-page">
    <a :href="pluginStoreHref" class="back-link">{{ uiText.backToStore }}</a>

    <section class="hero-card">
      <div class="hero-copy">
        <div class="eyebrow">{{ uiText.pluginStore }}</div>

        <div class="hero-head">
          <img
            v-if="plugin.IconUrl && !brokenIconIds[plugin.Id]"
            :src="plugin.IconUrl"
            class="hero-icon"
            alt="plugin icon"
            @error="markIconBroken(plugin.Id)"
          />
          <div v-else class="hero-icon hero-icon-placeholder">{{ plugin.IconEmoji || "🧩" }}</div>

          <div class="hero-title-wrap">
            <div class="hero-title-row">
              <h1>{{ plugin.LocalizedName }}</h1>
              <span v-if="isSandboxed" class="sandbox-pill" tabindex="0" :aria-label="`${uiText.sandboxTitle}: ${uiText.sandboxDesc}`">
                <WasmShieldIcon :size="16" />
                <span>{{ uiText.sandboxedLabel }}</span>
                <span class="pill-tooltip pill-tooltip-sandbox" role="tooltip">
                  <strong>{{ uiText.sandboxTitle }}</strong>
                  <span>{{ uiText.sandboxDesc }}</span>
                </span>
              </span>
              <span v-if="widgetItems.length" class="widget-pill" tabindex="0" :aria-label="`${uiText.widgetsTitle}: ${uiText.widgetsDesc}`">
                <svg class="widget-pill-icon" viewBox="0 0 24 24" fill="none" aria-hidden="true">
                  <rect x="3" y="3" width="8" height="10" rx="2" fill="currentColor" />
                  <rect x="13" y="3" width="8" height="6" rx="2" fill="currentColor" opacity="0.65" />
                  <rect x="13" y="11" width="8" height="10" rx="2" fill="currentColor" />
                  <rect x="3" y="15" width="8" height="6" rx="2" fill="currentColor" opacity="0.65" />
                </svg>
                <span>{{ uiText.widgetsLabel }}</span>
                <span class="pill-tooltip pill-tooltip-widget" role="tooltip">
                  <strong>{{ uiText.widgetsTitle }}</strong>
                  <span>{{ uiText.widgetsDesc }}</span>
                  <span v-if="widgetSummary" class="pill-tooltip-meta">{{ uiText.widgetsIncludes }}{{ widgetSummary }}</span>
                </span>
              </span>
            </div>
            <p class="hero-description">{{ plugin.LocalizedDescription }}</p>
            <div class="hero-meta">
              <span>{{ uiText.author }} · {{ plugin.Author }}</span>
              <span v-if="formattedRuntime" class="hero-meta-runtime">
                {{ uiText.runtime }} · {{ formattedRuntime }}
              </span>
              <span v-if="plugin.DateUpdated">{{ uiText.updated }} · {{ formatStoreDate(plugin.DateUpdated, lang) }}</span>
            </div>
          </div>
        </div>

        <div class="hero-actions">
          <a :href="installHref(plugin)" class="primary-action">
            <svg viewBox="0 0 24 24" aria-hidden="true" class="action-icon">
              <path
                d="M12 2.5a1 1 0 0 1 1 1v8.1l2.6-2.6a1 1 0 1 1 1.4 1.4l-4.3 4.3a1 1 0 0 1-1.4 0L7 10.4a1 1 0 0 1 1.4-1.4l2.6 2.6V3.5a1 1 0 0 1 1-1ZM5 15.5a1 1 0 0 1 1 1v2h12v-2a1 1 0 1 1 2 0v2.5a1.5 1.5 0 0 1-1.5 1.5h-13A1.5 1.5 0 0 1 4 19v-2.5a1 1 0 0 1 1-1Z"
                fill="currentColor"
              />
            </svg>
            <span>{{ uiText.install }}</span>
          </a>
          <!-- Keep Website as a single top-level action; the removed sidebar duplicate made metadata feel like navigation instead of factual details. -->
          <a v-if="plugin.Website" :href="plugin.Website" target="_blank" rel="noreferrer" class="secondary-action">
            <svg viewBox="0 0 24 24" aria-hidden="true" class="action-icon">
              <path
                d="M14 3h6a1 1 0 0 1 1 1v6a1 1 0 1 1-2 0V6.4l-8.8 8.8a1 1 0 0 1-1.4-1.4L17.6 5H14a1 1 0 1 1 0-2ZM6 5a2 2 0 0 0-2 2v11a2 2 0 0 0 2 2h11a2 2 0 0 0 2-2v-4a1 1 0 1 0-2 0v4H6V7h4a1 1 0 1 0 0-2H6Z"
                fill="currentColor"
              />
            </svg>
            <span>{{ uiText.source }}</span>
          </a>
          <a v-if="shareHref" :href="shareHref" target="_blank" rel="noopener noreferrer" class="secondary-action share-action">
            <svg viewBox="0 0 24 24" aria-hidden="true" class="action-icon">
              <path d="M18.9 2H22l-6.8 7.8L23.2 22h-6.3l-4.9-7.4L5.6 22H2.5l7.3-8.3L1.8 2h6.4l4.4 6.8L18.9 2Zm-1.1 18h1.8L7.2 3.9H5.3Z" fill="currentColor" />
            </svg>
            <span>{{ uiText.share }}</span>
          </a>
        </div>
      </div>

      <div class="hero-panel">
        <div class="panel-label">{{ uiText.compatibility }}</div>
        <div class="platform-list">
          <span v-for="item in platformItems" :key="item.key" class="platform-chip">
            <svg viewBox="0 0 24 24" aria-hidden="true" class="platform-icon">
              <path :d="platformIconPath(item.key)" fill="currentColor" />
            </svg>
            <span>{{ item.label }}</span>
          </span>
        </div>
        <div class="hero-stats">
          <div class="stat-card">
            <span class="stat-label">{{ uiText.version }}</span>
            <strong>v{{ plugin.Version }}</strong>
          </div>
          <div class="stat-card" v-if="plugin.MinWoxVersion">
            <span class="stat-label">{{ uiText.minWoxShort }}</span>
            <strong>{{ plugin.MinWoxVersion }}</strong>
          </div>
          <div class="stat-card" v-if="formattedRuntime">
            <span class="stat-label">{{ uiText.runtime }}</span>
            <span class="stat-value-row">
              <WasmShieldIcon v-if="isSandboxed" :size="15" />
              <strong>{{ formattedRuntime }}</strong>
            </span>
          </div>
        </div>
      </div>
    </section>

    <section class="content-grid">
      <div class="main-column">
        <div class="content-card">
          <div class="section-head">
            <h2>{{ uiText.screenshots }}</h2>
          </div>

          <div v-if="screenshotUrls.length" class="screenshot-shell">
            <img :src="screenshotUrls[activeScreenshot]" class="hero-shot" :alt="`${plugin.LocalizedName} screenshot ${activeScreenshot + 1}`" />

            <div v-if="screenshotUrls.length > 1" class="thumbnail-row">
              <button
                v-for="(url, index) in screenshotUrls"
                :key="url"
                type="button"
                class="thumbnail-btn"
                :class="{ active: index === activeScreenshot }"
                @click="activeScreenshot = index"
              >
                <img :src="url" :alt="`${plugin.LocalizedName} thumbnail ${index + 1}`" />
              </button>
            </div>
          </div>

          <div v-else class="empty-preview">{{ uiText.noScreenshots }}</div>
        </div>
      </div>

      <aside class="sidebar-column">
        <div class="content-card compact">
          <div class="section-head">
            <h2>{{ uiText.metadata }}</h2>
          </div>

          <dl class="metadata-list">
            <div v-for="item in metadataRows" :key="item.label" class="metadata-row">
              <dt>{{ item.label }}</dt>
              <dd>{{ item.value }}</dd>
            </div>
          </dl>
        </div>

        <div v-if="isSandboxed" class="content-card compact sandbox-card">
          <div class="sandbox-card-head">
            <WasmShieldIcon :size="18" />
            <h2>{{ uiText.sandboxTitle }}</h2>
          </div>
          <p class="sandbox-card-desc">{{ uiText.sandboxDesc }}</p>
          <a :href="wasmBlogHref" class="sandbox-notice-link">{{ uiText.whyWasm }} →</a>
        </div>
      </aside>
    </section>

    <section v-if="widgetItems.length" id="widgets" class="widgets-section">
      <div class="content-card compact widgets-card">
        <div class="section-head permissions-head">
          <div class="permissions-title-row">
            <svg class="widget-section-icon" viewBox="0 0 24 24" fill="none" aria-hidden="true">
              <rect x="3" y="3" width="8" height="10" rx="2" fill="currentColor" />
              <rect x="13" y="3" width="8" height="6" rx="2" fill="currentColor" opacity="0.65" />
              <rect x="13" y="11" width="8" height="10" rx="2" fill="currentColor" />
              <rect x="3" y="15" width="8" height="6" rx="2" fill="currentColor" opacity="0.65" />
            </svg>
            <h2>{{ uiText.widgetsTitle }}</h2>
          </div>
          <p class="widgets-section-desc">{{ uiText.widgetsDesc }}</p>
        </div>

        <div class="permissions-grid" :class="{ 'permissions-grid-two': widgetItems.length <= 2 }">
          <div v-for="widget in widgetItems" :key="widget.Id" class="permission-item widget-item">
            <div class="widget-item-copy">
              <div class="permission-item-title">{{ widget.Name }}</div>
              <p v-if="widget.Description" class="permission-item-desc">{{ widget.Description }}</p>
              <ul v-if="widget.SupportedOS.length" class="permission-entries">
                <li v-for="os in widget.SupportedOS" :key="os">
                  <code>{{ normalizeOsLabel(os) }}</code>
                </li>
              </ul>
            </div>
            <WidgetTemplateThumbnail v-if="widget.Template" :template="widget.Template" class="widget-item-preview" />
          </div>
        </div>
      </div>
    </section>

    <section v-if="isSandboxed && permissionItems.length" id="permissions" class="permissions-section">
      <div class="content-card compact permissions-card">
        <div class="section-head permissions-head">
          <div class="permissions-title-row">
            <WasmShieldIcon :size="18" />
            <h2>{{ uiText.permissions }}</h2>
          </div>
        </div>

        <div class="permissions-grid" :class="{ 'permissions-grid-two': permissionItems.length <= 2 }">
          <div
            v-for="item in permissionItems"
            :key="item.key"
            class="permission-item"
            :class="{ 'permission-item-safe': item.tone === 'safe' }"
          >
            <div class="permission-item-title">{{ item.title }}</div>
            <p v-if="item.description" class="permission-item-desc">{{ item.description }}</p>
            <ul v-if="item.entries.length" class="permission-entries">
              <li v-for="entry in item.entries" :key="entry">
                <code>{{ entry }}</code>
              </li>
            </ul>
          </div>
        </div>
      </div>
    </section>

    <section v-if="relatedPlugins.length" class="related-section">
      <div class="section-head">
        <h2>{{ uiText.more }}</h2>
      </div>

      <div class="related-grid">
        <a v-for="item in relatedPlugins" :key="item.Id" :href="pluginDetailHref(item.Id)" class="related-card">
          <div class="related-top">
            <img
              v-if="item.IconUrl && !brokenIconIds[item.Id]"
              :src="item.IconUrl"
              class="related-icon"
              alt="plugin icon"
              @error="markIconBroken(item.Id)"
            />
            <div v-else class="related-icon related-placeholder">{{ item.IconEmoji || "🧩" }}</div>

            <div class="related-copy">
              <div class="related-title-row">
                <h3>{{ item.LocalizedName }}</h3>
                <WasmShieldIcon v-if="isWasmPlugin(item)" :size="15" />
              </div>
              <span>{{ item.Author }}</span>
            </div>
          </div>

          <p>{{ item.LocalizedDescription }}</p>
        </a>
      </div>
    </section>
  </div>

  <div v-else class="status-shell">
    <div class="status-card">
      <h1>{{ uiText.notFoundTitle }}</h1>
      <p>{{ uiText.notFoundDescription }}</p>
      <a :href="pluginStoreHref" class="secondary-action">{{ uiText.backToStore }}</a>
    </div>
  </div>
</template>

<style scoped>
.plugin-page {
  --plugin-detail-card-padding: 30px;
  --plugin-detail-gap: 24px;
  --plugin-detail-columns: minmax(0, 1.45fr) minmax(300px, 0.9fr);
  margin: 12px 0 36px;
}

.back-link {
  display: inline-flex;
  align-items: center;
  margin-bottom: 18px;
  color: var(--vp-c-text-2);
  text-decoration: none;
  font-size: 14px;
}

.back-link:hover {
  color: var(--vp-c-brand-1);
}

.hero-card {
  display: grid;
  grid-template-columns: var(--plugin-detail-columns);
  align-items: center;
  gap: var(--plugin-detail-gap);
  padding: var(--plugin-detail-card-padding);
  border: 1px solid color-mix(in srgb, var(--vp-c-divider) 82%, white 18%);
  border-radius: 30px;
  background:
    radial-gradient(circle at top left, rgba(100, 108, 255, 0.18), transparent 34%), radial-gradient(circle at bottom right, rgba(56, 189, 248, 0.12), transparent 28%),
    linear-gradient(180deg, rgba(255, 255, 255, 0.06), transparent 30%), var(--vp-c-bg-soft);
  box-shadow: 0 28px 50px rgba(15, 23, 42, 0.08);
}

.eyebrow {
  display: inline-flex;
  align-items: center;
  min-height: 30px;
  margin-bottom: 18px;
  padding: 0 12px;
  border-radius: 999px;
  background: color-mix(in srgb, var(--vp-c-brand-1) 14%, var(--vp-c-bg-mute));
  color: var(--vp-c-brand-1);
  font-size: 12px;
  font-weight: 700;
  letter-spacing: 0.08em;
  text-transform: uppercase;
}

.hero-head {
  display: flex;
  align-items: flex-start;
  gap: 18px;
}

.hero-icon {
  width: 88px;
  height: 88px;
  border-radius: 24px;
  object-fit: cover;
  flex-shrink: 0;
  box-shadow: 0 20px 36px rgba(15, 23, 42, 0.16);
}

.hero-icon-placeholder {
  display: flex;
  align-items: center;
  justify-content: center;
  background: color-mix(in srgb, var(--vp-c-brand-1) 20%, var(--vp-c-bg-mute));
  font-size: 42px;
}

.hero-title-wrap {
  min-width: 0;
}

.hero-title-row {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 12px;
}

.hero-title-wrap h1 {
  margin: 0;
  font-size: clamp(34px, 5vw, 48px);
  line-height: 1.02;
  letter-spacing: -0.03em;
}

.sandbox-pill {
  position: relative;
  cursor: help;
  display: inline-flex;
  align-items: center;
  gap: 6px;
  min-height: 30px;
  padding: 0 12px;
  border: 1px solid var(--wox-wasm-accent-border);
  border-radius: 999px;
  background: var(--wox-wasm-accent-bg);
  color: var(--wox-wasm-accent);
  font-size: 13px;
  font-weight: 650;
  line-height: 1;
}

.hero-description {
  margin: 16px 0 0;
  color: var(--vp-c-text-2);
  font-size: 17px;
  line-height: 1.75;
  max-width: 720px;
}

.hero-meta {
  display: flex;
  flex-wrap: wrap;
  gap: 10px 16px;
  margin-top: 16px;
  color: var(--vp-c-text-2);
  font-size: 13px;
}

.hero-actions {
  display: flex;
  flex-wrap: wrap;
  gap: 12px;
  margin-top: 24px;
}

.primary-action,
.secondary-action {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 8px;
  min-height: 42px;
  padding: 0 18px;
  border-radius: 999px;
  border: 1px solid transparent;
  text-decoration: none;
  font-size: 14px;
  font-weight: 600;
  transition:
    transform 0.2s,
    border-color 0.2s,
    background-color 0.2s;
}

.primary-action {
  background: var(--vp-c-brand-1);
  color: var(--vp-c-bg);
}

.secondary-action {
  background: var(--vp-c-bg);
  color: var(--vp-c-text-1);
  border-color: var(--vp-c-divider);
}

.primary-action:hover,
.secondary-action:hover {
  transform: translateY(-1px);
}

.primary-action:hover {
  color: var(--vp-c-bg);
}

.secondary-action:hover {
  color: var(--vp-c-text-1);
}

.action-icon {
  width: 15px;
  height: 15px;
  flex-shrink: 0;
}

.hero-panel {
  padding: 22px;
  border-radius: 24px;
  background: linear-gradient(180deg, rgba(255, 255, 255, 0.05), transparent 36%), color-mix(in srgb, var(--vp-c-bg) 90%, white 10%);
  border: 1px solid color-mix(in srgb, var(--vp-c-divider) 84%, white 16%);
}

.panel-label,
.section-head h2 {
  margin: 0;
  color: var(--vp-c-text-1);
  font-size: 18px;
  font-weight: 700;
}

.platform-list {
  display: flex;
  flex-wrap: wrap;
  gap: 10px;
  margin-top: 18px;
}

.platform-chip {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  min-height: 34px;
  padding: 0 12px;
  border-radius: 999px;
  background: color-mix(in srgb, var(--vp-c-brand-1) 12%, var(--vp-c-bg-mute));
  color: var(--vp-c-text-1);
  font-size: 13px;
  font-weight: 600;
}

.platform-icon {
  width: 16px;
  height: 16px;
  flex-shrink: 0;
}

.hero-stats {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 10px;
  margin-top: 18px;
}

.stat-card {
  padding: 12px 14px;
  border-radius: 16px;
  background: color-mix(in srgb, var(--vp-c-bg-soft) 70%, transparent);
  border: 1px solid color-mix(in srgb, var(--vp-c-divider) 88%, white 12%);
  min-width: 0;
}

.stat-label {
  display: block;
  margin-bottom: 5px;
  color: var(--vp-c-text-2);
  font-size: 11px;
  text-transform: uppercase;
  letter-spacing: 0.06em;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.stat-value-row {
  display: inline-flex;
  align-items: center;
  gap: 6px;
}

.content-grid {
  display: grid;
  /* Match the hero card's inner grid so the Compatibility panel and Metadata card keep the same right-rail width on desktop. */
  grid-template-columns: var(--plugin-detail-columns);
  gap: var(--plugin-detail-gap);
  margin-top: 24px;
  box-sizing: border-box;
}

.main-column,
.sidebar-column {
  display: flex;
  flex-direction: column;
  gap: 24px;
}

.content-card {
  padding: 24px;
  border: 1px solid color-mix(in srgb, var(--vp-c-divider) 82%, white 18%);
  border-radius: 26px;
  background: var(--vp-c-bg-soft);
}

.content-card.compact {
  padding: 22px;
}

.section-head {
  margin-bottom: 18px;
}

.section-head h2 {
  border-top: 0;
  padding-top: 0;
  margin: 0;
  font-size: 20px;
  letter-spacing: normal;
  line-height: 1.2;
}

.screenshot-shell {
  display: flex;
  flex-direction: column;
  gap: 16px;
}

.hero-shot {
  width: 100%;
  border-radius: 20px;
  border: 1px solid color-mix(in srgb, var(--vp-c-divider) 82%, white 18%);
  background: var(--vp-c-bg-alt);
}

.thumbnail-row {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(92px, 1fr));
  gap: 12px;
}

.thumbnail-btn {
  padding: 0;
  border: 1px solid var(--vp-c-divider);
  border-radius: 16px;
  overflow: hidden;
  background: transparent;
  cursor: pointer;
  transition:
    transform 0.2s,
    border-color 0.2s;
}

.thumbnail-btn img {
  display: block;
  width: 100%;
  aspect-ratio: 16 / 10;
  object-fit: cover;
}

.thumbnail-btn.active {
  border-color: var(--vp-c-brand-1);
  transform: translateY(-1px);
}

.empty-preview {
  display: flex;
  align-items: center;
  justify-content: center;
  min-height: 260px;
  border: 1px dashed var(--vp-c-divider);
  border-radius: 20px;
  color: var(--vp-c-text-2);
  text-align: center;
}

.sandbox-card {
  border-color: var(--wox-wasm-accent-border);
  background:
    radial-gradient(circle at top right, rgba(34, 197, 94, 0.12), transparent 46%),
    var(--vp-c-bg-soft);
}

.sandbox-card-head {
  display: flex;
  align-items: center;
  gap: 8px;
}

.sandbox-card-head h2 {
  margin: 0;
  padding: 0;
  border: 0;
  color: var(--wox-wasm-accent);
  font-size: 16px;
  font-weight: 700;
  line-height: 1.25;
  letter-spacing: normal;
}

.sandbox-card-desc {
  margin: 10px 0 0;
  color: var(--vp-c-text-2);
  font-size: 13px;
  line-height: 1.6;
}

.sandbox-card .sandbox-notice-link {
  display: inline-block;
  margin-top: 12px;
}

.permissions-section,
.widgets-section {
  margin-top: 24px;
}

.widgets-card {
  border-color: color-mix(in srgb, #4f7cff 35%, var(--vp-c-divider));
}

.widget-pill {
  position: relative;
  cursor: help;
  display: inline-flex;
  align-items: center;
  gap: 6px;
  padding: 5px 11px;
  border: 1px solid color-mix(in srgb, #4f7cff 38%, var(--vp-c-divider));
  border-radius: 999px;
  background: color-mix(in srgb, #4f7cff 12%, transparent);
  color: #4f7cff;
  font-size: 12px;
  font-weight: 700;
  line-height: 1;
  white-space: nowrap;
}

.dark .widget-pill {
  color: #8aa8ff;
}

.sandbox-pill:focus-visible,
.widget-pill:focus-visible {
  outline: 2px solid var(--vp-c-brand-1);
  outline-offset: 2px;
}

.pill-tooltip {
  position: absolute;
  left: 0;
  bottom: calc(100% + 10px);
  z-index: 30;
  display: flex;
  flex-direction: column;
  gap: 4px;
  width: 264px;
  max-width: min(264px, calc(100vw - 48px));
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

.pill-tooltip strong {
  font-size: 12px;
  font-weight: 700;
}

.pill-tooltip-sandbox {
  border-color: var(--wox-wasm-accent-border);
}

.pill-tooltip-sandbox strong {
  color: var(--wox-wasm-accent);
}

.pill-tooltip-widget {
  border-color: color-mix(in srgb, #4f7cff 36%, var(--vp-c-divider));
}

.pill-tooltip-widget strong {
  color: #4f7cff;
}

.dark .pill-tooltip-widget strong {
  color: #8aa8ff;
}

.pill-tooltip-meta {
  color: var(--vp-c-text-1);
  font-size: 11px;
  line-height: 1.4;
}

.sandbox-pill:hover .pill-tooltip,
.sandbox-pill:focus .pill-tooltip,
.sandbox-pill:focus-visible .pill-tooltip,
.widget-pill:hover .pill-tooltip,
.widget-pill:focus .pill-tooltip,
.widget-pill:focus-visible .pill-tooltip {
  opacity: 1;
  visibility: visible;
  transform: translateY(0);
}

.widget-pill-icon {
  width: 14px;
  height: 14px;
  flex-shrink: 0;
}

.widget-section-icon {
  width: 18px;
  height: 18px;
  flex-shrink: 0;
  color: #4f7cff;
}

.dark .widget-section-icon {
  color: #8aa8ff;
}

.widgets-section-desc {
  margin: 0;
  color: var(--vp-c-text-2);
  font-size: 13px;
  line-height: 1.5;
}

.permissions-card {
  border-color: var(--wox-wasm-accent-border);
}

.permissions-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: 8px 16px;
  margin-bottom: 16px;
}

.permissions-title-row {
  display: flex;
  align-items: center;
  gap: 8px;
}

.sandbox-notice-link {
  color: var(--wox-wasm-accent);
  font-size: 13px;
  font-weight: 650;
  text-decoration: none;
  white-space: nowrap;
}

.sandbox-notice-link:hover {
  text-decoration: underline;
  text-underline-offset: 3px;
}

.permissions-grid {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 12px;
}

.permissions-grid-two {
  grid-template-columns: repeat(2, minmax(0, 1fr));
}

.permission-item {
  padding: 14px 16px;
  border: 1px solid color-mix(in srgb, var(--vp-c-divider) 86%, white 14%);
  border-radius: 16px;
  background: color-mix(in srgb, var(--vp-c-bg) 82%, transparent);
}

.widget-item {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
}

.widget-item-copy {
  min-width: 0;
  flex: 1;
}

.widget-item-preview {
  flex-shrink: 0;
}

.permission-item-safe {
  border-color: var(--wox-wasm-accent-border);
  background: color-mix(in srgb, #22c55e 8%, var(--vp-c-bg));
}

.permission-item-title {
  color: var(--vp-c-text-1);
  font-size: 13px;
  font-weight: 700;
  line-height: 1.35;
}

.permission-item-safe .permission-item-title {
  color: var(--wox-wasm-accent);
}

.permission-item-desc {
  margin: 4px 0 0;
  color: var(--vp-c-text-2);
  font-size: 12px;
  line-height: 1.5;
}

.permission-entries {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
  margin: 8px 0 0;
  padding: 0;
  list-style: none;
}

.permission-entries li {
  margin: 0;
}

.permission-entries code {
  display: inline-block;
  padding: 2px 7px;
  border: 1px solid var(--vp-c-divider);
  border-radius: 7px;
  background: var(--vp-c-bg-soft);
  color: var(--vp-c-text-1);
  font-size: 11px;
  line-height: 1.35;
  word-break: break-all;
}

.metadata-list {
  display: flex;
  flex-direction: column;
  gap: 14px;
  margin: 0;
}

.metadata-row {
  display: grid;
  grid-template-columns: minmax(0, 120px) minmax(0, 1fr);
  gap: 14px;
  margin: 0;
}

.metadata-row dt {
  color: var(--vp-c-text-2);
  font-size: 13px;
}

.metadata-row dd {
  margin: 0;
  color: var(--vp-c-text-1);
  font-size: 13px;
  word-break: break-word;
  text-align: right;
}

.related-section {
  margin-top: 28px;
}

.related-grid {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 18px;
}

.related-card {
  display: block;
  padding: 20px;
  border: 1px solid color-mix(in srgb, var(--vp-c-divider) 82%, white 18%);
  border-radius: 22px;
  background: radial-gradient(circle at top right, rgba(100, 108, 255, 0.1), transparent 30%), var(--vp-c-bg-soft);
  cursor: pointer;
  transition:
    transform 0.2s,
    border-color 0.2s;
  text-decoration: none;
}

.related-card:hover {
  transform: translateY(-2px);
  border-color: color-mix(in srgb, var(--vp-c-brand-1) 45%, var(--vp-c-divider));
}

.related-top {
  display: flex;
  gap: 12px;
  margin-bottom: 14px;
}

.related-icon {
  width: 48px;
  height: 48px;
  border-radius: 14px;
  object-fit: cover;
  flex-shrink: 0;
}

.related-placeholder {
  display: flex;
  align-items: center;
  justify-content: center;
  background: color-mix(in srgb, var(--vp-c-brand-1) 16%, var(--vp-c-bg-mute));
  font-size: 24px;
}

.related-title-row {
  display: flex;
  align-items: center;
  gap: 6px;
}

.related-copy h3 {
  margin: 0;
  font-size: 16px;
}

.related-copy span {
  display: inline-block;
  margin-top: 4px;
  color: var(--vp-c-text-2);
  font-size: 12px;
}

.related-card p {
  margin: 0;
  color: var(--vp-c-text-2);
  font-size: 14px;
  line-height: 1.6;
  display: -webkit-box;
  -webkit-box-orient: vertical;
  -webkit-line-clamp: 3;
  overflow: hidden;
}

.status-shell {
  display: flex;
  justify-content: center;
  padding: 40px 0;
}

.status-card {
  width: min(680px, 100%);
  padding: 28px;
  border: 1px solid var(--vp-c-divider);
  border-radius: 24px;
  background: var(--vp-c-bg-soft);
  text-align: center;
}

.status-card h1 {
  margin: 0 0 12px;
}

.status-card p {
  margin: 0 0 18px;
  color: var(--vp-c-text-2);
}

@media (max-width: 1180px) {
  .hero-card,
  .content-grid {
    grid-template-columns: 1fr;
  }

  .content-grid {
    padding-inline: 0;
  }

  .related-grid {
    grid-template-columns: 1fr;
  }

  .permissions-grid {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}

@media (max-width: 640px) {
  .hero-card,
  .content-card,
  .content-card.compact,
  .status-card {
    padding: 20px;
    border-radius: 22px;
  }

  .hero-head {
    flex-direction: column;
  }

  .hero-icon {
    width: 74px;
    height: 74px;
    border-radius: 20px;
  }

  .metadata-row {
    grid-template-columns: 1fr;
    gap: 4px;
  }

  .metadata-row dd {
    text-align: left;
  }

  .hero-stats,
  .permissions-grid,
  .permissions-grid-two {
    grid-template-columns: 1fr;
  }
}
</style>
