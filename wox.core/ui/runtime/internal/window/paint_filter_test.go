package window

import "testing"

type edgeRoleProbe []string

func (p *edgeRoleProbe) Color(role string, c Color) Color { *p = append(*p, role); return c }
func (p *edgeRoleProbe) Image(_ string, i *Image) *Image  { return i }

func TestPaintRoleEdgesAndClear(t *testing.T) {
	var log edgeRoleProbe
	var list DisplayList
	list.SetPaintFilter(&log)
	list.Clear(Color{})
	list.Clear(Color{A: 255})
	c := displayCommand{edge: Color{A: 255}}
	list.filterCommand(&c)
	list.SetPaintRole("Decoration")
	list.filterCommand(&c)
	if len(log) != 3 || log[0] != "Background" || log[1] != "Border" || log[2] != "Decoration" {
		t.Fatal(log)
	}
}
