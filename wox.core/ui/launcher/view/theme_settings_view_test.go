package view

import (
	"fmt"
	"runtime"
	"testing"

	"wox/common"
	woxcomponent "wox/ui/launcher/component"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
)

// Exercise the narrowest catalog with all four toolbar actions visible and no matching rows.
func TestThemeListCreateAutoBesideSearch(t *testing.T) {
	const width = woxcomponent.SettingsCatalogListMinWidth
	var hint, tapped string
	props := ThemeSettingsProps{
		Mode: "installed", SearchPlaceholder: "Search themes", Search: woxui.TextEditingState{Text: "no matches"},
		CreateAutoLabel: "New Auto theme", CreateAutoIcon: &woxui.Image{}, LocateLabel: "Locate current theme", LocateIcon: &woxui.Image{},
		OnClear:     func() { tapped = "theme-search-clear" },
		FilterLabel: "Filter...", FilterIcon: &woxui.Image{}, OnFilter: func() { tapped = "theme-filter" },
		OnLocateCurrent: func() { tapped = "theme-locate-current" },
		OnCreateAuto:    func() { tapped = "theme-create-auto" },
		OnTooltip: func(inside bool, label string, _ woxui.Rect) {
			if inside {
				hint = label
			} else {
				hint = ""
			}
		},
	}
	host := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget { return themeList(props, width, 400) })
	defer host.Dispose()
	host.AttachServices(translatedLabelHostServices{})
	frame := woxui.FrameInfo{Size: woxui.Size{Width: width, Height: 400}, Scale: 2, PixelSize: woxui.PixelSize{Width: int(width * 2), Height: 800}}
	host.Frame(&woxui.DisplayList{}, frame)
	search, found := host.BoundsForKey("theme-search")
	create, ok := host.BoundsForKey("theme-create-auto")
	if !found || !ok || create.Width != 40 || create.Height != search.Height || create.Y != search.Y || create.X != search.X+search.Width+8 || create.X+create.Width != width {
		t.Fatalf("search = %+v, create = %+v", search, create)
	}
	for _, id := range []woxwidget.Key{"theme-search-clear", "theme-locate-current", "theme-filter", "theme-create-auto"} {
		bounds, ok := host.BoundsForKey(id)
		if !ok {
			t.Fatalf("missing %s", id)
		}
		pos := woxui.Point{X: bounds.X + bounds.Width/2, Y: bounds.Y + bounds.Height/2}
		host.Pointer(woxui.PointerEvent{Kind: woxui.PointerMove, Position: pos})
		if id == "theme-create-auto" && hint != props.CreateAutoLabel {
			t.Fatalf("create tooltip = %q", hint)
		}
		host.Pointer(woxui.PointerEvent{Kind: woxui.PointerDown, Button: woxui.PointerButtonPrimary, Position: pos})
		host.Pointer(woxui.PointerEvent{Kind: woxui.PointerUp, Button: woxui.PointerButtonPrimary, Position: pos})
		if tapped != string(id) || hint != "" {
			t.Fatalf("click %s activated %q with hint %q", id, tapped, hint)
		}
	}
	tapped = ""
	if !host.RequestFocus("theme-create-auto") || !host.Key(woxui.KeyEvent{Key: woxui.KeyEnter, Down: true}) || tapped != "theme-create-auto" {
		t.Fatal("create action should be keyboard accessible")
	}
	props.Mode = "store"
	host.Frame(&woxui.DisplayList{}, frame)
	if _, ok := host.BoundsForKey("theme-create-auto"); ok {
		t.Fatal("store should not expose Auto theme creation")
	}
	if search, ok := host.BoundsForKey("theme-search"); !ok || search.Width != width {
		t.Fatalf("store search should keep full width, got %+v", search)
	}
}

func TestThemeAutoSlotFollowsDiagonal(t *testing.T) {
	size := woxui.Size{Width: 100, Height: 60}
	if slot := themeAutoSlotAt(woxui.Point{X: 10, Y: 10}, size); slot != "light" {
		t.Fatalf("top-left slot = %q, want light", slot)
	}
	if slot := themeAutoSlotAt(woxui.Point{X: 90, Y: 50}, size); slot != "dark" {
		t.Fatalf("bottom-right slot = %q, want dark", slot)
	}
}

func TestThemeActionsKeepSystemAutoReadOnly(t *testing.T) {
	var edit bool
	system := themeActions(ThemeSettingsProps{
		ApplyLabel: "Apply", Theme: woxcomponent.ControlTheme{Text: woxui.Color{A: 255}},
	}, ThemeCatalogItem{IsInstalled: true, IsSystem: true, IsAuto: true})
	if len(system) != 1 || focusedControlGesture(system[0]).ID != "theme-apply" {
		t.Fatalf("system auto actions = %#v, want only apply", system)
	}
	user := themeActions(ThemeSettingsProps{
		ApplyLabel: "Apply", EditAutoLabel: "Edit", UninstallLabel: "Uninstall", OnEditAuto: func() { edit = true },
		Theme: woxcomponent.ControlTheme{Text: woxui.Color{A: 255}},
	}, ThemeCatalogItem{IsInstalled: true, IsAuto: true})
	if len(user) != 3 {
		t.Fatalf("user auto actions = %d, want apply, edit, uninstall", len(user))
	}
	focusedControlGesture(user[1]).OnTap()
	if !edit {
		t.Fatal("user auto actions should open edit")
	}
}

func TestThemeAutoEditorExposesStableAutomationIDs(t *testing.T) {
	editor := themeAutoEditor(ThemeSettingsProps{
		AutoNamePlaceholder: "Name",
		SaveAutoLabel:       "Save",
		CancelAutoLabel:     "Cancel",
		AutoEditor:          &AutoThemeEditorState{Active: true, Name: woxui.TextEditingState{Text: "Smoke Auto"}},
		Theme:               woxcomponent.ControlTheme{Text: woxui.Color{A: 255}},
	}, 640, 400).(woxwidget.Flex)
	header := editor.Children[0].(woxwidget.Container).Child.(woxwidget.Align).Child.(woxwidget.Flex)
	name := header.Children[0].(woxwidget.Expanded).Child.(woxwidget.Stateful)
	if string(name.Key) != "theme-auto-name" {
		t.Fatalf("auto name field key = %q, want theme-auto-name", name.Key)
	}
	field := name.Widget.(woxcomponent.TextFieldProps)
	if field.Height != woxcomponent.SettingsControlHeight || field.Padding.Top != 6 || field.Padding.Bottom != 6 || field.MaxLines != 1 {
		t.Fatalf("auto name field geometry = height %.0f padding %+v maxLines %d, want WoxSettingTextField", field.Height, field.Padding, field.MaxLines)
	}
	actions := header.Children[1].(woxwidget.Flex)
	if focusedControlGesture(actions.Children[0]).ID != "theme-auto-cancel" {
		t.Fatal("auto editor should expose theme-auto-cancel")
	}
	if focusedControlGesture(actions.Children[1]).ID != "theme-auto-save" {
		t.Fatal("auto editor should expose theme-auto-save")
	}
	user := themeActions(ThemeSettingsProps{
		ApplyLabel: "Apply", EditAutoLabel: "Edit", UninstallLabel: "Uninstall",
		OnEditAuto: func() {}, Theme: woxcomponent.ControlTheme{Text: woxui.Color{A: 255}},
	}, ThemeCatalogItem{IsInstalled: true, IsAuto: true})
	if focusedControlGesture(user[0]).ID != "theme-apply" || focusedControlGesture(user[2]).ID != "theme-uninstall" {
		t.Fatal("user auto actions should expose theme-apply and theme-uninstall")
	}
}

