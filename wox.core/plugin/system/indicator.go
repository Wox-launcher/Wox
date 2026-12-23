package system

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"sync"
	"unicode/utf8"

	"wox/common"
	"wox/common/icons"
	"wox/i18n"
	"wox/network"
	"wox/plugin"
	"wox/setting"
	"wox/util"
	"wox/util/fuzzymatch"

	"github.com/google/uuid"
)

var indicatorIcon = icons.Get(icons.PluginIndicator)

const (
	indicatorQueryResultLimit           = 30
	indicatorDescriptionMinScorePerRune = 16
)

func init() {
	plugin.AllSystemPlugin = append(plugin.AllSystemPlugin, &IndicatorPlugin{})
}

type IndicatorPlugin struct {
	api plugin.API
	// Search metadata changes rarely, so keep translated and normalized candidates out of the query hot path.
	searchIndexMu  sync.RWMutex
	searchIndex    []indicatorSearchEntry
	searchIndexKey string
}

type indicatorSearchCandidate struct {
	text                string
	prepared            *fuzzymatch.PreparedText
	icon                common.WoxImage
	description         string
	preparedDescription *fuzzymatch.PreparedText
	hasCustomDisplay    bool
}

type indicatorMatchedTrigger struct {
	candidate indicatorSearchCandidate
	score     int64
}

type indicatorCommandSearchEntry struct {
	command             plugin.MetadataCommand
	preparedCommand     *fuzzymatch.PreparedText
	preparedDescription *fuzzymatch.PreparedText
}

type indicatorSearchEntry struct {
	pluginInstance          *plugin.Instance
	primaryTriggerCandidate indicatorSearchCandidate
	triggerKeywords         []indicatorSearchCandidate
	pluginName              string
	preparedPluginName      *fuzzymatch.PreparedText
	preparedDescription     *fuzzymatch.PreparedText
	preparedResultSubtitle  *fuzzymatch.PreparedText
	commands                []indicatorCommandSearchEntry
}

type indicatorMatchedCommand struct {
	command plugin.MetadataCommand
	score   int64
}

func (i *IndicatorPlugin) GetMetadata() plugin.Metadata {
	return plugin.Metadata{
		Id:            common.IndicatorPluginID,
		Name:          "i18n:plugin_indicator_plugin_name",
		Author:        "Wox Launcher",
		Website:       "https://github.com/Wox-launcher/Wox",
		Version:       "1.0.0",
		MinWoxVersion: "2.0.0",
		Runtime:       "Go",
		Description:   "i18n:plugin_indicator_plugin_description",
		Icon:          indicatorIcon.String(),
		Entry:         "",
		TriggerKeywords: []string{
			"*",
		},
		SupportedOS: []string{
			"Windows",
			"Macos",
			"Linux",
		},
	}
}

func (i *IndicatorPlugin) Init(ctx context.Context, initParams plugin.InitParams) {
	i.api = initParams.API
}

