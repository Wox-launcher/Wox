package extension

import (
	"context"
	"encoding/json"

	"wox/plugin"
)

// confirmAlert delegates presentation to Wox while keeping the extension action alive.
func (p *extensionPlugin) confirmAlert(ctx context.Context, s *commandSession, raw json.RawMessage) (bool, error) {
	var options struct {
		Title        string `json:"title"`
		Message      string `json:"message"`
		PrimaryTitle string `json:"primaryTitle"`
		DismissTitle string `json:"dismissTitle"`
		Destructive  bool   `json:"destructive"`
	}
	if err := json.Unmarshal(raw, &options); err != nil {
		return false, err
	}
	s.mu.Lock()
	if s.closed || s.actionResultID == "" || s.confirmation != nil {
		s.mu.Unlock()
		return false, nil
	}
	ctx, cancel := context.WithCancel(ctx)
	s.confirmation = cancel
	s.signalConfirmationLocked()
	s.mu.Unlock()
	defer cancel()
	defer func() {
		s.mu.Lock()
		s.confirmation = nil
		s.signalConfirmationLocked()
		s.scheduleLocked()
		s.mu.Unlock()
	}()

	if options.PrimaryTitle == "" {
		options.PrimaryTitle = "i18n:plugin_raycast_confirm"
	}
	result := p.api.Confirm(ctx, plugin.ConfirmOption{
		Title: options.Title, Message: options.Message, ConfirmLabel: options.PrimaryTitle,
		CancelLabel: options.DismissTitle, Destructive: options.Destructive,
	})
	return result.Confirmed && ctx.Err() == nil, nil
}

// signalConfirmationLocked pauses/resumes the action timeout while a user decision is outstanding.
func (s *commandSession) signalConfirmationLocked() {
	select {
	case s.confirmationChanged <- struct{}{}:
	default:
	}
}

// cancelConfirmation rejects a pending decision when the query or action changes.
func (p *extensionPlugin) cancelConfirmation(s *commandSession) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.confirmation != nil {
		s.confirmation()
	}
}
