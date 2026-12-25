package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/url"
	"os"
	"path"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/Masterminds/semver/v3"
	"github.com/imroc/req/v3"
	"github.com/tidwall/sjson"
)

type catalogPermissions struct {
	Network               []string `json:",omitempty"`
	Capabilities          []string `json:",omitempty"`
	AllowCustomNetwork    bool     `json:",omitempty"`
	AllowCustomFilesystem bool     `json:",omitempty"`
	URLSchemes            []string `json:",omitempty"`
	WriteExtensions       []string `json:",omitempty"`
}

type catalogWidget struct {
	Id          string
	Name        string
	Description string   `json:",omitempty"`
	Template    string   `json:",omitempty"`
	SupportedOS []string `json:",omitempty"`
}

// should be same as StorePluginManifest in store.go
type storePluginManifest struct {
	Id              string
	Name            string // supported i18n
	Author          string
	Version         string
	MinWoxVersion   string
	Runtime         string
	Description     string // supported i18n
	IconUrl         string
	Icon            json.RawMessage `json:",omitempty"`
	iconSVG         string
	IconEmoji       string
	Website         string
	DownloadUrl     string
	ScreenshotUrls  []string
	SupportedOS     []string
	DateCreated     string
	DateUpdated     string
	TriggerKeywords []string            `json:",omitempty"`
	Permissions     *catalogPermissions `json:",omitempty"`
	Widgets         []catalogWidget     `json:",omitempty"`

	// I18n holds inline translations for the store manifest.
	// Map structure: langCode -> key -> translatedValue
	// Example: {"en_US": {"plugin_name": "Hello"}, "zh_CN": {"plugin_name": "你好"}}
	I18n map[string]map[string]string
}

func runPlugin() {
	err := checkPluginNewVersion()
	if err != nil {
		fmt.Println("Check plugin new version err: " + err.Error())
		os.Exit(1)
	}
}

func checkPluginNewVersion() error {
	fileStr, err := os.ReadFile("../store-plugin.json")
	if err != nil {
		return err
	}

	updated, err := updatePluginStore(&http.Client{Timeout: 30 * time.Second}, fileStr, getLatestPluginMetadata, getPluginRelease)
	if err != nil {
		return err
	}
	if !bytes.Equal(fileStr, updated) {
		formatted, err := formatStoreJSON(updated)
		if err != nil {
			return err
		}
		return os.WriteFile("../store-plugin.json", formatted, 0644)
	}
	return nil
}

// formatStoreJSON normalizes indentation after sjson edits so new fields do not stay on a single line.
func formatStoreJSON(raw []byte) ([]byte, error) {
	var buf bytes.Buffer
	// json.Indent preserves trailing whitespace, so strip it before adding the final newline.
	if err := json.Indent(&buf, bytes.TrimRight(raw, " \t\r\n"), "", "  "); err != nil {
		return nil, fmt.Errorf("indent store json: %w", err)
	}
	buf.WriteByte('\n')
	return buf.Bytes(), nil
}

