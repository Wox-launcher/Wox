package shell

import "fmt"

var macOSFolderAppNames = map[FolderApp]string{
	FolderAppVSCode:      "Visual Studio Code",
	FolderAppCursor:      "Cursor",
	FolderAppWindsurf:    "Windsurf",
	FolderAppZed:         "Zed",
	FolderAppAntigravity: "Antigravity",
}

func openFolderWithApp(app FolderApp, dirPath string) error {
	appName, ok := macOSFolderAppNames[app]
	if !ok {
		return fmt.Errorf("unsupported folder app %q", app)
	}
	_, err := Run("open", "-a", appName, dirPath)
	return err
}
