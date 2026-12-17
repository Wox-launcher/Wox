package supervisor

import (
	"encoding/binary"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"unicode/utf16"
)

func TestParseGoCrashTraceNilPointerAndPathNormalization(t *testing.T) {
	raw := `panic: runtime error: invalid memory address or nil pointer dereference
[signal SIGSEGV: segmentation violation code=0x2 addr=0x0 pc=0x104a1b2c0]

goroutine 42 [running]:
wox/plugin/system/clipboard.(*ClipboardPlugin).HandleAction(0x14000123400, {0x105001120?, 0x14000567800?}, 0x14000999000)
	/Users/alice/Projects/Wox/wox.core/plugin/system/clipboard/clipboard.go:1163 +0x12c
wox/util/generic.(*Cache[go.shape.string]).Get(0x14000123400, {0x105001120, 0x8})
	/Users/alice/go/pkg/mod/github.com/pkg/errors@v0.9.1/errors.go:42 +0x44
custom/private.DoWork({0x14000abc000, 0x10}, "secret-arg")
	/Users/alice/secretdir/custom.go:88 +0x1c
runtime.gopanic({0x105123456?, 0x14000222000?})
	/usr/local/go/src/runtime/panic.go:770 +0x124
created by wox/plugin.(*Manager).RunQuery in goroutine 1
	/Users/alice/Projects/Wox/wox.core/plugin/manager.go:210 +0x3a0
`
	trace := ParseGoCrashTrace([]byte(raw), CrashTraceSourceGoCrashLog)
	if trace == nil {
		t.Fatal("expected non-nil trace")
	}
	if trace.Kind != CrashTraceKindRuntimeError || trace.ReasonRedacted {
		t.Fatalf("kind=%q redacted=%t, want %q/false", trace.Kind, trace.ReasonRedacted, CrashTraceKindRuntimeError)
	}
	if trace.Signal != "SIGSEGV" {
		t.Fatalf("signal = %q, want SIGSEGV", trace.Signal)
	}
	if trace.Reason != "runtime error: invalid memory address or nil pointer dereference" {
		t.Fatalf("reason = %q", trace.Reason)
	}
	if !regexp.MustCompile(`^[0-9a-f]{8}$`).MatchString(trace.Fingerprint) {
		t.Fatalf("fingerprint = %q, want 8 hex chars", trace.Fingerprint)
	}
	if len(trace.Goroutines) != 1 {
		t.Fatalf("goroutines = %d, want 1", len(trace.Goroutines))
	}
	g := trace.Goroutines[0]
	if g.ID != 42 || g.State != "running" {
		t.Fatalf("goroutine = %+v", g)
	}
	if len(g.Frames) != 4 {
		t.Fatalf("frames = %d, want 4", len(g.Frames))
	}
	wantFrames := []CrashStackFrame{
		{
			Function: "wox/plugin/system/clipboard.(*ClipboardPlugin).HandleAction",
			File:     "wox.core/plugin/system/clipboard/clipboard.go",
			Line:     1163,
			Offset:   "+0x12c",
		},
		{
			Function: "wox/util/generic.(*Cache[go.shape.string]).Get",
			File:     "pkg/mod/github.com/pkg/errors@v0.9.1/errors.go",
			Line:     42,
			Offset:   "+0x44",
		},
		{
			Function: "custom/private.DoWork",
			File:     "custom.go",
			Line:     88,
			Offset:   "+0x1c",
		},
		{
			Function: "runtime.gopanic",
			File:     "runtime/panic.go",
			Line:     770,
			Offset:   "+0x124",
		},
	}
	for i, want := range wantFrames {
		if g.Frames[i] != want {
			t.Fatalf("frame[%d] = %+v, want %+v", i, g.Frames[i], want)
		}
	}
	if g.CreatedBy == nil || g.CreatedBy.Function != "wox/plugin.(*Manager).RunQuery" || g.CreatedBy.File != "wox.core/plugin/manager.go" || g.CreatedBy.Line != 210 {
		t.Fatalf("createdBy = %+v", g.CreatedBy)
	}

	preview := FormatCrashTracePreview(trace, 10, "REDACTED")
	for _, forbidden := range []string{"alice", "secretdir", "secret-arg", "0x14000123400"} {
		if strings.Contains(preview, forbidden) {
			t.Fatalf("preview leaked %q:\n%s", forbidden, preview)
		}
	}
}

