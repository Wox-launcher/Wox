package quickjump

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework Cocoa -framework ApplicationServices
#include <stdint.h>
extern void fileExplorerActivatedCallbackCGO(int pid, int isFileDialog, uintptr_t windowId, int x, int y, int w, int h);
extern void fileExplorerDeactivatedCallbackCGO();
int getCurrentFinderWindowRect(int *x, int *y, int *w, int *h);
uint32_t getOpenSaveDialogWindowIdByPid(int pid);
int refreshFileExplorerMonitorState();
int isOpenSaveDialogTextInputFocused();
void startFileExplorerMonitor();
void stopFileExplorerMonitor();
*/
import "C"

import (
	"strings"
	"sync"
	"wox/util/keyboard"
	"wox/util/window"
)

var (
	explorerActivatedCallback   func(pid int)
	explorerDeactivatedCallback func()
	dialogActivatedCallback     func(OpenSaveDialogActivatedEvent)
	dialogDeactivatedCallback   func()
	explorerKeyListener         func(key string)
	dialogKeyListener           func(key string)

	explorerActive bool
	explorerRectX  int
	explorerRectY  int
	explorerRectW  int
	explorerRectH  int

	dialogActive bool
	dialogRectX  int
	dialogRectY  int
	dialogRectW  int
	dialogRectH  int

	rawKeySubscription keyboard.RawKeySubscription
)

// stateMu protects Explorer/dialog state shared by native activation callbacks
// and the raw-key listener path.
var stateMu sync.RWMutex

type monitorState int

const (
	stateNone monitorState = iota
	stateExplorer
	stateDialog
)

var currentState monitorState = stateNone
var foregroundTransition explorerTransitionState

//export fileExplorerActivatedCallbackCGO
func fileExplorerActivatedCallbackCGO(pid C.int, isFileDialog C.int, windowId C.uintptr_t, x, y, w, h C.int) {
	isDialog := int(isFileDialog) == 1
	rectX, rectY, rectW, rectH := int(x), int(y), int(w), int(h)
	windowID := formatExplorerWindowID(uintptr(windowId))
	if windowID == "" {
		windowID = strings.TrimSpace(window.GetActiveWindowId())
	}
	var deactivated func()
	var activatedExplorer func(pid int)
	var activatedDialog func(OpenSaveDialogActivatedEvent)
	var dialogEvent OpenSaveDialogActivatedEvent

	stateMu.Lock()
	if isDialog {
		if currentState == stateExplorer {
			explorerActive = false
			deactivated = explorerDeactivatedCallback
		}
		dialogEvent = foregroundTransition.ActivateDialog(int(pid), windowID)
		currentState = stateDialog
		dialogActive = true
		dialogRectX = rectX
		dialogRectY = rectY
		dialogRectW = rectW
		dialogRectH = rectH
		activatedDialog = dialogActivatedCallback
	} else {
		if currentState == stateDialog {
			dialogActive = false
			deactivated = dialogDeactivatedCallback
		}
		foregroundTransition.ActivateExplorer(ExplorerWindowRef{Pid: int(pid), WindowID: windowID})
		currentState = stateExplorer
		explorerActive = true
		explorerRectX = rectX
		explorerRectY = rectY
		explorerRectW = rectW
		explorerRectH = rectH
		activatedExplorer = explorerActivatedCallback
	}
	stateMu.Unlock()

	if deactivated != nil {
		deactivated()
	}
	if activatedExplorer != nil {
		activatedExplorer(int(pid))
	}
	if activatedDialog != nil {
		activatedDialog(dialogEvent)
	}
}

//export fileExplorerDeactivatedCallbackCGO
func fileExplorerDeactivatedCallbackCGO() {
	var deactivated func()

	stateMu.Lock()
	if currentState == stateExplorer {
		explorerActive = false
		deactivated = explorerDeactivatedCallback
	}
	if currentState == stateDialog {
		dialogActive = false
		deactivated = dialogDeactivatedCallback
	}
	foregroundTransition.Deactivate()
	currentState = stateNone
	stateMu.Unlock()

	if deactivated != nil {
		deactivated()
	}
}

func checkUpdateMonitorState() error {
	stateMu.RLock()
	needMonitor := explorerActivatedCallback != nil || explorerDeactivatedCallback != nil ||
		dialogActivatedCallback != nil || dialogDeactivatedCallback != nil ||
		explorerKeyListener != nil || dialogKeyListener != nil
	needRawListener := explorerKeyListener != nil || dialogKeyListener != nil
	stateMu.RUnlock()

	if needMonitor {
		C.startFileExplorerMonitor()
	} else {
		C.stopFileExplorerMonitor()
		stateMu.Lock()
		currentState = stateNone
		explorerActive = false
		dialogActive = false
		foregroundTransition.Reset()
		stateMu.Unlock()
	}

	if needRawListener {
		if rawKeySubscription == nil {
			subscription, err := keyboard.AddRawKeyListener(handleExplorerRawKeyEvent)
			if err == nil {
				rawKeySubscription = subscription
			} else {
				return err
			}
		}
		return nil
	}

	if rawKeySubscription != nil {
		_ = rawKeySubscription.Close()
		rawKeySubscription = nil
	}
	return nil
}

func StartExplorerMonitor(activated func(pid int), deactivated func(), keyListener func(string)) {
	stateMu.Lock()
	explorerActivatedCallback = activated
	explorerDeactivatedCallback = deactivated
	explorerKeyListener = keyListener
	stateMu.Unlock()
	_ = checkUpdateMonitorState()
}

