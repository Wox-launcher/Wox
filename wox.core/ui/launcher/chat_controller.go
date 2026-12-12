package launcher

import (
	"context"

	"wox/common"
	"wox/ui/contract"
	launcherview "wox/ui/launcher/view"
	woxui "wox/ui/runtime"
)

type chatServices interface {
	Chat(context.Context, string, common.AIChatData) error
	ChatByID(context.Context, string, string) (common.AIChatData, error)
	DefaultChatModel(context.Context, string) (common.Model, error)
	SetDefaultChatModel(context.Context, string, common.Model) error
	DeleteChat(context.Context, string, string) error
	StopChat(context.Context, string, string) (bool, error)
	AnswerAIQuestion(context.Context, string, string, string) error
	contract.AICatalogSettingsServices
}

// chatController owns the shared conversation and attachment import lifetime.
// The dedicated window and launcher present this same session.
type chatController struct {
	services                          chatServices
	sessionID                         string
	lifecycleCtx                      context.Context
	runOnUI                           func(string, func()) error
	window                            func() *woxui.Window
	language                          *languageCatalog
	aiSettings                        func() *aiSettingsController
	usePinYin                         func() bool
	isPrimary                         bool
	chatWindowOpen                    func() bool
	chatWindowFocused                 func() bool
	chatSurfaceVisible                func() bool
	chatTextInputWindow               func() *woxui.Window
	chatPreviewSelected               func() bool
	selectedChatVisible               func(string) bool
	captureChatAttachmentImportTarget func(bool) (chatAttachmentImportTarget, bool)
	chatAttachmentImportTargetValid   func(chatAttachmentImportTarget) bool
	invalidateChatSurfaces            func()
	loadAIModels                      func()
	refreshAIMCPServerToolsLocked     func()
	applyWindowBounds                 func() error
	selectEntireQuery                 func()
	focusQuery                        func()
	openDedicatedChatWindow           func()
	focusHistorySearch                func(bool)
	closeOnEscape                     func() bool
	closePreviewWindow                func()
	restoreQueryTextInput             func()
	chatPreview                       *chatPreviewState
	chatHistoryOpen                   bool
	chatHistoryInitialized            bool
	chatHistoryChoiceRevision         uint64
	chatHistoryChoiceSaving           bool
	chatProjectChoice                 string
	chatProjectChoiceRevision         uint64
	chatProjectChoiceSaving           bool
	chatFullscreen                    bool
	chatImportQueue                   []chatAttachmentImportJob
	chatImportRunning                 bool
	chatImportEpoch                   uint64
	chatMarkdown                      chatMarkdownCache
}

// bindChat connects the shared session to its surfaces and shared AI catalogs.
func (a *App) bindChat() {
	c := &a.chat
	c.services = a.services
	c.sessionID = a.sessionID
	c.lifecycleCtx = a.lifecycleCtx
	c.runOnUI = a.runOnUI
	c.window = func() *woxui.Window { return a.window }
	c.language = &a.language
	c.aiSettings = func() *aiSettingsController { return a.aiSettings }
	c.usePinYin = func() bool { return a.generalSettings != nil && a.usePinYin() }
	c.isPrimary = a.isPrimary
	c.chatWindowOpen = a.chatWindow.chatWindowOpen
	c.chatWindowFocused = func() bool { return a.chatWindow.chatWindowFocused }
	c.chatSurfaceVisible = a.chatSurfaceVisible
	c.chatTextInputWindow = a.chatTextInputWindow
	// chatPreviewSelected reports whether the launcher's selected result shows the chat preview.
	c.chatPreviewSelected = func() bool {
		_, preview, visible := a.previews.selectedPreviewForLifecycle()
		return visible && preview.PreviewType == "chat"
	}
	c.selectedChatVisible = func(resultID string) bool {
		index := a.resultList.selected
		return index >= 0 && index < len(a.resultList.results) && a.resultList.results[index].Preview.PreviewType == "chat" && a.resultList.results[index].ID == resultID
	}
	c.captureChatAttachmentImportTarget = a.captureChatAttachmentImportTarget
	c.chatAttachmentImportTargetValid = a.chatAttachmentImportTargetValid
	c.invalidateChatSurfaces = a.invalidateChatSurfaces
	c.loadAIModels = a.loadAIModels
	c.refreshAIMCPServerToolsLocked = func() { a.aiSettings.refreshAIMCPServerToolsLocked() }
	c.applyWindowBounds = a.applyWindowBounds
	c.selectEntireQuery = a.querySession.selectEntireQuery
	c.focusQuery = func() {
		if a.host == nil || !a.queryCanFocus() {
			return
		}
		if !a.host.RequestFocus(launcherview.LauncherQueryInputKey) {
			// The query is mounted on the next frame when chat was fullscreen.
			a.host.ClearFocus()
		}
	}
	c.openDedicatedChatWindow = a.requestOpenDedicatedChatWindow
	c.focusHistorySearch = func(dedicated bool) {
		host := a.host
		if dedicated {
			host = a.chatWindow.chatHost
		}
		if host != nil {
			host.RequestFocus("chat-history-search")
		}
	}
	// closeOnEscape distinguishes direct chat launches (secondary previews, chrome-hidden
	// windows, and injected query hotkeys/tray/deeplinks) from typing "chat" in the query box.
	c.closeOnEscape = func() bool {
		if !a.isPrimary {
			return true
		}
		if a.show.HideQueryBox && a.show.HideToolbar {
			return true
		}
		switch a.show.ShowSource {
		case string(common.ShowSourceQueryHotkey), string(common.ShowSourceTrayQuery), string(common.ShowSourceDeeplink):
			return !a.querySession.editedSinceShow
		default:
			return false
		}
	}
	c.closePreviewWindow = a.closePreviewWindow
	c.restoreQueryTextInput = a.restoreQueryTextInput
}
