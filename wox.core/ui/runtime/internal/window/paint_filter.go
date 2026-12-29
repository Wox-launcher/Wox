package window

// PaintFilter is applied at recording time, before snapshot reuse or native
// encoding. Nested scopes replace their parent's filter instead of stacking.
type PaintFilter interface {
	Color(role string, c Color) Color
	Image(role string, image *Image) *Image
}

// SetPaintFilter returns the previous target for scoped restoration.
func (d *DisplayList) SetPaintFilter(filter PaintFilter) PaintFilter {
	old := d.filter
	d.filter = filter
	return old
}

func (d *DisplayList) SetPaintRole(role string) string {
	old := d.paintRole
	d.paintRole = role
	return old
}

func (d *DisplayList) filterCommand(c *displayCommand) {
	role := d.paintRole
	if role == "" {
		switch c.kind {
		case displayCommandDrawText:
			role = "Text"
		case displayCommandDrawImage:
			role = "Image"
		case displayCommandStrokeRoundedRect:
			role = "Border"
		default:
			role = "Background"
		}
	}
	if c.caret && d.paintRole == "" {
		role = "Caret"
	}
	if c.image != nil {
		c.image = d.filter.Image(role, c.image)
	}
	if c.color.A != 0 {
		c.color = d.filter.Color(role, c.color)
	}
	if c.edge.A != 0 {
		edgeRole := d.paintRole
		if edgeRole == "" {
			edgeRole = "Border"
		}
		c.edge = d.filter.Color(edgeRole, c.edge)
	}
}
