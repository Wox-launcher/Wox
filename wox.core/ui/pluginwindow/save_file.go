package pluginwindow

import (
	"errors"
	"strings"
	"wox/plugin"
	ui "wox/ui/runtime"
)

// SaveFile delegates overwrite confirmation and cancellation to the native window.
func (s *session) SaveFile(o plugin.WindowSaveFileOption) (path string, err error) {
	if strings.ContainsAny(o.DefaultFileName, "/\\\x00") || strings.ContainsRune(o.Title, 0) || strings.ContainsAny(o.Extension, "./\\|*?;\x00") {
		return "", errors.New("expected a file name and a plain extension")
	}
	err = s.call(func() error {
		var e error
		path, e = s.window.SaveFile(ui.SaveFileOptions{Title: o.Title, DefaultFileName: o.DefaultFileName, Extension: o.Extension})
		return e
	})
	return
}
