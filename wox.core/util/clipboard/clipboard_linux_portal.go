//go:build linux

package clipboard

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"wox/util"
	"wox/util/diagnostic"

	"github.com/godbus/dbus/v5"
)

const (
	portalBusName                       = "org.freedesktop.portal.Desktop"
	portalObjectPath                    = dbus.ObjectPath("/org/freedesktop/portal/desktop")
	portalClipboardIFace                = "org.freedesktop.portal.Clipboard"
	portalRemoteDesktopIFace            = "org.freedesktop.portal.RemoteDesktop"
	portalRequestIFace                  = "org.freedesktop.portal.Request"
	portalSessionIFace                  = "org.freedesktop.portal.Session"
	portalRequestResponseSignal         = portalRequestIFace + ".Response"
	portalSessionClosedSignal           = portalSessionIFace + ".Closed"
	portalSelectionOwnerChangedSignal   = portalClipboardIFace + ".SelectionOwnerChanged"
	portalSelectionTransferSignal       = portalClipboardIFace + ".SelectionTransfer"
	dbusIFace                           = "org.freedesktop.DBus"
	dbusNameOwnerChangedSignal          = dbusIFace + ".NameOwnerChanged"
	gnomeScreenSaverBusName             = "org.gnome.ScreenSaver"
	gnomeScreenSaverObjectPath          = dbus.ObjectPath("/org/gnome/ScreenSaver")
	gnomeScreenSaverIFace               = "org.gnome.ScreenSaver"
	freedesktopScreenSaverBusName       = "org.freedesktop.ScreenSaver"
	freedesktopScreenSaverObjectPath    = dbus.ObjectPath("/org/freedesktop/ScreenSaver")
	freedesktopScreenSaverLegacyPath    = dbus.ObjectPath("/ScreenSaver")
	freedesktopScreenSaverIFace         = "org.freedesktop.ScreenSaver"
	portalClipboardRequestTimeout       = 30 * time.Second
	portalClipboardProbeTimeout         = 2 * time.Second
	portalClipboardUnsupportedLogPrefix = "clipboard: Linux portal"
	portalReconnectMaxTransientAttempts = 3
)

type linuxPortalAuthState int

const (
	linuxPortalAuthPending linuxPortalAuthState = iota
	linuxPortalAuthActive
	linuxPortalAuthReconnecting
	linuxPortalAuthNeedsReconnect
	linuxPortalAuthDisabled
)

type linuxPortalClipboard struct {
	generation       uint64
	conn             *dbus.Conn
	sessionPath      dbus.ObjectPath
	signals          chan *dbus.Signal
	lifecycleSignals chan *dbus.Signal
	latest           portalClipboardOffer
	lastNoData       time.Time
	writePayloads    map[string][]byte
	// ownsSelection gates local reads; payloads remain available for pending transfers after ownership changes.
	ownsSelection  bool
	pendingChange  bool
	initialized    bool
	authorizedOnce bool
	authState      linuxPortalAuthState
	openErr        error
}

type linuxPortalDisconnectAction struct {
	oldConn         *dbus.Conn
	shouldReconnect bool
}

type portalClipboardOffer struct {
	contentType Type
	mimeTypes   []string
}

var (
	errLinuxPortalClipboardInactive = errors.New("clipboard: portal session is inactive")
	errLinuxPortalAuthDeclined      = errors.New("clipboard: portal authorization declined")
	linuxPortalMu                   sync.Mutex
	linuxClipboardPortal            linuxPortalClipboard
	linuxPortalCounter              uint64
	linuxPortalGeneration           uint64
	linuxPortalWakeCh               = make(chan struct{}, 1)

	// Seam hooks for isolated lifecycle tests.
	connectLinuxPortalSessionFn   = connectLinuxPortalClipboard
	isLinuxScreenLockedFn         = isLinuxScreenLocked
	waitLinuxScreenUnlockFn       = waitLinuxScreenUnlock
	isLinuxPortalSessionAliveFn   = isLinuxPortalSessionAlive
	portalReconnectSettleDelay    = 500 * time.Millisecond
	portalReconnectUnlockDelay    = 500 * time.Millisecond
	portalReconnectRetryBaseDelay = time.Second
)

func portalReady() bool {
	linuxPortalMu.Lock()
	defer linuxPortalMu.Unlock()
	return linuxClipboardPortal.initialized
}

func portalReadContentType() Type {
	var disconnectAction linuxPortalDisconnectAction
	defer func() {
		completeLinuxPortalDisconnect(disconnectAction)
	}()
	linuxPortalMu.Lock()
	defer linuxPortalMu.Unlock()
	if !linuxClipboardPortal.initialized {
		return ""
	}
	_, disconnectAction = drainLinuxPortalClipboardSignalsLocked()
	if !linuxClipboardPortal.initialized {
		return ""
	}
	return linuxClipboardPortal.latest.contentType
}

func portalReadText() (string, error) {
	var disconnectAction linuxPortalDisconnectAction
	defer func() {
		completeLinuxPortalDisconnect(disconnectAction)
	}()
	linuxPortalMu.Lock()
	defer linuxPortalMu.Unlock()
	if !linuxClipboardPortal.initialized {
		return "", errLinuxPortalClipboardInactive
	}
	_, disconnectAction = drainLinuxPortalClipboardSignalsLocked()
	if !linuxClipboardPortal.initialized {
		return "", errLinuxPortalClipboardInactive
	}
	mimeType := choosePortalMimeType(linuxClipboardPortal.latest.mimeTypes, portalMimeTextUTF8, portalMimeTextPlain)
	if mimeType == "" {
		return "", noDataErr
	}
	data, err := readLinuxPortalSelectionLocked(mimeType)
	if err != nil {
		disconnectAction = maybeDetachPortalOnCallErrorLocked(err, "selection read failed")
		return "", err
	}
	text := strings.TrimRight(string(data), "\x00")
	if text == "" {
		return "", noDataErr
	}
	return text, nil
}

