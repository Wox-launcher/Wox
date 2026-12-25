package launcher

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"
	"wox/common"
	"wox/util/diagnostic"

	woxcomponent "wox/ui/launcher/component"
	launcherview "wox/ui/launcher/view"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
	"wox/util"
)

type aiProviderInfo struct {
	Name        string
	Icon        woxImage
	DefaultHost string
}

// buildAISettingsPage converts core-backed table values into the pure settings view.
func (c *aiSettingsController) buildAISettingsPage(snapshot settingsSnapshot, width, height, imageScale float32) woxwidget.Widget {
	aiForm := snapshot.ai.Form
	props := launcherview.AISettingsProps{
		Width: width, Height: height, Theme: snapshot.palette,
		Title: c.language.translate("i18n:ui_ai"), Description: c.language.translate("i18n:ui_ai_description"),
	}
	if aiForm == nil {
		props.Error = c.language.translate("i18n:ui_ai_unavailable")
		return launcherview.AISettingsView(props)
	}
	props.Selected = -1
	if aiForm.active {
		props.Selected = aiForm.focused
	}
	callbacks := formFieldCallbacks{idPrefix: "ai-settings", imageScale: imageScale, focus: c.selectAISettingsTable, openTable: c.openAISettingsTable}
	contentWidth := launcherview.SettingsPageContentWidth(width)
	props.Tables = make([]launcherview.AISettingsTable, 0, len(aiForm.definitions))
	for index, definition := range aiForm.definitions {
		field := c.formTables.formTableFieldProps(*aiForm, callbacks, snapshot.palette, index, definition, contentWidth, 0)
		field.OperationLabel = c.language.translate("i18n:ui_actions")
		prepareAISettingsTable(&field)
		switch definition.Value.Key {
		case "AIProviders":
			field.Columns[0].Label = c.language.translate("i18n:ui_ai_model_selector_name")
			field.OnAdd = func() { c.addAISettingsTableRow(index) }
			c.addAIProviderTestActions(&field, aiForm.values[definition.Value.Key], snapshot.ai.ProviderTests, imageScale)
		case "AIBuiltinTools":
			field.ReadOnly = true
			field.OnAdd = nil
			c.addAIBuiltinToolSwitches(&field, aiForm.values[definition.Value.Key])
		case "AIMCPServers":
			if len(field.Rows) == 0 && !field.Invalid {
				field.Description = c.language.translate("i18n:ui_ai_mcp_empty")
			}
			field.OnAdd = func() { c.addAISettingsTableRow(index) }
			field.SecondaryLabel = c.language.translate("i18n:ui_ai_mcp_import_json")
			mcpIconColor := snapshot.palette.Text
			field.SecondaryIcon = c.imageForTint(settingControlIconSource("code"), &mcpIconColor, physicalImageSize(15, imageScale))
			field.OnSecondary = c.formTables.openAIMCPJSONImport
		case "AISkills":
			if len(field.Rows) > 0 {
				field.Description = ""
			}
			field.OnAdd = func() { c.addAISettingsTableRow(index) }
			field.HideEditAction = true
			field.HideCloneAction = true
			c.addAISkillTableActions(&field, aiForm.values[definition.Value.Key], imageScale)
		default:
			field.OnAdd = func() { c.addAISettingsTableRow(index) }
		}
		props.Tables = append(props.Tables, launcherview.AISettingsTable{
			Index: index, Field: field, Highlighted: snapshot.highlight == "built-in:"+definition.Value.Key,
		})
	}
	if snapshot.ai.ProvidersError != "" {
		props.Error = snapshot.ai.ProvidersError
	}
	return launcherview.AISettingsView(props)
}

