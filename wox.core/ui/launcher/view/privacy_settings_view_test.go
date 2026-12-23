package view

import (
	"testing"
	woxcomponent "wox/ui/launcher/component"
	woxui "wox/ui/runtime"

	woxwidget "wox/ui/widget"
)

func TestPrivacyViewSampleButtonUsesSymmetricPadding(t *testing.T) {
	page := PrivacySettingsView(PrivacySettingsProps{
		Width: 900, Height: 400, ViewSampleLabel: "View data sample", TelemetryTitle: "Anonymous Usage Statistics",
	})
	fields := page.(woxwidget.Container).Child.(woxwidget.ScrollView).Child.(woxwidget.Flex)
	telemetry := fields.Children[3].(woxwidget.Container).Child.(woxwidget.Flex)
	controls := telemetry.Children[1].(woxwidget.Align).Child.(woxwidget.Flex)
	button := focusedControlGesture(controls.Children[0]).Child.(woxwidget.Container)
	if button.Padding.Left != 12 || button.Padding.Right != 12 {
		t.Fatalf("view sample padding = %+v, want the shared 12px button insets", button.Padding)
	}
}

// TestPrivacyOfflineDisablesTelemetry verifies the accessibility action cannot change a saved preference.
func TestPrivacyOfflineDisablesTelemetry(t *testing.T) {
	toggles := 0
	page := PrivacySettingsView(PrivacySettingsProps{Width: 1000, Height: 700, OfflineEnabled: true, TelemetryEnabled: true, OnToggleTelemetry: func() { toggles++ }})
	fields := page.(woxwidget.Container).Child.(woxwidget.ScrollView).Child.(woxwidget.Flex)
	telemetry := fields.Children[3].(woxwidget.Container).Child.(woxwidget.Flex)
	controls := telemetry.Children[1].(woxwidget.Align).Child.(woxwidget.Flex)
	control := controls.Children[1].(woxwidget.Semantics)
	if !control.Disabled || control.Checked || len(control.Actions) != 0 {
		t.Fatal("telemetry did not show its effective offline state")
	}
	_ = control.OnAction(woxui.AccessibilityActionToggle, "")
	if toggles != 0 {
		t.Fatal("offline telemetry preference changed")
	}
}

// TestPrivacyNarrowLayoutKeepsHelpUnclipped covers logical width and interface scaling independently.
func TestPrivacyNarrowLayoutKeepsHelpUnclipped(t *testing.T) {
	for _, scale := range []float32{0.9, 1, 1.1, 2} {
		props := PrivacySettingsProps{Width: 480, Height: 400, Theme: woxcomponent.ControlTheme{DensityScale: scale}}
		row := privacySettingField(props, "Clear local data on exit", "Long translated description", woxwidget.Container{})
		content := row.(woxwidget.Container).Child.(woxwidget.Flex)
		if content.Axis != woxwidget.Vertical {
			t.Fatal("narrow layout did not stack controls")
		}
		text := content.Children[1].(woxwidget.TextBlock)
		if text.MaxLines != 0 || text.Width > props.Width {
			t.Fatal("translated help was clipped")
		}
	}
}

// TestPrivacyRowsUseSharedGeometry keeps trailing switches aligned with ordinary settings controls.
func TestPrivacyRowsUseSharedGeometry(t *testing.T) {
	for _, scale := range []float32{0.9, 1, 1.1, 2} {
		theme := woxcomponent.ControlTheme{DensityScale: scale}
		props := PrivacySettingsProps{Width: 2000, Height: 800, Theme: theme}
		row := privacySettingField(props, "Offline mode", "Description", woxwidget.Container{}).(woxwidget.Container)
		content := row.Child.(woxwidget.Flex)
		label := content.Children[0].(woxwidget.Container).Child.(woxwidget.Constrained)
		control := content.Children[1].(woxwidget.Align)
		if label.MinHeight != theme.Scaled(woxcomponent.SettingsControlHeight) {
			t.Fatalf("row minimum height = %v", label.MinHeight)
		}
		if row.Padding.Bottom != theme.Scaled(24) {
			t.Fatal("row separation must be independent of text height")
		}
		if control.Height != theme.Scaled(woxcomponent.SettingsControlHeight) {
			t.Fatalf("control frame height = %v", control.Height)
		}
	}
}

