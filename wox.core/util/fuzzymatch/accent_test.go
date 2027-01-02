package fuzzymatch

import (
	"slices"
	"testing"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

func checkAccentScore(t *testing.T, name, query string, runes int) {
	t.Helper()
	want := FuzzyMatchResult{IsMatch: true, Score: ExactScore(runes)}
	pattern := PreparePattern(query)
	got := FuzzyMatch(name, query, false)
	prepared := FuzzyMatchPrepared(PrepareText(name), pattern, false)
	atLeast := FuzzyMatchPatternAtLeast(name, pattern, isASCII(name), false, want.Score)
	if got != want || prepared != want || atLeast != want {
		t.Errorf("name=%+q query=%+q: got %v, prepared %v, threshold %v, want %v", name, query, got, prepared, atLeast, want)
	}
}

func TestDecomposedAccents(t *testing.T) {
	for _, tc := range []struct {
		composed, decomposed, plain string
	}{
		{"Česká pošta", "C\u030Ceska\u0301 pos\u030Cta", "ceska posta"},
		{"Příliš žluťoučký kůň", "Pr\u030Ci\u0301lis\u030C z\u030Clut\u030Couc\u030Cky\u0301 ku\u030An\u030C", "prilis zlutoucky kun"},
		{"Café", "Cafe\u0301", "cafe"},
		{"Zürich", "Zu\u0308rich", "zurich"},
		{"Año", "An\u0303o", "ano"},
	} {
		for _, query := range []string{tc.decomposed, tc.composed, tc.plain} {
			pattern := PreparePattern(query)
			if PatternRequiresNonASCII(query) || !pattern.MatchesNormalizedASCII(tc.plain) {
				t.Errorf("ASCII candidate rejected for %q", query)
			}
			for _, name := range []string{tc.composed, tc.decomposed, tc.plain} {
				checkAccentScore(t, name, query, len(tc.plain))
			}
		}
	}
}

func TestExactAccentScores(t *testing.T) {
	for _, tc := range []struct {
		left, right string
		runes       int
	}{
		{"i\u0307\u0301", "I\u0307\u0301", 3},
		{"İ\u0301", "I\u0307\u0301", 3},
		{"i\u0307\u0301", "İ\u0301", 3},
		{"İ\u0341", "i\u0307\u0301", 3},
		{"I\u0307\u0340", "İ\u0300", 3},
		{"İ\u0331", "I\u0331\u0307", 3},
		{"İ\u0323", "I\u0323\u0307", 2},
		{"İ\u0301/İ\u0331", "i\u0307\u0301/I\u0331\u0307", 7},
		{"I\u0307\u0300z", "i\u0307\u0300z", 4},
		{"Café", "Cafe\u0341", 4},
		{"Cafe\u0301", "Cafe\u0341", 4},
		{"Cafè", "Cafe\u0340", 4},
		{"Cafe\u0300", "Cafe\u0340", 4},
		{"ǘ", "u\u0344", 1},
	} {
		checkAccentScore(t, tc.left, tc.right, tc.runes)
		checkAccentScore(t, tc.right, tc.left, tc.runes)
	}
}

func TestLatinAccentCoverage(t *testing.T) {
	check := func(name, decomposed string) {
		t.Helper()
		got, want := PrepareText(decomposed), PrepareText(name)
		if !slices.Equal(got.originalRunes, want.originalRunes) || !slices.Equal(got.normalizedRunes, want.normalizedRunes) ||
			!slices.Equal(PreparePattern(decomposed).normalizedRunes, want.normalizedRunes) {
			t.Errorf("inconsistent normalization for %q and %q", name, decomposed)
		}
	}
	for letter := range diacriticsMap {
		if !unicode.Is(unicode.Latin, letter) {
			continue
		}
		for _, name := range []string{string(letter), string(unicode.ToUpper(letter))} {
			check(name, norm.NFD.String(name))
		}
	}
	check("Việt", "Viê\u0323t")
	check("VIỆT", "VIÊ\u0323T")
	check("izmir", "i\u0307zmir")
	check("Ǘ", "U\u0308\u0341")
	check("Ǘ", "U\u0344")
	for _, s := range []string{"\u0301", "\u0340", "x\u0341", "x\u0301", "á\u0302", "α\u0301", "ש\u05B8", "か\u3099", "☀\uFE0F", "1\uFE0F\u20E3"} {
		if !slices.Equal(PrepareText(s).originalRunes, []rune(s)) || !PatternRequiresNonASCII(s) {
			t.Errorf("lost literal in %q", s)
		}
	}
}

func TestDecomposedDirectoryFilter(t *testing.T) {
	if !PreparePattern("i\u0307\u0301").MatchesSubsequence("/root/İ\u0301") {
		t.Fatal("directory filter lost a dotted I with an acute accent")
	}
	p := PreparePattern("c\u030Ceska\u0301/cafe\u0301")
	if !p.MatchesNormalizedASCII("ceska/cafe") || !p.MatchesSubsequence("/root/Česká/Café") ||
		!p.MatchesSubsequence("/root/C\u030Ceska\u0301/Cafe\u0301") || p.MatchesSubsequence("/root/Cafe") {
		t.Fatal("directory filter lost a match or accepted an incomplete path")
	}
}

func TestDecomposedPinyin(t *testing.T) {
	// The pinyin matcher can use the raw C as an initial before a Han
	// reading. Its ordered-pair filter must preserve that possibility.
	text := "C\u030Ceska\u0301银行"
	pattern := PreparePattern("cyh")
	want := FuzzyMatch(text, "cyh", true)
	if !want.IsMatch || FuzzyMatchPrepared(PrepareText(text), pattern, true) != want || FuzzyMatchPattern(text, pattern, false, true) != want {
		t.Fatalf("lost mixed pinyin match for %q", text)
	}
	pairs := PossibleASCIIOrderedPairs(text)
	if pairs[orderedPairClass('y')]&(1<<orderedPairClass('c')) == 0 {
		t.Fatal("filter rejected a literal followed by a pinyin initial")
	}
}

func BenchmarkAccentSearch(b *testing.B) {
	for _, tc := range []struct {
		label, text, query string
	}{
		{"ASCII", "Ceska posta", "ceska posta"},
		{"Precomposed", "Česká pošta", "ceska posta"},
		{"Decomposed", "C\u030Ceska\u0301 pos\u030Cta", "ceska posta"},
		{"CopiedQuery", "Česká pošta", "C\u030Ceska\u0301 pos\u030Cta"},
		{"Miss", "Výroční zpráva o hospodaření.pdf", "xyz"},
		{"Pinyin", "银行", "yinhang"},
	} {
		b.Run(tc.label, func(b *testing.B) {
			pattern := PreparePattern(tc.query)
			ascii := isASCII(tc.text)
			b.ReportAllocs()
			for b.Loop() {
				FuzzyMatchPattern(tc.text, pattern, ascii, true)
			}
		})
	}
}
