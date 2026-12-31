package shell

import (
	"errors"
	"os"
	"strings"
)

// Preserve fixed launcher arguments (e.g. a Flatpak app ID), replacing desktop file operands with the template.
func launchFileManager(path string, args []string) error {
	if !strings.HasSuffix(path, ".desktop") {
		return RunDetached(path, args...)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	main := false
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "[") {
			main = line == "[Desktop Entry]"
		}
		if !main || !strings.HasPrefix(line, "Exec=") {
			continue
		}
		parts, err := splitManagerArgs(strings.TrimPrefix(line, "Exec="))
		if err != nil || len(parts) == 0 {
			break
		}
		var fixed []string
		for _, arg := range parts[1:] {
			switch arg {
			case "%f", "%F", "%u", "%U", "%i", "%c", "%k":
				continue
			}
			fixed = append(fixed, strings.ReplaceAll(arg, "%%", "%"))
		}
		return RunDetached(parts[0], append(fixed, args...)...)
	}
	return errors.New("invalid file manager desktop entry")
}
