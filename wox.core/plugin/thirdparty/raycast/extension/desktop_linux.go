package extension

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
	"wox/util/shell"
)

// Let GIO interpret desktop entry field codes without evaluating an Exec shell string.
func openInApplication(ctx context.Context, target string, app *Application) error {
	if app == nil {
		return exec.CommandContext(ctx, "xdg-open", target).Run()
	}
	if strings.HasSuffix(app.Path, ".desktop") {
		return exec.CommandContext(ctx, "gio", "launch", app.Path, target).Run()
	}
	if app.Path == "" {
		return fmt.Errorf("choose an installed desktop application")
	}
	return shell.RunDetached(app.Path, target)
}
