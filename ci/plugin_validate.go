package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"reflect"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/Masterminds/semver/v3"
)

const (
	minWoxVersionWASM       = "2.5.2"
	minWoxVersionSingleFile = "2.4.2"
	minWoxVersionDefault    = "2.0.0"
)

type pluginValidationIssue struct {
	Plugin string
	Reason string
}

func runValidatePluginPR(args []string) {
	fs := flag.NewFlagSet("validate-plugin-pr", flag.ExitOnError)
	basePath := fs.String("base", "", "Path to base store-plugin.json")
	headPath := fs.String("head", "../store-plugin.json", "Path to head store-plugin.json")
	if err := fs.Parse(args); err != nil {
		fmt.Printf("Failed to parse flags: %v\n", err)
		os.Exit(1)
	}

	headBytes, err := os.ReadFile(*headPath)
	if err != nil {
		fmt.Printf("Failed to read head catalog %s: %v\n", *headPath, err)
		os.Exit(1)
	}

	var baseBytes []byte
	if strings.TrimSpace(*basePath) != "" {
		baseBytes, err = os.ReadFile(*basePath)
		if err != nil {
			fmt.Printf("Failed to read base catalog %s: %v\n", *basePath, err)
			os.Exit(1)
		}
	}

	issues, changedCount, err := validatePluginStorePR(baseBytes, headBytes, getLatestPluginMetadata, checkPublicImageURL, os.Stdout)
	if err != nil {
		fmt.Printf("Validation failed: %v\n", err)
		os.Exit(1)
	}
	if changedCount == 0 {
		fmt.Println("No added or modified plugin entries in store-plugin.json.")
		return
	}
	if len(issues) == 0 {
		fmt.Printf("Validated %d added or modified plugin entries successfully.\n", changedCount)
		return
	}

	fmt.Println(formatValidationIssues(issues))
	os.Exit(1)
}

