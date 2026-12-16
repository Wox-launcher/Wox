package supervisor

import (
	"encoding/binary"
	"fmt"
	"os"
	"sort"
	"unicode/utf16"
)

var windowsExceptionNames = map[uint32]string{
	0xC0000005: "EXCEPTION_ACCESS_VIOLATION",
	0xC00000FD: "EXCEPTION_STACK_OVERFLOW",
	0xC000001D: "EXCEPTION_ILLEGAL_INSTRUCTION",
	0xC0000094: "EXCEPTION_INT_DIVIDE_BY_ZERO",
	0xC0000409: "STATUS_STACK_BUFFER_OVERRUN",
	0xC0000374: "STATUS_HEAP_CORRUPTION",
	0x80000003: "EXCEPTION_BREAKPOINT",
	0xE06D7363: "MSVC_CPP_EXCEPTION",
}

type minidumpModule struct {
	base  uint64
	size  uint64
	image string
}

type minidumpLocation struct {
	size uint32
	rva  uint32
}

// ParseWindowsMinidumpTrace reads exception metadata, coarse OS version, and a
// best-effort multi-frame faulting-thread call stack (module + offset) from an MDMP file.
func ParseWindowsMinidumpTrace(dumpPath string) *CrashTrace {
	if dumpPath == "" {
		return nil
	}
	file, err := os.Open(dumpPath)
	if err != nil {
		return nil
	}
	defer file.Close()

	header := make([]byte, 32)
	if _, err := file.ReadAt(header, 0); err != nil {
		return nil
	}
	if string(header[:4]) != "MDMP" {
		return nil
	}
	count := binary.LittleEndian.Uint32(header[8:])
	directory := binary.LittleEndian.Uint32(header[12:])
	info, err := file.Stat()
	if err != nil {
		return nil
	}
	fileSize := uint64(info.Size())
	if directory < 32 || count > 1024 || uint64(directory) > fileSize || uint64(count)*12 > fileSize-uint64(directory) {
		return nil
	}

	var excLoc, modLoc, threadLoc, sysInfoLoc minidumpLocation
	entry := make([]byte, 12)
	for i := uint32(0); i < count; i++ {
		if _, err := file.ReadAt(entry, int64(directory)+int64(i)*12); err != nil {
			return nil
		}
		streamType := binary.LittleEndian.Uint32(entry[0:4])
		loc := minidumpLocation{
			size: binary.LittleEndian.Uint32(entry[4:8]),
			rva:  binary.LittleEndian.Uint32(entry[8:12]),
		}
		switch streamType {
		case 3: // ThreadListStream
			threadLoc = loc
		case 4: // ModuleListStream
			modLoc = loc
		case 6: // ExceptionStream
			excLoc = loc
		case 7: // SystemInfoStream
			sysInfoLoc = loc
		}
	}

	if excLoc.size < 36 || uint64(excLoc.rva) > fileSize || 36 > fileSize-uint64(excLoc.rva) {
		return nil
	}
	excReadSize := min(int(excLoc.size), 168)
	excBuf := make([]byte, excReadSize)
	if _, err := file.ReadAt(excBuf, int64(excLoc.rva)); err != nil {
		return nil
	}
	// MINIDUMP_EXCEPTION_STREAM: ThreadId(4), __alignment(4), ExceptionRecord.ExceptionCode(4), ..., ExceptionAddress(8)
	excThreadID := binary.LittleEndian.Uint32(excBuf[0:4])
	excCode := binary.LittleEndian.Uint32(excBuf[8:12])
	excAddr := binary.LittleEndian.Uint64(excBuf[24:32])

	var excCtxLoc minidumpLocation
	if len(excBuf) >= 168 {
		excCtxLoc = minidumpLocation{
			size: binary.LittleEndian.Uint32(excBuf[160:164]),
			rva:  binary.LittleEndian.Uint32(excBuf[164:168]),
		}
	}

	reason := fmt.Sprintf("0x%08X", excCode)
	if name, ok := windowsExceptionNames[excCode]; ok {
		reason = fmt.Sprintf("%s (0x%08X)", name, excCode)
	}

	arch, hasArch, osVersion := parseMinidumpSystemInfo(file, fileSize, sysInfoLoc)
	modules := loadMinidumpModules(file, fileSize, modLoc)
	frames, truncated := extractMinidumpStackFrames(file, fileSize, modules, excThreadID, excAddr, excCtxLoc, threadLoc, arch, hasArch)

	return SanitizeCrashTrace(&CrashTrace{
		Source:    CrashTraceSourceWindowsMinidump,
		Kind:      CrashTraceKindNativeException,
		Reason:    reason,
		OSVersion: osVersion,
		Frames:    frames,
		Truncated: truncated,
	})
}

