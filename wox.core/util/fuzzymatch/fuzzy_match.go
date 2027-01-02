package fuzzymatch

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

// FuzzyMatchResult represents the result of a fuzzy match operation
type FuzzyMatchResult struct {
	IsMatch bool  // Whether the pattern matches the text
	Score   int64 // The match score (higher is better)
}

// PreparedText stores query-independent text data for repeated fuzzy matching.
type PreparedText struct {
	raw                     string
	isASCII                 bool
	originalRunes           []rune
	normalizedRunes         []rune
	hasChinese              bool
	pinyinSegments          []PinyinSegment
	pinyinLetterUpperBounds [26]int
}

// PreparedPattern stores normalized pattern data that can be shared across candidates.
type PreparedPattern struct {
	raw             string
	lowerASCII      string
	isASCII         bool
	normalizedRunes []rune
	slopeOneLetters uint32
	slopeOneDigit   bool
	digitRepeatMask uint16
	hasTripleDigit  bool
	longSuffixMax   []int64
}

// PatternRequiresNonASCII reports whether normalized pattern literals require
// a non-ASCII source. Pinyin expands Chinese source characters into ASCII, but
// cannot turn an ASCII filename into a Chinese or other non-ASCII literal.
func PatternRequiresNonASCII(pattern string) bool {
	prepared := PreparePattern(pattern)
	for _, r := range prepared.normalizedRunes {
		if r >= 128 {
			return true
		}
	}
	return false
}

// PossibleASCIICharacters returns a lossless character inventory for rejecting
// impossible ASCII patterns. It includes normalized literals and every pinyin
// reading; membership does not imply a match or choose a pronunciation.
func PossibleASCIICharacters(text string, usePinyin bool) [128]bool {
	var characters [128]bool
	var originalBuffer, normalizedBuffer [64]rune
	original, normalized := originalBuffer[:0], normalizedBuffer[:0]
	hasChinese := processText(text, &original, &normalized)
	for _, r := range normalized {
		if r >= 0 && r < 128 {
			characters[r] = true
		}
	}
	if usePinyin && hasChinese {
		for _, r := range original {
			if !unicode.Is(unicode.Han, r) {
				continue
			}
			readings, _ := LookupCharPinyin(r)
			for _, reading := range readings {
				for _, c := range reading {
					c = unicode.ToLower(c)
					if c >= 0 && c < 128 {
						characters[c] = true
					}
				}
			}
		}
	}
	return characters
}

// Scoring constants inspired by fzf algorithm
const (
	scoreMatch          = 16
	scoreGapStart       = -3
	scoreGapExtension   = -1
	bonusBoundary       = scoreMatch / 2    // 8
	bonusNonWord        = scoreMatch / 2    // 8
	bonusCamelCase      = bonusBoundary + 2 // 10
	bonusFirstCharMatch = bonusBoundary + 4 // 12
	bonusConsecutive    = 5
	bonusPrefixMatch    = 20  // Exact prefix match bonus
	bonusExactMatch     = 100 // Exact match bonus
)

const (
	optimalAlignmentTextLimit    = 64
	optimalAlignmentPatternLimit = 8
)

// FuzzyMatch performs fuzzy matching between pattern and text
// It supports:
// - Multi-factor scoring similar to fzf
// - Diacritics normalization (é -> e, ü -> u, etc.)
// - Chinese pinyin matching when usePinYin is true
func FuzzyMatch(text string, pattern string, usePinYin bool) FuzzyMatchResult {
	if pattern == "" {
		return FuzzyMatchResult{IsMatch: true, Score: 0}
	}
	if text == "" {
		return FuzzyMatchResult{IsMatch: false, Score: 0}
	}

	// OPTIMIZATION 1: Pure ASCII fast path
	// If both text and pattern are pure ASCII, we can skip rune conversion entirely
	patternIsASCII := isASCII(pattern)
	textIsASCII := isASCII(text)

	if patternIsASCII && textIsASCII {
		return fuzzyMatchASCII(text, pattern)
	}

	// For non-ASCII text (Chinese etc.), skip first-char screening
	// as pinyin matching handles it differently

	// Standard path for non-ASCII text
	// Get buffer for pattern runes
	patternBufPtr := getRuneBuffer()
	defer putRuneBuffer(patternBufPtr)

	patternRunes := normalizeToRunes(pattern, *patternBufPtr)
	*patternBufPtr = patternRunes

	// Get buffer for text runes
	textBufPtr := getRuneBuffer()
	defer putRuneBuffer(textBufPtr)

	// Get buffer for original runes
	originalBufPtr := getRuneBuffer()
	defer putRuneBuffer(originalBufPtr)

	// Process text: normalize, populate original buffer, and check for Chinese in ONE PASS
	hasChineseChar := processText(text, originalBufPtr, textBufPtr)
	textRunes := *textBufPtr
	originalRunes := *originalBufPtr

	return fuzzyMatchRunes(text, originalRunes, textRunes, patternRunes, hasChineseChar, nil, nil, usePinYin, true)
}

// FuzzyMatchPattern reuses query normalization without retaining per-candidate text.
// asciiText must describe the original text, as recorded by the filename index.
func FuzzyMatchPattern(text string, pattern *PreparedPattern, asciiText bool, usePinyin bool) FuzzyMatchResult {
	return FuzzyMatchPatternAtLeast(text, pattern, asciiText, usePinyin, -1<<63)
}

// FuzzyMatchPatternAtLeast prunes candidates below a proven score bound.
// Unicode and pinyin keep their full scoring pipeline and pronunciation set.
func FuzzyMatchPatternAtLeast(text string, pattern *PreparedPattern, asciiText bool, usePinyin bool, minimum int64) FuzzyMatchResult {
	if pattern.raw == "" {
		if minimum > 0 {
			return FuzzyMatchResult{}
		}
		return FuzzyMatchResult{IsMatch: true}
	}
	if text == "" {
		return FuzzyMatchResult{}
	}
	if asciiText && pattern.isASCII {
		lowerPattern := pattern.lowerASCII
		if lowerPattern == "" {
			lowerPattern = toLowerASCIIBytes(pattern.raw)
		}
		n := len(lowerPattern)
		if minimum > 0 {
			upper := PrefixScore(n)
			if len(text) == n {
				upper = ExactScore(n)
			}
			if upper < minimum {
				return FuzzyMatchResult{}
			}
		}
		result := fuzzyMatchASCIILowerAtLeast(text, lowerPattern, pattern.longSuffixMax, minimum)
		if result.Score < minimum {
			return FuzzyMatchResult{}
		}
		return result
	}
	textBuffer, originalBuffer := getRuneBuffer(), getRuneBuffer()
	defer putRuneBuffer(textBuffer)
	defer putRuneBuffer(originalBuffer)
	hasChinese := processText(text, originalBuffer, textBuffer)
	result := fuzzyMatchRunesAtLeast(text, *originalBuffer, *textBuffer, pattern.normalizedRunes, hasChinese, nil, nil, usePinyin, false, minimum)
	if result.Score < minimum {
		return FuzzyMatchResult{}
	}
	return result
}

func toLowerASCIIBytes(s string) string {
	for i := 0; i < len(s); i++ {
		if s[i] >= 'A' && s[i] <= 'Z' {
			b := make([]byte, len(s))
			copy(b, s[:i])
			for j := i; j < len(s); j++ {
				b[j] = toLowerByte(s[j])
			}
			return string(b)
		}
	}
	return s
}

// PrepareText precomputes immutable text data for repeated fuzzy matching.
func PrepareText(text string) *PreparedText {
	prepared := &PreparedText{
		raw:     text,
		isASCII: isASCII(text),
	}
	if text == "" {
		return prepared
	}

	runeCount := 0
	for range text {
		runeCount++
	}
	prepared.originalRunes = make([]rune, 0, runeCount)
	prepared.normalizedRunes = make([]rune, 0, runeCount)
	prepared.hasChinese = processText(text, &prepared.originalRunes, &prepared.normalizedRunes)
	if prepared.hasChinese {
		prepared.pinyinSegments = getPinYin(text)
		prepared.pinyinLetterUpperBounds = buildPinyinLetterUpperBounds(prepared.pinyinSegments)
	}
	return prepared
}

// PreparePattern normalizes a pattern once for matching against many candidates.
func PreparePattern(pattern string) *PreparedPattern {
	prepared := &PreparedPattern{
		raw:     pattern,
		isASCII: isASCII(pattern),
	}
	if pattern == "" {
		return prepared
	}
	if prepared.isASCII {
		lower := toLowerASCIIBytes(pattern)
		prepared.lowerASCII = lower
		n := len(lower)
		var digitCounts [10]uint8
		for i := 0; i < n; i++ {
			c := lower[i]
			if i == 0 || !isAlnumByte(lower[i-1]) {
				if c >= 'a' && c <= 'z' {
					prepared.slopeOneLetters |= uint32(1) << (c - 'a')
				} else if c >= '0' && c <= '9' {
					prepared.slopeOneDigit = true
				}
			}
			if c >= '0' && c <= '9' {
				d := c - '0'
				if digitCounts[d] < 3 {
					digitCounts[d]++
					if digitCounts[d] == 2 {
						prepared.digitRepeatMask |= uint16(1) << d
					} else if digitCounts[d] == 3 {
						prepared.hasTripleDigit = true
					}
				}
			}
		}
		if n > 0 {
			suffix := make([]int64, n)
			for q := n - 1; q >= 1; q-- {
				suffix[q-1] = suffix[q] + maxLongStepScore(lower[q-1], lower[q])
			}
			prepared.longSuffixMax = suffix
		}
	}

	prepared.normalizedRunes = normalizeToRunes(pattern, make([]rune, 0, len(pattern)))
	return prepared
}

