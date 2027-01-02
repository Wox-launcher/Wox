//go:build linux

package clipboard

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/png"
	"reflect"
	"sync/atomic"
	"testing"
	"time"

	"github.com/godbus/dbus/v5"
)

// installOwnedPortalSelection provides an initialized owner without a D-Bus connection, so local reads must bypass SelectionRead.
func installOwnedPortalSelection(t *testing.T, contentType Type, mimeType string, payload []byte) {
	t.Helper()
	linuxPortalMu.Lock()
	previous := linuxClipboardPortal
	linuxClipboardPortal = linuxPortalClipboard{
		sessionPath:   "/test/clipboard",
		signals:       make(chan *dbus.Signal, 4),
		latest:        portalClipboardOffer{contentType: contentType, mimeTypes: []string{mimeType}},
		writePayloads: map[string][]byte{mimeType: payload},
		ownsSelection: true,
		initialized:   true,
	}
	linuxPortalMu.Unlock()
	t.Cleanup(func() {
		linuxPortalMu.Lock()
		linuxClipboardPortal = previous
		linuxPortalMu.Unlock()
	})
}

// TestPortalOwnTextReachesWatcher covers the full claim and read path after a Wox copy settles.
func TestPortalOwnTextReachesWatcher(t *testing.T) {
	installOwnedPortalSelection(t, ClipboardTypeText, portalMimeTextUTF8, []byte("Wox copy"))
	installFakeClipboardEdge(t)
	detectClipboardChange = portalIsChanged
	// A pre-write notification can be queued ahead of the acknowledgement of our copy.
	linuxClipboardPortal.signals <- &dbus.Signal{
		Name: portalSelectionOwnerChangedSignal,
		Body: []interface{}{linuxClipboardPortal.sessionPath, map[string]dbus.Variant{
			"session_is_owner": dbus.MakeVariant(false),
			"mime_types":       dbus.MakeVariant([]string{}),
		}},
	}
	linuxClipboardPortal.signals <- &dbus.Signal{
		Name: portalSelectionOwnerChangedSignal,
		Body: []interface{}{linuxClipboardPortal.sessionPath, map[string]dbus.Variant{
			"session_is_owner": dbus.MakeVariant(true),
			"mime_types":       dbus.MakeVariant([]string{portalMimeTextUTF8}),
		}},
	}
	beginSelfWrite()
	endSelfWrite()
	lastWriteTimestamp.Store(time.Now().Add(-2 * selfWriteWindow).UnixMilli())
	if !claimClipboardChange() {
		t.Fatal("watcher dropped the portal's own copy")
	}
	if got := portalReadContentType(); got != ClipboardTypeText {
		t.Fatalf("content type = %q, want text", got)
	}
	text, err := portalReadText()
	if err != nil || text != "Wox copy" {
		t.Fatalf("read text = %q, %v", text, err)
	}
	if claimClipboardChange() {
		t.Fatal("portal's own copy was claimed twice")
	}
}

func TestPortalSensitiveMimeType(t *testing.T) {
	installOwnedPortalSelection(t, ClipboardTypeText, portalMimeTextUTF8, []byte("normal"))
	linuxClipboardPortal.signals <- &dbus.Signal{
		Name: portalSelectionOwnerChangedSignal,
		Body: []any{linuxClipboardPortal.sessionPath, map[string]dbus.Variant{
			"session_is_owner": dbus.MakeVariant(false),
			"mime_types":       dbus.MakeVariant([]string{portalMimeTextUTF8, linuxSensitiveMimeType}),
		}},
	}
	if !portalIsChanged() {
		t.Fatal("expected sensitive owner change to be reported")
	}
	if !portalIsSensitive() {
		t.Fatal("expected portalIsSensitive to report true for x-kde-passwordManagerHint")
	}

	linuxClipboardPortal.signals <- &dbus.Signal{
		Name: portalSelectionOwnerChangedSignal,
		Body: []any{linuxClipboardPortal.sessionPath, map[string]dbus.Variant{
			"session_is_owner": dbus.MakeVariant(false),
			"mime_types":       dbus.MakeVariant([]string{portalMimeTextUTF8}),
		}},
	}
	if !portalIsChanged() {
		t.Fatal("expected non-sensitive owner change to be reported")
	}
	if portalIsSensitive() {
		t.Fatal("expected portalIsSensitive to reset to false after non-sensitive offer")
	}
}

