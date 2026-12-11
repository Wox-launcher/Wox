package plugin

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNormalizeFilesystemGrantPath(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("AppData", filepath.Join(home, "AppData", "Roaming"))
	userCfgDir, err := os.UserConfigDir()
	require.NoError(t, err)
	require.NoError(t, os.MkdirAll(filepath.Join(userCfgDir, "obsidian"), 0o755))

	// $CONFIG_DIR expansion
	cfgPath, exists, err := NormalizeFilesystemGrantPath("$CONFIG_DIR/obsidian/obsidian.json")
	require.NoError(t, err)
	assert.False(t, exists)
	assert.Equal(t, filepath.Join(userCfgDir, "obsidian", "obsidian.json"), cfgPath)

	// ~ expansion
	tildePath, exists, err := NormalizeFilesystemGrantPath("~/Notes")
	require.NoError(t, err)
	assert.False(t, exists)
	assert.Equal(t, filepath.Join(home, "Notes"), tildePath)

	// Reject broad roots: filesystem root, home dir, config dir, and relative paths.
	realUserCfg, err := os.UserConfigDir()
	require.NoError(t, err)
	for _, bad := range []string{"", "relative/path", "/", home, "~", "$CONFIG_DIR", realUserCfg} {
		_, _, badErr := NormalizeFilesystemGrantPath(bad)
		assert.Errorf(t, badErr, "expected %q to be rejected", bad)
	}
}

