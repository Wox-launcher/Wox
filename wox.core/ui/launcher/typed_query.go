package launcher

import (
	"context"
	"fmt"
	"maps"
	"time"

	"wox/common"
	"wox/plugin"
	"wox/setting"
	"wox/setting/definition"
	"wox/setting/validator"
	"wox/ui/contract"
	launcherview "wox/ui/launcher/view"
	"wox/util"
	"wox/util/diagnostic"
	utilselection "wox/util/selection"
)

// sendCurrentQuery also accepts callers outside the native event loop.
func (a *App) sendCurrentQuery() error {
	var startErr error
	if err := a.runOnUI("submit current query", func() {
		startErr = a.submitQueryOnUI(nil)
	}); err != nil {
		return err
	}
	return startErr
}

// restartGuidanceQueryOnUI replaces a completed guidance form and registers its
// new query before another edit can take over the session.
func (a *App) restartGuidanceQueryOnUI() {
	// A previous form can still be painted during the typed-query grace period.
	if a.isDestroyed() || a.resultList.resultsQueryID != a.querySession.query.QueryID {
		return
	}
	query := a.querySession.query
	query.QueryID = newID()
	a.setQuery(query)
	if err := a.applyWindowBoundsOnUI(false); err != nil {
		util.GetLogger().Warn(a.lifecycleCtx, "resize launcher after guidance save: "+diagnostic.ErrorKind(err))
	}
	if err := a.submitQueryOnUI(nil); err != nil {
		util.GetLogger().Warn(a.lifecycleCtx, "refresh query after guidance save: "+diagnostic.ErrorKind(err))
	}
}

// submitQueryOnUI snapshots mutable editor data and registers the request in one
// UI turn. Core cancels the previous generation in arrival order, so dispatching
// StartQuery from a worker could let an older refresh cancel a newer keystroke.
func (a *App) submitQueryOnUI(extra common.ContextData) error {
	if a.isDestroyed() {
		return context.Canceled
	}
	c := &a.querySession
	// A selection carries its payload outside QueryText. Only a blank global
	// input goes to the homepage, even when opened through a query hotkey.
	if len(extra) == 0 && a.shouldRequestStartPage() {
		return a.requestStartPage()
	}

	if a.featureTip.view != nil {
		a.clearFeatureTip()
		if a.window != nil {
			_ = a.applyWindowBoundsOnUI(false)
		}
	}
	query := toCorePlainQuery(c.query)
	if len(extra) > 0 {
		if query.ContextData == nil {
			query.ContextData = make(common.ContextData, len(extra))
		}
		maps.Copy(query.ContextData, extra)
	}
	// The view can receive a synchronous response. Install all state before
	// calling the service and never clear a newer generation on failure.
	c.startQueryLoadingLocked()
	err := a.services.StartQuery(a.lifecycleCtx, contract.QueryRequest{
		UserEdited:         a.isPrimary && c.editedSinceShow && c.editedQueryID == query.QueryId,
		RequestID:          newID(),
		SessionID:          a.sessionID,
		Query:              query,
		SkipCompletionHint: query.QueryHint != nil || c.queryHintEditorState.candidate != nil || !a.generalSettings.Data().EnableQueryCompletionHint,
		SentTimestamp:      time.Now().UnixMilli(),
		RefinementScope:    a.resultList.refinementDefault.scope,
	}, a)
	if err != nil && c.query.QueryID == query.QueryId {
		c.resetQueryLoadingLocked()
	}
	return err
}

func (a *App) shouldRequestStartPage() bool {
	return a.globalInputEmpty() && (setting.NormalizeStartPage(a.show.StartPage) == setting.StartPageHomepage || a.canShowFeatureTip())
}

