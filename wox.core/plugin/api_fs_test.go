package plugin

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"wox/database"
	"wox/setting"
	"wox/setting/definition"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

func openFSTestPlugin(t *testing.T, id string, defs definition.PluginSettingDefinitions, caps ...PluginCapability) (*Instance, API) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "fs_settings.db")), &gorm.Config{Logger: gormlogger.Default.LogMode(gormlogger.Silent)})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { _ = sqlDB.Close() })
	require.NoError(t, db.AutoMigrate(&database.PluginSetting{}, &database.Oplog{}))

	inst := sandboxedInstance(id, nil, caps...)
	inst.Metadata.SettingDefinitions = defs
	inst.Setting = setting.NewPluginSetting(setting.NewPluginSettingStore(db, id), defs.ToMap())
	return inst, NewAPI(inst)
}

func TestFSCapabilityAndDefaultValueRejection(t *testing.T) {
	ctx := context.Background()
	allowedDir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(allowedDir, "hello.txt"), []byte("hi"), 0o644))

	// Even if plugin.json DefaultValue points to an existing directory, it must NEVER authorize access.
	defs := definition.PluginSettingDefinitions{
		{
			Type: definition.PluginSettingDefinitionTypeDirPath,
			Value: &definition.PluginSettingValueDirPath{
				Key:          "rootDir",
				DefaultValue: allowedDir,
			},
		},
	}

	_, noCapAPI := openFSTestPlugin(t, "no-fs-cap", defs)
	assert.Contains(t, noCapAPI.ListDir(ctx, ListDirOption{Path: allowedDir}).ErrMsg, "permission denied")
	assert.Contains(t, noCapAPI.StatPath(ctx, StatPathOption{Path: allowedDir}).ErrMsg, "permission denied")
	assert.Contains(t, noCapAPI.ReadFile(ctx, ReadFileOption{Path: filepath.Join(allowedDir, "hello.txt")}).ErrMsg, "permission denied")
	assert.Contains(t, noCapAPI.OpenFolder(ctx, OpenFolderOption{Path: allowedDir}).ErrMsg, "permission denied")

	_, withCapAPI := openFSTestPlugin(t, "with-fs-cap", defs, PluginCapabilityFilesystemRead, PluginCapabilityOpenFolder)
	assert.Contains(t, withCapAPI.ListDir(ctx, ListDirOption{Path: allowedDir}).ErrMsg, "no authorized directories")
	assert.Contains(t, withCapAPI.StatPath(ctx, StatPathOption{Path: allowedDir}).ErrMsg, "no authorized directories")
	assert.Contains(t, withCapAPI.ReadFile(ctx, ReadFileOption{Path: filepath.Join(allowedDir, "hello.txt")}).ErrMsg, "no authorized directories")
	assert.Contains(t, withCapAPI.OpenFolder(ctx, OpenFolderOption{Path: allowedDir}).ErrMsg, "no authorized directories")
}

