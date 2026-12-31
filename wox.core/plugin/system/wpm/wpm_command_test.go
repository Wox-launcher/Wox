package wpm

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"wox/common"
	"wox/common/icons"
	"wox/i18n"
	"wox/network"
	"wox/plugin"
	"wox/util"

	"github.com/stretchr/testify/require"
)

type wpmCommandTestAPI struct {
	plugin.API
	query common.PlainQuery
}

// TestWPMCreateAIPrompt checks that every locale keeps the portable agent instructions intact.
func TestWPMCreateAIPrompt(t *testing.T) {
	for _, language := range i18n.GetSupportedLanguages() {
		locale := string(language.Code)
		t.Run(locale, func(t *testing.T) {
			data, err := os.ReadFile(wpmLocalePath(locale))
			require.NoError(t, err)
			var translations map[string]string
			require.NoError(t, json.Unmarshal(data, &translations))
			for _, key := range []string{"create_with_ai_description", "copy_ai_prompt", "ai_prompt_copied", "copy_ai_prompt_failed"} {
				require.NotEmpty(t, translations["plugin_wpm_"+key])
			}
			prompt := translations["plugin_wpm_creation_prompt"]
			require.NotContains(t, prompt, "%s")
			for _, text := range []string{"wox-plugin-creator", "wox-plugin-submit2store", "SKILL.md", "https://github.com/Wox-launcher/Wox/tree/master/.agents/skills/wox-plugin-creator", "https://github.com/Wox-launcher/Wox/tree/master/.agents/skills/wox-plugin-submit2store"} {
				require.Contains(t, prompt, text)
			}
			require.NotContains(t, prompt, "%!")

			envHeader := translations["plugin_wpm_creation_prompt_env"]
			require.NotEmpty(t, envHeader)
			require.NotContains(t, envHeader, "%s")
			require.NotContains(t, envHeader, "%!")

			ideaTemplate := translations["plugin_wpm_creation_prompt_idea"]
			require.Contains(t, ideaTemplate, "%s")
		})
	}
}

func TestWPMFormatPluginCreationPrompt(t *testing.T) {
	base := "Help me create a Wox plugin."
	ideaTpl := "Plugin idea: %s"
	envHeader := "Local Wox environment:"

	t.Run("without idea includes environment and omits idea line", func(t *testing.T) {
		got := formatPluginCreationPrompt(base, ideaTpl, envHeader, "   ", "2.5.3", "darwin", "arm64", "/Users/test/.wox", "/Users/test/.wox/ai/skills/wox-plugin-creator")
		require.NotContains(t, got, "Plugin idea:")
		require.Contains(t, got, "- Wox version: 2.5.3")
		require.Contains(t, got, "- OS: macOS (arm64)")
		require.Contains(t, got, "- Wox data directory: /Users/test/.wox")
		require.Contains(t, got, "- Bundled skill fallback: /Users/test/.wox/ai/skills/wox-plugin-creator")
	})

	t.Run("with idea appends idea block and formats windows/linux OS", func(t *testing.T) {
		gotWin := formatPluginCreationPrompt(base, ideaTpl, envHeader, "currency converter", "2.5.3", "windows", "amd64", "", "")
		require.Contains(t, gotWin, "Plugin idea: currency converter")
		require.Contains(t, gotWin, "- OS: Windows (amd64)")
		require.NotContains(t, gotWin, "Wox data directory:")
		require.NotContains(t, gotWin, "Bundled skill fallback:")

		gotLinux := formatPluginCreationPrompt(base, ideaTpl, envHeader, "currency converter", "2.5.3", "linux", "", "", "")
		require.True(t, strings.HasSuffix(gotLinux, "- OS: Linux"))
		require.NotContains(t, gotLinux, "Linux (")
	})
}

func (a *wpmCommandTestAPI) ChangeQuery(ctx context.Context, query common.PlainQuery) {
	a.query = query
}

