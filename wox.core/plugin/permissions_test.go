package plugin

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func sandboxedInstance(id string, network []string, capabilities ...PluginCapability) *Instance {
	return &Instance{Metadata: Metadata{
		Id: id, Runtime: string(PLUGIN_RUNTIME_WASM),
		Permissions: &MetadataPermissions{Network: network, Capabilities: capabilities},
	}}
}

func TestValidatePermissionsRejectsBroadPatterns(t *testing.T) {
	for _, pattern := range []string{"*", "*.*", "*.com", "", "https://example.com", "example.com/path", "ex*mple.com", "example.com:0", "example.com:99999", ".example.com", "user@example.com"} {
		metadata := Metadata{Permissions: &MetadataPermissions{Network: []string{pattern}}}
		assert.Error(t, metadata.ValidatePermissions(), pattern)
	}
	for _, pattern := range []string{"api.gallery.example", "*.gallery.example", "localhost:8080", "*.example.co.uk:443", " API.Example.com "} {
		metadata := Metadata{Permissions: &MetadataPermissions{Network: []string{pattern}}}
		assert.NoError(t, metadata.ValidatePermissions(), pattern)
	}
	// Unknown capabilities must not break manifests written for newer Wox versions.
	future := Metadata{Permissions: &MetadataPermissions{Capabilities: []PluginCapability{"teleport"}}}
	assert.NoError(t, future.ValidatePermissions())
	assert.Error(t, (&Metadata{Permissions: &MetadataPermissions{Capabilities: []PluginCapability{" "}}}).ValidatePermissions())
}

func TestCanAccessNetworkURLAllowlist(t *testing.T) {
	instance := sandboxedInstance("p", []string{"api.gallery.example", "*.images.example.com", "localhost:8080"})
	allowed := []string{
		"https://api.gallery.example/search", "https://API.gallery.example./x", "https://a.images.example.com/x",
		"https://a.b.images.example.com/x", "http://localhost:8080/x",
	}
	for _, target := range allowed {
		assert.NoError(t, instance.CanAccessNetworkURL(target), target)
	}
	denied := []string{
		"https://gallery.example/", "https://evilapi.gallery.example.evil.com/", "https://images.example.com/",
		"https://evilimages.example.com/", "http://localhost:9090/", "ftp://api.gallery.example/", "file:///etc/passwd",
		"https://api.gallery.example@evil.com/", "not a url", "",
	}
	for _, target := range denied {
		assert.Error(t, instance.CanAccessNetworkURL(target), target)
	}

	// Sandboxed plugins are denied by default; legacy plugins stay open until they declare a list.
	assert.Error(t, sandboxedInstance("p", nil).CanAccessNetworkURL("https://example.com"))
	legacy := &Instance{Metadata: Metadata{Runtime: string(PLUGIN_RUNTIME_PYTHON)}}
	assert.NoError(t, legacy.CanAccessNetworkURL("https://example.com"))
	legacy.Metadata.Permissions = &MetadataPermissions{Network: []string{"example.com"}}
	assert.Error(t, legacy.CanAccessNetworkURL("https://other.com"))
	assert.NoError(t, (&Instance{IsSystemPlugin: true, Metadata: Metadata{Runtime: string(PLUGIN_RUNTIME_GO)}}).CanAccessNetworkURL("https://any.com"))
}

func TestHasCapability(t *testing.T) {
	assert.False(t, sandboxedInstance("p", nil).HasCapability(PluginCapabilityClipboardWrite))
	assert.False(t, sandboxedInstance("p", nil, PluginCapability("clipboard")).HasCapability(PluginCapabilityClipboardWrite))
	assert.True(t, sandboxedInstance("p", nil, PluginCapabilityClipboardWrite).HasCapability(PluginCapabilityClipboardWrite))
	assert.False(t, sandboxedInstance("p", nil, PluginCapabilityClipboardWrite).HasCapability(PluginCapabilityScreenshot))
	assert.True(t, (&Instance{Metadata: Metadata{Runtime: string(PLUGIN_RUNTIME_NODEJS)}}).HasCapability(PluginCapabilityScreenshot))
	withFeature := sandboxedInstance("p", nil)
	withFeature.Metadata.Features = []MetadataFeature{{Name: MetadataFeatureAI}}
	assert.True(t, withFeature.HasCapability(PluginCapabilityAI))
}

