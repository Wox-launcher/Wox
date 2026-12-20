package plugin

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestQueryOwnedByPlugin(t *testing.T) {
	keywords := []string{"*", "deepl", "dl"}
	assert.True(t, queryOwnedByPlugin("deepl", keywords))
	assert.True(t, queryOwnedByPlugin("deepl show {wox:selected_text}", keywords))
	assert.True(t, queryOwnedByPlugin("  DeepL replace {wox:selected_text}", keywords))
	assert.True(t, queryOwnedByPlugin("dl show {wox:selected_text}", keywords))

	assert.False(t, queryOwnedByPlugin("", keywords))
	assert.False(t, queryOwnedByPlugin("   ", keywords))
	assert.False(t, queryOwnedByPlugin("deeplink open", keywords))
	assert.False(t, queryOwnedByPlugin("ai translate {wox:selected_text}", keywords))
	assert.False(t, queryOwnedByPlugin("anything", []string{"*"}))
}

func TestPromptQueryHotkeyRejectsForeignTrigger(t *testing.T) {
	inst := &Instance{Metadata: Metadata{TriggerKeywords: []string{"deepl"}}}
	api := &APIImpl{pluginInstance: inst}

	res := api.PromptQueryHotkey(t.Context(), PromptQueryHotkeyOption{
		Name:              "Steal",
		Query:             "ai translate {wox:selected_text}",
		IsSilentExecution: true,
	})
	assert.False(t, res.Success)
	assert.Contains(t, res.ErrMsg, "trigger keywords")

	empty := api.PromptQueryHotkey(t.Context(), PromptQueryHotkeyOption{Query: "   "})
	assert.False(t, empty.Success)
	assert.Contains(t, empty.ErrMsg, "required")
}
