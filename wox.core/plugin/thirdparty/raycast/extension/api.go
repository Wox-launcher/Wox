package extension

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"wox/common"
	"wox/plugin"
	"wox/util/clipboard"
	"wox/util/selection"
	"wox/util/shell"
)

// acceptsAPILocked distinguishes view actions from operations that may finish
// after a search edit. Restoring browser focus can refresh the query before
// the exchange completes, but a detached process must never update credentials.
func (s *commandSession) acceptsAPILocked(message runtimeMessage) bool {
	if strings.HasPrefix(message.Method, "storage") || message.Method == "notify" {
		return true
	}
	if s.detached {
		return false
	}
	switch message.Method {
	case "copy", "oauthSet", "oauthGet":
		return true
	default:
		return message.Revision >= s.revision
	}
}

// answerAPI routes host capabilities through the owning Wox plugin, never another extension's namespace.
func (s *commandSession) answerAPI(message runtimeMessage) {
	s.mu.Lock()
	ctx, query, closed := s.ctx, s.query, s.closed
	if !closed && !s.acceptsAPILocked(message) {
		s.mu.Unlock()
		_ = s.write(map[string]any{"type": "apiReply", "id": message.ID, "error": "Raycast query is no longer active"})
		return
	}
	if message.Method == "paste" || message.Method == "hide" {
		s.dismissing = s.actionResultID != ""
	}
	s.mu.Unlock()
	if closed {
		return
	}
	var result any
	var err error
	var after func()
	if message.Method == "launchCommand" || message.Method == "open" {
		var handled bool
		after, handled, err = s.commandTransfer(ctx, query, message)
		if !handled {
			result, err = s.owner.invokeAPI(ctx, query, message.Method, message.Params)
		}
	} else if strings.HasPrefix(message.Method, "oauth") {
		result, err = s.oauthCall(ctx, message.Method, message.Params)
	} else if message.Method == "confirmAlert" {
		result, err = s.owner.confirmAlert(ctx, s, message.Params)
	} else {
		result, err = s.owner.invokeAPI(ctx, query, message.Method, message.Params)
	}
	reply := map[string]any{"type": "apiReply", "id": message.ID, "result": result}
	if err != nil {
		reply["error"] = err.Error()
	}
	if s.write(reply) != nil || after == nil {
		return
	}
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return
	}
	if len(s.pending) > 0 {
		s.transfers = append(s.transfers, after)
		s.mu.Unlock()
		return
	}
	s.mu.Unlock()
	after()
}

// invokeAPI implements the explicit Wox capability allowlist for Raycast commands.
func (p *extensionPlugin) invokeAPI(ctx context.Context, query plugin.Query, method string, raw json.RawMessage) (any, error) {
	var args struct {
		Text        string       `json:"text"`
		Title       string       `json:"title"`
		Target      string       `json:"target"`
		Application *Application `json:"application"`
		Concealed   bool         `json:"concealed"`
		Transient   bool         `json:"transient"`
		Offset      int          `json:"offset"`
		Key         string       `json:"key"`
		Value       any          `json:"value"`
	}
	if err := json.Unmarshal(raw, &args); err != nil {
		return nil, err
	}
	switch method {
	case "copy":
		writer, ok := p.api.(interface {
			CopyTextForHost(context.Context, string, bool, bool) error
		})
		if !ok {
			return nil, fmt.Errorf("clipboard writer unavailable")
		}
		return nil, writer.CopyTextForHost(ctx, args.Text, args.Concealed, args.Transient)
	case "paste":
		if query.Env.ActiveWindowPid <= 0 && query.Env.ActiveWindowId == "" {
			return nil, fmt.Errorf("no recorded window to paste into")
		}
		option := plugin.PasteOption{Type: plugin.CopyTypePlainText, Text: args.Text}
		option = option.WithExpectedWindow(query.Env.ActiveWindowId, query.Env.ActiveWindowPid)
		option = option.WithManualFallback()
		if result := p.api.Paste(ctx, option); !result.Success {
			return nil, fmt.Errorf("%s", result.ErrMsg)
		}
	case "readClipboard":
		if args.Offset != 0 {
			return nil, fmt.Errorf("clipboard history access is not supported")
		}
		return clipboard.ReadText()
	case "applications":
		return installedApplications(), nil
	case "defaultApplication":
		return defaultApplication(args.Target)
	case "frontmostApplication":
		return currentApplication(query.Env)
	case "chooseApplication":
		return chooseApplication(ctx)
	case "open":
		return nil, openTarget(ctx, args.Target, args.Application)
	case "reveal":
		return nil, shell.OpenFileInFolder(args.Target)
	case "openPreferences":
		return nil, p.openPreferences(ctx)
	case "hide":
		p.api.HideApp(ctx)
	case "notify":
		p.api.ShowToastMsg(ctx, plugin.ShowToastMsgOption{Message: args.Title})
	case "clearSearch":
		p.api.ChangeQuery(ctx, common.PlainQuery{QueryType: plugin.QueryTypeInput, QueryText: p.commandQuery(query, query.Command), QueryRefinements: query.Refinements, ContextData: query.ContextData})
	case "selectedText":
		return selectedContent(ctx, query, selection.SelectionTypeText)
	case "selectedFiles":
		return selectedContent(ctx, query, selection.SelectionTypeFile)
	case "storageGet", "storageSet", "storageRemove", "storageAll", "storageClear":
		p.storageMu.Lock()
		defer p.storageMu.Unlock()
		items := map[string]any{}
		if stored := p.api.GetSetting(ctx, "raycast:localStorage"); stored != "" {
			if err := json.Unmarshal([]byte(stored), &items); err != nil {
				return nil, fmt.Errorf("Raycast LocalStorage: %w", err)
			}
		}
		switch method {
		case "storageGet":
			return items[args.Key], nil
		case "storageAll":
			return items, nil
		case "storageSet":
			items[args.Key] = args.Value
		case "storageRemove":
			delete(items, args.Key)
		case "storageClear":
			items = map[string]any{}
		}
		data, err := json.Marshal(items)
		if err != nil {
			return nil, err
		}
		if len(data) > 2<<20 {
			return nil, fmt.Errorf("Raycast LocalStorage exceeds 2 MiB")
		}
		result := p.api.SetSetting(ctx, plugin.SetSettingOption{Key: "raycast:localStorage", Value: string(data), IsLocal: true})
		if !result.Success {
			return nil, fmt.Errorf("Raycast LocalStorage: %s", result.ErrMsg)
		}
	default:
		return nil, fmt.Errorf("unsupported Raycast host API: %s", method)
	}
	return nil, nil
}