func TestThemeAutoPreviewShowsEditButtons(t *testing.T) {
	var slot string
	overlay := themeAutoSlotEditOverlay(ThemeSettingsProps{
		ModifyAutoLabel: "Modify",
		OnAutoEditSlot:  func(value string) { slot = value },
		Theme:           woxcomponent.ControlTheme{Text: woxui.Color{A: 255}},
	}, woxwidget.Stack{Width: 200, Height: 120},
		woxcomponent.Theme{Background: woxui.Color{R: 245, G: 245, B: 245, A: 120}, ResultTitle: woxui.Color{A: 180}},
		woxcomponent.Theme{Background: woxui.Color{R: 43, G: 43, B: 43, A: 90}, ResultTitle: woxui.Color{R: 255, G: 255, B: 255, A: 160}},
	).(woxwidget.Stack)
	if len(overlay.Children) != 3 {
		t.Fatalf("auto edit overlay children = %d, want preview and two edit actions", len(overlay.Children))
	}
	light := focusedControlGesture(overlay.Children[1].Child.(woxwidget.Align).Child)
	dark := focusedControlGesture(overlay.Children[2].Child.(woxwidget.Align).Child)
	if light.ID != "theme-auto-edit-light" || dark.ID != "theme-auto-edit-dark" {
		t.Fatalf("auto edit ids = %q %q", light.ID, dark.ID)
	}
	lightChip := light.Child.(woxwidget.Container)
	darkChip := dark.Child.(woxwidget.Container)
	if lightChip.Color != (woxui.Color{R: 245, G: 245, B: 245, A: 255}) || darkChip.Color != (woxui.Color{R: 43, G: 43, B: 43, A: 255}) {
		t.Fatalf("auto edit should be an opaque fill for each preview half, light %#v dark %#v", lightChip.Color, darkChip.Color)
	}
	if lightChip.BorderWidth != 1 || lightChip.BorderColor != (woxui.Color{A: 255}) || darkChip.BorderWidth != 1 || darkChip.BorderColor != (woxui.Color{R: 255, G: 255, B: 255, A: 255}) {
		t.Fatalf("auto edit should keep a hairline, light %#v/%.0f dark %#v/%.0f", lightChip.BorderColor, lightChip.BorderWidth, darkChip.BorderColor, darkChip.BorderWidth)
	}
	light.OnTap()
	if slot != "light" {
		t.Fatalf("light edit slot = %q, want light", slot)
	}
}

// Exercise the tall editor canvas where the launcher ends above the wallpaper's lower edge.
func TestThemeAutoEditorActionsStayInsideTheirTriangles(t *testing.T) {
	var edited string
	props := ThemeSettingsProps{
		AutoEditor: &AutoThemeEditorState{Active: true}, ModifyAutoLabel: "Modify",
		OnAutoEditSlot: func(slot string) { edited = slot },
		PreviewResults: make([]woxcomponent.LauncherDemoResult, 4),
	}
	stage := themePreviewStage(props, ThemeCatalogItem{IsAuto: true}, 632, 436)
	overlay := stage.Children[1].Child.(woxwidget.Stack)
	window := overlay.Children[0].Child.(woxwidget.Stack)
	if window.Height >= stage.Height-40 || overlay.Height != window.Height {
		t.Fatalf("window %.0f, overlay %.0f, stage %.0f", window.Height, overlay.Height, stage.Height)
	}
	host := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget { return stage })
	defer host.Dispose()
	host.AttachServices(translatedLabelHostServices{})
	host.Frame(&woxui.DisplayList{}, woxui.FrameInfo{Size: woxui.Size{Width: 632, Height: 436}, Scale: 2, PixelSize: woxui.PixelSize{Width: 1264, Height: 872}})
	for _, slot := range []string{"light", "dark"} {
		bounds, ok := host.BoundsForKey(woxwidget.Key("theme-auto-edit-" + slot))
		if !ok {
			t.Fatalf("missing %s edit action", slot)
		}
		for _, corner := range []woxui.Point{{X: bounds.X, Y: bounds.Y}, {X: bounds.X + bounds.Width, Y: bounds.Y + bounds.Height}} {
			corner.X -= stage.Children[1].Left
			corner.Y -= stage.Children[1].Top
			if corner.X < 0 || corner.Y < 0 || corner.X > window.Width || corner.Y > window.Height || themeAutoSlotAt(corner, woxui.Size{Width: window.Width, Height: window.Height}) != slot {
				t.Fatalf("%s button corner %+v outside its triangle", slot, corner)
			}
		}
		center := woxui.Point{X: bounds.X + bounds.Width/2, Y: bounds.Y + bounds.Height/2}
		host.Pointer(woxui.PointerEvent{Kind: woxui.PointerDown, Position: center, Button: woxui.PointerButtonPrimary})
		host.Pointer(woxui.PointerEvent{Kind: woxui.PointerUp, Position: center, Button: woxui.PointerButtonPrimary})
		if edited != slot {
			t.Fatalf("clicked %s, got %q", slot, edited)
		}
	}
}

func TestThemeAutoEditorIsDialogOverlay(t *testing.T) {
	page := ThemeSettingsView(ThemeSettingsProps{
		Width: 840, Height: 700, CreateAutoLabel: "New Auto theme", EditAutoLabel: "Edit",
		AutoEditor: &AutoThemeEditorState{Active: true, Name: woxui.TextEditingState{Text: "Office"}},
		Theme:      woxcomponent.ControlTheme{Text: woxui.Color{A: 255}},
	}).(woxwidget.Flex)
	if len(page.Children) != 3 {
		t.Fatal("catalog should stay a list and detail pane while the editor overlay is hosted on the window")
	}
	overlay := ThemeAutoEditorOverlay(ThemeSettingsProps{
		Width: 840, Height: 700, OverlayWidth: 1100, OverlayHeight: 760, CreateAutoLabel: "New Auto theme",
		AutoEditor: &AutoThemeEditorState{Active: true, Name: woxui.TextEditingState{Text: "Office"}},
		Theme:      woxcomponent.ControlTheme{Text: woxui.Color{A: 255}, Surface: woxui.Color{R: 32, G: 32, B: 32, A: 180}},
	}).(woxwidget.Stack)
	if overlay.Width != 1100 || overlay.Height != 760 {
		t.Fatalf("auto editor overlay = %.0fx%.0f, want the settings window", overlay.Width, overlay.Height)
	}
	dialog := overlay.Children[0].Child.(woxwidget.Stateful)
	if string(dialog.Key) != "theme-auto-editor-dialog" {
		t.Fatalf("auto editor overlay key = %q, want theme-auto-editor-dialog", dialog.Key)
	}
	props := dialog.Widget.(woxcomponent.DialogProps)
	if !props.Solid || props.OverlayWidth != 1100 || props.OverlayHeight != 760 {
		t.Fatalf("auto editor dialog = solid %v overlay %.0fx%.0f, want a solid window-centered panel", props.Solid, props.OverlayWidth, props.OverlayHeight)
	}
}

func TestThemeSettingsViewUsesSharedCatalogListWidth(t *testing.T) {
	const contentWidth = float32(840)
	page := ThemeSettingsView(ThemeSettingsProps{Width: contentWidth, Height: 700, Theme: woxcomponent.ControlTheme{}}).(woxwidget.Flex)
	list := page.Children[0].(woxwidget.Flex)
	search := list.Children[0].(woxwidget.Container)
	divider := page.Children[1].(woxwidget.Container)
	want := woxcomponent.SettingsCatalogListWidth(contentWidth)
	if search.Width != want || divider.Width != woxcomponent.SettingsCatalogDividerGutter {
		t.Fatalf("theme catalog column = list %.0f gutter %.0f, want shared %.0f/%.0f", search.Width, divider.Width, want, woxcomponent.SettingsCatalogDividerGutter)
	}
}

func TestThemeListUsesSharedSearchFieldGeometry(t *testing.T) {
	icon := &woxui.Image{}
	list := themeList(ThemeSettingsProps{Mode: "installed", Search: woxui.TextEditingState{Text: "query"}, LocateIcon: icon, OnClear: func() {}}, 260, 400).(woxwidget.Flex)
	search := list.Children[0].(woxwidget.Container)
	stack := search.Child.(woxwidget.Stack)
	children := stack.Children[1].Child.(woxwidget.Flex).Children
	input := stack.Children[0].Child.(woxwidget.Stateful).Widget.(woxcomponent.TextFieldProps)
	clear := children[2].(woxwidget.Align).Child.(woxwidget.Stateful).Widget.(woxcomponent.IconButtonProps)
	action := children[3].(woxwidget.Align).Child.(woxwidget.Stateful).Widget.(woxcomponent.IconButtonProps)

	if search.Height != woxcomponent.SettingsSearchHeight || input.Height != woxcomponent.SettingsSearchHeight || clear.ID != "theme-search-clear" || action.Width != 30 || action.Height != 30 || action.Radius != 15 {
		t.Fatalf("theme search geometry = field %v input %v action %vx%v radius %v, want shared 40px field and circular 30px action", search.Height, input.Height, action.Width, action.Height, action.Radius)
	}
	if inset := children[4].(woxwidget.Container).Width; inset != 4 {
		t.Fatalf("theme search trailing inset = %v, want 4", inset)
	}
}

