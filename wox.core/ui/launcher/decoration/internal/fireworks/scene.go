package fireworks

import (
	"context"
	"math"
	"time"

	"wox/ui/launcher/decoration"
	ui "wox/ui/runtime"
	"wox/ui/woxview"
	"wox/util"
)

// Scene owns the mounted documents and the synchronized reflections.
// Only a change in geometry, artwork or text replaces the trees.
type Scene struct {
	art      *decoration.Artwork
	key      SceneKey
	up, down Edge
}

type SceneKey struct {
	Size                                            ui.Size
	Backdrop, Foreground, Atlas, Reflections, Actor *ui.Image
	Greeting                                        string
	Still                                           bool
}

// Compile keeps both document pointers stable across resizes and idle trims.
func (s *Scene) Compile() (*decoration.Artwork, error) {
	if s.art == nil {
		a, err := decoration.Compile(&woxview.Node{Type: woxview.NodeStack}, &woxview.Node{Type: woxview.NodeStack})
		if err != nil {
			return nil, err
		}
		s.art = a
	}
	return s.art, nil
}

// Release drops the retained nodes as well as the cache key.
func (s *Scene) Release() {
	if s.art != nil {
		s.art.Outer.Replace(&woxview.Node{Type: woxview.NodeStack})
		s.art.Foreground.Replace(&woxview.Node{Type: woxview.NodeStack})
	}
	*s = Scene{art: s.art}
}

// Mount holds the launcher document so only a changed edge can wake that surface.
func (s *Scene) Mount(key SceneKey, frame decoration.Frame, root func(decoration.Frame) *woxview.Node) {
	s.down = Edge{Height: MaxReflectionHeight * frame.Density}
	s.up = Edge{Height: MaxSkyReflectionHeight * frame.Density}
	if s.art == nil || key == s.key {
		return
	}
	if err := s.art.Outer.Replace(root(frame)); err != nil {
		util.GetLogger().Warn(context.Background(), "compile celebration: "+err.Error())
		return
	}
	if err := s.art.Foreground.Replace(s.down.nodes(key.Reflections, 0)); err != nil {
		util.GetLogger().Warn(context.Background(), "compile reflections: "+err.Error())
		return
	}
	s.art.Foreground.Seek(0)
	if key.Still {
		s.art.Outer.Seek(0)
	}
	s.key = key
}

func (s *Scene) Sky(sheet *ui.Image, height float32) *woxview.Node {
	return s.up.nodes(sheet, height-s.up.Height)
}

func (s *Scene) Edge() Edge { return s.down }

// Scenery stays pinned to the launcher even on a short monitor work area.
func Scenery(image *ui.Image, size ui.Size, height float32) *woxview.Node {
	// Stack layout constrains an image to the available height. Preserve the
	// original aspect ratio when the top of the landscape is above the screen.
	if height > size.Height {
		return woxview.SampledSprite(woxview.SpriteProps{Source: woxview.MemoryImage(image), Columns: 1, Rows: 1, Paused: true}, func(time.Duration) woxview.SpritePose {
			return woxview.SpritePose{Bounds: ui.Rect{Y: size.Height - height, Width: size.Width, Height: height}}
		})
	}

	return &woxview.Node{Type: woxview.NodeImage, Props: &woxview.ImageProps{
		Source: woxview.MemoryImage(image), Fit: woxview.ImageFitFill,
		Styled: woxview.Styled{Style: woxview.Style{
			Width: woxview.Size{Value: size.Width}, Height: woxview.Size{Value: height}, Bottom: &woxview.Size{},
		}},
	}}
}

func Atlas(sheet *ui.Image) woxview.ParticleAtlas {
	return woxview.ParticleAtlas{Image: sheet, Levels: SparkAlphaLevels, Variants: sheet.Height / SparkSpriteSize}
}

func Field(sheet *ui.Image, sample func(time.Duration, *woxview.ParticleEmitter)) *woxview.Node {
	return woxview.SampledParticles(Atlas(sheet), sample)
}