func maxLongStepScore(prev, curr byte) int64 {
	if isAlnumByte(prev) {
		if prev >= 'a' && prev <= 'z' && curr >= 'a' && curr <= 'z' {
			return 31
		}
		if curr >= '0' && curr <= '9' {
			return 29
		}
		return 21
	}
	if isAlnumByte(curr) {
		return 37
	}
	return 29
}

// MatchesSubsequence compares progress against the composed query length.
func (p *PreparedPattern) MatchesSubsequence(text string) bool {
	return p.AdvanceSubsequence(text, 0) == len(p.normalizedRunes)
}

// AdvanceSubsequence carries a necessary path-match condition across text
// components without joining or retaining them. It does not compute a score.
func (p *PreparedPattern) AdvanceSubsequence(text string, matched int) int {
	for _, r := range normalizeDottedIStacks(text) {
		if matched == len(p.normalizedRunes) {
			break
		}
		if r < 128 {
			if r >= 'A' && r <= 'Z' {
				r += 'a' - 'A'
			}
		} else {
			r = unicode.ToLower(r)
			if normalized, ok := diacriticsMap[r]; ok {
				r = normalized
			}
		}
		if r == p.normalizedRunes[matched] {
			matched++
		}
	}
	return matched
}

// MatchesNormalizedASCII uses byte searches for a lowercase ASCII target. The
// persisted directory index guarantees this precondition; Unicode targets keep
// AdvanceSubsequence so diacritic normalization cannot lose a match.
func (p *PreparedPattern) MatchesNormalizedASCII(text string) bool {
	for _, r := range p.normalizedRunes {
		if r >= 128 {
			return false
		}
		index := strings.IndexByte(text, byte(r))
		if index < 0 {
			return false
		}
		text = text[index+1:]
	}
	return true
}

// FuzzyMatchPrepared matches precomputed text and pattern data with FuzzyMatch semantics.
func FuzzyMatchPrepared(text *PreparedText, pattern *PreparedPattern, usePinYin bool) FuzzyMatchResult {
	if pattern.raw == "" {
		return FuzzyMatchResult{IsMatch: true, Score: 0}
	}
	if text.raw == "" {
		return FuzzyMatchResult{IsMatch: false, Score: 0}
	}
	if text.isASCII && pattern.isASCII {
		return fuzzyMatchASCII(text.raw, pattern.raw)
	}

	return fuzzyMatchRunes(
		text.raw,
		text.originalRunes,
		text.normalizedRunes,
		pattern.normalizedRunes,
		text.hasChinese,
		text.pinyinSegments,
		&text.pinyinLetterUpperBounds,
		usePinYin,
		false,
	)
}

// fuzzyMatchRunes applies the shared scoring pipeline to normalized text and pattern data.
func fuzzyMatchRunes(text string, originalRunes []rune, textRunes []rune, patternRunes []rune, hasChineseChar bool, pinyinSegments []PinyinSegment, pinyinLetterUpperBounds *[26]int, usePinYin, cachePinyin bool) FuzzyMatchResult {
	return fuzzyMatchRunesAtLeast(text, originalRunes, textRunes, patternRunes, hasChineseChar, pinyinSegments, pinyinLetterUpperBounds, usePinYin, cachePinyin, -1<<63)
}

func fuzzyMatchRunesAtLeast(text string, originalRunes []rune, textRunes []rune, patternRunes []rune, hasChineseChar bool, pinyinSegments []PinyinSegment, pinyinLetterUpperBounds *[26]int, usePinYin, cachePinyin bool, minimum int64) FuzzyMatchResult {
	// Try exact match first (highest priority)
	if equalRunes(textRunes, patternRunes) {
		return FuzzyMatchResult{IsMatch: true, Score: ExactScore(len(patternRunes))}
	}

	// Try prefix match (high priority)
	if hasPrefixRunes(textRunes, patternRunes) {
		return FuzzyMatchResult{IsMatch: true, Score: PrefixScore(len(patternRunes))}
	}

	if minimum >= PrefixScore(len(patternRunes)) {
		return FuzzyMatchResult{}
	}
	// A word boundary elsewhere must not pull letters out of a contiguous match.
	// Keep weak substrings as a fallback after pinyin, as before.
	var contiguous FuzzyMatchResult
	if len(patternRunes) > 1 {
		contiguous = bestContiguousRunes(originalRunes, textRunes, patternRunes)
	}
	if contiguous.IsMatch {
		contiguous.Score = rankContiguous(contiguous.Score, len(patternRunes), len(textRunes))
		if contiguous.Score > BaseScore(len(patternRunes)) {
			return contiguous
		}
	} else {
		result := fuzzyMatchCore(originalRunes, textRunes, patternRunes)
		if result.IsMatch {
			if len(patternRunes) >= 2 {
				result.Score = rankScattered(result.Score, len(patternRunes))
			}
			return result
		}
	}

	// Try pinyin matching for Chinese text
	if usePinYin && hasChineseChar {
		n := len(patternRunes)
		// Pronunciation scores cannot displace a literal prefix.
		pinyinUpper := PrefixScore(n) - 1
		if minimum <= pinyinUpper && (pinyinLetterUpperBounds == nil || canPossiblyMatchPinyin(patternRunes, *pinyinLetterUpperBounds)) {
			var pinyinResult FuzzyMatchResult
			// General string matching still memoizes repeated titles. Compiled
			// index scans borrow scratch for their many distinct candidate names.
			if pinyinSegments == nil && !cachePinyin {
				pinyinResult = matchPinyinText(text, patternRunes)
			} else {
				if pinyinSegments == nil {
					pinyinSegments = getPinYin(text)
				}
				pinyinResult = matchPinyinStrict(pinyinSegments, patternRunes)
			}
			if pinyinResult.IsMatch && pinyinResult.Score > contiguous.Score {
				pinyinResult.Score = min(pinyinResult.Score, pinyinUpper)
				return pinyinResult
			}
		}
	}

	// Fallback: substring match (lower score)
	if contiguous.IsMatch {
		return contiguous
	}
	if len(patternRunes) == 1 && slices.Contains(textRunes, patternRunes[0]) {
		return FuzzyMatchResult{IsMatch: true, Score: int64(len(patternRunes))}
	}

	return FuzzyMatchResult{IsMatch: false, Score: 0}
}

// isASCII checks if a string contains only ASCII characters
func isASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= 128 {
			return false
		}
	}
	return true
}

// fuzzyMatchASCII is an optimized path for pure ASCII text and pattern
// It avoids rune conversion entirely, working directly with bytes
func fuzzyMatchASCII(text string, pattern string) FuzzyMatchResult {
	return fuzzyMatchASCIIAtLeast(text, pattern, -1<<63)
}

func fuzzyMatchASCIIAtLeast(text string, pattern string, minimum int64) FuzzyMatchResult {
	return fuzzyMatchASCIILowerAtLeast(text, toLowerASCIIBytes(pattern), nil, minimum)
}

// fuzzyMatchASCIILowerAtLeast avoids fallback work that cannot reach the caller's
// current top-K threshold; equal scores remain eligible for lexical tie breaks.
func fuzzyMatchASCIILowerAtLeast(text string, lowerPattern string, longSuffixMax []int64, minimum int64) FuzzyMatchResult {
	textLen := len(text)
	patternLen := len(lowerPattern)

	if patternLen > textLen {
		return FuzzyMatchResult{IsMatch: false, Score: 0}
	}

	// Exact match check (case-insensitive)
	if textLen == patternLen && equalFoldASCIILower(text, lowerPattern) {
		return FuzzyMatchResult{IsMatch: true, Score: ExactScore(patternLen)}
	}

	// Prefix match check (case-insensitive)
	if hasPrefixFoldASCIILower(text, lowerPattern) {
		return FuzzyMatchResult{IsMatch: true, Score: PrefixScore(patternLen)}
	}

	if minimum >= PrefixScore(patternLen) {
		return FuzzyMatchResult{}
	}
	if patternLen == 1 {
		target := lowerPattern[0]
		firstIdx := -1
		for textIdx := 0; textIdx < textLen; textIdx++ {
			if toLowerByte(text[textIdx]) == target {
				firstIdx = textIdx
				break
			}
		}
		if firstIdx < 0 {
			return FuzzyMatchResult{}
		}
		score := scoreMatch + calculateMatchBonusASCII(text, firstIdx) + calculateLeadingGapPenalty(firstIdx) + calculateTrailingGapPenalty(textLen, firstIdx) + calculateMatchRatioBonus(1, textLen)
		if score >= calculateMinScoreThreshold(1, textLen) {
			return FuzzyMatchResult{IsMatch: true, Score: score}
		}
		if minimum <= 1 {
			return FuzzyMatchResult{IsMatch: true, Score: 1}
		}
		return FuzzyMatchResult{}
	}

	// Reject misses before scanning short candidates for contiguous occurrences.
	optimal := shouldUseOptimalAlignment(textLen, patternLen)
	firstIdx := 0
	if optimal && patternLen > 2 {
		patternIdx := 0
		for textIdx := 0; textIdx < textLen; textIdx++ {
			if toLowerByte(text[textIdx]) == lowerPattern[patternIdx] {
				if patternIdx == 0 {
					firstIdx = textIdx
				}
				patternIdx++
				if patternIdx == patternLen {
					break
				}
			}
		}
		if patternIdx != patternLen {
			return FuzzyMatchResult{}
		}
	}

	// Only compare scattered alignments when no contiguous occurrence exists.
	if contiguous := bestContiguousASCII(text, lowerPattern, firstIdx); contiguous.IsMatch {
		contiguous.Score = rankContiguous(contiguous.Score, patternLen, textLen)
		return contiguous
	}

	if minimum >= BaseScore(patternLen) {
		return FuzzyMatchResult{}
	}
	// The alignment pruners operate on raw points. Invert rankScattered
	// with ceiling division so a tie at the requested rank remains eligible.
	if minimum > 1 {
		span := BaseScore(patternLen) - 1
		minimum = (minimum*alignmentUpperBound(patternLen) + span - 1) / span
	}
	if !optimal {
		return scoreLongASCIILower(text, lowerPattern, longSuffixMax, minimum)
	}

	var score int64
	var found bool
	if patternLen == 2 {
		score, found = scoreTwoASCIILower(text, lowerPattern)
	} else {
		score, found = calculateBestAlignmentScoreASCIILower(text, lowerPattern, firstIdx, minimum)
	}
	if !found || score < calculateMinScoreThreshold(patternLen, textLen) {
		return FuzzyMatchResult{}
	}
	return FuzzyMatchResult{IsMatch: true, Score: rankScattered(score, patternLen)}
}