func TestThemeListLocateActionShowsTooltipOverlay(t *testing.T) {
	var shown bool
	var message string
	anchor := woxui.Rect{X: 220, Y: 8, Width: 30, Height: 30}
	list := themeList(ThemeSettingsProps{
		Mode: "installed", LocateLabel: "Locate current theme", LocateIcon: &woxui.Image{},
		OnTooltip: func(inside bool, text string, bounds woxui.Rect) {
			shown, message = inside, text
			if bounds != anchor {
				t.Fatalf("locate tooltip anchor = %#v, want %#v", bounds, anchor)
			}
		},
	}, 260, 400).(woxwidget.Flex)
	search := list.Children[0].(woxwidget.Container)
	action := search.Child.(woxwidget.Stack).Children[1].Child.(woxwidget.Flex).Children[2].(woxwidget.Align).Child.(woxwidget.Stateful).Widget.(woxcomponent.IconButtonProps)
	if action.ID != "theme-locate-current" || action.Label != "Locate current theme" || action.OnHoverAt == nil {
		t.Fatalf("locate action = %#v, want a labeled hover tooltip", action)
	}
	action.OnHoverAt(true, anchor)
	if !shown || message != "Locate current theme" {
		t.Fatalf("locate tooltip = shown %v text %q, want the locate label overlay", shown, message)
	}
}

func TestThemeListSearchUsesSecondaryChrome(t *testing.T) {
	title := woxui.Color{R: 240, G: 244, B: 248, A: 255}
	list := themeList(ThemeSettingsProps{
		Mode: "installed", SearchPlaceholder: "Search 14 themes",
		Theme: woxcomponent.ControlTheme{Text: title, TextSecondary: woxui.Color{R: 255, A: 255}},
	}, 260, 400).(woxwidget.Flex)
	search := list.Children[0].(woxwidget.Container)
	secondary := woxui.Color{R: 255, A: 255}
	wantBorder := secondary
	wantBorder.A = 100
	if search.BorderColor != wantBorder {
		t.Fatalf("theme search border = %#v, want secondary %#v", search.BorderColor, wantBorder)
	}
	input := search.Child.(woxwidget.Stack).Children[0].Child.(woxwidget.Stateful).Widget.(woxcomponent.TextFieldProps)
	if input.Theme.TextSecondary != secondary || input.TextColor != title {
		t.Fatal("catalog search should use secondary hint and primary query text")
	}
}

func TestThemeActionsShareControlHeight(t *testing.T) {
	actions := themeActions(ThemeSettingsProps{
		ApplyLabel: "Apply", EditAutoLabel: "Edit", UninstallLabel: "Uninstall", OnEditAuto: func() {},
		Theme: woxcomponent.ControlTheme{Text: woxui.Color{A: 255}},
	}, ThemeCatalogItem{IsInstalled: true, IsAuto: true})
	if len(actions) != 3 {
		t.Fatalf("user auto actions = %d, want apply, edit, uninstall", len(actions))
	}
	for _, action := range actions {
		button := focusedControlGesture(action).Child.(woxwidget.Container)
		if button.Height != woxcomponent.SettingsControlHeight {
			t.Fatalf("%s height = %.0f, want %.0f", focusedControlGesture(action).ID, button.Height, woxcomponent.SettingsControlHeight)
		}
	}
	detail := themeDetail(ThemeSettingsProps{
		Detail:     &ThemeCatalogItem{Name: "Auto Theme", Version: "1.0.0", IsInstalled: true, IsAuto: true},
		ApplyLabel: "Apply", EditAutoLabel: "Edit", UninstallLabel: "Uninstall", OnEditAuto: func() {},
		Theme: woxcomponent.ControlTheme{Text: woxui.Color{A: 255}},
	}, 600, 700).(woxwidget.Flex)
	header := detail.Children[0].(woxwidget.Container).Child.(woxwidget.TextLayoutBuilder).Build(woxui.Size{}, translatedLabelHostServices{}).(woxwidget.Container)
	row := header.Child.(woxwidget.Flex)
	if len(row.Children) != 3 || len(row.Children[2].(woxwidget.Wrap).Children) != 3 {
		t.Fatal("theme identity must sit between the swatch and all three actions")
	}
}

func TestThemeCatalogRowsShowOnlyCenteredTitle(t *testing.T) {
	row := themeCatalogRowText(200, "Result", woxui.Color{A: 255}, woxcomponent.ControlTheme{}).(woxwidget.Clip)
	centered := row.Child.(woxwidget.Align)
	if centered.Height != 42 || centered.Vertical != 0.5 || centered.Child.(woxwidget.Text).Value != "Result" {
		t.Fatalf("selected preview text = %#v", centered)
	}
}

func TestThemeDetailKeepsVersionBesideTitle(t *testing.T) {
	detail := ThemeCatalogItem{Name: "Aquarium", Version: "1.1.0"}
	view := themeDetail(ThemeSettingsProps{Detail: &detail}, 600, 700).(woxwidget.Flex)
	header := view.Children[0].(woxwidget.Container).Child.(woxwidget.TextLayoutBuilder).Build(woxui.Size{}, translatedLabelHostServices{}).(woxwidget.Container)
	children := header.Child.(woxwidget.Flex).Children
	if header.Height != 64 || children[0].(woxwidget.Align).Width != 46 {
		t.Fatal("expected a shared catalog header and detail swatch")
	}
	info := children[1].(woxwidget.Expanded).Child.(woxwidget.Flex)
	titleRow := info.Children[0].(woxwidget.Flex)
	author := info.Children[1].(woxwidget.Flex).Children[0]
	title := titleRow.Children[0].(woxwidget.Flexible).Child.(woxwidget.TextBlock)
	if title.Value != detail.Name || title.MaxLines != 1 || !title.HardEllipsis || !title.ShrinkWrap {
		t.Fatal("the title must truncate within the space left by the version and keep short names at their natural width")
	}
	if titleRow.Gap != 10 || titleRow.CrossAxisAlignment != woxwidget.CrossAxisCenter || titleRow.Children[1].(woxwidget.Text).Value != detail.Version {
		t.Fatal("theme version should follow the title with the same alignment as plugin details")
	}
	if _, ok := author.(woxwidget.Flexible); !ok {
		t.Fatalf("theme author slot = %T, want Flexible", author)
	}
}

func TestThemeDetailUsesCatalogEmptyState(t *testing.T) {
	empty := themeDetail(ThemeSettingsProps{EmptyTitle: "No themes", EmptyDescription: "Refresh to load themes", EmptyIcon: &woxui.Image{}}, 600, 700).(woxwidget.Align)
	if empty.Width != 600 || empty.Height != 700 || empty.Horizontal != 0.5 || empty.Vertical != 0.42 {
		t.Fatalf("theme detail empty state = %#v, want the centered catalog empty state", empty)
	}
}

func TestThemeDetailWebsiteUsesSharedButtonHover(t *testing.T) {
	detail := ThemeCatalogItem{Name: "Aquarium", URL: "https://example.com"}
	view := themeDetail(ThemeSettingsProps{
		Detail: &detail, WebsiteLabel: "Website", ExternalIcon: &woxui.Image{}, OnOpenWebsite: func() {},
	}, 600, 700).(woxwidget.Flex)
	meta := view.Children[1].(woxwidget.Container).Child.(woxwidget.Flex).Children[0].(woxwidget.Flex)
	button := focusedControlGesture(meta.Children[1])
	if button.ID != "theme-website" || button.OnTap == nil || button.OnHoverAt == nil {
		t.Fatalf("theme website control = id %q tap %v hover %v, want shared hoverable button", button.ID, button.OnTap != nil, button.OnHoverAt != nil)
	}
}

