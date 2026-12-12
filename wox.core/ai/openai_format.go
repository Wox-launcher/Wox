package ai

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"
	"wox/common"
	"wox/setting"
	"wox/util"
)

// Probe results are local to the account, endpoint and model. Never put a
// credential or gateway URL in a cache key that can be displayed or logged.
type formatProbeKey struct {
	provider [32]byte
	model    string
}

type formatPreference struct {
	format  common.AIProtocol
	expires time.Time
}

var testedFormats = util.NewHashMap[formatProbeKey, formatPreference]()

// Canonicalize defaults so a test before Save also applies to the saved row.
func providerProbeID(p setting.AIProvider) [32]byte {
	host := strings.TrimRight(strings.TrimSpace(p.Host), "/")
	if host == "" {
		host = openAIDefaultHost
	}
	parts, _ := json.Marshal([]string{string(p.Name), p.Alias, host, strings.TrimSpace(p.ApiKey)})
	return sha256.Sum256(parts)
}

func testedFormat(provider [32]byte, model string) common.AIProtocol {
	if result, ok := testedFormats.Load(formatProbeKey{provider, model}); ok && time.Now().Before(result.expires) {
		return result.format
	}
	return common.AIProtocolAuto
}

// Decide before sending anything. A failed generation may already have
// incurred charges or executed a tool, so never retry it on another protocol.
func openAIFormat(p setting.AIProvider, model string) common.AIProtocol {
	if p.Name != "openai" {
		return common.AIProtocolChatCompletions
	}
	return selectOpenAIFormat(p, providerProbeID(p), model)
}

// Offline lookups use the same connection fingerprint without retaining API keys.
func selectOpenAIFormat(p setting.AIProvider, probeID [32]byte, model string) common.AIProtocol {
	if p.APIFormat != common.AIProtocolAuto {
		return p.APIFormat
	}
	if tested := testedFormat(probeID, model); tested != common.AIProtocolAuto {
		return tested
	}
	if catalogID(p) == "openai" {
		if shard, ok := catalog.shards.Load("openai"); ok {
			if entry := shard.Models[model]; entry.ChatCompletions && !entry.Responses {
				return common.AIProtocolChatCompletions
			}
		}
		return common.AIProtocolResponses
	}
	return common.AIProtocolChatCompletions
}

// OpenAIFormatProbe only reports confirmed support. A parameter rejection or
// a timeout does not prove that the service lacks an endpoint.
type OpenAIFormatProbe struct {
	Responses, ChatCompletions common.Capability
	Preferred                  common.AIProtocol
}

// ProbeFormats is only called for an explicit test with a user-supplied model.
// Auto tries both endpoints. A pinned format must never contact the other one.
func (p *OpenAIProvider) ProbeFormats(ctx context.Context, model string) (OpenAIFormatProbe, error) {
	var result OpenAIFormatProbe
	var firstErr error
	for _, format := range []common.AIProtocol{common.AIProtocolResponses, common.AIProtocolChatCompletions} {
		if p.connectContext.APIFormat != common.AIProtocolAuto && p.connectContext.APIFormat != format {
			continue
		}
		checkCtx, cancel := context.WithTimeout(ctx, 12*time.Second)
		err := p.probeFormat(checkCtx, model, format)
		cancel()
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			if ctx.Err() != nil {
				return result, ctx.Err()
			}
			continue
		}
		if format == common.AIProtocolResponses {
			result.Responses = common.Supported
		} else {
			result.ChatCompletions = common.Supported
		}
		if result.Preferred == common.AIProtocolAuto {
			result.Preferred = format
		}
	}
	if result.Preferred == common.AIProtocolAuto {
		if firstErr == nil {
			firstErr = errors.New("invalid OpenAI API format")
		}
		return result, firstErr
	}
	if p.connectContext.APIFormat == common.AIProtocolAuto {
		testedFormats.Store(formatProbeKey{providerProbeID(p.connectContext), model}, formatPreference{result.Preferred, time.Now().Add(catalogTTL)})
	}
	return result, nil
}

// Verify the response shape too. Some gateways return HTTP 200 with a generic
// error or an HTML landing page for unknown routes.
func (p *OpenAIProvider) probeFormat(ctx context.Context, model string, format common.AIProtocol) error {
	var reply struct {
		Status  string             `json:"status"`
		Choices []json.RawMessage  `json:"choices"`
		Output  []json.RawMessage  `json:"output"`
		Error   *openAIStreamError `json:"error"`
	}
	endpoint := "chat/completions"
	body := map[string]any{"model": model, "messages": []openAIChatMessage{{Role: "user", Content: "Reply OK"}}, "max_completion_tokens": 16}
	if format == common.AIProtocolResponses {
		endpoint = "responses"
		body = map[string]any{"model": model, "input": "Reply OK", "store": false, "max_output_tokens": 16}
	}
	data, err := json.Marshal(body)
	if err != nil {
		return err
	}
	resp, err := p.requestWithRetries(ctx, http.MethodPost, endpoint, nil, data, "application/json", 0)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if err := json.NewDecoder(resp.Body).Decode(&reply); err != nil {
		return err
	}
	if reply.Error == nil {
		if format == common.AIProtocolChatCompletions && len(reply.Choices) > 0 {
			return nil
		}
		if format == common.AIProtocolResponses && reply.Output != nil && (reply.Status == "completed" || reply.Status == "incomplete") {
			return nil
		}
	}
	return errors.New("unexpected response to API format probe")
}
