import { readFile, writeFile } from "node:fs/promises";
import { fileURLToPath } from "node:url";

const catalogPath = new URL("../store-plugin.json", import.meta.url);

// Prefer the declared website, falling back to the download URL for plugins with another homepage.
export function githubSource(plugin) {
  for (const value of [plugin.Website, plugin.DownloadUrl]) {
    let url;
    try { url = new URL(value); } catch { continue; }
    if (url.protocol !== "https:") continue;
    const parts = url.pathname.split("/").filter(Boolean);
    if (url.hostname === "github.com" && parts.length >= 2 && /^[\w.-]+$/.test(parts[0]) && /^[\w.-]+$/.test(parts[1])) {
      return { type: "repository", owner: parts[0], name: parts[1].replace(/\.git$/, "") };
    }
    if ((url.hostname === "gist.github.com" || url.hostname === "gist.githubusercontent.com") && parts.length >= 2 && /^[\w-]+$/.test(parts[0]) && /^[a-f\d]+$/i.test(parts[1])) {
      return { type: "gist", owner: parts[0], name: parts[1] };
    }
  }
  return null;
}

// Human-readable repository or gist name for progress output.
function formatSourceLabel(source) {
  if (source.type === "gist") return `gist:${source.owner}/${source.name}`;
  return `${source.owner}/${source.name || source.repo}`;
}

// Describe a counter change, keeping unknown distinct from zero.
export function formatStatChange(before, after) {
  if (before === undefined && after !== undefined) return `unknown -> ${after}`;
  if (before !== undefined && after === undefined) return `${before} -> unknown`;
  const delta = after - before;
  return `${before} -> ${after} (${delta > 0 ? `+${delta}` : delta})`;
}

// Fetch counts in batches; inaccessible sources stay unknown rather than appearing to have zero stars.
// onProgress receives batch and per-repository change events so long runs stay observable.
export async function fetchPluginStars(plugins, token, fetchImpl = fetch, onProgress = null) {
  const sources = plugins.map((plugin) => ({ id: plugin.Id, plugin, source: githubSource(plugin) })).filter((item) => item.source);
  const stars = {};
  for (let offset = 0; offset < sources.length; offset += 25) {
    const batch = sources.slice(offset, offset + 25);
    onProgress?.({ phase: "stars", type: "batch", start: offset + 1, end: offset + batch.length, total: sources.length });
    const fields = batch.map(({ source }, index) => {
      const owner = JSON.stringify(source.owner);
      const name = JSON.stringify(source.name);
      return source.type === "gist"
        ? `p${index}: user(login: ${owner}) { gist(name: ${name}) { stargazerCount } }`
        : `p${index}: repository(owner: ${owner}, name: ${name}) { stargazerCount }`;
    });
    const response = await fetchImpl("https://api.github.com/graphql", {
      method: "POST",
      headers: { Authorization: `Bearer ${token}`, "Content-Type": "application/json", "User-Agent": "Wox-plugin-store" },
      body: JSON.stringify({ query: `query { ${fields.join(" ")} }` }),
      signal: AbortSignal.timeout(30000),
    });
    if (!response.ok) throw new Error(`GitHub GraphQL returned HTTP ${response.status}`);
    const result = await response.json();
    const unexpectedErrors = result.errors?.filter((error) => error.type !== "NOT_FOUND") || [];
    if (unexpectedErrors.length || !result.data) throw new Error(`GitHub GraphQL: ${JSON.stringify(unexpectedErrors.length ? unexpectedErrors : result.errors)}`);
    batch.forEach(({ id, plugin, source }, index) => {
      const entry = result.data[`p${index}`];
      const count = source.type === "gist" ? entry?.gist?.stargazerCount : entry?.stargazerCount;
      if (Number.isInteger(count) && count >= 0) stars[id] = count;
      const next = Object.hasOwn(stars, id) ? stars[id] : undefined;
      if (plugin.StarCount !== next) onProgress?.({ phase: "stars", type: "change", repo: formatSourceLabel(source), before: plugin.StarCount, after: next });
    });
  }
  return stars;
}

// Only release assets have GitHub download counts; a website repository alone is insufficient.
export function releaseAssetSource(plugin) {
  let url;
  try { url = new URL(plugin.DownloadUrl); } catch { return null; }
  const parts = url.pathname.split("/").filter(Boolean);
  if (url.protocol !== "https:" || url.hostname !== "github.com" || parts.length !== 6 || parts[2] !== "releases" || !((parts[3] === "latest" && parts[4] === "download") || parts[3] === "download")) return null;
  if (!/^[\w.-]+$/.test(parts[0]) || !/^[\w.-]+$/.test(parts[1])) return null;
  try {
    return { owner: parts[0], repo: parts[1], name: decodeURIComponent(parts[5]) };
  } catch {
    return null;
  }
}

