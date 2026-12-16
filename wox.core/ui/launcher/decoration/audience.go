package decoration

import "strings"

// Context describes the viewer's Wox UI language and system timezone identifier.
type Context struct {
	LangCode string
	Timezone string
}

// Audience declares who should see a holiday decoration.
// The zero value matches every user globally. When any field is set, matching
// uses OR semantics across Languages, Timezones, and Match.
type Audience struct {
	Languages []string
	Timezones []string
	Match     func(Context) bool
}

var (
	// AudienceChinese matches Simplified/Traditional Chinese UI users and Greater China / Singapore / Malaysia timezones.
	AudienceChinese = Audience{
		Languages: []string{"zh"},
		Timezones: []string{
			"Asia/Shanghai",
			"Asia/Chongqing",
			"Asia/Harbin",
			"Asia/Urumqi",
			"Asia/Hong_Kong",
			"Asia/Macau",
			"Asia/Taipei",
			"Asia/Singapore",
			"Asia/Kuala_Lumpur",
			"China Standard Time",
			"Taipei Standard Time",
			"Singapore Standard Time",
		},
	}

	// AudienceLunarNewYear extends AudienceChinese to East/Southeast Asian cultures celebrating Lunar New Year.
	AudienceLunarNewYear = Audience{
		Languages: []string{"zh", "ko", "vi"},
		Timezones: append(append([]string(nil), AudienceChinese.Timezones...),
			"Asia/Seoul",
			"Asia/Ho_Chi_Minh",
			"Asia/Saigon",
			"Korea Standard Time",
			"SE Asia Standard Time",
		),
	}

	// AudienceJapan matches Japanese UI users and Japan Standard Time.
	AudienceJapan = Audience{
		Languages: []string{"ja"},
		Timezones: []string{"Asia/Tokyo", "Tokyo Standard Time"},
	}

	// AudienceKorea matches Korean UI users and Korea Standard Time.
	AudienceKorea = Audience{
		Languages: []string{"ko"},
		Timezones: []string{"Asia/Seoul", "Korea Standard Time"},
	}
)

// IsGlobal reports whether the audience imposes no regional or custom restrictions.
func (a Audience) IsGlobal() bool {
	return len(a.Languages) == 0 && len(a.Timezones) == 0 && a.Match == nil
}

// Matches reports whether ctx is eligible for this audience.
func (a Audience) Matches(ctx Context) bool {
	if a.IsGlobal() {
		return true
	}
	for _, lang := range a.Languages {
		if languageMatches(ctx.LangCode, lang) {
			return true
		}
	}
	for _, tz := range a.Timezones {
		if timezoneMatches(ctx.Timezone, tz) {
			return true
		}
	}
	if a.Match != nil && a.Match(ctx) {
		return true
	}
	return false
}

func languageMatches(actual, pattern string) bool {
	actual = normalizeLangCode(actual)
	pattern = normalizeLangCode(pattern)
	if actual == "" || pattern == "" {
		return false
	}
	return actual == pattern || strings.HasPrefix(actual, pattern+"_")
}

func normalizeLangCode(code string) string {
	code = strings.TrimSpace(code)
	code = strings.ReplaceAll(code, "-", "_")
	return strings.ToLower(code)
}

func timezoneMatches(actual, pattern string) bool {
	actual = strings.TrimSpace(actual)
	pattern = strings.TrimSpace(pattern)
	if actual == "" || pattern == "" {
		return false
	}
	return strings.EqualFold(actual, pattern)
}

func normalizeTZEnv(raw string) string {
	tz := strings.TrimSpace(raw)
	if tz == "" {
		return ""
	}
	tz = strings.TrimPrefix(tz, ":")
	if extracted := extractZoneinfoName(tz); extracted != "" {
		return extracted
	}
	return tz
}

func extractZoneinfoName(path string) string {
	const marker = "zoneinfo/"
	idx := strings.Index(path, marker)
	if idx < 0 {
		return ""
	}
	name := strings.TrimSpace(path[idx+len(marker):])
	if name == "" {
		return ""
	}
	return name
}
