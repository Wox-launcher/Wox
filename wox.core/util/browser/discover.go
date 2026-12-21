package browser

import (
	"bufio"
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"unicode"
	"wox/common"
	"wox/common/icons"
)

// browserLaunchTarget describes a discovered or fallback browser along with the
// command and private-mode family needed to launch it directly.
type browserLaunchTarget struct {
	ID            string
	Label         string
	Icon          common.WoxImage
	Executable    string
	BaseArgs      []string
	PrivateFamily string
}

type windowsRegistryBrowser struct {
	SubkeyName  string
	DisplayName string
	Command     string
}

type macDiscoveredApp struct {
	Path      string `json:"path"`
	BundleID  string `json:"bundleId"`
	Name      string `json:"name"`
	HTTPSRank string `json:"httpsRank"`
}

type linuxDesktopBrowserEntry struct {
	DesktopID  string
	Path       string
	Name       string
	Icon       string
	Exec       string
	TryExec    string
	Type       string
	MimeTypes  []string
	Categories []string
	Hidden     bool
	NoDisplay  bool
}

// isBrowserExtensionURL reports whether rawURL uses a WebExtension protocol
// handler scheme (`ext+*` or `web+*`), which browsers handle internally rather
// than registering as an OS-level protocol association.
func isBrowserExtensionURL(rawURL string) bool {
	trimmed := strings.TrimSpace(rawURL)
	colon := strings.IndexByte(trimmed, ':')
	if colon <= 0 || colon == len(trimmed)-1 {
		return false
	}
	scheme := trimmed[:colon]
	for i := 0; i < len(scheme); i++ {
		c := scheme[i]
		isAlpha := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
		isDigit := c >= '0' && c <= '9'
		if i == 0 && !isAlpha {
			return false
		}
		if !isAlpha && !isDigit && c != '+' && c != '-' && c != '.' {
			return false
		}
	}
	lower := strings.ToLower(scheme)
	return strings.HasPrefix(lower, "ext+") || strings.HasPrefix(lower, "web+")
}

// inferPrivateFamily maps browser names, paths, bundle IDs, desktop IDs, or
// ProgIDs to the canonical browser family whose private-window flag applies.
func inferPrivateFamily(hints ...string) string {
	for _, raw := range hints {
		h := strings.ToLower(strings.TrimSpace(raw))
		if h == "" {
			continue
		}
		if containsAny(h, "firefox", "librewolf", "waterfox", "floorp", "mullvad", "tor browser", "icecat") || hasWordToken(h, "zen") {
			return BrowserIDFirefox
		}
		if containsAny(h, "msedge", "microsoft edge", "microsoft-edge", "edgemac") {
			return BrowserIDEdge
		}
		if containsAny(h, "chrome", "chromium", "brave", "vivaldi", "opera", "company.thebrowser", "thorium", "helium", "ungoogled", "yandex") || hasWordToken(h, "arc") || hasWordToken(h, "dia") {
			return BrowserIDChrome
		}
	}
	return ""
}

func containsAny(value string, needles ...string) bool {
	for _, needle := range needles {
		if strings.Contains(value, needle) {
			return true
		}
	}
	return false
}