// TestWPMCommandDiscovery covers filtering and entering commands through each alias.
func TestWPMCommandDiscovery(t *testing.T) {
	ctx := context.Background()
	api := &wpmCommandTestAPI{}
	w := &WPMPlugin{api: api}
	for _, keyword := range []string{"store", "wpm", "pm"} {
		hint, _ := plugin.MatchQueryHint(keyword+" ", []*plugin.Instance{{Metadata: w.GetMetadata()}})
		require.NotNil(t, hint)
		require.Equal(t, []string{"create", "install", "uninstall", "update"}, hint.Elements[1].Suggestions)
		require.True(t, hint.CommandSuggestions, "command completion must retain its trailing space")
		for _, tc := range []struct {
			search string
			count  int
		}{
			{"", 4},
			{"inst", 2},
			{" INST ", 2},
			{" DEV. ", 0},
			{"dev.add", 0},
			{"create", 1},
			{"update", 1},
			{"missing-command", 0},
		} {
			t.Run(keyword+"/"+tc.search, func(t *testing.T) {
				response := w.Query(ctx, plugin.Query{Type: plugin.QueryTypeInput, TriggerKeyword: keyword, Search: tc.search})
				require.Len(t, response.Results, tc.count)
				for _, result := range response.Results {
					require.NotEmpty(t, result.SubTitle)
					require.Len(t, result.Actions, 1)
					require.True(t, result.Actions[0].PreventHideAfterAction)
					result.Actions[0].Action(ctx, plugin.ActionContext{})
					require.Equal(t, common.PlainQuery{QueryType: plugin.QueryTypeInput, QueryText: keyword + " " + result.Title + " "}, api.query)
				}
			})
		}
	}
	response := w.Query(ctx, plugin.Query{Type: plugin.QueryTypeInput, TriggerKeyword: "wpm", Command: "create"})
	require.Len(t, response.Results, 1)
	result := response.Results[0]
	require.Equal(t, "i18n:plugin_wpm_copy_ai_prompt", result.Title)
	require.Empty(t, result.Tails)
	require.Len(t, result.Actions, 1)
	require.Equal(t, result.Title, result.Actions[0].Name)
	require.True(t, result.Actions[0].IsDefault)

	ideaResponse := w.Query(ctx, plugin.Query{Type: plugin.QueryTypeInput, TriggerKeyword: "wpm", Command: "create", Search: "currency converter"})
	require.Len(t, ideaResponse.Results, 1)
	require.Equal(t, "i18n:plugin_wpm_copy_ai_prompt", ideaResponse.Results[0].Title)
}

// TestWPMStoreSorting checks that each refinement controls the order and launcher scores.
func TestWPMStoreSorting(t *testing.T) {
	ctx := context.Background()
	w := &WPMPlugin{}
	response := w.Query(ctx, plugin.Query{Type: plugin.QueryTypeInput, TriggerKeyword: "wpm", Command: "install"})
	require.Len(t, response.Refinements, 4)
	require.Equal(t, wpmInstallStatusRefinementKey, response.Refinements[0].Id)
	refinement := response.Refinements[1]
	require.Equal(t, wpmStoreSortRefinementKey, refinement.Id)
	require.Equal(t, wpmStoreRuntimeRefinementKey, response.Refinements[2].Id)
	require.Equal(t, wpmStoreWidgetsRefinementKey, response.Refinements[3].Id)
	require.Equal(t, plugin.QueryRefinementTypeSingleSelect, refinement.Type)
	require.Equal(t, []string{string(plugin.StorePluginSortDownloads)}, refinement.DefaultValue)
	require.Equal(t, util.PrimaryHotkey("shift+s"), refinement.Hotkey)
	hotkeys := map[string]struct{}{}
	for _, r := range response.Refinements {
		require.NotEmpty(t, r.Hotkey)
		hotkeys[r.Hotkey] = struct{}{}
	}
	require.Len(t, hotkeys, 4)
	require.Equal(t, util.PrimaryHotkey("s"), response.Refinements[0].Hotkey)
	require.Equal(t, util.PrimaryHotkey("r"), response.Refinements[2].Hotkey)
	require.Equal(t, util.PrimaryHotkey("shift+w"), response.Refinements[3].Hotkey)
	var options []string
	for _, option := range refinement.Options {
		options = append(options, option.Value)
	}
	require.Equal(t, []string{"downloads", "name", "stars", "updated"}, options)

	zero, few, many := 0, 10, 100
	manifests := []plugin.StorePluginManifest{
		{Id: "alpha", Name: "Alpha", DateUpdated: "2025-01-01 12:00:00"},
		{Id: "beta", Name: "beta", DownloadCount: &zero, StarCount: &many, DateUpdated: "invalid"},
		{Id: "zulu", Name: "Zulu", DownloadCount: &many, StarCount: &few, DateUpdated: "2026-01-01 12:00:00"},
	}
	for _, tc := range []struct {
		order plugin.StorePluginSort
		want  []string
		tail  string
	}{
		{plugin.StorePluginSortDefault, []string{"zulu", "beta", "alpha"}, "↓ 100"},
		{plugin.StorePluginSortDownloads, []string{"zulu", "beta", "alpha"}, "↓ 100"},
		{plugin.StorePluginSortName, []string{"alpha", "beta", "zulu"}, ""},
		{plugin.StorePluginSortStars, []string{"beta", "zulu", "alpha"}, "★ 100"},
		{plugin.StorePluginSortUpdated, []string{"zulu", "alpha", "beta"}, "2026-01-01"},
	} {
		t.Run(string(tc.order), func(t *testing.T) {
			query := plugin.Query{Command: "install"}
			if tc.order != plugin.StorePluginSortDefault {
				query.Refinements = map[string]string{wpmStoreSortRefinementKey: string(tc.order)}
			}
			results := w.buildStorePluginResults(ctx, query, slices.Clone(manifests), nil, wpmInstallStatusRefinementAll)
			require.Len(t, results, len(tc.want))
			for i, id := range tc.want {
				require.Equal(t, id, results[i].IdentityKey)
				if i > 0 {
					require.Greater(t, results[i-1].Score, results[i].Score)
				}
			}
			if tc.tail == "" {
				require.Empty(t, results[0].Tails)
			} else {
				require.Equal(t, []plugin.QueryResultTail{plugin.NewQueryResultTailText(tc.tail)}, results[0].Tails)
			}
		})
	}
}

