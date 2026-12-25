package launcher

import (
	"context"
	"strings"
	"testing"

	"wox/ai"
	"wox/common"
	"wox/setting"
	"wox/setting/definition"
	woxcomponent "wox/ui/launcher/component"
	launcherview "wox/ui/launcher/view"
	woxui "wox/ui/runtime"
)

func TestAISettingsTableDefinitions(t *testing.T) {
	form := newAISettingsForm(settingsData{})
	if len(form.definitions) != 4 {
		t.Fatalf("AI table count = %d, want 4", len(form.definitions))
	}

	providers := form.definitions[0].Value
	if !providers.InlineTable || providers.SortColumnKey != "Name" {
		t.Fatalf("provider table options = inline %v, sort %q; want inline and Name", providers.InlineTable, providers.SortColumnKey)
	}
	assertFormTableColumnWidths(t, providers.Columns[:5], []int{230, 120, 160, 0, 0})
	if format := providers.Columns[3]; format.Key != "APIFormat" || !format.HideInTable || len(format.SelectOptions) != 3 {
		t.Fatalf("unexpected API format field %+v", format)
	}
	if providers.Columns[4].Key != "ApiKey" || providers.Columns[4].Type != "password" || !providers.Columns[4].HideInTable {
		t.Fatalf("provider API key column should stay hidden in the table, got %+v", providers.Columns[4])
	}
	if shown := bindTestApp(&App{}).formTables.formTableDisplayValue(providers.Columns[4], map[string]any{"ApiKey": "secret"}); shown != "••••••" {
		t.Fatalf("provider API key display = %q, want masked text", shown)
	}
	if providers.Columns[0].Key != "Name" || !providers.Columns[0].Filterable {
		t.Fatalf("provider name column should be a filterable select, got %+v", providers.Columns[0])
	}

	builtin := form.definitions[1].Value
	if !builtin.InlineTable || builtin.Key != "AIBuiltinTools" || builtin.SortColumnKey != "Name" {
		t.Fatalf("builtin tools table = key %q inline %v sort %q", builtin.Key, builtin.InlineTable, builtin.SortColumnKey)
	}
	assertFormTableColumnWidths(t, builtin.Columns, []int{230, 0, 90})

	mcp := form.definitions[2].Value
	if !mcp.InlineTable || mcp.SortColumnKey != "Name" {
		t.Fatalf("MCP table options = inline %v, sort %q; want inline and Name", mcp.InlineTable, mcp.SortColumnKey)
	}
	assertFormTableColumnWidths(t, mcp.Columns, []int{230, 0, 80, 80, 100, 160, 160, 120})
	if mcp.Columns[5].Key != "Args" || mcp.Columns[5].Type != "textList" {
		t.Fatalf("MCP args column = %+v", mcp.Columns[5])
	}
	if mcp.Columns[7].Key != "Url" || mcp.Columns[7].TextMaxLines != 1 {
		t.Fatalf("MCP url column = %+v", mcp.Columns[7])
	}
	for _, index := range []int{3, 4, 5, 6, 7} {
		if !mcp.Columns[index].HideInTable {
			t.Fatalf("MCP column %s should stay hidden in the table", mcp.Columns[index].Key)
		}
	}
	assertFormTableColumnVisibleWhen(t, mcp.Columns[4], "Type", "stdio")
	assertFormTableColumnVisibleWhen(t, mcp.Columns[5], "Type", "stdio")
	assertFormTableColumnVisibleWhen(t, mcp.Columns[6], "Type", "stdio")
	assertFormTableColumnVisibleWhen(t, mcp.Columns[7], "Type", "streamable-http")

	skills := form.definitions[3].Value
	if !skills.InlineTable || skills.SortColumnKey != "Name" || skills.MaxHeight != 360 {
		t.Fatalf("skills table options = inline %v, sort %q, max height %d; want inline, Name, 360", skills.InlineTable, skills.SortColumnKey, skills.MaxHeight)
	}
	assertFormTableColumnWidths(t, skills.Columns[:3], []int{230, 100, 0})
}