// TestPortalReadsOwnFiles checks that owned URI-list bytes pass through normal file decoding.
func TestPortalReadsOwnFiles(t *testing.T) {
	installOwnedPortalSelection(t, ClipboardTypeFile, portalMimeURIList, []byte("file:///tmp/a%20b.txt\r\nfile:///tmp/c.txt\r\n"))
	paths, err := portalReadFilePaths()
	if err != nil || !reflect.DeepEqual(paths, []string{"/tmp/a b.txt", "/tmp/c.txt"}) {
		t.Fatalf("read files = %v, %v", paths, err)
	}
}

// TestPortalOwnImageSnapshotKeepsItsBytes checks that deferred decoding survives a later provider payload change.
func TestPortalOwnImageSnapshotKeepsItsBytes(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 2, 3))
	img.SetNRGBA(0, 0, color.NRGBA{R: 200, A: 255})
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, img); err != nil {
		t.Fatal(err)
	}
	installOwnedPortalSelection(t, ClipboardTypeImage, portalMimePNG, encoded.Bytes())
	snapshot, err := portalReadImageSnapshot()
	if err != nil {
		t.Fatal(err)
	}
	clear(linuxClipboardPortal.writePayloads[portalMimePNG])
	decoded, err := snapshot.Decode(0)
	if err != nil {
		t.Fatal(err)
	}
	if decoded.Bounds() != img.Bounds() || decoded.At(0, 0) != img.At(0, 0) {
		t.Fatal("snapshot lost the original pixels")
	}
}

// TestPortalOwnerChangeDisablesLocalReads covers equal-format, empty, and unrelated-session notifications.
func TestPortalOwnerChangeDisablesLocalReads(t *testing.T) {
	for _, test := range []struct {
		name      string
		session   dbus.ObjectPath
		mimeTypes []string
		wantOwn   bool
		wantType  Type
		changed   bool
	}{
		{"same formats", "/test/clipboard", []string{portalMimePNG}, false, ClipboardTypeImage, true},
		{"empty selection", "/test/clipboard", nil, false, "", false},
		{"another session", "/test/other", nil, true, ClipboardTypeImage, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			installOwnedPortalSelection(t, ClipboardTypeImage, portalMimePNG, []byte("owned payload"))
			signal := &dbus.Signal{Body: []interface{}{test.session, map[string]dbus.Variant{
				"session_is_owner": dbus.MakeVariant(false),
				"mime_types":       dbus.MakeVariant(test.mimeTypes),
			}}}
			linuxPortalMu.Lock()
			changed := handleLinuxPortalSelectionOwnerChangedLocked(signal)
			linuxPortalMu.Unlock()
			if changed != test.changed {
				t.Fatalf("changed = %v, want %v", changed, test.changed)
			}
			if linuxClipboardPortal.ownsSelection != test.wantOwn {
				t.Fatalf("owns selection = %v, want %v", linuxClipboardPortal.ownsSelection, test.wantOwn)
			}
			if got := portalReadContentType(); got != test.wantType {
				t.Fatalf("content type = %q, want %q", got, test.wantType)
			}
		})
	}
}

// TestPortalSuccessiveImageOffers covers external copies that advertise identical formats.
func TestPortalSuccessiveImageOffers(t *testing.T) {
	installOwnedPortalSelection(t, ClipboardTypeImage, portalMimePNG, []byte("owned payload"))
	signal := &dbus.Signal{
		Name: portalSelectionOwnerChangedSignal,
		Body: []any{linuxClipboardPortal.sessionPath, map[string]dbus.Variant{
			"session_is_owner": dbus.MakeVariant(false),
			"mime_types":       dbus.MakeVariant([]string{portalMimePNG}),
		}},
	}
	for i := range 2 {
		linuxClipboardPortal.signals <- signal
		if !portalIsChanged() {
			t.Fatalf("image offer %d was dropped", i+1)
		}
	}
}

