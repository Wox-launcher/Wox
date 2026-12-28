package woxview

import (
	"bytes"
	"strings"
	"testing"
)

// Adjacent translucent bands reveal gaps and double-painted edges at fractional scale.
func TestDrawingRects(t *testing.T) {
	const doc = `{"version":1,"root":{"type":"drawing","props":{"width":8,"height":8,"items":[
		{"kind":"rects","rects":[-1,0,4,8,3,0,5,8],"fill":"#ff000080"},
		{"kind":"rects","rects":[0,4,2,4,3,1,2,7],"fill":"#0000ff"}
	]}}}`
	p := mustParse(t, doc).Root.Props.(*DrawingProps)
	for _, density := range []float64{1, 1.25, 1.5, 2, 3} {
		d := drawingPainter{density: density}
		dst := d.render(p)
		for x := 0; x < dst.Rect.Dx(); x++ {
			if c := dst.RGBAAt(x, 0); c.A != 128 || c.R != 128 {
				t.Fatalf("scale %g x=%d seam: %v", density, x, c)
			}
		}
		if dst.RGBAAt(0, dst.Rect.Dy()-1).B != 255 || dst.RGBAAt(dst.Rect.Dx()/2, dst.Rect.Dy()-1).B != 255 {
			t.Fatalf("missing bars at %g", density)
		}
	}
}

// A compact input must still pay for every rectangle it paints.
func TestDrawingRectsLimits(t *testing.T) {
	for _, item := range []string{
		`"kind":"rects","rects":[]`,
		`"kind":"rects","rects":[0,0,1]`,
		`"kind":"rects","rects":[0,0,0,1]`,
		`"kind":"rects","rects":[0,0,1,-1]`,
		`"kind":"rects","rects":[4097,0,1,1]`,
		`"kind":"rects","rects":[0,0,1,1],"stroke":{"width":1}`,
		`"kind":"rects","rects":[0,0,1,1],"grain":{"count":1,"width":1}`,
		`"kind":"circle","radius":1,"rects":[0,0,1,1]`,
		`"kind":"rects","rects":[` + strings.Repeat("0,0,1,1,", maxDrawingRects) + "0,0,1,1]",
		`"kind":"rects","rects":[0,0,4096,4096,0,0,4096,4096]`,
	} {
		if _, err := Parse([]byte(`{"version":1,"root":{"type":"drawing","props":{"width":8,"height":8,"items":[{` + item + `}]}}}`)); err == nil {
			t.Errorf("accepted %.80s", item)
		}
	}
}

// Compare a densely marked drawing's cold raster with a retained draw.
func BenchmarkDrawingRects(b *testing.B) {
	item := DrawingItem{Kind: DrawingRects, Fill: Color{Value: "#3678ad"}}
	for i := range maxDrawingRects {
		x, y := float64(i%64), float64(i/64)
		item.Rects = append(item.Rects, x*4, y*2, 3, 1)
	}
	p := &DrawingProps{DrawingCanvas: DrawingCanvas{Width: 256, Height: 128, Items: []DrawingItem{item}}}
	tree, err := NewTree(&Node{Type: NodeDrawing, Props: p})
	if err != nil {
		b.Fatal(err)
	}
	for _, mode := range []string{"cold", "warm"} {
		b.Run(mode, func(b *testing.B) {
			v := builder{view: NewView(), props: BuildProps{DisplayScale: 2}}
			buildDrawing(&v, tree.Root, "")
			b.ReportAllocs()
			for b.Loop() {
				if mode == "cold" {
					v.view.images.releaseAll()
				}
				buildDrawing(&v, tree.Root, "")
			}
		})
	}
}

// The retained representation must match a normal document, including
// subpixel edges, negative origins, overlap order and clipping.
func TestDrawingPackedRects(t *testing.T) {
	const doc = `{"version":1,"root":{"type":"drawing","props":{"width":8,"height":8,"items":[
	  {"kind":"rects","fill":"#3678adff","rects":[-0.5,0,3,2,2.5,0,5.5,1]},
	  {"kind":"rects","fill":"#ff884488","rects":[2.5,0,1,1,6,0.5,2,4096]}]}}}`
	for _, input := range []string{doc, strings.Replace(doc, "5.5", "5.125", 1)} {
		full := mustParse(t, input).Root.Props.(*DrawingProps)
		dec, err := ParseDecoration([]byte(input))
		if err != nil {
			t.Fatal(err)
		}
		p := dec.tree.Root.Props.(*DrawingProps)
		if (len(p.packed) > 0) != (input == doc) || (len(p.Items) == 0) != (input == doc) || p.digest != full.digest || p.work != full.work {
			t.Fatal("bad representation, digest or work estimate")
		}
		for _, scale := range []float64{1, 1.25, 1.5, 2, 2.625, 3} {
			d := drawingPainter{density: scale}
			if !bytes.Equal(d.render(full).Pix, d.render(p).Pix) {
				t.Fatalf("changed pixels at %g", scale)
			}
		}
	}
}
