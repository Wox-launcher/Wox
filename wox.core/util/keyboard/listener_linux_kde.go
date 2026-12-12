//go:build linux && cgo

package keyboard

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"wox/util"
)

const kdeRelayName = "Wox KDE Keyboard Relay"

type kdeRawSubscription struct {
	RawKeySubscription
}

var kdeRelayObservers = util.NewHashMap[*kdeRawSubscription, RawKeyHandler]()

// addRawKeyListenerLinuxKDE keeps passive shortcuts subscribed when the relay
// becomes the sole evdev reader. Its virtual output would report those keys twice.
func addRawKeyListenerLinuxKDE(handler RawKeyHandler) (RawKeySubscription, error) {
	devices, err := kdeKeyboardSources()
	if err != nil {
		return nil, err
	}
	observer := &kdeRawSubscription{}
	observer.RawKeySubscription, err = addRawKeyListenerLinuxEvdevDevices(devices, handler)
	if err != nil {
		return nil, err
	}
	kdeRelayObservers.Store(observer, handler)
	return observer, nil
}

func (s *kdeRawSubscription) Close() error {
	kdeRelayObservers.Delete(s)
	return s.RawKeySubscription.Close()
}

// kdeKeyboardSources excludes virtual output owned by any Wox relay instance.
func kdeKeyboardSources() ([]string, error) {
	devices, err := discoverKeyboardDevices()
	return slices.DeleteFunc(devices, func(path string) bool {
		name, _ := os.ReadFile(filepath.Join("/sys/class/input", filepath.Base(path), "device/name"))
		return strings.TrimSpace(string(name)) == kdeRelayName
	}), err
}
