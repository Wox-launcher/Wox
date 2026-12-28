package view

import (
	"fmt"
	"testing"

	woxcomponent "wox/ui/launcher/component"
	previewview "wox/ui/launcher/view/preview"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
)

// TestThemeEditorSharedChatSendStaysVisible covers the shared composer at narrow widths and multiple lines.
func TestThemeEditorSharedChatSendStaysVisible(t *testing.T) {
	for _, width := range []float32{500, 800} {
		for _, prompt := range []string{"Round the corners", "one\ntwo\nthree\nfour\nfive"} {
			paneWidth, paneHeight := ThemeEditorInspectorSize(width, 640, false, woxcomponent.ControlTheme{})
			inputHeight := previewview.ChatComposerHeightForLines(0, previewview.ChatComposerVisibleLines(prompt, paneWidth-20, nil, nil))
			chatProps := previewview.ChatPreviewProps{Key: "theme-editor-ai", Width: paneWidth, Height: paneHeight - 40,
				Messages: previewview.ChatMessagesProps{Width: paneWidth - 20, Height: paneHeight - 40 - inputHeight - 14},
				Input:    previewview.ChatInputProps{Key: "theme-editor-ai", Width: paneWidth - 20, Height: inputHeight, Editing: woxui.TextEditingState{Text: prompt}, Model: "Model", ModelWidth: 120, ActionLabel: "Send"}}
			props := ThemeEditorSettingsProps{Width: width, Height: 640, AIExpanded: true,
				AIAssistant: previewview.ChatConversation(previewview.ChatConversationProps{ChatPreviewProps: chatProps})}
			host := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget { return ThemeEditorSettingsView(props) })
			host.AttachServices(settingsWindowHostServices{})
			host.Frame(&woxui.DisplayList{}, woxui.FrameInfo{Size: woxui.Size{Width: width, Height: 640}, Scale: 1.5, PixelSize: woxui.PixelSize{Width: int(width * 1.5), Height: 960}})
			bounds, ok := host.BoundsForKey("chat-send-theme-editor-ai")
			if !ok || bounds.Y+bounds.Height > 640 || bounds.X+bounds.Width > width || (width >= 760 && bounds.X < width-340) {
				t.Fatalf("send outside pane: width=%v bounds=%+v", width, bounds)
			}
			if _, visible := host.BoundsForKey("theme-editor-search"); visible {
				t.Fatal("property search must be hidden while chatting")
			}
			modeBounds, modeVisible := host.BoundsForKey("theme-editor-mode-1")
			if !modeVisible {
				t.Fatal("AI mode switch must remain visible in chat")
			}
			props.AIExpanded = false
			props.AIAssistant = nil
			host.Frame(&woxui.DisplayList{}, woxui.FrameInfo{Size: woxui.Size{Width: width, Height: 640}, Scale: 1.5, PixelSize: woxui.PixelSize{Width: int(width * 1.5), Height: 960}})
			if _, visible := host.BoundsForKey("theme-editor-search"); visible {
				t.Fatal("property search must remain removed in editing mode")
			}
			if bounds, visible := host.BoundsForKey("theme-editor-mode-1"); !visible || bounds != modeBounds {
				t.Fatal("mode switch moved when returning to properties")
			}
			host.Dispose()
		}
	}
}

// TestThemeEditorFieldErrorPlacement keeps validation beside the value that needs correction.
func TestThemeEditorFieldErrorPlacement(t *testing.T) {
	row := themeEditorPropertyRow(ThemeEditorSettingsProps{}, ThemeEditorColorToken{Key: "AppBorderRadius", Numeric: true, Value: "bad", Error: "Enter a non-negative whole number."}, 324).(woxwidget.Container).Child.(woxwidget.Flex)
	if len(row.Children) != 3 || row.Children[2].(woxwidget.TextBlock).Value != "Enter a non-negative whole number." {
		t.Fatal("validation must follow the input controls")
	}
}

// Tap the actual header or tab so tests exercise the retained editor state.
func tapThemeEditor(t *testing.T, host *woxwidget.Host, frame woxui.FrameInfo, id woxwidget.Key) {
	t.Helper()
	bounds, ok := host.BoundsForKey(id)
	if !ok {
		t.Fatalf("missing %s", id)
	}
	for _, kind := range []woxui.PointerEventKind{woxui.PointerDown, woxui.PointerUp} {
		host.Pointer(woxui.PointerEvent{Kind: kind, Button: woxui.PointerButtonPrimary, Position: woxui.Point{X: bounds.X + bounds.Width/2, Y: bounds.Y + bounds.Height/2}})
	}
	host.Frame(&woxui.DisplayList{}, frame)
}

