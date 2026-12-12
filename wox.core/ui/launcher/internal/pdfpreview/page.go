// Package pdfpreview renders just the requested local page on a worker thread.
package pdfpreview

import (
	"context"
	"errors"
	"image"
	"path/filepath"
	"time"
)

// MaxEdge caps the backing raster independently of the logical preview size.
const MaxEdge = 2048

var errPage = errors.New("unable to render PDF page")

// Render accepts one-based page numbers. Each call owns all native resources,
// so switching files never leaves a document handle inside the preview cache.
func Render(ctx context.Context, path string, page int) (*image.RGBA, int, error) {
	if !filepath.IsAbs(path) || page < 1 || page > 1<<31-1 {
		return nil, 0, errPage
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	if err := ctx.Err(); err != nil {
		return nil, 0, err
	}
	return render(ctx, path, page)
}