func portalReadFilePaths() ([]string, error) {
	var disconnectAction linuxPortalDisconnectAction
	defer func() {
		completeLinuxPortalDisconnect(disconnectAction)
	}()
	linuxPortalMu.Lock()
	defer linuxPortalMu.Unlock()
	if !linuxClipboardPortal.initialized {
		return nil, errLinuxPortalClipboardInactive
	}
	_, disconnectAction = drainLinuxPortalClipboardSignalsLocked()
	if !linuxClipboardPortal.initialized {
		return nil, errLinuxPortalClipboardInactive
	}
	if !portalMimeTypesContain(linuxClipboardPortal.latest.mimeTypes, portalMimeURIList) {
		return nil, noDataErr
	}
	data, err := readLinuxPortalSelectionLocked(portalMimeURIList)
	if err != nil {
		disconnectAction = maybeDetachPortalOnCallErrorLocked(err, "selection read failed")
		return nil, err
	}
	paths := parsePortalURIList(string(data))
	if len(paths) == 0 {
		return nil, noDataErr
	}
	return paths, nil
}

func portalReadImageSnapshot() (*ImageSnapshot, error) {
	var disconnectAction linuxPortalDisconnectAction
	defer func() {
		completeLinuxPortalDisconnect(disconnectAction)
	}()
	linuxPortalMu.Lock()
	defer linuxPortalMu.Unlock()
	if !linuxClipboardPortal.initialized {
		return nil, errLinuxPortalClipboardInactive
	}
	_, disconnectAction = drainLinuxPortalClipboardSignalsLocked()
	if !linuxClipboardPortal.initialized {
		return nil, errLinuxPortalClipboardInactive
	}
	if !portalMimeTypesContain(linuxClipboardPortal.latest.mimeTypes, portalMimePNG) {
		return nil, noDataErr
	}
	data, err := readLinuxPortalSelectionLocked(portalMimePNG)
	if err != nil {
		disconnectAction = maybeDetachPortalOnCallErrorLocked(err, "selection read failed")
		return nil, err
	}
	return encodedImageSnapshot(data)
}

func portalWriteText(text string) error {
	var disconnectAction linuxPortalDisconnectAction
	defer func() {
		completeLinuxPortalDisconnect(disconnectAction)
	}()
	linuxPortalMu.Lock()
	defer linuxPortalMu.Unlock()
	if !linuxClipboardPortal.initialized {
		return errLinuxPortalClipboardInactive
	}
	payload := []byte(text)
	err := setLinuxPortalSelectionLocked(
		ClipboardTypeText,
		[]string{portalMimeTextUTF8, portalMimeTextPlain},
		map[string][]byte{
			portalMimeTextUTF8:  payload,
			portalMimeTextPlain: payload,
		},
	)
	if err != nil {
		disconnectAction = maybeDetachPortalOnCallErrorLocked(err, "set selection failed")
	}
	return err
}

func portalWriteFilePaths(filePaths []string) error {
	payload, err := buildPortalURIListPayload(filePaths)
	if err != nil {
		return err
	}
	var disconnectAction linuxPortalDisconnectAction
	defer func() {
		completeLinuxPortalDisconnect(disconnectAction)
	}()
	linuxPortalMu.Lock()
	defer linuxPortalMu.Unlock()
	if !linuxClipboardPortal.initialized {
		return errLinuxPortalClipboardInactive
	}
	err = setLinuxPortalSelectionLocked(
		ClipboardTypeFile,
		[]string{portalMimeURIList},
		map[string][]byte{portalMimeURIList: payload},
	)
	if err != nil {
		disconnectAction = maybeDetachPortalOnCallErrorLocked(err, "set selection failed")
	}
	return err
}

func portalWriteImageBytes(pngData []byte) error {
	var disconnectAction linuxPortalDisconnectAction
	defer func() {
		completeLinuxPortalDisconnect(disconnectAction)
	}()
	linuxPortalMu.Lock()
	defer linuxPortalMu.Unlock()
	if !linuxClipboardPortal.initialized {
		return errLinuxPortalClipboardInactive
	}
	err := setLinuxPortalSelectionLocked(
		ClipboardTypeImage,
		[]string{portalMimePNG},
		map[string][]byte{portalMimePNG: pngData},
	)
	if err != nil {
		disconnectAction = maybeDetachPortalOnCallErrorLocked(err, "set selection failed")
	}
	return err
}

func portalIsChanged() bool {
	var disconnectAction linuxPortalDisconnectAction
	defer func() {
		completeLinuxPortalDisconnect(disconnectAction)
	}()
	linuxPortalMu.Lock()
	defer linuxPortalMu.Unlock()
	if !linuxClipboardPortal.initialized {
		return false
	}
	_, disconnectAction = drainLinuxPortalClipboardSignalsLocked()
	changed := linuxClipboardPortal.pendingChange
	linuxClipboardPortal.pendingChange = false
	return changed
}

func portalIsSensitive() bool {
	var disconnectAction linuxPortalDisconnectAction
	defer func() {
		completeLinuxPortalDisconnect(disconnectAction)
	}()
	linuxPortalMu.Lock()
	defer linuxPortalMu.Unlock()
	if !linuxClipboardPortal.initialized {
		return false
	}
	_, disconnectAction = drainLinuxPortalClipboardSignalsLocked()
	if !linuxClipboardPortal.initialized || linuxClipboardPortal.ownsSelection {
		return false
	}
	return isLinuxSensitiveMimeTypes(linuxClipboardPortal.latest.mimeTypes)
}

func portalWatchSnapshot() string {
	linuxPortalMu.Lock()
	defer linuxPortalMu.Unlock()
	if linuxClipboardPortal.initialized {
		return fmt.Sprintf("backend=portal type=%s mimes=%s", linuxClipboardPortal.latest.contentType, strings.Join(linuxClipboardPortal.latest.mimeTypes, ","))
	}
	switch linuxClipboardPortal.authState {
	case linuxPortalAuthReconnecting:
		return "backend=portal reconnecting"
	case linuxPortalAuthNeedsReconnect:
		if linuxClipboardPortal.openErr != nil {
			return fmt.Sprintf("backend=portal disconnected error=%s", diagnostic.ErrorKind(linuxClipboardPortal.openErr))
		}
		return "backend=portal disconnected"
	default:
		if linuxClipboardPortal.openErr != nil {
			return fmt.Sprintf("backend=portal error=%s", diagnostic.ErrorKind(linuxClipboardPortal.openErr))
		}
		return "backend=portal pending authorization"
	}
}

