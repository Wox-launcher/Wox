package launcher

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestQueryHotkeyPrefillFromParam(t *testing.T) {
	p, ok := queryHotkeyPrefillFromParam(`queryHotkey:{"name":"Gloss Popup","query":"gloss show {wox:selected_text}","isSilentExecution":true}`)
	require.True(t, ok)
	assert.Equal(t, "Gloss Popup", p.Name)
	assert.Equal(t, "gloss show {wox:selected_text}", p.Query)
	assert.True(t, p.IsSilentExecution)

	_, ok = queryHotkeyPrefillFromParam("ResultBindings")
	assert.False(t, ok)
	_, ok = queryHotkeyPrefillFromParam(`queryHotkey:{"name":"Empty","query":"  "}`)
	assert.False(t, ok)
	_, ok = queryHotkeyPrefillFromParam("queryHotkey:{bad-json")
	assert.False(t, ok)
}

func TestOpenPrefilledQueryHotkeyEditorNewAndExisting(t *testing.T) {
	definition := formDefinition{
		Type: "table",
		Value: formDefinitionValue{
			Key: "QueryHotkeys",
			Columns: []formTableColumn{
				{Key: "Name", Label: "Name", Type: "text"},
				{Key: "Hotkey", Label: "Hotkey", Type: "hotkey"},
				{Key: "Query", Label: "Query", Type: "text"},
				{Key: "IsSilentExecution", Label: "Silent", Type: "checkbox"},
			},
		},
	}

	deps := CommonDeps{}
	app := bindTestApp(&App{
		aiSettings:     newAISettingsController(deps),
		pluginSettings: newPluginSettingsController(deps),
		hotkeySettings: newHotkeySettingsController(deps),
	})
	form := newFormFieldsState([]formDefinition{definition}, map[string]string{
		"QueryHotkeys": `[{"Name":"Existing","Hotkey":"alt+t","Query":"gloss show {wox:selected_text}","IsSilentExecution":false}]`,
	}, true)
	app.hotkeySettings.SetForm(&form)

	// New row prefill selects silent preset and focuses Hotkey.
	app.openPrefilledQueryHotkeyEditor(queryHotkeyPrefill{
		Name:              "Gloss Replace",
		Query:             "gloss replace {wox:selected_text}",
		IsSilentExecution: true,
	})
	state := app.formTables.activeFormTableEditor()
	require.NotNil(t, state)
	require.NotNil(t, state.rowForm)
	assert.Equal(t, -1, state.rowIndex)
	assert.Equal(t, "Gloss Replace", state.rowForm.values["Name"])
	assert.Equal(t, "gloss replace {wox:selected_text}", state.rowForm.values["Query"])
	assert.Equal(t, "true", state.rowForm.values["IsSilentExecution"])
	assert.Equal(t, queryHotkeyPresetSilent, state.queryPreset)
	assert.Equal(t, "Hotkey", state.rowForm.definitions[state.rowForm.focused].Value.Key)

	// Existing row opens that row for editing and focuses Hotkey.
	app.formTables.closeFormTableEditor()
	app.openPrefilledQueryHotkeyEditor(queryHotkeyPrefill{
		Name:              "Gloss Popup",
		Query:             "gloss show {wox:selected_text}",
		IsSilentExecution: true,
	})
	state = app.formTables.activeFormTableEditor()
	require.NotNil(t, state)
	require.NotNil(t, state.rowForm)
	assert.Equal(t, 0, state.rowIndex)
	assert.Equal(t, "alt+t", state.rowForm.values["Hotkey"])
	assert.Equal(t, "Hotkey", state.rowForm.definitions[state.rowForm.focused].Value.Key)

	// Reopening a plugin shortcut preserves its binding and skips a bare search.
	app.formTables.closeFormTableEditor()
	form.values["QueryHotkeys"] = `[{"Query":"sample","Hotkey":"alt+z"},{"Query":"sample ","Hotkey":"alt+b"}]`
	app.openPrefilledQueryHotkeyEditor(queryHotkeyPrefill{Query: "sample "})
	state = app.formTables.activeFormTableEditor()
	require.NotNil(t, state)
	require.Equal(t, 1, state.rowIndex)
	assert.Equal(t, "alt+b", state.rowForm.values["Hotkey"])
	assert.Equal(t, "sample ", state.rowForm.values["Query"])
}
