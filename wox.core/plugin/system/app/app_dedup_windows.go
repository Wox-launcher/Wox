package app

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"wox/util"
	"wox/util/shell"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// MS-SHLLINK fixed header offsets mirrored from wox/util/shell/shortcut_format_windows.go,
// which keeps the canonical constants unexported.
const (
	lnkHeaderSize        = 76
	lnkFlagsOffset       = 20
	lnkShowOffset        = 60
	lnkRunAsUserFlag     = 0x2000
	lnkHeaderPrefixBytes = 64 // through the end of ShowCommand at offset 60..64
)

// populateAppLaunchKey reuses the launcher's conservative link reader during indexing, never while typing.
func populateAppLaunchKey(ctx context.Context, info *appInfo) {
	info.launchKey = ""
	info.shortcutTarget = ""
	info.launchIdentity = ""
	if info.Type == AppTypeDesktop && strings.EqualFold(filepath.Ext(info.Path), ".url") {
		// Steam and browsers place identical .url copies on the Desktop and in the
		// Start Menu. The strict reader cannot describe them, so the target URL is
		// their duplicate identity; launching still opens the retained .url file.
		info.launchIdentity = urlShortcutLaunchIdentity(info.Path)
	} else if info.Type == AppTypeDesktop {
		info.launchKey = shell.DesktopLaunchKey(info.Path)
		if strings.EqualFold(filepath.Ext(info.Path), ".lnk") {
			// Hiding the bare exe does not require flattening the shortcut: its original
			// arguments, directory, elevation and Shell metadata remain in the retained .lnk.
			// The duplicate identity is display-only, so it covers any absolute target
			// (for example .msc), while shortcutTarget keeps its bare-exe .exe gate.
			if launch, err := resolveShortcutLaunch(ctx, info.Path); err == nil {
				launch.targetPath = expandWindowsEnvPath(launch.targetPath)
				launch.workingDirectory = expandWindowsEnvPath(launch.workingDirectory)
				if filepath.IsAbs(launch.targetPath) {
					if strings.EqualFold(filepath.Ext(launch.targetPath), ".exe") {
						info.shortcutTarget = appPathMatchKey(launch.targetPath)
					}
					if info.launchKey != "" {
						info.launchIdentity = shortcutLaunchIdentity(info.Path, launch)
					} else {
						// The strict reader rejected this link, so only byte-identical
						// copies with the same resolved target may merge.
						info.launchIdentity = opaqueShortcutLaunchIdentity(info.Path, launch)
					}
				}
			}
		}
	} else if target := windowsAppExecutablePath(*info); target != "" {
		// Known Folder entries name a real executable. Share its default launch key,
		// but retain the original Shell path when this entry represents the group.
		info.launchKey = shell.DesktopLaunchKey(target)
	}
}

// windowsShortcutLaunchIdentity is the permissive duplicate identity of one .lnk copy:
// normalized target, arguments, working directory, elevation, and show command.
type windowsShortcutLaunchIdentity struct {
	Target             string
	Arguments          string
	Directory          string
	RunAsAdministrator bool
	Show               int32
}

// shortcutLaunchIdentity describes a shortcut copy permissively enough to recognize
// identical Desktop/Start Menu duplicates the strict launch-key reader accepts,
// including links whose target is not a bare executable (for example .msc shortcuts).
// Arguments stay raw and case-sensitive (no trimming: a trailing space is a distinct
// launch, as the strict key preserves), and working directory/elevation/show remain
// part of the identity, so shortcuts that launch variants of the same executable are
// never merged by target alone. Links the strict reader rejects get the conservative
// opaqueShortcutLaunchIdentity instead. An incomplete launch read or an unreadable
// header yields no identity rather than guessing zero flags.
func shortcutLaunchIdentity(shortcutPath string, launch shortcutLaunchInfo) string {
	if launch.incomplete {
		return ""
	}
	runAsAdministrator, showCommand, ok := shortcutHeaderLaunchFlags(shortcutPath)
	if !ok {
		return ""
	}
	key, err := json.Marshal(windowsShortcutLaunchIdentity{
		Target:             appPathMatchKey(launch.targetPath),
		Arguments:          launch.arguments,
		Directory:          appPathMatchKey(launch.workingDirectory),
		RunAsAdministrator: runAsAdministrator,
		Show:               showCommand,
	})
	if err != nil {
		return ""
	}
	return string(key)
}