// updatePluginStore synchronizes artifact metadata and artwork without rewriting unrelated catalog fields.
func updatePluginStore(iconClient *http.Client, fileStr []byte, loadMetadata func(string) (storePluginManifest, error), loadRelease func(string) (*pluginRelease, error)) ([]byte, error) {
	var plugins []storePluginManifest
	unmarshalErr := json.Unmarshal(fileStr, &plugins)
	if unmarshalErr != nil {
		return nil, fmt.Errorf("unmarshal plugin store json err: %s", unmarshalErr.Error())
	}

	for index, plugin := range plugins {
		// Read both versions from the artifact users actually install. Release tags
		// can differ from plugin.json, especially when DownloadUrl pins a release.
		metadata, metadataErr := loadMetadata(plugin.DownloadUrl)
		if metadataErr != nil {
			fmt.Printf("[%s] Get latest plugin metadata err: %s\n", plugin.Name, metadataErr.Error())
			continue
		}
		if metadata.Id != plugin.Id {
			fmt.Printf("[%s] Plugin metadata Id %q does not match store Id %q\n", plugin.Name, metadata.Id, plugin.Id)
			continue
		}

		existVersion, existVersionErr := semver.NewVersion(plugin.Version)
		if existVersionErr != nil {
			fmt.Printf("[%s] Parse exist version err: %s", plugin.Name, existVersionErr.Error())
			continue
		}

		currentVersion, currentVersionErr := semver.NewVersion(metadata.Version)
		if currentVersionErr != nil {
			fmt.Printf("[%s] Parse new version err: %s", plugin.Name, currentVersionErr.Error())
			continue
		}

		// Match the core's compatibility default for older artifacts that omit this field.
		minimum := strings.TrimSpace(metadata.MinWoxVersion)
		if minimum == "" {
			minimum = "2.0.0"
		}
		if _, err := semver.NewVersion(minimum); err != nil {
			fmt.Printf("[%s] Parse MinWoxVersion err: %s\n", plugin.Name, err.Error())
			continue
		}

		newRuntime := strings.TrimSpace(metadata.Runtime)
		runtimeChange := newRuntime != "" && !strings.EqualFold(plugin.Runtime, newRuntime)
		permissionChange := (strings.EqualFold(metadata.Runtime, "WASM") && !reflect.DeepEqual(plugin.Permissions, metadata.Permissions)) || (!strings.EqualFold(metadata.Runtime, "WASM") && plugin.Permissions != nil)
		normalizedWidgets := normalizeCatalogWidgets(metadata.Widgets)
		widgetsChange := !reflect.DeepEqual(normalizeCatalogWidgets(plugin.Widgets), normalizedWidgets)
		normalizedTriggers := normalizeTriggerKeywords(metadata.TriggerKeywords)
		triggersChange := (len(normalizedTriggers) > 0 || len(plugin.TriggerKeywords) > 0) &&
			!slices.Equal(normalizeTriggerKeywords(plugin.TriggerKeywords), normalizedTriggers)
		mergedI18n, widgetI18nChange := mergeWidgetI18n(plugin.I18n, metadata.I18n, normalizedWidgets)
		if currentVersion.LessThan(existVersion) {
			continue
		}
		// A tag can differ from the manifest version. Resolve it even for same-version
		// repairs, but do not let an icon lookup failure block other metadata repairs.
		upgrading := currentVersion.GreaterThan(existVersion)
		iconBase := plugin.taggedIconBase()
		var release *pluginRelease
		if upgrading || (iconBase != "" && metadata.iconSVG != "") {
			var releaseErr error
			release, releaseErr = loadRelease(plugin.DownloadUrl)
			if releaseErr != nil {
				fmt.Printf("[%s] Get plugin release err: %s\n", plugin.Name, releaseErr)
				if upgrading {
					continue
				}
				release = nil
			}
		}
		// Equal versions must still repair compatibility metadata missed by older CI runs.
		metadataChange := minimum != plugin.MinWoxVersion || permissionChange || runtimeChange || widgetsChange ||
			triggersChange || widgetI18nChange
		if upgrading || metadataChange {
			updatedAt := plugin.DateUpdated
			if upgrading {
				if release == nil {
					// Downloads without a GitHub release retain their existing update-time behavior.
					updatedAt = time.Now().UTC().Format("2006-01-02 15:04:05")
				} else {
					// A latest URL can change between requests; verify the timestamp belongs to the artifact we inspected.
					pinned, pinnedErr := loadMetadata(release.DownloadURL)
					if pinnedErr != nil || pinned.Id != metadata.Id || pinned.Version != metadata.Version ||
						pinned.MinWoxVersion != metadata.MinWoxVersion || !strings.EqualFold(pinned.Runtime, metadata.Runtime) ||
						!reflect.DeepEqual(pinned.Permissions, metadata.Permissions) || !reflect.DeepEqual(normalizeCatalogWidgets(pinned.Widgets), normalizedWidgets) ||
						!slices.Equal(normalizeTriggerKeywords(pinned.TriggerKeywords), normalizedTriggers) || (iconBase != "" && pinned.iconSVG != metadata.iconSVG) {
						fmt.Printf("[%s] Release artifact changed or could not be verified: %v\n", plugin.Name, pinnedErr)
						continue
					}
					updatedAt = release.PublishedAt.UTC().Format("2006-01-02 15:04:05")
				}
			}

			// Update only the fields we need, keeping the original JSON structure
			// (avoid marshaling the whole manifest which would introduce missing optional fields).
			updatedBytes, setErr := sjson.SetBytes(fileStr, fmt.Sprintf("%d.Version", index), currentVersion.String())
			if setErr != nil {
				return nil, fmt.Errorf("set Version err: %w", setErr)
			}
			updatedBytes, setErr = sjson.SetBytes(updatedBytes, fmt.Sprintf("%d.MinWoxVersion", index), minimum)
			if setErr != nil {
				return nil, fmt.Errorf("set MinWoxVersion err: %w", setErr)
			}
			updatedBytes, setErr = sjson.SetBytes(updatedBytes, fmt.Sprintf("%d.DateUpdated", index), updatedAt)
			if setErr != nil {
				return nil, fmt.Errorf("set DateUpdated err: %w", setErr)
			}
			if runtimeChange {
				updatedBytes, setErr = sjson.SetBytes(updatedBytes, fmt.Sprintf("%d.Runtime", index), newRuntime)
				if setErr != nil {
					return nil, fmt.Errorf("set Runtime err: %w", setErr)
				}
			}
			if permissionChange {
				key := fmt.Sprintf("%d.Permissions", index)
				if !strings.EqualFold(metadata.Runtime, "WASM") || metadata.Permissions == nil {
					updatedBytes, setErr = sjson.DeleteBytes(updatedBytes, key)
				} else {
					updatedBytes, setErr = sjson.SetBytes(updatedBytes, key, metadata.Permissions)
				}
				if setErr != nil {
					return nil, setErr
				}
			}
			if widgetsChange {
				key := fmt.Sprintf("%d.Widgets", index)
				if len(normalizedWidgets) == 0 {
					updatedBytes, setErr = sjson.DeleteBytes(updatedBytes, key)
				} else {
					updatedBytes, setErr = sjson.SetBytes(updatedBytes, key, normalizedWidgets)
				}
				if setErr != nil {
					return nil, fmt.Errorf("set Widgets err: %w", setErr)
				}
			}
			if triggersChange {
				key := fmt.Sprintf("%d.TriggerKeywords", index)
				if len(normalizedTriggers) == 0 {
					updatedBytes, setErr = sjson.DeleteBytes(updatedBytes, key)
				} else {
					updatedBytes, setErr = sjson.SetBytes(updatedBytes, key, normalizedTriggers)
				}
				if setErr != nil {
					return nil, fmt.Errorf("set TriggerKeywords err: %w", setErr)
				}
			}
			if widgetI18nChange {
				updatedBytes, setErr = sjson.SetBytes(updatedBytes, fmt.Sprintf("%d.I18n", index), mergedI18n)
				if setErr != nil {
					return nil, fmt.Errorf("set I18n err: %w", setErr)
				}
			}
			fileStr = updatedBytes

			fmt.Printf("[%s] Exist version: %s, New version: %s, MinWoxVersion: %s -> %s, update found\n", plugin.Name, existVersion, currentVersion, plugin.MinWoxVersion, minimum)
		} else {
			fmt.Printf("[%s] Exist version: %s, New version: %s\n", plugin.Name, existVersion, currentVersion)
		}

		// Icon-only changes must leave the published date and version untouched.
		iconURL, err := plugin.catalogIcon(iconClient, metadata, iconBase, release)
		if err != nil {
			fmt.Printf("[%s] Keeping current icon: %v\n", plugin.Name, err)
			continue
		}
		if iconURL != "" {
			fileStr, err = sjson.SetBytes(fileStr, fmt.Sprintf("%d.IconUrl", index), iconURL)
			if err != nil {
				return nil, fmt.Errorf("set IconUrl: %w", err)
			}
		}
	}

	// Use the final widget declarations, including unchanged entries whose downloads failed.
	return pruneStoreI18n(fileStr)
}