func TestThemeDetailAnchorsErrorToBodyBottom(t *testing.T) {
	detail := ThemeCatalogItem{Name: "Aquarium"}
	view := themeDetail(ThemeSettingsProps{Detail: &detail, Error: "Unable to load preview"}, 600, 700).(woxwidget.Flex)
	errorLayer := view.Children[2].(woxwidget.Container)
	if _, ok := view.Children[1].(woxwidget.Expanded); !ok || errorLayer.Padding.Left != 16 || errorLayer.Padding.Right != 16 || errorLayer.Padding.Bottom != 4 || errorLayer.Child.(woxwidget.TextBlock).Value != "Unable to load preview" {
		t.Fatal("the error must have space below the preview and respect detail insets")
	}
}

func TestThemePreviewUsesWallpaperBackdrop(t *testing.T) {
	wallpaper := &woxui.Image{}
	blurred := &woxui.Image{}
	preview := themePreviewTab(ThemeSettingsProps{Wallpaper: wallpaper, WallpaperBlurred: blurred}, ThemeCatalogItem{}, 600, 700).(woxwidget.Container)
	stage := preview.Child.(woxwidget.Flex).Children[0].(woxwidget.Align).Child.(woxwidget.Stack)
	demo := themeCatalogPreviewWindow(stage.Children[2].Child)

	stageWallpaper := stage.Children[1].Child.(woxwidget.Image)
	windowWallpaper := demo.Child.(woxwidget.Stack).Children[0].Child.(woxwidget.Image)
	if stageWallpaper.Source != wallpaper || windowWallpaper.Source != blurred {
		t.Fatal("theme preview did not reuse the loaded wallpaper layers")
	}
	expectedRadius := 29 * stage.Width / 1440
	if stage.Height != stage.Width*620/900 || stage.Children[0].Child.(woxwidget.Container).Radius != expectedRadius || stage.Children[3].Child.(woxwidget.Container).Radius != expectedRadius || stageWallpaper.Radius != expectedRadius || windowWallpaper.Radius != 12 {
		t.Fatal("theme preview wallpaper should preserve the cached image aspect ratio and rounded corners")
	}
	if stage.Children[2].Top != 20 {
		t.Fatalf("theme preview top = %.0f, want a high 20-unit inset instead of a vertically centered card", stage.Children[2].Top)
	}
}

func themeCatalogPreviewWindow(preview woxwidget.Widget) woxwidget.Clip {
	return preview.(woxwidget.Align).Child.(woxwidget.Clip)
}

func TestThemeCatalogPreviewUsesV2WindowChrome(t *testing.T) {
	radius, width, indicator, inset, markerRadius := 28, 3, 3, 10, 2
	color := woxui.Color{R: 79, G: 174, B: 133, A: 255}
	theme := woxcomponent.Theme{
		AppBorderRadius: &radius, AppBorderWidth: &width, AppBorderColor: &color,
		ResultItemActiveIndicatorWidth: &indicator, ResultItemActiveIndicatorInsetTop: &inset,
		ResultItemActiveIndicatorInsetBottom: &inset, ResultItemActiveIndicatorBorderRadius: &markerRadius,
		ResultItemActiveIndicatorColor: &color,
		QueryRadius:                    16, AppPadding: woxwidget.Insets{Left: 12, Top: 12, Right: 12, Bottom: 12},
		Background: woxui.Color{R: 28, G: 35, B: 37, A: 255}, QueryText: woxui.Color{A: 255}, ResultTitle: woxui.Color{A: 255},
	}
	demo := themeCatalogPreviewWindow(themeCatalogPreview(ThemeSettingsProps{
		PreviewTitle: "Wox Theme Preview", PreviewResults: []woxcomponent.LauncherDemoResult{{Title: "One"}, {Title: "Two", Selected: true}, {Title: "Three"}},
		PreviewOpenLabel: "Open", PreviewMoreLabel: "Actions",
	}, theme, 600, 360))
	children := demo.Child.(woxwidget.Stack).Children
	border := children[len(children)-1].Child.(woxwidget.Container)
	if border.Radius != 28 || border.BorderWidth != 3 || border.BorderColor != color {
		t.Fatalf("catalog preview chrome = radius %.0f width %.0f color %#v, want Jade outline", border.Radius, border.BorderWidth, border.BorderColor)
	}
	query := children[2]
	if query.Left != 12 || query.Top != 12 || query.Child.(woxwidget.Container).Radius != 16 {
		t.Fatalf("catalog preview query = inset %.0f/%.0f radius %.0f, want Jade padding and query corners", query.Left, query.Top, query.Child.(woxwidget.Container).Radius)
	}
	selected := children[4].Child.(woxwidget.Stack)
	if _, ok := selected.Children[0].Child.(woxwidget.Stack); !ok {
		t.Fatal("catalog preview selected row must paint the v2 active indicator")
	}
	queryBox := query.Child.(woxwidget.Container)
	queryText := queryBox.Child.(woxwidget.Flex).Children[0].(woxwidget.Expanded).Child.(woxwidget.Align).Child.(woxwidget.Text)
	if queryBox.Height != 40 || queryText.Style.Size != 14 {
		t.Fatalf("catalog preview query = height %.0f size %.0f, want compact 40/14 type", queryBox.Height, queryText.Style.Size)
	}
	if selected.Height != 48 {
		t.Fatalf("catalog preview row height = %.0f, want compact 48", selected.Height)
	}
	if children[5].Top-children[4].Top != 52 {
		t.Fatalf("catalog preview row pitch = %.0f, want 48-high rows with a 4-unit gap", children[5].Top-children[4].Top)
	}
	toolbarFill := children[len(children)-2].Child.(woxwidget.Container).Child.(woxwidget.Clip).Child.(woxwidget.Stack).Children[0].Child.(woxwidget.Container)
	if !toolbarFill.Floating {
		t.Fatal("catalog preview toolbar must use the live floating material")
	}
}

func TestThemeCatalogToolbarMatchesFlutterGeometry(t *testing.T) {
	toolbar := themeCatalogToolbar(ThemeSettingsProps{PreviewOpenLabel: "打开"}, woxcomponent.Theme{ToolbarText: woxui.Color{A: 255}}, 600, true).(woxwidget.Stack)
	body := toolbar.Children[0].Child.(woxwidget.Container)
	row := body.Child.(woxwidget.Flex)
	action := row.Children[0].(woxwidget.Container)
	keycaps := action.Child.(woxwidget.Flex).Children[1].(woxwidget.Container).Child.(woxwidget.Align).Child.(woxwidget.Flex)
	keyText := keycaps.Children[0].(woxwidget.Stack).Children[2].Child.(woxwidget.Align).Child.(woxwidget.Text)
	if body.Height != 40 || body.Padding.Top != 6 || toolbar.Children[1].Child.(woxwidget.Container).Height != 1 {
		t.Fatalf("theme toolbar = height %v padding %+v, want Flutter 40px footer with top divider", body.Height, body.Padding)
	}
	want := "Enter"
	if runtime.GOOS == "darwin" {
		want = "↵"
	}
	if keyText.Value != want || len(keycaps.Children) != 1 {
		t.Fatalf("theme toolbar keycap = %q, want %q", keyText.Value, want)
	}
	if row.MainAxisAlignment != woxwidget.MainAxisEnd {
		t.Fatal("theme toolbar action does not use trailing main-axis alignment")
	}
}

