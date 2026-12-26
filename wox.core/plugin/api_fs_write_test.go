package plugin

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"wox/common"
	"wox/setting/definition"
	"wox/util/trash"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func strPtr(s string) *string { return &s }

func openFSWriteTestPlugin(t *testing.T, id string, exts []string, defs definition.PluginSettingDefinitions) (*Instance, *APIImpl) {
	t.Helper()
	initSingleFileTestLocation(t)
	store := openNetworkPermissionTestStore(t)

	inst := &Instance{
		Metadata: Metadata{
			Id:      id,
			Name:    common.I18nString(id),
			Runtime: string(PLUGIN_RUNTIME_WASM),
			Permissions: &MetadataPermissions{
				AllowCustomFilesystem: true,
				WriteExtensions:       exts,
				Capabilities:          []PluginCapability{PluginCapabilityFilesystemRead, PluginCapabilityFilesystemWrite},
			},
			SettingDefinitions: defs,
		},
		fsGrantsStore: store,
	}
	api := NewAPI(inst).(*APIImpl)
	inst.API = api
	return inst, api
}

func setupTempWriteVault(t *testing.T) (string, string) {
	t.Helper()
	root := t.TempDir()
	realRoot, err := filepath.EvalSymlinks(root)
	require.NoError(t, err)
	vault := filepath.Join(realRoot, "vault")
	require.NoError(t, os.MkdirAll(vault, 0o755))
	return realRoot, vault
}

func TestWriteFileSecurityGuardsAndSilentBackgroundWrite(t *testing.T) {
	realRoot, vault := setupTempWriteVault(t)
	inst, api := openFSWriteTestPlugin(t, "fs-write-sec", []string{".md", ".canvas"}, nil)

	// Missing write grant -> denied
	res := api.WriteFile(t.Context(), WriteFileOption{Path: filepath.Join(vault, "a.md"), Data: strPtr("hi")})
	assert.False(t, res.Success)
	assert.Equal(t, FilesystemErrorPermissionDenied, res.ErrorCode)

	// Grant write on vault
	_, err := inst.GrantFilesystemWriteGrants(t.Context(), []FilesystemWriteGrant{{Path: vault, Kind: FilesystemGrantDirectory}})
	require.NoError(t, err)

	// Background scheduled context is allowed to write once authorized
	bgRes := api.WriteFile(WithBackgroundSchedule(t.Context()), WriteFileOption{
		Path: filepath.Join(vault, "bg.md"),
		Data: strPtr("background note"),
	})
	require.True(t, bgRes.Success)
	assert.NotEmpty(t, bgRes.Version)

	// Hidden segments (.notebook, .git, .env) are blocked
	for _, hidden := range []string{
		filepath.Join(vault, ".notebook", "plugins", "evil", "main.md"),
		filepath.Join(vault, ".git", "hooks", "pre-commit.md"),
		filepath.Join(vault, ".env"),
		filepath.Join(vault, "sub", ".hidden.md"),
	} {
		hRes := api.WriteFile(t.Context(), WriteFileOption{Path: hidden, Data: strPtr("x"), CreateParents: true})
		assert.False(t, hRes.Success, "expected hidden path %q to be rejected", hidden)
	}

	// Extension & filename hygiene checks
	for _, bad := range []string{
		filepath.Join(vault, "note.txt"),
		filepath.Join(vault, "run.sh"),
		filepath.Join(vault, "note.md."),
		filepath.Join(vault, "note.md "),
		filepath.Join(vault, "bad dir ", "note.md"),
		filepath.Join(vault, "note.md:stream.exe"),
		filepath.Join(vault, "CON.md"),
	} {
		bRes := api.WriteFile(t.Context(), WriteFileOption{Path: bad, Data: strPtr("x")})
		assert.False(t, bRes.Success, "expected bad filename %q to be rejected", bad)
	}

	// Symlink inside root pointing outside or inside is rejected
	outsideFile := filepath.Join(realRoot, "outside.md")
	require.NoError(t, os.WriteFile(outsideFile, []byte("outside"), 0o644))
	require.NoError(t, os.Symlink(outsideFile, filepath.Join(vault, "link_out.md")))
	require.NoError(t, os.Symlink(filepath.Join(vault, "bg.md"), filepath.Join(vault, "link_in.md")))
	for _, sym := range []string{filepath.Join(vault, "link_out.md"), filepath.Join(vault, "link_in.md")} {
		sRes := api.WriteFile(t.Context(), WriteFileOption{Path: sym, Data: strPtr("x")})
		assert.False(t, sRes.Success, "expected symlink %q to be rejected", sym)
		assert.Equal(t, FilesystemErrorInvalidPath, sRes.ErrorCode)
	}

	// Single-file grant deleted and replaced by directory cannot escalate
	singleFile := filepath.Join(realRoot, "single.md")
	require.NoError(t, os.WriteFile(singleFile, []byte("one"), 0o644))
	_, err = inst.GrantFilesystemWriteGrants(t.Context(), []FilesystemWriteGrant{{Path: singleFile, Kind: FilesystemGrantFile}})
	require.NoError(t, err)
	require.NoError(t, os.Remove(singleFile))
	require.NoError(t, os.MkdirAll(singleFile, 0o755))
	escRes := api.WriteFile(t.Context(), WriteFileOption{Path: filepath.Join(singleFile, "child.md"), Data: strPtr("x")})
	assert.False(t, escRes.Success)
	assert.Equal(t, FilesystemErrorPermissionDenied, escRes.ErrorCode)

	// Protected subdirectory ($CONFIG_DIR) nested inside an authorized parent directory is still blocked
	parentWithCfg := filepath.Join(realRoot, "parent_with_cfg")
	require.NoError(t, os.MkdirAll(parentWithCfg, 0o755))
	_, err = inst.GrantFilesystemWriteGrants(t.Context(), []FilesystemWriteGrant{{Path: parentWithCfg, Kind: FilesystemGrantDirectory}})
	require.NoError(t, err)
	t.Setenv("HOME", parentWithCfg)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(parentWithCfg, "cfg"))
	t.Setenv("AppData", filepath.Join(parentWithCfg, "cfg"))
	cfgDir, cfgErr := os.UserConfigDir()
	require.NoError(t, cfgErr)
	require.NoError(t, os.MkdirAll(cfgDir, 0o755))
	protRes := api.WriteFile(t.Context(), WriteFileOption{Path: filepath.Join(cfgDir, "evil.md"), Data: strPtr("x")})
	assert.False(t, protRes.Success)
	assert.Equal(t, FilesystemErrorProtectedPath, protRes.ErrorCode)

	// Granted directory root replaced by a symlink is rejected
	swappedDir := filepath.Join(realRoot, "swapped_dir")
	targetElsewhere := filepath.Join(realRoot, "elsewhere")
	require.NoError(t, os.MkdirAll(swappedDir, 0o755))
	require.NoError(t, os.MkdirAll(targetElsewhere, 0o755))
	_, err = inst.GrantFilesystemWriteGrants(t.Context(), []FilesystemWriteGrant{{Path: swappedDir, Kind: FilesystemGrantDirectory}})
	require.NoError(t, err)
	require.NoError(t, os.Remove(swappedDir))
	require.NoError(t, os.Symlink(targetElsewhere, swappedDir))
	swapRes := api.WriteFile(t.Context(), WriteFileOption{Path: filepath.Join(swappedDir, "a.md"), Data: strPtr("x")})
	assert.False(t, swapRes.Success)
	assert.Equal(t, FilesystemErrorInvalidPath, swapRes.ErrorCode)
}

