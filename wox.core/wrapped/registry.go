package wrapped

import (
	"sort"
	"time"
	"wox/util"
)

var editions = util.NewHashMap[int, EditionMeta]()

func init() {
	RegisterEdition(EditionMeta{
		Year:            2026,
		CommandID:       "wrapped_2026",
		TitleI18nKey:    "i18n:plugin_sys_wrapped_2026",
		SubTitleI18nKey: "i18n:plugin_sys_wrapped_2026_subtitle",
		Aliases: []string{
			"2026",
			"wrapped",
			"almanac",
			"year in review",
			"年度总结",
			"年度回顾",
			"年终总结",
		},
		AvailableFrom:  CalendarDate{Year: 2026, Month: time.December, Day: 15},
		AvailableUntil: CalendarDate{Year: 2027, Month: time.January, Day: 15},
	})
}

// RegisterEdition registers or replaces metadata for a yearly Wrapped edition.
func RegisterEdition(meta EditionMeta) {
	editions.Store(meta.Year, meta)
}

// GetEdition returns metadata for year if registered.
func GetEdition(year int) (EditionMeta, bool) {
	return editions.Load(year)
}

// RegisteredEditions returns all registered editions sorted by year descending.
func RegisteredEditions() []EditionMeta {
	out := make([]EditionMeta, 0, editions.Len())
	editions.Range(func(_ int, meta EditionMeta) bool {
		out = append(out, meta)
		return true
	})
	sort.Slice(out, func(i, j int) bool {
		return out[i].Year > out[j].Year
	})
	return out
}
