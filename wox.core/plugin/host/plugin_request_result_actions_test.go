package host

import (
	"context"
	"encoding/json"
	"testing"

	"wox/plugin"

	"github.com/stretchr/testify/require"
)

type resultActionRequestAPI struct {
	plugin.API
	registered plugin.RegisterResultActionOption
	removed    string
}

func (a *resultActionRequestAPI) RegisterResultAction(_ context.Context, o plugin.RegisterResultActionOption) plugin.RegisterResultActionResult {
	a.registered = o
	return plugin.RegisterResultActionResult{Success: true}
}

func (a *resultActionRequestAPI) UnregisterResultAction(_ context.Context, o plugin.UnregisterResultActionOption) plugin.UnregisterResultActionResult {
	a.removed = o.Id
	return plugin.UnregisterResultActionResult{Success: true}
}

// TestResultActionHostDispatch exercises both reverse RPCs over a real host connection.
func TestResultActionHostDispatch(t *testing.T) {
	host, responses, callbacks := newPluginRequestPeer(t)
	api := &resultActionRequestAPI{}
	owner := &plugin.Instance{Metadata: plugin.Metadata{Id: "consumer"}, API: api}
	payload := plugin.QueryResultPayload{Type: plugin.ResultPayloadText, Text: "selected"}
	source := plugin.ResultActionSource{PluginId: "producer", Title: "Row"}

	for _, tc := range []struct{ typ, method string }{{"execute", "onExecuteResultAction"}, {"form", "onSubmitResultActionForm"}} {
		req := JsonRpcRequest{Id: tc.typ, Method: "RegisterResultAction", Params: map[string]string{"option": `{"CallbackId":"token","Action":{"Id":"save","Type":"` + tc.typ + `"}}`}}
		host.respondToPluginRequest(t.Context(), req, owner)
		require.Equal(t, true, receivePluginResponse(t, responses, req).Result.(map[string]any)["Success"])
		select {
		case <-callbacks:
			t.Fatal("registration dispatched a callback before invocation")
		default:
		}
		want := map[string]any{"Payload": map[string]any{"Type": "text", "Text": "selected"}, "Source": map[string]any{"PluginId": "producer", "Title": "Row"}}
		if tc.typ == "form" {
			api.registered.OnSubmit(t.Context(), plugin.ResultFormActionContext{Payload: payload, Source: source, Values: map[string]string{"title": "Edited"}})
			want["Values"] = map[string]any{"title": "Edited"}
		} else {
			api.registered.Handler(t.Context(), plugin.ResultActionContext{Payload: payload, Source: source})
		}
		select {
		case sent := <-callbacks:
			require.Equal(t, tc.method, sent.Method)
			require.Equal(t, owner.Metadata.Id, sent.PluginId)
			require.Equal(t, "token", sent.Params["CallbackId"])
			var actual map[string]any
			require.NoError(t, json.Unmarshal([]byte(sent.Params["ActionContext"]), &actual))
			require.Equal(t, want, actual)
		default:
			t.Fatal("callback missing")
		}
	}
	req := JsonRpcRequest{Id: "unregister", Method: "UnregisterResultAction", Params: map[string]string{"option": `{"Id":"save"}`}}
	host.respondToPluginRequest(t.Context(), req, owner)
	require.Equal(t, true, receivePluginResponse(t, responses, req).Result.(map[string]any)["Success"])
	require.Equal(t, "save", api.removed)
}
