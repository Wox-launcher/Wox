package plugin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"
	"unicode"
	"wox/common"
	"wox/common/icons"
	"wox/i18n"
)

// registerTriggerKeyword serializes ownership checks and registration so concurrent plugins cannot both claim a keyword.
func (m *Manager) registerTriggerKeyword(instance *Instance, option RegisterTriggerKeywordOption) bool {
	ok, _ := m.lifecycle.registerTriggerKeyword(context.Background(), instance, option, true)
	return ok
}

// registerTriggerKeyword validates ownership, registers the runtime trigger, and optionally persists it.
func (l *pluginLifecycle) registerTriggerKeyword(ctx context.Context, instance *Instance, option RegisterTriggerKeywordOption, persist bool) (bool, bool) {
	keyword := option.Keyword
	if option.DebounceMs != nil && *option.DebounceMs < 0 {
		return false, false
	}
	if keyword == "" || keyword == "*" || strings.ContainsFunc(keyword, unicode.IsSpace) {
		return false, false
	}
	if option.QueryHint != nil {
		if option.QueryHint.Validate() != nil {
			return false, false
		}
		hint := option.QueryHint.Clone()
		hint.Elements = append([]common.QueryElement{{Id: "command", Kind: common.QueryElementText, Text: keyword + " "}}, hint.Elements...)
		if hint.Validate() != nil {
			return false, false
		}
	}
	for _, variable := range option.QueryVariables {
		if variable != QueryVariableClipboardText {
			return false, false
		}
	}
	l.runtimeTriggerRegistrationMu.Lock()
	for _, other := range l.pluginInstancesSnapshot() {
		if other == nil || other == instance || (other.Setting != nil && other.Setting.Disabled.Get()) {
			continue
		}
		if slices.Contains(other.GetTriggerKeywords(), keyword) {
			l.runtimeTriggerRegistrationMu.Unlock()
			return false, false
		}
	}
	option = cloneRegisterTriggerKeywordOption(option)
	option.QueryHint = option.QueryHint.PrepareHighlights()
	instance.runtimeTriggerKeywordsMu.Lock()
	changed := !slices.Contains(instance.runtimeTriggerKeywords, keyword)
	if changed {
		instance.runtimeTriggerKeywords = append(instance.runtimeTriggerKeywords, keyword)
	}
	if instance.runtimeTriggerOptions == nil {
		instance.runtimeTriggerOptions = make(map[string]RegisterTriggerKeywordOption)
	}
	previous, hadPrevious := instance.runtimeTriggerOptions[keyword]
	displayChanged := !hadPrevious || !equalTriggerKeywordDisplay(previous, option)
	instance.runtimeTriggerOptions[keyword] = option
	if changed || displayChanged {
		instance.triggerMetadataRevision.Add(1)
	}
	var snapshot []RegisterTriggerKeywordOption
	if persist && instance.process != nil {
		snapshot = instance.runtimeTriggerOptionSnapshotLocked()
	}
	instance.runtimeTriggerKeywordsMu.Unlock()
	if persist && instance.process != nil {
		instance.persistRuntimeTriggerKeywords(ctx, snapshot)
	}
	l.runtimeTriggerRegistrationMu.Unlock()
	if persist && (changed || displayChanged) {
		reloadSettingPlugins(ctx)
	}
	return true, changed
}

func equalTriggerKeywordDisplay(left, right RegisterTriggerKeywordOption) bool {
	if left.Description != right.Description {
		return false
	}
	var leftIcon, rightIcon common.WoxImage
	if left.Icon != nil {
		leftIcon = *left.Icon
	}
	if right.Icon != nil {
		rightIcon = *right.Icon
	}
	return leftIcon == rightIcon
}

