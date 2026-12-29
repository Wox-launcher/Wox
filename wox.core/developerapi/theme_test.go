package developerapi

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"wox/common"
	"wox/util"

	"github.com/stretchr/testify/require"
)

func testPNGBytes(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	require.NoError(t, png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 2, 2))))
	return buf.Bytes()
}

func TestLoadLocalThemeFormatsAndValidation(t *testing.T) {
	dir := t.TempDir()
	pngData := testPNGBytes(t)

	v3Doc := `{"SchemaVersion":3,"ThemeId":"paper-v3","ThemeName":"Paper","Version":"1.2.0","Base":{"BackgroundColor":"#f0efe8","TextColor":"#252622","AccentColor":"#112233"}}`
	v3Path := filepath.Join(dir, "paper.json")
	require.NoError(t, os.WriteFile(v3Path, []byte(v3Doc), 0600))
	gotV3, err := loadLocalTheme(v3Path, "2.5.5")
	require.NoError(t, err)
	require.Equal(t, 3, gotV3.SchemaVersion)
	require.Equal(t, "paper-v3", gotV3.ThemeId)
	require.Equal(t, "1.2.0", gotV3.Version)

	v2Doc := `{"SchemaVersion":2,"ThemeId":"slate-v2","ThemeName":"Slate","BaseBackgroundColor":"#111111","BaseTextColor":"#eeeeee","BaseAccentColor":"#3366ff"}`
	v2Path := filepath.Join(dir, "slate.json")
	require.NoError(t, os.WriteFile(v2Path, []byte(v2Doc), 0600))
	gotV2, err := loadLocalTheme(v2Path, "2.5.5")
	require.NoError(t, err)
	require.Equal(t, 2, gotV2.SchemaVersion)
	require.Equal(t, "slate-v2", gotV2.ThemeId)

	// Directory with theme.json and referenced asset.
	pkgDir := filepath.Join(dir, "packaged")
	require.NoError(t, os.MkdirAll(filepath.Join(pkgDir, "art"), 0755))
	pkgDoc := `{"SchemaVersion":3,"ThemeId":"pkg-theme","ThemeName":"Pkg","Base":{"BackgroundColor":"#f0efe8","TextColor":"#252622","AccentColor":"#112233"},"Surfaces":{"App":{"Background":{"Source":"art/bg.png","Mode":"stretch"}}}}`
	require.NoError(t, os.WriteFile(filepath.Join(pkgDir, "theme.json"), []byte(pkgDoc), 0600))
	require.NoError(t, os.WriteFile(filepath.Join(pkgDir, "art", "bg.png"), pngData, 0600))
	gotDir, err := loadLocalTheme(pkgDir, "2.5.5")
	require.NoError(t, err)
	require.Equal(t, "pkg-theme", gotDir.ThemeId)
	require.Contains(t, gotDir.AssetFiles, "art/bg.png")

	// .wox-theme archive.
	archivePath := filepath.Join(dir, "pkg.wox-theme")
	archiveFile, err := os.Create(archivePath)
	require.NoError(t, err)
	zw := zip.NewWriter(archiveFile)
	w, err := zw.Create("theme.json")
	require.NoError(t, err)
	_, err = w.Write([]byte(pkgDoc))
	require.NoError(t, err)
	w, err = zw.Create("art/bg.png")
	require.NoError(t, err)
	_, err = w.Write(pngData)
	require.NoError(t, err)
	require.NoError(t, zw.Close())
	require.NoError(t, archiveFile.Close())
	gotArchive, err := loadLocalTheme(archivePath, "2.5.5")
	require.NoError(t, err)
	require.Equal(t, "pkg-theme", gotArchive.ThemeId)
	require.Contains(t, gotArchive.AssetFiles, "art/bg.png")

	// Missing asset fails.
	missingAssetDir := filepath.Join(dir, "missing-asset")
	require.NoError(t, os.MkdirAll(missingAssetDir, 0755))
	require.NoError(t, os.WriteFile(filepath.Join(missingAssetDir, "theme.json"), []byte(pkgDoc), 0600))
	_, err = loadLocalTheme(missingAssetDir, "2.5.5")
	require.Error(t, err)

	// Invalid v3 schema fails with validation detail.
	invalidPath := filepath.Join(dir, "invalid.json")
	require.NoError(t, os.WriteFile(invalidPath, []byte(`{"SchemaVersion":3,"ThemeId":"bad","ThemeName":"Bad","Base":{"BackgroundColor":"#ffffff","TextColor":"#111111","AccentColor":"#222222"},"Effects":{"Default":{"Saturation":-1}}}`), 0600))
	_, err = loadLocalTheme(invalidPath, "2.5.5")
	require.Error(t, err)

	// Oversized JSON fails.
	bigPath := filepath.Join(dir, "big.json")
	bigFile, err := os.Create(bigPath)
	require.NoError(t, err)
	require.NoError(t, bigFile.Truncate(common.ThemeViewMaxBytes+10))
	require.NoError(t, bigFile.Close())
	_, err = loadLocalTheme(bigPath, "2.5.5")
	require.Error(t, err)

	// Unsupported extension, relative path, missing path.
	txtPath := filepath.Join(dir, "notes.txt")
	require.NoError(t, os.WriteFile(txtPath, []byte("{}"), 0600))
	for _, bad := range []string{"", "relative.json", txtPath, filepath.Join(dir, "missing.json")} {
		_, err = loadLocalTheme(bad, "2.5.5")
		require.Error(t, err, bad)
	}
}