// validatePluginStorePR checks only entries added, duplicated, or changed compared to baseBytes.
func validatePluginStorePR(
	baseBytes []byte,
	headBytes []byte,
	loadMetadata func(string) (storePluginManifest, error),
	checkImageURL func(string) error,
	warnings io.Writer,
) ([]pluginValidationIssue, int, error) {
	var headPlugins []storePluginManifest
	if err := json.Unmarshal(headBytes, &headPlugins); err != nil {
		return nil, 0, fmt.Errorf("parse head store-plugin.json: %w", err)
	}
	var headRaw []json.RawMessage
	if err := json.Unmarshal(headBytes, &headRaw); err != nil {
		return nil, 0, fmt.Errorf("parse head raw entries: %w", err)
	}

	baseByID := map[string]string{}
	if len(bytes.TrimSpace(baseBytes)) > 0 {
		var basePlugins []storePluginManifest
		if err := json.Unmarshal(baseBytes, &basePlugins); err != nil {
			return nil, 0, fmt.Errorf("parse base store-plugin.json: %w", err)
		}
		var baseRaw []json.RawMessage
		if err := json.Unmarshal(baseBytes, &baseRaw); err != nil {
			return nil, 0, fmt.Errorf("parse base raw entries: %w", err)
		}
		for i, p := range basePlugins {
			id := strings.ToLower(strings.TrimSpace(p.Id))
			if id == "" {
				continue
			}
			baseByID[id] = compactJSON(baseRaw[i])
		}
	}

	idCounts := map[string]int{}
	for _, p := range headPlugins {
		id := strings.ToLower(strings.TrimSpace(p.Id))
		if id != "" {
			idCounts[id]++
		}
	}

	changedIndices := make([]int, 0)
	for i, p := range headPlugins {
		id := strings.ToLower(strings.TrimSpace(p.Id))
		if id == "" || idCounts[id] > 1 {
			changedIndices = append(changedIndices, i)
			continue
		}
		baseJSON, exists := baseByID[id]
		if !exists || baseJSON != compactJSON(headRaw[i]) {
			changedIndices = append(changedIndices, i)
		}
	}

	if len(changedIndices) == 0 {
		return nil, 0, nil
	}

	changedSet := make(map[int]struct{}, len(changedIndices))
	for _, idx := range changedIndices {
		changedSet[idx] = struct{}{}
	}

	var issues []pluginValidationIssue
	addIssue := func(idx int, reason string) {
		p := headPlugins[idx]
		label := strings.TrimSpace(p.Name)
		if label == "" {
			label = strings.TrimSpace(p.Id)
		}
		if label == "" {
			label = fmt.Sprintf("entry[%d]", idx)
		}
		issues = append(issues, pluginValidationIssue{Plugin: label, Reason: reason})
	}

	// Fetch metadata for changed entries first so we can verify both fields and trigger keywords.
	changedMeta := make(map[int]storePluginManifest, len(changedIndices))
	for _, idx := range changedIndices {
		entry := headPlugins[idx]
		if _, changed := entry.catalogI18n(); changed {
			fmt.Fprintf(warnings, "::warning file=store-plugin.json::[%q] Keep only I18n keys referenced by plugin or widget names and descriptions / 仅保留插件和小组件名称、描述引用的翻译\n", strings.ReplaceAll(entry.Name, "%", "%25"))
		}
		id := strings.ToLower(strings.TrimSpace(entry.Id))
		if id == "" {
			addIssue(idx, "Id is required / 缺少 Id")
		} else if idCounts[id] > 1 {
			addIssue(idx, fmt.Sprintf("Duplicate Id %q appears %d times in store-plugin.json / Id 与商店中已有条目重复", entry.Id, idCounts[id]))
		}
		if strings.TrimSpace(entry.Name) == "" {
			addIssue(idx, "Name is required / 缺少 Name")
		}
		if strings.TrimSpace(entry.Author) == "" {
			addIssue(idx, "Author is required / 缺少 Author")
		}
		if !isHTTPSURL(entry.Website) {
			addIssue(idx, fmt.Sprintf("Website must be a valid https:// URL (got %q) / Website 必须是有效的 https:// 链接", entry.Website))
		}
		if !isHTTPSURL(entry.DownloadUrl) {
			addIssue(idx, fmt.Sprintf("DownloadUrl must be a valid https:// URL (got %q) / DownloadUrl 必须是有效的 https:// 链接", entry.DownloadUrl))
		}
		if u, err := url.Parse(entry.DownloadUrl); err == nil {
			switch strings.ToLower(u.Hostname()) {
			case "github.com", "gist.githubusercontent.com", "raw.githubusercontent.com":
				if !isPinnedPluginURL(entry.DownloadUrl) {
					addIssue(idx, "DownloadUrl must pin a release tag, Gist revision or commit SHA / 下载地址必须固定到发布标签、Gist 修订版本或提交 SHA")
				}
			}
		}
		if _, err := semver.NewVersion(strings.TrimSpace(entry.Version)); err != nil {
			addIssue(idx, fmt.Sprintf("Invalid Version %q: %v / Version 不是合法 SemVer", entry.Version, err))
		}
		minVer, minErr := semver.NewVersion(strings.TrimSpace(entry.MinWoxVersion))
		if minErr != nil {
			addIssue(idx, fmt.Sprintf("Invalid MinWoxVersion %q: %v / MinWoxVersion 不是合法 SemVer", entry.MinWoxVersion, minErr))
		}

		runtimeLower := strings.ToLower(strings.TrimSpace(entry.Runtime))
		refresh, pinOnly := catalogRefresh(baseByID[id], headRaw[idx])
		legacyScript := refresh && runtimeLower == "script"
		if !legacyScript && !slices.Contains([]string{"wasm", "nodejs", "python"}, runtimeLower) {
			addIssue(idx, fmt.Sprintf("Invalid Runtime %q (expected wasm, nodejs, or python) / Runtime 必须是 wasm、nodejs 或 python", entry.Runtime))
		}

		if len(entry.SupportedOS) == 0 {
			addIssue(idx, "SupportedOS must not be empty / SupportedOS 不能为空")
		} else {
			for _, osName := range entry.SupportedOS {
				// Some existing entries used lower-case OS names. Keep the canonical spellings mandatory for submissions and platform edits.
				if !slices.Contains([]string{"Windows", "Darwin", "Linux"}, osName) && !(refresh && slices.Contains([]string{"windows", "darwin", "linux"}, osName)) {
					addIssue(idx, fmt.Sprintf("Invalid SupportedOS value %q (expected Windows, Darwin, or Linux) / SupportedOS 只能包含 Windows、Darwin、Linux", osName))
				}
			}
		}

		if !legacyScript && isHTTPSURL(entry.DownloadUrl) {
			if err := validateDownloadAndFloor(entry, runtimeLower, minVer, minErr); err != nil {
				addIssue(idx, err.Error())
			}
		}

		// Allow pinning pre-existing entries that predate the screenshot requirement.
		if len(entry.ScreenshotUrls) == 0 && !pinOnly {
			addIssue(idx, "ScreenshotUrls must contain at least one public screenshot of the plugin running in Wox / ScreenshotUrls 不能为空，至少需要一张插件在 Wox 中实际运行的截图")
		} else {
			for _, shotURL := range entry.ScreenshotUrls {
				if !isHTTPSURL(shotURL) {
					addIssue(idx, fmt.Sprintf("ScreenshotUrls entry %q must be a valid https:// URL / 截图链接必须是有效的 https:// URL", shotURL))
					continue
				}
				if err := checkImageURL(shotURL); err != nil {
					addIssue(idx, fmt.Sprintf("Screenshot URL %q check failed: %v / 截图链接无法访问或不是图片", shotURL, err))
				}
			}
		}

		if !isHTTPSURL(entry.DownloadUrl) {
			continue
		}
		meta, err := loadMetadata(entry.DownloadUrl)
		if err != nil {
			addIssue(idx, fmt.Sprintf("Failed to read plugin metadata from DownloadUrl %q: %v / 无法从 DownloadUrl 读取插件元数据", entry.DownloadUrl, err))
			continue
		}
		changedMeta[idx] = meta
		if strings.TrimSpace(meta.Id) != strings.TrimSpace(entry.Id) {
			addIssue(idx, fmt.Sprintf("Artifact metadata Id %q does not match store Id %q / 安装包 Id 与 store-plugin.json 不一致", meta.Id, entry.Id))
		}
		if strings.TrimSpace(meta.Version) != strings.TrimSpace(entry.Version) {
			addIssue(idx, fmt.Sprintf("Artifact metadata Version %q does not match store Version %q / 安装包 Version 与 store-plugin.json 不一致", meta.Version, entry.Version))
		}
		if strings.TrimSpace(meta.Runtime) != "" && !strings.EqualFold(meta.Runtime, entry.Runtime) {
			addIssue(idx, fmt.Sprintf("Artifact metadata Runtime %q does not match store Runtime %q / 安装包 Runtime 与 store-plugin.json 不一致", meta.Runtime, entry.Runtime))
		}
		metaMin := strings.TrimSpace(meta.MinWoxVersion)
		if metaMin == "" {
			metaMin = minWoxVersionDefault
		}
		if strings.TrimSpace(entry.MinWoxVersion) != "" && metaMin != strings.TrimSpace(entry.MinWoxVersion) {
			addIssue(idx, fmt.Sprintf("Artifact metadata MinWoxVersion %q does not match store MinWoxVersion %q / 安装包 MinWoxVersion 与 store-plugin.json 不一致", metaMin, entry.MinWoxVersion))
		}
		metaTriggers := normalizeTriggerKeywords(meta.TriggerKeywords)
		if len(metaTriggers) == 0 {
			addIssue(idx, "Artifact metadata TriggerKeywords must not be empty / 安装包 TriggerKeywords 不能为空")
		} else if len(entry.TriggerKeywords) > 0 && !slices.Equal(normalizeTriggerKeywords(entry.TriggerKeywords), metaTriggers) {
			addIssue(idx, fmt.Sprintf("Store TriggerKeywords %v do not match artifact TriggerKeywords %v / store-plugin.json 中的 TriggerKeywords 与安装包不一致", normalizeTriggerKeywords(entry.TriggerKeywords), metaTriggers))
		}
	}

	// Build a lookup of non-wildcard TriggerKeywords owned by existing unchanged store entries.
	type ownerInfo struct {
		Name string
		Id   string
	}
	triggerOwners := map[string]ownerInfo{}
	needFetch := make([]int, 0)
	for i, p := range headPlugins {
		if _, isChanged := changedSet[i]; isChanged {
			continue
		}
		if len(p.TriggerKeywords) > 0 {
			for _, kw := range normalizeTriggerKeywords(p.TriggerKeywords) {
				if kw == "*" {
					continue
				}
				triggerOwners[strings.ToLower(kw)] = ownerInfo{Name: p.Name, Id: p.Id}
			}
			continue
		}
		if isHTTPSURL(p.DownloadUrl) {
			needFetch = append(needFetch, i)
		}
	}

	// Fetch missing legacy TriggerKeywords concurrently without failing the PR on dead third-party URLs.
	fetchedTriggers := make([][]string, len(headPlugins))
	if len(needFetch) > 0 {
		workerCount := 10
		if len(needFetch) < workerCount {
			workerCount = len(needFetch)
		}
		jobs := make(chan int, len(needFetch))
		for _, idx := range needFetch {
			jobs <- idx
		}
		close(jobs)

		var wg sync.WaitGroup
		wg.Add(workerCount)
		for w := 0; w < workerCount; w++ {
			go func() {
				defer wg.Done()
				for idx := range jobs {
					p := headPlugins[idx]
					meta, err := loadMetadata(p.DownloadUrl)
					if err != nil {
						fmt.Fprintf(warnings, "Warning: skipped TriggerKeywords check for legacy plugin %q (%s): %v\n", p.Name, p.Id, err)
						continue
					}
					fetchedTriggers[idx] = normalizeTriggerKeywords(meta.TriggerKeywords)
				}
			}()
		}
		wg.Wait()

		for _, idx := range needFetch {
			p := headPlugins[idx]
			for _, kw := range fetchedTriggers[idx] {
				if kw == "*" {
					continue
				}
				triggerOwners[strings.ToLower(kw)] = ownerInfo{Name: p.Name, Id: p.Id}
			}
		}
	}

	// Check changed entries against existing entries and against each other.
	for _, idx := range changedIndices {
		entry := headPlugins[idx]
		var triggers []string
		if meta, ok := changedMeta[idx]; ok {
			triggers = normalizeTriggerKeywords(meta.TriggerKeywords)
		} else {
			triggers = normalizeTriggerKeywords(entry.TriggerKeywords)
		}
		for _, kw := range triggers {
			if kw == "*" {
				continue
			}
			key := strings.ToLower(kw)
			if owner, exists := triggerOwners[key]; exists && !strings.EqualFold(owner.Id, entry.Id) {
				// Users can customize triggers locally, so a shared default is advisory.
				message := fmt.Sprintf("[%q] TriggerKeyword %q conflicts with existing store plugin %q (%q) / 触发词 %q 与商店已有插件 %q 冲突，不影响上架", entry.Name, kw, owner.Name, owner.Id, kw, owner.Name)
				fmt.Fprintf(warnings, "::warning file=store-plugin.json::%s\n", strings.ReplaceAll(message, "%", "%25"))
				continue
			}
			triggerOwners[key] = ownerInfo{Name: entry.Name, Id: entry.Id}
		}
	}

	return issues, len(changedIndices), nil
}