func (i *IndicatorPlugin) Query(ctx context.Context, query plugin.Query) plugin.QueryResponse {
	search := strings.TrimSpace(query.Search)
	if search == "" {
		return plugin.QueryResponse{}
	}

	pluginInstances := plugin.GetPluginManager().GetPluginInstances()
	searchIndex := i.getSearchIndex(ctx, pluginInstances)
	preparedPattern := fuzzymatch.PreparePattern(search)
	usePinyin := setting.GetSettingManager().GetWoxSetting(ctx).UsePinYin.Get()

	var results []plugin.QueryResult
	for _, entry := range searchIndex {
		if entry.pluginInstance.Setting.Disabled.Get() || entry.pluginInstance.IsOfflineSuspended() {
			continue
		}

		matchedDistinctTriggers, bestPlainTrigger := matchIndicatorTriggers(entry, preparedPattern, search, usePinyin)

		pluginTextMatch, pluginTextScore := matchIndicatorPluginText(entry, preparedPattern, search, usePinyin)

		var matchedCommands []indicatorMatchedCommand
		var matchedCommandsBestScore int64
		for _, commandEntry := range entry.commands {
			commandMatch := fuzzymatch.FuzzyMatchPrepared(commandEntry.preparedCommand, preparedPattern, false)
			descriptionMatch := strongIndicatorDescriptionMatch(fuzzymatch.FuzzyMatchPrepared(commandEntry.preparedDescription, preparedPattern, usePinyin), search)
			if !commandMatch.IsMatch && !descriptionMatch.IsMatch {
				continue
			}
			commandBestScore := max(commandMatch.Score, descriptionMatch.Score)
			matchedCommands = append(matchedCommands, indicatorMatchedCommand{
				command: commandEntry.command,
				score:   commandBestScore,
			})
			if commandBestScore > matchedCommandsBestScore {
				matchedCommandsBestScore = commandBestScore
			}
		}

		found := len(matchedDistinctTriggers) > 0 || bestPlainTrigger != nil || pluginTextMatch || len(matchedCommands) > 0
		if !found {
			continue
		}

		var triggersToEmit []indicatorMatchedTrigger
		for _, distinct := range matchedDistinctTriggers {
			triggersToEmit = append(triggersToEmit, distinct)
		}
		if bestPlainTrigger != nil {
			triggersToEmit = append(triggersToEmit, indicatorMatchedTrigger{
				candidate: bestPlainTrigger.candidate,
				score:     max(bestPlainTrigger.score, pluginTextScore, matchedCommandsBestScore),
			})
		} else if len(matchedDistinctTriggers) == 0 && entry.primaryTriggerCandidate.text != "" {
			triggersToEmit = append(triggersToEmit, indicatorMatchedTrigger{
				candidate: entry.primaryTriggerCandidate,
				score:     max(pluginTextScore, matchedCommandsBestScore),
			})
		}
		if len(triggersToEmit) == 0 {
			continue
		}

		pluginInstance := entry.pluginInstance
		var storePlugin plugin.StorePluginManifest
		hasStorePlugin := false
		if !network.IsOffline() {
			if manifest, storeErr := plugin.GetStoreManager().GetStorePluginManifestById(ctx, pluginInstance.Metadata.Id); storeErr == nil {
				storePlugin = manifest
				hasStorePlugin = true
			}
		}
		isUpgradable := hasStorePlugin && plugin.IsVersionUpgradable(pluginInstance.Metadata.Version, storePlugin.Version)
		upgradeTails := i.buildIndicatorUpgradeTails(pluginInstance.Metadata.Version, storePlugin.Version, hasStorePlugin)
		openSettingsAction := i.createOpenPluginSettingsAction(ctx, pluginInstance, entry.pluginName)
		pluginDefaultIcon := pluginInstance.Metadata.GetIconOrDefault(pluginInstance.PluginDirectory, indicatorIcon)
		defaultSubtitle := fmt.Sprintf(i18n.GetI18nManager().TranslateWox(ctx, "plugin_indicator_activate_plugin"), entry.pluginName)

		for _, triggerToEmit := range triggersToEmit {
			keywordToUse := triggerToEmit.candidate.text
			rowScore := triggerToEmit.score
			if rowScore <= 0 {
				rowScore = 10
			}
			rowIcon := pluginDefaultIcon
			if !triggerToEmit.candidate.icon.IsEmpty() {
				rowIcon = triggerToEmit.candidate.icon
			}
			rowSubtitle := defaultSubtitle
			if triggerToEmit.candidate.description != "" {
				rowSubtitle = triggerToEmit.candidate.description
			}

			actions := []plugin.QueryResultAction{
				{
					Name:                   "i18n:plugin_indicator_activate",
					Icon:                   icons.Get(icons.ActionOpen),
					PreventHideAfterAction: true,
					Action: func(ctx context.Context, actionContext plugin.ActionContext) {
						i.api.ChangeQuery(ctx, common.PlainQuery{
							QueryType: plugin.QueryTypeInput,
							QueryText: fmt.Sprintf("%s ", keywordToUse),
						})
					},
				},
			}
			actions = append(actions, openSettingsAction)
			if isUpgradable {
				actions = append(actions, i.createIndicatorUpgradeAction(storePlugin))
			}

			results = append(results, plugin.QueryResult{
				Id:          uuid.NewString(),
				IdentityKey: pluginInstance.Metadata.Id + ":" + keywordToUse,
				Title:       keywordToUse,
				SubTitle:    rowSubtitle,
				Score:       rowScore,
				Icon:        rowIcon,
				Tails:       upgradeTails,
				Actions:     actions,
				Restore: &plugin.QueryResultRestore{
					Data: common.ContextData{
						"triggerKeyword": keywordToUse,
						"pluginId":       pluginInstance.Metadata.Id,
					},
				},
			})
		}

		// Attach plugin commands once using whichever matching trigger scored highest.
		commandTrigger := selectIndicatorCommandTrigger(matchedDistinctTriggers, bestPlainTrigger, entry.primaryTriggerCandidate, max(pluginTextScore, matchedCommandsBestScore))
		commandTriggerKeyword := commandTrigger.candidate.text
		commandBaseScore := commandTrigger.score
		if commandBaseScore <= 0 {
			commandBaseScore = 10
		}
		commandIcon := pluginDefaultIcon
		if !commandTrigger.candidate.icon.IsEmpty() {
			commandIcon = commandTrigger.candidate.icon
		}

		var commandsToShow []indicatorMatchedCommand
		if len(matchedCommands) > 0 {
			commandsToShow = matchedCommands
		} else {
			commandsToShow = make([]indicatorMatchedCommand, 0, len(entry.commands))
			for _, commandEntry := range entry.commands {
				commandsToShow = append(commandsToShow, indicatorMatchedCommand{command: commandEntry.command, score: commandBaseScore - 1})
			}
		}

		for _, matchedCommandShadow := range commandsToShow {
			// action will be executed in another go routine, so we need to copy the variable
			matchedCommandCopy := matchedCommandShadow
			metadataCommand := matchedCommandCopy.command
			commandScore := matchedCommandCopy.score
			if commandScore <= 0 {
				commandScore = commandBaseScore - 1
			}
			if commandScore <= 0 {
				commandScore = 9
			}
			if len(matchedCommands) > 0 {
				commandScore = commandScore + 1
			}
			commandActions := []plugin.QueryResultAction{
				{
					Name:                   "i18n:plugin_indicator_activate",
					Icon:                   icons.Get(icons.ActionOpen),
					PreventHideAfterAction: true,
					Action: func(ctx context.Context, actionContext plugin.ActionContext) {
						i.api.ChangeQuery(ctx, common.PlainQuery{
							QueryType: plugin.QueryTypeInput,
							QueryText: fmt.Sprintf("%s %s ", commandTriggerKeyword, metadataCommand.Command),
						})
					},
				},
			}
			commandActions = append(commandActions, openSettingsAction)
			if isUpgradable {
				commandActions = append(commandActions, i.createIndicatorUpgradeAction(storePlugin))
			}

			results = append(results, plugin.QueryResult{
				Id:          uuid.NewString(),
				IdentityKey: pluginInstance.Metadata.Id + ":" + commandTriggerKeyword + ":" + metadataCommand.Command,
				Title:       fmt.Sprintf("%s %s ", commandTriggerKeyword, metadataCommand.Command),
				SubTitle:    string(metadataCommand.Description),
				Score:       commandScore,
				Icon:        commandIcon,
				Tails:       upgradeTails,
				Actions:     commandActions,
				Restore: &plugin.QueryResultRestore{
					Data: common.ContextData{
						"triggerKeyword": commandTriggerKeyword,
						"pluginId":       pluginInstance.Metadata.Id,
						"command":        metadataCommand.Command,
					},
				},
			})
		}
	}
	return plugin.NewQueryResponse(limitIndicatorQueryResults(results))
}

