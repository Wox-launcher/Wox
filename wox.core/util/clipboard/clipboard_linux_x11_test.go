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

func TestX11ClipboardIgnoresPasswordManagerHint(t *testing.T) {
	dir := t.TempDir()
	markerFile := filepath.Join(dir, "payload-read")
	script := `#!/bin/sh
if [ "$4" = TARGETS ]; then
  if [ "$WOX_TEST_X11_SENSITIVE" = "1" ]; then
    printf 'TARGETS\ntext/plain;charset=utf-8\nx-kde-passwordManagerHint\n'
  else
    printf 'TARGETS\ntext/plain;charset=utf-8\n'
  fi
else
  echo read >> "` + markerFile + `"
  printf 'clipboard-text'
fi
`
	require.NoError(t, os.WriteFile(filepath.Join(dir, "xclip"), []byte(script), 0755))
	t.Setenv("PATH", dir)
	clipboard := newX11Clipboard()

	// Initial normal copy is detected and read.
	t.Setenv("WOX_TEST_X11_SENSITIVE", "0")
	require.False(t, clipboard.isSensitive())
	require.True(t, clipboard.isChanged())
	require.False(t, clipboard.isChanged())
	require.NoError(t, os.Remove(markerFile))

	// Secret copy reports sensitive, updates fingerprint once, and never reads payload.
	t.Setenv("WOX_TEST_X11_SENSITIVE", "1")
	require.True(t, clipboard.isSensitive())
	require.True(t, clipboard.isChanged())
	require.False(t, clipboard.isChanged())
	_, statErr := os.Stat(markerFile)
	require.True(t, os.IsNotExist(statErr), "x11 isChanged must not read payload when x-kde-passwordManagerHint is present")

	// Copying the same normal text after a secret is detected again.
	t.Setenv("WOX_TEST_X11_SENSITIVE", "0")
	require.False(t, clipboard.isSensitive())
	require.True(t, clipboard.isChanged())

	// When filtering is disabled, sensitive changes hash the real payload instead of the sentinel fingerprint.
	prevIgnore := IsIgnoreSensitiveContentEnabled()
	SetIgnoreSensitiveContent(false)
	t.Cleanup(func() { SetIgnoreSensitiveContent(prevIgnore) })
	t.Setenv("WOX_TEST_X11_SENSITIVE", "1")
	require.False(t, clipboard.isChanged())
	_, statErr = os.Stat(markerFile)
	require.NoError(t, statErr, "x11 isChanged must read payload when ignore sensitive content is disabled")
}
