//go:build linux

package app

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLinuxDeduplicationXDGOverrideAndExecEquivalence(t *testing.T) {
	binDir := t.TempDir()
	claudeBin := writeTestExecutable(t, binDir, "claude-desktop")
	t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("XDG_CURRENT_DESKTOP", "KDE")

	localRoot := filepath.Join(t.TempDir(), "local-apps")
	systemRoot := filepath.Join(t.TempDir(), "system-apps")
	roots := []string{localRoot, systemRoot}

	t.Run("same Desktop File ID overrides system entry even with custom Exec", func(t *testing.T) {
		localPath := writeTestDesktopFile(t, localRoot, "claude-desktop.desktop", `[Desktop Entry]
Type=Application
Name=Claude
Exec=claude-desktop --custom-flag %U
`)
		systemPath := writeTestDesktopFile(t, systemRoot, "claude-desktop.desktop", `[Desktop Entry]
Type=Application
Name=Claude System
Exec=claude-desktop %U
`)
		localApp := loadTestLinuxApp(t, localPath, "Claude")
		systemApp := loadTestLinuxApp(t, systemPath, "Claude System")

		got := deduplicateLinuxApps([]appInfo{systemApp, localApp}, roots)
		require.Len(t, got, 1)
		assert.Equal(t, localPath, got[0].Path)
		assert.Contains(t, got[0].SearchableNames, "Claude System")

		reversed := deduplicateLinuxApps([]appInfo{localApp, systemApp}, roots)
		assert.Equal(t, got, reversed)
	})

	t.Run("different Desktop File IDs with equivalent Exec merge in XDG precedence order", func(t *testing.T) {
		localPath := writeTestDesktopFile(t, localRoot, "com.anthropic.Claude.desktop", `[Desktop Entry]
Type=Application
Name=Claude
Exec=claude-desktop %U
`)
		systemPath := writeTestDesktopFile(t, systemRoot, "claude-desktop.desktop", `[Desktop Entry]
Type=Application
Name=Claude Desktop
Exec=`+claudeBin+` %u
`)
		localApp := loadTestLinuxApp(t, localPath, "Claude")
		systemApp := loadTestLinuxApp(t, systemPath, "Claude Desktop")
		require.NotEmpty(t, localApp.launchKey)
		assert.Equal(t, localApp.launchKey, systemApp.launchKey)

		got := deduplicateLinuxApps([]appInfo{systemApp, localApp}, roots)
		require.Len(t, got, 1)
		assert.Equal(t, localPath, got[0].Path)
		assert.Contains(t, got[0].SearchableNames, "Claude Desktop")
	})

	t.Run("nested subdirectory Desktop File ID matches hyphenated user override", func(t *testing.T) {
		localPath := writeTestDesktopFile(t, localRoot, "kde-demo.desktop", `[Desktop Entry]
Type=Application
Name=Demo Local
Exec=demo --local
`)
		systemPath := writeTestDesktopFile(t, filepath.Join(systemRoot, "kde"), "demo.desktop", `[Desktop Entry]
Type=Application
Name=Demo System
Exec=demo --system
`)
		localApp := loadTestLinuxApp(t, localPath, "Demo Local")
		systemApp := loadTestLinuxApp(t, systemPath, "Demo System")

		got := deduplicateLinuxApps([]appInfo{systemApp, localApp}, roots)
		require.Len(t, got, 1)
		assert.Equal(t, localPath, got[0].Path)
	})

	t.Run("root prefix match respects directory boundaries", func(t *testing.T) {
		outsidePath := filepath.Join(systemRoot+"-other", "foo.desktop")
		priority, desktopID := linuxDesktopRootMatch(outsidePath, roots)
		assert.Equal(t, len(roots), priority)
		assert.Equal(t, "", desktopID)
	})
}

