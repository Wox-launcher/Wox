package shell

import "testing"

func TestNormalizeFolderAppAllowlist(t *testing.T) {
	allowed := []struct {
		in   string
		want FolderApp
	}{
		{"vscode", FolderAppVSCode},
		{" VSCode ", FolderAppVSCode},
		{"cursor", FolderAppCursor},
		{"windsurf", FolderAppWindsurf},
		{"zed", FolderAppZed},
		{"antigravity", FolderAppAntigravity},
	}
	for _, tc := range allowed {
		got, ok := NormalizeFolderApp(tc.in)
		if !ok || got != tc.want {
			t.Fatalf("NormalizeFolderApp(%q) = (%q, %v), want (%q, true)", tc.in, got, ok, tc.want)
		}
	}

	disallowed := []string{"", "bash", "sh", "code && rm -rf /", "terminal"}
	for _, in := range disallowed {
		if got, ok := NormalizeFolderApp(in); ok {
			t.Fatalf("NormalizeFolderApp(%q) = (%q, true), want false", in, got)
		}
	}
}