// TestWPMStoreGroups separates status from rank and shows statistics only on uninstalled rows.
func TestWPMStoreGroups(t *testing.T) {
	w := &WPMPlugin{}
	zero, many := 0, 100
	manifests := []plugin.StorePluginManifest{
		{Id: "installed", Name: "Installed", Version: "1.0.0", DownloadCount: &many},
		{Id: "new", Name: "New", DownloadCount: &zero},
		{Id: "unknown", Name: "Unknown"},
	}
	query := plugin.Query{Command: "install"}
	installed := map[string]*plugin.Instance{"installed": {Metadata: plugin.Metadata{Version: "1.0.0", TriggerKeywords: []string{"example"}}}}
	results := w.buildStorePluginResults(context.Background(), query, manifests, installed, wpmInstallStatusRefinementAll)
	require.Len(t, results, 3)
	require.Equal(t, "i18n:plugin_wpm_refinement_status_installed", results[0].Group)
	require.Equal(t, []plugin.QueryResultTail{{Type: plugin.QueryResultTailTypeImage, Image: icons.Get(icons.StatusInstalled)}}, results[0].Tails)
	require.Equal(t, "i18n:plugin_wpm_refinement_status_not_installed", results[1].Group)
	require.Greater(t, results[1].GroupScore, results[0].GroupScore)
	require.Equal(t, []plugin.QueryResultTail{plugin.NewQueryResultTailText("↓ 0")}, results[1].Tails)
	require.Equal(t, results[1].Group, results[2].Group)
	require.Empty(t, results[2].Tails)
	require.Len(t, results[0].Actions, 1)

	query.ContextData = common.ContextData{wpmRecentlyInstalledContextKey: "installed"}
	afterInstall := w.buildStorePluginResults(context.Background(), query, manifests, installed, wpmInstallStatusRefinementAll)
	require.Equal(t, results[0].Id, afterInstall[0].Id)
	require.Len(t, afterInstall[0].Actions, 2)
	require.Equal(t, "i18n:plugin_wpm_start_using", afterInstall[0].Actions[1].Name)
	require.True(t, afterInstall[0].Actions[1].IsDefault)

	query.ContextData = nil
	afterUninstall := w.buildStorePluginResults(context.Background(), query, manifests, nil, wpmInstallStatusRefinementNotInstalled)
	require.Equal(t, results[0].Id, afterUninstall[0].Id)
	require.Equal(t, results[1].Group, afterUninstall[0].Group)
	require.Equal(t, []plugin.QueryResultTail{plugin.NewQueryResultTailText("↓ 100")}, afterUninstall[0].Tails)
}

// TestWPMUpgradeablePlugins excludes missing, current, and newer installed plugins.
func TestWPMUpgradeablePlugins(t *testing.T) {
	manifests := []plugin.StorePluginManifest{
		{Id: "old", Version: "2.0.0"},
		{Id: "current", Version: "1.0.0"},
		{Id: "newer", Version: "1.0.0"},
		{Id: "missing", Version: "2.0.0"},
	}
	installed := map[string]*plugin.Instance{
		"old":     {Metadata: plugin.Metadata{Version: "1.0.0"}},
		"current": {Metadata: plugin.Metadata{Version: "1.0.0"}},
		"newer":   {Metadata: plugin.Metadata{Version: "2.0.0"}},
	}
	require.Equal(t, manifests[:1], wpmUpgradeablePlugins(manifests, installed))
	require.Empty(t, wpmUpgradeablePlugins(manifests, nil))
}

// TestWPMUpdateEmpty reports when no store plugins need an upgrade.
func TestWPMUpdateEmpty(t *testing.T) {
	w := &WPMPlugin{}
	response := w.Query(context.Background(), plugin.Query{Type: plugin.QueryTypeInput, TriggerKeyword: "wpm", Command: "update"})
	require.Empty(t, response.Results)
	require.Equal(t, &plugin.QueryEmptyState{Title: "i18n:plugin_wpm_all_up_to_date"}, response.EmptyState)
	require.Len(t, response.Refinements, 1)
	uninstall := w.Query(t.Context(), plugin.Query{Type: plugin.QueryTypeInput, TriggerKeyword: "wpm", Command: "uninstall"})
	require.Empty(t, uninstall.Results)
	require.Equal(t, &plugin.QueryEmptyState{Title: "i18n:plugin_wpm_no_uninstallable_plugins"}, uninstall.EmptyState)
	for _, command := range []string{"update", "uninstall"} {
		miss := w.Query(t.Context(), plugin.Query{Type: plugin.QueryTypeInput, TriggerKeyword: "wpm", Command: command, Search: "missing"})
		require.Empty(t, miss.Results)
		require.Nil(t, miss.EmptyState)
	}
	for _, language := range i18n.GetSupportedLanguages() {
		locale := string(language.Code)
		data, err := os.ReadFile(wpmLocalePath(locale))
		require.NoError(t, err)
		var translations map[string]string
		require.NoError(t, json.Unmarshal(data, &translations))
		require.NotEmpty(t, translations["plugin_wpm_all_up_to_date"], locale)
	}
}

