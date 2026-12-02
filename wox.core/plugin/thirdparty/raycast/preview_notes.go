package raycast

import (
	"context"
	"crypto/sha256"
	"fmt"

	"wox/common"
	"wox/plugin"
	"wox/util"
)

type noteImportState string

const (
	noteNew      noteImportState = "new"
	noteExists   noteImportState = "exists"
	noteConflict noteImportState = "conflict"
)

// previewNoteImports asks the destination to classify candidates without sending note contents.
// Fixed-size digests keep batches below the plugin tool payload limit, even for very large notes.
func previewNoteImports(ctx context.Context, notes []mappedNote, invoke func(context.Context, *plugin.Instance, plugin.InvokePluginToolOption) plugin.InvokePluginToolResult) {
	for i := range notes {
		notes[i].status, notes[i].selectable = statusUnsupported, false
	}
	for start := 0; start < len(notes); start += 512 {
		batch := notes[start:min(start+512, len(notes))]
		items := make([]map[string]string, len(batch))
		for index, note := range batch {
			items[index] = map[string]string{
				"fingerprint": noteFingerprint(note.sourceID, note.title, note.body),
				"titleHash":   fmt.Sprintf("%x", sha256.Sum256([]byte(note.title))),
				"bodyHash":    fmt.Sprintf("%x", sha256.Sum256([]byte(note.body))),
			}
		}
		reply := invoke(ctx, nil, plugin.InvokePluginToolOption{
			PluginId: common.NotesPluginID, Name: "preview_note_imports", Arguments: map[string]any{"items": items},
		})
		if reply.Error != nil {
			util.GetLogger().Info(ctx, "note import preview unavailable: "+reply.Error.Code)
			return
		}
		states, ok := reply.Output["statuses"].([]any)
		if !ok || len(states) != len(batch) {
			util.GetLogger().Warn(ctx, "note import preview returned an invalid batch")
			return
		}
		for i, state := range states {
			value, _ := state.(string)
			switch noteImportState(value) {
			case noteNew:
				batch[i].status, batch[i].selectable = "", true
			case noteExists:
				batch[i].status = statusExists
			case noteConflict:
				batch[i].status = statusConflict
			}
		}
	}
}
