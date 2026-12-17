package app

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"wox/common"
	"wox/plugin"
	"wox/util"
	"wox/util/locale"
	"wox/util/shell"
)

var appRetriever = &LinuxRetriever{}

type linuxDesktopEntry struct {
	Name            string
	GenericName     string
	Icon            string
	Type            string
	TryExec         string
	Hidden          bool
	NoDisplay       bool
	DesktopID       string
	SearchableNames []string
}

type LinuxRetriever struct {
	api plugin.API

	runningMu       sync.Mutex
	running         linuxRunningSnapshot
	runningDesktops linuxDesktopCatalog
	cpuSamples      *util.HashMap[string, linuxCPUSample]
}

func (a *LinuxRetriever) UpdateAPI(api plugin.API) {
	a.api = api
}

func (a *LinuxRetriever) GetPlatform() string {
	return util.PlatformLinux
}

func (a *LinuxRetriever) GetAppDirectories(ctx context.Context) []appDirectory {
	_ = ctx
	roots := linuxAppSearchRoots()
	directories := make([]appDirectory, 0, len(roots))
	for _, root := range roots {
		// Bug fix: the previous Linux retriever returned an empty root, so the app plugin
		// never scanned any launcher directories and always indexed zero apps. Linux apps
		// are advertised through .desktop launchers, so index the standard XDG locations.
		directories = append(directories, appDirectory{
			Path:           root,
			Recursive:      true,
			RecursiveDepth: 4,
			trackChanges:   true,
		})
	}

	return directories
}

// linuxAppSearchRoots returns standard Linux application directories in XDG precedence order.
func linuxAppSearchRoots() []string {
	homeDir, _ := os.UserHomeDir()
	xdgDataHome := strings.TrimSpace(os.Getenv("XDG_DATA_HOME"))
	if xdgDataHome == "" && homeDir != "" {
		xdgDataHome = filepath.Join(homeDir, ".local", "share")
	}

	xdgDataDirs := strings.Split(strings.TrimSpace(os.Getenv("XDG_DATA_DIRS")), ":")
	if len(xdgDataDirs) == 1 && xdgDataDirs[0] == "" {
		xdgDataDirs = []string{"/usr/local/share", "/usr/share"}
	}

	roots := []string{}
	if xdgDataHome != "" {
		roots = append(roots, filepath.Join(xdgDataHome, "applications"))
	}
	if homeDir != "" {
		roots = append(roots, filepath.Join(homeDir, ".local", "share", "flatpak", "exports", "share", "applications"))
	}
	roots = append(roots,
		"/var/lib/flatpak/exports/share/applications",
		"/var/lib/snapd/desktop/applications",
		"/snap/applications",
	)
	for _, dir := range xdgDataDirs {
		dir = strings.TrimSpace(dir)
		if dir == "" {
			continue
		}
		roots = append(roots, filepath.Join(dir, "applications"))
	}

	cleanRoots := make([]string, 0, len(roots))
	seen := map[string]struct{}{}
	for _, root := range roots {
		root = strings.TrimSpace(root)
		if root == "" {
			continue
		}
		cleanRoot := filepath.Clean(root)
		if _, ok := seen[cleanRoot]; ok {
			continue
		}
		seen[cleanRoot] = struct{}{}
		cleanRoots = append(cleanRoots, cleanRoot)
	}
	return cleanRoots
}

func (a *LinuxRetriever) GetAppExtensions(ctx context.Context) []string {
	_ = ctx
	return []string{"desktop"}
}

