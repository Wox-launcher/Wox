package view

import (
	"image"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	woxcomponent "wox/ui/launcher/component"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
)

// A stationary hover follows new deadlines while the table keeps one row per plugin.
func TestPluginProcessWakeupsUseLiveHoverTooltip(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		tag := PluginProcessTag{ID: "next-run", Label: "Next run in 30s", Tooltip: "30s · Quotes\n1m · Widget", WakeupCount: 2}
		host := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget {
			return pluginProcessTable(PluginProcessesProps{
				Theme:     woxcomponent.ControlTheme{DensityScale: 1},
				Processes: []PluginProcessRow{{ID: "meter", Name: "Meter", Tags: []PluginProcessTag{tag}}},
			}, 900)
		})
		defer host.Dispose()
		host.AttachServices(actionSearchHostServices{})
		frame := func() {
			host.Frame(&woxui.DisplayList{}, woxui.FrameInfo{Size: woxui.Size{Width: 900, Height: 400}, Scale: 1})
		}
		frame()
		const id = "runtime-process-tag-meter-next-run"
		bounds, ok := host.BoundsForKey(id + "/trigger")
		if !ok {
			t.Fatal("missing countdown hover target")
		}
		point := woxui.Point{X: bounds.X + bounds.Width/2, Y: bounds.Y + bounds.Height/2}
		host.Pointer(woxui.PointerEvent{Kind: woxui.PointerMove, Position: point})
		host.Pointer(woxui.PointerEvent{Kind: woxui.PointerDown, Position: point})
		host.Pointer(woxui.PointerEvent{Kind: woxui.PointerUp, Position: point})
		frame()
		if host.HasOverlay() || host.FocusedKey() != "" {
			t.Fatal("clicking activated or focused the countdown")
		}
		checkHint := func() {
			t.Helper()
			frame()
			frame() // The post-frame hover update paints on the following frame.
			if !slices.ContainsFunc(host.Snapshot().Tree.Nodes, func(n woxui.AccessibilityNode) bool {
				return n.AutomationID == id+"/hint" && n.Label == tag.Tooltip
			}) {
				t.Fatalf("expected hover details %q", tag.Tooltip)
			}
		}
		time.Sleep(woxcomponent.HoverTooltipDelay)
		checkHint()
		time.Sleep(time.Second)
		tag.Label, tag.Tooltip = "Next run in 29s", "29s · Quotes\n59s · Widget"
		checkHint()
		host.Pointer(woxui.PointerEvent{Kind: woxui.PointerLeave})
		if host.HasOverlay() {
			t.Fatal("leaving the tag kept its tooltip open")
		}
	})
}

