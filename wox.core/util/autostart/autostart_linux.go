package autostart

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"wox/util"
)

// Read just the main group. An action can have its own Exec and Name.
// Record the exact line to replace so even comments and actions are preserved.
func desktopFields(data []byte) (map[string]string, map[string]int) {
	fields := make(map[string]string)
	positions := make(map[string]int)
	main := false
	for i, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "[") {
			main = line == "[Desktop Entry]"
			continue
		}
		if main && !strings.HasPrefix(line, "#") {
			if key, value, ok := strings.Cut(line, "="); ok {
				key = strings.TrimSpace(key)
				positions[key] = i
				fields[key] = strings.TrimSpace(value)
			}
		}
	}
	return fields, positions
}

// The desktop's inclusion rules take precedence over a stale executable.
func desktopDisabled(fields map[string]string) bool {
	if strings.EqualFold(fields["Hidden"], "true") {
		return true
	}
	if util.IsGnomeDesktopSession() && gnomeAutostartDisabled(fields) {
		return true
	}
	for _, desktop := range strings.Split(os.Getenv("XDG_CURRENT_DESKTOP"), ":") {
		if desktop == "" {
			continue
		}
		if slices.Contains(strings.Split(fields["OnlyShowIn"], ";"), desktop) {
			return false
		}
		if slices.Contains(strings.Split(fields["NotShowIn"], ";"), desktop) {
			return true
		}
	}
	return fields["OnlyShowIn"] != ""
}

