package launcher

import (
	"context"
	"strings"
	"time"
	"wox/i18n"
)

// reloadTranslations loads the active language table published by core.
func (a *App) reloadTranslations() error {
	ctx, cancel := context.WithTimeout(a.lifecycleCtx, 5*time.Second)
	defer cancel()
	languageChanged, err := a.language.reload(ctx, a.services, a.sessionID)
	if err != nil {
		return err
	}
	if a.helper != nil {
		// Native controls also translate through the process-local manager.
		manager := i18n.GetI18nManager()
		code := i18n.LangCode(a.language.activeCode())
		if languageChanged || code != manager.GetCurrentLangCode() {
			if err := manager.UpdateLang(ctx, code); err != nil {
				return err
			}
		}
	}
	if languageChanged {
		var reload, store bool
		if err := a.runOnUI("invalidate translated plugin catalogs", func() {
			if a.isDestroyed() {
				return
			}
			// Catalog entries contain already translated metadata, unlike ordinary UI labels.
			a.pluginSettings.memoryRevision++
			a.pluginSettings.invalidateCachedPlugins(false)
			a.pluginSettings.invalidateCachedPlugins(true)
			a.pluginSettings.SetPluginsLoaded(false)
			a.pluginSettings.SetPluginsLoading(false)
			a.settingsSearch.SetPlugins(nil)
			a.chat.reloadChatResourceName("mentions")
			reload = a.settingsWindow.open && a.settingsWindow.tab == "plugins"
			store = a.pluginSettings.PluginsStore()
		}); err != nil {
			return err
		}
		if reload {
			if err := a.pluginSettings.reloadPlugins(store, ""); err != nil {
				return err
			}
		}
	}
	return a.runOnUI("invalidate translated windows", func() {
		if !a.isDestroyed() {
			if a.desktopWidgets != nil {
				a.desktopWidgets.SyncLanguage()
			}
			a.invalidateAllWindows()
		}
	})
}

func (a *languageCatalog) translate(value string) string {
	if !strings.HasPrefix(value, "i18n:") {
		return value
	}
	a.translationsMu.RLock()
	translations := a.translations
	a.translationsMu.RUnlock()
	return translateFrom(translations, value)
}

// translateFrom resolves a value against an explicit translation table so deferred builders do not
// read the live catalog.
func translateFrom(translations map[string]string, value string) string {
	if !strings.HasPrefix(value, "i18n:") {
		return value
	}
	key := strings.TrimPrefix(value, "i18n:")
	if translated := translations[key]; translated != "" {
		return translated
	}
	return strings.ReplaceAll(key, "_", " ")
}

// translationSnapshot returns the current table for matching and rendering. Reloads publish a
// new map instead of mutating the old one, so handing out the reference is safe and avoids
// copying the whole language pack on every action panel keystroke.
func (a *languageCatalog) translationSnapshot() map[string]string {
	translations, _ := a.translationSnapshotWithRevision()
	return translations
}

// translationSnapshotWithRevision pairs the immutable table with its cache key.
func (a *languageCatalog) translationSnapshotWithRevision() (map[string]string, uint64) {
	a.translationsMu.RLock()
	defer a.translationsMu.RUnlock()
	return a.translations, a.translationsRevision.Load()
}