func TestThemeAutoPreviewUsesSplitVariantsWithoutDuplicateHelp(t *testing.T) {
	wallpaper := &woxui.Image{}
	blurred := &woxui.Image{}
	preview := themePreviewTab(ThemeSettingsProps{
		Theme:     woxcomponent.ControlTheme{Background: woxui.Color{R: 20, G: 20, B: 20, A: 255}, Text: woxui.Color{A: 255}},
		Wallpaper: wallpaper, WallpaperBlurred: blurred,
		PreviewResults: []woxcomponent.LauncherDemoResult{{Title: "One", Subtitle: "1"}, {Title: "Two", Subtitle: "2", Selected: true}, {Title: "Three", Subtitle: "3"}, {Title: "Four", Subtitle: "4"}, {Title: "Five", Subtitle: "5"}},
	}, ThemeCatalogItem{IsAuto: true, LightPreviewTheme: woxcomponent.Theme{Background: woxui.Color{R: 255, G: 255, B: 255, A: 255}}, DarkPreviewTheme: woxcomponent.Theme{Background: woxui.Color{A: 255}}}, 460, 540).(woxwidget.Container)
	children := preview.Child.(woxwidget.Flex).Children
	if len(children) != 1 {
		t.Fatal("AUTO preview must not repeat the theme description")
	}
	stage := children[0].(woxwidget.Align).Child.(woxwidget.Stack)
	autoPreview := stage.Children[2].Child.(woxwidget.Stack)

	if len(stage.Children) != 4 || len(autoPreview.Children) != 4 {
		t.Fatal("AUTO preview must retain its split background, content, and window chrome")
	}
	if stageWallpaper := stage.Children[1].Child.(woxwidget.Image); stageWallpaper.Source != wallpaper || stageWallpaper.Radius != 29*stage.Width/1440 {
		t.Fatal("theme preview wallpaper should clip to the stage rounded corners")
	}
	leftDemo := autoPreview.Children[0].Child.(woxwidget.Transform).Child.(woxwidget.Clip).Child.(woxwidget.Transform).Child.(woxwidget.Clip)
	if autoWallpaper := leftDemo.Child.(woxwidget.Stack).Children[0].Child.(woxwidget.Image); autoWallpaper.Source != blurred || autoWallpaper.Radius != 12 {
		t.Fatal("theme preview did not reuse the loaded wallpaper layers")
	}
	// The default Settings pane fits only three of the five catalog rows above the toolbar.
	rows := 0
	for _, child := range leftDemo.Child.(woxwidget.Stack).Children {
		if row, ok := child.Child.(woxwidget.Container); ok && row.Height == themeCatalogDemoRowHeight {
			rows++
		}
	}
	if rows != 3 {
		t.Fatalf("split theme preview laid out %d rows, want 3 complete rows", rows)
	}
	host := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget { return preview })
	defer host.Dispose()
	host.AttachServices(tallMetricFontServices{})
	if err := host.SetRepaintDebugMode(woxwidget.RepaintDebugVerify); err != nil {
		t.Fatal(err)
	}
	host.Frame(&woxui.DisplayList{}, woxui.FrameInfo{Size: woxui.Size{Width: preview.Width, Height: preview.Height}, Scale: 1.5})
	if diagnostics := host.Snapshot().Diagnostics; len(diagnostics) != 0 {
		t.Fatalf("split theme preview layout: %v", diagnostics)
	}
}

func TestThemeAutoPreviewUsesV2WindowChrome(t *testing.T) {
	radius, width := 28, 3
	color := woxui.Color{R: 79, G: 174, B: 133, A: 255}
	light := woxcomponent.Theme{Background: woxui.Color{R: 236, G: 240, B: 240, A: 255}, ResultTitle: woxui.Color{A: 255}}
	dark := woxcomponent.Theme{AppBorderRadius: &radius, AppBorderWidth: &width, AppBorderColor: &color, Background: woxui.Color{R: 35, G: 41, B: 51, A: 255}, ResultTitle: woxui.Color{R: 255, G: 255, B: 255, A: 255}}
	preview := themeAutoCatalogPreview(ThemeSettingsProps{PreviewTitle: "wox", PreviewResults: []woxcomponent.LauncherDemoResult{{Title: "One"}, {Title: "Two", Selected: true}}}, light, dark, 400, 240)
	border := preview.Children[len(preview.Children)-1].Child.(woxwidget.Container)
	if border.Height != preview.Height || preview.Children[2].Child.(woxwidget.Painter).Height != preview.Height || preview.Height >= 240 {
		t.Fatalf("AUTO chrome height = %v, want compact demo height %v", border.Height, preview.Height)
	}
	if border.Radius != 28 || border.BorderWidth != 3 || border.BorderColor != color {
		t.Fatalf("AUTO preview chrome = radius %.0f width %.0f color %#v, want authored outline", border.Radius, border.BorderWidth, border.BorderColor)
	}
}

// Sample both sides at several heights so a vertical split cannot pass as a diagonal one.
func TestThemeAutoPreviewDiagonalPixels(t *testing.T) {
	light := woxcomponent.Theme{Background: woxui.Color{R: 245, A: 255}}
	dark := woxcomponent.Theme{Background: woxui.Color{B: 245, A: 255}}
	props := ThemeSettingsProps{PreviewResults: make([]woxcomponent.LauncherDemoResult, 4)}
	preview := themeAutoCatalogPreview(props, light, dark, 481, 392)
	host := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget {
		return woxwidget.Stack{Width: 560, Height: 440, Children: []woxwidget.StackChild{{Left: 31, Top: 23, Child: preview}}}
	})
	defer host.Dispose()
	host.AttachServices(translatedLabelHostServices{})
	for _, scale := range []float32{1, 1.5, 2} {
		frame := woxui.FrameInfo{Size: woxui.Size{Width: 560, Height: 440}, Scale: scale, PixelSize: woxui.PixelSize{Width: int(560 * scale), Height: int(440 * scale)}}
		list := &woxui.DisplayList{}
		host.Frame(list, frame)
		list.TransformScene(scale, woxui.Point{})
		renderer, err := woxui.NewSoftwareRenderer(frame.PixelSize.Width, frame.PixelSize.Height)
		if err != nil {
			t.Fatal(err)
		}
		if err := renderer.Render(list); err != nil {
			t.Fatal(err)
		}
		pixels := renderer.RGBA()
		for _, y := range []float32{0.25, 0.5, 0.75} {
			for _, dx := range []float32{-0.06, 0.06} {
				x := 1 - y + dx
				pixel := pixels.RGBAAt(int((31+x*preview.Width)*scale), int((23+y*preview.Height)*scale))
				if pixel.A == 0 || (dx < 0 && pixel.R <= pixel.B) || (dx > 0 && pixel.B <= pixel.R) {
					t.Fatalf("scale %v at (%.2f, %.2f): unexpected diagonal color %v", scale, x, y, pixel)
				}
			}
		}
	}
}

func TestThemeDiagonalRectPolygonSplitsFullBounds(t *testing.T) {
	bounds := woxui.Rect{Width: 100, Height: 60}
	light := themeDiagonalRectPolygon(bounds, bounds, true)
	dark := themeDiagonalRectPolygon(bounds, bounds, false)

	if len(light) != 3 || len(dark) != 3 {
		t.Fatalf("diagonal polygons = %d/%d points, want two triangles", len(light), len(dark))
	}
}

func TestThemeAutoSwatchUsesRoundedOutline(t *testing.T) {
	points := themeRoundedRectPoints(woxui.Rect{Width: common.ThemeSwatchSize, Height: common.ThemeSwatchSize}, common.ThemeSwatchRadius)
	if len(points) != 16 || points[0] == (woxui.Point{X: 32}) || points[15] == (woxui.Point{}) {
		t.Fatalf("rounded swatch points = %#v, want curved corners without square vertices", points)
	}
}

func TestThemeSwatchPaintsAuthoredWindowBorder(t *testing.T) {
	width := 3
	color := woxui.Color{R: 0x4F, G: 0xAE, B: 0x85, A: 255}
	swatch := themeSwatch(woxcomponent.Theme{
		Background:      woxui.Color{R: 28, G: 35, B: 37, A: 255},
		AppWindowChrome: true,
		AppBorderWidth:  &width,
		AppBorderColor:  &color,
	}, common.ThemeSwatchSize).(woxwidget.Container)
	if swatch.BorderWidth != common.ThemeSwatchOutlineWidth(3) || swatch.BorderColor != color {
		t.Fatalf("swatch chrome = width %v color %#v, want Jade's authored outline", swatch.BorderWidth, swatch.BorderColor)
	}
}

func TestThemeSwatchSkipsDefaultWindowChrome(t *testing.T) {
	swatch := themeSwatch(woxcomponent.Theme{Background: woxui.Color{A: 255}, AppWindowChrome: true}, common.ThemeSwatchSize).(woxwidget.Container)
	if swatch.BorderWidth != 0 {
		t.Fatalf("swatch border width = %v, want no default divider outline", swatch.BorderWidth)
	}
}

