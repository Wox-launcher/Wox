package extension

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
)

// Wait for Launch Services to accept the request, without waiting for the app to exit.
func openInApplication(ctx context.Context, target string, app *Application) error {
	var args []string
	switch {
	case app == nil:
		if strings.HasSuffix(target, ".app") {
			args = append(args, "-a", target)
			target = ""
		}
	case app.Path != "":
		if !strings.HasSuffix(strings.ToLower(app.Path), ".app") {
			return fmt.Errorf("choose an application bundle")
		}
		args = append(args, "-a", app.Path)
	case app.BundleID != "":
		args = append(args, "-b", app.BundleID)
	case app.Name != "":
		args = append(args, "-a", app.Name)
	default:
		return fmt.Errorf("no matching macOS application")
	}
	if target != "" {
		args = append(args, "--", target)
	}
	return exec.CommandContext(ctx, "/usr/bin/open", args...).Run()
}
