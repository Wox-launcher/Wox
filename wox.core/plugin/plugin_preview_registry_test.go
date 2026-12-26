package plugin

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
)

type recordingPreviewHost struct {
	name  string
	calls *[]string
}

func (h recordingPreviewHost) DispatchWoxViewPreviewEvent(context.Context, string, string, WoxViewPreviewEvent) error {
	*h.calls = append(*h.calls, h.name+" event")
	return nil
}

func (h recordingPreviewHost) ReleasePluginPreview(context.Context, string, string) error {
	*h.calls = append(*h.calls, h.name+" release")
	return nil
}

// Reused IDs must keep queued lifecycle events and cleanup paired with their own installation.
func TestPluginPreviewReleaseWithReusedIDs(t *testing.T) {
	registry := newPluginPreviewRegistry()
	manager := &Manager{pluginPreviews: registry}
	owner := &Instance{Metadata: Metadata{Id: "sound"}}
	var delivered []string
	install := func(name string) {
		preview := WoxPreview{PreviewType: WoxPreviewTypeWoxView, WoxViewID: "doc", HostCallbacks: recordingPreviewHost{name, &delivered}}
		require.True(t, registry.install("window", "query", owner, preview))
	}
	for _, name := range []string{"first", "second"} {
		install(name)
		require.True(t, manager.RetirePluginPreview("window", "query", "sound", "doc"))
	}
	install("current")
	send := func(event WoxViewPreviewEvent) {
		require.NoError(t, manager.DispatchWoxViewPreviewEvent(t.Context(), "window", "query", "plugin-preview:sound", "doc", event))
	}
	send(WoxViewPreviewEvent{Handler: "play"})
	for range 3 {
		send(WoxViewPreviewEvent{Type: WoxViewPreviewEventHide})
		require.True(t, manager.ReleasePluginPreview("window", "query", "sound", "doc"))
	}
	require.Equal(t, []string{"current event", "first event", "first release", "second event", "second release", "current event", "current release"}, delivered)
	require.False(t, manager.ReleasePluginPreview("window", "query", "sound", "doc"))
}

func TestPluginPreviewRegistryRetainsOneDocumentPerContext(t *testing.T) {
	r := newPluginPreviewRegistry()
	sound := &Instance{Metadata: Metadata{Id: "sound"}}
	other := &Instance{Metadata: Metadata{Id: "other"}}
	first := WoxPreview{PreviewType: WoxPreviewTypeWoxView, WoxViewID: "one"}
	second := WoxPreview{PreviewType: WoxPreviewTypeWoxView, WoxViewID: "two"}
	if !r.install("window", "q1", sound, first) || r.install("window", "q2", sound, second) {
		t.Fatal("query change replaced the installed document")
	}
	if _, ok := r.find("window", "q1", "sound", "one", false); !ok {
		t.Fatal("original callback was lost")
	}
	if r.release("window", "q2", "sound", "one") != nil || r.release("window", "q1", "other", "one") != nil {
		t.Fatal("stale scope released the active preview")
	}
	if !r.retire("window", "q1", "sound", "one") || !r.install("window", "q3", other, second) {
		t.Fatal("new owner could not install its preview")
	}
	if r.release("window", "q1", "sound", "one") == nil {
		t.Fatal("retired preview was not released")
	}
	if _, ok := r.find("window", "q3", "other", "two", false); !ok {
		t.Fatal("late release removed the new owner's preview")
	}
	if r.release("window", "q3", "other", "two") == nil {
		t.Fatal("current preview was not released")
	}
}

func TestPluginPreviewEventSurvivesResultCacheEviction(t *testing.T) {
	registry := newPluginPreviewRegistry()
	manager := &Manager{pluginPreviews: registry, resultStore: newQueryResultStore()}
	count := 0
	owner := &Instance{Metadata: Metadata{Id: "sound"}}
	preview := WoxPreview{PreviewType: WoxPreviewTypeWoxView, WoxViewID: "doc", OnWoxViewEvent: func(_ context.Context, _ WoxViewPreviewEvent) { count++ }}
	registry.install("window", "first", owner, preview)
	manager.resultStore.startQuery(context.Background(), Query{SessionId: "window", Id: "later"})
	if err := manager.DispatchWoxViewPreviewEvent(context.Background(), "window", "first", "plugin-preview:sound", "doc", WoxViewPreviewEvent{Handler: "play"}); err != nil || count != 1 {
		t.Fatalf("current event failed: count=%d err=%v", count, err)
	}
	registry.release("window", "first", "sound", "doc")
	if err := manager.DispatchWoxViewPreviewEvent(context.Background(), "window", "first", "plugin-preview:sound", "doc", WoxViewPreviewEvent{}); err == nil {
		t.Fatal("released preview accepted an event")
	}
}

func TestPluginPreviewCanReenterBeforePriorRelease(t *testing.T) {
	r := newPluginPreviewRegistry()
	owner := &Instance{Metadata: Metadata{Id: "sound"}}
	old := WoxPreview{PreviewType: WoxPreviewTypeWoxView, WoxViewID: "old"}
	current := WoxPreview{PreviewType: WoxPreviewTypeWoxView, WoxViewID: "new"}
	if !r.install("window", "q1", owner, old) || !r.retire("window", "q1", "sound", "old") || !r.install("window", "q2", owner, current) {
		t.Fatal("could not replace a retired document")
	}
	if _, ok := r.find("window", "q1", "sound", "old", false); !ok {
		t.Fatal("retired document lost its queued hide")
	}
	if r.release("window", "q1", "sound", "old") == nil {
		t.Fatal("old release failed")
	}
	if _, ok := r.find("window", "q2", "sound", "new", false); !ok {
		t.Fatal("late release revoked current document")
	}
}
