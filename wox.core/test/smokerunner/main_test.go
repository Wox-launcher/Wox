package main

import (
	"bytes"
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"

	"wox/cloudsync"
	"wox/common"
	"wox/setting"
	"wox/test/smokefixture"
	"wox/test/smokeperf"
	"wox/test/smokereport"
)

// TestCoreSmokeSuiteCompilesEachPackageOnce keeps the PR subset small and single-process.
func TestCoreSmokeSuiteCompilesEachPackageOnce(t *testing.T) {
	t.Chdir(filepath.Join("..", ".."))
	for goos, clipboardPattern := range map[string]string{"windows": "^Test001|^Test002", "darwin": "^Test001", "linux": "^Test001"} {
		targets, err := smokeSuiteTargets("", "core", goos)
		if err != nil {
			t.Fatal(err)
		}
		want := []smokeTarget{
			{"test/smoke/launcher/plugin/app", "^Test001"},
			{"test/smoke/launcher/plugin/filesearch", "^Test001"},
			{"test/smoke/launcher/plugin/clipboard", clipboardPattern},
			{"test/smoke/launcher/plugin/calculator", "^Test001"},
			{"test/smoke/launcher", "^Test009|^Test047"},
			{"test/smoke/launcher/plugin/singlefile", "^Test002"},
		}
		if !reflect.DeepEqual(targets, want) {
			t.Fatalf("%s core targets = %+v, want %+v", goos, targets, want)
		}
		for _, target := range targets {
			if smokePackageUsesSupervisor(target.dir) {
				t.Fatalf("unexpected supervisor target: %+v", target)
			}
		}
		if err := duplicateSmokeBinaries(targets); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := smokeSuiteTargets("perf", "core", runtime.GOOS); err == nil {
		t.Fatal("combined -suite and -case should be rejected")
	}
	if _, err := smokeSuiteTargets("", "unknown", runtime.GOOS); err == nil {
		t.Fatal("unknown suite should be rejected")
	}
}

// TestSeedSmokeSettings checks fixture defaults and preserves settings changed by earlier cases.
func TestSeedSmokeSettings(t *testing.T) {
	directory := t.TempDir()
	if err := seedSmokeSettings(directory); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite3", filepath.Join(directory, "wox.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var value string
	if err := db.QueryRow("SELECT value FROM wox_settings WHERE key = ?", "MainHotkey@"+runtime.GOOS).Scan(&value); err != nil {
		t.Fatal(err)
	}
	if value != "ctrl+shift+alt+f12" {
		t.Fatalf("main hotkey = %q", value)
	}
	if err := db.QueryRow("SELECT value FROM wox_settings WHERE key = ?", "ActionPanelHotkey@"+runtime.GOOS).Scan(&value); err != nil || value != setting.DefaultActionPanelHotkey() {
		t.Fatalf("action panel hotkey = %q, err=%v", value, err)
	}
	if err := db.QueryRow("SELECT value FROM wox_settings WHERE key = ?", "HolidayDecorations").Scan(&value); err != nil || value != "false" {
		t.Fatalf("holiday decorations = %q, err=%v", value, err)
	}
	if err := db.QueryRow("SELECT value FROM plugin_settings WHERE plugin_id = ? AND key = ?", common.MediaPlayerPluginID, "showPlaybackIndicator").Scan(&value); err != nil || value != "false" {
		t.Fatalf("playback indicator = %q, err=%v", value, err)
	}
	if _, err := db.Exec("UPDATE wox_settings SET value = ? WHERE key = ?", "f12", "MainHotkey@"+runtime.GOOS); err != nil {
		t.Fatal(err)
	}
	key := cloudsync.PluginBackgroundSettingPrefix + smokefixture.SlowNodePluginID
	if err := db.QueryRow("SELECT value FROM wox_settings WHERE key = ?", key).Scan(&value); err != nil || value != "true" {
		t.Fatalf("slow plugin background permission = %q, err=%v", value, err)
	}
	if _, err := db.Exec("UPDATE wox_settings SET value = 'false' WHERE key = ?", key); err != nil {
		t.Fatal(err)
	}
	if err := seedSmokeSettings(directory); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow("SELECT value FROM wox_settings WHERE key = ?", "MainHotkey@"+runtime.GOOS).Scan(&value); err != nil || value != "f12" {
		t.Fatalf("existing main hotkey = %q, err=%v", value, err)
	}
	if err := db.QueryRow("SELECT value FROM wox_settings WHERE key = ?", key).Scan(&value); err != nil || value != "false" {
		t.Fatalf("saved background permission = %q, err=%v", value, err)
	}
}

// TestSuiteControlAddressSeparatesLaunches covers the Windows pipe and Unix socket naming policy.
func TestSuiteControlAddressSeparatesLaunches(t *testing.T) {
	directory := t.TempDir()
	first := suiteControlAddress(directory, 1)
	second := suiteControlAddress(directory, 2)
	if first == second {
		t.Fatalf("successive launches share control address %q", first)
	}
	if first != suiteControlAddress(directory, 1) {
		t.Fatal("a launch's control address changed")
	}
}

func TestSmokePackageUsesSupervisorForCrashAndRestore(t *testing.T) {
	if !smokePackageUsesSupervisor("test/smoke/supervisor") || !smokePackageUsesSupervisor("test/smoke/setting/data") {
		t.Fatal("crash restart and backup restore must run under the supervisor")
	}
	if smokePackageUsesSupervisor("test/smoke/setting/privacy") || smokePackageUsesSupervisor("test/smoke/launcher") {
		t.Fatal("unrelated packages were marked as supervisor-owned")
	}
}

func TestSuiteArtifactRootCreatesConfiguredDirectory(t *testing.T) {
	root, err := suiteArtifactRoot()
	if err != nil {
		t.Fatal(err)
	}
	if root != defaultSmokeArtifactRoot() {
		t.Fatalf("unset artifact root = %q, want %q", root, defaultSmokeArtifactRoot())
	}

	configured := filepath.Join(t.TempDir(), "artifacts", "smoke")
	t.Setenv(smokeArtifactDirEnvironment, configured)
	root, err = suiteArtifactRoot()
	if err != nil {
		t.Fatal(err)
	}
	if root != configured {
		t.Fatalf("artifact root = %q, want %q", root, configured)
	}
	if info, statErr := os.Stat(configured); statErr != nil || !info.IsDir() {
		t.Fatalf("artifact root was not created: %v", statErr)
	}
}

func TestWaitForAppIndexSettledReturnsWhenTheIndexAppears(t *testing.T) {
	woxDataDirectory := t.TempDir()
	cachePath := filepath.Join(woxDataDirectory, appIndexCacheRelativePath)
	if err := os.MkdirAll(filepath.Dir(cachePath), 0o755); err != nil {
		t.Fatal(err)
	}
	go func() {
		time.Sleep(150 * time.Millisecond)
		_ = os.WriteFile(cachePath, []byte(`{"version":14,"apps":[]}`), 0o644)
	}()

	start := time.Now()
	waitForAppIndexSettled(context.Background(), woxDataDirectory)
	elapsed := time.Since(start)
	if elapsed < 100*time.Millisecond {
		t.Fatalf("wait returned after %s, want it to block until the index existed", elapsed)
	}
	if elapsed >= appIndexSettleTimeout {
		t.Fatalf("wait returned after %s, want it to notice the index instead of burning the budget", elapsed)
	}
}

func TestWaitForAppIndexSettledStopsWithTheSuiteContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	start := time.Now()
	waitForAppIndexSettled(ctx, t.TempDir())
	if elapsed := time.Since(start); elapsed >= appIndexSettleTimeout {
		t.Fatalf("cancelled wait took %s, want a prompt return", elapsed)
	}
}