// A copied desktop file may have Wox's name and icon but run a user script.
// Only migrate a single Wox executable, never a wrapper or custom arguments.
func ownedDesktopPath(fields map[string]string, legacy bool) string {
	if fields["Type"] != "Application" {
		return ""
	}
	path := fields["Exec"]
	if legacy {
		if fields["Name"] != "Wox Launcher" || fields["NoDisplay"] != "false" || strings.Contains(path, " /") || strings.ContainsAny(path, "\t\"\\") {
			return ""
		}
	} else {
		if fields["Name"] != "Wox" || fields["Comment"] != "Launch Wox" || fields["Icon"] != util.LinuxDesktopAppID {
			return ""
		}
		if !strings.HasPrefix(path, `"/`) || !strings.HasSuffix(path, `"`) || strings.Count(path, `"`) != 2 || strings.Contains(path, `\`) {
			return ""
		}
		path = strings.ReplaceAll(path[1:len(path)-1], "%%", "%")
	}
	if !filepath.IsAbs(path) {
		return ""
	}
	name := strings.ToLower(filepath.Base(path))
	if name == "wox" || name == "wox.appimage" || name == "wox-linux-amd64" || name == "wox-linux-arm64" ||
		strings.HasPrefix(name, "wox-") && strings.HasSuffix(name, ".appimage") {
		return path
	}
	return ""
}

// LegacyDesktop recognizes entries we can safely retire, independently of
// the current desktop session. Do not take over a second installation.
func LegacyDesktop(data []byte, legacy bool) bool {
	fields, _ := desktopFields(data)
	path := ownedDesktopPath(fields, legacy)
	if path == "" {
		return false
	}
	current, err := util.LinuxDesktopExecPath()
	if err != nil {
		return false
	}
	status, err := movedTargetStatus(path, current)
	return err == nil && (status == Stale || status == Enabled)
}

// Keep desktop restrictions, custom actions and comments from both historical
// templates. The original wox-launcher.desktop used a different display name.
func updatedDesktop(previous []byte) ([]byte, error) {
	template, err := util.BuildLinuxDesktopEntry(false, true)
	if err != nil || previous == nil {
		return []byte(template), err
	}
	fresh, _ := desktopFields([]byte(template))
	fields, positions := desktopFields(previous)
	lines := strings.Split(string(previous), "\n")
	lines[positions["Exec"]] = "Exec=" + fresh["Exec"]
	if fields["Name"] == "Wox Launcher" {
		name := positions["Name"]
		lines[name] = "Name=Wox"
		for _, key := range []string{"Comment", "Icon"} {
			if _, exists := fields[key]; !exists {
				lines[name] += "\n" + key + "=" + fresh[key]
			}
		}
	}
	return []byte(strings.Join(lines, "\n")), nil
}

// MigrateDesktop preserves disabled entries too. A KDE-only entry must
// survive an upgrade run under GNOME, with its original inclusion rules.
func MigrateDesktop(previous []byte) error {
	path, err := util.LinuxAutostartDesktopEntryPath()
	if err != nil {
		return err
	}
	next, err := updatedDesktop(previous)
	if err != nil {
		return err
	}
	expected, err := desktopStatus(next)
	if err != nil {
		return err
	}
	if err := replaceDesktop(path, nil, next); err != nil {
		return err
	}
	actual, err := ReadStatus()
	if err == nil && actual == expected {
		return nil
	}
	return errors.Join(errors.New("failed to verify migrated autostart entry"), err, replaceDesktop(path, next, nil))
}

// Automatic repairs only replace the verified stale executable.
func inspect() (registration, error) {
	path, err := util.LinuxAutostartDesktopEntryPath()
	if err != nil {
		return registration{}, err
	}
	data, err := readDesktop(path)
	if err != nil {
		return registration{}, err
	}
	status := NotFound
	if data != nil {
		status, err = desktopStatus(data)
		if err != nil {
			return registration{}, err
		}
	}
	return registration{status: status, write: func(enable bool) (func() error, error) {
		var next []byte
		if enable {
			var source []byte
			if status == Stale {
				source = data
			}
			var err error
			next, err = updatedDesktop(source)
			if err != nil {
				return nil, err
			}
		}
		if err := replaceDesktop(path, data, next); err != nil {
			return nil, err
		}
		return func() error { return replaceDesktop(path, next, data) }, nil
	}}, nil
}

// Only a known Wox command is eligible for automatic repair. Malformed files
// need an explicit opt-in, and foreign desktop entries are left alone.
func desktopStatus(data []byte) (Status, error) {
	fields, _ := desktopFields(data)
	if fields["Name"] != "" && fields["Name"] != "Wox" {
		return Unavailable, errors.New("unrecognized autostart entry")
	}
	if desktopDisabled(fields) {
		return Disabled, nil
	}
	if fields["Type"] != "Application" || fields["Name"] == "" || fields["Exec"] == "" {
		return Invalid, nil
	}
	if test := fields["TryExec"]; test != "" {
		if _, err := exec.LookPath(test); err != nil {
			return Invalid, nil
		}
	}
	target, err := util.LinuxDesktopExecPath()
	if err != nil {
		return Unavailable, err
	}
	info, err := os.Stat(target)
	if err != nil {
		return Unavailable, err
	}
	if !filepath.IsAbs(target) || !info.Mode().IsRegular() {
		return Invalid, nil
	}
	if _, err := exec.LookPath(target); err != nil {
		return Invalid, nil
	}
	expected, err := util.LinuxDesktopExecCommand(target)
	if err != nil {
		return Unavailable, err
	}
	command := fields["Exec"]
	if command == expected || command == target && !strings.ContainsAny(command, " \t\n\"'\\$%\x60<>~|&;*?#()") {
		return Enabled, nil
	}
	if previous := ownedDesktopPath(fields, false); previous != "" {
		return movedTargetStatus(previous, target)
	}
	return Invalid, nil
}

// Missing and empty files have different meanings. Never follow a user-managed symlink.
func readDesktop(path string) ([]byte, error) {
	info, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("autostart entry is not a regular file")
	}
	return os.ReadFile(path)
}

// A desktop settings editor may have changed the entry since inspection.
func replaceDesktop(path string, before, after []byte) error {
	current, err := readDesktop(path)
	if err != nil {
		return err
	}
	if (current == nil) != (before == nil) || !bytes.Equal(current, before) {
		return errors.New("autostart entry changed during update")
	}
	if after == nil {
		return os.Remove(path)
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	file, err := os.CreateTemp(dir, ".wox-autostart-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	_, writeErr := file.Write(after)
	if err := errors.Join(writeErr, file.Close()); err != nil {
		return err
	}
	// Never replace a newly created override between inspection and publication.
	if before == nil {
		return os.Link(file.Name(), path)
	}
	return os.Rename(file.Name(), path)
}