// Only one group can be open, and switching tabs preserves its scroll position.
func TestThemeEditorGroupDisclosure(t *testing.T) {
	props := ThemeEditorSettingsProps{Width: 900, Height: 500, AIAssistant: woxwidget.Container{}, Groups: []ThemeEditorColorGroup{
		{Label: "Window", Tokens: []ThemeEditorColorToken{{Key: "AppBackgroundColor", Subgroup: "Appearance"}}},
		{Label: "Query", Tokens: []ThemeEditorColorToken{{Key: "QueryBoxBackgroundColor"}}},
	}}
	for i := 0; i < 10; i++ {
		props.Groups[1].Tokens = append(props.Groups[1].Tokens, ThemeEditorColorToken{Key: fmt.Sprintf("Query%d", i)})
	}
	selected := -1
	props.OnSelectGroup = func(index int) { selected = index }
	props.OnSelectAI = func(ai bool) { props.AIExpanded = ai }
	host := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget { return ThemeEditorSettingsView(props) })
	host.AttachServices(settingsWindowHostServices{})
	defer host.Dispose()
	frame := woxui.FrameInfo{Size: woxui.Size{Width: 900, Height: 500}, Scale: 1.5, PixelSize: woxui.PixelSize{Width: 1350, Height: 750}}
	host.Frame(&woxui.DisplayList{}, frame)
	check := func(window, query bool) {
		t.Helper()
		_, w := host.BoundsForKey("theme-editor-token-AppBackgroundColor")
		_, q := host.BoundsForKey("theme-editor-token-QueryBoxBackgroundColor")
		if w != window || q != query {
			t.Fatalf("expanded groups = %v, %v; want %v, %v", w, q, window, query)
		}
	}
	check(false, false)
	tapThemeEditor(t, host, frame, "theme-editor-group-0")
	check(true, false)
	tapThemeEditor(t, host, frame, "theme-editor-group-1")
	check(false, true)
	if selected != 1 {
		t.Fatal("newly opened group did not select its preview")
	}
	first, _ := host.BoundsForKey("theme-editor-group-0")
	host.Pointer(woxui.PointerEvent{Kind: woxui.PointerScroll, Position: woxui.Point{X: first.X + 20, Y: first.Y + 100}, Scroll: woxui.Point{Y: -90}})
	host.Frame(&woxui.DisplayList{}, frame)
	if bounds, ok := host.BoundsForKey("theme-editor-pinned-group-1"); !ok || bounds.Y != first.Y {
		t.Fatalf("expected query header at %g, got %+v", first.Y, bounds)
	}
	before, _ := host.BoundsForKey("theme-editor-group-1")
	tapThemeEditor(t, host, frame, "theme-editor-mode-1")
	check(false, false)
	tapThemeEditor(t, host, frame, "theme-editor-mode-0")
	check(false, true)
	if after, _ := host.BoundsForKey("theme-editor-group-1"); before != after {
		t.Fatalf("AI tab reset scroll position: %v -> %v", before, after)
	}
	tapThemeEditor(t, host, frame, "theme-editor-pinned-group-1")
	check(false, false)
	tapThemeEditor(t, host, frame, "theme-editor-group-1")
	check(false, true)
	tapThemeEditor(t, host, frame, "theme-editor-group-0")
	check(true, false)
	tapThemeEditor(t, host, frame, "theme-editor-group-0")
	check(false, false)
}

func TestThemeEditorStickyHeader(t *testing.T) {
	props := ThemeEditorSettingsProps{Groups: []ThemeEditorColorGroup{
		{Label: "Window", Tokens: []ThemeEditorColorToken{{Key: "AppBackgroundColor"}}},
		{Label: "Query", Tokens: []ThemeEditorColorToken{{Key: "QueryBoxBackgroundColor"}}},
	}}
	state := themeEditorSettingsState{expandedGroup: 1, groupTops: []float32{0, 40}}
	for _, offset := range []float32{0, 40, 41, 200} {
		state.scroll = woxwidget.NewScrollController(offset)
		pane := state.inspector(woxwidget.StateContext{}, props, 340, 500).(woxwidget.Flex).Children[0].(woxwidget.Stack)
		if _, ok := pane.Children[0].Child.(woxwidget.Stateful); !ok {
			t.Fatal("scroll subtree changed identity")
		}
		if (len(pane.Children) == 2) != (offset > 40) {
			t.Fatalf("incorrect sticky header at offset %v", offset)
		}
		if len(pane.Children) == 2 && pane.Children[1].Child.(woxwidget.Container).Color.A != 255 {
			t.Fatal("sticky header must hide the scrolling labels beneath it")
		}
	}
	row := themeEditorPropertyRow(props, props.Groups[0].Tokens[0], 324).(woxwidget.Container).Child.(woxwidget.Flex)
	if len(row.Children) != 2 {
		t.Fatal("background must only show label and color controls")
	}
}