func TestPluginProcessesViewAndTableActions(t *testing.T) {
	stops, restarts, onDemands, opens := 0, 0, 0, 0
	filterClicks, sortClicks := 0, 0
	tooltips := []string{}
	props := PluginProcessesProps{
		OnTooltip: func(inside bool, text string, _ woxui.Rect) {
			if inside {
				tooltips = append(tooltips, text)
			}
		},
		Width:  1000,
		Height: 700,
		Theme:  woxcomponent.ControlTheme{DensityScale: 1.2, Text: woxui.Color{R: 240, G: 240, B: 240, A: 255}, TextSecondary: woxui.Color{R: 150, G: 150, B: 150, A: 255}},
		Labels: PluginProcessesLabels{
			Title: "Plugin Processes", Description: "Monitor processes",
			ColPlugin: "Plugin", ColStatus: "Status", ColMemory: "Memory", ColCPU: "CPU", ColActions: "Actions",
			Stop: "Stop", Restart: "Restart", OnDemand: "Switch to on-demand", More: "More actions", OpenSettings: "Open settings",
		},
		Summary:    "Running 1 · Standby 1 · Total 29.0 MB",
		Empty:      "No plugin processes",
		Filters:    []PluginProcessFilterOption{{ID: "running", Label: "Running", Selected: true, OnSelect: func() { filterClicks++ }}},
		MemorySort: PluginProcessSortOption{ID: "memory", Descending: true, Selected: true, OnSelect: func() { sortClicks++ }},
		Processes: []PluginProcessRow{
			{
				ID: "p1", Name: "Alpha", Mark: "JS", StatusCode: "background", StatusLabel: "Background",
				Memory: "29.0 MB", CPU: "1.2%",
				Tags:    []PluginProcessTag{{ID: "idle", Label: "Idle exit in 46 s"}, {ID: "pinned", Label: "Pinned", Tooltip: "Kept for the last query", Accent: true}},
				CanStop: true, CanRestart: true, ShowOnDemand: true, CanOnDemand: true,
				OnOpenSettings: func() { opens++ },
				OnStop:         func() { stops++ }, OnRestart: func() { restarts++ }, OnOnDemand: func() { onDemands++ },
			},
			{
				ID: "p2", Name: "Beta", Mark: "PY", StatusCode: "sleeping", StatusLabel: "Sleeping",
				Memory: "—", CPU: "—",
				CanStop: false, CanRestart: true, ShowOnDemand: false, OnOpenSettings: func() { opens++ },
			},
		},
	}

	page := PluginProcessesView(props).(woxwidget.Container)
	scroll := page.Child.(woxwidget.Stateful).Widget.(woxcomponent.ScrollViewProps)
	if scroll.Key != woxwidget.Key("processes-page-scroll") {
		t.Fatalf("scroll key = %v, want processes-page-scroll", scroll.Key)
	}
	content := scroll.Content.(woxwidget.Container).Child.(woxwidget.Flex)
	if len(content.Children) != 3 {
		t.Fatalf("processes page children = %d, want 3 (header, toolbar, table)", len(content.Children))
	}

	const tableWidth = 900
	table := pluginProcessTable(props, tableWidth).(woxwidget.Stack)
	column := table.Children[1].Child.(woxwidget.Flex)
	header := column.Children[0].(woxwidget.Flex)
	rows := column.Children[1].(woxwidget.Flex)
	if len(rows.Children) != 2 {
		t.Fatalf("process rows = %d, want 2", len(rows.Children))
	}
	firstRow := rows.Children[0].(woxwidget.Flex)
	if len(header.Children) != 5 || len(firstRow.Children) != 5 {
		t.Fatalf("header and row column counts = %d and %d, want 5 each", len(header.Children), len(firstRow.Children))
	}
	pluginCell := firstRow.Children[0].(woxwidget.Container)
	if pluginCell.Width != header.Children[0].(woxwidget.Container).Width {
		t.Fatal("plugin header and row widths must match")
	}
	remainingWidth := float32(tableWidth)
	for _, cell := range header.Children[1:] {
		remainingWidth -= cell.(woxwidget.Container).Width
	}
	if pluginCell.Width != remainingWidth {
		t.Fatalf("plugin column width = %v, want remaining width %v", pluginCell.Width, remainingWidth)
	}
	if pluginCell.Height != props.Theme.Scaled(tableSurfaceRowHeight) {
		t.Fatalf("row height = %v, want single-line %v", pluginCell.Height, props.Theme.Scaled(tableSurfaceRowHeight))
	}
	link := pluginCell.Child.(woxwidget.Align).Child.(woxwidget.Flex).Children[1].(woxwidget.Flexible).Child.(woxwidget.Semantics)
	if link.AutomationID != "runtime-process-open-p1" || link.Role != woxui.AccessibilityRoleLink || link.Label != "Alpha" {
		t.Fatalf("plugin name link = %+v", link)
	}
	link.Child.(woxwidget.Focusable).OnKey(woxui.KeyEvent{Key: woxui.KeyEnter, Down: true})
	if opens != 1 {
		t.Fatalf("open settings calls = %d, want 1", opens)
	}
	nameItems := pluginCell.Child.(woxwidget.Align).Child.(woxwidget.Flex).Children
	if len(nameItems) != 4 {
		t.Fatalf("plugin cell items = %d, want icon, name and two tags", len(nameItems))
	}
	nameItems[3].(woxwidget.Gesture).OnHoverAt(true, woxui.Rect{})
	if len(tooltips) != 1 || tooltips[0] != "Kept for the last query" {
		t.Fatalf("pinned tag tooltips = %v", tooltips)
	}
	actionsCell := firstRow.Children[4].(woxwidget.Container)
	buttons := actionsCell.Child.(woxwidget.Align).Child.(woxwidget.Flex).Children
	if len(buttons) != 3 {
		t.Fatalf("action buttons = %d, want 3", len(buttons))
	}
	stopBtn := buttons[0].(woxwidget.Stateful).Widget.(woxcomponent.IconButtonProps)
	if stopBtn.ID != "runtime-process-stop-p1" || stopBtn.Width != props.Theme.Scaled(28) || stopBtn.Height != props.Theme.Scaled(28) || stopBtn.Disabled {
		t.Fatalf("unexpected stop button: %+v", stopBtn)
	}
	stopBtn.OnTap()
	buttons[1].(woxwidget.Stateful).Widget.(woxcomponent.IconButtonProps).OnTap()
	if stops != 1 || restarts != 1 || onDemands != 0 {
		t.Fatalf("action counts = %d/%d/%d, want 1/1/0", stops, restarts, onDemands)
	}
	secondButtons := rows.Children[1].(woxwidget.Flex).Children[4].(woxwidget.Container).Child.(woxwidget.Align).Child.(woxwidget.Flex).Children
	if len(secondButtons) != 3 || !secondButtons[0].(woxwidget.Stateful).Widget.(woxcomponent.IconButtonProps).Disabled {
		t.Fatal("sleeping row must keep the menu and disable stop")
	}

	host := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget { return PluginProcessesView(props) })
	defer host.Dispose()
	host.AttachServices(translatedLabelHostServices{})
	frame := func() {
		host.Frame(&woxui.DisplayList{}, woxui.FrameInfo{Size: woxui.Size{Width: props.Width, Height: props.Height}, Scale: 1.5, PixelSize: woxui.PixelSize{Width: int(props.Width * 1.5), Height: int(props.Height * 1.5)}})
	}
	click := func(key woxwidget.Key) {
		t.Helper()
		bounds, ok := host.BoundsForKey(key)
		if !ok {
			t.Fatalf("missing %s", key)
		}
		pos := woxui.Point{X: bounds.X + bounds.Width/2, Y: bounds.Y + bounds.Height/2}
		host.Pointer(woxui.PointerEvent{Kind: woxui.PointerDown, Button: woxui.PointerButtonPrimary, Position: pos})
		host.Pointer(woxui.PointerEvent{Kind: woxui.PointerUp, Button: woxui.PointerButtonPrimary, Position: pos})
		frame()
	}
	frame()
	click("runtime-process-filter-running")
	click("runtime-process-sort-memory")
	if filterClicks != 1 || sortClicks != 1 {
		t.Fatalf("filter %d, sort %d", filterClicks, sortClicks)
	}
	click("runtime-process-more-p1")
	if !host.HasOverlay() || onDemands != 0 {
		t.Fatal("opening the menu should not change the process policy")
	}
	click("runtime-process-on-demand-p1")
	if host.HasOverlay() || onDemands != 1 {
		t.Fatal("switching should run once and dismiss the menu")
	}
	click("runtime-process-more-p2")
	if _, ok := host.BoundsForKey("runtime-process-on-demand-p2"); ok {
		t.Fatal("unexpected on-demand action")
	}
	click("runtime-process-settings-p2")
	if host.HasOverlay() || opens != 2 {
		t.Fatal("menu should open settings and dismiss")
	}
	click("runtime-process-more-p1")
	host.Key(woxui.KeyEvent{Down: true, Key: woxui.KeyEscape})
	frame()
	if host.HasOverlay() || onDemands != 1 {
		t.Fatal("Escape should cancel the menu")
	}
	click("runtime-process-more-p1")
	props.Processes[0].CanOnDemand = false
	frame()
	if host.HasOverlay() {
		t.Fatal("changed permissions must dismiss the stale menu")
	}
	props.Processes[0].CanOnDemand = true
	frame()
	click("runtime-process-more-p1")
	props.Processes[0], props.Processes[1] = props.Processes[1], props.Processes[0]
	frame()
	if host.HasOverlay() {
		t.Fatal("a reordered process must not leave a menu on a different row")
	}
	// The anchor check dismisses after layout. Let the host restore focus on the next frame.
	frame()
	if !host.RequestFocus("runtime-process-more-p1") {
		t.Fatal("missing keyboard menu trigger")
	}
	for _, step := range []struct {
		key   woxui.Key
		focus woxwidget.Key
	}{
		{woxui.KeyEnter, "runtime-process-settings-p1"},
		{woxui.KeyArrowDown, "runtime-process-on-demand-p1"},
		{woxui.KeyEnter, "runtime-process-more-p1"},
	} {
		if !host.Key(woxui.KeyEvent{Key: step.key, Down: true}) {
			t.Fatalf("unhandled %s at %q", step.key, host.FocusedKey())
		}
		frame()
		if host.FocusedKey() != step.focus {
			t.Fatalf("focus after %s = %q, want %q", step.key, host.FocusedKey(), step.focus)
		}
	}
	if host.HasOverlay() || onDemands != 2 {
		t.Fatalf("keyboard selection: overlay %t, actions %d, focus %q", host.HasOverlay(), onDemands, host.FocusedKey())
	}
	narrow := pluginProcessTable(props, 420)
	if _, ok := narrow.(woxwidget.Stateful); !ok {
		t.Fatalf("narrow process table = %T, want horizontal WoxScrollView wrapper", narrow)
	}
	emptyProps := props
	emptyProps.Processes = nil
	if _, ok := pluginProcessTable(emptyProps, 900).(woxwidget.Stack); !ok {
		t.Fatalf("empty process table did not render framed empty row")
	}
}

