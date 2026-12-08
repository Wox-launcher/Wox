package plugin

import (
	"context"
	"slices"
	"sort"
)

// PolishUpdatableResult normalizes only supplied fields before merging them into the cached result.
// Keep this patch flow separate from initial polish: nil fields retain cached values,
// and updates must not repeat ranking or wrap the cached preview in a remote URL.
func (m *Manager) PolishUpdatableResult(ctx context.Context, pluginInstance *Instance, result UpdatableResult) UpdatableResult {
	// Get result cache to update it
	resultCache, found := m.resultStore.findWithContext(ctx, result.Id)
	if !found || resultCache.PluginInstance != pluginInstance {
		return result
	}

	return m.polishCachedResultUpdate(ctx, resultCache, result)
}

// polishCachedResultUpdate patches the same snapshot whose ownership the API verified.
func (m *Manager) polishCachedResultUpdate(ctx context.Context, resultCache *QueryResultCache, result UpdatableResult) UpdatableResult {
	pluginInstance := resultCache.PluginInstance
	// Polish actions if they are being updated
	if result.Actions != nil {
		actions := *result.Actions

		normalizeResultActionDefaults(actions)
		// Updates must convert both action images, just like initial results.
		convertActionIcons(ctx, actions, pluginInstance, nil)
		m.attachExternalActionCallbacks(pluginInstance.implementationSlot(), actions)

		ensureDefaultResultAction(actions)
		normalizeResultActionHotkeys(actions)

		// Move default action to first position
		sort.Slice(actions, func(i, j int) bool {
			return actions[i].IsDefault
		})

		bindingResult := resultCache.Result
		bindingResult.Actions = actions
		if resultCache.Query.Env.IsHomepage {
			// Homepage rows preserve their core actions across in-place snapshot updates
			// because updatableResultFromCache strips system actions from result.Actions.
			for _, action := range resultCache.Result.Actions {
				if action.IsSystemAction && action.Id != systemActionSetResultHotkeyID && action.Id != systemActionSetResultAliasID {
					actions = append(actions, action)
				}
			}
			actions = append(actions, m.newResultBindingActions(ctx, pluginInstance, resultCache.Query, bindingResult, resultCache.SourceResultHash)...)
		} else {
			// Regular queries regenerate system actions to reflect pin/unpin and homepage membership changes.
			actions = append(actions, m.getDefaultActions(ctx, pluginInstance, resultCache.Query, bindingResult, resultCache.SourceResultHash)...)
		}

		m.translateResultActions(ctx, pluginInstance, actions)

		result.Actions = &actions

		// Merge callbacks that cannot round-trip through plugin hosts.
		for i := range actions {
			// Find matching action in cache by ID
			var cachedAction *QueryResultAction
			for j := range resultCache.Result.Actions {
				if !resultCache.Result.Actions[j].IsInjectedAction && resultCache.Result.Actions[j].Id == actions[i].Id {
					cachedAction = &resultCache.Result.Actions[j]
					break
				}
			}

			// Preserve callbacks when a host returns only UI-safe fields.
			if cachedAction != nil {
				if actions[i].Type == cachedAction.Type && actions[i].HostCallbackId == "" {
					actions[i].HostCallbackId = cachedAction.HostCallbackId
				}
				if actions[i].Action == nil && cachedAction.Action != nil {
					actions[i].Action = cachedAction.Action
				}
				if actions[i].Type == QueryResultActionTypeForm && actions[i].OnSubmit == nil && cachedAction.OnSubmit != nil {
					actions[i].OnSubmit = cachedAction.OnSubmit
				}
			}
		}

		// Update cache with merged actions
		resultCache.Result.Actions = actions
	}

	// Translate title if present
	if result.Title != nil {
		translated := m.translatePlugin(ctx, pluginInstance, *result.Title)
		result.Title = &translated
		resultCache.Result.Title = translated
	}

	if result.Payloads != nil {
		resultCache.Result.Payloads = cloneResultPayloads(*result.Payloads)
	}
	if result.Title != nil || result.Payloads != nil || result.Actions != nil {
		// A partial update can change both the matched subject and the source title.
		current := resultCache.Result
		native := slices.DeleteFunc(slices.Clone(current.Actions), func(a QueryResultAction) bool { return a.IsInjectedAction })
		hadInjected := len(native) != len(current.Actions)
		current.Actions = native
		actions := m.appendInjectedActions(ctx, pluginInstance, resultCache.Query, current)
		if result.Actions != nil || hadInjected || len(actions) != len(native) {
			resultCache.Result.Actions = actions
			result.Actions = &actions
		}
	}

	// Translate subtitle if present
	if result.SubTitle != nil {
		translated := m.translatePlugin(ctx, pluginInstance, *result.SubTitle)
		result.SubTitle = &translated
		resultCache.Result.SubTitle = translated
	}

	// Translate tails if present
	if result.Tails != nil {
		tails := *result.Tails
		m.translateResultTails(ctx, pluginInstance, tails)
		convertResultTailImages(ctx, pluginInstance, tails)

		tails = m.appendPinnedResultTail(ctx, pluginInstance, resultCache.Query, resultCache.Result, tails)

		tails = m.appendDevScoreTail(ctx, tails, resultCache.Result.Score)

		result.Tails = &tails
		resultCache.Result.Tails = tails
	}

	// Translate preview properties if present
	_, scriptUpdate, _ := WebViewScriptUpdate(result.Preview)
	if result.Preview != nil && !scriptUpdate {
		preview := *result.Preview
		if previous := resultCache.previewSnapshot.Load(); previous != nil && preview.PreviewType == WoxPreviewTypeWoxView && preview.WoxViewID != "" && preview.WoxViewID == previous.WoxViewID && preview.OnWoxViewEvent == nil {
			preview.OnWoxViewEvent = previous.OnWoxViewEvent
		}
		if shouldHidePreviewForGlobalQuery(resultCache.Query, preview) {
			preview = WoxPreview{}
		} else {
			// Updated previews must use the same list normalization as initial
			// query results. Long-running actions commonly update list rows in place,
			// so icon conversion and row text translation cannot live only in the
			// first result-processing path.
			preview = m.applyDefaultSelectionPreview(ctx, resultCache.Query, preview)
			preview = m.normalizeListPreviewData(ctx, pluginInstance, preview)
			preview = m.normalizePreviewMetadata(ctx, pluginInstance, preview)
		}
		result.Preview = &preview
		resultCache.Result.Preview = preview
		resultCache.previewSnapshot.Store(&preview)
		if preview.Load != nil {
			remote := previewForUI(preview, resultCache.Query.SessionId, resultCache.Query.Id, result.Id)
			result.Preview = &remote
		}
	}

	// Update drag data in cache if present. An empty or invalid payload clears the
	// current drag surface instead of leaving stale file paths on a live result.
	if result.DragData != nil {
		dragData := normalizeQueryResultDragData(result.DragData)
		result.DragData = dragData
		resultCache.Result.DragData = dragData
	}

	m.applyResultTitleTags(ctx, pluginInstance, resultCache.Query, &resultCache.Result, resultCache.SourceResultHash)
	titleTags := append([]QueryResultTitleTag(nil), resultCache.Result.TitleTags...)
	result.TitleTags = &titleTags

	// Update icon in cache if present
	if result.Icon != nil {
		// GetUpdatableResult returns the current icon as a non-nil field, and
		// callers often pass it back after changing only tails or actions. Treat an
		// unchanged icon as a no-op so refresh updates do not repeatedly touch the
		// image conversion/cache path.
		if result.Icon.ImageType == resultCache.Result.Icon.ImageType && result.Icon.ImageData == resultCache.Result.Icon.ImageData {
			result.Icon = nil
			return result
		}

		// Updated result icons must keep the same surface-aware size as initial results;
		// otherwise a grid plugin can become blurry after sending an icon update.
		convertedIcon := m.convertResultIcon(ctx, pluginInstance, resultCache.Query, resultCache.Layout, result.Id, *result.Icon)
		result.Icon = &convertedIcon
		resultCache.Result.Icon = *result.Icon
	}

	return result
}

