package launcher

import (
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"wox/common/icons"
	"wox/network"

	woxcomponent "wox/ui/launcher/component"
	launcherview "wox/ui/launcher/view"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
)

// formTableHeaderWeight keeps plugin table field titles regular and uses
// semibold field titles on Wox-owned Settings pages such as General and AI.
// Column titles stay regular on every table.
func formTableHeaderWeight(idPrefix string) woxui.FontWeight {
	if idPrefix == "plugin-settings" {
		return woxui.FontWeightRegular
	}
	return woxui.FontWeightSemibold
}

func formTableTitle(definition formDefinition) string {
	if definition.Value.Title != "" {
		return definition.Value.Title
	}
	if definition.Value.Label != "" {
		return definition.Value.Label
	}
	return definition.Value.Key
}

func compactFormTableText(value string, maxRunes int) string {
	value = strings.Join(strings.Fields(value), " ")
	runes := []rune(value)
	if len(runes) <= maxRunes {
		return value
	}
	return string(runes[:max(0, maxRunes-1)]) + "…"
}

func (c *formTableController) formTableDisplayValue(column formTableColumn, row map[string]any) string {
	if column.Type == "ignoredApps" {
		if formTableIgnoreRuleIncludeFuture(row) {
			return c.language.translate("i18n:plugin_app_ignore_rule_all_matches")
		}
		return ""
	}
	if column.Key == "Name" || column.Key == "AppCount" || column.Key == "DisplayCount" {
		if _, ok := row["Screens"]; ok {
			return windowManagerGroupDisplayValue(column, row)
		}
		if _, ok := row["Id"]; ok {
			return windowManagerGroupDisplayValue(column, row)
		}
	}
	value := formTableColumnValue(column, row)
	if column.Type == "password" {
		return woxui.MaskProtectedText(value)
	}
	if column.Type == "aiMCPServerTools" {
		switch tools := row[column.Key].(type) {
		case []any:
			return strconv.Itoa(len(tools))
		case []string:
			return strconv.Itoa(len(tools))
		}
	}
	if column.Type == "aiSkillSource" {
		if strings.EqualFold(value, "builtin") {
			return c.language.translate("i18n:ui_ai_skill_type_builtin")
		}
		if strings.EqualFold(value, "remote") {
			return c.language.translate("i18n:ui_ai_skill_type_remote")
		}
		return c.language.translate("i18n:ui_ai_skill_type_local")
	}
	if column.Type == "checkbox" {
		if value == "true" {
			return "On"
		}
		return "Off"
	}
	if column.Type == "select" {
		for _, option := range column.SelectOptions {
			if option.Value == value {
				return c.language.translate(option.Label)
			}
		}
	}
	if column.Type == "selectAIModel" && value != "" {
		var model aiModel
		if json.Unmarshal([]byte(value), &model) == nil {
			return aiModelLabel(model)
		}
	}
	if column.Type == "app" {
		var app ignoredHotkeyApp
		if json.Unmarshal([]byte(value), &app) == nil {
			if strings.TrimSpace(app.Name) != "" {
				return app.Name
			}
			return app.Identity
		}
	}
	if strings.HasPrefix(value, "i18n:") {
		return c.language.translate(value)
	}
	return value
}

func (c *formTableController) formTableRowSummary(definition formDefinition, row map[string]any) string {
	parts := make([]string, 0, 3)
	for _, column := range definition.Value.Columns {
		if column.HideInTable || formTableIsRowStatusColumn(column) {
			continue
		}
		label := c.language.translate(column.Label)
		value := compactFormTableText(c.formTableDisplayValue(column, row), 28)
		if value == "" {
			continue
		}
		if label == "" {
			parts = append(parts, value)
		} else {
			parts = append(parts, label+": "+value)
		}
		if len(parts) == 3 {
			break
		}
	}
	if len(parts) == 0 {
		return "Empty row"
	}
	return strings.Join(parts, "   ·   ")
}

func (c *formTableController) buildFormTableField(fields formFieldsSnapshot, callbacks formFieldCallbacks, palette woxcomponent.ControlTheme, index int, definition formDefinition, width, height float32) woxwidget.Widget {
	return launcherview.FormTableField(c.formTableFieldProps(fields, callbacks, palette, index, definition, width, height))
}