func TestWriteFileDataProtectionVersionConflictAndPermissions(t *testing.T) {
	_, vault := setupTempWriteVault(t)
	inst, api := openFSWriteTestPlugin(t, "fs-write-data", []string{".md", ".bin"}, nil)
	_, err := inst.GrantFilesystemWriteGrants(t.Context(), []FilesystemWriteGrant{{Path: vault, Kind: FilesystemGrantDirectory}})
	require.NoError(t, err)

	notePath := filepath.Join(vault, "note.md")
	// Missing Data and DataBase64 must fail and never clear an existing file
	require.NoError(t, os.WriteFile(notePath, []byte("precious"), 0o600))
	missingData := api.WriteFile(t.Context(), WriteFileOption{Path: notePath})
	assert.False(t, missingData.Success)
	assert.Equal(t, FilesystemErrorInvalidArgument, missingData.ErrorCode)
	raw, err := os.ReadFile(notePath)
	require.NoError(t, err)
	assert.Equal(t, "precious", string(raw))

	// Both Data and DataBase64 -> invalid_argument
	bothData := api.WriteFile(t.Context(), WriteFileOption{
		Path:       notePath,
		Data:       strPtr("a"),
		DataBase64: strPtr(base64.StdEncoding.EncodeToString([]byte("b"))),
	})
	assert.False(t, bothData.Success)
	assert.Equal(t, FilesystemErrorInvalidArgument, bothData.ErrorCode)

	// ReadFile returns Version; truncated ReadFile omits Version
	readFull := api.ReadFile(t.Context(), ReadFileOption{Path: notePath})
	require.True(t, readFull.Success)
	assert.False(t, readFull.Truncated)
	assert.NotEmpty(t, readFull.Version)

	readTrunc := api.ReadFile(t.Context(), ReadFileOption{Path: notePath, MaxBytes: 4})
	require.True(t, readTrunc.Success)
	assert.True(t, readTrunc.Truncated)
	assert.Empty(t, readTrunc.Version)

	// Overwriting 0600 file preserves 0600 (does not widen to 0644)
	w1 := api.WriteFile(t.Context(), WriteFileOption{
		Path:            notePath,
		Data:            strPtr("v1"),
		ExpectedVersion: readFull.Version,
	})
	require.True(t, w1.Success)
	if runtime.GOOS != "windows" {
		info, statErr := os.Stat(notePath)
		require.NoError(t, statErr)
		assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())
	}

	// Two edits within the same millisecond: ExpectedVersion catches stale writer
	w2 := api.WriteFile(t.Context(), WriteFileOption{
		Path:            notePath,
		Data:            strPtr("v2"),
		ExpectedVersion: w1.Version,
	})
	require.True(t, w2.Success)
	stale := api.WriteFile(t.Context(), WriteFileOption{
		Path:            notePath,
		Data:            strPtr("stale"),
		ExpectedVersion: w1.Version,
	})
	assert.False(t, stale.Success)
	assert.True(t, stale.Conflict)
	assert.Equal(t, FilesystemErrorConflict, stale.ErrorCode)
	assert.Equal(t, w2.Version, stale.Version)

	// Explicit empty string writes empty file
	emptyRes := api.WriteFile(t.Context(), WriteFileOption{Path: notePath, Data: strPtr("")})
	require.True(t, emptyRes.Success)
	assert.Equal(t, int64(0), emptyRes.Size)

	// Overwriting executable 0755 file strips execute bits
	if runtime.GOOS != "windows" {
		execNote := filepath.Join(vault, "exec.md")
		require.NoError(t, os.WriteFile(execNote, []byte("old"), 0o755))
		execRes := api.WriteFile(t.Context(), WriteFileOption{Path: execNote, Data: strPtr("new")})
		require.True(t, execRes.Success)
		info, statErr := os.Stat(execNote)
		require.NoError(t, statErr)
		assert.Equal(t, os.FileMode(0), info.Mode().Perm()&0o111)
	}

	// Concurrent CreateOnly: exactly one succeeds
	racePath := filepath.Join(vault, "create_once.md")
	var wg sync.WaitGroup
	var wins atomic.Int32
	var conflicts atomic.Int32
	for g := 0; g < 8; g++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			r := api.WriteFile(context.Background(), WriteFileOption{
				Path:       racePath,
				Data:       strPtr(fmt.Sprintf("writer-%d", idx)),
				CreateOnly: true,
			})
			if r.Success {
				wins.Add(1)
			} else if r.ErrorCode == FilesystemErrorAlreadyExists {
				conflicts.Add(1)
			}
		}(g)
	}
	wg.Wait()
	assert.Equal(t, int32(1), wins.Load())
	assert.Equal(t, int32(7), conflicts.Load())
}

