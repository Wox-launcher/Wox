package view

import (
	"fmt"
	"testing"
	"time"

	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
)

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

// TestThemeAutoPickerScroll exercises the actual viewport at two display scales.
func TestThemeAutoPickerScroll(t *testing.T) {
	themes := make([]ThemeCatalogItem, 100)
	for i := range themes {
		themes[i] = ThemeCatalogItem{ID: fmt.Sprint(i), Name: fmt.Sprintf("Theme %d", i)}
	}
	var chosen string
	host := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget {
		return ThemeAutoPickerView(ThemeAutoPickerProps{
			OverlayWidth: 1200, OverlayHeight: 760, Title: "Choose dark theme", SearchPlaceholder: "Search 100 themes", CancelLabel: "Cancel",
			Themes: themes, CurrentID: "0", OnChoose: func(id string) { chosen = id },
		})
	})
	defer host.Dispose()
	host.AttachServices(actionSearchHostServices{})
	frame := woxui.FrameInfo{Size: woxui.Size{Width: 1200, Height: 760}}
	bounds := func(id woxwidget.Key) woxui.Rect {
		t.Helper()
		b, ok := host.BoundsForKey(id)
		if !ok {
			t.Fatalf("missing %s", id)
		}
		return b
	}
	for _, scale := range []float32{1.25, 2} {
		frame.Scale = scale
		frame.PixelSize = woxui.PixelSize{Width: int(1200 * scale), Height: int(760 * scale)}
		host.Frame(&woxui.DisplayList{}, frame)
		panel, cancel := bounds("theme-auto-picker-dialog"), bounds("theme-auto-picker-cancel")
		list, row := bounds("theme-auto-picker-scroll"), bounds("theme-auto-pick-0")
		if panel.Y+panel.Height-cancel.Y-cancel.Height != 24 || row.Height != 48 || list.Height < 8*row.Height || row.Width >= list.Width {
			t.Fatalf("bad layout at %g: panel=%v cancel=%v list=%v row=%v", scale, panel, cancel, list, row)
		}
		if _, ok := host.BoundsForKey("theme-auto-pick-50"); ok {
			t.Fatal("offscreen row should not be built")
		}
	}
	host.Pointer(woxui.PointerEvent{Kind: woxui.PointerScroll, Position: woxui.Point{X: 580, Y: 320}, Scroll: woxui.Point{Y: -480}})
	host.Frame(&woxui.DisplayList{}, frame)
	host.Frame(&woxui.DisplayList{}, frame)
	if _, ok := host.BoundsForKey("theme-auto-pick-0"); ok {
		t.Fatal("scroll snapped back to the checked theme")
	}
	host.Key(woxui.KeyEvent{Key: woxui.KeyArrowUp, Down: true})
	host.Frame(&woxui.DisplayList{}, frame)
	host.Frame(&woxui.DisplayList{}, frame)
	last := bounds("theme-auto-pick-99")
	list := bounds("theme-auto-picker-scroll")
	if last.Y+last.Height > list.Y+list.Height || last.Y < list.Y {
		t.Fatal("keyboard cursor should scroll into view")
	}
	tapThemeEditor(t, host, frame, "theme-auto-pick-98")
	if chosen != "98" {
		t.Fatalf("clicked theme %q", chosen)
	}
}

// The checked theme is the editor endpoint, independent of the active launcher theme.
func TestThemeAutoPickerInput(t *testing.T) {
	for _, slot := range []string{"light", "dark"} {
		t.Run(slot, func(t *testing.T) {
			chosen, cancelled := "", false
			props := ThemeSettingsProps{
				PickLightTitle: "Choose light theme", PickDarkTitle: "Choose dark theme", PickerSearchHint: "Search 3 themes", CancelAutoLabel: "Cancel",
				AutoEditor:       &AutoThemeEditorState{Active: true, PickerSlot: slot, LightThemeID: "jade", DarkThemeID: "glass"},
				AutoPickerThemes: []ThemeCatalogItem{{ID: "active", Name: "Active", Active: true}, {ID: "jade", Name: "Wox Jade"}, {ID: "glass", Name: "Wox Glass"}},
				OnAutoPickTheme:  func(id string) { chosen = id }, OnCancelAutoPicker: func() { cancelled = true },
			}
			host := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget { return themeAutoPickerDialog(props, 1200, 760) })
			defer host.Dispose()
			host.AttachServices(actionSearchHostServices{})
			frame := woxui.FrameInfo{Size: woxui.Size{Width: 1200, Height: 760}, PixelSize: woxui.PixelSize{Width: 2400, Height: 1520}, Scale: 2}
			draw := func() { host.Frame(&woxui.DisplayList{}, frame) }
			press := func(key woxui.Key) { host.Key(woxui.KeyEvent{Key: key, Down: true}) }
			draw()
			for _, key := range []woxui.Key{woxui.KeyEnter, woxui.KeyEscape, woxui.KeyArrowDown} {
				host.Key(woxui.KeyEvent{Down: true, Composing: true, Key: key})
			}
			if chosen != "" || cancelled {
				t.Fatal("IME composition changed the draft")
			}
			press(woxui.KeyEnter)
			if chosen != map[string]string{"light": "jade", "dark": "glass"}[slot] {
				t.Fatalf("initial choice %q", chosen)
			}
			press(woxui.KeyArrowDown)
			press(woxui.KeyEnter)
			if chosen != map[string]string{"light": "glass", "dark": "active"}[slot] {
				t.Fatalf("next choice %q", chosen)
			}
			host.TextInput(woxui.TextInputEvent{Kind: woxui.TextInputCommit, Text: "JADE"})
			press(woxui.KeyEnter)
			if chosen != "jade" {
				t.Fatalf("fast search submitted %q", chosen)
			}
			draw()
			host.TextInput(woxui.TextInputEvent{Kind: woxui.TextInputCommit, Text: "!"})
			draw()
			chosen = ""
			press(woxui.KeyEnter)
			if chosen != "" {
				t.Fatal("empty results submitted a theme")
			}
			tapThemeEditor(t, host, frame, themeAutoPickerSearchID+"-clear")
			if _, ok := host.BoundsForKey("theme-auto-pick-active"); !ok || !host.HasFocus(themeAutoPickerSearchID) {
				t.Fatal("clear did not restore list and focus")
			}
			press(woxui.KeyEscape)
			if !cancelled {
				t.Fatal("escape did not cancel")
			}
		})
	}
}

