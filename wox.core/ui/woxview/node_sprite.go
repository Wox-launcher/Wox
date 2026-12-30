package woxview

import (
	"fmt"
	"math"
	"time"

	ui "wox/ui/runtime"
	"wox/ui/widget"
)

// SpriteClip addresses row-major cells in one immutable atlas.
type SpriteClip struct {
	Name   string  `json:"name"`
	Frames []int   `json:"frames"`
	FPS    float32 `json:"fps"`
	Loop   bool    `json:"loop,omitempty"`
}

// SpriteProps changes source rectangles without decoding, copying, or uploading frames.
type SpriteProps struct {
	assetAllowed bool
	pose         func(time.Duration) SpritePose
	Styled
	Source     *ImageSource `json:"source"`
	Columns    int          `json:"columns"`
	Rows       int          `json:"rows"`
	Frame      int          `json:"frame,omitempty"`
	Clips      []SpriteClip `json:"clips,omitempty"`
	Clip       string       `json:"clip,omitempty"`
	Paused     bool         `json:"paused,omitempty"`
	FlipX      bool         `json:"flipX,omitempty"`
	PlaybackID string       `json:"playbackId,omitempty"`
	Elapsed    int          `json:"elapsed,omitempty"`
	image      ImageProps
	selected   *SpriteClip
}

// prepare bounds all producer-controlled frame data before layout.
func (p *SpriteProps) prepare() error {
	if p.pose != nil && p.FlipX {
		return fmt.Errorf("use a parent transform to flip a sampled sprite")
	}
	if p.Source == nil {
		return fmt.Errorf("sprite.source is required")
	}
	p.image = ImageProps{Source: p.Source, assetAllowed: p.assetAllowed}
	if err := p.image.prepare(); err != nil {
		return err
	}
	if p.Columns < 1 || p.Columns > 64 || p.Rows < 1 || p.Rows > 64 {
		return fmt.Errorf("sprite columns and rows must be 1..64")
	}
	if p.Frame < 0 || p.Frame >= p.Columns*p.Rows {
		return fmt.Errorf("sprite.frame is outside atlas")
	}
	if len(p.Clips) > 64 || len(p.PlaybackID) > 256 || p.Elapsed < 0 || p.Elapsed > 86400000 {
		return fmt.Errorf("sprite playback exceeds limits")
	}
	seen := map[string]bool{}
	p.selected = nil
	for i := range p.Clips {
		clip := &p.Clips[i]
		if clip.Name == "" || len(clip.Name) > 128 || seen[clip.Name] || len(clip.Frames) == 0 || len(clip.Frames) > 256 || math.IsNaN(float64(clip.FPS)) || clip.FPS < 1 || clip.FPS > 60 {
			return fmt.Errorf("invalid sprite clip %q", clip.Name)
		}
		seen[clip.Name] = true
		for _, frame := range clip.Frames {
			if frame < 0 || frame >= p.Columns*p.Rows {
				return fmt.Errorf("sprite clip frame is outside atlas")
			}
		}
		if clip.Name == p.Clip {
			p.selected = clip
		}
	}
	if p.Clip != "" && p.selected == nil {
		return fmt.Errorf("unknown sprite clip %q", p.Clip)
	}
	return p.Style.validate()
}

// Resolve the immutable atlas clip once when a trigger fires.
func (d *Decoration) SpriteClip(key, name string) *SpriteClip {
	for _, sprite := range d.sprites {
		if sprite.Key == key {
			clips := sprite.Props.(*SpriteProps).Clips
			for i := range clips {
				if clips[i].Name == name {
					return &clips[i]
				}
			}
		}
	}
	return nil
}

// FrameAt returns the atlas cell and delay until its next boundary. A
// non-looping clip can sleep through its final hold until the event expires.
func (c *SpriteClip) FrameAt(elapsed time.Duration) (int, time.Duration) {
	step := time.Duration(float64(time.Second) / float64(c.FPS))
	index := int(elapsed / step)
	if len(c.Frames) == 1 || !c.Loop && index >= len(c.Frames)-1 {
		return c.Frames[len(c.Frames)-1], 0
	}
	return c.Frames[index%len(c.Frames)], step - elapsed%step
}