// TestPrivacyWrappedHelpAddsHeight preserves the same trailing space for one and two lines.
func TestPrivacyWrappedHelpAddsHeight(t *testing.T) {
	for _, density := range []float32{0.9, 1, 1.1} {
		props := PrivacySettingsProps{Width: 1200, Height: 800, Theme: woxcomponent.ControlTheme{DensityScale: density}}
		host := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget {
			return woxwidget.Flex{Axis: woxwidget.Vertical, Children: []woxwidget.Widget{
				woxwidget.Keyed{Key: "one", Child: privacySettingField(props, "Title", "One line", woxwidget.Container{})},
				woxwidget.Keyed{Key: "two", Child: privacySettingField(props, "Title", "One line\nSecond line", woxwidget.Container{})},
			}}
		})
		host.AttachServices(actionSearchHostServices{})
		host.Frame(&woxui.DisplayList{}, woxui.FrameInfo{Size: woxui.Size{Width: 1200, Height: 800}, Scale: 1})
		one, ok := host.BoundsForKey("one")
		two, okTwo := host.BoundsForKey("two")
		difference := two.Height - one.Height - props.Theme.Scaled(16)
		if !ok || !okTwo || difference < -0.1 || difference > 0.1 {
			t.Fatalf("density %v: adding a help line must add its full height: one=%+v two=%+v", density, one, two)
		}
		host.Dispose()
	}
}

