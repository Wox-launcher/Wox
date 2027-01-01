//go:build linux

package clipboard

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	"image/png"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"wox/util"
	"wox/util/gnomeshell"
)

const (
	portalMimeTextUTF8              = "text/plain;charset=utf-8"
	portalMimeTextPlain             = "text/plain"
	portalMimeURIList               = "text/uri-list"
	portalMimePNG                   = "image/png"
	linuxSensitiveMimeType          = "x-kde-passwordManagerHint"
	linuxSensitiveFingerprint       = "sensitive"
	linuxClipboardNoDataLogInterval = 30 * time.Second
	dataControlCacheDuration        = 100 * time.Millisecond
)

// linuxClipboard is one desktop-session backend. Selection happens once so
// X11 sessions never probe portal or Wayland data-control.
type linuxClipboard interface {
	name() string
	readContentType() Type
	readText() (string, error)
	readFilePaths() ([]string, error)
	readImageSnapshot() (*ImageSnapshot, error)
	writeText(text string) error
	writeFilePaths(paths []string) error
	writeImageBytes(pngData []byte) error
	isChanged() bool
	isSensitive() bool
	watchSnapshot() string
}

var (
	linuxBackendOnce sync.Once
	linuxBackend     linuxClipboard
	dataControlMu    sync.Mutex
	linuxDataControl struct {
		latest      dataControlSelection
		fingerprint string
		capturedAt  time.Time
		lastNoData  time.Time
		activeLog   bool
	}
)

func linuxClipboardBackend() linuxClipboard {
	linuxBackendOnce.Do(func() {
		linuxBackend = selectLinuxClipboard()
		util.GetLogger().Info(util.NewTraceContext(), fmt.Sprintf("clipboard: Linux backend selected: %s", linuxBackend.name()))
	})
	return linuxBackend
}

func selectLinuxClipboard() linuxClipboard {
	return selectLinuxClipboardFor(
		util.IsLinuxWaylandSession(),
		util.IsKDEDesktopSession(),
		util.IsGnomeDesktopSession() || gnomeshell.Present(),
		util.IsHyprlandSession(),
	)
}

// selectLinuxClipboardFor picks a backend from session facts without probing
// protocols or requesting desktop permissions. Every X11 desktop uses X11.
func selectLinuxClipboardFor(wayland, kde, gnome, hyprland bool) linuxClipboard {
	if wayland {
		if kde {
			return newKDEWaylandClipboard()
		}
		if gnome {
			return newGnomeWaylandClipboard()
		}
		if hyprland {
			return newHyprlandClipboard()
		}
		return newWaylandClipboard()
	}
	return newX11Clipboard()
}

func readClipboardContentType() Type {
	return linuxClipboardBackend().readContentType()
}

func readText() (string, error) {
	return linuxClipboardBackend().readText()
}

func readFilePaths() ([]string, error) {
	return linuxClipboardBackend().readFilePaths()
}

func readImageSnapshot() (*ImageSnapshot, error) {
	return linuxClipboardBackend().readImageSnapshot()
}

func readWatchImageSnapshot() (*ImageSnapshot, error) {
	return readImageSnapshot()
}

// Linux has no OS-level clipboard sequence counter (expectedSeq == 0), so conditional
// writers delegate directly to the unconditional platform writers.
func writeTextDataIfSequence(text string, _ uint64) error {
	return writeTextData(text)
}

func writeFilePathsIfSequence(filePaths []string, _ uint64) error {
	return writeFilePaths(filePaths)
}

func writeImageDataIfSequence(img image.Image, _ uint64) error {
	return writeImageData(img)
}

func writeImageBytesIfSequence(pngData []byte, dibData []byte, _ uint64) error {
	return writeImageBytes(pngData, dibData)
}

func writeAnimatedGIFFileIfSequence(filePath string, _ uint64) error {
	return writeAnimatedGIFFile(filePath)
}

func writeTextData(text string) error {
	if err := linuxClipboardBackend().writeText(text); err != nil {
		return err
	}
	invalidateDataControlCache()
	return nil
}