type themePickerMetrics struct {
	translatedLabelHostServices
	work woxui.FrameWorkMetrics
}

func (*themePickerMetrics) RecordFramePhase(uint64, woxui.FrameMetricPhase, time.Duration) {}
func (*themePickerMetrics) RecordFrameCounts(uint64, int, int, int, woxui.Rect)            {}
func (s *themePickerMetrics) RecordFrameWork(_ uint64, work woxui.FrameWorkMetrics)        { s.work = work }

// Scrolling the nested picker should not lay out the editor demo again, but a new palette must.
func TestThemeAutoPickerRetainsPreview(t *testing.T) {
	t.Setenv(woxwidget.DisableIncrementalEnvironment, "")
	themes := make([]ThemeCatalogItem, 20)
	for i := range themes {
		themes[i] = ThemeCatalogItem{ID: fmt.Sprint(i), Name: fmt.Sprintf("Theme %d", i)}
	}
	props := ThemeSettingsProps{
		Mode: "installed", OverlayWidth: 1200, OverlayHeight: 760, AutoPickerThemes: themes,
		AutoEditor:    &AutoThemeEditorState{Active: true, PickerSlot: "dark", LightThemeID: "0", DarkThemeID: "1"},
		PickDarkTitle: "Choose dark theme", PickerSearchHint: "Search 20 themes", CancelAutoLabel: "Cancel", SaveAutoLabel: "Save",
	}
	host := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget { return ThemeAutoEditorOverlay(props) })
	defer host.Dispose()
	metrics := &themePickerMetrics{}
	host.AttachServices(metrics)
	draw := func(id uint64) {
		list := &woxui.DisplayList{}
		list.AttachFrameMetricsID(id)
		host.Frame(list, woxui.FrameInfo{Size: woxui.Size{Width: 1200, Height: 760}, Scale: 2, PixelSize: woxui.PixelSize{Width: 2400, Height: 1520}})
	}
	draw(1)
	host.Pointer(woxui.PointerEvent{Kind: woxui.PointerScroll, Position: woxui.Point{X: 580, Y: 320}, Scroll: woxui.Point{Y: -120}})
	draw(2)
	if metrics.work.BoundaryReuses == 0 {
		t.Fatal("picker scroll rebuilt the underlying preview")
	}
	props.AutoPickerThemes = append([]ThemeCatalogItem(nil), themes...)
	props.AutoPickerThemes[1].PreviewTheme.Background = woxui.Color{A: 255}
	draw(3)
	if metrics.work.BoundaryBuilds == 0 {
		t.Fatal("preview ignored a changed dark theme")
	}
}

