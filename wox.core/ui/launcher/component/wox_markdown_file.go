package component

import (
	"fmt"
	"math"
	"path/filepath"
	"slices"
	"strings"

	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
	"wox/util/markdowndoc"
)

// MarkdownFileActionLabels holds already-translated tooltips for file attachment card actions.
type MarkdownFileActionLabels struct {
	Open, Download, Reveal, Delete, DeleteConfirm string
}

// DeleteMarkdownFile removes one file attachment block and keeps a text block when the document would be empty.
func DeleteMarkdownFile(document markdowndoc.Document, block int) markdowndoc.Document {
	if block < 0 || block >= len(document.Blocks) || document.Blocks[block].Type != markdowndoc.BlockFile {
		return document
	}
	updated := CloneMarkdownDocument(document)
	updated.Blocks = slices.Delete(updated.Blocks, block, block+1)
	return ensureMarkdownDocumentHasTextBlock(updated)
}

// markdownEditorFile renders a compact, interactive attachment card for a non-image file block.
func markdownEditorFile(props MarkdownEditorProps, blockIndex int, block markdowndoc.Block, width float32) (woxwidget.Widget, float32) {
	s := props.Theme.Scaled
	cardWidth := width
	cardHeight := s(56)
	focused := props.FocusedFileBlock == blockIndex
	highlight := focused || props.DocumentSelected

	file := markdowndoc.File{}
	if block.File != nil {
		file = *block.File
	}
	fileName := strings.TrimSpace(file.FileName)
	if fileName == "" {
		fileName = strings.TrimSpace(file.ID)
	}
	if fileName == "" {
		fileName = "Attachment"
	}
	ext := strings.ToUpper(strings.TrimPrefix(filepath.Ext(fileName), "."))
	if ext == "" {
		ext = strings.ToUpper(strings.TrimPrefix(filepath.Ext(file.ID), "."))
	}
	isLocal := true
	if props.FileLocal != nil {
		isLocal = props.FileLocal(file)
	}

	metaParts := make([]string, 0, 3)
	if ext != "" {
		metaParts = append(metaParts, ext)
	}
	if file.Size > 0 {
		metaParts = append(metaParts, formatMarkdownFileSize(file.Size))
	}
	if !isLocal {
		cloudLabel := strings.TrimSpace(props.FileCloudLabel)
		if cloudLabel == "" {
			cloudLabel = "Cloud"
		}
		metaParts = append(metaParts, cloudLabel)
	}
	metaText := strings.Join(metaParts, " · ")

	id := block.ID
	if id == "" {
		id = fmt.Sprintf("%d", blockIndex)
	}
	baseID := fmt.Sprintf("%s.file.%s", props.ID, id)

	badge := markdownFileBadge(ext, props.Theme)
	textChildren := []woxwidget.Widget{
		woxwidget.TextBlock{
			Value:      fileName,
			MaxLines:   1,
			ShrinkWrap: true,
			Style:      woxui.TextStyle{Size: s(SettingsLabelFontSize), Weight: woxui.FontWeightSemibold},
			Color:      props.Theme.Text,
		},
	}
	if metaText != "" {
		textChildren = append(textChildren, woxwidget.Text{
			Value: metaText,
			Style: woxui.TextStyle{Size: s(11)},
			Color: props.Theme.TextSecondary,
		})
	}

	actionColor := props.Theme.TextSecondary
	if actionColor.A == 0 {
		actionColor = props.Theme.BodyText
	}
	actionButtons := make([]woxwidget.Widget, 0, 3)
	labels := props.FileActionLabels
	addActionButton := func(suffix, glyph, label string, onTap func()) {
		if onTap == nil {
			return
		}
		if label == "" {
			label = suffix
		}
		buttonID := baseID + "." + suffix
		button := WoxIconButton(IconButtonProps{
			ID:              buttonID,
			Label:           label,
			Icon:            FormatGlyph(glyph, 16, actionColor),
			Width:           s(28),
			Height:          s(28),
			Radius:          s(6),
			HoverBackground: TitleBarAlpha(actionColor, 20),
			FocusRingColor:  props.Theme.Focus,
			OnTap:           onTap,
			OnHoverAt: func(inside bool, bounds woxui.Rect) {
				if props.OnFileActionHover != nil {
					props.OnFileActionHover(inside, label, bounds)
				}
			},
		})
		actionButtons = append(actionButtons, WoxTooltip(TooltipProps{
			Key:     woxwidget.Key(buttonID + "/hint"),
			Message: label,
			Theme:   props.Theme,
			Child:   button,
		}))
	}

	if props.OnFileOpen != nil {
		if isLocal {
			addActionButton("open", "file-open", labels.Open, func() { props.OnFileOpen(blockIndex) })
		} else {
			addActionButton("download", "file-download", labels.Download, func() { props.OnFileOpen(blockIndex) })
		}
	}
	if isLocal && props.OnFileReveal != nil {
		addActionButton("reveal", "file-reveal", labels.Reveal, func() { props.OnFileReveal(blockIndex) })
	}
	if !props.ReadOnly && props.OnFileDelete != nil {
		deleteLabel := labels.Delete
		if deleteLabel == "" {
			deleteLabel = "Delete file"
		}
		confirmLabel := labels.DeleteConfirm
		if confirmLabel == "" {
			confirmLabel = "Click again to delete"
		}
		actionButtons = append(actionButtons, WoxConfirmIconButton(ConfirmIconButtonProps{
			ID:           baseID + ".delete",
			Label:        deleteLabel,
			ConfirmLabel: confirmLabel,
			IdleIcon:     FormatGlyph("image-delete", 16, actionColor),
			Width:        s(28),
			Height:       s(28),
			Radius:       s(6),
			Tooltip:      true,
			Theme:        props.Theme,
			OnDelete:     func() { props.OnFileDelete(blockIndex) },
			OnHoverAt: func(inside bool, bounds woxui.Rect) {
				if props.OnFileActionHover != nil {
					props.OnFileActionHover(inside, deleteLabel, bounds)
				}
			},
		}))
	}

	rowChildren := []woxwidget.Widget{
		badge,
		woxwidget.Expanded{
			Child: woxwidget.Flex{
				Axis:     woxwidget.Vertical,
				Gap:      s(2),
				Children: textChildren,
			},
		},
	}
	if len(actionButtons) > 0 {
		rowChildren = append(rowChildren, woxwidget.Flex{
			Axis:               woxwidget.Horizontal,
			Gap:                s(4),
			CrossAxisAlignment: woxwidget.CrossAxisCenter,
			Children:           actionButtons,
		})
	}

	borderColor := withAlpha(props.Theme.BodyText, 24)
	borderWidth := float32(1)
	if highlight {
		borderColor = props.Theme.Focus
		if borderColor.A == 0 {
			borderColor = props.Theme.BodyText
		}
		borderWidth = 2
	}

	card := woxwidget.Container{
		Width:       cardWidth,
		Height:      cardHeight,
		Padding:     woxwidget.Insets{Left: s(10), Right: s(10), Top: s(8), Bottom: s(8)},
		Color:       withAlpha(props.Theme.BodyText, 10),
		BorderColor: borderColor,
		BorderWidth: borderWidth,
		Radius:      s(10),
		Child: woxwidget.Flex{
			Axis:               woxwidget.Horizontal,
			Gap:                s(10),
			CrossAxisAlignment: woxwidget.CrossAxisCenter,
			Children:           rowChildren,
		},
	}

	var interactive woxwidget.Widget = card
	if props.OnFileFocus != nil || props.OnFileOpen != nil {
		interactive = woxwidget.Semantics{
			Key:          woxwidget.Key(baseID),
			AutomationID: baseID,
			Role:         woxui.AccessibilityRoleButton,
			Label:        fileName,
			Value:        metaText,
			Actions:      []woxui.AccessibilityAction{woxui.AccessibilityActionActivate},
			OnAction: func(action woxui.AccessibilityAction, _ string) error {
				if action == woxui.AccessibilityActionActivate {
					if props.OnFileOpen != nil {
						props.OnFileOpen(blockIndex)
					} else if props.OnFileFocus != nil {
						props.OnFileFocus(blockIndex)
					}
				}
				return nil
			},
			Child: woxwidget.Gesture{
				ID: baseID,
				OnTap: func() {
					if props.OnFileFocus != nil {
						props.OnFileFocus(blockIndex)
					}
				},
				OnDoubleTap: func() {
					if props.OnFileOpen != nil {
						props.OnFileOpen(blockIndex)
					}
				},
				Child: card,
			},
		}
	}

	return woxwidget.Align{
		Width:      width,
		Height:     cardHeight,
		Horizontal: 0,
		Vertical:   0.5,
		Child:      interactive,
	}, cardHeight
}