// scoreLongASCIILower computes the greedy left-most score in a single streaming
// pass without allocating a match-index buffer, aborting early once the running
// score plus remaining step upper bounds fall below minimum.
func scoreLongASCIILower(text string, lowerPattern string, longSuffixMax []int64, minimum int64) FuzzyMatchResult {
	textLen := len(text)
	patternLen := len(lowerPattern)
	ratioBonus := calculateMatchRatioBonus(patternLen, textLen)
	prune := minimum > int64(patternLen) && len(longSuffixMax) == patternLen

	var score int64
	prevMatchIdx := -1
	for patternIdx := 0; patternIdx < patternLen; patternIdx++ {
		start := prevMatchIdx + 1
		limit := textLen
		if prune && prevMatchIdx >= 0 {
			if score+longSuffixMax[patternIdx-1]+ratioBonus < minimum {
				return FuzzyMatchResult{}
			}
			budget := score + 31 + longSuffixMax[patternIdx] + ratioBonus - minimum
			if budget < 2 {
				if start+1 < limit {
					limit = start + 1
				}
			} else if int64(prevMatchIdx)+budget+1 < int64(limit) {
				limit = int(int64(prevMatchIdx) + budget + 1)
			}
		}

		target := lowerPattern[patternIdx]
		matchedIdx := -1
		for textIdx := start; textIdx < limit; textIdx++ {
			if toLowerByte(text[textIdx]) == target {
				matchedIdx = textIdx
				break
			}
		}
		if matchedIdx < 0 {
			return FuzzyMatchResult{}
		}

		score += scoreMatch + calculateMatchBonusASCII(text, matchedIdx)
		if prevMatchIdx >= 0 {
			if matchedIdx == prevMatchIdx+1 {
				score += bonusConsecutive
			} else {
				score += calculateGapPenalty(prevMatchIdx, matchedIdx)
			}
		} else {
			score += calculateLeadingGapPenalty(matchedIdx)
		}
		prevMatchIdx = matchedIdx

		if prune && score+longSuffixMax[patternIdx]+ratioBonus < minimum {
			return FuzzyMatchResult{}
		}
	}

	score += calculateTrailingGapPenalty(textLen, prevMatchIdx) + ratioBonus
	minScore := calculateMinScoreThreshold(patternLen, textLen)
	if score >= minScore {
		if score < minimum {
			return FuzzyMatchResult{}
		}
		return FuzzyMatchResult{IsMatch: true, Score: rankScattered(score, patternLen)}
	}

	return FuzzyMatchResult{}
}

func equalFoldASCIILower(a, lowerB string) bool {
	if len(a) != len(lowerB) {
		return false
	}
	for i := 0; i < len(a); i++ {
		if toLowerByte(a[i]) != lowerB[i] {
			return false
		}
	}
	return true
}

func hasPrefixFoldASCIILower(a, lowerB string) bool {
	if len(a) < len(lowerB) {
		return false
	}
	for i := 0; i < len(lowerB); i++ {
		if toLowerByte(a[i]) != lowerB[i] {
			return false
		}
	}
	return true
}

// contiguousScore applies the same position and compactness rules as a gap-free alignment.
func contiguousScore(textLen, patternLen, start int, bonusAt func(int) int64) int64 {
	score := int64(patternLen*scoreMatch + (patternLen-1)*bonusConsecutive)
	for i := start; i < start+patternLen; i++ {
		score += bonusAt(i)
	}
	return score + calculateLeadingGapPenalty(start) + calculateTrailingGapPenalty(textLen, start+patternLen-1) + calculateMatchRatioBonus(patternLen, textLen)
}

// bestContiguousASCII compares all occurrences because their boundary bonuses can differ.
func bestContiguousASCII(text, lowerPattern string, firstIdx int) FuzzyMatchResult {
	var best FuzzyMatchResult
	for start := firstIdx; start <= len(text)-len(lowerPattern); start++ {
		if toLowerByte(text[start]) != lowerPattern[0] || !hasPrefixFoldASCIILower(text[start+1:], lowerPattern[1:]) {
			continue
		}
		score := contiguousScore(len(text), len(lowerPattern), start, func(i int) int64 {
			return calculateMatchBonusASCII(text, i)
		})
		if !best.IsMatch || score > best.Score {
			best = FuzzyMatchResult{IsMatch: true, Score: score}
		}
	}
	return best
}

// equalFoldASCII checks if two ASCII strings are equal (case-insensitive)
func equalFoldASCII(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := 0; i < len(a); i++ {
		if toLowerByte(a[i]) != toLowerByte(b[i]) {
			return false
		}
	}
	return true
}

// hasPrefixFoldASCII checks if ASCII string a starts with b (case-insensitive)
func hasPrefixFoldASCII(a, b string) bool {
	if len(a) < len(b) {
		return false
	}
	for i := 0; i < len(b); i++ {
		if toLowerByte(a[i]) != toLowerByte(b[i]) {
			return false
		}
	}
	return true
}

// containsFoldASCII checks if an ASCII string contains another (case-insensitive).
func containsFoldASCII(s, substr string) bool {
	if len(substr) == 0 {
		return true
	}
	if len(substr) > len(s) {
		return false
	}

	for start := 0; start <= len(s)-len(substr); start++ {
		matched := true
		for offset := 0; offset < len(substr); offset++ {
			if toLowerByte(s[start+offset]) != toLowerByte(substr[offset]) {
				matched = false
				break
			}
		}
		if matched {
			return true
		}
	}

	return false
}

// toLowerByte converts ASCII byte to lowercase
func toLowerByte(b byte) byte {
	if b >= 'A' && b <= 'Z' {
		return b + ('a' - 'A')
	}
	return b
}

// shouldUseOptimalAlignment keeps DP-style scoring on short texts where it materially helps ranking.
func shouldUseOptimalAlignment(textLen, patternLen int) bool {
	return patternLen > 1 && patternLen <= optimalAlignmentPatternLimit && textLen <= optimalAlignmentTextLimit
}

// calculateMatchBonusASCII returns bonuses tied to a single ASCII match position.
func calculateMatchBonusASCII(text string, matchIdx int) int64 {
	bonus := int64(0)
	if matchIdx == 0 {
		bonus += bonusFirstCharMatch
	}
	if matchIdx == 0 {
		return bonus
	}

	prevChar := text[matchIdx-1]
	currChar := text[matchIdx]
	if prevChar >= 'a' && prevChar <= 'z' && currChar >= 'A' && currChar <= 'Z' {
		bonus += bonusCamelCase
	}
	if isDelimiterByte(prevChar) {
		bonus += bonusBoundary
	}
	if !isAlnumByte(prevChar) && isAlnumByte(currChar) {
		bonus += bonusNonWord
	}

	return bonus
}

// calculateMatchBonus returns bonuses tied to a single normalized rune match position.
func calculateMatchBonus(originalRunes []rune, matchIdx int) int64 {
	bonus := int64(0)
	if matchIdx == 0 {
		bonus += bonusFirstCharMatch
	}
	if matchIdx == 0 {
		return bonus
	}

	prevChar := originalRunes[matchIdx-1]
	currChar := originalRunes[matchIdx]
	if unicode.IsLower(prevChar) && unicode.IsUpper(currChar) {
		bonus += bonusCamelCase
	}
	if isDelimiter(prevChar) {
		bonus += bonusBoundary
	}
	if !unicode.IsLetter(prevChar) && !unicode.IsNumber(prevChar) &&
		(unicode.IsLetter(currChar) || unicode.IsNumber(currChar)) {
		bonus += bonusNonWord
	}

	return bonus
}

// calculateLeadingGapPenalty caps the front-of-string penalty so early misses do not dominate ranking.
func calculateLeadingGapPenalty(matchIdx int) int64 {
	if matchIdx <= 0 {
		return 0
	}

	return max(-maxLeadingPenalty, int64(matchIdx)*scoreGapExtension)
}

// calculateGapPenalty returns the penalty between two matched positions.
func calculateGapPenalty(prevMatchIdx, matchIdx int) int64 {
	gap := matchIdx - prevMatchIdx - 1
	if gap <= 0 {
		return 0
	}

	return scoreGapStart + int64(gap-1)*scoreGapExtension
}

// calculateTrailingGapPenalty softens unmatched suffixes so suffix noise is less punishing than leading noise.
func calculateTrailingGapPenalty(textLen, matchIdx int) int64 {
	if matchIdx < 0 || matchIdx >= textLen-1 {
		return 0
	}

	trailingGap := textLen - matchIdx - 1
	return max(-maxTrailingPenalty, int64(trailingGap)*scoreGapExtension/2)
}

