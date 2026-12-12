package pdfpreview

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

// Build a two-page fixture with known solid fills and different orientations.
func testDocument(t *testing.T) string {
	t.Helper()
	stream := func(color string) string {
		paint := color + " rg 0 0 220 220 re f\n"
		return fmt.Sprintf("<< /Length %d >>\nstream\n%sendstream", len(paint), paint)
	}
	objects := []string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Kids [3 0 R 4 0 R] /Count 2 >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 100 200] /Resources << >> /Contents 5 0 R >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 300 300] /CropBox [20 10 120 210] /Rotate 90 /Resources << >> /Contents 6 0 R >>",
		stream("1 0 0"), stream("0 0 1"),
	}
	var pdf bytes.Buffer
	pdf.WriteString("%PDF-1.4\n")
	offsets := make([]int, len(objects))
	for i, object := range objects {
		offsets[i] = pdf.Len()
		fmt.Fprintf(&pdf, "%d 0 obj\n%s\nendobj\n", i+1, object)
	}
	xref := pdf.Len()
	fmt.Fprintf(&pdf, "xref\n0 %d\n0000000000 65535 f \n", len(objects)+1)
	for _, off := range offsets {
		fmt.Fprintf(&pdf, "%010d 00000 n \n", off)
	}
	fmt.Fprintf(&pdf, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objects)+1, xref)
	path := filepath.Join(t.TempDir(), "两个页面 #1.pdf")
	if err := os.WriteFile(path, pdf.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestPDFPageRendering(t *testing.T) {
	if runtime.GOOS == "linux" {
		for _, tool := range []string{"pdfinfo", "pdftoppm"} {
			if _, err := exec.LookPath(tool); err != nil {
				t.Skip("Poppler utilities unavailable")
			}
		}
	}
	file := testDocument(t)
	for _, index := range []int{1, 2, 1} {
		img, count, err := Render(t.Context(), file, index)
		if err != nil || img == nil || count != 2 {
			t.Fatalf("page %d: count=%d err=%v", index, count, err)
		}
		w, h := img.Rect.Dx(), img.Rect.Dy()
		c := img.RGBAAt(w/2, h/2)
		if w > MaxEdge+1 || h > MaxEdge+1 || img.Stride != 4*w || c.A != 255 ||
			index == 1 && (w >= h || c.R < 200 || c.B > 40) || index == 2 && (w <= h || c.B < 200 || c.R > 40) {
			t.Fatalf("page %d: %dx%d color=%v", index, w, h, c)
		}
		// A centered, unscaled page still has the right center color but leaves white margins.
		for _, x := range []int{w / 100, w - 1 - w/100} {
			for _, y := range []int{h / 100, h - 1 - h/100} {
				if got := img.RGBAAt(x, y); got != c {
					t.Fatalf("page %d: pixel (%d,%d) = %v, want solid fill %v", index, x, y, got, c)
				}
			}
		}
	}
	if _, _, err := Render(t.Context(), file, 3); err == nil {
		t.Fatal("unexpected page three")
	}
}

func TestPDFPageCancellationAndLocalPaths(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, _, err := Render(ctx, testDocument(t), 1); err != context.Canceled {
		t.Fatal(err)
	}
	for _, path := range []string{"https://example.invalid/file.pdf", "relative.pdf", "file:///example.pdf"} {
		if _, _, err := Render(t.Context(), path, 1); err == nil {
			t.Fatalf("accepted %s", path)
		}
	}
}
