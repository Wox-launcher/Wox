//go:build linux

package window

import (
	"os"
	"path/filepath"
	"strings"
)

// PrefersReducedMotion checks lightweight GTK animation environment and settings flags.
func PrefersReducedMotion() bool {
	if v := strings.TrimSpace(strings.ToLower(os.Getenv("GTK_ENABLE_ANIMATIONS"))); v == "0" || v == "false" {
		return true
	}
	configDir, err := os.UserConfigDir()
	if err != nil || configDir == "" {
		return false
	}
	data, err := os.ReadFile(filepath.Join(configDir, "gtk-3.0", "settings.ini"))
	if err != nil {
		return false
	}
	for _, line := range strings.Split(string(data), "\n") {
		trimmed := strings.TrimSpace(strings.ToLower(line))
		if strings.HasPrefix(trimmed, "#") || strings.HasPrefix(trimmed, ";") {
			continue
		}
		if strings.HasPrefix(trimmed, "gtk-enable-animations") {
			parts := strings.SplitN(trimmed, "=", 2)
			if len(parts) == 2 {
				val := strings.TrimSpace(parts[1])
				if val == "0" || val == "false" {
					return true
				}
				return false
			}
		}
	}
	return false
}
