package column

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"
	"sync"
	"time"
)

var ErrStaleBuild = errors.New("column state changed during build")
var ErrNotReady = errors.New("column snapshot is not ready")

type manifest struct {
	Version    int    `json:"version"`
	Generation string `json:"generation"`
	Cursor     string `json:"cursor"`
	Policy     string `json:"policy"`
}

// Store serializes durable mutations and lends read leases across base/delta traversal.
// Its directory belongs to exactly one live engine instance.
type Store struct {
	writeMu         sync.Mutex // serializes journal/publication disk I/O ahead of countsMu -> mu
	mu              sync.RWMutex
	dir             string
	manifest        manifest
	base            *Snapshot
	delta           map[uint64]Change
	cursor          string
	log             *os.File
	revision        uint64
	closed          bool
	writeErr        error
	unsynced        bool // log holds ApplyUnsynced frames not yet fsynced
	query           *QueryOverlay
	queryPending    []uint64
	projectQuery    QueryProjection
	projected       View
	queryMu         sync.Mutex // serializes lazy preparation within concurrent read leases
	prepareSnapshot func(*Snapshot) error
	countsMu        sync.Mutex
	countsValid     bool
	countsRevision  uint64
	countRevision   uint64 // changes only when visible counts may change; protected by mu
	// Exact counts apply only to countsRevision; estimates are updated between reconciliations.
	exactFiles, exactEntries int64
	estimateValid            bool
	estimateDirty            bool
	estimateAt               time.Time
	// Directory subtree changes can leave estimates approximate until reconciliation.
	estimateFiles   int64
	estimateEntries int64
}

const countReconcileInterval = 5 * time.Minute

// Counts caches visible counts until membership or ancestry changes.
func (s *Store) Counts(ctx context.Context) (files, entries int64, err error) {
	s.countsMu.Lock()
	defer s.countsMu.Unlock()
	err = s.Read(func(view View) error {
		if s.countsValid && s.countsRevision == s.countRevision {
			files, entries = s.exactFiles, s.exactEntries
			return nil
		}
		var err error
		files, entries, err = countVisibleEntries(ctx, view)
		if err != nil {
			return err
		}
		s.countsRevision, s.exactFiles, s.exactEntries = s.countRevision, files, entries
		s.countsValid = true
		s.estimateFiles, s.estimateEntries = files, entries
		s.estimateAt, s.estimateValid, s.estimateDirty = time.Now(), true, false
		return nil
	})
	return
}

// EstimatedCounts updates cheaply with changes and reconciles on a later read, without an idle timer.
func (s *Store) EstimatedCounts(ctx context.Context) (files, entries int64, err error) {
	s.countsMu.Lock()
	defer s.countsMu.Unlock()
	err = s.Read(func(view View) error {
		if s.estimateValid && (!s.estimateDirty || time.Since(s.estimateAt) < countReconcileInterval) {
			files, entries = s.estimateFiles, s.estimateEntries
			return nil
		}
		var err error
		files, entries, err = countVisibleEntries(ctx, view)
		if err != nil {
			return err
		}
		s.countsRevision, s.exactFiles, s.exactEntries = s.countRevision, files, entries
		s.countsValid = true
		s.estimateFiles, s.estimateEntries = files, entries
		s.estimateAt, s.estimateValid, s.estimateDirty = time.Now(), true, false
		return nil
	})
	return
}