// calculateMatchRatioBonus rewards compact matches regardless of the chosen alignment.
func calculateMatchRatioBonus(patternLen, textLen int) int64 {
	if patternLen*2 <= textLen {
		return 0
	}
	matchRatio := float64(patternLen) / float64(textLen)
	if matchRatio > 0.5 {
		return int64(matchRatio * 10)
	}
	return 0
}

// calculateBestAlignmentScoreASCII finds the highest scoring ASCII alignment for short texts.
func calculateBestAlignmentScoreASCII(text string, pattern string) (int64, bool) {
	return calculateBestAlignmentScoreASCIILower(text, toLowerASCIIBytes(pattern), 0, -1<<63)
}

func calculateBestAlignmentScoreASCIILower(text string, lowerPattern string, firstIdx int, minimum int64) (int64, bool) {
	textLen, patternLen := len(text), len(lowerPattern)
	if patternLen == 0 || patternLen > textLen || patternLen > optimalAlignmentPatternLimit || textLen > optimalAlignmentTextLimit {
		return 0, false
	}
	const absent int64 = -1 << 60
	var bufA, bufB [optimalAlignmentTextLimit]int64
	prev, curr := bufA[:textLen], bufB[:textLen]
	ratioBonus := calculateMatchRatioBonus(patternLen, textLen)
	prune := minimum > int64(patternLen)

	prevRowStart := textLen
	rowMax := absent
	firstChar := lowerPattern[0]
	for i := firstIdx; i < textLen; i++ {
		prev[i] = absent
		if toLowerByte(text[i]) == firstChar {
			score := scoreMatch + calculateMatchBonusASCII(text, i) + calculateLeadingGapPenalty(i)
			prev[i] = score
			if prevRowStart == textLen {
				prevRowStart = i
			}
			if score > rowMax {
				rowMax = score
			}
		}
	}
	if prevRowStart == textLen {
		return 0, false
	}
	if prune && rowMax+int64(patternLen-1)*(scoreMatch+bonusConsecutive+bonusBoundary+bonusNonWord)+ratioBonus < minimum {
		return 0, false
	}

	for p := 1; p < patternLen; p++ {
		bestGap := absent
		rowStart := textLen
		rowMax = absent
		start := max(p, prevRowStart+1)
		target := lowerPattern[p]
		for i := start; i < textLen; i++ {
			curr[i] = absent
			// For a nonconsecutive predecessor j, the transition is
			// prev[j] + j - i - 1. Its prefix maximum replaces the quadratic scan.
			if i >= prevRowStart+2 && prev[i-2] != absent {
				bestGap = max(bestGap, prev[i-2]+int64(i-2))
			}
			if toLowerByte(text[i]) != target {
				continue
			}
			best := absent
			if prev[i-1] != absent {
				best = prev[i-1] + bonusConsecutive
			}
			if bestGap != absent {
				best = max(best, bestGap-int64(i)-1)
			}
			if best != absent {
				score := best + scoreMatch + calculateMatchBonusASCII(text, i)
				curr[i] = score
				if rowStart == textLen {
					rowStart = i
				}
				if score > rowMax {
					rowMax = score
				}
			}
		}
		if rowStart == textLen {
			return 0, false
		}
		if prune && p < patternLen-1 && rowMax+int64(patternLen-1-p)*(scoreMatch+bonusConsecutive+bonusBoundary+bonusNonWord)+ratioBonus < minimum {
			return 0, false
		}
		prev, curr = curr, prev
		prevRowStart = rowStart
	}
	best := absent
	for i := max(patternLen-1, prevRowStart); i < textLen; i++ {
		if prev[i] != absent {
			best = max(best, prev[i]+calculateTrailingGapPenalty(textLen, i))
		}
	}
	if best == absent {
		return 0, false
	}
	return best + ratioBonus, true
}

// calculateBestAlignmentScore finds the highest scoring normalized alignment for short texts.
func calculateBestAlignmentScore(originalRunes []rune, textRunes []rune, patternRunes []rune) (int64, bool) {
	textLen := len(textRunes)
	patternLen := len(patternRunes)
	if patternLen == 0 || patternLen > textLen || patternLen > optimalAlignmentPatternLimit || textLen > optimalAlignmentTextLimit {
		return 0, false
	}

	// For each matched prefix, keep the best base for a future gap and
	// the last endpoint for a possible consecutive match.
	type prefix struct {
		lastIndex int
		lastScore int64
		gapBase   int64
	}
	var prefixes [optimalAlignmentPatternLimit]prefix
	const absent int64 = -1 << 60
	best := absent
	reached := 0 // number of prefixes with a score
	for i, r := range textRunes {
		// Walk backwards so this text rune cannot match twice.
		var match int64
		for p := min(reached, patternLen-1); p >= 0; p-- {
			if r != patternRunes[p] {
				continue
			}
			if match == 0 {
				match = scoreMatch + calculateMatchBonus(originalRunes, i)
			}
			score := match
			if p == 0 {
				score += calculateLeadingGapPenalty(i)
			} else {
				prev := &prefixes[p-1]
				// For an endpoint j, maximize score[j] - j*extension
				// once. At j == i-1, the consecutive bonus (+5) beats
				// the extrapolated gap (start - extension, or -2).
				from := prev.gapBase + scoreGapStart + int64(i-2)*scoreGapExtension
				if prev.lastIndex == i-1 {
					from = max(from, prev.lastScore+bonusConsecutive)
				}
				score += from
			}
			if p == patternLen-1 {
				best = max(best, score+calculateTrailingGapPenalty(textLen, i))
				continue
			}
			state := &prefixes[p]
			state.lastIndex, state.lastScore = i, score
			base := score - int64(i)*scoreGapExtension
			if p == reached {
				state.gapBase = base
				reached++
			} else {
				state.gapBase = max(state.gapBase, base)
			}
		}
	}
	if best == absent {
		return 0, false
	}
	return best + calculateMatchRatioBonus(patternLen, textLen), true
}

// calculateScoreASCII calculates match score for ASCII fuzzy match.
func calculateScoreASCII(text string, matchedIndexes []int, patternLen int) int64 {
	if len(matchedIndexes) == 0 {
		return 0
	}

	var score int64 = 0
	prevMatchIdx := -1

	for i, matchIdx := range matchedIndexes {
		score += scoreMatch + calculateMatchBonusASCII(text, matchIdx)
		if i > 0 && matchIdx == prevMatchIdx+1 {
			score += bonusConsecutive
		}
		if prevMatchIdx >= 0 {
			score += calculateGapPenalty(prevMatchIdx, matchIdx)
		} else {
			score += calculateLeadingGapPenalty(matchIdx)
		}
		prevMatchIdx = matchIdx
	}

	score += calculateTrailingGapPenalty(len(text), prevMatchIdx)
	score += calculateMatchRatioBonus(patternLen, len(text))
	return score
}

// isDelimiterByte checks if byte is a delimiter
func isDelimiterByte(b byte) bool {
	switch b {
	case ' ', '-', '_', '.', '/', '\\', ':', ',', ';', '(', ')', '[', ']', '{', '}':
		return true
	}
	return false
}

// isAlnumByte checks if byte is alphanumeric
func isAlnumByte(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9')
}

// toLowerASCII is a fast path for lowercase conversion of ASCII letters
func toLowerASCII(r rune) rune {
	if r >= 'A' && r <= 'Z' {
		return r + ('a' - 'A')
	}
	return r
}

// Maximum allowed consecutive skipped syllables before rejecting match
// This prevents matching scattered syllables like "道"..."沿" in "J道:解惑授道-国际软件架构前沿"
const maxConsecutiveSkippedSyllables = 3

type pinyinSearchState struct {
	patternIdx          int
	consecutiveSkipped  int
	matchedSyllables    int
	score               int64
	lastMatchWasPartial bool
	matchMode           int // 0: Any, 1: FirstLetter, 2: FullPinyin
}

// buildPinyinLetterUpperBounds computes a lossless letter-count upper bound across pinyin variants.
func buildPinyinLetterUpperBounds(segments []PinyinSegment) [26]int {
	var total [26]int
	for _, segment := range segments {
		var segmentMaximum [26]int
		for _, syllable := range segment.Syllables {
			var syllableCounts [26]int
			for i := 0; i < len(syllable); i++ {
				letter := toLowerByte(syllable[i])
				if letter >= 'a' && letter <= 'z' {
					syllableCounts[letter-'a']++
				}
			}
			for i, count := range syllableCounts {
				if count > segmentMaximum[i] {
					segmentMaximum[i] = count
				}
			}
		}
		for i, count := range segmentMaximum {
			total[i] += count
		}
	}
	return total
}

// canPossiblyMatchPinyin rejects only patterns whose letter counts exceed every possible pinyin path.
func canPossiblyMatchPinyin(patternRunes []rune, upperBounds [26]int) bool {
	var required [26]int
	for _, patternRune := range patternRunes {
		patternRune = toLowerASCII(patternRune)
		if patternRune < 'a' || patternRune > 'z' {
			return true
		}
		index := patternRune - 'a'
		required[index]++
		if required[index] > upperBounds[index] {
			return false
		}
	}
	return true
}

