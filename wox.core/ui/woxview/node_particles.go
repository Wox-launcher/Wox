package woxview

import (
	"cmp"
	"fmt"
	"image"
	"math"
	"slices"
	"time"

	ui "wox/ui/runtime"
	"wox/ui/widget"
)

type ParticleShape string

const (
	ParticlePoint ParticleShape = "point"
	ParticleLine  ParticleShape = "line"
)

func (ParticleShape) enumValues() []string {
	return []string{string(ParticlePoint), string(ParticleLine)}
}

type ParticleVelocity struct {
	X float64 `json:"x,omitempty"`
	Y float64 `json:"y,omitempty"`
}

// ParticlesProps describes one deterministic field in logical units, independent
// of the display scale, window dimensions and producer frame rate.
type ParticlesProps struct {
	fieldSource *particleSource
	Styled
	Shape     ParticleShape    `json:"shape,omitempty"`
	Density   *float64         `json:"density,omitempty"`
	Velocity  ParticleVelocity `json:"velocity,omitempty"`
	Length    *float64         `json:"length,omitempty"`
	Thickness *float64         `json:"thickness,omitempty"`
	Variation float64          `json:"variation,omitempty"`
	MaxCount  *int             `json:"maxCount,omitempty"`
	Seed      int64            `json:"seed,omitempty"`
	Color     Color            `json:"color,omitempty"`
	Paused    bool             `json:"paused,omitempty"`
}

// prepare bounds both the candidate search and the size of the reusable texture.
func (p *ParticlesProps) prepare() error {
	if s := p.fieldSource; s != nil {
		a := s.atlas
		if a.Image == nil || a.Image.IsAnimated() || a.Levels <= 0 || a.Variants <= 0 || a.Image.Width%a.Levels != 0 || a.Image.Height%a.Variants != 0 || s.sample == nil {
			return fmt.Errorf("invalid particle atlas or sampler")
		}
	}
	if p.Shape != "" && p.Shape != ParticleLine && p.Shape != ParticlePoint {
		return fmt.Errorf("unknown particle shape %q", p.Shape)
	}
	if p.MaxCount != nil && (*p.MaxCount < 1 || *p.MaxCount > ui.MaxAtlasSprites) || p.Seed < 0 || p.Seed > math.MaxUint32 {
		return fmt.Errorf("invalid particle maxCount or seed")
	}
	for _, v := range []struct {
		value     *float64
		low, high float64
		positive  bool
	}{
		{p.Length, 0, 128, true}, {p.Thickness, 0, 32, true}, {p.Density, 0, 64, false}, {&p.Variation, 0, 1, false}, {&p.Velocity.X, -2048, 2048, false}, {&p.Velocity.Y, -2048, 2048, false},
	} {
		if v.value != nil && (math.IsNaN(*v.value) || *v.value < v.low || *v.value > v.high || v.positive && *v.value == 0) {
			return fmt.Errorf("particle dimension, velocity or density outside range")
		}
	}
	if err := p.Color.validate(); err != nil {
		return err
	}
	return p.Style.validate()
}

type particleInk struct {
	color                            ui.Color
	dx, dy, radius, scale, variation float64
}

// Resolve the same atlas geometry for raster and compositor playback.
func (p *ParticlesProps) field(props BuildProps) (particleInk, float64, int) {
	density, limit := 1.0, 64
	if p.Density != nil {
		density = *p.Density
	}
	if p.MaxCount != nil {
		limit = *p.MaxCount
	}
	ink := particleInk{color: p.Color.resolve(props.Theme, props.Theme.Accent), radius: 0.5, variation: p.Variation, scale: min(4, max(1, float64(props.DisplayScale)))}
	if p.Thickness != nil {
		ink.radius = *p.Thickness / 2
	}
	speed := math.Hypot(p.Velocity.X, p.Velocity.Y)
	if p.Shape == ParticleLine {
		length := 8.0
		if p.Length != nil {
			length = *p.Length
		}
		ink.dy = max(0, length/2-ink.radius)
		if speed > 0 {
			ink.dx, ink.dy = ink.dy*p.Velocity.X/speed, ink.dy*p.Velocity.Y/speed
		}
	}
	return ink, density, limit
}

