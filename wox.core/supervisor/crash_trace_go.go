package supervisor

import (
	"fmt"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
)

type goCrashTraceRegexSet struct {
	signalHeaderLinePattern       *regexp.Regexp
	windowsExceptionHeaderPattern *regexp.Regexp
	embeddedSignalPattern         *regexp.Regexp
	goroutineHeaderPattern        *regexp.Regexp
}

var goCrashTracePatterns = sync.OnceValue(func() goCrashTraceRegexSet {
	return goCrashTraceRegexSet{
		signalHeaderLinePattern:       regexp.MustCompile(`^(SIG[A-Z0-9]{1,15}):\s*(.*)$`),
		windowsExceptionHeaderPattern: regexp.MustCompile(`^Exception\s+0x([0-9a-fA-F]{8})(?:\s|$)`),
		embeddedSignalPattern:         regexp.MustCompile(`\[signal\s+(SIG[A-Z0-9]{1,15})(?::|\s|\])`),
		// Matches both default headers ("goroutine 1 [running]:") and GOTRACEBACK=system/wer headers
		// ("goroutine 1 gp=0x15d06b37e1e0 m=0 mp=0x10280e380 [running]:") at column 0 only.
		goroutineHeaderPattern: regexp.MustCompile(`^goroutine\s+(\d+)(?:\s+[^\[\]]*)?\s+\[([^\]]+)\]:$`),
	}
})

// ParseGoCrashTrace extracts and sanitizes a Go panic, fatal error, or signal traceback.
func ParseGoCrashTrace(raw []byte, source CrashTraceSource) *CrashTrace {
	if len(raw) == 0 {
		return nil
	}
	normalized := strings.ReplaceAll(string(raw), "\r\n", "\n")
	lines := strings.Split(normalized, "\n")

	headerIdx := -1
	var kind CrashTraceKind
	var reason string
	var redacted bool
	var signal string

	for i, line := range lines {
		if k, r, red, s, ok := parseGoCrashHeader(line); ok {
			headerIdx = i
			kind = k
			reason = r
			redacted = red
			signal = s
			break
		}
	}
	if headerIdx < 0 {
		return nil
	}

	trace := &CrashTrace{
		Source:         source,
		Kind:           kind,
		Reason:         reason,
		ReasonRedacted: redacted,
		Signal:         signal,
		GoVersion:      runtime.Version(),
	}

	i := headerIdx + 1
	// Go always emits a blank line after a panic message before stack sections;
	// requiring it prevents multiline panic("...\ngoroutine ...") text from spoofing headers.
	sawBlankAfterPanic := kind != CrashTraceKindPanic && kind != CrashTraceKindRuntimeError
	for i < len(lines) {
		line := strings.TrimRight(lines[i], " \t")
		if line == "" {
			sawBlankAfterPanic = true
			i++
			continue
		}
		if sawBlankAfterPanic && (line == "runtime stack:" || goCrashTracePatterns().goroutineHeaderPattern.MatchString(line)) {
			break
		}
		if trace.Signal == "" {
			if match := goCrashTracePatterns().embeddedSignalPattern.FindStringSubmatch(strings.TrimSpace(line)); len(match) == 2 {
				trace.Signal = SanitizeCrashSignal(match[1])
			}
		}
		i++
	}

	var allGoroutines []CrashGoroutine
	for i < len(lines) {
		line := strings.TrimRight(lines[i], " \t")
		if line == "runtime stack:" {
			g, nextIdx, truncated := parseGoStackSection(lines, i+1, 0, "runtime stack")
			if truncated {
				trace.Truncated = true
			}
			if len(g.Frames) > 0 {
				allGoroutines = append(allGoroutines, g)
			}
			i = nextIdx
			continue
		}
		if match := goCrashTracePatterns().goroutineHeaderPattern.FindStringSubmatch(line); len(match) == 3 {
			id, err := strconv.Atoi(match[1])
			if err != nil {
				i++
				continue
			}
			g, nextIdx, truncated := parseGoStackSection(lines, i+1, id, match[2])
			if truncated {
				trace.Truncated = true
			}
			if len(g.Frames) > 0 {
				allGoroutines = append(allGoroutines, g)
			}
			i = nextIdx
			continue
		}
		i++
	}

	if len(allGoroutines) > maxCrashGoroutines {
		trace.Truncated = true
		allGoroutines = selectRelevantGoroutines(allGoroutines, maxCrashGoroutines)
	}
	trace.Goroutines = allGoroutines

	if len(trace.Goroutines) == 0 && trace.Reason == "" && trace.Signal == "" {
		return nil
	}
	return SanitizeCrashTrace(trace)
}

