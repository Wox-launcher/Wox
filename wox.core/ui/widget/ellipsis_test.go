package widget

import (
	"errors"
	"strings"
	"testing"
	"unicode"

	woxui "wox/ui/runtime"
)

type ellipsisTestMeasurer struct {
	fail bool
}

func (m ellipsisTestMeasurer) MeasureText(text string, style woxui.TextStyle) (woxui.TextMetrics, error) {
	if m.fail {
		return woxui.TextMetrics{}, errors.New("measure failed")
	}
	unit := max(style.Size/2, 1)
	width := float32(0)
	for _, r := range text {
		if r > unicode.MaxASCII && r != '…' {
			width += unit * 2
		} else {
			width += unit
		}
	}
	return woxui.TextMetrics{Size: woxui.Size{Width: width, Height: max(style.Size, 1)}}, nil
}

func TestEllipsizeMiddleShortAndMultilineAndErrors(t *testing.T) {
	measurer := ellipsisTestMeasurer{}
	style := woxui.TextStyle{Size: 10} // 5px per ASCII rune

	if got, truncated := EllipsizeMiddle(measurer, "/Users/alex/main.go", style, 200); truncated || got != "/Users/alex/main.go" {
		t.Fatalf("short path = (%q, %v), want unchanged and untruncated", got, truncated)
	}
	if got, truncated := EllipsizeMiddle(nil, "/Users/alex/main.go", style, 40); truncated || got != "/Users/alex/main.go" {
		t.Fatalf("nil measurer = (%q, %v), want unchanged", got, truncated)
	}
	if got, truncated := EllipsizeMiddle(ellipsisTestMeasurer{fail: true}, "/Users/alex/main.go", style, 40); truncated || got != "/Users/alex/main.go" {
		t.Fatalf("failing measurer = (%q, %v), want unchanged", got, truncated)
	}
	if got, truncated := EllipsizeMiddle(measurer, "first\nsecond", style, 100); !truncated || got != "first…" {
		t.Fatalf("multiline text = (%q, %v), want first line with ellipsis", got, truncated)
	}
	if got, truncated := EllipsizeMiddle(measurer, "too long", style, 5); !truncated || got != "…" {
		t.Fatalf("exact ellipsis width = (%q, %v), want ellipsis only", got, truncated)
	}
	if got, truncated := EllipsizeMiddle(measurer, "too long", style, 2); !truncated || got != "" {
		t.Fatalf("below ellipsis width = (%q, %v), want empty", got, truncated)
	}
}

