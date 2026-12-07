package smoke

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"wox/test/automationdriver"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
	"wox/util/clipboard"
)

// PreserveClipboard restores the platform clipboard after a smoke case changes it.
func PreserveClipboard(t *testing.T) {
	t.Helper()
	previousClipboard, err := clipboard.Read()
	if err != nil && !errors.Is(err, clipboard.NoDataErr()) {
		t.Fatalf("read clipboard before smoke case: %v", err)
	}
	t.Cleanup(func() {
		if previousClipboard != nil {
			if restoreErr := clipboard.Write(previousClipboard); restoreErr != nil {
				t.Errorf("restore clipboard after smoke case: %v", restoreErr)
			}
			return
		}
		if restoreErr := clipboard.WriteText(""); restoreErr != nil {
			t.Errorf("clear clipboard after smoke case: %v", restoreErr)
		}
	})
}

// CopySelectedResultAndWait selects Copy explicitly; a default Paste can send native input into the next case.
func CopySelectedResultAndWait(t *testing.T, ctx context.Context, client *automationdriver.Client, labelKey string, matches func(clipboard.Data) bool) {
	t.Helper()
	label := LocalizedText(t, ctx, client, labelKey)
	OpenResultActionPanel(t, ctx, client)
	var actionID string
	if _, err := client.WaitFor(ctx, func(snapshot woxwidget.AutomationSnapshot) bool {
		for _, node := range snapshot.Tree.Nodes {
			if strings.HasPrefix(node.AutomationID, "action-result-") && node.Role == woxui.AccessibilityRoleMenuItem && node.Label == label {
				actionID = node.AutomationID
				return true
			}
		}
		return false
	}); err != nil {
		t.Fatalf("wait for Copy action %q: %v", label, err)
	}
	// The fixture can still own the clipboard. Clear it so readback proves this action wrote it.
	if err := clipboard.WriteText(""); err != nil {
		t.Fatalf("clear clipboard before %q: %v", label, err)
	}
	t.Logf("activate %q (%s)", label, actionID)
	if err := client.Perform(ctx, actionID, woxui.AccessibilityActionActivate, ""); err != nil {
		t.Fatalf("activate %q: %v", label, err)
	}
	waitCtx, cancel := context.WithTimeout(ctx, automationdriver.ActionTimeout)
	defer cancel()
	WaitForLauncherHidden(t, waitCtx, client)
	if err := WaitForClipboard(waitCtx, clipboard.Read, matches); err != nil {
		t.Fatalf("wait for %q clipboard contents: %v", label, err)
	}
}

// CopySelectedResultText verifies the text restored by a result's Copy action.
func CopySelectedResultText(t *testing.T, ctx context.Context, client *automationdriver.Client, labelKey, expected string) {
	t.Helper()
	CopySelectedResultAndWait(t, ctx, client, labelKey, func(data clipboard.Data) bool {
		text, ok := data.(*clipboard.TextData)
		return ok && text.Text == expected
	})
}

// WaitForClipboard polls the requested OS format independently of the hidden window's frame cadence.
func WaitForClipboard[T any](ctx context.Context, read func() (T, error), matches func(T) bool) error {
	ctx, cancel := context.WithTimeout(ctx, automationdriver.ActionTimeout)
	defer cancel()
	ticker := time.NewTicker(25 * time.Millisecond)
	defer ticker.Stop()
	for {
		data, err := read()
		if err == nil && matches(data) {
			return nil
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("clipboard readback: %w (last format %T, read error %v)", ctx.Err(), data, err)
		case <-ticker.C:
		}
	}
}

// WaitForClipboardText also accepts text published alongside another native clipboard format.
func WaitForClipboardText(t *testing.T, ctx context.Context, expected string) {
	t.Helper()
	if err := WaitForClipboard(ctx, clipboard.ReadText, func(text string) bool { return text == expected }); err != nil {
		t.Fatalf("wait for clipboard text %q: %v", expected, err)
	}
}