// openLinuxPortalClipboard publishes the session only after the user has granted access.
func openLinuxPortalClipboard() {
	session, err := connectLinuxPortalSessionFn()
	if err != nil {
		linuxPortalMu.Lock()
		linuxClipboardPortal.openErr = err
		linuxClipboardPortal.authState = linuxPortalAuthDisabled
		linuxPortalMu.Unlock()
		util.GetLogger().Warn(util.NewTraceContext(), fmt.Sprintf("%s unavailable: %s", portalClipboardUnsupportedLogPrefix, err.Error()))
		return
	}

	generation := activateLinuxPortalSession(session)
	if generation == 0 {
		return
	}
	util.GetLogger().Info(util.NewTraceContext(), fmt.Sprintf("clipboard: Linux portal backend active session=%s", diagnostic.PathKind(string(session.sessionPath))))
	startLinuxPortalSessionMonitor(generation, session)
}

// portalCheckAfterWake nudges any pending unlock waiter and checks whether an active
// session survived suspend/resume. Users who never authorized or declined re-authorization
// are left untouched.
func portalCheckAfterWake() {
	linuxPortalMu.Lock()
	state := linuxClipboardPortal.authState
	authorizedOnce := linuxClipboardPortal.authorizedOnce
	generation := linuxClipboardPortal.generation
	conn := linuxClipboardPortal.conn
	sessionPath := linuxClipboardPortal.sessionPath
	shouldReconnect := false
	if authorizedOnce && state == linuxPortalAuthNeedsReconnect {
		linuxClipboardPortal.authState = linuxPortalAuthReconnecting
		shouldReconnect = true
	}
	linuxPortalMu.Unlock()

	if !authorizedOnce || state == linuxPortalAuthDisabled {
		return
	}

	switch state {
	case linuxPortalAuthReconnecting:
		select {
		case linuxPortalWakeCh <- struct{}{}:
		default:
		}
	case linuxPortalAuthNeedsReconnect:
		if shouldReconnect {
			util.GetLogger().Info(util.NewTraceContext(), "clipboard: retrying Linux portal re-authorization after wake")
			go reconnectLinuxPortalClipboard()
		}
	case linuxPortalAuthActive:
		if sessionPath != "" {
			go func() {
				if !isLinuxPortalSessionAliveFn(conn, sessionPath) {
					handleLinuxPortalDisconnected(generation, "session absent after wake")
				}
			}()
		}
	}
}

// activateLinuxPortalSession publishes a newly authorized session and records that
// the user has granted portal clipboard access during this Wox run.
func activateLinuxPortalSession(session linuxPortalClipboard) uint64 {
	generation := atomic.AddUint64(&linuxPortalGeneration, 1)
	session.generation = generation
	session.initialized = true
	session.authorizedOnce = true
	session.authState = linuxPortalAuthActive
	session.openErr = nil

	linuxPortalMu.Lock()
	// The user may have enabled the extension while the portal prompt was open.
	if shellClipboardActive.Load() {
		linuxPortalMu.Unlock()
		if session.conn != nil {
			_ = session.conn.Close()
		}
		return 0
	}
	linuxClipboardPortal = session
	linuxPortalMu.Unlock()
	return generation
}

// startLinuxPortalSessionMonitor watches session teardown signals even when no clipboard
// history watcher is polling portalIsChanged.
func startLinuxPortalSessionMonitor(generation uint64, session linuxPortalClipboard) {
	if session.lifecycleSignals == nil && session.conn == nil {
		return
	}
	var connDone <-chan struct{}
	if session.conn != nil {
		connDone = session.conn.Context().Done()
	}
	go monitorLinuxPortalSession(generation, session.sessionPath, session.lifecycleSignals, connDone)
}

func monitorLinuxPortalSession(generation uint64, sessionPath dbus.ObjectPath, lifecycleSignals <-chan *dbus.Signal, connDone <-chan struct{}) {
	for {
		select {
		case signal, open := <-lifecycleSignals:
			if !open {
				handleLinuxPortalDisconnected(generation, "dbus signal channel closed")
				return
			}
			if reason, disconnected := linuxPortalDisconnectSignalReason(signal, sessionPath); disconnected {
				handleLinuxPortalDisconnected(generation, reason)
				return
			}
		case <-connDone:
			handleLinuxPortalDisconnected(generation, "dbus connection closed")
			return
		}
	}
}

func handleLinuxPortalDisconnected(generation uint64, reason string) {
	linuxPortalMu.Lock()
	action := detachLinuxPortalSessionLocked(generation, reason)
	linuxPortalMu.Unlock()
	completeLinuxPortalDisconnect(action)
}

// detachLinuxPortalSessionLocked invalidates the active session when generation matches.
// Callers must invoke completeLinuxPortalDisconnect after releasing linuxPortalMu.
func detachLinuxPortalSessionLocked(generation uint64, reason string) linuxPortalDisconnectAction {
	if !linuxClipboardPortal.initialized || linuxClipboardPortal.generation != generation {
		return linuxPortalDisconnectAction{}
	}

	oldConn := linuxClipboardPortal.conn
	shouldReconnect := linuxClipboardPortal.authorizedOnce && linuxClipboardPortal.authState == linuxPortalAuthActive

	linuxClipboardPortal.conn = nil
	linuxClipboardPortal.sessionPath = ""
	linuxClipboardPortal.signals = nil
	linuxClipboardPortal.lifecycleSignals = nil
	linuxClipboardPortal.latest = portalClipboardOffer{}
	linuxClipboardPortal.writePayloads = nil
	linuxClipboardPortal.ownsSelection = false
	linuxClipboardPortal.pendingChange = false
	linuxClipboardPortal.initialized = false
	linuxClipboardPortal.openErr = errLinuxPortalClipboardInactive
	if shouldReconnect {
		linuxClipboardPortal.authState = linuxPortalAuthReconnecting
		util.GetLogger().Info(util.NewTraceContext(), fmt.Sprintf("clipboard: Linux portal session disconnected (%s), scheduling re-authorization", reason))
	} else {
		if linuxClipboardPortal.authState == linuxPortalAuthActive {
			linuxClipboardPortal.authState = linuxPortalAuthDisabled
		}
		util.GetLogger().Info(util.NewTraceContext(), fmt.Sprintf("clipboard: Linux portal session disconnected (%s)", reason))
	}
	return linuxPortalDisconnectAction{oldConn: oldConn, shouldReconnect: shouldReconnect}
}

