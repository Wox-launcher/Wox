//go:build windows

package filesearch

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"wox/util/filesearch/column"
	"wox/util/filesearchservice"
	"wox/util/filesearchservice/protocol"
)

type factStream func(context.Context, protocol.Kind, protocol.Boundary, filesearchservice.FactSink) error

var errStopForCompaction = errors.New("stop NTFS subscription for compaction")

const (
	defaultNTFSCompactionMinInterval  = 5 * time.Minute
	defaultNTFSCompactionQuietWindow  = 15 * time.Second
	defaultNTFSCompactionMaxDefer     = 60 * time.Second
	defaultNTFSCompactionStartupDelay = 2 * time.Minute
	historyAckInterval                = 4 << 20
)

type nativeBuildProgress struct {
	files, entries int64
	finalizing     bool
}

// ntfsSource runs in the ordinary Wox process and consumes facts only. Its store
// cursor advances after durable records, so interrupted reads can be replayed.
type ntfsSource struct {
	root   string
	store  *column.Store
	stream factStream
	// Small metadata-only advances stay volatile to avoid a write feedback loop.
	readCursor             protocol.Boundary
	historyEnabled         bool
	lastAcknowledged       protocol.Boundary
	notify                 func(context.Context, []ContentHookNotification)
	wantsNotifications     func() bool
	notificationScopes     func() ([]string, bool)
	progress               func(nativeBuildProgress)
	changed                func()
	onCheckpoint           func()
	lastCompacted          time.Time
	lastWriteAt            time.Time
	compactionNeededSince  time.Time
	startedAt              time.Time
	compactionMu           sync.Mutex
	compactionMinInterval  time.Duration
	compactionQuietWindow  time.Duration
	compactionMaxDefer     time.Duration
	compactionStartupDelay time.Duration
	now                    func() time.Time
}

func (s *ntfsSource) currentTime() time.Time {
	if s.now != nil {
		return s.now()
	}
	return time.Now()
}

func (s *ntfsSource) compactionPolicy() (minInterval, quietWindow, maxDefer, startupDelay time.Duration) {
	minInterval = defaultNTFSCompactionMinInterval
	if s.compactionMinInterval > 0 {
		minInterval = s.compactionMinInterval
	}
	quietWindow = defaultNTFSCompactionQuietWindow
	if s.compactionQuietWindow > 0 {
		quietWindow = s.compactionQuietWindow
	}
	maxDefer = defaultNTFSCompactionMaxDefer
	if s.compactionMaxDefer > 0 {
		maxDefer = s.compactionMaxDefer
	}
	startupDelay = defaultNTFSCompactionStartupDelay
	if s.compactionStartupDelay > 0 {
		startupDelay = s.compactionStartupDelay
	}
	return minInterval, quietWindow, maxDefer, startupDelay
}

// markCompacted records the latest full-volume generation publication so
// subsequent compactions wait out the cooldown during bursty disk activity.
func (s *ntfsSource) markCompacted() {
	now := s.currentTime()
	s.compactionMu.Lock()
	s.lastCompacted = now
	s.compactionNeededSince = time.Time{}
	s.compactionMu.Unlock()
}

// markWritten records the latest durable index mutation to debounce routine
// compaction until disk activity quiets down.
func (s *ntfsSource) markWritten() {
	now := s.currentTime()
	s.compactionMu.Lock()
	s.lastWriteAt = now
	s.compactionMu.Unlock()
}