func wpmLocalePath(locale string) string {
	if i18n.IsBundled(i18n.LangCode(locale)) {
		return filepath.Join("../../../resource/lang", locale+".json")
	}
	return filepath.Join("../../../../lang", locale+".json")
}

type wpmUpgradeTestAPI struct {
	plugin.API
	rows        map[string]*plugin.QueryResult
	updateCalls []string
	toolbarMsgs []plugin.ToolbarMsg
}

func newWPMUpgradeTestAPI(results ...plugin.QueryResult) *wpmUpgradeTestAPI {
	rows := make(map[string]*plugin.QueryResult, len(results))
	for i := range results {
		row := results[i]
		rows[row.Id] = &row
	}
	return &wpmUpgradeTestAPI{rows: rows}
}

func (a *wpmUpgradeTestAPI) GetUpdatableResult(_ context.Context, resultID string) *plugin.UpdatableResult {
	row, ok := a.rows[resultID]
	if !ok {
		return nil
	}
	title := row.Title
	subTitle := row.SubTitle
	icon := row.Icon
	preview := row.Preview
	tails := slices.Clone(row.Tails)
	actions := slices.Clone(row.Actions)
	return &plugin.UpdatableResult{
		Id:       row.Id,
		Title:    &title,
		SubTitle: &subTitle,
		Icon:     &icon,
		Preview:  &preview,
		Tails:    &tails,
		Actions:  &actions,
	}
}

func (a *wpmUpgradeTestAPI) UpdateResult(_ context.Context, result plugin.UpdatableResult) bool {
	row, ok := a.rows[result.Id]
	if !ok {
		return false
	}
	if result.Title != nil {
		row.Title = *result.Title
	}
	if result.SubTitle != nil {
		row.SubTitle = *result.SubTitle
	}
	if result.Icon != nil {
		row.Icon = *result.Icon
	}
	if result.Preview != nil {
		row.Preview = *result.Preview
	}
	if result.Tails != nil {
		row.Tails = slices.Clone(*result.Tails)
	}
	if result.Actions != nil {
		row.Actions = slices.Clone(*result.Actions)
	}
	a.updateCalls = append(a.updateCalls, result.Id)
	return true
}

func (a *wpmUpgradeTestAPI) GetTranslation(_ context.Context, key string) string {
	return key
}

func (a *wpmUpgradeTestAPI) ShowToolbarMsg(_ context.Context, msg plugin.ToolbarMsg) {
	a.toolbarMsgs = append(a.toolbarMsgs, msg)
}