// formTableFieldProps maps one portable table definition into the shared Flutter-style table surface.
func (c *formTableController) formTableFieldProps(fields formFieldsSnapshot, callbacks formFieldCallbacks, palette woxcomponent.ControlTheme, index int, definition formDefinition, width, height float32) launcherview.FormTableFieldProps {
	entry := c.cachedFormTableEntry(fields.values[definition.Value.Key])
	rows, err := entry.rows, entry.err
	if err != nil {
		rows = nil
	}
	expandRows := callbacks.idPrefix == "plugin-settings" ||
		callbacks.idPrefix == "general-settings" ||
		callbacks.idPrefix == "hotkey-settings" ||
		callbacks.idPrefix == "ai-settings"
	theme := palette
	foreground := theme.Text
	disabledForeground := foreground
	disabledForeground.A = woxcomponent.DisabledContentAlpha
	infoIconRasterSize := physicalImageSize(14, callbacks.imageScale)
	headerIconRasterSize := physicalImageSize(15, callbacks.imageScale)
	rowIconRasterSize := physicalImageSize(16, callbacks.imageScale)
	emptyIconRasterSize := physicalImageSize(24, callbacks.imageScale)
	visibleColumns := make([]formTableColumn, 0, len(definition.Value.Columns))
	for _, column := range definition.Value.Columns {
		if !column.HideInTable && !formTableIsRowStatusColumn(column) {
			visibleColumns = append(visibleColumns, column)
		}
	}
	columns := make([]launcherview.FormTableColumn, len(visibleColumns))
	for columnIndex, column := range visibleColumns {
		columns[columnIndex] = launcherview.FormTableColumn{Key: column.Key, Label: c.language.translate(column.Label), Tooltip: c.language.translate(column.Tooltip), Width: float32(column.Width)}
	}
	viewRows := c.formTableViewRowsWithEntry(definition, visibleColumns, rows, entry, theme, callbacks.imageScale, true)
	if isFileSearchRootsTable(callbacks.idPrefix, definition, c.selectedPluginID()) {
		volumeRows := fileSearchServiceVolumeRows(visibleColumns, c.fileSearchIndexedVolumes(), c.language.translate("i18n:plugin_file_setting_service_volume_tooltip"))
		if len(volumeRows) > 0 {
			viewRows = append(volumeRows, viewRows...)
		}
	}
	onTooltip := (func(bool, string, woxui.Rect))(nil)
	if callbacks.idPrefix == "hotkey-settings" || callbacks.idPrefix == "general-settings" || callbacks.idPrefix == "plugin-settings" || callbacks.idPrefix == "ai-settings" {
		onTooltip = c.setSettingChoiceTooltip
	}
	openTable := func() {
		if callbacks.focus != nil {
			callbacks.focus(index)
		}
		if callbacks.openTable != nil {
			callbacks.openTable(index)
		}
	}
	secondaryLabel := ""
	var secondaryIcon *woxui.Image
	var onSecondary func()
	demoKind := ""
	if callbacks.idPrefix == "hotkey-settings" || callbacks.idPrefix == "general-settings" {
		switch definition.Value.Key {
		case "QueryHotkeys":
			demoKind = "query-hotkeys"
		case "QueryAliases":
			demoKind = "query-aliases"
		case "TrayQueries":
			demoKind = "tray-queries"
		}
	}
	var demoIcon *woxui.Image
	if demoKind != "" {
		demoIcon = c.imageForTint(settingControlIconSource("demo"), &theme.Text, physicalImageSize(18, callbacks.imageScale))
	}
	if callbacks.idPrefix == "plugin-settings" && definition.Value.Key == "commands" && c.selectedPluginID() == aiCommandPluginID {
		secondaryLabel = c.language.translate("i18n:ui_ai_command_template_add_from_store")
		secondaryIcon = c.imageForTint(settingControlIconSource("store"), &foreground, headerIconRasterSize)
		onSecondary = func() { c.openAICommandTemplatePicker(index) }
		if network.IsOffline() {
			secondaryLabel = c.language.translate("i18n:ui_offline_title") + " · " + c.language.translate("i18n:ui_offline_open_settings")
			onSecondary = func() { c.selectSettingTab("privacy") }
		}
	}
	emptyGridLabel := ""
	if callbacks.idPrefix == "hotkey-settings" && definition.Value.Key == "QueryHotkeys" {
		emptyGridLabel = c.language.translate("i18n:ui_no_data")
	}
	hideCloneAction := false
	hideAddAction := false
	if callbacks.idPrefix == "plugin-settings" && isWindowManagerGroupsTable(definition) && c.selectedPluginID() == windowManagerPluginID {
		hideCloneAction = true
	}
	if definition.Value.Key == "ResultBindings" {
		hideAddAction = true
		hideCloneAction = true
	}
	onAdd := func() {
		openTable()
		c.beginAddFormTableRowDirect()
	}
	if hideAddAction {
		onAdd = nil
	}
	return launcherview.FormTableFieldProps{
		ID: fmt.Sprintf("%s-field-%d", callbacks.idPrefix, index), Title: c.language.translate(formTableTitle(definition)), Description: c.language.translate(definition.Value.Tooltip),
		Width: width, Height: height, LabelWidth: callbacks.labelWidth, MaxHeight: definition.Value.MaxHeight, InlineTitle: definition.Value.InlineTable, Invalid: err != nil, Disabled: callbacks.serviceBusy,
		ExpandRows: expandRows, EmptyGridLabel: emptyGridLabel,
		HeaderWeight: formTableHeaderWeight(callbacks.idPrefix),
		EnableSearch: definition.Value.EnableSearch, SearchColumnKey: definition.Value.SearchColumnKey, UsePinYin: c.usePinYin(),
		StateKey:    callbacks.idPrefix + ":" + c.selectedPluginID() + ":" + definition.Value.Key,
		SearchLabel: c.language.translate("i18n:ui_table_search"), SearchPlaceholder: c.language.translate("i18n:ui_filter_placeholder"), NoMatchesLabel: c.language.translate("i18n:ui_no_matches"),
		SearchIcon: c.imageForTint(settingControlIconSource("search"), &foreground, headerIconRasterSize), Window: c.settings.settingsNativeWindow(),
		Columns: columns, Rows: viewRows, SecondaryLabel: secondaryLabel, HideAddAction: hideAddAction, HideCloneAction: hideCloneAction, AddLabel: c.language.translate("i18n:ui_add"), EditLabel: c.language.translate("i18n:ui_setting_theme_edit"), CloneLabel: c.language.translate("i18n:ui_clone_row"), DeleteLabel: c.language.translate("i18n:ui_delete"), ConfirmDeleteLabel: c.language.translate("i18n:ui_delete_row_confirm"),
		OperationLabel: c.language.translate("i18n:ui_operation"),
		InfoIcon:       c.imageForTint(settingNavIconSource("about"), &foreground, infoIconRasterSize), DemoIcon: demoIcon, DemoKind: demoKind, SecondaryIcon: secondaryIcon, AddIcon: c.imageForTint(settingControlIconSource("add"), &foreground, headerIconRasterSize),
		EditIcon: c.imageForTint(settingControlIconSource("edit"), &foreground, rowIconRasterSize), CloneIcon: c.imageForTint(settingControlIconSource("copy"), &foreground, rowIconRasterSize), DeleteIcon: c.imageForTint(settingControlIconSource("delete"), &foreground, rowIconRasterSize),
		DisabledEditIcon: c.imageForTint(settingControlIconSource("edit"), &disabledForeground, rowIconRasterSize), DisabledCloneIcon: c.imageForTint(settingControlIconSource("copy"), &disabledForeground, rowIconRasterSize), DisabledDeleteIcon: c.imageForTint(settingControlIconSource("delete"), &disabledForeground, rowIconRasterSize),
		EmptyIcon: c.imageForTint(settingControlIconSource("inbox"), &foreground, emptyIconRasterSize),
		Theme:     theme, OnTooltip: onTooltip, OnDemoHover: c.setSettingsDemoHover, OnSecondary: onSecondary,
		OnAdd: onAdd,
		OnOpenRow: func(rowIndex int) {
			if rowIndex < 0 || rowIndex >= len(rows) {
				return
			}
			openTable()
			c.selectFormTableRow(rowIndex)
			c.beginEditFormTableRowDirect()
		},
		OnCloneRow: func(rowIndex int) {
			if rowIndex < 0 || rowIndex >= len(rows) {
				return
			}
			openTable()
			c.selectFormTableRow(rowIndex)
			c.beginCloneFormTableRowDirect()
		},
		OnDeleteRow: func(rowIndex int) {
			if rowIndex < 0 || rowIndex >= len(rows) || formTableSkillRowReadOnly(definition, rows[rowIndex]) {
				return
			}
			openTable()
			c.selectFormTableRow(rowIndex)
			c.beginDeleteFormTableRowDirect()
		},
	}
}

func hasMCPServerToolsColumn(columns []formTableColumn) bool {
	for _, column := range columns {
		if column.Type == "aiMCPServerTools" {
			return true
		}
	}
	return false
}

func (c *formTableController) formTableViewRows(definition formDefinition, columns []formTableColumn, rows []map[string]any, theme woxcomponent.ControlTheme, imageScale float32) []launcherview.FormTableRow {
	return c.formTableViewRowsWithIconMode(definition, columns, rows, theme, imageScale, false)
}

func (c *formTableController) formTableViewRowsWithIconMode(definition formDefinition, columns []formTableColumn, rows []map[string]any, theme woxcomponent.ControlTheme, imageScale float32, lazyIcons bool) []launcherview.FormTableRow {
	return c.formTableViewRowsWithEntry(definition, columns, rows, nil, theme, imageScale, lazyIcons)
}

func (c *formTableController) formTableViewRowsWithEntry(definition formDefinition, columns []formTableColumn, rows []map[string]any, entry *formTableDecodeCacheEntry, theme woxcomponent.ControlTheme, imageScale float32, lazyIcons bool) []launcherview.FormTableRow {
	type indexedRow struct {
		index int
		row   map[string]any
	}
	if hasMCPServerToolsColumn(columns) {
		cloned := make([]map[string]any, len(rows))
		for index, row := range rows {
			cloned[index] = cloneFormTableRow(row)
		}
		rows = cloned
		overlayMCPServerToolNames(rows)
	}
	ordered := make([]indexedRow, len(rows))
	for index, row := range rows {
		ordered[index] = indexedRow{index: index, row: row}
	}
	if definition.Value.SortColumnKey != "" {
		sort.SliceStable(ordered, func(left, right int) bool {
			leftValue := fmt.Sprint(ordered[left].row[definition.Value.SortColumnKey])
			rightValue := fmt.Sprint(ordered[right].row[definition.Value.SortColumnKey])
			if strings.EqualFold(definition.Value.SortOrder, "desc") {
				return leftValue > rightValue
			}
			return leftValue < rightValue
		})
	}
	viewRows := make([]launcherview.FormTableRow, 0, len(ordered))
	for _, current := range ordered {
		cells := make([]launcherview.FormTableCell, len(columns))
		for columnIndex, column := range columns {
			cells[columnIndex] = c.formTableViewCellWithEntry(column, current.row, entry, current.index, theme, imageScale, lazyIcons)
		}
		status := c.formTableRowStatus(definition.Value.Columns, current.row)
		if status != "" && len(cells) > 0 {
			if cells[0].SearchText != "" {
				cells[0].SearchText += " " + status
			} else {
				cells[0].SearchText = status
			}
		}
		viewRows = append(viewRows, launcherview.FormTableRow{Index: current.index, ReadOnly: formTableSkillRowReadOnly(definition, current.row), Cells: cells, Status: status})
	}
	return viewRows
}

