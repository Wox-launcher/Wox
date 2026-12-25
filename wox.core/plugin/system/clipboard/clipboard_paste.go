package system

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"wox/common/icons"
	"wox/plugin"
	"wox/plugin/system"
	"wox/util"
	"wox/util/clipboard"
	"wox/util/diagnostic"
)

const (
	clipboardPasteCommand     = "paste"
	pasteHistorySkipWindowMs  = 2000
	pasteHistoryFallbackLimit = 5000
)

// resolvePasteCursor picks the record `cb paste` should show.
// An empty cursor means newest. A missing ID falls back to newest and clears the cursor.
func resolvePasteCursor(records []ClipboardRecord, cursorID string) (record ClipboardRecord, resolvedCursorID string, found bool) {
	if len(records) == 0 {
		return ClipboardRecord{}, "", false
	}
	if cursorID == "" {
		return records[0], "", true
	}
	for _, rec := range records {
		if rec.ID == cursorID {
			return rec, cursorID, true
		}
	}
	return records[0], "", true
}

// advancePasteCursor moves from the current item to the next older one.
// At the oldest item it stays there until a later reset.
func advancePasteCursor(records []ClipboardRecord, cursorID string) string {
	if len(records) == 0 {
		return ""
	}

	index := 0
	if cursorID != "" {
		index = -1
		for i, rec := range records {
			if rec.ID == cursorID {
				index = i
				break
			}
		}
		if index < 0 {
			index = 0
		}
	}
	if index+1 < len(records) {
		return records[index+1].ID
	}
	return records[index].ID
}

// nextPasteRecord returns the older item after the current cursor, if any.
func nextPasteRecord(records []ClipboardRecord, cursorID string) (ClipboardRecord, bool) {
	current, resolvedCursorID, found := resolvePasteCursor(records, cursorID)
	if !found {
		return ClipboardRecord{}, false
	}

	nextID := advancePasteCursor(records, resolvedCursorID)
	if nextID == "" || nextID == current.ID {
		return ClipboardRecord{}, false
	}
	for _, rec := range records {
		if rec.ID == nextID {
			return rec, true
		}
	}
	return ClipboardRecord{}, false
}

// clipboardRecordDescription is the compact title used for paste rows and the next-item subtitle.
func clipboardRecordDescription(record ClipboardRecord) string {
	if record.Alias != nil && strings.TrimSpace(*record.Alias) != "" {
		return strings.TrimSpace(*record.Alias)
	}
	if record.Type == string(clipboard.ClipboardTypeText) {
		return strings.TrimSpace(util.EllipsisMiddle(record.Content, 80))
	}
	return strings.TrimSpace(record.Content)
}

// shouldSkipPasteHistoryCapture reports whether a Watch callback is still inside
// the restore window and must not persist or reset the sequential paste cursor.
func shouldSkipPasteHistoryCapture(skipUntil int64, now int64) bool {
	return skipUntil > 0 && now < skipUntil
}

func (c *ClipboardPlugin) resetPasteCursor() {
	c.pasteMu.Lock()
	c.pasteCursorID = ""
	c.pasteMu.Unlock()
}

// markSkipHistoryCapture starts the short window that drops Watch persistence
// for the restore write so an older item cannot be inserted as a new row.
func (c *ClipboardPlugin) markSkipHistoryCapture() {
	c.pasteMu.Lock()
	c.skipHistoryUntil = util.GetSystemTimestamp() + pasteHistorySkipWindowMs
	c.pasteMu.Unlock()
}

func (c *ClipboardPlugin) clearSkipHistoryCapture() {
	c.pasteMu.Lock()
	c.skipHistoryUntil = 0
	c.pasteMu.Unlock()
}

func (c *ClipboardPlugin) shouldSkipHistoryCapture() bool {
	c.pasteMu.Lock()
	defer c.pasteMu.Unlock()
	return shouldSkipPasteHistoryCapture(c.skipHistoryUntil, util.GetSystemTimestamp())
}

// querySequentialPaste returns the single history item currently pointed to by cb paste.
func (c *ClipboardPlugin) querySequentialPaste(ctx context.Context, query plugin.Query) plugin.QueryResponse {
	if c.db == nil {
		c.api.Log(ctx, plugin.LogLevelError, "database not initialized")
		return plugin.NewQueryResponse(nil)
	}

	records, err := c.pasteHistoryRecords(ctx)
	if err != nil {
		c.api.Log(ctx, plugin.LogLevelError, fmt.Sprintf("failed to get clipboard history for paste: %s", diagnostic.ErrorKind(err)))
		return plugin.NewQueryResponse(nil)
	}

	c.pasteMu.Lock()
	record, resolvedCursorID, found := resolvePasteCursor(records, c.pasteCursorID)
	c.pasteCursorID = resolvedCursorID
	c.pasteMu.Unlock()
	if !found {
		return plugin.NewQueryResponse(nil)
	}

	result := c.convertRecordToResult(ctx, record, query)
	result.Group = ""
	result.GroupScore = 0
	result.Preview = plugin.WoxPreview{}
	next, hasNext := nextPasteRecord(records, resolvedCursorID)
	result.Actions = c.sequentialPasteActions(ctx, record, query.Env, next.ID)
	if hasNext {
		result.SubTitle = fmt.Sprintf(c.api.GetTranslation(ctx, "plugin_clipboard_paste_next"), clipboardRecordDescription(next))
	}
	return plugin.NewQueryResponse([]plugin.QueryResult{result})
}