func TestThemeSwatchShowsEnabledSeparatorAndIndicator(t *testing.T) {
	width := 1
	color := woxui.Color{R: 200, G: 69, B: 44, A: 255}
	theme := woxcomponent.Theme{QuerySeparatorThickness: &width, QuerySeparatorColor: &color, ResultItemActiveIndicatorWidth: &width, ResultItemActiveIndicatorColor: &color}
	swatch := themeSwatch(theme, common.ThemeSwatchSize).(woxwidget.Container)
	children := swatch.Child.(woxwidget.Stack).Children
	if len(children) != 4 || children[2].Top != common.ThemeSwatchSeparatorTop || children[3].Top != common.ThemeSwatchResultTop {
		t.Fatalf("swatch children = %#v, want separator and indicator", children)
	}
	width = 0
	swatch = themeSwatch(theme, common.ThemeSwatchSize).(woxwidget.Container)
	if len(swatch.Child.(woxwidget.Stack).Children) != 2 {
		t.Fatal("disabled separator and indicator should not be drawn")
	}
}

// A narrow row must keep artwork hints separate from the system and selection markers.
func TestThemeListDynamicBadge(t *testing.T) {
	const width = woxcomponent.SettingsCatalogListMinWidth
	for _, mode := range []string{"installed", "store"} {
		t.Run(mode, func(t *testing.T) {
			var hint string
			chosen := -1
			props := ThemeSettingsProps{
				Mode: mode, SystemIcon: &woxui.Image{}, InstalledIcon: &woxui.Image{}, ImageThemeIcon: &woxui.Image{},
				DynamicThemeIcon: &woxui.Image{}, DynamicThemeLabel: "Dynamic Theme",
				Items: []ThemeCatalogItem{
					{ID: "plain", Name: "Plain"},
					{ID: "mixed", Name: "Evening in the valley with a long name", SourceIndex: 1, ImageTheme: true, DynamicTheme: true, Selected: true, IsSystem: true, Active: true, IsInstalled: true},
				},
				OnSelect:  func(index int) { chosen = index },
				OnTooltip: func(_ bool, label string, _ woxui.Rect) { hint = label },
			}
			host := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget { return themeList(props, width, 400) })
			defer host.Dispose()
			host.AttachServices(translatedLabelHostServices{})
			frame := woxui.FrameInfo{Size: woxui.Size{Width: width, Height: 400}, Scale: 1.5, PixelSize: woxui.PixelSize{Width: int(width * 1.5), Height: 600}}
			host.Frame(&woxui.DisplayList{}, frame)
			if _, ok := host.BoundsForKey("theme-list-dynamic-plain"); ok {
				t.Fatal("plain theme received a dynamic theme badge")
			}
			keys := []woxwidget.Key{"theme-list-image-mixed", "theme-list-dynamic-mixed"}
			if mode == "installed" {
				keys = append(keys, "theme-list-system-mixed", "theme-list-active-mixed")
			}
			var right float32
			for _, key := range keys {
				b, ok := host.BoundsForKey(key)
				if !ok || b.Width <= 0 || b.X < right || b.X+b.Width > width {
					t.Fatalf("missing, clipped or overlapping %s at %v", key, b)
				}
				right = b.X + b.Width
			}
			b, _ := host.BoundsForKey("theme-list-dynamic-mixed")
			host.Pointer(woxui.PointerEvent{Kind: woxui.PointerMove, Position: woxui.Point{X: b.X + b.Width/2, Y: b.Y + b.Height/2}})
			tapThemeEditor(t, host, frame, "theme-list-dynamic-mixed")
			if hint != props.DynamicThemeLabel || chosen != 1 {
				t.Fatalf("hover = %q, selected row = %d", hint, chosen)
			}
		})
	}
}

// Preview selection must not move or recolor the applied marker.
func TestInstalledThemeIndicators(t *testing.T) {
	system, image, check := &woxui.Image{}, &woxui.Image{}, &woxui.Image{}
	var hint string
	props := ThemeSettingsProps{
		Mode: "installed", SystemLabel: "系统主题", AppliedLabel: "已应用", ImageMemoryLabel: "图片主题",
		SystemIcon: system, ImageThemeIcon: image, InstalledIcon: check, InstalledSelectedIcon: &woxui.Image{},
		OnTooltip: func(_ bool, text string, _ woxui.Rect) { hint = text },
	}
	for _, selected := range []bool{false, true} {
		for _, item := range []ThemeCatalogItem{
			{ID: "system", IsSystem: true, Active: true, Selected: selected},
			{ID: "image", ImageTheme: true, Active: true, Selected: selected},
			{ID: "plain", Selected: selected},
		} {
			row := focusedControlGesture(themeListRow(props, item, 260)).Child.(woxwidget.Container)
			alignment := row.Child.(woxwidget.Align)
			content := alignment.Child.(woxwidget.Flex)
			if _, ok := content.Children[1].(woxwidget.Expanded); !ok || alignment.Vertical != 0.5 || content.CrossAxisAlignment != woxwidget.CrossAxisCenter {
				t.Fatal("theme metadata must expand beside the centered indicators")
			}
			if !item.Active {
				if len(content.Children) != 2 {
					t.Fatal("previewing an inactive theme added an indicator")
				}
				continue
			}
			group := content.Children[2].(woxwidget.Flex)
			if len(group.Children) != 2 {
				t.Fatalf("indicator count = %d", len(group.Children))
			}
			wantIcon, wantLabel := system, props.SystemLabel
			if item.ImageTheme {
				wantIcon, wantLabel = image, props.ImageMemoryLabel
			}
			for i, expected := range []*woxui.Image{wantIcon, check} {
				marker := group.Children[i].(woxwidget.Gesture)
				glyph := marker.Child.(woxwidget.Align).Child.(woxwidget.Image)
				marker.OnHoverAt(true, woxui.Rect{})
				if glyph.Source != expected || hint != wantLabel || !marker.DeferPressToParent {
					t.Fatalf("theme %s selected=%v indicator %d: icon %p hint %q", item.ID, selected, i, glyph.Source, hint)
				}
				wantLabel = props.AppliedLabel
			}
		}
	}
}

// Transparent and matching swatches need a stable silhouette on either appearance.
func TestThemeCatalogSwatchContrast(t *testing.T) {
	black, white := woxui.Color{A: 255}, woxui.Color{R: 255, G: 255, B: 255, A: 255}
	for _, dark := range []bool{false, true} {
		bg, fg := white, black
		if dark {
			bg, fg = black, white
		}
		props := ThemeSettingsProps{Mode: "installed", Theme: woxcomponent.ControlTheme{Dark: dark, Background: bg, Text: fg, TextSecondary: fg}}
		props.Theme.Background.A = 191
		for _, fill := range []woxui.Color{{}, bg, fg} {
			item := ThemeCatalogItem{PreviewTheme: woxcomponent.Theme{Background: fill}}
			swatch := themeListSwatch(props, item)
			frame, framed := swatch.(woxwidget.PaintOverlay)
			if framed != (fill != fg) {
				t.Fatalf("background=%v fill=%v framed=%v", bg, fill, framed)
			}
			if framed {
				base := frame.Child.(woxwidget.Container)
				if base.Color == bg || base.Color.A != 255 || base.Child.(woxwidget.Container).Color != fill {
					t.Fatalf("swatch changed the theme fill or lacks a stable backdrop: %+v", base)
				}
				item.Selected = true
				if got := themeListSwatch(props, item).(woxwidget.PaintOverlay).Child.(woxwidget.Container).Color; got != base.Color {
					t.Fatal("selection changed the swatch backdrop")
				}
			}
		}
		authored := woxcomponent.Theme{AppWindowChrome: true, AppBorderColor: &fg}
		if got := themeListSwatch(props, ThemeCatalogItem{PreviewTheme: authored}).(woxwidget.Container).Child.(woxwidget.Container); got.BorderColor != fg || got.BorderWidth == 0 {
			t.Fatal("lost authored border")
		}
		auto := ThemeCatalogItem{IsAuto: true, LightPreviewTheme: woxcomponent.Theme{Background: white}, DarkPreviewTheme: woxcomponent.Theme{Background: black}}
		if _, ok := themeListSwatch(props, auto).(woxwidget.PaintOverlay); !ok {
			t.Fatal("low-contrast half of auto swatch lost its frame")
		}
	}
}

func TestThemeListUsesSharedScrollbarWhenOverflowing(t *testing.T) {
	items := make([]ThemeCatalogItem, 10)
	for index := range items {
		items[index] = ThemeCatalogItem{ID: fmt.Sprint(index), Name: fmt.Sprint(index)}
	}
	list := themeList(ThemeSettingsProps{Items: items, Theme: woxcomponent.ControlTheme{Text: woxui.Color{A: 255}}}, 260, 300).(woxwidget.Flex)
	scrollbar := list.Children[1].(woxwidget.Stateful)
	props := scrollbar.Widget.(woxcomponent.ScrollViewProps)

	if props.ContentHeight != 0 || props.ThumbColor.A != 255 {
		t.Fatalf("theme scrollbar hint = %.0f color alpha %d, want measured shared scrollbar", props.ContentHeight, props.ThumbColor.A)
	}
}