func parseMinidumpSystemInfo(file *os.File, fileSize uint64, loc minidumpLocation) (uint16, bool, string) {
	if loc.size < 20 || uint64(loc.rva) > fileSize || 20 > fileSize-uint64(loc.rva) {
		return 0, false, ""
	}
	buf := make([]byte, 20)
	if _, err := file.ReadAt(buf, int64(loc.rva)); err != nil {
		return 0, false, ""
	}
	arch := binary.LittleEndian.Uint16(buf[0:2])
	major := binary.LittleEndian.Uint32(buf[8:12])
	minor := binary.LittleEndian.Uint32(buf[12:16])
	build := binary.LittleEndian.Uint32(buf[16:20])
	if major == 0 && build == 0 {
		return arch, true, ""
	}
	return arch, true, fmt.Sprintf("Windows %d.%d.%d", major, minor, build)
}

func loadMinidumpModules(file *os.File, fileSize uint64, loc minidumpLocation) []minidumpModule {
	if loc.size < 4 || uint64(loc.rva) > fileSize || 4 > fileSize-uint64(loc.rva) {
		return nil
	}
	countBuf := make([]byte, 4)
	if _, err := file.ReadAt(countBuf, int64(loc.rva)); err != nil {
		return nil
	}
	numModules := binary.LittleEndian.Uint32(countBuf)
	const moduleRecordSize = 108
	if numModules == 0 || numModules > 2048 || 4+uint64(numModules)*moduleRecordSize > fileSize-uint64(loc.rva) {
		return nil
	}
	modules := make([]minidumpModule, 0, numModules)
	modBuf := make([]byte, moduleRecordSize)
	for i := uint32(0); i < numModules; i++ {
		off := int64(loc.rva) + 4 + int64(i)*moduleRecordSize
		if _, err := file.ReadAt(modBuf, off); err != nil {
			break
		}
		base := binary.LittleEndian.Uint64(modBuf[0:8])
		size := uint64(binary.LittleEndian.Uint32(modBuf[8:12]))
		nameRVA := binary.LittleEndian.Uint32(modBuf[24:28])
		image := readMinidumpModuleBasename(file, fileSize, nameRVA)
		if size > 0 && image != "" {
			modules = append(modules, minidumpModule{base: base, size: size, image: image})
		}
	}
	sort.Slice(modules, func(i, j int) bool {
		return modules[i].base < modules[j].base
	})
	return modules
}

func resolveMinidumpModule(modules []minidumpModule, addr uint64) (minidumpModule, uint64, bool) {
	if len(modules) == 0 || addr == 0 {
		return minidumpModule{}, 0, false
	}
	idx := sort.Search(len(modules), func(i int) bool {
		return modules[i].base > addr
	}) - 1
	if idx < 0 {
		return minidumpModule{}, 0, false
	}
	m := modules[idx]
	if addr >= m.base && addr-m.base < m.size {
		return m, addr - m.base, true
	}
	return minidumpModule{}, 0, false
}