// prepareAISettingsTable adjusts only display columns. Editor definitions and source row indices stay intact.
func prepareAISettingsTable(field *launcherview.FormTableFieldProps) {
	// Walk backwards so removing a display column keeps the remaining cell indices valid.
	for i := len(field.Columns) - 1; i >= 0; i-- {
		column := &field.Columns[i]
		switch column.Key {
		case "Host", "Description":
			column.Secondary = true
			for j := range field.Rows {
				cell := &field.Rows[j].Cells[i]
				// Keep the full description for the tooltip when the single-line label clips.
				if cell.SearchText != "" {
					cell.Text = strings.Join(strings.Fields(cell.SearchText), " ")
				}
			}
			continue
		case "Enabled":
			column.Centered = true
			column.Width = field.Theme.Scaled(column.Width)
			continue
		case "Alias":
			// Keep the alias column only when it distinguishes configured providers.
			if slices.ContainsFunc(field.Rows, func(row launcherview.FormTableRow) bool { return row.Cells[i].Text != "" }) {
				continue
			}
		case "Source":
			for j := range field.Rows {
				row := &field.Rows[j]
				name := &row.Cells[0]
				name.Tag = row.Cells[i].Text
				if name.SearchText != "" {
					name.Text = name.SearchText
				}
				row.HideDeleteAction = row.ReadOnly
			}
		default:
			continue
		}
		field.Columns = slices.Delete(field.Columns, i, i+1)
		for j := range field.Rows {
			row := &field.Rows[j]
			row.Cells = slices.Delete(row.Cells, i, i+1)
		}
	}
}

// addAIBuiltinToolSwitches replaces the Enabled column with an inline switch.
func (c *aiSettingsController) addAIBuiltinToolSwitches(field *launcherview.FormTableFieldProps, value string) {
	rows, err := decodeFormTableRows(value)
	if err != nil {
		return
	}
	enabledColumn := slices.IndexFunc(field.Columns, func(column launcherview.FormTableColumn) bool { return column.Key == "Enabled" })
	if enabledColumn < 0 {
		return
	}
	for viewIndex := range field.Rows {
		sourceIndex := field.Rows[viewIndex].Index
		if sourceIndex < 0 || sourceIndex >= len(rows) || enabledColumn >= len(field.Rows[viewIndex].Cells) {
			continue
		}
		name := strings.TrimSpace(fmt.Sprint(rows[sourceIndex]["Name"]))
		if name == "" {
			continue
		}
		enabled, _ := rows[sourceIndex]["Enabled"].(bool)
		toolName := name
		field.Rows[viewIndex].Cells[enabledColumn] = launcherview.FormTableCell{Child: woxcomponent.WoxSwitch(woxcomponent.SwitchProps{
			ID: fmt.Sprintf("ai-builtin-tool-%s", toolName), Label: toolName, Value: enabled, Theme: field.Theme,
			OnChange: func(next bool) { c.setAIBuiltinToolEnabled(toolName, next) },
		})}
	}
}

// setAIBuiltinToolEnabled persists the disable list without opening the table editor.
func (c *aiSettingsController) setAIBuiltinToolEnabled(name string, enabled bool) {
	name = strings.TrimSpace(name)
	if name == "" {
		return
	}
	disabled := append([]string(nil), c.generalSettings().Snapshot().Data.AIDisabledBuiltinTools...)
	next := make([]string, 0, len(disabled)+1)
	seen := map[string]bool{}
	for _, current := range disabled {
		current = strings.TrimSpace(current)
		if current == "" || current == name || seen[current] {
			continue
		}
		seen[current] = true
		next = append(next, current)
	}
	if !enabled && !seen[name] {
		next = append(next, name)
	}
	encoded, err := json.Marshal(next)
	if err != nil {
		return
	}
	catalog := c.generalSettings().Snapshot().Data.AIConfigurableBuiltinTools
	previousDisabled := append([]string(nil), c.generalSettings().Snapshot().Data.AIDisabledBuiltinTools...)
	if form := c.Form(); form != nil {
		form.values["AIBuiltinTools"] = builtinToolRowsJSON(catalog, next)
	}
	c.generalSettings().Update(func(d *settingsData) { d.AIDisabledBuiltinTools = next })
	c.settings.invalidateSettingsWindow()
	c.settings.runSave(c.lifecycleCtx, "save AI builtin tool enabled", func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		err := c.services.UpdateGeneralSetting(ctx, c.sessionID, "AIDisabledBuiltinTools", string(encoded))
		cancel()
		if err == nil {
			return
		}
		_ = c.runOnUI("restore AI builtin tool enabled", func() {
			c.generalSettings().Update(func(d *settingsData) { d.AIDisabledBuiltinTools = previousDisabled })
			if form := c.Form(); form != nil {
				form.values["AIBuiltinTools"] = builtinToolRowsJSON(catalog, previousDisabled)
			}
			c.settings.invalidateSettingsWindow()
		})
	})
}

