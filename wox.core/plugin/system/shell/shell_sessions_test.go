package shell

import (
	"context"
	"encoding/json"
	"path/filepath"
	"testing"
	"time"

	"wox/common/icons"
	"wox/common/widget"
	"wox/i18n"
	"wox/plugin"
	"wox/plugin/system/shell/interactive"
	"wox/util"

	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

type mountedShellResult struct {
	sessionID string
	queryID   string
	result    plugin.QueryResult
	updates   int
}

type shellSessionSyncTestAPI struct {
	shellQueryTestAPI
	mounted *util.HashMap[string, mountedShellResult]
}

func newShellSessionSyncTestAPI(settings map[string]string) *shellSessionSyncTestAPI {
	return &shellSessionSyncTestAPI{
		shellQueryTestAPI: shellQueryTestAPI{settings: settings},
		mounted:           util.NewHashMap[string, mountedShellResult](),
	}
}

func (a *shellSessionSyncTestAPI) mount(sessionID string, queryID string, results []plugin.QueryResult) {
	for _, r := range results {
		if r.Id == "" {
			continue
		}
		a.mounted.Store(r.Id, mountedShellResult{
			sessionID: sessionID,
			queryID:   queryID,
			result:    r,
		})
	}
}

func (a *shellSessionSyncTestAPI) unmount(resultID string) {
	a.mounted.Delete(resultID)
}

func (a *shellSessionSyncTestAPI) get(resultID string) (mountedShellResult, bool) {
	return a.mounted.Load(resultID)
}

func (a *shellSessionSyncTestAPI) GetUpdatableResult(ctx context.Context, id string) *plugin.UpdatableResult {
	entry, ok := a.mounted.Load(id)
	if !ok {
		return nil
	}
	if sid := util.GetContextSessionId(ctx); sid != "" && entry.sessionID != "" && sid != entry.sessionID {
		return nil
	}
	if qid := util.GetContextQueryId(ctx); qid != "" && entry.queryID != "" && qid != entry.queryID {
		return nil
	}
	title := entry.result.Title
	subTitle := entry.result.SubTitle
	preview := entry.result.Preview
	tails := append([]plugin.QueryResultTail(nil), entry.result.Tails...)
	actions := append([]plugin.QueryResultAction(nil), entry.result.Actions...)
	return &plugin.UpdatableResult{
		Id:       id,
		Title:    &title,
		SubTitle: &subTitle,
		Preview:  &preview,
		Tails:    &tails,
		Actions:  &actions,
	}
}

func (a *shellSessionSyncTestAPI) UpdateResult(ctx context.Context, patch plugin.UpdatableResult) bool {
	updated := false
	a.mounted.Compute(patch.Id, func(entry mountedShellResult, exists bool) (mountedShellResult, bool) {
		if !exists {
			return entry, false
		}
		if sid := util.GetContextSessionId(ctx); sid != "" && entry.sessionID != "" && sid != entry.sessionID {
			return entry, true
		}
		if qid := util.GetContextQueryId(ctx); qid != "" && entry.queryID != "" && qid != entry.queryID {
			return entry, true
		}
		if patch.Title != nil {
			entry.result.Title = *patch.Title
		}
		if patch.SubTitle != nil {
			entry.result.SubTitle = *patch.SubTitle
		}
		if patch.Preview != nil {
			entry.result.Preview = *patch.Preview
		}
		if patch.Tails != nil {
			entry.result.Tails = append([]plugin.QueryResultTail(nil), (*patch.Tails)...)
		}
		if patch.Actions != nil {
			entry.result.Actions = append([]plugin.QueryResultAction(nil), (*patch.Actions)...)
		}
		entry.updates++
		updated = true
		return entry, true
	})
	return updated
}

func newTestShellHistoryManager(t *testing.T) *ShellHistoryManager {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	conn, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })
	require.NoError(t, db.AutoMigrate(&ShellHistory{}))
	return &ShellHistoryManager{db: db}
}

