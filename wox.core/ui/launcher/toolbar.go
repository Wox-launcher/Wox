package launcher

import (
	"context"
	"fmt"
	"runtime"
	"strings"
	"time"

	"wox/common"
	"wox/setting"
	woxui "wox/ui/runtime"
	"wox/util"
	"wox/util/diagnostic"
)

func primaryHotkey(key string) string {
	if runtime.GOOS == "darwin" {
		return "command+" + key
	}
	return "control+" + key
}

// actionPanelHotkey returns the configured Action Hotkey, falling back to the new default.
func (a *App) actionPanelHotkey() string {
	if a != nil && a.generalSettings != nil {
		if hotkey := strings.TrimSpace(a.generalSettings.Data().ActionPanelHotkey); hotkey != "" {
			return hotkey
		}
	}
	return setting.DefaultActionPanelHotkey()
}

// refinementHotkey returns the configured filter shortcut or its original platform default.
func (a *App) refinementHotkey() string {
	if a != nil && a.generalSettings != nil {
		if hotkey := strings.TrimSpace(a.generalSettings.Data().RefinementHotkey); hotkey != "" {
			return hotkey
		}
	}
	return primaryHotkey("f")
}

// previewToggleHotkey returns the configured preview toggle shortcut, or empty when cleared.
func (a *App) previewToggleHotkey() string {
	if a != nil && a.generalSettings != nil {
		return strings.TrimSpace(a.generalSettings.Data().PreviewToggleHotkey)
	}
	return primaryHotkey("p")
}

// clearQueryHotkey returns the configured clear-query shortcut, or empty when unset or cleared.
// Unlike the other in-app shortcuts it has no default chord, so empty always means disabled.
func (a *App) clearQueryHotkey() string {
	if a != nil && a.generalSettings != nil {
		return strings.TrimSpace(a.generalSettings.Data().ClearQueryHotkey)
	}
	return ""
}

func normalizeToolbarHotkey(hotkey string) string {
	return strings.ToLower(strings.ReplaceAll(hotkey, " ", ""))
}

type toolbarMessage struct {
	IsCurrent          func() bool
	ID                 string                 `json:"Id"`
	Title              string                 `json:"Title"`
	Icon               woxImage               `json:"Icon"`
	Progress           *int                   `json:"Progress"`
	Indeterminate      bool                   `json:"Indeterminate"`
	Actions            []toolbarMessageAction `json:"Actions"`
	System             bool
	EmptyQueryFallback bool
}

type toolbarMessageAction struct {
	ShowInToolbar          bool
	Execute                func(context.Context) `json:"-"`
	QueryText              string
	SettingsPath           string
	SettingsParam          string
	ID                     string            `json:"Id"`
	Name                   string            `json:"Name"`
	Icon                   woxImage          `json:"Icon"`
	Hotkey                 string            `json:"Hotkey"`
	IsDefault              bool              `json:"IsDefault"`
	PreventHideAfterAction bool              `json:"PreventHideAfterAction"`
	ContextData            map[string]string `json:"ContextData"`
}

// systemToolbarEntry belongs to one launcher UI thread; later equal-priority messages win.
type systemToolbarEntry struct {
	message  toolbarMessage
	priority common.SystemToolbarPriority
	revision uint64
}

func (a *toolbarController) effectiveSystemToolbarMessage() *toolbarMessage {
	var selected *systemToolbarEntry
	for _, entry := range a.systemMessages {
		if entry.message.EmptyQueryFallback && (a.emptyQuery == nil || !a.emptyQuery() || a.activePluginToolbarMessage() != nil) {
			continue
		}
		if selected == nil || entry.priority > selected.priority || (entry.priority == selected.priority && entry.revision > selected.revision) {
			selected = entry
		}
	}
	if selected == nil {
		return nil
	}
	return &selected.message
}

func (a *toolbarController) effectiveToolbarMessage() *toolbarMessage {
	if message := a.effectiveSystemToolbarMessage(); message != nil {
		return message
	}
	return a.activePluginToolbarMessage()
}

// activePluginToolbarMessage excludes messages that no longer own the current plugin query.
func (a *toolbarController) activePluginToolbarMessage() *toolbarMessage {
	if a.toolbarMsg != nil && (a.toolbarMsg.IsCurrent == nil || a.toolbarMsg.IsCurrent()) {
		return a.toolbarMsg
	}
	return nil
}

