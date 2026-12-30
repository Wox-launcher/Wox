package system

import "testing"

func TestFormatHistoryRecordSizePicksUnitAfterRounding(t *testing.T) {
	cases := map[int]string{
		1023:    "1023 B",
		1048524: "1023.9 KB",
		1048575: "1.0 MB",
	}
	for size, want := range cases {
		if got := formatHistoryRecordSize(size); got != want {
			t.Errorf("formatHistoryRecordSize(%d) = %q, want %q", size, got, want)
		}
	}
}