func hasRunningStatusTail(tails []plugin.QueryResultTail) bool {
	runningIcon := icons.Get(icons.StatusRunning)
	for _, tail := range tails {
		if tail.Type == plugin.QueryResultTailTypeImage && tail.Image == runningIcon {
			return true
		}
	}
	return false
}

func decodeShellPreviewStatus(t *testing.T, preview plugin.WoxPreview) string {
	t.Helper()
	var opts interactive.Options
	require.NoError(t, json.Unmarshal([]byte(preview.PreviewData), &opts))
	return opts.Status
}

func TestWidgetLaunchedCommandSyncsSavedAndHistoryRowsOnExit(t *testing.T) {
	if !interactive.Available {
		t.Skip("requires libghostty interactive PTY")
	}

	ctx := context.Background()
	raw, err := json.Marshal([]shellCommand{
		{Alias: "sanguo build", Command: "sleep 0.25; exit 1", Interpreter: "sh"},
	})
	require.NoError(t, err)

	api := newShellSessionSyncTestAPI(map[string]string{
		shellCommandsSettingKey: string(raw),
	})
	p := &ShellPlugin{
		api:            api,
		historyManager: newTestShellHistoryManager(t),
	}

	req := widget.Request{InstanceId: "shell-card", WidgetId: shellCommandsWidgetID}
	actionRes, err := p.RunWidgetAction(ctx, widget.RunWidgetActionOption{Request: req, ActionId: "run/sanguo build"})
	require.NoError(t, err)
	require.True(t, actionRes.Success)
	require.Equal(t, "> ", api.changedQuery.QueryText)

	queryCtx := util.WithQueryIdContext(util.WithSessionContext(ctx, "launcher-1"), "query-1")
	queryRes := p.Query(queryCtx, plugin.Query{
		Id:             "query-1",
		SessionId:      "launcher-1",
		Type:           plugin.QueryTypeInput,
		TriggerKeyword: ">",
		Search:         "",
		ContextData:    api.changedQuery.ContextData,
	})

	var savedRow *plugin.QueryResult
	var historyRow *plugin.QueryResult
	for i := range queryRes.Results {
		row := &queryRes.Results[i]
		if row.Title != "sanguo build" {
			continue
		}
		if row.GroupScore == 400 {
			savedRow = row
		} else {
			historyRow = row
		}
	}
	require.NotNil(t, savedRow, "expected widget-focused saved command row")
	require.NotNil(t, historyRow, "expected running history row")
	require.NotEmpty(t, savedRow.Id)
	require.NotEmpty(t, historyRow.Id)
	require.True(t, hasRunningStatusTail(savedRow.Tails))
	require.True(t, hasRunningStatusTail(historyRow.Tails))

	api.mount("launcher-1", "query-1", queryRes.Results)

	require.Eventually(t, func() bool {
		savedState, ok1 := api.get(savedRow.Id)
		histState, ok2 := api.get(historyRow.Id)
		return ok1 && ok2 &&
			!hasRunningStatusTail(savedState.result.Tails) &&
			!hasRunningStatusTail(histState.result.Tails) &&
			decodeShellPreviewStatus(t, savedState.result.Preview) == "failed" &&
			decodeShellPreviewStatus(t, histState.result.Preview) == "failed"
	}, 3*time.Second, 20*time.Millisecond)

	savedState, _ := api.get(savedRow.Id)
	histState, _ := api.get(historyRow.Id)
	require.Equal(t, i18n.GetI18nManager().TranslateWox(ctx, "plugin_shell_execute"), savedState.result.Actions[0].Name)
	require.Equal(t, i18n.GetI18nManager().TranslateWox(ctx, "plugin_shell_reexecute"), histState.result.Actions[0].Name)
}

