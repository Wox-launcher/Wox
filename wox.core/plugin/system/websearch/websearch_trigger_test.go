package websearch

import (
	"context"
	"encoding/json"
	"slices"
	"testing"
	"wox/common"
	"wox/plugin"
)

type webSearchTriggerTestAPI struct {
	plugin.API
	keywords       []string
	debounce       map[string]int
	queryVariables map[string][]plugin.QueryVariable
	descriptions   map[string]string
	icons          map[string]*common.WoxImage
}

func (a *webSearchTriggerTestAPI) RegisterTriggerKeyword(_ context.Context, option plugin.RegisterTriggerKeywordOption) plugin.RegisterTriggerKeywordResult {
	keyword := option.Keyword
	if keyword == "occupied" {
		return plugin.RegisterTriggerKeywordResult{Success: false}
	}
	if !slices.Contains(a.keywords, keyword) {
		a.keywords = append(a.keywords, keyword)
	}
	if option.DebounceMs != nil {
		if a.debounce == nil {
			a.debounce = make(map[string]int)
		}
		a.debounce[keyword] = *option.DebounceMs
	}
	if a.queryVariables == nil {
		a.queryVariables = make(map[string][]plugin.QueryVariable)
	}
	a.queryVariables[keyword] = slices.Clone(option.QueryVariables)
	if a.descriptions == nil {
		a.descriptions = make(map[string]string)
	}
	a.descriptions[keyword] = option.Description
	if a.icons == nil {
		a.icons = make(map[string]*common.WoxImage)
	}
	if option.Icon != nil {
		iconCopy := *option.Icon
		a.icons[keyword] = &iconCopy
	} else {
		a.icons[keyword] = nil
	}
	return plugin.RegisterTriggerKeywordResult{Success: true}
}

// TestWebSearchQueryDebounce keeps browser searches immediate and updates the keyword policy with settings.
func TestWebSearchQueryDebounce(t *testing.T) {
	api := &webSearchTriggerTestAPI{}
	p := &WebSearchPlugin{api: api, webSearches: []webSearch{
		{Keyword: "web", OpenInWebView: true, Urls: []string{"https://example.com/?q={wox:parameter?name=query}"}},
		{Keyword: "site", OpenInWebView: true, Urls: []string{"https://example.com"}},
		{Keyword: "browser"},
	}}
	p.registerTriggerKeywords(context.Background())
	if api.debounce["web"] != 500 || api.debounce["browser"] != 0 || api.debounce["site"] != 0 {
		t.Fatalf("delays = %v", api.debounce)
	}
	p.webSearches[0].OpenInWebView = false
	p.registerTriggerKeywords(context.Background())
	if api.debounce["web"] != 0 {
		t.Fatal("disabling automatic WebView should clear its query delay")
	}
}

func (a *webSearchTriggerTestAPI) UnregisterTriggerKeyword(_ context.Context, option plugin.UnregisterTriggerKeywordOption) plugin.UnregisterTriggerKeywordResult {
	a.keywords = slices.DeleteFunc(a.keywords, func(value string) bool { return value == option.Keyword })
	return plugin.UnregisterTriggerKeywordResult{Success: true}
}

// TestWebSearchTriggerKeywords ensures disabling and removing searches release their routing keywords.
func TestWebSearchTriggerKeywords(t *testing.T) {
	api := &webSearchTriggerTestAPI{}
	search := &WebSearchPlugin{api: api, webSearches: []webSearch{
		{Keyword: "g"},
		{Keyword: "b", Disabled: true},
		{Keyword: "occupied"},
	}}
	search.registerTriggerKeywords(context.Background())
	if !slices.Equal(api.keywords, []string{"g"}) {
		t.Fatalf("keywords = %v", api.keywords)
	}
	if search.webSearches[2].triggerRegistered {
		t.Fatal("failed registration marked successful")
	}
	for _, query := range []plugin.Query{
		{RawQuery: "occupied test"},
		{RawQuery: "occupied test", TriggerKeyword: "occupied"},
	} {
		if len(search.Query(context.Background(), query).Results) != 0 {
			t.Fatal("failed registration bypassed keyword ownership")
		}
	}
	if len(search.Query(context.Background(), plugin.Query{RawQuery: "g test", TriggerKeyword: "g"}).Results) != 1 {
		t.Fatal("successful registration did not produce a search result")
	}
	search.webSearches[0].Disabled = true
	search.webSearches[1].Disabled = false
	search.webSearches[1].Keyword = "bing"
	search.registerTriggerKeywords(context.Background())
	if !slices.Equal(api.keywords, []string{"bing"}) {
		t.Fatalf("updated keywords = %v", api.keywords)
	}
	search.webSearches = nil
	search.registerTriggerKeywords(context.Background())
	if len(api.keywords) != 0 {
		t.Fatalf("removed keywords = %v", api.keywords)
	}
}