// requestStartPage runs on the UI thread, including during a fresh show. Register
// the replacement query before returning to the event loop, then load asynchronously.
func (a *App) requestStartPage() error {
	if a.isDestroyed() {
		return context.Canceled
	}
	requestTip := a.canShowFeatureTip()
	previousQueryID := a.querySession.query.QueryID
	a.querySession.queryComplete = false
	a.querySession.resetToGlobalInputLocked()
	a.previews.clearPluginPreviewContext()
	queryID := a.querySession.query.QueryID
	if pending := a.resultList.pendingSelection; pending != nil && pending.queryID == previousQueryID {
		pending.queryID = queryID
	}
	// The window-shown path owns the Glance refresh.
	a.glance.stopGlanceLocked(false)
	a.clearQueryAccessoriesLocked()
	ctx := a.lifecycleCtx
	if services, ok := a.services.(contract.QuerySelectionServices); ok {
		ctx = services.BeginSessionQuery(ctx, a.sessionID, queryID)
	}
	req := plugin.StartPageRequest{SessionID: a.sessionID, QueryID: queryID, Page: setting.NormalizeStartPage(a.show.StartPage)}
	if requestTip {
		req.ShowID = a.featureTip.showID
	}
	util.Go(ctx, "load start page", func() {
		a.loadStartPage(ctx, req)
	})
	return nil
}

func toCorePlainQuery(query plainQuery) common.PlainQuery {
	return common.PlainQuery{
		QueryId:   query.QueryID,
		QueryType: query.QueryType,
		QueryText: query.QueryText,
		QueryHint: query.QueryHint.Clone(),
		QuerySelection: utilselection.Selection{
			Type:      utilselection.SelectionType(query.QuerySelection.Type),
			Text:      query.QuerySelection.Text,
			FilePaths: append([]string(nil), query.QuerySelection.FilePaths...),
		},
		QueryScope:       toCoreQueryScope(query.QueryScope),
		QueryRefinements: cloneStringMap(query.QueryRefinements),
		ContextData:      common.ContextData(cloneStringMap(query.ContextData)),
	}
}

func toCoreQueryScope(scope queryScope) common.QueryScope {
	if len(scope.Plugins) == 0 {
		return common.QueryScope{}
	}
	plugins := make([]common.QueryScopePlugin, len(scope.Plugins))
	for index, item := range scope.Plugins {
		plugins[index] = common.QueryScopePlugin{PluginID: item.PluginID, Command: item.Command}
	}
	return common.QueryScope{Plugins: plugins}
}

func fromCoreQueryScope(scope common.QueryScope) queryScope {
	cloned := scope.Clone()
	if len(cloned.Plugins) == 0 {
		return queryScope{}
	}
	plugins := make([]queryScopePlugin, len(cloned.Plugins))
	for index, item := range cloned.Plugins {
		plugins[index] = queryScopePlugin{PluginID: item.PluginID, Command: item.Command}
	}
	return queryScope{Plugins: plugins}
}