func TestWPMUpgradeAllMarksEachResultCompletedInOrder(t *testing.T) {
	ctx := context.Background()
	alphaManifest := plugin.StorePluginManifest{Id: "alpha", Name: "Alpha", Version: "1.1.0"}
	betaManifest := plugin.StorePluginManifest{Id: "beta", Name: "Beta", Version: "2.1.0"}
	installed := map[string]*plugin.Instance{
		"alpha": {Metadata: plugin.Metadata{Id: "alpha", Version: "1.0.0"}},
		"beta":  {Metadata: plugin.Metadata{Id: "beta", Version: "2.0.0"}},
	}

	api := newWPMUpgradeTestAPI(
		plugin.QueryResult{
			Id:      "wpm:update:all",
			Title:   "i18n:plugin_wpm_upgrade_all",
			Actions: []plugin.QueryResultAction{{Name: "i18n:plugin_wpm_upgrade_all"}},
		},
		plugin.QueryResult{
			Id:      "wpm:update:alpha",
			Title:   "Alpha",
			Tails:   []plugin.QueryResultTail{plugin.NewQueryResultTailText("1.0.0 → 1.1.0")},
			Actions: []plugin.QueryResultAction{{Name: "i18n:plugin_wpm_upgrade"}},
		},
		plugin.QueryResult{
			Id:      "wpm:update:beta",
			Title:   "Beta",
			Tails:   []plugin.QueryResultTail{plugin.NewQueryResultTailText("2.0.0 → 2.1.0")},
			Actions: []plugin.QueryResultAction{{Name: "i18n:plugin_wpm_upgrade"}},
		},
	)
	w := &WPMPlugin{api: api}
	retryActions := w.lockResultActions(ctx, "wpm:update:all")

	var installOrder []string
	w.runUpgradeAll(
		ctx,
		"wpm:update:all",
		retryActions,
		[]plugin.StorePluginManifest{alphaManifest, betaManifest},
		map[string]string{
			"alpha": "wpm:update:alpha",
			"beta":  "wpm:update:beta",
		},
		func(_ context.Context, manifest plugin.StorePluginManifest, _ plugin.InstallProgressCallback) error {
			installOrder = append(installOrder, manifest.Id)
			if manifest.Id == "beta" {
				// Alpha must already show the completed icon before Beta starts/finishes.
				alphaRow := api.rows["wpm:update:alpha"]
				require.Len(t, alphaRow.Tails, 2)
				require.Equal(t, "1.0.0 → 1.1.0", alphaRow.Tails[0].Text)
				require.Equal(t, wpmUpdateCompletedTailID, alphaRow.Tails[1].Id)
				require.Equal(t, icons.Get(icons.StatusInstalled), alphaRow.Tails[1].Image)
				require.Empty(t, alphaRow.Actions)

				betaRow := api.rows["wpm:update:beta"]
				require.Len(t, betaRow.Tails, 1)
				require.Equal(t, "2.0.0 → 2.1.0", betaRow.Tails[0].Text)
			}
			installed[manifest.Id] = &plugin.Instance{Metadata: plugin.Metadata{Id: manifest.Id, Version: manifest.Version}}
			return nil
		},
		func() map[string]*plugin.Instance { return installed },
	)

	require.Equal(t, []string{"alpha", "beta"}, installOrder)
	for _, tc := range []struct {
		resultID string
		version  string
	}{
		{"wpm:update:alpha", "1.0.0 → 1.1.0"},
		{"wpm:update:beta", "2.0.0 → 2.1.0"},
	} {
		row := api.rows[tc.resultID]
		require.Len(t, row.Tails, 2)
		require.Equal(t, tc.version, row.Tails[0].Text)
		require.Equal(t, wpmUpdateCompletedTailID, row.Tails[1].Id)
		require.Equal(t, icons.Get(icons.StatusInstalled), row.Tails[1].Image)
		require.Empty(t, row.Actions)
	}

	allRow := api.rows["wpm:update:all"]
	require.Len(t, allRow.Tails, 1)
	require.Equal(t, wpmUpdateCompletedTailID, allRow.Tails[0].Id)
	require.Equal(t, icons.Get(icons.StatusInstalled), allRow.Tails[0].Image)
	require.Empty(t, allRow.Actions)
}

func TestWPMUpgradeAllPartialFailureRestoresOnlyFailedAndAllActions(t *testing.T) {
	ctx := context.Background()
	alphaManifest := plugin.StorePluginManifest{Id: "alpha", Name: "Alpha", Version: "1.1.0"}
	betaManifest := plugin.StorePluginManifest{Id: "beta", Name: "Beta", Version: "2.1.0"}
	installed := map[string]*plugin.Instance{
		"alpha": {Metadata: plugin.Metadata{Id: "alpha", Version: "1.0.0"}},
		"beta":  {Metadata: plugin.Metadata{Id: "beta", Version: "2.0.0"}},
	}

	api := newWPMUpgradeTestAPI(
		plugin.QueryResult{
			Id:      "wpm:update:all",
			Title:   "i18n:plugin_wpm_upgrade_all",
			Actions: []plugin.QueryResultAction{{Name: "i18n:plugin_wpm_upgrade_all"}},
		},
		plugin.QueryResult{
			Id:      "wpm:update:alpha",
			Title:   "Alpha",
			Tails:   []plugin.QueryResultTail{plugin.NewQueryResultTailText("1.0.0 → 1.1.0")},
			Actions: []plugin.QueryResultAction{{Name: "i18n:plugin_wpm_upgrade"}},
		},
		plugin.QueryResult{
			Id:      "wpm:update:beta",
			Title:   "Beta",
			Tails:   []plugin.QueryResultTail{plugin.NewQueryResultTailText("2.0.0 → 2.1.0")},
			Actions: []plugin.QueryResultAction{{Name: "i18n:plugin_wpm_upgrade"}},
		},
	)
	w := &WPMPlugin{api: api}
	resultIDs := map[string]string{
		"alpha": "wpm:update:alpha",
		"beta":  "wpm:update:beta",
	}
	manifests := []plugin.StorePluginManifest{alphaManifest, betaManifest}

	retryActions := w.lockResultActions(ctx, "wpm:update:all")
	w.runUpgradeAll(
		ctx,
		"wpm:update:all",
		retryActions,
		manifests,
		resultIDs,
		func(_ context.Context, manifest plugin.StorePluginManifest, _ plugin.InstallProgressCallback) error {
			if manifest.Id == "beta" {
				return errors.New("network timeout")
			}
			installed[manifest.Id] = &plugin.Instance{Metadata: plugin.Metadata{Id: manifest.Id, Version: manifest.Version}}
			return nil
		},
		func() map[string]*plugin.Instance { return installed },
	)

	alphaRow := api.rows["wpm:update:alpha"]
	require.Len(t, alphaRow.Tails, 2)
	require.Equal(t, wpmUpdateCompletedTailID, alphaRow.Tails[1].Id)
	require.Empty(t, alphaRow.Actions)

	betaRow := api.rows["wpm:update:beta"]
	require.Len(t, betaRow.Tails, 1)
	require.Equal(t, "2.0.0 → 2.1.0", betaRow.Tails[0].Text)
	require.Len(t, betaRow.Actions, 1)
	require.Equal(t, "i18n:plugin_wpm_upgrade", betaRow.Actions[0].Name)

	allRow := api.rows["wpm:update:all"]
	require.Empty(t, allRow.Tails)
	require.Len(t, allRow.Actions, 1)
	require.Equal(t, "i18n:plugin_wpm_upgrade_all", allRow.Actions[0].Name)

	// Retrying upgrade-all after fixing the failure skips alpha without duplicating its icon.
	retryActions = w.lockResultActions(ctx, "wpm:update:all")
	var retried []string
	w.runUpgradeAll(
		ctx,
		"wpm:update:all",
		retryActions,
		manifests,
		resultIDs,
		func(_ context.Context, manifest plugin.StorePluginManifest, _ plugin.InstallProgressCallback) error {
			retried = append(retried, manifest.Id)
			installed[manifest.Id] = &plugin.Instance{Metadata: plugin.Metadata{Id: manifest.Id, Version: manifest.Version}}
			return nil
		},
		func() map[string]*plugin.Instance { return installed },
	)

	require.Equal(t, []string{"beta"}, retried)
	require.Len(t, api.rows["wpm:update:alpha"].Tails, 2)
	require.Len(t, api.rows["wpm:update:beta"].Tails, 2)
	require.Equal(t, wpmUpdateCompletedTailID, api.rows["wpm:update:beta"].Tails[1].Id)
	require.Empty(t, api.rows["wpm:update:beta"].Actions)
	require.Len(t, api.rows["wpm:update:all"].Tails, 1)
	require.Equal(t, wpmUpdateCompletedTailID, api.rows["wpm:update:all"].Tails[0].Id)
	require.Empty(t, api.rows["wpm:update:all"].Actions)
}