func (c *ClipboardPlugin) pasteHistoryRecords(ctx context.Context) ([]ClipboardRecord, error) {
	limit := c.maxHistoryCount
	if limit <= 0 {
		limit = pasteHistoryFallbackLimit
	}
	return c.db.GetRecent(ctx, limit, 0)
}

// sequentialPasteActions builds copy and paste actions that restore the item
// without promoting it in clipboard history.
func (c *ClipboardPlugin) sequentialPasteActions(ctx context.Context, record ClipboardRecord, target plugin.QueryEnv, nextID string) []plugin.QueryResultAction {
	advance := func(ctx context.Context) {
		if nextID == "" {
			return
		}
		c.pasteMu.Lock()
		c.pasteCursorID = nextID
		c.pasteMu.Unlock()

		// Reopening keeps the previous row. Rebuild it with the next record's
		// identity, actions and drag data while preserving the selection.
		c.api.RefreshQuery(ctx, plugin.RefreshQueryParam{PreserveSelectedIndex: true})
	}

	actions := []plugin.QueryResultAction{
		{
			Name: "i18n:plugin_clipboard_copy",
			Icon: icons.Get(icons.ActionCopy),
			Action: func(ctx context.Context, _ plugin.ActionContext) {
				if err := c.restoreRecordForSequentialPaste(ctx, record); err != nil {
					c.api.Log(ctx, plugin.LogLevelError, fmt.Sprintf("failed to restore clipboard record for sequential paste: id=%s err=%s", record.ID, diagnostic.ErrorKind(err)))
					return
				}
				advance(ctx)
			},
		},
	}

	option := plugin.PasteOption{}.WithClipboardPreparation(func(actionCtx context.Context) error {
		if err := c.restoreRecordForSequentialPaste(actionCtx, record); err != nil {
			return fmt.Errorf("failed to restore clipboard record before paste: %w", err)
		}
		return nil
	})
	return c.withPasteAction(ctx, actions, target, primaryActionValuePaste, option, clipboard.Type(record.Type), advance)
}

// withHistoryPasteAction restores any record format and updates recency only after publication.
func (c *ClipboardPlugin) withHistoryPasteAction(ctx context.Context, actions []plugin.QueryResultAction, target plugin.QueryEnv, record ClipboardRecord, primaryAction string) []plugin.QueryResultAction {
	option := plugin.PasteOption{}.WithClipboardPreparation(func(actionCtx context.Context) error {
		if err := c.writeRecordToClipboard(actionCtx, record); err != nil {
			if record.Type == string(clipboard.ClipboardTypeImage) {
				c.api.Log(actionCtx, plugin.LogLevelError, err.Error())
				return errors.New(c.api.GetTranslation(actionCtx, "plugin_clipboard_image_restore_failed"))
			}
			return err
		}
		c.recordUsed(actionCtx, record)
		return nil
	})
	return c.withPasteAction(ctx, actions, target, primaryAction, option, clipboard.Type(record.Type), nil)
}

// withPasteAction applies the configured Copy/Paste primary action for both history and sequential paste.
func (c *ClipboardPlugin) withPasteAction(ctx context.Context, actions []plugin.QueryResultAction, target plugin.QueryEnv, primaryAction string, option plugin.PasteOption, recordType clipboard.Type, onSuccess func(context.Context)) []plugin.QueryResultAction {
	// Only a focused image provider needs the launcher to remain visible during publication.
	if recordType != clipboard.ClipboardTypeImage || !clipboard.ImageWriteRequiresFocus() {
		option = option.WithEarlyHide()
		copyRecord := actions[0].Action
		actions[0].PreventHideAfterAction = true
		actions[0].Action = func(ctx context.Context, actionContext plugin.ActionContext) {
			c.api.HideApp(ctx)
			copyRecord(ctx, actionContext)
		}
	}

	action, err := system.GetPasteToActiveWindowActionWithOptions(ctx, c.api, target, option, onSuccess)
	if err != nil {
		applyCopyPastePrimaryAction(&actions[0], nil, primaryAction)
		c.api.Log(ctx, plugin.LogLevelInfo, fmt.Sprintf("skip paste to active window action: %s", diagnostic.ErrorKind(err)))
		return actions
	}
	applyCopyPastePrimaryAction(&actions[0], &action, primaryAction)
	return append(actions, action)
}

// restoreRecordForSequentialPaste writes the current item back to the system
// clipboard without promoting it in history.
func (c *ClipboardPlugin) restoreRecordForSequentialPaste(ctx context.Context, record ClipboardRecord) error {
	c.markSkipHistoryCapture()
	if err := c.writeRecordToClipboard(ctx, record); err != nil {
		c.clearSkipHistoryCapture()
		return err
	}
	return nil
}

// writeRecordToClipboard restores one history record to the system clipboard.
func (c *ClipboardPlugin) writeRecordToClipboard(ctx context.Context, record ClipboardRecord) error {
	switch record.Type {
	case string(clipboard.ClipboardTypeText):
		if err := clipboard.WriteText(record.Content); err != nil {
			return fmt.Errorf("failed to copy text record to clipboard: id=%s err=%s", record.ID, err.Error())
		}
		return nil
	case string(clipboard.ClipboardTypeFile):
		filePaths := clipboardRecordFilePaths(record)
		if err := clipboard.Write(&clipboard.FilePathData{FilePaths: append([]string(nil), filePaths...)}); err != nil {
			return fmt.Errorf("failed to restore file clipboard record: id=%s err=%s", record.ID, err.Error())
		}
		return nil
	case string(clipboard.ClipboardTypeImage):
		return c.restoreImageRecordToClipboard(ctx, record)
	default:
		return fmt.Errorf("unknown clipboard record type: id=%s type=%s", record.ID, record.Type)
	}
}
