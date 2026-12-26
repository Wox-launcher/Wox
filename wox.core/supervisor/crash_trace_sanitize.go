package supervisor

import (
	"path"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"unicode"
)

type crashSanitizeRegexSet struct {
	signalNamePattern               *regexp.Regexp
	goVersionPattern                *regexp.Regexp
	osVersionPattern                *regexp.Regexp
	hexOffsetPattern                *regexp.Regexp
	excTypePattern                  *regexp.Regexp
	ipsSubtypeTokenPattern          *regexp.Regexp
	ntStatusReasonPattern           *regexp.Regexp
	releaseVersionPattern           *regexp.Regexp
	runtimeIndexOutOfRangePattern   *regexp.Regexp
	runtimeSliceBoundsPattern       *regexp.Regexp
	runtimeSliceToArrayPattern      *regexp.Regexp
	fatalGoroutineStackLimitPattern *regexp.Regexp
}

var crashSanitizePatterns = sync.OnceValue(func() crashSanitizeRegexSet {
	return crashSanitizeRegexSet{
		signalNamePattern:               regexp.MustCompile(`^SIG[A-Z0-9]{1,15}$`),
		goVersionPattern:                regexp.MustCompile(`^go[0-9]{1,2}\.[0-9]{1,3}(\.[0-9]{1,3})?([a-z0-9.-]{0,20})?$`),
		osVersionPattern:                regexp.MustCompile(`^[A-Za-z0-9 ._()-]{1,64}$`),
		hexOffsetPattern:                regexp.MustCompile(`^\+0x[0-9a-fA-F]{1,16}$`),
		excTypePattern:                  regexp.MustCompile(`^EXC_[A-Z0-9_]{1,40}$`),
		ipsSubtypeTokenPattern:          regexp.MustCompile(`^[A-Z0-9_]{3,48}$`),
		ntStatusReasonPattern:           regexp.MustCompile(`^(?:[A-Z0-9_]{3,48} \()?0x[0-9A-Fa-f]{8}\)?$`),
		releaseVersionPattern:           regexp.MustCompile(`^[0-9]{1,5}\.[0-9]{1,5}\.[0-9]{1,5}(-(alpha|beta|rc)\.[0-9]{1,5})?$`),
		runtimeIndexOutOfRangePattern:   regexp.MustCompile(`^index out of range \[-?\d+\] with length \d+$`),
		runtimeSliceBoundsPattern:       regexp.MustCompile(`^slice bounds out of range \[\d*:\d*(?::\d*)?\](?: with (?:length|capacity) \d+)?$`),
		runtimeSliceToArrayPattern:      regexp.MustCompile(`^cannot convert slice with length \d+ to array or pointer to array with length \d+$`),
		fatalGoroutineStackLimitPattern: regexp.MustCompile(`^runtime: goroutine stack exceeds \d+-byte limit$`),
	}
})

var allowedRuntimeExactErrors = map[string]struct{}{
	"invalid memory address or nil pointer dereference": {},
	"integer divide by zero":                            {},
	"integer overflow":                                  {},
	"invalid slice index":                               {},
	"makeslice: len out of range":                       {},
	"makeslice: cap out of range":                       {},
	"makeslicecopy: len out of range":                   {},
	"makemap: size out of range":                        {},
	"makechan: size out of range":                       {},
	"negative shift amount":                             {},
	"shift of negative count":                           {},
	"go of nil func value":                              {},
	"send on closed channel":                            {},
	"close of closed channel":                           {},
	"close of nil channel":                              {},
	"assignment to entry in nil map":                    {},
	"floating point error":                              {},
	"stack overflow":                                    {},
	"index out of range":                                {},
	"slice bounds out of range":                         {},
	"growslice: len out of range":                       {},
	"interface conversion (nil)":                        {},
	"interface conversion":                              {},
	"hash of unhashable type":                           {},
	"comparing uncomparable type":                       {},
}

var allowedStdlibExactPanics = map[string]struct{}{
	"sync: negative WaitGroup counter":                            {},
	"sync: WaitGroup is reused before previous Wait has returned": {},
	"sync: WaitGroup misuse: Add called concurrently with Wait":   {},
	"sync: unlock of unlocked mutex":                              {},
	"sync: Unlock of unlocked RWMutex":                            {},
	"sync: RUnlock of unlocked RWMutex":                           {},
	"send on closed channel":                                      {},
	"close of closed channel":                                     {},
	"close of nil channel":                                        {},
	"assignment to entry in nil map":                              {},
}

