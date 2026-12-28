package launcher

import (
	"context"
	"testing"
	"time"

	"wox/ui/contract"
	v "wox/ui/launcher/view"
	ui "wox/ui/runtime"
	w "wox/ui/widget"

	"github.com/stretchr/testify/require"
)

// Use non-default triggers so the tests also exercise user customization.
func testHotkeyPlugins() []contract.QueryHotkeyPlugin {
	return []contract.QueryHotkeyPlugin{
		{SystemNameKey: "i18n:plugin_emoji_plugin_name", Name: "表情符号", NameEn: "Emoji", Entries: []contract.QueryHotkeyEntry{{Query: "faces ", Hotkey: "alt+e"}}},
		{SystemNameKey: "i18n:plugin_clipboard_plugin_name", Name: "剪贴板历史", NameEn: "Clipboard History", Entries: []contract.QueryHotkeyEntry{
			{Query: "cb "}, {Query: "clips "}, {Command: "fav", Description: "收藏", Query: "cb fav "},
		}},
		{Name: "Sample", NameEn: "Sample", Entries: []contract.QueryHotkeyEntry{{Query: "sample "}, {Command: "show", Query: "sample show "}}},
	}
}

func TestQueryHotkeySuggestionMatches(t *testing.T) {
	tr := func(key string) string { return "" }
	find := func(text string) []queryHotkeyChoice { return queryHotkeyChoices(testHotkeyPlugins(), text, false, tr) }
	common := find("")
	require.Len(t, common, 3)
	require.Equal(t, "cb ", common[0].query)
	require.Equal(t, "faces ", common[1].query)
	require.Equal(t, "alt+e", common[1].hotkey)
	require.True(t, common[2].more)
	for _, q := range []string{"em", "Emoji", "表情", "biaoqing", "bq", "faces"} {
		t.Run(q, func(t *testing.T) {
			items := find(q)
			require.NotEmpty(t, items)
			require.Equal(t, "faces ", items[0].query)
		})
	}
	for _, q := range []string{"faces ", "faces rocket", "cb fav ", "cb nope", "{", "cb {wox:", "https://example.com", "unknown", " cb", "cb  "} {
		require.Empty(t, find(q), q)
	}
	for _, q := range []string{"clips ", "clips f", "clips 收藏"} {
		require.Equal(t, "clips fav ", find(q)[0].query)
	}
	require.Equal(t, "sample show ", find("show")[0].query)
	require.Equal(t, "sample ", find("sample")[0].query)
}

