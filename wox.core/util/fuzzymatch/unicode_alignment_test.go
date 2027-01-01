package fuzzymatch

import (
	"math/rand"
	"strings"
	"testing"
)

func TestUnicodeAlignment(t *testing.T) {
	check := func(text, pattern string) {
		var original, normalized []rune
		processText(text, &original, &normalized)
		query := normalizeToRunes(pattern, nil)
		want, found := referenceAlignment(len(normalized), len(query),
			func(i, p int) bool { return normalized[i] == query[p] },
			func(i int) int64 { return calculateMatchBonus(original, i) })
		got, ok := calculateBestAlignmentScore(original, normalized, query)
		if ok != found || got != want {
			t.Fatalf("alignment %q %q: got %d/%v, want %d/%v", text, pattern, got, ok, want, found)
		}
	}
	check("Česká pošta", "cp")
	check("出発_出発点", "出発点")
	check(strings.Repeat("á-", 32), "aaaaaaaa")
	check("á"+strings.Repeat("-", 62)+"b", "ab")
	check("á"+strings.Repeat("-", 63)+"b", "ab")
	check("ÁÁÁÁÁÁÁÁÁ", "aaaaaaaaa")

	rng := rand.New(rand.NewSource(42))
	alphabet := []rune("áaAČc-_2出発")
	for iteration := 0; iteration < 5000; iteration++ {
		text := make([]rune, 1+rng.Intn(optimalAlignmentTextLimit))
		for i := range text {
			text[i] = alphabet[rng.Intn(len(alphabet))]
		}
		pattern := make([]rune, 1+rng.Intn(optimalAlignmentPatternLimit))
		for i := range pattern {
			pattern[i] = alphabet[rng.Intn(len(alphabet))]
		}
		check(string(text), string(pattern))
	}
}

func BenchmarkFuzzyMatchUnicodeAlignment(b *testing.B) {
	for _, tc := range []struct {
		name, text, query string
	}{
		{"Short", "Česká pošta", "cp"},
		{"Accents", "Výroční zpráva o hospodaření za rok 2026.pdf", "vzhr"},
		{"Han", "研发部项目资料整理与归档说明文档.pdf", "研项整档"},
		{"Sparse", "Č" + strings.Repeat("-", 56) + "bcdefgh", "cbcdefgh"},
		{"Repeated", strings.Repeat("á-", 32), "aaaaaaaa"},
		{"Miss", "Výroční zpráva o hospodaření za rok 2026.pdf", "vzx"},
		{"Contiguous", "Výroční zpráva o hospodaření za rok 2026.pdf", "zprava"},
		{"ASCII", "Annual financial report 2026.pdf", "afr"},
	} {
		b.Run(tc.name, func(b *testing.B) {
			pattern := PreparePattern(tc.query)
			ascii := isASCII(tc.text)
			b.ReportAllocs()
			for b.Loop() {
				FuzzyMatchPattern(tc.text, pattern, ascii, true)
			}
		})
	}
}
