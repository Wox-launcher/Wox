package ui

import (
	"context"
	"errors"
	"fmt"
	"wox/network"

	"wox/common"
	"wox/common/widget"
	"wox/plugin"
	"wox/plugin/system/shell/interactive"
	"wox/setting"
	"wox/ui/contract"
	"wox/ui/widgetview"
	"wox/updater"
	"wox/util"
	"wox/util/diagnostic"
	"wox/util/window"

	"github.com/google/uuid"
)

// CoreServices implements the typed services consumed by the embedded UI.
type CoreServices struct{}

// OpenShellPreview resolves a Shell preview request to either a Core-owned Ghostty session or a read-only replay.
func (s *CoreServices) OpenShellPreview(ctx context.Context, sessionID string, options interactive.Options, size interactive.Size) (*interactive.Session, bool, error) {
	manager := plugin.GetPluginManager()
	if options.Mode == interactive.PreviewModeInteractive && !manager.OwnsPluginQueryContext(sessionID, common.ShellPluginID) {
		return nil, false, errors.New("interactive shell context is no longer available")
	}
	owner, ok := manager.GetSystemPlugin(common.ShellPluginID).(interface {
		OpenShellPreview(context.Context, interactive.Options, interactive.Size) (*interactive.Session, bool, error)
	})
	if !ok {
		return nil, false, errors.New("shell plugin is unavailable")
	}
	return owner.OpenShellPreview(ctx, options, size)
}

var _ contract.Services = (*CoreServices)(nil)
var _ contract.LanguagePackServices = (*CoreServices)(nil)
var updateChannelVersionsProvider = updater.GetUpdateChannelVersions

// NewCoreServices creates the process-local UI service facade.
func NewCoreServices() *CoreServices {
	plugin.GetPluginManager().Widgets.SetChartValidator(func(c *widget.Chart) error {
		if c.Series != nil {
			return c.ValidateSeries()
		}
		_, err := widgetview.ParseChart(c)
		return err
	})
	return &CoreServices{}
}

func (*CoreServices) Widgets() contract.Widgets {
	return plugin.GetPluginManager().Widgets
}

// Version returns the running core version without crossing the HTTP compatibility layer.
func (s *CoreServices) Version(_ context.Context, _ string) (string, error) {
	return updater.CURRENT_VERSION, nil
}

// BrowserExtensionConnected reports whether the browser system plugin has an active extension session.
func (s *CoreServices) BrowserExtensionConnected(_ context.Context, _ string) (bool, error) {
	return browserExtensionConnected(), nil
}

// browserExtensionConnected keeps the typed service and compatibility route on one status source.
func browserExtensionConnected() bool {
	const browserPluginID = common.BrowserPluginID
	sp := plugin.GetPluginManager().GetSystemPlugin(browserPluginID)
	if sp == nil {
		return false
	}
	connector, ok := sp.(interface{ IsExtensionConnected() bool })
	return ok && connector.IsExtensionConnected()
}

// UpdateChannelVersions returns typed update metadata for the settings UI.
func (s *CoreServices) UpdateChannelVersions(ctx context.Context, sessionID string) ([]contract.UpdateChannelVersion, error) {
	if network.IsOffline() {
		return nil, network.ErrOffline
	}
	versions := updateChannelVersionsProvider(uiServiceContext(ctx, sessionID))
	converted := make([]contract.UpdateChannelVersion, len(versions))
	for index, version := range versions {
		converted[index] = contract.UpdateChannelVersion{
			Channel:       version.Channel,
			LatestVersion: version.LatestVersion,
			Error:         version.Error,
		}
	}
	return converted, nil
}

// RuntimeStatuses returns typed plugin host state for the settings UI.
func (s *CoreServices) RuntimeStatuses(ctx context.Context, sessionID string) ([]contract.RuntimeStatus, error) {
	statuses := getRuntimeStatuses(uiServiceContext(ctx, sessionID))
	converted := make([]contract.RuntimeStatus, len(statuses))
	for index, status := range statuses {
		converted[index] = status
		converted[index].LoadedPluginNames = append([]string(nil), status.LoadedPluginNames...)
	}
	return converted, nil
}

// RestartRuntime restarts one recoverable plugin host through the core plugin manager.
func (s *CoreServices) RestartRuntime(ctx context.Context, sessionID string, runtime string) error {
	return restartRuntimeHost(uiServiceContext(ctx, sessionID), runtime)
}

