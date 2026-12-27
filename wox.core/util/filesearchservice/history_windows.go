//go:build windows

package filesearchservice

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"wox/util/filesearchservice/protocol"
)

// factHistory belongs to the service lifetime, not a named-pipe connection.
// A marker remembers each opted-in fixed drive across service restarts.
type factHistory struct {
	ctx         context.Context
	source      historySource
	dir         string
	directoryID uint64
	mu          sync.Mutex
	drives      [26]*volumeHistory
}

// The service owns these native operations independently of client lifetimes.
type historySource struct {
	current   func(context.Context, string) (protocol.Boundary, int64, error)
	subscribe func(context.Context, protocol.Boundary, FactSink) error
}

type volumeHistory struct {
	cancel  context.CancelFunc
	done    chan struct{}
	ready   chan struct{}
	mu      sync.Mutex
	changed chan struct{}
	store   *historyStore
}

// newFactHistory creates a service-only directory under the protected installation
// data root. Neither filenames nor paths for privileged writes come from IPC.
func newFactHistory(ctx context.Context, ownerSID string) (*factHistory, error) {
	path, err := ownerSIDPath()
	if err != nil {
		return nil, err
	}
	sid, err := windows.StringToSid(ownerSID)
	if err != nil {
		return nil, err
	}
	dir := filepath.Join(filepath.Dir(path), "history-"+sid.String())
	name, err := windows.UTF16PtrFromString(dir)
	if err != nil {
		return nil, err
	}
	sd, err := windows.SecurityDescriptorFromString("D:P(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)")
	if err != nil {
		return nil, err
	}
	attr := windows.SecurityAttributes{Length: uint32(unsafe.Sizeof(windows.SecurityAttributes{})), SecurityDescriptor: sd}
	if err := windows.CreateDirectory(name, &attr); err != nil && !errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
		return nil, err
	}
	flags, err := windows.GetFileAttributes(name)
	if err != nil {
		return nil, err
	}
	if flags&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 || flags&windows.FILE_ATTRIBUTE_DIRECTORY == 0 {
		return nil, errors.New("invalid history directory")
	}
	directoryID, err := factRootID(dir)
	if err != nil {
		return nil, err
	}
	h := &factHistory{ctx: ctx, dir: dir, directoryID: directoryID, source: historySource{current: currentVolume, subscribe: SubscribeFacts}}
	roots, err := fixedNTFSVolumeRoots()
	if err != nil {
		return nil, err
	}
	h.resume(roots)
	return h, nil
}

// Only resume enrolled roots even when more drives are available at boot.
func (h *factHistory) resume(roots []string) {
	for _, root := range roots {
		if _, err := os.Stat(h.prefix(root) + "enabled"); err == nil {
			h.track(root)
		}
	}
}

// The caller has already validated and uppercased the drive root.
func (h *factHistory) prefix(root string) string {
	return filepath.Join(h.dir, root[:1]+"-")
}

// serve runs only after validation of the request's fixed NTFS drive.
// Control messages never start a collector, even if a late ACK races Forget.
func (h *factHistory) serve(ctx context.Context, kind protocol.Kind, b protocol.Boundary, emit FactSink) error {
	switch kind {
	case protocol.Forget:
		if err := h.forget(b.Volume); err != nil {
			return err
		}
	case protocol.Acknowledge:
		h.mu.Lock()
		v := h.drives[b.Volume[0]-'A']
		h.mu.Unlock()
		if v != nil {
			if err := v.acknowledge(b); err != nil {
				return err
			}
		}
	default:
		v := h.track(b.Volume)
		if kind == protocol.Enumerate {
			return EnumerateFacts(ctx, b.Volume, emit)
		}
		if v == nil {
			return directFacts(ctx, kind, b, emit)
		}
		return v.stream(ctx, kind, b, emit)
	}
	return emitCheckpoint(b, emit)
}

// Control replies echo the cursor using the existing v3 checkpoint encoding.
func emitCheckpoint(b protocol.Boundary, emit FactSink) error {
	payload, err := protocol.EncodeBoundary(b)
	if err != nil {
		return err
	}
	return emit(protocol.Checkpoint, payload)
}

