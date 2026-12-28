package launcher

import (
	"testing"
	"time"

	"wox/common"
	v "wox/ui/launcher/view"
	ui "wox/ui/runtime"
	w "wox/ui/widget"

	"github.com/stretchr/testify/require"
)

// Use the actual General table definitions and deliver the catalog after the editor has opened.
func TestGeneralQuerySuggestions(t *testing.T) {
	for _, table := range newGeneralQuerySettingsForm(settingsData{}).definitions {
		t.Run(table.Value.Key, func(t *testing.T) {
			a := bindTestApp(&App{lifecycleCtx: t.Context()})
			c := &a.formTables
			c.targetCurrent = func(*formFieldsState) bool { return true }
			c.updateSettingsText = func(bool) {}
			c.imageForSurface = func(woxImage, int, ui.Color) *ui.Image { return nil }
			c.imageForTint = func(woxImage, *ui.Color, int) *ui.Image { return nil }
			c.services = testQueryHotkeyService{}
			reply := make(chan func(), 1)
			c.runOnUI = func(_ string, fn func()) error { reply <- fn; return nil }
			state := &formTableEditorState{definition: table, deletePending: -1}
			c.settingsEditor = state
			c.beginFormTableRowEdit(-1, true, false)
			s := state.suggestions
			require.NotNil(t, s)
			host := w.NewHost(func(frame ui.FrameInfo) w.Widget {
				return c.buildFormTableOverlay(snapshotFormTableEditorLocked(state), settingsPalette(), frame.Size.Width, frame.Size.Height, frame.Scale)
			})
			defer host.Dispose()
			a.settingsWindow.host = host
			host.AttachServices(formTableHostServices{})
			frame := func() {
				host.Frame(&ui.DisplayList{}, ui.FrameInfo{Size: ui.Size{Width: 900, Height: 640}, PixelSize: ui.PixelSize{Width: 1350, Height: 960}, Scale: 1.5})
			}
			frame()
			require.True(t, host.RequestFocus(querySuggestionFieldKey(s.index)))
			frame()
			select {
			case apply := <-reply:
				apply()
			case <-time.After(3 * time.Second):
				t.Fatal("no catalog")
			}
			s.plugins[0].Icon = common.NewWoxImageEmoji("😃")
			s.plugins[1].Icon = common.NewWoxImageEmoji("📋")
			frame()
			_, visible := host.BoundsForKey(v.HotkeySuggestionMenuKey)
			if table.queryEditor == trayQueryEditor {
				require.False(t, visible, "initial focus and late catalog arrival must leave the tray editor unobstructed")
				key := querySuggestionFieldKey(s.index)
				require.True(t, host.HasFocus(key))
				field, ok := host.BoundsForKey(key)
				require.True(t, ok)
				for _, kind := range []ui.PointerEventKind{ui.PointerDown, ui.PointerUp} {
					event := ui.PointerEvent{Kind: kind, Button: ui.PointerButtonPrimary, Position: ui.Point{X: field.X + 12, Y: field.Y + 12}}
					host.Pointer(event)
					a.settingsWindow.finishSettingsPointer(event)
				}
				frame()
				_, visible = host.BoundsForKey(v.HotkeySuggestionMenuKey)
			}
			require.True(t, visible)
			fields := state.rowForm
			typeText := func(text string) {
				t.Helper()
				fields.editor.SelectAll()
				require.True(t, host.TextInput(ui.TextInputEvent{Kind: ui.TextInputCommit, Text: text}))
				frame()
			}
			choose := func(text string) {
				t.Helper()
				typeText(text)
				require.NotNil(t, s.menu)
				require.Equal(t, 0, s.menu.selected)
				require.False(t, s.menu.showHotkeys)
				require.True(t, host.Key(ui.KeyEvent{Down: true, Key: ui.KeyEnter}))
				frame()
				require.Nil(t, s.menu)
			}
			typeText("custom query that does not match")
			require.Nil(t, s.menu)
			choose("biaoqing")
			if table.Value.Key == "QueryAliases" {
				require.Equal(t, "faces", fields.values["Query"])
				require.NotContains(t, fields.values, "Icon")
				require.True(t, host.RequestFocus(querySuggestionFieldKey(0)))
				frame()
				typeText("sm")
				require.Nil(t, s.menu)
				require.Equal(t, "sm", fields.values["Shortcut"])
				disabled, ok := host.BoundsForKey("form-table-row-2")
				require.True(t, ok)
				preview := map[string]ui.AccessibilityNode{}
				for _, node := range host.Snapshot().Tree.Nodes {
					preview[node.AutomationID] = node
				}
				input := preview["query-alias-example-input"]
				require.Greater(t, input.Bounds.Y, disabled.Y+disabled.Height)
				require.Equal(t, "sm Wox", input.Value)
				require.Equal(t, "faces Wox", preview["query-alias-example-expanded"].Value)
				return
			}
			query, ok := host.BoundsForKey("form-table-row-1")
			require.True(t, ok)
			icon, ok := host.BoundsForKey("form-table-row-0")
			require.True(t, ok)
			require.Less(t, query.Y, icon.Y)
			require.Equal(t, "faces ", fields.values["Query"])
			require.Equal(t, "😃", fields.values["Icon"])
			choose("clipboard")
			require.Equal(t, "cb ", fields.values["Query"])
			require.Equal(t, "📋", fields.values["Icon"])
			fields.values["Icon"] = "🌙"
			choose("表情")
			require.Equal(t, "🌙", fields.values["Icon"])
			require.Empty(t, validateFormTableRow(table, fields, nil, -1))
			require.True(t, state.collapsedGroups["advanced"])
			_, visible = host.BoundsForKey("form-table-row-2")
			require.False(t, visible)
			c.toggleFormTableRowGroup("advanced")
			frame()
			_, visible = host.BoundsForKey("form-table-row-2")
			require.True(t, visible)
			fields.values["Width"] = "450"
			fields.values["HideQueryBox"] = "true"
			c.toggleFormTableRowGroup("advanced")
			saved := formTableRowFromFields(table, fields, nil)
			require.Equal(t, 450, saved["Width"])
			require.Equal(t, true, saved["HideQueryBox"])
			require.Equal(t, "faces ", saved["Query"])
		})
	}
}