func TestThemeEditorColorSwatchOpensPicker(t *testing.T) {
	selected := ""
	props := ThemeEditorSettingsProps{OnEditToken: func(key string) { selected = key }}
	row := themeEditorPropertyRow(props, ThemeEditorColorToken{Key: "AppBackgroundColor"}, 324).(woxwidget.Container).Child.(woxwidget.Flex)
	controls := row.Children[1].(woxwidget.Flex)
	swatch := controls.Children[0].(woxwidget.Stateful).Widget.(woxcomponent.IconButtonProps)
	swatch.OnTap()
	if selected != "AppBackgroundColor" {
		t.Fatal("swatch did not open its color picker")
	}
}

// TestThemeEditorInlineControls measures the mounted tree in logical units at multiple display scales.
func TestThemeEditorInlineControls(t *testing.T) {
	for _, width := range []float32{500, 800} {
		for _, scale := range []float32{1, 1.5, 2} {
			t.Run(fmt.Sprintf("%g/%g", width, scale), func(t *testing.T) {
				token := ThemeEditorColorToken{Key: "AppBorderWidth", Label: "Window border width", Numeric: true, Optional: true, Value: "2", Effective: "2"}
				props := ThemeEditorSettingsProps{Width: width, Height: 640, Title: "Theme", DefaultLabel: "Default", ResetLabel: "Reset", Groups: []ThemeEditorColorGroup{{Label: "Window", Tokens: []ThemeEditorColorToken{token}}}}
				props.OnChangeToken = func(key, value string) { props.Groups[0].Tokens[0].Value = value }
				host := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget { return ThemeEditorSettingsView(props) })
				host.AttachServices(settingsWindowHostServices{})
				defer host.Dispose()
				frame := woxui.FrameInfo{Size: woxui.Size{Width: width, Height: 640}, PixelSize: woxui.PixelSize{Width: int(width * scale), Height: int(640 * scale)}, Scale: scale}
				host.Frame(&woxui.DisplayList{}, frame)
				save, saveOK := host.BoundsForKey("theme-editor-save-as")
				search, searchOK := host.BoundsForKey("theme-editor-group-0")
				if !saveOK || !searchOK || save.X+save.Width != search.X+search.Width {
					t.Fatalf("save and group right edges differ: %+v, %+v", save, search)
				}
				tapThemeEditor(t, host, frame, "theme-editor-group-0")
				bounds, ok := host.BoundsForKey("theme-editor-value-AppBorderWidth")
				if !ok || bounds.Width <= 0 || bounds.X < 0 || bounds.X+bounds.Width > width || bounds.Y+bounds.Height > 640 {
					t.Fatalf("field is outside inspector: %+v", bounds)
				}
				for _, edit := range []struct {
					id          string
					action      woxui.AccessibilityAction
					value, want string
				}{
					{"theme-editor-value-AppBorderWidth", woxui.AccessibilityActionSetValue, "0", "0"},
					{"theme-editor-step-AppBorderWidth+", woxui.AccessibilityActionActivate, "", "1"},
					{"theme-editor-reset-AppBorderWidth", woxui.AccessibilityActionActivate, "", ""},
				} {
					control, exists := host.BoundsForKey(woxwidget.Key(edit.id))
					if !exists {
						t.Fatalf("missing control %s", edit.id)
					}
					if control.Height != 32 || control.Y != bounds.Y {
						t.Fatalf("control %s is not aligned with the 32-unit input: %+v, input %+v", edit.id, control, bounds)
					}
					point := woxui.Point{X: control.X + control.Width/2, Y: control.Y + control.Height/2}
					host.Pointer(woxui.PointerEvent{Kind: woxui.PointerDown, Button: woxui.PointerButtonPrimary, Position: point})
					host.Pointer(woxui.PointerEvent{Kind: woxui.PointerUp, Button: woxui.PointerButtonPrimary, Position: point})
					if edit.action == woxui.AccessibilityActionSetValue {
						host.Key(woxui.KeyEvent{Key: woxui.Key("a"), Modifiers: woxui.KeyModifierControl | woxui.KeyModifierMeta, Down: true})
						host.TextInput(woxui.TextInputEvent{Text: edit.value})
					}
					if got := props.Groups[0].Tokens[0].Value; got != edit.want {
						t.Fatalf("%s produced %q, want %q", edit.id, got, edit.want)
					}
					host.Frame(&woxui.DisplayList{}, frame)
				}
			})
		}
	}
}

