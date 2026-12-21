package ui

import (
	"context"
	"errors"
	"time"
	"wox/common"
	"wox/database"
	"wox/plugin"
	appplugin "wox/plugin/system/app"
	"wox/wrapped"
)

// WrappedReport builds the single-source-of-truth annual Wrapped report and enriches app/plugin icons and synced notes.
func (s *CoreServices) WrappedReport(ctx context.Context, sessionID string, year int) (wrapped.YearReport, error) {
	db := database.GetDB()
	if db == nil {
		return wrapped.YearReport{}, errors.New("db not initialized")
	}

	callCtx := uiServiceContext(ctx, sessionID)
	report, err := wrapped.BuildYearReport(callCtx, db, year, time.Now())
	if err != nil {
		return wrapped.YearReport{}, err
	}

	appIDSet := map[string]struct{}{}
	addAppID := func(id string) {
		if id != "" {
			appIDSet[id] = struct{}{}
		}
	}
	for _, app := range report.TopApps {
		addAppID(app.ID)
	}
	for _, app := range report.WallApps {
		addAppID(app.ID)
	}
	if report.LongestCompanion != nil {
		addAppID(report.LongestCompanion.ID)
	}
	addAppID(report.WorkdayWeekend.WorkdayTopApp.ID)
	addAppID(report.WorkdayWeekend.WeekendTopApp.ID)
	addAppID(report.LateNight.App.ID)
	addAppID(report.AppStory.PrimaryApp.ID)
	addAppID(report.AppStory.SecondaryApp.ID)

	if len(appIDSet) > 0 {
		appIDs := make([]string, 0, len(appIDSet))
		for id := range appIDSet {
			appIDs = append(appIDs, id)
		}
		appIcons := appplugin.GetUsageAppIcons(callCtx, appIDs)
		applyAppIcon := func(ref *wrapped.AppRef) {
			if icon, ok := appIcons[ref.ID]; ok {
				ref.Icon = icon
			}
		}
		for i := range report.TopApps {
			if icon, ok := appIcons[report.TopApps[i].ID]; ok {
				report.TopApps[i].Icon = icon
			}
		}
		for i := range report.WallApps {
			if icon, ok := appIcons[report.WallApps[i].ID]; ok {
				report.WallApps[i].Icon = icon
			}
		}
		if report.LongestCompanion != nil {
			if icon, ok := appIcons[report.LongestCompanion.ID]; ok {
				report.LongestCompanion.Icon = icon
			}
		}
		applyAppIcon(&report.WorkdayWeekend.WorkdayTopApp)
		applyAppIcon(&report.WorkdayWeekend.WeekendTopApp)
		applyAppIcon(&report.LateNight.App)
		applyAppIcon(&report.AppStory.PrimaryApp)
		applyAppIcon(&report.AppStory.SecondaryApp)
	}

	pluginIcons := map[string]common.WoxImage{}
	for _, inst := range plugin.GetPluginManager().GetPluginInstances() {
		if inst != nil && inst.Metadata.Id != "" {
			icon := common.ParseWoxImageOrDefault(inst.Metadata.Icon, common.WoxImage{})
			if !icon.IsEmpty() {
				pluginIcons[inst.Metadata.Id] = inst.ConvertIcon(callCtx, icon)
			}
		}
	}
	for i := range report.TopPlugins {
		if icon, ok := pluginIcons[report.TopPlugins[i].ID]; ok {
			report.TopPlugins[i].Icon = icon
		}
	}
	for i := range report.WallPlugins {
		if icon, ok := pluginIcons[report.WallPlugins[i].ID]; ok {
			report.WallPlugins[i].Icon = icon
		}
	}
	if icon, ok := pluginIcons[report.ToolStory.PluginID]; ok {
		report.ToolStory.Icon = icon
	}

	if curNote, noteErr := wrapped.LoadNote(db, year); noteErr == nil {
		report.SavedNote = curNote.Text
	}
	if prevNote, prevErr := wrapped.LoadNote(db, year-1); prevErr == nil && prevNote.Text != "" {
		report.PreviousYearNote = prevNote.Text
		report.PreviousYearNoteDate = prevNote.UpdatedAt
	}

	return report, nil
}

// SaveWrappedNote persists the user's cross-year note via Cloud Sync-backed plugin settings.
func (s *CoreServices) SaveWrappedNote(_ context.Context, _ string, year int, note string) error {
	db := database.GetDB()
	if db == nil {
		return errors.New("db not initialized")
	}
	return wrapped.SaveNote(db, year, note, time.Now())
}