// addAISkillTableActions adds Flutter's folder action after the standard delete action.
func (c *aiSettingsController) addAISkillTableActions(field *launcherview.FormTableFieldProps, value string, imageScale float32) {
	rows, err := decodeFormTableRows(value)
	if err != nil {
		return
	}
	iconTint := field.Theme.TextSecondary
	folderIcon := c.imageForTint(settingControlIconSource("folder-open"), &iconTint, physicalImageSize(16, imageScale))
	for viewIndex := range field.Rows {
		sourceIndex := field.Rows[viewIndex].Index
		if sourceIndex < 0 || sourceIndex >= len(rows) {
			continue
		}
		skillPath := strings.TrimSpace(fmt.Sprint(rows[sourceIndex]["Path"]))
		if skillPath == "" {
			continue
		}
		field.Rows[viewIndex].TrailingActions = append(field.Rows[viewIndex].TrailingActions, launcherview.FormTableRowAction{
			ID: "open-folder", Label: c.language.translate("i18n:plugin_file_open"), Icon: folderIcon,
			OnTap: func() { c.openAISkillPath(skillPath) },
		})
	}
}

// openAISkillPath delegates folder opening to the same cross-platform service used by Flutter.
func (c *aiSettingsController) openAISkillPath(path string) {
	path = strings.TrimSpace(path)
	if path == "" {
		return
	}
	util.Go(c.lifecycleCtx, "open AI skill path", func() {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		err := c.services.OpenPath(ctx, c.sessionID, path)
		cancel()
		if err != nil {
			util.GetLogger().Warn(c.lifecycleCtx, "open AI skill path failed: "+diagnostic.ErrorKind(err))
		}
	})
}

