package supervisor

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"regexp"
	"strings"
	"sync"
)

// CrashTraceSource identifies which artifact produced a sanitized crash trace.
type CrashTraceSource string

const (
	CrashTraceSourceGoCrashLog      CrashTraceSource = "go_crash_log"
	CrashTraceSourceGoStderr        CrashTraceSource = "go_stderr"
	CrashTraceSourceMacOSIPS        CrashTraceSource = "macos_ips"
	CrashTraceSourceWindowsMinidump CrashTraceSource = "windows_minidump"
)

// CrashTraceKind categorizes the fatal failure mode without exposing raw user payloads.
type CrashTraceKind string

const (
	CrashTraceKindRuntimeError    CrashTraceKind = "runtime_error"
	CrashTraceKindFatalError      CrashTraceKind = "fatal_error"
	CrashTraceKindPanic           CrashTraceKind = "panic"
	CrashTraceKindSignal          CrashTraceKind = "signal"
	CrashTraceKindNativeException CrashTraceKind = "native_exception"
)

const (
	maxCrashGoroutines         = 8
	maxCrashFramesPerGoroutine = 32
	maxCrashDeltaBytes         = 512 * 1024
	maxSupervisorCrashScanBack = 4 * 1024 * 1024
)

// CrashStackFrame represents a single sanitized stack frame without argument values or local paths.
type CrashStackFrame struct {
	Function string `json:"function,omitempty"`
	File     string `json:"file,omitempty"`
	Line     int    `json:"line,omitempty"`
	Offset   string `json:"offset,omitempty"`
	Image    string `json:"image,omitempty"`
	Inferred bool   `json:"inferred,omitempty"`
}

// CrashGoroutine represents one captured goroutine stack in a Go crash traceback.
type CrashGoroutine struct {
	ID        int               `json:"id"`
	State     string            `json:"state,omitempty"`
	Frames    []CrashStackFrame `json:"frames,omitempty"`
	CreatedBy *CrashStackFrame  `json:"createdBy,omitempty"`
}

// CrashTrace is an allowlisted, privacy-safe summary of a crash stack trace.
type CrashTrace struct {
	Source         CrashTraceSource  `json:"source"`
	Kind           CrashTraceKind    `json:"kind"`
	Fingerprint    string            `json:"fingerprint,omitempty"`
	Reason         string            `json:"reason,omitempty"`
	ReasonRedacted bool              `json:"reasonRedacted,omitempty"`
	Signal         string            `json:"signal,omitempty"`
	GoVersion      string            `json:"goVersion,omitempty"`
	OSVersion      string            `json:"osVersion,omitempty"`
	Goroutines     []CrashGoroutine  `json:"goroutines,omitempty"`
	Frames         []CrashStackFrame `json:"frames,omitempty"`
	Truncated      bool              `json:"truncated,omitempty"`
}

var (
	fingerprintIntPattern = sync.OnceValue(func() *regexp.Regexp {
		return regexp.MustCompile(`-?\d+`)
	})
	boilerplateCrashFunctions = map[string]struct{}{
		"panic":                       {},
		"runtime.gopanic":             {},
		"runtime.panicmem":            {},
		"runtime.sigpanic":            {},
		"runtime.throw":               {},
		"runtime.fatalthrow":          {},
		"runtime.fatal":               {},
		"runtime.goPanicIndex":        {},
		"runtime.goPanicIndexU":       {},
		"runtime.goPanicSliceAlen":    {},
		"runtime.goPanicSliceAlenU":   {},
		"runtime.goPanicSliceAcap":    {},
		"runtime.goPanicSliceAcapU":   {},
		"runtime.goPanicSliceB":       {},
		"runtime.goPanicSliceBU":      {},
		"runtime.goPanicSlice3Alen":   {},
		"runtime.goPanicSlice3Acap":   {},
		"runtime.goPanicSlice3B":      {},
		"runtime.goPanicSlice3C":      {},
		"runtime.panicdivide":         {},
		"runtime.panicshift":          {},
		"runtime.panicdottypeE":       {},
		"runtime.panicdottypeI":       {},
		"runtime.panicnildottype":     {},
		"runtime.panicmakeslicelen":   {},
		"runtime.panicmakeslicecap":   {},
		"internal/runtime/maps.fatal": {},
		"sync.fatal":                  {},
		"_sigtramp":                   {},
		"pthread_kill":                {},
		"__pthread_kill":              {},
		"abort":                       {},
		"KiUserExceptionDispatcher":   {},
		"RtlRaiseException":           {},
		"RaiseException":              {},
		"RaiseFailFastException":      {},
	}
)

