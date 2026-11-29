package permission

import "testing"

// TestMacOSVersionUsesDeviceControlAndDataAccess covers both changes to the permission setting.
func TestMacOSVersionUsesDeviceControlAndDataAccess(t *testing.T) {
	for _, tc := range []struct {
		name  string
		major int
		minor int
		want  bool
	}{
		{"unknown", 0, 0, false},
		{"macOS 26.6", 26, 6, false},
		{"macOS 27", 27, 0, true},
		{"macOS 27.2", 27, 2, true},
		{"macOS 27.3", 27, 3, false},
		{"macOS 28", 28, 0, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := macOSVersionUsesDeviceControlAndDataAccess(tc.major, tc.minor); got != tc.want {
				t.Fatalf("combined setting = %t, want %t", got, tc.want)
			}
		})
	}
}

func TestMacOSPermissionSettingsAnchor(t *testing.T) {
	if got := MacOSPermissionSettingsAnchor(MacOSPermissionAccessibility); got != "Privacy_Accessibility" {
		t.Fatalf("accessibility anchor = %q", got)
	}
	if got := MacOSPermissionSettingsAnchor(MacOSPermissionFullDiskAccess); got != "Privacy_AllFiles" {
		t.Fatalf("full disk access anchor = %q", got)
	}
	if got := MacOSPermissionSettingsAnchor("unknown"); got != "" {
		t.Fatalf("unknown anchor = %q, want empty", got)
	}
}
