package plugin

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"wox/util"
	"wox/util/clipboard"
	"wox/util/diagnostic"
	"wox/util/selection"
)

// QueryVariable is one {wox:...} environment placeholder requested by a trigger or query template.
type QueryVariable = string

const (
	QueryVariableQuery            QueryVariable = "{wox:query}"
	QueryVariableSelectedText     QueryVariable = "{wox:selected_text}"
	QueryVariableClipboardText    QueryVariable = "{wox:clipboard_text}"
	QueryVariableSelectedFile     QueryVariable = "{wox:selected_file}"
	QueryVariableActiveBrowserUrl QueryVariable = "{wox:active_browser_url}"
	QueryVariableFileExplorerPath QueryVariable = "{wox:file_explorer_path}"
)

// captureQueryInputs reads the clipboard before selection because selection retrieval may simulate Copy.
func captureQueryInputs(ctx context.Context, template string, readClipboard func() (string, error), readSelection func(context.Context) (selection.Selection, error)) (map[string]string, selection.Selection) {
	var selected selection.Selection
	values := make(map[string]string)
	if strings.Contains(template, QueryVariableClipboardText) {
		value, err := readClipboard()
		if err == nil {
			values[QueryVariableClipboardText] = value
		} else {
			util.GetLogger().Warn(ctx, fmt.Sprintf("failed to read clipboard query variable: %s", diagnostic.ErrorKind(err)))
		}
	}
	if strings.Contains(template, QueryVariableSelectedText) || strings.Contains(template, QueryVariableSelectedFile) {
		value, err := readSelection(ctx)
		if err == nil {
			selected = value
			if value.Type == selection.SelectionTypeText && strings.Contains(template, QueryVariableSelectedText) {
				values[QueryVariableSelectedText] = value.Text
			}
		} else {
			util.GetLogger().Warn(ctx, fmt.Sprintf("failed to read selection query variable: %s", diagnostic.ErrorKind(err)))
		}
	}
	return values, selected
}

// captureQueryVariables is shared by explicit hotkeys and the pre-activation snapshot.
func (m *Manager) captureQueryVariables(ctx context.Context, template string) (map[string]string, selection.Selection) {
	values, selected := captureQueryInputs(ctx, template, clipboard.ReadText, selection.GetSelected)
	if strings.Contains(template, QueryVariableActiveBrowserUrl) {
		values[QueryVariableActiveBrowserUrl] = m.lastBrowserURL()
	}
	if strings.Contains(template, QueryVariableFileExplorerPath) {
		values[QueryVariableFileExplorerPath] = m.getActiveFileExplorerPath(ctx)
	}
	return values, selected
}

// CaptureQueryVariables gathers only source context referenced by enabled plugins before Wox takes focus.
func (m *Manager) CaptureQueryVariables(ctx context.Context) (map[string]string, []string) {
	variables := m.requestedQueryVariables()
	if len(variables) == 0 {
		return nil, nil
	}
	values, selected := m.captureQueryVariables(ctx, strings.Join(variables, ""))
	if selected.Type == selection.SelectionTypeFile && slices.Contains(variables, QueryVariableSelectedFile) {
		return values, selected.FilePaths
	}
	return values, nil
}

// QueryVariablesRequireSelection also covers capture requested implicitly by saved templates.
func (m *Manager) QueryVariablesRequireSelection() bool {
	variables := m.requestedQueryVariables()
	return slices.Contains(variables, QueryVariableSelectedText) || slices.Contains(variables, QueryVariableSelectedFile)
}

// requestedQueryVariables shares the enabled-trigger snapshot between capture and its release guard.
func (m *Manager) requestedQueryVariables() []string {
	var variables []string
	for _, instance := range m.pluginInstancesSnapshot() {
		if instance == nil || pluginInstanceDisabled(instance) {
			continue
		}
		if provider, ok := instance.Plugin.(interface{ RequestedQueryVariables() []QueryVariable }); ok {
			for _, variable := range provider.RequestedQueryVariables() {
				if !slices.Contains(variables, variable) {
					variables = append(variables, variable)
				}
			}
		}
		instance.runtimeTriggerKeywordsMu.RLock()
		for _, option := range instance.runtimeTriggerOptions {
			for _, variable := range option.QueryVariables {
				if !slices.Contains(variables, variable) {
					variables = append(variables, variable)
				}
			}
		}
		instance.runtimeTriggerKeywordsMu.RUnlock()
	}
	return variables
}