func (a *LinuxRetriever) ParseAppInfo(ctx context.Context, path string) (appInfo, error) {
	entry, err := parseLinuxDesktopEntry(path)
	if err != nil {
		return appInfo{}, err
	}
	if entry.Hidden || entry.NoDisplay {
		return appInfo{}, fmt.Errorf("%w: launcher is hidden", errSkipAppIndexing)
	}
	if entry.Type != "" && !strings.EqualFold(entry.Type, "Application") {
		return appInfo{}, fmt.Errorf("%w: unsupported desktop entry type %s", errSkipAppIndexing, entry.Type)
	}
	if strings.TrimSpace(entry.TryExec) != "" && !linuxTryExecExists(entry.TryExec) {
		return appInfo{}, fmt.Errorf("%w: TryExec target missing", errSkipAppIndexingTransient)
	}

	icon := appIcon
	iconPath := resolveLinuxDesktopIcon(entry.Icon)
	pendingIconName := ""
	if iconPath != "" {
		icon = common.NewWoxImageAbsolutePath(iconPath)
	} else if entry.Icon != "" {
		pendingIconName = entry.Icon
	}

	// Bug fix: the previous Linux parser always returned "not implemented", so even
	// valid .desktop files such as Chrome never became searchable. Parsing the desktop
	// entry keeps Linux aligned with the launcher metadata desktop environments already use.
	return appInfo{
		Name:            entry.Name,
		SearchableNames: entry.SearchableNames,
		Path:            filepath.Clean(path),
		Icon:            icon,
		IconSourcePath:  iconPath,
		PendingIconName: pendingIconName,
		Type:            AppTypeDesktop,
		IsDefaultIcon:   icon.ImageData == appIcon.ImageData,
	}, nil
}

func resolveAppIdentityForPlatform(ctx context.Context, info appInfo) string {
	_ = ctx
	lowerPath := strings.ToLower(strings.TrimSpace(info.Path))
	if !strings.HasSuffix(lowerPath, ".desktop") {
		return ""
	}
	return strings.TrimSuffix(filepath.Base(lowerPath), filepath.Ext(lowerPath))
}

func (a *LinuxRetriever) GetExtraApps(ctx context.Context) ([]appInfo, error) {
	return []appInfo{}, nil
}

func (a *LinuxRetriever) PrepareExtraApps(ctx context.Context, apps []appInfo) []appInfo {
	return apps
}

func (a *LinuxRetriever) OpenAppFolder(ctx context.Context, app appInfo) error {
	return shell.OpenFileInFolder(app.Path)
}

// readLinuxDesktopEntryValues parses key/value pairs from the [Desktop Entry] section.
func readLinuxDesktopEntryValues(desktopPath string) (map[string]string, error) {
	file, err := os.Open(desktopPath)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	values := map[string]string{}
	inDesktopEntry := false
	scanner := bufio.NewScanner(file)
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

		separator := strings.Index(line, "=")
		if separator <= 0 {
			continue
		}
		key := strings.TrimSpace(line[:separator])
		value := strings.TrimSpace(line[separator+1:])
		values[key] = unescapeLinuxDesktopValue(value)
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	return values, nil
}

func parseLinuxDesktopEntry(desktopPath string) (linuxDesktopEntry, error) {
	values, err := readLinuxDesktopEntryValues(desktopPath)
	if err != nil {
		return linuxDesktopEntry{}, err
	}

	displayName := resolveLinuxDesktopLocalizedValue("Name", values)
	if displayName == "" {
		displayName = strings.TrimSuffix(filepath.Base(desktopPath), filepath.Ext(desktopPath))
	}

	searchableNames := []string{
		strings.TrimSpace(resolveLinuxDesktopLocalizedValue("GenericName", values)),
		strings.TrimSpace(values["StartupWMClass"]),
		strings.TrimSpace(strings.TrimSuffix(filepath.Base(desktopPath), filepath.Ext(desktopPath))),
	}
	searchableNames = append(searchableNames, collectLinuxDesktopLocalizedValues("Name", values)...)
	searchableNames = append(searchableNames, collectLinuxDesktopLocalizedValues("GenericName", values)...)

	filteredSearchableNames := make([]string, 0, len(searchableNames))
	for _, name := range util.UniqueStrings(searchableNames) {
		name = strings.TrimSpace(name)
		if name == "" || strings.EqualFold(name, displayName) {
			continue
		}
		filteredSearchableNames = append(filteredSearchableNames, name)
	}

	return linuxDesktopEntry{
		Name:            displayName,
		GenericName:     resolveLinuxDesktopLocalizedValue("GenericName", values),
		Icon:            strings.TrimSpace(values["Icon"]),
		Type:            strings.TrimSpace(values["Type"]),
		TryExec:         strings.TrimSpace(values["TryExec"]),
		Hidden:          parseLinuxDesktopBool(values["Hidden"]),
		NoDisplay:       parseLinuxDesktopBool(values["NoDisplay"]),
		DesktopID:       strings.TrimSuffix(filepath.Base(desktopPath), filepath.Ext(desktopPath)),
		SearchableNames: filteredSearchableNames,
	}, nil
}

