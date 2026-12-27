package plugin

import (
	"context"
	"fmt"
	"sync"
	"wox/common"
	"wox/i18n"
	"wox/util"
	"wox/util/diagnostic"
	"wox/util/paste"
)

// PasteOption accepts the same text and image content as Copy.
type PasteOption struct {
	Type     CopyType
	Text     string
	WoxImage *common.WoxImage

	prepareClipboard      func(context.Context) error
	hideBeforePreparation bool
	manualFallback        bool
	expectedWindow        string
	expectedPID           int
}

// WithClipboardPreparation lets built-in actions publish formats such as files and cached images.
func (option PasteOption) WithClipboardPreparation(prepareClipboard func(context.Context) error) PasteOption {
	option.prepareClipboard = prepareClipboard
	return option
}

// WithManualFallback offers manual paste only after publishing the requested content.
func (option PasteOption) WithManualFallback() PasteOption {
	option.manualFallback = true
	return option
}

// WithExpectedWindow prevents a delayed action from pasting into a later invocation's window.
func (option PasteOption) WithExpectedWindow(id string, pid int) PasteOption {
	option.expectedWindow, option.expectedPID = id, pid
	return option
}

// WithEarlyHide lets built-in writers that work without launcher focus prepare after dismissal.
func (option PasteOption) WithEarlyHide() PasteOption {
	option.hideBeforePreparation = true
	return option
}

// PasteResult reports whether Core sent the shortcut after verifying focus.
type PasteResult struct {
	Success bool
	ErrMsg  string
}

var pasteMu sync.Mutex

// Paste publishes the requested content and restores Wox's latest recorded window.
func (a *APIImpl) Paste(ctx context.Context, option PasteOption) PasteResult {
	if !a.pluginInstance.HasCapability(PluginCapabilityClipboardWrite) {
		a.Log(ctx, LogLevelWarning, "permission denied: clipboard_write capability not declared")
		return PasteResult{ErrMsg: "permission denied: clipboard_write capability not declared"}
	}
	// Serialize publication and shortcut delivery so concurrent Paste calls cannot exchange clipboard contents.
	pasteMu.Lock()
	defer pasteMu.Unlock()
	if err := ctx.Err(); err != nil {
		return PasteResult{ErrMsg: err.Error()}
	}
	ui := GetPluginManager().GetUI()
	if ui == nil {
		return PasteResult{ErrMsg: "the launcher is unavailable"}
	}
	target := ui.GetActiveWindowSnapshot(ctx)
	if (option.expectedPID > 0 && option.expectedPID != target.Pid) || (option.expectedWindow != "" && option.expectedWindow != target.WindowId) {
		return PasteResult{ErrMsg: "the recorded paste target changed"}
	}
	// History actions can still publish their content for manual paste when no window was recorded.
	if target.WindowId == "" && target.Pid <= 0 && option.prepareClipboard == nil {
		return PasteResult{ErrMsg: "there is no recorded window to paste into"}
	}
	if option.Type == CopyTypePlainText && option.Text == "" {
		return PasteResult{ErrMsg: "paste text is empty"}
	}
	// Capture the target before dismissal. Other providers still need launcher focus to write.
	hideFirst := option.prepareClipboard != nil && option.hideBeforePreparation
	if hideFirst {
		ui.HideApp(ctx)
	}
	var err error
	if option.prepareClipboard != nil {
		err = option.prepareClipboard(ctx)
	} else {
		err = writeClipboardContent(ctx, CopyParams{Type: option.Type, Text: option.Text, WoxImage: option.WoxImage})
	}
	if !hideFirst && (err == nil || option.prepareClipboard != nil) {
		ui.HideApp(ctx)
	}
	if err != nil {
		util.GetLogger().Warn(ctx, fmt.Sprintf("clipboard preparation for paste failed: %s", diagnostic.ErrorKind(err)))
		return PasteResult{ErrMsg: err.Error()}
	}
	if target.WindowId == "" && target.Pid <= 0 {
		return PasteResult{ErrMsg: i18n.GetI18nManager().TranslateWox(ctx, "plugin_paste_manually")}
	}
	if err := paste.ToWindow(ctx, target.WindowId, target.Pid, ui.IsVisible); err != nil {
		util.GetLogger().Warn(ctx, fmt.Sprintf("automatic paste failed: %s", diagnostic.ErrorKind(err)))
		if option.prepareClipboard != nil || option.manualFallback {
			return PasteResult{ErrMsg: i18n.GetI18nManager().TranslateWox(ctx, "plugin_paste_manually")}
		}
		return PasteResult{ErrMsg: fmt.Sprintf("automatic paste failed: %v", err)}
	}
	util.GetLogger().Info(ctx, "simulate paste clipboard success")
	return PasteResult{Success: true}
}