// catalogI18n keeps translations referenced by the published catalog, independent of plugin internals.
func (p storePluginManifest) catalogI18n() (map[string]map[string]string, bool) {
	keys := referencedWidgetI18nKeys(p.Widgets)
	for _, text := range []string{p.Name, p.Description} {
		if key, ok := strings.CutPrefix(text, "i18n:"); ok && key != "" {
			keys = append(keys, key)
		}
	}

	kept := make(map[string]map[string]string)
	for locale, translations := range p.I18n {
		filtered := maps.Clone(translations)
		maps.DeleteFunc(filtered, func(key, _ string) bool { return !slices.Contains(keys, key) })
		if len(filtered) > 0 {
			kept[locale] = filtered
		}
	}
	if len(kept) == 0 {
		return nil, p.I18n != nil
	}
	return kept, !reflect.DeepEqual(kept, p.I18n)
}

// pruneStoreI18n edits only I18n so cleanup never changes release dates or unrelated fields.
func pruneStoreI18n(raw []byte) ([]byte, error) {
	var plugins []storePluginManifest
	if err := json.Unmarshal(raw, &plugins); err != nil {
		return nil, err
	}
	for index, plugin := range plugins {
		kept, changed := plugin.catalogI18n()
		if !changed {
			continue
		}
		path := fmt.Sprintf("%d.I18n", index)
		var err error
		if len(kept) == 0 {
			raw, err = sjson.DeleteBytes(raw, path)
		} else {
			raw, err = sjson.SetBytes(raw, path, kept)
		}
		if err != nil {
			return nil, fmt.Errorf("prune %s: %w", path, err)
		}
	}
	return raw, nil
}