// newAISettingsForm maps the core settings arrays onto the shared portable table editor.
func newAISettingsForm(data settingsData) formFieldsState {
	installed := formTableColumnVisibleWhen{Key: "Name", Values: []string{"antigravity-cli", "claude-cli", "codex-cli", "opencode-cli", "grok-cli"}}
	api := installed
	api.Not = true
	openAI := formTableColumnVisibleWhen{Key: "Name", Values: []string{"openai"}}
	formats := []formOption{
		{Label: "i18n:ui_ai_format_auto", Value: string(common.AIProtocolAuto)},
		{Label: "i18n:ui_ai_format_responses", Value: string(common.AIProtocolResponses)},
		{Label: "i18n:ui_ai_format_chat", Value: string(common.AIProtocolChatCompletions)},
	}
	efforts := []formOption{{Label: "i18n:ui_ai_cli_effort_default", Value: ""}}
	for _, value := range []string{"none", "minimal", "low", "medium", "high", "xhigh", "max"} {
		efforts = append(efforts, formOption{Label: value, Value: value})
	}
	const nameWidth = 230
	definitions := []formDefinition{
		{
			Type: "table",
			Value: formDefinitionValue{
				Key: "AIProviders", Title: "i18n:ui_ai_model", SortColumnKey: "Name", InlineTable: true,
				Columns: []formTableColumn{
					{Key: "Name", Label: "i18n:ui_ai_providers_name", Tooltip: "i18n:ui_ai_providers_name_tooltip", Width: nameWidth, Type: "select", Filterable: true, Validators: []formValidator{{Type: "not_empty"}}},
					{Key: "Alias", Label: "i18n:ui_ai_providers_alias", Tooltip: "i18n:ui_ai_providers_alias_tooltip", Width: 120, Type: "text"},
					{Key: "Host", Label: "i18n:ui_ai_providers_host", Tooltip: "i18n:ui_ai_providers_host_tooltip", Width: 160, Type: "text", VisibleWhen: api},
					{Key: "APIFormat", Label: "i18n:ui_ai_format", Tooltip: "i18n:ui_ai_format_hint", Type: "select", HideInTable: true, VisibleWhen: openAI, SelectOptions: formats},
					{Key: "ApiKey", Label: "i18n:ui_ai_providers_api_key", Tooltip: "i18n:ui_ai_providers_api_key_tooltip", Type: "password", HideInTable: true, VisibleWhen: api},
					{Key: "TestModel", Label: "i18n:ui_ai_test_model", Tooltip: "i18n:ui_ai_test_model_hint", Type: "text", HideInTable: true, VisibleWhen: openAI, Transient: true},
					{Key: "Executable", Label: "i18n:ui_ai_cli_executable", Tooltip: "i18n:ui_ai_cli_executable_tooltip", Type: "text", HideInTable: true, VisibleWhen: installed},
					{Key: "ReasoningEffort", Label: "i18n:ui_ai_cli_effort", Tooltip: "i18n:ui_ai_cli_effort_tooltip", Type: "select", SelectOptions: efforts, HideInTable: true, VisibleWhen: installed},
				},
			},
		},
		{
			Type: "table",
			Value: formDefinitionValue{
				Key: "AIBuiltinTools", Title: "i18n:ui_ai_builtin_tools", Tooltip: "i18n:ui_ai_builtin_tools_tooltip", SortColumnKey: "Name", InlineTable: true,
				Columns: []formTableColumn{
					{Key: "Name", Label: "i18n:ui_ai_builtin_tool_name", Width: nameWidth, Type: "text", HideInUpdate: true},
					{Key: "Description", Label: "i18n:ui_ai_builtin_tool_description", Type: "text", HideInUpdate: true},
					{Key: "Enabled", Label: "i18n:ui_ai_builtin_tool_enabled", Width: 90, Type: "aiBuiltinToolEnabled", HideInUpdate: true},
				},
			},
		},
		{
			Type: "table",
			Value: formDefinitionValue{
				Key: "AIMCPServers", Title: "i18n:ui_ai_mcp_servers", Tooltip: "i18n:ui_ai_mcp_servers_tooltip", SortColumnKey: "Name", InlineTable: true,
				Columns: []formTableColumn{
					{Key: "Name", Label: "i18n:plugin_ai_chat_mcp_server_name", Tooltip: "i18n:plugin_ai_chat_mcp_server_name_tooltip", Width: nameWidth, Type: "text", Validators: []formValidator{{Type: "not_empty"}}},
					{Key: "Tools", Label: "i18n:plugin_ai_chat_mcp_server_tools", Tooltip: "i18n:plugin_ai_chat_mcp_server_tools_tooltip", Type: "aiMCPServerTools", HideInUpdate: true},
					{Key: "Disabled", Label: "i18n:plugin_ai_chat_mcp_server_disabled", Width: 80, Type: "checkbox"},
					{Key: "Type", Label: "i18n:plugin_ai_chat_mcp_server_type", HideInTable: true, Tooltip: "i18n:plugin_ai_chat_mcp_server_type_tooltip", Width: 80, Type: "select", SelectOptions: []formOption{{Label: "STDIO", Value: "stdio"}, {Label: "Streamable HTTP", Value: "streamable-http"}}, Validators: []formValidator{{Type: "not_empty"}}},
					{Key: "Command", Label: "i18n:plugin_ai_chat_mcp_server_command", HideInTable: true, Tooltip: "i18n:plugin_ai_chat_mcp_server_command_tooltip", Width: 100, Type: "text", VisibleWhen: formTableColumnVisibleWhen{Key: "Type", Values: []string{"stdio"}}},
					{Key: "Args", Label: "i18n:plugin_ai_chat_mcp_server_args", HideInTable: true, Tooltip: "i18n:plugin_ai_chat_mcp_server_args_tooltip", Width: 160, Type: "textList", TextMaxLines: 6, VisibleWhen: formTableColumnVisibleWhen{Key: "Type", Values: []string{"stdio"}}},
					{Key: "EnvironmentVariables", Label: "i18n:plugin_ai_chat_mcp_server_environment_variables", HideInTable: true, Tooltip: "i18n:plugin_ai_chat_mcp_server_environment_variables_tooltip", Width: 160, Type: "textList", TextMaxLines: 6, VisibleWhen: formTableColumnVisibleWhen{Key: "Type", Values: []string{"stdio"}}},
					{Key: "Url", Label: "i18n:plugin_ai_chat_mcp_server_url", HideInTable: true, Tooltip: "i18n:plugin_ai_chat_mcp_server_url_tooltip", Width: 120, Type: "text", TextMaxLines: 1, VisibleWhen: formTableColumnVisibleWhen{Key: "Type", Values: []string{"streamable-http"}}},
				},
			},
		},
		{
			Type: "table",
			Value: formDefinitionValue{
				Key: "AISkills", Title: "i18n:ui_ai_skills", Tooltip: "i18n:ui_ai_skills_tooltip", SortColumnKey: "Name", MaxHeight: 360, InlineTable: true,
				Columns: []formTableColumn{
					{Key: "Name", Label: "i18n:plugin_ai_chat_skill_name", Width: nameWidth, Type: "text", HideInUpdate: true},
					{Key: "Source", Label: "i18n:plugin_ai_chat_skill_type", Width: 100, Type: "aiSkillSource", HideInUpdate: true},
					{Key: "Description", Label: "i18n:plugin_ai_chat_skill_description", Type: "text", HideInUpdate: true},
					{Key: "SourceUrl", Label: "i18n:plugin_ai_chat_skill_source_url", Width: 200, Type: "text", HideInUpdate: true, HideInTable: true},
					{Key: "SourceName", Type: "text", HideInUpdate: true, HideInTable: true},
					{Key: "ManifestPath", Type: "text", HideInUpdate: true, HideInTable: true},
					{Key: "Enabled", Type: "checkbox", HideInUpdate: true, HideInTable: true},
					{Key: "Error", Type: "text", HideInUpdate: true, HideInTable: true},
					{Key: "Path", Label: "i18n:ui_ai_skill_add_path", Width: 400, Type: "dirPath", HideInTable: true, Validators: []formValidator{{Type: "not_empty"}}},
				},
			},
		},
	}
	values := map[string]string{
		"AIProviders":    settingsJSONArray(data.AIProviders),
		"AIBuiltinTools": builtinToolRowsJSON(data.AIConfigurableBuiltinTools, data.AIDisabledBuiltinTools),
		"AIMCPServers":   attachMCPServerToolNames(settingsJSONArray(data.AIMCPServers)),
		"AISkills":       settingsJSONArray(data.AISkills),
	}
	return newFormFieldsState(definitions, values, true)
}