// countVisibleEntries resolves each parent directory once per revision. Looking
// up every file and all its ancestors through the sorted ID column made whole-
// volume status requests exceed their deadline before the cache could populate.
func countVisibleEntries(ctx context.Context, view View) (files, entries int64, err error) {
	const visiting, reachable, unreachable = byte(1), byte(2), byte(3)
	parents := map[uint64]byte{view.Base.IDs[0]: reachable}
	var local [32]uint64
	directoryReachable := func(id uint64) (bool, error) {
		chain := local[:0]
		valid := false
		for {
			if state := parents[id]; state != 0 {
				valid = state == reachable
				break
			}
			if err := ctx.Err(); err != nil {
				return false, err
			}
			parents[id] = visiting
			chain = append(chain, id)
			record, exists := view.Lookup(id)
			if !exists || record.Flags&Directory == 0 {
				break
			}
			id = record.ParentID
		}
		state := unreachable
		if valid {
			state = reachable
		}
		for _, id := range chain {
			parents[id] = state
		}
		return valid, nil
	}
	count := func(flags byte, parentID uint64, root bool) error {
		if flags&Structural != 0 {
			return nil
		}
		valid := root
		if !root {
			var err error
			valid, err = directoryReachable(parentID)
			if err != nil {
				return err
			}
		}
		if valid {
			entries++
			if flags&Directory == 0 {
				files++
			}
		}
		return nil
	}
	for row, id := range view.Base.IDs {
		if row%4096 == 0 && ctx.Err() != nil {
			return 0, 0, ctx.Err()
		}
		if _, changed := view.Delta[id]; changed {
			continue
		}
		parent := view.Base.Parents[row]
		if row != 0 && parent == NoRow {
			continue
		}
		parentID := id
		if row != 0 {
			parentID = view.Base.IDs[parent]
		}
		if err := count(view.Base.Flags[row], parentID, row == 0); err != nil {
			return 0, 0, err
		}
	}
	for _, change := range view.Delta {
		if err := ctx.Err(); err != nil {
			return 0, 0, err
		}
		if !change.Deleted {
			if err := count(change.Flags, change.ParentID, change.ID == view.Base.IDs[0]); err != nil {
				return 0, 0, err
			}
		}
	}
	return files, entries, nil
}

const (
	urgentCompactionDeltaThreshold = 200000
	urgentCompactionLogBytes       = 128 << 20
)

// NeedsCompaction bounds both live overlay growth and repeated writes to the
// same entries. The latter grow the journal even when the overlay remains small.
func (s *Store) NeedsCompaction() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.base == nil || s.closed {
		return false
	}
	threshold := min(20000, max(10000, s.base.Len()/100))
	if len(s.delta) >= threshold {
		return true
	}
	info, err := s.log.Stat()
	return err == nil && info.Size() >= 64<<20
}

// NeedsUrgentCompaction enforces a hard upper bound so deferred background
// compaction cannot let the live overlay or replay journal grow unboundedly.
func (s *Store) NeedsUrgentCompaction() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.base == nil || s.closed {
		return false
	}
	if len(s.delta) >= urgentCompactionDeltaThreshold {
		return true
	}
	info, err := s.log.Stat()
	return err == nil && info.Size() >= urgentCompactionLogBytes
}

// ScoredName stores immutable basename scores for a literal query. A zero
// score denotes a name below the prefix floor for that pinyin setting.
type ScoredName struct {
	ID                        uint32
	WithPinyin, WithoutPinyin int32
	Kinds, NormalKinds        byte // Reachable visible kinds and the subset outside the recycle bin.
}

// PrefixCounts counts distinct reachable names scoring at least the cached floor.
type PrefixCounts struct{ WithPinyin, WithoutPinyin int }

// View is valid only for the duration of Store.Read. Borrowed names must not escape it.
type View struct {
	Generation                 string
	PruneStructuralDirectories bool                    // Every non-root structural directory in this view is excluded.
	PrefixCounts               map[string]PrefixCounts // Valid only before live updates.
	FrequentByInitial          *[128][]uint32          // Visible frequent ASCII names grouped by folded first byte.
	FrequentMatches            map[string][]ScoredName // Prefix-quality candidates for frequently excluded terms.
	VisibleNames               []uint64                // Optional base-name eligibility bitmap for this query view.
	Base                       *Snapshot
	Delta                      map[uint64]Change
	Cursor                     string
	Revision                   uint64
	Policy                     string
	Query                      *QueryOverlay
}

