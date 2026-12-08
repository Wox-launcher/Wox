package system

import (
	"archive/zip"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"syscall"
	"time"
	"wox/common"
	"wox/plugin"
	"wox/plugin/system/browser_bookmark/indexstats"
	"wox/supervisor"
	"wox/ui"
	"wox/updater"
	"wox/util"
)

// The public attachment is built from measurements. Raw logs, dumps and plugin output
// can contain arbitrary user content, including in archives made by older versions.
type feedbackReport struct {
	SchemaVersion int              `json:"schemaVersion"`
	WoxVersion    string           `json:"reporterVersion"`
	OS            string           `json:"reporterOS"`
	Arch          string           `json:"reporterArch"`
	WindowsBuild  string           `json:"reporterWindowsBuild,omitempty"`
	Session       *feedbackSession `json:"session,omitempty"`
	Crash         *feedbackCrash   `json:"crash,omitempty"`
}

type feedbackSession struct {
	BookmarkIndex *indexstats.Summary   `json:"bookmarkIndex,omitempty"`
	DebugMode     bool                  `json:"debugMode"`
	Hosts         []doctorHostHealth    `json:"hosts"`
	RenderMode    ui.RenderMode         `json:"renderMode"`
	Frames        uint64                `json:"presentedFrames"`
	Queries       []feedbackQueryTiming `json:"pluginQueries"`
}

type feedbackQueryTiming struct {
	SystemPluginID string  `json:"systemPluginId,omitempty"`
	Samples        int     `json:"samples"`
	Total          uint64  `json:"queries"`
	Slow           uint64  `json:"slow"`
	Timeouts       uint64  `json:"timeouts"`
	Panics         uint64  `json:"panics"`
	P50Ms          float64 `json:"p50Ms"`
	P95Ms          float64 `json:"p95Ms"`
}

type feedbackCrash struct {
	Version    string `json:"version,omitempty"`
	DetectedAt int64  `json:"detectedAt"`
	ExitCode   int    `json:"exitCode"`
	Signal     string `json:"signal,omitempty"`
	DurationMs int64  `json:"durationMs"`
}

var feedbackReleaseVersion = regexp.MustCompile(`^[0-9]{1,5}\.[0-9]{1,5}\.[0-9]{1,5}(-(alpha|beta|rc)\.[0-9]{1,5})?$`)

// buildFeedbackReport keeps a historical incident independent of the restarted session.
func buildFeedbackReport(ctx context.Context, incident *supervisor.CrashIncident, snapshotSession func(context.Context) feedbackSession) feedbackReport {
	report := feedbackReport{SchemaVersion: 1, WoxVersion: updater.CURRENT_VERSION, OS: runtime.GOOS, Arch: runtime.GOARCH, WindowsBuild: util.WindowsBuild()}
	if incident != nil {
		crash := &feedbackCrash{DetectedAt: incident.DetectedAt, ExitCode: incident.ExitCode, DurationMs: incident.DurationMs}
		if feedbackReleaseVersion.MatchString(incident.Version) {
			crash.Version = incident.Version
		}
		// Older incidents can have a free-form wait error in the signal field.
		for n := syscall.Signal(1); n <= 64; n++ {
			if n.String() == incident.Signal {
				crash.Signal = n.String()
				break
			}
		}
		report.Crash = crash
		return report
	}
	session := snapshotSession(ctx)
	report.Session = &session
	return report
}

// snapshotFeedbackSession collects current measurements only for reports about this session.
func snapshotFeedbackSession(ctx context.Context) feedbackSession {
	manager := plugin.GetPluginManager()
	return feedbackSessionFromDiagnostics(snapshotDoctorHosts(ctx), ui.GetUIManager().SnapshotPerformanceDiagnostics(ctx), manager.SnapshotPluginQueryMetrics(ctx), manager.GetPluginInstanceById)
}

// feedbackSessionFromDiagnostics excludes third-party identity and free-form host errors.
func feedbackSessionFromDiagnostics(hosts []doctorRuntimeStatus, performance ui.UIPerformanceSnapshot, metrics []plugin.PluginQueryMetrics, lookup func(string) *plugin.Instance) feedbackSession {
	session := feedbackSession{DebugMode: supervisor.DebugModeEnabled(), Hosts: diagnosticHostHealth(hosts), RenderMode: performance.RenderMode, Frames: performance.PresentedFrameCount, Queries: make([]feedbackQueryTiming, 0, len(metrics))}
	if instance := lookup(common.BrowserBookmarkPluginID); instance != nil && instance.IsSystemPlugin {
		if provider, ok := instance.Plugin.(interface{ BookmarkIndexSummary() *indexstats.Summary }); ok {
			session.BookmarkIndex = provider.BookmarkIndexSummary()
		}
	}
	for _, metric := range metrics {
		timing := feedbackQueryTiming{Samples: metric.Samples, Total: metric.TotalQueries, Slow: metric.SlowQueries, Timeouts: metric.TimeoutCount, Panics: metric.PanicCount, P50Ms: doctorMilliseconds(metric.P50), P95Ms: doctorMilliseconds(metric.P95)}
		if instance := lookup(metric.PluginID); instance != nil && instance.IsSystemPlugin {
			timing.SystemPluginID = instance.Metadata.Id
		}
		session.Queries = append(session.Queries, timing)
	}
	return session
}

const retainedDiagnosticExports = 5

// writePackage publishes one fresh ZIP per action, even for a previously packaged incident.
func (r feedbackReport) writePackage(dir string) (string, error) {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return "", err
	}
	file, err := os.CreateTemp(dir, "wox-feedback-*.zip")
	if err != nil {
		return "", err
	}
	archive := zip.NewWriter(file)
	entry, err := archive.Create("summary.json")
	if err == nil {
		encoder := json.NewEncoder(entry)
		encoder.SetIndent("", "  ")
		err = encoder.Encode(r)
	}
	if err = errors.Join(err, archive.Close(), file.Close()); err != nil {
		_ = os.Remove(file.Name())
		return "", err
	}
	pruneOldDiagnosticExports(dir, "wox-feedback-", ".zip", retainedDiagnosticExports)
	return file.Name(), nil
}

// pruneOldDiagnosticExports keeps generated shareable reports bounded locally.
func pruneOldDiagnosticExports(dir, prefix, suffix string, keep int) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	type item struct {
		path    string
		modTime time.Time
	}
	var items []item
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if !strings.HasPrefix(name, prefix) || !strings.HasSuffix(name, suffix) {
			continue
		}
		info, infoErr := entry.Info()
		if infoErr == nil {
			items = append(items, item{path: filepath.Join(dir, name), modTime: info.ModTime()})
		}
	}
	sort.Slice(items, func(i, j int) bool { return items[i].modTime.After(items[j].modTime) })
	if len(items) <= keep {
		return
	}
	for _, old := range items[keep:] {
		_ = os.Remove(old.path)
	}
}

func feedbackReportDirectory() string {
	return filepath.Join(supervisor.GetManager().ExportsDirectory(), "shareable")
}