var allowedExactFatalErrors = map[string]struct{}{
	"concurrent map writes":                                            {},
	"concurrent map read and map write":                                {},
	"concurrent map iteration and map write":                           {},
	"all goroutines are asleep - deadlock!":                            {},
	"unexpected signal during runtime execution":                       {},
	"stack overflow":                                                   {},
	"out of memory":                                                    {},
	"runtime: out of memory":                                           {},
	"sync: unlock of unlocked mutex":                                   {},
	"sync: Unlock of unlocked RWMutex":                                 {},
	"sync: RUnlock of unlocked RWMutex":                                {},
	"found bad pointer in Go heap":                                     {},
	"bad g in signal handler":                                          {},
	"morestack on g0":                                                  {},
	"checkptr: pointer arithmetic result points to invalid allocation": {},
	"cgo argument has Go pointer to unpinned Go pointer":               {},
	"cgo callback before cgo call":                                     {},
}

var canonicalSignalReasons = map[string]string{
	"SIGSEGV": "SIGSEGV: segmentation violation",
	"SIGBUS":  "SIGBUS: bus error",
	"SIGABRT": "SIGABRT: abort",
	"SIGILL":  "SIGILL: illegal instruction",
	"SIGFPE":  "SIGFPE: floating point exception",
	"SIGTRAP": "SIGTRAP: trace/breakpoint trap",
	"SIGSYS":  "SIGSYS: bad system call",
	"SIGQUIT": "SIGQUIT: quit",
	"SIGKILL": "SIGKILL: killed",
	"SIGTERM": "SIGTERM: terminated",
	"SIGPIPE": "SIGPIPE: broken pipe",
}

var allowedStdlibTopPackages = map[string]struct{}{
	"archive": {}, "bufio": {}, "bytes": {}, "cgo": {}, "cmp": {}, "compress": {},
	"context": {}, "crypto": {}, "database": {}, "debug": {}, "embed": {}, "encoding": {},
	"errors": {}, "expvar": {}, "flag": {}, "fmt": {}, "hash": {}, "html": {},
	"image": {}, "internal": {}, "io": {}, "iter": {}, "log": {}, "maps": {},
	"math": {}, "mime": {}, "net": {}, "os": {}, "path": {}, "reflect": {},
	"regexp": {}, "runtime": {}, "slices": {}, "sort": {}, "strconv": {}, "strings": {},
	"structs": {}, "sync": {}, "syscall": {}, "testing": {}, "text": {}, "time": {},
	"unicode": {}, "unique": {}, "vendor": {}, "weak": {},
}

func sanitizeRuntimeErrorMessage(msg string) (string, bool) {
	msg = strings.TrimSpace(msg)
	if _, ok := allowedRuntimeExactErrors[msg]; ok {
		return "runtime error: " + msg, true
	}
	rx := crashSanitizePatterns()
	if rx.runtimeIndexOutOfRangePattern.MatchString(msg) ||
		rx.runtimeSliceBoundsPattern.MatchString(msg) ||
		rx.runtimeSliceToArrayPattern.MatchString(msg) {
		return "runtime error: " + msg, true
	}
	// Strip dynamic type names so arbitrary panic("runtime error: ...") payloads cannot leak paths or symbols.
	switch {
	case strings.HasPrefix(msg, "interface conversion: interface {} is nil, not "):
		return "runtime error: interface conversion (nil)", true
	case strings.HasPrefix(msg, "interface conversion: ") && strings.Contains(msg, " is not "):
		return "runtime error: interface conversion", true
	case strings.HasPrefix(msg, "hash of unhashable type "):
		return "runtime error: hash of unhashable type", true
	case strings.HasPrefix(msg, "comparing uncomparable type "):
		return "runtime error: comparing uncomparable type", true
	}
	return "", false
}

// SanitizeCrashReleaseVersion returns version only when it matches Wox's release version format.
func SanitizeCrashReleaseVersion(version string) string {
	if crashSanitizePatterns().releaseVersionPattern.MatchString(version) {
		return version
	}
	return ""
}

// SanitizeCrashSignal returns signal only when it is a recognized POSIX signal name.
func SanitizeCrashSignal(signal string) string {
	if signal == "" {
		return ""
	}
	if _, ok := canonicalSignalReasons[signal]; ok {
		return signal
	}
	for n := syscall.Signal(1); n <= 64; n++ {
		if n.String() == signal {
			return signal
		}
	}
	return ""
}

