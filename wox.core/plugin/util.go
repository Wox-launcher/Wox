package plugin

import (
	"context"
	"wox/setting"
	"wox/util/fuzzymatch"
)

func IsStringMatch(ctx context.Context, term string, subTerm string) bool {
	IsStringMatchScore, _ := IsStringMatchScore(ctx, term, subTerm)
	return IsStringMatchScore
}

func IsStringMatchScore(ctx context.Context, term string, subTerm string) (bool, int64) {
	woxSetting := setting.GetSettingManager().GetWoxSetting(ctx)
	result := fuzzymatch.FuzzyMatch(term, subTerm, woxSetting.UsePinYin.Get())
	return result.IsMatch, result.Score
}

func IsStringMatchScoreNoPinYin(ctx context.Context, term string, subTerm string) (bool, int64) {
	result := fuzzymatch.FuzzyMatch(term, subTerm, false)
	return result.IsMatch, result.Score
}

func IsStringMatchNoPinYin(ctx context.Context, term string, subTerm string) bool {
	result := fuzzymatch.FuzzyMatch(term, subTerm, false)
	return result.IsMatch
}

// MatchStrings scores candidates in input order with the launcher's configured pinyin behavior.
type MatchStringsOption struct {
	Query      string
	Candidates []string
}
type StringMatch struct {
	Matched bool
	Score   int64
}
type MatchStringsResult struct{ Matches []StringMatch }

func (a *APIImpl) MatchStrings(ctx context.Context, option MatchStringsOption) MatchStringsResult {
	pinyin := setting.GetSettingManager().GetWoxSetting(ctx).UsePinYin.Get()
	matches := make([]StringMatch, len(option.Candidates))
	for i, text := range option.Candidates {
		match := fuzzymatch.FuzzyMatch(text, option.Query, pinyin)
		matches[i] = StringMatch{Matched: match.IsMatch, Score: match.Score}
	}
	return MatchStringsResult{Matches: matches}
}