func TestLinuxDeduplicationPreservesDistinctAppsAndVariants(t *testing.T) {
	realBinDir := t.TempDir()
	symlinkBinDir := filepath.Join(t.TempDir(), "bin-link")
	require.NoError(t, os.Symlink(realBinDir, symlinkBinDir))

	systemSettingsBin := writeTestExecutable(t, realBinDir, "systemsettings")
	kinfocenterBin := filepath.Join(realBinDir, "kinfocenter")
	require.NoError(t, os.Symlink(systemSettingsBin, kinfocenterBin))
	writeTestExecutable(t, realBinDir, "evince")
	writeTestExecutable(t, realBinDir, "papers")
	writeTestExecutable(t, realBinDir, "thunar")

	t.Setenv("PATH", realBinDir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("XDG_CURRENT_DESKTOP", "KDE")

	root := t.TempDir()
	roots := []string{root}

	t.Run("same Name with different binaries are not merged", func(t *testing.T) {
		evince := loadTestLinuxApp(t, writeTestDesktopFile(t, root, "org.gnome.Evince.desktop", "[Desktop Entry]\nType=Application\nName=Document Viewer\nExec=evince %U\n"), "Document Viewer")
		papers := loadTestLinuxApp(t, writeTestDesktopFile(t, root, "org.gnome.Papers.desktop", "[Desktop Entry]\nType=Application\nName=Document Viewer\nExec=papers %U\n"), "Document Viewer")

		got := deduplicateLinuxApps([]appInfo{evince, papers}, roots)
		assert.Len(t, got, 2)
	})

	t.Run("argv0-sensitive executable symlink is not merged while parent dir symlink is canonicalized", func(t *testing.T) {
		settings := loadTestLinuxApp(t, writeTestDesktopFile(t, root, "systemsettings.desktop", "[Desktop Entry]\nType=Application\nName=System Settings\nExec=systemsettings\n"), "System Settings")
		infoCenter := loadTestLinuxApp(t, writeTestDesktopFile(t, root, "org.kde.kinfocenter.desktop", "[Desktop Entry]\nType=Application\nName=Info Center\nExec=kinfocenter\n"), "Info Center")
		settingsViaDirLink := loadTestLinuxApp(t, writeTestDesktopFile(t, root, "systemsettings-alt.desktop", "[Desktop Entry]\nType=Application\nName=System Settings Alt\nExec="+filepath.Join(symlinkBinDir, "systemsettings")+"\n"), "System Settings Alt")

		assert.NotEqual(t, settings.launchKey, infoCenter.launchKey)
		assert.Equal(t, settings.launchKey, settingsViaDirLink.launchKey)

		got := deduplicateLinuxApps([]appInfo{settings, infoCenter, settingsViaDirLink}, roots)
		require.Len(t, got, 2)
	})

	t.Run("distinct arguments, working dir, terminal, env, and opaque field codes stay separate", func(t *testing.T) {
		thunarMain := loadTestLinuxApp(t, writeTestDesktopFile(t, root, "thunar.desktop", "[Desktop Entry]\nType=Application\nName=Thunar\nExec=thunar %U\n"), "Thunar")
		thunarBulk := loadTestLinuxApp(t, writeTestDesktopFile(t, root, "thunar-bulk.desktop", "[Desktop Entry]\nType=Application\nName=Bulk Rename\nExec=thunar --bulk-rename %F\n"), "Bulk Rename")
		thunarTerm := loadTestLinuxApp(t, writeTestDesktopFile(t, root, "thunar-term.desktop", "[Desktop Entry]\nType=Application\nName=Thunar Terminal\nExec=thunar\nTerminal=true\n"), "Thunar Terminal")
		thunarDir := loadTestLinuxApp(t, writeTestDesktopFile(t, root, "thunar-dir.desktop", "[Desktop Entry]\nType=Application\nName=Thunar Dir\nExec=thunar\nPath=/tmp\n"), "Thunar Dir")
		opaqueA := loadTestLinuxApp(t, writeTestDesktopFile(t, root, "opaque-a.desktop", "[Desktop Entry]\nType=Application\nName=Opaque A\nExec=thunar --caption %c\n"), "Opaque A")
		opaqueB := loadTestLinuxApp(t, writeTestDesktopFile(t, root, "opaque-b.desktop", "[Desktop Entry]\nType=Application\nName=Opaque B\nExec=thunar --caption %c\n"), "Opaque B")

		assert.Empty(t, opaqueA.launchKey)
		assert.Empty(t, opaqueB.launchKey)

		got := deduplicateLinuxApps([]appInfo{thunarMain, thunarBulk, thunarTerm, thunarDir, opaqueA, opaqueB}, roots)
		assert.Len(t, got, 6)
	})

	t.Run("env wrapper normalizes wrapped command and preserves env differences", func(t *testing.T) {
		envA := buildLinuxDesktopLaunchKey("env FOO=1 thunar %U", "", false)
		envB := buildLinuxDesktopLaunchKey("env FOO=1 "+filepath.Join(symlinkBinDir, "thunar")+" %u", "", false)
		envC := buildLinuxDesktopLaunchKey("env FOO=2 thunar %U", "", false)
		assert.NotEmpty(t, envA)
		assert.Equal(t, envA, envB)
		assert.NotEqual(t, envA, envC)
	})

	t.Run("escaped literal percent is preserved and does not trigger opaque detection", func(t *testing.T) {
		key := buildLinuxDesktopLaunchKey("thunar --label %%c %U", "", false)
		assert.NotEmpty(t, key)
		assert.Contains(t, key, `"--label"`)
		assert.Contains(t, key, `"%c"`)
	})
}

func TestLinuxDesktopSessionVisibility(t *testing.T) {
	assert.True(t, linuxDesktopVisibleInSession("", "", "KDE"))
	assert.True(t, linuxDesktopVisibleInSession("KDE;", "", "KDE"))
	assert.False(t, linuxDesktopVisibleInSession("KDE;", "", "GNOME"))
	assert.False(t, linuxDesktopVisibleInSession("", "KDE;", "KDE"))
	assert.False(t, linuxDesktopVisibleInSession("", "KDE", "KDE"))
	assert.True(t, linuxDesktopVisibleInSession("", "KDE;", "GNOME"))
	assert.True(t, linuxDesktopVisibleInSession("GNOME;", "", "ubuntu:GNOME"))
	assert.False(t, linuxDesktopVisibleInSession("GNOME;", "ubuntu;", "ubuntu:GNOME"))
	assert.False(t, linuxDesktopVisibleInSession("KDE;", "", ""))
	assert.True(t, linuxDesktopVisibleInSession("", "KDE;", ""))
}

func TestLinuxDeduplicationRebuildCacheAndSessionSwitch(t *testing.T) {
	ctx := context.Background()
	localRoot := filepath.Join(t.TempDir(), ".local", "share", "applications")
	systemRoot := filepath.Join(t.TempDir(), "usr", "share", "applications")
	t.Setenv("XDG_DATA_HOME", filepath.Dir(localRoot))
	t.Setenv("XDG_DATA_DIRS", filepath.Dir(systemRoot))

	kdeMonitor := writeTestDesktopFile(t, systemRoot, "gnome-system-monitor-kde.desktop", `[Desktop Entry]
Type=Application
Name=GNOME System Monitor
Exec=gnome-system-monitor
OnlyShowIn=KDE;
`)
	gnomeMonitor := writeTestDesktopFile(t, systemRoot, "org.gnome.SystemMonitor.desktop", `[Desktop Entry]
Type=Application
Name=System Monitor
Exec=gnome-system-monitor
NotShowIn=KDE;
`)
	localClaude := writeTestDesktopFile(t, localRoot, "com.anthropic.Claude.desktop", `[Desktop Entry]
Type=Application
Name=Claude
Exec=claude-desktop %U
`)
	systemClaude := writeTestDesktopFile(t, systemRoot, "claude-desktop.desktop", `[Desktop Entry]
Type=Application
Name=Claude Global
Exec=claude-desktop %U
`)

	rawApps := []appInfo{
		{Name: "GNOME System Monitor", Path: kdeMonitor, Type: AppTypeDesktop},
		{Name: "System Monitor", Path: gnomeMonitor, Type: AppTypeDesktop},
		{Name: "Claude", Path: localClaude, Type: AppTypeDesktop},
		{Name: "Claude Global", Path: systemClaude, Type: AppTypeDesktop},
	}

	encoded, err := json.Marshal(appCacheFile{Version: appCacheVersion, Apps: rawApps})
	require.NoError(t, err)
	cached, err := parseAppCacheContent(encoded)
	require.NoError(t, err)
	require.Len(t, cached, 4)

	// Simulate starting in KDE session from cache.
	t.Setenv("XDG_CURRENT_DESKTOP", "KDE")
	for i := range cached {
		populateAppLaunchKey(ctx, &cached[i])
	}
	a := &ApplicationPlugin{api: emptyAPIImpl{}, retriever: appRetriever, apps: cached}
	a.rebuildQueryEntries(ctx)
	entries, _ := a.getQueryEntriesSnapshot()
	gotPaths := make([]string, len(entries))
	for i := range entries {
		gotPaths[i] = entries[i].info.Path
	}
	assert.Equal(t, []string{localClaude, kdeMonitor}, gotPaths)
	assert.Len(t, a.apps, 4)

	// Ignoring the local Claude entry promotes the system Claude entry without leaking stale aliases.
	a.ignoredApps = []ignoredApp{{Path: localClaude}}
	a.rebuildQueryEntries(ctx)
	entries, _ = a.getQueryEntriesSnapshot()
	gotPaths = make([]string, len(entries))
	for i := range entries {
		gotPaths[i] = entries[i].info.Path
	}
	assert.Equal(t, []string{systemClaude, kdeMonitor}, gotPaths)
	assert.False(t, slices.Contains(entries[0].info.SearchableNames, "Claude"))

	// Simulate restarting in GNOME session from the exact same cached sources.
	a.ignoredApps = nil
	t.Setenv("XDG_CURRENT_DESKTOP", "GNOME")
	for i := range a.apps {
		populateAppLaunchKey(ctx, &a.apps[i])
	}
	a.rebuildQueryEntries(ctx)
	entries, _ = a.getQueryEntriesSnapshot()
	gotPaths = make([]string, len(entries))
	for i := range entries {
		gotPaths[i] = entries[i].info.Path
	}
	assert.Equal(t, []string{localClaude, gnomeMonitor}, gotPaths)

	// Verify equals detects desktopHidden changes.
	before := a.apps[0]
	after := before
	after.desktopHidden = !before.desktopHidden
	assert.False(t, before.equals(after))

	// Verify deduplication does not mutate input SearchableNames slice.
	originalAliases := []string{"Existing"}
	localWithAlias := appInfo{Name: "Claude", Path: localClaude, SearchableNames: originalAliases, Type: AppTypeDesktop, launchKey: "same"}
	systemWithAlias := appInfo{Name: "Claude Global", Path: systemClaude, Type: AppTypeDesktop, launchKey: "same"}
	_ = deduplicateLinuxApps([]appInfo{localWithAlias, systemWithAlias}, []string{localRoot, systemRoot})
	assert.True(t, reflect.DeepEqual(originalAliases, []string{"Existing"}))
}

func writeTestDesktopFile(t *testing.T, dir, name, content string) string {
	t.Helper()
	require.NoError(t, os.MkdirAll(dir, 0o755))
	path := filepath.Join(dir, name)
	require.NoError(t, os.WriteFile(path, []byte(content), 0o644))
	return path
}

func writeTestExecutable(t *testing.T, dir, name string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	require.NoError(t, os.WriteFile(path, []byte("#!/bin/sh\n"), 0o755))
	return path
}

func loadTestLinuxApp(t *testing.T, path, name string) appInfo {
	t.Helper()
	info := appInfo{
		Name: name,
		Path: path,
		Type: AppTypeDesktop,
	}
	populateAppLaunchKey(context.Background(), &info)
	return info
}
