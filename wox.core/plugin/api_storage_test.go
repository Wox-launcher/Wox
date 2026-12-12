package plugin

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha512"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
	"wox/util"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func initStorageTestLocation(t *testing.T) {
	t.Helper()
	root := t.TempDir()
	t.Setenv(util.TestWoxDataDirEnv, root)
	t.Setenv(util.TestUserDataDirEnv, filepath.Join(root, "user"))
	require.NoError(t, util.GetLocation().Init())
}

func TestPluginDBExecQueryRenameAndDelete(t *testing.T) {
	initStorageTestLocation(t)
	ctx := context.Background()
	inst := sandboxedInstance("db-test", nil)
	api := NewAPI(inst)
	t.Cleanup(func() { ClosePluginDBs("db-test") })

	require.True(t, api.DBExec(ctx, DBExecOption{Database: "main", SQL: "CREATE TABLE t (id INTEGER, name TEXT)"}).Success)
	// JSON numbers arrive as float64; whole numbers must reach SQLite as integers.
	batch := api.DBExec(ctx, DBExecOption{Database: "main", Batch: []DBStatement{
		{SQL: "INSERT INTO t VALUES (?, ?)", Args: []any{float64(1), "a"}},
		{SQL: "INSERT INTO t VALUES (?, ?)", Args: []any{float64(2), "b"}},
		{SQL: "INSERT INTO t VALUES (?, ?)", Args: []any{float64(3), "c"}},
	}})
	require.True(t, batch.Success, batch.ErrMsg)

	limited := api.DBQuery(ctx, DBQueryOption{Database: "main", SQL: "SELECT id, name FROM t ORDER BY id LIMIT ?", Args: []any{float64(2)}})
	require.True(t, limited.Success, limited.ErrMsg)
	assert.Equal(t, []string{"id", "name"}, limited.Columns)
	assert.Equal(t, [][]any{{int64(1), "a"}, {int64(2), "b"}}, limited.Rows)

	truncated := api.DBQuery(ctx, DBQueryOption{Database: "main", SQL: "SELECT id FROM t ORDER BY id", MaxRows: 1})
	require.True(t, truncated.Success)
	assert.Len(t, truncated.Rows, 1)
	assert.True(t, truncated.Truncated)

	// A failing statement rolls the whole batch back.
	failed := api.DBExec(ctx, DBExecOption{Database: "main", Batch: []DBStatement{
		{SQL: "INSERT INTO t VALUES (9, 'z')"},
		{SQL: "INSERT INTO missing VALUES (1)"},
	}})
	assert.False(t, failed.Success)
	count := api.DBQuery(ctx, DBQueryOption{Database: "main", SQL: "SELECT COUNT(*) FROM t"})
	assert.Equal(t, int64(3), count.Rows[0][0])

	// Escaping the plugin's own database file is refused, but quoted words are fine.
	assert.Contains(t, api.DBExec(ctx, DBExecOption{SQL: "ATTACH DATABASE '/tmp/x.db' AS x"}).ErrMsg, "not allowed")
	assert.Contains(t, api.DBExec(ctx, DBExecOption{SQL: "vacuum into '/tmp/x.db'"}).ErrMsg, "not allowed")
	assert.True(t, api.DBQuery(ctx, DBQueryOption{SQL: "SELECT 'attach' AS word"}).Success)
	assert.Contains(t, api.DBExec(ctx, DBExecOption{Database: "../escape", SQL: "SELECT 1"}).ErrMsg, "invalid database name")

	// Rename swaps a freshly built database over the live one.
	require.True(t, api.DBExec(ctx, DBExecOption{Database: "building", SQL: "CREATE TABLE t (id INTEGER)"}).Success)
	require.True(t, api.DBExec(ctx, DBExecOption{Database: "building", SQL: "INSERT INTO t VALUES (42)"}).Success)
	renamed := api.DBRename(ctx, DBRenameOption{From: "building", To: "main"})
	require.True(t, renamed.Success, renamed.ErrMsg)
	swapped := api.DBQuery(ctx, DBQueryOption{Database: "main", SQL: "SELECT id FROM t"})
	require.True(t, swapped.Success, swapped.ErrMsg)
	assert.Equal(t, [][]any{{int64(42)}}, swapped.Rows)
	assert.False(t, api.DBRename(ctx, DBRenameOption{From: "building", To: "main"}).Success)

	require.True(t, api.DBDelete(ctx, DBDeleteOption{Database: "main"}).Success)
	path, err := util.GetLocation().EnsurePluginCacheDirectory("db-test")
	require.NoError(t, err)
	_, statErr := os.Stat(filepath.Join(path, "db", "main.sqlite"))
	assert.True(t, os.IsNotExist(statErr))
}

