package shell

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"wox/common"
	"wox/common/icons"
	"wox/plugin"
	"wox/plugin/system/shell/interactive"
	"wox/setting/definition"
)

type shellQueryTestAPI struct {
	plugin.API
	messages     []string
	settings     map[string]string
	changedQuery common.PlainQuery
}

func (a *shellQueryTestAPI) GetSetting(ctx context.Context, key string) string {
	return a.settings[key]
}

func (a *shellQueryTestAPI) GetTranslation(ctx context.Context, key string) string {
	return key
}

func (a *shellQueryTestAPI) SetSetting(ctx context.Context, option plugin.SetSettingOption) plugin.SetSettingResult {
	if a.settings == nil {
		a.settings = map[string]string{}
	}
	a.settings[option.Key] = option.Value
	return plugin.SetSettingResult{Success: true}
}

func (a *shellQueryTestAPI) Log(ctx context.Context, level plugin.LogLevel, msg string) {
	a.messages = append(a.messages, msg)
}

func (a *shellQueryTestAPI) Notify(ctx context.Context, description string) {}

func (a *shellQueryTestAPI) ChangeQuery(ctx context.Context, query common.PlainQuery) {
	a.changedQuery = query
}

func (a *shellQueryTestAPI) ShowToastMsg(ctx context.Context, option plugin.ShowToastMsgOption) plugin.ShowToastMsgResult {
	a.Notify(ctx, option.Message)
	return plugin.ShowToastMsgResult{Success: true}
}

func (a *shellQueryTestAPI) GetUpdatableResult(ctx context.Context, id string) *plugin.UpdatableResult {
	return nil
}

func (a *shellQueryTestAPI) UpdateResult(ctx context.Context, result plugin.UpdatableResult) bool {
	return true
}

func TestBuildHistoryTailsMarksOnlyRunningCommands(t *testing.T) {
	shellPlugin := &ShellPlugin{}
	tails := shellPlugin.buildHistoryTails(context.Background(), "running")
	if len(tails) != 1 || tails[0].Type != plugin.QueryResultTailTypeImage || tails[0].Image != icons.Get(icons.StatusRunning) || tails[0].Tooltip == "" {
		t.Fatalf("running tails = %#v, want one labeled running dot", tails)
	}
	if tails[0].ImageWidth == nil || *tails[0].ImageWidth != 10 || tails[0].ImageHeight == nil || *tails[0].ImageHeight != 10 {
		t.Fatalf("running tail size = %v x %v, want 10 x 10", tails[0].ImageWidth, tails[0].ImageHeight)
	}
	if tails := shellPlugin.buildHistoryTails(context.Background(), "completed"); len(tails) != 0 {
		t.Fatalf("completed tails = %#v, want none", tails)
	}
}

