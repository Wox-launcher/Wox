package window

/*
#include "native_linux.h"
*/
import "C"

import "errors"

func (w *platformWindow) canParentPopup() bool {
	return C.wox_linux_can_parent_popup(w.native) != 0
}

// linuxPopupPlacement resolves the parent on the GTK thread before creating the child.
func linuxPopupPlacement(options WindowOptions) (C.WoxLinuxPopup, error) {
	var popup C.WoxLinuxPopup
	p := options.Popup
	if p == nil {
		return popup, nil
	}
	if !options.Nonactivating || p.Parent.PopupParentID() == "" || p.Anchor.Width <= 0 || p.Anchor.Height <= 0 {
		return popup, errors.New("woxui: invalid popup parent or anchor")
	}
	parent, err := p.Parent.native.openNative()
	if err != nil {
		return popup, err
	}
	popup.parent = parent
	popup.x, popup.y = C.float(p.Anchor.X), C.float(p.Anchor.Y)
	popup.width, popup.height = C.float(p.Anchor.Width), C.float(p.Anchor.Height)
	popup.gap = C.float(p.Gap)
	switch p.Side {
	case PopupTop:
		popup.side = C.WOX_POPUP_TOP
	case PopupBottom:
		popup.side = C.WOX_POPUP_BOTTOM
	case PopupLeft:
		popup.side = C.WOX_POPUP_LEFT
	case PopupRight:
		popup.side = C.WOX_POPUP_RIGHT
	default:
		return popup, errors.New("woxui: invalid popup side")
	}
	return popup, nil
}