func extractMinidumpStackFrames(
	file *os.File,
	fileSize uint64,
	modules []minidumpModule,
	excThreadID uint32,
	excAddr uint64,
	excCtxLoc minidumpLocation,
	threadLoc minidumpLocation,
	arch uint16,
	hasArch bool,
) ([]CrashStackFrame, bool) {
	var frames []CrashStackFrame
	truncated := false
	appendFrame := func(addr uint64, minOffset uint64, inferred bool) bool {
		mod, offset, ok := resolveMinidumpModule(modules, addr)
		if !ok || offset < minOffset {
			return false
		}
		frame := CrashStackFrame{
			Image:    mod.image,
			Offset:   fmt.Sprintf("+0x%x", offset),
			Inferred: inferred,
		}
		if n := len(frames); n > 0 && frames[n-1].Image == frame.Image && frames[n-1].Offset == frame.Offset {
			return false
		}
		if len(frames) >= maxCrashFramesPerGoroutine {
			truncated = true
			return true
		}
		frames = append(frames, frame)
		return false
	}

	appendFrame(excAddr, 0, false)

	stackStart, stackLoc, threadCtxLoc, ok := findMinidumpThread(file, fileSize, threadLoc, excThreadID)
	if !ok || stackLoc.size == 0 || uint64(stackLoc.rva) >= fileSize {
		return frames, truncated
	}
	ctxLoc := excCtxLoc
	if ctxLoc.size == 0 || ctxLoc.rva == 0 {
		ctxLoc = threadCtxLoc
	}
	ctxBuf := readMinidumpSlice(file, fileSize, ctxLoc, 2048)
	if len(ctxBuf) == 0 {
		return frames, truncated
	}

	const maxStackRead = 64 * 1024
	stackBuf := readMinidumpSlice(file, fileSize, stackLoc, maxStackRead)
	stackLen := uint64(len(stackBuf))
	if stackLen < 16 {
		return frames, truncated
	}

	// Subtraction-only bounds check prevents uint64 addition overflow on corrupted registers.
	stackOffsetForVA := func(va, width uint64) (uint64, bool) {
		if va < stackStart || stackLen < width {
			return 0, false
		}
		off := va - stackStart
		if off > stackLen-width {
			return 0, false
		}
		return off, true
	}
	readStackAtOffset := func(off uint64) (uint64, bool) {
		if stackLen < 8 || off > stackLen-8 {
			return 0, false
		}
		return binary.LittleEndian.Uint64(stackBuf[off : off+8]), true
	}

	const (
		archX86   uint16 = 0
		archAMD64 uint16 = 9
		archARM64 uint16 = 12
	)
	if !hasArch {
		if len(ctxBuf) >= 1232 {
			arch = archAMD64
		} else if len(ctxBuf) >= 272 {
			arch = archARM64
		}
	} else if arch == archX86 && len(ctxBuf) >= 1232 {
		arch = archAMD64
	}

	var sp uint64
	switch arch {
	case archAMD64:
		if len(ctxBuf) < 256 {
			return frames, truncated
		}
		sp = binary.LittleEndian.Uint64(ctxBuf[152:160])
		bp := binary.LittleEndian.Uint64(ctxBuf[160:168])
		rip := binary.LittleEndian.Uint64(ctxBuf[248:256])
		if rip != 0 && rip != excAddr {
			if appendFrame(rip, 0x1000, false) {
				return frames, truncated
			}
		}
		fp := bp
		for steps := 0; steps < maxCrashFramesPerGoroutine; steps++ {
			off, ok := stackOffsetForVA(fp, 16)
			if !ok {
				break
			}
			nextFP, ok1 := readStackAtOffset(off)
			retAddr, ok2 := readStackAtOffset(off + 8)
			if !ok1 || !ok2 {
				break
			}
			if appendFrame(retAddr, 0x1000, false) {
				return frames, truncated
			}
			if nextFP <= fp || nextFP-fp > 64*1024 {
				break
			}
			fp = nextFP
		}
	case archARM64:
		if len(ctxBuf) < 272 {
			return frames, truncated
		}
		fp := binary.LittleEndian.Uint64(ctxBuf[240:248])
		lr := binary.LittleEndian.Uint64(ctxBuf[248:256])
		sp = binary.LittleEndian.Uint64(ctxBuf[256:264])
		pc := binary.LittleEndian.Uint64(ctxBuf[264:272])
		if pc != 0 && pc != excAddr {
			if appendFrame(pc, 0x1000, false) {
				return frames, truncated
			}
		}
		if lr != 0 {
			if appendFrame(lr, 0x1000, false) {
				return frames, truncated
			}
		}
		for steps := 0; steps < maxCrashFramesPerGoroutine; steps++ {
			off, ok := stackOffsetForVA(fp, 16)
			if !ok {
				break
			}
			nextFP, ok1 := readStackAtOffset(off)
			retAddr, ok2 := readStackAtOffset(off + 8)
			if !ok1 || !ok2 {
				break
			}
			if appendFrame(retAddr, 0x1000, false) {
				return frames, truncated
			}
			if nextFP <= fp || nextFP-fp > 64*1024 {
				break
			}
			fp = nextFP
		}
	}

	// Fallback for FPO-compiled Windows system DLLs (ntdll.dll, KERNELBASE.dll):
	// scan aligned 8-byte stack slots for return addresses inside loaded modules.
	if len(frames) < 3 {
		var scanOff uint64
		if sp >= stackStart && sp-stackStart < stackLen {
			scanOff = sp - stackStart
			if rem := ((stackStart & 7) + (scanOff & 7)) & 7; rem != 0 {
				scanOff += 8 - rem
			}
		}
		scanLimit := min(stackLen, scanOff+16*1024)
		for off := scanOff; off+8 <= scanLimit; off += 8 {
			addr, ok := readStackAtOffset(off)
			if !ok {
				break
			}
			if appendFrame(addr, 0x1000, true) {
				return frames, truncated
			}
		}
	}

	return frames, truncated
}