func TestSmokeTestArgs(t *testing.T) {
	directory := t.TempDir()
	t.Chdir(directory)
	caseDirectory := filepath.Join("test", "smoke", "launcher", "plugin", "calculator")
	if err := os.MkdirAll(caseDirectory, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(caseDirectory, "001_launcher_query_calculator_test.go"), nil, 0o644); err != nil {
		t.Fatal(err)
	}

	if _, err := smokeTargets("missing-package"); err == nil {
		t.Fatal("missing package selector should fail")
	}
	all, err := smokeTargets("")
	if err != nil {
		t.Fatal(err)
	}
	want := []smokeTarget{{dir: "test/smoke/launcher/plugin/calculator"}}
	if !reflect.DeepEqual(all, want) {
		t.Fatalf("all smoke targets = %+v, want %+v", all, want)
	}
	one, err := smokeTargets("launcher/plugin/calculator/001")
	if err != nil {
		t.Fatal(err)
	}
	wantOne := []smokeTarget{{dir: "test/smoke/launcher/plugin/calculator", runPattern: "^Test001"}}
	if !reflect.DeepEqual(one, wantOne) {
		t.Fatalf("single smoke targets = %+v, want %+v", one, wantOne)
	}
	pkg, err := smokeTargets("launcher/plugin/calculator")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(pkg, want) {
		t.Fatalf("package smoke targets = %+v, want %+v", pkg, want)
	}

	compileArgs := smokeCompileArgs("bins", []smokeTarget{
		{dir: "test/smoke/launcher"},
		{dir: "test/smoke/perf"},
	})
	wantCompile := []string{"test", "-tags", "wox_ui_smoke", "-c", "-o", "bins", "./test/smoke/launcher", "./test/smoke/perf"}
	if !reflect.DeepEqual(compileArgs, wantCompile) {
		t.Fatalf("compile args = %v, want %v", compileArgs, wantCompile)
	}
	runArgs := smokeRunArgs(wantOne[0])
	wantRun := []string{"-test.failfast", "-test.count=1", "-test.v", "-test.timeout", smokePackageTimeout, "-test.run", "^Test001"}
	if !reflect.DeepEqual(runArgs, wantRun) {
		t.Fatalf("run args = %v, want %v", runArgs, wantRun)
	}
	if err := duplicateSmokeBinaries([]smokeTarget{{dir: "a/ui"}, {dir: "b/ui"}}); err == nil {
		t.Fatal("packages that share a binary name should fail")
	}
}

