//go:build linux

package clipboard

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

// Model xclip owners that return their payload even when asked for a format they never offered.
func TestX11ClipboardReadsOnlyAdvertisedTargets(t *testing.T) {
	dir := t.TempDir()
	const script = `#!/bin/sh
if [ "$4" = TARGETS ]; then
  printf 'TARGETS\n%s\n' "$WOX_TEST_X11_TARGET"
elif [ "$WOX_TEST_X11_TARGET" = image/png ]; then
  printf '\211PNG'
else
  [ "$4" = "$WOX_TEST_X11_TARGET" ] && printf 'query text'
fi
`
	require.NoError(t, os.WriteFile(filepath.Join(dir, "xclip"), []byte(script), 0755))
	t.Setenv("PATH", dir)
	clipboard := newX11Clipboard()

	t.Setenv("WOX_TEST_X11_TARGET", "image/png")
	_, err := clipboard.readText()
	require.ErrorIs(t, err, noDataErr)
	_, err = clipboard.readFilePaths()
	require.ErrorIs(t, err, noDataErr)
	data, err := clipboard.readMIME(nil, portalMimePNG)
	require.NoError(t, err)
	require.Equal(t, []byte{0x89, 'P', 'N', 'G'}, data)

	// X11 atom names are case-sensitive even when the MIME type is equivalent.
	t.Setenv("WOX_TEST_X11_TARGET", "text/plain;charset=UTF-8")
	text, err := clipboard.readText()
	require.NoError(t, err)
	require.Equal(t, "query text", text)
}
