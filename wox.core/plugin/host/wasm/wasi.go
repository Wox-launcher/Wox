package wasm

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"strings"
	"sync"
	"time"

	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/api"
)

const (
	wasiSuccess    uint32 = 0
	wasiEAcces     uint32 = 2
	wasiEBadf      uint32 = 8
	wasiEFault     uint32 = 21
	wasiEInval     uint32 = 28
	wasiENoSys     uint32 = 52
	wasiFiletypeCh uint8  = 2 // __WASI_FILETYPE_CHARACTER_DEVICE

	wasiMaxStderrBytes = 64 << 10
)

// stderrRing keeps only the tail of WASM stderr so a noisy plugin cannot bloat Go heap.
type stderrRing struct {
	mu   sync.Mutex
	buf  []byte
	max  int
	over bool
}

func newStderrRing(max int) *stderrRing {
	return &stderrRing{max: max}
}

func (s *stderrRing) write(p []byte) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(p) >= s.max {
		s.buf = append(s.buf[:0], p[len(p)-s.max:]...)
		s.over = true
		return
	}
	if len(s.buf)+len(p) > s.max {
		drop := len(s.buf) + len(p) - s.max
		copy(s.buf, s.buf[drop:])
		s.buf = s.buf[:len(s.buf)-drop]
		s.over = true
	}
	s.buf = append(s.buf, p...)
}

func (s *stderrRing) takeString() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.buf) == 0 {
		return ""
	}
	out := strings.TrimSpace(string(s.buf))
	if s.over {
		out = "...(truncated) " + out
	}
	s.buf = s.buf[:0]
	s.over = false
	return out
}

