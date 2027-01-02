package plugin

import (
	"context"
	"errors"
	"strings"
	"sync/atomic"
	"wox/common"
	"wox/util"
)

type ConfirmOption = common.ConfirmOption

type ConfirmResult struct {
	Confirmed bool
	ErrMsg    string
}

// A declined action must not hide the launcher or count as successful usage.
var ErrActionCancelled = errors.New("action cancelled")

type actionConfirmationKey struct{}

// Confirm resolves plugin translations before handing the decision to the originating window.
func (a *APIImpl) Confirm(ctx context.Context, option ConfirmOption) (result ConfirmResult) {
	if declined, ok := ctx.Value(actionConfirmationKey{}).(*atomic.Bool); ok {
		defer func() {
			if !result.Confirmed {
				declined.Store(true)
			}
		}()
	}
	session := util.GetContextSessionId(ctx)
	if ctx.Err() != nil || session == "" || util.IsHeadlessSession(session) || a.pluginInstance == nil {
		return ConfirmResult{ErrMsg: util.ErrRequiresInteraction.Error()}
	}
	ui := GetPluginManager().GetUI()
	if ui == nil {
		return ConfirmResult{ErrMsg: util.ErrRequiresInteraction.Error()}
	}
	for _, label := range []*string{&option.Title, &option.Message, &option.ConfirmLabel, &option.CancelLabel} {
		if strings.HasPrefix(*label, "i18n:") {
			*label = a.GetTranslation(ctx, *label)
		}
	}
	if strings.TrimSpace(option.Title) == "" {
		return ConfirmResult{ErrMsg: "confirmation title is required"}
	}
	return ConfirmResult{Confirmed: ui.Confirm(ctx, option) && ctx.Err() == nil}
}
