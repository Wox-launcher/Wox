package websearch

import (
	"context"
	"errors"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"wox/common"
	"wox/plugin"
	"wox/setting/definition"
	"wox/setting/validator"
)

func TestMain(m *testing.M) {
	fetchEmbeddedWebsiteIcon = func(context.Context, string) (common.WoxImage, error) {
		return webSearchIcon, nil
	}
	os.Exit(m.Run())
}

func TestImportSearchesMergesAndRegisters(t *testing.T) {
	api := &webSearchParametersTestAPI{settings: map[string]string{
		webSearchesSettingKey: `[{"Title":"Google","Keyword":"g","Urls":["https://example.com/?q=1"],"Browser":"system"}]`,
	}}
	plugin := &WebSearchPlugin{api: api}
	results := plugin.ImportSearches(context.Background(), []ImportedSearch{
		{Title: "Google", Keyword: "g", URL: "https://example.com/?q=1"},
		{Title: "Other", Keyword: "g", URL: "https://example.com/?q=2"},
		{Title: "Smoke", Keyword: "woxsmokesearch", URL: "https://example.com/search"},
		{Title: "Taken", Keyword: "occupied", URL: "https://example.com/taken"},
	})
	if results[0].Status != importStatusExists || results[1].Status != importStatusConflict || results[2].Status != importStatusImported || results[3].ErrorCode != "keyword_taken" {
		t.Fatalf("results = %+v", results)
	}
	stored := api.settings[webSearchesSettingKey]
	if !strings.Contains(stored, "woxsmokesearch") || strings.Contains(stored, "https://example.com/?q=2") {
		t.Fatalf("stored = %s", stored)
	}
	if plugin.webSearches == nil || len(api.keywords) == 0 {
		t.Fatal("keyword was not registered")
	}
	found := false
	for _, keyword := range api.keywords {
		if keyword == "woxsmokesearch" {
			found = true
		}
	}
	if !found {
		t.Fatalf("keywords = %#v", api.keywords)
	}
	for _, search := range plugin.webSearches {
		if search.Keyword == "g" && !search.triggerRegistered {
			t.Fatal("existing search lost its trigger registration")
		}
	}
}

func TestImportSearchStoresFetchedSiteIcon(t *testing.T) {
	previous := fetchEmbeddedWebsiteIcon
	fetchEmbeddedWebsiteIcon = func(context.Context, string) (common.WoxImage, error) {
		return common.WoxImage{ImageType: common.WoxImageTypeBase64, ImageData: "data:image/png;base64,imported"}, nil
	}
	t.Cleanup(func() { fetchEmbeddedWebsiteIcon = previous })

	api := &webSearchParametersTestAPI{settings: map[string]string{}}
	searchPlugin := &WebSearchPlugin{api: api}
	results := searchPlugin.ImportSearches(context.Background(), []ImportedSearch{
		{Title: "wox", Keyword: "wox", URL: "https://github.com/Wox-launch?{wox:parameter?name=test1}"},
	})
	if results[0].Status != importStatusImported {
		t.Fatalf("result = %+v", results[0])
	}
	if !strings.Contains(api.settings[webSearchesSettingKey], "data:image/png;base64,imported") {
		t.Fatalf("stored = %s", api.settings[webSearchesSettingKey])
	}
}

func TestIndexIconsReplacesGenericImportedIcon(t *testing.T) {
	previous := fetchEmbeddedWebsiteIcon
	fetchEmbeddedWebsiteIcon = func(context.Context, string) (common.WoxImage, error) {
		return common.WoxImage{ImageType: common.WoxImageTypeBase64, ImageData: "data:image/png;base64,github"}, nil
	}
	t.Cleanup(func() { fetchEmbeddedWebsiteIcon = previous })

	api := &webSearchParametersTestAPI{settings: map[string]string{}}
	searchPlugin := &WebSearchPlugin{api: api, webSearches: []webSearch{{
		Title: "wox", Keyword: "wox", Urls: []string{"https://github.com/Wox-launch"}, Icon: webSearchIcon,
	}}}
	searchPlugin.indexIcons(context.Background())
	if searchPlugin.webSearches[0].Icon.ImageData != "data:image/png;base64,github" {
		t.Fatalf("icon = %+v", searchPlugin.webSearches[0].Icon)
	}
	if !strings.Contains(api.settings[webSearchesSettingKey], "data:image/png;base64,github") {
		t.Fatalf("stored = %s", api.settings[webSearchesSettingKey])
	}
}

