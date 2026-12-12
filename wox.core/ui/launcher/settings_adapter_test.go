package launcher

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"wox/setting"
	woxcomponent "wox/ui/launcher/component"
	launcherview "wox/ui/launcher/view"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
)

func TestSettingsRailKeepsCachedIconWhileSelectedTintLoads(t *testing.T) {
	windows := woxui.NewWindowManager()
	app := newApp(false, nil, windows, newAppInstanceRegistry(), nil, true, "", launcherWindowID)
	defer app.cancel()
	app.uiCall = func(callback func()) error {
		callback()
		return nil
	}
	palette := settingsPalette()
	cacheKey := func(source woxImage, tint woxui.Color, size int) string {
		return fmt.Sprintf("%s-svg-%d-tint-%02x%02x%02x%02x", imageKey(source), size, tint.R, tint.G, tint.B, tint.A)
	}
	for _, spec := range settingNavSpecs(false) {
		source := settingNavIconSource(spec.id)
		if source.ImageData == "" {
			continue
		}
		icon := &woxui.Image{}
		app.imageStore.images[cacheKey(source, palette.TextSecondary, 18)] = icon
	}
	selectedSource := settingNavIconSource("ui")
	normalIcon := app.imageStore.images[cacheKey(selectedSource, palette.TextSecondary, 18)]
	app.imageStore.imageRequested[cacheKey(selectedSource, palette.SelectionText, 18)] = selectedSource.ImageData
	searchSource := settingControlIconSource("search")
	app.imageStore.images[cacheKey(searchSource, palette.TextSecondary, 18)] = &woxui.Image{}

	rail := app.buildSettingsRail(settingsSnapshot{tab: "appearance", palette: palette}, 260, 600, 1).(woxwidget.Stack)
	railContainer := rail.Children[0].Child.(woxwidget.Container)
	railContent := railContainer.Child.(woxwidget.LayoutBuilder).Build(woxui.Size{
		Width: railContainer.Width - railContainer.Padding.Left - railContainer.Padding.Right, Height: railContainer.Height - railContainer.Padding.Top - railContainer.Padding.Bottom,
	}).(woxwidget.Flex)
	navigation := railContent.Children[1].(woxwidget.Stack)
	scroll := navigation.Children[0].Child.(woxwidget.Stateful).Widget.(woxcomponent.ScrollViewProps)
	rows := scroll.Content.(woxwidget.Flex)
	stateful := rows.Children[1].(woxwidget.Semantics).Child.(woxwidget.Focusable).Child.(woxwidget.Stateful)
	row := stateful.CreateState().Build(woxwidget.StateContext{}, stateful.Widget).(woxwidget.Gesture).Child.(woxwidget.Container)
	icon := row.Child.(woxwidget.Align).Child.(woxwidget.Flex).Children[0].(woxwidget.Align).Child.(woxwidget.Image)

	if icon.Source != normalIcon {
		t.Fatalf("selected navigation icon = %p, want cached SVG %p while the selected tint loads", icon.Source, normalIcon)
	}
}

