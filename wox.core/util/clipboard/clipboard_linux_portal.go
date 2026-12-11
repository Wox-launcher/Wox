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
	portalSelectionOwnerChangedSignal   = portalClipboardIFace + ".SelectionOwnerChanged"
	portalSelectionTransferSignal       = portalClipboardIFace + ".SelectionTransfer"
	portalClipboardRequestTimeout       = 30 * time.Second
	portalClipboardUnsupportedLogPrefix = "clipboard: Linux portal"
)

type linuxPortalClipboard struct {
	conn          *dbus.Conn
	sessionPath   dbus.ObjectPath
	signals       chan *dbus.Signal
	latest        portalClipboardOffer
	lastNoData    time.Time
	writePayloads map[string][]byte
	// ownsSelection gates local reads; payloads remain available for pending transfers after ownership changes.
	ownsSelection bool
	initialized   bool
	openErr       error
}

type portalClipboardOffer struct {
	contentType Type
	mimeTypes   []string
}

var (
	errLinuxPortalClipboardInactive = errors.New("clipboard: portal session is inactive")
	linuxPortalMu                   sync.Mutex
	linuxClipboardPortal            linuxPortalClipboard
	linuxPortalCounter              uint64
)

func portalReady() bool {
	linuxPortalMu.Lock()
	defer linuxPortalMu.Unlock()
	return linuxClipboardPortal.initialized
}

func portalReadContentType() Type {
	linuxPortalMu.Lock()
	defer linuxPortalMu.Unlock()
	if !linuxClipboardPortal.initialized {
		return ""
	}
	return linuxClipboardPortal.latest.contentType
}

func portalReadText() (string, error) {
	linuxPortalMu.Lock()
	defer linuxPortalMu.Unlock()
	if !linuxClipboardPortal.initialized {
		return "", errLinuxPortalClipboardInactive
	}
	mimeType := choosePortalMimeType(linuxClipboardPortal.latest.mimeTypes, portalMimeTextUTF8, portalMimeTextPlain)
	if mimeType == "" {
		return "", noDataErr
	}
	data, err := readLinuxPortalSelectionLocked(mimeType)
	if err != nil {
		return "", err
	}
	text := strings.TrimRight(string(data), "\x00")
	if text == "" {
		return "", noDataErr
	}
	return text, nil
}

func portalReadFilePaths() ([]string, error) {
	linuxPortalMu.Lock()
	defer linuxPortalMu.Unlock()
	if !linuxClipboardPortal.initialized {
		return nil, errLinuxPortalClipboardInactive
	}
	if !portalMimeTypesContain(linuxClipboardPortal.latest.mimeTypes, portalMimeURIList) {
		return nil, noDataErr
	}
	data, err := readLinuxPortalSelectionLocked(portalMimeURIList)
	if err != nil {
		return nil, err
	}
	paths := parsePortalURIList(string(data))
	if len(paths) == 0 {
		return nil, noDataErr
	}
	return paths, nil
}

func portalReadImageSnapshot() (*ImageSnapshot, error) {
	linuxPortalMu.Lock()
	defer linuxPortalMu.Unlock()
	if !linuxClipboardPortal.initialized {
		return nil, errLinuxPortalClipboardInactive
	}
	if !portalMimeTypesContain(linuxClipboardPortal.latest.mimeTypes, portalMimePNG) {
		return nil, noDataErr
	}
	data, err := readLinuxPortalSelectionLocked(portalMimePNG)
	if err != nil {
		return nil, err
	}
	return encodedImageSnapshot(data)
}

func portalWriteText(text string) error {
	linuxPortalMu.Lock()
	defer linuxPortalMu.Unlock()
	if !linuxClipboardPortal.initialized {
		return errLinuxPortalClipboardInactive
	}
	payload := []byte(text)
	return setLinuxPortalSelectionLocked(
		ClipboardTypeText,
		[]string{portalMimeTextUTF8, portalMimeTextPlain},
		map[string][]byte{
			portalMimeTextUTF8:  payload,
			portalMimeTextPlain: payload,
		},
	)
}

func portalWriteFilePaths(filePaths []string) error {
	payload, err := buildPortalURIListPayload(filePaths)
	if err != nil {
		return err
	}
	linuxPortalMu.Lock()
	defer linuxPortalMu.Unlock()
	if !linuxClipboardPortal.initialized {
		return errLinuxPortalClipboardInactive
	}
	return setLinuxPortalSelectionLocked(
		ClipboardTypeFile,
		[]string{portalMimeURIList},
		map[string][]byte{portalMimeURIList: payload},
	)
}

