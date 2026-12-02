package icons

import (
	"image/png"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	woxsvg "wox/util/svg"
)

// Render the folder action glyphs at both menu and preview sizes with the menu's theme tint.
func TestRenderFolderPreview(t *testing.T) {
	for _, name := range []string{ControlFolderOpen, ControlFolderAdd, ControlFolderMove} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			source := strings.ReplaceAll(Get(name).ImageData, "var(--wox-theme-icon-color)", "#e8eaed")
			for _, size := range []int{16, 24, 64, 128} {
				img, err := woxsvg.Render(source, size, size)
				if err != nil {
					t.Fatal(err)
				}
				f, err := os.Create(filepath.Join(dir, strconv.Itoa(size)+".png"))
				if err != nil {
					t.Fatal(err)
				}
				if err := png.Encode(f, img); err != nil {
					f.Close()
					t.Fatal(err)
				}
				if err := f.Close(); err != nil {
					t.Fatal(err)
				}
			}
		})
	}
}
