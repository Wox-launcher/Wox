package plugin

import (
	"context"
	"encoding/json"
	"testing"
	"time"
	"wox/setting/definition"
)

// A page is addressable by key but contributes nothing to persisted form data.
func TestSettingPageManifest(t *testing.T) {
	var m Metadata
	if err := json.Unmarshal([]byte(`{"SettingDefinitions":[{"Type":"woxview","Value":{"Key":"catalog","Label":"name","ActionLabel":"manage","Tooltip":"hint"}}]}`), &m); err != nil {
		t.Fatal(err)
	}
	defs := m.SettingDefinitions
	if _, ok := defs.GetDefaultValue("catalog"); ok || len(defs.ToMap()) != 0 || len(defs.GetAllDefaults().Keys()) != 0 {
		t.Fatal("page leaked into defaults")
	}
	translated := defs[0].Value.Translate(func(_ context.Context, s string) string { return "localized " + s }).(*definition.PluginSettingValueWoxView)
	if translated.Size != definition.WoxViewSettingMedium || translated.Key != "catalog" || translated.ActionLabel != "localized manage" || translated.Label != "localized name" || translated.Tooltip != "localized hint" {
		t.Fatal(translated)
	}
	for _, v := range []string{"", "2.5.4", "2.5.5-beta.1", "2.5.5", "2.6.0"} {
		m.MinWoxVersion = v
		if err := m.ValidateLifecycle(); (err == nil) != (v == "2.5.5" || v == "2.6.0") {
			t.Fatalf("%s: %v", v, err)
		}
	}
}

// Exercise plugin replacement, nested publishes and late messages with the actual registry.
func TestSettingPageVisit(t *testing.T) {
	ctx := context.Background()
	i := &Instance{Metadata: Metadata{Id: "fixture", SettingDefinitions: definition.PluginSettingDefinitions{{Type: definition.PluginSettingDefinitionTypeWoxView, Value: &definition.PluginSettingValueWoxView{Key: "catalog", Label: "Catalog"}}}}}
	api := &APIImpl{pluginInstance: i}
	m := &Manager{}
	m.lifecycle.instances = []*Instance{i}
	frames := make(chan SettingPageFrame, 8)
	released := make(chan string, 2)
	option := RegisterSettingPageOption{Key: "catalog", OnOpen: func(_ context.Context, o OpenSettingPageOption) OpenSettingPageResult {
		return OpenSettingPageResult{Data: "initial", OnEvent: func(ctx context.Context, e SettingPageEvent) error {
			if e.Type == SettingPageInput {
				if !api.UpdateSettingPage(ctx, UpdateSettingPageOption{DocumentID: o.DocumentID, Sequence: 2, Data: "new"}).Success {
					t.Error("nested update rejected")
				}
			}
			return nil
		}, OnDispose: func(context.Context) { released <- o.DocumentID }}
	}}
	if api.RegisterSettingPage(ctx, RegisterSettingPageOption{Key: "other", OnOpen: option.OnOpen}).Success || !api.RegisterSettingPage(ctx, option).Success || api.RegisterSettingPage(ctx, option).Success {
		t.Fatal("unexpected registration result")
	}
	next := func() SettingPageFrame {
		select {
		case frame := <-frames:
			return frame
		case <-time.After(2 * time.Second):
			t.Fatal("no frame")
			return SettingPageFrame{}
		}
	}
	var previous string
	for visit := 0; visit < 2; visit++ {
		stop := m.WatchSettingPage(ctx, "owner", "fixture", "catalog", func(f SettingPageFrame) bool { frames <- f; return true })
		defer stop()
		f := next()
		if f.DocumentID == previous || f.Sequence != 1 || f.Data != "initial" {
			t.Fatal(f)
		}
		previous = f.DocumentID
		event := SettingPageEvent{Type: SettingPageInput, Sequence: 1, DocumentID: f.DocumentID, Handler: "click"}
		if m.DispatchSettingPageEvent("other", "fixture", event) == nil || m.DispatchSettingPageEvent("owner", "fixture", event) != nil {
			t.Fatal("wrong input ownership")
		}
		if next().Data != "new" || m.DispatchSettingPageEvent("owner", "fixture", event) == nil {
			t.Fatal("stale input")
		}
		if visit == 0 {
			stop()
		} else {
			i.clearEventSubscriptions()
		}
		select {
		case id := <-released:
			if id != previous {
				t.Fatal(id)
			}
		case <-time.After(2 * time.Second):
			t.Fatal("no cleanup")
		}
		if api.UpdateSettingPage(ctx, UpdateSettingPageOption{DocumentID: previous, Sequence: 3, Data: "late"}).Success {
			t.Fatal("late update accepted")
		}
	}
}

// Invalid sizes are reported while parsing the manifest, before the plugin starts.
func TestSettingPageSizes(t *testing.T) {
	for _, size := range []string{"small", "medium", "large", "wide"} {
		var def definition.PluginSettingDefinitionItem
		err := json.Unmarshal([]byte(`{"Type":"woxview","Value":{"Key":"library","Label":"Library","Size":"`+size+`"}}`), &def)
		if size == "wide" {
			if err == nil {
				t.Fatal("invalid size accepted")
			}
			continue
		}
		if err != nil || def.Value.(*definition.PluginSettingValueWoxView).Size != definition.WoxViewSettingSize(size) {
			t.Fatalf("size %q: %+v, %v", size, def, err)
		}
	}
}
