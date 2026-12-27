package extension

import (
	"encoding/json"
	"testing"
)

// TestImportedPreferencesFiltersAndValidates checks values without allowing export metadata to create arbitrary Wox settings.
func TestImportedPreferencesFiltersAndValidates(t *testing.T) {
	var manifest Manifest
	if err := json.Unmarshal([]byte(`{"preferences":[{"name":"text","type":"textfield"},{"name":"flag","type":"checkbox"},{"name":"secret","type":"password"},{"name":"choice","type":"dropdown","data":[{"value":"one"}]}],"commands":[{"name":"list","preferences":[{"name":"limit","type":"textfield"}]}]}`), &manifest); err != nil {
		t.Fatal(err)
	}
	d := Descriptor{Manifest: manifest, Commands: manifest.Commands}
	values, skipped := d.ImportPreferences(map[string]json.RawMessage{
		"preference:text": json.RawMessage(`""`), "preference:flag": json.RawMessage(`false`),
		"preference:secret": json.RawMessage(`"fixture-secret"`), "preference:choice": json.RawMessage(`"one"`),
		"command:list:limit": json.RawMessage(`"20"`), "command:list:ranAt": json.RawMessage(`123`),
		"Disabled": json.RawMessage(`true`), "preference:unknown": json.RawMessage(`"ignored"`),
	})
	if len(skipped) != 0 || len(values) != 5 || values["preference:text"] != "" || values["preference:flag"] != "false" || values["preference:secret"] != "fixture-secret" || values["command:list:limit"] != "20" {
		t.Fatal("declared preferences were not mapped correctly")
	}
	for key, raw := range map[string]json.RawMessage{
		"preference:text": json.RawMessage(`42`), "preference:flag": json.RawMessage(`"fixture-secret"`),
		"preference:secret": json.RawMessage(`{"secret":"fixture-secret"}`), "preference:choice": json.RawMessage(`"fixture-secret"`),
	} {
		if values, skipped := d.ImportPreferences(map[string]json.RawMessage{key: raw}); len(skipped) != 1 || skipped[0] != key || len(values) != 0 {
			t.Fatalf("invalid preference %s was accepted or leaked its value", key)
		}
	}
	if values, skipped := d.ImportPreferences(map[string]json.RawMessage{"preference:secret": json.RawMessage(`null`)}); len(skipped) != 0 || len(values) != 0 {
		t.Fatal("null preference must keep the default")
	}
}

// TestUnsetPreferencesKeepScriptDefaults protects JS defaults without accepting invalid explicit values.
func TestUnsetPreferencesKeepScriptDefaults(t *testing.T) {
	required := true
	for _, pref := range []Preference{{Type: prefDropdown}, {Type: prefApplication, Default: "Example Viewer"}} {
		text := pref.defaultText()
		if value, ok := pref.runtimeValue(text); !ok || value != nil {
			t.Fatalf("optional %s should be omitted", pref.Type)
		}
		if _, ok := pref.runtimeValue("invalid"); ok {
			t.Fatalf("accepted invalid explicit %s", pref.Type)
		}
		pref.Required = &required
		if _, ok := pref.runtimeValue(text); ok {
			t.Fatalf("missing required %s", pref.Type)
		}
	}
}

// TestDropdownConfirmation verifies that a missing platform default is only proposed in settings.
func TestDropdownConfirmation(t *testing.T) {
	var prefs []Preference
	if err := json.Unmarshal([]byte(`[{"name":"choice","type":"dropdown","required":true,"default":{"other":"stale"},"data":[{"title":"One","value":"one"}]}]`), &prefs); err != nil {
		t.Fatal(err)
	}
	for _, prefix := range []string{"preference:", "command:list:", ""} {
		defs, err := preferenceDefinitions(prefs, prefix)
		if err != nil {
			t.Fatal(err)
		}
		want := "one"
		if prefix == "" {
			want = ""
		}
		if got := defs[0].Value.GetDefaultValue(); got != want {
			t.Fatalf("prefix %q got %q, want %q", prefix, got, want)
		}
	}
	if !requiredPreferences(prefs, "preference:")[0].ConfirmDefault || prefs[0].defaultText() != "" {
		t.Fatal("suggested value must require confirmation without changing the manifest")
	}
}