// RefreshRuntime re-detects one plugin host interpreter and starts it when possible.
func (s *CoreServices) RefreshRuntime(ctx context.Context, sessionID string, runtime string) error {
	return refreshRuntimeHost(uiServiceContext(ctx, sessionID), runtime)
}

// AttachView binds the embedded launcher to the core-owned UI manager.
func (s *CoreServices) AttachView(view contract.View) {
	GetUIManager().AttachView(view)
}

// Ready applies core startup behavior after the native window is initialized.
func (s *CoreServices) Ready(ctx context.Context, sessionID string) error {
	ctx = uiServiceContext(ctx, sessionID)
	GetUIManager().PostUIReady(ctx)
	reconcilePreferredLanguage(ctx)
	refreshCachedLanguages(ctx)
	startCloudSyncManagerAfterUIReady(ctx)
	return nil
}

// RegisterInstance makes a secondary launcher addressable by its UI session.
func (s *CoreServices) RegisterInstance(_ context.Context, view contract.View) error {
	if view == nil || view.SessionID() == "" {
		return errors.New("secondary UI view and session are required")
	}
	GetUIManager().RegisterView(view)
	return nil
}

// DestroyInstance releases session-routed view and plugin query state.
func (s *CoreServices) DestroyInstance(ctx context.Context, sessionID string) error {
	if sessionID == "" {
		return nil
	}
	GetUIManager().UnregisterView(sessionID)
	GetUIManager().PostOnInstanceDestroyed(uiServiceContext(ctx, sessionID))
	return nil
}

// ResetAutomationSession clears query-owned core state without unregistering the primary UI.
func (s *CoreServices) ResetAutomationSession(ctx context.Context, sessionID string) error {
	plugin.GetPluginManager().ClearSessionState(uiServiceContext(ctx, sessionID), sessionID)
	// Reset persistent interactive shells so PTY/readline state (e.g. a pending ESC prefix)
	// cannot leak from one smoke case into the next.
	if shellOwner, ok := plugin.GetPluginManager().GetSystemPlugin(common.ShellPluginID).(interface {
		ResetInteractiveShell()
	}); ok {
		shellOwner.ResetInteractiveShell()
	}
	return nil
}

// LauncherShowOptions resolves the current launcher settings and screen position.
func (s *CoreServices) LauncherShowOptions(ctx context.Context, sessionID string) contract.ShowOptions {
	ctx = uiServiceContext(ctx, sessionID)
	GetUIManager().RefreshActiveWindowSnapshot(ctx)
	return getShowOptions(ctx, common.ShowContext{})
}

// AutomationShowOptions resolves the normal launcher settings and screen position for smoke tests.
func (s *CoreServices) AutomationShowOptions(ctx context.Context, sessionID string) contract.ShowOptions {
	options := s.LauncherShowOptions(ctx, sessionID)
	// Match the main hotkey's selection contract instead of the onboarding defaults.
	options.SelectAll = true
	options.ShowSource = string(common.ShowSourceDefault)
	return options
}

// Shown records that the launcher window became visible.
func (s *CoreServices) Shown(ctx context.Context, sessionID string) error {
	GetUIManager().PostOnShow(uiServiceContext(ctx, sessionID))
	return nil
}

// Hidden records that the final user-facing Wox window became hidden.
func (s *CoreServices) Hidden(ctx context.Context, sessionID string) error {
	GetUIManager().PostOnHide(uiServiceContext(ctx, sessionID))
	return nil
}

// RestoreActiveWindow reactivates the exact source window captured for a transient launcher.
func (s *CoreServices) RestoreActiveWindow(_ context.Context, _ string, snapshot common.ActiveWindowSnapshot) error {
	if snapshot.WindowId != "" {
		if window.ActivateWindow(window.ManagedWindow{Id: snapshot.WindowId, Pid: snapshot.Pid}) {
			return nil
		}
	} else if snapshot.Pid > 0 && window.ActivateWindowByPid(snapshot.Pid) {
		return nil
	}
	return fmt.Errorf("source window could not be activated: windowId=%q pid=%d", snapshot.WindowId, snapshot.Pid)
}

// FocusLost applies the core setting that controls focus-loss dismissal.
func (s *CoreServices) FocusLost(ctx context.Context, sessionID string) error {
	ctx = uiServiceContext(ctx, sessionID)
	woxSetting := setting.GetSettingManager().GetWoxSetting(ctx)
	if woxSetting.HideOnLostFocus.Get() {
		GetUIManager().GetUI(ctx).HideApp(ctx)
	}
	return nil
}

