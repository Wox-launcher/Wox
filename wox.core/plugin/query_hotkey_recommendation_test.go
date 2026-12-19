package plugin

import (
	"github.com/stretchr/testify/require"
	"testing"
	"time"
	"wox/database"
	"wox/setting"
)

// Navigation through menus or auto-selected fallback results is not evidence of direct use.
func TestQueryShortcutEvidence(t *testing.T) {
	inst := &Instance{Metadata: Metadata{Id: "p", TriggerKeywords: []string{"cb", "clipboard"}}}
	row := &QueryResultCache{PluginInstance: inst, Query: Query{UserEdited: true, Type: QueryTypeInput, TriggerKeyword: "clipboard", Command: "fav"}, Result: QueryResult{IdentityKey: "record", Actions: []QueryResultAction{{}}}}
	_, ok := recommendationUsage(row)
	require.False(t, ok)
	row.Result.Restore = &QueryResultRestore{}
	key, ok := recommendationUsage(row)
	require.True(t, ok)
	require.Equal(t, setting.QueryEntrance{PluginID: "p", Command: "fav"}, key)
	row.Result.isFallback = true
	_, ok = recommendationUsage(row)
	require.False(t, ok)
	row.Result.isFallback = false
	row.Query.UserEdited = false
	_, ok = recommendationUsage(row)
	require.False(t, ok)
}

// Resolve aliases against the real parser and persist rejection across settings reloads.
func TestQueryShortcutLifecycle(t *testing.T) {
	initPluginManagerLoadTest(t)
	ctx := t.Context()
	m := newPresentationTestManager()
	instance := &Instance{Metadata: Metadata{Id: "shortcut-test", Name: "Clipboard", TriggerKeywords: []string{"cb", "clipboard"}, Commands: []MetadataCommand{{Command: "fav"}}}}
	m.lifecycle.appendPluginInstance(instance)
	s := setting.GetSettingManager().GetWoxSetting(ctx)
	fresh := setting.NewWoxSetting(setting.NewWoxSettingStore(database.GetDB()))
	oldDisabled := s.DisableQueryHotkeySuggestions
	s.DisableQueryHotkeySuggestions = fresh.DisableQueryHotkeySuggestions
	t.Cleanup(func() { s.DisableQueryHotkeySuggestions = oldDisabled })
	oldUsage, oldBindings, oldAliases := s.QueryHotkeyUsage, s.QueryHotkeys, s.QueryAliases
	s.QueryHotkeyUsage, s.QueryHotkeys, s.QueryAliases = fresh.QueryHotkeyUsage, fresh.QueryHotkeys, fresh.QueryAliases
	t.Cleanup(func() { s.QueryHotkeyUsage, s.QueryHotkeys, s.QueryAliases = oldUsage, oldBindings, oldAliases })
	now := time.Now()
	key := setting.QueryEntrance{PluginID: instance.Metadata.Id, Command: "fav"}
	for i := 2; i >= 0; i-- {
		require.NoError(t, s.UpdateQueryUsage(key, now.AddDate(0, 0, -i), i != 0, false))
	}
	candidates := m.QueryShortcutCandidates(ctx, now)
	require.Len(t, candidates, 1)
	require.Equal(t, "cb fav ", candidates[0].Query)
	require.NoError(t, s.DisableQueryHotkeySuggestions.SetLocal(true))
	s.DisableQueryHotkeySuggestions.Invalidate()
	require.Empty(t, m.QueryShortcutCandidates(ctx, now))
	require.NoError(t, s.UpdateQueryUsage(setting.QueryEntrance{PluginID: "another"}, now, true, false))
	require.Len(t, s.QueryHotkeyUsage.Get(), 1)
	require.NoError(t, s.DisableQueryHotkeySuggestions.SetLocal(false))
	require.Len(t, m.QueryShortcutCandidates(ctx, now), 1)
	bindings := []setting.QueryHotkey{{Query: "clipboard fav project", Hotkey: "Ctrl+Alt+F", IsSilentExecution: true}}
	require.NoError(t, s.QueryHotkeys.SetLocal(bindings))
	require.Empty(t, m.QueryShortcutCandidates(ctx, now))
	require.NoError(t, s.QueryHotkeys.SetLocal(nil))
	require.NoError(t, s.DisableQueryHotkeySuggestions.SetLocal(true))
	m.DismissRemovedQueryHotkeys(ctx, bindings, nil)
	require.NoError(t, s.DisableQueryHotkeySuggestions.SetLocal(false))
	s.QueryHotkeyUsage.Invalidate()
	require.True(t, s.QueryHotkeyUsage.Get()[0].Dismissed)
	require.Empty(t, m.QueryShortcutCandidates(ctx, now))
}
