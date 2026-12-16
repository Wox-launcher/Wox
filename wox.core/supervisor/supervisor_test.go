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

func TestStderrTailBuffer(t *testing.T) {
	var buf stderrTailBuffer
	_, _ = buf.Write([]byte("hello "))
	_, _ = buf.Write([]byte("world"))
	if got := buf.String(); got != "hello world" {
		t.Fatalf("small writes = %q, want %q", got, "hello world")
	}

	chunk := strings.Repeat("a", 3000)
	_, _ = buf.Write([]byte(chunk))
	_, _ = buf.Write([]byte("TAIL"))
	got := buf.String()
	if len(got) != 3000+len("hello world")+len("TAIL") {
		t.Fatalf("under-limit total length = %d", len(got))
	}

	_, _ = buf.Write([]byte(strings.Repeat("b", 2000)))
	got = buf.String()
	if len(got) != childStderrTailMaxBytes {
		t.Fatalf("chunked overflow length = %d, want %d", len(got), childStderrTailMaxBytes)
	}
	if !strings.HasSuffix(got, "TAIL"+strings.Repeat("b", 2000)) {
		t.Fatalf("chunked overflow did not retain tail")
	}

	large := strings.Repeat("x", childStderrTailMaxBytes) + "END"
	_, _ = buf.Write([]byte(large))
	got = buf.String()
	if len(got) != childStderrTailMaxBytes {
		t.Fatalf("single large write length = %d, want %d", len(got), childStderrTailMaxBytes)
	}
	if !strings.HasSuffix(got, "END") || strings.Contains(got, "TAIL") {
		t.Fatalf("single large write did not replace buffer with trailing bytes")
	}
}

func TestClassifyChildExitStatus(t *testing.T) {
	if got := classifyChildExit(nil, "Gdk-Message: 18:12:36.661: Error reading events from display: Broken pipe\n", false); got != childExitClean {
		t.Fatalf("nil waitErr = %s, want %s", got, childExitClean)
	}
	if got := classifyChildExit(nil, "", true); got != childExitShutdownTimeout {
		t.Fatalf("shutdownTimedOut = %s, want %s", got, childExitShutdownTimeout)
	}

	tests := []struct {
		name             string
		goos             string
		exitCode         int
		signalName       string
		stderrTail       string
		shutdownTimedOut bool
		want             childExitDisposition
	}{
		{
			name:       "wayland read events broken pipe",
			goos:       "linux",
			exitCode:   1,
			stderrTail: "Gdk-Message: 18:12:36.661: Error reading events from display: 断开的管道\n",
			want:       childExitDisplayDisconnected,
		},
		{
			name:       "wayland flush display",
			goos:       "linux",
			exitCode:   1,
			stderrTail: "Gdk-Message: 18:12:36.661: Error flushing display: Broken pipe\r\n",
			want:       childExitDisplayDisconnected,
		},
		{
			name:       "wayland lost connection",
			goos:       "linux",
			exitCode:   1,
			stderrTail: "Gdk-Message: 18:12:36.661: Lost connection to Wayland compositor.\n",
			want:       childExitDisplayDisconnected,
		},
		{
			name:       "gdk x11 fatal io error",
			goos:       "linux",
			exitCode:   1,
			stderrTail: "wox: Fatal IO error 11 (Resource temporarily unavailable) on X server :0.\n",
			want:       childExitDisplayDisconnected,
		},
		{
			name:       "xlib fatal io error",
			goos:       "linux",
			exitCode:   1,
			stderrTail: "XIO:  fatal IO error 104 (Connection reset by peer) on X server \":0\"\n",
			want:       childExitDisplayDisconnected,
		},
		{
			name:       "x11 connection broken",
			goos:       "linux",
			exitCode:   1,
			stderrTail: "X connection to :0 broken (explicit kill or server shutdown).\n",
			want:       childExitDisplayDisconnected,
		},
		{
			name:       "no linux display on startup",
			goos:       "linux",
			exitCode:   1,
			stderrTail: "woxui: GTK could not connect to a Linux display\n",
			want:       childExitDisplayUnavailable,
		},
		{
			name:       "non-linux ignores linux patterns",
			goos:       "darwin",
			exitCode:   1,
			stderrTail: "Gdk-Message: 18:12:36.661: Error reading events from display: Broken pipe\n",
			want:       childExitCrash,
		},
		{
			name:       "generic fatal io error without x server is crash",
			goos:       "linux",
			exitCode:   1,
			stderrTail: "Fatal IO error in plugin host\n",
			want:       childExitCrash,
		},
		{
			name:       "split across lines does not match",
			goos:       "linux",
			exitCode:   1,
			stderrTail: "Gdk-Message: warning\nError reading events from display: Broken pipe\n",
			want:       childExitCrash,
		},
		{
			name:       "plain exit 1 is crash",
			goos:       "linux",
			exitCode:   1,
			stderrTail: "unexpected error\n",
			want:       childExitCrash,
		},
		{
			name:       "non-1 exit code is crash",
			goos:       "linux",
			exitCode:   2,
			stderrTail: "Gdk-Message: 18:12:36.661: Error reading events from display: Broken pipe\n",
			want:       childExitCrash,
		},
		{
			name:       "signaled exit is crash",
			goos:       "linux",
			exitCode:   -1,
			signalName: "killed",
			stderrTail: "Gdk-Message: 18:12:36.661: Error reading events from display: Broken pipe\n",
			want:       childExitCrash,
		},
		{
			name:       "unix sigterm is terminated",
			goos:       "linux",
			exitCode:   -1,
			signalName: "terminated",
			want:       childExitTerminated,
		},
		{
			name:       "unix sigint is terminated",
			goos:       "darwin",
			exitCode:   -1,
			signalName: "interrupt",
			want:       childExitTerminated,
		},
		{
			name:       "unix sighup is terminated",
			goos:       "linux",
			exitCode:   -1,
			signalName: "hangup",
			want:       childExitTerminated,
		},
		{
			name:       "windows terminated string is crash",
			goos:       "windows",
			exitCode:   -1,
			signalName: "terminated",
			want:       childExitCrash,
		},
		{
			name:       "segfault is crash",
			goos:       "linux",
			exitCode:   -1,
			signalName: "segmentation fault",
			want:       childExitCrash,
		},
		{
			name:             "shutdown timeout overrides signal",
			goos:             "linux",
			exitCode:         -1,
			signalName:       "killed",
			shutdownTimedOut: true,
			want:             childExitShutdownTimeout,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := classifyChildExitStatus(tc.goos, tc.exitCode, tc.signalName, tc.stderrTail, tc.shutdownTimedOut); got != tc.want {
				t.Fatalf("classifyChildExitStatus() = %s, want %s", got, tc.want)
			}
		})
	}
	if !childExitTerminated.isCleanExit() || childExitTerminated.shouldCaptureCrash() {
		t.Fatalf("childExitTerminated flags mismatch")
	}
	if childExitShutdownTimeout.isCleanExit() || !childExitShutdownTimeout.shouldCaptureCrash() || childExitShutdownTimeout.crashReason() != CrashReasonShutdownTimeout {
		t.Fatalf("childExitShutdownTimeout flags mismatch")
	}
}
