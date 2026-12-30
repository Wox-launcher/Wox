package launcher

import (
	"encoding/json"
	"fmt"
	"net/url"
	"runtime"
	"strconv"
	"strings"

	"wox/common/icons"
	"wox/network"
	woxcomponent "wox/ui/launcher/component"
	previewview "wox/ui/launcher/view/preview"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
	"wox/util"
	"wox/util/diagnostic"
)

type pluginDetailPreviewData struct {
	ID             string   `json:"Id"`
	Name           string   `json:"Name"`
	Description    string   `json:"Description"`
	Author         string   `json:"Author"`
	Version        string   `json:"Version"`
	Icon           woxImage `json:"Icon"`
	Website        string   `json:"Website"`
	Runtime        string   `json:"Runtime"`
	ScreenshotURLs []string `json:"ScreenshotUrls"`
	StarCount      *int     `json:"StarCount"`
	DownloadCount  *int     `json:"DownloadCount"`
	HasWidgets     bool     `json:"HasWidgets"`
}

// buildPluginDetailPreview resolves controller-owned images, badges, and tooltips before rendering the pure metadata view.
func (a *App) buildPluginDetailPreview(data pluginDetailPreviewData, palette uiPalette, width, height, imageScale float32) woxwidget.Widget {
	densityScale := a.appearance.densityMetrics.normalized().scale
	statistics := a.buildPluginDetailStatistics(data, palette, densityScale, imageScale)

	runtimeLabel := pluginRuntimeLabel(data.Runtime)
	var runtimeIcon *woxui.Image
	var onRuntimeHover func(bool, woxui.Rect)
	if runtimeLabel != "" {
		if source := pluginMetadataIconSource(strings.ToLower(data.Runtime)); source.ImageData != "" {
			runtimeIcon = a.imageForSurface(source, physicalImageSize(16, imageScale), palette.queryBackground)
		}
		tooltip := a.language.translate("i18n:ui_plugin_filter_runtime") + ": " + runtimeLabel
		onRuntimeHover = func(inside bool, anchor woxui.Rect) {
			a.previews.setPreviewTooltip(inside, tooltip, anchor)
		}
	}

	var widgetsIcon *woxui.Image
	var onWidgetsHover func(bool, woxui.Rect)
	if data.HasWidgets {
		widgetsIcon = a.imageForSurface(fromCoreImage(icons.Get(icons.SysWidgets)), physicalImageSize(16, imageScale), palette.queryBackground)
		tooltip := a.language.translate("i18n:ui_plugin_widgets_badge_tooltip")
		onWidgetsHover = func(inside bool, anchor woxui.Rect) {
			a.previews.setPreviewTooltip(inside, tooltip, anchor)
		}
	}

	var sandboxedIcon *woxui.Image
	var onSandboxedHover func(bool, woxui.Rect)
	if strings.EqualFold(data.Runtime, "wasm") {
		sandboxedIcon = a.imageForSurface(fromCoreImage(icons.Get(icons.PluginSandboxed)), physicalImageSize(16, imageScale), palette.queryBackground)
		tooltip := a.language.translate("i18n:ui_plugin_sandboxed_tooltip")
		onSandboxedHover = func(inside bool, anchor woxui.Rect) {
			a.previews.setPreviewTooltip(inside, tooltip, anchor)
		}
	}

	websiteLabel, websiteIcon, onWebsite := a.buildPluginDetailWebsiteBadge(data.Website, palette, imageScale)

	hasBadges := runtimeLabel != "" || widgetsIcon != nil || sandboxedIcon != nil || websiteLabel != ""
	headerHeight := previewview.PluginDetailPreviewHeaderHeight(width, height, densityScale, hasBadges)

	var screenshot woxwidget.Widget
	if len(data.ScreenshotURLs) > 0 && !network.IsOffline() && height > headerHeight+previewview.PluginDetailPreviewMinScreenshotSpace(densityScale) {
		screenshotHeight := max(float32(0), height-headerHeight-previewview.PluginDetailPreviewScreenshotGap(densityScale))
		source := woxImage{ImageType: "url", ImageData: data.ScreenshotURLs[0]}
		screenshot = a.previews.buildPreviewImage(source, source, palette, width, screenshotHeight, imageScale)
	}

	var icon *woxui.Image
	hasIcon := data.Icon.ImageType != "" && data.Icon.ImageData != ""
	if hasIcon {
		icon = a.imageForSurface(data.Icon, physicalImageSize(40, imageScale), palette.queryBackground)
	}

	return previewview.PluginDetailPreviewView(previewview.PluginDetailPreviewProps{
		Width:            width,
		Height:           height,
		DensityScale:     densityScale,
		Theme:            palette.componentTheme(),
		Name:             data.Name,
		Description:      data.Description,
		Author:           data.Author,
		Version:          data.Version,
		Statistics:       statistics,
		Runtime:          runtimeLabel,
		RuntimeIcon:      runtimeIcon,
		OnRuntimeHover:   onRuntimeHover,
		WidgetsIcon:      widgetsIcon,
		OnWidgetsHover:   onWidgetsHover,
		SandboxedIcon:    sandboxedIcon,
		OnSandboxedHover: onSandboxedHover,
		WebsiteLabel:     websiteLabel,
		WebsiteIcon:      websiteIcon,
		OnWebsite:        onWebsite,
		Icon:             icon,
		HasIcon:          hasIcon,
		Screenshot:       screenshot,
	})
}

