package plugin

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"testing"
	"wox/common"
	"wox/util"
)

type pasteTestUI struct {
	common.UI
	snapshot common.ActiveWindowSnapshot
	hide     func()
}

func (ui pasteTestUI) GetActiveWindowSnapshot(context.Context) common.ActiveWindowSnapshot {
	return ui.snapshot
}

func (ui pasteTestUI) HideApp(context.Context) {
	ui.hide()
}

func TestPastePreparesClipboardBeforeHidingLauncher(t *testing.T) {
	manager := GetPluginManager()
	previous := manager.GetUI()
	var steps []string
	manager.AttachUI(pasteTestUI{hide: func() { steps = append(steps, "hide") }})
	t.Cleanup(func() { manager.AttachUI(previous) })

	option := PasteOption{}.WithClipboardPreparation(func(context.Context) error {
		steps = append(steps, "prepare")
		return errors.New("clipboard write failed")
	})
	result := (&APIImpl{}).Paste(t.Context(), option)
	if result.Success || result.ErrMsg != "clipboard write failed" {
		t.Fatalf("paste result = %+v", result)
	}
	if !slices.Equal(steps, []string{"prepare", "hide"}) {
		t.Fatalf("paste steps = %v", steps)
	}
}

func TestPasteChecksLatestRecordedWindowWithOrWithoutQuery(t *testing.T) {
	manager := GetPluginManager()
	previous := manager.GetUI()
	t.Cleanup(func() { manager.AttachUI(previous) })
	manager.AttachUI(pasteTestUI{})
	query := Query{Id: "paste-test-query", SessionId: "paste-test-session", Env: QueryEnv{ActiveWindowId: "old-window", ActiveWindowPid: 41}}
	ctx := util.WithQueryIdContext(util.WithSessionContext(t.Context(), query.SessionId), query.Id)
	manager.resultStore.startQuery(ctx, query)
	t.Cleanup(func() { manager.resultStore.clearSession(query.SessionId) })
	api := &APIImpl{}
	option := PasteOption{Type: CopyTypeImage}
	if got := api.Paste(ctx, option); got.ErrMsg != "there is no recorded window to paste into" {
		t.Fatalf("paste with only an old query window = %+v", got)
	}
	manager.AttachUI(pasteTestUI{snapshot: common.ActiveWindowSnapshot{WindowId: "new-window", Pid: 42}})
	for _, pasteCtx := range []context.Context{ctx, t.Context()} {
		// A missing image stops before clipboard publication or native input.
		if got := api.Paste(pasteCtx, option); got.ErrMsg != "clipboard image is required" {
			t.Fatalf("paste with a recent window = %+v", got)
		}
	}

	// A recorded PID without a WindowId should still be accepted as a valid target.
	manager.AttachUI(pasteTestUI{snapshot: common.ActiveWindowSnapshot{Pid: 42}})
	if got := api.Paste(ctx, option); got.ErrMsg != "clipboard image is required" {
		t.Fatalf("paste with a PID-only window = %+v", got)
	}

	manager.AttachUI(pasteTestUI{snapshot: common.ActiveWindowSnapshot{}})
	if got := api.Paste(ctx, option); got.ErrMsg != "there is no recorded window to paste into" {
		t.Fatalf("paste with an empty window snapshot = %+v", got)
	}
}

func TestPasteKeepsWindowIDInternal(t *testing.T) {
	data, err := json.Marshal(QueryEnv{ActiveWindowId: "internal-window-id"})
	if err != nil {
		t.Fatal(err)
	}
	var public map[string]any
	if err := json.Unmarshal(data, &public); err != nil || public["ActiveWindowId"] != nil {
		t.Fatalf("window ID exposed in query environment: %s, %v", data, err)
	}
}

func TestClipboardContentRejectsMissingImage(t *testing.T) {
	if err := writeClipboardContent(t.Context(), CopyParams{Type: CopyTypeImage}); err == nil {
		t.Fatal("image paste accepted an empty image")
	}
}

// TestPasteRejectsReplacedTarget guards both PID and window identity before any clipboard mutation.
func TestPasteRejectsReplacedTarget(t *testing.T) {
	manager := GetPluginManager()
	previous := manager.GetUI()
	t.Cleanup(func() { manager.AttachUI(previous) })
	manager.AttachUI(pasteTestUI{snapshot: common.ActiveWindowSnapshot{WindowId: "current", Pid: 42}, hide: func() { t.Fatal("launcher hidden") }})
	option := PasteOption{}.WithClipboardPreparation(func(context.Context) error { t.Fatal("clipboard modified"); return nil })
	for _, test := range []PasteOption{option.WithExpectedWindow("old", 42), option.WithExpectedWindow("current", 41)} {
		if result := (&APIImpl{}).Paste(t.Context(), test); result.Success || result.ErrMsg == "" {
			t.Fatal("paste accepted a different window")
		}
	}
}