func TestSandboxedAPIEnforcesCapabilities(t *testing.T) {
	api := NewAPI(sandboxedInstance("p", nil))
	paste := api.Paste(t.Context(), PasteOption{Type: CopyTypePlainText, Text: "test"})
	assert.False(t, paste.Success)
	assert.Equal(t, "permission denied: clipboard_write capability not declared", paste.ErrMsg)
	assert.Contains(t, api.Screenshot(context.Background(), ScreenshotOption{}).ErrMsg, "permission denied")
	assert.Empty(t, api.GetCacheFolder(context.Background()))
	assert.False(t, api.GetDataFolder(context.Background(), GetDataFolderOption{}).Success)
	assert.Contains(t, api.CreateWindow(context.Background(), CreateWindowOption{}).ErrMsg, "permission denied")
	assert.NotNil(t, api.ListPluginTools(context.Background(), ListPluginToolsOption{}).Error)
	assert.NotNil(t, api.InvokePluginTool(context.Background(), InvokePluginToolOption{}).Error)
	assert.Equal(t, "denied", string(api.GetOSPermissionStatus(context.Background(), OSPermissionOption{}).Status))
}

func newFetchAPI(t *testing.T, patterns ...string) (API, *Instance) {
	t.Helper()
	initSingleFileTestLocation(t)
	instance := sandboxedInstance("fetch-test-plugin", patterns)
	return NewAPI(instance), instance
}

func hostPort(t *testing.T, server *httptest.Server) string {
	t.Helper()
	parsed, err := url.Parse(server.URL)
	require.NoError(t, err)
	return parsed.Host
}

func TestHttpFetchAllowedAndDenied(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Echo", r.Header.Get("X-Test"))
		fmt.Fprintf(w, "%s:%s", r.Method, r.URL.Path)
	}))
	defer server.Close()
	api, _ := newFetchAPI(t, hostPort(t, server))

	ok := api.HttpFetch(context.Background(), HttpFetchOption{URL: server.URL + "/hello", Headers: map[string]string{"X-Test": "v"}})
	require.True(t, ok.Success, ok.ErrMsg+" "+string(ok.ErrCode))
	assert.Equal(t, 200, ok.StatusCode)
	assert.Equal(t, "GET:/hello", ok.Body)
	assert.Equal(t, "v", ok.Headers["X-Echo"])

	binary := api.HttpFetch(context.Background(), HttpFetchOption{URL: server.URL + "/b", Method: "post", ResponseBinary: true})
	assert.Equal(t, "POST:/b", string(mustDecode(t, binary.BodyBase64)))
	assert.Empty(t, binary.Body)

	denied := api.HttpFetch(context.Background(), HttpFetchOption{URL: "http://example.invalid/"})
	assert.False(t, denied.Success)
	assert.Equal(t, HttpFetchErrorPermissionDenied, denied.ErrCode)
	assert.Equal(t, HttpFetchErrorInvalidURL, api.HttpFetch(context.Background(), HttpFetchOption{URL: "ftp://x/"}).ErrCode)
	assert.Equal(t, HttpFetchErrorInvalidOption, api.HttpFetch(context.Background(), HttpFetchOption{URL: server.URL, BodyBase64: "***"}).ErrCode)
}

func mustDecode(t *testing.T, value string) []byte {
	t.Helper()
	data, err := base64.StdEncoding.DecodeString(value)
	require.NoError(t, err)
	return data
}

func TestHttpFetchRedirectIsCheckedPerHop(t *testing.T) {
	secret := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, "secret") }))
	defer secret.Close()
	secretURL := "http://localhost:" + strings.Split(hostPort(t, secret), ":")[1] + "/"
	redirector := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, secretURL, http.StatusFound)
	}))
	defer redirector.Close()
	api, _ := newFetchAPI(t, hostPort(t, redirector))

	result := api.HttpFetch(context.Background(), HttpFetchOption{URL: redirector.URL})
	assert.False(t, result.Success)
	assert.Equal(t, HttpFetchErrorPermissionDenied, result.ErrCode)
	assert.NotContains(t, result.Body, "secret")

	// Without following redirects the caller sees the 302 itself.
	manual := false
	raw := api.HttpFetch(context.Background(), HttpFetchOption{URL: redirector.URL, FollowRedirects: &manual})
	require.True(t, raw.Success, raw.ErrMsg)
	assert.Equal(t, http.StatusFound, raw.StatusCode)
}

