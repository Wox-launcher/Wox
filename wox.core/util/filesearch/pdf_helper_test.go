package filesearch

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"wox/internal/selfexec"
)

func TestMain(m *testing.M) {
	if code, handled := selfexec.Dispatch(os.Args[1:], map[selfexec.Task]func() int{
		PDFExtractHelperTask:    func() int { return RunPDFExtractHelper(os.Stdin, os.Stdout) },
		ColumnCompactHelperTask: func() int { return RunColumnCompactHelper(os.Stdin, os.Stdout) },
	}); handled {
		os.Exit(code)
	}
	os.Exit(m.Run())
}

func TestPDFExtractHelperSubprocess(t *testing.T) {
	validPDF := writeContentTestPDF(t, "BT (Hello Wox PDF Helper) Tj ET")
	text, err := extractPDFTextViaHelper(context.Background(), validPDF, 256*1024)
	if err != nil {
		t.Fatalf("extractPDFTextViaHelper valid PDF failed: %v", err)
	}
	if !strings.Contains(text, "Hello Wox PDF Helper") {
		t.Fatalf("extracted text = %q, want Hello Wox PDF Helper", text)
	}

	truncated := filepath.Join("testdata", "unterminated_array.pdf")
	if text, err := extractPDFTextViaHelper(context.Background(), truncated, 256*1024); err != nil || text != "before" {
		t.Fatalf("truncated PDF: text=%q err=%v, want \"before\"", text, err)
	}

	missing := filepath.Join(t.TempDir(), "missing.pdf")
	if _, err := extractPDFTextViaHelper(context.Background(), missing, 256*1024); err == nil {
		t.Fatal("expected error for missing PDF")
	}
}
