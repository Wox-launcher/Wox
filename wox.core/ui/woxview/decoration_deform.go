package woxview

import (
	"image"
	"math"
	"slices"
	"time"

	"golang.org/x/image/vector"
	ui "wox/ui/runtime"
)

// Retain only small clips. The reservation covers every deformation in
// one scene, including padding in the final row of the texture.
const maxDeformAtlasBytes = 2 << 20

// Measure in source pixels so a shared image uses one tolerance for all fills.
const maxPoseShiftSquared = 0.5 * 0.5

// Compare the actual flattened vertices, including the rotating normals.
// A small displacement of a spine knot alone cannot bound tip movement.
func (p *PathDeformProps) samePose(a, b, width, height float32, grid image.Point) bool {
	if a == b {
		return true
	}
	if b == 0 || b == 1 {
		return false
	}
	var left, right [maxSpinePoints - 1]motionSegment
	from, to := p.curveAt(width, height, a, left[:]), p.curveAt(width, height, b, right[:])
	sx, sy := float32(grid.X)/width, float32(grid.Y)/height
	for _, layer := range p.Layers {
		for _, v := range layer.vertices {
			x, y := v.position(&from, height, sx, sy), v.position(&to, height, sx, sy)
			dx, dy := x.X-y.X, x.Y-y.Y
			if dx*dx+dy*dy > maxPoseShiftSquared {
				return false
			}
		}
	}
	return true
}

// Sample the authored clock, not a uniform progression through the spine.
// Repeated holds and reversed clips can refer to a previously drawn cell.
func (p *PathDeformProps) deformAtlas(w, h float32, grid image.Point, limit int) (ui.LayerAtlas, []float32) {
	t := p.Timeline
	if t == nil || t.Paused || t.Duration <= 0 || t.Duration > 16000 || grid.X <= 0 || grid.Y <= 0 || grid.X > 4096 || grid.Y > 4096 {
		return ui.LayerAtlas{}, nil
	}
	cells := min(64, limit/(grid.X*grid.Y*4))
	count := max(2, (t.Duration*60+999)/1000)
	vertices := 0
	for _, layer := range p.Layers {
		vertices += len(layer.vertices)
	}
	if cells < 1 || count*vertices > 1<<20 {
		return ui.LayerAtlas{}, nil
	}
	step := time.Duration(t.Duration) * time.Millisecond / time.Duration(count)
	a := ui.LayerAtlas{Step: step, Loop: t.Loop, Offset: time.Duration(t.Elapsed) * time.Millisecond}
	var poses []float32
	samples := count
	if !t.Loop {
		samples++
	}
	for i := range samples {
		var factors timelineFactors
		ms := (t.Duration*i + count/2) / count
		_, progress, _ := t.channels(p.Style, p.Progress, ms, &factors)
		cell := slices.Index(poses, progress)
		// Leave a stopped animation on its exact final pose.
		if cell < 0 && i > 0 && i < count {
			prev := a.Frames[i-1]
			if p.samePose(poses[prev], progress, w, h, grid) {
				cell = prev
			}
		}
		if cell < 0 {
			if len(poses) >= cells {
				return ui.LayerAtlas{}, nil
			}
			cell = len(poses)
			poses = append(poses, progress)
		}
		a.Frames = append(a.Frames, cell)
	}
	// A full-width first row can leave nearly a row of empty cells.
	// Pick the smallest allocation that fits both texture dimensions.
	best := cells + 1
	for cols := min(len(poses), 4096/grid.X); cols > 0; cols-- {
		rows := (len(poses) + cols - 1) / cols
		if rows*grid.Y > 4096 {
			break
		}
		if rows*cols < best {
			a.Columns, a.Rows = cols, rows
			best = rows * cols
			if best == len(poses) {
				break
			}
		}
	}
	if a.Columns == 0 {
		return ui.LayerAtlas{}, nil
	}
	return a, poses
}

// Both native backends consume the same row-major atlas and timeline.
// Rasterize directly into the backing store so no per-pose image survives.
func (b *builder) recordDeform(list *ui.DisplayList, rect ui.Rect, p *PathDeformProps, width, height float32, inks []image.Uniform) {
	grid := image.Pt(int(math.Ceil(float64(rect.Width*list.RasterScale))), int(math.Ceil(float64(rect.Height*list.RasterScale))))
	sample := b.sampling
	atlas, poses := p.deformAtlas(width, height, grid, maxDeformAtlasBytes-sample.deformBytes)
	bytes := atlas.Columns * atlas.Rows * grid.X * grid.Y * 4
	if len(poses) == 0 || !b.view.images.reserve(bytes) {
		sample.layers.Reject()
		return
	}
	sample.deformBytes += bytes
	pixels := image.NewRGBA(image.Rect(0, 0, grid.X*atlas.Columns, grid.Y*atlas.Rows))
	var raster vector.Rasterizer
	for i, progress := range poses {
		offset := pixels.PixOffset(i%atlas.Columns*grid.X, i/atlas.Columns*grid.Y)
		cell := image.RGBA{Pix: pixels.Pix[offset:], Stride: pixels.Stride, Rect: image.Rectangle{Max: grid}}
		p.draw(&raster, &cell, width, height, progress, inks)
	}
	img, _ := ui.NewImageFromPackedRGBA(pixels)
	sample.layers.Atlas(list, rect, img, atlas)
}
