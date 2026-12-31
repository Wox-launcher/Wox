package shell

import "errors"

// Keep shortcut arguments and working directory when an indexed Start Menu entry is selected.
func launchFileManager(path string, args []string) error {
	launch, ok := ResolveDesktopLaunch(path)
	if !ok {
		return errors.New("invalid file manager executable or shortcut")
	}
	return launch.OpenWithArguments(args)
}
