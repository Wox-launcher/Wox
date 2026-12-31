//go:build linux

package clipboard

import (
	"image"
	"os"
	"slices"
	"testing"
	"time"

	"wox/util/gnomeshell"
)

// A pending portal authorization must not restore RemoteDesktop after a handover.
func TestGnomeShellSupersedesPortal(t *testing.T) {
	installOwnedPortalSelection(t, ClipboardTypeText, portalMimeTextPlain, []byte("test"))
	previous := shellClipboardActive.Load()
	t.Cleanup(func() { shellClipboardActive.Store(previous) })
	linuxPortalMu.Lock()
	linuxClipboardPortal.authState = linuxPortalAuthActive
	linuxClipboardPortal.authorizedOnce = true
	linuxPortalMu.Unlock()
	activateShellClipboard()
	if portalReady() {
		t.Fatal("portal stayed active")
	}
	if activateLinuxPortalSession(linuxPortalClipboard{}) != 0 || portalReady() {
		t.Fatal("late authorization overrode Shell")
	}
	if !useShellClipboard() {
		t.Fatal("temporary Shell loss restarted the portal")
	}
}

// Run only in a disposable GNOME session. This replaces the desktop selection.
func TestGnomeShellLiveClipboard(t *testing.T) {
	if os.Getenv("WOX_LIVE_GNOME_CLIPBOARD") != "1" {
		t.Skip("requires an isolated GNOME Shell session")
	}
	if !useShellClipboard() {
		t.Fatal("GNOME Shell extension is unavailable")
	}
	received := make(chan Data, 8)
	unsubscribe := Watch(func(data Data) { received <- data })
	defer unsubscribe()
	paths := []string{"/tmp/one space.txt", "/tmp/第二个.txt"}
	bounds := image.Rect(0, 0, 37, 25)
	for _, want := range []Data{&TextData{Text: "Example ☀ 你好"}, &FilePathData{FilePaths: paths}, &ImageData{Image: image.NewNRGBA(bounds)}} {
		if err := Write(want); err != nil {
			t.Fatal(err)
		}
		check := func(got Data) {
			t.Helper()
			if got == nil || got.GetType() != want.GetType() {
				t.Fatalf("expected %s, got %T", want.GetType(), got)
			}
			switch v := got.(type) {
			case *TextData:
				if v.Text != want.String() {
					t.Fatal("changed text")
				}
			case *FilePathData:
				if !slices.Equal(v.FilePaths, paths) {
					t.Fatal("changed paths")
				}
			case *ImageData:
				if v.Image.Bounds() != bounds {
					t.Fatal("changed image bounds")
				}
			}
		}
		got, err := Read()
		if err != nil {
			t.Fatal(err)
		}
		check(got)
		select {
		case got = <-received:
			check(got)
		case <-time.After(4 * time.Second):
			t.Fatalf("missing history event for %s", want.GetType())
		}
	}
	serial, _, err := gnomeshell.Offer()
	if err != nil {
		t.Fatal(err)
	}
	if err := WriteText("replacement"); err != nil {
		t.Fatal(err)
	}
	if _, err := gnomeshell.Read(serial, portalMimeTextUTF8); err == nil {
		t.Fatal("read data belonging to a different clipboard owner")
	}
}
