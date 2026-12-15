package app

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestResolveLinuxDesktopIconFindsUnthemedXDGDataHomeIcon(t *testing.T) {
	dataHome, _ := isolateLinuxIconEnv(t)
	iconPath := writeLinuxIconFile(t, filepath.Join(dataHome, "icons"), "appmanager-demo.png")

	assert.Equal(t, iconPath, resolveLinuxDesktopIcon("appmanager-demo"))
}

func TestResolveLinuxDesktopIconFindsUnthemedXDGDataDirsIcon(t *testing.T) {
	_, dataDirs := isolateLinuxIconEnv(t)
	iconPath := writeLinuxIconFile(t, filepath.Join(dataDirs, "icons"), "appimage-loose.png")

	assert.Equal(t, iconPath, resolveLinuxDesktopIcon("appimage-loose"))
}

func TestResolveLinuxDesktopIconLoadsAbsoluteIconPath(t *testing.T) {
	isolateLinuxIconEnv(t)
	iconPath := writeLinuxIconFile(t, t.TempDir(), "absolute-app.png")

	assert.Equal(t, iconPath, resolveLinuxDesktopIcon(iconPath))
}

func TestResolveLinuxDesktopIconPrefersThemedIconOverLooseFile(t *testing.T) {
	dataHome, _ := isolateLinuxIconEnv(t)
	writeLinuxIconFile(t, filepath.Join(dataHome, "icons"), "themed-app.png")
	themedPath := writeLinuxIconFile(t, filepath.Join(dataHome, "icons", "hicolor", "48x48", "apps"), "themed-app.png")

	assert.Equal(t, themedPath, resolveLinuxDesktopIcon("themed-app"))
}

func TestParseLinuxDesktopEntrySearchableNamesOrderIsDeterministic(t *testing.T) {
	desktopPath := filepath.Join(t.TempDir(), "org.example.App.desktop")
	content := `[Desktop Entry]
Type=Application
Name=Example App
Name[zh_CN]=示例应用
Name[ja]=サンプルアプリ
Name[fr]=Application Exemple
Name[de]=Beispielanwendung
GenericName=Utility
GenericName[zh_CN]=工具
GenericName[ja]=ユーティリティ
GenericName[fr]=Utilitaire
StartupWMClass=example-app
`
	require.NoError(t, os.WriteFile(desktopPath, []byte(content), 0o644))

	first, err := parseLinuxDesktopEntry(desktopPath)
	require.NoError(t, err)
	require.NotEmpty(t, first.SearchableNames)

	for i := 0; i < 50; i++ {
		next, parseErr := parseLinuxDesktopEntry(desktopPath)
		require.NoError(t, parseErr)
		assert.Equal(t, first.SearchableNames, next.SearchableNames)
	}
}

func TestResolveLinuxDesktopIconPrecedenceAndMissing(t *testing.T) {
	dataHome, _ := isolateLinuxIconEnv(t)
	hicolor := filepath.Join(dataHome, "icons", "hicolor")

	// category/size vs size/category: size/category wins.
	writeLinuxIconFile(t, filepath.Join(hicolor, "apps", "512x512"), "size-cat-app.png")
	preferred := writeLinuxIconFile(t, filepath.Join(hicolor, "48x48", "apps"), "size-cat-app.png")
	assert.Equal(t, preferred, resolveLinuxDesktopIcon("size-cat-app"))

	// Larger size dir wins over smaller size dir, and .png wins over .svg in same dir.
	writeLinuxIconFile(t, filepath.Join(hicolor, "48x48", "apps"), "multi-ext-app.png")
	writeLinuxIconFile(t, filepath.Join(hicolor, "512x512", "apps"), "multi-ext-app.svg")
	png512 := writeLinuxIconFile(t, filepath.Join(hicolor, "512x512", "apps"), "multi-ext-app.png")
	// Reset snapshot so newly created files are picked up immediately in the same test.
	linuxIconSnapshotPtr.Store(nil)
	assert.Equal(t, png512, resolveLinuxDesktopIcon("multi-ext-app"))

	// Symlinked icon file works, and missing icon returns empty string.
	target := writeLinuxIconFile(t, filepath.Join(t.TempDir()), "real-icon.png")
	symlinkDir := filepath.Join(hicolor, "128x128", "apps")
	require.NoError(t, os.MkdirAll(symlinkDir, 0o755))
	symlinkPath := filepath.Join(symlinkDir, "symlinked-app.png")
	require.NoError(t, os.Symlink(target, symlinkPath))
	linuxIconSnapshotPtr.Store(nil)
	assert.Equal(t, symlinkPath, resolveLinuxDesktopIcon("symlinked-app"))
	assert.Equal(t, "", resolveLinuxDesktopIcon("definitely-missing-icon"))
}

func TestResolveLinuxDesktopIconReverseDNSAndBrokenSymlinkFallback(t *testing.T) {
	dataHome, dataDirs := isolateLinuxIconEnv(t)

	// Reverse-DNS icon name in pixmaps and icons must match despite filepath.Ext returning ".App".
	pixmapPath := writeLinuxIconFile(t, filepath.Join(dataDirs, "pixmaps"), "org.example.App.png")
	assert.Equal(t, pixmapPath, resolveLinuxDesktopIcon("org.example.App"))

	looseIconPath := writeLinuxIconFile(t, filepath.Join(dataHome, "icons"), "org.example.Loose.png")
	resetPlatformIconLookupCache()
	assert.Equal(t, looseIconPath, resolveLinuxDesktopIcon("org.example.Loose"))

	// Broken higher-priority PNG symlink must fall through to valid SVG in same directory.
	hicolor512 := filepath.Join(dataHome, "icons", "hicolor", "512x512", "apps")
	require.NoError(t, os.MkdirAll(hicolor512, 0o755))
	require.NoError(t, os.Symlink("/nonexistent/broken-icon.png", filepath.Join(hicolor512, "fallback-app.png")))
	validSVG := writeLinuxIconFile(t, hicolor512, "fallback-app.svg")
	resetPlatformIconLookupCache()
	assert.Equal(t, validSVG, resolveLinuxDesktopIcon("fallback-app"))
}

func isolateLinuxIconEnv(t *testing.T) (string, string) {
	t.Helper()

	homeDir := t.TempDir()
	dataHome := filepath.Join(homeDir, ".local", "share")
	dataDirs := filepath.Join(homeDir, "usr", "share")
	require.NoError(t, os.MkdirAll(dataHome, 0o755))
	require.NoError(t, os.MkdirAll(dataDirs, 0o755))

	t.Setenv("HOME", homeDir)
	t.Setenv("XDG_DATA_HOME", dataHome)
	t.Setenv("XDG_DATA_DIRS", dataDirs)

	return dataHome, dataDirs
}

func writeLinuxIconFile(t *testing.T, dir string, name string) string {
	t.Helper()

	require.NoError(t, os.MkdirAll(dir, 0o755))
	iconPath := filepath.Join(dir, name)
	require.NoError(t, os.WriteFile(iconPath, []byte("png"), 0o644))
	return iconPath
}
