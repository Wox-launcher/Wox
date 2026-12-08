//go:build linux && cgo

package keyboard

import "wox/util"

func init() {
	standaloneHoldListenerPlatform = func(key Key, handler RawKeyHandler) (StandaloneHoldSubscription, bool, error) {
		switch {
		case util.IsHyprlandSession():
			return addStandaloneHoldListenerHyprland(key, handler)
		case util.IsKDEWayland():
			subscription, err := addStandaloneHoldListenerKDE(key, handler)
			return subscription, true, err
		default:
			return nil, false, nil
		}
	}
}