func TestThemeEditorSaveActions(t *testing.T) {
	for _, editable := range []bool{false, true} {
		row := themeEditorActions(ThemeEditorSettingsProps{CanOverwrite: editable}, 324, 32).(woxwidget.Flex)
		want := 2
		if editable {
			want = 3
		}
		if len(row.Children) != want {
			t.Fatalf("editable %v: got %d actions, want %d", editable, len(row.Children), want)
		}
	}
}

func TestThemeEditorOverlaySitsBelowLauncher(t *testing.T) {
	props := ThemeEditorSettingsProps{DialogToken: "OverlayBackgroundColor", DraftTheme: woxcomponent.Theme{}}
	stage := themeEditorLivePreview(props, 900, 520).(woxwidget.Align).Child.(woxwidget.Stack)
	var column woxwidget.Flex
	found := false
	for _, child := range stage.Children {
		aligned, ok := child.Child.(woxwidget.Align)
		if !ok {
			continue
		}
		column, found = aligned.Child.(woxwidget.Flex)
		break
	}
	if !found || column.Axis != woxwidget.Vertical || len(column.Children) != 2 {
		t.Fatal("overlay sample must sit under the launcher demo")
	}
}

// TestThemeEditorPreviewLocatorBounds follows the same body and tag geometry as PreviewView.
func TestThemeEditorPreviewLocatorBounds(t *testing.T) {
	color := woxui.Color{R: 70, A: 90}
	for _, size := range [][2]float32{{702, 344}, {560, 360}} {
		for _, token := range []string{"PreviewBackgroundColor", "PreviewBorderColor", "PreviewTagFontColor", "PreviewTagBackgroundColor", "PreviewTagBorderColor", "PreviewPropertyTitleColor", "PreviewPropertyContentColor"} {
			t.Run(token, func(t *testing.T) {
				props := ThemeEditorSettingsProps{ActiveGroup: 3, FlashToken: token, DraftTheme: woxcomponent.Theme{PreviewTagFontColor: &color}}
				demo := themeEditorPreviewWindow(props, size[0], size[1]).(woxwidget.Clip).Child.(woxwidget.Stack)
				clip := demo.Children[len(demo.Children)-3].Child.(woxwidget.Clip)
				panel := clip.Child.(woxwidget.Stack)
				if panel.Width != clip.Width || panel.Height != clip.Height {
					t.Fatal("preview content exceeds its launcher viewport")
				}
				layout := previewview.ResolvePreviewLayout(panel.Width, panel.Height, true, props.DraftTheme, false)
				shell := panel.Children[0].Child.(woxwidget.Container)
				slots := shell.Child.(woxwidget.Stack).Children
				if token == "PreviewPropertyTitleColor" || token == "PreviewPropertyContentColor" {
					if len(panel.Children) != 2 {
						t.Fatal("v2 property locator must not highlight footer tags")
					}
					body := slots[0].Child.(woxwidget.Container).Child.(woxwidget.Clip).Child.(woxwidget.Container).Child.(woxwidget.Flex)
					property := body.Children[2].(woxwidget.Flex)
					if property.Axis != woxwidget.Horizontal || property.Gap != 10 {
						t.Fatal("metadata must match the label/value row in file previews")
					}
					index := 0
					if token == "PreviewPropertyContentColor" {
						index = 1
					}
					if _, ok := property.Children[index].(woxwidget.Stack); !ok {
						t.Fatal("property locator missed its body label/value")
					}
					return
				}
				marker := panel.Children[2]
				overlay := marker.Child.(woxwidget.Stack)
				wantTop, wantHeight := shell.Padding.Top, layout.BodyHeight+2
				if token != "PreviewBackgroundColor" && token != "PreviewBorderColor" {
					wantTop += slots[1].Top
					wantHeight = slots[1].Child.(woxwidget.ScrollView).Height
				}
				if marker.Left != shell.Padding.Left || marker.Top != wantTop || overlay.Width != layout.InnerWidth || overlay.Height != wantHeight || marker.Top+overlay.Height > clip.Height {
					t.Fatal("locator does not match the visible preview surface/tag strip")
				}
			})
		}
	}
}

