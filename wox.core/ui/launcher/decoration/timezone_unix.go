//go:build !windows

package decoration

import (
	"os"
	"strings"
	"time"
)

// LocalTimezone returns the system's IANA timezone identifier without spawning subprocesses.
func LocalTimezone() string {
	if tz := normalizeTZEnv(os.Getenv("TZ")); tz != "" {
		return tz
	}
	if target, err := os.Readlink("/etc/localtime"); err == nil {
		if name := extractZoneinfoName(target); name != "" {
			return name
		}
	}
	if raw, err := os.ReadFile("/etc/timezone"); err == nil {
		if name := strings.TrimSpace(string(raw)); name != "" {
			return name
		}
	}
	if name := time.Local.String(); name != "" && name != "Local" {
		return name
	}
	return ""
}