func TestParseGoCrashTraceSystemAndWERHeaders(t *testing.T) {
	systemTraceback := `panic: runtime error: index out of range [5] with length 3

goroutine 1 gp=0x15d06b37e1e0 m=0 mp=0x10280e380 [running]:
runtime.goPanicIndex(0x5, 0x3)
	/opt/homebrew/Cellar/go/1.26.2/libexec/src/runtime/panic.go:115 +0x70 fp=0x15d06b50ee90 sp=0x15d06b50ee50 pc=0x102722000
wox/ui/launcher.(*Launcher).UpdateResults(...)
	/Users/alice/Projects/Wox/wox.core/ui/launcher/launcher.go:382
main.main()
	/Users/alice/Projects/Wox/wox.core/main.go:9 +0x2c fp=0x15d06b50ef30 sp=0x15d06b50ef10 pc=0x10273ff9c

goroutine 2 gp=0x15d06b37e780 m=nil [force gc (idle)]:
runtime.gopark(0x0?, 0x0?, 0x0?, 0x0?, 0x0?)
	/opt/homebrew/Cellar/go/1.26.2/libexec/src/runtime/proc.go:462 +0xbc fp=0x15d06b3eaf90 sp=0x15d06b3eaf70 pc=0x102722f4c
`
	trace := ParseGoCrashTrace([]byte(systemTraceback), CrashTraceSourceGoCrashLog)
	if trace == nil {
		t.Fatal("expected non-nil trace for GOTRACEBACK=system/wer output")
	}
	if trace.Reason != "runtime error: index out of range [5] with length 3" {
		t.Fatalf("reason = %q", trace.Reason)
	}
	if len(trace.Goroutines) != 2 {
		t.Fatalf("goroutines = %d, want 2", len(trace.Goroutines))
	}
	if trace.Goroutines[0].ID != 1 || trace.Goroutines[0].State != "running" || len(trace.Goroutines[0].Frames) != 3 {
		t.Fatalf("goroutine[0] = %+v", trace.Goroutines[0])
	}
	if trace.Goroutines[0].Frames[1].File != "wox.core/ui/launcher/launcher.go" || trace.Goroutines[0].Frames[1].Line != 382 {
		t.Fatalf("inlined frame = %+v", trace.Goroutines[0].Frames[1])
	}
	if trace.Goroutines[1].ID != 2 || trace.Goroutines[1].State != "force gc (idle)" {
		t.Fatalf("goroutine[1] = %+v", trace.Goroutines[1])
	}

	ordinarySystemPanic := strings.Replace(systemTraceback, "panic: runtime error: index out of range [5] with length 3", "panic: user secret payload", 1)
	panicTrace := ParseGoCrashTrace([]byte(ordinarySystemPanic), CrashTraceSourceGoCrashLog)
	if panicTrace == nil || len(panicTrace.Goroutines) != 2 || len(panicTrace.Goroutines[0].Frames) != 3 {
		t.Fatalf("ordinary system panic did not preserve stack: %+v", panicTrace)
	}
	if panicTrace.Reason != "" || !panicTrace.ReasonRedacted {
		t.Fatalf("expected redacted reason, got reason=%q redacted=%t", panicTrace.Reason, panicTrace.ReasonRedacted)
	}
}

func TestParseGoCrashTraceStrictAllowlistRedactsForgedPrefixes(t *testing.T) {
	cases := []struct {
		name      string
		raw       string
		forbidden []string
		wantRed   bool
		wantKind  CrashTraceKind
		wantReas  string
	}{
		{
			name: "forged runtime error prefix",
			raw: `panic: runtime error: customer token ABC123

goroutine 1 gp=0x1 m=0 [running]:
main.run()
	/Users/alice/Projects/Wox/wox.core/main.go:185 +0x54
`,
			forbidden: []string{"customer", "ABC123", "alice"},
			wantRed:   true,
			wantKind:  CrashTraceKindPanic,
			wantReas:  "",
		},
		{
			name: "forged sync panic prefix",
			raw: `panic: sync: customer token XYZ789

goroutine 1 [running]:
main.run()
	/Users/alice/Projects/Wox/wox.core/main.go:185 +0x54
`,
			forbidden: []string{"customer", "XYZ789", "alice"},
			wantRed:   true,
			wantKind:  CrashTraceKindPanic,
			wantReas:  "",
		},
		{
			name: "forged fatal error prefix",
			raw: `fatal error: bad customer token QQQ111

goroutine 1 [running]:
main.run()
	/Users/alice/Projects/Wox/wox.core/main.go:185 +0x54
`,
			forbidden: []string{"customer", "QQQ111", "alice"},
			wantRed:   true,
			wantKind:  CrashTraceKindFatalError,
			wantReas:  "",
		},
		{
			name: "signal line with trailing secret",
			raw: `SIGSEGV: customer secret path /Users/alice

goroutine 1 [running]:
main.run()
	/Users/alice/Projects/Wox/wox.core/main.go:185 +0x54
`,
			forbidden: []string{"customer", "secret", "alice"},
			wantRed:   false,
			wantKind:  CrashTraceKindSignal,
			wantReas:  "SIGSEGV: segmentation violation",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			trace := ParseGoCrashTrace([]byte(tc.raw), CrashTraceSourceGoCrashLog)
			if trace == nil {
				t.Fatal("expected non-nil trace")
			}
			if trace.Kind != tc.wantKind || trace.Reason != tc.wantReas || trace.ReasonRedacted != tc.wantRed {
				t.Fatalf("got kind=%q reason=%q redacted=%t, want kind=%q reason=%q redacted=%t", trace.Kind, trace.Reason, trace.ReasonRedacted, tc.wantKind, tc.wantReas, tc.wantRed)
			}
			preview := FormatCrashTracePreview(trace, 10, "Message omitted for privacy")
			for _, f := range tc.forbidden {
				if strings.Contains(preview, f) || strings.Contains(trace.Reason, f) {
					t.Fatalf("leaked %q in trace=%+v preview=%s", f, trace, preview)
				}
			}
		})
	}

	// Dynamic type names in runtime errors must be normalized without echoing paths or types.
	dynamicTypeCases := []struct {
		msg        string
		wantReason string
	}{
		{"hash of unhashable type /Users/alice/private", "runtime error: hash of unhashable type"},
		{"comparing uncomparable type /Users/alice/secret", "runtime error: comparing uncomparable type"},
		{"interface conversion: interface {} is nil, not /Users/alice/secret", "runtime error: interface conversion (nil)"},
		{"interface conversion: /Users/alice is not /Users/bob: missing method Foo", "runtime error: interface conversion"},
	}
	for _, tc := range dynamicTypeCases {
		raw := fmt.Sprintf("panic: runtime error: %s\n\ngoroutine 1 [running]:\nmain.run()\n\t/Users/alice/Projects/Wox/wox.core/main.go:10 +0x10\n", tc.msg)
		trace := ParseGoCrashTrace([]byte(raw), CrashTraceSourceGoCrashLog)
		if trace == nil || trace.Reason != tc.wantReason || trace.ReasonRedacted {
			t.Fatalf("dynamic runtime error %q -> got %+v, want reason %q", tc.msg, trace, tc.wantReason)
		}
		summary := FormatCrashIssueSummary(CrashIncident{Version: "2.5.2", ExitCode: 2, Trace: trace}, "darwin", "arm64", "1s", 6, 850)
		for _, forbidden := range []string{"alice", "bob", "private", "secret"} {
			if strings.Contains(trace.Reason, forbidden) || strings.Contains(summary, forbidden) {
				t.Fatalf("leaked %q in reason=%q summary=%s", forbidden, trace.Reason, summary)
			}
		}
	}

	// Non-frame plain text inside a goroutine section must never become a stack frame.
	plainTextRaw := `panic: runtime error: integer divide by zero

goroutine 1 [running]:
main.run()
	/Users/alice/Projects/Wox/wox.core/main.go:10 +0x10
/Users/alice/secret.txt
foo bar(secret)
`
	plainTrace := ParseGoCrashTrace([]byte(plainTextRaw), CrashTraceSourceGoCrashLog)
	if plainTrace == nil || len(plainTrace.Goroutines) != 1 || len(plainTrace.Goroutines[0].Frames) != 1 {
		t.Fatalf("unexpected frames parsed from plain text: %+v", plainTrace)
	}

	// Legitimate purely numeric runtime error templates still pass through.
	for _, msg := range []string{
		"index out of range [5] with length 3",
		"slice bounds out of range [:10] with capacity 4",
		"cannot convert slice with length 5 to array or pointer to array with length 3",
	} {
		raw := fmt.Sprintf("panic: runtime error: %s\n\ngoroutine 1 [running]:\nmain.run()\n\t/Users/alice/Projects/Wox/wox.core/main.go:10 +0x10\n", msg)
		trace := ParseGoCrashTrace([]byte(raw), CrashTraceSourceGoCrashLog)
		if trace == nil || trace.ReasonRedacted || trace.Reason != "runtime error: "+msg {
			t.Fatalf("legitimate runtime error %q was altered/rejected: %+v", msg, trace)
		}
	}
}