func completeLinuxPortalDisconnect(action linuxPortalDisconnectAction) {
	if action.oldConn != nil {
		_ = action.oldConn.Close()
	}
	if action.shouldReconnect {
		go reconnectLinuxPortalClipboard()
	}
}

// reconnectLinuxPortalClipboard waits until the desktop is unlocked, then opens a fresh
// portal session so GNOME prompts the user to re-authorize clipboard access.
func reconnectLinuxPortalClipboard() {
	if portalReconnectSettleDelay > 0 {
		time.Sleep(portalReconnectSettleDelay)
	}

	transientAttempts := 0
	for {
		if shellClipboardActive.Load() {
			return
		}
		if isLinuxScreenLockedFn() {
			util.GetLogger().Info(util.NewTraceContext(), "clipboard: Linux portal waiting for screen unlock before re-authorization")
			if !waitLinuxScreenUnlockFn() {
				markLinuxPortalNeedsReconnect(errors.New("clipboard: screen unlock watcher stopped"))
				return
			}
		}

		// The extension may have taken over while the desktop was locked.
		if shellClipboardActive.Load() {
			return
		}
		session, err := connectLinuxPortalSessionFn()
		if err == nil {
			generation := activateLinuxPortalSession(session)
			if generation == 0 {
				return
			}
			util.GetLogger().Info(util.NewTraceContext(), fmt.Sprintf("clipboard: Linux portal backend re-authorized session=%s", diagnostic.PathKind(string(session.sessionPath))))
			startLinuxPortalSessionMonitor(generation, session)
			return
		}

		// If the screen locked while the authorization dialog was open or starting,
		// wait for the next unlock instead of treating it as a user cancellation.
		if isLinuxScreenLockedFn() {
			util.GetLogger().Info(util.NewTraceContext(), fmt.Sprintf("clipboard: Linux portal re-authorization deferred while screen is locked: %s", diagnostic.ErrorKind(err)))
			continue
		}

		if errors.Is(err, errLinuxPortalAuthDeclined) {
			markLinuxPortalDisabled(err)
			util.GetLogger().Info(util.NewTraceContext(), fmt.Sprintf("clipboard: Linux portal re-authorization declined: %s", err.Error()))
			return
		}

		transientAttempts++
		util.GetLogger().Warn(util.NewTraceContext(), fmt.Sprintf("clipboard: Linux portal re-authorization attempt %d/%d failed: %s", transientAttempts, portalReconnectMaxTransientAttempts, err.Error()))
		if transientAttempts >= portalReconnectMaxTransientAttempts {
			markLinuxPortalNeedsReconnect(err)
			return
		}

		backoff := portalReconnectRetryBaseDelay << (transientAttempts - 1)
		if backoff > 0 {
			timer := time.NewTimer(backoff)
			select {
			case <-timer.C:
			case <-linuxPortalWakeCh:
				timer.Stop()
			}
		}
	}
}

func markLinuxPortalDisabled(err error) {
	linuxPortalMu.Lock()
	linuxClipboardPortal.openErr = err
	linuxClipboardPortal.authState = linuxPortalAuthDisabled
	linuxPortalMu.Unlock()
}

func markLinuxPortalNeedsReconnect(err error) {
	linuxPortalMu.Lock()
	linuxClipboardPortal.openErr = err
	if linuxClipboardPortal.authorizedOnce && linuxClipboardPortal.authState != linuxPortalAuthDisabled {
		linuxClipboardPortal.authState = linuxPortalAuthNeedsReconnect
	}
	linuxPortalMu.Unlock()
}

// connectLinuxPortalClipboard opens a clipboard-only session and installs the signal
// matches before Start, since the initial clipboard offer can arrive during Start.
func connectLinuxPortalClipboard() (linuxPortalClipboard, error) {
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		return linuxPortalClipboard{}, fmt.Errorf("clipboard: failed to connect to session bus: %w", err)
	}
	var sessionPath dbus.ObjectPath
	connected := false
	defer func() {
		if !connected {
			closeLinuxPortalSession(conn, sessionPath)
			_ = conn.Close()
		}
	}()
	if !conn.SupportsUnixFDs() {
		return linuxPortalClipboard{}, errors.New("clipboard: session bus does not support UnixFD transfer")
	}
	if err := verifyLinuxPortalClipboardVersion(conn); err != nil {
		return linuxPortalClipboard{}, err
	}

	signals := make(chan *dbus.Signal, 32)
	lifecycleSignals := make(chan *dbus.Signal, 64)
	conn.Signal(signals)
	conn.Signal(lifecycleSignals)
	if err := conn.AddMatchSignal(dbus.WithMatchInterface(portalClipboardIFace)); err != nil {
		return linuxPortalClipboard{}, fmt.Errorf("clipboard: failed to subscribe to portal clipboard signals: %w", err)
	}
	if err := conn.AddMatchSignal(
		dbus.WithMatchInterface(portalSessionIFace),
		dbus.WithMatchMember("Closed"),
	); err != nil {
		return linuxPortalClipboard{}, fmt.Errorf("clipboard: failed to subscribe to portal session close signals: %w", err)
	}
	if err := conn.AddMatchSignal(
		dbus.WithMatchSender(dbusIFace),
		dbus.WithMatchInterface(dbusIFace),
		dbus.WithMatchMember("NameOwnerChanged"),
		dbus.WithMatchArg(0, portalBusName),
	); err != nil {
		return linuxPortalClipboard{}, fmt.Errorf("clipboard: failed to subscribe to portal owner signals: %w", err)
	}

	sessionPath, err = createLinuxPortalClipboardSession(conn)
	if err != nil {
		return linuxPortalClipboard{}, err
	}
	if err := requestLinuxPortalClipboard(conn, sessionPath); err != nil {
		return linuxPortalClipboard{}, err
	}
	clipboardEnabled, err := startLinuxPortalClipboardSession(conn, sessionPath)
	if err != nil {
		return linuxPortalClipboard{}, err
	}
	if !clipboardEnabled {
		return linuxPortalClipboard{}, fmt.Errorf("%w: portal session did not enable clipboard access", errLinuxPortalAuthDeclined)
	}

	connected = true
	return linuxPortalClipboard{
		conn:             conn,
		sessionPath:      sessionPath,
		signals:          signals,
		lifecycleSignals: lifecycleSignals,
		initialized:      true,
	}, nil
}

