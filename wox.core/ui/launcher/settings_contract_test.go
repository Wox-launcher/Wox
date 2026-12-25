package launcher

import (
	"encoding/json"
	"testing"

	"wox/i18n"
	"wox/setting"
	"wox/ui/contract"
)

func TestSettingsDataFromContract(t *testing.T) {
	loaded := contract.GeneralSettings{
		MainHotkey:                   "Alt+Space",
		MainHotkeyRegistrationFailed: true,
		MainHotkeyRegistrationError:  "i18n:ui_hotkey_registration_unsupported",
		LangCode:                     i18n.LangCodeZhCn,
		QueryHotkeys: []setting.QueryHotkey{{
			Name: "Docs", Hotkey: "Ctrl+D", Query: "docs", Position: setting.QueryHotkeyPositionTopCenter, MaxResultCount: 8, HideResults: true, HidePreviewTags: true,
		}},
		ResultBindings: []setting.ResultBinding{{
			Hash: "h1", PluginID: "app", Title: "Chrome", Alias: "ch",
		}},
		QueryAliases:             []setting.QueryAlias{{Alias: "g", Query: "google {0}"}},
		TrayQueries:              []setting.TrayQuery{{Query: "clipboard", HideQueryBox: true}},
		CloudSyncDisabledPlugins: []string{"plugin-a"},
		HiddenPluginStores:       []string{"flow"},
		PrimaryGlance:            setting.GlanceRef{PluginId: "plugin-a", GlanceId: "weather"},
		UIDensity:                setting.UiDensityCompact,
		EnablePrivacyMode:        true,
	}

	data, err := settingsDataFromContract(loaded)
	if err != nil {
		t.Fatalf("settingsDataFromContract returned error: %v", err)
	}
	if data.MainHotkey != "Alt+Space" || data.LangCode != "zh_CN" || data.UIDensity != "compact" {
		t.Fatalf("basic settings = %+v", data)
	}
	if !data.MainHotkeyRegistrationFailed {
		t.Fatal("main hotkey registration failure was not copied")
	}
	if data.MainHotkeyRegistrationError != loaded.MainHotkeyRegistrationError {
		t.Fatal("main hotkey registration error was not copied")
	}
	if !data.EnablePrivacyMode {
		t.Fatal("private mode was not copied")
	}
	if len(data.QueryHotkeys) != 1 || data.QueryHotkeys[0].Position != "top_center" || data.QueryHotkeys[0].MaxResultCount != 8 || !data.QueryHotkeys[0].HideResults || !data.QueryHotkeys[0].HidePreviewTags {
		t.Fatalf("query hotkeys = %+v", data.QueryHotkeys)
	}
	if len(data.ResultBindings) != 1 || data.ResultBindings[0].Alias != "ch" {
		t.Fatalf("result bindings = %+v", data.ResultBindings)
	}
	if len(data.HiddenPluginStores) != 1 || data.HiddenPluginStores[0] != "flow" {
		t.Fatalf("hidden plugin stores = %+v", data.HiddenPluginStores)
	}
	if data.PrimaryGlance.PluginID != "plugin-a" || data.PrimaryGlance.GlanceID != "weather" {
		t.Fatalf("primary glance = %+v", data.PrimaryGlance)
	}
	var trayQueries []setting.TrayQuery
	if err := json.Unmarshal(data.TrayQueries, &trayQueries); err != nil {
		t.Fatalf("decode tray queries: %v", err)
	}
	if len(trayQueries) != 1 || trayQueries[0].Query != "clipboard" || !trayQueries[0].HideQueryBox {
		t.Fatalf("tray queries = %+v", trayQueries)
	}
}

func TestLocalizedLanguageSettingIncludesDescription(t *testing.T) {
	app := bindTestApp(&App{
		language: languageCatalog{
			translations: map[string]string{
				"ui_lang":      "语言",
				"ui_lang_tips": "Wox 使用的界面语言",
			},
		},
	})
	item := app.generalSettings.localizedSettingItem(settingItem{key: "LangCode", title: "Language", description: "Language used by Wox"})

	if item.title != "语言" || item.description != "Wox 使用的界面语言" {
		t.Fatalf("localized language item = %#v", item)
	}
}

