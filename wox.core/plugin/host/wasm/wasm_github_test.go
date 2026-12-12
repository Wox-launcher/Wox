package wasm

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"wox/common"
	"wox/plugin"
	"wox/util"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type githubHTTPCall struct {
	Method string
	URL    string
	Body   string
}

type githubBridgeAPI struct {
	*plugin.APIImpl
	inst *plugin.Instance
	t    *testing.T

	mu             sync.Mutex
	settings       map[string]string
	httpCalls      []githubHTTPCall
	openURLs       []string
	copiedTexts    []string
	toasts         []string
	changeQueries  []common.PlainQuery
	refreshCalls   []plugin.RefreshQueryParam
	attentions     []plugin.PushAttentionRequest
	settingHandler func(context.Context, string, string)
	unloadHandler  func(context.Context)
}

func newGithubBridgeAPI(t *testing.T, inst *plugin.Instance, impl *plugin.APIImpl) *githubBridgeAPI {
	return &githubBridgeAPI{
		APIImpl:  impl,
		inst:     inst,
		t:        t,
		settings: make(map[string]string),
	}
}

func (a *githubBridgeAPI) GetTranslation(_ context.Context, key string) string {
	return key
}

func (a *githubBridgeAPI) Log(_ context.Context, level plugin.LogLevel, msg string) {
	a.t.Logf("WASM LOG [%s]: %s", level, msg)
}

func (a *githubBridgeAPI) GetSetting(_ context.Context, key string) string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.settings[key]
}

func (a *githubBridgeAPI) SetSetting(_ context.Context, opt plugin.SetSettingOption) plugin.SetSettingResult {
	a.mu.Lock()
	a.settings[opt.Key] = opt.Value
	cb := a.settingHandler
	a.mu.Unlock()
	if cb != nil {
		cb(context.Background(), opt.Key, opt.Value)
	}
	return plugin.SetSettingResult{Success: true}
}

func (a *githubBridgeAPI) OpenURL(_ context.Context, opt plugin.OpenURLOption) plugin.OpenURLResult {
	if !a.inst.HasCapability(plugin.PluginCapabilityOpenURL) {
		return plugin.OpenURLResult{ErrMsg: "permission denied: open_url capability not declared"}
	}
	a.mu.Lock()
	a.openURLs = append(a.openURLs, opt.URL)
	a.mu.Unlock()
	return plugin.OpenURLResult{Success: true}
}

func (a *githubBridgeAPI) Copy(_ context.Context, params plugin.CopyParams) {
	if !a.inst.HasCapability(plugin.PluginCapabilityClipboardWrite) {
		return
	}
	a.mu.Lock()
	a.copiedTexts = append(a.copiedTexts, params.Text)
	a.mu.Unlock()
}

func (a *githubBridgeAPI) ShowToastMsg(_ context.Context, opt plugin.ShowToastMsgOption) plugin.ShowToastMsgResult {
	a.mu.Lock()
	a.toasts = append(a.toasts, opt.Message)
	a.mu.Unlock()
	return plugin.ShowToastMsgResult{Success: true}
}

func (a *githubBridgeAPI) ChangeQuery(_ context.Context, query common.PlainQuery) {
	a.mu.Lock()
	a.changeQueries = append(a.changeQueries, query)
	a.mu.Unlock()
}

func (a *githubBridgeAPI) RefreshQuery(_ context.Context, param plugin.RefreshQueryParam) {
	a.mu.Lock()
	a.refreshCalls = append(a.refreshCalls, param)
	a.mu.Unlock()
}

func (a *githubBridgeAPI) PushAttention(_ context.Context, req plugin.PushAttentionRequest) {
	a.mu.Lock()
	a.attentions = append(a.attentions, req)
	a.mu.Unlock()
}

func (a *githubBridgeAPI) OnSettingChanged(_ context.Context, cb func(context.Context, string, string)) {
	a.mu.Lock()
	a.settingHandler = cb
	a.mu.Unlock()
}

func (a *githubBridgeAPI) OnUnload(_ context.Context, cb func(context.Context)) {
	a.mu.Lock()
	a.unloadHandler = cb
	a.mu.Unlock()
}