// applySystemToolbarMessage saves each system message independently and starts its own expiry.
func (a *toolbarController) applySystemToolbarMessage(message toolbarMessage, priority common.SystemToolbarPriority, duration time.Duration) {
	if message.ID == "" {
		return
	}
	before := a.effectiveToolbarMessage()
	message.System = true
	if a.systemMessages == nil {
		a.systemMessages = make(map[string]*systemToolbarEntry)
	}
	a.systemMessageRevision++
	revision := a.systemMessageRevision
	a.systemMessages[message.ID] = &systemToolbarEntry{message: message, priority: priority, revision: revision}
	a.systemToolbarMessageChanged(before)
	if duration <= 0 {
		return
	}
	util.Go(a.lifecycleCtx, "expire system toolbar message", func() {
		timer := time.NewTimer(duration)
		defer timer.Stop()
		select {
		case <-a.lifecycleCtx.Done():
			return
		case <-timer.C:
		}
		if err := a.runOnUI("expire system toolbar message", func() {
			if a.lifecycleCtx.Err() == nil {
				a.expireSystemToolbarMessage(message.ID, revision)
			}
		}); err != nil {
			util.GetLogger().Warn(a.lifecycleCtx, "expire system toolbar message: "+err.Error())
		}
	})
}

// expireSystemToolbarMessage ignores timers for a replaced message with the same ID.
func (a *toolbarController) expireSystemToolbarMessage(id string, revision uint64) {
	entry := a.systemMessages[id]
	if entry == nil || entry.revision != revision {
		return
	}
	a.clearSystemToolbarMessage(id)
}

func (a *toolbarController) clearSystemToolbarMessage(id string) {
	if a.systemMessages[id] == nil {
		return
	}
	before := a.effectiveToolbarMessage()
	delete(a.systemMessages, id)
	a.systemToolbarMessageChanged(before)
}

// systemToolbarMessageChanged leaves an open panel alone when a lower-priority message changes.
func (a *toolbarController) systemToolbarMessageChanged(before *toolbarMessage) {
	if before != a.effectiveToolbarMessage() {
		if a.actions.actionPanel && a.actions.actionPanelPurpose == actionPanelPurposeToolbar {
			a.actions.hideActionPanel()
		}
		a.messageTruncated = false
	}
	a.toolbarRevision++
	_ = a.applyWindowBounds()
	_ = a.window().Invalidate()
}

func (a *toolbarController) applyToolbarMessage(message toolbarMessage) {
	before := a.effectiveToolbarMessage()
	if before != nil && before.System && !before.EmptyQueryFallback {
		a.toolbarMsg = &message
		a.toolbarRevision++
		_ = a.window().Invalidate()
		return
	}
	wasVisible := before != nil
	if before == nil || before.System || before.ID != message.ID {
		if a.actions.actionPanel && a.actions.actionPanelPurpose == actionPanelPurposeToolbar {
			a.actions.hideActionPanel()
		}
		a.messageTruncated = false
	}
	a.toolbarRevision++
	a.toolbarMsg = &message
	if a.actions.actionPanel && a.actions.actionPanelPurpose == actionPanelPurposeToolbar {
		a.actions.normalizeActionSelectionLocked()
	}
	panelVisible := a.actions.actionPanel
	panelClosed := false
	// About Menu defers presenting the latest toolbar message until it closes.
	if a.actions.shouldSyncActionPanelWithResults() {
		if len(a.actions.currentActionPanelEntries()) == 0 {
			panelClosed = a.actions.resetActionPanelLocked()
		} else {
			a.actions.normalizeActionSelectionLocked()
		}
	}
	// A newly visible status needs its own footer space even with no results.
	if panelVisible || wasVisible != (a.effectiveToolbarMessage() != nil) {
		_ = a.applyWindowBounds()
	}
	if panelClosed {
		a.restoreQueryTextInput()
	}
	_ = a.window().Invalidate()
}

func (a *toolbarController) clearToolbarMessageByID(toolbarMessageID string) {
	changed := false
	panelClosed := false
	if a.toolbarMsg != nil && a.toolbarMsg.ID == toolbarMessageID && a.effectiveSystemToolbarMessage() != nil {
		a.toolbarMsg = nil
		a.toolbarRevision++
		_ = a.window().Invalidate()
		return
	}
	if a.toolbarMsg != nil && a.toolbarMsg.ID == toolbarMessageID {
		if a.actions.actionPanel && a.actions.actionPanelPurpose == actionPanelPurposeToolbar {
			a.actions.hideActionPanel()
		}
		a.toolbarMsg = nil
		a.messageTruncated = false
		a.toolbarRevision++
		changed = true
		if a.actions.shouldSyncActionPanelWithResults() {
			if len(a.actions.currentActionPanelEntries()) == 0 {
				panelClosed = a.actions.resetActionPanelLocked()
			} else {
				a.actions.normalizeActionSelectionLocked()
			}
		}
	}

	if changed {
		_ = a.applyWindowBounds()
	}
	if panelClosed {
		a.restoreQueryTextInput()
	}
	_ = a.window().Invalidate()
}