// strongIndicatorDescriptionMatch prevents long prose from matching through widely scattered characters.
func strongIndicatorDescriptionMatch(match fuzzymatch.FuzzyMatchResult, search string) fuzzymatch.FuzzyMatchResult {
	if match.IsMatch && match.Score >= int64(utf8.RuneCountInString(search)*indicatorDescriptionMinScorePerRune) {
		return match
	}
	return fuzzymatch.FuzzyMatchResult{}
}

// matchIndicatorTriggers returns every matching distinct trigger (custom icon/description) and at most one best plain alias trigger.
func matchIndicatorTriggers(entry indicatorSearchEntry, preparedPattern *fuzzymatch.PreparedPattern, search string, usePinyin bool) ([]indicatorMatchedTrigger, *indicatorMatchedTrigger) {
	var matchedDistinctTriggers []indicatorMatchedTrigger
	var bestPlainTrigger *indicatorMatchedTrigger
	for _, triggerKeyword := range entry.triggerKeywords {
		keywordMatch := fuzzymatch.FuzzyMatchPrepared(triggerKeyword.prepared, preparedPattern, false)
		if triggerKeyword.hasCustomDisplay {
			var descriptionMatch fuzzymatch.FuzzyMatchResult
			if triggerKeyword.preparedDescription != nil {
				descriptionMatch = strongIndicatorDescriptionMatch(fuzzymatch.FuzzyMatchPrepared(triggerKeyword.preparedDescription, preparedPattern, usePinyin), search)
			}
			if keywordMatch.IsMatch || descriptionMatch.IsMatch {
				matchedDistinctTriggers = append(matchedDistinctTriggers, indicatorMatchedTrigger{
					candidate: triggerKeyword,
					score:     max(keywordMatch.Score, descriptionMatch.Score),
				})
			}
			continue
		}
		if keywordMatch.IsMatch && (bestPlainTrigger == nil || keywordMatch.Score > bestPlainTrigger.score) {
			matchCopy := indicatorMatchedTrigger{
				candidate: triggerKeyword,
				score:     keywordMatch.Score,
			}
			bestPlainTrigger = &matchCopy
		}
	}
	return matchedDistinctTriggers, bestPlainTrigger
}

