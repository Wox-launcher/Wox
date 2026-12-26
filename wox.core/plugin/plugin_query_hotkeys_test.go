package plugin

import (
	"testing"
	"wox/database"
	"wox/setting"

	"github.com/stretchr/testify/require"
)

// Direct entries share command rows, but bare triggers stay independent.
func TestPluginHotkeyTargets(t *testing.T) {
	m := newManager()
	instance := &Instance{Metadata: Metadata{Id: "test-routes", TriggerKeywords: []string{"*", "sample", "other"}, Commands: []MetadataCommand{{Command: "open"}}}}
	queries := []string{"sample ", "other ", "sample open ", "other open ", "sample open", "sample", "sample open text", "sample dog", "sample {wox:selected_text}", "other open ", "alias ", "* ", "foreign "}
	items := make([]setting.QueryHotkey, len(queries))
	for i, q := range queries {
		items[i].Query = q
	}
	items[9].Disabled = true
	aliases := []setting.QueryAlias{{Alias: "alias", Query: "sample"}}
	targets := m.PluginHotkeyTargets(t.Context(), instance, aliases, items)
	require.Len(t, targets, 3)
	require.Equal(t, "sample ", targets[0].Query)
	require.Equal(t, []PluginHotkeyBinding{{0, items[0]}}, targets[0].Bindings)
	require.Equal(t, []PluginHotkeyBinding{{1, items[1]}}, targets[1].Bindings)
	require.Equal(t, "sample open ", targets[2].Query)
	require.Equal(t, []PluginHotkeyBinding{{2, items[2]}, {3, items[3]}, {9, items[9]}}, targets[2].Bindings)
	instance.Metadata.TriggerKeywords = []string{"*"}
	require.Empty(t, m.PluginHotkeyTargets(t.Context(), instance, nil, items))
}

// Renames use token boundaries and retain opaque template data and settings.
func TestRenameHotkeyQueries(t *testing.T) {
	m := newManager()
	instance := &Instance{Metadata: Metadata{Id: "test-routes", TriggerKeywords: []string{"sample", "samples"}}}
	items := []setting.QueryHotkey{{Query: "sample ", Disabled: true}, {Query: "sample open  {wox:selected_text} sample ", Width: 324, IsSilentExecution: true}, {Query: "samples "}, {Query: "sample"}, {Query: "find sample "}}
	next, err := m.RenameHotkeyQueries(t.Context(), instance, nil, items, "sample", "new")
	require.NoError(t, err)
	require.Equal(t, setting.QueryHotkey{Query: "new ", Disabled: true}, next[0])
	require.Equal(t, setting.QueryHotkey{Query: "new open  {wox:selected_text} sample ", Width: 324, IsSilentExecution: true}, next[1])
	require.Equal(t, items[2:], next[2:])
	require.Equal(t, "sample ", items[0].Query)
	_, err = m.RenameHotkeyQueries(t.Context(), instance, []setting.QueryAlias{{Alias: "new", Query: "shadow"}}, items, "sample", "new")
	require.Error(t, err)
}

// Shared keywords cannot own a binding. Removing a runtime route invalidates its earlier target.
func TestPluginHotkeyAmbiguousAndRuntimeRoutes(t *testing.T) {
	db := openProcessPolicyTestDB(t, "routes.db", &database.PluginSetting{})
	instance := &Instance{Metadata: Metadata{Id: "test-routes", TriggerKeywords: []string{"shared"}, Commands: []MetadataCommand{{Command: "open"}}}, Setting: setting.NewPluginSetting(setting.NewPluginSettingStore(db, "test-routes"), nil)}
	other := &Instance{Metadata: Metadata{Id: "test-other", TriggerKeywords: []string{"shared"}}, Setting: setting.NewPluginSetting(setting.NewPluginSettingStore(db, "test-other"), nil)}
	m := &Manager{lifecycle: pluginLifecycle{instances: []*Instance{instance, other}}}
	instance.setRuntimeTriggerKeywords([]string{"动态"})
	items := []setting.QueryHotkey{{Query: "shared open "}, {Query: "动态 open "}}
	targets := m.PluginHotkeyTargets(t.Context(), instance, nil, items)
	require.Len(t, targets, 2)
	require.Equal(t, "动态 open ", targets[1].Query)
	require.Equal(t, []PluginHotkeyBinding{{1, items[1]}}, targets[1].Bindings)
	instance.setRuntimeTriggerKeywords(nil)
	require.NoError(t, instance.Setting.Disabled.SetLocal(true))
	require.Empty(t, m.PluginHotkeyTargets(t.Context(), instance, nil, items))
	next, err := m.RenameHotkeyQueries(t.Context(), instance, nil, items, "shared", "changed")
	require.NoError(t, err)
	require.Equal(t, items, next)
}
