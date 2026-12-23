package desktopwidget

import (
	"testing"

	"github.com/stretchr/testify/require"
	ui "wox/ui/runtime"
	"wox/util/screen"
)

func TestSnapFrameEdgeAndCenterAlignment(t *testing.T) {
	cfg := DefaultSnapConfig(1)
	work := screen.Rect{X: 0, Y: 0, Width: 1440, Height: 900}
	anchor := ui.Rect{X: 100, Y: 100, Width: 240, Height: 120}

	// Left edge align (within 14px threshold).
	res := SnapFrame(ui.Rect{X: 108, Y: 300, Width: 240, Height: 120}, []ui.Rect{anchor}, work, cfg)
	require.True(t, res.SnappedX)
	require.False(t, res.SnappedY)
	require.Equal(t, float32(100), res.Rect.X)
	require.Len(t, res.Guides, 1)
	require.Equal(t, GuideAxisVertical, res.Guides[0].Axis)
	require.Equal(t, GuideKindAlign, res.Guides[0].Kind)
	require.Equal(t, float32(100), res.Guides[0].Pos)
	require.Equal(t, float32(100), res.Guides[0].Start)
	require.Equal(t, float32(420), res.Guides[0].End)

	// Right edge align with mixed card sizes (Small 240 vs Medium 360).
	// Anchor right = 340, moving right = 346 (offset +6) -> snaps to X = -20? Use anchor at 400.
	anchorWide := ui.Rect{X: 400, Y: 100, Width: 360, Height: 180} // right = 760
	res = SnapFrame(ui.Rect{X: 526, Y: 340, Width: 240, Height: 120}, []ui.Rect{anchorWide}, work, cfg)
	require.True(t, res.SnappedX)
	require.Equal(t, float32(520), res.Rect.X)
	require.Equal(t, float32(760), res.Guides[0].Pos)

	// Horizontal center align with mixed card sizes.
	// Anchor centerX = 400 + 180 = 580; Small width 240 -> centered X = 460.
	res = SnapFrame(ui.Rect{X: 467, Y: 360, Width: 240, Height: 120}, []ui.Rect{anchorWide}, work, cfg)
	require.True(t, res.SnappedX)
	require.Equal(t, float32(460), res.Rect.X)
	require.Equal(t, float32(580), res.Guides[0].Pos)

	// Top edge and vertical center align.
	res = SnapFrame(ui.Rect{X: 500, Y: 105, Width: 240, Height: 120}, []ui.Rect{anchor}, work, cfg)
	require.True(t, res.SnappedY)
	require.Equal(t, float32(100), res.Rect.Y)
	require.Equal(t, GuideAxisHorizontal, res.Guides[0].Axis)

	// Anchor centerY = 100 + 90 = 190; Small height 120 -> centered Y = 130.
	res = SnapFrame(ui.Rect{X: 900, Y: 136, Width: 240, Height: 120}, []ui.Rect{anchorWide}, work, cfg)
	require.True(t, res.SnappedY)
	require.Equal(t, float32(130), res.Rect.Y)
	require.Equal(t, float32(190), res.Guides[0].Pos)

	// Bottom edge align.
	res = SnapFrame(ui.Rect{X: 900, Y: 155, Width: 240, Height: 120}, []ui.Rect{anchorWide}, work, cfg)
	require.True(t, res.SnappedY)
	require.Equal(t, float32(160), res.Rect.Y)
	require.Equal(t, float32(280), res.Guides[0].Pos)
}

func TestSnapFrameNeighborGap(t *testing.T) {
	cfg := DefaultSnapConfig(1)
	work := screen.Rect{X: 0, Y: 0, Width: 1440, Height: 900}
	anchor := ui.Rect{X: 100, Y: 100, Width: 240, Height: 120} // right=340, bottom=220

	// Horizontal 12px gap to the right of anchor (340 + 12 = 352).
	res := SnapFrame(ui.Rect{X: 358, Y: 100, Width: 240, Height: 120}, []ui.Rect{anchor}, work, cfg)
	require.True(t, res.SnappedX)
	require.True(t, res.SnappedY)
	require.Equal(t, float32(352), res.Rect.X)
	require.Equal(t, float32(100), res.Rect.Y)
	var foundGap bool
	for _, g := range res.Guides {
		if g.Axis == GuideAxisVertical && g.Kind == GuideKindGap {
			foundGap = true
			require.Equal(t, float32(346), g.Pos)
		}
	}
	require.True(t, foundGap)

	// Vertical 12px gap below anchor (220 + 12 = 232).
	res = SnapFrame(ui.Rect{X: 100, Y: 238, Width: 240, Height: 120}, []ui.Rect{anchor}, work, cfg)
	require.True(t, res.SnappedY)
	require.Equal(t, float32(232), res.Rect.Y)
	foundGap = false
	for _, g := range res.Guides {
		if g.Axis == GuideAxisHorizontal && g.Kind == GuideKindGap {
			foundGap = true
			require.Equal(t, float32(226), g.Pos)
		}
	}
	require.True(t, foundGap)
}