// formTableIsRowStatusColumn hides Disabled checkboxes from the grid. A checkbox
// in the table looks toggleable, but the value can only change in the editor.
func formTableIsRowStatusColumn(column formTableColumn) bool {
	return column.Type == "checkbox" && strings.EqualFold(column.Key, "Disabled")
}

// formTableRowStatus returns the quiet Disabled label when that checkbox is on.
func (c *formTableController) formTableRowStatus(columns []formTableColumn, row map[string]any) string {
	for _, column := range columns {
		if !formTableIsRowStatusColumn(column) || formTableColumnValue(column, row) != "true" {
			continue
		}
		if strings.TrimSpace(column.Label) != "" {
			return c.language.translate(column.Label)
		}
		return c.language.translate("i18n:ui_disabled")
	}
	return ""
}

// decodeFormTableWoxImage avoids per-row JSON round-trips for already-decoded
// table cells while preserving legacy string and case-insensitive map inputs.
func decodeFormTableWoxImage(raw any) (woxImage, bool) {
	switch value := raw.(type) {
	case nil:
		return woxImage{}, false
	case woxImage:
		return value, value.ImageType != "" && value.ImageData != ""
	case string:
		if value == "" {
			return woxImage{}, false
		}
		imageType, imageData, ok := strings.Cut(value, ":")
		if !ok {
			return woxImage{}, false
		}
		return woxImage{ImageType: imageType, ImageData: imageData}, imageType != "" && imageData != ""
	case map[string]any:
		imageType, okType := value["ImageType"].(string)
		imageData, okData := value["ImageData"].(string)
		if !okType || !okData {
			for k, v := range value {
				s, ok := v.(string)
				if !ok {
					continue
				}
				if !okType && strings.EqualFold(k, "ImageType") {
					imageType = s
					okType = true
				} else if !okData && strings.EqualFold(k, "ImageData") {
					imageData = s
					okData = true
				}
			}
		}
		return woxImage{ImageType: imageType, ImageData: imageData}, imageType != "" && imageData != ""
	default:
		encoded, err := json.Marshal(raw)
		if err != nil {
			return woxImage{}, false
		}
		var icon woxImage
		if json.Unmarshal(encoded, &icon) != nil {
			return woxImage{}, false
		}
		return icon, icon.ImageType != "" && icon.ImageData != ""
	}
}

func decodeFormTableIgnoredApp(raw any) (ignoredHotkeyApp, bool) {
	switch value := raw.(type) {
	case nil:
		return ignoredHotkeyApp{}, false
	case ignoredHotkeyApp:
		return value, true
	case map[string]any:
		var app ignoredHotkeyApp
		if name, ok := value["Name"].(string); ok {
			app.Name = name
		}
		if identity, ok := value["Identity"].(string); ok {
			app.Identity = identity
		}
		if icon, ok := decodeFormTableWoxImage(value["Icon"]); ok {
			app.Icon = icon
		}
		return app, true
	default:
		encoded, err := json.Marshal(raw)
		if err != nil {
			return ignoredHotkeyApp{}, false
		}
		var app ignoredHotkeyApp
		if json.Unmarshal(encoded, &app) != nil {
			return ignoredHotkeyApp{}, false
		}
		return app, true
	}
}

func (c *formTableController) formTableViewCell(column formTableColumn, row map[string]any, theme woxcomponent.ControlTheme, imageScale float32) launcherview.FormTableCell {
	return c.formTableViewCellWithIconMode(column, row, theme, imageScale, false)
}

func (c *formTableController) formTableViewCellWithIconMode(column formTableColumn, row map[string]any, theme woxcomponent.ControlTheme, imageScale float32, lazyIcons bool) launcherview.FormTableCell {
	return c.formTableViewCellWithEntry(column, row, nil, -1, theme, imageScale, lazyIcons)
}

func (c *formTableController) formTableViewCellWithEntry(column formTableColumn, row map[string]any, entry *formTableDecodeCacheEntry, rowIndex int, theme woxcomponent.ControlTheme, imageScale float32, lazyIcons bool) launcherview.FormTableCell {
	resolveIcon := func(icon woxImage, size int, cell *launcherview.FormTableCell) {
		if icon.ImageType == "" || icon.ImageData == "" {
			return
		}
		background := theme.Background
		lookup := func() *woxui.Image {
			if entry != nil && c.imageForSurfaceWithKey != nil {
				return c.imageForSurfaceWithKey(icon, entry.imageKeyFor(rowIndex, column.Key, icon), size, background)
			}
			return c.imageForSurface(icon, size, background)
		}
		if lazyIcons {
			cell.ResolveIcon = lookup
			return
		}
		cell.Icon = lookup()
	}

	// Handle non-text columns before formTableDisplayValue/compactFormTableText so
	// large base64 PNG payloads are never marshaled, rune-split, or leaked into
	// SearchText / accessibility Semantics.Value.
	switch column.Type {
	case "woxImage":
		cell := launcherview.FormTableCell{IconSize: 24}
		if icon, ok := decodeFormTableWoxImage(row[column.Key]); ok {
			resolveIcon(icon, physicalImageSize(24, imageScale), &cell)
		}
		return cell
	case "ignoredApps":
		return c.formTableIgnoreRuleAppsCell(row, imageScale, theme.Background)
	case "checkbox":
		if formTableColumnValue(column, row) == "true" {
			label := c.language.translate("i18n:ui_disabled")
			return launcherview.FormTableCell{Text: label, SearchText: label}
		}
		return launcherview.FormTableCell{}
	case "app":
		var cell launcherview.FormTableCell
		if app, ok := decodeFormTableIgnoredApp(row[column.Key]); ok {
			name := app.Name
			if name == "" {
				name = app.Identity
			}
			cell.Text = compactFormTableText(name, 80)
			cell.SearchText = name
			resolveIcon(app.Icon, 256, &cell)
		}
		return cell
	}

	text := c.formTableDisplayValue(column, row)
	cell := launcherview.FormTableCell{Text: compactFormTableText(text, 80), SearchText: text}
	if column.Type == "hotkey" {
		// Format only the visible label; raw text remains searchable and editable.
		labels := formatHotkeyLabels(text)
		cell.Text = strings.Join(labels, " + ")
		if theme.SubtleHotkeys && len(labels) > 0 {
			cell.HotkeyLabels = labels
		}
		if strings.HasPrefix(strings.TrimSpace(text), "hold:") {
			cell.HoldPrefix = c.language.translate("i18n:ui_hotkey_hold_prefix")
			cell.Text = cell.HoldPrefix + " " + cell.Text
		}
		return cell
	}
	if column.Type == "select" {
		value := formTableColumnValue(column, row)
		for _, option := range column.SelectOptions {
			if option.Value == value && option.Icon.ImageType != "" {
				cell.IconSize = 18
				resolveIcon(option.Icon, physicalImageSize(18, imageScale), &cell)
				break
			}
		}
		return cell
	}
	return cell
}