func TestParseGoCrashTraceAllowlistedPanicAndGoroutineCap(t *testing.T) {
	var b strings.Builder
	b.WriteString("fatal error: concurrent map writes\n\n")
	for i := 1; i <= 12; i++ {
		state := "chan receive"
		file := "/usr/local/go/src/runtime/proc.go"
		if i == 10 {
			state = "running"
			file = "/Users/bob/Projects/Wox/wox.core/plugin/manager.go"
		}
		b.WriteString(fmt.Sprintf("goroutine %d [%s]:\n", i, state))
		b.WriteString(fmt.Sprintf("wox/plugin.step%d()\n\t%s:%d +0x10\n\n", i, file, 10+i))
	}

	trace := ParseGoCrashTrace([]byte(b.String()), CrashTraceSourceGoCrashLog)
	if trace == nil {
		t.Fatal("expected non-nil trace")
	}
	if trace.Kind != CrashTraceKindFatalError || trace.Reason != "fatal error: concurrent map writes" {
		t.Fatalf("unexpected kind/reason: %q / %q", trace.Kind, trace.Reason)
	}
	if !trace.Truncated {
		t.Fatal("expected truncated=true when >8 goroutines")
	}
	if len(trace.Goroutines) != maxCrashGoroutines {
		t.Fatalf("goroutines = %d, want %d", len(trace.Goroutines), maxCrashGoroutines)
	}
	foundRunning := false
	for _, g := range trace.Goroutines {
		if g.ID == 10 {
			foundRunning = true
		}
	}
	if !foundRunning {
		t.Fatal("expected running goroutine 10 to be prioritized")
	}

	stdlibTrace := ParseGoCrashTrace([]byte("panic: sync: negative WaitGroup counter\n\ngoroutine 1 [running]:\nsync.(*WaitGroup).Add(0x0, 0xffffffffffffffff)\n\t/usr/local/go/src/sync/waitgroup.go:62 +0xd0\n"), CrashTraceSourceGoCrashLog)
	if stdlibTrace == nil || stdlibTrace.Reason != "sync: negative WaitGroup counter" {
		t.Fatalf("unexpected stdlib panic trace: %+v", stdlibTrace)
	}
}

func TestReadLargeCrashLogAndSupervisorDeltaPreserveHeader(t *testing.T) {
	for _, tc := range []struct {
		name string
		eol  string
	}{
		{name: "LF", eol: "\n"},
		{name: "CRLF", eol: "\r\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			crashPath := filepath.Join(dir, "crash.log")

			var crashBuf strings.Builder
			crashBuf.WriteString("panic: runtime error: invalid memory address or nil pointer dereference" + tc.eol + tc.eol)
			crashBuf.WriteString("goroutine 1 gp=0x1 m=0 [running]:" + tc.eol)
			crashBuf.WriteString("wox/ui/launcher.(*Launcher).UpdateResults()" + tc.eol + "\t/Users/alice/Projects/Wox/wox.core/ui/launcher/launcher.go:382 +0x20" + tc.eol + tc.eol)
			for i := 2; crashBuf.Len() < 700*1024; i++ {
				crashBuf.WriteString(fmt.Sprintf("goroutine %d gp=0x%x m=nil [chan receive]:%sruntime.gopark()%s\t/usr/local/go/src/runtime/proc.go:462 +0xbc%s%s", i, i, tc.eol, tc.eol, tc.eol, tc.eol))
			}
			if err := os.WriteFile(crashPath, []byte(crashBuf.String()), 0600); err != nil {
				t.Fatal(err)
			}

			delta := readCrashLogDelta(crashPath, 0, maxCrashDeltaBytes)
			trace := ParseGoCrashTrace(delta, CrashTraceSourceGoCrashLog)
			if trace == nil || trace.Reason != "runtime error: invalid memory address or nil pointer dereference" {
				t.Fatalf("large crash.log lost header: %+v", trace)
			}
			if len(trace.Goroutines) == 0 || trace.Goroutines[0].Frames[0].File != "wox.core/ui/launcher/launcher.go" {
				t.Fatalf("large crash.log lost faulting goroutine: %+v", trace)
			}

			supPath := filepath.Join(dir, "supervisor.log")
			var supBuf strings.Builder
			for supBuf.Len() < 300*1024 {
				supBuf.WriteString("[SUPERVISOR] 2026-12-16 17:16:25 heartbeat ok" + tc.eol)
			}
			supBuf.WriteString(crashBuf.String())
			if err := os.WriteFile(supPath, []byte(supBuf.String()), 0600); err != nil {
				t.Fatal(err)
			}

			supDelta := readSupervisorLogCrashDelta(supPath, 0, maxCrashDeltaBytes)
			supTrace := ParseGoCrashTrace(supDelta, CrashTraceSourceGoStderr)
			if supTrace == nil || supTrace.Reason != "runtime error: invalid memory address or nil pointer dereference" {
				t.Fatalf("large supervisor.log lost crash header: %+v", supTrace)
			}
			if len(supTrace.Goroutines) == 0 || supTrace.Goroutines[0].Frames[0].File != "wox.core/ui/launcher/launcher.go" {
				t.Fatalf("large supervisor.log lost faulting goroutine: %+v", supTrace)
			}
		})
	}
}

