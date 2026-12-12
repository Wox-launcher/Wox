package launcher

import (
	"context"

	"wox/common"
	"wox/plugin"
	"wox/util"
	"wox/util/diagnostic"
)

// reconcileSelectedPreview keeps stateful preview resources aligned with the selected render target.
func (a *previewController) reconcileSelectedPreview() {
	if err := a.runOnUI("reconcile selected preview", a.reconcileSelectedPreviewOnUI); err != nil {
		util.GetLogger().Warn(context.Background(), "dispatch selected preview reconciliation failed: "+diagnostic.ErrorKind(err))
	}
}

// reconcileSelectedPreviewOnUI serializes resource transitions after native thread ownership is established.
func (a *previewController) reconcileSelectedPreviewOnUI() {
	a.reconcilePreviewVisibility()
	result, preview, visible := a.selectedPreviewForLifecycle()
	if a.reconcileShell != nil {
		shell, ok := a.pluginPreview.result()
		if visible && ok && a.pluginPreview.pluginID == common.ShellPluginID && shell.Preview.PreviewType == plugin.WoxPreviewTypeShell {
			if preview.PreviewType == plugin.WoxPreviewTypeShell {
				shell = result
			}
			a.reconcileShell(shell)
		} else {
			a.reconcileShell(queryResult{})
		}
	}
	if a.window() != nil {
		key, html := a.inlineWebViewScriptTarget(preview, visible)
		a.window().RetainWebViewScriptTarget(key, html)
	}

	if !visible {
		a.releasePinnedPreviewImage()
		a.filePreview.cancelScheduledFilePreview()
		hideWebView := a.deactivatePreviewTypes("")
		if hideWebView {
			a.webView.hideWebView()
		}
		return
	}
	if a.resultList.resultsQueryID != a.querySession.query.QueryID {
		// Retained results still paint the old preview. Leave it in place
		// without starting obsolete work during the query transition.
		return
	}
	a.remotePreview.prepareRemotePreview(preview)
	preview = a.remotePreview.resolvePreview(preview)
	if a.woxView != nil && (preview.PreviewType != "woxview" || a.woxViewKey != result.QueryID+"\x00"+result.ID+"\x00woxview" || a.woxViewID != preview.WoxViewID) {
		a.clearWoxViewPreview()
	}
	// Release the old image even when the next surface bypasses buildPreviewBody.
	var imageSource woxImage
	if preview.PreviewType == "image" {
		imageSource, _ = parsePreviewImage(preview.PreviewData)
	}
	var media filePreviewContent
	nativeFilePath := ""
	nativeFileAutoLoad := false
	if preview.PreviewType == "file" {
		a.filePreview.prepareFilePreview(preview.PreviewData)
		filePreview := a.filePreview.filePreviewFor(preview.PreviewData)
		if filePreview.Kind == "image" {
			imageSource = filePreview.Image
		}
		if filePreview.Kind == "media" {
			media = filePreview
		}
		if filePreview.Kind == "native_file" {
			nativeFilePath = filePreview.NativeFilePath
			nativeFileAutoLoad = filePreview.NativeFileAutoLoad
		}
	} else {
		a.filePreview.cancelScheduledFilePreview()
	}

	if imageSource != a.pinnedPreview.source {
		a.releasePinnedPreviewImage()
	}

	previewType := preview.PreviewType
	if media.Path != "" {
		previewType = "local_media"
	}
	if nativeFilePath != "" {
		previewType = "native_file"
	}
	if nativeFilePath != "" && a.nativeFile.nativeFilePreviewTargetPath() != "" && a.nativeFile.nativeFilePreviewTargetPath() != nativeFilePath {
		// The native preview is an external child window, so replacing its controller path is not enough to remove the old HWND.
		a.nativeFile.deactivateNativeFilePreview()
	}
	hideWebView := a.deactivatePreviewTypes(previewType)
	webViewURLChanged := false
	switch preview.PreviewType {
	case "query_requirement_settings":
		if a.activateRequirementPreview(result, preview) != nil {
			a.deactivateRequirementForm()
		}
	case "trigger_keyword_conflict":
		if a.activateTriggerConflictPreview(result, preview) != nil {
			a.deactivateTriggerConflictPreview()
		}
	case "chat":
		if a.chat.activateChatPreview(result, preview) != nil {
			a.chat.deactivateChatPreview()
		}
	case "terminal":
		a.terminal.activateTerminalPreview(preview)
	case "webview":
		webViewURLChanged = a.webView.activateWebViewPreview(preview.PreviewData)
	}
	if media.Path != "" {
		a.filePreview.activateMedia(media)
	}
	if nativeFilePath != "" {
		if nativeFileAutoLoad || a.nativeFile.nativeFilePreviewManualPath == nativeFilePath {
			a.nativeFile.scheduleNativeFilePreview(nativeFilePath)
		}
	}
	if webViewURLChanged || hideWebView {
		// Detach before switching URLs: native Hide releases ephemeral pages but
		// preserves sessions explicitly configured to run in the background.
		a.webView.hideWebView()
	}
}