// ApplyQueryResponse updates launcher rendering from one typed core snapshot.
func (a *App) ApplyQueryResponse(ctx context.Context, response contract.QueryResponse) {
	if util.IsDev() {
		util.GetLogger().Debug(context.Background(), fmt.Sprintf("native crash trace: query response enter queryId=%s results=%d final=%t", response.QueryID, len(response.Response.Results), response.IsFinal))
	}
	results := make([]queryResult, len(response.Response.Results))
	var formCache formDefinitionCache
	for index := range response.Response.Results {
		results[index] = fromCoreQueryResultWithCache(response.Response.Results[index], &formCache)
	}
	layout := fromCoreQueryLayout(response.Response.Layout)
	if len(response.Response.ScopeIcons) > 0 {
		layout.ScopeIcons = make([]woxImage, 0, len(response.Response.ScopeIcons))
		for _, icon := range response.Response.ScopeIcons {
			layout.ScopeIcons = append(layout.ScopeIcons, fromCoreImage(icon))
		}
	}
	refinements := fromCoreQueryRefinements(response.Response.Refinements)
	queryContext := queryContext{IsGlobalQuery: response.Response.Context.IsGlobalQuery, PluginID: response.Response.Context.PluginId,
		refinementDefaults: response.RefinementDefaults}
	if state := response.Response.EmptyState; state != nil {
		queryContext.emptyState = launcherview.LauncherEmptyState{Title: state.Title, SubTitle: state.SubTitle}
	}
	var pluginPreview *queryPreview
	if response.Response.PluginPreview != nil {
		converted := fromCorePreview(*response.Response.PluginPreview)
		pluginPreview = &converted
	}
	if err := a.runOnUI("apply query response", func() {
		if util.IsDev() {
			util.GetLogger().Debug(context.Background(), fmt.Sprintf("native crash trace: query response ui enter queryId=%s results=%d final=%t", response.QueryID, len(results), response.IsFinal))
		}
		if ctx.Err() == nil && !a.isDestroyed() && response.QueryID == a.querySession.query.QueryID {
			previewState := &a.previews.pluginPreview
			if previewState.preview != nil && (queryContext.IsGlobalQuery || queryContext.PluginID != previewState.pluginID) {
				a.previews.clearPluginPreviewContext()
			}
			if previewState.pluginID == common.ShellPluginID && previewState.preview != nil && pluginPreview != nil {
				// A changed launch directory needs a fresh PTY. Ordinary query generations keep the existing one.
				if previewState.preview.PreviewData != pluginPreview.PreviewData {
					a.previews.clearPluginPreviewContext()
				} else {
					previewState.preview = pluginPreview
				}
			}
			if previewState.preview == nil && pluginPreview != nil && pluginPreview.PreviewType == "woxview" {
				if service, ok := a.services.(interface {
					InstallPluginPreview(string, string, string, plugin.WoxPreview) bool
				}); ok {
					if !service.InstallPluginPreview(a.sessionID, response.QueryID, queryContext.PluginID, *response.Response.PluginPreview) {
						pluginPreview = nil
					}
				}
			}
			previewState.accept(queryContext, pluginPreview, response.QueryID)
			a.applyResults(response.QueryID, results, &layout, &refinements, &queryContext, response.Response.QueryStartTimestamp, response.IsFinal)
		}
		if util.IsDev() {
			util.GetLogger().Debug(context.Background(), fmt.Sprintf("native crash trace: query response ui exit queryId=%s", response.QueryID))
		}
	}); err != nil {
		util.GetLogger().Warn(ctx, "dispatch query response failed: "+diagnostic.ErrorKind(err))
	}
	if util.IsDev() {
		util.GetLogger().Debug(context.Background(), fmt.Sprintf("native crash trace: query response exit queryId=%s", response.QueryID))
	}
}

// ApplyQueryCompletionHint applies a typed inline-completion candidate.
func (a *App) ApplyQueryCompletionHint(ctx context.Context, queryID string, hint *plugin.QueryCompletionHint) {
	var converted *queryCompletionHint
	if hint != nil {
		converted = &queryCompletionHint{
			InputPrefix:            hint.InputPrefix,
			CompletionText:         hint.CompletionText,
			Suffix:                 hint.Suffix,
			Source:                 hint.Source,
			Score:                  hint.Score,
			DeletionReuseMinLength: hint.DeletionReuseMinLength,
		}
	}
	if err := a.runOnUI("apply query completion hint", func() {
		if ctx.Err() != nil || a.isDestroyed() || queryID != a.querySession.query.QueryID {
			return
		}
		if a.querySession.updateCompletionHintLocked(converted) {
			_ = a.window.Invalidate()
		}
	}); err != nil {
		util.GetLogger().Warn(ctx, "dispatch query completion hint failed: "+diagnostic.ErrorKind(err))
	}
}

// ApplyQueryError reports typed query failures without disturbing a newer query.
func (a *App) ApplyQueryError(ctx context.Context, queryID string, err error) {
	if err == nil {
		return
	}
	if dispatchErr := a.runOnUI("apply query error", func() {
		if ctx.Err() != nil || a.isDestroyed() {
			return
		}
		current := a.querySession.query.QueryID == queryID
		if current {
			a.querySession.resetQueryLoadingLocked()
			util.GetLogger().Warn(a.lifecycleCtx, fmt.Sprintf("query %s failed: %s", queryID, diagnostic.ErrorKind(err)))
			if a.window != nil {
				_ = a.window.Invalidate()
			}
		}
	}); dispatchErr != nil {
		util.GetLogger().Warn(ctx, "dispatch query error failed: "+diagnostic.ErrorKind(dispatchErr))
	}
}

