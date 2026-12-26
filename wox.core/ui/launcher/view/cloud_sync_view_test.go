package view

import (
	"fmt"
	"testing"

	woxcomponent "wox/ui/launcher/component"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
)

func TestCloudAccountHelpTextWrapsInsteadOfClipping(t *testing.T) {
	const planTips = "Free supports up to 2 devices and manual sync only. Pro allows unlimited devices and automatic sync."
	card := cloudAccountCard(CloudAccountProps{LoggedIn: true, PlanLabel: "Plan", PlanTips: planTips}, 830, woxcomponent.ControlTheme{}).(woxwidget.Container)
	column := card.Child.(woxwidget.Flex)
	// The plan row keeps its summary on the left and actions on the right, so its tips wrap in the Expanded summary.
	planRow := column.Children[1].(woxwidget.Container)
	if planRow.Padding.Bottom != woxcomponent.SettingsBlockGap {
		t.Fatalf("plan bottom gap = %v, want %v", planRow.Padding.Bottom, woxcomponent.SettingsBlockGap)
	}
	summary := planRow.Child.(woxwidget.Flex).Children[0].(woxwidget.Expanded).Child.(woxwidget.Flex)
	if tips := summary.Children[1].(woxwidget.TextBlock); tips.Value != planTips || tips.Height != 0 {
		t.Fatalf("plan tips = %q height %v, want wrapping TextBlock", tips.Value, tips.Height)
	}
}

// Verify actual hit frames because the account menu also anchors to these keys after scrolling.
func TestCloudAccountActionsEndAtContentEdge(t *testing.T) {
	for _, scale := range []float32{0.9, 1, 1.1, 1.2} {
		theme := woxcomponent.ControlTheme{DensityScale: scale}
		for _, width := range []float32{380, 876} {
			account := cloudAccountCard(CloudAccountProps{LoggedIn: true, EmailLabel: "Email", Email: "alex.with.a.long.address@example.com", PlanLabel: "Plan", PlanStatus: "Pass active", BillingLabel: "Billing Help", SupportLabel: "billing@woxlauncher.com", SupportIcon: &woxui.Image{}, ActionsEnabled: true}, width, theme)
			host := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget { return account })
			host.AttachServices(translatedLabelHostServices{})
			host.Frame(&woxui.DisplayList{}, woxui.FrameInfo{Size: woxui.Size{Width: width, Height: 400}, Scale: 1, PixelSize: woxui.PixelSize{Width: int(width), Height: 400}})
			for _, key := range []woxwidget.Key{"cloud-account-action", "cloud-support"} {
				bounds, ok := host.BoundsForKey(key)
				if !ok || bounds.X+bounds.Width != width-woxcomponent.SettingsFieldInset || bounds.Height != theme.Scaled(woxcomponent.SettingsControlHeight) {
					t.Errorf("width %v density %v: %s bounds %+v", width, scale, key, bounds)
				}
			}
			host.Dispose()
		}
	}
}

func TestCloudSettingsActionsUseSharedButtonHeight(t *testing.T) {
	theme := woxcomponent.ControlTheme{}
	buttonHeight := func(widget woxwidget.Widget) float32 {
		return focusedControlGesture(widget).Child.(woxwidget.Container).Height
	}

	syncCard := cloudSyncCard(CloudSyncProps{ButtonLabel: "Sync", ActionWidth: 120}, 830, theme).(woxwidget.Container)
	syncRow := syncCard.Child.(woxwidget.Flex)
	if got := buttonHeight(syncRow.Children[2]); got != 32 {
		t.Fatalf("sync button height = %v, want shared 32", got)
	}

	manageIcon := &woxui.Image{}
	storageCard := cloudStorageCard(CloudStorageProps{Eligible: true, Loaded: true, SummaryText: "Used 170 KB / 1 GB", ManageLabel: "Manage", ManageIcon: manageIcon, ActionWidth: 120}, 830, theme).(woxwidget.Container)
	storageFlex := storageCard.Child.(woxwidget.Flex).Children[0].(woxwidget.Flex)
	if storageFlex.CrossAxisAlignment != woxwidget.CrossAxisCenter {
		t.Fatal("manage button must be centered beside the storage title and help block")
	}
	if got := buttonHeight(storageFlex.Children[1]); got != 32 {
		t.Fatalf("manage button height = %v, want shared 32", got)
	}
	manageContent := focusedControlGesture(storageFlex.Children[1]).Child.(woxwidget.Container).Child.(woxwidget.Align).Child.(woxwidget.Flex)
	manageLeadIcon := manageContent.Children[0].(woxwidget.Image)
	if manageLeadIcon.Source != manageIcon || manageLeadIcon.Width != 16 || manageLeadIcon.Height != 16 {
		t.Fatalf("manage button leading icon = %+v, want 16x16 ManageIcon", manageLeadIcon)
	}

	viewIcon := &woxui.Image{}
	backupsRow := cloudPluginBackupsRow(CloudPluginBackupsProps{Visible: true, SectionLabel: "Plugin Config Backups", ViewLabel: "View Backups", ViewIcon: viewIcon, ActionWidth: 120}, 830, theme).(woxwidget.Container)
	backupsFlex := backupsRow.Child.(woxwidget.Flex)
	if got := buttonHeight(backupsFlex.Children[1]); got != 32 {
		t.Fatalf("backups button height = %v, want shared 32", got)
	}
	backupsContent := focusedControlGesture(backupsFlex.Children[1]).Child.(woxwidget.Container).Child.(woxwidget.Align).Child.(woxwidget.Flex)
	backupsLeadIcon := backupsContent.Children[0].(woxwidget.Image)
	if backupsLeadIcon.Source != viewIcon || backupsLeadIcon.Width != 16 || backupsLeadIcon.Height != 16 {
		t.Fatalf("backups button leading icon = %+v, want 16x16 ViewIcon", backupsLeadIcon)
	}

	deviceHeader := cloudDeviceHeader(CloudDevicesProps{SectionLabel: "Devices"}, 830, theme).(woxwidget.Container)
	if deviceHeader.Height != 1+theme.Scaled(woxcomponent.SectionLabelHeight) {
		t.Fatal("device header must use the shared section geometry")
	}
	for _, button := range []woxwidget.Widget{syncRow.Children[2], storageFlex.Children[1], backupsFlex.Children[1]} {
		if got := focusedControlGesture(button).Child.(woxwidget.Container).Width; got != 120 {
			t.Fatalf("cloud action width = %v, want shared width 120", got)
		}
	}
}

func TestCloudRefreshButtonWidthIncludesLeadingIcon(t *testing.T) {
	plain := cloudFormButtonWidth("Refresh", false)
	withIcon := cloudFormButtonWidth("Refresh", true)
	if withIcon <= plain {
		t.Fatalf("refresh width with icon = %v, want greater than plain width %v", withIcon, plain)
	}
	if withIcon-plain != 24 {
		t.Fatalf("refresh width delta = %v, want 24", withIcon-plain)
	}
	cjkWithIcon := cloudFormButtonWidth("刷新", true)
	if cjkWithIcon < 80 {
		t.Fatalf("CJK refresh width with icon = %v, want at least 80", cjkWithIcon)
	}
}

func TestCloudSyncOptionsGroupsSettingsSwitchAndPluginExclusionsBeforeDevices(t *testing.T) {
	const description = "Ctrl ↔ Cmd and Alt ↔ Option"
	var launchChanged, queryChanged, launcherChanged bool
	options := CloudSyncOptionsProps{
		SectionLabel: "Sync Options",
		Groups: []CloudSyncOptionGroupProps{{
			ID:          "cloud-sync-cross-platform-hotkeys",
			Title:       "Sync shortcuts across platforms",
			Description: description,
			Items: []CloudSyncOptionToggleProps{
				{ID: "cloud-sync-cross-platform-launch-hotkeys", Title: "Launch shortcuts", Description: "Main and selection", OnToggle: func(v bool) { launchChanged = v }},
				{ID: "cloud-sync-cross-platform-query-hotkeys", Title: "Query shortcuts", Description: "Saved queries and results", OnToggle: func(v bool) { queryChanged = v }},
				{ID: "cloud-sync-cross-platform-launcher-hotkeys", Title: "In-launcher shortcuts", Description: "Action panel and navigation", OnToggle: func(v bool) { launcherChanged = v }},
			},
		}},
		Plugins: CloudPluginExclusionsProps{SectionLabel: "Plugin Sync Exclusions"},
	}
	page := CloudSettingsPage(CloudSettingsPageProps{
		Width: 480, Height: 640, Account: CloudAccountProps{LoggedIn: true}, Options: options,
	}).(woxwidget.Container)
	scroll := page.Child.(woxwidget.Stateful).Widget.(woxcomponent.ScrollViewProps)
	sections := scroll.Content.(woxwidget.Container).Child.(woxwidget.Flex).Children
	group := sections[5].(woxwidget.Container).Child.(woxwidget.Flex).Children
	if len(group) != 3 || group[2] == nil {
		t.Fatal("sync options must contain a section title, a hotkey option group, and the plugin exclusion table")
	}

	hotkeyGroup := group[1].(woxwidget.Container).Child.(woxwidget.Flex).Children
	header := hotkeyGroup[0].(woxwidget.Stateful).Widget.(cloudShortcutHeader)
	if header.group.Title != options.Groups[0].Title || header.group.Description != description {
		t.Fatal("shortcut group header and help must appear above the toggle card")
	}
	cardRows := hotkeyGroup[1].(woxwidget.Container).Child.(woxwidget.Flex).Children
	// 3 rows + 2 dividers = 5 children
	if len(cardRows) != 5 {
		t.Fatalf("option group card rows = %d, want 5 (3 switches + 2 dividers)", len(cardRows))
	}

	expectedIDs := []string{
		"setting-switch-cloud-sync-cross-platform-launch-hotkeys",
		"setting-switch-cloud-sync-cross-platform-query-hotkeys",
		"setting-switch-cloud-sync-cross-platform-launcher-hotkeys",
	}
	for i, wantID := range expectedIDs {
		rowContainer := cardRows[i*2].(woxwidget.Container)
		if rowContainer.Padding.Top != 12 || rowContainer.Padding.Bottom != 12 || rowContainer.Padding.Left != 16 || rowContainer.Padding.Right != 16 {
			t.Fatalf("row %d padding = %+v, want symmetric 16x12", i, rowContainer.Padding)
		}
		row := rowContainer.Child.(woxwidget.Flex)
		if row.CrossAxisAlignment != woxwidget.CrossAxisCenter {
			t.Fatalf("row %d cross-axis alignment = %v, want CrossAxisCenter", i, row.CrossAxisAlignment)
		}
		switchControl := row.Children[1].(woxwidget.Semantics)
		if switchControl.AutomationID != wantID || switchControl.Checked || switchControl.Disabled {
			t.Fatalf("switch %d = %+v, want unchecked enabled switch %q", i, switchControl, wantID)
		}
		if err := switchControl.OnAction(woxui.AccessibilityActionToggle, ""); err != nil {
			t.Fatalf("switch %d toggle error = %v", i, err)
		}
	}
	if !launchChanged || !queryChanged || !launcherChanged {
		t.Fatalf("toggles = (%v, %v, %v), want all true", launchChanged, queryChanged, launcherChanged)
	}

	// Unavailable sync preserves individual checked states and disables editing.
	options.Groups[0].Items[0].Enabled = false
	options.Groups[0].Items[1].Enabled = true
	options.Groups[0].Items[2].Enabled = true
	for i := range options.Groups[0].Items {
		options.Groups[0].Items[i].OnToggle = nil
	}
	disabled := cloudSyncOptions(options, CloudConfigNotesProps{}, 408, woxcomponent.ControlTheme{}).(woxwidget.Container)
	disabledRows := disabled.Child.(woxwidget.Flex).Children[1].(woxwidget.Container).Child.(woxwidget.Flex).Children[1].(woxwidget.Container).Child.(woxwidget.Flex).Children
	wantChecked := []bool{false, true, true}
	for i, want := range wantChecked {
		row := disabledRows[i*2].(woxwidget.Container).Child.(woxwidget.Flex)
		switchControl := row.Children[1].(woxwidget.Semantics)
		if switchControl.Checked != want || !switchControl.Disabled || len(switchControl.Actions) != 0 {
			t.Fatalf("disabled switch %d = %+v, want checked=%v disabled=true", i, switchControl, want)
		}
	}

	// Verify narrow & wide layouts across density scales stay within bounds without clipping.
	for _, scale := range []float32{0.9, 1, 1.1, 1.2} {
		for _, width := range []float32{360, 830} {
			theme := woxcomponent.ControlTheme{DensityScale: scale}
			rendered := woxwidget.Semantics{Key: "group", Child: cloudSyncOptionGroup(options.Groups[0], width, theme)}
			host := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget { return rendered })
			host.AttachServices(translatedLabelHostServices{})
			host.Frame(&woxui.DisplayList{}, woxui.FrameInfo{Size: woxui.Size{Width: width, Height: 600}, Scale: 1.5, PixelSize: woxui.PixelSize{Width: int(width * 1.5), Height: 900}})
			bounds, ok := host.BoundsForKey("group")
			host.Dispose()
			if !ok || bounds.Height <= 0 || bounds.Width > width+0.1 {
				t.Fatalf("width %v scale %v: option group bounds invalid: %+v", width, scale, bounds)
			}
		}
	}
}

