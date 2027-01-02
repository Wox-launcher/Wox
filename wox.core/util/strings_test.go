package util

import (
	"strings"
	"testing"
)

// TestEllipsisMiddlePreservesRuneBoundaries compares the bounded allocation path with the original behavior.
func TestEllipsisMiddlePreservesRuneBoundaries(t *testing.T) {
	for _, value := range []string{"", "short", strings.Repeat("abcDEF", 20), strings.Repeat("中文🙂é", 20), "\xff" + strings.Repeat("内容", 20)} {
		for limit := 4; limit <= 35; limit++ {
			runes := []rune(value)
			want := value
			if len(runes) > limit {
				half := limit / 2
				want = string(runes[:half-1]) + "..." + string(runes[len(runes)-half+2:])
			}
			if got := EllipsisMiddle(value, limit); got != want {
				t.Fatalf("limit %d: got %q, want %q", limit, got, want)
			}
		}
	}
}

func TestEllipsisMiddleSmallMaxLenDoesNotPanic(t *testing.T) {
	tests := []struct {
		name   string
		input  string
		maxLen int
		want   string
	}{
		{name: "maxLen 3 truncates to ellipsis", input: "hello", maxLen: 3, want: "..."},
		{name: "maxLen 2 truncates to ellipsis", input: "hello", maxLen: 2, want: "..."},
		{name: "maxLen 1 truncates to ellipsis", input: "hello", maxLen: 1, want: "..."},
		{name: "maxLen 0 truncates to ellipsis", input: "hello", maxLen: 0, want: "..."},
		{name: "negative maxLen truncates to ellipsis", input: "hello", maxLen: -1, want: "..."},
		{name: "maxLen 3 keeps short string", input: "abc", maxLen: 3, want: "abc"},
		{name: "maxLen 3 truncates multibyte string", input: "你好世界", maxLen: 3, want: "..."},
		{name: "maxLen 3 truncates invalid utf8 string", input: "\xffhello", maxLen: 3, want: "..."},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := EllipsisMiddle(tc.input, tc.maxLen); got != tc.want {
				t.Fatalf("EllipsisMiddle(%q, %d) = %q, want %q", tc.input, tc.maxLen, got, tc.want)
			}
		})
	}
}
