package developerapi

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"wox/common"
	"wox/plugin"
	"wox/setting"
	"wox/util"
)

const handleLifetime = 60 * time.Second

// Slots bound both in-flight queries and retained action callbacks. A revoked
// pool has its own lifetime, so old credentials cannot publish new handles.
type queryPool struct {
	ctx      context.Context
	cancel   context.CancelFunc
	slots    chan struct{}
	sessions *util.HashMap[string, *session]
}

type session struct {
	id      string
	handles []actionHandle
	expires time.Time
	mu      sync.Mutex
}

type actionHandle struct {
	resultID, actionID string
	interactive        bool
}

type action struct {
	ID                  string `json:"id"`
	Name                string `json:"name"`
	IsDefault           bool   `json:"isDefault"`
	RequiresInteraction bool   `json:"requiresInteraction"`
}

type content struct {
	Type string `json:"type"`
	Data string `json:"data"`
}

type result struct {
	ID       string   `json:"id"`
	PluginID string   `json:"pluginId"`
	Title    string   `json:"title"`
	Subtitle string   `json:"subtitle"`
	Score    int64    `json:"score"`
	Preview  *content `json:"preview,omitempty"`
	Icon     *content `json:"icon,omitempty"`
	Actions  []action `json:"actions"`
}

func newQueryPool() *queryPool {
	ctx, cancel := context.WithCancel(context.Background())
	return &queryPool{ctx: ctx, cancel: cancel, slots: make(chan struct{}, 64), sessions: util.NewHashMap[string, *session]()}
}

func (p *queryPool) close() {
	p.cancel()
	for _, id := range p.sessions.Keys() {
		go p.expire(id)
	}
}

// Expiration and explicit revocation race safely, including a running action.
func (p *queryPool) expire(id string) {
	s, ok := p.sessions.LoadAndDelete(id)
	if !ok {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	plugin.GetPluginManager().ClearSessionState(util.WithSessionContext(util.NewTraceContext(), s.id), s.id)
	<-p.slots
}

// Export only self-contained content. Raw host callbacks, file references and
// WebView documents stay in the query cache.
func exportResult(row plugin.QueryResultUI, pluginID string) result {
	out := result{ID: row.Id, PluginID: pluginID, Title: row.Title, Subtitle: row.SubTitle, Score: row.Score, Actions: []action{}}
	switch row.Preview.PreviewType {
	case plugin.WoxPreviewTypeText, plugin.WoxPreviewTypeMarkdown:
		out.Preview = &content{row.Preview.PreviewType, row.Preview.PreviewData}
	}
	switch row.Icon.ImageType {
	case common.WoxImageTypeEmoji, common.WoxImageTypeBase64, common.WoxImageTypeSvg:
		out.Icon = &content{row.Icon.ImageType, row.Icon.ImageData}
	}
	for _, a := range row.Actions {
		out.Actions = append(out.Actions, action{a.Id, a.Name, a.IsDefault, a.Type == plugin.QueryResultActionTypeForm})
	}
	return out
}

func (p *queryPool) query(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Query     string           `json:"query"`
		QueryText string           `json:"queryText"`
		QueryType plugin.QueryType `json:"queryType"`
		Limit     int              `json:"limit"`
		Timeout   int              `json:"timeoutMs"`
	}
	if !decode(r, &in) || in.Query != "" && in.QueryText != "" || in.QueryType != "" && in.QueryType != plugin.QueryTypeInput {
		fail(w, 400, "invalidQuery")
		return
	}
	if in.Query == "" {
		in.Query = in.QueryText
	}
	if strings.TrimSpace(in.Query) == "" || in.Timeout < 0 || in.Timeout > 15000 || in.Limit < 0 || in.Limit > 1000 {
		fail(w, 400, "invalidQuery")
		return
	}
	if in.Timeout == 0 {
		in.Timeout = 5000
	}
	if in.Limit == 0 {
		in.Limit = setting.GetSettingManager().GetWoxSetting(r.Context()).MaxResultCount.Get()
	}
	select {
	case p.slots <- struct{}{}:
	default:
		fail(w, 429, "tooManyQueries")
		return
	}
	id := uuid.NewString()
	s := &session{id: "api-" + id}
	s.mu.Lock()
	p.sessions.Store(id, s)
	keep := false
	defer func() {
		s.mu.Unlock()
		if !keep {
			p.expire(id)
		}
	}()
	if p.ctx.Err() != nil {
		fail(w, 410, "expired")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), time.Duration(in.Timeout)*time.Millisecond)
	defer cancel()
	stop := context.AfterFunc(p.ctx, cancel)
	defer stop()
	ctx = util.WithQueryIdContext(util.WithSessionContext(ctx, s.id), id)
	manager := plugin.GetPluginManager()
	query, owner, err := manager.NewQuery(ctx, common.PlainQuery{QueryId: id, QueryType: plugin.QueryTypeInput, QueryText: in.Query})
	if err != nil {
		fail(w, 400, "invalidQuery")
		return
	}
	manager.BeginSessionQuery(s.id, id)
	manager.HandleQueryLifecycle(ctx, query, owner)
	run := manager.Query(ctx, query)
	timedOut := false
	// Result delivery is buffered. The ordered store snapshot also includes
	// updates made while slower plugins were still working.