// Legacy scripts predate the single-file SDK. Keep their original runtime and
// source fixed when refreshing artwork or publishing a new version.
func catalogRefresh(base string, head json.RawMessage) (refresh, pinOnly bool) {
	if base == "" {
		return false, false
	}
	var old, next map[string]any
	if json.Unmarshal([]byte(base), &old) != nil || json.Unmarshal(head, &next) != nil {
		return false, false
	}
	oldURL, _ := old["DownloadUrl"].(string)
	nextURL, _ := next["DownloadUrl"].(string)
	if samePluginSource(oldURL, nextURL) {
		delete(old, "DownloadUrl")
		delete(next, "DownloadUrl")
		if !isPinnedPluginURL(oldURL) && reflect.DeepEqual(old, next) {
			return true, true
		}
	}
	for _, field := range []string{"Version", "DateUpdated", "IconUrl", "IconEmoji"} {
		delete(old, field)
		delete(next, field)
	}
	return reflect.DeepEqual(old, next), false
}

func validateDownloadAndFloor(entry storePluginManifest, runtimeLower string, minVer *semver.Version, minErr error) error {
	parsedURL, err := url.Parse(entry.DownloadUrl)
	if err != nil {
		return fmt.Errorf("invalid DownloadUrl %q / DownloadUrl 无效", entry.DownloadUrl)
	}
	lowerPath := strings.ToLower(parsedURL.Path)
	isWox := strings.HasSuffix(lowerPath, ".wox")
	isJS := strings.HasSuffix(lowerPath, ".js")
	isPY := strings.HasSuffix(lowerPath, ".py")
	if !isWox && !isJS && !isPY {
		return fmt.Errorf("DownloadUrl %q must end with .wox, .js, or .py / DownloadUrl 必须以 .wox、.js 或 .py 结尾", entry.DownloadUrl)
	}

	var floorStr string
	switch {
	case runtimeLower == "wasm":
		if !isWox {
			return fmt.Errorf("WASM plugin DownloadUrl must end with .wox / WASM 插件 DownloadUrl 必须以 .wox 结尾")
		}
		floorStr = minWoxVersionWASM
	case isJS:
		if runtimeLower != "nodejs" {
			return fmt.Errorf("single-file .js plugin must use Runtime \"nodejs\" / 单文件 .js 插件必须使用 Runtime \"nodejs\"")
		}
		floorStr = minWoxVersionSingleFile
	case isPY:
		if runtimeLower != "python" {
			return fmt.Errorf("single-file .py plugin must use Runtime \"python\" / 单文件 .py 插件必须使用 Runtime \"python\"")
		}
		floorStr = minWoxVersionSingleFile
	default:
		floorStr = minWoxVersionDefault
	}

	if minErr == nil {
		floor := semver.MustParse(floorStr)
		if minVer.LessThan(floor) {
			return fmt.Errorf("MinWoxVersion %s is below required floor %s / MinWoxVersion %s 低于最低要求 %s", minVer.String(), floorStr, minVer.String(), floorStr)
		}
	}
	return nil
}