func builtinToolRowsJSON(catalog []aiBuiltinToolInfo, disabled []string) string {
	disabledSet := map[string]bool{}
	for _, name := range disabled {
		disabledSet[name] = true
	}
	rows := make([]map[string]any, 0, len(catalog))
	for _, tool := range catalog {
		rows = append(rows, map[string]any{
			"Name":        tool.Name,
			"Description": tool.Description,
			"Enabled":     !disabledSet[tool.Name],
		})
	}
	encoded, err := json.Marshal(rows)
	if err != nil {
		return "[]"
	}
	return string(encoded)
}

func settingsJSONArray(value json.RawMessage) string {
	trimmed := strings.TrimSpace(string(value))
	if trimmed == "" || trimmed == "null" {
		return "[]"
	}
	return trimmed
}

// loadAIProviderCatalog hydrates provider choices without coupling the widget package to core types.
// After the fetch it refreshes the AI settings form dropdown and any open AIProviders row editor.
func (c *aiSettingsController) loadAIProviderCatalog() {
	c.ReloadProviders(context.Background(), c.services, c.sessionID, func(providers []aiProviderInfo) {
		if form := c.Form(); form != nil {
			applyAIProviderCatalogLocked(form, providers)
		}
		if state := c.formTables.settingsEditor; state != nil && state.target == c.Form() && state.definition.Value.Key == "AIProviders" {
			state.definition = state.target.definitions[state.fieldIndex]
			applyAIProviderOptionsToRowFormLocked(state.rowForm, state.definition)
			applyAIProviderDefaultHostLocked(state, false, providers)
		}
	})
}