func sanitizeStdlibPanicMessage(msg string) (string, bool) {
	msg = strings.TrimSpace(msg)
	if _, ok := allowedStdlibExactPanics[msg]; ok {
		return msg, true
	}
	return "", false
}

func sanitizeFatalErrorMessage(msg string) (string, bool) {
	msg = strings.TrimSpace(msg)
	if _, ok := allowedExactFatalErrors[msg]; ok {
		if strings.HasPrefix(msg, "runtime: ") {
			return msg, true
		}
		return "fatal error: " + msg, true
	}
	if strings.HasPrefix(msg, "runtime: out of memory") {
		return "runtime: out of memory", true
	}
	if crashSanitizePatterns().fatalGoroutineStackLimitPattern.MatchString(msg) {
		return "fatal error: stack overflow", true
	}
	return "", false
}

func canonicalSignalReason(sig string) string {
	if desc, ok := canonicalSignalReasons[sig]; ok {
		return desc
	}
	if crashSanitizePatterns().signalNamePattern.MatchString(sig) {
		return sig
	}
	return ""
}

// SanitizeCrashTrace returns a deep-copied, strictly allowlisted CrashTrace safe for public sharing.
func SanitizeCrashTrace(trace *CrashTrace) *CrashTrace {
	if trace == nil {
		return nil
	}
	if !isValidTraceSource(trace.Source) || !isValidTraceKind(trace.Kind) {
		return nil
	}

	reason, redacted := sanitizeTraceReason(trace.Kind, trace.Reason)
	out := &CrashTrace{
		Source:         trace.Source,
		Kind:           trace.Kind,
		Reason:         reason,
		ReasonRedacted: trace.ReasonRedacted || redacted,
		Signal:         SanitizeCrashSignal(trace.Signal),
		Truncated:      trace.Truncated,
	}
	rx := crashSanitizePatterns()
	if rx.goVersionPattern.MatchString(trace.GoVersion) {
		out.GoVersion = trace.GoVersion
	}
	if rx.osVersionPattern.MatchString(trace.OSVersion) {
		out.OSVersion = trace.OSVersion
	}

	if len(trace.Goroutines) > 0 {
		limit := min(len(trace.Goroutines), maxCrashGoroutines)
		if len(trace.Goroutines) > maxCrashGoroutines {
			out.Truncated = true
		}
		out.Goroutines = make([]CrashGoroutine, 0, limit)
		for i := 0; i < limit; i++ {
			g := trace.Goroutines[i]
			sg := CrashGoroutine{
				ID:    max(0, g.ID),
				State: sanitizeGoroutineState(g.State),
			}
			sg.Frames, out.Truncated = sanitizeFrameSlice(g.Frames, out.Truncated, trace.Source)
			if g.CreatedBy != nil {
				cb := sanitizeFrame(*g.CreatedBy, trace.Source)
				if cb.Function != "" || cb.File != "" || cb.Image != "" {
					sg.CreatedBy = &cb
				}
			}
			out.Goroutines = append(out.Goroutines, sg)
		}
	}

	if len(trace.Frames) > 0 {
		out.Frames, out.Truncated = sanitizeFrameSlice(trace.Frames, out.Truncated, trace.Source)
	}

	if out.Reason == "" && !out.ReasonRedacted && out.Signal == "" && len(out.Goroutines) == 0 && len(out.Frames) == 0 {
		return nil
	}
	if len(out.Goroutines) == 0 && len(out.Frames) == 0 && out.Reason == "" && out.Signal == "" {
		return nil
	}
	out.Fingerprint = ComputeCrashFingerprint(out)
	return out
}

func sanitizeFrameSlice(frames []CrashStackFrame, truncated bool, source CrashTraceSource) ([]CrashStackFrame, bool) {
	if len(frames) == 0 {
		return nil, truncated
	}
	limit := len(frames)
	if limit > maxCrashFramesPerGoroutine {
		limit = maxCrashFramesPerGoroutine
		truncated = true
	}
	out := make([]CrashStackFrame, 0, limit)
	for i := 0; i < limit; i++ {
		sf := sanitizeFrame(frames[i], source)
		if sf.Function != "" || sf.File != "" || sf.Image != "" {
			out = append(out, sf)
		}
	}
	return out, truncated
}

