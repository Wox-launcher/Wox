package clipboard

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/png"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"wox/util"
	"wox/util/diagnostic"
)

var noDataErr = errors.New("no such data")
var notImplement = errors.New("not implemented")
var errClipboardChanged = errors.New("clipboard changed")
var watchMutex sync.Mutex
var watchList = make(map[uint64]*watchSubscription)
var nextWatchID uint64
var isWatching bool
var WatchIntervalMillisecond = 250
var nativeImageFileWriterMu sync.RWMutex
var nativeImageFileWriter func(context.Context, string) error

// selfWriteWindow is how long the watcher stays away from the clipboard around a
// Wox write. It only has to cover the gap until the platform write has landed,
// so a poll cannot read a half-published clipboard.
const selfWriteWindow = 200 * time.Millisecond

// lastWriteTimestamp tracks the last time Wox wrote to the clipboard (UnixMilli).
// Used to keep the polling loop away from the clipboard while Wox owns the write.
var lastWriteTimestamp atomic.Int64

// pendingOwnChange remembers a finished Wox write until history can observe it.
// Windows advances its sequence baseline inside the write, and the Linux portal
// ignores selections Wox itself owns, so the platform edge alone drops those copies.
var pendingOwnChange atomic.Bool

// detectClipboardChange reports whether the clipboard changed and consumes the edge
// it reports, so only the first caller after a change ever sees it. It is a variable
// so tests can exercise that contract without a real clipboard.
var detectClipboardChange = isClipboardChanged
var readClipboardSeq = readClipboardSequenceNumber
var checkClipboardSensitive = isClipboardSensitive
var readWatchClipboardData = func() (Data, error) { return readClipboardData(true) }
var ignoreSensitiveContent atomic.Bool

func init() {
	ignoreSensitiveContent.Store(true)
}

// SetIgnoreSensitiveContent toggles watcher-layer filtering of OS-marked
// confidential or transient clipboard changes.
func SetIgnoreSensitiveContent(ignore bool) {
	ignoreSensitiveContent.Store(ignore)
}

// IsIgnoreSensitiveContentEnabled reports whether watcher-layer filtering of
// OS-marked confidential or transient clipboard changes is enabled.
func IsIgnoreSensitiveContentEnabled() bool {
	return ignoreSensitiveContent.Load()
}

// revisionMu serializes Wox's cross-platform monotonic clipboard revision and
// conditional writes so watchers and Revision()/WriteIfUnchanged() never steal
// change edges from each other.
var (
	revisionMu          sync.Mutex
	clipboardRevision   uint64
	lastPlatformSeq     uint64
	lastOwnWriteSeq     uint64
	lastWatchedRevision uint64
	revisionInitialized bool
	ownWriteSeq         atomic.Uint64
)

func formatClipboardRevision(rev uint64) string {
	return fmt.Sprintf("wox-cb:%d", rev)
}

func syncRevisionLocked() (uint64, bool) {
	if seq := readClipboardSeq(); seq != 0 {
		if !revisionInitialized {
			revisionInitialized = true
			clipboardRevision = 1
			lastPlatformSeq = seq
			lastOwnWriteSeq = ownWriteSeq.Load()
			return clipboardRevision, true
		}
		changed := false
		if seq != lastPlatformSeq {
			lastPlatformSeq = seq
			changed = true
		}
		if w := ownWriteSeq.Load(); w != lastOwnWriteSeq {
			lastOwnWriteSeq = w
			changed = true
		}
		if changed {
			clipboardRevision++
		}
		return clipboardRevision, true
	}
	if !platformRevisionSupported() {
		return 0, false
	}
	if !revisionInitialized {
		revisionInitialized = true
		clipboardRevision = 1
		lastOwnWriteSeq = ownWriteSeq.Load()
	}
	changed := detectClipboardChange()
	if w := ownWriteSeq.Load(); w != lastOwnWriteSeq {
		lastOwnWriteSeq = w
		changed = true
	}
	if changed {
		clipboardRevision++
	}
	return clipboardRevision, true
}