func verifyLinuxPortalClipboardVersion(conn *dbus.Conn) error {
	portalObject := conn.Object(portalBusName, portalObjectPath)
	versionVariant, err := portalObject.GetProperty(portalClipboardIFace + ".version")
	if err != nil {
		return fmt.Errorf("clipboard: portal clipboard interface is not available: %w", err)
	}
	version, ok := versionVariant.Value().(uint32)
	if !ok || version == 0 {
		return errors.New("clipboard: portal clipboard interface returned an invalid version")
	}
	return nil
}

func createLinuxPortalClipboardSession(conn *dbus.Conn) (dbus.ObjectPath, error) {
	handleToken := nextLinuxPortalToken("clipboard_create")
	sessionToken := nextLinuxPortalToken("clipboard_session")
	options := map[string]dbus.Variant{
		"handle_token":         dbus.MakeVariant(handleToken),
		"session_handle_token": dbus.MakeVariant(sessionToken),
	}

	ctx, cancel := context.WithTimeout(conn.Context(), portalClipboardRequestTimeout)
	defer cancel()
	responseCode, results, err := callLinuxPortalRequest(ctx, conn, handleToken, func() (dbus.ObjectPath, error) {
		var requestHandle dbus.ObjectPath
		call := conn.Object(portalBusName, portalObjectPath).Call(
			portalRemoteDesktopIFace+".CreateSession",
			0,
			options,
		)
		if call.Err != nil {
			return "", fmt.Errorf("clipboard: failed to create portal remote desktop session: %w", call.Err)
		}
		if err := call.Store(&requestHandle); err != nil {
			return "", fmt.Errorf("clipboard: failed to decode portal session request handle: %w", err)
		}
		return requestHandle, nil
	})
	if err != nil {
		return "", fmt.Errorf("clipboard: failed waiting for portal create session response: %w", err)
	}
	if responseCode != 0 {
		return "", fmt.Errorf("clipboard: portal session request failed with response code %d", responseCode)
	}
	return parseLinuxPortalSessionHandle(results)
}

func requestLinuxPortalClipboard(conn *dbus.Conn, sessionPath dbus.ObjectPath) error {
	call := conn.Object(portalBusName, portalObjectPath).Call(
		portalClipboardIFace+".RequestClipboard",
		0,
		sessionPath,
		map[string]dbus.Variant{},
	)
	if call.Err != nil {
		return fmt.Errorf("clipboard: failed to request portal clipboard access: %w", call.Err)
	}
	return nil
}

func startLinuxPortalClipboardSession(conn *dbus.Conn, sessionPath dbus.ObjectPath) (bool, error) {
	handleToken := nextLinuxPortalToken("clipboard_start")
	options := map[string]dbus.Variant{
		"handle_token": dbus.MakeVariant(handleToken),
	}

	// Start waits for a user decision; closing the connection cancels the request.
	responseCode, results, err := callLinuxPortalRequest(conn.Context(), conn, handleToken, func() (dbus.ObjectPath, error) {
		var requestHandle dbus.ObjectPath
		call := conn.Object(portalBusName, portalObjectPath).Call(
			portalRemoteDesktopIFace+".Start",
			0,
			sessionPath,
			"",
			options,
		)
		if call.Err != nil {
			return "", fmt.Errorf("clipboard: failed to start portal clipboard session: %w", call.Err)
		}
		if err := call.Store(&requestHandle); err != nil {
			return "", fmt.Errorf("clipboard: failed to decode portal start request handle: %w", err)
		}
		return requestHandle, nil
	})
	if err != nil {
		return false, fmt.Errorf("clipboard: failed waiting for portal start response: %w", err)
	}
	if responseCode != 0 {
		return false, fmt.Errorf("%w: portal start request failed with response code %d", errLinuxPortalAuthDeclined, responseCode)
	}

	clipboardEnabledVariant, ok := results["clipboard_enabled"]
	if !ok {
		return false, nil
	}
	clipboardEnabled, ok := clipboardEnabledVariant.Value().(bool)
	return ok && clipboardEnabled, nil
}

func callLinuxPortalRequest(ctx context.Context, conn *dbus.Conn, handleToken string, invoke func() (dbus.ObjectPath, error)) (uint32, map[string]dbus.Variant, error) {
	expectedHandle, err := linuxPortalExpectedRequestPath(conn, handleToken)
	if err != nil {
		return 0, nil, err
	}

	signals := make(chan *dbus.Signal, 1)
	conn.Signal(signals)
	defer conn.RemoveSignal(signals)

	matchOptions := []dbus.MatchOption{
		dbus.WithMatchObjectPath(expectedHandle),
		dbus.WithMatchInterface(portalRequestIFace),
		dbus.WithMatchMember("Response"),
	}
	if err := conn.AddMatchSignal(matchOptions...); err != nil {
		return 0, nil, fmt.Errorf("clipboard: failed to subscribe to portal request response: %w", err)
	}
	defer func() {
		_ = conn.RemoveMatchSignal(matchOptions...)
	}()

	actualHandle, err := invoke()
	if err != nil {
		return 0, nil, err
	}
	if actualHandle != "" && actualHandle != expectedHandle {
		util.GetLogger().Warn(util.NewTraceContext(), fmt.Sprintf(
			"clipboard: portal returned non-standard request handle expected=%s actual=%s",
			expectedHandle,
			actualHandle,
		))
	}

	for {
		select {
		case signal, open := <-signals:
			if !open {
				return 0, nil, dbus.ErrClosed
			}
			if signal == nil || signal.Name != portalRequestResponseSignal || len(signal.Body) != 2 {
				continue
			}

			responseCode, ok := signal.Body[0].(uint32)
			if !ok {
				return 0, nil, errors.New("clipboard: portal request response had an invalid response code")
			}

			results, ok := signal.Body[1].(map[string]dbus.Variant)
			if !ok {
				return 0, nil, errors.New("clipboard: portal request response had invalid result payload")
			}

			return responseCode, results, nil
		case <-ctx.Done():
			return 0, nil, ctx.Err()
		}
	}
}

