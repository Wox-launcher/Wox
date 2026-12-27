package extension

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"wox/common"
	"wox/plugin"
	"wox/util/selection"
	"wox/util/window"
)

// indexedDesktopApps shares the launcher's catalog and avoids scanning the filesystem on every command.
func indexedDesktopApps() []plugin.DesktopApp {
	instance := plugin.GetPluginManager().GetPluginInstanceById(common.AppPluginID)
	if instance == nil {
		return nil
	}
	catalog, ok := instance.Plugin.(plugin.DesktopAppCatalog)
	if !ok {
		return nil
	}
	return catalog.DesktopApps()
}

// installedApplications only exposes public app metadata, never shortcut arguments.
func installedApplications() []Application {
	apps := indexedDesktopApps()
	result := make([]Application, 0, len(apps))
	for _, app := range apps {
		item := Application{Name: app.Name, Path: app.Path}
		if strings.EqualFold(filepath.Ext(app.Path), ".app") {
			item.BundleID = app.Identity
		}
		result = append(result, item)
	}
	return result
}

// currentApplication resolves only the process captured before Wox took focus.
func currentApplication(env plugin.QueryEnv) (Application, error) {
	pid := env.ActiveWindowPid
	if pid <= 0 || pid == os.Getpid() {
		return Application{}, fmt.Errorf("no external application was recorded")
	}
	path := window.GetProcessPath(pid)
	if path == "" {
		return Application{}, fmt.Errorf("the recorded application is no longer available")
	}
	app := applicationAt(path)
	if app.BundleID == "" && strings.HasSuffix(path, ".app") {
		app.BundleID = window.GetProcessIdentity(pid)
	}
	return app, nil
}

// selectedContent never substitutes the launcher's own selection or current clipboard.
func selectedContent(ctx context.Context, q plugin.Query, kind selection.SelectionType) (any, error) {
	selected := q.Selection
	if (selected.Type == "" || selected.IsEmpty()) && q.Type != plugin.QueryTypeSelection {
		var err error
		selected, err = selection.GetSelectedForWindow(ctx, q.Env.ActiveWindowPid, q.Env.ActiveWindowId, kind)
		if err != nil {
			return nil, err
		}
	}
	if selected.Type != kind || selected.IsEmpty() {
		return nil, fmt.Errorf("no matching selection in the recorded window")
	}
	if kind == selection.SelectionTypeText {
		return selected.Text, nil
	}
	files := make([]map[string]string, 0, len(selected.FilePaths))
	for _, path := range selected.FilePaths {
		files = append(files, map[string]string{"path": path})
	}
	return files, nil
}

// chooseApplication uses the same native picker as Wox's filePath settings.
func chooseApplication(ctx context.Context) (any, error) {
	ui := plugin.GetPluginManager().GetUI()
	if ui == nil {
		return nil, fmt.Errorf("application picker is unavailable")
	}
	paths := ui.PickFiles(ctx, common.PickFilesParams{})
	if len(paths) == 0 || paths[0] == "" {
		return nil, nil
	}
	return applicationAt(paths[0]), nil
}

// openTarget never downgrades an explicit application request to a default open.
func openTarget(ctx context.Context, target string, app *Application) error {
	if strings.TrimSpace(target) == "" || strings.HasPrefix(target, "-") || strings.ContainsRune(target, 0) {
		return fmt.Errorf("invalid open target")
	}
	if app != nil {
		if app.Path != "" {
			if stat, err := os.Stat(app.Path); err != nil || !filepath.IsAbs(app.Path) || !validApplicationPath(app.Path, stat) {
				return fmt.Errorf("selected application is missing, choose another application")
			}
		} else if strings.TrimSpace(app.Name) == "" && app.BundleID == "" && app.WindowsAppID == "" {
			return fmt.Errorf("no application selected")
		}
	}
	return openInApplication(ctx, target, app)
}