func TestPluginProcessesViewRendersSettingsBelowTable(t *testing.T) {
	checked := true
	props := PluginProcessesProps{
		Width: 1000, Height: 700, Theme: woxcomponent.ControlTheme{DensityScale: 1},
		Labels: PluginProcessesLabels{Title: "Plugin Processes", SettingsSection: "Settings"},
		Settings: []PluginProcessSetting{
			{ID: "runtime-setting-PluginIdleExitSeconds", Title: "Idle exit timeout", Unit: "s", Placeholder: "60"},
			{ID: "runtime-setting-EnablePluginStandby", Title: "Enable standby processes", Checked: true, Highlighted: true, OnToggle: func(value bool) { checked = value }},
		},
	}
	page := PluginProcessesView(props).(woxwidget.Container)
	scroll := page.Child.(woxwidget.Stateful).Widget.(woxcomponent.ScrollViewProps)
	content := scroll.Content.(woxwidget.Container).Child.(woxwidget.Flex)
	// header, toolbar, table, gap, section header, two setting rows
	if len(content.Children) != 7 {
		t.Fatalf("page children = %d, want 7 with process settings", len(content.Children))
	}
	for index, setting := range props.Settings {
		row := content.Children[5+index].(woxwidget.Keyed).Child.(woxwidget.Gesture)
		if row.ID != setting.ID {
			t.Fatalf("setting row = %q, want %q", row.ID, setting.ID)
		}
	}
	if scroll.KeepVisibleKey != woxwidget.Key(props.Settings[1].ID) {
		t.Fatalf("highlighted standby switch was not revealed: %q", scroll.KeepVisibleKey)
	}
	row := content.Children[6].(woxwidget.Keyed).Child.(woxwidget.Gesture)
	field := row.Child.(woxwidget.Container).Child.(woxwidget.Container).Child.(woxwidget.Flex)
	switchControl := field.Children[1].(woxwidget.Align).Child.(woxwidget.Semantics)
	if !switchControl.Checked || switchControl.Label != props.Settings[1].Title {
		t.Fatalf("switch semantics = %+v", switchControl)
	}
	if err := switchControl.OnAction(woxui.AccessibilityActionToggle, ""); err != nil || checked {
		t.Fatalf("toggle left switch checked = %t, error = %v", checked, err)
	}
	props.Settings = nil
	page = PluginProcessesView(props).(woxwidget.Container)
	content = page.Child.(woxwidget.Stateful).Widget.(woxcomponent.ScrollViewProps).Content.(woxwidget.Container).Child.(woxwidget.Flex)
	if len(content.Children) != 3 {
		t.Fatalf("page children = %d, want 3 without process settings", len(content.Children))
	}
}