func parseGoCrashHeader(line string) (CrashTraceKind, string, bool, string, bool) {
	if strings.HasPrefix(line, "panic: runtime error: ") {
		msg := strings.TrimPrefix(line, "panic: runtime error: ")
		if reason, ok := sanitizeRuntimeErrorMessage(msg); ok {
			return CrashTraceKindRuntimeError, reason, false, "", true
		}
		// Arbitrary user panic("runtime error: ...") must not be trusted as a Go runtime error.
		return CrashTraceKindPanic, "", true, "", true
	}
	if strings.HasPrefix(line, "panic: ") {
		msg := strings.TrimPrefix(line, "panic: ")
		if reason, ok := sanitizeStdlibPanicMessage(msg); ok {
			return CrashTraceKindPanic, reason, false, "", true
		}
		return CrashTraceKindPanic, "", true, "", true
	}
	if strings.HasPrefix(line, "fatal error: ") {
		msg := strings.TrimPrefix(line, "fatal error: ")
		if reason, ok := sanitizeFatalErrorMessage(msg); ok {
			return CrashTraceKindFatalError, reason, false, "", true
		}
		return CrashTraceKindFatalError, "", true, "", true
	}
	if strings.HasPrefix(line, "throw: ") {
		msg := strings.TrimPrefix(line, "throw: ")
		if reason, ok := sanitizeFatalErrorMessage(msg); ok {
			return CrashTraceKindFatalError, reason, false, "", true
		}
		return CrashTraceKindFatalError, "", true, "", true
	}
	if strings.HasPrefix(line, "runtime: ") {
		if reason, ok := sanitizeFatalErrorMessage(line); ok {
			return CrashTraceKindFatalError, reason, false, "", true
		}
		return CrashTraceKindFatalError, "", true, "", true
	}
	if match := goCrashTracePatterns().signalHeaderLinePattern.FindStringSubmatch(line); len(match) == 3 {
		sig := SanitizeCrashSignal(match[1])
		if sig == "" {
			return "", "", false, "", false
		}
		return CrashTraceKindSignal, canonicalSignalReason(sig), false, sig, true
	}
	if match := goCrashTracePatterns().windowsExceptionHeaderPattern.FindStringSubmatch(line); len(match) == 2 {
		code64, err := strconv.ParseUint(match[1], 16, 32)
		if err == nil {
			code := uint32(code64)
			reason := fmt.Sprintf("0x%08X", code)
			if name, ok := windowsExceptionNames[code]; ok {
				reason = fmt.Sprintf("%s (0x%08X)", name, code)
			}
			return CrashTraceKindNativeException, reason, false, "", true
		}
	}
	return "", "", false, "", false
}

func parseGoStackSection(lines []string, start int, id int, state string) (CrashGoroutine, int, bool) {
	g := CrashGoroutine{
		ID:    id,
		State: sanitizeGoroutineState(state),
	}
	truncated := false
	i := start
	for i < len(lines) {
		rawLine := lines[i]
		line := strings.TrimRight(rawLine, " \t")
		if line == "" || line == "runtime stack:" || goCrashTracePatterns().goroutineHeaderPattern.MatchString(line) {
			break
		}
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(line, "...additional frames elided...") || strings.HasPrefix(line, "... ") {
			truncated = true
			i++
			continue
		}
		if strings.HasPrefix(line, "created by ") {
			if i+1 >= len(lines) || !isIndentedStackLocation(lines[i+1]) {
				break
			}
			fn := parseCreatedByFunc(line)
			loc := parseGoLocationLine(lines[i+1])
			i += 2
			if fn != "" && loc.File != "" && loc.Line > 0 {
				loc.Function = fn
				g.CreatedBy = &loc
			}
			continue
		}
		if isIndentedStackLocation(rawLine) {
			i++
			continue
		}
		// Require an unindented Go call line ending in ")" paired with an indented file:line location.
		if line != trimmed || !strings.HasSuffix(trimmed, ")") || i+1 >= len(lines) || !isIndentedStackLocation(lines[i+1]) {
			break
		}
		fn := sanitizeGoFunctionName(stripGoCallArguments(trimmed))
		frame := parseGoLocationLine(lines[i+1])
		i += 2
		if fn == "" || frame.File == "" || frame.Line <= 0 {
			continue
		}
		frame.Function = fn
		if len(g.Frames) < maxCrashFramesPerGoroutine {
			g.Frames = append(g.Frames, frame)
		} else {
			truncated = true
		}
	}
	return g, i, truncated
}

