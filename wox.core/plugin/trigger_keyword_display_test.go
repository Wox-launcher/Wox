package plugin

import (
	"context"
	"path"
	"testing"
	"wox/common"
	"wox/i18n"
)

func TestValidateTriggerMetadata(t *testing.T) {
	tests := []struct {
		name     string
		metadata Metadata
		wantOK   bool
	}{
		{
			name: "valid icons and descriptions",
			metadata: Metadata{
				TriggerIcons: map[string]string{
					"g":  "emoji:🔍",
					"gh": "relative:images/github.png",
					"em": "",
				},
				TriggerDescriptions: map[string]common.I18nString{
					"g":  "Search Google",
					"gh": "i18n:github_search",
				},
			},
			wantOK: true,
		},
		{
			name: "wildcard icon rejected",
			metadata: Metadata{
				TriggerIcons: map[string]string{"*": "emoji:🔍"},
			},
			wantOK: false,
		},
		{
			name: "empty icon key rejected",
			metadata: Metadata{
				TriggerIcons: map[string]string{"": "emoji:🔍"},
			},
			wantOK: false,
		},
		{
			name: "whitespace icon key rejected",
			metadata: Metadata{
				TriggerIcons: map[string]string{"two words": "emoji:🔍"},
			},
			wantOK: false,
		},
		{
			name: "invalid icon value rejected",
			metadata: Metadata{
				TriggerIcons: map[string]string{"g": "not-an-image"},
			},
			wantOK: false,
		},
		{
			name: "wildcard description rejected",
			metadata: Metadata{
				TriggerDescriptions: map[string]common.I18nString{"*": "Global"},
			},
			wantOK: false,
		},
		{
			name: "whitespace description key rejected",
			metadata: Metadata{
				TriggerDescriptions: map[string]common.I18nString{"two words": "Desc"},
			},
			wantOK: false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.metadata.ValidateTriggerMetadata()
			if tc.wantOK && err != nil {
				t.Fatalf("expected valid metadata, got error: %v", err)
			}
			if !tc.wantOK && err == nil {
				t.Fatalf("expected error for invalid metadata, got nil")
			}
		})
	}
}

func TestSingleFileTriggerIconsRejectRelative(t *testing.T) {
	if err := validateSingleFileMetadataIcon("relative:images/icon.png"); err == nil {
		t.Fatal("expected relative icon to be rejected for single-file plugin")
	}
	if err := validateSingleFileMetadataIcon("emoji:🔍"); err != nil {
		t.Fatalf("expected emoji icon to be accepted, got %v", err)
	}
}