func resolveLinuxDesktopLocalizedValue(baseKey string, values map[string]string) string {
	for _, candidate := range linuxDesktopLocaleKeys(baseKey) {
		if value := strings.TrimSpace(values[candidate]); value != "" {
			return value
		}
	}
	return strings.TrimSpace(values[baseKey])
}

func collectLinuxDesktopLocalizedValues(baseKey string, values map[string]string) []string {
	prefix := baseKey + "["
	keys := make([]string, 0)
	for key := range values {
		if strings.HasPrefix(key, prefix) {
			keys = append(keys, key)
		}
	}
	// Sort localized keys so Go map iteration order never shuffles SearchableNames
	// and causes appInfo.equals to falsely report cache changes.
	sort.Strings(keys)

	collected := make([]string, 0, len(keys))
	for _, key := range keys {
		value := strings.TrimSpace(values[key])
		if value == "" {
			continue
		}
		collected = append(collected, value)
	}
	return util.UniqueStrings(collected)
}

func linuxDesktopLocaleKeys(baseKey string) []string {
	lang, region := locale.GetLocale()
	lang = strings.TrimSpace(lang)
	region = strings.TrimSpace(region)
	if lang == "" {
		return nil
	}

	region = strings.ToUpper(region)
	keys := []string{}
	if region != "" {
		keys = append(keys,
			fmt.Sprintf("%s[%s_%s]", baseKey, lang, region),
			fmt.Sprintf("%s[%s-%s]", baseKey, lang, region),
		)
	}
	keys = append(keys, fmt.Sprintf("%s[%s]", baseKey, lang))
	return util.UniqueStrings(keys)
}

func parseLinuxDesktopBool(value string) bool {
	return strings.EqualFold(strings.TrimSpace(value), "true")
}

