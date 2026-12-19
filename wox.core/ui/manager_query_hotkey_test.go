package ui

import (
	"context"
	"testing"

	"wox/plugin"
	"wox/setting"
	"wox/ui/contract"
)

type toggleQueryHotkeyTestView struct {
	contract.View
	toggleCalls      int
	lastInstanceName string
	lastFocusUnfoc   bool
	toggleResult     contract.InstanceToggleResult
	toggleErr        error
	openCalls        int
}

func (v *toggleQueryHotkeyTestView) SessionID() string { return "primary" }

func (v *toggleQueryHotkeyTestView) ToggleVisibleInstance(_ context.Context, instanceName string, focusIfUnfocused bool) (contract.InstanceToggleResult, error) {
	v.toggleCalls++
	v.lastInstanceName = instanceName
	v.lastFocusUnfoc = focusIfUnfocused
	return v.toggleResult, v.toggleErr
}

func (v *toggleQueryHotkeyTestView) OpenInstance(_ context.Context, _ contract.OpenInstanceOptions) error {
	v.openCalls++
	return nil
}

func TestHasDynamicQueryVariable(t *testing.T) {
	static := []string{"", ">", "> ", "https://example.com", "w {wox:query}"}
	for _, query := range static {
		if plugin.HasDynamicQueryVariable(query) {
			t.Fatalf("HasDynamicQueryVariable(%q) = true, want false", query)
		}
	}

	dynamic := []string{
		"tr " + plugin.QueryVariableSelectedText,
		"open " + plugin.QueryVariableSelectedFile,
		"cb " + plugin.QueryVariableClipboardText,
		"url " + plugin.QueryVariableActiveBrowserUrl,
		"dir " + plugin.QueryVariableFileExplorerPath,
	}
	for _, query := range dynamic {
		if !plugin.HasDynamicQueryVariable(query) {
			t.Fatalf("HasDynamicQueryVariable(%q) = false, want true", query)
		}
	}
}

func TestIsPreviewQueryHotkey(t *testing.T) {
	if !isPreviewQueryHotkey(setting.QueryHotkey{HideQueryBox: true, HideToolbar: true}) {
		t.Fatal("expected preview query hotkey with HideQueryBox && HideToolbar to be true")
	}
	if isPreviewQueryHotkey(setting.QueryHotkey{HideQueryBox: true, HideToolbar: true, IsSilentExecution: true}) {
		t.Fatal("silent query hotkey must not be treated as preview query hotkey")
	}
	if isPreviewQueryHotkey(setting.QueryHotkey{HideQueryBox: true, HideToolbar: false}) {
		t.Fatal("query hotkey with visible toolbar must not be treated as preview query hotkey")
	}
	if isPreviewQueryHotkey(setting.QueryHotkey{}) {
		t.Fatal("normal query hotkey must not be treated as preview query hotkey")
	}
}

func TestTriggerQueryHotkeyToggleShortCircuitsOpen(t *testing.T) {
	tests := []struct {
		name               string
		hotkey             setting.QueryHotkey
		toggleResult       contract.InstanceToggleResult
		wantInstance       string
		wantFocusUnfocused bool
	}{
		{
			name: "static preview hotkey hidden",
			hotkey: setting.QueryHotkey{
				Hotkey:       "Cmd + Esc",
				Query:        ">",
				HideQueryBox: true,
				HideToolbar:  true,
			},
			toggleResult:       contract.InstanceToggleResultHidden,
			wantInstance:       previewQueryHotkeyInstanceName("Cmd + Esc"),
			wantFocusUnfocused: true,
		},
		{
			name: "static preview hotkey focused in place",
			hotkey: setting.QueryHotkey{
				Hotkey:       "Ctrl+Shift+G",
				Query:        "https://example.com",
				HideQueryBox: true,
				HideToolbar:  true,
			},
			toggleResult:       contract.InstanceToggleResultFocused,
			wantInstance:       previewQueryHotkeyInstanceName("Ctrl+Shift+G"),
			wantFocusUnfocused: true,
		},
		{
			name: "dynamic preview hotkey disables focus-in-place",
			hotkey: setting.QueryHotkey{
				Hotkey:       "Alt+T",
				Query:        "tr " + plugin.QueryVariableSelectedText,
				HideQueryBox: true,
				HideToolbar:  true,
			},
			toggleResult:       contract.InstanceToggleResultHidden,
			wantInstance:       previewQueryHotkeyInstanceName("Alt+T"),
			wantFocusUnfocused: false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			view := &toggleQueryHotkeyTestView{toggleResult: tc.toggleResult}
			manager := &Manager{
				primaryView: view,
				views:       map[string]contract.View{"primary": view},
			}
			if err := manager.triggerQueryHotkey(context.Background(), tc.hotkey); err != nil {
				t.Fatalf("triggerQueryHotkey returned unexpected error: %v", err)
			}
			if view.toggleCalls != 1 {
				t.Fatalf("toggleCalls = %d, want 1", view.toggleCalls)
			}
			if view.lastInstanceName != tc.wantInstance {
				t.Fatalf("instanceName = %q, want %q", view.lastInstanceName, tc.wantInstance)
			}
			if view.lastFocusUnfoc != tc.wantFocusUnfocused {
				t.Fatalf("focusIfUnfocused = %t, want %t", view.lastFocusUnfoc, tc.wantFocusUnfocused)
			}
			if view.openCalls != 0 {
				t.Fatalf("openCalls = %d, want 0", view.openCalls)
			}
		})
	}
}
