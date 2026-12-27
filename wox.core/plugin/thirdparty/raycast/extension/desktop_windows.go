package extension

import (
	"context"
	"fmt"
	"strings"
	"wox/util/shell"
)

// Resolve names against indexed desktop apps, preserving shortcut arguments.
func openInApplication(_ context.Context, target string, app *Application) error {
	if app == nil {
		return shell.Open(target)
	}
	path := app.Path
	if path == "" && app.Name != "" {
		for _, item := range indexedDesktopApps() {
			if strings.EqualFold(item.Name, app.Name) {
				if path != "" && path != item.Path {
					return fmt.Errorf("ambiguous application name")
				}
				path = item.Path
			}
		}
	}
	launch, ok := shell.ResolveDesktopLaunch(path)
	if !ok {
		return fmt.Errorf("choose an installed application")
	}
	return launch.OpenWithArguments([]string{target})
}
