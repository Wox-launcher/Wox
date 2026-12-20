package markdown

import (
	"strings"
	"testing"

	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/text"
)

func TestCustomBlockKeyValidationAndFenceParsing(t *testing.T) {
	valid := []string{"callout-0", "embed_1", "笔记-1", "a.b:c/d"}
	for _, key := range valid {
		if !ValidateCustomBlockKey(key) {
			t.Errorf("expected key %q to be valid", key)
		}
		got, ok := ParseCustomBlockFence("  " + CustomBlockFencePrefix + key + "\t")
		if !ok || got != key {
			t.Errorf("ParseCustomBlockFence(%q) = (%q, %v), want (%q, true)", key, got, ok, key)
		}
	}

	invalid := []string{"", "has space", "has\ttab", "has\nnewline", "has\x00ctrl", strings.Repeat("x", MaxCustomBlockKeyBytes+1)}
	for _, key := range invalid {
		if ValidateCustomBlockKey(key) {
			t.Errorf("expected key %q to be invalid", key)
		}
		if _, ok := ParseCustomBlockFence(CustomBlockFencePrefix + key); ok {
			t.Errorf("expected fence for %q to be rejected", key)
		}
	}

	if _, ok := ParseCustomBlockFence("go"); ok {
		t.Error("expected normal language fence to be rejected")
	}
}

func TestCustomBlockExtractAndFormatRoundTrip(t *testing.T) {
	parser := NewParser()
	cases := []struct {
		key      string
		fallback string
		minFence string
	}{
		{"empty", "", "```"},
		{"callout-0", "[!tip]+ 日系\n暗部无死黑", "```"},
		{"nested-code", "line 1\n```go\nfmt.Println()\n```", "````"},
	}
	for _, tc := range cases {
		formatted := FormatCustomBlockFence(tc.key, tc.fallback)
		if !strings.HasPrefix(formatted, tc.minFence+CustomBlockFencePrefix+tc.key) {
			t.Fatalf("FormatCustomBlockFence(%q) = %q, expected prefix %q", tc.key, formatted, tc.minFence+CustomBlockFencePrefix+tc.key)
		}
		source := []byte(formatted)
		root := parser.Parse(text.NewReader(source))
		fenced, ok := root.FirstChild().(*ast.FencedCodeBlock)
		if !ok {
			t.Fatalf("expected FencedCodeBlock, got %T for %q", root.FirstChild(), formatted)
		}
		key, fallback, ok := ExtractCustomBlock(fenced, source)
		if !ok || key != tc.key || fallback != tc.fallback {
			t.Fatalf("ExtractCustomBlock = (%q, %q, %v), want (%q, %q, true)", key, fallback, ok, tc.key, tc.fallback)
		}
	}
}
