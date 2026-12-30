package tray

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestNativeTrayMenu runs the actual C implementation, including GDI resource checks.
func TestNativeTrayMenu(t *testing.T) {
	runNativeTrayTest(t, "menu_windows_test.c")
}

// TestNativeTrayRestart simulates Explorer losing its icons without restarting the desktop.
func TestNativeTrayRestart(t *testing.T) {
	runNativeTrayTest(t, "restart_windows_test.c", "-lshell32", "-lole32", "-luuid", "-ladvapi32")
}

// Compile the fixture with the same C compiler as the Windows tray package.
func runNativeTrayTest(t *testing.T, source string, libraries ...string) {
	t.Helper()
	compiler, err := exec.Command("go", "env", "CC").Output()
	if err != nil {
		t.Fatal(err)
	}
	executable := filepath.Join(t.TempDir(), "tray-test.exe")
	args := []string{"-std=c11", "-Wall", "-Wextra", "-Wno-cast-function-type", filepath.Join("testdata", source), "-o", executable, "-lgdi32", "-luser32"}
	build := exec.Command(strings.TrimSpace(string(compiler)), append(args, libraries...)...)
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build %s: %v\n%s", source, err, output)
	}
	if output, err := exec.Command(executable).CombinedOutput(); err != nil {
		t.Fatalf("%s: %v\n%s", source, err, output)
	}
}

// TestWriteTrayIcon covers the startup failure where CreateTemp returned a nil file.
func TestWriteTrayIcon(t *testing.T) {
	directory := t.TempDir()
	t.Setenv("TMP", directory)
	t.Setenv("TEMP", directory)
	data := []byte("tray icon fixture")
	path, err := writeTrayIcon(data, "wox-tray-*.ico")
	if err != nil {
		t.Fatal(err)
	}
	stored, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(stored, data) {
		t.Fatalf("icon data = %q, error = %v", stored, err)
	}
	missing := filepath.Join(directory, "missing")
	t.Setenv("TMP", missing)
	t.Setenv("TEMP", missing)
	path, err = writeTrayIcon(data, "wox-tray-*.ico")
	if err == nil || path != "" || !strings.Contains(err.Error(), "create temporary icon") {
		t.Fatalf("missing temp directory: path=%q error=%v", path, err)
	}
}