// TestPortalOwnedPayloadIsImmutable checks that callers cannot mutate provider storage or read unadvertised formats.
func TestPortalOwnedPayloadIsImmutable(t *testing.T) {
	installOwnedPortalSelection(t, ClipboardTypeText, portalMimeTextUTF8, []byte("Wox copy"))
	linuxPortalMu.Lock()
	defer linuxPortalMu.Unlock()
	data, err := readLinuxPortalSelectionLocked(portalMimeTextUTF8)
	if err != nil {
		t.Fatal(err)
	}
	data[0] = 'X'
	if got := string(linuxClipboardPortal.writePayloads[portalMimeTextUTF8]); got != "Wox copy" {
		t.Fatalf("provider payload changed to %q", got)
	}
	if _, err := readLinuxPortalSelectionLocked(portalMimePNG); !errors.Is(err, noDataErr) {
		t.Fatalf("missing format error = %v, want noDataErr", err)
	}
}

// installPortalLifecycleHooks isolates global portal state and speeds up lifecycle delays for tests.
func installPortalLifecycleHooks(t *testing.T) {
	t.Helper()
	linuxPortalMu.Lock()
	previousPortal := linuxClipboardPortal
	linuxClipboardPortal = linuxPortalClipboard{}
	linuxPortalMu.Unlock()

	previousConnect := connectLinuxPortalSessionFn
	previousLocked := isLinuxScreenLockedFn
	previousWaitUnlock := waitLinuxScreenUnlockFn
	previousAlive := isLinuxPortalSessionAliveFn
	previousSettle := portalReconnectSettleDelay
	previousUnlockDelay := portalReconnectUnlockDelay
	previousRetryDelay := portalReconnectRetryBaseDelay

	isLinuxScreenLockedFn = func() bool { return false }
	waitLinuxScreenUnlockFn = func() bool { return true }
	isLinuxPortalSessionAliveFn = func(*dbus.Conn, dbus.ObjectPath) bool { return true }
	portalReconnectSettleDelay = 0
	portalReconnectUnlockDelay = 0
	portalReconnectRetryBaseDelay = time.Millisecond

	t.Cleanup(func() {
		linuxPortalMu.Lock()
		ch := linuxClipboardPortal.lifecycleSignals
		linuxClipboardPortal = previousPortal
		linuxPortalMu.Unlock()
		if ch != nil {
			close(ch)
		}

		connectLinuxPortalSessionFn = previousConnect
		isLinuxScreenLockedFn = previousLocked
		waitLinuxScreenUnlockFn = previousWaitUnlock
		isLinuxPortalSessionAliveFn = previousAlive
		portalReconnectSettleDelay = previousSettle
		portalReconnectUnlockDelay = previousUnlockDelay
		portalReconnectRetryBaseDelay = previousRetryDelay
	})
}

func waitForPortalCondition(t *testing.T, desc string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", desc)
}

func newFakePortalSession(path dbus.ObjectPath) linuxPortalClipboard {
	return linuxPortalClipboard{
		sessionPath:      path,
		signals:          make(chan *dbus.Signal, 8),
		lifecycleSignals: make(chan *dbus.Signal, 8),
		initialized:      true,
	}
}

func TestPortalReconnectsAfterSessionClosedWhenPreviouslyAuthorized(t *testing.T) {
	installPortalLifecycleHooks(t)

	session1 := newFakePortalSession("/test/session/1")
	session2 := newFakePortalSession("/test/session/2")
	var attempts atomic.Int32
	connectLinuxPortalSessionFn = func() (linuxPortalClipboard, error) {
		switch attempts.Add(1) {
		case 1:
			return session1, nil
		case 2:
			return session2, nil
		default:
			return linuxPortalClipboard{}, errors.New("unexpected connect attempt")
		}
	}

	openLinuxPortalClipboard()
	if !portalReady() {
		t.Fatal("initial portal session should be active")
	}

	session1.lifecycleSignals <- &dbus.Signal{
		Path: session1.sessionPath,
		Name: portalSessionClosedSignal,
	}

	waitForPortalCondition(t, "portal re-authorized to session 2", func() bool {
		linuxPortalMu.Lock()
		defer linuxPortalMu.Unlock()
		return linuxClipboardPortal.initialized &&
			linuxClipboardPortal.sessionPath == session2.sessionPath &&
			linuxClipboardPortal.authState == linuxPortalAuthActive
	})

	if got := attempts.Load(); got != 2 {
		t.Fatalf("connect attempts = %d, want 2", got)
	}
}

