package util

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// TestClearHistoryPreservesActiveLogWriter covers Windows sharing violations
// and ensures Unix writers keep appending to the file collected by diagnostics.
func TestClearHistoryPreservesActiveLogWriter(t *testing.T) {
	directory := t.TempDir()
	logger := &Log{
		logFolder: directory,
		fileWriter: &Lumberjack{
			Filename: filepath.Join(directory, logFileBaseName), Daily: true, LocalTime: true,
		},
	}
	t.Cleanup(func() { _ = logger.fileWriter.Close() })
	if _, err := logger.fileWriter.Write([]byte("previous core log\n")); err != nil {
		t.Fatal(err)
	}
	activePath := filepath.Join(directory, "supervisor.log")
	active, err := os.OpenFile(activePath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
	if err != nil {
		t.Fatal(err)
	}
	defer active.Close()
	if _, err := active.WriteString("before cleanup\n"); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"archived.log", "crash.log"} {
		if err := os.WriteFile(filepath.Join(directory, name), []byte("old diagnostics"), 0644); err != nil {
			t.Fatal(err)
		}
	}
	hostsDir := filepath.Join(directory, "hosts")
	if err := os.MkdirAll(hostsDir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(hostsDir, "node.log"), []byte("host log"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(hostsDir, "node1.log"), []byte("rotated host log"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := logger.ClearHistory(filepath.Base(activePath)); err != nil {
		t.Fatalf("clear history with an open supervisor log: %v", err)
	}
	if _, err := os.Stat(filepath.Join(directory, "archived.log")); !os.IsNotExist(err) {
		t.Fatalf("historical log still exists: %v", err)
	}
	if data, err := os.ReadFile(filepath.Join(directory, "crash.log")); err != nil || len(data) != 0 {
		t.Fatalf("crash log was not cleared: data=%q error=%v", data, err)
	}
	if data, err := os.ReadFile(filepath.Join(hostsDir, "node.log")); err != nil || len(data) != 0 {
		t.Fatalf("active host log was not truncated: data=%q error=%v", data, err)
	}
	if _, err := os.Stat(filepath.Join(hostsDir, "node1.log")); !os.IsNotExist(err) {
		t.Fatalf("rotated host log still exists: %v", err)
	}
	if _, err := active.WriteString("after cleanup\n"); err != nil {
		t.Fatalf("supervisor writer stopped after cleanup: %v", err)
	}
	if data, err := os.ReadFile(activePath); err != nil || string(data) != "after cleanup\n" {
		t.Fatalf("active log was not cleared or lost writer handle: data=%q error=%v", data, err)
	}
	if _, err := logger.fileWriter.Write([]byte("after cleanup\n")); err != nil {
		t.Fatalf("core writer stopped after cleanup: %v", err)
	}
	if runtime.GOOS != "windows" {
		info, err := os.Stat(logger.CurrentLogPath())
		if err != nil {
			t.Fatal(err)
		}
		if perm := info.Mode().Perm(); perm != 0600 {
			t.Fatalf("log file mode = %o, want 0600", perm)
		}
	}
}

// External output can contain arbitrary queries, shell commands and tool arguments.
func TestExternalOutputUsesCurrentDebugLevel(t *testing.T) {
	logger := CreateLogger(t.TempDir())
	defer logger.CloseFile()
	writer := logger.ExternalOutputWriter()
	const marker = "private-command-and-tool-argument"
	for _, level := range []string{"INFO", "DEBUG", "INFO"} {
		logger.SetLevel(level)
		if _, err := writer.Write([]byte(level + marker)); err != nil {
			t.Fatal(err)
		}
	}
	body, err := os.ReadFile(logger.CurrentLogPath())
	if err != nil || strings.Contains(string(body), "INFO"+marker) || !strings.Contains(string(body), "DEBUG"+marker) {
		t.Fatalf("child output did not follow the current log level: %v", err)
	}
}
