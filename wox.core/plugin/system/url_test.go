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

// Exercise the actual query so suffix validation and the browser target are both covered.
func TestUrlPlugin_Query(t *testing.T) {
	p := &UrlPlugin{}
	for input, target := range map[string]string{
		"https://www.example.com":        "https://www.example.com",
		"example.com":                    "https://example.com",
		" example.technology:8080/docs ": "https://example.technology:8080/docs",
		"http://example.corporate/wiki":  "http://example.corporate/wiki",
		"192.168.1.10":                   "https://192.168.1.10",
		"http://192.168.1.10":            "http://192.168.1.10",
		"https://192.168.1.10":           "https://192.168.1.10",
		"http://192.168.1.10:8080":       "http://192.168.1.10:8080",
		"http://192.168.1.10:8080/path":  "http://192.168.1.10:8080/path",
		"10.0.0.1":                       "https://10.0.0.1",
		"255.255.255.255":                "https://255.255.255.255",
		"http://example":                 "",
		"http://.example.com":            "",
		"report.markdown":                "",
	} {
		results := p.Query(context.Background(), plugin.Query{Search: input}).Results
		if target == "" {
			assert.Empty(t, results, input)
			continue
		}
		require.Len(t, results, 1, input)
		assert.Equal(t, target, results[0].IdentityKey, input)
		require.Equal(t, []plugin.QueryResultPayload{{Type: plugin.ResultPayloadURL, URL: target}}, results[0].Payloads)
		restored, err := p.RestoreQueryResult(context.Background(), plugin.RestoreQueryResultRequest{Data: results[0].Restore.Data})
		require.NoError(t, err)
		require.Equal(t, results[0].Payloads, restored.Payloads)
		require.NotEmpty(t, results[0].Actions, input)
		assert.Equal(t, "i18n:plugin_url_open", results[0].Actions[0].Name, input)
	}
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
	require.Equal(t, []plugin.QueryResultPayload{{Type: plugin.ResultPayloadURL, URL: history[0].Url, Title: "One"}}, restored.Payloads)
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
