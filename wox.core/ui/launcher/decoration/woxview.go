package decoration

import "wox/ui/woxview"

// Artwork belongs to a single scene. Its clock and pose bindings are never shared
// with another launcher, a background worker, or a theme preview.
type Artwork struct {
	Outer, Foreground *woxview.Decoration
}

// Compile builds both surfaces directly from Go nodes. The launcher paints the
// foreground from the last outer sample without advancing the simulation twice.
func Compile(outerNode, foregroundNode *woxview.Node) (*Artwork, error) {
	outer, err := woxview.NewDecoration(outerNode)
	if err != nil {
		return nil, err
	}
	art := &Artwork{Outer: outer}
	art.Foreground, err = woxview.NewDecoration(foregroundNode)
	if err != nil {
		return nil, err
	}
	return art, nil
}