func TestDirPathSettingsBlockPluginSelfWriteAndAllowTrustedUI(t *testing.T) {
	ctx := context.Background()
	rootDir := t.TempDir()

	tableRows, err := json.Marshal([]map[string]any{
		{"dirPath": rootDir, "disabled": false},
	})
	require.NoError(t, err)

	defs := definition.PluginSettingDefinitions{
		{
			Type:               definition.PluginSettingDefinitionTypeTable,
			IsPlatformSpecific: true,
			Value: &definition.PluginSettingValueTable{
				Key:          "scanDirectories",
				DefaultValue: "[]",
				Columns: []definition.PluginSettingValueTableColumn{
					{Key: "dirPath", Type: definition.PluginSettingValueTableColumnTypeDirPath},
					{Key: "disabled", Type: definition.PluginSettingValueTableColumnTypeCheckbox},
				},
			},
		},
		{
			Type: definition.PluginSettingDefinitionTypeDirPath,
			Value: &definition.PluginSettingValueDirPath{
				Key: "singleDir",
			},
		},
	}

	_, api := openFSTestPlugin(t, "dir-write-guard", defs, PluginCapabilityFilesystemRead)

	// Untrusted plugin writes via SetSetting, platform-suffixed key, and SetSettings must be denied.
	res := api.SetSetting(ctx, SetSettingOption{Key: "scanDirectories", Value: string(tableRows), PlatformSpecific: true})
	assert.False(t, res.Success)
	assert.Contains(t, res.ErrMsg, "permission denied")

	resPlatformBypass := api.SetSetting(ctx, SetSettingOption{Key: "scanDirectories@darwin", Value: string(tableRows)})
	assert.False(t, resPlatformBypass.Success)
	assert.Contains(t, resPlatformBypass.ErrMsg, "permission denied")

	resSingle := api.SetSetting(ctx, SetSettingOption{Key: "singleDir", Value: rootDir})
	assert.False(t, resSingle.Success)
	assert.Contains(t, resSingle.ErrMsg, "permission denied")

	batchRes := api.SetSettings(ctx, SetSettingsOption{
		Items: []setting.PluginSettingEdit{{Key: "scanDirectories", Value: string(tableRows), PlatformSpecific: true}},
	})
	assert.False(t, batchRes.Success)
	assert.Contains(t, batchRes.ErrMsg, "permission denied")

	// Trusted Settings UI write succeeds and authorizes the directory.
	trustedRes := api.SetSetting(WithTrustedSettingWrite(ctx), SetSettingOption{
		Key:              "scanDirectories",
		Value:            string(tableRows),
		PlatformSpecific: true,
	})
	require.True(t, trustedRes.Success, trustedRes.ErrMsg)

	listRes := api.ListDir(ctx, ListDirOption{Path: rootDir})
	assert.True(t, listRes.Success, listRes.ErrMsg)
}