// buildParticles uses one clock per field; stationary fields require no timer.
func buildParticles(b *builder, n *Node, id string) widget.Widget {
	p := n.Props.(*ParticlesProps)
	style := p.Style.resolve(b.theme())
	if p.fieldSource != nil && b.sampling != nil {
		return p.fieldSource.widget(b)
	}
	ink, density, limit := p.field(b.props)
	var atlas *ui.Image
	if density != 0 && ink.color.A != 0 {
		atlas = ink.texture(&b.view.images)
	}
	// Retained layouts refresh the clock in place. Read it at paint time so
	// the field moves without rebuilding its siblings or freezing the first pose.
	var clock *frameSample
	build := func(elapsed time.Duration) widget.Widget {
		return style.wrapOuter(b.theme(), widget.LayoutBuilder{Build: func(size ui.Size) widget.Widget {
			width, height := style.Width, style.Height
			if width == 0 {
				width = min(size.Width, b.props.Width)
			}
			if height == 0 {
				height = min(size.Height, b.props.Height)
			}
			return widget.Painter{Width: width, Height: height, Paint: func(list *ui.DisplayList, r ui.Rect) {
				if r.Width <= 0 || r.Height <= 0 || density == 0 || ink.color.A == 0 {
					return
				}
				list.PushClipRect(r)
				defer list.PopClipRect()
				at := elapsed
				if clock != nil {
					at = clock.sample(0, 0, true, p.Paused, 0)
				}
				p.each(r, at, density, limit, ink, ui.Point{}, func(x, y float32, variant int) {
					if atlas == nil {
						ink.fallback(list, x, y, variant)
						return
					}
					sprite := ink.sprite(atlas, x, y, variant)
					list.DrawImageRegion(atlas, sprite.Source, sprite.Destination)
				})
			}}
		}})
	}
	if density == 0 || p.Velocity == (ParticleVelocity{}) || ink.color.A == 0 {
		return build(0)
	}
	if b.sampling != nil {
		if b.sampling.layout != nil {
			clock = b.sampling
			return build(0)
		}
		return build(b.sampling.sample(0, 0, true, p.Paused, 0))
	}
	return widget.TimelineAnimation{Key: widget.Key(fmt.Sprintf("%p/%s/particles", b.view, id)), Paused: p.Paused, Builder: build}
}

// Keep the same pixel-to-logical conversion on both rendering paths.
func (ink particleInk) sprite(atlas *ui.Image, x, y float32, variant int) ui.AtlasSprite {
	w, h := float32(atlas.Width/4), float32(atlas.Height)
	width, height := w/float32(ink.scale), h/float32(ink.scale)
	return ui.AtlasSprite{Source: ui.Rect{X: float32(variant) * w, Width: w, Height: h}, Destination: ui.Rect{X: x - width/2, Y: y - height/2, Width: width, Height: height}}
}

// hashParticle mixes signed world-cell coordinates and a per-particle index.
func hashParticle(x uint64) uint64 {
	x = (x ^ (x >> 30)) * 0xbf58476d1ce4e5b9
	x = (x ^ (x >> 27)) * 0x94d049bb133111eb
	return x ^ (x >> 31)
}

// A slot can be reused by an arriving sprite only after the previous sprite
// leaves the viewport. Times are fractions of one compositor segment.
type particleSample struct {
	x, y        float32
	hash        uint64
	enter, exit float64
}

// Intersect the trajectory with one axis of the padded viewport.
func (s *particleSample) clipAxis(pos, travel, lo, hi float64) {
	if travel == 0 {
		return // Enumeration already excludes positions outside this axis.
	}
	a, b := (lo-pos)/travel, (hi-pos)/travel
	s.enter = max(s.enter, min(a, b))
	s.exit = min(s.exit, max(a, b))
}