// Hover belongs to the indicator, but clicking it still chooses the entire row.
func TestThemeAutoPickerStatusHints(t *testing.T) {
	var hint, chosen string
	var anchor woxui.Rect
	props := ThemeSettingsProps{
		AutoEditor:       &AutoThemeEditorState{Active: true, PickerSlot: "light", LightThemeID: "glass"},
		AutoPickerThemes: []ThemeCatalogItem{{ID: "glass", Name: "Glass", IsSystem: true}, {ID: "sky", Name: "Sky", ImageTheme: true, DynamicTheme: true, Active: true}},
		DynamicThemeIcon: &woxui.Image{}, DynamicThemeLabel: "Dynamic Theme",
		SystemIcon: &woxui.Image{}, ImageThemeIcon: &woxui.Image{}, InstalledIcon: &woxui.Image{},
		SystemLabel: "System theme", ImageMemoryLabel: "Image theme · May use more memory", PickerCurrentLabel: "Current light theme", AppliedLabel: "Applied",
		PickLightTitle: "Choose light theme", PickerSearchHint: "Search 2 themes", CancelAutoLabel: "Cancel",
		OnTooltip: func(inside bool, text string, bounds woxui.Rect) {
			if inside {
				hint, anchor = text, bounds
			} else {
				hint = ""
			}
		},
		OnAutoPickTheme: func(id string) { chosen = id },
	}
	host := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget { return themeAutoPickerDialog(props, 1200, 760) })
	defer host.Dispose()
	host.AttachServices(translatedLabelHostServices{})
	frame := woxui.FrameInfo{Size: woxui.Size{Width: 1200, Height: 760}, Scale: 2, PixelSize: woxui.PixelSize{Width: 2400, Height: 1520}}
	host.Frame(&woxui.DisplayList{}, frame)
	for _, tc := range []struct {
		id           woxwidget.Key
		label, theme string
	}{
		{"theme-auto-pick-system-glass", props.SystemLabel, "glass"},
		{"theme-auto-pick-current-glass", props.PickerCurrentLabel, "glass"},
		{"theme-auto-pick-image-sky", props.ImageMemoryLabel, "sky"},
		{"theme-auto-pick-dynamic-sky", props.DynamicThemeLabel, "sky"},
	} {
		bounds, ok := host.BoundsForKey(tc.id)
		if !ok {
			t.Fatalf("missing indicator %s", tc.id)
		}
		pos := woxui.Point{X: bounds.X + bounds.Width/2, Y: bounds.Y + bounds.Height/2}
		host.Pointer(woxui.PointerEvent{Kind: woxui.PointerMove, Position: pos})
		if hint != tc.label || anchor != bounds {
			t.Fatalf("%s hover = %q at %v, want %q at %v", tc.id, hint, anchor, tc.label, bounds)
		}
		chosen = ""
		tapThemeEditor(t, host, frame, tc.id)
		if chosen != tc.theme {
			t.Fatalf("%s selected %q", tc.id, chosen)
		}
		host.Pointer(woxui.PointerEvent{Kind: woxui.PointerMove, Position: woxui.Point{X: 450, Y: pos.Y}})
		if hint != "" {
			t.Fatalf("tooltip still visible after leaving %s", tc.id)
		}
	}
}

// Auto theme picker search must match author, descriptions, English metadata, ID and optional pinyin.
func TestThemeAutoPickerSearchMatchesCatalogMetadataAndPinYin(t *testing.T) {
	themes := []ThemeCatalogItem{
		{
			ID: "aurora-night", Name: "极光之夜", NameEn: "Aurora Night",
			Author: "Alex Mercer", Description: "柔和的深色渐变主题", DescriptionEn: "Soft dark gradient theme",
		},
		{
			ID: "paper-day", Name: "纸墨", NameEn: "Paper Ink",
			Author: "Sam Rivera", Description: "明亮简洁的阅读主题", DescriptionEn: "Bright minimal reading theme",
		},
	}
	cases := []struct {
		name      string
		query     string
		usePinYin bool
		wantID    string
	}{
		{name: "author", query: "Alex Mercer", wantID: "aurora-night"},
		{name: "author fuzzy", query: "sm rvr", wantID: "paper-day"},
		{name: "id", query: "paper-day", wantID: "paper-day"},
		{name: "english name", query: "Aurora", wantID: "aurora-night"},
		{name: "localized description", query: "阅读", wantID: "paper-day"},
		{name: "english description", query: "gradient", wantID: "aurora-night"},
		{name: "pinyin enabled", query: "zhimo", usePinYin: true, wantID: "paper-day"},
		{name: "pinyin disabled", query: "zhimo", usePinYin: false, wantID: ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			chosen := ""
			props := ThemeAutoPickerProps{
				OverlayWidth: 1200, OverlayHeight: 760, Title: "Choose theme", SearchPlaceholder: "Search 2 themes",
				CancelLabel: "Cancel", Themes: themes, UsePinYin: tc.usePinYin,
				OnChoose: func(id string) { chosen = id },
			}
			host := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget { return ThemeAutoPickerView(props) })
			defer host.Dispose()
			host.AttachServices(actionSearchHostServices{})
			frame := woxui.FrameInfo{Size: woxui.Size{Width: 1200, Height: 760}, Scale: 2, PixelSize: woxui.PixelSize{Width: 2400, Height: 1520}}
			host.Frame(&woxui.DisplayList{}, frame)
			host.TextInput(woxui.TextInputEvent{Kind: woxui.TextInputCommit, Text: tc.query})
			host.Frame(&woxui.DisplayList{}, frame)
			host.Key(woxui.KeyEvent{Key: woxui.KeyEnter, Down: true})
			if chosen != tc.wantID {
				t.Fatalf("query %q (usePinYin=%v) selected %q, want %q", tc.query, tc.usePinYin, chosen, tc.wantID)
			}
		})
	}
}
