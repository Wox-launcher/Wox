package autostart

import (
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf16"

	"golang.org/x/sys/windows/registry"
)

const (
	runPath      = `Software\Microsoft\Windows\CurrentVersion\Run`
	approvalPath = `Software\Microsoft\Windows\CurrentVersion\Explorer\StartupApproved\Run`
	valueName    = "WoxLauncher"
)

// The only value Wox owns is its Run command. Windows owns StartupApproved,
// including the user's decision to disable a registered command.
func inspect() (registration, error) {
	exe, err := os.Executable()
	if err != nil {
		return registration{}, err
	}
	return inspectWindows(registry.CURRENT_USER, runPath, approvalPath, exe)
}

// Read-only lookups must not create either key, even on a new profile.
func readRun(root registry.Key, path string) (string, error) {
	key, err := registry.OpenKey(root, path, registry.QUERY_VALUE)
	if errors.Is(err, registry.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	defer key.Close()
	command, kind, err := key.GetStringValue(valueName)
	if errors.Is(err, registry.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	if kind != registry.SZ {
		return "", errors.New("unsupported Run command type")
	}
	return command, nil
}

// A missing approval record is normal. Unknown formats and access failures
// must not be interpreted as permission to start or repair the entry.
func readApproval(root registry.Key, path string) (bool, error) {
	key, err := registry.OpenKey(root, path, registry.QUERY_VALUE)
	if errors.Is(err, registry.ErrNotExist) {
		return true, nil
	}
	if err != nil {
		return false, err
	}
	defer key.Close()
	data, _, err := key.GetBinaryValue(valueName)
	if errors.Is(err, registry.ErrNotExist) {
		return true, nil
	}
	if err != nil {
		return false, err
	}
	if len(data) == 12 {
		switch binary.LittleEndian.Uint32(data) {
		case 0x02, 0x06:
			return true, nil
		case 0x03, 0x07:
			return false, nil
		}
	}
	return false, errors.New("unknown Windows startup approval state")
}

// Accept the bare path written by older Wox releases and a single quoted
// executable. Do not reinterpret an unrelated command with arguments.
func runStatus(command, exe string) (Status, error) {
	if command == "" {
		return NotFound, nil
	}
	path := strings.TrimSpace(command)
	quoted := len(path) >= 2 && path[0] == '"' && path[len(path)-1] == '"'
	if quoted {
		path = path[1 : len(path)-1]
	} else if strings.Contains(strings.ToLower(path), ".exe ") || strings.ContainsAny(path, "\t\r\n") {
		return Unavailable, errors.New("ambiguous Wox Run command")
	}
	if !filepath.IsAbs(path) || strings.Contains(path, `"`) || !strings.EqualFold(filepath.Ext(path), ".exe") {
		return Unavailable, errors.New("unrecognized Wox Run command")
	}
	if !strings.EqualFold(filepath.Clean(path), filepath.Clean(exe)) {
		switch strings.ToLower(filepath.Base(path)) {
		case "wox.exe", "wox-windows-amd64.exe", "wox-windows-arm64.exe":
			return movedTargetStatus(path, exe)
		}
		return Unavailable, errors.New("unrecognized Wox executable")
	}
	info, err := os.Stat(path)
	if err != nil {
		return Unavailable, err
	}
	if !info.Mode().IsRegular() {
		return Invalid, nil
	}
	if !quoted {
		return Stale, nil
	}
	return Enabled, nil
}

// Keep the prior command for rollback. Recheck before writing so an external
// removal or veto between inspection and repair cannot be overwritten.
func inspectWindows(root registry.Key, run, approval, exe string) (registration, error) {
	command, err := readRun(root, run)
	if err != nil {
		return registration{}, err
	}
	status, err := runStatus(command, exe)
	if err != nil {
		return registration{}, err
	}
	if command != "" {
		approved, err := readApproval(root, approval)
		if err != nil {
			return registration{}, err
		}
		if !approved {
			status = RequiresApproval
		}
	}
	return registration{status: status, write: func(enable bool) (func() error, error) {
		next := ""
		if enable {
			next = `"` + exe + `"`
			if len(utf16.Encode([]rune(next))) > 260 {
				return nil, errors.New("Windows Run command exceeds 260 characters")
			}
		}
		if err := replaceRun(root, run, approval, command, next); err != nil {
			return nil, err
		}
		return func() error { return replaceRun(root, run, approval, next, command) }, nil
	}}, nil
}

// replaceRun never changes the approval record or any other startup app.
func replaceRun(root registry.Key, run, approval, before, after string) error {
	current, err := readRun(root, run)
	if err != nil {
		return err
	}
	if current != before {
		return errors.New("Run command changed during update")
	}
	approved, err := readApproval(root, approval)
	if err != nil {
		return err
	}
	if !approved && current != "" {
		return ErrRequiresApproval
	}
	key, _, err := registry.CreateKey(root, run, registry.SET_VALUE)
	if err != nil {
		return fmt.Errorf("open Run for update: %w", err)
	}
	defer key.Close()
	if after == "" {
		return key.DeleteValue(valueName)
	}
	return key.SetStringValue(valueName, after)
}