func TestHttpFetchLimitsTimeoutAndCancel(t *testing.T) {
	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/slow" {
			select {
			case <-release:
			case <-r.Context().Done():
			}
			return
		}
		fmt.Fprint(w, strings.Repeat("x", 2048))
	}))
	defer server.Close()
	defer close(release)
	api, _ := newFetchAPI(t, hostPort(t, server))

	large := api.HttpFetch(context.Background(), HttpFetchOption{URL: server.URL, MaxResponseBytes: 100})
	assert.Equal(t, HttpFetchErrorResponseTooLarge, large.ErrCode)

	timeout := api.HttpFetch(context.Background(), HttpFetchOption{URL: server.URL + "/slow", TimeoutMs: 100})
	assert.Equal(t, HttpFetchErrorTimeout, timeout.ErrCode)

	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(50*time.Millisecond, cancel)
	start := time.Now()
	canceled := api.HttpFetch(ctx, HttpFetchOption{URL: server.URL + "/slow", TimeoutMs: 30000})
	assert.Equal(t, HttpFetchErrorCanceled, canceled.ErrCode)
	assert.Less(t, time.Since(start), 2*time.Second)
}

func TestHttpFetchSaveToCacheIsFlatAndAtomic(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/missing" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write([]byte("\x89PNG-data"))
	}))
	defer server.Close()
	api, instance := newFetchAPI(t, hostPort(t, server))

	result := api.HttpFetch(context.Background(), HttpFetchOption{URL: server.URL + "/a.png", SaveToCache: true, CacheKey: "../../escape"})
	require.True(t, result.Success, result.ErrMsg)
	assert.Empty(t, result.Body)
	assert.Equal(t, ".png", filepath.Ext(result.CachedFilePath))
	cacheDir := filepath.Dir(result.CachedFilePath)
	assert.Equal(t, instance.Metadata.Id, filepath.Base(cacheDir))
	data, err := os.ReadFile(result.CachedFilePath)
	require.NoError(t, err)
	assert.Equal(t, "\x89PNG-data", string(data))

	// The same key resolves to the same file and no temp files linger.
	again := api.HttpFetch(context.Background(), HttpFetchOption{URL: server.URL + "/other.png", SaveToCache: true, CacheKey: "../../escape"})
	assert.Equal(t, result.CachedFilePath, again.CachedFilePath)
	entries, err := os.ReadDir(cacheDir)
	require.NoError(t, err)
	assert.Len(t, entries, 1)

	// Error statuses are reported but never cached.
	missing := api.HttpFetch(context.Background(), HttpFetchOption{URL: server.URL + "/missing", SaveToCache: true})
	assert.True(t, missing.Success)
	assert.Equal(t, 404, missing.StatusCode)
	assert.Empty(t, missing.CachedFilePath)
}

func TestHttpFetchBatchKeepsOrderAndIsolatesFailures(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/0" {
			time.Sleep(80 * time.Millisecond)
		}
		fmt.Fprint(w, r.URL.Path)
	}))
	defer server.Close()
	api, _ := newFetchAPI(t, hostPort(t, server))

	requests := []HttpFetchOption{{URL: server.URL + "/0"}, {URL: "http://denied.invalid/"}, {URL: server.URL + "/2"}, {URL: server.URL + "/3"}}
	result := api.HttpFetchBatch(context.Background(), HttpFetchBatchOption{Requests: requests, MaxConcurrency: 2})
	require.Len(t, result.Results, 4)
	assert.Equal(t, "/0", result.Results[0].Body)
	assert.Equal(t, HttpFetchErrorPermissionDenied, result.Results[1].ErrCode)
	assert.Equal(t, "/2", result.Results[2].Body)
	assert.Equal(t, "/3", result.Results[3].Body)
	assert.Empty(t, api.HttpFetchBatch(context.Background(), HttpFetchBatchOption{}).Results)
}

