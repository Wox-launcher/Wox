package shell

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"howett.net/plist"
)

// Launch the bundle executable directly so an already running app also receives custom arguments.
func launchFileManager(path string, args []string) error {
	if strings.EqualFold(filepath.Ext(path), ".app") {
		data, err := os.ReadFile(filepath.Join(path, "Contents", "Info.plist"))
		if err != nil {
			return err
		}
		var info struct{ CFBundleExecutable string }
		if _, err := plist.Unmarshal(data, &info); err != nil {
			return err
		}
		exe := info.CFBundleExecutable
		if exe == "" || filepath.Base(exe) != exe {
			return errors.New("invalid bundle executable")
		}
		path = filepath.Join(path, "Contents", "MacOS", exe)
	}
	return RunDetached(path, args...)
}
