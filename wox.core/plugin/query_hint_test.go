package plugin

import (
	"encoding/json"
	"strings"
	"testing"
	"wox/common"
	"wox/database"
	"wox/setting"
)

// TestTriggerQueryHints covers static templates, runtime updates, conflicts and isolated in-flight hints.
func TestTriggerQueryHints(t *testing.T) {
	static := &common.QueryHint{Elements: []common.QueryElement{{Id: "input", Kind: common.QueryElementArgument, Placeholder: "Static"}}}
	instance := &Instance{Metadata: Metadata{TriggerKeywords: []string{"g"}, TriggerQueryHints: map[string]*common.QueryHint{"g": static}}}
	manager := &Manager{lifecycle: pluginLifecycle{instances: []*Instance{instance}}}
	if hint, _ := MatchQueryHint("g", manager.lifecycle.instances); hint != nil {
		t.Fatal("bare trigger received a static hint before entering plugin scope")
	}
	hint, owner := MatchQueryHint("g ", manager.lifecycle.instances)
	if hint == nil || owner != instance || hint.Elements[1].Placeholder != "Static" {
		t.Fatal("static trigger hint not matched")
	}
	global := &Instance{Metadata: Metadata{TriggerKeywords: []string{"*"}, Commands: []MetadataCommand{{Command: "g", QueryHint: static}}}}
	if _, owner := MatchQueryHint("g ", []*Instance{global, instance}); owner != instance {
		t.Fatal("global command decorated a scoped trigger owned by another plugin")
	}
	runtime := static.Clone()
	runtime.Elements[0].Placeholder = "Runtime"
	if !manager.registerTriggerKeyword(instance, RegisterTriggerKeywordOption{Keyword: "g", QueryHint: runtime}) {
		t.Fatal("runtime registration failed")
	}
	runtime.Elements[0].Placeholder = "mutated"
	if hint, _ := MatchQueryHint("g", manager.lifecycle.instances); hint != nil {
		t.Fatal("bare trigger received a runtime hint before entering plugin scope")
	}
	current, _ := MatchQueryHint("g ", manager.lifecycle.instances)
	if current.Elements[1].Placeholder != "Runtime" || hint.Elements[1].Placeholder != "Static" {
		t.Fatal("registered or active hint was mutated")
	}
	if manager.registerTriggerKeyword(instance, RegisterTriggerKeywordOption{Keyword: "g", QueryHint: &common.QueryHint{}}) {
		t.Fatal("invalid update was accepted")
	}
	instance.Metadata.Commands = []MetadataCommand{{Command: "find", QueryHint: static}}
	if command, _ := MatchQueryHint("g find ", manager.lifecycle.instances); command == nil || command.Elements[0].Text != "g find " {
		t.Fatal("command hint lost precedence")
	}
	conflict := &Instance{Metadata: Metadata{TriggerKeywords: []string{"g"}}}
	if ambiguous, _ := MatchQueryHint("g ", []*Instance{instance, conflict}); ambiguous != nil {
		t.Fatal("conflicting keyword received a hint")
	}
	manager.registerTriggerKeyword(instance, RegisterTriggerKeywordOption{Keyword: "g"})
	if cleared, _ := MatchQueryHint("g ", manager.lifecycle.instances); cleared == nil || cleared.Elements[1].Placeholder != "" || len(cleared.Elements[1].Suggestions) != 1 || cleared.Elements[1].Suggestions[0] != "find" {
		t.Fatal("nil update should replace the runtime hint with automatic command suggestions")
	}
	instance.unregisterTriggerKeyword("g")
	if restored, _ := MatchQueryHint("g ", manager.lifecycle.instances); restored == nil || restored.Elements[1].Placeholder != "Static" {
		t.Fatal("unregistration did not restore metadata hint")
	}
	for _, text := range []string{"g test", "gg "} {
		if got, _ := MatchQueryHint(text, manager.lifecycle.instances); got != nil {
			t.Fatalf("non-prefix query %q received hint", text)
		}
	}
}

func TestMatchQueryHint(t *testing.T) {
	template := &common.QueryHint{Elements: []common.QueryElement{{Id: "volume", Kind: "argument", Placeholder: "Volume"}}}
	instance := &Instance{Metadata: Metadata{Id: "sys", TriggerKeywords: []string{"*"}, Commands: []MetadataCommand{{Command: "set-volume", Aliases: []string{"set volume", "volume"}, QueryHint: template}}}}
	for _, text := range []string{"set-volume ", "set volume ", "volume ", "SET VOLUME "} {
		got, source := MatchQueryHint(text, []*Instance{instance})
		if got == nil || source != instance || len(got.Elements) != 2 {
			t.Fatalf("%q did not create slots", text)
		}
		got.Elements[1].Value = "50"
		if template.Argument("volume") != "" {
			t.Fatal("instance mutated declaration")
		}
	}
	for _, text := range []string{"set-volume", "set volume", "volume", "SET VOLUME", "set volum", "set volumex", "set volume 50"} {
		if hint, _ := MatchQueryHint(text, []*Instance{instance}); hint != nil {
			t.Fatalf("%q was parsed unexpectedly", text)
		}
	}
	if hint, _ := MatchQueryHint("volume ", []*Instance{instance, instance}); hint != nil {
		t.Fatal("ambiguous match selected an owner")
	}
	instance.Metadata.TriggerKeywords = []string{"tr"}
	instance.Metadata.Commands[0].Command = "issues"
	if hint, _ := MatchQueryHint("tr issues", []*Instance{instance}); hint != nil {
		t.Fatal("scoped command received a hint before its context separator")
	}
	if hint, _ := MatchQueryHint("tr issues ", []*Instance{instance}); hint == nil {
		t.Fatal("plugin trigger was not matched")
	}
}