// TestAISettingsTablePresentation exercises the actual sorted rows and their original editor indices.
func TestAISettingsTablePresentation(t *testing.T) {
	app := bindTestApp(&App{})
	app.formTables.imageForTint = func(woxImage, *woxui.Color, int) *woxui.Image { return nil }
	form := newAISettingsForm(settingsData{})
	applyAIProviderCatalogLocked(&form, []aiProviderInfo{{Name: "openai"}, {Name: "deepseek"}})
	table := func(index int, raw string) launcherview.FormTableFieldProps {
		definition := form.definitions[index]
		form.values[definition.Value.Key] = raw
		field := app.formTables.formTableFieldProps(snapshotFormFieldsLocked(&form), formFieldCallbacks{idPrefix: "ai-settings", imageScale: 1}, woxcomponent.ControlTheme{}, index, definition, 876, 0)
		prepareAISettingsTable(&field)
		return field
	}

	providers := table(0, `[{"Name":"openai","Host":"https://example.org"},{"Name":"deepseek","Alias":""}]`)
	if len(providers.Columns) != 2 || providers.Columns[1].Key != "Host" || !providers.Columns[1].Secondary {
		t.Fatalf("unexpected provider columns without aliases: %+v", providers.Columns)
	}
	if row := providers.Rows[1]; row.Index != 0 || row.Cells[0].Text != "OpenAI" || row.Cells[1].Text != "https://example.org" {
		t.Fatalf("provider lost its source index or host: %+v", row)
	}
	providers = table(0, `[{"Name":"openai","Alias":"Work"},{"Name":"deepseek"}]`)
	if len(providers.Columns) != 3 || providers.Columns[1].Key != "Alias" || providers.Rows[1].Cells[1].Text != "Work" {
		t.Fatal("a configured alias must keep the column for all providers")
	}

	tools := table(1, `[{"Name":"read","Description":"Read a file","Enabled":true}]`)
	if len(tools.Columns) != 3 || !tools.Columns[2].Centered || !tools.Columns[1].Secondary || tools.Rows[0].Cells[1].Text != "Read a file" {
		t.Fatal("tools must retain their description and centered switch column")
	}
	mcp := table(2, `[{"Name":"docs","Tools":[],"Disabled":true}]`)
	if mcp.Rows[0].Cells[1].Text != "0" || mcp.Rows[0].Status == "" {
		t.Fatal("MCP tool count should be numeric under its translated heading and preserve disabled status")
	}

	description := strings.Repeat("long description ", 10) + "end"
	skills := table(3, `[{"Name":"local","Source":"local"},{"Name":"builtin","Source":"builtin","Builtin":true,"Description":"`+description+`"}]`)
	if len(skills.Columns) != 2 || skills.Columns[1].Key != "Description" || skills.Rows[0].Cells[1].Text != description {
		t.Fatal("skill description must retain the full text for hover")
	}
	builtin, local := skills.Rows[0], skills.Rows[1]
	if builtin.Cells[0].Tag != app.language.translate("i18n:ui_ai_skill_type_builtin") || builtin.Status != "" || !builtin.HideDeleteAction {
		t.Fatalf("unexpected built-in skill presentation: %+v", builtin)
	}
	if local.Cells[0].Tag != app.language.translate("i18n:ui_ai_skill_type_local") || local.HideDeleteAction || local.Index != 0 {
		t.Fatalf("local skill must retain its delete action and source index: %+v", local)
	}
}

// TestInstalledAIProviderFields checks transport switching, credential validation, and persistence.
func TestInstalledAIProviderFields(t *testing.T) {
	definition := newAISettingsForm(settingsData{}).definitions[0]
	for _, name := range []string{"antigravity-cli", "claude-cli", "codex-cli", "opencode-cli", "grok-cli"} {
		fields, _ := formTableRowFields(definition, map[string]any{"Name": name, "Executable": "C:/tools/agent.exe", "ReasoningEffort": "high"})
		assertFormFieldKeys(t, fields, []string{"Name", "Alias", "Executable", "ReasoningEffort"})
		if errors := validateAISettingsTableRow(definition, &fields); len(errors) != 0 {
			t.Fatalf("%s requires API credentials: %v", name, errors)
		}
		row := formTableRowFromFields(definition, &fields, nil)
		if row["Executable"] != "C:/tools/agent.exe" || row["ReasoningEffort"] != "high" {
			t.Fatalf("CLI fields lost: %+v", row)
		}
		fields.values["Name"] = "openai"
		state := &formTableEditorState{definition: definition, rowForm: &fields}
		applyFormTableRowVisibleFieldsLocked(state)
		assertFormFieldKeys(t, *state.rowForm, []string{"Name", "Alias", "Host", "APIFormat", "ApiKey", "TestModel"})
		if state.rowForm.values["APIFormat"] != "" {
			t.Fatal("old configurations must use Auto")
		}
		state.rowForm.values["APIFormat"] = "responses"
		state.rowForm.values["TestModel"] = "test-only"
		row = formTableRowFromFields(definition, state.rowForm, nil)
		if _, leaked := row["TestModel"]; leaked || row["APIFormat"] != "responses" {
			t.Fatalf("unexpected connection settings: %v", row)
		}
		if field := formFieldByKey(*state.rowForm, "ApiKey"); field.Type != "password" {
			t.Fatalf("API key field type = %q, want password", field.Type)
		}
		if len(validateAISettingsTableRow(definition, state.rowForm)) == 0 {
			t.Fatal("OpenAI must still require an API key")
		}
		state.rowForm.values["ApiKey"] = "secret"
		if row := formTableRowFromFields(definition, state.rowForm, nil); row["ApiKey"] != "secret" {
			t.Fatalf("API key was not saved: %+v", row)
		}
	}
}

