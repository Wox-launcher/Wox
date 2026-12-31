package shell

import (
	"fmt"
	"os/exec"
	"strings"
	"wox/util"
)

func openSystem(path string) error {
	if strings.HasSuffix(path, ".app") {
		return RunDetached("open", "-a", path)
	}

	return RunDetached("open", path)
}

func Run(name string, arg ...string) (*exec.Cmd, error) {
	return RunWithEnv(name, []string{}, arg...)
}

func RunWithEnv(name string, envs []string, arg ...string) (*exec.Cmd, error) {
	cmd := BuildCommand(name, envs, arg...)
	cmd.Stdout = util.GetLogger().ExternalOutputWriter()
	cmd.Stderr = util.GetLogger().ExternalOutputWriter()
	cmd.Dir = getWorkingDirectory(name)
	cmdErr := cmd.Start()
	if cmdErr != nil {
		return nil, cmdErr
	}

	return cmd, nil
}

func RunOutput(name string, arg ...string) ([]byte, error) {
	cmd := BuildCommand(name, nil, arg...)
	output, err := cmd.CombinedOutput()
	if err != nil {
		if output != nil {
			return nil, fmt.Errorf("%s: %s", err, output)
		}

		return nil, err
	} else {
		return output, nil
	}
}

func revealSystem(path string) error {
	cmd := exec.Command("open", "-R", path)
	if err := cmd.Start(); err != nil {
		return err
	}
	reapCommand(cmd)
	return nil
}

// RunElevated is only implemented on Windows, where UAC can elevate a process.
func RunElevated(file string, parameters string, directory string) (WaitFunc, error) {
	return nil, fmt.Errorf("elevated execution is only supported on Windows")
}

// HideWindowCmd is a no-op on macOS as there's no console window to hide
func HideWindowCmd(cmd *exec.Cmd) {
	// No-op on macOS
}