func (a *App) buildPluginDetailStatistics(data pluginDetailPreviewData, palette uiPalette, densityScale, imageScale float32) []previewview.PluginDetailStatistic {
	statistics := make([]previewview.PluginDetailStatistic, 0, 2)
	iconSize := physicalImageSize(int(13*densityScale+0.5), imageScale)
	tint := palette.resultSubtitle
	for _, item := range []struct {
		id, icon, label string
		count           *int
	}{
		{"stars", icons.ControlStarFilled, "i18n:ui_plugin_store_sort_stars", data.StarCount},
		{"downloads", icons.ControlDownload, "i18n:ui_plugin_store_sort_downloads", data.DownloadCount},
	} {
		if item.count == nil {
			continue
		}
		value := fmt.Sprint(*item.count)
		tooltip := a.language.translate(item.label) + ": " + value
		statistics = append(statistics, previewview.PluginDetailStatistic{
			ID:    item.id,
			Value: value,
			Icon:  a.imageForTint(fromCoreImage(icons.Get(item.icon)), &tint, iconSize),
			OnHover: func(inside bool, anchor woxui.Rect) {
				a.previews.setPreviewTooltip(inside, tooltip, anchor)
			},
		})
	}
	return statistics
}

func (a *App) buildPluginDetailWebsiteBadge(rawWebsite string, palette uiPalette, imageScale float32) (string, *woxui.Image, func()) {
	website := strings.TrimSpace(rawWebsite)
	if website == "" {
		return "", nil, nil
	}
	tint := palette.previewText
	websiteLabel := a.language.translate("i18n:ui_plugin_website")
	websiteIcon := a.imageForTint(settingControlIconSource("external"), &tint, physicalImageSize(13, imageScale))
	if parsed, err := url.Parse(website); err == nil && (strings.EqualFold(parsed.Hostname(), "github.com") || strings.EqualFold(parsed.Hostname(), "gist.github.com") || strings.EqualFold(parsed.Hostname(), "www.github.com")) {
		websiteLabel = "GitHub"
		websiteIcon = a.imageForTint(pluginMetadataIconSource("github"), &tint, physicalImageSize(14, imageScale))
	}
	onWebsite := func() {
		if a.window == nil {
			return
		}
		if err := a.window.OpenExternalURL(website); err != nil {
			util.GetLogger().Warn(a.lifecycleCtx, "open plugin website failed: "+diagnostic.ErrorKind(err))
		}
	}
	return websiteLabel, websiteIcon, onWebsite
}

type updatePreviewData struct {
	CurrentVersion    string `json:"currentVersion"`
	LatestVersion     string `json:"latestVersion"`
	ReleaseChannel    string `json:"releaseChannel"`
	ReleaseNotes      string `json:"releaseNotes"`
	DownloadURL       string `json:"downloadUrl"`
	Status            string `json:"status"`
	HasUpdate         bool   `json:"hasUpdate"`
	Error             string `json:"error"`
	AutoUpdateEnabled bool   `json:"autoUpdateEnabled"`
}

type aiStreamPreviewData struct {
	Answer         string `json:"answer"`
	Reasoning      string `json:"reasoning"`
	Status         string `json:"status"`
	StatusLabel    string `json:"statusLabel"`
	ReasoningTitle string `json:"reasoningTitle"`
	AnswerTitle    string `json:"answerTitle"`
}

type hotkeyOverviewPreviewData struct {
	Search string `json:"search"`
}

func decodeStructuredPreview[T any](value string) (T, error) {
	var data T
	if err := json.Unmarshal([]byte(value), &data); err != nil {
		return data, err
	}
	return data, nil
}

func previewTagsForValues(values ...string) []previewTag {
	tags := make([]previewTag, 0, len(values))
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			tags = append(tags, previewTag{Label: value})
		}
	}
	return tags
}

