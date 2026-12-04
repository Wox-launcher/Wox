package shell

import "strings"

// FolderApp identifies an allowlisted editor or app that can open an authorized folder.
type FolderApp string

const (
	FolderAppVSCode      FolderApp = "vscode"
	FolderAppCursor      FolderApp = "cursor"
	FolderAppWindsurf    FolderApp = "windsurf"
	FolderAppZed         FolderApp = "zed"
	FolderAppAntigravity FolderApp = "antigravity"
)

// NormalizeFolderApp validates and normalizes a folder-opening app identifier against the allowlist.
func NormalizeFolderApp(raw string) (FolderApp, bool) {
	switch FolderApp(strings.ToLower(strings.TrimSpace(raw))) {
	case FolderAppVSCode:
		return FolderAppVSCode, true
	case FolderAppCursor:
		return FolderAppCursor, true
	case FolderAppWindsurf:
		return FolderAppWindsurf, true
	case FolderAppZed:
		return FolderAppZed, true
	case FolderAppAntigravity:
		return FolderAppAntigravity, true
	default:
		return "", false
	}
}

// OpenFolderWithApp opens an existing directory using an allowlisted application without shell interpolation.
func OpenFolderWithApp(app FolderApp, dirPath string) error {
	return openFolderWithApp(app, dirPath)
}
