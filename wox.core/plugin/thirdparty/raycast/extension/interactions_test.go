package extension

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"wox/plugin"
	"wox/util/selection"
)

// TestPageEvents goes through the real Node process, including stale page and duplicate paging guards.
func TestPageEvents(t *testing.T) {
	p, api := testPlugin(t, `const R=require('react'),h=R.createElement;const {List,Clipboard}=require('@raycast/api');
    exports.default=()=>h(List,{selectedItemId:'b',onSelectionChange:id=>Clipboard.copy('row:'+id),
    pagination:{hasMore:true,onLoadMore:()=>Clipboard.copy('page')}},
    h(List.Item,{id:'a',title:'Alpha'}),h(List.Item,{id:'b',title:'Beta 中文',keywords:['keyword']}));`)
	q := plugin.Query{Id: "q1", SessionId: "first", Command: "list"}
	r := p.Query(queryContext(q.SessionId, q.Id), q)
	hooks := r.Layout.Interactions
	if hooks == nil || len(r.Results) != 3 || hooks.SelectedResultID != r.Results[1].Id {
		t.Fatalf("missing page callbacks: %+v", r)
	}
	hooks.Select(r.Results[1].Id)
	hooks.Select(r.Results[1].Id)
	hooks.NearEnd()
	hooks.NearEnd()
	for _, want := range []string{"row:b", "page"} {
		select {
		case got := <-api.copied:
			if got != want {
				t.Fatalf("%q, want %q", got, want)
			}
		case <-time.After(2 * time.Second):
			t.Fatal("missing callback", want)
		}
	}
	q.Id = "q2"
	q.Search = "kwd"
	r = p.Query(queryContext(q.SessionId, q.Id), q)
	if len(r.Results) != 2 || !strings.Contains(r.Results[0].Title, "Beta") {
		t.Fatalf("unexpected fuzzy matches: %+v", r.Results)
	}
	hooks.Select(r.Results[0].Id + "stale")
	select {
	case id := <-api.copied:
		t.Fatal("stale selection", id)
	case <-time.After(75 * time.Millisecond):
	}
}

// TestSelectionAndDesktopFailures never reads the system clipboard or invokes a desktop application.
func TestSelectionAndDesktopFailures(t *testing.T) {
	ctx := context.Background()
	p := &extensionPlugin{}
	q := plugin.Query{Type: plugin.QueryTypeSelection, Selection: selection.Selection{Type: selection.SelectionTypeFile, FilePaths: []string{"/a", "/b"}}}
	got, err := p.invokeAPI(ctx, q, "selectedFiles", json.RawMessage("{}"))
	if err != nil || len(got.([]map[string]string)) != 2 {
		t.Fatal(got, err)
	}
	for method, args := range map[string]string{"selectedText": "{}", "paste": `{"text":"example"}`, "readClipboard": `{"offset":2}`, "frontmostApplication": "{}", "open": `{"target":"x","application":{"path":"missing"}}`} {
		if _, err := p.invokeAPI(ctx, q, method, json.RawMessage(args)); err == nil {
			t.Fatalf("%s silently used a different target", method)
		}
	}
}

