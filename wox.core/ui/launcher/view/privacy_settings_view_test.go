package view

import (
	"testing"

	"github.com/stretchr/testify/require"

	woxcomponent "wox/ui/launcher/component"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
)

func TestPrivacyViewSampleButtonUsesSymmetricPadding(t *testing.T) {
	page := PrivacySettingsView(PrivacySettingsProps{
		Width: 900, Height: 400, ViewSampleLabel: "View data sample", TelemetryTitle: "Anonymous Usage Statistics",
	})
	fields := page.(woxwidget.Container).Child.(woxwidget.Stateful).Widget.(woxcomponent.ScrollViewProps).Content.(woxwidget.Container).Child.(woxwidget.Flex)
	telemetry := fields.Children[3].(woxwidget.Container).Child.(woxwidget.Flex)
	controls := telemetry.Children[1].(woxwidget.Align).Child.(woxwidget.Flex)
	button := focusedControlGesture(controls.Children[0].(woxwidget.Flexible).Child).Child.(woxwidget.Container)
	if button.Padding.Left != 12 || button.Padding.Right != 12 {
		t.Fatalf("view sample padding = %+v, want the shared 12px button insets", button.Padding)
	}
}

// TestPrivacyOfflineDisablesTelemetry verifies the accessibility action cannot change a saved preference.
func TestPrivacyOfflineDisablesTelemetry(t *testing.T) {
	toggles := 0
	page := PrivacySettingsView(PrivacySettingsProps{Width: 1000, Height: 700, OfflineEnabled: true, TelemetryEnabled: true, OnToggleTelemetry: func() { toggles++ }})
	fields := page.(woxwidget.Container).Child.(woxwidget.Stateful).Widget.(woxcomponent.ScrollViewProps).Content.(woxwidget.Container).Child.(woxwidget.Flex)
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
		row := privacySettingField(props, "Clear local data on exit", "Long translated description", woxcomponent.SettingsSwitchWidth, woxwidget.Container{})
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
		row := privacySettingField(props, "Offline mode", "Description", woxcomponent.SettingsSwitchWidth, woxwidget.Container{}).(woxwidget.Container)
		content := row.Child.(woxwidget.Flex)
		label := content.Children[0].(woxwidget.Container).Child.(woxwidget.Constrained)
		control := content.Children[1].(woxwidget.Align)
		if label.MinHeight+row.Padding.Bottom != theme.Scaled(woxcomponent.SettingsRowHeight) {
			t.Fatalf("row minimum height = %v", label.MinHeight)
		}
		if row.Padding.Bottom != theme.Scaled(woxcomponent.SettingsBlockGap) {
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
				woxwidget.Keyed{Key: "one", Child: privacySettingField(props, "Title", "One line", woxcomponent.SettingsSwitchWidth, woxwidget.Container{})},
				woxwidget.Keyed{Key: "two", Child: privacySettingField(props, "Title", "One line\nSecond line", woxcomponent.SettingsSwitchWidth, woxwidget.Container{})},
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
				PluginName:     "Metrics Demo",
				RevokeAllLabel: "Revoke all",
				OnRevokeAll:    func() {},
				Entries: []PrivacyPermissionEntry{
					{ID: "net-3", Target: "metrics.example.org", RevokeLabel: "Revoke", OnRevoke: func() {}},
				},
			},
		},
		FilesystemGrantsTitle: "Custom file & folder access",
		FilesystemGrants: []PrivacyPermissionPluginGroup{
			{
				ID:         "fs-notebook",
				PluginName: "Notebook",
				Entries: []PrivacyPermissionEntry{
					{ID: "fs-1", Target: "~/Documents/Vault", AccessTag: "Read & Write", AccessWarning: true, RevokeLabel: "Revoke", OnRevoke: func() {}},
				},
			},
		},
		UnsandboxedSectionTitle:       "Unsandboxed plugins (2)",
		UnsandboxedSectionDescription: "Runs outside the Wox sandbox.",
		UnsandboxedPlugins: []PrivacyUnsandboxedPluginRow{
			{ID: "u-1", PluginName: "ASCII Art", BackgroundTag: "Background", RuntimeLabel: "Wox Node.js", ActionLabel: "Details", OnOpenPlugin: func() { opened++ }, UninstallLabel: "Uninstall", UninstallEnabled: true, OnUninstall: func() {}},
			{ID: "u-2", PluginName: "Focus", RuntimeLabel: "Wox Node.js", ActionLabel: "Details", OnOpenPlugin: func() {}, UninstallLabel: "Confirm Uninstall", UninstallEnabled: false, UninstallArmed: true, OnUninstall: func() {}},
		},
		UnsandboxedToggleLabel:      "Show all (6)",
		OnToggleUnsandboxedExpanded: func() { toggled++ },
	})
	fields := page.(woxwidget.Container).Child.(woxwidget.Stateful).Widget.(woxcomponent.ScrollViewProps).Content.(woxwidget.Container).Child.(woxwidget.Flex)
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
	heading := permHeader.Children[0].(woxwidget.Expanded).Child.(woxwidget.Semantics)
	require.Equal(t, "Runtime approvals.", heading.Description)
	lists := permSection.Children[1].(woxwidget.Flex)
	require.Equal(t, theme.Scaled(woxcomponent.SettingsBlockGap), lists.Gap)
	net := lists.Children[0].(woxwidget.Flex)
	require.Equal(t, theme.Scaled(woxcomponent.SettingsContentGap), net.Gap)
	require.Equal(t, theme.Scaled(woxcomponent.SettingsLabelFontSize), net.Children[0].(woxwidget.TextBlock).Style.Size)
	netCard := lists.Children[0].(woxwidget.Flex).Children[1].(woxwidget.Container).Child.(woxwidget.Flex)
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
		PluginName: "Notebook",
		Entries: []PrivacyPermissionEntry{
			{ID: "fs-1", Target: "~/very/long/path/to/vault", AccessTag: "Read & Write", AccessWarning: true, RevokeLabel: "Revoke", OnRevoke: func() {}},
		},
	}, 400, narrowTheme).(woxwidget.Container)
	entryContainer := narrow.Child.(woxwidget.Flex).Children[1].(woxwidget.Container)
	entryRow := entryContainer.Child.(woxwidget.Flex).Children[0].(woxwidget.Flex)
	require.Equal(t, woxwidget.Vertical, entryRow.Axis)
	targetText := entryRow.Children[0].(woxwidget.TextBlock)
	require.Equal(t, theme.TextSecondary, targetText.Color)
	if targetText.MaxLines != 0 {
		t.Fatalf("grant target MaxLines = %d, want 0 (unlimited wrap)", targetText.MaxLines)
	}

	// Verify unsandboxed rows render Details + Uninstall, armed uses Error color, busy disables.
	unsandboxedSection := fields.Children[5].(woxwidget.Container).Child.(woxwidget.Flex)
	content := unsandboxedSection.Children[1].(woxwidget.Flex)
	require.Equal(t, "Runs outside the Wox sandbox.", content.Children[0].(woxwidget.TextBlock).Value)
	list := content.Children[1].(woxwidget.TextLayoutBuilder).Build(woxui.Size{Width: 880}, translatedLabelHostServices{})
	unsandboxedCard := list.(woxwidget.Container).Child.(woxwidget.Flex)
	firstRow := unsandboxedCard.Children[0].(woxwidget.Container).Child.(woxwidget.Flex)
	identity := firstRow.Children[0].(woxwidget.Expanded).Child.(woxwidget.Flex)
	labels := identity.Children[1].(woxwidget.Expanded).Child.(woxwidget.Flex)
	require.Equal(t, woxwidget.Vertical, labels.Axis)
	require.Equal(t, "ASCII Art", labels.Children[0].(woxwidget.TextBlock).Value)
	require.Equal(t, "Wox Node.js", labels.Children[1].(woxwidget.TextBlock).Value)
	require.Equal(t, theme.TextSecondary, labels.Children[1].(woxwidget.TextBlock).Color)
	secondRow := unsandboxedCard.Children[2].(woxwidget.Container).Child.(woxwidget.Flex)
	armedUninstall := secondRow.Children[2].(woxwidget.Semantics)
	require.True(t, armedUninstall.Disabled)
	require.Empty(t, armedUninstall.Actions)
	require.Equal(t, "Confirm Uninstall", armedUninstall.Label)

	rssHeader := rssBlock.Children[0].(woxwidget.Flex)
	link := rssHeader.Children[0].(woxwidget.Expanded).Child.(woxwidget.Flex).Children[0].(woxwidget.Semantics)
	require.Equal(t, woxui.AccessibilityRoleLink, link.Role)
	require.Equal(t, "RSS", link.Label)
	firstGrant := rssBlock.Children[1].(woxwidget.Container).Child.(woxwidget.Flex).Children[0].(woxwidget.Flex)
	require.Equal(t, theme.TextSecondary, firstGrant.Children[0].(woxwidget.Expanded).Child.(woxwidget.TextBlock).Color)
	revoke := focusedControlGesture(firstGrant.Children[1]).Child.(woxwidget.Container)
	require.Equal(t, theme.Scaled(woxcomponent.SettingsCompactControlHeight), revoke.Height)
	require.Equal(t, theme.TextSecondary, revoke.Child.(woxwidget.TextBlock).Color)
	for _, action := range []woxwidget.Widget{link, rssHeader.Children[1], firstGrant.Children[1], firstRow.Children[2], content.Children[2]} {
		button := action.(woxwidget.Semantics).Child.(woxwidget.Focusable)
		require.True(t, button.OnKey(woxui.KeyEvent{Key: woxui.KeyEnter, Down: true}))
	}
	require.Equal(t, []int{1, 1, 2, 1}, []int{revokedAll, revokedOne, opened, toggled})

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
	emptyFields := emptyPage.(woxwidget.Container).Child.(woxwidget.Stateful).Widget.(woxcomponent.ScrollViewProps).Content.(woxwidget.Container).Child.(woxwidget.Flex)
	if len(emptyFields.Children) != 6 {
		t.Fatalf("empty privacy page children = %d, want 6", len(emptyFields.Children))
	}
	emptyPermissions := emptyFields.Children[4].(woxwidget.Container).Child.(woxwidget.Flex)
	require.Equal(t, "None granted.", emptyPermissions.Children[1].(woxwidget.TextBlock).Value)
	emptyPlugins := emptyFields.Children[5].(woxwidget.Container).Child.(woxwidget.Flex).Children[1].(woxwidget.Flex)
	require.Equal(t, "All sandboxed.", emptyPlugins.Children[0].(woxwidget.TextBlock).Value)
}

