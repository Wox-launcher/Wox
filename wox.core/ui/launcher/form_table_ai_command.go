package launcher

import (
	"encoding/json"
	"slices"
	"strings"

	"wox/ai"
	"wox/common"
)

// Only the system command table owns these fields. Other plugins may also use a commands key.
func (c *formTableController) isAICommandRow(state *formTableEditorState) bool {
	if state.definition.Value.Key != "commands" || state.rowForm == nil {
		return false
	}
	form := c.pluginSettings().Form()
	return form != nil && form.pluginID == aiCommandPluginID && state.target == &form.formFieldsState
}

// refreshAICommandFields keeps catalog metadata out of the persisted model JSON.
// An unavailable catalog must not clear a saved effort while opening an existing command.
func (c *formTableController) refreshAICommandFields(state *formTableEditorState, changedKey string) {
	if !c.isAICommandRow(state) || (changedKey != "" && changedKey != "model" && changedKey != "thinkingMode") {
		return
	}
	fields := state.rowForm
	var model aiModel
	_ = json.Unmarshal([]byte(fields.values["model"]), &model)
	provider := common.ProviderName(model.Provider)
	info, found := c.aiSettings().modelInfo[model]
	if !found {
		info = model.cachedDetails()
	}
	toggle := provider.SupportsThinkingMode() && info.ThinkingToggle != common.Unsupported
	if changedKey == "model" && !toggle {
		fields.values["thinkingMode"] = string(common.ChatThinkingModeProviderDefault)
	}
	disabled := toggle && fields.values["thinkingMode"] == string(common.ChatThinkingModeNonThinking)
	checkEffort := changedKey == "model"
	if disabled || (checkEffort && !slices.Contains(info.ReasoningEfforts, fields.values["reasoningEffort"])) {
		fields.values["reasoningEffort"] = ""
	}
	for index := range fields.definitions {
		field := &fields.definitions[index]
		switch field.Value.Key {
		case "thinkingMode":
			field.hidden = !toggle
		case "extraBody":
			field.hidden = provider.IsInstalledCLI()
		case "reasoningEffort":
			label := c.language.translate("i18n:plugin_ai_command_thinking_mode_provider_default")
			if info.DefaultReasoningEffort != "" {
				label += " (" + info.DefaultReasoningEffort + ")"
			}
			options := []formOption{{Label: label, Value: ""}}
			for _, level := range info.ReasoningEfforts {
				if strings.TrimSpace(level) != "" {
					options = append(options, formOption{Label: level, Value: level})
				}
			}
			if current := fields.values["reasoningEffort"]; current != "" && c.aiSettings().ModelsLoaded() && !slices.Contains(info.ReasoningEfforts, current) {
				options = append(options, formOption{Label: current, Value: current})
			}
			field.Value.Options = options
			field.hidden = disabled || len(options) == 1
		}
	}
	c.ensureFormTableRowFocusVisibleLocked(state)
}

// Validate against the chosen adapter before committing the row, including collapsed JSON.
func (c *formTableController) validateAICommandRow(state *formTableEditorState) map[string]string {
	if !c.isAICommandRow(state) {
		return nil
	}
	values := state.rowForm.values
	var model common.Model
	if json.Unmarshal([]byte(values["model"]), &model) != nil {
		return nil
	}
	if model.Provider.IsInstalledCLI() {
		values["extraBody"] = ""
		return nil
	}
	options := common.ChatOptions{
		ThinkingMode:    common.ChatThinkingMode(values["thinkingMode"]),
		ReasoningEffort: values["reasoningEffort"],
		ExtraBody:       values["extraBody"],
	}
	if err := ai.ValidateChatParameters(c.lifecycleCtx, model, options); err != nil {
		return map[string]string{"extraBody": err.Error()}
	}
	return nil
}