// TestActiveThemeExplainsDisabledApply makes the current theme state visible.
func TestActiveThemeExplainsDisabledApply(t *testing.T) {
	actions := themeActions(ThemeSettingsProps{ApplyLabel: "Apply", AppliedLabel: "Applied"}, ThemeCatalogItem{IsInstalled: true, IsSystem: true, Active: true})
	semantics := actions[0].(woxwidget.Semantics)
	if semantics.Label != "Applied" || !semantics.Disabled {
		t.Fatalf("active theme action = %+v", semantics)
	}
}

// The image theme icon retains its colors on selection. Only the installation check changes color.
func TestThemeImageIndicatorsAndMetadata(t *testing.T) {
	image, check, selectedCheck := &woxui.Image{Width: 16}, &woxui.Image{Width: 17}, &woxui.Image{Width: 18}
	for _, mode := range []string{"store", "installed"} {
		for _, selected := range []bool{false, true} {
			tooltip := ""
			props := ThemeSettingsProps{Mode: mode, ImageThemeIcon: image, InstalledIcon: check, InstalledSelectedIcon: selectedCheck, ImageMemoryLabel: "Image theme · May use more memory",
				OnTooltip: func(inside bool, text string, _ woxui.Rect) {
					if inside {
						tooltip = text
					}
				},
			}
			item := ThemeCatalogItem{ID: "knit", Name: "Knit", Author: "dragonish", Version: "1.0.1", ImageTheme: true, IsInstalled: true, Selected: selected}
			slot := themeListRow(props, item, 250)
			row := focusedControlGesture(slot).Child.(woxwidget.Container)
			title, subtitle := catalogRowTexts(slot)
			if row.Height != pluginListRowHeight || !title.HardEllipsis || !subtitle.HardEllipsis {
				t.Fatal("theme and plugin list geometry should agree")
			}
			icons := row.Child.(woxwidget.Align).Child.(woxwidget.Flex).Children[2].(woxwidget.Flex)
			marker := icons.Children[0].(woxwidget.Gesture)
			glyph := marker.Child.(woxwidget.Align).Child.(woxwidget.Image)
			marker.OnHoverAt(true, woxui.Rect{})
			if glyph.Source != image || glyph.Width != 16 || glyph.Height != 16 || tooltip != props.ImageMemoryLabel {
				t.Fatalf("unexpected image indicator %+v, hint %q", glyph, tooltip)
			}
			if mode == "store" {
				want := check
				if selected {
					want = selectedCheck
				}
				installed := icons.Children[1].(woxwidget.Align).Child.(woxwidget.Image)
				if installed.Source != want || installed.Width != 17 || subtitle.Value != item.Author {
					t.Fatalf("unexpected store row %q, check %+v", subtitle.Value, installed)
				}
			} else if len(icons.Children) != 1 || subtitle.Value != "1.0.1  dragonish" {
				t.Fatalf("installed metadata = %q", subtitle.Value)
			}
		}
	}
}

// A theme without a website still gets one warning, even when it uses both kinds of artwork.
func TestThemeDetailMemoryHint(t *testing.T) {
	image, dynamic := &woxui.Image{}, &woxui.Image{}
	props := ThemeSettingsProps{ImageThemeIcon: image, DynamicThemeIcon: dynamic, MemoryHint: "May use more memory"}
	if themeDetailMeta(props, ThemeCatalogItem{}, 400) != nil {
		t.Fatal("a plain theme should not reserve space for a warning")
	}
	for _, tc := range []struct {
		item  ThemeCatalogItem
		icons []*woxui.Image
	}{
		{ThemeCatalogItem{ImageTheme: true}, []*woxui.Image{image}},
		{ThemeCatalogItem{DynamicTheme: true}, []*woxui.Image{dynamic}},
		{ThemeCatalogItem{ImageTheme: true, DynamicTheme: true}, []*woxui.Image{image, dynamic}},
	} {
		hint, ok := themeDetailMeta(props, tc.item, 400).(woxwidget.Flex)
		if !ok || len(hint.Children) != len(tc.icons)+1 {
			t.Fatalf("expected %d icons and one warning, got %d parts", len(tc.icons), len(hint.Children))
		}
		for i, icon := range tc.icons {
			if hint.Children[i].(woxwidget.Gesture).Child.(woxwidget.Image).Source != icon {
				t.Fatalf("unexpected theme icon at %d", i)
			}
		}
		if text := hint.Children[len(tc.icons)].(woxwidget.Flexible).Child.(woxwidget.Gesture).Child.(woxwidget.Container).Child.(woxwidget.TextBlock); text.Value != props.MemoryHint {
			t.Fatalf("memory warning = %q", text.Value)
		}
	}
}

// Leave room for both badges and a memory tag when the website competes for space.
func TestThemeDetailKeepsMetadataAndMemoryVisible(t *testing.T) {
	item := ThemeCatalogItem{ID: "mixed", Name: "Night Sky", Author: "Artist", Version: "1.0.1", ImageTheme: true, DynamicTheme: true, IsInstalled: true, IsUpgradable: true, URL: "https://example.com",
		Screenshot: &woxui.Image{Width: 400, Height: 240}, OnScreenshot: func() {}}
	for _, density := range []float32{0.9, 1, 1.1, 1.2} {
		for _, width := range []float32{280, 600} {
			props := ThemeSettingsProps{Width: width, Height: 700, Mode: "store", Theme: woxcomponent.ControlTheme{DensityScale: density, Warning: woxui.Color{R: 245, A: 255}},
				Detail: &item, ImageThemeIcon: &woxui.Image{}, DynamicThemeIcon: &woxui.Image{}, MemoryHint: "May use more memory",
				OnOpenWebsite: func() {}, WebsiteLabel: "Website", UninstallArmed: item.ID, ConfirmUninstallLabel: "Confirm Uninstall", UpdateLabel: "Update", ApplyLabel: "Apply"}
			var hovered string
			props.ImageMemoryLabel, props.DynamicThemeLabel, props.MemoryTooltip = "Image", "Dynamic Theme", "Both use memory"
			props.OnTooltip = func(inside bool, text string, _ woxui.Rect) {
				if inside {
					hovered = text
				}
			}
			host := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget { return themeDetail(props, width, 700) })
			host.AttachServices(translatedLabelHostServices{})
			for _, scale := range []float32{1, 1.5, 2} {
				host.Frame(&woxui.DisplayList{}, woxui.FrameInfo{Size: woxui.Size{Width: width, Height: 700}, Scale: scale, PixelSize: woxui.PixelSize{Width: int(width * scale), Height: int(700 * scale)}})
				var right float32
				for i, key := range []woxwidget.Key{"theme-detail-image", "theme-detail-dynamic", "theme-detail-memory"} {
					b, ok := host.BoundsForKey(key)
					if !ok || b.X < right || b.Width <= 0 || b.X+b.Width > width-15.99 {
						t.Fatalf("invalid %s bounds %+v at width %g", key, b, width)
					}
					right = b.X + b.Width
					hovered = ""
					host.Pointer(woxui.PointerEvent{Kind: woxui.PointerMove, Position: woxui.Point{X: b.X + b.Width/2, Y: b.Y + b.Height/2}})
					if want := []string{props.ImageMemoryLabel, props.DynamicThemeLabel, props.MemoryTooltip}[i]; hovered != want {
						t.Fatalf("%s hover = %q, want %q", key, hovered, want)
					}
				}
				var bottom float32
				for _, key := range []woxwidget.Key{"theme-upgrade", "theme-apply", "theme-uninstall", "theme-website", "theme-store-screenshot"} {
					b, ok := host.BoundsForKey(key)
					if !ok || b.X < 15.99 || b.X+b.Width > width-15.99 || b.Width <= 0 || b.Height <= 0 || ((key == "theme-store-screenshot" || key == "theme-website") && b.Y < bottom) {
						t.Fatalf("width %g density %g scale %g: %s bounds %+v after %v", width, density, scale, key, b, bottom)
					}
					bottom = max(bottom, b.Y+b.Height)
				}
			}
			host.Dispose()
		}
	}
}