func TestCloudActionMenuUsesPaddedContentSize(t *testing.T) {
	menu := cloudActionMenu(CloudActionMenuProps{Items: []CloudActionMenuItemProps{{ID: "account", Label: "Account", OnTap: func() {}}, {ID: "logout", Label: "Log out", OnTap: func() {}}}}, 200, woxcomponent.ControlTheme{})
	builder := menu.Child.(woxwidget.LayoutBuilder)
	scroll := builder.Build(woxui.Size{Width: 188, Height: 80}).(woxwidget.Stateful).Widget.(woxcomponent.ScrollViewProps)
	rowWidget := scroll.Content.(woxwidget.Flex).Children[0]
	gesture := focusedControlGesture(rowWidget)
	row := gesture.Child.(woxwidget.Container)
	if scroll.Width != 188 || scroll.Height != 80 || row.Width != 188 {
		t.Fatalf("cloud action content = scroll %.0fx%.0f row %.0f, want 188x80/188", scroll.Width, scroll.Height, row.Width)
	}
	if gesture.OnHoverAt == nil {
		t.Fatal("cloud action menu item should expose hover feedback")
	}
}

func TestCloudAccountActionsUseCenteredSharedDropdownIndicator(t *testing.T) {
	theme := woxcomponent.ControlTheme{TextSecondary: woxui.Color{A: 255}}
	button := cloudMenuButton("cloud-account-action", "account@example.com", func() {}, theme).(woxwidget.Stateful).Widget.(woxcomponent.IconButtonProps)
	if button.Width != 32 || button.Height != 32 || button.HoverBackground.A == 0 || button.OnHoverAt != nil {
		t.Fatalf("account dropdown button = %+v, want hoverable 32x32 icon button without tooltip", button)
	}
	indicator := button.Icon.(woxwidget.Painter)
	if indicator.Width != 32 || indicator.Height != 32 {
		t.Fatalf("account dropdown indicator = %vx%v, want 32x32", indicator.Width, indicator.Height)
	}
}

func TestCloudPluginExclusionDialogUsesFlutterRowEditorChrome(t *testing.T) {
	selectedIcon := &woxui.Image{}
	dialog := CloudPluginExclusionDialog(CloudPluginExclusionDialogProps{
		Width: 1200, Height: 800, PanelWidth: 648, PanelHeight: CloudPluginExclusionDialogHeight, FieldLabel: "Plugin", Selected: "plugin-a", SelectedName: "Plugin A",
		SelectedIcon: selectedIcon, CancelLabel: "Cancel", SaveLabel: "Save", Theme: woxcomponent.ControlTheme{}, OnCancel: func() {}, OnSave: func() {},
	}).(woxwidget.Stateful)
	props := dialog.Widget.(woxcomponent.DialogProps)
	if props.Width != 648 || props.Height != CloudPluginExclusionDialogHeight || props.Radius != 20 {
		t.Fatalf("dialog geometry = %vx%v radius %v, want 648x%v radius 20", props.Width, props.Height, props.Radius, CloudPluginExclusionDialogHeight)
	}
	if props.Padding != (woxwidget.Insets{Left: 24, Top: 24, Right: 24, Bottom: 24}) {
		t.Fatalf("dialog padding = %+v, want 24px all around", props.Padding)
	}
	child := props.Child.(woxwidget.Flex)
	if len(child.Children) != 2 || child.Gap != 12 {
		t.Fatalf("dialog content = %d children gap %v, want field/actions with 12px gap", len(child.Children), child.Gap)
	}
	field := child.Children[0].(woxwidget.Container)
	actionsFooter := child.Children[1].(woxwidget.Container)
	if actionsFooter.Height != SettingsDialogActionsHeight || actionsFooter.Padding.Top != SettingsDialogActionsHeight-settingsDialogActionHeight {
		t.Fatalf("plugin exclusion footer = height %v padding %+v, want shared settings actions", actionsFooter.Height, actionsFooter.Padding)
	}
	actions := actionsFooter.Child.(woxwidget.Align)
	if actions.Horizontal != 1 || actions.Height != settingsDialogActionHeight {
		t.Fatalf("plugin exclusion actions = height %v alignment %v, want right-aligned compact row", actions.Height, actions.Horizontal)
	}
	if field.Height+child.Gap+actionsFooter.Height+props.Padding.Top+props.Padding.Bottom != props.Height {
		t.Fatal("plugin exclusion dialog should not reserve extra space below its actions")
	}
	fieldLayout := field.Child.(woxwidget.Flex)
	selectSemantics := fieldLayout.Children[1].(woxwidget.Flex).Children[0].(woxwidget.Semantics)
	selectTrigger := focusedControlGesture(selectSemantics).Child.(woxwidget.Container)
	selectContent := selectTrigger.Child.(woxwidget.Flex)
	if selectContent.Children[0].(woxwidget.Align).Child.(woxwidget.Image).Source != selectedIcon {
		t.Fatal("selected plugin icon is not forwarded to the closed dropdown")
	}

	empty := cloudPluginExclusionsCard(CloudPluginExclusionsProps{
		SectionLabel: "Plugin Sync Exclusions", Tips: "Plugins added to this table will not sync their data or settings.",
		AddLabel: "Add", ColumnLabel: "Plugin",
	}, 700, FormTableFieldHeight(true, "Plugins added to this table will not sync their data or settings.", 0, 260), woxcomponent.ControlTheme{})
	emptyChildren := empty.(woxwidget.Container).Child.(woxwidget.Flex).Children
	if len(emptyChildren) != 1 {
		t.Fatalf("empty exclusions children = %d, want only the header", len(emptyChildren))
	}

	rowIcon := &woxui.Image{}
	card := cloudPluginExclusionsCard(CloudPluginExclusionsProps{
		SectionLabel: "Exclusions", ColumnLabel: "Plugin", Tips: "Tips", Items: []CloudPluginExclusionProps{{Name: "Plugin A", Icon: rowIcon}},
	}, 700, 140, woxcomponent.ControlTheme{}).(woxwidget.Container)
	cardFlex := card.Child.(woxwidget.Flex)
	grid := cardFlex.Children[1].(woxwidget.Stateful).Widget.(formTableGridProps)
	if grid.field.Rows[0].Cells[0].Icon != rowIcon || grid.field.Rows[0].Cells[0].IconSize != 18 {
		t.Fatal("plugin table row does not preserve the 18px plugin icon")
	}

	choiceDialog := CloudPluginExclusionDialog(CloudPluginExclusionDialogProps{
		Width: 1200, Height: 800, PanelWidth: 648, PanelHeight: CloudPluginExclusionDialogHeight, FieldLabel: "Plugin", Selected: "plugin-a", SelectedName: "Plugin A", ChoiceOpen: true,
		Choices: []SettingsChoice{{Value: "plugin-a", Label: "Plugin A"}}, Theme: woxcomponent.ControlTheme{}, OnCancel: func() {}, OnSave: func() {},
	}).(woxwidget.Stack)
	if len(choiceDialog.Children) != 2 {
		t.Fatalf("choice dialog layers = %d, want dialog and anchored choice menu", len(choiceDialog.Children))
	}
	choice := choiceDialog.Children[1].Child.(woxwidget.Stateful).Widget.(SettingsChoiceProps)
	if choice.ID != "cloud-plugin-exclusion-choice" || choice.CurrentValue != "plugin-a" {
		t.Fatalf("choice props = %+v, want cloud plugin selector with current value", choice)
	}
}