func TestParseMacOSIPSTraceSanitization(t *testing.T) {
	ips := `{"app_name":"wox","timestamp":"2026-12-16 17:16:25.00 +0800","os_version":"macOS 15.1 (24B83)","pid":12345}
{
  "pid": 12345,
  "procPath": "/Users/alice/Applications/Wox.app/Contents/MacOS/wox",
  "osVersion": {"train": "macOS 15.1", "build": "24B83"},
  "asi": {"CoreFoundation": ["SENSITIVE USER PAYLOAD /Users/alice/secret.txt"]},
  "exception": {
    "type": "EXC_BAD_ACCESS",
    "signal": "SIGSEGV",
    "subtype": "KERN_INVALID_ADDRESS at 0x0000000000000018"
  },
  "faultingThread": 0,
  "threads": [
    {
      "triggered": true,
      "frames": [
        {
          "imageIndex": 0,
          "imageOffset": 123456,
          "symbol": "wox_handle_event",
          "symbolLocation": 64,
          "sourceFile": "/Users/alice/Projects/Wox/wox.core/ui/runtime/window_darwin.m",
          "sourceLine": 412
        },
        {
          "imageIndex": 1,
          "imageOffset": 4096,
          "symbol": "objc_msgSend",
          "symbolLocation": 32
        }
      ]
    }
  ],
  "usedImages": [
    {"name": "wox", "path": "/Users/alice/Applications/Wox.app/Contents/MacOS/wox"},
    {"name": "libobjc.A.dylib", "path": "/usr/lib/libobjc.A.dylib"}
  ]
}`
	trace := ParseMacOSIPSTrace([]byte(ips))
	if trace == nil {
		t.Fatal("expected non-nil IPS trace")
	}
	if trace.Source != CrashTraceSourceMacOSIPS || trace.Kind != CrashTraceKindNativeException {
		t.Fatalf("unexpected source/kind: %+v", trace)
	}
	if trace.Signal != "SIGSEGV" || trace.OSVersion != "macOS 15.1 (24B83)" {
		t.Fatalf("unexpected signal/osVersion: %+v", trace)
	}
	if trace.Reason != "EXC_BAD_ACCESS / SIGSEGV / KERN_INVALID_ADDRESS" {
		t.Fatalf("reason = %q", trace.Reason)
	}
	if len(trace.Frames) != 2 {
		t.Fatalf("frames = %d, want 2", len(trace.Frames))
	}
	if trace.Frames[0].Image != "wox" || trace.Frames[0].Function != "wox_handle_event" || trace.Frames[0].File != "wox.core/ui/runtime/window_darwin.m" || trace.Frames[0].Line != 412 || trace.Frames[0].Offset != "+0x40" {
		t.Fatalf("frame[0] = %+v", trace.Frames[0])
	}
	preview := FormatCrashTracePreview(trace, 10, "REDACTED")
	for _, forbidden := range []string{"alice", "SENSITIVE", "secret.txt", "0x0000000000000018"} {
		if strings.Contains(preview, forbidden) {
			t.Fatalf("preview leaked %q:\n%s", forbidden, preview)
		}
	}
}

