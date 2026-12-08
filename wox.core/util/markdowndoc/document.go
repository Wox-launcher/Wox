// Package markdowndoc defines the structured Markdown document shared by editors and converters.
package markdowndoc

// Version is the persisted and wire document format version.
const Version = 1

// BlockType identifies the visual and semantic role of one document block.
type BlockType string

const (
	BlockParagraph BlockType = "paragraph"
	BlockHeading1  BlockType = "heading1"
	BlockHeading2  BlockType = "heading2"
	BlockHeading3  BlockType = "heading3"
	BlockQuote     BlockType = "quote"
	BlockCode      BlockType = "code"
	BlockBullet    BlockType = "bullet"
	BlockOrdered   BlockType = "ordered"
	BlockTask      BlockType = "task"
	BlockDivider   BlockType = "divider"
	BlockTable     BlockType = "table"
	BlockImage     BlockType = "image"
	MaximumIndent            = 2
)

// Span stores one inline style range using rune offsets within its block.
type Span struct {
	Start     int    `json:"start"`
	End       int    `json:"end"`
	Bold      bool   `json:"bold,omitempty"`
	Italic    bool   `json:"italic,omitempty"`
	Underline bool   `json:"underline,omitempty"`
	Strike    bool   `json:"strike,omitempty"`
	Code      bool   `json:"code,omitempty"`
	Link      string `json:"link,omitempty"`
}

// TableCell is one editable table cell with the same inline styles as a text block.
type TableCell struct {
	Text  string `json:"text,omitempty"`
	Spans []Span `json:"spans,omitempty"`
}

// Table is the structured payload for a GFM table block.
type Table struct {
	HeaderRows int           `json:"headerRows,omitempty"`
	Rows       [][]TableCell `json:"rows"`
}

// Image is a picture block. Local attachments use ID (bytes stay on disk).
// Remote http(s) pictures use URL and are not copied into attachments.
// Scale is a display-width percent (20-100). Zero means 100% so full-size images omit the field.
type Image struct {
	ID       string `json:"id"`
	URL      string `json:"url,omitempty"`
	FileName string `json:"fileName,omitempty"`
	Width    int    `json:"width,omitempty"`
	Height   int    `json:"height,omitempty"`
	Scale    int    `json:"scale,omitempty"`
}

// Block is one editable block in a Markdown document.
type Block struct {
	ID      string    `json:"id"`
	Type    BlockType `json:"type"`
	Text    string    `json:"text,omitempty"`
	Checked bool      `json:"checked,omitempty"`
	Indent  int       `json:"indent,omitempty"`
	Spans   []Span    `json:"spans,omitempty"`
	Table   *Table    `json:"table,omitempty"`
	Image   *Image    `json:"image,omitempty"`
}

// IsStructural reports blocks that sit outside the linear text field, such as tables and images.
func (b Block) IsStructural() bool {
	return b.Type == BlockTable || b.Type == BlockImage
}

// Document is the versioned rich-text payload exchanged with the Markdown editor.
type Document struct {
	Version int     `json:"version"`
	Blocks  []Block `json:"blocks"`
}
