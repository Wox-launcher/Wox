package wasmtyping

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"testing"
	"time"

	"wox/common"
	"wox/database"
	"wox/i18n"
	"wox/plugin"
	_ "wox/plugin/host/wasm"
	"wox/resource"
	"wox/setting"
	"wox/ui"
	"wox/ui/contract"
	"wox/util"

	"github.com/stretchr/testify/require"
)

// Query routing needs an active window snapshot even when measuring without a native window.
type benchmarkUI struct{ common.UI }

func (benchmarkUI) GetActiveWindowSnapshot(context.Context) common.ActiveWindowSnapshot {
	return common.ActiveWindowSnapshot{}
}

func (benchmarkUI) ClearToolbarMsg(context.Context, string) {}

type firstBatch struct {
	title string
	ready chan time.Time
	err   chan error
}

// Timestamp the first matching snapshot at the view boundary, before rendering.
func (v *firstBatch) ApplyQueryResponse(ctx context.Context, response contract.QueryResponse) {
	if ctx.Err() != nil {
		return
	}
	for _, row := range response.Response.Results {
		if row.Title == v.title {
			select {
			case v.ready <- time.Now():
			default:
			}
			return
		}
	}
}

func (v *firstBatch) ApplyQueryCompletionHint(context.Context, string, *plugin.QueryCompletionHint) {}
func (v *firstBatch) ApplyQueryError(_ context.Context, _ string, err error)                        { v.err <- err }

// BenchmarkTypingFirstBatch exercises Wox's normal query replacement, scheduling and UI batching.
func BenchmarkTypingFirstBatch(b *testing.B) {
	ctx := b.Context()
	root := b.TempDir()
	b.Setenv(util.TestWoxDataDirEnv, filepath.Join(root, "data"))
	b.Setenv(util.TestUserDataDirEnv, filepath.Join(root, "user"))
	require.NoError(b, util.GetLocation().Init())
	require.NoError(b, resource.Extract(ctx, func(string) bool { return true }))
	require.NoError(b, database.Init(ctx))
	require.NoError(b, setting.GetSettingManager().Init(ctx))
	require.NoError(b, i18n.GetI18nManager().UpdateLang(ctx, i18n.LangCodeEnUs))
	ui.GetUIManager()
	manager := plugin.GetPluginManager()
	manager.AttachUI(benchmarkUI{})
	dir := filepath.Join(root, "fixture")
	require.NoError(b, os.Mkdir(dir, 0700))
	wasm, err := os.ReadFile("../../../wox.plugin.rust/target/wasm32-wasip1/release/test_fixture_wasm.wasm")
	require.NoError(b, err)
	require.NoError(b, os.WriteFile(filepath.Join(dir, "fixture.wasm"), wasm, 0600))
	const id = "566ccaca-bc24-4ee8-a13d-3c43488931d3"
	manifest := `{"Id":"` + id + `","Name":"Typing fixture","Version":"1.0.0","MinWoxVersion":"2.0.0",
		"Runtime":"WASM","Entry":"fixture.wasm","Icon":"emoji:🔎","SupportedOS":["Macos","Windows","Linux"],
		"TriggerKeywords":["fixture"],"TriggerDebounceMs":{"fixture":0},
		"Commands":[{"Command":"slow-prefix","DebounceMs":0},{"Command":"slow-prefix-debounced","DebounceMs":35}]}`
	require.NoError(b, os.WriteFile(filepath.Join(dir, "plugin.json"), []byte(manifest), 0600))
	require.NoError(b, manager.LoadPlugin(ctx, dir))
	b.Cleanup(func() { manager.UnloadPlugin(context.Background(), manager.GetPluginInstanceById(id)) })

	services := ui.NewCoreServices()
	seq := 0
	start := func(b *testing.B, text, title string) (*firstBatch, time.Time) {
		seq++
		query := common.PlainQuery{QueryId: strconv.Itoa(seq), QueryType: plugin.QueryTypeInput, QueryText: "fixture " + text}
		view := &firstBatch{title: title, ready: make(chan time.Time, 1), err: make(chan error, 1)}
		started := time.Now()
		require.NoError(b, services.StartQuery(ctx, contract.QueryRequest{RequestID: query.QueryId, SessionID: "typing",
			Query: query, SentTimestamp: started.UnixMilli(), SkipCompletionHint: true}, view))
		return view, started
	}
	wait := func(b *testing.B, view *firstBatch, started time.Time) time.Duration {
		b.Helper()
		select {
		case at := <-view.ready:
			return at.Sub(started)
		case err := <-view.err:
			b.Fatal(err)
		case <-time.After(5 * time.Second):
			b.Fatalf("timed out waiting for %q", view.title)
		}
		return 0
	}
	for _, indexed := range []bool{false, true} {
		size, suffix := "0", ""
		if indexed {
			require.NoError(b, manager.SetProcessPermission(ctx, id, plugin.PermissionBackground, true))
			size, suffix = "50000", "-indexed"
		}
		workloads := []string{"warm", "executing"}
		if indexed {
			workloads = append(workloads, "debounced")
		}
		for _, workload := range workloads {
			b.Run(workload+suffix, func(b *testing.B) {
				view, started := start(b, "index-size", size)
				wait(b, view, started)
				command := ""
				switch workload {
				case "executing":
					command = "slow-prefix "
				case "debounced":
					command = "slow-prefix-debounced "
				}
				var samples []time.Duration
				for b.Loop() {
					for _, prefix := range []string{"i", "it", "ite", "item"} {
						view, started = start(b, command+prefix, "echo:"+prefix)
						if prefix != "item" {
							time.Sleep(time.Until(started.Add(20 * time.Millisecond)))
						}
					}
					samples = append(samples, wait(b, view, started))
				}
				slices.Sort(samples)
				b.ReportMetric(float64(samples[(95*len(samples)+99)/100-1])/float64(time.Millisecond), "ms/first-batch-p95")
			})
		}
	}
}
