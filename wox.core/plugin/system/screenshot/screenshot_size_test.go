package screenshot

import "testing"

func TestScreenshotFormatFileSizePicksUnitAfterRounding(t *testing.T) {
	cases := map[int64]string{
		1023:    "1023 B",
		1536:    "1.5 KB",
		1048524: "1023.9 KB",
		1048575: "1.0 MB",
	}
	for size, want := range cases {
		if got := (&ScreenshotPlugin{}).formatFileSize(size); got != want {
			t.Errorf("(&ScreenshotPlugin{}).formatFileSize(%d) = %q, want %q", size, got, want)
		}
	}
}
