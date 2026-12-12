package ai

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"
	"wox/common"
	"wox/setting"
	"wox/util"
)

const exampleCatalog = `{"id":"openai","models":{"demo":{"id":"demo","type":"chat","name":"Demo","modalities":{"input":["text","image/png"],"output":["text"]},"capabilities":{"reasoning":{"supported":true,"effort":["low","future","low"],"default":{"type":"effort","value":"future"}},"tools":{"supported":false}},"limit":{"context":32768,"input":28000,"output":4096},"api":{"chat-completions":{}}},"other":{"id":"other","type":"embedding"}}}`

// Exercise the HTTP cache without credentials, a listener, or a network connection.
func TestModelCatalogRefresh(t *testing.T) {
	c := modelCatalog{directory: t.TempDir(), shards: util.NewHashMap[string, *catalogShard]()}
	calls := 0
	c.open = func(_ context.Context, url string, headers map[string]string) (*http.Response, error) {
		calls++
		if url != "https://models.dev/experimental/v2.0/providers/openai.json" {
			t.Fatal(url)
		}
		status, body := http.StatusOK, exampleCatalog
		if calls > 1 {
			if headers["If-None-Match"] != "test" || len(headers) != 1 {
				t.Fatal(headers)
			}
			status, body = http.StatusNotModified, ""
		}
		if calls == 3 {
			status, body = http.StatusOK, `{"id":"other","models":{}}`
		}
		return &http.Response{StatusCode: status, Header: http.Header{"Etag": {"test"}}, Body: io.NopCloser(strings.NewReader(body))}, nil
	}
	now := time.Now()
	if changed, err := c.refresh(t.Context(), "openai", now); !changed || err != nil {
		t.Fatal(changed, err)
	}
	c.shards.Clear()
	if !c.restore("openai") {
		t.Fatal("cache not restored")
	}
	if changed, err := c.refresh(t.Context(), "openai", now.Add(time.Hour)); changed || err != nil || calls != 1 {
		t.Fatal("fresh cache fetched")
	}
	if changed, err := c.refresh(t.Context(), "openai", now.Add(catalogTTL)); changed || err != nil || calls != 2 {
		t.Fatal("conditional refresh failed", err)
	}
	if _, err := c.refresh(t.Context(), "openai", now.Add(2*catalogTTL)); err == nil {
		t.Fatal("invalid response accepted")
	}
	c.shards.Clear()
	if !c.restore("openai") {
		t.Fatal("last good file lost")
	}
	got, _ := c.shards.Load("openai")
	m := got.Models["demo"]
	if m.Images != common.Supported || m.Tools != common.Unsupported || m.ContextLimit != 32768 || m.DefaultEffort != "future" || !slices.Equal(m.Efforts, []string{"low", "future"}) || got.Models["other"].Chat != common.Unsupported || !got.Checked.Equal(now.Add(catalogTTL)) {
		t.Fatalf("bad projection %+v", got)
	}
}

// Only exact endpoint and provider matches may gain new request parameters.
func TestCatalogEffortAndEndpointIsolation(t *testing.T) {
	models, err := parseCatalog("openai", []byte(exampleCatalog))
	if err != nil {
		t.Fatal(err)
	}
	old, existed := catalog.shards.Load("openai")
	catalog.shards.Store("openai", &catalogShard{Models: models})
	t.Cleanup(func() {
		if existed {
			catalog.shards.Store("openai", old)
		} else {
			catalog.shards.Delete("openai")
		}
	})
	m := common.Model{Provider: "openai", Name: "demo"}
	for _, host := range []string{"", openAIDefaultHost + "/", "https://api.openai.com.evil.test/v1", openAIDefaultHost + "/proxy"} {
		config := setting.AIProvider{Name: "openai", Host: host}
		official := host == "" || host == openAIDefaultHost+"/"
		info := resolveModel(config, ModelInfo{Model: m})
		if (len(info.ReasoningEfforts) > 0) != official {
			t.Fatalf("bad match %s: %+v", host, info)
		}
		p := NewOpenAIClient(t.Context(), config).(*OpenAIProvider)
		opts := common.ChatOptions{}
		for _, effort := range []string{"", "future"} {
			opts.ReasoningEffort = effort
			body, err := p.buildChatRequestBody(t.Context(), m, nil, nil, nil, opts, true)
			_, sent := body["reasoning_effort"]
			if err != nil || sent != (official && effort != "") {
				t.Fatal(host, body, err)
			}
		}
	}
	// The same endpoint can serve modern, legacy, and dual-protocol models.
	cfg := setting.AIProvider{Name: "openai"}
	entries, err := parseCatalog("openai", []byte(`{"id":"openai","models":{
 "gpt-6.3-astra":{"id":"gpt-6.3-astra","type":"chat","api":{"chat-completions":{},"responses":{}},"capabilities":{"tools":{"supported":true}}},
 "modern":{"id":"modern","type":"chat","api":{"responses":{}}},
 "demo":{"id":"demo","type":"chat","api":{"chat-completions":{}}}
 }}`))
	if err != nil {
		t.Fatal(err)
	}
	catalog.shards.Store("openai", &catalogShard{Models: entries})
	if openAIFormat(cfg, "demo") != common.AIProtocolChatCompletions || openAIFormat(cfg, "modern") != common.AIProtocolResponses || openAIFormat(cfg, "unknown") != common.AIProtocolResponses {
		t.Fatal("incorrect automatic protocol")
	}
	m.Name = "gpt-6.3-astra"
	if info := resolveModel(cfg, ModelInfo{Model: m}); info.Tools != common.Supported {
		t.Fatal("Auto dropped tools on Responses")
	}
	cfg.APIFormat = common.AIProtocolChatCompletions
	if info := resolveModel(cfg, ModelInfo{Model: m}); info.Tools != common.Unsupported {
		t.Fatal("legacy endpoint advertised unsupported tools")
	}
	m.Name = "modern"
	if info := resolveModel(cfg, ModelInfo{Model: m}); info.Chat != common.Unsupported {
		t.Fatal("legacy endpoint advertised a Responses-only model")
	}
	cfg.APIFormat = common.AIProtocolResponses
	if info := resolveModel(cfg, ModelInfo{Model: m}); info.Chat != common.Supported {
		t.Fatal("Responses-only model unavailable")
	}
	m.Name = "demo"
	if info := resolveModel(cfg, ModelInfo{Model: m}); info.Chat != common.Unsupported {
		t.Fatal("Responses exposed a legacy-only model")
	}
	catalog.shards.Store("openai", &catalogShard{Models: models})
	live := resolveModel(setting.AIProvider{Name: "openai"}, ModelInfo{Model: m, ReasoningEfforts: []string{"real"}})
	if !slices.Equal(live.ReasoningEfforts, []string{"real"}) {
		t.Fatal(live)
	}
}

// The OpenRouter API distinguishes omitted effort support from an unrestricted null.
func TestRouterCatalogEffortSemantics(t *testing.T) {
	p := NewOpenRouterProvider(t.Context(), setting.AIProvider{Name: "openrouter"}).(*OpenRouterProvider)
	for _, tc := range []struct {
		raw   string
		count int
	}{{`{}`, 0}, {`{"supported_efforts":null}`, 7}, {`{"supported_efforts":[]}`, 0}, {`{"supported_efforts":["future","none"],"mandatory":true}`, 1}} {
		got, _ := p.options.ModelReasoning(openAIModelObject{Reasoning: json.RawMessage(tc.raw)})
		if got == nil || len(got) != tc.count {
			t.Fatal(tc.raw, got)
		}
	}
}
