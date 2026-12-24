package plugin

import (
	"context"
	"encoding/json"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"wox/common"
	"wox/database"
	"wox/setting"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

// TestAPIGetTriggerKeywords covers effective user/runtime triggers and protects the routing list from caller mutation.
func TestAPIGetTriggerKeywords(t *testing.T) {
	instance := &Instance{Metadata: Metadata{TriggerKeywords: []string{"*", "f"}}}
	api := &APIImpl{pluginInstance: instance}
	result := api.GetTriggerKeywords(t.Context(), GetTriggerKeywordsOption{})
	if !slices.Equal(result.TriggerKeywords, []string{"*", "f"}) {
		t.Fatalf("metadata triggers = %v", result.TriggerKeywords)
	}
	result.TriggerKeywords[1] = "changed"
	if !slices.Equal(instance.GetTriggerKeywords(), []string{"*", "f"}) {
		t.Fatal("caller mutated metadata triggers")
	}

	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "settings.db")), &gorm.Config{Logger: gormlogger.Default.LogMode(gormlogger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	if err := db.AutoMigrate(&database.PluginSetting{}, &database.Oplog{}); err != nil {
		t.Fatal(err)
	}
	instance.Setting = setting.NewPluginSetting(setting.NewPluginSettingStore(db, "file-test"), nil)
	if err := instance.Setting.TriggerKeywords.SetLocal([]string{"*", "files"}); err != nil {
		t.Fatal(err)
	}
	instance.setRuntimeTriggerKeywords([]string{"find"})
	result = api.GetTriggerKeywords(t.Context(), GetTriggerKeywordsOption{})
	if !slices.Equal(result.TriggerKeywords, []string{"*", "files", "find"}) {
		t.Fatalf("effective triggers = %v", result.TriggerKeywords)
	}
	result.TriggerKeywords[1], result.TriggerKeywords[2] = "changed", "changed"
	if !slices.Equal(instance.GetTriggerKeywords(), []string{"*", "files", "find"}) {
		t.Fatal("caller mutated configured or runtime triggers")
	}
	instance.setRuntimeTriggerKeywords(nil)
	if got := api.GetTriggerKeywords(t.Context(), GetTriggerKeywordsOption{}).TriggerKeywords; !slices.Equal(got, []string{"*", "files"}) {
		t.Fatalf("removed runtime triggers survived: %v", got)
	}
	encoded, err := json.Marshal((&APIImpl{pluginInstance: &Instance{}}).GetTriggerKeywords(t.Context(), GetTriggerKeywordsOption{}))
	if err != nil || string(encoded) != `{"TriggerKeywords":[]}` {
		t.Fatalf("empty wire result = %s, error = %v", encoded, err)
	}
}

// TestRuntimeTriggerKeywords verifies registration, replacement and lifecycle cleanup through query parsing.
func TestRuntimeTriggerKeywords(t *testing.T) {
	instance := &Instance{Metadata: Metadata{TriggerKeywords: []string{"*"}}}
	other := &Instance{Metadata: Metadata{TriggerKeywords: []string{"occupied"}}}
	manager := &Manager{lifecycle: pluginLifecycle{instances: []*Instance{instance, other}}}
	for _, keyword := range []string{"", "*", "two words", "tab\tword", "occupied"} {
		if manager.registerTriggerKeyword(instance, RegisterTriggerKeywordOption{Keyword: keyword}) {
			t.Fatalf("invalid or occupied keyword %q succeeded", keyword)
		}
	}
	if !manager.registerTriggerKeyword(instance, RegisterTriggerKeywordOption{Keyword: "g"}) || !manager.registerTriggerKeyword(instance, RegisterTriggerKeywordOption{Keyword: "g"}) {
		t.Fatal("registration or repeat registration failed")
	}
	if manager.registerTriggerKeyword(other, RegisterTriggerKeywordOption{Keyword: "g"}) {
		t.Fatal("another plugin claimed an occupied runtime keyword")
	}
	if got := instance.GetTriggerKeywords(); !slices.Equal(got, []string{"*", "g"}) {
		t.Fatalf("keywords = %v", got)
	}
	query, owner := newQueryInputWithPlugins("g hello world", []*Instance{instance})
	if owner != instance || query.TriggerKeyword != "g" || query.Search != "hello world" || query.IsGlobalQuery() {
		t.Fatalf("query was not scoped: %+v", query)
	}
	api := &APIImpl{pluginInstance: instance}
	for range 2 {
		if !api.UnregisterTriggerKeyword(context.Background(), UnregisterTriggerKeywordOption{Keyword: "g"}).Success {
			t.Fatal("unregistration or repeated unregistration failed")
		}
	}
	if !manager.registerTriggerKeyword(instance, RegisterTriggerKeywordOption{Keyword: "b"}) || !manager.registerTriggerKeyword(other, RegisterTriggerKeywordOption{Keyword: "g"}) {
		t.Fatal("released or new keyword could not be registered")
	}
	if _, owner := newQueryInputWithPlugins("g test", []*Instance{instance}); owner != nil {
		t.Fatal("removed keyword still routes to the plugin")
	}
	if _, owner := newQueryInputWithPlugins("b test", []*Instance{instance}); owner != instance {
		t.Fatal("replacement keyword does not route to the plugin")
	}
	instance.unregisterTriggerKeyword("*")
	(&pluginLifecycle{}).clearRuntimeCallbacks(instance)
	if got := instance.GetTriggerKeywords(); !slices.Equal(got, []string{"*"}) {
		t.Fatalf("runtime keywords survived unload: %v", got)
	}
}

// TestConcurrentTriggerRegistration ensures that an ownership check cannot race another registration.
func TestConcurrentTriggerRegistration(t *testing.T) {
	first, second := &Instance{}, &Instance{}
	manager := &Manager{lifecycle: pluginLifecycle{instances: []*Instance{first, second}}}
	var group sync.WaitGroup
	results := make(chan bool, 2)
	for _, instance := range manager.lifecycle.instances {
		group.Add(1)
		go func() {
			defer group.Done()
			results <- manager.registerTriggerKeyword(instance, RegisterTriggerKeywordOption{Keyword: "same"})
		}()
	}
	group.Wait()
	if first, second := <-results, <-results; first == second {
		t.Fatalf("expected exactly one owner, got %v, %v", first, second)
	}
}

// TestManagedRuntimeTriggerKeywordsSurviveIdleExitAndRestart covers managed on-demand plugins:
// runtime triggers survive idle exit, persist across restarts, respect disable/enable/unload, and deduplicate static keys.
func TestManagedRuntimeTriggerKeywordsSurviveIdleExitAndRestart(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "runtime-triggers.db")), &gorm.Config{Logger: gormlogger.Default.LogMode(gormlogger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	if err := db.AutoMigrate(&database.WoxSetting{}, &database.PluginSetting{}, &database.Oplog{}); err != nil {
		t.Fatal(err)
	}

	newManagedInstance := func(id string, staticKeywords []string) *Instance {
		ps := setting.NewPluginSetting(setting.NewPluginSettingStore(db, id), nil)
		return &Instance{
			Metadata: Metadata{Id: id, TriggerKeywords: staticKeywords},
			Setting:  ps,
			Host:     &fakeHost{},
			process:  newProcessLifecycleWithDB(id, db),
		}
	}

	first := newManagedInstance("managed-plugin", []string{"*"})
	other := newManagedInstance("other-plugin", []string{"occupied"})
	manager := &Manager{lifecycle: pluginLifecycle{instances: []*Instance{first, other}}}

	debounce := 250
	hint := &common.QueryHint{Elements: []common.QueryElement{{Id: "q", Kind: common.QueryElementArgument, Placeholder: "query", Required: true}}}
	if ok, _ := manager.lifecycle.registerTriggerKeyword(context.Background(), first, RegisterTriggerKeywordOption{
		Keyword: "dyn", QueryHint: hint, DebounceMs: &debounce,
	}, true); !ok {
		t.Fatal("failed to register runtime trigger on managed plugin")
	}
	// Registering runtime options on an existing static keyword must not duplicate ConfiguredTriggerKeywords.
	if ok, _ := manager.lifecycle.registerTriggerKeyword(context.Background(), first, RegisterTriggerKeywordOption{
		Keyword: "*", DebounceMs: &debounce,
	}, true); ok {
		t.Fatal("wildcard must still be rejected")
	}
	firstStatic := newManagedInstance("static-dup", []string{"st"})
	manager.lifecycle.instances = append(manager.lifecycle.instances, firstStatic)
	if ok, _ := manager.lifecycle.registerTriggerKeyword(context.Background(), firstStatic, RegisterTriggerKeywordOption{
		Keyword: "st", DebounceMs: &debounce,
	}, true); !ok {
		t.Fatal("failed to register runtime options on static keyword")
	}
	if got := firstStatic.ConfiguredTriggerKeywords(); !slices.Equal(got, []string{"st"}) {
		t.Fatalf("ConfiguredTriggerKeywords duplicated static keyword: %v", got)
	}
	if got := firstStatic.RuntimeOnlyTriggerKeywords(); len(got) != 0 {
		t.Fatalf("RuntimeOnlyTriggerKeywords should exclude static keyword, got %v", got)
	}

	// Simulate idle exit / guest cleanup: runtime trigger must remain on managed instance.
	manager.lifecycle.clearGuestRegistrations(first)
	if got := first.GetTriggerKeywords(); !slices.Equal(got, []string{"dyn"}) {
		t.Fatalf("after idle exit GetTriggerKeywords = %v, want [dyn]", got)
	}
	if got := first.ConfiguredTriggerKeywords(); !slices.Equal(got, []string{"*", "dyn"}) {
		t.Fatalf("after idle exit ConfiguredTriggerKeywords = %v, want [* dyn]", got)
	}
	if got := first.RuntimeOnlyTriggerKeywords(); !slices.Equal(got, []string{"dyn"}) {
		t.Fatalf("after idle exit RuntimeOnlyTriggerKeywords = %v, want [dyn]", got)
	}
	if got := first.triggerQueryHint("dyn"); got == nil || len(got.Elements) != 1 || got.Elements[0].Id != "q" {
		t.Fatalf("after idle exit QueryHint = %+v", got)
	}
	if got, ok := first.queryDebounceOverride(Query{Type: QueryTypeInput, TriggerKeyword: "dyn"}); !ok || got != 250 {
		t.Fatalf("after idle exit DebounceMs = %d (%v), want 250", got, ok)
	}
	if q, owner := newQueryInputWithPlugins("dyn hello", manager.lifecycle.instances); owner != first || q.TriggerKeyword != "dyn" || q.Search != "hello" {
		t.Fatalf("sleeping plugin routing failed: owner=%v query=%+v", owner, q)
	}

	// Simulate Wox restart with fresh instance reading from the same SQLite DB.
	restarted := newManagedInstance("managed-plugin", []string{"*"})
	manager2 := &Manager{lifecycle: pluginLifecycle{instances: []*Instance{restarted, other}}}
	manager2.lifecycle.restoreRuntimeTriggerKeywords(context.Background(), restarted)
	if got := restarted.GetTriggerKeywords(); !slices.Equal(got, []string{"dyn"}) {
		t.Fatalf("after restart GetTriggerKeywords = %v, want [dyn]", got)
	}
	if got := restarted.triggerQueryHint("dyn"); got == nil || len(got.Elements) != 1 || got.Elements[0].Id != "q" {
		t.Fatalf("after restart QueryHint = %+v", got)
	}
	if got, ok := restarted.queryDebounceOverride(Query{Type: QueryTypeInput, TriggerKeyword: "dyn"}); !ok || got != 250 {
		t.Fatalf("after restart DebounceMs = %d (%v), want 250", got, ok)
	}

	// DisablePlugin clears in-memory runtime keywords; EnablePlugin restores them without starting the process.
	if err := manager2.lifecycle.DisablePlugin(context.Background(), "managed-plugin"); err != nil {
		t.Fatalf("DisablePlugin: %v", err)
	}
	if got := restarted.RuntimeTriggerKeywords(); len(got) != 0 {
		t.Fatalf("after DisablePlugin RuntimeTriggerKeywords = %v, want empty", got)
	}
	if err := manager2.lifecycle.EnablePlugin(context.Background(), "managed-plugin"); err != nil {
		t.Fatalf("EnablePlugin: %v", err)
	}
	if got := restarted.GetTriggerKeywords(); !slices.Equal(got, []string{"dyn"}) {
		t.Fatalf("after EnablePlugin GetTriggerKeywords = %v, want [dyn]", got)
	}

	// UnloadPlugin clears in-memory runtime keywords.
	manager2.lifecycle.UnloadPlugin(context.Background(), restarted)
	if got := restarted.RuntimeTriggerKeywords(); len(got) != 0 {
		t.Fatalf("after UnloadPlugin RuntimeTriggerKeywords = %v, want empty", got)
	}

	// Unregistration deletes persisted entry.
	restarted2 := newManagedInstance("managed-plugin", []string{"*"})
	manager3 := &Manager{lifecycle: pluginLifecycle{instances: []*Instance{restarted2}}}
	manager3.lifecycle.restoreRuntimeTriggerKeywords(context.Background(), restarted2)
	if !manager3.lifecycle.unregisterTriggerKeyword(context.Background(), restarted2, "dyn") {
		t.Fatal("unregisterTriggerKeyword failed")
	}
	restarted3 := newManagedInstance("managed-plugin", []string{"*"})
	manager3.lifecycle.restoreRuntimeTriggerKeywords(context.Background(), restarted3)
	if got := restarted3.RuntimeTriggerKeywords(); len(got) != 0 {
		t.Fatalf("unregistered keyword survived restart: %v", got)
	}
}

// TestTriggerKeywordConflictReservations keeps runtime and unrelated enabled owners out of the editable lists.
func TestTriggerKeywordConflictReservations(t *testing.T) {
	db := openProcessPolicyTestDB(t, "triggers.db", &database.PluginSetting{}, &database.Oplog{})
	instance := func(name string, keywords ...string) *Instance {
		return &Instance{
			Metadata: Metadata{Id: name, Name: common.I18nString(name), TriggerKeywords: keywords},
			Setting:  setting.NewPluginSetting(setting.NewPluginSettingStore(db, name), nil),
		}
	}
	first, second := instance("Cloud", "*", "sync"), instance("Settings", "sync")
	first.setRuntimeTriggerKeywords([]string{"cloud"})
	other, disabled := instance("Finder", "*", "files"), instance("Disabled", "unused")
	other.setRuntimeTriggerKeywords([]string{"find"})
	if err := disabled.Setting.Disabled.SetLocal(true); err != nil {
		t.Fatal(err)
	}
	manager := &Manager{lifecycle: pluginLifecycle{instances: []*Instance{first, second, other, disabled}}}
	conflict, ok := manager.findTriggerKeywordConflict("sync")
	if !ok {
		t.Fatal("missing conflict")
	}
	got := manager.reservedTriggerKeywords(t.Context(), conflict)
	if len(got) != 3 || got["cloud"] != "Cloud" || got["files"] != "Finder" || got["find"] != "Finder" {
		t.Fatalf("reserved = %v", got)
	}
}
