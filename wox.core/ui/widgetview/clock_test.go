package widgetview

import (
	"context"
	"testing"
	"time"

	"wox/i18n"

	"github.com/stretchr/testify/require"
)

func TestWidgetUpdateAgeEnglish(t *testing.T) {
	langs := i18n.GetI18nManager()
	previous := langs.GetCurrentLangCode()
	require.NoError(t, langs.UpdateLang(t.Context(), i18n.LangCodeEnUs))
	t.Cleanup(func() { require.NoError(t, langs.UpdateLang(context.Background(), previous)) })
	updated := time.Date(2026, 6, 12, 9, 5, 30, 0, time.Local)
	for _, tc := range []struct {
		age             time.Duration
		label, relative string
	}{
		{59 * time.Second, "now", "just now"},
		{time.Minute, "1 min", "1 minute ago"},
		{7 * time.Minute, "7 min", "7 minutes ago"},
		{time.Hour, "1 hr", "1 hour ago"},
		{2 * time.Hour, "2 hr", "2 hours ago"},
		{24 * time.Hour, "1 d", "1 day ago"},
		{72 * time.Hour, "3 d", "3 days ago"},
	} {
		label, hint := widgetUpdateAge(tc.age, updated.UnixMilli())
		require.Equal(t, tc.label, label)
		require.Equal(t, "Last updated "+tc.relative+" (2026-06-12 09:05:30)", hint)
	}
}