// formTableIgnoreRuleAppsCell shows All matches for dynamic rules, or up to six app icons.
func (c *formTableController) formTableIgnoreRuleAppsCell(row map[string]any, imageScale float32, background woxui.Color) launcherview.FormTableCell {
	if formTableIgnoreRuleIncludeFuture(row) {
		return launcherview.FormTableCell{Text: c.language.translate("i18n:plugin_app_ignore_rule_all_matches")}
	}
	apps := formTableIgnoreRuleApps(row)
	if len(apps) == 0 {
		return launcherview.FormTableCell{}
	}
	visible := apps
	overflow := formTableIgnoreRuleAppIconOverflow(len(apps), formTableIgnoreRuleAppIconLimit)
	if overflow > 0 {
		visible = apps[:formTableIgnoreRuleAppIconLimit]
	}
	icons := make([]launcherview.FormTableCellIcon, 0, len(visible))
	for _, app := range visible {
		item := launcherview.FormTableCellIcon{Tooltip: formTableIgnoreRuleAppPathTooltip(app)}
		if app.Icon.ImageType != "" {
			item.Source = c.imageForSurface(app.Icon, physicalImageSize(18, imageScale), background)
		}
		icons = append(icons, item)
	}
	return launcherview.FormTableCell{Icons: icons, IconOverflow: overflow}
}

// buildFormTableOverlay maps table editor state into the shared modal view.
func (c *formTableController) buildFormTableOverlay(snapshot *formTableEditorSnapshot, palette woxcomponent.ControlTheme, width, height, imageScale float32) woxwidget.Widget {
	if snapshot.skillAdd != nil {
		return c.buildFormTableSkillAddDialog(snapshot.skillAdd, palette, width, height, imageScale)
	}
	if snapshot.mcpJSONImport != nil {
		return c.buildFormTableMCPJSONImportDialog(snapshot.mcpJSONImport, palette, width, height, imageScale)
	}
	if snapshot.windowGroupEditor != nil {
		return c.buildWindowManagerGroupEditor(snapshot.windowGroupEditor, palette, width, height, imageScale)
	}
	if snapshot.appPicker != nil {
		return c.buildFormTableAppPicker(snapshot.appPicker, palette, width, height, imageScale)
	}
	panelWidth := max(float32(0), min(float32(760), width-28))
	panelHeight := max(float32(0), min(float32(640), height-28))
	innerWidth := max(float32(0), panelWidth-32)
	bodyHeight := max(float32(120), panelHeight-84)
	var queryRow, rowHint woxwidget.Widget
	rowEditor := snapshot.rowForm != nil
	if rowEditor {
		labelWidth := c.formTableRowLabelWidth(snapshot.rowForm.definitions)
		contentWidth := c.formTableRowEditorContentWidth(snapshot.definition, labelWidth)
		if snapshot.pluginHotkeyQuery != "" {
			// Only the management path widens the compact dialog. Field descriptions can wrap.
			rowHint = c.pluginHotkeyManagementHint(palette)
			hintWidth := woxwidget.MeasureStateless(c.formTableNativeWindow(), rowHint, width).Width
			contentWidth = max(contentWidth, hintWidth+20)
		}
		panelWidth = max(float32(0), min(contentWidth+48, width-64))
		innerWidth = max(float32(0), panelWidth-48)
		fieldWidth := max(float32(0), innerWidth-20)
		contentHeight := c.formTableRowEditorContentHeight(snapshot, fieldWidth, labelWidth)
		if snapshot.definition.queryEditor == aliasQueryEditor {
			contentHeight += 10 + palette.Scaled(launcherview.QueryAliasPreviewHeight)
		}
		if rowHint != nil {
			var queryHeight float32
			queryRow, queryHeight = c.pluginHotkeyQueryRow(palette, snapshot.pluginHotkeyQuery, fieldWidth, labelWidth)
			contentHeight += queryHeight + 10
			contentHeight += 10 + woxwidget.MeasureStateless(c.formTableNativeWindow(), rowHint, fieldWidth).Height
		}
		if snapshot.definition.Value.Key == "AIProviders" {
			description := c.aiProviderTestDescription(snapshot)
			contentHeight += 10 + launcherview.FormTableRowFieldHeightFor("button", description, "", 1, false, max(float32(0), innerWidth-30-labelWidth))
		}
		if snapshot.patternPreview != nil {
			contentWidth = max(contentWidth, 640)
			panelWidth = max(float32(0), min(contentWidth+48, width-64))
			innerWidth = max(float32(0), panelWidth-48)
			contentHeight += 10 + launcherview.FormTablePatternPreviewHeight
		}
		statusHeight := float32(0)
		if snapshot.status != "" {
			statusHeight = 28
		}
		panelHeight = max(float32(0), min(max(float32(48), contentHeight)+launcherview.FormTableRowEditorFooterHeight+statusHeight+48, height-56))
		if snapshot.definition.Value.Key == "QueryHotkeys" {
			panelHeight = max(float32(0), min(float32(632), height-56))
		}
		bodyHeight = max(float32(48), panelHeight-48)
	}
	var body woxwidget.Widget
	if snapshot.rowForm != nil {
		body = c.buildFormTableRowEditor(snapshot, palette, innerWidth, bodyHeight, imageScale, queryRow, rowHint)
	} else {
		body = c.buildFormTableList(snapshot, palette, innerWidth, bodyHeight)
	}
	overlay := launcherview.FormTableOverlay(launcherview.FormTableOverlayProps{
		Width: width, Height: height, PanelWidth: panelWidth, PanelHeight: panelHeight, Title: c.language.translate(formTableTitle(snapshot.definition)), RowEditor: rowEditor,
		Subtitle: fmt.Sprintf("%d rows · shared Go table editor", len(snapshot.rows)), Body: body, Theme: palette,
	})
	layers := []woxwidget.StackChild{{Child: overlay}}
	if snapshot.deletePending >= 0 {
		layers = append(layers, woxwidget.StackChild{Child: c.buildFormTableDeleteDialog(palette, width, height)})
	}
	if snapshot.choicePicker != nil {
		layers = append(layers, woxwidget.StackChild{Child: c.buildFormTableChoicePicker(snapshot.choicePicker, palette, width, height, imageScale)})
	}
	if snapshot.favicon != nil {
		layers = append(layers, woxwidget.StackChild{Child: c.buildFormTableFavicon(snapshot.favicon, palette, width, height)})
	}
	if snapshot.emojiPicker != nil {
		layers = append(layers, woxwidget.StackChild{Child: c.buildFormTableEmojiPicker(snapshot.emojiPicker, palette, width, height, imageScale)})
	}
	if snapshot.suggestions != nil {
		if menu := c.buildHotkeySuggestions(snapshot.suggestions, palette, width, height, imageScale); menu != nil {
			layers = append(layers, woxwidget.StackChild{Child: menu})
		}
	}
	if snapshot.queryVariable != nil {
		layers = append(layers, woxwidget.StackChild{Child: c.buildFormTableQueryVariablePicker(snapshot.queryVariable, palette, width, height, imageScale)})
	}
	return woxwidget.Stack{Width: width, Height: height, Children: layers}
}

