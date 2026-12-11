package plugin

import (
	"context"
	"encoding/base64"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDataFilesCRUDAndTraversalRejection(t *testing.T) {
	initSingleFileTestLocation(t)
	ctx := context.Background()
	inst := sandboxedInstance("data-files-test", nil)
	api := NewAPI(inst)

	// Text write and read
	wRes := api.WriteDataFile(ctx, WriteDataFileOption{Path: "notes/hello.txt", Data: "hello world"})
	require.True(t, wRes.Success, wRes.ErrMsg)
	assert.Equal(t, int64(len("hello world")), wRes.Size)

	rRes := api.ReadDataFile(ctx, ReadDataFileOption{Path: "notes/hello.txt"})
	require.True(t, rRes.Success, rRes.ErrMsg)
	assert.True(t, rRes.Found)
	assert.Equal(t, "hello world", rRes.Data)

	// Binary write and read
	binPayload := []byte{0x00, 0x01, 0x02, 0xff, 0xfe}
	wbRes := api.WriteDataFile(ctx, WriteDataFileOption{
		Path:       "attachments/img.bin",
		DataBase64: base64.StdEncoding.EncodeToString(binPayload),
	})
	require.True(t, wbRes.Success, wbRes.ErrMsg)
	rbRes := api.ReadDataFile(ctx, ReadDataFileOption{Path: "attachments/img.bin", Binary: true})
	require.True(t, rbRes.Success, rbRes.ErrMsg)
	assert.True(t, rbRes.Found)
	decoded, err := base64.StdEncoding.DecodeString(rbRes.DataBase64)
	require.NoError(t, err)
	assert.Equal(t, binPayload, decoded)

	// ListDataFiles with and without prefix
	listAll := api.ListDataFiles(ctx, ListDataFilesOption{})
	require.True(t, listAll.Success, listAll.ErrMsg)
	assert.NotEmpty(t, listAll.RootPath)
	assert.Len(t, listAll.Files, 2)

	listAttachments := api.ListDataFiles(ctx, ListDataFilesOption{Prefix: "attachments"})
	require.True(t, listAttachments.Success, listAttachments.ErrMsg)
	require.Len(t, listAttachments.Files, 1)
	assert.Equal(t, "attachments/img.bin", listAttachments.Files[0].Path)

	// DeleteDataFile
	dRes := api.DeleteDataFile(ctx, DeleteDataFileOption{Path: "notes/hello.txt"})
	require.True(t, dRes.Success, dRes.ErrMsg)
	missing := api.ReadDataFile(ctx, ReadDataFileOption{Path: "notes/hello.txt"})
	require.True(t, missing.Success)
	assert.False(t, missing.Found)

	// Traversal, absolute, and drive-letter rejections
	for _, badPath := range []string{"../escape.txt", "a/../../escape.txt", "/etc/passwd", `C:\foo\bar.txt`, ""} {
		assert.False(t, api.WriteDataFile(ctx, WriteDataFileOption{Path: badPath, Data: "x"}).Success, badPath)
		assert.False(t, api.ReadDataFile(ctx, ReadDataFileOption{Path: badPath}).Success, badPath)
		assert.False(t, api.DeleteDataFile(ctx, DeleteDataFileOption{Path: badPath}).Success, badPath)
	}
}

func TestTransientReadPathsAndCopyFileToData(t *testing.T) {
	initSingleFileTestLocation(t)
	tmpDir := t.TempDir()
	allowedFile := filepath.Join(tmpDir, "allowed.png")
	siblingFile := filepath.Join(tmpDir, "sibling.txt")
	require.NoError(t, os.WriteFile(allowedFile, []byte("png-bytes"), 0o600))
	require.NoError(t, os.WriteFile(siblingFile, []byte("secret"), 0o600))

	// Sandboxed plugin WITHOUT filesystem_read
	inst := sandboxedInstance("transient-read-test", nil)
	api := NewAPI(inst)

	baseCtx := context.Background()
	assert.False(t, api.StatPath(baseCtx, StatPathOption{Path: allowedFile}).Success)
	assert.False(t, api.ReadFile(baseCtx, ReadFileOption{Path: allowedFile}).Success)
	assert.False(t, api.CopyFileToData(baseCtx, CopyFileToDataOption{SourcePath: allowedFile, DestPath: "attachments/a.png"}).Success)

	// With transient read path granted for allowedFile only
	transientCtx := WithTransientReadPaths(baseCtx, []string{allowedFile})

	statRes := api.StatPath(transientCtx, StatPathOption{Path: allowedFile})
	require.True(t, statRes.Success, statRes.ErrMsg)
	assert.True(t, statRes.Exists)
	assert.False(t, statRes.IsDir)

	readRes := api.ReadFile(transientCtx, ReadFileOption{Path: allowedFile})
	require.True(t, readRes.Success, readRes.ErrMsg)
	assert.Equal(t, "png-bytes", readRes.Data)

	copyRes := api.CopyFileToData(transientCtx, CopyFileToDataOption{SourcePath: allowedFile, DestPath: "attachments/a.png"})
	require.True(t, copyRes.Success, copyRes.ErrMsg)
	assert.Equal(t, int64(len("png-bytes")), copyRes.Size)

	stored := api.ReadDataFile(baseCtx, ReadDataFileOption{Path: "attachments/a.png"})
	require.True(t, stored.Success, stored.ErrMsg)
	assert.Equal(t, "png-bytes", stored.Data)

	// Sibling file in the same directory must still be denied
	assert.False(t, api.StatPath(transientCtx, StatPathOption{Path: siblingFile}).Success)
	assert.False(t, api.ReadFile(transientCtx, ReadFileOption{Path: siblingFile}).Success)
	assert.False(t, api.CopyFileToData(transientCtx, CopyFileToDataOption{SourcePath: siblingFile, DestPath: "attachments/b.txt"}).Success)
}

func TestDBScopeCacheVsDataIsolation(t *testing.T) {
	initSingleFileTestLocation(t)
	ctx := context.Background()
	inst := sandboxedInstance("db-scope-test", nil)
	api := NewAPI(inst)
	t.Cleanup(func() { ClosePluginDBs("db-scope-test") })

	// Create table with same DB name "notes" in both scopes
	require.True(t, api.DBExec(ctx, DBExecOption{
		Database: "notes",
		Scope:    DBScopeCache,
		SQL:      "CREATE TABLE items (val TEXT); INSERT INTO items VALUES ('from-cache');",
	}).Success)
	require.True(t, api.DBExec(ctx, DBExecOption{
		Database: "notes",
		Scope:    DBScopeData,
		SQL:      "CREATE TABLE items (val TEXT); INSERT INTO items VALUES ('from-data');",
	}).Success)

	cacheQ := api.DBQuery(ctx, DBQueryOption{Database: "notes", Scope: DBScopeCache, SQL: "SELECT val FROM items"})
	require.True(t, cacheQ.Success, cacheQ.ErrMsg)
	require.Len(t, cacheQ.Rows, 1)
	assert.Equal(t, "from-cache", cacheQ.Rows[0][0])

	dataQ := api.DBQuery(ctx, DBQueryOption{Database: "notes", Scope: DBScopeData, SQL: "SELECT val FROM items"})
	require.True(t, dataQ.Success, dataQ.ErrMsg)
	require.Len(t, dataQ.Rows, 1)
	assert.Equal(t, "from-data", dataQ.Rows[0][0])

	// Rename and delete in data scope leaves cache scope intact
	require.True(t, api.DBRename(ctx, DBRenameOption{From: "notes", To: "notes_v2", Scope: DBScopeData}).Success)
	renamedQ := api.DBQuery(ctx, DBQueryOption{Database: "notes_v2", Scope: DBScopeData, SQL: "SELECT val FROM items"})
	require.True(t, renamedQ.Success, renamedQ.ErrMsg)
	assert.Equal(t, "from-data", renamedQ.Rows[0][0])

	cacheStillThere := api.DBQuery(ctx, DBQueryOption{Database: "notes", SQL: "SELECT val FROM items"})
	require.True(t, cacheStillThere.Success)
	assert.Equal(t, "from-cache", cacheStillThere.Rows[0][0])

	require.True(t, api.DBDelete(ctx, DBDeleteOption{Database: "notes_v2", Scope: DBScopeData}).Success)
}

type stubSaveFileDriver struct {
	selectedPath string
}

func (d *stubSaveFileDriver) Show(WindowShowOption) error                      { return nil }
func (d *stubSaveFileDriver) Hide() error                                      { return nil }
func (d *stubSaveFileDriver) Close() error                                     { return nil }
func (d *stubSaveFileDriver) SetOptions(WindowSetOptionsOption) error          { return nil }
func (d *stubSaveFileDriver) GetBounds() (*WindowBounds, *WindowBounds, error) { return nil, nil, nil }
func (d *stubSaveFileDriver) SaveFile(WindowSaveFileOption) (string, error) {
	return d.selectedPath, nil
}
func (d *stubSaveFileDriver) SetContent(WindowContent) error                  { return nil }
func (d *stubSaveFileDriver) UpdateContent(WindowContentUpdateOption) error   { return nil }
func (d *stubSaveFileDriver) ContentCommand(WindowContentCommandOption) error { return nil }
func (d *stubSaveFileDriver) AcceptEvent(WindowEvent) bool                    { return true }

func TestPluginWindowSaveFileDirectWrite(t *testing.T) {
	ctx := context.Background()
	tmpDir := t.TempDir()
	inst := sandboxedInstance("win-save-test", nil, PluginCapabilityWindow)

	driver := &stubSaveFileDriver{selectedPath: filepath.Join(tmpDir, "export")}
	win := &PluginWindow{ID: "w1", owner: NewAPI(inst).(*APIImpl), driver: driver}

	// Content with missing extension appends .md
	res := win.SaveFile(ctx, WindowSaveFileOption{
		Title:           "Export",
		DefaultFileName: "note.md",
		Extension:       "md",
		Content:         "# Hello\n",
	})
	require.True(t, res.Success, res.ErrMsg)
	assert.False(t, res.Cancelled)
	assert.Equal(t, filepath.Join(tmpDir, "export.md"), res.Path)
	raw, err := os.ReadFile(res.Path)
	require.NoError(t, err)
	assert.Equal(t, "# Hello\n", string(raw))

	// ContentBase64 writes binary bytes directly
	driver.selectedPath = filepath.Join(tmpDir, "image.png")
	bin := []byte{0x89, 0x50, 0x4e, 0x47}
	resBin := win.SaveFile(ctx, WindowSaveFileOption{
		Extension:     "png",
		ContentBase64: base64.StdEncoding.EncodeToString(bin),
	})
	require.True(t, resBin.Success, resBin.ErrMsg)
	rawBin, err := os.ReadFile(driver.selectedPath)
	require.NoError(t, err)
	assert.Equal(t, bin, rawBin)

	// Cancelled dismissal does not write
	driver.selectedPath = ""
	resCancel := win.SaveFile(ctx, WindowSaveFileOption{Content: "ignored"})
	require.True(t, resCancel.Success)
	assert.True(t, resCancel.Cancelled)

	// Empty content does not create file
	emptyTarget := filepath.Join(tmpDir, "empty.txt")
	driver.selectedPath = emptyTarget
	resEmpty := win.SaveFile(ctx, WindowSaveFileOption{})
	require.True(t, resEmpty.Success)
	assert.False(t, resEmpty.Cancelled)
	_, statErr := os.Stat(emptyTarget)
	assert.True(t, os.IsNotExist(statErr))
}

func TestDataFileCreationConfinedToPluginRoot(t *testing.T) {
	initSingleFileTestLocation(t)
	api := NewAPI(sandboxedInstance("rooted-data", nil))
	source := api.WriteDataFile(t.Context(), WriteDataFileOption{Path: "source", Data: "test"})
	require.True(t, source.Success, source.ErrMsg)
	outside := t.TempDir()
	link := filepath.Join(filepath.Dir(source.Path), "linked")
	if err := os.Symlink(outside, link); err != nil {
		t.Skipf("directory symlink unavailable: %v", err)
	}
	ctx := WithTransientReadPaths(t.Context(), []string{source.Path})
	require.False(t, api.WriteDataFile(ctx, WriteDataFileOption{Path: "linked/sub/new", Data: "test"}).Success)
	require.False(t, api.CopyFileToData(ctx, CopyFileToDataOption{SourcePath: source.Path, DestPath: "linked/sub/copy"}).Success)
	entries, err := os.ReadDir(outside)
	require.NoError(t, err)
	require.Empty(t, entries)
	root := filepath.Dir(source.Path)
	parent := filepath.Join(root, "allowed")
	require.NoError(t, os.Mkdir(parent, 0700))
	require.NoError(t, os.Symlink(parent, filepath.Join(root, "internal")))
	inside := api.WriteDataFile(ctx, WriteDataFileOption{Path: "internal/new", Data: "ok"})
	require.True(t, inside.Success, inside.ErrMsg)
}