// loadStartPage applies the tip and results together, only to their originating wake.
func (a *App) loadStartPage(ctx context.Context, req plugin.StartPageRequest) {
	response, err := a.services.QueryStartPage(ctx, req)
	queryID, results := req.QueryID, response.Results
	if ctx.Err() != nil {
		return
	}
	if err != nil {
		util.GetLogger().Warn(ctx, "load start page failed: "+diagnostic.ErrorKind(err))
		return
	}
	converted := make([]queryResult, len(results))
	var formCache formDefinitionCache
	for index := range results {
		converted[index] = fromCoreQueryResultWithCache(results[index], &formCache)
		converted[index].QueryID = queryID
	}
	if err := a.runOnUI("apply start page", func() {
		if ctx.Err() != nil || a.isDestroyed() || a.querySession.query.QueryID != queryID || (req.ShowID != "" && req.ShowID != a.featureTip.showID) {
			return
		}
		a.clearFeatureTip()
		if response.Tip != nil && req.ShowID != "" && a.canShowFeatureTip() && req.Page == setting.NormalizeStartPage(a.show.StartPage) {
			a.featureTip.view = response.Tip
			a.featureTip.ref = plugin.FeatureTipRef{StartPageRequest: req, TipID: response.Tip.ID}
		}
		a.applyResults(queryID, converted, &queryLayout{}, nil, &queryContext{IsGlobalQuery: true}, 0, true)
	}); err != nil {
		util.GetLogger().Warn(ctx, "dispatch start page failed: "+diagnostic.ErrorKind(err))
	}
}

type cachedFormDefinitions struct {
	ptr  *definition.PluginSettingDefinitionItem
	len  int
	defs []formDefinition
}

type formDefinitionCache []cachedFormDefinitions

// fromCoreFormDefinitionsCached converts core form definitions once per shared backing slice in a query batch.
func fromCoreFormDefinitionsCached(items definition.PluginSettingDefinitions, cache *formDefinitionCache) []formDefinition {
	if len(items) == 0 {
		return nil
	}
	ptr := &items[0]
	count := len(items)
	if cache != nil {
		for _, entry := range *cache {
			if entry.ptr == ptr && entry.len == count {
				return entry.defs
			}
		}
	}
	definitions := make([]formDefinition, 0, count)
	for _, item := range items {
		converted, ok := fromCoreFormDefinition(item)
		if ok {
			definitions = append(definitions, converted)
		}
	}
	if len(definitions) == 0 {
		definitions = nil
	}
	if cache != nil {
		*cache = append(*cache, cachedFormDefinitions{ptr: ptr, len: count, defs: definitions})
	}
	return definitions
}

func fromCoreQueryResult(result plugin.QueryResultUI) queryResult {
	return fromCoreQueryResultWithCache(result, nil)
}

func fromCoreQueryResultWithCache(result plugin.QueryResultUI, formCache *formDefinitionCache) queryResult {
	return queryResult{
		QueryID: result.QueryId, SourcePluginID: result.SourcePluginID,
		ID:                result.Id,
		Title:             result.Title,
		SubTitle:          result.SubTitle,
		listSubTitle:      result.ListSubTitle,
		Icon:              fromCoreImage(result.Icon),
		IconShowContainer: result.IconShowContainer,
		Preview:           fromCorePreview(result.Preview),
		TitleTags:         fromCoreTitleTags(result.TitleTags),
		Tails:             fromCoreTails(result.Tails),
		Actions:           fromCoreActions(result.Actions, formCache),
		DragData: func() *queryResultDragData {
			if result.DragData == nil {
				return nil
			}
			return &queryResultDragData{Type: result.DragData.Type, Files: append([]string(nil), result.DragData.Files...), PreventHideAfterDrag: result.DragData.PreventHideAfterDrag}
		}(),
		IsGroup:    result.IsGroup,
		score:      result.Score,
		groupScore: result.GroupScore,
	}
}

