package paste

import (
	"context"
	"fmt"
	"time"
	"wox/util/window"
)

// ToWindow sends the current clipboard contents after the launcher hides and the target takes focus.
func ToWindow(ctx context.Context, windowID string, pid int, launcherVisible func(context.Context) bool) error {
	return simulatePasteAfterFocus(ctx, pid, func() error {
		focusCtx, cancel := context.WithTimeout(ctx, 400*time.Millisecond)
		defer cancel()
		ticker := time.NewTicker(10 * time.Millisecond)
		defer ticker.Stop()
		for launcherVisible(focusCtx) {
			select {
			case <-focusCtx.Done():
				return fmt.Errorf("launcher did not hide: %w", focusCtx.Err())
			case <-ticker.C:
			}
		}
		if err := window.FocusWindow(focusCtx, windowID, pid); err != nil {
			return err
		}
		if launcherVisible(focusCtx) {
			return fmt.Errorf("launcher reopened during focus restoration")
		}
		return focusCtx.Err()
	})
}