func (m *Manager) GetUpdatableResult(ctx context.Context, resultId string) *UpdatableResult {
	// Try to find the result in the cache
	resultCache, found := m.resultStore.findWithContext(ctx, resultId)
	if !found {
		return nil // Result not found (no longer visible)
	}

	return updatableResultFromCache(resultCache)
}

// updatableResultFromCache exposes only fields owned by the result producer.
func updatableResultFromCache(resultCache *QueryResultCache) *UpdatableResult {
	payloads := cloneResultPayloads(resultCache.Result.Payloads)
	title := resultCache.Result.Title
	subTitle := resultCache.Result.SubTitle
	icon := resultCache.Result.Icon
	preview := resultCache.Result.Preview
	var dragData *QueryResultDragData
	if resultCache.Result.DragData != nil {
		dragDataCopy := *resultCache.Result.DragData
		dragDataCopy.Files = append([]string(nil), resultCache.Result.DragData.Files...)
		dragData = &dragDataCopy
	}

	// Make a copy of tails to avoid modifying cache when developer appends to it
	// Filter out system tails (they will be added back in polish)
	tails := []QueryResultTail{}
	for _, tail := range resultCache.Result.Tails {
		if !tail.IsSystemTail {
			tails = append(tails, tail)
		}
	}

	// Make a copy of actions to avoid modifying cache when developer modifies it
	// Filter out system actions (they will be added back in polish)
	actions := []QueryResultAction{}
	for _, action := range resultCache.Result.Actions {
		if !action.IsSystemAction && !action.IsInjectedAction {
			actions = append(actions, action)
		}
	}

	titleTags := append([]QueryResultTitleTag(nil), resultCache.Result.TitleTags...)
	return &UpdatableResult{
		Id:        resultCache.Result.Id,
		Payloads:  &payloads,
		Title:     &title,
		SubTitle:  &subTitle,
		Icon:      &icon,
		Preview:   &preview,
		Tails:     &tails,
		TitleTags: &titleTags,
		Actions:   &actions,
		DragData:  dragData,
	}
}
