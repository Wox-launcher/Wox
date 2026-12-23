package clipboard

import (
	"os"
	"testing"
	"time"
)

// fakeClipboardEdge models the contract every platform change detector shares: a
// change is reported exactly once, and reading it consumes it. Losing that single
// report is what makes a missed clipboard entry unrecoverable.
type fakeClipboardEdge struct {
	pending bool
}

func (e *fakeClipboardEdge) detect() bool {
	if !e.pending {
		return false
	}
	e.pending = false
	return true
}

// installFakeClipboardEdge redirects change detection for one test.
func installFakeClipboardEdge(t *testing.T) *fakeClipboardEdge {
	t.Helper()
	edge := &fakeClipboardEdge{}
	previousDetect := detectClipboardChange
	previousSeq := readClipboardSeq
	previousTimestamp := lastWriteTimestamp.Load()
	previousOwnCopy := pendingOwnChange.Load()
	detectClipboardChange = edge.detect
	readClipboardSeq = func() uint64 { return 0 }
	revisionMu.Lock()
	previousRev := clipboardRevision
	previousLastSeq := lastPlatformSeq
	previousLastOwnWrite := lastOwnWriteSeq
	previousLastWatched := lastWatchedRevision
	previousInit := revisionInitialized
	clipboardRevision = 1
	lastPlatformSeq = 0
	lastOwnWriteSeq = ownWriteSeq.Load()
	lastWatchedRevision = 1
	revisionInitialized = true
	revisionMu.Unlock()
	// Clear any prior test's write timestamp (for example Test_Copy) so
	// withinSelfWriteWindow does not suppress ticks in TestWatchChange*.
	lastWriteTimestamp.Store(0)
	pendingOwnChange.Store(false)
	t.Cleanup(func() {
		detectClipboardChange = previousDetect
		readClipboardSeq = previousSeq
		lastWriteTimestamp.Store(previousTimestamp)
		pendingOwnChange.Store(previousOwnCopy)
		revisionMu.Lock()
		clipboardRevision = previousRev
		lastPlatformSeq = previousLastSeq
		lastOwnWriteSeq = previousLastOwnWrite
		lastWatchedRevision = previousLastWatched
		revisionInitialized = previousInit
		revisionMu.Unlock()
	})
	return edge
}

// TestSelfWriteWindowKeepsAnExternalChangePending covers the ordering that made
// clipboard entries disappear: the watcher used to ask whether the clipboard had
// changed and only then notice it was inside a Wox write, by which point the edge
// was consumed and the copy was gone for good.
func TestSelfWriteWindowKeepsAnExternalChangePending(t *testing.T) {
	edge := installFakeClipboardEdge(t)

	beginSelfWrite()
	endSelfWrite()

	// Another application copies while Wox is still settling its own write.
	edge.pending = true

	if claimClipboardChange() {
		t.Fatal("claimed a change while Wox owned the write")
	}
	if !edge.pending {
		t.Fatal("a tick inside the self-write window consumed the external change")
	}

	lastWriteTimestamp.Store(time.Now().Add(-2 * selfWriteWindow).UnixMilli())
	if !claimClipboardChange() {
		t.Fatal("external change was never delivered once the write window passed")
	}
	if edge.pending {
		t.Fatal("delivered change left the platform edge pending")
	}
	if claimClipboardChange() {
		t.Fatal("external change was delivered twice")
	}
}

// TestOwnCopyStaysVisibleAfterTheSettleWindow covers copies made inside Wox.
// The settle window delays the read, and the first tick after it must still see
// the copy when the platform already acknowledged the write.
func TestOwnCopyStaysVisibleAfterTheSettleWindow(t *testing.T) {
	edge := installFakeClipboardEdge(t)

	beginSelfWrite()
	endSelfWrite()

	if claimClipboardChange() {
		t.Fatal("claimed a Wox copy while the write was still settling")
	}
	if edge.pending {
		t.Fatal("settle window invented a platform edge")
	}

	lastWriteTimestamp.Store(time.Now().Add(-2 * selfWriteWindow).UnixMilli())
	if !claimClipboardChange() {
		t.Fatal("Wox copy was dropped after the platform edge was already consumed")
	}
	if claimClipboardChange() {
		t.Fatal("Wox copy was delivered twice")
	}
}

// TestOwnCopyAndPlatformEdgeDeliverOnce keeps a real platform edge that arrives
// with the write, and delivers that copy once the settle window has passed.
func TestOwnCopyAndPlatformEdgeDeliverOnce(t *testing.T) {
	edge := installFakeClipboardEdge(t)

	beginSelfWrite()
	edge.pending = true
	endSelfWrite()

	if claimClipboardChange() {
		t.Fatal("claimed a Wox copy while the write was still settling")
	}
	if !edge.pending {
		t.Fatal("a tick inside the settle window consumed the copy")
	}

	lastWriteTimestamp.Store(time.Now().Add(-2 * selfWriteWindow).UnixMilli())
	if !claimClipboardChange() {
		t.Fatal("Wox copy was not delivered once the write window passed")
	}
	if edge.pending {
		t.Fatal("delivered copy left the platform edge pending")
	}
	if claimClipboardChange() {
		t.Fatal("Wox copy was delivered twice")
	}
}