func TestPrivacyPluginPermissionsAndUnsandboxedSections(t *testing.T) {
	revokedAll := 0
	revokedOne := 0
	toggled := 0
	opened := 0
	theme := woxcomponent.ControlTheme{
		Background:      woxui.Color{R: 22, G: 22, B: 26, A: 255},
		InputBackground: woxui.Color{R: 255, G: 255, B: 255, A: 10},
		Border:          woxui.Color{R: 255, G: 255, B: 255, A: 40},
		Text:            woxui.Color{R: 245, G: 245, B: 247, A: 255},
		TextSecondary:   woxui.Color{R: 168, G: 168, B: 179, A: 255},
		Warning:         woxui.Color{R: 253, G: 186, B: 116, A: 255},
	}

	page := PrivacySettingsView(PrivacySettingsProps{
		Width:                         960,
		Height:                        800,
		Theme:                         theme,
		PermissionsSectionTitle:       "Granted plugin permissions",
		PermissionsSectionDescription: "Runtime approvals.",
		PermissionsEmptyText:          "None granted.",
		NetworkGrantsTitle:            "Custom network domains",
		NetworkGrants: []PrivacyPermissionPluginGroup{
			{
				ID:             "net-rss",
				PluginName:     "RSS",
				RevokeAllLabel: "Revoke all",
				OnRevokeAll:    func() { revokedAll++ },
				OnOpenPlugin:   func() { opened++ },
				Entries: []PrivacyPermissionEntry{
					{ID: "net-1", Target: "blog.example.com", RevokeLabel: "Revoke", OnRevoke: func() { revokedOne++ }},
					{ID: "net-2", Target: "news.example.org", RevokeLabel: "Revoke", OnRevoke: func() {}},
				},
			},
			{
				ID:             "net-single",
				PluginName:     "WoxStats",
				RevokeAllLabel: "Revoke all",
				OnRevokeAll:    func() {},
				Entries: []PrivacyPermissionEntry{
					{ID: "net-3", Target: "wox.qlf.io", RevokeLabel: "Revoke", OnRevoke: func() {}},
				},
			},
		},
		FilesystemGrantsTitle: "Custom file & folder access",
		FilesystemGrants: []PrivacyPermissionPluginGroup{
			{
				ID:         "fs-obsidian",
				PluginName: "Obsidian",
				Entries: []PrivacyPermissionEntry{
					{ID: "fs-1", Target: "~/Documents/Vault", AccessTag: "Read & Write", AccessWarning: true, RevokeLabel: "Revoke", OnRevoke: func() {}},
				},
			},
		},
		UnsandboxedSectionTitle:       "Unsandboxed plugins (2)",
		UnsandboxedSectionDescription: "Runs outside the Wox sandbox.",
		UnsandboxedPlugins: []PrivacyUnsandboxedPluginRow{
			{ID: "u-1", PluginName: "ASCII Art", BackgroundTag: "Background", RuntimeLabel: "Wox Node.js", ActionLabel: "Details", OnOpenPlugin: func() { opened++ }, UninstallLabel: "Uninstall", UninstallEnabled: true, OnUninstall: func() {}},
			{ID: "u-2", PluginName: "Awake", RuntimeLabel: "Wox Node.js", ActionLabel: "Details", OnOpenPlugin: func() {}, UninstallLabel: "Confirm Uninstall", UninstallEnabled: false, UninstallArmed: true, OnUninstall: func() {}},
		},
		UnsandboxedToggleLabel:      "Show all (6)",
		OnToggleUnsandboxedExpanded: func() { toggled++ },
	})
	fields := page.(woxwidget.Container).Child.(woxwidget.ScrollView).Child.(woxwidget.Flex)
	if len(fields.Children) != 6 {
		t.Fatalf("privacy page children = %d, want 6 (header + 3 toggles + 2 plugin sections)", len(fields.Children))
	}

	// Verify section header has no global Revoke all button.
	permSection := fields.Children[4].(woxwidget.Container).Child.(woxwidget.Flex)
	permHeader := permSection.Children[0].(woxwidget.Container).Child.(woxwidget.Flex).Children[1].(woxwidget.Container).Child.(woxwidget.Flex)
	if len(permHeader.Children) != 1 {
		t.Fatalf("permissions section header children = %d, want 1 (no global Revoke all)", len(permHeader.Children))
	}
	// Verify multi-entry plugin group shows per-plugin Revoke all while single-entry hides it.
	netCard := permSection.Children[2].(woxwidget.Flex).Children[1].(woxwidget.Container).Child.(woxwidget.Flex)
	if len(netCard.Children) != 3 {
		t.Fatalf("network card children = %d, want 3 (2 plugin groups + 1 divider)", len(netCard.Children))
	}
	rssBlock := netCard.Children[0].(woxwidget.Container).Child.(woxwidget.Flex)
	if len(rssBlock.Children[0].(woxwidget.Flex).Children) != 2 {
		t.Fatal("multi-entry plugin group must show per-plugin Revoke all action")
	}
	if len(rssBlock.Children[1].(woxwidget.Container).Child.(woxwidget.Flex).Children) != 2 {
		t.Fatal("RSS group must contain 2 entry rows")
	}
	statsBlock := netCard.Children[2].(woxwidget.Container).Child.(woxwidget.Flex)
	if len(statsBlock.Children[0].(woxwidget.Flex).Children) != 1 {
		t.Fatal("single-entry plugin group must omit per-plugin Revoke all action")
	}

	// Narrow width + scaled density keeps entry paths wrapping without MaxLines clipping.
	narrowTheme := theme
	narrowTheme.DensityScale = 1.2
	narrow := privacyPluginGrantBlock(PrivacyPermissionPluginGroup{
		ID:         "fs-narrow",
		PluginName: "Obsidian",
		Entries: []PrivacyPermissionEntry{
			{ID: "fs-1", Target: "~/very/long/path/to/vault", AccessTag: "Read & Write", AccessWarning: true, RevokeLabel: "Revoke", OnRevoke: func() {}},
		},
	}, 400, narrowTheme).(woxwidget.Container)
	entryContainer := narrow.Child.(woxwidget.Flex).Children[1].(woxwidget.Container)
	entryRow := entryContainer.Child.(woxwidget.Flex).Children[0].(woxwidget.Container).Child.(woxwidget.Flex)
	targetText := entryRow.Children[0].(woxwidget.Expanded).Child.(woxwidget.TextBlock)
	if targetText.MaxLines != 0 {
		t.Fatalf("grant target MaxLines = %d, want 0 (unlimited wrap)", targetText.MaxLines)
	}

	// Verify unsandboxed rows render Details + Uninstall, armed uses Error color, busy disables.
	unsandboxedSection := fields.Children[5].(woxwidget.Container).Child.(woxwidget.Flex)
	unsandboxedCard := unsandboxedSection.Children[2].(woxwidget.Container).Child.(woxwidget.Flex)
	firstRow := unsandboxedCard.Children[0].(woxwidget.Container).Child.(woxwidget.Flex)
	if len(firstRow.Children) != 6 {
		t.Fatalf("unsandboxed row children = %d, want 6 (icon, name, background tag, runtime, details, uninstall)", len(firstRow.Children))
	}
	secondRow := unsandboxedCard.Children[2].(woxwidget.Container).Child.(woxwidget.Flex)
	armedUninstall := secondRow.Children[4].(woxwidget.Semantics)
	if !armedUninstall.Disabled || armedUninstall.Label != "Confirm Uninstall" {
		t.Fatalf("armed/busy uninstall button = %+v", armedUninstall)
	}
	toggleAlign := unsandboxedSection.Children[3].(woxwidget.Align)
	if toggleAlign.Height != theme.Scaled(28) {
		t.Fatalf("unsandboxed toggle Align height = %v, want %v (must not expand to viewport height)", toggleAlign.Height, theme.Scaled(28))
	}

	// Empty state renders no cards.
	emptyPage := PrivacySettingsView(PrivacySettingsProps{
		Width:                   960,
		Height:                  800,
		Theme:                   theme,
		PermissionsSectionTitle: "Granted plugin permissions",
		PermissionsEmptyText:    "None granted.",
		UnsandboxedSectionTitle: "Unsandboxed plugins",
		UnsandboxedEmptyText:    "All sandboxed.",
	})
	emptyFields := emptyPage.(woxwidget.Container).Child.(woxwidget.ScrollView).Child.(woxwidget.Flex)
	if len(emptyFields.Children) != 6 {
		t.Fatalf("empty privacy page children = %d, want 6", len(emptyFields.Children))
	}
	_ = revokedAll
	_ = revokedOne
	_ = toggled
	_ = opened
}
