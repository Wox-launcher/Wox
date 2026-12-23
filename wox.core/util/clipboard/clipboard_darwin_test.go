//go:build darwin

package clipboard

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"testing"
	"time"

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

// TestDarwinSensitivePasteboardMarkers verifies ConcealedType and TransientType
// detection without breaking direct ReadText, and checks watchChange drops them.
func TestDarwinSensitivePasteboardMarkers(t *testing.T) {
	previous, prevErr := Read()
	t.Cleanup(func() {
		if prevErr == nil && previous != nil {
			_ = Write(previous)
		}
	})

	runJXA := func(script string) {
		t.Helper()
		cmd := exec.Command("osascript", "-l", "JavaScript", "-e", script)
		output, err := cmd.CombinedOutput()
		require.NoError(t, err, string(output))
	}

	// Normal text is not sensitive.
	require.NoError(t, WriteText("wox-normal-clipboard-text"))
	require.False(t, isClipboardSensitive())

	// ConcealedType marks a password copy as sensitive while ReadText still works.
	runJXA(`
ObjC.import("AppKit");
const pb = $.NSPasteboard.generalPasteboard;
pb.clearContents;
pb.setStringForType("s3cr3t-concealed", $.NSPasteboardTypeString);
pb.setStringForType("", "org.nspasteboard.ConcealedType");
`)
	require.True(t, isClipboardSensitive())
	text, err := ReadText()
	require.NoError(t, err)
	require.Equal(t, "s3cr3t-concealed", text)

	// TransientType marks a transient copy as sensitive while ReadText still works.
	runJXA(`
ObjC.import("AppKit");
const pb = $.NSPasteboard.generalPasteboard;
pb.clearContents;
pb.setStringForType("s3cr3t-transient", $.NSPasteboardTypeString);
pb.setStringForType("", "org.nspasteboard.TransientType");
`)
	require.True(t, isClipboardSensitive())
	text, err = ReadText()
	require.NoError(t, err)
	require.Equal(t, "s3cr3t-transient", text)

	// Multi-item pasteboard where only one NSPasteboardItem carries ConcealedType.
	runJXA(`
ObjC.import("AppKit");
const pb = $.NSPasteboard.generalPasteboard;
pb.clearContents;
const item1 = $.NSPasteboardItem.alloc.init;
item1.setStringForType("plain-item", $.NSPasteboardTypeString);
const item2 = $.NSPasteboardItem.alloc.init;
item2.setStringForType("secret-item", $.NSPasteboardTypeString);
item2.setStringForType("", "org.nspasteboard.ConcealedType");
const items = $.NSMutableArray.array;
items.addObject(item1);
items.addObject(item2);
pb.writeObjects(items);
`)
	require.True(t, isClipboardSensitive())

	// End-to-end watchChange drops a concealed macOS pasteboard change and delivers a normal one.
	delivered := make(chan Data, 2)
	_, unsub := addWatchSubscription(func(data Data) {
		delivered <- data
	})
	t.Cleanup(unsub)

	// Sync revision baseline before writing concealed text.
	_, _ = Revision()
	lastWriteTimestamp.Store(time.Now().Add(-2 * selfWriteWindow).UnixMilli())

	runJXA(`
ObjC.import("AppKit");
const pb = $.NSPasteboard.generalPasteboard;
pb.clearContents;
pb.setStringForType("s3cr3t-watched", $.NSPasteboardTypeString);
pb.setStringForType("", "org.nspasteboard.ConcealedType");
`)
	watchChange()
	select {
	case data := <-delivered:
		t.Fatalf("concealed macOS pasteboard change was delivered: %v", data)
	default:
	}

	runJXA(`
ObjC.import("AppKit");
const pb = $.NSPasteboard.generalPasteboard;
pb.clearContents;
pb.setStringForType("wox-visible-after-secret", $.NSPasteboardTypeString);
`)
	watchChange()
	select {
	case data := <-delivered:
		require.Equal(t, ClipboardTypeText, data.GetType())
		require.Equal(t, "wox-visible-after-secret", data.String())
	case <-time.After(time.Second):
		t.Fatal("normal macOS pasteboard change after secret was not delivered")
	}
}

func TestMacDefaultIgnoredApplications(t *testing.T) {
	resolved := resolveDefaultIgnoredApplications(
		macDefaultIgnoredAppSpecs,
		func(path string) bool {
			return path == "/System/Applications/Utilities/Keychain Access.app"
		},
		func(string) string { return "" },
	)
	require.Len(t, resolved, 1)
	require.Equal(t, "com.apple.keychainaccess", resolved[0].Identity)
	require.Equal(t, "Keychain Access", resolved[0].Name)
	require.Equal(t, "/System/Applications/Utilities/Keychain Access.app", resolved[0].Path)

	apps := DefaultIgnoredApplications()
	require.NotEmpty(t, apps)
	for _, app := range apps {
		require.NotEmpty(t, app.Name)
		require.NotEmpty(t, app.Identity)
		_, err := os.Stat(app.Path)
		require.NoError(t, err, "default ignored app path must exist: %s", app.Path)
	}
}
