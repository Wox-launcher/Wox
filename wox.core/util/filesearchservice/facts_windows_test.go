//go:build windows

package filesearchservice

import (
	"fmt"
	"testing"

	"golang.org/x/sys/windows"
)

func TestUsnBoundaryUnreadable(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want bool
	}{
		{"invalid parameter", windows.ERROR_INVALID_PARAMETER, true},
		{"wrapped invalid parameter", fmt.Errorf("read journal: %w", windows.ERROR_INVALID_PARAMETER), true},
		{"journal entry deleted", windows.ERROR_JOURNAL_ENTRY_DELETED, false},
		{"access denied", windows.ERROR_ACCESS_DENIED, false},
		{"nil", nil, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := usnBoundaryUnreadable(tt.err); got != tt.want {
				t.Fatalf("usnBoundaryUnreadable(%v) = %v, want %v", tt.err, got, tt.want)
			}
		})
	}
}
