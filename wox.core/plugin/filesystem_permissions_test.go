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
	require.NoError(t, os.MkdirAll(filepath.Join(userCfgDir, "notebook"), 0o755))

	// $CONFIG_DIR expansion
	cfgPath, exists, err := NormalizeFilesystemGrantPath("$CONFIG_DIR/notebook/notebook.json")
	require.NoError(t, err)
	assert.False(t, exists)
	assert.Equal(t, filepath.Join(userCfgDir, "notebook", "notebook.json"), cfgPath)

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

	cfgDir := filepath.Join(realRoot, "notebook")
	require.NoError(t, os.MkdirAll(cfgDir, 0o755))
	cfgFile := filepath.Join(cfgDir, "notebook.json")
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
		Reason: "Read Notebook config and vault",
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

func TestNormalizeFilesystemWriteGrantPathAndSeparation(t *testing.T) {
	initSingleFileTestLocation(t)
	store := openNetworkPermissionTestStore(t)

	home := t.TempDir()
	realHome, err := filepath.EvalSymlinks(home)
	require.NoError(t, err)
	t.Setenv("HOME", realHome)
	t.Setenv("USERPROFILE", realHome)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(realHome, ".config"))
	t.Setenv("AppData", filepath.Join(realHome, "AppData", "Roaming"))

	// Broad roots, $CONFIG_DIR descendants, hidden ancestors, and Wox data dir must be rejected for write grants.
	desktop := filepath.Join(realHome, "Desktop")
	require.NoError(t, os.MkdirAll(desktop, 0o755))
	cfgSub := filepath.Join(realHome, ".config", "notebook")
	require.NoError(t, os.MkdirAll(cfgSub, 0o755))
	hiddenParent := filepath.Join(realHome, ".hidden_vault", "sub")
	require.NoError(t, os.MkdirAll(hiddenParent, 0o755))
	woxDir := filepath.Join(realHome, "WoxData")
	require.NoError(t, os.MkdirAll(woxDir, 0o755))

	for _, bad := range []string{"/", realHome, desktop, cfgSub, hiddenParent} {
		_, _, _, normErr := NormalizeFilesystemWriteGrantPath(bad)
		assert.Errorf(t, normErr, "expected %q to be rejected as write root", bad)
	}

	// Normal subfolder under Documents and macOS Mobile Documents style paths are allowed.
	vaultDir := filepath.Join(realHome, "Documents", "MyVault")
	require.NoError(t, os.MkdirAll(vaultDir, 0o755))
	canonicalVault, kind, exists, err := NormalizeFilesystemWriteGrantPath(vaultDir)
	require.NoError(t, err)
	assert.True(t, exists)
	assert.Equal(t, FilesystemGrantDirectory, kind)
	assert.Equal(t, vaultDir, canonicalVault)

	icloudVault := filepath.Join(realHome, "Library", "Mobile Documents", "iCloud~md~notebook", "Documents", "qlf")
	require.NoError(t, os.MkdirAll(icloudVault, 0o755))
	_, kind, exists, err = NormalizeFilesystemWriteGrantPath(icloudVault)
	require.NoError(t, err)
	assert.True(t, exists)
	assert.Equal(t, FilesystemGrantDirectory, kind)

	// Read-only grant does not satisfy write request; write request prompts and stores structured ledger.
	inst := &Instance{
		Metadata: Metadata{
			Id:      "fs-write-perm-test",
			Name:    "FS Write Perm Test",
			Runtime: string(PLUGIN_RUNTIME_WASM),
			Permissions: &MetadataPermissions{
				AllowCustomFilesystem: true,
				WriteExtensions:       []string{".md"},
				Capabilities:          []PluginCapability{PluginCapabilityFilesystemRead, PluginCapabilityFilesystemWrite},
			},
		},
		fsGrantsStore: store,
	}
	api := NewAPI(inst).(*APIImpl)
	inst.API = api

	var seenReqs []FilesystemPermissionReviewRequest
	SetFilesystemPermissionReviewPresenter(func(_ context.Context, req FilesystemPermissionReviewRequest) ([]bool, error) {
		seenReqs = append(seenReqs, req)
		choices := make([]bool, len(req.Paths))
		for i := range choices {
			choices[i] = true
		}
		return choices, nil
	})
	defer SetFilesystemPermissionReviewPresenter(nil)

	readRes := api.RequestFilesystemPermission(WithPermissionInteraction(t.Context(), true), FilesystemPermissionRequestOption{
		Paths: []string{vaultDir},
	})
	require.True(t, readRes.Success)
	assert.Equal(t, FilesystemAccessRead, readRes.Access)
	assert.Empty(t, readRes.GrantedWritePaths)

	// Upgrading the same vaultDir to read_write still prompts the user.
	writeRes := api.RequestFilesystemPermission(WithPermissionInteraction(t.Context(), true), FilesystemPermissionRequestOption{
		Paths:  []string{vaultDir},
		Access: FilesystemAccessReadWrite,
	})
	require.True(t, writeRes.Success)
	assert.Equal(t, FilesystemAccessReadWrite, writeRes.Access)
	assert.Equal(t, []string{vaultDir}, writeRes.GrantedWritePaths)
	require.Len(t, seenReqs, 2)
	assert.Equal(t, FilesystemAccessReadWrite, seenReqs[1].Access)
	assert.Equal(t, []string{".md"}, seenReqs[1].WriteExtensions)

	// Revoking read_write removes write grant while preserving the original read grant.
	revWrite := api.RevokeFilesystemPermission(t.Context(), RevokeFilesystemPermissionOption{
		Paths:  []string{vaultDir},
		Access: FilesystemAccessReadWrite,
	})
	require.True(t, revWrite.Success)
	assert.Empty(t, revWrite.GrantedWritePaths)
	assert.Equal(t, []string{vaultDir}, revWrite.GrantedPaths)

	// Unknown access mode returns invalid_argument.
	badRevoke := api.RevokeFilesystemPermission(t.Context(), RevokeFilesystemPermissionOption{
		Paths:  []string{vaultDir},
		Access: FilesystemAccessMode("admin"),
	})
	assert.False(t, badRevoke.Success)
	assert.Equal(t, FilesystemErrorInvalidArgument, badRevoke.ErrorCode)

	// Parent-child overlapping write grants: revoking parent preserves child write access while blocking parent siblings.
	childDir := filepath.Join(vaultDir, "sub")
	require.NoError(t, os.MkdirAll(childDir, 0o755))
	_, err = inst.GrantFilesystemWriteGrants(t.Context(), []FilesystemWriteGrant{
		{Path: vaultDir, Kind: FilesystemGrantDirectory},
		{Path: childDir, Kind: FilesystemGrantDirectory},
	})
	require.NoError(t, err)
	revParent := api.RevokeFilesystemPermission(t.Context(), RevokeFilesystemPermissionOption{
		Paths:  []string{vaultDir},
		Access: FilesystemAccessReadWrite,
	})
	require.True(t, revParent.Success)
	assert.Equal(t, []string{childDir}, revParent.GrantedWritePaths)
	assert.False(t, api.WriteFile(t.Context(), WriteFileOption{Path: filepath.Join(vaultDir, "root.md"), Data: strPtr("no")}).Success)
	assert.True(t, api.WriteFile(t.Context(), WriteFileOption{Path: filepath.Join(childDir, "ok.md"), Data: strPtr("yes")}).Success)
}