// selectIndicatorCommandTrigger picks the highest-scoring matching trigger for plugin commands.
func selectIndicatorCommandTrigger(matchedDistinct []indicatorMatchedTrigger, bestPlain *indicatorMatchedTrigger, primary indicatorSearchCandidate, fallbackScore int64) indicatorMatchedTrigger {
	if len(matchedDistinct) == 0 && bestPlain == nil {
		return indicatorMatchedTrigger{candidate: primary, score: fallbackScore}
	}
	var best indicatorMatchedTrigger
	hasBest := false
	for _, candidate := range matchedDistinct {
		if !hasBest || candidate.score > best.score {
			best = candidate
			hasBest = true
		}
	}
	if bestPlain != nil && (!hasBest || bestPlain.score > best.score) {
		best = *bestPlain
	}
	return best
}

// matchIndicatorPluginText searches every string displayed by the plugin activation result.
func matchIndicatorPluginText(entry indicatorSearchEntry, pattern *fuzzymatch.PreparedPattern, search string, usePinyin bool) (bool, int64) {
	nameMatch := fuzzymatch.FuzzyMatchPrepared(entry.preparedPluginName, pattern, usePinyin)
	descriptionMatch := strongIndicatorDescriptionMatch(fuzzymatch.FuzzyMatchPrepared(entry.preparedDescription, pattern, usePinyin), search)
	subtitleMatch := strongIndicatorDescriptionMatch(fuzzymatch.FuzzyMatchPrepared(entry.preparedResultSubtitle, pattern, usePinyin), search)
	return nameMatch.IsMatch || descriptionMatch.IsMatch || subtitleMatch.IsMatch, max(nameMatch.Score, descriptionMatch.Score, subtitleMatch.Score)
}

// limitIndicatorQueryResults caps broad matches before core performs per-result polishing.
func limitIndicatorQueryResults(results []plugin.QueryResult) []plugin.QueryResult {
	if len(results) <= indicatorQueryResultLimit {
		return results
	}

	sort.SliceStable(results, func(left, right int) bool {
		return results[left].Score > results[right].Score
	})
	return results[:indicatorQueryResultLimit]
}

// ReleasePreparedSearchText drops the translated plugin search index after a long hide.
// The next query rebuilds it.
func (i *IndicatorPlugin) ReleasePreparedSearchText() {
	i.searchIndexMu.Lock()
	i.searchIndex = nil
	i.searchIndexKey = ""
	i.searchIndexMu.Unlock()
}