func findMinidumpThread(file *os.File, fileSize uint64, threadLoc minidumpLocation, threadID uint32) (uint64, minidumpLocation, minidumpLocation, bool) {
	if threadLoc.size < 4 || uint64(threadLoc.rva) > fileSize || 4 > fileSize-uint64(threadLoc.rva) {
		return 0, minidumpLocation{}, minidumpLocation{}, false
	}
	countBuf := make([]byte, 4)
	if _, err := file.ReadAt(countBuf, int64(threadLoc.rva)); err != nil {
		return 0, minidumpLocation{}, minidumpLocation{}, false
	}
	numThreads := binary.LittleEndian.Uint32(countBuf)
	const threadRecordSize = 48
	if numThreads == 0 || numThreads > 2048 || 4+uint64(numThreads)*threadRecordSize > fileSize-uint64(threadLoc.rva) {
		return 0, minidumpLocation{}, minidumpLocation{}, false
	}
	buf := make([]byte, threadRecordSize)
	for i := uint32(0); i < numThreads; i++ {
		off := int64(threadLoc.rva) + 4 + int64(i)*threadRecordSize
		if _, err := file.ReadAt(buf, off); err != nil {
			break
		}
		if binary.LittleEndian.Uint32(buf[0:4]) != threadID {
			continue
		}
		stackStart := binary.LittleEndian.Uint64(buf[24:32])
		stackLoc := minidumpLocation{
			size: binary.LittleEndian.Uint32(buf[32:36]),
			rva:  binary.LittleEndian.Uint32(buf[36:40]),
		}
		ctxLoc := minidumpLocation{
			size: binary.LittleEndian.Uint32(buf[40:44]),
			rva:  binary.LittleEndian.Uint32(buf[44:48]),
		}
		return stackStart, stackLoc, ctxLoc, true
	}
	return 0, minidumpLocation{}, minidumpLocation{}, false
}

func readMinidumpSlice(file *os.File, fileSize uint64, loc minidumpLocation, maxLen uint32) []byte {
	if loc.size == 0 || uint64(loc.rva) >= fileSize {
		return nil
	}
	readLen := min(uint64(loc.size), uint64(maxLen))
	if remaining := fileSize - uint64(loc.rva); readLen > remaining {
		readLen = remaining
	}
	buf := make([]byte, readLen)
	if _, err := file.ReadAt(buf, int64(loc.rva)); err != nil {
		return nil
	}
	return buf
}

func readMinidumpModuleBasename(file *os.File, fileSize uint64, nameRVA uint32) string {
	if uint64(nameRVA) > fileSize || 4 > fileSize-uint64(nameRVA) {
		return ""
	}
	lenBuf := make([]byte, 4)
	if _, err := file.ReadAt(lenBuf, int64(nameRVA)); err != nil {
		return ""
	}
	byteLen := binary.LittleEndian.Uint32(lenBuf)
	if byteLen == 0 || byteLen > 2048 || byteLen%2 != 0 || 4+uint64(byteLen) > fileSize-uint64(nameRVA) {
		return ""
	}
	raw := make([]byte, byteLen)
	if _, err := file.ReadAt(raw, int64(nameRVA)+4); err != nil {
		return ""
	}
	u16 := make([]uint16, byteLen/2)
	for i := range u16 {
		u16[i] = binary.LittleEndian.Uint16(raw[i*2 : i*2+2])
	}
	decoded := string(utf16.Decode(u16))
	return sanitizeImageName(decoded)
}