// track starts just one independent reader even when the launcher reconnects
// during a long replay. Unavailable storage leaves direct NTFS reads usable.
func (h *factHistory) track(root string) *volumeHistory {
	h.mu.Lock()
	defer h.mu.Unlock()
	slot := root[0] - 'A'
	if v := h.drives[slot]; v != nil {
		return v
	}
	prefix := h.prefix(root)
	file, err := os.OpenFile(prefix+"enabled", os.O_CREATE|os.O_WRONLY, 0600)
	if err != nil {
		return nil
	}
	file.Close()
	ctx, cancel := context.WithCancel(h.ctx)
	v := &volumeHistory{cancel: cancel, done: make(chan struct{}), ready: make(chan struct{}), changed: make(chan struct{})}
	h.drives[slot] = v
	var ignoredParent uint64
	if strings.EqualFold(filepath.VolumeName(h.dir), filepath.VolumeName(root)) {
		ignoredParent = h.directoryID
	}
	go v.run(ctx, root, prefix, ignoredParent, h.source)
	return v
}

// forget is explicit. Losing the last pipe or stopping the service must not
// opt a volume out of offline collection.
func (h *factHistory) forget(root string) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	slot := root[0] - 'A'
	if v := h.drives[slot]; v != nil {
		v.cancel()
		<-v.done
		h.drives[slot] = nil
	}
	paths, err := filepath.Glob(h.prefix(root) + "*")
	if err != nil {
		return err
	}
	for _, path := range paths {
		if err := os.Remove(path); err != nil {
			return err
		}
	}
	return nil
}

// close joins the readers after the pipe has stopped accepting clients.
func (h *factHistory) close() {
	for _, v := range h.drives {
		if v != nil {
			v.cancel()
			<-v.done
		}
	}
}

// currentVolume returns the live identity before any saved filenames can be
// served. Drive letters can be reassigned while the service is stopped.
func currentVolume(ctx context.Context, root string) (protocol.Boundary, int64, error) {
	roots, err := fixedNTFSVolumeRoots()
	if err != nil {
		return protocol.Boundary{}, 0, err
	}
	if !slices.Contains(roots, root) {
		return protocol.Boundary{}, 0, errors.New("history volume unavailable")
	}
	handle, err := openFactVolume(root)
	if err != nil {
		return protocol.Boundary{}, 0, err
	}
	defer windows.CloseHandle(handle)
	journal, err := readFactJournal(ctx, handle)
	if err != nil {
		return protocol.Boundary{}, 0, err
	}
	id, err := factRootID(root)
	return protocol.Boundary{Volume: root, RootID: id, JournalID: journal.JournalID, NextUSN: journal.NextUSN}, max(journal.FirstUSN, journal.LowestValidUSN), err
}

// run recovers the last complete interval before subscribing. A transport or
// disk failure wakes all readers so they can fall back to native replay.
func (v *volumeHistory) run(ctx context.Context, root, prefix string, ignoredParent uint64, source historySource) {
	defer close(v.done)
	var ready sync.Once
	var reset bool
	for ctx.Err() == nil {
		current, floor, err := source.current(ctx, root)
		s := &historyStore{prefix: prefix}
		if err == nil {
			err = s.restore(current)
		}
		if err == nil && (reset || s.tail.NextUSN < floor) {
			err = s.close()
			if err == nil {
				err = s.prune(0, 0)
			}
			s.tail = current
		}
		if err == nil && !reset && len(s.segments) == 0 {
			// Cover a client whose last durable cursor predates enrollment,
			// even if NTFS rotates that part of the journal while Wox is away.
			s.tail.NextUSN = floor
		}
		if err == nil {
			v.mu.Lock()
			v.store = s
			v.mu.Unlock()
		}
		ready.Do(func() { close(v.ready) })
		if err == nil {
			err = v.collect(ctx, ignoredParent, source)
			reset = errors.Is(err, ErrFactsReset)
			v.mu.Lock()
			v.store = nil
			v.signal()
			v.mu.Unlock()
		}
		s.close()
		select {
		case <-ctx.Done():
			return
		case <-time.After(5 * time.Second):
		}
	}
}