func TestRequestListRevokeFilesystemPermissions(t *testing.T) {
	initSingleFileTestLocation(t)
	store := openNetworkPermissionTestStore(t)

	root := t.TempDir()
	realRoot, err := filepath.EvalSymlinks(root)
	require.NoError(t, err)

	cfgDir := filepath.Join(realRoot, "obsidian")
	require.NoError(t, os.MkdirAll(cfgDir, 0o755))
	cfgFile := filepath.Join(cfgDir, "obsidian.json")
	siblingFile := filepath.Join(cfgDir, "other.json")
	require.NoError(t, os.WriteFile(cfgFile, []byte(`{"vaults":{}}`), 0o644))
	require.NoError(t, os.WriteFile(siblingFile, []byte(`secret`), 0o644))

	vaultDir := filepath.Join(realRoot, "vault")
	require.NoError(t, os.MkdirAll(vaultDir, 0o755))
	noteFile := filepath.Join(vaultDir, "hello.md")
	require.NoError(t, os.WriteFile(noteFile, []byte("# Hello"), 0o644))

	outsideFile := filepath.Join(realRoot, "outside.txt")
	require.NoError(t, os.WriteFile(outsideFile, []byte("outside"), 0o644))

	// Missing AllowCustomFilesystem -> denied
	noCustomInst := &Instance{
		Metadata: Metadata{
			Id:      "fs-no-custom",
			Runtime: string(PLUGIN_RUNTIME_WASM),
			Permissions: &MetadataPermissions{
				Capabilities: []PluginCapability{PluginCapabilityFilesystemRead},
			},
		},
		fsGrantsStore: store,
	}
	noCustomAPI := NewAPI(noCustomInst).(*APIImpl)
	noCustomRes := noCustomAPI.RequestFilesystemPermission(WithPermissionInteraction(t.Context(), true), FilesystemPermissionRequestOption{
		Paths: []string{cfgFile},
	})
	assert.False(t, noCustomRes.Success)
	assert.Contains(t, noCustomRes.ErrMsg, "AllowCustomFilesystem")

	inst := &Instance{
		Metadata: Metadata{
			Id:      "fs-perm-test",
			Name:    "FS Perm Test",
			Runtime: string(PLUGIN_RUNTIME_WASM),
			Permissions: &MetadataPermissions{
				AllowCustomFilesystem: true,
				Capabilities:          []PluginCapability{PluginCapabilityFilesystemRead, PluginCapabilityOpenFolder},
			},
		},
		fsGrantsStore: store,
	}
	api := NewAPI(inst).(*APIImpl)
	inst.API = api

	// Non-interactive call -> denied
	nonInteractive := api.RequestFilesystemPermission(t.Context(), FilesystemPermissionRequestOption{
		Paths: []string{cfgFile},
	})
	assert.False(t, nonInteractive.Success)
	assert.Contains(t, nonInteractive.ErrMsg, "user interaction")

	// Interactive request with mix of existing and nonexistent paths -> only existing sent to presenter
	missingPath := filepath.Join(realRoot, "missing-vault")
	var seenReq FilesystemPermissionReviewRequest
	presenterCalls := 0
	SetFilesystemPermissionReviewPresenter(func(_ context.Context, req FilesystemPermissionReviewRequest) ([]bool, error) {
		presenterCalls++
		seenReq = req
		choices := make([]bool, len(req.Paths))
		for i := range choices {
			choices[i] = true
		}
		return choices, nil
	})
	defer SetFilesystemPermissionReviewPresenter(nil)

	res := api.RequestFilesystemPermission(WithPermissionInteraction(t.Context(), true), FilesystemPermissionRequestOption{
		Paths:  []string{cfgFile, missingPath, vaultDir},
		Reason: "Read Obsidian config and vault",
	})
	require.True(t, res.Success)
	assert.Equal(t, 1, presenterCalls)
	assert.Equal(t, []string{cfgFile, vaultDir}, seenReq.Paths)
	assert.Equal(t, []string{cfgFile, vaultDir}, res.GrantedPaths)
	assert.Equal(t, []string{missingPath}, res.DeniedPaths)

	// Single file grant allows reading that file only, not sibling files or ListDir on parent.
	readCfg := api.ReadFile(t.Context(), ReadFileOption{Path: cfgFile})
	require.True(t, readCfg.Success)
	assert.Equal(t, `{"vaults":{}}`, readCfg.Data)

	readSibling := api.ReadFile(t.Context(), ReadFileOption{Path: siblingFile})
	assert.False(t, readSibling.Success)

	listCfgDir := api.ListDir(t.Context(), ListDirOption{Path: cfgDir})
	assert.False(t, listCfgDir.Success)

	// Directory grant allows ListDir, ReadFile, StatPath inside it, and denies outside.
	listVault := api.ListDir(t.Context(), ListDirOption{Path: vaultDir})
	require.True(t, listVault.Success)
	require.Len(t, listVault.Entries, 1)
	assert.Equal(t, "hello.md", listVault.Entries[0].Name)

	readNote := api.ReadFile(t.Context(), ReadFileOption{Path: noteFile})
	require.True(t, readNote.Success)
	assert.Equal(t, "# Hello", readNote.Data)

	readOutside := api.ReadFile(t.Context(), ReadFileOption{Path: outsideFile})
	assert.False(t, readOutside.Success)

	// Persistence reload from store
	reloaded := &Instance{
		Metadata:      inst.Metadata,
		fsGrantsStore: store,
	}
	assert.Equal(t, []string{cfgFile, vaultDir}, reloaded.GrantedFilesystemPaths())

	// ListFilesystemPermissions & RevokeFilesystemPermission
	listed := api.ListFilesystemPermissions(t.Context(), ListFilesystemPermissionsOption{})
	require.True(t, listed.Success)
	assert.Equal(t, []string{cfgFile, vaultDir}, listed.GrantedPaths)

	revoked := api.RevokeFilesystemPermission(t.Context(), RevokeFilesystemPermissionOption{Paths: []string{vaultDir}})
	require.True(t, revoked.Success)
	assert.Equal(t, []string{cfgFile}, revoked.GrantedPaths)

	// Access is immediately blocked after revocation
	assert.False(t, api.ReadFile(t.Context(), ReadFileOption{Path: noteFile}).Success)
	assert.False(t, api.ListDir(t.Context(), ListDirOption{Path: vaultDir}).Success)
}
