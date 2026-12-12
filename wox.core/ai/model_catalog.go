package ai

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"wox/common"
	"wox/network"
	"wox/setting"
	"wox/util"
)

// Only reviewed endpoints can use the public provider's metadata. In particular,
// an OpenAI-compatible gateway can expose different capabilities under the same ID.
func catalogID(p setting.AIProvider) string {
	var id, host string
	switch p.Name {
	case "openai":
		id, host = "openai", openAIDefaultHost
	case "openrouter":
		id, host = "openrouter", openRouterDefaultHost
	case "google":
		id, host = "google", googleDefaultHost
	case "siliconflow":
		id, host = "siliconflow-cn", siliconFlowDefaultHost
	case "groq":
		id, host = "groq", groqDefaultHost
	case "deepseek":
		id, host = "deepseek", deepSeekDefaultHost
	case "ollama cloud":
		id, host = "ollama-cloud", ollamaCloudDefaultHost
	default:
		return ""
	}
	if h := strings.TrimSpace(p.Host); h != "" && strings.TrimRight(h, "/") != strings.TrimRight(host, "/") {
		return ""
	}
	return id
}

const (
	catalogTTL      = 24 * time.Hour
	maxCatalogBytes = 8 << 20
)

// Persist only the validated projection. The upstream schema is experimental,
// and URLs, SDK hints and request overrides never belong in a provider request.
type catalogShard struct {
	ID      string
	ETag    string
	Checked time.Time
	Models  map[string]catalogEntry
}

type catalogEntry struct {
	ChatCompletions, Responses bool
	common.ModelCapabilities
	Efforts       []string
	DefaultEffort string
}

type modelCatalog struct {
	shards    *util.HashMap[string, *catalogShard]
	wake      chan struct{}
	directory string
	open      func(context.Context, string, map[string]string) (*http.Response, error)
}

var catalog = &modelCatalog{
	shards: util.NewHashMap[string, *catalogShard](),
	wake:   make(chan struct{}, 1),
	open:   util.HttpOpenWithHeaders,
}

// StartModelCatalog runs one writer for disk and memory. Model selection, chat
// and command execution never wait on the public directory.
func StartModelCatalog(ctx context.Context, changed func()) {
	catalog.directory = filepath.Join(util.GetLocation().GetCacheDirectory(), "models.dev", "v2-protocols")
	util.Go(ctx, "AI model catalog", func() {
		ticker := time.NewTicker(15 * time.Minute)
		defer ticker.Stop()
		for {
			// Coalesce configuration changes already reflected in the snapshot below.
			select {
			case <-catalog.wake:
			default:
			}
			providers := liveModels.Load().providers
			var ids []string
			for _, p := range providers {
				if id := catalogID(p.AIProvider); id != "" && !slices.Contains(ids, id) {
					ids = append(ids, id)
				}
			}
			// Publish every cached provider before the first network request.
			dirty := false
			for _, id := range ids {
				if _, ok := catalog.shards.Load(id); !ok && catalog.restore(id) {
					dirty = true
				}
			}
			if dirty {
				changed()
			}
			for _, id := range ids {
				if network.IsOffline() || ctx.Err() != nil {
					break
				}
				updated, err := catalog.refresh(ctx, id, time.Now())
				if err != nil {
					util.GetLogger().Warn(ctx, fmt.Sprintf("AI model catalog refresh failed for %s: %T", id, err))
				}
				if updated {
					changed()
				}
			}
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			case <-catalog.wake:
			}
		}
	})
}

// restore accepts stale data so an offline launch can use the last successful refresh.
func (c *modelCatalog) restore(id string) bool {
	f, err := os.Open(filepath.Join(c.directory, id+".json"))
	if err != nil {
		return false
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxCatalogBytes+1))
	var shard catalogShard
	if err != nil || len(data) > maxCatalogBytes || json.Unmarshal(data, &shard) != nil || shard.ID != id || len(shard.Models) == 0 {
		return false
	}
	c.shards.Store(id, &shard)
	return true
}