func TestSettingsSearchSelectedBuiltInIconUsesSelectedTextColor(t *testing.T) {
	windows := woxui.NewWindowManager()
	app := newApp(false, nil, windows, newAppInstanceRegistry(), nil, true, "", launcherWindowID)
	defer app.cancel()
	app.uiCall = func(callback func()) error {
		callback()
		return nil
	}
	palette := settingsPalette()
	palette.SelectionText = woxui.Color{R: 241, G: 242, B: 243, A: 255}
	source := settingsSearchResultIconSource(settingsSearchSetting)
	key := fmt.Sprintf("%s-svg-%d-tint-%02x%02x%02x%02x", imageKey(source), 24, palette.SelectionText.R, palette.SelectionText.G, palette.SelectionText.B, palette.SelectionText.A)
	selectedIcon := &woxui.Image{}
	app.imageStore.images[key] = selectedIcon
	snapshot := settingsSnapshot{palette: palette, search: settingsSearchSnapshot{Query: woxui.TextEditingState{Text: "font"}}}

	panel := app.buildSettingsSearchResultPanel(snapshot, 240, 200, 1).(woxwidget.Container)
	props := panel.Child.(woxwidget.LayoutBuilder).Build(woxui.Size{
		Width: panel.Width - panel.Padding.Left - panel.Padding.Right, Height: panel.Height - panel.Padding.Top - panel.Padding.Bottom,
	}).(woxwidget.Stateful).Widget.(woxcomponent.ScrollViewProps)
	row := props.Content.(woxwidget.Flex).Children[0].(woxwidget.Gesture).Child.(woxwidget.Container)
	icon := row.Child.(woxwidget.Align).Child.(woxwidget.Flex).Children[0].(woxwidget.Align).Child.(woxwidget.Image)

	if icon.Source != selectedIcon {
		t.Fatalf("selected settings search icon = %p, want selected text tint %p", icon.Source, selectedIcon)
	}
}

func TestSettingNavPlacesHotkeyAboveAI(t *testing.T) {
	var ids []string
	for _, spec := range settingNavSpecs(false) {
		ids = append(ids, spec.id)
	}
	hotkey := -1
	ai := -1
	for index, id := range ids {
		if id == "hotkey" {
			hotkey = index
		}
		if id == "ai" {
			ai = index
		}
		if id == "network" {
			t.Fatal("network should not remain in the settings sidebar after proxy moved to General")
		}
	}
	if hotkey < 0 || ai < 0 || hotkey != ai-1 {
		t.Fatalf("sidebar order = %v, want hotkey immediately above AI", ids)
	}
	if settingTabForPath("/hotkeys") != "hotkey" {
		t.Fatalf("hotkeys path = %q, want hotkey", settingTabForPath("/hotkeys"))
	}
	if settingTabForPath("/network") != "general" {
		t.Fatalf("legacy network path = %q, want general", settingTabForPath("/network"))
	}
}

func TestGeneralSettingsPlaceProxyBeforeDeveloper(t *testing.T) {
	items := settingItems("general", settingsData{HttpProxyEnabled: true, HttpProxyURL: "http://localhost:7890", DeveloperAPIEnabled: true})
	if len(items) < 4 || items[len(items)-2].key != "DeveloperAPIEnabled" || items[len(items)-1].key != "DeveloperAPIPort" {
		t.Fatal("general settings should end with the developer switch and port")
	}
	enabled := items[len(items)-4]
	url := items[len(items)-3]
	if enabled.key != "HttpProxyEnabled" || enabled.value != "true" {
		t.Fatalf("general proxy switch = %+v, want HttpProxyEnabled=true before Developer", enabled)
	}
	if url.key != "HttpProxyUrl" || url.value != "http://localhost:7890" || url.disabled {
		t.Fatalf("general proxy URL = %+v, want enabled HttpProxyUrl before Developer", url)
	}
	for _, item := range items {
		if item.key == "IgnoreHotkeysOnFullscreen" {
			t.Fatal("fullscreen hotkey switch should live on the Hotkey page")
		}
		if item.key == "LangCode" {
			t.Fatal("language should live on the UI page")
		}
	}
}

func TestUISettingsStartWithLanguage(t *testing.T) {
	items := settingItems("appearance", settingsData{LangCode: "zh_CN"})
	if len(items) == 0 || items[0].key != "LangCode" || items[0].value != "zh_CN" {
		t.Fatalf("appearance first item = %+v, want LangCode=zh_CN", items)
	}
	app := bindTestApp(&App{language: languageCatalog{translations: map[string]string{"ui_general_section_language": "Language"}}})
	if got := app.settingsSectionLabel("appearance", "LangCode"); got != "Language" {
		t.Fatalf("appearance language section = %q, want Language", got)
	}
}