func TestThemeStoreDetailShowsScreenshot(t *testing.T) {
	shot := &woxui.Image{Width: 400, Height: 200}
	for _, height := range []float32{100, 400} {
		built := themeStoreScreenshot(ThemeSettingsProps{}, ThemeCatalogItem{Screenshot: shot}, 600, height).(woxwidget.Align)
		image := built.Child.(woxwidget.Image)
		if built.Vertical != 0 || image.Source != shot || image.Fit != woxwidget.ImageFitContain || image.Width != min(float32(568), height*2) || image.Height*2 != image.Width {
			t.Fatalf("expected complete top-aligned preview: %+v", image)
		}
	}
}

func TestThemeDetailShowsDescriptionAndPreviewTogether(t *testing.T) {
	for _, mode := range []string{"store", "installed"} {
		item := ThemeCatalogItem{Name: "Jade", Description: "A jade theme."}
		props := ThemeSettingsProps{Mode: mode, Detail: &item, ActiveDetailTab: "description", Theme: woxcomponent.ControlTheme{TextSecondary: woxui.Color{G: 100}}}
		view := themeDetail(props, 600, 700).(woxwidget.Flex)
		if len(view.Children) != 3 {
			t.Fatalf("want header, description and preview in %s", mode)
		}
		description := view.Children[1].(woxwidget.Container).Child.(woxwidget.Flex).Children[0].(woxwidget.TextBlock)
		if description.Value != item.Description || description.MaxLines != 0 || description.Color != props.Theme.TextSecondary {
			t.Fatal("description must wrap above preview")
		}
		if _, ok := view.Children[2].(woxwidget.Expanded); !ok {
			t.Fatal("preview must fill remaining height")
		}
	}
}

// The nested hover target should still let a click select the theme.
func TestThemeImageHoverAndSelection(t *testing.T) {
	selected := -1
	var hint string
	props := ThemeSettingsProps{Mode: "store", ImageThemeIcon: &woxui.Image{}, ImageMemoryLabel: "Image theme · May use more memory",
		SearchPlaceholder: "Search themes",
		Items:             []ThemeCatalogItem{{SourceIndex: 3, ID: "landscape", Name: "A very long theme name that should truncate", Author: "Artist", ImageTheme: true}},
		OnTooltip: func(inside bool, text string, _ woxui.Rect) {
			if inside {
				hint = text
			} else {
				hint = ""
			}
		},
		OnSelect: func(i int) { selected = i },
	}
	host := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget { return themeList(props, 320, 400) })
	defer host.Dispose()
	host.AttachServices(translatedLabelHostServices{})
	host.Frame(&woxui.DisplayList{}, woxui.FrameInfo{Size: woxui.Size{Width: 320, Height: 400}, Scale: 2, PixelSize: woxui.PixelSize{Width: 640, Height: 800}})
	bounds, ok := host.BoundsForKey("theme-list-image-landscape")
	if !ok {
		t.Fatal("missing image indicator")
	}
	pos := woxui.Point{X: bounds.X + bounds.Width/2, Y: bounds.Y + bounds.Height/2}
	host.Pointer(woxui.PointerEvent{Kind: woxui.PointerMove, Position: pos})
	if hint != props.ImageMemoryLabel {
		t.Fatalf("image hover = %q", hint)
	}
	host.Pointer(woxui.PointerEvent{Kind: woxui.PointerDown, Button: woxui.PointerButtonPrimary, Position: pos})
	host.Pointer(woxui.PointerEvent{Kind: woxui.PointerUp, Button: woxui.PointerButtonPrimary, Position: pos})
	if selected != 3 {
		t.Fatalf("clicking the indicator selected source index %d", selected)
	}
	host.Pointer(woxui.PointerEvent{Kind: woxui.PointerMove, Position: woxui.Point{X: 30, Y: pos.Y}})
	if hint != "" {
		t.Fatal("hover hint did not clear")
	}
}

// Light and dark may intentionally resolve to the same packaged surface.
func TestThemeAutoPreviewSlotKeys(t *testing.T) {
	var keys []woxwidget.Key
	theme := woxcomponent.Theme{Surfaces: &woxcomponent.ThemeSurfaceSet{Preview: func(p woxcomponent.LauncherDemoProps) woxwidget.Clip {
		keys = append(keys, p.PreviewKey)
		return woxwidget.Clip{Width: p.Width, Height: p.Height}
	}}}
	for _, id := range []string{"auto", ""} {
		themePreviewStage(ThemeSettingsProps{}, ThemeCatalogItem{ID: id, IsAuto: true, LightPreviewTheme: theme, DarkPreviewTheme: theme}, 480, 300)
	}
	if len(keys) != 4 {
		t.Fatalf("missing slots %v", keys)
	}
	for i, key := range keys {
		for _, other := range keys[:i] {
			if key == other {
				t.Fatalf("shared slot keys %v", keys)
			}
		}
	}
}

// Headings contribute to scroll offsets but never replace a selectable theme.
func TestThemeListSectionGeometry(t *testing.T) {
	props := ThemeSettingsProps{Mode: "installed", SystemSection: "System", ThirdPartySection: "Third-party", Items: []ThemeCatalogItem{
		{ID: "sky", IsSystem: true}, {ID: "water", SourceIndex: 5, Selected: true},
	}}
	scroll := themeList(props, 300, 360).(woxwidget.Flex).Children[1].(woxwidget.Stateful).Widget.(woxcomponent.ScrollViewProps)
	rows := scroll.Content.(woxwidget.LazyList)
	if rows.ItemCount != 4 || rows.ItemExtentAt == nil || rows.ItemKey(1) != "theme-list-sky" || rows.ItemKey(3) != "theme-list-water" {
		t.Fatal("installed catalog must group rows with stable keys")
	}
	for i, want := range []string{"System", "Third-party"} {
		header := rows.ItemBuilder(2 * i).(woxwidget.Semantics)
		if header.Label != want || header.Role != woxui.AccessibilityRoleGroup || rows.ItemExtentAt(2*i) != catalogSectionHeight(i > 0) {
			t.Fatalf("wrong section heading %s", want)
		}
	}
	start := catalogSectionHeight(false) + ThemeListRowHeight + catalogSectionHeight(true)
	if scroll.KeepVisible == nil || scroll.KeepVisible.Start != start || scroll.KeepVisible.End != start+ThemeListRowHeight {
		t.Fatalf("wrong selected range %+v", scroll.KeepVisible)
	}
	props.Items = props.Items[1:]
	entries, visible := themeListEntries(props)
	if len(entries) != 2 || entries[0].key != "theme-list-section-third-party" || visible.Start != catalogSectionHeight(false) {
		t.Fatal("empty system group left behind a heading or gap")
	}
	props.Mode = "store"
	entries, visible = themeListEntries(props)
	if len(entries) != 1 || entries[0].item == nil || visible.Start != 0 {
		t.Fatal("store must stay ungrouped")
	}
}

// The Auto button consumes part of the installed search width, including at high density.
func TestThemeFilterPanelAnchor(t *testing.T) {
	for _, mode := range []string{"store", "installed"} {
		props := ThemeSettingsProps{Width: 960, Height: 620, Mode: mode, Theme: woxcomponent.ControlTheme{DensityScale: 1.2}, OnCreateAuto: func() {}, OnFilter: func() {},
			FilterPanel: &CatalogFilterPanelProps{Width: 360, Fields: []CatalogFilterField{{ID: "type", Label: "Theme Type", Value: "All"}}}}
		page := ThemeSettingsView(props).(woxwidget.Stack)
		panel := page.Children[2]
		want := woxcomponent.SettingsCatalogListWidth(props.Width) - 34
		if mode == "installed" {
			want -= woxcomponent.SettingsSearchHeight + props.Theme.Scaled(woxcomponent.SettingsContentGap)
		}
		if panel.Left != want || panel.Top != woxcomponent.SettingsSearchHeight+4 || panel.Child.(woxwidget.FocusScope).Key != "theme-filter-panel" {
			t.Fatalf("%s filter at %.0f,%.0f, want x %.0f", mode, panel.Left, panel.Top, want)
		}
	}
}