func unescapeLinuxDesktopValue(value string) string {
	replacer := strings.NewReplacer(
		`\\`, `\`,
		`\s`, " ",
		`\n`, "\n",
		`\t`, "\t",
		`\;`, ";",
	)
	return replacer.Replace(value)
}

func linuxTryExecExists(tryExecValue string) bool {
	tryExecValue = strings.TrimSpace(tryExecValue)
	if tryExecValue == "" {
		return true
	}

	fields := strings.Fields(tryExecValue)
	if len(fields) == 0 {
		return true
	}
	command := fields[0]
	if filepath.IsAbs(command) {
		_, err := os.Stat(command)
		return err == nil
	}

	_, err := exec.LookPath(command)
	return err == nil
}

func resolveLinuxDesktopIcon(iconValue string) string {
	iconValue = strings.TrimSpace(iconValue)
	if iconValue == "" {
		return ""
	}

	if filepath.IsAbs(iconValue) {
		return resolveLinuxAbsoluteIconPath(iconValue)
	}

	iconNames := []string{iconValue}
	if ext := filepath.Ext(iconValue); ext != "" {
		iconNames = append(iconNames, strings.TrimSuffix(iconValue, ext))
	}
	for _, iconName := range append([]string{}, iconNames...) {
		if !strings.HasSuffix(iconName, "-symbolic") {
			iconNames = append(iconNames, iconName+"-symbolic")
		}
	}
	iconNames = util.UniqueStrings(iconNames)

	snapshot := getLinuxIconSnapshot()
	if resolved := snapshot.lookup(iconNames); resolved != "" {
		return resolved
	}

	return ""
}

const linuxIconSnapshotTTL = 5 * time.Second

type linuxIconSnapshot struct {
	envKey    string
	expiresAt time.Time
	roots     []linuxIconRootIndex
}

type linuxIconRootIndex struct {
	directExact  map[string]string
	directByStem map[string][]string
	themedByStem map[string][]string
}

var (
	linuxIconSnapshotPtr atomic.Pointer[linuxIconSnapshot]
	linuxIconSnapshotMu  sync.Mutex
)

func resetPlatformIconLookupCache() {
	linuxIconSnapshotPtr.Store(nil)
}

func hasPendingPlatformIcon(iconName string) bool {
	return resolveLinuxDesktopIcon(iconName) != ""
}

func linuxIconEnvKey() string {
	return strings.Join([]string{
		os.Getenv("HOME"),
		os.Getenv("XDG_DATA_HOME"),
		os.Getenv("XDG_DATA_DIRS"),
	}, "\x00")
}

// getLinuxIconSnapshot caches the existing icon directory layout briefly so
// batch app indexing and reconciliation do not issue thousands of os.Stat
// probes against non-existent theme/size/category combinations.
func getLinuxIconSnapshot() *linuxIconSnapshot {
	now := time.Now()
	envKey := linuxIconEnvKey()
	if snap := linuxIconSnapshotPtr.Load(); snap != nil && snap.envKey == envKey && now.Before(snap.expiresAt) {
		return snap
	}

	linuxIconSnapshotMu.Lock()
	defer linuxIconSnapshotMu.Unlock()

	now = time.Now()
	if snap := linuxIconSnapshotPtr.Load(); snap != nil && snap.envKey == envKey && now.Before(snap.expiresAt) {
		return snap
	}

	snap := buildLinuxIconSnapshot(envKey, now.Add(linuxIconSnapshotTTL))
	linuxIconSnapshotPtr.Store(snap)
	time.AfterFunc(linuxIconSnapshotTTL, func() {
		linuxIconSnapshotPtr.CompareAndSwap(snap, nil)
	})
	return snap
}

func buildLinuxIconSnapshot(envKey string, expiresAt time.Time) *linuxIconSnapshot {
	searchRoots := linuxDesktopIconSearchRoots()
	roots := make([]linuxIconRootIndex, 0, len(searchRoots))
	for _, root := range searchRoots {
		if idx, ok := indexLinuxIconRoot(root); ok {
			roots = append(roots, idx)
		}
	}
	return &linuxIconSnapshot{
		envKey:    envKey,
		expiresAt: expiresAt,
		roots:     roots,
	}
}

func (s *linuxIconSnapshot) lookup(iconNames []string) string {
	if s == nil {
		return ""
	}
	for _, root := range s.roots {
		for _, iconName := range iconNames {
			if resolved := root.lookup(iconName); resolved != "" {
				return resolved
			}
		}
	}
	return ""
}

func (r *linuxIconRootIndex) lookup(iconName string) string {
	if path := r.directExact[iconName]; path != "" && fileExists(path) {
		return path
	}
	// Do not skip directByStem when filepath.Ext(iconName) != "": reverse-DNS
	// icon names like "org.example.App" have ".App" as Ext and must still match
	// "pixmaps/org.example.App.png" or "icons/org.example.App.png".
	if path := firstExistingIconPath(r.directByStem[iconName]); path != "" {
		return path
	}
	if path := firstExistingIconPath(r.themedByStem[iconName]); path != "" {
		return path
	}
	return ""
}

func firstExistingIconPath(paths []string) string {
	for _, path := range paths {
		if fileExists(path) {
			return path
		}
	}
	return ""
}

var (
	linuxIconExtensions = []string{".png", ".svg", ".xpm"}
	linuxIconSizeDirs   = []string{"512x512", "256x256", "128x128", "96x96", "64x64", "48x48", "32x32", "24x24", "22x22", "16x16", "scalable"}
	linuxIconCategories = []string{"apps", "actions", "preferences", "devices", "places", "status", "categories", "mimetypes", "emblems", "applets", "legacy", "symbolic"}
)

func indexLinuxIconRoot(root string) (linuxIconRootIndex, bool) {
	root = strings.TrimSpace(root)
	if root == "" {
		return linuxIconRootIndex{}, false
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		return linuxIconRootIndex{}, false
	}

	idx := linuxIconRootIndex{
		directExact:  map[string]string{},
		directByStem: map[string][]string{},
		themedByStem: map[string][]string{},
	}
	subdirs := map[string]bool{}

	for _, entry := range entries {
		name := entry.Name()
		fullPath := filepath.Join(root, name)
		isDir := entry.IsDir()
		if !isDir && entry.Type()&os.ModeSymlink != 0 {
			if info, statErr := os.Stat(fullPath); statErr == nil {
				isDir = info.IsDir()
			} else {
				// Skip broken symlinks early so they never shadow valid fallback icons.
				continue
			}
		}
		if isDir {
			subdirs[name] = true
			continue
		}
		idx.directExact[name] = fullPath
	}

	appendIconStemsFromFiles(idx.directByStem, idx.directExact)

	recordThemedDir := func(dirPath string) {
		dirEntries, readErr := os.ReadDir(dirPath)
		if readErr != nil {
			return
		}
		files := make(map[string]string, len(dirEntries))
		for _, entry := range dirEntries {
			if entry.IsDir() {
				continue
			}
			fullPath := filepath.Join(dirPath, entry.Name())
			if entry.Type()&os.ModeSymlink != 0 && !fileExists(fullPath) {
				continue
			}
			files[entry.Name()] = fullPath
		}
		appendIconStemsFromFiles(idx.themedByStem, files)
	}

	for _, sizeDir := range linuxIconSizeDirs {
		if !subdirs[sizeDir] {
			continue
		}
		for _, category := range linuxIconCategories {
			recordThemedDir(filepath.Join(root, sizeDir, category))
		}
	}
	for _, category := range linuxIconCategories {
		if !subdirs[category] {
			continue
		}
		for _, sizeDir := range linuxIconSizeDirs {
			recordThemedDir(filepath.Join(root, category, sizeDir))
		}
	}
	for _, category := range linuxIconCategories {
		if !subdirs[category] {
			continue
		}
		recordThemedDir(filepath.Join(root, category))
	}

	return idx, true
}

func appendIconStemsFromFiles(dest map[string][]string, files map[string]string) {
	// Append in extension precedence (.png > .svg > .xpm) so lookup can fall
	// through if a higher-priority candidate later disappears or breaks.
	for _, ext := range linuxIconExtensions {
		for name, fullPath := range files {
			if !strings.HasSuffix(name, ext) {
				continue
			}
			stem := strings.TrimSuffix(name, ext)
			dest[stem] = append(dest[stem], fullPath)
		}
	}
}

func linuxDesktopIconSearchRoots() []string {
	homeDir, _ := os.UserHomeDir()
	dataRoots := linuxDesktopIconDataRoots(homeDir)
	themeParentRoots := linuxDesktopIconThemeParentRoots(dataRoots, homeDir)
	preferredThemes := linuxDesktopPreferredIconThemes(homeDir)

	paths := []string{}
	for _, theme := range preferredThemes {
		for _, themeParentRoot := range themeParentRoots {
			paths = append(paths, filepath.Join(themeParentRoot, theme))
		}
	}

	paths = append(paths, linuxDesktopInstalledIconThemeRoots(themeParentRoots)...)

	for _, theme := range []string{"hicolor", "Adwaita", "AdwaitaLegacy"} {
		for _, themeParentRoot := range themeParentRoots {
			paths = append(paths, filepath.Join(themeParentRoot, theme))
		}
	}

	for _, dataRoot := range dataRoots {
		paths = append(paths, filepath.Join(dataRoot, "pixmaps"))
	}
	// Theme roots above only walk <icons>/<theme>/.... AppImage tools such as
	// AppManager drop unthemed icons as loose files at
	// $XDG_DATA_HOME/icons/<name>.png, so include the icon directories
	// themselves as a fallback. themeParentRoots already covers ~/.icons.
	paths = append(paths, themeParentRoots...)

	return util.UniqueStrings(paths)
}

// linuxDesktopIconDataRoots returns the XDG data roots that can contain icon themes.
func linuxDesktopIconDataRoots(homeDir string) []string {
	xdgDataHome := strings.TrimSpace(os.Getenv("XDG_DATA_HOME"))
	if xdgDataHome == "" && homeDir != "" {
		xdgDataHome = filepath.Join(homeDir, ".local", "share")
	}

	xdgDataDirs := strings.Split(strings.TrimSpace(os.Getenv("XDG_DATA_DIRS")), ":")
	if len(xdgDataDirs) == 1 && xdgDataDirs[0] == "" {
		xdgDataDirs = []string{"/usr/local/share", "/usr/share"}
	}

	dataRoots := []string{xdgDataHome}
	dataRoots = append(dataRoots, xdgDataDirs...)
	return util.UniqueStrings(dataRoots)
}

// linuxDesktopIconThemeParentRoots maps XDG data roots to their icon theme directories.
func linuxDesktopIconThemeParentRoots(dataRoots []string, homeDir string) []string {
	themeParentRoots := []string{}
	for _, dataRoot := range dataRoots {
		themeParentRoots = append(themeParentRoots, filepath.Join(dataRoot, "icons"))
	}
	if homeDir != "" {
		themeParentRoots = append(themeParentRoots, filepath.Join(homeDir, ".icons"))
	}
	return util.UniqueStrings(themeParentRoots)
}

// linuxDesktopPreferredIconThemes reads common desktop settings so KDE/GNOME
// themed icons are preferred over generic fallback themes.
func linuxDesktopPreferredIconThemes(homeDir string) []string {
	if homeDir == "" {
		return nil
	}

	themes := []string{}
	for _, configPath := range []string{
		filepath.Join(homeDir, ".config", "gtk-4.0", "settings.ini"),
		filepath.Join(homeDir, ".config", "gtk-3.0", "settings.ini"),
	} {
		if value := readLinuxDesktopConfigValue(configPath, "Settings", "gtk-icon-theme-name"); value != "" {
			themes = append(themes, value)
		}
	}

	if value := readLinuxDesktopConfigValue(filepath.Join(homeDir, ".config", "kdeglobals"), "Icons", "Theme"); value != "" {
		themes = append(themes, value)
	}

	return util.UniqueStrings(themes)
}

// readLinuxDesktopConfigValue reads simple INI-style key/value settings used by
// GTK and KDE config files without depending on a desktop-specific library.
func readLinuxDesktopConfigValue(configPath string, section string, key string) string {
	file, err := os.Open(configPath)
	if err != nil {
		return ""
	}
	defer file.Close()

	prefix := key + "="
	currentSection := ""
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			currentSection = strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(line, "["), "]"))
			continue
		}
		if section != "" && currentSection != section {
			continue
		}
		if strings.HasPrefix(line, prefix) {
			return strings.TrimSpace(strings.TrimPrefix(line, prefix))
		}
	}
	return ""
}

// linuxDesktopInstalledIconThemeRoots adds installed icon themes under icon
// theme parent roots, covering KDE themes such as Breeze and Oxygen.
func linuxDesktopInstalledIconThemeRoots(themeParentRoots []string) []string {
	paths := []string{}
	for _, iconRoot := range themeParentRoots {
		iconRoot = strings.TrimSpace(iconRoot)
		entries, err := os.ReadDir(iconRoot)
		if err != nil {
			continue
		}
		for _, entry := range entries {
			if !entry.IsDir() {
				continue
			}
			paths = append(paths, filepath.Join(iconRoot, entry.Name()))
		}
	}
	sort.Strings(paths)
	return paths
}

func resolveLinuxAbsoluteIconPath(iconPath string) string {
	iconPath = strings.TrimSpace(iconPath)
	if iconPath == "" {
		return ""
	}
	if fileExists(iconPath) {
		return iconPath
	}

	if filepath.Ext(iconPath) == "" {
		for _, extension := range []string{".png", ".svg", ".xpm"} {
			candidate := iconPath + extension
			if fileExists(candidate) {
				return candidate
			}
		}
	}

	return ""
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	if err != nil {
		return false
	}
	return !info.IsDir()
}