// applyAIProviderCatalogLocked merges live provider names with configured names that core may no longer advertise.
func applyAIProviderCatalogLocked(fields *formFieldsState, providers []aiProviderInfo) {
	if fields == nil {
		return
	}
	options := make([]formOption, 0, len(providers))
	seen := make(map[string]bool, len(providers))
	for _, provider := range providers {
		name := strings.TrimSpace(provider.Name)
		if name == "" || seen[name] {
			continue
		}
		seen[name] = true
		options = append(options, formOption{Label: name, Value: name, Icon: provider.Icon, Group: aiProviderOptionGroup(name)})
	}
	if rows, err := decodeFormTableRows(fields.values["AIProviders"]); err == nil {
		for _, row := range rows {
			name := strings.TrimSpace(fmt.Sprint(row["Name"]))
			if name != "" && !seen[name] {
				seen[name] = true
				options = append(options, formOption{Label: name, Value: name, Group: aiProviderOptionGroup(name)})
			}
		}
	}
	for index := range options {
		if label := aiProviderDisplayNames[common.ProviderName(options[index].Value)]; label != "" {
			options[index].Label = label
		}
		if common.ProviderName(options[index].Value).IsInstalledCLI() {
			options[index].GroupTooltip = "i18n:ui_ai_providers_group_cli_tooltip"
		}
	}
	sortAIProviderOptions(options)
	for definitionIndex := range fields.definitions {
		definition := &fields.definitions[definitionIndex]
		if definition.Type != "table" || definition.Value.Key != "AIProviders" {
			continue
		}
		for columnIndex := range definition.Value.Columns {
			column := &definition.Value.Columns[columnIndex]
			if column.Key == "Name" {
				column.SelectOptions = append([]formOption(nil), options...)
			}
		}
	}
}

// Provider identifiers remain stable in saved settings and provider lookups.
var aiProviderDisplayNames = map[common.ProviderName]string{
	"antigravity-cli":           "Antigravity CLI",
	"claude-cli":                "Claude Code",
	"codex-cli":                 "Codex CLI",
	"deepseek":                  "DeepSeek",
	"google":                    "Google",
	"grok-cli":                  "Grok CLI",
	"groq":                      "Groq",
	common.ProviderNameLMStudio: "LM Studio",
	"magpie":                    "Magpie",
	"minimax":                   "MiniMax",
	"ollama":                    "Ollama",
	"ollama cloud":              "Ollama Cloud",
	"openai":                    "OpenAI",
	"opencode-cli":              "OpenCode",
	"openrouter":                "OpenRouter",
	"siliconflow":               "SiliconFlow",
}

// aiProviderOptionGroup classifies a provider as an API host or a locally installed CLI.
func aiProviderOptionGroup(name string) string {
	if common.ProviderName(name).IsInstalledCLI() {
		return "i18n:ui_ai_providers_group_cli"
	}
	return "i18n:ui_ai_providers_group_api"
}

// sortAIProviderOptions keeps API providers first, then installed CLIs, each group alphabetical.
func sortAIProviderOptions(options []formOption) {
	sort.SliceStable(options, func(i, j int) bool {
		iCLI := common.ProviderName(options[i].Value).IsInstalledCLI()
		jCLI := common.ProviderName(options[j].Value).IsInstalledCLI()
		if iCLI != jCLI {
			return !iCLI
		}
		return strings.ToLower(options[i].Label) < strings.ToLower(options[j].Label)
	})
}

// applyAIProviderOptionsToRowFormLocked refreshes a row editor that opened before the provider request completed.
func applyAIProviderOptionsToRowFormLocked(fields *formFieldsState, definition formDefinition) {
	if fields == nil {
		return
	}
	var options []formOption
	for _, column := range definition.Value.Columns {
		if column.Key == "Name" {
			options = column.SelectOptions
			break
		}
	}
	for index := range fields.definitions {
		if fields.definitions[index].Value.Key == "Name" {
			fields.definitions[index].Value.Options = append([]formOption(nil), options...)
		}
	}
}

