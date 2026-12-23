package plugin

import (
	"context"
	"fmt"
	"wox/common"
	"wox/i18n"
	"wox/setting"
	"wox/util/shell"
)

func localizedWoxBlogURL(slug string) string {
	if i18n.GetI18nManager().GetCurrentLangCode() == i18n.LangCodeZhCn {
		return fmt.Sprintf("%s/zh/blog/%s.html", SystemPluginGuideBaseURL, slug)
	}
	return fmt.Sprintf("%s/blog/%s.html", SystemPluginGuideBaseURL, slug)
}

// builtinFeatureTips defines the single shared slot for start-page guidance.
func builtinFeatureTips() []FeatureTip {
	return []FeatureTip{
		{
			ID:             "feature.homepage_frequent_results",
			NameKey:        "i18n:feature_tip_frequent_results_title",
			MessageKey:     "i18n:feature_tip_frequent_results_message",
			Scope:          FeatureTipScopeHomepage,
			Priority:       200,
			MaxImpressions: 3,
			ShouldShow: func(ctx context.Context, eval FeatureTipContext) bool {
				return eval.HasAutomaticResult && setting.GetSettingManager().GetWoxSetting(ctx).FeatureTipUsage.Get().HomepageGuideEligible
			},
			Actions: []FeatureTipAction{
				{ID: "manage_homepage", LabelKey: "i18n:feature_tip_manage_homepage", Run: openFeatureTipSettings("/general/homepage")},
			},
		},
		{
			ID:         "feature.homepage_widgets",
			NameKey:    "i18n:homepage_highlight_widgets_title",
			MessageKey: "i18n:homepage_highlight_widgets_subtitle",
			Scope:      FeatureTipScopeHomepage,
			Priority:   100,
			Upgrade:    &FeatureTipUpgrade{IntroducedInVersion: "2.5.3"},
			ShouldShow: func(ctx context.Context, _ FeatureTipContext) bool {
				layout := setting.GetSettingManager().GetWoxSetting(ctx).HomepageWidgetLayout.Get()
				return layout.Enabled && len(layout.Instances) == 0
			},
			Actions: []FeatureTipAction{
				{ID: "learn_about_widgets", LabelKey: "i18n:homepage_highlight_widgets_action_learn", Run: func(context.Context) error {
					return shell.Open(localizedWoxBlogURL("homepage-widgets"))
				}},
				{ID: "open_widget_settings", LabelKey: "i18n:homepage_highlight_widgets_action_manage", Run: openFeatureTipSettings("/general/widgets")},
			},
		},
	}
}

// openFeatureTipSettings resolves the launcher at invocation, after startup.
func openFeatureTipSettings(path string) func(context.Context) error {
	return func(ctx context.Context) error {
		ui := GetPluginManager().GetUI()
		if ui == nil {
			return fmt.Errorf("launcher UI unavailable")
		}
		ui.OpenSettingWindow(ctx, common.SettingWindowContext{Path: path})
		return nil
	}
}
