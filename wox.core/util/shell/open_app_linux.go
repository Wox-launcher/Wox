package shell

import (
	"fmt"
	"os/exec"
)

var linuxFolderAppCommands = map[FolderApp]string{
	FolderAppVSCode:      "code",
	FolderAppCursor:      "cursor",
	FolderAppWindsurf:    "windsurf",
	FolderAppZed:         "zed",
	FolderAppAntigravity: "antigravity",
}

func openFolderWithApp(app FolderApp, dirPath string) error {
	cmdName, ok := linuxFolderAppCommands[app]
	if !ok {
		return fmt.Errorf("unsupported folder app %q", app)
	}
	bin, err := exec.LookPath(cmdName)
	if err != nil {
		return fmt.Errorf("%s executable not found in PATH: %w", cmdName, err)
	}
	_, err = Run(bin, dirPath)
	return err
}