type pluginRelease struct {
	TagName     string
	DownloadURL string
	PublishedAt time.Time
}

// getPluginRelease resolves a GitHub release asset to its fixed URL and publication time.
func getPluginRelease(downloadURL string) (*pluginRelease, error) {
	return fetchPluginRelease(downloadURL, "https://api.github.com", &http.Client{Timeout: time.Minute})
}

// Use the workflow token only for GitHub API lookups. Public asset URLs
// must remain accessible without credentials.
func getPluginGitHubAPI(client *http.Client, endpoint string) (*http.Response, error) {
	request, err := http.NewRequest(http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	request.Header.Set("Accept", "application/vnd.github+json")
	request.Header.Set("User-Agent", "Wox-plugin-store")
	if token := os.Getenv("GITHUB_TOKEN"); token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}
	return client.Do(request)
}

// fetchPluginRelease returns nil for non-release URLs, which have no release date.
func fetchPluginRelease(downloadURL, apiBase string, client *http.Client) (*pluginRelease, error) {
	u, err := url.Parse(downloadURL)
	if err != nil || u.Scheme != "https" || u.Host != "github.com" {
		return nil, nil
	}
	parts := strings.Split(strings.Trim(u.EscapedPath(), "/"), "/")
	if len(parts) != 6 || parts[2] != "releases" {
		return nil, nil
	}
	var endpoint string
	switch {
	case parts[3] == "latest" && parts[4] == "download":
		endpoint = "latest"
	case parts[3] == "download":
		endpoint = "tags/" + parts[4]
	default:
		return nil, nil
	}
	assetName, err := url.PathUnescape(parts[5])
	if err != nil {
		return nil, err
	}
	response, err := getPluginGitHubAPI(client, apiBase+"/repos/"+parts[0]+"/"+parts[1]+"/releases/"+endpoint)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GitHub release: HTTP %d", response.StatusCode)
	}
	var release struct {
		TagName     string `json:"tag_name"`
		PublishedAt string `json:"published_at"`
		Draft       bool   `json:"draft"`
		Assets      []struct {
			Name string `json:"name"`
		} `json:"assets"`
	}
	if err := json.NewDecoder(response.Body).Decode(&release); err != nil {
		return nil, err
	}
	published, err := time.Parse(time.RFC3339, release.PublishedAt)
	if err != nil || release.Draft || release.TagName == "" {
		return nil, fmt.Errorf("release has no valid publication time or tag")
	}
	for _, asset := range release.Assets {
		if strings.EqualFold(asset.Name, assetName) {
			return &pluginRelease{
				TagName:     release.TagName,
				DownloadURL: "https://github.com/" + parts[0] + "/" + parts[1] + "/releases/download/" + url.PathEscape(release.TagName) + "/" + url.PathEscape(asset.Name),
				PublishedAt: published,
			}, nil
		}
	}
	return nil, fmt.Errorf("release does not contain asset %q", assetName)
}