func sanitizeFrame(f CrashStackFrame, source CrashTraceSource) CrashStackFrame {
	fn := sanitizeFunctionName(f.Function)
	if source == CrashTraceSourceGoCrashLog || source == CrashTraceSourceGoStderr {
		fn = sanitizeGoFunctionName(f.Function)
	}
	out := CrashStackFrame{
		Function: fn,
		File:     normalizeCrashSourceFile(f.File),
		Line:     max(0, f.Line),
		Image:    sanitizeImageName(f.Image),
		Inferred: f.Inferred,
	}
	if crashSanitizePatterns().hexOffsetPattern.MatchString(f.Offset) {
		out.Offset = f.Offset
	}
	return out
}

func isValidTraceSource(source CrashTraceSource) bool {
	switch source {
	case CrashTraceSourceGoCrashLog, CrashTraceSourceGoStderr, CrashTraceSourceMacOSIPS, CrashTraceSourceWindowsMinidump:
		return true
	default:
		return false
	}
}

func isValidTraceKind(kind CrashTraceKind) bool {
	switch kind {
	case CrashTraceKindRuntimeError, CrashTraceKindFatalError, CrashTraceKindPanic, CrashTraceKindSignal, CrashTraceKindNativeException:
		return true
	default:
		return false
	}
}

func sanitizeTraceReason(kind CrashTraceKind, reason string) (string, bool) {
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return "", false
	}
	switch kind {
	case CrashTraceKindRuntimeError:
		if strings.HasPrefix(reason, "runtime error: ") {
			if clean, ok := sanitizeRuntimeErrorMessage(strings.TrimPrefix(reason, "runtime error: ")); ok {
				return clean, false
			}
		}
		return "", true
	case CrashTraceKindPanic:
		if clean, ok := sanitizeStdlibPanicMessage(reason); ok {
			return clean, false
		}
		return "", true
	case CrashTraceKindFatalError:
		if clean, ok := sanitizeFatalErrorMessage(strings.TrimPrefix(reason, "fatal error: ")); ok {
			return clean, false
		}
		if clean, ok := sanitizeFatalErrorMessage(reason); ok {
			return clean, false
		}
		return "", true
	case CrashTraceKindSignal:
		if sig, _, ok := strings.Cut(reason, ":"); ok {
			sig = strings.TrimSpace(sig)
			if canonical := canonicalSignalReason(sig); canonical != "" {
				return canonical, false
			}
		}
		if canonical := canonicalSignalReason(reason); canonical != "" {
			return canonical, false
		}
		return "", true
	case CrashTraceKindNativeException:
		rx := crashSanitizePatterns()
		if rx.ntStatusReasonPattern.MatchString(reason) {
			return reason, false
		}
		parts := strings.Split(reason, " / ")
		var safeParts []string
		for _, p := range parts {
			p = strings.TrimSpace(p)
			if rx.excTypePattern.MatchString(p) || rx.signalNamePattern.MatchString(p) || rx.ipsSubtypeTokenPattern.MatchString(p) || isMacOSTerminationReason(p) {
				safeParts = append(safeParts, p)
			}
		}
		if len(safeParts) == 0 {
			return "", true
		}
		return strings.Join(safeParts, " / "), false
	default:
		return "", true
	}
}

func isMacOSTerminationReason(s string) bool {
	open := strings.IndexByte(s, '(')
	closeIdx := strings.LastIndexByte(s, ')')
	if open <= 1 || closeIdx != len(s)-1 {
		return false
	}
	ns := strings.TrimSpace(s[:open])
	codeStr := strings.TrimSpace(s[open+1 : closeIdx])
	if !crashSanitizePatterns().ipsSubtypeTokenPattern.MatchString(ns) {
		return false
	}
	_, err := strconv.Atoi(codeStr)
	return err == nil
}