func writeFilePaths(filePaths []string) error {
	if err := linuxClipboardBackend().writeFilePaths(filePaths); err != nil {
		return err
	}
	invalidateDataControlCache()
	return nil
}

// A focused image writer transfers ownership through the active UI window.
type focusedImageWriter interface {
	writeFocusedImageFile(path string) error
}

// ImageWriteRequiresFocus follows the selected backend, including X11 sessions on Wayland-capable desktops.
func ImageWriteRequiresFocus() bool {
	_, focused := linuxClipboardBackend().(focusedImageWriter)
	return focused
}

// writePNGFile gives window-owned backends the existing file and byte transports the original PNG.
func writePNGFile(path string, _ []byte) error {
	if writer, ok := linuxClipboardBackend().(focusedImageWriter); ok {
		if err := writer.writeFocusedImageFile(path); err != nil {
			return err
		}
		invalidateDataControlCache()
		return nil
	}
	payload, err := loadEncodedPNG(path)
	if err != nil {
		return err
	}
	return writeImageBytes(payload.png, nil)
}

func writeImageData(img image.Image) error {
	if img == nil {
		return errors.New("clipboard: image is nil")
	}
	buf := new(bytes.Buffer)
	if err := png.Encode(buf, img); err != nil {
		return fmt.Errorf("clipboard: failed to encode image to PNG: %w", err)
	}
	return writeImageBytes(buf.Bytes(), nil)
}

func writeImageBytes(pngData []byte, dibData []byte) error {
	if len(pngData) == 0 {
		return errors.New("clipboard: PNG data is empty")
	}
	if err := linuxClipboardBackend().writeImageBytes(pngData); err != nil {
		return err
	}
	invalidateDataControlCache()
	return nil
}

func writeAnimatedGIFFile(filePath string) error {
	filePath = strings.TrimSpace(filePath)
	if filePath == "" {
		return errors.New("clipboard: gif file path is empty")
	}

	gifData, err := os.ReadFile(filePath)
	if err != nil {
		return fmt.Errorf("clipboard: read gif file: %w", err)
	}
	if !isGIFBytes(gifData) {
		return errors.New("clipboard: file is not a GIF")
	}

	if bin, lookErr := exec.LookPath("wl-copy"); lookErr == nil {
		cmd := exec.Command(bin, "--type", "image/gif", "--")
		cmd.Stdin = bytes.NewReader(gifData)
		if runErr := cmd.Run(); runErr == nil {
			invalidateDataControlCache()
			return nil
		}
	}

	if bin, lookErr := exec.LookPath("xclip"); lookErr == nil {
		cmd := exec.Command(bin, "-selection", "clipboard", "-t", "image/gif", "-i", filePath)
		if runErr := cmd.Run(); runErr == nil {
			invalidateDataControlCache()
			return nil
		}
	}

	return writeFilePaths([]string{filePath})
}

// invalidateDataControlCache prevents a successful local write from being hidden by an earlier snapshot.
func invalidateDataControlCache() {
	dataControlMu.Lock()
	linuxDataControl.capturedAt = time.Time{}
	dataControlMu.Unlock()
}

func isClipboardChanged() bool {
	return linuxClipboardBackend().isChanged()
}

func isClipboardSensitive() bool {
	return linuxClipboardBackend().isSensitive()
}

func isLinuxSensitiveMimeTypes(mimeTypes []string) bool {
	return portalMimeTypesContain(mimeTypes, linuxSensitiveMimeType)
}

func readClipboardSequenceNumber() uint64 {
	return 0
}

func platformRevisionSupported() bool {
	return linuxClipboardBackend() != nil
}

func buildWatchSnapshot() string {
	return linuxClipboardBackend().watchSnapshot()
}

func checkPlatformAfterWake() {
	if wakeable, ok := linuxClipboardBackend().(interface{ checkAfterWake() }); ok {
		wakeable.checkAfterWake()
	}
}

