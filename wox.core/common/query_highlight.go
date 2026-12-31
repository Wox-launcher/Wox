package common

import (
	"regexp"
	"slices"
)

// QueryHighlightKind selects a Wox-owned semantic color, never a plugin paint.
type QueryHighlightKind string

const QueryHighlightKeyword QueryHighlightKind = "keyword"

type QueryHighlight struct {
	Pattern  string
	Group    int `json:",omitempty"`
	Kind     QueryHighlightKind
	compiled *regexp.Regexp
}

// QueryHighlightSpan uses half-open UTF-8 byte offsets in the original query.
type QueryHighlightSpan struct {
	Start, End int
	Kind       QueryHighlightKind
}

const (
	maxHighlightRules      = 8
	maxHighlightMatches    = 64
	maxHighlightInputBytes = 8192
)

// PrepareHighlights compiles an owned template before publication. Bad rules
// cannot invalidate otherwise usable arguments or block normal input.
func (s *QueryHint) PrepareHighlights() *QueryHint {
	if s == nil || len(s.Highlights) == 0 {
		return s
	}
	result := s.Clone()
	result.Highlights = result.Highlights[:0]
	for _, rule := range s.Highlights[:min(len(s.Highlights), maxHighlightRules)] {
		if rule.Kind != QueryHighlightKeyword || rule.Group < 0 || rule.Pattern == "" || len(rule.Pattern) > 512 {
			continue
		}
		re := rule.compiled
		if re == nil || re.String() != rule.Pattern {
			var err error
			re, err = regexp.Compile(rule.Pattern)
			if err != nil {
				continue
			}
		}
		if rule.Group > re.NumSubexp() || re.NumSubexp() > 16 {
			continue
		}
		rule.compiled = re
		result.Highlights = append(result.Highlights, rule)
	}
	return result
}

// HighlightSpans honors declaration order. Nonparticipating groups can
// consume quoted literals without coloring them or scanning inside them.
func (s *QueryHint) HighlightSpans(text string, offset int) []QueryHighlightSpan {
	if s == nil || offset < 0 || offset >= len(text) || len(text) > maxHighlightInputBytes {
		return nil
	}
	var spans []QueryHighlightSpan
	for _, rule := range s.Highlights {
		if rule.compiled == nil || rule.Group < 0 || rule.Group > rule.compiled.NumSubexp() {
			continue
		}
	matches:
		for _, match := range rule.compiled.FindAllStringSubmatchIndex(text[offset:], maxHighlightMatches) {
			start, end := match[2*rule.Group], match[2*rule.Group+1]
			if start < 0 || end <= start {
				continue
			}
			next := QueryHighlightSpan{Start: offset + start, End: offset + end, Kind: rule.Kind}
			for _, prev := range spans {
				if prev.Start < next.End && next.Start < prev.End {
					continue matches
				}
			}
			spans = append(spans, next)
			if len(spans) == maxHighlightMatches {
				break
			}
		}
		if len(spans) == maxHighlightMatches {
			break
		}
	}
	slices.SortFunc(spans, func(a, b QueryHighlightSpan) int { return a.Start - b.Start })
	return spans
}