func TestQueryRestoresResultAfterReloadClearsRegistration(t *testing.T) {
	api := &webSearchParametersTestAPI{settings: map[string]string{
		webSearchesSettingKey: `[{"Title":"Search Google for {wox:parameter?name=query}","Keyword":"g","Urls":["https://www.google.com/search?q={wox:parameter?name=query}"],"IsFallback":true}]`,
	}}
	searchPlugin := &WebSearchPlugin{api: api}
	searchPlugin.reloadWebSearches(context.Background())
	for i := range searchPlugin.webSearches {
		searchPlugin.webSearches[i].triggerRegistered = false
	}
	response := searchPlugin.Query(context.Background(), plugin.Query{
		Type: plugin.QueryTypeInput, TriggerKeyword: "g", RawQuery: "g alkdsf",
	})
	if len(response.Results) != 1 || response.Results[0].Title != "Search Google for alkdsf" {
		t.Fatalf("results = %+v", response.Results)
	}
}

func TestIndexIconsSkipsCustomProtocolURLs(t *testing.T) {
	calls := 0
	previous := fetchEmbeddedWebsiteIcon
	fetchEmbeddedWebsiteIcon = func(context.Context, string) (common.WoxImage, error) {
		calls++
		return common.WoxImage{}, errors.New("should not fetch custom scheme")
	}
	t.Cleanup(func() { fetchEmbeddedWebsiteIcon = previous })

	api := &webSearchParametersTestAPI{settings: map[string]string{}}
	searchPlugin := &WebSearchPlugin{api: api, webSearches: []webSearch{
		{Title: "Container", Keyword: "rc", Urls: []string{"ext+container:name=work&url=https://example.com"}, Icon: webSearchIcon},
		{Title: "Obsidian", Keyword: "ob", Urls: []string{"obsidian://open?vault=notes"}, Icon: webSearchIcon},
	}}
	searchPlugin.indexIcons(context.Background())
	if calls != 0 {
		t.Fatalf("fetchEmbeddedWebsiteIcon calls = %d, want 0 for custom protocols", calls)
	}
}

func TestIndexIconsSkipsPreviouslyFailedURLAndRetriesChangedURL(t *testing.T) {
	var fetched []string
	previous := fetchEmbeddedWebsiteIcon
	fetchEmbeddedWebsiteIcon = func(_ context.Context, rawURL string) (common.WoxImage, error) {
		fetched = append(fetched, rawURL)
		if strings.Contains(rawURL, "fail.example") {
			return common.WoxImage{}, errors.New("boom")
		}
		return common.WoxImage{ImageType: common.WoxImageTypeBase64, ImageData: "data:image/png;base64,ok"}, nil
	}
	t.Cleanup(func() { fetchEmbeddedWebsiteIcon = previous })

	api := &webSearchParametersTestAPI{settings: map[string]string{}}
	searchPlugin := &WebSearchPlugin{api: api, webSearches: []webSearch{
		{Title: "Fail", Keyword: "f", Urls: []string{"https://fail.example/search?q=1"}, Icon: webSearchIcon},
	}}
	searchPlugin.indexIcons(context.Background())
	searchPlugin.indexIcons(context.Background())
	if len(fetched) != 1 {
		t.Fatalf("fetched = %v, want failed URL attempted only once", fetched)
	}

	searchPlugin.webSearches[0].Urls = []string{"https://ok.example/search?q=1"}
	searchPlugin.indexIcons(context.Background())
	if len(fetched) != 2 || fetched[1] != "https://ok.example/search?q=1" {
		t.Fatalf("fetched after URL change = %v, want new URL fetched", fetched)
	}
}

func TestIndexIconsCoalescesConcurrentRuns(t *testing.T) {
	var active atomic.Int32
	var maxActive atomic.Int32
	var totalCalls atomic.Int32
	started := make(chan struct{})
	release := make(chan struct{})
	previous := fetchEmbeddedWebsiteIcon
	fetchEmbeddedWebsiteIcon = func(_ context.Context, _ string) (common.WoxImage, error) {
		call := totalCalls.Add(1)
		cur := active.Add(1)
		for {
			prev := maxActive.Load()
			if cur <= prev || maxActive.CompareAndSwap(prev, cur) {
				break
			}
		}
		if call == 1 {
			close(started)
			<-release
		}
		active.Add(-1)
		return common.WoxImage{}, errors.New("not found")
	}
	t.Cleanup(func() { fetchEmbeddedWebsiteIcon = previous })

	api := &webSearchParametersTestAPI{settings: map[string]string{}}
	searchPlugin := &WebSearchPlugin{api: api, webSearches: []webSearch{
		{Title: "One", Keyword: "one", Urls: []string{"https://one.example/search"}, Icon: webSearchIcon},
	}}

	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		searchPlugin.indexIcons(context.Background())
	}()
	<-started
	go func() {
		defer wg.Done()
		searchPlugin.indexIcons(context.Background())
	}()
	close(release)
	wg.Wait()

	if maxActive.Load() > 1 {
		t.Fatalf("max concurrent icon fetches = %d, want 1", maxActive.Load())
	}
}