func (c *formTableController) buildFormTableQueryVariablePicker(snapshot *formTableQueryVariablePickerSnapshot, palette woxcomponent.ControlTheme, width, height, imageScale float32) woxwidget.Widget {
	options := c.filteredQueryHotkeyVariables(snapshot.kind, snapshot.query, snapshot.options)
	choices := make([]launcherview.QueryVariableChoice, 0, len(options))
	for _, option := range options {
		choices = append(choices, launcherview.QueryVariableChoice{
			Label: c.language.translate(option.label), Description: c.language.translate(option.description),
			Icon: c.imageForTint(settingControlIconSource(option.icon), &palette.Text, physicalImageSize(18, imageScale)),
		})
	}
	return launcherview.QueryVariablePicker(launcherview.QueryVariablePickerProps{
		Window: c.formTableNativeWindow(), Width: width, Height: height, Anchor: snapshot.anchor, Choices: choices, Selected: min(snapshot.selected, len(choices)-1), Theme: palette,
		OnChoose: c.chooseFormTableQueryVariable, OnHover: func(index int) {
			if state := c.activeFormTableEditor(); state != nil && state.queryVariable != nil && state.queryVariable.selected != index {
				state.queryVariable.selected = index
				c.invalidateFormTableWindow()
			}
		}, OnCancel: c.closeFormTableQueryVariablePicker,
	})
}

func (c *formTableController) buildFormTableDeleteDialog(palette woxcomponent.ControlTheme, width, height float32) woxwidget.Widget {
	return launcherview.FormTableDeleteDialog(launcherview.FormTableDeleteDialogProps{
		Width: width, Height: height, Message: c.language.translate("i18n:ui_delete_row_confirm"),
		CancelLabel: c.language.translate("i18n:ui_cancel"), DeleteLabel: c.language.translate("i18n:ui_delete"),
		Theme: palette, OnCancel: c.cancelFormTableRowDelete, OnDelete: c.confirmFormTableRowDelete,
	})
}

// formTableRowLabelWidth mirrors Flutter's measured and bounded label column.
func (c *formTableController) formTableRowLabelWidth(definitions []formDefinition) float32 {
	width := float32(60)
	window := c.formTableNativeWindow()
	if window == nil {
		return width
	}
	style := woxui.TextStyle{Size: 14, Weight: woxui.FontWeightSemibold}
	for _, definition := range definitions {
		if definition.hidden {
			continue
		}
		label := strings.TrimSpace(c.language.translate(definition.Value.Label))
		if label == "" {
			continue
		}
		if metrics, err := window.MeasureText(label, style); err == nil {
			labelWidth := min(metrics.Size.Width+8, float32(180))
			if definition.demoKind != "" {
				labelWidth += launcherview.FormTableLabelIconSize + launcherview.FormTableLabelIconGap
			}
			width = max(width, labelWidth)
		}
	}
	return width
}

// formTableRowEditorContentWidth preserves the table override while keeping Flutter's adaptive default.
func (c *formTableController) formTableRowEditorContentWidth(definition formDefinition, labelWidth float32) float32 {
	if definition.Value.UpdateDialogWidth > 0 {
		return float32(definition.Value.UpdateDialogWidth)
	}
	maxColumnWidth := float32(100)
	for _, column := range definition.Value.Columns {
		maxColumnWidth = max(maxColumnWidth, float32(column.Width))
	}
	return max(float32(600), labelWidth+max(float32(320), maxColumnWidth))
}

func (c *formTableController) formTableRowContentHeight(definitions []formDefinition, fieldErrors map[string]string) float32 {
	return c.formTableRowContentHeightForWidth(definitions, fieldErrors, 0, 0)
}

func (c *formTableController) formTableRowEditorVisible(snapshot *formTableEditorSnapshot) func(formDefinition) bool {
	if snapshot == nil || snapshot.definition.Value.Key != "QueryHotkeys" {
		return nil
	}
	editing := snapshot.rowIndex >= 0
	preset := snapshot.queryPreset
	return func(field formDefinition) bool {
		return queryHotkeyFieldVisible(preset, field.Value.Key, editing)
	}
}

func (c *formTableController) formTableRowEditorSections(snapshot *formTableEditorSnapshot) []formTableRowEditorSection {
	if snapshot == nil || snapshot.rowForm == nil {
		return nil
	}
	sections := formTableRowEditorSections(snapshot.definition, snapshot.rowForm.definitions, snapshot.collapsedGroups, c.formTableRowEditorVisible(snapshot))
	// Display the query first without changing the table's icon column or the image picker's field index.
	if snapshot.definition.queryEditor == trayQueryEditor && len(sections) > 0 {
		fields := sections[0].Fields
		if len(fields) == 2 && fields[0].Definition.Value.Key == "Icon" {
			fields[0], fields[1] = fields[1], fields[0]
		}
	}
	return sections
}

// formTableRowEditorContentHeight sizes headers and visible fields, including collapsed groups.
func (c *formTableController) formTableRowEditorContentHeight(snapshot *formTableEditorSnapshot, fieldWidth, labelWidth float32) float32 {
	controlWidth := max(float32(0), fieldWidth-labelWidth-10)
	height := float32(0)
	if snapshot.pluginHotkeyQuery != "" || snapshot.definition.queryEditor != noGeneralQueryEditor {
		height += 32
	}
	visible := 0
	for _, section := range c.formTableRowEditorSections(snapshot) {
		if section.Group.Key != "" {
			visible++
			height += launcherview.FormTableRowGroupHeaderHeight
			if section.Collapsed {
				continue
			}
		}
		for _, field := range section.Fields {
			visible++
			definition := field.Definition
			markdown := formTableRowFieldMarkdown(definition)
			height += launcherview.FormTableRowFieldHeightFor(definition.Type, c.language.translate(definition.Value.Tooltip), snapshot.fieldErrors[definition.Value.Key], definition.Value.MaxLines, markdown, controlWidth)
		}
	}
	if visible > 1 {
		height += float32(visible-1) * 10
	}
	return height
}

// formTableRowContentHeightForWidth sizes the scroll content with Flutter's field gap and wrapped markdown tips.
func (c *formTableController) formTableRowContentHeightForWidth(definitions []formDefinition, fieldErrors map[string]string, fieldWidth, labelWidth float32) float32 {
	height := float32(0)
	visible := 0
	controlWidth := max(float32(0), fieldWidth-labelWidth-10)
	for _, definition := range definitions {
		visible++
		markdown := formTableRowFieldMarkdown(definition)
		height += launcherview.FormTableRowFieldHeightFor(definition.Type, c.language.translate(definition.Value.Tooltip), fieldErrors[definition.Value.Key], definition.Value.MaxLines, markdown, controlWidth)
	}
	if visible > 1 {
		height += float32(visible-1) * 10
	}
	return height
}

// formTableRowFieldMarkdown matches Flutter tooltips that render as markdown in the row editor.
func formTableRowFieldMarkdown(definition formDefinition) bool {
	return definition.Value.Tooltip == "i18n:ui_query_hotkeys_query_tooltip"
}