func TestWPMAppendUpdateCompletedTailIdempotent(t *testing.T) {
	ctx := context.Background()
	api := newWPMUpgradeTestAPI(plugin.QueryResult{
		Id:      "wpm:update:alpha",
		Title:   "Alpha",
		Tails:   []plugin.QueryResultTail{plugin.NewQueryResultTailText("1.0.0 → 1.1.0")},
		Actions: []plugin.QueryResultAction{{Name: "i18n:plugin_wpm_upgrade"}},
	})
	w := &WPMPlugin{api: api}

	w.markUpdateResultCompleted(ctx, "wpm:update:alpha")
	w.markUpdateResultCompleted(ctx, "wpm:update:alpha")

	row := api.rows["wpm:update:alpha"]
	require.Len(t, row.Tails, 2)
	require.Equal(t, "1.0.0 → 1.1.0", row.Tails[0].Text)
	require.Equal(t, wpmUpdateCompletedTailID, row.Tails[1].Id)
	require.Equal(t, icons.Get(icons.StatusInstalled), row.Tails[1].Image)
	require.Empty(t, row.Actions)
}

func TestWPMStoreRuntimeAndWidgetsFiltering(t *testing.T) {
	ctx := context.Background()
	w := &WPMPlugin{}

	response := w.Query(ctx, plugin.Query{Type: plugin.QueryTypeInput, TriggerKeyword: "wpm", Command: "install"})
	require.Len(t, response.Refinements, 4)

	runtimeRefinement := response.Refinements[2]
	require.Equal(t, wpmStoreRuntimeRefinementKey, runtimeRefinement.Id)
	require.Equal(t, "i18n:ui_plugin_runtime", runtimeRefinement.Title)
	require.Equal(t, plugin.QueryRefinementTypeSingleSelect, runtimeRefinement.Type)
	require.Equal(t, []string{string(wpmStoreRuntimeRefinementAll)}, runtimeRefinement.DefaultValue)
	var runtimeOptions []string
	for _, option := range runtimeRefinement.Options {
		runtimeOptions = append(runtimeOptions, option.Value)
	}
	require.Equal(t, []string{"all", "wasm", "nodejs", "python", "script"}, runtimeOptions)

	widgetsRefinement := response.Refinements[3]
	require.Equal(t, wpmStoreWidgetsRefinementKey, widgetsRefinement.Id)
	require.Empty(t, widgetsRefinement.Title)
	require.Equal(t, plugin.QueryRefinementTypeToggle, widgetsRefinement.Type)
	require.Empty(t, widgetsRefinement.DefaultValue)
	require.Equal(t, []plugin.QueryRefinementOption{{
		Value: wpmStoreWidgetsRefinementEnabled,
		Title: "i18n:ui_plugin_filter_widgets",
	}}, widgetsRefinement.Options)

	low, mid, high := 10, 50, 100
	manifests := []plugin.StorePluginManifest{
		{
			Id:        "wasm-widget",
			Name:      "WasmWidget",
			Runtime:   plugin.PLUGIN_RUNTIME_WASM,
			StarCount: &mid,
			Widgets:   []plugin.StorePluginWidget{{Id: "w1", Name: "Widget 1"}},
		},
		{
			Id:        "wasm-plain",
			Name:      "WasmPlain",
			Runtime:   plugin.PLUGIN_RUNTIME_WASM,
			StarCount: &high,
		},
		{
			Id:        "wasm-other-os-widget",
			Name:      "WasmOtherOS",
			Runtime:   plugin.PLUGIN_RUNTIME_WASM,
			StarCount: &low,
			Widgets:   []plugin.StorePluginWidget{{Id: "w-os", Name: "Other OS", SupportedOS: []string{"UnsupportedOS"}}},
		},
		{
			Id:        "node-widget",
			Name:      "NodeWidget",
			Runtime:   plugin.PLUGIN_RUNTIME_NODEJS,
			StarCount: &high,
			Widgets:   []plugin.StorePluginWidget{{Id: "w2", Name: "Widget 2"}},
		},
		{
			Id:      "python-plain",
			Name:    "PythonPlain",
			Runtime: plugin.PLUGIN_RUNTIME_PYTHON,
		},
		{
			Id:      "script-plain",
			Name:    "ScriptPlain",
			Runtime: plugin.PLUGIN_RUNTIME_SCRIPT,
		},
	}

	resultIDs := func(results []plugin.QueryResult) []string {
		ids := make([]string, 0, len(results))
		for _, r := range results {
			ids = append(ids, r.IdentityKey)
		}
		return ids
	}

	for _, tc := range []struct {
		name    string
		runtime string
		want    []string
	}{
		{name: "all", runtime: "all", want: []string{"wasm-widget", "wasm-plain", "wasm-other-os-widget", "node-widget", "python-plain", "script-plain"}},
		{name: "wasm", runtime: "wasm", want: []string{"wasm-widget", "wasm-plain", "wasm-other-os-widget"}},
		{name: "wasm case insensitive", runtime: " WASM ", want: []string{"wasm-widget", "wasm-plain", "wasm-other-os-widget"}},
		{name: "nodejs", runtime: "nodejs", want: []string{"node-widget"}},
		{name: "python", runtime: "python", want: []string{"python-plain"}},
		{name: "script", runtime: "script", want: []string{"script-plain"}},
		{name: "unknown fallback", runtime: "go", want: []string{"wasm-widget", "wasm-plain", "wasm-other-os-widget", "node-widget", "python-plain", "script-plain"}},
	} {
		t.Run("runtime/"+tc.name, func(t *testing.T) {
			query := plugin.Query{
				Command:     "install",
				Refinements: map[string]string{wpmStoreRuntimeRefinementKey: tc.runtime},
			}
			got := w.buildStorePluginResults(ctx, query, slices.Clone(manifests), nil, wpmInstallStatusRefinementAll)
			require.ElementsMatch(t, tc.want, resultIDs(got))
		})
	}

	t.Run("widgets only", func(t *testing.T) {
		query := plugin.Query{
			Command:     "install",
			Refinements: map[string]string{wpmStoreWidgetsRefinementKey: wpmStoreWidgetsRefinementEnabled},
		}
		got := w.buildStorePluginResults(ctx, query, slices.Clone(manifests), nil, wpmInstallStatusRefinementAll)
		require.ElementsMatch(t, []string{"wasm-widget", "node-widget"}, resultIDs(got))
	})

	t.Run("combined status runtime widgets and sort", func(t *testing.T) {
		extra := append(slices.Clone(manifests), plugin.StorePluginManifest{
			Id:        "wasm-widget-installed",
			Name:      "WasmWidgetInstalled",
			Version:   "1.0.0",
			Runtime:   plugin.PLUGIN_RUNTIME_WASM,
			StarCount: &high,
			Widgets:   []plugin.StorePluginWidget{{Id: "w3", Name: "Widget 3"}},
		})
		installed := map[string]*plugin.Instance{
			"wasm-widget-installed": {Metadata: plugin.Metadata{Id: "wasm-widget-installed", Version: "1.0.0"}},
		}
		query := plugin.Query{
			Command: "install",
			Refinements: map[string]string{
				wpmInstallStatusRefinementKey: wpmInstallStatusRefinementNotInstalled,
				wpmStoreRuntimeRefinementKey:  string(wpmStoreRuntimeRefinementWasm),
				wpmStoreWidgetsRefinementKey:  wpmStoreWidgetsRefinementEnabled,
				wpmStoreSortRefinementKey:     string(plugin.StorePluginSortStars),
			},
		}
		got := w.buildStorePluginResults(ctx, query, extra, installed, wpmInstallStatusRefinementNotInstalled)
		require.Equal(t, []string{"wasm-widget"}, resultIDs(got))
	})
}

