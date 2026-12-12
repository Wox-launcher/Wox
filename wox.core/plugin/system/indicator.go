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
	text     string
	prepared *fuzzymatch.PreparedText
}

type indicatorCommandSearchEntry struct {
	command             plugin.MetadataCommand
	preparedCommand     *fuzzymatch.PreparedText
	preparedDescription *fuzzymatch.PreparedText
}

type indicatorSearchEntry struct {
	pluginInstance         *plugin.Instance
	primaryTriggerKeyword  string
	triggerKeywords        []indicatorSearchCandidate
	pluginName             string
	preparedPluginName     *fuzzymatch.PreparedText
	preparedDescription    *fuzzymatch.PreparedText
	preparedResultSubtitle *fuzzymatch.PreparedText
	commands               []indicatorCommandSearchEntry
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
		if entry.pluginInstance.Setting.Disabled.Get() {
			continue
		}

		var matchedTriggerKeyword string
		var triggerKeywordScore int64
		for _, triggerKeyword := range entry.triggerKeywords {
			matchResult := fuzzymatch.FuzzyMatchPrepared(triggerKeyword.prepared, preparedPattern, false)
			if matchResult.IsMatch && matchResult.Score > triggerKeywordScore {
				matchedTriggerKeyword = triggerKeyword.text
				triggerKeywordScore = matchResult.Score
			}
		}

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

		found := matchedTriggerKeyword != "" || pluginTextMatch || len(matchedCommands) > 0
		if !found {
			continue
		}

		triggerKeywordToUse := matchedTriggerKeyword
		if triggerKeywordToUse == "" {
			triggerKeywordToUse = entry.primaryTriggerKeyword
		}
		if triggerKeywordToUse == "" {
			continue
		}

		resultBaseScore := max(triggerKeywordScore, pluginTextScore, matchedCommandsBestScore)
		if resultBaseScore <= 0 {
			resultBaseScore = 10
		}

		pluginInstance := entry.pluginInstance
		storePlugin, storeErr := plugin.GetStoreManager().GetStorePluginManifestById(ctx, pluginInstance.Metadata.Id)
		hasStorePlugin := storeErr == nil
		isUpgradable := hasStorePlugin && plugin.IsVersionUpgradable(pluginInstance.Metadata.Version, storePlugin.Version)
		upgradeTails := i.buildIndicatorUpgradeTails(pluginInstance.Metadata.Version, storePlugin.Version, hasStorePlugin)
		openSettingsAction := i.createOpenPluginSettingsAction(ctx, pluginInstance, entry.pluginName)
		resultIcon := pluginInstance.Metadata.GetIconOrDefault(pluginInstance.PluginDirectory, indicatorIcon)

		actions := []plugin.QueryResultAction{
			{
				Name:                   "i18n:plugin_indicator_activate",
				Icon:                   icons.Get(icons.ActionOpen),
				PreventHideAfterAction: true,
				Action: func(ctx context.Context, actionContext plugin.ActionContext) {
					i.api.ChangeQuery(ctx, common.PlainQuery{
						QueryType: plugin.QueryTypeInput,
						QueryText: fmt.Sprintf("%s ", triggerKeywordToUse),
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
			IdentityKey: pluginInstance.Metadata.Id + ":" + triggerKeywordToUse,
			Title:       triggerKeywordToUse,
			SubTitle:    fmt.Sprintf(i18n.GetI18nManager().TranslateWox(ctx, "plugin_indicator_activate_plugin"), entry.pluginName),
			Score:       resultBaseScore,
			Icon:        resultIcon,
			Tails:       upgradeTails,
			Actions:     actions,
			Restore: &plugin.QueryResultRestore{
				Data: common.ContextData{
					"triggerKeyword": triggerKeywordToUse,
					"pluginId":       pluginInstance.Metadata.Id,
				},
			},
		})

		var commandsToShow []indicatorMatchedCommand
		if len(matchedCommands) > 0 {
			commandsToShow = matchedCommands
		} else {
			commandsToShow = make([]indicatorMatchedCommand, 0, len(entry.commands))
			for _, commandEntry := range entry.commands {
				commandsToShow = append(commandsToShow, indicatorMatchedCommand{command: commandEntry.command, score: resultBaseScore - 1})
			}
		}

		for _, matchedCommandShadow := range commandsToShow {
			// action will be executed in another go routine, so we need to copy the variable
			matchedCommandCopy := matchedCommandShadow
			metadataCommand := matchedCommandCopy.command
			commandScore := matchedCommandCopy.score
			if commandScore <= 0 {
				commandScore = resultBaseScore - 1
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
							QueryText: fmt.Sprintf("%s %s ", triggerKeywordToUse, metadataCommand.Command),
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
				IdentityKey: pluginInstance.Metadata.Id + ":" + triggerKeywordToUse + ":" + metadataCommand.Command,
				Title:       fmt.Sprintf("%s %s ", triggerKeywordToUse, metadataCommand.Command),
				SubTitle:    string(metadataCommand.Description),
				Score:       commandScore,
				Icon:        resultIcon,
				Tails:       upgradeTails,
				Actions:     commandActions,
				Restore: &plugin.QueryResultRestore{
					Data: common.ContextData{
						"triggerKeyword": triggerKeywordToUse,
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
			if entry.primaryTriggerKeyword == "" {
				entry.primaryTriggerKeyword = triggerKeyword
			}
			entry.triggerKeywords = append(entry.triggerKeywords, indicatorSearchCandidate{
				text:     triggerKeyword,
				prepared: fuzzymatch.PrepareText(triggerKeyword),
			})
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

// buildIndicatorSearchIndexKey invalidates cached translations when language, plugins, keywords, or runtime commands change.
func buildIndicatorSearchIndexKey(pluginInstances []*plugin.Instance) string {
	var builder strings.Builder
	builder.WriteString(string(i18n.GetI18nManager().GetCurrentLangCode()))
	for _, pluginInstance := range pluginInstances {
		fmt.Fprintf(&builder, "|%p", pluginInstance)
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
	subtitle := fmt.Sprintf(i18n.GetI18nManager().TranslateWox(ctx, "plugin_indicator_activate_plugin"), translatedName)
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
	storePlugin, storeErr := plugin.GetStoreManager().GetStorePluginManifestById(ctx, pluginInstance.Metadata.Id)
	if storeErr == nil {
		upgradeTails = i.buildIndicatorUpgradeTails(pluginInstance.Metadata.Version, storePlugin.Version, true)
		if plugin.IsVersionUpgradable(pluginInstance.Metadata.Version, storePlugin.Version) {
			actions = append(actions, i.createIndicatorUpgradeAction(storePlugin))
		}
	}

	result := &plugin.QueryResult{
		Id:          uuid.NewString(),
		IdentityKey: identityKey,
		Title:       title,
		SubTitle:    subtitle,
		Icon:        pluginInstance.Metadata.GetIconOrDefault(pluginInstance.PluginDirectory, indicatorIcon),
		Tails:       upgradeTails,
		Actions:     actions,
		Restore:     &plugin.QueryResultRestore{Data: restoreData},
	}

	return result, nil
}
