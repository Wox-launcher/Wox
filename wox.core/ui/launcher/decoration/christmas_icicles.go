package decoration

import (
	"image"
	"image/color"
	"math"

	ui "wox/ui/runtime"
)

const maxIcicleLength = 28 // Logical units at the default launcher density.

type icicle struct {
	offset, length, halfWidth, lean float64
}

// Cluster anchors follow the window width, while the spacing within each cluster
// follows UI density. The same tips stay attached to the snow as it grows.
var icicleClusters = [...]struct {
	anchor float64
	tips   []icicle
}{
	{0.09, []icicle{{-9, 14, 2.8, -0.4}, {0, 26, 3.8, 0.8}, {11, 12, 2.5, -0.3}}},
	{0.27, []icicle{{0, 13, 2.8, 0.4}}},
	{0.45, []icicle{{-12, 15, 3, -0.6}, {-2, maxIcicleLength, 4, 0.5}, {9, 17, 2.9, -0.4}, {18, 10, 2.4, 0.4}}},
	{0.64, []icicle{{-4, 12, 2.6, -0.4}, {6, 17, 3, 0.6}}},
	{0.81, []icicle{{-10, 15, 2.8, 0.5}, {0, 25, 3.5, -0.7}, {9, 11, 2.2, 0.2}}},
}

// Rasterize a translucent, faceted strip once at full length. Each tip has a
// flared snowy root, a bright side catching the light and a fine tapered point.
func winterIcicles(key winterBankKey) *ui.Image {
	if key.width <= 0 || key.scale <= 0 || key.density <= 0 {
		return nil
	}
	scale := float64(key.scale * key.density)
	width := int(math.Ceil(float64(key.width * key.scale)))
	height := int(math.Ceil(maxIcicleLength * scale))
	pixels := image.NewNRGBA(image.Rect(0, 0, width, height))
	// Leave the rounded corners and the thin ends of the snowbank clear.
	margin := float64(key.radius*key.scale) + 4*scale
	lastRight := margin
	for _, cluster := range icicleClusters {
		for _, tip := range cluster.tips {
			center := float64(width)*cluster.anchor + tip.offset*scale
			radius := tip.halfWidth * scale
			if center-radius < lastRight || center+radius > float64(width)-margin {
				continue
			}
			lastRight = center + radius
			length := tip.length / maxIcicleLength * float64(height)
			for y := 0; float64(y)+0.5 < length; y++ {
				v := (float64(y) + 0.5) / length
				half := radius * (1 - math.Sqrt(v))
				axis := center + tip.lean*scale*v
				for x := int(math.Floor(axis - half)); x < int(math.Ceil(axis+half)); x++ {
					left, right := max(float64(x), axis-half), min(float64(x+1), axis+half)
					coverage := right - left
					face := ((left+right)/2 - axis) / half
					glint := max(0, 1-math.Abs(face+0.47)/0.42)
					root := max(0, 1-6*v)
					alpha := coverage * (94 + 92*glint + 56*root)
					pixels.SetNRGBA(x, y, color.NRGBA{R: uint8(170 + 61*glint + 12*root), G: uint8(196 + 43*glint + 9*root), B: uint8(216 + 32*glint + 6*root), A: uint8(alpha)})
				}
			}
		}
	}
	layer, _ := ui.NewImage(pixels)
	return layer
}
