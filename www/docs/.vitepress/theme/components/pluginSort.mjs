const PREFERRED_RUNTIME_ORDER = ["wasm", "nodejs", "python", "script"];

const CAPABILITY_ORDER = [
  "ai",
  "clipboard_write",
  "query_env",
  "screenshot",
  "os_permission",
  "window",
  "plugin_tools",
  "open_url",
  "alarm",
  "audio",
  "filesystem_read",
  "open_folder",
];

const CAPABILITY_COPY = {
  ai: {
    en: {
      title: "Large Language Model (LLM)",
      description: "Uses a configured AI model through Wox to provide results.",
    },
    zh: {
      title: "大语言模型 (LLM)",
      description: "通过 Wox 中配置的大语言模型生成或处理结果。",
    },
  },
  clipboard_write: {
    en: {
      title: "Write to clipboard",
      description: "Can copy text or images to your system clipboard.",
    },
    zh: {
      title: "写入剪贴板",
      description: "允许向系统剪贴板写入文本或图片。",
    },
  },
  query_env: {
    en: {
      title: "Access to the current query environment",
      description: "Can read requested details such as the active window title or browser URL when you run a query.",
    },
    zh: {
      title: "访问当前查询的环境信息",
      description: "发起查询时，插件可以读取它申请的环境信息，例如活动窗口标题或浏览器当前网址。",
    },
  },
  screenshot: {
    en: {
      title: "Screenshot",
      description: "Can request screen capture through Wox.",
    },
    zh: {
      title: "截图",
      description: "允许通过 Wox 发起屏幕截图。",
    },
  },
  os_permission: {
    en: {
      title: "OS permissions",
      description: "Can check or request operating system permissions.",
    },
    zh: {
      title: "系统权限",
      description: "允许检查或请求操作系统权限。",
    },
  },
  window: {
    en: {
      title: "Plugin windows",
      description: "Can open custom plugin windows.",
    },
    zh: {
      title: "插件窗口",
      description: "允许打开自定义插件窗口。",
    },
  },
  plugin_tools: {
    en: {
      title: "Plugin tools",
      description: "Can list and invoke tools provided by other plugins.",
    },
    zh: {
      title: "插件工具",
      description: "允许列出并调用其他插件提供的工具。",
    },
  },
  open_url: {
    en: {
      title: "Open URLs",
      description: "Can open web URLs in your default browser.",
    },
    zh: {
      title: "打开链接",
      description: "允许在默认浏览器中打开网页链接。",
    },
  },
  alarm: {
    en: {
      title: "Alarms",
      description: "Can schedule timers and alarms that wake this plugin in the background, even after Wox restarts.",
    },
    zh: {
      title: "闹钟与定时唤醒",
      description: "允许注册定时器和闹钟，在后台或 Wox 重启后按时唤醒此插件。",
    },
  },
  audio: {
    en: {
      title: "Play audio",
      description: "Can play packaged audio files and stream online audio.",
    },
    zh: {
      title: "播放音频",
      description: "允许播放插件自带的音频文件或在线音频流。",
    },
  },
  filesystem_read: {
    en: {
      title: "Read selected folders",
      description: "Read files and folders inside directories you configure in this plugin's settings.",
    },
    zh: {
      title: "读取选定目录",
      description: "读取你在此插件设置中配置的目录内的文件和文件夹。",
    },
  },
  open_folder: {
    en: {
      title: "Open selected folders",
      description: "Open directories you configure in this plugin's settings in your file manager or supported editors.",
    },
    zh: {
      title: "打开选定目录",
      description: "在文件管理器或支持的编辑器中打开你在此插件设置中配置的目录。",
    },
  },
};