// getSearchIndex reuses translated and normalized plugin metadata until the plugin snapshot changes.
func (i *IndicatorPlugin) getSearchIndex(ctx context.Context, pluginInstances []*plugin.Instance) []indicatorSearchEntry {
	indexKey := buildIndicatorSearchIndexKey(pluginInstances)
	i.searchIndexMu.RLock()
	if i.searchIndexKey == indexKey {
		index := i.searchIndex
		i.searchIndexMu.RUnlock()
		return index
	}
	i.searchIndexMu.RUnlock()

	index := make([]indicatorSearchEntry, 0, len(pluginInstances))
	for _, pluginInstance := range pluginInstances {
		triggerKeywords := pluginInstance.GetTriggerKeywords()
		entry := indicatorSearchEntry{
			pluginInstance:      pluginInstance,
			pluginName:          pluginInstance.GetName(ctx),
			preparedDescription: fuzzymatch.PrepareText(pluginInstance.GetDescription(ctx)),
		}
		entry.preparedPluginName = fuzzymatch.PrepareText(entry.pluginName)
		entry.preparedResultSubtitle = fuzzymatch.PrepareText(fmt.Sprintf(i18n.GetI18nManager().TranslateWox(ctx, "plugin_indicator_activate_plugin"), entry.pluginName))
		for _, triggerKeyword := range triggerKeywords {
			if triggerKeyword == "*" {
				continue
			}
			display := pluginInstance.GetTriggerKeywordDisplay(ctx, triggerKeyword)
			var preparedDescription *fuzzymatch.PreparedText
			if display.Description != "" {
				preparedDescription = fuzzymatch.PrepareText(display.Description)
			}
			candidate := indicatorSearchCandidate{
				text:                triggerKeyword,
				prepared:            fuzzymatch.PrepareText(triggerKeyword),
				icon:                display.Icon,
				description:         display.Description,
				preparedDescription: preparedDescription,
				hasCustomDisplay:    !display.Icon.IsEmpty() || display.Description != "",
			}
			if entry.primaryTriggerCandidate.text == "" {
				entry.primaryTriggerCandidate = candidate
			}
			entry.triggerKeywords = append(entry.triggerKeywords, candidate)
		}

		commands := pluginInstance.GetQueryCommands()
		entry.commands = make([]indicatorCommandSearchEntry, 0, len(commands))
		for _, command := range commands {
			entry.commands = append(entry.commands, indicatorCommandSearchEntry{
				command:             command,
				preparedCommand:     fuzzymatch.PrepareText(command.Command),
				preparedDescription: fuzzymatch.PrepareText(string(command.Description)),
			})
		}
		index = append(index, entry)
	}

	i.searchIndexMu.Lock()
	if i.searchIndexKey != indexKey {
		i.searchIndex = index
		i.searchIndexKey = indexKey
	} else {
		index = i.searchIndex
	}
	i.searchIndexMu.Unlock()
	return index
}

// buildIndicatorSearchIndexKey invalidates cached translations when language, plugins, keywords, trigger metadata revision, or runtime commands change.
func buildIndicatorSearchIndexKey(pluginInstances []*plugin.Instance) string {
	var builder strings.Builder
	langCode, langRev := i18n.GetI18nManager().ActiveLanguage()
	fmt.Fprintf(&builder, "%s:%d", langCode, langRev)
	for _, pluginInstance := range pluginInstances {
		fmt.Fprintf(&builder, "|%p|r%d", pluginInstance, pluginInstance.TriggerMetadataRevision())
		for _, triggerKeyword := range pluginInstance.GetTriggerKeywords() {
			fmt.Fprintf(&builder, "|k%d:%s", len(triggerKeyword), triggerKeyword)
		}
		for _, command := range pluginInstance.RuntimeQueryCommands {
			description := string(command.Description)
			fmt.Fprintf(&builder, "|c%d:%s%d:%s", len(command.Command), command.Command, len(description), description)
		}
	}
	return builder.String()
}

func (i *IndicatorPlugin) buildIndicatorUpgradeTails(installedVersion string, storeVersion string, hasStoreVersion bool) []plugin.QueryResultTail {
	if !hasStoreVersion || !plugin.IsVersionUpgradable(installedVersion, storeVersion) {
		return nil
	}

	return []plugin.QueryResultTail{
		{
			Type:  plugin.QueryResultTailTypeImage,
			Image: icons.Get(icons.ActionUpgrade),
		},
		{
			Type: plugin.QueryResultTailTypeText,
			Text: fmt.Sprintf("v%s -> v%s", installedVersion, storeVersion),
		},
	}
}