func (c *formTableController) buildFormTableList(snapshot *formTableEditorSnapshot, palette woxcomponent.ControlTheme, width, height float32) woxwidget.Widget {
	rows := make([]string, 0, len(snapshot.rows))
	for _, row := range snapshot.rows {
		rows = append(rows, c.formTableRowSummary(snapshot.definition, row))
	}
	selectedReadOnly := snapshot.selected >= 0 && snapshot.selected < len(snapshot.rows) && formTableSkillRowReadOnly(snapshot.definition, snapshot.rows[snapshot.selected])
	canEdit := !snapshot.invalid && !snapshot.saving && snapshot.selected >= 0 && snapshot.definition.Value.Key != "AISkills" && !selectedReadOnly
	canDelete := !snapshot.invalid && !snapshot.saving && snapshot.selected >= 0 && !selectedReadOnly
	addLabel := "Add row"
	onAdd := c.beginAddFormTableRow
	canAdd := !snapshot.invalid && !snapshot.saving
	if snapshot.definition.Value.Key == "AISkills" {
		// The skills list shares Flutter's tabbed local/remote add dialog.
		addLabel = c.language.translate("i18n:ui_ai_skill_add")
		onAdd = c.openFormTableSkillAdd
	}
	if snapshot.definition.Value.Key == "ResultBindings" {
		canAdd = false
		onAdd = nil
	}
	return launcherview.FormTableList(launcherview.FormTableListProps{
		Width: width, Height: height, Rows: rows, Selected: snapshot.selected,
		Status: snapshot.status, StatusError: snapshot.invalid, AddLabel: addLabel, DeleteLabel: c.language.translate("i18n:ui_delete"), CloseLabel: c.language.translate("i18n:ui_close"),
		CanAdd: canAdd, CanEdit: canEdit, CanDelete: canDelete, Theme: palette,
		OnSelect: c.selectFormTableRow,
		OnAdd:    onAdd, OnEdit: c.beginEditFormTableRow, OnDelete: c.deleteFormTableRow, OnClose: c.closeFormTableEditor,
	})
}

func (c *formTableController) buildFormTableRowEditor(snapshot *formTableEditorSnapshot, palette woxcomponent.ControlTheme, width, height, imageScale float32, queryRow, rowHint woxwidget.Widget) woxwidget.Widget {
	rowForm := snapshot.rowForm
	callbacks := formFieldCallbacks{idPrefix: "form-table-row", imageScale: imageScale, focus: c.focusFormTableRowField, change: c.changeFormTableRowChoice, setText: c.setFormTableRowText, onKey: c.onFormTableKey, openChoice: c.openFormTableRowChoice, pickPath: c.pickFormTableRowPath, pickApp: c.openFormTableAppPicker, recordKey: c.recordFormTableRowHotkey,
		openAIModelChoice: c.openFormTableAIModelChoice, setAIModelName: c.setFormTableAIModelName, finishAIModelEdit: c.finishFormTableAIModelEdit, openAISettings: func() { c.selectSettingTab("ai") }, openLink: c.openAboutLink, fieldErrors: snapshot.fieldErrors}
	if c.formTableUsesSettingsWindow() {
		callbacks.stepText = c.setFormTableRowText
	}
	definitions := rowForm.definitions
	if snapshot.definition.Value.Key == "QueryHotkeys" {
		visible := make([]formDefinition, 0, len(definitions))
		for _, definition := range definitions {
			if queryHotkeyFieldVisible(snapshot.queryPreset, definition.Value.Key, snapshot.rowIndex >= 0) {
				visible = append(visible, definition)
			}
		}
		definitions = visible
	}
	labelWidth := c.formTableRowLabelWidth(definitions)
	fieldWidth := max(float32(0), width-20)
	controlWidth := max(float32(0), fieldWidth-labelWidth-10)
	rows := make([]woxwidget.Widget, 0, len(rowForm.definitions))
	if queryRow != nil {
		rows = append(rows, queryRow)
	}
	var keepVisibleKey woxwidget.Key
	for _, section := range c.formTableRowEditorSections(snapshot) {
		if section.Group.Key != "" {
			groupKey := section.Group.Key
			rows = append(rows, launcherview.FormTableRowGroupHeader(launcherview.FormTableRowGroupHeaderProps{
				ID:    "form-table-row-group-" + groupKey,
				Width: fieldWidth, Title: c.language.translate(section.Group.Title), Tooltip: c.language.translate(section.Group.Tooltip),
				Collapsed: section.Collapsed, Theme: palette,
				OnTap: func() { c.toggleFormTableRowGroup(groupKey) },
			}))
			if section.Collapsed {
				continue
			}
		}
		for _, field := range section.Fields {
			index := field.Index
			definition := field.Definition
			fieldError := snapshot.fieldErrors[definition.Value.Key]
			// The scroll target is the entire row, distinct from the input's focus key.
			key := woxwidget.Key(fmt.Sprintf("form-table-row-%d", index))
			if rowForm.focused == index {
				keepVisibleKey = key
			}
			rows = append(rows, woxwidget.Keyed{Key: key, Child: c.buildFormTableRowField(*rowForm, callbacks, palette, index, definition, fieldWidth, labelWidth, fieldError)})
		}
	}
	if snapshot.definition.queryEditor == aliasQueryEditor {
		input, expanded := queryAliasExample(rowForm.values["Shortcut"], rowForm.values["Query"])
		rows = append(rows, launcherview.QueryAliasPreview(fieldWidth, palette,
			c.language.translate("i18n:ui_query_shortcuts_example_input"), input,
			c.language.translate("i18n:ui_query_shortcuts_example_expanded"), expanded))
	}
	if snapshot.definition.Value.Key == "AIProviders" {
		label := c.language.translate("i18n:ui_ai_provider_test")
		description := c.aiProviderTestDescription(snapshot)
		fieldHeight := launcherview.FormTableRowFieldHeightFor("button", description, "", 1, false, controlWidth)
		disabled := false
		if snapshot.providerTest != nil {
			disabled = snapshot.providerTest.loading
		}
		rows = append(rows, launcherview.FormButtonField(launcherview.FormButtonFieldProps{
			ID: "ai-provider-test-field", ButtonID: "ai-provider-test", ButtonLabel: label,
			Description: description, Disabled: disabled, Width: fieldWidth, Height: fieldHeight, LabelWidth: labelWidth,
			Theme: palette, OnTap: c.testAIProvider,
		}))
	}
	if snapshot.patternPreview != nil {
		previewApps := make([]launcherview.FormTablePatternPreviewApp, 0, len(snapshot.patternPreview.Apps))
		for _, app := range snapshot.patternPreview.Apps {
			previewApp := launcherview.FormTablePatternPreviewApp{Key: app.Key, Name: app.Name, Path: app.Path, Checked: app.Checked}
			if app.Icon.ImageType != "" {
				previewApp.Icon = c.imageForSurface(app.Icon, 256, palette.Background)
			}
			previewApps = append(previewApps, previewApp)
		}
		emptyLabel := c.language.translate("i18n:plugin_app_ignore_rule_preview_empty")
		if snapshot.patternPreview.Loading {
			emptyLabel = c.language.translate("i18n:ui_hotkey_ignore_apps_loading")
		}
		if snapshot.patternPreview.ErrorText != "" {
			emptyLabel = snapshot.patternPreview.ErrorText
		}
		rows = append(rows, launcherview.FormTablePatternPreview(launcherview.FormTablePatternPreviewProps{
			Width: fieldWidth, LabelWidth: labelWidth, Height: launcherview.FormTablePatternPreviewHeight,
			Title:      c.language.translate("i18n:plugin_app_ignore_rule_apps"),
			CountLabel: fmt.Sprintf(c.language.translate("i18n:plugin_app_ignore_rule_preview_count"), len(previewApps)),
			EmptyLabel: emptyLabel,
			Apps:       previewApps, Theme: palette,
			OnToggle: c.toggleFormTablePatternPreviewApp,
		}))
	}
	if rowHint != nil {
		rows = append(rows, rowHint)
	}
	title := ""
	if snapshot.pluginHotkeyQuery != "" {
		title = snapshot.definition.Value.Title
	}
	if snapshot.definition.queryEditor != noGeneralQueryEditor {
		suffix := "_dialog_create_title"
		if snapshot.rowIndex >= 0 {
			suffix = "_dialog_edit_title"
		}
		title = c.language.translate(snapshot.definition.Value.Title + suffix)
	}
	if snapshot.definition.Value.Key == "QueryHotkeys" {
		title = c.language.translate("i18n:ui_query_hotkeys_dialog_create_title")
		if snapshot.rowIndex >= 0 {
			title = c.language.translate("i18n:ui_query_hotkeys_dialog_edit_title")
		}
	}
	saveLabel := c.language.translate("i18n:ui_save")
	props := launcherview.FormTableRowEditorProps{
		Width: width, Height: height, Title: title, Rows: rows, KeepVisibleKey: keepVisibleKey,
		Status: snapshot.status, CancelLabel: c.language.translate("i18n:ui_cancel"), SaveLabel: saveLabel, Theme: palette,
		OnCancel: c.cancelFormTableRowEdit, OnSave: c.saveFormTableRowEdit,
	}
	if snapshot.definition.Value.Key == "QueryHotkeys" {
		demoIcon := c.imageForTint(settingControlIconSource("demo"), &palette.Text, physicalImageSize(15, imageScale))
		props.HeaderHeight = 122
		props.Header = launcherview.QueryHotkeyEditorHeader(launcherview.QueryHotkeyEditorHeaderProps{
			Width: width, Title: title, Selected: string(snapshot.queryPreset), Description: c.language.translate("i18n:ui_query_hotkeys_preset_" + strings.ReplaceAll(string(snapshot.queryPreset), "-", "_") + "_description"),
			NormalLabel: c.language.translate("i18n:ui_query_hotkeys_preset_normal"), WebPanelLabel: c.language.translate("i18n:ui_query_hotkeys_preset_web_panel"),
			SilentLabel: c.language.translate("i18n:ui_query_hotkeys_preset_silent"), CustomLabel: c.language.translate("i18n:ui_query_hotkeys_preset_custom"),
			DemoIcon: demoIcon, DemoLabel: c.language.translate("i18n:ui_demo_preview"), Theme: palette, OnSelect: c.applyQueryHotkeyPreset,
			OnOpenLink: c.openAboutLink,
			OnDemoHover: func(preset string, inside bool, anchor woxui.Rect) {
				c.setSettingsDemoHover("query-hotkey-preset-"+preset, inside, anchor)
			},
		})
	}
	return launcherview.FormTableRowEditor(props)
}

