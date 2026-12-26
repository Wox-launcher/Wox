package wasm

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"wox/common/widget"
	"wox/plugin"
)

// Count individual data requests inside the guest's HTTP batches without using the network.
type stockRefreshAPI struct {
	*plugin.APIImpl
	quotes, series int
}

func (*stockRefreshAPI) GetTranslation(_ context.Context, key string) string                     { return key }
func (*stockRefreshAPI) Log(context.Context, plugin.LogLevel, string)                            {}
func (*stockRefreshAPI) OnSettingChanged(context.Context, func(context.Context, string, string)) {}
func (*stockRefreshAPI) GetSetting(_ context.Context, key string) string {
	if key == "watchlist" {
		return `[{"market":"crypto","code":"BTC"}]`
	}
	return ""
}

// The quote, chart history and intraday series are three independent inputs.
func (a *stockRefreshAPI) HttpFetchBatch(_ context.Context, option plugin.HttpFetchBatchOption) plugin.HttpFetchBatchResult {
	result := plugin.HttpFetchBatchResult{Success: true}
	for _, req := range option.Requests {
		var body string
		if strings.Contains(req.URL, "/ticker/24hr") {
			a.quotes++
			body = `{"symbol":"BTCUSDT","lastPrice":"100","priceChangePercent":"1"}`
		} else {
			a.series++
			body = `{"chart":{"result":[{"timestamp":[1,2],"indicators":{"quote":[{"close":[95,99]}]},"meta":{"regularMarketPrice":100,"previousClose":95}}]}}`
		}
		result.Results = append(result.Results, plugin.HttpFetchResult{Success: true, StatusCode: 200, Body: body})
	}
	return result
}

// Exercise the real Stock pilot when its sibling checkout has been built.
func TestWasmStockUnifiedRefresh(t *testing.T) {
	initTestWoxDirs(t)
	root := filepath.Join("..", "..", "..", "..", "..", "Wox.Plugin.Stock")
	manifest, err := os.ReadFile(filepath.Join(root, "plugin.json"))
	if os.IsNotExist(err) {
		t.Skip("Stock checkout unavailable")
	}
	require.NoError(t, err)
	var meta plugin.Metadata
	require.NoError(t, json.Unmarshal(manifest, &meta))
	if !meta.IsSupportFeature(plugin.MetadataFeatureUnifiedRefresh) {
		t.Skip("Stock predates unified refresh")
	}
	require.NoError(t, meta.ValidateLifecycle())
	require.NoError(t, meta.ValidateWidgets())
	wasm, err := os.ReadFile(filepath.Join(root, "target", "wasm32-wasip1", "release", meta.Entry))
	if os.IsNotExist(err) {
		t.Skip("build the Stock WASM target first")
	}
	require.NoError(t, err)
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, meta.Entry), wasm, 0600))
	ctx := t.Context()
	h := newWasmHost().(*WasmHost)
	defer h.Stop(ctx)
	guest, err := h.LoadPlugin(ctx, meta, dir)
	require.NoError(t, err)
	inst := &plugin.Instance{Metadata: meta, PluginDirectory: dir}
	api := &stockRefreshAPI{APIImpl: plugin.NewAPI(inst).(*plugin.APIImpl)}
	wp := guest.(*WasmPlugin)
	require.NoError(t, wp.InitWithError(ctx, plugin.InitParams{API: api, PluginDirectory: dir}))
	home := plugin.RefreshWidget{Request: widget.Request{WidgetId: "stock-chart", InstanceId: "home", Width: 3, Settings: map[string]string{"symbol": "AAPL"}}, Surface: plugin.RefreshHomepage, Reason: widget.Background}
	desk := home
	desk.InstanceId, desk.Surface, desk.Reason = "desktop", plugin.RefreshDesktop, widget.Interval
	watch := plugin.RefreshWidget{Request: widget.Request{WidgetId: "watchlist", InstanceId: "list", Width: 6}, Surface: plugin.RefreshDesktop, Reason: widget.Interval}
	extra := home
	extra.InstanceId = "candidate"
	extra.Settings = map[string]string{"symbol": "MSFT"}
	result, err := wp.Refresh(plugin.WithBackgroundSchedule(ctx), plugin.RefreshOption{Scheduled: true, Widgets: []plugin.RefreshWidget{home, desk, watch}, Candidates: []plugin.RefreshWidget{extra}})
	require.NoError(t, err)
	require.Equal(t, 1, api.quotes)
	require.Equal(t, 2, api.series)
	var ids []string
	for _, s := range result.Snapshots {
		require.Empty(t, s.Error)
		ids = append(ids, s.InstanceId)
	}
	require.ElementsMatch(t, []string{"home", "desktop", "list"}, ids)
	result, err = wp.Refresh(plugin.WithBackgroundSchedule(ctx), plugin.RefreshOption{Scheduled: true, Widgets: []plugin.RefreshWidget{}, Candidates: []plugin.RefreshWidget{watch, extra}})
	require.NoError(t, err)
	require.Len(t, result.Snapshots, 1)
	require.Equal(t, "list", result.Snapshots[0].InstanceId)
	require.Equal(t, 2, api.quotes)
	require.Equal(t, 2, api.series)
}