// fromCoreActions shares form conversions across actions in one published batch.
func fromCoreActions(actions []plugin.QueryResultActionUI, cache *formDefinitionCache) []resultAction {
	if len(actions) == 0 {
		return nil
	}
	converted := make([]resultAction, len(actions))
	for i := range actions {
		converted[i] = fromCoreResultActionWithCache(actions[i], cache)
	}
	return converted
}

func fromCoreResultAction(action plugin.QueryResultActionUI) resultAction {
	return fromCoreResultActionWithCache(action, nil)
}

func fromCoreResultActionWithCache(action plugin.QueryResultActionUI, formCache *formDefinitionCache) resultAction {
	var searchAliases []string
	if len(action.SearchAliases) > 0 {
		searchAliases = action.SearchAliases
	}
	return resultAction{
		RestoreDefault:         action.RestoreDefault,
		ID:                     action.Id,
		Type:                   action.Type,
		Name:                   action.Name,
		SearchAliases:          searchAliases,
		Icon:                   fromCoreImage(action.Icon),
		IsDefault:              action.IsDefault,
		PreventHideAfterAction: action.PreventHideAfterAction,
		ShowInToolbar:          action.ShowInToolbar,
		Hotkey:                 action.Hotkey,
		Form:                   fromCoreFormDefinitionsCached(action.Form, formCache),
		IsInjectedAction:       action.IsInjectedAction,
		IsSystemAction:         action.IsSystemAction,
		Tail:                   action.Tail,
		TailIcon:               fromCoreImage(action.TailIcon),
		ContextData:            cloneStringMap(action.ContextData),
	}
}

func fromCoreQueryLayout(layout plugin.QueryLayout) queryLayout {
	converted := queryLayout{
		ResultPreviewWidthRatio: layout.ResultPreviewWidthRatio, ChatMode: layout.ChatMode,
		WindowWidth: layout.WindowWidth, WindowHeight: layout.WindowHeight, Interactions: layout.Interactions,
	}
	if layout.Icon != nil {
		converted.Icon = fromCoreImage(*layout.Icon)
	}
	if layout.GridLayout != nil {
		converted.GridLayout = &gridLayout{
			Columns:     layout.GridLayout.Columns,
			ShowTitle:   layout.GridLayout.ShowTitle,
			ItemPadding: layout.GridLayout.ItemPadding,
			ItemMargin:  layout.GridLayout.ItemMargin,
			AspectRatio: layout.GridLayout.AspectRatio,
			Commands:    append([]string(nil), layout.GridLayout.Commands...),
		}
	}
	return converted
}

func fromCoreQueryRefinements(refinements []plugin.QueryRefinement) []queryRefinement {
	converted := make([]queryRefinement, len(refinements))
	for index, refinement := range refinements {
		options := make([]queryRefinementOption, len(refinement.Options))
		for optionIndex, option := range refinement.Options {
			options[optionIndex] = queryRefinementOption{
				Value: option.Value, Title: option.Title, Icon: fromCoreImage(option.Icon), Keywords: append([]string(nil), option.Keywords...), Count: option.Count,
			}
		}
		converted[index] = queryRefinement{
			ID: refinement.Id, Title: refinement.Title, Type: refinement.Type, Options: options,
			DefaultValue: append([]string(nil), refinement.DefaultValue...), Hotkey: refinement.Hotkey, Persist: refinement.Persist,
		}
	}
	return converted
}

func fromCoreImage(image common.WoxImage) woxImage {
	return woxImage{ImageType: image.ImageType, ImageData: image.ImageData, TemplateColor: image.TemplateColor}
}