func TestWPMBuildPluginDetailPreviewIncludesStoreMetadata(t *testing.T) {
	ctx := context.Background()
	w := &WPMPlugin{}
	stars, downloads := 12, 345

	withWidget := plugin.StorePluginManifest{
		Id:            "with-widget",
		Name:          "Notebook",
		Description:   "Vault notes",
		Author:        "example-owner",
		Version:       "1.1.0",
		Runtime:       plugin.PLUGIN_RUNTIME_WASM,
		Website:       "https://github.com/example-owner/sample-plugin",
		StarCount:     &stars,
		DownloadCount: &downloads,
		Widgets:       []plugin.StorePluginWidget{{Id: "w1", Name: "Notes"}},
	}
	preview := w.buildPluginDetailPreview(ctx, withWidget, false, false)
	require.Equal(t, plugin.WoxPreviewTypePluginDetail, preview.PreviewType)

	var decoded struct {
		StarCount     *int `json:"StarCount"`
		DownloadCount *int `json:"DownloadCount"`
		HasWidgets    bool `json:"HasWidgets"`
	}
	require.NoError(t, json.Unmarshal([]byte(preview.PreviewData), &decoded))
	require.NotNil(t, decoded.StarCount)
	require.Equal(t, 12, *decoded.StarCount)
	require.NotNil(t, decoded.DownloadCount)
	require.Equal(t, 345, *decoded.DownloadCount)
	require.True(t, decoded.HasWidgets)

	unsupportedWidget := plugin.StorePluginManifest{
		Id:      "unsupported-widget",
		Name:    "OtherOS",
		Runtime: plugin.PLUGIN_RUNTIME_WASM,
		Widgets: []plugin.StorePluginWidget{{Id: "w2", Name: "Other", SupportedOS: []string{"UnsupportedOS"}}},
	}
	previewUnsupported := w.buildPluginDetailPreview(ctx, unsupportedWidget, false, false)
	decoded = struct {
		StarCount     *int `json:"StarCount"`
		DownloadCount *int `json:"DownloadCount"`
		HasWidgets    bool `json:"HasWidgets"`
	}{}
	require.NoError(t, json.Unmarshal([]byte(previewUnsupported.PreviewData), &decoded))
	require.Nil(t, decoded.StarCount)
	require.Nil(t, decoded.DownloadCount)
	require.False(t, decoded.HasWidgets)
}

