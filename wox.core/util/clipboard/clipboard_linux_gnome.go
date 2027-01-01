//go:build linux

package clipboard

import (
	"sync"
	"wox/util/gnomeshell"
)

var gnomeClipboardPortalOnce sync.Once

// gnomeWaylandClipboard prefers the Shell extension. If the
// portal RemoteDesktop session is not ready, reads fall back to
// ext-data-control-v1 and writes fall back to wl-copy.
type gnomeWaylandClipboard struct{}

func newGnomeWaylandClipboard() gnomeWaylandClipboard {
	return gnomeWaylandClipboard{}
}

func (gnomeWaylandClipboard) name() string {
	return "gnome-wayland"
}

// gnomeClipboardPortalReady keeps the permission dialog off the clipboard reads and watcher.
func gnomeClipboardPortalReady() bool {
	gnomeClipboardPortalOnce.Do(func() { go openLinuxPortalClipboard() })
	return portalReady()
}

// tryPublishPNGOnWorker uses the Shell or an approved portal when the window that owns the
// GTK clipboard may be hidden, such as after a separate screenshot helper confirms a capture.
func tryPublishPNGOnWorker(png []byte) (bool, error) {
	if len(png) == 0 {
		return false, nil
	}
	if _, ok := linuxClipboardBackend().(gnomeWaylandClipboard); !ok || (!useShellClipboard() && !portalReady()) {
		return false, nil
	}
	return true, WriteImageBytes(png, nil)
}

func (gnomeWaylandClipboard) readContentType() Type {
	if useShellClipboard() {
		_, mimes, _ := gnomeshell.Offer()
		return portalMimeTypesContentType(mimes)
	}
	if gnomeClipboardPortalReady() {
		return portalReadContentType()
	}
	return dataControlReadContentType()
}

func (gnomeWaylandClipboard) readText() (string, error) {
	if useShellClipboard() {
		return shellClipboardText()
	}
	if gnomeClipboardPortalReady() {
		return portalReadText()
	}
	return dataControlReadText()
}

func (gnomeWaylandClipboard) readFilePaths() ([]string, error) {
	if useShellClipboard() {
		return shellClipboardFiles()
	}
	if gnomeClipboardPortalReady() {
		return portalReadFilePaths()
	}
	return dataControlReadFilePaths()
}

func (gnomeWaylandClipboard) readImageSnapshot() (*ImageSnapshot, error) {
	if useShellClipboard() {
		data, err := shellClipboardRead(portalMimePNG)
		if err != nil {
			return nil, err
		}
		return encodedImageSnapshot(data)
	}
	if gnomeClipboardPortalReady() {
		return portalReadImageSnapshot()
	}
	return dataControlReadImageSnapshot()
}

func (gnomeWaylandClipboard) writeText(text string) error {
	if useShellClipboard() {
		return gnomeshell.Write(portalMimeTextUTF8, []byte(text))
	}
	if gnomeClipboardPortalReady() {
		return portalWriteText(text)
	}
	return waylandCopy(portalMimeTextUTF8, []byte(text))
}

func (gnomeWaylandClipboard) writeFilePaths(paths []string) error {
	if useShellClipboard() {
		data, err := buildPortalURIListPayload(paths)
		if err != nil {
			return err
		}
		return gnomeshell.Write(portalMimeURIList, data)
	}
	if gnomeClipboardPortalReady() {
		return portalWriteFilePaths(paths)
	}
	return newWaylandClipboard().writeFilePaths(paths)
}

func (gnomeWaylandClipboard) writeImageBytes(pngData []byte) error {
	if useShellClipboard() {
		return gnomeshell.Write(portalMimePNG, pngData)
	}
	if gnomeClipboardPortalReady() {
		return portalWriteImageBytes(pngData)
	}
	return waylandCopy(portalMimePNG, pngData)
}

func (gnomeWaylandClipboard) isChanged() bool {
	if useShellClipboard() {
		serial, mimes, err := gnomeshell.Offer()
		if err != nil {
			shellClipboardSerial.Store(0)
			return false
		}
		return shellClipboardSerial.Swap(serial) != serial && portalMimeTypesContentType(mimes) != ""
	}
	if gnomeClipboardPortalReady() {
		return portalIsChanged()
	}
	return dataControlIsChanged()
}

func (gnomeWaylandClipboard) isSensitive() bool {
	if useShellClipboard() {
		_, mimes, err := gnomeshell.Offer()
		return err != nil || isLinuxSensitiveMimeTypes(mimes)
	}
	if gnomeClipboardPortalReady() {
		return portalIsSensitive()
	}
	return dataControlIsSensitive()
}

func (gnomeWaylandClipboard) watchSnapshot() string {
	if useShellClipboard() {
		return "backend=gnome-shell"
	}
	if gnomeClipboardPortalReady() {
		return portalWatchSnapshot()
	}
	return portalWatchSnapshot() + " " + dataControlWatchSnapshot()
}

func (gnomeWaylandClipboard) checkAfterWake() {
	if useShellClipboard() {
		return
	}
	portalCheckAfterWake()
}
