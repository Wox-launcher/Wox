package common

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/tidwall/gjson"
)

const (
	ThemeViewMaxBytes     = 4 << 20
	ThemeViewMaxNodes     = 5000
	ThemeViewMaxParticles = 256
	ThemeImageCacheBytes  = 64 << 20
)

// ThemeViewLayers belongs to one surface. Only the application can own a top accessory.
type ThemeViewLayers struct {
	Background    *ThemeViewLayer     `json:",omitempty"`
	Foreground    *ThemeViewLayer     `json:",omitempty"`
	TopDecoration *ThemeTopDecoration `json:",omitempty"`
}

type ThemeTopDecoration struct {
	ThemeViewLayer
	Height int
}

type ThemeViewLayer struct {
	// A positive value fits a query or toolbar layer into the unused
	// span between its contents, measured in logical units.
	MinFreeWidth int `json:",omitempty"`
	// PreferCenter keeps a MinFreeWidth-wide canvas at the surface center
	// and shifts it only far enough to clear the controls.
	PreferCenter bool               `json:",omitempty"`
	View         json.RawMessage    `json:",omitempty"`
	States       *ThemeViewStates   `json:",omitempty"`
	Triggers     *ThemeViewTriggers `json:",omitempty"`
}

type ThemeViewStates struct {
	Idle      *ThemeViewState `json:",omitempty"`
	Searching *ThemeViewState `json:",omitempty"`
	Inactive  *ThemeViewState `json:",omitempty"`
}

type ThemeViewState struct {
	Opacity      *float32 `json:",omitempty"`
	Paused       bool     `json:",omitempty"`
	TransitionMs int      `json:",omitempty"`
}

type ThemeViewTriggers struct {
	OnShow     json.RawMessage     `json:",omitempty"`
	OnClear    json.RawMessage     `json:",omitempty"`
	OnInterval []ThemeViewInterval `json:",omitempty"`
}

// ThemeViewInterval schedules a finite tree independently of query transitions.
type ThemeViewInterval struct {
	MinIntervalMs  int
	MaxIntervalMs  int
	RandomPosition *ThemeViewPosition `json:",omitempty"`
	View           json.RawMessage
}

// ThemeViewPosition describes a fixed-size canvas in surface-local logical
// units. CenterGap excludes a vertical strip centered on the surface.
type ThemeViewPosition struct {
	Width       int
	Height      int
	Left        int  `json:",omitempty"`
	Right       int  `json:",omitempty"`
	Top         int  `json:",omitempty"`
	Bottom      int  `json:",omitempty"`
	CenterGap   int  `json:",omitempty"`
	RandomFlipX bool `json:",omitempty"`
}

// RegisterThemeViewValidator installs the native catalog check at startup. The
// portable package reader independently checks permissions, paths and budgets.
func RegisterThemeViewValidator(validate func(json.RawMessage) error) {
	validateThemeViewCatalog = validate
}

var validateThemeViewCatalog func(json.RawMessage) error

// HasViews distinguishes decoration ownership from the cost of packaged images.
func (s ThemeSurfaces) HasViews() bool {
	for _, region := range s {
		if region != nil && region.WoxView != nil {
			return true
		}
	}
	return false
}

