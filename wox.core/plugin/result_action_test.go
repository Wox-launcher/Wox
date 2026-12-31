package plugin

import (
	"context"
	"testing"

	"wox/database"
	"wox/setting"
	"wox/setting/definition"
	"wox/util"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestResultActionValidation(t *testing.T) {
	base := ResultActionDescriptor{Id: "save", Name: "Save", Matcher: ResultActionMatcher{Types: []ResultPayloadType{ResultPayloadText}}}
	require.NoError(t, ValidateResultActionDescriptor(base))
	for _, mutate := range []func(*ResultActionDescriptor){
		func(d *ResultActionDescriptor) { d.Id = "invalid:id" },
		func(d *ResultActionDescriptor) { d.Name = " " },
		func(d *ResultActionDescriptor) { d.Type = "invalid" },
		func(d *ResultActionDescriptor) { d.Type = QueryResultActionTypeForm },
		func(d *ResultActionDescriptor) { d.Matcher = ResultActionMatcher{} },
		func(d *ResultActionDescriptor) { d.Matcher.Types = []ResultPayloadType{"unknown"} },
		func(d *ResultActionDescriptor) { d.Matcher.Types = []ResultPayloadType{ResultPayloadCustom} },
	} {
		d := base
		mutate(&d)
		require.Error(t, ValidateResultActionDescriptor(d))
	}
}

func TestResultActionPayloadMatching(t *testing.T) {
	image := QueryResultPayload{Type: ResultPayloadImage, Path: "capture.PNG", Title: "Capture"}
	file := PathResultPayload("actual.png", "File", false)
	dir := PathResultPayload("folder", "Folder", true)
	url := QueryResultPayload{Type: ResultPayloadURL, URL: "https://example.com"}
	remote := QueryResultPayload{Type: ResultPayloadImage, URL: url.URL}
	text := QueryResultPayload{Type: ResultPayloadText, Text: "caption"}
	custom := QueryResultPayload{Type: ResultPayloadCustom, CustomType: "issue", Data: map[string]any{"id": "42"}}
	shortcut := PathResultPayload("Example.LNK", "Example", false)
	match := func(types ...ResultPayloadType) ResultActionMatcher { return ResultActionMatcher{Types: types} }
	files := QueryResultPayload{Type: ResultPayloadFiles, Paths: []string{file.Path}}
	for _, tc := range []struct {
		name     string
		payloads []QueryResultPayload
		matcher  ResultActionMatcher
		want     QueryResultPayload
	}{
		{"shortcut by extension", []QueryResultPayload{shortcut}, ResultActionMatcher{Types: []ResultPayloadType{ResultPayloadFile}, FileExtensions: []string{"lnk"}, SourcePluginIds: []string{"source"}}, shortcut},
		{"text", []QueryResultPayload{text}, match(ResultPayloadText), text},
		{"exact file wins", []QueryResultPayload{image, file}, match(ResultPayloadFile), file},
		{"directory", []QueryResultPayload{dir}, match(ResultPayloadDirectory), dir},
		{"URL exact", []QueryResultPayload{url}, ResultActionMatcher{Types: []ResultPayloadType{ResultPayloadURL}, URLSchemes: []string{"HTTPS"}}, url},
		{"URL wrong scheme", []QueryResultPayload{url}, ResultActionMatcher{Types: []ResultPayloadType{ResultPayloadURL}, URLSchemes: []string{"ftp"}}, QueryResultPayload{}},
		{"URL projects to text", []QueryResultPayload{url}, match(ResultPayloadText), QueryResultPayload{Type: ResultPayloadText, Text: url.URL}},
		{"exact text wins", []QueryResultPayload{url, text}, match(ResultPayloadText), text},
		{"local image to file", []QueryResultPayload{image}, ResultActionMatcher{Types: []ResultPayloadType{ResultPayloadFile}, FileExtensions: []string{"png"}}, PathResultPayload(image.Path, image.Title, false)},
		{"local image to files", []QueryResultPayload{image}, match(ResultPayloadFiles), QueryResultPayload{Type: ResultPayloadFiles, Paths: []string{image.Path}, Title: image.Title}},
		{"remote image", []QueryResultPayload{remote}, match(ResultPayloadImage), remote},
		{"remote image has no file", []QueryResultPayload{remote}, match(ResultPayloadFile), QueryResultPayload{}},
		{"extension never implies image", []QueryResultPayload{file}, match(ResultPayloadImage), QueryResultPayload{}},
		{"single file to files", []QueryResultPayload{file}, match(ResultPayloadFiles), QueryResultPayload{Type: ResultPayloadFiles, Paths: files.Paths, Title: file.Title}},
		{"exact files", []QueryResultPayload{files}, match(ResultPayloadFiles), files},
		{"all extensions required", []QueryResultPayload{{Type: ResultPayloadFiles, Paths: []string{"one.PNG", "two.pdf"}}}, ResultActionMatcher{Types: []ResultPayloadType{ResultPayloadFiles}, FileExtensions: []string{".png"}}, QueryResultPayload{}},
		{"custom", []QueryResultPayload{custom}, ResultActionMatcher{CustomTypes: []string{"issue"}}, custom},
		{"wrong custom", []QueryResultPayload{custom}, ResultActionMatcher{CustomTypes: []string{"project"}}, QueryResultPayload{}},
		{"source only", nil, ResultActionMatcher{SourcePluginIds: []string{"source"}}, QueryResultPayload{Type: ResultPayloadCustom}},
		{"wrong source", []QueryResultPayload{text}, ResultActionMatcher{Types: []ResultPayloadType{ResultPayloadText}, SourcePluginIds: []string{"other"}}, QueryResultPayload{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := matchResultAction(tc.payloads, "source", tc.matcher)
			require.Equal(t, tc.want.Type != "", ok)
			require.Equal(t, tc.want, got)
		})
	}
}

func TestInjectedActionsLifecycleAndUpdates(t *testing.T) {
	initPluginManagerLoadTest(t)
	ctx := t.Context()
	require.NoError(t, setting.GetSettingManager().Init(ctx))
	m := GetPluginManager()
	source := newReadyPluginToolInstance("injection-source", "Producer")
	owner := newReadyPluginToolInstance("injection-owner", "Consumer")
	owner.Setting = setting.NewPluginSetting(setting.NewPluginSettingStore(database.GetDB(), owner.Metadata.Id), nil)
	api := &APIImpl{pluginInstance: owner}
	d := ResultActionDescriptor{Id: "save", Name: "Save", Matcher: ResultActionMatcher{Types: []ResultPayloadType{ResultPayloadText}}}
	require.False(t, api.RegisterResultAction(ctx, RegisterResultActionOption{Action: d}).Success)
	var received []ResultActionContext
	handler := func(c context.Context, subject ResultActionContext) {
		require.Empty(t, util.GetContextQueryId(c))
		require.Nil(t, api.GetUpdatableResult(c, "shared-id"))
		require.False(t, api.UpdateResult(c, UpdatableResult{Id: "shared-id"}))
		received = append(received, subject)
	}
	option := RegisterResultActionOption{Action: d, Handler: handler}
	require.True(t, api.RegisterResultAction(ctx, option).Success)
	t.Cleanup(func() { m.lifecycle.clearRuntimeCallbacks(owner) })
	query := Query{Id: "result-actions-query", SessionId: "result-actions-session", Env: QueryEnv{IsHomepage: true}}
	m.resultStore.startQuery(ctx, query)
	t.Cleanup(func() { m.resultStore.clearSession(query.SessionId) })
	ctx = util.WithQueryIdContext(util.WithSessionContext(ctx, query.SessionId), query.Id)
	row := QueryResult{Id: "shared-id", Title: "First", Payloads: []QueryResultPayload{{Type: ResultPayloadText, Text: "subject"}}, Actions: []QueryResultAction{{Id: "open", Name: "Open"}}}
	require.Len(t, m.appendInjectedActions(ctx, owner, query, row), 1)
	require.Len(t, m.appendInjectedActions(ctx, source, Query{Type: QueryTypeSelection}, row), 1)
	polished := m.PolishResult(ctx, source, query, QueryLayout{}, row)
	require.Len(t, polished.Actions, 2)
	injected := polished.Actions[1]
	require.True(t, polished.Actions[0].IsDefault)
	require.True(t, polished.ToUI().Actions[1].IsInjectedAction)
	require.False(t, injected.IsDefault)
	require.Empty(t, injected.Hotkey)
	require.Contains(t, injected.SearchAliases, "Consumer")
	require.Empty(t, received)
	require.NoError(t, m.ExecuteAction(ctx, query.SessionId, query.Id, row.Id, injected.Id))
	require.Equal(t, []ResultActionContext{{row.Payloads[0], ResultActionSource{source.Metadata.Id, "First"}}}, received)

	producer := &APIImpl{pluginInstance: source}
	patch := producer.GetUpdatableResult(ctx, row.Id)
	require.Len(t, *patch.Actions, 1)
	require.Equal(t, row.Payloads, *patch.Payloads)
	*patch.Title = "Second"
	updated := m.PolishUpdatableResult(ctx, source, *patch)
	require.Len(t, *updated.Actions, 2)
	(*updated.Actions)[1].Action(ctx, ActionContext{})
	require.Equal(t, "Second", received[1].Source.Title)
	empty := []QueryResultPayload{}
	removed := m.PolishUpdatableResult(ctx, source, UpdatableResult{Id: row.Id, Payloads: &empty})
	require.Len(t, *removed.Actions, 1)

	require.NoError(t, owner.Setting.AllowActionInjection.Set(false))
	injected.Action(ctx, ActionContext{})
	require.Len(t, received, 2)
	require.Len(t, m.appendInjectedActions(ctx, source, query, row), 1)
	require.NoError(t, owner.Setting.AllowActionInjection.Set(true))

	var submitted ResultFormActionContext
	d.Type = QueryResultActionTypeForm
	d.Form = definition.PluginSettingDefinitions{{Type: definition.PluginSettingDefinitionTypeTextBox, Value: &definition.PluginSettingValueTextBox{Key: "title", Label: "Title"}}}
	require.True(t, api.RegisterResultAction(ctx, RegisterResultActionOption{Action: d, OnSubmit: func(_ context.Context, f ResultFormActionContext) { submitted = f }}).Success)
	injected.Action(ctx, ActionContext{})
	require.Len(t, received, 2)
	newRow := m.PolishResult(ctx, source, query, QueryLayout{}, row)
	require.Len(t, newRow.Actions, 2)
	require.NoError(t, m.SubmitFormAction(ctx, query.SessionId, query.Id, row.Id, newRow.Actions[1].Id, map[string]string{"title": "Edited"}))
	require.Equal(t, ResultFormActionContext{row.Payloads[0], ResultActionSource{source.Metadata.Id, "First"}, map[string]string{"title": "Edited"}}, submitted)
	for range 2 {
		require.True(t, api.UnregisterResultAction(ctx, UnregisterResultActionOption{Id: d.Id}).Success)
	}
	require.Len(t, m.appendInjectedActions(ctx, source, query, row), 1)
	require.True(t, api.RegisterResultAction(ctx, option).Success)
	m.lifecycle.deactivatePlugin(ctx, owner)
	require.False(t, m.lifecycle.resultActions.Exist(owner))
	require.False(t, api.RegisterResultAction(ctx, option).Success)
}

// The same consumer can rank differently for two producers using local and global history.
func TestInjectedActionsRankBySourceThenGlobalUsage(t *testing.T) {
	initPluginManagerLoadTest(t)
	setting.GetSettingManager()
	ctx := t.Context()
	m := GetPluginManager()
	owner := newReadyPluginToolInstance(uuid.NewString(), "Consumer")
	t.Cleanup(func() { m.lifecycle.clearRuntimeCallbacks(owner) })
	d := ResultActionDescriptor{Matcher: ResultActionMatcher{Types: []ResultPayloadType{ResultPayloadFiles}}}
	for _, id := range []string{"Alpha", "Beta"} {
		d.Id, d.Name = id, id
		option := RegisterResultActionOption{Action: d, Handler: func(_ context.Context, subject ResultActionContext) {
			subject.Payload.Paths[0] = "edited"
			subject.Payload.Data["labels"].([]any)[0] = "edited"
		}}
		require.True(t, m.RegisterResultAction(ctx, owner, option).Success)
	}
	result := QueryResult{Payloads: []QueryResultPayload{{Type: ResultPayloadFiles, Paths: []string{"report.md"}, Data: map[string]any{"labels": []any{"original"}}}}}
	one := newReadyPluginToolInstance("first", "Producer 1")
	two := newReadyPluginToolInstance("second", "Producer 2")
	actions := func(source *Instance) []QueryResultAction {
		return m.appendInjectedActions(ctx, source, Query{}, result)
	}
	require.Equal(t, "Alpha", actions(one)[0].Name)
	actions(one)[1].Action(ctx, ActionContext{})
	require.Equal(t, "Beta", actions(two)[0].Name)
	actions(two)[1].Action(ctx, ActionContext{})
	actions(one)[0].Action(ctx, ActionContext{})
	require.Equal(t, "Beta", actions(one)[0].Name)
	require.Equal(t, "Alpha", actions(two)[0].Name)
	require.Equal(t, "report.md", result.Payloads[0].Paths[0])
	require.Equal(t, []any{"original"}, result.Payloads[0].Data["labels"])
}
