package widget

import "slices"

const (
	RowColumns  = 12
	MinWidth    = 3
	CardsPerRow = RowColumns / MinWidth
	MaxRows     = 4
	MaxCards    = MaxRows * CardsPerRow
)

// RowAt returns the row number and half-open bounds of a saved slot.
func (l Layout) RowAt(index int) (row, start, end int) {
	for _, boundary := range l.RowBreaks {
		if boundary <= start || boundary >= len(l.Instances) {
			break
		}
		if index < boundary {
			return row, start, boundary
		}
		row++
		start = boundary
	}
	// Older automatic layouts have no explicit row boundaries.
	packedRows := max(0, index-start) / CardsPerRow
	start += packedRows * CardsPerRow
	return row + packedRows, start, min(start+CardsPerRow, len(l.Instances))
}

func (l Layout) RowBounds(index int) (int, int) {
	_, start, end := l.RowAt(index)
	return start, end
}

// rowSizes records membership before editing the flat list of instances.
func (l Layout) rowSizes() []int {
	var sizes []int
	for start := 0; start < len(l.Instances); {
		_, end := l.RowBounds(start)
		sizes = append(sizes, end-start)
		start = end
	}
	return sizes
}

// setRowSizes creates a fresh set of boundaries so a drag preview never mutates its source.
func (l *Layout) setRowSizes(sizes []int) {
	l.RowBreaks = nil
	start := 0
	for _, size := range sizes {
		if size > 0 {
			if start > 0 {
				l.RowBreaks = append(l.RowBreaks, start)
			}
			start += size
		}
	}
}

// RowCount includes occupied rows even when a provider is temporarily unavailable.
func (l Layout) RowCount() int {
	if len(l.Instances) == 0 {
		return 0
	}
	last, _, _ := l.RowAt(len(l.Instances) - 1)
	return last + 1
}

// MaxWidth reserves the minimum width for every other card, including unavailable plugins.
func MaxWidth(count int) int {
	return RowColumns - (count-1)*MinWidth
}

func (l Layout) Index(id string) int {
	return slices.IndexFunc(l.Instances, func(instance Instance) bool { return instance.Id == id })
}

// SetWidth shares the remaining columns among siblings. A single card always fills the row.
func (l *Layout) SetWidth(index, width int) {
	if index < 0 || index >= len(l.Instances) {
		return
	}
	start, end := l.RowBounds(index)
	row := l.Instances[start:end]
	index -= start
	if len(row) < 2 || width < MinWidth || width > MaxWidth(len(row)) || width == row[index].Width {
		return
	}
	row[index].Width = width
	remaining, count := RowColumns-width, len(row)-1
	for i := range row {
		if i != index {
			row[i].Width = remaining / count
			remaining -= row[i].Width
			count--
		}
	}
}

// Within a row widths travel with the cards. Across rows keep both column budgets intact.
func (l *Layout) Move(index, target int) {
	if index >= 0 && index < len(l.Instances) && target >= 0 && target < len(l.Instances) {
		start, end := l.RowBounds(index)
		if target < start || target >= end {
			l.Instances[index].Width, l.Instances[target].Width = l.Instances[target].Width, l.Instances[index].Width
		}
		l.Instances[index], l.Instances[target] = l.Instances[target], l.Instances[index]
	}
}

// Insert preserves the targeted position. A full row spills its boundary card
// toward a row with room before growing the wall.
func (l *Layout) Insert(card Instance, target string, after bool) bool {
	if len(l.Instances) >= MaxCards {
		return false
	}
	sizes := l.rowSizes()
	if len(sizes) == 0 {
		if target != "" {
			return false
		}
		return l.InsertNewRow(card)
	}
	row := len(sizes) - 1
	at := len(l.Instances)
	if target != "" {
		at = l.Index(target)
		if at < 0 {
			return false
		}
		row, _, _ = l.RowAt(at)
		if after {
			at++
		}
	}
	room := row
	for room < len(sizes) && sizes[room] == CardsPerRow {
		room++
	}
	if room == len(sizes) && (target != "" || len(sizes) == MaxRows) {
		for i := row - 1; i >= 0; i-- {
			if sizes[i] < CardsPerRow {
				room = i
				break
			}
		}
	}
	if room == len(sizes) {
		sizes = append(sizes, 0)
	}
	// With no drop target, append directly to the available row.
	if target == "" && room < row {
		row = room
		at = 0
		for _, size := range sizes[:row+1] {
			at += size
		}
	}
	sizes[room]++
	l.Instances = slices.Insert(l.Instances, at, card)
	l.setRowSizes(sizes)
	start := 0
	for i, size := range sizes {
		if i >= min(room, row) && i <= max(room, row) {
			balanceWidgetRow(l.Instances[start : start+size])
		}
		start += size
	}
	return true
}