// buildFormTableRowField maps the portable field definition onto the compact table-editor controls.
func (c *formTableController) buildFormTableRowField(fields formFieldsSnapshot, callbacks formFieldCallbacks, palette woxcomponent.ControlTheme, index int, definition formDefinition, width, labelWidth float32, fieldError string) woxwidget.Widget {
	if definition.Type == "selectAIModel" && c.buildAIModelField != nil {
		callbacks.labelWidth = labelWidth
		height := launcherview.FormTableRowFieldHeightFor(definition.Type, c.language.translate(definition.Value.Tooltip), fieldError, definition.Value.MaxLines, false, max(float32(0), width-labelWidth-10))
		return c.buildAIModelField(fields, callbacks, palette, index, definition, width, height)
	}
	value := definition.Value
	fieldValue := fields.values[value.Key]
	focused := fields.active && fields.focused == index
	state := fields.editing
	var controller *woxwidget.TextEditingController
	if !focused {
		state = woxui.TextEditingState{Text: fieldValue}
	} else {
		controller = fields.editor
	}
	markdown := formTableRowFieldMarkdown(definition)
	controlWidth := max(float32(0), width-labelWidth-10)
	height := launcherview.FormTableRowFieldHeightFor(definition.Type, c.language.translate(value.Tooltip), fieldError, value.MaxLines, markdown, controlWidth)
	props := launcherview.FormTableRowFieldProps{
		ID: fmt.Sprintf("form-table-row-field-%d", index), Kind: definition.Type, Label: c.language.translate(value.Label), Description: c.language.translate(value.Tooltip),
		DescriptionMarkdown: markdown, Error: fieldError, Value: fieldValue, Width: width, Height: height, LabelWidth: labelWidth, State: state, Focused: focused, Protected: definition.Type == "password",
		Controller: controller, MaxLines: max(1, value.MaxLines), Window: c.formTableNativeWindow(), Theme: palette,
		EmojiLabel: c.language.translate("i18n:ui_image_editor_emoji"), UploadLabel: c.language.translate("i18n:ui_image_editor_upload_image"), BrowseLabel: c.language.translate("i18n:ui_runtime_browse"),
		SelectLabel: c.language.translate("i18n:ui_hotkey_ignore_apps_select"),
		OnFocus:     func() { callbacks.focus(index) },
		OnFocusChange: func(focused bool) {
			state := c.activeFormTableEditor()
			if focused || state == nil || state.rowForm == nil || !state.rowForm.active || state.rowForm.focused != index {
				return
			}
			syncFormFieldsEditorLocked(state.rowForm)
			state.commitIfAutomatic()
			c.closeHotkeySuggestions()
			state.rowForm.active = false
			c.updateFormTableTextInput(false)
			c.invalidateFormTableWindow()
		},
		OnChanged: func(value string) {
			if callbacks.setText != nil {
				callbacks.setText(index, value)
			}
		},
		OnSelectionChanged: func(selection woxui.TextSelection) {
			state := c.activeFormTableEditor()
			if state == nil || state.rowForm == nil || state.rowForm.focused != index || state.rowForm.editor == nil {
				return
			}
			// The focused field already owns the row editor. Echoing its selection
			// back through SetSelection cancels marked text on every IME update.
			editor := state.rowForm.editor
			if editor != controller {
				editor.SetSelection(selection.Anchor, selection.Focus)
			}
			if formTableQueryVariableKindForField(state, index) != "" && editor.State().Composition == "" {
				c.snapFormTableQueryVariableSelection()
				c.updateFormTableQueryVariableTrigger(index)
			}
		},
		OnKey: callbacks.onKey,
	}
	if formTableQueryVariableKind(definition) != "" {
		props.TrailingLabel = "{}"
		if len(value.VariableOptions) > 0 {
			props.TrailingIcon = c.imageForTint(settingControlIconSource("bolt"), &palette.TextSecondary, physicalImageSize(18, callbacks.imageScale))
		}
		props.TrailingActionLabel = c.language.translate("i18n:ui_query_variable_picker_insert")
		props.OnTrailingTap = func(anchor woxui.Rect) { c.openFormTableQueryVariablePicker(index, anchor) }
		var editing queryVariableToken
		if focused {
			if editor := c.activeFormTableEditor(); editor != nil {
				editing = editor.queryVariableEdit
			}
		}
		if len(value.VariableOptions) == 0 {
			props.RichRuns, props.AtomicTokens = formTableQueryVariableFieldDecorations(fieldValue, editing, c.formTableNativeWindow(), palette, c.language.translate)
		}
		props.OnDismissRun = func(start, end int) bool {
			return c.dismissFormTableQueryVariable(index, start, end)
		}
		props.OnEditRun = func(start, end int) bool {
			return c.editFormTableQueryVariable(index, start, end)
		}
	}
	if markdown {
		props.OnOpenLink = c.openAboutLink
	}
	if state := c.activeFormTableEditor(); state != nil && state.suggestions != nil && state.suggestions.index == index {
		props.Placeholder = c.language.translate("i18n:ui_query_hotkeys_suggest_hint")
	}
	if value.QueryTest || (callbacks.settingsLayout && value.QueryVariableKind == defaultAppsKey) {
		props.ActionIcon = woxcomponent.IconImage(icons.ControlBolt, 18, palette.TextSecondary)
		label := c.language.translate("i18n:ui_query_hotkeys_test_query")
		props.OnActionTap = func() { c.runFormTableQueryTest(index) }
		if value.QueryVariableKind == defaultAppsKey {
			label = c.managerTestTooltip(value.Key)
			props.OnActionTap = func() { c.testFileManager(value.Key) }
		}
		props.ActionLabel = label
		props.OnActionHover = func(inside bool, anchor woxui.Rect) { c.setSettingChoiceTooltip(inside, label, anchor) }
	}
	switch definition.Type {
	case "checkbox":
		props.Checked = fieldValue == "true"
		if definition.demoKind != "" {
			props.ActionIcon = c.imageForTint(settingControlIconSource("demo"), &palette.Text, physicalImageSize(launcherview.FormTableLabelIconSize, callbacks.imageScale))
			props.ActionLabel = c.language.translate("i18n:ui_demo_preview")
			props.OnActionHover = func(inside bool, anchor woxui.Rect) {
				c.setSettingsDemoHover(definition.demoKind, inside, anchor)
			}
		}
		props.OnTap = func() {
			callbacks.focus(index)
			callbacks.change(index, 1)
		}
	case "select", "selectAIModel":
		selectedLabel := fieldValue
		var selectedIcon woxImage
		for _, option := range value.Options {
			if option.Value == fieldValue {
				selectedLabel = c.language.translate(option.Label)
				selectedIcon = option.Icon
				break
			}
		}
		props.Value = selectedLabel
		if selectedIcon.ImageType != "" {
			props.SelectIcon = c.imageForSurface(selectedIcon, physicalImageSize(18, callbacks.imageScale), palette.Background)
		}
		props.OnChoiceTap = func(anchor woxui.Rect) { callbacks.openChoice(index, anchor) }
	case "hotkey":
		presentation := c.hotkeyRecordingFieldStatus("form-table-row", index)
		if presentation.Active {
			fieldValue = presentation.Value
		}
		props.HotkeyLabels = formatHotkeyLabels(fieldValue)
		props.Recording = presentation.Active
		props.RecordingStatus = presentation.Status
		props.RecordingError = presentation.Error
		props.Hold = strings.HasPrefix(strings.TrimSpace(fieldValue), "hold:")
		props.HoldPrefix = c.language.translate("i18n:ui_hotkey_hold_prefix")
		props.Placeholder = c.language.translate("i18n:ui_hotkey_click_to_set")
		if presentation.Active {
			props.Placeholder = c.language.translate("i18n:ui_hotkey_recording")
		}
		props.OnTap = func() {
			callbacks.focus(index)
			callbacks.recordKey(index)
		}
		props.OnFocusChange = func(focused bool) {
			if focused {
				callbacks.focus(index)
				callbacks.recordKey(index)
				return
			}
			if c.hotkeyRecordingFieldStatus("form-table-row", index).Active {
				c.stopHotkeyRecording()
			}
		}
	case "dirPath", "filePath":
		if callbacks.settingsLayout && value.Key == "App" {
			props.BrowseLabel = props.SelectLabel
			props.BrowseWidth = c.formTableButtonWidth(props.BrowseLabel, 98)
			props.Placeholder = c.language.translate("i18n:ui_manager_app_path")
		}
		props.OnBrowse = func() { callbacks.pickPath(index) }
	case "app":
		var app ignoredHotkeyApp
		_ = json.Unmarshal([]byte(fieldValue), &app)
		props.Value = app.Name
		if strings.TrimSpace(props.Value) == "" {
			props.Value = c.language.translate("i18n:ui_hotkey_ignore_apps_app_placeholder")
		}
		props.Detail = app.Path
		if strings.TrimSpace(props.Detail) == "" {
			props.Detail = app.Identity
		}
		props.Image = c.imageForSurface(app.Icon, physicalImageSize(24, callbacks.imageScale), palette.Background)
		props.SelectWidth = c.formTableButtonWidth(props.SelectLabel, 98)
		props.OnTap = func() {
			callbacks.focus(index)
			callbacks.pickApp(index)
		}
	case "woxImage":
		image, emoji := formTableRowImagePreview(fieldValue)
		if emoji != "" {
			props.ImageEmoji = emoji
		} else if image.ImageType != "" {
			props.Image = c.imageForSurface(image, 256, palette.Background)
		} else {
			placeholderTint := palette.TextSecondary
			placeholderTint.A = 140
			props.PlaceholderImage = c.imageForTint(settingControlIconSource("image"), &placeholderTint, physicalImageSize(28, callbacks.imageScale))
		}
		iconTint := palette.Text
		props.EmojiIcon = c.imageForTint(settingControlIconSource("emoji"), &iconTint, physicalImageSize(16, callbacks.imageScale))
		props.UploadIcon = c.imageForTint(settingControlIconSource("upload"), &iconTint, physicalImageSize(16, callbacks.imageScale))
		props.OnEmoji = func() { c.openFormTableEmojiPicker(index) }
		props.OnUpload = func() { c.pickFormTableRowImage(index) }
		props.URLLabel = c.language.translate("i18n:ui_image_editor_from_url")
		props.OnURL = func() { c.openFormTableFavicon(index) }
		if !formTableColumnRequiresValue(value.Validators) && strings.TrimSpace(fieldValue) != "" {
			clearLabel := c.language.translate("i18n:ui_image_editor_clear")
			props.ClearLabel = clearLabel
			props.OnClear = func() {
				c.setSettingChoiceTooltip(false, "", woxui.Rect{})
				c.clearFormTableRowImage(index)
			}
			props.OnClearHover = func(inside bool, anchor woxui.Rect) {
				c.setSettingChoiceTooltip(inside, clearLabel, anchor)
			}
		}
	case "label":
		props.Value = c.language.translate(value.Content)
	default:
		props.OnTap = func() { callbacks.focus(index) }
	}
	if callbacks.settingsLayout {
		return launcherview.SettingsFormField(props)
	}
	return launcherview.FormTableRowField(props)
}

