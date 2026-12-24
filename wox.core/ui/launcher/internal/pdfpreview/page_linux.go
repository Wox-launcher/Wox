package pdfpreview

import (
	"bytes"
	"context"
	"image"
	"image/draw"
	"image/png"
	"os"
	"os/exec"
	"strconv"
	"strings"
)

// Available checks both dependencies before offering a manual PDF preview.
func Available() bool {
	for _, tool := range []string{"pdfinfo", "pdftoppm"} {
		if _, err := exec.LookPath(tool); err != nil {
			return false
		}
	}
	return true
}

// Poppler utilities are optional system packages. Keep their input and output
// off disk and kill obsolete jobs on a selection change.
func render(ctx context.Context, path string, page int) (*image.RGBA, int, error) {
	info := exec.CommandContext(ctx, "pdfinfo", path)
	info.Env = append(os.Environ(), "LC_ALL=C")
	output, err := info.Output()
	if err != nil {
		return nil, 0, err
	}
	count := 0
	for _, line := range strings.Split(string(output), "\n") {
		if rest, ok := strings.CutPrefix(line, "Pages:"); ok {
			count, _ = strconv.Atoi(strings.TrimSpace(rest))
			break
		}
	}
	if page > count {
		return nil, 0, errPage
	}
	index := strconv.Itoa(page)
	cmd := exec.CommandContext(ctx, "pdftoppm", "-f", index, "-l", index, "-singlefile", "-scale-to", strconv.Itoa(MaxEdge), "-cropbox", "-png", path)
	data, err := cmd.Output()
	if err != nil {
		return nil, 0, err
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width > MaxEdge+1 || cfg.Height > MaxEdge+1 {
		return nil, 0, errPage
	}
	decoded, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, 0, err
	}
	if rgba, ok := decoded.(*image.RGBA); ok {
		return rgba, count, nil
	}
	rgba := image.NewRGBA(decoded.Bounds())
	draw.Draw(rgba, rgba.Bounds(), decoded, image.Point{}, draw.Src)
	return rgba, count, nil
}
