package plugin

import (
	"context"
	"fmt"
	"wox/common"
	"wox/common/icons"
	"wox/i18n"
	"wox/util"
	"wox/util/shell"
)

func localizedWoxBlogURL(slug string) string {
	if i18n.GetI18nManager().GetCurrentLangCode() == i18n.LangCodeZhCn {
		return fmt.Sprintf("%s/zh/blog/%s.html", SystemPluginGuideBaseURL, slug)
	}
	return fmt.Sprintf("%s/blog/%s.html", SystemPluginGuideBaseURL, slug)
}

func builtinHomepageHighlights() []HomepageHighlight {
	return []HomepageHighlight{
		{
			ID:                  "feature.homepage_widgets",
			NameKey:             "i18n:homepage_highlight_widgets_title",
			Trigger:             HomepageHighlightTriggerUpgrade,
			IntroducedInVersion: "2.5.3",
			Priority:            100,
			ShouldShow: func(ctx context.Context, eval HomepageHighlightContext) bool {
				if eval.Settings == nil || eval.Settings.HomepageWidgetLayout == nil {
					return false
				}
				layout := eval.Settings.HomepageWidgetLayout.Get()
				return layout.Enabled && len(layout.Instances) == 0
			},
			BuildResult: func(ctx context.Context, eval HomepageHighlightContext) QueryResult {
				return QueryResult{
					Title:    "i18n:homepage_highlight_widgets_title",
					SubTitle: "i18n:homepage_highlight_widgets_subtitle",
					Icon:     icons.Get(icons.SysWidgets),
					Tails:    []QueryResultTail{NewQueryResultTailText("i18n:homepage_highlight_badge_new")},
					Actions: []QueryResultAction{
						{
							Id:        "learn_about_widgets",
							Name:      "i18n:homepage_highlight_widgets_action_learn",
							Icon:      icons.Get(icons.ControlExternal),
							IsDefault: true,
							Action: func(actionCtx context.Context, _ ActionContext) {
								if err := shell.Open(localizedWoxBlogURL("homepage-widgets")); err != nil {
									util.GetLogger().Warn(actionCtx, fmt.Sprintf("failed to open widgets blog url: %s", err.Error()))
								}
							},
						},
						{
							Id:                     "open_widget_settings",
							Name:                   "i18n:homepage_highlight_widgets_action_manage",
							Icon:                   icons.Get(icons.SysWidgets),
							PreventHideAfterAction: true,
							Action: func(actionCtx context.Context, _ ActionContext) {
								if ui := GetPluginManager().GetUI(); ui != nil {
									ui.OpenSettingWindow(actionCtx, common.SettingWindowContext{Path: "/general/widgets"})
								}
							},
						},
					},
				}
			},
		},
	}
}