// matchPinyinStrict performs strict pinyin matching using segment graph.
// Only allows: all first letters (e.g., "nh" for "你好") OR all full pinyin (e.g., "nihao" for "你好")
// Does NOT allow mixed mode (e.g., "nhao" or "nih")
// Now uses a state-based search (limited beam) to handle polyphonic ambiguities without exponential complexity.
func matchPinyinStrict(segments []PinyinSegment, patternRunes []rune) FuzzyMatchResult {
	if len(segments) == 0 {
		return FuzzyMatchResult{IsMatch: false, Score: 0}
	}

	bestScore := int64(0)
	matched := false

	// Check 1: Exact first letters match / prefix match
	// Iterate pattern and segments in lockstep
	// For pattern[i], it must match one of segments[i].FirstLetters
	firstLetMatch := true
	firstLetScore := int64(0)

	if len(patternRunes) <= len(segments) {
		for i, r := range patternRunes {
			seg := segments[i]
			found := false
			for _, fl := range seg.FirstLetters {
				if fl == r {
					found = true
					break
				}
			}
			if !found {
				firstLetMatch = false
				break
			}
		}

		if firstLetMatch {
			// Calculate score for first letter match
			if len(patternRunes) == len(segments) {
				firstLetScore = bonusExactMatch + int64(len(patternRunes)*scoreMatch)
			} else {
				firstLetScore = bonusPrefixMatch + int64(len(patternRunes)*scoreMatch) + bonusFirstCharMatch
			}
			matched = true
			bestScore = firstLetScore
		}
	}

	// Check 2: Syllable-level matching (Beam Search)
	// If first letter exact match found, it's likely the best, but full pinyin might have higher score?
	// Usually Exact First Letters is very high. Let's keep checking syllables just in case (e.g. fewer skips).
	// Actually, "Exact First Letter" is usually unbeatable unless Full Pinyin is also Exact.

	const (
		ModeAny         = 0
		ModeFirstLetter = 1
		ModeFullPinyin  = 2
	)

	// Active states
	statesPtr := getSearchStateBuffer()
	states := *statesPtr
	if cap(states) < 1 {
		states = make([]pinyinSearchState, 1)
	} else {
		states = states[:1]
	}
	states[0] = pinyinSearchState{0, 0, 0, 0, false, ModeAny}
	*statesPtr = states

	// Pre-allocate next states buffer
	nextStatesPtr := getSearchStateBuffer()
	nextStates := *nextStatesPtr
	if cap(nextStates) < 32 {
		nextStates = make([]pinyinSearchState, 0, 32)
	} else {
		nextStates = nextStates[:0]
	}
	*nextStatesPtr = nextStates
	defer func() {
		// Appends and swaps can replace either backing array. Return the final
		// buffers so a later match does not repeat the same growth allocation.
		*statesPtr, *nextStatesPtr = states[:0], nextStates[:0]
		putSearchStateBuffer(statesPtr)
		putSearchStateBuffer(nextStatesPtr)
	}()

	// Optimization: Use flat slices instead of map for deduplication
	// Key space: (PatternIdx+1) * (MaxMatched+1) * 3 (Modes) * (MaxSkips+1)
	rows := len(patternRunes) + 1
	// Every matched segment consumes at least one pattern rune. Long filenames
	// therefore need no states for more matches than the pattern can contain.
	cols1 := min(len(segments), len(patternRunes)) + 1
	cols2 := 3 * (maxConsecutiveSkippedSyllables + 1)
	size := rows * cols1 * cols2

	// Use pool to avoid allocation
	bestScoresPtr := getInt64Buffer()
	defer putInt64Buffer(bestScoresPtr)
	bestScores := *bestScoresPtr
	if cap(bestScores) < size {
		bestScores = make([]int64, size)
	} else {
		bestScores = bestScores[:size]
	}
	*bestScoresPtr = bestScores

	bestIndexPtr := getIntBuffer()
	defer putIntBuffer(bestIndexPtr)
	bestIndex := *bestIndexPtr
	if cap(bestIndex) < size {
		bestIndex = make([]int, size)
	} else {
		bestIndex = bestIndex[:size]
	}
	*bestIndexPtr = bestIndex

	generationPtr := getUint32Buffer()
	defer putUint32Buffer(generationPtr)
	generation := *generationPtr
	if cap(generation) < size {
		generation = make([]uint32, size)
	} else {
		generation = generation[:size]
	}
	*generationPtr = generation

	// Pooled markers belong to previous searches, whose index buffers may differ.
	// Reset them before using local generations to avoid stale indices and counter wraparound.
	clear(generation)
	var currentGen uint32

	for segIdx, seg := range segments {
		nextStates = nextStates[:0]
		currentGen++

		for _, state := range states {
			// Early graduation: if pattern is fully matched, record score and don't continue searching
			if state.patternIdx == len(patternRunes) && state.matchedSyllables > 0 {
				finalScore := state.score + calculateMatchRatioBonus(state.matchedSyllables, len(segments))
				if state.matchedSyllables == len(segments) && !state.lastMatchWasPartial {
					finalScore += bonusExactMatch
				} else if state.matchedSyllables == segIdx && !state.lastMatchWasPartial {
					finalScore += bonusPrefixMatch
				}
				if !matched || finalScore > bestScore {
					bestScore = finalScore
					matched = true
				}
				continue
			}

			// Branch 1: Skip this segment (syllable)
			if state.matchedSyllables == 0 || state.consecutiveSkipped < maxConsecutiveSkippedSyllables {
				newScore := state.score
				if state.matchedSyllables > 0 {
					if state.consecutiveSkipped == 0 {
						newScore += scoreGapStart
					} else {
						newScore += scoreGapExtension
					}
				}
				newSkips := state.consecutiveSkipped + 1
				effectiveSkips := newSkips
				if effectiveSkips > maxConsecutiveSkippedSyllables {
					effectiveSkips = maxConsecutiveSkippedSyllables
				}

				// Key: (patternIdx * cols1 + matchedSyllables) * cols2 + Mode * 4 + Skips
				idx := (state.patternIdx*cols1+state.matchedSyllables)*cols2 + state.matchMode*4 + effectiveSkips
				if generation[idx] != currentGen || newScore > bestScores[idx] {
					newState := pinyinSearchState{
						patternIdx:          state.patternIdx,
						consecutiveSkipped:  effectiveSkips,
						matchedSyllables:    state.matchedSyllables,
						score:               newScore,
						lastMatchWasPartial: false,
						matchMode:           state.matchMode,
					}
					if generation[idx] == currentGen {
						nextStates[bestIndex[idx]] = newState
					} else {
						bestIndex[idx] = len(nextStates)
						generation[idx] = currentGen
						nextStates = append(nextStates, newState)
					}
					bestScores[idx] = newScore
				}
			}

			// Branch 2: Try to match
			if state.patternIdx < len(patternRunes) {
				for sylIdx, syllable := range seg.Syllables {
					remainingRunes := len(patternRunes) - state.patternIdx
					syllableLen := len(syllable)

					// 1. Try Full Syllable Match
					if remainingRunes >= syllableLen {
						if matchASCIIPrefix(patternRunes[state.patternIdx:state.patternIdx+syllableLen], syllable) {
							// Literal blocks do not switch Chinese matching modes. A
							// filename such as Wox测试2026.txt must accept woxcs2026.
							if syllableLen == 1 || !seg.IsChinese || state.matchMode != ModeFirstLetter {
								newScore := state.score + scoreMatch*2
								if state.matchedSyllables > 0 && state.consecutiveSkipped == 0 {
									newScore += bonusConsecutive
								}

								newMode := state.matchMode
								if syllableLen > 1 && seg.IsChinese {
									newMode = ModeFullPinyin
								}

								newPatternIdx := state.patternIdx + syllableLen
								newMatchedSyllables := state.matchedSyllables + 1
								idx := (newPatternIdx*cols1+newMatchedSyllables)*cols2 + newMode*4 + 0

								if generation[idx] != currentGen || newScore > bestScores[idx] {
									newState := pinyinSearchState{
										patternIdx:          newPatternIdx,
										consecutiveSkipped:  0,
										matchedSyllables:    newMatchedSyllables,
										score:               newScore,
										lastMatchWasPartial: false,
										matchMode:           newMode,
									}
									if generation[idx] == currentGen {
										nextStates[bestIndex[idx]] = newState
									} else {
										bestIndex[idx] = len(nextStates)
										generation[idx] = currentGen
										nextStates = append(nextStates, newState)
									}
									bestScores[idx] = newScore
								}
							}
						}
					}

					// 2. Try Partial Match (Prefix)
					if remainingRunes < syllableLen {
						if matchASCIIPrefix(patternRunes[state.patternIdx:], syllable[:remainingRunes]) {
							// Sub-case A: Length 1 (First Letter)
							if remainingRunes == 1 {
								// A partial final syllable must allow the same skips as its complete form.
								if state.matchMode == ModeFullPinyin {
									newScore := state.score + scoreMatch
									if state.matchedSyllables > 0 && state.consecutiveSkipped == 0 {
										newScore += bonusConsecutive
									}

									newPatternIdx := state.patternIdx + 1
									newMatchedSyllables := state.matchedSyllables + 1
									idx := (newPatternIdx*cols1+newMatchedSyllables)*cols2 + ModeFullPinyin*4 + 0

									if generation[idx] != currentGen || newScore > bestScores[idx] {
										newState := pinyinSearchState{
											patternIdx:          newPatternIdx,
											consecutiveSkipped:  0,
											matchedSyllables:    newMatchedSyllables,
											score:               newScore,
											lastMatchWasPartial: true,
											matchMode:           ModeFullPinyin,
										}
										if generation[idx] == currentGen {
											nextStates[bestIndex[idx]] = newState
										} else {
											bestIndex[idx] = len(nextStates)
											generation[idx] = currentGen
											nextStates = append(nextStates, newState)
										}
										bestScores[idx] = newScore
									}
								} else if state.matchMode != ModeFullPinyin {
									newScore := state.score + scoreMatch + 5
									if state.matchedSyllables > 0 && state.consecutiveSkipped == 0 {
										newScore += bonusConsecutive
									}

									newMode := ModeFirstLetter
									newPatternIdx := state.patternIdx + 1
									newMatchedSyllables := state.matchedSyllables + 1
									idx := (newPatternIdx*cols1+newMatchedSyllables)*cols2 + newMode*4 + 0

									if generation[idx] != currentGen || newScore > bestScores[idx] {
										newState := pinyinSearchState{
											patternIdx:          newPatternIdx,
											consecutiveSkipped:  0,
											matchedSyllables:    newMatchedSyllables,
											score:               newScore,
											lastMatchWasPartial: true,
											matchMode:           newMode,
										}
										if generation[idx] == currentGen {
											nextStates[bestIndex[idx]] = newState
										} else {
											bestIndex[idx] = len(nextStates)
											generation[idx] = currentGen
											nextStates = append(nextStates, newState)
										}
										bestScores[idx] = newScore
									}
								}
							} else {
								// Sub-case B: Length > 1
								if (!seg.IsChinese || state.matchMode != ModeFirstLetter) && (state.consecutiveSkipped == 0 || state.matchMode == ModeFullPinyin) {
									newScore := state.score + int64(remainingRunes)*scoreMatch
									if state.matchedSyllables > 0 && state.consecutiveSkipped == 0 {
										newScore += bonusConsecutive
									}

									newMode := state.matchMode
									if seg.IsChinese {
										newMode = ModeFullPinyin
									}
									newPatternIdx := state.patternIdx + remainingRunes
									newMatchedSyllables := state.matchedSyllables + 1
									idx := (newPatternIdx*cols1+newMatchedSyllables)*cols2 + newMode*4 + 0

									if generation[idx] != currentGen || newScore > bestScores[idx] {
										newState := pinyinSearchState{
											patternIdx:          newPatternIdx,
											consecutiveSkipped:  0,
											matchedSyllables:    newMatchedSyllables,
											score:               newScore,
											lastMatchWasPartial: true,
											matchMode:           newMode,
										}
										if generation[idx] == currentGen {
											nextStates[bestIndex[idx]] = newState
										} else {
											bestIndex[idx] = len(nextStates)
											generation[idx] = currentGen
											nextStates = append(nextStates, newState)
										}
										bestScores[idx] = newScore
									}
								}
							}
						}
					}

					// 3. Try First Letter Match (Explicit)
					// This allows matching the first letter of a syllable even if we have more characters remaining in the pattern.
					// e.g. Pattern "qqyy" matching "QQ音乐" (QQ, Yin, Yue).
					// "QQ" consumes "qq" (Full Match). "Yin" consumes "y" (First Letter Match). "Yue" consumes "y" (First Letter Match).
					// Without this, "Yin" vs "yy" would fail both Full Match (yy!=yin) and Partial Match (yy not prefix of yin).
					if remainingRunes > 1 && syllableLen > 1 {
						firstLetter := seg.FirstLetters[sylIdx]
						if patternRunes[state.patternIdx] == firstLetter {
							if state.matchMode != ModeFullPinyin {
								newScore := state.score + scoreMatch + 5
								if state.matchedSyllables > 0 && state.consecutiveSkipped == 0 {
									newScore += bonusConsecutive
								}

								newMode := ModeFirstLetter
								newPatternIdx := state.patternIdx + 1
								newMatchedSyllables := state.matchedSyllables + 1
								idx := (newPatternIdx*cols1+newMatchedSyllables)*cols2 + newMode*4 + 0

								if generation[idx] != currentGen || newScore > bestScores[idx] {
									newState := pinyinSearchState{
										patternIdx:          newPatternIdx,
										consecutiveSkipped:  0,
										matchedSyllables:    newMatchedSyllables,
										score:               newScore,
										lastMatchWasPartial: false, // It's a full match of the first letter logic
										matchMode:           newMode,
									}
									if generation[idx] == currentGen {
										nextStates[bestIndex[idx]] = newState
									} else {
										bestIndex[idx] = len(nextStates)
										generation[idx] = currentGen
										nextStates = append(nextStates, newState)
									}
									bestScores[idx] = newScore
								}
							}
						}
					}
				}
			}
		}

		states, nextStates = nextStates, states
		if len(states) == 0 {
			break
		}
	}

	// Find best finished state
	for _, state := range states {
		if state.patternIdx == len(patternRunes) && state.matchedSyllables > 0 {
			finalScore := state.score + calculateMatchRatioBonus(state.matchedSyllables, len(segments))
			if state.matchedSyllables == len(segments) && !state.lastMatchWasPartial {
				finalScore += bonusExactMatch
			}

			if !matched || finalScore > bestScore {
				bestScore = finalScore
				matched = true
			}
		}
	}

	return FuzzyMatchResult{IsMatch: matched, Score: bestScore}
}