// TestCloudDeviceRowsKeepIdentityAndActivity verifies narrow layouts and full-date tooltips.
func TestCloudDeviceRowsKeepIdentityAndActivity(t *testing.T) {
	icon := &woxui.Image{}
	var revoked bool
	props := CloudDevicesProps{LastActiveLabel: "Last active", Items: []CloudDeviceProps{
		{ID: "current", Name: "A long current device name", CurrentLabel: "这台设备", Icon: icon, Detail: "Windows", LastSeen: "Today 00:17"},
		{ID: "revoke", Name: "arch", Detail: "Linux", Icon: icon, LastSeen: "Today 00:16", RevokeLabel: "Revoke", ShowRevoke: true, RevokeEnabled: true, OnRevoke: func() { revoked = true }},
	}}
	for _, scale := range []float32{0.9, 1, 1.1, 1.2} {
		for _, width := range []float32{360, 830} {
			theme := woxcomponent.ControlTheme{DensityScale: scale}
			card := cloudDeviceCard(props, width, theme).(woxwidget.Container)
			rows := card.Child.(woxwidget.Flex)
			rowIndex := 0
			if len(rows.Children) != len(props.Items) {
				t.Fatal("device list must not reserve a separate activity header row")
			}
			row := rows.Children[rowIndex].(woxwidget.Container)
			content := row.Child.(woxwidget.Flex)
			if content.Children[0].(woxwidget.Image).Source != icon {
				t.Fatal("device row lost platform icon")
			}
			labels := content.Children[1].(woxwidget.Expanded).Child.(woxwidget.Flex)
			name := labels.Children[0].(woxwidget.Flex)
			tag := name.Children[1].(woxwidget.Container)
			if tag.BorderWidth != 0 || tag.Child.(woxwidget.TextBlock).Value != "这台设备" {
				t.Fatal("current device must use shared metadata tag")
			}
			// Keep the semantics inside Expanded so the probe does not change flex allocation.
			content.Children[1] = woxwidget.Expanded{Child: woxwidget.Semantics{Key: "identity", Child: labels}}
			row.Child = content
			host := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget { return row })
			host.AttachServices(translatedLabelHostServices{})
			host.Frame(&woxui.DisplayList{}, woxui.FrameInfo{Size: woxui.Size{Width: width, Height: 160}, Scale: 1.5, PixelSize: woxui.PixelSize{Width: int(width * 1.5), Height: 240}})
			bounds, ok := host.BoundsForKey("identity")
			host.Dispose()
			if !ok || bounds.Width <= 0 || bounds.X+bounds.Width > width {
				t.Fatalf("identity overflow at width %v scale %v: %+v", width, scale, bounds)
			}
			other := rows.Children[rowIndex+1].(woxwidget.Container).Child.(woxwidget.Flex)
			focusedControlGesture(other.Children[len(other.Children)-1]).OnTap()
		}
	}
	if !revoked {
		t.Fatal("device revoke callback was lost")
	}
}

// TestCloudSyncStatusAndDetailRemainSeparate allows wrapped errors and progress below the state.
func TestCloudSyncStatusAndDetailRemainSeparate(t *testing.T) {
	card := cloudSyncCard(CloudSyncProps{Label: "Sync error", Detail: "A long network error that must stay readable", ButtonLabel: "Sync now"}, 360, woxcomponent.ControlTheme{}).(woxwidget.Container)
	labels := card.Child.(woxwidget.Flex).Children[1].(woxwidget.Expanded).Child.(woxwidget.Flex)
	status := labels.Children[0].(woxwidget.TextBlock)
	detail := labels.Children[1].(woxwidget.TextBlock)
	if status.Value != "Sync error" || detail.Value == "" || detail.MaxLines != 0 || card.Height != 0 {
		t.Fatal("status and detail must remain separate and allow wrapping")
	}
}

// TestCloudSignedOutIntroKeepsAuthenticationBeforePlans covers Option B centered hero, primary trial CTA, and responsive offer grid.
func TestCloudSignedOutIntroKeepsAuthenticationBeforePlans(t *testing.T) {
	intro := CloudIntroProps{
		Headline:        "Wox Cloud Sync",
		Description:     "End-to-end encrypted settings and plugin sync across unlimited devices.",
		PrimaryCTALabel: "Start 7-day free trial",
		TrialBanner:     "No credit card required · No automatic renewal",
		Offers:          []CloudOfferCardProps{{ID: "annual_pass", Title: "Annual Pass", Price: "$19.90", PeriodLabel: "/ year", Recommended: true}, {ID: "monthly_pass", Title: "Monthly Pass", Price: "$1.99", PeriodLabel: "/ month"}},
	}
	var login, register bool
	account := CloudAccountProps{LoginLabel: "登录", RegisterLabel: "创建账号", ActionsEnabled: true, OnLogin: func() { login = true }, OnRegister: func() { register = true }}
	for _, density := range []float32{0.9, 1, 1.1, 1.2} {
		for _, width := range []float32{360, 900} {
			theme := woxcomponent.ControlTheme{DensityScale: density, Text: woxui.Color{R: 255, G: 255, B: 255, A: 255}, Border: woxui.Color{R: 180, G: 180, B: 180, A: 255}}
			root := cloudIntro(intro, account, width, theme).(woxwidget.Container)
			content := root.Child.(woxwidget.Flex)
			hero := content.Children[0].(woxwidget.Container).Child.(woxwidget.Flex)
			if hero.CrossAxisAlignment != woxwidget.CrossAxisCenter {
				t.Fatal("hero must be horizontally centered")
			}
			headerRow := hero.Children[0].(woxwidget.Flex)
			if headerRow.Axis != woxwidget.Horizontal || headerRow.CrossAxisAlignment != woxwidget.CrossAxisCenter || len(headerRow.Children) != 2 {
				t.Fatalf("hero header row = axis %v align %v items %d, want centered horizontal icon + title", headerRow.Axis, headerRow.CrossAxisAlignment, len(headerRow.Children))
			}
			actions := hero.Children[2].(woxwidget.Container).Child.(woxwidget.Flex)
			focusedControlGesture(actions.Children[0]).OnTap()
			focusedControlGesture(actions.Children[1]).OnTap()

			plan := content.Children[1].(woxwidget.Grid)
			wantColumns := 2
			if width < theme.Scaled(620) {
				wantColumns = 1
			}
			if plan.Columns != wantColumns || len(plan.Children) != 2 || plan.CrossAxisAlignment != woxwidget.CrossAxisStretch {
				t.Fatalf("offer grid = %d columns %d cards, want %d columns and 2 equal-height cards", plan.Columns, len(plan.Children), wantColumns)
			}
			content.Children[1] = woxwidget.Semantics{Key: "plans", Child: plan}
			root.Child = content
			host := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget { return root })
			host.AttachServices(translatedLabelHostServices{})
			host.Frame(&woxui.DisplayList{}, woxui.FrameInfo{Size: woxui.Size{Width: width, Height: 1600}, Scale: 1.5, PixelSize: woxui.PixelSize{Width: int(width * 1.5), Height: 2400}})
			loginBounds, loginOK := host.BoundsForKey("cloud-login")
			registerBounds, registerOK := host.BoundsForKey("cloud-register")
			planBounds, planOK := host.BoundsForKey("plans")
			host.Dispose()
			if !loginOK || !registerOK || !planOK || loginBounds.Y+loginBounds.Height > planBounds.Y || registerBounds.Y+registerBounds.Height > planBounds.Y || loginBounds.X+loginBounds.Width > width || planBounds.X+planBounds.Width > width {
				t.Fatalf("width %v density %v: authentication must fit before plan cards: login=%+v register=%+v plans=%+v", width, density, loginBounds, registerBounds, planBounds)
			}
		}
	}
	if !login || !register {
		t.Fatal("authentication callbacks were lost")
	}
}

func TestCloudOfferCardShowsServerCopyAndOnlyBuyableWhenSignedIn(t *testing.T) {
	theme := woxcomponent.ControlTheme{}
	var tapped string
	card := CloudOfferCardProps{
		ID: "annual_pass", Title: "One-Year Pass", Badge: "Best value", Price: "$18", PeriodLabel: "/ 365 days", Subtitle: "One-time payment",
		PaymentMethods: []string{"Alipay", "WeChat Pay"}, Features: []string{"Unlimited devices"}, CTALabel: "Buy", Recommended: true,
		ShowCTA: true, CTAEnabled: true, OnTap: func() { tapped = "annual_pass" },
	}
	root := cloudOfferCard(card, 400, theme).(woxwidget.Container)
	children := root.Child.(woxwidget.Flex).Children
	// title row, price row, subtitle, payment methods, divider, features, CTA
	if len(children) != 7 {
		t.Fatalf("signed-in offer card has %d sections, want 7", len(children))
	}
	if methods := children[3].(woxwidget.Wrap); len(methods.Children) != 2 {
		t.Fatalf("payment methods = %d, want one tag per server method", len(methods.Children))
	}
	focusedControlGesture(children[len(children)-1]).OnTap()
	if tapped != "annual_pass" {
		t.Fatal("card CTA must report its offer id")
	}

	card.ShowCTA = false
	informational := cloudOfferCard(card, 400, theme).(woxwidget.Container).Child.(woxwidget.Flex).Children
	if len(informational) != 6 {
		t.Fatalf("signed-out offer card has %d sections, want 6 without a CTA", len(informational))
	}
	card.PeriodLabel = ""
	priceRow := cloudOfferCard(card, 400, theme).(woxwidget.Container).Child.(woxwidget.Flex).Children[1].(woxwidget.Flex)
	if len(priceRow.Children) != 1 {
		t.Fatal("empty period label must not leave a blank text in the price row")
	}
}