// validate counts simultaneous trees. The two event trees occupy the same slot.
func (v *ThemeViewLayers) validate(region ThemeRegion) (int, error) {
	path := "Surfaces." + string(region) + ".WoxView"
	if v.Background == nil && v.Foreground == nil && v.TopDecoration == nil {
		return 0, fmt.Errorf("%s: empty layers", path)
	}
	var top *ThemeViewLayer
	if t := v.TopDecoration; t != nil {
		if region != ThemeRegionApp || t.Height < 1 || t.Height > 256 {
			return 0, fmt.Errorf("%s.TopDecoration: requires App and Height 1..256", path)
		}
		top = &t.ThemeViewLayer
	}
	particles := 0
	for _, item := range []struct {
		name  string
		layer *ThemeViewLayer
	}{{"Background", v.Background}, {"Foreground", v.Foreground}, {"TopDecoration", top}} {
		l := item.layer
		if l == nil {
			continue
		}
		key := path + "." + item.name
		if l.MinFreeWidth < 0 || l.MinFreeWidth != 0 && region != ThemeRegionToolbar && region != ThemeRegionQueryBox {
			return 0, fmt.Errorf("%s.MinFreeWidth: requires QueryBox or Toolbar and a non-negative width", key)
		}
		if l.PreferCenter && l.MinFreeWidth == 0 {
			return 0, fmt.Errorf("%s.PreferCenter: requires positive MinFreeWidth", key)
		}
		if l.View == nil && (l.States != nil || l.Triggers == nil) {
			return 0, fmt.Errorf("%s: missing View", key)
		}
		if l.States != nil {
			if l.States.Inactive != nil && region != ThemeRegionResultItemActive {
				return 0, fmt.Errorf("%s.States.Inactive requires ResultItemActive", key)
			}
			for _, state := range []*ThemeViewState{l.States.Idle, l.States.Searching, l.States.Inactive} {
				if state != nil && (state.Opacity != nil && (*state.Opacity < 0 || *state.Opacity > 1) || state.TransitionMs < 0 || state.TransitionMs > 2000) {
					return 0, fmt.Errorf("%s.States: invalid Opacity or TransitionMs", key)
				}
			}
		}
		n, err := inspectThemeTree(l.View, false)
		if err != nil {
			return 0, fmt.Errorf("%s.View: %w", key, err)
		}
		particles += n
		if t := l.Triggers; t != nil {
			if t.OnShow == nil && t.OnClear == nil && len(t.OnInterval) == 0 {
				return 0, fmt.Errorf("%s.Triggers: missing event", key)
			}
			show, err := inspectThemeTree(t.OnShow, true)
			if err != nil {
				return 0, fmt.Errorf("%s.Triggers.OnShow: %w", key, err)
			}
			clearCount, err := inspectThemeTree(t.OnClear, true)
			if err != nil {
				return 0, fmt.Errorf("%s.Triggers.OnClear: %w", key, err)
			}
			// All triggers share one playback slot per layer.
			peak := max(show, clearCount)
			for i, interval := range t.OnInterval {
				path := fmt.Sprintf("%s.Triggers.OnInterval[%d]", key, i)
				if interval.MinIntervalMs < 1000 || interval.MaxIntervalMs < interval.MinIntervalMs || interval.MaxIntervalMs > 86400000 {
					return 0, fmt.Errorf("%s: expected 1000 <= MinIntervalMs <= MaxIntervalMs <= 86400000", path)
				}
				if p := interval.RandomPosition; p != nil && (p.Width <= 0 || p.Height <= 0 || min(p.Left, p.Top, p.Right, p.Bottom, p.CenterGap) < 0) {
					return 0, fmt.Errorf("%s.RandomPosition: expected positive size and non-negative insets and gap", path)
				}
				if len(interval.View) == 0 {
					return 0, fmt.Errorf("%s: missing View", path)
				}
				count, err := inspectThemeTree(interval.View, true)
				if err != nil {
					return 0, fmt.Errorf("%s.View: %w", path, err)
				}
				peak = max(peak, count)
			}
			particles += peak
		}
	}
	return particles, nil
}

// A small positive list keeps future interactive WoxView props out of theme files.
func themeViewProp(kind, key string) bool {
	if key == "style" || key == "timeline" {
		return true
	}
	var names string
	switch kind {
	case "particles":
		names = "shape density maxCount seed velocity length thickness variation paused color"
	case "sprite":
		names = "source columns rows frame clips clip paused flipX playbackId elapsed"
	case "image":
		names = "source fit"
	case "row":
		names = "wrap"
	case "grid":
		names = "columns gap"
	case "spacer":
		names = "size"
	case "drawing":
		names = "width height items symbols clipPath repeat"
	case "path":
		names = "path"
	case "morph-path":
		names = "keyframes progress duration curve"
	}
	return key != "" && !strings.Contains(key, " ") && strings.Contains(" "+names+" ", " "+key+" ")
}