func advanceRevisionLocked() uint64 {
	if !revisionInitialized {
		revisionInitialized = true
		clipboardRevision = 1
	} else {
		clipboardRevision++
	}
	if seq := readClipboardSeq(); seq != 0 {
		lastPlatformSeq = seq
	}
	lastOwnWriteSeq = ownWriteSeq.Load()
	return clipboardRevision
}

// Revision returns an opaque monotonic clipboard revision token and whether the
// current platform supports reliable change detection.
func Revision() (string, bool) {
	revisionMu.Lock()
	defer revisionMu.Unlock()
	rev, ok := syncRevisionLocked()
	if !ok {
		return "", false
	}
	return formatClipboardRevision(rev), true
}

// ConditionalWriter writes clipboard content while re-checking the platform sequence
// observed when WriteIfUnchanged began. A zero expectedSeq performs an unconditional write.
// On Windows the check runs after OpenClipboard succeeds and before EmptyClipboard,
// preventing cross-process TOCTOU overwrites. On macOS NSPasteboard has no cross-process
// exclusive lock, so re-checking changeCount only narrows the race window.
type ConditionalWriter struct {
	expectedSeq uint64
}

func (w *ConditionalWriter) WriteText(text string) error {
	return w.Write(&TextData{Text: text})
}

func (w *ConditionalWriter) Write(data Data) error {
	return writeDataWithExpectedSeq(data, w.expectedSeq)
}

func (w *ConditionalWriter) WriteAnimatedGIF(filePath string) error {
	return writeAnimatedGIFWithExpectedSeq(filePath, w.expectedSeq)
}

// WriteIfUnchanged runs writeFn only if the current clipboard revision still matches
// expectedRevision. The check and write execute under revisionMu so Wox's own writes
// and checks are serialized, and ConditionalWriter re-checks the platform sequence
// at the platform write boundary when available.
func WriteIfUnchanged(expectedRevision string, writeFn func(*ConditionalWriter) error) (written bool, supported bool, newRevision string, err error) {
	revisionMu.Lock()
	defer revisionMu.Unlock()
	currentRev, ok := syncRevisionLocked()
	if !ok {
		return false, false, "", nil
	}
	currentToken := formatClipboardRevision(currentRev)
	if currentToken != expectedRevision {
		return false, true, currentToken, nil
	}
	writer := &ConditionalWriter{expectedSeq: lastPlatformSeq}
	if err = writeFn(writer); err != nil {
		if errors.Is(err, errClipboardChanged) {
			updatedRev, _ := syncRevisionLocked()
			return false, true, formatClipboardRevision(updatedRev), nil
		}
		return false, true, currentToken, err
	}
	// writeFn may have already called endSelfWrite() (via Write/WriteText/etc.) or not;
	// sync against platform sequence and ensure revision reflects the successful write.
	nextRev := advanceRevisionLocked()
	return true, true, formatClipboardRevision(nextRev), nil
}

// beginSelfWrite opens the settle window before the platform write so a watcher
// tick cannot read the clipboard while the write is still landing.
func beginSelfWrite() {
	lastWriteTimestamp.Store(time.Now().UnixMilli())
}

// endSelfWrite marks a write that landed. The settle window still keeps the
// watcher away, but the copy stays pending so clipboard history records searches,
// previews, and other copies Wox itself puts on the clipboard.
func endSelfWrite() {
	ownWriteSeq.Add(1)
	pendingOwnChange.Store(true)
	lastWriteTimestamp.Store(time.Now().UnixMilli())
}

// withinSelfWriteWindow reports whether Wox is still settling its own write.
func withinSelfWriteWindow() bool {
	return time.Since(time.UnixMilli(lastWriteTimestamp.Load())) < selfWriteWindow
}