func fromCoreFormDefinition(item definition.PluginSettingDefinitionItem) (formDefinition, bool) {
	if item.Type == definition.PluginSettingDefinitionTypeNewLine {
		return formDefinition{Type: string(item.Type)}, true
	}
	if item.Value == nil {
		return formDefinition{}, false
	}
	converted := formDefinition{Type: string(item.Type)}
	switch value := item.Value.(type) {
	case *definition.PluginSettingValueHead:
		converted.Value = formDefinitionValue{Content: value.Content, Tooltip: value.Tooltip}
	case *definition.PluginSettingValueTextBox:
		converted.Value = formDefinitionValue{Key: value.Key, Label: value.Label, Suffix: value.Suffix, DefaultValue: value.DefaultValue, Tooltip: value.Tooltip, MaxLines: value.MaxLines, Validators: fromCoreValidators(value.Validators)}
	case *definition.PluginSettingValueDirPath:
		converted.Value = formDefinitionValue{Key: value.Key, Label: value.Label, DefaultValue: value.DefaultValue, Tooltip: value.Tooltip, Validators: fromCoreValidators(value.Validators)}
	case *definition.PluginSettingValueFilePath:
		converted.Value = formDefinitionValue{Key: value.Key, Label: value.Label, DefaultValue: value.DefaultValue, Tooltip: value.Tooltip, Extensions: append([]string(nil), value.Extensions...), Validators: fromCoreValidators(value.Validators)}
	case *definition.PluginSettingValueCheckBox:
		converted.Value = formDefinitionValue{Key: value.Key, Label: value.Label, DefaultValue: value.DefaultValue, Tooltip: value.Tooltip}
	case *definition.PluginSettingValueSelect:
		converted.Value = formDefinitionValue{Key: value.Key, Label: value.Label, Suffix: value.Suffix, DefaultValue: value.DefaultValue, Tooltip: value.Tooltip, IsMulti: value.IsMulti, Filterable: value.Filterable, Options: fromCoreSelectOptions(value.Options), Validators: fromCoreValidators(value.Validators)}
	case *definition.PluginSettingValueSelectAIModel:
		converted.Value = formDefinitionValue{Key: value.Key, Label: value.Label, Suffix: value.Suffix, DefaultValue: value.DefaultValue, Tooltip: value.Tooltip, Validators: fromCoreValidators(value.Validators)}
	case *definition.PluginSettingValueWoxView:
		converted.Value = formDefinitionValue{Key: value.Key, Label: value.Label, Tooltip: value.Tooltip, ActionLabel: value.ActionLabel, Size: value.Size}
	case *definition.PluginSettingValueLabel:
		converted.Value = formDefinitionValue{Content: value.Content, Tooltip: value.Tooltip}
	case *definition.PluginSettingValueTable:
		columns := make([]formTableColumn, len(value.Columns))
		for index, column := range value.Columns {
			validators := fromCoreValidators(column.Validators)
			if column.EmptyAsZero {
				validators = optionalIntegerValidatorsForEmptyAsZero(validators)
			}
			variableOptions := make([]formVariableOption, len(column.VariableOptions))
			for i, option := range column.VariableOptions {
				variableOptions[i] = formVariableOption{Value: option.Value, Label: option.Label, Description: option.Description, Icon: option.Icon}
			}
			columns[index] = formTableColumn{
				Key: column.Key, Label: column.Label, Tooltip: column.Tooltip, Width: column.Width, Type: column.Type, HotkeyScope: string(column.Scope), Extensions: append([]string(nil), column.Extensions...),
				Validators: validators, SelectOptions: fromCoreSelectOptions(column.SelectOptions), TextMaxLines: column.TextMaxLines,
				HideInTable: column.HideInTable, HideInUpdate: column.HideInUpdate, AllowedHotkeyKinds: append([]string(nil), column.AllowedHotkeyKinds...),
				PreviewMatchedApps: column.PreviewMatchedApps, QueryVariableKind: column.QueryVariableKind, VariableOptions: variableOptions,
				Group: column.Group, EmptyAsZero: column.EmptyAsZero,
			}
		}
		groups := make([]formTableGroup, len(value.Groups))
		for index, group := range value.Groups {
			groups[index] = formTableGroup{Key: group.Key, Title: group.Title, Tooltip: group.Tooltip, CollapsedByDefault: group.CollapsedByDefault}
		}
		converted.Value = formDefinitionValue{
			Key: value.Key, DefaultValue: value.DefaultValue, Title: value.Title, Tooltip: value.Tooltip, Columns: columns, HotkeyIdentityField: value.HotkeyIdentityField,
			SortColumnKey: value.SortColumnKey, SortOrder: value.SortOrder, SearchColumnKey: value.SearchColumnKey,
			MaxHeight: value.MaxHeight, InlineTable: value.InlineTable, EnableSearch: value.EnableSearch, Groups: groups,
		}
	case *definition.PluginSettingValueHotkey:
		converted.Value = formDefinitionValue{Key: value.Key, Label: value.Label, Tooltip: value.Tooltip, DefaultValue: value.DefaultValue, HotkeyScope: string(value.Scope), AllowedHotkeyKinds: append([]string(nil), value.AllowedHotkeyKinds...)}
	case *definition.PluginSettingValueOCRModel:
		options := make([]formOption, len(value.Options))
		for index, option := range value.Options {
			options[index] = formOption{ID: option.ID, Value: option.ID, DisplayName: option.DisplayName, Description: option.Description, Languages: option.Languages, Recommended: option.Recommended, Available: option.Available, Status: option.Status, DownloadProgress: option.DownloadProgress, SizeMB: option.SizeMB, Error: option.Error}
		}
		converted.Value = formDefinitionValue{Key: value.Key, Label: value.Label, Tooltip: value.Tooltip, DefaultValue: value.DefaultValue, Options: options}
	case *definition.PluginSettingValueStats:
		rows := make([]formStatsRow, len(value.Rows))
		for index, row := range value.Rows {
			rows[index] = formStatsRow{Label: row.Label, Value: row.Value}
		}
		converted.Value = formDefinitionValue{Key: value.Key, Title: value.Title, Tooltip: value.Tooltip, Rows: rows}
	case *definition.PluginSettingValueService:
		actions := make([]formServiceAction, len(value.Actions))
		for index, action := range value.Actions {
			actions[index] = formServiceAction{ID: action.ID, Label: action.Label, Primary: action.Primary, Danger: action.Danger, Enabled: action.Enabled}
		}
		converted.Value = formDefinitionValue{Key: value.Key, Title: value.Title, Description: value.Description, Status: value.Status, Detail: value.Detail, Actions: actions}
	default:
		util.GetLogger().Warn(context.Background(), fmt.Sprintf("skip unsupported typed form definition %s (%T)", item.Type, item.Value))
		return formDefinition{}, false
	}
	return converted, true
}