func TestPortalDoesNotPromptAfterStartupDecline(t *testing.T) {
	installPortalLifecycleHooks(t)

	var attempts atomic.Int32
	connectLinuxPortalSessionFn = func() (linuxPortalClipboard, error) {
		attempts.Add(1)
		return linuxPortalClipboard{}, errLinuxPortalAuthDeclined
	}

	openLinuxPortalClipboard()
	portalCheckAfterWake()
	time.Sleep(20 * time.Millisecond)

	if portalReady() {
		t.Fatal("portal should remain inactive after startup decline")
	}
	linuxPortalMu.Lock()
	state := linuxClipboardPortal.authState
	authorizedOnce := linuxClipboardPortal.authorizedOnce
	linuxPortalMu.Unlock()
	if authorizedOnce {
		t.Fatal("authorizedOnce = true, want false")
	}
	if state != linuxPortalAuthDisabled {
		t.Fatalf("authState = %v, want disabled", state)
	}
	if got := attempts.Load(); got != 1 {
		t.Fatalf("connect attempts = %d, want 1", got)
	}
}

func TestPortalWaitsForScreenUnlockBeforeReauthorizing(t *testing.T) {
	installPortalLifecycleHooks(t)

	session1 := newFakePortalSession("/test/session/1")
	session2 := newFakePortalSession("/test/session/2")
	var attempts atomic.Int32
	connectLinuxPortalSessionFn = func() (linuxPortalClipboard, error) {
		if attempts.Add(1) == 1 {
			return session1, nil
		}
		return session2, nil
	}

	var locked atomic.Bool
	waitStarted := make(chan struct{}, 1)
	unlockCh := make(chan struct{})
	isLinuxScreenLockedFn = func() bool { return locked.Load() }
	waitLinuxScreenUnlockFn = func() bool {
		select {
		case waitStarted <- struct{}{}:
		default:
		}
		<-unlockCh
		return true
	}

	openLinuxPortalClipboard()
	locked.Store(true)
	session1.lifecycleSignals <- &dbus.Signal{
		Path: session1.sessionPath,
		Name: portalSessionClosedSignal,
	}

	select {
	case <-waitStarted:
	case <-time.After(time.Second):
		t.Fatal("reconnect did not wait for screen unlock")
	}
	time.Sleep(20 * time.Millisecond)
	if got := attempts.Load(); got != 1 {
		t.Fatalf("connect attempts while locked = %d, want 1", got)
	}

	locked.Store(false)
	close(unlockCh)

	waitForPortalCondition(t, "portal re-authorized after unlock", func() bool {
		linuxPortalMu.Lock()
		defer linuxPortalMu.Unlock()
		return linuxClipboardPortal.initialized && linuxClipboardPortal.sessionPath == session2.sessionPath
	})
}

func TestPortalStopsReauthorizingWhenUserDeclinesReconnect(t *testing.T) {
	installPortalLifecycleHooks(t)

	session1 := newFakePortalSession("/test/session/1")
	var attempts atomic.Int32
	connectLinuxPortalSessionFn = func() (linuxPortalClipboard, error) {
		if attempts.Add(1) == 1 {
			return session1, nil
		}
		return linuxPortalClipboard{}, errLinuxPortalAuthDeclined
	}

	openLinuxPortalClipboard()
	session1.lifecycleSignals <- &dbus.Signal{
		Path: session1.sessionPath,
		Name: portalSessionClosedSignal,
	}

	waitForPortalCondition(t, "portal disabled after declined reconnect", func() bool {
		linuxPortalMu.Lock()
		defer linuxPortalMu.Unlock()
		return !linuxClipboardPortal.initialized && linuxClipboardPortal.authState == linuxPortalAuthDisabled
	})

	portalCheckAfterWake()
	time.Sleep(20 * time.Millisecond)
	if got := attempts.Load(); got != 2 {
		t.Fatalf("connect attempts = %d, want 2", got)
	}
}