// applyAIProviderDefaultHostLocked mirrors the provider-to-default-host mapping used by the UI settings form.
func applyAIProviderDefaultHostLocked(state *formTableEditorState, overwrite bool, providers []aiProviderInfo) {
	if state == nil || state.definition.Value.Key != "AIProviders" || state.rowForm == nil {
		return
	}
	if state.rowForm.values["Name"] != "openai" {
		state.rowForm.values["APIFormat"] = ""
		state.rowForm.values["TestModel"] = ""
	}
	if common.ProviderName(state.rowForm.values["Name"]).IsInstalledCLI() {
		state.rowForm.values["Host"] = ""
		state.rowForm.values["ApiKey"] = ""
		return
	}
	if !overwrite && strings.TrimSpace(state.rowForm.values["Host"]) != "" {
		return
	}
	name := state.rowForm.values["Name"]
	for _, provider := range providers {
		if provider.Name == name {
			state.rowForm.values["Host"] = provider.DefaultHost
			return
		}
	}
}

// onAISettingsKey keeps table selection portable while the modal editor owns row-level input.
func (c *aiSettingsController) onAISettingsKey(event woxui.KeyEvent) bool {
	active := c.settings.open && c.settings.tab == "ai" && c.Form() != nil && c.formTables.settingsEditor == nil
	if !active {
		return false
	}
	switch event.Key {
	case woxui.KeyArrowUp:
		c.moveAISettingsTable(-1)
	case woxui.KeyArrowDown:
		c.moveAISettingsTable(1)
	case woxui.KeyEnter, woxui.KeySpace, woxui.KeyArrowRight:
		c.openSelectedAISettingsTable()
	default:
		return false
	}
	return true
}

// selectAISettingsTable moves keyboard focus between the AI table cards.
func (c *aiSettingsController) selectAISettingsTable(index int) {
	if form := c.Form(); form != nil && index >= 0 && index < len(form.definitions) {
		c.settings.row = index
		setFormFieldsFocusLocked(form, index)
	}
	c.settings.invalidateSettingsWindow()
}

// moveAISettingsTable wraps table-card selection without entering the modal editor.
func (c *aiSettingsController) moveAISettingsTable(delta int) {
	if form := c.Form(); form != nil && len(form.definitions) > 0 {
		c.settings.row = (c.settings.row + delta + len(form.definitions)) % len(form.definitions)
		setFormFieldsFocusLocked(form, c.settings.row)
	}
	c.settings.invalidateSettingsWindow()
}

func (c *aiSettingsController) openSelectedAISettingsTable() {
	index := c.settings.row
	c.openAISettingsTable(index)
}

// openAISettingsTable opens a settings-owned target in the same modal table editor used by plugin forms.
func (c *aiSettingsController) openAISettingsTable(index int) {
	form := c.Form()
	if c.settings.open && c.settings.tab == "ai" && form != nil {
		c.settings.row = index
		c.formTables.openFormTableLocked(form, index)
	}
	c.formTables.finishOpeningFormTable()
}

// addAISettingsTableRow opens the shared editor directly at its create flow. The
// skills table uses Flutter's tabbed add dialog instead of the generic row editor.
func (c *aiSettingsController) addAISettingsTableRow(index int) {
	form := c.Form()
	if form == nil || index < 0 || index >= len(form.definitions) {
		return
	}
	key := form.definitions[index].Value.Key
	if key == "AIBuiltinTools" {
		return
	}
	c.openAISettingsTable(index)
	if key == "AISkills" {
		c.formTables.openFormTableSkillAdd()
		return
	}
	c.formTables.beginAddFormTableRowDirect()
}