func linuxPortalExpectedRequestPath(conn *dbus.Conn, handleToken string) (dbus.ObjectPath, error) {
	names := conn.Names()
	if len(names) == 0 || names[0] == "" {
		return "", errors.New("clipboard: failed to get portal D-Bus unique name")
	}
	sender := strings.TrimPrefix(names[0], ":")
	sender = strings.ReplaceAll(sender, ".", "_")
	return dbus.ObjectPath("/org/freedesktop/portal/desktop/request/" + sender + "/" + handleToken), nil
}

func parseLinuxPortalSessionHandle(results map[string]dbus.Variant) (dbus.ObjectPath, error) {
	sessionHandleVariant, ok := results["session_handle"]
	if !ok {
		return "", errors.New("clipboard: portal response did not include a session handle")
	}

	sessionHandle, ok := sessionHandleVariant.Value().(string)
	if !ok {
		return "", errors.New("clipboard: portal response returned an invalid session handle type")
	}
	if sessionHandle == "" {
		return "", errors.New("clipboard: portal response returned an empty session handle")
	}
	return dbus.ObjectPath(sessionHandle), nil
}

func closeLinuxPortalSession(conn *dbus.Conn, sessionPath dbus.ObjectPath) {
	if conn == nil || sessionPath == "" {
		return
	}
	_ = conn.Object(portalBusName, sessionPath).Call(portalSessionIFace+".Close", 0).Err
}

func drainLinuxPortalClipboardSignalsLocked() (bool, linuxPortalDisconnectAction) {
	changed := false
	for {
		select {
		case signal, open := <-linuxClipboardPortal.signals:
			if !open {
				return changed, detachLinuxPortalSessionLocked(linuxClipboardPortal.generation, "dbus signal channel closed")
			}
			if signal == nil {
				continue
			}
			if reason, disconnected := linuxPortalDisconnectSignalReason(signal, linuxClipboardPortal.sessionPath); disconnected {
				return changed, detachLinuxPortalSessionLocked(linuxClipboardPortal.generation, reason)
			}
			switch signal.Name {
			case portalSelectionOwnerChangedSignal:
				if handleLinuxPortalSelectionOwnerChangedLocked(signal) {
					changed = true
					linuxClipboardPortal.pendingChange = true
				}
			case portalSelectionTransferSignal:
				if action := handleLinuxPortalSelectionTransferLocked(signal); !linuxClipboardPortal.initialized {
					return changed, action
				}
			}
		default:
			if linuxClipboardPortal.latest.contentType == "" {
				logLinuxPortalNoDataLocked(noDataErr)
			}
			return changed, linuxPortalDisconnectAction{}
		}
	}
}

func handleLinuxPortalSelectionOwnerChangedLocked(signal *dbus.Signal) bool {
	if len(signal.Body) != 2 {
		return false
	}
	sessionPath, ok := signal.Body[0].(dbus.ObjectPath)
	if !ok || sessionPath != linuxClipboardPortal.sessionPath {
		return false
	}

	options, ok := signal.Body[1].(map[string]dbus.Variant)
	if !ok {
		return false
	}
	mimeTypes := portalVariantStringSlice(options["mime_types"])
	if sessionIsOwnerVariant, ok := options["session_is_owner"]; ok {
		if sessionIsOwner, valid := sessionIsOwnerVariant.Value().(bool); valid && sessionIsOwner {
			linuxClipboardPortal.ownsSelection = true
			// An earlier external offer may still be queued when SetSelection returns.
			// Restore our advertised formats when its ownership notification arrives.
			contentType := portalMimeTypesContentType(mimeTypes)
			linuxClipboardPortal.latest = portalClipboardOffer{
				contentType: contentType,
				mimeTypes:   mimeTypes,
			}
			return false
		}
	}
	linuxClipboardPortal.ownsSelection = false
	contentType := portalMimeTypesContentType(mimeTypes)
	// The owner change identifies the new offer. Successive images or file
	// lists can advertise identical formats, and history deduplicates by content.
	linuxClipboardPortal.latest = portalClipboardOffer{contentType: contentType, mimeTypes: mimeTypes}
	util.GetLogger().Info(util.NewTraceContext(), fmt.Sprintf(
		"clipboard: Linux portal owner changed type=%s mimes=%s",
		contentType,
		strings.Join(mimeTypes, ","),
	))
	return contentType != ""
}

func handleLinuxPortalSelectionTransferLocked(signal *dbus.Signal) linuxPortalDisconnectAction {
	if len(signal.Body) != 3 {
		return linuxPortalDisconnectAction{}
	}
	sessionPath, ok := signal.Body[0].(dbus.ObjectPath)
	if !ok || sessionPath != linuxClipboardPortal.sessionPath {
		return linuxPortalDisconnectAction{}
	}
	mimeType, ok := signal.Body[1].(string)
	if !ok {
		return linuxPortalDisconnectAction{}
	}
	serial, ok := signal.Body[2].(uint32)
	if !ok {
		return linuxPortalDisconnectAction{}
	}
	payload, ok := linuxClipboardPortal.writePayloads[mimeType]
	if !ok {
		finishLinuxPortalSelectionWriteLocked(serial, false)
		return linuxPortalDisconnectAction{}
	}

	fd, err := createLinuxPortalSelectionWriteFDLocked(serial)
	if err != nil {
		util.GetLogger().Warn(util.NewTraceContext(), err.Error())
		action := maybeDetachPortalOnCallErrorLocked(err, "selection write failed")
		if !linuxClipboardPortal.initialized {
			return action
		}
		finishLinuxPortalSelectionWriteLocked(serial, false)
		return linuxPortalDisconnectAction{}
	}

	file := os.NewFile(uintptr(fd), "portal-clipboard-write")
	if file == nil {
		finishLinuxPortalSelectionWriteLocked(serial, false)
		return linuxPortalDisconnectAction{}
	}
	written, writeErr := file.Write(payload)
	closeErr := file.Close()
	success := writeErr == nil && closeErr == nil && written == len(payload)
	if !success {
		util.GetLogger().Warn(util.NewTraceContext(), fmt.Sprintf(
			"clipboard: failed to write portal selection mime=%s bytes=%d written=%d writeErr=%v closeErr=%v",
			mimeType,
			len(payload),
			written,
			writeErr,
			closeErr,
		))
	}
	finishLinuxPortalSelectionWriteLocked(serial, success)
	return linuxPortalDisconnectAction{}
}

