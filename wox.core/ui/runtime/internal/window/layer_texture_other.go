//go:build !darwin || !cgo

package window

// Renderers without a native layer store keep the portable image.
type layerTexture struct{}

func (*LayerScene) prepareTextures() {}
func (*layerTexture) close()         {}