func TestPluginProcessSettingErrorRendersBelowRow(t *testing.T) {
	theme := woxcomponent.ControlTheme{DensityScale: 1}
	setting := PluginProcessSetting{ID: "idle", Title: "Idle exit timeout", Error: "Enter a whole number of at least 30 seconds."}
	row := pluginProcessSettingRow(setting, theme, 800).(woxwidget.Gesture).Child.(woxwidget.Flex)
	if len(row.Children) != 2 {
		t.Fatalf("row children = %d, want setting row plus error", len(row.Children))
	}
	message := row.Children[1].(woxwidget.Semantics)
	if message.AutomationID != "idle-error" || message.Value != setting.Error {
		t.Fatalf("error semantics = %+v", message)
	}
	setting.Error = ""
	if _, ok := pluginProcessSettingRow(setting, theme, 800).(woxwidget.Gesture).Child.(woxwidget.Flex); ok {
		t.Fatal("clean row must not reserve error space")
	}
}

// Compare the plugin cells so the truncation and the shield position are both checked.
func TestPluginProcessTruncatedNameKeepsShieldBesideEllipsis(t *testing.T) {
	const width = 230
	shield, err := woxui.NewImage(image.NewRGBA(image.Rect(0, 0, 16, 16)))
	if err != nil {
		t.Fatal(err)
	}
	render := func(name string) *woxui.DisplayList {
		row := PluginProcessRow{
			ID: "sample-archive", Name: name, SandboxedIcon: shield,
			Tags: []PluginProcessTag{{ID: "idle", Label: "Idle"}},
		}
		host := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget {
			tableRow := pluginProcessTableRow(PluginProcessesProps{}, row, tableSurfaceStyle{}, width, 0, 0, 0, 0, 40, 28, 4, 10, false)
			return tableRow.(woxwidget.Flex).Children[0]
		})
		defer host.Dispose()
		host.AttachServices(actionSearchHostServices{})
		draw := &woxui.DisplayList{}
		host.Frame(draw, woxui.FrameInfo{Size: woxui.Size{Width: width, Height: 100}, Scale: 1})
		if draw.ImageDrawCount() != 1 {
			t.Fatal("expected the sandbox shield to be drawn")
		}
		return draw
	}
	if err := render("Sample DirectoryTracker").Compare(render("Sample Directory…")); err != nil {
		t.Fatalf("truncated name and shield should render like the already shortened name: %v", err)
	}
}

