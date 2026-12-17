package feedback

import (
	"archive/zip"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
	"wox/common"
	"wox/plugin"
	"wox/plugin/system"
	"wox/plugin/system/browser_bookmark/indexstats"
	"wox/supervisor"
	"wox/ui"
)

type feedbackBookmarkFixture struct{ plugin.Plugin }

func (feedbackBookmarkFixture) BookmarkIndexSummary() *indexstats.Summary {
	return &indexstats.Summary{AccountBookmarks: indexstats.Source{FilesIndexed: 1, Entries: 2, Errors: indexstats.Errors{InvalidJSON: true}}}
}

// Old private archives and a restarted session must never supply the public attachment.
func TestFeedbackPublicPackage(t *testing.T) {
	root := t.TempDir()
	supervisor.SetDataDirectory(root)
	t.Cleanup(func() { supervisor.SetDataDirectory("") })
	manager := supervisor.GetManager()
	if err := manager.EnsureDirectories(); err != nil {
		t.Fatal(err)
	}
	const marker = "synthetic-private-value"
	private := filepath.Join(manager.CrashReportsDirectory(), "old.zip")
	for _, path := range []string{private, filepath.Join(manager.LogDirectory(), "wox.log"), filepath.Join(manager.LogDirectory(), "wox.20261129.log"), manager.BreadcrumbPath(), filepath.Join(manager.CrashDumpsDirectory(), "wox.dmp")} {
		if err := os.WriteFile(path, []byte(marker), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := manager.SaveState(supervisor.State{LastExportPath: marker}); err != nil {
		t.Fatal(err)
	}
	incident := supervisor.CrashIncident{
		ID:         marker,
		Signal:     marker,
		Version:    "2.5.0-beta.1",
		DetectedAt: 42,
		DurationMs: 900,
		ExitCode:   17,
		ReportPath: private,
		DumpPath:   marker,
		DebugMode:  true,
		Trace: &supervisor.CrashTrace{
			Source:      supervisor.CrashTraceSourceGoCrashLog,
			Kind:        supervisor.CrashTraceKindPanic,
			Fingerprint: marker,
			Reason:      "runtime error: " + marker,
			Goroutines: []supervisor.CrashGoroutine{
				{
					ID:    1,
					State: "running",
					Frames: []supervisor.CrashStackFrame{
						{
							Function: "wox/main.run",
							File:     "/Users/" + marker + "/Projects/Wox/wox.core/main.go",
							Line:     185,
						},
					},
				},
			},
		},
	}
	for _, event := range []*supervisor.CrashIncident{nil, &incident} {
		reportToShare := buildFeedbackReport(context.Background(), event, func(context.Context) feedbackSession {
			if event != nil {
				t.Fatal("historical report read the current session")
			}
			return feedbackSessionFromDiagnostics(
				[]system.DiagnosticRuntimeStatus{{Runtime: plugin.PLUGIN_RUNTIME_NODEJS, Status: plugin.RuntimeHostStatus{LastStartError: marker, ExecutablePath: marker, StatusCode: plugin.RuntimeHostStatusStartFailed, StartFailure: plugin.RuntimeHostStartEarlyExit}}},
				ui.UIPerformanceSnapshot{RenderMode: ui.RenderModeGPU, PresentedFrameCount: 12},
				[]plugin.PluginQueryMetrics{{PluginID: marker, TotalQueries: 15, P95: 20 * time.Millisecond}, {PluginID: "builtin"}},
				func(id string) *plugin.Instance {
					if id == common.BrowserBookmarkPluginID {
						return &plugin.Instance{Plugin: feedbackBookmarkFixture{}, IsSystemPlugin: true}
					}
					return &plugin.Instance{Metadata: plugin.Metadata{Id: id, Name: marker}, IsSystemPlugin: id == "builtin"}
				},
			)
		})
		path, err := reportToShare.writePackage(feedbackReportDirectory())
		if err != nil {
			t.Fatal(err)
		}
		archive, err := zip.OpenReader(path)
		if err != nil {
			t.Fatal(err)
		}
		defer archive.Close()
		if len(archive.File) != 1 || archive.File[0].Name != "summary.json" {
			t.Fatalf("unexpected public ZIP entries in %s", path)
		}
		entry, err := archive.File[0].Open()
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(entry)
		entry.Close()
		if err != nil || strings.Contains(string(data), marker) || strings.Contains(string(data), root) {
			t.Fatalf("invalid public summary: %v", err)
		}
		var report feedbackReport
		if err := json.Unmarshal(data, &report); err != nil {
			t.Fatal(err)
		}
		if event == nil {
			if report.Session == nil || report.Crash != nil || len(report.Session.Hosts) != 1 || report.Session.Hosts[0].StartFailure != plugin.RuntimeHostStartEarlyExit || len(report.Session.Queries) != 2 || report.Session.Queries[0].P95Ms != 20 || report.Session.Queries[0].Total != 15 || report.Session.Queries[1].SystemPluginID != "builtin" || report.Session.Frames != 12 {
				t.Fatalf("missing session diagnostics: %s", data)
			}
			if report.Session.BookmarkIndex == nil || *report.Session.BookmarkIndex != *(feedbackBookmarkFixture{}).BookmarkIndexSummary() {
				t.Fatalf("missing bookmark index in public ZIP: %s", data)
			}
		} else if report.Session != nil || report.Crash == nil || report.Crash.Version != incident.Version || report.Crash.ExitCode != 17 || report.Crash.DetectedAt != 42 || report.Crash.DurationMs != 900 || report.Crash.Signal != "" || !report.Crash.DebugMode || report.Crash.Trace == nil || !report.Crash.Trace.ReasonRedacted || len(report.Crash.Trace.Fingerprint) != 8 || len(report.Crash.Trace.Goroutines) != 1 || report.Crash.Trace.Goroutines[0].Frames[0].File != "wox.core/main.go" {
			t.Fatalf("unexpected incident summary: %s", data)
		}
	}
	incident.Signal = syscall.Signal(6).String()
	incident.Version = marker
	crash := buildFeedbackReport(context.Background(), &incident, nil).Crash
	if crash.Signal != incident.Signal || crash.Version != "" {
		t.Fatalf("unexpected signal/version projection: %+v", crash)
	}
}