func defaultIgnoredApplications() []DefaultIgnoredApp {
	return nil
}

func dataControlReadContentType() Type {
	selection, err := readDataControlSelectionLocked(true, false)
	if err != nil {
		return ""
	}
	return dataControlSelectionContentType(selection)
}

func dataControlReadText() (string, error) {
	selection, err := readDataControlSelectionLocked(true, false)
	if err != nil {
		return "", err
	}
	if dataControlSelectionContentType(selection) != ClipboardTypeText {
		return "", noDataErr
	}
	text := strings.TrimRight(string(selection.data), "\x00")
	if text == "" {
		return "", noDataErr
	}
	return text, nil
}

func dataControlReadFilePaths() ([]string, error) {
	selection, err := readDataControlSelectionLocked(true, false)
	if err != nil {
		return nil, err
	}
	if dataControlSelectionContentType(selection) != ClipboardTypeFile {
		return nil, noDataErr
	}
	paths := parsePortalURIList(string(selection.data))
	if len(paths) == 0 {
		return nil, noDataErr
	}
	return paths, nil
}

func dataControlReadImageSnapshot() (*ImageSnapshot, error) {
	selection, err := readDataControlSelectionLocked(true, false)
	if err != nil {
		return nil, err
	}
	if dataControlSelectionContentType(selection) != ClipboardTypeImage {
		return nil, noDataErr
	}
	return encodedImageSnapshot(selection.data)
}

func dataControlIsChanged() bool {
	skipSensitive := IsIgnoreSensitiveContentEnabled()
	selection, err := readDataControlSelectionLocked(true, skipSensitive)
	if err != nil {
		logLinuxDataControlNoDataLocked(err)
		return false
	}
	fingerprint := linuxSensitiveFingerprint
	if !(skipSensitive && selection.sensitive) {
		fingerprint = selection.mimeType + ":" + hashLinuxClipboardBytes(selection.data)
	}
	dataControlMu.Lock()
	defer dataControlMu.Unlock()
	if fingerprint == linuxDataControl.fingerprint {
		return false
	}
	linuxDataControl.fingerprint = fingerprint
	if !linuxDataControl.activeLog {
		linuxDataControl.activeLog = true
		util.GetLogger().Info(util.NewTraceContext(), "clipboard: Linux ext-data-control-v1 backend active")
	}
	return (skipSensitive && selection.sensitive) || dataControlSelectionContentType(selection) != ""
}

func dataControlIsSensitive() bool {
	sensitive, err := isDataControlSelectionSensitive()
	return err == nil && sensitive
}

func dataControlWatchSnapshot() string {
	selection, err := readDataControlSelectionLocked(false, true)
	if err != nil {
		return fmt.Sprintf("backend=ext-data-control-v1 error=%s", err.Error())
	}
	if selection.sensitive {
		return "backend=ext-data-control-v1 sensitive=true"
	}
	return fmt.Sprintf(
		"backend=ext-data-control-v1 type=%s mime=%s bytes=%d",
		dataControlSelectionContentType(selection),
		selection.mimeType,
		len(selection.data),
	)
}

// readDataControlSelectionLocked only reuses snapshots for diagnostics. Clipboard
// reads must refresh because another process can change the selection at any time.
func readDataControlSelectionLocked(force bool, skipSensitive bool) (dataControlSelection, error) {
	dataControlMu.Lock()
	defer dataControlMu.Unlock()

	if !force && !linuxDataControl.capturedAt.IsZero() && time.Since(linuxDataControl.capturedAt) < dataControlCacheDuration {
		if linuxDataControl.latest.sensitive {
			if skipSensitive {
				return dataControlSelection{sensitive: true}, nil
			}
		} else if linuxDataControl.latest.mimeType == "" {
			return dataControlSelection{}, noDataErr
		} else {
			return linuxDataControl.latest, nil
		}
	}

	selection, err := readDataControlSelectionSkipSensitive(skipSensitive)
	linuxDataControl.capturedAt = time.Now()
	if err != nil {
		linuxDataControl.latest = dataControlSelection{}
		return dataControlSelection{}, err
	}
	linuxDataControl.latest = selection
	return selection, nil
}

