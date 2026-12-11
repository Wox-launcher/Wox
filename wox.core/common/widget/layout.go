package widget

import "slices"

const (
	RowColumns = 12
	MinWidth   = 3
	MaxCards   = RowColumns / MinWidth
)

// MaxWidth reserves the minimum width for every other card, including unavailable plugins.
func MaxWidth(count int) int {
	return RowColumns - (count-1)*MinWidth
}

func (l Layout) Index(id string) int {
	return slices.IndexFunc(l.Instances, func(instance Instance) bool { return instance.Id == id })
}

// SetWidth shares the remaining columns among siblings. A single card always fills the row.
func (l *Layout) SetWidth(index, width int) {
	if len(l.Instances) < 2 || index < 0 || index >= len(l.Instances) || width < MinWidth || width > MaxWidth(len(l.Instances)) || width == l.Instances[index].Width {
		return
	}
	l.Instances[index].Width = width
	remaining, count := RowColumns-width, len(l.Instances)-1
	for i := range l.Instances {
		if i != index {
			l.Instances[i].Width = remaining / count
			remaining -= l.Instances[i].Width
			count--
		}
	}
}

// Move swaps instances without changing their widths or settings.
func (l *Layout) Move(index, target int) {
	if index >= 0 && index < len(l.Instances) && target >= 0 && target < len(l.Instances) {
		l.Instances[index], l.Instances[target] = l.Instances[target], l.Instances[index]
	}
}

// Remove reclaims the deleted instance's space for the remaining cards.
func (l *Layout) Remove(index int) {
	if index >= 0 && index < len(l.Instances) {
		l.Instances = slices.Delete(l.Instances, index, index+1)
		l.BalanceWidths()
	}
}

// BalanceWidths gives each card an equal share when the number of instances changes.
func (l *Layout) BalanceWidths() {
	remaining := RowColumns
	for i := range l.Instances {
		l.Instances[i].Width = remaining / (len(l.Instances) - i)
		remaining -= l.Instances[i].Width
	}
}

// Place inserts a card beside a stable neighbor without swapping intervening cards.
func (l *Layout) Place(id, target string, after bool) bool {
	from, to := l.Index(id), l.Index(target)
	if from < 0 || to < 0 || from == to {
		return false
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
	return slices.EqualFunc(l.Instances, other.Instances, func(a, b Instance) bool {
		return a.Id == b.Id && a.Width == b.Width
	})
}

// MoveDivider takes whole columns from the nearest cards on the shrinking side.
// A card already at minimum width moves with the divider until its neighbor can yield space.
func (l *Layout) MoveDivider(after, delta int) {
	if after < 0 || after >= len(l.Instances)-1 || delta == 0 {
		return
	}
	receiver, step := after, 1
	if delta < 0 {
		receiver, step, delta = after+1, -1, -max(delta, -RowColumns)
	}
	for i := receiver + step; i >= 0 && i < len(l.Instances) && delta > 0; i += step {
		take := min(delta, l.Instances[i].Width-MinWidth)
		l.Instances[i].Width -= take
		l.Instances[receiver].Width += take
		delta -= take
	}
}