type themeDecorationNode struct {
	Type     string                     `json:"type"`
	Key      string                     `json:"key"`
	Props    map[string]json.RawMessage `json:"props"`
	Children []themeDecorationNode      `json:"children"`
}

// inspectThemeTree checks the same restrictions even when no window is running.
func inspectThemeTree(data json.RawMessage, trigger bool) (int, error) {
	if data == nil {
		return 0, nil
	}
	var tree struct {
		Version int
		Root    themeDecorationNode
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&tree); err != nil {
		return 0, err
	}
	if tree.Version != 1 {
		return 0, fmt.Errorf("expected version 1")
	}
	if trigger {
		var tl struct {
			Duration, Elapsed int
			Loop, Paused      bool
		}
		if json.Unmarshal(tree.Root.Props["timeline"], &tl) != nil || tl.Duration < 1 || tl.Duration > 600000 || tl.Loop || tl.Paused || tl.Elapsed != 0 {
			return 0, fmt.Errorf("expected finite, unpaused root timeline starting at zero")
		}
	}
	count := 0
	particles, err := tree.Root.check(1, &count)
	if err == nil && validateThemeViewCatalog != nil {
		err = validateThemeViewCatalog(data)
	}
	return particles, err
}

func (n *themeDecorationNode) check(depth int, count *int) (int, error) {
	*count++
	if depth > 64 || *count > ThemeViewMaxNodes {
		return 0, fmt.Errorf("exceeded decoration tree limits")
	}
	switch n.Type {
	case "view", "column", "row", "stack", "grid":
	case "spacer", "image", "sprite", "particles", "drawing", "path", "morph-path":
		if len(n.Children) != 0 {
			return 0, fmt.Errorf("%s cannot have children", n.Type)
		}
	default:
		return 0, fmt.Errorf("unsupported decoration node %q", n.Type)
	}
	for k := range n.Props {
		if !themeViewProp(n.Type, k) {
			return 0, fmt.Errorf("%s.props.%s not allowed in decoration", n.Type, k)
		}
	}
	particles := 0
	if n.Type == "particles" {
		particles = 64
		if raw, ok := n.Props["maxCount"]; ok && (json.Unmarshal(raw, &particles) != nil || particles < 1 || particles > ThemeViewMaxParticles) {
			return 0, fmt.Errorf("invalid particles.maxCount")
		}
	}
	if n.Type == "image" || n.Type == "sprite" {
		var src map[string]string
		if json.Unmarshal(n.Props["source"], &src) != nil || len(src) != 2 || src["imageType"] != "asset" || !validThemeImagePath(src["imageData"]) {
			return 0, fmt.Errorf("%s.props.source must reference a packaged PNG or JPEG", n.Type)
		}
	}
	for i := range n.Children {
		p, err := n.Children[i].check(depth+1, count)
		if err != nil {
			return 0, fmt.Errorf("children[%d]: %w", i, err)
		}
		particles += p
	}
	return particles, nil
}

// Count authored nodes once, including inactive variants. The merged platform
// checks separately enforce simultaneous limits without double-counting inherited trees.
func checkThemeViewDocument(data []byte, d *ThemeSchemaV2) error {
	if !d.Surfaces.HasViews() && d.Windows == nil && d.Linux == nil && d.MacOS == nil {
		return nil
	}
	// decodeThemeV2 already checked JSON syntax. Walk the original document
	// without boxing every coordinate and path command in a second tree.
	count := 0
	var visit func(gjson.Result, bool)
	visit = func(value gjson.Result, inView bool) {
		value.ForEach(func(key, child gjson.Result) bool {
			if inView && strings.EqualFold(key.Str, "type") {
				count++
			}
			if child.Type == gjson.JSON {
				visit(child, inView || strings.EqualFold(key.Str, "WoxView"))
			}
			return count <= ThemeViewMaxNodes
		})
	}
	visit(gjson.ParseBytes(data), false)
	if count > ThemeViewMaxNodes || (count > 0 || d.Surfaces.HasViews()) && len(data) > ThemeViewMaxBytes {
		return fmt.Errorf("WoxView theme exceeds 4 MiB or 5000 nodes")
	}
	return nil
}
