package widget

import (
	"strings"
	"unicode"

	woxui "wox/ui/runtime"
)

func prepareSingleLineEllipsis(measurer TextMeasurer, value string, style woxui.TextStyle, width float32) (line string, ellipsisWidth float32, done bool, truncated bool) {
	value = strings.ReplaceAll(strings.ReplaceAll(value, "\r\n", "\n"), "\r", "\n")
	line, _, hasNextLine := strings.Cut(value, "\n")
	if measurer == nil || width <= 0 || line == "" {
		return line, 0, true, false
	}
	metrics, err := measurer.MeasureText(line, style)
	if err != nil {
		return line, 0, true, false
	}
	if !hasNextLine && metrics.Size.Width <= width {
		return line, 0, true, false
	}
	if hasNextLine && metrics.Size.Width <= width {
		if withEllipsis, err := measurer.MeasureText(line+"…", style); err == nil && withEllipsis.Size.Width <= width {
			return line + "…", 0, true, true
		}
	}
	ellipsisMetrics, err := measurer.MeasureText("…", style)
	if err != nil {
		return line, 0, true, false
	}
	if ellipsisMetrics.Size.Width > width {
		return "", 0, true, true
	}
	return line, ellipsisMetrics.Size.Width, false, false
}

// EllipsizeEnd shortens a single line from the end to fit width without splitting
// graphemes. It returns the display string and whether truncation occurred.
func EllipsizeEnd(measurer TextMeasurer, value string, style woxui.TextStyle, width float32) (string, bool) {
	line, _, done, truncated := prepareSingleLineEllipsis(measurer, value, style, width)
	if done {
		return line, truncated
	}
	runes := []rune(line)
	spans := woxui.GraphemeSpans(line)
	low, high := 0, len(spans)
	for low < high {
		mid := low + (high-low+1)/2
		metrics, err := measurer.MeasureText(string(runes[:spans[mid-1].End])+"…", style)
		if err == nil && metrics.Size.Width <= width {
			low = mid
		} else {
			high = mid - 1
		}
	}
	if low == 0 {
		return "…", true
	}
	return strings.TrimRightFunc(string(runes[:spans[low-1].End]), unicode.IsSpace) + "…", true
}

// EllipsizeMiddle shortens a single line from the middle to fit width, preserving
// trailing path segments when separators are present so same-named files remain
// distinguishable. It returns the display string and whether truncation occurred.
func EllipsizeMiddle(measurer TextMeasurer, value string, style woxui.TextStyle, width float32) (string, bool) {
	line, ellipsisWidth, done, truncated := prepareSingleLineEllipsis(measurer, value, style, width)
	if done {
		return line, truncated
	}
	if ellipsized, ok := ellipsizePathMiddle(measurer, line, style, width, ellipsisWidth); ok {
		return ellipsized, true
	}
	return ellipsizeGraphemeMiddle(measurer, line, style, width, ellipsisWidth), true
}

func ellipsizePathMiddle(measurer TextMeasurer, line string, style woxui.TextStyle, width, ellipsisWidth float32) (string, bool) {
	runes := []rune(line)
	if len(runes) < 3 {
		return "", false
	}
	var separators []int
	for index := 1; index < len(runes)-1; index++ {
		if runes[index] == '/' || runes[index] == '\\' {
			separators = append(separators, index)
		}
	}
	if len(separators) == 0 {
		return "", false
	}

	lastSep := separators[len(separators)-1]
	prefixSpans := woxui.GraphemeSpans(string(runes[:lastSep]))
	if len(prefixSpans) == 0 {
		return "", false
	}
	firstGrapheme := string(runes[:prefixSpans[0].End])
	firstCandidate := firstGrapheme + "…" + string(runes[lastSep:])
	firstMetrics, err := measurer.MeasureText(firstCandidate, style)
	if err != nil || firstMetrics.Size.Width > width {
		return "", false
	}

	chosenSep := lastSep
	minPrefixWidth := width * 0.25
	for i := len(separators) - 2; i >= 0; i-- {
		sepIdx := separators[i]
		candidateSuffix := string(runes[sepIdx:])
		suffixMetrics, err := measurer.MeasureText(candidateSuffix, style)
		if err != nil || suffixMetrics.Size.Width+ellipsisWidth+minPrefixWidth > width {
			break
		}
		minFit, err := measurer.MeasureText(firstGrapheme+"…"+candidateSuffix, style)
		if err != nil || minFit.Size.Width > width {
			break
		}
		chosenSep = sepIdx
	}

	suffix := string(runes[chosenSep:])
	prefixSpans = woxui.GraphemeSpans(string(runes[:chosenSep]))
	if len(prefixSpans) == 0 {
		return "", false
	}

	low, high := 1, len(prefixSpans)
	for low < high {
		mid := low + (high-low+1)/2
		candidatePrefix := string(runes[:prefixSpans[mid-1].End])
		m, err := measurer.MeasureText(candidatePrefix+"…"+suffix, style)
		if err == nil && m.Size.Width <= width {
			low = mid
		} else {
			high = mid - 1
		}
	}
	prefix := string(runes[:prefixSpans[low-1].End])
	if trimmed := strings.TrimRightFunc(prefix, unicode.IsSpace); trimmed != "" {
		if m, err := measurer.MeasureText(trimmed+"…"+suffix, style); err == nil && m.Size.Width <= width {
			prefix = trimmed
		}
	}
	return prefix + "…" + suffix, true
}

func ellipsizeGraphemeMiddle(measurer TextMeasurer, line string, style woxui.TextStyle, width, ellipsisWidth float32) string {
	runes := []rune(line)
	spans := woxui.GraphemeSpans(line)
	if len(spans) == 0 {
		return "…"
	}

	prefixBudget := max(float32(0), (width-ellipsisWidth)*0.35)
	low, high := 0, len(spans)
	for low < high {
		mid := low + (high-low+1)/2
		candidate := string(runes[:spans[mid-1].End])
		m, err := measurer.MeasureText(candidate, style)
		if err == nil && m.Size.Width <= prefixBudget {
			low = mid
		} else {
			high = mid - 1
		}
	}
	prefixCount := low
	if prefixCount == 0 {
		first := string(runes[:spans[0].End])
		if m, err := measurer.MeasureText(first+"…", style); err == nil && m.Size.Width <= width {
			prefixCount = 1
		}
	}
	if prefixCount >= len(spans) {
		prefixCount = len(spans) - 1
	}

	for prefixCount > 0 {
		prefix := string(runes[:spans[prefixCount-1].End])
		if m, err := measurer.MeasureText(prefix+"…", style); err == nil && m.Size.Width <= width {
			break
		}
		prefixCount--
	}

	prefix := ""
	if prefixCount > 0 {
		prefix = string(runes[:spans[prefixCount-1].End])
	}

	maxSuffix := len(spans) - prefixCount
	sLow, sHigh := 0, maxSuffix
	for sLow < sHigh {
		mid := sLow + (sHigh-sLow+1)/2
		suffix := string(runes[spans[len(spans)-mid].Start:])
		m, err := measurer.MeasureText(prefix+"…"+suffix, style)
		if err == nil && m.Size.Width <= width {
			sLow = mid
		} else {
			sHigh = mid - 1
		}
	}
	suffix := ""
	if sLow > 0 {
		suffix = string(runes[spans[len(spans)-sLow].Start:])
	}
	if prefix == "" && suffix == "" {
		return "…"
	}
	return prefix + "…" + suffix
}
