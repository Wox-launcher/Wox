package launcher

import (
	"testing"

	woxui "wox/ui/runtime"
)

// Deleting several characters before another backend response must keep the hint visible.
func TestCompletionHintRapidDeletion(t *testing.T) {
	a := bindTestApp(&App{
		querySession: queryController{
			completionHint: &queryCompletionHint{
				InputPrefix: "settin", CompletionText: "setting", Suffix: "g", DeletionReuseMinLength: 3,
			},
		},
	})
	for _, text := range []string{"setti", "sett", "set"} {
		a.querySession.reuseCompletionHintLocked(text)
		if a.querySession.completionHint == nil || a.querySession.completionHint.InputPrefix != text || text+a.querySession.completionHint.Suffix != "setting" {
			t.Fatalf("hint after deletion to %q = %#v", text, a.querySession.completionHint)
		}
	}
	a.querySession.reuseCompletionHintLocked("se")
	if a.querySession.completionHint != nil {
		t.Fatal("hint must disappear below the history minimum")
	}
}

// Only changes to the visible suggestion should schedule another frame.
func TestCompletionHintRepaint(t *testing.T) {
	a := bindTestApp(&App{querySession: queryController{
		query:  newInputQuery("set"),
		editor: woxui.NewTextEditor("set"),
	}})
	q := &a.querySession
	q.completionEnabled = func() bool { return true }
	if q.updateCompletionHintLocked(nil) {
		t.Fatal("empty reply repainted an empty hint")
	}
	if !q.updateCompletionHintLocked(&queryCompletionHint{InputPrefix: "set", CompletionText: "setting", Suffix: "ting"}) {
		t.Fatal("new hint did not request a repaint")
	}
	updated := &queryCompletionHint{InputPrefix: "set", CompletionText: "setting", Suffix: "ting", Score: 42, DeletionReuseMinLength: 3}
	if q.updateCompletionHintLocked(updated) || q.completionHint != updated {
		t.Fatal("metadata change should update the hint without repainting")
	}
	a.ApplyQueryCompletionHint(t.Context(), "older", nil)
	if q.completionHint != updated {
		t.Fatal("late reply cleared the current hint")
	}
	if !q.updateCompletionHintLocked(&queryCompletionHint{InputPrefix: "set", CompletionText: "setup", Suffix: "up"}) {
		t.Fatal("changed suffix did not request a repaint")
	}
	if !q.updateCompletionHintLocked(nil) || q.completionHint != nil {
		t.Fatal("clearing a visible hint should request a repaint")
	}
}

func TestCompletionHintReuseBoundaries(t *testing.T) {
	for _, tc := range []struct {
		name, prefix, completion, text string
		minimum                        int
		want                           bool
	}{
		{"append", "set", "setting", "sett", 0, true},
		{"complete", "sett", "setting", "setting", 3, false},
		{"clear", "sett", "setting", "", 3, false},
		{"replace", "sett", "setting", "song", 3, false},
		{"plugin command", "cmd sta", "cmd start ", "cmd st", 0, false},
		{"unicode", "你好世界", "你好世界啊", "你好世", 3, true},
		{"unicode minimum", "你好世", "你好世界", "你好", 3, false},
		{"whitespace minimum", "  sett", "  setting", "  se", 3, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := bindTestApp(&App{querySession: queryController{completionHint: &queryCompletionHint{InputPrefix: tc.prefix, CompletionText: tc.completion, DeletionReuseMinLength: tc.minimum}}})
			a.querySession.reuseCompletionHintLocked(tc.text)
			if (a.querySession.completionHint != nil) != tc.want {
				t.Fatalf("hint = %#v, want present %t", a.querySession.completionHint, tc.want)
			}
		})
	}
}