// setLinuxPortalSelectionLocked advertises MIME types and stores the bytes served later by SelectionTransfer.
func setLinuxPortalSelectionLocked(contentType Type, mimeTypes []string, mimePayloads map[string][]byte) error {
	payloads := make(map[string][]byte, len(mimePayloads))
	for _, mimeType := range mimeTypes {
		payload, ok := mimePayloads[mimeType]
		if !ok {
			return fmt.Errorf("clipboard: missing portal payload for %s", mimeType)
		}
		payloads[mimeType] = append([]byte(nil), payload...)
	}

	previousPayloads := linuxClipboardPortal.writePayloads
	previousLatest := linuxClipboardPortal.latest
	linuxClipboardPortal.writePayloads = payloads

	options := map[string]dbus.Variant{
		"mime_types": dbus.MakeVariant(append([]string(nil), mimeTypes...)),
	}
	call := linuxClipboardPortal.conn.Object(portalBusName, portalObjectPath).Call(
		portalClipboardIFace+".SetSelection",
		0,
		linuxClipboardPortal.sessionPath,
		options,
	)
	if call.Err != nil {
		linuxClipboardPortal.writePayloads = previousPayloads
		linuxClipboardPortal.latest = previousLatest
		return fmt.Errorf("clipboard: failed to set portal selection: %w", call.Err)
	}

	linuxClipboardPortal.latest = portalClipboardOffer{
		contentType: contentType,
		mimeTypes:   append([]string(nil), mimeTypes...),
	}
	linuxClipboardPortal.ownsSelection = true
	return nil
}

func createLinuxPortalSelectionWriteFDLocked(serial uint32) (int, error) {
	var fd dbus.UnixFD
	call := linuxClipboardPortal.conn.Object(portalBusName, portalObjectPath).Call(
		portalClipboardIFace+".SelectionWrite",
		0,
		linuxClipboardPortal.sessionPath,
		serial,
	)
	if call.Err != nil {
		return 0, fmt.Errorf("clipboard: failed to open portal selection write fd: %w", call.Err)
	}
	if err := call.Store(&fd); err != nil {
		return 0, fmt.Errorf("clipboard: failed to decode portal selection write fd: %w", err)
	}
	return int(fd), nil
}

// finishLinuxPortalSelectionWriteLocked tells the portal whether serving a requested selection succeeded.
func finishLinuxPortalSelectionWriteLocked(serial uint32, success bool) {
	_ = linuxClipboardPortal.conn.Object(portalBusName, portalObjectPath).Call(
		portalClipboardIFace+".SelectionWriteDone",
		0,
		linuxClipboardPortal.sessionPath,
		serial,
		success,
	).Err
}

// readLinuxPortalSelectionLocked reads owned bytes locally because GNOME rejects SelectionRead for the session's own selection.
func readLinuxPortalSelectionLocked(mimeType string) ([]byte, error) {
	if linuxClipboardPortal.ownsSelection {
		data := linuxClipboardPortal.writePayloads[mimeType]
		if len(data) == 0 {
			return nil, noDataErr
		}
		// Readers and deferred image decoding must not share mutable provider storage.
		return bytes.Clone(data), nil
	}

	var fd dbus.UnixFD
	call := linuxClipboardPortal.conn.Object(portalBusName, portalObjectPath).Call(
		portalClipboardIFace+".SelectionRead",
		0,
		linuxClipboardPortal.sessionPath,
		mimeType,
	)
	if call.Err != nil {
		return nil, fmt.Errorf("clipboard: failed to read portal selection %s: %w", mimeType, call.Err)
	}
	if err := call.Store(&fd); err != nil {
		return nil, fmt.Errorf("clipboard: failed to decode portal selection fd: %w", err)
	}

	file := os.NewFile(uintptr(fd), "portal-clipboard-read")
	if file == nil {
		return nil, errors.New("clipboard: failed to create file from portal selection fd")
	}
	defer file.Close()

	data, err := io.ReadAll(file)
	if err != nil {
		return nil, fmt.Errorf("clipboard: failed to read portal selection fd: %w", err)
	}
	if len(data) == 0 {
		return nil, noDataErr
	}
	return data, nil
}

func logLinuxPortalNoDataLocked(err error) {
	now := time.Now()
	if !linuxClipboardPortal.lastNoData.IsZero() && now.Sub(linuxClipboardPortal.lastNoData) < linuxClipboardNoDataLogInterval {
		return
	}
	linuxClipboardPortal.lastNoData = now
	util.GetLogger().Info(util.NewTraceContext(), fmt.Sprintf("clipboard: Linux portal watcher sees no readable clipboard content: %v", err))
}

func portalVariantStringSlice(value dbus.Variant) []string {
	switch typed := value.Value().(type) {
	case []string:
		return typed
	case []interface{}:
		result := make([]string, 0, len(typed))
		for _, item := range typed {
			if text, ok := item.(string); ok {
				result = append(result, text)
			}
		}
		return result
	default:
		return nil
	}
}

func nextLinuxPortalToken(prefix string) string {
	return fmt.Sprintf("wox_%s_%d", prefix, atomic.AddUint64(&linuxPortalCounter, 1))
}

