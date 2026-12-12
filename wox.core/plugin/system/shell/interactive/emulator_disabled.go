//go:build !wox_ghostty || !cgo

package interactive

import (
	"errors"
	"strings"
)

const Available = false

func newEmulator(Size) (emulator, error) {
	return nil, errors.New("interactive shell support was not built")
}

func newStaticEmulator(size Size) (emulator, error) {
	return newPlainEmulator(size), nil
}

// plainEmulator renders static/replay text when built without libghostty (e.g. non-cgo unit tests).
type plainEmulator struct {
	size          Size
	text          string
	scrollRow     int
	needle        string
	caseSensitive bool
	matches       [][2]int
	selected      int
}

func newPlainEmulator(size Size) emulator {
	return &plainEmulator{size: size, selected: -1}
}

func (p *plainEmulator) close()                        {}
func (p *plainEmulator) beginCommand()                 {}
func (p *plainEmulator) commandOutput() string         { return p.text }
func (p *plainEmulator) key(Key) []byte                { return nil }
func (p *plainEmulator) paste(s string) ([]byte, bool) { return []byte(s), true }
func (p *plainEmulator) resize(size Size) error        { p.size = size; return nil }
func (p *plainEmulator) scroll(rows int)               { p.scrollRow = max(0, p.scrollRow+rows) }
func (p *plainEmulator) scrollBottom()                 { p.scrollRow = 0 }
func (p *plainEmulator) screenText(bool) string        { return p.text }

func (p *plainEmulator) write(data []byte) []byte {
	p.text += strings.ReplaceAll(string(data), "\r\n", "\n")
	if p.needle != "" {
		p.rebuildMatches()
	}
	return nil
}

func (p *plainEmulator) search(needle string, caseSensitive bool) {
	p.needle = needle
	p.caseSensitive = caseSensitive
	p.selected = -1
	p.rebuildMatches()
	if len(p.matches) > 0 {
		p.selected = 0
	}
}

func (p *plainEmulator) moveSearch(delta int) {
	if len(p.matches) == 0 {
		p.selected = -1
		return
	}
	if p.selected < 0 || p.selected >= len(p.matches) {
		p.selected = 0
	} else {
		p.selected = ((p.selected+delta)%len(p.matches) + len(p.matches)) % len(p.matches)
	}
}

func (p *plainEmulator) rebuildMatches() {
	p.matches = nil
	if p.needle == "" || p.text == "" {
		return
	}
	src, q := p.text, p.needle
	if !p.caseSensitive {
		src, q = strings.ToLower(src), strings.ToLower(q)
	}
	for from := 0; from <= len(src); {
		idx := strings.Index(src[from:], q)
		if idx < 0 {
			break
		}
		start := from + idx
		p.matches = append(p.matches, [2]int{start, start + len(q)})
		from = start + len(q)
	}
}

func (p *plainEmulator) snapshot(size Size) Frame {
	cols, rows := max(1, size.Columns), max(1, size.Rows)
	cells := make([]Cell, cols*rows)
	lines := strings.Split(strings.TrimRight(p.text, "\n"), "\n")
	for r := 0; r < rows && p.scrollRow+r < len(lines); r++ {
		c := 0
		for _, ch := range lines[p.scrollRow+r] {
			if c >= cols {
				break
			}
			cells[r*cols+c] = Cell{Text: string(ch)}
			c++
		}
	}
	return Frame{
		Size:        Size{Columns: cols, Rows: rows, CellWidthPixels: size.CellWidthPixels, CellHeightPixels: size.CellHeightPixels},
		Cells:       cells,
		FullText:    strings.TrimRight(p.text, "\n"),
		SearchTotal: len(p.matches),
		SearchIndex: p.selected,
	}
}