// ComputeCrashFingerprint derives a stable 8-hex-character identifier from the
// exception kind, canonicalized reason, signal, and top effective frames.
func ComputeCrashFingerprint(trace *CrashTrace) string {
	if trace == nil {
		return ""
	}
	frames := effectiveCrashFrames(trace, 4)
	if trace.Reason == "" && trace.Signal == "" && len(frames) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString(string(trace.Kind))
	b.WriteByte('\n')
	b.WriteString(canonicalFingerprintReason(trace.Reason))
	b.WriteByte('\n')
	b.WriteString(trace.Signal)
	for _, f := range frames {
		b.WriteByte('\n')
		if f.Function != "" {
			b.WriteString(f.Function)
			b.WriteByte('|')
			b.WriteString(f.File)
		} else {
			b.WriteString(strings.ToLower(f.Image))
			b.WriteByte('|')
			b.WriteString(f.Offset)
		}
	}
	sum := sha256.Sum256([]byte(b.String()))
	return fmt.Sprintf("%x", sum[:4])
}

func canonicalFingerprintReason(reason string) string {
	if strings.HasPrefix(reason, "runtime error: index out of range") || strings.HasPrefix(reason, "runtime error: slice bounds out of range") {
		return fingerprintIntPattern().ReplaceAllString(reason, "N")
	}
	return reason
}

func effectiveCrashFrames(trace *CrashTrace, limit int) []CrashStackFrame {
	source := trace.Frames
	if len(source) == 0 {
		if g := primaryCrashGoroutine(trace); g != nil {
			source = g.Frames
		}
	}
	if len(source) == 0 || limit <= 0 {
		return nil
	}

	var appFrames []CrashStackFrame
	var otherFrames []CrashStackFrame
	for _, f := range source {
		if f.Inferred || isBoilerplateCrashFrame(f) {
			continue
		}
		if isWoxApplicationFrame(f) {
			appFrames = append(appFrames, f)
		} else {
			otherFrames = append(otherFrames, f)
		}
	}

	selected := make([]CrashStackFrame, 0, limit)
	for _, f := range appFrames {
		if len(selected) >= limit {
			break
		}
		selected = append(selected, f)
	}
	for _, f := range otherFrames {
		if len(selected) >= limit {
			break
		}
		selected = append(selected, f)
	}
	if len(selected) == 0 {
		for i := 0; i < len(source) && len(selected) < limit; i++ {
			if !source[i].Inferred {
				selected = append(selected, source[i])
			}
		}
	}
	return selected
}

// primaryCrashGoroutine selects the most diagnostic goroutine, preferring an
// active running or Wox-owned goroutine over a leading "runtime stack:" block.
func primaryCrashGoroutine(trace *CrashTrace) *CrashGoroutine {
	if trace == nil || len(trace.Goroutines) == 0 {
		return nil
	}
	if trace.Goroutines[0].State != "runtime stack" && len(trace.Goroutines[0].Frames) > 0 {
		return &trace.Goroutines[0]
	}
	for i := range trace.Goroutines {
		g := &trace.Goroutines[i]
		if g.State != "runtime stack" && len(g.Frames) > 0 && strings.HasPrefix(g.State, "running") {
			return g
		}
	}
	for i := range trace.Goroutines {
		g := &trace.Goroutines[i]
		if g.State == "runtime stack" || len(g.Frames) == 0 {
			continue
		}
		for _, f := range g.Frames {
			if isWoxApplicationFrame(f) {
				return g
			}
		}
	}
	for i := range trace.Goroutines {
		g := &trace.Goroutines[i]
		if g.State != "runtime stack" && len(g.Frames) > 0 {
			return g
		}
	}
	return &trace.Goroutines[0]
}

func isBoilerplateCrashFrame(f CrashStackFrame) bool {
	if f.Function == "" {
		return false
	}
	if _, ok := boilerplateCrashFunctions[f.Function]; ok {
		return true
	}
	return strings.HasPrefix(f.Function, "runtime.goPanicExtend")
}

func isWoxApplicationFrame(f CrashStackFrame) bool {
	if strings.HasPrefix(f.Function, "wox"+"/") || strings.HasPrefix(f.File, "wox.core/") || strings.HasPrefix(f.File, "wox"+"/") {
		return true
	}
	return strings.EqualFold(f.Image, "wox") || strings.EqualFold(f.Image, "wox.exe")
}