func TestQueryAliasExample(t *testing.T) {
	for _, tt := range []struct{ alias, query, input, expanded string }{
		{"", "", "si awake", "store install awake"},
		{"si", "store install", "si awake", "store install awake"},
		{"e", "emoji", "e rocket", "emoji rocket"},
		{"n", "notes", "n Wox", "notes Wox"},
		{"q", "find {0} in {1}", "q Wox 2", "find Wox in 2"},
		{"q", "{0} / {0}", "q Wox", "Wox / Wox"},
	} {
		input, expanded := queryAliasExample(tt.alias, tt.query)
		require.Equal(t, tt.input, input)
		require.Equal(t, tt.expanded, expanded)
	}
}

// A tray item opened for editing already has a user-owned icon.
func TestTrayQuerySuggestionKeepsSavedIcon(t *testing.T) {
	app := trayQueryEditorTestApp(t)
	c := &app.formTables
	state := c.settingsEditor
	index := state.rowForm.focused
	s := &queryHotkeySuggestions{index: index, plugins: testHotkeyPlugins()}
	s.plugins[0].Icon = common.NewWoxImageEmoji("😃")
	state.suggestions = s
	c.focusFormTableRowField(index)
	require.Nil(t, s.menu, "editing a saved tray query should not open suggestions on focus")
	c.setFormTableRowText(index, "emoji")
	require.NotNil(t, s.menu)
	c.chooseHotkeySuggestion(0)
	require.Equal(t, "faces ", state.rowForm.values["Query"])
	require.Equal(t, "📋", state.rowForm.values["Icon"])
	state.rowForm.values["MaxResultCount"] = "18"
	c.saveFormTableRowEdit()
	require.NotEmpty(t, state.fieldErrors["MaxResultCount"])
	require.False(t, state.collapsedGroups["advanced"])
}