func TestEffectiveWorkingDirectoryUsesHomeAndConfiguredDefault(t *testing.T) {
	home := userHomeDirectory()
	if home == "" {
		t.Fatal("user home directory is empty")
	}

	p := &ShellPlugin{api: &shellQueryTestAPI{settings: map[string]string{}}}
	if got := p.effectiveWorkingDirectory(context.Background(), ""); got != home {
		t.Fatalf("empty setting default = %q, want home %q", got, home)
	}

	configured := t.TempDir()
	p.api = &shellQueryTestAPI{settings: map[string]string{
		shellDefaultWorkingDirectoryModeSettingKey: shellDefaultWorkingDirectoryModeCustom,
		shellDefaultWorkingDirectorySettingKey:     configured,
	}}
	resolved, ok := p.resolveWorkingDirectory(context.Background(), configured, false)
	if !ok {
		t.Fatalf("temp working directory is invalid: %s", configured)
	}
	if got := p.effectiveWorkingDirectory(context.Background(), ""); got != resolved {
		t.Fatalf("configured default = %q, want %q", got, resolved)
	}
	p.api = &shellQueryTestAPI{settings: map[string]string{
		shellDefaultWorkingDirectoryModeSettingKey: shellDefaultWorkingDirectoryModeCustom,
		shellDefaultWorkingDirectorySettingKey:     `D:\missing-shell-default`,
	}}
	if got := p.effectiveWorkingDirectory(context.Background(), ""); got != home {
		t.Fatalf("invalid setting default = %q, want home %q", got, home)
	}
	if got := p.effectiveWorkingDirectory(context.Background(), `D:\explicit`); got != `D:\explicit` {
		t.Fatalf("explicit directory = %q, want explicit path", got)
	}

	legacyPath := t.TempDir()
	legacyResolved, ok := p.resolveWorkingDirectory(context.Background(), legacyPath, false)
	if !ok {
		t.Fatalf("legacy working directory is invalid: %s", legacyPath)
	}
	p.api = &shellQueryTestAPI{settings: map[string]string{shellDefaultWorkingDirectorySettingKey: legacyPath}}
	if got := p.effectiveWorkingDirectory(context.Background(), ""); got != legacyResolved {
		t.Fatalf("legacy path-only setting = %q, want custom path %q", got, legacyResolved)
	}

	lastUsed := t.TempDir()
	lastUsedResolved, ok := p.resolveWorkingDirectory(context.Background(), lastUsed, false)
	if !ok {
		t.Fatalf("last-used working directory is invalid: %s", lastUsed)
	}
	p.api = &shellQueryTestAPI{settings: map[string]string{shellDefaultWorkingDirectoryModeSettingKey: shellDefaultWorkingDirectoryModeLastUsed}}
	p.rememberWorkingDirectory(context.Background(), lastUsed)
	if got := p.effectiveWorkingDirectory(context.Background(), ""); got != lastUsedResolved {
		t.Fatalf("last-used default = %q, want %q", got, lastUsedResolved)
	}
	p = &ShellPlugin{api: &shellQueryTestAPI{settings: map[string]string{shellDefaultWorkingDirectoryModeSettingKey: shellDefaultWorkingDirectoryModeLastUsed}}}
	if got := p.effectiveWorkingDirectory(context.Background(), ""); got != home {
		t.Fatalf("empty last-used default = %q, want home %q", got, home)
	}
}

func TestQueryEmptyShellUsesPerRowInteractivePreviewWithoutPluginPreview(t *testing.T) {
	home := userHomeDirectory()
	if home == "" {
		t.Fatal("user home directory is empty")
	}

	shellPlugin := &ShellPlugin{api: &shellQueryTestAPI{settings: map[string]string{}}}
	response := shellPlugin.Query(context.Background(), plugin.Query{
		Type:           plugin.QueryTypeInput,
		TriggerKeyword: ">",
		Search:         "",
	})
	if response.PluginPreview != nil {
		t.Fatalf("PluginPreview = %+v, want nil so previews follow selection", response.PluginPreview)
	}
	if interactive.Available {
		if len(response.Results) == 0 || response.Results[0].Actions[0].Id != interactive.FocusActionID {
			t.Fatalf("empty > query did not return New Shell row: %+v", response.Results)
		}
		assertInteractiveRowPreview(t, response.Results[0].Preview, home)
	}
}

func TestQueryEmptyShellUsesDirectoryAwareInteractiveRow(t *testing.T) {
	shellPlugin := &ShellPlugin{
		api: &shellQueryTestAPI{settings: map[string]string{}},
	}
	const workingDirectory = `D:\dev\apps`
	response := shellPlugin.Query(context.Background(), plugin.Query{
		Type:           plugin.QueryTypeInput,
		TriggerKeyword: ">",
		Search:         "",
		ContextData: common.ContextData{
			QueryContextWorkingDirectoryKey: workingDirectory,
		},
	})
	if response.PluginPreview != nil {
		t.Fatalf("PluginPreview = %+v, want nil", response.PluginPreview)
	}
	if interactive.Available {
		if len(response.Results) != 1 || len(response.Results[0].Actions) == 0 || response.Results[0].Actions[0].Id != interactive.FocusActionID {
			t.Fatalf("empty > query did not return New Shell row: %+v", response.Results)
		}
		assertInteractiveRowPreview(t, response.Results[0].Preview, workingDirectory)
	} else if len(response.Results) != 0 {
		t.Fatalf("empty > query returned an interactive result in a plain build: %+v", response.Results)
	}
}