func TestParseWindowsMinidumpTraceMultiFrameAndScanFallback(t *testing.T) {
	writeMinidump := func(t *testing.T, useFPChain bool) string {
		t.Helper()
		dir := t.TempDir()
		dumpPath := filepath.Join(dir, "test.dmp")

		encodeUTF16Str := func(s string) []byte {
			u16 := utf16.Encode([]rune(s))
			out := make([]byte, 4+len(u16)*2)
			binary.LittleEndian.PutUint32(out[0:4], uint32(len(u16)*2))
			for i, v := range u16 {
				binary.LittleEndian.PutUint16(out[4+i*2:4+i*2+2], v)
			}
			return out
		}

		mod1Str := encodeUTF16Str(`C:\Windows\System32\ntdll.dll`)
		mod2Str := encodeUTF16Str(`C:\Windows\System32\KERNELBASE.dll`)
		mod3Str := encodeUTF16Str(`C:\Users\alice\AppData\Local\Wox\wox.exe`)

		const (
			dirOffset     = 32
			excOffset     = 32 + 4*12
			sysOffset     = excOffset + 168
			modOffset     = sysOffset + 56
			threadOffset  = modOffset + 4 + 3*108
			ctxOffset     = threadOffset + 4 + 48
			stackOffset   = ctxOffset + 1232
			stackSize     = 128
			strBaseOffset = stackOffset + stackSize

			ntdllBase      = uint64(0x7FFA10000000)
			kernelBaseAddr = uint64(0x7FFA20000000)
			woxBase        = uint64(0x7FF700000000)
			stackVA        = uint64(0x0000005000001000)
		)

		str1Off := strBaseOffset
		str2Off := str1Off + len(mod1Str)
		str3Off := str2Off + len(mod2Str)
		buf := make([]byte, str3Off+len(mod3Str))

		copy(buf[0:4], "MDMP")
		binary.LittleEndian.PutUint32(buf[8:12], 4)
		binary.LittleEndian.PutUint32(buf[12:16], dirOffset)

		putDir := func(idx int, st uint32, sz, rva int) {
			off := dirOffset + idx*12
			binary.LittleEndian.PutUint32(buf[off:off+4], st)
			binary.LittleEndian.PutUint32(buf[off+4:off+8], uint32(sz))
			binary.LittleEndian.PutUint32(buf[off+8:off+12], uint32(rva))
		}
		putDir(0, 6, 168, excOffset)
		putDir(1, 7, 56, sysOffset)
		putDir(2, 4, 4+3*108, modOffset)
		putDir(3, 3, 4+48, threadOffset)

		// ExceptionStream
		binary.LittleEndian.PutUint32(buf[excOffset:excOffset+4], 777)
		binary.LittleEndian.PutUint32(buf[excOffset+8:excOffset+12], 0xC0000005)
		binary.LittleEndian.PutUint64(buf[excOffset+24:excOffset+32], ntdllBase+0x1234)
		binary.LittleEndian.PutUint32(buf[excOffset+160:excOffset+164], 1232)
		binary.LittleEndian.PutUint32(buf[excOffset+164:excOffset+168], ctxOffset)

		// SystemInfoStream (AMD64, Windows 10.0.22631)
		binary.LittleEndian.PutUint16(buf[sysOffset:sysOffset+2], 9)
		binary.LittleEndian.PutUint32(buf[sysOffset+8:sysOffset+12], 10)
		binary.LittleEndian.PutUint32(buf[sysOffset+12:sysOffset+16], 0)
		binary.LittleEndian.PutUint32(buf[sysOffset+16:sysOffset+20], 22631)

		// ModuleListStream
		binary.LittleEndian.PutUint32(buf[modOffset:modOffset+4], 3)
		putMod := func(idx int, base uint64, size uint32, nameRVA int) {
			rec := modOffset + 4 + idx*108
			binary.LittleEndian.PutUint64(buf[rec:rec+8], base)
			binary.LittleEndian.PutUint32(buf[rec+8:rec+12], size)
			binary.LittleEndian.PutUint32(buf[rec+24:rec+28], uint32(nameRVA))
		}
		putMod(0, ntdllBase, 0x20000, str1Off)
		putMod(1, kernelBaseAddr, 0x20000, str2Off)
		putMod(2, woxBase, 0x20000, str3Off)

		// ThreadListStream
		binary.LittleEndian.PutUint32(buf[threadOffset:threadOffset+4], 1)
		tr := threadOffset + 4
		binary.LittleEndian.PutUint32(buf[tr:tr+4], 777)
		binary.LittleEndian.PutUint64(buf[tr+24:tr+32], stackVA)
		binary.LittleEndian.PutUint32(buf[tr+32:tr+36], stackSize)
		binary.LittleEndian.PutUint32(buf[tr+36:tr+40], stackOffset)

		// AMD64 CONTEXT (Rsp=152, Rbp=160, Rip=248)
		binary.LittleEndian.PutUint64(buf[ctxOffset+152:ctxOffset+160], stackVA)
		binary.LittleEndian.PutUint64(buf[ctxOffset+248:ctxOffset+256], ntdllBase+0x1234)
		if useFPChain {
			binary.LittleEndian.PutUint64(buf[ctxOffset+160:ctxOffset+168], stackVA+16)
			// Frame 1 at stackVA+16: nextFP=stackVA+48, retAddr=KERNELBASE+0x5678
			binary.LittleEndian.PutUint64(buf[stackOffset+16:stackOffset+24], stackVA+48)
			binary.LittleEndian.PutUint64(buf[stackOffset+24:stackOffset+32], kernelBaseAddr+0x5678)
			// Frame 2 at stackVA+48: nextFP=0, retAddr=wox.exe+0x9abc
			binary.LittleEndian.PutUint64(buf[stackOffset+48:stackOffset+56], 0)
			binary.LittleEndian.PutUint64(buf[stackOffset+56:stackOffset+64], woxBase+0x9abc)
		} else {
			// Broken Rbp (FPO), return addresses sit on stack slots
			binary.LittleEndian.PutUint64(buf[ctxOffset+160:ctxOffset+168], 0)
			binary.LittleEndian.PutUint64(buf[stackOffset+16:stackOffset+24], kernelBaseAddr+0x5678)
			binary.LittleEndian.PutUint64(buf[stackOffset+40:stackOffset+48], woxBase+0x9abc)
		}

		copy(buf[str1Off:], mod1Str)
		copy(buf[str2Off:], mod2Str)
		copy(buf[str3Off:], mod3Str)
		if err := os.WriteFile(dumpPath, buf, 0600); err != nil {
			t.Fatal(err)
		}
		return dumpPath
	}

	fpTrace := ParseWindowsMinidumpTrace(writeMinidump(t, true))
	scanTrace := ParseWindowsMinidumpTrace(writeMinidump(t, false))
	for _, tc := range []struct {
		name         string
		trace        *CrashTrace
		wantInferred bool
	}{
		{"FP", fpTrace, false},
		{"Scan", scanTrace, true},
	} {
		trace := tc.trace
		if trace == nil {
			t.Fatalf("%s: expected non-nil minidump trace", tc.name)
		}
		if trace.OSVersion != "Windows 10.0.22631" {
			t.Fatalf("%s: osVersion = %q", tc.name, trace.OSVersion)
		}
		if trace.Reason != "EXCEPTION_ACCESS_VIOLATION (0xC0000005)" {
			t.Fatalf("%s: reason = %q", tc.name, trace.Reason)
		}
		if len(trace.Frames) != 3 {
			t.Fatalf("%s: frames = %+v, want 3", tc.name, trace.Frames)
		}
		if trace.Frames[0].Image != "ntdll.dll" || trace.Frames[1].Image != "KERNELBASE.dll" || trace.Frames[2].Image != "wox.exe" || trace.Frames[2].Offset != "+0x9abc" {
			t.Fatalf("%s: unexpected frames = %+v", tc.name, trace.Frames)
		}
		if trace.Frames[0].Inferred || trace.Frames[1].Inferred != tc.wantInferred || trace.Frames[2].Inferred != tc.wantInferred {
			t.Fatalf("%s: unexpected inferred flags = %+v", tc.name, trace.Frames)
		}
		preview := FormatCrashTracePreview(trace, 10, "REDACTED")
		if strings.Contains(preview, "alice") || strings.Contains(preview, "AppData") {
			t.Fatalf("preview leaked path:\n%s", preview)
		}
	}

	// Stack-scanned inferred frames must not alter the crash fingerprint.
	if scanTrace.Fingerprint == "" || scanTrace.Fingerprint == fpTrace.Fingerprint {
		t.Fatalf("unexpected fingerprint comparison: fp=%q scan=%q", fpTrace.Fingerprint, scanTrace.Fingerprint)
	}
	inferredOnly := &CrashTrace{
		Source: CrashTraceSourceWindowsMinidump,
		Kind:   CrashTraceKindNativeException,
		Reason: scanTrace.Reason,
		Frames: []CrashStackFrame{scanTrace.Frames[0], {Image: "other.dll", Offset: "+0x1234", Inferred: true}},
	}
	if got := SanitizeCrashTrace(inferredOnly).Fingerprint; got != scanTrace.Fingerprint {
		t.Fatalf("inferred frame changed fingerprint: got %q, want %q", got, scanTrace.Fingerprint)
	}
}

