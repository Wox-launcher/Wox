package launcher

import (
	"runtime"
	"testing"

	previewview "wox/ui/launcher/view/preview"
	woxwidget "wox/ui/widget"
)

// Keep a chord searchable by text and by its visible Mac symbols without treating a typed alias as a key.
func TestHotkeyOverviewSearch(t *testing.T) {
	sections := []previewview.HotkeyOverviewPreviewSection{
		{Title: "Launcher", Entries: []previewview.HotkeyOverviewPreviewEntry{
			{Action: "Hidden", Source: "User"},
			{RawShortcut: "control+shift+f", Labels: []string{"Ctrl", "Shift", "F"}, Action: "Filter", Source: "Settings", Detail: "In search"},
			{RawShortcut: "control+u", Labels: []string{"Ctrl", "U"}, Action: "Attention", Source: "Built-in"},
		}},
		{Title: "Aliases", Entries: []previewview.HotkeyOverviewPreviewEntry{
			{RawShortcut: "Cmd", Labels: []string{"Cmd"}, Action: "My alias", Source: "User", Alias: true},
		}},
	}
	all, count := filterHotkeyOverview(sections, "")
	if count != 3 || len(all) != 2 || all[0].Source != "" || all[1].Source != "User" {
		t.Fatalf("groups=%+v, count=%d", all, count)
	}
	queries := []string{"Ctrl Shift F", "control+shift+f", "filter", "settings", "in SEARCH"}
	if runtime.GOOS == "darwin" {
		queries = append(queries, "⌃⇧F")
	}
	for _, query := range queries {
		got, n := filterHotkeyOverview(sections, query)
		if n != 1 || len(got) != 1 || got[0].Source != "" || got[0].Entries[0].Action != "Filter" {
			t.Fatalf("%q matched %+v", query, got)
		}
	}
	if _, n := filterHotkeyOverview(sections, "Launcher"); n != 2 {
		t.Fatalf("scope matched %d entries", n)
	}
	if _, n := filterHotkeyOverview(sections, "⌘"); n != 0 {
		t.Fatal("a typed alias became a Mac symbol")
	}
}

// Both surfaces consume the same filtered bindings and drop the summary outside this preview.
func TestHotkeyOverviewSnapshot(t *testing.T) {
	app := bindTestApp(&App{})
	app.language.translations = map[string]string{
		"ui_hotkey_overview_count": "{count} shortcuts", "ui_hotkey_overview_count_one": "{count} shortcut",
		"ui_hotkey_overview_empty": "No shortcuts", "ui_hotkey_overview_source_user": "User",
	}
	app.generalSettings.ApplyData(settingsData{
		QueryHotkeys: []queryHotkeySetting{{Hotkey: "ctrl+shift+9", Name: "Lookup", Query: "my-example-query"}, {Hotkey: "alt+8", Query: "my-example-query", Disabled: true}},
		QueryAliases: []queryAliasSetting{{Alias: "zz", Query: "my-example-alias"}},
	})
	app.resultList.selected = 0
	app.resultList.results = []queryResult{{Preview: queryPreview{PreviewType: "hotkey_overview", PreviewData: `{"search":"my-example"}`}}}
	snapshot := app.snapshot()
	if overview := snapshot.hotkeyOverview; overview == nil || overview.Count != "2 shortcuts" || len(overview.Sections) != 2 || !overview.Sections[1].Entries[0].Alias {
		t.Fatalf("wrong overview: %+v", overview)
	}
	section := app.buildPreviewSection(app.resultList.results[0], snapshot, 800, 460, 2).(woxwidget.Boundary[previewSectionProps])
	if section.Props.Hotkeys != snapshot.hotkeyOverview || section.Props.Child != nil {
		t.Fatal("preview did not reuse the query summary's snapshot")
	}
	app.resultList.results[0].Preview.PreviewData = `{"search":"my-example-query"}`
	one := app.snapshot()
	if one.hotkeyOverview.Count != "1 shortcut" || one.hotkeyOverview.Sections[0].Entries[0].Action != "Lookup" {
		t.Fatalf("single match: %+v", one.hotkeyOverview)
	}
	app.resultList.results[0].Preview.PreviewData = `{"search":"no-match-here"}`
	empty := app.snapshot().hotkeyOverview
	if empty.Count != "0 shortcuts" || len(empty.Sections) != 0 || empty.Empty != "No shortcuts" {
		t.Fatalf("empty match: %+v", empty)
	}
	app.resultList.results[0].Preview.PreviewType = "text"
	if app.snapshot().hotkeyOverview != nil {
		t.Fatal("summary leaked to a different preview")
	}
}