func logLinuxDataControlNoDataLocked(err error) {
	dataControlMu.Lock()
	defer dataControlMu.Unlock()

	now := time.Now()
	if !linuxDataControl.lastNoData.IsZero() && now.Sub(linuxDataControl.lastNoData) < linuxClipboardNoDataLogInterval {
		return
	}
	linuxDataControl.lastNoData = now
	util.GetLogger().Info(util.NewTraceContext(), fmt.Sprintf("clipboard: Linux data-control watcher sees no readable clipboard content: %v", err))
}

func dataControlSelectionContentType(selection dataControlSelection) Type {
	switch {
	case strings.EqualFold(selection.mimeType, portalMimeURIList):
		return ClipboardTypeFile
	case strings.EqualFold(selection.mimeType, portalMimePNG):
		return ClipboardTypeImage
	case strings.EqualFold(selection.mimeType, portalMimeTextUTF8),
		strings.EqualFold(selection.mimeType, portalMimeTextPlain),
		strings.EqualFold(selection.mimeType, "UTF8_STRING"):
		return ClipboardTypeText
	default:
		return ""
	}
}

func portalMimeTypesContentType(mimeTypes []string) Type {
	if portalMimeTypesContain(mimeTypes, portalMimeURIList) {
		return ClipboardTypeFile
	}
	if portalMimeTypesContain(mimeTypes, portalMimePNG) {
		return ClipboardTypeImage
	}
	if choosePortalMimeType(mimeTypes, portalMimeTextUTF8, portalMimeTextPlain, "UTF8_STRING", "STRING", "TEXT") != "" {
		return ClipboardTypeText
	}
	return ""
}

func choosePortalMimeType(mimeTypes []string, candidates ...string) string {
	for _, candidate := range candidates {
		if portalMimeTypesContain(mimeTypes, candidate) {
			return candidate
		}
	}
	return ""
}

func portalMimeTypesContain(mimeTypes []string, target string) bool {
	for _, mimeType := range mimeTypes {
		if strings.EqualFold(strings.TrimSpace(mimeType), target) {
			return true
		}
	}
	return false
}

func parsePortalURIList(uriList string) []string {
	lines := strings.Split(uriList, "\n")
	paths := make([]string, 0, len(lines))
	for _, line := range lines {
		line = strings.TrimSpace(strings.TrimRight(line, "\r"))
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		parsed, err := url.Parse(line)
		if err != nil || parsed.Scheme != "file" {
			continue
		}
		path, err := url.PathUnescape(parsed.Path)
		if err != nil || path == "" {
			continue
		}
		paths = append(paths, path)
	}
	return paths
}

// buildPortalURIListPayload encodes local file paths using the text/uri-list format expected by portals.
func buildPortalURIListPayload(filePaths []string) ([]byte, error) {
	uris := make([]string, 0, len(filePaths))
	for _, filePath := range filePaths {
		trimmedPath := strings.TrimSpace(filePath)
		if trimmedPath == "" {
			continue
		}

		absolutePath, err := filepath.Abs(trimmedPath)
		if err != nil {
			return nil, fmt.Errorf("clipboard: failed to make file path absolute %q: %w", trimmedPath, err)
		}
		uri := url.URL{
			Scheme: "file",
			Path:   filepath.Clean(absolutePath),
		}
		uris = append(uris, uri.String())
	}

	if len(uris) == 0 {
		return nil, errors.New("clipboard: file paths are empty")
	}

	return []byte(strings.Join(uris, "\r\n") + "\r\n"), nil
}

func hashLinuxClipboardBytes(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// Backends with revision-bound transfers can guard the complete history read.
func readPlatformHistory() (Data, error) {
	if reader, ok := linuxClipboardBackend().(interface{ readHistory() (Data, error) }); ok {
		return reader.readHistory()
	}
	return readClipboardData(true)
}