// InsertNewRow appends a full-width card in the editor's explicit new-row target.
func (l *Layout) InsertNewRow(card Instance) bool {
	sizes := l.rowSizes()
	if len(sizes) >= MaxRows {
		return false
	}
	card.Width = RowColumns
	l.Instances = append(l.Instances, card)
	l.setRowSizes(append(sizes, 1))
	return true
}

// MoveToNewRow splits a card from its siblings without disturbing the intervening rows.
func (l *Layout) MoveToNewRow(id string) bool {
	index := l.Index(id)
	if index < 0 || l.RowCount() >= MaxRows {
		return false
	}
	start, end := l.RowBounds(index)
	if end-start == 1 && end == len(l.Instances) {
		return false
	}
	card := l.Instances[index]
	l.Remove(index)
	return l.InsertNewRow(card)
}

// Remove reclaims the space in the affected row and collapses empty rows.
func (l *Layout) Remove(index int) {
	if index < 0 || index >= len(l.Instances) {
		return
	}
	row, start, end := l.RowAt(index)
	sizes := l.rowSizes()
	sizes[row]--
	l.Instances = slices.Delete(l.Instances, index, index+1)
	l.setRowSizes(sizes)
	balanceWidgetRow(l.Instances[start : end-1])
}

func balanceWidgetRow(row []Instance) {
	remaining := RowColumns
	for i := range row {
		row[i].Width = remaining / (len(row) - i)
		remaining -= row[i].Width
	}
}

// BalanceWidths gives every occupied row its own twelve-column budget.
func (l *Layout) BalanceWidths() {
	for start := 0; start < len(l.Instances); {
		_, end := l.RowBounds(start)
		balanceWidgetRow(l.Instances[start:end])
		start = end
	}
}

// Place reorders within a row, inserts into a row with room, or exchanges the two pointed cards when full.
func (l *Layout) Place(id, target string, after bool) bool {
	from, to := l.Index(id), l.Index(target)
	if from < 0 || to < 0 || from == to {
		return false
	}
	start, end := l.RowBounds(to)
	if from < start || from >= end {
		if end-start == CardsPerRow {
			l.Move(from, to)
			return true
		}
		card := l.Instances[from]
		l.Remove(from)
		return l.Insert(card, target, after)
	}
	if after {
		to++
	}
	if from < to {
		to--
	}
	if to == from {
		return false
	}
	card := l.Instances[from]
	l.Instances = slices.Insert(slices.Delete(l.Instances, from, from+1), to, card)
	return true
}

// SameCardWidths compares the geometry captured at drag start, ignoring fresh widget data.
func (l Layout) SameCardWidths(other Layout) bool {
	return slices.Equal(l.rowSizes(), other.rowSizes()) && slices.EqualFunc(l.Instances, other.Instances, func(a, b Instance) bool {
		return a.Id == b.Id && a.Width == b.Width
	})
}

// MoveDivider takes whole columns from the nearest cards on the shrinking side.
// A card already at minimum width moves with the divider until its neighbor can yield space.
func (l *Layout) MoveDivider(after, delta int) {
	if after < 0 || after >= len(l.Instances)-1 || delta == 0 {
		return
	}
	start, end := l.RowBounds(after)
	row := l.Instances[start:end]
	after -= start
	if after == len(row)-1 {
		return
	}
	receiver, step := after, 1
	if delta < 0 {
		receiver, step, delta = after+1, -1, -max(delta, -RowColumns)
	}
	for i := receiver + step; i >= 0 && i < len(row) && delta > 0; i += step {
		take := min(delta, row[i].Width-MinWidth)
		row[i].Width -= take
		row[receiver].Width += take
		delta -= take
	}
}
