package launcher

import (
	"context"
	"errors"
	"fmt"
	"net"
	"strings"
	"time"

	"wox/ai"
	"wox/common"
	"wox/setting"
	"wox/util"
)

type aiProviderTestState struct {
	provider setting.AIProvider
	form     *formFieldsState
	model    string
	loading  bool
	message  string
}

func aiProviderFromValues(values map[string]string) setting.AIProvider {
	return setting.AIProvider{
		Name: common.ProviderName(values["Name"]), Alias: values["Alias"],
		Host: values["Host"], ApiKey: values["ApiKey"], APIFormat: common.AIProtocol(values["APIFormat"]),
		Executable: values["Executable"], ReasoningEffort: values["ReasoningEffort"],
	}
}

// snapshotAIProviderTest hides results as soon as the tested connection settings change.
func snapshotAIProviderTest(test *aiProviderTestState, form *formFieldsSnapshot) *aiProviderTestState {
	if test == nil || form == nil || test.provider != aiProviderFromValues(form.values) || test.model != strings.TrimSpace(form.values["TestModel"]) {
		return nil
	}
	copy := *test
	return &copy
}

// aiProviderTestDescription keeps the usage warning visible even after a test completes.
func (c *formTableController) aiProviderTestDescription(snapshot *formTableEditorSnapshot) string {
	description := c.language.translate("i18n:ui_ai_provider_test_description")
	if snapshot.rowForm != nil && snapshot.rowForm.values["Name"] == "openai" {
		description = c.language.translate("i18n:ui_ai_test_model_usage")
	}
	if snapshot.providerTest != nil {
		description += "\n" + snapshot.providerTest.message
	}
	return description
}

// testAIProvider probes the unsaved row on demand and discards results from replaced editors.
func (c *formTableController) testAIProvider() {
	state := c.activeFormTableEditor()
	if state == nil || state.rowForm == nil || state.definition.Value.Key != "AIProviders" {
		return
	}
	syncFormFieldsEditorLocked(state.rowForm)
	config := aiProviderFromValues(state.rowForm.values)
	model := strings.TrimSpace(state.rowForm.values["TestModel"])
	test := &aiProviderTestState{provider: config, model: model, form: state.rowForm, loading: true, message: c.language.translate("i18n:ui_ai_provider_test_running")}
	state.providerTest = test
	c.invalidateFormTableWindow()
	util.Go(c.lifecycleCtx, "test AI provider", func() {
		key, result := probeAIProvider(c.lifecycleCtx, config, model)
		_ = c.runOnUI("apply AI provider test", func() {
			if c.activeFormTableEditor() != state || state.rowForm != test.form || state.providerTest != test {
				return
			}
			test.loading = false
			test.message = fmt.Sprintf(c.language.translate(key), time.Now().Format("15:04:05"))
			if result != nil {
				test.message += "\n" + c.formatProbeSummary(config.APIFormat, *result)
			}
			c.invalidateFormTableWindow()
		})
	})
}

// probeAIProvider uses the provider's own protocol and limits how long a test can run.
func probeAIProvider(parent context.Context, config setting.AIProvider, model string) (string, *ai.OpenAIFormatProbe) {
	ctx, cancel := context.WithTimeout(parent, 25*time.Second)
	defer cancel()
	provider, err := ai.NewProvider(ctx, config)
	if err == nil {
		if p, ok := provider.(*ai.OpenAIProvider); ok && model != "" {
			probe, err := p.ProbeFormats(ctx, model)
			return aiProviderTestResultKey(err), &probe
		}
		err = provider.Ping(ctx)
	}
	if err != nil && config.Name.IsInstalledCLI() {
		return "i18n:ui_ai_provider_test_cli_failed", nil
	}
	return aiProviderTestResultKey(err), nil
}

// aiProviderTestResultKey avoids exposing credentials or raw server responses in the UI.
func aiProviderTestResultKey(err error) string {
	if err == nil {
		return "i18n:ui_ai_provider_test_success"
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return "i18n:ui_ai_provider_test_timeout"
	}
	var apiError *ai.ProviderAPIError
	if errors.As(err, &apiError) && (apiError.StatusCode == 401 || apiError.StatusCode == 403) {
		return "i18n:ui_ai_provider_test_auth"
	}
	var netError *net.OpError
	if errors.As(err, &netError) {
		return "i18n:ui_ai_provider_test_unreachable"
	}
	return "i18n:ui_ai_provider_test_failed"
}

// Distinguish a verified endpoint from an inconclusive test. Manual formats
// only probe one endpoint, so never present the other one as a failure.
func (c *formTableController) formatProbeSummary(format common.AIProtocol, result ai.OpenAIFormatProbe) string {
	tr := c.language.translate
	var lines []string
	for _, api := range []struct {
		format common.AIProtocol
		label  string
		status common.Capability
	}{
		{common.AIProtocolResponses, "i18n:ui_ai_format_responses", result.Responses},
		{common.AIProtocolChatCompletions, "i18n:ui_ai_format_chat", result.ChatCompletions},
	} {
		if format != common.AIProtocolAuto && format != api.format {
			continue
		}
		status := "i18n:ui_ai_format_unconfirmed"
		if api.status == common.Supported {
			status = "i18n:ui_ai_format_verified"
			if format == common.AIProtocolAuto && result.Preferred == api.format {
				status = "i18n:ui_ai_format_preferred"
			}
		}
		lines = append(lines, tr(api.label)+" · "+tr(status))
	}
	return strings.Join(lines, "\n")
}