// checkPublicImageURL performs a GET reading at most 512 bytes so S3/GitHub user-attachments redirects work reliably.
func checkPublicImageURL(rawURL string) error {
	client := &http.Client{Timeout: 20 * time.Second}
	request, err := http.NewRequest(http.MethodGet, rawURL, nil)
	if err != nil {
		return err
	}
	request.Header.Set("User-Agent", "Wox-plugin-store")
	response, err := client.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return fmt.Errorf("HTTP %d", response.StatusCode)
	}
	contentType := strings.ToLower(strings.TrimSpace(response.Header.Get("Content-Type")))
	if strings.HasPrefix(contentType, "image/") {
		return nil
	}
	prefix := make([]byte, 512)
	n, _ := io.ReadFull(response.Body, prefix)
	prefix = prefix[:n]
	sniffed := strings.ToLower(http.DetectContentType(prefix))
	if strings.HasPrefix(sniffed, "image/") {
		return nil
	}
	if bytes.Contains(bytes.ToLower(prefix), []byte("<svg")) {
		return nil
	}
	return fmt.Errorf("expected image content, got Content-Type %q", contentType)
}

func compactJSON(raw json.RawMessage) string {
	var buf bytes.Buffer
	if err := json.Compact(&buf, raw); err != nil {
		return strings.TrimSpace(string(raw))
	}
	return buf.String()
}

