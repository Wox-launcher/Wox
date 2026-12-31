package shell

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"unicode"
)

// FileManager stores a machine-local application selection and its two argument templates.
type FileManager struct {
	Custom               bool
	Path, Name, Identity string
	OpenArgs, RevealArgs string
}

type FileManagerAction uint8

const (
	OpenDirectory FileManagerAction = iota
	RevealItem
)

const (
	ManagerPath   = "{wox:path}"
	ManagerParent = "{wox:parent}"
	ManagerName   = "{wox:name}"
)

type fileManagerHooks struct {
	read   func() FileManager
	failed func(error)
}

var managerHooks atomic.Pointer[fileManagerHooks]

// SetFileManagerProvider keeps shell operations independent of Settings and toast delivery.
func SetFileManagerProvider(read func() FileManager, failed func(error)) {
	managerHooks.Store(&fileManagerHooks{read, failed})
}

// Open preserves default file associations, including application bundles on macOS.
func Open(path string) error {
	if tryFileManager(path, OpenDirectory) {
		return nil
	}
	return openSystem(path)
}

// OpenFileInFolder reveals both files and directories using the same local preference.
func OpenFileInFolder(path string) error {
	if tryFileManager(path, RevealItem) {
		return nil
	}
	return revealSystem(path)
}

// Only a launch failure falls back to the platform handler. Never start two managers on success.
func tryFileManager(path string, action FileManagerAction) bool {
	hooks := managerHooks.Load()
	if hooks == nil {
		return false
	}
	config := hooks.read()
	if !config.Custom {
		return false
	}
	if action == OpenDirectory && runtime.GOOS == "darwin" && strings.EqualFold(filepath.Ext(filepath.Clean(path)), ".app") {
		return false
	}
	if !filepath.IsAbs(path) && strings.Contains(path, "://") {
		return false
	}
	info, err := os.Stat(path)
	if err != nil || (action == OpenDirectory && !info.IsDir()) {
		return false
	}
	if err := config.Launch(action, path); err != nil {
		hooks.failed(err)
		return false
	}
	return true
}

// Launch is shared by live operations and unsaved tests. Tests must never fall back.
func (m FileManager) Launch(action FileManagerAction, path string) error {
	if !filepath.IsAbs(m.Path) {
		return errors.New("expected absolute application path")
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	template := m.OpenArgs
	if action == RevealItem {
		template = m.RevealArgs
	}
	args, err := managerArguments(template, abs)
	if err != nil {
		return err
	}
	return launchFileManager(m.Path, args)
}

// Tokenize first and expand once. Spaces, quotes and variable-like text in a filename stay literal.
func managerArguments(template, path string) ([]string, error) {
	if strings.TrimSpace(template) == "" {
		return []string{path}, nil
	}
	args, err := splitManagerArgs(template)
	if err != nil {
		return nil, err
	}
	replace := strings.NewReplacer(ManagerPath, path, ManagerParent, filepath.Dir(path), ManagerName, filepath.Base(path))
	for i, arg := range args {
		args[i] = replace.Replace(arg)
	}
	return args, nil
}

// Templates support quoted groups and preserve Windows path separators. No command shell is involved.
func splitManagerArgs(s string) ([]string, error) {
	var args []string
	var word strings.Builder
	var quote rune
	started := false
	for _, ch := range s {
		switch {
		case quote != 0 && ch == quote:
			quote = 0
		case quote == 0 && (ch == '"' || ch == '\''):
			quote = ch
			started = true
		case quote == 0 && unicode.IsSpace(ch):
			if started {
				args = append(args, word.String())
				word.Reset()
				started = false
			}
		default:
			word.WriteRune(ch)
			started = true
		}
	}
	if quote != 0 {
		return nil, errors.New("unclosed argument quote")
	}
	if started {
		args = append(args, word.String())
	}
	return args, nil
}

// Validate checks both templates before replacing the working local preference.
func (m FileManager) Validate() error {
	if !filepath.IsAbs(m.Path) {
		return errors.New("missing file manager")
	}
	info, err := os.Stat(m.Path)
	if err != nil {
		return err
	}
	if info.IsDir() && !(runtime.GOOS == "darwin" && strings.EqualFold(filepath.Ext(m.Path), ".app")) {
		return errors.New("expected application")
	}
	if runtime.GOOS == "windows" {
		ext := strings.ToLower(filepath.Ext(m.Path))
		if ext != ".lnk" && ext != ".exe" {
			return errors.New("expected executable or shortcut")
		}
	} else if !info.IsDir() && info.Mode().Perm()&0111 == 0 && !(runtime.GOOS == "linux" && strings.HasSuffix(m.Path, ".desktop")) {
		return errors.New("application is not executable")
	}
	for _, template := range []string{m.OpenArgs, m.RevealArgs} {
		if _, err := splitManagerArgs(template); err != nil {
			return err
		}
	}
	return nil
}