func TestLMStudioProviderAllowsOptionalAPIKey(t *testing.T) {
	definition := newAISettingsForm(settingsData{}).definitions[0]
	fields, _ := formTableRowFields(definition, map[string]any{"Name": string(common.ProviderNameLMStudio)})
	if errors := validateAISettingsTableRow(definition, &fields); len(errors) != 0 {
		t.Fatalf("LM Studio should accept an empty API key: %v", errors)
	}
	fields.values["ApiKey"] = "secret"
	if row := formTableRowFromFields(definition, &fields, nil); row["ApiKey"] != "secret" {
		t.Fatalf("LM Studio API key was not saved: %+v", row)
	}
}

func TestBuiltinSkillViewRowIsReadOnly(t *testing.T) {
	definition := newAISettingsForm(settingsData{}).definitions[3]
	rows := bindTestApp(&App{}).formTables.formTableViewRows(definition, nil, []map[string]any{
		{"Name": "wox-plugin-creator", "Builtin": true},
		{"Name": "user-skill"},
	}, woxcomponent.ControlTheme{}, 1)
	if len(rows) != 2 || !rows[1].ReadOnly || rows[0].ReadOnly {
		t.Fatalf("skill view rows = %+v, want only the built-in row read-only", rows)
	}
}

func TestBuiltinToolRowsJSONUsesDisableList(t *testing.T) {
	raw := builtinToolRowsJSON([]aiBuiltinToolInfo{
		{Name: "read", Description: "Read a file"},
		{Name: "bash", Description: "Run a command"},
	}, []string{"bash"})
	rows, err := decodeFormTableRows(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 {
		t.Fatalf("row count = %d, want 2", len(rows))
	}
	if rows[0]["Name"] != "read" || rows[0]["Enabled"] != true {
		t.Fatalf("read row = %#v", rows[0])
	}
	if rows[1]["Name"] != "bash" || rows[1]["Enabled"] != false {
		t.Fatalf("bash row = %#v", rows[1])
	}
}

func TestMCPServerRowFieldsFollowTransportType(t *testing.T) {
	definition := newAISettingsForm(settingsData{}).definitions[2]
	stdio, _ := formTableRowFields(definition, map[string]any{"Type": "stdio", "Command": "uvx", "Args": []string{"duckduckgo-mcp-server"}})
	assertFormFieldKeys(t, stdio, []string{"Name", "Disabled", "Type", "Command", "Args", "EnvironmentVariables"})
	if stdio.values["Command"] != "uvx" || stdio.values["Args"] != "duckduckgo-mcp-server" {
		t.Fatalf("stdio values = %#v", stdio.values)
	}

	http, _ := formTableRowFields(definition, map[string]any{"Type": "streamable-http", "Url": "https://example.com/mcp"})
	assertFormFieldKeys(t, http, []string{"Name", "Disabled", "Type", "Url"})
	if http.values["Url"] != "https://example.com/mcp" {
		t.Fatalf("http url = %q", http.values["Url"])
	}
	if field := formFieldByKey(http, "Url"); field.Value.MaxLines != 1 {
		t.Fatalf("http url max lines = %d, want 1", field.Value.MaxLines)
	}
}

func TestMCPServerRowFieldsKeepHiddenValuesWhenTypeChanges(t *testing.T) {
	definition := newAISettingsForm(settingsData{}).definitions[2]
	fields, _ := formTableRowFields(definition, map[string]any{
		"Name": "ddg-search", "Type": "stdio", "Command": "uvx", "Args": []string{"duckduckgo-mcp-server"},
	})
	state := &formTableEditorState{definition: definition, rowForm: &fields}
	fields.values["Type"] = "streamable-http"
	applyFormTableRowVisibleFieldsLocked(state)
	assertFormFieldKeys(t, *state.rowForm, []string{"Name", "Disabled", "Type", "Url"})
	if state.rowForm.values["Command"] != "uvx" || state.rowForm.values["Args"] != "duckduckgo-mcp-server" {
		t.Fatalf("hidden stdio values should stay, got %#v", state.rowForm.values)
	}

	state.rowForm.values["Type"] = "stdio"
	applyFormTableRowVisibleFieldsLocked(state)
	assertFormFieldKeys(t, *state.rowForm, []string{"Name", "Disabled", "Type", "Command", "Args", "EnvironmentVariables"})
	if field := formFieldByKey(*state.rowForm, "Command"); field.Type != "textbox" || field.Value.MaxLines != 1 {
		t.Fatalf("stdio command field = %+v", field)
	}
}

func assertFormTableColumnVisibleWhen(t *testing.T, column formTableColumn, key, value string) {
	t.Helper()
	if column.VisibleWhen.Key != key || len(column.VisibleWhen.Values) != 1 || column.VisibleWhen.Values[0] != value {
		t.Fatalf("column %s visible when = %+v, want %s=%s", column.Key, column.VisibleWhen, key, value)
	}
}

func assertFormFieldKeys(t *testing.T, fields formFieldsState, want []string) {
	t.Helper()
	got := make([]string, 0, len(fields.definitions))
	for _, definition := range fields.definitions {
		got = append(got, definition.Value.Key)
	}
	if len(got) != len(want) {
		t.Fatalf("field keys = %v, want %v", got, want)
	}
	for index, key := range want {
		if got[index] != key {
			t.Fatalf("field keys = %v, want %v", got, want)
		}
	}
}

func formFieldByKey(fields formFieldsState, key string) formDefinition {
	for _, definition := range fields.definitions {
		if definition.Value.Key == key {
			return definition
		}
	}
	return formDefinition{}
}

func assertFormTableColumnWidths(t *testing.T, columns []formTableColumn, want []int) {
	t.Helper()
	if len(columns) != len(want) {
		t.Fatalf("column count = %d, want %d", len(columns), len(want))
	}
	for index, width := range want {
		if columns[index].Width != width {
			t.Fatalf("column %d width = %d, want %d", index, columns[index].Width, width)
		}
	}
}

// TestApplyAIProviderCatalogLockedCarriesIcons guards the Flutter contract that the AI
// provider name dropdown shows each provider icon next to its label.
func TestApplyAIProviderCatalogLockedCarriesIcons(t *testing.T) {
	form := newAISettingsForm(settingsData{})
	providers := []aiProviderInfo{
		{Name: "openai", Icon: woxImage{ImageType: "url", ImageData: "https://example.com/openai.svg"}, DefaultHost: "https://api.openai.com"},
		{Name: "ollama", DefaultHost: "http://localhost:11434"},
	}
	applyAIProviderCatalogLocked(&form, providers)

	var options []formOption
	for _, column := range form.definitions[0].Value.Columns {
		if column.Key == "Name" {
			options = column.SelectOptions
		}
	}
	if len(options) != 2 {
		t.Fatalf("provider options = %d, want 2", len(options))
	}
	byValue := map[string]formOption{}
	for _, option := range options {
		byValue[option.Value] = option
	}
	openai := byValue["openai"]
	if openai.Label != "OpenAI" {
		t.Fatalf("provider label = %q, want OpenAI for the openai identifier", openai.Label)
	}
	if openai.Icon.ImageType != "url" || openai.Icon.ImageData != "https://example.com/openai.svg" {
		t.Fatalf("openai option icon not carried: %+v", openai)
	}
	if openai.Group != "i18n:ui_ai_providers_group_api" {
		t.Fatalf("openai group = %q, want API", openai.Group)
	}
	if options[1].Value != "openai" || options[0].Value != "ollama" {
		t.Fatalf("API providers should sort alphabetically, got %q then %q", options[0].Value, options[1].Value)
	}
	if byValue["ollama"].Icon.ImageType != "" {
		t.Fatalf("ollama option should have an empty icon: %+v", byValue["ollama"])
	}
}

func TestApplyAIProviderCatalogLockedGroupsCLIAfterAPI(t *testing.T) {
	form := newAISettingsForm(settingsData{})
	applyAIProviderCatalogLocked(&form, []aiProviderInfo{
		{Name: "codex-cli"},
		{Name: "openai"},
		{Name: "claude-cli"},
		{Name: "groq"},
	})
	var options []formOption
	for _, column := range form.definitions[0].Value.Columns {
		if column.Key == "Name" {
			options = column.SelectOptions
		}
	}
	got := make([]string, len(options))
	for index, option := range options {
		got[index] = option.Value
		if common.ProviderName(option.Value).IsInstalledCLI() && option.GroupTooltip != "i18n:ui_ai_providers_group_cli_tooltip" {
			t.Fatalf("CLI option %s missing group explanation", option.Value)
		}
		if option.Group == "" {
			t.Fatalf("option %s missing group", option.Value)
		}
	}
	want := []string{"groq", "openai", "claude-cli", "codex-cli"}
	if len(got) != len(want) {
		t.Fatalf("provider options = %v, want %v", got, want)
	}
	for index, name := range want {
		if got[index] != name {
			t.Fatalf("provider options = %v, want %v", got, want)
		}
	}
	if options[0].Group != "i18n:ui_ai_providers_group_api" || options[2].Group != "i18n:ui_ai_providers_group_cli" {
		t.Fatalf("groups = %q / %q, want API then Installed CLI", options[0].Group, options[2].Group)
	}
}

// TestFromCoreSelectOptionsCarriesIcons keeps plugin select options on the same
// icon contract as the built-in AI provider dropdown.
func TestFromCoreSelectOptionsCarriesIcons(t *testing.T) {
	converted := fromCoreSelectOptions([]definition.PluginSettingValueSelectOption{
		{Label: "OpenAI", Value: "openai", Icon: common.WoxImage{ImageType: "url", ImageData: "https://example.com/openai.svg"}},
		{Label: "Local", Value: "local"},
	})
	if len(converted) != 2 {
		t.Fatalf("converted options = %d, want 2", len(converted))
	}
	if converted[0].Icon.ImageType != "url" || converted[0].Icon.ImageData != "https://example.com/openai.svg" {
		t.Fatalf("first option icon not carried: %+v", converted[0])
	}
	if converted[1].Icon.ImageType != "" {
		t.Fatalf("second option should have an empty icon: %+v", converted[1])
	}
}

func TestAIProviderIconsDeclareWoxThemeIconColor(t *testing.T) {
	ctx := context.Background()
	themeFollowers := []struct {
		name string
		icon common.WoxImage
	}{
		{"openai", ai.NewOpenAIClient(ctx, setting.AIProvider{Name: "openai"}).GetIcon()},
		{"antigravity-cli", ai.NewAntigravityCLIClient(ctx, setting.AIProvider{Name: "antigravity-cli"}).GetIcon()},
		{"claude-cli", ai.NewClaudeCodeCLIClient(ctx, setting.AIProvider{Name: "claude-cli"}).GetIcon()},
		{"codex-cli", ai.NewCodexCLIClient(ctx, setting.AIProvider{Name: "codex-cli"}).GetIcon()},
		{"grok-cli", ai.NewGrokCLIClient(ctx, setting.AIProvider{Name: "grok-cli"}).GetIcon()},
		{"opencode-cli", ai.NewOpenCodeCLIClient(ctx, setting.AIProvider{Name: "opencode-cli"}).GetIcon()},
		{"groq", ai.NewGroqProvider(ctx, setting.AIProvider{Name: "groq"}).GetIcon()},
		{"ollama", ai.NewOllamaProvider(ctx, setting.AIProvider{Name: "ollama"}).GetIcon()},
		{"openrouter", ai.NewOpenRouterProvider(ctx, setting.AIProvider{Name: "openrouter"}).GetIcon()},
	}
	for _, provider := range themeFollowers {
		if !strings.Contains(provider.icon.ImageData, `fill="var(--wox-theme-icon-color)"`) {
			t.Fatalf("%s should declare var(--wox-theme-icon-color)", provider.name)
		}
	}

	brandIcons := []struct {
		name string
		icon common.WoxImage
	}{
		{"google", ai.NewGoogleProvider(ctx, setting.AIProvider{Name: "google"}).GetIcon()},
		{"deepseek", ai.NewDeepSeekProvider(ctx, setting.AIProvider{Name: "deepseek"}).GetIcon()},
		{"minimax", ai.NewMiniMaxProvider(ctx, setting.AIProvider{Name: "minimax"}).GetIcon()},
		{"siliconflow", ai.NewSiliconFlowProvider(ctx, setting.AIProvider{Name: "siliconflow"}).GetIcon()},
	}
	for _, provider := range brandIcons {
		if strings.Contains(provider.icon.ImageData, "var(--wox-theme-icon-color)") {
			t.Fatalf("%s should keep its authored fill", provider.name)
		}
	}
}