func TestSnapFrameScreenMarginsAndNegativeOrigin(t *testing.T) {
	cfg := DefaultSnapConfig(1)
	// Secondary monitor placed to the left of primary with negative origin.
	work := screen.Rect{X: -1440, Y: -200, Width: 1440, Height: 900}

	// Left & top safe margins (-1440+16=-1424, -200+16=-184).
	res := SnapFrame(ui.Rect{X: -1418, Y: -178, Width: 240, Height: 120}, nil, work, cfg)
	require.True(t, res.SnappedX)
	require.True(t, res.SnappedY)
	require.Equal(t, float32(-1424), res.Rect.X)
	require.Equal(t, float32(-184), res.Rect.Y)
	require.Len(t, res.Guides, 2)
	require.Equal(t, GuideKindMargin, res.Guides[0].Kind)
	require.Equal(t, GuideKindMargin, res.Guides[1].Kind)

	// Right & bottom safe margins (0-16-240=-256, 700-16-120=564).
	res = SnapFrame(ui.Rect{X: -262, Y: 570, Width: 240, Height: 120}, nil, work, cfg)
	require.True(t, res.SnappedX)
	require.True(t, res.SnappedY)
	require.Equal(t, float32(-256), res.Rect.X)
	require.Equal(t, float32(564), res.Rect.Y)
}

func TestSnapFrameAntiOverlapRollback(t *testing.T) {
	cfg := DefaultSnapConfig(1)
	work := screen.Rect{X: 0, Y: 0, Width: 1440, Height: 900}
	anchor := ui.Rect{X: 100, Y: 100, Width: 240, Height: 120} // right=340, bottom=220

	// Moving card sits just 2px to the right of anchor (non-overlapping).
	// Its left edge (342) is within 14px of anchor.Right (340), which would create a 2px overlap.
	// Anti-overlap must reject snapping onto anchor.Right while keeping no overlap.
	res := SnapFrame(ui.Rect{X: 342, Y: 100, Width: 240, Height: 120}, []ui.Rect{anchor}, work, cfg)
	require.False(t, rectsOverlap(res.Rect, anchor))
}

func TestSnapFrameOutOfThresholdAndDensityScaling(t *testing.T) {
	work := screen.Rect{X: 0, Y: 0, Width: 1920, Height: 1080}
	anchor := ui.Rect{X: 100, Y: 100, Width: 240, Height: 120}

	// Out of threshold at 1x density (20px away > 14px).
	cfg1 := DefaultSnapConfig(1)
	res := SnapFrame(ui.Rect{X: 120, Y: 400, Width: 240, Height: 120}, []ui.Rect{anchor}, work, cfg1)
	require.False(t, res.SnappedX)
	require.False(t, res.SnappedY)
	require.Empty(t, res.Guides)

	// Same 20px offset snaps at 1.5x density (threshold = 21px).
	cfg15 := DefaultSnapConfig(1.5)
	res = SnapFrame(ui.Rect{X: 120, Y: 400, Width: 240, Height: 120}, []ui.Rect{anchor}, work, cfg15)
	require.True(t, res.SnappedX)
	require.Equal(t, float32(100), res.Rect.X)

	// Non-positive density clamps safely to 1x.
	cfgZero := DefaultSnapConfig(0)
	require.Equal(t, float32(SnapThreshold), cfgZero.Threshold)
	require.Equal(t, float32(SnapGap), cfgZero.Gap)
	require.Equal(t, float32(SnapScreenMargin), cfgZero.ScreenMargin)
}