// The homepage switch controls its own picker while the search results picker stays available.
func TestHomepageResultCountPicker(t *testing.T) {
	app := New(false, nil)
	t.Cleanup(app.cancel)
	snapshot := settingsSnapshot{tab: "appearance", palette: settingsPalette()}
	snapshot.general.Data.MaxResultCount = 15
	snapshot.general.Data.HomepageMaxResultCount = 1
	for _, show := range []bool{true, false} {
		snapshot.general.Data.ShowHomepageResults = show
		items := settingItemsForSnapshot(snapshot)
		for _, item := range items {
			if item.key == "HomepageMaxResultCount" {
				var values []string
				for _, choice := range item.choices {
					values = append(values, choice.value)
				}
				if got := strings.Join(values, ","); got != "1,2,3,4,5,6,7,8,9,10" {
					t.Fatalf("homepage result count choices = %s", got)
				}
			}
		}
		page := app.buildSettingsPage(snapshot, items, 800, 600, 1)
		home, visible := findSemantics(page, "setting-choice-HomepageMaxResultCount")
		if visible != show || (visible && home.Value != "1") {
			t.Fatalf("show=%v: homepage picker visible=%v value=%q", show, visible, home.Value)
		}
		global, visible := findSemantics(page, "setting-choice-MaxResultCount")
		if !visible || global.Value != "15" {
			t.Fatalf("show=%v: global picker visible=%v value=%q", show, visible, global.Value)
		}
	}
}

func TestSettingsSectionLabelMatchesFlutterGrouping(t *testing.T) {
	app := bindTestApp(&App{language: languageCatalog{translations: map[string]string{"ui_update_section_updates": "Updates"}}})

	app.language.translations["ui_network"] = "Network"
	if got := app.settingsSectionLabel("general", "HttpProxyEnabled"); got != "Network" {
		t.Fatalf("general proxy section label = %q, want Network", got)
	}
	if got := app.settingsSectionLabel("debug", "ShowScoreTail"); got != "" {
		t.Fatalf("debug section label = %q, want no group header", got)
	}
	if got := app.settingsSectionLabel("updates", "EnableAutoUpdate"); got != "Updates" {
		t.Fatalf("updates section label = %q, want %q", got, "Updates")
	}
}

func TestHotkeySettingsTablesKeepFlutterOuterGap(t *testing.T) {
	windows := woxui.NewWindowManager()
	app := newApp(false, nil, windows, newAppInstanceRegistry(), nil, true, "", launcherWindowID)
	defer app.cancel()
	app.uiCall = func(callback func()) error {
		callback()
		return nil
	}
	form := newHotkeySettingsForm(settingsData{MainHotkey: "Alt+Space", SelectionHotkey: "Alt+Shift+Space", IsLinuxWaylandSession: false})
	app.hotkeySettings.SetForm(&form)

	page := app.buildSettingsPage(settingsSnapshot{tab: "hotkey", hotkey: app.hotkeySettings.Snapshot(), palette: settingsPalette()}, nil, 800, 600, 1)
	container := page.(woxwidget.Container)
	scroll := container.Child.(woxwidget.Stateful).Widget.(woxcomponent.ScrollViewProps)
	rows := scroll.Content.(woxwidget.Container).Child.(woxwidget.Flex).Children

	tableSpacers := 0
	var lastTableSpacer woxwidget.Container
	for _, row := range rows {
		keyed, ok := row.(woxwidget.Keyed)
		if !ok {
			continue
		}
		target, ok := keyed.Child.(woxwidget.Container)
		if !ok {
			continue
		}
		spacer, ok := target.Child.(woxwidget.Container)
		if !ok || spacer.Padding.Bottom != 24 {
			continue
		}
		tableSpacers++
		lastTableSpacer = spacer
	}
	if tableSpacers != 3 {
		t.Fatalf("hotkey table spacers = %d, want IgnoredHotkeyApps, ResultBindings, QueryHotkeys", tableSpacers)
	}
	if lastTableSpacer.Padding.Bottom != 24 {
		t.Fatalf("last table outer bottom gap = %v, want Flutter's 24px", lastTableSpacer.Padding.Bottom)
	}
}