// Near saturation, use a fixed number of moving slots. Wrap only outside
// the ink bounds. A translated batch includes the next copy of each slot,
// so a renewal and a raster frame agree even when maxCount is one.
func (p *ParticlesProps) wrapped(r ui.Rect, vx, vy, padX, padY float64, count int, travel ui.Point, draw func(float32, float32, int)) bool {
	// Leave a subpixel gap so float32 rounding cannot place both copies
	// on opposite inclusive clip edges in the same frame.
	const seam = 1.0 / 512
	w, h := float64(r.Width)+2*padX+seam, float64(r.Height)+2*padY+seam
	dx, dy := float64(travel.X), float64(travel.Y)
	if math.Abs(dx) >= w || math.Abs(dy) >= h {
		return false
	}
	var arrivals []particleSample
	for i := range count {
		hash := hashParticle(uint64(p.Seed)<<32 | uint64(i+1))
		x := float64(hash&0xffffff)*(w/16777216) + vx
		y := float64(hash>>24&0xffffff)*(h/16777216) + vy
		x -= math.Floor(x/w) * w
		y -= math.Floor(y/h) * h
		draw(r.X+float32(x-padX), r.Y+float32(y-padY), int(hash>>62))
		// Diagonal travel can cross two edges in either order. Clip each
		// candidate to avoid uploading the unreachable corner copy.
		wrapX, wrapY := x+dx < 0 || x+dx >= w, y+dy < 0 || y+dy >= h
		if !wrapX && !wrapY {
			continue
		}
		for mask := 1; mask <= 3; mask++ {
			xx, yy := x, y
			if mask&1 != 0 {
				if !wrapX {
					continue
				}
				xx -= math.Copysign(w, dx)
			}
			if mask&2 != 0 {
				if !wrapY {
					continue
				}
				yy -= math.Copysign(h, dy)
			}
			a := particleSample{x: r.X + float32(xx-padX), y: r.Y + float32(yy-padY), hash: hash, exit: 1}
			a.clipAxis(xx, dx, 0, w)
			a.clipAxis(yy, dy, 0, h)
			if a.enter > a.exit {
				continue
			}
			if count+len(arrivals) >= ui.MaxAtlasSprites {
				return false
			}
			arrivals = append(arrivals, a)
		}
	}
	for _, s := range arrivals {
		draw(s.x, s.y, int(s.hash>>62))
	}
	return true
}

// Sparse fields reveal stationary world cells on resize. Near the cap, leave
// room for natural fluctuations by switching to a bounded periodic field.
func (p *ParticlesProps) each(r ui.Rect, elapsed time.Duration, density float64, limit int, ink particleInk, travel ui.Point, draw func(float32, float32, int)) bool {
	if limit <= 0 || limit > ui.MaxAtlasSprites {
		return false
	}
	vx, vy := p.Velocity.X*elapsed.Seconds(), p.Velocity.Y*elapsed.Seconds()
	padX, padY := math.Abs(ink.dx)+ink.radius, math.Abs(ink.dy)+ink.radius
	w, h := float64(r.Width), float64(r.Height)
	expected := density * (w + 2*padX) * (h + 2*padY) / 10000
	if expected >= .8*float64(limit) {
		return p.wrapped(r, vx, vy, padX, padY, int(min(float64(limit), math.Round(expected))), travel, draw)
	}
	// Include entering sprites through the end of the translation. The density
	// and seed remain relative to the actual viewport, never the overscan.
	x0, y0 := -padX-max(0, float64(travel.X)), -padY-max(0, float64(travel.Y))
	x1, y1 := w+padX-min(0, float64(travel.X)), h+padY-min(0, float64(travel.Y))
	left, top := int64(math.Floor((x0-vx)/100)), int64(math.Floor((y0-vy)/100))
	right, bottom := int64(math.Floor((x1-vx)/100)), int64(math.Floor((y1-vy)/100))
	// Bound enumeration even under deeply nested unbounded flex constraints.
	if right-left > 512 || bottom-top > 512 {
		return false
	}
	var slots [ui.MaxAtlasSprites]particleSample
	var arrivals []particleSample
	visible := slots[:0]

	for j := top; j <= bottom; j++ {
		for i := left; i <= right; i++ {
			cell := hashParticle(uint64(i)*0x9e3779b97f4a7c15 ^ uint64(j)*0xd6e8feb86659fd93 ^ uint64(p.Seed) + 0x517cc1b727220a95)
			count := int(density + float64(cell>>32)/4294967296)
			for k := 0; k < count; k++ {
				v := hashParticle(cell + uint64(k))
				x := float64(i)*100 + vx + float64(v&0xffffff)*(100.0/16777216)
				y := float64(j)*100 + vy + float64(v>>24&0xffffff)*(100.0/16777216)
				if x < x0 || x > x1 || y < y0 || y > y1 {
					continue
				}
				sample := particleSample{x: r.X + float32(x), y: r.Y + float32(y), hash: v, exit: 1}
				if travel != (ui.Point{}) {
					sample.clipAxis(x, float64(travel.X), -padX, w+padX)
					sample.clipAxis(y, float64(travel.Y), -padY, h+padY)
					if sample.enter > sample.exit {
						continue
					}
					if sample.enter > 0 {
						if len(arrivals) == ui.MaxAtlasSprites {
							return false
						}
						arrivals = append(arrivals, sample)
						continue
					}
				}
				if len(visible) < limit {
					visible = append(visible, sample)
					continue
				}
				if travel != (ui.Point{}) {
					return false
				}
				// Rank by an independent stable hash, never by scan order or by
				// the variant bits. A crowded field still covers the bottom rows.
				worst := 0
				for i := 1; i < len(visible); i++ {
					if hashParticle(visible[i].hash) > hashParticle(visible[worst].hash) {
						worst = i
					}
				}
				if hashParticle(v) < hashParticle(visible[worst].hash) {
					visible[worst] = sample
				}
			}
		}
	}
	for _, s := range visible {
		draw(s.x, s.y, int(s.hash>>62))
	}
	if len(arrivals) == 0 {
		return true
	}
	// The native batch includes future arrivals. Enforce the authored limit
	// at every instant, and the independent upload limit over the whole batch.
	slices.SortFunc(arrivals, func(a, b particleSample) int { return cmp.Compare(a.enter, b.enter) })
	total := len(visible)
	for _, s := range arrivals {
		slot := 0
		for slot < len(visible) && visible[slot].exit >= s.enter {
			slot++
		}
		// A later vacancy could reveal a previously skipped arrival. A single
		// translation cannot express that change, so use ordinary playback.
		if slot == limit || total == ui.MaxAtlasSprites {
			return false
		}
		if slot == len(visible) {
			visible = append(visible, s)
		} else {
			visible[slot] = s
		}
		draw(s.x, s.y, int(s.hash>>62))
		total++
	}
	return true
}

