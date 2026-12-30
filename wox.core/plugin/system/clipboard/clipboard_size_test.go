package system

import "testing"

func TestClipboardFormatFileSizePicksUnitAfterRounding(t *testing.T) {
	cases := map[int64]string{
		1023:            "1023 B",
		1536:            "1.5 KB",
		1048524:         "1023.9 KB",
		1048575:         "1.0 MB",
		1073741823:      "1.0 GB",
		5 * 1024 * 1024: "5.0 MB",
	}
	for size, want := range cases {
		if got := (&ClipboardPlugin{}).formatFileSize(size); got != want {
			t.Errorf("(&ClipboardPlugin{}).formatFileSize(%d) = %q, want %q", size, got, want)
		}
	}
}