func TestCloudPlanRowShowsOnlyAvailableActions(t *testing.T) {
	theme := woxcomponent.ControlTheme{
		Text:          woxui.Color{R: 245, G: 245, B: 247, A: 255},
		TextSecondary: woxui.Color{R: 168, G: 168, B: 179, A: 255},
		ChromeText:    woxui.Color{R: 168, G: 168, B: 179, A: 255},
		Accent:        woxui.Color{R: 245, G: 245, B: 247, A: 255},
		AccentText:    woxui.Color{R: 22, G: 22, B: 26, A: 255},
	}
	row := func(props CloudAccountProps) []woxwidget.Widget {
		return cloudPlanRow(props, 830, theme).(woxwidget.Container).Child.(woxwidget.Flex).Children[1].(woxwidget.Flex).Children
	}
	// redeem + dropdown (no divider when only one text action is present)
	if got := len(row(CloudAccountProps{PlanStatus: "Trial", RedeemLabel: "Redeem"})); got != 2 {
		t.Fatalf("plan actions with redeem only = %d, want 2", got)
	}
	// renew + dropdown (no divider when only one text action is present)
	if got := len(row(CloudAccountProps{PlanStatus: "Active", RenewLabel: "Renew"})); got != 2 {
		t.Fatalf("plan actions with renew only = %d, want 2", got)
	}
	// trial + renew + hairline divider + redeem + dropdown
	allActions := row(CloudAccountProps{PlanStatus: "Trial", TrialLabel: "Start trial", RenewLabel: "Renew", RedeemLabel: "Redeem"})
	if got := len(allActions); got != 5 {
		t.Fatalf("plan actions = %d, want 5 (trial, renew, divider, redeem, menu)", got)
	}
	trialBox := focusedControlGesture(allActions[0]).Child.(woxwidget.Container)
	if trialBox.Height != 32 || trialBox.Color != theme.Accent {
		t.Fatalf("trial button = height %v color %+v, want primary 32px", trialBox.Height, trialBox.Color)
	}
	for _, item := range []struct {
		name   string
		widget woxwidget.Widget
	}{
		{"renew", allActions[1]},
		{"redeem", allActions[3]},
	} {
		box := focusedControlGesture(item.widget).Child.(woxwidget.Container)
		if box.Height != 32 || box.Color.A != 0 {
			t.Fatalf("%s text action = height %v bg %+v, want borderless transparent 32px", item.name, box.Height, box.Color)
		}
	}
	divider := allActions[2].(woxwidget.Container)
	if divider.Width != 1 || divider.Height != 12 {
		t.Fatalf("plan action divider = %vx%v, want 1x12", divider.Width, divider.Height)
	}
	menuButton := allActions[4].(woxwidget.Stateful).Widget.(woxcomponent.IconButtonProps)
	if menuButton.Width != 32 || menuButton.Height != 32 {
		t.Fatalf("plan dropdown button = %vx%v, want 32x32 aligned with account dropdown", menuButton.Width, menuButton.Height)
	}

	summaryTitle := cloudPlanRow(CloudAccountProps{PlanLabel: "Plan", PlanStatus: "Trial"}, 830, theme).(woxwidget.Container).Child.(woxwidget.Flex).Children[0].(woxwidget.Expanded).Child.(woxwidget.Flex).Children[0].(woxwidget.Flex)
	if len(summaryTitle.Children) != 2 {
		t.Fatalf("plan summary title items = %d, want label and status tag", len(summaryTitle.Children))
	}
	// Narrow windows stack the summary above its actions.
	narrow := cloudPlanRow(CloudAccountProps{PlanStatus: "Trial"}, 400, theme).(woxwidget.Container).Child.(woxwidget.Flex)
	if narrow.Axis != woxwidget.Vertical {
		t.Fatal("plan row must stack when narrow")
	}

	// Verify narrow and wide layouts across density scales render within bounds without clipping.
	for _, scale := range []float32{0.9, 1, 1.1, 1.2} {
		for _, width := range []float32{360, 830} {
			scaledTheme := theme
			scaledTheme.DensityScale = scale
			rendered := woxwidget.Semantics{Key: "plan-row", Child: cloudPlanRow(CloudAccountProps{
				PlanLabel: "套餐", PlanStatus: "已开通 · 剩余 364 天", PlanTips: "有效期至 2027-12-14 · 后台自动同步已开启",
				RenewLabel: "续期", RedeemLabel: "兑换码", ActionsEnabled: true,
			}, width, scaledTheme)}
			host := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget { return rendered })
			host.AttachServices(translatedLabelHostServices{})
			host.Frame(&woxui.DisplayList{}, woxui.FrameInfo{Size: woxui.Size{Width: width, Height: 300}, Scale: 1.5, PixelSize: woxui.PixelSize{Width: int(width * 1.5), Height: 450}})
			bounds, ok := host.BoundsForKey("plan-row")
			host.Dispose()
			if !ok || bounds.Height <= 0 || bounds.Width > width+0.1 {
				t.Fatalf("width %v scale %v: plan row bounds invalid: %+v", width, scale, bounds)
			}
		}
	}
}

func TestCloudIntroShowsTrialBannerOnlyWhenProvided(t *testing.T) {
	theme := woxcomponent.ControlTheme{}
	intro := CloudIntroProps{Headline: "Wox Cloud Sync", Offers: []CloudOfferCardProps{{ID: "a"}}}
	withoutBanner := cloudIntroHero(intro, CloudAccountProps{}, 900, theme).(woxwidget.Container).Child.(woxwidget.Flex).Children
	if len(withoutBanner) != 3 {
		t.Fatalf("hero items = %d, want header row, description and actions", len(withoutBanner))
	}
	intro.TrialBanner = "No credit card required · No automatic renewal"
	withBanner := cloudIntroHero(intro, CloudAccountProps{}, 900, theme).(woxwidget.Container).Child.(woxwidget.Flex).Children
	if len(withBanner) != 4 {
		t.Fatalf("hero items = %d, want trial caption below actions", len(withBanner))
	}
}

func TestCloudIntroGuideRendersCloudDriveRecommendationAndAction(t *testing.T) {
	var openedBackup bool
	intro := CloudIntroProps{
		Headline:        "Wox Cloud Sync",
		Description:     "End-to-end encrypted settings and plugin sync across unlimited devices.",
		PrimaryCTALabel: "Start 7-day free trial",
		Guide: CloudSyncGuideProps{
			DriveTitle:       "Try a cloud drive first",
			DriveBadge:       "Free",
			DriveDescription: "Most users don't need a paid sync service. Change Configuration Location in Backup & Logs to an iCloud Drive, OneDrive, or Dropbox folder to sync for free across devices on the same OS.",
			DriveActionLabel: "Open Backup & Logs",
			WhenTitle:        "When to use Wox Cloud Sync",
			WhenItems: []string{
				"Cross-platform setups (macOS, Windows, Linux)",
				"Multiple active devices",
				"No third-party drive needed",
				"Support Wox development",
			},
			OnOpenBackup: func() { openedBackup = true },
		},
		Offers: []CloudOfferCardProps{
			{
				ID: "annual_pass", Title: "Annual Pass", Badge: "Save 17%", Price: "$19.90", PeriodLabel: "/ year",
				Subtitle:       "One-time payment · valid for 365 days · no auto-renewal",
				PaymentMethods: []string{"Alipay", "WeChat Pay", "Card", "Apple Pay"},
				Features:       []string{"Unlimited devices", "Background auto sync", "End-to-end encryption", "1 GB encrypted file storage"},
				Recommended:    true,
			},
			{
				ID: "monthly_pass", Title: "Monthly Pass", Price: "$1.99", PeriodLabel: "/ month",
				Subtitle:       "One-time payment · valid for 30 days · no auto-renewal",
				PaymentMethods: []string{"Alipay", "WeChat Pay", "Card", "Apple Pay"},
				Features:       []string{"Unlimited devices", "Background auto sync", "End-to-end encryption", "1 GB encrypted file storage"},
			},
		},
	}
	account := CloudAccountProps{LoginLabel: "Log In", RegisterLabel: "Sign Up", ActionsEnabled: true}

	for _, density := range []float32{0.9, 1, 1.1, 1.2} {
		for _, width := range []float32{360, 900} {
			theme := woxcomponent.ControlTheme{
				DensityScale: density,
				Text:         woxui.Color{R: 255, G: 255, B: 255, A: 255},
				Border:       woxui.Color{R: 180, G: 180, B: 180, A: 255},
				Success:      woxui.Color{R: 48, G: 209, B: 88, A: 255},
			}
			root := cloudIntro(intro, account, width, theme).(woxwidget.Container)
			content := root.Child.(woxwidget.Flex)
			if len(content.Children) != 3 {
				t.Fatalf("width %v density %v: intro children = %d, want 3 (hero, guide, offers)", width, density, len(content.Children))
			}

			guideCard := content.Children[1].(woxwidget.Container)
			guideSections := guideCard.Child.(woxwidget.Flex).Children
			if len(guideSections) != 3 {
				t.Fatalf("width %v density %v: guide sections = %d, want 3 (drive, divider, when)", width, density, len(guideSections))
			}
			topSection := guideSections[0].(woxwidget.Flex)
			wantAxis := woxwidget.Horizontal
			if width < 520 {
				wantAxis = woxwidget.Vertical
			}
			if topSection.Axis != wantAxis {
				t.Fatalf("width %v density %v: top drive axis = %v, want %v", width, density, topSection.Axis, wantAxis)
			}
			whenSection := guideSections[2].(woxwidget.Flex)
			bulletList := whenSection.Children[1].(woxwidget.Flex)
			if len(bulletList.Children) != 4 {
				t.Fatalf("width %v density %v: bullet count = %d, want 4", width, density, len(bulletList.Children))
			}
			if width == 900 && density == 1 {
				focusedControlGesture(topSection.Children[1]).OnTap()
			}

			content.Children[1] = woxwidget.Semantics{Key: "guide", Child: content.Children[1]}
			content.Children[2] = woxwidget.Semantics{Key: "plans", Child: content.Children[2]}
			root.Child = content
			host := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget { return root })
			host.AttachServices(translatedLabelHostServices{})
			host.Frame(&woxui.DisplayList{}, woxui.FrameInfo{Size: woxui.Size{Width: width, Height: 2000}, Scale: 1.5, PixelSize: woxui.PixelSize{Width: int(width * 1.5), Height: 3000}})
			loginBounds, loginOK := host.BoundsForKey("cloud-login")
			guideBounds, guideOK := host.BoundsForKey("guide")
			planBounds, planOK := host.BoundsForKey("plans")
			host.Dispose()
			if !loginOK || !guideOK || !planOK {
				t.Fatalf("width %v density %v: missing bounds login=%v guide=%v plans=%v", width, density, loginOK, guideOK, planOK)
			}
			if guideBounds.Height <= 0 || guideBounds.Width > width+0.1 {
				t.Fatalf("width %v density %v: invalid guide bounds %+v", width, density, guideBounds)
			}
			if loginBounds.Y+loginBounds.Height > guideBounds.Y || guideBounds.Y+guideBounds.Height > planBounds.Y {
				t.Fatalf("width %v density %v: guide must sit between auth and plans: login=%+v guide=%+v plans=%+v", width, density, loginBounds, guideBounds, planBounds)
			}
			if width == 900 && density == 1 && planBounds.Y+planBounds.Height > 680 {
				t.Fatalf("signed-out intro height = %v, want <= 680 to fit default settings viewport without scrolling", planBounds.Y+planBounds.Height)
			}
		}
	}
	if !openedBackup {
		t.Fatal("open backup action callback was not invoked")
	}
}

