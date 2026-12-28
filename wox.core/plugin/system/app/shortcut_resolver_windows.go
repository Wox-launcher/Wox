package app

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"unicode/utf8"
	"wox/util/diagnostic"

	"github.com/go-ole/go-ole"
	"github.com/go-ole/go-ole/oleutil"

	"wox/util"
)

const (
	oleSFalse       = 0x00000001
	rpcEChangedMode = 0x80010106

	// wscriptArgumentsTruncationLength is the character count at which
	// WScript.Shell silently truncates the Arguments property without error.
	wscriptArgumentsTruncationLength = 1023
)

var (
	shortcutNativeSuccessCount atomic.Int64
	shortcutFallbackCount      atomic.Int64
	shortcutTargets            = newShortcutTargetResolver()
)

// shortcutLaunchInfo carries the launch-affecting fields readable through WScript.Shell.
// It identifies duplicate shortcuts for display deduplication only; launching still
// goes through the original .lnk so Shell activation semantics are preserved.
type shortcutLaunchInfo struct {
	targetPath       string
	arguments        string
	workingDirectory string
	// incomplete marks a best-effort Arguments/WorkingDirectory read failure. The
	// target remains usable, but such a launch must not gain a duplicate identity.
	incomplete bool
}

type shortcutTargetCacheEntry struct {
	shortcutLaunchInfo
	modifiedUnixNano int64
	size             int64
}

type shortcutTargetResolver struct {
	mutex   sync.RWMutex
	entries map[string]shortcutTargetCacheEntry
}

func newShortcutTargetResolver() *shortcutTargetResolver {
	return &shortcutTargetResolver{entries: make(map[string]shortcutTargetCacheEntry)}
}

// resolveShortcutTarget reuses the target until the shortcut file changes.
func resolveShortcutTarget(ctx context.Context, shortcutPath string) (string, error) {
	launch, err := shortcutTargets.resolve(ctx, shortcutPath, readShortcutLaunchUncached)
	if err != nil {
		return "", err
	}
	return launch.targetPath, nil
}

// resolveShortcutLaunch reuses target, arguments, and working directory until the shortcut file changes.
func resolveShortcutLaunch(ctx context.Context, shortcutPath string) (shortcutLaunchInfo, error) {
	return shortcutTargets.resolve(ctx, shortcutPath, readShortcutLaunchUncached)
}

// resolve avoids recreating WScript.Shell during the per-second running-app refresh.
func (r *shortcutTargetResolver) resolve(ctx context.Context, shortcutPath string, load func(context.Context, string) (shortcutLaunchInfo, error)) (shortcutLaunchInfo, error) {
	fileInfo, statErr := os.Stat(shortcutPath)
	if statErr != nil {
		return load(ctx, shortcutPath)
	}

	cacheKey := strings.ToLower(filepath.Clean(shortcutPath))
	r.mutex.RLock()
	entry, cached := r.entries[cacheKey]
	r.mutex.RUnlock()
	if cached && entry.modifiedUnixNano == fileInfo.ModTime().UnixNano() && entry.size == fileInfo.Size() {
		return entry.shortcutLaunchInfo, nil
	}

	launch, err := load(ctx, shortcutPath)
	if err != nil {
		return shortcutLaunchInfo{}, err
	}
	r.mutex.Lock()
	r.entries[cacheKey] = shortcutTargetCacheEntry{
		shortcutLaunchInfo: launch,
		modifiedUnixNano:   fileInfo.ModTime().UnixNano(),
		size:               fileInfo.Size(),
	}
	r.mutex.Unlock()
	return launch, nil
}

// readShortcutLaunchUncached resolves a Windows shortcut's launch fields using in-process COM APIs.
// TargetPath stays strict so target-only callers keep their previous contract; Arguments and
// WorkingDirectory are best-effort, marking the launch incomplete instead of failing resolution.
func readShortcutLaunchUncached(ctx context.Context, shortcutPath string) (shortcutLaunchInfo, error) {
	dispatch, cleanup, err := openWScriptShortcut(shortcutPath)
	if err != nil {
		return shortcutLaunchInfo{}, err
	}
	defer cleanup()

	target, err := readShortcutPropertyValue(dispatch, "TargetPath", true)
	if err != nil {
		return shortcutLaunchInfo{}, err
	}
	if strings.TrimSpace(target) == "" {
		// Shell namespace links can legitimately have no filesystem target.
		// Revisit them when the shortcut changes instead of retrying each scan.
		return shortcutLaunchInfo{}, fmt.Errorf("%w: shortcut target is empty", errSkipAppIndexing)
	}
	recordShortcutResolution(ctx, "native", shortcutPath)

	launch := shortcutLaunchInfo{targetPath: filepath.Clean(target)}
	if arguments, readErr := readShortcutPropertyValue(dispatch, "Arguments", false); readErr != nil {
		launch.incomplete = true
	} else {
		launch.arguments = arguments
		// WScript.Shell silently truncates Arguments at 1,023 characters without
		// reporting an error, so longer values cannot prove two launches identical.
		if utf8.RuneCountInString(arguments) >= wscriptArgumentsTruncationLength {
			launch.incomplete = true
		}
	}
	if workingDirectory, readErr := readShortcutPropertyValue(dispatch, "WorkingDirectory", true); readErr != nil {
		launch.incomplete = true
	} else {
		launch.workingDirectory = workingDirectory
	}
	return launch, nil
}