func TestHotkeyNavigationSettingFollowsActionHotkey(t *testing.T) {
	app := newApp(false, nil, woxui.NewWindowManager(), newAppInstanceRegistry(), nil, true, "", launcherWindowID)
	defer app.cancel()
	form := newHotkeySettingsForm(settingsData{})
	app.hotkeySettings.SetForm(&form)
	items := settingItems("hotkey", settingsData{})
	page := app.buildSettingsPage(settingsSnapshot{tab: "hotkey", hotkey: app.hotkeySettings.Snapshot(), palette: settingsPalette()}, items, 800, 600, 1)
	scroll := page.(woxwidget.Container).Child.(woxwidget.Stateful).Widget.(woxcomponent.ScrollViewProps)
	rows := scroll.Content.(woxwidget.Container).Child.(woxwidget.Flex).Children
	keys := map[string]woxwidget.Key{}
	for index, definition := range form.definitions {
		keys[definition.Value.Key] = formFieldRowKey("settings-hotkey", index)
	}
	positions := map[woxwidget.Key]int{}
	for index, row := range rows {
		if keyed, ok := row.(woxwidget.Keyed); ok {
			positions[keyed.Key] = index
		}
	}
	action, actionFound := positions[keys["ActionPanelHotkey"]]
	navigation, navigationFound := positions["setting-row-NavigationBindings"]
	if !actionFound || !navigationFound || navigation != action+1 {
		t.Fatalf("action row = %d (found %v), navigation row = %d (found %v)", action, actionFound, navigation, navigationFound)
	}
	if positions[keys["RefinementHotkey"]] <= navigation {
		t.Fatalf("refinement row = %d, want after navigation row %d", positions[keys["RefinementHotkey"]], navigation)
	}
	if positions[keys["PreviewToggleHotkey"]] <= positions[keys["RefinementHotkey"]] {
		t.Fatalf("preview toggle row = %d, want after refinement row %d", positions[keys["PreviewToggleHotkey"]], positions[keys["RefinementHotkey"]])
	}
	for _, key := range []string{"NavigationUpHotkey", "NavigationDownHotkey", "NavigationLeftHotkey", "NavigationRightHotkey"} {
		if _, found := keys[key]; found {
			t.Fatalf("custom navigation row %s should stay hidden when mode is off", key)
		}
	}
	for _, key := range []string{"MainHotkey", "SelectionHotkey", "QueryHotkeys", "ResultBindings"} {
		if position, found := positions[keys[key]]; !found || position >= action {
			t.Fatalf("global row %s at %d (found %v), want before in-app rows", key, position, found)
		}
	}
	if fullscreen, found := positions["setting-row-IgnoreHotkeysOnFullscreen"]; found && fullscreen >= action {
		t.Fatalf("fullscreen row = %d, want in global hotkeys before action row %d", fullscreen, action)
	}
}

