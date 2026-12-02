//go:build darwin

package clipboard

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os/exec"
	"path/filepath"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"
)

// TestReadDistinguishesRemoteAndFileURLs covers Safari's URL-plus-text pasteboard payload.
func TestReadDistinguishesRemoteAndFileURLs(t *testing.T) {
	const remoteURL = "https://github.com/Wox-launcher/Wox/issues/4532"
	setRemoteURL := exec.Command("osascript", "-l", "JavaScript", "-e", `
ObjC.import("AppKit");
const pasteboard = $.NSPasteboard.generalPasteboard;
pasteboard.clearContents;
pasteboard.setStringForType("https://github.com/Wox-launcher/Wox/issues/4532", "public.url");
pasteboard.setStringForType("https://github.com/Wox-launcher/Wox/issues/4532", $.NSPasteboardTypeString);
`)
	output, err := setRemoteURL.CombinedOutput()
	require.NoError(t, err, string(output))

	data, err := Read()
	require.NoError(t, err)
	require.Equal(t, ClipboardTypeText, data.GetType())
	require.Equal(t, remoteURL, data.String())

	filePath := filepath.Join(t.TempDir(), "clipboard-file.txt")
	require.NoError(t, Write(&FilePathData{FilePaths: []string{filePath}}))

	data, err = Read()
	require.NoError(t, err)
	require.Equal(t, ClipboardTypeFile, data.GetType())
	require.Equal(t, filePath, data.(*FilePathData).FilePaths[0])
}

// TestDarwinClipboardAutoreleaseRoundTrip exercises text and image pasteboard reads from worker goroutines.
func TestDarwinClipboardAutoreleaseRoundTrip(t *testing.T) {
	const sampleText = "wox-darwin-clipboard-autorelease-roundtrip"
	require.NoError(t, writeTextData(sampleText))

	var wg sync.WaitGroup
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			got, err := readText()
			require.NoError(t, err)
			require.Equal(t, sampleText, got)
		}()
	}
	wg.Wait()

	img := image.NewRGBA(image.Rect(0, 0, 16, 16))
	for y := range 16 {
		for x := range 16 {
			img.SetRGBA(x, y, color.RGBA{R: 12, G: 120, B: 220, A: 255})
		}
	}
	var encoded bytes.Buffer
	require.NoError(t, png.Encode(&encoded, img))
	require.NoError(t, writeImageData(img))

	snapshot, err := readImageSnapshot()
	require.NoError(t, err)
	require.NotNil(t, snapshot)
	require.Equal(t, 16, snapshot.Bounds().Dx())
	require.Equal(t, 16, snapshot.Bounds().Dy())
	snapshotImg, err := snapshot.Decode(0)
	require.NoError(t, err)
	require.Equal(t, 16, snapshotImg.Bounds().Dx())
	require.Equal(t, 16, snapshotImg.Bounds().Dy())

	decoded, err := readImage()
	require.NoError(t, err)
	require.Equal(t, 16, decoded.Bounds().Dx())
	require.Equal(t, 16, decoded.Bounds().Dy())
}
