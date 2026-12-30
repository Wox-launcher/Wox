export const THEME_TYPE_ORDER = ["woxview", "standard", "image"];

export function normalizeThemeType(type) {
  return String(type || "").trim().toLowerCase();
}

export function isWoxViewTheme(theme) {
  return Boolean(theme?.WoxViewTheme);
}

export function isImageTheme(theme) {
  return Boolean(theme?.ImageTheme);
}

export function isStandardTheme(theme) {
  return !isWoxViewTheme(theme) && !isImageTheme(theme);
}

// Image and WoxView are independent capabilities, so mixed themes match either filter.
export function matchesThemeType(theme, type) {
  const normalized = normalizeThemeType(type);
  if (!normalized || normalized === "all") return true;
  if (normalized === "woxview") return isWoxViewTheme(theme);
  if (normalized === "image") return isImageTheme(theme);
  if (normalized === "standard") return isStandardTheme(theme);
  return true;
}

// Resolve a manifest string to its English text; unresolved i18n keys are dropped so they never match queries.
function resolveEnglishText(item, value) {
  const raw = String(value || "");
  if (!raw) return "";
  if (raw.startsWith("i18n:")) return item?.I18n?.en_US?.[raw.slice(5)] || "";
  return raw;
}

export function matchesThemeQuery(theme, query, _lang = "en") {
  const normalizedQuery = String(query || "").trim().toLowerCase();
  if (!normalizedQuery) return true;

  // English metadata stays searchable in every locale; unresolved i18n keys are skipped.
  const candidates = [
    theme?.LocalizedName,
    theme?.LocalizedDescription,
    theme?.Author,
    resolveEnglishText(theme, theme?.Name),
    resolveEnglishText(theme, theme?.Description),
  ];

  if (isWoxViewTheme(theme)) {
    candidates.push("woxview");
  }
  if (isImageTheme(theme)) {
    candidates.push("image", "贴图");
  }
  if (isStandardTheme(theme)) {
    candidates.push("standard", "普通");
  }

  return candidates
    .filter((value) => value && !String(value).startsWith("i18n:"))
    .some((value) => String(value).toLowerCase().includes(normalizedQuery));
}

export function filterStoreThemes(themes, options = {}) {
  const { query = "", type = "all", lang = "en" } = options;
  return themes.filter((theme) => matchesThemeType(theme, type) && matchesThemeQuery(theme, query, lang));
}

function parseStoreTimestamp(date) {
  if (!date || !/^\d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2}$/.test(date)) return -Infinity;
  const value = Date.parse(`${date.replace(" ", "T")}Z`);
  return Number.isNaN(value) ? -Infinity : value;
}

function compareNames(left, right, lang) {
  return String(left?.LocalizedName || left?.Name || "").localeCompare(String(right?.LocalizedName || right?.Name || ""), lang || "en");
}

// Sort a filtered catalog without changing its source order.
export function sortStoreThemes(themes, order = "newest", lang = "en") {
  const result = [...themes];
  if (order === "newest") {
    result.sort((left, right) => {
      const createdDiff = parseStoreTimestamp(right?.DateCreated) - parseStoreTimestamp(left?.DateCreated);
      if (createdDiff !== 0) return createdDiff;
      const updatedDiff = parseStoreTimestamp(right?.DateUpdated) - parseStoreTimestamp(left?.DateUpdated);
      if (updatedDiff !== 0) return updatedDiff;
      return compareNames(left, right, lang);
    });
  } else if (order === "updated") {
    result.sort((left, right) => {
      const updatedDiff = parseStoreTimestamp(right?.DateUpdated) - parseStoreTimestamp(left?.DateUpdated);
      if (updatedDiff !== 0) return updatedDiff;
      const createdDiff = parseStoreTimestamp(right?.DateCreated) - parseStoreTimestamp(left?.DateCreated);
      if (createdDiff !== 0) return createdDiff;
      return compareNames(left, right, lang);
    });
  } else if (order === "name") {
    result.sort((left, right) => compareNames(left, right, lang));
  }
  return result;
}
