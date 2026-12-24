package preview

import (
	"fmt"
	"testing"

	ui "wox/ui/runtime"
	w "wox/ui/widget"
)

func TestChatQuestionKeepsActionAndSelectedOptionVisible(t *testing.T) {
	for _, density := range []float32{.9, 1, 1.1, 1.2} {
		for _, size := range []ui.Size{{Width: 640, Height: 480}, {Width: 780, Height: 420}, {Width: 380, Height: 320}} {
			t.Run(fmt.Sprintf("%.0fx%.0f-%.1f", size.Width, size.Height, density), func(t *testing.T) {
				q := ChatQuestionProps{Key: "q", Question: "Which keyboard shortcuts?", DensityScale: density, RecommendedLabel: "Recommended", CancelLabel: "Cancel", SubmitLabel: "Submit", AnswerHint: "Your answer", OnSubmit: func() {}, OnCancel: func() {}}
				for i := range 12 {
					q.Options = append(q.Options, ChatQuestionOptionProps{ID: fmt.Sprintf("choice-%d", i), Title: "Shortcuts", Subtitle: "Show these commands", Recommended: i == 0, Selected: i == 0, OnSelect: func() {}})
				}
				props := ChatConversationProps{Question: &q, ChatPreviewProps: ChatPreviewProps{Key: "c", Width: size.Width, Height: size.Height,
					Header:   &ChatHeaderProps{Width: size.Width - 20, Height: 52, Key: "c"},
					Messages: ChatMessagesProps{Key: "c", EmptyMessage: "New conversation"},
					Input:    ChatInputProps{Key: "c", DensityScale: density, Editing: ui.TextEditingState{Text: "keep draft"}, Attachments: []ChatAttachmentProps{{Kind: "file", Label: "file"}}}}}
				host := w.NewHost(func(ui.FrameInfo) w.Widget { return ChatConversation(props) })
				host.AttachServices(terminalPreviewHostServices{})
				defer host.Dispose()
				frame := func() {
					host.Frame(&ui.DisplayList{}, ui.FrameInfo{Size: size, Scale: 2, PixelSize: ui.PixelSize{Width: int(size.Width * 2), Height: int(size.Height * 2)}})
				}
				check := func(choice string, custom, enabled bool) {
					frame()
					frame()
					bounds := map[string]ui.Rect{}
					for _, node := range host.Snapshot().Tree.Nodes {
						bounds[node.AutomationID] = node.Bounds
						if node.AutomationID == "chat-question-submit" && node.Enabled != enabled {
							t.Errorf("enabled=%v, want %v", node.Enabled, enabled)
						}
					}
					if _, ok := bounds["chat-input-c"]; ok {
						t.Fatal("draft remained mounted during a question")
					}
					if _, ok := bounds["chat-question-input-q"]; ok != custom {
						t.Fatalf("custom editor visible=%v", ok)
					}
					ids := []string{choice, "chat-question-cancel", "chat-question-submit"}
					if custom {
						ids = append(ids, "chat-question-input-q")
					}
					for _, id := range ids {
						b := bounds[id]
						if b.Width <= 0 || b.Height <= 0 || b.Y < 0 || b.Y+b.Height > size.Height || b.X < 0 || b.X+b.Width > size.Width {
							t.Fatalf("%s outside chat: %+v", id, b)
						}
					}
					list, selected := bounds["chat-options-q"], bounds[choice]
					if selected.Y < list.Y-1 || selected.Y+selected.Height > list.Y+list.Height+1 {
						t.Fatalf("selected %+v outside list %+v", selected, list)
					}
					if custom {
						field := bounds["chat-question-input-q"]
						if field.Y < list.Y+list.Height || field.Y+field.Height > bounds["chat-question-submit"].Y {
							t.Fatal("answer overlaps list or actions")
						}
					}
				}
				check("choice-0", false, true)
				q.Options[0].Selected = false
				q.Options[11].Selected = true
				q.Input = &ChatQuestionInputProps{Focused: true, Editing: ui.TextEditingState{Text: "   "}}
				check("choice-11", true, false)
				q.Input.Editing.Text = "plugin commands"
				check("choice-11", true, true)
				props.Question = nil
				frame()
				for _, node := range host.Snapshot().Tree.Nodes {
					if node.AutomationID == "chat-input-c" && node.Value == "keep draft" {
						return
					}
				}
				t.Fatal("draft did not return after answering")
			})
		}
	}
}
