package launcher

import (
	"context"
	"testing"
	"time"

	"wox/common"
	"wox/setting"
	"wox/ui/contract"
	woxui "wox/ui/runtime"
)

func TestMediaIndicatorFollowsGlobalSearchWhileTyping(t *testing.T) {
	a := newQuerySelectionTestApp(t)
	a.setLauncherVisible(true)
	a.setQuery(newInputQuery(""))
	a.mediaIndicator.playing = true
	a.querySession.editor.HandleTextInput(woxui.TextInputEvent{Kind: woxui.TextInputCompose, Text: "pin"})
	for _, text := range []string{"", "a", "as", "asdfdflkjasdfi"} {
		if text != "" {
			a.applyQueryTextChangeLocked(text)
		}
		a.syncMediaIndicator()
		if !a.mediaIndicator.playing {
			t.Fatalf("typing %q cleared playback before classification", text)
		}
	}
	a.querySession.queryContextKnown = true
	a.querySession.queryContext = queryContext{IsGlobalQuery: true}
	if !a.mediaIndicatorEligible() {
		t.Fatal("confirmed global search hid the shortcut")
	}
	a.querySession.queryLoading = true
	if a.snapshot().mediaIndicatorVisible {
		t.Fatal("loading should temporarily replace the shortcut alongside Glance")
	}
	a.querySession.queryLoading = false
	if !a.snapshot().mediaIndicatorVisible {
		t.Fatal("completing the global query should restore the playing indicator")
	}
	a.applyQueryTextChangeLocked("media ")
	a.querySession.queryContextKnown = true
	a.querySession.queryContext = queryContext{PluginID: common.MediaPlayerPluginID}
	a.syncMediaIndicator()
	if a.mediaIndicator.playing || a.mediaIndicatorEligible() {
		t.Fatal("entering the plugin should clear the shortcut")
	}
	a.applyQueryTextChangeLocked("media p")
	if a.mediaIndicatorEligible() {
		t.Fatal("typing within the plugin should keep the shortcut hidden")
	}
	a.applyQueryTextChangeLocked("")
	if !a.mediaIndicatorEligible() {
		t.Fatal("clearing the query should restore eligibility")
	}
}

func TestMediaIndicatorRequiresVisibleGlobalQueryBox(t *testing.T) {
	for name, change := range map[string]func(*App){
		"hidden":           func(a *App) { a.setLauncherVisible(false) },
		"hidden query box": func(a *App) { a.show.HideQueryBox = true },
		"selection":        func(a *App) { a.querySession.query.QueryType = "selection" },
		"scope": func(a *App) {
			a.querySession.query.QueryScope.Plugins = []queryScopePlugin{{PluginID: common.MediaPlayerPluginID}}
		},
		"plugin layout": func(a *App) { a.resultList.layout.Icon.ImageData = "plugin" },
	} {
		t.Run(name, func(t *testing.T) {
			a := newQuerySelectionTestApp(t)
			a.setLauncherVisible(true)
			a.setQuery(newInputQuery(""))
			change(a)
			if a.mediaIndicatorEligible() {
				t.Fatal("unexpected playback shortcut")
			}
		})
	}
}

type playingMediaService struct{ contract.Services }

func (playingMediaService) MediaPlaybackIndicator(context.Context) (string, bool) {
	return "music", true
}

// A completed lookup may still be queued on the UI thread when the launcher is reopened.
func TestMediaIndicatorDropsLookupFromPreviousVisibility(t *testing.T) {
	app := newQuerySelectionTestApp(t)
	app.setQuery(newInputQuery(""))
	app.setLauncherVisible(true)
	app.services = playingMediaService{}
	queued := make(chan func(), 1)
	app.uiCall = func(update func()) error { queued <- update; return nil }
	nextUpdate := func() func() {
		t.Helper()
		select {
		case update := <-queued:
			return update
		case <-time.After(2 * time.Second):
			t.Fatal("no playback update")
			return nil
		}
	}
	app.syncMediaIndicator()
	old := nextUpdate()
	app.setLauncherVisible(false)
	app.setLauncherVisible(true)
	app.syncMediaIndicator()
	defer app.stopMediaIndicator()
	old()
	if app.mediaIndicator.playing {
		t.Fatal("old lookup restored the hidden indicator")
	}
	nextUpdate()()
	if !app.mediaIndicator.playing || app.mediaIndicator.keyword != "music" {
		t.Fatal("new lookup did not restore the playback shortcut")
	}
}

func TestMediaIndicatorOpensConfiguredPlayer(t *testing.T) {
	for _, keyword := range []string{"media", "now", ""} {
		recorder := &sendQueryRecorderServices{}
		app := newSendQueryTestApp(recorder, newInputQuery("asdfdflkjasdfi"), showAppParams{StartPage: setting.StartPageHomepage})
		app.setLauncherVisible(true)
		app.querySession.queryContextKnown = true
		app.querySession.queryContext = queryContext{IsGlobalQuery: true}
		app.mediaIndicator.playing = true
		app.mediaIndicator.keyword = keyword
		app.openPlayingMedia()
		query := recorder.startedQuery
		if keyword == "" {
			if len(query.QueryScope.Plugins) != 1 || query.QueryScope.Plugins[0].PluginID != common.MediaPlayerPluginID {
				t.Fatalf("missing media scope: %+v", query)
			}
		} else if query.QueryText != keyword+" " {
			t.Fatalf("query = %q for trigger %q", query.QueryText, keyword)
		}
		if app.mediaIndicatorEligible() {
			t.Fatal("shortcut still eligible inside the player")
		}
		app.querySession.resetQueryLoadingLocked()
	}
}