func TestWebSearchTriggerDisplayMetadata(t *testing.T) {
	googleIcon := common.NewWoxImageEmoji("🔍")
	updatedIcon := common.NewWoxImageEmoji("🌐")
	githubIcon := common.NewWoxImageEmoji("🐙")
	api := &webSearchTriggerTestAPI{}
	p := &WebSearchPlugin{
		api: api,
		webSearches: []webSearch{
			{
				Keyword: "g",
				Title:   "Search Google for {wox:parameter?name=query}",
				Urls:    []string{"https://www.google.com/search?q={wox:parameter?name=query}"},
				Icon:    googleIcon,
			},
			{
				Keyword: "cb",
				Title:   "Lookup {wox:clipboard_text} and {wox:selected_text}",
				Urls:    []string{"https://example.com/?c={wox:clipboard_text}&s={wox:selected_text}"},
			},
			{
				Keyword: "gh",
				Title:   "Search GitHub Code for {wox:parameter?name=query}",
				Urls:    []string{"https://github.com/search?q={wox:parameter?name=query}&type=code"},
				Icon:    githubIcon,
			},
			{
				Keyword: "gh",
				Title:   "Search GitHub Issues for {wox:parameter?name=query}",
				Urls:    []string{"https://github.com/search?q={wox:parameter?name=query}&type=issues"},
				Icon:    githubIcon,
			},
		},
	}

	p.registerTriggerKeywords(context.Background())

	if got := api.descriptions["g"]; got != "Search Google for <query>" {
		t.Fatalf("g description = %q", got)
	}
	if api.icons["g"] == nil || *api.icons["g"] != googleIcon {
		t.Fatalf("g icon = %+v, want %+v", api.icons["g"], googleIcon)
	}
	if got := api.descriptions["cb"]; got != "Lookup "+plugin.QueryVariableClipboardText+" and "+plugin.QueryVariableSelectedText {
		t.Fatalf("cb description = %q", got)
	}
	if got := api.descriptions["gh"]; got != "Search GitHub Code for <query> / Search GitHub Issues for <query>" {
		t.Fatalf("gh description = %q", got)
	}
	if api.icons["gh"] != nil {
		t.Fatalf("gh shared keyword icon = %+v, want nil fallback", api.icons["gh"])
	}

	// Updating an entry's icon and re-registering updates the registered trigger icon.
	p.webSearches[0].Icon = updatedIcon
	p.registerTriggerKeywords(context.Background())
	if api.icons["g"] == nil || *api.icons["g"] != updatedIcon {
		t.Fatalf("updated g icon = %+v, want %+v", api.icons["g"], updatedIcon)
	}
}

func TestWebSearchMRURestoreRebuildsResult(t *testing.T) {
	search := webSearch{
		Keyword: "g",
		Title:   "Search {wox:parameter?name=query}",
		Urls:    []string{"https://www.google.com/search?q={wox:parameter?name=query}"},
	}
	p := &WebSearchPlugin{api: &webSearchTriggerTestAPI{}, webSearches: []webSearch{search}}
	encoded, err := json.Marshal(map[string]string{plugin.ParameterQueryVariable("query"): "wox"})
	if err != nil {
		t.Fatal(err)
	}
	restored, err := p.RestoreQueryResult(context.Background(), plugin.RestoreQueryResultRequest{
		Data: map[string]string{webSearchMRUKeywordKey: "g", webSearchMRUValuesKey: string(encoded)},
	})
	if err != nil {
		t.Fatalf("restore web search: %v", err)
	}
	if restored.Restore == nil || restored.Restore.Data[webSearchMRUKeywordKey] != "g" {
		t.Fatalf("restored data = %#v", restored.Restore)
	}
	if _, err := p.RestoreQueryResult(context.Background(), plugin.RestoreQueryResultRequest{}); err == nil {
		t.Fatal("empty context should fail restore")
	}
	p.webSearches[0].Disabled = true
	if _, err := p.RestoreQueryResult(context.Background(), plugin.RestoreQueryResultRequest{
		Data: map[string]string{webSearchMRUKeywordKey: "g", webSearchMRUValuesKey: string(encoded)},
	}); err == nil {
		t.Fatal("disabled search should fail restore")
	}
}
