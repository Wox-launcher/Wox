package developerapi

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strconv"
	"strings"
	"testing"
	"time"

	"wox/common"
	"wox/database"
	"wox/plugin"
	"wox/setting"
	"wox/util"

	"github.com/stretchr/testify/require"
)

// Exercise real loopback binding, credential persistence and failed port replacement.
func TestDeveloperAPILifecycle(t *testing.T) {
	root := t.TempDir()
	t.Cleanup(func() {
		_ = debug.SetCrashOutput(nil, debug.CrashOptions{})
		_ = util.GetLogger().CloseFile()
	})
	t.Setenv(util.TestWoxDataDirEnv, root)
	t.Setenv(util.TestUserDataDirEnv, filepath.Join(root, "user"))
	require.NoError(t, util.GetLocation().Init())
	ctx := t.Context()
	require.NoError(t, database.Init(ctx))
	db, err := database.GetDB().DB()
	require.NoError(t, err)
	defer db.Close()
	cfg := setting.GetSettingManager().GetWoxSetting(ctx)
	s := &Service{}
	defer s.Stop()
	install := func(ctx context.Context, path string) (InstallPluginResult, error) {
		if !util.IsHeadlessSession(util.GetContextSessionId(ctx)) {
			t.Error("install used a UI session")
		}
		if strings.HasSuffix(path, "review.wox") {
			return InstallPluginResult{}, util.ErrRequiresInteraction
		}
		return InstallPluginResult{PluginID: "test"}, nil
	}
	s.install = install
	portPath := filepath.Join(root, "wox.control.port")
	assertPort := func(expected int) {
		t.Helper()
		data, err := os.ReadFile(portPath)
		require.NoError(t, err)
		require.Equal(t, strconv.Itoa(expected), string(data))
		if runtime.GOOS != "windows" {
			info, err := os.Stat(portPath)
			require.NoError(t, err)
			require.Equal(t, os.FileMode(0600), info.Mode().Perm())
		}
	}
	require.NoError(t, os.WriteFile(portPath, []byte("12345"), 0600))
	require.NoError(t, s.Start(ctx))
	require.NoFileExists(t, portPath)
	require.Nil(t, s.server)
	require.False(t, cfg.DeveloperAPIEnabled.Get())
	require.Equal(t, 34989, cfg.DeveloperAPIPort.Get())
	tokenPath := filepath.Join(root, "wox.control.token")
	require.NoFileExists(t, tokenPath)

	occupied, err := net.Listen("tcp4", "127.0.0.1:0")
	require.NoError(t, err)
	defer occupied.Close()
	busy := strconv.Itoa(occupied.Addr().(*net.TCPAddr).Port)
	require.NoError(t, s.Update(ctx, "DeveloperAPIPort", busy))
	require.Error(t, s.Update(ctx, "DeveloperAPIEnabled", "true"))
	require.False(t, cfg.DeveloperAPIEnabled.Get())
	require.NoFileExists(t, portPath)
	free, err := net.Listen("tcp4", "127.0.0.1:0")
	require.NoError(t, err)
	port := free.Addr().(*net.TCPAddr).Port
	require.NoError(t, free.Close())
	require.NoError(t, s.Update(ctx, "DeveloperAPIPort", strconv.Itoa(port)))
	require.NoFileExists(t, portPath)
	require.NoError(t, s.Update(ctx, "DeveloperAPIEnabled", "true"))
	assertPort(port)
	require.Error(t, s.Update(ctx, "DeveloperAPIPort", busy))
	assertPort(port)
	require.Equal(t, port, cfg.DeveloperAPIPort.Get())
	token := s.Token()
	require.Len(t, token, 64)
	info, err := os.Stat(tokenPath)
	require.NoError(t, err)
	if runtime.GOOS != "windows" {
		require.Equal(t, os.FileMode(0600), info.Mode().Perm())
	}
	addr := fmt.Sprintf("127.0.0.1:%d", port)
	client := http.Client{Transport: &http.Transport{Proxy: nil}, Timeout: 3 * time.Second}
	defer client.CloseIdleConnections()
	call := func(route, key, host, origin, body string, status int) string {
		t.Helper()
		req, err := http.NewRequest("POST", "http://"+addr+route, strings.NewReader(body))
		require.NoError(t, err)
		req.Host = host
		if key != "" {
			req.Header.Set("Authorization", "Bearer "+key)
		}
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		resp, err := client.Do(req)
		require.NoError(t, err)
		defer resp.Body.Close()
		data, err := io.ReadAll(resp.Body)
		require.NoError(t, err)
		require.Equal(t, status, resp.StatusCode, string(data))
		require.Equal(t, "no-store", resp.Header.Get("Cache-Control"))
		require.True(t, json.Valid(data))
		return string(data)
	}
	const route = "/api/v1/plugins/install"
	body := func(name string) string {
		data, _ := json.Marshal(map[string]string{"path": filepath.Join(root, name)})
		return string(data)
	}
	call(route, "", addr, "", "{}", 401)
	call(route, token, "invalid.example", "", "{}", 403)
	call(route, token, addr, "null", "{}", 403)
	call(route, token, addr, "", "{}", 400)
	call(route, token, addr, "", strings.Repeat(" ", 1<<17)+"{}", 400)
	require.Contains(t, call(route, token, addr, "", body("review.wox"), 409), "requiresInteraction")
	require.Contains(t, call(route, token, addr, "", body("test.wox"), 200), `"pluginId":"test"`)
	for _, old := range []string{"/plugin/install", "/ping", "/show", "/deeplink", "/preview/file/media", "/ws"} {
		call(old, token, addr, "", "{}", 404)
	}
	call("/api/v1/queries", token, addr, "", `{"query":"a","timeoutMs":15001}`, 400)
	call("/api/v1/queries", token, addr, "", `{"query":"a","limit":-1}`, 400)
	call("/api/v1/queries", token, addr, "", `{"query":"a","queryText":"b"}`, 400)
	require.NoError(t, occupied.Close())
	require.NoError(t, s.Update(ctx, "DeveloperAPIPort", busy))
	port = occupied.Addr().(*net.TCPAddr).Port
	assertPort(port)
	addr = fmt.Sprintf("127.0.0.1:%d", port)
	call(route, token, addr, "", body("test.wox"), 200)
	s.Stop()
	// Close idle keep-alive sockets so the client does not reuse a connection
	// closed by Stop when the server restarts on the same port.
	client.CloseIdleConnections()
	require.NoFileExists(t, portPath)
	require.Empty(t, s.Token())
	require.NoError(t, s.Start(ctx))
	assertPort(port)
	require.Equal(t, token, s.Token())
	pool := s.queries
	require.NoError(t, s.Update(ctx, "DeveloperAPIRotate", ""))
	assertPort(port)
	require.ErrorIs(t, pool.ctx.Err(), context.Canceled)
	require.NotEqual(t, token, s.Token())
	call(route, token, addr, "", body("test.wox"), 401)
	call(route, s.Token(), addr, "", body("test.wox"), 200)
	require.NoError(t, s.Update(ctx, "DeveloperAPIEnabled", "false"))
	require.Nil(t, s.server)
	require.NoFileExists(t, portPath)
	require.FileExists(t, tokenPath)
	listener, err := net.Listen("tcp4", addr)
	require.NoError(t, err)
	listener.Close()
	require.NoError(t, os.WriteFile(filepath.Join(root, "privacy.json"), []byte("{}"), 0600))
	require.Error(t, s.Update(ctx, "DeveloperAPIEnabled", "true"))
	require.NoFileExists(t, portPath)
}