func TestLocalizedAppFontFamilySystemDefault(t *testing.T) {
	app := bindTestApp(&App{
		language: languageCatalog{
			translations: map[string]string{
				"ui_app_font_family":                "字体",
				"ui_app_font_family_tips":           "为 Wox 界面选择系统字体",
				"ui_app_font_family_system_default": "跟随系统默认",
			},
		},
	})
	item := app.generalSettings.localizedSettingItem(systemFontSettingItem(settingsSnapshot{
		appearance: appearanceSettingsSnapshot{FontFamilies: []string{"Arial", "Bahnschrift"}},
	}))

	if item.title != "字体" || item.description != "为 Wox 界面选择系统字体" {
		t.Fatalf("localized font item = %#v", item)
	}
	if len(item.choices) < 3 {
		t.Fatalf("font choices = %#v", item.choices)
	}
	if item.choices[0].value != "" || item.choices[0].label != "跟随系统默认" {
		t.Fatalf("system default choice = %#v", item.choices[0])
	}
	if item.choices[1].label != "Arial" || item.choices[2].label != "Bahnschrift" {
		t.Fatalf("installed font labels should stay untranslated, got %#v", item.choices)
	}
	if got := settingValueLabel(item); got != "跟随系统默认" {
		t.Fatalf("closed font dropdown label = %q", got)
	}
}

func TestLocalizedDebugSettings(t *testing.T) {
	app := bindTestApp(&App{
		language: languageCatalog{
			translations: map[string]string{
				"ui_cloud_sync_server_url":                             "同步服务地址",
				"ui_cloud_sync_server_url_tips":                        "切换后退出当前同步账户",
				"ui_cloud_sync_server_url_production":                  "产线",
				"ui_cloud_sync_server_url_local":                       "本地",
				"ui_debug_show_score_tail":                             "显示分数尾标",
				"ui_debug_show_score_tail_tips":                        "显示排序分数",
				"ui_debug_show_performance_tail":                       "显示性能尾标",
				"ui_debug_show_performance_tail_tips":                  "显示查询耗时",
				"ui_debug_show_performance_tail_batch":                 "批次",
				"ui_debug_show_performance_tail_batch_tips":            "显示批次",
				"ui_debug_show_performance_tail_plugin_query":          "插件执行时间",
				"ui_debug_show_performance_tail_plugin_query_tips":     "显示插件耗时",
				"ui_debug_show_performance_tail_backend_prepared":      "后端准备发送时间",
				"ui_debug_show_performance_tail_backend_prepared_tips": "显示后端耗时",
				"ui_debug_show_performance_tail_ui_received":           "UI 收到结果时间",
				"ui_debug_show_performance_tail_ui_received_tips":      "显示 UI 接收耗时",
				"ui_debug_holiday_decoration":                          "节日装饰预览",
				"ui_debug_holiday_decoration_tips":                     "直接切换预览所有可用的节日装饰效果，无需修改系统时间",
				"ui_debug_holiday_decoration_auto":                     "自动",
				"ui_holiday_decoration_winter_snow":                    "冬日飘雪",
				"ui_holiday_decoration_new_year":                       "元旦烟火",
				"ui_debug_homepage_highlight":                          "功能提示预览",
				"ui_debug_homepage_highlight_tips":                     "无需满足展示条件，直接预览已注册的功能提示",
				"feature_tip_frequent_results_title":                   "首页常用项目",
				"homepage_highlight_widgets_title":                     "探索首页小组件",
				"ui_debug_query_shortcuts":                             "模拟快捷键推荐",
				"ui_debug_query_shortcuts_tips":                        "显示示例推荐",
			},
		},
	})
	items := settingItems("debug", settingsData{ShowPerformanceTail: true})
	wantTitles := []string{"同步服务地址", "显示分数尾标", "显示性能尾标", "批次", "插件执行时间", "后端准备发送时间", "UI 收到结果时间", "节日装饰预览", "功能提示预览", "模拟快捷键推荐"}
	wantDescriptions := []string{"切换后退出当前同步账户", "显示排序分数", "显示查询耗时", "显示批次", "显示插件耗时", "显示后端耗时", "显示 UI 接收耗时", "直接切换预览所有可用的节日装饰效果，无需修改系统时间", "无需满足展示条件，直接预览已注册的功能提示", "显示示例推荐"}
	for index := range items {
		items[index] = app.generalSettings.localizedSettingItem(items[index])
		if items[index].title != wantTitles[index] || items[index].description != wantDescriptions[index] {
			t.Fatalf("localized debug item %d = %#v", index, items[index])
		}
	}
	if items[0].title != "同步服务地址" || items[0].choices[0].label != "产线" || items[0].choices[1].label != "本地" {
		t.Fatalf("localized cloud sync server item = %#v", items[0])
	}
}