func TestCloudSettingsPageOmitsPageHeaderOnlyWhenSignedOut(t *testing.T) {
	theme := woxcomponent.ControlTheme{}
	pageChildren := func(loggedIn bool) []woxwidget.Widget {
		root := CloudSettingsPage(CloudSettingsPageProps{Width: 900, Height: 700, Title: "Cloud Sync", Account: CloudAccountProps{LoggedIn: loggedIn}, Theme: theme}).(woxwidget.Container)
		content := root.Child.(woxwidget.Stateful).Widget.(woxcomponent.ScrollViewProps).Content.(woxwidget.Container)
		return content.Child.(woxwidget.Flex).Children
	}
	if got := len(pageChildren(false)); got != 1 {
		t.Fatalf("signed-out page children = %d, want 1 (centered intro without duplicate page header)", got)
	}
	if got := len(pageChildren(true)); got < 2 {
		t.Fatalf("signed-in page children = %d, want page header plus account sections", got)
	}
}

func TestCloudSettingsPageShowsLoadingPlaceholderInsteadOfIntroFlash(t *testing.T) {
	theme := woxcomponent.ControlTheme{}
	root := CloudSettingsPage(CloudSettingsPageProps{
		Width: 900, Height: 700, LoadingPlaceholder: "Loading...", Intro: CloudIntroProps{Headline: "Fallback"}, Theme: theme,
	}).(woxwidget.Container)
	content := root.Child.(woxwidget.Stateful).Widget.(woxcomponent.ScrollViewProps).Content.(woxwidget.Container)
	children := content.Child.(woxwidget.Flex).Children
	if len(children) != 1 {
		t.Fatalf("loading page children = %d, want 1 centered placeholder", len(children))
	}
	align, ok := children[0].(woxwidget.Align)
	if !ok {
		t.Fatalf("loading placeholder = %T, want Align", children[0])
	}
	if text, ok := align.Child.(woxwidget.Text); !ok || text.Value != "Loading..." {
		t.Fatalf("loading placeholder child = %#v, want Text(\"Loading...\")", align.Child)
	}
}

func TestCloudFormOverlayPlacesLegalLinksInlineBesideCheckbox(t *testing.T) {
	theme := woxcomponent.ControlTheme{
		Text:  woxui.Color{R: 245, G: 245, B: 247, A: 255},
		Info:  woxui.Color{R: 64, G: 196, B: 255, A: 255},
		Focus: woxui.Color{R: 245, G: 245, B: 247, A: 255},
	}
	var termsTapped, privacyTapped, checkboxTapped int
	overlay := CloudFormOverlay(CloudFormOverlayProps{
		Width:         900,
		Height:        700,
		PanelWidth:    408,
		Title:         "注册",
		Fields:        []CloudFormFieldProps{{ID: "cloud-form-field-3", Kind: "checkbox", Label: "我已阅读并同意", OnTap: func() { checkboxTapped++ }}},
		LinkPrefix:    "我已阅读并同意",
		LinkSeparator: "和",
		Links: []CloudFormLinkProps{
			{ID: "cloud-terms", Label: "《服务协议》", OnTap: func() { termsTapped++ }},
			{ID: "cloud-privacy", Label: "《隐私政策》", OnTap: func() { privacyTapped++ }},
		},
		CancelLabel: "取消",
		SubmitLabel: "确认",
		Theme:       theme,
	})

	host := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget { return overlay })
	host.AttachServices(translatedLabelHostServices{})
	host.Frame(&woxui.DisplayList{}, woxui.FrameInfo{Size: woxui.Size{Width: 900, Height: 700}, PixelSize: woxui.PixelSize{Width: 900, Height: 700}, Scale: 1})
	defer host.Dispose()

	checkboxBounds, okCheckbox := host.BoundsForKey("cloud-form-field-3")
	termsBounds, okTerms := host.BoundsForKey("cloud-terms")
	privacyBounds, okPrivacy := host.BoundsForKey("cloud-privacy")
	if !okCheckbox || !okTerms || !okPrivacy {
		t.Fatalf("missing bounds: checkbox=%v terms=%v privacy=%v", okCheckbox, okTerms, okPrivacy)
	}
	if termsBounds.X <= checkboxBounds.X || privacyBounds.X <= termsBounds.X {
		t.Fatalf("legal links should sit to the right of checkbox: checkbox=%+v terms=%+v privacy=%+v", checkboxBounds, termsBounds, privacyBounds)
	}
	if termsBounds.Y < checkboxBounds.Y-4 || termsBounds.Y > checkboxBounds.Y+checkboxBounds.Height+4 {
		t.Fatalf("legal links should share the checkbox row vertically: checkbox=%+v terms=%+v", checkboxBounds, termsBounds)
	}
	tapBounds := func(bounds woxui.Rect) {
		pos := woxui.Point{X: bounds.X + bounds.Width/2, Y: bounds.Y + bounds.Height/2}
		host.Pointer(woxui.PointerEvent{Kind: woxui.PointerDown, Button: woxui.PointerButtonPrimary, Position: pos})
		host.Pointer(woxui.PointerEvent{Kind: woxui.PointerUp, Button: woxui.PointerButtonPrimary, Position: pos})
	}
	tapBounds(termsBounds)
	if termsTapped != 1 {
		t.Fatalf("tap terms link: tapped=%d, want 1", termsTapped)
	}
	tapBounds(privacyBounds)
	if privacyTapped != 1 {
		t.Fatalf("tap privacy link: tapped=%d, want 1", privacyTapped)
	}
	_ = checkboxTapped
}

func TestCloudSettingsPageShowsMessageBannerNearTopNotBottom(t *testing.T) {
	theme := woxcomponent.ControlTheme{}
	root := CloudSettingsPage(CloudSettingsPageProps{
		Width:        900,
		Height:       700,
		Title:        "Cloud Sync",
		Account:      CloudAccountProps{LoggedIn: true, SectionLabel: "Account"},
		Message:      "Something went wrong",
		MessageColor: woxui.Color{R: 232, G: 95, B: 95, A: 255},
		Theme:        theme,
	}).(woxwidget.Container)
	content := root.Child.(woxwidget.Stateful).Widget.(woxcomponent.ScrollViewProps).Content.(woxwidget.Container)
	children := content.Child.(woxwidget.Flex).Children
	// Expected order: PageHeader (0), Sync SectionHeader (1), SyncCard (2), MessageBanner (3), Account SectionHeader (4)...
	if len(children) < 5 {
		t.Fatalf("signed-in page children = %d", len(children))
	}
	bannerWrap, ok := children[3].(woxwidget.Container)
	if !ok {
		t.Fatalf("children[3] = %T, want message banner Container right below SyncCard", children[3])
	}
	if _, ok := bannerWrap.Child.(woxwidget.Container); !ok {
		t.Fatalf("message banner child = %T, want WoxHintBox Container", bannerWrap.Child)
	}
}

func TestCloudConfigNotesSummaryRowAndDialog(t *testing.T) {
	theme := woxcomponent.ControlTheme{}
	var opened, closed int
	notes := CloudConfigNotesProps{
		SectionLabel: "Config Sync Notes",
		Tips:         "Special items",
		ViewLabel:    "View",
		CloseLabel:   "Close",
		ItemLabel:    "Item",
		ModeLabel:    "Mode",
		Items:        []CloudConfigNoteProps{{Item: "Clipboard", Mode: "Partial"}},
		OnOpen:       func() { opened++ },
		OnClose:      func() { closed++ },
	}
	page := CloudSettingsPage(CloudSettingsPageProps{
		Width:       900,
		Height:      1600,
		Title:       "Cloud Sync",
		Account:     CloudAccountProps{LoggedIn: true, SectionLabel: "Account"},
		ConfigNotes: notes,
		Theme:       theme,
	})
	host := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget { return page })
	host.AttachServices(translatedLabelHostServices{})
	host.Frame(&woxui.DisplayList{}, woxui.FrameInfo{Size: woxui.Size{Width: 900, Height: 1600}, PixelSize: woxui.PixelSize{Width: 900, Height: 1600}, Scale: 1})
	openBounds, ok := host.BoundsForKey("cloud-config-notes-open")
	if !ok {
		host.Dispose()
		t.Fatal("missing cloud-config-notes-open button on CloudSettingsPage")
	}
	pos := woxui.Point{X: openBounds.X + openBounds.Width/2, Y: openBounds.Y + openBounds.Height/2}
	host.Pointer(woxui.PointerEvent{Kind: woxui.PointerDown, Button: woxui.PointerButtonPrimary, Position: pos})
	host.Pointer(woxui.PointerEvent{Kind: woxui.PointerUp, Button: woxui.PointerButtonPrimary, Position: pos})
	host.Dispose()
	if opened != 1 {
		t.Fatalf("opened = %d, want 1", opened)
	}

	dialog := CloudConfigNotesDialog(CloudConfigNotesDialogProps{Width: 900, Height: 700, Notes: notes, Theme: theme})
	dHost := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget { return dialog })
	dHost.AttachServices(translatedLabelHostServices{})
	dHost.Frame(&woxui.DisplayList{}, woxui.FrameInfo{Size: woxui.Size{Width: 900, Height: 700}, PixelSize: woxui.PixelSize{Width: 900, Height: 700}, Scale: 1})
	closeBounds, ok := dHost.BoundsForKey("cloud-config-notes-close")
	if !ok {
		dHost.Dispose()
		t.Fatal("missing cloud-config-notes-close button on CloudConfigNotesDialog")
	}
	cPos := woxui.Point{X: closeBounds.X + closeBounds.Width/2, Y: closeBounds.Y + closeBounds.Height/2}
	dHost.Pointer(woxui.PointerEvent{Kind: woxui.PointerDown, Button: woxui.PointerButtonPrimary, Position: cPos})
	dHost.Pointer(woxui.PointerEvent{Kind: woxui.PointerUp, Button: woxui.PointerButtonPrimary, Position: cPos})
	dHost.Dispose()
	if closed != 1 {
		t.Fatalf("closed = %d, want 1", closed)
	}
}