func TestWebSearchIconMetadataAndEmptyIconBehavior(t *testing.T) {
	searchPlugin := &WebSearchPlugin{}
	metadata := searchPlugin.GetMetadata()
	var found bool
	for _, item := range metadata.SettingDefinitions {
		table, ok := item.Value.(*definition.PluginSettingValueTable)
		if !ok || table.Key != webSearchesSettingKey {
			continue
		}
		for _, col := range table.Columns {
			if col.Key == "Icon" {
				found = true
				if col.Tooltip != "i18n:plugin_websearch_icon_tooltip" {
					t.Fatalf("Icon column Tooltip = %q, want i18n:plugin_websearch_icon_tooltip", col.Tooltip)
				}
				for _, v := range col.Validators {
					if v.Type == validator.PluginSettingValidatorTypeNotEmpty {
						t.Fatal("Icon column must remain optional (no not_empty validator)")
					}
				}
			}
		}
	}
	if !found {
		t.Fatal("Icon column not found in websearch metadata")
	}

	emptySearch := webSearch{
		Title:   "Example {wox:parameter?name=query}",
		Keyword: "ex",
		Urls:    []string{"https://example.com/search?q={wox:parameter?name=query}"},
	}
	api := &webSearchParametersTestAPI{settings: map[string]string{}}
	searchPlugin.api = api
	result := searchPlugin.searchResult(context.Background(), emptySearch, map[string]string{"wox:parameter?name=query": "hi"}, nil, nil)
	if !sameWebSearchIcon(result.Icon, webSearchIcon) {
		t.Fatalf("empty search icon rendered as %+v, want fallback webSearchIcon", result.Icon)
	}

	fetched := common.NewWoxImageBase64("data:image/png;base64,fetched")
	previous := fetchEmbeddedWebsiteIcon
	fetchEmbeddedWebsiteIcon = func(_ context.Context, _ string) (common.WoxImage, error) {
		return fetched, nil
	}
	t.Cleanup(func() { fetchEmbeddedWebsiteIcon = previous })

	searchPlugin.webSearches = []webSearch{emptySearch}
	searchPlugin.indexIcons(context.Background())
	if !sameWebSearchIcon(searchPlugin.webSearches[0].Icon, fetched) {
		t.Fatalf("indexIcons did not store fetched favicon for empty icon: got %+v", searchPlugin.webSearches[0].Icon)
	}
}

type orderingTestAPI struct {
	webSearchParametersTestAPI
	events []string
}

func (a *orderingTestAPI) SaveSetting(ctx context.Context, key, value string, platform bool) {
	a.events = append(a.events, "save")
	a.webSearchParametersTestAPI.SaveSetting(ctx, key, value, platform)
}

func (a *orderingTestAPI) RegisterTriggerKeyword(ctx context.Context, option plugin.RegisterTriggerKeywordOption) plugin.RegisterTriggerKeywordResult {
	a.events = append(a.events, "register")
	return a.webSearchParametersTestAPI.RegisterTriggerKeyword(ctx, option)
}

func TestWebSearchIndexIconsSavesBeforeRegisteringTriggerKeywords(t *testing.T) {
	fetched := common.NewWoxImageBase64("data:image/png;base64,fetched")
	previous := fetchEmbeddedWebsiteIcon
	fetchEmbeddedWebsiteIcon = func(_ context.Context, _ string) (common.WoxImage, error) {
		return fetched, nil
	}
	t.Cleanup(func() { fetchEmbeddedWebsiteIcon = previous })

	api := &orderingTestAPI{webSearchParametersTestAPI: webSearchParametersTestAPI{settings: map[string]string{}}}
	searchPlugin := &WebSearchPlugin{
		api: api,
		webSearches: []webSearch{{
			Title:   "Bing",
			Keyword: "bing",
			Urls:    []string{"https://cn.bing.com/search?q={wox:parameter?name=query}"},
		}},
	}
	searchPlugin.indexIcons(context.Background())

	if len(api.events) < 2 || api.events[0] != "save" || api.events[1] != "register" {
		t.Fatalf("event order = %v, want [save register ...]", api.events)
	}
}