// buildUpdatePreview maps update state and translated labels into the dedicated Flutter-aligned view.
func (a *App) buildUpdatePreview(id string, data updatePreviewData, palette uiPalette, width, height, imageScale float32) woxwidget.Widget {
	// The header title carries the update state and the pill carries the version,
	// so the panel does not echo the "update" query as a bare "Update" heading.
	title := a.language.translate("i18n:plugin_update_title")
	status := ""
	statusColor := woxui.Color{R: 76, G: 175, B: 80, A: 255}
	if !data.AutoUpdateEnabled {
		status = a.language.translate("i18n:plugin_update_status_auto_update_disabled")
		statusColor = woxui.Color{R: 255, G: 152, B: 0, A: 255}
	} else if !data.HasUpdate {
		version := strings.TrimSpace(data.LatestVersion)
		if version == "" {
			version = strings.TrimSpace(data.CurrentVersion)
		}
		if version == "" {
			status = a.language.translate("i18n:plugin_update_status_none")
		} else {
			title = a.language.translate("i18n:plugin_update_title_up_to_date")
			status = version
		}
	} else {
		current := strings.TrimSpace(data.CurrentVersion)
		latest := strings.TrimSpace(data.LatestVersion)
		unknown := a.language.translate("i18n:plugin_update_unknown")
		if current == "" {
			current = unknown
		}
		if latest == "" {
			latest = unknown
		}
		status = current + "\u2192" + latest
		statusColor = woxui.Color{R: 255, G: 152, B: 0, A: 255}
	}
	if data.AutoUpdateEnabled {
		switch strings.ToLower(data.Status) {
		case "error":
			statusColor = woxui.Color{R: 244, G: 67, B: 54, A: 255}
		case "downloading":
			statusColor = woxui.Color{R: 33, G: 150, B: 243, A: 255}
		}
	}
	if data.HasUpdate {
		title = a.language.translate("i18n:plugin_doctor_version_update_available")
	}
	betaLabel := ""
	if strings.EqualFold(data.ReleaseChannel, "beta") {
		betaLabel = a.language.translate("i18n:plugin_update_release_channel_beta")
	}
	scale := a.appearance.densityMetrics.normalized().scale
	return previewview.UpdatePreviewView(previewview.UpdatePreviewProps{
		ID: id, Width: width, Height: height, Scale: scale, Window: a.window, Theme: palette.componentTheme(), Title: title, Error: data.Error,
		BetaLabel: betaLabel, StatusLabel: status, StatusColor: statusColor, AutoUpdateEnabled: data.AutoUpdateEnabled,
		DisabledTitle: a.language.translate("i18n:plugin_update_auto_update_disabled_title"), DisabledDescription: a.language.translate("i18n:plugin_update_auto_update_disabled_desc"),
		DisabledAction: a.language.translate("i18n:plugin_update_action_enable_auto_update") + " (enter)", OnPrimaryAction: a.activateSelected,
		ReleaseNotes: data.ReleaseNotes, NoReleaseNotes: a.language.translate("i18n:plugin_update_no_release_notes"),
		SectionNew: a.language.translate("i18n:plugin_update_section_new"), SectionImprovements: a.language.translate("i18n:plugin_update_section_improvements"),
		SectionFixes: a.language.translate("i18n:plugin_update_section_fixes"), SectionChanged: a.language.translate("i18n:plugin_update_section_changed"),
		SectionRemoved: a.language.translate("i18n:plugin_update_section_removed"), SectionSecurity: a.language.translate("i18n:plugin_update_section_security"),
		SectionStore: a.language.translate("i18n:plugin_update_section_store"), GroupPlugin: a.language.translate("i18n:plugin_update_group_plugin"),
		GroupTheme: a.language.translate("i18n:plugin_update_group_theme"),
		MeasureText: func(value string, style woxui.TextStyle) float32 {
			metrics, _ := a.window.MeasureText(value, style)
			return metrics.Size.Width
		},
		RenderMarkdown: func(markdownID, value string, markdownWidth float32) woxwidget.Widget {
			return woxcomponent.WoxMarkdown(a.previews.markdownProps(markdownID, value, "", palette, markdownWidth, imageScale))
		},
	})
}

