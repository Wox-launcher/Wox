package plugin

import (
	"context"
	"errors"
	"slices"
	"testing"
	"wox/util/selection"
)

type stubRequestedQueryVariablesPlugin struct {
	Plugin
	variables []QueryVariable
}

func (s stubRequestedQueryVariablesPlugin) RequestedQueryVariables() []QueryVariable {
	return s.variables
}

// TestPassiveQueryVariableCaptureExcludesSelection verifies pre-activation capture accepts non-selection
// variables while rejecting or filtering out selection variables reserved for selection/hotkey queries.
func TestPassiveQueryVariableCaptureExcludesSelection(t *testing.T) {
	instance := &Instance{
		Plugin: stubRequestedQueryVariablesPlugin{
			variables: []QueryVariable{
				QueryVariableSelectedText,
				QueryVariableSelectedFile,
				QueryVariableClipboardText,
				QueryVariableActiveBrowserUrl,
				QueryVariableFileExplorerPath,
			},
		},
	}
	manager := &Manager{lifecycle: pluginLifecycle{instances: []*Instance{instance}}}
	if !manager.registerTriggerKeyword(instance, RegisterTriggerKeywordOption{Keyword: "g", QueryVariables: []string{QueryVariableClipboardText}}) {
		t.Fatal("failed to register clipboard query variable")
	}
	if manager.registerTriggerKeyword(instance, RegisterTriggerKeywordOption{Keyword: "g", QueryVariables: []string{QueryVariableSelectedText}}) {
		t.Fatal("runtime trigger must reject selection query variable")
	}
	if got, want := manager.requestedQueryVariables(), []string{QueryVariableClipboardText, QueryVariableActiveBrowserUrl, QueryVariableFileExplorerPath}; !slices.Equal(got, want) {
		t.Fatalf("requestedQueryVariables = %v, want %v", got, want)
	}
}

// TestTextQueryVariableCapture protects clipboard-before-selection ordering and on-demand reads.
func TestTextQueryVariableCapture(t *testing.T) {
	text := "original clipboard"
	clipboardReads, selectionReads := 0, 0
	readClipboard := func() (string, error) {
		clipboardReads++
		return text, nil
	}
	readSelection := func(context.Context) (selection.Selection, error) {
		selectionReads++
		text = "changed by copy"
		return selection.Selection{Type: selection.SelectionTypeText, Text: "selected"}, nil
	}
	ctx := context.Background()
	captureQueryInputs(ctx, "plain", readClipboard, readSelection)
	if clipboardReads != 0 || selectionReads != 0 {
		t.Fatal("plain query captured environment")
	}
	values, _ := captureQueryInputs(ctx, QueryVariableSelectedText+QueryVariableClipboardText+QueryVariableSelectedText, readClipboard, readSelection)
	if clipboardReads != 1 || selectionReads != 1 || values[QueryVariableClipboardText] != "original clipboard" || values[QueryVariableSelectedText] != "selected" {
		t.Fatalf("capture order or read count changed: %v, %d, %d", values, clipboardReads, selectionReads)
	}
	values, _ = captureQueryInputs(ctx, QueryVariableClipboardText+QueryVariableSelectedText,
		func() (string, error) { return "", errors.New("unavailable") },
		func(context.Context) (selection.Selection, error) {
			return selection.Selection{Type: selection.SelectionTypeFile}, nil
		})
	if len(values) != 0 {
		t.Fatal("unavailable text was treated as resolved")
	}
}

// Hotkeys and implicit Shell captures share a single selection read even when both file and text tokens occur.
func TestCaptureSelectedFilesOnce(t *testing.T) {
	reads := 0
	values, selected := captureQueryInputs(context.Background(), QueryVariableSelectedFile+QueryVariableSelectedText, nil,
		func(context.Context) (selection.Selection, error) {
			reads++
			return selection.Selection{Type: selection.SelectionTypeFile, FilePaths: []string{"a b", "c\nd"}}, nil
		})
	if reads != 1 || len(values) != 0 || len(selected.FilePaths) != 2 || selected.FilePaths[1] != "c\nd" {
		t.Fatalf("unexpected capture: reads=%d, values=%v, selection=%v", reads, values, selected)
	}
}
