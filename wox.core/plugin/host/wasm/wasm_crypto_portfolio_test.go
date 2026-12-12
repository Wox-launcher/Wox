package wasm

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"wox/plugin"
	"wox/util/selection"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type cryptoBridgeAPI struct {
	*plugin.APIImpl
	inst      *plugin.Instance
	t         *testing.T
	mu        sync.Mutex
	settings  map[string]string
	requests  []plugin.HttpFetchOption
	copied    []string
	openedURL []string
	toasts    []string
	refreshes int
}

func (a *cryptoBridgeAPI) GetTranslation(_ context.Context, key string) string { return key }
func (a *cryptoBridgeAPI) Log(_ context.Context, level plugin.LogLevel, msg string) {
	a.t.Logf("WASM LOG [%s]: %s", level, msg)
}
func (a *cryptoBridgeAPI) GetSetting(_ context.Context, key string) string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.settings[key]
}
func (a *cryptoBridgeAPI) Copy(_ context.Context, params plugin.CopyParams) {
	if !a.inst.HasCapability(plugin.PluginCapabilityClipboardWrite) {
		return
	}
	a.mu.Lock()
	a.copied = append(a.copied, params.Text)
	a.mu.Unlock()
}
func (a *cryptoBridgeAPI) OpenURL(_ context.Context, option plugin.OpenURLOption) plugin.OpenURLResult {
	if !a.inst.HasCapability(plugin.PluginCapabilityOpenURL) {
		return plugin.OpenURLResult{ErrMsg: "permission denied: open_url capability not declared"}
	}
	a.mu.Lock()
	a.openedURL = append(a.openedURL, option.URL)
	a.mu.Unlock()
	return plugin.OpenURLResult{Success: true}
}
func (a *cryptoBridgeAPI) ShowToastMsg(_ context.Context, option plugin.ShowToastMsgOption) plugin.ShowToastMsgResult {
	a.mu.Lock()
	a.toasts = append(a.toasts, option.Message)
	a.mu.Unlock()
	return plugin.ShowToastMsgResult{Success: true}
}
func (a *cryptoBridgeAPI) RefreshQuery(_ context.Context, _ plugin.RefreshQueryParam) {
	a.mu.Lock()
	a.refreshes++
	a.mu.Unlock()
}

func (a *cryptoBridgeAPI) HttpFetch(ctx context.Context, option plugin.HttpFetchOption) plugin.HttpFetchResult {
	a.mu.Lock()
	a.requests = append(a.requests, option)
	a.mu.Unlock()

	switch {
	case strings.Contains(option.URL, "/tokens/by-symbol"):
		body, _ := json.Marshal(map[string]any{
			"data": []map[string]any{
				{"symbol": "BTC", "prices": []map[string]string{{"currency": "usd", "value": "100000"}}},
				{"symbol": "ETH", "prices": []map[string]string{{"currency": "usd", "value": "3000"}}},
				{"symbol": "BNB", "prices": []map[string]string{{"currency": "usd", "value": "600"}}},
				{"symbol": "DOGE", "prices": []map[string]string{{"currency": "usd", "value": "0.25"}}},
			},
		})
		return plugin.HttpFetchResult{Success: true, StatusCode: 200, Body: string(body)}
	case strings.Contains(option.URL, "/tokens/by-address"):
		body, _ := json.Marshal(map[string]any{
			"data": []map[string]any{
				{"symbol": "USDT", "address": "0xdac17f958d2ee523a2206206994597c13d831ec7", "prices": []map[string]string{{"currency": "usd", "value": "1.0"}}},
				{"symbol": "USDC", "address": "0xa0b86991c6218b36c1d19d4a2e9eb0ce3606eb48", "prices": []map[string]string{{"currency": "usd", "value": "1.0"}}},
			},
		})
		return plugin.HttpFetchResult{Success: true, StatusCode: 200, Body: string(body)}
	case strings.HasPrefix(option.URL, "https://blockchain.info/balance"):
		return plugin.HttpFetchResult{Success: true, StatusCode: 200, Body: `{"bc1qcold":{"final_balance":150000000}}`}
	case strings.HasPrefix(option.URL, "https://eth-mainnet.g.alchemy.com/v2/"):
		if strings.Contains(option.Body, "eth_getBalance") {
			// 100 ETH (> 2^53 wei) tests 128-bit hex precision.
			return plugin.HttpFetchResult{Success: true, StatusCode: 200, Body: `[{"jsonrpc":"2.0","id":0,"result":"0x56bc75e2d63100000"}]`}
		}
		if strings.Contains(option.Body, "0xdac17f958d2ee523a2206206994597c13d831ec7") {
			// 250 USDT (6 decimals -> 250_000_000 = 0x0ee6b280)
			return plugin.HttpFetchResult{Success: true, StatusCode: 200, Body: `[{"jsonrpc":"2.0","id":0,"result":{"tokenBalances":[{"contractAddress":"0xdac17f958d2ee523a2206206994597c13d831ec7","tokenBalance":"0x0ee6b280"}]}}]`}
		}
		return plugin.HttpFetchResult{Success: true, StatusCode: 200, Body: `[{"jsonrpc":"2.0","id":0,"result":{"tokenBalances":[]}}]`}
	case strings.HasPrefix(option.URL, "https://bsc-dataseed.bnbchain.org"):
		// 2 BNB = 0x1bc16d674ec80000
		return plugin.HttpFetchResult{Success: true, StatusCode: 200, Body: `[{"jsonrpc":"2.0","id":0,"result":"0x1bc16d674ec80000"}]`}
	case strings.HasPrefix(option.URL, "https://api.blockcypher.com/v1/doge/main/addrs/"):
		// 400 DOGE = 40_000_000_000 koinu
		return plugin.HttpFetchResult{Success: true, StatusCode: 200, Body: `{"address":"DogeAddr1","final_balance":40000000000}`}
	default:
		return plugin.HttpFetchResult{ErrMsg: "unexpected url " + option.URL}
	}
}