// TestLaunchTransfer checks post-reply routing and activation identity without using an installed plugin.
func TestLaunchTransfer(t *testing.T) {
	p, api := testPlugin(t, `const R=require('react'),h=R.createElement;const {List,Action,ActionPanel,Clipboard,launchCommand}=require('@raycast/api');
    exports.default=()=>h(List,null,h(List.Item,{title:'Start',actions:h(ActionPanel,null,h(Action,{title:'Send',onAction:async()=>{
      await launchCommand({name:'next',type:'userInitiated',context:{field:'value'},arguments:{input:'message'},fallbackText:'fallback'});
      await Clipboard.copy('acknowledged');
    }}))}));`)
	next := Command{Name: "next", Title: "Next", Mode: ModeView, Arguments: []Preference{{Name: "input", Type: prefText}}}
	p.descriptor.Commands = append(p.descriptor.Commands, next)
	source := `const R=require('react'),{List,environment}=require('@raycast/api');
        exports.default=props=>R.createElement(List,null,R.createElement(List.Item,{title:[props.arguments.input,props.launchContext.field,props.fallbackText,environment.launchType].join('/')}));`
	if err := os.WriteFile(filepath.Join(p.descriptor.Metadata.Directory, "next.js"), []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
	q := plugin.Query{Id: "first", SessionId: "command", TriggerKeyword: "custom", Command: "list"}
	ctx := queryContext(q.SessionId, q.Id)
	r := p.Query(ctx, q)
	r.Results[0].Actions[0].Action(ctx, plugin.ActionContext{})
	select {
	case <-api.copied:
	default:
		t.Fatal("caller terminated before its reply")
	}
	select {
	case nextQuery := <-api.changed:
		if nextQuery.QueryText != "custom next " || nextQuery.ContextData["raycast.activation"] == "" {
			t.Fatal("invalid route")
		}
		q.Command, q.ContextData = "next", nextQuery.ContextData
	case <-time.After(2 * time.Second):
		t.Fatal("missing launch")
	}
	var last string
	for i := range 2 {
		q.Id = fmt.Sprint(i)
		q.ContextData["raycast.activation"] = q.Id
		r = p.Query(queryContext(q.SessionId, q.Id), q)
		if len(r.Results) != 1 || r.Results[0].Title != "message/value/fallback/userInitiated" || r.Results[0].Id == last {
			t.Fatalf("stale launch: %+v", r.Results)
		}
		last = r.Results[0].Id
	}
	s := &commandSession{owner: p, command: next}
	if _, err := s.prepareLaunch(ctx, q, launchOptions{Name: "list"}, false); err == nil {
		t.Fatal("launch loop allowed")
	}
}

// TestCommandLinks verifies typed argument decoding without executing an external link.
func TestCommandLinks(t *testing.T) {
	base := "raycast://extensions/team/example/list"
	opts, matched, err := parseCommandLink(base + "?arguments=%7B%22input%22%3A%22test%22%7D")
	if err != nil || !matched || opts.Arguments["input"] != "test" {
		t.Fatal(opts, matched, err)
	}
	for _, suffix := range []string{"?arguments=[]", "?arguments=%zz", "?launchType=other", "?context={}&context={}", "/extra", "%2Fextra"} {
		if _, _, err := parseCommandLink(base + suffix); err == nil {
			t.Fatal("malformed command accepted", suffix)
		}
	}
	if _, matched, _ := parseCommandLink("raycast://other/example"); matched {
		t.Fatal("unrelated link intercepted")
	}
}

// TestStorageIsolation checks serialized local writes and failure without replacement at the quota.
func TestStorageIsolation(t *testing.T) {
	first := &recordingAPI{settings: map[string]string{}}
	second := &recordingAPI{settings: map[string]string{}}
	ctx := context.Background()
	invoke := func(api plugin.API, method, value string) (any, error) {
		p := &extensionPlugin{api: api}
		args, _ := json.Marshal(map[string]string{"key": "row", "value": value})
		return p.invokeAPI(ctx, plugin.Query{}, method, args)
	}
	if _, err := invoke(first, "storageSet", "saved"); err != nil {
		t.Fatal(err)
	}
	if _, err := invoke(first, "storageSet", strings.Repeat("x", 2<<20)); err == nil {
		t.Fatal("quota not enforced")
	}
	if value, err := invoke(first, "storageGet", ""); err != nil || value != "saved" {
		t.Fatal("prior value lost")
	}
	if value, err := invoke(second, "storageGet", ""); err != nil || value != nil {
		t.Fatal("other extension could read local data")
	}
}

// TestSharedCacheInvalidation exercises a real background writer and a subscribed view.
func TestSharedCacheInvalidation(t *testing.T) {
	p, api := testPlugin(t, `const R=require('react'),{List,Cache}=require('@raycast/api');
        const cache=new Cache({namespace:'shared'});
        exports.default=()=>{const value=R.useSyncExternalStore(cache.subscribe,()=>cache.get('item'));
        return R.createElement(List,null,R.createElement(List.Item,{id:'row',title:value||'waiting'}))}`)
	source := `const {Cache}=require('@raycast/api');exports.default=()=>new Cache({namespace:'shared'}).set('item','updated');`
	if err := os.WriteFile(filepath.Join(p.descriptor.Metadata.Directory, "write.js"), []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
	ctx := queryContext("cache", "q")
	q := plugin.Query{Id: "q", SessionId: "cache", TriggerKeyword: "sample", Command: "list"}
	if r := p.Query(ctx, q); len(r.Results) != 1 || r.Results[0].Title != "waiting" {
		t.Fatalf("view not mounted")
	}
	p.runNoView(ctx, q, Command{Name: "write", Mode: ModeNoView}, nil)
	select {
	case row := <-api.updates:
		if row.Title == nil || *row.Title != "updated" {
			t.Fatal("remote cache commit was not visible")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("subscriber missed background update")
	}
}