// matchASCIIPrefix checks if pattern runes match the start of an ASCII string (case-insensitive)
// This avoids allocations from strings.ToLower and []rune conversion
func matchASCIIPrefix(pattern []rune, s string) bool {
	if len(pattern) > len(s) {
		return false
	}
	for i, pr := range pattern {
		sr := rune(s[i])
		// Normalize both to lowercase for comparison
		if toLowerASCII(pr) != toLowerASCII(sr) {
			return false
		}
	}
	return true
}

// fuzzyMatchCore performs the core matching algorithm
func fuzzyMatchCore(originalRunes []rune, textRunes []rune, patternRunes []rune) FuzzyMatchResult {
	textLen := len(textRunes)
	patternLen := len(patternRunes)

	if patternLen == 0 {
		return FuzzyMatchResult{IsMatch: true, Score: 0}
	}
	if textLen == 0 || patternLen > textLen {
		return FuzzyMatchResult{IsMatch: false, Score: 0}
	}

	if shouldUseOptimalAlignment(textLen, patternLen) {
		// Reject misses before scoring. The optimal scorer doesn't need the
		// greedy positions used by the long-text heuristic.
		remaining := textRunes
		for _, target := range patternRunes {
			i := slices.Index(remaining, target)
			if i < 0 {
				return FuzzyMatchResult{}
			}
			remaining = remaining[i+1:]
		}
		score, ok := calculateBestAlignmentScore(originalRunes, textRunes, patternRunes)
		if !ok || score < calculateMinScoreThreshold(patternLen, textLen) {
			return FuzzyMatchResult{}
		}
		return FuzzyMatchResult{IsMatch: true, Score: score}
	}

	// Use pooled buffer for matchedIndexes
	matchedIndexesPtr := getIntBuffer()

	// Ensure we have space for patternLen
	matchedIndexes := *matchedIndexesPtr
	if cap(matchedIndexes) < patternLen {
		matchedIndexes = make([]int, patternLen)
	} else {
		matchedIndexes = matchedIndexes[:patternLen]
	}
	*matchedIndexesPtr = matchedIndexes // Update pool pointer

	// Phase 1: distinct sequential scan to find the *first possible* valid match
	// This replaces the existence check call and the fallback logic
	// Optimizes for "No Match" speed (via fail fast) by combining check and record
	patternIdx := 0
	for textIdx := 0; textIdx < textLen && patternIdx < patternLen; textIdx++ {
		if textRunes[textIdx] == patternRunes[patternIdx] {
			matchedIndexes[patternIdx] = textIdx
			patternIdx++
		}
	}

	if patternIdx != patternLen {
		// Optimization: Put buffer back immediately if no match
		putIntBuffer(matchedIndexesPtr)
		return FuzzyMatchResult{IsMatch: false, Score: 0}
	}

	// Phase 2: heuristic optimization (improve match positions)
	// Try to shift matches to better positions (boundaries) if possible
	improveMatchPositions(originalRunes, textRunes, patternRunes, matchedIndexes)

	// Calculate final score
	score := calculateScore(originalRunes, textRunes, matchedIndexes, patternLen)

	// We are done with the buffer
	if matchedIndexesPtr != nil {
		putIntBuffer(matchedIndexesPtr)
	}

	// Apply minimum score threshold
	minScore := calculateMinScoreThreshold(patternLen, textLen)
	if score < minScore {
		return FuzzyMatchResult{IsMatch: false, Score: 0}
	}

	return FuzzyMatchResult{IsMatch: true, Score: score}
}

// improveMatchPositions tries to shift matches to better positions (boundaries/camelCase)
// It assumes matchedIndexes contains a valid match set (left-most)
func improveMatchPositions(originalRunes []rune, textRunes []rune, patternRunes []rune, matchedIndexes []int) {
	textLen := len(textRunes)
	patternLen := len(patternRunes)

	// Iterate backwards to allow shifting right-side matches further right?
	// Actually, iterating forward is safer to maintain order with fixed right-side constraints?
	// Constraint: matchedIndexes[i] < matchedIndexes[i+1]
	// If we start from left:
	// range for i is (matchedIndexes[i], matchedIndexes[i+1])
	// We can search in this gap for a 'better' match for pattern[i].

	// We only look ahead a small amount to avoid scanning whole strings
	const maxScanDist = 10

	for i := 0; i < patternLen; i++ {
		currentIdx := matchedIndexes[i]

		// If current is already a boundary, we are happy (greedy) regarding this specific character
		// (Unless a later boundary is "better"? No, usually first boundary is best for prefix/consecutive reasons)
		if isBoundaryChar(originalRunes, currentIdx) {
			// Mark as boundary for score calculation?
			// We can use negative index to flag boundary state to calculateScore,
			// BUT calculateScore needs positive indices to calculate gaps.
			// Let's stick to just finding the index.
			continue
		}

		// It's not a boundary. Can we find a boundary occurrence of pattern[i] appearing later?
		// Limit: up to next match index or maxScanDist
		limit := textLen
		if i < patternLen-1 {
			limit = matchedIndexes[i+1]
		}

		scanEnd := currentIdx + maxScanDist
		if scanEnd < limit {
			limit = scanEnd
		}

		// Scan forward
		foundBetter := false
		bestNewIdx := -1

		for next := currentIdx + 1; next < limit; next++ {
			if textRunes[next] == patternRunes[i] {
				if isBoundaryChar(originalRunes, next) {
					bestNewIdx = next
					foundBetter = true
					break // Found a boundary, take it!
				}
			}
		}

		if foundBetter {
			matchedIndexes[i] = bestNewIdx
		}
	}
}

