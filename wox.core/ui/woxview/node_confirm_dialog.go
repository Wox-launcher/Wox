package woxview

import (
	"errors"
	"strings"

	"wox/ui/launcher/component"
	"wox/ui/widget"
)

// ConfirmDialogProps describes a controlled two-action modal. Removing the node dismisses it.
type ConfirmDialogProps struct {
	Styled
	Title        string   `json:"title"`
	Message      string   `json:"message,omitempty"`
	CancelLabel  string   `json:"cancelLabel"`
	ConfirmLabel string   `json:"confirmLabel"`
	Destructive  bool     `json:"destructive,omitempty"`
	OnCancel     *Handler `json:"onCancel"`
	OnConfirm    *Handler `json:"onConfirm"`
}

func (p *ConfirmDialogProps) handlers() []namedHandler {
	return append(p.Styled.handlers(), namedHandler{"onCancel", p.OnCancel}, namedHandler{"onConfirm", p.OnConfirm})
}

func (p *ConfirmDialogProps) prepare() error {
	if strings.TrimSpace(p.Title) == "" || strings.TrimSpace(p.CancelLabel) == "" || strings.TrimSpace(p.ConfirmLabel) == "" || p.OnConfirm == nil || p.OnCancel == nil {
		return errors.New("confirm-dialog requires a title, both button labels and both handlers")
	}
	return p.Style.validate()
}

// buildConfirmDialog binds plugin-owned copy and actions to the shared window-local modal.
func buildConfirmDialog(b *builder, node *Node, id string) widget.Widget {
	p := node.Props.(*ConfirmDialogProps)
	return p.Style.wrapOuter(b.theme(), component.WoxConfirmationDialog(component.ConfirmationDialogProps{
		ID: id, Title: b.translate(p.Title), Message: b.translate(p.Message), Theme: b.theme(),
		CancelLabel: b.translate(p.CancelLabel), ConfirmLabel: b.translate(p.ConfirmLabel), Destructive: p.Destructive,
		OnCancel: b.tap(p.OnCancel), OnConfirm: b.tap(p.OnConfirm),
	}))
}