func fromCoreSelectOptions(options []definition.PluginSettingValueSelectOption) []formOption {
	converted := make([]formOption, len(options))
	for index, option := range options {
		converted[index] = formOption{
			Label: option.Label, Value: option.Value, IsSelectAll: option.IsSelectAll,
			Icon: fromCoreImage(option.Icon),
		}
	}
	return converted
}

func fromCoreValidators(validators []validator.PluginSettingValidator) []formValidator {
	converted := make([]formValidator, len(validators))
	for index, item := range validators {
		converted[index].Type = string(item.Type)
		if value, ok := item.Value.(*validator.PluginSettingValidatorIsNumber); ok {
			converted[index].Value = formValidatorValue{IsInteger: value.IsInteger, IsFloat: value.IsFloat}
		}
	}
	return converted
}

// optionalIntegerValidatorsForEmptyAsZero keeps blank values valid for integer table columns.
func optionalIntegerValidatorsForEmptyAsZero(validators []formValidator) []formValidator {
	for index, item := range validators {
		if item.Type == "is_number" {
			item.Value.Optional = true
			item.Value.IsInteger = true
			validators[index] = item
			return validators
		}
	}
	return append(validators, optionalIntegerValidators(false, 0, 0, "")...)
}

func cloneStringMap(values map[string]string) map[string]string {
	if len(values) == 0 {
		return nil
	}
	copy := make(map[string]string, len(values))
	for key, value := range values {
		copy[key] = value
	}
	return copy
}

func typedQueryError(method string, err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("%s: %w", method, err)
}