func formatAIStreamPreview(data aiStreamPreviewData) string {
	parts := make([]string, 0, 2)
	if reasoning := strings.TrimSpace(data.Reasoning); reasoning != "" {
		title := strings.TrimSpace(data.ReasoningTitle)
		if title == "" {
			title = "Reasoning"
		}
		parts = append(parts, title+"\n\n"+reasoning)
	}
	answer := strings.TrimSpace(data.Answer)
	if answer == "" {
		answer = strings.TrimSpace(data.StatusLabel)
	}
	if answer == "" {
		answer = "Waiting for answer\u2026"
	}
	if data.AnswerTitle != "" && len(parts) > 0 {
		answer = data.AnswerTitle + "\n\n" + answer
	}
	parts = append(parts, answer)
	return strings.Join(parts, "\n\n\u2500\u2500\u2500\u2500\u2500\u2500\u2500\u2500\n\n")
}

// prepareHotkeyOverview shares one filtered set of live bindings between the query and preview.
func (a *App) prepareHotkeyOverview(raw string) *previewview.HotkeyOverview {
	data, _ := decodeStructuredPreview[hotkeyOverviewPreviewData](raw)
	settings := a.generalSettings.Data()
	entry := func(shortcut, action, source, detail string) previewview.HotkeyOverviewPreviewEntry {
		shortcut = strings.TrimSpace(shortcut)
		labels := formatHotkeyLabels(shortcut)
		if len(labels) == 0 && shortcut != "" {
			labels = []string{shortcut}
		}
		return previewview.HotkeyOverviewPreviewEntry{RawShortcut: shortcut, Labels: labels, Action: action, Detail: detail, Source: source}
	}
	globalScope := a.language.translate("i18n:ui_hotkey_overview_global")
	windowScope := a.language.translate("i18n:ui_hotkey_overview_window")
	launcherScope := a.language.translate("i18n:ui_hotkey_overview_launcher")
	previewScope := a.language.translate("i18n:ui_hotkey_overview_preview")
	settingSource := a.language.translate("i18n:ui_hotkey_overview_source_setting")
	builtinSource := a.language.translate("i18n:ui_hotkey_overview_source_builtin")
	userSource := a.language.translate("i18n:ui_hotkey_overview_source_user")
	launcherEntries := make([]previewview.HotkeyOverviewPreviewEntry, 0, 8)
	if hotkey := a.previewToggleHotkey(); hotkey != "" {
		launcherEntries = append(launcherEntries, entry(hotkey, a.language.translate("i18n:ui_hotkey_overview_preview_toggle"), settingSource, ""))
	}
	launcherEntries = append(launcherEntries,
		entry(a.actionPanelHotkey(), a.language.translate("i18n:ui_hotkey_overview_more_actions"), settingSource, ""),
		entry(a.refinementHotkey(), a.language.translate("i18n:ui_hotkey_overview_filters"), settingSource, ""),
		entry(primaryHotkey("u"), a.language.translate("i18n:ui_hotkey_overview_attention"), builtinSource, ""),
	)
	if hotkey := a.clearQueryHotkey(); hotkey != "" {
		launcherEntries = append(launcherEntries, entry(hotkey, a.language.translate("i18n:ui_hotkey_overview_clear_query"), settingSource, ""))
	}
	for _, nav := range activeNavigationBindings(navigationBindingConfigFromSettings(settings), runtime.GOOS) {
		launcherEntries = append(launcherEntries, entry(nav.hotkey, a.language.translate(nav.labelKey), settingSource, ""))
	}
	sections := []previewview.HotkeyOverviewPreviewSection{
		{Title: globalScope, Entries: []previewview.HotkeyOverviewPreviewEntry{
			entry(settings.MainHotkey, a.language.translate("i18n:ui_hotkey_overview_open_wox"), settingSource, ""),
			entry(settings.SelectionHotkey, a.language.translate("i18n:ui_hotkey_overview_search_selection"), settingSource, ""),
		}},
		{Title: windowScope, Entries: []previewview.HotkeyOverviewPreviewEntry{
			entry(primaryHotkey(","), a.language.translate("i18n:ui_hotkey_overview_open_settings"), builtinSource, ""),
			entry(primaryHotkey("w"), a.language.translate("i18n:ui_hotkey_overview_close_window"), builtinSource, a.language.translate("i18n:ui_hotkey_overview_close_window_detail")),
		}},
		{Title: launcherScope, Entries: launcherEntries},
		{Title: previewScope, Entries: []previewview.HotkeyOverviewPreviewEntry{
			entry(primaryHotkey("b"), a.language.translate("i18n:ui_hotkey_overview_preview_fullscreen"), builtinSource, ""),
			entry(primaryHotkey("shift+f"), a.language.translate("i18n:ui_hotkey_overview_preview_search"), builtinSource, ""),
			entry(primaryHotkey("l"), a.language.translate("i18n:ui_hotkey_overview_file_preview_load"), builtinSource, ""),
			entry(filePreviewWindowHotkey(), a.language.translate("i18n:ui_hotkey_overview_file_preview_window"), builtinSource, ""),
			entry(primaryHotkey("r"), a.language.translate("i18n:ui_hotkey_overview_webview_refresh"), builtinSource, ""),
			entry(primaryHotkey("["), a.language.translate("i18n:ui_hotkey_overview_webview_back"), builtinSource, ""),
			entry(primaryHotkey("]"), a.language.translate("i18n:ui_hotkey_overview_webview_forward"), builtinSource, ""),
			entry(primaryHotkey("o"), a.language.translate("i18n:ui_hotkey_overview_webview_open_in_browser"), builtinSource, ""),
			entry(primaryHotkey("h"), a.language.translate("i18n:ui_hotkey_overview_webview_hide_page"), builtinSource, ""),
			entry(primaryHotkey("w"), a.language.translate("i18n:ui_hotkey_overview_webview_close_page"), builtinSource, ""),
		}},
	}
	queryHotkeys := previewview.HotkeyOverviewPreviewSection{Title: a.language.translate("i18n:ui_hotkey_overview_query_hotkeys")}
	for _, item := range settings.QueryHotkeys {
		if item.Disabled || strings.TrimSpace(item.Hotkey) == "" || strings.TrimSpace(item.Query) == "" {
			continue
		}
		action := strings.TrimSpace(item.Name)
		if action == "" {
			action = item.Query
		}
		detail := ""
		if strings.TrimSpace(item.Query) != strings.TrimSpace(action) {
			detail = item.Query
		}
		queryHotkeys.Entries = append(queryHotkeys.Entries, entry(item.Hotkey, action, userSource, detail))
	}
	sections = append(sections, queryHotkeys)
	queryAliases := previewview.HotkeyOverviewPreviewSection{Title: a.language.translate("i18n:ui_hotkey_overview_query_shortcuts")}
	for _, item := range settings.QueryAliases {
		if !item.Disabled && strings.TrimSpace(item.Alias) != "" && strings.TrimSpace(item.Query) != "" {
			alias := strings.TrimSpace(item.Alias)
			queryAliases.Entries = append(queryAliases.Entries, previewview.HotkeyOverviewPreviewEntry{
				RawShortcut: alias, Labels: []string{alias}, Alias: true, Action: item.Query, Source: userSource,
			})
		}
	}
	sections = append(sections, queryAliases)
	filtered, count := filterHotkeyOverview(sections, data.Search)
	label := a.language.translate("i18n:ui_hotkey_overview_count")
	if count == 1 {
		label = a.language.translate("i18n:ui_hotkey_overview_count_one")
	}
	return &previewview.HotkeyOverview{
		Sections: filtered, Count: strings.ReplaceAll(label, "{count}", strconv.Itoa(count)),
		Title: a.language.translate("i18n:ui_hotkey_overview_title"), Subtitle: a.language.translate("i18n:ui_hotkey_overview_subtitle"),
		Empty: a.language.translate("i18n:ui_hotkey_overview_empty"),
	}
}

