package woxview

import (
	"context"
	"image"
	"os"
	"runtime"
	"time"

	ui "wox/ui/runtime"
	"wox/ui/woxview/grain"
	"wox/util"
)

// The UI thread consumes results before expiry. Workers publish immutable
// rasters through buffered channels and never wait for a hidden window.
type drawingPreparation struct {
	ctx     context.Context
	cancel  context.CancelFunc
	pending *util.HashMap[imageCacheKey, preparedDrawing]
}

type preparedDrawing struct {
	palette drawingPalette
	ready   chan *ui.Image
}

var drawingWorkers = make(chan struct{}, min(3, max(1, runtime.GOMAXPROCS(0)-1)))

// DrawingSource pairs immutable artwork with the display and palette
// under which the host expects to render it.
type DrawingSource struct {
	Decoration *Decoration
	Props      BuildProps
}

// PrepareDrawings speculates only within unused theme headroom. The live
// cache reserves the actual bytes on adoption, just like a normal miss.
func (p *DecorationPainter) PrepareDrawings(sources ...DrawingSource) {
	c := &p.view.images
	remaining := 4 << 20
	if b := c.budget; b != nil {
		remaining = min(remaining, (b.Limit-b.Used())/2)
	}
	if remaining <= 0 || c.prepared != nil {
		return
	}
	// Bound bookkeeping as well as pixel storage for trees of tiny drawings.
	const maxJobs = 64
	var jobs []drawingJob
	for _, source := range sources {
		d, props := source.Decoration, source.Props
		if d == nil || p.backdrops[d].scene != nil {
			continue
		}
		for _, node := range d.drawings {
			if len(jobs) == maxJobs {
				break
			}
			a := node.Props.(*DrawingProps)
			plan := planDrawing(a, props.Theme, a.Style.resolve(props.Theme), props.DisplayScale)
			// A retained, fitted drawing already owns this node's slot.
			fittedKey := plan.key
			fittedKey.stack = node
			if plan.bytes() > remaining || c.entries[plan.key] != nil || c.entries[fittedKey] != nil {
				continue
			}
			if c.prepared == nil {
				ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
				c.prepared = &drawingPreparation{ctx: ctx, cancel: cancel, pending: util.NewHashMap[imageCacheKey, preparedDrawing]()}
			}
			if c.prepared.pending.Exist(plan.key) {
				continue
			}
			result := preparedDrawing{palette: plan.palette, ready: make(chan *ui.Image, 1)}
			remaining -= plan.bytes()
			c.prepared.pending.Store(plan.key, result)
			jobs = append(jobs, drawingJob{plan, result.ready})
		}
	}
	if len(jobs) == 0 {
		return
	}
	// The user may never select a result or expose a narrow query gap.
	// Canceling workers alone leaves unclaimed buffered images reachable
	// for the entire session. Expire them even if take is never called.
	context.AfterFunc(c.prepared.ctx, c.prepared.pending.Clear)
	queue := make(chan *drawingJob, len(jobs))
	for i := range jobs {
		queue <- &jobs[i]
	}
	close(queue)
	for i := 0; i < min(len(jobs), cap(drawingWorkers)); i++ {
		select {
		case drawingWorkers <- struct{}{}:
			go runDrawingJobs(c.prepared.ctx, queue)
		default:
			return
		}
	}
}

type drawingJob struct {
	plan  drawingPlan
	ready chan<- *ui.Image
}

// Bound concurrent scratch buffers across all mounts, even during rapid
// theme changes. The regular painter is always a nonblocking fallback.
func runDrawingJobs(ctx context.Context, jobs <-chan *drawingJob) {
	defer func() { <-drawingWorkers }()
	for job := range jobs {
		if ctx.Err() != nil {
			return
		}
		// Context startup dominates small tiles. Keep the accelerated compiler
		// opt-in for platform timing comparisons until startup can be amortized.
		if os.Getenv("WOX_EXPERIMENTAL_GPU_GRAIN") == "1" && !ui.SoftwareRenderingEnabled() {
			if img := job.plan.compileGrain(ctx); img != nil {
				job.ready <- img
				continue
			}
		}
		if ctx.Err() == nil {
			job.ready <- job.plan.render()
		}
	}
}

// Mixed paint order, clips and symbol definitions use the general renderer.
func (s drawingPlan) compileGrain(ctx context.Context) *ui.Image {
	p := s.props
	if len(p.Items) == 0 || !p.Repeat || len(p.ClipPath) > 0 || s.size != s.block {
		return nil
	}
	tile := grain.Tile{Width: s.size.X, Height: s.size.Y, LogicalWidth: p.Width, LogicalHeight: p.Height}
	for i := range p.Items {
		a := &p.Items[i]
		g := a.Grain
		if g == nil {
			return nil
		}
		c := a.Fill.resolve(s.palette.theme, s.palette.ink)
		tile.Layers = append(tile.Layers, grain.Layer{Seed: g.Seed, Count: g.Count, RGBA: [4]byte{c.R, c.G, c.B, c.A}, Width: float32(g.Width), Length: float32(g.Length), Angle: float32(g.Angle), Spread: float32(g.Spread)})
	}
	pixels := tile.Compile(ctx)
	if pixels == nil {
		return nil
	}
	img, _ := ui.NewImageFromPackedRGBA(&image.RGBA{Rect: image.Rectangle{Max: s.size}, Stride: s.size.X * 4, Pix: pixels})
	return img
}

func (p *drawingPreparation) close() {
	if p != nil {
		p.cancel()
		p.pending.Clear()
	}
}

// Never wait for a worker on the UI thread. Discard obsolete results on
// scale or palette changes, and relinquish any unused rasters on expiry.
func (p *drawingPreparation) take(plan drawingPlan) *ui.Image {
	if p == nil {
		return nil
	}
	if p.ctx.Err() != nil {
		p.close()
		return nil
	}
	e, ok := p.pending.LoadAndDelete(plan.key)
	if ok && e.palette == plan.palette {
		select {
		case img := <-e.ready:
			return img
		default:
		}
	}
	return nil
}
