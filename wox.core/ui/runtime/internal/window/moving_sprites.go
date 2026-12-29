package window

import (
	"math"
	"time"
)

// MaxAtlasSprites bounds the native batch, including offscreen arrivals.
const MaxAtlasSprites = 256

// SpritePlane identifies a window edge in paint order, outside the rasterized content.
type SpritePlane uint8

const (
	SpriteBehindContent SpritePlane = iota + 1
	SpriteAboveContent
	layerBackdrop SpritePlane = 4
	layerOverlay  SpritePlane = 8
)

// AtlasSprite uses physical source pixels and logical destination coordinates.
type AtlasSprite struct {
	Source, Destination Rect
}

// SpriteTranslation describes a bounded linear segment. The sample timestamp
// lets the compositor account for queueing and rasterization before presentation.
type SpriteTranslation struct {
	Plane     SpritePlane
	Radius    float32
	Inset     float32 // Logical foreground clip inset, leaving the outer outline visible.
	SampledAt time.Time
	Delta     Point
	Duration  time.Duration
}

type movingSprites struct {
	SpriteTranslation
	atlas   *Image
	sprites []AtlasSprite
	fill    Color
	opacity float32
}

// Track plane transitions across partial paints. Changing where a field is
// drawn invalidates every retained pixel of the previous representation.
func (d *DisplayList) spritePlanes() SpritePlane {
	var active SpritePlane
	if d.backSprites != nil {
		active |= SpriteBehindContent
	}
	if len(d.layers) != 0 {
		if d.layers[0].front {
			active |= layerOverlay
		} else {
			active |= layerBackdrop
		}
	}
	if d.frontSprites != nil {
		active |= SpriteAboveContent
	}
	return active
}

// Full command streams can discard partial damage at submission. A plane
// switch changes retained pixels even outside the widget that requested paint.
func (d *DisplayList) resolveSpriteDamage(previous SpritePlane) SpritePlane {
	active := d.spritePlanes()
	if active != previous {
		d.SetNativeDamage(Rect{})
	}
	return active
}

// SupportsSpritePlane restricts promotion to a complete, untransformed window.
// Snapshots, previews and platforms without a compositor use ordinary drawing.
func (d *DisplayList) SupportsSpritePlane(bounds Rect) bool {
	if clip, ok := d.ClipRect(); ok && clip != bounds {
		return false
	}
	return d.compositorSize.Width > 0 && d.compositorSize.Height > 0 && bounds == (Rect{Width: d.compositorSize.Width, Height: d.compositorSize.Height}) &&
		d.snapshotDepth == 0 && d.paintTransform() == IdentityTransform() && !d.overlayBegun
}

// Only layer compositors can retain a frozen batch with group opacity.
func (d *DisplayList) SupportsStationarySprites() bool { return d.layerCompositor && !d.bitmapLayers }

// Validate before removing the base. Native transforms divide by the source
// dimensions and a malformed placement would invalidate the entire plane.
func validSpriteBatch(atlas *Image, sprites []AtlasSprite, motion SpriteTranslation) bool {
	if atlas == nil || atlas.IsScalable() || atlas.NativeFormat() != 0 || len(atlas.NativePixels()) == 0 || len(sprites) > MaxAtlasSprites {
		return false
	}
	if motion.Radius < 0 || motion.Inset < 0 || (motion.Inset > 0 && motion.Plane != SpriteAboveContent) {
		return false
	}
	for _, v := range [...]float32{motion.Delta.X, motion.Delta.Y, motion.Radius, motion.Inset} {
		if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
			return false
		}
	}
	for _, item := range sprites {
		src, dst := item.Source, item.Destination
		if !(src.X >= 0 && src.Y >= 0 && src.Width > 0 && src.Height > 0 &&
			src.X+src.Width <= float32(atlas.Width) && src.Y+src.Height <= float32(atlas.Height)) {
			return false
		}
		if dst.Width <= 0 || dst.Height <= 0 {
			return false
		}
		for _, v := range [...]float32{dst.X, dst.Y, dst.Width, dst.Height} {
			if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
				return false
			}
		}
	}
	return true
}

// DrawMovingSprites takes ownership of an immutable batch. Callers must ensure
// the front plane has no floating content above it. The back plane can replace
// only a matching base fill, never an image, material or nested painted group.
func (d *DisplayList) DrawMovingSprites(bounds Rect, atlas *Image, sprites []AtlasSprite, motion SpriteTranslation) bool {
	return d.DrawMovingSpritesWithOpacity(bounds, atlas, sprites, motion, 1)
}

// Fade the translated group as a unit so overlapping sprites do not darken.
func (d *DisplayList) DrawMovingSpritesWithOpacity(bounds Rect, atlas *Image, sprites []AtlasSprite, motion SpriteTranslation, opacity float32) bool {
	return motion.Duration > 0 && !motion.SampledAt.IsZero() && (opacity == 1 || d.SupportsStationarySprites() && opacity > 0 && opacity < 1) &&
		d.drawSprites(bounds, atlas, sprites, motion, opacity)
}

// DrawStationarySprites keeps a paused field on a compositor that can apply
// opacity to all overlapping sprites together, independently of the fill.
func (d *DisplayList) DrawStationarySprites(bounds Rect, atlas *Image, sprites []AtlasSprite, plane SpritePlane, radius, inset, opacity float32) bool {
	return d.SupportsStationarySprites() && opacity > 0 && opacity <= 1 &&
		d.drawSprites(bounds, atlas, sprites, SpriteTranslation{Plane: plane, Radius: radius, Inset: inset}, opacity)
}

// Validate the complete batch before replacing any raster content.
func (d *DisplayList) drawSprites(bounds Rect, atlas *Image, sprites []AtlasSprite, motion SpriteTranslation, opacity float32) bool {
	if !d.SupportsSpritePlane(bounds) || 2*motion.Inset >= min(bounds.Width, bounds.Height) || !validSpriteBatch(atlas, sprites, motion) {
		return false
	}
	batch := &movingSprites{SpriteTranslation: motion, atlas: atlas, sprites: sprites, opacity: opacity}
	switch motion.Plane {
	case SpriteBehindContent:
		if d.backSprites != nil || len(d.layers) != 0 || d.clearColor.A != 0 {
			return false
		}
		fill := -1
		for i, c := range d.commands {
			switch c.kind {
			case displayCommandSetClipRect, displayCommandClearClip:
				continue
			case displayCommandFillRoundedRect:
				if fill >= 0 || c.transformed || c.rect != bounds || c.radius != motion.Radius || c.caret {
					return false
				}
				fill = i
			default:
				return false
			}
		}
		if fill < 0 {
			return false
		}
		batch.fill = d.commands[fill].color
		d.commands[fill].color = Color{}
		d.commands[fill].rect = Rect{}
		d.backSprites = batch
	case SpriteAboveContent:
		if d.frontSprites != nil || len(d.layers) > 0 && d.layers[0].front {
			return false
		}
		d.frontSprites = batch
	default:
		return false
	}
	for _, s := range sprites {
		if rectsOverlap(s.Destination, bounds) {
			d.imageDraws++
		}
	}
	return true
}