// compactionDelay defers routine whole-volume compactions until cooldown and
// write-quiet windows elapse, while capping quiet-window deferral so continuous
// volume writes (including Wox's own logs) cannot starve compaction indefinitely.
func (s *ntfsSource) compactionDelay(now time.Time) (time.Duration, bool) {
	if !s.store.NeedsCompaction() {
		s.compactionMu.Lock()
		s.compactionNeededSince = time.Time{}
		s.compactionMu.Unlock()
		return 0, false
	}
	if s.store.NeedsUrgentCompaction() {
		return 0, true
	}
	minInterval, quietWindow, maxDefer, startupDelay := s.compactionPolicy()
	s.compactionMu.Lock()
	lastCompacted, lastWriteAt := s.lastCompacted, s.lastWriteAt
	if s.compactionNeededSince.IsZero() {
		s.compactionNeededSince = now
	}
	neededSince := s.compactionNeededSince
	s.compactionMu.Unlock()

	deferOrigin := neededSince
	if !s.startedAt.IsZero() {
		if startupAt := s.startedAt.Add(startupDelay); startupAt.After(deferOrigin) {
			deferOrigin = startupAt
		}
	}
	if !lastCompacted.IsZero() {
		if cooldownAt := lastCompacted.Add(minInterval); cooldownAt.After(deferOrigin) {
			deferOrigin = cooldownAt
		}
	}

	readyAt := now
	if deferOrigin.After(readyAt) {
		readyAt = deferOrigin
	}
	if !lastWriteAt.IsZero() {
		quietAt := lastWriteAt.Add(quietWindow)
		if deadline := deferOrigin.Add(maxDefer); quietAt.After(deadline) {
			quietAt = deadline
		}
		if quietAt.After(readyAt) {
			readyAt = quietAt
		}
	}
	if readyAt.After(now) {
		return readyAt.Sub(now), true
	}
	return 0, true
}

func (s *ntfsSource) shouldCompactNow() bool {
	delay, needed := s.compactionDelay(s.currentTime())
	return needed && delay == 0
}

