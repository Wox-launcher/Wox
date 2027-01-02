package fuzzymatch

// A query shares one scale across all candidates. Leave headroom below the
// launcher's global cap even for long queries. Raw alignment scores still
// determine eligibility and the best positions within each match class.
const (
	MaxScore           = 200
	maxBaseScore       = 160
	maxLeadingPenalty  = 15
	maxTrailingPenalty = 10
)

// BaseScore separates scattered matches from literal spans of the same query.
func BaseScore(runes int) int64 {
	return min(int64(runes)*scoreMatch, maxBaseScore)
}

// BaseScore returns the threshold for a contiguous match after normalization.
func (p *PreparedPattern) BaseScore() int64 {
	return BaseScore(len(p.normalizedRunes))
}

func ExactScore(runes int) int64 {
	return min(MaxScore, BaseScore(runes)+bonusExactMatch)
}

func PrefixScore(runes int) int64 {
	return BaseScore(runes) + bonusPrefixMatch + bonusFirstCharMatch
}

// Rank a span by its position and boundary bonuses, removing the length and
// adjacency points common to every span. The worst leading and trailing gaps
// cost 25 points together. Reserve the bottom of the band for weak substrings.
func rankContiguous(raw int64, runes, textLen int) int64 {
	base := BaseScore(runes)
	if raw < calculateMinScoreThreshold(runes, textLen) {
		return base
	}
	position := raw - int64(runes*scoreMatch+(runes-1)*bonusConsecutive)
	return min(PrefixScore(runes)-1, base+1+(position+maxLeadingPenalty+maxTrailingPenalty)/2)
}

// Scale even the strongest multi-boundary abbreviation below a literal span.
// The upper bound includes every possible per-character bonus and compactness.
func rankScattered(raw int64, runes int) int64 {
	return max(1, raw*(BaseScore(runes)-1)/alignmentUpperBound(runes))
}

func alignmentUpperBound(runes int) int64 {
	return int64(runes*(scoreMatch+bonusBoundary+bonusNonWord) + (runes-1)*bonusConsecutive + 10)
}
