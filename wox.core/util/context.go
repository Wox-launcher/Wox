package util

import (
	"context"
	"errors"
	"strings"

	"github.com/google/uuid"
)

const (
	ContextKeyTraceId       = "trace"
	ContextKeyComponentName = "component"
	ContextKeySessionId     = "session"
	ContextKeyQueryId       = "query"
	ContextKeyShowSource    = "show_source"
)

func NewTraceContext() context.Context {
	return NewTraceContextWith(uuid.NewString())
}

func NewTraceContextWith(traceId string) context.Context {
	return context.WithValue(context.Background(), ContextKeyTraceId, traceId)
}

func WithComponentContext(ctx context.Context, componentName string) context.Context {
	return context.WithValue(ctx, ContextKeyComponentName, componentName)
}

func WithSessionContext(ctx context.Context, sessionId string) context.Context {
	return context.WithValue(ctx, ContextKeySessionId, sessionId)
}

// UI session context created by the core module
// Sometimes query requests are initiated by the core module, such as hotkey queries. In such cases, a core session ID is required.
// The UI module filters out all requests not belonging to its own session, except for core sessions.
// This ensures requests initiated by the core can be processed by the UI module.
func WithCoreSessionContext(ctx context.Context) context.Context {
	coreSessionId := "core-" + uuid.NewString()
	return context.WithValue(ctx, ContextKeySessionId, coreSessionId)
}

func WithQueryIdContext(ctx context.Context, queryId string) context.Context {
	return context.WithValue(ctx, ContextKeyQueryId, queryId)
}

func WithShowSourceContext(ctx context.Context, showSource string) context.Context {
	return context.WithValue(ctx, ContextKeyShowSource, showSource)
}

func GetContextSessionId(ctx context.Context) string {
	if sessionId, ok := ctx.Value(ContextKeySessionId).(string); ok {
		return sessionId
	}
	return ""
}

func GetContextQueryId(ctx context.Context) string {
	if queryId, ok := ctx.Value(ContextKeyQueryId).(string); ok {
		return queryId
	}
	return ""
}

func GetContextShowSource(ctx context.Context) string {
	if showSource, ok := ctx.Value(ContextKeyShowSource).(string); ok {
		return showSource
	}
	return ""
}

func GetContextTraceId(ctx context.Context) string {
	if traceId, ok := ctx.Value(ContextKeyTraceId).(string); ok {
		return traceId
	}

	return ""
}

func GetContextComponentName(ctx context.Context) string {
	if componentName, ok := ctx.Value(ContextKeyComponentName).(string); ok {
		return componentName
	}

	return "Wox"
}

// Keep this namespace recognizable even after a host callback reconstructs its context.
func IsHeadlessSession(id string) bool { return strings.HasPrefix(id, "api-") }

var ErrRequiresInteraction = errors.New("requiresInteraction")
