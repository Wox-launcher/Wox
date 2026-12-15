package plugin

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
	"wox/cloudsync"
	"wox/util"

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

func TestDataFileSyncDegradationAndEnsureDataFile(t *testing.T) {
	initSingleFileTestLocation(t)
	ctx := t.Context()
	api := NewAPI(sandboxedInstance("sync-data-test", nil))

	// When Cloud Sync is not configured, Sync: true degrades cleanly to local_only.
	wRes := api.WriteDataFile(ctx, WriteDataFileOption{
		Path: "attachments/doc.txt",
		Data: "synced-content",
		Sync: true,
	})
	require.True(t, wRes.Success, wRes.ErrMsg)
	require.Equal(t, DataFileSyncStatusLocalOnly, wRes.SyncStatus)

	// EnsureDataFile finds existing local file.
	eRes := api.EnsureDataFile(ctx, EnsureDataFileOption{Path: "attachments/doc.txt"})
	require.True(t, eRes.Success)
	require.True(t, eRes.Found)
	require.Equal(t, wRes.Path, eRes.Path)
	require.Equal(t, DataFileSyncStatusLocalOnly, eRes.SyncStatus)

	// EnsureDataFile reports Found=false when absent.
	missingRes := api.EnsureDataFile(ctx, EnsureDataFileOption{Path: "attachments/missing.txt"})
	require.True(t, missingRes.Success)
	require.False(t, missingRes.Found)
}

func TestBlobSettingKeyNormalizesWindowsAndPosixPaths(t *testing.T) {
	require.Equal(t, "__wox_blob_file:favorites/abc.png", blobSettingKey(`favorites\abc.png`))
	require.Equal(t, "__wox_blob_file:favorites/abc.png", blobSettingKey("favorites/abc.png"))
	require.Equal(t, "favorites/abc.png", normalizeBlobRelPath(`favorites\abc.png`))
}

func TestResolveDataFileSyncStatusPrecedence(t *testing.T) {
	initSingleFileTestLocation(t)
	ctx := t.Context()
	inst := sandboxedInstance("status-prec-test", nil)
	api := NewAPI(inst).(*APIImpl)

	prevSvc := cloudsync.GetService()
	defer cloudsync.SetService(prevSvc)
	blobSvc := cloudsync.NewBlobSyncService(nil, nil, nil, t.TempDir())
	cloudsync.SetService(&cloudsync.Service{BlobService: blobSvc})

	// Local-only when no ref and no pending upload
	require.Equal(t, DataFileSyncStatusLocalOnly, api.resolveDataFileSyncStatus(ctx, "doc.txt", true))

	// Pending upload beats local_only
	blobSvc.EnqueueFileUpload(ctx, inst.Metadata.Id, "doc.txt", filepath.Join(t.TempDir(), "doc.txt"), cloudsync.BlobRetentionDurable, "doc.txt")
	require.Equal(t, DataFileSyncStatusPendingUpload, api.resolveDataFileSyncStatus(ctx, "doc.txt", true))

	// Sync error beats pending upload / local_only
	blobSvc.CancelFileSyncAndRelease(ctx, inst.Metadata.Id, "doc.txt", "", "", 0)
	require.Equal(t, DataFileSyncStatusLocalOnly, api.resolveDataFileSyncStatus(ctx, "doc.txt", true))

	// Standards #4: overwriting a previously synced file with Sync:false clears the stale BlobRef setting
	_, rawAPI := openFSTestPlugin(t, "sync-overwrite-test", nil)
	apiWithSetting := rawAPI.(*APIImpl)
	sRes := apiWithSetting.SetSetting(ctx, SetSettingOption{
		Key:   blobSettingKey("doc.txt"),
		Value: `{"blob_id":"b1","ref_id":"r1","raw_size":3}`,
	})
	require.True(t, sRes.Success, sRes.ErrMsg)
	blobSvc.RecordLocalMaterialization(ctx, "sync-overwrite-test", "doc.txt", "b1", 0, 0)
	require.Equal(t, DataFileSyncStatusSynced, apiWithSetting.resolveDataFileSyncStatus(ctx, "doc.txt", true))
	wRes := apiWithSetting.WriteDataFile(ctx, WriteDataFileOption{Path: "doc.txt", Data: "new-local", Sync: false})
	require.True(t, wRes.Success, wRes.ErrMsg)
	require.Equal(t, DataFileSyncStatusLocalOnly, wRes.SyncStatus)
	require.False(t, apiWithSetting.hasBlobFileRef(ctx, "doc.txt"))
}