func isIndentedStackLocation(line string) bool {
	return strings.HasPrefix(line, "\t") || strings.HasPrefix(line, "    ")
}

func parseCreatedByFunc(line string) string {
	rest := strings.TrimPrefix(line, "created by ")
	if idx := strings.LastIndex(rest, " in goroutine "); idx >= 0 {
		rest = rest[:idx]
	}
	return sanitizeGoFunctionName(strings.TrimSpace(rest))
}

// stripGoCallArguments removes the trailing argument tuple from a Go stack call line
// while preserving pointer receivers like (*Type) and generic type arguments like [T].
func stripGoCallArguments(line string) string {
	line = strings.TrimSpace(line)
	if line == "" || !strings.HasSuffix(line, ")") {
		return line
	}
	depthParen := 0
	depthBrace := 0
	for i := len(line) - 1; i >= 0; i-- {
		switch line[i] {
		case ')':
			depthParen++
		case '(':
			depthParen--
			if depthParen == 0 && depthBrace == 0 {
				return strings.TrimSpace(line[:i])
			}
		case '}':
			depthBrace++
		case '{':
			if depthBrace > 0 {
				depthBrace--
			}
		}
	}
	return line
}

func parseGoLocationLine(line string) CrashStackFrame {
	trimmed := strings.TrimSpace(line)
	if trimmed == "" {
		return CrashStackFrame{}
	}
	// Strip GOTRACEBACK=system register annotations before locating +0x offset and line number.
	if fpIdx := strings.Index(trimmed, " fp="); fpIdx >= 0 {
		trimmed = strings.TrimSpace(trimmed[:fpIdx])
	}
	var offset string
	if idx := strings.LastIndex(trimmed, " +0x"); idx >= 0 {
		candidateOffset := strings.TrimSpace(trimmed[idx+1:])
		if spaceIdx := strings.IndexByte(candidateOffset, ' '); spaceIdx >= 0 {
			candidateOffset = candidateOffset[:spaceIdx]
		}
		if crashSanitizePatterns().hexOffsetPattern.MatchString(candidateOffset) {
			offset = candidateOffset
		}
		trimmed = strings.TrimSpace(trimmed[:idx])
	}
	colonIdx := strings.LastIndexByte(trimmed, ':')
	if colonIdx <= 0 {
		return CrashStackFrame{
			File:   normalizeCrashSourceFile(trimmed),
			Offset: offset,
		}
	}
	lineNum, err := strconv.Atoi(trimmed[colonIdx+1:])
	if err != nil || lineNum < 0 {
		return CrashStackFrame{
			File:   normalizeCrashSourceFile(trimmed),
			Offset: offset,
		}
	}
	return CrashStackFrame{
		File:   normalizeCrashSourceFile(trimmed[:colonIdx]),
		Line:   lineNum,
		Offset: offset,
	}
}

func selectRelevantGoroutines(goroutines []CrashGoroutine, limit int) []CrashGoroutine {
	if len(goroutines) <= limit {
		return goroutines
	}
	type scoredGoroutine struct {
		index int
		score int
		g     CrashGoroutine
	}
	scored := make([]scoredGoroutine, len(goroutines))
	for i, g := range goroutines {
		score := 0
		if i == 0 {
			score += 1000
		}
		if g.State == "runtime stack" || strings.HasPrefix(g.State, "running") || strings.HasPrefix(g.State, "runnable") {
			score += 500
		}
		for _, f := range g.Frames {
			if strings.HasPrefix(f.File, "wox.core/") || strings.HasPrefix(f.File, "wox"+"/") || strings.HasPrefix(f.Function, "wox"+"/") {
				score += 100
				break
			}
		}
		scored[i] = scoredGoroutine{index: i, score: score, g: g}
	}
	sort.SliceStable(scored, func(i, j int) bool {
		if scored[i].score != scored[j].score {
			return scored[i].score > scored[j].score
		}
		return scored[i].index < scored[j].index
	})
	selected := scored[:limit]
	sort.Slice(selected, func(i, j int) bool {
		return selected[i].index < selected[j].index
	})
	result := make([]CrashGoroutine, len(selected))
	for i, item := range selected {
		result[i] = item.g
	}
	return result
}
