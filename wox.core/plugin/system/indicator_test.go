package system

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"wox/common"
	"wox/i18n"
	"wox/plugin"
	"wox/util/fuzzymatch"
)

func TestReleasePreparedSearchTextClearsIndicatorIndex(t *testing.T) {
	plugin := &IndicatorPlugin{
		searchIndex:    []indicatorSearchEntry{{pluginName: "Selection"}},
		searchIndexKey: "en",
	}
	plugin.ReleasePreparedSearchText()
	if plugin.searchIndex != nil || plugin.searchIndexKey != "" {
		t.Fatalf("released index = %d entries key %q, want empty", len(plugin.searchIndex), plugin.searchIndexKey)
	}
}

func TestIndicatorDescriptionMatchWithDecomposedAccents(t *testing.T) {
	description := fuzzymatch.PrepareText("Otevřít Česká pošta")
	for _, query := range []string{"Česká", "C\u030Ceska\u0301"} {
		pattern := fuzzymatch.PreparePattern(query)
		match := fuzzymatch.FuzzyMatchPrepared(description, pattern, false)
		if !strongIndicatorDescriptionMatch(match, pattern).IsMatch {
			t.Errorf("contiguous description match for %q rejected with score %d", query, match.Score)
		}
	}
}

func TestIndicatorDescriptionMatchRejectsScatteredCharacters(t *testing.T) {
	pattern := fuzzymatch.PreparePattern("confetti")
	scattered := fuzzymatch.FuzzyMatchPrepared(fuzzymatch.PrepareText("Actions and previews for selected text or files"), pattern, false)
	if !scattered.IsMatch {
		t.Fatal("test fixture no longer exercises a fuzzy match")
	}
	if strongIndicatorDescriptionMatch(scattered, pattern).IsMatch {
		t.Fatalf("scattered description match unexpectedly passed with score %d", scattered.Score)
	}

	strong := fuzzymatch.FuzzyMatchPrepared(fuzzymatch.PrepareText("Launch confetti effects"), pattern, false)
	if !strongIndicatorDescriptionMatch(strong, pattern).IsMatch {
		t.Fatalf("contiguous description match unexpectedly failed with score %d", strong.Score)
	}

	exactSubtitle := "Activate the Selection plugin"
	entry := indicatorSearchEntry{
		preparedPluginName:     fuzzymatch.PrepareText("Selection"),
		preparedDescription:    fuzzymatch.PrepareText("Actions and previews for selected text or files"),
		preparedResultSubtitle: fuzzymatch.PrepareText(exactSubtitle),
	}
	matched, score := matchIndicatorPluginText(entry, fuzzymatch.PreparePattern(exactSubtitle), false)
	if !matched {
		t.Fatalf("exact result subtitle unexpectedly failed with score %d", score)
	}
	matched, score = matchIndicatorPluginText(entry, pattern, false)
	if matched {
		t.Fatalf("scattered plugin text unexpectedly passed with score %d", score)
	}
}

func TestLimitIndicatorQueryResultsKeepsHighestScoresStable(t *testing.T) {
	results := []plugin.QueryResult{{Title: "first", Score: 100}, {Title: "second", Score: 100}}
	for score := int64(31); score >= 0; score-- {
		results = append(results, plugin.QueryResult{Title: fmt.Sprintf("score-%d", score), Score: score})
	}

	limited := limitIndicatorQueryResults(results)
	if len(limited) != indicatorQueryResultLimit {
		t.Fatalf("result count = %d, want %d", len(limited), indicatorQueryResultLimit)
	}
	if limited[0].Title != "first" || limited[1].Title != "second" || limited[len(limited)-1].Score != 4 {
		t.Fatalf("limited results did not preserve the highest scores and stable ties: %#v", limited)
	}
}

