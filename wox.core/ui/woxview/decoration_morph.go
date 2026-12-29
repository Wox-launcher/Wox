package woxview

import (
	"image"
	"math"
	"time"

	"golang.org/x/image/vector"
	ui "wox/ui/runtime"
)

// For short, small morphs, reuse a strip of distinct poses instead of waking
// the entire window for each sample. The parent still animates its transforms.
func (b *builder) recordBitmapMorph(list *ui.DisplayList, r ui.Rect, ink ui.Color, p *MorphPathProps) {
	recorder := b.sampling.layers
	width, height := int(math.Ceil(float64(r.Width*list.RasterScale))), int(math.Ceil(float64(r.Height*list.RasterScale)))
	atlas, ok := morphAtlas(p, width, height)
	if !ok {
		recorder.Reject()
		return
	}
	size := width * height * atlas.Rows * 4
	if !b.view.images.reserve(size) {
		recorder.Reject()
		return
	}
	pixels := image.NewRGBA(image.Rect(0, 0, width, height*atlas.Rows))
	var raster vector.Rasterizer
	for i := 0; i < atlas.Rows; i++ {
		cell := image.Rect(0, i*height, width, (i+1)*height)
		rasterizeOutline(&raster, pixels, cell, ink, p.Keyframes[0].Path, p, float32(i)/float32(atlas.Rows-1))
	}
	// The scene owns the strip and returns its budget on release.
	img, _ := ui.NewImageFromPackedRGBA(pixels)
	recorder.Atlas(list, r, img, atlas)
}

// For two outlines each control point moves linearly with progress. Bound
// pose rounding to half a source pixel and reject oversized strips.
func morphAtlas(p *MorphPathProps, width, height int) (ui.LayerAtlas, bool) {
	t := p.Timeline
	if t == nil || t.Paused || t.Duration <= 0 || t.Duration > 16000 || len(p.Keyframes) != 2 || width <= 0 || height <= 0 || width > 4096 || height > 4096 {
		return ui.LayerAtlas{}, false
	}
	var travel float64
	for i, cmd := range p.Keyframes[0].Path {
		end := p.Keyframes[1].Path[i].Values
		for j := 0; j < len(end); j += 2 {
			travel = max(travel, math.Hypot((end[j]-cmd.Values[j])*float64(width), (end[j+1]-cmd.Values[j+1])*float64(height)))
		}
	}
	rows := max(2, 1+int(math.Ceil(travel)))
	if rows > 64 || height*rows > 4096 || 4*width*height*rows > 2<<20 {
		return ui.LayerAtlas{}, false
	}
	count := max(2, (t.Duration*60+999)/1000)
	duration := time.Duration(t.Duration) * time.Millisecond
	a := ui.LayerAtlas{Columns: 1, Rows: rows, Loop: t.Loop, Step: duration / time.Duration(count), Offset: time.Duration(t.Elapsed) * time.Millisecond}
	for i := 0; i < count; i++ {
		_, progress := t.interpolate(p.Style, p.Progress, t.Duration*i/count)
		a.Frames = append(a.Frames, int(math.Round(float64(progress)*float64(rows-1))))
	}
	if !t.Loop {
		_, progress := t.interpolate(p.Style, p.Progress, t.Duration)
		a.Frames = append(a.Frames, int(math.Round(float64(progress)*float64(rows-1))))
	}
	return a, true
}
