// Package markdowndoc defines the structured Markdown document shared by editors and converters.
package markdowndoc

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"math"
)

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
	BlockFile      BlockType = "file"
	BlockCustom    BlockType = "custom"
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

// UnmarshalJSON accepts whole-number JSON floats (e.g. 2222.0 from Rust/JS producers)
// while preserving strict unknown-field rejection for woxview schema validation.
func (img *Image) UnmarshalJSON(data []byte) error {
	if bytes.Equal(bytes.TrimSpace(data), []byte("null")) {
		return nil
	}
	var raw struct {
		ID       string   `json:"id"`
		URL      string   `json:"url,omitempty"`
		FileName string   `json:"fileName,omitempty"`
		Width    *float64 `json:"width,omitempty"`
		Height   *float64 `json:"height,omitempty"`
		Scale    *float64 `json:"scale,omitempty"`
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&raw); err != nil {
		return err
	}
	var trailing any
	if err := dec.Decode(&trailing); err != io.EOF {
		if err == nil {
			return fmt.Errorf("unexpected trailing JSON token in image")
		}
		return err
	}
	toInt := func(name string, v *float64) (int, error) {
		if v == nil {
			return 0, nil
		}
		if math.IsNaN(*v) || math.IsInf(*v, 0) || *v < math.MinInt32 || *v > math.MaxInt32 {
			return 0, fmt.Errorf("image %s out of range", name)
		}
		return int(math.Round(*v)), nil
	}
	width, err := toInt("width", raw.Width)
	if err != nil {
		return err
	}
	height, err := toInt("height", raw.Height)
	if err != nil {
		return err
	}
	scale, err := toInt("scale", raw.Scale)
	if err != nil {
		return err
	}
	*img = Image{
		ID:       raw.ID,
		URL:      raw.URL,
		FileName: raw.FileName,
		Width:    width,
		Height:   height,
		Scale:    scale,
	}
	return nil
}

// File is a non-image file attachment block. Local attachments use ID (bytes stay on disk).
type File struct {
	ID       string `json:"id"`
	FileName string `json:"fileName,omitempty"`
	Size     int64  `json:"size,omitempty"`
}

// UnmarshalJSON accepts whole-number JSON floats for Size while preserving strict unknown-field rejection.
func (f *File) UnmarshalJSON(data []byte) error {
	if bytes.Equal(bytes.TrimSpace(data), []byte("null")) {
		return nil
	}
	var raw struct {
		ID       string   `json:"id"`
		FileName string   `json:"fileName,omitempty"`
		Size     *float64 `json:"size,omitempty"`
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&raw); err != nil {
		return err
	}
	var trailing any
	if err := dec.Decode(&trailing); err != io.EOF {
		if err == nil {
			return fmt.Errorf("unexpected trailing JSON token in file")
		}
		return err
	}
	var size int64
	if raw.Size != nil {
		if math.IsNaN(*raw.Size) || math.IsInf(*raw.Size, 0) || *raw.Size < 0 || *raw.Size > float64(math.MaxInt64) {
			return fmt.Errorf("file size out of range")
		}
		size = int64(math.Round(*raw.Size))
	}
	*f = File{
		ID:       raw.ID,
		FileName: raw.FileName,
		Size:     size,
	}
	return nil
}

// CustomBlock references a host-rendered custom slot while keeping optional
// fallback text for character counting, plain-text export, find, and degraded display.
type CustomBlock struct {
	Key          string `json:"key"`
	FallbackText string `json:"fallbackText,omitempty"`
}

// Block is one editable block in a Markdown document.
type Block struct {
	ID      string       `json:"id"`
	Type    BlockType    `json:"type"`
	Text    string       `json:"text,omitempty"`
	Checked bool         `json:"checked,omitempty"`
	Indent  int          `json:"indent,omitempty"`
	Spans   []Span       `json:"spans,omitempty"`
	Table   *Table       `json:"table,omitempty"`
	Image   *Image       `json:"image,omitempty"`
	File    *File        `json:"file,omitempty"`
	Custom  *CustomBlock `json:"custom,omitempty"`
}

// IsStructural reports blocks that sit outside the linear text field, such as tables, images, files, and custom slots.
func (b Block) IsStructural() bool {
	return b.Type == BlockTable || b.Type == BlockImage || b.Type == BlockFile || b.Type == BlockCustom
}

// Document is the versioned rich-text payload exchanged with the Markdown editor.
type Document struct {
	Version int     `json:"version"`
	Blocks  []Block `json:"blocks"`
}