// TestThemeEditorInspectorLayout checks both responsive modes and vertical property overflow.
func TestThemeEditorInspectorLayout(t *testing.T) {
	for _, width := range []float32{500, 759, 760, 1000} {
		props := ThemeEditorSettingsProps{Width: width, Height: 640, Groups: []ThemeEditorColorGroup{{Label: "Window", Tokens: []ThemeEditorColorToken{{Key: "AppBorderWidth", Numeric: true, Value: "0"}}}}}
		state := themeEditorSettingsState{expandedGroup: 0}
		tree := state.Build(woxwidget.StateContext{}, props).(woxwidget.Flex)
		body := tree.Children[len(tree.Children)-1].(woxwidget.Flex)
		want := woxwidget.Vertical
		if width >= 760 {
			want = woxwidget.Horizontal
		}
		if body.Axis != want {
			t.Fatalf("width %v: axis %v, want %v", width, body.Axis, want)
		}
		inspector := body.Children[len(body.Children)-1].(woxwidget.Flex).Children[1].(woxwidget.Container).Child.(woxwidget.Flex)
		scroll := inspector.Children[0].(woxwidget.Stack).Children[0].Child.(woxwidget.Stateful).Widget.(woxcomponent.ScrollViewProps)
		if scroll.Horizontal || scroll.Height <= 140 {
			t.Fatalf("inspector has no usable vertical viewport: %#v", scroll)
		}
		content := scroll.Content.(woxwidget.Flex)
		if content.Axis != woxwidget.Vertical || len(content.Children) != 3 {
			t.Fatal("expected header, property and divider")
		}
	}
}

// TestThemeEditorLinkedPadding preserves asymmetric drafts until linking is explicitly requested.
func TestThemeEditorLinkedPadding(t *testing.T) {
	for _, asymmetric := range []bool{false, true} {
		tokens := []ThemeEditorColorToken{}
		for _, side := range []string{"Left", "Top", "Right", "Bottom"} {
			value := "10"
			if asymmetric && side == "Top" {
				value = "20"
			}
			tokens = append(tokens, ThemeEditorColorToken{Key: "AppPadding" + side, Label: side, Numeric: true, Optional: true, Value: value, Effective: value})
		}
		var edit map[string]string
		props := ThemeEditorSettingsProps{Groups: []ThemeEditorColorGroup{{Tokens: tokens}}, OnChangeTokens: func(values map[string]string) { edit = values }}
		state := themeEditorSettingsState{expandedGroup: 0}
		inspector := state.inspector(woxwidget.StateContext{}, props, 340, 500).(woxwidget.Flex)
		rows := inspector.Children[0].(woxwidget.Stack).Children[0].Child.(woxwidget.Stateful).Widget.(woxcomponent.ScrollViewProps).Content.(woxwidget.Flex).Children
		want := 4
		if asymmetric {
			want = 7
		}
		if len(rows) != want || edit != nil {
			t.Fatal("building padding controls changed values or hid asymmetric sides")
		}
		if !asymmetric {
			field := rows[2].(woxwidget.Container).Child.(woxwidget.Flex).Children[1].(woxwidget.Flex).Children[0].(woxwidget.Container).Child.(woxwidget.Flex).Children[2].(woxwidget.Stateful).Widget.(woxcomponent.TextFieldProps)
			field.OnChanged("0")
			if len(edit) != 4 {
				t.Fatal("linked edit did not update all four sides atomically")
			}
			for _, value := range edit {
				if value != "0" {
					t.Fatal("linked edit lost explicit zero")
				}
			}
		}
	}
}