func isHTTPSURL(raw string) bool {
	u, err := url.Parse(strings.TrimSpace(raw))
	return err == nil && u.Scheme == "https" && u.Host != ""
}

func formatValidationIssues(issues []pluginValidationIssue) string {
	var b strings.Builder
	b.WriteString("store-plugin.json validation failed / store-plugin.json 校验未通过:\n\n")
	for _, issue := range issues {
		fmt.Fprintf(&b, "- [%s] %s\n", issue.Plugin, issue.Reason)
	}
	b.WriteString("\nGuidance / 处理指引:\n")
	b.WriteString("- ScreenshotUrls: include at least one public https:// screenshot of the plugin running in Wox (cropped launcher window). For GitHub repos, commit images under images/ and use raw.githubusercontent.com URLs; for gists, upload to the gist to get user-attachments URLs.\n")
	b.WriteString("  截图要求：请至少提供一张插件在 Wox 中实际运行的公开 https:// 截图（裁剪后的启动器窗口）。仓库插件可放到 images/ 目录并使用 raw.githubusercontent.com 链接；Gist 插件可拖入 Gist 获取 user-attachments 链接。\n")
	b.WriteString("- MinWoxVersion: WASM >= 2.5.2, single-file SDK (.js/.py) >= 2.4.2, packaged Node.js/Python >= 2.0.0.\n")
	b.WriteString("  最低版本要求：WASM >= 2.5.2，单文件 SDK (.js/.py) >= 2.4.2，打包 Node.js/Python >= 2.0.0。\n")
	return b.String()
}