func TestOpenURLCapability(t *testing.T) {
	initSingleFileTestLocation(t)
	ctx := context.Background()

	// Without capability -> denied
	denied := NewAPI(sandboxedInstance("open-url-test", nil))
	assert.Contains(t, denied.OpenURL(ctx, OpenURLOption{URL: "https://gallery.example"}).ErrMsg, "permission denied")

	// With open_url -> blocks non-http(s)/mailto schemes and empty mailto
	openAPI := NewAPI(sandboxedInstance("open-url-test", nil, PluginCapabilityOpenURL))
	assert.Contains(t, openAPI.OpenURL(ctx, OpenURLOption{URL: "file:///etc/passwd"}).ErrMsg, "invalid url")
	assert.Contains(t, openAPI.OpenURL(ctx, OpenURLOption{URL: "javascript:alert(1)"}).ErrMsg, "invalid url")
	assert.Contains(t, openAPI.OpenURL(ctx, OpenURLOption{URL: "mailto:"}).ErrMsg, "invalid url")
	assert.Contains(t, openAPI.OpenURL(ctx, OpenURLOption{URL: "notebook://open?vault=notes"}).ErrMsg, "permission denied")

	// With URLSchemes: ["notebook"] -> allows notebook scheme check, still blocks dangerous or undeclared schemes
	notebookInst := sandboxedInstance("open-url-notebook", nil, PluginCapabilityOpenURL)
	notebookInst.Metadata.Permissions.URLSchemes = []string{"notebook"}
	assert.True(t, notebookInst.CanOpenCustomURLScheme("notebook"))
	assert.True(t, notebookInst.CanOpenCustomURLScheme("NOTEBOOK"))
	assert.False(t, notebookInst.CanOpenCustomURLScheme("notion"))
	assert.False(t, notebookInst.CanOpenCustomURLScheme("file"))
	notebookAPI := NewAPI(notebookInst)
	assert.Contains(t, notebookAPI.OpenURL(ctx, OpenURLOption{URL: "notion://page"}).ErrMsg, "permission denied")
	assert.Contains(t, notebookAPI.OpenURL(ctx, OpenURLOption{URL: "notebook://"}).ErrMsg, "invalid url")
}

func TestValidatePermissionsURLSchemes(t *testing.T) {
	valid := Metadata{
		Permissions: &MetadataPermissions{
			URLSchemes:   []string{"notebook", "x-callback-url"},
			Capabilities: []PluginCapability{PluginCapabilityOpenURL},
		},
	}
	require.NoError(t, valid.ValidatePermissions())

	for _, bad := range []string{"file", "javascript", "ms-msdt", "http", "https", "mailto", "bad scheme", "1abc", ""} {
		m := Metadata{Permissions: &MetadataPermissions{URLSchemes: []string{bad}}}
		assert.Errorf(t, m.ValidatePermissions(), "expected %q to be rejected", bad)
	}
}

func TestAddedPermissionsTracksURLSchemesAndCustomFilesystem(t *testing.T) {
	prev := MetadataPermissions{URLSchemes: []string{"notebook"}}
	next := MetadataPermissions{
		AllowCustomFilesystem: true,
		URLSchemes:            []string{"NOTEBOOK", "notion"},
	}
	added := addedPermissions(prev, next)
	assert.True(t, added.AllowCustomFilesystem)
	assert.Equal(t, []string{"notion"}, added.URLSchemes)
}

func TestHttpFetchBatchBoundsRequestsAndRetainedBytes(t *testing.T) {
	data := strings.Repeat("z", 1<<20)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, data) }))
	defer server.Close()
	api, _ := newFetchAPI(t, hostPort(t, server))
	oversized := HttpFetchBatchOption{Requests: make([]HttpFetchOption, httpFetchMaxBatchRequests+1)}
	encoded, err := json.Marshal(oversized)
	require.NoError(t, err)
	var decoded HttpFetchBatchOption
	require.Error(t, json.Unmarshal(encoded, &decoded))
	require.False(t, api.HttpFetchBatch(t.Context(), oversized).Success)
	requests := make([]HttpFetchOption, 18)
	for i := range requests {
		requests[i] = HttpFetchOption{URL: server.URL, ResponseBinary: true}
	}
	batch := api.HttpFetchBatch(t.Context(), HttpFetchBatchOption{Requests: requests})
	require.Len(t, batch.Results, len(requests))
	var retained, failed int
	for _, res := range batch.Results {
		if res.Success {
			retained += len(res.BodyBase64)
		} else {
			require.Equal(t, HttpFetchErrorResponseTooLarge, res.ErrCode)
			failed++
		}
	}
	require.Positive(t, failed)
	require.Positive(t, retained)
	require.LessOrEqual(t, retained, httpFetchBatchBudgetBytes)
}

