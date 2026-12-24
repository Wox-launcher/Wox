package feedback

import (
	"context"
	"net/url"
	"os"
	"slices"
	"strings"
	"testing"
	"wox/plugin"
	"wox/supervisor"
	"wox/updater"
	"wox/util"

	"gopkg.in/yaml.v3"
)

// TestGitHubIssueURLPrefills checks the shared URL path used by bug, feature, and crash actions.
func TestGitHubIssueURLPrefills(t *testing.T) {
	t.Setenv("XDG_CURRENT_DESKTOP", "GNOME")
	t.Setenv("XDG_SESSION_TYPE", "x11")
	t.Setenv("WAYLAND_DISPLAY", "")
	t.Setenv("DISPLAY", ":0")
	for _, template := range []string{feedbackBugTemplate, feedbackFeatureTemplate} {
		issueURL, err := url.Parse(githubIssueURL(template, "Test & details", updater.CURRENT_VERSION))
		if err != nil {
			t.Fatal(err)
		}
		query := issueURL.Query()
		formData, err := os.ReadFile("../../../../.github/ISSUE_TEMPLATE/" + template)
		if err != nil {
			t.Fatal(err)
		}
		var form struct {
			Body []struct {
				Type, ID    string
				Validations struct{ Required bool }
			}
		}
		if err := yaml.Unmarshal(formData, &form); err != nil {
			t.Fatal(err)
		}
		for _, field := range form.Body {
			if template == feedbackFeatureTemplate && field.ID == "platform" {
				t.Error("feature form must not ask for a platform")
			}
			if field.Type == "dropdown" {
				t.Errorf("%s: %s must be a text field", template, field.ID)
			}
			if field.ID == "linux_environment" && field.Validations.Required {
				t.Error("Linux environment must be optional")
			}
			if field.Type == "input" && field.ID != "linux_environment" && !query.Has(field.ID) {
				t.Errorf("%s: missing prefill for %s", template, field.ID)
			}
		}
		platform := "Linux"
		if util.IsWindows() {
			platform = "Windows"
		} else if util.IsMacOS() {
			platform = "macOS"
		}
		if template == feedbackFeatureTemplate {
			platform = ""
			if query.Has("platform") {
				t.Error("feature URL must not include a platform")
			}
		}
		for key, want := range map[string]string{
			"template": template, "title": "Test & details", "wox_version": updater.CURRENT_VERSION, "platform": platform,
		} {
			if query.Get(key) != want {
				t.Errorf("%s: %s = %q, want %q", template, key, query.Get(key), want)
			}
		}
		wantEnvironment := ""
		if template == feedbackBugTemplate && util.IsLinux() {
			wantEnvironment = "GNOME / X11 (Xorg)"
		}
		if query.Get("linux_environment") != wantEnvironment {
			t.Errorf("%s: Linux environment = %q, want %q", template, query.Get("linux_environment"), wantEnvironment)
		}
		for _, key := range []string{"desktop_environment", "display_server"} {
			if query.Has(key) {
				t.Errorf("%s: obsolete parameter %s", template, key)
			}
		}
	}
}

type feedbackTestAPI struct {
	plugin.API
}

func (feedbackTestAPI) GetTranslation(ctx context.Context, key string) string {
	return key
}

func TestQueryShowsCommonOperationsByDefault(t *testing.T) {
	previousEnv := util.ProdEnv
	util.ProdEnv = ""
	t.Cleanup(func() { util.ProdEnv = previousEnv })
	if err := util.GetLocation().Init(); err != nil {
		t.Fatalf("init location: %v", err)
	}

	pluginInstance := &FeedbackPlugin{api: feedbackTestAPI{}}

	response := pluginInstance.Query(context.Background(), plugin.Query{})
	if len(response.Results) != 4 {
		t.Fatalf("default feedback query should show 4 operations, got %d", len(response.Results))
	}

	wantTitles := []string{
		"i18n:plugin_feedback_bug_title",
		"i18n:plugin_feedback_feature_title",
		"i18n:plugin_feedback_clear_logs_title",
		"i18n:plugin_feedback_debug_enable_title",
	}
	for i, want := range wantTitles {
		if response.Results[i].Title != want {
			t.Fatalf("default result %d title = %q, want %q", i, response.Results[i].Title, want)
		}
		if response.Results[i].Preview.PreviewData != "" {
			t.Fatalf("default result %d should not have a preview", i)
		}
	}
}

