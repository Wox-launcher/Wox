package launcher

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestQueryHotkeyPrefillFromParam(t *testing.T) {
	p, ok := queryHotkeyPrefillFromParam(`queryHotkey:{"name":"DeepL Popup","query":"deepl show {wox:selected_text}","isSilentExecution":true}`)
	require.True(t, ok)
	assert.Equal(t, "DeepL Popup", p.Name)
	assert.Equal(t, "deepl show {wox:selected_text}", p.Query)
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
		"QueryHotkeys": `[{"Name":"Existing","Hotkey":"alt+t","Query":"deepl show {wox:selected_text}","IsSilentExecution":false}]`,
	}, true)
	app.hotkeySettings.SetForm(&form)

	// New row prefill selects silent preset and focuses Hotkey.
	app.openPrefilledQueryHotkeyEditor(queryHotkeyPrefill{
		Name:              "DeepL Replace",
		Query:             "deepl replace {wox:selected_text}",
		IsSilentExecution: true,
	})
	state := app.formTables.activeFormTableEditor()
	require.NotNil(t, state)
	require.NotNil(t, state.rowForm)
	assert.Equal(t, -1, state.rowIndex)
	assert.Equal(t, "DeepL Replace", state.rowForm.values["Name"])
	assert.Equal(t, "deepl replace {wox:selected_text}", state.rowForm.values["Query"])
	assert.Equal(t, "true", state.rowForm.values["IsSilentExecution"])
	assert.Equal(t, queryHotkeyPresetSilent, state.queryPreset)
	assert.Equal(t, "Hotkey", state.rowForm.definitions[state.rowForm.focused].Value.Key)

	// Existing row opens that row for editing and focuses Hotkey.
	app.formTables.closeFormTableEditor()
	app.openPrefilledQueryHotkeyEditor(queryHotkeyPrefill{
		Name:              "DeepL Popup",
		Query:             "deepl show {wox:selected_text}",
		IsSilentExecution: true,
	})
	state = app.formTables.activeFormTableEditor()
	require.NotNil(t, state)
	require.NotNil(t, state.rowForm)
	assert.Equal(t, 0, state.rowIndex)
	assert.Equal(t, "alt+t", state.rowForm.values["Hotkey"])
	assert.Equal(t, "Hotkey", state.rowForm.definitions[state.rowForm.focused].Value.Key)
}