// getLatestPluginMetadata reads packaged or inline metadata from the catalog's download URL.
func getLatestPluginMetadata(downloadURL string) (storePluginManifest, error) {
	parsedURL, err := url.Parse(downloadURL)
	if err != nil || (parsedURL.Scheme != "https" && parsedURL.Scheme != "http") || parsedURL.Host == "" {
		return storePluginManifest{}, fmt.Errorf("invalid plugin download URL %q", downloadURL)
	}
	response, err := req.C().SetTimeout(time.Minute).R().Get(downloadURL)
	if err != nil {
		return storePluginManifest{}, err
	}
	if !response.IsSuccessState() {
		return storePluginManifest{}, fmt.Errorf("download plugin: HTTP %d", response.StatusCode)
	}
	content := response.Bytes()
	var metadata storePluginManifest
	if strings.HasSuffix(strings.ToLower(parsedURL.Path), ".wox") {
		archive, err := zip.NewReader(bytes.NewReader(content), int64(len(content)))
		if err != nil {
			return metadata, fmt.Errorf("open plugin package: %w", err)
		}
		for _, file := range archive.File {
			if file.Name != "plugin.json" {
				continue
			}
			reader, err := file.Open()
			if err != nil {
				return metadata, err
			}
			defer reader.Close()
			content, err = io.ReadAll(reader)
			if err != nil {
				return metadata, err
			}
			if err := json.Unmarshal(content, &metadata); err != nil {
				return metadata, fmt.Errorf("parse plugin.json: %w", err)
			}
			if strings.EqualFold(metadata.Runtime, "WASM") {
				var declaration struct{ Features []struct{ Name string } }
				if err := json.Unmarshal(content, &declaration); err != nil {
					return metadata, err
				}
				for _, feature := range declaration.Features {
					var cap string
					switch strings.ToLower(feature.Name) {
					case "ai":
						cap = "ai"
					case "queryenv":
						cap = "query_env"
					default:
						continue
					}
					if metadata.Permissions == nil {
						metadata.Permissions = &catalogPermissions{}
					}
					if !slices.Contains(metadata.Permissions.Capabilities, cap) {
						metadata.Permissions.Capabilities = append(metadata.Permissions.Capabilities, cap)
					}
				}
			}
			metadata.iconSVG = artifactSVG(metadata.Icon, archive)
			metadata.Widgets = normalizeCatalogWidgets(metadata.Widgets)
			if len(referencedWidgetI18nKeys(metadata.Widgets)) > 0 {
				mergeArchiveLangI18n(archive, &metadata)
			}
			return metadata, nil
		}
		return metadata, fmt.Errorf("plugin.json not found in package")
	}

	// Only the leading comment block is metadata; later source code can contain
	// unrelated JSON. Read the whole header because translations can exceed 20 lines.
	var header strings.Builder
headerLines:
	for _, line := range strings.Split(strings.TrimPrefix(string(content), "\uFEFF"), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || (header.Len() == 0 && strings.HasPrefix(line, "#!")) {
			continue
		}
		switch {
		case strings.HasPrefix(line, "#"):
			line = strings.TrimPrefix(line, "#")
		case strings.HasPrefix(line, "//"):
			line = strings.TrimPrefix(line, "//")
		default:
			break headerLines
		}
		header.WriteString(line)
		header.WriteByte('\n')
	}

	start := strings.Index(header.String(), "{")
	if start < 0 {
		return metadata, fmt.Errorf("JSON metadata not found in plugin header")
	}
	if err := json.NewDecoder(strings.NewReader(header.String()[start:])).Decode(&metadata); err != nil {
		return metadata, fmt.Errorf("parse inline plugin metadata: %w", err)
	}
	metadata.iconSVG = artifactSVG(metadata.Icon, nil)
	metadata.Widgets = normalizeCatalogWidgets(metadata.Widgets)
	return metadata, nil
}