type testBlobTokenProvider struct {
	baseURL string
}

func (p testBlobTokenProvider) FetchBlobToken(_ context.Context, _ string) (*cloudsync.BlobTokenResponse, error) {
	return &cloudsync.BlobTokenResponse{
		Token:          "tok",
		ExpiresAt:      time.Now().Add(10 * time.Minute).UnixMilli(),
		BlobBaseURL:    p.baseURL,
		Plan:           cloudsync.BlobPlanPaid,
		SyncGeneration: 1,
	}, nil
}

type testBlobKeyProvider struct {
	key []byte
}

func (k testBlobKeyProvider) GetLatestKey(context.Context) ([]byte, int, error) {
	return k.key, 1, nil
}

func (k testBlobKeyProvider) GetKey(context.Context, int) ([]byte, error) {
	return k.key, nil
}

func TestDataFileRefreshesWhenRemoteBlobUpdatesAndPreservesLocalEdits(t *testing.T) {
	initSingleFileTestLocation(t)
	ctx := context.Background()

	masterKey := make([]byte, 32)
	for i := range masterKey {
		masterKey[i] = byte(i + 1)
	}
	v2Plain := []byte("v2-from-device-a")
	encV2, err := cloudsync.EncryptBlobV1(cloudsync.EncryptBlobV1Options{
		MasterKey:      masterKey,
		KeyVersion:     1,
		SyncGeneration: 1,
		BlobID:         "blob-v2",
		Meta:           cloudsync.BlobInnerMeta{Compression: cloudsync.BlobCompressionNone, Filename: "doc.txt"},
		BodyBytes:      v2Plain,
	})
	require.NoError(t, err)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet && r.URL.Path == "/v1/blobs/blob-v2" {
			w.Header().Set("X-Wox-Wrapped-Dek", encV2.WrappedDek)
			w.Header().Set("X-Wox-Key-Version", "1")
			w.Header().Set("X-Wox-Enc-Size", fmt.Sprintf("%d", len(encV2.WireBytes)))
			w.Header().Set("X-Wox-Raw-Size", fmt.Sprintf("%d", len(v2Plain)))
			_, _ = w.Write(encV2.WireBytes)
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer server.Close()

	prevSvc := cloudsync.GetService()
	defer cloudsync.SetService(prevSvc)
	blobClient := cloudsync.NewBlobHTTPClient(testBlobTokenProvider{baseURL: server.URL}, nil, server.Client())
	blobSvc := cloudsync.NewBlobSyncService(blobClient, testBlobKeyProvider{key: masterKey}, func(context.Context) string { return "acct-1" }, t.TempDir())
	cloudsync.SetService(&cloudsync.Service{BlobService: blobSvc})

	inst, rawAPI := openFSTestPlugin(t, "remote-refresh-test", nil)
	api := rawAPI.(*APIImpl)

	// Device B currently has v1 on disk, materialized with blob-v1
	wLocal := api.WriteDataFile(ctx, WriteDataFileOption{Path: "doc.txt", Data: "v1-local", Sync: false})
	require.True(t, wLocal.Success, wLocal.ErrMsg)
	infoV1, err := os.Stat(wLocal.Path)
	require.NoError(t, err)
	blobSvc.RecordLocalMaterialization(ctx, inst.Metadata.Id, "doc.txt", "blob-v1", infoV1.Size(), infoV1.ModTime().UnixNano())

	// Synced setting updates to blob-v2 from Device A
	refV2Bytes, err := json.Marshal(cloudsync.BlobRef{BlobID: "blob-v2", RefID: "ref-v2", RawSize: int64(len(v2Plain))})
	require.NoError(t, err)
	sRes := api.SetSetting(ctx, SetSettingOption{Key: blobSettingKey("doc.txt"), Value: string(refV2Bytes)})
	require.True(t, sRes.Success, sRes.ErrMsg)

	// Before ReadDataFile, status must NOT falsely claim synced
	require.Equal(t, DataFileSyncStatusCloudOnly, api.resolveDataFileSyncStatus(ctx, "doc.txt", true))

	// ReadDataFile automatically fetches v2 and returns synced
	rRes := api.ReadDataFile(ctx, ReadDataFileOption{Path: "doc.txt"})
	require.True(t, rRes.Success, rRes.ErrMsg)
	require.True(t, rRes.Found)
	require.Equal(t, string(v2Plain), rRes.Data)
	require.Equal(t, DataFileSyncStatusSynced, rRes.SyncStatus)

	// Now simulate local edits on disk AFTER v2 materialization while remote moves to blob-v3 -> local edits preserved!
	require.NoError(t, os.WriteFile(rRes.Path, []byte("local-unsaved-edits"), 0o600))
	refV3Bytes, err := json.Marshal(cloudsync.BlobRef{BlobID: "blob-v3", RefID: "ref-v3", RawSize: 10})
	require.NoError(t, err)
	sRes3 := api.SetSetting(ctx, SetSettingOption{Key: blobSettingKey("doc.txt"), Value: string(refV3Bytes)})
	require.True(t, sRes3.Success, sRes3.ErrMsg)

	rEdited := api.ReadDataFile(ctx, ReadDataFileOption{Path: "doc.txt"})
	require.True(t, rEdited.Success, rEdited.ErrMsg)
	require.Equal(t, "local-unsaved-edits", rEdited.Data)
}

func TestDataFileProtectsConcurrentEditDuringDownloadAndUntrackedLocalFiles(t *testing.T) {
	initSingleFileTestLocation(t)
	ctx := context.Background()

	masterKey := make([]byte, 32)
	for i := range masterKey {
		masterKey[i] = byte(i + 7)
	}
	v2Plain := []byte("v2-from-remote")
	encV2, err := cloudsync.EncryptBlobV1(cloudsync.EncryptBlobV1Options{
		MasterKey:      masterKey,
		KeyVersion:     1,
		SyncGeneration: 1,
		BlobID:         "blob-v2-race",
		Meta:           cloudsync.BlobInnerMeta{Compression: cloudsync.BlobCompressionNone, Filename: "doc.txt"},
		BodyBytes:      v2Plain,
	})
	require.NoError(t, err)

	var onDownload func()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet && r.URL.Path == "/v1/blobs/blob-v2-race" {
			if onDownload != nil {
				onDownload()
			}
			w.Header().Set("X-Wox-Wrapped-Dek", encV2.WrappedDek)
			w.Header().Set("X-Wox-Key-Version", "1")
			w.Header().Set("X-Wox-Enc-Size", fmt.Sprintf("%d", len(encV2.WireBytes)))
			w.Header().Set("X-Wox-Raw-Size", fmt.Sprintf("%d", len(v2Plain)))
			_, _ = w.Write(encV2.WireBytes)
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer server.Close()

	prevSvc := cloudsync.GetService()
	defer cloudsync.SetService(prevSvc)
	blobClient := cloudsync.NewBlobHTTPClient(testBlobTokenProvider{baseURL: server.URL}, nil, server.Client())
	blobSvc := cloudsync.NewBlobSyncService(blobClient, testBlobKeyProvider{key: masterKey}, func(context.Context) string { return "acct-1" }, t.TempDir())
	cloudsync.SetService(&cloudsync.Service{BlobService: blobSvc})

	inst, rawAPI := openFSTestPlugin(t, "concurrent-edit-test", nil)
	api := rawAPI.(*APIImpl)

	// P1-2: Existing local file WITHOUT materialization record (untracked) must NEVER be overwritten or marked synced
	wUntracked := api.WriteDataFile(ctx, WriteDataFileOption{Path: "untracked.txt", Data: "local-only-keep", Sync: false})
	require.True(t, wUntracked.Success, wUntracked.ErrMsg)
	refV2Bytes, err := json.Marshal(cloudsync.BlobRef{BlobID: "blob-v2-race", RefID: "ref-v2", RawSize: int64(len(v2Plain))})
	require.NoError(t, err)
	require.True(t, api.SetSetting(ctx, SetSettingOption{Key: blobSettingKey("untracked.txt"), Value: string(refV2Bytes)}).Success)
	require.Equal(t, DataFileSyncStatusLocalOnly, api.resolveDataFileSyncStatus(ctx, "untracked.txt", true))
	rUntracked := api.ReadDataFile(ctx, ReadDataFileOption{Path: "untracked.txt"})
	require.True(t, rUntracked.Success, rUntracked.ErrMsg)
	require.Equal(t, "local-only-keep", rUntracked.Data)

	// P1-1: Concurrent local edit DURING network download must NOT be overwritten when download finishes
	wRace := api.WriteDataFile(ctx, WriteDataFileOption{Path: "race.txt", Data: "v1-local", Sync: false})
	require.True(t, wRace.Success, wRace.ErrMsg)
	infoV1, err := os.Stat(wRace.Path)
	require.NoError(t, err)
	blobSvc.RecordLocalMaterialization(ctx, inst.Metadata.Id, "race.txt", "blob-v1", infoV1.Size(), infoV1.ModTime().UnixNano())
	require.True(t, api.SetSetting(ctx, SetSettingOption{Key: blobSettingKey("race.txt"), Value: string(refV2Bytes)}).Success)

	onDownload = func() {
		// Simulate user editing race.txt locally while v2 is in flight over HTTP
		require.NoError(t, os.WriteFile(wRace.Path, []byte("local-edit-during-download"), 0o600))
	}

	rRace := api.ReadDataFile(ctx, ReadDataFileOption{Path: "race.txt"})
	require.True(t, rRace.Success, rRace.ErrMsg)
	require.Equal(t, "local-edit-during-download", rRace.Data)
}

func TestSyncDataFile(t *testing.T) {
	initSingleFileTestLocation(t)
	ctx := t.Context()
	inst := sandboxedInstance("sync-data-file-test", nil)
	api := NewAPI(inst)

	// Missing file fails cleanly.
	missingRes := api.SyncDataFile(ctx, SyncDataFileOption{Path: "attachments/missing.png"})
	assert.False(t, missingRes.Success)
	assert.NotEmpty(t, missingRes.ErrMsg)

	// Traversal path is rejected.
	badRes := api.SyncDataFile(ctx, SyncDataFileOption{Path: "../escape.png"})
	assert.False(t, badRes.Success)

	// Existing local file succeeds and stays local_only when cloud sync is inactive.
	wRes := api.WriteDataFile(ctx, WriteDataFileOption{Path: "attachments/img.png", Data: "png-bytes", Sync: false})
	require.True(t, wRes.Success)
	syncRes := api.SyncDataFile(ctx, SyncDataFileOption{Path: "attachments/img.png"})
	assert.True(t, syncRes.Success)
	assert.Equal(t, int64(9), syncRes.Size)
	assert.Equal(t, DataFileSyncStatusLocalOnly, syncRes.SyncStatus)
	assert.Equal(t, wRes.Path, syncRes.Path)

	// Symlink outside DataFolder is rejected.
	dataDir := filepath.Dir(filepath.Dir(wRes.Path))
	outsideFile := filepath.Join(t.TempDir(), "secret.txt")
	require.NoError(t, os.WriteFile(outsideFile, []byte("secret"), 0o600))
	if err := os.Symlink(outsideFile, filepath.Join(dataDir, "leak.txt")); err == nil {
		leakRes := api.SyncDataFile(ctx, SyncDataFileOption{Path: "leak.txt"})
		assert.False(t, leakRes.Success)
	}
}

func TestOpenDataFile(t *testing.T) {
	initSingleFileTestLocation(t)
	ctx := t.Context()
	inst := sandboxedInstance("open-data-file-test", nil)
	api := NewAPI(inst)

	origOpen := openDataFileFn
	origReveal := openDataFileInFolderFn
	var opened []string
	var revealed []string
	openDataFileFn = func(p string) error {
		opened = append(opened, p)
		return nil
	}
	openDataFileInFolderFn = func(p string) error {
		revealed = append(revealed, p)
		return nil
	}
	t.Cleanup(func() {
		openDataFileFn = origOpen
		openDataFileInFolderFn = origReveal
	})

	pdf := api.WriteDataFile(ctx, WriteDataFileOption{Path: "attachments/spec.pdf", Data: "pdf"})
	require.True(t, pdf.Success)
	sh := api.WriteDataFile(ctx, WriteDataFileOption{Path: "attachments/run.sh", Data: "#!/bin/sh\n"})
	require.True(t, sh.Success)

	// 1. Regular non-executable file opens directly when Reveal=false.
	resOpen := api.OpenDataFile(ctx, OpenDataFileOption{Path: "attachments/spec.pdf"})
	assert.True(t, resOpen.Success)
	assert.False(t, resOpen.Revealed)
	assert.Equal(t, []string{pdf.Path}, opened)
	assert.Empty(t, revealed)

	// 2. Reveal=true reveals in folder instead of opening.
	resReveal := api.OpenDataFile(ctx, OpenDataFileOption{Path: "attachments/spec.pdf", Reveal: true})
	assert.True(t, resReveal.Success)
	assert.True(t, resReveal.Revealed)
	assert.Equal(t, []string{pdf.Path}, revealed)

	// 3. Executable/script extensions always force reveal and never execute.
	resScript := api.OpenDataFile(ctx, OpenDataFileOption{Path: "attachments/run.sh"})
	assert.True(t, resScript.Success)
	assert.True(t, resScript.Revealed)
	assert.Equal(t, []string{pdf.Path}, opened)
	assert.Equal(t, []string{pdf.Path, sh.Path}, revealed)

	// 4. Missing, traversal, and symlink paths are rejected.
	assert.False(t, api.OpenDataFile(ctx, OpenDataFileOption{Path: "attachments/missing.pdf"}).Success)
	assert.False(t, api.OpenDataFile(ctx, OpenDataFileOption{Path: "../escape.pdf"}).Success)
	dataDir := filepath.Dir(filepath.Dir(pdf.Path))
	outsideFile := filepath.Join(t.TempDir(), "secret.pdf")
	require.NoError(t, os.WriteFile(outsideFile, []byte("secret"), 0o600))
	if err := os.Symlink(outsideFile, filepath.Join(dataDir, "leak.pdf")); err == nil {
		assert.False(t, api.OpenDataFile(ctx, OpenDataFileOption{Path: "leak.pdf"}).Success)
	}
}

func TestEnsurePluginDataFileByAbsolutePath(t *testing.T) {
	if logger == nil {
		logger = util.CreateLogger(filepath.Join(os.TempDir(), "wox-plugin-tests"))
	}
	dataDir, err := os.MkdirTemp("", "wox-abs-ensure-*")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(dataDir) })
	t.Setenv(util.TestWoxDataDirEnv, dataDir)
	t.Setenv(util.TestUserDataDirEnv, filepath.Join(dataDir, "user"))
	require.NoError(t, util.GetLocation().Init())
	ctx := t.Context()

	masterKey := make([]byte, 32)
	for i := range masterKey {
		masterKey[i] = byte(i + 11)
	}
	imgPlain := []byte("cloud-png-payload")
	encImg, err := cloudsync.EncryptBlobV1(cloudsync.EncryptBlobV1Options{
		MasterKey:      masterKey,
		KeyVersion:     1,
		SyncGeneration: 1,
		BlobID:         "blob-abs-img",
		Meta:           cloudsync.BlobInnerMeta{Compression: cloudsync.BlobCompressionNone, Filename: "shot.png"},
		BodyBytes:      imgPlain,
	})
	require.NoError(t, err)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet && r.URL.Path == "/v1/blobs/blob-abs-img" {
			w.Header().Set("X-Wox-Wrapped-Dek", encImg.WrappedDek)
			w.Header().Set("X-Wox-Key-Version", "1")
			w.Header().Set("X-Wox-Enc-Size", fmt.Sprintf("%d", len(encImg.WireBytes)))
			w.Header().Set("X-Wox-Raw-Size", fmt.Sprintf("%d", len(imgPlain)))
			_, _ = w.Write(encImg.WireBytes)
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer server.Close()

	prevSvc := cloudsync.GetService()
	defer cloudsync.SetService(prevSvc)
	blobClient := cloudsync.NewBlobHTTPClient(testBlobTokenProvider{baseURL: server.URL}, nil, server.Client())
	blobSvc := cloudsync.NewBlobSyncService(blobClient, testBlobKeyProvider{key: masterKey}, func(context.Context) string { return "acct-1" }, t.TempDir())
	cloudsync.SetService(&cloudsync.Service{BlobService: blobSvc})

	inst, rawAPI := openFSTestPlugin(t, "abs-ensure-test", nil)
	api := rawAPI.(*APIImpl)
	blobPluginAPIRegistry.Store(inst.Metadata.Id, api)
	t.Cleanup(func() { blobPluginAPIRegistry.Delete(inst.Metadata.Id) })

	df := api.ListDataFiles(ctx, ListDataFilesOption{})
	require.True(t, df.Success, df.ErrMsg)

	// 1. Missing cloud_only file under plugin-data/<pluginID>/attachments/... materializes from blob.
	refBytes, err := json.Marshal(cloudsync.BlobRef{BlobID: "blob-abs-img", RefID: "ref-1", RawSize: int64(len(imgPlain))})
	require.NoError(t, err)
	require.True(t, api.SetSetting(ctx, SetSettingOption{Key: blobSettingKey("attachments/shot.png"), Value: string(refBytes)}).Success)

	absCloudOnly := filepath.Join(df.RootPath, "attachments", "shot.png")
	gotPath, ok, err := EnsurePluginDataFileByAbsolutePath(ctx, absCloudOnly)
	require.NoError(t, err)
	require.True(t, ok)
	require.NotEmpty(t, gotPath)
	diskBytes, readErr := os.ReadFile(gotPath)
	require.NoError(t, readErr)
	require.Equal(t, imgPlain, diskBytes)

	// 2. Missing local file without a BlobRef returns ("", false, nil) without error.
	gotPath, ok, err = EnsurePluginDataFileByAbsolutePath(ctx, filepath.Join(df.RootPath, "attachments", "nonexistent.png"))
	require.NoError(t, err)
	require.False(t, ok)
	require.Empty(t, gotPath)

	// 3. Paths outside plugin-data or with traversal are rejected.
	outside := filepath.Join(t.TempDir(), "outside.png")
	gotPath, ok, err = EnsurePluginDataFileByAbsolutePath(ctx, outside)
	require.NoError(t, err)
	require.False(t, ok)
	require.Empty(t, gotPath)

	traversal := filepath.Join(df.RootPath, "..", "other-plugin", "attachments", "shot.png")
	gotPath, ok, err = EnsurePluginDataFileByAbsolutePath(ctx, traversal)
	require.NoError(t, err)
	require.False(t, ok)
	require.Empty(t, gotPath)

	// 4. Download failure from EnsureDataFile propagates as an error.
	badRefBytes, err := json.Marshal(cloudsync.BlobRef{BlobID: "blob-missing-404", RefID: "ref-2", RawSize: 10})
	require.NoError(t, err)
	require.True(t, api.SetSetting(ctx, SetSettingOption{Key: blobSettingKey("attachments/broken.png"), Value: string(badRefBytes)}).Success)
	gotPath, ok, err = EnsurePluginDataFileByAbsolutePath(ctx, filepath.Join(df.RootPath, "attachments", "broken.png"))
	require.Error(t, err)
	require.False(t, ok)
	require.Empty(t, gotPath)
}
