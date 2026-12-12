package launcher

import (
	"encoding/json"
	"strings"
	"testing"

	"wox/ui/contract"
	woxui "wox/ui/runtime"
)

func TestFormTableAIModelSelection(t *testing.T) {
	t.Run("command fields follow the selected catalog entry", func(t *testing.T) {
		deps, _ := newAIDeps()
		catalog := newAISettingsController(deps)
		app := bindTestApp(&App{aiSettings: catalog})
		form := &pluginSettingsFormState{pluginID: aiCommandPluginID}
		app.pluginSettings.SetForm(form)
		c := &app.formTables
		def := formDefinition{Type: "table", Value: formDefinitionValue{
			Key: "commands", Groups: []formTableGroup{{Key: "advanced", CollapsedByDefault: true}},
			Columns: []formTableColumn{
				{Key: "model", Type: "selectAIModel"},
				{Key: "thinkingMode", Type: "select", SelectOptions: []formOption{{Value: "provider_default"}, {Value: "non_thinking"}}},
				{Key: "reasoningEffort", Type: "select"},
				{Key: "extraBody", Type: "text", Group: "advanced"},
			},
		}}
		saved := `{"Name":"same","Provider":"deepseek","ProviderAlias":"work"}`
		fields, _ := formTableRowFields(def, map[string]any{"model": saved, "reasoningEffort": "future"})
		state := &formTableEditorState{target: &form.formFieldsState, definition: def, rowForm: &fields, collapsedGroups: defaultFormTableCollapsedGroups(def)}
		c.settingsEditor = state
		c.refreshAICommandFields(state, "")
		if !fields.definitions[2].hidden || fields.values["reasoningEffort"] != "future" {
			t.Fatal("loading lost saved effort")
		}
		catalog.LoadAIModels(t.Context(), &aiFakeService{models: []contract.AIModel{
			{Provider: "deepseek", ProviderAlias: "other", Name: "same"},
			{Provider: "deepseek", ProviderAlias: "work", Name: "same", ReasoningEfforts: []string{"high", "future"}, DefaultReasoningEffort: "high"},
			{Provider: "codex-cli", Name: "cli", ReasoningEfforts: []string{"new"}},
		}}, "", func(models []aiModel) {
			applyAIModelOptionsLocked(&fields, models)
			c.refreshAICommandFields(state, "")
		})
		options := fields.definitions[2].Value.Options
		if fields.definitions[2].hidden || len(options) != 3 || options[0].Value != "" || !strings.Contains(options[0].Label, "(high)") || options[2].Value != "future" {
			t.Fatalf("effort options = %+v", options)
		}
		fields.values["extraBody"] = `{"reasoning_effort":"low"}`
		state.fieldErrors = c.validateAICommandRow(state)
		expandFormTableGroupsForErrors(state)
		if state.fieldErrors["extraBody"] == "" || state.collapsedGroups["advanced"] {
			t.Fatal("hidden conflict was not surfaced")
		}
		fields.values["extraBody"] = `{"temperature":0}`
		row := formTableRowFromFields(def, &fields, nil)
		if row["model"] != saved || row["reasoningEffort"] != "future" || row["extraBody"] != fields.values["extraBody"] {
			t.Fatalf("persisted row = %+v", row)
		}
		c.changeFormTableRowChoice(1, 1)
		if !fields.definitions[2].hidden || fields.values["reasoningEffort"] != "" {
			t.Fatal("disabled thinking must not send effort")
		}
		c.changeFormTableRowChoice(1, -1)
		c.openFormTableAIModelChoice(0, true, woxui.Rect{})
		c.chooseFormTableChoice(0)
		if !fields.definitions[1].hidden || fields.definitions[2].hidden || !fields.definitions[3].hidden || fields.definitions[2].Value.Options[1].Value != "new" {
			t.Fatal("wrong CLI options")
		}
		c.setFormTableAIModelName(0, "manual")
		if !fields.definitions[2].hidden {
			t.Fatal("unknown model inherited efforts")
		}
	})

	models := []aiModel{{Provider: "first", Name: "one"}, {Provider: "first", Name: "two"}, {Provider: "second", Name: "three"}}
	fields := newFormFieldsState([]formDefinition{{Type: "selectAIModel", Value: formDefinitionValue{Key: "model"}}, {Type: "textbox", Value: formDefinitionValue{Key: "name"}}}, map[string]string{"model": "", "name": "untouched"}, true)
	applyAIModelOptionsLocked(&fields, models)
	app := bindTestApp(&App{formTables: formTableController{launcherEditor: &formTableEditorState{rowForm: &fields}}})
	c := &app.formTables
	c.openFormTableAIModelChoice(0, true, woxui.Rect{})
	if c.launcherEditor.choicePicker == nil || len(c.launcherEditor.choicePicker.options) != 2 {
		t.Fatal("expected two providers")
	}
	c.chooseFormTableChoice(1)
	var selected aiModel
	if err := json.Unmarshal([]byte(fields.values["model"]), &selected); err != nil || selected.Provider != "second" || selected.Name != "three" {
		t.Fatalf("provider selection: %+v, %v", selected, err)
	}
	c.openFormTableAIModelChoice(0, false, woxui.Rect{})
	if c.launcherEditor.choicePicker == nil || len(c.launcherEditor.choicePicker.options) != 1 || !formTableChoicePickerFilterable(c.launcherEditor) {
		t.Fatal("expected only the selected provider's models")
	}
	c.chooseFormTableChoice(0)
	c.setFormTableAIModelName(0, "custom")
	if err := json.Unmarshal([]byte(fields.values["model"]), &selected); err != nil || selected.Name != "custom" || fields.values["name"] != "untouched" {
		t.Fatalf("custom model: %+v, %v", selected, err)
	}
	c.finishFormTableAIModelEdit(0, "custom")
	if err := json.Unmarshal([]byte(fields.values["model"]), &selected); err != nil || selected.Name != "three" {
		t.Fatalf("configured model: %+v, %v", selected, err)
	}
}
