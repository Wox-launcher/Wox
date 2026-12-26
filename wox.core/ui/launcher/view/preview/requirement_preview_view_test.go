package preview

import (
	"testing"

	woxcomponent "wox/ui/launcher/component"
	woxui "wox/ui/runtime"
	woxwidget "wox/ui/widget"
)

func TestRequirementPreviewMessageRendersMarkdownLinks(t *testing.T) {
	opened := ""
	view := QueryFormPreviewView(QueryFormPreviewProps{ID: "requirement-form",
		Width: 420, Height: 280, Title: "Mixdeck needs configuration",
		Message: "Create an app at [Mixdeck Dashboard](https://developer.mixdeck.example/dashboard).",
		Theme:   woxcomponent.Theme{}, OnOpenLink: func(target string) { opened = target },
	})
	link, ok := findSemanticsByAutomationID(view, "requirement-form-message-link-1")
	if !ok || link.Role != woxui.AccessibilityRoleLink {
		t.Fatal("missing setup link")
	}
	_ = link.OnAction(woxui.AccessibilityActionActivate, "")
	if opened != "https://developer.mixdeck.example/dashboard" {
		t.Fatalf("opened link = %q, want the requirement message target", opened)
	}
}

func TestRequirementPreviewExposesSaveError(t *testing.T) {
	const message = "failed to persist setting"
	view := QueryFormPreviewView(QueryFormPreviewProps{ID: "requirement-form",
		Width: 420, Height: 280, Title: "Query Requirement Smoke needs configuration",
		Error: message, Theme: woxcomponent.Theme{},
	})
	errorNode, ok := findSemanticsByAutomationID(view, "requirement-form-error")
	if !ok {
		t.Fatal("requirement save error is missing requirement-form-error")
	}
	if errorNode.Role != woxui.AccessibilityRoleText || errorNode.Label != message || errorNode.Value != message {
		t.Fatalf("requirement save error = %#v, want labeled text %q", errorNode, message)
	}
	if errorNode.LiveRegion != woxui.AccessibilityLiveRegionPolite {
		t.Fatalf("requirement save error live region = %q, want polite", errorNode.LiveRegion)
	}
}

// findSemanticsByAutomationID walks a preview widget tree for one stable automation node.
func findSemanticsByAutomationID(widget woxwidget.Widget, automationID string) (woxwidget.Semantics, bool) {
	var children []woxwidget.Widget
	switch node := widget.(type) {
	case woxwidget.Semantics:
		if node.AutomationID == automationID {
			return node, true
		}
		return findSemanticsByAutomationID(node.Child, automationID)
	case woxwidget.Keyed:
		return findSemanticsByAutomationID(node.Child, automationID)
	case woxwidget.Container:
		return findSemanticsByAutomationID(node.Child, automationID)
	case woxwidget.Constrained:
		return findSemanticsByAutomationID(node.Child, automationID)
	case woxwidget.Expanded:
		return findSemanticsByAutomationID(node.Child, automationID)
	case woxwidget.Align:
		return findSemanticsByAutomationID(node.Child, automationID)
	case woxwidget.ScrollView:
		return findSemanticsByAutomationID(node.Child, automationID)
	case woxwidget.Flex:
		children = node.Children
	case woxwidget.Wrap:
		children = node.Children
	}
	for _, child := range children {
		if found, ok := findSemanticsByAutomationID(child, automationID); ok {
			return found, true
		}
	}
	return woxwidget.Semantics{}, false
}