// instantiateMinimalWASI exposes only harmless WASI primitives (clock, rand, bounded stderr, empty env/args).
// Host filesystem, environment variables, and raw sockets are intentionally omitted or hard-denied.
func instantiateMinimalWASI(ctx context.Context, r wazero.Runtime, stderr *stderrRing) (api.Module, error) {
	b := r.NewHostModuleBuilder("wasi_snapshot_preview1")

	b.NewFunctionBuilder().WithFunc(func(_ context.Context, m api.Module, clockID uint32, resultPtr uint32) uint32 {
		if clockID > 3 {
			return wasiEInval
		}
		if !m.Memory().WriteUint64Le(resultPtr, 1000) {
			return wasiEFault
		}
		return wasiSuccess
	}).Export("clock_res_get")

	b.NewFunctionBuilder().WithFunc(func(_ context.Context, m api.Module, clockID uint32, _ uint64, resultPtr uint32) uint32 {
		var ns uint64
		switch clockID {
		case 0, 1, 2, 3:
			ns = uint64(time.Now().UnixNano())
		default:
			return wasiEInval
		}
		if !m.Memory().WriteUint64Le(resultPtr, ns) {
			return wasiEFault
		}
		return wasiSuccess
	}).Export("clock_time_get")

	b.NewFunctionBuilder().WithFunc(func(_ context.Context, m api.Module, bufPtr, bufLen uint32) uint32 {
		if bufLen == 0 {
			return wasiSuccess
		}
		buf, ok := m.Memory().Read(bufPtr, bufLen)
		if !ok {
			return wasiEFault
		}
		if _, err := rand.Read(buf); err != nil {
			return wasiEInval
		}
		return wasiSuccess
	}).Export("random_get")

	b.NewFunctionBuilder().WithFunc(func(_ context.Context, m api.Module, countPtr, bufSizePtr uint32) uint32 {
		if !m.Memory().WriteUint32Le(countPtr, 0) || !m.Memory().WriteUint32Le(bufSizePtr, 0) {
			return wasiEFault
		}
		return wasiSuccess
	}).Export("environ_sizes_get")

	b.NewFunctionBuilder().WithFunc(func(_ context.Context, _ api.Module, _, _ uint32) uint32 {
		return wasiSuccess
	}).Export("environ_get")

	b.NewFunctionBuilder().WithFunc(func(_ context.Context, m api.Module, countPtr, bufSizePtr uint32) uint32 {
		if !m.Memory().WriteUint32Le(countPtr, 0) || !m.Memory().WriteUint32Le(bufSizePtr, 0) {
			return wasiEFault
		}
		return wasiSuccess
	}).Export("args_sizes_get")

	b.NewFunctionBuilder().WithFunc(func(_ context.Context, _ api.Module, _, _ uint32) uint32 {
		return wasiSuccess
	}).Export("args_get")

	b.NewFunctionBuilder().WithFunc(func(callCtx context.Context, _ api.Module) uint32 {
		if callCtx.Err() != nil {
			return wasiEInval
		}
		return wasiSuccess
	}).Export("sched_yield")

	b.NewFunctionBuilder().WithFunc(func(callCtx context.Context, m api.Module, code uint32) {
		_ = m.CloseWithExitCode(callCtx, code)
	}).Export("proc_exit")

	// fd_write: only stdout (1) and stderr (2) are permitted; stderr is captured for panic diagnostics.
	b.NewFunctionBuilder().WithFunc(func(_ context.Context, m api.Module, fd, iovsPtr, iovsLen, nwrittenPtr uint32) uint32 {
		if fd != 1 && fd != 2 {
			return wasiEBadf
		}
		mem := m.Memory()
		var total uint32
		for i := uint32(0); i < iovsLen; i++ {
			iov, ok := mem.Read(iovsPtr+i*8, 8)
			if !ok {
				return wasiEFault
			}
			ptr := binary.LittleEndian.Uint32(iov[0:4])
			length := binary.LittleEndian.Uint32(iov[4:8])
			if length == 0 {
				continue
			}
			data, ok := mem.Read(ptr, length)
			if !ok {
				return wasiEFault
			}
			if fd == 2 && stderr != nil {
				stderr.write(data)
			}
			total += length
		}
		if !mem.WriteUint32Le(nwrittenPtr, total) {
			return wasiEFault
		}
		return wasiSuccess
	}).Export("fd_write")

	b.NewFunctionBuilder().WithFunc(func(_ context.Context, m api.Module, fd, statPtr uint32) uint32 {
		if fd != 0 && fd != 1 && fd != 2 {
			return wasiEBadf
		}
		var buf [24]byte
		buf[0] = wasiFiletypeCh
		if !m.Memory().Write(statPtr, buf[:]) {
			return wasiEFault
		}
		return wasiSuccess
	}).Export("fd_fdstat_get")

	b.NewFunctionBuilder().WithFunc(func(_ context.Context, _ api.Module, fd uint32) uint32 {
		if fd <= 2 {
			return wasiSuccess
		}
		return wasiEBadf
	}).Export("fd_close")

	// Preopen / FS / Socket stubs: Rust std links against these symbols, but every call is hard-denied.
	b.NewFunctionBuilder().WithFunc(func(_ context.Context, _ api.Module, _, _ uint32) uint32 {
		return wasiEBadf
	}).Export("fd_prestat_get")
	b.NewFunctionBuilder().WithFunc(func(_ context.Context, _ api.Module, _, _, _ uint32) uint32 {
		return wasiEBadf
	}).Export("fd_prestat_dir_name")
	b.NewFunctionBuilder().WithFunc(func(_ context.Context, _ api.Module, _, _, _, _, _ uint32, _, _ uint64, _, _ uint32) uint32 {
		return wasiEAcces
	}).Export("path_open")
	b.NewFunctionBuilder().WithFunc(func(_ context.Context, _ api.Module, _, _, _, _, _ uint32) uint32 {
		return wasiEAcces
	}).Export("path_filestat_get")
	b.NewFunctionBuilder().WithFunc(func(_ context.Context, _ api.Module, _, _, _ uint32) uint32 {
		return wasiEAcces
	}).Export("path_create_directory")
	b.NewFunctionBuilder().WithFunc(func(_ context.Context, _ api.Module, _, _, _ uint32) uint32 {
		return wasiEAcces
	}).Export("path_remove_directory")
	b.NewFunctionBuilder().WithFunc(func(_ context.Context, _ api.Module, _, _, _ uint32) uint32 {
		return wasiEAcces
	}).Export("path_unlink_file")
	b.NewFunctionBuilder().WithFunc(func(_ context.Context, _ api.Module, _, _, _, _, _, _ uint32) uint32 {
		return wasiEAcces
	}).Export("path_rename")
	b.NewFunctionBuilder().WithFunc(func(_ context.Context, _ api.Module, _, _, _, _, _, _ uint32) uint32 {
		return wasiEAcces
	}).Export("path_readlink")
	b.NewFunctionBuilder().WithFunc(func(_ context.Context, _ api.Module, _, _, _, _, _ uint32) uint32 {
		return wasiEAcces
	}).Export("path_symlink")
	b.NewFunctionBuilder().WithFunc(func(_ context.Context, _ api.Module, _, _, _, _, _, _, _ uint32) uint32 {
		return wasiEAcces
	}).Export("path_link")
	b.NewFunctionBuilder().WithFunc(func(_ context.Context, _ api.Module, _, _, _, _ uint32, _ uint64) uint32 {
		return wasiEBadf
	}).Export("fd_readdir")
	b.NewFunctionBuilder().WithFunc(func(_ context.Context, _ api.Module, _, _, _, _ uint32) uint32 {
		return wasiEBadf
	}).Export("fd_read")
	b.NewFunctionBuilder().WithFunc(func(_ context.Context, _ api.Module, _ uint32, _ int64, _ uint32, _ uint32) uint32 {
		return wasiEBadf
	}).Export("fd_seek")
	b.NewFunctionBuilder().WithFunc(func(_ context.Context, _ api.Module, _, _ uint32) uint32 {
		return wasiEBadf
	}).Export("fd_tell")
	b.NewFunctionBuilder().WithFunc(func(_ context.Context, _ api.Module, _, _ uint32) uint32 {
		return wasiEBadf
	}).Export("fd_fdstat_set_flags")
	b.NewFunctionBuilder().WithFunc(func(_ context.Context, _ api.Module, _, _ uint32) uint32 {
		return wasiEBadf
	}).Export("fd_filestat_get")
	b.NewFunctionBuilder().WithFunc(func(_ context.Context, _ api.Module, _ uint32) uint32 {
		return wasiEBadf
	}).Export("fd_sync")
	b.NewFunctionBuilder().WithFunc(func(_ context.Context, _ api.Module, _ uint32) uint32 {
		return wasiEBadf
	}).Export("fd_datasync")
	b.NewFunctionBuilder().WithFunc(func(_ context.Context, _ api.Module, _, _, _, _ uint32) uint32 {
		return wasiENoSys
	}).Export("poll_oneoff")
	b.NewFunctionBuilder().WithFunc(func(_ context.Context, _ api.Module, _, _, _ uint32) uint32 {
		return wasiENoSys
	}).Export("sock_accept")
	b.NewFunctionBuilder().WithFunc(func(_ context.Context, _ api.Module, _, _, _, _, _, _ uint32) uint32 {
		return wasiENoSys
	}).Export("sock_recv")
	b.NewFunctionBuilder().WithFunc(func(_ context.Context, _ api.Module, _, _, _, _, _ uint32) uint32 {
		return wasiENoSys
	}).Export("sock_send")
	b.NewFunctionBuilder().WithFunc(func(_ context.Context, _ api.Module, _, _ uint32) uint32 {
		return wasiENoSys
	}).Export("sock_shutdown")

	return b.Instantiate(ctx)
}