func TestCloudConfigNotesFlatRowAndNarrowBounds(t *testing.T) {
	theme := woxcomponent.ControlTheme{
		Text:            woxui.Color{R: 245, G: 245, B: 247, A: 255},
		TextSecondary:   woxui.Color{R: 168, G: 168, B: 179, A: 255},
		InputBackground: woxui.Color{R: 255, G: 255, B: 255, A: 10},
		Border:          woxui.Color{R: 255, G: 255, B: 255, A: 40},
	}
	var opened int
	notes := CloudConfigNotesProps{
		SectionLabel: "Config Sync Notes",
		CountLabel:   "19 special items",
		Tips:         "Wox syncs all app and plugin configuration by default. This table lists special configuration items",
		ViewLabel:    "View",
		ViewIcon:     &woxui.Image{}, ActionWidth: 120, Summary: "See which settings have special sync rules.",
		OnOpen: func() { opened++ },
	}

	outer := cloudConfigNotesSummaryRow(notes, 700, theme).(woxwidget.Container)
	if outer.BorderWidth != 0 || outer.Color.A != 0 || outer.Padding != woxcomponent.SettingsFieldPadding(theme) {
		t.Fatalf("notes should be a plain row with only the standard field insets: %+v", outer)
	}
	for _, width := range []float32{700, 380} {
		host := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget {
			return cloudConfigNotesSummaryRow(notes, width, theme)
		})
		host.AttachServices(translatedLabelHostServices{})
		host.Frame(&woxui.DisplayList{}, woxui.FrameInfo{Size: woxui.Size{Width: width, Height: 240}, PixelSize: woxui.PixelSize{Width: int(width), Height: 240}, Scale: 1})
		openBounds, ok := host.BoundsForKey("cloud-config-notes-open")
		if !ok {
			host.Dispose()
			t.Fatalf("missing cloud-config-notes-open button at width %.0f", width)
		}
		if openBounds.Width != 120 || openBounds.X+openBounds.Width != width-woxcomponent.SettingsFieldInset {
			host.Dispose()
			t.Fatalf("button bounds %+v overflow width %.0f", openBounds, width)
		}
		if openBounds.Height != woxcomponent.SettingsControlHeight {
			host.Dispose()
			t.Fatalf("button height = %v, want %v", openBounds.Height, woxcomponent.SettingsControlHeight)
		}
		pos := woxui.Point{X: openBounds.X + openBounds.Width/2, Y: openBounds.Y + openBounds.Height/2}
		host.Pointer(woxui.PointerEvent{Kind: woxui.PointerDown, Button: woxui.PointerButtonPrimary, Position: pos})
		host.Pointer(woxui.PointerEvent{Kind: woxui.PointerUp, Button: woxui.PointerButtonPrimary, Position: pos})
		host.Dispose()
	}
	if opened != 2 {
		t.Fatalf("opened = %d, want 2", opened)
	}
}

func TestCloudConfigNotesDialogBottomPaddingMatchesDialogInset(t *testing.T) {
	theme := woxcomponent.ControlTheme{}
	items := make([]CloudConfigNoteProps, 19)
	for i := range items {
		items[i] = CloudConfigNoteProps{Item: "Item", Mode: "Platform sync"}
	}
	notes := CloudConfigNotesProps{
		SectionLabel: "Config Sync Notes",
		Tips:         "Wox syncs all app and plugin configuration by default. This table lists special configuration items",
		CloseLabel:   "Close",
		ItemLabel:    "Configuration Item",
		ModeLabel:    "Sync Mode",
		Items:        items,
	}

	for _, width := range []float32{900, 500} {
		dialog := CloudConfigNotesDialog(CloudConfigNotesDialogProps{Width: width, Height: 700, Notes: notes, Theme: theme})
		host := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget { return dialog })
		host.AttachServices(translatedLabelHostServices{})
		host.Frame(&woxui.DisplayList{}, woxui.FrameInfo{Size: woxui.Size{Width: width, Height: 700}, PixelSize: woxui.PixelSize{Width: int(width), Height: 700}, Scale: 1})

		dialogBounds, ok := host.BoundsForKey("cloud-config-notes-dialog")
		if !ok {
			host.Dispose()
			t.Fatalf("missing cloud-config-notes-dialog at width %.0f", width)
		}
		closeBounds, ok := host.BoundsForKey("cloud-config-notes-close")
		if !ok {
			host.Dispose()
			t.Fatalf("missing cloud-config-notes-close at width %.0f", width)
		}
		if closeBounds.Height != woxcomponent.SettingsControlHeight {
			host.Dispose()
			t.Fatalf("close height at width %.0f = %v, want %v", width, closeBounds.Height, woxcomponent.SettingsControlHeight)
		}
		bottomGap := (dialogBounds.Y + dialogBounds.Height) - (closeBounds.Y + closeBounds.Height)
		if bottomGap != 24 {
			host.Dispose()
			t.Fatalf("bottomGap at width %.0f = %v, want 24 (dialog=%+v close=%+v)", width, bottomGap, dialogBounds, closeBounds)
		}
		host.Dispose()
	}
}

func TestCloudDeviceHeaderOmitsEmptyTips(t *testing.T) {
	theme := woxcomponent.ControlTheme{}
	header := cloudDeviceHeader(CloudDevicesProps{SectionLabel: "Devices", Tips: ""}, 830, theme).(woxwidget.Container)
	section := header.Child.(woxwidget.Flex).Children[1].(woxwidget.Container)
	titleCol := section.Child.(woxwidget.Flex)
	if len(titleCol.Children) != 1 {
		t.Fatalf("device header children = %d, want 1 when Tips is empty", len(titleCol.Children))
	}
}

func TestCloudFormOverlayTrailingFieldLinkDoesNotClipInput(t *testing.T) {
	theme := woxcomponent.ControlTheme{
		Text:          woxui.Color{R: 245, G: 245, B: 247, A: 255},
		TextSecondary: woxui.Color{R: 150, G: 150, B: 160, A: 255},
	}
	overlay := CloudFormOverlay(CloudFormOverlayProps{
		Width:      900,
		Height:     700,
		PanelWidth: 408,
		Title:      "登录",
		Fields: []CloudFormFieldProps{
			{ID: "cloud-form-field-0", Kind: "textbox", Label: "邮箱"},
			{ID: "cloud-form-field-1", Kind: "textbox", Label: "密码", Protected: true},
		},
		FieldLink:   &CloudFormLinkProps{ID: "cloud-form-forgot", Label: "找回密码"},
		CancelLabel: "取消",
		SubmitLabel: "确认",
		Theme:       theme,
	})

	host := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget { return overlay })
	host.AttachServices(translatedLabelHostServices{})
	host.Frame(&woxui.DisplayList{}, woxui.FrameInfo{Size: woxui.Size{Width: 900, Height: 700}, PixelSize: woxui.PixelSize{Width: 900, Height: 700}, Scale: 1})
	defer host.Dispose()

	dialogBounds, okDialog := host.BoundsForKey("cloud-form-dialog")
	passwordBounds, okPassword := host.BoundsForKey("cloud-form-field-1")
	cancelBounds, okCancel := host.BoundsForKey("cloud-form-cancel")
	if !okDialog || !okPassword || !okCancel {
		t.Fatalf("missing bounds: dialog=%v password=%v cancel=%v", okDialog, okPassword, okCancel)
	}
	if passwordBounds.Height < 34 {
		t.Fatalf("password input height = %v, want 34 (clipped by label row)", passwordBounds.Height)
	}
	if passwordBounds.Y+passwordBounds.Height > cancelBounds.Y {
		t.Fatalf("password input bottom (%v) overlaps actions top (%v)", passwordBounds.Y+passwordBounds.Height, cancelBounds.Y)
	}
	if passwordBounds.Y+passwordBounds.Height > dialogBounds.Y+dialogBounds.Height {
		t.Fatalf("password input bottom (%v) exceeds dialog bottom (%v)", passwordBounds.Y+passwordBounds.Height, dialogBounds.Y+dialogBounds.Height)
	}
}

func TestCloudStorageSectionRendersAllStatesWithoutPanic(t *testing.T) {
	theme := woxcomponent.ControlTheme{}
	states := []CloudStorageProps{
		{Visible: true, Eligible: false, SectionLabel: "Cloud Storage", IneligiblePrompt: "Upgrade to Pass"},
		{Visible: true, Eligible: true, SectionLabel: "Cloud Storage", Loading: true, LoadingLabel: "Loading..."},
		{Visible: true, Eligible: true, SectionLabel: "Cloud Storage", Error: "network failed", RetryLabel: "Retry"},
		{
			Visible: true, Eligible: true, SectionLabel: "Cloud Storage", ManageLabel: "Manage", ManageEnabled: true, CloseLabel: "Close", Loaded: true,
			SummaryText: "Used 850 MB / 1 GB", ObjectsText: "142 / 3000 files",
			StatusMessage: "Almost full", GraceBanner: "Expired, 12 days left",
			DedupNote: "Dedup active", SoftDeletedNote: "12 MB pending cleanup",
			Segments: []CloudStorageSegmentProps{
				{Label: "Notes (500 MB)", Fraction: 0.5, Color: theme.Accent},
				{Label: "Clipboard (350 MB)", Fraction: 0.35, Color: theme.Warning},
			},
			PluginsTitle: "Usage by Plugin",
			Plugins: []CloudStoragePluginItemProps{
				{PluginID: "notes", Name: "Notes", Detail: "500 MB · 100 files", CleanupLabel: "Clean Cloud", Enabled: true},
				{PluginID: "deadbeef1234", Name: "Uninstalled plugin (deadbeef)", Detail: "350 MB · 42 files", CleanupLabel: "Clean Cloud", Enabled: true},
			},
			PendingCleanupID: "notes", ConfirmTitle: "Clean Cloud Files", ConfirmMessage: "Delete Notes cloud files?",
			ConfirmButtonLabel: "Confirm Clean", CancelButtonLabel: "Cancel",
		},
	}
	for _, st := range states {
		page := CloudSettingsPage(CloudSettingsPageProps{
			Width:   900,
			Height:  700,
			Title:   "Cloud Sync",
			Account: CloudAccountProps{LoggedIn: true, SectionLabel: "Account"},
			Sync:    CloudSyncProps{SectionLabel: "Sync", Label: "Enabled", ButtonLabel: "Sync Now"},
			Storage: st,
			Devices: CloudDevicesProps{SectionLabel: "Devices", EmptyLabel: "None"},
			Theme:   theme,
		})
		if page == nil {
			t.Fatal("expected non-nil CloudSettingsPage widget")
		}
		if st.Eligible {
			dialog := CloudStorageDetailsDialog(CloudStorageDetailsDialogProps{
				Width:   900,
				Height:  700,
				Storage: st,
				Theme:   theme,
			})
			if dialog == nil {
				t.Fatal("expected non-nil CloudStorageDetailsDialog widget")
			}
		}
	}
}