// unregisterTriggerKeyword removes a runtime registration and updates persisted state for managed plugins.
func (l *pluginLifecycle) unregisterTriggerKeyword(ctx context.Context, instance *Instance, keyword string) bool {
	if instance == nil {
		return false
	}
	l.runtimeTriggerRegistrationMu.Lock()
	instance.runtimeTriggerKeywordsMu.Lock()
	changed := slices.Contains(instance.runtimeTriggerKeywords, keyword)
	if changed {
		instance.runtimeTriggerKeywords = slices.DeleteFunc(instance.runtimeTriggerKeywords, func(value string) bool { return value == keyword })
	}
	_, hadOption := instance.runtimeTriggerOptions[keyword]
	delete(instance.runtimeTriggerOptions, keyword)
	if changed || hadOption {
		instance.triggerMetadataRevision.Add(1)
	}
	var snapshot []RegisterTriggerKeywordOption
	if changed && instance.process != nil {
		snapshot = instance.runtimeTriggerOptionSnapshotLocked()
	}
	instance.runtimeTriggerKeywordsMu.Unlock()
	if changed && instance.process != nil {
		instance.persistRuntimeTriggerKeywords(ctx, snapshot)
	}
	l.runtimeTriggerRegistrationMu.Unlock()
	if changed {
		reloadSettingPlugins(ctx)
	}
	return true
}

// restoreRuntimeTriggerKeywords re-registers persisted runtime triggers for a sleeping or newly enabled plugin.
func (l *pluginLifecycle) restoreRuntimeTriggerKeywords(ctx context.Context, instance *Instance) {
	if instance == nil || instance.process == nil || instance.process.runtimeTriggers == nil {
		return
	}
	for _, option := range instance.process.runtimeTriggers.Get() {
		l.registerTriggerKeyword(ctx, instance, option, false)
	}
}

// TriggerKeywordConflict describes one non-global trigger keyword used by more than one enabled plugin.
// The conflict is kept in core because both Doctor and query dispatch need the same ownership rule.
type TriggerKeywordConflict struct {
	Keyword         string
	PluginInstances []*Instance
}

type TriggerKeywordConflictError struct {
	Conflict TriggerKeywordConflict
}

func (e *TriggerKeywordConflictError) Error() string {
	return fmt.Sprintf("trigger keyword conflict: %s", e.Conflict.Keyword)
}

func AsTriggerKeywordConflictError(err error) (*TriggerKeywordConflictError, bool) {
	var conflictErr *TriggerKeywordConflictError
	if errors.As(err, &conflictErr) {
		return conflictErr, true
	}
	return nil, false
}

type triggerKeywordConflictPreviewPlugin struct {
	PluginId   string
	PluginName string
	// The preview now renders each conflicted plugin with its real icon. Carrying
	// the normalized WoxImage here keeps UI on the same image contract as
	// plugin settings instead of inventing a preview-only icon fallback.
	Icon            common.WoxImage
	TriggerKeywords []string
	ReadOnly        bool
}

type triggerKeywordConflictPreviewData struct {
	Keyword          string
	Title            string
	Message          string
	Plugins          []triggerKeywordConflictPreviewPlugin
	ReservedKeywords map[string]string
}

func (m *Manager) findTriggerKeywordConflict(keyword string) (TriggerKeywordConflict, bool) {
	conflicts := m.findTriggerKeywordConflicts(keyword)
	if len(conflicts) == 0 {
		return TriggerKeywordConflict{}, false
	}
	return conflicts[0], true
}

func (m *Manager) findTriggerKeywordConflicts(targetKeyword string) []TriggerKeywordConflict {
	ownersByKeyword := map[string][]*Instance{}

	for _, pluginInstance := range m.pluginInstancesSnapshot() {
		if pluginInstance == nil || pluginInstance.Setting == nil || pluginInstance.Setting.Disabled.Get() {
			continue
		}

		seenInPlugin := map[string]struct{}{}
		for _, triggerKeyword := range pluginInstance.GetTriggerKeywords() {
			keyword := strings.TrimSpace(triggerKeyword)
			// Global "*" triggers intentionally overlap. Only concrete trigger keywords
			// can make an input like "color " ambiguous, so Doctor and query dispatch ignore "*".
			if keyword == "" || keyword == "*" {
				continue
			}
			if targetKeyword != "" && keyword != targetKeyword {
				continue
			}
			if _, exists := seenInPlugin[keyword]; exists {
				continue
			}
			seenInPlugin[keyword] = struct{}{}
			ownersByKeyword[keyword] = append(ownersByKeyword[keyword], pluginInstance)
		}
	}

	conflicts := make([]TriggerKeywordConflict, 0)
	for keyword, pluginInstances := range ownersByKeyword {
		if len(pluginInstances) <= 1 {
			continue
		}
		conflicts = append(conflicts, TriggerKeywordConflict{
			Keyword:         keyword,
			PluginInstances: pluginInstances,
		})
	}

	sort.Slice(conflicts, func(i, j int) bool {
		return conflicts[i].Keyword < conflicts[j].Keyword
	})
	return conflicts
}