// build retains the old searchable generation until enumeration and journal
// catch-up have both succeeded. A journal reset abandons the unpublished build.
func (s *ntfsSource) build(ctx context.Context) error {
	revision := s.store.Revision()
	var builder *column.Builder
	reportProgress := func(finalizing bool) {
		if s.progress != nil {
			files, entries := builder.Counts()
			s.progress(nativeBuildProgress{files: files, entries: entries, finalizing: finalizing})
		}
	}
	var boundary, target protocol.Boundary
	err := s.stream(ctx, protocol.Enumerate, protocol.Boundary{Volume: s.root}, func(kind protocol.Kind, payload []byte) error {
		switch kind {
		case protocol.Begin:
			var err error
			boundary, err = protocol.DecodeBoundary(payload)
			if err != nil {
				return err
			}
			if !strings.EqualFold(boundary.Volume, s.root) || boundary.RootID == 0 || boundary.NextUSN < 0 {
				return errors.New("invalid NTFS build boundary")
			}
			builder = column.NewBuilder(s.root, boundary.RootID)
		case protocol.Records:
			if builder == nil {
				return errors.New("NTFS records arrived before build boundary")
			}
			err := protocol.VisitEntries(payload, func(entry protocol.Entry) error {
				if entry.ID == boundary.RootID {
					return nil
				}
				record, err := columnFact(entry)
				if err != nil {
					return err
				}
				if entry.Flags&protocol.Deleted != 0 {
					return builder.Remove(record.ID, record.Version)
				}
				return builder.Add(record)
			})
			if err == nil {
				reportProgress(false)
			}
			return err
		case protocol.End:
			var err error
			target, err = protocol.DecodeBoundary(payload)
			if err != nil {
				return err
			}
			return validateFactCheckpoint(boundary, target)
		default:
			return fmt.Errorf("unexpected NTFS build frame %d", kind)
		}
		return nil
	})
	if err != nil {
		return err
	}
	if builder == nil || target.RootID == 0 {
		return errors.New("incomplete NTFS enumeration")
	}
	for boundary.NextUSN < target.NextUSN {
		previous := boundary.NextUSN
		next, err := s.read(ctx, protocol.Replay, boundary, func(changes []column.Change) error {
			for _, change := range changes {
				if change.Deleted {
					if err := builder.Remove(change.ID, change.Version); err != nil {
						return err
					}
				} else if err := builder.Add(change.Record); err != nil {
					return err
				}
			}
			reportProgress(false)
			return nil
		})
		if err != nil {
			return err
		}
		if next.NextUSN <= previous {
			return errors.New("NTFS catch-up stopped before its target")
		}
		boundary = next
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	reportProgress(true)
	base, err := builder.Finish()
	if err != nil {
		return err
	}
	cursor, err := json.Marshal(boundary)
	if err != nil {
		return err
	}
	if err := s.store.Publish(base, string(cursor), "ntfs-v3", revision); err != nil {
		return err
	}
	s.readCursor = boundary
	s.acknowledge(ctx, boundary)
	s.markCompacted()
	return nil
}

// acknowledge retires only synced history. Rate-limit pipe handshakes during
// live edits and large replays. Losing an acknowledgement only delays pruning.
func (s *ntfsSource) acknowledge(ctx context.Context, cursor protocol.Boundary) {
	if !s.historyEnabled || (s.lastAcknowledged.JournalID == cursor.JournalID && cursor.NextUSN-s.lastAcknowledged.NextUSN < historyAckInterval) {
		return
	}
	ackCtx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	if s.stream(ackCtx, protocol.Acknowledge, cursor, nil) == nil {
		s.lastAcknowledged = cursor
	}
}

// replay applies bounded record batches with the old cursor, then commits the
// checkpoint. A crash between them repeats idempotent source-versioned changes.
// When wait is true, a single stream can emit multiple Records/Checkpoint cycles.
func (s *ntfsSource) replay(ctx context.Context, wait bool) error {
	var boundary protocol.Boundary
	var cursor string
	if err := s.store.Read(func(view column.View) error {
		cursor = view.Cursor
		return json.Unmarshal([]byte(cursor), &boundary)
	}); err != nil {
		return err
	}
	if !strings.EqualFold(boundary.Volume, s.root) || boundary.RootID == 0 {
		return filesearchservice.ErrFactsReset
	}
	durableUSN := boundary.NextUSN
	if s.readCursor.JournalID == boundary.JournalID && s.readCursor.RootID == boundary.RootID && s.readCursor.NextUSN >= boundary.NextUSN {
		boundary = s.readCursor
	}
	if wait {
		if delay, needed := s.compactionDelay(s.currentTime()); needed && delay == 0 {
			return nil
		}
	}
	kind := protocol.Replay
	streamCtx := ctx
	var cancelStream context.CancelFunc
	var compactTimerMu sync.Mutex
	var compactTimer *time.Timer
	var compactTimerClosed bool
	var stoppedForCompaction atomic.Bool
	stopCompactTimer := func() {
		compactTimerMu.Lock()
		if compactTimer != nil {
			compactTimer.Stop()
			compactTimer = nil
		}
		compactTimerMu.Unlock()
	}
	var scheduleCompactTimer func(time.Duration)
	scheduleCompactTimer = func(delay time.Duration) {
		compactTimerMu.Lock()
		defer compactTimerMu.Unlock()
		if compactTimerClosed {
			return
		}
		if compactTimer != nil {
			compactTimer.Stop()
		}
		compactTimer = time.AfterFunc(delay, func() {
			// Recheck at wake time in case a recent write pushed out the quiet window.
			if d, ok := s.compactionDelay(s.currentTime()); !ok {
				return
			} else if d > 0 {
				scheduleCompactTimer(d)
				return
			}
			stoppedForCompaction.Store(true)
			cancelStream()
		})
	}
	if wait {
		kind = protocol.Subscribe
		streamCtx, cancelStream = context.WithCancel(ctx)
		defer cancelStream()
		defer func() {
			compactTimerMu.Lock()
			compactTimerClosed = true
			if compactTimer != nil {
				compactTimer.Stop()
				compactTimer = nil
			}
			compactTimerMu.Unlock()
		}()
		if delay, needed := s.compactionDelay(s.currentTime()); needed && delay > 0 {
			scheduleCompactTimer(delay)
		}
	}
	wrote := false
	defer func() {
		// A failed stream can still have published earlier frames. Notify once
		// per read, after releasing store locks, even when its checkpoint fails.
		if wrote && s.changed != nil {
			s.changed()
		}
	}()
	batchBytes := 0
	gotCheckpoint := false
	err := s.stream(streamCtx, kind, boundary, func(frameKind protocol.Kind, payload []byte) error {
		batchBytes += len(payload)
		if batchBytes > 4<<20 {
			return errors.New("NTFS read exceeded bounded response size")
		}
		switch frameKind {
		case protocol.Records:
			changes, err := decodeColumnChanges(payload)
			if err != nil {
				return err
			}
			return s.applyReplayChanges(streamCtx, cursor, changes, &wrote)
		case protocol.Checkpoint:
			next, err := protocol.DecodeBoundary(payload)
			if err != nil {
				return err
			}
			if err := validateFactCheckpoint(boundary, next); err != nil {
				return err
			}
			gotCheckpoint = true
			batchBytes = 0
			// A long metadata-only stretch must not pin the offline history.
			// A single journal write stays well below this threshold.
			if wrote || (s.historyEnabled && next.NextUSN-durableUSN >= historyAckInterval) {
				encoded, err := json.Marshal(next)
				if err != nil {
					return err
				}
				if err := s.store.Apply(nil, string(encoded)); err != nil {
					return err
				}
				cursor = string(encoded)
				durableUSN = next.NextUSN
				s.acknowledge(ctx, next)
				s.markWritten()
				if wrote && s.changed != nil {
					s.changed()
				}
				wrote = false
			}
			boundary = next
			s.readCursor = next
			if s.onCheckpoint != nil {
				s.onCheckpoint()
			}
			if wait {
				delay, needed := s.compactionDelay(s.currentTime())
				switch {
				case !needed:
					stopCompactTimer()
				case delay == 0:
					stopCompactTimer()
					return errStopForCompaction
				default:
					scheduleCompactTimer(delay)
				}
			}
			return nil
		default:
			return fmt.Errorf("unexpected NTFS replay frame %d", frameKind)
		}
	})
	if errors.Is(err, errStopForCompaction) || (stoppedForCompaction.Load() && ctx.Err() == nil) {
		return nil
	}
	if err != nil {
		return err
	}
	if !gotCheckpoint {
		return errors.New("incomplete NTFS checkpoint")
	}
	return nil
}

type parentScopeRelation uint8

const (
	scopeDisjoint parentScopeRelation = iota
	scopeInside
	scopeAncestor
)

type cachedParentScope struct {
	path      string
	reachable bool
	relation  parentScopeRelation
}

func classifyParentPath(scopes []string, matchAll bool, parentPath string) parentScopeRelation {
	if matchAll {
		return scopeInside
	}
	ancestor := false
	for _, scope := range scopes {
		if pathWithinScope(scope, parentPath) {
			return scopeInside
		}
		if pathWithinScope(parentPath, scope) {
			ancestor = true
		}
	}
	if ancestor {
		return scopeAncestor
	}
	return scopeDisjoint
}

func pathMatchesNotificationScope(scopes []string, path string, isDir bool) bool {
	for _, scope := range scopes {
		if pathWithinScope(scope, path) {
			return true
		}
		if isDir && pathWithinScope(path, scope) {
			return true
		}
	}
	return false
}

// resolveParentScope caches parent paths and scope classification per batch so
// unrelated volume bursts do not materialize full paths for every record.
func resolveParentScope(view column.View, cache map[uint64]cachedParentScope, parentID uint64, scopes []string, matchAll bool) cachedParentScope {
	if cached, ok := cache[parentID]; ok {
		return cached
	}
	result := cachedParentScope{}
	if parentID != view.Base.IDs[0] {
		parent, exists := view.Lookup(parentID)
		if !exists || parent.Flags&column.Directory == 0 {
			cache[parentID] = result
			return result
		}
	}
	path, reachable := view.Path(parentID)
	if !reachable {
		cache[parentID] = result
		return result
	}
	result.path = path
	result.reachable = true
	result.relation = classifyParentPath(scopes, matchAll, path)
	cache[parentID] = result
	return result
}

func (s *ntfsSource) applyReplayChanges(ctx context.Context, cursor string, changes []column.Change, wrote *bool) error {
	var (
		notifyContent bool
		scopes        []string
		matchAll      bool
	)
	if s.notify != nil {
		if s.notificationScopes != nil {
			scopes, matchAll = s.notificationScopes()
			notifyContent = matchAll || len(scopes) > 0
		} else {
			notifyContent = s.wantsNotifications == nil || s.wantsNotifications()
			matchAll = true
		}
	}
	var notifications []ContentHookNotification
	if notifyContent {
		preParents := make(map[uint64]cachedParentScope)
		if err := s.store.Read(func(view column.View) error {
			for _, change := range changes {
				old, exists := view.Lookup(change.ID)
				if exists && old.Version > change.Version {
					continue
				}
				if !change.Deleted && (!exists || old.ParentID == change.ParentID && old.Name == change.Name) {
					continue
				}
				if !exists {
					old = change.Record
				}
				parent := resolveParentScope(view, preParents, old.ParentID, scopes, matchAll)
				if !parent.reachable || parent.relation == scopeDisjoint {
					continue
				}
				path := filepath.Join(parent.path, old.Name)
				isDir := old.Flags&column.Directory != 0
				if parent.relation == scopeAncestor && !pathMatchesNotificationScope(scopes, path, isDir) {
					continue
				}
				if isDir {
					notifications = append(notifications, ContentHookNotification{Kind: ContentHookKindScopeReplaced, ScopePath: path})
				} else {
					notifications = append(notifications, ContentHookNotification{Kind: ContentHookKindDelete, Path: path})
				}
			}
			return nil
		}); err != nil {
			return err
		}
	}
	filtered := changes[:0]
	if notifyContent {
		filtered = make([]column.Change, 0, len(changes))
	}
	if err := s.store.Read(func(view column.View) error {
		// A native read can contain several mutations of one ID. Compare
		// against prior records in this batch, not only the durable view.
		pending := make(map[uint64]column.Change, len(changes))
		for _, change := range changes {
			old, found := view.Lookup(change.ID)
			if previous, ok := pending[change.ID]; ok {
				old, found = previous.Record, !previous.Deleted
			}
			if found && change.Version < old.Version {
				continue
			}
			pending[change.ID] = change
			if !change.Deleted && found && old.ParentID == change.ParentID && old.Name == change.Name && old.Flags == change.Flags && old.Size == change.Size && old.Modified == change.Modified {
				continue
			}
			filtered = append(filtered, change)
		}
		return nil
	}); err != nil {
		return err
	}
	if len(filtered) != 0 {
		if err := s.store.Apply(filtered, cursor); err != nil {
			return err
		}
		s.markWritten()
		*wrote = true
	}
	if notifyContent {
		postParents := make(map[uint64]cachedParentScope)
		if err := s.store.Read(func(view column.View) error {
			for _, change := range changes {
				if change.Deleted {
					continue
				}
				record, exists := view.Lookup(change.ID)
				if !exists || record.Version > change.Version || record.Flags&column.Directory != 0 {
					continue
				}
				parent := resolveParentScope(view, postParents, record.ParentID, scopes, matchAll)
				if !parent.reachable || parent.relation == scopeDisjoint {
					continue
				}
				path := filepath.Join(parent.path, record.Name)
				if parent.relation == scopeAncestor && !pathMatchesNotificationScope(scopes, path, false) {
					continue
				}
				notifications = append(notifications, ContentHookNotification{Kind: ContentHookKindUpsert, Path: path})
			}
			// Directory mutations need reconciliation of descendants at the
			// new path, while metadata-only directory events need no content work.
			for _, change := range filtered {
				if change.Deleted || change.Flags&column.Directory == 0 {
					continue
				}
				record, exists := view.Lookup(change.ID)
				if !exists || record.Flags&column.Directory == 0 {
					continue
				}
				var path string
				if record.ID == view.Base.IDs[0] {
					path = view.Base.Root
					if !matchAll && !pathMatchesNotificationScope(scopes, path, true) {
						continue
					}
				} else {
					parent := resolveParentScope(view, postParents, record.ParentID, scopes, matchAll)
					if !parent.reachable || parent.relation == scopeDisjoint {
						continue
					}
					path = filepath.Join(parent.path, record.Name)
					if parent.relation == scopeAncestor && !pathMatchesNotificationScope(scopes, path, true) {
						continue
					}
				}
				notifications = append(notifications, ContentHookNotification{Kind: ContentHookKindScopeReplaced, ScopePath: path})
			}
			return nil
		}); err != nil {
			return err
		}
		if len(notifications) > 0 {
			s.notify(ctx, notifications)
		}
	}
	return nil
}

// read bounds one native read independently of frame size and validates volume
// identity before handing the exclusive cursor to the durable store.
func (s *ntfsSource) read(ctx context.Context, kind protocol.Kind, boundary protocol.Boundary, apply func([]column.Change) error) (protocol.Boundary, error) {
	var next protocol.Boundary
	bytes := 0
	err := s.stream(ctx, kind, boundary, func(kind protocol.Kind, payload []byte) error {
		bytes += len(payload)
		if bytes > 4<<20 {
			return errors.New("NTFS read exceeded bounded response size")
		}
		switch kind {
		case protocol.Records:
			changes, err := decodeColumnChanges(payload)
			if err != nil {
				return err
			}
			return apply(changes)
		case protocol.Checkpoint:
			var err error
			next, err = protocol.DecodeBoundary(payload)
			if err != nil {
				return err
			}
			return validateFactCheckpoint(boundary, next)
		default:
			return fmt.Errorf("unexpected NTFS replay frame %d", kind)
		}
	})
	if err == nil && next.RootID == 0 {
		err = errors.New("incomplete NTFS checkpoint")
	}
	return next, err
}

func decodeColumnChanges(payload []byte) ([]column.Change, error) {
	changes := make([]column.Change, 0, len(payload)/56)
	if err := protocol.VisitEntries(payload, func(entry protocol.Entry) error {
		record, err := columnFact(entry)
		if err != nil {
			return err
		}
		changes = append(changes, column.Change{Record: record, Deleted: entry.Flags&protocol.Deleted != 0})
		return nil
	}); err != nil {
		return nil, err
	}
	return changes, nil
}

// columnFact keeps native flags out of the portable storage format.
func columnFact(entry protocol.Entry) (column.Record, error) {
	if entry.USN < 0 {
		return column.Record{}, errors.New("invalid negative NTFS version")
	}
	flags := byte(0)
	if entry.Flags&protocol.Directory != 0 {
		flags |= column.Directory
	}
	if entry.Flags&protocol.SizeKnown != 0 {
		flags |= column.SizeKnown
	}
	if entry.Flags&protocol.ModifiedKnown != 0 {
		flags |= column.ModifiedKnown
	}
	return column.Record{ID: entry.ID, ParentID: entry.ParentID, Name: entry.Name, Version: uint64(entry.USN), Flags: flags, Size: entry.Size, Modified: entry.Modified}, nil
}

func validateFactCheckpoint(previous, next protocol.Boundary) error {
	if previous.RootID != next.RootID || previous.JournalID != next.JournalID || !strings.EqualFold(previous.Volume, next.Volume) || next.NextUSN < previous.NextUSN {
		return filesearchservice.ErrFactsReset
	}
	return nil
}