// normalizeTriggerKeywords trims entries and deduplicates case-insensitively while preserving order.
func normalizeTriggerKeywords(keywords []string) []string {
	if len(keywords) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(keywords))
	normalized := make([]string, 0, len(keywords))
	for _, raw := range keywords {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			continue
		}
		key := strings.ToLower(trimmed)
		if _, exists := seen[key]; exists {
			continue
		}
		seen[key] = struct{}{}
		normalized = append(normalized, trimmed)
	}
	if len(normalized) == 0 {
		return nil
	}
	return normalized
}

// normalizeCatalogWidgets drops invalid entries and canonicalizes OS names for store-plugin.json.
func normalizeCatalogWidgets(widgets []catalogWidget) []catalogWidget {
	if len(widgets) == 0 {
		return nil
	}
	normalized := make([]catalogWidget, 0, len(widgets))
	for _, w := range widgets {
		id := strings.TrimSpace(w.Id)
		name := strings.TrimSpace(w.Name)
		if id == "" || name == "" {
			continue
		}
		var supportedOS []string
		for _, osName := range w.SupportedOS {
			canonical := canonicalStoreOS(osName)
			if canonical != "" && !slices.Contains(supportedOS, canonical) {
				supportedOS = append(supportedOS, canonical)
			}
		}
		normalized = append(normalized, catalogWidget{
			Id:          id,
			Name:        name,
			Description: strings.TrimSpace(w.Description),
			Template:    canonicalWidgetTemplate(w.Template),
			SupportedOS: supportedOS,
		})
	}
	if len(normalized) == 0 {
		return nil
	}
	return normalized
}

func canonicalWidgetTemplate(name string) string {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "stats", "gauges", "charts", "list", "status", "timer", "media":
		return strings.ToLower(strings.TrimSpace(name))
	default:
		return ""
	}
}

func canonicalStoreOS(name string) string {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "windows":
		return "Windows"
	case "darwin", "macos":
		return "Darwin"
	case "linux":
		return "Linux"
	default:
		return strings.TrimSpace(name)
	}
}

// referencedWidgetI18nKeys collects i18n keys referenced by published widget names or descriptions.
func referencedWidgetI18nKeys(widgets []catalogWidget) []string {
	var keys []string
	for _, w := range widgets {
		for _, text := range []string{w.Name, w.Description} {
			if key, ok := strings.CutPrefix(text, "i18n:"); ok && key != "" && !slices.Contains(keys, key) {
				keys = append(keys, key)
			}
		}
	}
	return keys
}

// mergeArchiveLangI18n reads lang/<locale>.json files inside a .wox archive into metadata.I18n
// so store-plugin.json can resolve widget i18n keys defined outside plugin.json.
func mergeArchiveLangI18n(archive *zip.Reader, metadata *storePluginManifest) {
	for _, file := range archive.File {
		if file.FileInfo().IsDir() || path.Dir(file.Name) != "lang" || path.Ext(file.Name) != ".json" {
			continue
		}
		langCode := strings.TrimSuffix(path.Base(file.Name), ".json")
		if langCode == "" {
			continue
		}
		reader, err := file.Open()
		if err != nil {
			continue
		}
		raw, err := io.ReadAll(reader)
		_ = reader.Close()
		if err != nil {
			continue
		}
		flattened, err := flattenCatalogI18nJSON(raw)
		if err != nil || len(flattened) == 0 {
			continue
		}
		if metadata.I18n == nil {
			metadata.I18n = map[string]map[string]string{}
		}
		if metadata.I18n[langCode] == nil {
			metadata.I18n[langCode] = map[string]string{}
		}
		for k, v := range flattened {
			metadata.I18n[langCode][k] = v
		}
	}
}

