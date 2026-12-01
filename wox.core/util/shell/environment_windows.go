package shell

import (
	"os"
	"strings"

	"golang.org/x/sys/windows"
)

// RefreshSearchPath updates the process PATH inherited by new shell and Go launches.
func RefreshSearchPath() error {
	var token windows.Token
	if err := windows.OpenProcessToken(windows.CurrentProcess(), windows.TOKEN_QUERY|windows.TOKEN_DUPLICATE, &token); err != nil {
		return err
	}
	defer token.Close()

	// Let Windows merge and expand the machine and user paths without inheriting Wox's stale copy.
	env, err := token.Environ(false)
	if err != nil {
		return err
	}
	for _, entry := range env {
		key, value, ok := strings.Cut(entry, "=")
		if ok && strings.EqualFold(key, "Path") {
			return os.Setenv("PATH", value)
		}
	}
	return os.Unsetenv("PATH")
}