// TestWatchChangeDropsSensitiveClipboardBeforeReading verifies that sensitive
// clipboard changes never invoke payload reads or notify subscribers, while
// subsequent normal changes are still delivered.
func TestWatchChangeDropsSensitiveClipboardBeforeReading(t *testing.T) {
	edge := installFakeClipboardEdge(t)
	prevSensitive := checkClipboardSensitive
	prevRead := readWatchClipboardData
	t.Cleanup(func() {
		checkClipboardSensitive = prevSensitive
		readWatchClipboardData = prevRead
	})

	sensitive := true
	readCalls := 0
	checkClipboardSensitive = func() bool { return sensitive }
	readWatchClipboardData = func() (Data, error) {
		readCalls++
		return &TextData{Text: "normal text"}, nil
	}

	delivered := make(chan Data, 2)
	_, unsub := addWatchSubscription(func(data Data) {
		delivered <- data
	})
	t.Cleanup(unsub)

	edge.pending = true
	watchChange()
	if readCalls != 0 {
		t.Fatalf("expected 0 clipboard reads for sensitive change, got %d", readCalls)
	}
	select {
	case data := <-delivered:
		t.Fatalf("sensitive clipboard change was delivered: %v", data)
	default:
	}

	sensitive = false
	edge.pending = true
	watchChange()
	if readCalls != 1 {
		t.Fatalf("expected 1 clipboard read for normal change, got %d", readCalls)
	}
	select {
	case data := <-delivered:
		if text, ok := data.(*TextData); !ok || text.Text != "normal text" {
			t.Fatalf("unexpected delivered data: %#v", data)
		}
	case <-time.After(time.Second):
		t.Fatal("normal clipboard change was not delivered")
	}
}

// TestWatchChangeDropsWhenClipboardBecomesSensitiveMidRead verifies the TOCTOU
// guard drops data and releases any staged ImageSnapshot when the clipboard
// sequence advances to a sensitive entry during the read.
func TestWatchChangeDropsWhenClipboardBecomesSensitiveMidRead(t *testing.T) {
	edge := installFakeClipboardEdge(t)
	prevSensitive := checkClipboardSensitive
	prevRead := readWatchClipboardData
	t.Cleanup(func() {
		checkClipboardSensitive = prevSensitive
		readWatchClipboardData = prevRead
	})

	var seq uint64 = 10
	sensitive := false
	readClipboardSeq = func() uint64 { return seq }
	checkClipboardSensitive = func() bool { return sensitive }

	stageFile, err := os.CreateTemp(t.TempDir(), "wox-clip-sensitive-*")
	if err != nil {
		t.Fatal(err)
	}
	stagePath := stageFile.Name()
	if err := stageFile.Close(); err != nil {
		t.Fatal(err)
	}

	readWatchClipboardData = func() (Data, error) {
		seq++
		sensitive = true
		return &ImageData{Snapshot: &ImageSnapshot{stagedPath: stagePath}}, nil
	}

	delivered := make(chan Data, 1)
	_, unsub := addWatchSubscription(func(data Data) {
		delivered <- data
	})
	t.Cleanup(unsub)

	// Sync revision baseline to seq=10, then advance seq to trigger a watch tick.
	_, _ = Revision()
	seq = 11
	edge.pending = true
	watchChange()

	if _, err := os.Stat(stagePath); !os.IsNotExist(err) {
		t.Fatalf("expected staged snapshot file to be released, stat err=%v", err)
	}
	select {
	case data := <-delivered:
		t.Fatalf("mid-read sensitive clipboard change was delivered: %v", data)
	default:
	}
}

// TestWatchChangeAllowsSensitiveClipboardWhenFilteringDisabled verifies that
// disabling sensitive-content filtering allows marked clipboard changes to be
// read and delivered until filtering is turned back on.
func TestWatchChangeAllowsSensitiveClipboardWhenFilteringDisabled(t *testing.T) {
	edge := installFakeClipboardEdge(t)
	prevSensitive := checkClipboardSensitive
	prevRead := readWatchClipboardData
	prevIgnore := IsIgnoreSensitiveContentEnabled()
	t.Cleanup(func() {
		checkClipboardSensitive = prevSensitive
		readWatchClipboardData = prevRead
		SetIgnoreSensitiveContent(prevIgnore)
	})

	readCalls := 0
	checkClipboardSensitive = func() bool { return true }
	readWatchClipboardData = func() (Data, error) {
		readCalls++
		return &TextData{Text: "marked-text"}, nil
	}

	delivered := make(chan Data, 2)
	_, unsub := addWatchSubscription(func(data Data) {
		delivered <- data
	})
	t.Cleanup(unsub)

	SetIgnoreSensitiveContent(false)
	edge.pending = true
	watchChange()
	if readCalls != 1 {
		t.Fatalf("expected 1 read when filtering is disabled, got %d", readCalls)
	}
	select {
	case data := <-delivered:
		if text, ok := data.(*TextData); !ok || text.Text != "marked-text" {
			t.Fatalf("unexpected delivered data: %#v", data)
		}
	case <-time.After(time.Second):
		t.Fatal("marked clipboard change was not delivered when filtering was disabled")
	}

	SetIgnoreSensitiveContent(true)
	edge.pending = true
	watchChange()
	if readCalls != 1 {
		t.Fatalf("expected no read after re-enabling filtering, got %d", readCalls)
	}
	select {
	case data := <-delivered:
		t.Fatalf("marked clipboard change was delivered after re-enabling filtering: %v", data)
	default:
	}
}