func TestParseWindowsMinidumpCorruptedRegistersNoPanic(t *testing.T) {
	dir := t.TempDir()
	dumpPath := filepath.Join(dir, "corrupt.dmp")

	const (
		dirOffset    = 32
		excOffset    = 32 + 2*12
		threadOffset = excOffset + 168
		ctxOffset    = threadOffset + 4 + 48
		stackOffset  = ctxOffset + 1232
		stackSize    = 64
	)
	buf := make([]byte, stackOffset+stackSize)
	copy(buf[0:4], "MDMP")
	binary.LittleEndian.PutUint32(buf[8:12], 2)
	binary.LittleEndian.PutUint32(buf[12:16], dirOffset)

	binary.LittleEndian.PutUint32(buf[dirOffset:dirOffset+4], 6)
	binary.LittleEndian.PutUint32(buf[dirOffset+4:dirOffset+8], 168)
	binary.LittleEndian.PutUint32(buf[dirOffset+8:dirOffset+12], excOffset)

	binary.LittleEndian.PutUint32(buf[dirOffset+12:dirOffset+16], 3)
	binary.LittleEndian.PutUint32(buf[dirOffset+16:dirOffset+20], 4+48)
	binary.LittleEndian.PutUint32(buf[dirOffset+20:dirOffset+24], threadOffset)

	binary.LittleEndian.PutUint32(buf[excOffset:excOffset+4], 1)
	binary.LittleEndian.PutUint32(buf[excOffset+8:excOffset+12], 0xC0000005)
	binary.LittleEndian.PutUint64(buf[excOffset+24:excOffset+32], math.MaxUint64-4)
	binary.LittleEndian.PutUint32(buf[excOffset+160:excOffset+164], 1232)
	binary.LittleEndian.PutUint32(buf[excOffset+164:excOffset+168], ctxOffset)

	binary.LittleEndian.PutUint32(buf[threadOffset:threadOffset+4], 1)
	tr := threadOffset + 4
	binary.LittleEndian.PutUint32(buf[tr:tr+4], 1)
	binary.LittleEndian.PutUint64(buf[tr+24:tr+32], math.MaxUint64-8)
	binary.LittleEndian.PutUint32(buf[tr+32:tr+36], stackSize)
	binary.LittleEndian.PutUint32(buf[tr+36:tr+40], stackOffset)

	binary.LittleEndian.PutUint64(buf[ctxOffset+152:ctxOffset+160], math.MaxUint64-2) // Rsp
	binary.LittleEndian.PutUint64(buf[ctxOffset+160:ctxOffset+168], math.MaxUint64-4) // Rbp
	binary.LittleEndian.PutUint64(buf[ctxOffset+248:ctxOffset+256], math.MaxUint64-1) // Rip

	if err := os.WriteFile(dumpPath, buf, 0600); err != nil {
		t.Fatal(err)
	}
	trace := ParseWindowsMinidumpTrace(dumpPath)
	if trace == nil || trace.Reason != "EXCEPTION_ACCESS_VIOLATION (0xC0000005)" {
		t.Fatalf("unexpected trace from corrupted minidump: %+v", trace)
	}
}

