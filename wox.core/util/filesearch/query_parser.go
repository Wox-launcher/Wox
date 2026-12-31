package filesearch

import (
	"errors"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// EntryKind is also used by the launcher's type refinement.
type EntryKind uint8

const (
	AnyEntry EntryKind = iota
	FilesOnly
	FoldersOnly
)

var (
	ErrInvalidQuery    = errors.New("invalid file search expression")
	ErrScopeNotIndexed = errors.New("directory is not in the index")
)

// The scope bounds every alternative, including branches appended later by
// someone typing into a saved query. A disjunction cannot widen that scope.
type searchExpression struct {
	scope    string
	direct   bool
	branches []searchBranch
}

type searchBranch struct {
	files, folders bool
	extensions     []string
	sizes, dates   []numberRange
	predicates     []namePredicate
	excludedDirs   []string
	text           SearchQuery
}

type namePredicate struct {
	pattern *regexp.Regexp
	exclude bool
}

type numberRange struct{ low, high int64 }

func (q SearchQuery) HasFilters() bool { return q.expression != nil }

// expressionWords preserves Windows separators, quoted literals and patterns.
func expressionWords(raw string) ([]string, bool) {
	var words []string
	quoted := false
	start := -1
	for i, r := range raw {
		if r == '"' {
			quoted = !quoted
			// The hotkey editor trims trailing spaces. A closing scope quote
			// must still delimit the next typed filename.
			if !quoted && start >= 0 {
				key, _, _ := strings.Cut(raw[start:i], ":")
				if strings.EqualFold(key, "in") || strings.EqualFold(key, "parent") {
					words = append(words, raw[start:i+1])
					start = -1
					continue
				}
			}
		}
		if !quoted && unicode.IsSpace(r) {
			if start >= 0 {
				words = append(words, raw[start:i])
				start = -1
			}
		} else if start < 0 {
			start = i
		}
	}
	if start >= 0 {
		words = append(words, raw[start:])
	}
	return words, !quoted
}

// ParseSearchQuery opts explicit file searches into syntax. Global queries
// and tool callers keep their literal input and the ordinary name index.
func ParseSearchQuery(raw string, disablePinyin bool, kind EntryKind) (SearchQuery, error) {
	q := SearchQuery{Raw: raw, DisablePinyin: disablePinyin}
	if kind == AnyEntry && !strings.ContainsAny(raw, ":|!?^$") {
		return q, nil
	}
	words, closed := expressionWords(raw)
	expr := &searchExpression{}
	now := time.Now()
	advanced := kind != AnyEntry
	for len(words) > 0 {
		n := 0
		for n < len(words) && words[n] != "|" {
			n++
		}
		if n == 0 || n == len(words)-1 || len(expr.branches) >= 32 {
			return q, ErrInvalidQuery
		}
		if n < len(words) {
			advanced = true
		}
		b := searchBranch{files: kind == FilesOnly, folders: kind == FoldersOnly}
		var terms []string
		for _, word := range words[:n] {
			used, err := expr.parseWord(&b, word, now)
			if err != nil {
				return q, err
			}
			if used {
				advanced = true
			} else {
				terms = append(terms, word)
			}
		}
		b.text = SearchQuery{Raw: strings.Join(terms, " "), DisablePinyin: disablePinyin}
		expr.branches = append(expr.branches, b)
		words = words[min(n+1, len(words)):]
	}
	if !advanced {
		return q, nil
	}
	if !closed || len(expr.branches) == 0 {
		return q, ErrInvalidQuery
	}
	for i := range expr.branches {
		b := &expr.branches[i]
		// In a structured branch each glob is an independent AND condition.
		// Preserve the legacy whole-pattern matcher for a lone wildcard.
		if strings.Contains(b.text.Raw, "*") {
			parts, _ := expressionWords(b.text.Raw)
			if len(parts) > 1 {
				keep := parts[:0]
				for _, part := range parts {
					if strings.Contains(part, "*") && !strings.ContainsAny(part, "\"/\\") {
						glob := buildWildcardQuery(part)
						if glob == nil {
							return q, ErrInvalidQuery
						}
						b.predicates = append(b.predicates, namePredicate{pattern: glob.expression})
					} else {
						keep = append(keep, part)
					}
				}
				b.text.Raw = strings.Join(keep, " ")
			}
		}
		if b.text.Raw != "" {
			b.text = normalizeSearchQuery(b.text)
			if b.text.plan == nil {
				return q, ErrInvalidQuery
			}
		}
	}
	q.expression = expr
	return q, nil
}

// A shard wholly inside the scope can filter its name postings directly.
// Keep the original branch text for FTS when a filter-only query uses "*".
func (e *searchExpression) postingQuery() (SearchQuery, bool) {
	if len(e.branches) != 1 || e.direct {
		return SearchQuery{}, false
	}
	b := &e.branches[0]
	if len(b.excludedDirs) > 0 || b.text.plan != nil && b.text.plan.pathLike {
		return SearchQuery{}, false
	}
	q := b.text
	if q.plan == nil {
		q = normalizeSearchQuery(SearchQuery{Raw: "*", DisablePinyin: q.DisablePinyin})
	}
	q.expression = e
	return q, true
}

// parseWord consumes only known operators. Quoted words and drive letters
// stay with the legacy phrase/path parser.
func (e *searchExpression) parseWord(b *searchBranch, word string, now time.Time) (bool, error) {
	if strings.HasPrefix(word, "\"") {
		return false, nil
	}
	key, value, colon := strings.Cut(word, ":")
	if colon {
		value = strings.Trim(value, "\"")
		switch strings.ToLower(key) {
		case "in", "parent":
			if e.scope != "" || value == "" || strings.Contains(value, "\"") {
				return true, ErrInvalidQuery
			}
			if value == "~" || strings.HasPrefix(value, "~/") {
				home, err := os.UserHomeDir()
				if err != nil {
					return true, ErrInvalidQuery
				}
				value = filepath.Join(home, strings.TrimPrefix(strings.TrimPrefix(value, "~"), "/"))
			}
			if !filepath.IsAbs(value) {
				return true, ErrInvalidQuery
			}
			e.scope = filepath.Clean(value)
			e.direct = strings.EqualFold(key, "parent")
			return true, nil
		case "file", "folder":
			if value != "" {
				return false, nil
			}
			if strings.EqualFold(key, "file") {
				b.files = true
			} else {
				b.folders = true
			}
			return true, nil
		case "ext":
			for _, ext := range strings.Split(value, ",") {
				ext = normalizeExtension(strings.TrimPrefix(ext, "*"))
				if ext == "" || strings.ContainsAny(ext, "/\\") {
					return true, ErrInvalidQuery
				}
				b.extensions = append(b.extensions, ext)
			}
			return true, nil
		case "size", "dm":
			date := strings.EqualFold(key, "dm")
			interval, ok := parseInterval(value, date, now)
			if !ok {
				return true, ErrInvalidQuery
			}
			if date {
				b.dates = append(b.dates, interval)
			} else {
				b.sizes = append(b.sizes, interval)
			}
			return true, nil
		}
	}
	text, neg := strings.CutPrefix(word, "!")
	key, value, colon = strings.Cut(text, ":")
	var pattern string
	switch {
	case colon && (strings.EqualFold(key, "regex") || strings.EqualFold(key, "re")):
		pattern = strings.Trim(value, "\"")
		if pattern == "" {
			return true, ErrInvalidQuery
		}
	case neg && (strings.HasSuffix(text, "/") || strings.HasSuffix(text, "\\")):
		dir := strings.TrimRight(text, "/\\")
		if dir == "" {
			return true, ErrInvalidQuery
		}
		b.excludedDirs = append(b.excludedDirs, dir)
		return true, nil
	case strings.Contains(text, "?") || neg && strings.Contains(text, "*"):
		pattern = "^" + strings.NewReplacer("\\*", ".*", "\\?", ".").Replace(regexp.QuoteMeta(text)) + "$"
	case strings.HasPrefix(text, "^") || strings.HasSuffix(text, "$"):
		prefix := strings.HasPrefix(text, "^")
		suffix := strings.HasSuffix(text, "$")
		pattern = regexp.QuoteMeta(strings.TrimSuffix(strings.TrimPrefix(text, "^"), "$"))
		if pattern == "" {
			return true, ErrInvalidQuery
		}
		if prefix {
			pattern = "^" + pattern
		}
		if suffix {
			pattern += "$"
		}
	case neg:
		pattern = regexp.QuoteMeta(strings.Trim(text, "\""))
		if pattern == "" {
			return true, ErrInvalidQuery
		}
	default:
		return false, nil
	}
	re, err := regexp.Compile("(?i)" + pattern)
	if err != nil {
		return true, ErrInvalidQuery
	}
	b.predicates = append(b.predicates, namePredicate{re, neg})
	return true, nil
}

// parseInterval uses inclusive endpoints. A calendar day spans local midnights,
// including days shortened or extended by daylight saving transitions.
func parseInterval(raw string, date bool, now time.Time) (numberRange, bool) {
	raw = strings.ToLower(raw)
	if left, right, ok := strings.Cut(raw, ".."); ok {
		a, ok1 := parseBound(left, date, now)
		b, ok2 := parseBound(right, date, now)
		return numberRange{a.low, b.high}, ok1 && ok2 && a.low <= b.high
	}
	value := strings.TrimLeft(raw, "<>=")
	r, ok := parseBound(value, date, now)
	if !ok {
		return r, false
	}
	switch strings.TrimSuffix(raw, value) {
	case "", "=":
		return r, true
	case ">":
		return numberRange{r.high + 1, math.MaxInt64}, r.high < math.MaxInt64
	case ">=":
		return numberRange{r.low, math.MaxInt64}, true
	case "<":
		return numberRange{math.MinInt64, r.low - 1}, true
	case "<=":
		return numberRange{math.MinInt64, r.high}, true
	default:
		return r, false
	}
}

// parseBound normalizes sizes to bytes and dates to index milliseconds.
func parseBound(raw string, date bool, now time.Time) (numberRange, bool) {
	if date {
		day := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
		switch raw {
		case "today":
		case "yesterday":
			day = day.AddDate(0, 0, -1)
		default:
			var err error
			day, err = time.ParseInLocation("2006-01-02", raw, now.Location())
			if err != nil {
				return numberRange{}, false
			}
		}
		return numberRange{day.UnixMilli(), day.AddDate(0, 0, 1).UnixMilli() - 1}, true
	}
	for _, unit := range []struct {
		suffix string
		scale  float64
	}{
		{"tb", 1 << 40}, {"gb", 1 << 30}, {"mb", 1 << 20}, {"kb", 1 << 10}, {"b", 1}, {"", 1},
	} {
		if value, ok := strings.CutSuffix(raw, unit.suffix); ok {
			n, err := strconv.ParseFloat(value, 64)
			n *= unit.scale
			if err != nil || math.IsNaN(n) || n < 0 || n >= math.MaxInt64 {
				return numberRange{}, false
			}
			return numberRange{int64(n), int64(n)}, true
		}
	}
	return numberRange{}, false
}

// ToggleScope changes only the directory operator, preserving quoted paths.
func (q SearchQuery) ToggleScope() (string, bool) {
	if q.expression == nil || q.expression.scope == "" {
		return "", false
	}
	words, _ := expressionWords(q.Raw)
	for i, word := range words {
		key, value, _ := strings.Cut(word, ":")
		switch strings.ToLower(key) {
		case "in":
			words[i] = "parent:" + value
		case "parent":
			words[i] = "in:" + value
		default:
			continue
		}
		return strings.Join(words, " "), true
	}
	return "", false
}