func TestHotkeyCustomNavigationRowsAppearIndentedUnderNavigation(t *testing.T) {
	app := newApp(false, nil, woxui.NewWindowManager(), newAppInstanceRegistry(), nil, true, "", launcherWindowID)
	defer app.cancel()
	data := settingsData{NavigationBindings: setting.NavigationBindingModeCustom}
	form := newHotkeySettingsForm(data)
	app.hotkeySettings.SetForm(&form)
	items := settingItems("hotkey", data)
	page := app.buildSettingsPage(settingsSnapshot{tab: "hotkey", hotkey: app.hotkeySettings.Snapshot(), palette: settingsPalette()}, items, 800, 600, 1)
	scroll := page.(woxwidget.Container).Child.(woxwidget.Stateful).Widget.(woxcomponent.ScrollViewProps)
	rows := scroll.Content.(woxwidget.Container).Child.(woxwidget.Flex).Children
	keys := map[string]woxwidget.Key{}
	for index, definition := range form.definitions {
		keys[definition.Value.Key] = formFieldRowKey("settings-hotkey", index)
	}
	positions := map[woxwidget.Key]int{}
	byKey := map[woxwidget.Key]woxwidget.Keyed{}
	for index, row := range rows {
		if keyed, ok := row.(woxwidget.Keyed); ok {
			positions[keyed.Key] = index
			byKey[keyed.Key] = keyed
		}
	}
	navigation := positions["setting-row-NavigationBindings"]
	refinement := positions[keys["RefinementHotkey"]]
	for offset, key := range []string{"NavigationUpHotkey", "NavigationDownHotkey", "NavigationLeftHotkey", "NavigationRightHotkey"} {
		rowKey, found := keys[key]
		if !found {
			t.Fatalf("missing custom navigation row %s", key)
		}
		pos := positions[rowKey]
		if pos != navigation+1+offset || pos >= refinement {
			t.Fatalf("%s position = %d, want %d before refinement %d", key, pos, navigation+1+offset, refinement)
		}
		target := byKey[rowKey].Child.(woxwidget.Container)
		nested := target.Child.(woxwidget.Container)
		if nested.Padding.Left != 16 {
			t.Fatalf("%s left indent = %v, want 16", key, nested.Padding.Left)
		}
	}
}

func TestNavigationChoiceDescriptionsAppearOnlyInMenu(t *testing.T) {
	app := bindTestApp(&App{})
	app.generalSettings.imageForTint = func(woxImage, *woxui.Color, int) *woxui.Image { return nil }
	item := app.generalSettings.localizedSettingItem(settingItems("hotkey", settingsData{NavigationBindings: "vim"})[0])
	if got := settingValueLabel(item); got != "Vim" || item.trailers[item.value] != "" {
		t.Fatalf("collapsed value = %q, trailing = %q", got, item.trailers[item.value])
	}
	widget := app.generalSettings.buildSettingChoicePickerOverlay(&settingChoicePickerSnapshot{item: item}, settingsPalette(), 800, 600, 1)
	props := widget.(woxwidget.Stateful).Widget.(launcherview.SettingsChoiceProps)
	for _, choice := range props.Choices {
		want := item.choiceDescriptions[choice.Value]
		if choice.Trailing != want {
			t.Fatalf("menu choice %q description = %q, want %q", choice.Label, choice.Trailing, want)
		}
	}
}

func TestGeneralSettingsTablesKeepFlutterOuterGap(t *testing.T) {
	windows := woxui.NewWindowManager()
	app := newApp(false, nil, windows, newAppInstanceRegistry(), nil, true, "", launcherWindowID)
	defer app.cancel()
	app.uiCall = func(callback func()) error {
		callback()
		return nil
	}
	form := newGeneralQuerySettingsForm(settingsData{IsLinuxWaylandSession: false})
	app.generalSettings.SetForm(&form)

	page := app.buildSettingsPage(settingsSnapshot{tab: "general", general: app.generalSettings.Snapshot(), palette: settingsPalette()}, settingItems("general", settingsData{}), 800, 600, 1)
	container := page.(woxwidget.Container)
	scroll := container.Child.(woxwidget.Stateful).Widget.(woxcomponent.ScrollViewProps)
	rows := scroll.Content.(woxwidget.Container).Child.(woxwidget.Flex).Children

	tableSpacers := 0
	var lastTableSpacer woxwidget.Container
	for _, row := range rows {
		keyed, ok := row.(woxwidget.Keyed)
		if !ok {
			continue
		}
		target, ok := keyed.Child.(woxwidget.Container)
		if !ok {
			continue
		}
		spacer, ok := target.Child.(woxwidget.Container)
		if !ok || spacer.Padding.Bottom != 24 {
			continue
		}
		tableSpacers++
		lastTableSpacer = spacer
	}
	if tableSpacers != 2 {
		t.Fatalf("general table spacers = %d, want QueryAliases, TrayQueries", tableSpacers)
	}
	if lastTableSpacer.Padding.Bottom != 24 {
		t.Fatalf("last table outer bottom gap = %v, want Flutter's 24px", lastTableSpacer.Padding.Bottom)
	}

	var keys []woxwidget.Key
	for _, row := range rows {
		if keyed, ok := row.(woxwidget.Keyed); ok {
			keys = append(keys, keyed.Key)
		}
	}
	want := []woxwidget.Key{
		formFieldRowKey("settings-general", 0), formFieldRowKey("settings-general", 1),
		"setting-row-HttpProxyEnabled", "setting-row-HttpProxyUrl",
		"setting-row-DeveloperAPIEnabled",
	}
	if len(keys) < len(want) || !slices.Equal(keys[len(keys)-len(want):], want) {
		t.Fatalf("general page rows = %v, want query tables followed by Network and Developer", keys)
	}
}