func TestCrashFingerprintStabilityAndSanitizer(t *testing.T) {
	t1 := ParseGoCrashTrace([]byte(`panic: runtime error: index out of range [3] with length 2

goroutine 1 [running]:
runtime.goPanicIndex(0x3, 0x2)
	/usr/local/go/src/runtime/panic.go:115 +0x70
wox/ui/launcher.(*Launcher).UpdateResults()
	/Users/alice/Projects/Wox/wox.core/ui/launcher/launcher.go:382 +0x20
wox/plugin.(*Manager).Query()
	/Users/alice/Projects/Wox/wox.core/plugin/manager.go:215 +0x10
`), CrashTraceSourceGoCrashLog)
	t2 := ParseGoCrashTrace([]byte(`panic: runtime error: index out of range [9] with length 2

goroutine 7 [running]:
runtime.goPanicIndex(0x9, 0x2)
	/usr/local/go/src/runtime/panic.go:115 +0x70
wox/ui/launcher.(*Launcher).UpdateResults()
	/Users/bob/Wox/wox.core/ui/launcher/launcher.go:410 +0x24
wox/plugin.(*Manager).Query()
	/Users/bob/Wox/wox.core/plugin/manager.go:220 +0x14
`), CrashTraceSourceGoCrashLog)
	t3 := ParseGoCrashTrace([]byte(`panic: runtime error: index out of range [3] with length 2

goroutine 1 [running]:
wox/plugin/system/clipboard.(*ClipboardPlugin).Query()
	/Users/alice/Projects/Wox/wox.core/plugin/system/clipboard/clipboard.go:100 +0x20
`), CrashTraceSourceGoCrashLog)

	if t1.Fingerprint == "" || t1.Fingerprint != t2.Fingerprint {
		t.Fatalf("expected identical fingerprint across line/index shifts: t1=%q t2=%q", t1.Fingerprint, t2.Fingerprint)
	}
	if t1.Fingerprint == t3.Fingerprint {
		t.Fatalf("expected different fingerprint for different function: %q", t1.Fingerprint)
	}
}

func TestSanitizeCrashTraceRejectsAdversarialFields(t *testing.T) {
	dirty := &CrashTrace{
		Source:      CrashTraceSourceGoCrashLog,
		Kind:        CrashTraceKindPanic,
		Fingerprint: "forged-secret-fp",
		Reason:      "secret /Users/alice/token",
		Signal:      "SIGSEGV; rm -rf /",
		GoVersion:   "go1.25 /Users/alice",
		OSVersion:   "macOS\nsecret",
		Goroutines: []CrashGoroutine{
			{
				ID:    -5,
				State: "running; secret",
				Frames: []CrashStackFrame{
					{
						Function: `main.fn("secret")`,
						File:     "/Users/alice/Documents/secret.go",
						Line:     -10,
						Offset:   "+0x12;bad",
						Image:    "/Users/alice/wox",
					},
				},
			},
		},
	}
	clean := SanitizeCrashTrace(dirty)
	if clean == nil {
		t.Fatal("expected sanitized trace")
	}
	if clean.Reason != "" || !clean.ReasonRedacted {
		t.Fatalf("expected empty redacted reason, got reason=%q redacted=%t", clean.Reason, clean.ReasonRedacted)
	}
	if clean.Fingerprint == "forged-secret-fp" || len(clean.Fingerprint) != 8 {
		t.Fatalf("expected recomputed 8-char fingerprint, got %q", clean.Fingerprint)
	}
	if clean.Signal != "" || clean.GoVersion != "" || clean.OSVersion != "" {
		t.Fatalf("metadata not stripped: %+v", clean)
	}
	frame := clean.Goroutines[0].Frames[0]
	if frame.Function != "" || frame.File != "secret.go" || frame.Line != 0 || frame.Offset != "" || frame.Image != "wox" {
		t.Fatalf("frame not sanitized: %+v", frame)
	}
	if SanitizeCrashTrace(&CrashTrace{Source: "unknown", Kind: CrashTraceKindPanic}) != nil {
		t.Fatal("expected unknown source to be rejected")
	}

	// Verify Go symbol validation rejects path-like Function values and invalid Signal names.
	pathFnTrace := SanitizeCrashTrace(&CrashTrace{
		Source: CrashTraceSourceGoCrashLog,
		Kind:   CrashTraceKindPanic,
		Signal: "SIGFAKE",
		Goroutines: []CrashGoroutine{
			{
				ID:    1,
				State: "running",
				Frames: []CrashStackFrame{
					{Function: "/Users/alice/customer-token", File: "main.go", Line: 123},
					{Function: "wox/main.run", File: "wox.core/main.go", Line: 10},
				},
			},
		},
	})
	if pathFnTrace == nil || pathFnTrace.Signal != "" || len(pathFnTrace.Goroutines[0].Frames) != 2 || pathFnTrace.Goroutines[0].Frames[0].Function != "" || pathFnTrace.Goroutines[0].Frames[1].Function != "wox/main.run" {
		t.Fatalf("expected path-like function and SIGFAKE to be stripped: %+v", pathFnTrace)
	}
}

func TestParseGoCrashTraceMultilinePanicInjectionAndWindowsException(t *testing.T) {
	// P1: multiline panic payload containing forged goroutine/created-by lines before Go's blank line.
	multiline := "panic: bad\ngoroutine 9 [running]:\ncreated by /Users/alice/customer-token\nmain.go:123\n\ngoroutine 1 gp=0x1 m=0 [running]:\nwox/ui/launcher.(*Launcher).UpdateResults()\n\t/Users/alice/Projects/Wox/wox.core/ui/launcher/launcher.go:382 +0x20\n"
	trace := ParseGoCrashTrace([]byte(multiline), CrashTraceSourceGoCrashLog)
	if trace == nil {
		t.Fatal("expected non-nil trace")
	}
	if len(trace.Goroutines) != 1 || trace.Goroutines[0].ID != 1 {
		t.Fatalf("forged goroutine leaked or displaced real goroutine: %+v", trace.Goroutines)
	}
	preview := FormatCrashTracePreview(trace, 10, "REDACTED")
	summary := FormatCrashIssueSummary(CrashIncident{Version: "2.5.2", ExitCode: 2, Trace: trace}, "darwin", "arm64", "1s", 6, 850)
	for _, forbidden := range []string{"alice", "customer-token", "main.go:123"} {
		if strings.Contains(preview, forbidden) || strings.Contains(summary, forbidden) {
			t.Fatalf("leaked %q in preview/summary:\n%s\n%s", forbidden, preview, summary)
		}
	}

	// P2: Windows Go runtime native exception log ("Exception 0xc0000005 ...").
	winExc := "Exception 0xc0000005 0x0 0x0 0x7ff712345678\r\nPC=0x7ff712345678\r\n\r\ngoroutine 1 gp=0x1 m=0 [running]:\r\nwox/ui/runtime.Render()\r\n\tC:\\Users\\alice\\Projects\\Wox\\wox.core\\ui\\runtime\\render.go:55 +0x10\r\n"
	winTrace := ParseGoCrashTrace([]byte(winExc), CrashTraceSourceGoStderr)
	if winTrace == nil {
		t.Fatal("expected non-nil Windows exception trace")
	}
	if winTrace.Kind != CrashTraceKindNativeException || winTrace.Reason != "EXCEPTION_ACCESS_VIOLATION (0xC0000005)" {
		t.Fatalf("unexpected Windows exception kind/reason: %+v", winTrace)
	}
	if len(winTrace.Goroutines) != 1 || winTrace.Goroutines[0].Frames[0].File != "wox.core/ui/runtime/render.go" {
		t.Fatalf("unexpected Windows exception frames: %+v", winTrace.Goroutines)
	}
}