func TestFeedbackRestartOnlyShownInProduction(t *testing.T) {
	previousEnv := util.ProdEnv
	t.Cleanup(func() { util.ProdEnv = previousEnv })
	p := &FeedbackPlugin{api: feedbackTestAPI{}}
	for _, production := range []bool{false, true} {
		util.ProdEnv = ""
		if production {
			util.ProdEnv = "true"
		}
		results := p.Query(context.Background(), plugin.Query{}).Results
		want := 4
		if production {
			want = 5
		}
		if len(results) != want {
			t.Fatalf("production=%t: got %d results, want %d", production, len(results), want)
		}
		for i, result := range results {
			group, groupScore := "i18n:plugin_feedback_group_debugging", int64(100)
			if i < 2 {
				group, groupScore = "i18n:plugin_feedback_group_feedback", 200
			}
			if result.Group != group || result.GroupScore != groupScore {
				t.Fatalf("production=%t: result %q group=%q score=%d, want %q score=%d", production, result.IdentityKey, result.Group, result.GroupScore, group, groupScore)
			}
		}
		if production {
			result := results[3]
			if result.Title != "i18n:plugin_feedback_restart_without_plugins_title" || len(result.Actions) != 1 || !result.Actions[0].IsDefault || result.Actions[0].Action == nil {
				t.Fatalf("invalid troubleshooting restart result: %+v", result)
			}
		}
	}
}

func TestFeedbackRestartRestoresPluginsInTroubleshootingMode(t *testing.T) {
	previousArgs := os.Args
	t.Cleanup(func() { os.Args = previousArgs })
	p := &FeedbackPlugin{api: feedbackTestAPI{}}
	for _, disabled := range []bool{false, true} {
		os.Args = []string{"wox.exe"}
		title := "i18n:plugin_feedback_restart_without_plugins_title"
		subtitle := "i18n:plugin_feedback_restart_without_plugins_subtitle"
		if disabled {
			os.Args = append(os.Args, util.ArgNoThirdPartyPlugins)
			title = "i18n:plugin_feedback_restart_title"
			subtitle = "i18n:plugin_feedback_restart_subtitle"
		}
		result := p.buildRestartResult()
		if result.Title != title || result.SubTitle != subtitle || result.Actions[0].Name != title {
			t.Fatalf("disabled=%t: unexpected restart result: %+v", disabled, result)
		}
		if !strings.Contains(result.Icon.ImageData, `stroke="var(--wox-theme-icon-color)"`) {
			t.Fatal("restart result icon must follow the launcher theme")
		}
	}
}

func TestQueryUnknownCommandReturnsNoResults(t *testing.T) {
	pluginInstance := &FeedbackPlugin{api: feedbackTestAPI{}}

	response := pluginInstance.Query(context.Background(), plugin.Query{Command: "unknown"})
	if len(response.Results) != 0 {
		t.Fatalf("unknown command should return no results, got %d", len(response.Results))
	}
}

func TestQueryCrashCommandListsCrashOrEmptyState(t *testing.T) {
	pluginInstance := &FeedbackPlugin{api: feedbackTestAPI{}}

	response := pluginInstance.Query(context.Background(), plugin.Query{Command: feedbackCommandCrash})
	if len(response.Results) == 0 {
		if response.EmptyState == nil || response.EmptyState.Title != "i18n:plugin_feedback_no_crashes_title" {
			t.Fatalf("crash command empty state = %+v", response.EmptyState)
		}
		return
	}
	if response.EmptyState != nil || response.Results[0].Title == "i18n:plugin_feedback_no_crashes_title" {
		t.Fatal("crash command should only list real incidents")
	}
	if response.Results[0].Title == "i18n:plugin_feedback_bug_title" {
		t.Fatal("crash command should not show the default bug operation")
	}
}

// TestBuildCrashIncidentResultPreservesNewestFirstOrdering verifies the score used by the launcher cache.
func TestBuildCrashIncidentResultPreservesNewestFirstOrdering(t *testing.T) {
	pluginInstance := &FeedbackPlugin{api: feedbackTestAPI{}}

	older := pluginInstance.buildCrashIncidentResult(context.Background(), supervisor.CrashIncident{
		ID:         "older",
		DetectedAt: 100,
	})
	newer := pluginInstance.buildCrashIncidentResult(context.Background(), supervisor.CrashIncident{
		ID:         "newer",
		DetectedAt: 200,
	})

	if newer.Score <= older.Score {
		t.Fatalf("newer crash should have a higher result score, newer=%d older=%d", newer.Score, older.Score)
	}
}