// selectedPreviewForLifecycle retains an already active native media session or WebView during the result grace period.
func (a *previewController) selectedPreviewForLifecycle() (queryResult, queryPreview, bool) {
	if a.isDestroyed() || !a.visible() {
		return queryResult{}, queryPreview{}, false
	}
	if result, ok := a.displayedPluginPreview(); ok {
		return result, result.Preview, launcherPreviewVisible(a.selectedPreviewLayout(), result.Preview)
	}
	if a.resultList.resultsQueryID == "" || a.resultList.selected < 0 || a.resultList.selected >= len(a.resultList.results) {
		return queryResult{}, queryPreview{}, false
	}
	result := a.resultList.results[a.resultList.selected]
	preview := result.Preview
	if !launcherPreviewVisible(a.selectedPreviewLayout(), preview) {
		return queryResult{}, queryPreview{}, false
	}
	if a.resultList.resultsQueryID != a.querySession.query.QueryID {
		if a.querySession.queryTransitionTimer == nil {
			return queryResult{}, queryPreview{}, false
		}
		retained := a.remotePreview.resolvePreview(preview)
		if retained.PreviewType == "file" {
			active := a.filePreview.media
			return result, preview, active != nil && active.path == retained.PreviewData
		}
		if a.webView.webViewPreviewData == "" || a.webView.webViewPreviewError != "" {
			return queryResult{}, queryPreview{}, false
		}
		if retained.PreviewType != "webview" || retained.PreviewData != a.webView.webViewPreviewData {
			return queryResult{}, queryPreview{}, false
		}
	}
	return result, preview, true
}

// deactivatePreviewTypes releases every stateful preview except the selected type.
func (a *previewController) deactivatePreviewTypes(keep string) bool {
	if keep != "woxview" && a.woxView != nil {
		a.clearWoxViewPreview()
	}
	if keep != "query_requirement_settings" {
		a.deactivateRequirementForm()
	}
	if keep != "trigger_keyword_conflict" {
		a.deactivateTriggerConflictPreview()
	}
	if !a.keepChatPreview(keep) {
		a.chat.deactivateChatPreview()
	}
	if keep != "terminal" {
		a.terminal.deactivateTerminalPreview()
	}
	if keep != "local_media" {
		a.filePreview.releaseMedia()
	}
	if keep != "native_file" {
		a.nativeFile.deactivateNativeFilePreview()
	}
	return keep != "webview" && a.webView.deactivateWebViewPreview()
}

// clearWoxViewPreview revokes queued events before another result is displayed.
func (a *previewController) clearWoxViewPreview() {
	if a.woxViewShown && a.woxViewID != "" {
		a.enqueueWoxViewLifecycle(a.woxViewResult, a.woxViewID, plugin.WoxViewPreviewEventHide, nil)
	}
	if a.woxView != nil {
		a.woxView.CancelPending()
	}
	if a.woxViewCancel != nil {
		a.woxViewCancel()
	}
	if a.woxViewEvents != nil {
		a.woxViewEvents.Close()
	}
	a.woxView, a.woxViewKey, a.woxViewData, a.woxViewID, a.woxViewCancel, a.woxViewEvents = nil, "", "", "", nil, nil
	a.woxViewResult = queryResult{}
	a.woxViewShown = false
	a.woxViewReady = nil
}

// keepChatPreview retains the chat surface when the selected preview is still an
// unresolved remote wrapper. Chat JSON is often large enough to be deferred, and
// tearing the surface down would drop fullscreen before the payload loads.
func (a *previewController) keepChatPreview(keep string) bool {
	if keep == "chat" {
		return true
	}
	return keep == "remote" && (a.resultList.layout.ChatMode || a.chat.chatFullscreen)
}

// inlineWebViewScriptTarget resolves core's remote preview envelope before checking
// document identity. Treating that envelope as a different page reloads the initial
// HTML on every ordinary result update and discards accepted scripts.
func (a *previewController) inlineWebViewScriptTarget(preview queryPreview, visible bool) (string, string) {
	if !visible || a.resultList.resultsQueryID != a.querySession.query.QueryID {
		return "", ""
	}
	preview = a.remotePreview.resolvePreview(preview)
	if preview.PreviewType == "webview" {
		if data, err := decodeWebViewPreview(preview.PreviewData); err == nil && data.URL == "" && data.HTML != "" {
			return a.webView.webViewDocumentKey(), data.HTML
		}
	}
	return "", ""
}

// hasInlinePreviewToRestore asks plugins for a fresh snapshot after reopening.
// Script updates deliberately do not replace the cached HTML, and the task may
// have finished while hidden, so no later heartbeat is guaranteed to repair it.
func (a *previewController) hasInlinePreviewToRestore() bool {
	if a.resultList.selected < 0 || a.resultList.selected >= len(a.resultList.results) {
		return false
	}
	key, _ := a.inlineWebViewScriptTarget(a.resultList.results[a.resultList.selected].Preview, true)
	return key != ""
}