// claimClipboardChange reports whether this tick should read the clipboard.
// Skipping while the settle window is open must not consume either the platform
// edge or the pending Wox copy. A later tick reads whichever content is current.
func claimClipboardChange() bool {
	if withinSelfWriteWindow() {
		util.GetLogger().Info(context.Background(), "clipboard: watcher tick skipped while Wox owns the write")
		return false
	}
	ownCopy := pendingOwnChange.Swap(false)
	revisionMu.Lock()
	rev, ok := syncRevisionLocked()
	changed := false
	if ok {
		if rev != lastWatchedRevision {
			lastWatchedRevision = rev
			changed = true
		}
	} else {
		changed = detectClipboardChange()
	}
	revisionMu.Unlock()
	return changed || ownCopy
}

// NoDataErr returns the sentinel error reported when the clipboard contains no recognizable data.
func NoDataErr() error { return noDataErr }

// DefaultIgnoredApp describes a platform system app ignored by default in clipboard history.
type DefaultIgnoredApp struct {
	Name     string
	Identity string
	Path     string
}

// DefaultIgnoredApplications returns platform-specific apps (such as macOS Passwords
// and Keychain Access) that do not set standard pasteboard privacy markers.
func DefaultIgnoredApplications() []DefaultIgnoredApp {
	return defaultIgnoredApplications()
}

// SequenceNumber is a cheap clipboard generation counter. It changes when another
// app copies, including copies of the same text. Zero means the platform cannot
// expose a counter and callers should use another change signal.
func SequenceNumber() uint64 {
	return readClipboardSequenceNumber()
}

// SetNativeImageFileWriter registers a window-thread adapter for platforms where
// background clipboard ownership is restricted by the compositor.
func SetNativeImageFileWriter(writer func(context.Context, string) error) {
	nativeImageFileWriterMu.Lock()
	defer nativeImageFileWriterMu.Unlock()
	nativeImageFileWriter = writer
}

// writeNativeImageFile dispatches through the registered window-thread adapter.
func writeNativeImageFile(ctx context.Context, filePath string) error {
	nativeImageFileWriterMu.RLock()
	writer := nativeImageFileWriter
	nativeImageFileWriterMu.RUnlock()
	if writer == nil {
		return errors.New("clipboard: native image file writer is not registered")
	}
	return writer(ctx, filePath)
}

type Type string

const (
	ClipboardTypeText  Type = "text"
	ClipboardTypeImage Type = "image"
	ClipboardTypeFile  Type = "file"
)

type Data interface {
	GetType() Type
	String() string
	MarshalJSON() ([]byte, error)
	UnmarshalJSON([]byte) error
}

const maxPendingWatchDeliveries = 16

type watchSubscription struct {
	mutex     sync.Mutex
	callback  func(Data)
	delivered <-chan struct{} // Updated by the single clipboard polling loop.
	pending   atomic.Int32
	closed    bool
}

// call serializes one subscriber so unsubscribe can wait for an active callback.
func (s *watchSubscription) call(data Data) {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	if !s.closed {
		s.callback(data)
	}
}

// close prevents future callbacks after the current callback returns.
func (s *watchSubscription) close() {
	s.mutex.Lock()
	s.closed = true
	s.mutex.Unlock()
}

func Read() (Data, error) {
	return readClipboardData(false)
}

func readClipboardData(snapshotImages bool) (Data, error) {
	switch readClipboardContentType() {
	case ClipboardTypeText:
		text, err := readText()
		if err != nil {
			return nil, err
		}
		return &TextData{Text: text}, nil
	case ClipboardTypeImage:
		if snapshotImages {
			snapshot, err := readWatchImageSnapshot()
			if err != nil {
				return nil, err
			}
			return &ImageData{Snapshot: snapshot}, nil
		}
		img, err := readImage()
		if err != nil {
			return nil, err
		}
		return &ImageData{Image: img}, nil
	case ClipboardTypeFile:
		paths, err := readFilePaths()
		if err != nil {
			return nil, err
		}
		return &FilePathData{FilePaths: paths}, nil
	default:
		return nil, noDataErr
	}
}