func TestPortalRetriesWhenScreenLocksDuringReauthorization(t *testing.T) {
	installPortalLifecycleHooks(t)

	session1 := newFakePortalSession("/test/session/1")
	session2 := newFakePortalSession("/test/session/2")
	var locked atomic.Bool
	var attempts atomic.Int32
	unlockCh := make(chan struct{})
	waitStarted := make(chan struct{}, 1)

	isLinuxScreenLockedFn = func() bool { return locked.Load() }
	waitLinuxScreenUnlockFn = func() bool {
		select {
		case waitStarted <- struct{}{}:
		default:
		}
		<-unlockCh
		return true
	}
	connectLinuxPortalSessionFn = func() (linuxPortalClipboard, error) {
		switch attempts.Add(1) {
		case 1:
			return session1, nil
		case 2:
			// Simulate the screen locking while the portal dialog was open.
			locked.Store(true)
			return linuxPortalClipboard{}, errLinuxPortalAuthDeclined
		default:
			return session2, nil
		}
	}

	openLinuxPortalClipboard()
	session1.lifecycleSignals <- &dbus.Signal{
		Path: session1.sessionPath,
		Name: portalSessionClosedSignal,
	}

	select {
	case <-waitStarted:
	case <-time.After(time.Second):
		t.Fatal("expected unlock wait after dialog closed by screen lock")
	}

	locked.Store(false)
	close(unlockCh)

	waitForPortalCondition(t, "portal re-authorized on next unlock", func() bool {
		linuxPortalMu.Lock()
		defer linuxPortalMu.Unlock()
		return linuxClipboardPortal.initialized && linuxClipboardPortal.sessionPath == session2.sessionPath
	})
}

func TestPortalRetriesTransientErrorAndRecoversOnWake(t *testing.T) {
	installPortalLifecycleHooks(t)

	session1 := newFakePortalSession("/test/session/1")
	session2 := newFakePortalSession("/test/session/2")
	var attempts atomic.Int32
	connectLinuxPortalSessionFn = func() (linuxPortalClipboard, error) {
		n := attempts.Add(1)
		if n == 1 {
			return session1, nil
		}
		if n <= 1+portalReconnectMaxTransientAttempts {
			return linuxPortalClipboard{}, errors.New("portal restarting")
		}
		return session2, nil
	}

	openLinuxPortalClipboard()
	session1.lifecycleSignals <- &dbus.Signal{
		Name: dbusNameOwnerChangedSignal,
		Body: []any{portalBusName, ":1.10", ":1.20"},
	}

	waitForPortalCondition(t, "portal needs reconnect after transient failures", func() bool {
		linuxPortalMu.Lock()
		defer linuxPortalMu.Unlock()
		return !linuxClipboardPortal.initialized && linuxClipboardPortal.authState == linuxPortalAuthNeedsReconnect
	})

	portalCheckAfterWake()
	waitForPortalCondition(t, "portal recovered on wake", func() bool {
		linuxPortalMu.Lock()
		defer linuxPortalMu.Unlock()
		return linuxClipboardPortal.initialized && linuxClipboardPortal.sessionPath == session2.sessionPath
	})
}

func TestPortalWakeDetectsDeadActiveSession(t *testing.T) {
	installPortalLifecycleHooks(t)

	session1 := newFakePortalSession("/test/session/1")
	session2 := newFakePortalSession("/test/session/2")
	var attempts atomic.Int32
	connectLinuxPortalSessionFn = func() (linuxPortalClipboard, error) {
		if attempts.Add(1) == 1 {
			return session1, nil
		}
		return session2, nil
	}
	isLinuxPortalSessionAliveFn = func(_ *dbus.Conn, path dbus.ObjectPath) bool {
		return path != session1.sessionPath
	}

	openLinuxPortalClipboard()
	portalCheckAfterWake()

	waitForPortalCondition(t, "portal re-authorized after dead session detected on wake", func() bool {
		linuxPortalMu.Lock()
		defer linuxPortalMu.Unlock()
		return linuxClipboardPortal.initialized && linuxClipboardPortal.sessionPath == session2.sessionPath
	})
}