func TestThemeEditorUsesCompleteLauncherDemo(t *testing.T) {
	preview := themeEditorPreviewWindow(ThemeEditorSettingsProps{
		DraftTheme:   woxcomponent.Theme{QueryText: woxui.Color{A: 255}},
		PreviewQuery: "design", PreviewResults: [3]woxcomponent.LauncherDemoResult{{Title: "Design", Subtitle: "~/Documents/Design", Selected: true, Tail: "Folder"}, {Title: "Design guidelines.pdf", Subtitle: "~/Downloads"}, {Title: "Figma", Subtitle: "Applications", Tail: "App"}},
		ToolbarCopyLabel: "Copy", ToolbarMoreLabel: "Actions",
	}, 600, 320).(woxwidget.Clip)
	children := preview.Child.(woxwidget.Stack).Children
	query := children[2].Child.(woxwidget.Container)
	result := children[3].Child.(woxwidget.Container)
	toolbar := children[len(children)-2].Child.(woxwidget.Container)

	if query.Height != 55 || result.Height != 56 || toolbar.Height != 40 {
		t.Fatalf("shared launcher demo metrics = query %v, result %v, toolbar %v", query.Height, result.Height, toolbar.Height)
	}
	accessories := query.Child.(woxwidget.Flex).Children[1].(woxwidget.Flex)
	if len(accessories.Children) != 2 {
		t.Fatalf("theme demo query accessories = %d, want attention and glance", len(accessories.Children))
	}
	for _, accessory := range accessories.Children {
		aligned := accessory.(woxwidget.Container).Child.(woxwidget.Align)
		if aligned.Height != 30 || aligned.Vertical != 0.5 {
			t.Fatal("preview accessories must center their content in the same 30-unit slot")
		}
	}
	attentionRow := accessories.Children[0].(woxwidget.Container).Child.(woxwidget.Align).Child.(woxwidget.Flex)
	iconColor, _, _, _ := (woxcomponent.Theme{QueryText: woxui.Color{A: 255}}).AttentionBadgeColors(false)
	wantIcon := woxcomponent.NotificationGlyph(16, iconColor).(woxwidget.Image)
	if attentionRow.Children[0].(woxwidget.Image).Source != wantIcon.Source {
		t.Fatal("preview Attention icon differs from the launcher notification icon")
	}
	timeText := accessories.Children[1].(woxwidget.Container).Child.(woxwidget.Align).Child.(woxwidget.Flex).Children[1].(woxwidget.Text).Value
	if len(timeText) != 5 || timeText[2] != ':' {
		t.Fatalf("theme demo Glance = %q, want current HH:MM time", timeText)
	}
	firstRow := children[3].Child.(woxwidget.Container).Child.(woxwidget.Flex)
	secondRow := children[4].Child.(woxwidget.Container).Child.(woxwidget.Flex)
	thirdRow := children[5].Child.(woxwidget.Container).Child.(woxwidget.Flex)
	if len(firstRow.Children) != 3 || len(secondRow.Children) != 2 || len(thirdRow.Children) != 3 {
		t.Fatalf("theme demo result tag slots = %d/%d/%d, want meaningful/none/meaningful diversity", len(firstRow.Children), len(secondRow.Children), len(thirdRow.Children))
	}
}

func TestThemeEditorMapsTokensToSemanticDemoHighlights(t *testing.T) {
	tests := map[string]woxcomponent.LauncherDemoHighlightTarget{
		"QueryBoxFontColor":               woxcomponent.LauncherDemoHighlightQueryText,
		"ResultItemSubTitleColor":         woxcomponent.LauncherDemoHighlightResultSubtitle,
		"ResultItemTailTextColor":         woxcomponent.LauncherDemoHighlightResultTail,
		"ResultItemActiveBackgroundColor": woxcomponent.LauncherDemoHighlightSelectedBackground,
		"ResultItemActiveTailTextColor":   woxcomponent.LauncherDemoHighlightSelectedTail,
		"ActionItemActiveFontColor":       woxcomponent.LauncherDemoHighlightActionSelectedText,
		"ToolbarFontColor":                woxcomponent.LauncherDemoHighlightToolbarText,
		"ToolbarHotkeyFontColor":          woxcomponent.LauncherDemoHighlightHotkey,
		"ToolbarHotkeyBackgroundColor":    woxcomponent.LauncherDemoHighlightHotkey,
		"ToolbarHotkeyBorderColor":        woxcomponent.LauncherDemoHighlightHotkey,
	}
	for token, want := range tests {
		if got := themeEditorDemoHighlightTarget(token); got != want {
			t.Fatalf("highlight target for %s = %v, want %v", token, got, want)
		}
	}
}