func TestPluginProcessTableRowRendersSandboxedShieldBeforeTags(t *testing.T) {
	shield := &woxui.Image{}
	hovered := ""
	props := PluginProcessesProps{
		Width: 1000, Height: 700, Theme: woxcomponent.ControlTheme{DensityScale: 1},
		Processes: []PluginProcessRow{
			{
				ID: "meter", Name: "Meter", SandboxedIcon: shield, SandboxedTooltip: "Runs in WASM sandbox",
				Tags: []PluginProcessTag{{ID: "next-run", Label: "Next run in 9s"}},
			},
		},
		OnTooltip: func(inside bool, text string, _ woxui.Rect) {
			if inside {
				hovered = text
			}
		},
	}
	table := pluginProcessTable(props, 900).(woxwidget.Stack)
	body := table.Children[1].Child.(woxwidget.Flex).Children[1].(woxwidget.Flex)
	row := body.Children[0].(woxwidget.Flex)
	pluginCell := row.Children[0].(woxwidget.Container)
	nameFlex := pluginCell.Child.(woxwidget.Align).Child.(woxwidget.Flex)
	if len(nameFlex.Children) != 4 {
		t.Fatalf("nameChildren = %d, want icon, name, shield, tag", len(nameFlex.Children))
	}
	shieldGesture := nameFlex.Children[2].(woxwidget.Gesture)
	if shieldGesture.ID != "runtime-process-sandboxed-meter" {
		t.Fatalf("shield gesture ID = %q, want runtime-process-sandboxed-meter", shieldGesture.ID)
	}
	shieldImg := shieldGesture.Child.(woxwidget.Image)
	if shieldImg.Source != shield || shieldImg.Width != 16 || shieldImg.Height != 16 {
		t.Fatalf("shield image = %+v, want 16x16 shield", shieldImg)
	}
	shieldGesture.OnHoverAt(true, woxui.Rect{})
	if hovered != "Runs in WASM sandbox" {
		t.Fatalf("hovered tooltip = %q, want Runs in WASM sandbox", hovered)
	}

	// Memory cell renders a hover Gesture when MemoryTooltip is set.
	props.Processes[0].Memory = "5.0 MB"
	props.Processes[0].MemoryTooltip = "Peak 57.0 MB · Host alloc 1.5 GB"
	tableWithMem := pluginProcessTable(props, 900).(woxwidget.Stack)
	rowWithMem := tableWithMem.Children[1].Child.(woxwidget.Flex).Children[1].(woxwidget.Flex).Children[0].(woxwidget.Flex)
	memGesture := rowWithMem.Children[2].(woxwidget.Gesture)
	if memGesture.ID != "runtime-process-memory-meter" {
		t.Fatalf("memory gesture ID = %q, want runtime-process-memory-meter", memGesture.ID)
	}
	memGesture.OnHoverAt(true, woxui.Rect{})
	if hovered != "Peak 57.0 MB · Host alloc 1.5 GB" {
		t.Fatalf("hovered memory tooltip = %q", hovered)
	}
}