// readShortcutPropertyUncached reads metadata without launching or saving the shortcut.
func readShortcutPropertyUncached(ctx context.Context, shortcutPath, property string) (string, error) {
	properties, err := readShortcutPropertiesUncached(ctx, shortcutPath, property)
	if err != nil {
		return "", err
	}
	return properties[property], nil
}

// readShortcutPropertiesUncached reads several shortcut properties in one WScript.Shell session
// without launching or saving the shortcut. Any property failure fails the whole read.
func readShortcutPropertiesUncached(ctx context.Context, shortcutPath string, properties ...string) (map[string]string, error) {
	dispatch, cleanup, err := openWScriptShortcut(shortcutPath)
	if err != nil {
		return nil, err
	}
	defer cleanup()

	values := make(map[string]string, len(properties))
	for _, property := range properties {
		value, err := readShortcutPropertyValue(dispatch, property, true)
		if err != nil {
			return nil, err
		}
		values[property] = value
	}
	return values, nil
}

// readShortcutPropertyValue reads one shortcut property from an open dispatch,
// trimming whitespace only when trim is set. Arguments must stay raw: leading and
// trailing spaces are launch-significant, and the strict launch key preserves them.
func readShortcutPropertyValue(dispatch *ole.IDispatch, property string, trim bool) (string, error) {
	variant, err := oleutil.GetProperty(dispatch, property)
	if err != nil {
		return "", fmt.Errorf("read %s property failed: %w", property, err)
	}
	defer variant.Clear()
	value := variant.ToString()
	if trim {
		value = strings.TrimSpace(value)
	}
	return value, nil
}

// openWScriptShortcut locks the calling thread, initializes COM, and creates the shortcut dispatch.
// The returned cleanup releases everything in reverse order and must run on the same goroutine.
func openWScriptShortcut(shortcutPath string) (*ole.IDispatch, func(), error) {
	runtime.LockOSThread()
	session := &wscriptShortcutSession{}
	cleanup := session.close

	if err := ole.CoInitializeEx(0, ole.COINIT_APARTMENTTHREADED); err != nil {
		if oleErr, ok := err.(*ole.OleError); ok {
			switch oleErr.Code() {
			case ole.S_OK, oleSFalse:
				session.initialized = true
			case rpcEChangedMode:
				// COM already initialized with different concurrency model; continue without reinitializing.
			default:
				cleanup()
				return nil, nil, fmt.Errorf("CoInitializeEx failed: %w", err)
			}
		} else {
			cleanup()
			return nil, nil, fmt.Errorf("CoInitializeEx failed: %w", err)
		}
	} else {
		session.initialized = true
	}

	unknown, err := oleutil.CreateObject("WScript.Shell")
	if err != nil {
		cleanup()
		return nil, nil, fmt.Errorf("create WScript.Shell COM object: %w", err)
	}
	session.unknown = unknown

	shellDispatch, err := unknown.QueryInterface(ole.IID_IDispatch)
	if err != nil {
		cleanup()
		return nil, nil, fmt.Errorf("query IDispatch from WScript.Shell: %w", err)
	}
	session.shellDispatch = shellDispatch

	shortcutVariant, err := oleutil.CallMethod(shellDispatch, "CreateShortcut", shortcutPath)
	if err != nil {
		cleanup()
		return nil, nil, fmt.Errorf("CreateShortcut call failed: %w", err)
	}
	session.shortcutVariant = shortcutVariant

	shortcutDispatch := shortcutVariant.ToIDispatch()
	if shortcutDispatch == nil {
		cleanup()
		return nil, nil, fmt.Errorf("shortcut IDispatch is nil")
	}

	// Attempt to resolve the shortcut in-place; ignore failures because not all shortcuts require it.
	if _, callErr := oleutil.CallMethod(shortcutDispatch, "Resolve", 0); callErr != nil {
		// Some shortcuts may not implement Resolve; treat as non-fatal.
	}

	return shortcutDispatch, cleanup, nil
}

// wscriptShortcutSession owns one locked-thread WScript.Shell shortcut session and its release order.
type wscriptShortcutSession struct {
	unknown         *ole.IUnknown
	shellDispatch   *ole.IDispatch
	shortcutVariant *ole.VARIANT
	initialized     bool
	closed          bool
}

// close releases session resources in reverse acquisition order; it runs at most once.
func (s *wscriptShortcutSession) close() {
	if s.closed {
		return
	}
	s.closed = true
	if s.shortcutVariant != nil {
		s.shortcutVariant.Clear()
	}
	if s.shellDispatch != nil {
		s.shellDispatch.Release()
	}
	if s.unknown != nil {
		s.unknown.Release()
	}
	if s.initialized {
		ole.CoUninitialize()
	}
	runtime.UnlockOSThread()
}

func recordShortcutResolution(ctx context.Context, mode string, shortcutPath string) {
	var native, fallback int64
	switch mode {
	case "native":
		native = shortcutNativeSuccessCount.Add(1)
		fallback = shortcutFallbackCount.Load()
	case "fallback":
		fallback = shortcutFallbackCount.Add(1)
		native = shortcutNativeSuccessCount.Load()
	default:
		native = shortcutNativeSuccessCount.Load()
		fallback = shortcutFallbackCount.Load()
	}

	total := native + fallback

	// Always log fallbacks. For native successes, sample the log to avoid noise.
	if mode == "fallback" || total <= 10 || native%100 == 0 {
		util.GetLogger().Debug(ctx, fmt.Sprintf("shortcut resolution stats: total=%d native=%d fallback=%d mode=%s pathKind=%s", total, native, fallback, mode, diagnostic.PathKind(shortcutPath)))
	}
}