func portalWriteImageBytes(pngData []byte) error {
	linuxPortalMu.Lock()
	defer linuxPortalMu.Unlock()
	if !linuxClipboardPortal.initialized {
		return errLinuxPortalClipboardInactive
	}
	return setLinuxPortalSelectionLocked(
		ClipboardTypeImage,
		[]string{portalMimePNG},
		map[string][]byte{portalMimePNG: pngData},
	)
}

func portalIsChanged() bool {
	linuxPortalMu.Lock()
	defer linuxPortalMu.Unlock()
	if !linuxClipboardPortal.initialized {
		return false
	}
	return drainLinuxPortalClipboardSignalsLocked()
}

func portalWatchSnapshot() string {
	linuxPortalMu.Lock()
	defer linuxPortalMu.Unlock()
	if linuxClipboardPortal.openErr != nil {
		return fmt.Sprintf("backend=portal error=%s", diagnostic.ErrorKind(linuxClipboardPortal.openErr))
	}
	if !linuxClipboardPortal.initialized {
		return "backend=portal pending authorization"
	}
	return fmt.Sprintf("backend=portal type=%s mimes=%s", linuxClipboardPortal.latest.contentType, strings.Join(linuxClipboardPortal.latest.mimeTypes, ","))
}

// openLinuxPortalClipboard publishes the session only after the user has granted access.
func openLinuxPortalClipboard() {
	session, err := connectLinuxPortalClipboard()
	if err != nil {
		linuxPortalMu.Lock()
		linuxClipboardPortal.openErr = err
		linuxPortalMu.Unlock()
		util.GetLogger().Warn(util.NewTraceContext(), fmt.Sprintf("%s unavailable: %s", portalClipboardUnsupportedLogPrefix, err.Error()))
		return
	}

	linuxPortalMu.Lock()
	linuxClipboardPortal = session
	linuxPortalMu.Unlock()
	util.GetLogger().Info(util.NewTraceContext(), fmt.Sprintf("clipboard: Linux portal backend active session=%s", diagnostic.PathKind(string(session.sessionPath))))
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
	conn.Signal(signals)
	if err := conn.AddMatchSignal(dbus.WithMatchInterface(portalClipboardIFace)); err != nil {
		return linuxPortalClipboard{}, fmt.Errorf("clipboard: failed to subscribe to portal clipboard signals: %w", err)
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
		return linuxPortalClipboard{}, errors.New("clipboard: portal session did not enable clipboard access")
	}

	connected = true
	return linuxPortalClipboard{conn: conn, sessionPath: sessionPath, signals: signals, initialized: true}, nil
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
		return false, fmt.Errorf("clipboard: portal start request failed with response code %d", responseCode)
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

func drainLinuxPortalClipboardSignalsLocked() bool {
	changed := false
	for {
		select {
		case signal, open := <-linuxClipboardPortal.signals:
			if !open {
				return changed
			}
			if signal == nil {
				continue
			}
			switch signal.Name {
			case portalSelectionOwnerChangedSignal:
				if handleLinuxPortalSelectionOwnerChangedLocked(signal) {
					changed = true
				}
			case portalSelectionTransferSignal:
				handleLinuxPortalSelectionTransferLocked(signal)
			}
		default:
			if linuxClipboardPortal.latest.contentType == "" {
				logLinuxPortalNoDataLocked(noDataErr)
			}
			return changed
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

func handleLinuxPortalSelectionTransferLocked(signal *dbus.Signal) {
	if len(signal.Body) != 3 {
		return
	}
	sessionPath, ok := signal.Body[0].(dbus.ObjectPath)
	if !ok || sessionPath != linuxClipboardPortal.sessionPath {
		return
	}
	mimeType, ok := signal.Body[1].(string)
	if !ok {
		return
	}
	serial, ok := signal.Body[2].(uint32)
	if !ok {
		return
	}
	payload, ok := linuxClipboardPortal.writePayloads[mimeType]
	if !ok {
		finishLinuxPortalSelectionWriteLocked(serial, false)
		return
	}

	fd, err := createLinuxPortalSelectionWriteFDLocked(serial)
	if err != nil {
		util.GetLogger().Warn(util.NewTraceContext(), err.Error())
		finishLinuxPortalSelectionWriteLocked(serial, false)
		return
	}

	file := os.NewFile(uintptr(fd), "portal-clipboard-write")
	if file == nil {
		finishLinuxPortalSelectionWriteLocked(serial, false)
		return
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