// QueryBoxFocused applies core-owned input-method behavior whenever launcher query focus returns.
func (s *CoreServices) QueryBoxFocused(ctx context.Context, sessionID string) error {
	GetUIManager().PostOnQueryBoxFocus(uiServiceContext(ctx, sessionID))
	return nil
}

// SettingViewChanged keeps core management state synchronized with the independent settings window.
func (s *CoreServices) SettingViewChanged(ctx context.Context, sessionID string, inSettingView bool) error {
	GetUIManager().PostOnSetting(uiServiceContext(ctx, sessionID), inSettingView)
	return nil
}

// OnboardingViewChanged keeps the independent onboarding window state synchronized with core.
func (s *CoreServices) OnboardingViewChanged(ctx context.Context, sessionID string, inOnboardingView bool) error {
	GetUIManager().PostOnOnboarding(uiServiceContext(ctx, sessionID), inOnboardingView)
	return nil
}

// StartQuery schedules the core query pipeline and streams typed snapshots to the view.
func (s *CoreServices) StartQuery(ctx context.Context, request contract.QueryRequest, view contract.QueryView) error {
	if view == nil {
		return errors.New("query view is required")
	}
	if request.SessionID == "" || request.Query.QueryId == "" {
		return errors.New("query session and query id are required")
	}
	ctx = s.BeginSessionQuery(ctx, request.SessionID, request.Query.QueryId)
	if request.Query.IsEmpty() {
		GetUIManager().refreshDoctorToolbarForEmptyQuery(ctx)
	}
	util.Go(ctx, "handle typed UI query", func() {
		runUIQuery(ctx, request, view)
	})
	return nil
}

// QueryStartPage returns the empty-query content for this launcher generation.
func (s *CoreServices) QueryStartPage(ctx context.Context, req plugin.StartPageRequest) (plugin.StartPageResponse, error) {
	ctx = util.WithQueryIdContext(uiServiceContext(ctx, req.SessionID), req.QueryID)
	if ctx.Err() != nil {
		return plugin.StartPageResponse{}, ctx.Err()
	}
	GetUIManager().refreshDoctorToolbarForEmptyQuery(ctx)
	return plugin.GetPluginManager().QueryStartPage(ctx, req), ctx.Err()
}

func (*CoreServices) FeatureTipPresented(ctx context.Context, ref plugin.FeatureTipRef) error {
	return plugin.GetPluginManager().FeatureTipPresented(ctx, ref)
}

func (*CoreServices) FinishFeatureTip(ctx context.Context, ref plugin.FeatureTipRef, actionID string) error {
	return plugin.GetPluginManager().FinishFeatureTip(uiServiceContext(ctx, ref.SessionID), ref, actionID)
}

// PrepareResultDrag captures ownership before the native drag can invalidate the
// result cache, and preserves the originating window for plugin callback API calls.
func (s *CoreServices) PrepareResultDrag(ctx context.Context, sessionID string, queryID string, resultID string) func(plugin.DragOutEvent) {
	manager := plugin.GetPluginManager()
	if manager == nil {
		return nil
	}
	pluginID := manager.PluginIDForCachedResult(sessionID, queryID, resultID)
	if pluginID == "" {
		return nil
	}
	ctx = util.WithQueryIdContext(uiServiceContext(ctx, sessionID), queryID)
	return func(event plugin.DragOutEvent) {
		manager.NotifyDragOut(ctx, pluginID, event)
	}
}

// DispatchWoxViewPreviewEvent delivers a callback from the preview's worker.
func (s *CoreServices) DispatchWoxViewPreviewEvent(ctx context.Context, sessionID, queryID, resultID, documentID string, event plugin.WoxViewPreviewEvent) error {
	return plugin.GetPluginManager().DispatchWoxViewPreviewEvent(ctx, sessionID, queryID, resultID, documentID, event)
}

// InstallPluginPreview retains the callback owner after the originating query is retired.
func (s *CoreServices) InstallPluginPreview(sessionID, queryID, ownerID string, preview plugin.WoxPreview) bool {
	return plugin.GetPluginManager().InstallPluginPreview(sessionID, queryID, ownerID, preview)
}

// RetirePluginPreview detaches an old document before a new context can install one.
func (s *CoreServices) RetirePluginPreview(sessionID, queryID, ownerID, documentID string) bool {
	return plugin.GetPluginManager().RetirePluginPreview(sessionID, queryID, ownerID, documentID)
}