// normalizeCrashSourceFile keeps only repository-relative, Go-module-relative, or stdlib-relative paths,
// falling back strictly to the filename so local home or workspace directories are never exposed.
func normalizeCrashSourceFile(raw string) string {
	p := strings.TrimSpace(raw)
	if p == "" {
		return ""
	}
	p = strings.ReplaceAll(p, "\\", "/")
	if idx := strings.Index(p, "/wox.core/"); idx >= 0 {
		p = p[idx+1:]
		if isSafeRelativePath(p) {
			return p
		}
	} else if strings.HasPrefix(p, "wox.core/") {
		if isSafeRelativePath(p) {
			return p
		}
	} else if strings.HasPrefix(p, "wox"+"/") {
		// Release builds compiled with -trimpath emit module-relative wox/... paths.
		if isSafeRelativePath(p) {
			return p
		}
	}
	if idx := strings.Index(p, "/pkg/mod/"); idx >= 0 {
		p = p[idx+1:]
		if isSafeRelativePath(p) {
			return p
		}
	} else if strings.HasPrefix(p, "pkg/mod/") {
		if isSafeRelativePath(p) {
			return p
		}
	}
	if idx := strings.Index(p, "/src/"); idx >= 0 {
		candidate := p[idx+len("/src/"):]
		top := candidate
		if slash := strings.IndexByte(candidate, '/'); slash >= 0 {
			top = candidate[:slash]
		}
		if _, ok := allowedStdlibTopPackages[top]; ok && isSafeRelativePath(candidate) {
			return candidate
		}
	} else if !strings.HasPrefix(p, "/") {
		if slash := strings.IndexByte(p, '/'); slash > 0 {
			top := p[:slash]
			if _, ok := allowedStdlibTopPackages[top]; ok && isSafeRelativePath(p) {
				return p
			}
		}
	}
	base := path.Base(p)
	if base == "." || base == "/" || !isSafePathSegment(base) {
		return ""
	}
	return base
}

func isSafeRelativePath(p string) bool {
	if p == "" || len(p) > 240 || strings.HasPrefix(p, "/") || strings.Contains(p, "..") {
		return false
	}
	for _, seg := range strings.Split(p, "/") {
		if !isSafePathSegment(seg) {
			return false
		}
	}
	return true
}

func isSafePathSegment(seg string) bool {
	if seg == "" || seg == "." || seg == ".." || len(seg) > 120 {
		return false
	}
	for _, r := range seg {
		if unicode.IsControl(r) || r == '"' || r == '\'' || r == '`' || r == ':' {
			return false
		}
	}
	return true
}

func sanitizeImageName(raw string) string {
	p := strings.TrimSpace(strings.ReplaceAll(raw, "\\", "/"))
	if p == "" {
		return ""
	}
	base := path.Base(p)
	if base == "." || base == "/" || len(base) > 120 {
		return ""
	}
	for _, r := range base {
		if !(unicode.IsLetter(r) || unicode.IsDigit(r) || strings.ContainsRune("._-+", r)) {
			return ""
		}
	}
	return base
}

func sanitizeFunctionName(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" || len(s) > 220 {
		return ""
	}
	if strings.Contains(s, "://") || strings.ContainsRune(s, '\\') {
		return ""
	}
	for _, r := range s {
		if unicode.IsControl(r) || r == '"' || r == '\'' || r == '`' {
			return ""
		}
	}
	return s
}

func sanitizeGoFunctionName(raw string) string {
	s := sanitizeFunctionName(raw)
	if s == "" {
		return ""
	}
	if strings.HasPrefix(s, "/") || strings.HasPrefix(s, ".") || strings.HasPrefix(s, "~") || strings.Contains(s, "..") {
		return ""
	}
	first := s[0]
	if !((first >= 'A' && first <= 'Z') || (first >= 'a' && first <= 'z') || first == '_') {
		return ""
	}
	for _, r := range s {
		if unicode.IsSpace(r) {
			return ""
		}
	}
	if s == "panic" {
		return s
	}
	// Every Go symbol has a package.Symbol dot in the final path segment; paths like /Users/alice/token do not.
	lastSegment := s
	if slash := strings.LastIndexByte(s, '/'); slash >= 0 {
		lastSegment = s[slash+1:]
	}
	if !strings.ContainsRune(lastSegment, '.') {
		return ""
	}
	return s
}

func sanitizeGoroutineState(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" || len(s) > 64 {
		return ""
	}
	for _, r := range s {
		if !(unicode.IsLetter(r) || unicode.IsDigit(r) || strings.ContainsRune(" .,_-()", r)) {
			return ""
		}
	}
	return s
}

func isSafePlainText(s string, maxLen int) bool {
	s = strings.TrimSpace(s)
	if s == "" || len(s) > maxLen {
		return false
	}
	for _, forbidden := range []string{"/", "\\", "://", "@", "\"", "'", "`"} {
		if strings.Contains(s, forbidden) {
			return false
		}
	}
	for _, r := range s {
		if unicode.IsControl(r) {
			return false
		}
	}
	return true
}