func TestRuntimeStackDoesNotShadowPrimaryWoxGoroutine(t *testing.T) {
	raw := `fatal error: unexpected signal during runtime execution
[signal SIGSEGV: segmentation violation code=0x1 addr=0x0 pc=0x100200300]

runtime stack:
runtime.throw({0x102000000?, 0x10?})
	/usr/local/go/src/runtime/panic.go:1067 +0x38

goroutine 1 gp=0x1 m=0 [running]:
wox/ui/launcher.(*Launcher).UpdateResults()
	/Users/alice/Projects/Wox/wox.core/ui/launcher/launcher.go:382 +0x20
`
	trace := ParseGoCrashTrace([]byte(raw), CrashTraceSourceGoCrashLog)
	if trace == nil || len(trace.Goroutines) != 2 {
		t.Fatalf("expected 2 goroutines, got %+v", trace)
	}
	preview := FormatCrashTracePreview(trace, 10, "REDACTED")
	summary := FormatCrashIssueSummary(CrashIncident{Version: "2.5.2", ExitCode: 2, Trace: trace}, "darwin", "arm64", "1s", 6, 850)
	for _, text := range []string{preview, summary} {
		if !strings.Contains(text, "wox/ui/launcher.(*Launcher).UpdateResults") {
			t.Fatalf("expected primary Wox goroutine frame in output:\n%s", text)
		}
	}
	if got := ComputeCrashFingerprint(&CrashTrace{
		Source: CrashTraceSourceGoCrashLog,
		Kind:   trace.Kind,
		Reason: trace.Reason,
		Signal: trace.Signal,
		Goroutines: []CrashGoroutine{
			trace.Goroutines[1],
		},
	}); got != trace.Fingerprint {
		t.Fatalf("runtime stack altered fingerprint: got %q, want %q", trace.Fingerprint, got)
	}
}

func TestIsWindowsMinidumpPath(t *testing.T) {
	for path, want := range map[string]bool{
		"wox.dmp":         true,
		"wox.mdmp":        true,
		"wer-wox.dmp-1":   true,
		"wer-wox.mdmp-12": true,
		"wox.dmp-abc":     false,
		"wox.ips":         false,
	} {
		if got := isWindowsMinidumpPath(path); got != want {
			t.Fatalf("isWindowsMinidumpPath(%q) = %t, want %t", path, got, want)
		}
	}
}

func TestParseGoCrashTraceTrimpathReleaseSIGTRAP(t *testing.T) {
	raw := `SIGTRAP: trace trap
PC=0x186147744 m=45 sigcode=0
signal arrived during cgo execution

goroutine 219860 gp=0x65d53f4a4b40 m=45 mp=0x65d53f078808 [syscall]:
runtime.cgocall(0x105ee41d0, 0x65d53ef86718)
	runtime/cgocall.go:167 +0x44 fp=0x65d53ef866e0 sp=0x65d53ef866a0 pc=0x104b548c4
wox/util/window._Cfunc_selectInActiveFileDialog(0x600001354660)
	_cgo_gotypes.go:592 +0x30 fp=0x65d53ef86710 sp=0x65d53ef866e0 pc=0x1052610c0
wox/util/window.SelectInActiveFileDialog({0x65d53f69a360?, 0x0?})
	wox/util/window/window_darwin.go:485 +0x6c fp=0x65d53ef86750 sp=0x65d53ef86710 pc=0x10526408c
wox/plugin/system/quickjump.(*QuickJumpPlugin).revealEntry.func1()
	wox/plugin/system/quickjump/quickjump.go:509 +0x28 fp=0x65d53ef86770 sp=0x65d53ef86750 pc=0x1056fe6c8
`
	trace := ParseGoCrashTrace([]byte(raw), CrashTraceSourceGoCrashLog)
	if trace == nil {
		t.Fatal("expected non-nil trace")
	}
	if trace.Kind != CrashTraceKindSignal || trace.Signal != "SIGTRAP" || len(trace.Fingerprint) != 8 {
		t.Fatalf("unexpected trace metadata: %+v", trace)
	}
	frames := trace.Goroutines[0].Frames
	if len(frames) != 4 || frames[2].File != "wox/util/window/window_darwin.go" || frames[3].File != "wox/plugin/system/quickjump/quickjump.go" {
		t.Fatalf("trimpath wox/... paths were not preserved: %+v", frames)
	}
	summary := FormatCrashIssueSummary(CrashIncident{Version: "2.5.2", ExitCode: 2, Trace: trace}, "darwin", "arm64", "20h52m47s", 6, 850)
	if !strings.Contains(summary, "wox/util/window.SelectInActiveFileDialog") || !strings.Contains(summary, "wox/plugin/system/quickjump/quickjump.go:509") {
		t.Fatalf("summary missing expected frames:\n%s", summary)
	}
}