// ReleasePluginPreview drops an installed plugin document after its context ends.
func (s *CoreServices) ReleasePluginPreview(sessionID, queryID, ownerID, documentID string) bool {
	return plugin.GetPluginManager().ReleasePluginPreview(sessionID, queryID, ownerID, documentID)
}

// ResolveDefaultAction restores a sleeping MRU result in the window that selected it.
func (s *CoreServices) ResolveDefaultAction(ctx context.Context, sessionID, queryID, resultID string) (plugin.QueryResultUI, string, error) {
	return plugin.GetPluginManager().ResolveDefaultAction(uiServiceContext(ctx, sessionID), sessionID, queryID, resultID)
}

// ExecuteAction dispatches one cached query-result action.
func (s *CoreServices) ExecuteAction(ctx context.Context, sessionID string, queryID string, resultID string, actionID string) error {
	ctx = util.WithQueryIdContext(uiServiceContext(ctx, sessionID), queryID)
	return plugin.GetPluginManager().ExecuteAction(ctx, sessionID, queryID, resultID, actionID)
}

// SubmitFormAction schedules one cached form action with already-decoded values.
func (s *CoreServices) SubmitFormAction(ctx context.Context, sessionID string, queryID string, resultID string, actionID string, values map[string]string) error {
	ctx = util.WithQueryIdContext(uiServiceContext(ctx, sessionID), queryID)
	util.Go(ctx, "submit typed UI form action", func() {
		if err := plugin.GetPluginManager().SubmitFormAction(ctx, sessionID, queryID, resultID, actionID, values); err != nil {
			logger.Error(ctx, "failed to submit UI form action: "+diagnostic.ErrorKind(err))
		}
	})
	return nil
}

// AcceptQueryCompletionHint records accepted inline-completion feedback.
func (s *CoreServices) AcceptQueryCompletionHint(ctx context.Context, sessionID string, inputPrefix string, completionText string, source string) error {
	ctx = uiServiceContext(ctx, sessionID)
	if !setting.GetSettingManager().RecordQueryCompletionFeedback(ctx, inputPrefix, completionText, source) {
		logger.Debug(ctx, "ignore invalid query completion feedback")
	}
	return nil
}

// ExecuteToolbarMessageAction invokes one action from the session-owned toolbar snapshot.
func (s *CoreServices) ExecuteToolbarMessageAction(ctx context.Context, sessionID string, toolbarMessageID string, actionID string) error {
	if toolbarMessageID == "" || actionID == "" {
		return errors.New("toolbar message and action ids are required")
	}
	return plugin.GetPluginManager().ExecuteToolbarMsgAction(uiServiceContext(ctx, sessionID), sessionID, toolbarMessageID, actionID)
}

// Attach tracing to the caller's context so window cancellation and deadlines reach Core.
func uiServiceContext(ctx context.Context, sessionID string) context.Context {
	if ctx == nil {
		ctx = util.NewTraceContext()
	} else if util.GetContextTraceId(ctx) == "" {
		ctx = context.WithValue(ctx, util.ContextKeyTraceId, uuid.NewString())
	}
	return util.WithSessionContext(ctx, sessionID)
}

// ResolveQueryHighlights reads only local, precompiled plugin declarations.
func (*CoreServices) ResolveQueryHighlights(text string) []common.QueryHighlightSpan {
	return plugin.GetPluginManager().ResolveQueryHighlights(text)
}

// ResolveQueryHint matches a declaration without invoking a plugin query.
func (s *CoreServices) ResolveQueryHint(ctx context.Context, text string) *common.QueryHint {
	return plugin.GetPluginManager().ResolveQueryHint(ctx, text)
}

// SelectedResultChanged updates selected-result plugin ownership for one launcher session.
func (s *CoreServices) SelectedResultChanged(ctx context.Context, sessionID, queryID, resultID string) {
	plugin.GetPluginManager().SelectResultContext(uiServiceContext(ctx, sessionID), sessionID, queryID, resultID)
}

// BeginSessionQuery invalidates stale results before background query work starts.
func (s *CoreServices) BeginSessionQuery(ctx context.Context, sessionID, queryID string) context.Context {
	ctx = util.WithQueryIdContext(uiServiceContext(ctx, sessionID), queryID)
	return GetUIManager().replaceSessionQuery(ctx, sessionID, queryID)
}

// RecordQuerySelection is separate from selected-result ownership, which includes automatic focus.
func (*CoreServices) RecordQuerySelection(ctx context.Context, sessionID, queryID, resultID string) {
	plugin.GetPluginManager().RecordQuerySelection(ctx, sessionID, queryID, resultID)
}