func ReadFilesAndText() (Data, error) {
	filePaths, fileErr := readFilePaths()
	if fileErr == nil {
		return &FilePathData{
			FilePaths: filePaths,
		}, nil
	}

	textData, txtErr := readText()
	if txtErr == nil {
		return &TextData{
			Text: textData,
		}, nil
	}

	return nil, noDataErr
}

func Write(data Data) error {
	return writeDataWithExpectedSeq(data, 0)
}

func writeDataWithExpectedSeq(data Data, expectedSeq uint64) error {
	beginSelfWrite()
	switch data.GetType() {
	case ClipboardTypeText:
		if err := writeTextDataIfSequence(data.String(), expectedSeq); err != nil {
			if !errors.Is(err, errClipboardChanged) {
				util.GetLogger().Error(context.Background(), "clipboard: write text failed: "+diagnostic.ErrorKind(err))
			}
			return err
		}
	case ClipboardTypeImage:
		img, err := data.(*ImageData).pixels()
		if err != nil {
			return err
		}
		if err := writeImageDataIfSequence(img, expectedSeq); err != nil {
			if !errors.Is(err, errClipboardChanged) {
				util.GetLogger().Error(context.Background(), "clipboard: write image failed: "+diagnostic.ErrorKind(err))
			}
			return err
		}
	case ClipboardTypeFile:
		if err := writeFilePathsIfSequence(data.(*FilePathData).FilePaths, expectedSeq); err != nil {
			if !errors.Is(err, errClipboardChanged) {
				util.GetLogger().Error(context.Background(), "clipboard: write file paths failed: "+diagnostic.ErrorKind(err))
			}
			return err
		}
	default:
		return errors.New("not implemented")
	}

	// A failed write leaves the clipboard untouched, so only a write that landed
	// may stay pending for history.
	endSelfWrite()
	return nil
}

func WriteImageBytes(pngData []byte, dibData []byte) error {
	beginSelfWrite()
	if err := writeImageBytes(pngData, dibData); err != nil {
		util.GetLogger().Error(context.Background(), "clipboard: write image bytes failed: "+diagnostic.ErrorKind(err))
		return err
	}
	endSelfWrite()
	return nil
}

// WriteAnimatedGIF copies a local GIF file to the clipboard while preserving
// animation. Static CopyTypeImage writes decode to PNG/DIB and drop frames.
func WriteAnimatedGIF(filePath string) error {
	return writeAnimatedGIFWithExpectedSeq(filePath, 0)
}

func writeAnimatedGIFWithExpectedSeq(filePath string, expectedSeq uint64) error {
	beginSelfWrite()
	if err := writeAnimatedGIFFileIfSequence(filePath, expectedSeq); err != nil {
		if !errors.Is(err, errClipboardChanged) {
			util.GetLogger().Error(context.Background(), "clipboard: write animated gif failed: "+diagnostic.ErrorKind(err))
		}
		return err
	}
	endSelfWrite()
	return nil
}

func isGIFBytes(data []byte) bool {
	if len(data) < 6 {
		return false
	}
	header := string(data[:6])
	return header == "GIF87a" || header == "GIF89a"
}

// Watch subscribes to clipboard changes and returns a function that waits for any active callback before unsubscribing.
func Watch(cb func(Data)) func() {
	return WatchSnapshots(func(data Data) {
		if img, ok := data.(*ImageData); ok && img.Snapshot != nil {
			decoded, err := img.Snapshot.Decode(0)
			if err != nil {
				return
			}
			data = &ImageData{Image: decoded}
		}
		cb(data)
	})
}