func TestFastExitingCommandRetriesUndeliveredQueryBindings(t *testing.T) {
	ctx := context.Background()
	api := newShellSessionSyncTestAPI(map[string]string{})
	p := &ShellPlugin{api: api}
	p.initSessionStores()

	cs := &shellCommandSession{
		id:        "sess-fast",
		historyID: "hist-fast",
		savedKey:  "saved-fast",
		command:   "make build",
		startTime: time.Now(),
		status:    "running",
		isRunning: true,
		stopCh:    make(chan struct{}),
	}
	p.commandSessions.Store(cs.id, cs)

	queryCtx := detachedQueryContext(ctx, "launcher-1", "query-fast")
	binding := shellResultBinding{
		ctx:        queryCtx,
		resultID:   "row-fast",
		data:       shellContextData{Title: "sanguo build", Command: "make build", Interpreter: "sh"},
		isSavedRow: true,
		delivered:  false,
		registered: time.Now(),
	}
	running, _, _, _ := cs.snapshotAndBind(binding)
	require.True(t, running)

	// Command exits BEFORE the UI has mounted "row-fast".
	bindings := cs.finish("failed", 1, time.Now())
	p.syncBindingsOnExit(cs, bindings)

	// Simulate UI mounting the green-dot row shortly after onExit ran.
	time.Sleep(30 * time.Millisecond)
	api.mount("launcher-1", "query-fast", []plugin.QueryResult{{
		Id:       "row-fast",
		Title:    "sanguo build",
		SubTitle: "running",
		Tails:    p.buildHistoryTails(ctx, "running"),
		Preview: p.buildShellPreview(ctx, interactive.Options{
			Mode:      interactive.PreviewModeSession,
			SessionID: cs.id,
			Status:    "running",
		}, binding.data),
		Actions: []plugin.QueryResultAction{{Id: "execute", Name: "Stop", IsDefault: true}},
	}})

	require.Eventually(t, func() bool {
		state, ok := api.get("row-fast")
		return ok && !hasRunningStatusTail(state.result.Tails) && decodeShellPreviewStatus(t, state.result.Preview) == "failed"
	}, 2*time.Second, 15*time.Millisecond)

	state, _ := api.get("row-fast")
	require.Equal(t, i18n.GetI18nManager().TranslateWox(ctx, "plugin_shell_execute"), state.result.Actions[0].Name)
}

func TestRequeryWhileRunningAttachesNewRowsAndUpdatesElapsedAndExit(t *testing.T) {
	prevInterval := shellMetadataRefreshInterval
	shellMetadataRefreshInterval = 20 * time.Millisecond
	t.Cleanup(func() { shellMetadataRefreshInterval = prevInterval })

	ctx := context.Background()
	raw, err := json.Marshal([]shellCommand{
		{Alias: "build", Command: "make build", Interpreter: "sh"},
	})
	require.NoError(t, err)

	api := newShellSessionSyncTestAPI(map[string]string{
		shellCommandsSettingKey: string(raw),
	})
	p := &ShellPlugin{
		api:            api,
		historyManager: newTestShellHistoryManager(t),
	}
	p.initSessionStores()

	savedKey := savedCommandIdentityKey("build", "sh", "")
	startTime := time.Now().Add(-2 * time.Second)
	cs := &shellCommandSession{
		id:        "sess-requery",
		historyID: "hist-requery",
		savedKey:  savedKey,
		command:   "make build",
		startTime: startTime,
		status:    "running",
		isRunning: true,
		stopCh:    make(chan struct{}),
	}
	require.NoError(t, p.historyManager.Create(ctx, &ShellHistory{
		ID:          cs.historyID,
		SessionID:   cs.id,
		Title:       "build",
		Command:     "make build",
		Interpreter: "sh",
		Status:      "running",
		StartTime:   startTime.UnixMilli(),
	}))
	p.commandSessions.Store(cs.id, cs)
	p.historySessions.Store(cs.historyID, cs.id)
	p.savedCmdSessions.Store(savedKey, cs.id)

	// Bind an old row that is no longer mounted; its binding should be dropped cleanly.
	cs.attachBinding(shellResultBinding{
		ctx:        detachedQueryContext(ctx, "launcher-1", "query-old"),
		resultID:   "stale-row",
		data:       shellContextData{Title: "build", Command: "make build", Interpreter: "sh"},
		delivered:  true,
		registered: startTime,
	})
	p.ensureSessionUpdater(cs)

	// Re-open "> " with a brand new query ID while the session is still running.
	newQueryCtx := util.WithQueryIdContext(util.WithSessionContext(ctx, "launcher-1"), "query-new")
	queryRes := p.Query(newQueryCtx, plugin.Query{
		Id:             "query-new",
		SessionId:      "launcher-1",
		Type:           plugin.QueryTypeInput,
		TriggerKeyword: ">",
		Search:         "",
	})
	api.mount("launcher-1", "query-new", queryRes.Results)

	var boundIDs []string
	for _, r := range queryRes.Results {
		if r.Title == "build" {
			require.NotEmpty(t, r.Id)
			require.True(t, hasRunningStatusTail(r.Tails))
			boundIDs = append(boundIDs, r.Id)
		}
	}
	require.Len(t, boundIDs, 2, "expected both saved command and history rows bound to running session")

	// Wait for at least one periodic running tick to deliver to both rows.
	require.Eventually(t, func() bool {
		for _, id := range boundIDs {
			state, ok := api.get(id)
			if !ok || state.updates == 0 {
				return false
			}
		}
		return true
	}, time.Second, 15*time.Millisecond)

	// Finish the session and verify both rows clear their running dot.
	bindings := cs.finish("completed", 0, time.Now())
	p.syncBindingsOnExit(cs, bindings)

	for _, id := range boundIDs {
		state, ok := api.get(id)
		require.True(t, ok)
		require.False(t, hasRunningStatusTail(state.result.Tails))
		require.Equal(t, "completed", decodeShellPreviewStatus(t, state.result.Preview))
	}
}