func TestFSPathConfinementDisabledRowsAndReadOptions(t *testing.T) {
	ctx := context.Background()
	enabledDir := t.TempDir()
	disabledDir := t.TempDir()
	outsideDir := t.TempDir()

	require.NoError(t, os.MkdirAll(filepath.Join(enabledDir, "sub"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(enabledDir, "sub", "data.txt"), []byte("0123456789abcdef"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(disabledDir, "secret.txt"), []byte("disabled"), 0o644))
	outsideFile := filepath.Join(outsideDir, "outside.txt")
	require.NoError(t, os.WriteFile(outsideFile, []byte("outside"), 0o644))

	symlinkFile := filepath.Join(enabledDir, "escape-link.txt")
	hasSymlink := os.Symlink(outsideFile, symlinkFile) == nil

	rowsJSON, err := json.Marshal([]map[string]any{
		{"dirPath": enabledDir, "disabled": false},
		{"dirPath": disabledDir, "disabled": true},
	})
	require.NoError(t, err)

	defs := definition.PluginSettingDefinitions{
		{
			Type:               definition.PluginSettingDefinitionTypeTable,
			IsPlatformSpecific: true,
			Value: &definition.PluginSettingValueTable{
				Key: "scanDirectories",
				Columns: []definition.PluginSettingValueTableColumn{
					{Key: "dirPath", Type: definition.PluginSettingValueTableColumnTypeDirPath},
					{Key: "disabled", Type: definition.PluginSettingValueTableColumnTypeCheckbox},
				},
			},
		},
	}

	_, api := openFSTestPlugin(t, "fs-confinement", defs, PluginCapabilityFilesystemRead, PluginCapabilityOpenFolder)
	require.True(t, api.SetSetting(WithTrustedSettingWrite(ctx), SetSettingOption{
		Key:              "scanDirectories",
		Value:            string(rowsJSON),
		PlatformSpecific: true,
	}).Success)

	// Disabled row and outside dirs are denied (including non-existent probes outside roots).
	assert.Contains(t, api.ListDir(ctx, ListDirOption{Path: disabledDir}).ErrMsg, "permission denied")
	assert.Contains(t, api.ListDir(ctx, ListDirOption{Path: outsideDir}).ErrMsg, "permission denied")
	assert.Contains(t, api.StatPath(ctx, StatPathOption{Path: filepath.Join(outsideDir, "missing.txt")}).ErrMsg, "permission denied")
	assert.Contains(t, api.ReadFile(ctx, ReadFileOption{Path: filepath.Join(enabledDir, "..", filepath.Base(outsideDir), "outside.txt")}).ErrMsg, "permission denied")
	if hasSymlink {
		assert.Contains(t, api.ReadFile(ctx, ReadFileOption{Path: symlinkFile}).ErrMsg, "permission denied")
		assert.Contains(t, api.StatPath(ctx, StatPathOption{Path: symlinkFile}).ErrMsg, "permission denied")
	}

	// Missing path inside authorized root returns Success: true, Exists: false.
	missingStat := api.StatPath(ctx, StatPathOption{Path: filepath.Join(enabledDir, "does-not-exist")})
	require.True(t, missingStat.Success, missingStat.ErrMsg)
	assert.False(t, missingStat.Exists)

	// ListDir returns entries inside enabledDir.
	listRes := api.ListDir(ctx, ListDirOption{Path: enabledDir})
	require.True(t, listRes.Success, listRes.ErrMsg)
	require.NotEmpty(t, listRes.Entries)

	// ReadFile: MaxBytes truncation, TailBytes, Binary, and regular-file guard.
	dataPath := filepath.Join(enabledDir, "sub", "data.txt")
	truncRes := api.ReadFile(ctx, ReadFileOption{Path: dataPath, MaxBytes: 6})
	require.True(t, truncRes.Success, truncRes.ErrMsg)
	assert.Equal(t, "012345", truncRes.Data)
	assert.True(t, truncRes.Truncated)
	assert.Equal(t, int64(16), truncRes.Size)

	tailRes := api.ReadFile(ctx, ReadFileOption{Path: dataPath, TailBytes: 6})
	require.True(t, tailRes.Success, tailRes.ErrMsg)
	assert.Equal(t, "abcdef", tailRes.Data)
	assert.True(t, tailRes.Truncated)

	binRes := api.ReadFile(ctx, ReadFileOption{Path: dataPath, Binary: true})
	require.True(t, binRes.Success, binRes.ErrMsg)
	assert.Equal(t, base64.StdEncoding.EncodeToString([]byte("0123456789abcdef")), binRes.DataBase64)

	assert.Contains(t, api.ReadFile(ctx, ReadFileOption{Path: filepath.Join(enabledDir, "sub")}).ErrMsg, "not a regular file")

	// OpenFolder validation (without spawning real external apps).
	assert.Contains(t, api.OpenFolder(ctx, OpenFolderOption{Path: dataPath}).ErrMsg, "not a directory")
	assert.Contains(t, api.OpenFolder(ctx, OpenFolderOption{Path: enabledDir, App: "rm -rf"}).ErrMsg, "unsupported folder app")
	assert.Contains(t, api.OpenFolder(ctx, OpenFolderOption{Path: outsideDir, App: "vscode"}).ErrMsg, "permission denied")
}

func TestReadFileOffsetPagination(t *testing.T) {
	ctx := context.Background()
	rootDir := t.TempDir()
	content := []byte("0123456789abcdef")
	filePath := filepath.Join(rootDir, "chunked.bin")
	require.NoError(t, os.WriteFile(filePath, content, 0o644))

	rowsJSON, err := json.Marshal([]map[string]any{
		{"dirPath": rootDir, "disabled": false},
	})
	require.NoError(t, err)
	defs := definition.PluginSettingDefinitions{
		{
			Type:               definition.PluginSettingDefinitionTypeTable,
			IsPlatformSpecific: true,
			Value: &definition.PluginSettingValueTable{
				Key: "scanDirectories",
				Columns: []definition.PluginSettingValueTableColumn{
					{Key: "dirPath", Type: definition.PluginSettingValueTableColumnTypeDirPath},
					{Key: "disabled", Type: definition.PluginSettingValueTableColumnTypeCheckbox},
				},
			},
		},
	}

	_, api := openFSTestPlugin(t, "fs-offset", defs, PluginCapabilityFilesystemRead)
	require.True(t, api.SetSetting(WithTrustedSettingWrite(ctx), SetSettingOption{
		Key:              "scanDirectories",
		Value:            string(rowsJSON),
		PlatformSpecific: true,
	}).Success)

	// Negative offset and Offset+TailBytes conflict are rejected.
	neg := api.ReadFile(ctx, ReadFileOption{Path: filePath, Offset: -1})
	assert.False(t, neg.Success)
	assert.Contains(t, neg.ErrMsg, "negative")

	conflict := api.ReadFile(ctx, ReadFileOption{Path: filePath, Offset: 4, TailBytes: 4})
	assert.False(t, conflict.Success)
	assert.Contains(t, conflict.ErrMsg, "TailBytes")

	// Complete read from offset 0 emits Version and EOF.
	full := api.ReadFile(ctx, ReadFileOption{Path: filePath, MaxBytes: 64})
	require.True(t, full.Success, full.ErrMsg)
	assert.Equal(t, string(content), full.Data)
	assert.NotEmpty(t, full.Version)
	assert.True(t, full.EOF)
	assert.False(t, full.Truncated)
	assert.Equal(t, int64(len(content)), full.NextOffset)

	// Paginate across chunks in binary mode; Version must be omitted on offset/truncated reads.
	var collected []byte
	var offset int64
	for {
		chunk := api.ReadFile(ctx, ReadFileOption{Path: filePath, Offset: offset, MaxBytes: 6, Binary: true})
		require.True(t, chunk.Success, chunk.ErrMsg)
		assert.Empty(t, chunk.Version)
		decoded, decErr := base64.StdEncoding.DecodeString(chunk.DataBase64)
		require.NoError(t, decErr)
		collected = append(collected, decoded...)
		offset = chunk.NextOffset
		if chunk.EOF {
			break
		}
		assert.True(t, chunk.Truncated)
	}
	assert.Equal(t, content, collected)
	assert.Equal(t, int64(len(content)), offset)

	// Offset at or past EOF returns empty success chunk with EOF=true.
	atEOF := api.ReadFile(ctx, ReadFileOption{Path: filePath, Offset: int64(len(content)), MaxBytes: 6})
	require.True(t, atEOF.Success, atEOF.ErrMsg)
	assert.Empty(t, atEOF.Data)
	assert.Empty(t, atEOF.Version)
	assert.True(t, atEOF.EOF)
	assert.False(t, atEOF.Truncated)
	assert.Equal(t, int64(len(content)), atEOF.NextOffset)

	pastEOF := api.ReadFile(ctx, ReadFileOption{Path: filePath, Offset: int64(len(content)) + 100, MaxBytes: 6})
	require.True(t, pastEOF.Success, pastEOF.ErrMsg)
	assert.Empty(t, pastEOF.Data)
	assert.True(t, pastEOF.EOF)
	assert.Equal(t, int64(len(content)), pastEOF.NextOffset)

	// TailBytes reports EOF and NextOffset at file size and omits Version.
	tail := api.ReadFile(ctx, ReadFileOption{Path: filePath, TailBytes: 4})
	require.True(t, tail.Success, tail.ErrMsg)
	assert.Equal(t, "cdef", tail.Data)
	assert.Empty(t, tail.Version)
	assert.True(t, tail.EOF)
	assert.Equal(t, int64(len(content)), tail.NextOffset)
}
