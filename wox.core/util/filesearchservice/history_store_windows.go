//go:build windows

package filesearchservice

import (
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"os"
	"path/filepath"
	"sort"

	"wox/util/filesearchservice/protocol"
)

const (
	historySegmentSize  = 4 << 20
	historySegmentLimit = 32
	historyFrameLimit   = 4096
	historyHeaderSize   = 44
)

// A segment is an append-only sequence of checksummed [start, end) intervals.
// Keep only offsets in memory. A crash can tear the last frame, never advance
// the recovered cursor beyond the last complete interval.
type historySegment struct {
	path   string
	start  int64
	frames []historyFrame
	size   int64
}

type historyFrame struct {
	end    int64
	offset int64
}

type historyStore struct {
	prefix   string
	tail     protocol.Boundary
	segments []*historySegment
	writer   *os.File
	latest   []byte
}

// encodeHistoryFrame includes the source identity and both ends in the checksum.
// A batch contains the concatenated record payloads from one bounded USN read.
func encodeHistoryFrame(from protocol.Boundary, end int64, data []byte) []byte {
	buf := make([]byte, historyHeaderSize+len(data))
	copy(buf[4:], "WUH1")
	binary.LittleEndian.PutUint64(buf[8:], from.RootID)
	binary.LittleEndian.PutUint64(buf[16:], from.JournalID)
	binary.LittleEndian.PutUint64(buf[24:], uint64(from.NextUSN))
	binary.LittleEndian.PutUint64(buf[32:], uint64(end))
	binary.LittleEndian.PutUint32(buf[40:], uint32(len(data)))
	copy(buf[historyHeaderSize:], data)
	binary.LittleEndian.PutUint32(buf, crc32.ChecksumIEEE(buf[4:]))
	return buf
}

// decodeHistoryFrame rejects gaps even when the surrounding frames are intact.
func decodeHistoryFrame(buf []byte, from protocol.Boundary) (int64, []byte, error) {
	if len(buf) < historyHeaderSize || string(buf[4:8]) != "WUH1" {
		return 0, nil, io.ErrUnexpectedEOF
	}
	size := binary.LittleEndian.Uint32(buf[40:])
	if size > protocol.MaxPayload || int(size) > len(buf)-historyHeaderSize {
		return 0, nil, io.ErrUnexpectedEOF
	}
	buf = buf[:historyHeaderSize+int(size)]
	end := int64(binary.LittleEndian.Uint64(buf[32:]))
	if crc32.ChecksumIEEE(buf[4:]) != binary.LittleEndian.Uint32(buf) ||
		binary.LittleEndian.Uint64(buf[8:]) != from.RootID || binary.LittleEndian.Uint64(buf[16:]) != from.JournalID ||
		int64(binary.LittleEndian.Uint64(buf[24:])) != from.NextUSN || end <= from.NextUSN {
		return 0, nil, errors.New("invalid USN history interval")
	}
	return end, buf[historyHeaderSize:], nil
}