// TestPrivacyActionLayout keeps translated controls reachable through confirmation and progress.
func TestPrivacyActionLayout(t *testing.T) {
	for _, density := range []float32{0.9, 1, 1.1, 1.2} {
		theme := woxcomponent.ControlTheme{DensityScale: density}
		for _, scale := range []float32{1, 1.5, 2} {
			for _, width := range []float32{876, 400, 300} {
				row := PrivacyUnsandboxedPluginRow{
					ID: "send", PluginName: "Relaydemo", RuntimeLabel: "Wox Node.js", BackgroundTag: "Em segundo plano",
					ActionLabel: "Detalhes", OnOpenPlugin: func() {}, OnUninstall: func() {},
				}
				props := PrivacySettingsProps{Theme: theme, UnsandboxedSectionTitle: "Plugins", ConfirmUninstallLabel: "Confirmar Desinstalar"}
				host := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget {
					props.UnsandboxedPlugins = []PrivacyUnsandboxedPluginRow{row}
					return privacyUnsandboxedSection(props, width)
				})
				host.AttachServices(translatedLabelHostServices{})
				require.NoError(t, host.SetRepaintDebugMode(woxwidget.RepaintDebugCounts))
				var initial [2]woxui.Rect
				for i, label := range []string{"Desinstalar", props.ConfirmUninstallLabel, "Desinstalar…"} {
					row.UninstallLabel, row.UninstallArmed, row.UninstallEnabled = label, i == 1, i != 2
					host.Frame(&woxui.DisplayList{}, woxui.FrameInfo{
						Size: woxui.Size{Width: width, Height: 500}, Scale: scale,
						PixelSize: woxui.PixelSize{Width: int(width * scale), Height: int(500 * scale)},
					})
					require.Empty(t, host.Snapshot().Diagnostics)
					for j, key := range []woxwidget.Key{"send-open", "send-uninstall"} {
						bounds, ok := host.BoundsForKey(key)
						require.True(t, ok)
						require.Equal(t, theme.Scaled(woxcomponent.SettingsCompactControlHeight), bounds.Height)
						require.Greater(t, bounds.Width, float32(0))
						require.LessOrEqual(t, bounds.X+bounds.Width, width-theme.Scaled(12))
						if i == 0 {
							initial[j] = bounds
						} else {
							require.Equal(t, initial[j], bounds, "action moved at density %v, scale %v, width %v", density, scale, width)
						}
					}
				}
				host.Dispose()
			}
		}
	}
}

