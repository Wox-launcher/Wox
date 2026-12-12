package shell

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

type windowsFolderAppCandidate struct {
	commands    []string
	localSubdir string
	localExe    string
}

var windowsFolderAppCandidates = map[FolderApp]windowsFolderAppCandidate{
	FolderAppVSCode: {
		commands:    []string{"code.cmd", "code.exe", "Code.exe"},
		localSubdir: "Microsoft VS Code",
		localExe:    "Code.exe",
	},
	FolderAppCursor: {
		commands:    []string{"cursor.cmd", "cursor.exe", "Cursor.exe"},
		localSubdir: "cursor",
		localExe:    "Cursor.exe",
	},
	FolderAppWindsurf: {
		commands:    []string{"windsurf.cmd", "windsurf.exe", "Windsurf.exe"},
		localSubdir: "Windsurf",
		localExe:    "Windsurf.exe",
	},
	FolderAppZed: {
		commands:    []string{"zed.exe", "Zed.exe"},
		localSubdir: "Zed",
		localExe:    "Zed.exe",
	},
	FolderAppAntigravity: {
		commands:    []string{"antigravity.cmd", "antigravity.exe", "Antigravity.exe"},
		localSubdir: "Antigravity",
		localExe:    "Antigravity.exe",
	},
}

func openFolderWithApp(app FolderApp, dirPath string) error {
	candidate, ok := windowsFolderAppCandidates[app]
	if !ok {
		return fmt.Errorf("unsupported folder app %q", app)
	}
	for _, cmdName := range candidate.commands {
		if bin, err := exec.LookPath(cmdName); err == nil {
			_, runErr := Run(bin, dirPath)
			return runErr
		}
	}
	if localAppData := os.Getenv("LOCALAPPDATA"); localAppData != "" && candidate.localSubdir != "" && candidate.localExe != "" {
		fallback := filepath.Join(localAppData, "Programs", candidate.localSubdir, candidate.localExe)
		if info, err := os.Stat(fallback); err == nil && !info.IsDir() {
			_, runErr := Run(fallback, dirPath)
			return runErr
		}
	}
	return fmt.Errorf("%s executable not found", app)
}
