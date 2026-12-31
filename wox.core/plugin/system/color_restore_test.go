package system

import (
	"context"
	"testing"
	"time"
	"wox/common"
	"wox/common/icons"
	"wox/plugin"
)

type colorRestoreTestAPI struct {
	plugin.API
}

func (a *colorRestoreTestAPI) GetSetting(context.Context, string) string { return "" }
func (a *colorRestoreTestAPI) GetTranslation(_ context.Context, key string) string {
	return key
}

func TestColorImplementsQueryResultRestorer(t *testing.T) {
	var _ plugin.QueryResultRestorer = (*ColorPlugin)(nil)
}

func TestColorRestoreQueryResultRebuildsHex(t *testing.T) {
	colorPlugin := &ColorPlugin{api: &colorRestoreTestAPI{}}
	restored, err := colorPlugin.RestoreQueryResult(context.Background(), plugin.RestoreQueryResultRequest{
		Data: common.ContextData{"hex": "#4F7CFF"},
	})
	if err != nil {
		t.Fatalf("restore color: %v", err)
	}
	if p := restored.Payloads; len(p) != 1 || p[0].Type != plugin.ResultPayloadText || p[0].Text != "#4F7CFF" {
		t.Fatalf("text payload: %+v", p)
	}
	if restored.IdentityKey != "#4F7CFF" || restored.Restore == nil || restored.Restore.Data["hex"] != "#4F7CFF" {
		t.Fatalf("restored color = %#v", restored)
	}
	for i, name := range []string{icons.ActionCopy, icons.ActionCopyRGB, icons.ActionCopyHSL, icons.ActionCopyComplement, icons.ActionCopyAnalogous} {
		if len(restored.Actions) <= i || restored.Actions[i].Icon != icons.Get(name) {
			t.Errorf("restored copy action %d must use %s", i, name)
		}
	}
	if _, err := colorPlugin.RestoreQueryResult(context.Background(), plugin.RestoreQueryResultRequest{}); err == nil {
		t.Fatal("empty context should fail restore")
	}
	if _, err := colorPlugin.RestoreQueryResult(context.Background(), plugin.RestoreQueryResultRequest{
		Data: common.ContextData{"hex": "not-a-color"},
	}); err == nil {
		t.Fatal("invalid hex should fail restore")
	}
}

type blockingColorHistoryAPI struct {
	colorRestoreTestAPI
	saveStarted chan struct{}
	releaseSave chan struct{}
	saveDone    chan struct{}
}

func (a *blockingColorHistoryAPI) SaveSetting(context.Context, string, string, bool) {
	close(a.saveStarted)
	<-a.releaseSave
	close(a.saveDone)
}

func TestColorQueryReturnsBeforeHistorySave(t *testing.T) {
	api := &blockingColorHistoryAPI{
		saveStarted: make(chan struct{}),
		releaseSave: make(chan struct{}),
		saveDone:    make(chan struct{}),
	}
	t.Cleanup(func() {
		select {
		case <-api.releaseSave:
		default:
			close(api.releaseSave)
		}
	})
	colorPlugin := &ColorPlugin{api: api}
	empty := colorPlugin.Query(t.Context(), plugin.Query{Type: plugin.QueryTypeInput, TriggerKeyword: "color"})
	if len(empty.Results) != 0 || empty.EmptyState == nil || empty.EmptyState.SubTitle != "i18n:plugin_color_history_hint" {
		t.Fatalf("empty color history = %+v", empty)
	}
	if miss := colorPlugin.Query(t.Context(), plugin.Query{Type: plugin.QueryTypeInput, TriggerKeyword: "color", Search: "missing"}); miss.EmptyState != nil {
		t.Fatalf("color history search = %+v", miss)
	}
	result := make(chan plugin.QueryResponse, 1)
	go func() {
		result <- colorPlugin.Query(context.Background(), plugin.Query{Type: plugin.QueryTypeInput, RawQuery: "feedba"})
	}()

	select {
	case response := <-result:
		if len(response.Results) != 1 || response.Results[0].Title != "#FEEDBA" {
			t.Fatalf("unexpected color response: %#v", response.Results)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("color query waited for the history write")
	}

	select {
	case <-api.saveStarted:
	case <-time.After(5 * time.Second):
		t.Fatal("color history was not saved")
	}
	close(api.releaseSave)
	select {
	case <-api.saveDone:
	case <-time.After(5 * time.Second):
		t.Fatal("color history write did not finish")
	}
}
