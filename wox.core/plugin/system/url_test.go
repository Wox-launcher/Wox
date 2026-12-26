package system

import (
	"context"
	"crypto/md5"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path"
	"path/filepath"
	"testing"

	"wox/common"
	"wox/plugin"
	"wox/util"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestUrlPlugin_Query(t *testing.T) {
	urlPlugin := &UrlPlugin{}
	reg := urlPlugin.getReg()

	assert.Greater(t, len(reg.FindStringIndex("https://www.google.com")), 0)
	assert.Greater(t, len(reg.FindStringIndex("bilibili.com")), 0)

	// IP address URLs
	assert.Greater(t, len(reg.FindStringIndex("192.168.1.10")), 0)
	assert.Greater(t, len(reg.FindStringIndex("http://192.168.1.10")), 0)
	assert.Greater(t, len(reg.FindStringIndex("https://192.168.1.10")), 0)
	assert.Greater(t, len(reg.FindStringIndex("http://192.168.1.10:8080")), 0)
	assert.Greater(t, len(reg.FindStringIndex("http://192.168.1.10:8080/path")), 0)
	assert.Greater(t, len(reg.FindStringIndex("10.0.0.1")), 0)
	assert.Greater(t, len(reg.FindStringIndex("255.255.255.255")), 0)

	// some invalid urls
	assert.Equal(t, 0, len(reg.FindStringIndex("http://google")))
	assert.Equal(t, 0, len(reg.FindStringIndex("http://.google.com")))
}

func TestUrlPlugin_GetRecentUrlIconUsesDefaultForMissingCache(t *testing.T) {
	urlPlugin := &UrlPlugin{}
	history := UrlHistory{
		Url: "https://missing-icon-test.invalid",
		Icon: common.WoxImage{
			ImageType: common.WoxImageTypeAbsolutePath,
			ImageData: filepath.Join(t.TempDir(), "missing.png"),
		},
	}

	icon := urlPlugin.getRecentUrlIcon(context.Background(), history)

	assert.Equal(t, urlIcon, icon)
}

type urlHistoryTestAPI struct {
	plugin.API
	value string
}

func (a *urlHistoryTestAPI) GetSetting(context.Context, string) string { return a.value }
func (a *urlHistoryTestAPI) SaveSetting(_ context.Context, _ string, value string, _ bool) {
	a.value = value
}

// Exercise a real cache hit and a foreign path that happens to exist on this device.
func TestUrlPlugin_HistoryUsesOnlyLocalCachePaths(t *testing.T) {
	t.Setenv(util.TestWoxDataDirEnv, t.TempDir())
	t.Setenv(util.TestUserDataDirEnv, t.TempDir())
	require.NoError(t, util.GetLocation().Init())
	ctx := context.Background()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("<title>Local</title>"))
	}))
	defer server.Close()
	cache := path.Join(util.GetLocation().GetImageCacheDirectory(), fmt.Sprintf("website_icon_%x", md5.Sum([]byte(server.URL))))
	foreign := filepath.Join(t.TempDir(), "foreign.png")
	require.NoError(t, os.WriteFile(foreign, []byte("other"), 0600))
	saved := common.NewWoxImageAbsolutePath(foreign)
	embedded := common.NewWoxImageBase64("embedded")
	history := []UrlHistory{{Url: server.URL + "/one", Title: "One", Icon: saved}, {Url: server.URL + "/two", Title: "Two", Icon: embedded}}
	raw, err := json.Marshal(history)
	require.NoError(t, err)
	api := &urlHistoryTestAPI{value: string(raw)}
	p := UrlPlugin{api: api}
	p.recentUrls = p.loadRecentUrls(ctx)
	require.Equal(t, string(raw), api.value)
	require.Equal(t, urlIcon, p.getRecentUrlIcon(ctx, history[0]))
	require.Equal(t, embedded, p.getRecentUrlIcon(ctx, history[1]))

	request := plugin.RestoreQueryResultRequest{Data: common.ContextData{"url": history[0].Url, "type": "history"}, Icon: saved}
	restored, err := p.RestoreQueryResult(ctx, request)
	require.NoError(t, err)
	require.Equal(t, urlIcon, restored.Icon)
	for _, ext := range []string{".png", ".svg"} {
		require.NoError(t, os.WriteFile(cache+ext, []byte("local"), 0600))
		resp := p.Query(ctx, plugin.Query{Search: "127"})
		require.Len(t, resp.Results, 2)
		for _, row := range resp.Results {
			require.Equal(t, common.NewWoxImageAbsolutePath(cache+ext), row.Icon)
		}
		restored, err = p.RestoreQueryResult(ctx, request)
		require.NoError(t, err)
		require.Equal(t, common.NewWoxImageAbsolutePath(cache+ext), restored.Icon)
	}

	p.saveRecentUrl(ctx, server.URL+"/three")
	require.NotContains(t, api.value, "absolute")
	require.NotContains(t, api.value, cache)
	p.removeRecentUrl(ctx, history[0].Url)
	var persisted []UrlHistory
	require.NoError(t, json.Unmarshal([]byte(api.value), &persisted))
	require.Equal(t, []UrlHistory{{Url: server.URL + "/three", Title: "Local"}, history[1]}, persisted)
}