func (a *githubBridgeAPI) OnLeavePluginQuery(_ context.Context, _ func(context.Context)) {}
func (a *githubBridgeAPI) OnDeepLink(_ context.Context, _ func(context.Context, map[string]string)) {
}
func (a *githubBridgeAPI) OnMRURestore(_ context.Context, _ func(context.Context, plugin.MRUData) (*plugin.QueryResult, error)) {
}

func (a *githubBridgeAPI) HttpFetch(_ context.Context, opt plugin.HttpFetchOption) plugin.HttpFetchResult {
	method := strings.ToUpper(strings.TrimSpace(opt.Method))
	if method == "" {
		method = http.MethodGet
	}

	a.mu.Lock()
	a.httpCalls = append(a.httpCalls, githubHTTPCall{
		Method: method,
		URL:    opt.URL,
		Body:   opt.Body,
	})
	a.mu.Unlock()

	switch {
	case method == http.MethodGet && opt.URL == "https://api.github.com/user":
		return plugin.HttpFetchResult{
			Success:    true,
			StatusCode: 200,
			Body:       `{"login":"alice","avatar_url":"https://avatars.example.com/alice.png"}`,
		}

	case method == http.MethodGet && strings.HasPrefix(opt.URL, "https://api.github.com/search/issues"):
		if strings.Contains(opt.URL, "assignee%3Aalice") || strings.Contains(opt.URL, "assignee:alice") {
			return plugin.HttpFetchResult{
				Success:    true,
				StatusCode: 200,
				Body: `{
					"items": [{
						"id": 1001,
						"number": 42,
						"title": "Fix WASM issue query",
						"body": "Initial issue body",
						"state": "open",
						"html_url": "https://github.com/owner/repo/issues/42",
						"repository_url": "https://api.github.com/repos/owner/repo",
						"comments": 1,
						"created_at": "2026-12-01T10:00:00Z",
						"updated_at": "2026-12-05T10:00:00Z",
						"user": {"login":"bob","avatar_url":"https://avatars.example.com/bob.png"},
						"assignees": [{"login":"alice","avatar_url":"https://avatars.example.com/alice.png"}],
						"labels": [{"name":"bug","color":"d73a4a"}]
					}]
				}`,
			}
		}
		return plugin.HttpFetchResult{Success: true, StatusCode: 200, Body: `{"items":[]}`}

	case method == http.MethodGet && opt.URL == "https://api.github.com/repos/owner/repo/issues/42":
		return plugin.HttpFetchResult{
			Success:    true,
			StatusCode: 200,
			Body: `{
				"id": 1001,
				"number": 42,
				"title": "Fix WASM issue query",
				"body": "Detailed issue description",
				"state": "open",
				"html_url": "https://github.com/owner/repo/issues/42",
				"repository_url": "https://api.github.com/repos/owner/repo",
				"comments": 1,
				"created_at": "2026-12-01T10:00:00Z",
				"updated_at": "2026-12-05T10:00:00Z",
				"user": {"login":"bob","avatar_url":"https://avatars.example.com/bob.png"},
				"assignees": [{"login":"alice","avatar_url":"https://avatars.example.com/alice.png"}],
				"labels": [{"name":"bug","color":"d73a4a"}]
			}`,
		}

	case method == http.MethodGet && strings.HasPrefix(opt.URL, "https://api.github.com/repos/owner/repo/issues/42/comments"):
		return plugin.HttpFetchResult{
			Success:    true,
			StatusCode: 200,
			Body: `[{
				"id": 9001,
				"body": "Looks good in WASM!",
				"created_at": "2026-12-05T11:00:00Z",
				"user": {"login":"carol","avatar_url":"https://avatars.example.com/carol.png"}
			}]`,
		}

	case method == http.MethodGet && strings.HasPrefix(opt.URL, "https://api.github.com/notifications"):
		return plugin.HttpFetchResult{
			Success:    true,
			StatusCode: 200,
			Body: `[
				{
					"id": "t-1",
					"unread": true,
					"reason": "mention",
					"updated_at": "2026-12-05T12:00:00Z",
					"subject": {
						"type": "Issue",
						"title": "Unread issue thread",
						"url": "https://api.github.com/repos/owner/repo/issues/42"
					},
					"repository": {"full_name": "owner/repo", "html_url": "https://github.com/owner/repo"}
				},
				{
					"id": "t-2",
					"unread": false,
					"reason": "review_requested",
					"updated_at": "2026-12-04T12:00:00Z",
					"subject": {
						"type": "PullRequest",
						"title": "Read PR thread",
						"url": "https://api.github.com/repos/other/repo/pulls/7"
					},
					"repository": {"full_name": "other/repo", "html_url": "https://github.com/other/repo"}
				}
			]`,
		}

	case method == http.MethodPatch && opt.URL == "https://api.github.com/notifications/threads/t-1":
		return plugin.HttpFetchResult{Success: true, StatusCode: 205}

	case method == http.MethodGet && strings.HasPrefix(opt.URL, "https://api.github.com/user/starred"):
		return plugin.HttpFetchResult{
			Success:    true,
			StatusCode: 200,
			Body: `[
				{
					"starred_at": "2026-12-05T09:00:00Z",
					"repo": {
						"id": 501,
						"name": "repo-a",
						"full_name": "owner/repo-a",
						"description": "Fast Rust plugin",
						"language": "Rust",
						"stargazers_count": 120,
						"html_url": "https://github.com/owner/repo-a",
						"owner": {"login":"owner","avatar_url":"https://avatars.example.com/owner.png"}
					}
				},
				{
					"starred_at": "2026-12-01T09:00:00Z",
					"repo": {
						"id": 502,
						"name": "repo-b",
						"full_name": "owner/repo-b",
						"description": "Go backend",
						"language": "Go",
						"stargazers_count": 340,
						"html_url": "https://github.com/owner/repo-b",
						"owner": {"login":"owner","avatar_url":"https://avatars.example.com/owner.png"}
					}
				}
			]`,
		}

	case method == http.MethodPost && opt.URL == "https://api.github.com/graphql":
		if strings.Contains(opt.Body, "StarListItems") {
			return plugin.HttpFetchResult{
				Success:    true,
				StatusCode: 200,
				Body: `{
					"data": {
						"node": {
							"items": {
								"pageInfo": {"hasNextPage": false, "endCursor": null},
								"nodes": [{
									"databaseId": 501,
									"name": "repo-a",
									"nameWithOwner": "owner/repo-a",
									"description": "Fast Rust plugin",
									"url": "https://github.com/owner/repo-a",
									"stargazerCount": 120,
									"primaryLanguage": {"name": "Rust"},
									"owner": {"login":"owner","avatarUrl":"https://avatars.example.com/owner.png"}
								}]
							}
						}
					}
				}`,
			}
		}
		return plugin.HttpFetchResult{
			Success:    true,
			StatusCode: 200,
			Body: `{
				"data": {
					"viewer": {
						"login": "alice",
						"lists": {
							"pageInfo": {"hasNextPage": false, "endCursor": null},
							"nodes": [{
								"id": "list-1",
								"name": "Favorites",
								"description": "Top picks",
								"slug": "favorites",
								"isPrivate": false,
								"items": {"totalCount": 1}
							}]
						}
					}
				}
			}`,
		}

	default:
		return plugin.HttpFetchResult{
			Success:    false,
			StatusCode: 404,
			ErrMsg:     "unmocked URL: " + method + " " + opt.URL,
		}
	}
}

