import { onMounted, shallowRef } from "vue";
import { fetchRemotePluginCatalog } from "./remotePluginCatalog.mjs";
import storePluginData from "../../../../../store-plugin.json";

export type StorePluginPermissions = {
  Network?: string[];
  AllowCustomNetwork?: boolean;
  AllowCustomFilesystem?: boolean;
  URLSchemes?: string[];
  Capabilities?: string[];
};

export type StorePluginWidget = {
  Id: string;
  Name: string;
  Description?: string;
  Template?: string;
  SupportedOS?: string[];
};

export type StorePluginManifest = {
  Id: string;
  Name: string;
  Author: string;
  Version: string;
  MinWoxVersion?: string;
  Runtime?: string;
  Description: string;
  IconUrl?: string;
  IconEmoji?: string;
  Website?: string;
  DownloadUrl?: string;
  ScreenshotUrls?: string[];
  SupportedOS?: string[];
  DateCreated?: string;
  DateUpdated?: string;
  StarCount?: number;
  DownloadCount?: number;
  Permissions?: StorePluginPermissions;
  Widgets?: StorePluginWidget[];
  I18n?: Record<string, Record<string, string>>;
};

export type LocalizedStorePluginWidget = {
  Id: string;
  Name: string;
  Description: string;
  Template: string;
  SupportedOS: string[];
};

export type LocalizedStorePluginManifest = StorePluginManifest & {
  LocalizedName: string;
  LocalizedDescription: string;
  LocalizedWidgets: LocalizedStorePluginWidget[];
};

export function fetchStorePlugins() {
  return storePluginData as StorePluginManifest[];
}

// Keep pre-rendered content for SEO and offline fallback, then refresh from the shared catalog.
export function useStorePlugins() {
  const plugins = shallowRef(fetchStorePlugins());
  onMounted(async () => {
    try {
      plugins.value = await fetchRemotePluginCatalog();
    } catch (error) {
      console.warn("Could not refresh the plugin catalog; using the built-in snapshot.", error);
    }
  });
  return plugins;
}

export function getCurrentLangCode(lang: string) {
  const normalizedLang = (lang || "").toLowerCase();

  if (normalizedLang.startsWith("zh")) return "zh_CN";
  if (normalizedLang.startsWith("pt")) return "pt_BR";
  if (normalizedLang.startsWith("ru")) return "ru_RU";
  if (normalizedLang.startsWith("ko")) return "ko_KR";
  if (normalizedLang.startsWith("ja")) return "ja_JP";
  if (normalizedLang.startsWith("es")) return "es_ES";
  if (normalizedLang.startsWith("ar")) return "ar_SA";

  return "en_US";
}

export function translatePluginValue(plugin: StorePluginManifest, value: string | undefined, lang: string) {
  const raw = String(value || "");
  if (!raw.startsWith("i18n:")) return raw;

  const key = raw.slice(5);
  const i18n = plugin.I18n || {};
  const langCode = getCurrentLangCode(lang);

  return i18n[langCode]?.[key] || i18n.en_US?.[key] || raw;
}

export function localizePlugin(plugin: StorePluginManifest, lang: string): LocalizedStorePluginManifest {
  const localizedWidgets: LocalizedStorePluginWidget[] = (plugin.Widgets || [])
    .filter((widget) => widget && widget.Id && widget.Name)
    .map((widget) => ({
      Id: widget.Id,
      Name: translatePluginValue(plugin, widget.Name, lang),
      Description: widget.Description ? translatePluginValue(plugin, widget.Description, lang) : "",
      Template: typeof widget.Template === "string" ? widget.Template.trim().toLowerCase() : "",
      SupportedOS: Array.isArray(widget.SupportedOS) ? widget.SupportedOS.filter(Boolean) : [],
    }));
  return {
    ...plugin,
    LocalizedName: translatePluginValue(plugin, plugin.Name, lang),
    LocalizedDescription: translatePluginValue(plugin, plugin.Description, lang),
    LocalizedWidgets: localizedWidgets,
  };
}

export function englishPluginName(plugin: StorePluginManifest): string {
  return translatePluginValue(plugin, plugin.Name, "en-US");
}

export function normalizeOsLabel(os: string) {
  if (os === "Darwin") return "macOS";
  return os;
}

export function formatStoreDate(dateText: string | undefined, lang: string) {
  if (!dateText) return "";

  const normalized = dateText.replace(" ", "T");
  const parsed = new Date(normalized);
  if (Number.isNaN(parsed.getTime())) {
    return dateText.split(" ")[0] || dateText;
  }

  return new Intl.DateTimeFormat((lang || "en-US").toLowerCase(), {
    year: "numeric",
    month: "short",
    day: "numeric",
  }).format(parsed);
}

// Plugin IDs remain stable when a plugin is renamed.
export function pluginDetailPath(pluginId: string, lang: string): string {
  const prefix = lang.toLowerCase().startsWith("zh") ? "/zh" : "";
  return `${prefix}/store/plugins/${encodeURIComponent(pluginId)}.html`;
}