// Exercise the actual text field and menu in a retained host, including focus,
// keyboard dispatch, mouse hit testing and the shared variable picker.
func TestQueryHotkeySuggestionEditor(t *testing.T) {
	a := bindTestApp(&App{})
	c := &a.formTables
	c.targetCurrent = func(*formFieldsState) bool { return true }
	c.updateSettingsText = func(bool) {}
	c.imageForSurface = func(woxImage, int, ui.Color) *ui.Image { return nil }
	c.imageForTint = func(woxImage, *ui.Color, int) *ui.Image { return nil }
	table := formDefinition{Type: "table", Value: formDefinitionValue{Key: "QueryHotkeys", Columns: []formTableColumn{
		{Key: "Name", Type: "text"}, {Key: "Query", Type: "queryHotkeyQuery", QueryTest: true},
	}}}
	fields, _ := formTableRowFields(table, nil)
	s := &queryHotkeySuggestions{index: 1, plugins: testHotkeyPlugins()}
	state := &formTableEditorState{definition: table, rowForm: &fields, deletePending: -1, suggestions: s}
	c.settingsEditor = state
	host := w.NewHost(func(frame ui.FrameInfo) w.Widget {
		return c.buildFormTableOverlay(snapshotFormTableEditorLocked(state), settingsPalette(), frame.Size.Width, frame.Size.Height, frame.Scale)
	})
	a.settingsWindow.host = host
	host.AttachServices(formTableHostServices{})
	frame := func() {
		host.Frame(&ui.DisplayList{}, ui.FrameInfo{Size: ui.Size{Width: 1024, Height: 760}, PixelSize: ui.PixelSize{Width: 2048, Height: 1520}, Scale: 2})
	}
	frame()
	key := querySuggestionFieldKey(1)
	require.True(t, host.RequestFocus(key))
	frame()
	require.NotNil(t, s.menu)
	require.Equal(t, -1, s.menu.selected)
	anchor, ok := host.BoundsForKey(key)
	require.True(t, ok)
	menu, ok := host.BoundsForKey(v.HotkeySuggestionMenuKey)
	require.True(t, ok)
	require.Equal(t, anchor.X, menu.X)
	require.Equal(t, anchor.Width, menu.Width)
	require.GreaterOrEqual(t, menu.Y, anchor.Y+anchor.Height)
	typeText := func(value string) {
		t.Helper()
		require.True(t, host.TextInput(ui.TextInputEvent{Kind: ui.TextInputCommit, Text: value}))
		frame()
	}
	press := func(k ui.Key) {
		t.Helper()
		require.True(t, host.Key(ui.KeyEvent{Down: true, Key: k}))
		frame()
	}
	press(ui.KeyArrowUp)
	press(ui.KeyEnter)
	require.NotNil(t, s.menu)
	require.Equal(t, "", fields.values["Query"])
	require.True(t, host.TextInput(ui.TextInputEvent{Kind: ui.TextInputCompose, Text: "biaoqing"}))
	frame()
	_, visible := host.BoundsForKey(v.HotkeySuggestionMenuKey)
	require.False(t, visible)
	require.False(t, c.onFormTableKey(ui.KeyEvent{Key: ui.KeyEnter, Down: true, Composing: true}))
	typeText("表情")
	require.NotNil(t, s.menu)
	require.Equal(t, "faces ", s.menu.items[0].query)
	require.Equal(t, 0, s.menu.selected)
	fields.editor.SelectAll()
	typeText("em")
	require.NotNil(t, s.menu)
	require.Equal(t, "em", fields.values["Query"])
	press(ui.KeyEscape)
	require.Nil(t, s.menu)
	require.Equal(t, "em", fields.editor.Text())
	c.hotkeySuggestionPointer(ui.PointerEvent{Kind: ui.PointerDown, Button: ui.PointerButtonPrimary, Position: ui.Point{X: anchor.X + 8, Y: anchor.Y + 10}})
	frame()
	require.NotNil(t, s.menu)
	c.hotkeySuggestionPointer(ui.PointerEvent{Kind: ui.PointerDown, Button: ui.PointerButtonPrimary, Position: ui.Point{X: 1, Y: 1}})
	frame()
	require.Nil(t, s.menu)
	typeText("zzzzz")
	require.Nil(t, s.menu)
	for range 5 {
		press(ui.KeyBackspace)
	}
	require.NotNil(t, s.menu)
	require.Equal(t, 0, s.menu.selected)
	press(ui.KeyEnter)
	require.Equal(t, "faces ", fields.values["Query"])
	require.Nil(t, s.menu)
	require.True(t, host.HasFocus(key))
	require.True(t, fields.editor.Undo())
	require.Equal(t, "em", fields.editor.Text())
	require.True(t, fields.editor.Redo())
	fields.editor.SelectAll()
	typeText("c")
	require.Greater(t, len(s.menu.items), 1)
	require.Equal(t, 0, s.menu.selected)
	press(ui.KeyArrowDown)
	require.Equal(t, 1, s.menu.selected)
	typeText("b")
	require.Equal(t, 0, s.menu.selected)
	require.Equal(t, "cb", fields.editor.Text())
	typeText(" ")
	require.NotNil(t, s.menu)
	menu, ok = host.BoundsForKey(v.HotkeySuggestionMenuKey)
	require.True(t, ok)
	for _, kind := range []ui.PointerEventKind{ui.PointerDown, ui.PointerUp} {
		event := ui.PointerEvent{Kind: kind, Button: ui.PointerButtonPrimary, Position: ui.Point{X: menu.X + 36, Y: menu.Y + 20}}
		host.Pointer(event)
		c.hotkeySuggestionPointer(event)
	}
	frame()
	require.Equal(t, "cb fav ", fields.values["Query"])
	require.Nil(t, s.menu)
	fields.editor.SelectAll()
	typeText("{")
	require.NotNil(t, state.queryVariable)
	require.Nil(t, s.menu)
	press(ui.KeyEscape)
	press(ui.KeyBackspace)
	require.NotNil(t, s.menu)
	require.True(t, host.RequestFocus(querySuggestionFieldKey(0)))
	require.Nil(t, s.menu)
}

