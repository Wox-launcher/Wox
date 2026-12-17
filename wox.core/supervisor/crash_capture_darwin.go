//go:build darwin

package supervisor

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	macOSCrashArtifactWait = 3 * time.Second
	macOSCrashPollInterval = 150 * time.Millisecond
)

func (m *Manager) waitForCrashArtifacts(pid int, waitErr error, runStartedAt time.Time) string {
	// Only signal-terminated processes produce macOS DiagnosticReports .ips files.
	if _, signalName := ResolveProcessExit(waitErr); signalName == "" {
		return ""
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	reportDir := filepath.Join(home, "Library", "Logs", "DiagnosticReports")
	deadline := time.Now().Add(macOSCrashArtifactWait)
	var lastPath string
	var lastSize int64 = -1
	for time.Now().Before(deadline) {
		if candidate := findMacOSCrashReportForPID(reportDir, pid, runStartedAt); candidate != "" {
			if info, statErr := os.Stat(candidate); statErr == nil && info.Size() > 0 {
				if candidate == lastPath && info.Size() == lastSize {
					return candidate
				}
				lastPath = candidate
				lastSize = info.Size()
			}
		}
		time.Sleep(macOSCrashPollInterval)
	}
	if lastPath != "" {
		return lastPath
	}
	return ""
}

// findMacOSCrashReportForPID locates a non-empty wox*.ips report matching pid created for this run.
func findMacOSCrashReportForPID(reportDir string, pid int, runStartedAt time.Time) string {
	if reportDir == "" || pid <= 0 {
		return ""
	}
	entries, err := os.ReadDir(reportDir)
	if err != nil {
		return ""
	}
	minTime := runStartedAt.Add(-5 * time.Second)
	var newestPath string
	var newestTime time.Time
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		lower := strings.ToLower(entry.Name())
		if !strings.HasPrefix(lower, "wox") || !strings.HasSuffix(lower, ".ips") {
			continue
		}
		info, statErr := entry.Info()
		if statErr != nil || info.Size() == 0 || info.ModTime().Before(minTime) {
			continue
		}
		fullPath := filepath.Join(reportDir, entry.Name())
		if !ipsReportMatchesPID(fullPath, pid) {
			continue
		}
		if newestPath == "" || info.ModTime().After(newestTime) {
			newestPath = fullPath
			newestTime = info.ModTime()
		}
	}
	return newestPath
}

func ipsReportMatchesPID(path string, pid int) bool {
	data, err := os.ReadFile(path)
	if err != nil || len(data) == 0 {
		return false
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	var header struct {
		PID int `json:"pid"`
	}
	if err := decoder.Decode(&header); err != nil {
		return false
	}
	if header.PID == pid {
		return true
	}
	var body struct {
		PID int `json:"pid"`
	}
	if err := decoder.Decode(&body); err != nil {
		return false
	}
	return body.PID == pid
}