// Batch repositories and count matching assets in at most 200 releases, ordered by creation time.
export async function fetchPluginDownloads(plugins, token, fetchImpl = fetch, onProgress = null) {
  const downloads = {};
  let pending = plugins.map((plugin) => ({ id: plugin.Id, plugin, source: releaseAssetSource(plugin), cursor: null, pages: 0, total: 0, matched: false })).filter((item) => item.source);
  const total = pending.length;
  let completed = 0;
  // Called once per repository when it needs no further release pages.
  const finish = (item) => {
    completed++;
    const next = item.matched ? downloads[item.id] : undefined;
    if (item.plugin.DownloadCount !== next) onProgress?.({ phase: "downloads", type: "change", repo: formatSourceLabel({ type: "repository", owner: item.source.owner, name: item.source.repo }), before: item.plugin.DownloadCount, after: next });
  };
  while (pending.length) {
    const batch = pending.slice(0, 25);
    pending = pending.slice(25);
    onProgress?.({ phase: "downloads", type: "batch", batchSize: batch.length, completed, total });
    const fields = batch.map(({ source, cursor }, index) => {
      const after = cursor ? `, after: ${JSON.stringify(cursor)}` : "";
      return `p${index}: repository(owner: ${JSON.stringify(source.owner)}, name: ${JSON.stringify(source.repo)}) { releases(first: 100, orderBy: {field: CREATED_AT, direction: DESC}${after}) { pageInfo { hasNextPage endCursor } nodes { isDraft releaseAssets(first: 1, name: ${JSON.stringify(source.name)}) { nodes { name downloadCount } } } } }`;
    });
    const response = await fetchImpl("https://api.github.com/graphql", {
      method: "POST",
      headers: { Authorization: `Bearer ${token}`, "Content-Type": "application/json", "User-Agent": "Wox-plugin-store" },
      body: JSON.stringify({ query: `query { ${fields.join(" ")} }` }),
      signal: AbortSignal.timeout(30000),
    });
    if (!response.ok) throw new Error(`GitHub GraphQL returned HTTP ${response.status}`);
    const result = await response.json();
    const unexpectedErrors = result.errors?.filter((error) => error.type !== "NOT_FOUND") || [];
    if (unexpectedErrors.length || !result.data) throw new Error(`GitHub GraphQL: ${JSON.stringify(unexpectedErrors.length ? unexpectedErrors : result.errors)}`);
    batch.forEach((item, index) => {
      const releases = result.data[`p${index}`]?.releases;
      if (!releases) {
        finish(item);
        return;
      }
      for (const release of releases.nodes) {
        if (release.isDraft) continue;
        for (const asset of release.releaseAssets.nodes) {
          // GitHub matches release asset names without regard to case.
          if (asset.name.toLowerCase() === item.source.name.toLowerCase()) {
            if (!Number.isSafeInteger(asset.downloadCount) || asset.downloadCount < 0) throw new Error(`Invalid download count for ${item.source.owner}/${item.source.repo}/${item.source.name}`);
            item.total += asset.downloadCount;
            item.matched = true;
          }
        }
      }
      item.pages++;
      if (releases.pageInfo.hasNextPage && item.pages < 2) {
        if (!releases.pageInfo.endCursor || releases.pageInfo.endCursor === item.cursor) throw new Error("Invalid GitHub releases pagination cursor");
        item.cursor = releases.pageInfo.endCursor;
        pending.push(item);
      } else {
        if (item.matched) downloads[item.id] = item.total;
        finish(item);
      }
    });
  }
  return downloads;
}

// Update only statistics, retaining every other catalog field. Returns the plugins whose counters changed.
export function updatePluginStats(plugins, stars, downloads) {
  const changes = [];
  for (const plugin of plugins) {
    const previousStars = plugin.StarCount;
    const previousDownloads = plugin.DownloadCount;
    if (Object.hasOwn(stars, plugin.Id)) plugin.StarCount = stars[plugin.Id];
    else delete plugin.StarCount;
    if (Object.hasOwn(downloads, plugin.Id)) plugin.DownloadCount = downloads[plugin.Id];
    else delete plugin.DownloadCount;
    const starChanged = previousStars !== plugin.StarCount;
    const downloadChanged = previousDownloads !== plugin.DownloadCount;
    if (starChanged || downloadChanged) changes.push({ id: plugin.Id, starChanged, downloadChanged });
  }
  return changes;
}

if (process.argv[1] && fileURLToPath(import.meta.url) === process.argv[1]) {
  if (!process.env.GITHUB_TOKEN) throw new Error("GITHUB_TOKEN is required to fetch plugin statistics");
  const plugins = JSON.parse(await readFile(catalogPath, "utf8"));
  console.log(`Syncing stats for ${plugins.length} plugins...`);
  const log = (event) => {
    if (event.type === "change") {
      console.log(`  ${event.repo}: ${event.phase} ${formatStatChange(event.before, event.after)}`);
    } else if (event.phase === "stars") {
      console.log(`[stars] Fetching ${event.start}-${event.end}/${event.total}...`);
    } else {
      console.log(`[downloads] Fetching ${event.batchSize} repos (${event.completed}/${event.total} done)...`);
    }
  };
  const stars = await fetchPluginStars(plugins, process.env.GITHUB_TOKEN, fetch, log);
  const downloads = await fetchPluginDownloads(plugins, process.env.GITHUB_TOKEN, fetch, log);
  const changes = updatePluginStats(plugins, stars, downloads);
  console.log(changes.length ? `Updated ${changes.length} plugins (stars: ${changes.filter((c) => c.starChanged).length} changed, downloads: ${changes.filter((c) => c.downloadChanged).length} changed).` : "No stat changes.");
  await writeFile(catalogPath, `${JSON.stringify(plugins, null, 2)}\n`);
  console.log(`Fetched star counts for ${Object.keys(stars).length} and download counts for ${Object.keys(downloads).length} of ${plugins.length} plugins.`);
}