// TestPrivacyPageLayout checks wrapping and keyboard access using the actual scrollable page.
func TestPrivacyPageLayout(t *testing.T) {
	for _, width := range []float32{480, 956} {
		for _, density := range []float32{0.9, 1, 1.1, 1.2} {
			opened := false
			theme := woxcomponent.ControlTheme{DensityScale: density}
			props := PrivacySettingsProps{
				Width: width, Height: 900, Theme: theme, Title: "隐私",
				PrivateModeTitle: "退出时清除本地数据", PrivateModeDescription: "保留语言和快捷键等设置",
				OfflineTitle: "离线模式", OfflineDescription: "暂停网络功能",
				TelemetryTitle: "匿名使用统计", TelemetryDescription: "不发送个人信息或查询内容", ViewSampleLabel: "查看数据示例",
				PermissionsSectionTitle: "已授予的插件权限", PermissionsSectionDescription: "你在运行时允许沙盒插件访问的网络域名和文件夹。",
				FilesystemGrantsTitle: "文件和文件夹访问权限",
				FilesystemGrants: []PrivacyPermissionPluginGroup{{
					ID: "notes", PluginName: "Notebook", OnOpenPlugin: func() { opened = true },
					Entries: []PrivacyPermissionEntry{{
						ID: "vault", Target: "/Users/example/Library/Mobile Documents/iCloud~md~notebook/Documents/Notes/Work/Projects/Meetings",
						AccessTag: "读写", AccessWarning: true, RevokeLabel: "撤销", OnRevoke: func() {},
					}},
				}},
			}
			host := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget { return PrivacySettingsView(props) })
			host.AttachServices(translatedLabelHostServices{})
			require.NoError(t, host.SetRepaintDebugMode(woxwidget.RepaintDebugCounts))
			host.Frame(&woxui.DisplayList{}, woxui.FrameInfo{Size: woxui.Size{Width: width, Height: props.Height}, Scale: 1.5})
			require.Empty(t, host.Snapshot().Diagnostics)
			for _, key := range []woxwidget.Key{"privacy-mode-switch", "privacy-offline-switch", "privacy-telemetry-switch"} {
				bounds, ok := host.BoundsForKey(key)
				require.True(t, ok)
				require.Equal(t, width-woxcomponent.SettingsPageHorizontalInset-woxcomponent.SettingsFieldInset, bounds.X+bounds.Width)
			}
			link, ok := host.BoundsForKey("notes-open")
			require.True(t, ok)
			require.Less(t, link.Width, theme.Scaled(160))
			require.True(t, host.RequestFocus("notes-open"))
			require.True(t, host.Key(woxui.KeyEvent{Key: woxui.KeyEnter, Down: true}))
			require.True(t, opened)
			revoke, ok := host.BoundsForKey("vault-revoke")
			require.True(t, ok)
			require.LessOrEqual(t, revoke.X+revoke.Width, width-woxcomponent.SettingsPageHorizontalInset)
			host.Dispose()
		}
	}
}