// opaqueShortcutLaunchIdentity identifies a shortcut the strict reader rejects
// (for example links carrying AppUserModelID properties) by content: only
// byte-identical copies with the same resolved target merge. The strict reader
// withholds its key precisely because it cannot interpret such links safely, so
// guessing from the readable launch fields could collapse distinct Shell
// behavior. Unreadable files yield no identity rather than guessing.
func opaqueShortcutLaunchIdentity(shortcutPath string, launch shortcutLaunchInfo) string {
	if launch.incomplete {
		return ""
	}
	hash, err := shortcutFileSHA256(shortcutPath)
	if err != nil || hash == "" {
		return ""
	}
	return "opaque:" + hash + ":" + appPathMatchKey(launch.targetPath)
}

// shortcutFileSHA256 streams a shortcut file's SHA-256 hex digest for content identity.
func shortcutFileSHA256(shortcutPath string) (string, error) {
	file, err := os.Open(shortcutPath)
	if err != nil {
		return "", err
	}
	defer file.Close()
	hash := sha256.New()
	if _, err := io.Copy(hash, file); err != nil {
		return "", err
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}

// shortcutHeaderLaunchFlags reads only the elevation flag and show command from the
// fixed MS-SHLLINK header (LinkFlags at offset 20, ShowCommand at offset 60), which
// WScript.Shell does not expose. ok is false when the header cannot be read or
// validated, so callers fail closed instead of treating failures as plain flags.
func shortcutHeaderLaunchFlags(shortcutPath string) (runAsAdministrator bool, showCommand int32, ok bool) {
	file, err := os.Open(shortcutPath)
	if err != nil {
		return false, 0, false
	}
	defer file.Close()
	header := make([]byte, lnkHeaderPrefixBytes)
	if _, err := io.ReadFull(file, header); err != nil || binary.LittleEndian.Uint32(header) != lnkHeaderSize {
		return false, 0, false
	}
	// Only the low 64 header bytes are read, which still covers the flags at
	// offset 20 and the show command at offset 60..64.
	return binary.LittleEndian.Uint32(header[lnkFlagsOffset:])&lnkRunAsUserFlag != 0,
		int32(binary.LittleEndian.Uint32(header[lnkShowOffset:])), true
}

// expandWindowsEnvPath expands %VAR% references for duplicate matching only; the
// retained shortcut path still drives the actual launch. Unresolvable values stay raw.
func expandWindowsEnvPath(value string) string {
	if !strings.Contains(value, "%") {
		return value
	}
	if expanded, err := registry.ExpandString(value); err == nil {
		return expanded
	}
	return value
}

// urlShortcutLaunchIdentity identifies a .url shortcut by its normalized target URL.
// It uses the same parser as the launcher, so the identity describes the URL that
// would actually be opened; unreadable files yield no identity (fail closed).
func urlShortcutLaunchIdentity(shortcutPath string) string {
	target, _, err := readURLShortcut(shortcutPath)
	if err != nil || target == "" {
		return ""
	}
	return "url:" + normalizeURLShortcutTarget(target)
}

// normalizeURLShortcutTarget lowercases only the scheme and host, which are
// case-insensitive, so steam:// copies differing in casing still match while
// case-significant paths stay distinct. Unparseable or scheme-less values are
// returned unchanged (trimmed), so they only merge when byte-identical.
func normalizeURLShortcutTarget(raw string) string {
	trimmed := strings.TrimSpace(raw)
	parsed, err := url.Parse(trimmed)
	if err != nil || parsed.Scheme == "" {
		return trimmed
	}
	parsed.Scheme = strings.ToLower(parsed.Scheme)
	parsed.Host = strings.ToLower(parsed.Host)
	return parsed.String()
}

// windowsAppExecutablePath resolves only bare executables and Known Folder Shell entries.
// Packaged apps, web apps and opaque AUMIDs must retain their own activation semantics.
func windowsAppExecutablePath(info appInfo) string {
	target := info.Path
	if info.Type == AppTypeAppsFolder && isAppsFolderIndexedApp(info) {
		target = resolveInboxAppsFolderPath(strings.TrimPrefix(info.Path, "shell:AppsFolder\\"))
	} else if info.Type != AppTypeDesktop {
		return ""
	}
	if !filepath.IsAbs(target) || !strings.EqualFold(filepath.Ext(target), ".exe") {
		return ""
	}
	return target
}

// deduplicateAppLaunches uses the actual known folders, including redirected user desktops/start menus.
func deduplicateAppLaunches(apps []appInfo) []appInfo {
	roots := make([]string, 4)
	for i, id := range []*windows.KNOWNFOLDERID{windows.FOLDERID_Programs, windows.FOLDERID_CommonPrograms, windows.FOLDERID_Desktop, windows.FOLDERID_PublicDesktop} {
		if root, err := windows.KnownFolderPath(id, windows.KF_FLAG_DONT_VERIFY); err == nil {
			roots[i] = strings.ToLower(filepath.Clean(root))
		}
	}
	return deduplicateWindowsApps(apps, roots)
}

// deduplicateWindowsApps merges equivalent shortcuts and lets a shortcut replace its bare exe or Known Folder entry.
// Shortcuts the strict launch-key reader rejects (and .url shortcuts, which it cannot
// describe) still merge when their launch identity matches exactly; differing
// arguments keep launch variants separate, and valid strict launch keys on both sides
// are authoritative over the permissive identity. Sorting fixes the representative and alias
// order regardless of parallel indexing completion order.
func deduplicateWindowsApps(apps []appInfo, roots []string) []appInfo {
	ordered := slices.Clone(apps)
	slices.SortFunc(ordered, func(a, b appInfo) int {
		if order := cmp.Compare(windowsAppEntryPriority(a.Path, roots), windowsAppEntryPriority(b.Path, roots)); order != 0 {
			return order
		}
		if order := strings.Compare(appPathMatchKey(a.Path), appPathMatchKey(b.Path)); order != 0 {
			return order
		}
		if order := strings.Compare(a.Name, b.Name); order != 0 {
			return order
		}
		return strings.Compare(a.Path, b.Path)
	})
	type pathKey struct{ appType, path string }
	byPath, byLaunch := make(map[pathKey]int), make(map[string]int)
	byLaunchIdentity := make(map[string]int)
	byShortcutTarget := make(map[string]int)
	result := make([]appInfo, 0, len(ordered))
	for _, info := range ordered {
		path := pathKey{info.Type, appPathMatchKey(info.Path)}
		index, found := byPath[path]
		if !found {
			if target := windowsAppExecutablePath(info); target != "" {
				index, found = byShortcutTarget[appPathMatchKey(target)]
			}
		}
		if !found && info.launchKey != "" {
			index, found = byLaunch[info.launchKey]
		}
		if !found && info.launchIdentity != "" {
			index, found = byLaunchIdentity[info.launchIdentity]
			// Strict launch keys are authoritative: two shortcuts the strict reader
			// accepts but distinguishes (variant arguments, elevation, show command)
			// must stay separate even when the permissive identity coincides, for
			// example when WScript.Shell truncates or trims the readable fields.
			if found && info.launchKey != "" {
				if representativeKey := result[index].launchKey; representativeKey != "" && representativeKey != info.launchKey {
					found = false
				}
			}
		}
		if !found {
			index = len(result)
			info.SearchableNames = slices.Clone(info.SearchableNames)
			result = append(result, info)
		} else {
			result[index].SearchableNames = append(result[index].SearchableNames, info.GetSearchCandidates(info.Name)...)
		}
		if path.path != "" {
			byPath[path] = index
		}
		if info.launchKey != "" {
			byLaunch[info.launchKey] = index
		}
		if info.launchIdentity != "" {
			byLaunchIdentity[info.launchIdentity] = index
		}
		// Shortcuts sort before Known Folder entries and executables. Keep the highest-priority
		// shortcut for their target without merging distinct shortcuts with each other.
		if info.shortcutTarget != "" {
			if _, exists := byShortcutTarget[info.shortcutTarget]; !exists {
				byShortcutTarget[info.shortcutTarget] = index
			}
		}
	}
	for i := range result {
		result[i].SearchableNames = util.UniqueStrings(result[i].SearchableNames)
		slices.Sort(result[i].SearchableNames)
	}
	return result
}

// windowsAppEntryPriority prefers Start Menu and desktop links, other links, AppsFolder, then bare exe.
func windowsAppEntryPriority(path string, roots []string) int {
	if strings.HasPrefix(path, "shell:AppsFolder\\") {
		return 4
	}
	if strings.EqualFold(filepath.Ext(path), ".exe") {
		return 5
	}
	key := appPathMatchKey(path)
	for i, root := range roots {
		if root != "" && strings.HasPrefix(key, root+string(filepath.Separator)) {
			return min(i, 2)
		}
	}
	return 3
}
