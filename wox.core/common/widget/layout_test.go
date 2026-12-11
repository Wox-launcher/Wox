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