// hasWordToken checks for an exact alphanumeric token match so short names like
// "zen" or "arc" do not match unrelated words such as "citizen" or "search".
func hasWordToken(value, token string) bool {
	fields := strings.FieldsFunc(value, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
	for _, field := range fields {
		if field == token {
			return true
		}
	}
	return false
}

func canonicalBrowserOption(id string) (BrowserOption, bool) {
	normalized := NormalizeBrowserID(id)
	for _, option := range SupportedBrowsers {
		if option.ID == normalized {
			return option, true
		}
	}
	return BrowserOption{}, false
}

func canonicalOrderIndex(id string) int {
	for i, option := range SupportedBrowsers {
		if option.ID == id {
			return i
		}
	}
	return len(SupportedBrowsers)
}

// sortAndFinalizeDiscoveredBrowsers keeps canonical browsers first in the
// SupportedBrowsers order, followed by other discovered browsers sorted by label.
func sortAndFinalizeDiscoveredBrowsers(targets []browserLaunchTarget) []browserLaunchTarget {
	out := slices.Clone(targets)
	sort.SliceStable(out, func(i, j int) bool {
		ci := canonicalOrderIndex(out[i].ID)
		cj := canonicalOrderIndex(out[j].ID)
		if ci != cj {
			return ci < cj
		}
		li := strings.ToLower(out[i].Label)
		lj := strings.ToLower(out[j].Label)
		if li != lj {
			return li < lj
		}
		return out[i].ID < out[j].ID
	})
	return out
}

// extractWindowsCommandExecutable expands Windows %VAR% references and returns
// the executable path from a registry shell\open\command value, dropping flags.
func extractWindowsCommandExecutable(command string, getenv func(string) string) string {
	expanded := expandWindowsPercentEnv(strings.TrimSpace(command), getenv)
	if expanded == "" {
		return ""
	}
	if strings.HasPrefix(expanded, "\"") {
		rest := expanded[1:]
		if end := strings.IndexByte(rest, '"'); end > 0 {
			return strings.TrimSpace(rest[:end])
		}
		return strings.TrimSpace(rest)
	}
	lower := strings.ToLower(expanded)
	if idx := strings.Index(lower, ".exe"); idx >= 0 {
		return strings.TrimSpace(expanded[:idx+len(".exe")])
	}
	fields := strings.Fields(expanded)
	if len(fields) == 0 {
		return ""
	}
	return strings.TrimSpace(fields[0])
}

func expandWindowsPercentEnv(value string, getenv func(string) string) string {
	if getenv == nil || !strings.ContainsRune(value, '%') {
		return value
	}
	var b strings.Builder
	b.Grow(len(value))
	for i := 0; i < len(value); {
		if value[i] != '%' {
			b.WriteByte(value[i])
			i++
			continue
		}
		end := strings.IndexByte(value[i+1:], '%')
		if end <= 0 {
			b.WriteByte(value[i])
			i++
			continue
		}
		name := value[i+1 : i+1+end]
		if resolved := getenv(name); resolved != "" {
			b.WriteString(resolved)
		} else {
			b.WriteString(value[i : i+1+end+1])
		}
		i += end + 2
	}
	return b.String()
}

// matchWindowsCanonicalBrowserID maps only standard release installs to
// canonical IDs so preview channels like Firefox Nightly stay distinct.
func matchWindowsCanonicalBrowserID(displayName, exePath string) string {
	base := strings.ToLower(filepath.Base(strings.ReplaceAll(exePath, "\\", "/")))
	combined := strings.ToLower(displayName + " " + exePath)
	switch base {
	case "firefox.exe":
		if containsAny(combined, "nightly", "developer", "beta", "esr") {
			return ""
		}
		return BrowserIDFirefox
	case "chrome.exe":
		if strings.Contains(combined, "chromium") {
			if containsAny(combined, "canary", "beta", "dev", "sxs") {
				return ""
			}
			return BrowserIDChromium
		}
		if containsAny(combined, "canary", "beta", "dev", "sxs") {
			return ""
		}
		return BrowserIDChrome
	case "msedge.exe":
		if containsAny(combined, "beta", "dev", "canary") {
			return ""
		}
		return BrowserIDEdge
	case "brave.exe":
		if containsAny(combined, "beta", "nightly") {
			return ""
		}
		return BrowserIDBrave
	case "opera.exe", "launcher.exe":
		if containsAny(combined, "gx", "beta", "developer", "air") {
			return ""
		}
		return BrowserIDOpera
	default:
		return ""
	}
}

func normalizeExeDedupKey(path string) string {
	return strings.ToLower(strings.TrimSpace(strings.ReplaceAll(path, "/", "\\")))
}

// buildWindowsDiscoveredBrowsers merges registry StartMenuInternet entries with
// fallback canonical candidates while deduplicating by executable path and ID.
func buildWindowsDiscoveredBrowsers(
	entries []windowsRegistryBrowser,
	fileExists func(string) bool,
	getenv func(string) string,
	fallbackCandidates func(string) []string,
) []browserLaunchTarget {
	if fileExists == nil {
		return nil
	}
	var targets []browserLaunchTarget
	seenExes := map[string]struct{}{}
	seenIDs := map[string]struct{}{}

	for _, entry := range entries {
		exePath := extractWindowsCommandExecutable(entry.Command, getenv)
		if exePath == "" {
			continue
		}
		base := strings.ToLower(filepath.Base(strings.ReplaceAll(exePath, "\\", "/")))
		if base == "iexplore.exe" {
			continue
		}
		if !fileExists(exePath) {
			continue
		}
		exeKey := normalizeExeDedupKey(exePath)
		if _, exists := seenExes[exeKey]; exists {
			continue
		}
		displayName := strings.TrimSpace(entry.DisplayName)
		if displayName == "" || strings.HasPrefix(displayName, "@") {
			displayName = strings.TrimSpace(entry.SubkeyName)
		}
		if displayName == "" {
			displayName = strings.TrimSuffix(filepath.Base(strings.ReplaceAll(exePath, "\\", "/")), filepath.Ext(exePath))
		}

		canonicalID := matchWindowsCanonicalBrowserID(displayName, exePath)
		id := canonicalID
		if id != "" {
			if _, exists := seenIDs[id]; exists {
				id = ""
			}
		}
		if id == "" {
			subkey := strings.ToLower(strings.TrimSpace(entry.SubkeyName))
			if subkey == "" {
				subkey = strings.ToLower(displayName)
			}
			id = "win:" + subkey
			if _, exists := seenIDs[id]; exists {
				continue
			}
		}

		label := displayName
		icon := common.NewWoxImageFileIcon(exePath)
		privateFamily := inferPrivateFamily(displayName, exePath, entry.SubkeyName)
		if opt, ok := canonicalBrowserOption(id); ok {
			label = opt.Label
			icon = opt.Icon
			privateFamily = opt.ID
		}

		seenExes[exeKey] = struct{}{}
		seenIDs[id] = struct{}{}
		targets = append(targets, browserLaunchTarget{
			ID:            id,
			Label:         label,
			Icon:          icon,
			Executable:    exePath,
			PrivateFamily: privateFamily,
		})
	}

	if fallbackCandidates != nil {
		for _, opt := range SupportedBrowsers {
			if _, exists := seenIDs[opt.ID]; exists {
				continue
			}
			for _, candidate := range fallbackCandidates(opt.ID) {
				if candidate == "" || !fileExists(candidate) {
					continue
				}
				exeKey := normalizeExeDedupKey(candidate)
				if _, exists := seenExes[exeKey]; exists {
					continue
				}
				seenExes[exeKey] = struct{}{}
				seenIDs[opt.ID] = struct{}{}
				targets = append(targets, browserLaunchTarget{
					ID:            opt.ID,
					Label:         opt.Label,
					Icon:          opt.Icon,
					Executable:    candidate,
					PrivateFamily: opt.ID,
				})
				break
			}
		}
	}

	return sortAndFinalizeDiscoveredBrowsers(targets)
}

func isMacExcludedAppPath(appPath string) bool {
	lower := strings.ToLower(filepath.ToSlash(appPath))
	return containsAny(lower, "/.trash/", "/deriveddata/", "/node_modules/", "/build/products/")
}

func macAppPathPriority(appPath string) int {
	clean := filepath.ToSlash(strings.TrimSpace(appPath))
	switch {
	case strings.HasPrefix(clean, "/Applications/"):
		return 0
	case strings.Contains(clean, "/Applications/"):
		return 1
	case strings.HasPrefix(clean, "/System/"):
		return 2
	default:
		return 3
	}
}

// buildMacDiscoveredBrowsers deduplicates macOS browser apps by bundle ID and
// path, assigning canonical IDs only to standard release bundle IDs.
func buildMacDiscoveredBrowsers(
	entries []macDiscoveredApp,
	dirExists func(string) bool,
	fallbackCandidates func(string) []string,
) []browserLaunchTarget {
	if dirExists == nil {
		return nil
	}

	bestByKey := map[string]macDiscoveredApp{}
	var order []string
	for _, entry := range entries {
		cleanPath := filepath.Clean(strings.TrimSpace(entry.Path))
		if cleanPath == "" || cleanPath == "." || isMacExcludedAppPath(cleanPath) || !dirExists(cleanPath) {
			continue
		}
		entry.Path = cleanPath
		entry.BundleID = strings.TrimSpace(entry.BundleID)
		entry.Name = strings.TrimSpace(entry.Name)
		rank := strings.ToLower(strings.TrimSpace(entry.HTTPSRank))
		// Skip apps like iTerm2 that register https only as Alternate/None handlers.
		if (rank == "alternate" || rank == "none") && macIdentityToBrowserID(strings.ToLower(entry.BundleID)) == "" {
			continue
		}
		if entry.Name == "" {
			entry.Name = strings.TrimSuffix(filepath.Base(cleanPath), ".app")
		}
		dedupKey := strings.ToLower(entry.BundleID)
		if dedupKey == "" {
			dedupKey = strings.ToLower(cleanPath)
		}
		existing, exists := bestByKey[dedupKey]
		if !exists {
			bestByKey[dedupKey] = entry
			order = append(order, dedupKey)
			continue
		}
		ep, np := macAppPathPriority(existing.Path), macAppPathPriority(entry.Path)
		if np < ep || (np == ep && len(entry.Path) < len(existing.Path)) {
			bestByKey[dedupKey] = entry
		}
	}

	var targets []browserLaunchTarget
	seenIDs := map[string]struct{}{}
	seenPaths := map[string]struct{}{}
	for _, key := range order {
		entry := bestByKey[key]
		pathKey := strings.ToLower(entry.Path)
		if _, exists := seenPaths[pathKey]; exists {
			continue
		}
		canonicalID := macIdentityToBrowserID(strings.ToLower(entry.BundleID))
		id := canonicalID
		if id != "" {
			if _, exists := seenIDs[id]; exists {
				id = ""
			}
		}
		if id == "" {
			if entry.BundleID != "" {
				id = "mac:" + strings.ToLower(entry.BundleID)
			} else {
				id = "mac:" + strings.ToLower(entry.Name)
			}
			if _, exists := seenIDs[id]; exists {
				continue
			}
		}
		label := entry.Name
		icon := common.NewWoxImageFileIcon(entry.Path)
		privateFamily := inferPrivateFamily(entry.BundleID, entry.Name, entry.Path)
		if opt, ok := canonicalBrowserOption(id); ok {
			label = opt.Label
			icon = opt.Icon
			privateFamily = opt.ID
		}
		seenIDs[id] = struct{}{}
		seenPaths[pathKey] = struct{}{}
		targets = append(targets, browserLaunchTarget{
			ID:            id,
			Label:         label,
			Icon:          icon,
			Executable:    entry.Path,
			PrivateFamily: privateFamily,
		})
	}

	if fallbackCandidates != nil {
		for _, opt := range SupportedBrowsers {
			if _, exists := seenIDs[opt.ID]; exists {
				continue
			}
			for _, candidate := range fallbackCandidates(opt.ID) {
				clean := filepath.Clean(strings.TrimSpace(candidate))
				if clean == "" || clean == "." || !dirExists(clean) {
					continue
				}
				pathKey := strings.ToLower(clean)
				if _, exists := seenPaths[pathKey]; exists {
					continue
				}
				seenIDs[opt.ID] = struct{}{}
				seenPaths[pathKey] = struct{}{}
				targets = append(targets, browserLaunchTarget{
					ID:            opt.ID,
					Label:         opt.Label,
					Icon:          opt.Icon,
					Executable:    clean,
					PrivateFamily: opt.ID,
				})
				break
			}
		}
	}

	return sortAndFinalizeDiscoveredBrowsers(targets)
}

// parseLinuxDesktopEntryData extracts browser-relevant fields from a [Desktop Entry] section.
func parseLinuxDesktopEntryData(desktopID, path string, data []byte) linuxDesktopBrowserEntry {
	entry := linuxDesktopBrowserEntry{
		DesktopID: desktopID,
		Path:      path,
	}
	values := map[string]string{}
	inDesktopEntry := false
	scanner := bufio.NewScanner(bytes.NewReader(data))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, ";") {
			continue
		}
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			if inDesktopEntry {
				break
			}
			inDesktopEntry = strings.EqualFold(line, "[Desktop Entry]")
			continue
		}
		if !inDesktopEntry {
			continue
		}
		sep := strings.IndexByte(line, '=')
		if sep <= 0 {
			continue
		}
		key := strings.TrimSpace(line[:sep])
		val := unescapeDesktopEntryValue(strings.TrimSpace(line[sep+1:]))
		values[key] = val
	}

	entry.Name = values["Name"]
	if entry.Name == "" {
		entry.Name = strings.TrimSuffix(desktopID, ".desktop")
	}
	entry.Icon = values["Icon"]
	entry.Exec = values["Exec"]
	entry.TryExec = values["TryExec"]
	entry.Type = values["Type"]
	entry.Hidden = strings.EqualFold(values["Hidden"], "true")
	entry.NoDisplay = strings.EqualFold(values["NoDisplay"], "true")
	entry.MimeTypes = splitDesktopList(values["MimeType"])
	entry.Categories = splitDesktopList(values["Categories"])
	return entry
}