// formTableButtonWidth preserves Flutter's intrinsic translated button width.
func (c *formTableController) formTableButtonWidth(label string, minimum float32) float32 {
	window := c.formTableNativeWindow()
	if window == nil {
		return minimum
	}
	metrics, err := window.MeasureText(label, woxui.TextStyle{Size: 13})
	if err != nil {
		return minimum
	}
	return max(minimum, metrics.Size.Width+40)
}

// formTableImageButtonWidth keeps translated labels readable without widening compact Chinese buttons.
func (c *formTableController) formTableImageButtonWidth(label string) float32 {
	window := c.formTableNativeWindow()
	if window == nil {
		return 98
	}
	metrics, err := window.MeasureText(label, woxui.TextStyle{Size: 12, Weight: woxui.FontWeightSemibold})
	if err != nil {
		return 98
	}
	return max(float32(98), metrics.Size.Width+42)
}

// formTableRowImagePreview separates directly rendered emoji from structured image sources.
func formTableRowImagePreview(value string) (woxImage, string) {
	value = strings.TrimSpace(value)
	if value == "" {
		return woxImage{}, ""
	}
	if !strings.HasPrefix(value, "{") {
		return woxImage{ImageType: "emoji", ImageData: value}, value
	}
	var image woxImage
	if json.Unmarshal([]byte(value), &image) != nil {
		return woxImage{}, value
	}
	if image.ImageType == "emoji" {
		return image, image.ImageData
	}
	return image, ""
}