func (i *IndicatorPlugin) createIndicatorUpgradeAction(storePlugin plugin.StorePluginManifest) plugin.QueryResultAction {
	return plugin.QueryResultAction{
		Name:                   "i18n:plugin_wpm_upgrade",
		Icon:                   icons.Get(icons.ActionUpdate),
		PreventHideAfterAction: true,
		Action: func(ctx context.Context, actionContext plugin.ActionContext) {
			pluginName := storePlugin.GetName(ctx)
			ShowPluginInstallStatus(ctx, i.api, fmt.Sprintf(
				i.api.GetTranslation(ctx, "i18n:plugin_installer_action_start"),
				i.api.GetTranslation(ctx, "i18n:plugin_installer_upgrade"),
				pluginName,
			), true)

			util.Go(ctx, "upgrade plugin from indicator", func() {
				pluginName := storePlugin.GetName(ctx)
				installErr := plugin.GetStoreManager().InstallWithProgress(ctx, storePlugin, func(message string) {
					ShowPluginInstallStatus(ctx, i.api, fmt.Sprintf("%s: %s", pluginName, message), true)
				})

				if installErr != nil {
					ShowPluginInstallStatus(ctx, i.api, fmt.Sprintf(
						i.api.GetTranslation(ctx, "i18n:plugin_installer_action_failed"),
						i.api.GetTranslation(ctx, "i18n:plugin_installer_upgrade"),
						FormatStorePluginInstallError(ctx, i.api, storePlugin, installErr),
					), false)
					return
				}

				ShowPluginInstallStatus(ctx, i.api, fmt.Sprintf(
					i.api.GetTranslation(ctx, "i18n:plugin_installer_action_success"),
					pluginName,
					i.api.GetTranslation(ctx, "i18n:plugin_installer_verb_upgrade_past"),
				), false)
				// Keep the selected result and its status visible while removing the completed upgrade action.
				if result := i.api.GetUpdatableResult(ctx, actionContext.ResultId); result != nil {
					if result.Actions != nil {
						actions := make([]plugin.QueryResultAction, 0, len(*result.Actions))
						for _, action := range *result.Actions {
							if action.Id != actionContext.ResultActionId {
								actions = append(actions, action)
							}
						}
						result.Actions = &actions
					}
					tails := []plugin.QueryResultTail{}
					result.Tails = &tails
					i.api.UpdateResult(ctx, *result)
				}
			})
		},
	}
}

func (i *IndicatorPlugin) createOpenPluginSettingsAction(ctx context.Context, pluginInstance *plugin.Instance, pluginName string) plugin.QueryResultAction {
	return plugin.QueryResultAction{
		Name:                   fmt.Sprintf(i18n.GetI18nManager().TranslateWox(ctx, "plugin_indicator_open_plugin_settings"), pluginName),
		SearchAliases:          []string{fmt.Sprintf(i18n.GetI18nManager().TranslateWoxEnUs(ctx, "plugin_indicator_open_plugin_settings"), pluginInstance.Metadata.GetNameEn(ctx))},
		Icon:                   icons.Get(icons.ActionSettings),
		TailIcon:               pluginInstance.Metadata.GetIconOrDefault(pluginInstance.PluginDirectory, common.WoxImage{}),
		PreventHideAfterAction: true,
		Action: func(ctx context.Context, actionContext plugin.ActionContext) {
			plugin.GetPluginManager().GetUI().OpenSettingWindow(ctx, common.SettingWindowContext{
				Path:  "/plugin/setting",
				Param: pluginInstance.Metadata.Id,
			})
		},
	}
}