func TestIndicatorTriggerMetadataIndexKeyAndMatching(t *testing.T) {
	ctx := context.Background()
	ws := &plugin.Instance{
		Metadata: plugin.Metadata{
			Id:              "websearch-test",
			Name:            "Web Search",
			TriggerKeywords: []string{"g", "gh", "gl"},
			TriggerIcons: map[string]string{
				"g":  "emoji:🔍",
				"gh": "emoji:🐙",
				"gl": "emoji:🦊",
			},
			TriggerDescriptions: map[string]common.I18nString{
				"g":  "Search Google for <query>",
				"gh": "Search GitHub for <query>",
				"gl": "Search GitLab for <query>",
			},
		},
	}
	aliasPlugin := &plugin.Instance{
		Metadata: plugin.Metadata{
			Id:              "clipboard-test",
			Name:            "Clipboard",
			TriggerKeywords: []string{"cb", "clipboard"},
		},
	}

	largeIcon := strings.Repeat("A", 1024)
	ws.Metadata.TriggerIcons["gh"] = "base64:" + largeIcon
	key := buildIndicatorSearchIndexKey([]*plugin.Instance{ws})
	if strings.Contains(key, largeIcon) {
		t.Fatalf("index key must not embed full icon payload (len=%d)", len(key))
	}

	lang := i18n.GetI18nManager()
	previous := lang.GetCurrentLangCode()
	t.Cleanup(func() { _ = lang.UpdateLang(context.Background(), previous) })
	_ = lang.UpdateLang(ctx, i18n.LangCodeEnUs)
	keyEn := buildIndicatorSearchIndexKey([]*plugin.Instance{ws})
	_ = lang.UpdateLang(ctx, i18n.LangCodeZhCn)
	keyZh := buildIndicatorSearchIndexKey([]*plugin.Instance{ws})
	if keyEn == keyZh {
		t.Fatal("expected index key to change when language changes")
	}

	indicator := &IndicatorPlugin{}
	entries := indicator.getSearchIndex(ctx, []*plugin.Instance{ws, aliasPlugin})
	if len(entries) != 2 {
		t.Fatalf("entries = %d, want 2", len(entries))
	}

	// Distinct triggers with custom display each match independently.
	distinct, plain := matchIndicatorTriggers(entries[0], fuzzymatch.PreparePattern("g"), false)
	if plain != nil {
		t.Fatalf("expected no plain trigger match, got %+v", plain)
	}
	if len(distinct) != 3 {
		t.Fatalf("distinct matches for 'g' = %d, want 3", len(distinct))
	}

	// Searching by description matches only the matching distinct trigger.
	distinctDesc, _ := matchIndicatorTriggers(entries[0], fuzzymatch.PreparePattern("github"), false)
	if len(distinctDesc) != 1 || distinctDesc[0].candidate.text != "gh" {
		t.Fatalf("distinct matches for 'github' = %+v, want [gh]", distinctDesc)
	}

	// Plain alias triggers without custom display collapse to the single best match.
	distinctAlias, plainAlias := matchIndicatorTriggers(entries[1], fuzzymatch.PreparePattern("cb"), false)
	if len(distinctAlias) != 0 || plainAlias == nil || plainAlias.candidate.text != "cb" {
		t.Fatalf("alias matches for 'cb' = distinct:%v plain:%v", distinctAlias, plainAlias)
	}
	distinctClip, plainClip := matchIndicatorTriggers(entries[1], fuzzymatch.PreparePattern("c"), false)
	if len(distinctClip) != 0 || plainClip == nil {
		t.Fatalf("alias matches for 'c' = distinct:%v plain:%+v, want single plain match", distinctClip, plainClip)
	}

	// Commands prefix selects whichever trigger scored highest, not unconditionally the plain trigger.
	mixed := &plugin.Instance{
		Metadata: plugin.Metadata{
			Id:              "mixed-test",
			Name:            "Mixed",
			TriggerKeywords: []string{"google", "g"},
			TriggerIcons:    map[string]string{"g": "emoji:🔍"},
		},
	}
	mixedEntries := indicator.getSearchIndex(ctx, []*plugin.Instance{mixed})
	mixedDistinct, mixedPlain := matchIndicatorTriggers(mixedEntries[0], fuzzymatch.PreparePattern("g"), false)
	cmdTrigger := selectIndicatorCommandTrigger(mixedDistinct, mixedPlain, mixedEntries[0].primaryTriggerCandidate, 10)
	if cmdTrigger.candidate.text != "g" {
		t.Fatalf("command trigger for exact 'g' = %q, want 'g' (plain was %+v, distinct was %+v)", cmdTrigger.candidate.text, mixedPlain, mixedDistinct)
	}
}
