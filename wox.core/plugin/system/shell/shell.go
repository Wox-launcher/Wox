package shell

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"wox/common"
	"wox/common/icons"
	"wox/common/widget"
	"wox/i18n"
	"wox/plugin"
	shellhistory "wox/plugin/system/shell/history"
	"wox/plugin/system/shell/interactive"
	"wox/setting/definition"
	"wox/setting/validator"
	"wox/util"
	"wox/util/diagnostic"
	"wox/util/selection"
	shellutil "wox/util/shell"

	"github.com/google/uuid"
)

const (
	PluginID                         = common.ShellPluginID
	ToolOpenAtDirectory              = "open_at_directory"
	QueryContextWorkingDirectoryKey  = "wox:shell:working_directory"
	QueryContextFocusSavedCommandKey = "wox:shell:focus_saved_command"
	QueryContextFocusSessionKey      = "wox:shell:focus_session"

	shellInterpreterSettingKey                   = "shell_interpreter"
	shellDefaultWorkingDirectoryModeSettingKey   = "default_working_directory_mode"
	shellDefaultWorkingDirectorySettingKey       = "default_working_directory"
	shellDefaultWorkingDirectoryDetailSettingKey = "default_working_directory_detail"
	shellLastUsedWorkingDirectorySettingKey      = "last_used_working_directory"
	shellCommandsSettingKey                      = "shellCommands"

	shellDefaultWorkingDirectoryModeHome     = "home"
	shellDefaultWorkingDirectoryModeLastUsed = "last_used"
	shellDefaultWorkingDirectoryModeCustom   = "custom"
	shellActionSessionIDKey                  = "session_id"
	shellActionHistoryIDKey                  = "history_id"
	shellActionCommandKey                    = "command"
	shellActionInterpreterKey                = "interpreter"
	shellActionTitleKey                      = "title"
	shellActionWorkingDirKey                 = "working_directory"
	shellActionCommandIndexKey               = "command_index"
	shellActionTriggerKeywordKey             = "trigger_keyword"
	shellRestoreSavedAliasKey                = "saved_alias"
	shellOutputSummaryMaxBytes               = 64 * 1024

	shellFormTitleKey           = "title"
	shellFormCommandKey         = "command"
	shellFormInterpreterKey     = "interpreter"
	shellFormWorkingDirKey      = "working_directory"
	shellFormSilentKey          = "silent"
	shellFormShowInSelectionKey = "show_in_selection"
)

var shellIcon = icons.Get(icons.PluginShell)

func init() {
	plugin.AllSystemPlugin = append(plugin.AllSystemPlugin, &ShellPlugin{})
}

type ShellPlugin struct {
	variableRefreshMu  sync.Mutex
	requestedVariables atomic.Value // immutable []plugin.QueryVariable, derived from enabled presets
	api                plugin.API
	historyManager     *ShellHistoryManager
	// lastWorkingDirectory is the directory used by the most recent command in this Wox session.
	lastWorkingDirectory   string
	lastWorkingDirectoryMu sync.Mutex

	sessionStoreOnce   sync.Once
	commandSessions    *util.HashMap[string, *shellCommandSession]
	historySessions    *util.HashMap[string, string]
	resultSessions     *util.HashMap[string, string]
	savedCmdSessions   *util.HashMap[string, string]
	interactiveMu      sync.Mutex
	interactiveSession *interactive.Session
	interactiveID      string
}

type shellContextData struct {
	Title             string `json:"title"`
	Command           string `json:"command"`
	Interpreter       string `json:"interpreter"`
	WorkingDirectory  string `json:"working_directory"`
	HistoryID         string `json:"-"`
	FromHistory       bool   `json:"-"`
	Background        bool   `json:"-"`
	IsSavedCommand    bool   `json:"-"`
	SavedCommandIndex int    `json:"-"`
	SavedCommandKey   string `json:"-"`
	GlobalQuery       bool   `json:"-"`
	ShowInSelection   bool   `json:"-"`
}

type shellCommand struct {
	Alias            string `json:"Alias"`
	Command          string `json:"Command"`
	Interpreter      string `json:"Interpreter"`
	WorkingDirectory string `json:"WorkingDirectory"`
	Disabled         bool   `json:"Disabled"`
	ShowInSelection  bool   `json:"ShowInSelection"`
	Silent           bool   `json:"Silent"` // If true, execute in background; if false, show output in the launcher preview.
}

// UnmarshalJSON also accepts presets synced or imported from an older Wox after migration.
func (c *shellCommand) UnmarshalJSON(data []byte) error {
	type commandFields shellCommand
	var row struct {
		commandFields
		Disabled *bool
		Enabled  *bool
	}
	if err := json.Unmarshal(data, &row); err != nil {
		return err
	}
	*c = shellCommand(row.commandFields)
	if row.Disabled != nil {
		c.Disabled = *row.Disabled
	} else if row.Enabled != nil {
		c.Disabled = !*row.Enabled
	}
	return nil
}

func (s *ShellPlugin) GetMetadata() plugin.Metadata {
	return plugin.Metadata{
		Id:            PluginID,
		Name:          "i18n:plugin_shell_plugin_name",
		Author:        "Wox Launcher",
		Website:       plugin.SystemPluginGuideBaseURL + "/guide/plugins/system/shell.html",
		Version:       "1.0.0",
		MinWoxVersion: "2.0.0",
		Runtime:       "Go",
		Description:   "i18n:plugin_shell_plugin_description",
		Icon:          shellIcon.String(),
		Widgets: []widget.Declaration{{
			Id:                     shellCommandsWidgetID,
			Name:                   "i18n:plugin_shell_widget_commands",
			Description:            "i18n:plugin_shell_widget_commands_description",
			Icon:                   shellIcon.String(),
			Template:               widget.List,
			Title:                  "i18n:plugin_shell_widget_commands",
			TitleIcon:              shellIcon.String(),
			RefreshIntervalSeconds: 30,
		}},
		Entry: "",
		TriggerKeywords: []string{
			">",
			"*", // Enable global query for commands
		},
		Commands: []plugin.MetadataCommand{},
		SupportedOS: []string{
			"Windows",
			"Macos",
			"Linux",
		},
		Features: []plugin.MetadataFeature{
			{Name: plugin.MetadataFeatureQuerySelection},
			{
				Name: plugin.MetadataFeatureResultPreviewWidthRatio,
				Params: map[string]any{
					"WidthRatio": 0.3,
				},
			},
			{
				Name: plugin.MetadataFeatureIgnoreAutoScore,
			},
		},
		SettingDefinitions: definition.PluginSettingDefinitions{
			{
				Type:               definition.PluginSettingDefinitionTypeSelect,
				IsPlatformSpecific: true,
				Value: &definition.PluginSettingValueSelect{
					Key:          shellInterpreterSettingKey,
					Label:        "i18n:plugin_shell_interpreter",
					Tooltip:      "i18n:plugin_shell_interpreter_tooltip",
					DefaultValue: getDefaultInterpreter(),
					Options:      getInterpreterOptions(),
				},
			},
			{
				Type:               definition.PluginSettingDefinitionTypeSelect,
				IsPlatformSpecific: true,
				Value: &definition.PluginSettingValueSelect{
					Key:          shellDefaultWorkingDirectoryModeSettingKey,
					Label:        "i18n:plugin_shell_default_working_directory",
					Tooltip:      "i18n:plugin_shell_default_working_directory_tooltip",
					DefaultValue: shellDefaultWorkingDirectoryModeHome,
					Options: []definition.PluginSettingValueSelectOption{
						{Label: "i18n:plugin_shell_default_working_directory_home", Value: shellDefaultWorkingDirectoryModeHome},
						{Label: "i18n:plugin_shell_default_working_directory_last_used", Value: shellDefaultWorkingDirectoryModeLastUsed},
						{Label: "i18n:plugin_shell_default_working_directory_custom", Value: shellDefaultWorkingDirectoryModeCustom},
					},
				},
			},
			{
				Type: definition.PluginSettingDefinitionTypeDynamic,
				Value: &definition.PluginSettingValueDynamic{
					Key: shellDefaultWorkingDirectoryDetailSettingKey,
				},
			},
			{
				Type:               definition.PluginSettingDefinitionTypeTable,
				IsPlatformSpecific: true,
				Value: &definition.PluginSettingValueTable{
					Key:     shellCommandsSettingKey,
					Title:   "i18n:plugin_shell_commands",
					Tooltip: "i18n:plugin_shell_commands_tooltip",
					Columns: []definition.PluginSettingValueTableColumn{
						{
							Key:   "Alias",
							Label: "i18n:plugin_shell_command_alias",
							Type:  definition.PluginSettingValueTableColumnTypeText,
							Width: 100,
							Validators: []validator.PluginSettingValidator{
								{
									Type:  validator.PluginSettingValidatorTypeNotEmpty,
									Value: &validator.PluginSettingValidatorNotEmpty{},
								},
								{
									Type:  validator.PluginSettingValidatorTypeUnique,
									Value: &validator.PluginSettingValidatorUnique{},
								},
							},
						},
						{
							Key:               "Command",
							Label:             "i18n:plugin_shell_command_script",
							Tooltip:           "i18n:plugin_shell_command_script_tooltip",
							Type:              definition.PluginSettingValueTableColumnTypeText,
							TextMaxLines:      5,
							QueryVariableKind: definition.PluginSettingQueryVariableKindShell,
							Validators: []validator.PluginSettingValidator{
								{
									Type:  validator.PluginSettingValidatorTypeNotEmpty,
									Value: &validator.PluginSettingValidatorNotEmpty{},
								},
							},
						},
						{
							Key:           "Interpreter",
							Label:         "i18n:plugin_shell_command_interpreter",
							Tooltip:       "i18n:plugin_shell_command_interpreter_tooltip",
							Type:          definition.PluginSettingValueTableColumnTypeSelect,
							Width:         120,
							SelectOptions: getCommandInterpreterOptions(),
						},
						{
							Key:             "WorkingDirectory",
							Label:           "i18n:plugin_shell_command_working_directory",
							Tooltip:         "i18n:plugin_shell_command_working_directory_tooltip",
							Type:            definition.PluginSettingValueTableColumnTypeDirPath,
							Width:           180,
							VariableOptions: []definition.PluginSettingVariableOption{{Value: plugin.QueryVariableFileExplorerPath, Label: "i18n:ui_query_variable_file_explorer_path", Description: "i18n:ui_query_variable_file_explorer_path_tooltip", Icon: "folder-open"}},
						},
						{
							Key:   "Disabled",
							Label: "i18n:ui_disabled",
							Type:  definition.PluginSettingValueTableColumnTypeCheckbox,
							Width: 60,
						},
						{
							Key:     "Silent",
							Label:   "i18n:plugin_shell_command_silent",
							Tooltip: "i18n:plugin_shell_command_silent_tooltip",
							Type:    definition.PluginSettingValueTableColumnTypeCheckbox,
							Width:   60,
						},
						{
							Key:     "ShowInSelection",
							Label:   "i18n:plugin_shell_command_show_in_selection",
							Tooltip: "i18n:plugin_shell_command_show_in_selection_tooltip",
							Type:    definition.PluginSettingValueTableColumnTypeCheckbox,
							Width:   110,
						},
					},
				},
			},
		},
	}
}

func getDefaultInterpreter() string {
	if util.IsWindows() {
		return "powershell"
	} else if util.IsMacOS() {
		return "bash"
	} else if util.IsLinux() {
		return "bash"
	}
	return "bash"
}

// validateShellCommandAliases keeps command lookup deterministic because aliases are matched case-insensitively.
func validateShellCommandAliases(ctx context.Context, commands []shellCommand) error {
	seen := make(map[string]struct{}, len(commands))
	for _, command := range commands {
		alias := strings.ToLower(strings.TrimSpace(command.Alias))
		if alias == "" {
			continue
		}
		if _, exists := seen[alias]; exists {
			return errors.New(i18n.GetI18nManager().TranslateWox(ctx, "ui_validator_value_must_be_unique"))
		}
		seen[alias] = struct{}{}
	}
	return nil
}

// getCommandInterpreterOptions includes the global default option for saved commands.
func getCommandInterpreterOptions() []definition.PluginSettingValueSelectOption {
	options := []definition.PluginSettingValueSelectOption{
		{Label: "i18n:plugin_shell_command_interpreter_default", Value: ""},
	}
	return append(options, getInterpreterOptions()...)
}

func getInterpreterOptions() []definition.PluginSettingValueSelectOption {
	if util.IsWindows() {
		return []definition.PluginSettingValueSelectOption{
			{Label: "PowerShell", Value: "powershell"},
			{Label: "CMD", Value: "cmd"},
			{Label: "Bash (WSL)", Value: "bash"},
			{Label: "Python", Value: "python"},
			{Label: "Node.js", Value: "node"},
		}
	} else if util.IsMacOS() {
		return []definition.PluginSettingValueSelectOption{
			{Label: "Bash", Value: "bash"},
			{Label: "Zsh", Value: "zsh"},
			{Label: "Sh", Value: "sh"},
			{Label: "Python", Value: "python3"},
			{Label: "Node.js", Value: "node"},
		}
	} else if util.IsLinux() {
		return []definition.PluginSettingValueSelectOption{
			{Label: "Bash", Value: "bash"},
			{Label: "Sh", Value: "sh"},
			{Label: "Zsh", Value: "zsh"},
			{Label: "Python", Value: "python3"},
			{Label: "Node.js", Value: "node"},
		}
	}
	return []definition.PluginSettingValueSelectOption{}
}

