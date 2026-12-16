package decoration

import "testing"

func TestAudienceMatching(t *testing.T) {
	var global Audience
	if !global.IsGlobal() {
		t.Fatal("zero-value Audience should be global")
	}
	if !global.Matches(Context{LangCode: "en_US", Timezone: "America/New_York"}) {
		t.Fatal("global Audience should match any context")
	}

	if AudienceChinese.IsGlobal() {
		t.Fatal("AudienceChinese should not be global")
	}

	cases := []struct {
		name string
		ctx  Context
		want bool
	}{
		{name: "domestic zh_CN + Asia/Shanghai", ctx: Context{LangCode: "zh_CN", Timezone: "Asia/Shanghai"}, want: true},
		{name: "overseas Chinese by language zh-TW", ctx: Context{LangCode: "zh-TW", Timezone: "America/Los_Angeles"}, want: true},
		{name: "English UI in Shanghai", ctx: Context{LangCode: "en_US", Timezone: "Asia/Shanghai"}, want: true},
		{name: "English UI in Windows China Standard Time", ctx: Context{LangCode: "en_US", Timezone: "China Standard Time"}, want: true},
		{name: "case-insensitive timezone", ctx: Context{LangCode: "en_US", Timezone: "asia/taipei"}, want: true},
		{name: "similar language prefix zhx must not match zh", ctx: Context{LangCode: "zhx", Timezone: "America/New_York"}, want: false},
		{name: "Perth UTC+8 non-Chinese user excluded", ctx: Context{LangCode: "en_US", Timezone: "Australia/Perth"}, want: false},
		{name: "US English user excluded", ctx: Context{LangCode: "en_US", Timezone: "America/New_York"}, want: false},
	}
	for _, tc := range cases {
		if got := AudienceChinese.Matches(tc.ctx); got != tc.want {
			t.Errorf("%s: AudienceChinese.Matches(%+v) = %v, want %v", tc.name, tc.ctx, got, tc.want)
		}
	}

	if !AudienceLunarNewYear.Matches(Context{LangCode: "en_US", Timezone: "Asia/Seoul"}) {
		t.Fatal("AudienceLunarNewYear should match Asia/Seoul")
	}
	if !AudienceJapan.Matches(Context{LangCode: "ja_JP", Timezone: "UTC"}) {
		t.Fatal("AudienceJapan should match ja_JP")
	}
	if !AudienceKorea.Matches(Context{LangCode: "en_US", Timezone: "Korea Standard Time"}) {
		t.Fatal("AudienceKorea should match Korea Standard Time")
	}

	custom := Audience{
		Match: func(ctx Context) bool { return ctx.Timezone == "Pacific/Auckland" },
	}
	if custom.IsGlobal() {
		t.Fatal("custom predicate Audience should not be global")
	}
	if !custom.Matches(Context{Timezone: "Pacific/Auckland"}) || custom.Matches(Context{Timezone: "UTC"}) {
		t.Fatal("custom predicate Audience did not match expected timezone")
	}
}

func TestTimezoneNormalizationAndLocalTimezone(t *testing.T) {
	if got := extractZoneinfoName("/var/db/timezone/zoneinfo/Asia/Shanghai"); got != "Asia/Shanghai" {
		t.Fatalf("extractZoneinfoName = %q", got)
	}
	if got := extractZoneinfoName("/usr/share/zoneinfo/America/Los_Angeles"); got != "America/Los_Angeles" {
		t.Fatalf("extractZoneinfoName = %q", got)
	}
	if got := normalizeTZEnv(":/usr/share/zoneinfo/Asia/Tokyo"); got != "Asia/Tokyo" {
		t.Fatalf("normalizeTZEnv = %q", got)
	}
	if got := normalizeTZEnv("Asia/Singapore"); got != "Asia/Singapore" {
		t.Fatalf("normalizeTZEnv = %q", got)
	}

	t.Setenv("TZ", "Asia/Tokyo")
	if got := LocalTimezone(); got != "Asia/Tokyo" {
		t.Fatalf("LocalTimezone with TZ env = %q, want Asia/Tokyo", got)
	}
}
