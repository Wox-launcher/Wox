package launcher

import (
	"context"
	"strings"

	"wox/resource/licenses"
	launcherview "wox/ui/launcher/view"
	woxwidget "wox/ui/widget"
	"wox/util"
	"wox/util/diagnostic"
)

// buildAboutSettingsPage maps core version state and external actions into the About view.
func (a *App) buildAboutSettingsPage(snapshot settingsSnapshot, width, height, imageScale float32) woxwidget.Widget {
	licensesLabel := a.language.translate("i18n:ui_about_licenses")
	if snapshot.about.LicensesOpen {
		return launcherview.AboutLicensesView(launcherview.AboutLicensesProps{
			Width: width, Height: height, Theme: snapshot.palette,
			Window: a.settingsWindow.settingsNativeWindow(),
			Title:  licensesLabel, Back: a.language.translate("i18n:ui_back"),
			Empty:   a.language.translate("i18n:ui_about_licenses_unavailable"),
			Entries: licenses.Entries(), Selected: snapshot.about.SelectedLicense,
			OnBack:   func() { a.aboutSettings.setLicensePage(snapshot.about.SelectedLicense != nil, nil) },
			OnSelect: func(entry licenses.Entry) { a.aboutSettings.setLicensePage(true, &entry) },
		})
	}
	version := strings.TrimSpace(snapshot.about.Version)
	versionLabel := a.language.translate("i18n:ui_about_version")
	if version != "" {
		versionLabel += " " + version
	} else if snapshot.about.Loading {
		versionLabel += "…"
	}
	theme := snapshot.palette
	iconTint := theme.ControlText
	iconSize := physicalImageSize(int(theme.Scaled(16)), imageScale)
	return launcherview.AboutSettingsView(launcherview.AboutSettingsProps{
		Width: width, Height: height, AppIcon: a.imageForSurface(appIconImageSource, 256, settingsPalette().Background), Version: version, VersionLabel: versionLabel,
		Description: a.language.translate("i18n:ui_about_description"), Status: snapshot.about.Error, Theme: theme,
		Links: []launcherview.AboutLink{
			{ID: "about-open-onboarding-button", Label: a.language.translate("i18n:ui_about_onboarding"), Icon: a.imageForTint(settingControlIconSource("onboarding"), &iconTint, iconSize), OnTap: a.openAboutOnboarding},
			{ID: "about-link-documentation", Label: a.language.translate("i18n:ui_about_docs"), Icon: a.imageForTint(settingControlIconSource("documentation"), &iconTint, iconSize), OnTap: func() { a.openAboutLink("https://www.woxlauncher.com/") }},
			{ID: "about-link-blog", Label: a.language.translate("i18n:ui_about_blog"), Icon: a.imageForTint(settingControlIconSource("article"), &iconTint, iconSize), OnTap: func() { a.openAboutLink(aboutBlogURL(a.language.activeCode())) }},
			{ID: "about-link-github", Label: a.language.translate("i18n:ui_about_github"), Icon: a.imageForTint(pluginMetadataIconSource("github"), &iconTint, iconSize), OnTap: func() { a.openAboutLink(aboutMenuGithubURL) }},
			{ID: "about-link-release-notes", Label: a.language.translate("i18n:ui_about_release_notes"), Icon: a.imageForTint(settingControlIconSource("history"), &iconTint, iconSize), OnTap: func() { a.openAboutLink(aboutMenuChangelogURL) }},
		},
		Licenses: launcherview.AboutLink{ID: "about-open-licenses", Label: licensesLabel, Icon: a.imageForTint(settingControlIconSource("license"), &theme.TextSecondary, iconSize), OnTap: a.aboutSettings.ShowLicenses},
	})
}

// aboutBlogURL uses the English blog for languages without a dedicated edition.
func aboutBlogURL(lang string) string {
	if isChineseLangCode(lang) {
		return "https://www.woxlauncher.com/zh/blog/"
	}
	return "https://www.woxlauncher.com/blog/"
}

// openAboutOnboarding uses the same dedicated-window entry point as startup.
func (a *App) openAboutOnboarding() {
	if err := a.OpenOnboarding(context.Background()); err != nil {
		util.GetLogger().Warn(a.lifecycleCtx, "open About onboarding failed: "+diagnostic.ErrorKind(err))
		a.aboutSettings.SetError(err.Error())
	}
}

// openAboutLink records native browser failures in the existing About status state.
func (a *App) openAboutLink(target string) {
	if err := a.settingsWindow.settingsNativeWindow().OpenExternalURL(target); err != nil {
		util.GetLogger().Warn(a.lifecycleCtx, "open About link failed: "+diagnostic.ErrorKind(err))
		a.aboutSettings.SetError(err.Error())
	}
}