func requiredTextValidator() []validator.PluginSettingValidator {
	return []validator.PluginSettingValidator{
		{
			Type:  validator.PluginSettingValidatorTypeNotEmpty,
			Value: &validator.PluginSettingValidatorNotEmpty{},
		},
	}
}

// effectiveInterpreter resolves command-level interpreters before falling back to the global shell setting.
func effectiveInterpreter(interpreter string, fallback string) string {
	interpreter = strings.TrimSpace(interpreter)
	if interpreter != "" {
		return interpreter
	}
	fallback = strings.TrimSpace(fallback)
	if fallback != "" {
		return fallback
	}
	return getDefaultInterpreter()
}

// savedCommandIdentityKey keeps global ranking stable while the visible last-run subtitle changes.
func savedCommandIdentityKey(alias string, interpreter string, workingDirectory string) string {
	return strings.Join([]string{"shell", "saved", strings.ToLower(strings.TrimSpace(alias)), strings.TrimSpace(interpreter), strings.TrimSpace(workingDirectory)}, "\x1f")
}

func commandDisplayTitle(command string) string {
	command = strings.TrimSpace(command)
	if command == "" {
		return ""
	}
	if len([]rune(command)) <= 48 {
		return command
	}
	return string([]rune(command)[:48])
}

func middleEllipsis(text string, maxRunes int) string {
	text = strings.TrimSpace(text)
	if maxRunes <= 0 || len([]rune(text)) <= maxRunes {
		return text
	}
	if maxRunes <= 3 {
		return strings.Repeat(".", maxRunes)
	}
	runes := []rune(text)
	leftCount := (maxRunes - 3 + 1) / 2
	rightCount := maxRunes - 3 - leftCount
	return string(runes[:leftCount]) + "..." + string(runes[len(runes)-rightCount:])
}

func displayTitleForCommand(data shellContextData) string {
	title := strings.TrimSpace(data.Title)
	if title != "" {
		return title
	}
	return data.Command
}

// buildShellPreview builds a unified WoxPreviewTypeShell payload for every Shell result.
func (s *ShellPlugin) buildShellPreview(ctx context.Context, options interactive.Options, data shellContextData) plugin.WoxPreview {
	payload, _ := json.Marshal(options)
	return plugin.WoxPreview{
		PreviewType: plugin.WoxPreviewTypeShell,
		PreviewData: string(payload),
		PreviewTags: s.buildShellPreviewTags(ctx, data),
	}
}

func userHomeDirectory() string {
	if homeDirectory, err := os.UserHomeDir(); err == nil {
		return strings.TrimSpace(homeDirectory)
	}
	return ""
}

func (s *ShellPlugin) defaultWorkingDirectoryMode(ctx context.Context) string {
	if s.api == nil {
		return shellDefaultWorkingDirectoryModeHome
	}
	mode := strings.TrimSpace(s.api.GetSetting(ctx, shellDefaultWorkingDirectoryModeSettingKey))
	switch mode {
	case shellDefaultWorkingDirectoryModeHome, shellDefaultWorkingDirectoryModeLastUsed, shellDefaultWorkingDirectoryModeCustom:
		return mode
	}
	path := strings.TrimSpace(s.api.GetSetting(ctx, shellDefaultWorkingDirectorySettingKey))
	if path != "" && path != userHomeDirectory() {
		return shellDefaultWorkingDirectoryModeCustom
	}
	return shellDefaultWorkingDirectoryModeHome
}

func (s *ShellPlugin) lastUsedWorkingDirectory(ctx context.Context) string {
	s.lastWorkingDirectoryMu.Lock()
	remembered := s.lastWorkingDirectory
	s.lastWorkingDirectoryMu.Unlock()
	if resolved, ok := s.resolveWorkingDirectory(ctx, remembered, false); ok && resolved != "" {
		return resolved
	}
	if s.api == nil {
		return ""
	}
	persisted := strings.TrimSpace(s.api.GetSetting(ctx, shellLastUsedWorkingDirectorySettingKey))
	if resolved, ok := s.resolveWorkingDirectory(ctx, persisted, false); ok && resolved != "" {
		return resolved
	}
	return ""
}

func (s *ShellPlugin) rememberWorkingDirectory(ctx context.Context, workingDirectory string) {
	workingDirectory = strings.TrimSpace(workingDirectory)
	if workingDirectory == "" {
		return
	}
	s.lastWorkingDirectoryMu.Lock()
	unchanged := s.lastWorkingDirectory == workingDirectory
	s.lastWorkingDirectory = workingDirectory
	s.lastWorkingDirectoryMu.Unlock()
	if unchanged || s.api == nil {
		return
	}
	s.api.SetSetting(ctx, plugin.SetSettingOption{
		Key:     shellLastUsedWorkingDirectorySettingKey,
		Value:   workingDirectory,
		IsLocal: true,
	})
}

func (s *ShellPlugin) configuredDefaultWorkingDirectory(ctx context.Context) string {
	switch s.defaultWorkingDirectoryMode(ctx) {
	case shellDefaultWorkingDirectoryModeLastUsed:
		if lastUsed := s.lastUsedWorkingDirectory(ctx); lastUsed != "" {
			return lastUsed
		}
	case shellDefaultWorkingDirectoryModeCustom:
		if s.api != nil {
			configured := strings.TrimSpace(s.api.GetSetting(ctx, shellDefaultWorkingDirectorySettingKey))
			if resolved, ok := s.resolveWorkingDirectory(ctx, configured, false); ok && resolved != "" {
				return resolved
			}
		}
	}
	return userHomeDirectory()
}

func (s *ShellPlugin) buildDefaultWorkingDirectoryDetailSetting(ctx context.Context) definition.PluginSettingDefinitionItem {
	if s.defaultWorkingDirectoryMode(ctx) != shellDefaultWorkingDirectoryModeCustom {
		return definition.PluginSettingDefinitionItem{}
	}
	return definition.PluginSettingDefinitionItem{
		Type:               definition.PluginSettingDefinitionTypeDirPath,
		IsPlatformSpecific: true,
		Value: &definition.PluginSettingValueDirPath{
			Key:          shellDefaultWorkingDirectorySettingKey,
			Label:        "i18n:plugin_shell_default_working_directory_custom_path",
			Tooltip:      "i18n:plugin_shell_default_working_directory_custom_path_tooltip",
			DefaultValue: userHomeDirectory(),
		},
	}
}

func (s *ShellPlugin) effectiveWorkingDirectory(ctx context.Context, workingDirectory string) string {
	workingDirectory = strings.TrimSpace(workingDirectory)
	if workingDirectory != "" {
		return workingDirectory
	}
	return s.configuredDefaultWorkingDirectory(ctx)
}

func (s *ShellPlugin) displayWorkingDirectory(ctx context.Context, workingDirectory string) string {
	return s.effectiveWorkingDirectory(ctx, workingDirectory)
}

func (s *ShellPlugin) buildShellPreviewTags(ctx context.Context, data shellContextData) []plugin.WoxPreviewTag {
	interpreter := effectiveInterpreter(data.Interpreter, "")
	workingDirectory := s.displayWorkingDirectory(ctx, data.WorkingDirectory)
	if workingDirectory == "" {
		workingDirectory = "i18n:plugin_shell_default_working_directory"
	}

	tags := []plugin.WoxPreviewTag{
		{Label: interpreter, Tooltip: "i18n:plugin_shell_property_interpreter"},
		{Label: workingDirectory, Tooltip: "i18n:plugin_shell_property_working_directory"},
	}
	if data.Background {
		tags = append(tags, plugin.WoxPreviewTag{Label: i18n.GetI18nManager().TranslateWox(ctx, "plugin_shell_execute_background"), Tooltip: "i18n:plugin_shell_property_execution_mode"})
	}
	return tags
}

// shellContextDataFromActionContext keeps reused action callbacks aligned with the latest result context.
func shellContextDataFromActionContext(actionContext plugin.ActionContext, fallback shellContextData) shellContextData {
	data := fallback
	if actionContext.ContextData == nil {
		return data
	}

	if command := strings.TrimSpace(actionContext.ContextData[shellActionCommandKey]); command != "" {
		data.Command = command
		data.Title = strings.TrimSpace(actionContext.ContextData[shellActionTitleKey])
	} else if title, ok := actionContext.ContextData[shellActionTitleKey]; ok {
		data.Title = strings.TrimSpace(title)
	}
	if interpreter := strings.TrimSpace(actionContext.ContextData[shellActionInterpreterKey]); interpreter != "" {
		data.Interpreter = interpreter
	}
	if workingDirectory, ok := actionContext.ContextData[shellActionWorkingDirKey]; ok {
		data.WorkingDirectory = strings.TrimSpace(workingDirectory)
	}
	if historyID := strings.TrimSpace(actionContext.ContextData[shellActionHistoryIDKey]); historyID != "" {
		data.HistoryID = historyID
	}
	if commandIndex, ok := actionContext.ContextData[shellActionCommandIndexKey]; ok {
		if index, err := strconv.Atoi(commandIndex); err == nil {
			data.IsSavedCommand = true
			data.SavedCommandIndex = index
			data.ShowInSelection = actionContext.ContextData[shellFormShowInSelectionKey] == "true"
		}
	}
	return data
}

func (s *ShellPlugin) Init(ctx context.Context, initParams plugin.InitParams) {
	s.initSessionStores()
	s.api = initParams.API
	s.refreshRequestedVariables(ctx)
	s.api.OnSettingChanged(ctx, func(ctx context.Context, key, _ string) {
		if key == shellCommandsSettingKey {
			s.refreshRequestedVariables(ctx)
		}
	})
	s.historyManager = NewShellHistoryManager()
	s.api.RegisterResultAction(ctx, plugin.RegisterResultActionOption{
		Action: plugin.ResultActionDescriptor{
			Id:                     "execute_command_here",
			Name:                   "i18n:plugin_shell_execute_command_here",
			Icon:                   icons.Get(icons.ActionExecute),
			PreventHideAfterAction: true,
			Matcher:                plugin.ResultActionMatcher{Types: []plugin.ResultPayloadType{plugin.ResultPayloadFile, plugin.ResultPayloadDirectory}},
		},
		Handler: func(ctx context.Context, action plugin.ResultActionContext) {
			s.openPathPrompt(ctx, action.Payload.Path, action.Payload.Type == plugin.ResultPayloadDirectory)
		},
	})
	s.api.RegisterPluginTool(ctx, plugin.RegisterPluginToolOption{
		Tool: plugin.PluginToolDescriptor{
			Name:        ToolOpenAtDirectory,
			Description: "i18n:plugin_shell_tool_open_at_directory",
			InputSchema: map[string]any{
				"type":       "object",
				"properties": map[string]any{"working_directory": map[string]any{"type": "string"}},
				"required":   []any{"working_directory"},
			},
			OutputSchema: map[string]any{"type": "object"},
			Annotations:  plugin.PluginToolAnnotations{RequiresUI: true},
		},
		Handler: s.openAtDirectoryTool,
	})
	s.api.OnGetDynamicSetting(ctx, func(ctx context.Context, key string) definition.PluginSettingDefinitionItem {
		if key != shellDefaultWorkingDirectoryDetailSettingKey {
			return definition.PluginSettingDefinitionItem{}
		}
		return s.buildDefaultWorkingDirectoryDetailSetting(ctx)
	})

	err := s.historyManager.Init(ctx)
	if err != nil {
		s.api.Log(ctx, plugin.LogLevelError, fmt.Sprintf("Failed to initialize shell history: %s", diagnostic.ErrorKind(err)))
	}

	deleted, err := s.historyManager.EnforceMaxCount(ctx, 1000)
	if err != nil {
		s.api.Log(ctx, plugin.LogLevelError, fmt.Sprintf("Failed to enforce max history count: %s", diagnostic.ErrorKind(err)))
	} else if deleted > 0 {
		s.api.Log(ctx, plugin.LogLevelInfo, fmt.Sprintf("Deleted %d old shell history records", deleted))
	}
}