// refresh commits a whole immutable replacement only after validating the response.
func (c *modelCatalog) refresh(ctx context.Context, id string, now time.Time) (bool, error) {
	previous, ok := c.shards.Load(id)
	headers := map[string]string{}
	if ok {
		if age := now.Sub(previous.Checked); age >= 0 && age < catalogTTL {
			return false, nil
		}
		if previous.ETag != "" {
			headers["If-None-Match"] = previous.ETag
		}
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	resp, err := c.open(ctx, "https://models.dev/experimental/v2.0/providers/"+id+".json", headers)
	if err != nil {
		return false, err
	}
	defer resp.Body.Close()
	next := catalogShard{ID: id, Checked: now, ETag: resp.Header.Get("ETag")}
	switch {
	case resp.StatusCode == http.StatusNotModified && ok:
		next.Models = previous.Models
		next.ETag = previous.ETag
	case resp.StatusCode == http.StatusOK:
		raw, readErr := io.ReadAll(io.LimitReader(resp.Body, maxCatalogBytes+1))
		if readErr != nil {
			return false, readErr
		}
		if len(raw) > maxCatalogBytes {
			return false, errors.New("oversized model catalog")
		}
		next.Models, err = parseCatalog(id, raw)
		if err != nil {
			return false, err
		}
	default:
		return false, fmt.Errorf("unexpected model catalog status %d", resp.StatusCode)
	}
	c.shards.Store(id, &next)
	return resp.StatusCode == http.StatusOK, c.persist(&next)
}

// persist uses a sibling temporary file so interrupted writes leave the previous cache intact.
func (c *modelCatalog) persist(shard *catalogShard) error {
	if err := os.MkdirAll(c.directory, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(c.directory, ".catalog-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	err = json.NewEncoder(f).Encode(shard)
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), filepath.Join(c.directory, shard.ID+".json"))
}

// catalogModel includes only fields used by Wox. Protocol URLs from the catalog are never used.
type catalogModel struct {
	ID, Name, Type, Status string
	Modalities             struct{ Input, Output []string }
	Limit                  struct{ Context, Input, Output int }
	API                    map[string]json.RawMessage
	Capabilities           struct {
		Reasoning struct {
			Supported, Toggle *bool
			Effort            []string
			Default           struct {
				Type  string
				Value json.RawMessage
			}
		}
		Tools struct{ Supported *bool }
	}
}

// parseCatalog keeps unknown fields distinct from explicit capability denials.
func parseCatalog(id string, raw []byte) (map[string]catalogEntry, error) {
	var data struct {
		ID     string
		Models map[string]catalogModel
	}
	if err := json.Unmarshal(raw, &data); err != nil {
		return nil, err
	}
	if data.ID != id || len(data.Models) == 0 {
		return nil, errors.New("invalid model catalog")
	}
	entries := make(map[string]catalogEntry, len(data.Models))
	for key, m := range data.Models {
		if key == "" || key != m.ID || m.Type == "" {
			return nil, errors.New("invalid catalog model")
		}
		entry := catalogEntry{}
		entry.DisplayName = m.Name
		entry.Deprecated = m.Status == "deprecated"
		entry.ChatCompletions = m.API[string(common.AIProtocolChatCompletions)] != nil
		entry.Responses = id == "openai" && m.API[string(common.AIProtocolResponses)] != nil
		if m.Type != "chat" || len(m.Modalities.Output) > 0 && !slices.Contains(m.Modalities.Output, "text") || len(m.API) > 0 && !entry.ChatCompletions && !entry.Responses {
			entry.Chat = common.Unsupported
			entries[key] = entry
			continue
		}
		if !entry.ChatCompletions && !entry.Responses {
			continue
		}
		entry.Chat = common.Supported
		entry.ContextLimit = max(0, m.Limit.Context)
		entry.InputLimit = max(0, m.Limit.Input)
		entry.OutputLimit = max(0, m.Limit.Output)
		if len(m.Modalities.Input) > 0 {
			entry.Images = common.Supports(slices.ContainsFunc(m.Modalities.Input, func(v string) bool { return v == "image" || strings.HasPrefix(v, "image/") }))
		}
		if tools := m.Capabilities.Tools.Supported; tools != nil {
			entry.Tools = common.Supports(*tools)
		}
		reasoning := m.Capabilities.Reasoning
		if reasoning.Supported != nil {
			entry.Reasoning = common.Supports(*reasoning.Supported)
			entry.ThinkingToggle = common.Supports(*reasoning.Supported && reasoning.Toggle != nil && *reasoning.Toggle)
			if *reasoning.Supported {
				for _, level := range reasoning.Effort {
					if validEffort(level) && !slices.Contains(entry.Efforts, level) {
						entry.Efforts = append(entry.Efforts, level)
					}
				}
				var def string
				if reasoning.Default.Type == "effort" && json.Unmarshal(reasoning.Default.Value, &def) == nil && slices.Contains(entry.Efforts, def) {
					entry.DefaultEffort = def
				}
			}
		}
		entries[key] = entry
	}
	if len(entries) == 0 {
		return nil, errors.New("empty model catalog")
	}
	return entries, nil
}

// Keep new provider levels verbatim, but never accept control characters as options.
func validEffort(level string) bool {
	return len(level) > 0 && len(level) <= 64 && !strings.ContainsAny(level, " \t\n\r\x00")
}
