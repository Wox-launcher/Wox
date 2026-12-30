package launcher

import "testing"

func TestFormatFileSizePicksUnitAfterRounding(t *testing.T) {
	cases := map[int64]string{
		1023:       "1023 B",
		1048524:    "1023.9 KB",
		1048575:    "1.0 MB",
		1073741823: "1.0 GB",
	}
	for size, want := range cases {
		if got := formatFileSize(size); got != want {
			t.Errorf("formatFileSize(%d) = %q, want %q", size, got, want)
		}
	}
}

func TestFormatCloudByteSizePicksUnitAfterRounding(t *testing.T) {
	cases := map[int64]string{
		1048063:    "1023 KB",
		1048575:    "1.0 MB",
		104815165:  "100 MB",
		1073741823: "1.00 GB",
	}
	for size, want := range cases {
		if got := formatCloudByteSize(size); got != want {
			t.Errorf("formatCloudByteSize(%d) = %q, want %q", size, got, want)
		}
	}
}