func (a *githubBridgeAPI) HttpFetchBatch(_ context.Context, opt plugin.HttpFetchBatchOption) plugin.HttpFetchBatchResult {
	results := make([]plugin.HttpFetchResult, 0, len(opt.Requests))
	for _, req := range opt.Requests {
		results = append(results, a.HttpFetch(context.Background(), req))
	}
	return plugin.HttpFetchBatchResult{
		Success: true,
		Results: results,
	}
}

func (a *githubBridgeAPI) countCalls(substr string) int {
	a.mu.Lock()
	defer a.mu.Unlock()
	count := 0
	for _, c := range a.httpCalls {
		if strings.Contains(c.URL, substr) {
			count++
		}
	}
	return count
}

func TestWasmGithubEndToEnd(t *testing.T) {
	pluginDir, err := filepath.Abs(filepath.Join("..", "..", "..", "..", "..", "Wox.Plugin.Github"))
	require.NoError(t, err)
	wasmPath := filepath.Join(pluginDir, "plugin.wasm")
	if _, statErr := os.Stat(wasmPath); os.IsNotExist(statErr) {
		t.Skipf("GitHub WASM artifact not built at %s", wasmPath)
	}

	tmpHome := t.TempDir()
	t.Setenv("HOME", tmpHome)
	require.NoError(t, util.GetLocation().Init())

	metaRaw, err := os.ReadFile(filepath.Join(pluginDir, "plugin.json"))
	require.NoError(t, err)
	var meta plugin.Metadata
	require.NoError(t, json.Unmarshal(metaRaw, &meta))
	meta.Directory = pluginDir

	ctx := context.Background()
	inst := &plugin.Instance{Metadata: meta}
	bridge := newGithubBridgeAPI(t, inst, plugin.NewAPI(inst).(*plugin.APIImpl))

	host := newWasmHost()
	require.NoError(t, host.Start(ctx))
	defer host.Stop(ctx)

	loaded, err := host.LoadPlugin(ctx, meta, pluginDir)
	require.NoError(t, err)
	wp := loaded.(*WasmPlugin)

	wp.Init(ctx, plugin.InitParams{
		API:             bridge,
		PluginDirectory: pluginDir,
	})
	require.NotNil(t, bridge.settingHandler)
	require.NotNil(t, bridge.unloadHandler)

	// 1. Missing token returns setup result + home results.
	setupRes := wp.Query(ctx, plugin.Query{
		Id:             "q-setup",
		SessionId:      "s1",
		Type:           plugin.QueryTypeInput,
		TriggerKeyword: "gh",
		Search:         "",
	})
	require.False(t, setupRes.QueryFailed)
	require.GreaterOrEqual(t, len(setupRes.Results), 5)
	assert.Equal(t, "setup_token_required_title", setupRes.Results[0].Title)

	// Configure PAT via SetSetting so OnSettingChanged fires too.
	bridge.SetSetting(ctx, plugin.SetSettingOption{
		Key:   "personalAccessToken",
		Value: "ghp_test_token",
	})

	// 2. Issues command queries mocked GitHub API, returns open issues + refinements + 0.0 preview width + WebView preview.
	issuesRes := wp.Query(ctx, plugin.Query{
		Id:             "q-issues",
		SessionId:      "s1",
		Type:           plugin.QueryTypeInput,
		TriggerKeyword: "gh",
		Command:        "issues",
		Search:         "",
	})
	require.False(t, issuesRes.QueryFailed)
	require.NotNil(t, issuesRes.Layout.ResultPreviewWidthRatio)
	assert.InDelta(t, 0.0, *issuesRes.Layout.ResultPreviewWidthRatio, 0.001)
	require.Len(t, issuesRes.Refinements, 2)
	assert.Equal(t, "issue_state", issuesRes.Refinements[0].Id)
	assert.Equal(t, "issue_sort", issuesRes.Refinements[1].Id)
	require.Len(t, issuesRes.Results, 1)
	assert.Equal(t, "Fix WASM issue query", issuesRes.Results[0].Title)
	assert.Equal(t, plugin.WoxPreviewTypeWebView, issuesRes.Results[0].Preview.PreviewType)
	assert.Contains(t, issuesRes.Results[0].Preview.PreviewData, "Initial issue body")

	// 3. Issue detail query (QueryHint block owner/repo#42) fetches issue + comments and renders HTML preview with comments.
	detailRes := wp.Query(ctx, plugin.Query{
		Id:             "q-issue-detail",
		SessionId:      "s1",
		Type:           plugin.QueryTypeInput,
		TriggerKeyword: "gh",
		Command:        "issues",
		Search:         "owner/repo#42",
		QueryHint: &common.QueryHint{
			Elements: []common.QueryElement{
				{Id: "command", Kind: common.QueryElementText, Text: "gh issues "},
				{Id: "gh:issue-ref", Kind: common.QueryElementBlock, Value: "owner/repo#42"},
			},
		},
	})
	require.False(t, detailRes.QueryFailed)
	require.Len(t, detailRes.Results, 1)
	assert.Contains(t, detailRes.Results[0].Preview.PreviewData, "Detailed issue description")
	assert.Contains(t, detailRes.Results[0].Preview.PreviewData, "Looks good in WASM!")

	// 4. Notifications command + refinements + mark_as_read action.
	notifRes := wp.Query(ctx, plugin.Query{
		Id:             "q-notif",
		SessionId:      "s1",
		Type:           plugin.QueryTypeInput,
		TriggerKeyword: "gh",
		Command:        "notifications",
		Search:         "",
	})
	require.False(t, notifRes.QueryFailed)
	require.Len(t, notifRes.Results, 2)
	assert.Equal(t, "Unread issue thread", notifRes.Results[0].Title)
	require.Len(t, notifRes.Refinements, 3)
	assert.Equal(t, "notification_unread", notifRes.Refinements[0].Id)
	assert.Equal(t, "notification_type", notifRes.Refinements[1].Id)
	assert.Equal(t, "notification_repo", notifRes.Refinements[2].Id)

	var markReadActionID string
	for _, act := range notifRes.Results[0].Actions {
		if strings.HasSuffix(act.Id, ":mark-read") {
			markReadActionID = act.Id
			break
		}
	}
	require.NotEmpty(t, markReadActionID)
	wp.CreateActionProxy(markReadActionID)(ctx, plugin.ActionContext{
		ResultId: notifRes.Results[0].Id,
	})
	assert.Equal(t, 1, bridge.countCalls("/notifications/threads/t-1"))
	bridge.mu.Lock()
	refreshCount := len(bridge.refreshCalls)
	bridge.mu.Unlock()
	assert.GreaterOrEqual(t, refreshCount, 1)

	// 5. Starred command syncs via REST into SQLite cache and serves subsequent query without refetching.
	starredRes1 := wp.Query(ctx, plugin.Query{
		Id:             "q-starred-1",
		SessionId:      "s1",
		Type:           plugin.QueryTypeInput,
		TriggerKeyword: "gh",
		Command:        "starred",
		Search:         "",
	})
	require.False(t, starredRes1.QueryFailed)
	require.Len(t, starredRes1.Results, 2)
	starredCallsAfterFirst := bridge.countCalls("/user/starred")
	assert.Equal(t, 1, starredCallsAfterFirst)

	starredRes2 := wp.Query(ctx, plugin.Query{
		Id:             "q-starred-2",
		SessionId:      "s1",
		Type:           plugin.QueryTypeInput,
		TriggerKeyword: "gh",
		Command:        "starred",
		Search:         "repo-a",
	})
	require.False(t, starredRes2.QueryFailed)
	require.Len(t, starredRes2.Results, 1)
	assert.Equal(t, "owner/repo-a", starredRes2.Results[0].Title)
	assert.Equal(t, starredCallsAfterFirst, bridge.countCalls("/user/starred"))

	// 6. Lists command calls GraphQL, lists star lists, and resolves list items with list_sort refinement.
	listsRes := wp.Query(ctx, plugin.Query{
		Id:             "q-lists",
		SessionId:      "s1",
		Type:           plugin.QueryTypeInput,
		TriggerKeyword: "gh",
		Command:        "lists",
		Search:         "",
	})
	require.False(t, listsRes.QueryFailed)
	require.Len(t, listsRes.Results, 1)
	assert.Equal(t, "Favorites", listsRes.Results[0].Title)

	listItemsRes := wp.Query(ctx, plugin.Query{
		Id:             "q-list-items",
		SessionId:      "s1",
		Type:           plugin.QueryTypeInput,
		TriggerKeyword: "gh",
		Command:        "lists",
		Search:         "Favorites",
		QueryHint: &common.QueryHint{
			Elements: []common.QueryElement{
				{Id: "command", Kind: common.QueryElementText, Text: "gh lists "},
				{Id: "gh:list-name", Kind: common.QueryElementBlock, Value: "Favorites"},
			},
		},
	})
	require.False(t, listItemsRes.QueryFailed)
	require.Len(t, listItemsRes.Refinements, 1)
	assert.Equal(t, "list_sort", listItemsRes.Refinements[0].Id)
	require.Len(t, listItemsRes.Results, 1)
	assert.Equal(t, "owner/repo-a", listItemsRes.Results[0].Title)

	// 7. RunScheduled("poll_notifications") calls PushAttention with unread count.
	require.NoError(t, wp.RunScheduled(plugin.WithBackgroundSchedule(ctx), "poll_notifications"))
	bridge.mu.Lock()
	attentions := append([]plugin.PushAttentionRequest(nil), bridge.attentions...)
	bridge.mu.Unlock()
	require.Len(t, attentions, 1)
	assert.Equal(t, "notifications-unread", attentions[0].Key)
	assert.Equal(t, "gh notifications ", attentions[0].Action.Query)
}
