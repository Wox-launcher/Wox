//go:build !windows && !darwin

package supervisor

import "time"

func (m *Manager) waitForCrashArtifacts(pid int, waitErr error, runStartedAt time.Time) string {
	return ""
}
