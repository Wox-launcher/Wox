package shell

import (
	"context"
	"fmt"
	"strings"
	"wox/common"
	"wox/common/icons"
	"wox/common/widget"
	"wox/i18n"
	"wox/plugin"
	"wox/util"
)

const shellCommandsWidgetID = "commands"

// GetWidgetSnapshots exposes configured Shell commands as a homepage list widget for quick execution.
func (s *ShellPlugin) GetWidgetSnapshots(ctx context.Context, option widget.GetWidgetSnapshotsOption) (widget.GetWidgetSnapshotsResult, error) {
	s.initSessionStores()
	defaultInterpreter := ""
	if s.api != nil {
		defaultInterpreter = s.api.GetSetting(ctx, shellInterpreterSettingKey)
	}
	if defaultInterpreter == "" {
		defaultInterpreter = getDefaultInterpreter()
	}

	commands := s.loadCommands(ctx)
	snapshot := widget.Snapshot{Items: []widget.Item{}}
	for _, cmd := range commands {
		if !isCommandEligibleForWidget(cmd) {
			continue
		}
		alias := strings.TrimSpace(cmd.Alias)
		aliasKey := strings.ToLower(alias)
		title := util.EllipsisMiddle(alias, 80)
		commandInterpreter := effectiveInterpreter(cmd.Interpreter, defaultInterpreter)
		savedKey := savedCommandIdentityKey(alias, commandInterpreter, strings.TrimSpace(cmd.WorkingDirectory))

		running := s.isSavedCommandRunning(savedKey)
		needsQuery := shellCommandNeedsQueryInput(cmd)

		var item widget.Item
		switch {
		case running:
			openAction := "open/" + aliasKey
			stopAction := "stop/" + aliasKey
			item = widget.Item{
				Id:        aliasKey,
				Title:     title,
				Accessory: s.statusText(ctx, "running"),
				ActionId:  openAction,
				ActionIds: []string{openAction, stopAction},
			}
			snapshot.Actions = append(snapshot.Actions,
				widget.Action{
					Id:            openAction,
					PanelIconName: icons.ActionPreview,
					Title:         fmt.Sprintf(s.translateWidget(ctx, "plugin_shell_widget_open"), title),
					ToolbarTitle:  "i18n:plugin_shell_view_output",
					SearchAliases: []string{fmt.Sprintf(i18n.GetI18nManager().TranslateWoxEnUs(ctx, "plugin_shell_widget_open"), title)},
				},
				widget.Action{
					Id:            stopAction,
					PanelIconName: icons.ActionTerminate,
					Title:         fmt.Sprintf(s.translateWidget(ctx, "plugin_shell_widget_stop"), title),
					ToolbarTitle:  "i18n:plugin_shell_stop",
					SearchAliases: []string{fmt.Sprintf(i18n.GetI18nManager().TranslateWoxEnUs(ctx, "plugin_shell_widget_stop"), title)},
				},
			)
		case needsQuery:
			queryAction := "query/" + aliasKey
			item = widget.Item{
				Id:        aliasKey,
				Title:     title,
				Accessory: commandInterpreter,
				ActionId:  queryAction,
			}
			snapshot.Actions = append(snapshot.Actions, widget.Action{
				Id:            queryAction,
				PanelIconName: icons.ActionEdit,
				Title:         fmt.Sprintf(s.translateWidget(ctx, "plugin_shell_widget_input"), title),
				ToolbarTitle:  "i18n:plugin_shell_execute",
				SearchAliases: []string{fmt.Sprintf(i18n.GetI18nManager().TranslateWoxEnUs(ctx, "plugin_shell_widget_input"), title)},
			})
		default:
			runAction := "run/" + aliasKey
			accessory := commandInterpreter
			if cmd.Silent {
				accessory = s.translateWidget(ctx, "plugin_shell_execute_background")
			}
			item = widget.Item{
				Id:        aliasKey,
				Title:     title,
				Accessory: accessory,
				ActionId:  runAction,
			}
			snapshot.Actions = append(snapshot.Actions, widget.Action{
				Id:            runAction,
				PanelIconName: icons.ActionExecute,
				Title:         fmt.Sprintf(s.translateWidget(ctx, "plugin_shell_widget_run"), title),
				ToolbarTitle:  "i18n:plugin_shell_execute",
				SearchAliases: []string{fmt.Sprintf(i18n.GetI18nManager().TranslateWoxEnUs(ctx, "plugin_shell_widget_run"), title)},
			})
		}

		snapshot.Items = append(snapshot.Items, item)
		if len(snapshot.Items) == widget.MaxPageItems {
			break
		}
	}

	if len(snapshot.Items) == 0 {
		snapshot.EmptyState = &widget.EmptyState{
			Title: "i18n:plugin_shell_widget_no_commands",
		}
	}

	result := widget.GetWidgetSnapshotsResult{}
	for _, request := range option.Instances {
		if request.WidgetId == shellCommandsWidgetID {
			copySnapshot := snapshot
			copySnapshot.InstanceId = request.InstanceId
			result.Snapshots = append(result.Snapshots, copySnapshot)
		}
	}
	return result, nil
}