// OpenStore restores the last published generation and only complete journal batches.
func OpenStore(dir string, preparers ...func(*Snapshot) error) (*Store, error) {
	if len(preparers) > 1 {
		return nil, errors.New("only one snapshot preparer is allowed")
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	s := &Store{dir: dir, delta: make(map[uint64]Change)}
	if len(preparers) != 0 {
		s.prepareSnapshot = preparers[0]
	}
	data, err := os.ReadFile(filepath.Join(dir, "current.json"))
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(data, &s.manifest); err != nil {
		return nil, err
	}
	decoded, err := hex.DecodeString(s.manifest.Generation)
	if err != nil || len(decoded) != 16 || s.manifest.Version != 1 {
		return nil, fmt.Errorf("invalid column generation")
	}
	s.base, err = Open(filepath.Join(dir, s.manifest.Generation+".columns"))
	if err != nil {
		return nil, err
	}
	s.log, err = os.OpenFile(filepath.Join(dir, s.manifest.Generation+".log"), os.O_RDWR, 0600)
	if err != nil {
		s.base.Close()
		return nil, err
	}
	s.cursor = s.manifest.Cursor
	var validBytes int64
	for {
		// The first frame that does not decode ends the committed log. Besides a
		// short write, a crash can leave unsynced frames as zeroed or partial
		// pages; those were never acknowledged, so their owner replays them.
		changes, cursor, size, readErr := readBatch(s.log)
		if readErr != nil {
			break
		}
		if err := s.validateChanges(changes); err != nil {
			s.Close()
			return nil, err
		}
		s.applyMemory(changes, cursor)
		validBytes += size
	}
	if err := s.log.Truncate(validBytes); err != nil {
		s.Close()
		return nil, err
	}
	if _, err := s.log.Seek(validBytes, io.SeekStart); err != nil {
		s.Close()
		return nil, err
	}
	return s, nil
}

// Read pins the current mapping and delta until the callback returns.
func (s *Store) Read(callback func(View) error) error {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.closed {
		return os.ErrClosed
	}
	if s.base == nil {
		return ErrNotReady
	}
	return callback(View{Generation: s.manifest.Generation, Base: s.base, Delta: s.delta, Cursor: s.cursor, Revision: s.revision, Policy: s.manifest.Policy})
}

// QueryProjection derives a search-only view from source facts. PreparePublication
// may run alongside readers and must not mutate their current view.
type QueryProjection interface {
	PreparePublication(*Snapshot, string)
	Project(View, []uint64, bool) View
}

// SetQueryProjection replaces the search-only view after a rule change. The
// projection runs under the query preparation lock and borrows the store lease.
func (s *Store) SetQueryProjection(project QueryProjection) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.projectQuery, s.query, s.projected = project, nil, View{}
}

// ReadQuery prepares or incrementally patches one shared overlay only when a search needs it.
// Ordinary source/status reads must not rebuild query data while the launcher is hidden.
func (s *Store) ReadQuery(callback func(View) error) error {
	return s.Read(func(view View) error {
		// The read lease pins the mapping and delta while queryMu prevents two
		// searches from preparing duplicate overlays for the same state.
		s.queryMu.Lock()
		reset := s.query == nil
		if reset {
			s.query = buildQueryOverlay(view)
		} else if len(s.queryPending) > 0 {
			patchQueryOverlay(view, s.query, s.queryPending)
		}
		view.Query = s.query
		if s.projectQuery != nil {
			if reset || len(s.queryPending) > 0 {
				s.projected = s.projectQuery.Project(view, s.queryPending, reset)
			}
			// Cursor-only checkpoints reuse the projection but still advance the read view.
			s.projected.Revision, s.projected.Cursor = view.Revision, view.Cursor
			view = s.projected
		}
		s.queryPending = s.queryPending[:0]
		s.queryMu.Unlock()
		return callback(view)
	})
}

func (s *Store) Revision() uint64 {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.revision
}

// ReleaseIdleMemory waits for borrowed views before evicting cold mapped pages.
// Hot name bitmaps and hints stay resident so resume queries avoid page faults.
func (s *Store) ReleaseIdleMemory() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed || s.base == nil {
		return nil
	}
	return s.base.releaseIdlePages()
}

// CompactionPlan captures one durable generation and committed journal prefix
// so an external helper process can build the replacement snapshot safely.
type CompactionPlan struct {
	Dir            string `json:"dir"`
	BaseGeneration string `json:"baseGeneration"`
	LogBytes       int64  `json:"logBytes"`
	Revision       uint64 `json:"revision"`
	Cursor         string `json:"cursor"`
	Policy         string `json:"policy"`
	NextGeneration string `json:"nextGeneration"`
}

func isValidGenerationHex(generation string) bool {
	decoded, err := hex.DecodeString(generation)
	return err == nil && len(decoded) == 16
}