func markdownFileBadge(ext string, theme ControlTheme) woxwidget.Widget {
	s := theme.Scaled
	size := s(36)
	accent, hasAccent := markdownFileBadgeAccent(ext)
	bg := withAlpha(theme.BodyText, 18)
	fg := theme.TextSecondary
	if hasAccent {
		bg = withAlpha(accent, 40)
		fg = accent
	}
	var content woxwidget.Widget
	if ext != "" && len([]rune(ext)) <= 4 {
		content = woxwidget.Text{
			Value: ext,
			Style: woxui.TextStyle{Size: s(10), Weight: woxui.FontWeightSemibold},
			Color: fg,
		}
	} else {
		content = FormatGlyph("file-doc", s(18), fg)
	}
	return woxwidget.Container{
		Width:  size,
		Height: size,
		Radius: s(8),
		Color:  bg,
		Child: woxwidget.Align{
			Width:      size,
			Height:     size,
			Horizontal: 0.5,
			Vertical:   0.5,
			Child:      content,
		},
	}
}

func markdownFileBadgeAccent(ext string) (woxui.Color, bool) {
	switch ext {
	case "PDF":
		return woxui.Color{R: 229, G: 72, B: 77, A: 255}, true
	case "DOC", "DOCX", "RTF", "PAGES", "ODT":
		return woxui.Color{R: 59, G: 130, B: 246, A: 255}, true
	case "XLS", "XLSX", "CSV", "TSV", "NUMBERS", "ODS":
		return woxui.Color{R: 34, G: 197, B: 94, A: 255}, true
	case "PPT", "PPTX", "KEY", "ODP":
		return woxui.Color{R: 249, G: 115, B: 22, A: 255}, true
	case "ZIP", "RAR", "7Z", "TAR", "GZ", "BZ2", "XZ":
		return woxui.Color{R: 234, G: 179, B: 8, A: 255}, true
	case "MP3", "WAV", "M4A", "FLAC", "AAC", "OGG":
		return woxui.Color{R: 168, G: 85, B: 247, A: 255}, true
	case "MP4", "MOV", "MKV", "AVI", "WEBM":
		return woxui.Color{R: 236, G: 72, B: 153, A: 255}, true
	case "TXT", "MD", "JSON", "YAML", "YML", "XML", "TOML", "GO", "RS", "TS", "JS", "PY":
		return woxui.Color{R: 99, G: 102, B: 241, A: 255}, true
	default:
		return woxui.Color{}, false
	}
}

func formatMarkdownFileSize(bytes int64) string {
	if bytes < 1024 {
		return fmt.Sprintf("%d B", bytes)
	}
	// Compare the rounded values, so 1048575 bytes reads "1.0 MB", not "1024 KB".
	kb := float64(bytes) / 1024
	if math.Round(kb) < 1024 {
		return fmt.Sprintf("%.0f KB", kb)
	}
	mb := kb / 1024
	if math.Round(mb*10) >= 10*10 {
		return fmt.Sprintf("%.0f MB", mb)
	}
	return fmt.Sprintf("%.1f MB", mb)
}