func TestSettingsTitleBarUsesFixedWindowTitle(t *testing.T) {
	windows := woxui.NewWindowManager()
	app := newApp(false, nil, windows, newAppInstanceRegistry(), nil, true, "", launcherWindowID)
	defer app.cancel()
	app.language.translations["ui_settings_window_title"] = "Wox Settings"
	titleBar := app.buildSettingsTitleBar(settingsSnapshot{tab: "general"}, 1200, 240, true, 1).(woxwidget.Stateful)
	props := titleBar.Widget.(launcherview.SettingsTitleBarProps)

	if props.Title != "Wox Settings" {
		t.Fatalf("settings title bar title = %q, want fixed window title", props.Title)
	}
	if !props.Active {
		t.Fatal("settings title bar should receive the host window focus state")
	}
}

// A failed bind exposes the port for recovery, but never exposes credentials.
func TestGeneralDeveloperSettings(t *testing.T) {
	app := bindTestApp(&App{language: languageCatalog{translations: map[string]string{"ui_general_section_developer": "Developer"}}})
	for _, tc := range []struct {
		data                settingsData
		feedback            string
		wantPort, wantToken bool
	}{
		{},
		{feedback: "ui_dev_error", wantPort: true},
		{data: settingsData{DeveloperAPIEnabled: true}, wantPort: true},
		{data: settingsData{DeveloperAPIEnabled: true, DeveloperAPIActive: true}, wantPort: true, wantToken: true},
		{data: settingsData{EnablePrivacyMode: true}, feedback: "ui_dev_error"},
	} {
		tc.data.DeveloperAPIPort = 34989
		snapshot := settingsSnapshot{tab: "general", general: generalSettingsSnapshot{Data: tc.data, DeveloperFeedback: tc.feedback}}
		found := map[string]settingItem{}
		for _, item := range settingItemsForSnapshot(snapshot) {
			if strings.HasPrefix(item.key, "DeveloperAPI") {
				if app.settingsSectionLabel("general", item.key) != "Developer" {
					t.Fatalf("incorrect group: %s", item.key)
				}
				found[item.key] = item
			} else if len(found) > 0 {
				t.Fatalf("unexpected row after Developer: %s", item.key)
			}
		}
		if toggle, ok := found["DeveloperAPIEnabled"]; !ok || toggle.disabled != tc.data.EnablePrivacyMode {
			t.Fatal("unexpected developer switch state")
		}
		if port, ok := found["DeveloperAPIPort"]; ok != tc.wantPort || ok && (port.value != "34989" || !port.text || port.disabled) {
			t.Fatalf("port visible = %v, want %v, item = %+v", ok, tc.wantPort, port)
		}
		if _, ok := found["DeveloperAPIToken"]; ok != tc.wantToken {
			t.Fatalf("token row visible = %v, want %v", ok, tc.wantToken)
		}
		if len(found) > 3 {
			t.Fatal("token controls must share a single row")
		}
	}
}