func newGenerationToken() (string, error) {
	var token [16]byte
	if _, err := rand.Read(token[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(token[:]), nil
}

// PrepareCompaction flushes any unsynced journal frames and snapshots the
// committed base generation and log prefix for out-of-process compaction.
func (s *Store) PrepareCompaction() (CompactionPlan, error) {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()

	s.mu.RLock()
	var prepErr error
	var logFile *os.File
	unsynced := false
	switch {
	case s.closed:
		prepErr = os.ErrClosed
	case s.base == nil:
		prepErr = ErrNotReady
	case s.writeErr != nil:
		prepErr = s.writeErr
	default:
		unsynced = s.unsynced
		logFile = s.log
	}
	s.mu.RUnlock()
	if prepErr != nil {
		return CompactionPlan{}, prepErr
	}

	if unsynced && logFile != nil {
		syncErr := logFile.Sync()
		s.mu.Lock()
		if syncErr != nil {
			s.writeErr = syncErr
			s.mu.Unlock()
			return CompactionPlan{}, syncErr
		}
		s.unsynced = false
		s.mu.Unlock()
	}

	nextGeneration, err := newGenerationToken()
	if err != nil {
		return CompactionPlan{}, err
	}

	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.closed {
		return CompactionPlan{}, os.ErrClosed
	}
	if s.base == nil {
		return CompactionPlan{}, ErrNotReady
	}
	if s.writeErr != nil {
		return CompactionPlan{}, s.writeErr
	}
	info, err := s.log.Stat()
	if err != nil {
		return CompactionPlan{}, err
	}
	return CompactionPlan{
		Dir:            s.dir,
		BaseGeneration: s.manifest.Generation,
		LogBytes:       info.Size(),
		Revision:       s.revision,
		Cursor:         s.cursor,
		Policy:         s.manifest.Policy,
		NextGeneration: nextGeneration,
	}, nil
}

// Publish writes and validates off the query lock, then rejects a stale build before switching.
// Source coordinators replay events through their captured boundary before calling it.
func (s *Store) Publish(base *Snapshot, cursor, policy string, expectedRevision uint64) (err error) {
	if err := base.Validate(); err != nil {
		return err
	}
	// The caller owns this unpublished snapshot; preparation never mutates a
	// live mapping or extends the query lock's critical section.
	if s.prepareSnapshot != nil {
		if err := s.prepareSnapshot(base); err != nil {
			return err
		}
	}
	generation, err := newGenerationToken()
	if err != nil {
		return err
	}
	s.mu.RLock()
	projection := s.projectQuery
	s.mu.RUnlock()
	if projection != nil {
		projection.PreparePublication(base, generation)
	}
	columnPath := filepath.Join(s.dir, generation+".columns")
	mapped, err := writeAndOpen(columnPath, base)
	if err != nil {
		return err
	}
	return s.commitMappedGeneration(mapped, generation, columnPath, cursor, policy, expectedRevision)
}

// AdoptCompaction validates and atomically publishes a snapshot built out-of-process.
func (s *Store) AdoptCompaction(plan CompactionPlan, writtenHeader []byte) error {
	if !isValidGenerationHex(plan.NextGeneration) || len(writtenHeader) != headerSize {
		return fmt.Errorf("invalid compaction result")
	}
	columnPath := filepath.Join(s.dir, plan.NextGeneration+".columns")
	removeStaged := true
	defer func() {
		if removeStaged {
			_ = os.Remove(columnPath)
		}
	}()

	s.mu.RLock()
	var stateErr error
	switch {
	case s.closed:
		stateErr = os.ErrClosed
	case s.revision != plan.Revision:
		stateErr = ErrStaleBuild
	}
	s.mu.RUnlock()
	if stateErr != nil {
		return stateErr
	}

	mapped, err := openSnapshot(columnPath, writtenHeader)
	if err != nil {
		return err
	}

	s.mu.RLock()
	projection := s.projectQuery
	s.mu.RUnlock()
	if projection != nil {
		projection.PreparePublication(mapped, plan.NextGeneration)
		// Release cold directory/child pages faulted while building visibility.cache.
		_ = mapped.releaseIdlePages()
	}

	removeStaged = false
	return s.commitMappedGeneration(mapped, plan.NextGeneration, columnPath, plan.Cursor, plan.Policy, plan.Revision)
}

func (s *Store) commitMappedGeneration(mapped *Snapshot, generation, columnPath, cursor, policy string, expectedRevision uint64) error {
	logPath := filepath.Join(s.dir, generation+".log")
	manifestPath := filepath.Join(s.dir, generation+".json")
	committed := false
	defer func() {
		if !committed {
			_ = mapped.Close()
			_ = os.Remove(columnPath)
			_ = os.Remove(logPath)
			_ = os.Remove(manifestPath)
		}
	}()
	logFile, err := os.OpenFile(logPath, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0600)
	if err != nil {
		return err
	}
	defer func() {
		if !committed {
			logFile.Close()
		}
	}()
	if err := logFile.Sync(); err != nil {
		return err
	}
	next := manifest{Version: 1, Generation: generation, Cursor: cursor, Policy: policy}
	payload, err := json.Marshal(next)
	if err != nil {
		return err
	}
	file, err := os.OpenFile(manifestPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	_, writeErr := file.Write(payload)
	if writeErr == nil {
		writeErr = file.Sync()
	}
	closeErr := file.Close()
	if writeErr != nil {
		return writeErr
	}
	if closeErr != nil {
		return closeErr
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	s.countsMu.Lock()
	defer s.countsMu.Unlock()
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return os.ErrClosed
	}
	if s.revision != expectedRevision {
		return ErrStaleBuild
	}
	replaced, publishErr := replaceManifest(manifestPath, filepath.Join(s.dir, "current.json"))
	if !replaced {
		return publishErr
	}
	old := s.manifest.Generation
	if s.base != nil {
		_ = s.base.Close()
	}
	if s.log != nil {
		_ = s.log.Close()
	}
	s.base, s.log, s.manifest, s.cursor = mapped, logFile, next, cursor
	s.delta = make(map[uint64]Change)
	s.query = nil
	s.queryPending = nil
	s.unsynced = false
	s.revision++
	s.countRevision++
	s.estimateValid = false
	// A directory fsync can fail after rename succeeded. Keep the published files
	// and in-memory generation aligned instead of deleting the now-referenced data.
	s.writeErr = publishErr
	committed = true
	if old != "" && publishErr == nil {
		_ = os.Remove(filepath.Join(s.dir, old+".columns"))
		_ = os.Remove(filepath.Join(s.dir, old+".log"))
	}
	return publishErr
}

// Apply makes mutations durable before exposing them or advancing the recoverable cursor.
// Its sync also commits every earlier ApplyUnsynced frame.
// A change set larger than one journal frame is published as a new generation
// instead, so a large subtree diff stays atomic rather than failing every retry.
func (s *Store) Apply(changes []Change, cursor string) error {
	return s.apply(changes, cursor, true)
}

// ApplyUnsynced exposes mutations immediately but leaves their frame in the OS
// cache until the next Apply, Publish or Close. A run of many small scoped
// writes then pays one fsync (F_FULLFSYNC on macOS costs milliseconds) at its
// commit point instead of one per write. A crash only loses a suffix of
// unacknowledged frames, which the caller must be able to replay.
func (s *Store) ApplyUnsynced(changes []Change, cursor string) error {
	return s.apply(changes, cursor, false)
}

func (s *Store) apply(changes []Change, cursor string, sync bool) error {
	err := s.applyJournal(changes, cursor, sync)
	if errors.Is(err, errJournalBatchTooLarge) {
		return s.publishWithChanges(context.Background(), changes, cursor)
	}
	return err
}

// applyJournal appends one frame off the query read lock and then exposes it in the overlay.
func (s *Store) applyJournal(changes []Change, cursor string, sync bool) error {
	data, err := encodeBatch(changes, cursor)
	if err != nil {
		return err
	}
	// Lock ordering: writeMu -> countsMu -> mu. Holding writeMu prevents any
	// concurrent writer from modifying s.base/s.delta/s.log while fsync runs
	// without blocking concurrent Read/ReadQuery searches.
	s.writeMu.Lock()
	defer s.writeMu.Unlock()

	s.mu.RLock()
	var logFile *os.File
	var validateErr error
	switch {
	case s.closed:
		validateErr = os.ErrClosed
	case s.base == nil:
		validateErr = ErrNotReady
	case s.writeErr != nil:
		validateErr = s.writeErr
	default:
		validateErr = s.validateChanges(changes)
		logFile = s.log
	}
	s.mu.RUnlock()
	if validateErr != nil {
		return validateErr
	}

	var ioErr error
	if _, err := logFile.Write(data); err != nil {
		ioErr = err
	} else if sync {
		if err := logFile.Sync(); err != nil {
			ioErr = err
		}
	}

	// Counts takes these locks in the same order while traversing a read lease.
	s.countsMu.Lock()
	defer s.countsMu.Unlock()
	s.mu.Lock()
	defer s.mu.Unlock()
	if ioErr != nil {
		s.writeErr = ioErr
		return ioErr
	}
	s.unsynced = !sync
	s.applyMemory(changes, cursor)
	return nil
}

// validateChanges keeps malformed identities and names out of the durable overlay.
func (s *Store) validateChanges(changes []Change) error {
	return validateViewChanges(s.base, s.delta, changes)
}

func validateViewChanges(base *Snapshot, delta map[uint64]Change, changes []Change) error {
	proposed := make(map[uint64]Change, len(changes))
	for _, change := range changes {
		if change.ID == base.IDs[0] || change.ID == change.ParentID {
			return fmt.Errorf("invalid delta identity")
		}
		name := change.Name
		if !change.Deleted && (name == "" || name == "." || name == ".." || strings.ContainsRune(name, 0) || strings.ContainsRune(name, '/') || strings.ContainsRune(name, filepath.Separator) || filepath.VolumeName(name) != "") {
			return fmt.Errorf("invalid delta name")
		}
		if current, ok := proposed[change.ID]; ok && change.Version != 0 && current.Version > change.Version {
			continue
		}
		if current, ok := delta[change.ID]; ok && change.Version != 0 && current.Version > change.Version {
			continue
		}
		if row, ok := base.Row(change.ID); ok && len(base.Versions) != 0 && change.Version != 0 && base.Versions[row] > change.Version {
			continue
		}
		proposed[change.ID] = change
	}
	view := View{Base: base, Delta: delta}
	for id, change := range proposed {
		if change.Deleted {
			continue
		}
		seen := map[uint64]bool{id: true}
		parent := change.ParentID
		for parent != base.IDs[0] {
			if seen[parent] {
				return fmt.Errorf("delta parent cycle")
			}
			seen[parent] = true
			record, ok := view.Lookup(parent)
			if next, exists := proposed[parent]; exists {
				record, ok = next.Record, !next.Deleted
			}
			if !ok {
				break
			}
			if record.Flags&Directory == 0 {
				return fmt.Errorf("delta parent is not a directory")
			}
			parent = record.ParentID
		}
	}
	return nil
}

func (s *Store) applyMemory(changes []Change, cursor string) {
	countsChanged := false
	for _, change := range changes {
		if old, ok := s.delta[change.ID]; ok {
			if change.Version != 0 && old.Version > change.Version || old == change {
				continue
			}
		} else if row, ok := s.base.Row(change.ID); ok && len(s.base.Versions) != 0 && change.Version != 0 && s.base.Versions[row] > change.Version {
			continue
		}
		// Version, name and metadata changes do not affect reachability or counts.
		view := View{Base: s.base, Delta: s.delta}
		old, exists := view.Lookup(change.ID)
		if exists != !change.Deleted || (exists && !change.Deleted && (old.ParentID != change.ParentID || (old.Flags^change.Flags)&(Directory|Structural) != 0)) {
			countsChanged = true
			if s.estimateValid {
				// A moved or removed directory can hide descendants; reconciliation repairs that drift.
				if exists && visibleCountRecord(view, old) {
					s.estimateEntries--
					if old.Flags&Directory == 0 {
						s.estimateFiles--
					}
				}
				if !change.Deleted && visibleCountRecord(view, change.Record) {
					s.estimateEntries++
					if change.Flags&Directory == 0 {
						s.estimateFiles++
					}
				}
				s.estimateDirty = true
			}
		}
		change.Name = strings.Clone(change.Name)
		s.delta[change.ID] = change
		if s.query != nil {
			dirInvolved := (exists && old.Flags&Directory != 0) || (!change.Deleted && change.Flags&Directory != 0)
			if !dirInvolved {
				if row, inBase := s.base.Row(change.ID); inBase && s.base.Flags[row]&Directory != 0 {
					dirInvolved = true
				}
			}
			if dirInvolved || len(s.queryPending) >= 2048 {
				// Directory mutations or huge pending batches invalidate the overlay;
				// ordinary file updates stay queued for incremental ReadQuery patching.
				s.query = nil
				s.queryPending = nil
			} else {
				s.queryPending = append(s.queryPending, change.ID)
			}
		}
	}
	s.cursor = cursor
	s.revision++
	if countsChanged {
		s.countRevision++
		s.estimateFiles = max(0, s.estimateFiles)
		s.estimateEntries = max(0, s.estimateEntries)
	}
}

// visibleCountRecord checks a record's parent without materializing its path.
func visibleCountRecord(view View, record Record) bool {
	if record.Flags&Structural != 0 {
		return false
	}
	if record.ParentID == view.Base.IDs[0] {
		return true
	}
	parent, ok := view.Lookup(record.ParentID)
	return ok && parent.Flags&Directory != 0 && view.Reachable(record.ParentID)
}

// Lookup overlays mutations by stable entry identity, including directory renames.
func (v View) Lookup(id uint64) (Record, bool) {
	if change, ok := v.Delta[id]; ok {
		return change.Record, !change.Deleted
	}
	row, ok := v.Base.Row(id)
	if !ok {
		return Record{}, false
	}
	return v.Base.Record(row), true
}

// Path follows both layers, so deleting a directory also hides its existing descendants.
func (v View) Path(id uint64) (string, bool) {
	if len(v.Delta) == 0 {
		row, ok := v.Base.Row(id)
		if !ok {
			return "", false
		}
		return v.Base.Path(row)
	}

	var local [32]string
	parts := local[:0]
	for steps := 0; id != v.Base.IDs[0]; steps++ {
		if steps > v.Base.Len()+len(v.Delta) {
			return "", false
		}
		record, ok := v.Lookup(id)
		if !ok || steps > 0 && record.Flags&Directory == 0 {
			return "", false
		}
		parts = append(parts, record.Name)
		id = record.ParentID
	}
	for a, b := 0, len(parts)-1; a < b; a, b = a+1, b-1 {
		parts[a], parts[b] = parts[b], parts[a]
	}
	return filepath.Join(v.Base.Root, strings.Join(parts, string(filepath.Separator))), true
}

// Reachable tests ancestry without allocating paths during compaction and counting.
func (v View) Reachable(id uint64) bool {
	for steps := 0; id != v.Base.IDs[0]; steps++ {
		if steps > v.Base.Len()+len(v.Delta) {
			return false
		}
		record, ok := v.Lookup(id)
		if !ok || steps > 0 && record.Flags&Directory == 0 {
			return false
		}
		id = record.ParentID
	}
	return true
}

// Compact returns the build's temporary heap after publication, including failed
// builds. Background compaction can finish after the launcher's last idle GC.
func (s *Store) Compact(ctx context.Context) error {
	err := s.compact(ctx)
	// Keep reclamation outside the build frame so its arrays and intern maps are
	// no longer stack roots. The published store already borrows its mapped columns.
	debug.FreeOSMemory()
	return err
}

func buildCompactedBuilder(ctx context.Context, v View) (*Builder, error) {
	builder := NewBuilderWithCapacity(v.Base.Root, v.Base.IDs[0], v.Base.Len()+len(v.Delta), v.Base.Names())
	for row := 0; row < v.Base.Len(); row++ {
		if row%4096 == 0 {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
		}
		record := v.Base.Record(uint32(row))
		if _, changed := v.Delta[record.ID]; changed {
			continue
		}
		if !v.Reachable(record.ID) {
			continue
		}
		if err := builder.Add(record); err != nil {
			return nil, err
		}
	}
	for _, change := range v.Delta {
		if !change.Deleted && v.Reachable(change.ID) {
			if err := builder.Add(change.Record); err != nil {
				return nil, err
			}
		}
	}
	return builder, nil
}

// CompactFiles replays a prepared base generation and journal prefix in an isolated
// process, writing the replacement snapshot to disk without mutating current.json.
func CompactFiles(ctx context.Context, plan CompactionPlan, prepareSnapshot func(*Snapshot) error) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if plan.Dir == "" || plan.LogBytes < 0 || !isValidGenerationHex(plan.BaseGeneration) || !isValidGenerationHex(plan.NextGeneration) || plan.BaseGeneration == plan.NextGeneration {
		return nil, fmt.Errorf("invalid compaction plan")
	}
	base, err := Open(filepath.Join(plan.Dir, plan.BaseGeneration+".columns"))
	if err != nil {
		return nil, err
	}
	defer base.Close()

	logFile, err := os.Open(filepath.Join(plan.Dir, plan.BaseGeneration+".log"))
	if err != nil {
		return nil, err
	}
	defer logFile.Close()

	delta := make(map[uint64]Change)
	limited := &io.LimitedReader{R: logFile, N: plan.LogBytes}
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		changes, _, _, readErr := readBatch(limited)
		if errors.Is(readErr, io.EOF) {
			break
		}
		if readErr != nil {
			return nil, readErr
		}
		if err := validateViewChanges(base, delta, changes); err != nil {
			return nil, err
		}
		for _, change := range changes {
			if old, ok := delta[change.ID]; ok {
				if change.Version != 0 && old.Version > change.Version || old == change {
					continue
				}
			} else if row, ok := base.Row(change.ID); ok && len(base.Versions) != 0 && change.Version != 0 && base.Versions[row] > change.Version {
				continue
			}
			change.Name = strings.Clone(change.Name)
			delta[change.ID] = change
		}
	}
	if limited.N != 0 {
		return nil, fmt.Errorf("incomplete column journal replay")
	}

	builder, err := buildCompactedBuilder(ctx, View{Base: base, Delta: delta})
	if err != nil {
		return nil, err
	}
	compacted, err := builder.Finish()
	if err != nil {
		return nil, err
	}
	delta = nil
	_ = logFile.Close()
	_ = base.Close()

	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := compacted.Validate(); err != nil {
		return nil, err
	}
	if prepareSnapshot != nil {
		if err := prepareSnapshot(compacted); err != nil {
			return nil, err
		}
	}
	return writeSnapshot(filepath.Join(plan.Dir, plan.NextGeneration+".columns"), compacted)
}

// compact builds from one coherent read view; publication retries belong to the scheduler.
func (s *Store) compact(ctx context.Context) error {
	var builder *Builder
	var cursor, policy string
	var revision uint64
	err := s.Read(func(v View) error {
		cursor, policy, revision = v.Cursor, v.Policy, v.Revision
		var buildErr error
		builder, buildErr = buildCompactedBuilder(ctx, v)
		return buildErr
	})
	if err != nil {
		return err
	}
	base, err := builder.Finish()
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return s.Publish(base, cursor, policy, revision)
}

// publishWithChanges compacts the current view with changes layered on top and
// publishes the result. Rows made unreachable by deleted directories are
// dropped exactly as ordinary compaction drops them.
func (s *Store) publishWithChanges(ctx context.Context, changes []Change, cursor string) error {
	var builder *Builder
	var policy string
	var revision uint64
	err := s.Read(func(v View) error {
		if err := s.validateChanges(changes); err != nil {
			return err
		}
		policy, revision = v.Policy, v.Revision
		// Mirror applyMemory: an older versioned observation never replaces a newer one.
		pending := make(map[uint64]Change, len(changes))
		for _, change := range changes {
			if change.Version != 0 {
				if current, ok := pending[change.ID]; ok && current.Version > change.Version {
					continue
				}
				if current, ok := v.Delta[change.ID]; ok && current.Version > change.Version {
					continue
				}
				if row, ok := v.Base.Row(change.ID); ok && len(v.Base.Versions) != 0 && v.Base.Versions[row] > change.Version {
					continue
				}
			}
			pending[change.ID] = change
		}
		lookup := func(id uint64) (Record, bool) {
			if change, ok := pending[id]; ok {
				return change.Record, !change.Deleted
			}
			return v.Lookup(id)
		}
		reachable := func(id uint64) bool {
			for steps := 0; id != v.Base.IDs[0]; steps++ {
				if steps > v.Base.Len()+len(v.Delta)+len(pending) {
					return false
				}
				record, ok := lookup(id)
				if !ok || steps > 0 && record.Flags&Directory == 0 {
					return false
				}
				id = record.ParentID
			}
			return true
		}
		builder = NewBuilderWithCapacity(v.Base.Root, v.Base.IDs[0], v.Base.Len()+len(v.Delta)+len(pending), v.Base.Names())
		add := func(record Record) error {
			if !reachable(record.ID) {
				return nil
			}
			return builder.Add(record)
		}
		for row := 0; row < v.Base.Len(); row++ {
			if row%4096 == 0 {
				if err := ctx.Err(); err != nil {
					return err
				}
			}
			record := v.Base.Record(uint32(row))
			if _, changed := v.Delta[record.ID]; changed {
				continue
			}
			if _, changed := pending[record.ID]; changed {
				continue
			}
			if err := add(record); err != nil {
				return err
			}
		}
		for id, change := range v.Delta {
			if _, changed := pending[id]; changed || change.Deleted {
				continue
			}
			if err := add(change.Record); err != nil {
				return err
			}
		}
		for _, change := range pending {
			if change.Deleted {
				continue
			}
			if err := add(change.Record); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	base, err := builder.Finish()
	if err != nil {
		return err
	}
	return s.Publish(base, cursor, policy, revision)
}

func (s *Store) Close() error {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return nil
	}
	s.closed = true
	var err error
	if s.base != nil {
		err = s.base.Close()
	}
	if s.log != nil {
		if s.unsynced {
			err = errors.Join(err, s.log.Sync())
		}
		err = errors.Join(err, s.log.Close())
	}
	s.delta = nil
	s.projectQuery, s.projected = nil, View{}
	s.query = nil
	s.queryPending = nil
	return err
}