// calculateScore computes the match score based on multiple factors
func calculateScore(originalRunes []rune, textRunes []rune, matchedIndexes []int, patternLen int) int64 {
	if len(matchedIndexes) == 0 {
		return 0
	}

	var score int64 = 0
	prevMatchIdx := -1

	for i, matchIdx := range matchedIndexes {
		score += scoreMatch + calculateMatchBonus(originalRunes, matchIdx)
		if i > 0 && matchIdx == prevMatchIdx+1 {
			score += bonusConsecutive
		}
		if prevMatchIdx >= 0 {
			score += calculateGapPenalty(prevMatchIdx, matchIdx)
		} else {
			score += calculateLeadingGapPenalty(matchIdx)
		}

		prevMatchIdx = matchIdx
	}

	score += calculateTrailingGapPenalty(len(textRunes), prevMatchIdx)
	score += calculateMatchRatioBonus(patternLen, len(textRunes))
	return score
}

// calculateMinScoreThreshold calculates the minimum acceptable score for a match
// Based on pattern length and text length to filter out low-quality scattered matches
func calculateMinScoreThreshold(patternLen int, textLen int) int64 {
	// Stricter thresholds to filter out scattered/random matches
	// We want: prefix matches, boundary matches, or highly consecutive matches

	if patternLen == 1 {
		// Single character must be at boundary or first position
		if textLen <= 2 {
			return scoreMatch // Very short text, ok
		}
		// Require boundary match (first char or after delimiter/camelCase)
		return scoreMatch + bonusBoundary
	}

	if patternLen == 2 {
		// Two characters: require some quality (consecutive or boundary)
		if textLen <= 4 {
			return scoreMatch * 2
		}
		// Longer text: need consecutive or boundary bonus
		return scoreMatch*2 + bonusConsecutive
	}

	if patternLen == 3 {
		// Three characters: require decent quality
		if textLen <= 6 {
			return int64(patternLen * scoreMatch * 2 / 3)
		}
		// Longer text: stricter requirement
		return int64(patternLen*scoreMatch*2/3) + bonusConsecutive
	}

	// For 4+ character patterns:
	// Calculate based on ratio - scattered matches over long text are low quality
	ratio := float64(patternLen) / float64(textLen)

	if ratio < 0.15 {
		// Pattern is very small relative to text - require high quality
		// e.g., "test" in "Microsoft Remote Desktop" (4/25 = 0.16)
		return int64(patternLen * scoreMatch)
	}

	if ratio < 0.3 {
		// Pattern is small relative to text
		return int64(patternLen * scoreMatch * 3 / 4)
	}

	if ratio < 0.5 {
		// Moderate ratio
		return int64(patternLen * scoreMatch * 2 / 3)
	}

	// Pattern is large relative to text - more lenient
	return int64(patternLen * scoreMatch / 2)
}

// Helper functions

// Only compose Latin accents already handled by diacriticsMap. Removing
// arbitrary combining marks would change other scripts and emoji. Each pair
// folds to the same letter as its base, so the normalized rune stays valid.
var latinAccents = func() map[[2]rune]rune {
	// U+0344 decomposes into two marks (diaeresis and acute).
	pairs := map[[2]rune]rune{
		{'u', '\u0344'}: 'ǘ',
		{'U', '\u0344'}: 'Ǘ',
	}
	for letter := range diacriticsMap {
		if !unicode.Is(unicode.Latin, letter) {
			continue
		}
		parts := []rune(norm.NFD.String(string(letter)))
		// In partially composed input the final mark may differ from NFD
		// order (ê + dot below). Only accept canonical recompositions.
		for i := 1; i < len(parts); i++ {
			mark := parts[i]
			base := []rune(norm.NFC.String(string(parts[:i]) + string(parts[i+1:])))
			if len(base) != 1 || norm.NFC.String(string(base)+string(mark)) != string(letter) {
				continue
			}
			// Some mappings are listed only in lowercase. Directory keys
			// also lowercase before matching, turning I + dot into i + dot.
			pairs[[2]rune{unicode.ToLower(base[0]), mark}] = unicode.ToLower(letter)
			pairs[[2]rune{unicode.ToUpper(base[0]), mark}] = unicode.ToUpper(letter)
		}
	}
	return pairs
}()

// A second mark can sort before the dot (İ + macron below). Decompose
// only these stacks so unrelated letters and scripts keep their spelling.
func normalizeDottedIStacks(s string) string {
	if !strings.Contains(s, "İ") && !strings.Contains(s, "\u0307") {
		return s
	}
	var out strings.Builder
	start := 0
	for i, r := range s {
		var after string
		switch {
		case r == 'İ':
			after = s[i+len("İ"):]
		case (r == 'I' || r == 'i') && strings.HasPrefix(s[i+1:], "\u0307"):
			after = s[i+len("i\u0307"):]
		default:
			continue
		}
		next, _ := utf8.DecodeRuneInString(after)
		if !unicode.IsMark(next) {
			continue
		}
		end := i + norm.NFD.NextBoundaryInString(s[i:], true)
		cluster := s[i:end]
		if decomposed := norm.NFD.String(cluster); decomposed != cluster {
			out.WriteString(s[start:i])
			out.WriteString(decomposed)
			start = end
		}
	}
	if start == 0 {
		return s
	}
	out.WriteString(s[start:])
	return out.String()
}

// suffix starts at the combining mark. Only fold aliases when a supported
// Latin pair exists, leaving standalone marks and other scripts untouched.
func composeLatinAccent(base, mark rune, suffix string) (rune, bool) {
	switch mark {
	case '\u0340':
		mark = '\u0300'
	case '\u0341':
		mark = '\u0301'
	case '\u0307':
		// I + dot composes to İ, but i + dot folds back to i and could
		// absorb a second mark. Keep both stacks literal for equal scores.
		if base == 'i' || base == 'I' {
			next, _ := utf8.DecodeRuneInString(suffix[len("\u0307"):])
			if unicode.IsMark(next) {
				return 0, false
			}
		}
	}
	composed, ok := latinAccents[[2]rune{base, mark}]
	return composed, ok
}

// normalizeToRunes converts string to lowercase and removes diacritics, appending to buf
func normalizeToRunes(s string, buf []rune) []rune {
	s = normalizeDottedIStacks(s)
	var previous rune
	for i, r := range s {
		if r >= 0x300 && r <= 0x36F {
			if composed, ok := composeLatinAccent(previous, r, s[i:]); ok {
				previous = composed
				continue
			}
		}
		previous = r
		// ASCII fast path
		if r < 128 {
			if 'A' <= r && r <= 'Z' {
				r += 'a' - 'A'
			}
			buf = append(buf, r)
			continue
		}

		// Convert to lowercase
		r = unicode.ToLower(r)

		// Remove diacritics by mapping to base character
		if normalized, ok := diacriticsMap[r]; ok {
			buf = append(buf, normalized)
		} else {
			buf = append(buf, r)
		}
	}

	return buf
}

// processText normalizes text, populates original buffer, and detects Chinese in one pass
func processText(text string, origBufPtr *[]rune, normBufPtr *[]rune) (hasChinese bool) {
	orig := *origBufPtr
	norm := *normBufPtr

	hasChinese = false
	text = normalizeDottedIStacks(text)
	for i, r := range text {
		if r >= 0x300 && r <= 0x36F && len(orig) > 0 {
			if composed, ok := composeLatinAccent(orig[len(orig)-1], r, text[i:]); ok {
				orig[len(orig)-1] = composed
				continue
			}
		}
		orig = append(orig, r)

		// ASCII fast path (most common case)
		if r < 128 {
			if 'A' <= r && r <= 'Z' {
				r += 'a' - 'A'
			}
			norm = append(norm, r)
			continue
		}

		// Check for Chinese (U+4E00 - U+9FFF covers vast majority)
		// Chinese characters don't have case, so we can skip ToLower
		if r >= 0x4E00 && r <= 0x9FFF {
			hasChinese = true
			norm = append(norm, r)
			continue
		}

		// Extended CJK check (less common)
		if unicode.Is(unicode.Han, r) {
			hasChinese = true
			norm = append(norm, r)
			continue
		}

		// For diacritics range (Latin/Greek/Cyrillic), apply ToLower and diacritics mapping
		// Only lookup map for characters in relevant blocks
		// The highest character in our map is around U+2122. Safe cutoff U+3000.
		if r < 0x3000 {
			// Apply lowercase conversion for Latin-range characters
			r = unicode.ToLower(r)
			if normalized, ok := diacriticsMap[r]; ok {
				norm = append(norm, normalized)
			} else {
				norm = append(norm, r)
			}
		} else {
			// Other non-ASCII, non-Chinese characters (rare)
			norm = append(norm, r)
		}
	}

	*origBufPtr = orig
	*normBufPtr = norm
	return hasChinese
}

// Helper functions for rune slices

func equalRunes(a, b []rune) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func hasPrefixRunes(s, prefix []rune) bool {
	return len(s) >= len(prefix) && equalRunes(s[:len(prefix)], prefix)
}