func TestThemeEditorPropertyLabelOmitsVisibleScope(t *testing.T) {
	for _, test := range []struct{ label, group, section, want string }{
		{"Content panel background", "Window", "Content panel", "Background"},
		{"Content panel · inset", "Window", "Content panel", "Inset"},
		{"Content panel · corner radius", "Window", "Content panel", "Corner radius"},
		{"内容面板背景", "窗口", "内容面板", "背景"},
		{"Glance hover background", "Query box", "Glance", "Hover background"},
		{"Action panel · border width", "Action panel", "Appearance", "Border width"},
		{"Selected keycap text", "Action panel", "Rows and selection", "Selected keycap text"},
	} {
		if got := themeEditorPropertyLabel(test.label, test.group, test.section); got != test.want {
			t.Errorf("%q: got %q, want %q", test.label, got, test.want)
		}
	}
}

// TestThemeEditorMaterialSteps covers fractional input, boundary clamping, and integer isolation.
func TestThemeEditorMaterialSteps(t *testing.T) {
	material := ThemeEditorColorToken{Numeric: true, NumericStep: .1, NumericMax: 2}
	for _, tc := range []struct {
		value string
		delta int
		want  string
		valid bool
	}{
		{"0.3", 0, "0.3", true}, {"0.2", 1, "0.3", true}, {"0.3", -1, "0.2", true},
		{"1.95", 1, "2", true}, {"0.05", -1, "0", true}, {"2", 1, "", false}, {"0", -1, "", false},
		{"NaN", 0, "", false}, {"Inf", 0, "", false}, {"2.1", 0, "", false}, {"-0.1", 0, "", false},
	} {
		got, valid := themeEditorNumberStep(material, tc.value, tc.delta)
		if got != tc.want || valid != tc.valid {
			t.Fatalf("step(%q,%d) = %q,%v; want %q,%v", tc.value, tc.delta, got, valid, tc.want, tc.valid)
		}
	}
	if _, valid := themeEditorNumberStep(ThemeEditorColorToken{Numeric: true}, "0.3", 0); valid {
		t.Fatal("geometry accepted fractional input")
	}
}

// TestThemeEditorMaterialButtons exercises the mounted controls rather than only parsing helpers.
func TestThemeEditorMaterialButtons(t *testing.T) {
	token := ThemeEditorColorToken{Key: "ToolbarBlurBrightness", Label: "Brightness", Numeric: true, NumericStep: .1, NumericMax: 2, Value: "0.3"}
	props := ThemeEditorSettingsProps{Width: 800, Height: 640, Groups: []ThemeEditorColorGroup{{Label: "Toolbar", Tokens: []ThemeEditorColorToken{token}}}}
	props.OnChangeToken = func(key, value string) { props.Groups[0].Tokens[0].Value = value }
	host := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget { return ThemeEditorSettingsView(props) })
	host.AttachServices(settingsWindowHostServices{})
	defer host.Dispose()
	frame := woxui.FrameInfo{Size: woxui.Size{Width: 800, Height: 640}, PixelSize: woxui.PixelSize{Width: 1200, Height: 960}, Scale: 1.5}
	host.Frame(&woxui.DisplayList{}, frame)
	tapThemeEditor(t, host, frame, "theme-editor-group-0")
	for _, tc := range []struct{ value, suffix, want string }{{"0.3", "+", "0.4"}, {"0.3", "−", "0.2"}, {"2", "+", "2"}, {"0", "−", "0"}} {
		props.Groups[0].Tokens[0].Value = tc.value
		host.Frame(&woxui.DisplayList{}, frame)
		bounds, ok := host.BoundsForKey(woxwidget.Key("theme-editor-step-ToolbarBlurBrightness" + tc.suffix))
		if !ok {
			t.Fatal("missing material step button")
		}
		point := woxui.Point{X: bounds.X + bounds.Width/2, Y: bounds.Y + bounds.Height/2}
		host.Pointer(woxui.PointerEvent{Kind: woxui.PointerDown, Button: woxui.PointerButtonPrimary, Position: point})
		host.Pointer(woxui.PointerEvent{Kind: woxui.PointerUp, Button: woxui.PointerButtonPrimary, Position: point})
		if got := props.Groups[0].Tokens[0].Value; got != tc.want {
			t.Fatalf("%s%s = %s; want %s", tc.value, tc.suffix, got, tc.want)
		}
	}
}