func TestCrashIssueURLPrefillsFingerprintAndSummary(t *testing.T) {
	incident := supervisor.CrashIncident{
		ID:         "1797412585400-123",
		DetectedAt: 1797412585400,
		ExitCode:   2,
		DurationMs: 4200,
		Version:    "2.5.2",
		Trace: &supervisor.CrashTrace{
			Source: supervisor.CrashTraceSourceGoCrashLog,
			Kind:   supervisor.CrashTraceKindPanic,
			Reason: "secret /Users/alice/token",
			Goroutines: []supervisor.CrashGoroutine{
				{
					ID:    1,
					State: "running",
					Frames: []supervisor.CrashStackFrame{
						{
							Function: "wox/ui/launcher.(*Launcher).UpdateResults",
							File:     "/Users/alice/Projects/Wox/wox.core/ui/launcher/launcher.go",
							Line:     382,
						},
					},
				},
			},
		},
	}

	rawURL := crashIssueURL(incident)
	if len(rawURL) > 2000 {
		t.Fatalf("crashIssueURL too long (%d bytes)", len(rawURL))
	}
	parsed, err := url.Parse(rawURL)
	if err != nil {
		t.Fatal(err)
	}
	q := parsed.Query()
	title := q.Get("title")
	desc := q.Get("description")
	fp := supervisor.SanitizeCrashTrace(incident.Trace).Fingerprint
	if !strings.Contains(title, "["+fp+"]") {
		t.Fatalf("title %q missing fingerprint %q", title, fp)
	}
	for _, want := range []string{"Crash ID: " + fp, "Version: 2.5.2", "wox/ui/launcher.(*Launcher).UpdateResults", "wox.core/ui/launcher/launcher.go:382"} {
		if !strings.Contains(desc, want) {
			t.Fatalf("description missing %q:\n%s", want, desc)
		}
	}
	for _, forbidden := range []string{"alice", "secret", "/Users/"} {
		if strings.Contains(rawURL, forbidden) || strings.Contains(desc, forbidden) {
			t.Fatalf("URL/description leaked %q:\n%s", forbidden, desc)
		}
	}

	p := &FeedbackPlugin{api: feedbackTestAPI{}}
	res := p.buildCrashIncidentResult(context.Background(), incident)
	if !strings.Contains(res.Preview.PreviewData, "plugin_feedback_crash_fingerprint") || !strings.Contains(res.Preview.PreviewData, "plugin_feedback_crash_reason_redacted") {
		t.Fatalf("preview missing i18n keys:\n%s", res.Preview.PreviewData)
	}
	if strings.Contains(res.Preview.PreviewData, "Crash ID: "+fp) {
		t.Fatalf("preview duplicated Crash ID inside code block:\n%s", res.Preview.PreviewData)
	}

	// Non-release version and invalid signal must be excluded from GitHub issue summary just like summary.json.
	nonRelease := incident
	nonRelease.Version = "dev-secret-branch"
	nonRelease.Signal = "SIGFAKE"
	nonReleaseSummary := url.QueryEscape(crashIssueURL(nonRelease))
	if strings.Contains(nonReleaseSummary, "dev-secret-branch") || strings.Contains(nonReleaseSummary, "SIGFAKE") {
		t.Fatalf("crashIssueURL leaked non-release version or invalid signal")
	}
}

// TestFeedbackDiagnosticModes verifies that changing one session mode preserves the other.
func TestFeedbackDiagnosticModes(t *testing.T) {
	previous := os.Args
	t.Cleanup(func() { os.Args = previous })
	p := &FeedbackPlugin{api: feedbackTestAPI{}}
	for _, debugMode := range []bool{false, true} {
		for _, pluginsDisabled := range []bool{false, true} {
			os.Args = append([]string{"wox"}, feedbackRestartArgs(debugMode, pluginsDisabled)...)
			result := p.buildDebugResult()
			want := "i18n:plugin_feedback_debug_enable_title"
			if debugMode {
				want = "i18n:plugin_feedback_debug_disable_title"
			}
			if result.Title != want || result.Actions[0].Action == nil || !result.Actions[0].PreventHideAfterAction {
				t.Fatalf("invalid debug action: %+v", result)
			}
			args := feedbackRestartArgs(!debugMode, pluginsDisabled)
			if slices.Contains(args, supervisor.ArgDebugMode) != !debugMode || slices.Contains(args, util.ArgNoThirdPartyPlugins) != pluginsDisabled {
				t.Fatalf("debug toggle changed plugin mode: %v", args)
			}
			args = feedbackRestartArgs(debugMode, !pluginsDisabled)
			if slices.Contains(args, supervisor.ArgDebugMode) != debugMode || slices.Contains(args, util.ArgNoThirdPartyPlugins) != !pluginsDisabled {
				t.Fatalf("plugin toggle changed debug mode: %v", args)
			}
		}
	}
}