func TestValidateFilesystemWritePermissionsAndUpgradeReview(t *testing.T) {
	validMeta := Metadata{
		Runtime: string(PLUGIN_RUNTIME_WASM),
		Permissions: &MetadataPermissions{
			AllowCustomFilesystem: true,
			WriteExtensions:       []string{" .MD ", ".canvas", ".md"},
			Capabilities:          []PluginCapability{PluginCapabilityFilesystemRead, PluginCapabilityFilesystemWrite},
		},
	}
	require.NoError(t, validMeta.ValidatePermissions())

	inst := &Instance{Metadata: validMeta}
	assert.Equal(t, []string{".canvas", ".md"}, inst.NormalizedWriteExtensions())
	assert.NoError(t, inst.AllowsWriteExtension("note.MD"))
	assert.Error(t, inst.AllowsWriteExtension("note.txt"))
	assert.Error(t, inst.AllowsWriteExtension("run.sh"))

	invalidCases := []struct {
		name string
		perm *MetadataPermissions
	}{
		{
			name: "missing filesystem_read",
			perm: &MetadataPermissions{
				AllowCustomFilesystem: true,
				WriteExtensions:       []string{".md"},
				Capabilities:          []PluginCapability{PluginCapabilityFilesystemWrite},
			},
		},
		{
			name: "missing AllowCustomFilesystem",
			perm: &MetadataPermissions{
				WriteExtensions: []string{".md"},
				Capabilities:    []PluginCapability{PluginCapabilityFilesystemRead, PluginCapabilityFilesystemWrite},
			},
		},
		{
			name: "empty WriteExtensions",
			perm: &MetadataPermissions{
				AllowCustomFilesystem: true,
				Capabilities:          []PluginCapability{PluginCapabilityFilesystemRead, PluginCapabilityFilesystemWrite},
			},
		},
		{
			name: "WriteExtensions without filesystem_write",
			perm: &MetadataPermissions{
				AllowCustomFilesystem: true,
				WriteExtensions:       []string{".md"},
				Capabilities:          []PluginCapability{PluginCapabilityFilesystemRead},
			},
		},
		{
			name: "wildcard extension",
			perm: &MetadataPermissions{
				AllowCustomFilesystem: true,
				WriteExtensions:       []string{".*"},
				Capabilities:          []PluginCapability{PluginCapabilityFilesystemRead, PluginCapabilityFilesystemWrite},
			},
		},
		{
			name: "blocked script extension",
			perm: &MetadataPermissions{
				AllowCustomFilesystem: true,
				WriteExtensions:       []string{".sh"},
				Capabilities:          []PluginCapability{PluginCapabilityFilesystemRead, PluginCapabilityFilesystemWrite},
			},
		},
		{
			name: "blocked plist extension",
			perm: &MetadataPermissions{
				AllowCustomFilesystem: true,
				WriteExtensions:       []string{".plist"},
				Capabilities:          []PluginCapability{PluginCapabilityFilesystemRead, PluginCapabilityFilesystemWrite},
			},
		},
	}
	for _, tc := range invalidCases {
		t.Run(tc.name, func(t *testing.T) {
			m := Metadata{Permissions: tc.perm}
			require.Error(t, m.ValidatePermissions())
		})
	}

	// Upgrade review rules: adding extension triggers review; case/order/narrowing/removal do not.
	prev := MetadataPermissions{
		AllowCustomFilesystem: true,
		WriteExtensions:       []string{".md", ".canvas"},
		Capabilities:          []PluginCapability{PluginCapabilityFilesystemRead, PluginCapabilityFilesystemWrite},
	}
	sameCaseOrder := MetadataPermissions{
		AllowCustomFilesystem: true,
		WriteExtensions:       []string{".CANVAS", ".MD"},
		Capabilities:          []PluginCapability{PluginCapabilityFilesystemRead, PluginCapabilityFilesystemWrite},
	}
	assert.True(t, addedPermissions(prev, sameCaseOrder).empty())

	narrowed := MetadataPermissions{
		AllowCustomFilesystem: true,
		WriteExtensions:       []string{".md"},
		Capabilities:          []PluginCapability{PluginCapabilityFilesystemRead, PluginCapabilityFilesystemWrite},
	}
	assert.True(t, addedPermissions(prev, narrowed).empty())

	expanded := MetadataPermissions{
		AllowCustomFilesystem: true,
		WriteExtensions:       []string{".md", ".canvas", ".txt"},
		Capabilities:          []PluginCapability{PluginCapabilityFilesystemRead, PluginCapabilityFilesystemWrite},
	}
	added := addedPermissions(prev, expanded)
	assert.False(t, added.empty())
	assert.Equal(t, []string{".txt"}, added.WriteExtensions)
}