func splitDesktopList(value string) []string {
	var out []string
	for _, part := range strings.Split(value, ";") {
		item := strings.TrimSpace(part)
		if item != "" {
			out = append(out, item)
		}
	}
	return out
}

func unescapeDesktopEntryValue(value string) string {
	if !strings.ContainsRune(value, '\\') {
		return value
	}
	var b strings.Builder
	b.Grow(len(value))
	for i := 0; i < len(value); i++ {
		if value[i] == '\\' && i+1 < len(value) {
			i++
			switch value[i] {
			case 's':
				b.WriteByte(' ')
			case 'n':
				b.WriteByte('\n')
			case 't':
				b.WriteByte('\t')
			case 'r':
				b.WriteByte('\r')
			case '\\':
				b.WriteByte('\\')
			default:
				b.WriteByte(value[i])
			}
			continue
		}
		b.WriteByte(value[i])
	}
	return b.String()
}

func isLinuxWebBrowserDesktopEntry(entry linuxDesktopBrowserEntry) bool {
	if entry.Hidden || entry.NoDisplay {
		return false
	}
	if entry.Type != "" && !strings.EqualFold(entry.Type, "Application") {
		return false
	}
	if strings.TrimSpace(entry.Exec) == "" {
		return false
	}
	handlesHTTP := false
	handlesHTML := false
	for _, mt := range entry.MimeTypes {
		lower := strings.ToLower(mt)
		if lower == "x-scheme-handler/https" || lower == "x-scheme-handler/http" {
			handlesHTTP = true
		}
		if lower == "text/html" {
			handlesHTML = true
		}
	}
	if !handlesHTTP {
		return false
	}
	for _, cat := range entry.Categories {
		if strings.EqualFold(cat, "WebBrowser") {
			return true
		}
	}
	return handlesHTML
}

