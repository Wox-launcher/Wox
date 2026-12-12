package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"wox/common"
	"wox/setting"
	"wox/util"

	"github.com/tidwall/gjson"
)

func init() { providerFactories["antigravity-cli"] = NewAntigravityCLIClient }

type AntigravityCLIProvider struct{ *CLIBaseProvider }

// NewAntigravityCLIClient binds the installed Antigravity CLI (agy) to its headless stream-json protocol.
func NewAntigravityCLIClient(_ context.Context, config setting.AIProvider) Provider {
	p := &AntigravityCLIProvider{}
	p.CLIBaseProvider = &CLIBaseProvider{config: config, provider: p, binary: "agy"}
	return p
}

var antigravityEffortTiers = []string{"xhigh", "medium", "high", "low", "max"}

// parseAntigravityModelCatalog collapses per-effort variants (e.g. "gemini-4-neon-high\tGemini 4 Neon (High)")
// into base model names so Wox's ReasoningEffort setting controls effort without duplicating entries.
func parseAntigravityModelCatalog(output string) []ModelInfo {
	var models []ModelInfo
	indices := map[string]int{}
	for _, line := range strings.Split(output, "\n") {
		line = strings.TrimSpace(strings.TrimSuffix(line, "\r"))
		if line == "" || strings.ContainsRune(line, '\x1b') {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		slug := fields[0]
		if strings.HasPrefix(slug, "-") || strings.HasSuffix(slug, ":") {
			continue
		}
		label := strings.TrimSpace(strings.TrimPrefix(line, slug))
		lowerLabel := strings.ToLower(label)
		effort := ""
		for _, tier := range antigravityEffortTiers {
			if base, ok := strings.CutSuffix(slug, "-"+tier); ok && base != "" && strings.HasSuffix(lowerLabel, "("+tier+")") {
				slug = base
				effort = tier
				break
			}
		}
		index, found := indices[slug]
		if !found {
			index = len(models)
			indices[slug] = index
			models = append(models, ModelInfo{Model: common.Model{Name: slug}})
		}
		if effort != "" && !slices.Contains(models[index].ReasoningEfforts, effort) {
			models[index].ReasoningEfforts = append(models[index].ReasoningEfforts, effort)
		}
	}
	return models
}

// modelCatalog reads the installed command's authenticated catalog.
func (p *AntigravityCLIProvider) modelCatalog(ctx context.Context, workspace string) ([]ModelInfo, error) {
	output, err := p.output(ctx, workspace, []string{"models"})
	if err != nil {
		return nil, err
	}
	if strings.Contains(strings.ToLower(output), "authentication required") {
		return nil, fmt.Errorf("sign in with agy")
	}
	return parseAntigravityModelCatalog(output), nil
}

// antigravityModelForEffort strips a trailing effort tier when --effort is explicitly set,
// because agy rejects mismatched slug/flag pairs such as --model foo-medium --effort low.
func antigravityModelForEffort(model, effort string) string {
	if effort == "" {
		return model
	}
	for _, tier := range antigravityEffortTiers {
		if base, ok := strings.CutSuffix(model, "-"+tier); ok && base != "" {
			return base
		}
	}
	return model
}

// turnCommand configures only this invocation, preserving the user's CLI settings.
func (p *AntigravityCLIProvider) turnCommand(workspace, model, effort, bridgeURL string, _ int) ([]string, []string, error) {
	if effort != "" && !slices.Contains([]string{"low", "medium", "high", "xhigh", "max"}, effort) {
		return nil, nil, fmt.Errorf("Antigravity CLI does not support effort %s", effort)
	}
	if bridgeURL != "" {
		agentsDir := filepath.Join(workspace, ".agents")
		if err := os.MkdirAll(agentsDir, 0700); err != nil {
			return nil, nil, err
		}
		// Mark Wox's wrapper tools eager so agy registers them directly without requiring read_file
		// to load lazy schema caches from disk.
		mcpConfig, err := json.Marshal(map[string]any{
			"mcpServers": map[string]any{
				"wox": map[string]any{
					"serverUrl": bridgeURL,
					"tools": map[string]any{
						"list_tools": map[string]any{"eager": true},
						"call_tool":  map[string]any{"eager": true},
					},
				},
			},
		})
		if err != nil {
			return nil, nil, err
		}
		if err := os.WriteFile(filepath.Join(agentsDir, "mcp_config.json"), mcpConfig, 0600); err != nil {
			return nil, nil, err
		}
	}

	deny := []string{
		"read_file(*)",
		"write_file(*)",
		"command(*)",
		"read_url(*)",
		"execute_url(*)",
		"unsandboxed(*)",
	}
	allow := []string{}
	if bridgeURL != "" {
		allow = []string{"mcp(wox/*)"}
	} else {
		deny = append(deny, "mcp(*)")
	}
	settingsData, err := json.Marshal(map[string]any{
		"agentMode":               "",
		"toolPermission":          "request-review",
		"allowNonWorkspaceAccess": false,
		"enableTerminalSandbox":   false,
		"disableSlashCommands":    true,
		"permissions": map[string]any{
			"allow": allow,
			"ask":   []string{},
			"deny":  deny,
		},
	})
	if err != nil {
		return nil, nil, err
	}

	// Use --input-format stream-json so the full prompt streams via stdin without hitting OS argv limits.
	args := []string{
		"--input-format", "stream-json",
		"--output-format", "stream-json",
		"--disable-slash-commands",
		"--model", antigravityModelForEffort(model, effort),
		"--settings", string(settingsData),
	}
	if effort != "" {
		args = append(args, "--effort", effort)
	}
	return args, nil, nil
}

// decodeAntigravityLine consumes model output; tool events come from the Wox bridge.
func decodeAntigravityLine(line []byte) (installedEvent, error) {
	if !gjson.ValidBytes(line) {
		return installedEvent{}, fmt.Errorf("Antigravity CLI returned invalid JSON")
	}
	value := gjson.ParseBytes(line)
	event := installedEvent{}

	switch value.Get("event").String() {
	case "step_update":
		step := value.Get("step_update")
		if step.Get("step_type").String() == "agent_response" {
			event.text = step.Get("text_delta").String()
		}
	case "result":
		result := value.Get("result")
		status := result.Get("status").String()
		if status != "SUCCESS" {
			if message := strings.TrimSpace(result.Get("error").String()); message != "" {
				return event, fmt.Errorf("Antigravity CLI: %s", message)
			}
			return event, fmt.Errorf("Antigravity CLI stopped without completing its turn (status=%q)", status)
		}
		event.done = true
	}
	return event, nil
}

// runCLITurn scopes the command's configuration and session to one Wox request.
func (p *AntigravityCLIProvider) runCLITurn(ctx context.Context, workspace string, model common.Model, conversations []common.Conversation, effort, bridgeURL string, maxTurns int, emit func(installedEvent)) error {
	args, env, err := p.turnCommand(workspace, model.Name, effort, bridgeURL, maxTurns)
	if err != nil {
		return err
	}
	inputLine, err := json.Marshal(map[string]any{
		"event":   "user",
		"message": map[string]any{"content": installedPrompt(conversations, bridgeURL)},
	})
	if err != nil {
		return err
	}
	sessionID := ""
	sawText := false
	defer func() {
		if sessionID != "" {
			p.removeSession(ctx, workspace, []string{"conversations", "clean", "--yes", sessionID}, env)
		}
	}()
	return p.runJSONTurn(ctx, workspace, args, env, string(inputLine)+"\n", emit, func(line []byte) (installedEvent, error) {
		value := gjson.ParseBytes(line)
		if sessionID == "" {
			if id := value.Get("conversation_id").String(); id != "" {
				sessionID = id
			} else if id := value.Get("result.conversation_id").String(); id != "" {
				sessionID = id
			}
		}
		if value.Get("event").String() == "step_update" && value.Get("step_update.step_type").String() == "tool" && value.Get("step_update.tool_info.error").Exists() {
			util.GetLogger().Warn(ctx, fmt.Sprintf("AI: CLI provider=agy tool=%.120s failed", value.Get("step_update.tool_name").String()))
		}
		event, err := decodeAntigravityLine(line)
		if err != nil {
			return event, err
		}
		if event.text != "" {
			sawText = true
		} else if event.done && !sawText {
			if response := value.Get("result.response").String(); response != "" {
				event.text = response
			}
		}
		return event, nil
	})
}
