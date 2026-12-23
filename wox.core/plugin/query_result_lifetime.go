package plugin

import (
	"context"
	"sync"
	"wox/util"
)

type queryResultLifetimeKey struct{}

// queryResultLifetime deliberately contains no result data: plugins may retain
// their query context after Core has evicted the expensive result set.
type queryResultLifetime struct {
	mu        sync.Mutex
	released  bool
	callbacks map[any]func()
}

// withQueryResultLifetime binds asynchronous host work to the original result set,
// including a missing (already evicted) set. Completion must not recreate it.
func (s *queryResultStore) withQueryResultLifetime(ctx context.Context, sessionID, queryID string) context.Context {
	if s == nil || sessionID == "" || queryID == "" {
		return ctx
	}
	ctx = util.WithQueryIdContext(util.WithSessionContext(ctx, sessionID), queryID)
	var lifetime *queryResultLifetime
	if set, ok := s.getQuery(sessionID, queryID); ok {
		lifetime = set.lifetime
	}
	return context.WithValue(ctx, queryResultLifetimeKey{}, lifetime)
}

// QueryResultLifetime exposes internal host cleanup registration, not a plugin SDK API.
// Hosts register after sending work so release cannot reach the host before that work.
// Missing contexts retain compatibility with callers outside managed query execution.
func QueryResultLifetime(ctx context.Context) (register func(owner any, release func()), managed bool) {
	set, managed := queryResultLifetimeFromContext(ctx)
	if !managed {
		return nil, false
	}
	return func(owner any, release func()) {
		if !set.registerIfActive(owner, release) {
			release()
		}
	}, true
}

func queryResultLifetimeFromContext(ctx context.Context) (*queryResultLifetime, bool) {
	if ctx == nil {
		return nil, false
	}
	set, managed := ctx.Value(queryResultLifetimeKey{}).(*queryResultLifetime)
	return set, managed
}

// isActive reports whether the query result lifetime has not yet been released.
func (s *queryResultLifetime) isActive() bool {
	if s == nil {
		return false
	}
	s.mu.Lock()
	active := !s.released
	s.mu.Unlock()
	return active
}

// registerIfActive registers a cleanup callback atomically if the lifetime is still active.
func (s *queryResultLifetime) registerIfActive(owner any, release func()) bool {
	if s == nil {
		return false
	}
	s.mu.Lock()
	if s.released {
		s.mu.Unlock()
		return false
	}
	if s.callbacks == nil {
		s.callbacks = make(map[any]func())
	}
	s.callbacks[owner] = release
	s.mu.Unlock()
	return true
}

// unregister removes a completed job's cleanup callback so chained requests do not accumulate.
func (s *queryResultLifetime) unregister(owner any) {
	if s == nil {
		return
	}
	s.mu.Lock()
	delete(s.callbacks, owner)
	s.mu.Unlock()
}

// AttachQueryResultLifetime resolves the query lifetime from SessionId/QueryId when an IPC
// caller did not already carry the internal lifetime context value.
func AttachQueryResultLifetime(ctx context.Context) context.Context {
	if _, managed := QueryResultLifetime(ctx); managed {
		return ctx
	}
	sessionID := util.GetContextSessionId(ctx)
	queryID := util.GetContextQueryId(ctx)
	if sessionID == "" || queryID == "" {
		return ctx
	}
	manager := GetPluginManager()
	if manager == nil || manager.resultStore == nil {
		return ctx
	}
	return manager.resultStore.withQueryResultLifetime(ctx, sessionID, queryID)
}

// release invalidates registration before invoking callbacks outside the lock.
func (s *queryResultLifetime) release() {
	if s == nil {
		return
	}
	s.mu.Lock()
	s.released = true
	callbacks := s.callbacks
	s.callbacks = nil
	s.mu.Unlock()
	for _, release := range callbacks {
		release()
	}
}