// FormatCrashTracePreview renders a concise plain-text stack excerpt for the local feedback preview.
func FormatCrashTracePreview(trace *CrashTrace, maxFrames int, redactedReasonLabel string) string {
	trace = SanitizeCrashTrace(trace)
	if trace == nil {
		return ""
	}
	if maxFrames <= 0 {
		maxFrames = 10
	}
	var b strings.Builder
	reasonText := trace.Reason
	if reasonText == "" && trace.ReasonRedacted {
		if redactedReasonLabel != "" {
			reasonText = redactedReasonLabel
		} else {
			reasonText = "Message omitted for privacy"
		}
	}
	if reasonText != "" {
		b.WriteString(reasonText)
	} else if trace.Kind != "" {
		b.WriteString(string(trace.Kind))
	}
	if trace.Signal != "" && !strings.Contains(reasonText, trace.Signal) {
		b.WriteString(" [")
		b.WriteString(trace.Signal)
		b.WriteString("]")
	}

	frames := trace.Frames
	if len(frames) == 0 {
		if g := primaryCrashGoroutine(trace); g != nil {
			if g.State != "" {
				b.WriteString(fmt.Sprintf("\ngoroutine %d [%s]:", g.ID, g.State))
			}
			frames = g.Frames
		}
	}
	limit := min(len(frames), maxFrames)
	for i := 0; i < limit; i++ {
		writeFormattedStackFrame(&b, frames[i])
	}
	if len(frames) > limit || trace.Truncated {
		b.WriteString("\n...")
	}
	return b.String()
}

// FormatCrashIssueSummary builds a compact, privacy-safe crash summary for prefilling GitHub issues.
func FormatCrashIssueSummary(incident CrashIncident, osName, archName, durationText string, maxFrames int, maxBytes int) string {
	trace := SanitizeCrashTrace(incident.Trace)
	if maxFrames <= 0 {
		maxFrames = 6
	}
	if maxBytes <= 0 {
		maxBytes = 850
	}

	var b strings.Builder
	if trace != nil && trace.Fingerprint != "" {
		b.WriteString("Crash ID: ")
		b.WriteString(trace.Fingerprint)
		b.WriteByte('\n')
	}
	if version := SanitizeCrashReleaseVersion(incident.Version); version != "" {
		b.WriteString("Version: ")
		b.WriteString(version)
		b.WriteByte('\n')
	}
	platform := strings.TrimSpace(osName + " " + archName)
	if trace != nil && trace.OSVersion != "" {
		platform = strings.TrimSpace(platform + " (" + trace.OSVersion + ")")
	}
	if platform != "" {
		b.WriteString("Platform: ")
		b.WriteString(platform)
		b.WriteByte('\n')
	}
	b.WriteString(fmt.Sprintf("Exit Code: %d\n", incident.ExitCode))
	if signal := SanitizeCrashSignal(incident.Signal); signal != "" {
		b.WriteString("Signal: ")
		b.WriteString(signal)
		b.WriteByte('\n')
	}
	if durationText != "" {
		b.WriteString("Duration: ")
		b.WriteString(durationText)
		b.WriteByte('\n')
	}

	if trace != nil {
		reason := trace.Reason
		if reason == "" && trace.ReasonRedacted {
			reason = "(omitted for privacy)"
		}
		if reason != "" {
			b.WriteString("Reason: ")
			b.WriteString(reason)
			if trace.Signal != "" && !strings.Contains(reason, trace.Signal) {
				b.WriteString(" [")
				b.WriteString(trace.Signal)
				b.WriteByte(']')
			}
			b.WriteByte('\n')
		}

		frames := trace.Frames
		if len(frames) == 0 {
			if g := primaryCrashGoroutine(trace); g != nil {
				frames = g.Frames
			}
		}
		if len(frames) > 0 {
			limit := min(len(frames), maxFrames)
			for i := 0; i < limit; i++ {
				var frameBuf strings.Builder
				writeFormattedStackFrame(&frameBuf, frames[i])
				if b.Len()+frameBuf.Len() > maxBytes {
					b.WriteString("\n...")
					break
				}
				b.WriteString(frameBuf.String())
			}
		}
	}

	out := strings.TrimRight(b.String(), "\n")
	if len(out) > maxBytes {
		out = out[:maxBytes]
	}
	return out
}