func buildTestTarGz(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buffer bytes.Buffer
	gz := gzip.NewWriter(&buffer)
	writer := tar.NewWriter(gz)
	for name, body := range files {
		require.NoError(t, writer.WriteHeader(&tar.Header{Name: name, Mode: 0o644, Size: int64(len(body)), Typeflag: tar.TypeReg}))
		_, err := writer.Write([]byte(body))
		require.NoError(t, err)
	}
	require.NoError(t, writer.Close())
	require.NoError(t, gz.Close())
	return buffer.Bytes()
}

func sriSHA512(data []byte) string {
	sum := sha512.Sum512(data)
	return "sha512-" + base64.StdEncoding.EncodeToString(sum[:])
}

type downloadRecorder struct {
	mu       sync.Mutex
	states   []DownloadState
	steps    int
	finished chan DownloadStatus
	once     sync.Once
	// extraSteps is how many post-processing steps to request after completion.
	extraSteps int
}

func newDownloadRecorder(extraSteps int) *downloadRecorder {
	return &downloadRecorder{finished: make(chan DownloadStatus, 1), extraSteps: extraSteps}
}

func (r *downloadRecorder) progress(_ context.Context, status DownloadStatus) bool {
	r.mu.Lock()
	r.states = append(r.states, status.State)
	keepGoing := false
	if status.State == DownloadStateCompleted {
		r.steps++
		keepGoing = r.steps <= r.extraSteps
	}
	r.mu.Unlock()
	if status.State.active() {
		return false
	}
	if !keepGoing {
		r.once.Do(func() { r.finished <- status })
	}
	return keepGoing
}

func (r *downloadRecorder) wait(t *testing.T) DownloadStatus {
	t.Helper()
	select {
	case status := <-r.finished:
		return status
	case <-time.After(15 * time.Second):
		t.Fatal("download did not finish")
		return DownloadStatus{}
	}
}

