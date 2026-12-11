package widget

import "slices"

const (
	RowColumns  = 12
	MinWidth    = 3
	CardsPerRow = RowColumns / MinWidth
	MaxCards    = 2 * CardsPerRow
)

// RowBounds returns the half-open range of the row containing index.
func (l Layout) RowBounds(index int) (int, int) {
	end := l.RowBreak
	if end <= 0 || end >= len(l.Instances) || end > CardsPerRow {
		end = min(CardsPerRow, len(l.Instances))
	}
	if index < end {
		return 0, end
	}
	return end, len(l.Instances)
}

// Remember only non-default breaks and collapse a row once its last card leaves.
func (l *Layout) setRowBreak(first int) {
	l.RowBreak = 0
	if first > 0 && first < len(l.Instances) && first < CardsPerRow {
		l.RowBreak = first
	}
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

// Insert places a new library card and keeps the other row intact whenever the target has room.
func (l *Layout) Insert(card Instance, target string, after bool) bool {
	count := len(l.Instances)
	if count >= MaxCards {
		return false
	}
	_, first := l.RowBounds(0)
	at := count
	second := count - first
	inFirst := second == 0 || second == CardsPerRow
	if target != "" {
		at = l.Index(target)
		if at < 0 {
			return false
		}
		inFirst = at < first
		if after {
			at++
		}
	} else if inFirst {
		at = first
	}
	l.Instances = slices.Insert(l.Instances, at, card)
	oldFirst := first
	if (inFirst && first < CardsPerRow) || (!inFirst && second == CardsPerRow) {
		first++
	}
	l.setRowBreak(first)
	if inFirst || first != oldFirst {
		balanceWidgetRow(l.Instances[:first])
	}
	if !inFirst || len(l.Instances)-first != second {
		balanceWidgetRow(l.Instances[first:])
	}
	return true
}

// Remove reclaims the space in the affected row and preserves the other row's widths.
func (l *Layout) Remove(index int) {
	if index < 0 || index >= len(l.Instances) {
		return
	}
	start, end := l.RowBounds(index)
	_, first := l.RowBounds(0)
	l.Instances = slices.Delete(l.Instances, index, index+1)
	if start == 0 {
		first--
	}
	l.setRowBreak(first)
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
	_, first := l.RowBounds(0)
	balanceWidgetRow(l.Instances[:first])
	balanceWidgetRow(l.Instances[first:])
}

// Place reorders within a row, inserts into a row with room, or exchanges the two pointed cards when full.
func (l *Layout) Place(id, target string, after bool) bool {
	from, to := l.Index(id), l.Index(target)
	if from < 0 || to < 0 || from == to {
		return false
	}
	start, end := l.RowBounds(to)
	crossRow := from < start || from >= end
	if crossRow && end-start == CardsPerRow {
		l.Move(from, to)
		return true
	}
	if after {
		to++
	}
	if from < to {
		to--
	}
	if to == from && !crossRow {
		return false
	}
	_, first := l.RowBounds(0)
	card := l.Instances[from]
	l.Instances = slices.Insert(slices.Delete(l.Instances, from, from+1), to, card)
	if crossRow {
		if from < first {
			first--
		} else {
			first++
		}
		l.setRowBreak(first)
		l.BalanceWidths()
	}
	return true
}

// SameCardWidths compares the geometry captured at drag start, ignoring fresh widget data.
func (l Layout) SameCardWidths(other Layout) bool {
	_, first := l.RowBounds(0)
	_, otherFirst := other.RowBounds(0)
	return first == otherFirst && slices.EqualFunc(l.Instances, other.Instances, func(a, b Instance) bool {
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