func writeFormattedStackFrame(b *strings.Builder, f CrashStackFrame) {
	b.WriteByte('\n')
	switch {
	case f.Function != "":
		b.WriteString(f.Function)
		if f.File != "" {
			if f.Line > 0 {
				b.WriteString(fmt.Sprintf("\n    %s:%d", f.File, f.Line))
			} else {
				b.WriteString(fmt.Sprintf("\n    %s", f.File))
			}
		} else if f.Image != "" {
			b.WriteString(fmt.Sprintf("\n    %s", f.Image))
			if f.Offset != "" {
				b.WriteByte(' ')
				b.WriteString(f.Offset)
			}
		}
	case f.Image != "":
		b.WriteString(f.Image)
		if f.Offset != "" {
			b.WriteByte(' ')
			b.WriteString(f.Offset)
		}
	case f.File != "":
		b.WriteString(f.File)
		if f.Line > 0 {
			b.WriteString(fmt.Sprintf(":%d", f.Line))
		}
	}
}

// readCrashLogDelta reads forward from offset (capped to maxBytes) so large crash dumps
// preserve the crash header and primary faulting goroutine at the beginning.
func readCrashLogDelta(path string, offset int64, maxBytes int64) []byte {
	file, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer file.Close()

	info, err := file.Stat()
	if err != nil || info.Size() == 0 {
		return nil
	}
	size := info.Size()
	start := offset
	if start < 0 || size < start {
		start = 0
	}
	if size == start {
		return nil
	}
	if _, err := file.Seek(start, io.SeekStart); err != nil {
		return nil
	}
	if maxBytes <= 0 {
		maxBytes = maxCrashDeltaBytes
	}
	data, err := io.ReadAll(io.LimitReader(file, maxBytes))
	if err != nil {
		return nil
	}
	return data
}

// readSupervisorLogCrashDelta locates the latest Go crash header in the current run's
// supervisor.log delta and reads forward from that header so noisy pre-crash logs do
// not push the faulting goroutine out of the bounded window.
func readSupervisorLogCrashDelta(path string, offset int64, maxBytes int64) []byte {
	file, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer file.Close()

	info, err := file.Stat()
	if err != nil || info.Size() == 0 {
		return nil
	}
	size := info.Size()
	start := offset
	if start < 0 || size < start {
		start = 0
	}
	if size == start {
		return nil
	}
	if maxBytes <= 0 {
		maxBytes = maxCrashDeltaBytes
	}
	if size-start <= maxBytes {
		if _, err := file.Seek(start, io.SeekStart); err != nil {
			return nil
		}
		data, err := io.ReadAll(io.LimitReader(file, maxBytes))
		if err != nil {
			return nil
		}
		return data
	}

	scanStart := max(start, size-maxSupervisorCrashScanBack)
	headerOffset := findLastGoCrashHeaderOffset(file, scanStart, size)
	readFrom := headerOffset
	if readFrom < 0 {
		readFrom = size - maxBytes
	}
	if _, err := file.Seek(readFrom, io.SeekStart); err != nil {
		return nil
	}
	data, err := io.ReadAll(io.LimitReader(file, maxBytes))
	if err != nil {
		return nil
	}
	return data
}

// findLastGoCrashHeaderOffset scans backwards in 64 KiB overlapping chunks to locate
// the byte offset of the last top-level Go crash header in [scanStart, end).
func findLastGoCrashHeaderOffset(file *os.File, scanStart, end int64) int64 {
	const chunkSize int64 = 64 * 1024
	const overlap int64 = 256
	for cursor := end; cursor > scanStart; {
		chunkStart := max(scanStart, cursor-chunkSize)
		readLen := min(end-chunkStart, (cursor-chunkStart)+overlap)
		buf := make([]byte, readLen)
		n, err := file.ReadAt(buf, chunkStart)
		if n <= 0 && err != nil {
			break
		}
		buf = buf[:n]
		// Scan raw bytes directly so CRLF ("\r\n") does not shift byte offsets.
		lineEnd := len(buf)
		for lineEnd > 0 {
			nl := bytes.LastIndexByte(buf[:lineEnd], '\n')
			lineStart := nl + 1
			if lineStart == 0 && chunkStart > scanStart {
				break
			}
			lineBytes := bytes.TrimSuffix(buf[lineStart:lineEnd], []byte{'\r'})
			if _, _, _, _, ok := parseGoCrashHeader(string(lineBytes)); ok {
				return chunkStart + int64(lineStart)
			}
			if nl < 0 {
				break
			}
			lineEnd = nl
		}
		if chunkStart == scanStart {
			break
		}
		cursor = chunkStart
	}
	return -1
}