// TestPrivacyGrantExpansion checks that disclosure state follows the plugin and category across list updates.
func TestPrivacyGrantExpansion(t *testing.T) {
	revoked := ""
	group := func(id string) PrivacyPermissionPluginGroup {
		g := PrivacyPermissionPluginGroup{
			ID: id, PluginName: "Reader", RevokeAllLabel: "Revoke all", OnRevokeAll: func() { revoked = id },
			ShowAllLabel: "Show all (4)", ShowLessLabel: "Show less",
		}
		for _, name := range []string{"one", "two", "three", "four"} {
			g.Entries = append(g.Entries, PrivacyPermissionEntry{
				ID: id + "-" + name, Target: name, RevokeLabel: "Revoke", OnRevoke: func() { revoked = id + "-" + name },
			})
		}
		return g
	}
	net, other, files := group("net-reader"), group("net-other"), group("fs-reader")
	props := PrivacySettingsProps{
		PermissionsSectionTitle: "Permissions", Theme: woxcomponent.ControlTheme{DensityScale: 1.2},
		NetworkGrants: []PrivacyPermissionPluginGroup{net, other}, FilesystemGrants: []PrivacyPermissionPluginGroup{files},
	}
	host := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget { return privacyPluginPermissionsSection(props, 400) })
	defer host.Dispose()
	host.AttachServices(translatedLabelHostServices{})
	require.NoError(t, host.SetRepaintDebugMode(woxwidget.RepaintDebugCounts))
	frame := func() {
		host.Frame(&woxui.DisplayList{}, woxui.FrameInfo{Size: woxui.Size{Width: 400, Height: 1200}, Scale: 2})
		require.Empty(t, host.Snapshot().Diagnostics)
	}
	activate := func(key woxwidget.Key) {
		require.True(t, host.RequestFocus(key))
		require.True(t, host.Key(woxui.KeyEvent{Key: woxui.KeyEnter, Down: true}))
		frame()
	}
	frame()
	for _, id := range []string{net.ID, other.ID, files.ID} {
		require.True(t, host.RequestFocus(woxwidget.Key(id+"-three-revoke")))
		require.False(t, host.RequestFocus(woxwidget.Key(id+"-four-revoke")))
	}
	activate("net-reader-revoke-all")
	require.Equal(t, net.ID, revoked)
	activate("net-reader-toggle")
	require.True(t, host.HasFocus("net-reader-toggle"))
	require.False(t, host.RequestFocus("net-other-four-revoke"))
	require.False(t, host.RequestFocus("fs-reader-four-revoke"))
	activate("net-reader-four-revoke")
	require.Equal(t, "net-reader-four", revoked)
	props.NetworkGrants = []PrivacyPermissionPluginGroup{other, net}
	frame()
	require.True(t, host.RequestFocus("net-reader-four-revoke"))
	require.False(t, host.RequestFocus("net-other-four-revoke"))
	activate("net-reader-toggle")
	require.False(t, host.RequestFocus("net-reader-four-revoke"))
	activate("fs-reader-toggle")
	require.True(t, host.RequestFocus("fs-reader-four-revoke"))
	props.FilesystemGrants[0].Entries = files.Entries[:3]
	frame()
	require.False(t, host.RequestFocus("fs-reader-toggle"))
	require.True(t, host.RequestFocus("fs-reader-three-revoke"))
}