func TestBuildCommandLastRunSubtitleIgnoresStaleRunningHistory(t *testing.T) {
	ctx := context.Background()
	hm := newTestShellHistoryManager(t)
	startTime := time.Date(2026, 12, 12, 23, 14, 34, 0, time.Local)
	require.NoError(t, hm.Create(ctx, &ShellHistory{
		ID:          "stale-hist",
		SessionID:   "missing-session",
		Title:       "sanguo build",
		Command:     "make build",
		Interpreter: "sh",
		Status:      "running",
		StartTime:   startTime.UnixMilli(),
	}))

	p := &ShellPlugin{
		api:            newShellSessionSyncTestAPI(map[string]string{}),
		historyManager: hm,
	}
	p.initSessionStores()

	subTitle := p.buildCommandLastRunSubtitle(ctx, "sanguo build", "sh", "")
	require.Contains(t, subTitle, startTime.Format("2006-01-02 15:04:05"))
}

func TestGlobalQuerySavedCommandUpdatePreservesGlobalTailsOnExit(t *testing.T) {
	ctx := context.Background()
	raw, err := json.Marshal([]shellCommand{
		{Alias: "build", Command: "make build", Interpreter: "sh", WorkingDirectory: t.TempDir()},
	})
	require.NoError(t, err)

	api := newShellSessionSyncTestAPI(map[string]string{
		shellCommandsSettingKey: string(raw),
	})
	p := &ShellPlugin{api: api}
	p.initSessionStores()

	var cmds []shellCommand
	require.NoError(t, json.Unmarshal(raw, &cmds))
	savedKey := savedCommandIdentityKey(cmds[0].Alias, "sh", cmds[0].WorkingDirectory)
	cs := &shellCommandSession{
		id:        "sess-global",
		savedKey:  savedKey,
		command:   cmds[0].Command,
		startTime: time.Now(),
		status:    "running",
		isRunning: true,
		stopCh:    make(chan struct{}),
	}
	p.commandSessions.Store(cs.id, cs)
	p.savedCmdSessions.Store(savedKey, cs.id)

	queryCtx := util.WithQueryIdContext(util.WithSessionContext(ctx, "launcher-1"), "query-global")
	queryRes := p.Query(queryCtx, plugin.Query{
		Id:        "query-global",
		SessionId: "launcher-1",
		Type:      plugin.QueryTypeInput,
		Search:    "build",
		RawQuery:  "build",
	})
	require.Len(t, queryRes.Results, 1)
	row := queryRes.Results[0]
	require.NotEmpty(t, row.Id)
	require.True(t, hasRunningStatusTail(row.Tails))
	require.Greater(t, len(row.Tails), 1, "expected global tails alongside running dot")

	api.mount("launcher-1", "query-global", queryRes.Results)
	bindings := cs.finish("completed", 0, time.Now())
	p.syncBindingsOnExit(cs, bindings)

	state, ok := api.get(row.Id)
	require.True(t, ok)
	require.False(t, hasRunningStatusTail(state.result.Tails))
	require.NotEmpty(t, state.result.Tails, "global command tails should remain after clearing running dot")
	require.Equal(t, "sh", state.result.Tails[0].Text)
}