// parseLinuxDesktopExec splits an XDG Exec line into executable and fixed args,
// stripping field codes (%u, %U, ...) and Flatpak @@u/@@ wrappers.
func parseLinuxDesktopExec(execLine string) (string, []string, bool) {
	tokens := splitDesktopExecTokens(execLine)
	if len(tokens) == 0 {
		return "", nil, false
	}
	var cleaned []string
	for _, token := range tokens {
		if token == "@@u" || token == "@@U" || token == "@@" {
			continue
		}
		switch token {
		case "%u", "%U", "%f", "%F", "%i", "%c", "%k", "%d", "%D", "%n", "%N", "%v", "%m":
			continue
		}
		token = strings.ReplaceAll(token, "%%", "%")
		if token != "" {
			cleaned = append(cleaned, token)
		}
	}
	if len(cleaned) == 0 {
		return "", nil, false
	}
	return cleaned[0], cleaned[1:], true
}

func splitDesktopExecTokens(line string) []string {
	var tokens []string
	var cur strings.Builder
	inQuote := byte(0)
	hasToken := false

	for i := 0; i < len(line); i++ {
		c := line[i]
		if inQuote != 0 {
			if c == '\\' && inQuote == '"' && i+1 < len(line) {
				i++
				cur.WriteByte(line[i])
				continue
			}
			if c == inQuote {
				inQuote = 0
				continue
			}
			cur.WriteByte(c)
			continue
		}
		switch c {
		case ' ', '\t':
			if hasToken {
				tokens = append(tokens, cur.String())
				cur.Reset()
				hasToken = false
			}
		case '"', '\'':
			inQuote = c
			hasToken = true
		case '\\':
			if i+1 < len(line) {
				i++
				cur.WriteByte(line[i])
				hasToken = true
			}
		default:
			cur.WriteByte(c)
			hasToken = true
		}
	}
	if hasToken {
		tokens = append(tokens, cur.String())
	}
	return tokens
}