// bestContiguousRunes matches normalized characters but scores the original casing and boundaries.
func bestContiguousRunes(original, text, pattern []rune) FuzzyMatchResult {
	var best FuzzyMatchResult
	for start := 0; start <= len(text)-len(pattern); start++ {
		if text[start] != pattern[0] || !hasPrefixRunes(text[start+1:], pattern[1:]) {
			continue
		}
		score := contiguousScore(len(text), len(pattern), start, func(i int) int64 {
			return calculateMatchBonus(original, i)
		})
		if !best.IsMatch || score > best.Score {
			best = FuzzyMatchResult{IsMatch: true, Score: score}
		}
	}
	return best
}

// isBoundaryChar checks if the character at the given index is at a word boundary
func isBoundaryChar(runes []rune, idx int) bool {
	if idx == 0 {
		return true
	}
	if idx >= len(runes) {
		return false
	}

	prev := runes[idx-1]
	curr := runes[idx]

	// CamelCase boundary
	if unicode.IsLower(prev) && unicode.IsUpper(curr) {
		return true
	}

	// After delimiter
	if isDelimiter(prev) {
		return true
	}

	// Non-letter/number to letter/number transition
	if !unicode.IsLetter(prev) && !unicode.IsNumber(prev) &&
		(unicode.IsLetter(curr) || unicode.IsNumber(curr)) {
		return true
	}

	return false
}

// isDelimiter checks if a rune is a delimiter character
func isDelimiter(r rune) bool {
	switch r {
	case ' ', '-', '_', '.', '/', '\\', ':', ',', ';', '(', ')', '[', ']', '{', '}':
		return true
	}
	return false
}

// ASCIIScoreHints packs a conservative position-bonus bound for each letter
// into two bits. Rounding 10 and 12 to 12 preserves every possible alignment.
func ASCIIScoreHints(text string) uint64 {
	first, _ := ASCIINameScoreHints(text)
	return first
}

// ASCIINameScoreHints retains the two highest bonuses for each letter and digit
// plus digit repetition masks in the upper bits, so repeated query characters
// cannot claim one good boundary more than once.
func ASCIINameScoreHints(text string) (uint64, uint64) {
	originalLen := len(text)
	text = strings.TrimSpace(text)
	var hints, second uint64
	if len(text) > 0 {
		hints = uint64(toLowerByte(text[0])) << 52
	}
	if len(text) != originalLen {
		hints |= uint64(1) << 59
	}
	var digitTop, digitSecond uint64
	var digitCounts [10]uint8
	var digitRepeatMask uint16
	hasTripleDigit := false
	for i := 0; i < len(text); i++ {
		c := toLowerByte(text[i])
		if (c < 'a' || c > 'z') && (c < '0' || c > '9') {
			continue
		}
		bonus := calculateMatchBonusASCII(text, i)
		value := uint64(0)
		if bonus > 12 {
			value = 3
		} else if bonus > 8 {
			value = 2
		} else if bonus > 0 {
			value = 1
		}
		if c >= '0' && c <= '9' {
			d := c - '0'
			if digitCounts[d] < 3 {
				digitCounts[d]++
				if digitCounts[d] == 2 {
					digitRepeatMask |= uint16(1) << d
				} else if digitCounts[d] == 3 {
					hasTripleDigit = true
				}
			}
			if value >= digitTop {
				digitSecond = digitTop
				digitTop = value
			} else if value > digitSecond {
				digitSecond = value
			}
			continue
		}
		shift := (c - 'a') * 2
		top := (hints >> shift) & 3
		if value >= top {
			second = second&^(uint64(3)<<shift) | top<<shift
			hints = hints&^(uint64(3)<<shift) | value<<shift
		} else if value > (second>>shift)&3 {
			second = second&^(uint64(3)<<shift) | value<<shift
		}
	}
	hints |= digitTop<<60 | digitSecond<<62
	second |= uint64(digitRepeatMask)<<52 | uint64(1)<<63
	if hasTripleDigit {
		second |= uint64(1) << 62
	}
	return hints, second
}

// ASCIIScoreUpperBound includes exact/prefix tiers and an order-independent
// fuzzy bound. Non-letter patterns use the universal bound for punctuation.
func ASCIIScoreUpperBound(pattern *PreparedPattern, text string, hints uint64) int64 {
	_, second := ASCIINameScoreHints(text)
	return ASCIIScoreUpperBoundHint(pattern, len(text), hints, second)
}

// ASCIIScoreUpperBoundHint reads only scalar name metadata, leaving cold name
// bytes untouched until a candidate can beat the current result threshold.
func ASCIIScoreUpperBoundHint(pattern *PreparedPattern, textLen int, hints, second uint64) int64 {
	raw := pattern.lowerASCII
	slopeOneLetters := pattern.slopeOneLetters
	slopeOneDigit := pattern.slopeOneDigit
	digitRepeatMask := pattern.digitRepeatMask
	hasTripleDigit := pattern.hasTripleDigit
	if raw == "" {
		raw = pattern.raw
		var digitCounts [10]uint8
		for i := 0; i < len(raw); i++ {
			c := toLowerByte(raw[i])
			if i == 0 || !isAlnumByte(raw[i-1]) {
				if c >= 'a' && c <= 'z' {
					slopeOneLetters |= uint32(1) << (c - 'a')
				} else if c >= '0' && c <= '9' {
					slopeOneDigit = true
				}
			}
			if c >= '0' && c <= '9' {
				d := c - '0'
				if digitCounts[d] < 3 {
					digitCounts[d]++
					if digitCounts[d] == 2 {
						digitRepeatMask |= uint16(1) << d
					} else if digitCounts[d] == 3 {
						hasTripleDigit = true
					}
				}
			}
		}
	}
	n := len(raw)
	if n > textLen {
		return -1 << 63
	}
	hasDigitHints := second&(uint64(1)<<63) != 0
	if hasDigitHints {
		if digitRepeatMask != 0 && uint16((second>>52)&0x3ff)&digitRepeatMask != digitRepeatMask {
			return -1 << 63
		}
		if hasTripleDigit && second&(uint64(1)<<62) == 0 {
			return -1 << 63
		}
	}
	ratio := calculateMatchRatioBonus(n, textLen)
	if hints&(uint64(1)<<59) != 0 {
		ratio = 10
	}
	bonuses := [4]int64{0, 8, 12, 16}

	var usedTop uint32
	var usedTopDigit bool
	var bound int64
	var prev byte
	for i := 0; i < n; i++ {
		curr := toLowerByte(raw[i])
		slopeOne := i == 0 || !isAlnumByte(prev)
		var charBonus int64
		if curr >= 'a' && curr <= 'z' {
			bit := uint32(1) << (curr - 'a')
			source := second
			if usedTop&bit == 0 && (slopeOne || slopeOneLetters&bit == 0) {
				source = hints
				usedTop |= bit
			}
			charBonus = bonuses[(source>>((curr-'a')*2))&3]
		} else if curr >= '0' && curr <= '9' {
			if hasDigitHints {
				if !usedTopDigit && (slopeOne || !slopeOneDigit) {
					charBonus = bonuses[(hints>>60)&3]
					usedTopDigit = true
				} else {
					charBonus = bonuses[(hints>>62)&3]
				}
			} else {
				charBonus = 16
			}
		} else if i == 0 {
			charBonus = bonusFirstCharMatch
		} else {
			charBonus = bonusBoundary
		}

		if i == 0 {
			bound += scoreMatch + charBonus
		} else if isAlnumByte(prev) {
			consecBonus := int64(0)
			if prev >= 'a' && prev <= 'z' && curr >= 'a' && curr <= 'z' {
				consecBonus = min(charBonus, bonusCamelCase)
			}
			bound += scoreMatch + max(bonusConsecutive+consecBonus, charBonus+scoreGapStart)
		} else {
			bound += scoreMatch + bonusConsecutive + charBonus
		}
		prev = curr
	}
	bound += ratio
	// A literal span can outrank its raw alignment after normalization.
	if n >= 2 {
		bound = rankContiguous(bound, n, textLen)
	}
	if n > 0 && byte(hints>>52)&127 == toLowerByte(raw[0]) {
		bound = max(bound, PrefixScore(n))
	}
	if n == textLen || hints&(uint64(1)<<59) != 0 {
		bound = max(bound, ExactScore(n))
	}
	return bound
}

// scoreTwoASCII evaluates both pattern positions in one pass, retaining the
// best adjacent and gapped predecessor instead of allocating a DP matrix.
func scoreTwoASCII(text, pattern string) (int64, bool) {
	return scoreTwoASCIILower(text, toLowerASCIIBytes(pattern))
}

func scoreTwoASCIILower(text, lowerPattern string) (int64, bool) {
	const absent int64 = -1 << 60
	previousFirst, bestGap, best := absent, absent, absent
	first, second := lowerPattern[0], lowerPattern[1]
	for i := 0; i < len(text); i++ {
		c := toLowerByte(text[i])
		if c == second {
			score := absent
			if previousFirst != absent {
				score = previousFirst + bonusConsecutive
			}
			if bestGap != absent {
				score = max(score, bestGap-int64(i)-1)
			}
			if score != absent {
				best = max(best, score+scoreMatch+calculateMatchBonusASCII(text, i)+calculateTrailingGapPenalty(len(text), i))
			}
		}
		if previousFirst != absent {
			bestGap = max(bestGap, previousFirst+int64(i-1))
		}
		previousFirst = absent
		if c == first {
			previousFirst = scoreMatch + calculateMatchBonusASCII(text, i) + calculateLeadingGapPenalty(i)
		}
	}
	if best == absent {
		return 0, false
	}
	return best + calculateMatchRatioBonus(2, len(text)), true
}
