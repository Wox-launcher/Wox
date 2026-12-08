package supervisor

import (
	"archive/zip"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestSupervisedChildArgsPreserveTroubleshootingMode(t *testing.T) {
	const troubleshooting = "--no-third-party-plugins"
	PreserveArgOnRestart(troubleshooting)
	args := []string{"wox.exe", ArgSupervisor, ArgWaitParent, "1234", troubleshooting, "wox://query?q=test"}
	for _, firstLaunch := range []bool{true, false} {
		want := []string{ArgChild, troubleshooting}
		if firstLaunch {
			want = append(want, "wox://query?q=test")
		}
		if got := supervisedChildArgs(args, firstLaunch); !reflect.DeepEqual(got, want) {
			t.Fatalf("supervisedChildArgs(firstLaunch=%t) = %v, want %v", firstLaunch, got, want)
		}
	}
	if got := supervisedChildArgs([]string{"wox.exe", ArgSupervisor, "wox://query?q=test"}, false); !reflect.DeepEqual(got, []string{ArgChild}) {
		t.Fatalf("normal crash restart arguments = %v", got)
	}
	if got := supervisedChildArgs([]string{"wox.exe", ArgSupervisor, ArgChild}, true); !reflect.DeepEqual(got, []string{ArgChild}) {
		t.Fatalf("explicit normal restart arguments = %v", got)
	}
}

func TestForwardedProcessArgs(t *testing.T) {
	args := []string{
		"wox.exe",
		ArgSupervisor,
		ArgWaitParent,
		"1234",
		ArgChild,
		"--updated",
		"wox://query?q=test",
	}
	want := []string{"--updated", "wox://query?q=test"}
	if got := forwardedProcessArgs(args); !reflect.DeepEqual(got, want) {
		t.Fatalf("forwardedProcessArgs() = %v, want %v", got, want)
	}
}

func TestNextCrashRestartBoundsCrashLoops(t *testing.T) {
	count, restart := nextCrashRestart(time.Second, 0)
	if count != 1 || !restart {
		t.Fatalf("first crash returned count=%d restart=%t", count, restart)
	}
	count, restart = nextCrashRestart(time.Second, count)
	if count != 2 || !restart {
		t.Fatalf("second crash returned count=%d restart=%t", count, restart)
	}
	count, restart = nextCrashRestart(time.Second, count)
	if count != 3 || restart {
		t.Fatalf("third crash returned count=%d restart=%t", count, restart)
	}
}

func TestNextCrashRestartResetsAfterStableRun(t *testing.T) {
	count, restart := nextCrashRestart(crashLoopWindow, maxConsecutiveCrashRestarts)
	if count != 1 || !restart {
		t.Fatalf("stable run returned count=%d restart=%t", count, restart)
	}
}

func TestRetainNewestCrashFiles(t *testing.T) {
	directory := t.TempDir()
	baseTime := time.Now().Add(-time.Hour)
	for i := 0; i < 7; i++ {
		path := filepath.Join(directory, fmt.Sprintf("crash-%d.zip", i))
		if err := os.WriteFile(path, []byte("report"), 0644); err != nil {
			t.Fatal(err)
		}
		modifiedAt := baseTime.Add(time.Duration(i) * time.Minute)
		if err := os.Chtimes(path, modifiedAt, modifiedAt); err != nil {
			t.Fatal(err)
		}
	}

	GetManager().retainNewestCrashFiles(directory, ".zip", 5)
	entries, err := os.ReadDir(directory)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 5 {
		t.Fatalf("retained %d reports, want 5", len(entries))
	}
	for _, removed := range []string{"crash-0.zip", "crash-1.zip"} {
		if _, err := os.Stat(filepath.Join(directory, removed)); !os.IsNotExist(err) {
			t.Fatalf("old report %s was not removed", removed)
		}
	}
}

// TestDebugSessionRestart drops launch payloads while retaining diagnostic mode across crashes.
func TestDebugSessionRestart(t *testing.T) {
	args := []string{"wox", ArgSupervisor, ArgDebugMode, "wox://query?q=test"}
	got := supervisedChildArgs(args, false)
	if !reflect.DeepEqual(got, []string{ArgChild, ArgDebugMode}) {
		t.Fatalf("lost debug session or replayed query: %v", got)
	}
}

// TestDebugReportMetadataAndRetention checks completed packages and bounds repeated live reports.
func TestDebugReportMetadataAndRetention(t *testing.T) {
	setupSupervisorTest(t)
	previous := os.Args
	os.Args = append(append([]string{}, previous...), ArgDebugMode)
	t.Cleanup(func() { os.Args = previous })
	m := GetManager()
	var path string
	for i := 0; i < retainedCrashArtifacts+2; i++ {
		var err error
		path, err = m.ExportCrash(context.Background())
		if err != nil {
			t.Fatal(err)
		}
	}
	files, err := filepath.Glob(filepath.Join(m.CrashReportsDirectory(), "*.zip"))
	if err != nil || len(files) != retainedCrashArtifacts {
		t.Fatalf("retained reports=%v error=%v", files, err)
	}
	archive, err := zip.OpenReader(path)
	if err != nil {
		t.Fatal(err)
	}
	defer archive.Close()
	for _, file := range archive.File {
		if file.Name != "diagnostics/metadata.json" {
			continue
		}
		reader, err := file.Open()
		if err != nil {
			t.Fatal(err)
		}
		defer reader.Close()
		var metadata struct {
			DebugMode bool
			Build     any
		}
		if err := json.NewDecoder(reader).Decode(&metadata); err != nil {
			t.Fatal(err)
		}
		if !metadata.DebugMode || metadata.Build == nil {
			t.Fatalf("missing diagnostic metadata: %+v", metadata)
		}
		return
	}
	t.Fatal("missing metadata entry")
}

func TestExportCrashExcludesHistoricalLogsAndDirectoryPaths(t *testing.T) {
	root := setupSupervisorTest(t)
	m := GetManager()
	if err := m.EnsureDirectories(); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"wox.log", "crash.log", "supervisor.log", "wox.20261126.log", "wox.20261127.log.gz"} {
		if err := os.WriteFile(filepath.Join(m.LogDirectory(), name), []byte(name), 0600); err != nil {
			t.Fatal(err)
		}
	}
	zipPath, err := m.ExportCrash(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	archive, err := zip.OpenReader(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	defer archive.Close()
	names := make(map[string]bool)
	for _, f := range archive.File {
		names[filepath.ToSlash(f.Name)] = true
		if f.Name == "diagnostics/state.json" || f.Name == "diagnostics/breadcrumbs.jsonl" {
			rc, err := f.Open()
			if err != nil {
				t.Fatal(err)
			}
			body, err := io.ReadAll(rc)
			rc.Close()
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(string(body), root) {
				t.Fatalf("%s leaked local root directory %q", f.Name, root)
			}
		}
	}
	for _, want := range []string{"log/wox.log", "log/crash.log", "log/supervisor.log"} {
		if !names[want] {
			t.Fatalf("missing active log %s in crash archive: %v", want, names)
		}
	}
	for _, unwanted := range []string{"log/wox.20261126.log", "log/wox.20261127.log.gz"} {
		if names[unwanted] {
			t.Fatalf("historical log %s must not be included in crash archive", unwanted)
		}
	}
}