func TestPortalIgnoresUnrelatedSessionClosedAndInitialPortalActivation(t *testing.T) {
	installPortalLifecycleHooks(t)

	session1 := newFakePortalSession("/test/session/1")
	var attempts atomic.Int32
	connectLinuxPortalSessionFn = func() (linuxPortalClipboard, error) {
		attempts.Add(1)
		return session1, nil
	}

	openLinuxPortalClipboard()
	session1.lifecycleSignals <- &dbus.Signal{
		Path: "/test/session/other",
		Name: portalSessionClosedSignal,
	}
	session1.lifecycleSignals <- &dbus.Signal{
		Name: dbusNameOwnerChangedSignal,
		Body: []any{portalBusName, "", ":1.10"},
	}
	time.Sleep(20 * time.Millisecond)

	if !portalReady() {
		t.Fatal("session should remain active for unrelated signals")
	}
	if got := attempts.Load(); got != 1 {
		t.Fatalf("connect attempts = %d, want 1", got)
	}
}

func TestIsLinuxPortalSessionLostError(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want bool
	}{
		{"nil", nil, false},
		{"noDataErr", noDataErr, false},
		{"dbus closed", dbus.ErrClosed, true},
		{"unknown object", dbus.Error{Name: "org.freedesktop.DBus.Error.UnknownObject"}, true},
		{"service unknown", dbus.Error{Name: "org.freedesktop.DBus.Error.ServiceUnknown"}, true},
		{"name has no owner", dbus.Error{Name: "org.freedesktop.DBus.Error.NameHasNoOwner"}, true},
		{"invalid session", dbus.Error{Name: "org.freedesktop.DBus.Error.InvalidArgs", Body: []any{"Invalid session"}}, true},
		{"session not started", dbus.Error{Name: "org.freedesktop.DBus.Error.Failed", Body: []any{"Session not started"}}, true},
		{"clipboard not enabled", dbus.Error{Name: "org.freedesktop.DBus.Error.Failed", Body: []any{"Clipboard not enabled"}}, true},
		{"unrelated failed error", dbus.Error{Name: "org.freedesktop.DBus.Error.Failed", Body: []any{"Invalid mime type"}}, false},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := isLinuxPortalSessionLostError(test.err); got != test.want {
				t.Fatalf("isLinuxPortalSessionLostError(%v) = %v, want %v", test.err, got, test.want)
			}
		})
	}
}

func TestPortalReadsDrainSignalsWithoutLosingChangeNotification(t *testing.T) {
	installOwnedPortalSelection(t, "", "", nil)
	linuxPortalMu.Lock()
	linuxClipboardPortal.ownsSelection = false
	linuxClipboardPortal.latest = portalClipboardOffer{}
	linuxPortalMu.Unlock()

	// Helper processes (such as the standalone settings window) do not run a watcher
	// calling portalIsChanged(), yet direct reads must observe queued owner updates.
	linuxClipboardPortal.signals <- &dbus.Signal{
		Name: portalSelectionOwnerChangedSignal,
		Body: []any{linuxClipboardPortal.sessionPath, map[string]dbus.Variant{
			"session_is_owner": dbus.MakeVariant(false),
			"mime_types":       dbus.MakeVariant([]string{portalMimeTextUTF8, linuxSensitiveMimeType}),
		}},
	}
	if got := portalReadContentType(); got != ClipboardTypeText {
		t.Fatalf("portalReadContentType() = %q, want text", got)
	}
	if !portalIsSensitive() {
		t.Fatal("portalIsSensitive() = false, want true after draining queued owner signal")
	}
	if !portalIsChanged() {
		t.Fatal("portalIsChanged() = false, want true so watchers do not miss changes drained by direct reads")
	}
	if portalIsChanged() {
		t.Fatal("portalIsChanged() = true on second call, want false after consuming pending change")
	}
}
