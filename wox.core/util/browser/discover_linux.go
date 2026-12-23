//go:build linux

package browser

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"wox/common"
)

// discoverPlatformBrowsers scans XDG desktop entry directories in precedence
// order so native, Flatpak, and Snap browsers appear alongside canonical ones.
func discoverPlatformBrowsers() []browserLaunchTarget {
	return buildLinuxDiscoveredBrowsers(
		linuxBrowserDesktopRoots(),
		exec.LookPath,
		resolveLinuxBrowserIcon,
		getLinuxBrowserCandidateCommands,
	)
}

func linuxBrowserDesktopRoots() []string {
	homeDir, _ := os.UserHomeDir()
	xdgDataHome := strings.TrimSpace(os.Getenv("XDG_DATA_HOME"))
	if xdgDataHome == "" && homeDir != "" {
		xdgDataHome = filepath.Join(homeDir, ".local", "share")
	}

	xdgDataDirs := strings.Split(strings.TrimSpace(os.Getenv("XDG_DATA_DIRS")), ":")
	if len(xdgDataDirs) == 1 && xdgDataDirs[0] == "" {
		xdgDataDirs = []string{"/usr/local/share", "/usr/share"}
	}

	var roots []string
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
		if trimmed := strings.TrimSpace(dir); trimmed != "" {
			roots = append(roots, filepath.Join(trimmed, "applications"))
		}
	}

	clean := make([]string, 0, len(roots))
	seen := map[string]struct{}{}
	for _, root := range roots {
		cleaned := filepath.Clean(strings.TrimSpace(root))
		if cleaned == "" || cleaned == "." {
			continue
		}
		if _, exists := seen[cleaned]; exists {
			continue
		}
		seen[cleaned] = struct{}{}
		clean = append(clean, cleaned)
	}
	return clean
}

func resolveLinuxBrowserIcon(iconName string) common.WoxImage {
	name := strings.TrimSpace(iconName)
	if name == "" {
		return common.WoxImage{}
	}
	if filepath.IsAbs(name) {
		if _, err := os.Stat(name); err == nil {
			return common.NewWoxImageAbsolutePath(name)
		}
	}
	homeDir, _ := os.UserHomeDir()
	baseDirs := []string{
		filepath.Join(homeDir, ".local", "share", "icons"),
		filepath.Join(homeDir, ".icons"),
		"/usr/local/share/icons",
		"/usr/share/icons",
		"/usr/share/pixmaps",
	}
	exts := []string{".svg", ".png", ".xpm"}
	for _, baseDir := range baseDirs {
		if baseDir == "" {
			continue
		}
		for _, ext := range exts {
			direct := filepath.Join(baseDir, name+ext)
			if _, err := os.Stat(direct); err == nil {
				return common.NewWoxImageAbsolutePath(direct)
			}
		}
		entries, err := os.ReadDir(baseDir)
		if err != nil {
			continue
		}
		for _, entry := range entries {
			if !entry.IsDir() {
				continue
			}
			for _, sizeDir := range []string{"scalable", "256x256", "128x128", "64x64", "48x48"} {
				for _, ext := range exts {
					candidate := filepath.Join(baseDir, entry.Name(), sizeDir, "apps", name+ext)
					if _, err := os.Stat(candidate); err == nil {
						return common.NewWoxImageAbsolutePath(candidate)
					}
				}
			}
		}
	}
	return common.WoxImage{}
}

// detectDefaultBrowserTarget resolves the Linux default browser .desktop entry
// so extension URLs and private launches run the real browser executable.
func detectDefaultBrowserTarget() (browserLaunchTarget, bool) {
	output, err := exec.Command("xdg-settings", "get", "default-web-browser").Output()
	if err == nil {
		desktopID := strings.TrimSpace(string(output))
		if desktopID != "" {
			targetID := "linux:" + strings.ToLower(desktopID)
			canonicalID := browserIDFromLinuxDesktopFile(desktopID)
			for _, target := range discoverPlatformBrowsers() {
				if target.ID == targetID || (canonicalID != "" && target.ID == canonicalID && strings.EqualFold(desktopID, filepath.Base(target.Executable)+".desktop")) {
					return target, true
				}
			}
			if target, ok := readLinuxDesktopBrowserTarget(desktopID); ok {
				return target, true
			}
			if canonicalID != "" {
				return resolveBrowserLaunchTarget(canonicalID)
			}
		}
	}
	if canonicalID := DefaultBrowserID(); canonicalID != "" {
		return resolveBrowserLaunchTarget(canonicalID)
	}
	return browserLaunchTarget{}, false
}

func readLinuxDesktopBrowserTarget(desktopID string) (browserLaunchTarget, bool) {
	for _, root := range linuxBrowserDesktopRoots() {
		fullPath := filepath.Join(root, desktopID)
		data, err := os.ReadFile(fullPath)
		if err != nil {
			continue
		}
		entry := parseLinuxDesktopEntryData(desktopID, fullPath, data)
		executable, baseArgs, ok := parseLinuxDesktopExec(entry.Exec)
		if !ok {
			continue
		}
		if !filepath.IsAbs(executable) {
			resolved, err := exec.LookPath(executable)
			if err != nil {
				continue
			}
			executable = resolved
		}
		id := matchLinuxCanonicalBrowserID(entry.DesktopID, entry.Name, executable)
		if id == "" {
			id = "linux:" + strings.ToLower(desktopID)
		}
		privateFamily := inferPrivateFamily(entry.DesktopID, entry.Name, executable, strings.Join(baseArgs, " "))
		if opt, isCanonical := canonicalBrowserOption(id); isCanonical {
			privateFamily = opt.ID
		}
		return browserLaunchTarget{
			ID:            id,
			Label:         entry.Name,
			Executable:    executable,
			BaseArgs:      baseArgs,
			PrivateFamily: privateFamily,
		}, true
	}
	return browserLaunchTarget{}, false
}