func formatTriggerKeywordConflictDetails(ctx context.Context, conflicts []TriggerKeywordConflict) string {
	items := make([]string, 0, len(conflicts))
	for _, conflict := range conflicts {
		items = append(items, fmt.Sprintf("%s: %s", conflict.Keyword, strings.Join(triggerKeywordConflictPluginNames(ctx, conflict.PluginInstances), ", ")))
	}
	return strings.Join(items, "; ")
}

func triggerKeywordConflictPluginNames(ctx context.Context, pluginInstances []*Instance) []string {
	names := make([]string, 0, len(pluginInstances))
	for _, pluginInstance := range pluginInstances {
		if pluginInstance == nil {
			continue
		}
		names = append(names, pluginInstance.GetName(ctx))
	}
	return names
}

// reservedTriggerKeywords lets the editor check a replacement against enabled plugins
// without querying the plugin manager on every keystroke.
func (m *Manager) reservedTriggerKeywords(ctx context.Context, conflict TriggerKeywordConflict) map[string]string {
	reserved := make(map[string]string)
	for _, instance := range m.pluginInstancesSnapshot() {
		if instance == nil || instance.Setting == nil || instance.Setting.Disabled.Get() {
			continue
		}
		keywords := instance.GetTriggerKeywords()
		if slices.Contains(conflict.PluginInstances, instance) {
			// Editable static keywords are validated against the draft instead.
			keywords = instance.RuntimeOnlyTriggerKeywords()
			if slices.Contains(instance.RuntimeTriggerKeywords(), conflict.Keyword) {
				continue
			}
		}
		name := instance.GetName(ctx)
		for _, key := range keywords {
			if key = strings.TrimSpace(key); key != "" && key != "*" {
				reserved[key] = name
			}
		}
	}
	return reserved
}

func (m *Manager) buildTriggerKeywordConflictResponse(ctx context.Context, query Query, conflict TriggerKeywordConflict) QueryResponseUI {
	ownerPlugin := conflict.PluginInstances[0]
	pluginNames := triggerKeywordConflictPluginNames(ctx, conflict.PluginInstances)
	pluginNamesText := strings.Join(pluginNames, ", ")

	title := fmt.Sprintf(i18n.GetI18nManager().TranslateWox(ctx, "plugin_manager_trigger_keyword_conflict_title"), conflict.Keyword)
	subtitle := fmt.Sprintf(i18n.GetI18nManager().TranslateWox(ctx, "plugin_manager_trigger_keyword_conflict_subtitle"), pluginNamesText)

	previewPlugins := make([]triggerKeywordConflictPreviewPlugin, 0, len(conflict.PluginInstances))
	for _, pluginInstance := range conflict.PluginInstances {
		icon := pluginInstance.Metadata.GetIconOrDefault(pluginInstance.PluginDirectory, icons.Get(icons.BrandWox))
		// Runtime registrations cannot be removed by writing static settings.
		keywords := pluginInstance.StaticTriggerKeywords()
		readOnly := slices.Contains(pluginInstance.RuntimeTriggerKeywords(), conflict.Keyword)
		if readOnly {
			keywords = pluginInstance.GetTriggerKeywords()
		}
		previewPlugins = append(previewPlugins, triggerKeywordConflictPreviewPlugin{
			PluginId:        pluginInstance.Metadata.Id,
			PluginName:      pluginInstance.GetName(ctx),
			Icon:            pluginInstance.ConvertIcon(ctx, icon),
			TriggerKeywords: keywords,
			ReadOnly:        readOnly,
		})
	}
	previewData, marshalErr := json.Marshal(triggerKeywordConflictPreviewData{
		Keyword:          conflict.Keyword,
		Title:            title,
		Message:          fmt.Sprintf(i18n.GetI18nManager().TranslateWox(ctx, "plugin_manager_trigger_keyword_conflict_resolution_message"), conflict.Keyword),
		Plugins:          previewPlugins,
		ReservedKeywords: m.reservedTriggerKeywords(ctx, conflict),
	})
	if marshalErr != nil {
		logger.Error(ctx, fmt.Sprintf("failed to marshal trigger keyword conflict preview: %s", marshalErr.Error()))
		previewData = []byte(subtitle)
	}

	actions := make([]QueryResultAction, 0, len(conflict.PluginInstances))
	for _, pluginInstance := range conflict.PluginInstances {
		actions = append(actions, m.newTriggerKeywordConflictOpenPluginSettingAction(ctx, pluginInstance))
	}

	// Query-time blocking prevents two plugins from handling the same concrete trigger.
	// Returning a core-owned warning row is clearer than letting whichever plugin responds
	// first define the visible state while the other plugin also runs in the background.
	// A zero preview ratio hides that warning row so the resolver form can use the
	// full result area, matching Flutter's preview-only conflict surface.
	layout := previewOnlyQueryLayout(nil)
	result := m.PolishResult(ctx, ownerPlugin, query, layout, QueryResult{
		Title:    title,
		SubTitle: subtitle,
		Icon:     common.NewWoxImageEmoji("⚠️"),
		Preview: WoxPreview{
			PreviewType: WoxPreviewTypeTriggerKeywordConflict,
			PreviewData: string(previewData),
		},
		Actions: actions,
		Score:   1000000,
	})

	response := QueryResponse{
		Results: []QueryResult{result},
		Layout:  layout,
		Context: BuildQueryContext(query, nil),
	}
	responseUI := response.ToUI()
	for i := range responseUI.Results {
		responseUI.Results[i].QueryId = query.Id
	}
	return responseUI
}