type reflection struct {
	x, width float32
	kind     uint8 // 0=gold, 1=warmWhite, 2=coral
	level    uint8
}

// Edge is a comparable value type holding synchronized
// glass-edge reflections along the launcher's top edge.
type Edge struct {
	reflections [16]reflection
	Count       int
	Height      float32
}

// Bounds limits launcher invalidation to the illuminated part of the edge.
func (d Edge) Bounds() ui.Rect {
	var bounds ui.Rect
	hasBounds := false
	for i := 0; i < d.Count; i++ {
		r := d.reflections[i]
		rect := ui.Rect{X: r.x, Y: 0, Width: r.width, Height: d.Height}
		if !hasBounds {
			bounds, hasBounds = rect, true
			continue
		}
		right := max(bounds.X+bounds.Width, rect.X+rect.Width)
		bottom := max(bounds.Y+bounds.Height, rect.Y+rect.Height)
		bounds.X = min(bounds.X, rect.X)
		bounds.Y = min(bounds.Y, rect.Y)
		bounds.Width = right - bounds.X
		bounds.Height = bottom - bounds.Y
	}
	return bounds
}

// Keep one independently addressable sprite per possible simultaneous reflection.
func (d *Edge) nodes(sheet *ui.Image, y float32) *woxview.Node {
	root := &woxview.Node{Type: woxview.NodeStack}
	for i := range d.reflections {
		root.Children = append(root.Children, woxview.SampledSprite(woxview.SpriteProps{Source: woxview.MemoryImage(sheet), Columns: ReflectionAlphaLevels, Rows: 6, Paused: true}, func(time.Duration) woxview.SpritePose {
			if i >= d.Count {
				return woxview.SpritePose{}
			}
			r := d.reflections[i]
			return woxview.SpritePose{Frame: int(r.kind)*ReflectionAlphaLevels + int(r.level), Bounds: ui.Rect{X: r.x, Y: y, Width: r.width, Height: d.Height}}
		}))
	}
	return root
}

// Reflect shares the exact light envelope across surfaces. Only the lower
// half is quantized, to avoid waking the launcher for subpixel changes.
func (r *Scene) Reflect(frame decoration.Frame, cx, baseHalfSpan float32, burstProgress float64, rowKind int, strength float64, includeSkyGlow bool) {
	detail := &r.down
	level := int(math.Round(min(1, max(0, strength)) * (ReflectionAlphaLevels - 1)))
	if level <= 0 {
		return
	}
	spreadFactor := float32(0.42 + 0.88*(1-math.Pow(1-min(1, max(0, burstProgress)*1.35), 2.4)))
	halfSpan := baseHalfSpan * spreadFactor
	corner := max(float32(0), frame.CornerRadius)
	left := max(corner, cx-halfSpan)
	right := min(frame.Size.Width-corner, cx+halfSpan)
	span := right - left
	if span < 4*frame.Density {
		return
	}
	skyLevel := int(math.Round(min(1, max(0, strength*0.44)) * (ReflectionAlphaLevels - 1)))
	if includeSkyGlow && skyLevel > 0 && r.up.Count < len(r.up.reflections) {
		r.up.reflections[r.up.Count] = reflection{left, span, uint8(3 + rowKind), uint8(skyLevel)}
		r.up.Count++
	}
	if detail.Count >= len(detail.reflections) {
		return
	}
	// Quantize horizontal edge bounds to reduce sub-pixel LauncherEdge diffs and main-launcher repaints.
	q := max(float32(2), 2*frame.Density)
	qLeft := max(corner, float32(math.Round(float64(left/q)))*q)
	qRight := min(frame.Size.Width-corner, float32(math.Round(float64(right/q)))*q)
	qSpan := qRight - qLeft
	if qSpan < 4*frame.Density {
		qLeft, qSpan = left, span
	}
	detail.reflections[detail.Count] = reflection{
		x:     qLeft,
		width: qSpan,
		kind:  uint8(rowKind),
		level: uint8(level),
	}
	detail.Count++
}