func TestPluginDownloadAndArchive(t *testing.T) {
	initStorageTestLocation(t)
	ctx := context.Background()
	archive := buildTestTarGz(t, map[string]string{
		"package/json/a.json":  `{"prefix":"a"}`,
		"package/json/b.json":  `{"prefix":"b"}`,
		"package/readme.md":    "ignored",
		"package/../evil.json": "escape",
	})
	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/pkg.tgz":
			_, _ = w.Write(archive)
		case "/missing.tgz":
			http.NotFound(w, r)
		case "/slow.tgz":
			select {
			case <-release:
			case <-r.Context().Done():
			}
			_, _ = w.Write(archive)
		}
	}))
	t.Cleanup(server.Close)
	t.Cleanup(func() { close(release) })
	parsed, err := url.Parse(server.URL)
	require.NoError(t, err)

	// Network access follows Permissions.Network.
	denied := NewAPI(sandboxedInstance("dl-denied", nil))
	assert.Contains(t, denied.StartDownload(ctx, StartDownloadOption{ID: "x", URL: server.URL + "/pkg.tgz", CacheKey: "pkg.tgz"}).ErrMsg, "permission denied")

	inst := sandboxedInstance("dl-test", []string{parsed.Host})
	api := NewAPI(inst)
	t.Cleanup(func() { CancelPluginDownloads("dl-test"); ClosePluginArchives("dl-test") })

	// Success: verified, renamed into place, and post-processed over several cooperative steps.
	recorder := newDownloadRecorder(2)
	started := api.StartDownload(ctx, StartDownloadOption{
		ID: "pkg", URL: server.URL + "/pkg.tgz", CacheKey: "pkg.tgz", Integrity: sriSHA512(archive), OnProgress: recorder.progress,
	})
	require.True(t, started.Success, started.ErrMsg)
	final := recorder.wait(t)
	assert.Equal(t, DownloadStateCompleted, final.State)
	assert.Equal(t, int64(len(archive)), final.BytesTotal)
	recorder.mu.Lock()
	completed := 0
	for _, state := range recorder.states {
		if state == DownloadStateCompleted {
			completed++
		}
	}
	recorder.mu.Unlock()
	assert.Equal(t, 3, completed, "two requested steps plus the final one")

	status := api.GetDownloadStatus(ctx, GetDownloadStatusOption{ID: "pkg"})
	assert.True(t, status.Found)
	assert.Equal(t, DownloadStateCompleted, status.Job.State)

	// A cached file with a matching digest skips the network entirely.
	cached := newDownloadRecorder(0)
	require.True(t, api.StartDownload(ctx, StartDownloadOption{
		ID: "pkg", URL: server.URL + "/missing.tgz", CacheKey: "pkg.tgz", Integrity: sriSHA512(archive), OnProgress: cached.progress,
	}).Success)
	assert.Equal(t, DownloadStateCompleted, cached.wait(t).State)

	// Archive reading: traversal names and filtered-out files never appear.
	opened := api.OpenArchive(ctx, OpenArchiveOption{CacheKey: "pkg.tgz", Prefix: "package/json/", Suffix: ".json"})
	require.True(t, opened.Success, opened.ErrMsg)
	assert.Equal(t, 2, opened.TotalEntries)
	other := NewAPI(sandboxedInstance("dl-other", nil))
	assert.False(t, other.ReadNextArchiveEntry(ctx, ReadNextArchiveEntryOption{Handle: opened.Handle}).Success, "handles belong to one plugin")
	replacement := NewAPI(sandboxedInstance("dl-test", nil))
	require.False(t, replacement.ReadNextArchiveEntry(ctx, ReadNextArchiveEntryOption{Handle: opened.Handle}).Success)
	require.True(t, replacement.CloseArchive(ctx, CloseArchiveOption{Handle: opened.Handle}).Success)
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	require.Equal(t, context.Canceled.Error(), api.OpenArchive(canceled, OpenArchiveOption{CacheKey: "pkg.tgz"}).ErrMsg)
	require.Equal(t, context.Canceled.Error(), api.ReadNextArchiveEntry(canceled, ReadNextArchiveEntryOption{Handle: opened.Handle}).ErrMsg)
	names := map[string]string{}
	for {
		entry := api.ReadNextArchiveEntry(ctx, ReadNextArchiveEntryOption{Handle: opened.Handle})
		require.True(t, entry.Success, entry.ErrMsg)
		if entry.EOF {
			break
		}
		names[entry.Name] = entry.Data
	}
	assert.Equal(t, map[string]string{"package/json/a.json": `{"prefix":"a"}`, "package/json/b.json": `{"prefix":"b"}`}, names)
	assert.True(t, api.CloseArchive(ctx, CloseArchiveOption{Handle: opened.Handle}).Success)
	assert.False(t, api.ReadNextArchiveEntry(ctx, ReadNextArchiveEntryOption{Handle: opened.Handle}).Success)

	// Zip archives use the same API.
	dir, err := api.(*APIImpl).pluginDownloadsDir()
	require.NoError(t, err)
	var zipBuffer bytes.Buffer
	zipWriter := zip.NewWriter(&zipBuffer)
	entryWriter, err := zipWriter.Create("json/z.json")
	require.NoError(t, err)
	_, _ = entryWriter.Write([]byte(`{"prefix":"z"}`))
	require.NoError(t, zipWriter.Close())
	require.NoError(t, os.WriteFile(filepath.Join(dir, "z.zip"), zipBuffer.Bytes(), 0o644))
	zipOpened := api.OpenArchive(ctx, OpenArchiveOption{CacheKey: "z.zip", Suffix: ".json"})
	require.True(t, zipOpened.Success, zipOpened.ErrMsg)
	zipEntry := api.ReadNextArchiveEntry(ctx, ReadNextArchiveEntryOption{Handle: zipOpened.Handle})
	assert.Equal(t, `{"prefix":"z"}`, zipEntry.Data)
	assert.True(t, api.ReadNextArchiveEntry(ctx, ReadNextArchiveEntryOption{Handle: zipOpened.Handle}).EOF)
	assert.False(t, api.OpenArchive(ctx, OpenArchiveOption{CacheKey: "../x"}).Success)

	// Deleting the cache removes the file.
	require.True(t, api.DeleteDownloadCache(ctx, DeleteDownloadCacheOption{CacheKey: "pkg.tgz"}).Success)
	_, statErr := os.Stat(filepath.Join(dir, "pkg.tgz"))
	assert.True(t, os.IsNotExist(statErr))

	// A wrong digest fails the job and leaves nothing behind.
	bad := newDownloadRecorder(0)
	require.True(t, api.StartDownload(ctx, StartDownloadOption{
		ID: "bad", URL: server.URL + "/pkg.tgz", CacheKey: "bad.tgz", Integrity: "sha512-" + base64.StdEncoding.EncodeToString(make([]byte, 64)), OnProgress: bad.progress,
	}).Success)
	badStatus := bad.wait(t)
	assert.Equal(t, DownloadStateFailed, badStatus.State)
	assert.Contains(t, badStatus.Error, "checksum")
	_, statErr = os.Stat(filepath.Join(dir, "bad.tgz"))
	assert.True(t, os.IsNotExist(statErr))

	// A non-retryable error on the primary URL moves straight to the fallback.
	fallback := newDownloadRecorder(0)
	require.True(t, api.StartDownload(ctx, StartDownloadOption{
		ID: "fallback", URL: server.URL + "/missing.tgz", FallbackURLs: []string{server.URL + "/pkg.tgz"}, CacheKey: "fallback.tgz", OnProgress: fallback.progress,
	}).Success)
	assert.Equal(t, DownloadStateCompleted, fallback.wait(t).State)

	// One job per ID, and cancelling reports a canceled status.
	slow := newDownloadRecorder(0)
	first := api.StartDownload(ctx, StartDownloadOption{ID: "slow", URL: server.URL + "/slow.tgz", CacheKey: "slow.tgz", OnProgress: slow.progress})
	require.True(t, first.Success)
	again := api.StartDownload(ctx, StartDownloadOption{ID: "slow", URL: server.URL + "/slow.tgz", CacheKey: "slow.tgz"})
	assert.True(t, again.AlreadyRunning)
	assert.True(t, api.CancelDownload(ctx, CancelDownloadOption{ID: "slow"}).Canceled)
	assert.Equal(t, DownloadStateCanceled, slow.wait(t).State)
}