func assertInteractiveRowPreview(t *testing.T, preview plugin.WoxPreview, workingDirectory string) {
	t.Helper()
	if len(preview.PreviewTags) < 2 || preview.PreviewTags[1].Label != workingDirectory {
		t.Fatalf("preview does not show working directory %q: %+v", workingDirectory, preview)
	}
	var options interactive.Options
	err := json.Unmarshal([]byte(preview.PreviewData), &options)
	if preview.PreviewType != plugin.WoxPreviewTypeShell || err != nil || options.Mode != interactive.PreviewModeInteractive || options.Directory != workingDirectory || options.Interpreter != getDefaultInterpreter() {
		t.Fatalf("interactive preview = %+v, options = %+v, err = %v", preview, options, err)
	}
}

func TestQueryMissingVariableSavedCommandStaysInCommandsGroup(t *testing.T) {
	rawCommands, _ := json.Marshal([]shellCommand{
		{Alias: "echo", Command: "echo {wox:selected_text}", ShowInSelection: true},
		{Alias: "sanguo build", Command: "make build"},
	})
	shellPlugin := &ShellPlugin{api: &shellQueryTestAPI{settings: map[string]string{
		shellCommandsSettingKey: string(rawCommands),
	}}}
	response := shellPlugin.Query(context.Background(), plugin.Query{
		Type:           plugin.QueryTypeInput,
		TriggerKeyword: ">",
		Search:         "",
	})
	var echoRow *plugin.QueryResult
	for i := range response.Results {
		if response.Results[i].Title == "echo" {
			echoRow = &response.Results[i]
			break
		}
	}
	if echoRow == nil {
		t.Fatalf("missing echo saved command in results: %+v", response.Results)
	}
	if echoRow.Group != "i18n:plugin_shell_commands" || echoRow.GroupScore != 100 {
		t.Fatalf("echo row group = (%q, %d), want (i18n:plugin_shell_commands, 100)", echoRow.Group, echoRow.GroupScore)
	}
	if echoRow.Preview.PreviewType != plugin.WoxPreviewTypeShell {
		t.Fatalf("echo preview type = %q, want shell", echoRow.Preview.PreviewType)
	}
}

func TestQueryWithTextIncludesDirectExecuteAndMatchingSavedCommands(t *testing.T) {
	rawCommands, _ := json.Marshal([]shellCommand{
		{Alias: "sanguo build", Command: "make sanguo"},
		{Alias: "other", Command: "echo hi"},
	})
	shellPlugin := &ShellPlugin{api: &shellQueryTestAPI{settings: map[string]string{
		shellCommandsSettingKey: string(rawCommands),
	}}}
	response := shellPlugin.Query(context.Background(), plugin.Query{
		Type:           plugin.QueryTypeInput,
		TriggerKeyword: ">",
		Search:         "sanguo",
	})
	if len(response.Results) != 2 {
		t.Fatalf("results len = %d, want 2 (direct + matched saved command): %+v", len(response.Results), response.Results)
	}
	if response.Results[0].Title != "sanguo" || response.Results[0].Score <= response.Results[1].Score {
		t.Fatalf("direct execute must rank first: %+v", response.Results)
	}
	if response.Results[1].Title != "sanguo build" || response.Results[1].Group != "i18n:plugin_shell_commands" {
		t.Fatalf("matched saved command = %+v", response.Results[1])
	}
}

func TestBuildDefaultWorkingDirectoryDetailSettingFollowsMode(t *testing.T) {
	p := &ShellPlugin{api: &shellQueryTestAPI{settings: map[string]string{}}}
	if item := p.buildDefaultWorkingDirectoryDetailSetting(context.Background()); !item.IsEmpty() {
		t.Fatalf("home mode detail = %+v, want empty setting", item)
	}

	p.api = &shellQueryTestAPI{settings: map[string]string{shellDefaultWorkingDirectoryModeSettingKey: shellDefaultWorkingDirectoryModeLastUsed}}
	if item := p.buildDefaultWorkingDirectoryDetailSetting(context.Background()); !item.IsEmpty() {
		t.Fatalf("last-used mode detail = %+v, want empty setting", item)
	}

	p.api = &shellQueryTestAPI{settings: map[string]string{shellDefaultWorkingDirectoryModeSettingKey: shellDefaultWorkingDirectoryModeCustom}}
	item := p.buildDefaultWorkingDirectoryDetailSetting(context.Background())
	value, ok := item.Value.(*definition.PluginSettingValueDirPath)
	if !ok || value.Key != shellDefaultWorkingDirectorySettingKey {
		t.Fatalf("custom mode detail = %+v, want dirPath %q", item, shellDefaultWorkingDirectorySettingKey)
	}
}