// Check the rendered hit targets in logical coordinates. Only the display backing size varies with DPI.
func TestPluginProcessLayoutAtDifferentDensities(t *testing.T) {
	for _, density := range []float32{0.9, 1, 1.1, 1.2} {
		theme := woxcomponent.ControlTheme{DensityScale: density, Success: woxui.Color{G: 200}, Warning: woxui.Color{R: 245, G: 180}, TextSecondary: woxui.Color{R: 120}, Error: woxui.Color{R: 230}}
		props := PluginProcessesProps{
			Width: 1200 - woxcomponent.SettingsRailMaxWidth, Height: 760, Theme: theme,
			Labels:     PluginProcessesLabels{Title: "Plugin Processes", ColPlugin: "Plugin", ColStatus: "Status", ColMemory: "Memory", ColCPU: "CPU", ColActions: "Actions", More: "More actions"},
			Filters:    []PluginProcessFilterOption{{ID: "running", Label: "En ejecución", Selected: true}, {ID: "all", Label: "Todos"}},
			Summary:    "En ejecución 3 · En espera 0 · Total 124.6 MB",
			NameSort:   PluginProcessSortOption{ID: "name", OnSelect: func() {}},
			MemorySort: PluginProcessSortOption{ID: "memory", Selected: true, Descending: true, OnSelect: func() {}},
			CPUSort:    PluginProcessSortOption{ID: "cpu", OnSelect: func() {}},
			Processes: []PluginProcessRow{
				{ID: "a", Name: "Relaydemo", StatusCode: "background", StatusLabel: "Background", Memory: "61.3 MB", CPU: "0.0%", OnOpenSettings: func() {}},
				{ID: "b", Name: "Clipboard History", StatusCode: "warning", StatusLabel: "High CPU", Memory: "41.1 MB", CPU: "82.4%", OnOpenSettings: func() {}},
			},
		}
		host := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget { return PluginProcessesView(props) })
		host.AttachServices(translatedLabelHostServices{})
		for _, scale := range []float32{1, 1.5, 2} {
			host.Frame(&woxui.DisplayList{}, woxui.FrameInfo{Size: woxui.Size{Width: props.Width, Height: props.Height}, Scale: scale, PixelSize: woxui.PixelSize{Width: int(props.Width * scale), Height: int(props.Height * scale)}})
			bounds := func(key woxwidget.Key) woxui.Rect {
				t.Helper()
				b, ok := host.BoundsForKey(key)
				if !ok || b.Width <= 0 || b.X < woxcomponent.SettingsPageHorizontalInset || b.X+b.Width > props.Width-woxcomponent.SettingsPageHorizontalInset {
					t.Fatalf("density %.1f scale %.1f: %s out of bounds %+v", density, scale, key, b)
				}
				return b
			}
			filter := bounds("runtime-process-filter-all")
			name, memory, cpu := bounds("runtime-process-sort-name"), bounds("runtime-process-sort-memory"), bounds("runtime-process-sort-cpu")
			first, second := bounds("runtime-process-more-a"), bounds("runtime-process-more-b")
			if filter.Y+filter.Height > memory.Y || name.Y != memory.Y || memory.Y != cpu.Y || name.X+name.Width > memory.X || memory.X+memory.Width > cpu.X || first.X != second.X || second.Y-first.Y != theme.Scaled(tableSurfaceRowHeight) {
				t.Fatalf("density %.1f scale %.1f: filter %+v, sort buttons %+v %+v %+v, actions %+v %+v", density, scale, filter, name, memory, cpu, first, second)
			}
		}
		host.Dispose()
		table := pluginProcessTable(props, 876).(woxwidget.Stack).Children[1].Child.(woxwidget.Flex)
		header, body := table.Children[0].(woxwidget.Flex), table.Children[1].(woxwidget.Flex)
		for i, want := range []woxui.Color{theme.Success, theme.Warning} {
			row := body.Children[i].(woxwidget.Flex)
			status := row.Children[1].(woxwidget.Container).Child.(woxwidget.Align).Child.(woxwidget.Flex)
			if dot := status.Children[0].(woxwidget.Container); dot.Color != want || dot.Width != theme.Scaled(8) {
				t.Fatalf("unexpected status dot %+v", dot)
			}
			for _, col := range []int{2, 3} {
				value := row.Children[col].(woxwidget.Container).Child.(woxwidget.Align)
				if header.Children[col].(woxwidget.Container).Child.(woxwidget.Align).Horizontal != 1 || value.Horizontal != 1 || !value.Child.(woxwidget.TextBlock).ShrinkWrap {
					t.Fatalf("column %d must align values and heading on the right", col)
				}
			}
		}
	}
}