func flattenCatalogI18nJSON(content []byte) (map[string]string, error) {
	var data any
	if err := json.Unmarshal(content, &data); err != nil {
		return nil, err
	}
	flattened := map[string]string{}
	var walk func(prefix string, value any)
	walk = func(prefix string, value any) {
		switch v := value.(type) {
		case map[string]any:
			for key, child := range v {
				next := key
				if prefix != "" {
					next = prefix + "." + key
				}
				walk(next, child)
			}
		case string:
			if prefix != "" {
				flattened[prefix] = v
			}
		}
	}
	walk("", data)
	return flattened, nil
}

// mergeWidgetI18n copies only i18n keys referenced by widgets from the artifact into the store entry's I18n map.
func mergeWidgetI18n(existing, incoming map[string]map[string]string, widgets []catalogWidget) (map[string]map[string]string, bool) {
	keys := referencedWidgetI18nKeys(widgets)
	if len(keys) == 0 || len(incoming) == 0 {
		return existing, false
	}
	changed := false
	merged := make(map[string]map[string]string, len(existing))
	for lang, entries := range existing {
		merged[lang] = maps.Clone(entries)
	}
	for lang, entries := range incoming {
		for _, key := range keys {
			val, ok := entries[key]
			if !ok || val == "" {
				continue
			}
			if merged[lang] == nil {
				merged[lang] = map[string]string{}
			}
			if merged[lang][key] != val {
				merged[lang][key] = val
				changed = true
			}
		}
	}
	return merged, changed
}

func getLatestGistVersion(downloadUrl string) (string, error) {
	if downloadUrl == "" {
		return "", fmt.Errorf("downloadUrl is empty")
	}

	// Fetch the latest gist content
	result, err := req.Get(downloadUrl)
	if err != nil {
		return "", err
	}

	content := result.String()
	// Only read the first 20 lines and match "Version": "x.y.z"
	lines := strings.Split(content, "\n")
	if len(lines) > 20 {
		lines = lines[:20]
	}
	head := strings.Join(lines, "\n")

	groups := findRegexGroups(`(?m)"Version"\s*:\s*"(?P<version>\d+\.\d+\.\d+)"`, head)
	if len(groups) > 0 {
		return strings.TrimSpace(groups[0]["version"]), nil
	}

	return "", fmt.Errorf("can not find Version in gist content head")
}

func getLatestReleaseVersion(website string) (string, error) {
	latestReleaseUrl := fmt.Sprintf("%s/releases/latest", website)
	req.SetRedirectPolicy(req.MaxRedirectPolicy(3))
	result, err := req.Get(latestReleaseUrl)
	if err != nil {
		return "", err
	}

	groups := findRegexGroups(`(?ms)breadcrumb-item-selected\">(.*?)class="Link">(?P<version>.*?)</a>`, result.String())
	if len(groups) == 0 {
		return "", fmt.Errorf("can not find version from %s", latestReleaseUrl)
	}

	return strings.TrimSpace(groups[0]["version"]), nil
}

func findRegexGroups(regexExpression, raw string) (groups []map[string]string) {
	var compRegEx = regexp.MustCompile(regexExpression)
	matches := compRegEx.FindAllStringSubmatch(raw, -1)

	for _, match := range matches {
		subGroup := make(map[string]string)
		for i, name := range compRegEx.SubexpNames() {
			if i > 0 && i <= len(match) {
				subGroup[name] = match[i]
			}
		}
		groups = append(groups, subGroup)
	}

	return groups
}
