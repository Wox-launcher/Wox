package plugin

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"testing"

	"wox/database"
	"wox/setting"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func openNetworkPermissionTestStore(t *testing.T) *setting.WoxSettingStore {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "grants.db")), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { _ = sqlDB.Close() })
	require.NoError(t, db.AutoMigrate(&database.WoxSetting{}))
	return setting.NewWoxSettingStore(db)
}

func TestNormalizeNetworkGrantHost(t *testing.T) {
	host, err := NormalizeNetworkGrantHost("  RSSHub.APP ")
	require.NoError(t, err)
	assert.Equal(t, "rsshub.app", host)

	hostPort, err := NormalizeNetworkGrantHost("Example.com:8443")
	require.NoError(t, err)
	assert.Equal(t, "example.com:8443", hostPort)

	ipHost, err := NormalizeNetworkGrantHost("127.0.0.1:8080")
	require.NoError(t, err)
	assert.Equal(t, "127.0.0.1:8080", ipHost)

	for _, bad := range []string{"", "*", "*.example.com", "https://example.com", "example.com/feed"} {
		_, err := NormalizeNetworkGrantHost(bad)
		assert.Error(t, err, bad)
	}
}

func TestRequestListRevokeNetworkPermissions(t *testing.T) {
	store := openNetworkPermissionTestStore(t)
	inst := &Instance{
		Metadata: Metadata{
			Id:      "rss-reader-test",
			Name:    "RSS Reader",
			Runtime: string(PLUGIN_RUNTIME_WASM),
			Permissions: &MetadataPermissions{
				Network:            []string{"api.static.example"},
				AllowCustomNetwork: true,
			},
		},
		networkGrantsStore: store,
	}
	api := NewAPI(inst).(*APIImpl)
	inst.API = api

	// Without presenter, interactive request fails cleanly.
	SetNetworkPermissionReviewPresenter(nil)
	noPresenter := api.RequestNetworkPermission(WithPermissionInteraction(t.Context(), true), NetworkPermissionRequestOption{
		Hosts:  []string{"blog.example.com"},
		Reason: "Fetch feed",
	})
	assert.False(t, noPresenter.Success)
	assert.Equal(t, []string{"blog.example.com"}, noPresenter.DeniedHosts)

	var seenReq NetworkPermissionReviewRequest
	presenterCalls := 0
	SetNetworkPermissionReviewPresenter(func(_ context.Context, req NetworkPermissionReviewRequest) ([]bool, error) {
		presenterCalls++
		seenReq = req
		// Approve first, deny second.
		choices := make([]bool, len(req.Hosts))
		if len(choices) > 0 {
			choices[0] = true
		}
		return choices, nil
	})
	defer SetNetworkPermissionReviewPresenter(nil)

	// Background scheduled context must never trigger a prompt.
	bgRes := api.RequestNetworkPermission(WithBackgroundSchedule(context.Background()), NetworkPermissionRequestOption{
		Hosts: []string{"blog.example.com"},
	})
	assert.False(t, bgRes.Success)
	assert.Zero(t, presenterCalls)
	assert.Equal(t, []string{"blog.example.com"}, bgRes.DeniedHosts)

	// Interactive request prompts only for hosts not in manifest/ledger.
	require.False(t, api.RequestNetworkPermission(t.Context(), NetworkPermissionRequestOption{Hosts: []string{"blog.example.com"}}).Success)
	require.Zero(t, presenterCalls)
	res := api.RequestNetworkPermission(WithPermissionInteraction(t.Context(), true), NetworkPermissionRequestOption{
		Hosts:  []string{"api.static.example", "Blog.Example.com", "denied.example.com"},
		Reason: "Subscribe to feeds",
	})
	require.True(t, res.Success)
	assert.Equal(t, 1, presenterCalls)
	assert.Equal(t, []string{"blog.example.com", "denied.example.com"}, seenReq.Hosts)
	assert.Equal(t, []string{"api.static.example", "blog.example.com"}, res.GrantedHosts)
	assert.Equal(t, []string{"denied.example.com"}, res.DeniedHosts)

	// Re-requesting already-granted host does not re-prompt.
	again := api.RequestNetworkPermission(context.Background(), NetworkPermissionRequestOption{
		Hosts: []string{"blog.example.com"},
	})
	require.True(t, again.Success)
	assert.Equal(t, 1, presenterCalls)
	assert.NoError(t, inst.CanAccessNetworkURL("https://blog.example.com/rss.xml"))
	assert.Error(t, inst.CanAccessNetworkURL("https://denied.example.com/rss.xml"))

	listed := api.ListNetworkPermissions(context.Background(), ListNetworkPermissionsOption{})
	require.True(t, listed.Success)
	assert.Equal(t, []string{"api.static.example"}, listed.ManifestHosts)
	assert.Equal(t, []string{"blog.example.com"}, listed.GrantedHosts)

	// Fresh instance reading the same store observes persisted grants.
	reloaded := &Instance{
		Metadata:           inst.Metadata,
		networkGrantsStore: store,
	}
	assert.Equal(t, []string{"blog.example.com"}, reloaded.GrantedNetworkHosts())
	assert.NoError(t, reloaded.CanAccessNetworkURL("https://blog.example.com/atom.xml"))

	revoked := api.RevokeNetworkPermission(context.Background(), RevokeNetworkPermissionOption{
		Hosts: []string{"blog.example.com"},
	})
	require.True(t, revoked.Success)
	assert.Empty(t, revoked.GrantedHosts)
	assert.Error(t, inst.CanAccessNetworkURL("https://blog.example.com/rss.xml"))
}

func TestRequestNetworkPermissionDeniedWithoutAllowCustomNetwork(t *testing.T) {
	inst := sandboxedInstance("strict-plugin", []string{"api.example.com"})
	api := NewAPI(inst).(*APIImpl)
	res := api.RequestNetworkPermission(context.Background(), NetworkPermissionRequestOption{
		Hosts: []string{"other.example.com"},
	})
	assert.False(t, res.Success)
	assert.Contains(t, res.ErrMsg, "AllowCustomNetwork")
}

func TestHttpFetchSetsBlockedHostOnDenialAndRedirect(t *testing.T) {
	targetServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("secret"))
	}))
	defer targetServer.Close()
	targetURL, err := url.Parse(targetServer.URL)
	require.NoError(t, err)

	var redirectServer *httptest.Server
	redirectServer = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, targetServer.URL+"/redirected", http.StatusFound)
	}))
	defer redirectServer.Close()
	redirectURL, err := url.Parse(redirectServer.URL)
	require.NoError(t, err)

	inst := &Instance{
		Metadata: Metadata{
			Id:      "fetch-block-test",
			Runtime: string(PLUGIN_RUNTIME_WASM),
			Permissions: &MetadataPermissions{
				Network:            []string{redirectURL.Host},
				AllowCustomNetwork: true,
			},
		},
		networkGrantsStore: openNetworkPermissionTestStore(t),
	}
	api := NewAPI(inst).(*APIImpl)

	direct := api.HttpFetch(context.Background(), HttpFetchOption{URL: "https://blocked.example.com:8443/feed.xml"})
	assert.Equal(t, HttpFetchErrorPermissionDenied, direct.ErrCode)
	assert.Equal(t, "blocked.example.com:8443", direct.BlockedHost)

	redirect := api.HttpFetch(context.Background(), HttpFetchOption{URL: redirectServer.URL})
	assert.Equal(t, HttpFetchErrorPermissionDenied, redirect.ErrCode)
	assert.Equal(t, targetURL.Host, redirect.BlockedHost)
}