// addWatchSubscription registers a subscriber without starting the background
// polling loop, allowing unit tests to invoke watchChange synchronously.
func addWatchSubscription(cb func(Data)) (*watchSubscription, func()) {
	watchMutex.Lock()
	nextWatchID++
	id := nextWatchID
	subscription := &watchSubscription{callback: cb}
	watchList[id] = subscription
	watchMutex.Unlock()

	var once sync.Once
	return subscription, func() {
		once.Do(func() {
			watchMutex.Lock()
			delete(watchList, id)
			watchMutex.Unlock()
			subscription.close()
		})
	}
}

// WatchSnapshots keeps rasterization optional for history and change-only subscribers.
func WatchSnapshots(cb func(Data)) func() {
	_, unsubscribe := addWatchSubscription(cb)
	watchMutex.Lock()
	if !isWatching {
		isWatching = true
		go func() {
			interval := time.Millisecond * time.Duration(WatchIntervalMillisecond)
			timer := time.NewTimer(interval)
			defer timer.Stop()
			for {
				select {
				case <-timer.C:
				case <-wakeCheck:
				}
				watchChange()
				timer.Reset(interval)
			}
		}()
	}
	watchMutex.Unlock()

	return unsubscribe
}

var wakeCheck = make(chan struct{}, 1)

// CheckAfterWake asks the existing listener to poll without waiting for its next tick.
func CheckAfterWake() {
	checkPlatformAfterWake()
	watchMutex.Lock()
	active := len(watchList) != 0
	watchMutex.Unlock()
	if active {
		select {
		case wakeCheck <- struct{}{}:
		default:
		}
	}
}

func watchChange() {
	defer func() {
		if err := recover(); err != nil {
			util.GetLogger().Error(context.Background(), fmt.Sprintf("clipboard: watchChange panic: %T", err))
		}
	}()

	if !claimClipboardChange() {
		return
	}

	// Debounce: wait briefly to let the clipboard settle.
	// When the user rapidly copies items, this avoids opening the clipboard
	// while the source application is still writing, reducing lock contention.
	settleStart := time.Now()
	settleChanges := 0
	for {
		time.Sleep(50 * time.Millisecond)
		// If the clipboard changed during the sleep, it means the user is still copying or the source app is still writing.
		// We loop until it settles (no sequence number change for 50ms).
		if !detectClipboardChange() {
			break
		}
		settleChanges++

		// Unblock after maximum 1 second to prevent permanent deadlocks
		// from badly behaving apps that continuously update the clipboard.
		if time.Since(settleStart) > time.Second {
			util.GetLogger().Warn(context.Background(), "clipboard: debounce timeout exceeded, reading anyway")
			break
		}
	}
	if settleChanges > 0 {
		util.GetLogger().Warn(
			context.Background(),
			fmt.Sprintf("clipboard: debounce observed %d additional changes before read (elapsed=%s)", settleChanges, time.Since(settleStart).String()),
		)
	}

	ignoreSensitive := IsIgnoreSensitiveContentEnabled()
	seqBeforeRead := readClipboardSeq()
	if ignoreSensitive && checkClipboardSensitive() {
		util.GetLogger().Info(context.Background(), "clipboard: ignored sensitive or transient clipboard change")
		return
	}

	start := time.Now()
	data, err := readWatchClipboardData()
	if err != nil {
		snapshot := buildWatchSnapshot()
		if snapshot != "" {
			util.GetLogger().Warn(context.Background(), fmt.Sprintf("clipboard: changed but failed to read: %s %s", diagnostic.ErrorKind(err), snapshot))
		} else {
			util.GetLogger().Warn(context.Background(), fmt.Sprintf("clipboard: changed but failed to read: %s", diagnostic.ErrorKind(err)))
		}
		return
	}

	if d := time.Since(start); d > 200*time.Millisecond {
		util.GetLogger().Warn(context.Background(), fmt.Sprintf("clipboard: Read took %s (type=%s)", d.String(), data.GetType()))
	}

	var snapshot *ImageSnapshot
	if imgData, ok := data.(*ImageData); ok {
		snapshot = imgData.Snapshot
	}

	// Guard against TOCTOU when a password manager writes between the pre-read check and read.
	if ignoreSensitive && seqBeforeRead != 0 && readClipboardSeq() != seqBeforeRead && checkClipboardSensitive() {
		if snapshot != nil {
			snapshot.Release()
		}
		util.GetLogger().Info(context.Background(), "clipboard: ignored sensitive or transient clipboard change")
		return
	}

	// Skip this exact secret even when the native clipboard event is delayed.
	if text, ok := data.(*TextData); ok && isPrivateText(text.Text) {
		return
	}

	watchMutex.Lock()
	subscriptions := make([]*watchSubscription, 0, len(watchList))
	for _, subscription := range watchList {
		subscriptions = append(subscriptions, subscription)
	}
	watchMutex.Unlock()

	var (
		enqueued atomic.Int32
		wg       sync.WaitGroup
	)
	for _, subscription := range subscriptions {
		if subscription.pending.Load() >= maxPendingWatchDeliveries {
			util.GetLogger().Warn(context.Background(), "clipboard: subscriber queue full, dropping change notification")
			continue
		}
		subscription.pending.Add(1)
		enqueued.Add(1)
		wg.Add(1)
		// Slow helpers may span multiple clipboard changes. Preserve observation order per subscriber.
		previous := subscription.delivered
		delivered := make(chan struct{})
		subscription.delivered = delivered
		go func(subscription *watchSubscription, previous <-chan struct{}, delivered chan struct{}) {
			defer wg.Done()
			defer subscription.pending.Add(-1)
			defer close(delivered)
			if previous != nil {
				<-previous
			}
			defer func() {
				if failure := recover(); failure != nil {
					util.GetLogger().Error(context.Background(), fmt.Sprintf("clipboard: callback panic: %T", failure))
				}
			}()
			subscription.call(data)
		}(subscription, previous, delivered)
	}
	if snapshot != nil {
		if enqueued.Load() == 0 {
			snapshot.Release()
		} else {
			go func() {
				wg.Wait()
				snapshot.Release()
			}()
		}
	}
}