func TestEllipsizeMiddlePreservesPathTrailingSegments(t *testing.T) {
	measurer := ellipsisTestMeasurer{}
	style := woxui.TextStyle{Size: 10} // 5px per ASCII rune

	unixPath := "/Users/qianlifeng/Projects/Wox/ci/main.go"
	got, truncated := EllipsizeMiddle(measurer, unixPath, style, 140) // 28 chars
	if !truncated {
		t.Fatal("expected Unix path to truncate at width 140")
	}
	if !strings.HasPrefix(got, "/Users/") || !strings.HasSuffix(got, "/Wox/ci/main.go") || !strings.Contains(got, "…") {
		t.Fatalf("unix middle ellipsis = %q, want prefix + trailing folders + filename", got)
	}
	if metrics, _ := measurer.MeasureText(got, style); metrics.Size.Width > 140 {
		t.Fatalf("unix middle ellipsis width = %v, want <= 140", metrics.Size.Width)
	}

	oneDriveA := `C:\Users\Alex\OneDrive - Very Long Organization Name\Projects\Client A\Contracts\proposal.docx`
	oneDriveB := `C:\Users\Alex\OneDrive - Very Long Organization Name\Projects\Client B\Archive\proposal.docx`
	gotA, truncA := EllipsizeMiddle(measurer, oneDriveA, style, 260) // 52 chars
	gotB, truncB := EllipsizeMiddle(measurer, oneDriveB, style, 260)
	if !truncA || !truncB {
		t.Fatal("expected OneDrive paths to truncate at width 260")
	}
	if !strings.HasPrefix(gotA, `C:\Users\`) || !strings.HasSuffix(gotA, `\Client A\Contracts\proposal.docx`) {
		t.Fatalf("OneDrive A = %q, want preserved Client A parent folders", gotA)
	}
	if !strings.HasPrefix(gotB, `C:\Users\`) || !strings.HasSuffix(gotB, `\Client B\Archive\proposal.docx`) {
		t.Fatalf("OneDrive B = %q, want preserved Client B parent folders", gotB)
	}
	if gotA == gotB {
		t.Fatalf("OneDrive paths collided after truncation: %q", gotA)
	}

	unc := `\\server\share\department\subproject\report.xlsx`
	gotUNC, truncUNC := EllipsizeMiddle(measurer, unc, style, 150) // 30 chars
	if !truncUNC || !strings.HasPrefix(gotUNC, `\\server`) || !strings.HasSuffix(gotUNC, `\report.xlsx`) {
		t.Fatalf("UNC path = (%q, %v), want preserved server prefix and filename", gotUNC, truncUNC)
	}

	folderTrailing := "/Users/qianlifeng/Projects/VeryLongFolderName/Subfolder/"
	gotFolder, truncFolder := EllipsizeMiddle(measurer, folderTrailing, style, 150)
	if !truncFolder || !strings.Contains(gotFolder, "…") || !strings.HasSuffix(gotFolder, "/Subfolder/") {
		t.Fatalf("trailing slash folder = (%q, %v), want trailing subfolder preserved", gotFolder, truncFolder)
	}
}

func TestEllipsizeMiddleGraphemeFallbackAndCJK(t *testing.T) {
	measurer := ellipsisTestMeasurer{}
	style := woxui.TextStyle{Size: 10}

	// Single oversized filename without internal separators falls back to grapheme middle split.
	longName := "very_long_filename_without_directory_separators.tar.gz"
	got, truncated := EllipsizeMiddle(measurer, longName, style, 110) // 22 chars
	if !truncated || !strings.HasPrefix(got, "very_") || !strings.HasSuffix(got, ".tar.gz") || !strings.Contains(got, "…") {
		t.Fatalf("oversized filename = (%q, %v), want start and extension preserved", got, truncated)
	}
	if metrics, _ := measurer.MeasureText(got, style); metrics.Size.Width > 110 {
		t.Fatalf("filename width = %v, want <= 110", metrics.Size.Width)
	}

	// Multi-rune emoji grapheme must never be split into partial runes.
	graphemePath := "A👩‍💻BCDEFGHIJKLMNOPQRSTUVWXYZ"
	gotWide, truncWide := EllipsizeMiddle(measurer, graphemePath, style, 110)
	if !truncWide || !strings.Contains(gotWide, "👩‍💻") {
		t.Fatalf("wide grapheme middle ellipsis = (%q, %v), want intact ZWJ emoji", gotWide, truncWide)
	}
	if metrics, _ := measurer.MeasureText(gotWide, style); metrics.Size.Width > 110 {
		t.Fatalf("wide grapheme width = %v, want <= 110", metrics.Size.Width)
	}
	gotNarrow, truncNarrow := EllipsizeMiddle(measurer, graphemePath, style, 60)
	if !truncNarrow || strings.ContainsRune(gotNarrow, '\u200d') || strings.ContainsRune(gotNarrow, '👩') || strings.ContainsRune(gotNarrow, '💻') {
		t.Fatalf("narrow grapheme middle ellipsis = (%q, %v), must drop ZWJ emoji as a single unit", gotNarrow, truncNarrow)
	}
	suffixEmoji := "ABCDEFGHIJKLMNOPQRSTUVWXYZ👩‍💻"
	gotSuffix, truncSuffix := EllipsizeMiddle(measurer, suffixEmoji, style, 80)
	if !truncSuffix || !strings.HasSuffix(gotSuffix, "👩‍💻") {
		t.Fatalf("suffix grapheme middle ellipsis = (%q, %v), want intact trailing ZWJ emoji", gotSuffix, truncSuffix)
	}

	// CJK path stays within width budget.
	cjkPath := `/Users/钱立峰/文档/非常长的项目名称/子目录/测试文件.docx`
	gotCJK, truncCJK := EllipsizeMiddle(measurer, cjkPath, style, 180)
	if !truncCJK || !strings.Contains(gotCJK, "…") || !strings.HasSuffix(gotCJK, "测试文件.docx") {
		t.Fatalf("CJK path = (%q, %v), want intact suffix and ellipsis", gotCJK, truncCJK)
	}
	if metrics, _ := measurer.MeasureText(gotCJK, style); metrics.Size.Width > 180 {
		t.Fatalf("CJK width = %v, want <= 180", metrics.Size.Width)
	}
}

func TestEllipsizeEnd(t *testing.T) {
	measurer := ellipsisTestMeasurer{}
	style := woxui.TextStyle{Size: 10} // 5px per ASCII rune

	if got, truncated := EllipsizeEnd(measurer, "short", style, 100); truncated || got != "short" {
		t.Fatalf("short text = (%q, %v), want unchanged", got, truncated)
	}
	if got, truncated := EllipsizeEnd(nil, "too long text", style, 20); truncated || got != "too long text" {
		t.Fatalf("nil measurer = (%q, %v), want unchanged", got, truncated)
	}
	if got, truncated := EllipsizeEnd(ellipsisTestMeasurer{fail: true}, "too long text", style, 20); truncated || got != "too long text" {
		t.Fatalf("failing measurer = (%q, %v), want unchanged", got, truncated)
	}
	if got, truncated := EllipsizeEnd(measurer, "first\nsecond", style, 100); !truncated || got != "first…" {
		t.Fatalf("multiline text = (%q, %v), want first line with ellipsis", got, truncated)
	}
	if got, truncated := EllipsizeEnd(measurer, "too long", style, 5); !truncated || got != "…" {
		t.Fatalf("exact ellipsis width = (%q, %v), want ellipsis only", got, truncated)
	}
	if got, truncated := EllipsizeEnd(measurer, "too long", style, 2); !truncated || got != "" {
		t.Fatalf("below ellipsis width = (%q, %v), want empty", got, truncated)
	}

	shellCmd := `Execute with zsh: __wox_selected_file_0='/Users/qianlifeng/Desktop/SilverRaster.md' echo "${_"`
	gotCmd, truncCmd := EllipsizeEnd(measurer, shellCmd, style, 160) // 32 chars
	if !truncCmd || !strings.HasPrefix(gotCmd, "Execute with zsh:") || !strings.HasSuffix(gotCmd, "…") {
		t.Fatalf("shell command = (%q, %v), want prefix and trailing ellipsis", gotCmd, truncCmd)
	}
	if metrics, _ := measurer.MeasureText(gotCmd, style); metrics.Size.Width > 160 {
		t.Fatalf("shell command width = %v, want <= 160", metrics.Size.Width)
	}

	gotEmoji, truncEmoji := EllipsizeEnd(measurer, "A👩‍💻BCDEF", style, 45)
	if !truncEmoji || gotEmoji != "A👩‍💻B…" {
		t.Fatalf("emoji end ellipsis = (%q, %v), want intact ZWJ emoji", gotEmoji, truncEmoji)
	}

	gotCJK, truncCJK := EllipsizeEnd(measurer, "中文内容非常长需要末尾省略", style, 55)
	if !truncCJK || !strings.HasSuffix(gotCJK, "…") {
		t.Fatalf("CJK end ellipsis = (%q, %v), want trailing ellipsis", gotCJK, truncCJK)
	}
	if metrics, _ := measurer.MeasureText(gotCJK, style); metrics.Size.Width > 55 {
		t.Fatalf("CJK end width = %v, want <= 55", metrics.Size.Width)
	}
}