func TestWPMOfflineModeGatesStoreCommandsAndGlobalSearch(t *testing.T) {
	previous := network.IsOffline()
	network.Default.SetOffline(true)
	t.Cleanup(func() { network.Default.SetOffline(previous) })

	w := &WPMPlugin{}
	ctx := t.Context()

	require.Empty(t, w.globalQueryCommand(ctx, plugin.Query{Type: plugin.QueryTypeInput, Search: "github"}))

	for _, cmd := range []string{"install", "update"} {
		resp := w.Query(ctx, plugin.Query{Type: plugin.QueryTypeInput, TriggerKeyword: "wpm", Command: cmd, Search: "github"})
		require.Len(t, resp.Results, 1)
		require.Equal(t, "i18n:ui_offline_title", resp.Results[0].Title)
		require.Equal(t, "i18n:ui_offline_unavailable", resp.Results[0].SubTitle)
		require.Len(t, resp.Results[0].Actions, 1)
		require.Equal(t, "i18n:ui_offline_open_settings", resp.Results[0].Actions[0].Name)
	}

	createResp := w.Query(ctx, plugin.Query{Type: plugin.QueryTypeInput, TriggerKeyword: "wpm", Command: "create"})
	require.NotEmpty(t, createResp.Results)
	uninstallResp := w.Query(ctx, plugin.Query{Type: plugin.QueryTypeInput, TriggerKeyword: "wpm", Command: "uninstall"})
	require.Empty(t, uninstallResp.Results)
	require.Equal(t, &plugin.QueryEmptyState{Title: "i18n:plugin_wpm_no_uninstallable_plugins"}, uninstallResp.EmptyState)
}

// All WPM aliases should retain the curated operation list after a rename.
func TestWPMDefaultQueryHint(t *testing.T) {
	meta := (&WPMPlugin{}).GetMetadata()
	meta.TriggerKeywords = append(meta.TriggerKeywords, "packages")
	instance := &plugin.Instance{Metadata: meta}
	for _, key := range []string{"wpm", "pm", "store", "packages"} {
		hint, _ := plugin.MatchQueryHint(key+" ", []*plugin.Instance{instance})
		require.NotNil(t, hint)
		require.Len(t, hint.Elements, 2)
		require.Equal(t, key+" ", hint.Elements[0].Text)
		require.Equal(t, []string{"create", "install", "uninstall", "update"}, hint.Elements[1].Suggestions)
	}
}
