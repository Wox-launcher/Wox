package icons

import (
	"path/filepath"
	"runtime"
	"strings"

	"wox/common"
)

// ForPath keeps ordinary folders consistent across browser results and previews.
// macOS app bundles are directories but use their own application artwork.
func ForPath(path string, isDir bool) common.WoxImage {
	if !isDir || runtime.GOOS == "darwin" && strings.EqualFold(filepath.Ext(strings.TrimRight(path, `/\`)), ".app") {
		return common.NewWoxImageFileIcon(path)
	}
	return Get(ResultFolder)
}
