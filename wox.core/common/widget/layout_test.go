package widget

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// Verify the same twelve-column budget used by Settings and the card Actions panel.
func TestCardLayoutEdits(t *testing.T) {
	l := Layout{Instances: []Instance{{Id: "one", Width: 12}}}
	l.SetWidth(0, 3)
	require.Equal(t, 12, l.Instances[0].Width)
	l.Instances = append(l.Instances, Instance{Id: "two"}, Instance{Id: "three"})
	l.BalanceWidths()
	l.SetWidth(1, 6)
	l.Move(1, 0)
	require.Equal(t, []Instance{{Id: "two", Width: 6}, {Id: "one", Width: 3}, {Id: "three", Width: 3}}, l.Instances)
	l.SetWidth(0, 7)
	require.Equal(t, 6, l.Instances[0].Width)
	l.Instances = append(l.Instances, Instance{Id: "four"})
	l.BalanceWidths()
	l.SetWidth(2, 4)
	for _, instance := range l.Instances {
		require.Equal(t, 3, instance.Width)
	}
	l.Remove(0)
	require.Equal(t, []Instance{{Id: "one", Width: 4}, {Id: "three", Width: 4}, {Id: "four", Width: 4}}, l.Instances)
	l.Remove(0)
	l.Remove(0)
	require.Equal(t, []Instance{{Id: "four", Width: 12}}, l.Instances)
}

// Moving a divider first uses its neighbor's spare columns, then the next card's.
func TestCardDividerAndDropPlacement(t *testing.T) {
	l := Layout{Instances: []Instance{{Id: "a", Width: 4}, {Id: "b", Width: 4}, {Id: "c", Width: 4}}}
	l.MoveDivider(0, 2)
	require.Equal(t, []Instance{{Id: "a", Width: 6}, {Id: "b", Width: 3}, {Id: "c", Width: 3}}, l.Instances)
	l.MoveDivider(1, -1)
	require.Equal(t, []Instance{{Id: "a", Width: 5}, {Id: "b", Width: 3}, {Id: "c", Width: 4}}, l.Instances)
	l.MoveDivider(0, -1)
	l.MoveDivider(1, 12)
	require.Equal(t, []Instance{{Id: "a", Width: 4}, {Id: "b", Width: 5}, {Id: "c", Width: 3}}, l.Instances)
	require.True(t, l.Place("a", "c", true))
	require.Equal(t, []Instance{{Id: "b", Width: 5}, {Id: "c", Width: 3}, {Id: "a", Width: 4}}, l.Instances)
	require.False(t, l.Place("a", "c", true))
	require.True(t, l.Place("a", "b", false))
	require.False(t, l.Place("a", "gone", false))
	require.Equal(t, []Instance{{Id: "a", Width: 4}, {Id: "b", Width: 5}, {Id: "c", Width: 3}}, l.Instances)
}

// Edits may change row membership, but neither divider drags nor moves can borrow columns from another row.
func TestWidgetTwoRowEdits(t *testing.T) {
	var l Layout
	for _, id := range []string{"a", "b", "c", "d", "e", "f", "g"} {
		l.Instances = append(l.Instances, Instance{Id: id})
	}
	l.BalanceWidths()
	l.SetWidth(5, 6)
	l.MoveDivider(3, 2)
	l.MoveDivider(4, 1)
	require.Equal(t, []Instance{{Id: "a", Width: 3}, {Id: "b", Width: 3}, {Id: "c", Width: 3}, {Id: "d", Width: 3},
		{Id: "e", Width: 4}, {Id: "f", Width: 5}, {Id: "g", Width: 3}}, l.Instances)
	require.True(t, l.Place("a", "f", true))
	require.Equal(t, []int{3}, l.RowBreaks)
	require.Equal(t, []Instance{{Id: "b", Width: 4}, {Id: "c", Width: 4}, {Id: "d", Width: 4},
		{Id: "e", Width: 3}, {Id: "f", Width: 3}, {Id: "a", Width: 3}, {Id: "g", Width: 3}}, l.Instances)
	// Only the hovered card returns to the source row when the destination is full.
	require.True(t, l.Place("c", "f", true))
	require.Equal(t, Instance{Id: "f", Width: 4}, l.Instances[1])
	require.Equal(t, Instance{Id: "c", Width: 3}, l.Instances[4])
	l.Remove(1)
	require.Equal(t, []int{2}, l.RowBreaks)
	require.Equal(t, []Instance{{Id: "b", Width: 6}, {Id: "d", Width: 6}, {Id: "e", Width: 3}, {Id: "c", Width: 3},
		{Id: "a", Width: 3}, {Id: "g", Width: 3}}, l.Instances)
	l.MoveDivider(1, 1)
	require.Equal(t, 6, l.Instances[1].Width)
	l.SetWidth(1, 8)
	// Adding next to an instance in a full row spills just the boundary card.
	require.True(t, l.Insert(Instance{Id: "h"}, "c", false))
	require.Equal(t, []int{3}, l.RowBreaks)
	require.Equal(t, 2, l.Index("e"))
	require.True(t, l.Place("h", "e", true))
	require.Equal(t, []int{4}, l.RowBreaks)
	require.Equal(t, 3, l.Index("h"), "membership can change without changing the flat index")
}

// Removing or moving the last card out of a row collapses it without leaving an empty track.
func TestWidgetCollapseEmptyRow(t *testing.T) {
	l := Layout{RowBreaks: []int{1}, Instances: []Instance{{Id: "a", Width: 12}, {Id: "b", Width: 8}, {Id: "c", Width: 4}}}
	l.Remove(0)
	require.Empty(t, l.RowBreaks)
	require.Equal(t, []Instance{{Id: "b", Width: 8}, {Id: "c", Width: 4}}, l.Instances)
	l.RowBreaks = []int{1}
	l.BalanceWidths()
	require.True(t, l.Place("b", "c", false))
	require.Empty(t, l.RowBreaks)
	require.Equal(t, []Instance{{Id: "b", Width: 6}, {Id: "c", Width: 6}}, l.Instances)
}

// Explicit row placement also works before a row fills, up to the same limit as automatic placement.
func TestFiveRowWidgetWall(t *testing.T) {
	var layout Layout
	require.True(t, layout.Insert(Instance{Id: "a"}, "", false))
	require.True(t, layout.Insert(Instance{Id: "b"}, "", false))
	require.True(t, layout.MoveToNewRow("b"))
	require.Equal(t, []int{1}, layout.RowBreaks)
	require.Equal(t, 12, layout.Instances[0].Width)
	require.Equal(t, 12, layout.Instances[1].Width)
	require.True(t, layout.InsertNewRow(Instance{Id: "c"}))
	require.True(t, layout.InsertNewRow(Instance{Id: "d"}))
	require.True(t, layout.InsertNewRow(Instance{Id: "e"}))
	require.False(t, layout.InsertNewRow(Instance{Id: "sixth row"}))
	for _, id := range []string{"f", "g", "h", "i", "j", "k", "l", "m", "n", "o", "p", "q", "r", "s", "t"} {
		require.True(t, layout.Insert(Instance{Id: id}, "", false))
	}
	require.False(t, layout.Insert(Instance{Id: "twenty-first"}, "a", false))
	require.Equal(t, []int{4, 8, 12, 16}, layout.RowBreaks)
	require.True(t, layout.Place("a", "e", true))
	for _, card := range layout.Instances {
		require.Equal(t, 3, card.Width)
	}
}
