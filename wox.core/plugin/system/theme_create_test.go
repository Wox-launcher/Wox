package system

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"wox/i18n"
	"wox/plugin"

	"github.com/stretchr/testify/require"
)

func themeLocalePath(locale string) string {
	if i18n.IsBundled(i18n.LangCode(locale)) {
		return filepath.Join("../../resource/lang", locale+".json")
	}
	return filepath.Join("../../../lang", locale+".json")
}

// TestThemeCreateAIPrompt verifies every locale includes complete agent instructions.
func TestThemeCreateAIPrompt(t *testing.T) {
	for _, language := range i18n.GetSupportedLanguages() {
		locale := string(language.Code)
		t.Run(locale, func(t *testing.T) {
			data, err := os.ReadFile(themeLocalePath(locale))
			require.NoError(t, err)
			var translations map[string]string
			require.NoError(t, json.Unmarshal(data, &translations))
			for _, key := range []string{"command_create", "create_with_ai_description", "copy_ai_prompt", "ai_prompt_copied", "copy_ai_prompt_failed"} {
				require.NotEmpty(t, translations["plugin_theme_"+key])
			}
			prompt := translations["plugin_theme_creation_prompt"]
			require.NotContains(t, prompt, "%s")
			require.NotContains(t, prompt, "%!")
			for _, text := range []string{"wox-theme-creator", "SKILL.md", "https://github.com/Wox-launcher/Wox/tree/master/.agents/skills/wox-theme-creator", "/api/v1/themes/install"} {
				require.Contains(t, prompt, text)
			}
			envHeader := translations["plugin_theme_creation_prompt_env"]
			require.NotEmpty(t, envHeader)
			require.NotContains(t, envHeader, "%s")
			require.NotContains(t, envHeader, "%!")

			ideaTemplate := translations["plugin_theme_creation_prompt_idea"]
			require.Contains(t, ideaTemplate, "%s")
		})
	}
}

func TestFormatThemeCreationPrompt(t *testing.T) {
	base := "Help me create a Wox theme."
	ideaTpl := "Theme idea: %s"
	envHeader := "Local Wox environment:"

	t.Run("without idea includes environment and omits idea line", func(t *testing.T) {
		got := formatThemeCreationPrompt(base, ideaTpl, envHeader, "   ", "2.5.5", "darwin", "arm64", "/Users/test/.wox", "/Users/test/.wox/ai/skills/wox-theme-creator")
		require.NotContains(t, got, "Theme idea:")
		require.Contains(t, got, "- Wox version: 2.5.5")
		require.Contains(t, got, "- OS: macOS (arm64)")
		require.Contains(t, got, "- Wox data directory: /Users/test/.wox")
		require.Contains(t, got, "- Bundled skill fallback: /Users/test/.wox/ai/skills/wox-theme-creator")
	})

	t.Run("with idea appends idea block and formats windows/linux OS", func(t *testing.T) {
		gotWin := formatThemeCreationPrompt(base, ideaTpl, envHeader, "e-ink monochrome paper", "2.5.5", "windows", "amd64", "", "")
		require.Contains(t, gotWin, "Theme idea: e-ink monochrome paper")
		require.Contains(t, gotWin, "- OS: Windows (amd64)")
		require.NotContains(t, gotWin, "Wox data directory:")
		require.NotContains(t, gotWin, "Bundled skill fallback:")

		gotLinux := formatThemeCreationPrompt(base, ideaTpl, envHeader, "e-ink monochrome paper", "2.5.5", "linux", "", "", "")
		require.True(t, strings.HasSuffix(gotLinux, "- OS: Linux"))
		require.NotContains(t, gotLinux, "Linux (")
	})
}

func TestThemeCreateCommand(t *testing.T) {
	tp := &ThemePlugin{}
	meta := tp.GetMetadata()
	require.NotEmpty(t, meta.Commands)
	require.Equal(t, "create", meta.Commands[0].Command)

	for _, search := range []string{"", "ink paper"} {
		resp := tp.Query(context.Background(), plugin.Query{Type: plugin.QueryTypeInput, TriggerKeyword: "theme", Command: "create", Search: search})
		require.Len(t, resp.Results, 1)
		result := resp.Results[0]
		require.Equal(t, "i18n:plugin_theme_copy_ai_prompt", result.Title)
		require.Equal(t, "i18n:plugin_theme_create_with_ai_description", result.SubTitle)
		require.Len(t, result.Actions, 1)
		require.Equal(t, result.Title, result.Actions[0].Name)
		require.True(t, result.Actions[0].IsDefault)
	}
}