func TestCloudStorageDetailsDialogShowsPluginsAndCleanupConfirmation(t *testing.T) {
	theme := woxcomponent.ControlTheme{}
	props := CloudStorageProps{
		Visible: true, Eligible: true, SectionLabel: "Cloud Storage", ManageLabel: "Manage", ManageEnabled: true, CloseLabel: "Close", Loaded: true,
		SummaryText: "Used 500 MB / 1 GB", ObjectsText: "100 / 3000 files",
		PluginsTitle: "Usage by Plugin",
		Plugins: []CloudStoragePluginItemProps{
			{PluginID: "notes", Name: "Notes", Detail: "500 MB · 100 files", CleanupLabel: "Clean Cloud", Enabled: true},
		},
		PendingCleanupID: "notes", ConfirmTitle: "Clean Cloud Files", ConfirmMessage: "Delete Notes cloud files?",
		ConfirmButtonLabel: "Confirm Clean", CancelButtonLabel: "Cancel",
	}
	card := cloudStorageCard(props, 830, theme)
	if _, ok := findFormSemanticsByAutomationID(card, "cloud-storage-clean-notes"); ok {
		t.Fatal("main storage card should not render per-plugin cleanup buttons")
	}
	if _, ok := findFormSemanticsByAutomationID(card, "cloud-storage-clear-cache"); ok {
		t.Fatal("main storage card should not render local cache clear button")
	}
	compactProps := props
	compactProps.PendingCleanupID = ""
	compactDialog := CloudStorageDetailsDialog(CloudStorageDetailsDialogProps{
		Width:   900,
		Height:  700,
		Storage: compactProps,
		Theme:   theme,
	})
	compactHost := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget { return compactDialog })
	compactHost.AttachServices(translatedLabelHostServices{})
	compactHost.Frame(&woxui.DisplayList{}, woxui.FrameInfo{Size: woxui.Size{Width: 900, Height: 700}, PixelSize: woxui.PixelSize{Width: 900, Height: 700}, Scale: 1})
	defer compactHost.Dispose()
	dialogProps, ok := compactDialog.(woxwidget.Stateful).Widget.(woxcomponent.DialogProps)
	if !ok || dialogProps.Height <= 0 || dialogProps.Height >= 300 {
		t.Fatalf("expected compact dialog height < 300 for 1 plugin, got ok=%v height=%v", ok, dialogProps.Height)
	}

	dialog := CloudStorageDetailsDialog(CloudStorageDetailsDialogProps{
		Width:   900,
		Height:  700,
		Storage: props,
		Theme:   theme,
	})
	dHost := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget { return dialog })
	dHost.AttachServices(translatedLabelHostServices{})
	dHost.Frame(&woxui.DisplayList{}, woxui.FrameInfo{Size: woxui.Size{Width: 900, Height: 700}, PixelSize: woxui.PixelSize{Width: 900, Height: 700}, Scale: 1})
	defer dHost.Dispose()
	for _, id := range []string{"cloud-storage-clean-notes", "cloud-storage-details-close", "cloud-storage-confirm-dialog/confirm", "cloud-storage-confirm-dialog/cancel"} {
		if _, ok := dHost.BoundsForKey(woxwidget.Key(id)); !ok {
			t.Fatalf("expected %q in CloudStorageDetailsDialog", id)
		}
	}
}

func TestCloudPluginBackupsDialogRendersStatesAndConfirmation(t *testing.T) {
	theme := woxcomponent.ControlTheme{}
	states := []CloudPluginBackupsProps{
		{Visible: true, SectionLabel: "Plugin Config Backups", Loading: true, LoadingLabel: "Loading...", CloseLabel: "Close"},
		{Visible: true, SectionLabel: "Plugin Config Backups", Error: "Failed", RetryLabel: "Retry", CloseLabel: "Close"},
		{Visible: true, SectionLabel: "Plugin Config Backups", Loaded: true, EmptyLabel: "Empty", CloseLabel: "Close"},
	}
	for _, st := range states {
		dialog := CloudPluginBackupsDialog(CloudPluginBackupsDialogProps{Width: 900, Height: 700, Backups: st, Theme: theme})
		if dialog == nil {
			t.Fatal("expected non-nil CloudPluginBackupsDialog")
		}
	}

	props := CloudPluginBackupsProps{
		Visible: true, SectionLabel: "Plugin Config Backups", Tips: "Daily backup", ViewLabel: "View Backups", ViewEnabled: true,
		CloseLabel: "Close", Loaded: true,
		Items: []CloudPluginBackupItemProps{
			{PluginID: "sample-archive", Name: "Sample Directory", Detail: "9 settings · 3 hr ago", DetailTooltip: "2026-12-17 03:00", Installed: true, RestoreLabel: "Restore", RestoreEnabled: true, DeleteLabel: "Delete", DeleteEnabled: true},
		},
		ConfirmTitle: "Restore?", ConfirmMessage: "Restore Sample Directory?", ConfirmButtonLabel: "Restore", CancelButtonLabel: "Cancel",
	}
	dialog := CloudPluginBackupsDialog(CloudPluginBackupsDialogProps{Width: 900, Height: 700, Backups: props, Theme: theme})
	dHost := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget { return dialog })
	dHost.AttachServices(translatedLabelHostServices{})
	dHost.Frame(&woxui.DisplayList{}, woxui.FrameInfo{Size: woxui.Size{Width: 900, Height: 700}, PixelSize: woxui.PixelSize{Width: 900, Height: 700}, Scale: 1})
	defer dHost.Dispose()
	for _, id := range []string{"cloud-backup-restore-sample-archive", "cloud-backup-delete-sample-archive", "cloud-backups-close", "cloud-backups-confirm-dialog/confirm", "cloud-backups-confirm-dialog/cancel"} {
		if _, ok := dHost.BoundsForKey(woxwidget.Key(id)); !ok {
			t.Fatalf("expected %q in CloudPluginBackupsDialog", id)
		}
	}
}

func TestCloudPluginBackupsDialogGroupsUninstalledSection(t *testing.T) {
	theme := woxcomponent.ControlTheme{}
	const tips = "Backups only store plugin IDs."
	props := CloudPluginBackupsProps{
		Visible: true, SectionLabel: "Plugin Config Backups", CloseLabel: "Close", Loaded: true,
		UninstalledSectionLabel: "Not installed",
		UninstalledSectionTips:  tips,
		Items: []CloudPluginBackupItemProps{
			{PluginID: "07c69ebf-fac8-439b-b77a-55e3ccf4249e", Name: "07c69ebf-fac8-439b-b77a-55e3ccf4249e", Detail: "2 settings · 1 hr ago", Installed: false, RestoreLabel: "Restore", RestoreEnabled: false, DeleteLabel: "Delete", DeleteEnabled: true},
			{PluginID: "gallery", Name: "Gallery", Detail: "4 settings · 1 hr ago", Installed: true, RestoreLabel: "Restore", RestoreEnabled: true, DeleteLabel: "Delete", DeleteEnabled: true},
		},
	}
	dialog := CloudPluginBackupsDialog(CloudPluginBackupsDialogProps{Width: 900, Height: 700, Backups: props, Theme: theme})
	dHost := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget { return dialog })
	dHost.AttachServices(translatedLabelHostServices{})
	dHost.Frame(&woxui.DisplayList{}, woxui.FrameInfo{Size: woxui.Size{Width: 900, Height: 700}, PixelSize: woxui.PixelSize{Width: 900, Height: 700}, Scale: 1})
	defer dHost.Dispose()

	installedBounds, ok := dHost.BoundsForKey(woxwidget.Key("cloud-backup-restore-gallery"))
	if !ok {
		t.Fatal("expected installed restore button")
	}
	uninstalledBounds, ok := dHost.BoundsForKey(woxwidget.Key("cloud-backup-restore-07c69ebf-fac8-439b-b77a-55e3ccf4249e"))
	if !ok {
		t.Fatal("expected uninstalled restore button")
	}
	if installedBounds.Y >= uninstalledBounds.Y {
		t.Fatalf("expected installed item above uninstalled item: installed Y=%v uninstalled Y=%v", installedBounds.Y, uninstalledBounds.Y)
	}
	wantLabel, _ := woxcomponent.SettingsChromeLabel("Not installed")
	var foundHeader bool
	for _, node := range dHost.Snapshot().Tree.Nodes {
		if node.Role == woxui.AccessibilityRoleHeading && node.Label == wantLabel && node.Description == tips {
			foundHeader = true
			break
		}
	}
	if !foundHeader {
		t.Fatalf("expected uninstalled heading %q with description %q in accessibility tree", wantLabel, tips)
	}
}

