package idle

import (
	"cmp"
	"fmt"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	woxui "wox/ui/runtime"
)

// SourceKind is a presentation category. The call site remains available
// when a new feature does not yet have its own category.
type SourceKind string

const (
	Theme      SourceKind = "theme"
	Caret      SourceKind = "caret"
	Results    SourceKind = "results"
	Glance     SourceKind = "glance"
	Widgets    SourceKind = "widgets"
	Decoration SourceKind = "decoration"
	Other      SourceKind = "other"
)

type Source struct {
	Kind                SourceKind `json:"kind"`
	Site                string     `json:"site"`
	Count               int        `json:"count"`
	SingleRequestFrames int        `json:"singleRequestFrames"`
	MeanRasterPercent   float64    `json:"meanRasterPercent"`
}

type Surface struct {
	Requests          int      `json:"requests"`
	Sources           []Source `json:"sources"`
	Frames            int      `json:"frames"`
	WithoutRequest    int      `json:"withoutRequest"`
	Layouts           int      `json:"layouts"`
	Submissions       int      `json:"submissions"`
	FullRedraws       int      `json:"fullRedraws"`
	HostFrames        int      `json:"hostFrames"`
	MeanHostPercent   float64  `json:"meanHostPercent"`
	MeanRasterPercent float64  `json:"meanRasterPercent"`
	MaxRasterPercent  float64  `json:"maxRasterPercent"`
}

// Requests are counted before coalescing. Areas are averaged per completed
// host frame or submitted raster, including zero-area compositor frames.
func summarize(t woxui.RepaintTrace) Surface {
	s := Surface{Requests: t.Requests, Sources: make([]Source, 0, len(t.Sources)), Frames: t.Frames, WithoutRequest: t.UnrequestedFrames, Layouts: t.Layouts, Submissions: t.Submissions,
		FullRedraws: t.FullRedraws, HostFrames: t.HostFrames, MaxRasterPercent: 100 * t.MaxRasterArea}
	if t.HostFrames > 0 {
		s.MeanHostPercent = 100 * t.RequestedArea / float64(t.HostFrames)
	}
	if t.Submissions > 0 {
		s.MeanRasterPercent = 100 * t.RasterArea / float64(t.Submissions)
	}
	sites := make(map[string]int)
	for _, item := range t.Sources {
		source := requestSource(item.Callers[:])
		index, ok := sites[source.Site]
		if !ok {
			index = len(s.Sources)
			sites[source.Site] = index
			s.Sources = append(s.Sources, source)
		}
		entry := &s.Sources[index]
		entry.Count += item.Count
		total := entry.MeanRasterPercent*float64(entry.SingleRequestFrames) + 100*item.RasterArea
		entry.SingleRequestFrames += item.Submissions
		if entry.SingleRequestFrames > 0 {
			entry.MeanRasterPercent = total / float64(entry.SingleRequestFrames)
		}
	}
	if t.OtherRequests > 0 {
		s.Sources = append(s.Sources, Source{Kind: Other, Count: t.OtherRequests})
	}
	slices.SortFunc(s.Sources, func(a, b Source) int {
		if a.Count != b.Count {
			return cmp.Compare(b.Count, a.Count)
		}
		return cmp.Compare(a.Site, b.Site)
	})
	return s
}

// Skip forwarding helpers so a caret blink and a result update do not both
// appear as Host.invalidateRect. Only Wox code locations leave the process.
func requestSource(pcs []uintptr) Source {
	if i := slices.Index(pcs, uintptr(0)); i >= 0 {
		pcs = pcs[:i]
	}
	frames := runtime.CallersFrames(pcs)
	for {
		f, more := frames.Next()
		file := filepath.Base(f.File)
		fn := f.Function
		if strings.HasPrefix(fn, "wox/") && !strings.HasPrefix(fn, "wox/ui/runtime/") {
			kind := Other
			switch {
			case strings.Contains(fn, ".invalidateCaret"), strings.Contains(fn, ".blinkCaret"):
				kind = Caret
			case strings.HasSuffix(fn, ".invalidateRect"), strings.HasSuffix(fn, ".invalidate"), strings.HasSuffix(fn, ".InvalidateBoundary"), strings.HasSuffix(fn, ".invalidateLauncherBoundary"), strings.HasSuffix(fn, ".InvalidateKey"):
				if more {
					continue
				}
			case file == "theme_motion.go", file == "theme_sequence.go":
				kind = Theme
			case file == "holiday_decoration.go", file == "theme_outer.go":
				kind = Decoration
			case strings.HasPrefix(file, "glance"):
				kind = Glance
			case strings.Contains(fn, ".applyResults"), strings.Contains(fn, ".invalidateResultChanges"), strings.HasPrefix(file, "result"):
				kind = Results
			case strings.HasPrefix(fn, "wox/ui/widget/"), strings.HasPrefix(fn, "wox/ui/widget."):
				kind = Widgets
			}
			return Source{Kind: kind, Site: fmt.Sprintf("%s:%d", file, f.Line)}
		}
		if !more {
			return Source{Kind: Other}
		}
	}
}