// RestoreQueryResult rebuilds a plugin trigger or command indicator row when the plugin and keyword still exist.
func (i *IndicatorPlugin) RestoreQueryResult(ctx context.Context, request plugin.RestoreQueryResultRequest) (*plugin.QueryResult, error) {
	triggerKeyword := request.Data["triggerKeyword"]
	pluginId := request.Data["pluginId"]
	commandName := strings.TrimSpace(request.Data["command"])

	// Find the plugin instance by ID
	var pluginInstance *plugin.Instance
	for _, instance := range plugin.GetPluginManager().GetPluginInstances() {
		if instance.Metadata.Id == pluginId {
			pluginInstance = instance
			break
		}
	}

	if pluginInstance == nil {
		return nil, fmt.Errorf("plugin no longer exists: %s", pluginId)
	}
	if pluginInstance.Setting.Disabled.Get() {
		return nil, fmt.Errorf("plugin is disabled: %s", pluginId)
	}
	if pluginInstance.IsOfflineSuspended() {
		return nil, fmt.Errorf("plugin is paused in offline mode: %s", pluginId)
	}

	// Check if trigger keyword still exists
	triggerKeywords := pluginInstance.GetTriggerKeywords()
	found := false
	for _, keyword := range triggerKeywords {
		if keyword == triggerKeyword {
			found = true
			break
		}
	}

	if !found {
		return nil, fmt.Errorf("trigger keyword no longer exists: %s", triggerKeyword)
	}

	title := triggerKeyword
	translatedName := pluginInstance.GetName(ctx)
	display := pluginInstance.GetTriggerKeywordDisplay(ctx, triggerKeyword)
	resultIcon := pluginInstance.Metadata.GetIconOrDefault(pluginInstance.PluginDirectory, indicatorIcon)
	if !display.Icon.IsEmpty() {
		resultIcon = display.Icon
	}
	subtitle := fmt.Sprintf(i18n.GetI18nManager().TranslateWox(ctx, "plugin_indicator_activate_plugin"), translatedName)
	if commandName == "" && display.Description != "" {
		subtitle = display.Description
	}
	queryText := fmt.Sprintf("%s ", triggerKeyword)
	identityKey := pluginInstance.Metadata.Id + ":" + triggerKeyword
	restoreData := common.ContextData{
		"triggerKeyword": triggerKeyword,
		"pluginId":       pluginInstance.Metadata.Id,
	}
	if commandName != "" {
		var matchedCommand *plugin.MetadataCommand
		for _, cmd := range pluginInstance.GetQueryCommands() {
			if cmd.Command == commandName {
				cmdCopy := cmd
				matchedCommand = &cmdCopy
				break
			}
		}
		if matchedCommand == nil {
			return nil, fmt.Errorf("plugin command no longer exists: %s", commandName)
		}
		title = fmt.Sprintf("%s %s ", triggerKeyword, matchedCommand.Command)
		subtitle = string(matchedCommand.Description)
		queryText = title
		identityKey += ":" + matchedCommand.Command
		restoreData["command"] = matchedCommand.Command
	}

	upgradeTails := []plugin.QueryResultTail(nil)
	actions := []plugin.QueryResultAction{
		{
			Name:                   "i18n:plugin_indicator_activate",
			Icon:                   icons.Get(icons.ActionOpen),
			PreventHideAfterAction: true,
			Action: func(ctx context.Context, actionContext plugin.ActionContext) {
				i.api.ChangeQuery(ctx, common.PlainQuery{
					QueryType: plugin.QueryTypeInput,
					QueryText: queryText,
				})
			},
		},
	}
	actions = append(actions, i.createOpenPluginSettingsAction(ctx, pluginInstance, translatedName))
	if !network.IsOffline() {
		storePlugin, storeErr := plugin.GetStoreManager().GetStorePluginManifestById(ctx, pluginInstance.Metadata.Id)
		if storeErr == nil {
			upgradeTails = i.buildIndicatorUpgradeTails(pluginInstance.Metadata.Version, storePlugin.Version, true)
			if plugin.IsVersionUpgradable(pluginInstance.Metadata.Version, storePlugin.Version) {
				actions = append(actions, i.createIndicatorUpgradeAction(storePlugin))
			}
		}
	}

	result := &plugin.QueryResult{
		Id:          uuid.NewString(),
		IdentityKey: identityKey,
		Title:       title,
		SubTitle:    subtitle,
		Icon:        resultIcon,
		Tails:       upgradeTails,
		Actions:     actions,
		Restore:     &plugin.QueryResultRestore{Data: restoreData},
	}

	return result, nil
}