// RunWidgetAction re-reads configured commands so stale widget actions never execute deleted or changed presets.
func (s *ShellPlugin) RunWidgetAction(ctx context.Context, option widget.RunWidgetActionOption) (widget.RunWidgetActionResult, error) {
	s.initSessionStores()
	if option.WidgetId != shellCommandsWidgetID {
		return widget.RunWidgetActionResult{}, nil
	}
	kind, aliasKey, ok := strings.Cut(option.ActionId, "/")
	if !ok || aliasKey == "" {
		return widget.RunWidgetActionResult{}, nil
	}

	defaultInterpreter := ""
	if s.api != nil {
		defaultInterpreter = s.api.GetSetting(ctx, shellInterpreterSettingKey)
	}
	if defaultInterpreter == "" {
		defaultInterpreter = getDefaultInterpreter()
	}

	var matched *shellCommand
	for _, cmd := range s.loadCommands(ctx) {
		if !isCommandEligibleForWidget(cmd) {
			continue
		}
		if strings.EqualFold(strings.TrimSpace(cmd.Alias), aliasKey) {
			copyCmd := cmd
			matched = &copyCmd
			break
		}
	}
	if matched == nil {
		return widget.RunWidgetActionResult{}, nil
	}

	alias := strings.TrimSpace(matched.Alias)
	commandInterpreter := effectiveInterpreter(matched.Interpreter, defaultInterpreter)
	savedKey := savedCommandIdentityKey(alias, commandInterpreter, strings.TrimSpace(matched.WorkingDirectory))

	switch kind {
	case "query":
		if s.api == nil {
			return widget.RunWidgetActionResult{}, nil
		}
		s.api.ChangeQuery(ctx, common.PlainQuery{
			QueryType: plugin.QueryTypeInput,
			QueryText: alias + " ",
		})
		return widget.RunWidgetActionResult{Success: true}, nil

	case "stop":
		if sid, exists := s.savedCmdSessions.Load(savedKey); exists {
			if s.stopSessionByID(ctx, sid) {
				return widget.RunWidgetActionResult{Success: true}, nil
			}
		}
		return widget.RunWidgetActionResult{}, nil

	case "open":
		if !s.isSavedCommandRunning(savedKey) || s.api == nil {
			return widget.RunWidgetActionResult{}, nil
		}
		s.api.ChangeQuery(ctx, common.PlainQuery{
			QueryType: plugin.QueryTypeInput,
			QueryText: "> ",
			ContextData: common.ContextData{
				QueryContextFocusSavedCommandKey: alias,
			},
		})
		return widget.RunWidgetActionResult{Success: true}, nil

	case "run":
		if shellCommandNeedsQueryInput(*matched) {
			if s.api != nil {
				s.api.ChangeQuery(ctx, common.PlainQuery{
					QueryType: plugin.QueryTypeInput,
					QueryText: alias + " ",
				})
				return widget.RunWidgetActionResult{Success: true}, nil
			}
			return widget.RunWidgetActionResult{}, nil
		}
		template := shellCommandTemplate{command: *matched}
		finalCommand, workingDirectory, missing := template.resolve(commandInterpreter)
		if missing != "" {
			return widget.RunWidgetActionResult{}, nil
		}
		data := shellContextData{
			Title:            alias,
			Command:          finalCommand,
			Interpreter:      commandInterpreter,
			WorkingDirectory: workingDirectory,
			Background:       matched.Silent,
			SavedCommandKey:  savedKey,
		}
		if matched.Silent {
			util.Go(ctx, "execute shell widget command in background", func() {
				s.executeCommandInBackground(ctx, data)
			})
			return widget.RunWidgetActionResult{Success: true}, nil
		}
		sessionID, _ := s.savedCmdSessions.Load(savedKey)
		if !s.isSavedCommandRunning(savedKey) {
			// Start the Ghostty PTY before switching queries so the focused row attaches immediately.
			sessionID = s.executeCommandWithUpdateResult(ctx, "", data)
		}
		if s.api != nil {
			contextData := common.ContextData{
				QueryContextFocusSavedCommandKey: alias,
			}
			if sessionID != "" {
				contextData[QueryContextFocusSessionKey] = sessionID
			}
			s.api.ChangeQuery(ctx, common.PlainQuery{
				QueryType:   plugin.QueryTypeInput,
				QueryText:   "> ",
				ContextData: contextData,
			})
		}
		return widget.RunWidgetActionResult{Success: true}, nil

	default:
		return widget.RunWidgetActionResult{}, nil
	}
}

func (s *ShellPlugin) isSavedCommandRunning(savedKey string) bool {
	if sid, ok := s.savedCmdSessions.Load(savedKey); ok {
		if cs, exists := s.commandSessions.Load(sid); exists {
			running, _, _, _ := cs.snapshot()
			return running
		}
	}
	return false
}

func (s *ShellPlugin) translateWidget(ctx context.Context, key string) string {
	if s.api != nil {
		return s.api.GetTranslation(ctx, key)
	}
	return i18n.GetI18nManager().TranslateWox(ctx, key)
}

// isCommandEligibleForWidget excludes disabled presets and commands requiring context variables unavailable on the homepage.
func isCommandEligibleForWidget(cmd shellCommand) bool {
	if cmd.Disabled || strings.TrimSpace(cmd.Alias) == "" || strings.TrimSpace(cmd.Command) == "" {
		return false
	}
	for _, token := range shellContextVariables {
		if strings.Contains(cmd.Command, token) || strings.Contains(cmd.WorkingDirectory, token) {
			return false
		}
	}
	return true
}

func shellCommandNeedsQueryInput(cmd shellCommand) bool {
	return strings.Contains(cmd.Command, "{query}") || strings.Contains(cmd.Command, plugin.QueryVariableQuery)
}