// TestRemainingCases uses this binary's own test list to check selection across consecutive failures.
func TestRemainingCases(t *testing.T) {
	binary, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	target := smokeTarget{dir: ".", runPattern: "^TestRemainingCases$|^TestSeedSmokeSettings$|^TestSmokeTestArgs$"}
	results := []smokeCaseResult{
		{name: "./TestSeedSmokeSettings", status: smokeStatusPass},
		{name: "./TestRemainingCases", status: smokeStatusFail},
	}
	pattern, err := target.remainingCases(t.Context(), binary, results)
	if err != nil || pattern != "^TestSmokeTestArgs$" {
		t.Fatalf("remaining cases = %q, err=%v", pattern, err)
	}
	target.runPattern = pattern
	last := []smokeCaseResult{{name: "./TestSmokeTestArgs", status: smokeStatusFail}}
	if pattern, err = target.remainingCases(t.Context(), binary, last); err != nil || pattern != "" {
		t.Fatalf("finished package was rescheduled with %q, err=%v", pattern, err)
	}
	target.runPattern = ""
	packageFailure := []smokeCaseResult{{name: "./(package)", status: smokeStatusFail}}
	if pattern, err = target.remainingCases(t.Context(), binary, packageFailure); err != nil || pattern != "" {
		t.Fatalf("package with no completed cases was rescheduled with %q, err=%v", pattern, err)
	}
}

func TestCollectSmokeResultsRecordsCaseDurationAndStatus(t *testing.T) {
	output := strings.Join([]string{
		"=== RUN   Test001One",
		"--- PASS: Test001One (0.29s)",
		"=== RUN   Test002Parent",
		"=== RUN   Test002Parent/child",
		"--- PASS: Test002Parent/child (0.01s)",
		"--- PASS: Test002Parent (0.40s)",
		"=== RUN   Test003Skip",
		"--- SKIP: Test003Skip (0.00s)",
		"=== RUN   Test004Fail",
		"--- FAIL: Test004Fail (1.50s)",
		"FAIL",
		"",
	}, "\n")
	var echoed bytes.Buffer
	results, _, err := collectSmokeResults(strings.NewReader(output), &echoed, "test/smoke/launcher/plugin/calculator", "")
	if err != nil {
		t.Fatal(err)
	}
	want := []smokeCaseResult{
		{name: "launcher/plugin/calculator/Test001One", elapsed: 290 * time.Millisecond, status: smokeStatusPass},
		{name: "launcher/plugin/calculator/Test002Parent", elapsed: 400 * time.Millisecond, status: smokeStatusPass},
		{name: "launcher/plugin/calculator/Test003Skip", elapsed: 0, status: smokeStatusSkip},
		{name: "launcher/plugin/calculator/Test004Fail", elapsed: 1500 * time.Millisecond, status: smokeStatusFail},
	}
	if !reflect.DeepEqual(results, want) {
		t.Fatalf("results = %+v, want %+v", results, want)
	}
	if !strings.Contains(echoed.String(), "smoke  0.29s  PASS  launcher/plugin/calculator/Test001One") {
		t.Fatalf("echo = %s, want the case duration while the test is running", echoed.String())
	}
	if strings.Contains(echoed.String(), "Test002Parent/child") && strings.Contains(echoed.String(), "smoke  0.01s") {
		t.Fatalf("echo = %s, want subtests omitted from the timing line", echoed.String())
	}
}

func TestCollectSmokeResultsMarksACrashedCaseFailed(t *testing.T) {
	output := "=== RUN   Test005Crash\npanic: boom\n"
	results, _, err := collectSmokeResults(strings.NewReader(output), ioDiscard{}, "test/smoke/setting/privacy", "phase 2")
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 1 {
		t.Fatalf("results = %+v, want the unfinished case", results)
	}
	if results[0].name != "setting/privacy/Test005Crash (phase 2)" || results[0].status != smokeStatusFail {
		t.Fatalf("result = %+v, want the phase-qualified crash", results[0])
	}
}