func TestInteractiveShellInterpreterAllowsConfiguredREPLs(t *testing.T) {
	require.Equal(t, "python", interactiveShellInterpreter("python"))
	require.Equal(t, "python3", interactiveShellInterpreter(" python3 "))
	require.Equal(t, "node", interactiveShellInterpreter("node"))
	require.Equal(t, "bash", interactiveShellInterpreter("bash"))

	if util.IsWindows() {
		require.Equal(t, "powershell", interactiveShellInterpreter("powershell"))
		require.Equal(t, "cmd", interactiveShellInterpreter("cmd"))
	} else {
		require.Equal(t, "zsh", interactiveShellInterpreter("zsh"))
		require.Equal(t, "sh", interactiveShellInterpreter("sh"))
	}

	require.Equal(t, getDefaultInterpreter(), interactiveShellInterpreter(""))
	require.Equal(t, getDefaultInterpreter(), interactiveShellInterpreter("unknown-shell"))
}

func TestEmptyQueryInteractiveRowUsesConfiguredREPLInterpreter(t *testing.T) {
	if !interactive.Available {
		t.Skip("requires libghostty interactive PTY")
	}

	pythonInterp := "python3"
	if util.IsWindows() {
		pythonInterp = "python"
	}

	for _, interp := range []string{pythonInterp, "node"} {
		t.Run(interp, func(t *testing.T) {
			p := &ShellPlugin{
				api: &shellQueryTestAPI{settings: map[string]string{
					shellInterpreterSettingKey: interp,
				}},
			}
			response := p.Query(context.Background(), plugin.Query{
				Type:           plugin.QueryTypeInput,
				TriggerKeyword: ">",
				Search:         "",
			})
			require.NotEmpty(t, response.Results)
			row := response.Results[0]
			require.NotEmpty(t, row.Preview.PreviewTags)
			require.Equal(t, interp, row.Preview.PreviewTags[0].Label)

			var opts interactive.Options
			require.NoError(t, json.Unmarshal([]byte(row.Preview.PreviewData), &opts))
			require.Equal(t, interactive.PreviewModeInteractive, opts.Mode)
			require.Equal(t, interp, opts.Interpreter)
		})
	}
}