// Build human-readable sandbox permission items matching Wox Core's Privacy section.
export function buildWasmPermissionItems(plugin, lang = "en") {
  if (!isWasmPlugin(plugin)) return [];

  const isZh = String(lang || "").toLowerCase().startsWith("zh");
  const permissions = plugin?.Permissions || {};
  const network = Array.isArray(permissions.Network) ? permissions.Network.filter(Boolean) : [];
  const urlSchemes = Array.isArray(permissions.URLSchemes) ? permissions.URLSchemes.filter(Boolean) : [];
  const rawCapabilities = Array.isArray(permissions.Capabilities) ? permissions.Capabilities : [];
  const allowCustomNetwork = Boolean(permissions.AllowCustomNetwork);
  const allowCustomFilesystem = Boolean(permissions.AllowCustomFilesystem);

  const items = [];

  if (network.length > 0) {
    items.push({
      key: "network",
      title: isZh ? "网络访问" : "Network access",
      description: isZh ? "插件已声明可通过 Wox 访问以下域名。" : "The plugin declares these domains for HTTP requests through Wox.",
      entries: network,
      tone: "default",
    });
  } else if (!allowCustomNetwork) {
    items.push({
      key: "network-none",
      title: isZh ? "网络访问" : "Network access",
      description: isZh ? "未声明网络权限，所有 HTTP 请求均被拦截。" : "No network access declared. All HTTP requests are blocked.",
      entries: [],
      tone: "safe",
    });
  }

  if (allowCustomNetwork) {
    items.push({
      key: "custom-network",
      title: isZh ? "自定义网络域名" : "Custom network domains",
      description: isZh
        ? "运行时可按需请求你授权访问其他域名，授权后可随时在设置中撤销。"
        : "May request your approval to access additional domains at runtime, which can be revoked anytime in Settings.",
      entries: [],
      tone: "default",
    });
  }

  if (urlSchemes.length > 0) {
    items.push({
      key: "url-schemes",
      title: isZh ? "自定义协议链接" : "Custom URL schemes",
      description: isZh ? "允许打开以下应用协议链接：" : "Can open links handled by these apps:",
      entries: urlSchemes,
      tone: "default",
    });
  }

  if (allowCustomFilesystem) {
    items.push({
      key: "custom-filesystem",
      title: isZh ? "自定义文件与文件夹访问" : "Custom file & folder access",
      description: isZh
        ? "运行时可按需请求你授权读取特定文件或文件夹，授权后可随时在设置中撤销。"
        : "May request your approval to read specific files or folders at runtime, which can be revoked anytime in Settings.",
      entries: [],
      tone: "default",
    });
  }

  const capabilitySet = new Set(
    rawCapabilities
      .map((cap) => String(cap || "").trim().toLowerCase())
      .filter(Boolean),
  );
  const orderedCapabilities = [
    ...CAPABILITY_ORDER.filter((cap) => capabilitySet.has(cap)),
    ...[...capabilitySet].filter((cap) => !CAPABILITY_ORDER.includes(cap)).sort(),
  ];

  for (const cap of orderedCapabilities) {
    const copy = CAPABILITY_COPY[cap];
    items.push({
      key: `cap:${cap}`,
      title: copy ? (isZh ? copy.zh.title : copy.en.title) : cap,
      description: copy ? (isZh ? copy.zh.description : copy.en.description) : "",
      entries: [],
      tone: "default",
    });
  }

  return items;
}

export function normalizePluginRuntime(runtime) {
  return String(runtime || "").trim().toLowerCase();
}

export function isWasmPlugin(plugin) {
  return normalizePluginRuntime(plugin?.Runtime) === "wasm";
}

export function hasWidgets(plugin) {
  return Array.isArray(plugin?.Widgets) && plugin.Widgets.length > 0;
}

export function formatPluginRuntime(runtime, lang = "en") {
  const normalized = normalizePluginRuntime(runtime);
  const isZh = String(lang || "").toLowerCase().startsWith("zh");

  if (normalized === "wasm") return "WASM";
  if (normalized === "nodejs") return "Node.js";
  if (normalized === "python") return "Python";
  if (normalized === "script") return isZh ? "脚本" : "Script";
  if (normalized === "go") return "Go";
  return String(runtime || "").trim().toUpperCase();
}