// Simulate the delayed reply from the separate settings process.
type testQueryHotkeyService struct{ formTableServices }

func (testQueryHotkeyService) QueryHotkeyPlugins(context.Context) ([]contract.QueryHotkeyPlugin, error) {
	return testHotkeyPlugins(), nil
}

func TestQueryHotkeySuggestionLoad(t *testing.T) {
	a := bindTestApp(&App{lifecycleCtx: t.Context()})
	c := &a.formTables
	c.services = testQueryHotkeyService{}
	reply := make(chan func(), 1)
	c.runOnUI = func(_ string, fn func()) error { reply <- fn; return nil }
	fields := newFormFieldsState([]formDefinition{{Type: "textbox", Value: formDefinitionValue{Key: "Query"}}}, map[string]string{"Query": "em"}, true)
	state := &formTableEditorState{definition: formDefinition{Value: formDefinitionValue{Key: "QueryAliases"}}, rowForm: &fields}
	c.settingsEditor = state
	c.loadQueryHotkeySuggestions(state)
	require.Nil(t, state.suggestions)
	state.definition.Value.Key = "QueryHotkeys"
	for _, dismiss := range []bool{true, false} {
		c.loadQueryHotkeySuggestions(state)
		c.updateQueryHotkeySuggestions(state, 0)
		require.True(t, state.suggestions.pending)
		if dismiss {
			c.closeHotkeySuggestions()
		}
		select {
		case apply := <-reply:
			apply()
		case <-time.After(3 * time.Second):
			t.Fatal("catalog did not return")
		}
		if dismiss {
			require.Nil(t, state.suggestions.menu)
		} else {
			require.NotNil(t, state.suggestions.menu)
			require.Equal(t, "faces ", state.suggestions.menu.items[0].query)
		}
	}
}

func TestQueryHotkeySuggestionNarrowViewport(t *testing.T) {
	for _, scale := range []float32{1, 1.5, 2} {
		host := w.NewHost(func(frame ui.FrameInfo) w.Widget {
			return v.HotkeySuggestions(v.HotkeySuggestionProps{
				Width: frame.Size.Width, Height: frame.Size.Height, Theme: settingsPalette(), Count: 100, Selected: 97,
				Anchor: ui.Rect{X: 50, Y: 300, Width: 250, Height: 32},
				Item: func(i int) v.HotkeySuggestion {
					return v.HotkeySuggestion{Label: "A long translated name for a plugin command", Query: "example subcommand", Keys: []string{"Ctrl", "S"}}
				},
			})
		})
		host.AttachServices(formTableHostServices{})
		host.Frame(&ui.DisplayList{}, ui.FrameInfo{Size: ui.Size{Width: 360, Height: 380}, PixelSize: ui.PixelSize{Width: int(360 * scale), Height: int(380 * scale)}, Scale: scale})
		menu, ok := host.BoundsForKey(v.HotkeySuggestionMenuKey)
		require.True(t, ok)
		require.LessOrEqual(t, menu.Y+menu.Height, float32(300))
		require.Equal(t, float32(250), menu.Width)
		require.GreaterOrEqual(t, menu.Y, float32(12))
	}
}

// The default store route opens the catalog. A custom route must keep the
// configured keyword, including when the user types the command themselves.
func TestQueryHotkeySuggestionStore(t *testing.T) {
	tr := func(key string) string { return key }
	plugins := []contract.QueryHotkeyPlugin{{SystemNameKey: "i18n:plugin_wpm_plugin_name", Entries: []contract.QueryHotkeyEntry{
		{Query: "wpm "}, {Query: "store "}, {Query: "wpm install ", Command: "install", Hotkey: "alt+i"},
	}}}
	choices := queryHotkeyChoices(plugins, "", false, tr)
	require.Equal(t, "store install ", choices[0].query)
	require.Equal(t, "alt+i", choices[0].hotkey)
	require.Equal(t, "wpm install ", queryHotkeyChoices(plugins, "wpm in", false, tr)[0].query)
	plugins[0].Entries = []contract.QueryHotkeyEntry{{Query: "catalog "}, {Query: "catalog install ", Command: "install"}}
	require.Equal(t, "catalog install ", queryHotkeyChoices(plugins, "", false, tr)[0].query)
}
