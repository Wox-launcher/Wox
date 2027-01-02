package plugin

import (
	"context"
	"strings"
	"time"
	"wox/common"
	"wox/util"
)

const autoRecordQueryHistoryDelay = 800 * time.Millisecond

type autoQueryHistorySession struct {
	queryID string
	timer   *time.Timer
}

// autoQueryHistoryRecorder records each stable input once, even when several plugins return results.
type autoQueryHistoryRecorder struct {
	delay    time.Duration
	sessions *util.HashMap[string, *autoQueryHistorySession]
	record   func(context.Context, common.PlainQuery)
}

// newAutoQueryHistoryRecorder creates a recorder with an injectable sink for focused tests.
func newAutoQueryHistoryRecorder(delay time.Duration, record func(context.Context, common.PlainQuery)) *autoQueryHistoryRecorder {
	return &autoQueryHistoryRecorder{
		delay:    delay,
		sessions: util.NewHashMap[string, *autoQueryHistorySession](),
		record:   record,
	}
}

// beginQuery makes the query current for its launcher session and cancels pending older input.
func (r *autoQueryHistoryRecorder) beginQuery(query Query) {
	if query.SessionId == "" || query.Id == "" {
		return
	}

	r.sessions.Compute(query.SessionId, func(current *autoQueryHistorySession, _ bool) (*autoQueryHistorySession, bool) {
		if current != nil && current.timer != nil {
			current.timer.Stop()
		}
		if query.Type != QueryTypeInput || strings.TrimSpace(query.RawQuery) == "" {
			return nil, false
		}
		return &autoQueryHistorySession{queryID: query.Id}, true
	})
}

// schedule starts the debounce window on the first usable result, independent of slower plugins.
func (r *autoQueryHistoryRecorder) schedule(ctx context.Context, query Query, response QueryResponse) {
	if len(response.Results) == 0 || response.QueryFailed || response.QueryBackpressured || response.Context.PluginId == common.QueryHistoryPluginID {
		return
	}
	if len(response.Results) == 1 && response.Results[0].Preview.PreviewType == WoxPreviewTypeQueryRequirementSettings {
		return
	}

	sessionID, queryID := query.SessionId, query.Id
	r.sessions.Compute(sessionID, func(current *autoQueryHistorySession, exists bool) (*autoQueryHistorySession, bool) {
		if !exists || current.queryID != queryID || current.timer != nil {
			return current, exists
		}
		plainQuery := plainQueryForHistory(query)
		current.timer = time.AfterFunc(r.delay, func() {
			if r.finish(sessionID, queryID) && r.record != nil {
				r.record(context.WithoutCancel(ctx), plainQuery)
			}
		})
		return current, true
	})
}

// finish removes a pending query on timeout or action so late responses cannot schedule it again.
func (r *autoQueryHistoryRecorder) finish(sessionID, queryID string) bool {
	finished := false
	r.sessions.Compute(sessionID, func(current *autoQueryHistorySession, exists bool) (*autoQueryHistorySession, bool) {
		if !exists || current.queryID != queryID {
			return current, exists
		}
		if current.timer != nil {
			current.timer.Stop()
		}
		finished = true
		return nil, false
	})
	return finished
}

// plainQueryForHistory preserves the routing identity needed to restore a query.
func plainQueryForHistory(query Query) common.PlainQuery {
	return common.PlainQuery{
		QueryType:  query.Type,
		QueryText:  query.RawQuery,
		QueryScope: query.Scope.Clone(),
	}
}