func TestDeveloperAPIThemeInstallEndpoint(t *testing.T) {
	root := t.TempDir()
	var lastTheme common.Theme
	var lastApply bool
	token := strings.Repeat("a", 64)
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	require.NoError(t, err)
	addr := listener.Addr().String()

	s := &Service{token: token, queries: newQueryPool()}
	s.SetThemeInstaller(func(ctx context.Context, theme common.Theme, apply bool) error {
		if !util.IsHeadlessSession(util.GetContextSessionId(ctx)) {
			t.Error("theme install used a UI session")
		}
		lastTheme = theme
		lastApply = apply
		return nil
	})
	server := &http.Server{Addr: addr, Handler: s}
	s.server = server
	go func() { _ = server.Serve(listener) }()
	defer func() {
		_ = server.Close()
		s.queries.close()
	}()

	client := http.Client{Transport: &http.Transport{Proxy: nil}, Timeout: 3 * time.Second}
	defer client.CloseIdleConnections()

	call := func(key, host, origin, body string, status int) string {
		t.Helper()
		req, err := http.NewRequest("POST", "http://"+addr+"/api/v1/themes/install", strings.NewReader(body))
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
		return string(data)
	}

	validPath := filepath.Join(root, "valid.json")
	require.NoError(t, os.WriteFile(validPath, []byte(`{"SchemaVersion":3,"ThemeId":"ink","ThemeName":"Ink","Version":"1.0.0","Base":{"BackgroundColor":"#f0efe8","TextColor":"#252622","AccentColor":"#112233"}}`), 0600))
	invalidPath := filepath.Join(root, "invalid.json")
	require.NoError(t, os.WriteFile(invalidPath, []byte(`{"SchemaVersion":3,"ThemeId":"bad","ThemeName":"Bad","Base":{"BackgroundColor":"#ffffff","TextColor":"#111111","AccentColor":"#222222"},"Effects":{"Default":{"Saturation":-1}}}`), 0600))

	call("", addr, "", "{}", 401)
	call(token, "evil.example", "", "{}", 403)
	call(token, addr, "https://example.com", "{}", 403)
	call(token, addr, "", `{}`, 400)
	call(token, addr, "", `{"path":"relative.json"}`, 400)

	badResp := call(token, addr, "", fmt.Sprintf(`{"path":%q}`, invalidPath), 422)
	var errPayload struct {
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	require.NoError(t, json.Unmarshal([]byte(badResp), &errPayload))
	require.Equal(t, "installFailed", errPayload.Error.Code)
	require.NotEmpty(t, errPayload.Error.Message)

	// Default apply=true.
	okResp := call(token, addr, "", fmt.Sprintf(`{"path":%q}`, validPath), 200)
	var got InstallThemeResult
	require.NoError(t, json.Unmarshal([]byte(okResp), &got))
	require.Equal(t, InstallThemeResult{ThemeID: "ink", Name: "Ink", Version: "1.0.0", SchemaVersion: 3, Applied: true}, got)
	require.Equal(t, "ink", lastTheme.ThemeId)
	require.True(t, lastApply)

	// Explicit apply=false.
	okResp = call(token, addr, "", fmt.Sprintf(`{"path":%q,"apply":false}`, validPath), 200)
	require.NoError(t, json.Unmarshal([]byte(okResp), &got))
	require.False(t, got.Applied)
	require.False(t, lastApply)
}

// Exercise the normal authorization and parser without opening a socket.
// No installation callback is registered, even for successful requests.
func TestThemePreviewEndpoint(t *testing.T) {
	s := &Service{server: &http.Server{Addr: "127.0.0.1:9876"}, token: "test-preview", queries: newQueryPool()}
	defer s.queries.close()
	path := filepath.Join(t.TempDir(), "sample.json")
	const doc = `{"SchemaVersion":3,"ThemeId":"sample","ThemeName":"Sample","Base":{"BackgroundColor":"#ffffff","TextColor":"#000000","AccentColor":"#123456"}}`
	require.NoError(t, os.WriteFile(path, []byte(doc), 0600))
	calls := 0
	data := testPNGBytes(t)
	s.SetThemePreviewer(func(ctx context.Context, t common.Theme, o common.ThemePreviewOptions) (common.ThemePreviewResult, error) {
		calls++
		if t.ThemeId != "sample" || o.Seed != 42 || o.Width != 800 || o.Scale != 1.25 || o.State != common.PreviewSearching {
			return common.ThemePreviewResult{}, fmt.Errorf("bad preview options")
		}
		return common.ThemePreviewResult{PNG: data, Width: 2, Height: 2}, nil
	})
	call := func(params, token string) *httptest.ResponseRecorder {
		req := httptest.NewRequest("POST", "http://"+s.server.Addr+"/api/v1/themes/preview", strings.NewReader(fmt.Sprintf(`{"path":%q,"seed":42,"scale":1.25%s}`, path, params)))
		req.Header.Set("Authorization", "Bearer "+token)
		res := httptest.NewRecorder()
		s.ServeHTTP(res, req)
		return res
	}
	require.Equal(t, 401, call("", "wrong").Code)
	for _, invalid := range []string{`,"width":99999`, `,"timeMs":-1`, `,"state":"live"`, `,"apply":true`, `,"appearance":"auto"`} {
		require.Equal(t, 400, call(invalid, s.token).Code)
	}
	res := call("", s.token)
	require.Equal(t, 200, res.Code, res.Body.String())
	require.Equal(t, "image/png", res.Header().Get("Content-Type"))
	require.Equal(t, data, res.Body.Bytes())
	var got common.ThemePreviewResult
	require.NoError(t, json.Unmarshal(call(`,"diagnostics":true`, s.token).Body.Bytes(), &got))
	require.Equal(t, data, got.PNG)
	require.Equal(t, 2, calls)
	original, err := os.ReadFile(path)
	require.NoError(t, err)
	require.Equal(t, doc, string(original))
	require.NoError(t, os.WriteFile(path, []byte("{}"), 0600))
	require.Equal(t, 422, call("", s.token).Code)
}