func TestPrintSmokeSummaryShowsNameDurationAndResult(t *testing.T) {
	var buffer bytes.Buffer
	printSmokeSummary(&buffer, []smokeCaseResult{
		{name: "launcher/plugin/calculator/Test001One", elapsed: 290 * time.Millisecond, status: smokeStatusPass},
		{name: "setting/ui/Test002Slow", elapsed: 90*time.Second + 200*time.Millisecond, status: smokeStatusFail},
	}, 2*time.Minute+5*time.Second, smokeperf.Reference{})
	text := buffer.String()
	for _, line := range []string{
		"NAME",
		"DURATION",
		"RESULT",
		"TOTAL (wall) includes resets and the time between cases.",
		"launcher/plugin/calculator/Test001One",
		"0.29s",
		"PASS",
		"setting/ui/Test002Slow",
		"1m30.20s",
		"FAIL",
		"TOTAL (wall)",
		"2m05.00s",
		"1 passed, 1 failed",
	} {
		if !strings.Contains(text, line) {
			t.Fatalf("summary = %s, want %q", text, line)
		}
	}
	slow := strings.Index(text, "setting/ui/Test002Slow")
	fast := strings.Index(text, "launcher/plugin/calculator/Test001One")
	if slow < 0 || fast < 0 || slow > fast {
		t.Fatalf("summary = %s, want the slower case before the faster one", text)
	}
	if strings.Contains(text, "Performance reference") {
		t.Fatalf("summary = %s, want no performance section without a reading", text)
	}
}

func TestPrintSmokeSummaryAppendsPerformanceReference(t *testing.T) {
	ms := 18.4
	queries := uint64(80 * 1024 * 1024)
	hidden := uint64(55 * 1024 * 1024)
	var buffer strings.Builder
	printSmokeSummary(&buffer, []smokeCaseResult{
		{name: "launcher/Test001One", elapsed: 290 * time.Millisecond, status: smokeStatusPass},
	}, 2*time.Second, smokeperf.Reference{
		When:               "fresh process, before cases",
		ShowToVisibleP95Ms: &ms,
		ShowSamples:        20,
		QueryMemoryBytes:   &queries,
		HiddenMemoryBytes:  &hidden,
	})
	text := buffer.String()
	total := strings.Index(text, "TOTAL (wall)")
	section := strings.Index(text, "Performance reference")
	if total < 0 || section < 0 || section < total {
		t.Fatalf("summary = %s, want the performance reference after the total", text)
	}
	if !strings.Contains(text, "18.4 ms") || !strings.Contains(text, "80.0 MB") || !strings.Contains(text, "55.0 MB") {
		t.Fatalf("summary = %s, want the three readings", text)
	}
}

func TestCollectSmokeResultsKeepsPerformanceReference(t *testing.T) {
	ms := 18.4
	line := smokeperf.Reference{ShowToVisibleP95Ms: &ms, ShowSamples: 20}.Line()
	output := strings.Join([]string{
		"=== RUN   Test008PerformanceReference",
		"    008_performance_reference_test.go:40: " + line,
		"--- PASS: Test008PerformanceReference (1.20s)",
	}, "\n")
	results, performance, err := collectSmokeResults(strings.NewReader(output), ioDiscard{}, "test/smoke/perf", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 1 || results[0].status != smokeStatusPass {
		t.Fatalf("results = %+v", results)
	}
	if performance.ShowToVisibleP95Ms == nil || *performance.ShowToVisibleP95Ms != ms {
		t.Fatalf("performance = %+v", performance)
	}
}

// TestFeatureMeasurementsDoNotChangeSmokeResult distinguishes diagnostic values
// from functional failure, including unavailable measurements.
func TestFeatureMeasurementsDoNotChangeSmokeResult(t *testing.T) {
	report := smokereport.Report{Title: "File Search", Scope: "fixed fixture"}
	report.Add("query p95", 999999, "ms")
	report.Missing("memory", fmt.Errorf("unavailable"))
	output := "=== RUN   Test004Reference\n    reference_test.go:40: " + report.Line() + "\n--- PASS: Test004Reference (1.20s)\n"
	results, performance, err := collectSmokeResults(strings.NewReader(output), ioDiscard{}, "test/smoke/launcher/plugin/filesearch", "")
	if err != nil || len(results) != 1 || results[0].status != smokeStatusPass || len(results[0].reports) != 1 {
		t.Fatalf("results=%+v error=%v", results, err)
	}
	var summary strings.Builder
	printSmokeSummary(&summary, results, time.Second, performance)
	if !strings.Contains(summary.String(), "File Search (report only)") || !strings.Contains(summary.String(), "memory: unavailable") {
		t.Fatal(summary.String())
	}
}

// ioDiscard drops echoed test output in parser tests.
type ioDiscard struct{}

func (ioDiscard) Write(p []byte) (int, error) { return len(p), nil }