func TestSnapshotAndActionScope(t *testing.T) {
	row := exportResult(plugin.QueryResultUI{Id: "row", Title: "hello", Icon: common.WoxImage{ImageType: common.WoxImageTypeAbsolutePath, ImageData: "/private/file"}, Preview: plugin.WoxPreview{PreviewType: plugin.WoxPreviewTypeWebView, PreviewData: "private media"}, Actions: []plugin.QueryResultActionUI{{Id: "edit", Type: plugin.QueryResultActionTypeForm}}}, "p")
	require.Nil(t, row.Icon)
	require.Nil(t, row.Preview)
	pool := newQueryPool()
	pool.slots <- struct{}{}
	pool.sessions.Store("one", &session{id: "api-one", handles: []actionHandle{{row.ID, row.Actions[0].ID, row.Actions[0].RequiresInteraction}}, expires: time.Now().Add(time.Minute)})
	for _, tt := range []struct {
		id, result, action string
		status             int
	}{
		{"two", "row", "edit", 410}, {"one", "another", "edit", 404}, {"one", "row", "other", 404}, {"one", "row", "edit", 409},
	} {
		rec := httptest.NewRecorder()
		pool.execute(rec, httptest.NewRequest("POST", "/", nil), tt.id, tt.result, tt.action)
		require.Equal(t, tt.status, rec.Code)
	}
	pool.expire("one")
	pool.expire("one")
	require.Empty(t, pool.slots)
	pool.close()
}

func TestInstallLocalPluginPackageRejectsInvalidPath(t *testing.T) {
	dir := t.TempDir()
	txtFile := filepath.Join(dir, "not-a-plugin.txt")
	require.NoError(t, os.WriteFile(txtFile, []byte("hello"), 0600))
	themeFile := filepath.Join(dir, "theme.wox-theme")
	require.NoError(t, os.WriteFile(themeFile, []byte("{}"), 0600))

	for _, candidate := range []string{
		"",
		txtFile,
		themeFile,
		filepath.Join(dir, "missing.wox"),
		dir,
	} {
		if _, err := installLocalPluginPackage(context.Background(), candidate); err == nil {
			t.Fatalf("expected error for candidate %q, got nil", candidate)
		}
	}
}
