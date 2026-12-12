package interactive

import (
	"strings"
	"testing"
)

// TestCommandTracker emits one independent record per command along with reported cwd.
func TestCommandTracker(t *testing.T) {
	var written strings.Builder
	var starts []CommandRecord
	var finishes []struct {
		record   CommandRecord
		exitCode int
		output   string
	}
	var startOffset int
	tracker := commandTracker{
		prefix: "\x1b]633;Wox;test;",
		cwd:    "/initial",
		onBegin: func() {
			startOffset = written.Len()
		},
		readOutput: func() string {
			return written.String()[startOffset:]
		},
		hooks: InteractiveHooks{
			OnCommandStart: func(rec CommandRecord) {
				starts = append(starts, rec)
			},
			OnCommandFinish: func(rec CommandRecord, exitCode int, vtOutput string) {
				finishes = append(finishes, struct {
					record   CommandRecord
					exitCode int
					output   string
				}{rec, exitCode, vtOutput})
			},
		},
	}
	write := func(segment []byte) bool {
		written.Write(segment)
		return true
	}

	tracker.observe([]byte("normal\x1b]633;Wox;other;start;ignore\a\x1b]633;Wo"), write)
	tracker.observe([]byte("x;test;cwd;/work/proj\a\x1b]633;Wox;test;start;echo hello; sleep 2"), write)
	if len(starts) != 0 {
		t.Fatal("accepted an incomplete command marker")
	}
	tracker.observe([]byte("\aordinary output"), write)
	if len(starts) != 1 || starts[0].Command != "echo hello; sleep 2" || starts[0].Directory != "/work/proj" {
		t.Fatalf("starts = %+v", starts)
	}
	tracker.observe([]byte(tracker.prefix+"end;1\x1b\\next prompt"), write)
	if len(finishes) != 1 || finishes[0].exitCode != 1 || finishes[0].output != "ordinary output" || finishes[0].record.ID != starts[0].ID {
		t.Fatalf("finishes = %+v", finishes)
	}

	tracker.observe([]byte(tracker.prefix+"cwd;/work/sub\a"+tracker.prefix+"start;echo second\asecond output"+tracker.prefix+"end;0\a"), write)
	if len(starts) != 2 || len(finishes) != 2 {
		t.Fatalf("expected 2 independent commands, got starts=%d finishes=%d", len(starts), len(finishes))
	}
	if starts[1].ID == starts[0].ID || starts[1].Command != "echo second" || starts[1].Directory != "/work/sub" {
		t.Fatalf("second command = %+v", starts[1])
	}
	if finishes[1].exitCode != 0 || finishes[1].output != "second output" {
		t.Fatalf("second finish = %+v", finishes[1])
	}
}
