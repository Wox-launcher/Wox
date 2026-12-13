//go:build linux && cgo

package keyboard

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"wox/util"
	"wox/util/diagnostic"

	"github.com/godbus/dbus/v5"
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

// KDE portals before 6.7.4 keep the first description for each shortcut ID.
// Refresh only the label after portal approval. KGlobalAccel retains the user's
// actual and default keys, including deliberately unassigned shortcuts.
func refreshKDEShortcutDescriptions(conn *dbus.Conn, specs []portalShortcutSpec) {
	ctx, cancel := context.WithTimeout(util.NewTraceContext(), time.Second)
	defer cancel()
	accel := conn.Object("org.kde.kglobalaccel", "/kglobalaccel")
	actions, err := kdeShortcutActions(ctx, accel)
	if err != nil {
		util.GetLogger().Debug(ctx, "[hotkey] cannot read KDE shortcut labels: "+diagnostic.ErrorKind(err))
		return
	}
	for _, action := range kdeShortcutLabelUpdates(actions, specs) {
		if err := accel.CallWithContext(ctx, "org.kde.KGlobalAccel.doRegister", dbus.FlagNoAutoStart, action).Err; err != nil {
			util.GetLogger().Debug(ctx, "[hotkey] cannot update KDE shortcut label: "+diagnostic.ErrorKind(err))
			return
		}
	}
}

// doRegister can also create actions. Intersect the existing Wox component with
// this session's approved IDs to avoid creating entries or touching old ones.
func kdeShortcutLabelUpdates(actions [][]string, specs []portalShortcutSpec) [][]string {
	descriptions := make(map[string]string, len(specs))
	for _, spec := range specs {
		descriptions[spec.ID], _ = spec.Options["description"].Value().(string)
	}
	var updates [][]string
	for _, action := range actions {
		// KGlobalAccel action IDs contain component ID, action ID, and their display names.
		if len(action) != 4 || action[0] != util.LinuxDesktopAppID {
			continue
		}
		if label := descriptions[action[1]]; label != "" && label != action[3] {
			updates = append(updates, []string{action[0], action[1], action[2], label})
		}
	}
	return updates
}

// kdeShortcutActions queries only the component Wox registered with the portal.
func kdeShortcutActions(ctx context.Context, accel dbus.BusObject) ([][]string, error) {
	var actions [][]string
	component := []string{util.LinuxDesktopAppID, "", "", ""}
	err := accel.CallWithContext(ctx, "org.kde.KGlobalAccel.allActionsForComponent", dbus.FlagNoAutoStart, component).Store(&actions)
	return actions, err
}

// PruneStaleShortcuts runs once after a complete startup, never during a
// settings trial, rollback, plugin reload or shutdown.
func (r *waylandHotkeySessionRegistration) PruneStaleShortcuts(ctx context.Context) error {
	if !util.IsKDEWayland() || r.conn == nil {
		return nil
	}
	waylandPortalMu.Lock()
	soleSession := len(waylandPortalRegistrations) == 1 && waylandPortalRegistrations[r.sessionPath] != nil
	waylandPortalMu.Unlock()
	if !soleSession {
		return nil
	}

	ctx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	accel := r.conn.Object("org.kde.kglobalaccel", "/kglobalaccel")
	actions, err := kdeShortcutActions(ctx, accel)
	if err != nil {
		return err
	}
	for _, id := range staleKDEShortcutIDs(actions, r.shortcutIDs) {
		var removed bool
		if err := accel.CallWithContext(ctx, "org.kde.KGlobalAccel.unregister", dbus.FlagNoAutoStart, util.LinuxDesktopAppID, id).Store(&removed); err != nil {
			return err
		}
		if removed {
			util.GetLogger().Info(ctx, fmt.Sprintf("[hotkey] removed stale KDE shortcut: %s", id))
		}
	}
	return nil
}

// KDE can remap or unassign a shortcut. Only compare stable action IDs, and
// require KDE to confirm the entire live group before removing anything.
func staleKDEShortcutIDs(actions [][]string, active []string) []string {
	if len(active) == 0 {
		return nil
	}
	saved := make(map[string]bool, len(actions))
	for _, action := range actions {
		if len(action) != 4 || action[0] != util.LinuxDesktopAppID {
			continue
		}
		if trigger, ok := strings.CutPrefix(action[1], portalShortcutIDPrefix); ok && trigger != "" {
			saved[action[1]] = true
		}
	}
	for _, id := range active {
		if !saved[id] {
			return nil
		}
		delete(saved, id)
	}
	var stale []string
	for id := range saved {
		stale = append(stale, id)
	}
	return stale
}