// Use the same four size and alpha pairs with or without an atlas.
func (ink particleInk) factors(variant int) (size, alpha float64) {
	return 1 - ink.variation*float64(variant)/3, 1 - ink.variation*float64((variant*3)%4)/3
}

// texture packs four antialiased capsule variants into one premultiplied image.
func (ink particleInk) texture(cache *imageCache) *ui.Image {
	key := imageCacheKey{particle: ink}
	if entry := cache.entries[key]; entry != nil {
		if !cache.markUsed(entry) {
			return nil
		}
		return entry.image
	}
	width := int(math.Ceil((math.Abs(ink.dx)+ink.radius)*ink.scale))*2 + 2
	height := int(math.Ceil((math.Abs(ink.dy)+ink.radius)*ink.scale))*2 + 2
	bytes := width * height * 16
	if !cache.reserve(bytes) {
		return nil
	}
	img := image.NewRGBA(image.Rect(0, 0, width*4, height))
	for variant := range 4 {
		size, alpha := ink.factors(variant)
		scale := ink.scale * size
		dx, dy := ink.dx*scale, ink.dy*scale
		denom := dx*dx + dy*dy
		for row := range height {
			y := float64(row) + .5 - float64(height)/2
			for col := range width {
				x := float64(col) + .5 - float64(width)/2
				t := 0.0
				if denom > 0 {
					t = min(1, max(-1, (x*dx+y*dy)/denom))
				}
				coverage := min(1, max(0, ink.radius*scale+.5-math.Hypot(x-t*dx, y-t*dy)))
				a := coverage * float64(ink.color.A) * alpha
				pixel := img.Pix[img.PixOffset(variant*width+col, row):]
				pixel[0], pixel[1], pixel[2], pixel[3] = uint8(float64(ink.color.R)*a/255), uint8(float64(ink.color.G)*a/255), uint8(float64(ink.color.B)*a/255), uint8(a)
			}
		}
	}
	resource, _ := ui.NewImageFromPackedRGBA(img)
	cache.entries[key] = &imageCacheEntry{image: resource, bytes: bytes, used: true}
	return resource
}

// fallback draws without allocating textures when the shared cache is full.
func (ink particleInk) fallback(list *ui.DisplayList, x, y float32, variant int) {
	size, alpha := ink.factors(variant)
	radius := float32(ink.radius * size)
	ink.color.A = uint8(float64(ink.color.A) * alpha)
	if radius == 0 || ink.color.A == 0 {
		return
	}
	if ink.dx == 0 && ink.dy == 0 {
		list.FillRoundedRect(ui.Rect{X: x - radius, Y: y - radius, Width: 2 * radius, Height: 2 * radius}, radius, ink.color)
		return
	}
	list.PushTransform(ui.RotationTransform(float32(math.Atan2(ink.dy, ink.dx))).Then(ui.TranslationTransform(x, y)))
	length := float32(math.Hypot(ink.dx, ink.dy)*size) + radius
	list.FillRoundedRect(ui.Rect{X: -length, Y: -radius, Width: 2 * length, Height: 2 * radius}, radius, ink.color)
	list.PopTransform()
}
