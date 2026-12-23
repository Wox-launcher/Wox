//go:build linux

package clipboard

import "sync"

var gnomeClipboardPortalOnce sync.Once

// gnomeWaylandClipboard uses the desktop portal on GNOME Wayland. If the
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

// tryPublishPNGOnWorker uses the approved Portal when the window that owns the
// GTK clipboard may be hidden, such as after a separate screenshot helper confirms a capture.
func tryPublishPNGOnWorker(png []byte) (bool, error) {
	if len(png) == 0 || !portalReady() {
		return false, nil
	}
	if _, ok := linuxClipboardBackend().(gnomeWaylandClipboard); !ok {
		return false, nil
	}
	return true, WriteImageBytes(png, nil)
}

func (gnomeWaylandClipboard) readContentType() Type {
	if gnomeClipboardPortalReady() {
		return portalReadContentType()
	}
	return dataControlReadContentType()
}

func (gnomeWaylandClipboard) readText() (string, error) {
	if gnomeClipboardPortalReady() {
		return portalReadText()
	}
	return dataControlReadText()
}

func (gnomeWaylandClipboard) readFilePaths() ([]string, error) {
	if gnomeClipboardPortalReady() {
		return portalReadFilePaths()
	}
	return dataControlReadFilePaths()
}

func (gnomeWaylandClipboard) readImageSnapshot() (*ImageSnapshot, error) {
	if gnomeClipboardPortalReady() {
		return portalReadImageSnapshot()
	}
	return dataControlReadImageSnapshot()
}

func (gnomeWaylandClipboard) writeText(text string) error {
	if gnomeClipboardPortalReady() {
		return portalWriteText(text)
	}
	return waylandCopy(portalMimeTextUTF8, []byte(text))
}

func (gnomeWaylandClipboard) writeFilePaths(paths []string) error {
	if gnomeClipboardPortalReady() {
		return portalWriteFilePaths(paths)
	}
	return newWaylandClipboard().writeFilePaths(paths)
}

func (gnomeWaylandClipboard) writeImageBytes(pngData []byte) error {
	if gnomeClipboardPortalReady() {
		return portalWriteImageBytes(pngData)
	}
	return waylandCopy(portalMimePNG, pngData)
}

func (gnomeWaylandClipboard) isChanged() bool {
	if gnomeClipboardPortalReady() {
		return portalIsChanged()
	}
	return dataControlIsChanged()
}

func (gnomeWaylandClipboard) isSensitive() bool {
	if gnomeClipboardPortalReady() {
		return portalIsSensitive()
	}
	return dataControlIsSensitive()
}

func (gnomeWaylandClipboard) watchSnapshot() string {
	if gnomeClipboardPortalReady() {
		return portalWatchSnapshot()
	}
	return portalWatchSnapshot() + " " + dataControlWatchSnapshot()
}

func (gnomeWaylandClipboard) checkAfterWake() {
	portalCheckAfterWake()
}