func matchLinuxCanonicalBrowserID(desktopID, name, executable string) string {
	id := strings.ToLower(strings.TrimSpace(desktopID))
	combined := strings.ToLower(desktopID + " " + name + " " + executable)
	if containsAny(combined, "nightly", "beta", "canary", "developer", "-dev", "unstable") {
		return ""
	}
	switch id {
	case "google-chrome.desktop", "com.google.chrome.desktop":
		return BrowserIDChrome
	case "chromium.desktop", "chromium-browser.desktop", "org.chromium.chromium.desktop":
		return BrowserIDChromium
	case "microsoft-edge.desktop", "com.microsoft.edge.desktop":
		return BrowserIDEdge
	case "firefox.desktop", "firefox_firefox.desktop", "org.mozilla.firefox.desktop", "firefox-esr.desktop":
		return BrowserIDFirefox
	case "brave-browser.desktop", "com.brave.browser.desktop":
		return BrowserIDBrave
	case "opera.desktop":
		return BrowserIDOpera
	default:
		return ""
	}
}

// buildLinuxDiscoveredBrowsers scans XDG application directories in precedence
// order and appends any canonical fallback commands not already covered.
func buildLinuxDiscoveredBrowsers(
	roots []string,
	lookPath func(string) (string, error),
	resolveIcon func(string) common.WoxImage,
	fallbackCommands func(string) []string,
) []browserLaunchTarget {
	var targets []browserLaunchTarget
	seenDesktopIDs := map[string]struct{}{}
	seenIDs := map[string]struct{}{}

	for _, root := range roots {
		entries, err := os.ReadDir(root)
		if err != nil {
			continue
		}
		for _, item := range entries {
			if item.IsDir() || !strings.HasSuffix(strings.ToLower(item.Name()), ".desktop") {
				continue
			}
			desktopKey := strings.ToLower(item.Name())
			if _, exists := seenDesktopIDs[desktopKey]; exists {
				continue
			}
			fullPath := filepath.Join(root, item.Name())
			data, err := os.ReadFile(fullPath)
			if err != nil {
				continue
			}
			seenDesktopIDs[desktopKey] = struct{}{}

			entry := parseLinuxDesktopEntryData(item.Name(), fullPath, data)
			if !isLinuxWebBrowserDesktopEntry(entry) {
				continue
			}
			if entry.TryExec != "" && lookPath != nil {
				if _, err := lookPath(entry.TryExec); err != nil {
					continue
				}
			}
			executable, baseArgs, ok := parseLinuxDesktopExec(entry.Exec)
			if !ok {
				continue
			}
			if lookPath != nil && !filepath.IsAbs(executable) {
				resolved, err := lookPath(executable)
				if err != nil {
					continue
				}
				executable = resolved
			}

			canonicalID := matchLinuxCanonicalBrowserID(entry.DesktopID, entry.Name, executable)
			id := canonicalID
			if id != "" {
				if _, exists := seenIDs[id]; exists {
					id = ""
				}
			}
			if id == "" {
				id = "linux:" + desktopKey
				if _, exists := seenIDs[id]; exists {
					continue
				}
			}

			label := entry.Name
			icon := icons.Get(icons.PluginBrowser)
			if resolveIcon != nil && entry.Icon != "" {
				if resolved := resolveIcon(entry.Icon); !resolved.IsEmpty() {
					icon = resolved
				}
			}
			privateFamily := inferPrivateFamily(entry.DesktopID, entry.Name, executable, strings.Join(baseArgs, " "))
			if opt, ok := canonicalBrowserOption(id); ok {
				label = opt.Label
				icon = opt.Icon
				privateFamily = opt.ID
			}

			seenIDs[id] = struct{}{}
			targets = append(targets, browserLaunchTarget{
				ID:            id,
				Label:         label,
				Icon:          icon,
				Executable:    executable,
				BaseArgs:      baseArgs,
				PrivateFamily: privateFamily,
			})
		}
	}

	if fallbackCommands != nil && lookPath != nil {
		for _, opt := range SupportedBrowsers {
			if _, exists := seenIDs[opt.ID]; exists {
				continue
			}
			for _, cmd := range fallbackCommands(opt.ID) {
				resolved, err := lookPath(cmd)
				if err != nil {
					continue
				}
				seenIDs[opt.ID] = struct{}{}
				targets = append(targets, browserLaunchTarget{
					ID:            opt.ID,
					Label:         opt.Label,
					Icon:          opt.Icon,
					Executable:    resolved,
					PrivateFamily: opt.ID,
				})
				break
			}
		}
	}

	return sortAndFinalizeDiscoveredBrowsers(targets)
}