func TestPluginUnloadClearsDownloadRecords(t *testing.T) {
	initStorageTestLocation(t)
	ctx := context.Background()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/pending" {
			<-r.Context().Done()
			return
		}
		_, _ = w.Write([]byte("cached"))
	}))
	t.Cleanup(server.Close)
	host, err := url.Parse(server.URL)
	require.NoError(t, err)
	owner := sandboxedInstance("download-owner", []string{host.Host})
	owner.Host = &lifecycleTestHost{}
	owner.process = newProcessLifecycle(owner.Metadata.Id)
	owner.setImplementation(lifecycleTestPlugin{})
	owner.RuntimeLoaded = true
	other := sandboxedInstance("download-owner-other", []string{host.Host})
	for _, instance := range []*Instance{owner, other} {
		instance.API = NewAPI(instance)
		t.Cleanup(func() { CancelPluginDownloads(instance.Metadata.Id) })
		finished := newDownloadRecorder(0)
		start := instance.API.StartDownload(ctx, StartDownloadOption{ID: "shared", CacheKey: "archive", URL: server.URL, OnProgress: finished.progress})
		require.True(t, start.Success, start.ErrMsg)
		require.Equal(t, DownloadStateCompleted, finished.wait(t).State)
	}
	pending := newDownloadRecorder(0)
	start := owner.API.StartDownload(ctx, StartDownloadOption{ID: "active", CacheKey: "active", URL: server.URL + "/pending", OnProgress: pending.progress})
	require.True(t, start.Success, start.ErrMsg)

	lifecycle := &pluginLifecycle{}
	lifecycle.UnloadPlugin(ctx, owner)
	require.Equal(t, DownloadStateCanceled, pending.wait(t).State)
	for _, id := range []string{"active", "shared"} {
		status := owner.API.GetDownloadStatus(ctx, GetDownloadStatusOption{ID: id})
		require.True(t, status.Success)
		assert.False(t, status.Found, id)
	}
	assert.True(t, other.API.GetDownloadStatus(ctx, GetDownloadStatusOption{ID: "shared"}).Found)
	assert.False(t, owner.API.StartDownload(ctx, StartDownloadOption{ID: "late", CacheKey: "late", URL: server.URL}).Success)
	dir, err := owner.API.(*APIImpl).pluginDownloadsDir()
	require.NoError(t, err)
	assert.FileExists(t, filepath.Join(dir, "archive"))
}