var privateTextDigest atomic.Pointer[[sha256.Size]byte]

// WriteMarkedText requires native privacy markers as well as local watcher suppression.
func WriteMarkedText(text string, concealed, transient bool) error {
	if !concealed && !transient {
		return WriteText(text)
	}
	digest := sha256.Sum256([]byte(text))
	privateTextDigest.Store(&digest)
	beginSelfWrite()
	if err := writeMarkedText(text, concealed, transient); err != nil {
		return err
	}
	endSelfWrite()
	return nil
}

// WritePrivateText avoids publishing a copied secret to Wox history and plugin watchers.
func WritePrivateText(text string) error {
	digest := sha256.Sum256([]byte(text))
	privateTextDigest.Store(&digest)
	return WriteText(text)
}

func isPrivateText(text string) bool {
	digest := privateTextDigest.Load()
	return digest != nil && *digest == sha256.Sum256([]byte(text))
}

func WriteText(text string) error {
	return Write(&TextData{
		Text: text,
	})
}

// ReadText returns clipboard text when a text format is present.
// Office and browser copies often also advertise a bitmap preview; those must
// not hide the text, so this reads CF_UNICODETEXT / equivalent directly.
// An empty clipboard or a text-less image/file payload returns "" + nil.
func ReadText() (string, error) {
	text, err := readText()
	if err != nil {
		if errors.Is(err, noDataErr) {
			return "", nil
		}
		return "", err
	}
	return text, nil
}

// ReadTextRequired distinguishes an unavailable text format from an empty text value.
func ReadTextRequired() (string, error) {
	return readText()
}