var hotkeySearchSeparators = strings.NewReplacer(" ", "", "_", "", "+", "", "-", "")

// filterHotkeyOverview groups sources before searching so narrowing a mixed group keeps its labels in place.
func filterHotkeyOverview(sections []previewview.HotkeyOverviewPreviewSection, search string) ([]previewview.HotkeyOverviewPreviewSection, int) {
	search = strings.ToLower(strings.TrimSpace(search))
	normalized := hotkeySearchSeparators.Replace(search)
	matches := func(value string) bool {
		value = strings.ToLower(value)
		return strings.Contains(value, search) || normalized != "" && strings.Contains(hotkeySearchSeparators.Replace(value), normalized)
	}
	var filtered []previewview.HotkeyOverviewPreviewSection
	count := 0
	for _, section := range sections {
		group := previewview.HotkeyOverviewPreviewSection{Title: section.Title}
		matchGroup := search == "" || matches(section.Title)
		first := true
		for _, entry := range section.Entries {
			if entry.RawShortcut == "" {
				continue
			}
			if first {
				group.Source = entry.Source
				first = false
			} else if group.Source != entry.Source {
				group.Source = ""
			}
			if matchGroup || matches(entry.RawShortcut) || matches(entry.Action) || matches(entry.Source) || matches(entry.Detail) ||
				matches(strings.Join(entry.Labels, " ")) || !entry.Alias && matches(woxcomponent.KeycapText(entry.Labels)) {
				group.Entries = append(group.Entries, entry)
			}
		}
		if len(group.Entries) > 0 {
			filtered = append(filtered, group)
			count += len(group.Entries)
		}
	}
	return filtered, count
}