collect:
	for {
		select {
		case <-run.Results:
		case <-run.Done:
			timedOut = ctx.Err() == context.DeadlineExceeded
			break collect
		case <-ctx.Done():
			if r.Context().Err() != nil || p.ctx.Err() != nil {
				return
			}
			timedOut = true
			break collect
		}
	}
	rows := manager.BuildQueryResultsSnapshot(s.id, id)
	if len(rows) == 0 && !timedOut && ctx.Err() == nil {
		_, err := awaitOperation(ctx, func() (struct{}, error) {
			manager.QueryFallback(ctx, query, owner)
			return struct{}{}, nil
		})
		timedOut = errors.Is(err, context.DeadlineExceeded)
		rows = manager.BuildQueryResultsSnapshot(s.id, id)
	}
	results := []result{}
	for _, row := range rows {
		if row.IsGroup {
			continue
		}
		item := exportResult(row, manager.PluginIDForCachedResult(s.id, id, row.Id))
		results = append(results, item)
		for _, a := range item.Actions {
			s.handles = append(s.handles, actionHandle{row.Id, a.ID, a.RequiresInteraction})
		}
		if len(results) >= in.Limit {
			break
		}
	}
	s.expires = time.Now().Add(handleLifetime)
	// Empty responses have no callbacks to retain or count against the session limit.
	keep = len(s.handles) > 0
	if keep {
		time.AfterFunc(handleLifetime, func() { p.expire(id) })
	}
	respond(w, 200, map[string]any{"queryId": id, "results": results, "timedOut": timedOut, "expiresAt": s.expires.UTC()})
}

// Only actions included in this caller's snapshot can be dispatched. The
// handle can be reused until expiry, but two calls cannot race the same cache.
func (p *queryPool) execute(w http.ResponseWriter, r *http.Request, id, resultID, actionID string) {
	resultID, _ = url.PathUnescape(resultID)
	actionID, _ = url.PathUnescape(actionID)
	s, ok := p.sessions.Load(id)
	if !ok {
		fail(w, 410, "expired")
		return
	}
	if !s.mu.TryLock() {
		fail(w, 409, "busy")
		return
	}
	if p.ctx.Err() != nil || time.Now().After(s.expires) {
		s.mu.Unlock()
		fail(w, 410, "expired")
		return
	}
	index := slices.IndexFunc(s.handles, func(a actionHandle) bool { return a.resultID == resultID && a.actionID == actionID })
	if index < 0 {
		s.mu.Unlock()
		fail(w, 404, "actionNotFound")
		return
	}
	if s.handles[index].interactive {
		s.mu.Unlock()
		fail(w, 409, "requiresInteraction")
		return
	}
	ctx, cancel := context.WithTimeout(util.WithSessionContext(r.Context(), s.id), 15*time.Second)
	defer cancel()
	stop := context.AfterFunc(p.ctx, cancel)
	defer stop()
	_, err := awaitOperation(ctx, func() (struct{}, error) {
		defer s.mu.Unlock()
		if err := ctx.Err(); err != nil {
			return struct{}{}, err
		}
		return struct{}{}, plugin.GetPluginManager().ExecuteAction(ctx, s.id, id, resultID, actionID)
	})
	switch {
	case errors.Is(err, util.ErrRequiresInteraction):
		fail(w, 409, "requiresInteraction")
	case ctx.Err() != nil:
		fail(w, 504, "timeout")
	case err != nil:
		fail(w, 422, "actionFailed")
	default:
		respond(w, 200, map[string]bool{"executed": true})
	}
}