// restore keeps the newest contiguous suffix. Missing history can still be
// recovered by the native journal, but must never look like an empty replay.
func (s *historyStore) restore(current protocol.Boundary) error {
	s.tail = current
	paths, err := filepath.Glob(s.prefix + "*.usn")
	if err != nil {
		return err
	}
	for _, path := range paths {
		info, err := os.Stat(path)
		if err != nil {
			return err
		}
		if info.Size() > historySegmentSize || info.Size() < historyHeaderSize {
			if err := os.Remove(path); err != nil {
				return err
			}
			continue
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if len(data) < historyHeaderSize {
			return io.ErrUnexpectedEOF
		}
		start := int64(binary.LittleEndian.Uint64(data[24:]))
		segment := &historySegment{path: path, start: start}
		cursor := current
		cursor.NextUSN = start
		for len(data) > 0 && len(segment.frames) < historyFrameLimit {
			end, records, err := decodeHistoryFrame(data, cursor)
			if err != nil || end > current.NextUSN {
				break
			}
			segment.frames = append(segment.frames, historyFrame{end, segment.size})
			length := historyHeaderSize + len(records)
			segment.size += int64(length)
			data = data[length:]
			cursor.NextUSN = end
		}
		if len(segment.frames) == 0 || start < 0 || path != s.segmentPath(start) {
			if err := os.Remove(path); err != nil {
				return err
			}
			continue
		}
		if len(data) > 0 {
			if err := os.Truncate(path, segment.size); err != nil {
				return err
			}
		}
		if start != s.tail.NextUSN {
			if err := s.prune(s.tail.NextUSN, 0); err != nil {
				return err
			}
		}
		s.segments = append(s.segments, segment)
		s.tail = cursor
	}
	if err := s.prune(0, historySegmentLimit); err != nil {
		return err
	}
	if len(s.segments) > 0 {
		s.writer, err = os.OpenFile(s.segments[len(s.segments)-1].path, os.O_WRONLY|os.O_APPEND, 0600)
	}
	return err
}

func (s *historyStore) segmentPath(start int64) string {
	return fmt.Sprintf("%s%016x.usn", s.prefix, start)
}

// prune removes complete acknowledged segments or the oldest excess segments.
// A client behind the retention floor must go through native gap validation.
func (s *historyStore) prune(ack int64, limit int) error {
	for len(s.segments) > 0 {
		first := s.segments[0]
		if len(s.segments) == 1 && s.writer != nil {
			break
		}
		if len(s.segments) <= limit && first.frames[len(first.frames)-1].end > ack {
			break
		}
		if err := os.Remove(first.path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		s.segments = s.segments[1:]
	}
	return nil
}

func (s *historyStore) close() error {
	if s.writer == nil {
		return nil
	}
	err := errors.Join(s.writer.Sync(), s.writer.Close())
	s.writer = nil
	return err
}

// append writes a whole interval before making it visible to any client.
func (s *historyStore) append(end int64, data []byte) error {
	if end <= s.tail.NextUSN || len(data) > protocol.MaxPayload {
		return errors.New("invalid USN history batch")
	}
	frame := encodeHistoryFrame(s.tail, end, data)
	var segment *historySegment
	if s.writer != nil {
		segment = s.segments[len(s.segments)-1]
		if segment.size+int64(len(frame)) > historySegmentSize || len(segment.frames) >= historyFrameLimit {
			if err := s.close(); err != nil {
				return err
			}
		}
	}
	if s.writer == nil {
		if err := s.prune(0, historySegmentLimit-1); err != nil {
			return err
		}
		segment = &historySegment{start: s.tail.NextUSN, path: s.segmentPath(s.tail.NextUSN)}
		file, err := os.OpenFile(segment.path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			return err
		}
		s.writer = file
	}
	if _, err := s.writer.Write(frame); err != nil {
		return err
	}
	if segment.size == 0 {
		s.segments = append(s.segments, segment)
	}
	segment.frames = append(segment.frames, historyFrame{end, segment.size})
	segment.size += int64(len(frame))
	// The live subscriber normally consumes this immutable frame immediately.
	// Avoid reopening the log and reading back every write.
	s.latest = frame[historyHeaderSize:]
	s.tail.NextUSN = end
	return nil
}

// read batches adjacent intervals for a single v3 checkpoint. A native read
// or a new snapshot may have stopped partway through the first saved batch.
func (s *historyStore) read(cursor protocol.Boundary) ([]byte, int64, error) {
	if !sameVolume(s.tail, cursor) {
		return nil, 0, ErrFactsReset
	}
	for _, seg := range s.segments {
		i := sort.Search(len(seg.frames), func(i int) bool { return seg.frames[i].end > cursor.NextUSN })
		if i == len(seg.frames) {
			continue
		}
		if cursor.NextUSN < seg.start {
			break
		}
		start := seg.start
		if i > 0 {
			start = seg.frames[i-1].end
		}
		if start == cursor.NextUSN && seg.frames[i].end == s.tail.NextUSN && s.latest != nil {
			return s.latest, s.tail.NextUSN, nil
		}
		offset := seg.frames[i].offset
		j := i + 1
		for j < len(seg.frames) && seg.frames[j].offset-offset < protocol.TargetBatchSize {
			next := seg.size
			if j+1 < len(seg.frames) {
				next = seg.frames[j+1].offset
			}
			if next-offset > protocol.MaxPayload {
				break
			}
			j++
		}
		limit := seg.size
		if j < len(seg.frames) {
			limit = seg.frames[j].offset
		}
		buf := make([]byte, limit-offset)
		file, err := os.Open(seg.path)
		if err != nil {
			return nil, 0, err
		}
		_, err = file.ReadAt(buf, offset)
		file.Close()
		if err != nil {
			return nil, 0, err
		}
		requested := cursor.NextUSN
		cursor.NextUSN = start
		var batch []byte
		for len(buf) > 0 {
			end, records, err := decodeHistoryFrame(buf, cursor)
			if err != nil {
				return nil, 0, err
			}
			if cursor.NextUSN < requested {
				err = protocol.VisitEntries(records, func(entry protocol.Entry) error {
					if entry.USN < requested {
						return nil
					}
					var appendErr error
					batch, appendErr = protocol.AppendEntry(batch, entry)
					return appendErr
				})
				if err != nil {
					return nil, 0, err
				}
			} else {
				batch = append(batch, records...)
			}
			cursor.NextUSN = end
			buf = buf[historyHeaderSize+len(records):]
		}
		return batch, cursor.NextUSN, nil
	}
	return nil, 0, ErrFactsReset
}