// A draft becomes explicit on the first edit. Its controls must stay under the pointer.
func TestThemeEditorValueColumnsAtEachDensity(t *testing.T) {
	for _, density := range []float32{.9, 1, 1.1, 1.2} {
		theme := woxcomponent.ControlTheme{DensityScale: density}
		tokens := []ThemeEditorColorToken{
			{Key: "AppBackgroundColor", Label: "Background", Effective: "#00000000", Optional: true},
			{Key: "AppContentInset", Label: "Inset", Numeric: true, Optional: true, Effective: "0"},
			{Key: "AppBorderRadius", Label: "Radius", Numeric: true, Optional: true, Effective: "10"},
		}
		props := ThemeEditorSettingsProps{Theme: theme, Width: 900, Height: 670, DefaultLabel: "Inherited", Groups: []ThemeEditorColorGroup{{Label: "Window", Tokens: tokens}}}
		selected := ""
		props.OnEditToken = func(key string) { selected = key }
		host := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget { return ThemeEditorSettingsView(props) })
		host.AttachServices(translatedLabelHostServices{})
		frame := woxui.FrameInfo{Size: woxui.Size{Width: 900, Height: 670}, Scale: 1.5, PixelSize: woxui.PixelSize{Width: 1350, Height: 1005}}
		host.Frame(&woxui.DisplayList{}, frame)
		bounds := func(id string) woxui.Rect {
			t.Helper()
			r, ok := host.BoundsForKey(woxwidget.Key("theme-editor-" + id))
			if !ok || r.Height != theme.Scaled(32) {
				t.Fatalf("density %v %s = %+v", density, id, r)
			}
			return r
		}
		tapThemeEditor(t, host, frame, "theme-editor-group-0")
		color := bounds("token-AppBackgroundColor")
		for _, x := range []float32{color.X + 10, color.X + color.Width/2} {
			selected = ""
			for _, kind := range []woxui.PointerEventKind{woxui.PointerDown, woxui.PointerUp} {
				host.Pointer(woxui.PointerEvent{Kind: kind, Button: woxui.PointerButtonPrimary, Position: woxui.Point{X: x, Y: color.Y + color.Height/2}})
			}
			if selected != "AppBackgroundColor" {
				t.Fatalf("color picker did not open at %g", x)
			}
		}
		reset := bounds("reset-AppBackgroundColor")
		for _, key := range []string{"AppContentInset", "AppBorderRadius"} {
			minus, plus := bounds("step-"+key+"−"), bounds("step-"+key+"+")
			if minus.X != color.X || plus.X+plus.Width != color.X+color.Width || bounds("reset-"+key).X != reset.X {
				t.Fatalf("misaligned %s at %g", key, density)
			}
		}
		plus := bounds("step-AppContentInset+")
		tokens[1].Value = "1"
		host.Frame(&woxui.DisplayList{}, frame)
		if after := bounds("step-AppContentInset+"); after != plus {
			t.Fatalf("step moved from %v to %v", plus, after)
		}
		host.Dispose()
	}
}

// The editor must construct the preview body after the demo installs its
// playback callbacks, even when the source set contains no static images.
func TestThemeEditorPreviewUsesBoundLayers(t *testing.T) {
	var back, front int
	source := &woxcomponent.ThemeSurfaceSet{}
	source.Preview = func(p woxcomponent.LauncherDemoProps) woxwidget.Clip {
		p.Theme.Surfaces = &woxcomponent.ThemeSurfaceSet{Items: map[string]*woxwidget.ImageSurface{
			"Preview": {Underlay: func(_ *woxui.DisplayList, _ woxui.Rect, _ float32) { back++ }, Overlay: func(_ *woxui.DisplayList, _ woxui.Rect, _ float32) { front++ }},
		}}
		return woxcomponent.LauncherDemoWindow(p)
	}
	props := ThemeEditorSettingsProps{ActiveGroup: 3, DraftTheme: woxcomponent.Theme{Surfaces: source}, PreviewQuery: "sample"}
	host := woxwidget.NewHost(func(frame woxui.FrameInfo) woxwidget.Widget {
		return themeEditorPreviewWindow(props, frame.Size.Width, frame.Size.Height)
	})
	host.AttachServices(settingsWindowHostServices{})
	defer host.Dispose()
	host.Frame(&woxui.DisplayList{}, woxui.FrameInfo{Size: woxui.Size{Width: 750, Height: 460}, Scale: 1.25})
	if back != 1 || front != 1 {
		t.Fatalf("preview layers painted %d/%d times", back, front)
	}
}