func TestCloudDialogsOmitInnerListBorderAndUseMeasuredScroll(t *testing.T) {
	theme := woxcomponent.ControlTheme{}
	assertNoBorderedContainer := func(t *testing.T, name string, w woxwidget.Widget) {
		t.Helper()
		if container, ok := w.(woxwidget.Container); ok && container.BorderWidth > 0 {
			t.Fatalf("%s unexpectedly wrapped list in a bordered container (BorderWidth=%v)", name, container.BorderWidth)
		}
	}
	extractBody := func(t *testing.T, name string, dialog woxwidget.Widget) woxwidget.Widget {
		t.Helper()
		stateful, ok := dialog.(woxwidget.Stateful)
		if !ok {
			t.Fatalf("%s expected Stateful dialog, got %T", name, dialog)
		}
		dp, ok := stateful.Widget.(woxcomponent.DialogProps)
		if !ok {
			t.Fatalf("%s expected DialogProps, got %T", name, stateful.Widget)
		}
		flex, ok := dp.Child.(woxwidget.Flex)
		if !ok || len(flex.Children) != 3 {
			t.Fatalf("%s expected 3-part vertical Flex child, got %T (len=%d)", name, dp.Child, len(flex.Children))
		}
		return flex.Children[1]
	}

	// Non-scrolling states for both dialogs must not wrap the list in a bordered container.
	for _, st := range []CloudPluginBackupsProps{
		{Visible: true, SectionLabel: "Plugin Config Backups", Loading: true, LoadingLabel: "Loading...", CloseLabel: "Close"},
		{Visible: true, SectionLabel: "Plugin Config Backups", Error: "Failed", RetryLabel: "Retry", CloseLabel: "Close"},
		{Visible: true, SectionLabel: "Plugin Config Backups", Loaded: true, EmptyLabel: "Empty", CloseLabel: "Close"},
		{
			Visible: true, SectionLabel: "Plugin Config Backups", Loaded: true, CloseLabel: "Close",
			Items: []CloudPluginBackupItemProps{{PluginID: "apps", Name: "Apps", Detail: "3 settings", RestoreLabel: "Restore", DeleteLabel: "Delete"}},
		},
	} {
		body := extractBody(t, "CloudPluginBackupsDialog", CloudPluginBackupsDialog(CloudPluginBackupsDialogProps{Width: 900, Height: 700, Backups: st, Theme: theme}))
		assertNoBorderedContainer(t, "CloudPluginBackupsDialog", body)
	}
	for _, st := range []CloudStorageProps{
		{Visible: true, Eligible: true, SectionLabel: "Cloud Storage", LoadingLabel: "Loading...", CloseLabel: "Close"},
		{Visible: true, Eligible: true, SectionLabel: "Cloud Storage", Error: "Failed", RetryLabel: "Retry", CloseLabel: "Close"},
		{Visible: true, Eligible: true, SectionLabel: "Cloud Storage", Loaded: true, EmptyLabel: "Empty", CloseLabel: "Close"},
		{
			Visible: true, Eligible: true, SectionLabel: "Cloud Storage", Loaded: true, CloseLabel: "Close",
			Plugins: []CloudStoragePluginItemProps{{PluginID: "notes", Name: "Notes", Detail: "10 MB", CleanupLabel: "Clean"}},
		},
	} {
		body := extractBody(t, "CloudStorageDetailsDialog", CloudStorageDetailsDialog(CloudStorageDetailsDialogProps{Width: 900, Height: 700, Storage: st, Theme: theme}))
		assertNoBorderedContainer(t, "CloudStorageDetailsDialog", body)
	}

	// Overflowing lists must use WoxScrollView with ReserveScrollbarSpace=true and ContentHeight=0.
	backupItems := make([]CloudPluginBackupItemProps, 0, 10)
	storageItems := make([]CloudStoragePluginItemProps, 0, 10)
	for i := range 10 {
		id := fmt.Sprintf("plugin-%d", i)
		backupItems = append(backupItems, CloudPluginBackupItemProps{PluginID: id, Name: id, Detail: "3 settings", RestoreLabel: "Restore", DeleteLabel: "Delete"})
		storageItems = append(storageItems, CloudStoragePluginItemProps{PluginID: id, Name: id, Detail: "10 MB", CleanupLabel: "Clean"})
	}
	for _, tc := range []struct {
		name string
		body woxwidget.Widget
	}{
		{
			name: "CloudPluginBackupsDialog-scroll",
			body: extractBody(t, "CloudPluginBackupsDialog-scroll", CloudPluginBackupsDialog(CloudPluginBackupsDialogProps{
				Width: 900, Height: 700, Theme: theme,
				Backups: CloudPluginBackupsProps{Visible: true, SectionLabel: "Plugin Config Backups", Loaded: true, CloseLabel: "Close", Items: backupItems},
			})),
		},
		{
			name: "CloudStorageDetailsDialog-scroll",
			body: extractBody(t, "CloudStorageDetailsDialog-scroll", CloudStorageDetailsDialog(CloudStorageDetailsDialogProps{
				Width: 900, Height: 700, Theme: theme,
				Storage: CloudStorageProps{Visible: true, Eligible: true, SectionLabel: "Cloud Storage", Loaded: true, CloseLabel: "Close", Plugins: storageItems},
			})),
		},
	} {
		scrollStateful, ok := tc.body.(woxwidget.Stateful)
		if !ok {
			t.Fatalf("%s expected WoxScrollView Stateful widget, got %T", tc.name, tc.body)
		}
		scrollProps, ok := scrollStateful.Widget.(woxcomponent.ScrollViewProps)
		if !ok {
			t.Fatalf("%s expected ScrollViewProps, got %T", tc.name, scrollStateful.Widget)
		}
		if !scrollProps.ReserveScrollbarSpace {
			t.Fatalf("%s expected ReserveScrollbarSpace=true", tc.name)
		}
		if scrollProps.ContentHeight != 0 {
			t.Fatalf("%s expected ContentHeight=0 so scroll range uses measured height, got %v", tc.name, scrollProps.ContentHeight)
		}
		assertNoBorderedContainer(t, tc.name+".Content", scrollProps.Content)
	}
}

// Exercise the same logical bounds with different text densities and physical pixel scales.
func TestCloudStorageUsageStaysInTextColumn(t *testing.T) {
	for _, density := range []float32{0.9, 1, 1.1, 1.2} {
		theme := woxcomponent.ControlTheme{DensityScale: density}
		for _, scale := range []float32{1, 1.5, 2} {
			for _, width := range []float32{380, 876} {
				card := cloudStorageCard(CloudStorageProps{Eligible: true, Loaded: true, SummaryText: "Used 4.5 MB / 1 GB", ManageLabel: "Manage", ActionWidth: theme.Scaled(120), ObjectsText: "2 / 3000 files", Segments: []CloudStorageSegmentProps{{Label: "Notes (4.4 MB)", Fraction: 0.004}, {Label: "Clipboard History (170 KB)", Fraction: 0.00017}}}, width, theme)
				host := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget { return card })
				host.AttachServices(translatedLabelHostServices{})
				host.Frame(&woxui.DisplayList{}, woxui.FrameInfo{Size: woxui.Size{Width: width, Height: 500}, Scale: scale, PixelSize: woxui.PixelSize{Width: int(width * scale), Height: int(500 * scale)}})
				bar, b := host.BoundsForKey("cloud-storage-bar")
				count, c := host.BoundsForKey("cloud-storage-count")
				manage, m := host.BoundsForKey("cloud-storage-manage")
				host.Dispose()
				right := manage.X - woxcomponent.SettingsLabelControlGap
				if !b || !c || !m || bar.X != woxcomponent.SettingsFieldInset || bar.X+bar.Width != right || count.X+count.Width != right || count.Y < bar.Y+bar.Height || manage.Height != theme.Scaled(woxcomponent.SettingsControlHeight) {
					t.Fatalf("width %v density %v scale %v: bar %+v count %+v manage %+v", width, density, scale, bar, count, manage)
				}
			}
		}
	}
}

func TestCloudShortcutMappingDisclosure(t *testing.T) {
	group := CloudSyncOptionGroupProps{ID: "shortcuts", Title: "Sync shortcuts", Description: "Across platforms", MappingLabel: "Key mapping", MappingHelp: "Ctrl ↔ Cmd and Alt ↔ Option"}
	host := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget {
		return cloudSyncOptionGroup(group, 460, woxcomponent.ControlTheme{})
	})
	defer host.Dispose()
	host.AttachServices(translatedLabelHostServices{})
	frame := woxui.FrameInfo{Size: woxui.Size{Width: 460, Height: 400}, Scale: 1, PixelSize: woxui.PixelSize{Width: 460, Height: 400}}
	for _, expanded := range []bool{false, true, false} {
		host.Frame(&woxui.DisplayList{}, frame)
		if _, ok := host.BoundsForKey("shortcuts-mapping-help"); ok != expanded {
			t.Fatalf("expected mapping help visible=%v", expanded)
		}
		button, ok := host.BoundsForKey("shortcuts-mapping")
		if !ok {
			t.Fatal("missing key mapping action")
		}
		pos := woxui.Point{X: button.X + button.Width/2, Y: button.Y + button.Height/2}
		host.Pointer(woxui.PointerEvent{Kind: woxui.PointerDown, Button: woxui.PointerButtonPrimary, Position: pos})
		host.Pointer(woxui.PointerEvent{Kind: woxui.PointerUp, Button: woxui.PointerButtonPrimary, Position: pos})
	}
}

// Verify page order and the action column using the rendered layout rather than child indices.
func TestCloudSettingsDashboardLayout(t *testing.T) {
	const width = 120
	props := CloudSettingsPageProps{
		Width: 956, Height: 1600, Title: "Cloud Sync", Description: "Sync Wox settings and plugin data across your devices",
		Account:     CloudAccountProps{LoggedIn: true, Email: "alex@example.com", EmailLabel: "Email", PlanStatus: "Pass active", PlanLabel: "Plan", PlanTips: "Valid until 2027-12-18", BillingLabel: "Billing Help", SupportLabel: "billing@woxlauncher.com"},
		Sync:        CloudSyncProps{Label: "Synced", Detail: "Automatic sync is on", ButtonLabel: "Sync", ActionWidth: width},
		Storage:     CloudStorageProps{Visible: true, Eligible: true, Loaded: true, SummaryText: "Used 4.5 MB / 1 GB", ManageLabel: "Manage", ActionWidth: width},
		Backups:     CloudPluginBackupsProps{Visible: true, SectionLabel: "Plugin Config Backups", ViewLabel: "View Backups", ActionWidth: width},
		Options:     CloudSyncOptionsProps{Plugins: CloudPluginExclusionsProps{SectionLabel: "Plugin Sync Exclusions", Tips: "Exclude selected plugins", AddLabel: "Add", ActionWidth: width}},
		ConfigNotes: CloudConfigNotesProps{SectionLabel: "Config Sync Notes", ViewLabel: "View", ActionWidth: width},
		Devices:     CloudDevicesProps{Items: []CloudDeviceProps{{ID: "revoke", Name: "arch", ShowRevoke: true, RevokeLabel: "Revoke"}}},
	}
	host := woxwidget.NewHost(func(woxui.FrameInfo) woxwidget.Widget { return CloudSettingsPage(props) })
	defer host.Dispose()
	host.AttachServices(translatedLabelHostServices{})
	frame := woxui.FrameInfo{Size: woxui.Size{Width: props.Width, Height: props.Height}, Scale: 1, PixelSize: woxui.PixelSize{Width: 956, Height: 1600}}
	host.Frame(&woxui.DisplayList{}, frame)
	var previous float32
	for _, key := range []woxwidget.Key{"cloud-sync", "cloud-account-action", "cloud-plan-action", "cloud-support", "cloud-storage-manage", "cloud-backups-open", "cloud-plugin-exclusions-add", "cloud-config-notes-open", "revoke"} {
		bounds, ok := host.BoundsForKey(key)
		if !ok || bounds.Y <= previous {
			t.Fatalf("%s bounds %+v, want below %v", key, bounds, previous)
		}
		previous = bounds.Y + bounds.Height
		switch key {
		case "cloud-sync", "cloud-storage-manage", "cloud-backups-open", "cloud-plugin-exclusions-add", "cloud-config-notes-open":
			if bounds.Width != width || bounds.X+bounds.Width != props.Width-woxcomponent.SettingsPageHorizontalInset-woxcomponent.SettingsFieldInset {
				t.Errorf("%s misaligned: %+v", key, bounds)
			}
		}
	}
	anchor, _ := host.BoundsForKey("cloud-plan-action")
	props.ActionMenu = &CloudActionMenuProps{Anchor: anchor, Items: []CloudActionMenuItemProps{{ID: "refresh", Label: "Refresh"}}}
	menu := CloudSettingsPage(props).(woxwidget.Stack).Children[2]
	if menu.Top != anchor.Y+anchor.Height+4 || menu.Left+menu.Child.(woxwidget.Container).Width != anchor.X+anchor.Width {
		t.Errorf("plan menu offset (%v,%v) for anchor %+v", menu.Left, menu.Top, anchor)
	}
}
