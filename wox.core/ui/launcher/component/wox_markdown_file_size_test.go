package component

import "testing"

func TestFormatMarkdownFileSizePicksUnitAfterRounding(t *testing.T) {
	cases := map[int64]string{
		1048063:  "1023 KB",
		1048575:  "1.0 MB",
		10443817: "10 MB",
	}
	for size, want := range cases {
		if got := formatMarkdownFileSize(size); got != want {
			t.Errorf("formatMarkdownFileSize(%d) = %q, want %q", size, got, want)
		}
	}
}