func StopExplorerMonitor() {
	stateMu.Lock()
	explorerActivatedCallback = nil
	explorerDeactivatedCallback = nil
	explorerKeyListener = nil
	if currentState == stateExplorer {
		currentState = stateNone
		explorerActive = false
	}
	stateMu.Unlock()
	_ = checkUpdateMonitorState()
}

func GetActiveExplorerRect() (int, int, int, int, bool) {
	stateMu.RLock()
	isActive := explorerActive
	stateMu.RUnlock()

	if isActive {
		var x, y, w, h C.int
		if int(C.getCurrentFinderWindowRect(&x, &y, &w, &h)) == 1 {
			stateMu.Lock()
			explorerRectX = int(x)
			explorerRectY = int(y)
			explorerRectW = int(w)
			explorerRectH = int(h)
			rectX, rectY, rectW, rectH := explorerRectX, explorerRectY, explorerRectW, explorerRectH
			stateMu.Unlock()
			return rectX, rectY, rectW, rectH, true
		}
		stateMu.Lock()
		explorerActive = false
		if currentState == stateExplorer {
			currentState = stateNone
		}
		stateMu.Unlock()
		return 0, 0, 0, 0, false
	}
	return 0, 0, 0, 0, false
}

func StartExplorerOpenSaveMonitor(activated func(OpenSaveDialogActivatedEvent), deactivated func(), keyListener func(string)) {
	stateMu.Lock()
	dialogActivatedCallback = activated
	dialogDeactivatedCallback = deactivated
	dialogKeyListener = keyListener
	stateMu.Unlock()
	_ = checkUpdateMonitorState()
}

func StopExplorerOpenSaveMonitor() {
	stateMu.Lock()
	dialogActivatedCallback = nil
	dialogDeactivatedCallback = nil
	dialogKeyListener = nil
	if currentState == stateDialog {
		currentState = stateNone
		dialogActive = false
	}
	stateMu.Unlock()
	_ = checkUpdateMonitorState()
}

func GetActiveDialogRect() (int, int, int, int, bool) {
	stateMu.RLock()
	defer stateMu.RUnlock()
	if dialogActive {
		return dialogRectX, dialogRectY, dialogRectW, dialogRectH, true
	}
	return 0, 0, 0, 0, false
}

// GetOpenSaveDialogRectByPid falls back to the focused dialog snapshot on macOS, where the monitor already tracks the active file dialog.
func GetOpenSaveDialogRectByPid(pid int) (int, int, int, int, bool) {
	return GetActiveDialogRect()
}

// GetOpenSaveDialogWindowIdByPid returns the CGWindowID of the active file dialog owned by pid.
func GetOpenSaveDialogWindowIdByPid(pid int) string {
	if pid <= 0 {
		return ""
	}
	return formatExplorerWindowID(uintptr(C.getOpenSaveDialogWindowIdByPid(C.int(pid))))
}

// AddExplorerRawKeyListener is intentionally unsupported on macOS. Finder has
// native Quick Look, so Wox does not add a Selection Space-key listener there.
func AddExplorerRawKeyListener(listener ExplorerRawKeyListener) (ExplorerRawKeySubscription, error) {
	return nil, nil
}

// AddExplorerOpenSaveRawKeyListener is intentionally unsupported on macOS.
func AddExplorerOpenSaveRawKeyListener(listener ExplorerRawKeyListener) (ExplorerRawKeySubscription, error) {
	return nil, nil
}

func handleExplorerRawKeyEvent(event keyboard.RawKeyEvent) bool {
	if event.Key == keyboard.KeyUnknown {
		return false
	}

	if event.Type == keyboard.EventTypeKeyUp {
		return false
	}

	typeToSearch := isTypeToSearchEnabled()
	if !typeToSearch && !isExplorerOpenSearchShortcut(event) {
		return false
	}

	// Refresh native monitor state on each key so dialog text fields immediately
	// stop participating in Explorer type-to-search.
	if int(C.refreshFileExplorerMonitorState()) == 0 {
		return false
	}

	key := strings.ToLower(event.Character)
	stateMu.RLock()
	state := currentState
	explorerListener := explorerKeyListener
	dialogListener := dialogKeyListener
	stateMu.RUnlock()

	ignoredApp := isMonitoredAppIgnored()
	if typeToSearch && state == stateExplorer && explorerListener != nil && !ignoredApp {
		if shouldDispatchTypeToSearch(event) {
			explorerListener(key)
		}
	}
	if state == stateDialog && dialogListener != nil && !ignoredApp {
		if isExplorerOpenSearchShortcut(event) {
			dialogListener(explorerOpenSearchEventKey)
			return true
		}
		// Keep filename typing native without hiding the dialog hint or disabling its explicit shortcut.
		if typeToSearch && int(C.isOpenSaveDialogTextInputFocused()) == 0 && shouldDispatchTypeToSearch(event) {
			dialogListener(key)
		}
	}
	return false
}

func shouldDispatchTypeToSearch(event keyboard.RawKeyEvent) bool {
	return event.Type == keyboard.EventTypeKeyDown &&
		!event.Key.IsModifier() &&
		event.Character != "" &&
		event.Modifiers&(keyboard.ModifierCtrl|keyboard.ModifierAlt|keyboard.ModifierSuper) == 0
}