// Return unique runtimes present in the catalog with WASM promoted first.
export function getPluginRuntimeKeys(plugins) {
  const found = new Set();
  for (const plugin of plugins) {
    const runtime = normalizePluginRuntime(plugin?.Runtime);
    if (runtime) found.add(runtime);
  }
  const ordered = PREFERRED_RUNTIME_ORDER.filter((runtime) => found.has(runtime));
  const extras = [...found].filter((runtime) => !PREFERRED_RUNTIME_ORDER.includes(runtime)).sort();
  return [...ordered, ...extras];
}

// Resolve a manifest string to its English text; unresolved i18n keys are dropped so they never match queries.
function resolveEnglishText(item, value) {
  const raw = String(value || "");
  if (!raw) return "";
  if (raw.startsWith("i18n:")) return item?.I18n?.en_US?.[raw.slice(5)] || "";
  return raw;
}

export function matchesPluginQuery(plugin, query, lang = "en") {
  const normalizedQuery = String(query || "").trim().toLowerCase();
  if (!normalizedQuery) return true;

  const runtimeLabel = formatPluginRuntime(plugin?.Runtime, lang);
  // English metadata stays searchable in every locale.
  const candidates = [
    plugin?.LocalizedName,
    plugin?.LocalizedDescription,
    plugin?.Author,
    plugin?.Runtime,
    runtimeLabel,
    resolveEnglishText(plugin, plugin?.Name),
    resolveEnglishText(plugin, plugin?.Description),
    formatPluginRuntime(plugin?.Runtime, "en"),
  ];
  if (hasWidgets(plugin)) {
    candidates.push("widget", "widgets", "小组件");
    const widgets = Array.isArray(plugin?.LocalizedWidgets) ? plugin.LocalizedWidgets : plugin.Widgets;
    for (const widget of widgets) {
      candidates.push(widget?.Name, widget?.Description);
    }
    for (const widget of plugin.Widgets) {
      candidates.push(resolveEnglishText(plugin, widget?.Name), resolveEnglishText(plugin, widget?.Description));
    }
  }
  return candidates.filter(Boolean).some((value) => String(value).toLowerCase().includes(normalizedQuery));
}

export function filterStorePlugins(plugins, options = {}) {
  const { query = "", runtime = "all", widgetsOnly = false, lang = "en" } = options;
  const normalizedRuntime = normalizePluginRuntime(runtime);
  return plugins.filter((plugin) => {
    if (normalizedRuntime && normalizedRuntime !== "all" && normalizePluginRuntime(plugin?.Runtime) !== normalizedRuntime) {
      return false;
    }
    if (widgetsOnly && !hasWidgets(plugin)) {
      return false;
    }
    return matchesPluginQuery(plugin, query, lang);
  });
}

// Sort a filtered catalog without changing its source order.
export function sortStorePlugins(plugins, order, lang) {
  const result = [...plugins];
  if (order === "recommended") {
    // Promote sandboxed WASM plugins first, then rank by popularity.
    result.sort((left, right) => {
      const wasmDiff = Number(isWasmPlugin(right)) - Number(isWasmPlugin(left));
      if (wasmDiff !== 0) return wasmDiff;
      const downloadDiff = (right.DownloadCount ?? -1) - (left.DownloadCount ?? -1);
      if (downloadDiff !== 0) return downloadDiff;
      const starDiff = (right.StarCount ?? -1) - (left.StarCount ?? -1);
      if (starDiff !== 0) return starDiff;
      return String(left.LocalizedName || left.Name || "").localeCompare(String(right.LocalizedName || right.Name || ""), lang || "en");
    });
  } else if (order === "name") {
    result.sort((left, right) => left.LocalizedName.localeCompare(right.LocalizedName, lang || "en"));
  } else if (order === "updated") {
    const updatedAt = (plugin) => {
      const date = plugin.DateUpdated;
      if (!date || !/^\d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2}$/.test(date)) return -Infinity;
      const value = Date.parse(`${date.replace(" ", "T")}Z`);
      return Number.isNaN(value) ? -Infinity : value;
    };
    result.sort((left, right) => updatedAt(right) - updatedAt(left));
  } else if (order === "stars" || order === "downloads") {
    const key = order === "stars" ? "StarCount" : "DownloadCount";
    result.sort((left, right) => (right[key] ?? -1) - (left[key] ?? -1));
  }
  return result;
}
