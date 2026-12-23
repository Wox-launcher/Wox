package widget

import (
	"maps"
	"math"
	"slices"
)

// MaxDesktopCards bounds the number of independent pinned desktop widget windows.
const MaxDesktopCards = 20

// DesktopSizePreset selects one of the fixed logical dimensions supported by desktop widgets.
type DesktopSizePreset string

const (
	DesktopSizeSmall          DesktopSizePreset = "small"
	DesktopSizeMedium         DesktopSizePreset = "medium"
	DesktopSizeLarge          DesktopSizePreset = "large"
	DesktopSizeExtraLargeTall DesktopSizePreset = "xlarge_tall"
)

func (p DesktopSizePreset) Valid() bool {
	switch p {
	case "", DesktopSizeSmall, DesktopSizeMedium, DesktopSizeLarge, DesktopSizeExtraLargeTall:
		return true
	}
	return false
}

// Normalized resolves an empty or unknown preset to the default Small card size.
func (p DesktopSizePreset) Normalized() DesktopSizePreset {
	switch p {
	case DesktopSizeSmall, DesktopSizeMedium, DesktopSizeLarge, DesktopSizeExtraLargeTall:
		return p
	default:
		return DesktopSizeSmall
	}
}

// Dimensions returns the unscaled logical width and height for this preset.
func (p DesktopSizePreset) Dimensions() (width, height float64) {
	switch p.Normalized() {
	case DesktopSizeSmall:
		return 240, 120
	case DesktopSizeLarge:
		return 360, 340
	case DesktopSizeExtraLargeTall:
		// Matches Medium + SnapGap (12) + Large so tall cards align flush with stacked pairs.
		return 360, 532
	default:
		return 360, 180
	}
}

// DesktopLayer controls whether a pinned widget stays on the desktop layer or floats above ordinary apps.
type DesktopLayer string

const (
	DesktopLayerDesktop DesktopLayer = "desktop"
	DesktopLayerTopmost DesktopLayer = "topmost"
)

func (l DesktopLayer) Valid() bool {
	switch l {
	case "", DesktopLayerDesktop, DesktopLayerTopmost:
		return true
	}
	return false
}

// Normalized resolves an empty or unknown layer to the default desktop wallpaper layer.
func (l DesktopLayer) Normalized() DesktopLayer {
	if l == DesktopLayerTopmost {
		return DesktopLayerTopmost
	}
	return DesktopLayerDesktop
}

// DesktopPosition records a desktop widget's saved top-left origin in logical desktop coordinates.
type DesktopPosition struct {
	X         float64 `json:"X"`
	Y         float64 `json:"Y"`
	DisplayID string  `json:"DisplayID,omitempty"`
}

// DesktopInstance stores one independent pinned desktop widget window and its last successful snapshot.
type DesktopInstance struct {
	Instance
	Position    *DesktopPosition  `json:",omitempty"`
	SizePreset  DesktopSizePreset `json:",omitempty"`
	Layer       DesktopLayer      `json:",omitempty"`
	Locked      bool              `json:",omitempty"`
	AutoRefresh bool              `json:"AutoRefresh"`
}

// DesktopLayout stores the device-local collection of pinned desktop widgets.
type DesktopLayout struct {
	Enabled   bool              `json:"Enabled"`
	Instances []DesktopInstance `json:"Instances"`
}

func (l DesktopLayout) Index(id string) int {
	return slices.IndexFunc(l.Instances, func(c DesktopInstance) bool { return c.Id == id })
}

func (l *DesktopLayout) Remove(index int) {
	if index >= 0 && index < len(l.Instances) {
		l.Instances = slices.Delete(l.Instances, index, index+1)
	}
}

// DesktopVirtualWidth maps a desktop widget's logical width to the plugin SDK's 3..12 column scale.
func DesktopVirtualWidth(logicalWidth float64) int {
	if math.IsNaN(logicalWidth) || math.IsInf(logicalWidth, 0) || logicalWidth <= 0 {
		return MinWidth
	}
	cols := int(math.Round(logicalWidth / 65))
	return min(RowColumns, max(MinWidth, cols))
}

// CloneForDesktop builds a fresh desktop widget instance from a homepage or desktop source instance.
// It always assigns a new ID, deep-copies settings, clears the cached snapshot, and normalizes
// on-open auto-paging off since desktop widgets remain open continuously.
func CloneForDesktop(src Instance, newID string, autoRefresh bool) DesktopInstance {
	w, _ := DesktopSizeSmall.Dimensions()
	autoPage := src.AutoPage
	if autoPage == AutoPageOnOpen || !autoPage.Valid() {
		autoPage = AutoPageOff
	}
	return DesktopInstance{
		Instance: Instance{
			Id:       newID,
			PluginId: src.PluginId,
			WidgetId: src.WidgetId,
			Width:    DesktopVirtualWidth(w),
			Settings: maps.Clone(src.Settings),
			AutoPage: autoPage,
		},
		SizePreset:  DesktopSizeSmall,
		Layer:       DesktopLayerDesktop,
		AutoRefresh: autoRefresh,
	}
}