// copyToolbarMessage copies the full, untruncated message shown by the launcher.
func (a *App) copyToolbarMessage() {
	message := a.toolbar.effectiveToolbarMessage()
	if message == nil || a.toolbar.writeClipboard == nil {
		return
	}
	if err := a.toolbar.writeClipboard(message.Title); err != nil {
		util.GetLogger().Error(a.lifecycleCtx, fmt.Sprintf("copy toolbar message: %v", err))
		a.actions.aboutMenuError = a.language.translate("i18n:ui_toolbar_copy_failed")
		if a.window != nil {
			_ = a.window.Invalidate()
		}
		return
	}
	a.actions.hideActionPanel()
}

// showFullToolbarMessage opens a persistent, scrollable toast with the actual message text.
func (a *App) showFullToolbarMessage() {
	message := a.toolbar.effectiveToolbarMessage()
	if message == nil || message.Title == "" || a.toolbar.showFullMessage == nil {
		return
	}
	text := message.Title
	a.actions.hideActionPanel()
	util.Go(a.lifecycleCtx, "show full toolbar message", func() {
		if !a.toolbar.showFullMessage(text) {
			util.GetLogger().Error(a.lifecycleCtx, "show full toolbar message failed")
		}
	})
}

func (a *toolbarController) onToolbarKey(event woxui.KeyEvent) bool {
	message := a.effectiveToolbarMessage()
	if message == nil || message.System || a.actions.actionPanel || (event.Key == woxui.KeyEnter && event.Modifiers == 0) {
		return false
	}
	for _, action := range message.Actions {
		if hotkeyMatches(action.Hotkey, event) {
			a.activateToolbarActionForMessage(message.ID, action.ID)
			return true
		}
	}
	return false
}

// activateToolbarActionForMessage resolves the action against the current visible message.
func (a *toolbarController) activateToolbarActionForMessage(messageID, actionID string) {
	message := a.effectiveToolbarMessage()
	if message == nil || message.ID != messageID || messageID == "" || actionID == "" {
		return
	}
	for _, action := range message.Actions {
		if action.ID == actionID {
			if message.System {
				a.activateSystemToolbarAction(action)
			} else {
				a.activatePluginToolbarAction(messageID, action)
			}
			return
		}
	}
}

// activateSystemToolbarAction routes pointer and keyboard actions through the same launcher commands.
func (a *toolbarController) activateSystemToolbarAction(action toolbarMessageAction) {
	a.actions.hideActionPanel()
	if action.Execute != nil {
		util.Go(a.lifecycleCtx, "system toolbar action", func() { action.Execute(util.WithSessionContext(a.lifecycleCtx, a.sessionID)) })
		return
	}
	if action.QueryText != "" {
		if err := a.openQuery(action.QueryText); err != nil {
			util.GetLogger().Error(a.lifecycleCtx, fmt.Sprintf("open toolbar query: %v", err))
		}
		return
	}
	if action.SettingsPath != "" {
		util.Go(a.lifecycleCtx, "open toolbar settings", func() {
			if err := a.openSettings(a.lifecycleCtx, common.SettingWindowContext{Path: action.SettingsPath, Param: action.SettingsParam}); err != nil {
				util.GetLogger().Error(a.lifecycleCtx, fmt.Sprintf("open toolbar settings: %v", err))
			}
		})
	}
}

// activatePluginToolbarAction executes a plugin action using the existing ownership checks.
func (a *toolbarController) activatePluginToolbarAction(messageID string, action toolbarMessageAction) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	err := a.services.ExecuteToolbarMessageAction(ctx, a.sessionID, messageID, action.ID)
	cancel()
	if err != nil {
		util.GetLogger().Warn(a.lifecycleCtx, "execute toolbar message action failed: "+diagnostic.ErrorKind(err))
		return
	}
	a.actions.hideActionPanel()
	if !action.PreventHideAfterAction {
		util.Go(a.lifecycleCtx, "hide launcher after toolbar action", func() {
			if err := a.runOnUI("hide launcher after toolbar action", func() {
				if err := a.hideWindow(true); err != nil {
					util.GetLogger().Warn(a.lifecycleCtx, "hide launcher after toolbar action failed: "+diagnostic.ErrorKind(err))
				}
			}); err != nil {
				util.GetLogger().Warn(a.lifecycleCtx, "dispatch launcher hide after toolbar action failed: "+diagnostic.ErrorKind(err))
			}
		})
	}
}