func TestGetMetadataDefaultWorkingDirectoryIsHome(t *testing.T) {
	for _, item := range (&ShellPlugin{}).GetMetadata().SettingDefinitions {
		value, ok := item.Value.(*definition.PluginSettingValueSelect)
		if !ok || value.Key != shellDefaultWorkingDirectoryModeSettingKey {
			continue
		}
		if value.DefaultValue != shellDefaultWorkingDirectoryModeHome {
			t.Fatalf("default working directory mode = %q, want %q", value.DefaultValue, shellDefaultWorkingDirectoryModeHome)
		}
		return
	}
	t.Fatal("default working directory mode setting is missing")
}

func TestBuildChangeWorkingDirectoryActionUsesDirPathForm(t *testing.T) {
	api := &shellQueryTestAPI{settings: map[string]string{}}
	shellPlugin := &ShellPlugin{api: api}
	workingDirectory := t.TempDir()
	action := shellPlugin.buildChangeWorkingDirectoryAction(shellContextData{
		Command:          "git status",
		WorkingDirectory: workingDirectory,
	}, ">")
	if action.Type != plugin.QueryResultActionTypeForm || action.Id != "change_working_directory" {
		t.Fatalf("action = %+v, want form change_working_directory", action)
	}
	if len(action.Form) != 1 {
		t.Fatalf("form field count = %d, want 1", len(action.Form))
	}
	value, ok := action.Form[0].Value.(*definition.PluginSettingValueDirPath)
	if !ok || value.Key != shellFormWorkingDirKey || value.DefaultValue != workingDirectory {
		t.Fatalf("form field = %+v, want dirPath %q", action.Form[0], workingDirectory)
	}

	action.OnSubmit(context.Background(), plugin.FormActionContext{
		ActionContext: plugin.ActionContext{ContextData: action.ContextData},
		Values:        map[string]string{shellFormWorkingDirKey: workingDirectory},
	})
	if api.changedQuery.QueryText != "> git status" {
		t.Fatalf("changed query = %q, want command kept in the query box", api.changedQuery.QueryText)
	}
	if got := api.changedQuery.ContextData[QueryContextWorkingDirectoryKey]; got == "" {
		t.Fatalf("changed context = %#v, want selected working directory", api.changedQuery.ContextData)
	}
}

func TestQueryCommandResultIncludesChangeWorkingDirectoryAction(t *testing.T) {
	shellPlugin := &ShellPlugin{api: &shellQueryTestAPI{settings: map[string]string{}}}
	response := shellPlugin.Query(context.Background(), plugin.Query{
		Type:           plugin.QueryTypeInput,
		TriggerKeyword: ">",
		Search:         "ls",
	})
	if len(response.Results) == 0 {
		t.Fatal("command query returned no results")
	}
	if !resultHasChangeWorkingDirectoryAction(response.Results[0]) {
		t.Fatal("command result is missing the change working directory action")
	}
}

func TestShellQueryTextKeepsTriggerAndCommand(t *testing.T) {
	if got := shellQueryText(">", ""); got != "> " {
		t.Fatalf("empty command query = %q, want \"> \"", got)
	}
	if got := shellQueryText(">", "ls"); got != "> ls" {
		t.Fatalf("command query = %q, want \"> ls\"", got)
	}
}

func resultHasChangeWorkingDirectoryAction(result plugin.QueryResult) bool {
	for _, action := range result.Actions {
		if action.Id == "change_working_directory" && action.Type == plugin.QueryResultActionTypeForm {
			return true
		}
	}
	return false
}

func TestShellActionLogsExcludeCommand(t *testing.T) {
	api := &shellQueryTestAPI{}
	shell := &ShellPlugin{api: api}
	const secret = "private-shell-marker"
	shell.executeCommandWithUpdateResult(context.Background(), "row", shellContextData{Command: "echo " + secret, Interpreter: "wox-missing-interpreter-bin"})
	logged := strings.Join(api.messages, "\n")
	if strings.Contains(logged, secret) || !strings.Contains(logged, "interpreter: wox-missing-interpreter-bin") {
		t.Fatalf("unexpected shell action diagnostics: %s", logged)
	}
}