func (v *volumeHistory) signal() {
	close(v.changed)
	v.changed = make(chan struct{})
}

// collect groups borrowed frames until the native checkpoint. Ignore the
// history writer's own files so flushing a batch cannot generate another.
func (v *volumeHistory) collect(ctx context.Context, ignoredParent uint64, source historySource) error {
	var pending []byte
	return source.subscribe(ctx, v.store.tail, func(kind protocol.Kind, payload []byte) error {
		switch kind {
		case protocol.ResetRequired:
			return ErrFactsReset
		case protocol.Records:
			if len(pending)+len(payload) > protocol.MaxPayload {
				return errors.New("USN history batch too large")
			}
			if ignoredParent == 0 {
				pending = append(pending, payload...)
				return nil
			}
			return protocol.VisitEntries(payload, func(entry protocol.Entry) error {
				if entry.ParentID == ignoredParent {
					return nil
				}
				var err error
				pending, err = protocol.AppendEntry(pending, entry)
				return err
			})
		case protocol.Checkpoint:
			next, err := protocol.DecodeBoundary(payload)
			if err != nil {
				return err
			}
			v.mu.Lock()
			defer v.mu.Unlock()
			if !sameVolume(v.store.tail, next) || next.NextUSN < v.store.tail.NextUSN {
				return ErrFactsReset
			}
			if len(pending) == 0 && next.NextUSN-v.store.tail.NextUSN < usnSilentCheckpointStep {
				return nil
			}
			if err := v.store.append(next.NextUSN, pending); err != nil {
				return err
			}
			pending = pending[:0]
			v.signal()
			return nil
		default:
			return fmt.Errorf("unexpected USN history frame %d", kind)
		}
	})
}

func sameVolume(a, b protocol.Boundary) bool {
	return a.JournalID == b.JournalID && a.RootID == b.RootID && a.Volume == b.Volume
}

// acknowledge accepts only a cursor the launcher has committed to its own
// store. A successful pipe write by itself is never an acknowledgement.
func (v *volumeHistory) acknowledge(cursor protocol.Boundary) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.store == nil || !sameVolume(v.store.tail, cursor) || cursor.NextUSN > v.store.tail.NextUSN {
		return nil
	}
	return v.store.prune(cursor.NextUSN, historySegmentLimit)
}

// stream drains durable history before following the same reader live.
// All pipe writes occur outside the store lock, including for slow clients.
func (v *volumeHistory) stream(ctx context.Context, kind protocol.Kind, cursor protocol.Boundary, emit FactSink) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-v.done:
		return context.Canceled
	case <-v.ready:
	}
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		v.mu.Lock()
		store := v.store
		if store == nil {
			v.mu.Unlock()
			return directFacts(ctx, kind, cursor, emit)
		}
		if !sameVolume(store.tail, cursor) {
			v.mu.Unlock()
			return emit(protocol.ResetRequired, []byte("USN history identity changed"))
		}
		if cursor.NextUSN >= store.tail.NextUSN {
			changed := v.changed
			v.mu.Unlock()
			if kind == protocol.Replay {
				return ReadFacts(ctx, cursor, false, emit)
			}
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-v.done:
				return context.Canceled
			case <-changed:
				continue
			}
		}
		records, end, err := store.read(cursor)
		v.mu.Unlock()
		if err != nil {
			return directFacts(ctx, kind, cursor, emit)
		}
		if len(records) > 0 {
			if err := emit(protocol.Records, records); err != nil {
				return err
			}
		}
		cursor.NextUSN = end
		if err := emitCheckpoint(cursor, emit); err != nil {
			return err
		}
		if kind == protocol.Replay {
			return nil
		}
	}
}

func directFacts(ctx context.Context, kind protocol.Kind, boundary protocol.Boundary, emit FactSink) error {
	if kind == protocol.Subscribe {
		return SubscribeFacts(ctx, boundary, emit)
	}
	return ReadFacts(ctx, boundary, false, emit)
}