func TestCreateDirMovePathAndDeletePath(t *testing.T) {
	realRoot, vault := setupTempWriteVault(t)
	vault2 := filepath.Join(realRoot, "vault2")
	require.NoError(t, os.MkdirAll(vault2, 0o755))

	inst, api := openFSWriteTestPlugin(t, "fs-write-ops", []string{".md"}, nil)
	_, err := inst.GrantFilesystemWriteGrants(t.Context(), []FilesystemWriteGrant{
		{Path: vault, Kind: FilesystemGrantDirectory},
		{Path: vault2, Kind: FilesystemGrantDirectory},
	})
	require.NoError(t, err)

	// CreateDir single, recursive, idempotent
	sub := filepath.Join(vault, "a", "b")
	c1 := api.CreateDir(t.Context(), CreateDirOption{Path: sub, Recursive: true})
	require.True(t, c1.Success)
	assert.True(t, c1.Created)
	c2 := api.CreateDir(t.Context(), CreateDirOption{Path: sub})
	require.True(t, c2.Success)
	assert.False(t, c2.Created)

	// MovePath: create, rename, move to subdir with CreateParents, Overwrite: false conflict, Overwrite: true
	src := filepath.Join(vault, "Note.md")
	require.True(t, api.WriteFile(t.Context(), WriteFileOption{Path: src, Data: strPtr("hello")}).Success)

	// Case-only rename
	lower := filepath.Join(vault, "note.md")
	mCase := api.MovePath(t.Context(), MovePathOption{SourcePath: src, DestPath: lower})
	require.True(t, mCase.Success)

	// Cross-subdir move with CreateParents
	moved := filepath.Join(vault, "nested", "dir", "moved.md")
	mSub := api.MovePath(t.Context(), MovePathOption{SourcePath: lower, DestPath: moved, CreateParents: true})
	require.True(t, mSub.Success)

	// Overwrite: false fails if dest exists
	existing := filepath.Join(vault, "existing.md")
	require.True(t, api.WriteFile(t.Context(), WriteFileOption{Path: existing, Data: strPtr("keep")}).Success)
	mNoOver := api.MovePath(t.Context(), MovePathOption{SourcePath: moved, DestPath: existing, Overwrite: false})
	assert.False(t, mNoOver.Success)
	assert.Equal(t, FilesystemErrorAlreadyExists, mNoOver.ErrorCode)

	// Overwrite: true succeeds
	mOver := api.MovePath(t.Context(), MovePathOption{SourcePath: moved, DestPath: existing, Overwrite: true})
	require.True(t, mOver.Success)
	content, err := os.ReadFile(existing)
	require.NoError(t, err)
	assert.Equal(t, "hello", string(content))

	// Cross-root move and directory move return unsupported
	mCross := api.MovePath(t.Context(), MovePathOption{SourcePath: existing, DestPath: filepath.Join(vault2, "x.md")})
	assert.False(t, mCross.Success)
	assert.Equal(t, FilesystemErrorUnsupported, mCross.ErrorCode)

	mDir := api.MovePath(t.Context(), MovePathOption{SourcePath: sub, DestPath: filepath.Join(vault, "a", "b2")})
	assert.False(t, mDir.Success)
	assert.Equal(t, FilesystemErrorUnsupported, mDir.ErrorCode)

	// DeletePath: cannot delete root itself
	delRoot := api.DeletePath(t.Context(), DeletePathOption{Path: vault})
	assert.False(t, delRoot.Success)
	assert.Equal(t, FilesystemErrorPermissionDenied, delRoot.ErrorCode)

	// DeletePath: Trash succeeds -> Trashed: true
	origTrash := moveToTrashFunc
	defer func() { moveToTrashFunc = origTrash }()

	moveToTrashFunc = func(p string) error { return os.RemoveAll(p) }
	nonEmptyDir := filepath.Join(vault, "trash_dir")
	require.NoError(t, os.MkdirAll(nonEmptyDir, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(nonEmptyDir, "photo.png"), []byte("png"), 0o644))
	delTrashed := api.DeletePath(t.Context(), DeletePathOption{Path: nonEmptyDir})
	require.True(t, delTrashed.Success)
	assert.True(t, delTrashed.Trashed)
	_, statErr := os.Stat(nonEmptyDir)
	assert.True(t, os.IsNotExist(statErr))

	// DeletePath: ErrTrashUnsupported falls back to permanent deletion -> Trashed: false
	moveToTrashFunc = func(string) error { return fmt.Errorf("%w: no trash", trash.ErrTrashUnsupported) }
	fallbackDir := filepath.Join(vault, "perm_dir")
	require.NoError(t, os.MkdirAll(fallbackDir, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(fallbackDir, "data.bin"), []byte("bin"), 0o644))
	delFallback := api.DeletePath(t.Context(), DeletePathOption{Path: fallbackDir})
	require.True(t, delFallback.Success)
	assert.False(t, delFallback.Trashed)
	_, statErr = os.Stat(fallbackDir)
	assert.True(t, os.IsNotExist(statErr))

	// DeletePath: generic trash error does NOT fall back to permanent deletion
	moveToTrashFunc = func(string) error { return errors.New("finder busy") }
	keepFile := filepath.Join(vault, "keep.md")
	require.NoError(t, os.WriteFile(keepFile, []byte("keep"), 0o644))
	delFail := api.DeletePath(t.Context(), DeletePathOption{Path: keepFile})
	assert.False(t, delFail.Success)
	assert.False(t, delFail.Trashed)
	_, statErr = os.Stat(keepFile)
	assert.NoError(t, statErr)

	// Concurrent Write/Move/Delete on the same file without race or panic
	concFile := filepath.Join(vault, "conc.md")
	concMoved := filepath.Join(vault, "conc_moved.md")
	moveToTrashFunc = func(p string) error { return os.RemoveAll(p) }
	var wg sync.WaitGroup
	for i := 0; i < 6; i++ {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			_ = api.WriteFile(context.Background(), WriteFileOption{Path: concFile, Data: strPtr(fmt.Sprintf("%d", n))})
			_ = api.MovePath(context.Background(), MovePathOption{SourcePath: concFile, DestPath: concMoved, Overwrite: true})
			_ = api.DeletePath(context.Background(), DeletePathOption{Path: concMoved})
			time.Sleep(time.Millisecond)
		}(i)
	}
	wg.Wait()
}