// TestQueryHintDoesNotCarryRoutingIdentity covers old persisted payloads as well as new hints.
func TestQueryHintDoesNotCarryRoutingIdentity(t *testing.T) {
	var hint common.QueryHint
	if err := json.Unmarshal([]byte(`{"PluginId":"tracker","Elements":[{"Id":"command","Kind":"text","Text":"issues "},{"Id":"issue","Kind":"block","Value":"owner/repo#6"}]}`), &hint); err != nil {
		t.Fatal(err)
	}
	encoded, err := json.Marshal(hint.Clone())
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(encoded), "PluginId") {
		t.Fatal("hint retained a routing identity")
	}
	tracker := &Instance{Metadata: Metadata{Id: "tracker", TriggerKeywords: []string{"tr"}, Commands: []MetadataCommand{{Command: "issues"}}}}
	query, owner := newQueryInputWithPlugins(hint.PlainText(), []*Instance{tracker})
	if owner != nil || !query.Scope.IsEmpty() {
		t.Fatal("hint without a trigger acquired a plugin scope")
	}
	hint.Elements[0].Text = "tr issues "
	query, owner = newQueryInputWithPlugins(hint.PlainText(), []*Instance{tracker})
	if owner != tracker || query.Command != "issues" || !query.Scope.IsEmpty() {
		t.Fatal("explicit trigger did not retain ordinary routing")
	}
}

// Paint rules should follow triggers and command aliases without activating the slot editor.
func TestQueryHighlightRouting(t *testing.T) {
	rule := func(pattern string) *common.QueryHint {
		return &common.QueryHint{Highlights: []common.QueryHighlight{{Pattern: pattern, Kind: common.QueryHighlightKeyword}}}
	}
	instance := &Instance{Metadata: Metadata{TriggerKeywords: []string{"find"}, TriggerQueryHints: map[string]*common.QueryHint{"find": rule("find|ext:")}}}
	manager := &Manager{}
	manager.lifecycle.appendPluginInstance(instance)
	if hint, _ := MatchQueryHint("find ", []*Instance{instance}); hint != nil {
		t.Fatal("installed a paint-only hint as an editable template")
	}
	check := func(input, want string) {
		t.Helper()
		spans := manager.ResolveQueryHighlights(input)
		if want == "" && len(spans) == 0 {
			return
		}
		if len(spans) != 1 || input[spans[0].Start:spans[0].End] != want {
			t.Fatalf("%q: %+v want %q", input, spans, want)
		}
	}
	check("find ext:pdf", "ext:")
	check("ext:pdf", "")
	instance.setRuntimeQueryCommands([]MetadataCommand{{Command: "filter", Aliases: []string{"by"}, QueryHint: rule("by|size:")}})
	check("find by ext: size:", "size:")
	if !manager.registerTriggerKeyword(instance, RegisterTriggerKeywordOption{Keyword: "find", QueryHint: rule("dm:")}) {
		t.Fatal("runtime trigger rejected")
	}
	check("find ext: dm:", "dm:")
	manager.lifecycle.appendPluginInstance(&Instance{Metadata: Metadata{TriggerKeywords: []string{"find"}}})
	check("find dm:", "")
}

// Renaming a trigger should preserve both parameter guidance and paint rules.
func TestDefaultQueryHint(t *testing.T) {
	var meta Metadata
	if err := json.Unmarshal([]byte(`{
    "TriggerKeywords":["*", "f"],
    "DefaultQueryHint":{"Elements":[{"Id":"term","Kind":"argument"}],"Highlights":[{"Pattern":"in:","Kind":"keyword"}]},
    "TriggerQueryHints":{"other":{"Elements":[{"Id":"custom","Kind":"argument"}],"Highlights":[{"Pattern":"by:","Kind":"keyword"}]}}
 }`), &meta); err != nil {
		t.Fatal(err)
	}
	db := openProcessPolicyTestDB(t, "hints.db", &database.PluginSetting{})
	instance := &Instance{Metadata: meta, Setting: setting.NewPluginSetting(setting.NewPluginSettingStore(db, "hint-test"), nil)}
	manager := &Manager{}
	manager.lifecycle.appendPluginInstance(instance)
	check := func(keyword, id, token string) {
		t.Helper()
		prefix := keyword + " "
		hint, owner := MatchQueryHint(prefix, []*Instance{instance})
		text := prefix + "in: by:"
		spans := manager.ResolveQueryHighlights(text)
		if id == "" {
			if hint != nil || len(spans) != 0 {
				t.Fatalf("%q unexpectedly received guidance", keyword)
			}
			return
		}
		if owner != instance || hint == nil || len(hint.Elements) != 2 || hint.Elements[0].Text != prefix || hint.Elements[1].Id != id {
			t.Fatalf("%q hint: %+v", keyword, hint)
		}
		if len(spans) != 1 || text[spans[0].Start:spans[0].End] != token {
			t.Fatalf("%q highlights: %+v", keyword, spans)
		}
	}
	check("f", "term", "in:")
	if err := instance.Setting.TriggerKeywords.SetLocal([]string{"*", "fs", "查找", "other"}); err != nil {
		t.Fatal(err)
	}
	check("f", "", "")
	check("fs", "term", "in:")
	check("查找", "term", "in:")
	check("other", "custom", "by:")
	check("unrelated", "", "")
	check("*", "", "")
	if ok, _ := manager.lifecycle.registerTriggerKeyword(t.Context(), instance, RegisterTriggerKeywordOption{Keyword: "extra"}, false); !ok {
		t.Fatal("registration failed")
	}
	check("extra", "term", "in:")
}