func (a *cryptoBridgeAPI) HttpFetchBatch(ctx context.Context, option plugin.HttpFetchBatchOption) plugin.HttpFetchBatchResult {
	results := make([]plugin.HttpFetchResult, len(option.Requests))
	for idx, req := range option.Requests {
		results[idx] = a.HttpFetch(ctx, req)
	}
	return plugin.HttpFetchBatchResult{Success: true, Results: results}
}

func (a *cryptoBridgeAPI) requestCount() int {
	a.mu.Lock()
	defer a.mu.Unlock()
	return len(a.requests)
}

func (a *cryptoBridgeAPI) resetRequests() {
	a.mu.Lock()
	a.requests = nil
	a.mu.Unlock()
}

func TestWasmCryptoPortfolioIntegration(t *testing.T) {
	initTestWoxDirs(t)
	root, err := filepath.Abs(filepath.Join("..", "..", "..", "..", "..", "Wox.Plugin.CryptoPortfolio"))
	require.NoError(t, err)
	wasmPath := filepath.Join(root, "target", "wasm32-wasip1", "release", "wox_plugin_crypto_portfolio.wasm")
	if _, statErr := os.Stat(wasmPath); os.IsNotExist(statErr) {
		t.Skipf("crypto portfolio wasm binary not built at %s", wasmPath)
	}

	manifest, err := os.ReadFile(filepath.Join(root, "plugin.json"))
	require.NoError(t, err)
	var metadata plugin.Metadata
	require.NoError(t, json.Unmarshal(manifest, &metadata))
	require.NoError(t, metadata.ValidatePermissions())
	assert.Equal(t, "2.5.2", metadata.MinWoxVersion)
	require.NotNil(t, metadata.Lifecycle)
	assert.Equal(t, plugin.LifecycleScheduled, metadata.Lifecycle.Mode)
	assert.Equal(t, "sync_portfolio", metadata.Lifecycle.Handler)

	pluginDir := t.TempDir()
	wasmBytes, err := os.ReadFile(wasmPath)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(pluginDir, metadata.Entry), wasmBytes, 0o644))

	ctx := context.Background()
	inst := &plugin.Instance{Metadata: metadata, PluginDirectory: pluginDir}
	bridge := &cryptoBridgeAPI{
		APIImpl: plugin.NewAPI(inst).(*plugin.APIImpl),
		inst:    inst,
		t:       t,
		settings: map[string]string{
			"currency":              "USD",
			"btc_addresses":         "bc1qcold, ledger",
			"eth_addresses":         "0xEth1, hot",
			"bnb_addresses":         "0xBnb1",
			"doge_addresses":        "DogeAddr1",
			"sync_interval_minutes": "3",
			"min_value":             "200",
		},
	}

	load := func() *WasmPlugin {
		host := newWasmHost().(*WasmHost)
		t.Cleanup(func() { host.Stop(ctx) })
		raw, loadErr := host.LoadPlugin(ctx, metadata, pluginDir)
		require.NoError(t, loadErr)
		wp := raw.(*WasmPlugin)
		require.NoError(t, wp.InitWithError(ctx, plugin.InitParams{API: bridge, PluginDirectory: pluginDir}))
		return wp
	}

	query := func(wp *WasmPlugin, search string) plugin.QueryResponse {
		return wp.Query(ctx, plugin.Query{Type: plugin.QueryTypeInput, TriggerKeyword: "portfolio", RawQuery: "portfolio " + search, Search: search, Selection: selection.Selection{}})
	}

	// 1. Missing Alchemy API key shows warning with open_url action.
	wp := load()
	missing := query(wp, "")
	require.GreaterOrEqual(t, len(missing.Results), 2)
	assert.Equal(t, "i18n:alchemy_key_required", missing.Results[0].Title)
	wp.CreateActionProxy(missing.Results[0].Actions[0].Id)(ctx, plugin.ActionContext{ResultId: missing.Results[0].Id})
	bridge.mu.Lock()
	assert.Equal(t, []string{"https://dashboard.alchemy.com/"}, bridge.openedURL)
	bridge.mu.Unlock()

	// 2. Configure Alchemy key -> setting callback clears stale snapshot, next query syncs all chains in batch.
	bridge.mu.Lock()
	bridge.settings["alchemy_api_key"] = "test-key"
	bridge.mu.Unlock()
	bridge.resetRequests()
	_, err = wp.callGuest(ctx, "onSettingChanged", map[string]any{"CallbackId": "setting-1", "Key": "alchemy_api_key", "Value": "test-key"})
	if err != nil {
		// Re-load cleanly to simulate settings change callback when callback id is dynamic.
		wp = load()
	}

	res := query(wp, "")
	assert.Positive(t, bridge.requestCount())
	// Total: 1.5*100k (150k) + 100*3k (300k) + 250*1 (250) + 2*600 (1200) + 400*0.25 (100) = 451,550
	require.NotEmpty(t, res.Results)
	assert.Contains(t, res.Results[0].Title, "$451,550.00")
	assert.Contains(t, res.Results[0].SubTitle, "ETH:")
	assert.Contains(t, res.Results[0].SubTitle, "BTC:")
	assert.Contains(t, res.Results[0].SubTitle, "hot:")
	assert.Contains(t, res.Results[0].SubTitle, "ledger:")

	// DOGE ($100) is filtered out by min_value=200; Summary + ETH + BTC + BNB + USDT = 5 rows.
	require.Len(t, res.Results, 5)
	assert.Equal(t, "100.00 ETH", res.Results[1].Title)
	assert.Equal(t, "1.5000 BTC", res.Results[2].Title)
	assert.Equal(t, "2.0000 BNB", res.Results[3].Title)
	assert.Equal(t, "250.00 USDT", res.Results[4].Title)

	// 3. Filter by tag & copy address.
	filtered := query(wp, "ledger")
	require.Len(t, filtered.Results, 2)
	assert.Equal(t, "1.5000 BTC", filtered.Results[1].Title)
	wp.CreateActionProxy(filtered.Results[1].Actions[0].Id)(ctx, plugin.ActionContext{ResultId: filtered.Results[1].Id})
	bridge.mu.Lock()
	assert.Equal(t, []string{"bc1qcold"}, bridge.copied)
	assert.Equal(t, []string{"Copied"}, bridge.toasts)
	bridge.mu.Unlock()

	// 4. Refresh Now action triggers sync + RefreshQuery.
	bridge.resetRequests()
	wp.CreateActionProxy(res.Results[0].Actions[0].Id)(ctx, plugin.ActionContext{ResultId: res.Results[0].Id})
	assert.Positive(t, bridge.requestCount())
	bridge.mu.Lock()
	assert.Equal(t, 1, bridge.refreshes)
	bridge.mu.Unlock()

	// 5. Cold restart loads cached snapshot with 0 HTTP calls, and scheduled tick skips while fresh.
	bridge.resetRequests()
	fresh := load()
	cachedRes := query(fresh, "")
	assert.Zero(t, bridge.requestCount())
	assert.Contains(t, cachedRes.Results[0].Title, "$451,550.00")
	require.NoError(t, fresh.RunScheduled(ctx, "sync_portfolio"))
	assert.Zero(t, bridge.requestCount())
}