func diagnosticInterpreterLabel(interpreter string) string {
	if strings.ContainsAny(interpreter, `/\`) {
		return string(diagnostic.PathKind(interpreter))
	}
	return interpreter
}

func (s *ShellPlugin) openAtDirectoryTool(ctx context.Context, option plugin.InvokePluginToolHandlerOption) plugin.InvokePluginToolHandlerResult {
	workingDirectory, _ := option.Arguments["working_directory"].(string)
	workingDirectory = strings.TrimSpace(workingDirectory)
	if workingDirectory == "" {
		return plugin.InvokePluginToolHandlerResult{Error: &plugin.PluginToolError{Code: plugin.PluginToolErrorExecutionFailed, Message: "working directory is required"}}
	}
	resolvedDirectory, ok := s.resolveWorkingDirectory(ctx, workingDirectory, false)
	if !ok {
		return plugin.InvokePluginToolHandlerResult{Error: &plugin.PluginToolError{Code: plugin.PluginToolErrorExecutionFailed, Message: fmt.Sprintf("invalid working directory: %s", workingDirectory)}}
	}

	s.api.ChangeQuery(ctx, common.PlainQuery{
		QueryType: plugin.QueryTypeInput,
		QueryText: "> ",
		ContextData: common.ContextData{
			QueryContextWorkingDirectoryKey: resolvedDirectory,
		},
	})
	return plugin.InvokePluginToolHandlerResult{Output: map[string]any{}}
}

func (s *ShellPlugin) openPathPrompt(ctx context.Context, path string, isDir bool) {
	if !isDir {
		path = filepath.Dir(path)
	}
	if dir, ok := s.resolveWorkingDirectory(ctx, path, true); ok {
		s.api.ChangeQuery(ctx, common.PlainQuery{QueryType: plugin.QueryTypeInput, QueryText: "> ", ContextData: common.ContextData{QueryContextWorkingDirectoryKey: dir}})
	}
}

func (s *ShellPlugin) resolveExecutionWorkingDirectory(ctx context.Context, workingDirectory string, notify bool) string {
	if resolved, ok := s.resolveWorkingDirectory(ctx, s.effectiveWorkingDirectory(ctx, workingDirectory), notify); ok {
		if resolved != "" {
			s.rememberWorkingDirectory(ctx, resolved)
		}
		return resolved
	}
	return ""
}

func (s *ShellPlugin) resolveWorkingDirectory(ctx context.Context, workingDirectory string, notify bool) (string, bool) {
	workingDirectory = strings.TrimSpace(workingDirectory)
	if workingDirectory == "" {
		return "", true
	}

	cleaned, cleanErr := filepath.Abs(workingDirectory)
	if cleanErr != nil {
		cleaned = filepath.Clean(workingDirectory)
	}
	info, statErr := os.Stat(cleaned)
	if statErr != nil || !info.IsDir() {
		message := fmt.Sprintf("invalid shell working directory: %s", workingDirectory)
		if statErr != nil {
			message = fmt.Sprintf("%s (%s)", message, statErr.Error())
		}
		if s.api != nil {
			s.api.Log(ctx, plugin.LogLevelWarning, fmt.Sprintf("invalid shell working directory: pathKind=%s err=%s", diagnostic.PathKind(workingDirectory), diagnostic.ErrorKind(statErr)))
			if notify {
				s.api.ShowToastMsg(ctx, plugin.ShowToastMsgOption{Message: message})
			}
		}
		return "", false
	}

	return cleaned, true
}

// buildOpenInInteractiveShellAction switches/opens New Shell at the command's working directory.
func (s *ShellPlugin) buildOpenInInteractiveShellAction(data shellContextData) plugin.QueryResultAction {
	return plugin.QueryResultAction{
		Id:                     "open_in_interactive_shell",
		Name:                   "i18n:plugin_shell_open_in_interactive_shell",
		Icon:                   icons.Get(icons.ActionTerminal),
		PreventHideAfterAction: true,
		ContextData:            s.buildActionContextDataForCommand(data),
		Action: func(ctx context.Context, actionContext plugin.ActionContext) {
			currentData := shellContextDataFromActionContext(actionContext, data)
			dir := s.resolveExecutionWorkingDirectory(ctx, currentData.WorkingDirectory, true)
			s.restartInteractiveShell(dir)
			contextData := common.ContextData{}
			if dir != "" {
				contextData[QueryContextWorkingDirectoryKey] = dir
			}
			s.api.ChangeQuery(ctx, common.PlainQuery{
				QueryType:   plugin.QueryTypeInput,
				QueryText:   "> ",
				ContextData: contextData,
			})
		},
	}
}

func (s *ShellPlugin) buildEditCommandAction(data shellContextData) plugin.QueryResultAction {
	form := s.buildCommandEditForm(data.Title, data.Command, data.Interpreter, data.WorkingDirectory)
	if data.IsSavedCommand {
		form = s.buildSavedCommandEditForm(data)
	}

	return plugin.QueryResultAction{
		Id:                     "edit_command",
		Name:                   "i18n:plugin_shell_edit_command",
		Icon:                   icons.Get(icons.ActionEdit),
		Type:                   plugin.QueryResultActionTypeForm,
		PreventHideAfterAction: true,
		ContextData:            s.buildActionContextDataForCommand(data),
		Form:                   form,
		OnSubmit: func(ctx context.Context, actionContext plugin.FormActionContext) {
			currentData := shellContextDataFromActionContext(actionContext.ActionContext, data)
			nextData := shellContextData{
				Title:             strings.TrimSpace(actionContext.Values[shellFormTitleKey]),
				Command:           strings.TrimSpace(actionContext.Values[shellFormCommandKey]),
				Interpreter:       effectiveInterpreter(actionContext.Values[shellFormInterpreterKey], currentData.Interpreter),
				WorkingDirectory:  strings.TrimSpace(actionContext.Values[shellFormWorkingDirKey]),
				HistoryID:         currentData.HistoryID,
				IsSavedCommand:    currentData.IsSavedCommand,
				SavedCommandIndex: currentData.SavedCommandIndex,
			}
			if nextData.Command == "" {
				s.api.ShowToastMsg(ctx, plugin.ShowToastMsgOption{Message: "i18n:plugin_shell_command_body_required"})
				return
			}
			if currentData.IsSavedCommand {
				nextData.Interpreter = strings.TrimSpace(actionContext.Values[shellFormInterpreterKey])
				nextData.ShowInSelection = actionContext.Values[shellFormShowInSelectionKey] == "true"
				if err := s.updateConfiguredCommand(ctx, currentData.SavedCommandIndex, nextData); err != nil {
					s.api.Log(ctx, plugin.LogLevelError, fmt.Sprintf("Failed to update shell command: %s", diagnostic.ErrorKind(err)))
					s.api.ShowToastMsg(ctx, plugin.ShowToastMsgOption{Message: fmt.Sprintf(i18n.GetI18nManager().TranslateWox(ctx, "plugin_shell_command_update_failed"), err.Error())})
					return
				}
				s.api.ShowToastMsg(ctx, plugin.ShowToastMsgOption{Message: i18n.GetI18nManager().TranslateWox(ctx, "plugin_shell_command_updated")})
				s.api.RefreshQuery(ctx, plugin.RefreshQueryParam{PreserveSelectedIndex: true})
				return
			}
			util.Go(ctx, "execute edited shell command", func() {
				s.executeCommandWithUpdateResult(ctx, actionContext.ResultId, nextData)
			})
		},
	}
}

func (s *ShellPlugin) buildAddCommandAction(data shellContextData) plugin.QueryResultAction {
	return plugin.QueryResultAction{
		Id:                     "add_as_command",
		Name:                   "i18n:plugin_shell_add_as_command",
		Icon:                   icons.Get(icons.ActionAdd),
		Type:                   plugin.QueryResultActionTypeForm,
		PreventHideAfterAction: true,
		ContextData:            s.buildActionContextDataForCommand(data),
		Form:                   s.buildAddCommandForm(data.Title, data.Command, data.Interpreter, data.WorkingDirectory),
		OnSubmit: func(ctx context.Context, actionContext plugin.FormActionContext) {
			currentData := shellContextDataFromActionContext(actionContext.ActionContext, data)
			command := shellCommand{
				Alias:            strings.TrimSpace(actionContext.Values[shellFormTitleKey]),
				Command:          strings.TrimSpace(actionContext.Values[shellFormCommandKey]),
				Interpreter:      strings.TrimSpace(actionContext.Values[shellFormInterpreterKey]),
				WorkingDirectory: strings.TrimSpace(actionContext.Values[shellFormWorkingDirKey]),
				Silent:           actionContext.Values[shellFormSilentKey] == "true",
				ShowInSelection:  actionContext.Values[shellFormShowInSelectionKey] == "true",
			}
			if command.Command == "" {
				command.Command = currentData.Command
			}
			if command.Alias == "" || command.Command == "" {
				s.api.ShowToastMsg(ctx, plugin.ShowToastMsgOption{Message: "i18n:plugin_shell_command_required"})
				return
			}
			if err := s.addConfiguredCommand(ctx, command); err != nil {
				s.api.Log(ctx, plugin.LogLevelError, fmt.Sprintf("Failed to add shell command: %s", diagnostic.ErrorKind(err)))
				s.api.ShowToastMsg(ctx, plugin.ShowToastMsgOption{Message: fmt.Sprintf(i18n.GetI18nManager().TranslateWox(ctx, "plugin_shell_command_add_failed"), err.Error())})
				return
			}
			s.api.ShowToastMsg(ctx, plugin.ShowToastMsgOption{Message: i18n.GetI18nManager().TranslateWox(ctx, "plugin_shell_command_added")})
			s.api.RefreshQuery(ctx, plugin.RefreshQueryParam{PreserveSelectedIndex: true})
		},
	}
}

func (s *ShellPlugin) buildRunWithInterpreterAction(data shellContextData, template *shellCommandTemplate) plugin.QueryResultAction {
	return plugin.QueryResultAction{
		Id:                     "run_with_interpreter",
		Name:                   "i18n:plugin_shell_run_with_interpreter",
		Icon:                   icons.Get(icons.ActionCode),
		Type:                   plugin.QueryResultActionTypeForm,
		PreventHideAfterAction: true,
		ContextData:            s.buildActionContextDataForCommand(data),
		Form:                   s.buildRunWithInterpreterForm(data.Interpreter),
		OnSubmit: func(ctx context.Context, actionContext plugin.FormActionContext) {
			currentData := shellContextDataFromActionContext(actionContext.ActionContext, data)
			interpreter := effectiveInterpreter(actionContext.Values[shellFormInterpreterKey], currentData.Interpreter)
			if template != nil {
				command, _, missing := template.resolve(interpreter)
				if missing != "" {
					s.api.ShowToastMsg(ctx, plugin.ShowToastMsgOption{Message: fmt.Sprintf(s.api.GetTranslation(ctx, "plugin_shell_variable_unavailable"), missing)})
					return
				}
				currentData.Command = command
			}
			if strings.TrimSpace(currentData.Command) == "" {
				s.api.ShowToastMsg(ctx, plugin.ShowToastMsgOption{Message: "i18n:plugin_shell_command_body_required"})
				return
			}
			util.Go(ctx, "execute shell command with selected interpreter", func() {
				s.executeCommandWithUpdateResult(ctx, actionContext.ResultId, shellContextData{
					Title:            currentData.Title,
					Command:          currentData.Command,
					Interpreter:      interpreter,
					WorkingDirectory: currentData.WorkingDirectory,
					HistoryID:        currentData.HistoryID,
				})
			})
		},
	}
}

func (s *ShellPlugin) buildChangeWorkingDirectoryAction(data shellContextData, triggerKeyword string) plugin.QueryResultAction {
	contextData := s.buildActionContextDataForCommand(data)
	if keyword := strings.TrimSpace(triggerKeyword); keyword != "" {
		contextData[shellActionTriggerKeywordKey] = keyword
	}
	return plugin.QueryResultAction{
		Id:                     "change_working_directory",
		Name:                   "i18n:plugin_shell_change_working_directory",
		Icon:                   icons.Get(icons.ActionOpenContainingFolder),
		Type:                   plugin.QueryResultActionTypeForm,
		PreventHideAfterAction: true,
		ContextData:            contextData,
		Form:                   s.buildChangeWorkingDirectoryForm(data.WorkingDirectory),
		OnSubmit: func(ctx context.Context, actionContext plugin.FormActionContext) {
			currentData := shellContextDataFromActionContext(actionContext.ActionContext, data)
			path := strings.TrimSpace(actionContext.Values[shellFormWorkingDirKey])
			resolved, ok := s.resolveWorkingDirectory(ctx, path, true)
			if !ok || resolved == "" {
				if path == "" {
					s.api.ShowToastMsg(ctx, plugin.ShowToastMsgOption{Message: "i18n:plugin_shell_working_directory_required"})
				}
				return
			}
			keyword := strings.TrimSpace(actionContext.ContextData[shellActionTriggerKeywordKey])
			if keyword == "" {
				keyword = triggerKeyword
			}
			s.applyWorkingDirectoryToQuery(ctx, keyword, currentData.Command, resolved)
		},
	}
}

func (s *ShellPlugin) buildChangeWorkingDirectoryForm(workingDirectory string) definition.PluginSettingDefinitions {
	return definition.PluginSettingDefinitions{
		{
			Type: definition.PluginSettingDefinitionTypeDirPath,
			Value: &definition.PluginSettingValueDirPath{
				Key:          shellFormWorkingDirKey,
				Label:        "i18n:plugin_shell_form_working_directory",
				DefaultValue: strings.TrimSpace(workingDirectory),
				Tooltip:      "i18n:plugin_shell_change_working_directory_tooltip",
				Validators:   requiredTextValidator(),
			},
		},
	}
}

func (s *ShellPlugin) applyWorkingDirectoryToQuery(ctx context.Context, triggerKeyword string, command string, workingDirectory string) {
	s.api.ChangeQuery(ctx, common.PlainQuery{
		QueryType: plugin.QueryTypeInput,
		QueryText: shellQueryText(triggerKeyword, command),
		ContextData: common.ContextData{
			QueryContextWorkingDirectoryKey: workingDirectory,
		},
	})
}

func shellQueryText(triggerKeyword string, command string) string {
	keyword := strings.TrimSpace(triggerKeyword)
	if keyword == "" {
		keyword = ">"
	}
	command = strings.TrimSpace(command)
	if command == "" {
		return keyword + " "
	}
	return keyword + " " + command
}

func (s *ShellPlugin) buildDeleteConfiguredCommandAction(data shellContextData) plugin.QueryResultAction {
	return plugin.QueryResultAction{
		Id:                     "delete_command",
		Name:                   "i18n:plugin_shell_delete_command",
		Icon:                   icons.Get(icons.ActionDelete),
		PreventHideAfterAction: true,
		ContextData:            s.buildActionContextDataForCommand(data),
		Action: func(ctx context.Context, actionContext plugin.ActionContext) {
			currentData := shellContextDataFromActionContext(actionContext, data)
			if !currentData.IsSavedCommand {
				return
			}
			if !s.api.Confirm(ctx, plugin.ConfirmOption{
				Title:        "i18n:plugin_shell_delete_command",
				Message:      currentData.Title,
				ConfirmLabel: "i18n:plugin_shell_delete",
				Destructive:  true,
			}).Confirmed {
				return
			}
			if err := s.deleteConfiguredCommand(ctx, currentData); err != nil {
				s.api.Log(ctx, plugin.LogLevelError, fmt.Sprintf("Failed to delete shell command: %s", diagnostic.ErrorKind(err)))
				s.api.ShowToastMsg(ctx, plugin.ShowToastMsgOption{Message: fmt.Sprintf(i18n.GetI18nManager().TranslateWox(ctx, "plugin_shell_command_delete_failed"), err.Error())})
				return
			}
			s.api.ShowToastMsg(ctx, plugin.ShowToastMsgOption{Message: i18n.GetI18nManager().TranslateWox(ctx, "plugin_shell_command_deleted")})
			s.api.RefreshQuery(ctx, plugin.RefreshQueryParam{PreserveSelectedIndex: false})
		},
	}
}

func (s *ShellPlugin) buildRunWithInterpreterForm(interpreter string) definition.PluginSettingDefinitions {
	return definition.PluginSettingDefinitions{
		{
			Type: definition.PluginSettingDefinitionTypeSelect,
			Value: &definition.PluginSettingValueSelect{
				Key:          shellFormInterpreterKey,
				Label:        "i18n:plugin_shell_form_interpreter",
				DefaultValue: effectiveInterpreter(interpreter, ""),
				Options:      getInterpreterOptions(),
			},
		},
	}
}

func (s *ShellPlugin) buildCommandEditForm(title string, command string, interpreter string, workingDirectory string) definition.PluginSettingDefinitions {
	defaultTitle := strings.TrimSpace(title)
	if defaultTitle == "" {
		defaultTitle = commandDisplayTitle(command)
	}
	return definition.PluginSettingDefinitions{
		{
			Type: definition.PluginSettingDefinitionTypeTextBox,
			Value: &definition.PluginSettingValueTextBox{
				Key:          shellFormTitleKey,
				Label:        "i18n:plugin_shell_form_title",
				DefaultValue: defaultTitle,
				Tooltip:      "i18n:plugin_shell_form_title_tooltip",
			},
		},
		{
			Type: definition.PluginSettingDefinitionTypeSelect,
			Value: &definition.PluginSettingValueSelect{
				Key:          shellFormInterpreterKey,
				Label:        "i18n:plugin_shell_form_interpreter",
				DefaultValue: effectiveInterpreter(interpreter, ""),
				Options:      getInterpreterOptions(),
			},
		},
		{
			Type: definition.PluginSettingDefinitionTypeTextBox,
			Value: &definition.PluginSettingValueTextBox{
				Key:          shellFormCommandKey,
				Label:        "i18n:plugin_shell_form_command",
				DefaultValue: command,
				MaxLines:     5,
				Validators:   requiredTextValidator(),
			},
		},
		{
			Type: definition.PluginSettingDefinitionTypeTextBox,
			Value: &definition.PluginSettingValueTextBox{
				Key:          shellFormWorkingDirKey,
				Label:        "i18n:plugin_shell_form_working_directory",
				DefaultValue: strings.TrimSpace(workingDirectory),
				Tooltip:      "i18n:plugin_shell_form_working_directory_tooltip",
			},
		},
	}
}

func (s *ShellPlugin) buildSavedCommandEditForm(data shellContextData) definition.PluginSettingDefinitions {
	defaultTitle := strings.TrimSpace(data.Title)
	if defaultTitle == "" {
		defaultTitle = commandDisplayTitle(data.Command)
	}
	return definition.PluginSettingDefinitions{
		{
			Type: definition.PluginSettingDefinitionTypeTextBox,
			Value: &definition.PluginSettingValueTextBox{
				Key:          shellFormTitleKey,
				Label:        "i18n:plugin_shell_form_command_title",
				DefaultValue: defaultTitle,
				Validators:   requiredTextValidator(),
			},
		},
		{
			Type: definition.PluginSettingDefinitionTypeSelect,
			Value: &definition.PluginSettingValueSelect{
				Key:          shellFormInterpreterKey,
				Label:        "i18n:plugin_shell_form_interpreter",
				DefaultValue: strings.TrimSpace(data.Interpreter),
				Options:      getCommandInterpreterOptions(),
			},
		},
		{
			Type: definition.PluginSettingDefinitionTypeTextBox,
			Value: &definition.PluginSettingValueTextBox{
				Key:          shellFormCommandKey,
				Label:        "i18n:plugin_shell_form_command",
				DefaultValue: data.Command,
				MaxLines:     5,
				Validators:   requiredTextValidator(),
			},
		},
		{
			Type: definition.PluginSettingDefinitionTypeTextBox,
			Value: &definition.PluginSettingValueTextBox{
				Key:          shellFormWorkingDirKey,
				Label:        "i18n:plugin_shell_form_working_directory",
				DefaultValue: strings.TrimSpace(data.WorkingDirectory),
				Tooltip:      "i18n:plugin_shell_form_working_directory_tooltip",
			},
		},
		{
			Type: definition.PluginSettingDefinitionTypeCheckBox,
			Value: &definition.PluginSettingValueCheckBox{
				Key:          shellFormShowInSelectionKey,
				Label:        "i18n:plugin_shell_command_show_in_selection",
				Tooltip:      "i18n:plugin_shell_command_show_in_selection_tooltip",
				DefaultValue: strconv.FormatBool(data.ShowInSelection),
			},
		},
	}
}

func (s *ShellPlugin) buildAddCommandForm(title string, command string, interpreter string, workingDirectory string) definition.PluginSettingDefinitions {
	fields := s.buildSavedCommandEditForm(shellContextData{Title: title, Command: command, Interpreter: interpreter, WorkingDirectory: workingDirectory})
	return append(fields, definition.PluginSettingDefinitionItem{
		Type: definition.PluginSettingDefinitionTypeCheckBox,
		Value: &definition.PluginSettingValueCheckBox{
			Key: shellFormSilentKey, Label: "i18n:plugin_shell_command_silent",
			DefaultValue: "false", Tooltip: "i18n:plugin_shell_command_silent_tooltip",
		},
	})
}

func (s *ShellPlugin) addConfiguredCommand(ctx context.Context, command shellCommand) error {
	commands := s.loadCommands(ctx)
	commands = append(commands, command)
	return s.saveConfiguredCommands(ctx, commands)
}

func (s *ShellPlugin) updateConfiguredCommand(ctx context.Context, commandIndex int, data shellContextData) error {
	commands := s.loadCommands(ctx)
	if commandIndex < 0 || commandIndex >= len(commands) {
		return fmt.Errorf("command index out of range: %d", commandIndex)
	}

	commands[commandIndex].ShowInSelection = data.ShowInSelection
	commands[commandIndex].Alias = strings.TrimSpace(data.Title)
	commands[commandIndex].Command = strings.TrimSpace(data.Command)
	commands[commandIndex].Interpreter = strings.TrimSpace(data.Interpreter)
	commands[commandIndex].WorkingDirectory = strings.TrimSpace(data.WorkingDirectory)
	if commands[commandIndex].Alias == "" || commands[commandIndex].Command == "" {
		return fmt.Errorf("command title and command cannot be empty")
	}

	return s.saveConfiguredCommands(ctx, commands)
}

func (s *ShellPlugin) deleteConfiguredCommand(ctx context.Context, data shellContextData) error {
	commandIndex := data.SavedCommandIndex
	commands := s.loadCommands(ctx)
	if commandIndex < 0 || commandIndex >= len(commands) {
		return fmt.Errorf("command index out of range: %d", commandIndex)
	}

	// A settings edit may have moved a different command into the selected slot.
	if cmd := commands[commandIndex]; cmd.Alias != data.Title || cmd.Command != data.Command {
		return fmt.Errorf("saved command changed")
	}
	commands = append(commands[:commandIndex], commands[commandIndex+1:]...)
	return s.saveConfiguredCommands(ctx, commands)
}

func (s *ShellPlugin) saveConfiguredCommands(ctx context.Context, commands []shellCommand) error {
	if err := validateShellCommandAliases(ctx, commands); err != nil {
		return err
	}

	data, err := json.Marshal(commands)
	if err != nil {
		return err
	}
	s.api.SaveSetting(ctx, shellCommandsSettingKey, string(data), true)
	return nil
}

func (s *ShellPlugin) refreshCommandActionForms(actions []plugin.QueryResultAction, data shellContextData) {
	for i := range actions {
		switch actions[i].Id {
		case "edit_command":
			if actions[i].ContextData != nil {
				if _, ok := actions[i].ContextData[shellActionCommandIndexKey]; ok {
					currentData := shellContextDataFromActionContext(plugin.ActionContext{ContextData: actions[i].ContextData}, data)
					actions[i].Form = s.buildSavedCommandEditForm(currentData)
					continue
				}
			}
			actions[i].Form = s.buildCommandEditForm(data.Title, data.Command, data.Interpreter, data.WorkingDirectory)
		case "add_as_command":
			actions[i].Form = s.buildAddCommandForm(data.Title, data.Command, data.Interpreter, data.WorkingDirectory)
		case "run_with_interpreter":
			actions[i].Form = s.buildRunWithInterpreterForm(data.Interpreter)
		case "change_working_directory":
			actions[i].Form = s.buildChangeWorkingDirectoryForm(data.WorkingDirectory)
		}
	}
}

func (s *ShellPlugin) buildCommandLastRunSubtitle(ctx context.Context, title string, interpreter string, workingDirectory string) string {
	if s.historyManager == nil {
		return i18n.GetI18nManager().TranslateWox(ctx, "plugin_shell_command_never_executed")
	}
	history, err := s.historyManager.GetLatestCommandRun(ctx, strings.TrimSpace(title), strings.TrimSpace(interpreter), strings.TrimSpace(workingDirectory))
	if err != nil || history == nil || history.StartTime <= 0 {
		return i18n.GetI18nManager().TranslateWox(ctx, "plugin_shell_command_never_executed")
	}

	if history.Status == "running" && s.isHistorySessionRunning(history) {
		return s.formatRunningElapsedSubtitle(ctx, time.Duration(util.GetSystemTimestamp()-history.StartTime)*time.Millisecond)
	}

	lastRun := time.Unix(history.StartTime/1000, 0).Format("2006-01-02 15:04:05")
	return fmt.Sprintf(i18n.GetI18nManager().TranslateWox(ctx, "plugin_shell_command_last_run"), lastRun)
}

func (s *ShellPlugin) buildGlobalCommandTails(ctx context.Context, interpreter string, workingDirectory string, background bool) []plugin.QueryResultTail {
	tails := []plugin.QueryResultTail{
		{
			Type:    plugin.QueryResultTailTypeText,
			Text:    strings.TrimSpace(interpreter),
			Tooltip: i18n.GetI18nManager().TranslateWox(ctx, "plugin_shell_property_interpreter"),
		},
	}

	if strings.TrimSpace(workingDirectory) != "" {
		tails = append(tails, plugin.QueryResultTail{
			Type:    plugin.QueryResultTailTypeText,
			Text:    middleEllipsis(workingDirectory, 28),
			Tooltip: strings.TrimSpace(workingDirectory),
		})
	}

	if background {
		tails = append(tails, plugin.QueryResultTail{
			Type:    plugin.QueryResultTailTypeText,
			Text:    i18n.GetI18nManager().TranslateWox(ctx, "plugin_shell_execute_background"),
			Tooltip: i18n.GetI18nManager().TranslateWox(ctx, "plugin_shell_property_execution_mode"),
		})
	}
	return tails
}

func (s *ShellPlugin) buildHistoryTails(ctx context.Context, status string) []plugin.QueryResultTail {
	if status != "running" {
		return nil
	}
	size := 10.0

	return []plugin.QueryResultTail{{
		Type:        plugin.QueryResultTailTypeImage,
		Image:       icons.Get(icons.StatusRunning),
		ImageWidth:  &size,
		ImageHeight: &size,
		Tooltip:     s.statusText(ctx, status),
	}}
}

// queryHistory returns unified per-command history rows (optionally filtered by search keyword).
func (s *ShellPlugin) queryHistory(ctx context.Context, query plugin.Query, search string, interpreter string) []plugin.QueryResult {
	s.initSessionStores()
	if s.historyManager == nil {
		return nil
	}

	histories, err := s.historyManager.SearchHistory(ctx, search, 10)
	if err != nil {
		s.api.Log(ctx, plugin.LogLevelError, fmt.Sprintf("Failed to get history: %s", diagnostic.ErrorKind(err)))
		return nil
	}
	if len(histories) == 0 {
		return nil
	}

	now := time.Now()
	queryCtx := detachedQueryContext(ctx, query.SessionId, query.Id)
	var results []plugin.QueryResult
	for _, history := range histories {
		liveSessionID := ""
		if sid, ok := s.historySessions.Load(history.ID); ok {
			liveSessionID = sid
		} else if history.SessionID != "" {
			if _, ok := s.commandSessions.Load(history.SessionID); ok {
				liveSessionID = history.SessionID
			}
		}

		historyInterpreter := effectiveInterpreter(history.Interpreter, interpreter)
		historyContextData := shellContextData{
			Title:            history.Title,
			Command:          history.Command,
			Interpreter:      historyInterpreter,
			WorkingDirectory: history.WorkingDirectory,
			HistoryID:        history.ID,
			FromHistory:      true,
			Background:       history.Background,
		}

		resultID := ""
		// Reconcile stale "running" records left behind by a previous Wox process,
		// and bind live running history rows so elapsed-time ticks and exit updates sync them.
		if history.Status == "running" {
			var liveRunning bool
			if liveSessionID != "" {
				if cs, ok := s.commandSessions.Load(liveSessionID); ok {
					candidateID := uuid.NewString()
					running, status, exitCode, _ := cs.snapshotAndBind(shellResultBinding{
						ctx:        queryCtx,
						resultID:   candidateID,
						data:       historyContextData,
						registered: now,
					})
					liveRunning = running
					if running {
						resultID = candidateID
						s.resultSessions.Store(resultID, liveSessionID)
						s.ensureSessionUpdater(cs)
					} else if status != "" {
						history.Status = status
						history.ExitCode = exitCode
					}
				}
			}
			if !liveRunning && history.Status == "running" {
				history.Status = "failed"
				history.ExitCode = -1
				history.EndTime = util.GetSystemTimestamp()
				history.Duration = history.EndTime - history.StartTime
				if err := s.historyManager.UpdateStatus(ctx, history.ID, "failed", -1, history.EndTime, history.Duration); err != nil {
					s.api.Log(ctx, plugin.LogLevelError, fmt.Sprintf("Failed to update history status: %s", diagnostic.ErrorKind(err)))
				}
			}
		}

		title := s.buildSessionTitle(ctx, displayTitleForCommand(shellContextData{Title: history.Title, Command: history.Command}), history.Status)
		subTitle := time.Unix(history.StartTime/1000, 0).Format("2006-01-02 15:04:05")
		if history.Status == "running" {
			subTitle = s.formatRunningElapsedSubtitle(ctx, time.Duration(util.GetSystemTimestamp()-history.StartTime)*time.Millisecond)
		}

		actionCtxData := s.buildActionContextData(liveSessionID, history.ID, history.Command, historyInterpreter, history.Title, history.WorkingDirectory)

		// Default Enter action: Stop when running, Re-execute otherwise.
		var primaryAction plugin.QueryResultAction
		if history.Status == "running" {
			primaryAction = plugin.QueryResultAction{
				Id:                     "stop",
				Name:                   "i18n:plugin_shell_stop",
				Icon:                   icons.Get(icons.ActionTerminate),
				IsDefault:              true,
				PreventHideAfterAction: true,
				ContextData:            actionCtxData,
				Action: func(ctx context.Context, actionContext plugin.ActionContext) {
					currentData := shellContextDataFromActionContext(actionContext, historyContextData)
					if s.stopSessionByHistoryID(ctx, currentData.HistoryID) {
						return
					}
					util.Go(ctx, "re-execute shell command from history", func() {
						s.executeCommandWithUpdateResult(ctx, actionContext.ResultId, currentData)
					})
				},
			}
		} else {
			primaryAction = plugin.QueryResultAction{
				Id:                     "reexecute",
				Name:                   "i18n:plugin_shell_reexecute",
				Icon:                   icons.Get(icons.ActionUpdate),
				IsDefault:              true,
				PreventHideAfterAction: true,
				ContextData:            actionCtxData,
				Action: func(ctx context.Context, actionContext plugin.ActionContext) {
					currentData := shellContextDataFromActionContext(actionContext, historyContextData)
					if s.stopSessionByHistoryID(ctx, currentData.HistoryID) {
						return
					}
					util.Go(ctx, "re-execute shell command from history", func() {
						s.executeCommandWithUpdateResult(ctx, actionContext.ResultId, currentData)
					})
				},
			}
		}

		actions := []plugin.QueryResultAction{
			primaryAction,
			{
				Id:                     "execute_background",
				Name:                   "i18n:plugin_shell_execute_background",
				Icon:                   icons.Get(icons.ActionExecuteBackground),
				PreventHideAfterAction: false,
				Hotkey:                 util.PrimaryHotkey("enter"),
				ContextData:            actionCtxData,
				Action: func(ctx context.Context, actionContext plugin.ActionContext) {
					currentData := shellContextDataFromActionContext(actionContext, historyContextData)
					util.Go(ctx, "execute shell command in background", func() {
						s.executeCommandInBackground(ctx, currentData)
					})
				},
			},
		}
		if interactive.Available {
			actions = append(actions, s.buildOpenInInteractiveShellAction(historyContextData))
		}
		actions = s.appendExecuteAsAdministratorAction(actions, historyContextData)
		actions = append(actions,
			s.buildOpenInSystemTerminalAction(historyContextData),
			s.buildEditCommandAction(historyContextData),
			s.buildAddCommandAction(historyContextData),
			s.buildRunWithInterpreterAction(historyContextData, nil),
			s.buildChangeWorkingDirectoryAction(historyContextData, query.TriggerKeyword),
			plugin.QueryResultAction{
				Id:                     "delete",
				Name:                   "i18n:plugin_shell_delete",
				Icon:                   icons.Get(icons.ActionDelete),
				PreventHideAfterAction: true,
				ContextData:            actionCtxData,
				Action: func(ctx context.Context, actionContext plugin.ActionContext) {
					s.finishSessionDeletion(ctx, s.deleteSessionResources(ctx, history.ID, liveSessionID, actionContext.ResultId))
				},
			},
		)

		previewOpts := interactive.Options{
			Mode:        interactive.PreviewModeHistory,
			HistoryID:   history.ID,
			SessionID:   liveSessionID,
			Command:     history.Command,
			Interpreter: historyInterpreter,
			Directory:   history.WorkingDirectory,
			Status:      history.Status,
		}
		if liveSessionID != "" {
			previewOpts.Mode = interactive.PreviewModeSession
		}
		group, groupScore := shellhistory.Group(time.UnixMilli(history.StartTime), now)

		results = append(results, plugin.QueryResult{
			Id:          resultID,
			Title:       title,
			SubTitle:    subTitle,
			IdentityKey: history.ID,
			Icon:        shellIcon,
			Tails:       s.buildHistoryTails(ctx, history.Status),
			Score:       max(0, history.StartTime),
			Group:       group,
			GroupScore:  groupScore,
			Preview:     s.buildShellPreview(ctx, previewOpts, historyContextData),
			Actions:     actions,
			Restore:     shellCommandRestore(history.Command, historyInterpreter, history.WorkingDirectory, history.Title, ""),
		})
	}

	return results
}

func (s *ShellPlugin) Query(ctx context.Context, query plugin.Query) plugin.QueryResponse {
	s.initSessionStores()
	interpreter := ""
	if s.api != nil {
		interpreter = s.api.GetSetting(ctx, shellInterpreterSettingKey)
	}
	if interpreter == "" {
		interpreter = getDefaultInterpreter()
	}

	if query.Type == plugin.QueryTypeSelection {
		if query.Selection.IsEmpty() {
			return plugin.QueryResponse{}
		}
		// A drop or selection hotkey supplies its own payload, which can differ from the active-window snapshot.
		query.QueryVariables = maps.Clone(query.QueryVariables)
		delete(query.QueryVariables, plugin.QueryVariableSelectedText)
		switch query.Selection.Type {
		case selection.SelectionTypeText:
			if query.QueryVariables == nil {
				query.QueryVariables = make(map[string]string)
			}
			query.QueryVariables[plugin.QueryVariableSelectedText] = query.Selection.Text
		case selection.SelectionTypeFile:
		default:
			return plugin.QueryResponse{}
		}
		query.Search = ""
		results := s.queryCommands(ctx, query, interpreter)
		var path string
		if query.Selection.Type == selection.SelectionTypeFile && len(query.Selection.FilePaths) == 1 {
			path = query.Selection.FilePaths[0]
		} else if query.Selection.Type == selection.SelectionTypeText && filepath.IsAbs(strings.TrimSpace(query.Selection.Text)) {
			path = strings.TrimSpace(query.Selection.Text)
		}
		if path != "" {
			if info, err := os.Stat(path); err == nil {
				name := "i18n:plugin_shell_execute_command_here"
				icon := icons.Get(icons.ActionExecute)
				results = append(results, plugin.QueryResult{
					Title: name,
					Icon:  icon,
					Actions: []plugin.QueryResultAction{{
						Name:                   name,
						Icon:                   icon,
						PreventHideAfterAction: true,
						Action: func(c context.Context, _ plugin.ActionContext) {
							s.openPathPrompt(c, path, info.IsDir())
						},
					}},
				})
			}
		}
		return plugin.NewQueryResponse(results)
	}

	if query.IsGlobalQuery() {
		return plugin.NewQueryResponse(s.queryCommands(ctx, query, interpreter))
	}

	command := strings.TrimSpace(query.Search)
	workingDirectory := s.effectiveWorkingDirectory(ctx, query.ContextData[QueryContextWorkingDirectoryKey])

	if command == "" {
		var results []plugin.QueryResult
		if interactive.Available {
			shellInterp := interactiveShellInterpreter(interpreter)
			data := shellContextData{Interpreter: shellInterp, WorkingDirectory: workingDirectory}
			results = append(results, plugin.QueryResult{
				Title:      "i18n:plugin_shell_interactive_shell",
				Icon:       shellIcon,
				Score:      2000,
				GroupScore: 200,
				Preview: s.buildShellPreview(ctx, interactive.Options{
					Mode:        interactive.PreviewModeInteractive,
					SessionID:   s.currentInteractiveID(),
					Interpreter: shellInterp,
					Directory:   workingDirectory,
				}, data),
				Actions: []plugin.QueryResultAction{
					{
						Id:                     interactive.FocusActionID,
						Name:                   "i18n:plugin_shell_interactive_open",
						Icon:                   icons.Get(icons.ActionTerminal),
						IsDefault:              true,
						PreventHideAfterAction: true,
						Action:                 func(context.Context, plugin.ActionContext) {},
					},
					{
						Id:                     "restart_interactive_shell",
						Name:                   "i18n:plugin_shell_interactive_restart",
						Icon:                   icons.Get(icons.ActionUpdate),
						PreventHideAfterAction: true,
						Action: func(ctx context.Context, _ plugin.ActionContext) {
							s.restartInteractiveShell(workingDirectory)
							s.api.RefreshQuery(ctx, plugin.RefreshQueryParam{PreserveSelectedIndex: true})
						},
					},
					s.buildOpenInSystemTerminalAction(data),
					s.buildChangeWorkingDirectoryAction(data, query.TriggerKeyword),
				},
			})
		}
		results = append(results, s.queryCommands(ctx, query, interpreter)...)
		results = append(results, s.queryHistory(ctx, query, "", interpreter)...)
		return plugin.NewQueryResponse(results)
	}

	results := []plugin.QueryResult{s.buildDirectExecuteResult(ctx, command, interpreter, workingDirectory, query.TriggerKeyword)}
	results = append(results, s.queryCommands(ctx, query, interpreter)...)
	results = append(results, s.queryHistory(ctx, query, command, interpreter)...)
	return plugin.NewQueryResponse(results)
}

func (s *ShellPlugin) buildDirectExecuteResult(ctx context.Context, command string, interpreter string, workingDirectory string, triggerKeyword string) plugin.QueryResult {
	contextData := shellContextData{
		Command:          command,
		Interpreter:      interpreter,
		WorkingDirectory: workingDirectory,
		FromHistory:      false,
	}
	subtitle := fmt.Sprintf(i18n.GetI18nManager().TranslateWox(ctx, "plugin_shell_execute_with"), interpreter, command)
	actionCtxData := s.buildActionContextData("", "", command, interpreter, "", workingDirectory)

	actions := []plugin.QueryResultAction{
		{
			Id:                     "execute",
			Name:                   "i18n:plugin_shell_execute",
			Icon:                   icons.Get(icons.ActionExecute),
			IsDefault:              true,
			PreventHideAfterAction: true,
			ContextData:            actionCtxData,
			Action: func(ctx context.Context, actionContext plugin.ActionContext) {
				if s.stopSessionByResultID(ctx, actionContext.ResultId) {
					return
				}
				currentData := shellContextDataFromActionContext(actionContext, contextData)
				util.Go(ctx, "execute shell command", func() {
					s.executeCommandWithUpdateResult(ctx, actionContext.ResultId, currentData)
				})
			},
		},
		{
			Id:                     "execute_background",
			Name:                   "i18n:plugin_shell_execute_background",
			Icon:                   icons.Get(icons.ActionExecuteBackground),
			PreventHideAfterAction: false,
			Hotkey:                 util.PrimaryHotkey("enter"),
			ContextData:            actionCtxData,
			Action: func(ctx context.Context, actionContext plugin.ActionContext) {
				currentData := shellContextDataFromActionContext(actionContext, contextData)
				util.Go(ctx, "execute shell command in background", func() {
					s.executeCommandInBackground(ctx, currentData)
				})
			},
		},
	}
	if interactive.Available {
		actions = append(actions, s.buildOpenInInteractiveShellAction(contextData))
	}
	actions = s.appendExecuteAsAdministratorAction(actions, contextData)
	actions = append(actions, s.buildOpenInSystemTerminalAction(contextData))
	actions = append(actions, plugin.QueryResultAction{
		Id:                     "stop",
		Name:                   "i18n:plugin_shell_stop",
		Icon:                   icons.Get(icons.ActionTerminate),
		PreventHideAfterAction: true,
		ContextData:            actionCtxData,
		Action: func(ctx context.Context, actionContext plugin.ActionContext) {
			s.stopSessionByResultID(ctx, actionContext.ResultId)
		},
	})
	actions = append(actions, s.buildEditCommandAction(contextData), s.buildAddCommandAction(contextData), s.buildRunWithInterpreterAction(contextData, nil), s.buildChangeWorkingDirectoryAction(contextData, triggerKeyword))
	actions = append(actions,
		plugin.QueryResultAction{
			Id:                     "reexecute",
			Name:                   "i18n:plugin_shell_reexecute",
			Icon:                   icons.Get(icons.ActionUpdate),
			PreventHideAfterAction: true,
			ContextData:            actionCtxData,
			Action: func(ctx context.Context, actionContext plugin.ActionContext) {
				if s.stopSessionByResultID(ctx, actionContext.ResultId) {
					return
				}
				currentData := shellContextDataFromActionContext(actionContext, contextData)
				util.Go(ctx, "re-execute shell command", func() {
					s.executeCommandWithUpdateResult(ctx, actionContext.ResultId, currentData)
				})
			},
		},
		plugin.QueryResultAction{
			Id:                     "delete",
			Name:                   "i18n:plugin_shell_delete",
			Icon:                   icons.Get(icons.ActionDelete),
			PreventHideAfterAction: true,
			ContextData:            actionCtxData,
			Action: func(ctx context.Context, actionContext plugin.ActionContext) {
				s.finishSessionDeletion(ctx, s.deleteSessionByActionContext(ctx, actionContext))
			},
		},
	)

	return plugin.QueryResult{
		Title:       command,
		SubTitle:    subtitle,
		Icon:        shellIcon,
		Score:       10000,
		GroupScore:  300,
		IdentityKey: savedCommandIdentityKey(command, interpreter, workingDirectory),
		Preview: s.buildShellPreview(ctx, interactive.Options{
			Mode:        interactive.PreviewModeStatic,
			Command:     command,
			Interpreter: interpreter,
			Directory:   workingDirectory,
			Status:      "idle",
			Text:        "$ " + command,
		}, contextData),
		Actions: actions,
		Restore: shellCommandRestore(command, interpreter, workingDirectory, "", ""),
	}
}

func (s *ShellPlugin) loadCommands(ctx context.Context) []shellCommand {
	if s.api == nil {
		return nil
	}
	commandsJson := s.api.GetSetting(ctx, shellCommandsSettingKey)
	if commandsJson == "" {
		return nil
	}

	var commands []shellCommand
	err := json.Unmarshal([]byte(commandsJson), &commands)
	if err != nil {
		s.api.Log(ctx, plugin.LogLevelError, fmt.Sprintf("Failed to unmarshal shell commands: %s", diagnostic.ErrorKind(err)))
		return nil
	}

	return commands
}

// queryCommands returns saved commands available in the current query.
func (s *ShellPlugin) queryCommands(ctx context.Context, query plugin.Query, interpreter string) []plugin.QueryResult {
	s.initSessionStores()
	commands := s.loadCommands(ctx)
	if len(commands) == 0 {
		return nil
	}

	global := query.IsGlobalQuery()
	search := strings.TrimSpace(query.Search)
	if search == "" && global {
		return nil
	}

	parts := strings.SplitN(search, " ", 2)
	searchAlias := strings.ToLower(parts[0])
	searchLower := strings.ToLower(search)
	queryParam := ""
	if len(parts) > 1 {
		queryParam = parts[1]
	}

	var results []plugin.QueryResult
	for commandIndex, cmd := range commands {
		if cmd.Disabled || cmd.Alias == "" || cmd.Command == "" || (query.Type == plugin.QueryTypeSelection && !cmd.ShowInSelection) {
			continue
		}

		aliasLower := strings.ToLower(cmd.Alias)
		if search != "" {
			if global {
				if !strings.HasPrefix(aliasLower, searchAlias) {
					continue
				}
			} else {
				if !strings.HasPrefix(aliasLower, searchAlias) &&
					!strings.Contains(aliasLower, searchLower) &&
					!strings.Contains(strings.ToLower(cmd.Command), searchLower) {
					continue
				}
			}
		}

		commandInterpreter := effectiveInterpreter(cmd.Interpreter, interpreter)
		savedCommandData := shellContextData{
			Title:             cmd.Alias,
			Command:           cmd.Command,
			Interpreter:       strings.TrimSpace(cmd.Interpreter),
			WorkingDirectory:  strings.TrimSpace(cmd.WorkingDirectory),
			FromHistory:       false,
			IsSavedCommand:    true,
			SavedCommandIndex: commandIndex,
			ShowInSelection:   cmd.ShowInSelection,
		}

		var selectedFiles []string
		if query.Type == plugin.QueryTypeSelection && query.Selection.Type == selection.SelectionTypeFile {
			selectedFiles = query.Selection.FilePaths
		}
		template := shellCommandTemplate{command: cmd, input: queryParam, variables: query.QueryVariables, files: selectedFiles}
		finalCommand, workingDirectory, missing := template.resolve(commandInterpreter)
		if missing != "" {
			if query.Type == plugin.QueryTypeSelection {
				continue
			}
			missingMsg := fmt.Sprintf(s.api.GetTranslation(ctx, "plugin_shell_variable_unavailable"), missing)
			previewData := shellContextData{Title: cmd.Alias, Command: cmd.Command, Interpreter: commandInterpreter, WorkingDirectory: cmd.WorkingDirectory, Background: cmd.Silent}
			result := plugin.QueryResult{
				Title:    cmd.Alias,
				SubTitle: missingMsg,
				Icon:     shellIcon,
				Score:    100 + int64(len(commands)-commandIndex),
				Preview: s.buildShellPreview(ctx, interactive.Options{
					Mode:        interactive.PreviewModeStatic,
					Command:     cmd.Command,
					Interpreter: commandInterpreter,
					Directory:   cmd.WorkingDirectory,
					Status:      "idle",
					Text:        "$ " + cmd.Command + "\n\n" + missingMsg,
				}, previewData),
				Actions: []plugin.QueryResultAction{s.buildEditCommandAction(savedCommandData), s.buildDeleteConfiguredCommandAction(savedCommandData)},
			}
			if !global {
				result.Group = "i18n:plugin_shell_commands"
				result.GroupScore = 100
			}
			results = append(results, result)
			continue
		}

		savedKey := savedCommandIdentityKey(cmd.Alias, commandInterpreter, savedCommandData.WorkingDirectory)
		contextData := shellContextData{
			Title:            cmd.Alias,
			Command:          finalCommand,
			Interpreter:      commandInterpreter,
			WorkingDirectory: workingDirectory,
			Background:       cmd.Silent,
			SavedCommandKey:  savedKey,
			GlobalQuery:      global,
		}

		// Attach directly to an active Ghostty session (or a just-launched widget session) if present.
		focusAlias := strings.TrimSpace(query.ContextData[QueryContextFocusSavedCommandKey])
		isFocusedCommand := !global && query.Type != plugin.QueryTypeSelection && focusAlias != "" && strings.EqualFold(cmd.Alias, focusAlias)

		activeSessionID := ""
		activeResultID := ""
		var activeSession *shellCommandSession
		var activeStartTime time.Time
		if sid, ok := s.savedCmdSessions.Load(savedKey); ok {
			if cs, exists := s.commandSessions.Load(sid); exists {
				candidateID := uuid.NewString()
				running, _, _, started := cs.snapshotAndBind(shellResultBinding{
					ctx:        detachedQueryContext(ctx, query.SessionId, query.Id),
					resultID:   candidateID,
					data:       contextData,
					isGlobal:   global,
					isSavedRow: true,
					registered: time.Now(),
				})
				if running {
					activeSessionID = sid
					activeResultID = candidateID
					activeSession = cs
					activeStartTime = started
					s.resultSessions.Store(activeResultID, sid)
					s.ensureSessionUpdater(cs)
				}
			}
		}
		focusedSessionID := ""
		focusedSessionStatus := ""
		if isFocusedCommand && activeSessionID == "" {
			if sid := strings.TrimSpace(query.ContextData[QueryContextFocusSessionKey]); sid != "" {
				if cs, exists := s.commandSessions.Load(sid); exists {
					_, status, _, _ := cs.snapshot()
					focusedSessionID = sid
					focusedSessionStatus = status
				}
			}
		}

		subtitle := s.buildCommandLastRunSubtitle(ctx, cmd.Alias, commandInterpreter, workingDirectory)
		if activeSession != nil {
			subtitle = s.formatRunningElapsedSubtitle(ctx, time.Since(activeStartTime))
		}

		actionCtxData := s.buildActionContextData(activeSessionID, "", finalCommand, commandInterpreter, cmd.Alias, workingDirectory)
		var actions []plugin.QueryResultAction
		if cmd.Silent {
			actions = []plugin.QueryResultAction{
				{
					Id:                     "execute_background",
					Name:                   "i18n:plugin_shell_execute_background",
					Icon:                   icons.Get(icons.ActionExecuteBackground),
					IsDefault:              true,
					PreventHideAfterAction: false,
					ContextData:            actionCtxData,
					Action: func(ctx context.Context, actionContext plugin.ActionContext) {
						currentData := shellContextDataFromActionContext(actionContext, contextData)
						util.Go(ctx, "execute shell command in background", func() {
							s.executeCommandInBackground(ctx, currentData)
						})
					},
				},
			}
		} else {
			execName := "i18n:plugin_shell_execute"
			execIcon := icons.Get(icons.ActionExecute)
			if activeSession != nil {
				execName = "i18n:plugin_shell_stop"
				execIcon = icons.Get(icons.ActionTerminate)
			}
			actions = []plugin.QueryResultAction{
				{
					Id:                     "execute",
					Name:                   execName,
					Icon:                   execIcon,
					IsDefault:              true,
					PreventHideAfterAction: true,
					ContextData:            actionCtxData,
					Action: func(ctx context.Context, actionContext plugin.ActionContext) {
						if activeSessionID != "" && s.stopSessionByID(ctx, activeSessionID) {
							return
						}
						if s.stopSessionByResultID(ctx, actionContext.ResultId) {
							return
						}
						currentData := shellContextDataFromActionContext(actionContext, contextData)
						util.Go(ctx, "execute configured shell command", func() {
							s.executeCommandWithUpdateResult(ctx, actionContext.ResultId, currentData)
						})
					},
				},
				{
					Id:                     "execute_background",
					Name:                   "i18n:plugin_shell_execute_background",
					Icon:                   icons.Get(icons.ActionExecuteBackground),
					PreventHideAfterAction: false,
					Hotkey:                 util.PrimaryHotkey("enter"),
					ContextData:            actionCtxData,
					Action: func(ctx context.Context, actionContext plugin.ActionContext) {
						currentData := shellContextDataFromActionContext(actionContext, contextData)
						util.Go(ctx, "execute shell command in background", func() {
							s.executeCommandInBackground(ctx, currentData)
						})
					},
				},
			}
		}
		if interactive.Available {
			actions = append(actions, s.buildOpenInInteractiveShellAction(contextData))
		}
		actions = s.appendExecuteAsAdministratorAction(actions, contextData)
		actions = append(actions, s.buildOpenInSystemTerminalAction(contextData), s.buildEditCommandAction(savedCommandData), s.buildDeleteConfiguredCommandAction(savedCommandData), s.buildRunWithInterpreterAction(contextData, &template))

		previewOpts := interactive.Options{
			Mode:        interactive.PreviewModeStatic,
			Command:     finalCommand,
			Interpreter: commandInterpreter,
			Directory:   workingDirectory,
			Status:      "idle",
			Text:        "$ " + finalCommand,
		}
		if activeSessionID != "" {
			previewOpts.Mode = interactive.PreviewModeSession
			previewOpts.SessionID = activeSessionID
			previewOpts.Status = "running"
			previewOpts.Text = ""
		} else if focusedSessionID != "" {
			previewOpts.Mode = interactive.PreviewModeSession
			previewOpts.SessionID = focusedSessionID
			previewOpts.Status = focusedSessionStatus
			previewOpts.Text = ""
		}

		result := plugin.QueryResult{
			Id:          activeResultID,
			Title:       cmd.Alias,
			SubTitle:    subtitle,
			Icon:        shellIcon,
			Score:       100 + int64(len(commands)-commandIndex),
			IdentityKey: savedKey,
			Preview:     s.buildShellPreview(ctx, previewOpts, contextData),
			Actions:     actions,
			Restore:     shellCommandRestore(finalCommand, commandInterpreter, workingDirectory, cmd.Alias, cmd.Alias),
		}
		if activeSession != nil {
			result.Tails = s.buildHistoryTails(ctx, "running")
		}
		if global {
			result.Tails = append(result.Tails, s.buildGlobalCommandTails(ctx, commandInterpreter, workingDirectory, cmd.Silent)...)
		} else if query.Type != plugin.QueryTypeSelection {
			if isFocusedCommand {
				// Promote a widget-launched command to the top so its live Ghostty output is immediately visible.
				result.Group = ""
				result.GroupScore = 400
				result.Score = 20000
			} else {
				result.Group = "i18n:plugin_shell_commands"
				result.GroupScore = 100
			}
		}
		results = append(results, result)
	}

	return results
}

// executeCommandWithUpdateResult executes a single command in an isolated Ghostty PTY and updates the result in place.
func (s *ShellPlugin) executeCommandWithUpdateResult(ctx context.Context, resultId string, data shellContextData) string {
	s.initSessionStores()
	if s.api != nil {
		s.api.Log(ctx, plugin.LogLevelInfo, fmt.Sprintf("Executing shell command with interpreter: %s", diagnosticInterpreterLabel(data.Interpreter)))
	}
	data.WorkingDirectory = s.resolveExecutionWorkingDirectory(ctx, data.WorkingDirectory, true)

	sessionID := uuid.NewString()
	startTime := time.Now()
	startTs := startTime.UnixMilli()

	historyID := data.HistoryID
	if s.historyManager != nil {
		if historyID != "" {
			if resetErr := s.historyManager.ResetForReexecute(ctx, historyID, sessionID, data.Title, data.Command, data.Interpreter, data.WorkingDirectory, startTs, ""); resetErr != nil {
				if s.api != nil {
					s.api.Log(ctx, plugin.LogLevelError, fmt.Sprintf("Failed to reset shell history for re-execute (id=%s): %s", historyID, diagnostic.ErrorKind(resetErr)))
				}
				historyID = ""
			}
		}
		if historyID == "" {
			historyID = uuid.NewString()
			createErr := s.historyManager.Create(ctx, &ShellHistory{
				ID:               historyID,
				SessionID:        sessionID,
				Title:            data.Title,
				Command:          data.Command,
				Interpreter:      data.Interpreter,
				WorkingDirectory: data.WorkingDirectory,
				Status:           "running",
				StartTime:        startTs,
			})
			if createErr != nil && s.api != nil {
				s.api.Log(ctx, plugin.LogLevelError, fmt.Sprintf("Failed to create shell history: %s", diagnostic.ErrorKind(createErr)))
			}
		}
	}

	cs := &shellCommandSession{
		id:        sessionID,
		historyID: historyID,
		savedKey:  data.SavedCommandKey,
		command:   data.Command,
		startTime: startTime,
		status:    "running",
		isRunning: true,
		stopCh:    make(chan struct{}),
	}

	var initialBinding shellResultBinding
	if resultId != "" {
		initialBinding = shellResultBinding{
			ctx:        detachedQueryContext(ctx, "", ""),
			resultID:   resultId,
			data:       data,
			isGlobal:   data.GlobalQuery,
			isSavedRow: data.SavedCommandKey != "",
			delivered:  true,
			registered: startTime,
		}
		cs.attachBinding(initialBinding)
	}

	onExit := func(exitCode int, killed bool, vtOutput string, _ string, err error) {
		endedAt := time.Now()
		status := "completed"
		if killed {
			status = "killed"
			exitCode = -1
		} else if err != nil || exitCode != 0 {
			status = "failed"
			if exitCode == 0 {
				exitCode = 1
			}
		}

		bindings := cs.finish(status, exitCode, endedAt)

		if data.SavedCommandKey != "" {
			if cur, ok := s.savedCmdSessions.Load(data.SavedCommandKey); ok && cur == sessionID {
				s.savedCmdSessions.Delete(data.SavedCommandKey)
			}
		}

		summary := strings.ToValidUTF8(appendSummaryOutput("", vtOutput, shellOutputSummaryMaxBytes), "")
		if s.historyManager != nil && historyID != "" {
			saveCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			if err := s.historyManager.CompleteCommand(saveCtx, historyID, status, exitCode, endedAt.UnixMilli(), endedAt.Sub(startTime).Milliseconds(), summary); err != nil && s.api != nil {
				s.api.Log(saveCtx, plugin.LogLevelError, fmt.Sprintf("Failed to update shell history on exit: %s", diagnostic.ErrorKind(err)))
			}
		}
		s.syncBindingsOnExit(cs, bindings)
		s.evictOldCommandSessions()
		s.notifyCommandFinished(ctx, data, status, exitCode)
	}

	if !interactive.Available {
		s.executeCommandFallback(ctx, cs, data, sessionID, historyID, resultId, initialBinding, onExit)
		return sessionID
	}

	session, err := interactive.StartCommand(context.Background(), interactive.Options{
		Interpreter: data.Interpreter,
		Directory:   data.WorkingDirectory,
		Command:     prepareShellCommand(data.Interpreter, data.Command),
	}, interactive.DefaultSize(), interactive.CommandHooks{
		OnOutput: func(vtOutput string, _ string) {
			if s.historyManager != nil && historyID != "" {
				saveCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
				defer cancel()
				summary := strings.ToValidUTF8(appendSummaryOutput("", vtOutput, shellOutputSummaryMaxBytes), "")
				_ = s.historyManager.UpdateOutputSummary(saveCtx, historyID, summary, "")
			}
		},
		OnExit: onExit,
	})
	if err != nil {
		if s.api != nil {
			s.api.Log(ctx, plugin.LogLevelError, fmt.Sprintf("Failed to start shell PTY: %s", diagnostic.ErrorKind(err)))
		}
		staticErr, _ := interactive.NewStatic(err.Error(), "failed", interactive.DefaultSize())
		cs.session = staticErr
		s.commandSessions.Store(sessionID, cs)
		if historyID != "" {
			s.historySessions.Store(historyID, sessionID)
		}
		if resultId != "" {
			s.resultSessions.Store(resultId, sessionID)
		}
		onExit(1, false, err.Error(), err.Error(), err)
		return sessionID
	}

	cs.session = session
	s.commandSessions.Store(sessionID, cs)
	if historyID != "" {
		s.historySessions.Store(historyID, sessionID)
	}
	if resultId != "" {
		s.resultSessions.Store(resultId, sessionID)
	}
	if data.SavedCommandKey != "" && cs.isStillRunning() {
		s.savedCmdSessions.Store(data.SavedCommandKey, sessionID)
		if !cs.isStillRunning() {
			if cur, ok := s.savedCmdSessions.Load(data.SavedCommandKey); ok && cur == sessionID {
				s.savedCmdSessions.Delete(data.SavedCommandKey)
			}
		}
	}
	if resultId != "" {
		_ = s.updateBoundResult(cs, initialBinding, true)
		s.ensureSessionUpdater(cs)
	}
	return sessionID
}

// executeCommandFallback runs without libghostty (used by non-cgo unit test builds).
func (s *ShellPlugin) executeCommandFallback(
	ctx context.Context,
	cs *shellCommandSession,
	data shellContextData,
	sessionID string,
	historyID string,
	resultID string,
	initialBinding shellResultBinding,
	onExit func(int, bool, string, string, error),
) {
	s.commandSessions.Store(sessionID, cs)
	if historyID != "" {
		s.historySessions.Store(historyID, sessionID)
	}
	if resultID != "" {
		s.resultSessions.Store(resultID, sessionID)
	}
	if data.SavedCommandKey != "" {
		s.savedCmdSessions.Store(data.SavedCommandKey, sessionID)
	}
	cmd := s.buildCommand(ctx, data.Interpreter, data.Command, data.WorkingDirectory)
	out, err := cmd.CombinedOutput()
	text := decodeShellOutputChunk(out)
	exitCode := 0
	status := "completed"
	if err != nil {
		status = "failed"
		if exitErr, ok := err.(*exec.ExitError); ok {
			exitCode = exitErr.ExitCode()
		} else {
			exitCode = 1
		}
	}
	cs.session, _ = interactive.NewStatic(text, status, interactive.DefaultSize())
	if resultID != "" {
		_ = s.updateBoundResult(cs, initialBinding, true)
	}
	onExit(exitCode, false, text, text, err)
}

func (s *ShellPlugin) executeCommandInBackground(ctx context.Context, data shellContextData) {
	data.Background = true
	s.api.Log(ctx, plugin.LogLevelInfo, fmt.Sprintf("Executing shell command in background with interpreter: %s", diagnosticInterpreterLabel(data.Interpreter)))
	data.WorkingDirectory = s.resolveExecutionWorkingDirectory(ctx, data.WorkingDirectory, true)

	cmd := s.buildCommand(ctx, data.Interpreter, data.Command, data.WorkingDirectory)
	setCommandProcessGroup(cmd)

	if err := cmd.Start(); err != nil {
		s.api.Log(ctx, plugin.LogLevelError, fmt.Sprintf("Failed to start background command: %s", diagnostic.ErrorKind(err)))
		s.api.ShowToastMsg(ctx, plugin.ShowToastMsgOption{Message: fmt.Sprintf(i18n.GetI18nManager().TranslateWox(ctx, "plugin_shell_execute_failed"), err.Error())})
		return
	}

	s.api.Log(ctx, plugin.LogLevelInfo, fmt.Sprintf("Background command started with PID: %d", cmd.Process.Pid))
	s.api.ShowToastMsg(ctx, plugin.ShowToastMsgOption{Message: i18n.GetI18nManager().TranslateWox(ctx, "plugin_shell_execute_background_started")})

	historyID := uuid.NewString()
	startTime := time.Now()
	historyCreated := false
	if s.historyManager != nil {
		if err := s.historyManager.Create(ctx, &ShellHistory{
			ID:               historyID,
			SessionID:        historyID,
			Title:            data.Title,
			Command:          data.Command,
			Interpreter:      data.Interpreter,
			WorkingDirectory: data.WorkingDirectory,
			Background:       true,
			Status:           "running",
			StartTime:        startTime.UnixMilli(),
		}); err != nil {
			s.api.Log(ctx, plugin.LogLevelError, fmt.Sprintf("Failed to create background shell history: %s", diagnostic.ErrorKind(err)))
		} else {
			historyCreated = true
		}
	}

	util.Go(ctx, "wait for background command", func() {
		err := cmd.Wait()
		endTime := time.Now()
		status := "completed"
		exitCode := 0
		if err != nil {
			s.api.Log(ctx, plugin.LogLevelError, fmt.Sprintf("Background command failed: %s", diagnostic.ErrorKind(err)))
			status = "failed"
			if exitErr, ok := err.(*exec.ExitError); ok {
				exitCode = exitErr.ExitCode()
			} else {
				exitCode = 1
			}
		} else {
			s.api.Log(ctx, plugin.LogLevelInfo, "Background command completed successfully")
		}
		if historyCreated {
			if updateErr := s.historyManager.UpdateStatus(ctx, historyID, status, exitCode, endTime.UnixMilli(), endTime.Sub(startTime).Milliseconds()); updateErr != nil {
				s.api.Log(ctx, plugin.LogLevelError, fmt.Sprintf("Failed to update background shell history: %s", diagnostic.ErrorKind(updateErr)))
			}
		}
		s.notifyCommandFinished(ctx, data, status, exitCode)
	})
}

func (s *ShellPlugin) buildCommand(ctx context.Context, interpreter string, command string, workingDirectory string) *exec.Cmd {
	command = prepareShellCommand(interpreter, command)

	var cmd *exec.Cmd
	switch interpreter {
	case "powershell":
		cmd = shellutil.BuildCommandContext(ctx, "powershell", nil, "-Command", command)
	case "cmd":
		cmd = shellutil.BuildCommandContext(ctx, "cmd", nil, "/C", command)
	case "bash":
		cmd = shellutil.BuildCommandContext(ctx, "bash", nil, "-ic", command)
	case "zsh":
		cmd = shellutil.BuildCommandContext(ctx, "zsh", nil, "-ic", command)
	case "sh":
		cmd = shellutil.BuildCommandContext(ctx, "sh", nil, "-c", command)
	case "python", "python3":
		cmd = shellutil.BuildCommandContext(ctx, interpreter, nil, "-c", command)
	case "node":
		cmd = shellutil.BuildCommandContext(ctx, "node", nil, "-e", command)
	default:
		cmd = shellutil.BuildCommandContext(ctx, interpreter, nil, "-c", command)
	}
	if strings.TrimSpace(workingDirectory) != "" {
		cmd.Dir = strings.TrimSpace(workingDirectory)
	}
	return cmd
}

func appendSummaryOutput(existing string, chunk string, maxBytes int) string {
	if maxBytes <= 0 {
		return existing + chunk
	}
	combined := existing + chunk
	if len(combined) <= maxBytes {
		return combined
	}
	return combined[len(combined)-maxBytes:]
}

func (s *ShellPlugin) stopSessionByResultID(ctx context.Context, resultID string) bool {
	s.initSessionStores()
	sessionID, ok := s.resultSessions.Load(resultID)
	if !ok {
		return false
	}
	return s.stopSessionByID(ctx, sessionID)
}

func (s *ShellPlugin) stopSessionByHistoryID(ctx context.Context, historyID string) bool {
	s.initSessionStores()
	if sid, ok := s.historySessions.Load(historyID); ok {
		if s.stopSessionByID(ctx, sid) {
			return true
		}
	}
	if s.historyManager == nil {
		return false
	}
	history, err := s.historyManager.GetByID(ctx, historyID)
	if err != nil || history == nil || history.SessionID == "" {
		return false
	}
	return s.stopSessionByID(ctx, history.SessionID)
}

func (s *ShellPlugin) stopSessionByID(ctx context.Context, sessionID string) bool {
	s.initSessionStores()
	cs, ok := s.commandSessions.Load(sessionID)
	if !ok || cs.session == nil {
		return false
	}
	stopped := cs.session.Stop()
	if stopped && s.api != nil {
		s.api.Log(ctx, plugin.LogLevelInfo, fmt.Sprintf("Shell session stopped: %s", sessionID))
	}
	return stopped
}

func (s *ShellPlugin) buildActionContextData(sessionID string, historyID string, command string, interpreter string, title string, workingDirectory string) map[string]string {
	contextData := map[string]string{}
	if sessionID != "" {
		contextData[shellActionSessionIDKey] = sessionID
	}
	if historyID != "" {
		contextData[shellActionHistoryIDKey] = historyID
	}
	if command != "" {
		contextData[shellActionCommandKey] = command
	}
	if interpreter != "" {
		contextData[shellActionInterpreterKey] = interpreter
	}
	if title != "" {
		contextData[shellActionTitleKey] = title
	}
	if workingDirectory != "" {
		contextData[shellActionWorkingDirKey] = workingDirectory
	}
	return contextData
}

func (s *ShellPlugin) buildActionContextDataForCommand(data shellContextData) map[string]string {
	contextData := s.buildActionContextData("", data.HistoryID, data.Command, data.Interpreter, data.Title, data.WorkingDirectory)
	if data.IsSavedCommand {
		contextData[shellActionCommandIndexKey] = strconv.Itoa(data.SavedCommandIndex)
		contextData[shellFormShowInSelectionKey] = strconv.FormatBool(data.ShowInSelection)
	}
	return contextData
}

// A cancelled deletion must leave the current result, selection and live preview intact.
func (s *ShellPlugin) finishSessionDeletion(ctx context.Context, err error) {
	if errors.Is(err, plugin.ErrActionCancelled) {
		return
	}
	if err != nil {
		s.api.Log(ctx, plugin.LogLevelError, "Failed to delete shell session: "+diagnostic.ErrorKind(err))
		return
	}
	s.api.RefreshQuery(ctx, plugin.RefreshQueryParam{})
}

func (s *ShellPlugin) deleteSessionByActionContext(ctx context.Context, actionContext plugin.ActionContext) error {
	s.initSessionStores()
	historyID := actionContext.ContextData[shellActionHistoryIDKey]
	sessionID := actionContext.ContextData[shellActionSessionIDKey]

	if sessionID == "" {
		if mappedSessionID, ok := s.resultSessions.Load(actionContext.ResultId); ok {
			sessionID = mappedSessionID
		}
	}

	if historyID == "" && sessionID != "" && s.historyManager != nil {
		history, err := s.historyManager.GetBySessionID(ctx, sessionID)
		if err == nil && history != nil {
			historyID = history.ID
		}
	}

	if historyID == "" && sessionID == "" {
		return fmt.Errorf("shell session context not found")
	}

	return s.deleteSessionResources(ctx, historyID, sessionID, actionContext.ResultId)
}

func (s *ShellPlugin) deleteSessionResources(ctx context.Context, historyID string, sessionID string, resultID string) error {
	s.initSessionStores()
	var history *ShellHistory

	if historyID != "" && s.historyManager != nil {
		record, err := s.historyManager.GetByID(ctx, historyID)
		if err != nil {
			s.api.Log(ctx, plugin.LogLevelWarning, fmt.Sprintf("Failed to load shell history by id before delete(id=%s): %s", historyID, diagnostic.ErrorKind(err)))
		} else {
			history = record
		}
	}

	if history == nil && sessionID != "" && s.historyManager != nil {
		record, err := s.historyManager.GetBySessionID(ctx, sessionID)
		if err == nil {
			history = record
			if historyID == "" {
				historyID = record.ID
			}
		}
	}

	if history != nil && sessionID == "" {
		sessionID = history.SessionID
	}

	if history != nil && history.Background {
		// Background jobs are detached, so deleting their history does not stop the process.
		if history.Status == "running" && !s.api.Confirm(ctx, plugin.ConfirmOption{
			Title: "i18n:plugin_shell_delete_running_title", Message: "i18n:plugin_shell_delete_background_warning",
			ConfirmLabel: "i18n:plugin_shell_delete", Destructive: true,
		}).Confirmed {
			return plugin.ErrActionCancelled
		}
		sessionID = ""
	}

	if sessionID != "" {
		if cs, ok := s.commandSessions.Load(sessionID); ok {
			if cs.isStillRunning() && !s.api.Confirm(ctx, plugin.ConfirmOption{
				Title: "i18n:plugin_shell_delete_running_title", Message: "i18n:plugin_shell_delete_running_warning",
				ConfirmLabel: "i18n:plugin_shell_delete", Destructive: true,
			}).Confirmed {
				return plugin.ErrActionCancelled
			}
			cs.stopBindings()
			s.commandSessions.Delete(sessionID)
			if cs.savedKey != "" {
				if cur, exists := s.savedCmdSessions.Load(cs.savedKey); exists && cur == sessionID {
					s.savedCmdSessions.Delete(cs.savedKey)
				}
			}
			if cs.session != nil {
				cs.session.Close()
			}
		}
		var resultKeys []string
		s.resultSessions.Range(func(key string, value string) bool {
			if value == sessionID {
				resultKeys = append(resultKeys, key)
			}
			return true
		})
		for _, key := range resultKeys {
			s.resultSessions.Delete(key)
		}
	}

	if historyID != "" {
		s.historySessions.Delete(historyID)
		if s.historyManager != nil {
			if err := s.historyManager.Delete(ctx, historyID); err != nil {
				return err
			}
		}
	} else if sessionID != "" && s.historyManager != nil {
		if err := s.historyManager.DeleteBySessionID(ctx, sessionID); err != nil {
			return err
		}
	}

	if history != nil && history.OutputPath != "" {
		if err := os.Remove(history.OutputPath); err != nil && !os.IsNotExist(err) {
			return err
		}
	}

	if resultID != "" {
		s.resultSessions.Delete(resultID)
	}

	return nil
}

func (s *ShellPlugin) statusText(ctx context.Context, status string) string {
	switch status {
	case "completed":
		return i18n.GetI18nManager().TranslateWox(ctx, "plugin_shell_status_success")
	case "failed":
		return i18n.GetI18nManager().TranslateWox(ctx, "plugin_shell_status_failed")
	case "killed":
		return i18n.GetI18nManager().TranslateWox(ctx, "plugin_shell_status_killed")
	default:
		return i18n.GetI18nManager().TranslateWox(ctx, "plugin_shell_status_running")
	}
}

func (s *ShellPlugin) formatRunningElapsedSubtitle(ctx context.Context, elapsed time.Duration) string {
	return fmt.Sprintf(i18n.GetI18nManager().TranslateWox(ctx, "plugin_shell_running_elapsed"), s.formatElapsedDurationForSubtitle(ctx, elapsed))
}

func (s *ShellPlugin) formatElapsedDurationForSubtitle(ctx context.Context, elapsed time.Duration) string {
	if elapsed < 0 {
		elapsed = 0
	}

	seconds := (elapsed.Milliseconds() + 999) / 1000
	if seconds <= 0 {
		seconds = 1
	}
	if seconds < 60 {
		return s.formatElapsedDurationUnit(ctx, "second", seconds)
	}

	minutes := seconds / 60
	if minutes < 60 {
		return s.formatElapsedDurationUnit(ctx, "minute", minutes)
	}

	hours := minutes / 60
	if hours < 24 {
		return s.formatElapsedDurationUnit(ctx, "hour", hours)
	}

	return s.formatElapsedDurationUnit(ctx, "day", hours/24)
}

func (s *ShellPlugin) formatElapsedDurationUnit(ctx context.Context, unit string, value int64) string {
	key := fmt.Sprintf("plugin_shell_elapsed_%s", unit)
	if value != 1 {
		key = key + "s"
	}
	return fmt.Sprintf(i18n.GetI18nManager().TranslateWox(ctx, key), value)
}

func (s *ShellPlugin) notifyCommandFinished(ctx context.Context, data shellContextData, status string, exitCode int) {
	if s.api == nil {
		return
	}
	title := displayTitleForCommand(data)
	switch status {
	case "completed":
		s.api.ShowToastMsg(ctx, plugin.ShowToastMsgOption{Message: fmt.Sprintf(i18n.GetI18nManager().TranslateWox(ctx, "plugin_shell_execute_completed_notify"), title)})
	case "killed":
		s.api.ShowToastMsg(ctx, plugin.ShowToastMsgOption{Message: fmt.Sprintf(i18n.GetI18nManager().TranslateWox(ctx, "plugin_shell_execute_killed_notify"), title)})
	default:
		s.api.ShowToastMsg(ctx, plugin.ShowToastMsgOption{Message: fmt.Sprintf(i18n.GetI18nManager().TranslateWox(ctx, "plugin_shell_execute_failed_notify"), title, exitCode)})
	}
}

func (s *ShellPlugin) buildSessionTitle(ctx context.Context, command string, status string) string {
	return command
}

func shellCommandRestore(command string, interpreter string, workingDirectory string, title string, savedAlias string) *plugin.QueryResultRestore {
	data := common.ContextData{shellActionCommandKey: strings.TrimSpace(command)}
	if interp := strings.TrimSpace(interpreter); interp != "" {
		data[shellActionInterpreterKey] = interp
	}
	if cwd := strings.TrimSpace(workingDirectory); cwd != "" {
		data[shellActionWorkingDirKey] = cwd
	}
	if t := strings.TrimSpace(title); t != "" {
		data[shellActionTitleKey] = t
	}
	if alias := strings.TrimSpace(savedAlias); alias != "" {
		data[shellRestoreSavedAliasKey] = alias
	}
	return &plugin.QueryResultRestore{Data: data}
}

// RestoreQueryResult rebuilds a saved command or executable shell command with its original interpreter and directory.
func (s *ShellPlugin) RestoreQueryResult(ctx context.Context, request plugin.RestoreQueryResultRequest) (*plugin.QueryResult, error) {
	s.initSessionStores()
	defaultInterpreter := ""
	if s.api != nil {
		defaultInterpreter = s.api.GetSetting(ctx, shellInterpreterSettingKey)
	}
	if defaultInterpreter == "" {
		defaultInterpreter = getDefaultInterpreter()
	}

	if alias := strings.TrimSpace(request.Data[shellRestoreSavedAliasKey]); alias != "" {
		results := s.queryCommands(ctx, plugin.Query{
			Type:           plugin.QueryTypeInput,
			TriggerKeyword: "*",
			Search:         alias,
			RawQuery:       alias,
		}, defaultInterpreter)
		for i := range results {
			if strings.EqualFold(results[i].Title, alias) {
				return &results[i], nil
			}
		}
	}

	command := strings.TrimSpace(request.Data[shellActionCommandKey])
	if command == "" {
		return nil, fmt.Errorf("empty shell command in restore data")
	}
	interpreter := effectiveInterpreter(request.Data[shellActionInterpreterKey], defaultInterpreter)
	workingDirectory := s.effectiveWorkingDirectory(ctx, request.Data[shellActionWorkingDirKey])
	result := s.buildDirectExecuteResult(ctx, command, interpreter, workingDirectory, ">")
	if title := strings.TrimSpace(request.Data[shellActionTitleKey]); title != "" {
		result.Title = title
	}
	return &result, nil
}