func TestInteractiveSessionPreservesLastUsedDirectoryUntilCommandRuns(t *testing.T) {
	lastUsedDir := t.TempDir()
	customDir := t.TempDir()
	if resolved, err := filepath.EvalSymlinks(customDir); err == nil {
		customDir = resolved
	}
	api := &shellQueryTestAPI{settings: map[string]string{
		shellDefaultWorkingDirectoryModeSettingKey: shellDefaultWorkingDirectoryModeCustom,
		shellDefaultWorkingDirectorySettingKey:     customDir,
	}}
	p := &ShellPlugin{api: api}
	p.initSessionStores()
	p.rememberWorkingDirectory(context.Background(), lastUsedDir)

	session, err := p.getOrStartInteractiveSession(interactive.Options{
		Interpreter: "bash",
		Directory:   customDir,
	}, interactive.DefaultSize())
	if err != nil {
		t.Skipf("interactive PTY unavailable in this environment: %v", err)
	}
	defer p.restartInteractiveShell("")

	// Wait briefly for the initial prompt cwd probe, then confirm last_used was not clobbered.
	time.Sleep(250 * time.Millisecond)
	require.Equal(t, lastUsedDir, p.lastUsedWorkingDirectory(context.Background()))

	require.True(t, session.Text("cd "+customDir+"; echo wox-shell-cwd-test"))
	require.True(t, session.Key(interactive.Key{Name: "enter"}))
	require.Eventually(t, func() bool {
		return p.lastUsedWorkingDirectory(context.Background()) == customDir
	}, 3*time.Second, 20*time.Millisecond)
}

func TestResetInteractiveShellClosesSessionAndRotatesID(t *testing.T) {
	savedDir := t.TempDir()
	api := &shellQueryTestAPI{settings: map[string]string{}}
	p := &ShellPlugin{api: api}
	p.initSessionStores()
	p.rememberWorkingDirectory(context.Background(), savedDir)

	session, err := p.getOrStartInteractiveSession(interactive.Options{
		Interpreter: "bash",
		Directory:   t.TempDir(),
	}, interactive.DefaultSize())
	if err != nil {
		t.Skipf("interactive PTY unavailable in this environment: %v", err)
	}
	defer p.restartInteractiveShell("")

	oldID := p.currentInteractiveID()
	p.ResetInteractiveShell()

	select {
	case <-session.Done():
	case <-time.After(3 * time.Second):
		t.Fatal("expected ResetInteractiveShell to close active interactive session")
	}
	require.NotEqual(t, oldID, p.currentInteractiveID())
	require.Equal(t, savedDir, p.lastUsedWorkingDirectory(context.Background()))
}

func TestInteractiveSessionRecordsDirectoryChangeWithoutCommandStart(t *testing.T) {
	t.Setenv("HISTCONTROL", "ignorespace")
	lastUsedDir := t.TempDir()
	customDir := t.TempDir()
	otherDir := t.TempDir()
	api := &shellQueryTestAPI{settings: map[string]string{
		shellDefaultWorkingDirectoryModeSettingKey: shellDefaultWorkingDirectoryModeCustom,
		shellDefaultWorkingDirectorySettingKey:     customDir,
	}}
	p := &ShellPlugin{api: api}
	p.initSessionStores()
	p.rememberWorkingDirectory(context.Background(), lastUsedDir)

	session, err := p.getOrStartInteractiveSession(interactive.Options{
		Interpreter: "bash",
		Directory:   customDir,
	}, interactive.DefaultSize())
	if err != nil {
		t.Skipf("interactive PTY unavailable in this environment: %v", err)
	}
	defer p.restartInteractiveShell("")

	// Startup prompt cwd echo must not clobber last_used_working_directory.
	time.Sleep(250 * time.Millisecond)
	require.Equal(t, lastUsedDir, p.lastUsedWorkingDirectory(context.Background()))

	// Leading-space command with HISTCONTROL=ignorespace omits OSC 633 start, only emitting cwd.
	require.True(t, session.Text(" cd "+otherDir))
	require.True(t, session.Key(interactive.Key{Name: "enter"}))
	require.Eventually(t, func() bool {
		return sameWorkingDirectory(p.lastUsedWorkingDirectory(context.Background()), otherDir)
	}, 3*time.Second, 20*time.Millisecond)

	// Subsequent cd back to the initial directory must also be recorded once interacted.
	require.True(t, session.Text(" cd "+customDir))
	require.True(t, session.Key(interactive.Key{Name: "enter"}))
	require.Eventually(t, func() bool {
		return sameWorkingDirectory(p.lastUsedWorkingDirectory(context.Background()), customDir)
	}, 3*time.Second, 20*time.Millisecond)
}
