package contract

import "context"

// SettingsLookupServices reads live plugin state that only exists in the parent.
type SettingsLookupServices interface {
	IndexedVolumes() []string
	InstalledPluginTools(context.Context, string) []PluginContribution
	PluginDisplayName(context.Context, string) string
}

// SettingsProcessServices is the allowlist for Settings and Onboarding. Launcher registration and query execution stay local.
type SettingsProcessServices interface {
	SettingsServices
	PluginProcessSettingsServices
	LanguagePackServices
	AICommandTemplateServices
	InteractionServices
	QueryShortcutServices
	PluginQueryHotkeyServices
	QueryHotkeySuggestionServices
	SettingsLookupServices
	DeveloperAPIToken() string
	SnippetMigrationImportServices
	SettingViewChanged(context.Context, string, bool) error
	OnboardingViewChanged(context.Context, string, bool) error
}