func TestPluginDBPreparedRowsArgsBulkInsert(t *testing.T) {
	initStorageTestLocation(t)
	ctx := context.Background()
	inst := sandboxedInstance("db-rows", nil)
	api := NewAPI(inst)
	t.Cleanup(func() { ClosePluginDBs("db-rows") })

	require.True(t, api.DBExec(ctx, DBExecOption{Database: "main", SQL: "CREATE TABLE t (id INTEGER, name TEXT)"}).Success)

	// Setting both Args and RowsArgs on one statement must be rejected.
	both := api.DBExec(ctx, DBExecOption{Database: "main", Batch: []DBStatement{
		{SQL: "INSERT INTO t VALUES (?, ?)", Args: []any{1, "a"}, RowsArgs: [][]any{{2, "b"}}},
	}})
	assert.False(t, both.Success)
	assert.Contains(t, both.ErrMsg, "Args and RowsArgs")

	// Exceeding maxDBBatchStatements across RowsArgs must be rejected.
	tooMany := make([][]any, maxDBBatchStatements+1)
	for i := range tooMany {
		tooMany[i] = []any{float64(i), "x"}
	}
	overLimit := api.DBExec(ctx, DBExecOption{Database: "main", Batch: []DBStatement{
		{SQL: "INSERT INTO t VALUES (?, ?)", RowsArgs: tooMany},
	}})
	assert.False(t, overLimit.Success)
	assert.Contains(t, overLimit.ErrMsg, "exceeds")

	// Prepared RowsArgs inserts all rows in one transaction and converts whole floats to int64.
	okRes := api.DBExec(ctx, DBExecOption{Database: "main", Batch: []DBStatement{
		{SQL: "INSERT INTO t VALUES (?, ?)", RowsArgs: [][]any{
			{float64(1), "alpha"},
			{float64(2), "beta"},
			{float64(3), "gamma"},
		}},
	}})
	require.True(t, okRes.Success, okRes.ErrMsg)
	q := api.DBQuery(ctx, DBQueryOption{Database: "main", SQL: "SELECT id, name FROM t ORDER BY id"})
	require.True(t, q.Success, q.ErrMsg)
	assert.Equal(t, [][]any{{int64(1), "alpha"}, {int64(2), "beta"}, {int64(3), "gamma"}}, q.Rows)
}

func TestValidateDBStatementZeroAllocAndRules(t *testing.T) {
	stmt := "SELECT id, name FROM names WHERE prefix = ? AND key LIKE ? /* comment attach */ -- vacuum into\n ORDER BY id LIMIT ?"
	require.NoError(t, validateDBStatement(stmt))

	allocs := testing.AllocsPerRun(100, func() {
		if err := validateDBStatement(stmt); err != nil {
			t.Fatal(err)
		}
	})
	assert.Zero(t, allocs)

	for _, denied := range []string{
		"ATTACH DATABASE '/tmp/a.db' AS a",
		"detach database a",
		"SELECT load_extension('foo')",
		"VACUUM INTO '/tmp/out.db'",
	} {
		err := validateDBStatement(denied)
		require.Error(t, err, denied)
		assert.Contains(t, err.Error(), "not allowed")
	}
	for _, allowed := range []string{
		"SELECT 'attach' AS word, \"detach\" AS q, `load_extension` AS b, [vacuum] AS c",
		"/* vacuum into */ SELECT 1 -- attach",
	} {
		assert.NoError(t, validateDBStatement(allowed), allowed)
	}
}

// Cancellation must interrupt tar.Next even when it is skipping the previous entry.
func TestArchiveCancellationWhileSkipping(t *testing.T) {
	data := buildTestTarGz(t, map[string]string{"skip": strings.Repeat("x", 256*1024)})
	gz, err := gzip.NewReader(bytes.NewReader(data))
	require.NoError(t, err)
	defer gz.Close()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	reader := tar.NewReader(&archiveReader{ctx: ctx, reader: gz})
	_, err = reader.Next()
	require.NoError(t, err)
	cancel()
	_, err = reader.Next()
	require.ErrorIs(t, err, context.Canceled)
}

func TestReadBoundedArchiveEntry(t *testing.T) {
	data, truncated, err := readBounded(strings.NewReader("hello"), 5, 10)
	require.NoError(t, err)
	assert.False(t, truncated)
	assert.Equal(t, "hello", string(data))

	exact, truncated, err := readBounded(strings.NewReader("12345"), 5, 5)
	require.NoError(t, err)
	assert.False(t, truncated)
	assert.Equal(t, "12345", string(exact))

	cut, truncated, err := readBounded(strings.NewReader("123456"), -1, 5)
	require.NoError(t, err)
	assert.True(t, truncated)
	assert.Equal(t, "12345", string(cut))
}