// Use the same row-major cells for widget, retained and clipped sprites.
func (p *SpriteProps) cell(image *ui.Image, index int) ui.Rect {
	w, h := float32(image.Width)/float32(p.Columns), float32(image.Height)/float32(p.Rows)
	return ui.Rect{X: float32(index%p.Columns) * w, Y: float32(index/p.Columns) * h, Width: w, Height: h}
}

// buildSprite keeps one image identity across every named clip and source rectangle.
func buildSprite(b *builder, node *Node, id string) widget.Widget {
	p := node.Props.(*SpriteProps)
	style := p.Style.resolve(b.theme())
	width, height := style.Width, style.Height
	if width <= 0 {
		width = 32
	}
	if height <= 0 {
		height = width
	}
	image := b.resolveImage(&p.image, width, height)
	if p.pose != nil && b.sampling != nil {
		return p.poseWidget(b, image, node.Key)
	}
	if clock := b.sampling; clock != nil && clock.layout != nil && image != nil && !image.IsAnimated() {
		// The slot dimensions never change when the atlas advances.
		return style.wrapOuter(b.theme(), widget.Painter{Width: width, Height: height, Paint: func(list *ui.DisplayList, r ui.Rect) {
			index := p.Frame
			if override := clock.animations[node.Key]; override.OverrideSprite {
				index = override.SpriteFrame
			} else if clip := p.selected; clip != nil {
				index = clip.Frames[0]
				if len(clip.Frames) > 1 {
					step := time.Duration(float64(time.Second) / float64(clip.FPS))
					elapsed := clock.sample(step*time.Duration(len(clip.Frames)), time.Duration(p.Elapsed)*time.Millisecond, clip.Loop, p.Paused, step)
					index, _ = clip.FrameAt(elapsed)
				}
			}
			list.DrawImageRegion(image, p.cell(image, index), r)
		}})
	}
	build := func(index int) widget.Widget {
		var content widget.Widget = widget.Container{Width: width, Height: height}
		if image != nil && !image.IsAnimated() {
			content = widget.Image{Source: image, Width: width, Height: height, SourceRect: p.cell(image, index)}
			if p.FlipX {
				content = widget.Transform{Matrix: ui.ScaleTransform(-1, 1), OriginX: .5, OriginY: .5, Child: content}
			}
		}
		return style.wrapOuter(b.theme(), content)
	}
	// Event clips have their own origin. Keep the base atlas and clock intact.
	if b.sampling != nil {
		if a := b.sampling.animations[node.Key]; a.OverrideSprite {
			return build(a.SpriteFrame)
		}
	}
	if p.selected == nil || len(p.selected.Frames) == 1 {
		frame := p.Frame
		if p.selected != nil {
			frame = p.selected.Frames[0]
		}
		return build(frame)
	}
	clip := p.selected
	step := time.Duration(float64(time.Second) / float64(clip.FPS))
	if b.sampling != nil {
		if recorder := b.sampling.layers; recorder != nil {
			atlas := ui.LayerAtlas{Columns: p.Columns, Rows: p.Rows, Frames: clip.Frames, Step: step, Offset: time.Duration(p.Elapsed) * time.Millisecond, Loop: clip.Loop}
			return style.wrapOuter(b.theme(), widget.Painter{Width: width, Height: height, Paint: func(list *ui.DisplayList, rect ui.Rect) {
				recorder.Atlas(list, rect, image, atlas)
			}})
		}
		elapsed := b.sampling.sample(step*time.Duration(len(clip.Frames)), time.Duration(p.Elapsed)*time.Millisecond, clip.Loop, p.Paused, step)
		return build(clip.Frames[min(int(elapsed/step), len(clip.Frames)-1)])
	}
	return widget.TimelineAnimation{Key: widget.Key(fmt.Sprintf("%p/%s/sprite", b.view, id)), PlaybackID: fmt.Sprintf("%d:%s%s", len(p.PlaybackID), p.PlaybackID, p.Clip), Duration: step * time.Duration(len(clip.Frames)), Elapsed: time.Duration(p.Elapsed) * time.Millisecond, Step: step, Loop: clip.Loop, Paused: p.Paused,
		Builder: func(elapsed time.Duration) widget.Widget {
			return build(clip.Frames[min(int(elapsed/step), len(clip.Frames)-1)])
		},
	}
}
