package extension

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"wox/plugin"
	"wox/setting/definition"
)

// TestPartialCommandReadiness keeps legal siblings while rejecting ambiguous identifiers across the whole package.
func TestPartialCommandReadiness(t *testing.T) {
	dir := fixture(t, "")
	for _, name := range []string{"detail", "broken", "args"} {
		if err := os.WriteFile(filepath.Join(dir, name+".js"), []byte(""), 0600); err != nil {
			t.Fatal(err)
		}
	}
	manifest := `{"name":"example","title":"Example","author":"author","owner":"team","commands":[
 {"name":"list","mode":"view"},
 {"name":"missing","mode":"view"},
 {"name":"broken","mode":"view","preferences":[{"name":"bad","type":"not-supported"}]},
 {"name":"args","mode":"view","arguments":[{"name":"bad","type":"not-supported"}]},
 {"name":"detail","mode":"view","preferences":[{"name":"app","type":"appPicker","required":false}]},
 {"name":"hidden","disabledByDefault":true,"mode":"view"},
 {"name":"menu","mode":"menu-bar"}]}`
	write := func(data string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, "package.json"), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(manifest)
	d, err := Parse(dir)
	if err != nil || len(d.Commands) != 2 || len(d.Metadata.Commands) != 2 || d.Commands[1].Name != "detail" || len(d.Issues) != 5 || len(d.Metadata.SettingDefinitions) != 1 {
		t.Fatalf("unexpected command set: %+v %v", d, err)
	}
	for _, name := range []string{"LIST", "../file"} {
		write(strings.Replace(manifest, "missing", name, 1))
		if _, err := Parse(dir); err == nil {
			t.Fatalf("accepted unsafe command %s", name)
		}
	}
}

// TestPreferenceRoundTrip exercises the actual settings defaults, import conversion and synchronous launch configuration.
func TestPreferenceRoundTrip(t *testing.T) {
	dir := fixture(t, "")
	manifest := `{"name":"example","title":"Example","owner":"team","author":"author","preferences":[
 {"name":"choice","type":"dropdown","data":[{"value":"ok"}]},
 {"name":"label","type":"textfield","default":{"macOS":"mac","Windows":"win","Linux":"linux"}},
 {"name":"secret","type":"password"},
 {"name":"folder","type":"directory","required":true},
 {"name":"files","type":"file","multiple":true},
 {"name":"app","type":"appPicker"},
 {"name":"apps","type":"appPicker","multiple":true}],
 "commands":[{"name":"list","mode":"view"}]}`
	if err := os.WriteFile(filepath.Join(dir, "package.json"), []byte(manifest), 0600); err != nil {
		t.Fatal(err)
	}
	d, err := Parse(dir)
	if err != nil {
		t.Fatal(err)
	}
	if d.Metadata.SettingDefinitions[3].Type != definition.PluginSettingDefinitionTypeDirPath || d.Metadata.SettingDefinitions[4].Type != definition.PluginSettingDefinitionTypeTable {
		t.Fatal("expected native directory and table controls")
	}
	settings := d.Metadata.SettingDefinitions.ToMap()
	if v := settings["preference:label"]; v == "" || strings.Contains(v, "map[") {
		t.Fatalf("invalid platform default %q", v)
	}
	p := &extensionPlugin{descriptor: d, api: &recordingAPI{settings: settings, cache: t.TempDir()}}
	if _, err := p.launchConfig(context.Background(), plugin.Query{}, d.Commands[0]); err == nil {
		t.Fatal("missing required folder was ignored")
	}
	raw := map[string]json.RawMessage{"preference:choice": json.RawMessage(`"obsolete"`), "preference:label": json.RawMessage(`""`)}
	app := filepath.Join(dir, "sample.desktop")
	var createErr error
	if runtime.GOOS == "darwin" {
		app = filepath.Join(dir, "Sample.app")
		createErr = os.Mkdir(app, 0700)
	} else {
		if runtime.GOOS == "windows" {
			app = filepath.Join(dir, "sample.exe")
		}
		createErr = os.WriteFile(app, []byte("fixture"), 0700)
	}
	if createErr != nil {
		t.Fatal(createErr)
	}
	for k, v := range map[string]any{"folder": dir, "files": []string{filepath.Join(dir, "list.js"), filepath.Join(dir, "package.json")}, "app": map[string]string{"path": app}, "apps": []string{app}} {
		raw["preference:"+k], _ = json.Marshal(v)
	}
	vals, skipped := d.ImportPreferences(raw)
	if len(skipped) != 1 || skipped[0] != "preference:choice" || len(vals) != 5 {
		t.Fatalf("unexpected skipped preferences: %v", skipped)
	}
	for k, v := range vals {
		settings[k] = v
	}
	config, err := p.launchConfig(context.Background(), plugin.Query{}, d.Commands[0])
	if err != nil {
		t.Fatal(err)
	}
	prefs := config["preferences"].(map[string]any)
	if prefs["label"] != "" || config["author"] != "team" || len(prefs["files"].([]string)) != 2 {
		t.Fatalf("incorrect preferences %v", prefs)
	}
	buf, _ := json.Marshal(prefs)
	if !strings.Contains(string(buf), `"app":{"name":`) || !strings.Contains(string(buf), `"apps":[{"name":`) {
		t.Fatalf("application shape: %s", buf)
	}
	if !d.LocalSetting("preference:secret") || !d.LocalSetting("preference:files") || d.LocalSetting("preference:label") {
		t.Fatal("unexpected setting scope")
	}
}
