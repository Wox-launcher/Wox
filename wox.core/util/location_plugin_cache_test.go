package util

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func initPluginCacheTestLocation(t *testing.T) {
	t.Helper()
	dataDir := t.TempDir()
	t.Setenv(TestWoxDataDirEnv, dataDir)
	t.Setenv(TestUserDataDirEnv, filepath.Join(dataDir, "user"))
	require.NoError(t, GetLocation().Init())
}

func TestPluginCacheDirectoryUsesPluginID(t *testing.T) {
	initPluginCacheTestLocation(t)

	pluginID := "aaaaaaaa-0000-4000-8aaa-000000000007"
	folder, err := GetLocation().GetPluginCacheDirectory(pluginID)
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(GetLocation().GetCacheDirectory(), "plugins", pluginID), folder)
}

func TestEnsurePluginCacheDirectoryCreatesFolder(t *testing.T) {
	initPluginCacheTestLocation(t)

	folder, err := GetLocation().EnsurePluginCacheDirectory("gif-search")
	require.NoError(t, err)
	info, statErr := os.Stat(folder)
	require.NoError(t, statErr)
	assert.True(t, info.IsDir())
}

func TestRemovePluginCacheDirectoryDeletesFolder(t *testing.T) {
	initPluginCacheTestLocation(t)

	folder, err := GetLocation().EnsurePluginCacheDirectory("to-remove")
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(folder, "download.gif"), []byte("gif"), 0644))

	require.NoError(t, GetLocation().RemovePluginCacheDirectory("to-remove"))
	_, statErr := os.Stat(folder)
	assert.True(t, os.IsNotExist(statErr))
}

func TestRemovePluginCacheDirectoryIgnoresMissingFolder(t *testing.T) {
	initPluginCacheTestLocation(t)
	require.NoError(t, GetLocation().RemovePluginCacheDirectory("never-created"))
}

func TestPluginCacheDirectoryRejectsUnsafeIDs(t *testing.T) {
	initPluginCacheTestLocation(t)

	for _, pluginID := range []string{"", "../escape", "foo/bar", `foo\bar`, "foo/../bar"} {
		_, err := GetLocation().GetPluginCacheDirectory(pluginID)
		assert.Error(t, err, pluginID)
	}
}

func TestLocationCachesDerivedPathsAcrossInitAndUpdate(t *testing.T) {
	initPluginCacheTestLocation(t)

	loc := GetLocation()
	assert.Equal(t, filepath.Join(loc.GetWoxDataDirectory(), "log"), loc.GetLogDirectory())
	assert.Equal(t, filepath.Join(loc.GetWoxDataDirectory(), "cache"), loc.GetCacheDirectory())
	assert.Equal(t, filepath.Join(loc.GetCacheDirectory(), "plugins"), loc.GetPluginCacheRootDirectory())
	assert.Equal(t, filepath.Join(loc.GetCacheDirectory(), "images"), loc.GetImageCacheDirectory())
	assert.Equal(t, filepath.Join(loc.GetUserDataDirectory(), "plugins"), loc.GetPluginDirectory())
	assert.Equal(t, filepath.Join(loc.GetUserDataDirectory(), "themes"), loc.GetThemeDirectory())
	assert.Equal(t, filepath.Join(loc.GetUserDataDirectory(), "settings"), loc.GetPluginSettingDirectory())

	newUserDir := filepath.Join(t.TempDir(), "custom-user")
	loc.UpdateUserDataDirectory(filepath.ToSlash(newUserDir) + "/sub")
	expectedUserDir := filepath.Join(newUserDir, "sub")
	assert.Equal(t, expectedUserDir, loc.GetUserDataDirectory())
	assert.Equal(t, filepath.Join(expectedUserDir, "plugins"), loc.GetPluginDirectory())
	assert.Equal(t, filepath.Join(expectedUserDir, "themes"), loc.GetThemeDirectory())
	assert.Equal(t, filepath.Join(expectedUserDir, "settings"), loc.GetPluginSettingDirectory())
}