// openAISettingsTableRow carries the inline row selection into the shared table editor.
func (c *aiSettingsController) openAISettingsTableRow(tableIndex, rowIndex int) {
	form := c.Form()
	if c.settings.open && c.settings.tab == "ai" && form != nil {
		c.settings.row = tableIndex
		c.formTables.openFormTableLocked(form, tableIndex)
		c.formTables.selectFormTableRow(rowIndex)
	}
	c.formTables.finishOpeningFormTable()
	if tableIndex < 0 || form == nil || tableIndex >= len(form.definitions) {
		return
	}
	if key := form.definitions[tableIndex].Value.Key; key != "AISkills" && key != "AIBuiltinTools" {
		c.formTables.beginEditFormTableRowDirect()
	}
}

// validateAISettingsTableRow enforces the transport-specific requirements that the generic schema cannot express.
func validateAISettingsTableRow(definition formDefinition, fields *formFieldsState) map[string]string {
	switch definition.Value.Key {
	case "AIProviders":
		if !common.ProviderName(fields.values["Name"]).IsInstalledCLI() && fields.values["Name"] != "ollama" && fields.values["Name"] != "magpie" && common.ProviderName(fields.values["Name"]) != common.ProviderNameLMStudio && strings.TrimSpace(fields.values["ApiKey"]) == "" {
			return map[string]string{"ApiKey": "API key is required for this provider."}
		}
	case "AIMCPServers":
		switch fields.values["Type"] {
		case "stdio":
			if strings.TrimSpace(fields.values["Command"]) == "" {
				return map[string]string{"Command": "Command is required for a STDIO server."}
			}
		case "streamable-http":
			if strings.TrimSpace(fields.values["Url"]) == "" {
				return map[string]string{"Url": "URL is required for a Streamable HTTP server."}
			}
		}
	}
	return nil
}

// refreshAIMCPServerToolsLocked copies discovered MCP tool names onto the settings table.
func (c *aiSettingsController) refreshAIMCPServerToolsLocked() {
	form := c.Form()
	if form == nil {
		return
	}
	form.values["AIMCPServers"] = attachMCPServerToolNames(form.values["AIMCPServers"])
	if state := c.formTables.settingsEditor; state != nil && state.target == form && state.definition.Value.Key == "AIMCPServers" {
		if rows, err := decodeFormTableRows(form.values["AIMCPServers"]); err == nil {
			overlayMCPServerToolNames(rows)
			state.rows = rows
		}
	}
	c.settings.invalidateSettingsWindow()
}

// applyAISettingsRawLocked keeps the settings snapshot and dependent chat catalogs coherent after a save.
func (c *aiSettingsController) applyAISettingsRawLocked(key, value string) {
	raw := json.RawMessage(append([]byte(nil), value...))
	switch key {
	case "AIProviders":
		c.providerTests = nil
		c.providerTestHover = nil
		c.generalSettings().Update(func(d *settingsData) { d.AIProviders = raw })
		c.ResetModels()
	case "AIMCPServers":
		c.generalSettings().Update(func(d *settingsData) { d.AIMCPServers = raw })
		if form := c.Form(); form != nil {
			form.values["AIMCPServers"] = attachMCPServerToolNames(value)
		}
	case "AIDisabledBuiltinTools":
		var names []string
		if json.Unmarshal([]byte(value), &names) == nil {
			c.generalSettings().Update(func(d *settingsData) { d.AIDisabledBuiltinTools = names })
			if form := c.Form(); form != nil {
				form.values["AIBuiltinTools"] = builtinToolRowsJSON(c.generalSettings().Snapshot().Data.AIConfigurableBuiltinTools, names)
			}
		}
	case "AISkills":
		c.generalSettings().Update(func(d *settingsData) { d.AISkills = raw })
		c.ResetSkills()
	}
}

// formTableSkillRowReadOnly protects only built-in skills from removal.
// User-discovered skills are deletable, matching the Flutter skills table which
// allows deleting any row; the blanket ReadOnly flag set by skill discovery is
// not a local removal restriction.
func formTableSkillRowReadOnly(definition formDefinition, row map[string]any) bool {
	if definition.Value.Key != "AISkills" {
		return false
	}
	builtin, _ := row["Builtin"].(bool)
	return builtin
}