func (m *Manager) BuildTriggerKeywordConflictResponse(ctx context.Context, query Query, conflict TriggerKeywordConflict) QueryResponseUI {
	// Error callers bypass the normal query pipeline, so create the result cache
	// here before polishing. That keeps result actions executable while still
	// avoiding plugin dispatch for the ambiguous trigger.
	m.resultStore.startQuery(ctx, query)
	return m.buildTriggerKeywordConflictResponse(ctx, query, conflict)
}

func (m *Manager) newTriggerKeywordConflictOpenPluginSettingAction(ctx context.Context, pluginInstance *Instance) QueryResultAction {
	return QueryResultAction{
		Id:                     fmt.Sprintf("%s_%s", systemActionOpenPluginSettingID, pluginInstance.Metadata.Id),
		Name:                   fmt.Sprintf(i18n.GetI18nManager().TranslateWox(ctx, "plugin_sys_open_plugin_settings"), pluginInstance.GetName(ctx)),
		SearchAliases:          []string{fmt.Sprintf(i18n.GetI18nManager().TranslateWoxEnUs(ctx, "plugin_sys_open_plugin_settings"), pluginInstance.Metadata.GetNameEn(ctx))},
		Icon:                   icons.Get(icons.ActionSettings),
		TailIcon:               pluginIdentityIcon(pluginInstance),
		IsSystemAction:         true,
		PreventHideAfterAction: true,
		Action: func(ctx context.Context, actionContext ActionContext) {
			m.ui.OpenSettingWindow(ctx, common.SettingWindowContext{
				Path:  "/plugin/setting",
				Param: pluginInstance.Metadata.Id,
			})
		},
	}
}

func (m *Manager) newTriggerKeywordConflictErrorIfNeeded(ctx context.Context, query Query) error {
	if query.TriggerKeyword == "" {
		return nil
	}

	conflict, found := m.findTriggerKeywordConflict(query.TriggerKeyword)
	if !found {
		return nil
	}

	// Trigger-keyword conflicts are parse-time errors. Returning a typed error from
	// NewQuery keeps lifecycle and dispatch from temporarily selecting the first
	// matching plugin as the owner of an ambiguous query.
	logger.Warn(ctx, fmt.Sprintf("trigger keyword conflict detected during query parse: pluginCount=%d", len(conflict.PluginInstances)))
	return &TriggerKeywordConflictError{Conflict: conflict}
}