func linuxPortalDisconnectSignalReason(signal *dbus.Signal, sessionPath dbus.ObjectPath) (string, bool) {
	if signal == nil {
		return "", false
	}
	switch signal.Name {
	case portalSessionClosedSignal:
		if signal.Path == sessionPath {
			return "session closed", true
		}
	case dbusNameOwnerChangedSignal:
		if len(signal.Body) == 3 {
			name, okName := signal.Body[0].(string)
			oldOwner, okOld := signal.Body[1].(string)
			newOwner, okNew := signal.Body[2].(string)
			if okName && okOld && okNew && name == portalBusName && oldOwner != "" && oldOwner != newOwner {
				return "portal owner changed", true
			}
		}
	}
	return "", false
}

func maybeDetachPortalOnCallErrorLocked(err error, reason string) linuxPortalDisconnectAction {
	if isLinuxPortalSessionLostError(err) {
		return detachLinuxPortalSessionLocked(linuxClipboardPortal.generation, reason)
	}
	var dbusErr dbus.Error
	if errors.As(err, &dbusErr) && linuxClipboardPortal.conn != nil && !isLinuxPortalSessionAliveFn(linuxClipboardPortal.conn, linuxClipboardPortal.sessionPath) {
		return detachLinuxPortalSessionLocked(linuxClipboardPortal.generation, reason)
	}
	return linuxPortalDisconnectAction{}
}

// isLinuxPortalSessionLostError identifies D-Bus errors that mean the portal session itself
// is gone rather than a transient per-transfer or missing-MIME failure.
func isLinuxPortalSessionLostError(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, dbus.ErrClosed) {
		return true
	}
	var dbusErr dbus.Error
	if !errors.As(err, &dbusErr) {
		return false
	}
	switch dbusErr.Name {
	case "org.freedesktop.DBus.Error.UnknownObject",
		"org.freedesktop.DBus.Error.ServiceUnknown",
		"org.freedesktop.DBus.Error.NameHasNoOwner",
		"org.freedesktop.DBus.Error.Disconnected":
		return true
	case "org.freedesktop.DBus.Error.InvalidArgs",
		"org.freedesktop.DBus.Error.Failed",
		"org.freedesktop.portal.Error.InvalidArgument",
		"org.freedesktop.portal.Error.NotAllowed":
		msg := strings.ToLower(dbusErr.Error())
		return strings.Contains(msg, "session") || strings.Contains(msg, "clipboard not enabled")
	default:
		return false
	}
}

// isLinuxPortalSessionAlive probes whether xdg-desktop-portal still exports sessionPath.
func isLinuxPortalSessionAlive(conn *dbus.Conn, sessionPath dbus.ObjectPath) bool {
	if conn == nil || sessionPath == "" || conn.Context().Err() != nil {
		return false
	}
	ctx, cancel := context.WithTimeout(conn.Context(), portalClipboardProbeTimeout)
	defer cancel()
	call := conn.Object(portalBusName, sessionPath).CallWithContext(
		ctx,
		"org.freedesktop.DBus.Properties.GetAll",
		0,
		portalSessionIFace,
	)
	if call.Err == nil {
		return true
	}
	return !isLinuxPortalSessionLostError(call.Err)
}

func isLinuxScreenLocked() bool {
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		return false
	}
	defer conn.Close()
	locked, available := queryLinuxScreenLocked(conn)
	return available && locked
}

// waitLinuxScreenUnlock blocks until GNOME/freedesktop ScreenSaver reports the session
// unlocked, returning false if the session D-Bus connection closes first.
func waitLinuxScreenUnlock() bool {
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		return false
	}
	defer conn.Close()

	signals := make(chan *dbus.Signal, 8)
	conn.Signal(signals)
	_ = conn.AddMatchSignal(
		dbus.WithMatchInterface(gnomeScreenSaverIFace),
		dbus.WithMatchMember("ActiveChanged"),
	)
	_ = conn.AddMatchSignal(
		dbus.WithMatchInterface(freedesktopScreenSaverIFace),
		dbus.WithMatchMember("ActiveChanged"),
	)

	locked, available := queryLinuxScreenLocked(conn)
	if !available || !locked {
		return true
	}

	for {
		select {
		case signal, open := <-signals:
			if !open {
				return false
			}
			if isScreenSaverUnlockedSignal(signal) {
				if stillLocked, avail := queryLinuxScreenLocked(conn); !avail || !stillLocked {
					if portalReconnectUnlockDelay > 0 {
						time.Sleep(portalReconnectUnlockDelay)
					}
					return true
				}
			}
		case <-linuxPortalWakeCh:
			if stillLocked, avail := queryLinuxScreenLocked(conn); !avail || !stillLocked {
				if portalReconnectUnlockDelay > 0 {
					time.Sleep(portalReconnectUnlockDelay)
				}
				return true
			}
		case <-conn.Context().Done():
			return false
		}
	}
}

func queryLinuxScreenLocked(conn *dbus.Conn) (locked bool, available bool) {
	targets := []struct {
		busName string
		path    dbus.ObjectPath
		iface   string
	}{
		{gnomeScreenSaverBusName, gnomeScreenSaverObjectPath, gnomeScreenSaverIFace},
		{freedesktopScreenSaverBusName, freedesktopScreenSaverObjectPath, freedesktopScreenSaverIFace},
		{freedesktopScreenSaverBusName, freedesktopScreenSaverLegacyPath, freedesktopScreenSaverIFace},
	}
	for _, target := range targets {
		ctx, cancel := context.WithTimeout(conn.Context(), portalClipboardProbeTimeout)
		var active bool
		err := conn.Object(target.busName, target.path).CallWithContext(ctx, target.iface+".GetActive", 0).Store(&active)
		cancel()
		if err == nil {
			return active, true
		}
	}
	return false, false
}

func isScreenSaverUnlockedSignal(signal *dbus.Signal) bool {
	if signal == nil || len(signal.Body) != 1 {
		return false
	}
	if signal.Name != gnomeScreenSaverIFace+".ActiveChanged" &&
		signal.Name != freedesktopScreenSaverIFace+".ActiveChanged" {
		return false
	}
	active, ok := signal.Body[0].(bool)
	return ok && !active
}