// ReadFilePaths returns copied filesystem paths, or nil when the clipboard has none.
func ReadFilePaths() ([]string, error) {
	paths, err := readFilePaths()
	if err != nil {
		if errors.Is(err, noDataErr) {
			return nil, nil
		}
		return nil, err
	}
	return paths, nil
}

// ReadImage returns a clipboard bitmap when PNG/DIB data is present.
// Text or file formats that travel with a screenshot do not hide the image.
func ReadImage() (image.Image, error) {
	img, err := readImage()
	if err != nil {
		if errors.Is(err, noDataErr) {
			return nil, nil
		}
		return nil, err
	}
	return img, nil
}

type TextData struct {
	Text string
}

func (t *TextData) GetType() Type {
	return ClipboardTypeText
}

func (t *TextData) String() string {
	return t.Text
}

func (t *TextData) MarshalJSON() ([]byte, error) {
	var mapData = make(map[string]string)
	mapData["text"] = t.Text
	mapData["type"] = string(t.GetType())
	return json.Marshal(mapData)
}

func (t *TextData) UnmarshalJSON(data []byte) error {
	var mapData = make(map[string]string)
	err := json.Unmarshal(data, &mapData)
	if err != nil {
		return err
	}

	t.Text = mapData["text"]
	return nil
}

type FilePathData struct {
	FilePaths []string
}

func (f *FilePathData) GetType() Type {
	return ClipboardTypeFile
}

func (f *FilePathData) String() string {
	return strings.Join(f.FilePaths, ";")
}

func (f *FilePathData) MarshalJSON() ([]byte, error) {
	var mapData = make(map[string]string)
	mapData["filePaths"] = strings.Join(f.FilePaths, "``")
	mapData["type"] = string(f.GetType())
	return json.Marshal(mapData)
}

func (f *FilePathData) UnmarshalJSON(data []byte) error {
	var mapData = make(map[string]string)
	err := json.Unmarshal(data, &mapData)
	if err != nil {
		return err
	}

	f.FilePaths = strings.Split(mapData["filePaths"], "``")
	return nil
}

type ImageData struct {
	Snapshot *ImageSnapshot
	Image    image.Image
}

func (i *ImageData) GetType() Type {
	return ClipboardTypeImage
}

func (i *ImageData) Bounds() image.Rectangle {
	if i.Snapshot != nil {
		return i.Snapshot.Bounds()
	}
	if i.Image != nil {
		return i.Image.Bounds()
	}
	return image.Rectangle{}
}

// pixels materializes a watched image only for callers that explicitly need the raster.
func (i *ImageData) pixels() (image.Image, error) {
	if i.Snapshot != nil {
		return i.Snapshot.Decode(0)
	}
	if i.Image == nil {
		return nil, noDataErr
	}
	return i.Image, nil
}

func (i *ImageData) String() string {
	b := i.Bounds()
	return fmt.Sprintf("image(%dx%d)", b.Dx(), b.Dy())
}

func (i *ImageData) MarshalJSON() ([]byte, error) {
	img, err := i.pixels()
	if err != nil {
		return nil, err
	}
	buf := new(bytes.Buffer)
	if err := png.Encode(buf, img); err != nil {
		return nil, err
	}
	return json.Marshal(base64.StdEncoding.EncodeToString(buf.Bytes()))
}

func (i *ImageData) UnmarshalJSON(data []byte) error {
	var base64ImgData string
	unmarshalErr := json.Unmarshal(data, &base64ImgData)
	if unmarshalErr != nil {
		return unmarshalErr
	}

	decodeBytes, err := base64.StdEncoding.DecodeString(base64ImgData)
	if err != nil {
		return err
	}

	img, decodeErr := png.Decode(bytes.NewReader(decodeBytes))
	if decodeErr != nil {
		return decodeErr
	}

	i.Image, i.Snapshot = img, nil
	return nil
}
