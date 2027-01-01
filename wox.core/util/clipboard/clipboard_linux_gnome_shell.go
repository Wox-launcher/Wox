//go:build linux

package clipboard

import (
	"strings"
	"sync/atomic"
	"wox/util"
	"wox/util/gnomeshell"
)

var shellClipboardActive atomic.Bool
var shellClipboardSerial atomic.Uint32

// Once connected, wait for the extension across screen locks. Falling back
// during the lock would start a new RemoteDesktop prompt on every unlock.
func useShellClipboard() bool {
	if shellClipboardActive.Load() {
		return true
	}
	if !gnomeshell.Present() {
		return false
	}
	if _, _, err := gnomeshell.Offer(); err != nil {
		return false
	}
	activateShellClipboard()
	return true
}

// Retire an existing portal without scheduling another authorization.
func activateShellClipboard() {
	if !shellClipboardActive.Swap(true) {
		linuxPortalMu.Lock()
		linuxClipboardPortal.authState = linuxPortalAuthDisabled
		action := detachLinuxPortalSessionLocked(linuxClipboardPortal.generation, "GNOME Shell extension enabled")
		linuxPortalMu.Unlock()
		completeLinuxPortalDisconnect(action)
		util.GetLogger().Info(util.NewTraceContext(), "clipboard: GNOME Shell extension active")
	}
}

// shellClipboardRead uses the original spelling offered by the source.
func shellClipboardRead(candidates ...string) ([]byte, error) {
	serial, mimes, err := gnomeshell.Offer()
	if err != nil {
		return nil, err
	}
	return readShellOffer(serial, mimes, candidates...)
}

// Preserve the original MIME spelling and owner revision on transfer.
func readShellOffer(serial uint32, mimes []string, candidates ...string) ([]byte, error) {
	for _, candidate := range candidates {
		for _, mime := range mimes {
			if strings.EqualFold(mime, candidate) {
				data, err := gnomeshell.Read(serial, mime)
				if err == nil && len(data) == 0 {
					return nil, noDataErr
				}
				return data, err
			}
		}
	}
	return nil, noDataErr
}

func shellClipboardText() (string, error) {
	data, err := shellClipboardRead(portalMimeTextUTF8, portalMimeTextPlain, "UTF8_STRING")
	return strings.TrimRight(string(data), "\x00"), err
}

func shellClipboardFiles() ([]string, error) {
	data, err := shellClipboardRead(portalMimeURIList)
	if err != nil {
		return nil, err
	}
	paths := parsePortalURIList(string(data))
	if len(paths) == 0 {
		return nil, noDataErr
	}
	return paths, nil
}

// The history worker checks sensitivity and transfers the same revision.
// Direct reads remain available for explicit paste and restore operations.
func (gnomeWaylandClipboard) readHistory() (Data, error) {
	if !useShellClipboard() {
		return readClipboardData(true)
	}
	serial, mimes, err := gnomeshell.Offer()
	if err != nil {
		return nil, err
	}
	if IsIgnoreSensitiveContentEnabled() && isLinuxSensitiveMimeTypes(mimes) {
		return nil, noDataErr
	}
	switch portalMimeTypesContentType(mimes) {
	case ClipboardTypeText:
		data, err := readShellOffer(serial, mimes, portalMimeTextUTF8, portalMimeTextPlain, "UTF8_STRING")
		if err != nil {
			return nil, err
		}
		return &TextData{Text: strings.TrimRight(string(data), "\x00")}, nil
	case ClipboardTypeFile:
		data, err := readShellOffer(serial, mimes, portalMimeURIList)
		if err != nil {
			return nil, err
		}
		paths := parsePortalURIList(string(data))
		if len(paths) == 0 {
			return nil, noDataErr
		}
		return &FilePathData{FilePaths: paths}, nil
	case ClipboardTypeImage:
		data, err := readShellOffer(serial, mimes, portalMimePNG)
		if err != nil {
			return nil, err
		}
		snapshot, err := encodedImageSnapshot(data)
		if err != nil {
			return nil, err
		}
		return &ImageData{Snapshot: snapshot}, nil
	default:
		return nil, noDataErr
	}
}