func TestGetTriggerKeywordDisplayPrecedenceAndLifecycle(t *testing.T) {
	ctx := context.Background()
	pluginDir := "/plugins/demo"
	relIcon := common.WoxImage{ImageType: common.WoxImageTypeRelativePath, ImageData: "assets/gh.png"}
	runtimeIcon := common.NewWoxImageEmoji("🚀")

	instance := &Instance{
		PluginDirectory: pluginDir,
		Metadata: Metadata{
			Id:              "demo-plugin",
			TriggerKeywords: []string{"gh", "gl"},
			TriggerIcons: map[string]string{
				"gh": "relative:assets/static-gh.png",
				"gl": "emoji:🦊",
			},
			TriggerDescriptions: map[string]common.I18nString{
				"gh": "Static GitHub",
				"gl": "Static GitLab",
			},
		},
	}

	// Static fallback resolves relative path against plugin directory.
	staticDisplay := instance.GetTriggerKeywordDisplay(ctx, "gh")
	if staticDisplay.Icon.ImageType != common.WoxImageTypeAbsolutePath || staticDisplay.Icon.ImageData != path.Join(pluginDir, "assets/static-gh.png") {
		t.Fatalf("static icon = %+v", staticDisplay.Icon)
	}
	if staticDisplay.Description != "Static GitHub" {
		t.Fatalf("static description = %q", staticDisplay.Description)
	}

	// Runtime registration overrides static icon and description.
	lifecycle := newPluginLifecycle()
	ok, _ := lifecycle.registerTriggerKeyword(ctx, instance, RegisterTriggerKeywordOption{
		Keyword:     "gh",
		Icon:        &runtimeIcon,
		Description: "  Runtime GitHub  ",
	}, false)
	if !ok {
		t.Fatal("registerTriggerKeyword failed")
	}
	runtimeDisplay := instance.GetTriggerKeywordDisplay(ctx, "gh")
	if runtimeDisplay.Icon != runtimeIcon {
		t.Fatalf("runtime icon = %+v, want %+v", runtimeDisplay.Icon, runtimeIcon)
	}
	if runtimeDisplay.Description != "Runtime GitHub" {
		t.Fatalf("runtime description = %q", runtimeDisplay.Description)
	}

	// Empty runtime icon/description falls back to static metadata.
	emptyIcon := common.WoxImage{}
	lifecycle.registerTriggerKeyword(ctx, instance, RegisterTriggerKeywordOption{
		Keyword: "gh",
		Icon:    &emptyIcon,
	}, false)
	fallbackDisplay := instance.GetTriggerKeywordDisplay(ctx, "gh")
	if fallbackDisplay.Icon.ImageType != common.WoxImageTypeAbsolutePath || fallbackDisplay.Icon.ImageData != path.Join(pluginDir, "assets/static-gh.png") {
		t.Fatalf("fallback icon = %+v", fallbackDisplay.Icon)
	}
	if fallbackDisplay.Description != "Static GitHub" {
		t.Fatalf("fallback description = %q", fallbackDisplay.Description)
	}

	// Runtime relative path resolves against target plugin directory.
	lifecycle.registerTriggerKeyword(ctx, instance, RegisterTriggerKeywordOption{
		Keyword: "gh",
		Icon:    &relIcon,
	}, false)
	relDisplay := instance.GetTriggerKeywordDisplay(ctx, "gh")
	if relDisplay.Icon.ImageType != common.WoxImageTypeAbsolutePath || relDisplay.Icon.ImageData != path.Join(pluginDir, "assets/gh.png") {
		t.Fatalf("relative runtime icon = %+v", relDisplay.Icon)
	}

	// Unregister restores static fallback.
	revBeforeUnregister := instance.TriggerMetadataRevision()
	lifecycle.unregisterTriggerKeyword(ctx, instance, "gh")
	if instance.TriggerMetadataRevision() <= revBeforeUnregister {
		t.Fatal("expected TriggerMetadataRevision to increment on unregister")
	}
	afterUnregister := instance.GetTriggerKeywordDisplay(ctx, "gh")
	if afterUnregister.Icon.ImageType != common.WoxImageTypeAbsolutePath || afterUnregister.Icon.ImageData != path.Join(pluginDir, "assets/static-gh.png") {
		t.Fatalf("post-unregister icon = %+v", afterUnregister.Icon)
	}
	if afterUnregister.Description != "Static GitHub" {
		t.Fatalf("post-unregister description = %q", afterUnregister.Description)
	}

	// Re-registering identical display metadata must not bump TriggerMetadataRevision.
	lifecycle.registerTriggerKeyword(ctx, instance, RegisterTriggerKeywordOption{
		Keyword:     "gh",
		Icon:        &runtimeIcon,
		Description: "Runtime GitHub",
	}, false)
	revStable := instance.TriggerMetadataRevision()
	lifecycle.registerTriggerKeyword(ctx, instance, RegisterTriggerKeywordOption{
		Keyword:     "gh",
		Icon:        &runtimeIcon,
		Description: "Runtime GitHub",
	}, false)
	if instance.TriggerMetadataRevision() != revStable {
		t.Fatalf("expected revision to stay %d on identical re-registration, got %d", revStable, instance.TriggerMetadataRevision())
	}
}

func TestGetTriggerKeywordDisplayLocalizesBuiltInQueryVariables(t *testing.T) {
	ctx := context.Background()
	lang := i18n.GetI18nManager()
	previous := lang.GetCurrentLangCode()
	t.Cleanup(func() {
		_ = lang.UpdateLang(context.Background(), previous)
	})

	instance := &Instance{
		Metadata: Metadata{
			Id:              "websearch-i18n",
			TriggerKeywords: []string{"cb"},
			TriggerDescriptions: map[string]common.I18nString{
				"cb": common.I18nString("Lookup " + QueryVariableClipboardText + " and " + QueryVariableSelectedText),
			},
		},
	}

	if err := lang.UpdateLang(ctx, i18n.LangCodeEnUs); err != nil {
		t.Fatalf("UpdateLang(en_US): %v", err)
	}
	enDisplay := instance.GetTriggerKeywordDisplay(ctx, "cb")
	if enDisplay.Description != "Lookup <Clipboard Text> and <Selected Text>" {
		t.Fatalf("en_US description = %q", enDisplay.Description)
	}

	if err := lang.UpdateLang(ctx, i18n.LangCodeZhCn); err != nil {
		t.Fatalf("UpdateLang(zh_CN): %v", err)
	}
	zhDisplay := instance.GetTriggerKeywordDisplay(ctx, "cb")
	if zhDisplay.Description != "Lookup <剪贴板文本> and <选中文本>" {
		t.Fatalf("zh_CN description = %q", zhDisplay.Description)
	}
}
